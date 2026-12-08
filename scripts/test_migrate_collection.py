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


if __name__ == "__main__":
    unittest.main()
