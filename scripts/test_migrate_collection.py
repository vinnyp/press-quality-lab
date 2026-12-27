"""Independent schema, preservation and release-gate checks for the migration."""

from collections import Counter
import copy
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
            if not name.startswith(tuple("cases/case-" + str(n) for n in range(158,183))) and name != "named/corpus-list.jsonl" and not (name.startswith("cases/") and name.endswith("/case.json")):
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
                early = case["kind"] == "derivation-only" and (expect["rule"] in {"QT1", "QH3", "QR6", "QP7", "QP10", "QA4", "QA9", "QE4"} or expect["rule"].startswith("QS"))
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
                if case["kind"] == "derivation-only":
                    cause = "not_run"
                self.assertEqual(standing["cause"], cause)
                if case["kind"] == "judge-checked":
                    self.assertEqual(expect["standing"], standing)
                    self.assertEqual(expect["host"], report["host"])

                    machine = old["input"]["verifier"] == "real"
                    self.assertEqual(expect["machine_facts"], machine)
                    anchor = old["expect"]["judge_output"].get("anchor")
                    writes_baseline = isinstance(anchor, dict) and anchor.get("baseline") is not None
                    self.assertEqual(report["baseline_standing"], "flagged" if writes_baseline else "made_under_1_0" if old["input"]["baseline"] else None)
                    if machine:
                        real.append(case["id"])
                        self.assertEqual(expect["host"], {"os_version": None, "os_build": None, "arch": None})
                        self.assertEqual(standing["binary_commit"], "unknown")
        self.assertEqual(real, ["case-069", "case-070", "case-143"])

    def test_anchor_baseline_independent_of_case_id(self):
        with tempfile.TemporaryDirectory(prefix="collection-anchor-") as scratch:
            source = Path(scratch) / SOURCE.name
            target = Path(scratch) / TARGET.name
            shutil.copytree(SOURCE, source)
            shutil.copytree(TARGET, target)
            shutil.copytree(source / "cases/case-143", source / "cases/case-900")
            path = source / "cases/case-900/case.json"
            case = json.loads(path.read_bytes())
            case["id"] = "case-900"
            path.write_text(json.dumps(case, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
            shutil.copytree(source / "cases/case-900", target / "cases/case-900")
            subprocess.run([sys.executable, "-I", "-B", str(SCRIPT), "--kit-1-0", str(source),
                            "--kit-1-1", str(target)], check=True, capture_output=True)
            original = json.loads((target / "cases/case-143/case.json").read_bytes())["expect"]
            copied = json.loads((target / "cases/case-900/case.json").read_bytes())["expect"]
            self.assertIsNotNone(original["baseline_standing"])
            self.assertEqual(original["report"]["baseline_standing"], "flagged")
            self.assertEqual(copied["baseline_standing"], original["baseline_standing"])
            self.assertEqual(copied["report"]["baseline_standing"], original["report"]["baseline_standing"])

    def check_standings(self, kit):
        data = (kit / "named/corpus-list.jsonl").read_bytes()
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
                    matches.append({k: entry[k] for k in ("evidence_sha256", "tested_commit", "build", "arch")})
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

    def check_gate_isolation(self, kit):
        checked = 0
        for path in sorted((kit / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            if int(case["id"][5:]) < 158 or case["kind"] != "judge-checked":
                continue
            cause = case["expect"]["standing"]["cause"]
            if cause is None:
                continue
            checked += 1
            host = case["input"]["host"]
            variants = list(host["variants"].values())
            failures = {
                "system": host["system"]["kind"] != "macos",
                "variants": any(not v["applied"] for v in variants),
                "confinement": not host["confinement"]["applied"],
                "architecture": host["system"]["arch"] != "arm64",
                "self_test": host["self_test"] != "passed",
            }
            guard = {"not_macos": "system", "profile_rejected": "variants",
                     "nested_sandbox": "variants", "not_applied": "variants",
                     "self_test_architecture": "architecture",
                     "self_test_failed": "self_test"}[cause]
            self.assertEqual([k for k, failed in failures.items() if failed], [guard],
                             f"{case['id']}: gate isolation")
        self.assertGreater(checked, 0)

    def check_unobserved_twins(self, kit):
        checked = 0
        for path in sorted((kit / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            # Carried 1.0 cases retain their own concern-specific twin rules.
            if int(case["id"][5:]) < 158:
                continue
            if case["kind"] == "judge-checked" and any(
                    c["result"] == "unobserved" for c in case["expect"]["judge_output"]["checks"]):
                checked += 1
                self.assertIsNotNone(case["twin"], f"{case['id']}: unobserved twin")
                self.assertTrue((kit / "cases" / case["twin"] / "case.json").is_file())
        self.assertGreater(checked, 0)

    def test_gate_isolation(self):
        self.check_gate_isolation(self.target)

    def test_unobserved_twins(self):
        self.check_unobserved_twins(self.target)

    def test_second_round_mutations(self):
        for name, case_id, keys, wrong, check in (
                ("build", "case-158", ("expect", "standing", "promotions", 0, "build"), "WRONG", self.check_standings),
                ("arch", "case-158", ("expect", "standing", "promotions", 0, "arch"), "x86_64", self.check_standings),
                ("gate", "case-168", ("input", "host", "confinement", "applied"), False, self.check_gate_isolation),
                ("twin", "case-168", ("twin",), None, self.check_unobserved_twins)):
            with self.subTest(mutation=name), tempfile.TemporaryDirectory(prefix="collection-review-") as scratch:
                kit = Path(scratch) / "kit"
                shutil.copytree(self.target, kit)
                check(kit)
                path = kit / "cases" / case_id / "case.json"
                case = json.loads(path.read_bytes())
                node = case
                for key in keys[:-1]:
                    node = node[key]
                node[keys[-1]] = wrong
                path.write_text(json.dumps(case))
                with self.assertRaises(AssertionError):
                    check(kit)

    def check_baseline_standings(self, kit):
        entries = [json.loads(line) for line in (kit / "named/corpus-list.jsonl").read_bytes().splitlines()]
        removed = {e["evidence_sha256"] for e in entries if e.get("kind") == "withdrawal"}
        active = {e["evidence_sha256"] for e in entries if e.get("kind") == "promotion"} - removed
        checked = 0
        for path in sorted((kit / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            expected = case["expect"].get("baseline_standing")
            if case["kind"] != "judge-checked":
                continue
            anchor = case["expect"]["judge_output"].get("anchor")
            has_baseline = case["input"]["baseline"] is not None or bool(anchor and anchor.get("baseline"))
            if not has_baseline:
                self.assertIsNone(expected, f"{case['id']}: baseline absent")
                self.assertIsNone(case["expect"]["report"]["baseline_standing"])
                continue
            self.assertIsNotNone(expected, f"{case['id']}: baseline missing")
            checked += 1
            if case["input"]["request"] == "anchor" and case["expect"]["judge_output"].get("anchor", {}).get("baseline"):
                output = case["expect"]["judge_output"]["anchor"]["baseline"]
                standings = {e["check_id"]: {"standing": "flagged", "os_version": None, "os_build": None, "arch": None, "promotions": []} for e in output["entries"]}
            elif case["input"]["baseline"]:
                baseline = json.loads((path.parent / case["input"]["baseline"]).read_bytes())
                standings = baseline.get("standings", {e["check_id"]: "made_under_1_0" for e in baseline["baseline"]["entries"]})
            else:
                self.fail(f"{case['id']}: unexpected baseline standing")
            values = list(standings.values())
            promotions = {e["evidence_sha256"]: e for e in entries if e.get("kind") == "promotion"}
            for value in values:
                if isinstance(value, dict):
                    for promotion in value["promotions"]:
                        entry = promotions[promotion["evidence_sha256"]]
                        self.assertEqual(promotion, {k: entry[k] for k in
                                         ("evidence_sha256", "tested_commit", "build", "arch")},
                                         f"{case['id']}: baseline promotion")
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
            comparison = case["expect"]["judge_output"]["comparison"]
            self.assertEqual(case["expect"]["report"]["baseline_standing"], None if comparison and comparison["result"] == "none" else overall)
            self.assertEqual(case["expect"]["report"]["withdrawn"], notes)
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

    def check_reports(self, kit):
        """QE23 order and QE12 first-match facts, independently of migration."""
        counts = Counter()
        for path in sorted((kit / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            report = case["expect"]["report"]
            rule = case["expect"].get("rule", "")
            early = case["kind"] == "derivation-only" and (rule in {"QT1", "QH3", "QR6", "QP7", "QP10", "QA4", "QA9", "QE4"} or rule.startswith("QS"))
            if early:
                self.assertEqual((report["host"], report["standing"]), ("not_determined", "not_determined"), f"{case['id']}: before host")
                counts["before"] += 1
                continue
            host = case["input"]["host"]
            if case["expect"].get("machine_facts"):
                continue
            facts = {k: host["system"][k] for k in ("os_version", "os_build", "arch")}
            self.assertEqual(report["host"], facts, f"{case['id']}: host facts")
            cause = None
            if case["kind"] == "derivation-only":
                cause = "not_run"
            elif host["system"]["kind"] == "other":
                cause = "not_macos"
            else:
                subject, computation = (host["variants"][v] for v in ("subject", "computation"))
                if 65 in (subject["sandbox_exec_exit"], computation["sandbox_exec_exit"]):
                    cause = "profile_rejected"
                elif 71 in (subject["sandbox_exec_exit"], computation["sandbox_exec_exit"]):
                    cause = "nested_sandbox"
                elif not subject["applied"] or not computation["applied"]:
                    cause = "not_applied"
                elif host["system"]["arch"] != "arm64":
                    cause = "self_test_architecture"
                elif host["self_test"] != "passed":
                    cause = "self_test_failed"
            self.assertEqual(report["standing"]["cause"], cause, f"{case['id']}: report cause")
            if case["kind"] == "judge-checked":
                self.assertEqual(case["expect"]["standing"], report["standing"], f"{case['id']}: record standing")
            counts[cause] += 1
        for cause in ("before", "not_run", "not_macos", "profile_rejected", "nested_sandbox", "not_applied", "self_test_architecture", "self_test_failed", None):
            self.assertGreater(counts[cause], 0, str(cause))

    def test_reports(self):
        self.check_reports(self.target)

    def check_isolating_cases(self, kit):
        source = json.loads((SOURCE / "cases/case-003/case.json").read_bytes())
        for number, cause in ((179, None), (180, "nested_sandbox")):
            directory = kit / "cases" / f"case-{number}"
            case = json.loads((directory / "case.json").read_bytes())
            self.assertEqual(case["expect"]["standing"]["cause"], cause)
            self.assertEqual(case["expect"]["report"]["standing"]["cause"], cause)
            expected_output = json.loads(json.dumps(source["expect"]["judge_output"]))
            expected_input = json.loads((SOURCE / "cases/case-003/input.json").read_bytes())
            # QA7: these checks belong to later steps in case-003's runbooks.
            stopped = {
                "1fb8e6965810606292e22338f844141fa8097198462963047741ed3c61e54001",
                "4b706a089b7a8c7601c0d50d1e1c9c47cd8635faf1334225b0a70b1f3bc81031",
                "9623eb5a406665080cc0129a9343999df5edb20e0fff534403e6de500e3d522b",
                "963c1e2a3a08632079188934de4afbc9c812ea5ffb8e68aa0438ea0146233fca",
                "cb3a5f752c37a4168fea870c44c67f3163164ffccbd78de2d98716935f2db707",
                "d6dc3cd95c0be6e70be785de622873725766581e73375324438490c5b3319577",
            }
            if number == 179:
                for evidence in expected_input["evidence"]:
                    if evidence["check_id"] in stopped:
                        evidence["reason"] = "earlier_step_failed"
                for check in expected_output["checks"]:
                    if check["id"] in stopped:
                        check["reason"] = "earlier_step_failed"
            self.assertEqual(case["expect"]["judge_output"], expected_output)
            self.assertEqual((directory / "input.json").read_bytes(), (json.dumps(expected_input, ensure_ascii=False, indent=2) + "\n").encode())
            self.assertEqual(case["twin"], "case-001")
            host = case["input"]["host"]
            self.assertEqual(host["variants"]["computation"], {"applied": True, "sandbox_exec_exit": None})
            self.assertEqual(host["variants"]["subject"], {"applied": number == 179, "sandbox_exec_exit": None if number == 179 else 71})
            self.assertEqual(host["confinement"], {"applied": number == 180, "sandbox_exec_exit": 71 if number == 179 else None})
        directory = kit / "cases/case-181"
        case = json.loads((directory / "case.json").read_bytes())
        baseline = json.loads((directory / case["input"]["baseline"]).read_bytes())
        self.assertEqual((baseline["baseline_version"], baseline["spec_version"]), ("1.1", "1.1"))
        self.assertEqual(baseline["baseline"], {"entries": []})
        self.assertEqual(baseline["standings"], {})
        self.assertEqual(case["expect"]["baseline_standing"], {"overall": "no_entries", "entries": {}, "withdrawn": []})
        self.assertIsNone(case["expect"]["report"]["baseline_standing"])
        self.assertEqual(case["twin"], "case-130")
        original = json.loads((SOURCE / "cases/case-130/case.json").read_bytes())["expect"]["judge_output"]
        original["comparison"] = {"result": "none", "rule": "B1", "next_action": None, "entries": [], "new": []}
        self.assertEqual(case["expect"]["judge_output"], original)
        judge_input = json.loads((directory / "input.json").read_bytes())
        self.assertEqual(judge_input["baseline"], {"entries": []})

    def test_isolating_cases(self):
        self.check_isolating_cases(self.target)

    def test_isolating_case_mutations(self):
        for number, keys, wrong in (
                (179, ("expect", "standing", "cause"), "nested_sandbox"),
                (180, ("expect", "standing", "cause"), None),
                (181, ("expect", "report", "baseline_standing"), "no_entries")):
            with self.subTest(case=number), tempfile.TemporaryDirectory(prefix="collection-isolation-") as scratch:
                kit = Path(scratch) / "kit"
                shutil.copytree(self.target, kit)
                self.check_isolating_cases(kit)
                path = kit / "cases" / f"case-{number}" / "case.json"
                case = json.loads(path.read_bytes())
                node = case
                for key in keys[:-1]:
                    node = node[key]
                node[keys[-1]] = wrong
                path.write_text(json.dumps(case))
                with self.assertRaises(AssertionError):
                    self.check_isolating_cases(kit)

    def check_catalog(self, kit):
        self.validators["census-catalog.schema.json"].validate(json.loads((kit / "census/catalog.json").read_bytes()))

    def test_catalog(self):
        self.check_catalog(self.target)

    def test_new_checks_detect_mutations(self):
        # Each independent mutation starts from a passing copy and changes one value.
        mutations = []
        cases = [json.loads(p.read_bytes()) for p in sorted((self.target / "cases").glob("*/case.json"))]
        early = next(c for c in cases if c["expect"]["report"]["host"] == "not_determined")
        mutations.append(("early", early["id"], ("report", "host"), {}, self.check_reports))
        for cause in ("not_run", "not_macos", "profile_rejected", "nested_sandbox", "not_applied", "self_test_architecture", "self_test_failed", None):
            c = next(c for c in cases if isinstance(c["expect"]["report"]["standing"], dict) and c["expect"]["report"]["standing"]["cause"] == cause and not c["expect"].get("machine_facts"))
            mutations.append((str(cause), c["id"], ("report", "standing", "cause"), "not_run" if cause is None else None, self.check_reports))
        for label in ("made_under_1_0", "named", "flagged"):
            c = next(c for c in cases if c["expect"].get("baseline_standing") and c["expect"]["baseline_standing"]["overall"] == label)
            mutations.append((label, c["id"], ("baseline_standing", "overall"), "flagged" if label != "flagged" else "named", self.check_baseline_standings))
        for name, case_id, keys, wrong, check in mutations:
            with self.subTest(mutation=name), tempfile.TemporaryDirectory(prefix="collection-value-") as scratch:
                kit = Path(scratch) / "kit"
                shutil.copytree(self.target, kit)
                check(kit)
                path = kit / "cases" / case_id / "case.json"
                c = json.loads(path.read_bytes())
                value = c["expect"]
                for key in keys[:-1]:
                    value = value[key]
                value[keys[-1]] = wrong
                path.write_text(json.dumps(c))
                with self.assertRaises(AssertionError):
                    check(kit)
        with tempfile.TemporaryDirectory(prefix="collection-catalog-") as scratch:
            kit = Path(scratch) / "kit"
            shutil.copytree(self.target, kit)
            self.check_catalog(kit)
            path = kit / "census/catalog.json"
            catalog = json.loads(path.read_bytes())
            catalog["entries"][0]["subject"]["accepted"] = "unknown"
            path.write_text(json.dumps(catalog))
            with self.assertRaises(jsonschema.ValidationError):
                self.check_catalog(kit)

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


class Migration12Tests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.kit = ROOT / "docs/specs/conformance-collection-1.2"
        cls.scratch = tempfile.TemporaryDirectory(prefix="collection-12-migration-")
        cls.addClassCleanup(cls.scratch.cleanup)
        cls.target = Path(cls.scratch.name) / cls.kit.name
        shutil.copytree(cls.kit, cls.target)
        cls.script = ROOT / "scripts/migrate-collection-1.2.py"
        cls.run_migration()
        schemas = {p.name: json.loads(p.read_bytes()) for p in (cls.kit / "schema").glob("*.json")}
        registry = Registry().with_resources((n, Resource.from_contents(v)) for n, v in schemas.items())
        cls.validator = jsonschema.Draft202012Validator(schemas["case.schema.json"], registry=registry)

    @classmethod
    def run_migration(cls):
        subprocess.run([sys.executable, "-I", "-B", str(cls.script), "--kit-1-1", str(TARGET),
                        "--kit-1-2", str(cls.target)], check=True, capture_output=True)

    def test_corpus_versions(self):
        data = (self.target / "named/corpus-list.jsonl").read_bytes()
        self.assertEqual(data, (self.kit / "named/corpus-list.jsonl").read_bytes())
        entries = [json.loads(line) for line in data.splitlines()][1:]
        promotions = [e for e in entries if e["kind"] == "promotion"]
        self.assertEqual([e["release"] for e in promotions],
                         ["X-test.1"] * 3 + ["V-test.1", "Z-test.subject",
                          "Z-test.computation", "W-test.1", "Y-test.1", "C-test.1"])
        self.assertEqual([e["spec_version"] for e in promotions],
                         ["1.2"] * 3 + ["1.0"] + ["1.2"] * 4 + ["1.1"])
        manifest = hashlib.sha256((self.kit / "suite/manifest.json").read_bytes()).hexdigest()
        for index, entry in enumerate(promotions, 1):
            self.assertEqual(entry["tested_commit"], hashlib.sha256(f"corpus-commit-{index}".encode()).hexdigest()[:40])
            self.assertEqual(entry["evidence_sha256"], hashlib.sha256(f"corpus-evidence-{index}".encode()).hexdigest())
            if entry["release"] == "C-test.1":
                self.assertEqual(entry["manifest_sha256"], "ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1")
            elif entry["release"] == "W-test.1":
                self.assertNotEqual(entry["manifest_sha256"], manifest)
            else:
                self.assertEqual(entry["manifest_sha256"], manifest)
        self.assertEqual([e["evidence_sha256"] for e in entries if e["kind"] == "withdrawal"],
                         [promotions[2]["evidence_sha256"], promotions[7]["evidence_sha256"]])

    def expected_case(self, old):
        # This oracle names every permitted change literally, independently of the script.
        case = json.loads(json.dumps(old))
        case["rules"].append("QL6")
        case["input"]["mode"] = "offline"
        case["input"]["live"] = None
        case["live_expect"] = None
        report = case["expect"]["report"]
        report["report_version"] = "2"
        report["mode"] = "offline"
        report["live"] = None
        report["refusal"] = None
        identity = hashlib.sha256((self.kit / "named/corpus-list.jsonl").read_bytes()).hexdigest()
        for standing in (case["expect"].get("standing"), report["standing"]):
            if isinstance(standing, dict):
                standing["list"]["sha256"] = identity
        return case

    def assert_migration(self, old, actual):
        self.assertEqual(self.expected_case(old), actual)

    def test_reproduction(self):
        before = MigrationTests.snapshot(self.target)
        self.run_migration()
        self.assertEqual(before, MigrationTests.snapshot(self.target))
        for name, data in before.items():
            if name.startswith("cases/") or name in {"CASES.md", "named/corpus-list.jsonl"}:
                self.assertEqual(data, (self.kit / name).read_bytes(), name)

    @staticmethod
    def judge_output_bytes(raw):
        text = raw.decode("utf-8")
        start = text.index('"judge_output":') + len('"judge_output":')
        while text[start].isspace():
            start += 1
        _, end = json.JSONDecoder().raw_decode(text, start)
        return text[start:end].encode("utf-8")

    def test_preservation_and_schema(self):
        paths = sorted((TARGET / "cases").glob("*/case.json"))
        self.assertEqual(len(paths), 176)
        for path in paths:
            with self.subTest(case=path.parent.name):
                directory = self.target / "cases" / path.parent.name
                old = json.loads(path.read_bytes())
                actual = json.loads((directory / "case.json").read_bytes())
                self.assert_migration(old, actual)
                self.validator.validate(actual)
                if "judge_output" in old["expect"]:
                    self.assertEqual(self.judge_output_bytes(path.read_bytes()),
                                     self.judge_output_bytes((directory / "case.json").read_bytes()))
                for auxiliary in path.parent.iterdir():
                    if auxiliary.name != "case.json":
                        self.assertEqual(auxiliary.read_bytes(), (directory / auxiliary.name).read_bytes(), auxiliary.name)
                subject = json.loads((directory / old["input"]["subject_file"]).read_bytes())
                original_subject = json.loads((path.parent / old["input"]["subject_file"]).read_bytes())
                self.assertEqual(subject["subject_file_version"], original_subject["subject_file_version"])

    def test_each_allowed_field_and_forbidden_field(self):
        old = json.loads((TARGET / "cases/case-001/case.json").read_bytes())
        passing = json.loads((self.target / "cases/case-001/case.json").read_bytes())
        self.assert_migration(old, passing)
        rows = [
            (("input", "mode"), "live"), (("input", "live"), {}),
            (("live_expect",), {}),
            (("rules",), old["rules"]),
            (("expect", "standing", "list", "sha256"), "0" * 64),
            (("expect", "report", "standing", "list", "sha256"), "0" * 64),
            (("expect", "report", "report_version"), "1"),
            (("expect", "report", "mode"), "live"),
            (("expect", "report", "live"), {}),
            (("expect", "report", "refusal"), {}),
            (("input", "verifier"), "real"),
        ]
        for path, value in rows:
            with self.subTest(field=path):
                changed = json.loads(json.dumps(passing))
                parent = changed
                for key in path[:-1]:
                    parent = parent[key]
                self.assertNotEqual(parent[path[-1]], value)
                parent[path[-1]] = value
                with self.assertRaises(AssertionError):
                    self.assert_migration(old, changed)



class Migration13Tests(unittest.TestCase):
    source = ROOT / "docs/specs/conformance-collection-1.2"
    kit = ROOT / "docs/specs/conformance-collection-1.3"

    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix="collection-13-migration-")
        cls.addClassCleanup(cls.scratch.cleanup)
        cls.target = Path(cls.scratch.name) / cls.kit.name
        cls.run_migration()

    @classmethod
    def run_migration(cls):
        subprocess.run([sys.executable, "-I", "-B", str(ROOT / "scripts/migrate-collection-1.3.py"),
                        "--kit-1-2", str(cls.source), "--kit-1-3", str(cls.target)],
                       check=True, capture_output=True)

    def test_live_writer_and_budget_references(self):
        spec = importlib.util.spec_from_file_location('collection_live_rules', self.kit / 'common.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        subject = json.loads((self.kit / 'examples/subject-file-06.json').read_text())
        self.assertEqual(module.live_command_errors(subject), [])
        budget = subject['live']['mcp']['output_budget']
        declared = budget['tool']
        budget['tool'] = 'absent'
        self.assertEqual(module.live_command_errors(subject),
                         ['QL48: output budget tool is not declared: absent'])
        budget['tool'] = declared
        writer = next(c for c in subject['live']['commands'] if c['remote_effect'] == 'writes')
        safe = writer['remote_safe']
        writer['remote_safe'] = None
        self.assertEqual(module.live_command_errors(subject),
                         ["QL12: writer remote_safe is null: ['add']"])
        writer['remote_safe'] = safe
        tool = next(t for t in subject['live']['mcp']['tools'] if t['remote_effect'] == 'writes')
        tool['remote_safe'] = None
        self.assertEqual(module.live_command_errors(subject),
                         ['QL12: writer remote_safe is null: add_widget'])
        tool['remote_safe'] = {'placeholder': 'safety'}
        self.assertEqual(module.live_command_errors(subject), [])

    def test_live_call_ranges(self):
        spec = importlib.util.spec_from_file_location('call_ranges', self.kit / 'common.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        subject = json.loads((self.kit / 'examples/subject-file-06.json').read_text())
        self.assertEqual(module.live_command_errors(subject), [])
        placeholder = copy.deepcopy(subject)
        placeholder['live']['mcp'] = {'placeholder': 'server declaration'}
        self.assertEqual(module.live_command_errors(placeholder), [])
        for field, values in [('calls', [None, {'min': 0, 'max': 1}, {'min': 65536, 'max': 65536}]),
                              ('calls_per_start', [{'min': 0, 'max': 0}, {'min': 65536, 'max': 65536}])]:
            for value in values:
                planted = copy.deepcopy(subject)
                target = planted['live']['mcp']['tools'][0] if field == 'calls' else planted['live']['mcp']
                target[field] = value
                self.assertEqual(module.live_command_errors(planted), [])
        for field in ('calls', 'calls_per_start'):
            for value in ({'max': 1}, [], {'min': 0, 'max': 1, 'extra': 0}, {'min': -1, 'max': 1}, {'min': 0, 'max': 65537},
                          {'min': 0.5, 'max': 1}, {'min': False, 'max': 1},
                          {'min': 0, 'max': True}, {'min': 0, 'max': 1.5},
                          {'min': 2, 'max': 1}):
                with self.subTest(field=field, value=value):
                    planted = copy.deepcopy(subject)
                    target = planted['live']['mcp']['tools'][0] if field == 'calls' else planted['live']['mcp']
                    target[field] = value
                    message = ('QL12: calls.min exceeds calls.max: list_widgets' if field == 'calls' and value == {'min': 2, 'max': 1}
                               else ('QL12: invalid calls range: list_widgets' if field == 'calls'
                                     else 'QL13: invalid calls_per_start range'))
                    self.assertEqual(module.live_command_errors(planted), [message])
        planted = copy.deepcopy(subject)
        planted['live']['mcp']['tools'][0]['calls'] = {'min': 0, 'max': 0}
        self.assertEqual(module.live_command_errors(planted), ['QL12: invalid calls range: list_widgets'])

    def test_live_declaration_relationships(self):
        spec = importlib.util.spec_from_file_location('collection_live_relationships', self.kit / 'common.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        subject = json.loads((self.kit / 'examples/subject-file-06.json').read_text())
        self.assertEqual(module.live_command_errors(subject), [])
        rows = [
            ('duplicate_tool', lambda s: s['live']['mcp']['tools'].append(copy.deepcopy(s['live']['mcp']['tools'][0])),
             ['QL12: duplicate live tool: list_widgets']),
            ('calls_bounds', lambda s: s['live']['mcp']['tools'][0].update(calls={'min': 3, 'max': 2}),
             ['QL12: calls.min exceeds calls.max: list_widgets']),
            ('read_safety', lambda s: s['live']['mcp']['tools'][0].update(remote_safe=False),
             ['QL12: read remote_safe is not null: list_widgets']),
            ('read_grade_argument', lambda s: s['live']['mcp']['tools'][0].update(per_grade_arg={'argument': 'grade'}),
             ['QL12: read has per_grade_arg: list_widgets']),
            ('writer_store_arguments', lambda s: next(c for c in s['live']['commands'] if c['words'] == ['add']).update(store_only_args=[]),
             ["QL12: writer has store_only_args: ['add']"]),
        ]
        for name, mutate, expected in rows:
            with self.subTest(name=name):
                planted = copy.deepcopy(subject)
                mutate(planted)
                self.assertEqual(module.live_command_errors(planted), expected)

    def test_offline_live_command_references(self):
        spec = importlib.util.spec_from_file_location("collection_13_common", self.kit / "common.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        for number in (721, 723, 732):
            subject = json.loads((self.kit / f"cases/case-{number}/subject.json").read_bytes())
            self.assertEqual(module.live_command_errors(subject), [])
            entry = subject["live"]["commands"][0]
            entry["words"] = ["undeclared"]
            self.assertEqual(module.live_command_errors(subject),
                             ["QL12: live command is not declared: ['undeclared']"])
        entry["words"] = ["list"]
        subject["live"]["commands"].append(dict(entry))
        self.assertEqual(module.live_command_errors(subject),
                         ["QL12: duplicate live command: ['list']"])

    def test_subject_refusal_range_runner_control(self):
        spec = importlib.util.spec_from_file_location('refused_call_range', self.kit / 'common.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        with tempfile.TemporaryDirectory(prefix='refused-call-range-') as scratch:
            cases = Path(scratch)
            target = cases / 'case-999'
            shutil.copytree(self.kit / 'cases/case-570', target)
            path = target / 'case.json'
            case = json.loads(path.read_text())
            case['id'] = 'case-999'
            path.write_text(json.dumps(case))
            self.assertEqual(module.collection_cases(self.kit, cases, [], 1), 0)
            case['expect']['exit_code'] = 4
            path.write_text(json.dumps(case))
            with self.assertRaisesRegex(module.Error, r"^case-999: QL12: invalid calls range: \['list'\]$"):
                module.collection_cases(self.kit, cases, [], 1)

    def test_offline_live_command_runner_control(self):
        from unittest.mock import patch
        spec = importlib.util.spec_from_file_location("collection_13_control", self.kit / "common.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        with tempfile.TemporaryDirectory(prefix="offline-live-control-") as scratch:
            cases = Path(scratch)
            target = cases / "case-721"
            shutil.copytree(self.kit / "cases/case-721", target)
            with patch.object(module, "execute", side_effect=RuntimeError("judge reached")):
                with self.assertRaisesRegex(RuntimeError, "^judge reached$"):
                    module.collection_cases(self.kit, cases, [], 1)
                path = target / "subject.json"
                subject = json.loads(path.read_bytes())
                subject["live"]["commands"][0]["words"] = ["undeclared"]
                path.write_text(json.dumps(subject))
                with self.assertRaisesRegex(module.Error,
                        r"^case-721: QL12: live command is not declared: \['undeclared'\]$"):
                    module.collection_cases(self.kit, cases, [], 1)

    def test_derivation_live_command_runner_control(self):
        spec = importlib.util.spec_from_file_location("collection_13_derivation_control", self.kit / "common.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        with tempfile.TemporaryDirectory(prefix="derivation-live-control-") as scratch:
            cases = Path(scratch)
            target = cases / "case-900"
            shutil.copytree(self.kit / "cases/case-723", target)
            meta = json.loads((target / "case.json").read_bytes())
            meta["id"] = "case-900"
            (target / "case.json").write_text(json.dumps(meta))
            # The derivation-only refusal is accepted before planting a QL12 defect.
            module.collection_cases(self.kit, cases, [], 1)
            path = target / "subject.json"
            subject = json.loads(path.read_bytes())
            subject["live"]["commands"][0]["words"] = ["undeclared"]
            path.write_text(json.dumps(subject))
            with self.assertRaisesRegex(module.Error,
                    r"^case-900: QL12: live command is not declared: \['undeclared'\]$"):
                module.collection_cases(self.kit, cases, [], 1)

    def test_trial_timeout_seams(self):
        schema = json.loads((self.target / "schema/case.schema.json").read_text())
        for kind in ("live", "live_plan_only", "live_unset"):
            seam = schema["$defs"][kind]["properties"]["seams"]["items"]
            validator = jsonschema.Draft202012Validator(seam)
            for value in ("1", "9", "10", "99", "100", "599", "600", "999", "1000", "1199"):
                with self.subTest(kind=kind, valid=value):
                    self.assertEqual(list(validator.iter_errors({"name": "trial-timeout", "value": value})), [])
            for value in ("0", "1200", "2000", "01", "-1", "1.0", "1\n", "", " 1"):
                with self.subTest(kind=kind, invalid=value):
                    errors = list(validator.iter_errors({"name": "trial-timeout", "value": value}))
                    self.assertEqual(len(errors), 1)
                    self.assertIn(errors[0].validator, ("pattern", "not"))
                    self.assertEqual(list(errors[0].absolute_path), ["value"])

    def test_case_agent_script_control(self):
        from unittest.mock import patch
        spec = importlib.util.spec_from_file_location("collection_agent_control", self.kit / "common.py")
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        with tempfile.TemporaryDirectory(prefix="case-agent-control-") as scratch:
            cases = Path(scratch) / "cases"
            cases.mkdir()
            target = cases / "case-900"
            shutil.copytree(self.kit / "cases/case-718", target)
            path = target / "case.json"
            meta = json.loads(path.read_bytes())
            meta["id"] = "case-900"
            meta["input"]["agent_script"] = "agent.json"
            path.write_text(json.dumps(meta))
            (target / "agent.json").write_bytes(b"synthetic agent")
            plan_path = target / meta["input"]["live"]["plan"]
            plan = json.loads(plan_path.read_bytes())
            plan["steering"]["agent_script"] = hashlib.sha256(b"synthetic agent").hexdigest()
            plan_path.write_text(json.dumps(plan))
            with patch.object(module, "execute", side_effect=RuntimeError("judge reached")):
                with self.assertRaisesRegex(RuntimeError, "^judge reached$"):
                    module.collection_cases(self.kit, cases, [], 1)
                # The external twin passes the digest check, so only locality refuses it.
                (cases.parent / "agent.json").write_bytes(b"synthetic agent")
                meta["input"]["agent_script"] = "../../agent.json"
                path.write_text(json.dumps(meta))
                with self.assertRaisesRegex(module.Error, "^case agent script must be a filename$"):
                    module.case_agent_script(target, meta)
                meta["input"]["agent_script"] = "agent.json"
                path.write_text(json.dumps(meta))
                (target / "agent.json").write_bytes(b"changed agent")
                with self.assertRaisesRegex(module.Error, "^case-900: agent script digest differs from plan$"):
                    module.collection_cases(self.kit, cases, [], 1)

    def assert_reproduction(self, kit):
        expected = MigrationTests.snapshot(kit)
        actual = MigrationTests.snapshot(self.target)
        owned = {"cases", "examples", "recordings", "named", "schema", "promotions"}
        migrated_cases = {p.name for p in (self.source / "cases").iterdir()}
        expected_owned = {name: data for name, data in expected.items()
                          if Path(name).parts[0] in owned and
                          (Path(name).parts[0] != "cases" or
                           Path(name).parts[1] in migrated_cases)}
        actual_owned = {name: data for name, data in actual.items()
                        if Path(name).parts[0] in owned}
        self.assertEqual(set(expected_owned), set(actual_owned))
        for name, data in expected_owned.items():
            self.assertEqual(data, actual_owned[name], name)
        for name in MigrationTests.snapshot(self.source):
            if name == "KIT.sha256" or name.startswith("cases/case-484/"):
                continue
            self.assertIn(name.replace("conformance-collection-1.2", "conformance-collection-1.3")
                          if name.startswith("promotions/") else name, set(expected), name)

    def test_carried_recording_definitions(self):
        for definition in sorted((self.source / 'recordings/definitions').glob('*.json')):
            relative = definition.relative_to(self.source)
            expected = json.loads(definition.read_text())
            expected['facts']['spec_version'] = '1.2'
            for kit in (self.kit, self.target):
                with self.subTest(definition=definition.name, kit=str(kit)):
                    self.assertEqual(json.loads((kit / relative).read_text()), expected)

    def test_promotion_kit_paths(self):
        for kit in (self.kit, self.target):
            with self.subTest(kit=kit.name):
                paths = {p.relative_to(kit / "promotions").as_posix()
                         for p in (kit / "promotions").rglob("*") if p.is_file()}
                self.assertIn("trees/base/docs/specs/conformance-collection-1.3/schema/named-list.schema.json", paths)
                self.assertFalse(any("conformance-collection-1.2" in name for name in paths),
                                 "promotion fixtures retain predecessor kit paths")

    def test_reproduction(self):
        self.assert_reproduction(self.kit)
        self.run_migration()
        self.assert_reproduction(self.kit)

    def test_reproduction_ownership(self):
        with tempfile.TemporaryDirectory(prefix="collection-13-ownership-") as scratch:
            kit = Path(scratch) / "kit"
            shutil.copytree(self.kit, kit)
            self.assert_reproduction(kit)
            stray = kit / "schema/stray.json"
            stray.write_text("{}\n")
            with self.assertRaises(AssertionError) as caught:
                self.assert_reproduction(kit)
            self.assertIn("schema/stray.json", str(caught.exception))
            stray.unlink()
            clause = kit / "collection-rules.md"
            original = clause.read_bytes()
            clause.unlink()
            with self.assertRaises(AssertionError) as caught:
                self.assert_reproduction(kit)
            self.assertIn("collection-rules.md", str(caught.exception))
            clause.write_bytes(original + b"\nHand-authored draft amendment.\n")
            self.assert_reproduction(kit)

    def test_hand_authored_case_preserved(self):
        with tempfile.TemporaryDirectory(prefix="collection-13-authored-") as scratch:
            kit = Path(scratch) / self.kit.name
            shutil.copytree(self.target, kit)
            authored = kit / "cases/case-authored"
            authored.mkdir()
            case = authored / "case.json"
            case.write_bytes(b'{"hand_authored": true}\n')
            before = MigrationTests.snapshot(authored)
            subprocess.run([sys.executable, "-I", "-B",
                            str(ROOT / "scripts/migrate-collection-1.3.py"),
                            "--kit-1-2", str(self.source), "--kit-1-3", str(kit)],
                           check=True, capture_output=True)
            self.assertEqual(before, MigrationTests.snapshot(authored))
            self.assert_reproduction(kit)
            migrated = kit / "cases/case-001/case.json"
            value = json.loads(migrated.read_bytes())
            value["input"]["scope"] = ["steering"]
            migrated.write_text(json.dumps(value))
            with self.assertRaises(AssertionError) as caught:
                self.assert_reproduction(kit)
            self.assertIn("cases/case-001/case.json", str(caught.exception))

    def test_case_inventory(self):
        old = {p.name for p in (self.source / "cases").iterdir()}
        actual = {p.name for p in (self.kit / "cases").iterdir()}
        self.assertIn("case-484", old)
        self.assertNotIn("case-484", actual)
        self.assertEqual(old - {"case-484"}, actual & old)
        self.assertIn("retired by R43", (self.kit / "CASES.md").read_text())

    def test_corpus_list(self):
        name = "named/corpus-list.jsonl"
        self.assertEqual((self.source / name).read_bytes(), (self.kit / name).read_bytes())

    def test_judge_bytes(self):
        for path in sorted((self.kit / "cases").glob("*/case.json")):
            relative = path.relative_to(self.kit)
            old = self.source / relative
            if not old.parent.exists():
                continue
            with self.subTest(case=path.parent.name):
                case = json.loads(old.read_bytes())
                if "judge_output" in case["expect"]:
                    self.assertEqual(Migration12Tests.judge_output_bytes(old.read_bytes()),
                                     Migration12Tests.judge_output_bytes(path.read_bytes()))
                for name in ("input.json", "preimages.json"):
                    if (old.parent / name).exists():
                        self.assertEqual((old.parent / name).read_bytes(), (path.parent / name).read_bytes())

    def assert_case_fields(self, old, actual):
        expected = json.loads(json.dumps(old))
        def update(value):
            if isinstance(value, dict):
                for key, item in value.items():
                    if key == "report_version" and item == "2":
                        value[key] = "3"
                    elif key == "plan_version" and item == "1":
                        value[key] = "2"
                    else:
                        update(item)
            elif isinstance(value, list):
                for item in value:
                    update(item)
        update(expected)
        self.assertEqual(expected, actual)

    def test_case_fields_and_auxiliaries(self):
        for path in sorted((self.kit / "cases").rglob("*")):
            if not path.is_file():
                continue
            old = self.source / path.relative_to(self.kit)
            if not old.parent.exists():
                continue
            with self.subTest(file=str(path.relative_to(self.kit))):
                if path.name in {"case.json", "plan.json"}:
                    self.assert_case_fields(json.loads(old.read_bytes()), json.loads(path.read_bytes()))
                else:
                    self.assertEqual(old.read_bytes(), path.read_bytes())

    def test_unchanged_files_and_schema_fields(self):
        for path in sorted(self.source.rglob("*")):
            if not path.is_file():
                continue
            relative = path.relative_to(self.source)
            if relative.parts[0] in {"cases", "examples", "promotions"} or str(relative) in {
                    "KIT.sha256", "CASES.md", "collection-rules.md", "collection-contract.md", "live-and-replay.md"}:
                continue
            actual = (self.kit / relative).read_bytes()
            with self.subTest(file=str(relative)):
                if relative.parts[0] != "schema":
                    if relative.parts[:2] == ("recordings", "definitions"):
                        expected = json.loads(path.read_bytes())
                        expected["facts"]["spec_version"] = "1.2"
                        self.assertEqual(expected, json.loads(actual))
                    elif relative.parts[0] in {"recordings", "named"}:
                        self.assertEqual(path.read_bytes(), actual)
                    continue
                expected = json.loads(path.read_bytes())
                updated = json.loads(actual)
                def metadata(value):
                    if isinstance(value, dict):
                        for key, item in value.items():
                            if key in {"title", "description"} and isinstance(item, str):
                                value[key] = item.replace("Conformance collection 1.2", "Conformance collection 1.3")
                            else:
                                metadata(item)
                    elif isinstance(value, list):
                        for item in value:
                            metadata(item)
                metadata(expected)
                changed = {
                    "subject-file.schema.json": {"subject_file_version", "steering"},
                    "stated-plan.schema.json": {"plan_version", "scope", "steering", "notices"},
                    "record.schema.json": {"record_version", "spec_version", "steering"},
                    "baseline.schema.json": {"baseline_version", "spec_version", "live_preimages"},
                    "case.schema.json": {"input", "covers"},
                    "json-report.schema.json": {"report_version", "refusal", "steering"},
                }
                if path.name in changed:
                    for key, value in expected["properties"].items():
                        if key not in changed[path.name]:
                            self.assertEqual(value, updated["properties"][key], key)
                    continue
                if path.name == "recording-set.schema.json":
                    expected["$defs"]["facts"]["properties"]["spec_version"] = {"enum": ["1.2", "1.3"]}
                self.assertEqual(expected, updated)

    def test_forbidden_field_detected(self):
        name = "cases/case-001/case.json"
        old = json.loads((self.source / name).read_bytes())
        actual = json.loads((self.kit / name).read_bytes())
        self.assert_case_fields(old, actual)
        actual["input"]["verifier"] = "real"
        self.assertNotEqual(old["input"]["verifier"], "real")
        with self.assertRaises(AssertionError):
            self.assert_case_fields(old, actual)

    def test_version_schemas_and_examples(self):
        schemas = {p.name: json.loads(p.read_bytes()) for p in (self.kit / "schema").glob("*.json")}
        registry = Registry().with_resources((n, Resource.from_contents(v)) for n, v in schemas.items())
        for name, field, value in [("record", "record_version", "1.3"),
                                   ("record", "spec_version", "1.3"),
                                   ("baseline", "baseline_version", "1.3"),
                                   ("baseline", "spec_version", "1.3"),
                                   ("json-report", "report_version", "3"),
                                   ("stated-plan", "plan_version", "2")]:
            prop = schemas[name + ".schema.json"]["properties"][field]
            if name == "baseline":
                self.assertEqual(prop["enum"], ["1.2", "1.3"])
            else:
                self.assertEqual(prop["const"], value)
        self.assertEqual(schemas["recording-set.schema.json"]["$defs"]["facts"]["properties"]["spec_version"],
                         {"enum": ["1.2", "1.3"]})
        for path in sorted((self.source / "examples").rglob("*.json")):
            relative = path.relative_to(self.source)
            kind = next((name for name in schemas if path.name.startswith(name.removesuffix(".schema.json") + "-")), None)
            if kind is None:
                continue
            validator_old = jsonschema.Draft202012Validator(json.loads((self.source / "schema" / kind).read_bytes()),
                                                          registry=Registry().with_resources(
                                                              (p.name, Resource.from_contents(json.loads(p.read_bytes())))
                                                              for p in (self.source / "schema").glob("*.json")))
            validator = jsonschema.Draft202012Validator(schemas[kind], registry=registry)
            expected = json.loads(path.read_bytes())
            actual = json.loads((self.kit / relative).read_bytes())
            if path.name.startswith(("record-", "baseline-")):
                for field in ("record_version", "baseline_version", "spec_version"):
                    if expected.get(field) == "1.2":
                        expected[field] = "1.3"
            if str(relative) == "examples/invalid/json-report-QE23-01.json":
                self.assertEqual(expected["report_version"], "3")
                expected["report_version"] = "2"
                self.assertEqual(expected, actual)
            else:
                self.assert_case_fields(expected, actual)
            before = sorted((list(e.absolute_path), e.validator) for e in validator_old.iter_errors(json.loads(path.read_bytes())))
            after = sorted((list(e.absolute_path), e.validator) for e in validator.iter_errors(json.loads((self.kit / relative).read_bytes())))
            with self.subTest(example=str(relative)):
                if kind == "baseline.schema.json" and any(location[:1] == ["live_preimages"] for location, _ in before):
                    # The discriminated union wraps the original plain-branch fault.
                    def nested(errors):
                        for error in errors:
                            yield (list(error.absolute_path), error.validator)
                            yield from nested(error.context)
                    wrapped = list(nested(validator.iter_errors(actual)))
                    self.assertTrue(after)
                    for fault in before:
                        self.assertIn(fault, wrapped)
                else:
                    self.assertEqual(before, after)

    def test_steering_schema_examples(self):
        schemas = {p.name: json.loads(p.read_bytes()) for p in (self.kit / "schema").glob("*.json")}
        registry = Registry().with_resources((n, Resource.from_contents(v)) for n, v in schemas.items())
        for path in sorted((self.kit / "examples/invalid").glob("*.json")):
            number = int(path.stem.rsplit("-", 1)[1])
            if number < 80 or number >= (91 if path.name.startswith("baseline-") else 88):
                continue
            kind = path.stem.rsplit("-", 2)[0]
            with self.subTest(example=path.name):
                check = jsonschema.Draft202012Validator(schemas[kind + ".schema.json"], registry=registry)
                positive = self.kit / "examples" / f"{kind}-{number:02}.json"
                good = json.loads(positive.read_bytes())
                bad = json.loads(path.read_bytes())
                check.validate(good)
                errors = list(check.iter_errors(bad))
                faults = {(tuple(e.absolute_path), e.validator, e.message) for e in errors}
                self.assertEqual(len(faults), 1, [e.message for e in errors])
                expected_faults = {
                    "subject-file": {80: ((), None), 81: ((), "required"), 82: (("steering",), "type")},
                    "stated-plan": {80: ((), "required"), 81: (("scope",), "enum"),
                        82: ((), None), 83: (("notices", 4), "enum"),
                        84: (("steering",), "type"), 85: (("steering",), "type")},
                    "record": {80: ((), "required"), 81: (("live", "approval"), "required"),
                        82: (("live",), "oneOf"), 83: (("steering",), "type"),
                        84: ((), None), 85: (("live", "approval"), None),
                        86: (("live",), "oneOf"), 87: (("live",), "oneOf")},
                    "json-report": {80: (("steering",), "type"),
                        81: (("refusal",), "oneOf"), 82: (("refusal",), "oneOf"),
                        83: (("refusal",), "oneOf")},
                    "case": {80: (("input", "agent"), "type"),
                        81: (("input", "agent_script"), "type"), 82: (("input", "trial_store"), "type"),
                        83: (("input", "steering_cap"), "type"), 84: (("input", "live"), "oneOf"),
                        85: (("covers", 4), "pattern"), 86: (("input", "steering_cap"), "type"),
                        87: (("input", "steering_cap"), "type")},
                    "baseline": {
                        80: (("live_preimages", "0" * 64), "oneOf"),
                        81: (("live_preimages", "0" * 64), "oneOf"),
                        82: (("live_preimages", "0" * 64), "oneOf"),
                        **{n: (("baseline_version",), "enum") for n in range(83, 87)},
                        **{n: (("spec_version",), "enum") for n in range(87, 91)},
                    },
                }
                self.assertEqual({(tuple(e.absolute_path), e.validator) for e in errors},
                                 {expected_faults[kind][number]})
                # Each negative twin changes exactly one member (or adds/removes one).
                def differences(a, b):
                    if isinstance(a, dict) and isinstance(b, dict):
                        return len(a.keys() ^ b.keys()) + sum(differences(a[k], b[k]) for k in a.keys() & b.keys())
                    return int(a != b)
                self.assertEqual(differences(good, bad), 1)

    def test_migration_preserves_existing_runner(self):
        path = self.target / "common.py"
        original = path.read_bytes()
        try:
            path.write_bytes(original + b"\n# Hand-authored draft amendment.\n")
            expected = path.read_bytes()
            self.run_migration()
            self.assertEqual(path.read_bytes(), expected)
        finally:
            path.write_bytes(original)

    def test_schema_followup_examples(self):
        schemas = {p.name: json.loads(p.read_bytes()) for p in (self.target / "schema").glob("*.json")}
        registry = Registry().with_resources((n, Resource.from_contents(v)) for n, v in schemas.items())
        for kind, numbers, location, keyword in (
            ("json-report", range(88, 89), ("steering",), "type"),
            ("json-report", range(89, 95), ("refusal",), "oneOf"),
            ("record", range(88, 89), ("steering",), "type"),
            ("baseline", range(97, 98), ("live_preimages", "0" * 64), "oneOf"),
            ("baseline", range(91, 93), ("spec_version",), "const"),
            ("baseline", range(93, 95), ("baseline_version",), "enum"),
            ("baseline", range(95, 97), ("spec_version",), "enum"),
            ("case", range(88, 90), ("input", "live"), "oneOf"),
            ("case", range(90, 124), ("covers", 0), "pattern"),
        ):
            check = jsonschema.Draft202012Validator(schemas[kind + ".schema.json"], registry=registry)
            for number in numbers:
                with self.subTest(kind=kind, number=number):
                    good = json.loads((self.target / "examples" / f"{kind}-{number}.json").read_bytes())
                    check.validate(good)
                    paths = list((self.target / "examples/invalid").glob(f"{kind}-*-{number}.json"))
                    self.assertEqual(len(paths), 1)
                    errors = list(check.iter_errors(json.loads(paths[0].read_bytes())))
                    self.assertEqual([(tuple(e.absolute_path), e.validator) for e in errors],
                                     [(location, keyword)] * (2 if kind == "case" and number < 90 else 1),
                                     [e.message for e in errors])

    def test_case_mode_tags_exact(self):
        schema = json.loads((self.target / "schema/case.schema.json").read_bytes())
        check = jsonschema.Draft202012Validator(schema["properties"]["covers"]["items"])
        for tag in ("offline:steering:refused", "replay:steering:refused",
                    "replay:compare:refused", "live:compare:refused",
                    "live:steering:refused", "live:steering:runs",
                    "live:conformance+steering:runs",
                    "live:conformance+destructive+steering:runs"):
            check.validate("mode:" + tag)
        for mode, scopes in (
                ("offline", ("conformance", "conformance+destructive", "steering")),
                ("replay", ("conformance", "conformance+destructive", "steering")),
                ("live", ("conformance", "conformance+destructive", "steering",
                          "conformance+steering", "conformance+destructive+steering", "compare"))):
            for scope in scopes:
                with self.subTest(mode=mode, scope=scope):
                    self.assertFalse(check.is_valid(f"mode:{mode}:{scope}"),
                                     "three-part mode tag accepted")

    def test_case_invalid_cli_strings(self):
        schema = json.loads((self.target / "schema/case.schema.json").read_bytes())
        for field, values in (("agent", ("scripted", "live", "", "unknown")),
                              ("steering_cap", ("0.25", "-1", "01", "1.0", "", "1e2")),
                              ("agent_script", ("agent.json",)),
                              ("trial_store", ("trials",))):
            check = jsonschema.Draft202012Validator(schema["properties"]["input"]["properties"][field])
            for value in values:
                with self.subTest(field=field, value=value):
                    check.validate(value)
            self.assertFalse(check.is_valid(1))

    def test_schema_metadata_version(self):
        def inspect(value):
            if isinstance(value, dict):
                for key, item in value.items():
                    if key in {"title", "description"} and isinstance(item, str):
                        self.assertNotIn("Conformance collection 1.2", item)
                    inspect(item)
            elif isinstance(value, list):
                for item in value:
                    inspect(item)
        paths = sorted((self.target / "schema").glob("*.json"))
        self.assertTrue(paths)
        for path in paths:
            with self.subTest(schema=path.name):
                value = json.loads(path.read_bytes())
                self.assertIn("title", value)
                original = json.loads((self.source / "schema" / path.name).read_bytes())
                if "Conformance collection 1.2" in original["title"]:
                    self.assertIn("Conformance collection 1.3", value["title"])
                    with self.assertRaises(AssertionError):
                        inspect(original)
                inspect(value)

    def test_steering_refusal_rule_exact(self):
        schema = json.loads((self.target / "schema/json-report.schema.json").read_bytes())
        registry = Registry().with_resources(
            (p.name, Resource.from_contents(json.loads(p.read_bytes())))
            for p in (self.target / "schema").glob("*.json"))
        check = jsonschema.Draft202012Validator(schema, registry=registry)
        report = json.loads((self.target / "examples/json-report-89.json").read_bytes())
        report["refusal"] = {"rule": "LS37", "cause": "agent_policy_managed"}
        check.validate(report)
        for rule in ("LS38", "LS370"):
            with self.subTest(rule=rule):
                report["refusal"]["rule"] = rule
                errors = list(check.iter_errors(report))
                self.assertEqual([(tuple(e.absolute_path), e.validator) for e in errors],
                                 [(("refusal",), "oneOf")])
                self.assertTrue(any(e.validator == "pattern" and
                                    list(e.absolute_path) == ["refusal", "rule"]
                                    for e in errors[0].context))

    def test_steering_prompt_scheme_exact(self):
        schema = json.loads((self.target / "schema/baseline.schema.json").read_bytes())
        registry = Registry().with_resources(
            (p.name, Resource.from_contents(json.loads(p.read_bytes())))
            for p in (self.target / "schema").glob("*.json"))
        check = jsonschema.Draft202012Validator(schema, registry=registry)
        baseline = json.loads((self.target / "examples/baseline-11.json").read_bytes())
        baseline["live_preimages"]["0" * 64] = {
            "scheme": "pql-steering-prompt-1", "prompt": "find-listing"}
        check.validate(baseline)
        baseline["live_preimages"]["0" * 64]["scheme"] = "another-prompt-scheme"
        errors = list(check.iter_errors(baseline))
        self.assertEqual([(tuple(e.absolute_path), e.validator) for e in errors],
                         [(("live_preimages", "0" * 64), "oneOf")])

    def test_plain_live_preimage_unchanged(self):
        old = json.loads((self.source / "schema/baseline.schema.json").read_bytes())
        actual = json.loads((self.kit / "schema/baseline.schema.json").read_bytes())
        self.assertEqual(old["$defs"]["live_preimage"], actual["$defs"]["live_preimage"])

    def test_hand_edited_schema_is_not_reproduced(self):
        path = self.target / "schema/subject-file.schema.json"
        original = path.read_bytes()
        try:
            schema = json.loads(original)
            schema["properties"]["steering"] = {"type": "array"}
            path.write_text(json.dumps(schema))
            with self.assertRaises(AssertionError) as caught:
                self.assert_reproduction(self.kit)
            self.assertIn("schema/subject-file.schema.json", str(caught.exception))
        finally:
            path.write_bytes(original)

def judge_binary(scratch):
    """The published judge is `pql judge`: PQL_JUDGE names a built binary, else one is built."""
    import os
    named = os.environ.get("PQL_JUDGE")
    if named:
        return Path(named)
    binary = Path(scratch) / "pql"
    built = subprocess.run(["go", "build", "-o", str(binary), "./cmd/pql"], cwd=ROOT, capture_output=True)
    if built.returncode != 0:
        raise unittest.SkipTest("no judge binary: set PQL_JUDGE or install Go")
    return binary


class Migration14Tests(unittest.TestCase):
    """Collection 1.4's cases come from sealed 1.3's by the rules the script names, and by no other."""

    source = ROOT / "docs/specs/conformance-collection-1.3"
    kit = ROOT / "docs/specs/conformance-collection-1.4"
    allowed_rules = {"QE25", "QL66"}
    allowed_tags = {"family:mcp:hints", "row:QL66.3"}

    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix="collection-14-migration-")
        cls.addClassCleanup(cls.scratch.cleanup)
        cls.target = Path(cls.scratch.name) / cls.kit.name
        cls.target.mkdir()
        subprocess.run([sys.executable, "-I", "-B", str(ROOT / "scripts/migrate-collection-1.4.py"),
                        "--kit-1-3", str(cls.source), "--kit-1-4", str(cls.target),
                        "--judge", str(judge_binary(cls.scratch.name))],
                       check=True, capture_output=True)

    def test_refuses_to_replace_cases(self):
        with tempfile.TemporaryDirectory(prefix="collection-14-existing-") as scratch:
            kept = Path(scratch) / "cases" / "case-001" / "case.json"
            kept.parent.mkdir(parents=True)
            kept.write_text("kept", encoding="utf-8")
            run = subprocess.run([sys.executable, "-I", "-B", str(ROOT / "scripts/migrate-collection-1.4.py"),
                                  "--kit-1-3", str(self.source), "--kit-1-4", scratch, "--judge", "unused"],
                                 capture_output=True, text=True)
            self.assertNotEqual(run.returncode, 0)
            self.assertIn("refusing to replace the cases", run.stderr)
            self.assertEqual(kept.read_text(encoding="utf-8"), "kept")

    @staticmethod
    def load(path):
        return json.loads(Path(path).read_text(encoding="utf-8"))

    @classmethod
    def normalised(cls, case, hinted):
        """A case with the fields a named rule changes removed: QE23/QL60 (report version and
        `listed`), QE25 (its rule), QL66 (the hint check's judge output, count, tags and rule)."""
        case = copy.deepcopy(case)
        report = case["expect"]["report"]
        report["report_version"] = None
        report.pop("listed", None)
        case["rules"] = [r for r in case["rules"] if r not in cls.allowed_rules]
        if hinted:
            case["covers"] = [t for t in case["covers"] if t not in cls.allowed_tags]
            case["expect"].pop("judge_output", None)
            case["expect"].pop("exit_code", None)
            case["expect"].pop("judge_exit_code", None)
            families = report["live"]["summary"]["families"]
            report["live"]["summary"]["families"] = [f for f in families if f["family"] != "mcp"]
        return case

    @classmethod
    def offline_differences(cls, old, new):
        """An offline judge-checked case that QP15 to QP19 change: its case, input and preimages
        differ only by the three probes' checks, their evidence, the judge's output and what
        follows from it, and (rule 2) the subject file's version and `add`'s opt-outs."""
        found = []
        before, after = cls.load(old / "case.json"), cls.load(new / "case.json")
        a, b = copy.deepcopy(before), copy.deepcopy(after)
        for case in (a, b):
            case["expect"]["report"]["report_version"] = None
            case["expect"]["report"].pop("listed", None)
            for field in ("judge_output", "exit_code", "causes"):
                case["expect"].pop(field, None)
            case["rules"] = [r for r in case["rules"] if r not in ("QP1", "QP15", "QP16", "QP17", "QP18", "QE24", "QE25")]
            case["covers"] = [t for t in case["covers"] if not t.startswith(("row:QP1", "cause:"))]
        b["invocations"] = [k for k in b["invocations"] if k in a["invocations"]]
        if a != b:
            found.append("case.json")
        if any(k not in after["invocations"] for k in before["invocations"]):
            found.append("invocations lost")
        probes = ("unknown_flag", "flag_named", "long_argument")
        pre_old, pre_new = cls.load(old / "preimages.json"), cls.load(new / "preimages.json")
        added = set(pre_new) - set(pre_old)
        if ({k: v for k, v in pre_new.items() if k not in added} != pre_old or
                any(pre_new[i]["probe"] not in probes for i in added)):
            found.append("preimages.json")
        in_old, in_new = cls.load(old / "input.json"), cls.load(new / "input.json")
        for key in ("required", "evidence"):
            field = "id" if key == "required" else "check_id"
            kept = [r for r in in_new[key] if r[field] not in added]
            if kept != in_old[key] or {r[field] for r in in_new[key]} - {r[field] for r in kept} != added:
                found.append("input.json " + key)
        if {k: v for k, v in in_old.items() if k not in ("required", "evidence")} != {k: v for k, v in in_new.items() if k not in ("required", "evidence")}:
            found.append("input.json other")
        name = after["input"]["subject_file"]
        subject_old, subject_new = cls.load(old / name), cls.load(new / name)
        if subject_old != subject_new:
            subject_new["subject_file_version"] = subject_old["subject_file_version"]
            subject_new.pop("live", None)
            for command in subject_new["commands"]:
                command.pop("probe_opt_outs", None)
            if subject_old != subject_new:
                found.append(name)
        for other in sorted({p.name for p in old.iterdir()} - {"case.json", "input.json", "preimages.json", name}):
            if (old / other).read_bytes() != (new / other).read_bytes():
                found.append(other)
        return found

    @classmethod
    def unexpected_differences(cls, old, new):
        """Everything that differs between a 1.3 case folder and its 1.4 form and is not a
        change a named rule makes."""
        found = []
        old_case, new_case = cls.load(old / "case.json"), cls.load(new / "case.json")
        if (old_case["input"]["mode"], old_case["kind"]) == ("offline", "judge-checked") and (old / "case.json").read_bytes() != (new / "case.json").read_bytes():
            return cls.offline_differences(old, new)
        hinted = (new / "input.json").exists() and (
            len(cls.load(new / "input.json")["required"]) != len(cls.load(old / "input.json")["required"]))
        if cls.normalised(old_case, hinted) != cls.normalised(new_case, hinted):
            found.append("case.json")
        names = {p.name for p in old.iterdir()} | {p.name for p in new.iterdir()}
        for name in sorted(names - {"case.json"}):
            before, after = old / name, new / name
            if not before.exists() or not after.exists():
                found.append(name + " is not in both")
            elif name == "plan.json":
                a, b = cls.load(before), cls.load(after)
                for key in ("plan_version", "exclusions", "gaps"):
                    a.pop(key, None)
                    b.pop(key, None)
                if a != b:
                    found.append(name)
            elif name in ("input.json", "preimages.json") and hinted:
                a, b = cls.load(before), cls.load(after)
                if name == "preimages.json":
                    added = set(b) - set(a)
                    if len(added) != 1 or {k: v for k, v in b.items() if k not in added} != a:
                        found.append(name)
                else:
                    ids_added = {r["id"] for r in b["required"]} - {r["id"] for r in a["required"]}
                    for key in ("required", "evidence"):
                        a[key] = [r for r in a[key]]
                        b[key] = [r for r in b[key] if r.get("id", r.get("check_id")) not in ids_added]
                    if len(ids_added) != 1 or a != b:
                        found.append(name)
            elif before.read_bytes() != after.read_bytes():
                found.append(name)
        return found

    def folders(self):
        return sorted(p.name for p in (self.source / "cases").iterdir() if p.is_dir())

    def test_only_named_rules_change_a_case(self):
        for name in self.folders():
            with self.subTest(case=name):
                self.assertEqual(self.unexpected_differences(self.source / "cases" / name, self.target / "cases" / name), [])

    def test_planted_difference_fails(self):
        """The comparison fails when a migrated case differs in anything but the listed fields."""
        copy_root = Path(self.scratch.name) / "planted"
        shutil.copytree(self.target / "cases", copy_root)
        mcp = next(n for n in self.folders() if "family:mcp:hints" in self.load(self.target / "cases" / n / "case.json")["covers"])
        live = next(n for n in self.folders() if (self.source / "cases" / n / "plan.json").exists()
                    and n != mcp and not (self.target / "cases" / n / "preimages.json").exists() is False)
        def plant(name, edit):
            path = copy_root / name / edit[0]
            value = self.load(path)
            edit[1](value)
            path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
            try:
                return self.unexpected_differences(self.source / "cases" / name, copy_root / name)
            finally:
                shutil.copy2(self.target / "cases" / name / edit[0], path)
        self.assertEqual(self.unexpected_differences(self.source / "cases" / mcp, copy_root / mcp), [])
        self.assertEqual(plant(mcp, ("case.json", lambda v: v["expect"]["report"].update(standing="flagged"))), ["case.json"])
        self.assertEqual(plant(mcp, ("case.json", lambda v: v["expect"]["report"]["live"]["summary"]["families"][0].update(judged=99))), ["case.json"])
        self.assertEqual(plant(mcp, ("plan.json", lambda v: v["totals"].update(calls=v["totals"].get("calls", 0) + 1))), ["plan.json"])
        self.assertEqual(plant(mcp, ("input.json", lambda v: v["required"][0].update(dimension="execution"))), ["input.json"])
        self.assertEqual(plant(live, ("plan.json", lambda v: v.update(nonce="1" * 32))), ["plan.json"])

    def test_counts_by_kind_and_mode(self):
        changed = Counter()
        for name in self.folders():
            old, new = self.source / "cases" / name, self.target / "cases" / name
            case = self.load(new / "case.json")
            same = (old / "case.json").read_bytes() == (new / "case.json").read_bytes()
            changed[(case["input"]["mode"], case["kind"], "left" if same else "changed")] += 1
        self.assertEqual(changed, Counter({
            ("offline", "derivation-only", "changed"): 35,
            ("offline", "judge-checked", "changed"): 143, ("offline", "judge-checked", "left"): 3,
            ("live", "derivation-only", "changed"): 40, ("live", "judge-checked", "changed"): 244,
            ("replay", "derivation-only", "changed"): 5, ("replay", "judge-checked", "changed"): 255}))

    def offline_changed(self):
        for name in self.folders():
            old, new = self.source / "cases" / name, self.target / "cases" / name
            case = self.load(new / "case.json")
            if ((case["input"]["mode"], case["kind"]) == ("offline", "judge-checked") and
                    (old / "case.json").read_bytes() != (new / "case.json").read_bytes()):
                yield name, case, old, new

    def test_offline_flag_checks(self):
        """QP1: the made-up-flag, flag-named and long-argument checks of a migrated offline case
        are exactly one of each for every declared `safe` command that has not opted out, when
        `store_backed` is `true`; each id is the SHA-256 of its preimage, whose fields come from the
        subject file (QE2), and the check's evidence names the one invocation of QP15's own run."""
        flag = "--pql-no-such-flag-7b3e"
        dimensions = {"unknown_flag": "graceful-failure", "flag_named": "error-message-quality", "long_argument": "robustness"}
        seen = 0
        for name, case, _, new in self.offline_changed():
            seen += 1
            subject = self.load(new / case["input"]["subject_file"])
            pre = self.load(new / "preimages.json")
            document = self.load(new / "input.json")
            wanted = []
            if subject["facts"].get("store_backed") is True:
                for command in subject["commands"]:
                    if command["class"] == "destructive":
                        continue
                    opted = command.get("probe_opt_outs", {})
                    for probe in dimensions:
                        if (probe == "long_argument" and "long_argument" in opted) or (probe != "long_argument" and "unknown_flag" in opted):
                            continue
                        wanted.append((tuple(command["words"]), probe))
            found = sorted((tuple(p["words"]), p["probe"]) for p in pre.values() if p["probe"] in dimensions)
            self.assertEqual(sorted(wanted), found, name)
            required = {r["id"]: r for r in document["required"]}
            for check_id, p in pre.items():
                if p["probe"] not in dimensions:
                    continue
                command = next(c for c in subject["commands"] if c["words"] == p["words"])
                args, env = [], {}
                for setting in subject["offline"]:
                    if p["words"] in setting["applies_to"]:
                        args += setting["args"]
                        env.update(setting["env"])
                self.assertEqual((p["offline_args"], p["env"]), (args, {k: hashlib.sha256(v.encode()).hexdigest() for k, v in env.items()}), name)
                self.assertEqual(p["budget_seconds"], command["budget_seconds"], name)
                self.assertEqual(p["parameters"], {"exit_codes": command["exit_codes"], **({"length": 4096} if p["probe"] == "long_argument" else {"flag": flag})}, name)
                self.assertEqual(p["dimension"], dimensions[p["probe"]], name)
                self.assertEqual(hashlib.sha256(json.dumps(p, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest(), check_id, name)
                self.assertEqual((required[check_id]["crediting"], required[check_id]["empty_satisfiable"]), (p["probe"] != "long_argument", False), name)
                evidence = next(e for e in document["evidence"] if e["check_id"] == check_id)
                self.assertEqual([t["id"] for t in evidence["targets"]], [check_id], name)
        self.assertEqual(seen, 143)

    def test_offline_rules_two_and_three(self):
        """The owner's two rules: a file moved to version 1.3 differs only in its version, the `live` section a
        version 1.1 or later file must hold (QS1) and `add`'s opt-outs, with the reason `needs a name`; the files of the older versions that stay,
        one of each of 1.0, 1.1 and 1.2, are byte for byte the sealed ones and carry gaps."""
        moved, kept = [], {}
        for name, case, old, new in self.offline_changed():
            file = case["input"]["subject_file"]
            if (old / file).read_bytes() != (new / file).read_bytes():
                moved.append(name)
                subject = self.load(new / file)
                self.assertEqual(subject["subject_file_version"], "1.3", name)
                self.assertNotIn("placeholder", json.dumps(subject["live"]), name)
                for command in subject["commands"]:
                    self.assertEqual(command.get("probe_opt_outs"), {"unknown_flag": "needs a name", "long_argument": "needs a name"} if command["words"] == ["add"] else None, name)
            else:
                version = self.load(new / file)["subject_file_version"]
                kept.setdefault(version, []).append(name)
                self.assertEqual(case["expect"]["exit_code"] == 4 or case["expect"]["exit_code"] == 1, True, name)
        self.assertEqual(sorted(kept), ["1.0", "1.1", "1.2"])
        self.assertGreater(len(moved), 0)
        by = {n: c for n, c, _, _ in self.offline_changed()}
        for name, case in by.items():
            twin = case["twin"]
            if twin in by:
                file = case["input"]["subject_file"]
                same = (self.target / "cases" / name / file).read_bytes() == (self.source / "cases" / name / file).read_bytes()
                twin_same = (self.target / "cases" / twin / by[twin]["input"]["subject_file"]).read_bytes() == (self.source / "cases" / twin / by[twin]["input"]["subject_file"]).read_bytes()
                self.assertEqual(same, twin_same, name + " and its twin " + twin)

    def test_offline_planted_difference_fails(self):
        copy_root = Path(self.scratch.name) / "planted-offline"
        shutil.copytree(self.target / "cases", copy_root)
        name, case, old, _ = next(self.offline_changed())
        def plant(file, edit):
            path = copy_root / name / file
            value = self.load(path)
            edit(value)
            path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
            try:
                return self.unexpected_differences(old, copy_root / name)
            finally:
                shutil.copy2(self.target / "cases" / name / file, path)
        self.assertEqual(self.unexpected_differences(old, copy_root / name), [])
        self.assertIn("case.json", plant("case.json", lambda v: v["expect"]["report"].update(standing="flagged")))
        self.assertIn("input.json required", plant("input.json", lambda v: v["required"][0].update(dimension="execution")))
        self.assertIn("preimages.json", plant("preimages.json", lambda v: v.update(dict([(k, dict(p, store="x")) for k, p in list(v.items())[:1]]))))

    def test_schemas(self):
        schemas = [self.load(p) for p in (self.kit / "schema").glob("*.json")]
        registry = Registry().with_resources((s["$id"], Resource.from_contents(s)) for s in schemas)
        def check(name):
            return jsonschema.Draft202012Validator(self.load(self.kit / "schema" / name), registry=registry)
        case, report, plan = check("case.schema.json"), check("json-report.schema.json"), check("stated-plan.schema.json")
        for name in self.folders():
            new = self.target / "cases" / name
            if (self.source / "cases" / name / "case.json").read_bytes() == (new / "case.json").read_bytes():
                continue
            value = self.load(new / "case.json")
            with self.subTest(case=name):
                case.validate(value)
                report.validate(value["expect"]["report"])
                if (new / "plan.json").exists():
                    plan.validate(self.load(new / "plan.json"))

    def test_hint_check(self):
        """QL66: one check per MCP grade, discoverability, never crediting, held; its id is the
        live id of its preimage; the judge's counts follow."""
        ids = importlib.util.module_from_spec(spec := importlib.util.spec_from_file_location(
            "collection_ids", ROOT / "scripts/collection_ids.py"))
        spec.loader.exec_module(ids)
        seen = 0
        for name in self.folders():
            old, new = self.source / "cases" / name, self.target / "cases" / name
            if not (new / "preimages.json").exists() or (new / "case.json").read_bytes() == (old / "case.json").read_bytes():
                continue
            if self.load(new / "case.json")["input"]["mode"] == "offline":
                continue
            pre = self.load(new / "preimages.json")
            hints = [(i, p) for i, p in pre.items() if p.get("family") == "mcp" and p["probe"] == "hints"]
            subject = self.load(new / "subject.json")
            mcp = isinstance(subject["live"]["mcp"], dict) and any(p.get("family") == "mcp" for p in pre.values())
            self.assertEqual(len(hints), 1 if mcp else 0, name)
            if not mcp:
                continue
            seen += 1
            (check_id, preimage), = hints
            self.assertEqual(ids.live_id(preimage, credentials=subject["live"]["credentials"], environment={}), check_id)
            self.assertEqual(preimage["dimension"], "discoverability")
            self.assertIsNone(preimage["invocation"])
            names = [t["name"] for t in preimage["parameters"]["tools"]]
            self.assertEqual(names, sorted(names))
            document = self.load(new / "input.json")
            row = next(r for r in document["required"] if r["id"] == check_id)
            self.assertEqual((row["crediting"], row["empty_satisfiable"]), (False, False))
            result = next(c for c in self.load(new / "case.json")["expect"]["judge_output"]["checks"] if c["id"] == check_id)
            self.assertEqual(result["result"], "held_non_crediting")
        self.assertEqual(seen, 54)

    def test_listed_shapes(self):
        for name in self.folders():
            new = self.target / "cases" / name
            case = self.load(new / "case.json")
            report = case["expect"]["report"]
            if case["input"]["mode"] == "offline":
                if report["report_version"] != "4":
                    self.assertEqual(report.get("listed", "absent"), "absent", name)
                elif report["standing"] == "not_determined":
                    self.assertIsNone(report["listed"], name)
                else:
                    listed = report["listed"]
                    self.assertIsNone(listed["hints"])
                    self.assertIsNone(listed["exclusions"])
                    self.assertEqual(listed["refusals"] is None, "destructive" not in case["input"]["scope"], name)
                continue
            self.assertEqual(report["report_version"], "4")
            listed = report["listed"]
            if listed is None:
                self.assertIsNone(report["live"], name)
                continue
            self.assertIsNone(listed["probes"])
            self.assertIsNone(listed["refusals"])
            self.assertEqual(listed["rows"] is None, case["input"]["scope"] == ["steering"], name)
            self.assertEqual(listed["hints"] is None, "family:mcp:hints" not in case["covers"], name)
            self.assertEqual(listed["exclusions"]["entries"], [])


class Migration15Tests(unittest.TestCase):
    """QE23, QL60 and QE25: migrate sealed expectations without a collector."""

    source = ROOT / "docs/specs/conformance-collection-1.4"
    kit = ROOT / "docs/specs/conformance-collection-1.5"

    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix="collection-15-migration-")
        cls.addClassCleanup(cls.scratch.cleanup)
        cls.target = Path(cls.scratch.name) / "target"
        cls.script = ROOT / "scripts/migrate-collection-1.5.py"
        subprocess.run([sys.executable, "-I", "-B", str(cls.script),
                        "--kit-1-4", str(cls.source), "--kit-1-5", str(cls.target)],
                       check=True, capture_output=True)

    def test_corpus_profiles_and_preservation(self):
        path = self.target / "named/corpus-list.jsonl"
        self.assertTrue(path.exists(), "migration must produce QR15 corpus list")
        old = [json.loads(line) for line in (self.source / "named/corpus-list.jsonl").read_bytes().splitlines()]
        new = [json.loads(line) for line in path.read_bytes().splitlines()]
        self.assertEqual(len(old), len(new))
        for before, after in zip(old, new):
            preserved = {k: v for k, v in before.items() if k not in
                         {"spec_version", "manifest_sha256", "subject_profile_sha256"}}
            self.assertEqual(preserved, {k: v for k, v in after.items() if k in preserved})
            if after.get("kind") != "promotion":
                self.assertEqual(before, after)
                continue
            release = after["release"]
            self.assertEqual(after["spec_version"], "1.1" if release == "C-test.1" else "1.0" if release == "V-test.1" else "1.5")
            self.assertEqual(after["manifest_sha256"],
                "ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1" if release == "C-test.1" else
                before["manifest_sha256"] if release == "W-test.1" else
                "344c37943ae75931473f927617dcd67030ab943a5bfb1c1651d12e10bc24eeb3")
            self.assertEqual(after["subject_profile_sha256"],
                "97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67" if release == "C-test.1" else
                before["subject_profile_sha256"] if release == "Z-test.subject" else
                "d385a96b8e917357de155c56c2ed28290090d20a1ae95e565a0bb55955eb0079")
        self.assertEqual(path.read_bytes(), (self.kit / "named/corpus-list.jsonl").read_bytes())
        self.assertEqual(path.read_bytes(), (ROOT / "internal/scripted/corpus-list.jsonl").read_bytes())

    def test_reproduces_cases(self):
        actual = {p.relative_to(self.target / "cases"): p.read_bytes()
                  for p in (self.target / "cases").rglob("*") if p.is_file()}
        # A case written for 1.5 alone (ids from case-970) has no 1.4 source to migrate.
        migrated = {name.parts[0] for name in actual}
        wanted = {p.relative_to(self.kit / "cases"): p.read_bytes()
                  for p in (self.kit / "cases").rglob("*")
                  if p.is_file() and p.relative_to(self.kit / "cases").parts[0] in migrated}
        self.assertEqual(wanted.keys(), actual.keys())
        for name in wanted:
            self.assertEqual(wanted[name], actual[name], str(name))

    def test_refuses_to_replace_cases(self):
        before = (self.target / "cases/case-001/case.json").read_bytes()
        args = [sys.executable, "-I", "-B", str(self.script),
                "--kit-1-4", str(self.source), "--kit-1-5", str(self.target)]
        result = subprocess.run(args, capture_output=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertEqual((self.target / "cases/case-001/case.json").read_bytes(), before)
        subprocess.run(args + ["--replace-cases"], check=True, capture_output=True)
        self.assertEqual((self.target / "cases/case-001/case.json").read_bytes(), before)

    @staticmethod
    def differences(old, new):
        # Compare every byte outside the named additions, including ancillary files.
        found = []
        names = {p.name for p in old.iterdir()} | {p.name for p in new.iterdir()}
        for name in sorted(names):
            a, b = old / name, new / name
            if not a.exists() or not b.exists():
                found.append(name)
            elif name != "case.json":
                if a.read_bytes() != b.read_bytes():
                    found.append(name)
            else:
                old_identity = hashlib.sha256((Migration15Tests.source / "named/corpus-list.jsonl").read_bytes()).hexdigest().encode()
                new_identity = hashlib.sha256((Migration15Tests.kit / "named/corpus-list.jsonl").read_bytes()).hexdigest().encode()
                left = json.loads(a.read_bytes().replace(old_identity, new_identity))
                right = json.loads(b.read_bytes())
                report = right["expect"]["report"]
                report["report_version"] = "4"
                listed = report["listed"]
                if listed is not None:
                    listed.pop("masks", None)
                    listed.pop("stdin", None)
                    if listed["rows"] is not None:
                        listed["rows"].pop("unused", None)
                        for location in listed["rows"]["locations"]:
                            location.pop("description", None)
                        for reason in listed["rows"]["may_be_empty"]:
                            reason.pop("description", None)
                            reason.pop("inherited", None)
                    if listed["refusals"] is not None:
                        listed["refusals"].pop("previews", None)
                        for check in listed["refusals"]["checks"]:
                            check.pop("kind", None)
                if left != right:
                    found.append(name)
        return found

    def test_only_named_fields_change(self):
        for old in sorted((self.source / "cases").iterdir()):
            with self.subTest(case=old.name):
                self.assertEqual(self.differences(old, self.target / "cases" / old.name), [])

    def test_planted_difference_in_every_file_kind(self):
        seen = set()
        with tempfile.TemporaryDirectory(prefix="collection-15-planted-") as scratch:
            for old in sorted((self.source / "cases").iterdir()):
                for file in sorted(old.iterdir()):
                    if file.name in seen:
                        continue
                    seen.add(file.name)
                    new = Path(scratch) / old.name
                    if not new.exists():
                        shutil.copytree(self.target / "cases" / old.name, new)
                    planted = new / file.name
                    original = planted.read_bytes()
                    if file.name == "case.json":
                        value = json.loads(original)
                        value["expect"]["exit_code"] = 99
                        planted.write_text(json.dumps(value))
                    else:
                        planted.write_bytes(original + b" ")
                    self.assertIn(file.name, self.differences(old, new), file.name)
                    planted.write_bytes(original)
        self.assertTrue({"case.json", "subject.json", "plan.json", "input.json",
                         "preimages.json", "baseline.json"}.issubset(seen))

    def test_counts_by_kind_and_mode(self):
        counts = Counter()
        for path in (self.target / "cases").glob("*/case.json"):
            case = json.loads(path.read_bytes())
            counts[(case["input"]["mode"], case["kind"])] += 1
            self.assertNotEqual(path.read_bytes(), (self.source / "cases" / path.parent.name / "case.json").read_bytes())
        self.assertEqual(counts, Counter({
            ("offline", "judge-checked"): 210, ("offline", "derivation-only"): 37,
            ("live", "judge-checked"): 270, ("live", "derivation-only"): 49,
            ("replay", "judge-checked"): 281, ("replay", "derivation-only"): 5}))

    def test_replay_mask_fixture_audit(self):
        # QL70 counts bodies, including earlier calls for the mark, never headers.
        # All red twin cases have fixtures without a secret-bearing body source.
        switches = json.loads((ROOT / "testdata/fake-api/switches.json").read_bytes())
        red_cases = []
        for path in sorted((self.source / "cases").glob("*/case.json")):
            case = json.loads(path.read_bytes())
            if case["input"]["mode"] != "replay" or not (path.parent / "input.json").exists():
                continue
            evidence = json.loads((path.parent / "input.json").read_bytes())["evidence"]
            if not any(e["outcome"] == "not_held" for e in evidence):
                continue
            red_cases.append(case["id"])
            live = case["input"]["live"]
            if live["recording"] != "twin":
                self.assertEqual(case["id"], "case-575")
                recording = self.source / "recordings" / live["recording"]
                for exchanges in (recording / "exchanges").glob("*.jsonl"):
                    for line in exchanges.read_text().splitlines():
                        response = json.loads(line).get("response")
                        if response is not None:
                            self.assertNotIn("pqlmasked", response.get("body") or "")
                continue
            self.assertIn(live["fixture"], {"default", "small", "deleted", "off-origin-host", "long-random", "hex16"})
            fixture = json.loads((ROOT / "testdata/fake-api" / (live["fixture"] + ".json")).read_bytes())
            subject = json.loads((path.parent / case["input"]["subject_file"]).read_bytes())
            self.assertEqual(subject["live"]["response_credentials"], [])
            for resource in fixture["resources"]:
                merged = dict(resource["switches"])
                for switch in live["switches"]:
                    merged.update(switches[switch] if isinstance(switch, str) else switch)
                self.assertTrue(set(merged).issubset({"links", "past_end_status", "status", "retry_after",
                    "fault_calls", "fault_when", "repeat_create", "per_grade_param"}), case["id"])
                records = json.dumps(resource["records"])
                for value in subject["live"]["env"].values():
                    if len(value.encode()) >= 8:
                        self.assertNotIn(value, records, case["id"])
                self.assertNotIn("pql-synthetic-", records)
        self.assertIn("case-575", red_cases)
        self.assertIn("case-843", red_cases)

    def test_listed_shapes_and_values(self):
        schemas = [json.loads(p.read_bytes()) for p in (self.kit / "schema").glob("*.json")]
        registry = Registry().with_resources((s["$id"], Resource.from_contents(s)) for s in schemas)
        validator = jsonschema.Draft202012Validator(
            json.loads((self.kit / "schema/json-report.schema.json").read_bytes()), registry=registry)
        for path in (self.target / "cases").glob("*/case.json"):
            case = json.loads(path.read_bytes())
            report = case["expect"]["report"]
            with self.subTest(case=case["id"]):
                validator.validate(report)
                self.assertEqual(report["report_version"], "5")
                listed = report["listed"]
                if listed is None:
                    continue
                mode = case["input"]["mode"]
                self.assertEqual(listed["masks"], {"guarded": [], "marked": []} if mode == "replay" else None)
                self.assertEqual(listed["stdin"], [] if mode == "offline" else None)
                if listed["rows"] is not None:
                    self.assertEqual(listed["rows"]["unused"], [])
                    for row in listed["rows"]["locations"]:
                        self.assertEqual(row["description"], "offline" if mode == "offline" else "live")
                    for row in listed["rows"]["may_be_empty"]:
                        self.assertEqual(row["description"], "offline" if mode == "offline" else "live")
                        self.assertIs(row["inherited"], True)
                if listed["refusals"] is not None:
                    self.assertEqual(listed["refusals"]["previews"], 0)
                    for check in listed["refusals"]["checks"]:
                        self.assertEqual(check["kind"], "refusal")


class SteeringMigration12Tests(unittest.TestCase):
    """LS0, QE23 and QE25: only complete collection reports change."""

    def test_every_case_matches_sealed_source(self):
        source = ROOT / 'docs/specs/steering-collection-1.1/cases'
        target = ROOT / 'docs/specs/steering-collection-1.2/cases'
        self.assertEqual({p.relative_to(source) for p in source.rglob('*')},
                         {p.relative_to(target) for p in target.rglob('*')})
        changed = 0
        for old in sorted(source.rglob('*')):
            if not old.is_file():
                continue
            new = target / old.relative_to(source)
            if old.name != 'case.json':
                self.assertEqual(new.read_bytes(), old.read_bytes(), str(new))
                continue
            expected = json.loads(old.read_bytes())
            for step in expected['steps']:
                report = step['expect']['report']
                if report is not None and report.get('report_version') == '4':
                    report['report_version'] = '5'
                    self.assertIsNone(report['listed'])
                    changed += 1
            self.assertEqual(json.loads(new.read_bytes()), expected, str(new))
            self.assertEqual(new.read_bytes(), old.read_bytes().replace(
                b'"report_version":"4"', b'"report_version":"5"'), str(new))
        self.assertEqual(changed, 23)

    def test_non_null_listing(self):
        spec = importlib.util.spec_from_file_location(
            'steering_migration', ROOT / 'scripts/migrate-steering-1.2.py')
        migration = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(migration)
        with tempfile.TemporaryDirectory(prefix='steering-listed-') as temporary:
            source = Path(temporary) / 'source'
            case_dir = source / 'cases/synthetic'
            case_dir.mkdir(parents=True)
            report = {'report_version': '4', 'mode': 'live', 'listed': {
                'probes': None, 'refusals': None, 'rows': None,
                'hints': None, 'exclusions': None}}
            case = {'steps': [{'subject_file': 'subject.json',
                               'expect': {'report': report}}]}
            (case_dir / 'case.json').write_text(json.dumps(case))
            (case_dir / 'subject.json').write_text('{"commands":[],"offline":[]}')
            target = Path(temporary) / 'target'
            migration.migrate(source, target)
            actual = json.loads((target / 'cases/synthetic/case.json').read_bytes())
            self.assertEqual(actual, {'steps': [{'subject_file': 'subject.json',
                'expect': {'report': {'report_version': '5', 'mode': 'live', 'listed': {
                    'probes': None, 'refusals': None, 'rows': None, 'hints': None,
                    'exclusions': None, 'masks': None, 'stdin': None}}}}]})

    def test_script_reproduces_every_byte(self):
        with tempfile.TemporaryDirectory(prefix='steering-migration-') as temporary:
            target = Path(temporary) / 'kit'
            subprocess.run([sys.executable, '-I', '-B',
                            str(ROOT / 'scripts/migrate-steering-1.2.py'),
                            '--kit-1-1', str(ROOT / 'docs/specs/steering-collection-1.1'),
                            '--kit-1-2', str(target)], check=True, capture_output=True)
            actual = {p.relative_to(target / 'cases'): p.read_bytes()
                      for p in (target / 'cases').rglob('*') if p.is_file()}
            kit = ROOT / 'docs/specs/steering-collection-1.2/cases'
            expected = {p.relative_to(kit): p.read_bytes()
                        for p in kit.rglob('*') if p.is_file()}
            self.assertEqual(actual, expected)


if __name__ == "__main__":
    unittest.main()
