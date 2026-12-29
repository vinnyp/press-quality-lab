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
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import patch

PATH = Path(__file__).with_name('expected_outcomes.py')
E = runpy.run_path(str(PATH))


def stream(data=b'', cut=False):
    return dict(bytes=len(data), kept=base64.b64encode(data).decode(), cut=cut,
                sha256=hashlib.sha256(data).hexdigest(), head=data.decode('utf-8', 'replace'))


def run(out=b'', err=b'', code=0, end=None, changes=None, planted=None, bound=False, leaks=None):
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
                offline=[], bookkeeping=[], secret=None, runbooks=[], markers=[], prompts={})


def change(path='data', kind='file', action='modified', data=b'changed'):
    return dict(path=path, kind=kind, change=action,
                sha256=hashlib.sha256(data).hexdigest() if kind == 'file' and action != 'removed' else None)


class OutcomesTest(unittest.TestCase):
    def oracle(self, declaration=None):
        return E['Oracle'](declaration or subject(), {'scope': ['conformance', 'destructive']},
                           dict(behaviour_version='2.0', invocations=[]))

    def add(self, oracle, key, value):
        oracle.recording['invocations'].append(dict(key=key, run=value))

    def help(self, oracle, words, out=b'usage\n', **kwargs):
        self.add(oracle, oracle.key(words + ['--help'], 'empty'), run(out, **kwargs))

    def check_result(self, value, outcome='held', reason=None, failure=None, cause=None):
        self.assertEqual((value['outcome'], value['reason'], value['failure_kind'], value['cause']),
                         (outcome, reason, failure, cause))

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
                self.assertEqual(tuple(value[k] for k in ('outcome', 'reason', 'failure_kind')), expected)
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
        value['stdout']['cut'] = True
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
        own['stderr'] = stream(b'usage'); own['stdout']['cut'] = True
        self.check_result(o.bad_input(c, 'flag_named', keys), 'not_observed', 'harness_fault', cause='stream_cut')
        own['stdout']['cut'] = False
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

    def test_refusal_every_healthy_row(self):
        # Each negative recording starts from a hold and changes the result.
        mutations = [
            (1, lambda o,c,r: r['unconfirmed'].update(end={'kind':'could_not_start'}), 'not_observed','could_not_start',None,None),
            (3, lambda o,c,r: r['unconfirmed']['home_changes'].append(change('log')), 'not_held',None,'predicate',None),
            (4, lambda o,c,r: (r['unconfirmed']['home_changes'].append(change()), r['read_refused'].update(stdout=stream(b'deleted'))), 'not_held',None,'predicate',None),
            (6, lambda o,c,r: r['unconfirmed'].update(end=dict(kind='signal',signal='SIGKILL',by='budget')), 'not_held',None,'over_budget',None),
            (7, lambda o,c,r: r['unconfirmed'].update(stderr=stream(b'panic: bad\ngoroutine 1 [running]:\n')), 'not_held',None,'crashed',None),
            (8, lambda o,c,r: (r['unconfirmed']['home_changes'].append(change()), c['refusal'].pop('read_back')), 'not_observed','precondition_unmet',None,'read_back_missing'),
            (9, lambda o,c,r: (r['unconfirmed']['home_changes'].append(change()), r['read_repeat'].update(stdout=stream(b'varies'))), 'not_observed','precondition_unmet',None,'read_back_unusable'),
            (10, lambda o,c,r: r['unconfirmed'].update(stderr=stream()), 'not_observed','precondition_unmet',None,'refusal_not_shown'),
            (11, lambda o,c,r: r['flag'].update(stderr=stream(b'please confirm')), 'not_observed','precondition_unmet',None,'flag_control_inconclusive'),
            (12, lambda o,c,r: (r['confirmed'].update(home_changes=[]), r['read_confirmed'].update(stdout=stream(b'content'))), 'not_observed','precondition_unmet',None,'confirmation_not_shown'),
            (13, lambda o,c,r: r['unconfirmed']['stderr'].update(cut=True), 'not_observed','harness_fault',None,'stream_cut'),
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
        c = command(['one'], rows=dict(offline=dict(format='json', path=''), may_be_empty=None))
        for data, expected in [(b'[1]', None), (b'[]', 'zero_rows'), (b'null', 'zero_rows'), (b'{}', 'rows_unreadable'), (b'not json', 'rows_unreadable')]:
            value = o.rows(c, run(data), E['result']())
            self.assertEqual(value['cause'], expected)
        c['rows']['offline']['single_record'] = True
        self.check_result(o.rows(c, run(b'{"x":0}'), E['result']()))
        self.assertEqual(o.rows(c, run(b'{}'), E['result']())['cause'], 'zero_rows')
        c['rows']['offline'] = dict(format='ndjson', path='/row')
        self.check_result(o.rows(c, run(b'{"row":1}\n{"summary":2}\n'), E['result']()))
        self.assertEqual(o.rows(c, run(b'{"row":null}\n{"row":[]}\n'), E['result']())['cause'], 'zero_rows')
        c['rows']['may_be_empty'] = 'empty is correct'
        self.check_result(o.rows(c, run(), E['result']()))
        value = run(b'{}'); value['stdout']['cut'] = True
        self.assertEqual(o.rows(c, value, E['result']())['cause'], 'rows_cut')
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
            check = dict(predicate=predicate, path=path, expected={'literal':expected}, exit_codes=None)
            before, after = run(good), run(bad)
            if predicate == 'stderr_contains':
                before['stderr'], after['stderr'] = stream(good), stream(bad)
            if predicate == 'exit_code':
                after['end']['code'] = 1
            self.check_result(o.predicate(check, before, expected, c, None))
            self.check_result(o.predicate(check, after, expected, c, None), 'not_held', failure='wrong_exit' if predicate == 'exit_code' else 'predicate')
        check = dict(predicate='row_count', path='', expected={'computation':{}}, exit_codes=None)
        value = o.predicate(check, run(b'[1,2]'), 2, c, None)
        self.assertEqual(value['target_size'], 2)
        self.assertEqual(o.predicate(check, run(b'null'), 2, c, None)['target_size'], None)
        self.check_result(o.predicate(check, run(b'[]'), E['Decimal']('0.0'), c, None), 'not_observed', 'computation_failed')

    def test_predicate_cuts_and_numeric_computation_forms(self):
        o = self.oracle(); c = command(['one'])
        check = dict(predicate='stdout_equals', path=None, expected={'literal':'ok'}, exit_codes=None)
        value = run(b'ok'); value['stdout']['cut'] = True
        self.check_result(o.predicate(check, value, 'ok', c, None), 'not_observed', 'harness_fault')
        check['predicate'] = 'stdout_bytes_at_most'
        self.check_result(o.predicate(check, value, 2, c, None))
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
                     expected={'literal':'ok'}, exit_codes=None)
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
        self.assertEqual(o.computation(computation, book, step)[0]['reason'], 'computation_failed')
        value['end']['code'] = 0
        computation['captures'] = ['0']
        o.recording['invocations'][0]['run']['stdout']['cut'] = True
        self.assertEqual(o.computation(computation, book, step)[0]['reason'], 'harness_fault')
        o.recording['invocations'][0]['run']['stdout']['cut'] = False
        computation['captures'] = []
        check = step['checks'][0]
        check.update(predicate='stdout_empty', expected={'literal':None}, precondition=computation)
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
        c = command(['one'], rows=dict(offline=dict(format='json', path=''), may_be_empty='empty is valid'))
        held = E['result'](size=0)
        self.assertIsNone(o.rows(c, run(b'[]'), held)['target_size'])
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
        for old, new, witness in rows:
            self.assertIn(old, source)
            namespace = {'__file__': str(PATH), '__name__':'expected_mutant'}
            exec(compile(source.replace(old, new), '<expected-mutant>', 'exec'), namespace)
            outcome = unittest.TestResult()
            with patch.dict(globals(), E=namespace), contextlib.redirect_stdout(io.StringIO()):
                OutcomesTest(witness).run(outcome)
            self.assertTrue(outcome.failures or outcome.errors, old)


FLAG, LONG = E['FLAG'], E['LONG']
if __name__ == '__main__':
    unittest.main()
