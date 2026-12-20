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

    def write_record(self, trials, failures=(), spent='0', name='record.json', null_failures=0):
        """A stored run record listing the given launches (json-shapes 23)."""
        record = self.tmp / name
        record.write_text(json.dumps({'steering': {
            'trials': [{'launch': n} for n in trials],
            'launch_failures': [{'launch': n, 'prompt': 'p', 'row': 'launch_helper'} for n in failures]
            + [{'launch': None, 'prompt': None, 'row': 'launch_subject'} for _ in range(null_failures)],
            'spent': spent}}))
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
            elif launch.get('status') in ('launch_failed', 'stopped'):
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
        spent = json.loads(out)['run']['cost_charged_recomputed'] if code in (0, 1, 3) and out.strip().startswith('{') else '0'
        return self.write_record(trials, failures, spent)

    def compare(self, *extra, api=True, writes=('create_item',), record=True):
        """Smoke 1 with the API log, or smoke 2 with none; JSON output. A record of the store is passed unless the
        test passes its own `--record` or `record=False`."""
        extra = list(extra)
        if record and '--record' not in extra:
            extra += ['--record', str(self.stored_record(*extra, api=api, writes=writes))]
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
        code, out, _ = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item', '--record', str(self.stored_record()))
        self.assertEqual(code, 0)
        self.assertEqual(out.splitlines()[0], 'steering smoke comparison: clean')
        self.assertIn('trials whose stored listing was re-checked: 2', out)
        self.assertIn('call_seconds_upper_bound', out)
        self.assertIn('2 measured pairs', out)

    def test_public_summary_holds_no_names_arguments_or_paths(self):
        record = str(self.stored_record())
        for extra in ([], ['--json']):
            code, out, _ = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item', '--record', record, '--public-summary', *extra)
            self.assertEqual(code, 0)
            for forbidden in ('get_item', 'create_item', 'look-up-item', 'add-item', str(self.tmp), '/', 'mcp__'):
                self.assertNotIn(forbidden, out)
            self.assertIn('2.1.346', out)
        _, text, _ = run('--smoke', '1', '--store', str(self.store), '--api-log', str(self.log), '--write-tool', 'create_item', '--record', record, '--public-summary')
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
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory_owner'])
        self.assertIn('cost 0.51, over its limit 0.5', report['advisories'][0]['detail'])
        self.assertIn('DR14', report['advisories'][0]['detail'])

    def test_cost_over_half_a_dollar_with_another_end_is_a_difference(self):
        # An end kind of turn_limit does not account for a dollar overrun.
        def costly(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(total_cost_usd=0.51, subtype='error_max_turns')
            return rows
        self.edit_transcript(1, costly)
        self.edit_observation(1, lambda o: o.update(end='turn_limit', outcome='not_held', cost_reported='0.51', cost_charged='0.51'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))

    def test_wall_time_over_1200_seconds_by_the_resolution_is_an_advisory(self):
        # 1201 s is 1 s over: within the 1 s resolution, so for the owner (DR14).
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:40:03Z'))
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, report['differences']), (0, []))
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

    def test_a_turn_count_over_the_limit_without_its_end_kind(self):
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value']['num_turns'] = 13
            return rows
        self.edit_transcript(1, turns)
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertIn('turns 13 is over its limit 12', report['differences'][0]['detail'])

    def test_a_limit_the_end_kind_accounts_for_is_not_a_difference(self):
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(num_turns=13, subtype='error_max_turns')
            return rows
        self.edit_transcript(1, turns)
        self.edit_observation(1, lambda o: o.update(end='turn_limit', outcome='not_held'))
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))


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

    def test_dropped_journal_line_stored_as_the_spec_says_is_clean(self):
        # LS27: the call is unjournaled, the row is call_mismatch, the end stays.
        self.edit_transcript(1, self.drop_journal)

        def stored(observation):
            observation['calls'][1]['fate'] = 'unjournaled'
            observation['errored_row'] = 'call_mismatch'
        self.edit_observation(1, stored)
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 0, report['differences'])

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

    def test_a_forwarded_tool_the_script_cannot_map_is_api_unmapped(self):
        def rename(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['name'] == 'get_item':
                    row['value']['name'] = 'list_items'
                for block in (row['value'].get('message', {}).get('content', []) if row['channel'] == 'stdout' else []):
                    if isinstance(block, dict) and block.get('name') == 'mcp__service__get_item':
                        block['name'] = 'mcp__service__list_items'
            return rows
        self.edit_transcript(1, rename)
        self.edit_observation(1, lambda o: o['calls'][0].update(name='list_items'))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('api_unmapped', self.kinds(report))

    def test_wrong_cost(self):
        self.edit_observation(17, lambda o: o.update(cost_charged='9.99'))
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_charged']))
        self.edit_observation(17, lambda o: o.update(cost_charged='0.0303039', cost_reported='0.0303038'))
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
            rows[3]['seq'] = 99
            return rows
        self.edit_transcript(1, gap, renumber=False)
        code, report, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_seq']))

    def test_a_sent_prompt_with_no_observation_record(self):
        (self.store / '17' / 'observation.json').unlink()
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
        # An observation about the agent: counted, and no difference.
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['dr13']['unserved_name_calls'], 1)


class SelectionAndPopulation(Fixture):
    def add_launch_failure(self, number, row, cost=None, status='launch_failed'):
        directory = self.store / str(number)
        directory.mkdir()
        launch = json.loads((self.store / '17' / 'launch.json').read_text())
        launch.update(launch=number, status=status, row=row, cost=cost)
        (directory / 'launch.json').write_text(json.dumps(launch))
        return directory

    def make_recovered(self, trial):
        (self.store / str(trial) / 'transcript.jsonl').unlink()

        def recover(o):
            o.update(recovered=True, end='interrupt', errored_row='recovered', calls=None, first_call=None, refusals=None, upstream=None,
                     events=None, models=None, claude_code_version=None, pql_build=None, transcript=None, cost_reported=None,
                     cost_charged='5.78', outcome='not_held')
        self.edit_observation(trial, recover)

    def test_a_launch_isolation_failure_is_counted_and_makes_the_run_incomplete(self):
        self.add_launch_failure(18, 'launch_isolation', '0.01')
        code, report, _ = self.compare()
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual(report['status'], 'incomplete')
        self.assertEqual(report['dr13']['launch_isolation'], 1)
        self.assertEqual(report['launch_failures']['by_row'], {'launch_isolation': 1})
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_isolation'])
        self.assertEqual(report['run']['launch_cost_reported'], '0.01')
        self.assertEqual(report['run']['cost_charged_recomputed'], '0.0706078')
        self.assertEqual((report['run']['cost_reported_recomputed'], report['run']['cost_reported_recorded']), ('0.0706078', '0.0706078'))
        self.assertEqual(report['dr13']['errored_rows'], {'launch_isolation': 1})

    def test_a_launch_failure_beside_a_difference_exits_one(self):
        self.edit_observation(17, lambda o: o.update(cost_charged='9.99'))
        self.add_launch_failure(18, 'launch_isolation', '0.01')
        code, report, _ = self.compare(api=False)
        self.assertEqual((code, self.kind_list(report)), (1, ['cost_charged']))
        self.assertEqual(report['dr13']['launch_isolation'], 1)

    def test_launch_failures_by_row_and_stops(self):
        self.add_launch_failure(18, 'launch_helper')
        self.add_launch_failure(19, 'launch_helper', '0.02')
        self.add_launch_failure(20, None, None, status='stopped').joinpath('launch.json').write_text(
            json.dumps({**json.loads((self.store / '17' / 'launch.json').read_text()), 'launch': 20, 'status': 'stopped', 'stop': 'condition_changed', 'row': None, 'cost': None}))
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 3)
        self.assertEqual(report['launch_failures']['by_row'], {'launch_helper': 2, 'stopped:condition_changed': 1})
        self.assertEqual(report['launch_failures']['without_reported_cost'], 2)
        self.assertEqual(report['dr13']['launch_helper'], 2)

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
        record = self.write_record([1, 17], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, report['differences']), (0, []))
        self.assertFalse(any('spent against the stored record' in item for item in report['not_measurable']))
        record = self.write_record([1, 17], spent='0.07')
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
        # A reused API log still holds trial 1's requests; the record lists only launch 17 and --since follows trial 1.
        record = self.write_record([17], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z')
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['run']['trials'], 1)
        self.assertEqual(report['api']['before_since'], 3)
        self.assertEqual((report['api']['expected'], report['api']['seen']), (2, 2))
        # without --since the whole log is used, and trial 1's requests are extras
        code, report, _ = self.compare('--record', str(record))
        self.assertEqual((code, set(self.kind_list(report))), (1, {'api_extra'}))
        self.assertEqual(report['api']['before_since'], 0)

    def test_the_record_selects_launches_not_since(self):
        # a launch the record does not list is not compared, whatever its time
        record = self.write_record([1], spent='0.0303039')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual((report['run']['trials'], report['run']['launches_not_in_record']), (1, 1))

    def test_a_listed_launch_missing_from_the_store_is_a_difference(self):
        record = self.write_record([1, 17, 40], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        # the missing launch is also a count the record and the store disagree on
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_missing', 'record_count']))
        self.assertEqual(report['differences'][0]['trial'], 40)

    def test_the_records_counts_are_compared_with_the_selection(self):
        # the record lists a launch failure the store holds as a trial, and no second trial
        record = self.write_record([1], failures=[17], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual(code, 1)
        self.assertEqual(self.kind_list(report), ['record_count', 'record_count'])
        # a failure at the tool-list check lists no launch and is not compared with the store
        record = self.write_record([1, 17], spent='0.0606078', null_failures=1)
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual(report['run']['record_launch_failures_without_launch'], 1)

    def test_a_recovered_trial_the_record_lists_is_selected_whatever_since_says(self):
        self.make_recovered(1)
        record = self.write_record([1, 17], spent='5.8103039')
        # --since follows trial 1's prompt-sent mark (01:20:02Z): selection by --since would drop it
        code, report, _ = self.compare('--record', str(record), '--since', '2026-12-20T01:20:05Z')
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['recovered'])
        self.assertEqual((report['run']['trials'], report['run']['recovered'], report['run']['launches_before_since']), (2, 1, 0))
        self.assertEqual(report['run']['cost_charged_recomputed'], '5.8103039')

    def test_a_launch_left_launched_is_unrecovered_and_incomplete(self):
        directory = self.add_launch_failure(18, None, None, status='launched')
        record = self.write_record([1, 17], failures=[18], spent='0.0606078')
        code, report, _ = self.compare('--record', str(record), api=False)
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_unrecovered'])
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
        self.assertEqual(code, 3)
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
        self.assertEqual(report['dr13']['derived_rows_per_trial'], {'1': ['model_service'], '17': []})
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
        self.assertEqual((code, report['differences']), (0, []))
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
        launch = json.loads((self.store / '17' / 'launch.json').read_text())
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
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['unverified_row'])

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
        self.assertEqual((code, self.kind_list(report)), (1, ['wall_time']))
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
        self.add_launch_failure(18, 'launch_helper')
        record = str(self.stored_record(api=False))
        forbidden = ('get_item', 'create_item', 'search_items', 'look-up-item', 'add-item', 'gold', 'toolu', 'planted', 'mcp__', 'transcript', str(self.tmp), '/')
        for extra in ([], ['--json']):
            code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item',
                               '--record', record, '--public-summary', *extra)
            self.assertEqual(code, 1, out)
            for text in forbidden:
                self.assertNotIn(text, out)
            self.assertIn('limit', out)
            self.assertIn('latency_no_result', out)
            self.assertIn('launch_failure', out)
        code, out, _ = run('--smoke', '2', '--store', str(self.store), '--no-api-log', '--write-tool', 'create_item',
                           '--record', record, '--public-summary', '--json')
        summary = json.loads(out)
        self.assertEqual(summary['differences_by_kind'], {'limit': 1})
        self.assertEqual(summary['incomplete_by_kind'], {'latency_no_result': 1, 'launch_failure': 1})
        self.assertEqual(summary['launch_failures'], {'count': 1, 'by_row': {'launch_helper': 1}})

    # --- LS32 step 4: the stored pre-prompt listing ---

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
        self.assertIsNone(expect('list_items', {}))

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
        (self.store / '17' / 'observation.json').write_text('{')
        self.assertEqual(self.code(*self.smoke2()), 2)

    def test_malformed_launch_record_is_an_error(self):
        (self.store / '17' / 'launch.json').write_text('[]')
        self.assertEqual(self.code(*self.smoke2()), 2)

    def test_missing_frozen_list_and_store_are_errors(self):
        (self.store / 'frozen.json').unlink()
        self.assertEqual(self.code(*self.smoke2()), 2)
        self.assertEqual(self.code('--smoke', '2', '--store', str(self.tmp / 'nowhere'), '--no-api-log', '--no-write-tools'), 2)

    def test_an_empty_store_is_an_error(self):
        shutil.rmtree(self.store / '1')
        shutil.rmtree(self.store / '17')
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
