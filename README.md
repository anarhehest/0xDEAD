# 0xDEAD Protocol

A minimal binary TCP protocol on port **57005** (`0xDEAD`) with an 8-byte Big-Endian header, CRC-16 checksums, and an interactive CLI client (`deadcat`), built in Go *just for fun*.

Two clients ship with the repo:

- `bin/deadcat` — the Go client (primary).
- `deadcat.py` — a stdlib-only Python reference client. Same wire format, no dependencies. Useful for cross-checking the spec and as a starting point for clients in other languages.

```bash
make build && ./bin/dead-server   # start server
./bin/deadcat --hex               # start Go client
python3 deadcat.py                # start Python client
```

## Usage

### Server

```bash
./bin/dead-server                      # listens on 127.0.0.1:57005
./bin/dead-server -addr 0.0.0.0:9000   # custom bind address
```

### Client

```bash
./bin/deadcat --hex                    # interactive REPL
./bin/deadcat --cmd ping               # one-shot, exit
./bin/deadcat --host 10.0.0.5 --port 9000
```

Inside the REPL:

```
ping              - Send 0x01 (PING) and measure RTT
echo <text>       - Send 0x10 (ECHO) with payload and get it reversed
fortune           - Send 0x42 (FORTUNE) to get a quote
raw <hex> [text]  - Send custom OpCode (e.g. "raw 99 test")
help              - Show this message
exit / quit       - Send 0xFF (RIP) and disconnect
```

The Python client supports the same commands via --cmd and the REPL.

## Wire format

> **Breaking change in v2.** v1 computed CRC over the payload only; v2 covers the 6-byte header prefix as well, so v1 and v2 peers are not wire-compatible. Mixed versions fail fast on the version check.

```
Offset  Size  Field     Notes
0       2     Magic     always 0xDEAD
2       1     Version   0x02
3       1     OpCode    see table below
4       2     Length    payload length in bytes, ≤ 0xFFFF
6       2     Checksum  CRC-16/CCITT-FALSE (poly=0x1021, init=0xFFFF) over prefix[0:6] || payload
8       N     Payload   up to 65535 bytes
```

The checksum covers the 6-byte header prefix (everything except the checksum field itself) plus the payload. This catches corruption of OpCode and Length, not just the body — corrupt Length would otherwise desynchronize the stream parser.

## OpCodes
```
Code	Name      Direction         Payload
0x01	PING      client → server   -
0x02	PONG      server → client   ALIVE
0x10	ECHO      both              text; server reverses bytes (not runes)
0x42	FORTUNE   client → server   - (server replies with a quote)
0xEE	ERROR     server → client   error text
0xFF	BYE (RIP) client → server   - (graceful close)
```

Unknown opcodes receive 0xEE with body UNKNOWN_OPCODE.

## Timeouts

* server: 30s idle read timeout; exceeding it closes the connection.
* client: 5s write + read timeout per request.

## Testing

Go unit tests (protocol round-trip, CRC properties, wire layout, corrupted headers):

```bash
make test
```

Black-box tests against a real server process (accept loop, idle timeout, corrupted CRC, unknown opcodes):

```bash
python3 -m venv .venv && source .venv/bin/activate
pip install pytest hypothesis
make build
pytest -v                # all, ~30s (includes idle-timeout test)
pytest -v -m "not slow"  # fast subset, ~1s
```

## Project layout

```
cmd/server/       Go server binary
cmd/client/       Go client binary (deadcat)
pkg/dead/         Protocol implementation: framing, CRC, Read/Write
deadcat.py        Python reference client (stdlib only)
tests/            Pytest black-box tests
```

## Make targets

```bash
make            # test + build
make build      # build bin/dead-server and bin/deadcat
make test       # go test -race -cover
make test-py    # pytest against a running server
make vet        # go vet
make clean      # remove bin/, coverage.out
make help       # list all targets
```
