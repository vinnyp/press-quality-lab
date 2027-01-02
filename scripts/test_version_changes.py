"""Made-up repositories test both report contents and fail-closed boundaries."""
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import sys
import unittest

SCRIPT = Path(__file__).with_name('version-changes.py')
SPEC = importlib.util.spec_from_file_location('version_changes', SCRIPT)
changes = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(changes)
SCRATCH = Path(subprocess.check_output([
    'sh', '-c', 'set -eu; p=$(mktemp -d "${TMPDIR:-/tmp}/pql-version-tests.XXXXXX"); test -n "$p"; printf "%s" "$p"'
], text=True))


class VersionChangesTest(unittest.TestCase):
    def setUp(self):
        self.root = SCRATCH / self.id().split('.')[-1]
        self.root.mkdir()
        self.git('init', '-q')
        self.write('docs/specs/approved.json', {'approved': []})
        for name in changes.OLD_FOLDERS:
            self.write(f'docs/specs/{name}/rules.md', '- **X1.** Keep the rule.\n\n- **X2.** Another rule.\n')
            self.write(f'docs/specs/{name}/CHANGES.md', '| Rule | What | Why | Cases | Seeded mistake |\n|---|---|---|---|---|\n')
            self.write(f'docs/specs/{name}/cases/case-one/case.json', {'id': 'case-one', 'steps': [{'expect': {'exit': 0}}]})
            self.write(f'docs/specs/{name}/mistakes/synthetic-mistake.json', {'id': 'synthetic-mistake', 'status': 'runnable'})
            self.write(f'docs/specs/{name}/recordings/one.json', {'synthetic': True})
        self.base = self.seal()

    def git(self, *args):
        return subprocess.check_output(['git', '-C', str(self.root), '-c', 'user.name=Synthetic',
                                        '-c', 'user.email=fixture@users.noreply.github.com', *args],
                                       text=True, stderr=subprocess.PIPE).strip()

    def write(self, name, value):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(value if isinstance(value, str) else json.dumps(value))

    def seal(self):
        self.git('add', '.')
        self.git('commit', '-qm', 'test: synthetic specification')
        return self.git('rev-parse', 'HEAD')

    def run_report(self, *args, base=True, code=0, script=SCRIPT):
        command = [sys.executable, '-I', '-B', str(script), '--json']
        if base:
            command += ['--base', self.base]
        proc = subprocess.run(command + list(args), cwd=self.root, text=True, capture_output=True)
        self.assertEqual(proc.returncode, code, proc.stdout + proc.stderr)
        return json.loads(proc.stdout)

    def row(self, rule='X1', cases='case-one', mistake='synthetic-mistake'):
        self.write('docs/specs/judge/CHANGES.md', f'| Rule | What | Why | Cases | Seeded mistake |\n|---|---|---|---|---|\n| {rule} | changed | reason | {cases} | {mistake} |\n')

    def change_rule(self):
        self.write('docs/specs/judge/rules.md', '- **X1.** Changed rule.\n\n- **X2.** Another rule.\n')

    def test_unchanged(self):
        report = self.run_report()
        self.assertFalse(any(any(s.values()) for s in report['specifications'].values()))
        plain = subprocess.check_output([sys.executable, '-I', '-B', str(SCRIPT), '--base', self.base], cwd=self.root, text=True)
        self.assertIn('No changes', plain)
        self.assertIn('does not', plain)

    def test_removed_case(self):
        (self.root / 'docs/specs/judge/cases/case-one/case.json').unlink()
        self.seal()
        self.assertEqual(self.run_report()['specifications']['judge']['cases_removed'], ['case-one'])

    def test_changed_expectation(self):
        self.write('docs/specs/judge/cases/case-one/case.json', {'id': 'case-one', 'steps': [{'expect': {'exit': 1}}]})
        self.seal()
        self.assertEqual(self.run_report()['specifications']['judge']['expectations_changed'], ['case-one'])

    def test_expected_file(self):
        self.write('docs/specs/judge/cases/case-one/expected.json', {'exit': 1})
        self.seal()
        self.assertEqual(self.run_report()['specifications']['judge']['expectations_changed'], ['case-one'])

    def test_recordings(self):
        self.write('docs/specs/judge/recordings/two.json', {})
        self.base = self.seal()
        self.write('docs/specs/judge/recordings/one.json', {'synthetic': False})
        (self.root / 'docs/specs/judge/recordings/two.json').unlink()
        self.seal()
        result = self.run_report()['specifications']['judge']
        self.assertEqual(result['recordings_changed'], ['recordings/one.json'])
        self.assertEqual(result['recordings_removed'], ['recordings/two.json'])

    def test_mistakes(self):
        self.write('docs/specs/judge/mistakes/removed.json', {'id': 'removed', 'status': 'pending'})
        self.base = self.seal()
        (self.root / 'docs/specs/judge/mistakes/removed.json').unlink()
        self.write('docs/specs/waived-mistakes.json', {'synthetic-mistake': 'owner reason'})
        self.seal()
        result = self.run_report()['specifications']['judge']
        self.assertEqual(result['mistakes_removed'], ['removed'])
        self.assertEqual(result['mistakes_waived'], ['synthetic-mistake'])

    def test_existing_waiver(self):
        self.write('docs/specs/waived-mistakes.json', {'synthetic-mistake': 'old reason'})
        self.base = self.seal()
        self.write('docs/specs/waived-mistakes.json', {'synthetic-mistake': 'updated reason'})
        self.seal()
        self.assertEqual(self.run_report()['specifications']['judge']['mistakes_waived'], [])

    def test_unreadable_waivers(self):
        for value in ['invalid JSON', None, [], {'synthetic-mistake': ''},
                                        {'synthetic-mistake': 1}, b'\xff']:
            with self.subTest(value=value):
                if isinstance(value, bytes):
                    (self.root / 'docs/specs/waived-mistakes.json').write_bytes(value)
                else:
                    self.write('docs/specs/waived-mistakes.json', value)
                bad = self.seal()
                self.assertIn('waived-mistakes.json', self.run_report(code=2)['error'])
                # Read the base too, even when the head no longer holds a waiver file.
                (self.root / 'docs/specs/waived-mistakes.json').unlink()
                self.seal()
                self.assertIn('waived-mistakes.json', self.run_report('--base', bad, code=2)['error'])

    def test_waiver_symlink(self):
        (self.root / 'docs/specs/waived-mistakes.json').symlink_to('approved.json')
        self.seal()
        self.assertIn('unreadable file', self.run_report(code=2)['error'])

    def test_waiver_directory(self):
        self.write('docs/specs/waived-mistakes.json/nested.json', {})
        self.seal()
        self.assertIn('unreadable file', self.run_report(code=2)['error'])

    def test_missing_row(self):
        self.change_rule()
        self.seal()
        result = self.run_report(code=1)
        self.assertEqual(result['specifications']['judge']['rules_changed'], ['X1'])
        self.assertEqual(result['errors'], ['judge X1: missing CHANGES.md row'])

    def test_no_case_or_reason(self):
        self.change_rule()
        self.row(cases='')
        self.seal()
        self.assertIn('case or none:', self.run_report(code=1)['errors'][0])

    def test_no_mistake_or_reason(self):
        self.change_rule()
        self.row(mistake='')
        self.seal()
        self.assertIn('mistake id or none:', self.run_report(code=1)['errors'][0])

    def test_reasons_and_groups(self):
        self.change_rule()
        self.row(rule='X1, X2', cases='none: no case can express it', mistake='none: no fault can be seeded')
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_added_and_removed_rules(self):
        self.write('docs/specs/judge/rules.md', '- **X3.** New rule.\n')
        self.row(rule='X1 to X3')
        self.seal()
        result = self.run_report()['specifications']['judge']
        self.assertEqual(result['rules_added'], ['X3'])
        self.assertEqual(result['rules_removed'], ['X1', 'X2'])

    def test_range_boundaries(self):
        for cell, rule, wanted in [('X1–X3', 'X2', True), ('D7 through D8', 'D7a', True),
                                   ('X1, X2', 'X1', True), ('X10', 'X1', False),
                                   ('X1-X3', 'X4', False), ('X1-C3', 'X2', False),
                                   ('D7-D7', 'D7a', False), ('X1-X3', 'C2', False)]:
            self.assertEqual(changes.row_has_rule(cell, rule), wanted, (cell, rule))

    def test_rule_moved(self):
        self.write('docs/specs/judge/rules.md', '- **X2.** Another rule.\n')
        self.write('docs/specs/judge/other.md', '- **X1.** Keep the rule.\n')
        self.seal()
        self.assertEqual(self.run_report()['specifications']['judge']['rules_changed'], [])

    def test_whitespace(self):
        self.write('docs/specs/judge/rules.md', '- **X1.** Keep\n the   rule.\n\n- **X2.** Another rule.\n')
        self.seal()
        self.assertEqual(self.run_report()['specifications']['judge']['rules_changed'], [])

    def test_working_tree_ignored(self):
        self.change_rule()
        self.write('docs/specs/approved.json', 'broken')
        (self.root / 'docs/specs/judge/CHANGES.md').unlink()
        self.assertEqual(self.run_report()['errors'], [])

    def test_shallow(self):
        clone = SCRATCH / 'shallow-clone'
        self.git('clone', '-q', '--depth=1', self.root.as_uri(), str(clone))
        self.root = clone
        result = self.run_report(code=2)
        self.assertIn('fetch --unshallow', result['error'])
        self.assertNotIn('specifications', result)

    def test_missing_tag(self):
        self.write('docs/specs/approved.json', {'approved': [{'name': 'rules-1'}]})
        self.seal()
        result = self.run_report(base=False, code=2)
        self.assertIn('refs/tags/rules-1', result['error'])
        self.assertIn('fetch', result['error'])

    def test_approved_tag(self):
        self.git('tag', 'rules-1', self.base)
        self.write('docs/specs/approved.json', {'approved': [{'name': 'rules-1'}]})
        self.seal()
        self.assertEqual(self.run_report(base=False)['base'], self.base)

    def test_missing_commit(self):
        self.assertIn('fetch', self.run_report('absent-commit', code=2)['error'])
        self.assertIn('fetch', self.run_report('--base', 'absent-base', code=2)['error'])

    def test_unreadable_changes(self):
        (self.root / 'docs/specs/judge/CHANGES.md').write_bytes(b'\xff')
        self.seal()
        self.assertIn('not UTF-8', self.run_report(code=2)['error'])

    def test_missing_changes(self):
        (self.root / 'docs/specs/judge/CHANGES.md').unlink()
        self.seal()
        self.assertIn('CHANGES.md', self.run_report(code=2)['error'])

    def test_empty_reasons(self):
        self.change_rule()
        self.row(cases='none:', mistake='none:')
        self.seal()
        self.assertTrue(self.run_report(code=1)['errors'])

    def test_removed_rule_short_row(self):
        self.write('docs/specs/judge/rules.md', '- **X2.** Another rule.\n')
        self.write('docs/specs/judge/CHANGES.md', '| Rule | What |\n|---|---|\n| X1 | Rule retired |\n')
        self.seal()
        errors = self.run_report(code=1)['errors']
        self.assertEqual(len(errors), 1)
        self.assertIn('needs a case', errors[0])

    def test_removed_rule_why(self):
        self.write('docs/specs/judge/rules.md', '- **X2.** Another rule.\n')
        self.write('docs/specs/judge/CHANGES.md', '| Why | Rule |\n|---|---|\n| Retired | X1 |\n')
        self.seal()
        report = self.run_report()
        self.assertEqual(report['errors'], [])
        self.assertEqual(report['specifications']['judge']['rules_removed'], ['X1'])

    def test_short_table_changed_added_and_empty_reason(self):
        self.write('docs/specs/judge/rules.md', '- **X1.** Changed.\n- **X3.** Added.\n')
        self.write('docs/specs/judge/CHANGES.md', '| Why | Rule |\n|---|---|\n| reason | X1, X3 |\n| | X2 |\n')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            f'judge {rule}: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'
            for rule in ['X1', 'X2', 'X3']])

    def test_reordered_full_tables(self):
        self.write('docs/specs/judge/rules.md', '- **X1.** Changed.\n- **X3.** Added.\n')
        self.write('docs/specs/judge/CHANGES.md',
                   '| Seeded mistake | Cases | Rule | Why |\n|---|---|---|---|\n'
                   '| synthetic-mistake | case-one | X1 | changed |\n\n'
                   '| Why | Rule | Cases | Seeded mistake |\n|---|---|---|---|\n'
                   '| added | X3 | case-one | synthetic-mistake |\n\n'
                   '| Rule | Why |\n|---|---|\n| X2 | retired |\n')
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_removed_full_table_needs_evidence(self):
        self.write('docs/specs/judge/rules.md', '- **X2.** Another rule.\n')
        self.row(cases='', mistake='')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            'judge X1: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'])

    def test_removed_truncated_full_table_needs_evidence(self):
        self.write('docs/specs/judge/rules.md', '- **X2.** Another rule.\n')
        self.write('docs/specs/judge/CHANGES.md',
                   '| Rule | Why | Cases | Seeded mistake |\n|---|---|---|---|\n| X1 | retired |\n')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            'judge X1: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'])

    def test_first_approval_fallback(self):
        self.write('unrelated', 'later commit')
        self.seal()
        script = SCRATCH / 'fallback-script.py'
        script.write_text(SCRIPT.read_text().replace(changes.PRE_PR2, self.base))
        self.assertEqual(self.run_report(base=False, script=script)['base'], self.base)

    def test_old_folders_by_case_id(self):
        old_folders = {'judge': 'judge-1.0', 'conformance': 'conformance-collection-1.5',
                       'steering': 'steering-collection-1.2'}
        for name, old in old_folders.items():
            (self.root / f'docs/specs/{name}').rename(self.root / f'docs/specs/{old}')
        self.base = self.seal()
        for name, old in old_folders.items():
            (self.root / f'docs/specs/{old}').rename(self.root / f'docs/specs/{name}')
        (self.root / 'docs/specs/judge/cases/case-one').rename(self.root / 'docs/specs/judge/cases/renamed')
        self.seal()
        report = self.run_report()
        self.assertFalse(any(any(s.values()) for s in report['specifications'].values()))


if __name__ == '__main__':
    try:
        unittest.main()
    finally:
        shutil.rmtree(SCRATCH)
