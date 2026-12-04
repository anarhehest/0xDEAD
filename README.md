# 0xDEAD Protocol (DEAD)

A minimal binary TCP protocol on port **57005** (`0xDEAD`) with an 8-byte Big-Endian header, CRC-16 checksums, and an interactive CLI client (`deadcat`), built in Go *just for fun*.

```bash
make build && ./bin/dead-server   # start server
./bin/deadcat --hex               # start CLI client
```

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
Code	Name	    Direction	      Payload
0x01	PING	    client → server	  -
0x02	PONG	    server → client	  ALIVE
0x10	ECHO	    both	          text; server reverses bytes (not runes)
0x42	FORTUNE	    client → server	  - (server replies with a quote)
0xEE	ERROR	    server → client	  error text
0xFF	BYE (RIP)	client → server	  - (graceful close)
```

Unknown opcodes receive 0xEE with body UNKNOWN_OPCODE.

## Timeouts

* server: 30s idle read timeout; exceeding it closes the connection.
* client: 5s write + read timeout per request.
