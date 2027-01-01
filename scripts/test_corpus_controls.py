"""Fixture controls for pending growth and the independent export count."""
import importlib.util
import contextlib
import io
import json
import os
import shutil
import sys
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


growth = load('growth', 'check-rule-growth.py')
validation = load('validation', 'validate-corpus-records.py')
case_ids = load('case_ids_control', 'check-case-ids.py')
CoverageTests = load('coverage_controls', 'test_live_coverage.py').CoverageTests
ROOT = Path(__file__).resolve().parents[1]


class CorpusControls(unittest.TestCase):
    def testCaseIdsModes(self):
        kit = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
        with tempfile.TemporaryDirectory(prefix='pql-id-modes-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            for name in ('subjects', 'recordings'):
                (root / name).symlink_to(kit / name, target_is_directory=True)
            shutil.copytree(kit / 'cases/case-001', cases / 'synthetic-offline')
            sample = next(p.parent for p in sorted((kit / 'cases').glob('*/case.json'))
                          if (lambda c: c['kind'] == 'judge-checked' and c['input'].get('mode') == 'live')(json.loads(p.read_text())))
            for mode in ('live', 'replay'):
                folder = cases / ('synthetic-' + mode)
                shutil.copytree(sample, folder)
                path = folder / 'case.json'
                case = json.loads(path.read_text())
                case['id'] = 'synthetic-' + mode
                case['input']['mode'] = mode
                path.write_text(json.dumps(case))
            output = io.StringIO()
            with contextlib.redirect_stdout(output):
                case_ids.check(cases)
            self.assertEqual(output.getvalue(), '3 judge-checked cases cross-checked; 41 offline evidence rows compared\n')
            preimage_path = cases / 'synthetic-live/preimages.json'
            original = preimage_path.read_bytes()
            preimages = json.loads(original)
            preimages['synthetic-extra'] = {}
            preimage_path.write_text(json.dumps(preimages))
            with self.assertRaisesRegex(ValueError, '^synthetic-live: preimage keys differ from required$'):
                case_ids.check(cases)
            preimage_path.write_bytes(original)
            path = cases / 'synthetic-live/input.json'
            record = json.loads(path.read_text())
            record['evidence'].append(record['evidence'][0])
            path.write_text(json.dumps(record))
            with self.assertRaisesRegex(ValueError, '^evidence check ids must pair one-to-one with required and exist in preimages$'):
                case_ids.check(cases)

    def testPromptEvidencePairing(self):
        record = {'required': [{'id': 'plain-check', 'kind': 'plain'},
                               {'id': 'prompt-check', 'kind': 'prompt'}],
                  'evidence': [{'check_id': 'plain-check'}]}
        preimages = {'plain-check': {}, 'prompt-check': {}}
        case_ids.check_pairing(record, preimages)
        for evidence in ([], [{'check_id': 'plain-check'}, {'check_id': 'prompt-check'}]):
            with self.subTest(evidence=evidence):
                with self.assertRaisesRegex(ValueError,
                        '^evidence check ids must pair one-to-one with required and exist in preimages$'):
                    case_ids.check_pairing(dict(record, evidence=evidence), preimages)

    def testPromptCaseUnderAnotherName(self):
        kit = ROOT / Path(__file__).with_name('current-kitpath.txt').read_text().strip()
        with tempfile.TemporaryDirectory(prefix='pql-prompt-case-') as temporary:
            cases = Path(temporary) / 'cases'
            shutil.copytree(kit / 'cases/case-718', cases / 'synthetic-prompt')
            path = cases / 'synthetic-prompt/case.json'
            case = json.loads(path.read_text())
            case['id'] = 'synthetic-prompt'
            path.write_text(json.dumps(case))
            output = io.StringIO()
            with contextlib.redirect_stdout(output):
                with self.assertRaisesRegex(ValueError, '^no offline evidence rows compared$'):
                    case_ids.check(cases)
            self.assertEqual(output.getvalue(), '')

    def test_growth(self):
        for base, current, expected in [
            ('case-001\ncase-002\n', 'case-002\ncase-001\n', []),
            ('case-001\ncase-002\n', 'case-001\n', []),
            ('case-001\n', 'case-001\ncase-002\n', ['pending case added: case-002']),
            ('case-001\n', 'case-002\n', ['pending case added: case-002']),
            ('case-001\n', None, ['pending case list removed']),
            (None, 'case-001\n', []),
            (None, None, ['pending case list removed']),
        ]:
            with self.subTest(base=base, current=current):
                self.assertEqual(growth.compare_pending(base, current), expected)

    def test_missing_ci_base(self):
        for event, key in [('pull_request', 'RULE_PR_BASE'), ('push', 'RULE_PUSH_BEFORE')]:
            for value in ['', '000000']:
                with patch.dict(os.environ, {'CI': 'true', 'RULE_EVENT': event, key: value}, clear=True):
                    with self.assertRaisesRegex(ValueError, '^CI base commit missing$'):
                        growth.resolve_base()
        with patch.dict(os.environ, {'CI': 'true', 'RULE_EVENT': 'pull_request', 'RULE_PR_BASE': 'missing'}, clear=True):
            with patch.object(growth, 'git', side_effect=ValueError('missing commit')):
                with self.assertRaisesRegex(ValueError, '^missing commit$'):
                    growth.resolve_base()

    def test_live_replay_count(self):
        with tempfile.TemporaryDirectory(prefix='pql-live-count-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            cases.mkdir()
            for number, mode in enumerate(('live', 'replay'), 1):
                name = f'case-{number:03}'
                directory = cases / name
                directory.mkdir()
                (directory / 'case.json').write_text(json.dumps({
                    'id': name, 'kind': 'judge-checked',
                    'input': {'mode': mode, 'verifier': None}}))
            pending = root / 'pending.txt'
            pending.write_text('')
            self.assertEqual(validation.expected_cases(cases, pending),
                             {'case-001', 'case-002'})

    def test_independent_count(self):
        with tempfile.TemporaryDirectory(prefix='pql-count-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            cases.mkdir()
            for name, kind, verifier in [('case-001', 'judge-checked', 'scripted'),
                                         ('case-002', 'derivation-only', 'scripted'),
                                         ('case-003', 'judge-checked', 'real')]:
                directory = cases / name
                directory.mkdir()
                (directory / 'case.json').write_text(json.dumps(
                    {'id': name, 'kind': kind, 'input': {'mode': 'offline' if verifier == 'real' else 'live', 'verifier': verifier}}))
            pending = root / 'pending.txt'
            pending.write_text('')
            self.assertEqual(validation.expected_cases(cases, pending), {'case-001'})
            copies = root / 'copies'
            copies.mkdir()
            # Counting must fail before schema files or validators are consulted.
            with patch.dict('sys.modules', {'jsonschema': object()}):
                with self.assertRaisesRegex(ValueError, "^export file set differs: missing=\\['case-001.record.json'\\] extra=\\[\\]$"):
                    validation.validate(root, cases, pending, copies)
            pending.write_text('  # comment\n\n  case-001  \n')
            (copies / 'extra.txt').write_text('extra')
            with self.assertRaises(ValueError) as caught:
                validation.validate(root, cases, pending, copies)
            self.assertEqual(str(caught.exception),
                             "export file set differs: missing=[] extra=['extra.txt']")
            (copies / 'extra.txt').unlink()
            self.assertEqual(validation.expected_cases(cases, pending), set())
            with self.assertRaisesRegex(ValueError, '^empty corpus part$'):
                validation.validate(root, cases, pending, copies)
            pending.write_text('case-999\n')
            with self.assertRaisesRegex(ValueError, '^unknown pending cases$'):
                validation.expected_cases(cases, pending)


class SplitExportTests(unittest.TestCase):
    def test_current_export_keeps_only_offline_cases(self):
        exporter = load('split_export', 'collection-export.py')
        current = ROOT / Path(__file__).with_name('current-kitpath.txt').read_text().strip()
        offline = current
        expected = {json.loads(p.read_text())['id'] for p in (offline / 'cases').glob('*/case.json')
                    if json.loads(p.read_text())['input'].get('mode') == 'offline'}
        self.assertEqual(len(expected), 315)
        with tempfile.TemporaryDirectory(prefix='pql-split-export-') as temporary:
            root = Path(temporary)
            arguments = ['collection-export.py', '--kit', str(current), '--cases', str(current / 'cases')]
            with patch.object(sys, 'argv', arguments + ['--out', str(root / 'out'), '--map', str(root / 'map.json')]):
                self.assertEqual(exporter.main(), 0)
            mapping = json.loads((root / 'map.json').read_text())
            self.assertEqual({entry['id'] for entry in mapping['cases'].values()}, expected)
            self.assertEqual(len(list((root / 'out/cases').iterdir())), 315)
            self.assertTrue((root / 'out/spec/isolation.md').is_file())
            self.assertFalse((root / 'out/spec/confinement.md').exists())
            output = io.StringIO()
            with patch.object(sys, 'argv', arguments + ['--check', str(root / 'out')]), contextlib.redirect_stdout(output):
                result = exporter.main()
            self.assertEqual(result, 0, output.getvalue())
            self.assertEqual(output.getvalue(), '')
            recording = next(path for path in (root / 'out/behaviour').glob('*.json')
                             if any(run['run']['end']['kind'] == 'could_not_start'
                                    for run in json.loads(path.read_text())['invocations']))
            value = json.loads(recording.read_text())
            value['oracle'] = 'could_not_start'
            recording.write_text(json.dumps(value))
            output = io.StringIO()
            with patch.object(sys, 'argv', arguments + ['--check', str(root / 'out')]), contextlib.redirect_stdout(output):
                result = exporter.main()
            self.assertEqual(result, 1)
            self.assertIn('result word in JSON: could_not_start', output.getvalue())



if __name__ == '__main__':
    unittest.main()
