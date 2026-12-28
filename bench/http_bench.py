"""Measure local HTTP latency with one sequential client and one SQLite database per run.

Run from the project root with python bench/http_bench.py --rounds 6 --samples 50 --warmup 10
"""
import argparse
from contextlib import closing
import csv
import ctypes
from datetime import datetime, timezone
from itertools import permutations
import json
import math
import os
from pathlib import Path
import platform
import random
import sqlite3
import statistics
import subprocess
import sys
from tempfile import TemporaryDirectory
from time import perf_counter_ns

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tests"))
from http_client import SERVERS, TICKETS, connection, encode, headers, launch, login, require, validate

OPS = ("list", "detail", "create", "update")
BASE = dict(site="Block B · Café, 2F", priority="normal", owner="Ann Bell",
            description="The café door slams shut. Adjust the spring and test the door again.")


def form(index):
    return dict(BASE, title=f"Café door repair {index:06d}")


class Client:
    def __init__(self, port, conn):
        self.conn = conn
        self.headers = headers(login(port))
        self.conn.connect()
        self.socket = self.conn.sock
        self.rows = []

    def call(self, method, path, payload=None, op=None, sample=0):
        data = encode(payload) if payload is not None else None
        start = perf_counter_ns()
        self.conn.request(method, path, data, self.headers)
        response = self.conn.getresponse()
        body = response.read()
        elapsed = perf_counter_ns() - start
        require(self.conn.sock is self.socket, "The server closed the HTTP/1.1 connection")
        expected = 201 if method == "POST" else 200
        result = validate(response, body, expected, f"{method} {path}")
        if op:
            self.rows.append(dict(operation=op, sample=sample, method=method, path=path,
                                  status=response.status, request_bytes=len(data or b""),
                                  response_bytes=len(body), elapsed_ns=elapsed))
        return result

    def pair(self, index, sample=0):
        fields = form(index)
        created = self.call("POST", TICKETS, fields, "create" if sample else None, sample)["ticket"]
        key = created["id"]
        require(created == dict(created, **fields, version=1, status="open", urgent=False),
                "POST returned incorrect fields")
        edit = dict(fields, owner="Lee Brown", status="doing", version=1)
        updated = self.call("PUT", f"{TICKETS}/{key}", edit,
                            "update" if sample else None, sample)["ticket"]
        require(updated == {**created, **edit, "version": 2, "updated_at": updated["updated_at"]},
                "PUT returned incorrect fields")
        return key

    def run(self, warmup, samples):
        # Give the first new ticket three events. Keep both read responses stable.
        for index in range(1, 93):
            self.call("POST", TICKETS, form(index))
        path = TICKETS + "/9"
        for version, status in enumerate(("doing", "done"), 1):
            self.call("PUT", path, dict(form(1), version=version, status=status))
        for index in range(1, warmup + 1):
            key = self.pair(92 + index)
            self.call("DELETE", f"{TICKETS}/{key}", {"version": 2})
        listing = self.call("GET", TICKETS)
        detail = self.call("GET", path)
        require(len(listing["items"]) == 100 and len(detail["history"]) == 3, "Invalid benchmark workload")
        for index in range(1 - warmup, samples + 1):
            rows = self.call("GET", TICKETS, op="list" if index > 0 else None, sample=index)
            ticket = self.call("GET", path, op="detail" if index > 0 else None, sample=index)
            require(rows == listing and ticket == detail, "Response changed during the read phase")
        keys = []
        for index in range(1, samples + 1):
            keys.append(self.pair(92 + warmup + index, index))
        return keys


def verify_commits(db_path, keys):
    # After shutdown, a new connection must see the writes and event history.
    with closing(sqlite3.connect(f"{db_path.as_uri()}?mode=ro", uri=True)) as db:
        require(db.execute("PRAGMA journal_mode").fetchone() == ("wal",), "SQLite is not in WAL mode")
        actual = db.execute("""
            SELECT t.id, t.version, t.status, t.owner, e.action, e.version
            FROM tickets AS t JOIN events AS e ON e.ticket_id=t.id
            WHERE t.archived=0 AND t.id>=? ORDER BY t.id, e.version
        """, (keys[0],)).fetchall()
        expected = [(key, 2, "doing", "Lee Brown", action, version)
                    for key in keys for version, action in [(1, "create"), (2, "update")]]
        require(actual == expected, "Missing writes or history after the server stopped")


def measure(server, warmup, samples):
    with TemporaryDirectory(dir=ROOT, prefix="bench-oncall-") as tmp:
        db = Path(tmp) / "oncall.db"
        with launch(server, db) as port, connection(port) as conn:
            client = Client(port, conn)
            keys = client.run(warmup, samples)
        verify_commits(db, keys)
        return client.rows


def stats(rows):
    values = sorted(row["elapsed_ns"] / 1e6 for row in rows)
    n = len(values)
    result = dict(n=n, p50_ms=statistics.median(values), p95_ms=values[math.ceil(.95 * n) - 1],
                  mean_ms=statistics.fmean(values), min_ms=values[0], max_ms=values[-1])
    for column in ("request_bytes", "response_bytes"):
        result[column + "_min"] = min(row[column] for row in rows)
        result[column + "_max"] = max(row[column] for row in rows)
    return {k: round(v, 7) if isinstance(v, float) else v for k, v in result.items()}


def orders(servers, rounds, seed):
    rng = random.Random(seed)
    permutations_list = list(permutations(servers))
    result = []
    while len(result) < rounds:
        rng.shuffle(permutations_list)
        result.extend(permutations_list)
    return result[:rounds]


def version(*cmd):
    try:
        return subprocess.check_output(cmd, text=True, timeout=5, stderr=subprocess.DEVNULL).strip()
    except (OSError, subprocess.SubprocessError):
        return None


def sqlite_ailang():
    # Use the same library name as ailang/storage/sqlite.go.
    name = {"Linux": "libsqlite3.so.0", "Darwin": "libsqlite3.dylib"}.get(platform.system())
    if name:
        try:
            info = ctypes.CDLL(name).sqlite3_libversion
            info.restype = ctypes.c_char_p
            return info().decode("ascii")
        except (OSError, AttributeError):
            pass
    return None


def metadata(args, schedule):
    binary = version("go", "version", str(ROOT / "bin/ailang"))
    return dict(
        started_utc=datetime.now(timezone.utc).isoformat(timespec="seconds"),
        os=platform.system(), release=platform.release(), machine=platform.machine(),
        logical_cpus=os.cpu_count(), python=platform.python_version(), sqlite_python=sqlite3.sqlite_version,
        node=version("node", "--version"), sqlite_node=version("node", "-p", "process.versions.sqlite"),
        go=binary.rsplit(": ", 1)[-1] if binary else None, sqlite_ailang=sqlite_ailang(),
        rounds=args.rounds, samples_per_operation_per_round=args.samples,
        warmup_per_operation=args.warmup, seed=args.seed, server_order=schedule,
        transport="HTTP/1.1 on 127.0.0.1, one persistent connection, one request at a time",
        timing="perf_counter_ns from the start of HTTPConnection.request through completion of response.read",
        excludes="startup, login, database setup, warm-up, client-side encoding and validation",
        sqlite="one temporary file per process, WAL mode, synchronous=FULL set by each server",
        load="8 seed tickets plus 92 new tickets. The write warm-up uses extra tickets that are then archived.",
        sequence="Alternating list and detail GETs (100 tickets and 3 events), followed by POST and PUT pairs (version 1→2)",
        validation="Check each status and JSON response, compare body sizes across runs and verify commits and events after shutdown.",
        percentiles="p50 is the median. p95 uses rank ceil(0.95 × n). The summary includes all samples.",
        sizes="UTF-8 bytes in HTTP bodies, excluding headers"
    )


def write_csv(path, rows):
    with path.open("w", encoding="utf-8", newline="") as f:
        writer = csv.DictWriter(f, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--rounds", type=int, default=6)
    parser.add_argument("--samples", type=int, default=50)
    parser.add_argument("--warmup", type=int, default=10)
    parser.add_argument("--seed", type=int, default=4104)
    parser.add_argument("--server", action="append", choices=SERVERS)
    parser.add_argument("--output", type=Path, default=ROOT / "artifacts/local")
    args = parser.parse_args()
    servers = args.server or list(SERVERS)
    if min(args.rounds, args.samples) < 1 or args.warmup < 0 or len(set(servers)) != len(servers):
        parser.error("Invalid arguments or duplicate server")
    schedule = orders(servers, args.rounds, args.seed)
    meta = metadata(args, schedule)
    raw, by_round = [], []
    reference = None
    for number, order in enumerate(schedule, 1):
        print(f"Round {number}/{args.rounds} • {' → '.join(order)}", flush=True)
        for position, server in enumerate(order, 1):
            rows = measure(server, args.warmup, args.samples)
            signature = [{k: v for k, v in r.items() if k != "elapsed_ns"} for r in rows]
            if reference is None:
                reference = signature
            require(signature == reference, f"Workload or body size mismatch in round {number} for {server}")
            group = dict(round=number, position=position, server=server)
            raw.extend({**group, **r} for r in rows)
            for op in OPS:
                subset = [row for row in rows if row["operation"] == op]
                require(len(subset) == args.samples, "Missing samples")
                by_round.append(dict(group, operation=op, **stats(subset)))
    results = {
        server: {op: stats([r for r in raw if r["server"] == server and r["operation"] == op])
                 for op in OPS}
        for server in servers
    }
    args.output.mkdir(parents=True, exist_ok=True)
    suffix = "_" + "_".join(args.server) if args.server else ""
    write_csv(args.output / f"http_raw{suffix}.csv", raw)
    write_csv(args.output / f"http_rounds{suffix}.csv", by_round)
    summary = args.output / f"http_summary{suffix}.json"
    summary.write_text(json.dumps(dict(metadata=meta, results=results), indent=2, ensure_ascii=False)
                       + "\n", encoding="utf-8")
    print(summary)


if __name__ == "__main__":
    main()
