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
PENDING = ROOT / 'internal/corpusrunner/pending.txt'


class CorpusShardTests(unittest.TestCase):
    def test_partition(self):
        whole = module.expected_cases(CASES, PENDING)
        first, second, third, rest = [module.expected_cases(CASES, PENDING, shard)
                                    for shard in ('live-a', 'live-b', 'live-c', 'rest')]
        self.assertTrue(first and second and third)
        self.assertEqual(rest, set())
        steering = ROOT / Path(__file__).with_name("steering-kitpath.txt").read_text().strip()
        self.assertTrue(list((steering / "cases").glob("*/case.json")))
        self.assertEqual(first & second, set())
        self.assertEqual(first & rest, set())
        self.assertEqual(second & rest, set())
        self.assertEqual(first | second | third | rest, whole)
        self.assertFalse(third & (first | second | rest))
        live_count = len(first | second | third)
        for shard in (first, second, third):
            self.assertLessEqual(len(shard), live_count * 0.60)

    def test_run_patterns_agree_with_validator(self):
        text = (ROOT / 'check.sh').read_text()
        patterns = []
        for part, shard in (('corpus-1', 'live-a'), ('corpus-2', 'live-b'), ('corpus-4', 'live-c')):
            line, = [line for line in text.splitlines()
                     if line.strip().startswith(part + ')')]
            pattern = re.search(r"selection=\(-run '([^']+)'\)", line).group(1)
            self.assertIn('shard=(--shard ' + shard + ')', line)
            parent, subtest = pattern.split('/')
            self.assertEqual(parent, '^TestLiveReplayCorpus$')
            patterns.append((re.compile(subtest),
                             module.expected_cases(CASES, PENDING, shard)))
        expected = module.expected_cases(CASES, PENDING)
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

    def test_each_shard_rejects_missing_and_extra_exports(self):
        for shard in ('live-a', 'live-b', 'live-c'):
            with self.subTest(shard=shard), tempfile.TemporaryDirectory(prefix='pql-export-parts-') as temporary:
                copies = Path(temporary)
                expected = module.expected_cases(CASES, PENDING, shard)
                self.assertTrue(expected)
                for name in expected:
                    (copies / (name + '.record.json')).write_text('{}')
                missing = copies / (sorted(expected)[0] + '.record.json')
                missing.unlink()
                with self.assertRaisesRegex(ValueError, 'export file set differs: missing='):
                    module.validate(KIT, CASES, PENDING, copies, shard)
                missing.write_text('{}')
                (copies / 'extra.record.json').write_text('{}')
                with self.assertRaisesRegex(ValueError, "extra=\\['extra.record.json'\\]"):
                    module.validate(KIT, CASES, PENDING, copies, shard)

    def test_offline_cases_are_owned_by_real_runner(self):
        whole = module.expected_cases(CASES, PENDING)
        self.assertNotIn('case-001', whole)
        self.assertTrue((CASES / 'case-001/case.json').is_file())

    def test_empty_part_fails(self):
        with tempfile.TemporaryDirectory(prefix='pql-empty-corpus-') as temporary:
            root = Path(temporary)
            (root / 'cases').mkdir()
            (root / 'pending').write_text('')
            (root / 'copies').mkdir()
            with self.assertRaisesRegex(ValueError, '^empty corpus part$'):
                module.validate(root, root / 'cases', root / 'pending', root / 'copies')

    def test_real_twin_follows_owner(self):
        first = module.expected_cases(CASES, PENDING, 'live-a')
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
