"""HTTP client and server lifecycle helpers for tests and benchmarks."""
from contextlib import contextmanager
from http.client import HTTPConnection, HTTPException
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
from tempfile import TemporaryFile
import time

ROOT = Path(__file__).resolve().parents[1]
SERVERS = {
    "ail": ["./bin/ailang"],
    "py": [sys.executable, "python/server.py"],
    "ts": ["node", "typescript/server.ts"],
}
PASSWORDS = {"admin": "local-test-admin", "viewer": "local-test-viewer"}
HOST = "127.0.0.1"
TICKETS = "/api/tickets"
ERRORS = {400: "invalid", 401: "unauthorized", 403: "forbidden", 404: "not_found",
          409: "conflict", 413: "too_large", 500: "internal"}


def require(condition, message):
    if not condition:
        raise AssertionError(message)


def encode(data):
    return json.dumps(data, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode()


def headers(token=None):
    result = {"Content-Type": "application/json"}
    if token is not None:
        result["Authorization"] = f"Bearer {token}"
    return result


def validate(response, body, expected, context):
    require(response.version == 11, f"{context} requires HTTP/1.1")
    require(response.getheader("Access-Control-Allow-Origin") is None, "CORS is enabled")
    require(response.getheader("Content-Type", "").split(";")[0] == "application/json",
            f"{context} did not return application/json ({response.status})")
    data = json.loads(body.decode("utf-8"))
    require(type(data) is dict, f"{context} must return a JSON object")
    statuses = expected if isinstance(expected, tuple) else (expected,)
    require(response.status in statuses, f"{context} HTTP {response.status}, expected {expected}")
    if response.status in ERRORS:
        require(data == {"error": ERRORS[response.status]}, f"{context} returned an unexpected error {data}")
    return data


@contextmanager
def connection(port):
    conn = HTTPConnection(HOST, port, timeout=10)
    try:
        yield conn
    finally:
        conn.close()


def request(port, method, path, data=None, token=None, expected=200):
    body = data if isinstance(data, bytes) or data is None else encode(data)
    with connection(port) as conn:
        conn.request(method, path, body=body, headers=headers(token))
        response = conn.getresponse()
        return validate(response, response.read(), expected, f"{method} {path}")


def login(port, user="admin"):
    result = request(port, "POST", "/api/login", {"user": user, "password": PASSWORDS[user]})
    require(set(result) == {"user", "token"} and result["user"] == user, "Unexpected login response")
    require(re.fullmatch("[0-9a-fA-F]{64}", result["token"]), "Invalid token format")
    return result["token"]


@contextmanager
def launch(server, db_path):
    """Start one server on loopback. The readiness check runs outside the timed interval."""
    with socket.socket() as probe:
        probe.bind((HOST, 0))
        port = probe.getsockname()[1]
    env = dict(os.environ, PORT=str(port), DB_PATH=str(db_path.resolve()), PYTHONDONTWRITEBYTECODE="1",
               ADMIN_PASSWORD=PASSWORDS["admin"], VIEWER_PASSWORD=PASSWORDS["viewer"])
    with TemporaryFile() as log:
        proc = subprocess.Popen(SERVERS[server], env=env, cwd=ROOT,
                                stdout=log, stderr=subprocess.STDOUT)
        try:
            deadline = time.monotonic() + 15
            while proc.poll() is None and time.monotonic() < deadline:
                try:
                    request(port, "GET", TICKETS, expected=401)
                    break
                except (OSError, HTTPException):
                    time.sleep(0.02)
            else:
                log.seek(0)
                raise RuntimeError(f"{server} failed to start\n{log.read()[-2000:].decode(errors='replace')}")
            require(db_path.is_file(), "The server ignored DB_PATH")
            yield port
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=4)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
