#!/usr/bin/env python3
"""Controls for the steering smoke comparison script.

A stored trial from a rehearsal through the released binaries compares clean,
each planted fault is reported (exit 1), an incomplete run is exit 3, and a
missing or unreadable input or any unexpected exception is an error (exit 2),
never a clean result. No real Claude Code and no model call is
involved: the fixture is two trials of the rehearsal `TestSmokeRehearsalReleased`
runs, with synthetic content only.
"""
import copy
import hashlib
from decimal import Decimal
import os
import importlib.util
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/compare-steering-smoke.py'
FIXTURE = ROOT / 'scripts/testdata/compare-steering-smoke'
# A time before every launch of the fixture store: --since for a record that lists them all.
SINCE = '2026-12-01T00:00:00Z'
CAPTURES = ROOT / 'docs/specs/steering-collection-1.0/captures'

_spec = importlib.util.spec_from_file_location('compare_steering_smoke', SCRIPT)
compare = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(compare)


def run(*args):
    result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), *args], capture_output=True, text=True, timeout=120)
    return result.returncode, result.stdout, result.stderr


def read_lines(path):
    return [json.loads(line) for line in path.read_text().splitlines() if line.strip()]


def write_lines(path, rows):
    path.write_text(''.join(json.dumps(row, ensure_ascii=False, separators=(',', ':')) + '\n' for row in rows))


class Fixture(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.reset()

    def reset(self):
        """A fresh copy of the fixture store and API log."""
        shutil.rmtree(self.tmp / 'store', True)
        self.store = self.tmp / 'store'
        shutil.copytree(FIXTURE / 'store', self.store)
        self.log = self.tmp / 'api.log'
        shutil.copy(FIXTURE / 'api.log', self.log)

    def base_args(self, api, writes):
        args = ['--store', str(self.store), '--json']
        args += ['--smoke', '1', '--api-log', str(self.log)] if api else ['--smoke', '2', '--no-api-log']
        for tool in writes:
            args += ['--write-tool', tool]
        if not writes:
            args.append('--no-write-tools')
        return args

    def trial_entry(self, number):
        """The steering.trials entry a run would store for a launch of the store (json-shapes 23)."""
        path = self.store / str(number) / 'observation.json'
        if not path.exists():
            launch = json.loads((self.store / str(number) / 'launch.json').read_text()) if (self.store / str(number) / 'launch.json').exists() else {}
            return {'launch': number, 'prompt': launch.get('prompt', 'p'), 'index': launch.get('index', 0), 'outcome': 'not_held',
                    'errored_row': None, 'end': 'result', 'cost_charged': '0', 'claude_code_version': None}
        observation = json.loads(path.read_text())
        entry = {key: observation.get(key) for key in ('launch', 'prompt', 'index', 'outcome', 'errored_row', 'end', 'cost_charged', 'claude_code_version')}
        entry['launch'] = number
        return entry

    def failure_entry(self, number):
        path = self.store / str(number) / 'launch.json'
        if not path.exists():
            return {'launch': number, 'prompt': 'p', 'row': 'launch_helper'}
        launch = json.loads(path.read_text())
        return {'launch': number, 'prompt': launch.get('prompt'), 'row': launch.get('row')}

    def write_record(self, trials, failures=(), spent='0', name='record.json', null_failures=0, edit=None):
        """A stored run record listing the given launches, each entry as the store holds it (json-shapes 23)."""
        record = self.tmp / name
        steering = {
            'trials': [self.trial_entry(n) for n in trials],
            'launch_failures': [self.failure_entry(n) for n in failures]
            + [{'launch': None, 'prompt': None, 'row': 'launch_subject'} for _ in range(null_failures)],
            'spent': spent}
        stopped = [json.loads(p.read_text()) for p in sorted(self.store.glob('*/launch.json')) if json.loads(p.read_text()).get('status') == 'stopped']
        if stopped:
            steering['stop'] = {'kind': stopped[-1]['stop'], 'prompt': None, 'tool': None}
        if edit:
            edit(steering)
        record.write_text(json.dumps({'steering': steering}))
        return record

    def stored_record(self, *extra, api=True, writes=('create_item',)):
        """The record a run would have stored for what the store holds: every launch with an observation or a sent
        mark is a trial, every launch failure a failure, spent the charge the script recomputes (a launch left
        `launched` is no run's trial)."""
        trials, failures = [], []
        for path in sorted(self.store.iterdir(), key=lambda p: p.name):
            if not (path.name.isdigit() and path.is_dir()):
                continue
            launch = json.loads((path / 'launch.json').read_text()) if (path / 'launch.json').exists() else {}
            if (path / 'observation.json').exists() or (path / 'sent.json').exists():
                trials.append(int(path.name))
            elif launch.get('status') == 'launch_failed':
                failures.append(int(path.name))
        kept, skip = [], False
        for item in extra:
            if skip:
                skip = False
            elif item == '--since':
                skip = True
            else:
                kept.append(item)
        code, out, _ = run(*self.base_args(api, writes), *kept)
        spent = json.loads(out)['run']['cost_charged_recomputed'] if code in (0, 1, 3, 4) and out.strip().startswith('{') else '0'
        return self.write_record(trials, failures, spent)

    def compare(self, *extra, api=True, writes=('create_item',), record=True):
        """Smoke 1 with the API log, or smoke 2 with none; JSON output. A record of the store is passed unless the
        test passes its own `--record` or `record=False`."""
        extra = list(extra)
        if record and '--record' not in extra:
            extra += ['--record', str(self.stored_record(*extra, api=api, writes=writes))]
        if '--record' in extra and '--since' not in extra:
            extra += ['--since', SINCE]
        code, out, err = run(*self.base_args(api, writes), *extra)
        report = json.loads(out) if out.strip().startswith('{') else None
        return code, report, err

    def kinds(self, report):
        return {d['kind'] for d in report['differences']}

    def kind_list(self, report):
        return [d['kind'] for d in report['differences']]

    def details(self, report, kind):
        return ' | '.join(d['detail'] for d in report['differences'] if d['kind'] == kind)

    def edit_observation(self, trial, change):
        path = self.store / str(trial) / 'observation.json'
        observation = json.loads(path.read_text())
        change(observation)
        path.write_text(json.dumps(observation))

    def edit_json(self, relative, change):
        path = self.store / relative
        value = json.loads(path.read_text())
        change(value)
        path.write_text(json.dumps(value))

    def edit_transcript(self, trial, change, renumber=True):
        """Rewrite a trial's transcript lines, renumber them and keep its reference true."""
        path = self.store / str(trial) / 'transcript.jsonl'
        rows = change(read_lines(path))
        if renumber:
            for number, row in enumerate(rows):
                row['seq'] = number
        write_lines(path, rows)
        data = path.read_bytes()

        def refer(observation):
            observation['transcript'] = {'file': 'transcript.jsonl', 'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
        self.edit_observation(trial, refer)

    def plant_call(self, trial, name, arguments, outcome, result_text='{"ok":true}'):
        """Append one call to a trial: its tool_use line, journal entry and result line, and its record entry."""
        planted = {}

        def change(rows):
            first_use = next(r for r in rows if r['channel'] == 'stdout' and 'tool_use' in json.dumps(r['value']) and r['value'].get('type') == 'assistant')
            first_result = next(r for r in rows if r['channel'] == 'stdout' and r['value'].get('type') == 'user')
            first_journal = next(r for r in rows if r['channel'] == 'journal')
            at = next(i for i, r in enumerate(rows) if r['channel'] == 'stdout' and r['value'].get('type') == 'result')
            ids = {r['value']['message']['id'] for r in rows if r['channel'] == 'stdout' and r['value'].get('type') == 'assistant'}
            planted['message'] = len(ids)
            tag = 'planted_%d' % len(ids)
            use = copy.deepcopy(first_use)
            use['value']['message']['id'] = 'msg_' + tag
            use['value']['message']['content'] = [{'type': 'tool_use', 'id': 'toolu_' + tag, 'name': 'mcp__service__' + name, 'input': arguments}]
            journal = copy.deepcopy(first_journal)
            journal['value'].update(name=name, arguments=arguments, outcome=outcome)
            result = copy.deepcopy(first_result)
            result['value']['message']['content'] = [{'type': 'tool_result', 'tool_use_id': 'toolu_' + tag, 'content': [{'type': 'text', 'text': result_text}]}]
            rows[at:at] = [use, journal, result]
            order = window = 0
            for row in rows:
                if row['channel'] == 'journal':
                    row['value']['order'] = order
                    order += 1
                    if row['value']['outcome'] in compare.SENT_OUTCOMES:
                        window += 1
                        row['value']['window'] = window
                    else:
                        row['value']['window'] = None
            return rows
        self.edit_transcript(trial, change)

        def record(observation):
            observation['calls'].append({'message': planted['message'], 'name': name, 'arguments_sha256': compare.digest_of(arguments), 'fate': outcome})
            if outcome in ('undeclared', 'cap'):
                observation['refusals'][outcome] += 1
        self.edit_observation(trial, record)

    def edit_reply(self, trial, member, change):
        """Change the first stored control reply whose body holds `member`."""
        def edit(rows):
            for row in rows:
                body = row['value'].get('response', {}).get('response') if row['channel'] == 'stdout' and isinstance(row['value'], dict) else None
                if isinstance(body, dict) and isinstance(body.get(member), list) and (member != 'mcpServers' or body[member][0].get('status') == 'connected'):
                    change(body)
                    return rows
            raise AssertionError('no stored %s reply' % member)
        self.edit_transcript(trial, edit)

    def retarget_first_call(self, trial, name, arguments):
        """Make the trial's first call (get_item) a call to another tool, in its transcript and its record."""
        def change(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['name'] == 'get_item':
                    row['value'].update(name=name, arguments=arguments)
                for block in (row['value'].get('message', {}).get('content', []) if row['channel'] == 'stdout' else []):
                    if isinstance(block, dict) and block.get('name') == 'mcp__service__get_item':
                        block.update(name='mcp__service__' + name, input=arguments)
            return rows
        self.edit_transcript(trial, change)
        self.edit_observation(trial, lambda o: o['calls'][0].update(name=name, arguments_sha256=compare.digest_of(arguments)))

    def serve_extra_tool(self, name):
        """Add a served tool the script does not map: to the frozen list and to both trials' stored listings."""
        def frozen(value):
            value['served']['tools'].append({**copy.deepcopy(value['served']['tools'][0]), 'name': name})
        self.edit_json('frozen.json', frozen)
        for trial in (1, 2):
            self.edit_reply(trial, 'mcpServers', lambda body: body['mcpServers'][0]['tools'].append({'annotations': {}, 'name': name}))
            self.edit_reply(trial, 'mcpTools', lambda body: body['mcpTools'].append(
                {'isLoaded': False, 'name': 'mcp__service__' + name, 'serverName': 'service', 'tokens': 80}))

    def set_api_log(self, *entries):
        """Replace the fixture API log's requests (after the identity check) with the given (method, path, query) ones."""
        lines = FIXTURE.joinpath('api.log').read_text().splitlines()
        rows = [lines[0]]
        for index, (method, path, query) in enumerate(entries):
            rows.append(json.dumps({'time': '2026-12-20T01:20:%02d.000000Z' % (2 + index), 'method': method, 'path': path, 'query': query,
                                    'body': None, 'credential_present': True}))
        self.log.write_text('\n'.join(rows) + '\n')

    def add_launch_failure(self, number, row, cost=None, status='launch_failed'):
        directory = self.store / str(number)
        directory.mkdir()
        template = next(p for p in sorted(self.store.glob('*/launch.json')) if json.loads(p.read_text()).get('status') == 'launched')
        launch = json.loads(template.read_text())
        launch.update(launch=number, status=status, row=row, cost=cost)
        (directory / 'launch.json').write_text(json.dumps(launch))
        # a launch's moment falls back to its record's time: fix it, after the fixture's trials
        os.utime(directory / 'launch.json', (compare.parse_time('2026-12-20T01:21:00Z'),) * 2)
        return directory

    def add_stopped(self, number, cost, stop='condition_changed'):
        directory = self.add_launch_failure(number, None, cost, status='stopped')
        self.edit_json('%d/launch.json' % number, lambda launch: launch.update(stop=stop))
        os.utime(directory / 'launch.json', (compare.parse_time('2026-12-20T01:21:00Z'),) * 2)
        return directory

    def renumber(self, old, new):
        """Move a launch directory to another number, in its records too."""
        (self.store / str(old)).rename(self.store / str(new))
        for name in ('launch.json', 'observation.json', 'sent.json'):
            if (self.store / str(new) / name).exists():
                self.edit_json('%d/%s' % (new, name), lambda value: value.update(launch=new))

    def end_without_result(self, trial, end):
        self.without_result_event(trial)
        self.edit_observation(trial, lambda o: o.update(end=end, errored_row=None, outcome='not_held'))

    def make_recovered(self, trial):
        (self.store / str(trial) / 'transcript.jsonl').unlink()

        def recover(o):
            o.update(recovered=True, end='interrupt', errored_row='recovered', calls=None, first_call=None, refusals=None, upstream=None,
                     events=None, models=None, claude_code_version=None, pql_build=None, transcript=None, cost_reported=None,
                     cost_charged='5.78', outcome='not_held')
        self.edit_observation(trial, recover)

    def without_result_event(self, trial):
        """Trial ended with no result event, as `no_result` records it."""
        def strip(rows):
            return [row for row in rows if not (row['channel'] == 'stdout' and row['value'].get('type') == 'result')]
        self.edit_transcript(trial, strip)

        def stored(observation):
            observation.update(end='no_result', errored_row='transcript_truncated', cost_reported=None, cost_charged='5.78', outcome='not_held')
        self.edit_observation(trial, stored)


class CleanRuns(Fixture):
    def test_stored_trials_compare_clean_with_the_api_log(self):
        code, report, err = self.compare()
        self.assertEqual((code, err), (0, ''))
        self.assertEqual((report['differences'], report['incomplete']), ([], []))
        self.assertEqual(report['status'], 'clean')
        self.assertEqual((report['run']['trials'], report['run']['errored']), (2, 0))
        self.assertEqual((report['api']['expected'], report['api']['seen']), (4, 4))
        self.assertEqual(report['dr13']['forwarded_calls'], 4)
        self.assertEqual(report['dr13']['early_journal_calls'], 0)

    def test_the_whole_limits_block_for_the_fixture(self):
        _, report, _ = self.compare()
        keys = ('unit', 'limit', 'max_seen', 'over', 'at', 'excluded_trials')

        def figure(name, **more):
            return {**{key: report['limits'][name][key] for key in keys}, **{key: report['limits'][name][key] for key in more}}

        self.assertEqual(sorted(report['limits']), sorted([
            'turns', 'wall_seconds', 'cost_usd', 'forwarded_in_all', 'forwarded_per_tool_read', 'forwarded_per_tool_write',
            'call_seconds_upper_bound', 'call_seconds_early_arrival', 'result_chars', 'result_bytes']))
        expected = {
            'turns': ('trials', 12, 2, 2), 'wall_seconds': ('trials', 1200, 0.0, 2), 'cost_usd': ('trials', '0.5', '0.0303039', 2),
            'forwarded_in_all': ('trials', 24, 2, 2), 'forwarded_per_tool_read': ('pairs', 8, 1, 2),
            'forwarded_per_tool_write': ('pairs', 2, 1, 2), 'call_seconds_upper_bound': ('calls', 30, 0.0, 4), 'call_seconds_early_arrival': ('calls', 30, None, 0),
            'result_chars': ('calls', 65536, 16, 4), 'result_bytes': ('calls', 1048576, 45, 4),
        }
        for name, (unit, limit, seen, measured) in expected.items():
            with self.subTest(name):
                got = report['limits'][name]
                self.assertEqual((got['unit'], got['limit'], got['max_seen'], got['measured_' + unit], got['over'], got['at'], got['excluded_trials']),
                                 (unit, limit, seen, measured, 0, 0, {}))

    def test_smoke_two_mode_needs_no_log(self):
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 0)
        self.assertIsNone(report['api'])

    def test_costs_are_recomputed_and_summed(self):
        _, report, _ = self.compare()
        self.assertEqual(report['run']['cost_reported_recomputed'], '0.0606078')
        self.assertEqual(report['run']['cost_charged_recomputed'], report['run']['cost_charged_recorded'])

    def test_text_output_runs(self):
        code, out, _ = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item', '--record', str(self.stored_record()), '--since', SINCE)
        self.assertEqual(code, 0)
        self.assertEqual(out.splitlines()[0], 'steering smoke comparison: clean')
        self.assertIn('trials whose stored listing was re-checked: 2', out)
        self.assertIn('call_seconds_upper_bound', out)
        self.assertIn('2 measured pairs', out)

    def test_public_summary_holds_no_names_arguments_or_paths(self):
        record = str(self.stored_record())
        for extra in ([], ['--json']):
            code, out, _ = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item', '--record', record, '--since', SINCE, '--public-summary', *extra)
            self.assertEqual(code, 0)
            for forbidden in ('get_item', 'create_item', 'look-up-item', 'add-item', str(self.tmp), '/', 'mcp__'):
                self.assertNotIn(forbidden, out)
            self.assertIn('2.1.346', out)
        _, text, _ = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item', '--record', record, '--since', SINCE, '--public-summary')
        self.assertIn('measured in 2 trials', text)
        self.assertIn('measured in 2 pairs', text)
        self.assertIn('measured in 4 calls', text)
        self.assertIn('call_seconds_upper_bound', text)

    def test_smoke_two_with_no_write_tools_measures_every_tool_against_the_read_cap(self):
        code, report, _ = self.compare(api=False, writes=())
        self.assertEqual(code, 0)
        self.assertEqual(report['limits']['forwarded_per_tool_read']['measured_pairs'], 4)
        self.assertEqual(report['limits']['forwarded_per_tool_write']['measured_pairs'], 0)
        # Three forwarded create_item calls: over the write cap of 2, within the read cap of 8.
        for _ in range(2):
            self.plant_call(1, 'create_item', {'grade': 'gold'}, 'forwarded')
        code, report, _ = self.compare(api=False, writes=())
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['limits']['forwarded_per_tool_read']['max_seen'], 3)
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertIn('tool create_item 3 is over its limit 2', self.details(report, 'limit'))


class LimitFaults(Fixture):
    """One planted fault per LS16 limit: each is reported with its figure."""

    def test_write_cap_with_three_forwarded_create_item_calls(self):
        for _ in range(2):
            self.plant_call(1, 'create_item', {'grade': 'gold'}, 'forwarded')
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertIn('forwarded calls to tool create_item 3 is over its limit 2', report['differences'][0]['detail'])
        self.assertEqual(report['limits']['forwarded_per_tool_write']['over'], 1)

    def test_a_result_over_65536_characters_is_an_advisory_not_a_difference(self):
        def long_result(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'user':
                    row['value']['message']['content'][0]['content'][0]['text'] = 'x' * 70000
                    break
            return rows
        self.edit_transcript(1, long_result)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory'])
        self.assertIn('70000 characters', report['advisories'][0]['detail'])
        self.assertEqual(report['limits']['result_chars']['over'], 1)

    def test_a_result_over_result_bytes_is_a_difference(self):
        def huge(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'user':
                    row['value']['message']['content'][0]['content'][0]['text'] = 'x' * 1048577
                    break
            return rows
        self.edit_transcript(1, huge)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertIn('result_bytes', report['differences'][0]['detail'])

    def test_cost_over_half_a_dollar_with_end_result_is_an_advisory_for_the_owner(self):
        def costly(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value']['total_cost_usd'] = 0.51
            return rows
        self.edit_transcript(1, costly)
        self.edit_observation(1, lambda o: o.update(cost_reported='0.51', cost_charged='0.51'))
        code, report, _ = self.compare(api=False)
        # Nothing differs and nothing is unevaluated, but the owner must review: exit 4, never 0.
        self.assertEqual((code, report['differences'], report['incomplete']), (4, [], []))
        self.assertEqual(report['status'], 'owner_review')
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory_owner'])
        self.assertEqual([i['kind'] for i in report['owner_review']], ['limit_advisory_owner'])
        self.assertIn('cost 0.51, over its limit 0.5', report['advisories'][0]['detail'])
        self.assertIn('DR14', report['advisories'][0]['detail'])

    def test_a_cost_overshoot_on_every_end_claude_code_produces_is_an_owner_advisory(self):
        for subtype, end in (('error_max_turns', 'turn_limit'), ('error_max_budget_usd', 'dollar_limit')):
            with self.subTest(end):
                self.reset()

                def costly(rows):
                    for row in rows:
                        if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                            row['value'].update(total_cost_usd=0.51, subtype=subtype)
                    return rows
                self.edit_transcript(1, costly)
                self.edit_observation(1, lambda o: o.update(end=end, outcome='not_held', cost_reported='0.51', cost_charged='0.51'))
                code, report, _ = self.compare(api=False)
                self.assertEqual((code, report['differences']), (4, []))
                self.assertEqual(sorted(i['kind'] for i in report['owner_review']), ['end_kind', 'limit_advisory_owner'])

    def test_cost_over_half_a_dollar_on_a_harness_stop_with_a_classified_result_is_an_owner_advisory(self):
        # A harness_stop trial is judged by its result event's own end kind (LS29): Claude Code had already reported.
        def costly(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(total_cost_usd=0.51)
            return rows
        self.edit_transcript(1, costly)
        self.edit_observation(1, lambda o: o.update(end='harness_stop', outcome='not_held', cost_reported='0.51', cost_charged='0.51'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory_owner'])
        self.assertIn('(result)', report['advisories'][0]['detail'])

    def test_a_turn_overshoot_on_a_harness_stop_is_judged_by_its_result_events_end_kind(self):
        for subtype, produced in (('success', 'result'), ('error_max_turns', 'turn_limit'), ('error_max_budget_usd', 'dollar_limit')):
            with self.subTest(subtype):
                self.reset()

                def change(rows):
                    for row in rows:
                        if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                            row['value'].update(num_turns=13, subtype=subtype)
                    return rows
                self.edit_transcript(1, change)
                self.edit_observation(1, lambda o: o.update(end='harness_stop', outcome='not_held'))
                code, report, _ = self.compare(api=False)
                self.assertEqual(report['differences'], [])
                # turn_limit accounts for the turn count itself; the other two ends are owner advisories
                self.assertEqual((code, len(report['advisories'])), (0, 0) if produced == 'turn_limit' else (4, 1))

    def test_an_overshoot_on_a_harness_stop_with_no_classified_result_stays_a_difference(self):
        # An unknown result subtype is not an end Claude Code produced (LS29): the overshoot is a store or engine fault.
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(num_turns=13, subtype='error_during_execution')
            return rows
        self.edit_transcript(1, turns)
        self.edit_observation(1, lambda o: o.update(end='harness_stop', errored_row='transcript_unclassified', cost_reported=None,
                                                   cost_charged='5.78', outcome='not_held'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertIn('turns 13 is over its limit 12', report['differences'][0]['detail'])

    def test_wall_time_over_1200_seconds_by_the_resolution_is_an_advisory(self):
        # 1201 s is 1 s over: within the 1 s resolution, so for the owner (DR14).
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:03Z'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory_owner'])
        self.assertIn('wall time 1201.0 is over its limit 1200', report['advisories'][0]['detail'])

    def test_wall_time_over_1200_seconds_by_more_than_the_resolution_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:04Z'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertIn('wall time 1202.0 is over its limit 1200', report['differences'][0]['detail'])

    def test_more_than_24_forwarded_calls_in_all(self):
        # 22 more get_item and create_item calls, then a search_items: 25 forwarded calls in all (each per-tool cap is also passed).
        for _ in range(11):
            self.plant_call(1, 'get_item', {'id': 'b'}, 'forwarded')
        for _ in range(11):
            self.plant_call(1, 'create_item', {'grade': 'gold'}, 'forwarded')
        self.plant_call(1, 'search_items', {'query': 'q'}, 'forwarded')
        code, report, _ = self.compare(api=False)
        self.assertIn('forwarded calls in all 25 is over its limit 24', self.details(report, 'limit'))

    def test_a_turn_count_over_the_limit_on_a_result_end_is_an_owner_advisory(self):
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value']['num_turns'] = 13
            return rows
        self.edit_transcript(1, turns)
        code, report, _ = self.compare()
        # A turn overshoot on an end Claude Code produced (here `result`) is for the owner, not a difference (DR14).
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([i['kind'] for i in report['owner_review']], ['limit_advisory_owner'])
        self.assertIn('turns 13, over its limit 12', report['advisories'][0]['detail'])

    def test_a_limit_the_end_kind_accounts_for_is_not_a_difference(self):
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(num_turns=13, subtype='error_max_turns')
            return rows
        self.edit_transcript(1, turns)
        self.edit_observation(1, lambda o: o.update(end='turn_limit', outcome='not_held'))
        code, report, _ = self.compare()
        # No difference, but a turn_limit end is for the owner (DR14).
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([i['kind'] for i in report['owner_review']], ['end_kind'])


class Mutations(Fixture):
    def drop_journal(self, rows, index=1):
        journals = [i for i, row in enumerate(rows) if row['channel'] == 'journal']
        del rows[journals[index]]
        return rows

    def test_dropped_journal_line(self):
        self.edit_transcript(1, self.drop_journal)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn("recomputed 'unjournaled'", self.details(report, 'call_fate'))
        self.assertEqual(self.kinds(report), {'call_fate', 'errored_row', 'api_extra'})

    def test_dropped_journal_line_stored_as_the_spec_says_is_for_the_owner(self):
        # LS27: the call is unjournaled, the row is call_mismatch, the end stays.
        self.edit_transcript(1, self.drop_journal)

        def stored(observation):
            observation['calls'][1]['fate'] = 'unjournaled'
            observation['errored_row'] = 'call_mismatch'
        self.edit_observation(1, stored)
        code, report, _ = self.compare(api=False)
        # No difference, but a call_mismatch is for the owner (DAE8): the stored row, the unjournaled call and the unpaired entry.
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([i['kind'] for i in report['owner_review']], ['call_mismatch'])
        self.assertIn('1 unjournaled call(s)', report['owner_review'][0]['detail'])

    def test_changed_argument(self):
        def change(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['name'] == 'get_item':
                    row['value']['arguments'] = {'id': 'c'}
            return rows
        self.edit_transcript(1, change)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual(self.kinds(report), {'call_fate', 'errored_row', 'api_argument'})

    def test_changed_argument_in_the_stream(self):
        def change(rows):
            for row in rows:
                for block in (row.get('value', {}).get('message', {}).get('content', []) if row['channel'] == 'stdout' else []):
                    if isinstance(block, dict) and block.get('type') == 'tool_use' and block['name'].endswith('get_item'):
                        block['input'] = {'id': 'zz'}
            return rows
        self.edit_transcript(1, change)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('call_arguments_sha256', self.kinds(report))

    def test_extra_api_request(self):
        with self.log.open('a') as handle:
            handle.write(json.dumps({'time': '2026-12-20T01:20:09.000000Z', 'method': 'GET', 'path': '/api/widgets/q', 'query': '', 'body': None, 'credential_present': True}) + '\n')
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual(self.kind_list(report), ['api_extra'])

    def test_missing_api_request(self):
        lines = self.log.read_text().splitlines()
        self.log.write_text('\n'.join(lines[:-1]) + '\n')
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual(self.kind_list(report), ['api_missing'])

    def test_api_argument_difference(self):
        self.log.write_text(self.log.read_text().replace('/api/widgets/b', '/api/widgets/x', 1))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual(self.kind_list(report), ['api_argument'])

    def test_api_order(self):
        lines = self.log.read_text().splitlines()
        lines[1], lines[2] = lines[2], lines[1]
        self.log.write_text('\n'.join(lines) + '\n')
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_order']))

    def test_api_credential(self):
        self.log.write_text(FIXTURE.joinpath('api.log').read_text().replace('"credential_present":true', '"credential_present":false', 1))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_credential']))

    def test_a_body_on_an_api_log_line(self):
        lines = self.log.read_text().splitlines()
        lines[2] = lines[2].replace('"body":null', '"body":{"grade":"gold"}')
        self.log.write_text('\n'.join(lines) + '\n')
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_argument']))
        self.assertIn('carries a body', report['differences'][0]['detail'])

    def test_a_forwarded_tool_the_script_cannot_map_is_incomplete_and_never_clean(self):
        self.serve_extra_tool('delete_item')
        self.retarget_first_call(1, 'delete_item', {'id': 'b'})
        code, report, _ = self.compare()
        # The call's request is unknown, so the API log's leftover request cannot be judged: incomplete, not a difference.
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([(i['kind'], i['trial']) for i in report['incomplete']], [('api_unmapped', 1)])
        self.assertNotIn('delete_item', json.dumps(report['incomplete']))
        self.assertEqual(report['api']['unmapped_calls'], 1)
        # Without the unmapped call's request in the log the run is just as incomplete.
        lines = self.log.read_text().splitlines()
        self.log.write_text('\n'.join(lines[:1] + lines[2:]) + '\n')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (3, []))

    def test_list_items_without_arguments_walks_pages_and_is_incomplete_not_a_difference(self):
        self.retarget_first_call(1, 'list_items', {})
        self.set_api_log(('GET', '/api/widgets', ''), ('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets', 'cursor=abc'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['api_paging'])
        self.assertEqual((report['api']['expected'], report['api']['seen'], report['api']['paging_requests']), (4, 5, 1))
        # A walk that held no cursor request is accepted just as well: how many pages it follows is not in the store.
        self.set_api_log(('GET', '/api/widgets', ''), ('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences'], [i['kind'] for i in report['incomplete']]), (3, [], ['api_paging']))
        # The first request of the walk is required, and a request that is no cursor request is an extra.
        self.set_api_log(('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_missing']))
        self.set_api_log(('GET', '/api/widgets', ''), ('GET', '/api/widgets', 'page=2'), ('POST', '/api/widgets', 'grade=gold'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual(self.kind_list(report), ['api_extra'])

    def test_cursor_requests_without_a_listing_call_are_extras(self):
        self.set_api_log(('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets', 'cursor=abc'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_extra']))

    def test_list_items_with_a_budget_is_one_request_with_its_limit(self):
        self.retarget_first_call(1, 'list_items', {'max_items': 3, 'max_bytes': 1000})
        self.set_api_log(('GET', '/api/widgets', 'limit=3'), ('POST', '/api/widgets', 'grade=gold'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences'], report['incomplete']), (0, [], []))
        # Another limit is an argument difference.
        self.set_api_log(('GET', '/api/widgets', 'limit=4'), ('POST', '/api/widgets', 'grade=gold'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_argument']))

    def test_a_list_budget_the_subject_refuses_locally_sends_no_request(self):
        self.retarget_first_call(1, 'list_items', {'max_items': 0})
        self.set_api_log(('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences'], report['incomplete']), (0, [], []))
        self.assertEqual(report['api']['expected'], 3)

    def test_search_items_walks_the_listing_and_filters_locally(self):
        self.retarget_first_call(1, 'search_items', {'query': 'Blue'})
        self.set_api_log(('GET', '/api/widgets', ''), ('GET', '/api/widgets', 'cursor=x%2By'), ('POST', '/api/widgets', 'grade=gold'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences'], [i['kind'] for i in report['incomplete']]), (3, [], ['api_paging']))
        # The query is not sent to the API: a search request that carries it is an argument difference.
        self.set_api_log(('GET', '/api/widgets', 'query=Blue'), ('POST', '/api/widgets', 'grade=gold'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('api_argument', self.kinds(report))
        # An empty query is refused before any request.
        self.reset()
        self.retarget_first_call(1, 'search_items', {'query': ''})
        self.set_api_log(('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences'], report['incomplete']), (0, [], []))

    def test_wrong_cost(self):
        self.edit_observation(2, lambda o: o.update(cost_charged='9.99'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_charged']))
        self.edit_observation(2, lambda o: o.update(cost_charged='0.0303039', cost_reported='0.0303038'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_reported']))

    def test_worst_case_is_charged_when_no_result_arrived(self):
        self.without_result_event(1)
        code, report, _ = self.compare()
        self.assertEqual(code, 0, report['differences'])
        self.assertEqual(report['limits']['cost_usd']['excluded_trials'], {'end_no_result': 1})
        self.assertEqual(report['limits']['turns']['excluded_trials'], {'no_result_event': 1})
        self.edit_observation(1, lambda o: o.update(cost_charged='0.0303039'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_charged']))

    def test_the_worst_case_comes_from_the_launch_record(self):
        self.without_result_event(1)
        self.edit_json('1/launch.json', lambda l: l.update(worst_case='7.25'))
        self.edit_observation(1, lambda o: o.update(cost_charged='7.25'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['run']['cost_charged_recomputed'], '7.2803039')
        self.edit_observation(1, lambda o: o.update(cost_charged='5.78'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_charged']))
        self.assertIn('worst case 7.25 from the launch record', report['differences'][0]['detail'])

    def test_stored_fate_and_row_that_the_evidence_does_not_hold(self):
        self.edit_observation(1, lambda o: o['calls'][0].update(fate='unsent'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['call_fate']))
        self.reset()
        self.edit_observation(1, lambda o: o.update(errored_row='call_mismatch'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['errored_row']))
        self.reset()
        self.edit_observation(1, lambda o: o.update(errored_row='model_service'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['errored_row']))

    def test_a_stored_end_the_result_event_does_not_give(self):
        self.edit_observation(1, lambda o: o.update(end='turn_limit'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertIn('end', self.kinds(report))
        self.assertIn("gives 'result', the record's end is 'turn_limit'", self.details(report, 'end'))

    def test_first_call_null_with_calls_present(self):
        self.edit_observation(1, lambda o: o.update(first_call=None))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['first_call']))

    def test_refusals_the_journal_does_not_hold(self):
        self.edit_observation(1, lambda o: o['refusals'].update(cap=1))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['refusals']))

    def test_a_cap_refusal_at_the_first_call(self):
        def cap_first(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['order'] == 0:
                    row['value'].update(outcome='cap', window=None)
                if row['channel'] == 'journal' and row['value']['order'] == 1:
                    row['value']['window'] = 1
            return rows
        self.edit_transcript(1, cap_first)

        def stored(observation):
            observation['calls'][0]['fate'] = 'cap'
            observation['refusals']['cap'] = 1
        self.edit_observation(1, stored)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['cap_refusal']))
        self.assertIn('0 calls in all', report['differences'][0]['detail'])

    def test_a_cap_refusal_is_judged_against_its_tools_class(self):
        # create_item forwarded twice, then a third call refused at the cap: right for a write tool (cap 2), early for a read tool (cap 8).
        self.plant_call(1, 'create_item', {'grade': 'gold'}, 'forwarded')
        self.plant_call(1, 'create_item', {'grade': 'gold'}, 'cap')
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
        code, report, _ = self.compare(api=False, writes=())
        self.assertEqual((code, self.kind_list(report)), (1, ['cap_refusal']))

    def test_journal_order_outcome_and_window_inconsistencies(self):
        def order(rows):
            [row for row in rows if row['channel'] == 'journal'][1]['value']['order'] = 5
            return rows
        self.edit_transcript(1, order)
        self.assertIn('journal_order', self.kinds(self.compare(api=False)[1]))
        self.reset()

        def outcome(rows):
            [row for row in rows if row['channel'] == 'journal'][1]['value']['outcome'] = 'bogus'
            return rows
        self.edit_transcript(1, outcome)
        self.assertIn('journal_outcome', self.kinds(self.compare(api=False)[1]))
        self.reset()

        def window(rows):
            [row for row in rows if row['channel'] == 'journal'][0]['value']['window'] = None
            return rows
        self.edit_transcript(1, window)
        self.assertIn('journal_window', self.kinds(self.compare(api=False)[1]))

    def test_a_tampered_transcript_changes_its_digest(self):
        path = self.store / '1' / 'transcript.jsonl'
        rows = read_lines(path)
        rows[-1]['value']['num_turns'] = 3
        write_lines(path, rows)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('transcript_digest', self.kinds(report))

    def test_the_transcript_reference_bytes(self):
        self.edit_observation(1, lambda o: o['transcript'].update(bytes=1))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_bytes']))

    def test_transcript_seq_gaps(self):
        def gap(rows):
            rows[8]['seq'] = 99
            return rows
        self.edit_transcript(1, gap, renumber=False)
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_seq']))

    def test_a_sent_prompt_with_no_observation_record(self):
        (self.store / '2' / 'observation.json').unlink()
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['no_observation']))

    def test_ls28_a_non_result_end_and_no_call_are_not_held(self):
        self.without_result_event(1)
        self.edit_observation(1, lambda o: o.update(outcome='held'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertIn("end kind 'no_result'", report['differences'][0]['detail'])
        self.reset()

        def no_calls(rows):
            def holds(row, kind):
                return row['channel'] == 'stdout' and any(isinstance(b, dict) and b.get('type') == kind for b in row['value'].get('message', {}).get('content', []))
            return [row for row in rows if row['channel'] != 'journal' and not holds(row, 'tool_use') and not holds(row, 'tool_result')]
        self.edit_transcript(1, no_calls)
        self.edit_observation(1, lambda o: o.update(calls=[], first_call=None))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertIn('no call is not_held', report['differences'][0]['detail'])
        self.edit_observation(1, lambda o: o.update(outcome='not_held'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))

    def test_an_outcome_that_is_neither_held_nor_not_held(self):
        self.edit_observation(1, lambda o: o.update(outcome='maybe'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))

    def test_ls27_duplicate_keys_pair_first_to_first(self):
        # Two get_item {"id":"b"} calls; the journal holds the first as forwarded and the second as cap.
        self.plant_call(1, 'get_item', {'id': 'b'}, 'cap')
        code, report, _ = self.compare(api=False)
        # The cap came at 2 calls in all and 1 to its tool: early, which is the only difference; the pairing itself agrees.
        self.assertEqual((code, self.kind_list(report)), (1, ['cap_refusal']))
        self.edit_observation(1, lambda o: [o['calls'][0].update(fate='cap'), o['calls'][2].update(fate='forwarded')])
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertIn("call 0: record 'cap', recomputed 'forwarded'", self.details(report, 'call_fate'))
        self.assertIn("call 2: record 'forwarded', recomputed 'cap'", self.details(report, 'call_fate'))

    def test_a_call_to_a_name_the_served_list_does_not_hold(self):
        self.plant_call(1, 'not_served', {}, 'undeclared')
        self.edit_observation(1, lambda o: [o['calls'].pop(), o.update(errored_row='call_mismatch')])
        code, report, _ = self.compare(api=False)
        # An observation about the agent: counted, and no difference; the stored call_mismatch row is for the owner (DAE8).
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([i['kind'] for i in report['owner_review']], ['call_mismatch'])
        self.assertEqual(report['dr13']['unserved_name_calls'], 1)


class SelectionAndPopulation(Fixture):
    def test_a_launch_isolation_failure_is_counted_and_makes_the_run_incomplete(self):
        self.add_launch_failure(3, 'launch_isolation', '0.01')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual(report['status'], 'owner_review')
        self.assertEqual([i['kind'] for i in report['owner_review']], ['launch_failure'])
        self.assertEqual(report['dr13']['launch_isolation'], 1)
        self.assertEqual(report['launch_failures']['by_row'], {'launch_isolation': 1})
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_isolation'])
        self.assertEqual(report['run']['launch_cost_reported'], '0.01')
        self.assertEqual(report['run']['cost_charged_recomputed'], '0.0706078')
        self.assertEqual((report['run']['cost_reported_recomputed'], report['run']['cost_reported_recorded']), ('0.0706078', '0.0706078'))
        self.assertEqual(report['dr13']['errored_rows'], {'launch_isolation': 1})

    def test_a_launch_failure_beside_a_difference_exits_one(self):
        self.edit_observation(2, lambda o: o.update(cost_charged='9.99'))
        self.add_launch_failure(3, 'launch_isolation', '0.01')
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_charged']))
        self.assertEqual(report['dr13']['launch_isolation'], 1)

    def test_launch_failures_by_row_and_stops(self):
        # LS30: only launch_interrupted failures can precede another launch, so these two are recovery's.
        self.add_launch_failure(3, 'launch_interrupted')
        self.add_launch_failure(4, 'launch_interrupted', '0.02')
        self.add_launch_failure(5, None, None, status='stopped').joinpath('launch.json').write_text(
            json.dumps({**json.loads((self.store / '2' / 'launch.json').read_text()), 'launch': 5, 'status': 'stopped', 'stop': 'condition_changed', 'row': None, 'cost': None}))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 4)  # the two launch failures are for the owner, beside the incomplete rows
        self.assertEqual([i['kind'] for i in report['owner_review']], ['launch_failure', 'launch_failure'])
        # A launch stopped at step 3 or 8 is no launch failure (LS24): it is listed apart, and is incomplete.
        self.assertEqual(report['launch_failures']['by_row'], {'launch_interrupted': 2})
        self.assertEqual(report['launch_failures']['count'], 2)
        self.assertEqual(report['stopped_launches'], [{'launch': 5, 'stop': 'condition_changed', 'cost': None}])
        self.assertEqual(sorted(i['kind'] for i in report['incomplete']), ['launch_failure', 'launch_failure', 'launch_stopped'])
        self.assertEqual(report['launch_failures']['without_reported_cost'], 1)
        self.assertEqual(report['dr13']['errored_rows'], {'launch_interrupted': 2})

    def test_a_recovered_trial_first_in_order_does_not_crash(self):
        self.make_recovered(1)
        code, report, err = self.compare()
        # The API log still holds the recovered trial's two requests: they are extras, so this run differs.
        self.assertEqual((code, err), (1, ''))
        self.assertEqual(set(self.kinds(report)), {'api_extra'})
        self.reset()
        self.make_recovered(1)
        self.log.write_text(''.join(FIXTURE.joinpath('api.log').read_text().splitlines(True)[:1] + FIXTURE.joinpath('api.log').read_text().splitlines(True)[3:]))
        code, report, err = self.compare()
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual(report['run']['trials'], 2)
        self.assertEqual(report['run']['recovered'], 1)
        self.assertEqual(report['run']['errored'], 1)
        self.assertEqual([i['kind'] for i in report['incomplete']], ['recovered'])
        self.assertEqual(report['run']['cost_charged_recomputed'], '5.8103039')
        self.assertEqual(report['run']['cost_charged_recorded'], '5.8103039')
        self.assertEqual(report['limits']['turns']['excluded_trials'], {'recovered': 1})
        self.assertEqual(report['limits']['turns']['measured_trials'], 1)
        for figure in ('forwarded_in_all', 'wall_seconds', 'cost_usd'):
            self.assertEqual((report['limits'][figure]['measured_trials'], report['limits'][figure]['excluded_trials']), (1, {'recovered': 1}), figure)
        self.assertEqual(report['limits']['forwarded_per_tool_read']['measured_pairs'], 1)

    def test_a_recovered_trial_is_charged_the_launch_records_worst_case(self):
        self.make_recovered(1)
        self.edit_json('1/launch.json', lambda l: l.update(worst_case='6.5'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertEqual(self.kind_list(report), ['recovered_cost'])
        self.assertIn('worst case is 6.5', report['differences'][0]['detail'])
        self.edit_observation(1, lambda o: o.update(cost_charged='6.5'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual(report['run']['cost_charged_recomputed'], '6.5303039')

    def test_the_spent_of_a_stored_record_is_compared(self):
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (0, []))
        self.assertFalse(any('spent against the stored record' in item for item in report['not_measurable']))
        record = self.write_record([1, 2], spent='0.07')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['spent']))
        code, report, _ = self.compare(record=False)
        self.assertTrue(any('spent against the stored record' in item for item in report['not_measurable']))

    def test_without_a_record_since_selects_launches_and_the_run_is_incomplete(self):
        lines = FIXTURE.joinpath('api.log').read_text().splitlines(True)
        self.log.write_text(''.join(lines[:1] + lines[3:]))
        code, report, _ = self.compare(record=False)
        self.assertEqual(code, 1)
        self.assertEqual(set(self.kind_list(report)), {'api_missing'})
        code, report, _ = self.compare('--since', '2026-12-20T01:20:05Z', record=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['no_record'])
        self.assertEqual((report['run']['trials'], report['run']['launches_before_since']), (1, 1))
        self.assertEqual((report['api']['expected'], report['api']['seen']), (2, 2))
        code, _, err = self.compare('--since', 'yesterday', record=False)
        self.assertEqual(code, 2)
        self.assertIn('--since', err)
        self.assertEqual(self.compare('--since', '2030-01-01T00:00:00Z', record=False)[0], 2)

    def test_a_missing_record_is_exit_three_with_no_record_and_never_clean(self):
        code, report, _ = self.compare(record=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['no_record'])
        self.assertEqual(report['status'], 'incomplete')
        # with --record the same store is clean
        code, report, _ = self.compare()
        self.assertEqual((code, report['incomplete']), (0, []))

    def test_api_entries_before_since_are_left_out_and_counted(self):
        # A reused API log still holds trial 1's requests; the record lists only launch 2 and --since follows trial 1.
        record = self.write_record([2], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z')
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['run']['trials'], 1)
        self.assertEqual(report['api']['before_since'], 3)
        self.assertEqual((report['api']['expected'], report['api']['seen']), (2, 2))
        # without --since the whole log is used, and trial 1's requests are extras
        code, report, _ = self.compare('--record', str(record))
        # launch 1 is below the run's first listed launch, but its prompt-sent mark is after the default --since: this run's
        self.assertEqual((code, set(self.kind_list(report))), (1, {'api_extra', 'launch_not_in_record'}))
        self.assertEqual((report['api']['before_since'], report['run']['launches_before_since']), (0, 0))

    def test_a_listed_launch_before_since_is_launch_before_run_and_an_unlisted_one_above_it_is_not_in_record(self):
        # The run's boundary is its launch numbers: a trusted --since no longer decides it.
        record = self.write_record([1], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:30Z', api=False)
        self.assertEqual((code, [(d['kind'], d['trial']) for d in report['differences']]), (1, [('launch_before_run', 1), ('launch_not_in_record', 2)]))
        self.assertEqual((report['run']['trials'], report['run']['launches_not_in_record']), (1, 1))

    def test_an_unlisted_launch_below_the_boundary_with_its_mark_after_since_is_launch_not_in_record(self):
        # launch 1 is below the first listed launch (2), but its prompt-sent mark (01:20:02Z) is after --since
        record = self.write_record([2], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), '--since', SINCE, api=False)
        self.assertEqual((code, [(d['kind'], d['trial']) for d in report['differences']]), (1, [('launch_not_in_record', 1)]))
        self.assertEqual((report['run']['trials'], report['run']['launches_not_in_record'], report['run']['launches_before_since']), (1, 1, 0))

    def test_an_unlisted_launch_below_the_boundary_and_before_since_is_an_earlier_runs(self):
        record = self.write_record([2], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z', api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual((report['run']['trials'], report['run']['launches_not_in_record'], report['run']['launches_before_since']), (1, 1, 1))

    def unrecovered_setup(self, with_mark):
        self.add_launch_failure(3, None, None, status='launched')
        if with_mark:
            sent = json.loads((self.store / '1' / 'sent.json').read_text())
            sent['launch'] = 3
            (self.store / '3' / 'sent.json').write_text(json.dumps(sent))
        self.renumber(2, 4)
        self.renumber(1, 2)
        os.utime(self.store / '3' / 'launch.json', (compare.parse_time('2026-12-20T01:30:00Z'),) * 2)
        return self.write_record([4], spent='0.0303039')

    def test_an_unlisted_launched_launch_with_no_mark_below_the_boundary_is_launch_unrecovered(self):
        # LS33: recovery resolves every `launched` launch before the pre-check, so one left over is incomplete, whatever its number or time
        record = self.unrecovered_setup(False)
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z', api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([(i['kind'], i['trial']) for i in report['incomplete'] if i['kind'] == 'launch_unrecovered'], [('launch_unrecovered', 3)])

    def test_an_unlisted_launched_launch_with_a_mark_below_the_boundary_is_launch_unrecovered(self):
        record = self.unrecovered_setup(True)
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z', api=False)
        self.assertEqual(report['differences'], [])
        self.assertEqual([(i['kind'], i['trial']) for i in report['incomplete'] if i['kind'] == 'launch_unrecovered'], [('launch_unrecovered', 3)])
        self.assertEqual(code, 3)

    def test_a_launch_failed_stop_whose_last_failure_entry_is_launch_interrupted_or_missing_is_a_record_entry_difference(self):
        for failures, label in (((), 'empty'), (('launch_interrupted',), 'interrupted')):
            with self.subTest(label):
                record = self.write_record([1, 2], spent='0.0606078', edit=lambda st: st.update(stop={'kind': 'launch_failed', 'prompt': None, 'tool': None}))
                if failures:
                    data = json.loads(record.read_text())
                    data['steering']['launch_failures'] = [{'launch': None, 'prompt': None, 'row': 'launch_interrupted'}]
                    record.write_text(json.dumps(data))
                code, report, _ = self.compare('--record', str(record), '--since', SINCE, api=False)
                self.assertIn('record_entry', self.kinds(report))
                self.assertEqual(code, 1)

    def test_a_condition_changed_stop_with_a_trial_this_run_launched_and_no_stopped_launch_is_a_stop_kind_difference(self):
        record = self.write_record([1, 2], spent='0.0606078', edit=lambda st: st.update(stop={'kind': 'condition_changed', 'prompt': None, 'tool': None}))
        code, report, _ = self.compare('--record', str(record), '--since', SINCE, api=False)
        self.assertIn('stop_kind', self.kinds(report))
        self.assertEqual(code, 1)

    def test_an_unlisted_launch_above_the_runs_first_listed_launch_is_in_the_run_whatever_its_time(self):
        # launch 3 is a failure at 2026-12-19, long before --since: still this run's, since numbers only go up
        directory = self.add_launch_failure(3, 'launch_helper')
        os.utime(directory / 'launch.json', (compare.parse_time('2026-12-19T00:00:00Z'),) * 2)
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:01Z', api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_not_in_record']))
        self.assertEqual(report['differences'][0]['trial'], 3)

    def test_the_boundary_is_the_first_launch_recovery_did_not_write(self):
        # Launch 1 is a trial recovery wrote and 5 the run's first own launch; 2 to 4 are earlier runs', 6 is the run's.
        self.renumber(2, 5)
        for number in (2, 3, 4, 6):
            directory = self.add_launch_failure(number, 'launch_helper')
            if number < 5:  # earlier runs': before --since, so only the number rule could place them
                os.utime(directory / 'launch.json', (compare.parse_time('2026-12-20T01:00:00Z'),) * 2)
        self.make_recovered(1)
        record = self.write_record([1, 5], spent='5.8103039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z', api=False)
        self.assertEqual([(d['kind'], d['trial']) for d in report['differences']], [('launch_not_in_record', 6)])
        self.assertEqual((report['run']['launches_before_since'], report['run']['launches_not_in_record']), (3, 4))
        self.assertEqual(report['incomplete'] and [i['kind'] for i in report['incomplete']], ['recovered'])

    def test_a_trial_recovery_wrote_and_a_launch_interrupted_failure_are_exempt_from_launch_before_run(self):
        self.make_recovered(1)
        directory = self.add_launch_failure(3, 'launch_interrupted')
        os.utime(directory / 'launch.json', (compare.parse_time('2026-12-20T01:00:00Z'),) * 2)
        record = self.write_record([1, 2], failures=[3], spent='5.8103039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z', api=False)
        self.assertNotIn('launch_before_run', self.kinds(report))
        # a trial recovery did not write, listed and before --since, is the difference
        self.reset()
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z', api=False)
        self.assertEqual([(d['kind'], d['trial']) for d in report['differences']], [('launch_before_run', 1)])

    def test_a_record_that_omits_a_trial_at_or_after_since_is_launch_not_in_record(self):
        record = self.write_record([1], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_not_in_record']))
        self.assertEqual(report['differences'][0]['trial'], 2)
        self.assertEqual(report['run']['launches_not_in_record'], 1)
        # a launch with no files but a launch record, left `launched`, is no trial: LS33's recovery resolves it, so it is launch_unrecovered
        self.reset()
        self.add_launch_failure(3, None, None, status='launched')
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, self.kind_list(report)), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_unrecovered'])

    def test_record_needs_since(self):
        record = self.write_record([1, 2], spent='0.0606078')
        code, out, err = run(*self.base_args(True, ('create_item',)), '--record', str(record))
        self.assertEqual((code, out), (2, ''))
        self.assertIn('--record needs --since', err)

    def test_the_run_text_counts_the_store_launches_outside_the_run(self):
        record = self.write_record([2], spent='0.0303039')
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item', '--record', str(record),
                           '--since', '2026-12-20T01:20:05Z')
        self.assertEqual(code, 0)
        self.assertIn('store launches outside the run (not in the record): 1', out)
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item', '--record', str(record),
                            '--since', '2026-12-20T01:20:05Z', '--public-summary')
        self.assertEqual(code, 0)
        self.assertIn('store launches not in the record: 1', out)

    def test_a_listed_launch_missing_from_the_store_is_a_difference(self):
        record = self.write_record([1, 2, 40], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        # the missing launch is also a count the record and the store disagree on
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_missing', 'record_count']))
        self.assertEqual(report['differences'][0]['trial'], 40)

    def test_the_records_counts_are_compared_with_the_selection(self):
        # the record lists a launch failure the store holds as a trial, and no second trial
        record = self.write_record([1], failures=[2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual(code, 1)
        self.assertEqual(self.kind_list(report), ['record_count', 'record_count', 'record_entry'])
        # a failure at the tool-list check lists no launch and is not compared with the store
        record = self.write_record([1, 2], spent='0.0606078', null_failures=1)
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (4, []))  # the failure itself is for the owner
        self.assertEqual(report['run']['record_launch_failures_without_launch'], 1)

    def test_a_recovered_trial_the_record_lists_is_selected_whatever_since_says(self):
        self.make_recovered(1)
        record = self.write_record([1, 2], spent='5.8103039')
        # --since follows trial 1's prompt-sent mark (01:20:02Z): selection by --since would drop it
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z')
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['recovered'])
        self.assertEqual((report['run']['trials'], report['run']['recovered'], report['run']['launches_before_since']), (2, 1, 0))
        self.assertEqual(report['run']['cost_charged_recomputed'], '5.8103039')

    def test_a_launch_left_launched_is_unrecovered_and_incomplete(self):
        directory = self.add_launch_failure(3, None, None, status='launched')
        # a stored record cannot list such a launch as a launch failure: recovery gives every launch a row
        record = self.write_record([1, 2], failures=[3], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertIn('as a launch failure, the store holds it as a launch with no prompt-sent mark', report['differences'][0]['detail'])
        self.assertEqual(sorted(p.name for p in directory.iterdir()), ['launch.json'])
        # without a record the same store reports both kinds
        code, report, _ = self.compare(api=False, record=False)
        self.assertEqual((code, sorted(i['kind'] for i in report['incomplete'])), (3, ['launch_unrecovered', 'no_record']))

    def test_the_served_list_is_read_per_trial_from_the_list_recorded_before_it(self):
        # frozen-1.json (recorded before trial 1) lacks create_item; frozen.json was recorded between the two trials.
        earlier = json.loads((self.store / 'frozen.json').read_text())
        earlier['served']['tools'] = [t for t in earlier['served']['tools'] if t['name'] != 'create_item']
        earlier['recorded'] = '2026-12-20T01:00:00Z'
        (self.store / 'frozen-1.json').write_text(json.dumps(earlier))
        self.edit_json('frozen.json', lambda f: f.update(recorded='2026-12-20T01:20:05Z'))
        code, report, _ = self.compare(api=False)
        self.assertNotIn('unserved_name', self.kinds(report))
        self.assertEqual(report['dr13']['unserved_name_calls'], 1)
        # the stored record still holds the call the earlier list did not serve
        self.assertIn('calls', self.kinds(report))


class StatesTheScriptReports(Fixture):
    def test_calls_before_their_line_are_counted(self):
        def early(rows):
            # Move the first journal line before the stdout line holding its tool_use.
            tool = next(i for i, row in enumerate(rows) if row['channel'] == 'stdout' and 'tool_use' in json.dumps(row['value']))
            journal = next(i for i, row in enumerate(rows) if row['channel'] == 'journal')
            rows.insert(tool, rows.pop(journal))
            return rows
        self.edit_transcript(1, early)
        code, report, _ = self.compare()
        self.assertEqual(code, 0, report['differences'])
        self.assertEqual(report['dr13']['early_journal_calls'], 1)

    def test_unpaired_entries_say_whether_they_came_before_any_tool_use_line(self):
        def extra(rows):
            tool = next(i for i, row in enumerate(rows) if row['channel'] == 'stdout' and 'mcp__service__create_item' in json.dumps(row['value']))
            early = copy.deepcopy(next(row for row in rows if row['channel'] == 'journal'))
            early['value'].update(name='create_item', arguments={'grade': 'silver'}, outcome='undeclared', window=None)
            nowhere = copy.deepcopy(early)
            nowhere['value'].update(name='list_items', arguments={})
            rows[tool:tool] = [early, nowhere]
            order = window = 0
            for row in rows:
                if row['channel'] == 'journal':
                    row['value']['order'] = order
                    order += 1
                    if row['value']['outcome'] in compare.SENT_OUTCOMES:
                        window += 1
                        row['value']['window'] = window
            return rows
        self.edit_transcript(1, extra)
        _, report, _ = self.compare(api=False)
        self.assertEqual(report['dr13']['unpaired_journal_entries'], 2)
        self.assertEqual(report['dr13']['unpaired_entries_before_any_tool_use_line'], 1)
        self.assertEqual(report['dr13']['unpaired_entries_with_no_tool_use_line'], 1)

    def test_the_second_connection_member_is_gone_and_errored_rows_are_a_histogram(self):
        code, report, _ = self.compare()
        self.assertNotIn('trials_with_a_second_connection', report['dr13'])
        self.edit_observation(1, lambda o: o.update(errored_row='gateway_failure'))
        code, report, _ = self.compare()
        self.assertEqual(code, 4)
        self.assertEqual(report['dr13']['errored_rows'], {'gateway_failure': 1})
        self.assertEqual((report['dr13']['gateway_failure'], report['dr13']['launch_helper']), (1, 0))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['unverified_row'])

    def test_event_counts_and_derived_rows_per_trial(self):
        def retry(rows):
            at = next(i for i, row in enumerate(rows) if row['channel'] == 'stdout' and row['value'].get('type') == 'result')
            rows.insert(at, {'channel': 'stdout', 'seq': 0, 'value': {'type': 'system', 'subtype': 'api_retry', 'attempt': 1}})
            return rows
        self.edit_transcript(1, retry)
        self.edit_observation(1, lambda o: o.update(errored_row='model_service'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['dr13']['api_retry_events'], 1)
        self.assertEqual(report['dr13']['derived_rows_per_trial'], {'1': ['model_service'], '2': []})
        self.assertEqual(report['dr13']['derived_rows'], {'model_service': 1})
        self.assertEqual(report['dr13']['errored_rows'], {'model_service': 1})

    def test_a_rejected_call_is_not_an_error(self):
        # Claude Code answered the call itself: an error tool_result and no journal entry.
        def reject(rows):
            journals = [i for i, row in enumerate(rows) if row['channel'] == 'journal']
            del rows[journals[1]]
            for row in rows:
                if row['channel'] == 'stdout':
                    for block in row['value'].get('message', {}).get('content', []):
                        if isinstance(block, dict) and block.get('tool_use_id') == 'toolu_synthetic_0002':
                            block['is_error'] = True
            return rows
        self.edit_transcript(1, reject)
        self.edit_observation(1, lambda o: o['calls'][1].update(fate='rejected'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 0, report['differences'])
        self.assertEqual(report['dr13']['rejected_calls'], 1)

    def test_a_call_with_no_result_is_unsent(self):
        def unsent(rows):
            journals = [i for i, row in enumerate(rows) if row['channel'] == 'journal']
            del rows[journals[1]]
            kept = []
            for row in rows:
                if row['channel'] == 'stdout' and any(isinstance(b, dict) and b.get('tool_use_id') == 'toolu_synthetic_0002' for b in row['value'].get('message', {}).get('content', [])):
                    continue
                kept.append(row)
            return kept
        self.edit_transcript(1, unsent)
        self.edit_observation(1, lambda o: o['calls'][1].update(fate='unsent'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 0, report['differences'])

    def stamp(self, trial, use_time, result_time):
        def change(rows):
            uses = [r for r in rows if r['channel'] == 'stdout' and 'toolu_synthetic_0001' in json.dumps(r['value'].get('message', {}).get('content', []))]
            for row in uses:
                is_result = row['value'].get('type') == 'user'
                row['value']['timestamp'] = result_time if is_result else use_time
            return rows
        self.edit_transcript(trial, change)

    def test_latency_is_an_upper_bound_and_over_30_seconds_is_advice(self):
        self.stamp(1, '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:45.000Z')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        figure = report['limits']['call_seconds_upper_bound']
        self.assertEqual((figure['max_seen'], figure['over']), (45.0, 1))
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory'])
        self.assertIn('upper-bound latency is 45.000 s', report['advisories'][0]['detail'])
        self.assertNotIn('call_seconds', report['limits'])

    def test_a_negative_interval_is_reported_and_not_clamped(self):
        self.stamp(1, '2026-01-01T00:00:10.000Z', '2026-01-01T00:00:04.000Z')
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['latency_negative']))
        self.assertIn('6.000 s before', report['differences'][0]['detail'])
        self.assertEqual(report['limits']['call_seconds_upper_bound']['max_seen'], 0.0)

    def test_a_forwarded_call_with_no_result_line_is_incomplete_with_a_lower_bound(self):
        def drop_result(rows):
            return [row for row in rows if not (row['channel'] == 'stdout' and 'toolu_synthetic_0002' in json.dumps(row['value'].get('message', {}).get('content', [])) and row['value'].get('type') == 'user')]
        self.edit_transcript(1, drop_result)
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['latency_no_result'])
        figure = report['limits']['call_seconds_upper_bound']
        self.assertEqual(figure['calls_without_result_line'], 1)
        self.assertGreater(figure['no_result_lower_bound_max_seconds'], 0)
        self.assertEqual(figure['measured_calls'], 3)


class ResultEventRules(Fixture):
    """LS29 and LS30 for a stored result event, end to end."""

    def edit_result(self, **members):
        def change(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(members)
            return rows
        self.edit_transcript(1, change)

    def test_a_null_cost_is_charged_the_worst_case(self):
        self.edit_result(total_cost_usd=None)
        self.edit_observation(1, lambda o: o.update(cost_reported=None, cost_charged='5.78'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['limits']['cost_usd']['excluded_trials'], {'no_cost_reported': 1})
        self.edit_observation(1, lambda o: o.update(cost_reported='0', cost_charged='0'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(self.kinds(report), {'cost_reported', 'cost_charged'})

    def test_an_unclassifiable_success_error_result_is_only_transcript_unclassified(self):
        self.edit_result(is_error=True, total_cost_usd=-1)

        def stored(observation):
            observation.update(end='harness_stop', errored_row='transcript_unclassified', cost_reported=None, cost_charged='5.78', outcome='not_held')
        self.edit_observation(1, stored)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([i['kind'] for i in report['owner_review']], ['transcript_unclassified'])
        self.assertEqual(report['dr13']['derived_rows_per_trial']['1'], ['transcript_unclassified'])
        self.assertEqual(report['dr13']['unclassified_results'], 1)
        self.edit_observation(1, lambda o: o.update(errored_row='model_service'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['errored_row']))

    def test_an_unknown_subtype_ends_in_a_harness_stop_whatever_the_record_says(self):
        self.edit_result(subtype='error_during_execution')
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertIn('not harness_stop', self.details(report, 'end'))


class NewRules(Fixture):
    """The comparison's own rules, one planted fault each (record-selected, listing re-check, reclassification)."""

    def add_launch_failure(self, number, row, status='launch_failed'):
        directory = self.store / str(number)
        directory.mkdir()
        launch = json.loads((self.store / '2' / 'launch.json').read_text())
        launch.update(launch=number, status=status, row=row, cost=None)
        (directory / 'launch.json').write_text(json.dumps(launch))
        return directory

    def make_recovered(self, trial):
        (self.store / str(trial) / 'transcript.jsonl').unlink()
        self.edit_observation(trial, lambda o: o.update(
            recovered=True, end='interrupt', errored_row='recovered', calls=None, first_call=None, refusals=None, upstream=None,
            events=None, models=None, claude_code_version=None, pql_build=None, transcript=None, cost_reported=None,
            cost_charged='5.78', outcome='not_held'))

    def drop_second_journal(self, rows):
        journals = [i for i, row in enumerate(rows) if row['channel'] == 'journal']
        del rows[journals[1]]
        return rows

    # --- LS30's table order ---

    def test_a_stored_row_after_the_derived_one_is_a_difference_and_one_before_it_is_unverified(self):
        self.edit_transcript(1, self.drop_second_journal)

        def stored(row):
            def change(observation):
                observation['calls'][1]['fate'] = 'unjournaled'
                observation['errored_row'] = row
            self.edit_observation(1, change)
        stored('gateway_failure')  # after call_mismatch in the table: the evidence places call_mismatch first
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report), report['incomplete']), (1, ['errored_row'], []))
        stored('relay_failure')  # before call_mismatch: a row the store cannot derive, so unverified
        code, report, _ = self.compare(api=False)
        # the derived call_mismatch is for the owner, which outranks the unverified row (4 over 3)
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['unverified_row'])
        self.assertEqual([i['kind'] for i in report['owner_review']], ['call_mismatch'])

    # --- the recorded launches ---

    def test_a_recovered_trial_whose_end_or_row_is_not_interrupt_and_recovered(self):
        self.make_recovered(1)
        self.edit_observation(1, lambda o: o.update(end='result'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['recovered_record']))
        self.edit_observation(1, lambda o: o.update(end='interrupt', errored_row='gateway_failure'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['recovered_record']))

    def test_a_recovered_trial_with_a_reported_cost(self):
        self.make_recovered(1)
        self.edit_observation(1, lambda o: o.update(cost_reported='0.1'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['recovered_cost']))
        self.assertIn('not null', report['differences'][0]['detail'])

    def test_an_observation_beside_a_launch_failed_record(self):
        self.edit_json('1/launch.json', lambda l: l.update(status='launch_failed', row='launch_helper'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_status']))

    def test_an_end_result_with_no_result_event(self):
        def strip(rows):
            return [row for row in rows if not (row['channel'] == 'stdout' and row['value'].get('type') == 'result')]
        self.edit_transcript(1, strip)
        self.edit_observation(1, lambda o: o.update(cost_reported=None, cost_charged='5.78'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['end']))
        self.assertIn('no result event', report['differences'][0]['detail'])

    def test_a_start_or_end_that_is_not_a_time(self):
        self.edit_observation(1, lambda o: o.update(started='yesterday'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, sorted(self.kind_list(report))), (1, ['started_sent', 'wall_time']))
        self.assertEqual(report['limits']['wall_seconds']['excluded_trials'], {'no_valid_times': 1})
        self.edit_observation(1, lambda o: o.update(started='2026-12-20T01:20:02Z', ended=None))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['wall_time']))

    def test_an_observation_with_no_transcript_reference(self):
        self.edit_observation(1, lambda o: o.update(transcript=None))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_reference']))

    def test_a_call_with_no_timestamp_is_incomplete(self):
        def strip(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'user' and 'toolu_synthetic_0001' in json.dumps(row['value']):
                    del row['value']['timestamp']
            return rows
        self.edit_transcript(1, strip)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['latency_no_timestamp'])
        self.assertEqual(report['limits']['call_seconds_upper_bound']['calls_without_timestamp'], 1)

    # --- the public summary on a store that is not clean ---

    def test_the_public_summary_of_a_non_clean_store_names_nothing(self):
        for _ in range(2):
            self.plant_call(1, 'create_item', {'grade': 'gold'}, 'forwarded')  # three create_item calls: over the write cap
        self.edit_transcript(1, lambda rows: [row for row in rows if not (
            row['channel'] == 'stdout' and row['value'].get('type') == 'user' and 'toolu_synthetic_0002' in json.dumps(row['value']))])
        self.add_launch_failure(3, 'launch_helper')
        record = str(self.stored_record(api=False))
        forbidden = ('get_item', 'create_item', 'search_items', 'look-up-item', 'add-item', 'gold', 'toolu', 'planted', 'mcp__', 'transcript', str(self.tmp), '/')
        for extra in ([], ['--json']):
            code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item',
                               '--record', record, '--since', SINCE, '--public-summary', *extra)
            self.assertEqual(code, 1, out)
            for text in forbidden:
                self.assertNotIn(text, out)
            self.assertIn('limit', out)
            self.assertIn('latency_no_result', out)
            self.assertIn('launch_failure', out)
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item',
                           '--record', record, '--since', SINCE, '--public-summary', '--json')
        summary = json.loads(out)
        self.assertEqual(summary['differences_by_kind'], {'limit': 1})
        self.assertEqual(summary['incomplete_by_kind'], {'latency_no_result': 1, 'launch_failure': 1})
        self.assertEqual(summary['launch_failures'], {'count': 1, 'by_row': {'launch_helper': 1}})

    # --- LS32 step 4: the stored pre-prompt listing ---

    def test_the_stored_listings_are_rechecked_against_the_served_list(self):
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['run']['listing_rechecked_trials']), (0, 2))

    def test_an_mcp_status_listing_that_is_not_the_served_list(self):
        self.edit_reply(1, 'mcpServers', lambda body: body['mcpServers'][0]['tools'].pop())
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
        self.assertEqual(report['differences'][0]['trial'], 1)
        self.assertEqual(report['run']['listing_rechecked_trials'], 2)

    def test_an_mcp_tools_listing_with_a_name_twice_or_unserved(self):
        self.edit_reply(1, 'mcpTools', lambda body: body['mcpTools'].append(copy.deepcopy(body['mcpTools'][0])))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
        self.reset()
        self.edit_reply(1, 'mcpTools', lambda body: body['mcpTools'][0].update(name='mcp__service__other'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
        self.reset()
        # an unprefixed name is not the form LS18 reads
        self.edit_reply(1, 'mcpTools', lambda body: body['mcpTools'][0].update(name='create_item'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))

    def test_a_listing_reply_that_is_missing_is_incomplete_and_not_counted(self):
        def drop(rows):
            return [row for row in rows if not (row['channel'] == 'stdout' and isinstance(row['value'], dict)
                                                and isinstance(row['value'].get('response', {}).get('response'), dict)
                                                and 'mcpTools' in row['value']['response']['response'])]
        self.edit_transcript(1, drop)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['isolation_listing_unread'])
        self.assertEqual(report['run']['listing_rechecked_trials'], 1)

    def test_a_listing_reply_that_is_unreadable_is_incomplete(self):
        self.edit_reply(1, 'mcpServers', lambda body: body['mcpServers'][0].update(tools=[{'annotations': {}}]))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['isolation_listing_unread'])

    # --- the write-tool option ---

    def test_a_write_tool_no_frozen_list_serves_is_refused(self):
        code, report, err = self.compare(api=False, writes=('create_itm',))
        self.assertEqual((code, report), (2, None))
        self.assertIn('--write-tool', err)
        # a served tool name is accepted
        code, _, _ = self.compare(api=False, writes=('create_item', 'get_item'))
        self.assertEqual(code, 0)

    # --- latency and result size ---

    def stamp_first_call(self, use_time, result_time):
        def change(rows):
            for row in rows:
                if row['channel'] == 'stdout' and 'toolu_synthetic_0001' in json.dumps(row['value'].get('message', {}).get('content', [])):
                    row['value']['timestamp'] = result_time if row['value'].get('type') == 'user' else use_time
            return rows
        self.edit_transcript(1, change)

    def test_a_call_whose_journal_line_comes_first_is_left_out_of_the_upper_bound(self):
        self.stamp_first_call('2026-01-01T00:00:00.000Z', '2026-01-01T00:00:45.000Z')

        def early(rows):
            tool = next(i for i, row in enumerate(rows) if row['channel'] == 'stdout' and 'toolu_synthetic_0001' in json.dumps(row['value']) and row['value'].get('type') == 'assistant')
            journal = next(i for i, row in enumerate(rows) if row['channel'] == 'journal')
            rows.insert(tool, rows.pop(journal))
            return rows
        self.edit_transcript(1, early)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
        upper, early_figure = report['limits']['call_seconds_upper_bound'], report['limits']['call_seconds_early_arrival']
        self.assertEqual((upper['measured_calls'], upper['over'], upper['max_seen']), (3, 0, 0.0))
        self.assertEqual((early_figure['measured_calls'], early_figure['over'], early_figure['max_seen']), (1, 1, 45.0))
        self.assertEqual(report['dr13']['early_journal_calls'], 1)
        self.assertEqual([a['kind'] for a in report['advisories']], [])

    def test_a_result_that_is_neither_a_string_nor_a_list_is_unmeasured_and_incomplete(self):
        def odd(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'user' and 'toolu_synthetic_0001' in json.dumps(row['value']):
                    row['value']['message']['content'][0]['content'] = {'text': 'x'}
            return rows
        self.edit_transcript(1, odd)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['result_size_unmeasured'])
        self.assertEqual(report['dr13']['result_size_unmeasured'], 1)
        self.assertEqual(report['limits']['result_chars']['measured_calls'], 3)

    # --- the fidelity fixes ---

    def test_a_create_item_call_with_null_arguments_is_an_empty_create(self):
        def null_arguments(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['name'] == 'create_item':
                    row['value']['arguments'] = None
                for block in (row['value'].get('message', {}).get('content', []) if row['channel'] == 'stdout' else []):
                    if isinstance(block, dict) and block.get('name') == 'mcp__service__create_item':
                        block['input'] = None
            return rows
        self.edit_transcript(1, null_arguments)
        self.edit_observation(1, lambda o: o['calls'][1].update(arguments_sha256=compare.digest_of(None)))
        lines = self.log.read_text().splitlines()
        lines[2] = lines[2].replace('"query":"grade=gold"', '"query":""')
        self.log.write_text('\n'.join(lines) + '\n')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        # the request the subject would make for {"grade":"gold"} is then a difference
        self.reset()
        self.edit_transcript(1, null_arguments)
        self.edit_observation(1, lambda o: o['calls'][1].update(arguments_sha256=compare.digest_of(None)))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_argument']))

    def remove_message_ids(self):
        def strip(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'assistant':
                    row['value']['message'].pop('id', None)
            return rows
        self.edit_transcript(1, strip)

    def test_assistant_messages_with_no_id_share_one_group(self):
        self.remove_message_ids()
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['call_message']))
        self.assertIn('call 1: record 1, recomputed 0', report['differences'][0]['detail'])
        self.edit_observation(1, lambda o: o['calls'][1].update(message=0))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))

    def test_a_bad_record_is_an_error(self):
        for content in ('{', '[]', '{"steering": {"spent": "1"}}', '{"steering": {"spent": "1", "trials": {}, "launch_failures": []}}',
                        '{"steering": {"spent": "1", "trials": [{"launch": 0}], "launch_failures": []}}',
                        '{"steering": {"spent": "1", "trials": [{"launch": null}], "launch_failures": []}}'):
            with self.subTest(content):
                record = self.tmp / 'bad.json'
                record.write_text(content)
                self.assertEqual(self.compare('--record', str(record), api=False)[0], 2)


class ApiExpectations(Fixture):
    def test_the_expected_request_mirrors_the_subject(self):
        expect = compare.expected_request
        self.assertEqual(expect('get_item', {'id': 'b'}), ('GET', '/api/widgets/b', ''))
        self.assertEqual(expect('get_item', {'id': 'a b/c?d'}), ('GET', '/api/widgets/a%20b%2Fc%3Fd', ''))
        self.assertEqual(expect('get_item', {'id': 'a+b&c=d:e@f$g'}), ('GET', '/api/widgets/a+b&c=d:e@f$g', ''))
        self.assertEqual(expect('create_item', {}), ('POST', '/api/widgets', ''))
        self.assertEqual(expect('create_item', {'grade': 'a b&c'}), ('POST', '/api/widgets', 'grade=a+b%26c'))
        self.assertEqual(expect('create_item', {'grade': ''}), ('POST', '/api/widgets', 'grade='))
        for refused in ({}, {'id': ''}, {'id': 3}, {'id': 'b', 'x': 1}, {'x': 'b'}, 'b', None):
            self.assertEqual(expect('get_item', refused), 'none', refused)
        # testdata/live-subject/mcp.go reads a null arguments member as no arguments: an empty create.
        self.assertEqual(expect('create_item', None), ('POST', '/api/widgets', ''))
        for refused in ({'grade': 3}, {'grade': 'a', 'x': 'b'}, {'x': 'a'}, []):
            self.assertEqual(expect('create_item', refused), 'none', refused)
        # list_items with no arguments walks the pages: its first request is the bare list.
        self.assertEqual(expect('list_items', {}), ('GET', '/api/widgets', ''))
        self.assertEqual(expect('list_items', None), ('GET', '/api/widgets', ''))
        self.assertTrue(compare.walks_pages('list_items', {}) and compare.walks_pages('list_items', None))
        # A budget is one request: max_items becomes ?limit=, max_bytes is applied locally.
        self.assertEqual(expect('list_items', {'max_items': 3}), ('GET', '/api/widgets', 'limit=3'))
        self.assertEqual(expect('list_items', {'max_items': 3, 'max_bytes': 100}), ('GET', '/api/widgets', 'limit=3'))
        self.assertEqual(expect('list_items', {'max_bytes': 100}), ('GET', '/api/widgets', ''))
        self.assertEqual(expect('list_items', {'max_items': Decimal('3.0')}), ('GET', '/api/widgets', 'limit=3'))
        self.assertFalse(compare.walks_pages('list_items', {'max_items': 3}))
        for refused in ({'max_items': 0}, {'max_items': -1}, {'max_items': 1.5}, {'max_items': Decimal('1.5')}, {'max_items': '3'}, {'max_items': True},
                        {'max_items': 10 ** 30}, {'max_items': 10 ** 400}, {'max_bytes': 0}, {'max_items': 3, 'extra': 1}, {'limit': 3}, [], 'x'):
            self.assertEqual(expect('list_items', refused), 'none', refused)
        # search_items needs exactly one nonempty query, then walks the pages and filters locally.
        self.assertEqual(expect('search_items', {'query': 'Blue'}), ('GET', '/api/widgets', ''))
        self.assertTrue(compare.walks_pages('search_items', {'query': 'Blue'}))
        for refused in ({}, {'query': ''}, {'query': 3}, {'query': 'a', 'x': 1}, {'q': 'a'}, None, []):
            self.assertEqual(expect('search_items', refused), 'none', refused)
            self.assertFalse(compare.walks_pages('search_items', refused))
        self.assertIsNone(expect('delete_item', {}))

    def change_get_item(self, identifier):
        def change(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['name'] == 'get_item':
                    row['value']['arguments'] = {'id': identifier}
                for block in (row['value'].get('message', {}).get('content', []) if row['channel'] == 'stdout' else []):
                    if isinstance(block, dict) and block.get('name') == 'mcp__service__get_item':
                        block['input'] = {'id': identifier}
            return rows
        self.edit_transcript(1, change)
        self.edit_observation(1, lambda o: o['calls'][0].update(arguments_sha256=compare.digest_of({'id': identifier})))

    def test_an_id_is_compared_as_the_subject_escapes_it(self):
        self.change_get_item('a b')
        self.log.write_text(self.log.read_text().replace('/api/widgets/b', '/api/widgets/a%20b', 1))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        # A path escaped another way, which a lossy decode would equate, is a difference.
        self.log.write_text(self.log.read_text().replace('/api/widgets/a%20b', '/api/widgets/a+b', 1))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_argument']))

    def test_a_call_the_subject_refuses_locally_expects_no_request(self):
        self.change_get_item('')
        lines = self.log.read_text().splitlines()
        self.log.write_text('\n'.join(lines[:1] + lines[2:]) + '\n')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual((report['api']['expected'], report['api']['seen']), (3, 3))
        self.log.write_text('\n'.join(lines) + '\n')
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['api_extra']))

    def test_past_bound_and_subject_gone_calls_may_or_may_not_have_sent_a_request(self):
        for outcome in ('past_bound', 'subject_gone'):
            with self.subTest(outcome):
                self.reset()

                def change(rows):
                    [row for row in rows if row['channel'] == 'journal'][1]['value']['outcome'] = outcome
                    return rows
                self.edit_transcript(1, change)
                self.edit_observation(1, lambda o: o['calls'][1].update(fate=outcome))
                code, report, _ = self.compare()
                self.assertEqual((code, report['differences']), (0, []), outcome)
                self.assertEqual((report['api']['expected'], report['api']['optional_expected']), (3, 1))
                lines = FIXTURE.joinpath('api.log').read_text().splitlines()
                self.log.write_text('\n'.join(lines[:2] + lines[3:]) + '\n')
                code, report, _ = self.compare()
                self.assertEqual((code, report['differences']), (0, []), outcome)
                self.assertEqual(report['api']['optional_unmatched'], 1)


class StoppedLaunchesAndThePopulation(Fixture):
    """A launch stopped at LS24 step 3 or 8 is no trial and no launch failure, and is charged (LS43); the record must hold the run."""

    def test_a_stopped_launch_with_no_reported_cost_is_incomplete_and_charges_nothing(self):
        self.add_stopped(3, None)
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_stopped'])
        self.assertIn('nothing is charged', report['incomplete'][0]['detail'])
        self.assertEqual(report['run']['stopped_launches'], 1)
        self.assertEqual(report['launch_failures']['count'], 0)
        self.assertEqual(report['run']['cost_charged_recomputed'], '0.0606078')

    def test_a_stopped_launch_is_charged_its_reported_cost_in_the_spent_of_the_record(self):
        self.add_stopped(3, '0.25')
        # The record's spent is a literal here: 0.0303039 + 0.0303039 for the two trials, plus 0.25 for the stopped launch.
        record = self.write_record([1, 2], spent='0.3106078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_stopped'])
        self.assertEqual(report['run']['cost_charged_recomputed'], '0.3106078')
        self.assertEqual(report['stopped_launches'], [{'launch': 3, 'stop': 'condition_changed', 'cost': '0.25'}])
        # A record that left the charge out is a spent difference.
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['spent']))
        self.assertIn('the selected launches charge 0.3106078', report['differences'][0]['detail'])

    def test_a_stopped_launch_is_not_a_launch_failure_or_a_trial_in_the_record(self):
        self.add_stopped(3, '0.25')
        for trials, failures, spent in (([1, 2, 3], (), '0.3106078'), ([1, 2], (3,), '0.3106078')):
            record = self.write_record(trials, failures, spent=spent)
            code, report, _ = self.compare('--record', str(record))
            self.assertEqual(code, 1)
            self.assertIn('record_entry', self.kinds(report))
            self.assertIn('a stopped launch (neither a trial nor a launch failure)', self.details(report, 'record_entry'))

    def test_a_stopped_launch_above_the_runs_first_launch_belongs_to_it_whatever_its_time(self):
        # The stopped launch's moment is before --since, and so is nothing else listed: its number puts it in the run.
        directory = self.add_stopped(3, '0.25')
        os.utime(directory / 'launch.json', (compare.parse_time('2026-12-20T01:10:00Z'),) * 2)
        record = self.write_record([1, 2], spent='0.3106078')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:01Z', api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_stopped'])
        self.assertEqual(report['run']['stopped_launches'], 1)
        self.assertEqual(report['run']['cost_charged_recomputed'], '0.3106078')

    def test_a_stopped_launch_numbered_below_the_runs_first_launch_is_an_earlier_runs(self):
        self.renumber(1, 3)
        self.renumber(2, 4)
        directory = self.add_stopped(1, '0.25')
        os.utime(directory / 'launch.json', (compare.parse_time('2026-11-30T00:00:00Z'),) * 2)  # before --since too
        record = self.write_record([3, 4], spent='0.0606078', edit=lambda st: st.pop('stop'))  # the earlier run's stop is not this run's
        code, report, _ = self.compare('--record', str(record), '--since', SINCE, api=False)
        self.assertEqual((code, report['differences'], report['incomplete']), (0, [], []))
        self.assertEqual(report['run']['stopped_launches'], 0)

    def test_a_launch_failure_after_since_that_the_record_omits_is_launch_not_in_record(self):
        self.add_launch_failure(3, 'launch_helper', '0.02')
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_not_in_record']))
        self.assertEqual(report['differences'][0]['trial'], 3)
        # listed, it is compared and incomplete
        record = self.write_record([1, 2], failures=[3], spent='0.0806078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (4, []))

    def test_a_launch_failure_that_is_not_the_runs_last_launch_is_a_difference(self):
        # LS30: every launch row but launch_interrupted stops the run, so no launch can follow such a failure
        self.renumber(2, 4)
        self.add_launch_failure(3, 'launch_helper')
        code, report, _ = self.compare()
        self.assertIn(('launch_failure_not_last', 3), [(d['kind'], d['trial']) for d in report['differences']])
        self.assertEqual(code, 1)
        # recovery's launch_interrupted failure is the exception
        self.reset()
        self.renumber(2, 4)
        self.add_launch_failure(3, 'launch_interrupted')
        code, report, _ = self.compare()
        self.assertNotIn('launch_failure_not_last', self.kinds(report))
        # as the last launch, the failure is not a difference
        self.reset()
        self.add_launch_failure(3, 'launch_helper')
        code, report, _ = self.compare()
        self.assertNotIn('launch_failure_not_last', self.kinds(report))

    def test_a_stop_kind_that_disagrees_with_a_present_launch_failure_is_a_record_entry_difference(self):
        self.add_launch_failure(3, 'launch_helper')
        for kind, expected in (('condition_changed', 1), ('completed', 1), ('launch_failed', None)):
            with self.subTest(kind):
                record = self.write_record([1, 2], failures=[3], spent='0.0606078',
                                           edit=lambda steering: steering.update(stop={'kind': kind, 'prompt': None, 'tool': None}))
                code, report, _ = self.compare('--record', str(record), api=False)
                entries = [d for d in report['differences'] if d['kind'] == 'record_entry' and 'launch_failed' in d['detail']]
                self.assertEqual(len(entries), 0 if expected is None else 1)
                if expected is None:
                    self.assertEqual((code, report['differences']), (4, []))
        # launch_interrupted does not stop the run: the record's stop kind is its own
        self.reset()
        self.add_launch_failure(3, 'launch_interrupted')
        record = self.write_record([1, 2], failures=[3], spent='0.0606078',
                                   edit=lambda steering: steering.update(stop={'kind': 'completed', 'prompt': None, 'tool': None}))
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual(report['differences'], [])

    def test_item_two_counts_launch_failures_and_trials_not_stopped_before_the_gateway_row(self):
        # LS30's order: a trial errored under a row before gateway_failure ended before the helper could restart
        self.add_launch_failure(3, 'launch_helper')
        code, report, _ = self.compare(api=False)
        self.assertEqual((report['dr13']['item2_launches_counted'], report['dr13']['item2_left_out']), (3, 0))
        for row, counted in (('model_service', 2), ('call_mismatch', 2), ('gateway_failure', 3), ('record_bound', 3)):
            with self.subTest(row):
                self.reset()
                self.add_launch_failure(3, 'launch_helper')
                self.edit_observation(1, lambda o: o.update(errored_row=row))
                record = self.write_record([1, 2], failures=[3], spent='0.0606078')
                code, report, _ = self.compare('--record', str(record), api=False)
                self.assertEqual((report['dr13']['item2_launches_counted'], report['dr13']['item2_left_out']), (counted, 3 - counted))

    def test_a_stop_kind_outside_the_allowed_two_that_the_record_also_disagrees_with_is_reported_once(self):
        self.add_stopped(3, None, stop='interrupt')
        record = self.write_record([1, 2], spent='0.0606078', edit=lambda steering: steering.update(stop={'kind': 'condition_changed', 'prompt': None, 'tool': None}))
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))

    def test_consecutive_launches_have_no_gap(self):
        code, report, _ = self.compare()
        self.assertEqual((code, report['run']['launch_number_gaps'], report['incomplete']), (0, [], []))

    def test_a_launch_number_missing_between_the_selected_launches_is_incomplete(self):
        # The engine numbers each launch as the highest number plus one: launches 1 and 4 leave 2 and 3 missing.
        self.renumber(2, 4)
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([(i['kind'], i['trial']) for i in report['incomplete']], [('launch_number_gap', None)])
        self.assertIn('launch number(s) 2, 3 between launches 1 and 4', report['incomplete'][0]['detail'])
        self.assertEqual(report['run']['launch_number_gaps'], [{'after': 1, 'before': 4}])
        # with a directory for each, nothing is missing
        self.reset()
        self.renumber(2, 4)
        self.add_launch_failure(2, 'launch_helper')
        self.add_launch_failure(3, 'launch_helper')
        code, report, _ = self.compare()
        self.assertNotIn('launch_number_gap', {i['kind'] for i in report['incomplete']})

    def test_a_launch_number_gap_is_not_hidden_by_an_owner_review_item(self):
        self.renumber(2, 4)
        self.end_without_result(1, 'timeout')
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 4)
        self.assertIn('launch_number_gap', {i['kind'] for i in report['incomplete']})

    def test_a_run_with_no_launch_measured_nothing_and_is_never_clean(self):
        # The cap-0 setup run: its record lists nothing, and every store launch is an earlier run's.
        self.set_api_log()
        record = self.write_record([], spent='0')
        # smoke 1: no write was forwarded (owner item) and nothing was measured (incomplete)
        code, report, err = self.compare('--record', str(record), '--since', '2026-12-21T00:00:00Z')
        self.assertEqual((code, err, report['differences']), (4, '', []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['no_launch'])
        self.assertEqual([i['kind'] for i in report['owner_review']], ['no_write_forwarded'])
        self.assertEqual((report['run']['trials'], report['run']['launches_selected'], report['run']['launches_before_since']), (0, 0, 2))
        # smoke 2: the incomplete item alone
        code, report, err = self.compare('--record', str(record), '--since', '2026-12-21T00:00:00Z', api=False)
        self.assertEqual((code, err, report['differences'], report['owner_review']), (3, '', [], []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['no_launch'])
        code, out, err = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--no-write-tools', '--record', str(record), '--since', '2026-12-21T00:00:00Z')
        self.assertEqual((code, err), (3, ''))
        # without a record an empty selection stays an error
        code, _, err = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--no-write-tools', '--since', '2026-12-21T00:00:00Z')
        self.assertEqual(code, 2)

    def test_a_stopped_launch_before_a_late_since_of_a_run_that_lists_nothing_is_never_clean(self):
        # --since five seconds after the stopped launch's file time: it is an earlier run's, and the run measured nothing
        self.add_stopped(3, '0.25')
        record = self.write_record([], spent='0')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:21:05Z', api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['no_launch'])
        self.assertEqual(report['run']['stopped_launches'], 0)

    def test_a_model_changed_stop_with_no_trial_and_no_stopped_launch_is_a_difference(self):
        # LS24 step 8: a plan model `initialize` does not list stops the launch itself; after the prompt there is a trial (LS31)
        self.add_stopped(3, None, stop='model_changed')
        record = self.write_record([], spent='0')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:21:05Z', api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))
        self.assertIn('lists no trial this run launched', report['differences'][0]['detail'])
        # with the stopped launch inside the run, the stop is explained
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:30Z', api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual(report['run']['stopped_launches'], 1)
        # a trial the run launched also explains it (the stop after the prompt)
        self.reset()
        record = self.write_record([1, 2], spent='0.0606078', edit=lambda steering: steering.update(stop={'kind': 'model_changed', 'prompt': None, 'tool': None}))
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (0, []))
        # a store with no launch at all and no trial: also a difference
        self.reset()
        record = self.write_record([], spent='0', edit=lambda steering: steering.update(stop={'kind': 'model_changed', 'prompt': None, 'tool': None}))
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-21T00:00:00Z', api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))

    def test_a_stopped_launch_of_a_run_that_lists_nothing_is_found_by_since(self):
        directory = self.add_stopped(3, '0.25')
        os.utime(directory / 'launch.json', (compare.parse_time('2026-12-20T01:21:00Z'),) * 2)
        self.set_api_log()
        record = self.write_record([], spent='0.25')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:30Z', api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual(report['run']['stopped_launches'], 1)


class RecordEntries(Fixture):
    """Each entry of the run's record against the observation and launch records (json-shapes 23)."""

    def compare_with(self, edit, **more):
        record = self.write_record([1, 2], spent='0.0606078', edit=edit, **more)
        return self.compare('--record', str(record), api=False)

    def test_a_wrong_member_in_a_trial_summary_is_a_record_entry_difference(self):
        for member, wrong in (('prompt', 'other-prompt'), ('index', 7), ('outcome', 'not_held'), ('errored_row', 'model_service'),
                              ('end', 'turn_limit'), ('cost_charged', '0.04'), ('claude_code_version', '2.1.999 (Claude Code)')):
            with self.subTest(member):
                code, report, _ = self.compare_with(lambda steering: steering['trials'][0].update({member: wrong}))
                self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']), member)
                self.assertIn('the record\'s %s for launch 1 is' % member, report['differences'][0]['detail'])
                self.assertEqual(report['differences'][0]['trial'], 1)

    def test_a_cost_charged_is_compared_as_a_decimal(self):
        code, report, _ = self.compare_with(lambda steering: steering['trials'][0].update(cost_charged='0.03030390'))
        self.assertEqual((code, report['differences']), (0, []))

    def test_a_member_that_is_missing_or_not_in_the_shape_is_a_difference(self):
        code, report, _ = self.compare_with(lambda steering: steering['trials'][1].pop('end'))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertIn('has no end member', report['differences'][0]['detail'])
        code, report, _ = self.compare_with(lambda steering: steering['trials'][1].update(extra=1))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertIn("member 'extra'", report['differences'][0]['detail'])

    def test_a_trial_summary_whose_prompt_is_not_the_launch_records_is_a_difference(self):
        self.edit_json('1/launch.json', lambda launch: launch.update(prompt='another'))
        code, report, _ = self.compare_with(None)
        self.assertEqual(code, 1)
        self.assertIn("the launch record's is 'another'", self.details(report, 'record_entry'))
        self.assertEqual(len(report['differences']), 1)

    def test_a_launch_failure_entry_is_compared_with_its_launch_record(self):
        self.add_launch_failure(3, 'launch_helper', '0.02')
        for member, wrong in (('row', 'launch_agent'), ('prompt', 'other-prompt')):
            with self.subTest(member):
                record = self.write_record([1, 2], failures=[3], spent='0.0806078', edit=lambda steering: steering['launch_failures'][0].update({member: wrong}))
                code, report, _ = self.compare('--record', str(record), api=False)
                self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
                self.assertIn('the record\'s %s for launch 3 is' % member, report['differences'][0]['detail'])
        record = self.write_record([1, 2], failures=[3], spent='0.0806078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (4, []))

    def test_a_trial_and_a_launch_failure_swapped_keep_the_counts_and_still_differ(self):
        self.add_launch_failure(3, 'launch_helper', '0.02')
        # two trials and one failure, as the store holds: but the record lists launch 2 as the failure and launch 3 as a trial
        record = self.write_record([1, 3], failures=[2], spent='0.0806078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual(code, 1)
        self.assertNotIn('record_count', self.kinds(report))
        self.assertEqual(self.kind_list(report), ['record_entry', 'record_entry'])
        details = self.details(report, 'record_entry')
        self.assertIn('lists launch 3 as a trial, the store holds it as a launch failure', details)
        self.assertIn('lists launch 2 as a launch failure, the store holds it as a trial', details)

    def test_a_launch_listed_twice_is_a_difference(self):
        record = self.write_record([1, 2, 2], spent='0.0909117')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual(code, 1)
        self.assertIn('lists launch 2 2 times', self.details(report, 'record_entry'))

    def test_a_literal_spent_is_compared_not_the_scripts_own_recomputation(self):
        # 0.0303039 for each of the two trials
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (0, []))
        for spent in ('0.0606079', '0.06', '5.8606078'):
            record = self.write_record([1, 2], spent=spent)
            code, report, _ = self.compare('--record', str(record))
            self.assertEqual((code, self.kind_list(report)), (1, ['spent']), spent)


class LaunchDirectories(Fixture):
    """The file set of a launch directory, and what its records say about their number and their start."""

    def test_an_observation_with_no_launch_record(self):
        (self.store / '2' / 'launch.json').unlink()
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('launch_record_missing', self.kinds(report))
        self.assertEqual([d['trial'] for d in report['differences'] if d['kind'] == 'launch_record_missing'], [2])

    def test_an_observation_with_no_prompt_sent_mark(self):
        (self.store / '2' / 'sent.json').unlink()
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['sent_missing']))

    def test_a_recovered_trial_needs_its_mark_too(self):
        (self.store / '1' / 'transcript.jsonl').unlink()
        self.edit_observation(1, lambda o: o.update(recovered=True, end='interrupt', errored_row='recovered', calls=None, first_call=None, refusals=None,
                                                    upstream=None, events=None, models=None, claude_code_version=None, pql_build=None,
                                                    transcript=None, cost_reported=None, cost_charged='5.78', outcome='not_held'))
        (self.store / '1' / 'sent.json').unlink()
        code, report, _ = self.compare(api=False)
        self.assertIn('sent_missing', self.kinds(report))

    def test_the_launch_number_in_each_record_is_its_directorys(self):
        self.edit_observation(2, lambda o: o.update(launch=99))
        code, report, _ = self.compare('--since', SINCE, api=False, record=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_number']))
        self.assertIn('the observation record says launch 99, its directory is 2', report['differences'][0]['detail'])
        self.reset()
        self.edit_json('2/launch.json', lambda launch: launch.update(launch=5))
        code, report, _ = self.compare(api=False, record=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_number']))
        self.assertIn('the launch record says launch 5', report['differences'][0]['detail'])
        self.reset()
        self.edit_json('2/sent.json', lambda sent: sent.update(launch=5))
        code, report, _ = self.compare(api=False, record=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_number']))
        self.assertIn('the prompt-sent mark says launch 5', report['differences'][0]['detail'])

    def test_started_is_the_marks_sent(self):
        # json-shapes 22: `started` is the prompt-sent mark's `sent`
        self.edit_observation(2, lambda o: o.update(started='2026-12-20T01:20:07Z'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['started_sent']))
        self.assertIn("'2026-12-20T01:20:07Z'", report['differences'][0]['detail'])
        self.assertIn("'2026-12-20T01:20:08Z'", report['differences'][0]['detail'])


class OwnerReview(Fixture):
    """DR14: a run with no difference and nothing unevaluated that holds something for the owner exits 4, never 0."""

    def end_without_result(self, trial, end):
        self.without_result_event(trial)
        self.edit_observation(trial, lambda o: o.update(end=end, errored_row=None, outcome='not_held'))

    def test_a_clean_run_has_an_empty_owner_review_and_exits_zero(self):
        code, report, _ = self.compare()
        self.assertEqual((code, report['owner_review'], report['status']), (0, [], 'clean'))

    def test_a_turn_limit_end(self):
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(subtype='error_max_turns')
            return rows
        self.edit_transcript(1, turns)
        self.edit_observation(1, lambda o: o.update(end='turn_limit', outcome='not_held'))
        code, report, _ = self.compare()
        self.assertEqual((code, [(i['kind'], i['trial']) for i in report['owner_review']]), (4, [('end_kind', 1)]))

    def test_a_dollar_limit_end(self):
        def dollars(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(subtype='error_max_budget_usd')
            return rows
        self.edit_transcript(1, dollars)
        self.edit_observation(1, lambda o: o.update(end='dollar_limit', outcome='not_held'))
        code, report, _ = self.compare()
        self.assertEqual((code, [(i['kind'], i['trial']) for i in report['owner_review']]), (4, [('end_kind', 1)]))

    def test_a_timeout_end(self):
        self.end_without_result(1, 'timeout')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences'], report['incomplete']), (4, [], []))
        self.assertEqual([(i['kind'], i['trial']) for i in report['owner_review']], [('end_kind', 1)])

    def test_a_transcript_unclassified_row(self):
        def unknown_subtype(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(subtype='error_during_execution')
            return rows
        self.edit_transcript(1, unknown_subtype)
        self.edit_observation(1, lambda o: o.update(end='harness_stop', errored_row='transcript_unclassified', cost_reported=None, cost_charged='5.78', outcome='not_held'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, [i['kind'] for i in report['owner_review']]), (4, ['transcript_unclassified']))

    def test_a_limit_advisory_for_the_owner(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:03Z'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, [i['kind'] for i in report['owner_review']]), (4, ['limit_advisory_owner']))

    def test_an_advisory_that_is_not_for_the_owner_stays_out_of_the_review(self):
        def long_result(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'user':
                    row['value']['message']['content'][0]['content'][0]['text'] = 'x' * 70000
                    break
            return rows
        self.edit_transcript(1, long_result)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['owner_review']), (0, []))

    def test_a_gateway_failure_row_is_for_the_owner_beside_its_incomplete_row(self):
        # The store cannot derive the row, so the trial is also unevaluated: the owner's review outranks it (4 over 3).
        self.edit_observation(1, lambda o: o.update(errored_row='gateway_failure', outcome='not_held'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, [i['kind'] for i in report['incomplete']]), (4, ['unverified_row']))
        self.assertEqual([i['kind'] for i in report['owner_review']], ['gateway_failure'])

    def test_every_launch_failure_is_for_the_owner_beside_its_incomplete_row(self):
        for row in ('launch_helper', 'launch_relay', 'launch_subject', 'launch_agent', 'launch_isolation', 'launch_interrupted'):
            with self.subTest(row):
                self.reset()
                self.add_launch_failure(3, row)
                record = self.write_record([1, 2], failures=[3], spent='0.0606078')
                code, report, _ = self.compare('--record', str(record), api=False)
                self.assertEqual((code, report['differences']), (4, []))
                self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_isolation' if row == 'launch_isolation' else 'launch_failure'])
                self.assertEqual([(i['kind'], i['trial']) for i in report['owner_review']], [('launch_failure', 3)])
                self.assertIn(row, report['owner_review'][0]['detail'])

    def test_a_launch_failure_at_the_tool_list_check_is_for_the_owner(self):
        record = self.write_record([1, 2], spent='0.0606078', null_failures=1)
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences'], report['incomplete']), (4, [], []))
        self.assertEqual([(i['kind'], i['trial']) for i in report['owner_review']], [('launch_failure', None)])

    def test_an_unknown_event_shape_is_listed_and_for_the_owner(self):
        def plant(rows):
            at = next(i for i, r in enumerate(rows) if r['channel'] == 'stdout' and r['value'].get('type') == 'result')
            rows[at:at] = [{'seq': 0, 'channel': 'stdout', 'value': {'type': 'system', 'subtype': 'hook_started'}},
                           {'seq': 0, 'channel': 'stdout', 'value': {'type': 'stream_event'}}]
            return rows
        self.edit_transcript(1, plant)
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual(report['dr13']['unknown_event_shapes'], {'stream_event': 1, 'system/hook_started': 1})
        self.assertEqual([(i['kind'], i['trial']) for i in report['owner_review']], [('unknown_event_shape', 1)])

    def test_the_event_shapes_are_a_histogram_of_type_and_subtype_after_the_prompt(self):
        _, report, _ = self.compare()
        # per trial: four assistant messages, two user, two thinking_tokens, one init, one rate_limit_event, one result
        self.assertEqual(report['dr13']['event_shapes'], {'assistant': 8, 'rate_limit_event': 2, 'result/success': 2, 'system/init': 2,
                                                          'system/thinking_tokens': 4, 'user': 4})
        self.assertEqual(report['dr13']['unknown_event_shapes'], {})

    def test_the_shapes_the_rules_name_are_known(self):
        for shape in (('assistant', None), ('user', None), ('rate_limit_event', None), ('system', 'init'), ('system', 'api_retry'),
                      ('result', 'success'), ('result', 'error_max_turns'), ('result', 'error_max_budget_usd'), ('result', 'error_during_execution')):
            self.assertTrue(compare.shape_known(shape), shape)
        for shape in (('system', 'hook_started'), ('stream_event', None), ('assistant', 'x'), ('control_response', None)):
            self.assertFalse(compare.shape_known(shape), shape)

    def test_the_exit_status_precedence(self):
        base = {'differences': [], 'incomplete': [], 'owner_review': []}
        self.assertEqual(compare.exit_code(base), 0)
        self.assertEqual(compare.exit_code({**base, 'owner_review': [1]}), 4)
        self.assertEqual(compare.exit_code({**base, 'incomplete': [1]}), 3)
        # an owner stop outranks an incomplete item (4 over 3), and a difference outranks both
        self.assertEqual(compare.exit_code({**base, 'owner_review': [1], 'incomplete': [1]}), 4)
        self.assertEqual(compare.exit_code({**base, 'owner_review': [1], 'incomplete': [1], 'differences': [1]}), 1)
        self.assertEqual(compare.exit_code({**base, 'incomplete': [1], 'differences': [1]}), 1)
        # an error beside everything else is 2
        code, _, err = run('--smoke', '1', '--store', str(self.tmp / 'nowhere'), '--api-log', str(self.log), '--write-tool', 'create_item')
        self.assertEqual(code, 2)

    def test_a_difference_beside_an_owner_review_item_exits_one(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:03Z'))
        self.edit_observation(2, lambda o: o.update(cost_charged='9.99'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertTrue(report['owner_review'])

    def test_the_text_and_public_outputs_name_the_owner_review(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:03Z'))
        record = str(self.stored_record(api=False))
        args = ('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item', '--record', record, '--since', SINCE)
        code, out, _ = run(*args)
        self.assertEqual(code, 4)
        self.assertEqual(out.splitlines()[0], 'steering smoke comparison: no differences, but 1 item(s) for the owner to review, 0 incomplete')
        self.assertIn('owner review [limit_advisory_owner] trial 1:', out)
        code, out, _ = run(*args, '--public-summary', '--json')
        self.assertEqual(code, 4)
        summary = json.loads(out)
        self.assertEqual((summary['comparison'], summary['owner_review_count'], summary['owner_review_by_kind']),
                         ('owner_review', 1, {'limit_advisory_owner': 1}))
        self.assertEqual(summary['calls']['unknown_event_shape_count'], 0)
        code, out, _ = run(*args, '--public-summary')
        self.assertEqual(code, 4)
        self.assertIn('1 for owner review', out)

    def test_every_text_headline_shows_both_counts(self):
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item', '--since', SINCE)
        self.assertEqual((code, out.splitlines()[0]), (3, 'steering smoke comparison: no differences, but 0 item(s) for the owner to review, 1 incomplete'))
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:03Z'))
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item', '--since', SINCE)
        self.assertEqual((code, out.splitlines()[0]), (4, 'steering smoke comparison: no differences, but 1 item(s) for the owner to review, 1 incomplete'))
        self.edit_observation(2, lambda o: o.update(cost_charged='9.99'))
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item', '--since', SINCE)
        self.assertEqual((code, out.splitlines()[0]), (1, 'steering smoke comparison: 1 difference(s), 1 item(s) for the owner to review, 1 incomplete'))

    def test_an_owner_item_and_an_api_paging_walk_exit_four(self):
        # A listing walk is incomplete (api_paging); an owner stop (DR14) beside it must not be hidden by it.
        self.retarget_first_call(1, 'list_items', {})
        self.edit_observation(1, lambda o: o.update(end='turn_limit', outcome='not_held'))
        def turn_limit(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(subtype='error_max_turns')
            return rows
        self.edit_transcript(1, turn_limit)
        self.set_api_log(('GET', '/api/widgets', ''), ('POST', '/api/widgets', 'grade=gold'), ('GET', '/api/widgets', 'cursor=abc'),
                         ('GET', '/api/widgets/b', ''), ('POST', '/api/widgets', 'grade=gold'))
        code, report, _ = self.compare()
        self.assertEqual(report['differences'], [], report['differences'])
        self.assertEqual([i['kind'] for i in report['incomplete']], ['api_paging'])
        self.assertIn('end_kind', {i['kind'] for i in report['owner_review']})
        self.assertEqual(code, 4)


class NoWriteForwarded(Fixture):
    """DR8: smoke 1 forwards writes; a run in which no trial did leaves the write limits not observed, for the owner."""

    def test_smoke_one_with_no_forwarded_write_is_for_the_owner(self):
        code, report, _ = self.compare(writes=('list_items',))
        self.assertEqual((code, report['differences'], report['incomplete']), (4, [], []))
        self.assertEqual([(i['kind'], i['trial']) for i in report['owner_review']], [('no_write_forwarded', None)])
        self.assertIn('DR8', report['owner_review'][0]['detail'])

    def test_smoke_one_with_a_forwarded_write_has_no_such_item(self):
        code, report, _ = self.compare()
        self.assertEqual((code, report['owner_review']), (0, []))

    def test_smoke_two_does_not_ask_for_a_write(self):
        code, report, _ = self.compare(api=False, writes=('list_items',))
        self.assertEqual((code, report['owner_review']), (0, []))
        code, report, _ = self.compare(api=False, writes=())
        self.assertEqual((code, report['owner_review']), (0, []))

    def test_a_refused_write_is_not_a_forwarded_one(self):
        # Trial 1 and 2 both call create_item and the journal forwards it; make both calls `undeclared` and none is sent.
        for trial in (1, 2):
            def refuse(rows):
                for row in rows:
                    if row['channel'] == 'journal' and row['value']['name'] == 'create_item':
                        row['value'].update(outcome='undeclared', window=None)
                window = 0
                for row in rows:
                    if row['channel'] == 'journal' and row['value'].get('window') is not None:
                        window += 1
                        row['value']['window'] = window
                return rows
            self.edit_transcript(trial, refuse)
            self.edit_observation(trial, lambda o: [o['calls'][1].update(fate='undeclared'), o['refusals'].update(undeclared=1)])
        lines = FIXTURE.joinpath('api.log').read_text().splitlines()
        self.log.write_text('\n'.join([lines[0], lines[1], lines[3]]) + '\n')
        code, report, _ = self.compare()
        self.assertEqual(report['differences'], [])
        self.assertIn('no_write_forwarded', [i['kind'] for i in report['owner_review']])


class CallMismatchForTheOwner(unittest.TestCase):
    """DAE8: a call_mismatch reaches the owner, whichever way the trial shows it."""

    def trial(self, **change):
        record = {'trial': 7, 'end': 'result', 'errored_row': None, 'derived_rows': [], 'shapes': {}, 'recovered': False,
                  'unjournaled_calls': 0, 'unpaired_entries': 0, 'forwarded_per_tool': {'create_item': 1}}
        record.update(change)
        return record

    def items(self, record):
        config = {'smoke': '1', 'write_tools': {'create_item'}}
        return [i['kind'] for i in compare.owner_review_items([record], [], [], {}, config)]

    def test_a_clean_trial_has_no_item(self):
        self.assertEqual(self.items(self.trial()), [])

    def test_each_way_a_trial_shows_it(self):
        for change in ({'errored_row': 'call_mismatch'}, {'derived_rows': ['call_mismatch']}, {'unjournaled_calls': 1}, {'unpaired_entries': 2}):
            with self.subTest(change):
                self.assertEqual(self.items(self.trial(**change)), ['call_mismatch'])

    def test_a_trial_with_all_of_them_is_one_item(self):
        self.assertEqual(self.items(self.trial(errored_row='call_mismatch', derived_rows=['call_mismatch'], unjournaled_calls=1, unpaired_entries=1)),
                         ['call_mismatch'])


class LaunchRules(Fixture):
    """Stopped and failed launches (LS24, LS30, json-shapes 21a, 23): what their directories and records must hold."""

    def sent_mark(self, number):
        (self.store / str(number) / 'sent.json').write_text(json.dumps({'launch': number, 'index': 0, 'sent': '2026-12-20T01:21:00Z'}))

    def record_for(self, *numbers, failures=(), spent='0.0606078', **more):
        return self.write_record(list(numbers) or [1, 2], failures, spent=spent, **more)

    def test_a_stopped_launch_with_a_prompt_sent_mark_is_a_difference(self):
        self.add_stopped(3, None)
        self.sent_mark(3)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('sent_present', self.kinds(report))
        self.assertIn('launch 3 is stopped and its directory holds a prompt-sent mark', self.details(report, 'sent_present'))

    def test_a_launch_failure_with_a_prompt_sent_mark_is_a_difference(self):
        self.add_launch_failure(3, 'launch_helper')
        self.sent_mark(3)
        record = self.write_record([1, 2], failures=[3], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['sent_present']))

    def test_a_launch_number_that_is_not_the_directorys_is_a_difference_on_a_stopped_and_a_failed_launch(self):
        self.add_stopped(3, None)
        self.edit_json('3/launch.json', lambda launch: launch.update(launch=9))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_number']))
        self.assertIn('the launch record says launch 9, its directory is 3', report['differences'][0]['detail'])
        self.reset()
        self.add_launch_failure(3, 'launch_helper')
        self.edit_json('3/launch.json', lambda launch: launch.update(launch=9))
        record = self.write_record([1, 2], failures=[3], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_number']))

    def test_a_stop_kind_outside_the_two_the_spec_allows_is_a_difference(self):
        for stop in ('interrupt', 'launch_failed', None, 7):
            with self.subTest(stop):
                self.reset()
                self.add_stopped(3, None, stop=stop)
                code, report, _ = self.compare()
                self.assertEqual(code, 1)
                self.assertIn('stop_kind', self.kinds(report))
        for stop in ('condition_changed', 'model_changed'):
            with self.subTest(stop):
                self.reset()
                self.add_stopped(3, None, stop=stop)
                code, report, _ = self.compare()
                self.assertEqual((code, report['differences']), (3, []))

    def test_a_row_that_is_not_one_of_ls30s_launch_rows_is_a_difference(self):
        for row in ('relay_failure', 'launch_bogus', None):
            with self.subTest(row):
                self.reset()
                self.add_launch_failure(3, row)
                record = self.write_record([1, 2], failures=[3], spent='0.0606078')
                code, report, _ = self.compare('--record', str(record))
                self.assertIn('launch_row', self.kinds(report))
        for row in ('launch_interrupted', 'launch_relay', 'launch_subject', 'launch_agent', 'launch_helper', 'launch_isolation'):
            with self.subTest(row):
                self.reset()
                self.add_launch_failure(3, row)
                record = self.write_record([1, 2], failures=[3], spent='0.0606078')
                code, report, _ = self.compare('--record', str(record))
                self.assertNotIn('launch_row', self.kinds(report))

    def test_more_than_one_stopped_launch_is_a_difference(self):
        self.add_stopped(3, None)
        self.add_stopped(4, None)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('2 launches are stopped (3, 4)', self.details(report, 'stopped_launches'))

    def test_a_stopped_launch_that_is_not_the_highest_numbered_launch_is_a_difference(self):
        self.add_stopped(3, None)
        self.add_launch_failure(4, 'launch_helper')
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([(d['kind'], d['trial']) for d in report['differences'] if d['kind'] == 'stopped_launch_not_last'], [('stopped_launch_not_last', 3)])
        # as the last launch it is not
        self.reset()
        self.add_stopped(3, None)
        code, report, _ = self.compare()
        self.assertNotIn('stopped_launch_not_last', self.kinds(report))

    def test_a_stopped_launch_whose_stop_kind_the_records_stop_does_not_give_is_a_difference(self):
        self.add_stopped(3, '0.25', stop='model_changed')
        record = self.record_for(spent='0.3106078', edit=lambda steering: steering['stop'].update(kind='condition_changed'))
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))
        self.assertIn('stopped with model_changed (LS24), the record\'s stop kind is condition_changed', report['differences'][0]['detail'])
        record = self.record_for(spent='0.3106078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (3, []))

    def test_a_record_with_no_stop_kind_cannot_confirm_a_stopped_launch(self):
        self.add_stopped(3, '0.25')
        record = self.record_for(spent='0.3106078', edit=lambda steering: steering.pop('stop'))
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (3, []))
        self.assertIn('stop_kind_unread', {i['kind'] for i in report['incomplete']})


class RecordOrder(Fixture):
    """json-shapes 23: trials and launch_failures are in run order, recovery's first."""

    def test_trials_out_of_launch_order_are_a_difference(self):
        record = self.write_record([2, 1], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual(code, 1)
        self.assertIn('steering.trials are not in run order', self.details(report, 'record_entry'))
        record = self.write_record([1, 2], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (0, []))

    def test_a_recovered_trial_comes_first(self):
        self.make_recovered(2)
        record = self.write_record([1, 2], spent='5.8103039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:01Z', api=False)
        self.assertIn('steering.trials are not in run order', self.details(report, 'record_entry'))
        record = self.write_record([2, 1], spent='5.8103039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:01Z', api=False)
        self.assertNotIn('record_entry', self.kinds(report))

    def test_launch_failures_out_of_order_are_a_difference(self):
        self.add_launch_failure(3, 'launch_helper')
        self.add_launch_failure(4, 'launch_interrupted')
        for failures, ordered in (([3, 4], False), ([4, 3], True)):
            record = self.write_record([1, 2], failures, spent='0.0606078')
            code, report, _ = self.compare('--record', str(record), api=False)
            self.assertEqual('steering.launch_failures are not in run order' in self.details(report, 'record_entry'), not ordered, failures)


class ListingProof(Fixture):
    """LS18, read in full from the stored replies."""

    def test_a_second_server(self):
        def second(body):
            body['mcpServers'].append({**copy.deepcopy(body['mcpServers'][0]), 'name': 'other'})
        self.edit_reply(1, 'mcpServers', second)
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertIn('lists 2 server(s), not exactly one', self.details(report, 'isolation_listing'))

    def test_a_server_not_named_service(self):
        self.edit_reply(1, 'mcpServers', lambda body: body['mcpServers'][0].update(name='other'))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 1)
        self.assertIn('not named service', self.details(report, 'isolation_listing'))

    def test_a_status_other_than_connected(self):
        for status in ('pending', 'failed', 'needs-auth', None):
            with self.subTest(status):
                self.reset()
                self.edit_reply(1, 'mcpServers', lambda body: body['mcpServers'][0].update(status=status))
                code, report, _ = self.compare(api=False)
                self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
                self.assertIn('not connected', report['differences'][0]['detail'])

    def test_a_tool_with_another_server_name(self):
        self.edit_reply(1, 'mcpTools', lambda body: body['mcpTools'][0].update(serverName='other'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
        self.assertIn("serverName 'other', not service", report['differences'][0]['detail'])

    def test_a_tool_with_no_server_name(self):
        self.edit_reply(1, 'mcpTools', lambda body: body['mcpTools'][0].pop('serverName'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))

    def test_a_control_response_that_is_not_a_success(self):
        def edit(rows):
            for row in rows:
                body = row['value'].get('response', {}).get('response') if row['channel'] == 'stdout' and isinstance(row['value'], dict) else None
                if isinstance(body, dict) and isinstance(body.get('mcpTools'), list):
                    row['value']['response']['subtype'] = 'error'
            return rows
        self.edit_transcript(1, edit)
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
        self.assertIn("get_context_usage control response has subtype 'error', not success", report['differences'][0]['detail'])

    def test_without_the_requests_on_stdin_the_last_reply_is_read(self):
        # errata E-14: the stored stdin channel holds the prompt only, so the last status reply (the connected one) is read
        _, report, _ = self.compare(api=False)
        self.assertEqual((report['run']['listing_replies_read_as_last_reply'], report['run']['listing_replies_read_by_request_id']), (4, 0))

    def add_requests(self, trial, status_ids):
        """Stdin control requests, as `pql` writes them before the prompt (LS18): the given mcp_status ids, then the context request."""
        def plant(rows):
            lines = [{'seq': 0, 'channel': 'stdin', 'value': {'type': 'control_request', 'request_id': request_id, 'request': {'subtype': 'mcp_status'}}}
                     for request_id in status_ids]
            lines.append({'seq': 0, 'channel': 'stdin', 'value': {'type': 'control_request', 'request_id': 'pql-b6f9629d9361ddf8479c57697235664c',
                                                                  'request': {'subtype': 'get_context_usage'}}})
            rows[1:1] = lines
            return rows
        self.edit_transcript(trial, plant)

    def test_the_reply_with_the_requests_id_is_read_when_stdin_holds_the_requests(self):
        self.add_requests(1, ['pql-9962cde0f8e8a9dbb5b9e5f1b0049199', 'pql-3b711ae188350c53954d3d324ab754f5'])
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual((report['run']['listing_replies_read_by_request_id'], report['run']['listing_replies_read_as_last_reply']), (2, 2))
        # the last request names the first poll's reply, whose status is pending: that reply is the one read
        self.reset()
        self.add_requests(1, ['pql-3b711ae188350c53954d3d324ab754f5', 'pql-9962cde0f8e8a9dbb5b9e5f1b0049199'])
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['isolation_listing']))
        self.assertIn("status 'pending', not connected", report['differences'][0]['detail'])

    def test_a_request_with_no_reply_is_incomplete(self):
        self.add_requests(1, ['pql-0000000000000000000000000000dead'])
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['isolation_listing_unread'])


class Errors(Fixture):
    def code(self, *args):
        return run(*args)[0]

    def smoke1(self):
        return ['--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item']

    def smoke2(self):
        return ['--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item']

    def test_missing_api_log_is_an_error(self):
        self.assertEqual(self.code('--smoke', '1', '--store', str(self.store), '--api-log', str(self.tmp / 'absent.log'), '--write-tool', 'x'), 2)

    def test_malformed_api_log_is_an_error(self):
        self.log.write_text('{not json}\n')
        self.assertEqual(self.code(*self.smoke1()), 2)

    def test_unreadable_transcript_is_an_error(self):
        (self.store / '1' / 'transcript.jsonl').unlink()
        self.assertEqual(self.code(*self.smoke1()), 2)

    def test_deleted_transcript_is_an_error(self):
        path = self.store / '1' / 'transcript.jsonl'
        sha = hashlib.sha256(path.read_bytes()).hexdigest()
        path.unlink()
        (self.store / '1' / 'transcript.deleted.json').write_text(json.dumps({'sha256': sha, 'deleted': '2026-12-20T02:00:00Z'}))
        code, _, err = run(*self.smoke2())
        self.assertEqual(code, 2)
        self.assertIn('deleted', err)

    def test_malformed_transcript_is_an_error(self):
        (self.store / '1' / 'transcript.jsonl').write_text('{"channel":"stdout","seq":0,"value":\n')
        self.assertEqual(self.code(*self.smoke2()), 2)

    def test_malformed_observation_is_an_error(self):
        (self.store / '2' / 'observation.json').write_text('{')
        self.assertEqual(self.code(*self.smoke2()), 2)

    def test_malformed_launch_record_is_an_error(self):
        (self.store / '2' / 'launch.json').write_text('[]')
        self.assertEqual(self.code(*self.smoke2()), 2)

    def test_missing_frozen_list_and_store_are_errors(self):
        (self.store / 'frozen.json').unlink()
        self.assertEqual(self.code(*self.smoke2()), 2)
        self.assertEqual(self.code('--smoke', '2', '--store', str(self.tmp / 'nowhere'), '--no-api-log', '--no-write-tools'), 2)

    def test_an_empty_store_is_an_error(self):
        shutil.rmtree(self.store / '1')
        shutil.rmtree(self.store / '2')
        self.assertEqual(self.code(*self.smoke2()), 2)

    def test_the_options_are_checked(self):
        store = ['--store', str(self.store)]
        log = ['--api-log', str(self.log)]
        for args in (
            store,                                                          # no --smoke
            ['--smoke', '1', *store, '--write-tool', 'create_item'],        # smoke 1 without --api-log
            ['--smoke', '1', *store, *log],                                 # smoke 1 without a write tool
            ['--smoke', '1', *store, *log, '--no-write-tools'],             # smoke 1 with no write tools
            ['--smoke', '1', *store, *log, '--no-api-log', '--write-tool', 'x'],
            ['--smoke', '2', *store, '--write-tool', 'x'],                  # smoke 2 without --no-api-log
            ['--smoke', '2', *store, '--no-api-log', *log, '--write-tool', 'x'],
            ['--smoke', '2', *store, '--no-api-log'],                       # neither write option
            ['--smoke', '2', *store, '--no-api-log', '--write-tool', 'x', '--no-write-tools'],
            ['--smoke', '3', *store, '--no-api-log', '--no-write-tools'],
        ):
            with self.subTest(args):
                code, out, _ = run(*args)
                self.assertEqual((code, out), (2, ''))

    def test_an_error_prints_no_summary_to_stdout(self):
        code, out, err = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.tmp / 'absent.log'), '--write-tool', 'x', '--public-summary')
        self.assertEqual((code, out), (2, ''))
        self.assertIn('error', err)

    def test_an_unexpected_exception_is_an_error_not_a_traceback_with_status_one(self):
        # A tool_use id that is a list is unhashable: the script's own bug class, not an input error.
        def unhashable(rows):
            for row in rows:
                for block in (row['value'].get('message', {}).get('content', []) if row['channel'] == 'stdout' else []):
                    if isinstance(block, dict) and block.get('type') == 'tool_use':
                        block['id'] = ['not', 'a', 'string']
            return rows
        self.edit_transcript(1, unhashable)
        code, out, err = run(*self.smoke2())
        self.assertEqual((code, out), (2, ''))
        self.assertEqual(len(err.strip().splitlines()), 1)
        self.assertTrue(err.startswith('error: unexpected TypeError'), err)
        self.assertNotIn('Traceback', err)


class Rules(unittest.TestCase):
    """The stream-shape rows, checked against the sealed derived captures."""

    def rows_of(self, name, end='result'):
        lines = [compare.Line(0, 'stdin', {'text': 'prompt'}, None, True)]
        for number, text in enumerate((CAPTURES / name / 'stream.jsonl').read_text().splitlines(), start=1):
            try:
                lines.append(compare.Line(number, 'stdout', json.loads(text, parse_float=compare.Decimal), None, True))
            except ValueError:
                lines.append(compare.Line(number, 'stdout', None, text, False))
        rows, facts = compare.stream_rows(lines, end)
        return rows, facts

    def test_derived_captures_place_their_rows(self):
        expected = {
            'derived-model-service-message': {'model_service'},
            'derived-model-service-result': {'model_service'},
            'derived-model-service-retry': {'model_service'},
            'derived-usage-limit': {'usage_limit'},
            'derived-transcript-unclassified': {'transcript_unclassified'},
            'derived-non-json-line': {'transcript_truncated'},
            'derived-dollar-limit': set(),
            'derived-past-bound': set(),
            'derived-subject-gone': set(),
            't01-task': set(),
            't05-turn-limit': set(),
            't08-turn-limit': set(),
        }
        for name, rows in expected.items():
            with self.subTest(name):
                self.assertEqual(self.rows_of(name)[0], rows)

    def test_a_stream_with_no_result_is_truncated_only_when_the_end_says_so(self):
        self.assertEqual(self.rows_of('derived-no-result', 'no_result')[0], {'transcript_truncated'})
        self.assertEqual(self.rows_of('derived-timeout', 'timeout')[0], set())

    def test_the_first_row_in_the_table_wins(self):
        self.assertEqual(compare.first_row({'call_mismatch', 'model_service'}), 'model_service')
        self.assertEqual(compare.first_row({'call_mismatch', 'usage_limit', 'permission_mode'}), 'usage_limit')
        self.assertIsNone(compare.first_row(set()))

    def stream(self, *events):
        """A stream of stdout events, the prompt first unless `prompt_at` puts events before it."""
        lines = []
        for event in events:
            if event == 'PROMPT':
                lines.append(compare.Line(len(lines), 'stdin', {'text': 'p'}, None, True))
            else:
                lines.append(compare.Line(len(lines), 'stdout', event, None, True))
        return lines

    def result(self, **members):
        return {'type': 'result', 'subtype': 'success', 'is_error': False, **members}

    def test_a_rejected_rate_event_before_the_prompt_places_no_usage_limit(self):
        rejected = {'type': 'rate_limit_event', 'rate_limit_info': {'status': 'rejected'}}
        rows, facts = compare.stream_rows(self.stream(rejected, 'PROMPT', self.result()), 'result')
        self.assertEqual((rows, facts['rejected_rate']), (set(), 0))
        rows, facts = compare.stream_rows(self.stream('PROMPT', rejected, self.result()), 'result')
        self.assertEqual((rows, facts['rejected_rate']), ({'usage_limit'}, 1))

    def test_a_null_cost_is_absent_and_charges_the_worst_case(self):
        # LS29 / oracle.py capture_cost: `total_cost_usd: null` reports no cost.
        rows, facts = compare.stream_rows(self.stream('PROMPT', self.result(total_cost_usd=None)), 'result')
        self.assertEqual(rows, set())
        self.assertTrue(facts['classified'])
        self.assertEqual(compare.cost_rule('result', facts, compare.Decimal('5.78')), (None, compare.Decimal('5.78')))
        rows, facts = compare.stream_rows(self.stream('PROMPT', self.result(total_cost_usd=compare.Decimal('0.25'))), 'result')
        self.assertEqual(compare.cost_rule('result', facts, compare.Decimal('5.78')), (compare.Decimal('0.25'), compare.Decimal('0.25')))

    def test_a_result_ls29_cannot_classify_places_only_transcript_unclassified(self):
        cases = {
            'success with is_error true and a negative cost': self.result(is_error=True, total_cost_usd=-1),
            'unknown subtype with is_error true': {'type': 'result', 'subtype': 'weird', 'is_error': True},
            'success with a string cost': self.result(total_cost_usd='0.1'),
            'is_error not a boolean': self.result(is_error='no'),
            'permission_denials not an array': self.result(permission_denials='no'),
            'permission_denials holding a non-object': self.result(permission_denials=[1]),
        }
        for name, event in cases.items():
            with self.subTest(name):
                rows, facts = compare.stream_rows(self.stream('PROMPT', event), 'harness_stop')
                self.assertEqual(rows, {'transcript_unclassified'})
                self.assertEqual(facts['unclassified_results'], 1)
                self.assertEqual(compare.cost_rule('harness_stop', facts, compare.Decimal('5.78')), (None, compare.Decimal('5.78')))
        # A classifiable result with is_error true is the model-service row.
        rows, _ = compare.stream_rows(self.stream('PROMPT', self.result(is_error=True)), 'result')
        self.assertEqual(rows, {'model_service'})

    def test_e20_bounds_on_a_reported_cost(self):
        D = compare.Decimal
        unclassifiable = {
            'a 7-digit exponent': D('1E+1000000'),
            'a 7-digit negative exponent': D('1E-1000000'),
            'more than 4,096 digits': 10 ** 4096 + 1,
        }
        classifiable = {
            'a 6-digit exponent': D('1E+999999'),
            'zero with a huge exponent': D('0E+99999999'),
            'trailing zeros are not digits': 10 ** 5000,
            '4,096 digits': int('1' * 4096),
        }
        for name, cost in unclassifiable.items():
            with self.subTest(name):
                rows, facts = compare.stream_rows(self.stream('PROMPT', self.result(total_cost_usd=cost)), 'harness_stop')
                self.assertEqual((rows, facts['unclassified_results']), ({'transcript_unclassified'}, 1))
        for name, cost in classifiable.items():
            with self.subTest(name):
                rows, facts = compare.stream_rows(self.stream('PROMPT', self.result(total_cost_usd=cost)), 'result')
                self.assertEqual((rows, facts['unclassified_results']), (set(), 0))

    def test_interrupt_and_a_harness_stop_without_cost_are_charged_the_worst_case(self):
        _, facts = compare.stream_rows(self.stream('PROMPT', self.result(total_cost_usd=compare.Decimal('0.3'))), 'result')
        worst = compare.Decimal('5.78')
        self.assertEqual(compare.cost_rule('interrupt', facts, worst), (None, worst))
        self.assertEqual(compare.cost_rule('timeout', facts, worst), (None, worst))
        self.assertEqual(compare.cost_rule('no_result', facts, worst), (None, worst))
        self.assertEqual(compare.cost_rule('harness_stop', facts, worst), (compare.Decimal('0.3'), compare.Decimal('0.3')))
        _, bare = compare.stream_rows(self.stream('PROMPT'), 'harness_stop')
        self.assertEqual(compare.cost_rule('harness_stop', bare, worst), (None, worst))

    def test_an_init_event_without_a_permission_mode_places_no_row(self):
        init = {'type': 'system', 'subtype': 'init'}
        self.assertEqual(compare.stream_rows(self.stream('PROMPT', init, self.result()), 'result')[0], set())
        self.assertEqual(compare.stream_rows(self.stream('PROMPT', {**init, 'permissionMode': 'plan'}, self.result()), 'result')[0], {'permission_mode'})
        self.assertEqual(compare.stream_rows(self.stream('PROMPT', {**init, 'permissionMode': None}, self.result()), 'result')[0], {'permission_mode'})

    def test_event_counts_of_the_derived_captures(self):
        for name, key in (('derived-model-service-retry', 'api_retry'), ('derived-model-service-message', 'synthetic'),
                          ('derived-usage-limit', 'rejected_rate'), ('derived-transcript-unclassified', 'unclassified_results')):
            with self.subTest(name):
                self.assertGreaterEqual(self.rows_of(name)[1][key], 1)
        self.assertEqual(self.rows_of('t01-task')[1]['api_retry'], 0)

    def test_permission_rows(self):
        def lines(init_mode, denials):
            return [
                compare.Line(0, 'stdin', {'text': 'p'}, None, True),
                compare.Line(1, 'stdout', {'type': 'system', 'subtype': 'init', 'permissionMode': init_mode}, None, True),
                compare.Line(2, 'stdout', {'type': 'result', 'subtype': 'success', 'is_error': False, 'permission_denials': denials}, None, True),
            ]
        self.assertEqual(compare.stream_rows(lines('default', []), 'result')[0], set())
        self.assertEqual(compare.stream_rows(lines('acceptEdits', []), 'result')[0], {'permission_mode'})
        self.assertEqual(compare.stream_rows(lines('default', [{'tool_name': 'mcp__service__x'}]), 'result')[0], {'permission_mode'})
        self.assertEqual(compare.stream_rows(lines('default', [{'tool_name': 'Bash'}]), 'result')[0], set())
        self.assertEqual(compare.stream_rows(lines('default', 'no'), 'result')[0], {'transcript_unclassified'})


class CanonicalJson(unittest.TestCase):
    def test_rfc8785_numbers_and_key_order(self):
        value = json.loads('{"numbers":[333333333.33333329,1E30,4.50,2e-3,0.000000000000000000000000001],"string":"\\u20ac$\\u000F\\nA\'B\\"\\\\\\\\\\"/","literals":[null,true,false]}', parse_float=compare.Decimal)
        self.assertEqual(
            compare.jcs(value),
            '{"literals":[null,true,false],"numbers":[333333333.3333333,1e+30,4.5,0.002,1e-27],"string":"€$\\u000f\\nA\'B\\"\\\\\\\\\\"/"}')

    def test_keys_sort_by_utf16_code_units(self):
        self.assertEqual(compare.jcs({'\ufb33': 1, '\U0001f600': 2}), '{"\U0001f600":2,"\ufb33":1}')

    def test_the_fixture_digest_is_the_stored_one(self):
        observation = json.loads((FIXTURE / 'store/1/observation.json').read_text())
        self.assertEqual(compare.digest_of({'id': 'b'}), observation['calls'][0]['arguments_sha256'])


if __name__ == '__main__':
    unittest.main()
