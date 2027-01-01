# TCP and UDP

Compile the Java sources as described in the [root guide](../README.md). From the repository root, run the server first and the client in a second terminal.

| Example | Server | Client | Port |
| --- | --- | --- | --- |
| [TCP client and server](tcp/client-server/) | `java -cp out transport.tcp.basic.Main` | `java -cp out transport.tcp.basic.Client` | 13245 |
| [Turn-based chat](tcp/turn-based-chat/) | `java -cp out transport.tcp.chat.Main` | `java -cp out transport.tcp.chat.Client` | 13245 |
| [UDP client and server](udp/client-server/) | `java -cp out transport.udp.basic.Main` | `java -cp out transport.udp.basic.Client` | 12345 |

The basic TCP server reads one client at a time. Chat alternates between sending and receiving. UDP preserves datagram boundaries but does not guarantee arrival or ordering. Enter `exit` in the client to end a session. Stop the running server before starting another example on the same port.
