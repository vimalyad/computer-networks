# HTTP over TCP

After compiling the Java examples, start the [HTTP server](http/) from the repository root with `java -cp out network.http.Main`. Its static content lives in [Server/resources](http/Server/resources/).

In a separate terminal compare the status, headers and content for an existing file and a missing file.

```sh
curl -i http://127.0.0.1:8080/index.html
curl -i http://127.0.0.1:8080/missing.html
```

Stop the local server with Ctrl+C.
