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
            case = {'id': 'case-one'}
            case.update({'steps': [{'expect': {'exit': 0}}]} if name == 'steering'
                        else {'expect': {'exit': 0}})
            self.write(f'docs/specs/{name}/cases/case-one/case.json', case)
            self.write(f'docs/specs/{name}/mistakes/synthetic-mistake.json', {'id': 'synthetic-mistake', 'status': 'runnable', 'rules': ['X1', 'X2', 'X3', 'D7a', 'E9b']})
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

    def test_json_token_identity(self):
        for before, after in [('0', 'false'), ('1', 'true'), ('1', '1.0'),
                              ('1.0', '1.00'), ('1e0', '1E0')]:
            for field, category in [('expect', 'expectations_changed'), ('input', 'inputs_changed')]:
                with self.subTest(before=before, after=after, field=field):
                    path = 'docs/specs/judge/cases/case-one/case.json'
                    self.write(path, '{"id":"case-one","' + field + '":' + before + '}')
                    self.base = self.seal()
                    self.write(path, '{"id":"case-one","' + field + '":' + after + '}')
                    self.seal()
                    self.assert_categories('judge', {category: ['case-one']})

    def test_expected_file_number_spelling(self):
        path = 'docs/specs/judge/cases/case-one/expected.json'
        self.write(path, '{"value":1e0,"other":0}')
        self.base = self.seal()
        self.write(path, '{"other":0,"value":1e0}')
        self.seal()
        self.assert_categories('judge', {})
        self.write(path, '{"other":0,"value":1.0}')
        self.seal()
        self.assert_categories('judge', {'expectations_changed': ['case-one']})

    def test_row_must_differ_from_every_base_row(self):
        self.row(cases='case-one')
        path = self.root / 'docs/specs/judge/CHANGES.md'
        path.write_text(path.read_text() + '| X1 | second | reason | case-two | synthetic-mistake |\n')
        self.base = self.seal()
        self.change_rule()
        self.row(cases='case-two')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], ['judge X1: missing CHANGES.md row'])

    def test_stale_prose_and_headers(self):
        self.row()
        self.base = self.seal()
        self.change_rule()
        path = self.root / 'docs/specs/judge/CHANGES.md'
        path.write_text(path.read_text().replace('What', 'Description').replace('reason', 'new reason'))
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], ['judge X1: missing CHANGES.md row'])

    def test_new_text_and_none_reason(self):
        self.row(cases='none: old reason', mistake='none: old fault reason')
        self.base = self.seal()
        self.change_rule()
        self.row(cases='none: new reason', mistake='none: old fault reason')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], ['judge X1: missing CHANGES.md row'])
        path = self.root / 'docs/specs/judge/CHANGES.md'
        path.write_text(path.read_text().replace('| changed |', '| revised rule |'))
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_mixed_mistake_reason(self):
        for cell in ['`synthetic-mistake`; none: X2 is explanatory',
                     'none: X2 is explanatory; `synthetic-mistake`',
                     '`synthetic-mistake`; NONE: X2 is explanatory',
                     '`synthetic-mistake`; none:']:
            with self.subTest(cell=cell):
                self.row(rule='X1, X2', mistake=cell)
                self.seal()
                self.assertEqual(self.run_report(code=1)['errors'], [
                    'judge X1, X2: Seeded mistake cell mixes a mistake id and none: reason'])

    def test_mistake_must_name_rule(self):
        self.change_rule()
        self.row(mistake='other-mistake')
        path = 'docs/specs/steering/mistakes/other.json'
        self.write(path, {'id': 'other-mistake', 'rules': ['X2']})
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            'judge X1: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'])
        self.write(path, {'id': 'other-mistake', 'rules': ['X1']})
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_recording_set_addition_and_mode(self):
        self.write('docs/specs/judge/recordings/existing/one.json', {})
        self.base = self.seal()
        self.write('docs/specs/judge/recordings/existing/two.json', {})
        self.write('docs/specs/judge/recordings/new/one.json', {})
        (self.root / 'docs/specs/judge/recordings/one.json').chmod(0o755)
        self.seal()
        self.assert_categories('judge', {'recordings_changed': [
            'recordings/existing/two.json', 'recordings/one.json']})

    def test_shared_inputs_removed(self):
        for folder in ('subjects', 'captures'):
            self.write(f'docs/specs/judge/{folder}/shared.json', {})
        self.base = self.seal()
        (self.root / 'docs/specs/judge/subjects/shared.json').unlink()
        self.write('docs/specs/judge/captures/shared.json', {'changed': True})
        self.seal()
        self.assert_categories('judge', {'shared_inputs_changed': [
            'captures/shared.json', 'subjects/shared.json']})

    def test_readme_rule(self):
        self.write('docs/specs/judge/README.md', '- **X3.** Old.\n')
        self.base = self.seal()
        self.write('docs/specs/judge/README.md', '- **X3.** New.\n')
        self.row(rule='X3')
        self.seal()
        self.assert_categories('judge', {'rules_changed': ['X3']})

    def test_case_id_changed(self):
        self.write('docs/specs/judge/cases/case-one/case.json', {'id': 'replacement'})
        self.seal()
        self.assert_categories('judge', {'cases_removed': ['case-one']})

    def test_case_folder_moved(self):
        (self.root / 'docs/specs/judge/cases/case-one').rename(
            self.root / 'docs/specs/judge/cases/renamed')
        self.seal()
        self.assert_categories('judge', {})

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

    def test_live_expect_only(self):
        self.write('docs/specs/conformance/cases/case-one/case.json',
                   {'id': 'case-one', 'expect': {'exit_code': 0}, 'live_expect': {'calls': 1}})
        self.base = self.seal()
        self.write('docs/specs/conformance/cases/case-one/case.json',
                   {'id': 'case-one', 'expect': {'exit_code': 0}, 'live_expect': {'calls': 2}})
        self.seal()
        self.assert_categories('conformance', {'expectations_changed': ['case-one']})

    def test_claims_only(self):
        path = 'docs/specs/steering/cases/case-one/case.json'
        value = {'id': 'case-one', 'steps': [{'expect': {'exit': 0}}],
                 'claims': [{'step': 1, 'path': 'exit', 'value': 0}]}
        self.write(path, value)
        self.base = self.seal()
        value['claims'][0]['value'] = 1
        self.write(path, value)
        self.seal()
        self.assert_categories('steering', {'expectations_changed': ['case-one']})

    def assert_categories(self, name, expected, code=0):
        empty = {category: [] for category in CATEGORIES}
        all_specs = {spec: dict(empty) for spec in changes.OLD_FOLDERS}
        all_specs[name].update(expected)
        result = self.run_report(code=code)
        self.assertEqual(result['specifications'], all_specs)
        self.assertEqual(result['errors'], [])

    def test_plain_output_and_exit(self):
        self.change_rule()
        self.write('docs/specs/judge/cases/case-one/input.json', {'changed': True})
        self.seal()
        proc = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), '--base', self.base],
                              cwd=self.root, text=True, capture_output=True)
        self.assertEqual(proc.returncode, 1, proc.stdout + proc.stderr)
        self.assertEqual(proc.stderr, '')
        self.assertEqual(proc.stdout.splitlines(), [
            f"Comparing {self.base} to {self.git('rev-parse', 'HEAD')}",
            'judge:', '  rules changed: X1', '  inputs changed: case-one',
            'conformance:', '  No changes in the reported categories.',
            'steering:', '  No changes in the reported categories.',
            'ERROR: judge X1: missing CHANGES.md row', changes.LIMITS])

    def test_later_approved_set(self):
        self.git('tag', 'rules-1', self.base)
        self.change_rule()
        self.row()
        later = self.seal()
        self.git('tag', 'rules-2', later)
        self.write('docs/specs/approved.json',
                   {'approved': [{'name': 'rules-1'}, {'name': 'rules-2'}]})
        self.seal()
        result = self.run_report(base=False)
        self.assertEqual(result['base'], later)
        self.assertEqual(result['errors'], [])
        self.assertFalse(any(any(spec.values()) for spec in result['specifications'].values()))

    def test_suffixed_rules(self):
        self.write('docs/specs/judge/rules.md', '- **D7a.** Old.\n- **E9b.** Old.\n')
        self.base = self.seal()
        self.write('docs/specs/judge/rules.md', '- **D7a.** New.\n- **E9b.** New.\n')
        self.row(rule='D7a, E9b')
        self.seal()
        self.assert_categories('judge', {'rules_changed': ['D7a', 'E9b']})

    def test_duplicate_case_ids(self):
        self.write('docs/specs/judge/cases/duplicate/case.json', {'id': 'case-one'})
        self.seal()
        self.assertIn('duplicate case id case-one', self.run_report(code=2)['error'])

    def test_duplicate_mistake_ids(self):
        self.write('docs/specs/steering/mistakes/duplicate.json', {'id': 'synthetic-mistake'})
        self.seal()
        self.assertIn('duplicate mistake id synthetic-mistake', self.run_report(code=2)['error'])

    def test_missing_base_folder(self):
        shutil.rmtree(self.root / 'docs/specs/conformance')
        missing = self.seal()
        self.assertIn('missing conformance specification',
                      self.run_report('--base', missing, self.base, code=2)['error'])

    def test_unreadable_blob(self):
        path = self.root / 'docs/specs/judge/cases/case-one/case.json'
        path.unlink()
        path.symlink_to('{"id":"case-one","expect":{"exit":0}}')
        self.seal()
        self.assertIn('missing or unreadable file', self.run_report(code=2)['error'])

    def test_malformed_approved(self):
        for value in ('{', [], {}, {'approved': {}}, {'approved': [None]},
                      {'approved': [{'name': ''}]}):
            with self.subTest(value=value):
                self.write('docs/specs/approved.json', value)
                self.seal()
                self.assertIn('approved.json', self.run_report(base=False, code=2)['error'])

    def test_unknown_mistake_words(self):
        self.change_rule()
        self.row(mistake='a mistake will be written later')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            'judge X1: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'])

    def test_none_without_case_reason(self):
        self.change_rule()
        self.row(cases='none')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            'judge X1: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'])

    def test_stale_row(self):
        self.row()
        self.base = self.seal()
        self.change_rule()
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], ['judge X1: missing CHANGES.md row'])

    def test_stale_row_beside_unrelated_row(self):
        self.row()
        self.base = self.seal()
        self.change_rule()
        path = self.root / 'docs/specs/judge/CHANGES.md'
        path.write_text(path.read_text() + '| X2 | changed | reason | case-one | synthetic-mistake |\n')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], ['judge X1: missing CHANGES.md row'])

    def test_stale_row_beside_new_row(self):
        self.row()
        self.base = self.seal()
        self.change_rule()
        path = self.root / 'docs/specs/judge/CHANGES.md'
        path.write_text(path.read_text() + '| X1 | changed again | reason | none | unknown |\n')
        self.seal()
        self.assertEqual(self.run_report(code=1)['errors'], [
            'judge X1: CHANGES.md row needs a case or none: reason, and a mistake id or none: reason'])

    def test_changed_row_cells(self):
        self.row()
        self.base = self.seal()
        self.change_rule()
        self.row(cases='case-one, case-two')
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_missing_base_change_list(self):
        (self.root / 'docs/specs/judge/CHANGES.md').unlink()
        self.base = self.seal()
        self.change_rule()
        self.row()
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_row_at_old_path_is_new(self):
        self.row()
        (self.root / 'docs/specs/judge').rename(self.root / 'docs/specs/judge-1.0')
        self.base = self.seal()
        (self.root / 'docs/specs/judge-1.0').rename(self.root / 'docs/specs/judge')
        self.change_rule()
        self.seal()
        self.assertEqual(self.run_report()['errors'], [])

    def test_case_input_files(self):
        for action in ('add', 'change', 'remove'):
            with self.subTest(action=action):
                path = self.root / 'docs/specs/judge/cases/case-one/input.json'
                if action == 'change':
                    self.base = self.git('rev-parse', 'HEAD')
                    path.write_bytes(b'not JSON: input bytes are compared without parsing')
                elif action == 'remove':
                    self.base = self.git('rev-parse', 'HEAD')
                    path.unlink()
                else:
                    path.write_bytes(b'original input')
                self.seal()
                self.assert_categories('judge', {'inputs_changed': ['case-one']})

    def test_expected_in_input_is_input(self):
        path = 'docs/specs/steering/cases/case-one/case.json'
        self.write(path, {'id': 'case-one', 'steps': [{'edits': [{'expected': 1}], 'expect': {}}]})
        self.base = self.seal()
        self.write(path, {'id': 'case-one', 'steps': [{'edits': [{'expected': 2}], 'expect': {}}]})
        self.seal()
        self.assert_categories('steering', {'inputs_changed': ['case-one']})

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


CATEGORIES = ('rules_changed', 'rules_added', 'rules_removed', 'cases_removed',
              'expectations_changed', 'inputs_changed', 'shared_inputs_changed', 'recordings_changed',
              'recordings_removed', 'mistakes_removed', 'mistakes_waived')


def category_test(name, category):
    """An independent control for each specification and report category."""
    def test(self):
        prefix = f'docs/specs/{name}/'
        expected = ['case-one']
        if category.startswith('rules_'):
            if category == 'rules_changed':
                text, expected = '- **X1.** Changed.\n- **X2.** Another rule.\n', ['X1']
            elif category == 'rules_added':
                text, expected = '- **X1.** Keep the rule.\n- **X2.** Another rule.\n- **X3.** Added.\n', ['X3']
            else:
                text, expected = '- **X2.** Another rule.\n', ['X1']
            self.write(prefix + 'rules.md', text)
            self.write(prefix + 'CHANGES.md',
                       '| Rule | Cases | Seeded mistake |\n|---|---|---|\n'
                       f'| {expected[0]} | case-one | synthetic-mistake |\n')
        elif category == 'cases_removed':
            (self.root / (prefix + 'cases/case-one/case.json')).unlink()
        elif category == 'expectations_changed':
            case = {'id': 'case-one'}
            case.update({'steps': [{'expect': {'exit': 1}}]} if name == 'steering'
                        else {'expect': {'exit': 1}})
            self.write(prefix + 'cases/case-one/case.json', case)
        elif category == 'inputs_changed':
            self.write(prefix + 'cases/case-one/input.json', {'input': 'changed'})
        elif category == 'shared_inputs_changed':
            self.write(prefix + 'subjects/shared.json', {})
            expected = ['subjects/shared.json']
        elif category == 'recordings_changed':
            self.write(prefix + 'recordings/one.json', {'synthetic': False})
            expected = ['recordings/one.json']
        elif category == 'recordings_removed':
            (self.root / (prefix + 'recordings/one.json')).unlink()
            expected = ['recordings/one.json']
        elif category == 'mistakes_removed':
            (self.root / (prefix + 'mistakes/synthetic-mistake.json')).unlink()
            expected = ['synthetic-mistake']
        else:
            # Waivers are global ids, so give this spec a distinct id first.
            self.write(prefix + 'mistakes/synthetic-mistake.json', {'id': 'unique-mistake'})
            self.base = self.seal()
            self.write('docs/specs/waived-mistakes.json', {'unique-mistake': 'owner reason'})
            expected = ['unique-mistake']
        self.seal()
        self.assert_categories(name, {category: expected})
    return test


for specification in changes.OLD_FOLDERS:
    for report_category in CATEGORIES:
        setattr(VersionChangesTest, f'test_category_{specification}_{report_category}',
                category_test(specification, report_category))


if __name__ == '__main__':
    try:
        unittest.main()
    finally:
        shutil.rmtree(SCRATCH)
