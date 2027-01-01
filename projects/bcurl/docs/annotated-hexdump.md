# Annotated complete request and response

This is the exact example in our provisional v1 specification. Offsets are decimal in the tables and hexadecimal at the left of each dump. All multibyte integers use big-endian byte order. Length prefixes count UTF-8 bytes, not characters.

## Request — 70 wire bytes

```text
00000000  00 00 00 3e 01 01 01 00  01 00 0b 2f 69 6e 64 65  |...>......./inde|
00000010  78 2e 68 74 6d 6c 00 04  01 00 0e 6c 6f 63 61 6c  |x.html.....local|
00000020  68 6f 73 74 3a 39 30 30  30 02 00 07 62 63 75 72  |host:9000...bcur|
00000030  6c 2f 31 03 00 03 2a 2f  2a 04 00 0a 6b 65 65 70  |l/1...*/*...keep|
00000040  2d 61 6c 69 76 65                                 |-alive|
```

| Decimal offsets | Hex bytes | Meaning |
| --- | --- | --- |
| 0–3 | `00 00 00 3e` | REQUEST payload length: 62 bytes (header excluded). |
| 4 | `01` | Type 1: REQUEST. |
| 5 | `01` | END flag: request is complete. |
| 6 | `01` | Protocol version 1. |
| 7 | `00` | Reserved byte: zero. |
| 8 | `01` | Method ID 1: GET. |
| 9–10 | `00 0b` | Path length: 11 UTF-8 bytes. |
| 11–21 | `2f 69 6e 64 65 78 2e 68 74 6d 6c` | Path: `/index.html`. |
| 22–23 | `00 04` | Header count: 4. |
| 24 | `01` | Header ID 1: host. |
| 25–26 | `00 0e` | Value length: 14 bytes. |
| 27–40 | `6c 6f 63 61 6c 68 6f 73 74 3a 39 30 30 30` | Value: `localhost:9000`. |
| 41 | `02` | Header ID 2: user-agent. |
| 42–43 | `00 07` | Value length: 7 bytes. |
| 44–50 | `62 63 75 72 6c 2f 31` | Value: `bcurl/1`. |
| 51 | `03` | Header ID 3: accept. |
| 52–53 | `00 03` | Value length: 3 bytes. |
| 54–56 | `2a 2f 2a` | Value: `*/*`. |
| 57 | `04` | Header ID 4: connection. |
| 58–59 | `00 0a` | Value length: 10 bytes. |
| 60–69 | `6b 65 65 70 2d 61 6c 69 76 65` | Value: `keep-alive`. |

The payload is 62 bytes; adding the fixed 8-byte header gives 70. Each of the four header names uses its one-byte ID, so no literal name string is transmitted.

## Response — 43 wire bytes, two frames

```text
00000000  00 00 00 15 02 00 01 00  00 c8 00 02 05 00 0a 74  |...............t|
00000010  65 78 74 2f 70 6c 61 69  6e 06 00 01 36 00 00 00  |ext/plain...6...|
00000020  06 03 01 01 00 68 65 6c  6c 6f 0a                 |.....hello.|
```

| Decimal offsets | Hex bytes | Meaning |
| --- | --- | --- |
| 0–3 | `00 00 00 15` | RESPONSE_HEADERS payload length: 21 bytes. |
| 4 | `02` | Type 2: RESPONSE_HEADERS. |
| 5 | `00` | Flags zero: a nonempty body follows. |
| 6 | `01` | Protocol version 1. |
| 7 | `00` | Reserved byte: zero. |
| 8–9 | `00 c8` | Status 200 (0x00c8). |
| 10–11 | `00 02` | Header count: 2. |
| 12 | `05` | Header ID 5: content-type. |
| 13–14 | `00 0a` | Value length: 10 bytes. |
| 15–24 | `74 65 78 74 2f 70 6c 61 69 6e` | Value: `text/plain`. |
| 25 | `06` | Header ID 6: content-length. |
| 26–27 | `00 01` | Value length: 1 byte. |
| 28 | `36` | ASCII `6`: six body bytes; this is a string, not the integer byte 0x06. |
| 29–32 | `00 00 00 06` | Next frame: DATA payload length 6. |
| 33 | `03` | Type 3: DATA. |
| 34 | `01` | END flag: this completes the response. |
| 35 | `01` | Protocol version 1. |
| 36 | `00` | Reserved byte: zero. |
| 37–42 | `68 65 6c 6c 6f 0a` | Raw body: `hello` followed by newline (0x0a). |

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
