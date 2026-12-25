"""Specification-derived controls for the live required-set mirror."""
import hashlib
import importlib.util
import json
import shutil
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]


def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


mirror = module('live_required', ROOT / 'scripts/live_required.py')
common = module('common_live_required', mirror.KIT / 'common.py')
plans = module('stated_plan', ROOT / 'scripts/stated_plan.py')
PROFILES = ROOT / 'scripts/live-profiles'


def profile(name='cli'):
    return mirror.ids.load(PROFILES / (name + '.json'))


def checks(subject=None, name='cli', mode='live', observations=True):
    return mirror.build(subject or profile(name), mode, directory=ROOT / 'testdata/live-subject/assets',
        observations=mirror.ids.load(PROFILES / (name + '.observations.json')) if observations else None)


class RequiredTests(unittest.TestCase):
    def test_placeholder_sections_keep_their_checks(self):
        gap = {'placeholder': 'Supply it.'}
        def placed(change, family):
            subject = profile('mcp')
            change(subject['live'])
            return {r['preimage']['probe']: r['preimage']['parameters'] for r in checks(subject, 'mcp', observations=False)
                    if r['preimage']['family'] == family}
        self.assertEqual(placed(lambda live: live.update(mcp=gap), 'mcp'), {'start': gap, 'listing': gap})
        self.assertEqual(placed(lambda live: live['mcp'].update(output_budget=gap), 'mcp')['forced_budget'], {'output_budget': gap})
        self.assertEqual(placed(lambda live: live.update(sync=gap), 'sync'),
                         {p: gap for p in ('run', 'list', 'search', 'nonsense', 'count', 'completeness', 'enumeration')})

    def test_version12_live_and_replay(self):
        subject = profile()
        expected = checks(subject)
        subject['subject_file_version'] = '1.2'
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                actual = checks(subject, mode=mode)
                self.assertEqual([r['id'] for r in actual], [r['id'] for r in expected])

    def test_step_does_not_borrow_shorter_live_entry(self):
        subject = profile()
        longer = dict(subject['commands'][0], words=['list', 'detail'])
        subject['commands'].append(longer)
        subject['live']['commands'][0]['remote_effect'] = 'writes'
        subject['live']['commands'][0]['remote_safe'] = False
        check = dict(dimension='execution', predicate='exit_code', path=None,
                     expected={'literal': 0}, precondition=None, exit_codes=None,
                     expects_truncation=False, compares=None)
        subject['live']['runbooks'] = [dict(name='longer', modes=['live', 'replay'], steps=[
            dict(name='read', call={'words': ['list', 'detail']}, budget_seconds=30, checks=[check])])]
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                self.assertIn('longer/read/0', {r['selector'] for r in checks(subject, mode=mode)})

    def test_removed_destructive_step_keeps_its_credit(self):
        subject = version13()
        subject['commands'][1]['class'] = 'destructive'
        subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
        check = dict(dimension='destructive-guard', predicate='exit_code', path=None,
                     expected={'literal': 1}, precondition=None, exit_codes=None,
                     expects_truncation=False, compares=None)
        subject['live']['runbooks'] = [dict(name='guard', modes=['live', 'replay'], steps=[
            dict(name='refuse', call={'words': ['get']}, budget_seconds=30, checks=[check])])]
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                rows, info = checks_ex(subject, mode=mode, scope=('conformance', 'destructive'))
                self.assertIn('destructive-guard', info['gaps'])
                self.assertTrue(next(r for r in info['removed'] if r['runbook'] == 'guard')['crediting'])
                self.assertTrue(next(r for r in rows if r['selector'] == 'exclusion/gap:destructive-guard')['required']['crediting'])

    def test_once_tool_omits_forced_budget(self):
        subject = profile('mcp')
        tool = subject['live']['mcp']['tools'][0]
        tool.update(remote_effect='writes', remote_safe='once')
        for mode in ('live', 'replay'):
            with self.subTest(mode=mode):
                rows = checks(subject, name='mcp', mode=mode)
                self.assertNotIn('mcp/forced_budget:' + tool['name'], {r['selector'] for r in rows})
                self.assertIn('mcp/call:' + tool['name'], {r['selector'] for r in rows})

    def test_worked_id(self):
        s = profile()
        s['commands'] = [dict(words=['list'], **{'class': 'safe'}, writes=False,
                              exit_codes=[0], byte_bound=65536, budget_seconds=30)]
        s['live']['commands'] = [s['live']['commands'][0]]
        s['live']['commands'][0]['live_args'] = ['--json']
        s['store'] = 'data.json'
        s['bookkeeping'] = ['.local/state/widgets']
        s['live']['origin'] = 'https://api.widgets.example'
        s['live']['base_path'] = '/v1'
        s['live']['sync'] = 'none'
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'seed').mkdir()
            (root / 'seed/data.json').write_bytes(b'{"widgets":[]}\n')
            s['seed'] = 'seed'
            got = mirror.build(s, directory=root)
        bound = next(c for c in got if c['family'] == 'byte_bound')
        self.assertEqual(bound['id'], 'd81497eb25122fc3e36312ed966367ba8158dfa15a99f32ff26cef19ac3203e3')

    def test_goldens(self):
        for name in ('cli', 'mcp'):
            with self.subTest(name=name):
                actual = checks(name=name)
                self.assertEqual(actual, mirror.ids.load(PROFILES / (name + '.required.json')))
                replay = checks(name=name, mode='replay')
                self.assertEqual([c['id'] for c in actual], [c['id'] for c in replay])
                for c in replay:
                    self.assertTrue(all(t['tier'] == 'replay' for t in c['targets']))

    def test_observations(self):
        rows = checks(observations=False)
        self.assertEqual([(c['selector'], c['targets']) for c in rows if isinstance(c['targets'], dict)],
                         [('discovery', {'from_run': 'help_walk'}), ('sync/search', {'from_run': 'search_samples'})])
        observed = checks()
        self.assertEqual([c['id'] for c in rows], [c['id'] for c in observed])
        discovery = observed[0]
        self.assertEqual(discovery['targets'], [dict(kind='invocation', id=discovery['id'] + '#' + str(i), tier='live') for i in range(1, 8)])
        search = next(c for c in observed if c['selector'] == 'sync/search')
        self.assertEqual(search['targets'], [dict(kind='invocation', id=search['id'] + '#' + str(i), tier='live') for i in range(1, 6)])
        records = mirror.ids.load(ROOT / 'testdata/fake-api/default.json')['resources'][0]['records']
        ordered = sorted(records, key=lambda r: hashlib.sha256(('pql-sync-sample-1\n' + mirror.ids.canon(r['id'])).encode()).digest())
        self.assertEqual([r['id'] for r in ordered[:5]], ['d', 'a', 'f', 'b', 'e'])

    def test_required_schema(self):
        schema = mirror.ids.load(mirror.KIT / 'schema/judge-input.schema.json')['properties']['required']
        for name in ('cli', 'mcp'):
            mirror.jsonschema.Draft202012Validator(schema).validate([c['required'] for c in checks(name=name)])

    def test_rule_rows(self):
        baseline = checks()
        self.assertEqual(len(baseline), 50)
        rows = [
            ('needs_credential', False, {'error_path/unset:list', 'error_path/rejected:list'}),
            ('calls', None, {'determinism:list', 'source_label/remote:list', 'error_path/unset:list', 'error_path/rejected:list', 'error_path/injected_429:list', 'error_path/injected_5xx:list', 'error_path/closed_port:list'}),
            ('prints_source', False, {'source_label/remote:list'}),
            ('local_writes', True, {'store_unchanged/list'}),
        ]
        before = {c['selector'] for c in baseline}
        for field, value, removed in rows:
            with self.subTest(field=field):
                subject = profile()
                subject['live']['commands'][0][field] = value
                after = {c['selector'] for c in checks(subject)}
                self.assertEqual(before - after, removed)
                self.assertEqual(after - before, set())

    def test_source_store_needs_sync(self):
        s = profile()
        s['live']['commands'][0]['network_down'] = 'store'
        before = {c['selector'] for c in checks(s)}
        self.assertIn('source_label/store:list', before)
        s['live']['sync'] = 'none'
        after = {c['selector'] for c in checks(s)}
        self.assertNotIn('source_label/store:list', after)
        self.assertIn('source_label/remote:list', after)

    def test_source_store_uses_live_arguments(self):
        s = profile()
        s['live']['commands'][0]['network_down'] = 'store'
        s['live']['commands'][0]['live_args'] = ['--json']
        rows = checks(s)
        selected = [r for r in rows if r['family'] == 'source_label' and r['preimage']['invocation']['words'] == ['list']]
        self.assertEqual(len(selected), 2)
        self.assertEqual([r['preimage']['invocation'] for r in selected],
                         [{'words': ['list'], 'args': ['--json']}] * 2)

    def test_empty_target(self):
        s = profile()
        # One qualifying command, then change only its bound.
        s['commands'] = [s['commands'][0]]
        s['live']['commands'] = [s['live']['commands'][0]]
        s['live']['sync'] = 'none'
        self.assertEqual([c['selector'] for c in checks(s) if c['family'] == 'byte_bound'], ['byte_bound/list'])
        s['commands'][0]['byte_bound'] = None
        bounded = [c for c in checks(s) if c['family'] == 'byte_bound']
        self.assertEqual(len(bounded), 1)
        row = bounded[0]
        self.assertEqual(row['selector'], 'byte_bound/empty_target')
        self.assertIsNone(row['preimage']['invocation'])
        self.assertEqual(row['preimage']['parameters'], {})
        self.assertEqual(row['targets'], [dict(kind='invocation', id=row['id'], tier='live')])

    def test_environment(self):
        s = profile('mcp')
        before = checks(s, name='mcp')
        s['live']['env']['SYNTHETIC_VARIANT'] = 'one'
        after = checks(s, name='mcp')
        self.assertEqual(len(before), len(after))
        for a, b in zip(before, after):
            with self.subTest(selector=a['selector']):
                self.assertEqual(b['preimage']['env'], {} if b['preimage']['invocation'] is None else {'SYNTHETIC_VARIANT': hashlib.sha256(b'one').hexdigest()})
                self.assertEqual(a['id'] == b['id'], b['preimage']['invocation'] is None)
        s['live']['env']['SYNTHETIC_VARIANT'] = 'two'
        for a, b in zip(after, checks(s, name='mcp')):
            self.assertEqual(a['id'] == b['id'], b['preimage']['invocation'] is None)

    def test_authored_steps(self):
        s = profile()
        check = dict(dimension='response-correctness', predicate='stdout_contains', path=None,
                     expected={'literal': 'synthetic'}, precondition=None, exit_codes=None,
                     expects_truncation=False, compares=None)
        s['live']['runbooks'] = [dict(name='example', modes=['live', 'replay'], steps=[
            dict(name='first', call={'words': ['get', 'a']}, budget_seconds=17, checks=[check]),
            dict(name='second', call={'words': ['get', 'b']}, budget_seconds=19, checks=[check])])]
        authored = [c for c in checks(s) if c['family'] is None]
        self.assertEqual([c['selector'] for c in authored], ['example/first/0', 'example/second/0'])
        self.assertEqual(authored[0]['preimage']['earlier'], [])
        self.assertEqual(authored[1]['preimage']['earlier'], [authored[0]['id']])
        self.assertEqual(authored[1]['preimage']['invocation'], {'words': ['get', 'b'], 'args': []})
        self.assertTrue(authored[0]['required']['crediting'])

    def test_exchange_credit_is_structural(self):
        # QL45: only declarations decide credit; the computation's result is irrelevant.
        request = dict(dimension='flag-conformance', predicate='request_sequence',
                       expected={'literal': {'requests': [], 'paging': None}})
        comp = dict(argv=['/usr/bin/true'], captures=[], reads=['read'])
        check = dict(dimension='response-correctness', predicate='stdout_json_equals',
                     expected={'computation': comp}, precondition=None, exit_codes=None)
        step = dict(name='read', checks=[request, check])
        entry = dict(end_marker={'pointer': '/end', 'value': True})
        def credit():
            return mirror.authored_credit(check, step, {'steps': [step]}, entry, [(None, entry)])
        self.assertTrue(credit())
        step['checks'] = [check]
        self.assertFalse(credit())
        step['checks'] = [request, check]
        self.assertTrue(credit())
        comp['captures'] = ['read']
        self.assertFalse(credit())
        comp['captures'] = []
        check['dimension'] = 'completeness-signaling'
        step['checks'] = [check]
        self.assertTrue(credit())
        entry['end_marker'] = None
        self.assertFalse(credit())

    def test_plan_derivation_counts(self):
        # common.py exposes QL43 counts through its stated-plan cross-check,
        # rather than a per-family count API. Replace each plan's invocation
        # counts with counts from this enumeration, then let its independent
        # derivation reject any difference (including totals).
        for name in ('cli', 'mcp'):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                subject_path = root / 'subject.json'
                subject_path.write_text(json.dumps(profile(name)))
                shutil.copytree(ROOT / 'testdata/live-subject/assets/empty-store', root / 'empty-store')
                artifact = root / 'artifact'
                artifact.write_bytes(b'synthetic')
                plan = plans.build(subject_path, request='grade', scope=['conformance'], nonce='0' * 32, binary=artifact, relay=artifact)
                enumerated = checks(name=name)
                for row in plan['invocations']:
                    target = row['target']
                    n = 0
                    for c in enumerated:
                        pre = c['preimage']
                        inv = pre['invocation']
                        if inv is None:
                            if c['selector'] == 'sync/run' and target == {'words': ['sync']}:
                                n += 1
                            continue
                        if not all(inv.get(k) == v for k, v in target.items()):
                            continue
                        f, p = c['family'], c['probe']
                        if f == 'error_path' and p not in ('injected_429', 'injected_5xx'):
                            continue
                        if f == 'mcp':
                            if p in ('bounding', 'forced_budget'):
                                continue
                            n += 1  # recovers adds only the second valid call
                        else:
                            n += 2 if f == 'determinism' else 1
                    # QL26 counts only entries that reach the upstream.
                    entry = next((c for c in profile(name)['live']['commands'] if {'words': c['words']} == target), None)
                    row['invocations'] = n if entry is None or entry['calls'] is not None else 0
                    row['remote_write_runs'] = row['invocations'] if row['remote_write_runs'] else 0
                    row['max_calls'] = row['invocations'] * row['max_calls_per_invocation'] + row['bad_key_calls'] + row['forced_budget_calls']
                plan['totals']['calls'] = sum(r['max_calls'] for r in plan['invocations']) + plan['server_starts']['max_calls'] + plan['enumerations']['max_pages']
                (root / 'plan.json').write_text(json.dumps(plan))
                with patch.object(common, 'PLAN_DERIVATIONS', {'plan.json': 'subject.json'}):
                    self.assertEqual(common.plan_derivation(root), [])
                    # The cross-check must reject a planted enumeration defect.
                    plan['invocations'][0]['invocations'] -= 1
                    (root / 'plan.json').write_text(json.dumps(plan))
                    self.assertTrue(common.plan_derivation(root))


class PlanDerivationFourTests(unittest.TestCase):
    def fixture(self, number):
        root = ROOT / 'docs/specs/conformance-collection-1.4/examples'
        subject = json.loads((root / ('subject-file-' + str(number + 3) + '.json')).read_text())
        plan = json.loads((root / ('stated-plan-' + str(number) + '.json')).read_text())
        # Literal corrections derived from QL26, QL43, QS5, QL67 and QL68.
        if number == 100:
            plan['gaps'] = ['graceful-failure', 'robustness', 'determinism']
        else:
            plan['invocations'][1].update(bad_key_calls=1, forwarded_retries=1, max_calls=2, max_cost='0.004')
            plan['invocations'][2].update(bad_key_calls=0, max_calls=2, max_cost='0.004')
            plan['invocations'][6]['calls_per_start'] = 1
            plan['gaps'] = ['provenance-honesty', 'completeness-signaling', 'flag-conformance']
        return subject, plan

    def verify(self, subject, plan):
        schema = json.loads((ROOT / 'docs/specs/conformance-collection-1.4/schema/subject-file.schema.json').read_text())
        mirror.jsonschema.Draft202012Validator(schema).validate(subject)
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            raw = json.dumps(subject).encode()
            plan['digests']['subject_file'] = hashlib.sha256(raw).hexdigest()
            (root / 'subject.json').write_bytes(raw)
            (root / 'plan.json').write_text(json.dumps(plan))
            with patch.object(common, 'PLAN_DERIVATIONS', {'plan.json': 'subject.json'}):
                self.assertEqual(common.plan_derivation(root), [])

    def test_offline_and_placeholder_placements(self):
        subject, plan = self.fixture(100)
        self.verify(subject, plan)
        # A filled safe declaration without a live entry also retains these checks.
        subject['commands'][0].update({'class': 'safe', 'writes': False})
        self.verify(subject, plan)
        # Without the undeclared-live candidate, those gaps return.
        subject['commands'] = subject['commands'][1:]
        plan['gaps'] = ['execution', 'graceful-failure', 'robustness', 'determinism', 'bounding', 'side-effect-integrity']
        self.verify(subject, plan)

    def test_excluded_null_calls(self):
        subject, plan = self.fixture(100)
        subject['live']['commands'][0]['calls'] = None
        plan['gaps'] = []
        self.verify(subject, plan)

    def test_once_arms_and_tool_start(self):
        self.verify(*self.fixture(101))

    def test_once_arms_retain_credit(self):
        subject, plan = self.fixture(100)
        writer_subject, writer_plan = self.fixture(101)
        # No other retained command can supply graceful-failure or robustness.
        subject['live']['commands'].append(writer_subject['live']['commands'][1])
        plan['invocations'].append(writer_plan['invocations'][1])
        plan['gaps'] = ['determinism']
        plan['totals'].update(calls=2, cost='0.004')
        plan['worst_case']['cost'] = '131.072'
        plan['notices'] += ['canary_failed_login', 'remote_writes']
        self.verify(subject, plan)

    def test_removed_runbook_does_not_claim_once_writer(self):
        subject, plan = self.fixture(101)
        check = dict(dimension='idempotency', predicate='exit_code', path=None, expected={'literal': 0},
                     precondition=None, exit_codes=None, expects_truncation=False, compares=None)
        writer = dict(name='write', call={'words': ['add']}, budget_seconds=30, checks=[check])
        # The removed book must not make the later writer or its checks a repeat.
        subject['live']['runbooks'] = [
            dict(name='removed', modes=['live'], steps=[writer, dict(name='read', call={'words': ['list']}, budget_seconds=30, checks=[dict(check, dimension='execution')])]),
            dict(name='kept', modes=['live'], steps=[writer, dict(name='after', call={'words': ['purge']}, budget_seconds=30, checks=[dict(check, dimension='execution')])])]
        plan['gaps'] = ['provenance-honesty', 'completeness-signaling']
        plan['invocations'][1]['forwarded_retries'] = 0
        plan['digests']['declared_files'] = plan['digests']['declared_files'][:3]
        plan['invocations'][2].update(invocations=3, remote_write_runs=3, max_calls=3, max_cost='0.006')
        plan['totals'].update(calls=32, cost='0.064')
        self.verify(subject, plan)

    def test_runbook_command_uses_all_declared_words(self):
        subject, plan = self.fixture(100)
        subject['commands'].append(dict(words=['list', '--nested'], **{'class': 'safe'},
            writes=False, exit_codes=None, byte_bound=None, budget_seconds=30))
        subject['live']['runbooks'] = [dict(name='nested', modes=['live'], steps=[dict(
            name='read', call={'words': ['list', '--nested']}, budget_seconds=30, checks=[dict(
                dimension='idempotency', predicate='exit_code', path=None, expected={'literal': 0},
                precondition=None, exit_codes=None, expects_truncation=False, compares=None)])])]
        # The longer declared command has no live entry. It is not the excluded list.
        self.verify(subject, plan)

    def test_generated_command_resolves_live_arguments(self):
        subject, plan = self.fixture(101)
        # add's generated argv spells a longer excluded command.
        old = dict(subject['commands'][1], words=['add', '--json'])
        subject['commands'].append(old)
        excluded = dict(subject['live']['commands'][0], words=['add', '--json'], live_args=[])
        subject['live']['commands'].append(excluded)
        row = dict(plan['invocations'][0], target={'words': ['add', '--json']})
        plan['invocations'].insert(6, row)
        plan['exclusions'].insert(1, dict(entry={'words': ['add', '--json']}, reason=excluded['must_not_run']))
        plan['invocations'][1].update(invocations=0, remote_write_runs=0, bad_key_calls=0, forwarded_retries=0, max_calls=0, max_cost='0')
        plan['invocations'][2].update(bad_key_calls=1, max_calls=3, max_cost='0.006')
        plan['totals'].update(calls=30, cost='0.060')
        self.verify(subject, plan)

    def test_bare_command_resolves_live_arguments(self):
        subject, plan = self.fixture(100)
        bare = dict(subject['live']['commands'][0], words=[], live_args=['list'],
            calls=None, cost_per_call='0', needs_credential=False)
        del bare['must_not_run']
        subject['live']['commands'].insert(0, bare)
        plan['invocations'].insert(0, dict(plan['invocations'][0], target={'words': []}))
        plan['gaps'] = ['availability', 'execution', 'graceful-failure', 'robustness',
                        'determinism', 'bounding', 'side-effect-integrity']
        self.verify(subject, plan)

    def test_sync_command_resolves_store_arguments(self):
        subject, plan = self.fixture(101)
        subject['commands'].append(dict(subject['commands'][1], words=['list', '--local', '--all']))
        # The complete store-only argv names the longer command, not excluded list.
        plan['gaps'] = ['provenance-honesty', 'flag-conformance']
        plan['enumerations'] = dict(count=2, max_pages=100)
        plan['totals'].update(calls=131, cost='0.262')
        self.verify(subject, plan)

    def test_excluded_command_price_maximum(self):
        subject, plan = self.fixture(101)
        subject['live']['commands'][0]['cost_per_call'] = '0.009'
        plan['worst_case']['cost'] = '589.824'
        self.verify(subject, plan)

    def test_excluded_tool_price_maxima(self):
        subject, plan = self.fixture(101)
        subject['live']['mcp']['tools'][0]['cost_per_call'] = '0.007'
        plan['totals']['cost'] = '0.067'
        plan['worst_case']['cost'] = '458.752'
        self.verify(subject, plan)


def checks_ex(subject, name='cli', mode='live', scope=('conformance',)):
    return mirror.build_ex(subject, mode, directory=ROOT / 'testdata/live-subject/assets',
        observations=mirror.ids.load(PROFILES / (name + '.observations.json')), scope=scope)


def version13(name='cli'):
    subject = profile(name)
    subject['subject_file_version'] = '1.3'
    return subject


class LivePlanOrderingTests(unittest.TestCase):
    def step(self, name, words, dimension='execution'):
        predicate = 'stdout_bytes_at_most' if dimension == 'token-economy' else 'exit_code'
        check = dict(dimension=dimension, predicate=predicate, path=None,
                     expected={'literal': 64 if dimension == 'token-economy' else 0},
                     precondition=None, exit_codes=None, expects_truncation=False, compares=None)
        return dict(name=name, call={'words': words}, budget_seconds=30, checks=[check])

    def plan(self, subject):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            path = root / 'subject.json'
            path.write_text(json.dumps(subject))
            artifact = root / 'artifact'
            artifact.write_bytes(b'synthetic')
            document = plans.build(path, request='grade', scope=['conformance'], nonce='0' * 32,
                binary=artifact, relay=artifact, assets_directory=ROOT / 'testdata/live-subject/assets')
        return document

    def verify_kit(self, subject, document):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'subject.json').write_text(json.dumps(subject))
            (root / 'plan.json').write_text(json.dumps(document))
            with patch.object(common, 'PLAN_DERIVATIONS', {'plan.json': 'subject.json'}):
                self.assertEqual(common.plan_derivation(root), [])

    def test_once_sync_uses_only_its_own_home(self):
        for owner in ('runbook', 'bare', 'byte_bound', 'exit_codes', 'store_unchanged', 'injected_429'):
            with self.subTest(owner=owner):
                subject = version13()
                old = subject['commands'][5]
                entry = subject['live']['commands'][5]
                entry.update(remote_effect='writes', remote_safe='once', store_only_args=None)
                old.update(byte_bound=None, exit_codes=None)
                subject['live']['sync']['enumeration'] = dict(
                    request=dict(method='GET', path='widgets', query=[], body=None),
                    paging='unpaged', end_marker=None, max_pages=1, seed_has_no_cursor=True)
                entry['local_writes'] = True
                if owner == 'runbook':
                    subject['live']['runbooks'] = [dict(name='owner', modes=['live', 'replay'],
                        steps=[self.step('write', ['sync'])])]
                elif owner == 'bare':
                    old['words'] = entry['words'] = []
                    subject['live']['sync']['command'] = []
                elif owner == 'byte_bound':
                    old['byte_bound'] = 100
                elif owner == 'exit_codes':
                    old['exit_codes'] = [0]
                elif owner == 'store_unchanged':
                    entry['local_writes'] = False
                # An excluded list would remove sync checks under QL67 if QL15 had not
                # already removed the whole family. It must create no gap by itself.
                subject['live']['commands'][0].update(must_not_run='Do not run.', prints_source=False)
                subject['live']['commands'][1].update(prints_source=True, network_down='store')
                control = json.loads(json.dumps(subject))
                control['live']['commands'][5]['remote_safe'] = True
                self.assertTrue(any(r['family'] == 'source_label' and r['probe'] == 'store'
                                    for r in checks_ex(control)[0]))
                included = json.loads(json.dumps(subject))
                del included['live']['commands'][0]['must_not_run']
                included_plan = self.plan(included)
                self.assertEqual(included_plan['enumerations'], dict(count=0, max_pages=0))
                self.verify_kit(included, included_plan)
                for mode in ('live', 'replay'):
                    rows, info = checks_ex(subject, mode=mode)
                    self.assertEqual([r['selector'] for r in rows if r['family'] == 'sync'
                        or (r['family'] == 'source_label' and r['probe'] == 'store')], [])
                    self.assertEqual([r for r in info['removed'] if r['family'] == 'sync'
                        or (r['family'] == 'source_label' and r['probe'] == 'store')], [])
                    self.assertEqual(info['gaps'], [])
                document = self.plan(subject)
                row = next(r for r in document['invocations'] if r['target'] == {'words': entry['words']})
                self.assertEqual((row['invocations'], row['remote_write_runs']), (1, 1))
                self.assertEqual(row['forwarded_retries'], int(owner == 'injected_429'))
                self.assertEqual(document['enumerations'], dict(count=0, max_pages=0))
                self.verify_kit(subject, document)

    def test_trim_before_exclusion(self):
        for own_repeat in (False, True):
            with self.subTest(own_repeat=own_repeat):
                subject = version13()
                subject['live']['commands'][4]['remote_safe'] = 'once'
                subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
                owner = dict(name='owner', modes=['live', 'replay'], steps=[self.step('write', ['create'])])
                prefix = [self.step('before', ['list'])]
                if own_repeat:
                    prefix.append(self.step('first', ['create']))
                subject['live']['runbooks'] = ([] if own_repeat else [owner]) + [dict(
                    name='trimmed', modes=['live', 'replay'], steps=prefix + [
                        self.step('repeat', ['create']), self.step('blocked', ['get'], 'token-economy')])]
                for mode in ('live', 'replay'):
                    rows, info = checks_ex(subject, mode=mode)
                    self.assertEqual([r['selector'] for r in rows if r['family'] is None],
                        (['trimmed/before/0', 'trimmed/first/0'] if own_repeat else ['owner/write/0', 'trimmed/before/0']))
                    self.assertEqual([r for r in info['removed'] if r['runbook']], [])
                    self.assertNotIn('token-economy', info['gaps'])
                document = self.plan(subject)
                self.assertEqual(next(r['invocations'] for r in document['invocations']
                    if r['target'] == {'words': ['list']}), 9)
                self.verify_kit(subject, document)

    def test_whole_runbook_guards_precede_trimming(self):
        for guard in ('remote_safe', 'destructive'):
            with self.subTest(guard=guard):
                subject = version13()
                subject['live']['commands'][4]['remote_safe'] = 'once'
                if guard == 'remote_safe':
                    subject['live']['commands'][5].update(remote_effect='writes', remote_safe=False)
                else:
                    subject['commands'][5]['class'] = 'destructive'
                subject['live']['runbooks'] = [
                    dict(name='owner', modes=['live'], steps=[self.step('write', ['create'])]),
                    dict(name='outside', modes=['live'], steps=[self.step('before', ['list']),
                        self.step('repeat', ['create']), self.step('guarded', ['sync'])])]
                rows, info = checks_ex(subject)
                self.assertEqual([r['selector'] for r in rows if r['family'] is None], ['owner/write/0'])
                self.assertEqual([r for r in info['removed'] if r['runbook']], [])
                document = self.plan(subject)
                self.assertEqual(next(r['invocations'] for r in document['invocations']
                    if r['target'] == {'words': ['list']}), 8)
                self.verify_kit(subject, document)

    def test_removed_checks_only_from_trimmed_prefix(self):
        subject = version13()
        subject['live']['commands'][4]['remote_safe'] = 'once'
        subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
        subject['live']['runbooks'] = [
            dict(name='owner', modes=['live'], steps=[self.step('write', ['create'])]),
            dict(name='removed', modes=['live'], steps=[self.step('blocked', ['get']),
                self.step('repeat', ['create']), self.step('after', ['list'], 'token-economy')])]
        rows, info = checks_ex(subject)
        self.assertEqual([(r['runbook'], r['dimension']) for r in info['removed'] if r['runbook']],
                         [('removed', 'execution')])
        self.assertNotIn('token-economy', info['gaps'])
        document = self.plan(subject)
        self.verify_kit(subject, document)

    def test_step_without_in_scope_checks_still_writes(self):
        subject = version13()
        # The ordinary writer still runs its authored step even though the step
        # has only a destructive-guard check, outside this scope.
        subject['commands'][4].update(byte_bound=None, exit_codes=None)
        subject['live']['commands'][4]['local_writes'] = True
        subject['live']['runbooks'] = [dict(name='authored', modes=['live'],
            steps=[self.step('write', ['create'], 'destructive-guard')])]
        document = self.plan(subject)
        # The two injected retries and this authored step each forward a write.
        row = next(r for r in document['invocations'] if r['target'] == {'words': ['create']})
        self.assertEqual((row['invocations'], row['remote_write_runs']), (3, 3))
        self.assertIn('remote_writes', document['notices'])
        self.assertFalse(any(r['family'] is None for r in checks(subject)))
        self.verify_kit(subject, document)
        # Exclusion still removes a book whose checks are outside scope, without
        # inventing a gap for those checks or pricing any of its steps.
        subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
        subject['live']['runbooks'][0]['steps'].append(self.step('blocked', ['get'], 'destructive-guard'))
        document = self.plan(subject)
        row = next(r for r in document['invocations'] if r['target'] == {'words': ['create']})
        self.assertEqual((row['invocations'], row['remote_write_runs']), (2, 2))
        self.assertNotIn('destructive-guard', document['gaps'])
        self.verify_kit(subject, document)


class CollectionFourTests(unittest.TestCase):
    """QL66, QL67, QL68, QP23: the clauses collection 1.4 adds to the required set."""

    def test_placeholder_candidates_include_bare(self):
        for bare in (False, True):
            for field in ('class', 'local_writes'):
                subject = version13()
                if bare:
                    subject['commands'][0]['words'] = []
                    subject['live']['commands'][0]['words'] = []
                    subject['live']['sync'] = 'none'
                owner = subject['commands'][0] if field == 'class' else subject['live']['commands'][0]
                owner[field] = {'placeholder': 'Supply the missing declaration.'}
                selectors = {r['selector'] for r in checks(subject)}
                for family in ('byte_bound', 'exit_codes', 'store_unchanged'):
                    self.assertIn(family + '/' + ('bare' if bare else 'list'), selectors)

    def test_arguments_resolve_excluded_command(self):
        for source in ('live_args', 'store_only_args'):
            subject = version13()
            longer = json.loads(json.dumps(subject['commands'][0]))
            longer['words'] = ['list', 'detail']
            subject['commands'].append(longer)
            entry = json.loads(json.dumps(subject['live']['commands'][0]))
            entry['words'] = longer['words']
            entry['must_not_run'] = 'Do not run this command.'
            subject['live']['commands'].append(entry)
            if source == 'live_args':
                subject['live']['commands'][0]['live_args'] = ['detail']
                missing = {'byte_bound/list', 'exit_codes/list', 'store_unchanged/list', 'determinism:list', 'source_label/remote:list'}
            else:
                subject['live']['sync']['list']['store_only_args'] = ['detail']
                missing = {'sync/list', 'sync/completeness'}
            rows, info = checks_ex(subject)
            self.assertFalse(missing & {r['selector'] for r in rows})
            self.assertTrue(any(r['entries'] == [entry] for r in info['removed']))

    def test_removed_runbook_does_not_own_once_writer(self):
        subject = version13()
        writer = subject['live']['commands'][4]
        writer['remote_safe'] = 'once'
        subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
        check = dict(dimension='execution', predicate='exit_code', path=None, expected={'literal': 0},
                     precondition=None, exit_codes=None, expects_truncation=False, compares=None)
        def step(name, words):
            return dict(name=name, call={'words': words}, budget_seconds=30, checks=[check])
        subject['live']['runbooks'] = [
            dict(name='removed', modes=['live', 'replay'], steps=[step('write', ['create']), step('blocked', ['get'])]),
            dict(name='owner', modes=['live', 'replay'], steps=[step('write', ['create'])]),
            dict(name='repeat', modes=['live', 'replay'],
                 steps=[step('before', ['list']), step('write', ['create']), step('after', ['list'])])]
        rows, info = checks_ex(subject)
        self.assertEqual([r['selector'] for r in rows if r['family'] is None], ['owner/write/0', 'repeat/before/0'])
        self.assertEqual([r['runbook'] for r in info['removed'] if r['runbook']], ['removed', 'removed'])

    def test_hint_check(self):
        # QL66 and QL43's table: one check, family mcp, probe hints, never crediting, placed after
        # the listing, with no invocation; its parameters name every declared tool, sorted.
        rows = checks(name='mcp')
        selectors = [c['selector'] for c in rows]
        self.assertEqual(selectors.count('mcp/hints'), 1)
        self.assertEqual(selectors.index('mcp/hints'), selectors.index('mcp/listing') + 1)
        row = rows[selectors.index('mcp/hints')]
        self.assertEqual((row['family'], row['probe'], row['dimension']), ('mcp', 'hints', 'discoverability'))
        self.assertFalse(row['required']['crediting'])
        self.assertIsNone(row['preimage']['invocation'])
        self.assertEqual(row['preimage']['parameters'], {'tools': [
            {'name': 'create_item', 'remote_effect': 'writes', 'destructive': None},
            {'name': 'get_item', 'remote_effect': 'none', 'destructive': None},
            {'name': 'list_items', 'remote_effect': 'none', 'destructive': None},
            {'name': 'search_items', 'remote_effect': 'none', 'destructive': None}]})
        self.assertEqual(row['targets'], [dict(kind='invocation', id=row['id'], tier='live')])
        self.assertEqual([c['id'] for c in rows], [c['id'] for c in checks(name='mcp', mode='replay')])
        # Never placed without an MCP server, and the destructive declaration enters the id.
        self.assertNotIn('mcp/hints', [c['selector'] for c in checks()])
        subject = version13('mcp')
        subject['live']['mcp']['tools'][3]['destructive'] = True
        other = next(c for c in checks(subject, 'mcp') if c['selector'] == 'mcp/hints')
        self.assertNotEqual(other['id'], row['id'])
        self.assertEqual(other['preimage']['parameters']['tools'][0]['destructive'], True)

    def test_must_not_run_command(self):
        # QL67: every generated check that would run the command leaves; the rest stay.
        before = {c['selector'] for c in checks()}
        subject = version13()
        subject['live']['commands'][1]['must_not_run'] = 'Not allowed to run.'
        del subject['live']['commands'][1]['calls']
        del subject['live']['commands'][1]['cost_per_call']
        rows, info = checks_ex(subject)
        after = {c['selector'] for c in rows}
        self.assertEqual(before - after, {'byte_bound/get', 'exit_codes/get', 'store_unchanged/get', 'determinism:get',
            'error_path/unset:get', 'error_path/rejected:get', 'error_path/injected_429:get',
            'error_path/injected_5xx:get', 'error_path/closed_port:get'})
        self.assertEqual(after - before, set())
        self.assertEqual(info['gaps'], [])
        self.assertEqual([r['dimension'] for r in info['removed']].count('robustness'), 3)

    def test_must_not_run_sync_and_gaps(self):
        # QL67: the sync command takes every sync check with it. QL68: a dimension left with no
        # crediting check gets one gap check, in the order of credit-and-routes §2.
        before = {c['selector'] for c in checks()}
        subject = version13()
        subject['live']['commands'][5]['must_not_run'] = 'Not allowed to run.'
        rows, info = checks_ex(subject)
        after = {c['selector'] for c in rows}
        self.assertTrue({'sync/run', 'sync/list', 'sync/search', 'sync/nonsense', 'sync/count', 'sync/completeness'} <= before - after)
        self.assertEqual(info['gaps'], ['response-correctness', 'completeness-signaling'])
        gaps = [c for c in rows if c['family'] == 'exclusion']
        self.assertEqual([c['selector'] for c in gaps], ['exclusion/gap:response-correctness', 'exclusion/gap:completeness-signaling'])
        for gap in gaps:
            self.assertEqual(gap['probe'], 'gap')
            self.assertTrue(gap['required']['crediting'])
            self.assertIsNone(gap['preimage']['invocation'])
            self.assertEqual(gap['preimage']['parameters'], {'excluded': [{'words': ['sync']}]})
            self.assertEqual(gap['targets'], [dict(kind='invocation', id=gap['id'], tier='live')])
        self.assertEqual(len({c['id'] for c in rows}), len(rows))
        # The list command is the sync's list: the checks that run it leave, the sync stays.
        subject = version13()
        subject['live']['commands'][0]['must_not_run'] = 'Not allowed to run.'
        rows, info = checks_ex(subject)
        after = {c['selector'] for c in rows}
        self.assertTrue({'sync/list', 'sync/completeness', 'source_label/remote:list'} <= before - after)
        self.assertTrue({'sync/run', 'sync/search', 'sync/nonsense', 'sync/count'} <= after)
        self.assertEqual(info['gaps'], ['provenance-honesty', 'completeness-signaling'])

    def test_a_family_that_must_not_run_empties_places_no_empty_target(self):
        # The note in QL43: the empty-target check is decided as if nothing declared must_not_run.
        subject = version13()
        subject['commands'] = [subject['commands'][0]]
        subject['live']['commands'] = [subject['live']['commands'][0]]
        subject['live']['sync'] = 'none'
        subject['live']['commands'][0]['must_not_run'] = 'Not allowed to run.'
        rows, info = checks_ex(subject)
        self.assertEqual([c['selector'] for c in rows if c['family'] in ('byte_bound', 'exit_codes', 'store_unchanged')], [])
        self.assertIn('bounding', info['gaps'])

    def test_a_reader_tool_that_must_not_run(self):
        before = {c['selector'] for c in checks(name='mcp')}
        subject = version13('mcp')
        tool = subject['live']['mcp']['tools'][2]
        tool['must_not_run'] = 'Not allowed to run.'
        for member in ('calls', 'cost_per_call', 'arguments', 'budget_seconds'):
            del tool[member]
        rows, info = checks_ex(subject, 'mcp')
        after = {c['selector'] for c in rows}
        self.assertEqual(before - after, {'mcp/call:search_items', 'mcp/invalid:search_items', 'mcp/recovers:search_items', 'mcp/bounding:search_items'})
        self.assertIn('mcp/hints', after)
        # The output budget's tool takes the forced budget with it.
        subject = version13('mcp')
        tool = subject['live']['mcp']['tools'][0]
        tool['must_not_run'] = 'x'
        rows, info = checks_ex(subject, 'mcp')
        self.assertNotIn('mcp/forced_budget:list_items', {c['selector'] for c in rows})

    def test_a_runbook_with_a_step_that_uses_it_leaves(self):
        check = dict(dimension='output-conformance', predicate='json_path_equals', path='/id', expected={'literal': 'a'},
                     precondition=None, exit_codes=None, expects_truncation=False, compares=None)
        subject = version13()
        subject['live']['runbooks'] = [dict(name='reads', modes=['live', 'replay'], steps=[
            dict(name='get-a', call={'words': ['get', 'a']}, budget_seconds=30, checks=[check])])]
        self.assertIn('reads/get-a/0', {c['selector'] for c in checks(subject)})
        subject['live']['commands'][1]['must_not_run'] = 'Not allowed to run.'
        rows, info = checks_ex(subject)
        self.assertNotIn('reads/get-a/0', {c['selector'] for c in rows})
        self.assertEqual(info['gaps'], ['output-conformance'])
        self.assertEqual([r['runbook'] for r in info['removed'] if r['runbook']], ['reads'])

    def test_rows(self):
        # QP23: a command's rows enter the ids of the checks that read its runs; a reason makes
        # them neither crediting nor empty-satisfiable.
        base = {c['selector']: c for c in checks()}
        subject = version13()
        subject['commands'][0]['rows'] = {'live': {'format': 'json', 'pointer': '/records'}, 'may_be_empty': None}
        rows = {c['selector']: c for c in checks(subject)}
        reading = {'byte_bound/list', 'exit_codes/list', 'store_unchanged/list', 'determinism:list', 'source_label/remote:list'}
        for selector, row in rows.items():
            with self.subTest(selector=selector):
                self.assertEqual(row['id'] != base[selector]['id'], selector in reading)
        self.assertEqual(rows['byte_bound/list']['preimage']['parameters']['rows'],
                         {'location': {'format': 'json', 'pointer': '/records'}, 'may_be_empty': False})
        self.assertEqual(rows['byte_bound/list']['required']['crediting'], base['byte_bound/list']['required']['crediting'])
        subject['commands'][0]['rows']['may_be_empty'] = 'A new account holds no records.'
        reasoned = {c['selector']: c for c in checks(subject)}
        for selector in reading:
            with self.subTest(selector=selector, reason=True):
                self.assertEqual(reasoned[selector]['preimage']['parameters']['rows']['may_be_empty'], True)
                self.assertFalse(reasoned[selector]['required']['crediting'])
                self.assertFalse(reasoned[selector]['required']['empty_satisfiable'])
        # `none` and a declaration for another mode change nothing.
        for declared in ('none', {'offline': {'format': 'json', 'pointer': '/records'}, 'may_be_empty': None}):
            subject['commands'][0]['rows'] = declared
            self.assertEqual({c['selector']: c['id'] for c in checks(subject)}, {k: v['id'] for k, v in base.items()})


if __name__ == '__main__':
    unittest.main()
