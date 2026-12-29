"""A regenerated difference must retain its actual per-member review."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location(
    'offline_differences', Path(__file__).with_name('generate-offline-differences.py'))
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class DifferenceReviewTests(unittest.TestCase):
    def fixture(self, directory):
        change = {'member': '/exit_code', 'old': 4, 'new': 1,
                  'old_present': True, 'new_present': True}
        path = directory / 'case-001.differences.json'
        path.write_text(json.dumps([change]))
        annotated = dict(change, rules=['QO5'])
        review = {'cases': [{'id': 'case-001', 'explanation': 'Recorded signal is a crash.',
                             'differences': [annotated]}]}
        self.assertEqual(MODULE.generate(directory, review), review)
        return path, change, review

    def test_reviewed_values(self):
        for fault in ('old', 'new', 'old_present', 'new_present', 'member'):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temporary:
                directory = Path(temporary)
                path, change, review = self.fixture(directory)
                change[fault] = '/another' if fault == 'member' else (
                    False if fault.endswith('present') else 7)
                path.write_text(json.dumps([change]))
                with self.assertRaises((ValueError, KeyError)):
                    MODULE.generate(directory, review)

    def test_json_types(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            path, change, review = self.fixture(directory)
            change['new'] = True  # Python equality alone equates this with 1.
            path.write_text(json.dumps([change]))
            with self.assertRaisesRegex(ValueError, 'unreviewed value change'):
                MODULE.generate(directory, review)

    def test_missing_required_cause(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            _, _, review = self.fixture(directory)
            required = {'member': '/causes/check', 'old': None,
                        'new': 'remote_effect_unstated', 'old_present': False,
                        'new_present': True, 'rules': ['QO8']}
            review['cases'][0]['differences'].insert(0, required)
            self.assertEqual(MODULE.generate(directory, review), review)

    def test_wrong_required_cause(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            path, change, review = self.fixture(directory)
            required = {'member': '/causes/check', 'old': None,
                        'new': 'remote_effect_unstated', 'old_present': False,
                        'new_present': True, 'rules': ['QO8']}
            review['cases'][0]['differences'].insert(0, required)
            observed = {key: value for key, value in required.items() if key != 'rules'}
            observed['new'] = 'ordinary_run_failed'
            path.write_text(json.dumps([observed, change]))
            with self.assertRaisesRegex(ValueError, 'unreviewed value change'):
                MODULE.generate(directory, review)

    def test_stale_and_unreviewed_cases(self):
        for fault in ('passed', 'missing', 'added', 'rule'):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temporary:
                directory = Path(temporary)
                path, change, review = self.fixture(directory)
                if fault == 'passed':
                    path.write_text('[]')
                elif fault == 'missing':
                    path.unlink()
                elif fault == 'added':
                    (directory / 'case-002.differences.json').write_text(json.dumps([change]))
                else:
                    review = copy.deepcopy(review)
                    review['cases'][0]['differences'][0]['rules'] = []
                with self.assertRaises((ValueError, KeyError)):
                    MODULE.generate(directory, review)


if __name__ == '__main__':
    unittest.main()
