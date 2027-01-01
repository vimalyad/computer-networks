# Computer Networks

Explore how programs exchange bytes, interpret messages and choose routes. The examples use Java, Python and Go. Start with a socket pair or jump to [bcurl](projects/bcurl/), a command-line file client with a documented binary protocol.

| Topic | Try it |
| --- | --- |
| [Socket programming](01-socket-programming/) | Send a message over loopback with [Python](01-socket-programming/python/tcp_simple/) or run the [Java TCP example](01-socket-programming/java/simple_tcp/). |
| [Transport layer](02-transport-layer/) | Compare a sequential TCP server, a turn-based chat and UDP datagrams. |
| [Application layer](03-application-layer/) | Serve a static file and inspect the HTTP response. |
| [Routing algorithms](04-routing-algorithms/) | Compute shortest paths with Bellman–Ford and Dijkstra. |
| [Projects](projects/) | Inspect frames, reproduce an exchange and test fragmented reads. |

## Follow one HTTP request

Start with the [application-layer exercise](03-application-layer/). Compare its response with the [standalone Java HTTP server](https://github.com/vimalyad/http-server), which adds a worker pool and persistent connections. Look at how each implementation determines where the headers end and the next message begins.

## Run the Java examples

Use a JDK that supports Java 21. From the repository root, compile all examples into a single output directory. Package names distinguish the entry points.

```sh
mkdir -p out
javac --release 21 -d out $(find 0* practice -name '*.java')
java -cp out routing.bellmanford.Main
```

Expected distances are `[0, 3, 1]`. Run each network example separately so that its port is free. Use local test environments for these teaching servers.

## Run the Python example

With Python 3, run `python3 01-socket-programming/python/tcp_simple/server.py`, then start `python3 01-socket-programming/python/tcp_simple/client.py` in another terminal. The client sends a greeting on port 10000.

## Inspect a binary exchange

With Go 1.22 or newer, Python 3 and Make, run these commands in the first terminal.

```sh
cd projects/bcurl
make build test
python3 scripts/test_peer.py --port 9000 --unknown --fragment-size 1
```

From the repository root in another terminal, run `projects/bcurl/bcurl -v 127.0.0.1:9000/index.html`. The client writes the body to stdout and frame diagnostics to stderr. Compare the bytes with the [annotated example](projects/bcurl/docs/annotated-hexdump.md). See the [architecture notes](docs/architecture/) for the difference between TCP reads and application frames.

[Additional Java practice](practice/) includes linked-list and array exercises retained from the original repository.

Maintained by [Vimal Kumar Yadav](https://github.com/vimalyad).
