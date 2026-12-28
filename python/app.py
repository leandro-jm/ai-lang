"""OnCall business rules and routes."""
import json
import re
from pathlib import Path
from time import time


class Error(Exception):
    """HTTP status and public error code."""


CONFIG = json.loads(Path("web/config.json").read_bytes())
MAX_ID = 9_007_199_254_740_991
TEXT = {"title": (1, 100), "site": (1, 80), "owner": (0, 60), "description": (0, 1000)}
CHOICES = {"priority": ("normal", "high"), "status": ("open", "doing", "done")}
CREATE = ("title", "site", "priority", "owner", "description")


def fields(data, *names):
    if not isinstance(data, dict) or data.keys() != set(names):
        raise Error(400, "invalid")
    for name in names:
        value = data[name]
        if name == "version":
            if type(value) not in (int, float) or not 1 <= value <= MAX_ID or int(value) != value:
                raise Error(400, "invalid")
            data[name] = int(value)
            continue
        if not isinstance(value, str) or re.search(r"[\x00\ud800-\udfff]", value):
            raise Error(400, "invalid")
        if name in ("user", "password"):
            continue
        data[name] = value = value.strip()
        if name in TEXT:
            lo, hi = TEXT[name]
            if not lo <= len(value) <= hi:
                raise Error(400, "invalid")
        elif value not in CHOICES[name]:
            raise Error(400, "invalid")
    return tuple(data[key] for key in names)


def ticket(row, now):
    row["urgent"] = row["status"] != "done" and (
        row["priority"] == "high" or now - row["created_at"] >= 60 * CONFIG["urgentMinutes"]
    )
    return row


def get(db, key, now):
    rows = db.rows("get", key)
    if not rows:
        raise Error(404, "not_found")
    return ticket(rows[0], now)


def admin(user):
    if user != "admin":
        raise Error(403, "forbidden")


def handle(req, path):
    method = req.command
    if method == "POST" and path == "/api/login":
        user, password = fields(req.json(), "user", "password")
        return 200, {"token": req.sessions.login(user, password), "user": user}

    user = req.sessions.user(req.token)
    if method == "POST" and path == "/api/logout":
        fields(req.json())
        req.sessions.logout(req.token)
        return 200, {"ok": True}
    if method == "GET" and path == "/api/config":
        return 200, CONFIG

    now = int(time())
    if path == "/api/tickets":
        if method == "GET":
            return 200, {"items": [ticket(row, now) for row in req.db.rows("list")]}
        if method == "POST":
            admin(user)
            values = fields(req.json(), *CREATE)
            with req.db.transaction(write=True):
                key = req.db.run("insert", *values, now, now, user).lastrowid
                return 201, {"ticket": get(req.db, key, now)}

    match = re.fullmatch(r"/api/tickets/([1-9][0-9]{0,15})", path)
    if not match or (key := int(match[1])) > MAX_ID:
        raise Error(404, "not_found")
    if method == "GET":
        with req.db.transaction():
            return 200, {"ticket": get(req.db, key, now), "history": req.db.rows("history", key)}
    if method not in ("PUT", "DELETE"):
        raise Error(404, "not_found")

    admin(user)
    if method == "PUT":
        *values, version = fields(req.json(), *CREATE, "status", "version")
        action = "update"
    else:
        version, = fields(req.json(), "version")
        action, values = "archive", []
    with req.db.transaction(write=True):
        changed = req.db.run(action, *values, now, user, key, version).rowcount
        if not changed:
            if not req.db.rows("get", key):
                raise Error(404, "not_found")
            raise Error(409, "conflict")
        if action == "archive":
            return 200, {"ok": True}
        return 200, {"ticket": get(req.db, key, now)}
