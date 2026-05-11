.PHONY: build test lint install clean

build:
	go build -o bin/stayntouch-pp-cli ./cmd/stayntouch-pp-cli

test:
	go test ./...

lint:
	golangci-lint run

install:
	go install ./cmd/stayntouch-pp-cli

clean:
	rm -rf bin/

build-mcp:
	go build -o bin/stayntouch-pp-mcp ./cmd/stayntouch-pp-mcp

install-mcp:
	go install ./cmd/stayntouch-pp-mcp

build-all: build build-mcp
