"""Planted-defect controls for U11's baseline and recording preservation check."""
import copy
import importlib.util
import json
from pathlib import Path
import shutil
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location('baseline_switch', Path(__file__).with_name('check-baseline-switch.py'))
SWITCH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SWITCH)


class FormatSwitchControls(unittest.TestCase):
    def test_unsupported_facts_version_stays_invalid(self):
        before = {'part': 'facts', 'spec_version': '1.1', 'recording_version': '1'}
        self.assertEqual(SWITCH.upgrade(before),
                         {'part': 'facts', 'spec_version': '1.1', 'recording_version': '2'})

    def test_preservation(self):
        repository = Path(__file__).resolve().parents[1]
        with tempfile.TemporaryDirectory(prefix='pql-format-switch-') as temporary:
            root = Path(temporary)
            for folder in ('conformance', 'conformance-collection-1.5'):
                target = root / 'docs/specs' / folder
                (target / 'schema').mkdir(parents=True)
                for name in ('baseline.schema.json', 'recording-set.schema.json'):
                    shutil.copyfile(repository / 'docs/specs' / folder / 'schema' / name,
                                    target / 'schema' / name)
            for category in ('examples', 'cases/case-001'):
                for folder in ('conformance', 'conformance-collection-1.5'):
                    (root / 'docs/specs' / folder / category).mkdir(parents=True)
                before = {'baseline_version': '1.5', 'spec_version': '1.5', 'lane': 'offline',
                          'baseline': {'entries': [{'check_id': 'stable'}]}, 'standings': {}}
                sealed = root / 'docs/specs/conformance-collection-1.5' / category / 'baseline.json'
                current = root / 'docs/specs/conformance' / category / 'baseline.json'
                sealed.write_text(json.dumps(before))
                current.write_text(json.dumps(SWITCH.upgrade(before)))
            for folder in ('conformance', 'conformance-collection-1.5'):
                (root / 'docs/specs' / folder / 'cases/case-001/case.json').write_text(
                    json.dumps({'input': {'mode': 'live'}}))
            added = root / 'docs/specs/conformance/cases/case-999/case.json'
            added.parent.mkdir(parents=True)
            added.write_text(json.dumps({'input': {'mode': 'offline'}}))
            self.assertEqual(SWITCH.check(root), 2)
            added.write_text(json.dumps({'input': {'mode': 'live'}}))
            with self.assertRaisesRegex(ValueError, 'no sealed predecessor'):
                SWITCH.check(root)
            added.write_text(json.dumps({'input': {'mode': 'offline'}}))
            for category in ('examples', 'cases/case-001'):
                current = root / 'docs/specs/conformance' / category / 'baseline.json'
                good = json.loads(current.read_text())
                changed = copy.deepcopy(good)
                changed['baseline']['entries'][0]['check_id'] = 'changed'
                current.write_text(json.dumps(changed))
                with self.assertRaisesRegex(ValueError, 'changed beyond'):
                    SWITCH.check(root)
                current.write_text(json.dumps(good))
            current = root / 'docs/specs/conformance/cases/case-001/baseline.json'
            good = current.read_text()
            changed = json.loads(good)
            changed['baseline']['entries'][0]['check_id'] = 'offline-conversion'
            current.write_text(json.dumps(changed))
            for folder in ('conformance', 'conformance-collection-1.5'):
                (root / 'docs/specs' / folder / 'cases/case-001/case.json').write_text(
                    json.dumps({'input': {'mode': 'offline'}}))
            self.assertEqual(SWITCH.check(root), 1)
            for folder in ('conformance', 'conformance-collection-1.5'):
                (root / 'docs/specs' / folder / 'cases/case-001/case.json').write_text(
                    json.dumps({'input': {'mode': 'live'}}))
            with self.assertRaisesRegex(ValueError, 'changed beyond'):
                SWITCH.check(root)
            current.write_text(good)
            schema = root / 'docs/specs/conformance/schema/recording-set.schema.json'
            changed = json.loads(schema.read_text())
            changed['$defs']['exchange']['properties']['position']['maximum'] = 1
            schema.write_text(json.dumps(changed))
            with self.assertRaisesRegex(ValueError, 'changed beyond'):
                SWITCH.check(root)


if __name__ == '__main__':
    unittest.main()
