#!/usr/bin/env python3
"""Check local links, explicit atlas anchors, fences, and Go-file coverage.

Run: python3 docs/research-guide/scripts/check_documentation.py
This checks documentation structure, not architectural truth or web availability.
"""
import re
from pathlib import Path
from urllib.parse import unquote

GUIDE = Path(__file__).resolve().parent.parent
ROOT = GUIDE.parent.parent
errors = []
checked = 0
link_re = re.compile(r"(?<!!)\[([^\]\n]+)\]\(([^)\n]+)\)")

for doc in [ROOT / "README.md", *sorted(GUIDE.glob("*.md")),
            ROOT / "mgpusim/docs/compression-prefetch-architecture.md"]:
    source = doc.read_text()
    if len(re.findall(r"^```", source, re.MULTILINE)) % 2:
        errors.append(f"unclosed code fence: {doc.name}")
    for _, target in link_re.findall(source):
        if target.startswith(("http://", "https://")):
            continue
        if target.startswith("#"):
            if target.startswith("#pkg-") and f'id="{target[1:]}"' not in source:
                errors.append(f"missing explicit anchor: {doc.name} {target}")
            continue
        path = unquote(target.strip("<>").split("#", 1)[0])
        if path:
            checked += 1
            if not (doc.parent / path).exists():
                errors.append(f"missing local target: {doc.name} {target}")

for tree, atlas_name in [("mgpusim", "10-mgpusim-source-atlas.md"),
                         ("akita", "11-akita-source-atlas.md")]:
    source = (GUIDE / atlas_name).read_text()
    anchors = re.findall(r'<a id="([^"]+)"></a>', source)
    if len(set(anchors)) != len(anchors):
        errors.append(f"duplicate atlas anchor: {atlas_name}")
    linked_files = {unquote(target) for _, target in link_re.findall(source)}
    go_files = [p for p in (ROOT / tree).rglob("*.go")
                if ".git" not in p.parts and "node_modules" not in p.parts]
    for path in go_files:
        expected = "../../" + str(path.relative_to(ROOT))
        if expected not in linked_files:
            errors.append(f"atlas missing file: {expected}")
    print(f"{tree}: checked {len(go_files)} Go files and {len(anchors)} package anchors")

print(f"Checked {checked} local Markdown links")
if errors:
    raise SystemExit("\n".join(errors))
print("Documentation checks passed")
