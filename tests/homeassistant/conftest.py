"""Runs the integration in Home Assistant against a real RackLume server."""

import http.cookiejar
import json
import os
import pathlib
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request

import pytest

ROOT = pathlib.Path(__file__).parents[2]
sys.path.insert(0, str(ROOT))
PASSWORD = "test-password-123"


class Server:
    """RackLume with demo devices, and an administrator signed in to it."""

    def __init__(self, binary, directory):
        (directory / "pw").write_text(PASSWORD)
        self.env = os.environ | {
            "RACKLUME_DATA_DIR": str(directory),
            "RACKLUME_ADMIN_PASSWORD_FILE": str(directory / "pw"),
        }
        self.binary = binary
        self.new_address()
        self.http = urllib.request.build_opener(
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())
        )

    def new_address(self):
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            address = f"127.0.0.1:{s.getsockname()[1]}"
        self.url = f"http://{address}"
        self.env["RACKLUME_LISTEN"] = address

    def start(self):
        self.proc = subprocess.Popen([self.binary], env=self.env)
        for _ in range(100):
            try:
                if self.call("GET", "/api/health")["devices"]:
                    return
            except urllib.error.URLError:
                pass
            time.sleep(0.1)
        raise RuntimeError("RackLume did not start")

    def stop(self):
        self.proc.terminate()
        self.proc.wait(10)

    def call(self, method, path, body=None):
        req = urllib.request.Request(
            self.url + path,
            method=method,
            data=None if body is None else json.dumps(body).encode(),
            headers={"X-RackLume": "1", "Content-Type": "application/json"},
        )
        with self.http.open(req, timeout=5) as r:
            return json.load(r)

    def login(self):
        self.call("POST", "/api/login", {"username": "admin", "password": PASSWORD})

    def approve(self, code):
        self.call("POST", "/api/admin/displays/pair", {"code": code})

    def displays(self):
        return self.call("GET", "/api/admin/state")["displays"] or []


@pytest.fixture(scope="session")
def binary(tmp_path_factory):
    out = tmp_path_factory.mktemp("bin") / "racklume"
    subprocess.run(
        ["go", "build", "-ldflags=-X main.version=9.9.9", "-o", out, "./cmd/racklume"],
        cwd=ROOT,
        check=True,
    )
    return out


@pytest.fixture
def server(binary, tmp_path, socket_enabled):
    s = Server(binary, tmp_path)
    s.start()
    s.login()
    yield s
    s.stop()


@pytest.fixture(autouse=True)
def _custom(enable_custom_integrations):
    pass


@pytest.fixture(autouse=True)
def _fast_polling(monkeypatch):
    """Ask about approval often, so tests are quick."""
    from custom_components.racklume.api import RackLumeClient

    real = RackLumeClient.pair_wait
    monkeypatch.setattr(RackLumeClient, "pair_wait", lambda self: real(self, 0.05))


@pytest.fixture(autouse=True, scope="session")
def mock_bluetooth_adapters():
    """Replaces the plugin's, which breaks on newer Bluetooth libraries."""
