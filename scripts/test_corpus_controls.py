"""Fixture controls for pending growth and the independent export count."""
import base64
import importlib.util
import contextlib
import io
import json
import os
import shutil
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


growth = load('growth', 'check-rule-growth.py')
validation = load('validation', 'validate-corpus-records.py')
case_ids = load('case_ids_control', 'check-case-ids.py')
CoverageTests = load('coverage_controls', 'test_live_coverage.py').CoverageTests
ROOT = Path(__file__).resolve().parents[1]
outcomes = load('outcomes_control', 'check-case-outcomes.py')


class CorpusControls(unittest.TestCase):
    def testOutcomeModes(self):
        kit = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('certified-kitpath.txt').read_text().strip())
        with tempfile.TemporaryDirectory(prefix='pql-outcome-modes-') as temporary:
            cases = Path(temporary) / 'cases'
            shutil.copytree(kit / 'cases/case-001', cases / 'synthetic-offline')
            for mode in ('live', 'replay'):
                folder = cases / ('synthetic-' + mode)
                folder.mkdir()
                # These deliberately have no recording, subject or judge input.
                (folder / 'case.json').write_text(json.dumps(dict(
                    id='synthetic-' + mode, kind='judge-checked', input=dict(mode=mode))))
            for legacy in (False, True):
                path = cases / 'synthetic-offline/case.json'
                case = json.loads(path.read_text())
                if legacy:
                    del case['input']['mode']
                path.write_text(json.dumps(case))
                output = io.StringIO()
                with patch.object(sys, 'argv', ['check-case-outcomes.py', str(kit), str(cases)]), contextlib.redirect_stdout(output):
                    self.assertEqual(outcomes.main(), 0)
                self.assertEqual(output.getvalue(), '1 judge-checked cases: 41 pieces compared; 0 could not derive (none); 0 outcome disagreements\n')

    def testCaseIdsModes(self):
        kit = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('certified-kitpath.txt').read_text().strip())
        with tempfile.TemporaryDirectory(prefix='pql-id-modes-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            for name in ('subjects', 'behaviour'):
                (root / name).symlink_to(kit / name, target_is_directory=True)
            shutil.copytree(kit / 'cases/case-001', cases / 'synthetic-offline')
            sample = next(p.parent for p in sorted((kit / 'cases').glob('*/case.json'))
                          if (lambda c: c['kind'] == 'judge-checked' and c['input'].get('mode') == 'live')(json.loads(p.read_text())))
            for mode in ('live', 'replay'):
                folder = cases / ('synthetic-' + mode)
                shutil.copytree(sample, folder)
                path = folder / 'case.json'
                case = json.loads(path.read_text())
                case['id'] = 'synthetic-' + mode
                case['input']['mode'] = mode
                path.write_text(json.dumps(case))
            output = io.StringIO()
            with contextlib.redirect_stdout(output):
                case_ids.check(cases)
            self.assertEqual(output.getvalue(), '3 judge-checked cases cross-checked\n')
            path = cases / 'synthetic-live/input.json'
            record = json.loads(path.read_text())
            record['evidence'].append(record['evidence'][0])
            path.write_text(json.dumps(record))
            with self.assertRaisesRegex(ValueError, '^evidence check ids must pair one-to-one with required and exist in preimages$'):
                case_ids.check(cases)

    def testPromptEvidencePairing(self):
        record = {'required': [{'id': 'plain-check', 'kind': 'plain'},
                               {'id': 'prompt-check', 'kind': 'prompt'}],
                  'evidence': [{'check_id': 'plain-check'}]}
        preimages = {'plain-check': {}, 'prompt-check': {}}
        case_ids.check_pairing(record, preimages)
        for evidence in ([], [{'check_id': 'plain-check'}, {'check_id': 'prompt-check'}]):
            with self.subTest(evidence=evidence):
                with self.assertRaisesRegex(ValueError,
                        '^evidence check ids must pair one-to-one with required and exist in preimages$'):
                    case_ids.check_pairing(dict(record, evidence=evidence), preimages)

    def testPromptCaseUnderAnotherName(self):
        kit = ROOT / Path(__file__).with_name('certified-kitpath.txt').read_text().strip()
        with tempfile.TemporaryDirectory(prefix='pql-prompt-case-') as temporary:
            cases = Path(temporary) / 'cases'
            shutil.copytree(kit / 'cases/case-718', cases / 'synthetic-prompt')
            path = cases / 'synthetic-prompt/case.json'
            case = json.loads(path.read_text())
            case['id'] = 'synthetic-prompt'
            path.write_text(json.dumps(case))
            output = io.StringIO()
            with contextlib.redirect_stdout(output):
                case_ids.check(cases)
            self.assertEqual(output.getvalue(), '1 judge-checked cases cross-checked\n')

    def testReadCalibration(self):
        # E-38, QO7: a failed calibration prevents the read control from running.
        pre = dict(probe='planted_secret', words=None, earlier=[],
                   parameters=dict(commands=[['read']]))
        subject = dict(binary='subject', seed=None, store=None,
                       secret=dict(commands=[['read']]), commands=[])
        run = dict(leak_scan=dict(leaks=False, bound_reached=False),
                   end=dict(kind='exit', code=0),
                   markers=dict(confinement=True, could_not_start=False),
                   planted=dict(atime_moved=True, same_file=True))
        for name, calibration, control, expected in [
                ('MovedKilled', 'moved', 'killed', ('held', None, None)),
                ('MovedNotKilled', 'moved', 'not_killed',
                 ('not_observed', 'harness_fault', None)),
                ('NotMovedNotKilled', 'not_moved', 'not_killed',
                 ('not_observed', 'input_missing', None))]:
            with self.subTest(name=name), patch.object(outcomes, 'key', return_value=dict(words=['read'])), \
                    patch.object(outcomes, 'find', return_value=run):
                self.assertEqual(outcomes.derive_all(
                    pre, subject, {}, dict(read_calibration=calibration,
                                          read_control=control),
                    {}, (None, False), None), (expected, None))

    def testFixedHelpLimit(self):
        # E-34, QD5: Control 3 independently enforces the same fixed request-word limit.
        for label, ancestor, child, allowed in [
            ('Exact', '', 'a' * 131064, True),
            ('PlusOne', '', 'a' * 131065, False),
            ('Ancestor', 'a' * 131060, 'tiny', False),
            ('UTF8', '', 'é' * 65532, True),
            ('UTF8PlusOne', '', 'é' * 65532 + 'a', False),
            ('NUL', '', 'bad\0name', False),
            ('InvalidUTF8', '', 'bad\udcffname', False),
        ]:
            with self.subTest(label):
                def entry(words, text):
                    stream = dict(bytes=len(text.encode('utf-8', errors='surrogateescape')), kept=base64.b64encode(text.encode('utf-8', errors='surrogateescape')).decode(), head='', cut=False)
                    return dict(key=dict(words=words + ['--help'], offline_args=[], env=[], runbook=None, step=None, computation=None, home='empty'),
                                confined=[dict(end=dict(kind='exit', code=0), markers=dict(confinement=True, could_not_start=False), stdout=stream, stderr=dict(bytes=0))])
                entries = [entry([], 'Commands:\n  ' + (ancestor or child) + '  desc')]
                if ancestor:
                    entries.append(entry([ancestor], 'Commands:\n  ' + child + '  desc'))
                if allowed:
                    entries.append(entry(([ancestor] if ancestor else []) + [child], 'leaf'))
                status = {}
                keys = case_ids.discovery_keys(dict(invocations=entries), status=status)
                self.assertEqual(len(keys), 1 + bool(ancestor) + allowed)
                self.assertEqual(status.get('unreadable', False), not allowed)
                result, missing, extra = outcomes.discovery(dict(commands=[], declared_count=len(keys)-1), dict(invocations=entries), {})
                self.assertEqual(result, ('held', None, None) if allowed else ('not_observed', 'precondition_unmet', None))
                self.assertFalse(missing)

    def test_growth(self):
        for base, current, runner, expected in [
            ('case-001\ncase-002\n', 'case-002\ncase-001\n', True, []),
            ('case-001\ncase-002\n', 'case-001\n', True, []),
            ('case-001\n', 'case-001\ncase-002\n', True, ['pending case added: case-002']),
            ('case-001\n', 'case-002\n', True, ['pending case added: case-002']),
            ('case-001\n', None, True, ['pending case list removed']),
            (None, 'case-001\n', True, ['base runner has no pending case list']),
            (None, 'case-001\n', False, []),
            (None, None, False, ['pending case list removed']),
        ]:
            with self.subTest(base=base, current=current, runner=runner):
                self.assertEqual(growth.compare_pending(base, current, runner), expected)

    def test_missing_ci_base(self):
        for event, key in [('pull_request', 'RULE_PR_BASE'), ('push', 'RULE_PUSH_BEFORE')]:
            for value in ['', '000000']:
                with patch.dict(os.environ, {'CI': 'true', 'RULE_EVENT': event, key: value}, clear=True):
                    with self.assertRaisesRegex(ValueError, '^CI base commit missing$'):
                        growth.resolve_base()
        with patch.dict(os.environ, {'CI': 'true', 'RULE_EVENT': 'pull_request', 'RULE_PR_BASE': 'missing'}, clear=True):
            with patch.object(growth, 'git', side_effect=ValueError('missing commit')):
                with self.assertRaisesRegex(ValueError, '^missing commit$'):
                    growth.resolve_base()

    def test_live_replay_count(self):
        with tempfile.TemporaryDirectory(prefix='pql-live-count-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            cases.mkdir()
            for number, mode in enumerate(('live', 'replay'), 1):
                name = f'case-{number:03}'
                directory = cases / name
                directory.mkdir()
                (directory / 'case.json').write_text(json.dumps({
                    'id': name, 'kind': 'judge-checked',
                    'input': {'mode': mode, 'verifier': None}}))
            pending = root / 'pending.txt'
            pending.write_text('')
            self.assertEqual(validation.expected_cases(cases, pending),
                             {'case-001', 'case-002'})

    def test_independent_count(self):
        with tempfile.TemporaryDirectory(prefix='pql-count-') as temporary:
            root = Path(temporary)
            cases = root / 'cases'
            cases.mkdir()
            for name, kind, verifier in [('case-001', 'judge-checked', 'scripted'),
                                         ('case-002', 'derivation-only', 'scripted'),
                                         ('case-003', 'judge-checked', 'real')]:
                directory = cases / name
                directory.mkdir()
                (directory / 'case.json').write_text(json.dumps(
                    {'id': name, 'kind': kind, 'input': {'mode': 'offline' if verifier == 'real' else 'live', 'verifier': verifier}}))
            pending = root / 'pending.txt'
            pending.write_text('')
            self.assertEqual(validation.expected_cases(cases, pending), {'case-001'})
            copies = root / 'copies'
            copies.mkdir()
            # Counting must fail before schema files or validators are consulted.
            with patch.dict('sys.modules', {'jsonschema': object()}):
                with self.assertRaisesRegex(ValueError, "^export file set differs: missing=\\['case-001.record.json'\\] extra=\\[\\]$"):
                    validation.validate(root, cases, pending, copies)
            pending.write_text('  # comment\n\n  case-001  \n')
            (copies / 'extra.txt').write_text('extra')
            with self.assertRaises(ValueError) as caught:
                validation.validate(root, cases, pending, copies)
            self.assertEqual(str(caught.exception),
                             "export file set differs: missing=[] extra=['extra.txt']")
            (copies / 'extra.txt').unlink()
            self.assertEqual(validation.expected_cases(cases, pending), set())
            with self.assertRaisesRegex(ValueError, '^empty corpus part$'):
                validation.validate(root, cases, pending, copies)
            pending.write_text('case-999\n')
            with self.assertRaisesRegex(ValueError, '^unknown pending cases$'):
                validation.expected_cases(cases, pending)


class TwinTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory(prefix='pql-twins-')
        self.addCleanup(self.tmp.cleanup)
        self.cases = Path(self.tmp.name) / 'cases'
        self.specs = Path(self.tmp.name) / 'specs'
        self.specs.mkdir()
        kit = ROOT / (Path(__file__).with_name('certified-kitpath.txt').read_text().strip() + '/cases')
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

    def test_target_set_order(self):
        def reverse_targets(document):
            row = next(e for e in document['evidence'] if len(e['targets']) > 1)
            row['targets'].reverse()
        self.change('input.json', reverse_targets)
        self.assertEqual(outcomes.twin_problems(self.cases, self.specs), [])

    def test_main_checks_twins(self):
        kit = ROOT / (Path(__file__).with_name('certified-kitpath.txt').read_text().strip())
        shutil.copytree(kit / 'cases/case-001', self.cases / 'offline')
        self.change('case.json', lambda d: d['live_expect']['causes'].append(
            {'check_id': 'extra', 'cause': 'bypass'}))
        output = io.StringIO()
        with patch.object(sys, 'argv', ['check-case-outcomes.py', str(kit), str(self.cases)]), contextlib.redirect_stdout(output):
            self.assertEqual(outcomes.main(), 1)
        self.assertEqual(output.getvalue(),
                         'renamed-live / renamed-replay: live_expect differs\n'
                         '1 judge-checked cases: 41 pieces compared; 0 could not derive (none); 1 outcome disagreements\n')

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


class SplitExportTests(unittest.TestCase):
    def test_current_export_keeps_only_offline_cases(self):
        exporter = load('split_export', 'collection-export.py')
        current = ROOT / Path(__file__).with_name('current-kitpath.txt').read_text().strip()
        offline = current
        expected = {json.loads(p.read_text())['id'] for p in (offline / 'cases').glob('*/case.json')
                    if json.loads(p.read_text())['input'].get('mode') == 'offline'}
        self.assertEqual(len(expected), 309)
        with tempfile.TemporaryDirectory(prefix='pql-split-export-') as temporary:
            root = Path(temporary)
            arguments = ['collection-export.py', '--kit', str(current), '--cases', str(current / 'cases')]
            with patch.object(sys, 'argv', arguments + ['--out', str(root / 'out'), '--map', str(root / 'map.json')]):
                self.assertEqual(exporter.main(), 0)
            mapping = json.loads((root / 'map.json').read_text())
            self.assertEqual({entry['id'] for entry in mapping['cases'].values()}, expected)
            self.assertEqual(len(list((root / 'out/cases').iterdir())), 309)
            self.assertTrue((root / 'out/spec/isolation.md').is_file())
            self.assertFalse((root / 'out/spec/confinement.md').exists())
            output = io.StringIO()
            with patch.object(sys, 'argv', arguments + ['--check', str(root / 'out')]), contextlib.redirect_stdout(output):
                result = exporter.main()
            self.assertEqual(result, 0, output.getvalue())
            self.assertEqual(output.getvalue(), '')
            recording = next(path for path in (root / 'out/behaviour').glob('*.json')
                             if any(run['run']['end']['kind'] == 'could_not_start'
                                    for run in json.loads(path.read_text())['invocations']))
            value = json.loads(recording.read_text())
            value['oracle'] = 'could_not_start'
            recording.write_text(json.dumps(value))
            output = io.StringIO()
            with patch.object(sys, 'argv', arguments + ['--check', str(root / 'out')]), contextlib.redirect_stdout(output):
                result = exporter.main()
            self.assertEqual(result, 1)
            self.assertIn('result word in JSON: could_not_start', output.getvalue())



if __name__ == '__main__':
    unittest.main()
