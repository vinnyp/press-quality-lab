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


class ConverterTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix='offline-converter-')
        cls.base = Path(cls.scratch.name)
        cls.binary = cls.base / 'convert'
        subprocess.run(['go', 'build', '-tags', 'scripted', '-o', str(cls.binary),
                        './scripts/offlineconvert'], cwd=ROOT, check=True)
        cls.converted = cls.base / 'converted'
        cls.invoke('--out', cls.converted, *CASES)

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
                                 ('input.json', 'judge-input.schema.json'),
                                 ('baseline.json', 'baseline.schema.json')]}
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

    def test_unavailable_member_names_case_and_member(self):
        # This real-route negative subject must keep its old version to test QS1.
        # A converter promising version 1.5 cannot silently repair that input.
        destination = self.base / 'unsupported'
        result = self.invoke('--out', destination, 'case-715', succeeds=False)
        self.assertIn('case-715: subject_file_version cannot be converted', result.stderr)
        self.assertFalse((destination / 'case-715').exists())

    def test_rule_digests_are_neutral(self):
        """QE19: the runner fills the digests, so a rule edit changes no case."""
        for path in sorted((CURRENT / 'cases').glob('*/case.json')):
            case = json.loads(path.read_text())
            if case['input']['mode'] == 'offline':
                rules = case['expect']['report']['rules']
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
        self.invoke('--check', '--out', CURRENT / 'cases', *CASES)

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
