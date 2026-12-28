"""HTTP contract tests against running servers. Run python tests/http_tests.py from the project root."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing, ExitStack
import json
from pathlib import Path
import sqlite3
import sys
from tempfile import TemporaryDirectory
from threading import Barrier
import time
import unittest

from http_client import ROOT, SERVERS, PASSWORDS, TICKETS, connection, encode, launch, login, request

FORM = dict(title="Adjust the gate", site="Café 2", priority="normal",
            owner="Bianca", description="Check the spring.")
EDIT = dict(FORM, status="doing", version=1)
MAX_INT = 9007199254740991


def event(ticket, action, actor="admin"):
    fields = {key: ticket[key] for key in EDIT}
    return dict(fields, action=action, actor=actor, at=ticket["updated_at"])


class Contract(unittest.TestCase):
    server = None

    def setUp(self):
        temp = self.enterContext(TemporaryDirectory(prefix="test-oncall-", dir=ROOT))
        self.db = Path(temp) / "oncall.db"
        self.process = self.enterContext(ExitStack())
        self.restart()

    def restart(self):
        self.process.close()
        self.port = self.process.enter_context(launch(self.server, self.db))
        self.token = login(self.port)

    def api(self, method, path, data=None, expected=200):
        return request(self.port, method, path, data, self.token, expected)

    def create(self, fields=FORM):
        result = self.api("POST", TICKETS, fields, 201)
        self.assertEqual(set(result), {"ticket"})
        return result["ticket"]

    def items(self):
        return self.api("GET", TICKETS)["items"]

    def check_ticket(self, row):
        self.assertEqual(set(row), set(EDIT) | {"id", "created_at", "updated_at", "urgent"})
        for key in ("id", "version", "created_at", "updated_at"):
            self.assertIs(type(row[key]), int)
            self.assertGreater(row[key], 0)
        self.assertLessEqual(row["created_at"], row["updated_at"])
        self.assertLessEqual(row["updated_at"], int(time.time()))
        urgent = row["status"] != "done" and (
            row["priority"] == "high" or int(time.time()) - row["created_at"] >= 3600)
        self.assertIs(row["urgent"], urgent)

    def test_static_assets(self):
        for route, file in [("/", "index.html"), ("/app.js", "app.js"), ("/style.css", "style.css")]:
            with connection(self.port) as client:
                client.request("GET", route)
                response = client.getresponse()
                self.assertEqual(response.status, 200)
                self.assertEqual(response.read(), (ROOT / "web" / file).read_bytes())
        with connection(self.port) as client:
            client.request("GET", "/config.json")
            self.assertEqual(client.getresponse().status, 404)

    def test_authentication(self):
        for user, password in [("admin", "oncall-admin"), ("admin", PASSWORDS["viewer"]),
                               ("unknown", PASSWORDS["admin"])]:
            request(self.port, "POST", "/api/login", dict(user=user, password=password), expected=401)
        for method, path, data in [
            ("GET", "/api/config", None), ("GET", TICKETS, None), ("GET", TICKETS + "/1", None),
            ("POST", TICKETS, FORM), ("PUT", TICKETS + "/1", EDIT),
            ("DELETE", TICKETS + "/1", {"version": 1}), ("POST", "/api/logout", {})
        ]:
            request(self.port, method, path, data, expected=401)
        request(self.port, "GET", TICKETS, token="a" * 64, expected=401)
        second = login(self.port)
        self.assertNotEqual(self.token, second)
        self.assertIs(self.api("POST", "/api/logout", {})["ok"], True)
        self.api("GET", TICKETS, expected=401)
        self.api("POST", "/api/logout", {}, 401)
        request(self.port, "GET", TICKETS, token=second)

    def test_login_fields(self):
        valid = dict(user="admin", password=PASSWORDS["admin"])
        for body in ({}, {"user": "admin"}, {"password": "x"}, dict(valid, user=1),
                     dict(valid, password=False), dict(valid, extra=1), [], b"{"):
            request(self.port, "POST", "/api/login", body, expected=400)

    def test_viewer(self):
        before = self.items()
        self.token = login(self.port, "viewer")
        self.assertEqual(self.api("GET", "/api/config"),
                         json.loads((ROOT / "web/config.json").read_text(encoding="utf-8")))
        self.api("GET", TICKETS + "/1")
        self.api("POST", TICKETS, FORM, 403)
        self.api("PUT", TICKETS + "/1", EDIT, 403)
        self.api("DELETE", TICKETS + "/1", {"version": 1}, 403)
        self.assertEqual(self.items(), before)

    def test_demo_urgency(self):
        rows = self.items()
        self.assertEqual({x["id"] for x in rows}, set(range(1, 9)))
        self.assertEqual(len(rows), 8)
        for row in rows:
            self.check_ticket(row)
            detail = self.api("GET", f'{TICKETS}/{row["id"]}')
            self.assertEqual(detail, dict(ticket=row, history=[event(row, "create", "demo")]))

    def test_lifecycle_history(self):
        start = int(time.time())
        row = self.create()
        self.check_ticket(row)
        self.assertGreaterEqual(row["created_at"], start)
        self.assertEqual(row["created_at"], row["updated_at"])
        self.assertEqual(row, dict(row, **FORM, version=1, status="open", urgent=False))
        path = f'{TICKETS}/{row["id"]}'
        history = [event(row, "create")]
        for status in ("doing", "done", "open"):
            fields = dict(FORM, title="Check the shutoff valve", site="Break room", description="Third floor",
                          status=status, owner="Helena", priority="high", version=row["version"])
            new = self.api("PUT", path, fields)["ticket"]
            self.check_ticket(new)
            self.assertEqual(new, {**row, **fields, "version": row["version"] + 1,
                                   "updated_at": new["updated_at"], "urgent": status != "done"})
            self.assertGreaterEqual(new["updated_at"], row["updated_at"])
            history.insert(0, event(new, "update"))
            self.assertEqual(self.api("GET", path), dict(ticket=new, history=history))
            self.assertIn(new, self.items())
            row = new

    def test_archive(self):
        row = self.create()
        path = f'{TICKETS}/{row["id"]}'
        self.assertIs(self.api("DELETE", path, {"version": 1})["ok"], True)
        self.assertNotIn(row["id"], [x["id"] for x in self.items()])
        self.api("GET", path, expected=404)
        self.api("PUT", path, EDIT, 404)
        self.api("DELETE", path, {"version": 2}, 404)
        with closing(sqlite3.connect(f"{self.db.as_uri()}?mode=ro", uri=True)) as db:
            events = db.execute("SELECT action,actor,version FROM events WHERE ticket_id=? "
                                "ORDER BY version", (row["id"],)).fetchall()
            self.assertEqual(events, [("create", "admin", 1), ("archive", "admin", 2)])

    def test_not_found(self):
        for suffix in ["/0", "/01", "/-1", "/+1", "/1.0", "/x", "/1/2", f"/{MAX_INT + 1}"]:
            self.api("GET", TICKETS + suffix, expected=404)
        missing = f"{TICKETS}/{MAX_INT}"
        self.api("GET", missing, expected=404)
        self.api("PUT", missing, EDIT, 404)
        self.api("DELETE", missing, {"version": 1}, 404)
        self.api("GET", "/api/missing", expected=404)
        self.api("PATCH", TICKETS, {}, 404)

    def test_unicode_limits_and_trim(self):
        fields = dict(FORM, title="💡" * 100, site="ç" * 80, owner="工" * 60, description="🪛" * 1000)
        row = self.create({k: " \t" + v + " \n" for k, v in fields.items()})
        self.assertEqual(row, dict(row, **fields))
        row = self.create(dict(FORM, title="Café's \"B\" <1>", site="A", owner=" ", description=""))
        self.assertEqual(row["owner"], "")
        self.assertEqual(row["description"], "")
        self.assertEqual(row["title"], "Café's \"B\" <1>")

    def test_invalid_fields(self):
        path = TICKETS + "/1"
        original = self.items()
        for method, route, body in [("POST", TICKETS, FORM), ("PUT", path, EDIT),
                                    ("DELETE", path, {"version": 1})]:
            for key in body:
                self.api(method, route, {k: v for k, v in body.items() if k != key}, 400)
            self.api(method, route, dict(body, extra="x"), 400)
            if method != "DELETE":
                for key, bad in {
                    "title": ["", "  ", "💡" * 101, None, "A\0B"], "site": ["", "山" * 81, True],
                    "owner": ["x" * 61, []], "description": ["a" * 1001, {}],
                    "priority": ["urgent", 1]
                }.items():
                    for value in bad:
                        self.api(method, route, {**body, key: value}, 400)
        self.api("POST", TICKETS, dict(FORM, status="open"), 400)
        for status in ("closed", False):
            self.api("PUT", path, dict(EDIT, status=status), 400)
        self.assertEqual(self.items(), original)

    def test_body_limit_and_json(self):
        self.api("GET", TICKETS, {}, 400)
        for raw in (b"", b"null", b"[]", b"{", b"true", encode(FORM) + b"{}"):
            self.api("POST", TICKETS, raw, 400)
        self.api("POST", TICKETS, encode(FORM).replace(b"Bianca", b"Bianca\xff"), 400)
        exact = encode(FORM).ljust(16384)
        self.api("POST", TICKETS, exact + b" ", 413)
        self.api("POST", TICKETS, exact, 201)
        self.assertEqual(len(self.items()), 9)

    def test_versions(self):
        path = TICKETS + "/1"
        before = self.api("GET", path)
        for method, fields in [("PUT", EDIT), ("DELETE", {})]:
            for value in (True, None, -1, 0, 1.5, "1", MAX_INT + 1):
                self.api(method, path, dict(fields, version=value), 400)
            self.api(method, path, dict(fields, version=MAX_INT), 409)
        self.assertEqual(self.api("GET", path), before)
        result = self.api("PUT", path, dict(EDIT, version=1.0))["ticket"]
        self.api("PUT", path, EDIT, 409)
        self.api("DELETE", path, {"version": 1}, 409)
        self.assertEqual(self.api("GET", path), dict(ticket=result, history=[
            event(result, "update"), *before["history"]]))

    def test_concurrent_writers(self):
        path = f'{TICKETS}/{self.create()["id"]}'
        gate = Barrier(8, timeout=10)

        def put(index):
            fields = dict(EDIT, owner=f"Person {index}")
            gate.wait()
            result = self.api("PUT", path, fields, (200, 409))
            if "ticket" in result:
                self.assertEqual(result["ticket"]["owner"], fields["owner"])
            return result

        with ThreadPoolExecutor(max_workers=8) as pool:
            responses = list(pool.map(put, range(8)))
        winners = [r["ticket"] for r in responses if "ticket" in r]
        self.assertEqual(len(winners), 1)
        self.assertEqual(responses.count({"error": "conflict"}), 7)
        detail = self.api("GET", path)
        self.assertEqual(detail["ticket"], winners[0])
        self.assertEqual([e["version"] for e in detail["history"]], [2, 1])

    def test_transaction_rollback(self):
        path = TICKETS + "/1"
        before = self.api("GET", path)
        # FAIL leaves earlier changes pending until an explicit ROLLBACK.
        with closing(sqlite3.connect(self.db)) as db:
            db.execute("CREATE TRIGGER fail_test BEFORE INSERT ON events BEGIN "
                       "SELECT RAISE(FAIL, 'history insert failed'); END")
            self.api("PUT", path, EDIT, 500)
            self.assertEqual(self.api("GET", path), before)
            db.execute("DROP TRIGGER fail_test")
        self.assertEqual(self.api("PUT", path, EDIT)["ticket"]["version"], 2)

    def test_restart(self):
        path = f'{TICKETS}/{self.create()["id"]}'
        self.api("PUT", path, EDIT)
        self.api("DELETE", TICKETS + "/1", {"version": 1})
        before, rows, old = self.api("GET", path), self.items(), self.token
        self.restart()
        request(self.port, "GET", TICKETS, token=old, expected=401)
        self.assertEqual(self.api("GET", path), before)
        self.assertEqual(self.items(), rows)
        self.api("GET", TICKETS + "/1", expected=404)
        with closing(sqlite3.connect(f"{self.db.as_uri()}?mode=ro", uri=True)) as db:
            self.assertEqual(db.execute("PRAGMA journal_mode").fetchone(), ("wal",))
            self.assertEqual(db.execute("PRAGMA integrity_check").fetchone(), ("ok",))
            self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(), [])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--server", choices=SERVERS, action="append")
    parser.add_argument("--output", type=Path, default=ROOT / "artifacts/local")
    args = parser.parse_args()
    report = {}
    for server in args.server or SERVERS:
        print(f"HTTP • {server}", flush=True)
        Contract.server = server
        loader = unittest.defaultTestLoader
        cases = dict.fromkeys(loader.getTestCaseNames(Contract), "ok")
        result = unittest.TextTestRunner(verbosity=1).run(loader.loadTestsFromTestCase(Contract))
        for case, trace in result.errors + result.failures:
            cases[case.id().split(".")[-1]] = trace.splitlines()[-1][:300]
        report[server] = {"passed": list(cases.values()).count("ok"), "total": len(cases), "cases": cases}
    args.output.mkdir(parents=True, exist_ok=True)
    name = "http_tests" + ("_" + "_".join(args.server) if args.server else "") + ".json"
    (args.output / name).write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    return int(any(v["passed"] != v["total"] for v in report.values()))


if __name__ == "__main__":
    sys.exit(main())
