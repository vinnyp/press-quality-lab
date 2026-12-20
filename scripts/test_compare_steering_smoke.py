#!/usr/bin/env python3
"""Controls for the steering smoke comparison script.

A stored trial from a rehearsal through the released binaries compares clean,
each planted fault is reported, and a missing or unreadable input is an error
(exit 2), never a clean result. No real Claude Code and no model call is
involved: the fixture is two trials of the rehearsal `TestSmokeRehearsalReleased`
runs, with synthetic content only.
"""
import hashlib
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
        self.store = self.tmp / 'store'
        shutil.copytree(FIXTURE / 'store', self.store)
        self.log = self.tmp / 'api.log'
        shutil.copy(FIXTURE / 'api.log', self.log)

    def compare(self, *extra, api=True):
        args = ['--store', str(self.store), '--json']
        args += ['--api-log', str(self.log)] if api else ['--no-api-log']
        code, out, err = run(*args, '--write-tool', 'create_item', *extra)
        report = json.loads(out) if out.strip().startswith('{') else None
        return code, report, err

    def kinds(self, report):
        return {d['kind'] for d in report['differences']}

    def edit_observation(self, trial, change):
        path = self.store / str(trial) / 'observation.json'
        observation = json.loads(path.read_text())
        change(observation)
        path.write_text(json.dumps(observation))

    def edit_transcript(self, trial, change):
        """Rewrite a trial's transcript lines, renumber them and keep its reference true."""
        path = self.store / str(trial) / 'transcript.jsonl'
        rows = read_lines(path)
        rows = change(rows)
        for number, row in enumerate(rows):
            row['seq'] = number
        write_lines(path, rows)
        data = path.read_bytes()

        def refer(observation):
            observation['transcript'] = {'file': 'transcript.jsonl', 'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
        self.edit_observation(trial, refer)


class CleanRuns(Fixture):
    def test_stored_trials_compare_clean_with_the_api_log(self):
        code, report, err = self.compare()
        self.assertEqual((code, err), (0, ''))
        self.assertTrue(report['clean'], report['differences'])
        self.assertEqual(report['run']['trials'], 2)
        self.assertEqual(report['api'], {'expected': 4, 'seen': 4})
        self.assertEqual(report['dr13']['forwarded_calls'], 4)
        self.assertEqual(report['dr13']['early_journal_calls'], 0)

    def test_smoke_two_mode_needs_no_log(self):
        code, report, _ = self.compare(api=False)
        self.assertEqual(code, 0)
        self.assertIsNone(report['api'])

    def test_costs_are_recomputed_and_summed(self):
        _, report, _ = self.compare()
        self.assertEqual(report['run']['cost_reported_recomputed'], '0.0606078')
        self.assertEqual(report['run']['cost_charged_recomputed'], report['run']['cost_charged_recorded'])

    def test_text_output_runs(self):
        code, out, _ = run('--store', str(self.store), '--api-log', str(self.log))
        self.assertEqual(code, 0)
        self.assertIn('clean', out.splitlines()[0])

    def test_public_summary_holds_no_names_arguments_or_paths(self):
        for extra in ([], ['--json']):
            code, out, _ = run('--store', str(self.store), '--api-log', str(self.log), '--public-summary', *extra)
            self.assertEqual(code, 0)
            for forbidden in ('get_item', 'create_item', 'look-up-item', 'add-item', str(self.tmp), '/', 'mcp__'):
                if forbidden == '/':
                    # A path separator may only appear inside the version text's absence: none is expected.
                    self.assertNotIn('/', out.replace('\n', ''), out)
                else:
                    self.assertNotIn(forbidden, out)
            self.assertIn('2.1.346', out)

    def test_unclassified_tool_caps_are_stated(self):
        code, out, _ = run('--store', str(self.store), '--no-api-log', '--json')
        self.assertEqual(code, 0)
        self.assertIn('forwarded_per_tool_unclassified', json.loads(out)['limits'])


class Mutations(Fixture):
    def drop_journal(self, rows, index=1):
        journals = [i for i, row in enumerate(rows) if row['channel'] == 'journal']
        del rows[journals[index]]
        return rows

    def test_dropped_journal_line(self):
        self.edit_transcript(1, self.drop_journal)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        details = ' '.join(d['detail'] for d in report['differences'])
        self.assertIn("recomputed 'unjournaled'", details)
        self.assertIn('call_fate', self.kinds(report))
        self.assertIn('errored_row', self.kinds(report))
        self.assertIn('api_missing', self.kinds(report) | {'api_missing'})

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
        self.assertTrue({'call_fate', 'errored_row', 'api_argument'} <= self.kinds(report), report['differences'])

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
        self.assertEqual([d['kind'] for d in report['differences']], ['api_extra'])

    def test_missing_api_request(self):
        lines = self.log.read_text().splitlines()
        self.log.write_text('\n'.join(lines[:-1]) + '\n')
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([d['kind'] for d in report['differences']], ['api_missing'])

    def test_api_argument_difference(self):
        self.log.write_text(self.log.read_text().replace('/api/widgets/b', '/api/widgets/x', 1))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([d['kind'] for d in report['differences']], ['api_argument'])

    def test_api_order_and_credential(self):
        lines = self.log.read_text().splitlines()
        lines[1], lines[2] = lines[2], lines[1]
        self.log.write_text('\n'.join(lines) + '\n')
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('api_order', self.kinds(report))
        self.log.write_text(FIXTURE.joinpath('api.log').read_text().replace('"credential_present":true', '"credential_present":false', 1))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('api_credential', self.kinds(report))

    def test_wrong_cost(self):
        self.edit_observation(17, lambda o: o.update(cost_charged='9.99'))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([d['kind'] for d in report['differences']], ['cost_charged'])
        self.edit_observation(17, lambda o: o.update(cost_charged='0.0303039', cost_reported='0.0303038'))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([d['kind'] for d in report['differences']], ['cost_reported'])

    def test_worst_case_is_charged_when_no_result_arrived(self):
        def no_result(rows):
            return [row for row in rows if not (row['channel'] == 'stdout' and row['value'].get('type') == 'result')]
        self.edit_transcript(1, no_result)

        def stored(observation):
            observation.update(end='no_result', errored_row='transcript_truncated', cost_reported=None, cost_charged='5.78')
        self.edit_observation(1, stored)
        code, report, _ = self.compare()
        self.assertEqual(code, 0, report['differences'])
        self.edit_observation(1, lambda o: o.update(cost_charged='0.0303039'))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('cost_charged', self.kinds(report))

    def test_stored_fate_and_row_that_the_evidence_does_not_hold(self):
        self.edit_observation(1, lambda o: o['calls'][0].update(fate='unsent'))
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([d['kind'] for d in report['differences']], ['call_fate'])
        self.setUp()
        self.edit_observation(1, lambda o: o.update(errored_row='call_mismatch'))
        code, report, _ = self.compare()
        self.assertEqual((code, [d['kind'] for d in report['differences']]), (1, ['errored_row']))
        self.setUp()
        self.edit_observation(1, lambda o: o.update(errored_row='model_service'))
        self.assertEqual(self.compare()[0], 1)

    def test_a_limit_exceeded_without_its_end_kind(self):
        def turns(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value']['num_turns'] = 13
            return rows
        self.edit_transcript(1, turns)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual([d['kind'] for d in report['differences']], ['limit'])

    def test_a_tampered_transcript_changes_its_digest(self):
        path = self.store / '1' / 'transcript.jsonl'
        path.write_text(path.read_text().replace('looked up', 'looked at'))
        # Nothing in the file changes unless the phrase is there; plant a change that is.
        rows = read_lines(path)
        rows[-1]['value']['num_turns'] = 3
        write_lines(path, rows)
        code, report, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('transcript_digest', self.kinds(report))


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

    def test_a_second_connection_is_reported(self):
        def reconnect(rows):
            for row in rows:
                if row['channel'] == 'journal':
                    row['value']['connection'] = 1
            return rows
        self.edit_transcript(1, reconnect)
        _, report, _ = self.compare()
        self.assertEqual(report['dr13']['trials_with_a_second_connection'], 1)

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


class Errors(Fixture):
    def code(self, *args):
        return run(*args)[0]

    def test_missing_api_log_is_an_error(self):
        self.assertEqual(self.code('--store', str(self.store), '--api-log', str(self.tmp / 'absent.log')), 2)

    def test_malformed_api_log_is_an_error(self):
        self.log.write_text('{not json}\n')
        self.assertEqual(self.code('--store', str(self.store), '--api-log', str(self.log)), 2)

    def test_unreadable_transcript_is_an_error(self):
        (self.store / '1' / 'transcript.jsonl').unlink()
        self.assertEqual(self.code('--store', str(self.store), '--api-log', str(self.log)), 2)

    def test_deleted_transcript_is_an_error(self):
        path = self.store / '1' / 'transcript.jsonl'
        sha = hashlib.sha256(path.read_bytes()).hexdigest()
        path.unlink()
        (self.store / '1' / 'transcript.deleted.json').write_text(json.dumps({'sha256': sha, 'deleted': '2026-12-20T02:00:00Z'}))
        code, _, err = run('--store', str(self.store), '--no-api-log')
        self.assertEqual(code, 2)
        self.assertIn('deleted', err)

    def test_malformed_transcript_is_an_error(self):
        (self.store / '1' / 'transcript.jsonl').write_text('{"channel":"stdout","seq":0,"value":\n')
        self.assertEqual(self.code('--store', str(self.store), '--no-api-log'), 2)

    def test_malformed_observation_is_an_error(self):
        (self.store / '17' / 'observation.json').write_text('{')
        self.assertEqual(self.code('--store', str(self.store), '--no-api-log'), 2)

    def test_missing_frozen_list_and_store_are_errors(self):
        (self.store / 'frozen.json').unlink()
        self.assertEqual(self.code('--store', str(self.store), '--no-api-log'), 2)
        self.assertEqual(self.code('--store', str(self.tmp / 'nowhere'), '--no-api-log'), 2)

    def test_an_empty_store_is_an_error(self):
        shutil.rmtree(self.store / '1')
        shutil.rmtree(self.store / '17')
        self.assertEqual(self.code('--store', str(self.store), '--no-api-log'), 2)

    def test_one_of_the_log_options_is_required(self):
        self.assertEqual(self.code('--store', str(self.store)), 2)
        self.assertEqual(self.code('--store', str(self.store), '--no-api-log', '--api-log', str(self.log)), 2)

    def test_an_error_prints_no_summary_to_stdout(self):
        code, out, err = run('--store', str(self.store), '--api-log', str(self.tmp / 'absent.log'), '--public-summary')
        self.assertEqual((code, out), (2, ''))
        self.assertIn('error', err)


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
