"""Audit a complete set of benchmark results offline without starting servers."""
import argparse
from collections import defaultdict
import csv
import hashlib
import json
import math
from pathlib import Path
import re
import subprocess
import sys
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "bench"))
import compact
import http_bench
import http_tests
import tokens

SERVERS = tuple(http_bench.SERVERS)
ENCODINGS = ("o200k_base", "cl100k_base", "llama3", "qwen3")


def check(condition, message):
    if not condition:
        raise ValueError(message)


def load(path):
    return json.loads(path.read_bytes())


def rows(path):
    with path.open(encoding="utf-8", newline="") as file:
        reader = csv.DictReader(file, strict=True)
        check(reader.fieldnames and len(reader.fieldnames) == len(set(reader.fieldnames)),
              f"{path.name} has missing or duplicate columns")
        return list(reader)


def workload(count, warmup):
    tickets = http_bench.TICKETS
    for i in range(1, count + 1):
        yield "list", i, "GET", tickets, "200"
        yield "detail", i, "GET", tickets + "/9", "200"
    # The first 100 tickets and all archived warm-up pairs have already used IDs.
    for i in range(1, count + 1):
        yield "create", i, "POST", tickets, "201"
        yield "update", i, "PUT", f"{tickets}/{100 + warmup + i}", "200"


def verify_timings(directory):
    report = load(directory / "http_summary.json")
    meta = report["metadata"]
    rounds, count = meta["rounds"], meta["samples_per_operation_per_round"]
    warmup, schedule = meta["warmup_per_operation"], meta["server_order"]
    check(all(type(n) is int for n in (rounds, count, warmup, meta["seed"])) and
          rounds == len(schedule) > 0 and count > 0 and warmup >= 0, "Invalid HTTP run parameters")
    orders = http_bench.orders(SERVERS, rounds, meta["seed"])
    check(schedule == [list(order) for order in orders], "HTTP server order differs from the seed")

    raw = rows(directory / "http_raw.csv")
    per_round = rows(directory / "http_rounds.csv")
    groups = rounds * len(SERVERS) * len(http_bench.OPS)
    check(len(raw) == groups * count, "Wrong number of HTTP samples")
    check(len(per_round) == groups, "Wrong number of HTTP round summaries")

    samples, summaries = iter(raw), iter(per_round)
    pooled, sizes = defaultdict(list), {}
    for number, order in enumerate(schedule, 1):
        for position, server in enumerate(order, 1):
            batch = defaultdict(list)
            group = dict(round=str(number), position=str(position), server=server)
            for op, index, method, path, status in workload(count, warmup):
                row = next(samples)
                label = f"round {number}, {server}, {op}, sample {index}"
                identity = dict(group, operation=op, sample=str(index), method=method, path=path, status=status)
                values = {k: int(row.pop(k)) for k in ("request_bytes", "response_bytes", "elapsed_ns")}
                check(row == identity, f"Unexpected HTTP sample at {label}")
                sent, received = values["request_bytes"], values["response_bytes"]
                check(values["elapsed_ns"] > 0 and received > 0 and (sent == 0 if method == "GET" else sent > 0),
                      f"Invalid timing or body size at {label}")
                check(sizes.setdefault((op, index), (sent, received)) == (sent, received),
                      f"Body sizes differ at {label}")
                batch[op].append(values)
                pooled[server, op].append(values)
            for op in http_bench.OPS:
                stats = http_bench.stats(batch[op])
                expected = dict(group, operation=op, **{k: str(v) for k, v in stats.items()})
                check(next(summaries) == expected, f"Incorrect round statistics for {number}, {server}, {op}")

    expected = {s: {op: http_bench.stats(pooled[s, op]) for op in http_bench.OPS} for s in SERVERS}
    check(report["results"] == expected, "Incorrect pooled statistics in http_summary.json")
    return len(raw)


def verify_suite(suite, name):
    cases = unittest.defaultTestLoader.getTestCaseNames(http_tests.Contract)
    check(cases and isinstance(suite, dict) and set(suite) == set(SERVERS),
          f"Missing cases or unexpected servers in {name}")
    for server, result in suite.items():
        label = f"{name} for {server}"
        check(isinstance(result["cases"], dict) and set(result["cases"]) == set(cases),
              f"Incorrect HTTP case list in {label}")
        for case, outcome in result["cases"].items():
            check(outcome == "ok", f"{case} failed in {label}")
        check(result["total"] == result["passed"] == len(cases), f"Incorrect HTTP totals in {label}")


def verify_costs(report):
    rates = report["usd_per_million"]
    check(isinstance(rates, dict) and set(rates) == {"input", "output"} and all(
        type(v) in (int, float) and math.isfinite(v) and v >= 0 for v in rates.values()
    ), "Invalid token prices")
    costs = {}
    for server, totals in report["tokens"]["o200k_base"].items():
        prices = {k: round(v * rates["output"] / 1e6, 9) for k, v in totals.items() if k != "extra_input"}
        guide = totals["extra_input"] * rates["input"] / 1e6
        prices["product_with_guide"] = round(prices["product"] + guide, 9)
        costs[server] = prices
    check(report["usd"] == costs, "Incorrect USD estimates in tokens.json")


def verify_hashes(sources, digests, recount):
    text = {
        compact.AIL: sources[compact.AIL],
        compact.PY: compact.compact_python(sources[compact.PY]),
        compact.CFG: json.dumps(json.loads(sources[compact.CFG]), separators=(",", ":"), ensure_ascii=False) + "\n",
    }
    # Rebuilding the TypeScript syntax tree requires the locked compiler.
    if recount:
        text[compact.TS] = compact.node("compact.mjs", sources[compact.TS])
    check(set(digests) == set(text) | {compact.TS}, "Wrong compact hash inventory")
    check(re.fullmatch("[0-9a-f]{64}", digests[compact.TS]), "Invalid compact TypeScript hash")
    for path, source in text.items():
        check(hashlib.sha256(source.encode()).hexdigest() == digests[path], f"Compact hash mismatch for {path}")
    return text


def source_groups(groups):
    # The Go file inventory uses the path separators of the generating host.
    check(isinstance(groups, dict), "Invalid source groups")
    return {k: [p.replace("\\", "/") for p in paths] for k, paths in groups.items()}


def verify_tokens(directory, recount):
    report = load(directory / "tokens.json")
    small = load(directory / "compact.json")
    verify_suite(small["tests"], "compact.json")
    groups = source_groups(tokens.groups)
    check(source_groups(report["groups"]) == groups, "Source groups do not match bench/tokens.py")
    check(small["groups"] == compact.GROUPS, "Compact groups do not match bench/compact.py")
    for table in (report["tokens"], small["original"], small["tokens"], small["by_file"]):
        check(set(table) == set(ENCODINGS), "Wrong set of tokenizers")

    paths = {p for group in groups.values() for p in group}
    inventory = rows(directory / "tokens_by_file.csv")
    for row in inventory:
        row["path"] = row["path"].replace("\\", "/")
    check(len(inventory) == len(paths) and {r["path"] for r in inventory} == paths,
          "Missing, duplicate or unexpected source files")
    sources, counts = {}, {}
    for row in inventory:
        path = row["path"]
        data = (ROOT / path).read_bytes()
        check(set(row) == {"path", "bytes", "sha256", *ENCODINGS}, "Unexpected token inventory columns")
        check(len(data) == int(row["bytes"]), f"Incorrect byte count for {path}")
        check(hashlib.sha256(data).hexdigest() == row["sha256"], f"Source hash mismatch for {path}")
        sources[path] = data.decode()
        counts[path] = {key: int(row[key]) for key in ENCODINGS}
        check(all(n > 0 for n in counts[path].values()), f"Invalid token count for {path}")

    compacted = verify_hashes(sources, small["sha256"], recount)
    if recount:
        corpus = [*sources.values(), *compacted.values()]
        measured = json.loads(compact.node("tokenize.mjs", json.dumps(corpus)))
    for key in ENCODINGS:
        by_file = small["by_file"][key]
        check(isinstance(by_file, dict) and set(by_file) == set(small["sha256"])
              and all(type(n) is int and n > 0 for n in by_file.values()),
              f"Invalid compact file counts for {key}")
        check(by_file[compact.AIL] == counts[compact.AIL][key], f"AILang count changed for {key}")
        if recount:
            saved = [counts[p][key] for p in sources] + [by_file[p] for p in compacted]
            check(measured[key] == saved, f"Recount differs for {key}")

        totals = {name: sum(counts[p][key] for p in files) for name, files in groups.items()}
        expected = {}
        for server in SERVERS:
            app, shared = totals[server], totals["shared"]
            host, engine = totals[server + "_host"], totals.get(server + "_engine", 0)
            product = app + shared
            expected[server] = dict(app=app, shared=shared, product=product, host=host, engine=engine,
                                    with_host=product + host, all_sources=product + host + engine,
                                    extra_input=totals["guide"] if server == "ail" else 0)
        check(report["tokens"][key] == expected, f"Incorrect token totals for {key}")
        original = {s: totals[s] for s in SERVERS}
        reduced = {s: sum(by_file[p] for p in files) for s, files in compact.GROUPS.items()}
        check(small["original"][key] == original, f"Incorrect original totals in compact.json for {key}")
        check(small["tokens"][key] == reduced, f"Incorrect compact totals for {key}")
    verify_costs(report)
    return len(sources)


def verify(directory, recount=False):
    verify_suite(load(directory / "http_tests.json"), "http_tests.json")
    files = verify_tokens(directory, recount)
    samples = verify_timings(directory)
    return f"OK • {samples} samples, {files} input files, {len(ENCODINGS)} tokenizers and 2 HTTP test suites"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--results", type=Path, default=ROOT / "results", help="directory with all seven reports")
    parser.add_argument("--recount", action="store_true",
                        help="also rebuild compact TypeScript and recount tokens (requires both npm installs)")
    args = parser.parse_args()
    try:
        print(verify(args.results, args.recount))
    except (ValueError, TypeError, KeyError, OSError, csv.Error, subprocess.CalledProcessError) as exc:
        parser.exit(1, f"Verification failed: {exc}\n")


if __name__ == "__main__":
    main()
