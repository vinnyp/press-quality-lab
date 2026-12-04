"""Coverage reporter controls with independent miniature specification inputs."""
import contextlib
import importlib.util
import io
import json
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
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: governed by QL1.\n')
        self.specs.mkdir()
        (self.specs / 'plan.json').write_text(json.dumps({'plan_item': list(coverage.PLAN_ITEMS)}))
        self.empty = dict(covers=[], rules=[], refusals=[], terms=[], plan_items=[])

    def write(self, path, value):
        self.text(path, json.dumps(value))

    def text(self, path, value):
        p = self.kit / path
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(value)

    def result(self, **changes):
        self.assertEqual(coverage.uncovered(self.kit, self.specs), dict(self.empty, **changes))

    def test_subject_only(self):
        self.result()
        self.text('CASES.md', '## Not expressible as a case\n- `QL1`: see QL2.\n')
        self.result(rules=['QL2'])
        self.text('CASES.md', '## Live and replay limits\nQL2 in prose\n')
        self.result(rules=['QL2'])

    def test_explicit_tokens_only(self):
        self.write('cases/one/case.json', {'covers': ['term:retry'], 'rules': ['QL1']})
        for section in ('Not expressible as a case', 'Live and replay limits'):
            self.text('CASES.md', f'## {section}\n- `QL2`: `cause:remote_failed`, `order:QL42.1>QL42.2`.\n')
            self.result()
            self.text('CASES.md', f'## {section}\n- `QL2`: `remote_failed`, order:QL42.1>QL42.2.\n')
            self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'])
        self.text('CASES.md', '## Other\n- `QL2`: `cause:remote_failed`, `order:QL42.1>QL42.2`.\n')
        self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'], rules=['QL2'])

    def test_section_end(self):
        self.write('cases/one/case.json', {'covers': ['term:retry'], 'rules': ['QL1']})
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: engine.\n## Other\n- `QL1`: `cause:remote_failed`, `order:QL42.1>QL42.2`.\n')
        self.result(covers=['cause:remote_failed', 'order:QL42.1>QL42.2'])

    def test_terms_and_schema_information(self):
        self.result()
        self.write('cases/one/case.json', {'covers': ['cause:remote_failed', 'order:QL42.1>QL42.2'], 'rules': ['QL1']})
        self.result(covers=['term:retry'], terms=['term:retry'])
        self.assertIsNone(coverage.term_information(self.kit))
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {'pattern': '^(?:cause:remote_failed|order:QL42.1>QL42.2)$'}}}})
        self.result()
        self.assertEqual(coverage.term_information(self.kit), 'Terms coverage unavailable: the case schema covers pattern has no term: tokens.')

    def test_refusal_rows_and_occurrences(self):
        self.text('live-and-replay.md', self.live + '''- **QL59. Rejections**
  | Order | Step | Refusal cause | Exit | Standing |
  |---|---|---|---|---|
  | first | approval (QL27) | `nonce_consumed` | 2 | `none` |
  | second | raced approval (QL27) | `nonce_consumed` | 2 | `none` |
- **QL60. Report**
''')
        case = {'id': 'one', 'covers': ['cause:remote_failed', 'order:QL42.1>QL42.2', 'term:retry'],
                'rules': ['QL1', 'QL59', 'QL60'],
                'expect': {'report': {'standing': 'none', 'refusal': {'rule': 'QL27', 'cause': 'nonce_consumed'}}}}
        self.write('cases/one/case.json', case)
        self.result(refusals=['QL27:nonce_consumed:1', 'QL27:nonce_consumed:2'])
        (self.specs / 'ids.json').write_text(json.dumps({'proof': {'case': 'one'}}))
        (self.specs / 'proof.json').write_text(json.dumps({'refusal': {'rule': 'QL27', 'cause': 'nonce_consumed', 'occurrence': 2}}))
        self.result(refusals=['QL27:nonce_consumed:1'])
        case['expect']['report']['refusal']['cause'] = 'approval_missing'
        self.write('cases/one/case.json', case)
        self.result(refusals=['QL27:nonce_consumed:1', 'QL27:nonce_consumed:2'])
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: engine.\n- `QL27`: `nonce_consumed`.\n')
        self.result()
        self.text('CASES.md', '## Not expressible as a case\n- `QL2`: QL27 `nonce_consumed`.\n')
        self.result(refusals=['QL27:nonce_consumed:1', 'QL27:nonce_consumed:2'])

    def test_refusal_rules_per_cause(self):
        text = """- **QL59. Rejections**
 | Order | Step | Refusal cause | Exit | Standing |
 |---|---|---|---|---|
 | first | copies or metadata (QL21, QL22, QL29) | `copy_changed`, `real_home_unreadable` | 70 | `none` |
 | second | relay copy (QL29) | `copy_changed` | 70 | `none` |
 | host | unreadable set | `recording_unreadable` | 2 | `none` |
- **QL60. Report**
"""
        self.assertEqual(coverage.refusal_rows(text), [
            ('QL21', 'copy_changed', 1, 'none'), ('QL29', 'copy_changed', 1, 'none'),
            ('QL22', 'real_home_unreadable', 1, 'none'), ('QL29', 'copy_changed', 2, 'none'),
            ('QL55', 'recording_unreadable', 1, 'none')])

    def test_all_terms(self):
        names = ['request_chain', 'retry', 'position', 'covered_exchange']
        self.write('schema/case.schema.json', {'properties': {'covers': {'items': {
            'pattern': '^(?:' + '|'.join('term:' + n for n in names) + ')$'}}}})
        self.write('cases/one/case.json', {'covers': ['term:' + n for n in names], 'rules': ['QL1']})
        self.result()
        for name in names:
            self.write('cases/one/case.json', {'covers': ['term:' + n for n in names if n != name], 'rules': ['QL1']})
            self.result(covers=['term:' + name], terms=['term:' + name])

    def test_unambiguous_refusal(self):
        self.text('live-and-replay.md', self.live + '''- **QL59. Rejections**
 | Order | Step | Refusal cause | Exit | Standing |
 |---|---|---|---|---|
 | parse | unknown mode | `unknown_mode` | 64 | `not_determined` |
- **QL60. Report**
''')
        case = {'covers': ['cause:remote_failed', 'order:QL42.1>QL42.2', 'term:retry'], 'rules': ['QL1','QL59','QL60'],
                'expect': {'report': {'standing': 'not_determined', 'refusal': {'rule': 'QL58', 'cause': 'unknown_mode'}}}}
        self.write('cases/one/case.json', case)
        self.result()
        case['expect']['report']['refusal']['rule'] = 'QL1'
        self.write('cases/one/case.json', case)
        self.result(refusals=['QL58:unknown_mode:1'])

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
