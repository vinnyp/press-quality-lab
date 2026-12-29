"""KTD15 schema controls use the sealed kit's examples, never engine output."""
import contextlib
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest

import jsonschema

spec = importlib.util.spec_from_file_location(
    'validation', Path(__file__).with_name('validate-corpus-records.py'))
validation = importlib.util.module_from_spec(spec)
spec.loader.exec_module(validation)
KIT = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())


class CaseIdPattern(unittest.TestCase):
    """Case ids run from case-001 to case-999 and from case-1000 to case-9999, never with a zero in front."""

    def test_four_digit_ids(self):
        schema = json.loads((KIT / 'schema/case.schema.json').read_text())
        found = []

        def walk(node):
            if isinstance(node, dict):
                if str(node.get('pattern', '')).startswith('^case-'):
                    found.append(node['pattern'])
                for value in node.values():
                    walk(value)
            elif isinstance(node, list):
                for value in node:
                    walk(value)
        walk(schema)
        self.assertEqual(len(found), 4)
        for pattern in found:
            for valid in ('case-001', 'case-999', 'case-1000', 'case-1099', 'case-9999'):
                self.assertRegex(valid, pattern)
            for invalid in ('case-0999', 'case-0000', 'case-10000', 'case-99', 'case-'):
                self.assertNotRegex(invalid, pattern)


class SchemaControls(unittest.TestCase):
    def test_schema_examples(self):
        for name, record, baseline, error, message in [
            ('missing_standing', 'record-101.json', None, jsonschema.ValidationError, None),
            ('missing_standings', 'record-101.json', 'baseline-01.json', jsonschema.ValidationError, None),
            ('swapped_standings', 'record-101.json', 'baseline-01.json', jsonschema.ValidationError, None),
            ('invalid_record', 'record-101.json', None, jsonschema.ValidationError, None),
            ('missing_mode', 'record-101.json', None, jsonschema.ValidationError, None),
            ('missing_live', 'record-101.json', None, jsonschema.ValidationError, None),
            ('missing_lane', 'record-101.json', 'baseline-01.json', jsonschema.ValidationError, None),
            ('missing_live_preimages', 'record-101.json', 'baseline-01.json', jsonschema.ValidationError, None),
            ('valid_record', 'record-101.json', None, None, 'corpus exports: 1 records and 0 baselines validated'),
            ('valid_baseline', 'record-101.json', 'baseline-01.json', None, 'corpus exports: 1 records and 1 baselines validated'),
            ('rejected_record', 'record-101.json', None, ValueError, 'corpus record was judge rejected: case-001'),
            ('invalid_baseline', 'record-101.json', 'invalid/baseline-QE2-01.json', jsonschema.ValidationError, None),
        ]:
            with self.subTest(name=name), tempfile.TemporaryDirectory(prefix='pql-schema-') as temporary:
                root = Path(temporary)
                cases = root / 'cases'
                case = cases / 'case-001'
                case.mkdir(parents=True)
                (case / 'case.json').write_text(json.dumps({
                    'id': 'case-001', 'kind': 'judge-checked', 'input': {'mode': 'live'}}))
                pending = root / 'pending.txt'
                pending.write_text('')
                copies = root / 'copies'
                copies.mkdir()
                (copies / 'case-001.record.json').write_bytes((KIT / 'examples' / record).read_bytes())
                if name == 'rejected_record':
                    path = copies / 'case-001.record.json'
                    document = json.loads(path.read_text())
                    document.update(judge_rejected=True,
                                    judge_output=json.loads((KIT / 'examples/record-02.json').read_text())['judge_output'],
                                    exit_code=70)
                    path.write_text(json.dumps(document))
                if name == 'invalid_record':
                    path = copies / 'case-001.record.json'
                    document = json.loads(path.read_text())
                    del document['record_version']
                    path.write_text(json.dumps(document))
                if baseline:
                    (copies / 'case-001.baseline.json').write_bytes((KIT / 'examples' / baseline).read_bytes())
                if name in ('missing_mode', 'missing_live', 'missing_lane', 'missing_live_preimages'):
                    field = name.removeprefix('missing_')
                    suffix = 'record' if field in ('mode', 'live') else 'baseline'
                    path = copies / ('case-001.' + suffix + '.json')
                    document = json.loads(path.read_text())
                    del document[field]
                    path.write_text(json.dumps(document))
                if name in ('missing_standing', 'missing_standings'):
                    path = copies / ('case-001.record.json' if name == 'missing_standing' else 'case-001.baseline.json')
                    document = json.loads(path.read_text())
                    del document['standing' if name == 'missing_standing' else 'standings']
                    path.write_text(json.dumps(document))
                if name == 'swapped_standings':
                    path = copies / 'case-001.baseline.json'
                    document = json.loads(path.read_text())
                    value = document['standings'].pop(next(iter(document['standings'])))
                    document['standings']['f' * 64] = value
                    path.write_text(json.dumps(document))
                self.assertEqual(validation.expected_cases(cases, pending), {'case-001'})
                if error:
                    with self.assertRaises(error) as caught:
                        validation.validate(KIT, cases, pending, copies)
                    if message:
                        self.assertEqual(str(caught.exception), message)
                else:
                    output = io.StringIO()
                    with contextlib.redirect_stdout(output):
                        validation.validate(KIT, cases, pending, copies)
                    self.assertEqual(output.getvalue(), message + '\n')


class EngineSchemaControls(unittest.TestCase):
    def test_engine_exports(self):
        # KTD15: missing, extra, and schema-invalid exports each fail independently.
        spec = importlib.util.spec_from_file_location(
            'engine_validation', Path(__file__).with_name('validate-engine-baselines.py'))
        engine = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(engine)
        names = (
            'TestPR17Anchor_2026-11-29T12_00_00Z.json',
            'TestPR17Anchor_2026-11-29T12_00_01Z.json',
            'TestPR17AE19_KnownDefect.json',
            'TestPR17AE19_Accept.json',
            'TestPR17AE31.json',
            'TestPR17AE33Lifecycle.json',
            'TestPR17OutsideScopeList.json',
            'TestPR17AnchorFaultOutput_Cleanup.json',
        )
        rows = [('none', None), ('extra', None)]
        rows += [(fault, name) for fault in ('missing', 'invalid') for name in names]
        for fault, target in rows:
            with self.subTest(fault=fault, target=target), tempfile.TemporaryDirectory(prefix='pql-engine-schema-') as temporary:
                copies = Path(temporary)
                for name in names:
                    document = json.loads((KIT / 'examples/baseline-01.json').read_text())
                    if fault == 'invalid' and name == target:
                        document['baseline_version'] = 'wrong'
                    if fault != 'missing' or name != target:
                        (copies / name).write_text(json.dumps(document))
                if fault == 'extra':
                    (copies / 'extra.json').write_text(json.dumps(document))
                if fault in ('missing', 'extra'):
                    with self.assertRaisesRegex(ValueError, 'engine baseline export set differs'):
                        engine.validate(KIT, copies)
                elif fault == 'invalid':
                    with self.assertRaises(jsonschema.ValidationError):
                        engine.validate(KIT, copies)
                else:
                    with contextlib.redirect_stdout(io.StringIO()) as output:
                        engine.validate(KIT, copies)
                    self.assertEqual(output.getvalue(), 'engine exports: 8 baselines validated\n')

    def test_single_baseline(self):
        # KTD15, QE19: the macOS path validates the published bytes, with an invalid twin.
        spec = importlib.util.spec_from_file_location(
            'single_engine_validation', Path(__file__).with_name('validate-engine-baselines.py'))
        engine = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(engine)
        with tempfile.TemporaryDirectory(prefix='pql-single-baseline-') as temporary:
            baseline = Path(temporary) / 'baseline.json'
            baseline.write_bytes((KIT / 'examples/baseline-01.json').read_bytes())
            engine.validate_one(KIT, baseline)
            document = json.loads(baseline.read_bytes())
            document['created_at'] = 7
            baseline.write_text(json.dumps(document))
            with self.assertRaises(jsonschema.ValidationError):
                engine.validate_one(KIT, baseline)

    def test_current_offline_baseline_omits_standings(self):
        spec = importlib.util.spec_from_file_location('offline_engine_validation', Path(__file__).with_name('validate-engine-baselines.py'))
        engine = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(engine)
        with tempfile.TemporaryDirectory(prefix='pql-offline-baseline-') as temporary:
            path = Path(temporary) / 'baseline.json'
            document = json.loads((KIT / 'examples/baseline-20-offline.json').read_text())
            self.assertNotIn('standings', document)
            path.write_text(json.dumps(document))
            engine.validate_one(KIT, path)
            document['standings'] = {}
            path.write_text(json.dumps(document))
            with self.assertRaises(jsonschema.ValidationError):
                engine.validate_one(KIT, path)

    def test_standing_key_set(self):
        spec = importlib.util.spec_from_file_location('key_set_validation', Path(__file__).with_name('validate-engine-baselines.py'))
        engine = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(engine)
        with tempfile.TemporaryDirectory(prefix='pql-standing-keys-') as temporary:
            baseline = Path(temporary) / 'baseline.json'
            original = json.loads((KIT / 'examples/baseline-01.json').read_bytes())
            baseline.write_text(json.dumps(original))
            engine.validate_one(KIT, baseline)
            for mutation in ('missing', 'extra', 'swapped'):
                with self.subTest(mutation=mutation):
                    document = json.loads(json.dumps(original))
                    keys = document['standings']
                    if mutation != 'extra':
                        keys.pop(next(iter(keys)))
                    if mutation != 'missing':
                        keys['f' * 64] = 'made_under_1_0'
                    baseline.write_text(json.dumps(document))
                    with self.assertRaisesRegex(jsonschema.ValidationError, 'QR5 standings key set differs'):
                        engine.validate_one(KIT, baseline)


if __name__ == '__main__':
    unittest.main()
