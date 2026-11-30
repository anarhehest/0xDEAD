BINARY_DIR = bin
SERVER_BIN = $(BINARY_DIR)/dead-server
CLIENT_BIN = $(BINARY_DIR)/deadcat

.PHONY: all build run-server run-client test vet clean help

all: test build

build:
	@mkdir -p $(BINARY_DIR)
	go build -o $(SERVER_BIN) ./cmd/server
	go build -o $(CLIENT_BIN) ./cmd/client

run-server:
	go run ./cmd/server

run-client:
	go run ./cmd/client --hex

test:
	go test -v -race -cover ./...

vet:
	go vet ./...

clean:
	rm -rf $(BINARY_DIR) coverage.out

help:
	@grep -E '^## ' Makefile | sed -e 's/## //' | column -t -s ':'
