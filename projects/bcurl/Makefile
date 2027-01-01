.PHONY: build test check clean

build:
	go build -o bcurl ./cmd/bcurl

test:
	go test ./...

check:
	go vet ./...
	go test -race ./...

clean:
	rm -f bcurl
