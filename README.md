# 0xDEAD Protocol (DEADP)

A minimal binary TCP protocol on port **57005** (`0xDEAD`) with an 8-byte Big-Endian header, CRC-16 checksums, and an interactive CLI client (`deadcat`), built in Go *just for fun*.

```bash
make build && ./bin/dead-server   # start server
./bin/deadcat --hex               # start CLI client
```
