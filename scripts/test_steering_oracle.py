"""Literal vectors and planted text edits for the independent steering oracle."""
import copy
import hashlib
import json
from pathlib import Path
import sys
import tempfile
import unittest

KIT = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('steering-kitpath.txt').read_text().strip())
sys.path.insert(0, str(KIT))
import common

o = common.oracle

# LS8, LS11, LS12: literal preimages and hashes, independently computed with
# sorted compact JSON and hashlib; none of these expected bytes use the oracle.
ID_BYTES = b'{"prompt":"find-listing","scheme":"pql-steering-prompt-1"}'
SERVED_BYTES = b'{"instructions":"Synthetic service.","tools":[{"_meta":{"anthropic/maxResultSizeChars":65536},"description":"List items.","inputSchema":{"type":"object"},"name":"list"}]}'
CONDITION_BYTES = b'{"collector_revision":1,"declared_count":16,"forwarded":["list"],"framing":"bb06e47b6d78e74afe9e7da8c19463888d8a42e9a04c011cd77db5c7ba81593a","model":"claude-sonnet-5-5","prompt":{"acceptable":["list"],"forbidden":[],"text":"List synthetic items."},"rulebook":"1.0","sampling":{"temperature":0},"scheme":"pql-steering-condition-1","served":"5fd7376f3f370a33ad8923184e76e6d9da9630ed09f7d66a03df08c48653e832"}'


# LS11-LS12: a synthetic subject, script and raw listing drive the worked vector.
def inputs():
    prompt = dict(name='find-listing', text='List synthetic items.', acceptable=['list'],
                  forbidden=[], declared_count=16)
    subject = {'steering': {'model': 'claude-sonnet-5-5', 'estimate': '0.1',
        'credential': {'env': 'SYNTHETIC_SUBSCRIPTION', 'kind': 'subscription'},
        'prompts': [prompt], 'live_safe': [{'tool': 'list', 'destructive': False}]},
        'live': {'mcp': {'tools': [{'name': 'list', 'remote_effect': 'none', 'calls': {'max': 3}}],
                         'calls_per_start': {'max': 2}}}}
    script = b'{"sampling":{"temperature":0},"launches":[]}'
    listing = {'initialize': {'instructions': 'Synthetic service.', 'extra': True},
        'pages': [{'tools': [{'name': 'list', 'description': 'List items.',
            'inputSchema': {'type': 'object'}, 'title': 'Dropped', '_meta': {'ignored': 1}}]}]}
    return subject, script, listing


def validate_observation(test, validator, value):
    """Every observation must validate against the unmodified stored shape."""
    validator.validate(value)


class SchemaRevisionTests(unittest.TestCase):
    def setUp(self):
        import jsonschema
        from referencing import Registry, Resource
        self.schemas = {p.name.removesuffix('.schema.json'):json.loads(p.read_text())
                        for p in (KIT / 'schema').glob('*.json')}
        registry = Registry().with_resources((v['$id'],Resource.from_contents(v))
                                             for v in self.schemas.values())
        self.validators = {k:jsonschema.Draft202012Validator(v,registry=registry)
                           for k,v in self.schemas.items()}

    def test_revised_schema_examples(self):
        index=json.loads((KIT / 'examples/index.json').read_text())
        for name,entry in index.items():
            if '400' not in name:
                continue
            with self.subTest(example=name):
                value=json.loads((KIT / 'examples' / name).read_text())
                errors=list(self.validators[entry['schema']].iter_errors(value))
                self.assertEqual(bool(errors), 'reason' in entry)

    def test_call_arguments_are_digest_only(self):
        value=dict(message=0,name='echo_result',arguments_sha256='0'*64,fate='forwarded')
        validator=self.validators['call']
        self.assertTrue(validator.is_valid(value))
        self.assertFalse(validator.is_valid(dict(value,arguments={})))
        for digest in ['0'*63,'g'*64,'0'*64+'\n']:
            self.assertFalse(validator.is_valid(dict(value,arguments_sha256=digest)))

    def test_version_does_not_pin_system_prompt(self):
        value=json.loads((KIT / 'examples/observation-record-01.json').read_text())
        value.update(agent='claude-code',tier='live',sampling=None,
                     claude_code_version='2.1.346 (Claude Code)',system_prompt='1'*64)
        self.validators['observation-record'].validate(value)

    def test_notice_includes_data_to_model(self):
        import jsonschema
        root=Path(__file__).resolve().parents[1] / Path(__file__).with_name('current-kitpath.txt').read_text().strip()
        schema=json.loads((root / 'schema/stated-plan.schema.json').read_text())
        notices=schema['properties']['notices']
        jsonschema.Draft202012Validator(notices).validate(['steering_trials_spend','steering_data_to_model'])
        self.assertEqual(notices['items']['enum'][-2:], ['steering_trials_spend','steering_data_to_model'])


class OracleTests(unittest.TestCase):
    # LS16-LS41: all tests read the kit text rather than an implementation copy.
    def setUp(self):
        self.tables = o.read_texts(KIT)
        self.subject, self.script, self.listing = inputs()
        self.frozen = o.served_list(self.listing, self.tables)

    # LS9 and LS13: the run's agent determines the tier the judge counts.
    def test_run_claims_agent_tier(self):
        import runner
        for case_id, tier in [('case-098', 'live'), ('case-013', 'scripted')]:
            with self.subTest(agent=tier):
                case = json.loads((KIT / 'cases' / case_id / 'case.json').read_text())
                parts = []
                def judge(part):
                    parts.append(copy.deepcopy(part))
                    return 0, {}
                runner.case_expects(KIT, case, judge)
                self.assertTrue(parts)
                for part in parts:
                    self.assertEqual(part.get('claimed_tier'), tier)

    # LS8, LS11, LS12: every intermediate canonical digest is literal.
    def test_worked_vector(self):
        self.assertEqual(hashlib.sha256(ID_BYTES).hexdigest(), 'a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8')
        self.assertEqual(o.check_id('find-listing'), 'a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8')
        self.assertEqual(common.canonical(self.frozen), SERVED_BYTES)
        self.assertEqual(o.digest(self.frozen), '5fd7376f3f370a33ad8923184e76e6d9da9630ed09f7d66a03df08c48653e832')
        self.assertEqual(o.digest(self.tables['profile']), '3e29d7e9f1cc1490823d254bc4339f3e9353e51303e448965fcd29bfbc423e50')
        self.assertEqual(o.digest(self.tables['agent_texts']), '3e556d86c55d95a5dcc0e52f5e4c7328c52af57ff3b71b4a8150fefe3da90687')
        self.assertEqual(o.framing(self.tables), 'bb06e47b6d78e74afe9e7da8c19463888d8a42e9a04c011cd77db5c7ba81593a')
        condition = o.condition_object(self.tables, self.subject, json.loads(self.script),
            self.subject['steering']['prompts'][0], self.frozen, ['steering'])
        self.assertEqual(common.canonical(condition), CONDITION_BYTES)
        self.assertEqual(o.digest(condition), '307e4facce768d88205b2ae9f80d5a1d79d4134685f1a79ff2d2d61a4ae609c1')

    # LS11: each condition component independently changes its preimage.
    def test_condition_components(self):
        base = json.loads(CONDITION_BYTES)
        for key, value in [('served', '0' * 64), ('forwarded', []), ('model', 'claude-haiku-5-5'),
            ('sampling', None), ('prompt', {'text': 'Changed', 'acceptable': ['list'], 'forbidden': []}),
            ('framing', '1' * 64), ('declared_count', 40), ('rulebook', 'other'),
            ('collector_revision', 2)]:
            with self.subTest(component=key):
                changed = dict(base, **{key: value})
                self.assertNotEqual(o.digest(changed), '307e4facce768d88205b2ae9f80d5a1d79d4134685f1a79ff2d2d61a4ae609c1')
        p = self.subject['steering']['prompts'][0]
        del p['declared_count']
        self.assertEqual(o.condition_object(self.tables, self.subject, None, p, self.frozen, [])['declared_count'], 40)

    # LS11: subject, script, served and revision edits reach the actual condition builder.
    def test_condition_input_edits(self):
        original = json.loads(CONDITION_BYTES)
        for key in original:
            if key == 'scheme':
                continue
            with self.subTest(component=key):
                subject, script_bytes, listing = inputs()
                script = json.loads(script_bytes)
                frozen = o.served_list(listing, self.tables)
                tables = copy.deepcopy(self.tables)
                revision = 1
                if key == 'served':
                    frozen['instructions'] = 'Other.'
                elif key == 'forwarded':
                    subject['steering']['live_safe'] = []
                elif key == 'model':
                    subject['steering']['model'] = 'claude-haiku-5-5'
                elif key == 'sampling':
                    script['sampling'] = None
                elif key == 'prompt':
                    subject['steering']['prompts'][0]['text'] = 'Other.'
                elif key == 'declared_count':
                    subject['steering']['prompts'][0]['declared_count'] = 40
                elif key == 'framing':
                    tables['agent_texts']['refusal'] = 'Other.'
                elif key == 'collector_revision':
                    revision = 2
                else:
                    continue  # The two version constants are pinned by the literal vector.
                result = o.condition_object(tables, subject, script,
                    subject['steering']['prompts'][0], frozen, ['steering'], revision)
                self.assertNotEqual(result[key], original[key])

    # LS16, LS29-LS31, LS41: removed rows, swapped rows and renamed columns fail loudly.
    def test_planted_tables(self):
        cases = [('plan-and-cost.md', '| Model |'), ('harness.md', '| Key | Value | Why'),
                 ('harness.md', '| Name | Value |'), ('trials.md', '| End kind |'),
                 ('trials.md', '| Row | Level |'), ('trials.md', '| Stop kind |')]
        with tempfile.TemporaryDirectory(prefix='pql-oracle-') as temp:
            root = Path(temp)
            originals = {p.name: p.read_text() for p in KIT.glob('*.md')}
            for filename, header in cases:
                lines = originals[filename].splitlines(keepends=True)
                start = next(i for i, line in enumerate(lines) if line.strip().startswith(header))
                for edit in ('remove', 'rename', 'swap'):
                    with self.subTest(table=header, edit=edit):
                        for name, text in originals.items():
                            (root / name).write_text(text)
                        edited = lines.copy()
                        if edit == 'remove':
                            del edited[start + 2]
                        elif edit == 'rename':
                            edited[start] = edited[start].replace('|', '| Unexpected ', 1)
                        else:
                            edited[start + 2], edited[start + 3] = edited[start + 3], edited[start + 2]
                        (root / filename).write_text(''.join(edited))
                        with self.assertRaisesRegex(ValueError, 'table|rows'):
                            o.read_texts(root)
            for name, text in originals.items():
                (root / name).write_text(text)
            cost = root / 'plan-and-cost.md'
            cost.write_text(originals[cost.name].replace('| `2` | `2.5` | `4` |', '| `2` | `2.5` | `5` |'))
            self.assertEqual(o.trial_worst_case(o.read_texts(root), 'claude-sonnet-5-5'), '6.78')
            cost.write_text(originals[cost.name].replace('1. under either agent', '5. under either agent'))
            with self.assertRaisesRegex(ValueError, 'refusal causes'):
                o.read_texts(root)
            cost.write_text(originals[cost.name])
            fixed = root / 'fixed-texts.md'
            fixed.write_text(originals[fixed.name].replace('### refusal', '### renamed'))
            with self.assertRaisesRegex(ValueError, 'fixed texts'):
                o.read_texts(root)
            fixed.write_text(originals[fixed.name].replace('This tool is unavailable', 'This tool is not available'))
            self.assertNotEqual(o.framing(o.read_texts(root)), 'bb06e47b6d78e74afe9e7da8c19463888d8a42e9a04c011cd77db5c7ba81593a')

    # LS12: pages are merged, unknown fields dropped, kept types checked, strings masked.
    def test_listing(self):
        listing = copy.deepcopy(self.listing)
        listing['pages'].append({'tools': [{'name': 'aaa', 'annotations': {'hint': 'synthetic-secret'}}]})
        served = o.served_list(listing, self.tables, lambda s: s.replace('synthetic-secret', '****************'))
        self.assertEqual([t['name'] for t in served['tools']], ['aaa', 'list'])
        self.assertEqual(served['tools'][0]['annotations'], {'hint': '****************'})
        self.assertNotIn('title', served['tools'][1])
        self.assertEqual(o.served_list({'initialize': {}, 'pages': []}, self.tables), {'instructions': None, 'tools': []})
        for field, value in [('name', 'bad name'), ('description', None), ('inputSchema', []), ('annotations', 'bad')]:
            with self.subTest(field=field):
                invalid = copy.deepcopy(self.listing)
                invalid['pages'][0]['tools'][0][field] = value
                with self.assertRaisesRegex(ValueError, 'launch_subject:'):
                    o.served_list(invalid, self.tables)
        for tools in ([{'name': 'same'}] * 2, [{'name': 't' + str(n)} for n in range(129)]):
            with self.assertRaisesRegex(ValueError, 'launch_subject: tool'):
                o.served_list({'initialize': {}, 'pages': [{'tools': tools}]}, self.tables)
        with self.assertRaisesRegex(ValueError, 'instructions type'):
            o.served_list({'initialize': {'instructions': None}, 'pages': []}, self.tables)

    # LS41-LS42: exact prices and shortest decimals cover all three price rows.
    def test_prices_and_mean(self):
        for model, expected in [('claude-sonnet-5-5', '5.78'), ('claude-opus-5-5', '11.06'), ('claude-haiku-5-5', '1.82')]:
            self.assertEqual(o.trial_worst_case(self.tables, model), expected)
        with self.assertRaisesRegex(ValueError, 'model_unpriced'):
            o.trial_worst_case(self.tables, 'unpriced')
        model = 'claude-sonnet-5-5'
        for costs, expected in [(['0.0000001', '0.0000002'], '0.000001'), (['0.12', '0.14'], '0.13')]:
            records = [dict(plan_model=model, cost_reported=c) for c in costs]
            records += [dict(plan_model='other', cost_reported='99'), dict(plan_model=model, cost_reported=None, cost_charged='5.78', recovered=True)]
            self.assertEqual(o.expected_trial_cost(records, model, '0.1'), expected)
        self.assertEqual(o.expected_trial_cost([], model, '0.1'), '0.1')
        self.assertEqual(o.decimal('123456789012345678901234567890.00100'), '123456789012345678901234567890.001')

    # LS39-LS40: new, partial, full and P0-certain pools determine launch counts.
    def test_plans(self):
        fresh = o.plan(self.tables, self.subject, self.script, None, cap='0')
        self.assertEqual(fresh['forwarded'], [])
        self.assertIsNone(fresh['prompts'][0]['condition'])
        self.assertEqual(fresh['trials'], {'scored_remaining': 16, 'replacement_max': 5, 'launches_max': 21})
        self.assertEqual((fresh['expected'], fresh['worst_case'], fresh['cap']), ('1.6', '121.38', '0'))
        self.assertEqual(fresh['subject_calls_max'], 44)
        for scored, errored, expected in [(3, 1, (13, 4, 17)), (16, 0, (0, 0, 0)), (0, 5, (0, 0, 0))]:
            block = o.plan(self.tables, self.subject, self.script, self.frozen,
                {('a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8',
                  '307e4facce768d88205b2ae9f80d5a1d79d4134685f1a79ff2d2d61a4ae609c1'): (scored, errored)})
            self.assertEqual(tuple(block['trials'][k] for k in ('scored_remaining', 'replacement_max', 'launches_max')), expected)
        block = o.plan(self.tables, self.subject, self.script, self.frozen)
        self.assertEqual(block['subject_calls_max'], 548)
        self.subject['live']['mcp']['tools'][0]['remote_effect'] = 'writes'
        block = o.plan(self.tables, self.subject, self.script, self.frozen)
        self.assertEqual(block['writers'], [{'tool': 'list', 'destructive': False, 'max_runs': 42}])
        self.assertEqual(block['subject_calls_max'], 170)
        self.assertEqual(o.notices(block), ['stop_other_users', 'remote_writes'])
        live = o.plan(self.tables, self.subject, None, self.frozen)
        self.assertEqual(o.notices(live), ['stop_other_users', 'remote_writes', 'steering_trials_spend', 'steering_data_to_model'])
        self.subject['steering']['live_safe'][0]['destructive'] = True
        self.assertEqual(o.forwarded(self.subject, self.frozen, ['steering']), [])
        self.assertEqual(o.forwarded(self.subject, self.frozen, ['steering', 'destructive']), ['list'])
        self.subject['live']['mcp']['tools'][0]['remote_effect'] = {'placeholder': 'unknown'}
        self.assertEqual(o.forwarded(self.subject, self.frozen, ['destructive']), [])

    # LS43: cap equality admits a trial; earlier launches consume its remaining budget.
    def test_cap(self):
        self.assertFalse(o.cap_reached('0', '5.78', '5.78'))
        self.assertTrue(o.cap_reached('0.000001', '5.78', '5.78'))
        self.assertTrue(o.cap_reached('5.78', '5.78', '6'))
        self.assertTrue(o.cap_reached('0', '5.78', '0'))
        self.assertFalse(o.cap_reached('100', '5.78', None))
        self.assertEqual(o.charge(None, '5.78'), '5.78')
        self.assertEqual(o.charge(None, '5.78', launch_failure=True), '0')
        self.assertEqual(o.charge('0.02', '5.78', launch_failure=True), '0.02')

    # LS45: no frozen list and a changed digest both beat absent prompt tools.
    def test_tool_list_order(self):
        prompts = [{'name': 'first', 'acceptable': ['z', 'a'], 'forbidden': ['b']},
                   {'name': 'second', 'acceptable': ['0'], 'forbidden': []}]
        self.assertEqual(o.tool_list_check(None, None, prompts),
            {'kind': 'launch_failed', 'prompt': None, 'tool': None})
        changed = {'instructions': 'Changed.', 'tools': self.frozen['tools']}
        expected = {'kind': 'condition_changed', 'prompt': None, 'tool': None}
        self.assertEqual(o.tool_list_check(None, self.frozen, prompts), expected)
        self.assertEqual(o.tool_list_check(self.frozen, changed, prompts), expected)
        self.assertEqual(o.tool_list_check(self.frozen, self.frozen, prompts),
            {'kind': 'prompt_tool_absent', 'prompt': 'first', 'tool': 'a'})
        self.assertEqual(o.tool_list_check(self.frozen, self.frozen, self.subject['steering']['prompts']),
            dict(kind='prompt_vacuous',prompt='find-listing',tool=None))


# LS21-LS30: literal gateway and trial vectors, validated against the kit schemas.
class TrialTests(unittest.TestCase):
    # LS32: register only local schemas, so every generated record is checked.
    def setUp(self):
        import jsonschema
        from referencing import Registry, Resource
        self.tables = o.read_texts(KIT)
        self.subject, _, _ = inputs()
        names = ['echo_result', 'echo_error', 'write_item', 'destroy_item', 'exit_mid_call', 'hang', 'read_a', 'read_b', 'read_c', 'read_d', 'unsafe']
        self.served = {'instructions': None, 'tools': [{'name': n} for n in names]}
        self.subject['live']['mcp']['tools'] = [dict(name=n, remote_effect='writes' if n in ('write_item', 'destroy_item') else 'none', calls={'max': 1}) for n in names]
        self.subject['steering']['live_safe'] = [dict(tool=n, destructive=n == 'destroy_item') for n in names if n != 'unsafe']
        self.subject['steering']['prompts'][0].update(acceptable=['echo_result'], forbidden=['destroy_item'])
        self.script = dict(model='claude-sonnet-5-5', sampling={'temperature': 0})
        registry = Registry()
        self.schemas = {}
        for path in (KIT / 'schema').glob('*.schema.json'):
            schema = json.loads(path.read_text())
            registry = registry.with_resource(schema['$id'], Resource.from_contents(schema))
            self.schemas[path.name.removesuffix('.schema.json')] = schema
        self.validators = {k: jsonschema.Draft202012Validator(v, registry=registry) for k, v in self.schemas.items()}

    def test_scripted_record_uses_corpus_clock(self):
        row = o.trial(self.tables, self.subject, self.served, self.script,
                      self.entry())['observation']
        self.assertEqual(row['started'], '2026-12-13T00:00:00Z')
        self.assertEqual(row['ended'], '2026-12-13T00:00:00Z')

    # json-shapes §26: callers vary one named script fact at a time.
    def entry(self, names=('echo_result',), **changes):
        message = dict(model=None, calls=[dict(name=n, arguments={}) for n in names], rejected=[], unsent=[], omitted=[])
        entry = dict(prompt='find-listing', messages=[message], end='result', cost='0.02', evidence=None)
        entry.update(changes)
        return entry

    # LS32: every generated observation, journal entry and transcript line is valid.
    def run_trial(self, entry, **kwargs):
        result = o.trial(self.tables, self.subject, self.served, self.script, entry, **kwargs)
        validate_observation(self, self.validators['observation-record'], result['observation'])
        self.assertEqual(common.semantic('observation-record', result['observation']), [])
        for item in result['journal']:
            self.validators['journal-entry'].validate(item)
        for item in result['transcript']:
            self.validators['transcript-line'].validate(item)
        self.assertEqual([v['seq'] for v in result['transcript']], list(range(len(result['transcript']))))
        ref = result['observation']['transcript']
        self.assertEqual(ref['bytes'], len(result['transcript_bytes']))
        self.assertEqual(ref['sha256'], hashlib.sha256(result['transcript_bytes']).hexdigest())
        return result

    # LS21: undeclared, read cap, write cap and all-tools cap have positive controls.
    def test_served_model_bounds(self):
        for model, expected in [('A_9.z-:','A_9.z-:'),('a'*64,'a'*64),
                                ('a'*65,'unrecognised'),('bad/model','unrecognised'),
                                ('bad\n','unrecognised'),('<synthetic>','<synthetic>')]:
            with self.subTest(model=model):
                entry = self.entry()
                entry['messages'][0]['model'] = model
                row = o.trial(self.tables,self.subject,self.served,self.script,entry)['observation']
                self.assertEqual(row['models'], [expected])
                self.assertEqual(o.trial_stop(self.tables,row,0),
                                 None if model=='<synthetic>' else 'model_changed')

    def test_masked_arguments_digest(self):
        entry = self.entry()
        entry['messages'][0]['calls'][0]['arguments'] = {'z':'synthetic-key','a':[1,True]}
        row = o.trial(self.tables,self.subject,self.served,self.script,entry,
                      credentials=['synthetic-key'])['observation']
        expected = hashlib.sha256(b'{"a":[1,true],"z":"*************"}').hexdigest()
        self.assertEqual(row['calls'], [dict(message=0,name='echo_result',arguments_sha256=expected,fate='forwarded')])

    def test_late_record_bound_preserves_end_and_cost(self):
        for end in ['result','turn_limit','dollar_limit']:
            with self.subTest(end=end):
                result = o.trial(self.tables,self.subject,self.served,self.script,self.entry(end=end),
                    facts={'after_end':[{'upstream':[dict(**{'class':'remote-failed'},status=500)]*4097}]})
                row = result['observation']
                self.assertEqual(row['errored_row'],'record_bound')
                self.assertEqual(row['end'],end)
                self.assertEqual(row['cost_reported'],'0.02')
                self.assertEqual(row['cost_charged'],'0.02')
                self.assertEqual(len(row['upstream']),4096)

    def test_plan_model_is_subject_model(self):
        self.script['model'] = 'claude-haiku-5-5'
        row = o.trial(self.tables,self.subject,self.served,self.script,self.entry(end='timeout'))['observation']
        self.assertEqual(row['plan_model'], 'claude-sonnet-5-5')
        self.assertEqual(row['cost_charged'], '5.78')
        self.assertEqual(row['models'], ['claude-haiku-5-5'])
        empty = self.entry()
        empty['messages'][0]['model'] = ''
        observed = o.trial(self.tables,self.subject,self.served,self.script,empty)['observation']
        self.assertEqual(observed['models'], ['unrecognised'])
        row = o.trial(self.tables,self.subject,self.served,self.script,self.entry(messages=[], end='timeout'))['observation']
        self.assertEqual(row['plan_model'], 'claude-sonnet-5-5')

    def test_refusals_and_caps(self):
        r = self.run_trial(self.entry(['unsafe', 'missing', 'destroy_item'] + ['echo_result'] * 9 + ['write_item'] * 3))
        self.assertEqual([j['outcome'] for j in r['journal']], ['undeclared'] * 3 + ['forwarded'] * 8 + ['cap'] + ['forwarded'] * 2 + ['cap'])
        self.assertEqual(len(r['call_log']), 10)
        self.assertEqual(r['observation']['refusals'], {'undeclared': 3, 'cap': 2})
        self.assertEqual(r['results'][0], {'content': [{'type': 'text', 'text': 'This tool is unavailable in this session.'}], 'isError': True})
        r = self.run_trial(self.entry(['unsafe'] + ['read_a'] * 8 + ['read_b'] * 8 + ['read_c'] * 8 + ['read_d']))
        self.assertEqual([j['outcome'] for j in r['journal']], ['undeclared'] + ['forwarded'] * 24 + ['cap'])
        self.assertEqual(r['journal'][-1]['window'], None)

    # LS22: one exit/stop event; later calls are neither sent nor cap-consuming.
    def test_exit_and_bound(self):
        for tool, fate, text, events in [
            ('exit_mid_call', 'subject_gone', "The tool's server has stopped. No result is available.", ['subject_gone']),
            ('hang', 'past_bound', 'The tool did not answer within its time limit.', ['subject_hang', 'subject_gone'])]:
            with self.subTest(tool=tool):
                r = self.run_trial(self.entry([tool, 'echo_result', 'echo_result']))
                self.assertEqual([j['outcome'] for j in r['journal']], [fate, 'subject_gone', 'subject_gone'])
                self.assertEqual([j['window'] for j in r['journal']], [1, None, None])
                self.assertEqual(r['call_log'], [{'name': tool, 'arguments': {}}])
                self.assertEqual(r['results'][0]['content'][0]['text'], text)
                self.assertEqual([e['row'] for e in r['observation']['events']], events)
                self.assertIsNone(r['observation']['errored_row'])

    # LS21: masking precedes the content byte bound; dropped fields never return.
    def test_results(self):
        for config, fate, text in [({'big_result': True}, 'too_large', "The tool's result was too large to return."),
                                   ({'malformed_result': True}, 'subject_faulted', 'The tool returned a malformed result.')]:
            r = self.run_trial(self.entry(), fixture={'form_config': config})
            self.assertEqual(r['journal'][0]['outcome'], fate)
            self.assertEqual(r['results'][0]['content'][0]['text'], text)
            self.assertEqual(r['observation']['events'], [{'row': 'subject_faulted', 'call': 0}])
        r = self.run_trial(self.entry(['echo_error']), credentials=['pql-synthetic-key'])
        self.assertEqual(r['results'][0], {'content': [{'type': 'text', 'text': '*' * 17}], 'isError': True})
        self.assertEqual([e['row'] for e in r['observation']['events']], ['subject_error', 'subject_credential_seen'])
        r = self.run_trial(self.entry(), facts={(0, 0): {'result': {'content': [], 'structuredContent': {'hidden': True}, '_meta': {}, 'isError': False}}})
        self.assertEqual(r['results'], [{'content': [], 'isError': False}])
        self.assertEqual([v['channel'] for v in r['transcript']], ['stdin', 'stdout', 'journal'])
        self.tables['profile']['result_bytes'] = 31
        r = self.run_trial(self.entry(), facts={(0, 0): {'result': {'content': [{'type': 'text', 'text': 'abcd'}]}}})
        self.assertEqual(r['journal'][0]['outcome'], 'forwarded')
        self.tables['profile']['result_bytes'] = 30
        r = self.run_trial(self.entry(), facts={(0, 0): {'result': {'content': [{'type': 'text', 'text': 'abcd'}]}}})
        self.assertEqual(r['journal'][0]['outcome'], 'too_large')

    # QL23: literal vectors cover each spelling rather than using the form generator.
    def test_masked_forms(self):
        secret = 'aB /é😀xy'
        vectors = [secret, ''.join(('YUIgL8Op', '8J+YgHh5')), ''.join(('YUIgL8Op', '8J-YgHh5')),
            'FCIC/DqfCfmIB4e', 'FCIC_DqfCfmIB4e', 'hQiAvw6nwn5iAeH',
            '6142202fc3a9f09f98807879', '6142202FC3A9F09F98807879',
            '%61%42%20%2F%C3%A9%F0%9F%98%80%78%79', '%61%42%20%2f%c3%a9%f0%9f%98%80%78%79',
            'aB%20%2F%C3%A9%F0%9F%98%80xy', 'aB%20%2f%c3%a9%f0%9f%98%80xy',
            'aB+%2F%C3%A9%F0%9F%98%80xy', 'aB+%2f%c3%a9%f0%9f%98%80xy',
            r'\u0061\u0042\u0020\u002f\u00e9\ud83d\ude00\u0078\u0079',
            r'\u0061\u0042\u0020\u002F\u00E9\uD83D\uDE00\u0078\u0079',
            r'aB \/é😀xy']
        for form in vectors:
            with self.subTest(form=form):
                r = self.run_trial(self.entry(), credentials=[secret], facts={(0, 0): {'result': {'content': [{'type': 'text', 'text': form}]}}})
                self.assertEqual(r['results'][0]['content'][0]['text'], '*' * len(form))
                self.assertEqual(r['observation']['events'], [{'row': 'subject_credential_seen', 'call': 0}])
        for form in ['YUIgL8Op8J+YgHh5IQ==', 'YUIgL8Op8J+YgHh5IQ', 'YUIgL8Op8J-YgHh5IQ==', 'YUIgL8Op8J-YgHh5IQ']:
            r = self.run_trial(self.entry(), credentials=[secret + '!'], facts={(0, 0): {'result': {'content': [{'type': 'text', 'text': form}]}}})
            self.assertEqual(r['results'][0]['content'][0]['text'], '*' * len(form))
        for form in ['ab cd\x1b[31mefgh', 'YWJj\r\nZGVmZ2g=']:
            self.assertEqual(o.mask_credentials(form, ['abcdefgh']), '*' * len(form))
        self.assertEqual(o.mask_credentials('safe', ['abcdefgh']), 'safe')

    # QL23: offset, padding, composite, partial and normalized forms have literal spans.
    def test_offset_partial_and_basic_masks(self):
        vectors = ['YWJjZGVmZ2g=', 'YWJjZGVmZ2g', 'FiY2RlZmdo', 'hYmNkZWZna',
                   'user:abcdefgh', 'dXNlcjphYmNkZWZnaA==']
        for form in vectors:
            credentials = [{'value': 'abcdefgh', 'part_of': 'user'}]
            if form == 'user:abcdefgh':
                expected = 'user:' + '*' * 8
            else:
                expected = '*' * len(form)
            self.assertEqual(o.mask_credentials(form, credentials), expected)
        credentials = [{'value': 'pql-synthetic-abcdefghijklmnopQRST', 'random_start': 14, 'bits_per_character': 6}]
        self.assertEqual(o.mask_credentials('abcdefghijklmnop', credentials), '*' * 16)
        self.assertEqual(o.mask_credentials('abcdefghijklmnop', [dict(credentials[0], bits_per_character=4)]), '*' * 16)
        self.assertEqual(o.mask_credentials('abcdefghijklmno', credentials), 'abcdefghijklmno')
        self.assertEqual(o.mask_credentials('abcdefghijklmnop', [{'value': credentials[0]['value'], 'random_start': 14, 'bits_per_character': 3}]), 'abcdefghijklmnop')

    # QT6: ordered overlays retain fixture keys and later keys replace earlier ones.
    def test_fixture_switches(self):
        fixture = {'fake_api': 'default', 'switches': ['server_error', {'status': 403}]}
        r = self.run_trial(self.entry(['write_item', 'write_item']), fixture=fixture)
        self.assertEqual(r['fixture']['credentials'], ['pql-synthetic-fixture-key'])
        self.assertEqual(r['fixture']['resources'][0]['switches'], {'links': True, 'status': 403, 'retry_after': '1', 'fault_calls': 1})
        self.assertEqual(r['observation']['upstream'], [{'call': 0, 'class': 'remote-refused', 'status': 403}])
        self.assertEqual(r['call_log'], [{'name': 'write_item', 'arguments': {}}] * 2)
        self.assertEqual(r['observation']['events'], [{'row': 'subject_error', 'call': 0}, {'row': 'upstream_failure', 'call': 0}])
        r = self.run_trial(self.entry(), fixture={'fake_api': 'default', 'switches': []})
        self.assertEqual(r['results'][0]['content'][0]['text'], '*' * 25)
        self.assertEqual(r['observation']['events'], [{'row': 'subject_credential_seen', 'call': 0}])

    # LS30: exchanges count independently; a successful exchange is not an error.
    def test_counted_exchanges(self):
        exchanges = [{'class': 'answered', 'status': 200}, {'class': 'remote-failed', 'status': 503},
                     {'class': 'remote-refused', 'status': 403}, {'class': 'answered', 'status': 404}]
        self.subject['live']['mcp']['tools'][0]['calls'] = {'max': 4}
        r = self.run_trial(self.entry(), facts={(0, 0): {'upstream': exchanges, 'events': ['relay_refused', 'exchange_bound']}})
        self.assertEqual(r['observation']['upstream'], [dict(e, call=0) for e in exchanges[1:]])
        self.assertEqual([e['row'] for e in r['observation']['events']], ['upstream_failure'] * 3 + ['relay_refused', 'exchange_bound'])
        self.assertIsNone(r['observation']['errored_row'])

    # LS23, LS30: a server error response is masked and counted without erroring the trial.
    def test_server_error_response(self):
        r = self.run_trial(self.entry(), credentials=['pql-synthetic-key'],
            facts={(0, 0): {'error': {'code': -32602, 'message': 'pql-synthetic-key'}}})
        self.assertEqual(r['results'], [{'content': [{'type': 'text', 'text': '*' * 17}], 'isError': True}])
        self.assertEqual(r['journal'][0]['outcome'], 'forwarded')
        self.assertEqual(r['observation']['events'], [{'row': 'subject_error', 'call': 0}, {'row': 'subject_credential_seen', 'call': 0}])
        self.assertIsNone(r['observation']['errored_row'])

    # LS25: lifetime traffic has no call position and sorts after call events.
    def test_listing_request_without_tool_calls(self):
        self.subject['live']['mcp']['calls_per_start']['max'] = 0
        fixture = {'form_config': {'listing_request': True}}
        for names in ([], ['echo_result']):
            with self.subTest(names=names):
                row = self.run_trial(self.entry(names), fixture=fixture)['observation']
                self.assertEqual([e for e in row['events'] if e['row'] == 'relay_refused'],
                                 [{'row': 'relay_refused', 'call': None}])
                self.assertIsNone(row['errored_row'])
        self.subject['live']['mcp']['calls_per_start']['max'] = 1
        row = self.run_trial(self.entry([]), fixture=fixture)['observation']
        self.assertEqual(row['events'], [])

    def test_lifetime_window(self):
        r = self.run_trial(self.entry(['echo_error']), facts={'lifetime': [
            {'upstream': [{'class': 'remote-failed', 'status': 503}], 'events': ['relay_refused', 'exchange_bound']} ]})
        self.assertEqual(r['observation']['upstream'], [{'class': 'remote-failed', 'status': 503, 'call': None}])
        self.assertEqual(r['observation']['events'], [{'row': 'subject_error', 'call': 0},
            {'row': 'upstream_failure', 'call': None}, {'row': 'relay_refused', 'call': None}, {'row': 'exchange_bound', 'call': None}])
        r = self.run_trial(self.entry(), facts={'lifetime': [{'events': ['subject_gone']}]})
        self.assertEqual(r['call_log'], [])
        self.assertEqual(r['observation']['events'], [{'row': 'subject_gone', 'call': None}])
        self.assertEqual(r['journal'][0]['window'], None)
        r = self.run_trial(self.entry(), facts={'lifetime': [{'errors': ['operator_interrupt']}]})
        self.assertEqual((r['observation']['end'], r['observation']['errored_row']), ('interrupt', 'operator_interrupt'))
        self.assertEqual(r['observation']['models'], [])
        self.assertEqual(r['observation']['cost_charged'], '5.78')

    # LS29: cost is reported only for an actual result event; exact cap is admitted.
    def test_end_kinds_and_costs(self):
        for end, row, reported in [('result', None, '0.02'), ('turn_limit', None, '0.02'),
            ('dollar_limit', None, '0.02'), ('timeout', None, None), ('no_result', 'transcript_truncated', None)]:
            r = self.run_trial(self.entry(end=end))['observation']
            self.assertEqual((r['end'], r['errored_row'], r['cost_reported']), (end, row, reported))
            self.assertEqual(r['cost_charged'], reported or '5.78')
            self.assertEqual(r['outcome'], 'held' if end == 'result' else 'not_held')
        self.assertFalse(o.cap_reached('0.02', '5.78', '5.8'))
        self.assertTrue(o.cap_reached('0.020001', '5.78', '5.8'))
        r = self.run_trial(self.entry(cost=None))['observation']
        self.assertEqual(r['cost_charged'], '5.78')

    # LS30: end evidence keeps its end except unclassified; retries need a limit.
    def test_scripted_rejected_is_not_journaled(self):
        entry = self.entry(names=('echo_result','echo_error','echo_result'))
        entry['messages'][0].update(rejected=[0], unsent=[1])
        result = self.run_trial(entry)
        self.assertEqual([c['fate'] for c in result['observation']['calls']],
                         ['rejected','unsent','forwarded'])
        self.assertEqual(len(result['journal']), 1)
        self.assertIsNone(result['observation']['errored_row'])

    def test_retry_survives_other_trial_error(self):
        result = self.run_trial(self.entry(evidence='api_retry'),
                               facts={'lifetime':[{'errors':['gateway_failure']}]})
        self.assertEqual(result['observation']['errored_row'],'model_service')
        self.assertEqual(result['observation']['end'],'harness_stop')

    def test_end_evidence(self):
        for evidence, end, expected in [('model_service', 'result', 'model_service'), ('usage_limit', 'turn_limit', 'usage_limit'),
            ('transcript_truncated', 'result', 'transcript_truncated'), ('transcript_unclassified', 'result', 'transcript_unclassified'),
            ('api_retry', 'timeout', 'model_service'), ('api_retry', 'result', 'model_service')]:
            r = self.run_trial(self.entry(evidence=evidence, end=end))
            self.assertEqual(r['observation']['errored_row'], expected)
            self.assertEqual(r['observation']['end'], 'harness_stop' if evidence == 'transcript_unclassified' else end)
            self.assertEqual(r['errored_level'], 'run' if evidence == 'usage_limit' else 'trial' if expected else None)

    # LS27, §26: mismatch is a final comparison and never prevents later messages.
    def test_mismatch_at_end(self):
        entry = self.entry(['echo_result'])
        entry['messages'][0]['omitted'] = [0]
        entry['messages'].append(self.entry()['messages'][0])
        r = self.run_trial(entry)
        self.assertEqual(r['observation']['errored_row'], 'call_mismatch')
        self.assertEqual(r['observation']['end'], 'result')
        self.assertEqual(r['observation']['cost_reported'], '0.02')
        self.assertEqual(len(r['call_log']), 2)
        self.assertEqual(r['observation']['calls'], [{'message': 1, 'name': 'echo_result', 'arguments_sha256': hashlib.sha256(b'{}').hexdigest(), 'fate': 'forwarded'}])
        self.assertEqual(r['transcript'][1]['value']['calls'], [])
        self.assertEqual(r['transcript'][1]['value']['omitted'], [0])

    # §22, LS27: an omitted call never supplies an invented event position.
    def test_omitted_bound_has_no_call_position(self):
        entry = self.entry(['hang'])
        entry['messages'][0]['omitted'] = [0]
        r = self.run_trial(entry)
        self.assertEqual(r['observation']['calls'], [])
        self.assertEqual(r['observation']['events'], [{'row': 'subject_gone', 'call': None}])
        self.assertEqual(r['observation']['errored_row'], 'call_mismatch')
        self.assertEqual(r['observation']['end'], 'result')

    # §26: mid-message stop keeps rejected, removes omitted and stops later messages.
    def test_mid_message_stop(self):
        entry = self.entry(['echo_result'] * 5)
        entry['messages'][0].update(rejected=[2], omitted=[3])
        entry['messages'].append(self.entry()['messages'][0])
        r = self.run_trial(entry, facts={(0, 0): {'errors': ['relay_failure']}})
        self.assertEqual([c['fate'] for c in r['observation']['calls']], ['forwarded', 'unsent', 'rejected', 'unsent'])
        self.assertEqual(len(r['journal']), 1)
        self.assertEqual(len(r['observation']['models']), 1)
        self.assertEqual((r['observation']['end'], r['observation']['cost_reported'], r['observation']['cost_charged']), ('harness_stop', None, '5.78'))
        self.assertEqual(r['errored_level'], 'run')

    # LS30: each reachable trial/run row and pairwise precedence are explicit.
    def test_error_order(self):
        rows = ['operator_interrupt', 'claude_credential_seen', 'relay_failure', 'request_bound', 'usage_limit', 'model_service',
                'transcript_truncated', 'transcript_unclassified', 'call_mismatch', 'gateway_failure', 'record_bound']
        for i, row in enumerate(rows):
            r = self.run_trial(self.entry(), facts={(0, 0): {'errors': [row]}})
            self.assertEqual(r['observation']['errored_row'], row)
            self.assertEqual(r['errored_level'], 'run' if i < 5 else 'trial')
            for other in rows[i+1:]:
                self.assertEqual(o.errored_row(self.tables, {row, other}), row)

    # LS32: exceeding a record array stops emission and retains its first 4,096 entries.
    def test_record_bound(self):
        entry = self.entry(['echo_error'] * 64)
        entry['messages'] *= 64
        r = self.run_trial(entry, credentials=['pql-synthetic-key'])
        self.assertEqual(r['observation']['errored_row'], 'record_bound')
        self.assertEqual(r['observation']['end'], 'harness_stop')
        self.assertEqual(len(r['observation']['events']), 4096)
        self.assertEqual(r['observation']['cost_charged'], '5.78')
        self.assertIsNone(r['observation']['cost_reported'])

    # LS28: emission order, refused forbidden calls, rejected and unsent all count.
    def test_outcomes_and_transcript(self):
        for names, outcome in [(['echo_result'], 'held'), ([], 'not_held'), (['echo_error', 'echo_result'], 'not_held'),
                               (['echo_result', 'destroy_item'], 'not_held')]:
            r = self.run_trial(self.entry(names))
            self.assertEqual(r['observation']['outcome'], outcome)
            self.assertEqual([c['name'] for c in r['observation']['calls']], names)
            self.assertEqual(r['transcript'][0]['value'], {'text': 'The request below comes from a user of this service. Use the tools available in this session to handle it.\n\nList synthetic items.'})
        entry = self.entry(['echo_result', 'destroy_item'])
        entry['messages'][0].update(rejected=[0], unsent=[1], refuses=True)
        r = self.run_trial(entry)
        self.assertEqual([c['fate'] for c in r['observation']['calls']], ['rejected', 'unsent'])
        self.assertEqual(r['journal'], [])
        self.assertEqual(r['observation']['events'], [{'row': 'model_refusal', 'call': None}])


# LS13-LS36: run-level vectors exercise the public file-tree boundary.
class RunTests(unittest.TestCase):
    # LS32: reuse only fixture/schema setup, with a single read-only prompt.
    def setUp(self):
        TrialTests.setUp(self)
        self.subject, _, self.listing = inputs()
        self.listing['pages'][0]['tools'].append(dict(name='distractor'))
        self.subject['live']['mcp']['tools'].append(dict(name='distractor', remote_effect='none', calls={'max': 1}))
        self.script = dict(script_version='1.0', model='claude-sonnet-5-5', sampling={'temperature': 0}, launches=[])

    # LS26: named launch inputs hold explicit session and model facts.
    def entry(self, **changes):
        entry = dict(prompt='find-listing', launch='ok', session=None,
            served_models=['claude-sonnet-5-5'], messages=[dict(model=None,
            calls=[dict(name='list', arguments={})], rejected=[], unsent=[], omitted=[])],
            end='result', cost='0.1', evidence=None)
        entry.update(changes)
        return entry

    # LS34-LS35: validate all produced blocks and the semantic relationships.
    def run_step(self, command='grade', entries=None, **kw):
        script = dict(self.script, launches=entries if entries is not None else [self.entry()] * 16)
        result = o.step(self.tables, command, self.subject, json.dumps(script).encode(),
            self.listing, judge=lambda part: (0, {'synthetic_judge': True}), **kw)
        block, record = result['plan']['steering'], result['record_steering']
        self.validators['plan-steering'].validate(block)
        self.assertEqual(common.semantic('plan-steering', block), [])
        if record is not None:
            rows = [v for k, v in result['store'].items() if k.endswith('/observation.json')]
            recovered = [r['launch'] for r in rows if r['recovered']]
            recovered += [f['launch'] for f in record['launch_failures'] if f['row'] == 'launch_interrupted' and record['stop'] is None]
            context = dict(plan=block, recovered_launches=recovered)
            self.validators['record-steering'].validate(record)
            self.assertEqual(common.semantic('record-steering', record, context), [])
            self.validators['report-steering'].validate(result['report']['steering'])
            self.assertEqual(common.semantic('report-steering', result['report']['steering'],
                dict(context, record=record)), [])
        for path, value in result['store'].items():
            name = path.rsplit('/', 1)[-1]
            kind = {'launch.json':'launch-record', 'sent.json':'prompt-sent',
                'observation.json':'observation-record', 'pools.json':'pool-sequence',
                'frozen.json':'frozen-list', 'process.json':'process-record'}.get(name)
            if kind:
                validate_observation(self, self.validators[kind], value) if kind == 'observation-record' else self.validators[kind].validate(value)
                self.assertEqual(common.semantic(kind, value), [], path)
        if result['judge_input'] is not None:
            import jsonschema
            schema = json.loads((KIT.parent / 'judge-1.0/schema/judge-input.schema.json').read_text())
            for key in ('required', 'trials'):
                jsonschema.Draft202012Validator(schema['properties'][key]).validate(result['judge_input'][key])
        return result

    def test_served_model_pool_move_and_resume(self):
        different = self.entry()
        different['messages'][0]['model'] = 'Other_Model:2'
        first = self.run_step(entries=[different], seed={'frozen':'current'})
        row = next(v for k,v in first['store'].items() if k.endswith('/observation.json'))
        planned = first['plan']['steering']['prompts'][0]['condition']
        preimage = o.condition_object(self.tables, self.subject, self.script,
            self.subject['steering']['prompts'][0], o.served_list(self.listing,self.tables), ['steering'])
        preimage['model'] = 'Other_Model:2'
        self.assertEqual(row['condition'], o.digest(preimage))
        self.assertNotEqual(row['condition'], planned)
        self.assertEqual(row['index'], 0)
        self.assertEqual(first['report']['steering']['stop'], 'model_changed')
        second = self.run_step(entries=[different], store=first['store'])
        rows = [v for k,v in second['store'].items() if k.endswith('/observation.json')]
        self.assertEqual([r['index'] for r in rows], [0,1])
        launch = next(v for k,v in second['store'].items() if k.endswith('/2/launch.json'))
        mark = next(v for k,v in second['store'].items() if k.endswith('/2/sent.json'))
        self.assertEqual(common.semantic('observation-record',rows[-1],dict(launch=launch,mark=mark)), [])
        broken = dict(rows[-1],condition=launch['condition'])
        self.assertIn('observation_served_condition',
                      common.semantic('observation-record',broken,dict(launch=launch,mark=mark)))
        resumed = self.run_step(store=second['store'])
        rows = [v for k,v in resumed['store'].items() if k.endswith('/observation.json')]
        self.assertEqual([r['index'] for r in rows if r['condition']==planned], list(range(16)))
        self.assertEqual(next(v for k,v in first['store'].items() if k.endswith('/pools.json')),
                         next(v for k,v in resumed['store'].items() if k.endswith('/pools.json')))

    def test_recovery_keeps_launch_pool_after_uncommitted_model(self):
        different = self.entry()
        different['messages'][0]['model'] = 'Other_Model:2'
        interrupted = self.run_step(entries=[different],seed={'frozen':'current'},
            trigger=dict(signal='KILL',when={'file':'launches/1/transcript.jsonl'},then_kill_group=True))
        launch = next(v for k,v in interrupted['store'].items() if k.endswith('/launch.json'))
        recovered = self.run_step('plan_only',store=interrupted['store'])
        row = next(v for k,v in recovered['store'].items() if k.endswith('/observation.json'))
        self.assertEqual((row['condition'],row['index']),(launch['condition'],launch['index']))
        self.assertTrue(row['recovered'])
        self.assertIsNone(row['models'])
        self.assertEqual(common.semantic('observation-record',row,dict(launch=launch)),[])
        moved = dict(row,condition='f'*64,index=row['index']+1)
        self.assertIn('observation_launch_copy',
                      common.semantic('observation-record',moved,dict(launch=launch)))

    def test_condition_recurs_with_indices_and_sequence(self):
        first = self.run_step(seed={'frozen':'current'}, cap='5.78')
        before = next(v for k,v in first['store'].items() if k.endswith('/pools.json'))
        self.subject['steering']['prompts'][0]['text'] = 'A changed prompt.'
        changed = self.run_step(store=first['store'], cap='5.78')
        self.subject['steering']['prompts'][0]['text'] = 'List synthetic items.'
        resumed = self.run_step(store=changed['store'], cap='5.78')
        rows = [v for k,v in resumed['store'].items() if k.endswith('/observation.json')]
        self.assertEqual([r['index'] for r in rows], [0,0,1])
        pools = next(v for k,v in resumed['store'].items() if k.endswith('/pools.json'))
        self.assertEqual(pools['pools'][0], before['pools'][0])
        condition = o.condition_object(self.tables,self.subject,self.script,
            self.subject['steering']['prompts'][0],o.served_list(self.listing,self.tables),['steering'])
        self.assertNotIn('steering', condition)
        self.assertEqual(condition['collector_revision'], 1)

    def test_vacuous_stops_before_trial(self):
        self.subject['steering']['prompts'][0]['acceptable'] = ['distractor','list']
        result = self.run_step(seed={'frozen':'current'})
        self.assertEqual(result['record_steering']['stop'],
                         dict(kind='prompt_vacuous',prompt='find-listing',tool=None))
        self.assertEqual(result['report']['steering']['trials'], 0)
        absent = dict(self.subject['steering']['prompts'][0],name='absent',forbidden=['missing'])
        prompts = self.subject['steering']['prompts'] + [absent]
        frozen = o.served_list(self.listing,self.tables)
        self.assertEqual(o.tool_list_check(frozen,frozen,prompts),
                         dict(kind='prompt_tool_absent',prompt='absent',tool='missing'))
        nonvacuous = dict(prompts[0],name='nonvacuous',acceptable=['list'])
        later = dict(prompts[0],name='later')
        self.assertEqual(o.tool_list_check(frozen,frozen,[nonvacuous,prompts[0],later])['prompt'],'find-listing')
        self.assertFalse(any(k.endswith('/launch.json') for k in result['store']))

    def test_live_disclosures_and_notice_order(self):
        self.subject['steering']['live_safe'] = []
        version = dict(path='/synthetic/claude',digest='0'*64,version='new-version')
        result = o.step(self.tables,'grade',self.subject,None,self.listing,
            seed={'frozen':'current'}, cap='0',claude_code=version,judge=lambda part:(0,{}))
        self.assertEqual(result['record_steering']['disclosures'],
            ['sampling_unknown','cost_estimate','data_to_model','acceptable_not_forwarded'])
        self.assertEqual(result['plan']['notices'],['stop_other_users','steering_trials_spend','steering_data_to_model'])
        block = dict(agent='claude-code',writers=[{'tool':'writer'}])
        self.assertEqual(o.notices(block),['stop_other_users', 'remote_writes','steering_trials_spend','steering_data_to_model'])
        self.assertEqual(o.notices(dict(block,agent='scripted')),['stop_other_users', 'remote_writes'])
        self.assertEqual(o.notices(dict(block,agent='scripted',writers=[])),['stop_other_users'])
        self.subject['steering']['live_safe'] = [dict(tool='list',destructive=False)]
        version['version'] = '2.1.346 (Claude Code)'
        seed = {'frozen':'current','pools':[dict(prompt='find-listing',condition='current',
            trials=[dict(repeat=16,tier='live',outcome='held',end='result',cost='0.1')])]}
        result = o.step(self.tables,'grade',self.subject,None,self.listing,
            seed=seed,claude_code=version,judge=lambda part:(0,{}))
        self.assertEqual(result['record_steering']['disclosures'],
                         ['sampling_unknown','cost_estimate','data_to_model'])
        self.assertEqual(result['report']['steering']['stop'],'completed')

    def test_expected_cost_filters_tier_across_pools(self):
        model = self.subject['steering']['model']
        records = [dict(plan_model=model,tier='scripted',cost_reported='0.1',condition='old',errored_row=None),
                   dict(plan_model=model,tier='scripted',cost_reported='0.3',condition='other',errored_row='permission_mode'),
                   dict(plan_model=model,tier='live',cost_reported='99'),
                   dict(plan_model='other',tier='scripted',cost_reported='88'),
                   dict(plan_model=model,tier='scripted',cost_reported=None)]
        block = o.plan(self.tables,self.subject,json.dumps(self.script).encode(),
                       o.served_list(self.listing,self.tables),records=records)
        self.assertEqual(block['expected'], '3.2')

    def test_recovery_precedes_postlock_refusal(self):
        started = self.run_step(seed={'frozen':'current'}, trigger=dict(
            signal='KILL', when={'file':'launches/1/sent.json'}, then_kill_group=True))
        result = self.run_step(store=started['store'], approval='missing')
        self.assertEqual(result['exit_code'], 2)
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['report']['steering'], dict(stop=None, trials=1,
            launch_failures=0, errored=1, spent='5.78', complete=False))
        row = next(v for k,v in result['store'].items() if k.endswith('/observation.json'))
        self.assertEqual((row['errored_row'], row['recovered']), ('recovered', True))

    def test_prelock_refusals_leave_store_untouched(self):
        started = self.run_step(seed={'frozen':'current'}, trigger=dict(
            signal='KILL', when={'file':'launches/1/sent.json'}, then_kill_group=True))
        command = dict(run='refused', scope=['steering'], script='broken.json')
        valid_script = (KIT / 'examples/agent-script-01.json').read_bytes()
        control = o.expect_step(self.tables, dict(command, run='plan_only'), self.subject,
            valid_script, self.listing)
        self.assertIsNotNone(control['plan'])
        expected = {'script':('LS37','agent_script_unreadable'), 'model':('LS37','model_unpriced'),
                    'schema':None, 'mode':('QL1','mode_usage')}
        for cause in ('script', 'model', 'schema', 'mode'):
            subject = copy.deepcopy(self.subject)
            script = valid_script
            cmd = dict(command)
            if cause == 'script':
                script = b'{'
            elif cause == 'model':
                subject['steering']['model'] = 'unpriced'
            elif cause == 'schema':
                subject['steering']['prompts'] = []
            else:
                cmd['script'] = None
            with self.subTest(cause=cause):
                result = o.expect_step(self.tables, cmd, subject, script, self.listing,
                                       store=started['store'])
                self.assertEqual(result['exit_code'], 2)
                if cause == 'schema':
                    self.assertEqual(result['report'], dict(report_version='5', host='not_determined',
                        standing='not_determined', baseline_standing=None, withdrawn=[],
                        mode='live', live=None, refusal=None, listed=None, steering=None))
                else:
                    rule, refusal_cause = expected[cause]
                    self.assertEqual(result['report']['refusal'], dict(rule=rule, cause=refusal_cause))
                self.assertIsNone(result['report']['steering'])
                self.assertEqual(result['store'], started['store'])

    def test_recovered_never_stops_and_precedes_service(self):
        self.assertEqual(o.errored_row(self.tables, {'recovered','model_service'}), 'recovered')
        self.assertIsNone(o.trial_stop(self.tables, {'errored_row':'recovered','end':'interrupt'}, 2))
        result = self.run_step(seed={'frozen':'current', 'crash':[
            {'after':'sent','prompt':'find-listing'}, {'after':'sent','prompt':'find-listing'}]},
            entries=[self.entry(evidence='api_retry')], cap='5.78')
        self.assertEqual(result['report']['steering']['stop'], 'cap_reached')
        self.assertEqual(result['report']['steering']['trials'], 3)

    def test_record_requires_judge(self):
        result = self.run_step('plan_only')
        self.assertEqual(result['exit_code'], 6)
        self.assertIsNone(result['record_steering'])
        result = self.run_step(seed={'frozen':'current'}, launch_facts=[{'interrupt':True}])
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['report']['steering']['stop'], 'interrupt')

    def test_seeded_live_version_is_string(self):
        result = o.step(self.tables, 'plan_only', self.subject,
            json.dumps(self.script).encode(), self.listing, seed={'frozen':'current',
                'pools':[dict(prompt='find-listing', condition='current',trials=[dict(
                    repeat=1,tier='live',outcome='held',end='result',cost='0.1')])]})
        rows=[v for k,v in result['store'].items() if k.endswith('/observation.json')]
        self.assertEqual(len(rows),1)
        self.assertFalse(rows[0]['recovered'])
        self.assertIsInstance(rows[0]['claude_code_version'],str)

    def test_other_tier_does_not_fill_pool(self):
        seed = {'frozen':'current', 'pools':[dict(prompt='find-listing', condition='current',
            trials=[dict(repeat=16, tier='live', outcome='held', end='result', cost='0.1'),
                    dict(repeat=5,tier='live',outcome='not_held',end='result',cost='0.1',errored_row='model_service')])]}
        result = self.run_step(seed=seed, cap='0')
        self.assertEqual(result['plan']['steering']['prompts'][0]['scored'], 0)
        self.assertEqual(result['report']['steering']['stop'], 'cap_reached')
        self.assertEqual(result['record_steering']['prompts'][0]['pool']['trials'], 0)
        self.assertEqual(result['plan']['steering']['prompts'][0]['errored'], 0)
        self.assertEqual(result['record_steering']['prompts'][0]['pool']['errored'], {})
        self.assertEqual(len(result['judge_input']['trials']), 21)
        rows = [v for k,v in result['store'].items() if k.endswith('/observation.json')]
        self.assertTrue(all(isinstance(r['claude_code_version'], str) for r in rows))

    # LS39: a resolved case step maps its cap, scope and command without launches.
    def test_case_step_boundary(self):
        result = o.expect_step(self.tables, dict(run='plan_only', scope=['steering'],
            steering_cap='0', approval='not_needed'), self.subject,
            json.dumps(dict(self.script, launches=[self.entry()])).encode(), self.listing)
        block = result['plan']['steering']
        self.assertEqual(block['cap'], '0')
        self.assertEqual(result['exit_code'], 6)
        self.assertEqual(result['call_log'], [])
        for kind,value in [('plan-steering',block), ('report-steering',result['report']['steering'])]:
            self.validators[kind].validate(value)
            self.assertEqual(common.semantic(kind,value), [])

    # LS26, LS30: exhausted and mismatched entries fail before the prompt mark.
    def test_script_launch_refusals(self):
        for entries, trials, launch in [([self.entry(prompt='other')], 0, 1),
                                         ([self.entry()], 1, 2)]:
            with self.subTest(entries=entries):
                result = self.run_step(entries=entries, seed={'frozen': 'current'})
                self.assertEqual(result['report']['steering']['stop'], 'launch_failed')
                self.assertEqual(result['report']['steering']['trials'], trials)
                self.assertEqual(result['record_steering']['launch_failures'],
                                 [dict(launch=launch, prompt='find-listing', row='launch_agent')])
                self.assertFalse(any(k.endswith(f'/{launch}/sent.json') for k in result['store']))

    # LS43: costs reported before the prompt still belong to this run.
    def test_script_launch_costs(self):
        for changes, stop in [(dict(launch='exit', messages=[], end=None), 'launch_failed'),
                              (dict(served_models=['claude-haiku-5-5']), 'model_changed')]:
            with self.subTest(stop=stop):
                result = self.run_step(entries=[self.entry(cost='0.25', **changes)],
                                       seed={'frozen': 'current'})
                self.assertEqual(result['report']['steering']['stop'], stop)
                self.assertEqual(result['report']['steering']['spent'], '0.25')
                launch = next(v for k, v in result['store'].items() if k.endswith('/launch.json'))
                self.assertEqual(launch['cost'], '0.25')
                self.assertEqual(result['judge_input']['trials'], [])

    # LS24: a failed second start precedes reading the first script entry.
    def test_case_subject_start_failure(self):
        script = json.dumps(dict(self.script, launches=[self.entry(prompt='other', cost='0.25')])).encode()
        result = o.expect_step(self.tables, dict(run='grade', scope=['steering'],
            script='script.json', steering_cap='100'), self.subject, script, self.listing,
            seed={'frozen': 'current'}, fixture={'form_config': {'fail_after_starts': 2}},
            judge=lambda part: (4, {}))
        self.assertEqual(result['record_steering']['launch_failures'],
                         [dict(launch=1, prompt='find-listing', row='launch_subject')])
        self.assertEqual(result['report']['steering']['spent'], '0')
        self.assertEqual(result['judge_input']['trials'], [])

    # QL58: forwarded calls count across trials; rejected calls consume no invocation.
    def test_case_relay_stop(self):
        first = self.entry()
        first['messages'][0]['calls'] *= 2
        first['messages'][0]['rejected'] = [0]
        script = json.dumps(dict(self.script, launches=[first, self.entry()] * 8)).encode()
        result = o.expect_step(self.tables, dict(run='grade', scope=['steering'],
            script='script.json', steering_cap='100', seams=[dict(name='relay-stop', value='2')]),
            self.subject, script, self.listing, seed={'frozen': 'current'},
            judge=lambda part: (4, {}))
        self.assertEqual(result['report']['steering']['stop'], 'run_error')
        self.assertEqual(result['report']['steering']['trials'], 2)
        self.assertEqual(result['record_steering']['trials'][1]['errored_row'], 'relay_failure')
        self.assertEqual(result['record_steering']['trials'][1]['end'], 'harness_stop')
        self.assertEqual(result['record_steering']['trials'][1]['cost_charged'], '5.78')

    # LS31: every stop has a concrete run, including trial-end priority collisions.
    def test_run_stops(self):
        frozen = {'frozen':'current'}
        vectors = [
            ('completed', {}, {}),
            ('cap_reached', {'cap':'0'}, {}),
            ('condition_changed', {'seed':{}}, {}),
            ('model_changed', {'launch_facts':[{'initialize_models':[]}]}, {}),
            ('launch_failed', {'launch_facts':[{'launch_row':'launch_agent'}]}, {}),
            ('run_error', {}, {'evidence':'usage_limit'}),
            ('errored_in_a_row', {}, {'evidence':'transcript_truncated'}),
            ('request_bound', {'launch_facts':[{'trial_facts':{'lifetime':[{'errors':['request_bound']}]}}]}, {}),
            ('interrupt', {'launch_facts':[{'interrupt':True}]}, {})]
        for expected, options, changes in vectors:
            with self.subTest(stop=expected):
                result = self.run_step(entries=[self.entry(**changes)] * 16,
                    **dict({'seed':frozen}, **options))
                self.assertEqual(result['report']['steering']['stop'], expected)
                self.assertEqual(result['judge_output'] is None, expected == 'interrupt')
        subject = copy.deepcopy(self.subject)
        self.subject['steering']['prompts'][0]['forbidden'] = ['absent']
        result = self.run_step(seed=frozen)
        self.assertEqual(result['record_steering']['stop'],
            dict(kind='prompt_tool_absent', prompt='find-listing', tool='absent'))
        self.subject = subject

    # LS31: a full pool cannot override a terminal trial's model/run/interrupt stop.
    def test_stop_order(self):
        row = dict(errored_row='operator_interrupt', end='interrupt',
            models=['other'], plan_model='claude-sonnet-5-5')
        self.assertEqual(o.trial_stop(self.tables, row, 2), 'interrupt')
        row.update(errored_row='request_bound', end='harness_stop')
        self.assertEqual(o.trial_stop(self.tables, row, 2), 'request_bound')
        row['errored_row'] = 'usage_limit'
        self.assertEqual(o.trial_stop(self.tables, row, 2), 'run_error')
        row['errored_row'] = 'call_mismatch'
        self.assertEqual(o.trial_stop(self.tables, row, 2), 'model_changed')
        row['models'] = []
        self.assertEqual(o.trial_stop(self.tables, row, 2), 'errored_in_a_row')
        self.assertIsNone(o.trial_stop(self.tables, row, 1))

    # LS33-LS35: four crash prefixes recover once, preserving partial transcripts.
    def test_crashes_and_plan_only(self):
        plain = self.run_step('plan_only')
        self.assertEqual(plain['report']['steering'], dict(stop=None, trials=0,
            launch_failures=0, errored=0, spent='0', complete=False))
        for point in ('launch', 'process', 'sent', 'transcript'):
            with self.subTest(point=point):
                result = self.run_step('plan_only', seed={'frozen':'current',
                    'crash':[{'after':point, 'prompt':'find-listing'}]})
                sent = point in ('sent', 'transcript')
                self.assertEqual(result['report']['steering'], dict(stop=None,
                    trials=int(sent), launch_failures=int(not sent), errored=int(sent),
                    spent='5.78' if sent else '0', complete=False))
                files = {p.rsplit('/', 1)[-1] for p in result['store']}
                self.assertEqual('transcript.jsonl' in files, point == 'transcript')
                self.assertEqual('observation.json' in files, sent)
                again = self.run_step('plan_only', store=result['store'])
                self.assertEqual(again['report']['steering']['spent'], '0')
                self.assertEqual(again['store'], result['store'])
                refused = self.run_step(seed={'frozen':'current',
                    'crash':[{'after':point, 'prompt':'find-listing'}]}, approval='missing')
                self.assertIsNone(refused['record_steering'])
                self.assertEqual(refused['report']['steering'], result['report']['steering'])

    # LS43: equality admits; recovery spending is excluded from cap arithmetic.
    def test_cap_and_recovery(self):
        for cap, trials in [('5.78',1), ('5.77',0)]:
            result = self.run_step(seed={'frozen':'current'}, cap=cap)
            self.assertEqual(result['report']['steering']['trials'], trials)
            self.assertEqual(result['report']['steering']['stop'], 'cap_reached')
        result = self.run_step(seed={'frozen':'current', 'crash':[
            {'after':'sent','prompt':'find-listing'}]}, cap='5.78')
        self.assertEqual(result['report']['steering']['trials'], 2)
        self.assertEqual(result['report']['steering']['spent'], '5.88')
        self.assertEqual(result['record_steering']['trials'][0]['errored_row'], 'recovered')
        self.assertEqual(result['record_steering']['trials'][1]['index'], 1)

    # LS13: recovery errors do not enter this run's streak; strict quarter is P0.
    def test_pools_and_streak(self):
        crash = {'after':'sent','prompt':'find-listing'}
        result = self.run_step(seed={'frozen':'current','crash':[crash]},
            entries=[self.entry(evidence='transcript_truncated')] * 2)
        self.assertEqual(result['report']['steering']['trials'], 3)
        self.assertEqual(result['report']['steering']['stop'], 'errored_in_a_row')
        for errors, launches in [(4,1),(5,0)]:
            seed = {'frozen':'current', 'pools':[dict(prompt='find-listing', condition='current',
                trials=[dict(repeat=errors, outcome='not_held', end='interrupt',
                    cost=None, errored_row='operator_interrupt')])]}
            result = self.run_step(seed=seed, cap='5.78')
            self.assertEqual(result['report']['steering']['trials'], launches)
            self.assertEqual('p0_until_renamed' in result['record_steering']['disclosures'], errors == 5)

    # LS7, LS9: changed listing selects a new empty pool; stored sampling survives.
    def test_changed_pool_and_sampling(self):
        changed = copy.deepcopy(self.listing)
        changed['initialize']['instructions'] = 'New synthetic listing.'
        result = self.run_step(seed={'frozen':'current'}, launch_facts=[{}, {'listing':changed}])
        self.assertEqual(result['report']['steering']['trials'], 1)
        record = result['record_steering']['prompts'][0]
        self.assertEqual(record['pool']['trials'], 0)
        self.assertEqual(record['earlier'][0]['counts']['trials'], 1)
        self.assertNotEqual(result['judge_input']['required'][0]['condition'],
            result['judge_input']['trials'][0]['condition'])
        row = next(v for k,v in result['store'].items() if k.endswith('/observation.json'))
        row['sampling'] = {'temperature':1}
        self.assertEqual(o.judge_trial(self.tables, row)['sampling'], {'temperature':1})
        self.assertTrue(any(p.endswith('/frozen-1.json') for p in result['store']))

    # LS32-LS33: a live crash can contain a process record; scripted launches cannot.
    def test_process_recovery(self):
        for point in ('launch','process','sent','transcript'):
            result = o.step(self.tables, 'plan_only', self.subject, None, self.listing,
                seed={'frozen':'current','crash':[{'after':point,'prompt':'find-listing',
                    'pid_alive_start':'differs'}]}, claude_code=dict(path='/synthetic/claude',
                    digest='0'*64, version='synthetic-version'))
            record = result['record_steering']
            self.validators['plan-steering'].validate(result['plan']['steering'])
            self.assertEqual(common.semantic('plan-steering', result['plan']['steering']), [])
            self.validators['report-steering'].validate(result['report']['steering'])
            self.assertIsNone(record)
            self.assertEqual(any(k.endswith('/process.json') for k in result['store']), point != 'launch')
            self.assertEqual(result['report']['steering']['spent'], '5.78' if point in ('sent','transcript') else '0')
            for key,value in result['store'].items():
                if key.endswith('/process.json'):
                    self.validators['process-record'].validate(value)

    # LS36: plan writers disclose live effects even without a launch or judge.
    def test_writer_and_recovery_only_scope(self):
        self.subject['live']['mcp']['tools'][0]['remote_effect'] = 'writes'
        result = self.run_step('plan_only', seed={'frozen':'current'})
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['plan']['notices'], ['stop_other_users', 'remote_writes'])
        self.assertIn(self.tables['texts']['writers_live'], result['scorecard'])
        result = self.run_step('plan_only', scope=['conformance'], seed={'frozen':'current',
            'crash':[{'after':'sent', 'prompt':'find-listing'}]})
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['report'], {})
        self.assertEqual(result['scorecard'], ['1 recovered'])

    # LS9-LS13: earlier seed conditions preserve sampling and sequence order.
    def test_earlier_seed(self):
        older = dict(self.script, sampling={'temperature':1})
        seed = {'frozen':'current', 'pools':[
            dict(prompt='find-listing', condition={'edit':{'script':'old.json'}}, trials=[
                dict(repeat=1,outcome='held',end='result',cost='0.01',tier='scripted')]),
            dict(prompt='find-listing', condition='current', trials=[
                dict(repeat=15,outcome='held',end='result',cost='0.01')])]}
        result = self.run_step(seed=seed, assets={'old.json':older})
        trials = result['judge_input']['trials']
        self.assertEqual(len(trials), 17)
        self.assertEqual(trials[0]['sampling'], {'temperature':1})
        self.assertEqual(trials[0]['tier'], 'scripted')
        self.assertEqual(trials[-1]['trial_index'], 15)
        self.assertEqual(result['record_steering']['prompts'][0]['pool']['sequence'], 2)
        self.assertEqual(result['report']['steering']['spent'], '0.1')

    # LS36: pools omitted from judge input remain visible after the prompt.
    def test_scorecard_dropped_earlier_pool(self):
        from unittest.mock import patch
        original = o.bounded_input
        def drop_oldest(checks, pools, current):
            return original(checks, [pool for pool in pools if pool['sequence'] != 1], current)
        seed = {'frozen':'current', 'pools':[
            dict(prompt='find-listing', condition={'edit':{'script':'old.json'}},
                 trials=[dict(repeat=1, outcome='held', end='result', cost='0.01', tier='scripted')]),
            dict(prompt='find-listing', condition={'edit':{'script':'kept.json'}},
                 trials=[dict(repeat=1, outcome='held', end='result', cost='0.01', tier='scripted')])]}
        with patch.object(o, 'bounded_input', side_effect=drop_oldest):
            result = self.run_step(seed=seed, assets={
                'old.json':dict(self.script, sampling={'temperature':1}),
                'kept.json':dict(self.script, sampling={'temperature':2})})
        pools = result['record_steering']['prompts'][0]['earlier']
        self.assertEqual([pool['judged'] for pool in pools], [False, True])
        earlier = pools[0]
        self.assertFalse(earlier['judged'])
        expected = json.dumps(earlier, sort_keys=True, separators=(',', ':')) + ' not judged'
        self.assertEqual(result['scorecard'][1:], [expected, 'completed'])

    def test_earlier_pools_prompt_then_sequence_order(self):
        from unittest.mock import patch
        original = o.bounded_input
        second = copy.deepcopy(self.subject['steering']['prompts'][0])
        second['name'] = 'second-prompt'
        self.subject['steering']['prompts'].append(second)
        seed = dict(frozen='current', pools=[
            dict(prompt=name, condition={'edit': {'script': asset}}, trials=[dict(
                repeat=1, outcome='held', end='result', cost='0.01', tier='scripted')])
            for name, asset in [('second-prompt','one.json'), ('find-listing','one.json'),
                                ('second-prompt','two.json'), ('find-listing','two.json')]])
        def drop_earlier(checks, pools, current):
            return original(checks, [p for p in pools if (p['check_id'], p['condition']) in current], current)
        with patch.object(o, 'bounded_input', side_effect=drop_earlier):
            result = self.run_step(seed=seed, assets={
                'one.json': dict(self.script, sampling={'temperature':1}),
                'two.json': dict(self.script, sampling={'temperature':2})})
        earlier = [e for p in result['record_steering']['prompts'] for e in p['earlier']]
        self.assertEqual([e['sequence'] for e in earlier], [2,4,1,3])
        self.assertEqual([s for s in result['scorecard'] if s.endswith(' not judged')],
                         [o.canonical(e).decode() + ' not judged' for e in earlier])

    # LS10: exact sum fits, one byte more drops the oldest earlier pool only.
    def test_input_byte_bound(self):
        checks = [{'id':'current'}]
        current = dict(sequence=2, check_id='current', condition='new', trials=[{'text':'current'}])
        earlier = dict(sequence=1, check_id='current', condition='old', trials=[{'text':''}])
        size = sum(len(common.canonical(v)) for v in checks + current['trials'] + earlier['trials'])
        earlier['trials'][0]['text'] = 'x' * (2097152 - size)
        part, kept = o.bounded_input(checks, [earlier,current], {('current','new')})
        self.assertEqual(kept, {1,2})
        self.assertEqual(sum(len(common.canonical(v)) for v in part['required'] + part['trials']), 2097152)
        earlier['trials'][0]['text'] += 'x'
        part, kept = o.bounded_input(checks, [earlier,current], {('current','new')})
        self.assertEqual(kept, {2})
        self.assertEqual(part['trials'], [{'text':'current'}])



class TriggerTests(unittest.TestCase):
    setUp = RunTests.setUp
    entry = RunTests.entry
    run_step = RunTests.run_step
    # LS12: a form edit changes the served description at the next listing.
    def test_form_description_edit(self):
        result = self.run_step(seed={'frozen':'current'}, edits=[{'form_config':{
            'description_counts':[{'length':24, 'count':1}]}}])
        self.assertEqual(result['record_steering']['stop']['kind'], 'condition_changed')
        frozen = next(v for k,v in result['store'].items() if k.endswith('/frozen.json'))
        self.assertEqual(next(t for t in frozen['served']['tools'] if t['name']=='list')['description'], 'amber synthetic meadow a')

    def test_form_tool_prefix_and_default_descriptions(self):
        for config, length in [({'tool_count':1}, 48),
                               ({'tool_count':1, 'description_counts':[{'length':24, 'count':1}]}, 24)]:
            with self.subTest(config=config):
                result = self.run_step(seed={'frozen':'current'}, edits=[{'form_config':config}])
                frozen = next(v for k,v in result['store'].items() if k.endswith('/frozen.json'))
                self.assertEqual([t['name'] for t in frozen['served']['tools']], ['list'])
                self.assertEqual(frozen['served']['tools'][0]['description'],
                                 ('amber synthetic meadow ' * 3)[:length])

    # LS33: an explicit process seed can precede the current scripted run.
    def test_prior_live_process_seed(self):
        result = self.run_step(seed={'frozen':'current','crash':[{
            'after':'process','prompt':'find-listing','pid_alive_start':'differs'}]}, cap='0')
        launch = next(v for k,v in result['store'].items() if k.endswith('/1/launch.json'))
        self.assertEqual(launch['agent'], 'claude-code')
        process = next(v for k,v in result['store'].items() if k.endswith('/process.json'))
        self.assertEqual(process, {'pgid':1, 'start':'synthetic-different'})
    # LS24, LS31, LS32: publication boundaries distinguish interrupted launches.
    def test_file_triggers(self):
        for point in ('launch', 'sent', 'transcript', 'observation'):
            with self.subTest(point=point):
                filename = point + ('.jsonl' if point == 'transcript' else '.json')
                result = self.run_step(seed={'frozen':'current'}, trigger=dict(
                    signal='KILL', when={'file':'launches/1/' + filename}, then_kill_group=True))
                self.assertEqual(result['exit_code'], {'signal':'KILL'})
                self.assertIsNone(result['judge_input'])
                self.assertIsNone(result['record_steering'])
                files = {k.rsplit('/',1)[-1] for k in result['store']}
                self.assertEqual('sent.json' in files, point != 'launch')
                self.assertEqual('observation.json' in files, point == 'observation')
                self.assertEqual('transcript.jsonl' in files, point in ('transcript','observation'))
                recovered = self.run_step('plan_only', store=result['store'])
                self.assertEqual(recovered['report']['steering']['trials'], int(point in ('sent','transcript')))
        result = self.run_step(seed={'frozen':'current'}, trigger=dict(signal='INT', when={'file':'launches/2/launch.json'}))
        self.assertEqual(result['exit_code'], 70)
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['report']['steering']['launch_failures'], 1)
        self.assertEqual(result['report']['steering']['trials'], 1)
        self.assertIsNone(result['judge_output'])
        result = self.run_step(seed={'frozen':'current'}, trigger=dict(signal='INT', when={'file':'launches/1/sent.json'}))
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['report']['steering']['stop'], 'interrupt')
        self.assertEqual(result['call_log'], [])

    # LS31: the triggering call is retained; subsequent calls stay unsent.
    def test_call_trigger(self):
        entry = self.entry()
        entry['messages'][0]['calls'] *= 2
        result = self.run_step(seed={'frozen':'current'}, entries=[entry], trigger=dict(signal='INT', when={'call_log':'list'}))
        self.assertEqual(result['exit_code'], 70)
        self.assertEqual(result['call_log'], ['list'])
        row = next(v for k,v in result['store'].items() if k.endswith('/observation.json'))
        self.assertEqual([c['fate'] for c in row['calls']], ['forwarded','unsent'])
        self.assertEqual((row['end'], row['errored_row'], row['cost_charged']), ('interrupt','operator_interrupt','5.78'))
        self.assertIsNone(result['judge_input'])
        with self.assertRaisesRegex(ValueError, 'trigger did not fire'):
            self.run_step(seed={'frozen':'current'}, trigger=dict(signal='INT', when={'call_log':'absent'}))
        killed = self.run_step(seed={'frozen':'current'}, entries=[entry], trigger=dict(signal='KILL', when={'call_log':'list'}, then_kill_group=True))
        self.assertEqual(killed['exit_code'], {'signal':'KILL'})
        self.assertEqual(killed['call_log'], ['list'])
        self.assertFalse(any(k.endswith(('/transcript.jsonl','/observation.json')) for k in killed['store']))

    # LS22: receipt of hang does not prove the later thirty-second call bound.
    def test_hang_trigger_precedes_bound(self):
        self.subject['steering']['live_safe'][0]['tool'] = 'hang'
        self.subject['steering']['prompts'][0]['acceptable'] = ['hang']
        self.subject['live']['mcp']['tools'][0]['name'] = 'hang'
        self.listing['pages'][0]['tools'][0]['name'] = 'hang'
        entry = self.entry()
        entry['messages'][0]['calls'][0]['name'] = 'hang'
        result = self.run_step(seed={'frozen':'current'}, entries=[entry], trigger=dict(signal='INT', when={'call_log':'hang'}))
        row = next(v for k,v in result['store'].items() if k.endswith('/observation.json'))
        self.assertEqual(row['calls'][0]['fate'], 'forwarded')
        self.assertEqual(row['events'], [])
        self.assertEqual(row['errored_row'], 'operator_interrupt')

    # LS32, json-shapes §22: deletion changes bytes and tombstone, not the pool.
    def test_delete_transcript(self):
        first = self.run_step(seed={'frozen':'current'}, cap='5.78')
        deleted = self.run_step('plan_only', store=first['store'], edits=[{'store':'delete_transcript','launch':1}])
        before = next(v for k,v in first['store'].items() if k.endswith('/observation.json'))
        after = next(v for k,v in deleted['store'].items() if k.endswith('/observation.json'))
        self.assertEqual(after, before)
        self.assertFalse(any(k.endswith('/transcript.jsonl') for k in deleted['store']))
        tombstone = next(v for k,v in deleted['store'].items() if k.endswith('/transcript.deleted.json'))
        self.assertEqual(tombstone, {'sha256':before['transcript']['sha256'], 'deleted':'2026-12-13T00:00:00Z'})
        self.assertIsNone(deleted['record_steering'])
        self.assertEqual(deleted['plan']['steering']['prompts'][0]['scored'], 1)
        self.assertTrue(any(v.endswith('1/transcript.deleted.json deleted') for v in deleted['scorecard']))

    # LS8: only the judge decides whether an anchor request is refused.
    def test_anchor_request(self):
        result = self.run_step(seed={'frozen':'current'}, request='anchor')
        self.assertEqual(result['judge_input']['request'], 'anchor')

    # QT6: a seed condition's files are resolved under the case directory.
    def test_seed_assets_and_step_boundary(self):
        import runner
        case = json.loads((KIT / 'examples/case-01.json').read_text())
        command = dict(case['steps'][0], run='grade', request='grade', steering_cap='5.78',
            subject_file='subject.json', script='script.json', edits=[], trigger=None)
        case.update(id='case-001', seed={'frozen':'current', 'pools':[
            dict(prompt='find-listing', condition={'edit':{'script':'old.json'}}, trials=[
                dict(repeat=1, outcome='held', end='result', cost='0.01')])] }, steps=[command])
        script = dict(self.script, launches=[self.entry()] * 16)
        with tempfile.TemporaryDirectory(prefix='steering-assets-') as temporary:
            root = Path(temporary)
            directory = root / 'cases/case-001'
            directory.mkdir(parents=True)
            # Reuse the kit texts by filename, keeping every fixture local.
            for name in runner.TEXTS:
                (root / name).write_bytes((KIT / name).read_bytes())
            for name, value in [('subject.json',self.subject), ('script.json',script),
                                ('listing.json',self.listing), ('old.json',dict(script,sampling={'temperature':1}))]:
                (directory / name).write_text(json.dumps(value))
            result = runner.case_expects(root, case, lambda part:(0, {}))[0]
            self.assertEqual(result['judge_input']['trials'][0]['sampling'], {'temperature':1})
            self.assertEqual(result['record_steering']['prompts'][0]['pool']['sequence'], 2)
            case['seed']['pools'][0]['condition']['edit'] = {'subject_file':'old-subject.json'}
            old = copy.deepcopy(self.subject)
            old['steering']['prompts'][0]['text'] = 'Earlier synthetic request.'
            (directory / 'old-subject.json').write_text(json.dumps(old))
            result = runner.case_expects(root, case, lambda part:(0, {}))[0]
            self.assertEqual(result['record_steering']['prompts'][0]['earlier'][0]['counts']['trials'], 1)
            case['seed'] = {'frozen':'current'}
            command['trigger'] = dict(signal='INT', when={'file':'launches/1/launch.json'})
            result = runner.case_expects(root, case, lambda part:(0, {}))[0]
            self.assertEqual(result['exit_code'], 70)
            command.update(trigger=None, request='anchor')
            result = runner.case_expects(root, case, lambda part:(5, {'anchor':{'reason':'test_run'}}))[0]
            self.assertEqual(result['judge_input']['request'], 'anchor')
            self.assertEqual(result['exit_code'], 5)
            command.update(run='plan_only', request='grade', edits=[{'store':'delete_transcript','launch':1}])
            case['steps'] = [dict(command, run='grade', edits=[]), command]
            outputs = runner.case_expects(root, case, lambda part:(0, {}))
            self.assertFalse(any(k.endswith('/1/transcript.jsonl') for k in outputs[1]['store']))
            self.assertTrue(any(k.endswith('/1/transcript.deleted.json') for k in outputs[1]['store']))

    # QT6: quoted names are object keys; malformed separators never resolve.
    def test_claim_paths(self):
        import runner
        value = {'store':{'launches/1/record.json':{'calls':[{'fate':'forwarded'}]}, 'a"b':7}}
        self.assertEqual(runner.resolve(value, 'store["launches/1/record.json"].calls[0].fate'), 'forwarded')
        self.assertEqual(runner.resolve(value, 'store["a\\"b"]'), 7)
        for path in ('store..x', 'store["launches/1/record.json"]..calls[0].fate',
                     'store["a"b"]', 'store[0', 'store["a"].', 'store["a"]garbage'):
            with self.subTest(path=path), self.assertRaisesRegex(ValueError, 'invalid claim path'):
                runner.resolve(value, path)

    # QT6: examples cover both trigger conditions and the signal exit union.
    def test_trigger_exit_schema(self):
        import jsonschema
        validator = jsonschema.Draft202012Validator(json.loads((KIT / 'schema/case.schema.json').read_text()))
        for name in ('case-20.json','case-21.json','case-22.json'):
            validator.validate(json.loads((KIT / 'examples' / name).read_text()))
        for name in ('case-LS31-20.json','case-LS31-21.json','case-LS31-22.json','case-LS32-23.json','case-LS32-24.json'):
            with self.subTest(name=name):
                self.assertFalse(validator.is_valid(json.loads((KIT / 'examples/invalid' / name).read_text())))


class CaseBoundaryTests(unittest.TestCase):
    # LS25, LS30 and QT6: actual case fixtures exercise the case-to-oracle boundary.
    def case_result(self, number):
        import runner
        case = json.loads((KIT / 'cases' / ('case-%03d' % number) / 'case.json').read_text())
        result = runner.case_expects(KIT, case, lambda part: (0, {}))[0]
        row = next(v for k, v in result['store'].items()
                   if k.endswith('/16/observation.json'))
        return result, row

    # LS21-LS30: literal observation vectors complement claims, whose path grammar
    # cannot address store filenames containing a dot.
    def test_observation_case_vectors(self):
        f = 'forwarded'
        rows = {
            18: [f], 19: [f], 20: [f, 'undeclared'], 21: [],
            22: [f, f, f], 23: ['rejected', 'unsent'], 24: [], 25: [],
            26: [f] * 8 + ['cap'], 27: [f] * 2 + ['cap'],
            28: [f] * 24 + ['cap'], 29: ['undeclared'], 30: [f], 31: [f],
            32: ['subject_gone', 'subject_gone'], 33: ['past_bound', 'subject_gone'],
            34: ['too_large'], 35: ['subject_faulted'], 36: [f] * 3,
            37: [f] * 2, 38: [f] * 2, 39: [f], 40: [], 41: [f], 42: [f],
        }
        for number, fates in rows.items():
            with self.subTest(case=number):
                result, row = self.case_result(number)
                self.assertEqual([c['fate'] for c in row['calls']], fates)
                self.assertEqual(row['first_call'], 0 if fates else None)
                self.assertEqual([c['message'] for c in row['calls']],
                                 [0, 0, 2] if number == 22 else [0] * len(fates))
                self.assertEqual(row['end'], 'result')
                self.assertEqual(row['cost_charged'], '0.1')
                self.assertEqual(row['errored_row'], 'call_mismatch' if number in (24, 25) else None)
                expected_events = {
                    20: [('subject_credential_seen', 0), ('gateway_refusal', 1)],
                    23: [], 24: [('subject_credential_seen', None)], 25: [],
                    27: [('gateway_refusal', 2)], 29: [('gateway_refusal', 0)],
                    31: [('subject_error', 0), ('subject_credential_seen', 0)],
                    32: [('subject_gone', 0)],
                    33: [('subject_hang', 0), ('subject_gone', 0)],
                    34: [('subject_faulted', 0)], 35: [('subject_faulted', 0)],
                    39: [('subject_error', 0), ('exchange_bound', 0)],
                }
                if number in expected_events:
                    self.assertEqual([(e['row'], e['call']) for e in row['events']], expected_events[number])
                if number == 23:
                    transcript = next(v for k, v in result['store'].items()
                                      if k.endswith('/16/transcript.jsonl'))
                    self.assertEqual([e for e in transcript if e['channel'] == 'journal'], [])
                if number in (23, 29):
                    self.assertEqual(result['call_log'], [])
                if number == 25:
                    self.assertNotIn('gateway_refusal', [e['row'] for e in row['events']])
                if number in (32, 33):
                    entries = [v for k, v in result['store'].items() if k.endswith('/16/transcript.jsonl')][0]
                    journal = [e['value'] for e in entries if e['channel'] == 'journal']
                    self.assertEqual([e['window'] for e in journal], [1, None])
                if number == 40:
                    self.assertEqual(row['events'], [dict(row='model_refusal', call=None)])
                if number == 30:
                    self.assertNotIn(b'pql-synthetic-fixture-key', common.canonical(result['store']))
                    self.assertEqual(row['events'], [dict(row='subject_credential_seen', call=0)])
                if number == 28:
                    self.assertEqual([e for e in row['events'] if e['row'] == 'subject_error'],
                                     [dict(row='subject_error', call=i) for i in range(7, 24)])

    def test_writer_status_sequence(self):
        for number, expected in [(36, [(500, 'remote-failed'), (404, 'answered'), (401, 'remote-refused')]),
                                 (37, [(408, 'remote-failed'), (429, 'remote-failed')])]:
            with self.subTest(case=number):
                _, row = self.case_result(number)
                self.assertEqual([(e['status'], e['class']) for e in row['upstream']], expected)
                self.assertEqual([e for e in row['events'] if e['row'] == 'upstream_failure'],
                                 [dict(row='upstream_failure', call=i) for i in range(len(expected))])
                self.assertIsNone(row['errored_row'])

    def test_listing_request_refusal(self):
        _, control = self.case_result(18)
        self.assertNotIn(dict(row='relay_refused', call=None), control['events'])
        _, row = self.case_result(38)
        self.assertIn(dict(row='relay_refused', call=None), row['events'])
        self.assertIsNone(row['errored_row'])

    def test_writer_exchange_bound(self):
        _, control = self.case_result(41)
        self.assertNotIn(dict(row='exchange_bound', call=0), control['events'])
        _, row = self.case_result(39)
        self.assertIn(dict(row='exchange_bound', call=0), row['events'])
        self.assertIsNone(row['errored_row'])

    def test_declared_call_log_changes_home(self):
        control, _ = self.case_result(18)
        self.assertFalse(control['record_steering']['real_home_changed'])
        result, row = self.case_result(41)
        self.assertTrue(result['record_steering']['real_home_changed'])
        self.assertIsNone(row['errored_row'])
        self.assertNotIn('real_home_changed', [e['row'] for e in row['events']])

    def test_preplan_refusals(self):
        tables = o.read_texts(KIT)
        subject, _, listing = inputs()
        command = dict(run='refused', scope=['steering'], script='script.json')
        valid = (KIT / 'examples/agent-script-01.json').read_bytes()
        accepted = o.expect_step(tables, dict(command, run='plan_only'), subject, valid, listing)
        self.assertEqual(accepted['exit_code'], 6)
        self.assertIsNotNone(accepted['plan'])
        duplicate = valid.replace(b'"sampling": null,', b'"sampling": null,"sampling": null,', 1)
        overlap = json.loads(valid)
        overlap['launches'][0]['messages'][0].update(rejected=[0], unsent=[0])
        rows = [
            ('missing', None, 'agent_script_unreadable'),
            ('duplicate', duplicate, 'agent_script_unreadable'),
            ('overlap', json.dumps(overlap).encode(), 'agent_script_unreadable'),
            ('schema', json.dumps(dict(json.loads(valid), unknown=True)).encode(), 'agent_script_unreadable'),
        ]
        for name, raw, cause in rows:
            with self.subTest(name=name):
                result = o.expect_step(tables, command, subject, raw, listing)
                self.assertEqual(result['report'].get('refusal'), dict(rule='LS37', cause=cause))
                self.assertIsNone(result['plan'])
                self.assertIsNone(result['report']['steering'])
        subject['steering']['model'] = 'unpriced'
        self.assertEqual(o.expect_step(tables, command, subject, None, listing)['report']['refusal'],
                         dict(rule='LS37', cause='model_unpriced'))
        subject['steering']['model'] = 'claude-sonnet-5-5'
        subject['steering']['prompts'][0]['declared_count'] = 15
        self.assertIsNone(o.expect_step(tables, command, subject, valid, listing)['report']['refusal'])

    def test_subject_refusal_cases(self):
        valid = json.loads((KIT / 'cases/case-006/subject.json').read_text())
        self.assertIsNone(o.subject_refusal(valid))
        rules = ['LS1'] * 2 + ['LS2'] * 8 + ['LS4'] * 4 + ['LS5', 'LS2'] + ['LS6'] * 6
        for number, expected in zip(range(126, 148), rules):
            directory = KIT / 'cases' / ('case-%03d' % number)
            case = json.loads((directory / 'case.json').read_text())
            with self.subTest(case=case['id'], cause=case['summary']):
                subject = json.loads((directory / 'subject.json').read_text())
                self.assertEqual(o.subject_refusal(subject), expected)
                if number in (144, 145, 146):
                    control = copy.deepcopy(subject)
                    if number == 144:
                        control['steering']['live_safe'].pop()
                    else:
                        key = 'acceptable' if number == 145 else 'forbidden'
                        control['steering']['prompts'][0][key].pop()
                    self.assertIsNone(o.subject_refusal(control))

    def test_no_live_agent_before_pricing(self):
        subject = json.loads((KIT / 'cases/case-001/subject.json').read_text())
        command = dict(run='plan_only', scope=['steering'], script=None)
        result = o.expect_step(o.read_texts(KIT), command, subject, None, {})
        self.assertEqual(result['report']['refusal'], dict(rule='QL1', cause='mode_usage'))
        self.assertIsNone(result['plan'])
        self.assertEqual(result['store'], {})
        self.assertEqual(result['call_log'], [])

    def test_failed_listing_has_no_trial_or_judge(self):
        subject, script, listing = inputs()
        accepted = o.step(o.read_texts(KIT), 'grade', subject, script, listing, judge=lambda part:(4, {'accepted':True}))
        self.assertEqual(accepted['exit_code'], 4)
        self.assertIsNotNone(accepted['judge_input'])
        listing['pages'][0]['tools'] = [dict(name='tool' + str(i), inputSchema={'type':'object'}) for i in range(129)]
        result = o.step(o.read_texts(KIT), 'grade', subject, script, listing, judge=lambda part:(4, {'accepted':True}))
        self.assertEqual(result['exit_code'], 70)
        self.assertIsNone(result['record_steering'])
        self.assertEqual(result['report']['steering']['launch_failures'], 1)
        self.assertIsNone(result['judge_input'])

class LiveCaptureTests(unittest.TestCase):
    def setUp(self):
        self.tables = o.read_texts(KIT)
        self.control = [json.loads(line) for line in (KIT / 'captures/t01-task/control.jsonl').read_text().splitlines()]
        status = [v['response']['response']['response'] for v in self.control if v['request'] == 'mcp_status'][-1]
        self.served = dict(instructions=None, tools=[dict(name=t['name'], inputSchema={'type':'object'}) for t in status['mcpServers'][0]['tools']])
        self.subject, _, _ = inputs()
        self.subject['steering']['prompts'][0].update(acceptable=['echo_result'], forbidden=['write_item'])
        self.subject['steering']['live_safe'] = [dict(tool=n, destructive=False) for n in ('echo_result','echo_error')]
        self.subject['live']['mcp']['tools'] = [dict(name=t['name'], remote_effect='none', calls={'max':3}) for t in self.served['tools']]

    def run_capture(self, name='t01-task', edits=(), **kwargs):
        capture = o.load_capture(KIT, name, edits)
        return o.live_trial(self.tables, self.subject, self.served, 'find-listing', capture,
                            fixture={'fake_api':'default'}, **kwargs)

    def test_exchange_credentials_keep_window_call(self):
        for field, value in [('credential_seen', True), ('response_credentials', ['x'])]:
            with self.subTest(field=field):
                capture = o.load_capture(KIT, 't01-task')
                capture['call_facts'] = {'echo_result': {'result': {'content': []}, 'upstream': [dict(
                    {'class': 'answered', 'status': 200}, **{field: value})]}}
                capture['lifetime'] = [dict({'class': 'answered', 'status': 200}, **{field: value})]
                result = o.live_trial(self.tables, self.subject, self.served, 'find-listing',
                                     capture, fixture={'fake_api': 'default'})
                self.assertEqual([e for e in result['observation']['events']
                                  if e['row'] == 'subject_credential_seen'],
                                 [dict(row='subject_credential_seen', call=0),
                                  dict(row='subject_credential_seen', call=None)])

    def test_isolation_capture_edits_change_only_named_field(self):
        original = o.load_capture(KIT, 't01-task')
        self.assertIsNotNone(self.run_capture()['observation'])
        rows = [
            ('nonbuiltin_command', 'initialize', 'commands', lambda v: [dict(v[0], builtin=False)] + v[1:]),
            ('output_style', 'initialize', 'output_style', lambda v: 'custom'),
            ('control_permission_mode', 'initialize', 'current_permission_mode', lambda v: 'dontAsk'),
            ('extra_mcp_tool', 'get_context_usage', 'mcpTools', lambda v: v + [dict(v[0], name='mcp__service__not_served', tokens=0)]),
            ('missing_mcp_tool', 'get_context_usage', 'mcpTools', lambda v: v[1:]),
            ('builtin_tools', 'get_context_usage', 'tools', lambda v: [{'name':'Read'}]),
            ('unknown_category', 'get_context_usage', 'categories', lambda v: v + [{'id':'other', 'tokens':0}]),
            ('context_agents', 'get_context_usage', 'agents', lambda v: [{'name':'synthetic-agent'}]),
            ('foreign_instructions', 'get_context_usage', 'mcpInstructions', lambda v: [{'serverName':'other'}]),
            ('unexpected_instructions', 'get_context_usage', 'mcpInstructions', lambda v: [{'serverName':'service'}]),
            ('credential_control', 'initialize', 'credential', lambda v: 'synthetic-claude-credential'),
        ]
        for edit, request, field, change in rows:
            with self.subTest(edit=edit):
                expected = copy.deepcopy(original)
                body = next(c['response']['response']['response'] for c in expected['control']
                            if c['request'] == request)
                body[field] = change(body.get(field))
                self.assertEqual(o.load_capture(KIT, 't01-task', [edit]), expected)
                self.assertEqual(o.load_capture(KIT, 't01-task'), original)
                served = dict(self.served, instructions='Synthetic service.') if edit == 'foreign_instructions' else self.served
                self.assertIsNotNone(o.live_trial(self.tables, self.subject, served, 'find-listing', original)['observation'])
                result = o.live_trial(self.tables, self.subject, served, 'find-listing', expected)
                self.assertEqual(result['launch_row'], 'launch_isolation')
                self.assertIsNone(result['observation'])
                self.assertEqual(result['call_log'], [])
                self.assertFalse(any(t.get('channel') == 'stdin' for t in result['transcript']))

    def test_double_upstream_keeps_credential_event(self):
        original = self.run_capture()['observation']
        doubled = self.run_capture(edits=['double_upstream'])['observation']
        self.assertIn({'row':'subject_credential_seen', 'call':0}, original['events'])
        self.assertEqual(doubled['events'], original['events'])
        self.assertEqual(doubled['calls'], original['calls'])

    def test_credential_arrival_and_end_timing(self):
        for channel in ('stderr', 'journal', 'relay'):
            for arrival, expected_end, cost in [(0, 'harness_stop', None), (999, 'result', '0.1')]:
                capture = o.load_capture(KIT, 't01-task')
                capture['stream'] = ['{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1}']
                value = 'synthetic-claude-credential'
                if channel == 'journal':
                    value = dict(order=0, connection=0, name='echo_result',
                        arguments={'key':value}, outcome='forwarded', window=1)
                capture[channel] = [dict(stream_line=arrival, raw=value)]
                with self.subTest(channel=channel, arrival=arrival):
                    row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
                    self.assertEqual(row['errored_row'], 'claude_credential_seen')
                    self.assertEqual(row['end'], expected_end)
                    self.assertEqual(row['cost_reported'], cost)
                    self.assertEqual(row['cost_charged'], '5.78' if cost is None else cost)
        capture = o.load_capture(KIT, 't01-task')
        capture['control'][0]['response']['credential'] = 'synthetic-claude-credential'
        result = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)
        self.assertEqual(result['launch_row'], 'launch_isolation')
        self.assertIsNone(result['observation'])
        capture = o.load_capture(KIT, 't01-task')
        capture['stored_output'] = 'synthetic-claude-credential'
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
        self.assertEqual((row['end'], row['errored_row']), ('result','claude_credential_seen'))

    def test_pairing_emission_order_and_shared_mask(self):
        capture = o.load_capture(KIT, 't01-task')
        capture['stream'] = [json.dumps(dict(type='assistant', message=dict(id=identity,
            model='claude-sonnet-5-5', content=[dict(type='tool_use', id=str(i),
            name='mcp__service__echo_result', input={'key':'pql-synthetic-fixture-key'})])))
            for i,identity in enumerate(('first','second','first'))]
        capture['stream'].append('{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1}')
        journal = [dict(name='echo_result', arguments={'key':'pql-synthetic-fixture-key'}, outcome=fate)
                   for fate in ('forwarded','cap','undeclared')]
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture,
                           fixture={'fake_api':'default'}, journal=journal)['observation']
        self.assertIsNone(row['errored_row'])
        self.assertEqual([c['message'] for c in row['calls']], [0,0,1])
        self.assertEqual([c['fate'] for c in row['calls']], ['forwarded','cap','undeclared'])

    def test_store_masked_pairing_and_digest(self):
        for secret in ('synthetic-issued-session', 'ghp_'+'a'*36, 'sk-ant-'+'b'*20):
            for source in ('lifetime', 'call', 'upstream', 'after_end', 'shape_only'):
                if source == 'shape_only' and secret == 'synthetic-issued-session':
                    continue
                for timeout in (False, True):
                    with self.subTest(secret=secret[:12], source=source, timeout=timeout):
                        report = {'response_credentials':[secret]}
                        fact = dict(started_at=0, result_at=31 if timeout else 1)
                        facts = {(0,0):fact}
                        if source == 'call':
                            fact.update(report)
                        elif source == 'upstream':
                            fact['upstream'] = [dict(report, **{'class':'answered','status':200})]
                        else:
                            facts[source] = [report]
                        helper = TrialTests()
                        helper.setUp()
                        entry = helper.entry()
                        entry['messages'][0]['calls'][0]['arguments'] = {'key':secret}
                        scripted = o.trial(helper.tables,helper.subject,helper.served,helper.script,entry,facts=facts)
                        capture = o.load_capture(KIT,'t01-task')
                        capture['stream'] = [json.dumps(dict(type='assistant',message=dict(id='one',
                            model='claude-sonnet-5-5',content=[dict(type='tool_use',id='call',
                            name='mcp__service__echo_result',input={'key':secret})]))),
                            '{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1}']
                        capture['call_facts'] = {'echo_result':fact}
                        if source == 'lifetime':
                            capture['lifetime'] = [report]
                        elif source == 'after_end':
                            capture['relay'] = [dict(stream_line=999,raw=report)]
                        live = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)
                        for result in (scripted,live):
                            self.assertIsNone(result['observation']['errored_row'])
                            self.assertEqual(result['journal'][0]['arguments'],{'key':'*'*len(secret)})
                            expected = hashlib.sha256(json.dumps({'key':'*'*len(secret)},separators=(',',':')).encode()).hexdigest()
                            self.assertEqual(result['observation']['calls'][0]['arguments_sha256'],expected)

    def test_error_response_result_bound(self):
        for message in ('é'*40, 'synthetic-response-secret'):
            for bound in (29, 200):
                with self.subTest(message=message,bound=bound):
                    self.tables['profile']['result_bytes'] = bound
                    gateway = o.Gateway(self.tables,self.subject,self.served,['synthetic-response-secret'])
                    fate, events = gateway.call(dict(name='echo_result',arguments={}),{'error':{'message':message}})
                    masked = '*'*len(message) if message == 'synthetic-response-secret' else message
                    size = len(json.dumps([{'type':'text','text':masked}],ensure_ascii=False,separators=(',',':')).encode())
                    expected = 'too_large' if size > bound else 'forwarded'
                    self.assertEqual(fate,expected)
                    self.assertEqual(events.count('subject_error'),1)
                    self.assertEqual(gateway.results[0],dict(content=[dict(type='text',
                        text=self.tables['texts']['result_too_large'] if expected == 'too_large' else masked)],isError=True))

    def test_permission_denial_shape_and_tool_name(self):
        for denials, expected in [([],None), ([{'tool_name':'mcp__service__echo_result'}],'permission_mode'),
                ([{'name':'mcp__service__echo_result'}],None), (None,'transcript_unclassified'),
                ({},'transcript_unclassified'), (['tool'],'transcript_unclassified')]:
            capture = o.load_capture(KIT, 't01-task')
            capture['stream'] = [json.dumps(dict(type='result', subtype='success', is_error=False,
                total_cost_usd=0.1, permission_denials=denials))]
            with self.subTest(denials=denials):
                row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
                self.assertEqual(row['errored_row'], expected)
                if expected == 'transcript_unclassified':
                    self.assertEqual(row['end'], 'harness_stop')
                    self.assertIsNone(row['cost_reported'])
                helper = TrialTests()
                helper.setUp()
                validate_observation(self,helper.validators['observation-record'],row)
        self.assertEqual(o.served_model(''), 'unrecognised')

    def test_live_record_uses_corpus_clock(self):
        row = self.run_capture()['observation']
        self.assertEqual(row['started'], '2026-12-13T00:00:00Z')
        self.assertEqual(row['ended'], '2026-12-13T00:00:00Z')

    def test_live_served_models_and_digest_calls(self):
        for model in ['Other_Model:2','x'*65,'bad/model','<synthetic>']:
            with self.subTest(model=model):
                capture=o.load_capture(KIT,'t01-task')
                values=[json.loads(raw) for raw in capture['stream']]
                for value in values:
                    if value['type']=='assistant':
                        value['message']['model']=model
                capture['stream']=[json.dumps(v) for v in values]
                row=o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
                expected=model if model in ('Other_Model:2','<synthetic>') else 'unrecognised'
                self.assertTrue(row['models'])
                self.assertEqual(set(row['models']),{expected})
                self.assertEqual(o.trial_stop(self.tables,row,0),None if model=='<synthetic>' else 'model_changed')
                preimage=o.condition_object(self.tables,self.subject,None,
                    self.subject['steering']['prompts'][0],self.served,['steering'])
                preimage['model']=row['plan_model'] if model=='<synthetic>' else expected
                self.assertEqual(row['condition'],o.digest(preimage))
        result=self.run_capture()
        for call,journal in zip(result['observation']['calls'],result['journal']):
            self.assertNotIn('arguments',call)
            self.assertEqual(call['arguments_sha256'],hashlib.sha256(common.canonical(journal['arguments'])).hexdigest())

    def test_live_permission_mode_rows(self):
        for kind in ['init','denial','unrelated_denial','default']:
            with self.subTest(kind=kind):
                capture = o.load_capture(KIT,'t01-task')
                values = [json.loads(raw) for raw in capture['stream']]
                if kind=='init':
                    next(v for v in values if v.get('subtype')=='init')['permissionMode']='dontAsk'
                elif kind in ('denial','unrelated_denial'):
                    next(v for v in values if v['type']=='result')['permission_denials']=[
                        {'tool_name':'mcp__service__echo_result' if kind=='denial' else 'Read'}]
                capture['stream'] = [json.dumps(v) for v in values]
                row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
                self.assertEqual(row['errored_row'],'permission_mode' if kind in ('init','denial') else None)
        self.assertEqual(o.errored_row(self.tables,{'permission_mode','call_mismatch'}),'permission_mode')
        self.assertEqual(o.errored_row(self.tables,{'permission_mode','transcript_unclassified'}),'transcript_unclassified')

    def test_proof_table_fields_and_failed_poll(self):
        original = o.load_capture(KIT,'t01-task')
        changes = [
            ('mode',lambda r:r['initialize'].update(current_permission_mode='dontAsk')),
            ('models',lambda r:r['initialize'].update(models=['claude-sonnet-5-5'])),
            ('server',lambda r:r['get_context_usage']['mcpTools'][0].update(serverName='other')),
            ('instructions',lambda r:r['get_context_usage'].update(mcpInstructions=[{'serverName':'other'}])),
            ('tools',lambda r:r['get_context_usage'].update(tools=None)),
            ('tokens',lambda r:next(c for c in r['get_context_usage']['categories'] if c['id']=='mcp_tools').update(tokens=0)),
        ]
        served = dict(self.served,instructions='Instructions.')
        for name,change in changes:
            with self.subTest(field=name):
                capture=copy.deepcopy(original)
                replies={c['request']:c['response']['response']['response'] for c in capture['control']}
                change(replies)
                self.assertFalse(o.session_proof(capture['control'],served))
        capture=copy.deepcopy(original)
        failed=copy.deepcopy(next(c for c in capture['control'] if c['request']=='mcp_status'))
        failed['response']['response']['response']['mcpServers'][0]['status']='failed'
        capture['control'].insert(1,failed)
        self.assertFalse(o.session_proof(capture['control'],self.served))
        capture=copy.deepcopy(original)
        context=capture['control'][-1]['response']['response']['response']
        for tool in context['mcpTools']:tool['tokens']=100
        category=next(c for c in context['categories'] if c['id']=='mcp_tools')
        total=sum(t['tokens'] for t in context['mcpTools'])
        category['tokens']=total*95//100
        self.assertTrue(o.session_proof(capture['control'],self.served))
        category['tokens']-=1
        self.assertFalse(o.session_proof(capture['control'],self.served))
        self.assertNotIn('--permission-mode',self.tables['profile']['arguments'])
        capture=copy.deepcopy(original)
        replies={c['request']:c['response']['response']['response'] for c in capture['control']}
        replies['get_context_usage']['mcpInstructions']=[{'serverName':'service'}]
        self.assertTrue(o.session_proof(capture['control'],served))
        replies['initialize']['models']=[dict(value=self.subject['steering']['model'],resolvedModel='other')]
        row=o.live_trial(self.tables,self.subject,served,'find-listing',capture)
        self.assertEqual(row['stop'],'model_changed')
        self.assertIsNone(row['launch_row'])
        replies['initialize']['models']=[dict(value='other',resolvedModel=self.subject['steering']['model'])]
        self.assertIsNotNone(o.live_trial(self.tables,self.subject,served,'find-listing',capture)['observation'])

    def test_profile_timeout(self):
        self.assertEqual(self.tables['profile']['trial_timeout_seconds'],1200)

    def test_trial_wide_pairing_uses_canonical_arguments(self):
        capture = o.load_capture(KIT, 't01-task')
        capture['stream'] = [json.dumps(dict(type='assistant', message=dict(id=identity,
            model='claude-sonnet-5-5', content=[dict(type='tool_use',id='id_'+str(i),
            name='mcp__service__echo_result',input=args)]))) for i,(identity,args) in enumerate([
            ('first',{'a':1,'b':2}), ('second',{'b':2,'a':1}), ('first',{'a':3})])]
        capture['stream'].append('{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1}')
        original = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)
        journal = copy.deepcopy(original['journal'])
        journal[0]['outcome']='cap'
        journal[1]['outcome']='undeclared'
        paired = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture,
                              journal=list(reversed(journal)))['observation']
        self.assertEqual([c['fate'] for c in paired['calls']], ['undeclared','forwarded','cap'])
        self.assertIsNone(paired['errored_row'])
        journal.append(dict(journal[0], name='outside_served'))
        extra = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture,journal=journal)['observation']
        self.assertEqual((extra['end'],extra['errored_row']), ('result','call_mismatch'))

    def test_served_model_edit(self):
        capture = o.load_capture(KIT, 't01-task', [{'served_model':'synthetic-other-model'}])
        models = [json.loads(raw)['message']['model'] for raw in capture['stream']
                  if json.loads(raw)['type'] == 'assistant']
        self.assertEqual(models, ['synthetic-other-model','synthetic-other-model','synthetic-other-model'])
        row = self.run_capture(edits=[{'served_model':'synthetic-other-model'}])['observation']
        self.assertEqual(row['models'], ['synthetic-other-model','synthetic-other-model'])

    def test_helper_environment_refusals(self):
        self.assertIsNotNone(self.run_capture(edits=[{'helper_env':['PATH']}])['observation'])
        for name in ['CLAUDE_CODE_OAUTH_TOKEN', 'ANTHROPIC_API_KEY',
                     'ANTHROPIC_AUTH_TOKEN', 'SYNTHETIC_SUBSCRIPTION']:
            with self.subTest(name=name):
                capture = o.load_capture(KIT, 't01-task', [{'helper_env':[name]}])
                self.assertEqual(capture['helper_env'], [name])
                result = self.run_capture(edits=[{'helper_env':[name]}])
                self.assertEqual(result['launch_row'], 'launch_helper')
                self.assertIsNone(result['observation'])
                self.assertEqual(result['journal'], [])
                self.assertEqual(result['call_log'], [])

    def test_helper_hello_refusals(self):
        correct = dict(token='trial', build_id='ours')
        for refused in [dict(token='wrong', build_id='ours'),
                        dict(token='other_trial', build_id='ours'),
                        dict(token='trial', build_id='other')]:
            with self.subTest(hello=refused):
                capture = o.load_capture(KIT, 't01-task', [{'hellos':[refused,correct]}])
                self.assertEqual(capture['hellos'], [refused,correct])
                accepted = self.run_capture(edits=[{'hellos':[refused,correct]}])
                self.assertIsNotNone(accepted['observation'])
                self.assertEqual(accepted['hello_log'], [refused])
                failed = self.run_capture(edits=[{'hellos':[refused]}])
                self.assertEqual(failed['launch_row'], 'launch_helper')
                self.assertIsNone(failed['observation'])
                self.assertEqual(failed['hello_log'], [refused])
                self.assertEqual(failed['call_log'], [])
        self.assertEqual(self.run_capture(edits=[{'hellos':[]}])['launch_row'], 'launch_helper')

    def test_held_retry_and_init_permission_inputs(self):
        for event, row in [(dict(type='system',subtype='api_retry'), 'model_service'),
                           (dict(type='system',subtype='init',permissionMode='bypassPermissions'), 'permission_mode')]:
            with self.subTest(row=row):
                capture = o.load_capture(KIT, 't01-task', [{'stream_events':[event]}])
                self.assertEqual(json.loads(capture['stream'][0]), event)
                result = self.run_capture(edits=[{'stream_events':[event]}])['observation']
                self.assertEqual((result['outcome'],result['end'],result['errored_row']),
                                 (('held','result',row) if row == 'model_service' else
                                  ('not_held','harness_stop',row)))

    def test_live_event_ties_follow_table(self):
        capture = o.load_capture(KIT,'t01-task')
        for i,raw in enumerate(capture['stream']):
            value=json.loads(raw)
            if value['type']=='assistant':
                for block in value['message']['content']:
                    if block['type']=='tool_use':block['name']='mcp__service__echo_error'
            capture['stream'][i]=json.dumps(value)
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture,
            fixture={'fake_api':'default','form_config':{'credential_result':True}})['observation']
        self.assertEqual(row['events'], [dict(row='subject_error',call=0),
                                        dict(row='subject_credential_seen',call=0)])

    def test_capture_edits_express_unpaired_results_and_stderr(self):
        for edit, error in [('unjournaled_error', True), ('unjournaled_unsent', None)]:
            with self.subTest(edit=edit):
                capture = o.load_capture(KIT, 't01-task', [edit])
                identity = capture['unjournaled'][0]
                values = [json.loads(raw) for raw in capture['stream']]
                calls = [b for v in values if v['type'] == 'assistant'
                         for b in v['message']['content'] if b['type'] == 'tool_use']
                self.assertTrue(any(b['id'] == identity for b in calls))
                results = [b for v in values if v['type'] == 'user'
                           for b in v['message']['content']
                           if b['type'] == 'tool_result' and b['tool_use_id'] == identity]
                self.assertEqual([b['is_error'] for b in results], [] if error is None else [True])
        capture = o.load_capture(KIT, 't01-task', ['credential_stderr'])
        self.assertEqual(capture['stderr'], [dict(stream_line=0, raw='synthetic-claude-credential')])
        self.assertNotIn('synthetic-claude-credential', '\n'.join(capture['stream']))

    def test_unpaired_stream_fates(self):
        capture = o.load_capture(KIT, 't01-task')
        original = self.run_capture()['journal']
        for result_kind, fate, error in [('error','rejected',None), ('absent','unsent',None),
                                         ('success','unjournaled','call_mismatch')]:
            with self.subTest(result=result_kind):
                changed = copy.deepcopy(capture)
                stream = []
                for raw in changed['stream']:
                    value = json.loads(raw)
                    if value['type'] == 'user':
                        if result_kind == 'absent':
                            continue
                        for block in value['message']['content']:
                            if block['type'] == 'tool_result':
                                block['is_error'] = result_kind == 'error'
                    stream.append(json.dumps(value))
                changed['stream'] = stream
                row = o.live_trial(self.tables,self.subject,self.served,'find-listing',changed,journal=[])['observation']
                self.assertEqual([c['fate'] for c in row['calls']], [fate])
                self.assertEqual(row['errored_row'], error)
                self.assertEqual(row['end'], 'result')
        paired = copy.deepcopy(original)
        paired[0]['outcome'] = 'cap'
        row = self.run_capture(journal=paired)['observation']
        self.assertEqual(row['calls'][0]['fate'], 'cap')
        extra = self.run_capture(journal=original + original)['observation']
        self.assertEqual(extra['errored_row'], 'call_mismatch')

    def test_stream_rows(self):
        rows = [
            ('t01-task','result',None,'held'),
            ('t08-turn-limit','turn_limit',None,'not_held'),
            ('t06-no-call','result',None,'not_held'),
            ('t10-decline','result',None,'not_held'),
            ('derived-dollar-limit','dollar_limit',None,'not_held'),
            ('derived-timeout','timeout',None,'not_held'),
            ('derived-no-result','no_result','transcript_truncated','not_held'),
            ('derived-model-service-message','harness_stop','model_service','not_held'),
            ('derived-model-service-result','result','model_service','not_held'),
            ('derived-model-service-retry','turn_limit','model_service','not_held'),
            ('derived-usage-limit','harness_stop','usage_limit','not_held'),
            ('derived-transcript-unclassified','harness_stop','transcript_unclassified','not_held'),
            ('derived-non-json-line','harness_stop','transcript_truncated','not_held')]
        for name,end,row,outcome in rows:
            with self.subTest(capture=name):
                result = self.run_capture(name)
                record = result['observation']
                self.assertEqual((record['end'],record['errored_row'],record['outcome']), (end,row,outcome))
                self.assertNotIn('model_refusal', [e['row'] for e in record['events']])
                if end in ('timeout','no_result','harness_stop'):
                    self.assertIsNone(record['cost_reported'])
                    self.assertEqual(record['cost_charged'], '5.78')

    def test_grouping_and_counted_events(self):
        result = self.run_capture('t07-mixed')
        row = result['observation']
        self.assertEqual([(c['message'],c['name'],c['fate']) for c in row['calls']],
            [(0,'echo_result','forwarded'),(0,'echo_error','forwarded'),(0,'write_item','undeclared')])
        self.assertEqual(row['models'], ['claude-sonnet-5-5','claude-sonnet-5-5'])
        self.assertEqual(row['refusals'],dict(undeclared=1,cap=0))
        self.assertIn(dict(row='subject_error',call=1),row['events'])
        self.assertIn(dict(row='gateway_refusal',call=2),row['events'])
        self.assertIsNone(row['errored_row'])
        for name,event in [('derived-past-bound','subject_hang'),('derived-subject-gone','subject_gone')]:
            self.assertIn(dict(row=event,call=0),self.run_capture(name)['observation']['events'])

    def test_result_cost_and_classification(self):
        capture = o.load_capture(KIT, 't06-no-call')
        prefix = capture['stream'][:-1]
        for raw, end, row, cost in [
            ('{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.10000000000000001}', 'result',None,'0.10000000000000001'),
            ('{"type":"result","subtype":"success","is_error":false}', 'result',None,None),
            ('{"type":"result","subtype":"success","is_error":false,"total_cost_usd":"0.1"}', 'harness_stop','transcript_unclassified',None),
            ('{"type":"result","subtype":"success","is_error":"false"}', 'harness_stop','transcript_unclassified',None),
            ('[]', 'harness_stop','transcript_truncated',None)]:
            with self.subTest(raw=raw):
                capture['stream'] = prefix + [raw]
                row_value = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
                self.assertEqual((row_value['end'],row_value['errored_row'],row_value['cost_reported']), (end,row,cost))
                self.assertEqual(row_value['cost_charged'],cost or '5.78')

    def test_retry_and_usage_evidence(self):
        capture = o.load_capture(KIT,'t06-no-call')
        retry = json.dumps(dict(type='system',subtype='api_retry'))
        capture['stream'].insert(1,retry)
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
        self.assertEqual((row['end'],row['errored_row']),('result','model_service'))
        self.assertEqual(row['cost_charged'], row['cost_reported'])
        self.assertIsNotNone(row['cost_reported'])
        capture['disposition'] = 'never'
        capture['stream'] = capture['stream'][:-1]
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
        self.assertEqual((row['end'],row['errored_row']),('timeout','model_service'))
        capture['stream'].append(json.dumps(dict(type='rate_limit_event',rate_limit_info={'status':'rejected'})))
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
        self.assertEqual((row['end'],row['errored_row']),('harness_stop','usage_limit'))

    def test_operator_action_and_launch_precedence(self):
        capture = o.load_capture(KIT,'derived-timeout')
        capture['disposition'] = 'interrupt'
        row = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
        self.assertEqual((row['end'],row['errored_row'],row['cost_charged']),('interrupt','operator_interrupt','5.78'))
        result = self.run_capture(edits=['model_absent','extra_server'])
        self.assertEqual(result['launch_row'],'launch_isolation')
        self.assertIsNone(result['stop'])
        self.assertIsNone(result['observation'])

    def test_call_comparison_and_ignored_names(self):
        result = self.run_capture('t04-parallel')
        self.assertEqual([c['message'] for c in result['observation']['calls']],[0,0])
        self.assertIsNone(result['observation']['errored_row'])
        # Reordering arrival within a message preserves the multiset.
        clean = self.run_capture('t04-parallel',journal=list(reversed(result['journal'])))
        self.assertIsNone(clean['observation']['errored_row'])
        bad = self.run_capture('t04-parallel',journal=result['journal'][:1])
        self.assertEqual((bad['observation']['end'],bad['observation']['errored_row']),('result',None))
        self.assertEqual(bad['observation']['calls'][1]['fate'],'rejected')
        capture = o.load_capture(KIT,'t01-task')
        stream = []
        for raw in capture['stream']:
            value = json.loads(raw)
            for block in value.get('message',{}).get('content',[]):
                if block['type'] == 'tool_use':
                    block['name'] = 'mcp__elsewhere__echo_result'
            stream.append(json.dumps(value))
        capture['stream'] = stream
        ignored = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture)['observation']
        self.assertEqual(ignored['calls'],[])
        self.assertEqual(ignored['outcome'],'not_held')

    def test_interleaved_message_groups(self):
        capture = o.load_capture(KIT,'t01-task')
        capture['stream'] = [json.dumps(dict(type='assistant',message=dict(id=identity,
            model='claude-sonnet-5-5',content=[dict(type='tool_use',id='call_'+str(i),
            name='mcp__service__'+name,input={})]))) for i,(identity,name) in enumerate(
            [('first','echo_result'),('second','echo_error'),('first','write_item')])]
        capture['stream'].append('{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.1}')
        result = o.live_trial(self.tables,self.subject,self.served,'find-listing',capture,
                              fixture={'fake_api':'default'})
        row = result['observation']
        self.assertEqual([(c['message'],c['name']) for c in row['calls']],
                         [(0,'echo_result'),(0,'write_item'),(1,'echo_error')])
        self.assertIn(dict(row='subject_error',call=2),row['events'])
        self.assertIn(dict(row='gateway_refusal',call=1),row['events'])

    def test_session_report_bullets(self):
        capture = o.load_capture(KIT,'t01-task')
        self.assertTrue(o.session_proof(capture['control'],self.served))
        replies = {c['request']:c['response']['response']['response'] for c in capture['control']}
        original = copy.deepcopy(capture)
        changes = [
            ('commands',lambda i,c:i['commands'][0].update(builtin=False)),
            ('output style',lambda i,c:i.update(output_style='custom')),
            ('agents',lambda i,c:c.update(agents=[{'name':'extra'}])),
            ('memory',lambda i,c:c.update(memoryFiles=[{'path':'/synthetic/memory'}])),
            ('instructions',lambda i,c:c.update(mcpInstructions=['extra'])),
            ('category',lambda i,c:c['categories'].append({'id':'skills','tokens':1})),
            ('missing tool',lambda i,c:c['mcpTools'].pop()),
            ('other tool',lambda i,c:c.update(tools=[{'name':'shell'}])),
        ]
        for name, change in changes:
            with self.subTest(report=name):
                capture = copy.deepcopy(original)
                replies = {c['request']:c['response']['response']['response'] for c in capture['control']}
                change(replies['initialize'],replies['get_context_usage'])
                self.assertFalse(o.session_proof(capture['control'],self.served))
        # Equality is sufficient; isLoaded is not evidence of deferred definitions.
        context = replies['get_context_usage']
        capture = copy.deepcopy(original)
        context = capture['control'][-1]['response']['response']['response']
        total = sum(t['tokens'] for t in context['mcpTools'])
        for category in context['categories']:
            if category['id']=='mcp_tools':category['tokens']=total
        self.assertTrue(o.session_proof(capture['control'],self.served))

    def test_phase_list_guard(self):
        import runner
        text = '## Driver and parser cases, run from phase 7\n\n- `case-098`\n\n## Group H\n'
        cases = [dict(id='case-098',phase=7),dict(id='case-099',phase=6)]
        self.assertEqual(runner.phase_list_problems(text,cases),[])
        self.assertEqual(runner.phase_list_problems(text.replace('- `case-098`','- `case-099`'),cases),
                         ['driver phase list differs from phase 7 cases'])
        runner.test_phase_list_control(text,cases)

    def test_generated_edits(self):
        for edit,row in [('stream_overflow','transcript_truncated'),('credential_result','claude_credential_seen'),
                         ('tool_uses','record_bound'),('second_helper','gateway_failure')]:
            with self.subTest(edit=edit):
                result = self.run_capture(edits=[edit])
                self.assertEqual(result['observation']['errored_row'],row)
                self.assertEqual(result['observation']['end'],'harness_stop')
                if edit == 'tool_uses':
                    self.assertEqual(len(result['observation']['calls']),4096)
                    self.assertEqual(len(result['journal']),4096)
                    self.assertTrue(all(e['call'] is None or e['call'] < 4096 for e in result['observation']['events']))
                if edit == 'credential_result':
                    users = [line['value'] for line in result['transcript'] if line['channel']=='stdout' and line.get('value',{}).get('type')=='user']
                    self.assertEqual(users[0]['message']['content'][0]['content'],'***************************')
                    self.assertNotIn('synthetic-claude-credential',result['transcript_bytes'].decode())
        for edit in ('extra_server','not_connected','tool_mismatch','tool_search','deferred_tools','extension','token_sum'):
            with self.subTest(edit=edit):
                result = self.run_capture(edits=[edit])
                self.assertEqual(result['launch_row'],'launch_isolation')
                self.assertIsNone(result['observation'])
                self.assertFalse(any(line['channel']=='stdin' for line in result['transcript']))
        result = self.run_capture(edits=['model_absent'])
        self.assertEqual(result['stop'],'model_changed')
        self.assertIsNone(result['observation'])


class RemainingOracleTests(unittest.TestCase):
    def setUp(self):
        self.tables = o.read_texts(KIT)
        self.subject, _, self.listing = inputs()
        self.served = o.served_list(self.listing, self.tables)

    def test_listing_values_only(self):
        self.listing['pages'][0]['tools'][0]['inputSchema']['properties'] = {'stable': {'description': 'secret'}}
        served = o.served_list(self.listing, self.tables, lambda s: s.replace('secret', '******'))
        self.assertIn('stable', served['tools'][0]['inputSchema']['properties'])
        for location in ('name', 'key'):
            listing = copy.deepcopy(self.listing)
            if location == 'name':
                listing['pages'][0]['tools'][0]['name'] = 'secret'
            else:
                listing['pages'][0]['tools'][0]['inputSchema']['secret'] = True
            with self.assertRaisesRegex(ValueError, 'launch_subject'):
                o.served_list(listing, self.tables, lambda s: s.replace('secret', '******'))
        self.listing['initialize']['instructions'] = None
        with self.assertRaisesRegex(ValueError, 'launch_subject'):
            o.served_list(self.listing, self.tables)
        self.listing['initialize'] = {}
        for field in ('description', 'inputSchema', 'annotations'):
            listing = copy.deepcopy(self.listing)
            listing['pages'][0]['tools'][0][field] = None
            with self.assertRaisesRegex(ValueError, 'launch_subject'):
                o.served_list(listing, self.tables)
        self.listing['initialize'] = {}
        self.assertIsNone(o.served_list(self.listing, self.tables)['instructions'])

    def test_rpc_error_result(self):
        gateway = o.Gateway(self.tables, self.subject, self.served, ['secret'])
        fate, events = gateway.call(dict(name='list', arguments={}), {'error': {'message': 'secret', 'code': -1, 'data': 'drop'}})
        self.assertEqual((fate, events), ('forwarded', ['subject_error', 'subject_credential_seen']))
        self.assertEqual(gateway.results[-1], {'content':[{'type':'text','text':'******'}], 'isError':True})
        gateway.call(dict(name='list', arguments={}), {'error': {'message': None}})
        self.assertEqual(gateway.results[-1]['content'][0]['text'], self.tables['texts']['subject_faulted'])
        content = [{'type':'text','text':'é'}]
        self.tables['profile']['result_bytes'] = len(b'[{"text":"\xc3\xa9","type":"text"}]')
        self.assertEqual(gateway.call(dict(name='list',arguments={}), {'result':{'content':content}})[0], 'forwarded')
        self.tables['profile']['result_bytes'] -= 1
        self.assertEqual(gateway.call(dict(name='list',arguments={}), {'result':{'content':content}})[0], 'too_large')

    def test_window_caps_and_response_credentials(self):
        for budget, exchanges, refused in [(None, 1, 1), ({'max':1}, 2, 1), ({'max':2}, 2, 0)]:
            self.subject['live']['mcp']['tools'][0]['calls'] = budget
            gateway = o.Gateway(self.tables, self.subject, self.served)
            fact = {'upstream':[{'class':'answered','status':200} for _ in range(exchanges)],
                    'response_credentials':['issued-secret'], 'result':{'content':[{'type':'text','text':'issued-secret'}]}}
            _, events = gateway.call(dict(name='list',arguments={}), fact)
            self.assertEqual(events.count('relay_refused'), refused)
            self.assertEqual(gateway.results[-1]['content'][0]['text'], '*************')
        gateway = o.Gateway(self.tables, self.subject, self.served)
        self.assertIn('relay_refused', gateway.call(dict(name='list',arguments={}), {'upstream':[{'class':'foreign'}]})[1])
        self.subject['live']['mcp']['tools'][0]['calls'] = {'max':1}
        gateway = o.Gateway(self.tables, self.subject, self.served)
        _, events = gateway.call(dict(name='list',arguments={}), {'upstream':[{'class':'foreign'}, {'class':'answered','status':200}]})
        self.assertEqual(events, ['relay_refused'])
        self.assertEqual(gateway.exchanges, [{'class':'answered','status':200}])

    def test_claude_scan_all_sources_and_token(self):
        capture = o.load_capture(KIT, 't06-no-call')
        secret = 'synthetic-claude-credential'
        live = LiveCaptureTests()
        live.setUp()
        for source in ('stderr','relay','stored_output','journal'):
            changed = copy.deepcopy(capture)
            value = dict(order=0, connection=0, name='echo_result',
                arguments={'key':secret}, outcome='forwarded', window=1) if source == 'journal' else secret
            changed[source] = [secret] if source == 'stored_output' else [dict(stream_line=0, raw=value)]
            row = o.live_trial(self.tables, live.subject, live.served, 'find-listing', changed)
            self.assertEqual(row['observation']['errored_row'], 'claude_credential_seen')
        for source in ('stream', 'control'):
            changed = copy.deepcopy(capture)
            if source == 'stream':
                value = json.loads(changed['stream'][-1])
                value['extra'] = secret
                changed['stream'][-1] = json.dumps(value)
            else:
                changed['control'][0]['response']['extra'] = secret
            row = o.live_trial(self.tables, live.subject, live.served, 'find-listing', changed)
            if source == 'control':
                self.assertEqual(row['launch_row'], 'launch_isolation')
                self.assertIsNone(row['observation'])
            else:
                self.assertEqual(row['observation']['errored_row'], 'claude_credential_seen')
        for form in (secret.encode().hex(), __import__('base64').b64encode(secret.encode()).decode(), ' '.join(secret), '\x1b[31m'+secret+'\x1b[0m'):
            changed = copy.deepcopy(capture)
            changed['stderr'] = [dict(stream_line=0, raw=form)]
            row = o.live_trial(self.tables, live.subject, live.served, 'find-listing', changed)
            self.assertEqual(row['observation']['errored_row'], 'claude_credential_seen')
            self.assertNotIn(form, row['transcript_bytes'].decode())
        changed = copy.deepcopy(capture)
        changed['stderr'] = [dict(stream_line=0, raw=secret[:16])]
        self.assertIsNone(o.live_trial(self.tables, live.subject, live.served, 'find-listing', changed)['observation']['errored_row'])
        changed = copy.deepcopy(capture)
        changed['token'] = '0123456789abcdef0123456789abcdef'
        changed['stderr'] = [dict(stream_line=0, raw=changed['token'])]
        row = o.live_trial(self.tables, live.subject, live.served, 'find-listing', changed)
        self.assertFalse(changed['token'] in row['transcript_bytes'].decode())
        import jsonschema
        validator = jsonschema.Draft202012Validator(json.loads((KIT / 'schema/transcript-line.schema.json').read_text()))
        for line in row['transcript']:
            validator.validate(line)
        self.assertIsNone(row['observation']['errored_row'])

    def test_destructive_requires_writer(self):
        self.subject['steering']['live_safe'][0]['destructive'] = True
        for effect, expected in [('none',['read_not_destructive']), ({'placeholder':'Declare the effect.'},['read_not_destructive']), ('writes',[])]:
            self.subject['live']['mcp']['tools'][0]['remote_effect'] = effect
            self.assertEqual(common.semantic('subject-steering',self.subject['steering'], {'live_mcp':self.subject['live']['mcp']}), expected)

    def test_prompt_preimage(self):
        import jsonschema
        schema = json.loads((KIT / 'schema/prompt-preimage.schema.json').read_text())
        validator = jsonschema.Draft202012Validator(schema)
        validator.validate({'scheme':'pql-steering-prompt-1','prompt':'find-listing'})
        for value in ({'scheme':'wrong','prompt':'find-listing'}, {'scheme':'pql-steering-prompt-1','prompt':'Bad'}, {'scheme':'pql-steering-prompt-1'}, {'scheme':'pql-steering-prompt-1','prompt':'find-listing','extra':0}):
            self.assertTrue(list(validator.iter_errors(value)))


class DeltaOracleTests(unittest.TestCase):
    setUp = RunTests.setUp
    entry = RunTests.entry
    run_step = RunTests.run_step

    def test_error_over_limit_capture_input(self):
        capture = o.edit_capture(o.load_capture(KIT, 't01-task'), 'error_over_limit')
        self.assertEqual(capture['call_facts']['echo_result']['error'],
                         {'code': -32000, 'message': 'x' * 1048577})
        results = [b for raw in capture['stream']
                   for b in json.loads(raw).get('message', {}).get('content', [])
                   if b.get('type') == 'tool_result']
        self.assertEqual(results[0]['content'], [{'type': 'text',
                         'text': "The tool's result was too large to return."}])
        self.assertTrue(results[0]['is_error'])

    def test_echoed_session_capture_input(self):
        capture = o.edit_capture(o.load_capture(KIT, 't01-task'), 'echoed_session')
        self.assertEqual(capture['lifetime'], [{'began_at': 0, 'reported_at': 2,
                         'response_credentials': ['synthetic-issued-session']}])
        calls = [b for raw in capture['stream']
                 for b in json.loads(raw).get('message', {}).get('content', [])
                 if b.get('type') == 'tool_use' and b['name'] == 'mcp__service__echo_result']
        self.assertEqual([b['input'] for b in calls], [{'token': 'synthetic-issued-session'}])

    def test_capture_delta_inputs(self):
        original = o.load_capture(KIT, 't01-task')
        edited = o.edit_capture(original, 'identical_rejected_first')
        blocks = [b for raw in edited['stream'] for b in json.loads(raw).get('message', {}).get('content', [])
                  if b.get('type') == 'tool_use']
        self.assertEqual(len(blocks), 2)
        self.assertEqual([(b['name'], b['input']) for b in blocks],
                         [('mcp__service__echo_result', {}), ('mcp__service__echo_result', {})])
        self.assertEqual(edited['unjournaled'], [blocks[0]['id']])
        results = [b for raw in edited['stream'] for b in json.loads(raw).get('message', {}).get('content', [])
                   if b.get('type') == 'tool_result']
        self.assertTrue(next(b for b in results if b['tool_use_id'] == blocks[0]['id'])['is_error'])
        self.assertFalse(next(b for b in results if b['tool_use_id'] == blocks[1]['id']).get('is_error', False))
        self.assertEqual(o.edit_capture(original, 'newer_version')['version'], '2.1.347 (Claude Code)')
        with_facts = dict(original, call_facts={'echo_result':{'subject_credential':True},
                                               'echo_error':{'synthetic_fact':True}})
        doubled = o.edit_capture(with_facts, 'double_upstream')
        kept = copy.deepcopy(doubled)
        kept['call_facts']['echo_result'].pop('upstream')
        before = copy.deepcopy(with_facts)
        before['call_facts']['echo_result'].pop('upstream', None)
        self.assertEqual(kept, before)
        self.assertEqual(doubled['call_facts']['echo_result']['upstream'],
                         [{'class':'answered', 'status':200}, {'class':'answered', 'status':200}])
        issued = o.edit_capture(original, 'lifetime_token')
        self.assertEqual(issued['lifetime'], [{'began_at':0, 'reported_at':2,
                         'response_credentials':['synthetic-issued-session']}])
        self.assertEqual(issued['call_facts']['echo_result'], {'started_at':1, 'result_at':1,
                         'result':{'content':[{'type':'text', 'text':'synthetic-issued-session'}]}})
        gateway = o.Gateway(self.tables, self.subject, o.served_list(self.listing, self.tables))
        gateway.lifetime = issued['lifetime']
        gateway.call({'name':'list', 'arguments':{}}, issued['call_facts']['echo_result'])
        self.assertEqual(gateway.results, [{'content':[{'type':'text', 'text':'************************'}]}])
        live_subject = json.loads((KIT / 'cases/case-238/subject.json').read_text())
        live_listing = json.loads((KIT / 'cases/case-238/listing.json').read_text())
        stored = o.live_trial(self.tables, live_subject, o.served_list(live_listing, self.tables),
                              'find-listing', issued)
        self.assertIsNotNone(stored['observation'])
        self.assertTrue(stored['transcript'])
        self.assertIn('************************', json.dumps(stored['transcript']))
        self.assertIn('synthetic-issued-session', '\n'.join(issued['stream']))
        self.assertNotIn('synthetic-issued-session', json.dumps(stored['transcript']))
        self.assertNotIn('call_facts', original)
        self.assertNotIn('unjournaled', original)

    def test_disclosures_at_stop(self):
        version = dict(path='/synthetic/claude', digest='0'*64, version='current-version')
        def live(seed=None, store=None, listing=True):
            return o.step(self.tables, 'grade', self.subject, None,
                self.listing if listing else None, seed=seed, store=store,
                cap='0', claude_code=version, judge=lambda part:(0, {}))
        empty = live(seed={'frozen':'current'})
        self.assertNotIn('claude_code_other', empty['record_steering']['disclosures'])
        seed = {'frozen':'current', 'pools':[dict(prompt='find-listing', condition='current',
            trials=[dict(repeat=1, tier='live', outcome='held', end='result', cost='0.1')])]}
        first = live(seed=seed)
        self.assertIn('claude_code_other', first['record_steering']['disclosures'])
        store = copy.deepcopy(first['store'])
        row = next(v for k,v in store.items() if k.endswith('/observation.json'))
        row['claude_code_version'] = version['version']
        self.assertNotIn('claude_code_other', live(store=store)['record_steering']['disclosures'])
        # A matching version does not hide another version in the same pool.
        other = copy.deepcopy(row)
        other.update(launch=2, index=1, claude_code_version='older-version')
        key = next(k for k in store if k.endswith('/1/observation.json'))
        store[key.replace('/1/', '/2/')] = other
        self.assertIn('claude_code_other', live(store=store)['record_steering']['disclosures'])
        row['tier'] = other['tier'] = 'scripted'
        self.assertNotIn('claude_code_other', live(store=store)['record_steering']['disclosures'])
        self.subject['steering']['live_safe'] = []
        unfrozen = live(listing=False)
        self.assertFalse(any('Every acceptable' in text for text in unfrozen['scorecard']))
        self.assertNotIn(self.tables['texts']['acceptable_not_forwarded'], unfrozen['scorecard'])

    def test_counts_claimed_tier_and_omit_empty_earlier(self):
        seed = {'frozen':'current', 'pools':[dict(prompt='find-listing', condition='current',
            trials=[dict(repeat=2, tier='live', outcome='held', end='result', cost='0.1'),
                    dict(repeat=1, tier='scripted', outcome='not_held', end='result', cost='0.1')])]}
        first = self.run_step(seed=seed, cap='0')
        pool = first['record_steering']['prompts'][0]['pool']
        self.assertEqual((pool['trials'], pool['counted'], pool['held'], pool['versions']), (1,1,0,[]))
        self.assertIn(json.dumps(first['record_steering']['prompts'][0],sort_keys=True,separators=(',', ':')),
                      first['scorecard'])
        live_seed = copy.deepcopy(seed)
        live_seed['pools'][0]['trials'] = live_seed['pools'][0]['trials'][:1]
        store = self.run_step(seed=live_seed, cap='0')['store']
        self.subject['steering']['prompts'][0]['text'] = 'A new synthetic request.'
        changed = self.run_step(store=store, cap='0')
        self.assertEqual(changed['record_steering']['prompts'][0]['earlier'], [])

    def test_isolation_token_boundary(self):
        LiveCaptureTests.setUp(self)
        capture = o.load_capture(KIT, 't01-task')
        self.assertTrue(o.session_proof(capture['control'], self.served))
        context = next(c['response']['response']['response'] for c in capture['control']
                       if c['request'] == 'get_context_usage')
        total = sum(t['tokens'] for t in context['mcpTools'])
        boundary = (95*total + 99)//100
        category = next(c for c in context['categories'] if c['id'] == 'mcp_tools')
        category['tokens'] = boundary
        self.assertTrue(o.session_proof(capture['control'], self.served))
        edited = o.edit_capture(capture, 'token_sum')
        edited_context = next(c['response']['response']['response'] for c in edited['control']
                              if c['request'] == 'get_context_usage')
        self.assertEqual(next(c['tokens'] for c in edited_context['categories'] if c['id']=='mcp_tools'), boundary-1)
        self.assertFalse(o.session_proof(edited['control'], self.served))
        context['categories'].append(copy.deepcopy(category))
        self.assertFalse(o.session_proof(capture['control'], self.served))
        context['categories'].pop()
        context['categories'].remove(category)
        self.assertFalse(o.session_proof(capture['control'], self.served))
        context['categories'].append(category)
        self.served['instructions'] = 'Synthetic instructions.'
        context['mcpInstructions'] = [{'serverName':'service', 'name':'other'}]
        self.assertTrue(o.session_proof(capture['control'], self.served))
        context['mcpInstructions'] = [{'serverName':'other', 'name':'service'}]
        self.assertFalse(o.session_proof(capture['control'], self.served))

    def test_relay_barrier_lifetime_and_bound(self):
        TrialTests.setUp(self)
        entry = TrialTests.entry(self)
        secret = 'synthetic-issued-credential'
        entry['messages'][0]['calls'][0]['arguments'] = {'synthetic':secret}
        for reported, fate in [(29, 'forwarded'), (30, 'forwarded'), (31, 'past_bound')]:
            facts = {'lifetime':[dict(began_at=0, reported_at=reported, response_credentials=[secret])],
                (0,0):dict(started_at=1, result_at=2,
                    result={'content':[{'type':'text','text':secret}]})}
            result = o.trial(self.tables,self.subject,self.served,self.script,entry,facts=facts)
            self.assertEqual(result['journal'][0]['outcome'], fate)
            expected = '*'*len(secret) if fate=='forwarded' else self.tables['texts']['past_bound']
            self.assertEqual(result['results'][0]['content'][0]['text'], expected)
            self.assertEqual(result['journal'][0]['arguments'], {'synthetic':'*'*len(secret)})
        # An exchange begun after the result cannot delay that result.
        facts['lifetime'][0].update(began_at=3, reported_at=100)
        result = o.trial(self.tables,self.subject,self.served,self.script,entry,facts=facts)
        self.assertEqual(result['journal'][0]['outcome'], 'forwarded')

    def test_store_masks_known_shapes(self):
        TrialTests.setUp(self)
        shapes = ['ghp_'+'a'*36, 'github_pat_'+'b'*22+'_'+'c'*59,
            'glpat-'+'d'*20, 'xoxb-'+'1'*10+'-'+'e'*10, 'AKIA'+'A'*16,
            'AIza'+'f'*35, 'sk_live_'+'g'*24, 'npm_'+'h'*36,
            '-----BEGIN RSA PRIVATE KEY-----', 'sk-ant-'+'i'*20]
        for secret in shapes:
            self.assertEqual(o.mask_stored({secret:[secret]}), {'*'*len(secret):['*'*len(secret)]})
            with self.subTest(shape=secret[:12]):
                entry = TrialTests.entry(self)
                entry['messages'][0]['calls'][0]['arguments'] = {'synthetic':secret}
                result = o.trial(self.tables,self.subject,self.served,self.script,entry,
                    facts={(0,0):{'result':{'content':[{'type':'text','text':secret}]}}})
                self.assertTrue(result['transcript'])
                self.assertTrue(result['journal'])
                for artifact in ('transcript', 'journal'):
                    self.assertNotIn(secret, json.dumps(result[artifact]))
                    self.assertIn('*'*len(secret), json.dumps(result[artifact]))

        token = 'ghp_' + 'a'*36
        self.assertEqual(o.mask_stored('z'+token), 'z'+token)
        self.assertEqual(o.mask_stored(token+'z'), token+'z')
        self.assertEqual(o.mask_stored('sk-ant-'+'a'*19), 'sk-ant-'+'a'*19)
        self.assertEqual(o.mask_stored('prefix-sk-ant-'+'a'*20), 'prefix-'+'*'*27)

    def test_delete_recovered_partial_and_resume(self):
        first = self.run_step(seed={'frozen':'current', 'crash':[
            dict(prompt='find-listing', after='transcript')]}, cap='0')
        store = first['store']
        key = next(k for k in store if k.endswith('/transcript.jsonl'))
        observation = store[key.replace('transcript.jsonl','observation.json')]
        self.assertTrue(observation['recovered'])
        self.assertIsNone(observation['transcript'])
        partial = [{'seq':0, 'channel':'stdout', 'raw':'partial synthetic line'}]
        store[key] = partial
        expected = hashlib.sha256(b'{"channel":"stdout","raw":"partial synthetic line","seq":0}\n').hexdigest()
        edit = [{'store':'delete_transcript','launch':1}]
        tombkey = key.replace('transcript.jsonl','transcript.deleted.json')
        class OrderedStore(dict):
            def __delitem__(self, path):
                if path == key:
                    if tombkey not in self:
                        raise AssertionError('transcript removed before tombstone publication')
                super().__delitem__(path)
        deleted = self.run_step('plan_only', store=OrderedStore(store), edits=edit)
        self.assertEqual(deleted['store'][tombkey], {'sha256':expected,'deleted':'2026-12-13T00:00:00Z'})
        self.assertNotIn(key, deleted['store'])
        resumed = copy.deepcopy(deleted['store'])
        resumed[key] = partial
        again = self.run_step('plan_only', store=resumed, edits=edit)
        self.assertNotIn(key, again['store'])
        self.assertEqual(again['store'][tombkey], deleted['store'][tombkey])
        absent = self.run_step('plan_only', store=again['store'], edits=edit)
        self.assertEqual(absent['store'], again['store'])
        raw = b'{"seq":0,"raw":"unfinished'
        store[key] = raw
        raw_deleted = self.run_step('plan_only', store=store, edits=edit)
        self.assertEqual(raw_deleted['store'][tombkey]['sha256'], hashlib.sha256(raw).hexdigest())
        del store[key.replace('transcript.jsonl','observation.json')]
        untouched = self.run_step('plan_only', store=store, edits=edit)
        self.assertEqual(untouched['store'][key], raw)
        self.assertNotIn(tombkey, untouched['store'])


if __name__ == '__main__':
    unittest.main()
