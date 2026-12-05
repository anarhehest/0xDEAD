#!/usr/bin/env python3
"""
Reference client for the 0xDEAD protocol.

Stdlib only. Mirrors ./bin/deadcat: ping, echo, fortune, raw, help, exit.
"""

import argparse
import binascii
import socket
import struct
import sys
import time

MAGIC = 0xDEAD
VERSION = 0x03
DEFAULT_PORT = 0xDEAD
REQUEST_TIMEOUT = 5.0

OP_PING = 0x01
OP_PONG = 0x02
OP_ECHO = 0x10
OP_FORTUNE = 0x42
OP_ERROR = 0xEE
OP_BYE = 0xFF

HEADER_FMT = ">HBBH" # Magic, Version, OpCode, Length (6 bytes)
CRC_FMT = ">H"       # Checksum (2 bytes)

HELP = """Available commands:
  ping              - Send 0x01 (PING) and measure RTT
  echo <text>       - Send 0x10 (ECHO) with payload and get it reversed
  fortune           - Send 0x42 (FORTUNE) to get a quote
  raw <hex> [text]  - Send custom OpCode (e.g. "raw 99 test")
  help              - Show this message
  exit / quit       - Send 0xFF (RIP) and disconnect"""


class ProtocolError(Exception):
    pass


def pack(op: int, payload: bytes = b"") -> bytes:
    if len(payload) > 0xFFFF:
        raise ValueError("payload too large")
    prefix = struct.pack(HEADER_FMT, MAGIC, VERSION, op, len(payload))
    crc = binascii.crc_hqx(prefix + payload, 0xFFFF)
    return prefix + struct.pack(CRC_FMT, crc) + payload


def _recv_exact(sock: socket.socket, n: int) -> bytes:
    buf = b""
    while len(buf) < n:
        chunk = sock.recv(n - len(buf))
        if not chunk:
            raise ConnectionError("connection closed by peer")
        buf += chunk
    return buf


def unpack(sock: socket.socket) -> tuple[int, bytes]:
    raw = _recv_exact(sock, 8)
    magic, ver, op, length = struct.unpack(HEADER_FMT, raw[:6])
    (want_crc,) = struct.unpack(CRC_FMT, raw[6:8])

    if magic != MAGIC or ver != VERSION:
        raise ProtocolError(f"bad magic/version: 0x{magic:04X}/0x{ver:02X}")

    payload = _recv_exact(sock, length) if length else b""
    prefix = struct.pack(HEADER_FMT, magic, ver, op, length)
    got_crc = binascii.crc_hqx(prefix + payload, 0xFFFF)
    if got_crc != want_crc:
        raise ProtocolError(f"crc mismatch: got 0x{got_crc:04X}, want 0x{want_crc:04X}")
    return op, payload


def _expect(got: int, want: int, what: str) -> None:
    if got != want:
        raise ProtocolError(f"expected {what} (0x{want:02X}), got 0x{got:02X}")


def execute(sock: socket.socket, line: str, show_hex: bool) -> bool:
    parts = line.strip().split(" ", 1)
    cmd = parts[0].lower()
    arg = parts[1] if len(parts) > 1 else ""

    if cmd == "":
        return True
    if cmd in ("help", "?"):
        print(HELP)
        return True
    if cmd in ("quit", "exit", "rip"):
        try:
            sock.sendall(pack(OP_BYE))
        except OSError:
            pass
        print("[*] sent 0xFF (RIP); connection closed")
        return False
    if cmd == "ping":
        op, payload, want = OP_PING, b"", OP_PONG
    elif cmd == "echo":
        op, payload, want = OP_ECHO, arg.encode(), OP_ECHO
    elif cmd == "fortune":
        op, payload, want = OP_FORTUNE, b"", OP_FORTUNE
    elif cmd == "raw":
        sub = arg.split(" ", 1)
        try:
            op = int(sub[0], 16)
        except (ValueError, IndexError):
            print("[!] invalid hex opcode; usage: raw <hex> [payload]")
            return True
        if not 0 <= op <= 0xFF:
            print("[!] opcode out of range; must be 0x00..0xFF")
            return True
        payload = sub[1].encode() if len(sub) > 1 else b""
        want = None # raw: caller decides what to expect
    else:
        print(f"[!] unknown command {cmd}; type 'help' for list")
        return True

    start = time.monotonic()
    try:
        sock.sendall(pack(op, payload))
        resp_op, resp = unpack(sock)
    except socket.timeout:
        print(f"[!] receive error: timeout (no reply in {REQUEST_TIMEOUT:g}s)")
        return False
    except (ProtocolError, ConnectionError) as e:
        print(f"[!] receive error: {e}")
        return False

    rtt_ms = (time.monotonic() - start) * 1000
    if resp_op == OP_ERROR:
        if not resp:
            print("[!] server error: empty payload")
        else:
            code, text = resp[0], resp[1:].decode(errors="replace")
            print(f"[!] server error [0x{code:02X}]: {text}")
        return True
    if want is not None:
        try:
            _expect(resp_op, want, cmd.upper())
        except ProtocolError as e:
            print(f"[!] {e}")
            return True # report, but keep the session alive

    print(f"[OpCode: 0x{resp_op:02X} | {len(resp)} bytes | {rtt_ms:.2f} ms]")
    if resp:
        print(f" Text: {resp.decode(errors='replace')}")
        if show_hex:
            print(f" Hex: {resp.hex()}")
    return True


def main() -> int:
    ap = argparse.ArgumentParser(description="0xDEAD protocol reference client")
    ap.add_argument("--host", default="127.0.0.1")
    ap.add_argument("--port", type=int, default=DEFAULT_PORT)
    ap.add_argument("--cmd", default="", help="run single command and exit")
    ap.add_argument("--hex", action="store_true", help="print payload in hex")
    args = ap.parse_args()

    try:
        sock = socket.create_connection((args.host, args.port), timeout=REQUEST_TIMEOUT)
    except OSError as e:
        print(f"[!] failed to connect to {args.host}:{args.port}: {e}")
        return 1

    with sock:
        sock.settimeout(REQUEST_TIMEOUT)

        if args.cmd:
            if execute(sock, args.cmd, args.hex):
                try:
                    sock.sendall(pack(OP_BYE))
                except OSError:
                    pass
            return 0

        print(f"connected to 0xDEAD server at {args.host}:{args.port}\ntype 'help' for commands\n")
        try:
            for line in sys.stdin:
                if not execute(sock, line, args.hex):
                    return 0
            try:
                sock.sendall(pack(OP_BYE))
                print("\n[*] EOF received; sent 0xFF (RIP)")
            except OSError:
                pass
        except KeyboardInterrupt:
            print()
            try:
                sock.sendall(pack(OP_BYE))
            except OSError:
                pass
    return 0


if __name__ == "__main__":
    sys.exit(main())
