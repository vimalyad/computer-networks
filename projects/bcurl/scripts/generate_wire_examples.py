#!/usr/bin/env python3
"""Generate the normative example and its byte annotations from the draft spec."""

import struct
from pathlib import Path

from test_peer import frame, headers, string


def hexdump(data):
    lines = []
    for start in range(0, len(data), 16):
        chunk = data[start:start + 16]
        left = " ".join(f"{value:02x}" for value in chunk[:8])
        right = " ".join(f"{value:02x}" for value in chunk[8:])
        columns = f"{left:<23}  {right:<23}"
        printable = "".join(chr(value) if 32 <= value < 127 else "." for value in chunk)
        lines.append(f"{start:08x}  {columns}  |{printable}|")
    return "\n".join(lines)


def table(data, annotations):
    result = ["| Decimal offsets | Hex bytes | Meaning |", "| --- | --- | --- |"]
    next_offset = 0
    for start, end, description in annotations:
        assert start == next_offset, "annotation has a gap or overlap"
        next_offset = end + 1
        offsets = str(start) if start == end else f"{start}–{end}"
        result.append(f"| {offsets} | `{' '.join(f'{b:02x}' for b in data[start:end + 1])}` | {description} |")
    assert next_offset == len(data), "not all bytes annotated"
    return "\n".join(result)


def main():
    root = Path(__file__).resolve().parents[1]
    example_dir = root / "docs" / "examples"
    example_dir.mkdir(parents=True, exist_ok=True)
    request = frame(1, 1, b"\x01" + string("/index.html") + headers([
        ("host", "localhost:9000"), ("user-agent", "bcurl/1"),
        ("accept", "*/*"), ("connection", "keep-alive"),
    ]))
    response = frame(2, 0, struct.pack("!H", 200) + headers([
        ("content-type", "text/plain"), ("content-length", "6"),
    ])) + frame(3, 1, b"hello\n")
    assert len(request) == 70 and len(response) == 43
    request_notes = [
        (0, 3, "REQUEST payload length: 62 bytes (header excluded)."),
        (4, 4, "Type 1: REQUEST."), (5, 5, "END flag: request is complete."),
        (6, 6, "Protocol version 1."), (7, 7, "Reserved byte: zero."),
        (8, 8, "Method ID 1: GET."), (9, 10, "Path length: 11 UTF-8 bytes."),
        (11, 21, "Path: `/index.html`."), (22, 23, "Header count: 4."),
        (24, 24, "Header ID 1: host."), (25, 26, "Value length: 14 bytes."),
        (27, 40, "Value: `localhost:9000`."),
        (41, 41, "Header ID 2: user-agent."), (42, 43, "Value length: 7 bytes."),
        (44, 50, "Value: `bcurl/1`."),
        (51, 51, "Header ID 3: accept."), (52, 53, "Value length: 3 bytes."),
        (54, 56, "Value: `*/*`."),
        (57, 57, "Header ID 4: connection."), (58, 59, "Value length: 10 bytes."),
        (60, 69, "Value: `keep-alive`."),
    ]
    response_notes = [
        (0, 3, "RESPONSE_HEADERS payload length: 21 bytes."),
        (4, 4, "Type 2: RESPONSE_HEADERS."), (5, 5, "Flags zero: a nonempty body follows."),
        (6, 6, "Protocol version 1."), (7, 7, "Reserved byte: zero."),
        (8, 9, "Status 200 (0x00c8)."), (10, 11, "Header count: 2."),
        (12, 12, "Header ID 5: content-type."), (13, 14, "Value length: 10 bytes."),
        (15, 24, "Value: `text/plain`."),
        (25, 25, "Header ID 6: content-length."), (26, 27, "Value length: 1 byte."),
        (28, 28, "ASCII `6`: six body bytes; this is a string, not the integer byte 0x06."),
        (29, 32, "Next frame: DATA payload length 6."), (33, 33, "Type 3: DATA."),
        (34, 34, "END flag: this completes the response."),
        (35, 35, "Protocol version 1."), (36, 36, "Reserved byte: zero."),
        (37, 42, "Raw body: `hello` followed by newline (0x0a)."),
    ]
    document = f"""# Annotated complete request and response

This is the exact example in our provisional v1 specification. Offsets are decimal in the tables and hexadecimal at the left of each dump. All multibyte integers use big-endian byte order. Length prefixes count UTF-8 bytes, not characters.

## Request — 70 wire bytes

```text
{hexdump(request)}
```

{table(request, request_notes)}

The payload is 62 bytes; adding the fixed 8-byte header gives 70. Each of the four header names uses its one-byte ID, so no literal name string is transmitted.

## Response — 43 wire bytes, two frames

```text
{hexdump(response)}
```

{table(response, response_notes)}

The first frame occupies offsets 0–28 (8 + 21 bytes); the DATA frame occupies offsets 29–42 (8 + 6 bytes). The client prints only offsets 37–42 to stdout. It finishes because END is set and the received body length equals content-length, while the server can still keep its socket open.

## Reproduce and verify

Raw fixtures: [request.bin](examples/request.bin) and [response.bin](examples/response.bin).

```sh
python3 scripts/generate_wire_examples.py
od -Ax -tx1 -v docs/examples/request.bin
od -Ax -tx1 -v docs/examples/response.bin
go test ./...
```

The generator uses the independent Python encoder. Go tests compare their encoding and CLI request against independently written literal golden bytes. Real peer captures can also be saved using `scripts/test_peer.py --capture-dir artifacts/wire`.
"""
    (example_dir / "request.bin").write_bytes(request)
    (example_dir / "response.bin").write_bytes(response)
    (root / "docs" / "annotated-hexdump.md").write_text(document, encoding="utf-8")
    print(f"Generated {len(request)}-byte request, {len(response)}-byte response, and complete annotations.")


if __name__ == "__main__":
    main()
