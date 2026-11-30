"""Deterministically migrate collection cases without changing their recordings."""

import argparse
import hashlib
import json
from pathlib import Path
import re


def digest(data):
    return hashlib.sha256(data).hexdigest()


def label_digest(label):
    return digest(label.encode("ascii"))


def encode(value):
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def profile_digests(kit):
    text = (kit / "release-gate.md").read_text(encoding="utf-8")
    section = text.split("- **QR18. The digests.**", 1)
    if len(section) != 2:
        raise ValueError("cannot find QR18 digest table")
    rows = re.findall(
        r"^\s*\| (subject|computation) \| [0-9,]+ \| [0-9]+ \| `([0-9a-f]{64})` \|\s*$",
        section[1], re.MULTILINE,
    )
    if len(rows) != 2 or {name for name, _ in rows} != {"subject", "computation"}:
        raise ValueError("cannot parse QR18 digest table")
    return dict(rows)


def corpus_list(kit):
    profiles = profile_digests(kit)
    manifest = digest((kit / "suite/manifest.json").read_bytes())
    schema = json.loads((kit / "schema/named-list.schema.json").read_bytes())
    entries = [{"format_version": "1"}]
    releases = ["X-test.1"] * 3 + ["V-test.1", "Z-test.subject", "Z-test.computation", "W-test.1", "Y-test.1"]
    for index, release in enumerate(releases, 1):
        entry = {
            "kind": "promotion", "spec_version": "1.0" if release == "V-test.1" else "1.1",
            "release": release, "build": "TEST1", "arch": "arm64",
            "tested_commit": label_digest(f"corpus-commit-{index}")[:40],
            "manifest_sha256": manifest,
            "subject_profile_sha256": profiles["subject"],
            "computation_profile_sha256": profiles["computation"],
            "evidence_sha256": label_digest(f"corpus-evidence-{index}"), "date": "2026-11-29",
        }
        field = {"Z-test.subject": "subject_profile_sha256", "Z-test.computation": "computation_profile_sha256", "W-test.1": "manifest_sha256"}.get(release)
        if field:
            entry[field] = ("1" if entry[field][0] == "0" else "0") + entry[field][1:]
        entries.append({key: entry[key] for key in schema["$defs"]["promotion"]["properties"]})
    for index in (3, 8):
        entry = {"kind": "withdrawal", "evidence_sha256": entries[index]["evidence_sha256"], "reason": "Synthetic withdrawal", "date": "2026-11-29"}
        entries.append({key: entry[key] for key in schema["$defs"]["withdrawal"]["properties"]})
    return b"".join((json.dumps(entry, separators=(",", ":")) + "\n").encode("utf-8") for entry in entries)


def gate_cause(host):
    if host is None:
        return None
    confinement = host["confinement"]
    if not confinement["applied"]:
        return {65: "profile_rejected", 71: "nested_sandbox"}.get(confinement["sandbox_exec_exit"], "not_applied")
    return "self_test_failed" if host["self_test"] == "failed" else None


def migrate(source, target):
    if source.resolve() == target.resolve() or target.name != "conformance-collection-1.1":
        raise ValueError("destination must be a distinct conformance-collection-1.1 kit")
    paths = sorted((target / "cases").glob("*/case.json"))
    if not paths:
        raise ValueError("destination has no cases")
    data = corpus_list(target)
    commit = label_digest("corpus-binary-commit")[:40]
    outputs = []
    real = []
    for path in paths:
        original = source / "cases" / path.parent.name / "case.json"
        raw = original.read_bytes()
        case = json.loads(raw)
        if encode(case) != raw:
            raise ValueError(f"source encoding differs: {case['id']}")
        host = case["input"]["host"]
        machine = case["input"]["verifier"] == "real"
        if machine:
            real.append(case["id"])
        facts = {"os_version": None if machine else "A-test.1", "os_build": None if machine else "TEST1", "arch": None if machine else "arm64"}
        standing = {"standing": "flagged", "list": {"format_version": "1", "sha256": digest(data)}, "binary_commit": "unknown" if machine else commit, "promotions": [], "cause": gate_cause(host)}
        if host is not None:
            case["input"]["host"] = {"system": {"kind": "macos", **facts, "binary_commit": commit}, "variants": {"subject": host["confinement"], "computation": host["confinement"]}, **host}
        expect = case["expect"]
        judge = case["kind"] == "judge-checked"
        early = not judge and (expect["rule"] == "QT1" or expect["rule"].startswith("QS"))
        if judge:
            expect.update(host=facts, standing=standing, baseline_standing=None)
        expect["report"] = {"report_version": "1", "host": "not_determined" if early else facts, "standing": "not_determined" if early else standing, "baseline_standing": "made_under_1_0" if judge and case["input"]["baseline"] is not None else None, "withdrawn": []}
        if judge:
            expect["machine_facts"] = machine
        outputs.append((path, encode(case)))
    (target / "named").mkdir(exist_ok=True)
    (target / "named/corpus-list.jsonl").write_bytes(data)
    for path, encoded in outputs:
        path.write_bytes(encoded)
    print(f"Migrated {len(outputs)} cases; real-verifier cases: {', '.join(real)}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kit-1-0", type=Path, required=True)
    parser.add_argument("--kit-1-1", type=Path, required=True)
    args = parser.parse_args()
    migrate(args.kit_1_0, args.kit_1_1)


if __name__ == "__main__":
    main()
