"""Check that the offline audit rejects damaged copies of real benchmark reports."""
import csv
import json
import os
from pathlib import Path
import shutil
from tempfile import TemporaryDirectory
import unittest

import verify_results as audit

BASE = Path(os.environ.get("AILANG_TEST_RESULTS", audit.ROOT / "results"))


class ResultAudit(unittest.TestCase):
    def setUp(self):
        self.results = Path(self.enterContext(TemporaryDirectory()))
        for pattern in ("*.json", "*.csv"):
            for file in BASE.glob(pattern):
                shutil.copyfile(file, self.results / file.name)

    def change_json(self, name, keys, value):
        path = self.results / name
        data = audit.load(path)
        target = data
        for key in keys[:-1]:
            target = target[key]
        target[keys[-1]] = value
        path.write_text(json.dumps(data), encoding="utf-8")

    def change_csv(self, name, index=0, **updates):
        path = self.results / name
        rows = audit.rows(path)
        rows[index].update(updates)
        with path.open("w", newline="", encoding="utf-8") as file:
            writer = csv.DictWriter(file, fieldnames=rows[0])
            writer.writeheader()
            writer.writerows(rows)

    def rejects(self, message):
        with self.assertRaisesRegex(ValueError, message):
            audit.verify(self.results)

    def test_complete_results(self):
        self.assertIn("OK", audit.verify(self.results))

    def test_wrong_sample_number(self):
        self.change_csv("http_raw.csv", sample=2)
        self.rejects("Unexpected HTTP sample")

    def test_wrong_method(self):
        self.change_csv("http_raw.csv", method="PUT")
        self.rejects("Unexpected HTTP sample")

    def test_missing_round(self):
        path = self.results / "http_rounds.csv"
        path.write_bytes(path.read_bytes().splitlines(keepends=True)[0])
        self.rejects("Wrong number of HTTP round summaries")

    def test_wrong_round_mean(self):
        self.change_csv("http_rounds.csv", mean_ms=0)
        self.rejects("Incorrect round statistics")

    def test_changed_timing(self):
        self.change_csv("http_raw.csv", elapsed_ns=10**15)
        self.rejects("Incorrect round statistics")

    def test_inconsistent_body_sizes(self):
        self.change_csv("http_raw.csv", index=-1, response_bytes=1)
        self.rejects("Body sizes differ")

    def test_wrong_pooled_extreme(self):
        self.change_json("http_summary.json", ["results", "py", "create", "max_ms"], 0)
        self.rejects("Incorrect pooled statistics")

    def test_source_hash(self):
        self.change_csv("tokens_by_file.csv", sha256="0" * 64)
        self.rejects("Source hash mismatch")

    def test_duplicate_inventory_path(self):
        last = audit.rows(self.results / "tokens_by_file.csv")[-1]["path"]
        self.change_csv("tokens_by_file.csv", path=last)
        self.rejects("duplicate or unexpected source files")

    def test_engine_total(self):
        self.change_json("tokens.json", ["tokens", "llama3", "ail", "engine"], 0)
        self.rejects("Incorrect token totals")

    def test_guide_cost(self):
        self.change_json("tokens.json", ["usd", "ail", "product_with_guide"], -1)
        self.rejects("Incorrect USD estimates")

    def test_compacted_python_hash(self):
        self.change_json("compact.json", ["sha256", "python/app.py"], "0" * 64)
        self.rejects("Compact hash mismatch")

    def test_compact_file_count(self):
        self.change_json("compact.json", ["by_file", "qwen3", "web/config.json"], 10**9)
        self.rejects("Incorrect compact totals")

    def test_failed_http_case(self):
        self.change_json("http_tests.json", ["ts", "cases", "test_restart"], "AssertionError")
        self.rejects("test_restart failed")

    def test_missing_compact_case_with_matching_totals(self):
        cases = audit.load(self.results / "compact.json")["tests"]["ail"]["cases"]
        del cases["test_viewer"]
        shorter = dict(cases=cases, total=len(cases), passed=len(cases))
        self.change_json("compact.json", ["tests", "ail"], shorter)
        self.rejects("Incorrect HTTP case list")


if __name__ == "__main__":
    unittest.main()
