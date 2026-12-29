"""Controls for rejection witnesses and their single-field repairs."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location('invalid_examples', Path(__file__).with_name('check-invalid-examples.py'))
CHECK = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(CHECK)


class InvalidExampleControls(unittest.TestCase):
    def test_both_sides_and_inventory_are_required(self):
        with tempfile.TemporaryDirectory(prefix='pql-invalid-controls-') as temporary:
            root = Path(temporary)
            (root / 'schema').mkdir()
            (root / 'examples/invalid').mkdir(parents=True)
            schema = root / 'schema/record.schema.json'
            schema.write_text(json.dumps({'$schema': 'https://json-schema.org/draft/2020-12/schema',
                                          'type': 'object', 'required': ['count'],
                                          'properties': {'count': {'type': 'integer', 'minimum': 1}}}))
            example = root / 'examples/invalid/record-QE25-01.json'
            example.write_text('{"count":0}')
            repairs = {example.name: {'path': ['count'], 'delete': False, 'value': 1}}
            self.assertEqual(CHECK.check(root, repairs), 1)
            example.write_text('{"count":1}')
            with self.assertRaisesRegex(ValueError, 'negative witness is accepted'):
                CHECK.check(root, repairs)
            example.write_text('{"count":0}')
            repairs[example.name]['value'] = -1
            with self.assertRaisesRegex(ValueError, 'repair still fails'):
                CHECK.check(root, repairs)
            repairs[example.name]['value'] = 0
            with self.assertRaisesRegex(ValueError, 'changed nothing'):
                CHECK.check(root, repairs)
            with self.assertRaisesRegex(ValueError, 'inventory differs'):
                CHECK.check(root, {})
            repairs[example.name]['path'] = []
            with self.assertRaisesRegex(ValueError, 'select one field'):
                CHECK.check(root, repairs)

    def test_boolean_to_integer_is_a_real_field_repair(self):
        with tempfile.TemporaryDirectory(prefix='pql-invalid-types-') as temporary:
            root = Path(temporary)
            (root / 'schema').mkdir()
            (root / 'examples/invalid').mkdir(parents=True)
            (root / 'schema/record.schema.json').write_text(json.dumps({
                '$schema': 'https://json-schema.org/draft/2020-12/schema',
                'type': 'object', 'required': ['count'],
                'properties': {'count': {'type': 'integer', 'minimum': 1}}}))
            (root / 'examples/invalid/record-QE25-01.json').write_text('{"count":true}')
            repairs = {'record-QE25-01.json': {'path': ['count'], 'delete': False, 'value': 1}}
            self.assertEqual(CHECK.check(root, repairs), 1)


if __name__ == '__main__':
    unittest.main()
