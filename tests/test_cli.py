"""Exercise the compiled CLI, including its exit codes and file boundaries."""
import json
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
CLI = ROOT / "bin/ail"
BASE = ROOT / "ailang/examples/triage"
SOURCE = BASE / "queue.ail"
CHECKS = BASE / "checks.json"


def invoke(*args, data=None, status=0):
    proc = subprocess.run([CLI, *args], input=data, capture_output=True, text=True, timeout=10)
    if proc.returncode != status:
        raise AssertionError(f"Expected {status}, got {proc.returncode}: {proc.stdout} {proc.stderr}")
    return json.loads(proc.stdout) if proc.stdout else None


class CLIContract(unittest.TestCase):
    def test_run_stdin_and_file(self):
        payload = BASE / "input.json"
        result = invoke("run", SOURCE, payload)
        self.assertEqual(result, invoke("run", SOURCE, data=payload.read_text(encoding="utf-8")))
        self.assertEqual([item["level"] for item in result["result"]],
                         ["Routine", "Urgent", "Urgent", "Routine"])

    def test_focus(self):
        result = invoke("focus", SOURCE, "urgent")
        self.assertEqual(result["neighbors"], ["main(d)"])
        self.assertEqual(result["context"], "urgent(x)=x.critical||x.minutes>=60")

    def test_rejected_edit_does_not_write(self):
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp) / "rejected.ail"
            patch = (BASE / "invalid.patch").read_text().strip()
            result = invoke("edit", SOURCE, patch, CHECKS, dest, status=1)
            self.assertEqual(result["error"]["code"], "CHECK")
            self.assertFalse(dest.exists())

    def test_valid_edit_never_replaces_an_existing_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp) / "accepted.ail"
            patch = (BASE / "valid.patch").read_text().strip()
            original = SOURCE.read_bytes()
            invoke("edit", SOURCE, patch, CHECKS, dest)
            self.assertEqual(invoke("check", dest, CHECKS)["passed"], 6)
            dest.write_bytes(b"keep this file")
            invoke("edit", SOURCE, patch, CHECKS, dest, status=2)
            self.assertEqual(dest.read_bytes(), b"keep this file")
            self.assertEqual(SOURCE.read_bytes(), original)


if __name__ == "__main__":
    unittest.main()
