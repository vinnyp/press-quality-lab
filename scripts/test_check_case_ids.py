"""Current identity/call/target controls, each changing one passing case."""
import contextlib
import copy
import importlib.util
import io
import json
from pathlib import Path
import shutil
import sys
import tempfile
import unittest
from unittest.mock import patch

PATH = Path(__file__).with_name('check-case-ids.py')
spec = importlib.util.spec_from_file_location('case_ids_control', PATH)
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class CaseIDsTest(unittest.TestCase):
    def setUp(self):
        self.scratch = tempfile.TemporaryDirectory(prefix='pql-current-ids-')
        self.addCleanup(self.scratch.cleanup)
        self.root = Path(self.scratch.name)
        for name in ('subjects', 'recordings'):
            (self.root / name).symlink_to(checker.KIT / name, target_is_directory=True)
        self.directory = self.root / 'cases/synthetic'
        shutil.copytree(checker.KIT / 'cases/case-001', self.directory)
        self.record_path = self.directory / 'input.json'
        self.case_path = self.directory / 'case.json'
        self.record = json.loads(self.record_path.read_text())
        self.case = json.loads(self.case_path.read_text())
        self.check()

    def check(self):
        with contextlib.redirect_stdout(io.StringIO()):
            checker.check(self.root / 'cases')

    def write(self, path, value):
        path.write_text(json.dumps(value))

    def test_compared_count(self):
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            checker.check(self.root / 'cases')
        self.assertEqual(output.getvalue(),
                         '1 judge-checked cases cross-checked; 41 offline evidence rows compared\n')

    def test_empty_cases_fail(self):
        empty = self.root / 'empty'
        empty.mkdir()
        with self.assertRaisesRegex(ValueError, 'no judge-checked cases checked'):
            checker.check(empty)

    def test_no_evidence_compared(self):
        with patch.object(checker, 'check_offline', return_value=0):
            with self.assertRaisesRegex(ValueError, '^no offline evidence rows compared$'):
                self.check()

    def test_pairing_and_preimage_set(self):
        for mutation in ('drop', 'duplicate', 'required', 'preimage'):
            with self.subTest(mutation=mutation):
                record = copy.deepcopy(self.record)
                pres = json.loads((self.directory / 'preimages.json').read_text())
                if mutation == 'drop':
                    record['evidence'].pop()
                elif mutation == 'duplicate':
                    record['evidence'].append(record['evidence'][0])
                elif mutation == 'required':
                    record['required'].pop()
                else:
                    pres.pop(record['evidence'][0]['check_id'])
                with self.assertRaisesRegex(ValueError, 'evidence check ids must pair'):
                    checker.check_pairing(record, pres)
        remote = dict(self.record['required'][0], not_run='remote')
        checker.check_pairing({'required':[remote], 'evidence':[]}, {remote['id']:{}})
        with self.assertRaisesRegex(ValueError, 'evidence check ids must pair'):
            checker.check_pairing({'required':[remote], 'evidence':[self.record['evidence'][0]]}, {remote['id']:{}})

    def test_ids_and_seed(self):
        path = self.directory / 'preimages.json'
        original = json.loads(path.read_text())
        for field in ('seed', 'budget_seconds'):
            value = copy.deepcopy(original)
            pre = next(iter(value.values()))
            pre[field] = '0' * 64 if field == 'seed' else 1
            self.write(path, value)
            with self.assertRaisesRegex(ValueError, 'preimage id mismatch'):
                self.check()
        self.write(path, original)
        subject_path = self.directory / 'subject.json'
        subject = json.loads(subject_path.read_text())
        subject['seed'] = None
        self.write(subject_path, subject)
        with self.assertRaisesRegex(ValueError, 'seed digest mismatch'):
            self.check()

    def test_calls_are_complete(self):
        # QT6 requires every semantic call, independent of the stated outcomes.
        for index in (0, len(self.case['expect']['calls']) - 1):
            value = copy.deepcopy(self.case)
            value['expect']['calls'].pop(index)
            self.write(self.case_path, value)
            with self.assertRaisesRegex(ValueError, 'implied invocations differ'):
                self.check()

    def test_refusal_and_flag_controls_are_listed(self):
        for number, select in [('786', lambda k: k.get('refusal', {}).get('role') == 'read_repeat'),
                               ('766', lambda k: k['words'] == ['add'] and not k.get('refusal'))]:
            with self.subTest(case=number), tempfile.TemporaryDirectory(prefix='pql-current-calls-') as temporary:
                root = Path(temporary)
                for name in ('subjects', 'recordings'):
                    (root / name).symlink_to(checker.KIT / name, target_is_directory=True)
                directory = root / 'cases/synthetic'
                shutil.copytree(checker.KIT / 'cases' / ('case-' + number), directory)
                with contextlib.redirect_stdout(io.StringIO()):
                    checker.check(root / 'cases')
                path = directory / 'case.json'
                case = json.loads(path.read_text())
                index = next(i for i, key in enumerate(case['expect']['calls']) if select(key))
                case['expect']['calls'].pop(index)
                self.write(path, case)
                with self.assertRaisesRegex(ValueError, 'implied invocations differ'):
                    checker.check(root / 'cases')

    def test_seed_fixtures_refuse_links(self):
        for kind in ('link', 'special_file'):
            value = copy.deepcopy(self.case)
            value['input']['fixtures'] = [dict(kind=kind, path='seed/foreign', detail=None)]
            self.write(self.case_path, value)
            with self.assertRaisesRegex(ValueError, 'seed contains a link or special file'):
                self.check()

    def test_targets_and_tiers(self):
        for field in ('kind', 'id', 'tier'):
            value = copy.deepcopy(self.record)
            value['evidence'][0]['targets'][0][field] = 'mutated'
            self.write(self.record_path, value)
            with self.assertRaisesRegex(ValueError, 'target kinds, ids or tiers differ'):
                self.check()
        value = copy.deepcopy(self.record)
        value['evidence'][0]['tier'] = 'live'
        self.write(self.record_path, value)
        with self.assertRaisesRegex(ValueError, 'evidence tier differs'):
            self.check()

    def test_evidence_fields(self):
        for field, replacement in [('outcome', 'not_held'), ('reason', 'precondition_unmet'),
                                   ('failure_kind', 'crashed'), ('target_size', 987654),
                                   ('precondition_observed', True)]:
            with self.subTest(field=field):
                value = copy.deepcopy(self.record)
                value['evidence'][0][field] = replacement
                self.write(self.record_path, value)
                digest = value['evidence'][0]['check_id']
                expected = (field + ' differs: ' + digest + ': derived '
                            + repr(self.record['evidence'][0][field]) + ', recorded ' + repr(replacement))
                with self.assertRaises(ValueError) as caught:
                    self.check()
                self.assertEqual(str(caught.exception), self.case['id'] + ': ' + expected)

    def offline(self, record, preimages=None):
        if preimages is None:
            preimages = json.loads((self.directory / 'preimages.json').read_text())
        return checker.check_offline(self.directory, self.case, record, preimages, self.root)

    def test_semantic_row_pairing(self):
        for mutation in ('missing', 'extra', 'repeated'):
            with self.subTest(mutation=mutation):
                record = copy.deepcopy(self.record)
                preimages = json.loads((self.directory / 'preimages.json').read_text())
                if mutation == 'missing':
                    record['evidence'].pop()
                elif mutation == 'extra':
                    extra = copy.deepcopy(record['evidence'][0])
                    pre = dict(preimages[extra['check_id']], probe='invented')
                    extra['check_id'] = checker.ids.check_id(pre)
                    preimages[extra['check_id']] = pre
                    record['evidence'].append(extra)
                else:
                    record['evidence'].append(copy.deepcopy(record['evidence'][0]))
                with self.assertRaises(ValueError) as caught:
                    self.offline(record, preimages)
                self.assertEqual(str(caught.exception),
                                 'semantic evidence rows must pair one-to-one with derived rows')

    def test_local_cannot_be_marked_remote(self):
        record = copy.deepcopy(self.record)
        missing = record['evidence'].pop()['check_id']
        next(row for row in record['required'] if row['id'] == missing)['not_run'] = 'remote'
        self.write(self.record_path, record)
        with self.assertRaises(ValueError) as caught:
            self.check()
        self.assertEqual(str(caught.exception), self.case['id']
                         + ': semantic evidence rows must pair one-to-one with derived rows')

    def test_not_run_reasons(self):
        # A spurious mark must fail even when evidence remains present.
        record = copy.deepcopy(self.record)
        record['required'][0]['not_run'] = 'remote'
        with self.assertRaises(ValueError) as caught:
            self.offline(record)
        self.assertEqual(str(caught.exception), 'not_run entries differ from derived left_out reasons')
        # Real remote checks must also be marked with exactly their left-out reason.
        directory = self.root / 'remote'
        shutil.copytree(checker.KIT / 'cases/case-1036', directory)
        case = json.loads((directory / 'case.json').read_text())
        original = json.loads((directory / 'input.json').read_text())
        preimages = json.loads((directory / 'preimages.json').read_text())
        checker.check_offline(directory, case, original, preimages, self.root)
        for mutation in ('missing', 'wrong', 'repeated'):
            with self.subTest(mutation=mutation):
                record = copy.deepcopy(original)
                row = next(row for row in record['required'] if row.get('not_run'))
                if mutation == 'missing':
                    del row['not_run']
                elif mutation == 'wrong':
                    row['not_run'] = 'invented'
                else:
                    record['required'].append(copy.deepcopy(row))
                with self.assertRaises(ValueError) as caught:
                    checker.check_offline(directory, case, record, preimages, self.root)
                self.assertEqual(str(caught.exception), 'not_run entries differ from derived left_out reasons')

    def test_observed_streams(self):
        for field, replacement in [('bytes', 1), ('sha256', '0' * 64)]:
            value = copy.deepcopy(self.record)
            value['evidence'][0]['observed']['stdout'][field] = replacement
            self.write(self.record_path, value)
            with self.assertRaisesRegex(ValueError, 'stream differs from recording'):
                self.check()

    def test_cli_reports_failure(self):
        self.record['evidence'].pop()
        self.write(self.record_path, self.record)
        with patch.object(sys, 'argv', ['check-case-ids.py', str(self.root / 'cases')]), contextlib.redirect_stderr(io.StringIO()) as errors:
            self.assertEqual(checker.main(), 1)
        self.assertIn('evidence check ids must pair', errors.getvalue())

    def test_rule_mutations_are_caught(self):
        source = PATH.read_text()
        rows = [
            ("if projection['calls'] != case['expect']['calls']:", 'if False:', 'test_calls_are_complete'),
            ("if sorted(targets, key=lambda v: json.dumps(v, sort_keys=True)) != sorted(evidence['targets'], key=lambda v: json.dumps(v, sort_keys=True)):", 'if False:', 'test_targets_and_tiers'),
            ("if fixture['kind'] in ('link', 'special_file')", "if False and fixture['kind'] in ('link', 'special_file')", 'test_seed_fixtures_refuse_links'),
            ("if ids.check_id(pre) != digest:", 'if False:', 'test_ids_and_seed'),
            ("if pre['seed'] != seed:", 'if False:', 'test_ids_and_seed'),
            ("if expected['tier'] != evidence['tier']:", 'if False:', 'test_targets_and_tiers'),
            ("for field in ('bytes', 'sha256')", "for field in ('sha256',)", 'test_observed_streams'),
            ("and entry.get(\"not_run\") != \"remote\"", '', 'test_pairing_and_preimage_set'),
            ("if not checked:", 'if False:', 'test_empty_cases_fail'),
        ]
        rows += [
            ("len(actual) != len(set(actual)) or ", '', 'test_semantic_row_pairing'),
            ("set(actual) != set(rows)", 'False', 'test_semantic_row_pairing'),
            ("len(not_run) != len(dict(not_run)) or ", '', 'test_not_run_reasons'),
            ("dict(not_run) != omitted", 'False', 'test_not_run_reasons'),
            ("if not evidence_rows:", 'if False:', 'test_no_evidence_compared'),
            ("return len(actual)", 'return 1', 'test_compared_count'),
        ]
        for field in ('outcome', 'reason', 'failure_kind', 'target_size', 'precondition_observed'):
            rows.append(("if expected[field] != evidence[field]:",
                         "if field != " + repr(field) + " and expected[field] != evidence[field]:",
                         'test_evidence_fields'))
        for old, new, witness in rows:
            with self.subTest(mutation=old):
                self.assertIn(old, source)
                namespace = {'__file__':str(PATH), '__name__':'case_ids_mutant'}
                exec(compile(source.replace(old, new), '<ids-mutant>', 'exec'), namespace)
                mutant = type('Mutant', (), namespace)
                outcome = unittest.TestResult()
                with patch.dict(globals(), checker=mutant), contextlib.redirect_stdout(io.StringIO()):
                    CaseIDsTest(witness).run(outcome)
                self.assertTrue(outcome.failures or outcome.errors, old)


if __name__ == '__main__':
    unittest.main()
