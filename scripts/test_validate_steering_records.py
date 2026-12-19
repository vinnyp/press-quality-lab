"""Independent count, schema, and pending controls for steering exports.

Run with PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0
python -I -B scripts/test_validate_steering_records.py from the repository root.
"""
import importlib.util
import json
from pathlib import Path
import tempfile
import shutil
import unittest

SPEC = importlib.util.spec_from_file_location(
    'steering_records', Path(__file__).with_name('validate-steering-records.py'))
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)


class SteeringRecordsTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='pql-steering-records-')
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.kit = self.root / 'kit'
        self.copies = self.root / 'copies'
        self.copies.mkdir()
        self.pending = self.root / 'pending.txt'
        self.pending.write_text('')
        self.case('case-001', 6)
        self.directory = self.copies / 'case-001' / '1'
        (self.directory / 'store').mkdir(parents=True)
        (self.directory / 'observed.json').write_text(json.dumps(
            {'plan': None, 'report': None}))
        schema = self.kit / 'schema'
        schema.mkdir()
        (schema / 'frozen-list.schema.json').write_text(json.dumps({
            '$schema': 'https://json-schema.org/draft/2020-12/schema',
            '$id': 'frozen-list.schema.json', 'type': 'object',
            'required': ['digest'], 'properties': {'digest': {'const': 'synthetic'}}}))
        (schema / 'record-steering.schema.json').write_text(json.dumps({
            '$schema': 'https://json-schema.org/draft/2020-12/schema',
            '$id': 'record-steering.schema.json', 'type': 'object',
            'required': ['steering_version'],
            'properties': {'steering_version': {'const': '1.0'}}}))
        self.frozen = self.directory / 'store' / 'frozen.json'
        self.frozen.write_text('{"digest":"synthetic"}')

    def case(self, name, phase):
        directory = self.kit / 'cases' / name
        directory.mkdir(parents=True)
        (directory / 'case.json').write_text(json.dumps({
            'id': name, 'phase': phase,
            'steps': [{'expect': {'record_steering': None}}]}))

    def validate(self):
        module.validate(self.kit, self.pending, self.copies)

    def test_valid_copy_and_schema_mismatch(self):
        self.validate()
        self.frozen.write_text('{"digest":"changed"}')
        with self.assertRaisesRegex(ValueError, "case-001 step 1: 'synthetic' was expected"):
            self.validate()

    def test_missing_case(self):
        self.case('case-003', 6)
        copied = self.copies / 'case-003'
        shutil.copytree(self.copies / 'case-001', copied)
        self.validate()
        copied.rename(self.root / 'held-case')
        with self.assertRaisesRegex(ValueError, 'missing=.*case-003'):
            self.validate()

    def test_phase_seven_only_inventory(self):
        self.validate()
        path = self.kit / 'cases' / 'case-001' / 'case.json'
        case = json.loads(path.read_text())
        case['phase'] = 7
        path.write_text(json.dumps(case))
        self.validate()

    def test_phase_seven_pending(self):
        for name in ('case-238', 'case-239', 'case-241', 'case-243', 'case-244'):
            self.case(name, 7)
        self.pending.write_text(''.join(
            name + ' special subject needed\n'
            for name in ('case-238', 'case-239', 'case-241', 'case-243', 'case-244')))
        self.validate()

    def test_pending_schema_failure(self):
        self.case('case-238', 7)
        copied = self.copies / 'case-238'
        shutil.copytree(self.copies / 'case-001', copied)
        self.validate()
        (copied / '1' / 'store' / 'frozen.json').write_text('{"digest":"changed"}')
        with self.assertRaisesRegex(ValueError, "case-238 step 1: 'synthetic' was expected"):
            self.validate()
        self.pending.write_text('case-238 special subject needed\n')
        self.validate()

    def test_phase_seven_missing_step(self):
        self.case('case-002', 7)
        copied = self.copies / 'case-002'
        shutil.copytree(self.copies / 'case-001', copied)
        self.validate()
        (copied / '1').rename(self.root / 'held-live-step')
        with self.assertRaisesRegex(ValueError, 'step copies differ: case-002'):
            self.validate()

    def test_extra_step(self):
        self.validate()
        shutil.copytree(self.directory, self.directory.parent / '2')
        with self.assertRaisesRegex(ValueError, 'step copies differ: case-001'):
            self.validate()

    def test_missing_step(self):
        path = self.kit / 'cases' / 'case-001' / 'case.json'
        case = json.loads(path.read_text())
        case['steps'].append({'expect': {'record_steering': None}})
        path.write_text(json.dumps(case))
        second = self.directory.parent / '2'
        shutil.copytree(self.directory, second)
        self.validate()
        second.rename(self.root / 'held-step')
        with self.assertRaisesRegex(ValueError, 'step copies differ: case-001'):
            self.validate()

    def test_pending_outside_special_cases(self):
        self.case('case-002', 7)
        shutil.copytree(self.copies / 'case-001', self.copies / 'case-002')
        self.validate()
        self.pending.write_text('case-002 special subject needed\n')
        with self.assertRaisesRegex(ValueError, 'invalid pending cases: case-002'):
            self.validate()

    def test_phase_six_pending(self):
        self.case('case-238', 7)
        self.pending.write_text('case-238 special subject needed\n')
        self.validate()
        path = self.kit / 'cases' / 'case-238' / 'case.json'
        case = json.loads(path.read_text())
        case['phase'] = 6
        path.write_text(json.dumps(case))
        with self.assertRaisesRegex(ValueError, 'invalid pending cases: case-238'):
            self.validate()

    def test_unknown_pending(self):
        self.validate()
        self.pending.write_text('case-238 special subject needed\n')
        with self.assertRaisesRegex(ValueError, 'invalid pending cases: case-238'):
            self.validate()

    def test_unknown_phase(self):
        self.validate()
        self.case('case-003', 8)
        with self.assertRaisesRegex(ValueError, 'unknown phase: case-003'):
            self.validate()

    def test_empty_inventory(self):
        self.validate()
        (self.kit / 'cases').rename(self.root / 'held-cases')
        with self.assertRaisesRegex(ValueError, 'no cases found'):
            self.validate()

    def test_missing_record(self):
        path = self.kit / 'cases' / 'case-001' / 'case.json'
        case = json.loads(path.read_text())
        case['steps'][0]['expect']['record_steering'] = {'steering_version': '1.0'}
        path.write_text(json.dumps(case))
        record = self.directory / 'record.json'
        record.write_text('{"steering":{"steering_version":"1.0"},"judge_rejected":false}')
        self.validate()
        record.unlink()
        with self.assertRaisesRegex(ValueError, 'record presence differs'):
            self.validate()

    def test_unknown_store_file(self):
        self.validate()
        (self.directory / 'store' / 'foreign.json').write_text('{"digest":"synthetic"}')
        with self.assertRaisesRegex(ValueError, 'unknown store file:'):
            self.validate()


if __name__ == '__main__':
    unittest.main()
