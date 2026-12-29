"""Shard ownership controls over the active conformance corpus."""
import importlib.util
import json
import re
from pathlib import Path
import shutil
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location(
    'corpus_records', Path(__file__).with_name('validate-corpus-records.py'))
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)
ROOT = Path(__file__).resolve().parent.parent
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
CASES = KIT / 'cases'
OFFLINE_CASES = ROOT / Path(__file__).with_name('offline-kitpath.txt').read_text().strip() / 'cases'
PENDING = ROOT / 'internal/corpusrunner/pending.txt'
DIFFERENCES = ROOT / 'testdata/offline-legacy-differences.json'


class CorpusShardTests(unittest.TestCase):
    def test_partition(self):
        whole = module.expected_cases(CASES, PENDING, offline_cases=OFFLINE_CASES, offline_differences=DIFFERENCES)
        first, second, rest = [module.expected_cases(CASES, PENDING, shard, offline_cases=OFFLINE_CASES, offline_differences=DIFFERENCES)
                               for shard in ('live-a', 'live-b', 'rest')]
        self.assertTrue(first and second and rest)
        self.assertEqual(first & second, set())
        self.assertEqual(first & rest, set())
        self.assertEqual(second & rest, set())
        self.assertEqual(first | second | rest, whole)
        live_count = len(first | second)
        for shard in (first, second):
            self.assertLessEqual(len(shard), live_count * 0.60)

    def test_run_patterns_agree_with_validator(self):
        text = (ROOT / 'check.sh').read_text()
        patterns = []
        for part, shard in (('corpus-1', 'live-a'), ('corpus-2', 'live-b')):
            line, = [line for line in text.splitlines()
                     if line.strip().startswith(part + ')')]
            pattern = re.search(r"selection=\(-run '([^']+)'\)", line).group(1)
            parent, subtest = pattern.split('/')
            self.assertEqual(parent, '^TestLiveReplayCorpus$')
            patterns.append((re.compile(subtest),
                             module.expected_cases(CASES, PENDING, shard, offline_cases=OFFLINE_CASES, offline_differences=DIFFERENCES)))
        expected = module.expected_cases(CASES, PENDING, offline_cases=OFFLINE_CASES, offline_differences=DIFFERENCES)
        checked = 0
        for path in sorted(CASES.glob('*/case.json')):
            case = json.loads(path.read_text())
            data = case['input']
            if data.get('mode') not in ('live', 'replay'):
                continue
            if (data.get('live') or {}).get('recording') == 'twin':
                continue
            name = case['id']
            matches = [bool(pattern.fullmatch(name.replace('-', '_')))
                       for pattern, _ in patterns]
            self.assertEqual(sum(matches), 1, name)
            for matched, (_, selected) in zip(matches, patterns):
                self.assertEqual(matched and name in expected, name in selected, name)
            checked += 1
        self.assertGreater(checked, 0)

    def test_accepted_old_version_exports_a_record(self):
        whole = module.expected_cases(CASES, PENDING, offline_cases=OFFLINE_CASES,
                                      offline_differences=DIFFERENCES)
        rest = module.expected_cases(CASES, PENDING, 'rest', offline_cases=OFFLINE_CASES,
                                     offline_differences=DIFFERENCES)
        self.assertIn('case-947', whole)
        self.assertIn('case-947', rest)

    def test_inventory_guards(self):
        with tempfile.TemporaryDirectory(prefix='pql-difference-count-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            directory = cases / 'case-12345'
            directory.mkdir(parents=True)
            original = {'id': directory.name, 'kind': 'derivation-only',
                        'input': {'mode': 'offline', 'scope': ['conformance'], 'verifier': 'scripted'}}
            (directory / 'case.json').write_text(json.dumps(original))
            pending = root / 'pending.txt'
            pending.write_text('')
            inventory = root / 'differences.json'
            entry = {'id': directory.name, 'differences': [
                {'member': '/record_present', 'new_present': True, 'new': True, 'rules': ['QS1']}]}
            listing = {'cases': [entry]}
            inventory.write_text(json.dumps(listing))
            self.assertEqual(module.expected_cases(cases, pending, offline_differences=inventory),
                             {directory.name})
            for fault, message in [('missing', 'unknown offline difference case: missing_case'),
                                   ('rule', 'offline difference entry has no rule: case-12345'),
                                   ('live', 'non-offline case in difference inventory: case-12345'),
                                   ('steering', 'non-offline case in difference inventory: case-12345'),
                                   ('duplicate', 'duplicate offline difference case: case-12345')]:
                with self.subTest(fault=fault):
                    case = json.loads(json.dumps(original))
                    value = json.loads(json.dumps(listing))
                    if fault == 'missing':
                        value['cases'][0]['id'] = 'missing_case'
                    elif fault == 'rule':
                        value['cases'][0]['differences'][0]['rules'] = []
                    elif fault == 'live':
                        case['input']['mode'] = 'live'
                    elif fault == 'steering':
                        case['input']['scope'] = ['steering']
                    else:
                        value['cases'].append(value['cases'][0])
                    (directory / 'case.json').write_text(json.dumps(case))
                    inventory.write_text(json.dumps(value))
                    with self.assertRaisesRegex(ValueError, '^' + re.escape(message) + '$'):
                        module.expected_cases(cases, pending, offline_differences=inventory)

    def test_real_twin_follows_owner(self):
        first = module.expected_cases(CASES, PENDING, 'live-a', offline_cases=OFFLINE_CASES, offline_differences=DIFFERENCES)
        self.assertIn('case-182', first)
        self.assertIn('case-183', first)

    def test_twin_owner_errors(self):
        with tempfile.TemporaryDirectory(prefix='pql-corpus-shards-') as temp:
            cases = Path(temp) / 'cases'
            shutil.copytree(CASES, cases)
            self.assertIn('case-183', module.expected_cases(cases, PENDING, 'live-a'))
            path = cases / 'case-182/case.json'
            original = json.loads(path.read_text())
            case = json.loads(path.read_text())
            del case['input']['live']['replay_twin']
            path.write_text(json.dumps(case))
            with self.assertRaisesRegex(ValueError, '^twin must have exactly one live owner: case-183$'):
                module.expected_cases(cases, PENDING, 'live-a')
            path.write_text(json.dumps(original))
            self.assertIn('case-183', module.expected_cases(cases, PENDING, 'live-a'))
            original['id'] = 'case-9999'
            (cases / 'case-9999').mkdir()
            (cases / 'case-9999/case.json').write_text(json.dumps(original))
            with self.assertRaisesRegex(ValueError, '^twin must have exactly one live owner: case-183$'):
                module.expected_cases(cases, PENDING, 'live-a')


if __name__ == '__main__':
    unittest.main()
