"""Controls for judgment-only case assembly, with a real sealed judge."""
import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


def module(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / (name + '.py'))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


builder = module('build-live-case')
coverage = module('live-coverage')


class BuilderTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.scratch = tempfile.TemporaryDirectory(prefix='pql-builder-tests-')
        cls.binary = Path(cls.scratch.name) / 'pql'
        subprocess.run(['go', 'build', '-o', str(cls.binary), './cmd/pql'], cwd=ROOT, check=True)

    @classmethod
    def tearDownClass(cls):
        cls.scratch.cleanup()

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='pql-builder-case-')
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.spec = builder.ids.load(builder.SPECS / 'cli-known-good.json')

    def build(self, spec=None):
        path = self.root / 'proof.json'
        builder.write(path, self.spec if spec is None else spec)
        return builder.build_specs([path], binary=self.binary, destination=self.root / 'cases',
            mapping_file=self.root / 'ids.json', cases_md=self.root / 'CASES.md')

    def snapshot(self):
        return {p.relative_to(self.root).as_posix(): p.read_bytes() for p in self.root.rglob('*') if p.is_file()}

    def test_rebuild_identical(self):
        cases = self.build()
        self.assertEqual([c['id'] for c in cases], ['case-001', 'case-002'])
        before = self.snapshot()
        self.build()
        self.assertEqual(before, self.snapshot())

    def test_missing_selector(self):
        self.build()  # every negative has a successful control
        del self.spec['outcomes']['bare:bare' if 'bare:bare' in self.spec['outcomes'] else 'bare']
        with self.assertRaisesRegex(ValueError, 'selector mismatch: missing='):
            self.build()

    def test_undecided_selector(self):
        self.build()
        self.spec['outcomes']['discovery'] = '?'
        with self.assertRaisesRegex(ValueError, 'undecided outcome: discovery'):
            self.build()

    def test_unknown_selector(self):
        self.build()
        self.spec['outcomes']['foreign/check'] = 'held'
        with self.assertRaisesRegex(ValueError, 'selector mismatch:.*extra='):
            self.build()

    def test_wrong_named(self):
        # First show a valid one-red case, then alter only its selector.
        self.spec['outcomes']['discovery'] = {'not_held': 'predicate'}
        self.spec['named'] = 'discovery'
        self.build()
        self.spec['named'] = 'exit_codes/list'
        with self.assertRaisesRegex(ValueError, 'named must select the one red check'):
            self.build()

    def test_unknown_covers(self):
        self.build()
        self.spec['covers'].append('family:imaginary:null')
        with self.assertRaises(builder.required.jsonschema.ValidationError) as caught:
            self.build()
        self.assertEqual(list(caught.exception.absolute_path), [len(self.spec['covers']) - 1])

    def test_replay_twin(self):
        live, twin = self.build()
        self.assertEqual(live['input']['live']['replay_twin'], twin['id'])
        self.assertEqual(twin['input']['mode'], 'replay')
        self.assertEqual(twin['input']['live']['approval'], 'not_needed')
        self.assertEqual(twin['input']['live']['recording'], 'twin')
        self.assertIsNone(twin['input']['live']['plan'])
        data = builder.ids.load(self.root / 'cases' / twin['id'] / 'input.json')
        self.assertEqual(data['claimed_tier'], 'live')
        self.assertTrue(data['evidence'])
        for evidence in data['evidence']:
            self.assertEqual(evidence['tier'], 'replay')
            self.assertTrue(all(t['tier'] == 'replay' for t in evidence['targets']))

    def test_refusal_has_no_twin(self):
        self.build()
        # A fresh output tree proves the published file set, not only the return value.
        with tempfile.TemporaryDirectory(prefix='pql-refused-case-') as tmp:
            previous = self.root
            self.root = Path(tmp)
            self.spec.update(approval='reused', refusal={'rule': 'QL27', 'cause': 'nonce_consumed'})
            cases = self.build()
            self.assertEqual(len(cases), 1)
            self.assertIsNone(cases[0]['input']['live']['replay_twin'])
            self.assertEqual(cases[0]['kind'], 'derivation-only')
            self.assertEqual(sorted(p.name for p in (self.root / 'cases/case-001').iterdir()), ['case.json', 'plan.json', 'subject.json'])
            self.assertEqual(sorted(p.name for p in (self.root / 'cases').iterdir()), ['case-001'])
            self.root = previous

    def test_ends_early_has_record_and_no_twin(self):
        live, twin = self.build()
        # Keep the first decision, then interrupt before every remaining check.
        self.spec['ends_early'] = True
        self.spec['observed']['complete'] = False
        decided = 'discovery'
        self.spec['outcomes'] = {
            selector: value if selector == decided else
            {'not_observed': 'harness_fault', 'cause': 'relay_fault'}
            for selector, value in self.spec['outcomes'].items()}
        cases = self.build()
        self.assertEqual(len(cases), 1)
        case = cases[0]
        self.assertEqual(case['kind'], 'judge-checked')
        self.assertEqual(case['expect']['exit_code'], 70)
        self.assertEqual(case['expect']['judge_output']['outcome'], 'verdict')
        self.assertEqual(case['expect']['judge_exit_code'], case['expect']['judge_output']['exit_code'])
        self.assertNotEqual(case['expect']['judge_exit_code'], 70)
        self.assertIsNone(case['input']['live']['replay_twin'])
        self.assertFalse((self.root / 'cases' / twin['id']).exists())
        directory = self.root / 'cases' / live['id']
        self.assertEqual(sorted(p.name for p in directory.iterdir()),
                         ['case.json', 'input.json', 'plan.json', 'preimages.json', 'subject.json'])
        document = builder.ids.load(directory / 'input.json')
        builder.validate(document, 'judge-input.schema.json')
        _, rows = builder.enumerate_spec(self.spec)
        first = next(r['id'] for r in rows if r['selector'] == decided)
        self.assertEqual(len(document['evidence']), len(self.spec['outcomes']))
        for evidence in document['evidence']:
            self.assertEqual(evidence['outcome'], 'held' if evidence['check_id'] == first else 'not_observed')
            if evidence['check_id'] != first:
                self.assertEqual(evidence['reason'], 'harness_fault')
        self.assertEqual(case['live_expect']['causes'],
                         [{'check_id': r['id'], 'cause': 'relay_fault'} for r in rows if r['id'] != first])
        summary = case['expect']['report']['live']['summary']
        self.assertFalse(summary['complete'])
        self.assertEqual(summary['cost_report']['total_calls'],
                         sum(r['calls'] for r in self.spec['observed']['calls']))
        self.assertEqual(summary['exchanges'], self.spec['observed']['exchanges'])

    def test_judge_exit_code_only_when_ended_early(self):
        for case in self.build():
            self.assertNotIn('judge_exit_code', case['expect'])
            self.assertNotEqual(case['expect']['exit_code'], 70)

    def test_refusal_rebuild_removes_previous_twin(self):
        live, twin = self.build()
        self.spec.update(approval='reused', refusal={'rule': 'QL27', 'cause': 'nonce_consumed'})
        self.assertEqual(len(self.build()), 1)
        self.assertFalse((self.root / 'cases' / twin['id']).exists())
        self.assertEqual(sorted(p.name for p in (self.root / 'cases' / live['id']).iterdir()),
                         ['case.json', 'plan.json', 'subject.json'])

    def test_foreign_files_are_preserved(self):
        _, twin = self.build()
        foreign = self.root / 'cases' / twin['id'] / 'foreign.txt'
        foreign.write_bytes(b'foreign data')
        self.spec.update(approval='reused', refusal={'rule': 'QL27', 'cause': 'nonce_consumed'})
        with self.assertRaisesRegex(ValueError, 'foreign file in generated case'):
            self.build()
        self.assertEqual(foreign.read_bytes(), b'foreign data')
        self.assertTrue((foreign.parent / 'case.json').exists())

    def test_observed_calls_include_enumeration(self):
        self.spec['observed']['calls'] = [
            {'target': {'words': ['list']}, 'calls': 1},
            {'target': {'engine': 'enumeration'}, 'calls': 2},
            {'target': {'engine': 'identity_check'}, 'calls': 1}]
        live, _ = self.build()
        self.assertEqual(live['live_expect']['observed_calls'],
                         3)
        self.assertEqual(live['expect']['report']['live']['summary']['cost_report']['total_calls'],
                         sum(r['calls'] for r in self.spec['observed']['calls']))

    def test_summary_reads_judge_results(self):
        self.spec['outcomes']['byte_bound/list']['target_size'] = 0
        live, _ = self.build()
        # Judge C3 makes this unobserved, despite the supplied held observation.
        family = next(r for r in live['expect']['report']['live']['summary']['families'] if r['family'] == 'byte_bound')
        self.assertEqual(family, {'family': 'byte_bound', 'judged': 4, 'not_measured': 1})
        self.assertEqual(live['expect']['report']['live']['summary']['behaviours'],
            [{'behaviour': 'sync', 'qualifying': 5, 'judged': 5},
             {'behaviour': 'auth_and_errors', 'qualifying': 3, 'judged': 3}])

    def test_judge_input_schema(self):
        for profile in ('cli', 'mcp'):
            self.spec = builder.ids.load(builder.SPECS / (profile + '-known-good.json'))
            cases = self.build()
            for case in cases:
                document = builder.ids.load(self.root / 'cases' / case['id'] / 'input.json')
                builder.validate(document, 'judge-input.schema.json')
                self.assertEqual(document['claimed_tier'], 'live')
                self.assertTrue(document['evidence'])
                self.assertTrue(all(e['outcome'] == 'held' for e in document['evidence']))

    def test_required_size(self):
        self.build()
        del self.spec['outcomes']['byte_bound/list']['target_size']
        with self.assertRaisesRegex(ValueError, 'QE8 requires target_size: byte_bound/list'):
            self.build()

    def test_scaffold_never_defaults_outcomes(self):
        spec = builder.scaffold('mcp')
        self.assertEqual(len(spec['outcomes']), 67)
        self.assertEqual(set(spec['outcomes'].values()), {'?'})

    def test_patch_operations(self):
        doc = {'array': [1, 2], 'object': {'a/b': 3}}
        operations = [dict(op='test', path='/array/0', value=1), dict(op='add', path='/array/1', value=4),
            dict(op='copy', path='/copy', **{'from': '/object/a~1b'}),
            dict(op='move', path='/array/-', **{'from': '/array/0'}), dict(op='replace', path='/copy', value=5),
            dict(op='remove', path='/object/a~1b')]
        self.assertEqual(builder.patch(doc, operations), {'array': [4, 2, 1], 'object': {}, 'copy': 5})
        self.assertEqual(doc, {'array': [1, 2], 'object': {'a/b': 3}})

    def test_coverage_branches(self):
        kit = self.root / 'kit'
        builder.write(kit / 'schema/case.schema.json', {'properties': {'covers': {'items': {'pattern': '^(?:family:bare:null|cause:remote_failed)$'}}}})
        (kit / 'live-and-replay.md').write_text('- **QL1. One**\n- **QL2. Two**\n- **QL3. Three**\n')
        (kit / 'CASES.md').write_text('## Not expressible as a case\nQL3\n## Live and replay limits\n')
        builder.write(kit / 'cases/case-001/case.json', {'covers': ['family:bare:null', 'cause:remote_failed'], 'rules': ['QL1', 'QL2']})
        specs = self.root / 'specs'
        builder.write(specs / 'one.json', {'plan_item': list(coverage.PLAN_ITEMS)})
        self.assertEqual(coverage.uncovered(kit, specs), {'covers': [], 'rules': [], 'plan_items': []})
        case_path = kit / 'cases/case-001/case.json'
        for field, value, expected in [('covers', ['family:bare:null'], {'covers': ['cause:remote_failed'], 'rules': [], 'plan_items': []}),
                                        ('rules', ['QL1'], {'covers': [], 'rules': ['QL2'], 'plan_items': []})]:
            case = {'covers': ['family:bare:null', 'cause:remote_failed'], 'rules': ['QL1', 'QL2']}
            case[field] = value
            builder.write(case_path, case)
            self.assertEqual(coverage.uncovered(kit, specs), expected)
        builder.write(case_path, {'covers': ['family:bare:null', 'cause:remote_failed'], 'rules': ['QL1', 'QL2']})
        builder.write(specs / 'one.json', {'plan_item': list(coverage.PLAN_ITEMS[1:])})
        self.assertEqual(coverage.uncovered(kit, specs), {'covers': [], 'rules': [], 'plan_items': [coverage.PLAN_ITEMS[0]]})


if __name__ == '__main__':
    unittest.main()
