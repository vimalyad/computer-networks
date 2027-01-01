# Shortest paths

After [compiling the examples](../README.md), run these commands from the repository root.

| Algorithm | Model | Example |
| --- | --- | --- |
| [Bellman–Ford](bellman-ford/) | Directed edges, including a negative weight | `java -cp out routing.bellmanford.Main` |
| [Dijkstra](dijkstra/) | Undirected edges with nonnegative weights | `java -cp out routing.dijkstra.Main` |

For Dijkstra, supply the vertex count, edge triples, a -1 sentinel and the source vertex.

```sh
printf '3\n0 1 3\n1 2 2\n0 2 9\n-1\n0\n' | java -cp out routing.dijkstra.Main
```

The cheapest path from 0 to 2 costs 5 through vertex 1, compared with 9 for the direct edge. The Bellman–Ford example uses a fixed graph and does not detect negative cycles. [Graph exercises](graph/) cover additional traversal problems.
