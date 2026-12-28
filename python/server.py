"""Local server. Run python3 python/server.py from the project root."""
import json
import os
import re
import secrets
import sqlite3
import threading
from contextlib import closing, contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from time import monotonic

import app

DB_PATH = os.getenv("DB_PATH", "oncall.db")
LIMIT = 16_384
QUERIES = json.loads(Path("db/queries.json").read_bytes())
ASSETS = {
    "/": ("web/index.html", "text/html"),
    "/app.js": ("web/app.js", "text/javascript"),
    "/style.css": ("web/style.css", "text/css"),
}


class Database(sqlite3.Connection):
    def run(self, name, *args):
        return self.execute(QUERIES[name], args)

    def rows(self, name, *args):
        return [dict(row) for row in self.run(name, *args)]

    @contextmanager
    def transaction(self, write=False):
        with self:  # The sqlite3 context manager commits or rolls back the transaction.
            self.execute("BEGIN IMMEDIATE" if write else "BEGIN")
            yield


def connect():
    db = sqlite3.connect(DB_PATH, factory=Database, isolation_level=None)
    db.row_factory = sqlite3.Row
    db.executescript("PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL;")
    return db


class Sessions:
    def __init__(self):
        self.lock = threading.Lock()
        self.tokens = {}
        self.passwords = {
            "admin": os.getenv("ADMIN_PASSWORD", "oncall-admin").encode(),
            "viewer": os.getenv("VIEWER_PASSWORD", "oncall-viewer").encode(),
        }

    def login(self, user, password):
        if user not in self.passwords or not secrets.compare_digest(password.encode(), self.passwords[user]):
            raise app.Error(401, "unauthorized")
        token = secrets.token_hex(32)
        with self.lock:
            now = monotonic()
            while self.tokens:
                oldest = next(iter(self.tokens))
                if self.tokens[oldest][1] > now:
                    break
                del self.tokens[oldest]
            self.tokens[token] = user, now + 8 * 3600
        return token

    def user(self, token):
        with self.lock:
            user, expiry = self.tokens.get(token, (None, 0))
            if not user or expiry <= monotonic():
                self.tokens.pop(token, None)
                raise app.Error(401, "unauthorized")
            return user

    def logout(self, token):
        with self.lock:
            self.tokens.pop(token, None)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    disable_nagle_algorithm = True
    timeout = 30
    sessions = Sessions()

    def handle(self):
        with closing(connect()) as self.db:
            super().handle()

    def log_request(self, *args):
        pass

    def __getattr__(self, name):
        if name.startswith("do_"):  # The router handles unknown methods too.
            return self.dispatch
        raise AttributeError(name)

    @property
    def token(self):
        auth = self.headers.get("Authorization", "")
        return auth[7:] if auth.startswith("Bearer ") else ""

    def json(self):
        try:
            return json.loads(self.body.decode("utf-8"))
        except (ValueError, RecursionError):
            raise app.Error(400, "invalid") from None

    def chunks(self):
        def line():
            data = self.rfile.readline(4096)
            if not data.endswith(b"\r\n"):
                raise app.Error(400, "invalid")
            return data[:-2]

        body = bytearray()
        while True:
            digits = line().partition(b";")[0]
            if not re.fullmatch(rb"[0-9a-fA-F]+", digits):
                raise app.Error(400, "invalid")
            size = int(digits, 16)
            if size == 0:
                for _ in range(100):  # Discard trailing headers.
                    if not line():
                        return body
                raise app.Error(400, "invalid")
            if size > LIMIT - len(body):
                raise app.Error(413, "too_large")
            body.extend(self.rfile.read(size))
            if self.rfile.read(2) != b"\r\n":
                raise app.Error(400, "invalid")

    def read_body(self):
        lengths = self.headers.get_all("Content-Length", [])
        encodings = self.headers.get_all("Transfer-Encoding", [])
        try:
            if encodings:
                if lengths or len(encodings) != 1 or encodings[0].strip().lower() != "chunked":
                    raise app.Error(400, "invalid")
                return self.chunks()
            if not lengths:
                return b""
            digits = lengths[0].strip()
            if len(lengths) != 1 or not re.fullmatch("[0-9]+", digits):
                raise app.Error(400, "invalid")
            digits = digits.lstrip("0") or "0"
            if len(digits) > 5 or int(digits) > LIMIT:
                raise app.Error(413, "too_large")
            body = self.rfile.read(int(digits))
            if len(body) != int(digits):
                raise app.Error(400, "invalid")
            return body
        except app.Error:
            self.close_connection = True
            raise

    def dispatch(self):
        path = self.path.partition("?")[0]
        try:
            self.body = self.read_body()
            if self.body and self.command == "GET":
                raise app.Error(400, "invalid")
            if self.command == "GET" and path in ASSETS:
                filename, mime = ASSETS[path]
                return self.reply(200, Path(filename).read_bytes(), mime)
            if path != "/api" and not path.startswith("/api/"):
                raise app.Error(404, "not_found")
            status, result = app.handle(self, path)
        except app.Error as error:
            status, code = error.args
            result = {"error": code}
        except (sqlite3.Error, OSError) as error:
            self.log_error("%s", error)
            status, result = 500, {"error": "internal"}
        data = json.dumps(result, ensure_ascii=False, separators=(",", ":")).encode()
        self.reply(status, data, "application/json")

    def reply(self, status, data, mime):
        self.send_response(status)
        self.send_header("Content-Type", mime + "; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        if self.close_connection:
            self.send_header("Connection", "close")
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)


if __name__ == "__main__":
    with closing(connect()) as db:
        db.executescript(Path("db/schema.sql").read_text(encoding="utf-8"))
    address = "127.0.0.1", int(os.getenv("PORT", "8080"))
    with ThreadingHTTPServer(address, Handler) as server:
        print(f"OnCall at http://127.0.0.1:{server.server_port}", flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
