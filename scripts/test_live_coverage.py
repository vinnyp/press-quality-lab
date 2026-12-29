"""Coverage reporter controls with independent miniature specification inputs."""
import contextlib
import importlib.util
import io
import json
import subprocess
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('coverage_report', Path(__file__).with_name('live-coverage.py'))
coverage = importlib.util.module_from_spec(spec)
spec.loader.exec_module(coverage)


class CoverageTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='pql-coverage-')
        self.addCleanup(self.tmp.cleanup)
        self.kit = Path(self.tmp.name) / 'kit'
        self.specs = Path(self.tmp.name) / 'specs'
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {
            'pattern': '^(?:cause:remote_failed|order:QL42.1>QL42.2|term:retry)$'}}}})
        self.write('cases/one/case.json', {'id': 'one', 'covers': ['cause:remote_failed', 'order:QL42.1>QL42.2', 'term:retry'], 'rules': ['QL1']})
        self.live = '- **QL1. One**\n- **QL2. Two**\n'
        self.text('live-and-replay.md', self.live)
        # Fixtures name real tests; renaming those tests breaks this suite on purpose.
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: governed by QL1. `TestU19ReadRefusal`.\n')
        self.specs.mkdir()
        (self.specs / 'plan.json').write_text(json.dumps({'plan_item': list(coverage.PLAN_ITEMS)}))
        self.empty = dict(covers=[], rules=[], refusals=[], terms=[], plan_items=[], exemptions=[], offline_fields=[])

    def test_offline_report_fields_need_nonempty_witnesses(self):
        fields = {'left_out': {'checks': [{'id': 'synthetic'}]},
                  'unstated_calls': [{'command': [], 'matched': 'remove', 'help': 'read'}],
                  'foreign_baseline': 'baseline_other_rules'}
        case = {'input': {'mode': 'offline'}, 'expect': {'report': {'offline': fields}}}
        self.assertEqual(coverage.offline_missing_fields([case]), [])
        for field, missing in [('left_out', 'left_out.checks'),
                               ('unstated_calls', 'unstated_calls'),
                               ('foreign_baseline', 'foreign_baseline')]:
            with self.subTest(field=field):
                value = fields.pop(field)
                self.assertEqual(coverage.offline_missing_fields([case]), [missing])
                fields[field] = value
        self.assertEqual(coverage.offline_missing_fields([{'input': {'mode': 'live'}}]), [])

    def write(self, path, value):
        self.text(path, json.dumps(value))

    def text(self, path, value):
        p = self.kit / path
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(value)

    def result(self, **changes):
        self.assertEqual(coverage.uncovered(self.kit, self.specs), dict(self.empty, **changes))

    def test_escaped_literal_tokens(self):
        tokens = ['mode:live:conformance+steering:runs',
                  'literal:a.b*c?d(e)[f]{g}^h$i\\j']
        pattern = r'^(?:mode:live:conformance\+steering:runs|literal:a\.b\*c\?d\(e\)\[f\]\{g\}\^h\$i\\j)$'
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {'pattern': pattern}}}})
        self.write('cases/one/case.json', {'covers': tokens, 'rules': ['QL1']})
        self.result()
        self.write('cases/one/case.json', {'covers': [], 'rules': ['QL1']})
        self.result(covers=sorted(tokens))

    def test_row_tags(self):
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {
            'pattern': '^(?:row:QL70.live_outcome_stands|row:QL69.number)$'}}}})
        self.write('cases/one/case.json', {'covers': ['row:QL69.number'], 'rules': ['QL1', 'QL2']})
        self.result(covers=['row:QL70.live_outcome_stands'])
        self.text('CASES.md', '## Not expressible as a case\n- QL70 (`row:QL70.live_outcome_stands`): needs the recorded binary. `TestU19ReadRefusal`.\n')
        self.result()
        self.text('CASES.md', '## Not expressible as a case\n- QL70 (`row:QL70.live_outcome_stands`): needs the recorded binary. `TestNoSuchTestAnywhere`.\n')
        self.assertEqual(coverage.uncovered(self.kit, self.specs)['covers'], ['row:QL70.live_outcome_stands'])

    def test_usage_exemptions(self):
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {
            'pattern': '^(?:usage:1|usage:6)$'}}}})
        self.write('cases/one/case.json', {'covers': [], 'rules': ['QL1', 'QL2']})
        self.text('CASES.md', '## Not expressible as a case\n- QL59 (`usage:1`): `TestU19ReadRefusal`.\n- QL59 (`usage:6`): `TestU19ReadRefusal`.\n')
        self.result()
        self.text('CASES.md', '## Not expressible as a case\n- QL59 (`usage:1`): `TestU19ReadRefusal`.\n')
        self.result(covers=['usage:6'])

    def test_subject_only(self):
        self.result()
        self.text('CASES.md', '## Not expressible as a case\n- `QL1`: see QL2. `TestU19ReadRefusal`.\n')
        self.result(rules=['QL2'])
        self.text('CASES.md', '## Live and replay limits\nQL2 in prose\n')
        self.result(rules=['QL2'])

    def test_explicit_tokens_only(self):
        self.write('cases/one/case.json', {'covers': ['term:retry'], 'rules': ['QL1']})
        for section in ('Not expressible as a case', 'Live and replay limits'):
            self.text('CASES.md', f'## {section}\n- `QL2`: `cause:remote_failed`, `order:QL42.1>QL42.2`. `TestU19ReadRefusal`.\n')
            if section == 'Not expressible as a case':
                self.result(rules=['QL2'])
            else:
                self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'], rules=['QL2'])
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: `remote_failed`, order:QL42.1>QL42.2. `TestU19ReadRefusal`.\n')
        self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'])
        self.text('CASES.md', '## Other\n- `QL2`: `cause:remote_failed`, `order:QL42.1>QL42.2`. `TestU19ReadRefusal`.\n')
        self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'], rules=['QL2'])

    def test_section_end(self):
        self.write('cases/one/case.json', {'covers': ['term:retry'], 'rules': ['QL1']})
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: engine. `TestU19ReadRefusal`.\n## Other\n- `QL1`: `cause:remote_failed`, `order:QL42.1>QL42.2`. `TestU19ReadRefusal`.\n')
        self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'])

    def test_terms_and_schema_information(self):
        self.result()
        self.write('cases/one/case.json', {'covers': ['cause:remote_failed', 'order:QL42.1>QL42.2'], 'rules': ['QL1']})
        self.result(covers=['term:retry'], terms=['term:retry'])
        self.assertIsNone(coverage.term_information(self.kit))
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {'pattern': '^(?:cause:remote_failed|order:QL42.1>QL42.2)$'}}}})
        self.result()
        self.assertEqual(coverage.term_information(self.kit), 'Terms coverage unavailable: the case schema covers pattern has no term: tokens.')

    def test_all_terms(self):
        names = ['retry', 'followed_redirect', 'position', 'outstanding', 'covered_exchange:remote', 'covered_exchange:4xx', 'covered_exchange:3xx']
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {
            'pattern': '^(?:' + '|'.join('term:' + n for n in names) + ')$'}}}})
        self.write('cases/one/case.json', {'covers': ['term:' + n for n in names], 'rules': ['QL1']})
        self.result()
        for name in names:
            self.write('cases/one/case.json', {'covers': ['term:' + n for n in names if n != name], 'rules': ['QL1']})
            self.result(covers=['term:' + name], terms=['term:' + name])

    def test_rules_in_other_files(self):
        self.text('collection-contract.md', '- **QE1. Another rule**\n')
        self.result(rules=['QE1'])
        self.text('CASES.md', '## Not expressible as a case\n- QL2, QE1: engine test `TestU19ReadRefusal`.\n')
        self.result()

    def test_head_rules_and_paths(self):
        self.text('CASES.md', '## Not expressible as a case\n- QL1, QL2: engine test `TestU19ReadRefusal`.\n')
        self.result()
        self.text('CASES.md', '## Paths no case reaches\n- QL2: engine test `TestU19ReadRefusal`.\n')
        self.result(rules=['QL2'])

    def test_refusal_tags(self):
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {
            'pattern': '^(?:refusal:identity_check:1|refusal:identity_check:2|refusal:plan_only)$'}}}})
        self.write('cases/one/case.json', {'covers': ['refusal:identity_check:1'], 'rules': ['QL1']})
        self.text('CASES.md', '## Not expressible as a case\n- QL2: test `TestU19ReadRefusal`.\n- QL59 (`refusal:identity_check:2`): test `TestU19ReadRefusal`.\n')
        self.result(covers=['refusal:plan_only'], refusals=['refusal:plan_only'])

    def test_missing_test_name(self):
        self.text('CASES.md', '## Not expressible as a case\n- QL2: engine tests cover it.\n')
        self.result(rules=['QL2'], exemptions=['QL2: no test named'])
        self.text('CASES.md', '## Not expressible as a case\n- QL2: Tests cover this rule.\n')
        self.result(rules=['QL2'], exemptions=['QL2: no test named'])
        self.text('CASES.md', '## Not expressible as a case\n- QL2: `scripts/test_live_coverage.py::CoverageTests::test_plain_test_name`.\n')
        self.result()

    def test_plain_test_name(self):
        self.text('CASES.md', '## Not expressible as a case\n- QL2: TestU19ReadRefusal covers the rule.\n')
        self.result()

    def test_nonexistent_named_test(self):
        for row, name in (
                ('MissingGo', 'TestAbsentU19M'),
                ('MixedGo', 'TestU19ReadRefusal and TestAbsentU19M'),
                ('MissingMethod', 'scripts/test_live_coverage.py::CoverageTests::absent_method'),
                ('MissingClass', 'scripts/test_live_coverage.py::AbsentClass::test_plain_test_name')):
            with self.subTest(name=row):
                self.text('CASES.md', f'## Not expressible as a case\n- QL2: `{name}`.\n')
                self.result(rules=['QL2'], exemptions=['QL2: no test named'])

    def test_missing_and_untracked_python_file(self):
        for row in ('MissingFile', 'UntrackedFile'):
            with self.subTest(name=row):
                root = Path(self.tmp.name) / row
                (root / 'scripts').mkdir(parents=True)
                subprocess.run(['git', '-C', str(root), 'init', '-q'], check=True)
                file = root / 'scripts/test_fixture.py'
                file.write_text('class Fixture:\n    def test_present(self):\n        pass\n')
                if row == 'MissingFile':
                    subprocess.run(['git', '-C', str(root), 'add', 'scripts/test_fixture.py'], check=True)
                    file.unlink()
                self.text('CASES.md', '## Not expressible as a case\n- QL2: `scripts/test_fixture.py::Fixture::test_present`.\n')
                with patch.object(coverage, 'ROOT', root):
                    self.result(rules=['QL2'], exemptions=['QL2: no test named'])

    def test_record(self):
        for name, record, valid in [
            ('exists', 'README.md', True),
            ('missing', 'absent_record.md', False),
            ('tracked_missing', 'README.md', False),
            ('neither', None, False),
            ('untracked', 'untracked.md', False),
        ]:
            with self.subTest(name=name):
                root = Path(self.tmp.name) / 'repository'
                root.mkdir(exist_ok=True)
                subprocess.run(['git', '-C', str(root), 'init', '-q'], check=True)
                (root / 'README.md').write_text('Governance record\n')
                (root / 'untracked.md').write_text('Untracked record\n')
                subprocess.run(['git', '-C', str(root), 'add', 'README.md'], check=True)
                if name == 'tracked_missing':
                    (root / 'README.md').unlink()
                suffix = f'Record: `{record}`.' if record else 'Governance action.'
                self.text('CASES.md', f'## Not expressible as a case\n- QL2: {suffix}\n')
                with patch.object(coverage, 'ROOT', root):
                    self.result(**({} if valid else dict(rules=['QL2'], exemptions=['QL2: no test named'])))
                    with patch('sys.argv', ['live-coverage', '--strict', '--kit', str(self.kit), '--specs', str(self.specs)]), contextlib.redirect_stdout(io.StringIO()):
                        self.assertEqual(coverage.main(), int(not valid))

    def test_corpus_marker(self):
        root = Path(__file__).resolve().parents[1]
        check = (root / 'check.sh').read_text()
        command = check.split("step live-coverage ", 1)[1].split("\n}\n", 1)[0].split('\n', 1)[1]
        command = 'COLLECTION_KIT=' + str(self.kit) + '\n' + command
        command = command.replace('scripts/live-coverage.py', str(root / 'scripts/live-coverage.py') + ' --kit ' + str(self.kit) + ' --specs ' + str(self.specs))
        for marker, expected in [('incomplete', 0), ('complete', 1)]:
            self.text('CASES.md', 'Corpus: ' + marker + '\n')
            result = subprocess.run(['bash', '-eu', '-c', command], capture_output=True, text=True, check=False)
            self.assertEqual(result.returncode, expected, result.stdout + result.stderr)
        self.assertEqual(result.stdout, 'covers:\nrules:\n  QL2\nrefusals:\nterms:\nplan_items:\nexemptions:\noffline_fields:\n')

    def test_strict_all_categories(self):
        for category in self.empty:
            for strict in (False, True):
                missing = dict(self.empty, **{category: ['missing']})
                with patch.object(coverage, 'uncovered', return_value=missing), patch.object(coverage, 'term_information', return_value=None), patch('sys.argv', ['live-coverage'] + (['--strict'] if strict else [])), contextlib.redirect_stdout(io.StringIO()):
                    self.assertEqual(coverage.main(), int(strict))
        with patch.object(coverage, 'uncovered', return_value=self.empty), patch.object(coverage, 'term_information', return_value='information'), patch('sys.argv', ['live-coverage','--strict']), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(coverage.main(), 0)


if __name__ == '__main__':
    unittest.main()
