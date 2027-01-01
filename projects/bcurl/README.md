# bcurl

A Go command-line client for retrieving files over an experimental, length-framed TCP protocol. The Python peer implements the same draft independently. Compatibility with other servers remains unverified.

## Build and run

Requires Go 1.22 or newer. The client uses only the Go standard library.

```sh
make build
./bcurl -v localhost:9000/index.html
```

The target is `host:port/path`. A missing path means `/`; the port is required. Bracket IPv6 addresses, for example `[::1]:9000/index.html`. Supply options before the target. Requests use GET, and paths are transmitted unchanged. Query strings, fragments, URL schemes, spaces, and ASCII control characters are rejected.

```sh
./bcurl localhost:9000/image.png > image.png
./bcurl -v -timeout 5s localhost:9000/index.html > index.html 2> frames.txt
./bcurl -h
```

Body bytes go to stdout, including error response bodies. Diagnostics and complete frame hex dumps go to stderr. The default timeout is 10 seconds for DNS plus connection establishment, and separately for each frame read/write. Once connected, the client never reconnects or follows redirects. It selects one resolved address, preferring IPv4 when available, and makes one TCP connection attempt.

| Exit code | Meaning |
| --- | --- |
| 0 | Completed response with status 200–399, or help |
| 1 | Connection, protocol, timeout, or output failure |
| 2 | Invalid command-line arguments |
| 22 | Completed response with status 400–599 |

On a failed exchange, stdout may already contain partial body bytes. Response completion requires both the declared content length and the final-frame flag; it does not require the server to close its socket.

## Try the independent test peer

The Python peer sends a supplied body for one request and keeps its connection open until the client closes it. Its encoder is independent of the Go client. Python 3 and its standard library are sufficient.

Terminal 1:

```sh
python3 scripts/test_peer.py --port 9000 --unknown --fragment-size 1
```

Terminal 2:

```sh
./bcurl -v localhost:9000/index.html
```

You should receive `hello` followed by a newline and exit code 0. Verbose output includes the skipped unknown frame. The peer logs when the client closes its single connection, then exits. Restart it for each new invocation.

To exercise an error response, start the peer with:

```sh
python3 scripts/test_peer.py --port 9000 --status 404
```

The same client request prints the body and exits with code 22. Use `--body-file PATH` for binary data, `--chunk-size 3` for multiple DATA frames, and `--capture-dir artifacts/wire` to save actual request/response bytes.

## Protocol reference

- [Two-page printable specification](docs/protocol.html) and [PDF](docs/protocol.pdf).
- [Annotated complete request and response](docs/annotated-hexdump.md).
- Raw [request bytes](docs/examples/request.bin) and [response bytes](docs/examples/response.bin).

## Code map and verification

- `cmd/bcurl`: executable entry point.
- `internal/client`: argument parsing, one-connection networking, response handling, and verbose output.
- `internal/protocol`: frame and message codecs; start here when adapting the wire format.
- `scripts/test_peer.py`: independent Python peer.
- `scripts/generate_wire_examples.py`: rebuild the documented wire examples.

```sh
make test
make check
python3 scripts/generate_wire_examples.py
```

Tests use literal specification-derived byte fixtures, controlled fragmented streams, and a real localhost TCP connection. They cover unknown frames, binary and empty bodies, error statuses, truncated/malformed messages, timeouts, response completion while connected, partial writes, and connection counts.

To rebuild the PDF, open `docs/protocol.html` in Chromium and print to PDF using A4 paper, 100% scale, background graphics enabled, and browser print headers/footers disabled. Its stylesheet creates two pages.
