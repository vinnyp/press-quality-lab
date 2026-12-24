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


def checks_ex(subject, name='cli', mode='live', scope=('conformance',)):
    return mirror.build_ex(subject, mode, directory=ROOT / 'testdata/live-subject/assets',
        observations=mirror.ids.load(PROFILES / (name + '.observations.json')), scope=scope)


def version13(name='cli'):
    subject = profile(name)
    subject['subject_file_version'] = '1.3'
    return subject


class CollectionFourTests(unittest.TestCase):
    """QL66, QL67, QL68, QP23: the clauses collection 1.4 adds to the required set."""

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
