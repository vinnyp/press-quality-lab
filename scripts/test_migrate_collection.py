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
