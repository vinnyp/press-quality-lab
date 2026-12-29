"""Controls for the U9 judge-version-only expectation check."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location('judge_switch', Path(__file__).with_name('check-judge-switch.py'))
SWITCH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SWITCH)


class JudgeSwitchControls(unittest.TestCase):
    def test_only_output_versions_change(self):
        original = {'id': 'case-001', 'baseline': {'rulebook_version': '1.0'},
                    'expect': {'exit_code': 0, 'judge_output': {'rulebook_version': '1.0'}}}
        with tempfile.TemporaryDirectory(prefix='pql-judge-switch-') as temporary:
            root = Path(temporary)
            sealed = root / 'docs/specs/conformance-collection-1.5/cases/case-001/case.json'
            current = root / 'docs/specs/conformance/cases/case-001/case.json'
            for path in (sealed, current):
                path.parent.mkdir(parents=True)
            sealed.write_text(json.dumps(original))
            expected = copy.deepcopy(original)
            expected['expect']['judge_output']['rulebook_version'] = '1.1'
            current.write_text(json.dumps(expected))
            self.assertEqual(SWITCH.check(root), 1)
            for label in ('exit', 'baseline', 'verdict'):
                with self.subTest(label=label):
                    mutant = copy.deepcopy(expected)
                    if label == 'exit':
                        mutant['expect']['exit_code'] = 4
                    elif label == 'baseline':
                        mutant['baseline']['rulebook_version'] = '1.1'
                    else:
                        mutant['expect']['judge_output']['verdict'] = 'changed'
                    current.write_text(json.dumps(mutant))
                    with self.assertRaisesRegex(ValueError, 'changed beyond judge version'):
                        SWITCH.check(root)


    def test_only_empty_host_and_verifier_are_dropped(self):
        def check(before, after, spec=('conformance', 'conformance-collection-1.5')):
            with tempfile.TemporaryDirectory(prefix='pql-judge-switch-') as temporary:
                root = Path(temporary)
                for folder, members in ((spec[1], before), (spec[0], after)):
                    path = root / 'docs/specs' / folder / 'cases/case-001/case.json'
                    path.parent.mkdir(parents=True)
                    path.write_text(json.dumps({'input': members}))
                return SWITCH.check(root)
        empty = {'mode': 'replay', 'host': None, 'verifier': None}
        self.assertEqual(check(empty, {'mode': 'replay'}), 1)
        for label, before, after in (
                ('a member with content dropped', {'host': {'known_fast': []}}, {}),
                ('one empty member kept', empty, {'mode': 'replay', 'host': None}),
                ('another empty member dropped', {'baseline': None}, {}),
                ('another member changed', empty, {'mode': 'live'})):
            with self.subTest(label=label), self.assertRaisesRegex(ValueError, 'changed beyond'):
                check(before, after)
        with self.assertRaisesRegex(ValueError, 'changed beyond'):
            check(empty, {'mode': 'replay'}, ('steering', 'steering-collection-1.2'))


    def test_only_the_stated_output_digest_changes(self):
        (old, new), = SWITCH.OUTPUT_DIGESTS.items()
        for member, before, after, passes in (
                ('judge_output', old, new, True), ('judge_output', old, old, False),
                ('judge_output', 'b' * 64, new, False), ('judge_input', old, new, False)):
            expect = {'expect': {member: {'canonical_sha256': before, 'bytes': 1}}}
            changed = {'expect': {member: {'canonical_sha256': after, 'bytes': 1}}}
            SWITCH.update_versions(expect)
            with self.subTest(member=member, before=before[:4], after=after[:4]):
                self.assertEqual(expect == changed, passes)


    def test_only_offline_cases_leave_the_sealed_comparison(self):
        with tempfile.TemporaryDirectory(prefix='pql-offline-switch-') as temporary:
            root = Path(temporary)
            for folder in ('conformance', 'conformance-collection-1.5'):
                for number, mode in ((1, 'offline'), (2, 'live')):
                    path = root / 'docs/specs' / folder / 'cases' / f'case-{number:03}' / 'case.json'
                    path.parent.mkdir(parents=True)
                    path.write_text(json.dumps({'input': {'mode': mode}, 'expect': {'exit_code': 0}}))
            offline = root / 'docs/specs/conformance/cases/case-001/case.json'
            offline.write_text(json.dumps({'input': {'mode': 'offline'}, 'expect': {'exit_code': 4}}))
            added = root / 'docs/specs/conformance/cases/case-999/case.json'
            added.parent.mkdir(parents=True)
            added.write_text(json.dumps({'input': {'mode': 'offline'}}))
            self.assertEqual(SWITCH.check(root), 1)
            added.write_text(json.dumps({'input': {'mode': 'live'}}))
            with self.assertRaisesRegex(ValueError, 'no sealed predecessor'):
                SWITCH.check(root)
            added.write_text(json.dumps({'input': {'mode': 'offline'}}))
            live = root / 'docs/specs/conformance/cases/case-002/case.json'
            live.write_text(json.dumps({'input': {'mode': 'live'}, 'expect': {'exit_code': 4}}))
            with self.assertRaisesRegex(ValueError, 'changed beyond'):
                SWITCH.check(root)


if __name__ == '__main__':
    unittest.main()
