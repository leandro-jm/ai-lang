"""Check local documentation links and compare OpenAPI with the live manifest."""
import json
from pathlib import Path
import re
import subprocess
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[1]


def check_links():
    count = 0
    for folder in (ROOT, ROOT / "docs", ROOT / "bench", ROOT / ".github"):
        for doc in folder.glob("*.md"):
            for url in re.findall(r"\]\(([^)\s]+)\)", doc.read_text(encoding="utf-8")):
                path = urlsplit(url)
                if path.scheme:
                    continue
                target = (doc.parent / unquote(path.path)).resolve() if path.path else doc
                if not target.is_relative_to(ROOT) or not target.exists():
                    raise ValueError(f"Broken local link in {doc.name}: {url}")
                if path.fragment and target.suffix == ".md":
                    headings = re.findall(r"^#{1,6} (.+)$", target.read_text(encoding="utf-8"), re.M)
                    anchors = {re.sub(r"[^\w -]", "", h.lower()).replace(" ", "-") for h in headings}
                    if unquote(path.fragment) not in anchors:
                        raise ValueError(f"Unknown heading in {doc.name}: {url}")
                count += 1
    return count


def references(value):
    if isinstance(value, dict):
        if "$ref" in value:
            yield value["$ref"]
        for child in value.values():
            yield from references(child)
    elif isinstance(value, list):
        for child in value:
            yield from references(child)


def check_api():
    spec = json.loads((ROOT / "docs/openapi.json").read_bytes())
    for ref in references(spec):
        if not ref.startswith("#/"):
            raise ValueError(f"Expected a local schema reference: {ref}")
        node = spec
        for part in ref[2:].split("/"):
            node = node[part.replace("~1", "/").replace("~0", "~")]
    result = subprocess.check_output([ROOT / "bin/ail", "run", ROOT / "ailang/oncall.ail"],
                                     input=b"null", timeout=10)
    manifest = json.loads(result)["result"]
    live = {(method, path.replace("/:id", "/{id}")) for method, path, _ in manifest["routes"]}
    documented = {(method.upper(), path) for path, item in spec["paths"].items()
                  for method in item if method in {"get", "put", "post", "delete", "patch", "head", "options", "trace"}}
    if live != documented:
        raise ValueError(f"OpenAPI route mismatch: {live ^ documented}")
    config = spec["paths"]["/api/config"]["get"]["responses"]["200"]["content"]["application/json"]
    if not config["example"] == manifest["ui"] == json.loads((ROOT / "web/config.json").read_bytes()):
        raise ValueError("OpenAPI, the AILang manifest and web/config.json disagree on the UI")
    return len(live)


if __name__ == "__main__":
    print(f"Checked {check_links()} local links, {check_api()} operations, OpenAPI references and UI fields.")
