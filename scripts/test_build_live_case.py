"""Controls for judgment-only case assembly, with a real sealed judge."""
import copy
import importlib.util
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]


def module(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / (name + '.py'))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


builder = module('build-live-case')
coverage = module('live-coverage')


class DerivationControls(unittest.TestCase):
    def fixture(self, number=101):
        examples = builder.KIT / 'examples'
        return (builder.ids.load(examples / ('subject-file-' + str(number + 3) + '.json')),
                builder.ids.load(examples / ('stated-plan-' + str(number) + '.json')))

    def assert_derivation_field(self, subject, plan, field, expected):
        # The scripts supply the plan's unrelated arithmetic and actual digests.
        # The field under test is literal; the kit re-derives it independently.
        common = module_from_path('derivation_controls_common', builder.KIT / 'common.py')
        with tempfile.TemporaryDirectory(prefix='pql-derivation-') as tmp:
            root = Path(tmp)
            path = root / 'subject.json'
            builder.write(path, subject)
            (root / subject['seed']).mkdir()
            computations = builder.plans.gather(subject, 'computation')
            sync = subject['live']['sync']
            if isinstance(sync, dict) and sync['seed_records'] is not None:
                computations.append(sync['seed_records'])
            files = {f for group in builder.plans.gather(subject, 'declared_files') for f in group}
            files.update(c['argv'][0] for c in computations if not c['argv'][0].startswith('/'))
            for name in files | {'artifact'}:
                artifact = root / name
                artifact.parent.mkdir(parents=True, exist_ok=True)
                artifact.write_bytes(b'synthetic artifact')
            artifact = root / 'artifact'
            plan = builder.plans.build(path, request='grade', scope=plan['scope'], nonce='0' * 32,
                                       binary=artifact, relay=artifact)
            plan[field] = expected
            builder.write(root / 'plan.json', plan)
            with patch.object(common, 'PLAN_DERIVATIONS', {'plan.json': 'subject.json'}):
                self.assertEqual(common.plan_derivation(root), [])

    def test_exclusions_use_table_probe_order(self):
        subject, _ = self.fixture()
        names = [('byte_bound', None), ('exit_codes', None), ('store_unchanged', None),
                 ('determinism', None), ('source_label', 'remote'), ('source_label', 'store'),
                 ('error_path', 'key_unset'), ('error_path', 'canary_bad_key'),
                 ('error_path', 'injected_429'), ('error_path', 'injected_5xx'),
                 ('error_path', 'closed_port'), ('mcp', 'call'), ('mcp', 'invalid'),
                 ('mcp', 'recovers'), ('mcp', 'bounding'), ('mcp', 'forced_budget'),
                 ('sync', 'run'), ('sync', 'list'), ('sync', 'search'), ('sync', 'nonsense'),
                 ('sync', 'count'), ('sync', 'completeness'), ('sync', 'enumeration')]
        entry = {'words': ['list']}
        removed = [dict(family=f, probe=p, dimension='execution', runbook=None,
                        entries=[entry]) for f, p in reversed(names)]
        info = dict(declared=[entry], removed=removed, gaps=[], destructive_tools=[])
        listed = builder.exclusions_listed(subject, info, [])
        self.assertEqual([(r['family'], r['probe']) for r in listed['entries'][0]['checks']], names)

    def test_placeholder_remote_effect_is_record_string(self):
        subject = builder.ids.load(builder.PROFILES / 'mcp.json')
        tool = subject['live']['mcp']['tools'][0]
        tool['remote_effect'] = {'placeholder': 'State the remote effect.'}
        for migration in (False, True):
            with self.subTest(migration=migration):
                if migration:
                    implementation = module('migrate-collection-1.5')
                    result = implementation.hints_listed(subject, {'input': {'form': 'synthetic'}}, True)
                else:
                    result = builder.hints_listed(subject, 'synthetic', None)
                row = next(r for r in result['tools'] if r['tool'] == tool['name'])
                self.assertEqual(row['remote_effect'], 'placeholder')
                self.assertFalse(row['contradicts'])
                tool['remote_effect'] = 'none'
                if migration:
                    filled = implementation.hints_listed(subject, {'input': {'form': 'synthetic'}}, True)
                else:
                    filled = builder.hints_listed(subject, 'synthetic', None)
                self.assertEqual(filled['tools'][0]['remote_effect'], 'none')
                tool['remote_effect'] = {'placeholder': 'State the remote effect.'}

    def test_sync_credit_requires_pin_marker_or_enumeration(self):
        for pinned, marker, enumeration in ((False, False, False), (True, False, False),
                                            (False, True, False), (False, False, True)):
            with self.subTest(pinned=pinned, marker=marker, enumeration=enumeration):
                subject, plan = self.fixture()
                subject['live']['runbooks'] = []
                subject['live']['modes'] = []
                subject['live']['mcp']['output_budget'] = 'none'
                sync = subject['live']['sync']
                if not pinned:
                    sync['requests'] = 'not_pinned'
                if not marker:
                    sync['end_marker'] = None
                if not enumeration:
                    sync['enumeration'] = None
                # Every record reader resolves to the excluded list, so none
                # of list/search/nonsense/count may invent a gap without a pin.
                for member in ('search', 'count'):
                    sync[member]['words'] = ['list']
                    sync[member]['store_only_args'] = sync['list']['store_only_args']
                gaps = (['response-correctness'] if pinned else []) + ['provenance-honesty']
                if marker or enumeration:
                    gaps += ['completeness-signaling']
                self.assert_derivation_field(subject, plan, 'gaps', gaps)

    def test_store_placement_ignores_store_backed_fact(self):
        subject, plan = self.fixture(100)
        subject['facts']['store_backed'] = False
        subject['commands'][0].update({'class': 'safe', 'writes': True})
        self.assert_derivation_field(subject, plan, 'gaps',
                                     ['graceful-failure', 'robustness', 'determinism', 'side-effect-integrity'])

    def test_canary_notice_follows_required_arm(self):
        for local_placeholder, excluded_args, short_form in ((True, False, False),
                                                            (False, True, False),
                                                            (False, False, True)):
            with self.subTest(local_placeholder=local_placeholder, excluded_args=excluded_args,
                              short_form=short_form):
                subject, plan = self.fixture(100)
                entry = dict(subject['live']['commands'][0], words=['read'],
                             calls={'min': 1, 'max': 1}, cost_per_call='0')
                del entry['must_not_run']
                subject['commands'].append(dict(subject['commands'][1], words=['read']))
                subject['live']['commands'].append(entry)
                if local_placeholder:
                    entry['local_writes'] = {'placeholder': 'State whether the store is written.'}
                if excluded_args:
                    entry['live_args'] = ['nested']
                    subject['commands'].append(dict(subject['commands'][1], words=['read', 'nested']))
                    nested = dict(subject['live']['commands'][0], words=['read', 'nested'])
                    subject['live']['commands'].append(nested)
                if short_form:
                    subject['live']['credentials'][0]['form']['length'] = 14
                notices = ['discovery_no_upstream', 'stop_other_users']
                if not excluded_args:
                    notices.append('canary_failed_login')
                self.assert_derivation_field(subject, plan, 'notices', notices)


def module_from_path(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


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

    def test_cause_tags_follow_each_half(self):
        for name, cause in [('run-replay-diverged', 'replay_diverged'),
                            ('cli-deflate-unusable', 'recording_unusable')]:
            with self.subTest(name=name):
                spec = builder.ids.load(builder.SPECS / (name + '.json'))
                tag = 'cause:' + cause
                if tag not in spec['covers']:
                    spec['covers'].append(tag)
                live, replay = self.build(spec)
                self.assertNotIn(tag, live['covers'])
                self.assertIn(tag, replay['covers'])

    def test_cause_tag_kept_on_both_halves(self):
        spec = builder.ids.load(builder.SPECS / 'run-order-bypass-over-budget.json')
        live, replay = self.build(spec)
        for case in (live, replay):
            self.assertIn('cause:record_key_unexplained', case['covers'])

    def test_cause_tag_absent_from_both_halves_refused(self):
        spec = builder.ids.load(builder.SPECS / 'run-order-bypass-over-budget.json')
        self.build(spec)
        spec['covers'].append('cause:host_slow')
        with self.assertRaisesRegex(ValueError, 'cause tag not shown by either case: cause:host_slow'):
            self.build(spec)

    def test_rebuild_identical(self):
        cases = self.build()
        self.assertEqual([c['id'] for c in cases], ['case-001', 'case-002'])
        before = self.snapshot()
        self.build()
        self.assertEqual(before, self.snapshot())

    def test_subject_version_15_live_and_replay(self):
        self.spec['patch'].append(dict(op='replace', path='/subject_file_version', value='1.5'))
        for case in self.build():
            subject = builder.ids.load(self.root / 'cases' / case['id'] / 'subject.json')
            self.assertEqual(subject['subject_file_version'], '1.5')
            self.assertEqual(case['expect']['standing'], 'none')
            self.assertEqual(case['expect']['report']['standing'], 'none')

    def test_report_version_and_members(self):
        for case in self.build():
            with self.subTest(mode=case['input']['mode']):
                report = case['expect']['report']
                self.assertEqual(report['report_version'], '6')
                self.assertEqual(set(report), {'report_version', 'host', 'standing',
                    'baseline_standing', 'mode', 'live', 'refusal', 'listed', 'rules', 'offline'})
                self.assertEqual(set(report['listed']), {'probes', 'refusals', 'rows', 'hints', 'exclusions', 'masks', 'stdin'})
                self.assertIsNotNone(report['live'])
                self.assertEqual(set(report['live']), {'grade_id', 'summary'})
                builder.validate(report, 'json-report.schema.json')

    def test_refused_report_version_and_members(self):
        self.spec.update(refusal={'rule': 'QL10', 'cause': 'live_declarations_missing'},
                         outcomes={})
        self.spec['patch'].append({'op': 'remove', 'path': '/live'})
        case, = self.build()
        report = case['expect']['report']
        self.assertEqual({k: v for k, v in report.items() if k not in ('rules', 'offline')}, {'report_version': '6', 'host': 'not_determined',
            'standing': 'not_determined', 'baseline_standing': None,
            'mode': 'live', 'live': None, 'listed': None,
            'refusal': {'rule': 'QL10', 'cause': 'live_declarations_missing'}})

    def test_early_steering_report_member(self):
        self.spec.update(scope=['steering'],
            refusal={'rule': 'QL10', 'cause': 'live_declarations_missing'}, outcomes={})
        self.spec['patch'].append({'op': 'replace', 'path': '/live/origin',
                                   'value': {'placeholder': 'origin'}})
        case, = self.build()
        report = case['expect']['report']
        self.assertIn('steering', report)
        self.assertIsNone(report['steering'])
        self.assertIsNone(report['live'])
        self.spec.update(mode='replay', recording='known-good-list', approval='not_needed',
                         refusal={'rule': 'QL1', 'cause': 'mode_usage'})
        case, = self.build()
        self.assertEqual(case['expect']['report']['mode'], 'replay')
        self.assertNotIn('steering', case['expect']['report'])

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
        with self.assertRaisesRegex(ValueError, 'named must select a non-held check'):
            self.build()

    def test_named_nonheld(self):
        self.spec['outcomes']['discovery'] = {'not_held': 'predicate'}
        self.spec['outcomes']['bare'] = {'not_held': 'predicate'}
        self.spec['named'] = 'bare'
        self.assertIsNotNone(self.build()[0]['named_check'])
        self.spec['outcomes']['bare'] = {'not_observed': 'precondition_unmet', 'cause': 'remote_failed'}
        self.assertIsNotNone(self.build()[0]['named_check'])
        for absent in ('exit_codes/list', 'absent'):
            self.spec['named'] = absent
            with self.assertRaisesRegex(ValueError, 'named must select a non-held check'):
                self.build()

    def test_source_store_words(self):
        self.spec['patch'].append(dict(op='replace', path='/live/commands/0/network_down', value='store'))
        subject, rows, _ = builder.enumerate_spec(self.spec)
        remote, store = [r for r in rows if r['family'] == 'source_label' and r['preimage']['invocation']['words'] == ['list']]
        self.assertEqual(store['preimage']['invocation'], remote['preimage']['invocation'])
        keys = builder.invocation_keys(subject, rows, self.spec['observations'])
        self.assertEqual([k['words'] for k in keys if k.get('family') == 'source_label'], [['list'], ['list']])

    def test_once_writer_shared_invocation(self):
        for mode in ('live', 'replay'):
            subject, _, _ = builder.enumerate_spec(self.spec, mode)
            writer = subject['live']['commands'][4]
            writer['remote_safe'] = 'once'
            writer['live_args'] = ['--grade=literal']
            rows = builder.required.build(subject, mode, directory=builder.ASSETS,
                                          observations=self.spec['observations'])
            keys = builder.invocation_keys(subject, rows, self.spec['observations'])
            selected = [k for k in keys if k.get('words', [])[:1] == ['create'] and k['family'] != 'discovery']
            self.assertEqual(selected, [
                dict(kind='probe', family=f, probe=p,
                     words=['create', '--grade=literal', '--grade={PER_GRADE}'], occurrence=1)
                for f, p in [('byte_bound', None), ('error_path', 'key_unset'),
                             ('error_path', 'canary_bad_key'), ('error_path', 'closed_port')]])
            shared = [r for r in rows if r['selector'] in
                      ('byte_bound/create', 'exit_codes/create', 'store_unchanged/create')]
            self.assertEqual(len(shared), 3)
            self.assertEqual([r['targets'][0] for r in shared],
                             [dict(kind='invocation', id=shared[0]['id'], tier=mode)] * 3)
            # If bounding is not required, execution owns the forwarded run.
            subject['commands'][4]['byte_bound'] = None
            rows = builder.required.build(subject, mode, directory=builder.ASSETS,
                                          observations=self.spec['observations'])
            keys = builder.invocation_keys(subject, rows, self.spec['observations'])
            forwarded = [k for k in keys if k.get('words', [])[:1] == ['create']
                         and k['family'] not in ('error_path', 'discovery')]
            self.assertEqual([k['family'] for k in forwarded], ['exit_codes'])

    def test_once_writer_runbook_invocation(self):
        spec = builder.ids.load(builder.SPECS / 'writers-once-runbook-step.json')
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                subject, rows, _ = builder.enumerate_spec(spec, mode)
                invocations = builder.invocation_keys(subject, rows, spec['observations'])
                selected = [k for k in invocations if k.get('words', [])[:1] == ['create']
                            and k.get('family') != 'discovery']
                self.assertEqual(selected, [
                    dict(kind='probe', family='error_path', probe=p,
                         words=['create', '--grade={PER_GRADE}'], occurrence=1)
                    for p in ('key_unset', 'canary_bad_key', 'closed_port')
                ] + [dict(kind='step', runbook='writes', step='create-once', position=1,
                          words=['create', '--grade={PER_GRADE}'], env=[])])

    def test_once_writer_evidence_has_own_invocation_ids(self):
        spec = builder.ids.load(builder.SPECS / 'writers-once-declared-runs-once.json')
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                subject, rows, _ = builder.enumerate_spec(spec, mode)
                before = copy.deepcopy(rows)
                evidence = builder.outcomes(rows, spec['outcomes'])
                shared = [r for r in rows if r['selector'] in
                          ('byte_bound/create', 'exit_codes/create', 'store_unchanged/create')]
                self.assertEqual(len(shared), 3)
                self.assertEqual(len({r['id'] for r in shared}), 3)
                for row in shared:
                    actual = next(e for e in evidence if e['check_id'] == row['id'])
                    self.assertEqual(actual['targets'], [
                        dict(t, id=row['id']) if t['kind'] == 'invocation' else t
                        for t in row['targets']])
                self.assertEqual(rows, before)
                forwarded = [k for k in builder.invocation_keys(subject, rows, spec['observations'])
                             if k.get('words', [])[:1] == ['create']
                             and k['family'] not in ('error_path', 'discovery')]
                self.assertEqual(forwarded, [dict(kind='probe', family='byte_bound', probe=None,
                    words=['create', '--grade={PER_GRADE}'], occurrence=1)])

    def test_seed_and_computations_from_assets(self):
        spec = builder.ids.load(builder.SPECS / 'sync-seed-before-responses.json')
        subject, rows, _ = builder.enumerate_spec(spec)
        expected = builder.required.build(subject, directory=builder.ASSETS,
                                          observations=spec.get('observations'))
        self.assertEqual(rows, expected)
        seed = builder.ASSETS / 'sync-seed-overlap/.local/share/live-subject/store.json'
        result = subprocess.run([str(builder.ASSETS / 'computations/seed-records.sh'), str(seed)],
                                capture_output=True, text=True, check=True, env={'PATH': ''})
        self.assertEqual(json.loads(result.stdout), [
            dict(key='a', field='Old'), dict(key='x', field='Xenon'), dict(key='y', field='Yarrow')])
        self.assertTrue(any(r['preimage']['seed'] for r in rows))
        path = self.root / 'subject.json'
        builder.write(path, subject)
        plan = builder.stated_plan(path, spec, self.binary)
        self.assertEqual(plan['digests']['seed'], rows[0]['preimage']['seed'])
        script = builder.ASSETS / 'computations/seed-records.sh'
        self.assertIn(hashlib.sha256(script.read_bytes()).hexdigest(),
                      plan['digests']['computations'])


    def test_assembly_copies_seed_bytes(self):
        subject, _, _ = builder.enumerate_spec(self.spec)
        builder.assemble_assets(self.root, subject)
        copied = self.root / 'empty-store/.local/share/live-subject/store.json'
        self.assertEqual(copied.read_bytes(), b'{"end":true,"records":[],"source":"remote"}')
        self.assertFalse(copied.is_symlink())
        path = self.root / 'subject.json'
        builder.write(path, subject)
        plan = builder.stated_plan(path, self.spec, self.binary)
        self.assertIsInstance(plan['digests']['seed'], str)
        copied.write_bytes(b'changed')
        self.assertEqual((builder.ASSETS / 'empty-store/.local/share/live-subject/store.json').read_bytes(),
                         b'{"end":true,"records":[],"source":"remote"}')

    def test_assembly_copies_computation(self):
        subject = {'seed': None, 'live': {'sync': {'seed_records':
                   {'argv': ['computations/seed-records.sh']}}}}
        original = (builder.ASSETS / 'computations/seed-records.sh').read_bytes()
        builder.assemble_assets(self.root, subject)
        copied = self.root / 'computations/seed-records.sh'
        self.assertEqual(copied.read_bytes(), original)
        self.assertFalse(copied.is_symlink())
        self.assertEqual(copied.stat().st_mode & 0o111, 0o111)
        copied.write_bytes(b'changed')
        self.assertEqual((builder.ASSETS / 'computations/seed-records.sh').read_bytes(), original)

    def test_assembly_rejects_escaping_paths(self):
        builder.assemble_assets(self.root, {'seed': 'empty-store'})
        for name in ('../outside', '/outside'):
            with self.subTest(name=name), self.assertRaisesRegex(ValueError, 'asset path must stay inside assembly'):
                builder.assemble_assets(self.root, {'seed': name})

    def test_assembly_rejects_linked_computation(self):
        assets = self.root / 'assets'
        assets.mkdir()
        (assets / 'run').write_bytes(b'synthetic computation')
        subject = {'computation': {'argv': ['run']}}
        with patch.object(builder, 'ASSETS', assets):
            builder.assemble_assets(self.root / 'good', subject)
            self.assertEqual((self.root / 'good/run').read_bytes(), b'synthetic computation')
            (assets / 'linked').symlink_to('run')
            with self.assertRaisesRegex(ValueError, 'asset is not a regular file'):
                builder.assemble_assets(self.root / 'bad', {'computation': {'argv': ['linked']}})
        self.assertFalse((self.root / 'bad/linked').exists())

    def test_plan_only_no_record_or_judge(self):
        self.spec['plan_only'] = True
        self.spec['outcomes'] = {}  # No collector or judge observations exist.
        from unittest.mock import patch
        with patch.object(builder, 'judge', side_effect=AssertionError('judge ran')):
            cases = self.build()
        self.assertEqual(len(cases), 1)
        case = cases[0]
        self.assertTrue(case['input']['live']['plan_only'])
        self.assertEqual(case['expect']['exit_code'], 6)
        self.assertEqual(case['expect']['rule'], 'QL26')
        self.assertEqual(case['kind'], 'derivation-only')
        self.assertIsNone(case['input']['live']['replay_twin'])
        summary = case['expect']['report']['live']['summary']
        self.assertIsNotNone(summary['plan'])
        self.assertEqual({k: v for k, v in summary.items() if k != 'plan'},
            dict(recording_digest=None, complete=False, families=[], authored=dict(judged=0, not_measured=0),
                 behaviours=[], exchanges=[], refusals=[], refusals_not_kept=0, cost_report=None))
        self.assertEqual(sorted(p.name for p in (self.root / 'cases/case-001').iterdir()),
                         ['case.json', 'plan.json', 'subject.json'])

    def test_plan_only_removes_old_record_and_twin(self):
        live, twin = self.build()
        self.spec['plan_only'] = True
        self.build()
        self.assertFalse((self.root / 'cases' / twin['id']).exists())
        self.assertEqual(sorted(p.name for p in (self.root / 'cases' / live['id']).iterdir()),
                         ['case.json', 'plan.json', 'subject.json'])

    def test_live_only_fields(self):
        self.spec['plan_only'] = True
        self.build()
        self.spec.update(mode='replay', recording='known-good-list')
        with self.assertRaisesRegex(ValueError, 'plan_only requires live mode'):
            self.build()
        self.spec.update(mode='live', plan_only=False, unset=['LIVE_SUBJECT_API_KEY'])
        self.build()
        self.spec['plan_only'] = True
        with self.assertRaisesRegex(ValueError, 'unset requires a live grade'):
            self.build()
        self.spec.update(mode='replay', plan_only=False)
        with self.assertRaisesRegex(ValueError, 'unset requires a live grade'):
            self.build()

    def test_unset_switches_and_account_home(self):
        self.spec['unset'] = ['LIVE_SUBJECT_API_KEY']
        self.spec['switches'] = ['plain', {'fault_when': [{'match': {}, 'skip': 2, 'first_n': 1, 'status': 401}]}]
        self.spec['seams'].append(dict(name='account-home', value='{ACCOUNT_HOME}'))
        live, replay = self.build()
        self.assertEqual(live['input']['live']['unset'], ['LIVE_SUBJECT_API_KEY'])
        self.assertEqual(live['input']['live']['switches'], self.spec['switches'])
        self.assertEqual(live['input']['live']['seams'][-1], dict(name='account-home', value='{ACCOUNT_HOME}'))
        subject = builder.ids.load(self.root / 'cases' / live['id'] / 'subject.json')
        self.assertNotIn('LIVE_SUBJECT_ACCOUNT_HOME', subject['live']['env'])
        self.assertEqual(replay['input']['live']['seams'], [dict(name='account-home', value='{ACCOUNT_HOME}')])

    def test_twin_keeps_only_shared_seams(self):
        self.spec['seams'] = [dict(name=n, value=v) for n, v in [
            ('account-home', '{ACCOUNT_HOME}'), ('known-fast', 'over'),
            ('tls-root', 'root.pem'), ('tls-verify-fail', 'true'),
            ('exchange-bound', '1024'), ('relay-stop', '1')]]
        live, replay = self.build()
        self.assertEqual(live['input']['live']['seams'][1:], self.spec['seams'])
        self.assertEqual(replay['input']['live']['seams'], self.spec['seams'][:2])

    def test_unknown_form_and_account_env(self):
        self.build()
        self.spec['form'] = 'netform_prints_response_part'
        with self.assertRaisesRegex(ValueError, 'unknown live form'):
            self.build()
        self.spec['form'] = 'prints_response_part'
        self.build()
        self.spec['patch'].append(dict(op='add', path='/live/env/LIVE_SUBJECT_ACCOUNT_HOME', value='{ACCOUNT_HOME}'))
        with self.assertRaisesRegex(ValueError, 'belongs in the account-home seam'):
            self.build()

    def test_writer_store_only_args(self):
        self.build()
        writer = '/live/commands/4'  # create: remote_effect writes, store_only_args null
        self.spec['patch'].append(dict(op='test', path=writer + '/remote_effect', value='writes'))
        self.build()
        for value in (['--local'], []):
            spec = copy.deepcopy(self.spec)
            spec['patch'].append(dict(op='replace', path=writer + '/store_only_args', value=value))
            with self.assertRaisesRegex(ValueError, 'QL12 rejects store_only_args on a writer'):
                self.build(spec)
        spec['patch'][-1]['value'] = ['--local']
        spec.update(rejected_subject_file='QL10', rules=['QL10'], outcomes={})
        with self.assertRaisesRegex(ValueError, 'QL12 rejects store_only_args on a writer'):
            self.build(spec)
        spec.update(rejected_subject_file='QL12', rules=['QL12'])
        case, = self.build(spec)
        self.assertEqual(case['expect']['rule'], 'QL12')

    def test_rejected_subject_file(self):
        from unittest.mock import patch
        self.spec.update(rejected_subject_file='QL10', rules=['QL10'], outcomes={})
        self.spec['patch'].append(dict(op='replace', path='/live/base_path', value='not-absolute'))
        with patch.object(builder, 'stated_plan', side_effect=AssertionError('plan ran')), patch.object(builder, 'judge', side_effect=AssertionError('judge ran')):
            cases = self.build()
        self.assertEqual(len(cases), 1)
        case = cases[0]
        self.assertEqual(case['kind'], 'derivation-only')
        self.assertEqual(case['expect']['exit_code'], 2)
        self.assertEqual(case['expect']['rule'], 'QL10')
        self.assertIsNone(case['expect']['report']['refusal'])
        self.assertIsNone(case['expect']['report']['live'])
        self.assertIsNone(case['input']['live']['plan'])
        self.assertIsNone(case['input']['live']['replay_twin'])
        self.assertEqual(case['invocations'], [])
        self.assertEqual(sorted(p.name for p in (self.root / 'cases' / case['id']).iterdir()), ['case.json', 'subject.json'])

    def test_rejected_subject_file_guard(self):
        self.spec.update(rejected_subject_file='QL10', rules=['QL10'], outcomes={})
        self.spec['patch'].append(dict(op='replace', path='/live/base_path', value='not-absolute'))
        self.build()
        self.spec['rules'] = []
        with self.assertRaisesRegex(ValueError, 'must name a rejecting clause in rules'):
            self.build()
        self.spec['rules'] = ['QL10']
        self.spec['plan_only'] = True
        with self.assertRaisesRegex(ValueError, 'cannot have refusal, plan, baseline or twin'):
            self.build()

    def test_derived_coverage_tags(self):
        self.spec['outcomes']['bare'] = {'not_observed': 'precondition_unmet', 'cause': 'remote_failed'}
        self.assertIn('term:covered_exchange:remote', self.build()[0]['covers'])
        for cause in ('remote_refused', 'derived_credential_refused'):
            self.spec['outcomes']['bare']['cause'] = cause
            self.assertIn('term:covered_exchange:remote', self.build()[0]['covers'])
        self.spec['outcomes']['bare']['cause'] = 'remote_state_differs'
        self.assertIn('term:covered_exchange:4xx', self.build()[0]['covers'])
        for cause, rule in [('identity_check', 'QL10'), ('nonce_consumed', 'QL27'), ('copy_changed', 'QL29'), ('recording_location', 'QL24')]:
            for occurrence in (1, 2):
                self.spec['refusal'] = dict(rule=rule, cause=cause, occurrence=occurrence)
                self.assertIn(f'refusal:{cause}:{occurrence}', self.build()[0]['covers'])
        self.spec['refusal'] = dict(rule='QL11', cause='key_missing')
        self.assertIn('refusal:key_missing', self.build()[0]['covers'])
        self.spec.update(refusal=None, plan_only=True, outcomes={})
        self.assertIn('refusal:plan_only', self.build()[0]['covers'])

    def test_deflate_unusable_case(self):
        source = builder.ids.load(builder.SPECS / 'cli-deflate-unusable.json')
        live, replay = self.build(source)
        for case in (live, replay):
            summary = case['expect']['report']['live']['summary']
            self.assertFalse(summary['complete'])
            self.assertIsNone(summary['recording_digest'])
        summary = replay['expect']['report']['live']['summary']
        self.assertEqual(summary['exchanges'], [])
        self.assertEqual(summary['refusals'], [])
        self.assertIsNone(summary['cost_report'])
        data = builder.ids.load(self.root / 'cases' / replay['id'] / 'input.json')
        self.assertTrue(data['evidence'])
        discovery = next(e for e in data['evidence'] if e['check_id'] == next(r['id'] for r in data['required'] if r['dimension'] == 'discoverability'))
        self.assertEqual(len(discovery['targets']), 1)
        self.assertEqual({(e['outcome'], e['reason']) for e in data['evidence']},
                         {('not_observed', 'input_missing')})
        self.assertEqual(replay['live_expect']['causes'],
                         sorted([dict(check_id=e['check_id'], cause='recording_unusable')
                                 for e in data['evidence']], key=lambda r: r['check_id']))

    def test_causes_sorted_by_check_id(self):
        self.spec['outcomes'] = {selector: dict(not_observed='input_missing', cause='recording_unusable')
                                 for selector in self.spec['outcomes']}
        for case in self.build():
            causes = case['live_expect']['causes']
            self.assertGreater(len(causes), 1)
            self.assertEqual(causes, sorted(causes, key=lambda row: row['check_id']))

    def test_unusable_replay_exemption(self):
        self.spec['replay'] = dict(exempt='unusable', outcomes=self.spec['outcomes'])
        self.build()
        self.spec['replay']['exempt'] = 'unusable_or_incomplete'
        with self.assertRaisesRegex(ValueError, 'unknown QT6 replay exemption'):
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
            self.spec.update(approval='reused', refusal={'rule': 'QL27', 'cause': 'nonce_consumed', 'occurrence': 1})
            cases = self.build()
            self.assertEqual(len(cases), 1)
            self.assertIsNone(cases[0]['input']['live']['replay_twin'])
            self.assertEqual(cases[0]['kind'], 'derivation-only')
            self.assertEqual(sorted(p.name for p in (self.root / 'cases/case-001').iterdir()), ['case.json', 'plan.json', 'subject.json'])
            self.assertEqual(sorted(p.name for p in (self.root / 'cases').iterdir()), ['case-001'])
            self.root = previous

    def test_refusal_rows(self):
        self.build()
        from unittest.mock import patch
        rows = [
            ({'rule': 'QL11', 'cause': 'key_missing'}, 2, 'not_determined', False, False),
            ({'rule': 'QL58', 'cause': 'unknown_mode'}, 64, 'not_determined', False, False),
            ({'rule': 'QL29', 'cause': 'relay_unusable'}, 70, 'none', False, False),
            ({'rule': 'QL27', 'cause': 'approval_declined'}, 2, 'none', True, False),
            ({'rule': 'QL10', 'cause': 'identity_check', 'occurrence': 1}, 2, 'not_determined', False, False),
            ({'rule': 'QL10', 'cause': 'identity_check', 'occurrence': 2}, 2, 'none', True, True),
            ({'rule': 'QL24', 'cause': 'recording_location', 'occurrence': 1}, 2, 'none', True, False),
            ({'rule': 'QL24', 'cause': 'recording_location', 'occurrence': 2}, 2, 'none', True, True),
        ]
        self.spec['outcomes'] = {}
        for refusal, code, standing, plan, identity in rows:
            with self.subTest(refusal=refusal), patch.object(builder, 'judge', side_effect=AssertionError('judge ran')):
                self.spec['refusal'] = refusal
                cases = self.build()
                self.assertEqual(len(cases), 1)
                case = cases[0]
                self.assertEqual(set(case['expect']), {'exit_code', 'rule', 'report'})
                self.assertEqual(case['expect']['exit_code'], code)
                report = case['expect']['report']
                self.assertEqual(report['standing'], standing)
                self.assertEqual(report['host'], 'not_determined' if standing == 'not_determined' else
                                 {'os_version': None, 'os_build': None, 'arch': None})
                self.assertIsNone(report['baseline_standing'])
                self.assertEqual(report['refusal'], {k: refusal[k] for k in ('rule', 'cause')})
                self.assertEqual(case['live_expect']['refusal'], report['refusal'])
                self.assertEqual(sorted(p.name for p in (self.root / 'cases' / case['id']).iterdir()),
                                 ['case.json', 'plan.json', 'subject.json'] if plan else ['case.json', 'subject.json'])
                self.assertIsNone(case['input']['live']['replay_twin'])
                self.assertEqual(case['input']['live']['approval'], self.spec['approval'] if plan else 'not_needed')
                self.assertEqual(case['input']['live']['plan'], 'plan.json' if plan else None)
                if plan:
                    summary = report['live']['summary']
                    self.assertIsNotNone(summary['plan'])
                    self.assertEqual(summary['cost_report'],
                        {'calls': [{'target': {'engine': 'identity_check'}, 'calls': 1, 'cost': '0'}],
                         'total_calls': 1, 'total_cost': '0', 'overruns': [], 'bypass_counted': False} if identity else None)
                else:
                    self.assertIsNone(report['live'])
        self.spec.update(mode='replay', recording='known-good-list', refusal={'rule': 'QL29', 'cause': 'relay_bind'})
        self.assertIsNone(self.build()[0]['expect']['report']['live'])

    def test_refusal_selection_guards(self):
        self.spec['refusal'] = {'rule': 'QL10', 'cause': 'identity_check', 'occurrence': 2}
        self.build()
        for occurrence in (None, 0, 3, True):
            self.spec['refusal']['occurrence'] = occurrence
            with self.assertRaisesRegex(ValueError, 'refusal requires an in-range occurrence'):
                self.build()
        del self.spec['refusal']['occurrence']
        with self.assertRaisesRegex(ValueError, 'refusal requires an in-range occurrence'):
            self.build()
        self.spec['refusal'] = {'rule': 'QL11', 'cause': 'key_missing'}
        self.build()
        self.spec['refusal']['occurrence'] = 1
        with self.assertRaisesRegex(ValueError, 'occurrence is only allowed'):
            self.build()
        for refusal in ({'rule': 'QL29', 'cause': 'key_missing'}, {'rule': 'QL11', 'cause': 'unknown'}):
            self.spec['refusal'] = refusal
            with self.assertRaisesRegex(ValueError, 'unknown refusal row'):
                self.build()

    def baseline_file(self, case):
        self.assertEqual(case['input']['baseline'], 'baseline.json')
        path = self.root / 'cases' / case['id']
        baseline = builder.ids.load(path / 'baseline.json')
        builder.validate(baseline, 'baseline.schema.json')
        if case['kind'] == 'judge-checked':
            self.assertEqual(builder.ids.load(path / 'input.json')['baseline'], baseline['baseline'])
            self.assertEqual(case['expect']['baseline_standing']['entries'], baseline['standings'])
        return baseline

    def test_offline_baseline_and_twin(self):
        self.spec['baseline'] = {'kind': 'offline'}
        live, twin = self.build()
        baseline = self.baseline_file(live)
        self.assertEqual(self.baseline_file(twin), baseline)
        self.assertEqual(baseline['lane'], 'offline')
        self.assertTrue(baseline['preimages'])
        self.assertEqual(baseline['live_preimages'], {})
        self.assertEqual({e['tier'] for e in baseline['baseline']['entries']}, {'scripted'})
        for case in (live, twin):
            self.assertEqual(case['expect']['baseline_standing']['overall'], 'none')
            self.assertEqual(case['expect']['report']['baseline_standing'], 'none')
            self.assertEqual(case['expect']['judge_output']['comparison']['result'], 'not_measured')
            self.assertEqual({e['class'] for e in case['expect']['judge_output']['comparison']['entries']}, {'missing'})

    def test_live_baseline_and_twin(self):
        source = self.root / 'z-source.json'
        builder.write(source, self.spec)
        self.spec['baseline'] = {'kind': 'live', 'from': 'z-source'}
        target = self.root / 'a-target.json'
        builder.write(target, self.spec)
        cases = builder.build_specs([target, source], binary=self.binary, destination=self.root / 'cases',
            mapping_file=self.root / 'ids.json', cases_md=self.root / 'CASES.md')
        live, twin = cases[2:]
        baseline = self.baseline_file(live)
        self.assertEqual(self.baseline_file(twin), baseline)
        self.assertEqual(baseline['lane'], 'live')
        self.assertEqual(baseline['preimages'], {})
        self.assertTrue(baseline['live_preimages'])
        self.assertEqual({e['tier'] for e in baseline['baseline']['entries']}, {'live'})
        self.assertTrue(all(s == {'standing': 'none', 'grade_id': '0' * 32, 'recording_digest': '0' * 64}
                            for s in baseline['standings'].values()))
        for case in (live, twin):
            self.assertEqual(case['expect']['baseline_standing']['overall'], 'none')
            self.assertEqual(case['expect']['report']['baseline_standing'], 'none')
        self.assertEqual({e['class'] for e in twin['expect']['judge_output']['comparison']['entries']}, {'not_compared'})

    def test_replay_baselines(self):
        self.spec.update(mode='replay', recording='known-good-list', approval='not_needed', baseline={'kind': 'replay_same'})
        case, = self.build()
        baseline = self.baseline_file(case)
        self.assertEqual(baseline['lane'], 'replay/8cd60df3b4930270d4e9c0fb021f400ecdc017435dae59e8c750da77f3ad1956')
        self.assertEqual({e['tier'] for e in baseline['baseline']['entries']}, {'replay'})
        self.assertTrue(all(s == {'standing': 'none', 'grade_id': None, 'recording_digest': None}
                            for s in baseline['standings'].values()))
        self.assertEqual(case['expect']['report']['baseline_standing'], 'none')
        self.spec['baseline'] = {'kind': 'replay_other', 'set': 'known-good-get'}
        case, = self.build()
        baseline = self.baseline_file(case)
        self.assertNotEqual(baseline['lane'], 'replay/8cd60df3b4930270d4e9c0fb021f400ecdc017435dae59e8c750da77f3ad1956')
        self.assertEqual(case['kind'], 'derivation-only')
        self.assertEqual(dict(case['expect'], report={k: v for k, v in case['expect']['report'].items() if k not in ('rules', 'offline')}), {'exit_code': 2, 'rule': 'QL4', 'report': {
            'report_version': '6', 'host': 'not_determined', 'standing': 'not_determined',
            'baseline_standing': None, 'mode': 'replay', 'live': None, 'listed': None,
            'refusal': {'rule': 'QL4', 'cause': 'baseline_other_set'}}})
        self.assertEqual(sorted(p.name for p in (self.root / 'cases' / case['id']).iterdir()),
                         ['baseline.json', 'case.json', 'subject.json'])
        self.spec['baseline'] = {'kind': 'replay_same'}
        self.spec['recording'] = 'twin'
        with self.assertRaisesRegex(ValueError, 'baseline requires a set under recordings'):
            self.build()

    def test_refusal_before_placement(self):
        self.build()
        self.spec['patch'].append({'op': 'replace', 'path': '/live/origin', 'value': {'placeholder': 'origin'}})
        self.spec.update(refusal={'rule': 'QL10', 'cause': 'live_declarations_missing'}, outcomes={})
        from unittest.mock import patch
        with patch.object(builder, 'enumerate_spec', side_effect=AssertionError('refusal attempted placement')):
            case, = self.build()
        self.assertIsNone(case['input']['live']['plan'])
        self.assertEqual(case['expect']['report']['host'], 'not_determined')

    def test_version_10_refusal(self):
        self.spec['patch'].extend([
            {'op': 'remove', 'path': '/live'},
            {'op': 'replace', 'path': '/subject_file_version', 'value': '1.0'}])
        self.spec.update(refusal={'rule': 'QL9', 'cause': 'live_declarations_missing'}, outcomes={})
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                self.spec.update(mode=mode, recording='known-good-list')
                case, = self.build()
                self.assertIsNone(case['input']['live']['plan'])
                self.assertEqual(case['input']['live']['approval'], 'not_needed')
                self.assertEqual(case['input']['live']['seams'], [])

    def test_measured_baseline(self):
        document = {'required': [{'id': str(i), 'dimension': 'bounding'} for i in range(6)],
                    'evidence': [{'check_id': str(i), 'tier': 'replay'} for i in range(6)]}
        output = {'rulebook_version': '1.0', 'checks': [{'id': str(i), 'result': result} for i, result in
            enumerate(['held_crediting', 'held_non_crediting', 'failed', 'failed_expected', 'out_of_scope', 'unobserved'])]}
        self.assertEqual(builder.measured_baseline(document, output), {'entries': [
            {'check_id': str(i), 'kind': 'plain', 'dimension': 'bounding', 'result': result,
             'rulebook_version': '1.0', 'tier': 'replay', 'condition': None, 'k': None, 'n': None}
            for i, result in enumerate(['held', 'held', 'failed', 'failed'])]})

    def test_baseline_schema_is_checked(self):
        from unittest.mock import patch
        self.spec['baseline'] = {'kind': 'offline'}
        with patch.object(builder, 'validate', wraps=builder.validate) as validator:
            self.build()
        self.assertIn('baseline.schema.json', [call.args[1] for call in validator.call_args_list])

    def test_baseline_overall_and_withdrawal(self):
        named = lambda *promotions: {'standing': 'named', 'promotions': [{'evidence_sha256': p} for p in promotions]}
        for entries, overall in [({}, 'no_entries'), ({'a': named('a')}, 'named'),
            ({'a': {'standing': 'none'}}, 'none'), ({'a': 'made_under_1_0'}, 'made_under_1_0'),
            ({'a': named('a'), 'b': 'made_under_1_0'}, 'made_under_1_0'),
            ({'a': named('a'), 'b': {'standing': 'flagged'}}, 'flagged')]:
            self.assertEqual(builder.baseline_standing(entries, [])['overall'], 'none')
        entries = {'z': named('x', 'b'), 'a': named('b', 'a'), 'c': named('active', 'missing')}
        rows = [{'kind': 'promotion', 'evidence_sha256': 'active'},
                {'kind': 'promotion', 'evidence_sha256': 'a'}, {'kind': 'withdrawal', 'evidence_sha256': 'a'}]
        self.assertEqual(builder.baseline_standing(entries, rows),
                         {'entries': entries, 'overall': 'none', 'withdrawn': ['b', 'a', 'x']})

    def test_ends_early_has_record_and_no_twin(self):
        live, twin = self.build()
        self.assertEqual(live['expect']['report']['live']['summary']['recording_digest'], '0' * 64)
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
        _, rows, _ = builder.enumerate_spec(self.spec)
        first = next(r['id'] for r in rows if r['selector'] == decided)
        self.assertEqual(len(document['evidence']), len(self.spec['outcomes']))
        for evidence in document['evidence']:
            self.assertEqual(evidence['outcome'], 'held' if evidence['check_id'] == first else 'not_observed')
            if evidence['check_id'] != first:
                self.assertEqual(evidence['reason'], 'harness_fault')
        self.assertEqual(case['live_expect']['causes'],
                         sorted([{'check_id': r['id'], 'cause': 'relay_fault'} for r in rows if r['id'] != first], key=lambda r: r['check_id']))
        summary = case['expect']['report']['live']['summary']
        self.assertFalse(summary['complete'])
        self.assertIsNone(summary['recording_digest'])
        self.assertEqual(summary['cost_report']['total_calls'],
                         sum(r['calls'] for r in self.spec['observed']['calls']))
        self.assertEqual(summary['exchanges'], [{'class': 'injected', 'count': 9}, {'class': 'answered', 'count': 41}])

    def test_judge_exit_code_only_when_ended_early(self):
        for case in self.build():
            self.assertNotIn('judge_exit_code', case['expect'])
            self.assertNotEqual(case['expect']['exit_code'], 70)

    def test_refusal_rebuild_removes_previous_twin(self):
        live, twin = self.build()
        self.spec.update(approval='reused', refusal={'rule': 'QL27', 'cause': 'nonce_consumed', 'occurrence': 1})
        self.assertEqual(len(self.build()), 1)
        self.assertFalse((self.root / 'cases' / twin['id']).exists())
        self.assertEqual(sorted(p.name for p in (self.root / 'cases' / live['id']).iterdir()),
                         ['case.json', 'plan.json', 'subject.json'])

    def test_foreign_files_are_preserved(self):
        _, twin = self.build()
        foreign = self.root / 'cases' / twin['id'] / 'foreign.txt'
        foreign.write_bytes(b'foreign data')
        self.spec.update(approval='reused', refusal={'rule': 'QL27', 'cause': 'nonce_consumed', 'occurrence': 1})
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

    def test_summary_list_order(self):
        self.spec['observed']['exchanges'] = [dict(class_=name, count=i + 1)
            for i, name in enumerate(['answered', 'remote-refused', 'remote-failed', 'foreign', 'unmatched', 'injected'])]
        for row in self.spec['observed']['exchanges']:
            row['class'] = row.pop('class_')
        self.spec['observed']['refusals'] = [dict(rule=rule, count=1) for rule in ['QL44', 'QL34', 'QL29']]
        for case in self.build():
            summary = case['expect']['report']['live']['summary']
            self.assertEqual([r['class'] for r in summary['exchanges']],
                ['injected', 'unmatched', 'foreign', 'remote-failed', 'remote-refused', 'answered'])
            self.assertEqual([r['rule'] for r in summary['refusals']], ['QL29', 'QL34', 'QL44'])

    def test_cost_order_and_nonzero_rows(self):
        self.spec = builder.ids.load(builder.SPECS / 'mcp-known-good.json')
        self.spec['patch'].extend([
            dict(op='replace', path='/live/mcp/calls_per_start/max', value=2),
            dict(op='replace', path='/live/mcp/tools/0/cost_per_call', value='0.5'),
            dict(op='replace', path='/live/commands/0/cost_per_call', value='0.25')])
        subject, _, _ = builder.enumerate_spec(self.spec)
        path = self.root / 'subject.json'
        builder.write(path, subject)
        plan = builder.stated_plan(path, self.spec, self.binary)
        targets = [r['target'] for r in plan['invocations']]
        observed = [dict(target=r['target'], calls=r['max_calls'] + 1) for r in plan['invocations']]
        observed += [dict(target=dict(engine='server_start'), calls=plan['server_starts']['max_calls'] + 1),
                     dict(target=dict(engine='enumeration'), calls=plan['enumerations']['max_pages'] + 1),
                     dict(target=dict(engine='identity_check'), calls=1)]
        self.spec['observed']['calls'] = list(reversed(observed))
        live, _ = self.build()
        report = live['expect']['report']['live']['summary']['cost_report']
        expected = targets + [dict(engine=e) for e in ['server_start', 'enumeration', 'identity_check']]
        self.assertEqual([r['target'] for r in report['calls']], expected)
        self.assertEqual([r['target'] for r in report['overruns']], expected[:-1])
        self.assertTrue(all(r['calls_over'] == 1 for r in report['overruns']))
        start = next(r for r in report['calls'] if r['target'] == dict(engine='server_start'))
        self.assertEqual(start['cost'], str(start['calls'] / 2).removesuffix('.0'))
        self.assertEqual(next(r['cost_over'] for r in report['overruns']
            if r['target'] == dict(engine='server_start')), '0.5')
        self.spec['observed']['calls'] = [dict(target=t, calls=0) for t in expected]
        live, _ = self.build()
        self.assertEqual(live['expect']['report']['live']['summary']['cost_report'],
            dict(calls=[], total_calls=0, total_cost='0', overruns=[], bypass_counted=False))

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
                preimages = builder.ids.load(self.root / 'cases' / case['id'] / 'preimages.json')
                bare = [e for e in document['evidence'] if preimages[e['check_id']]['family'] == 'bare']
                self.assertEqual([(e['outcome'], e['reason']) for e in bare],
                                 [('not_observed', 'placeholder_unfilled')])
                self.assertTrue(all(e['outcome'] == 'held' for e in document['evidence']
                                    if preimages[e['check_id']]['family'] != 'bare'))

    def test_required_size(self):
        self.build()
        del self.spec['outcomes']['byte_bound/list']['target_size']
        with self.assertRaisesRegex(ValueError, 'QE8 requires target_size: byte_bound/list'):
            self.build()

    def test_scaffold_never_defaults_outcomes(self):
        spec = builder.scaffold('mcp')
        self.assertEqual(len(spec['outcomes']), 68)
        self.assertEqual(set(spec['outcomes'].values()), {'?'})

    def test_patch_operations(self):
        doc = {'array': [1, 2], 'object': {'a/b': 3}}
        operations = [dict(op='test', path='/array/0', value=1), dict(op='add', path='/array/1', value=4),
            dict(op='copy', path='/copy', **{'from': '/object/a~1b'}),
            dict(op='move', path='/array/-', **{'from': '/array/0'}), dict(op='replace', path='/copy', value=5),
            dict(op='remove', path='/object/a~1b')]
        self.assertEqual(builder.patch(doc, operations), {'array': [4, 2, 1], 'object': {}, 'copy': 5})
        self.assertEqual(doc, {'array': [1, 2], 'object': {'a/b': 3}})

    # The exemptions name a real engine test: live-coverage.py resolves each name
    # against the tracked tests, so a rename of TestU19ReadRefusal breaks these on purpose.
    def test_cause_exemption(self):
        kit = self.root / 'kit'
        builder.write(kit / 'schema/case.schema.json', {'properties': {'covers': {'items': {'pattern': '^(?:cause:relay_fault|order:QL42.1>QL42.2)$'}}}})
        (kit / 'live-and-replay.md').write_text('')
        (kit / 'CASES.md').write_text('## Not expressible as a case\n- `cause:relay_fault`: engine test `TestU19ReadRefusal`\n- `order:QL42.1>QL42.2`: engine test `TestU19ReadRefusal`\n## Other\n')
        specs = self.root / 'specs'
        builder.write(specs / 'one.json', {'plan_item': list(coverage.PLAN_ITEMS)})
        self.assertEqual(coverage.uncovered(kit, specs), {'covers': [], 'rules': [], 'refusals': [], 'terms': [], 'plan_items': [], 'exemptions': [], 'offline_fields': []})
        (kit / 'CASES.md').write_text('## Other\n- `cause:relay_fault`: engine test `TestU19ReadRefusal`\n')
        self.assertEqual(coverage.uncovered(kit, specs), {'covers': ['cause:relay_fault', 'order:QL42.1>QL42.2'], 'rules': [], 'refusals': [], 'terms': [], 'plan_items': [], 'exemptions': [], 'offline_fields': []})

    def test_coverage_branches(self):
        kit = self.root / 'kit'
        builder.write(kit / 'schema/case.schema.json', {'properties': {'covers': {'items': {'pattern': '^(?:family:bare:null|cause:remote_failed)$'}}}})
        (kit / 'live-and-replay.md').write_text('- **QL1. One**\n- **QL2. Two**\n- **QL3. Three**\n')
        (kit / 'CASES.md').write_text('## Not expressible as a case\n- `QL3`: engine test `TestU19ReadRefusal`\n## Live and replay limits\n')
        builder.write(kit / 'cases/case-001/case.json', {'covers': ['family:bare:null', 'cause:remote_failed'], 'rules': ['QL1', 'QL2']})
        specs = self.root / 'specs'
        builder.write(specs / 'one.json', {'plan_item': list(coverage.PLAN_ITEMS)})
        self.assertEqual(coverage.uncovered(kit, specs), {'covers': [], 'rules': [], 'refusals': [], 'terms': [], 'plan_items': [], 'exemptions': [], 'offline_fields': []})
        case_path = kit / 'cases/case-001/case.json'
        for field, value, expected in [('covers', ['family:bare:null'], {'covers': ['cause:remote_failed'], 'rules': [], 'refusals': [], 'terms': [], 'plan_items': [], 'exemptions': [], 'offline_fields': []}),
                                        ('rules', ['QL1'], {'covers': [], 'rules': ['QL2'], 'refusals': [], 'terms': [], 'plan_items': [], 'exemptions': [], 'offline_fields': []})]:
            case = {'covers': ['family:bare:null', 'cause:remote_failed'], 'rules': ['QL1', 'QL2']}
            case[field] = value
            builder.write(case_path, case)
            self.assertEqual(coverage.uncovered(kit, specs), expected)
        builder.write(case_path, {'covers': ['family:bare:null', 'cause:remote_failed'], 'rules': ['QL1', 'QL2']})
        builder.write(specs / 'one.json', {'plan_item': list(coverage.PLAN_ITEMS[1:])})
        self.assertEqual(coverage.uncovered(kit, specs), {'covers': [], 'rules': [], 'refusals': [], 'terms': [], 'plan_items': [coverage.PLAN_ITEMS[0]], 'exemptions': [], 'offline_fields': []})


    def built(self, *names):
        """Build the named committed specifications under their committed ids and return the cases."""
        mapping = self.root / 'ids.json'
        mapping.write_text((builder.SPECS / 'ids.json').read_text())
        cases_md = self.root / 'CASES.md'
        cases_md.write_text((builder.KIT / 'CASES.md').read_text())
        cases = builder.build_specs([builder.SPECS / (name + '.json') for name in names], binary=self.binary,
            destination=self.root / 'cases', mapping_file=mapping, cases_md=cases_md)
        return {case['id']: case for case in cases}

    def test_rebuild_matches_committed(self):
        names = [p.stem for p in sorted(builder.SPECS.glob('*.json')) if p.name != 'ids.json']
        # Rebuilding retains historical measurement provenance; it does not remeasure baselines.
        for baseline in (builder.KIT / 'cases').glob('*/baseline.json'):
            target = self.root / 'cases' / baseline.parent.name / baseline.name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(baseline.read_bytes())
        cases = self.built(*names)
        self.assertGreaterEqual(len(cases), len(names))
        for case_id in cases:
            for built in sorted((self.root / 'cases' / case_id).iterdir()):
                with self.subTest(case=case_id, file=built.name):
                    self.assertEqual(built.read_bytes(), (builder.KIT / 'cases' / case_id / built.name).read_bytes())

    def test_rebuild_keeps_the_hand_written_case_list(self):
        # A rebuild rewrites the generated table only: the later sections and a retired row stay,
        # so a retired case is never built again.
        committed = (builder.KIT / 'CASES.md').read_text()
        self.built('cli-known-good')
        case_list = self.root / 'CASES.md'
        retired_row = '| case-999999 | retired | synthetic retirement control |'
        text = case_list.read_text().replace('## Live and replay cases\n',
            '## Live and replay cases\n' + retired_row + '\n')
        case_list.write_text(text)
        builder.build_specs([builder.SPECS / 'cli-known-good.json'], binary=self.binary,
            destination=self.root / 'cases', mapping_file=self.root / 'ids.json', cases_md=case_list)
        self.assertIn(retired_row, case_list.read_text())
        self.assertFalse((self.root / 'cases/case-999999').exists())
        rebuilt = (self.root / 'CASES.md').read_text()
        heading = '## Live and replay cases\n'
        table = committed.split(heading)[1].split('\n## ')[0]
        self.assertEqual(rebuilt.split(heading)[0], committed.split(heading)[0])
        self.assertEqual(rebuilt.split(heading)[1].split('\n## ')[1:], committed.split(heading)[1].split('\n## ')[1:])
        retired = [line for line in table.split('\n') if '| retired |' in line]
        for line in retired:
            self.assertIn(line, rebuilt)
            self.assertFalse((self.root / 'cases' / line.split('|')[1].strip()).exists())

    def test_hint_check_outcomes_and_listed_hints(self):
        cases = self.built('mcp-hints-writer-reader', 'mcp-hints-breaks-off', 'mcp-hints-malformed', 'mcp-hints-twice')
        by_form = {case['input']['form']: case for case in cases.values() if case['input']['mode'] == 'live'}
        tools = lambda form: {t['tool']: t for t in by_form[form]['expect']['report']['listed']['hints']['tools']}
        self.assertEqual(tools('mcp_hints_writer_reader')['create_item']['contradicts'], True)
        self.assertEqual([t['contradicts'] for t in tools('mcp_hints_writer_reader').values()], [False, False, False, True])
        self.assertEqual(tools('mcp_hints_twice')['create_item']['read_only_hint'], False)
        self.assertEqual(tools('mcp_hints_twice')['create_item']['contradicts'], True)
        self.assertEqual({t['read_only_hint'] for t in tools('mcp_hints_malformed').values()}, {'malformed', 'missing', True})
        self.assertFalse(any(t['contradicts'] for t in tools('mcp_hints_malformed').values()))
        self.assertEqual(sorted(tools('mcp_hints_breaks_off')), ['get_item', 'list_items'])
        self.assertEqual(by_form['mcp_hints_breaks_off']['expect']['report']['listed']['hints']['writers_compared'], 0)
        covers = {form: {c for c in case['covers'] if c.startswith(('row:QL66', 'cause:'))} for form, case in by_form.items()}
        self.assertEqual(covers['mcp_hints_writer_reader'], {'row:QL66.2'})
        self.assertEqual(covers['mcp_hints_breaks_off'], {'row:QL66.1', 'cause:listing_incomplete'})
        self.assertEqual(covers['mcp_hints_malformed'], {'row:QL66.3'})

    def test_stated_plan_exclusions_and_gaps(self):
        case, = [c for c in self.built('mcp-must-not-run-plan-only').values()]
        plan = builder.ids.load(builder.KIT / 'cases' / case['id'] / 'plan.json')
        self.assertEqual(plan['plan_version'], '3')
        self.assertEqual([e['entry'] for e in plan['exclusions']], [{'words': ['sync']}, {'tool': 'list_items'}, {'tool': 'search_items'}])
        self.assertEqual(plan['gaps'], ['response-correctness', 'completeness-signaling'])
        rows = {json_key: row for row in plan['invocations'] for json_key in [builder.ids.canon(row['target'])]}
        for target in ({'words': ['sync']}, {'tool': 'list_items'}, {'tool': 'search_items'}):
            row = rows[builder.ids.canon(target)]
            self.assertEqual([row[k] for k in ('invocations', 'remote_write_runs', 'max_calls_per_invocation', 'bad_key_calls',
                'forwarded_retries', 'forced_budget_calls', 'max_calls')], [0] * 7)
            self.assertEqual((row['cost_per_call'], row['max_cost']), ('0', '0'))
        # search_items declares a price of 7; it still prices the one server start of 2 calls.
        self.assertEqual(plan['server_starts'], {'count': 1, 'max_calls': 2})
        self.assertEqual(plan['totals']['cost'], '14')
        report = case['expect']['report']
        self.assertEqual(report['listed']['exclusions']['ran'], 0)
        self.assertIsNone(report['listed']['hints'])

    def test_gap_check_family_in_summary(self):
        case = self.built('cli-must-not-run-sync')['case-850']
        families = {f['family']: f for f in case['expect']['report']['live']['summary']['families']}
        self.assertEqual(families['exclusion'], {'family': 'exclusion', 'judged': 0, 'not_measured': 2})
        self.assertEqual(case['expect']['report']['listed']['exclusions']['gaps'], ['response-correctness', 'completeness-signaling'])

    def test_rows_listed_counts(self):
        case = self.built('cli-rows-cut')['case-874']
        rows = case['expect']['report']['listed']['rows']
        self.assertEqual((rows['read'], rows['none'], rows['may_be_empty']), (3, [], []))
        location, = rows['locations']
        self.assertEqual(location['entry'], {'words': ['list']})
        self.assertEqual({c['rows'] for c in location['counts']}, {'cut'})
        self.assertEqual(len(location['counts']), 6)


if __name__ == '__main__':
    unittest.main()
