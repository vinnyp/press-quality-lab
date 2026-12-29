#!/usr/bin/env python3
"""Small witnesses for exact known deltas and unexplained recorder differences."""
import contextlib
import copy
import io
from pathlib import Path
import runpy
import unittest
from unittest.mock import patch

PATH = Path(__file__).with_name('compare_recordings.py')
C = runpy.run_path(str(PATH))


class ComparisonTest(unittest.TestCase):
    def setUp(self):
        self.before = {'end': {'kind': 'exit', 'code': 0, 'budget': False},
                       'stdout': {'bytes': 2, 'sha256': 'before', 'cut': False, 'head': 'a\n', 'kept': 'YQo='},
                       'stderr': {'bytes': 0, 'sha256': 'empty', 'cut': False, 'head': '', 'kept': ''},
                       'home_changes': {'changes': []}}
        self.key = {'words': ['list']}
        self.delta = {'case': 'case-001', 'key': self.key, 'field': 'stdout.sha256',
                      'expected': {'all': 'after'}, 'mechanism': 'program-change', 'reason': 'synthetic output changed'}

    def compare(self, after, deltas=()):
        return C['compare']('case-001', self.key, self.before, after, deltas)

    def test_exact_replacement_and_unknown_difference(self):
        self.assertEqual(self.compare(copy.deepcopy(self.before)), ([], []))
        after = copy.deepcopy(self.before)
        after['stdout']['sha256'] = 'after'
        self.assertEqual(self.compare(after)[0], ['case-001 stdout.sha256: unexplained difference'])
        problems, messages = self.compare(after, [self.delta])
        self.assertEqual(problems, [])
        self.assertEqual(messages, ['case-001 stdout.sha256: program-change: synthetic output changed'])
        after['stdout']['sha256'] = 'wrong'
        self.assertEqual(self.compare(after, [self.delta])[0],
                         ['case-001 stdout.sha256: differs from the stated replacement'])
        self.assertEqual(self.compare(self.before, [self.delta])[0],
                         ['case-001 stdout.sha256: differs from the stated replacement'])
        stale = dict(self.delta, expected={'all': 'before'})
        self.assertEqual(self.compare(self.before, [stale])[0],
                         ['case-001 stdout.sha256: stated difference is stale'])

    def test_home_changes_are_sets_but_not_ignored(self):
        a, b = {'path': 'a', 'kind': 'file'}, {'path': 'b', 'kind': 'link'}
        self.before['home_changes']['changes'] = [a, b]
        after = copy.deepcopy(self.before)
        after['home_changes']['changes'] = [b, a]
        self.assertEqual(self.compare(after), ([], []))
        after['home_changes']['changes'] = [a]
        self.assertEqual(self.compare(after)[0], ['case-001 home_changes.changes: unexplained difference'])

    def test_old_missing_bytes_and_known_stream_digest(self):
        after = copy.deepcopy(self.before)
        self.before['stdout']['kept'] = None
        self.assertEqual(self.compare(after), ([], [
            'case-001 stdout.kept: old recording omitted kept bytes; count, digest, cut and head compared']))
        self.before['stdout']['kept'] = 'YQo='
        after['stdout'].update(sha256='after', head='b\n', kept='Ygo=')
        problems, messages = self.compare(after, [self.delta])
        self.assertEqual(problems, [])
        self.assertEqual(len(messages), 3)
        self.assertIn('synthetic output changed', messages[-1])
        after['stdout']['bytes'] = 3
        self.assertEqual(self.compare(after, [self.delta])[0], ['case-001 stdout.bytes: unexplained difference'])

    def test_source_mutants(self):
        source = PATH.read_text()
        rows = [
            ('elif actual != expected:', 'elif False:', 'test_exact_replacement_and_unknown_difference'),
            ('if actual != replacement:', 'if False:', 'test_exact_replacement_and_unknown_difference'),
            ('elif actual == expected:', 'elif False:', 'test_exact_replacement_and_unknown_difference'),
            ('actual = sorted(actual or [], key=identity)', 'actual = []', 'test_home_changes_are_sets_but_not_ignored'),
            ("if member == 'kept' and expected is None:", 'if False:', 'test_old_missing_bytes_and_known_stream_digest'),
            ('if known:', 'if False:', 'test_old_missing_bytes_and_known_stream_digest'),
        ]
        for old, new, witness in rows:
            self.assertIn(old, source)
            namespace = {'__file__': str(PATH), '__name__': 'comparison_mutant'}
            exec(compile(source.replace(old, new), '<comparison-mutant>', 'exec'), namespace)
            result = unittest.TestResult()
            with patch.dict(globals(), C=namespace), contextlib.redirect_stdout(io.StringIO()):
                ComparisonTest(witness).run(result)
            self.assertTrue(result.failures or result.errors, old)


if __name__ == '__main__':
    unittest.main()
