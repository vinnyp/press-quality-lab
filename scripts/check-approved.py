#!/usr/bin/env python3
"""Check QR20–QR21 against the checked tree and locally available tags.

The digest follows QE2: SHA-256 of compact JSON containing path-sorted
[path, "file", SHA-256(bytes)] rows. All rule paths are ASCII, so this JSON
encoding is also their RFC 8785 canonical form.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys

import jsonschema

FOLDERS = {
    "judge": ("rulebook.md", "Rulebook"),
    "conformance": ("collection-rules.md", "Specification"),
    "steering": ("steering-rules.md", "Specification"),
}


def git(root, *args):
    result = subprocess.run(["git", "-C", str(root), *args], capture_output=True)
    if result.returncode:
        raise ValueError(f"git {' '.join(args)} failed: {result.stderr.decode(errors='replace').strip()}")
    return result.stdout


def is_rule(path):
    parts = path.split("/")
    return (len(parts) == 1 and path.endswith(".md") and path not in ("CHANGES.md", "CASES.md")) or (
        len(parts) == 2 and parts[0] == "schema" and path.endswith(".json")
    )


def specification(root, folder, tag=None):
    prefix = f"docs/specs/{folder}/"
    if tag is None:
        base = root / prefix
        names = [p.relative_to(base).as_posix() for p in base.iterdir() if p.is_file()]
        names += ["schema/" + p.name for p in (base / "schema").iterdir() if p.is_file()]
        def read(name):
            return (base / name).read_bytes()
    else:
        names = [p[len(prefix):] for p in git(root, "ls-tree", "-r", "-z", "--name-only", tag, "--", prefix).decode().split("\0") if p]
        def read(name):
            return git(root, "show", f"{tag}:{prefix}{name}")
    rows = [[name, "file", hashlib.sha256(read(name)).hexdigest()] for name in sorted(names) if is_rule(name)]
    digest = hashlib.sha256(json.dumps(rows, ensure_ascii=False, separators=(",", ":")).encode()).hexdigest()
    filename, label = FOLDERS[folder]
    match = re.search(r"\*\*" + label + r" version:\*\* `((?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*))`", read(filename).decode())
    if match is None:
        raise ValueError(f"{folder}: missing version in {filename}")
    return {"version": match[1], "digest": digest}


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"duplicate JSON member: {key}")
        result[key] = value
    return result


def load_list(root):
    document = json.loads((root / "docs/specs/approved.json").read_text(), object_pairs_hook=unique_object)
    schema = json.loads((root / "docs/specs/conformance/schema/approved-rules.schema.json").read_text())
    jsonschema.Draft202012Validator(schema).validate(document)
    entries = document["approved"]
    names = set()
    for entry in entries:
        if entry["name"] in names:
            raise ValueError(f"repeated name: {entry['name']}")
        names.add(entry["name"])
    return entries


def check(root):
    entries = load_list(root)
    for entry in entries:
        name = entry["name"]
        tag = "refs/tags/" + name
        try:
            git(root, "rev-parse", "--verify", tag + "^{commit}")
        except ValueError as exc:
            raise ValueError(f"missing tag {name}: checkout must include the tag; nothing is skipped") from exc
        for folder in FOLDERS:
            actual = specification(root, folder, tag)
            if actual != entry[folder]:
                raise ValueError(f"{name}: {folder} version or digest differs from tag's tree")
    for folder in FOLDERS:
        current = specification(root, folder)
        if entries and all(current["digest"] != entry[folder]["digest"] for entry in entries):
            if any(current["version"] == entry[folder]["version"] for entry in entries):
                raise ValueError(f"{folder}: changed rules reuse an approved version {current['version']}")
    return "nothing approved yet" if not entries else f"checked {len(entries)} approved set(s)"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent)
    parser.add_argument("--digests", action="store_true", help="print the checked tree's rules identities for cross-checking")
    args = parser.parse_args()
    try:
        if args.digests:
            print(json.dumps({folder: specification(args.root, folder) for folder in FOLDERS}, sort_keys=True))
        else:
            print(check(args.root))
    except (OSError, ValueError, jsonschema.ValidationError) as exc:
        print(f"approved rules check failed: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
