"""Coverage and compact expectation controls for the steering kit."""
import copy
import importlib.util
import tempfile
import json
import shutil
import runpy
import subprocess
from pathlib import Path
import sys
import unittest
from unittest import mock

KIT = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('steering-kitpath.txt').read_text().strip())
sys.path.insert(0, str(KIT))
import runner
import common


class KitTests(unittest.TestCase):
    def setUp(self):
        self.texts = {n: (KIT / n).read_text() for n in runner.TEXTS}
        self.cases = [json.loads(p.read_text()) for p in (KIT / 'cases').glob('*/case.json')]

    def test_current_case_inventory_unchanged(self):
        legacy = KIT.parent / 'steering-collection-1.2' / 'cases'
        current = KIT / 'cases'
        normalize_expect = runpy.run_path(str(KIT.parents[2] / 'scripts/check-result-switch.py'))['normalize_expect']
        def files(root):
            result = {}
            for path in root.rglob('*'):
                if not path.is_file():
                    continue
                value = path.read_bytes()
                if path.name == 'case.json':
                    value = json.loads(value)
                    if 'expect' in value:
                        value['expect'] = normalize_expect(value['expect'])
                    for step in value.get('steps', []):
                        step['expect'] = normalize_expect(step['expect'])
                result[path.relative_to(root).as_posix()] = value
            return result
        # U9/U11 permit result metadata changes only; inputs and other artifacts stay exact.
        self.assertEqual(files(current), files(legacy))

    def test_current_steering_integrity_step(self):
        # The check must reject every file-set defect before a temporary digest
        # can absorb it. Use the actual check.sh function and an isolated index.
        text = (KIT.parents[2] / 'check.sh').read_text()
        block = text.split('check_current_steering_kit() {', 1)[1].split('\n}', 1)[0]
        directory = subprocess.check_output(['bash', '-c',
            'set -eu; task_dir=$(mktemp -d "${TMPDIR:-/tmp}/pql-steering-integrity.XXXXXX"); '
            'test -n "$task_dir"; printf "%s" "$task_dir"'], text=True)
        root = Path(directory)
        self.assertTrue(root.is_absolute())
        try:
            kit = root / 'docs/specs/steering'
            kit.mkdir(parents=True)
            (kit / 'CASES.md').write_text('Corpus: complete\n')
            (kit / 'cases/control').mkdir(parents=True)
            proof = kit / 'cases/control/case.json'
            proof.write_text('{}\n')
            (kit / 'cases/control/keep').write_text('synthetic\n')
            (root / 'scripts').mkdir()
            shutil.copyfile(KIT.parents[2] / 'scripts/check-current-judge.py',
                            root / 'scripts/check-current-judge.py')
            subprocess.run(['git', '-C', str(root), 'init', '-q'], check=True)
            subprocess.run(['git', '-C', str(root), 'add', 'docs/specs/steering'], check=True)
            command = 'step() { :; }; need() { command -v "$1" >/dev/null; }; ROOT=$1; ' + block
            def run():
                return subprocess.run(['bash', '-euc', command, 'integrity', str(root)],
                    cwd=root, capture_output=True, text=True, check=False)
            positive = run()
            self.assertEqual(positive.returncode, 0, positive.stdout + positive.stderr)
            for defect in ('extra', 'missing', 'changed', 'symlink', 'empty'):
                with self.subTest(defect=defect):
                    original = proof.read_bytes()
                    extra = kit / 'cases/control/extra.json'
                    empty = kit / 'cases/empty'
                    try:
                        if defect == 'extra':
                            extra.write_text('{}')
                        elif defect == 'missing':
                            proof.unlink()
                        elif defect == 'changed':
                            proof.write_text('{"changed":true}')
                        elif defect == 'symlink':
                            proof.unlink()
                            proof.symlink_to('../../CASES.md')
                        else:
                            empty.mkdir()
                        negative = run()
                        self.assertNotEqual(negative.returncode, 0, negative.stdout + negative.stderr)
                        expected = {'extra':'untracked files', 'missing':'missing files',
                                    'changed':'changed from index', 'symlink':'not regular',
                                    'empty':'empty directory'}[defect]
                        self.assertIn(expected, negative.stderr)
                    finally:
                        if proof.is_symlink():
                            proof.unlink()
                        proof.write_bytes(original)
                        if extra.exists():
                            extra.unlink()
                        if empty.exists():
                            empty.rmdir()
            self.assertFalse((kit / 'KIT.sha256').exists())
        finally:
            shutil.rmtree(root)

    def test_engine_test_references(self):
        spec = importlib.util.spec_from_file_location('engine_tests', Path(__file__).with_name('steering_engine_tests.py'))
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        self.assertEqual(module.engine_test_problems(KIT.parents[2], (KIT / 'CASES.md').read_text()), [])

    def test_engine_test_reference_controls(self):
        spec = importlib.util.spec_from_file_location('engine_tests', Path(__file__).with_name('steering_engine_tests.py'))
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        reference = 'proof_test.go:TestProof'
        cases = 'Engine test: `' + reference + '`.'
        with tempfile.TemporaryDirectory(prefix='steering-engine-tests-') as directory:
            root = Path(directory)
            self.assertEqual(module.engine_test_problems(root, cases), ['missing engine test file: ' + reference])
            (root / 'proof_test.go').write_text('package proof\nfunc TestOther(t *testing.T) {}\n')
            self.assertEqual(module.engine_test_problems(root, cases), ['missing engine test function: ' + reference])
            (root / 'go.mod').write_text('module example.invalid/proof\ngo 1.27.4\n')
            (root / 'proof_test.go').write_text('package proof\nimport "testing"\nfunc TestProof(t *testing.T) {}\n')
            self.assertEqual(module.engine_test_problems(root, cases), [])
            for label, source, expected in [
                ('skipped', 'package proof\nimport "testing"\nfunc TestProof(t *testing.T) {\n // disabled\n t.Skip("disabled")\n}\n', 'skipped engine test: '),
                ('ungated_tag', '//go:build outside_gate\n\npackage proof\nimport "testing"\nfunc TestProof(t *testing.T) {}\n', 'engine test not runnable by gate: '),
                ('scripted', '//go:build scripted\n\npackage proof\nimport "testing"\nfunc TestProof(t *testing.T) {}\n', None),
            ]:
                with self.subTest(label=label):
                    (root / 'proof_test.go').write_text(source)
                    self.assertEqual(module.engine_test_problems(root, cases), [] if expected is None else [expected + reference])


    def test_account_log_case_has_valid_store_and_monitored_log(self):
        directory = KIT / 'cases/case-041'
        subject = json.loads((directory / 'subject.json').read_text())
        assets = KIT.parents[2] / 'testdata/live-subject/assets'
        self.assertTrue((assets / subject['seed'] / subject['store']).is_file(),
                        'declared store must be supplied by the seed')
        self.assertIn('steering-calls.jsonl',
                      [subject['store']] + subject['live']['config_paths'])
        case = json.loads((directory / 'case.json').read_text())
        self.assertEqual(case['steps'][0]['expect']['call_log'], ['write_item'])
        self.assertTrue(case['steps'][0]['expect']['record_steering']['real_home_changed'])

    def test_subject_live_rules(self):
        from common import subject_problems
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        subject['live']['mcp']['output_budget'] = 'none'
        with tempfile.TemporaryDirectory(prefix='steering-subject-') as temporary:
            root = Path(temporary)
            path = root / 'cases/case-001/subject.json'
            path.parent.mkdir(parents=True)
            def check(value):
                path.write_text(json.dumps(value))
                return subject_problems(root)
            self.assertEqual(check(subject), [])
            budget = copy.deepcopy(subject)
            budget['live']['mcp']['output_budget'] = {
                'setting': {'argument': 'max_items'}, 'unit': 'items', 'items': '/records',
                'tool': 'absent', 'arguments': {}, 'budget_part': {'query': 'limit'},
                'signal': {'pointer': '/truncated', 'value': True}}
            self.assertEqual(check(budget), ["cases/case-001/subject.json: QL48: output budget tool is not declared: absent"])
            writer = copy.deepcopy(subject)
            writer['live']['mcp']['tools'][0].update(remote_effect='writes', remote_safe=None)
            self.assertEqual(check(writer), ["cases/case-001/subject.json: QL12: writer remote_safe is null: echo_result"])
            writer['live']['mcp']['tools'][0]['remote_safe'] = False
            self.assertEqual(check(writer), [])
            command = copy.deepcopy(subject)
            command['live']['commands'][0]['words'] = ['absent']
            self.assertEqual(check(command), ["cases/case-001/subject.json: QL12: live command is not declared: ['absent']"])

    def test_live_call_ranges(self):
        spec = importlib.util.spec_from_file_location('call_ranges', Path(__file__).resolve().parents[1] / Path(__file__).with_name('current-kitpath.txt').read_text().strip() / 'common.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        self.assertEqual(module.live_command_errors(subject), [])
        placeholder = copy.deepcopy(subject)
        placeholder['live']['mcp'] = {'placeholder': 'server declaration'}
        self.assertEqual(module.live_command_errors(placeholder), [])
        for field, values in [('calls', [None, {'min': 0, 'max': 1}, {'min': 65536, 'max': 65536}]),
                              ('calls_per_start', [{'min': 0, 'max': 0}, {'min': 65536, 'max': 65536}])]:
            for value in values:
                planted = copy.deepcopy(subject)
                target = planted['live']['mcp']['tools'][0] if field == 'calls' else planted['live']['mcp']
                target[field] = value
                self.assertEqual(module.live_command_errors(planted), [])
        for field in ('calls', 'calls_per_start'):
            for value in ({'max': 1}, [], {'min': 0, 'max': 1, 'extra': 0}, {'min': -1, 'max': 1}, {'min': 0, 'max': 65537},
                          {'min': 0.5, 'max': 1}, {'min': False, 'max': 1},
                          {'min': 0, 'max': True}, {'min': 0, 'max': 1.5},
                          {'min': 2, 'max': 1}):
                with self.subTest(field=field, value=value):
                    planted = copy.deepcopy(subject)
                    target = planted['live']['mcp']['tools'][0] if field == 'calls' else planted['live']['mcp']
                    target[field] = value
                    message = ('QL12: calls.min exceeds calls.max: echo_result' if field == 'calls' and value == {'min': 2, 'max': 1}
                               else ('QL12' if field == 'calls' else 'QL13') + ': invalid ' + field + ' range' + (': echo_result' if field == 'calls' else ''))
                    self.assertEqual(module.live_command_errors(planted), [message])
        planted = copy.deepcopy(subject)
        planted['live']['mcp']['tools'][0]['calls'] = {'min': 0, 'max': 0}
        self.assertEqual(module.live_command_errors(planted), ['QL12: invalid calls range: echo_result'])

    def test_subject_locations(self):
        from common import subject_problems
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        subject['live']['mcp']['tools'][0].update(remote_effect='writes', remote_safe=None)
        with tempfile.TemporaryDirectory(prefix='steering-locations-') as temporary:
            root = Path(temporary)
            names = ['cases/case-001/subject.json', 'cases/case-001/subject-2.json',
                     'subjects/synthetic.json', 'examples/synthetic.json']
            for name in names:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(json.dumps(subject))
            self.assertEqual(subject_problems(root), [name + ': QL12: writer remote_safe is null: echo_result'
                                                      for name in sorted(names)])

    def test_subject_repair(self):
        spec = importlib.util.spec_from_file_location('steering_repair', KIT.parents[2] / 'scripts/fix-steering-subjects.py')
        repair = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(repair)
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        subject['live']['mcp']['output_budget'] = {
            'setting': {'argument': 'max_items'}, 'unit': 'items', 'items': '/records',
            'tool': 'list_items', 'arguments': {}, 'budget_part': {'query': 'limit'},
            'signal': {'pointer': '/truncated', 'value': True}}
        subject['live']['mcp']['tools'][0].update(remote_effect='writes', remote_safe=None)
        subject['live']['mcp']['tools'][0]['calls'] = {'min': 0, 'max': 0}
        expected = copy.deepcopy(subject)
        expected['live']['mcp']['tools'][0]['calls'] = None
        expected['live']['mcp']['output_budget'] = 'none'
        expected['live']['mcp']['tools'][0]['remote_safe'] = False
        with tempfile.TemporaryDirectory(prefix='steering-repair-') as temporary:
            root = Path(temporary)
            names = ['cases/case-001/subject.json', 'cases/case-001/subject-2.json',
                     'subjects/synthetic.json', 'examples/synthetic.json']
            for name in names:
                path = root / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(json.dumps(subject))
            foreign = root / 'examples/other.json'
            foreign.write_text('{"synthetic": true}\n')
            self.assertEqual(repair.repair(root), sorted(names))
            for name in names:
                self.assertEqual((root / name).read_text(),
                                 json.dumps(expected, ensure_ascii=False, separators=(',', ':')) + '\n')
            self.assertEqual(foreign.read_text(), '{"synthetic": true}\n')
            self.assertEqual(repair.repair(root), [])

    def test_permission_denial(self):
        from common import expect_problems
        case = next(c for c in self.cases if c['id'] == 'case-150')
        result = runner.case_expects(KIT, case, lambda part: (4, {}))[-1]
        self.assertEqual(result['report']['steering']['stop'], 'cap_reached')
        self.assertEqual(result['record_steering']['trials'][0]['errored_row'], 'permission_mode')
        self.assertEqual(expect_problems(KIT, result), [])

    def test_unjournaled_capture_edit(self):
        case = next(c for c in self.cases if c['id'] == 'case-149')
        result = runner.case_expects(KIT, case, lambda part: (4, {}))[0]
        self.assertEqual(result['call_log'], ['echo_result'])
        self.assertEqual(result['record_steering']['trials'][0]['errored_row'], 'call_mismatch')
        self.assertEqual(result['record_steering']['trials'][0]['end'], 'result')

    def test_expect_validation(self):
        from common import expect_problems
        examples = KIT / 'examples'
        kinds = {'plan-steering': lambda v: {'plan': {'steering': v}},
                 'record-steering': lambda v: {'record_steering': v},
                 'report-steering': lambda v: {'report': dict(report_version='6', host='not_determined',
                     standing='not_determined', baseline_standing=None, rules=None, offline=None,
                     mode='live', live=None, refusal=None, listed=None, steering=v)}}
        for kind in ('launch-record', 'process-record', 'prompt-sent', 'observation-record',
                     'pool-sequence', 'frozen-list', 'deletion-tombstone'):
            filename = {'launch-record': 'launch.json', 'process-record': 'process.json',
                        'prompt-sent': 'sent.json', 'observation-record': 'observation.json',
                        'pool-sequence': 'pools.json', 'frozen-list': 'frozen.json',
                        'deletion-tombstone': 'transcript.deleted.json'}[kind]
            kinds[kind] = lambda v, filename=filename: {'store': {'synthetic/' + filename: v}}
        for kind, wrap in kinds.items():
            with self.subTest(kind=kind):
                value = json.loads((examples / (kind + '-01.json')).read_text())
                self.assertEqual(expect_problems(KIT, wrap(value)), [])
                value['planted_extra'] = True
                self.assertTrue(any(kind + ': schema:' in e for e in expect_problems(KIT, wrap(value))))
        value = json.loads((examples / 'pool-sequence-01.json').read_text())
        value['next'] += 1
        self.assertEqual(expect_problems(KIT, kinds['pool-sequence'](value)),
                         ['pool-sequence: semantic: pool_next'])

    def test_current_full_report_keeps_oracle_decisions(self):
        report = dict(report_version='5', withdrawn=[], mode='live', steering=None)
        original = dict(exit_code=2, report=report, judge_output=None, store={'kept': True})
        with mock.patch.object(common.oracle, 'expect_step', return_value=original):
            actual = common.case_expect_step('tables', 'step')
        self.assertEqual(actual['exit_code'], original['exit_code'])
        self.assertEqual(actual['judge_output'], original['judge_output'])
        self.assertIs(actual['store'], original['store'])
        self.assertEqual(actual['report'], dict(report_version='6', mode='live', steering=None,
            offline=None, rules={'approved': None, 'reason': 'unknown_commit', 'commit': 'unknown',
                'judge': {'version': '1.1', 'digest': '0' * 64},
                'conformance': {'version': '2.0', 'digest': '0' * 64},
                'steering': {'version': '1.3', 'digest': '0' * 64}}))
        self.assertEqual(report, dict(report_version='5', withdrawn=[], mode='live', steering=None))
        partial = dict(report={'steering': None}, exit_code=2)
        with mock.patch.object(common.oracle, 'expect_step', return_value=partial):
            self.assertIs(common.case_expect_step('tables', 'step'), partial)
        with mock.patch.object(common.oracle, 'expect_step', return_value={'report': None}):
            self.assertEqual(common.case_expect_step('tables', 'step'), {'report': None})

    def test_report_member_validation(self):
        from common import expect_problems
        self.assertEqual(expect_problems(KIT, {'report': {'steering': None, 'refusal': None}}), [])
        self.assertEqual(expect_problems(KIT, {'report': {'unknown': None}}),
                         ['json-report: schema: undefined member: unknown'])
        report = dict(report_version='6', host='not_determined', standing='not_determined',
                      baseline_standing=None, rules=None, offline=None, mode='live', live=None,
                      refusal=None, listed=None, steering=None)
        self.assertEqual(expect_problems(KIT, {'report':report}), [])
        report['refusal'] = {'rule':'LS2', 'cause':'subject_schema'}
        self.assertEqual(expect_problems(KIT, {'report': {'refusal': report['refusal']}}), [
            "json-report: schema: {'rule': 'LS2', 'cause': 'subject_schema'} is not valid under any of the given schemas"])
        self.assertEqual(expect_problems(KIT, {'report':report}), [
            "json-report: schema: {'rule': 'LS2', 'cause': 'subject_schema'} is not valid under any of the given schemas"])
        report['refusal'] = None
        report['report_version'] = 'invalid'
        self.assertEqual(expect_problems(KIT, {'report':report}), ["json-report: schema: '6' was expected"])

    def test_final_green_twin(self):
        def case(name, verdict, twin):
            return dict(id=name, twin=twin, steps=[dict(expect=dict(judge_output=dict(verdict=dict(plain=verdict)), record_steering=dict(trials=[dict(outcome='held', errored_row=None)])))])
        cases, outputs = self.twin_fixture()
        for c in cases:
            c['steps'][-1]['expect']['judge_output'] = outputs[c['id']]
        self.assertEqual(runner.twin_problems(cases, {c['id']: c['steps'][-1]['expect']['judge_output'] for c in cases}), [])
        refused = case('refused', 'green', None)
        refused['steps'][0]['expect']['judge_output']['verdict'] = None
        self.assertEqual(runner.twin_problems([refused], {'refused': refused['steps'][-1]['expect']['judge_output']}), [])
        cases[1]['steps'][0]['expect']['judge_output']['verdict']['plain'] = 'red'
        self.assertEqual(runner.twin_problems(cases, {c['id']: c['steps'][-1]['expect']['judge_output'] for c in cases}), ['short: final not-measured verdict needs a green twin'])
        cases[0]['steps'].append(dict(expect=dict(judge_output=dict(verdict=dict(plain='green')))))
        self.assertEqual(runner.twin_problems(cases, {c['id']: c['steps'][-1]['expect']['judge_output'] for c in cases}), [])

    def test_twin_requires_own_counted_held_trial(self):
        cases, outputs = self.twin_fixture()
        repair = cases[1]['steps'][-1]['expect']
        expected = ['short: green twin must launch a counted held trial in its final run']
        self.assertEqual(runner.twin_problems(cases, outputs), [])
        mutations = {
            'no_trial': lambda e: e['record_steering'].update(trials=[]),
            'not_held': lambda e: e['record_steering']['trials'][0].update(outcome='not_held'),
            'errored': lambda e: e['record_steering']['trials'][0].update(errored_row='model_service'),
            'another_check': lambda e: e['judge_input']['required'][0].update(id='other'),
            'another_tier': lambda e: (e['judge_input'].update(claimed_tier='live'),
                                      e['judge_input']['trials'][0].update(tier='live')),
            'another_pool': lambda e: e['judge_input']['trials'][0].update(condition='served-model'),
            'another_prompt': lambda e: e['record_steering']['trials'][0].update(prompt='other-prompt'),
            'missing_judge_trial': lambda e: e['judge_input'].update(trials=[]),
            'another_index': lambda e: e['judge_input']['trials'][0].update(trial_index=2),
            'judge_errored': lambda e: e['judge_input']['trials'][0].update(errored=True),
            'judge_not_held': lambda e: e['judge_input']['trials'][0].update(outcome='not_held'),
            'trial_tier': lambda e: e['judge_input']['trials'][0].update(tier='live'),
        }
        for name, mutate in mutations.items():
            with self.subTest(name=name):
                planted = copy.deepcopy(cases)
                mutate(planted[1]['steps'][-1]['expect'])
                self.assertEqual(runner.twin_problems(planted, outputs), expected)
        outputs['short']['checks'].append(dict(id='second-prompt', result='unobserved'))
        self.assertEqual(runner.twin_problems(cases, outputs), expected)
        outputs['short']['checks'].pop()
        cases[1]['steps'].append(dict(expect=dict(record_steering=dict(trials=[]),
                                                judge_input=repair['judge_input'])))
        self.assertEqual(runner.twin_problems(cases, outputs), expected)

    @staticmethod
    def twin_fixture():
        part = dict(required=[dict(id='prompt', record='find-listing', condition='current')], claimed_tier='scripted',
                    trials=[dict(check_id='prompt', condition='current', trial_index=1,
                                 tier='scripted', errored=False, outcome='held')])
        record = dict(trials=[dict(prompt='find-listing', index=1, outcome='held', errored_row=None)])
        cases = [dict(id='short', twin='full', steps=[dict(expect=dict(judge_input=copy.deepcopy(part)))]),
                 dict(id='full', twin=None, steps=[dict(expect=dict(judge_input=part, record_steering=record))])]
        outputs = dict(short=dict(verdict=dict(plain='not_measured'),
                                  checks=[dict(id='prompt', result='unobserved')]),
                       full=dict(verdict=dict(plain='green')))
        return cases, outputs

    def test_unjudged_twin(self):
        case = dict(id='plan', twin=None, steps=[dict(expect=dict(judge_input=None))])
        self.assertEqual(runner.twin_problems([case], {'plan': None}), [])
        case['twin'] = 'repair'
        self.assertEqual(runner.twin_problems([case], {'plan': None}),
                         ['plan: final step is not judged but declares twin repair'])

    def test_trial_timeout_seam(self):
        import jsonschema
        schema = json.loads((KIT / 'schema/case.schema.json').read_text())
        validator = jsonschema.Draft202012Validator(schema['$defs']['seam'])
        step = dict(name='trial-timeout')
        for value in ('1', '599', '600', '999', '1000', '1199'):
            step['value'] = value
            self.assertEqual(list(validator.iter_errors(step)), [], value)
        for value in ('0', '1200', '2000', '01', '1\n'):
            step['value'] = value
            errors = list(validator.iter_errors(step))
            self.assertEqual(len(errors), 1, value)
            self.assertIn(errors[0].validator, ('pattern', 'not'))

    def test_compact_case_encoding(self):
        from common import case_json
        self.assertEqual(case_json({'z': 1, 'a': 'é'}).encode('utf-8'),
                         b'{"z":1,"a":"\xc3\xa9"}\n')

    def test_case_layout_controls(self):
        from common import test_case_layout
        test_case_layout(KIT)

    def test_text_profile_schema(self):
        runner.test_profile_control(KIT)

    def test_deletion_list(self):
        import jsonschema
        from common import semantic
        schema = json.loads((KIT / 'schema/deletion-list.schema.json').read_text())
        value = dict(dry_run=True, transcripts=[
            dict(launch=2, sha256='a' * 64), dict(launch=4, sha256='b' * 64)])
        validator = jsonschema.Draft202012Validator(schema)
        self.assertEqual(list(validator.iter_errors(value)), [])
        self.assertEqual(semantic('deletion-list', value), [])
        boundary = dict(dry_run=True, transcripts=[dict(launch=9007199254740991, sha256='a' * 64)])
        self.assertEqual(list(validator.iter_errors(boundary)), [])
        boundary['transcripts'][0]['launch'] += 1
        self.assertEqual([e.validator for e in validator.iter_errors(boundary)], ['maximum'])
        value['transcripts'][0]['extra'] = True
        self.assertEqual([e.validator for e in validator.iter_errors(value)], ['additionalProperties'])
        del value['transcripts'][0]['extra']
        value['transcripts'].reverse()
        self.assertEqual(semantic('deletion-list', value), ['deletion_launch_order'])

    def test_steering_condition_coverage(self):
        self.texts['steering-rules.md'] = self.texts['steering-rules.md'].replace(
            '  | `served` |', '  | `steering` | synthetic variable |\n  | `served` |', 1)
        self.assertIn('condition:steering', runner.required_tags(self.texts))

    def test_compacted_final_twin(self):
        cases, outputs = self.twin_fixture()
        for output in outputs.values():
            output['padding'] = 'x' * 262145
        for case in cases:
            case['steps'][0]['expect'] = runner.expectation(dict(case['steps'][0]['expect'], judge_output=outputs[case['id']]))
        self.assertEqual(runner.twin_problems(cases, outputs), [])
        outputs['full']['verdict']['plain'] = 'red'
        self.assertEqual(runner.twin_problems(cases, outputs),
                         ['short: final not-measured verdict needs a green twin'])

    def test_compacted_trial_record_twin(self):
        cases, outputs = self.twin_fixture()
        record = dict(cases[1]['steps'][0]['expect']['record_steering'], padding='x' * 262145)
        cases[1]['steps'][0]['expect'] = runner.expectation(dict(cases[1]['steps'][0]['expect'], record_steering=record))
        self.assertIn('canonical_sha256', cases[1]['steps'][0]['expect']['record_steering'])
        self.assertEqual(runner.twin_problems(cases, outputs, {'full': record}), [])
        inputs = {c['id']: dict(c['steps'][0]['expect']['judge_input'], padding='x' * 262145)
                  for c in cases}
        for c in cases:
            c['steps'][0]['expect']['judge_input'] = runner.expectation({'input': inputs[c['id']]})['input']
        self.assertEqual(runner.twin_problems(cases, outputs, {'full': record}, inputs), [])
        trials = inputs['full']['trials']
        inputs['full']['trials'] = []
        self.assertEqual(runner.twin_problems(cases, outputs, {'full': record}, inputs),
                         ['short: green twin must launch a counted held trial in its final run'])
        inputs['full']['trials'] = trials
        for c in cases:
            c['steps'][0]['expect']['judge_input'] = inputs[c['id']]
        record['trials'] = []
        self.assertEqual(runner.twin_problems(cases, outputs, {'full': record}),
                         ['short: green twin must launch a counted held trial in its final run'])

    def test_full_runner_timeout(self):
        import ast
        source = ast.parse((KIT.parents[2] / 'scripts/check-draft.py').read_text())
        call = next(node for node in ast.walk(source)
                    if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute)
                    and node.func.attr == 'run' and any(
                        isinstance(arg, ast.List) and any(
                            isinstance(v, ast.Constant) and v.value == 'runner.py'
                            for v in arg.elts) for arg in node.args))
        timeout = next(v.value for v in call.keywords if v.arg == 'timeout')
        expression = compile(ast.Expression(timeout), '<runner timeout>', 'eval')
        self.assertEqual(eval(expression, {'active': KIT}), 900)
        # The 1.3 draft runner takes about 70 s with 724 cases, so it shares the 900 s bound.
        self.assertEqual(eval(expression, {'active': Path('conformance-collection-1.3')}), 900)

    def test_normative_todo(self):
        self.assertEqual(runner.normative_problems({'harness.md': 'complete'}), [])
        self.assertEqual(runner.normative_problems({'harness.md': 'TODO seal'}),
                         ['harness.md: normative text contains TODO'])

    def test_removed_tag(self):
        baseline = runner.coverage_problems(self.texts, self.cases)
        self.assertNotIn('uncovered tag: result:P5', baseline)
        for case in self.cases:
            case['covers'] = [t for t in case['covers'] if t != 'result:P5']
        self.assertEqual(runner.coverage_problems(self.texts, self.cases),
                         sorted(baseline + ['uncovered tag: result:P5'], key=lambda x: (x.startswith('uncovered rule:'), x)))
        print('planted removal: uncovered tag: result:P5')

    def test_limit_rule_coverage(self):
        for case in self.cases:
            case['rules'] = [r for r in case['rules'] if r != 'LS15']
        self.assertNotIn('uncovered rule: LS15', runner.coverage_problems(self.texts, self.cases))
        self.texts['CASES.md'] = self.texts['CASES.md'].replace('- LS15: ', '- Other: ')
        self.assertIn('uncovered rule: LS15', runner.coverage_problems(self.texts, self.cases))
        self.texts['CASES.md'] = self.texts['CASES.md'].replace('- Other: ', '- Other: `LS15` ')
        self.assertIn('uncovered rule: LS15', runner.coverage_problems(self.texts, self.cases))
        self.cases[0]['rules'].append('LS15')
        self.assertNotIn('uncovered rule: LS15', runner.coverage_problems(self.texts, self.cases))

    def test_added_table_row(self):
        baseline = runner.coverage_problems(self.texts, self.cases)
        self.texts['trials.md'] = self.texts['trials.md'].replace(
            '  | `operator_interrupt` |', '  | `planted_row` | trial | synthetic evidence |\n  | `operator_interrupt` |', 1)
        self.assertIn('uncovered tag: row:planted_row', runner.coverage_problems(self.texts, self.cases))
        self.assertNotIn('uncovered tag: row:planted_row', baseline)
        print('planted table row: uncovered tag: row:planted_row')

    def test_digest_and_full_claim(self):
        actual = dict(store={'data': 'x' * 262145}, exit_code=0, judge_output=None)
        stored = runner.expectation(actual)
        self.assertEqual(stored['store']['bytes'], 262156)
        self.assertEqual(runner.differences(stored, actual), [])
        case = dict(id='case-999', steps=[dict(expect=stored)], covers=['synthetic'],
                    claims=[dict(step=1, path='store.data', value=actual['store']['data'])])
        self.assertEqual(runner.checks(case, [actual]), [])
        wrong = copy.deepcopy(stored)
        wrong['store']['canonical_sha256'] = '0' * 64
        self.assertEqual(runner.differences(wrong, actual), ['expect.store'])
        print('planted digest: expect.store: stale expect')

    def test_digest_threshold(self):
        self.assertEqual(runner.expectation({'data': 'x' * 262142})['data'], 'x' * 262142)
        self.assertEqual(runner.expectation({'data': 'x' * 262143})['data']['bytes'], 262145)

    def test_twin_pool(self):
        cases, outputs = self.twin_fixture()
        self.assertEqual(runner.twin_problems(cases, outputs), [])
        repair = cases[1]['steps'][-1]['expect']['judge_input']
        repair['required'][0]['condition'] = 'repaired'
        repair['trials'][0]['condition'] = 'repaired'
        self.assertEqual(runner.twin_problems(cases, outputs),
                         ['short: green twin must launch a counted held trial in its final run'])
        cases[0]['twin_pool'] = 'repaired'
        self.assertEqual(runner.twin_problems(cases, outputs), [])

    def test_subject_configuration(self):
        case = json.loads((KIT / 'cases/case-001/case.json').read_text())
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        with tempfile.TemporaryDirectory(prefix='steering-config-') as temporary:
            root = Path(temporary)
            directory = root / 'cases/case-001'
            directory.mkdir(parents=True)
            (directory / 'case.json').write_text(json.dumps(case))
            path = directory / 'subject.json'
            path.write_text(json.dumps(subject))
            self.assertEqual(common.subject_problems(root), [])
            subject['live']['env']['LIVE_SUBJECT_STEERING'] = '{}'
            path.write_text(json.dumps(subject))
            self.assertEqual(common.subject_problems(root),
                             ['cases/case-001/subject.json: live steering configuration differs from form_config'])
            subject['live']['env']['LIVE_SUBJECT_STEERING'] = json.dumps(case['fixture']['form_config'])
            path.write_text(json.dumps(subject))
            edited = copy.deepcopy(subject)
            config = dict(case['fixture']['form_config'], tool_count=3)
            edited['live']['env']['LIVE_SUBJECT_STEERING'] = json.dumps(config)
            second = directory / 'subject-2.json'
            second.write_text(json.dumps(edited))
            step = copy.deepcopy(case['steps'][0])
            step.update(subject_file='subject-2.json', edits=[dict(form_config=config)])
            case['steps'].append(step)
            (directory / 'case.json').write_text(json.dumps(case))
            self.assertEqual(common.subject_problems(root), [])
            second.write_text(json.dumps(subject))
            self.assertEqual(common.subject_problems(root),
                             ['cases/case-001/subject-2.json: live steering configuration differs from form_config'])
            config = dict(case['fixture']['form_config'], tool_count=1)
            case['fixture']['form_config'] = config
            case['steps'] = case['steps'][:1]
            (directory / 'case.json').write_text(json.dumps(case))
            subject['live']['env']['LIVE_SUBJECT_STEERING'] = json.dumps(config)
            path.write_text(json.dumps(subject))
            self.assertEqual(common.subject_problems(root), [])
            subject['live']['env']['LIVE_SUBJECT_STEERING'] = json.dumps(dict(config, tool_count=True))
            path.write_text(json.dumps(subject))
            self.assertEqual(common.subject_problems(root),
                             ['cases/case-001/subject.json: live steering configuration differs from form_config'])

    def test_listing_instructions_match_form(self):
        case = json.loads((KIT / 'cases/case-001/case.json').read_text())
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        with tempfile.TemporaryDirectory(prefix='steering-instructions-') as temporary:
            root = Path(temporary)
            directory = root / 'cases/case-001'
            directory.mkdir(parents=True)
            path = directory / 'case.json'
            (directory / 'subject.json').write_text(json.dumps(subject))
            listing = directory / 'listing.json'
            expected = ['cases/case-001/listing.json: initialize instructions differ from form_config']
            for config, initialize, problems in [
                ({}, {}, []),
                ({}, {'instructions': ''}, expected),
                ({'instructions': ''}, {'instructions': ''}, []),
                ({'instructions': 'Synthetic service.'}, {}, expected),
                ({'instructions': 'Synthetic service.'}, {'instructions': 'Other.'}, expected),
                ({'instructions': 'Synthetic service.'}, {'instructions': 'Synthetic service.'}, [])]:
                case['fixture']['form_config'] = config
                subject['live']['env']['LIVE_SUBJECT_STEERING'] = json.dumps(config)
                path.write_text(json.dumps(case))
                (directory / 'subject.json').write_text(json.dumps(subject))
                listing.write_text(json.dumps({'initialize': initialize, 'pages': []}))
                self.assertEqual(common.subject_problems(root), problems)

    def test_deferred_coverage(self):
        text = '## Not expressible as a case\n- LS16: Deferred. Record: `docs/plans/example.md`.\n- LS20: Engine test.\n- `driver:isolation`, `driver:cost`: Deferred. Record: `docs/plans/example.md`.\n- `driver:live`: Engine test.\n'
        self.assertEqual(runner.deferred_rules({'CASES.md': text}), ['LS16', 'driver:cost', 'driver:isolation'])
        self.assertEqual(runner.deferred_rules({'CASES.md': text.replace('Record:', 'Reference:')}), [])

    def test_clock_calendar_and_spelling(self):
        import jsonschema
        for kit in (KIT, Path(__file__).resolve().parents[1] / Path(__file__).with_name('current-kitpath.txt').read_text().strip()):
            schema = json.loads((kit / 'schema/case.schema.json').read_text())
            nodes = ([schema['$defs']['seam']] if kit == KIT else
                     [schema['$defs'][kind]['properties']['seams']['items']
                      for kind in ('live', 'live_plan_only', 'live_unset')])
            for node in nodes:
                validator = jsonschema.Draft202012Validator(node)
                for value in ['2026-12-13T00:00:00Z', '2000-02-29T23:59:59Z', '2024-02-29T12:30:01Z']:
                    self.assertEqual(list(validator.iter_errors(dict(name='clock', value=value))), [])
                for value in ['1900-02-29T00:00:00Z', '2026-02-29T00:00:00Z',
                              '2026-04-31T00:00:00Z', '2026-00-01T00:00:00Z',
                              '2026-12-13T24:00:00Z', '2026-12-13T00:60:00Z',
                              '2026-12-13T00:00:60Z', '2026-12-13T00:00:00+00:00',
                              '2026-12-13t00:00:00z', '2026-12-13T00:00:00.0Z',
                              '2026-12-13T00:00:00Z\n']:
                    self.assertFalse(validator.is_valid(dict(name='clock', value=value)), value)

    def test_cap_before_subject_gone_case(self):
        case = json.loads((KIT / 'cases/case-262/case.json').read_text())
        result = runner.case_expects(KIT, case, lambda part: (0, {}))[0]
        row = next(value for path, value in result['store'].items()
                   if path.endswith('/16/observation.json'))
        self.assertEqual([call['fate'] for call in row['calls']],
                         ['forwarded'] * 8 + ['subject_gone', 'cap', 'subject_gone'])
        self.assertEqual(result['call_log'], ['echo_result'] * 8 + ['exit_mid_call'])

    def test_numeric_tombstones(self):
        case = json.loads((KIT / 'cases/case-258/case.json').read_text())
        result = runner.case_expects(KIT, case, lambda part: (0, {}))[-1]
        self.assertEqual([s for s in result['scorecard'] if s.endswith(' deleted')],
                         ['2/transcript.deleted.json deleted', '10/transcript.deleted.json deleted'])

    def test_disclosure_order(self):
        directory = KIT / 'cases/case-237'
        case = json.loads((directory / 'case.json').read_text())
        subject = json.loads((directory / 'subject.json').read_text())
        subject['steering']['live_safe'] = [dict(tool='echo_result', destructive=False),
                                            dict(tool='write_item', destructive=False)]
        subject['steering']['prompts'][0]['acceptable'] = ['echo_error']
        listing = json.loads((directory / 'listing.json').read_text())
        seed = dict(frozen='current', pools=[dict(prompt='find-listing', condition='current',
                    trials=[dict(repeat=5, outcome='held', end='result', cost='0.1',
                                 tier='live', errored_row='model_service')])])
        tables = common.oracle.read_texts(KIT)
        result = common.oracle.expect_step(tables, case['steps'][0], subject, None, listing,
            seed=seed, fixture=case['fixture'], judge=lambda part: (4, {}),
            claude_code=dict(path='/synthetic/claude', digest='0' * 64, version='newer'))
        self.assertEqual(result['record_steering']['disclosures'],
            ['sampling_unknown', 'cost_estimate', 'data_to_model', 'writers_live',
             'p0_until_renamed', 'claude_code_other', 'acceptable_not_forwarded'])
        fixed_texts = (KIT / 'fixed-texts.md').read_text()
        order = ['sampling_unknown', 'cost_estimate', 'data_to_model', 'writers_live',
                 'p0_until_renamed', 'claude_code_other', 'acceptable_not_forwarded']
        expected = [fixed_texts.split('### ' + code + '\n', 1)[1].split('```text\n', 1)[1]
                    .split('\n```', 1)[0] for code in order]
        self.assertEqual(result['scorecard'][:7], expected)

    def test_absent_tools_across_sets(self):
        for name in ['case-260', 'case-261']:
            with self.subTest(name=name):
                case = json.loads((KIT / 'cases' / name / 'case.json').read_text())
                result = runner.case_expects(KIT, case, lambda part: (4, {}))[-1]
                self.assertEqual(result['record_steering']['stop'],
                                 dict(kind='prompt_tool_absent', prompt='find-listing', tool='absent_a'))
                self.assertEqual(result['report']['steering']['trials'], 0)

    def test_instructions_repair(self):
        case = json.loads((KIT / 'cases/case-259/case.json').read_text())
        directory = KIT / 'cases/case-259'
        listing = json.loads((directory / 'listing.json').read_text())
        tables = common.oracle.read_texts(KIT)
        served = common.oracle.served_list(listing, tables)
        self.assertIsNotNone(served['instructions'])
        driver = case['fixture']['form_config']['driver']
        capture = common.oracle.load_capture(KIT, driver['capture'], driver['edits'])
        context = next(line['response']['response']['response'] for line in capture['control']
                       if line['request'] == 'get_context_usage')
        self.assertEqual(context['mcpInstructions'], [{'serverName': 'service'}])
        result = runner.case_expects(KIT, case, lambda part: (0, {}))[-1]
        self.assertEqual(result['report']['steering']['stop'], 'completed')
        self.assertEqual(result['report']['steering']['trials'], 1)
        self.assertEqual(result['record_steering']['trials'][0]['outcome'], 'held')
        self.assertIsNone(result['record_steering']['trials'][0]['errored_row'])

    def test_twin_pool_schema(self):
        import jsonschema
        validator = jsonschema.Draft202012Validator(json.loads((KIT / 'schema/case.schema.json').read_text()))
        case = json.loads((KIT / 'cases/case-013/case.json').read_text())
        self.assertTrue(validator.is_valid(case))
        case['twin_pool'] = 'anything'
        self.assertEqual([(e.validator, list(e.path)) for e in validator.iter_errors(case)],
                         [('const', ['twin_pool'])])
        case['twin_pool'] = 'repaired'
        case['twin'] = None
        self.assertEqual([(e.validator, list(e.path)) for e in validator.iter_errors(case)],
                         [('type', ['twin'])])


    def test_subject_configuration_stays_in_case(self):
        case = json.loads((KIT / 'cases/case-001/case.json').read_text())
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        with tempfile.TemporaryDirectory(prefix='steering-reference-') as temporary:
            outer = Path(temporary)
            root = outer / 'kit'
            directory = root / 'cases/case-001'
            directory.mkdir(parents=True)
            case_path = directory / 'case.json'
            case_path.write_text(json.dumps(case))
            (directory / 'subject.json').write_text(json.dumps(subject))
            foreign = (outer / 'foreign.json').resolve()
            foreign.write_text(json.dumps(subject))
            self.assertEqual(common.subject_problems(root), [])
            case['steps'][0]['subject_file'] = '../../../foreign.json'
            case_path.write_text(json.dumps(case))
            reads = []
            original_read = Path.read_text
            def observed_read(path, *args, **kwargs):
                if path.resolve() == foreign:
                    reads.append('foreign.json')
                return original_read(path, *args, **kwargs)
            with mock.patch.object(Path, 'read_text', observed_read):
                problems = common.subject_problems(root)
            self.assertEqual(reads, [])
            self.assertEqual(problems, [
                'cases/case-001/case.json: subject file is outside its case'])



if __name__ == '__main__':
    unittest.main()
