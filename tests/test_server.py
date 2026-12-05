import socket
import time

import pytest

from deadcat import (
    OP_BYE, OP_ECHO, OP_ERROR, OP_FORTUNE, OP_PING, OP_PONG,
    pack, unpack,
)


def _connect(server):
    host, port, _ = server
    s = socket.create_connection((host, port), timeout=5)
    s.settimeout(5)
    return s


def test_ping(server):
    with _connect(server) as s:
        s.sendall(pack(OP_PING))
        op, body = unpack(s)
        assert op == OP_PONG
        assert body == b"ALIVE"


def test_echo_reverses_bytes(server):
    with _connect(server) as s:
        s.sendall(pack(OP_ECHO, b"hello"))
        op, body = unpack(s)
        assert op == OP_ECHO
        assert body == b"olleh"


def test_fortune_returns_known_quote(server):
    known = {
        b"There is no place like 127.0.0.1",
        b"0xDEAD beef is better than raw packets.",
        b"To err is human; to really foul things up requires root.",
    }
    with _connect(server) as s:
        s.sendall(pack(OP_FORTUNE))
        op, body = unpack(s)
        assert op == OP_FORTUNE
        assert body in known


def test_unknown_opcode_returns_structured_error(server):
    with _connect(server) as s:
        s.sendall(pack(0x99, b"x"))
        op, body = unpack(s)
        assert op == OP_ERROR
        assert len(body) >= 1, "error payload must include a code byte"
        assert body[0] == 0x01, f"expected ErrUnknownOpcode (0x01), got 0x{body[0]:02X}"
        assert body[1:] == b"UNKNOWN_OPCODE"


def test_bye_closes_connection(server):
    with _connect(server) as s:
        s.sendall(pack(OP_BYE))
        assert s.recv(1) == b""


def test_corrupt_crc_closes_connection(server):
    with _connect(server) as s:
        good = pack(OP_PING)
        bad = good[:6] + b"\x00\x00" + good[8:]  # zero out CRC
        s.sendall(bad)
        # server must close, not reply with garbage
        assert s.recv(1) == b""


@pytest.mark.slow
def test_idle_timeout(server):
    """The v2 idleTimeout: silent client dropped after ~30s."""
    with _connect(server) as s:
        s.settimeout(40)
        assert s.recv(1) == b""  # server closed without sending anything


def test_conn_limit(request):
    # Start a server with a tiny cap
    import subprocess, socket
    from pathlib import Path
    import pytest

    ROOT = Path(__file__).resolve().parent.parent
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    proc = subprocess.Popen(
        [str(ROOT / "bin" / "dead-server"),
         "-addr", f"127.0.0.1:{port}",
         "-max-conns", "2", "-max-conns-per-ip", "2"],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE,
    )
    request.addfinalizer(lambda: (proc.terminate(), proc.wait()))
    import time; time.sleep(0.2)

    a = socket.create_connection(("127.0.0.1", port), timeout=2)
    b = socket.create_connection(("127.0.0.1", port), timeout=2)
    try:
        with pytest.raises((ConnectionResetError, ConnectionAbortedError)):
            c = socket.create_connection(("127.0.0.1", port), timeout=2)
            c.sendall(pack(OP_PING))
            c.recv(1)  # server closed immediately after accept
    finally:
        a.close(); b.close()


def test_sigterm_closes_active_connection(server):
    import signal
    host, port, proc = server
    s = _connect(server)
    proc.send_signal(signal.SIGTERM)
    assert s.recv(1) == b""
    assert proc.wait(timeout=5) == 0, "server should exit cleanly on SIGTERM"
    s.close()
