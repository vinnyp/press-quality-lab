"""Shard ownership controls over the active conformance corpus."""
import importlib.util
import json
from pathlib import Path
import shutil
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location(
    'corpus_records', Path(__file__).with_name('validate-corpus-records.py'))
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)
ROOT = Path(__file__).resolve().parent.parent
CASES = ROOT / 'docs/specs/conformance-collection-1.3/cases'
PENDING = ROOT / 'internal/corpusrunner/pending.txt'


class CorpusShardTests(unittest.TestCase):
    def test_partition(self):
        whole = module.expected_cases(CASES, PENDING)
        even, odd, rest = [module.expected_cases(CASES, PENDING, shard)
                           for shard in ('live-even', 'live-odd', 'rest')]
        self.assertTrue(even and odd and rest)
        self.assertEqual(even & odd, set())
        self.assertEqual(even & rest, set())
        self.assertEqual(odd & rest, set())
        self.assertEqual(even | odd | rest, whole)

    def test_real_twin_follows_owner(self):
        even = module.expected_cases(CASES, PENDING, 'live-even')
        self.assertIn('case-182', even)
        self.assertIn('case-183', even)

    def test_twin_owner_errors(self):
        with tempfile.TemporaryDirectory(prefix='pql-corpus-shards-') as temp:
            cases = Path(temp) / 'cases'
            shutil.copytree(CASES, cases)
            self.assertIn('case-183', module.expected_cases(cases, PENDING, 'live-even'))
            path = cases / 'case-182/case.json'
            original = json.loads(path.read_text())
            case = json.loads(path.read_text())
            del case['input']['live']['replay_twin']
            path.write_text(json.dumps(case))
            with self.assertRaisesRegex(ValueError, '^twin must have exactly one live owner: case-183$'):
                module.expected_cases(cases, PENDING, 'live-even')
            path.write_text(json.dumps(original))
            self.assertIn('case-183', module.expected_cases(cases, PENDING, 'live-even'))
            original['id'] = 'case-999'
            (cases / 'case-999').mkdir()
            (cases / 'case-999/case.json').write_text(json.dumps(original))
            with self.assertRaisesRegex(ValueError, '^twin must have exactly one live owner: case-183$'):
                module.expected_cases(cases, PENDING, 'live-even')


if __name__ == '__main__':
    unittest.main()
