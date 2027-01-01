#!/usr/bin/env python3
"""A one-request TCP test peer written independently from the Go codec.

It serves a fixed body for any valid request and never reads the requested path.
"""

import argparse
import datetime
import hashlib
import io
import socket
import struct
import sys
from pathlib import Path

NAMES = ["", "host", "user-agent", "accept", "connection", "content-type",
         "content-length", "server", "date", "last-modified", "etag"]
MAX_PAYLOAD = 1 << 20


def frame(kind, flags, payload):
    if len(payload) > MAX_PAYLOAD:
        raise ValueError("payload exceeds 1 MiB")
    return struct.pack("!IBBBB", len(payload), kind, flags, 1, 0) + payload


def string(value):
    encoded = value.encode("utf-8")
    return struct.pack("!H", len(encoded)) + encoded


def headers(entries):
    result = struct.pack("!H", len(entries))
    for name, value in entries:
        identifier = NAMES.index(name) if name in NAMES else 0
        result += bytes([identifier])
        if identifier == 0:
            result += string(name)
        result += string(value)
    return result


def receive_exact(conn, count):
    result = bytearray()
    while len(result) < count:
        chunk = conn.recv(count - len(result))
        if not chunk:
            raise ValueError("connection ended inside a request frame")
        result.extend(chunk)
    return bytes(result)


def decode_request(wire):
    length, kind, flags, version, reserved = struct.unpack("!IBBBB", wire[:8])
    if length > MAX_PAYLOAD or length != len(wire) - 8:
        raise ValueError("invalid payload length")
    if (kind, flags, version, reserved) != (1, 1, 1, 0):
        raise ValueError("expected a v1 REQUEST with END and zero reserved byte")
    payload = io.BytesIO(wire[8:])

    def take(count):
        value = payload.read(count)
        if len(value) != count:
            raise ValueError("truncated request payload")
        return value

    def read_string(limit):
        size = struct.unpack("!H", take(2))[0]
        if size > limit:
            raise ValueError("string exceeds limit")
        return take(size).decode("utf-8")

    if take(1) != b"\x01":
        raise ValueError("only GET is supported")
    path = read_string(4096)
    if not path.startswith("/") or any(ord(c) <= 32 or ord(c) == 127 or c in "?#" for c in path):
        raise ValueError("invalid path")
    count = struct.unpack("!H", take(2))[0]
    if count > 64:
        raise ValueError("too many headers")
    decoded = {}
    for _ in range(count):
        identifier = take(1)[0]
        if identifier >= len(NAMES):
            raise ValueError("invalid indexed header")
        name = NAMES[identifier] if identifier else read_string(255)
        if not name or not ("a" <= name[0] <= "z") or any(not ("a" <= c <= "z" or "0" <= c <= "9" or c == "-") for c in name):
            raise ValueError("invalid header name")
        value = read_string(65535)
        if any(ord(c) < 32 or ord(c) == 127 for c in value):
            raise ValueError("invalid header value")
        if name in decoded:
            raise ValueError("duplicate header")
        decoded[name] = value
    if payload.read():
        raise ValueError("trailing request bytes")
    return path, decoded


def response(status, body, chunk_size, unknown=False):
    date = datetime.datetime.now(datetime.timezone.utc).strftime("%a, %d %b %Y %H:%M:%S GMT")
    entries = [("content-type", "application/octet-stream"),
               ("content-length", str(len(body))), ("server", "bcurl-test-peer/1"),
               ("date", date), ("last-modified", date),
               ("etag", '"' + hashlib.sha256(body).hexdigest() + '"')]
    result = frame(127, 255, b"future") if unknown else b""
    result += frame(2, int(not body), struct.pack("!H", status) + headers(entries))
    for start in range(0, len(body), chunk_size):
        chunk = body[start:start + chunk_size]
        result += frame(3, int(start + len(chunk) == len(body)), chunk)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=9000)
    parser.add_argument("--status", type=int, default=200)
    parser.add_argument("--body", default="hello\n", help="UTF-8 body; default: hello plus newline")
    parser.add_argument("--body-file", type=Path, help="send raw bytes from this file")
    parser.add_argument("--chunk-size", type=int, default=65536, help="DATA payload size")
    parser.add_argument("--fragment-size", type=int, default=0, help="socket write size; 1 exercises partial reads")
    parser.add_argument("--unknown", action="store_true", help="insert an unknown frame with unknown flags")
    parser.add_argument("--capture-dir", type=Path, help="save complete request.bin and response.bin")
    args = parser.parse_args()
    if not 200 <= args.status <= 599 or not 0 <= args.port <= 65535 or not 1 <= args.chunk_size <= MAX_PAYLOAD or args.fragment_size < 0:
        parser.error("invalid status, port, chunk size, or fragment size")
    body = args.body_file.read_bytes() if args.body_file else args.body.encode("utf-8")
    family = socket.AF_INET6 if ":" in args.host else socket.AF_INET
    with socket.socket(family, socket.SOCK_STREAM) as listener:
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind((args.host, args.port))
        listener.listen(1)
        print(f"Test peer listening on {listener.getsockname()[0]}:{listener.getsockname()[1]}", flush=True)
        conn, _ = listener.accept()
        with conn:
            conn.settimeout(30)
            header = receive_exact(conn, 8)
            length = struct.unpack("!I", header[:4])[0]
            if length > MAX_PAYLOAD:
                raise ValueError("oversized request")
            request = header + receive_exact(conn, length)
            try:
                path, request_headers = decode_request(request)
                print(f"GET {path}; headers={request_headers}", flush=True)
                wire = response(args.status, body, args.chunk_size, args.unknown)
            except (ValueError, UnicodeError) as error:
                print(f"Malformed request: {error}", file=sys.stderr)
                wire = response(400, b"malformed request\n", args.chunk_size)
            if args.capture_dir:
                args.capture_dir.mkdir(parents=True, exist_ok=True)
                (args.capture_dir / "request.bin").write_bytes(request)
                (args.capture_dir / "response.bin").write_bytes(wire)
            size = args.fragment_size or len(wire)
            for start in range(0, len(wire), size):
                conn.sendall(wire[start:start + size])
            print("Response sent; keeping the connection open until the client closes it.", flush=True)
            while conn.recv(1024):
                pass
            print("Client closed its single connection.", flush=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as error:
        print(f"test peer: {error}", file=sys.stderr)
        sys.exit(1)
