#!/usr/bin/env python3
"""Converter controls; never execute the engine or a subject.

Run with uv run --offline --with=jsonschema==4.23.0 python -B
scripts/test_convert_offline_cases.py. TMPDIR may name a task's scratch root.
"""
import json
from pathlib import Path
import subprocess
import tempfile
import unittest

from jsonschema import Draft202012Validator
from referencing import Registry, Resource

ROOT = Path(__file__).resolve().parents[1]
CURRENT = ROOT / 'docs/specs/conformance'
IDS = ('001', '002', '010', '018', '019', '023', '024', '030', '031', '041',
       '051', '055', '072', '143', '172', '177', '781', '893', '910')
CASES = tuple('case-' + value for value in IDS)


def offline_cases(directory):
    return tuple(path.parent.name for path in sorted(directory.glob('*/case.json'))
                 if json.loads(path.read_text())['input']['mode'] == 'offline')


class ConverterTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix='offline-converter-')
        cls.base = Path(cls.scratch.name)
        cls.binary = cls.base / 'convert'
        subprocess.run(['go', 'build', '-tags', 'scripted', '-o', str(cls.binary),
                        './scripts/offlineconvert'], cwd=ROOT, check=True)
        cls.converted = cls.base / 'converted'
        cls.checked_in = offline_cases(CURRENT / 'cases')
        cls.invoke('--out', cls.converted, *sorted(set(CASES) | set(cls.checked_in)))

    @classmethod
    def tearDownClass(cls):
        cls.scratch.cleanup()

    @classmethod
    def invoke(cls, *args, succeeds=True):
        result = subprocess.run([str(cls.binary), *map(str, args)], cwd=ROOT,
                                capture_output=True, text=True)
        if succeeds and result.returncode:
            raise AssertionError(result.stderr)
        if not succeeds and not result.returncode:
            raise AssertionError('converter unexpectedly succeeded')
        return result

    def test_schemas_and_independent_tiers(self):
        resources = [(p.name, Resource.from_contents(json.loads(p.read_text())))
                     for p in (CURRENT / 'schema').glob('*.json')]
        registry = Registry().with_resources(resources)
        validators = {name: Draft202012Validator(
            json.loads((CURRENT / 'schema' / schema).read_text()), registry=registry)
            for name, schema in [('case.json', 'case.schema.json'),
                                 ('subject.json', 'subject-file.schema.json'),
                                 ('input.json', 'judge-input.schema.json')]}
        for case_id in CASES:
            directory = self.converted / case_id
            for name, validator in validators.items():
                path = directory / name
                if path.exists():
                    self.assertEqual(list(validator.iter_errors(json.loads(path.read_text()))), [],
                                     (case_id, name))
            subject = json.loads((directory / 'subject.json').read_text())
            self.assertEqual(subject['subject_file_version'], '1.5')
            self.assertTrue(all(isinstance(c['changes_remote'], bool)
                                for c in subject['commands']))
            case = json.loads((directory / 'case.json').read_text())
            if case['input']['baseline'] is not None:
                self.validate_baseline(directory / case['input']['baseline'])
        data = json.loads((self.converted / 'case-001/input.json').read_text())
        self.assertEqual(data['claimed_tier'], 'live')
        # QE9: help targets remain live, list targets using --offline are offline.
        discovery = next(r for r in data['required'] if r['dimension'] == 'discoverability')
        evidence = {r['check_id']: r for r in data['evidence']}
        self.assertEqual(evidence[discovery['id']]['tier'], 'live')
        self.assertTrue(all(t['tier'] == 'live' for t in evidence[discovery['id']]['targets']))
        response = next(r for r in data['required'] if r['dimension'] == 'response-correctness')
        self.assertEqual(evidence[response['id']]['tier'], 'offline')
        self.assertTrue(all(t['tier'] == 'offline' for t in evidence[response['id']]['targets']))

    def test_rejected_subject_keeps_its_tested_bytes(self):
        # QS1: version 1.1 cannot hold steering. Completing it to 1.5
        # would repair the very condition this negative case demonstrates.
        destination = self.base / 'preserved'
        self.invoke('--out', destination, 'case-715')
        source = ROOT / 'docs/specs/conformance-collection-1.5/cases/case-715'
        self.assertEqual((destination / 'case-715/subject.json').read_bytes(),
                         (source / 'subject.json').read_bytes())
        case = json.loads((destination / 'case-715/case.json').read_text())
        self.assertEqual(case['expect']['rule'], 'QS1')
        self.assertEqual(case['expect']['exit_code'], 2)
        self.assertEqual(case['invocations'], [])

    def test_preserved_rejections_and_older_compatibility(self):
        preserved = json.loads((ROOT / 'testdata/offline-subject-preserved.json').read_text())
        routes = json.loads((ROOT / 'testdata/offline-case-match.json').read_text())['cases']
        ids = sorted(row['id'] for row in routes
                     if row['route'] == 'real' and row['id'] in preserved)
        self.assertTrue(ids)
        destination = self.base / 'all_preserved'
        self.invoke('--out', destination, *ids)
        for case_id in ids:
            source = ROOT / 'docs/specs/conformance-collection-1.5/cases' / case_id
            original = json.loads((source / 'case.json').read_text())
            converted = json.loads((destination / case_id / 'case.json').read_text())
            name = original['input']['subject_file']
            self.assertEqual((destination / case_id / name).read_bytes(),
                             (source / name).read_bytes(), case_id)
            self.assertEqual(converted['expect']['exit_code'],
                             original['expect']['exit_code'], case_id)
            if 'rule' in original['expect']:
                self.assertEqual(converted['expect']['rule'],
                                 original['expect']['rule'], case_id)
                self.assertEqual(converted['invocations'], [], case_id)
        # QS1/QS2/QL9: these are valid old files, judged with missing new
        # declarations, rather than upgraded files or early rejections.
        for case_id, version in [('case-721', '1.2'), ('case-732', '1.1')]:
            converted = json.loads((destination / case_id / 'case.json').read_text())
            subject = json.loads((destination / case_id / 'subject.json').read_text())
            self.assertEqual(subject['subject_file_version'], version)
            self.assertEqual(converted['kind'], 'judge-checked')
            self.assertEqual(converted['expect']['exit_code'], 4)
            self.assertTrue(converted['expect']['calls'])

    def test_early_mode_refusal_has_no_rule_digests(self):
        destination = self.base / 'early_mode'
        self.invoke('--out', destination, 'case-703')
        case = json.loads((destination / 'case-703/case.json').read_text())
        self.assertEqual(case['expect']['rule'], 'QL1')
        self.assertEqual(case['expect']['report']['refusal'],
                         {'rule': 'QL1', 'cause': 'mode_usage'})
        self.assertIn('rules', case['expect']['report'])
        self.assertIsNone(case['expect']['report']['rules'])
        self.assertEqual(case['invocations'], [])

    def test_rule_digests_are_neutral(self):
        """QE19: the runner fills the digests, so a rule edit changes no case."""
        for path in sorted((CURRENT / 'cases').glob('*/case.json')):
            case = json.loads(path.read_text())
            if case['input']['mode'] == 'offline':
                rules = case['expect']['report']['rules']
                if rules is None:
                    continue
                for name in ('judge', 'conformance', 'steering'):
                    self.assertEqual(rules[name]['digest'], '0' * 64, case['id'])

    def test_reproducible_and_checked_in(self):
        other = self.base / 'repeat'
        self.invoke('--out', other, *CASES)
        for case_id in CASES:
            expected = self.converted / case_id
            actual = other / case_id
            self.assertEqual(sorted(p.name for p in expected.iterdir()),
                             sorted(p.name for p in actual.iterdir()))
            for p in expected.iterdir():
                self.assertEqual(p.read_bytes(), (actual / p.name).read_bytes(), p.name)
        self.check_offline_cases(CURRENT / 'cases')

    def check_offline_cases(self, directory):
        cases = offline_cases(directory)
        self.assertTrue(cases, 'no offline cases checked')
        self.invoke('--check', '--out', directory, *cases)

    def test_new_offline_directory_is_checked(self):
        # This id is outside the original hand-picked sample. Discovery must
        # check it too, and a hand edit to its expectation must be rejected.
        destination = self.base / 'new_case'
        self.invoke('--out', destination, 'case-130')
        self.check_offline_cases(destination)
        path = destination / 'case-130/case.json'
        changed = json.loads(path.read_text())
        changed['expect']['exit_code'] = 70
        path.write_text(json.dumps(changed, indent=2) + '\n')
        with self.assertRaisesRegex(AssertionError,
                                    'case.json differs from fresh conversion'):
            self.check_offline_cases(destination)

    def test_foreign_baselines_keep_their_version_and_schema(self):
        destination = self.base / 'foreign_baselines'
        routes = json.loads((ROOT / 'testdata/offline-case-match.json').read_text())['cases']
        ids = tuple(row['id'] for row in routes if row['route'] == 'real'
                    and row['input']['baseline'] is not None)
        self.invoke('--out', destination, *ids)
        for case_id in ids:
            source = ROOT / 'docs/specs/conformance-collection-1.5/cases' / case_id
            case = json.loads((destination / case_id / 'case.json').read_text())
            name = case['input']['baseline']
            original = (source / name).read_bytes()
            converted = (destination / case_id / name).read_bytes()
            self.assertEqual(converted, original, case_id)
            self.validate_baseline(destination / case_id / name)
            self.assertEqual(case['expect']['rule'], 'QR22', case_id)

    def validate_baseline(self, path):
        baseline = json.loads(path.read_text())
        version = baseline['baseline_version']
        schema_root = (CURRENT if version == '2.0' else
                       ROOT / ('docs/specs/conformance-collection-' + version)) / 'schema'
        resources = [(p.name, Resource.from_contents(json.loads(p.read_text())))
                     for p in schema_root.glob('*.json')]
        validator = Draft202012Validator(
            json.loads((schema_root / 'baseline.schema.json').read_text()),
            registry=Registry().with_resources(resources))
        self.assertEqual(list(validator.iter_errors(baseline)), [], str(path))

    def test_existing_case_never_overwritten(self):
        directory = self.base / 'existing' / 'case-001'
        directory.mkdir(parents=True)
        sentinel = directory / 'case.json'
        sentinel.write_bytes(b'foreign case\n')
        result = self.invoke('--out', directory.parent, 'case-001', succeeds=False)
        self.assertIn('will not overwrite', result.stderr)
        self.assertEqual(sentinel.read_bytes(), b'foreign case\n')
        self.assertEqual(list(directory.iterdir()), [sentinel])

    def test_reason_and_fault_refused(self):
        listing = json.loads((ROOT / 'testdata/offline-case-match.json').read_text())['cases']
        # Positive control: this destination permits a real conversion.
        destination = self.base / 'routes'
        self.invoke('--out', destination, 'case-001')
        for route in ('reason', 'fault'):
            row = next(r for r in listing if r['route'] == route)
            result = self.invoke('--out', destination, row['id'], succeeds=False)
            self.assertIn('route "' + route + '" is not real', result.stderr)
            self.assertFalse((destination / row['id']).exists())

    def test_retired_rejection_and_confinement_cases_have_reasons(self):
        routes = {row['id']: row for row in json.loads(
            (ROOT / 'testdata/offline-case-match.json').read_text())['cases']}
        ids = ['case-' + str(value).zfill(3) for value in
               [80, 81, 82, 83, 84, 85, 86, 87, 97, 98, 814, 947]]
        for case_id in ids:
            self.assertEqual(routes[case_id]['route'], 'reason', case_id)
            rule = 'QS1' if case_id == 'case-947' else 'QH10/QH11'
            self.assertIn(rule, routes[case_id]['reason'], case_id)
            destination = self.base / 'retired'
            result = self.invoke('--out', destination, case_id, succeeds=False)
            self.assertIn('route "reason" is not real', result.stderr)
            self.assertFalse((destination / case_id).exists())

    def test_changed_expectation_detected(self):
        destination = self.base / 'changed'
        self.invoke('--out', destination, 'case-001')
        self.invoke('--check', '--out', destination, 'case-001')
        path = destination / 'case-001/case.json'
        changed = json.loads(path.read_text())
        self.assertEqual(changed['expect']['exit_code'], 0)
        changed['expect']['exit_code'] = 1
        path.write_text(json.dumps(changed, indent=2) + '\n')
        before = path.read_bytes()
        result = self.invoke('--check', '--out', destination, 'case-001', succeeds=False)
        self.assertIn('case.json differs from fresh conversion', result.stderr)
        self.assertEqual(path.read_bytes(), before)

    def test_required_variety(self):
        cases = {i: json.loads((self.converted / i / 'case.json').read_text()) for i in CASES}
        for exit_code in (0, 1, 4):
            self.assertGreaterEqual(sum(c['expect']['exit_code'] == exit_code
                                        for c in cases.values()), 2)
        for i in ('case-072', 'case-055'):
            c = cases[i]
            behaviour = json.loads((ROOT / 'docs/specs/conformance-collection-1.5/behaviour' /
                                    (c['input']['form'] + '.json')).read_text())
            keys = c['expect']['calls']
            self.assertTrue(any(r['key'] in keys and any(
                run['end'].get('by') == 'budget' for run in r['confined'])
                for r in behaviour['invocations']), i)
        for i in ('case-030', 'case-031'):
            preimages = json.loads((self.converted / i / 'preimages.json').read_text())
            self.assertTrue(any(p.get('probe') == 'planted_secret' for p in preimages.values()))
        for i in ('case-781', 'case-893'):
            preimages = json.loads((self.converted / i / 'preimages.json').read_text())
            self.assertTrue(any(p.get('probe') == 'refusal' for p in preimages.values()))
        self.assertEqual(cases['case-172']['expect']['rule'], 'QR22')
        self.assertEqual(cases['case-172']['invocations'], [])
        self.assertEqual(cases['case-143']['input']['request'], 'anchor')
        self.assertEqual(cases['case-177']['kind'], 'derivation-only')
        self.assertEqual(cases['case-177']['invocations'], [])
        self.assertTrue(any('stdin' in k for k in cases['case-910']['expect']['calls']))
        self.assertTrue(any(k['computation'] is not None for k in cases['case-010']['expect']['calls']))
        self.assertTrue(any(k['step'] is not None for k in cases['case-001']['expect']['calls']))
        self.assertEqual(cases['case-023']['input']['form'], 'huge-output')


if __name__ == '__main__':
    unittest.main()
