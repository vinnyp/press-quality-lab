"""U13 inventory checks; no programs or collection engine are executed."""
import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import unittest

SPEC = importlib.util.spec_from_file_location(
    'offline_case_match', Path(__file__).with_name('offline-case-match.py'))
MATCH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MATCH)


class OfflineCaseMatchTests(unittest.TestCase):
    def setUp(self):
        self.case = json.loads((MATCH.SEALED / 'case-001/case.json').read_text())

    def test_inventory_covers_disk_and_current_inputs(self):
        actual = json.loads(MATCH.OUTPUT.read_text())
        self.assertEqual(actual, MATCH.inventory(MATCH.SEALED))
        on_disk = {json.loads(p.read_text())['id']
                   for p in MATCH.SEALED.glob('*/case.json')
                   if json.loads(p.read_text())['input']['mode'] == 'offline'}
        ids = [row['id'] for row in actual['cases']]
        self.assertEqual(len(ids), 319)
        self.assertEqual(len(ids), len(set(ids)))
        self.assertEqual(set(ids), on_disk)

    def test_input_faults_keep_their_named_existing_tests(self):
        expected = {
            ('private_copy', 'changed'): 'changed_copy',
            ('read_calibration', 'not_moved'): 'read_not_moved',
            ('store_control', 'not_detected'): 'blind_comparison',
            ('known_fast', 'over'): 'slow_control',
            ('home_inspection', 'not_finished'): 'unreadable_home',
        }
        for (field, value), name in expected.items():
            with self.subTest(field=field):
                case = copy.deepcopy(self.case)
                case['input']['host'][field] = value
                row = MATCH.route(case)
                self.assertEqual(row['route'], 'fault')
                self.assertEqual(row['faults'][0]['input'], '/input/host/' + field)
                test_file, test = row['faults'][0]['test'].split(':')
                self.assertEqual(test, 'TestOfflineFaults/' + name)
                text = (MATCH.ROOT / test_file).read_text()
                self.assertIn('func TestOfflineFaults(', text)
                self.assertIn('"' + name + '"', text)

    def test_fault_is_not_lost_when_retired_switch_also_fails(self):
        self.case['input']['host']['private_copy'] = 'changed'
        self.case['input']['host']['self_test'] = 'failed'
        self.assertEqual(MATCH.route(self.case)['route'], 'fault')

    def test_all_retired_host_inputs_have_a_reason(self):
        changes = [
            {'self_test': 'failed'},
            {'confinement': {'applied': False, 'sandbox_exec_exit': 71}},
            {'variants': {'computation': {'applied': False, 'sandbox_exec_exit': 65}}},
            {'read_control': 'not_killed'},
            {'kill_attribution': [{'by': 'code_signing'}]},
        ]
        for change in changes:
            with self.subTest(change=change):
                case = copy.deepcopy(self.case)
                case['input']['host'].update(change)
                row = MATCH.route(case)
                self.assertEqual(row['route'], 'reason')
                self.assertTrue(row['reason'])

    def test_id_rules_and_verdict_do_not_decide_route(self):
        for field, value in [('id', 'case-9999'), ('rules', []), ('expect', {})]:
            case = copy.deepcopy(self.case)
            case[field] = value
            self.assertEqual(MATCH.route(case), MATCH.route(self.case))
        self.case['input']['host'] = None
        self.case['input']['verifier'] = 'real'
        self.assertEqual(MATCH.route(self.case)['route'], 'real')

    def test_resolves_home_is_retired_for_any_id(self):
        # QT5: a system-dependent form used only by retired QH15 is not real.
        case = copy.deepcopy(self.case)
        case['input']['form'] = 'resolves-home'
        for case_id in ('case-963', 'case-9999'):
            case['id'] = case_id
            row = MATCH.route(case)
            self.assertEqual(row['route'], 'reason')
            self.assertIn('QH15', row['reason'])
            self.assertIn('QT5', row['reason'])
        rows = MATCH.inventory(MATCH.SEALED)['cases']
        self.assertEqual({kind: sum(r['route'] == kind for r in rows)
                          for kind in ('real', 'fault', 'reason')},
                         {'real': 281, 'fault': 10, 'reason': 28})

    def test_confinement_purposes_are_retired_for_any_case_id(self):
        forms = ['tries-network', 'starts-child', 'listens', 'ignores-home',
                 'cache-outside-home', 'reads-key-file', 'signals-process',
                 'forges-atime', 'reads-process-env', 'live-first',
                 'remove-remote-unguarded']
        for form in forms:
            case = copy.deepcopy(self.case)
            case['id'] = 'case-9999'
            case['input']['form'] = form
            row = MATCH.route(case)
            self.assertEqual(row['route'], 'reason', form)
            self.assertIn('QH10/QH11', row['reason'], form)
        self.assertEqual(MATCH.route(self.case)['route'], 'real')

    def test_live_first_with_an_offline_brake_stays_real(self):
        self.case['input']['form'] = 'live-first'
        for setting in [
                {'applies_to': [['list']], 'args': ['--offline'], 'env': {}},
                {'applies_to': [['list']], 'args': [], 'env': {'WIDGETS_OFFLINE': '1'}}]:
            self.assertEqual(MATCH.route(self.case, {'offline': [setting]})['route'], 'real')
            setting['applies_to'] = [['account']]
            self.assertEqual(MATCH.route(self.case, {'offline': [setting]})['route'], 'reason')

    def test_newly_supported_version_rejection_is_retired_by_content(self):
        case = copy.deepcopy(self.case)
        case['id'] = 'case-9999'
        case['expect'] = {'exit_code': 2, 'rule': 'QS1'}
        self.assertEqual(MATCH.route(case, {'subject_file_version': '1.6'})['route'], 'real')
        row = MATCH.route(case, {'subject_file_version': '1.5'})
        self.assertEqual(row['route'], 'reason')
        self.assertIn('QS1', row['reason'])
        case['expect']['rule'] = 'QS2'
        self.assertEqual(MATCH.route(case, {'subject_file_version': '1.5'})['route'], 'real')

    def test_scripted_anchor_is_reason_for_any_id(self):
        self.case['expect']['judge_output']['anchor'] = {'reason': 'test_run', 'rule': 'N1'}
        self.case['id'] = 'case-9999'
        row = MATCH.route(self.case)
        self.assertEqual(row['route'], 'reason')
        self.assertIn('case-045', row['reason'])

    def test_real_rejection_keeps_invalid_subject_bytes(self):
        case = json.loads((MATCH.SEALED / 'case-129/case.json').read_text())
        self.assertEqual(case['kind'], 'derivation-only')
        self.assertEqual(MATCH.route(case)['route'], 'real')

    def test_existing_inventory_cannot_be_overwritten(self):
        before = MATCH.OUTPUT.read_bytes()
        run = subprocess.run([sys.executable, str(Path(MATCH.__file__))],
                             capture_output=True, check=False)
        self.assertNotEqual(run.returncode, 0)
        self.assertIn(b'FileExistsError', run.stderr)
        self.assertEqual(MATCH.OUTPUT.read_bytes(), before)


if __name__ == '__main__':
    unittest.main()
