import socket
import subprocess
import time
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parent.parent
SERVER_BIN = ROOT / "bin" / "dead-server"


def _free_port() -> int:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@pytest.fixture(scope="session", autouse=True)
def build_server():
    subprocess.run(["make", "build"], cwd=ROOT, check=True)


@pytest.fixture
def server():
    """Start ./bin/dead-server on a free port; yield (host, port, proc)."""
    port = _free_port()
    proc = subprocess.Popen(
        [str(SERVER_BIN), "-addr", f"127.0.0.1:{port}"],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
    )
    host = "127.0.0.1"
    # wait for the listener to come up
    deadline = time.monotonic() + 3.0
    while time.monotonic() < deadline:
        try:
            with socket.create_connection((host, port), timeout=0.2):
                break
        except OSError:
            if proc.poll() is not None:
                out, err = proc.communicate()
                raise RuntimeError(f"server died: {err.decode()}")
            time.sleep(0.05)
    else:
        proc.kill()
        raise RuntimeError("server did not start in 3s")

    yield host, port, proc

    proc.terminate()
    try:
        proc.wait(timeout=2)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()

        