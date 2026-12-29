#!/usr/bin/env python3
"""Controls for the approval checker; all Git mutations stay in owned fixtures."""
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import unittest

spec = importlib.util.spec_from_file_location("check_approved", Path(__file__).with_name("check-approved.py"))
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)
ROOT = Path(__file__).resolve().parent.parent


class ApprovalTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(subprocess.check_output([
            "sh", "-c", 'set -eu; p=$(mktemp -d "${TMPDIR:-/tmp}/pql-approved.XXXXXX"); test -n "$p"; printf "%s" "$p"'
        ], text=True))
        self.addCleanup(shutil.rmtree, self.root)
        for folder, (filename, label) in checker.FOLDERS.items():
            base = self.root / "docs/specs" / folder
            (base / "schema").mkdir(parents=True)
            (base / filename).write_text(f"**{label} version:** `1.0`.\n")
            (base / "schema/example.json").write_text('{}\n')
        shutil.copyfile(ROOT / "docs/specs/conformance/schema/approved-rules.schema.json",
                        self.root / "docs/specs/conformance/schema/approved-rules.schema.json")
        self.write_list([])
        self.git("init", "--quiet")
        self.commit()

    def git(self, *args, root=None):
        return subprocess.check_output(["git", "-C", str(root or self.root),
            "-c", "user.name=Synthetic", "-c", "user.email=synthetic@users.noreply.github.com", *args], stderr=subprocess.STDOUT)

    def commit(self):
        self.git("add", ".")
        self.git("commit", "--quiet", "-m", "test: synthetic approval fixture")

    def write_list(self, entries):
        (self.root / "docs/specs/approved.json").write_text(json.dumps({"approved": entries}))

    def approve(self):
        self.git("tag", "rules-1")
        entry = {"name": "rules-1", **{f: checker.specification(self.root, f) for f in checker.FOLDERS}}
        self.write_list([entry])
        self.assertEqual(checker.check(self.root), "checked 1 approved set(s)")
        return entry

    def test_empty(self):
        self.assertEqual(checker.check(self.root), "nothing approved yet")

    def test_missing_tag(self):
        entry = self.approve()
        self.git("tag", "-d", "rules-1")
        with self.assertRaisesRegex(ValueError, "missing tag rules-1: checkout must include the tag"):
            checker.check(self.root)
        self.assertEqual(entry["name"], "rules-1")

    def test_checkout_without_tags(self):
        self.approve()
        self.commit()
        clone = self.root / "clone"
        self.git("clone", "--quiet", "--no-tags", str(self.root), str(clone))
        with self.assertRaisesRegex(ValueError, "missing tag rules-1: checkout must include the tag"):
            checker.check(clone)

    def test_tag_unicode_rule_path(self):
        (self.root / "docs/specs/judge/caf\u00e9.md").write_text("Additional rule.\n")
        self.commit()
        self.approve()

    def test_repeated_name(self):
        entry = self.approve()
        self.write_list([entry, entry])
        with self.assertRaisesRegex(ValueError, "repeated name: rules-1"):
            checker.check(self.root)

    def test_tag_digest_each_folder(self):
        entry = self.approve()
        for folder in checker.FOLDERS:
            with self.subTest(folder=folder):
                changed = json.loads(json.dumps(entry))
                changed[folder]["digest"] = "a" * 64
                self.write_list([changed])
                with self.assertRaisesRegex(ValueError, f"rules-1: {folder} version or digest differs from tag's tree"):
                    checker.check(self.root)
        self.write_list([entry])

    def test_tag_version_each_folder(self):
        entry = self.approve()
        for folder in checker.FOLDERS:
            with self.subTest(folder=folder):
                changed = json.loads(json.dumps(entry))
                changed[folder]["version"] = "9.0"
                self.write_list([changed])
                with self.assertRaisesRegex(ValueError, f"rules-1: {folder} version or digest differs from tag's tree"):
                    checker.check(self.root)
        self.write_list([entry])

    def test_changed_rules_each_folder(self):
        self.approve()
        for folder, (filename, _) in checker.FOLDERS.items():
            with self.subTest(folder=folder):
                path = self.root / "docs/specs" / folder / filename
                original = path.read_text()
                path.write_text(original + "\nChanged rule.\n")
                with self.assertRaisesRegex(ValueError, f"{folder}: changed rules reuse an approved version 1.0"):
                    checker.check(self.root)
                path.write_text(original.replace("`1.0`", "`1.1`") + "\nChanged rule.\n")
                self.assertEqual(checker.check(self.root), "checked 1 approved set(s)")
                path.write_text(original)

    def test_multiple_approvals(self):
        first = self.approve()
        path = self.root / "docs/specs/judge/rulebook.md"
        original = path.read_text()
        path.write_text(original.replace("`1.0`", "`1.1`") + "Second rules.\n")
        self.commit()
        self.git("tag", "rules-2")
        second = {"name": "rules-2", **{f: checker.specification(self.root, f) for f in checker.FOLDERS}}
        self.write_list([first, second])
        self.assertEqual(checker.check(self.root), "checked 2 approved set(s)")
        path.write_text(original)
        self.assertEqual(checker.check(self.root), "checked 2 approved set(s)")
        path.write_text(original + "Changed from both.\n")
        with self.assertRaisesRegex(ValueError, "judge: changed rules reuse an approved version 1.0"):
            checker.check(self.root)

    def test_cases_and_changes_do_not_count(self):
        self.approve()
        for folder in checker.FOLDERS:
            base = self.root / "docs/specs" / folder
            (base / "CHANGES.md").write_text("changed\n")
            (base / "CASES.md").write_text("changed\n")
            (base / "cases").mkdir()
            (base / "cases/new.json").write_text("{}\n")
        self.assertEqual(checker.check(self.root), "checked 1 approved set(s)")

    def test_schema_changes_count(self):
        self.approve()
        path = self.root / "docs/specs/judge/schema/example.json"
        path.write_text('{"type":"object"}\n')
        with self.assertRaisesRegex(ValueError, "judge: changed rules reuse an approved version 1.0"):
            checker.check(self.root)

    def test_invalid_list(self):
        self.approve()
        (self.root / "docs/specs/approved.json").write_text('{"approved":[],"extra":true}')
        with self.assertRaises(checker.jsonschema.ValidationError):
            checker.check(self.root)

    def test_duplicate_json_member(self):
        self.approve()
        (self.root / "docs/specs/approved.json").write_text('{"approved":[],"approved":[]}')
        with self.assertRaisesRegex(ValueError, "duplicate JSON member: approved"):
            checker.check(self.root)

    def test_real_folders(self):
        self.assertRegex(checker.check(ROOT), r"^(nothing approved yet|checked [0-9]+ approved set\(s\))$")


if __name__ == "__main__":
    unittest.main()
