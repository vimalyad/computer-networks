# From a socket to a message

TCP preserves byte order. A single read can contain part of one application frame or several frames together. A receiver needs a rule for identifying where each message ends.

```mermaid
sequenceDiagram
    participant C as bcurl
    participant P as Python test peer
    C->>P: Open one TCP connection
    C->>P: Send GET path and headers
    P-->>C: Response metadata and body length
    P-->>C: DATA frames
    C->>C: Check byte count and final flag
    C->>P: Close connection
```

The [test peer](../../projects/bcurl/scripts/test_peer.py) deliberately keeps the connection open. A client that waits for end-of-stream instead of checking the length and final flag will time out. Use `--fragment-size 1` to split writes and `--chunk-size 3` to split the body across DATA frames. These settings change different layers of the exchange. TCP can still combine writes before the client reads them.

Compare the [wire format](../../projects/bcurl/docs/protocol.html) with the [HTTP example](../../03-application-layer/http/). Both use TCP. Each defines its own message boundaries and requires a compatible peer.
