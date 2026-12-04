BINARY_DIR = bin
SERVER_BIN = $(BINARY_DIR)/dead-server
CLIENT_BIN = $(BINARY_DIR)/deadcat

.PHONY: all build run-server run-client test vet clean help

all: test build

build: ## Build server and client binaries into bin/
	@mkdir -p $(BINARY_DIR)
	go build -o $(SERVER_BIN) ./cmd/server
	go build -o $(CLIENT_BIN) ./cmd/client

run-server: ## Run the server (go run)
	go run ./cmd/server

run-client: ## Run the interactive client with --hex
	go run ./cmd/client --hex

test: ## Run tests with -race -cover
	go test -v -race -cover ./...

test-py: ## Run the Python reference client against a running server
	python3 deadcat.py --cmd ping

vet: ## Run go vet
	go vet ./...

clean: ## Remove bin/ and coverage.out
	rm -rf $(BINARY_DIR) coverage.out

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-15s %s\n", $$1, $$2}'