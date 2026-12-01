"""Deterministically migrate collection cases without changing their recordings."""

import argparse
import importlib.util
import hashlib
import json
from pathlib import Path
import re
import copy
import shutil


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
    if host["system"]["kind"] == "other":
        return "not_macos"
    variants = [host["variants"][v] for v in ("subject", "computation")]
    for code, cause in ((65, "profile_rejected"), (71, "nested_sandbox")):
        if any(v["sandbox_exec_exit"] == code for v in variants):
            return cause
    if any(not v["applied"] for v in variants):
        return "not_applied"
    if host["system"]["arch"] != "arm64":
        return "self_test_architecture"
    return "self_test_failed" if host["self_test"] == "failed" else None


def before_host(rule):
    return rule in {"QT1", "QH3", "QR6", "QP7", "QP10", "QA4", "QA9", "QE4"} or rule.startswith("QS")


def migrate(source, target):
    if source.resolve() == target.resolve() or target.name != "conformance-collection-1.1":
        raise ValueError("destination must be a distinct conformance-collection-1.1 kit")
    paths = [target / "cases" / p.parent.name / "case.json" for p in sorted((source / "cases").glob("*/case.json"))]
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
        standing = {"standing": "flagged", "list": {"format_version": "1", "sha256": digest(data)}, "binary_commit": "unknown" if machine else commit, "promotions": [], "cause": None}
        if host is not None:
            case["input"]["host"] = {"system": {"kind": "macos", **facts, "binary_commit": commit}, "variants": {"subject": host["confinement"], "computation": host["confinement"]}, **host}
        standing["cause"] = gate_cause(case["input"]["host"])
        expect = case["expect"]
        judge = case["kind"] == "judge-checked"
        early = not judge and before_host(expect["rule"])
        if not judge and not early:
            standing["cause"] = "not_run"
        baseline_standing = None
        if judge and case["input"]["baseline"]:
            baseline = json.loads((original.parent / case["input"]["baseline"]).read_bytes())
            baseline_standing = {"overall": "made_under_1_0", "entries": {e["check_id"]: "made_under_1_0" for e in baseline["baseline"]["entries"]}, "withdrawn": []}
        anchor = expect["judge_output"].get("anchor") if judge else None
        if isinstance(anchor, dict) and anchor.get("baseline") is not None:
            entries = expect["judge_output"]["anchor"]["baseline"]["entries"]
            baseline_standing = {"overall": "flagged", "entries": {e["check_id"]: {"standing": "flagged", **facts, "promotions": []} for e in entries}, "withdrawn": []}
        if judge:
            expect.update(host=facts, standing=standing, baseline_standing=baseline_standing)
        expect["report"] = {"report_version": "1", "host": "not_determined" if early else facts, "standing": "not_determined" if early else standing, "baseline_standing": baseline_standing["overall"] if baseline_standing else None, "withdrawn": []}
        if judge:
            expect["machine_facts"] = machine
        outputs.append((path, encode(case)))
    (target / "named").mkdir(exist_ok=True)
    (target / "named/corpus-list.jsonl").write_bytes(data)
    for path, encoded in outputs:
        path.write_bytes(encoded)
    new_cases(source, target, data)
    print(f"Migrated {len(outputs)} cases; real-verifier cases: {', '.join(real)}")


def new_cases(source, target, data):
    """Derive release and gate cases while preserving the source judge documents."""
    entries = [json.loads(line) for line in data.splitlines()][1:]
    withdrawn = {e["evidence_sha256"] for e in entries if e["kind"] == "withdrawal"}
    profiles = profile_digests(target)
    manifest = digest((target / "suite/manifest.json").read_bytes())

    def promotions(release, active=True):
        return [{k: e[k] for k in ("evidence_sha256", "tested_commit", "build", "arch")}
                for e in entries if e["kind"] == "promotion" and e["release"] == release
                and (not active or e["evidence_sha256"] not in withdrawn)
                and e["spec_version"] == "1.1" and e["manifest_sha256"] == manifest
                and all(e[v + "_profile_sha256"] == profiles[v] for v in profiles)]

    originals = [(p, json.loads(p.read_bytes())) for p in sorted((source / "cases").glob("*/case.json"))]
    failed = next(c["id"] for _, c in originals if c["input"]["host"] and c["input"]["host"]["self_test"] == "failed")
    baseline = next(c["id"] for _, c in originals if c["kind"] == "judge-checked" and c["input"]["baseline"])
    empty = next((c["id"] for p, c in originals if c["input"]["baseline"] and not json.loads((p.parent / c["input"]["baseline"]).read_bytes())["baseline"]["entries"]), None)
    rows = [("case-001", release, ["QR1", "QR2", "QR3", "QR7", "QR15", "QR18"] if i == 0 else ["QR2", "QR7", "QR15", "QR18"]) for i, release in enumerate(["X-test.1", "X-test.1.1", "X-test.1.0", "Z-test.subject", "Z-test.computation", "W-test.1", "V-test.1", "Y-test.1"])]
    rows += [("case-001", "unread", ["QR1", "QR3"]), ("case-001", "unknown", ["QR4"]), ("case-003", "other", ["QO1", "QE12"]), ("case-003", "profile", ["QH2", "QE12"]), ("case-003", "exit", ["QH2", "QH6", "QE12"]), (failed, "architecture", ["QH9", "QE12"]), (baseline, "all_named", ["QR5"]), (baseline, "one_flagged", ["QR5"])]
    if empty:
        rows.append((empty, "empty", ["QR5"]))
    rows.append((baseline, "withdrawn", ["QR8"]))
    precheck = next(c["id"] for _, c in originals if c["kind"] == "derivation-only" and c["expect"]["rule"] == "QE6")
    rows += [(failed, "named_failed", ["QR3", "QE12"]), ("case-003", "named_subject", ["QR3", "QE12"]), (precheck, "precheck_other", ["QE23"]), (baseline, "mixed_withdrawn", ["QR5", "QR8"])]
    grade_baseline = next(c["id"] for _, c in originals if c["kind"] == "judge-checked" and c["input"]["request"] == "grade" and c["input"]["baseline"])
    rows += [("case-003", "invocation_71", ["QO1", "QH6", "QE12", "QT4"]),
             ("case-003", "gate_71", ["QO1", "QH2", "QE12", "QT4"]),
             (grade_baseline, "empty_grade", ["QR5", "QE23", "QT6"])]
    for number, (source_id, change, rules) in enumerate(rows, 158):
        directory = target / "cases" / f"case-{number:03}"
        directory.mkdir(exist_ok=True)
        for path in (source / "cases" / source_id).iterdir():
            if path.name != "case.json":
                shutil.copyfile(path, directory / path.name)
        judge_path = directory / "input.json"
        if judge_path.exists():
            judge_path.write_bytes(encode(json.loads(judge_path.read_bytes())))
        case = json.loads((target / "cases" / source_id / "case.json").read_bytes())
        case.update(id=directory.name, rules=rules, named_check=None, twin=None, covers=[])
        host = case["input"]["host"]
        system = host["system"]
        cause = gate_cause(host)
        if change in ("invocation_71", "gate_71"):
            host["variants"] = {v: {"applied": True, "sandbox_exec_exit": None} for v in ("subject", "computation")}
            if change == "gate_71":
                host["variants"]["subject"] = {"applied": False, "sandbox_exec_exit": 71}
                host["confinement"] = {"applied": True, "sandbox_exec_exit": None}
        if change in ("named_failed", "named_subject"):
            system["os_version"] = "X-test.1"
            if change == "named_subject":
                host["variants"] = {"subject": {"applied": False, "sandbox_exec_exit": 65}, "computation": {"applied": True, "sandbox_exec_exit": None}}
                host["confinement"] = {"applied": True, "sandbox_exec_exit": None}
        if change == "precheck_other":
            system["kind"] = "other"
        if change in ["unread", "unknown", "other", "profile", "exit", "architecture"]:
            if change == "unread": system["os_version"] = None
            if change == "unknown": system["binary_commit"] = "unknown"
            if change == "other":
                system["kind"] = "other"
                host["confinement"] = {"applied": True, "sandbox_exec_exit": None}
                host["variants"] = {v: copy.deepcopy(host["confinement"]) for v in ("subject", "computation")}
                cause = "not_macos"
            if change == "profile":
                host["variants"] = {"subject": {"applied": True, "sandbox_exec_exit": None}, "computation": {"applied": False, "sandbox_exec_exit": 65}}
                host["confinement"] = {"applied": True, "sandbox_exec_exit": None}
                cause = "profile_rejected"
            if change == "exit":
                host["confinement"] = {"applied": False, "sandbox_exec_exit": 1}
                host["variants"] = {v: copy.deepcopy(host["confinement"]) for v in ("subject", "computation")}
                host["confinement"] = {"applied": True, "sandbox_exec_exit": None}
                cause = "not_applied"
            if change == "architecture": system["arch"] = "x86_64"; host["self_test"] = "passed"; cause = "self_test_architecture"
        elif change not in ("all_named", "one_flagged", "empty", "withdrawn", "mixed_withdrawn", "named_failed", "named_subject", "precheck_other", "invocation_71", "gate_71", "empty_grade"):
            system["os_version"] = change
        cause = "not_run" if case["kind"] == "derivation-only" else gate_cause(host)
        facts = {k: system[k] for k in ("os_version", "os_build", "arch")}
        matched = promotions(system["os_version"])
        standing = {"standing": "named" if matched else "flagged", "list": {"format_version": "1", "sha256": digest(data)}, "binary_commit": system["binary_commit"], "promotions": matched, "cause": cause}
        if case["kind"] == "judge-checked" and any(c["result"] == "unobserved" for c in case["expect"]["judge_output"]["checks"]):
            case["twin"] = "case-158" if matched else "case-001"
        if change == "empty_grade":
            case["twin"] = source_id
        if change in ("all_named", "one_flagged", "empty", "withdrawn", "mixed_withdrawn", "empty_grade"):
            case["rules"].extend(["QR7", "QR15", "QR18"])
        expect = case["expect"]
        if case["kind"] == "judge-checked":
            expect.update(host=facts, standing=standing)
        expect["report"].update(host=facts, standing=standing)
        if change in ("all_named", "one_flagged", "empty", "withdrawn", "mixed_withdrawn", "empty_grade"):
            path = directory / case["input"]["baseline"]
            stored = json.loads(path.read_bytes())
            release = "Y-test.1" if change == "withdrawn" else "X-test.1"
            stored.update(baseline_version="1.1", spec_version="1.1", standings={})
            if change == "empty_grade":
                stored["baseline"]["entries"] = []
                judge_path = directory / "input.json"
                judge_input = json.loads(judge_path.read_bytes())
                judge_input["baseline"] = copy.deepcopy(stored["baseline"])
                judge_path.write_bytes(encode(judge_input))
                # B1 removes comparison only; this source still has a RED
                # dimension, so V1 keeps its FAILED verdict and exit 1.
                expect["judge_output"]["comparison"] = {"result": "none", "rule": "B1", "next_action": None, "entries": [], "new": []}
            for i, entry in enumerate(stored["baseline"]["entries"]):
                release = "Y-test.1" if change == "withdrawn" or (change == "mixed_withdrawn" and i == 0) else "X-test.1"
                flagged = change == "one_flagged" and i == 0
                stored["standings"][entry["check_id"]] = {"standing": "flagged" if flagged else "named", "os_version": release, "os_build": "TEST1", "arch": "arm64", "promotions": [] if flagged else promotions(release, active=False) if release == "Y-test.1" else promotions(release)}
            path.write_bytes(encode(stored))
            overall = "no_entries" if not stored["standings"] else "flagged" if change == "one_flagged" else "named"
            notes = [p["evidence_sha256"] for p in promotions("Y-test.1", active=False)] if change in ("withdrawn", "mixed_withdrawn") else []
            expect["baseline_standing"] = {"overall": overall, "entries": stored["standings"], "withdrawn": notes}
            expect["report"].update(baseline_standing=None if change == "empty_grade" else overall, withdrawn=notes)
        if cause is None and not host["confinement"]["applied"]:
            # Derive invocation-only QO1 and all lower-priority reasons from
            # the subject, recordings and dependency graph, never case ids.
            spec = importlib.util.spec_from_file_location("migration_outcomes", Path(__file__).with_name("check-case-outcomes.py"))
            outcomes = importlib.util.module_from_spec(spec)
            spec.loader.exec_module(outcomes)
            preimages = outcomes.load(directory / "preimages.json")
            subject = outcomes.load(directory / case["input"]["subject_file"])
            recording = outcomes.load(target / "behaviour" / (case["input"]["form"] + ".json"))
            state = outcomes.discovery(subject, recording, host)
            previous = {}

            def evaluate(check_id):
                if check_id not in previous:
                    pre = preimages[check_id]
                    for earlier in pre["earlier"]:
                        evaluate(earlier)
                    previous[check_id] = outcomes.derive_all(pre, subject, recording, host, previous, state,
                        target / "subjects" / case["input"]["form"] / "seed")
                return previous[check_id]

            judge_path = directory / "input.json"
            judge_input = json.loads(judge_path.read_bytes())
            for evidence in judge_input["evidence"]:
                derived, size = evaluate(evidence["check_id"])
                if derived[0] != evidence["outcome"] or derived[2] != evidence["failure_kind"] or size != evidence["target_size"]:
                    raise ValueError("invocation-only migration changes more than a reason")
                evidence["reason"] = derived[1]
            for check in expect["judge_output"]["checks"]:
                if check["id"] in previous:
                    check["reason"] = previous[check["id"]][0][1]
            judge_path.write_bytes(encode(judge_input))
        (directory / "case.json").write_bytes(encode(case))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kit-1-0", type=Path, required=True)
    parser.add_argument("--kit-1-1", type=Path, required=True)
    args = parser.parse_args()
    migrate(args.kit_1_0, args.kit_1_1)


if __name__ == "__main__":
    main()
