"""QT6 live/replay twin comparison controls."""
import importlib.util
import contextlib
import io
import json
import sys
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ROOT = Path(__file__).resolve().parents[1]
outcomes = load('twins_control', 'check-case-twins.py')


class TwinTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='pql-twins-')
        self.addCleanup(self.tmp.cleanup)
        self.cases = Path(self.tmp.name) / 'cases'
        self.specs = Path(self.tmp.name) / 'specs'
        self.specs.mkdir()
        kit = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip() + '/cases')
        for old, new in [('case-182', 'renamed-live'), ('case-183', 'renamed-replay')]:
            directory = self.cases / new
            directory.mkdir(parents=True)
            for name in ('case.json', 'input.json', 'preimages.json', 'subject.json'):
                data = json.loads((kit / old / name).read_text())
                if name == 'case.json':
                    data['id'] = new
                    data['expect']['report']['live']['statements'] = ['Shared statement']
                    if old == 'case-182':
                        data['input']['live']['replay_twin'] = 'renamed-replay'
                (directory / name).write_text(json.dumps(data))
        self.write_spec('same')

    def write_spec(self, replay):
        (self.specs / 'ids.json').write_text(json.dumps({'renamed': {'case': 'renamed-live', 'replay': 'renamed-replay'}}))
        (self.specs / 'renamed.json').write_text(json.dumps({'replay': replay}))

    def change(self, filename, update):
        p = self.cases / 'renamed-replay' / filename
        data = json.loads(p.read_text())
        update(data)
        p.write_text(json.dumps(data))

    def test_equal_and_allowed_fields(self):
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_other_listed_members_are_compared(self):
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        path = self.cases / 'renamed-replay/case.json'
        original = path.read_bytes()
        listed = json.loads(original)['expect']['report']['listed']
        for member in listed:
            if member == 'masks':
                continue
            with self.subTest(member=member):
                path.write_bytes(original)
                self.change('case.json', lambda d: d['expect']['report']['listed'].update(
                    {member: {'synthetic_difference': True}}))
                self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                                 ['renamed-live / renamed-replay: expect differs'])

    def test_masks_must_match_mode(self):
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        for name, masks in [('renamed-replay', None),
                            ('renamed-live', {'guarded': [], 'marked': []})]:
            with self.subTest(case=name):
                path = self.cases / name / 'case.json'
                original = path.read_bytes()
                data = json.loads(original)
                data['expect']['report']['listed']['masks'] = masks
                path.write_text(json.dumps(data))
                self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                                 [name + ': listed.masks disagrees with mode'])
                path.write_bytes(original)

    def mixed_scope_fixture(self):
        kit = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip() + '/cases')
        for old, new in [('case-719', 'renamed-live'), ('case-729', 'renamed-replay')]:
            for filename in ('case.json', 'input.json', 'preimages.json', 'subject.json'):
                data = json.loads((kit / old / filename).read_text())
                if filename == 'case.json':
                    data['id'] = new
                    if old == 'case-719':
                        data['input']['live']['replay_twin'] = 'renamed-replay'
                (self.cases / new / filename).write_text(json.dumps(data))

    def test_mixed_scope_exemptions(self):
        self.mixed_scope_fixture()
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_mixed_scope_conformance_outcome(self):
        self.mixed_scope_fixture()
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('input.json', lambda d: d['evidence'][0].update(outcome='not_held'))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: record differs'])

    def test_mixed_scope_other_judge_members_are_compared(self):
        self.mixed_scope_fixture()
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        for member, value in [('counts', {'xfail': 1, 'xpass': 0}),
                              ('verdict', {'plain': 'changed'}), ('exit_code', 0)]:
            with self.subTest(member=member):
                self.mixed_scope_fixture()
                self.change('case.json', lambda d: d['expect']['judge_output'].update(
                    {member: value}))
                self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                                 ['renamed-live / renamed-replay: expect differs'])

    def test_conformance_scope_is_compared(self):
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('input.json', lambda d: d.update(scope=['conformance', 'steering']))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: record differs'])

    def test_conformance_prompt_difference_is_rejected(self):
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('input.json', lambda d: d['required'].append(
            dict(d['required'][0], id='extra-prompt', kind='prompt', dimension='steering')))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: required difference is not mode-only runbooks'])

    def test_scorecard_statement_exception(self):
        self.change('case.json', lambda d: d['expect']['report']['live']['statements'].extend([
            "Replay cannot prove the API's current behaviour, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, or the effect of request headers, which matching does not compare.",
            'Recording date: 2026-12-07; digest: recorded; binary digest: binary; MCP executable digest: none.']))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('case.json', lambda d: d['expect']['report']['live'].update(grade_id='different'))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_evidence_and_report_and_causes(self):
        for filename, mutate, field in [
            ('input.json', lambda d: d['evidence'][0].update(target_size=987654), 'record'),
            ('input.json', lambda d: d['evidence'][0].update(expected='different'), 'record'),
            ('input.json', lambda d: d['evidence'][0].update(observed='different'), 'record'),
            ('case.json', lambda d: d['expect']['report']['live'].update(statements=['other statement']), 'expect'),
            ('input.json', lambda d: d['evidence'][0].update(outcome='not_held'), 'record'),
            ('input.json', lambda d: d['evidence'][0]['targets'][0].update(id='different'), 'record'),
            ('case.json', lambda d: d['expect']['report']['live']['summary'].update(complete=False), 'expect'),
            ('case.json', lambda d: d['live_expect']['causes'].append({'check_id': 'extra', 'cause': 'bypass'}), 'live_expect'),
        ]:
            with self.subTest(field):
                p = self.cases / 'renamed-replay' / filename
                original = p.read_text()
                self.change(filename, mutate)
                self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                                 ['renamed-live / renamed-replay: ' + field + ' differs'])
                p.write_text(original)

    def test_exception_names_elsewhere_are_compared(self):
        for row, route, field in (
                ('Tier', (), 'tier'),
                ('Mode', (), 'mode'),
                ('Plan', ('summary',), 'plan'),
                ('CostReport', ('summary',), 'cost_report'),
                ('GradeId', ('live',), 'grade_id'),
                ('Statements', ('live',), 'statements')):
            with self.subTest(name=row):
                originals = {}
                try:
                    for name in ('renamed-live', 'renamed-replay'):
                        p = self.cases / name / 'input.json'
                        originals[p] = p.read_text()
                        data = json.loads(originals[p])
                        extra = data['evidence'][0]['expected'] = {}
                        for part in route:
                            extra[part] = {}
                            extra = extra[part]
                        extra[field] = ['Shared statement'] if field == 'statements' else 'same'
                        p.write_text(json.dumps(data))
                    self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
                    def mutate(data):
                        extra = data['evidence'][0]['expected']
                        for part in route:
                            extra = extra[part]
                        extra[field] = (['Shared statement', 'Recording date: today; digest: recorded; binary digest: binary; MCP executable digest: none.']
                                        if field == 'statements' else 'different')
                    self.change('input.json', mutate)
                    self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                                     ['renamed-live / renamed-replay: record differs'])
                finally:
                    for p, original in originals.items():
                        p.write_text(original)

    def test_exempt_may_equal_or_differ(self):
        for exemption in ('timing', 'unusable', 'diverging', 'masked_part'):
            self.write_spec({'exempt': exemption})
            self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('input.json', lambda d: d['evidence'][0].update(outcome='not_held'))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_unknown_exemption_does_not_skip_comparison(self):
        self.write_spec({'exempt': 'synthetic-unknown'})
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('input.json', lambda d: d['evidence'][0].update(outcome='not_held'))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: record differs'])

    def test_target_set_order(self):
        def reverse_targets(document):
            row = next(e for e in document['evidence'] if len(e['targets']) > 1)
            row['targets'].reverse()
        self.change('input.json', reverse_targets)
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_main_checks_twins(self):
        self.change('case.json', lambda d: d['live_expect']['causes'].append(
            {'check_id': 'extra', 'cause': 'bypass'}))
        output = io.StringIO()
        with patch.object(sys, 'argv', ['check-case-twins.py', str(self.cases), '--specs', str(self.specs)]), contextlib.redirect_stdout(output):
            self.assertEqual(outcomes.main(), 1)
        self.assertEqual(output.getvalue(), 'renamed-live / renamed-replay: live_expect differs\n')

    def mode_only_fixture(self):
        live = self.cases / 'renamed-live'
        original = json.loads((live / 'input.json').read_text())
        identifier = original['required'][-1]['id']
        preimages = json.loads((live / 'preimages.json').read_text())
        preimages[identifier]['runbook'] = 'mode_only'
        (live / 'preimages.json').write_text(json.dumps(preimages))
        subject = json.loads((live / 'subject.json').read_text())
        subject['live']['runbooks'].append({'name': 'mode_only', 'modes': ['live'], 'steps': []})
        (live / 'subject.json').write_text(json.dumps(subject))
        self.change('input.json', lambda d: (d['evidence'].pop(), d['required'].pop()))

    def test_counterparts_only(self):
        self.mode_only_fixture()
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])
        self.change('input.json', lambda d: d['evidence'][0].update(outcome='not_held'))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: record differs'])

    def test_required_difference_must_be_declared(self):
        self.change('input.json', lambda d: (d['evidence'].pop(), d['required'].pop()))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: required difference is not mode-only runbooks'])

    def test_different_sets_keep_aggregate_expectations(self):
        self.mode_only_fixture()
        self.change('case.json', lambda d: d['expect'].update(exit_code=99))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: expect differs'])

    def test_different_sets_keep_unrelated_causes(self):
        self.mode_only_fixture()
        self.change('case.json', lambda d: d['live_expect']['causes'].append({'check_id': 'unknown', 'cause': 'bypass'}))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs),
                         ['renamed-live / renamed-replay: live_expect differs'])

    def test_live_baseline_exception_is_scoped(self):
        self.change('case.json', lambda d: d['expect']['judge_output']['comparison'].update(result='different'))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), ['renamed-live / renamed-replay: expect differs'])
        for name in ('renamed-live', 'renamed-replay'):
            p = self.cases / name / 'case.json'
            data = json.loads(p.read_text()); data['input']['baseline'] = 'baseline.json'; p.write_text(json.dumps(data))
            (p.parent / 'baseline.json').write_text(json.dumps({'lane': 'live'}))
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_empty_cases_fail(self):
        empty = Path(self.tmp.name) / 'empty'
        empty.mkdir()
        with patch.object(sys, 'argv', ['check-case-twins.py', str(empty)]), contextlib.redirect_stderr(io.StringIO()) as errors:
            self.assertEqual(outcomes.main(), 1)
        self.assertIn('no live/replay twins checked', errors.getvalue())

    def test_comparison_mutation_is_caught(self):
        path = Path(__file__).with_name('check-case-twins.py')
        source = path.read_text()
        old = 'if normalize(a, (field,)) != normalize(b, (field,)):'
        self.assertIn(old, source)
        namespace = {'__file__':str(path), '__name__':'twins_mutant'}
        exec(compile(source.replace(old, 'if False:'), '<twins-mutant>', 'exec'), namespace)
        mutant = type('Mutant', (), namespace)
        outcome = unittest.TestResult()
        with patch.dict(globals(), outcomes=mutant):
            TwinTests('test_other_listed_members_are_compared').run(outcome)
        self.assertTrue(outcome.failures or outcome.errors)


if __name__ == '__main__':
    unittest.main()
