"""Mutations for the allowed U11 expectation delta."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location('result_switch', Path(__file__).with_name('check-result-switch.py'))
SWITCH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SWITCH)


class ResultSwitchControls(unittest.TestCase):
    def test_result_members_only(self):
        original = {'input': {'scope': ['conformance']}, 'expect': {
            'exit_code': 0, 'report': {'report_version': '5', 'mode': 'offline',
                                      'standing': {}, 'baseline_standing': None, 'withdrawn': []},
            'judge_output': {'rulebook_version': '1.0', 'verdict': {'plain': 'green'}}}}
        with tempfile.TemporaryDirectory(prefix='pql-result-switch-') as temporary:
            root = Path(temporary)
            sealed = root / 'docs/specs/conformance-collection-1.5/cases/renamed/case.json'
            current = root / 'docs/specs/conformance/cases/renamed/case.json'
            for path in (sealed, current):
                path.parent.mkdir(parents=True)
            sealed.write_text(json.dumps(original))
            expected = copy.deepcopy(original)
            expected['expect']['judge_output']['rulebook_version'] = '1.1'
            expected['expect']['report'] = {'report_version': '6', 'mode': 'offline',
                                          'rules': None, 'offline': {'statements': [], 'left_out': None}}
            current.write_text(json.dumps(expected))
            self.assertEqual(SWITCH.check(root), 1)
            for label in ('input', 'exit', 'verdict', 'report_extra', 'report_mode'):
                with self.subTest(label=label):
                    mutant = copy.deepcopy(expected)
                    if label == 'input':
                        mutant['input']['scope'] = ['steering']
                    elif label == 'exit':
                        mutant['expect']['exit_code'] = 4
                    elif label == 'verdict':
                        mutant['expect']['judge_output']['verdict']['plain'] = 'red'
                    elif label == 'report_extra':
                        mutant['expect']['report']['extra'] = True
                    else:
                        mutant['expect']['report']['mode'] = 'live'
                    current.write_text(json.dumps(mutant))
                    with self.assertRaisesRegex(ValueError, 'changed beyond U11'):
                        SWITCH.check(root)


    def test_live_baseline_rollup(self):
        before = {'report': {'mode': 'live', 'baseline_standing': 'flagged'},
                  'baseline_standing': {'entries': {'kept': 'unchanged'}, 'overall': 'flagged'}}
        after = copy.deepcopy(before)
        after['report']['baseline_standing'] = 'none'
        after['baseline_standing']['overall'] = 'none'
        self.assertEqual(SWITCH.normalize_expect(before), SWITCH.normalize_expect(after))
        after['baseline_standing']['entries']['kept'] = 'changed'
        self.assertNotEqual(SWITCH.normalize_expect(before), SWITCH.normalize_expect(after))


    def test_only_offline_cases_leave_the_sealed_comparison(self):
        with tempfile.TemporaryDirectory(prefix='pql-offline-switch-') as temporary:
            root = Path(temporary)
            for folder in ('conformance', 'conformance-collection-1.5'):
                for number, mode in ((1, 'offline'), (2, 'live')):
                    path = root / 'docs/specs' / folder / 'cases' / f'case-{number:03}' / 'case.json'
                    path.parent.mkdir(parents=True)
                    path.write_text(json.dumps({'input': {'mode': mode}, 'expect': {'exit_code': 0}}))
            live_before = root / 'docs/specs/conformance-collection-1.5/cases/case-002/case.json'
            live_before.write_text(json.dumps({'input': {'mode': 'live', 'host': None, 'verifier': None},
                                                'expect': {'exit_code': 0}}))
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
