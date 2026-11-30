"""Independent schema, preservation and release-gate checks for the migration."""

from collections import Counter
import hashlib
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

import jsonschema
from referencing import Registry, Resource

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "docs/specs/conformance-collection-1.0"
TARGET = ROOT / "docs/specs/conformance-collection-1.1"
SCRIPT = ROOT / "scripts/migrate-collection-1.1.py"
spec = importlib.util.spec_from_file_location("collection_common", TARGET / "common.py")
common = importlib.util.module_from_spec(spec)
spec.loader.exec_module(common)


class MigrationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix="collection-migration-")
        cls.addClassCleanup(cls.scratch.cleanup)
        cls.source = Path(cls.scratch.name) / SOURCE.name
        cls.target = Path(cls.scratch.name) / TARGET.name
        shutil.copytree(SOURCE, cls.source)
        shutil.copytree(TARGET, cls.target)
        cls.before = cls.snapshot(cls.target)
        cls.run_migration()
        schemas = {p.name: common.load(common.read(p)) for p in (cls.target / "schema").glob("*.json")}
        registry = Registry().with_resources((name, Resource.from_contents(value)) for name, value in schemas.items())
        cls.validators = {name: jsonschema.Draft202012Validator(value, registry=registry) for name, value in schemas.items()}

    @staticmethod
    def snapshot(root):
        return {str(p.relative_to(root)): p.read_bytes() for p in root.rglob("*") if p.is_file()}

    @classmethod
    def run_migration(cls):
        subprocess.run([sys.executable, "-I", "-B", str(SCRIPT), "--kit-1-0", str(cls.source), "--kit-1-1", str(cls.target)], check=True, capture_output=True)

    def test_repeat_and_preservation(self):
        first = self.snapshot(self.target)
        self.run_migration()
        self.assertEqual(first, self.snapshot(self.target))
        for name, data in self.before.items():
            if not name.startswith(tuple("cases/case-" + str(n) for n in range(158,175))) and name != "named/corpus-list.jsonl" and not (name.startswith("cases/") and name.endswith("/case.json")):
                self.assertEqual(data, first[name], name)
        for path in (self.source / "cases").glob("*/input.json"):
            self.assertEqual(path.read_bytes(), (self.target / "cases" / path.parent.name / path.name).read_bytes())

    def test_cases(self):
        real = []
        identity = hashlib.sha256((self.target / "named/corpus-list.jsonl").read_bytes()).hexdigest()
        for path in sorted((self.target / "cases").glob("*/case.json")):
            with self.subTest(case=path.parent.name):
                case = common.load(common.read(path))
                self.validators["case.schema.json"].validate(case)
                if not (self.source / "cases" / path.parent.name).exists():
                    continue
                old_bytes = (self.source / "cases" / path.parent.name / "case.json").read_bytes()
                old = json.loads(old_bytes)
                self.assertEqual(old_bytes, (json.dumps(old, indent=2, ensure_ascii=False) + "\n").encode())
                stripped = json.loads(path.read_bytes())
                for key in ("host", "standing", "baseline_standing", "report", "machine_facts"):
                    stripped["expect"].pop(key, None)
                if stripped["input"]["host"] is not None:
                    stripped["input"]["host"].pop("system")
                    stripped["input"]["host"].pop("variants")
                self.assertEqual(old, stripped)
                expect = case["expect"]
                early = case["kind"] == "derivation-only" and (expect["rule"] == "QT1" or expect["rule"].startswith("QS"))
                report = expect["report"]
                self.validators["json-report.schema.json"].validate(report)
                if early:
                    self.assertEqual((report["host"], report["standing"]), ("not_determined", "not_determined"))
                    continue
                standing = report["standing"]
                self.assertEqual(standing["list"], {"format_version": "1", "sha256": identity})
                self.assertEqual(standing["standing"], "flagged")
                self.assertEqual(standing["promotions"], [])
                host = old["input"]["host"]
                cause = None
                if host:
                    if not host["confinement"]["applied"]:
                        cause = {65: "profile_rejected", 71: "nested_sandbox"}.get(host["confinement"]["sandbox_exec_exit"], "not_applied")
                    elif host["self_test"] == "failed":
                        cause = "self_test_failed"
                    self.assertEqual(list(case["input"]["host"])[:2], ["system", "variants"])
                    self.assertEqual(case["input"]["host"]["variants"], {"subject": host["confinement"], "computation": host["confinement"]})
                self.assertEqual(standing["cause"], cause)
                if case["kind"] == "judge-checked":
                    self.assertEqual(expect["standing"], standing)
                    self.assertEqual(expect["host"], report["host"])
                    self.assertIsNone(expect["baseline_standing"])
                    machine = old["input"]["verifier"] == "real"
                    self.assertEqual(expect["machine_facts"], machine)
                    self.assertEqual(report["baseline_standing"], "made_under_1_0" if old["input"]["baseline"] else None)
                    if machine:
                        real.append(case["id"])
                        self.assertEqual(expect["host"], {"os_version": None, "os_build": None, "arch": None})
                        self.assertEqual(standing["binary_commit"], "unknown")
        self.assertEqual(real, ["case-069", "case-070", "case-143"])

    def check_standings(self, kit):
        data = (TARGET / "named/corpus-list.jsonl").read_bytes()
        entries = [json.loads(line) for line in data.splitlines()]
        withdrawn = {e["evidence_sha256"] for e in entries if e.get("kind") == "withdrawal"}
        table = (kit / "release-gate.md").read_text().split("**QR18. The digests.**", 1)[1]
        profiles = {}
        for line in table.splitlines():
            cells = [c.strip() for c in line.split("|")]
            if len(cells) == 6 and cells[1] in ("subject", "computation"):
                profiles[cells[1]] = cells[4].strip("`")
        self.assertEqual(set(profiles), {"subject", "computation"})
        manifest = hashlib.sha256((kit / "suite/manifest.json").read_bytes()).hexdigest()
        checked = 0
        for path in sorted((kit / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            expect = case["expect"]
            if "standing" not in expect or expect.get("machine_facts") is not False:
                continue
            checked += 1
            host = case["input"]["host"]
            system = host["system"] if host else {}
            matches = []
            for entry in entries:
                if (entry.get("kind") == "promotion" and system.get("kind") == "macos"
                        and system.get("os_version") == entry["release"]
                        and entry["evidence_sha256"] not in withdrawn
                        and entry["spec_version"] == "1.1" and entry["manifest_sha256"] == manifest
                        and all(entry[v + "_profile_sha256"] == profiles[v] for v in profiles)):
                    matches.append({k: entry[k] for k in ("evidence_sha256", "tested_commit")})
            actual = expect["standing"]
            self.assertEqual(actual["standing"], "named" if matches else "flagged", f"{case['id']}: standing")
            self.assertEqual(actual["promotions"], matches, f"{case['id']}: promotions")
            self.assertEqual(actual["list"], {"format_version": entries[0]["format_version"], "sha256": hashlib.sha256(data).hexdigest()}, f"{case['id']}: list identity")
            cause = None
            if host:
                variants = list(host["variants"].values())
                if system["kind"] != "macos":
                    cause = "not_macos"
                elif any(v["sandbox_exec_exit"] == 65 for v in variants):
                    cause = "profile_rejected"
                elif any(v["sandbox_exec_exit"] == 71 for v in variants):
                    cause = "nested_sandbox"
                elif any(not v["applied"] for v in variants):
                    cause = "not_applied"
                elif system["arch"] != "arm64":
                    cause = "self_test_architecture"
                elif host["self_test"] == "failed":
                    cause = "self_test_failed"
            self.assertEqual(actual["cause"], cause, f"{case['id']}: gate cause")
        self.assertGreater(checked, 0)

    def test_independent_standings(self):
        self.check_standings(self.target)

    def check_baseline_standings(self, kit):
        entries = [json.loads(line) for line in (TARGET / "named/corpus-list.jsonl").read_bytes().splitlines()]
        removed = {e["evidence_sha256"] for e in entries if e.get("kind") == "withdrawal"}
        active = {e["evidence_sha256"] for e in entries if e.get("kind") == "promotion"} - removed
        checked = 0
        for path in sorted((kit / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            expected = case["expect"].get("baseline_standing")
            if expected is None:
                continue
            checked += 1
            baseline = json.loads((path.parent / case["input"]["baseline"]).read_bytes())
            standings = baseline["standings"]
            values = list(standings.values())
            labels = [v if isinstance(v, str) else v["standing"] for v in values]
            if "flagged" in labels:
                overall = "flagged"
            elif labels and all(v == "named" for v in labels):
                overall = "named"
            elif not labels:
                overall = "no_entries"
            else:
                overall = "made_under_1_0"
            notes = []
            for value in values:
                if isinstance(value, dict) and value["standing"] == "named":
                    digests = [p["evidence_sha256"] for p in value["promotions"]]
                    if digests and all(d not in active for d in digests):
                        for digest in digests:
                            if digest not in notes:
                                notes.append(digest)
            self.assertEqual(expected["overall"], overall, f"{case['id']}: baseline overall")
            self.assertEqual(expected["entries"], standings, f"{case['id']}: baseline entries")
            self.assertEqual(expected["withdrawn"], notes, f"{case['id']}: baseline withdrawal note")
        self.assertGreater(checked, 0)

    def test_independent_baseline_standings(self):
        self.check_baseline_standings(self.target)

    def test_independent_checks_detect_mutations(self):
        for field, check, message in (
                ("standing", self.check_standings, "standing"),
                ("baseline_standing", self.check_baseline_standings, "baseline overall")):
            with self.subTest(field=field), tempfile.TemporaryDirectory(prefix="collection-mutation-") as scratch:
                kit = Path(scratch) / "kit"
                shutil.copytree(self.target, kit)
                check(kit)
                for path in sorted((kit / "cases").glob("*/case.json")):
                    case = json.loads(path.read_bytes())
                    expected = case["expect"].get(field)
                    key = "standing" if field == "standing" else "overall"
                    if expected and expected[key] == "named":
                        expected[key] = "flagged"
                        path.write_text(json.dumps(case))
                        break
                else:
                    self.fail(f"no named {field} mutation candidate")
                with self.assertRaisesRegex(AssertionError, f"{case['id']}: {message}"):
                    check(kit)

    def check_list(self, data):
        lines = data.splitlines(keepends=True)
        self.assertEqual(lines[0], b'{"format_version":"1"}\n')
        entries = [common.load(line) for line in lines]
        schema = json.loads((self.target / "schema/named-list.schema.json").read_bytes())
        for line, entry in zip(lines, entries):
            self.validators["named-list.schema.json"].validate(entry)
            self.assertEqual(line, (json.dumps(entry, separators=(",", ":")) + "\n").encode())
            kind = entry.get("kind", "header")
            self.assertEqual(list(entry), list(schema["$defs"][kind]["properties"]))
        promotions = [e for e in entries[1:] if e["kind"] == "promotion"]
        self.assertEqual(Counter(e["release"] for e in promotions), Counter({"X-test.1": 3, "V-test.1": 1, "Z-test.subject": 1, "Z-test.computation": 1, "W-test.1": 1, "Y-test.1": 1}))
        profiles = {"subject": "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67", "computation": "587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396"}
        manifest = hashlib.sha256((self.target / "suite/manifest.json").read_bytes()).hexdigest()
        for entry in promotions:
            release = entry["release"]
            self.assertEqual(entry["spec_version"], "1.0" if release == "V-test.1" else "1.1")
            for variant, digest in profiles.items():
                self.assertEqual(entry[variant + "_profile_sha256"] == digest, release != "Z-test." + variant)
            self.assertEqual(entry["manifest_sha256"] == manifest, release != "W-test.1")
        withdrawals = [e for e in entries[1:] if e["kind"] == "withdrawal"]
        self.assertEqual([e["evidence_sha256"] for e in withdrawals], [promotions[2]["evidence_sha256"], promotions[7]["evidence_sha256"]])
        self.assertEqual(len({e["evidence_sha256"] for e in promotions}), 8)

    def test_list(self):
        self.check_list((self.target / "named/corpus-list.jsonl").read_bytes())

    def test_correct_subject_digest_is_detected(self):
        data = (self.target / "named/corpus-list.jsonl").read_bytes()
        self.check_list(data)
        entries = [json.loads(line) for line in data.splitlines()]
        subject = next(e for e in entries if e.get("release") == "Z-test.subject")
        subject["subject_profile_sha256"] = "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67"
        mutated = b"".join((json.dumps(e, separators=(",", ":")) + "\n").encode() for e in entries)
        with self.assertRaises(AssertionError):
            self.check_list(mutated)


if __name__ == "__main__":
    unittest.main()
