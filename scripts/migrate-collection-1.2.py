"""Carry the offline collection corpus into the 1.2 draft."""

import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import shutil


def encode(value):
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def migrate(source, target):
    if source.resolve() == target.resolve() or target.name != "conformance-collection-1.2":
        raise ValueError("destination must be a distinct conformance-collection-1.2 kit")
    spec = importlib.util.spec_from_file_location(
        "previous_migration", Path(__file__).with_name("migrate-collection-1.1.py"))
    previous = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(previous)
    listing = previous.corpus_list(target)
    (target / "named/corpus-list.jsonl").write_bytes(listing)
    identity = hashlib.sha256(listing).hexdigest()
    paths = sorted((source / "cases").glob("*/case.json"))
    if not paths:
        raise ValueError("source has no cases")
    rows = []
    for path in paths:
        directory = target / "cases" / path.parent.name
        directory.mkdir(parents=True, exist_ok=True)
        # Every auxiliary file, including legacy input baselines, is immutable.
        for auxiliary in sorted(path.parent.iterdir()):
            if auxiliary.name != "case.json":
                shutil.copyfile(auxiliary, directory / auxiliary.name)
        case = json.loads(path.read_bytes())
        case["rules"].append("QL6")
        case["input"].update(mode="offline", live=None)
        case["live_expect"] = None
        expect = case["expect"]
        report = expect["report"]
        report.update(report_version="2", mode="offline", live=None, refusal=None)
        for standing in (expect.get("standing"), report["standing"]):
            if isinstance(standing, dict):
                standing["list"]["sha256"] = identity
        (directory / "case.json").write_bytes(encode(case))
        rows.append(f"- `{case['id']}`: {', '.join(case['rules'])}; {case['kind']}; exit {expect['exit_code']}.")
    document = target / "CASES.md"
    text = document.read_text(encoding="utf-8")
    heading = "\n## Migrated offline cases\n"
    text, _, rest = text.partition(heading)
    # Keep any later section, such as the live cases scripts/build-live-case.py writes.
    later = rest.find("\n## ")
    tail = "\n" + rest[later:].lstrip("\n") if later >= 0 else ""
    document.write_text(text.rstrip() + "\n" + heading + "\n" + "\n".join(rows) + "\n" + tail, encoding="utf-8")
    print(f"Migrated {len(paths)} offline cases")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kit-1-1", type=Path, required=True)
    parser.add_argument("--kit-1-2", type=Path, required=True)
    args = parser.parse_args()
    migrate(args.kit_1_1, args.kit_1_2)


if __name__ == "__main__":
    main()
