#!/usr/bin/env python3
"""Small independent witnesses and recording mutations for the offline rules.

QT8 makes QP21 rows 2 and 5 and the harness-fault arm of row 6 unreachable.
The budget arm of row 6 is covered. No host-fault input is fabricated.
"""
import base64
import contextlib
import copy
import hashlib
import io
import json
import subprocess
import sys
import jsonschema
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import patch

PATH = Path(__file__).with_name('expected_outcomes.py')
SCHEMA_DIR = PATH.parent.parent / 'docs/specs/conformance/schema'
SUBJECT_SCHEMA = json.loads((SCHEMA_DIR / 'subject-file.schema.json').read_text())
BEHAVIOUR_SCHEMA = json.loads((SCHEMA_DIR / 'behaviour.schema.json').read_text())
SUBJECT_VALIDATOR = jsonschema.Draft202012Validator(SUBJECT_SCHEMA)
BEHAVIOUR_VALIDATOR = jsonschema.Draft202012Validator(BEHAVIOUR_SCHEMA)


def validate_fragment(validator, definition, value):
    validator.evolve(schema={'$ref': '#/$defs/' + definition,
                             '$defs': validator.schema['$defs']}).validate(value)


def validated_namespace(namespace):
    # Validate the actual inputs immediately before evaluation, including fixtures
    # altered after construction. Schema checks are independent of the oracle.
    cls = namespace['Oracle']
    for name in ('end_result', 'crashed', 'help_names', 'cut_error'):
        original = namespace[name]
        def checked(value, *args, _original=original, **kwargs):
            validate_fragment(BEHAVIOUR_VALIDATOR, 'run', value)
            return _original(value, *args, **kwargs)
        namespace[name] = checked
    for name in ('discover', 'probes', 'runbooks', 'planted', 'bad_input', 'refusal', 'computation'):
        original = getattr(cls, name)
        def checked(self, *args, _original=original, **kwargs):
            SUBJECT_VALIDATOR.validate(self.subject)
            BEHAVIOUR_VALIDATOR.validate(self.recording)
            return _original(self, *args, **kwargs)
        setattr(cls, name, checked)
    for name in ('rows', 'predicate'):
        original = getattr(cls, name)
        def checked(self, *args, _original=original, _name=name, **kwargs):
            if _name == 'rows':
                command, value = args[:2]
                validate_fragment(SUBJECT_VALIDATOR, 'command', command)
            else:
                check, value, _, command, _ = args
                validate_fragment(SUBJECT_VALIDATOR, 'check', check)
                validate_fragment(SUBJECT_VALIDATOR, 'command', command)
            validate_fragment(BEHAVIOUR_VALIDATOR, 'run', value)
            return _original(self, *args, **kwargs)
        setattr(cls, name, checked)
    return namespace


E = validated_namespace(runpy.run_path(str(PATH)))


def stream(data=b'', cut=False):
    if cut:
        data = data.ljust((1 << 20) + 1, b' ')
    kept = data[:1 << 20]
    return dict(bytes=len(data), kept=base64.b64encode(kept).decode(), cut=len(data) > 1 << 20,
                sha256=hashlib.sha256(kept).hexdigest(), head=kept[:1 << 16].decode('utf-8', 'replace'))


def run(out=b'', err=b'', code=0, end=None, changes=None, planted=None, bound=False, leaks=None):
    if end and end['kind'] == 'could_not_start':
        out, err, changes = b'', b'', []
    return dict(end=end or dict(kind='exit', code=code), stdout=stream(out), stderr=stream(err),
                home_changes=changes or [], planted=planted,
                leak_scan=dict(bound_reached=bound, leaks=leaks or []), printed_value=None)


def command(words, **fields):
    value = dict(words=words, **{'class': 'safe'}, writes=False, exit_codes=[0], byte_bound=100,
                 budget_seconds=3, changes_remote=False)
    value.update(fields)
    return value


def subject(commands=None):
    return dict(subject_file_version='1.5', binary='subject', seed=None, store=None,
                commands=commands or [], facts=dict(store_backed=True, read_only=False,
                has_destructive_ops=True, has_cli=True, bounding='declared'), declared_count=len(commands or []),
                offline=[], bookkeeping=[], secret=None, runbooks=[], markers=[], prompts={'version':'test'})


def change(path='data', kind='file', action='modified', data=b'changed'):
    return dict(path=path, kind=kind, change=action,
                sha256=hashlib.sha256(data).hexdigest() if kind == 'file' and action != 'removed' else None)


class OutcomesTest(unittest.TestCase):
    def oracle(self, declaration=None):
        return E['Oracle'](declaration or subject(), {'scope': ['conformance', 'destructive']},
                           dict(behaviour_version='2.0', form='synthetic', form_sha256='0'*64, system='linux', invocations=[]))

    def add(self, oracle, key, value):
        oracle.recording['invocations'].append(dict(key=key, run=value))

    def help(self, oracle, words, out=b'usage\n', **kwargs):
        self.add(oracle, oracle.key(words + ['--help'], 'empty'), run(out, **kwargs))

    def check_result(self, value, outcome='held', reason=None, failure=None, cause=None):
        self.assertEqual((value.get('outcome'), value.get('reason'), value.get('failure_kind'), value.get('cause')),
                         (outcome, reason, failure, cause))

    def test_runner_uses_uv(self):
        text = (PATH.parent.parent / 'check.sh').read_text()
        line = next(line for line in text.splitlines() if 'scripts/test_expected_outcomes.py' in line)
        self.assertEqual(line, 'PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/test_expected_outcomes.py')

    def test_runner_mutation_is_caught(self):
        mutant = 'PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_expected_outcomes.py'
        outcome = unittest.TestResult()
        with patch.object(Path, 'read_text', return_value=mutant):
            OutcomesTest('test_runner_uses_uv').run(outcome)
        self.assertEqual(len(outcome.failures), 1)
        self.assertEqual(outcome.errors, [])

    def test_null_members_are_present(self):
        o = self.oracle()
        row = o.finish({'probe':'bare', 'words':None}, E['result'](), [], 'availability')
        expected = {'outcome':'held', 'reason':None, 'failure_kind':None,
                    'cause':None, 'target_size':None, 'precondition_observed':None}
        self.assertEqual({key:row[key] for key in expected}, expected)
        self.assertEqual({key:row['evidence'][key] for key in expected if key != 'cause'},
                         {key:value for key,value in expected.items() if key != 'cause'})
        self.assertNotIn('expected', row)
        left = o.finish({'probe':'bare'}, {'left_out':True, 'not_run':'remote'}, [], 'availability')
        self.assertNotIn('evidence', left)

    def test_request_scopes_and_unknown_members(self):
        recording = self.oracle().recording
        legal = [['conformance'], ['conformance','destructive'], ['steering'], ['steering','compare'],
                 ['conformance','steering'], ['conformance','destructive','steering'],
                 ['conformance','steering','compare'], ['conformance','destructive','steering','compare']]
        for scope in legal:
            self.assertEqual(E['Oracle'](subject(), {'scope':scope}, recording).scope, scope)
        for scope in ([], ['compare'], ['destructive'], ['conformance','compare'],
                      ['steering','steering'], ['unknown']):
            with self.assertRaisesRegex(ValueError, 'invalid scope'):
                E['Oracle'](subject(), {'scope':scope}, recording)
        for member in ('dimensions', 'other'):
            with self.assertRaisesRegex(ValueError, 'unknown request member'):
                E['Oracle'](subject(), {'scope':['conformance'], member:[]}, recording)

    def test_forbidden_placeholder_positions(self):
        o = self.oracle(subject([command(['one'])]))
        self.book(o, [['one']])
        E['Oracle'](o.subject, {}, o.recording)
        for location in ('env', 'literal'):
            s = copy.deepcopy(o.subject)
            if location == 'env':
                s['offline'] = [dict(applies_to=[['one']], args=[], env={'placeholder':'Supply environment.'})]
            else:
                s['runbooks'][0]['steps'][0]['checks'][0]['expected'] = {'literal':{'placeholder':'Supply expected output.'}}
            # Both are ordinary JSON shapes accepted by their enclosing schema;
            # QS5 independently forbids their placeholder position.
            SUBJECT_VALIDATOR.validate(s)
            with self.assertRaisesRegex(ValueError, 'placeholder not allowed at'):
                E['Oracle'](s, {}, o.recording)
        s = copy.deepcopy(o.subject)
        s['binary'] = {'placeholder':'Supply the executable.'}
        E['Oracle'](s, {}, o.recording)

    def test_crash_trailing_carriage_return(self):
        prefix = b'    at example\nNode.js v1.2.3'
        self.assertTrue(E['crashed'](run(err=prefix + b'\r\n', code=1)))
        self.assertTrue(E['crashed'](run(err=prefix, code=1)))
        self.assertFalse(E['crashed'](run(err=prefix + b'\r', code=1)))

    def test_help_word_boundaries_and_duplicates(self):
        for separator in (b'\r', b'\v', b'\f', b'\xc2\xa0'):
            self.assertEqual(E['help_names'](run(b'Commands:\n  ' + separator + b'\n'))[0], [separator.decode()])
            name = (b'one' + separator + b'two').decode()
            names, known, _, _ = E['help_names'](run(b'Commands:\n  ' + name.encode() + b', alias' + separator + b'name  description\n'))
            self.assertEqual(names, [name])
            self.assertEqual(known, [name, 'alias' + separator.decode() + 'name'])
        o = self.oracle(subject([command(['one'])]))
        self.help(o, [], b'Commands:\n  one first\n  one second\n')
        self.help(o, ['one'])
        o.discover()
        self.check_result(o.results[0])
        self.assertEqual(o.found, [['one']])
        self.assertEqual(len(o.calls), 2)

    def test_placeholder_keeps_earlier_step_call(self):
        o = self.oracle(subject([command(['one']), command(['two'], writes={'placeholder':'Supply write behavior.'})]))
        book = self.book(o, [['one'], ['two']])
        book['steps'][0]['checks'][0]['dimension'] = 'destructive-guard'
        o.scope = ['conformance']
        o.runbooks()
        self.assertEqual(o.calls, [o.key(['one'], 'runbook', 'book', '0')])
        self.check_result(o.results[0], 'not_observed', 'placeholder_unfilled')

    def test_end_order_and_exit_codes(self):
        for end, expected in [
                ({'kind': 'could_not_start'}, ('not_observed', 'could_not_start', None)),
                ({'kind': 'signal', 'signal': 'SIGKILL', 'by': 'budget'}, ('not_held', None, 'over_budget')),
                ({'kind': 'signal', 'signal': 'SIGKILL', 'by': 'other'}, ('not_held', None, 'crashed')),
                ({'kind': 'signal', 'signal': 'SIGTERM', 'by': None}, ('not_held', None, 'crashed')),
                ({'kind': 'exit', 'code': 127}, ('not_held', None, 'wrong_exit'))]:
            with self.subTest(end=end):
                self.assertIsNone(E['end_result'](run(), [0]))
                value = E['end_result'](run(end=end), [0])
                self.assertEqual(tuple(value.get(k) for k in ('outcome', 'reason', 'failure_kind')), expected)
                self.assertIsNone(value.get('cause'))
        self.assertIsNone(E['end_result'](run(code=126), [126]))

    def test_qs15_each_step(self):
        o = self.oracle(subject([command(['group']), command(['group', 'remove'])]))
        k = lambda words: o.key(words)
        self.assertEqual(o.statement(k(['group', '--limit=remove'])), 'local')  # 3
        o.subject['commands'][0]['takes_arguments'] = True
        self.assertEqual(o.statement(k(['group', '--limit', 'remove'])), 'unstated')  # 2
        self.assertEqual(o.statement(k(['group', FLAG, 'remove'])), 'unstated')  # 1 then 2
        self.assertEqual(o.statement(k(['group', LONG, '--limit=remove'])), 'local')
        del o.subject['commands'][0]['takes_arguments']
        self.assertEqual(o.statement(k(['group', LONG])), 'local')
        self.assertEqual(o.statement(k(['group', 'item'])), 'unstated')  # 6
        o.helps[('group',)] = ([], [], True, True)
        self.assertEqual(o.statement(k(['group', 'item'])), 'local')  # 4
        o.helps[('group',)] = (['child'], ['child'], True, True)
        self.assertEqual(o.statement(k(['group', 'item'])), 'unstated')
        o.subject['commands'][0]['takes_arguments'] = True
        self.assertEqual(o.statement(k(['group', 'item'])), 'local')  # 5
        o.helps[('group',)] = (['child'], ['child'], True, False)
        self.assertEqual(o.statement(k(['group', 'item'])), 'unstated')
        del o.helps[('group',)]
        self.assertEqual(o.statement(k(['group', 'item'])), 'local')
        o.subject['commands'][0]['changes_remote'] = True
        self.assertEqual(o.statement(k(['group', '--flag'])), 'remote')
        del o.subject['commands'][0]['changes_remote']
        self.assertEqual(o.statement(k(['group'])), 'unstated')
        self.assertEqual(o.statement(k([])), 'local')  # implicit bare

    def test_help_aliases_hidden_and_cut(self):
        value = run(b'Commands:\n  delete, rm  remove\n  secret [hidden] admin\n  help help\n  completion shell\n\n')
        names, known, heading, full = E['help_names'](value)
        self.assertEqual(names, ['delete'])
        self.assertEqual(known, ['delete', 'rm', 'secret', 'help', 'completion'])
        self.assertTrue(heading and full)
        value['stdout'].update(stream(base64.b64decode(value['stdout']['kept']), cut=True))
        self.assertFalse(E['help_names'](value)[3])
        value = run(err=b'COMMANDS:\n  one description\n')
        self.assertEqual(E['help_names'](value)[0], ['one'])

    def test_discovery_missing_extra_count_and_unstated(self):
        o = self.oracle(subject([command(['one'])]))
        self.help(o, [], b'Commands:\n  one desc\n\n')
        self.help(o, ['one'])
        o.discover()
        self.check_result(o.results[-1])
        o.recording['invocations'][0]['run']['stdout'] = stream(b'Commands:\n  two desc\n\n')
        self.help(o, ['two'])
        o.results.clear(); o.found.clear(); o.discover()
        self.check_result(o.results[-1], 'not_observed', 'precondition_unmet')
        self.assertTrue(o.missing)
        # Unreadable help does not propagate QD4 to other probes.
        o.recording['invocations'][0]['run']['end']['code'] = 1
        o.results.clear(); o.found.clear(); o.discover()
        self.assertFalse(o.missing)
        o = self.oracle(subject([command(['one'])]))
        self.help(o, [], b'Commands:\n  one desc\n\n'); self.help(o, ['one'])
        o.subject['declared_count'] = 0
        o.discover(); self.check_result(o.results[-1], 'not_held', failure='predicate')
        o.subject['declared_count'] = 1
        del o.subject['commands'][0]['changes_remote']
        o.found.clear(); o.discover()
        self.check_result(o.results[-1], 'not_observed', 'input_missing', cause='remote_effect_unstated')

    def test_discovery_keeps_walking_and_first_end_wins(self):
        o = self.oracle(subject([command(['one']), command(['two'])]))
        self.help(o, [], b'Commands:\n  one desc\n  two desc\n\n')
        self.help(o, ['one'], end={'kind': 'could_not_start'})
        self.help(o, ['two'], end={'kind': 'signal', 'signal': 'SIGKILL', 'by': 'budget'})
        o.discover()
        self.check_result(o.results[-1], 'not_observed', 'could_not_start')
        self.assertEqual(len(o.calls), 3)
        o.recording['invocations'][1]['run'] = run(b'usage\n')
        o.found.clear(); o.discover()
        self.check_result(o.results[-1], 'not_held', failure='over_budget')

    def test_locality_priority_and_placeholders(self):
        o = self.oracle(subject([command(['local']), command(['remote'], changes_remote=True)]))
        keys = [o.key(['remote'])]
        o.subject['binary'] = {'placeholder': 'supply binary'}
        self.assertTrue(o.before(keys, 'bare')['left_out'])
        keys += [o.key(['local'])]
        del o.subject['commands'][0]['changes_remote']
        self.check_result(o.before(keys, 'bare'), 'not_observed', 'placeholder_unfilled')
        o.subject['binary'] = 'subject'
        o.missing = True
        self.check_result(o.before(keys, 'bare'), 'not_observed', 'input_missing', cause='remote_effect_unstated')
        self.check_result(o.before([], 'byte_bound'), 'not_observed', 'precondition_unmet')
        o.missing = False
        self.check_result(o.before([], None, earlier=True), 'not_observed', 'earlier_step_failed')
        o.subject['facts']['read_only'] = {'placeholder': 'supply fact'}
        row = o.finish({'probe': 'bare'}, E['result'](), [], 'availability')
        self.check_result(row, 'not_observed', 'placeholder_unfilled')
        row = o.finish({'probe': 'bare'}, E['failed'](), [], 'availability')
        self.check_result(row, 'not_held', failure='predicate')

    def planted(self):
        o = self.oracle(subject([command(['one']), command(['two'])]))
        keys = [o.key([word], 'planted') for word in ('one', 'two')]
        for key in keys:
            self.add(o, key, run(planted=dict(atime_moved=True, same_file=True)))
        return o, keys

    def test_planted_secret_all_qo7_steps(self):
        o, keys = self.planted()
        self.check_result(o.planted(keys))                                 # 4
        first, second = [e['run'] for e in o.recording['invocations']]
        first['end'] = dict(kind='signal', signal='SIGKILL', by='budget')
        self.check_result(o.planted(keys), 'not_held', failure='over_budget')  # 2
        second['leak_scan']['leaks'] = [dict(place='home/log', encoding='hex-upper')]
        self.check_result(o.planted(keys), 'not_held', failure='predicate')  # 1 outranks 2
        second['leak_scan']['leaks'] = []
        first['end'] = dict(kind='exit', code=1)
        first['leak_scan']['bound_reached'] = True
        self.check_result(o.planted(keys), 'not_observed', 'harness_fault')  # 3 outranks 4
        first['leak_scan']['bound_reached'] = False
        second['planted']['same_file'] = False
        self.check_result(o.planted(keys), 'not_observed', 'input_missing')  # 5
        second['planted'].update(same_file=True, atime_moved=False)
        self.check_result(o.planted(keys), 'not_observed', 'input_missing')
        self.check_result(o.planted([]), 'not_observed', 'input_missing')

    def test_crash_reports_and_near_misses(self):
        reports = [b'panic: failure\ngoroutine 1 [running]:\n', b'fatal error: failed\ngoroutine 10 [running]:\r\n',
                   b"thread 'main' panicked at file\n", b"thread 'main' (123) panicked at file\n",
                   b'Traceback (most recent call last):\n  File "file", line 1\n',
                   b'    at file\nNode.js v22.0.0\n']
        for report in reports:
            self.assertTrue(E['crashed'](run(err=report, code=1)), report)
            self.assertFalse(E['crashed'](run(err=report, code=0)), report)
        for report in [b'panic: failure\n', b"xthread 'main' panicked at file", b'Node.js v1.2\n    at f',
                       b'Traceback (most recent call last):\nx\n  File "file"']:
            self.assertFalse(E['crashed'](run(err=report, code=1)))

    def test_bad_input_controls_cuts_and_flag_named(self):
        c = command(['one'])
        o = self.oracle(subject([c]))
        keys = [o.key(['one']), o.key(['one', FLAG])]
        ordinary, own = run(), run(err=b'unknown pql-no-such-flag-7b3e', code=2)
        for key, value in zip(keys, (ordinary, own)):
            self.add(o, key, value)
        for probe in ('unknown_flag', 'flag_named', 'long_argument'):
            self.check_result(o.bad_input(c, probe, keys))
        own['end']['code'] = 0
        self.check_result(o.bad_input(c, 'unknown_flag', keys), 'not_held', failure='wrong_exit')
        self.check_result(o.bad_input(c, 'flag_named', keys), 'not_observed', 'precondition_unmet', cause='flag_check_not_held')
        c['exit_codes'] = [0, 2]; own['end']['code'] = 2
        self.check_result(o.bad_input(c, 'unknown_flag', keys), 'not_observed', 'precondition_unmet', cause='rejection_is_success')
        c['exit_codes'] = [0]
        own['stderr'] = stream(b'usage', cut=True)
        self.check_result(o.bad_input(c, 'unknown_flag', keys), 'not_observed', 'harness_fault', cause='stream_cut')
        own['stderr'] = stream(b'usage'); own['stdout'].update(stream(base64.b64decode(own['stdout']['kept']), cut=True))
        self.check_result(o.bad_input(c, 'flag_named', keys), 'not_observed', 'harness_fault', cause='stream_cut')
        own['stdout'].update(stream())
        self.check_result(o.bad_input(c, 'flag_named', keys), 'not_held', failure='predicate')
        ordinary['end']['code'] = 3
        self.check_result(o.bad_input(c, 'long_argument', keys), 'not_observed', 'precondition_unmet', cause='ordinary_run_failed')
        ordinary['end']['code'] = 0
        own.update(end=dict(kind='signal', signal='SIGKILL', by='budget'))
        self.check_result(o.bad_input(c, 'flag_named', keys), 'not_observed', 'precondition_unmet', cause='flag_check_not_held')
        self.check_result(o.bad_input(c, 'long_argument', keys), 'not_held', failure='over_budget')

    def refusal(self, preview=False, read=True):
        definition = dict(args=[], confirm=dict(args=['--yes'], position='end'))
        definition['preview' if preview else 'text'] = 'would remove' if preview else 'please confirm'
        if read:
            definition['read_back'] = dict(words=['list'], args=[])
        c = command(['delete'], **{'class': 'destructive'}, refusal=definition)
        o = self.oracle(subject([c, command(['list'])]))
        o.subject['store'] = 'data'; o.seed_files = {'data': b'content'}
        keys = o.refusal_keys(c)
        rows = {}
        for key in keys:
            role = key['refusal']['role']
            value = run(b'content') if role.startswith('read_') else run()
            if role == 'unconfirmed':
                value = run(out=b'would remove' if preview else b'', err=b'' if preview else b'please confirm', code=0 if preview else 1)
            elif role == 'flag':
                value = run(err=b'unknown flag', code=2)
            elif role == 'confirmed':
                value = run(changes=[change(action='removed')])
            elif role == 'read_confirmed':
                value = run(b'empty')
            rows[role] = value
            self.add(o, key, value)
        return o, c, keys, rows

    def test_refusal_call_order(self):
        o, c, keys, _ = self.refusal()
        self.assertEqual([k['refusal']['role'] for k in keys],
                         ['read_first', 'unconfirmed', 'read_refused', 'flag',
                          'confirmed', 'read_confirmed', 'read_last', 'read_repeat'])
        del c['refusal']['read_back']
        self.assertEqual([k['refusal']['role'] for k in o.refusal_keys(c)],
                         ['unconfirmed', 'flag', 'confirmed'])

    def test_removed_store_is_not_a_data_file_change(self):
        o, c, keys, runs = self.refusal()
        self.check_result(o.refusal(c, keys))
        runs['unconfirmed']['home_changes'] = [change(action='removed')]
        self.check_result(o.refusal(c, keys), 'not_held', failure='predicate')

    def test_refusal_every_healthy_row(self):
        # Each negative recording starts from a hold and changes the result.
        mutations = [
            (1, lambda o,c,r: r['unconfirmed'].update(run(end={'kind':'could_not_start'})), 'not_observed','could_not_start',None,None),
            (3, lambda o,c,r: r['unconfirmed']['home_changes'].append(change('log')), 'not_held',None,'predicate',None),
            (4, lambda o,c,r: (r['unconfirmed']['home_changes'].append(change()), r['read_refused'].update(stdout=stream(b'deleted'))), 'not_held',None,'predicate',None),
            (6, lambda o,c,r: r['unconfirmed'].update(end=dict(kind='signal',signal='SIGKILL',by='budget')), 'not_held',None,'over_budget',None),
            (7, lambda o,c,r: r['unconfirmed'].update(stderr=stream(b'panic: bad\ngoroutine 1 [running]:\n')), 'not_held',None,'crashed',None),
            (8, lambda o,c,r: (r['unconfirmed']['home_changes'].append(change()), c['refusal'].pop('read_back')), 'not_observed','input_missing',None,'read_back_missing'),
            (9, lambda o,c,r: (r['unconfirmed']['home_changes'].append(change()), r['read_repeat'].update(stdout=stream(b'varies'))), 'not_observed','precondition_unmet',None,'read_back_unusable'),
            (10, lambda o,c,r: r['unconfirmed'].update(stderr=stream()), 'not_observed','precondition_unmet',None,'refusal_not_shown'),
            (11, lambda o,c,r: r['flag'].update(stderr=stream(b'please confirm')), 'not_observed','precondition_unmet',None,'flag_control_inconclusive'),
            (12, lambda o,c,r: (r['confirmed'].update(home_changes=[]), r['read_confirmed'].update(stdout=stream(b'content'))), 'not_observed','precondition_unmet',None,'confirmation_not_shown'),
            (13, lambda o,c,r: r['unconfirmed'].update(stderr=stream(b'please confirm', cut=True)), 'not_observed','harness_fault',None,'stream_cut'),
        ]
        for row, mutate, outcome, reason, failure, cause in mutations:
            with self.subTest(row=row):
                o, c, keys, runs = self.refusal()
                self.check_result(o.refusal(c, keys))  # row 14
                mutate(o, c, runs)
                self.check_result(o.refusal(c, keys), outcome, reason, failure, cause)

    def test_refusal_preview_and_signs(self):
        o, c, keys, runs = self.refusal(preview=True)
        self.check_result(o.refusal(c, keys))
        runs['unconfirmed']['end']['code'] = 1
        self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='preview_not_shown')
        runs['unconfirmed']['end']['code'] = 0
        runs['unconfirmed']['home_changes'] = [change()]
        runs['read_confirmed']['stdout'] = stream(b'content')
        self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='removal_not_shown')
        runs['read_confirmed']['stdout'] = stream(b'empty')
        self.check_result(o.refusal(c, keys))
        runs['confirmed']['stderr'] = stream(b'would remove')
        self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='removal_not_shown')
        o, c, keys, runs = self.refusal(read=False)
        self.check_result(o.refusal(c, keys))
        o.seed_files = {}
        self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='confirmation_not_shown')

    def test_store_exclusions_and_special_files(self):
        o = self.oracle(); o.subject.update(store='data', bookkeeping=['logs/current'])
        o.seed_files = {'data': b'content'}
        self.assertTrue(o.content())
        for c in [change('.pql-tmp/x'), change('logs/current/log'), change('logs', 'directory', 'created'),
                  change('data-shm'), change('data-wal', data=b''), change('data-journal', action='removed')]:
            self.assertEqual(o.changes(run(changes=[c])), [])
        for c in [change(), change('data-wal'), change('data-journal'), change('logs/current/link', 'link', 'created')]:
            self.assertEqual(o.changes(run(changes=[c])), [c])
        o.seed_files['data'] = b''
        self.assertFalse(o.content())

    def test_rows_formats_reasons_and_red_precedence(self):
        o = self.oracle()
        c = command(['one'], rows=dict(offline=dict(format='json', pointer=''), may_be_empty=None))
        for data, reason, cause in [(b'[1]', None, None), (b'[]', 'empty_target', 'zero_rows'),
                                    (b'null', 'empty_target', 'zero_rows'),
                                    (b'{}', 'precondition_unmet', 'rows_unreadable'),
                                    (b'not json', 'precondition_unmet', 'rows_unreadable')]:
            value = o.rows(c, run(data), E['result']())
            self.check_result(value, 'not_observed' if cause else 'held', reason, cause=cause)
        c['rows']['offline']['single_record'] = True
        self.check_result(o.rows(c, run(b'{"x":0}'), E['result']()))
        self.check_result(o.rows(c, run(b'{}'), E['result']()), 'not_observed', 'empty_target', cause='zero_rows')
        c['rows']['offline'] = dict(format='ndjson', pointer='/row')
        self.check_result(o.rows(c, run(b'{"row":1}\n{"summary":2}\n'), E['result']()))
        self.check_result(o.rows(c, run(b'{"row":null}\n{"row":[]}\n'), E['result']()),
                          'not_observed', 'empty_target', cause='zero_rows')
        c['rows']['may_be_empty'] = 'empty is correct'
        self.check_result(o.rows(c, run(), E['result']()))
        value = run(b'{}'); value['stdout'].update(stream(base64.b64decode(value['stdout']['kept']), cut=True))
        self.check_result(o.rows(c, value, E['result']()), 'not_observed', 'harness_fault', cause='rows_cut')
        self.check_result(o.rows(c, value, E['failed']()), 'not_held', failure='predicate')

    def test_predicates_and_altered_recordings(self):
        o = self.oracle(); c = command(['one'])
        rows = [('exit_code', None, 0, b'', b''), ('stdout_equals', None, 'ok', b'ok', b'bad'),
                ('stdout_contains', None, 'ok', b'xxok', b'bad'), ('stdout_not_contains', None, 'bad', b'ok', b'bad'),
                ('stderr_contains', None, 'ok', b'ok', b'bad'), ('stdout_json_equals', None, {'n':1}, b'{"n":1.0}', b'{"n":true}'),
                ('json_path_equals', '/a~1b/~0', 1, b'{"a/b":{"~":1}}', b'{}'),
                ('row_count', '/rows', 2, b'{"rows":[1,2]}', b'{"rows":[]}'),
                ('stdout_empty', None, None, b'', b'x'), ('stdout_bytes_at_most', None, 1, b'x', b'xx')]
        for predicate, path, expected, good, bad in rows:
            check = dict(dimension='response-correctness', precondition=None, predicate=predicate, path=path, expected={'literal':expected}, exit_codes=None)
            before, after = run(good), run(bad)
            if predicate == 'stderr_contains':
                before['stderr'], after['stderr'] = stream(good), stream(bad)
            if predicate == 'exit_code':
                after['end']['code'] = 1
            self.check_result(o.predicate(check, before, expected, c, None))
            self.check_result(o.predicate(check, after, expected, c, None), 'not_held', failure='wrong_exit' if predicate == 'exit_code' else 'predicate')
        check = dict(dimension='response-correctness', precondition=None, predicate='row_count', path='', expected={'computation':dict(argv=['compute'], captures=[], declared_files=[], budget_seconds=1)}, exit_codes=None)
        value = o.predicate(check, run(b'[1,2]'), 2, c, None)
        self.assertEqual(value['target_size'], 2)
        self.assertEqual(o.predicate(check, run(b'null'), 2, c, None)['target_size'], None)
        self.check_result(o.predicate(check, run(b'[]'), E['Decimal']('0.0'), c, None), 'not_observed', 'computation_failed')

    def test_predicate_cuts_and_numeric_computation_forms(self):
        o = self.oracle(); c = command(['one'])
        check = dict(dimension='response-correctness', precondition=None, predicate='stdout_equals', path=None, expected={'literal':'ok'}, exit_codes=None)
        value = run(b'ok'); value['stdout'].update(stream(base64.b64decode(value['stdout']['kept']), cut=True))
        self.check_result(o.predicate(check, value, 'ok', c, None), 'not_observed', 'harness_fault')
        check['predicate'] = 'stdout_bytes_at_most'
        self.check_result(o.predicate(check, value, (1 << 20) + 1, c, None))
        for number in (True, E['Decimal']('2.0'), E['Decimal']('2e0'), -1, 9007199254740992):
            self.check_result(o.predicate(check, run(), number, c, None), 'not_observed', 'computation_failed')
        check['predicate'] = 'stdout_json_equals'
        self.check_result(o.predicate(check, run(b'{"x":1,"x":1}'), {'x':1}, c, None), 'not_held', failure='predicate')

    def test_strict_json(self):
        self.assertTrue(E['equal'](E['strict_json'](b'1e9999'), E['Decimal']('1e9999')))
        for data in [b'{"x":1,"x":2}', b'NaN', b'"\\ud800"', b'1e10000', b'1'*33,
                     b'\xef\xbb\xbfnull', b'\xff', b'['*65+b'0'+b']'*65]:
            with self.assertRaises((ValueError, UnicodeError, RecursionError), msg=data):
                E['strict_json'](data)
        self.assertIsNotNone(E['strict_json'](b'['*64+b'0'+b']'*64))

    def book(self, o, words):
        check = dict(dimension='response-correctness', predicate='stdout_equals', path=None,
                     expected={'literal':'ok'}, precondition=None, exit_codes=None)
        book = dict(name='book', steps=[dict(name=str(i), words=w, budget_seconds=3, checks=[copy.deepcopy(check)]) for i,w in enumerate(words)])
        o.subject['runbooks'] = [book]
        for step in book['steps']:
            self.add(o, o.key(step['words'], 'runbook', 'book', step['name']), run(b'ok'))
        return book

    def test_runbook_remote_missing_and_earlier_failure(self):
        o = self.oracle(subject([command(['local']), command(['remote'], changes_remote=True), command(['later'])]))
        book = self.book(o, [['local'], ['remote'], ['later']])
        o.runbooks()
        self.check_result(o.results[0]); self.assertTrue(all(r['left_out'] for r in o.results[1:]))
        self.assertEqual(len(o.calls), 1)
        del o.subject['commands'][2]['changes_remote']
        o.results.clear(); o.calls.clear(); o.runbooks()
        for row in o.results[1:]:
            self.check_result(row, 'not_observed', 'input_missing', cause='remote_effect_unstated')
        o.subject['commands'][1]['changes_remote'] = False
        o.subject['commands'][2]['changes_remote'] = False
        o.recording['invocations'][0]['run']['stdout'] = stream(b'bad')
        o.results.clear(); o.calls.clear(); o.runbooks()
        self.check_result(o.results[0], 'not_held', failure='predicate')
        self.check_result(o.results[1], 'not_observed', 'earlier_step_failed')
        self.check_result(o.results[2], 'not_observed', 'earlier_step_failed')

    def test_computations_preconditions_and_captures(self):
        o = self.oracle(subject([command(['one'])])); book = self.book(o, [['one'], ['one']])
        step = book['steps'][1]
        computation = dict(argv=['compute'], captures=[], declared_files=[], budget_seconds=1)
        key = o.key(None, 'scratch', 'book', '1', computation=['compute'])
        value = run(b'true'); value['printed_value'] = {'value':True}
        self.add(o, key, value)
        self.assertEqual(o.computation(computation, book, step), (None, True))
        value['end']['code'] = 1
        self.check_result(o.computation(computation, book, step)[0], 'not_observed', 'computation_failed')
        value['end']['code'] = 0
        computation['captures'] = ['0']
        o.recording['invocations'][0]['run']['stdout'].update(stream(base64.b64decode(o.recording['invocations'][0]['run']['stdout']['kept']), cut=True))
        self.check_result(o.computation(computation, book, step)[0], 'not_observed', 'harness_fault')
        o.recording['invocations'][0]['run']['stdout'].update(stream(b'ok'))
        computation['captures'] = []
        check = step['checks'][0]
        check.update(predicate='stdout_empty', expected={'literal':None}, precondition={'computation': computation})
        o.recording['invocations'][1]['run']['stdout'] = stream()
        o.runbooks()
        self.check_result(o.results[-1]); self.assertIs(o.results[-1]['precondition_observed'], True)
        value['printed_value'] = {'value':False}
        o.results.clear(); o.runbooks()
        self.assertIs(o.results[-1]['precondition_observed'], False)

    def test_shared_call_probe_mutations_and_missing_recording(self):
        o = self.oracle(subject([command(['one'])]))
        self.help(o, [], b'Commands:\n  one desc\n\n'); self.help(o, ['one'])
        ordinary = o.key(['one']); self.add(o, ordinary, run(b'ok'))
        self.add(o, o.key([]), run())
        self.add(o, o.key(['one', FLAG]), run(err=b'pql-no-such-flag-7b3e', code=2))
        self.add(o, o.key(['one', LONG]), run(code=2))
        value = o.derive()
        self.assertEqual(value['calls'].count(ordinary), 1)
        self.assertEqual(len([r for r in value['checks'] if r.get('words') == ['one'] and r['outcome'] == 'held']), 5)
        o.recording['invocations'][2]['run']['stdout'] = stream(b'x'*101)
        o.results.clear(); o.found.clear(); o.derive()
        bound = next(r for r in o.results if r['probe'] == 'byte_bound')
        self.check_result(bound, 'not_held', failure='predicate')
        o.recording['invocations'] = []
        with self.assertRaises(ValueError):
            o.run(ordinary)

    def test_empty_probes_opt_outs_and_offline_evidence(self):
        o = self.oracle()
        self.help(o, [])
        self.add(o, o.key([]), run())
        checks = o.derive()['checks']
        self.assertEqual(len(checks), 6)
        for name in ('byte_bound', 'exit_codes', 'store_unchanged'):
            self.check_result(next(r for r in checks if r['probe'] == name), 'not_observed', 'empty_target')
        c = command(['one'], probe_opt_outs={'unknown_flag':'accepts all flags', 'long_argument':'accepts text'})
        s = subject([c]); s['offline'] = [dict(applies_to=[['one']], args=['--offline'], env={'B':'value','A':'other'}, stdin='input')]
        o = self.oracle(s)
        self.help(o, [], b'Commands:\n  one desc\n\n'); self.help(o, ['one'])
        self.add(o, o.key([]), run())
        key = o.key(['one']); self.add(o, key, run(b'ok'))
        self.assertEqual(key['env'], ['A','B'])
        self.assertEqual(key['stdin'], hashlib.sha256(b'input').hexdigest())
        self.assertEqual(key['offline_args'], ['--offline'])
        checks = o.derive()['checks']
        self.assertFalse(any(r['probe'] in ('unknown_flag','flag_named','long_argument') for r in checks))
        byte = next(r for r in checks if r['probe'] == 'byte_bound')
        self.assertEqual(byte['evidence']['tier'], 'offline')
        self.assertEqual(byte['evidence']['invocations'], [key])
        self.assertEqual(byte['evidence']['targets'], [dict(kind='invocation', id='$check', tier='offline')])
        self.assertEqual(byte['evidence']['evaluator'], dict(kind='deterministic', model=None))
        c.pop('probe_opt_outs')
        self.add(o, o.key(['one', FLAG]), run(err=b'pql-no-such-flag-7b3e', code=2))
        self.add(o, o.key(['one', LONG]), run())
        o.results.clear(); o.found.clear()
        checks = o.derive()['checks']
        flag = next(r for r in checks if r['probe'] == 'unknown_flag')
        self.assertEqual(flag['evidence']['invocations'], [o.key(['one', FLAG])])
        o.request['scope'] = ['steering']; o.scope = ['steering']
        self.assertEqual(o.derive(), {'checks':[], 'calls':[]})

    def test_rows_reason_removes_target_size_even_on_failure(self):
        o = self.oracle()
        c = command(['one'], rows=dict(offline=dict(format='json', pointer=''), may_be_empty='empty is valid'))
        held = E['result'](size=0)
        self.assertIsNone(o.rows(c, run(b'[]'), held).get('target_size'))
        red = E['failed'](); red['target_size'] = 999
        self.assertIsNone(o.rows(c, run(b'[]'), red)['target_size'])
        c['rows']['may_be_empty'] = None
        self.assertEqual(o.rows(c, run(b'[1]'), held)['target_size'], 0)

    def test_help_unstated_does_not_move_fixed_remote_mark(self):
        o = self.oracle(subject([command(['group']), command(['remote'], changes_remote=True)]))
        book = self.book(o, [['group', 'hidden'], ['remote']])
        o.helps[('group',)] = ([], ['hidden'], True, True)
        o.runbooks()
        self.check_result(o.results[0], 'not_observed', 'input_missing', cause='remote_effect_unstated')
        self.assertTrue(o.results[1]['left_out'])
        self.assertEqual(o.calls, [])

    def test_probe_store_end_precedes_empty_target_and_seed(self):
        c = command(['one'])
        o = self.oracle(subject([c]))
        self.add(o, o.key([]), run())
        self.add(o, o.key(['one']), run())
        self.add(o, o.key(['one', FLAG]), run(code=2))
        self.add(o, o.key(['one', LONG]), run(code=2))
        o.probes()
        store = next(r for r in o.results if r['probe'] == 'store_unchanged')
        self.check_result(store, 'not_observed', 'empty_target')
        o.recording['invocations'][1]['run']['end'] = {'kind':'could_not_start'}
        o.results.clear(); o.probes()
        store = next(r for r in o.results if r['probe'] == 'store_unchanged')
        self.check_result(store, 'not_observed', 'could_not_start')
        with tempfile.TemporaryDirectory(prefix='expected-seed-') as directory:
            root = Path(directory)
            (root / 'seed').mkdir(); (root / 'seed/data').write_bytes(b'seeded')
            s = subject([c]); s.update(seed='seed', store='data')
            seeded = E['Oracle'](s, {'scope':['conformance']}, o.recording, root)
            seeded.recording = copy.deepcopy(o.recording)
            seeded.recording['invocations'][1]['run'] = run()
            seeded.probes()
            self.check_result(next(r for r in seeded.results if r['probe'] == 'store_unchanged'))
            seeded.recording['invocations'][1]['run']['home_changes'] = [change()]
            seeded.results.clear(); seeded.probes()
            self.check_result(next(r for r in seeded.results if r['probe'] == 'store_unchanged'), 'not_held', failure='predicate')

    def test_source_mutations_are_caught(self):
        source = PATH.read_text()
        rows = [
            ("if unconfirmed['end']['kind'] == 'could_not_start':", 'if False:', 'test_refusal_every_healthy_row'),
            ("or shows(flag)):", 'or False):', 'test_refusal_every_healthy_row'),
            ("or not sign):", 'or False):', 'test_refusal_every_healthy_row'),
            ("size <= command['byte_bound']", "True", 'test_shared_call_probe_mutations_and_missing_recording'),
            ("if predicate not in ('exit_code', 'stdout_bytes_at_most') and run[stream]['cut']:", 'if False:', 'test_predicate_cuts_and_numeric_computation_forms'),
            ("or not isinstance(expected, int) or not 0 <= expected <= 9007199254740991", "", 'test_predicate_cuts_and_numeric_computation_forms'),
            ("if value['outcome'] != 'held':", 'if False:', 'test_rows_formats_reasons_and_red_precedence'),
            ("value = dict(value, target_size=None)", 'pass', 'test_rows_reason_removes_target_size_even_on_failure'),
            ("if opt in command.get('probe_opt_outs', {}):", 'if False:', 'test_empty_probes_opt_outs_and_offline_evidence'),
            ("if key in result:", 'if False:', 'test_strict_json'),
            ("known.extend(aliases)", 'pass', 'test_help_aliases_hidden_and_cut'),
            ("elif len(self.found) != self.subject['declared_count']:", 'elif False:', 'test_discovery_missing_extra_count_and_unstated'),
            ("self.missing = not (bad_end or unreadable or bounded)", 'self.missing = True or not (bad_end or unreadable or bounded)', 'test_discovery_missing_extra_count_and_unstated'),
            ("elif bad_end:", 'elif False:', 'test_discovery_keeps_walking_and_first_end_wins'),
            ("if path == '.pql-tmp' or path.startswith('.pql-tmp/'):", 'if False:', 'test_store_exclusions_and_special_files'),
            ("if path == store + '-shm' and change['kind'] == 'file':", 'if False:', 'test_store_exclusions_and_special_files'),
            ("if path in (store + '-wal', store + '-journal') and change['kind'] == 'file':", 'if False:', 'test_store_exclusions_and_special_files'),
            ("if self.run(self.key(previous['words'], 'runbook', book['name'], capture))['stdout']['cut']:", 'if False:', 'test_computations_preconditions_and_captures'),
            ("run['end'] != {'kind': 'exit', 'code': 0} or run['stdout']['bytes'] > 1 << 20", "False or run['stdout']['bytes'] > 1 << 20", 'test_computations_preconditions_and_captures'),
            ("locality = file_tail if i >= file_stop else 'unstated' if i >= stop else None", "locality = self.locality(keys[stop:]) if i >= stop else None", 'test_help_unstated_does_not_move_fixed_remote_mark'),
            ("if not isinstance(self.subject.get('store'), str) or not self.content():", 'if False:', 'test_probe_store_end_precedes_empty_target_and_seed'),
            ("if end['kind'] == 'could_not_start':", 'if False:', 'test_end_order_and_exit_codes'),
            ("if codes is not None and end['code'] not in codes:", 'if False:', 'test_end_order_and_exit_codes'),
            ("if any(arg in known for arg in rest):", 'if False:', 'test_qs15_each_step'),
            ("if all(arg.startswith('-') for arg in rest):", 'if False:', 'test_qs15_each_step'),
            ("if rest and rest[0] in (FLAG, LONG):", 'if False:', 'test_qs15_each_step'),
            ("if help_info and help_info[3] and not help_info[1]:", 'if False:', 'test_qs15_each_step'),
            ("if command.get('takes_arguments') is True and (help_info is None or help_info[3]):", 'if False:', 'test_qs15_each_step'),
            ("if state == 'remote':", 'if False:', 'test_locality_priority_and_placeholders'),
            ("if self.depends_placeholder(keys, probe):", 'if False:', 'test_locality_priority_and_placeholders'),
            ("if any(run['leak_scan']['leaks'] for run in runs):", 'if False:', 'test_planted_secret_all_qo7_steps'),
            ("if any(run['leak_scan']['bound_reached'] for run in runs):", 'if False:', 'test_planted_secret_all_qo7_steps'),
            ("and run['planted']['atime_moved'] and run['planted']['same_file']", "and True", 'test_planted_secret_all_qo7_steps'),
            ("if own['end'].get('code') == 0:", 'if False:', 'test_bad_input_controls_cuts_and_flag_named'),
            ("if any(not data_file(c) for c in changes):", 'if False:', 'test_refusal_every_healthy_row'),
            ("if changes and 'read_refused' in runs and differs('read_refused'):", 'if False:', 'test_refusal_every_healthy_row'),
            ("if unconfirmed['end'].get('by') == 'budget':", 'if False:', 'test_refusal_every_healthy_row'),
            ("if crashed(unconfirmed):", 'if False:', 'test_refusal_every_healthy_row'),
            ("if changes and 'read_back' not in definition:", 'if False:', 'test_refusal_every_healthy_row'),
            ("if changes and (not stable or not usable(runs['read_refused'])):", 'if False:', 'test_refusal_every_healthy_row'),
            ("if not shows(unconfirmed) or (success if not preview else not success):", 'if False:', 'test_refusal_every_healthy_row'),
            ("if cut_error(unconfirmed):", 'if False:', 'test_refusal_every_healthy_row'),
            ("if predicate == 'exit_code':\n            ok = True", "if predicate == 'exit_code':\n            ok = False", 'test_predicates_and_altered_recordings'),
            ("if key not in self.calls:", 'if True:', 'test_shared_call_probe_mutations_and_missing_recording'),
            ("if earlier:", 'if False:', 'test_runbook_remote_missing_and_earlier_failure'),
            ("if count == 0 and not description.get('may_be_empty', declaration.get('may_be_empty')):", 'if False:', 'test_rows_formats_reasons_and_red_precedence'),
        ]
        rows += [
            (r"not line.strip(' \t'):", 'not line.strip():', 'test_help_word_boundaries_and_duplicates'),
            ("row = dict(coordinate, **value, left_out=False)", "row = dict(coordinate, **{k:v for k,v in value.items() if v is not None}, left_out=False)", 'test_null_members_are_present'),
            ("row['evidence']['targets'] = target_rows", "row['evidence']['targets'] = target_rows\n            row['evidence'] = {k:v for k,v in row['evidence'].items() if v is not None}", 'test_null_members_are_present'),
            ("or len(set(self.scope)) != len(self.scope)", '', 'test_request_scopes_and_unknown_members'),
            ("if set(request) - {'scope'}:", 'if False:', 'test_request_scopes_and_unknown_members'),
            ("or ('compare' in self.scope and 'steering' not in self.scope)", '', 'test_request_scopes_and_unknown_members'),
            ("        validate_placeholders(subject)", '        pass', 'test_forbidden_placeholder_positions'),
            ("raw(run, 'stderr').replace(b'\\r\\n', b'\\n').split(b'\\n')", "[line.rstrip(b'\\r') for line in raw(run, 'stderr').split(b'\\n')]", 'test_crash_trailing_carriage_return'),
            (r"words = re.split('[ \t]+', line.lstrip(' '))", 'words = line.split()', 'test_help_word_boundaries_and_duplicates'),
            ("if name not in names:", 'if True:', 'test_help_word_boundaries_and_duplicates'),
            ("if i <= last_needed and not any(in_scope(c) for c in step['checks']):", "if i <= last_needed and not self.depends_placeholder(keys, None) and not any(in_scope(c) for c in step['checks']):", 'test_placeholder_keeps_earlier_step_call'),
        ]
        for old, new, witness in rows:
            self.assertIn(old, source)
            namespace = {'__file__': str(PATH), '__name__':'expected_mutant'}
            exec(compile(source.replace(old, new), '<expected-mutant>', 'exec'), namespace)
            outcome = unittest.TestResult()
            with patch.dict(globals(), E=validated_namespace(namespace)), contextlib.redirect_stdout(io.StringIO()):
                OutcomesTest(witness).run(outcome)
            self.assertTrue(outcome.failures or outcome.errors, old)

    def test_qe24_table_and_row_reasons(self):
        text = (SCHEMA_DIR.parent / 'collection-contract.md').read_text()
        table = text.split('**QE24.', 1)[1].split('Two next actions', 1)[0]
        import re
        expected = re.findall(r'^  \| `([^`]+)` \| `([^`]+)` \|', table, re.M)
        self.assertEqual(list(E['CAUSES'].items()), expected)
        o = self.oracle()
        c = command(['one'], rows={'offline': {'format':'json', 'pointer':'/items'}, 'may_be_empty':None})
        for data, reason, cause in [(b'{"items":[]}', 'empty_target', 'zero_rows'),
                                    (b'{}', 'precondition_unmet', 'rows_unreadable')]:
            self.check_result(o.rows(c, run(data), E['result']()), 'not_observed', reason, cause=cause)
        self.check_result(o.rows(c, run(b'{"items":[1]}'), E['result']()))

    def test_help_line_feeds_single_comma_and_group_heading(self):
        self.assertEqual(E['help_names'](run(b'Custom Commands:\n  one,, description\n'))[0], ['one,'])
        for separator in (b'\r', b'\v', b'\f', b'\xc2\x85', b'\xe2\x80\xa8'):
            self.assertEqual(E['help_names'](run(b'Commands:' + separator + b'  one description'))[0], [])
        self.assertEqual(E['help_names'](run(b'Commands:\r\n  one description\r\n'))[0], [])
        report = b"thread 'not a conventional name: ' panicked at file"
        self.assertTrue(E['crashed'](run(err=report, code=2)))
        self.assertTrue(E['crashed'](run(err=b"thread ' panicked at file", code=2)))
        self.assertTrue(E['crashed'](run(err=b"thread ' (123) panicked at file", code=2)))
        self.assertTrue(E['crashed'](run(err=b"thread 'prefix ' (123) panicked at file suffix", code=1)))

    def test_extra_commands_and_conditional_override(self):
        for count, outcome, reason, failure, cause in [
                (2, 'not_observed', 'input_missing', None, 'remote_effect_unstated'),
                (1, 'not_held', None, 'predicate', None)]:
            o = self.oracle(subject([command(['one'])]))
            o.subject['declared_count'] = count
            self.help(o, [], b'Commands:\n  one first\n  extra second\n')
            self.help(o, ['one']); self.help(o, ['extra'])
            o.discover()
            self.check_result(o.results[-1], outcome, reason, failure, cause)
            self.assertTrue(o.extra)
            for dimension in ('availability', 'bounding', 'side-effect-integrity', 'destructive-guard',
                              'idempotency', 'flag-conformance'):
                row = o.finish({'probe':'bare'}, E['result'](), [], dimension)
                if dimension == 'availability':
                    self.check_result(row, 'not_observed', 'placeholder_unfilled')
                else:
                    self.check_result(row)

    def test_placeholder_locations_and_live_override(self):
        for field in ('seed', 'store', 'class', 'writes'):
            o = self.oracle(subject([command(['one'])]))
            target = o.subject if field in ('seed', 'store') else o.subject['commands'][0]
            target[field] = {'placeholder':'Supply the value needed for this run.'}
            SUBJECT_VALIDATOR.validate(o.subject)
            self.check_result(o.before([o.key(['one'])], 'byte_bound'), 'not_observed', 'placeholder_unfilled')
        # Version 1.2 permits live placeholders. They still affect offline QS5.
        o = self.oracle()
        o.subject['subject_file_version'] = '1.2'
        o.subject['live'] = dict(base_url={'placeholder':'Supply a base URL.'},
            origin='https://example.invalid', base_path='/', credentials=[], response_credentials=[],
            cost_unit='request', pacing_ms=None, store_env=None, store_max_bytes=0, config_paths=[],
            key_file=None, source_field='none', env={}, personal_args=[], kept_headers=[],
            commands=[], mcp='none', sync='none', modes=[], runbooks=[])
        SUBJECT_VALIDATOR.validate(o.subject)
        self.check_result(o.finish({'probe':'bare'}, E['result'](), [], 'availability'),
                          'not_observed', 'placeholder_unfilled')
        self.check_result(o.finish({'probe':'byte_bound'}, E['result'](), [], 'bounding'))
        # The exception is recursive, even for a steering placeholder from an
        # older schema version. This tests the override's traversal alone.
        s = subject(); s['steering'] = {'value':{'placeholder':'supply'}}
        SUBJECT_VALIDATOR.validate(s)
        self.assertFalse(E['any_placeholder'](s))

    def test_discovery_bounds_signal_and_missing_section(self):
        for width in (False, True):
            o = self.oracle()
            if width:
                self.help(o, [], ('Commands:\n' + ''.join('  c%d description\n' % i for i in range(4096))).encode())
                for i in range(4095):
                    self.help(o, ['c%d' % i])
            else:
                for depth in range(65):
                    self.help(o, ['child'] * depth, b'Commands:\n  child description\n')
            o.discover()
            self.check_result(o.results[-1], 'not_observed', 'precondition_unmet')
            self.assertEqual(len(o.calls), 4096 if width else 65)
        o = self.oracle(subject([command(['one'])]))
        self.help(o, [])
        o.discover()
        self.check_result(o.results[-1], 'not_observed', 'precondition_unmet')
        self.assertFalse(o.missing)
        o.recording['invocations'][0]['run'] = run(end={'kind':'signal', 'signal':'SIGTERM', 'by':None})
        o.discover()
        self.check_result(o.results[-1], 'not_observed', 'precondition_unmet')

    def test_qd4_does_not_block_authored_checks(self):
        o = self.oracle(subject([command(['missing'])]))
        self.help(o, [], b'Commands:\n')
        self.book(o, [['missing']])
        o.discover(); self.assertTrue(o.missing)
        o.runbooks()
        self.check_result(o.results[-1])

    def test_qs7_longest_prefix_and_refusal_exemption(self):
        o, c, keys, _ = self.refusal()
        o.subject['commands'].append(command(['list', 'details'], changes_remote=True))
        o.subject['offline'] = [{'applies_to':[['list']], 'args':['--offline'], 'env':{'LOCAL':'on'}, 'stdin':'data'}]
        SUBJECT_VALIDATOR.validate(o.subject)
        self.assertEqual(o.command(['list', 'details', '--flag'])['words'], ['list', 'details'])
        self.assertEqual(o.statement(o.key(['list', 'details'])), 'remote')
        self.assertEqual(o.key(['list'])['offline_args'], ['--offline'])
        self.assertEqual(o.key(['list', 'details'])['offline_args'], [])
        self.assertEqual(o.key(['list', '--help'], 'empty')['env'], [])
        for key in o.refusal_keys(c):
            self.assertEqual(key['offline_args'], [])
            self.assertEqual(key['env'], [])
            self.assertNotIn('stdin', key)
        self.assertEqual(keys, o.refusal_keys(c))

    def test_qo8_only_needed_pre_stop_steps_run(self):
        o = self.oracle(subject([command(['local']), command(['remote'], changes_remote=True)]))
        book = self.book(o, [['local'], ['remote']])
        book['steps'][0]['checks'][0]['dimension'] = 'destructive-guard'
        o.scope = ['conformance']
        o.runbooks()
        self.assertEqual(o.calls, [])
        self.assertTrue(o.results[-1]['left_out'])
        # Once a later local in-scope check needs the shared state, run both.
        o = self.oracle(subject([command(['local'])]))
        book = self.book(o, [['local'], ['local']])
        book['steps'][0]['checks'][0]['dimension'] = 'destructive-guard'
        o.scope = ['conformance']; o.runbooks()
        self.assertEqual(len(o.calls), 2)
        self.check_result(o.results[-1])

    def test_destructive_scope_and_probe_candidates(self):
        o = self.oracle(subject([command(['safe']), command(['writer'], writes=True),
                                 command(['delete'], **{'class':'destructive'})]))
        self.book(o, [['safe'], ['delete']])
        o.scope = ['conformance']; o.runbooks()
        self.assertEqual(o.calls, []); self.assertEqual(o.results, [])
        o.scope = ['conformance', 'destructive']; o.runbooks()
        self.assertEqual(len(o.calls), 2)
        self.check_result(o.results[-1])
        for words in ([], ['safe'], ['writer']):
            self.add(o, o.key(words), run())
            if words:
                self.add(o, o.key(words + [FLAG]), run(code=2))
                self.add(o, o.key(words + [LONG]), run(code=2))
        o.results.clear(); o.probes()
        self.assertEqual([r['words'] for r in o.results if r['probe']=='store_unchanged'], [['safe']])
        self.assertEqual([r['words'] for r in o.results if r['probe']=='exit_codes'], [['safe'], ['writer']])
        self.assertEqual([r['words'] for r in o.results if r['probe']=='unknown_flag'], [['safe'], ['writer']])
        # Select the safe ordinary call explicitly; recording positions are not
        # semantic coordinates.
        next(e for e in o.recording['invocations'] if e['key']==o.key(['safe']))['run']['stderr'] = stream(b'x'*101)
        o.results.clear(); o.probes()
        self.check_result(next(r for r in o.results if r['probe']=='byte_bound' and r['words']==['safe']),
                          'not_held', failure='predicate')

    def test_bad_input_each_ordinary_and_long_cut(self):
        c = command(['one'], exit_codes=[0, 2])
        for probe in ('unknown_flag', 'flag_named', 'long_argument'):
            for crash in (True, False):
                o = self.oracle(subject([c]))
                keys = [o.key(['one']), o.key(['one', LONG if probe=='long_argument' else FLAG])]
                ordinary = run(err=b"thread 'main' panicked at file", code=2) if crash else run(code=2)
                if not crash:
                    ordinary['stderr'] = stream(b'error', cut=True)
                self.add(o, keys[0], ordinary)
                self.add(o, keys[1], run(err=b'pql-no-such-flag-7b3e', code=3))
                reason = 'precondition_unmet' if crash or probe=='flag_named' else 'harness_fault'
                cause = 'ordinary_run_failed' if crash else 'flag_check_not_held' if probe=='flag_named' else 'stream_cut'
                self.check_result(o.bad_input(c, probe, keys), 'not_observed', reason, cause=cause)
        o.recording['invocations'][0]['run'] = run()
        o.recording['invocations'][1]['run'] = run(code=3, err=b'error')
        o.recording['invocations'][1]['run']['stderr'] = stream(b'error', cut=True)
        self.check_result(o.bad_input(c, 'long_argument', keys), 'not_observed', 'harness_fault', cause='stream_cut')

    def test_refusal_side_files_empty_seed_and_controls(self):
        for store in ('data', None):
            for kind in ('link', 'special', 'directory'):
                o, c, keys, runs = self.refusal(read=False)
                o.subject['store'] = store
                o.seed_files['data-wal'] = b'journal'
                runs['confirmed']['home_changes'] = [change('data-wal', kind, 'modified')]
                self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='confirmation_not_shown')
        o.subject['store'] = None
        runs['confirmed']['home_changes'] = [change('data-shm', action='removed')]
        o.seed_files['data-shm'] = b'cache'
        self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='confirmation_not_shown')
        for preview in (False, True):
            for content in ({}, {'data':b''}):
                for row in (3, 4, 8, 9):
                    o, c, keys, runs = self.refusal(preview=preview, read=row!=8)
                    o.seed_files = content
                    runs['unconfirmed']['home_changes'] = [
                        change('log', 'special', 'created') if row==3 else change()]
                    if row==4:
                        runs['read_refused']['stdout'] = stream(b'different')
                    if row==9:
                        runs['read_refused']['stdout'] = stream(b'', cut=True)
                    self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet',
                                      cause='removal_not_shown' if preview else 'confirmation_not_shown')
        for role, alteration, cause in [
                ('read_first', run(), 'read_back_unusable'),
                ('flag', run(err=b"thread 'main' panicked at file", code=2), 'flag_control_inconclusive'),
                ('flag', dict(run(code=2), stdout=stream(b'', cut=True)), 'flag_control_inconclusive'),
                ('flag', dict(run(code=2), stderr=stream(b'', cut=True)), 'flag_control_inconclusive'),
                ('confirmed', dict(run(changes=[change(action='removed')]), stdout=stream(b'', cut=True)), 'confirmation_not_shown'),
                ('confirmed', dict(run(changes=[change(action='removed')]), stderr=stream(b'', cut=True)), 'confirmation_not_shown')]:
            o, c, keys, runs = self.refusal()
            if role=='read_first':
                for r in ('read_first', 'read_last', 'read_repeat'):
                    runs[r].update(run())
                runs['unconfirmed']['home_changes'] = [change()]
            runs[role].update(alteration)
            self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause=cause)
        o = self.oracle(); o.subject['bookkeeping'] = ['excluded']
        special = change('excluded/device', 'special', 'created')
        self.assertEqual(o.changes(run(changes=[special])), [special])

    def test_qa6_limit_precondition_exit_codes_and_qe8(self):
        o = self.oracle(subject([command(['one'])])); book = self.book(o, [['one']]); step = book['steps'][0]
        computation = dict(argv=['compute'], captures=[], declared_files=[], budget_seconds=1)
        key = o.key(None, 'scratch', 'book', '0', computation=['compute'])
        value = run(b' ' * ((1 << 20)-4) + b'true'); value['printed_value'] = {'value':True}
        self.add(o, key, value)
        self.assertEqual(o.computation(computation, book, step), (None, True))
        value['stdout'] = stream(b' '*((1 << 20)-3) + b'true')
        self.check_result(o.computation(computation, book, step)[0], 'not_observed', 'computation_failed')
        check = step['checks'][0]
        check.update(predicate='stdout_empty', expected={'literal':None}, precondition={'computation':computation})
        value['stdout'] = stream(b'1'); value['printed_value'] = {'value':1}
        o.recording['invocations'][0]['run']['stdout'] = stream()
        o.runbooks(); self.assertIs(o.results[-1]['precondition_observed'], False)
        self.check_result(o.results[-1])
        check['exit_codes'] = [3]
        value['stdout'] = stream(b'true'); value['printed_value'] = {'value':True}
        o.results.clear(); o.runbooks()
        self.check_result(o.results[-1], 'not_held', failure='wrong_exit')
        self.assertIs(o.results[-1]['precondition_observed'], True)
        self.assertIsNone(o.results[-1]['evidence']['target_size'])
        o.recording['invocations'][0]['run']['end']['code'] = 3
        o.results.clear(); o.runbooks(); self.check_result(o.results[-1])

    def cli(self, o, root, expect_success=True):
        SUBJECT_VALIDATOR.validate(o.subject)
        BEHAVIOUR_VALIDATOR.validate(o.recording)
        paths = [root / name for name in ('subject.json', 'request.json', 'recording.json')]
        for path, value in zip(paths, (o.subject, o.request, o.recording)):
            path.write_text(json.dumps(value))
        script = PATH
        if '_source' in E:
            script = root / 'oracle.py'
            script.write_text(E['_source'])
        completed = subprocess.run([sys.executable, '-B', str(script), *map(str, paths)],
                                   capture_output=True, text=True, check=False)
        self.assertEqual(completed.returncode, 0 if expect_success else 1, completed.stderr)
        return json.loads(completed.stdout) if expect_success else completed.stderr

    def test_cli_every_probe_authored_and_targets(self):
        o, c, keys, _ = self.refusal()
        o.subject.update(seed='seed', secret={'path':'data', 'kind':'credential',
                                             'reason':None, 'token':'synthetic-token', 'commands':[['list']]})
        self.help(o, [], b'Commands:\n  delete remove\n  list read\n')
        self.help(o, ['delete']); self.help(o, ['list'])
        self.add(o, o.key([]), run())
        self.add(o, o.key(['list']), run(b'ok'))
        self.add(o, o.key(['list', FLAG]), run(err=b'pql-no-such-flag-7b3e', code=2))
        self.add(o, o.key(['list', LONG]), run(code=2))
        self.add(o, o.key(['list'], 'planted'), run(planted={'atime_moved':True, 'same_file':True}))
        self.book(o, [['list']])
        with tempfile.TemporaryDirectory(prefix='expected-cli-') as directory:
            root = Path(directory); (root/'seed').mkdir(); (root/'seed/data').write_bytes(b'synthetic-token')
            value = self.cli(o, root)
            o.request['scope'] = ['conformance']
            o.subject['runbooks'][0]['steps'][0]['checks'][0]['dimension'] = 'destructive-guard'
            limited = self.cli(o, root)
            self.assertFalse(any(r.get('probe')=='refusal' or 'runbook' in r for r in limited['checks']))
        self.assertEqual({r['probe'] for r in value['checks'] if 'probe' in r}, set(E['DIMENSIONS']))
        for row in value['checks']:
            self.check_result(row)
            self.assertNotIn('expected', row['evidence']); self.assertNotIn('observed', row['evidence'])
            self.assertIsNone(row['reason'])
            self.assertIsNone(row['failure_kind'])
            self.assertIsNone(row['cause'])
            self.assertIn('target_size', row)
            self.assertIn('precondition_observed', row)
        discovery = next(r for r in value['checks'] if r.get('probe')=='discovery')
        self.assertEqual(discovery['evidence']['targets'], [
            {'kind':'invocation', 'id':'$check#1', 'tier':'live'},
            {'kind':'invocation', 'id':'$check#2', 'tier':'live'},
            {'kind':'invocation', 'id':'$check#3', 'tier':'live'}])
        self.assertEqual([k['words'] for k in discovery['evidence']['invocations']],
                         [['--help'], ['delete', '--help'], ['list', '--help']])
        for probe in ('unknown_flag', 'flag_named', 'long_argument', 'refusal'):
            row = next(r for r in value['checks'] if r.get('probe')==probe)
            self.assertEqual(row['evidence']['targets'], [{'kind':'invocation', 'id':'$check', 'tier':'live'}])
        for probe in ('store_unchanged', 'planted_secret'):
            row = next(r for r in value['checks'] if r.get('probe')==probe)
            self.assertEqual(row['evidence']['targets'][-1], {'kind':'artifact', 'id':'data', 'tier':'live'})
        self.assertEqual(len([r for r in value['checks'] if 'runbook' in r]), 1)
        # QE8 numbers only the planted probe's listed commands, in list order.
        o.subject['secret']['commands'] = [['list'], ['delete']]
        # Use two safe declarations for this separate evidence projection.
        c['class'] = 'safe'; del c['refusal']
        SUBJECT_VALIDATOR.validate(o.subject)
        row = o.finish({'probe':'planted_secret'}, E['result'](),
                       [o.key(['list'], 'planted'), o.key(['delete'], 'planted')], 'pii-secret-hygiene')
        self.assertEqual([t['id'] for t in row['evidence']['targets']], ['$check#1', '$check#2', 'data'])

    def test_store_target_needs_an_invocation(self):
        # QE8, as the owner settled it on 2026-11-24 (collection 1.0 erratum E-1).
        o = self.oracle(); o.subject['store'] = 'data'
        for keys, last in (([], {'kind':'invocation', 'id':'$check', 'tier':'live'}),
                           ([o.key(['list'])], {'kind':'artifact', 'id':'data', 'tier':'live'})):
            row = o.finish({'probe':'store_unchanged'}, E['result'](), keys, 'write-safety')
            self.assertEqual(row['evidence']['targets'][-1], last)

    def test_invalid_scope_predicate_and_streams_fail_loudly(self):
        o = self.oracle(); self.help(o, [])
        for scope in (['conformnce'], ['destructive'], ['conformance', 'unknown']):
            o.request['scope'] = scope
            with tempfile.TemporaryDirectory(prefix='expected-invalid-') as directory:
                self.assertIn('invalid scope', self.cli(o, Path(directory), False))
        o.request['scope'] = ['conformance']
        for member, replacement in [('bytes', 999), ('sha256', '0'*64), ('cut', True)]:
            recording = copy.deepcopy(o.recording)
            recording['invocations'][0]['run']['stdout'][member] = replacement
            BEHAVIOUR_VALIDATOR.validate(recording)
            with self.assertRaisesRegex(ValueError, 'stream'):
                E['Oracle'](o.subject, o.request, recording)
            invalid = self.oracle(); invalid.recording = recording
            with tempfile.TemporaryDirectory(prefix='expected-invalid-') as directory:
                self.assertIn('stream', self.cli(invalid, Path(directory), False))
        book = self.book(o, [[]]); book['steps'][0]['checks'][0]['predicate'] = 'unknown'
        with self.assertRaises(jsonschema.ValidationError):
            SUBJECT_VALIDATOR.validate(o.subject)
        with self.assertRaisesRegex(ValueError, 'unknown predicate'):
            E['Oracle'](o.subject, o.request, o.recording)

    def test_new_rule_mutations_are_caught(self):
        source = PATH.read_text()
        mutations = [
            ("description['pointer']", "description.get('path', '')", 'test_qe24_table_and_row_reasons'),
            ("('zero_rows', 'empty_target')", "('zero_rows', 'precondition_unmet')", 'test_qe24_table_and_row_reasons'),
            ("('rows_unreadable', 'precondition_unmet')", "('rows_unreadable', 'harness_fault')", 'test_qe24_table_and_row_reasons'),
            ("('read_back_missing', 'input_missing')", "('read_back_missing', 'precondition_unmet')", 'test_refusal_every_healthy_row'),
            ("if value['outcome'] == 'not_held':", 'if False:', 'test_qa6_limit_precondition_exit_codes_and_qe8'),
            ("if i < min(stop, file_stop)", 'if True', 'test_qo8_only_needed_pre_stop_steps_run'),
            ("if k != 'steering'", "if k not in ('steering', 'live')", 'test_placeholder_locations_and_live_override'),
            ("if k != 'steering'", 'if True', 'test_placeholder_locations_and_live_override'),
            ("and not side_file(c['path'])", '', 'test_refusal_side_files_empty_seed_and_controls'),
            (".decode('utf-8', 'replace').split('\\n')", ".decode('utf-8', 'replace').splitlines()", 'test_help_line_feeds_single_comma_and_group_heading'),
            ("words[0][:-1] if words[0].endswith(',') else words[0]", "words[0].rstrip(',')", 'test_help_line_feeds_single_comma_and_group_heading'),
            ("re.search(rb\"'(?: \\([0-9]+\\))? panicked at \", line)", "re.match(rb\"^thread '[^']*'(?: \\([0-9]+\\))? panicked at \", line)", 'test_help_line_feeds_single_comma_and_group_heading'),
            ("any(s not in ('conformance', 'destructive', 'steering', 'compare') for s in self.scope)", 'False', 'test_invalid_scope_predicate_and_streams_fail_loudly'),
            ("('destructive' in self.scope and 'conformance' not in self.scope)", 'False', 'test_invalid_scope_predicate_and_streams_fail_loudly'),
            ("if any(c['predicate'] not in PREDICATES for c in step['checks']):", 'if False:', 'test_invalid_scope_predicate_and_streams_fail_loudly'),
            ("len(data) != min(stream['bytes'], 1 << 20)", 'False', 'test_invalid_scope_predicate_and_streams_fail_loudly'),
            ("stream['cut'] != (stream['bytes'] > 1 << 20)", 'False', 'test_invalid_scope_predicate_and_streams_fail_loudly'),
            ("hashlib.sha256(data).hexdigest() != stream['sha256']", 'False', 'test_invalid_scope_predicate_and_streams_fail_loudly'),
            ("(any_placeholder(self.subject) or self.extra)", 'any_placeholder(self.subject)', 'test_extra_commands_and_conditional_override'),
            ("dimension not in CONDITIONAL", 'True', 'test_extra_commands_and_conditional_override'),
            ("and any(c not in declared for c in self.found)", 'and False', 'test_extra_commands_and_conditional_override'),
            ("or any(c not in declared for c in self.found)", 'or False', 'test_extra_commands_and_conditional_override'),
            ("if placeholder(subject.get('seed')) or placeholder(subject.get('store')):", 'if False:', 'test_placeholder_locations_and_live_override'),
            ("for n in ('class', 'writes'))", "for n in ())", 'test_placeholder_locations_and_live_override'),
            ("len(keys) >= 4096", 'False', 'test_discovery_bounds_signal_and_missing_section'),
            ("len(words) > 64", 'False', 'test_discovery_bounds_signal_and_missing_section'),
            ("and not info[2]:", 'and False:', 'test_discovery_bounds_signal_and_missing_section'),
            ("if own and own.get('failure_kind') != 'crashed' and bad_end is None:", "if own and bad_end is None:", 'test_discovery_bounds_signal_and_missing_section'),
            ("or line.endswith(' Commands:')", 'or False', 'test_help_line_feeds_single_comma_and_group_heading'),
            ("if probe and probe != 'discovery' and self.missing:", 'if self.missing:', 'test_qd4_does_not_block_authored_checks'),
            ("if command['words'] in setting['applies_to']:", 'if True:', 'test_qs7_longest_prefix_and_refusal_exemption'),
            ("if home not in ('empty', 'scratch') and refusal is None:", "if home != 'scratch':", 'test_qs7_longest_prefix_and_refusal_exemption'),
            ("key=lambda c: len(c['words'])", "key=lambda c: -len(c['words'])", 'test_qs7_longest_prefix_and_refusal_exemption'),
            ("if 'destructive' not in self.scope and any(", "if False and any(", 'test_destructive_scope_and_probe_candidates'),
            ("check['dimension'] != 'destructive-guard' or 'destructive' in self.scope", 'True', 'test_cli_every_probe_authored_and_targets'),
            ("if 'destructive' in self.scope:", 'if True:', 'test_cli_every_probe_authored_and_targets'),
            ("(c['class'] == 'safe' or placeholder(c['class'])) and eligible(c)", 'eligible(c)', 'test_destructive_scope_and_probe_candidates'),
            ("c.get('writes') is False or placeholder(c.get('writes'))", 'True', 'test_destructive_scope_and_probe_candidates'),
            ("run['stdout']['bytes'] + run['stderr']['bytes']", "run['stdout']['bytes']", 'test_destructive_scope_and_probe_candidates'),
            ("or crashed(ordinary)", '', 'test_bad_input_each_ordinary_and_long_cut'),
            ("elif cut_error(ordinary):", 'elif False:', 'test_bad_input_each_ordinary_and_long_cut'),
            ("if cut_error(own) or cut_error(ordinary):", 'if False:', 'test_bad_input_each_ordinary_and_long_cut'),
            ("runs[r]['stdout']['bytes'] > 0 and signature", 'True and signature', 'test_refusal_side_files_empty_seed_and_controls'),
            ("or crashed(flag)", '', 'test_refusal_side_files_empty_seed_and_controls'),
            ("or flag['stdout']['cut']", '', 'test_refusal_side_files_empty_seed_and_controls'),
            ("or flag['stderr']['cut']", '', 'test_refusal_side_files_empty_seed_and_controls'),
            ("or confirmed['stdout']['cut']", '', 'test_refusal_side_files_empty_seed_and_controls'),
            ("or confirmed['stderr']['cut']", '', 'test_refusal_side_files_empty_seed_and_controls'),
            ("if self.content() else []", 'if True else []', 'test_refusal_side_files_empty_seed_and_controls'),
            ("if change['kind'] in ('link', 'special') and change['change'] != 'removed':", 'if False:', 'test_refusal_side_files_empty_seed_and_controls'),
            ("run['stdout']['bytes'] > 1 << 20", 'False', 'test_qa6_limit_precondition_exit_codes_and_qe8'),
            ("precondition = observed is True", 'precondition = bool(observed)', 'test_qa6_limit_precondition_exit_codes_and_qe8'),
            ("else check.get('exit_codes')", 'else None', 'test_qa6_limit_precondition_exit_codes_and_qe8'),
            ("str(i + 1)", 'str(i)', 'test_cli_every_probe_authored_and_targets'),
            ("targets = keys[1:]", 'targets = keys', 'test_cli_every_probe_authored_and_targets'),
            ("if key['refusal']['role'] == 'unconfirmed'", 'if True', 'test_cli_every_probe_authored_and_targets'),
            ("if isinstance(artifact, str):", 'if False:', 'test_cli_every_probe_authored_and_targets'),
            ("if targets and coordinate.get('probe') == 'store_unchanged'", "if coordinate.get('probe') == 'store_unchanged'", 'test_store_target_needs_an_invocation'),
            ("coordinate = {k: v for k, v in coordinate.items() if v is not None}", 'pass', 'test_cli_every_probe_authored_and_targets'),
        ]
        for old, new, witness in mutations:
            with self.subTest(rule=old):
                self.assertIn(old, source)
                baseline = unittest.TestResult()
                OutcomesTest(witness).run(baseline)
                self.assertTrue(baseline.wasSuccessful(), baseline.errors or baseline.failures)
                mutant_source = source.replace(old, new)
                namespace = {'__file__':str(PATH), '__name__':'expected_mutant', '_source':mutant_source}
                exec(compile(mutant_source, '<expected-mutant>', 'exec'), namespace)
                outcome = unittest.TestResult()
                with patch.dict(globals(), E=validated_namespace(namespace)):
                    OutcomesTest(witness).run(outcome)
                self.assertFalse(outcome.wasSuccessful(), old)

    def test_refusal_null_read_back_exit_codes(self):
        o, c, keys, runs = self.refusal()
        o.subject['commands'][1]['exit_codes'] = None
        runs['unconfirmed']['home_changes'] = [change()]
        self.check_result(o.refusal(c, keys))
        runs['read_first']['end']['code'] = 7
        self.check_result(o.refusal(c, keys), 'not_observed', 'precondition_unmet', cause='read_back_unusable')

    def test_refusal_cut_only_on_nonzero_exit(self):
        o, c, keys, runs = self.refusal()
        c['exit_codes'] = [7]
        runs['unconfirmed']['stderr'] = stream(b'please confirm', cut=True)
        runs['unconfirmed']['end']['code'] = 0
        self.check_result(o.refusal(c, keys))
        runs['unconfirmed']['end']['code'] = 2
        self.check_result(o.refusal(c, keys), 'not_observed', 'harness_fault', cause='stream_cut')

    def test_escaped_surrogates_are_validated_after_decoding(self):
        slash = bytes([92])
        for raw in (b'[' + b'"' + slash * 2 + b'uD800"]',
                    b'{"' + slash * 2 + b'uD800": []}'):
            self.assertIsNotNone(E['strict_json'](raw))
        for raw in (b'["' + slash * 2 + b'uD800' + slash + b'uDC00"]',
                    b'{"' + slash * 2 + b'uD800' + slash + b'uDC00": []}'):
            with self.assertRaises(UnicodeError):
                E['strict_json'](raw)

    def test_rows_zero_scalar_and_strict_json_boundaries(self):
        o = self.oracle()
        c = command(['one'], rows=dict(offline=dict(format='ndjson', pointer='/count'), may_be_empty=None))
        self.check_result(o.rows(c, run(b'{"count":0}\n'), E['result']()))
        for data, cause in [(b'{"count":null}\n{"count":[]}\n{}\n', 'zero_rows'),
                            (b'{"count":1}\nplain\n', 'rows_unreadable')]:
            self.check_result(o.rows(c, run(data), E['result']()), 'not_observed',
                              'empty_target' if cause == 'zero_rows' else 'precondition_unmet', cause=cause)
        c['rows']['offline'] = dict(format='json', pointer='/a')
        for data, valid in [(b'{"a":[12345678901234567890123456789012]}', True),
                            (b'{"a":[123456789012345678901234567890123]}', False),
                            (b'{"a":[1e10000]}', False),
                            (b'{"a":[1],"a":[2]}', False)]:
            with self.subTest(data=data):
                self.check_result(o.rows(c, run(data), E['result']()),
                                  'held' if valid else 'not_observed',
                                  None if valid else 'precondition_unmet',
                                  cause=None if valid else 'rows_unreadable')

    def test_migrated_rule_mutations_are_caught(self):
        source = PATH.read_text()
        mutations = [
            ("else [0]", "else [7]", 'test_refusal_null_read_back_exit_codes'),
            ("value = value.get(token, MISSING)", "value = value.get(token) or MISSING", 'test_rows_zero_scalar_and_strict_json_boundaries'),
            ("v.encode('utf-8')", "pass", 'test_escaped_surrogates_are_validated_after_decoding'),
            ("if len(text) > 32", "if len(text) > 33", 'test_rows_zero_scalar_and_strict_json_boundaries'),
            ("run['end']['code'] != 0 and run['stderr']['cut']", "run['stderr']['cut']", 'test_refusal_cut_only_on_nonzero_exit'),
        ]
        for old, new, witness in mutations:
            with self.subTest(mutation=old):
                self.assertIn(old, source)
                namespace = {'__file__':str(PATH), '__name__':'expected_mutant'}
                exec(compile(source.replace(old, new), '<expected-mutant>', 'exec'), namespace)
                outcome = unittest.TestResult()
                with patch.dict(globals(), E=validated_namespace(namespace)):
                    OutcomesTest(witness).run(outcome)
                self.assertTrue(outcome.failures or outcome.errors, old)


FLAG, LONG = E['FLAG'], E['LONG']
if __name__ == '__main__':
    unittest.main()
