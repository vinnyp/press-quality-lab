#!/usr/bin/env python3
"""Literal controls for legacy JSON masking witnesses."""
import copy
import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance'
MAKE = runpy.run_path(str(ROOT / 'scripts/make-recordings.py'))
CHECK = runpy.run_path(str(ROOT / 'scripts/check-recordings.py'))


class MaskingRecordingsTest(unittest.TestCase):
    def definition(self):
        d = json.loads((KIT / 'recordings/definitions/known-good-get.json').read_text())
        d['environment'] = {'LIVE_SUBJECT_NUMBER': '12345678'}
        d['switches'] = {'widgets': {'number_echo': '12345678'}}
        return d

    def test_witness_sets_must_be_given(self):
        witnesses = KIT / 'recordings/definitions/legacy-masking-witnesses.json'
        sets = [KIT / 'recordings' / w['set'] for w in json.loads(witnesses.read_text())]
        command = [sys.executable, '-I', '-B', str(ROOT / 'scripts/check-recordings.py'),
                   '--witnesses', str(witnesses)]
        result = subprocess.run(command + list(map(str, sets)), capture_output=True, text=True)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))
        for missing in sets:
            with self.subTest(missing=missing.name):
                result = subprocess.run(command + [str(p) for p in sets if p != missing],
                                        capture_output=True, text=True)
                self.assertEqual((result.returncode, result.stdout, result.stderr),
                                 (1, missing.name + ': witness set was not supplied\n', ''))

    def test_old_text_mask_breaks_number(self):
        files = MAKE['generate'](self.definition())
        row = json.loads(next(data for name, data in files.items() if name.endswith('.jsonl')))
        self.assertEqual(row['response']['body'], '{"pqlmasked00000002":"member","id":"a","longer":9pqlmasked00000002,"number":pqlmasked00000002,"string":"pqlmasked00000002"}\n')
        self.assertEqual(json.loads(files['facts.json'])['recording_version'], '1')

    def test_environment_ordinals_follow_occurrences(self):
        d = self.definition()
        d['environment'] = {'UNUSED': 'unused-synthetic-value', 'NUMBER': '12345678'}
        files = MAKE['generate'](d)
        row = json.loads(next(data for name, data in files.items() if name.endswith('.jsonl')))
        self.assertEqual(row['response']['body'], '{"pqlmasked00000002":"member","id":"a","longer":9pqlmasked00000002,"number":pqlmasked00000002,"string":"pqlmasked00000002"}\n')

    def test_explicit_invocation_keys(self):
        d = self.definition()
        d['invocations'][0]['key'] = {'kind': 'step', 'runbook': 'masking', 'step': 'fetch', 'position': 1, 'words': ['get', 'a'], 'env': []}
        files = MAKE['generate'](d)
        row = json.loads(next(data for name, data in files.items() if name.endswith('.jsonl')))
        self.assertEqual(row['key'], {'kind': 'step', 'runbook': 'masking', 'step': 'fetch', 'position': 1, 'words': ['get', 'a'], 'env': []})

    def test_witness_properties(self):
        # Each property is mutated alone from the same passing witness. The
        # validator reports the complete list, including the exact property.
        source = KIT / 'recordings/definitions/legacy-masking-witnesses.json'
        self.assertTrue(source.is_file(), 'legacy witnesses have not been generated')
        witnesses = json.loads(source.read_text())
        for witness in witnesses:
            with self.subTest(witness=witness['set']):
                path = KIT / 'recordings' / witness['set']
                self.assertEqual(CHECK['check_legacy_witness'](path, witness), [])
                for field, changed in [('spec_version', '9.9'), ('recording_version', '2'), ('body_shape', 'invalid'), ('content_type', 'text/plain'),
                                       ('live_outcome', 'not_observed'), ('replay_outcome', 'not_observed'),
                                       ('guard', not witness['guard']), ('mark', not witness['mark']),
                                       ('dependency', 'absent')]:
                    bad = copy.deepcopy(witness)
                    bad[field] = changed
                    self.assertEqual(CHECK['check_legacy_witness'](path, bad), [field + ' differs'])

    def test_legacy_sets_reproduce_and_validate(self):
        versions = set()
        definitions = sorted((KIT / 'recordings/definitions/masking').glob('*.json'))
        self.assertEqual(len(definitions), 10)
        for definition in definitions:
            d = json.loads(definition.read_text())
            files = MAKE['generate'](d)
            versions.add(json.loads(files['facts.json'])['spec_version'])
            source = KIT / 'recordings' / definition.stem
            self.assertEqual(files, {str(p.relative_to(source)): p.read_bytes()
                                     for p in source.rglob('*') if p.is_file()})
            self.assertEqual(CHECK['check'](source), [])
        self.assertEqual(versions, {'1.2', '1.3', '1.4'})

    def test_dependency_edges(self):
        witnesses = json.loads((KIT / 'recordings/definitions/legacy-masking-witnesses.json').read_text())
        for witness in witnesses:
            with self.subTest(dependency=witness['dependency']):
                path = KIT / 'recordings' / witness['set']
                self.assertEqual(CHECK['check_legacy_witness'](path, witness), [])
                bad = copy.deepcopy(witness)
                edge = 'earlier' if witness['dependency'] == 'tool_exception' else witness['dependency']
                bad['check'][edge] = []
                self.assertEqual(CHECK['check_legacy_witness'](path, bad), ['source is not a dependency'])

    def test_planted_recording_faults(self):
        witnesses = json.loads((KIT / 'recordings/definitions/legacy-masking-witnesses.json').read_text())
        witness = next(w for w in witnesses if w['set'] == 'legacy-guarded-red')
        source = KIT / 'recordings' / witness['set']
        original = {str(p.relative_to(source)): p.read_bytes()
                    for p in source.rglob('*') if p.is_file()}
        for field in ('body', 'media', 'outcome', 'dependency'):
            with self.subTest(field=field), tempfile.TemporaryDirectory() as tmp:
                path = Path(tmp) / 'renamed'
                MAKE['write_set'](original, path)
                self.assertEqual(CHECK['check_legacy_witness'](path, witness), [])
                exchange = next((path / 'exchanges').glob('*.jsonl'))
                row = json.loads(exchange.read_text())
                changed_witness = copy.deepcopy(witness)
                if field == 'body':
                    row['response']['body'] = '{"value":"pqlmasked00000002"}\n'
                    expected = ['body_shape differs', 'guard differs', 'mark differs']
                elif field == 'media':
                    row['response']['headers'] = [['Content-Type', 'text/plain']]
                    expected = ['content_type differs', 'guard differs', 'mark differs']
                elif field == 'outcome':
                    outcomes = json.loads((path / 'outcomes.json').read_text())
                    outcomes['outcomes'][0].update(outcome='not_held', failure_kind='predicate')
                    (path / 'outcomes.json').write_text(json.dumps(outcomes))
                    expected = ['live_outcome differs']
                else:
                    changed_witness['check']['judged'] = []
                    expected = ['source is not a dependency']
                exchange.write_text(json.dumps(row) + '\n')
                self.assertEqual(CHECK['check_legacy_witness'](path, changed_witness), expected)


if __name__ == '__main__':
    unittest.main()
