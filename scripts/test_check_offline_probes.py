"""Controls for the case checks of the offline probes of collection 1.4: QP15 to QP18's implied
invocations, the refusal check of QP20 and QP21, and the row counts of QP22 and QP23. Each control
changes one input and shows that the check notices."""
import base64
import contextlib
import hashlib
import importlib.util
import io
import json
import shutil
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


case_ids = load('case_ids_probes', 'check-case-ids.py')
outcomes = load('outcomes_probes', 'check-case-outcomes.py')
ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / Path(__file__).with_name('kitpath.txt').read_text().strip()


def find_case(form, probe, **parameters):
    """The first case of the kit whose form is `form` and that holds a check of `probe` whose
    parameters include `parameters`."""
    for path in sorted((KIT / 'cases').glob('*/case.json')):
        case = json.loads(path.read_text())
        if case['kind'] != 'judge-checked' or case['input'].get('form') != form:
            continue
        pres = json.loads((path.parent / 'preimages.json').read_text())
        if any(p['probe'] == probe and all(p['parameters'].get(k) == v for k, v in parameters.items()) for p in pres.values()):
            return path.parent.name
    raise AssertionError('no case: ' + form + ' ' + probe)


class OfflineProbeControls(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix='pql-offline-probes-')
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        for name in ('subjects',):
            (self.root / name).symlink_to(KIT / name, target_is_directory=True)
        (self.root / 'behaviour').mkdir()
        self.cases = self.root / 'cases'
        self.cases.mkdir()

    def copy(self, name):
        shutil.copytree(KIT / 'cases' / name, self.cases / name)
        case = json.loads((self.cases / name / 'case.json').read_text())
        link = self.root / 'behaviour' / (case['input']['form'] + '.json')
        if not link.exists():
            shutil.copy(KIT / 'behaviour' / link.name, link)
        return self.cases / name

    def run_outcomes(self):
        output = io.StringIO()
        with patch.object(sys, 'argv', ['check-case-outcomes.py', str(self.root), str(self.cases)]), contextlib.redirect_stdout(output):
            status = outcomes.main()
        return status, output.getvalue()

    def edit(self, path, change):
        data = json.loads(path.read_text())
        change(data)
        path.write_text(json.dumps(data))

    def edit_recording(self, form, change):
        path = self.root / 'behaviour' / (form + '.json')
        self.edit(path, change)

    def run_of(self, form, role=None, words=None):
        recording = json.loads((self.root / 'behaviour' / (form + '.json')).read_text())
        for entry in recording['invocations']:
            key = entry['key']
            if role is not None and key.get('refusal', {}).get('role') == role:
                return entry['confined'][0]
            if role is None and key['words'] == words and not key.get('refusal') and key['home'] == 'seed':
                return entry['confined'][0]
        raise AssertionError('no run')

    # --- the refusal check
    def test_refusal_held_is_derived(self):
        self.copy('case-786')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)

    def test_refusal_outcome_is_checked(self):
        folder = self.copy('case-786')
        # Every refusal check of the case is held; a recording that lacks the refusal text makes it not observed.
        def drop_text(d):
            for entry in d['invocations']:
                if entry['key'].get('refusal', {}).get('role') == 'unconfirmed':
                    run = entry['confined'][0]
                    run['stderr']['kept'] = base64.b64encode(b'nothing to see\n').decode()
        self.edit_recording('remove-touches-store', drop_text)
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)
        self.assertIn("recording says ('not_observed', 'precondition_unmet', None)", text)

    def test_refusal_cause_is_checked(self):
        folder = self.copy('case-789')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        self.edit(folder / 'case.json', lambda d: d['expect']['causes'][0].update(cause='flag_control_inconclusive'))
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)
        self.assertIn('cause flag_control_inconclusive; recording says confirmation_not_shown', text)

    def test_home_inspection_not_finished(self):
        folder = self.copy('case-809')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        self.edit(folder / 'case.json', lambda d: d['input']['host'].update(home_inspection='finished'))
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)

    def test_change_outside_the_data_file_decides_before_row_five(self):
        self.copy('case-810')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)

    # --- implied invocations
    def test_refusal_runs_are_listed(self):
        folder = self.copy('case-786')
        case_ids.check(self.cases)
        case = json.loads((folder / 'case.json').read_text())
        for index, key in enumerate(case['invocations']):
            if key.get('refusal', {}).get('role') == 'read_repeat':
                break
        else:
            self.fail('case lists no read_repeat run')
        del case['invocations'][index]
        (folder / 'case.json').write_text(json.dumps(case))
        with self.assertRaisesRegex(ValueError, 'implied invocation not in case'):
            case_ids.check(self.cases)

    def test_ordinary_run_of_a_flag_check_is_listed(self):
        folder = self.copy('case-766')
        case_ids.check(self.cases)
        case = json.loads((folder / 'case.json').read_text())
        case['invocations'] = [k for k in case['invocations'] if not (k['words'] == ['add'] and not k.get('refusal'))]
        (folder / 'case.json').write_text(json.dumps(case))
        with self.assertRaisesRegex(ValueError, 'implied invocation not in case'):
            case_ids.check(self.cases)

    # --- rows
    def test_rows_are_counted(self):
        for number in (800, 801, 802, 803, 804):
            self.copy('case-%d' % number)
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)

    def test_zero_rows_is_checked(self):
        folder = self.copy('case-802')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        def reason(d):
            for pre in d.values():
                if pre['probe'] in ('byte_bound', 'exit_codes', 'store_unchanged') and pre['words'] == ['list']:
                    pre['parameters']['rows']['may_be_empty'] = True
        self.edit(folder / 'preimages.json', reason)
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)

    def test_ndjson_counts_a_zero_value(self):
        # {"count":0} names a value other than null or an empty array, so it is one row (QP22).
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(b'{"count":0}\n').decode())), dict(format='ndjson', pointer='/count')), 1)
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(b'{"count":null}\n{"count":[]}\n{}\n').decode())), dict(format='ndjson', pointer='/count')), 0)
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(b'{"count":1}\nplain\n').decode())), dict(format='ndjson', pointer='/count')), 'unreadable')
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=True, kept=base64.b64encode(b'{"count":1}\n').decode())), dict(format='ndjson', pointer='/count')), 'cut')

    def test_json_rows_follow_the_judge_contract(self):
        def rows(raw, pointer):
            return outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(raw).decode())), dict(format='json', pointer=pointer))
        self.assertEqual(rows(b'{"a":[1,2,3]}', '/a'), 3)
        self.assertEqual(rows(b'{"a":null}', '/a'), 0)
        self.assertEqual(rows(b'{"a":1}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":[1],"a":[2]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":[123456789012345678901234567890123]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":[12345678901234567890123456789012]}', '/a'), 1)
        self.assertEqual(rows(b'{"a":[1e10000]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":["\\ud800"]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":["\\ud83d\\ude00"]}', '/a'), 1)


if __name__ == '__main__':
    unittest.main()
