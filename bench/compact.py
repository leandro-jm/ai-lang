"""Measure the effect of formatting on application code. Run python bench/compact.py."""
import argparse
import ast
import hashlib
import io
import json
from pathlib import Path
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory
import tokenize

ROOT = Path(__file__).resolve().parents[1]
AIL, PY, TS, CFG = "ailang/oncall.ail", "python/app.py", "typescript/app.ts", "web/config.json"
GROUPS = {"ail": [AIL], "py": [PY, CFG], "ts": [TS, CFG]}


def compact_python(text):
    parts = []
    depth, start, word = 0, True, False
    for tok in tokenize.generate_tokens(io.StringIO(text).readline):
        if tok.type == tokenize.INDENT:
            depth += 1
        elif tok.type == tokenize.DEDENT:
            depth -= 1
        elif tok.type == tokenize.NEWLINE:
            parts.append("\n")
            start, word = True, False
        elif tok.type not in (tokenize.COMMENT, tokenize.NL, tokenize.ENDMARKER):
            if start:
                parts.append(" " * depth)
                start = False
            is_word = tok.type in (tokenize.NAME, tokenize.NUMBER)
            if word and is_word:
                parts.append(" ")
            parts.append(tok.string)
            word = is_word
    result = "".join(parts)
    if ast.dump(ast.parse(result)) != ast.dump(ast.parse(text)):
        raise ValueError("The Python syntax tree changed")
    return result


def node(tool, value):
    return subprocess.check_output(["node", "bench/" + tool], input=value.encode(), cwd=ROOT).decode()


def verify(compact):
    with TemporaryDirectory(prefix="oncall-compact-") as directory:
        target = Path(directory)
        for folder in ("tests", "python", "typescript", "web", "db", "bin", "ailang"):
            shutil.copytree(ROOT / folder, target / folder,
                            ignore=shutil.ignore_patterns("node_modules", "__pycache__", "*.db*"))
        for name, source in compact.items():
            (target / name).write_bytes(source.encode())
        subprocess.run([sys.executable, "-B", "tests/http_tests.py", "--output", "reports"],
                       cwd=target, check=True)
        return json.loads((target / "reports/http_tests.json").read_bytes())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=ROOT / "artifacts/local")
    args = parser.parse_args()
    files = [AIL, PY, TS, CFG]
    original = {name: (ROOT / name).read_bytes().decode() for name in files}
    compact = {
        AIL: original[AIL],
        PY: compact_python(original[PY]),
        TS: node("compact.mjs", original[TS]),
        CFG: json.dumps(json.loads(original[CFG]), separators=(",", ":"), ensure_ascii=False) + "\n",
    }
    if json.loads(original[CFG]) != json.loads(compact[CFG]):
        raise ValueError("The configuration changed")
    tests = verify(compact)
    corpus = [version[path] for version in (original, compact) for path in files]
    counts = json.loads(node("tokenize.mjs", json.dumps(corpus)))
    report = dict(
        method={
            "scope": "Sum the token counts for individual UTF-8 application files, including each final newline.",
            "ail": "Use the original file, which is already compact.",
            "py": "Use tokenize with one space per indentation level and no blank lines. Verify identical syntax trees with ast.dump.",
            "ts": "Use TypeScript compiler tokens with minimal separators. Preserve the syntax tree, types and literals.",
            "config": "Compact UTF-8 JSON without reordering keys. Verify that it parses to the same value.",
            "verification": "Run the HTTP tests in a temporary copy with compacted sources and no node_modules.",
            "limits": "Adjust spaces and line breaks while preserving names and literals. No tokenizer-specific optimization."
        },
        groups=GROUPS,
        tests=tests,
        sha256={path: hashlib.sha256(source.encode()).hexdigest() for path, source in compact.items()},
    )
    for key, offset in [("original", 0), ("tokens", len(files))]:
        report[key] = {}
        for model, values in counts.items():
            by_path = dict(zip(files, values[offset:offset+len(files)], strict=True))
            report[key][model] = {lang: sum(by_path[p] for p in paths) for lang, paths in GROUPS.items()}
    report["by_file"] = {key: dict(zip(files, values[len(files):], strict=True)) for key, values in counts.items()}
    out = args.output
    out.mkdir(parents=True, exist_ok=True)
    (out / "compact.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(report["tokens"], indent=2))


if __name__ == "__main__":
    main()
