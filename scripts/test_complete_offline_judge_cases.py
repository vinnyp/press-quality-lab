"""Controls for completing only the sealed judge-output oracle."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location(
    'complete_offline_judge_cases', Path(__file__).with_name('complete-offline-judge-cases.py'))
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class CompletionTests(unittest.TestCase):
    def case(self, mode='offline'):
        return {'id': 'case_renamed', 'kind': 'judge-checked',
                'input': {'mode': mode, 'scope': ['conformance']},
                'expect': {'judge_output': {'rulebook_version': '1.0', 'exit_code': 0}},
                'baseline': {'rulebook_version': '1.0'}}

    def test_version_and_baseline(self):
        original = self.case()
        wanted = copy.deepcopy(original)
        wanted['expect']['judge_output']['rulebook_version'] = '1.1'
        self.assertEqual(MODULE.complete(original), wanted)
        self.assertEqual(original, self.case())

    def test_output_baseline(self):
        original = self.case()
        original['baseline'] = {'entries': [
            {'check_id': 'fresh', 'rulebook_version': '1.0'},
            {'check_id': 'carried', 'rulebook_version': '1.0'}]}
        original['expect']['judge_output']['anchor'] = {'baseline': original['baseline']}
        original['expect']['judge_output']['checks'] = [
            {'id': 'fresh', 'result': 'held_crediting'},
            {'id': 'carried', 'result': 'out_of_scope'}]
        wanted = copy.deepcopy(original)
        wanted['expect']['judge_output']['anchor']['baseline'] = copy.deepcopy(original['baseline'])
        wanted['expect']['judge_output']['anchor']['baseline']['entries'][0]['rulebook_version'] = '1.1'
        wanted['expect']['judge_output']['rulebook_version'] = '1.1'
        self.assertEqual(MODULE.complete(original), wanted)
        self.assertEqual(original['baseline']['entries'][0]['rulebook_version'], '1.0')

    def test_other_modes(self):
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                original = self.case(mode)
                self.assertEqual(MODULE.complete(original), original)

    def fixture(self, root):
        source = root / 'cases'
        directory = source / 'case_renamed'
        directory.mkdir(parents=True)
        case = self.case()
        (directory / 'case.json').write_text(json.dumps(case))
        (directory / 'input.json').write_bytes(b'{"baseline":{"rulebook_version":"1.0"}}\n')
        listing = {'cases': [{'id': case['id'], 'differences': [
            {'member': '/outcome', 'rules': ['QP21']}]}]}
        inventory = root / 'differences.json'
        inventory.write_text(json.dumps(listing))
        return source, directory, listing, inventory

    def test_input_bytes_and_sealed_source(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            source, directory, _, inventory = self.fixture(root)
            before = {p.name: p.read_bytes() for p in directory.iterdir()}
            destination = root / 'completed'
            MODULE.stage(source, destination, inventory)
            self.assertEqual({p.name: p.read_bytes() for p in directory.iterdir()}, before)
            self.assertEqual((destination / directory.name / 'input.json').read_bytes(), before['input.json'])
            staged = json.loads((destination / directory.name / 'case.json').read_text())
            self.assertEqual(staged['expect']['judge_output']['rulebook_version'], '1.1')

    def test_inventory_guards(self):
        for fault in ('live', 'steering', 'no_rule', 'unknown_id'):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                source, directory, listing, inventory = self.fixture(root)
                # Every negative starts with a successful control.
                MODULE.stage(source, root / 'control', inventory)
                case = json.loads((directory / 'case.json').read_text())
                if fault == 'live':
                    case['input']['mode'] = 'live'
                elif fault == 'steering':
                    case['input']['scope'].append('steering')
                elif fault == 'no_rule':
                    listing['cases'][0]['differences'][0]['rules'] = []
                else:
                    listing['cases'][0]['id'] = 'missing_case'
                (directory / 'case.json').write_text(json.dumps(case))
                inventory.write_text(json.dumps(listing))
                with self.assertRaises((ValueError, FileNotFoundError)):
                    MODULE.stage(source, root / 'refused', inventory)
                self.assertFalse((root / 'refused').exists())


if __name__ == '__main__':
    unittest.main()
