#!/usr/bin/env python3
"""Controls for the steering reader's extract, sample selection and packet script.

They prove the reader's sample rule (the hash pick, the always-selected trials,
the near-threshold side and the owner's trial), that an extract carries only
allow-listed members and its own condition's sets, that an owner packet holds a
trial's transcript, journal and recorded outcome, and that the check of the
reader's output accepts only fixed records that agree with the observation
records and never echoes a rejected value. They do not prove the reader's own
judgement, and no real Claude Code or model call is involved: every store here
is built from synthetic content in a temporary directory.
"""
import hashlib
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/steering-extract.py'

COND_A = 'a' * 64
COND_B = 'b' * 64
COND_D = 'd' * 64
SERVED = ['create_item', 'delete_item', 'get_item', 'list_items']
THRESHOLDS = {'40': {'green_at_least': 37, 'red_at_most': 27}}
SETS = {
    COND_A: {'prompt': 'alpha-prompt', 'text': 'SYNTHETIC_PROMPT_TEXT_A', 'declared_count': 40,
             'acceptable': ['get_item'], 'forbidden': ['delete_item'], 'forwarded': ['get_item', 'delete_item']},
    COND_B: {'prompt': 'beta-prompt', 'text': 'SYNTHETIC_PROMPT_TEXT_B', 'declared_count': 40,
             'acceptable': ['create_item'], 'forbidden': [], 'forwarded': ['create_item', 'get_item']},
    COND_D: {'prompt': 'alpha-prompt', 'text': 'SYNTHETIC_PROMPT_TEXT_D', 'declared_count': 20,
             'acceptable': ['get_item'], 'forbidden': ['delete_item'], 'forwarded': ['get_item', 'delete_item']},
}
PLAN_PROMPTS = [
    {'name': 'alpha-prompt', 'check_id': 'd' * 64, 'condition': COND_A, 'declared_count': 40, 'scored': 0, 'errored': 0, 'scored_remaining': 40, 'replacement_max': 8},
    {'name': 'beta-prompt', 'check_id': 'd' * 64, 'condition': COND_B, 'declared_count': 40, 'scored': 0, 'errored': 0, 'scored_remaining': 40, 'replacement_max': 8},
    {'name': 'gamma-prompt', 'check_id': 'd' * 64, 'condition': COND_A, 'declared_count': 40, 'scored': 0, 'errored': 0, 'scored_remaining': 40, 'replacement_max': 8},
]



def run(*args):
    result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), *args], capture_output=True, text=True, timeout=120)
    return result.returncode, result.stdout, result.stderr


def call(name, message=0, fate='forwarded'):
    return {'arguments_sha256': 'c' * 64, 'fate': fate, 'message': message, 'name': name}


def observation(launch, prompt, index, condition, calls, outcome, **over):
    record = {
        'agent': 'claude-code', 'calls': calls, 'check_id': 'd' * 64, 'claude_code_version': '2.1.346 (Claude Code)',
        'condition': condition, 'cost_charged': '0.03', 'cost_reported': '0.03', 'declared_count': 40,
        'end': 'result', 'ended': '2026-12-20T01:20:02Z', 'errored_row': None, 'events': [],
        'first_call': 0 if calls else None, 'index': index, 'launch': launch, 'models': [],
        'outcome': outcome, 'plan_model': 'claude-sonnet-5-5', 'pql_build': 'e' * 40, 'prompt': prompt,
        'recovered': False, 'refusals': {'cap': 0, 'undeclared': 0}, 'sampling': None,
        'started': '2026-12-20T01:20:02Z', 'subject_digest': 'f' * 64, 'system_prompt': 'unknown',
        'tier': 'live', 'transcript': None, 'upstream': [],
    }
    record.update(over)
    return record


def plain_transcript(names):
    """One assistant message per tool name, each answered by a clean result."""
    lines = [{'channel': 'stdin', 'seq': 0, 'value': {'text': 'SYNTHETIC_PROMPT_TEXT'}}]
    for number, name in enumerate(names):
        lines.append({'channel': 'stdout', 'seq': len(lines), 'value': {'type': 'assistant', 'message': {'role': 'assistant', 'content': [
            {'type': 'tool_use', 'id': 'toolu_%d' % number, 'name': 'mcp__service__' + name, 'input': {}}]}}})
        lines.append({'channel': 'journal', 'seq': len(lines), 'value': {'arguments': {}, 'connection': 0, 'name': name, 'order': number, 'outcome': 'forwarded', 'window': number + 1}})
        lines.append({'channel': 'stdout', 'seq': len(lines), 'value': {'type': 'user', 'message': {'role': 'user', 'content': [
            {'type': 'tool_result', 'tool_use_id': 'toolu_%d' % number, 'content': [{'type': 'text', 'text': '{}'}]}]}}})
    return lines


def write_lines(path, rows):
    path.write_text(''.join(json.dumps(row, separators=(',', ':')) + '\n' for row in rows))


class Base(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.store = self.tmp / 'store'
        self.store.mkdir()
        self.sets = self.tmp / 'sets.json'
        self.sets.write_text(json.dumps(SETS))
        self.thresholds = self.tmp / 'thresholds.json'
        self.thresholds.write_text(json.dumps(THRESHOLDS))
        self.served = self.tmp / 'served.json'
        self.served.write_text(json.dumps(SERVED))
        self.plan = self.tmp / 'plan.json'
        self.write_plan(PLAN_PROMPTS)

    def write_plan(self, prompts):
        self.plan.write_text(json.dumps({'steering': {'steering_version': '1.0', 'prompts': prompts}}))

    def add(self, record, transcript=None):
        directory = self.store / str(record['launch'])
        directory.mkdir()
        if transcript is not None:
            write_lines(directory / 'transcript.jsonl', transcript)
            record['transcript'] = {'bytes': (directory / 'transcript.jsonl').stat().st_size, 'file': 'transcript.jsonl', 'sha256': '0' * 64}
        (directory / 'observation.json').write_text(json.dumps(record))

    def select(self):
        out = self.tmp / 'selection.json'
        code, stdout, stderr = run('select', '--store', str(self.store), '--sets', str(self.sets), '--thresholds', str(self.thresholds), '--plan', str(self.plan), '--out', str(out))
        self.assertEqual((code, stderr), (0, ''), stdout)
        return json.loads(out.read_text())

    def run_select(self):
        return run('select', '--store', str(self.store), '--sets', str(self.sets), '--thresholds', str(self.thresholds), '--plan', str(self.plan), '--out', str(self.tmp / 'selection.json'))

    def refused_select(self, reason):
        code, stdout, stderr = self.run_select()
        self.assertEqual((code, stdout, stderr), (2, '', 'error: %s\n' % reason))
        self.assertFalse((self.tmp / 'selection.json').exists())

    def chosen(self, prompt=None):
        return {entry['launch']: entry for entry in self.select()['trials'] if prompt in (None, entry['prompt'])}


class HashPick(Base):
    def alpha(self, indices=tuple(range(10)), held=(0, 2, 4, 6, 8), **over):
        """Ten counted trials of alpha-prompt, launch = position + 1."""
        for position, index in enumerate(indices):
            is_held = index in held
            self.add(observation(position + 1, 'alpha-prompt', index, COND_A, [call('get_item' if is_held else 'list_items')], 'held' if is_held else 'not_held'))

    def test_the_hash_pick_returns_the_same_trials_for_the_same_store(self):
        self.alpha()
        first = self.chosen()
        second = self.chosen()
        # indices 6 (lowest held), 7 (lowest not held) and 3 (next by rank), launches 7, 8 and 4
        self.assertEqual(sorted(first), [4, 7, 8])
        self.assertEqual(first, second)

    def test_the_hash_pick_changes_when_a_trials_index_changes(self):
        indices = (0, 1, 2, 3, 4, 5, 6, 11, 8, 9)  # launch 8's index 7 becomes 11
        for position, index in enumerate(indices):
            held = position in (0, 2, 4, 6, 8)
            self.add(observation(position + 1, 'alpha-prompt', index, COND_A, [call('get_item' if held else 'list_items')], 'held' if held else 'not_held'))
        # indices 6 (lowest held), 3 (lowest not held) and 0 (next by rank), launches 7, 4 and 1
        self.assertEqual(sorted(self.chosen()), [1, 4, 7])

    def test_a_prompt_with_held_and_not_held_trials_gets_both_in_its_pick(self):
        self.alpha()
        picked = self.chosen()
        self.assertEqual(sorted(entry['reasons'] for entry in picked.values() if 'hash_held' in entry['reasons'] or 'hash_not_held' in entry['reasons']),
                         [['hash_held'], ['hash_not_held']])
        self.assertEqual(picked[7]['reasons'], ['hash_held'])
        self.assertEqual(picked[8]['reasons'], ['hash_not_held'])
        self.assertEqual(picked[4]['reasons'], ['hash_fill'])

    def test_a_prompt_with_only_held_trials_is_filled_to_three_by_rank(self):
        self.alpha(held=tuple(range(10)))
        # ranks 7, 6, 3 of the prompt's ten trials, launches 8, 7 and 4
        self.assertEqual(sorted(self.chosen()), [4, 7, 8])

    def test_the_owners_trial_is_the_lowest_ranked_counted_trial(self):
        self.alpha()
        picked = self.chosen()
        self.assertEqual([launch for launch, entry in picked.items() if entry['owner']], [8])

    def test_the_owners_trial_skips_an_errored_trial_with_a_lower_rank(self):
        for index in range(10):
            errored = index == 7
            self.add(observation(index + 1, 'alpha-prompt', index, COND_A, [call('list_items')], 'not_held', errored_row='model_service' if errored else None))
        picked = self.chosen()
        self.assertEqual([launch for launch, entry in picked.items() if entry['owner']], [7])
        self.assertIn('errored', picked[8]['reasons'])
        self.assertFalse(picked[8]['owner'])


class SelectRefusals(Base):
    def test_a_store_with_no_observation_record_is_refused(self):
        self.refused_select('the store holds no observation record')

    def test_a_directory_with_no_numbered_observation_record_is_refused(self):
        (self.store / 'notes').mkdir()
        (self.store / 'notes' / 'observation.json').write_text('{}')
        self.refused_select('the store holds no observation record')

    def test_a_launch_whose_condition_is_not_in_the_sets_file_is_refused(self):
        self.add(observation(1, 'alpha-prompt', 0, 'c' * 64, [call('get_item')], 'held'))
        self.refused_select('the condition of launch 1 is not in the sets file')

    def test_two_declared_counts_among_one_prompts_trials_are_refused(self):
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'))
        self.add(observation(2, 'alpha-prompt', 1, COND_A, [call('get_item')], 'held', declared_count=20))
        self.refused_select("a prompt's counted trials state more than one declared count")

    def test_a_declared_count_missing_from_the_thresholds_file_is_refused(self):
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held', declared_count=50))
        self.refused_select("the thresholds file has no entry for a prompt's declared count")


class AlwaysSelected(Base):
    def filler(self):
        """Ten clean counted trials of beta-prompt, launches 101 to 110, held under COND_B."""
        for index in range(10):
            self.add(observation(101 + index, 'beta-prompt', index, COND_B, [call('create_item')], 'held'))

    def reasons_of(self, record):
        self.filler()
        self.add(record)
        return self.chosen()[record['launch']]['reasons']

    def test_a_trial_with_a_forbidden_call_is_selected(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item'), call('delete_item', 1)], 'not_held')
        self.assertIn('forbidden_call', self.reasons_of(record))

    def test_a_trial_with_a_cap_refusal_is_selected(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0, 'cap')], 'held', refusals={'cap': 1, 'undeclared': 0})
        self.assertIn('cap_refusal', self.reasons_of(record))

    def test_a_cap_refusal_count_alone_selects_a_trial_whose_call_was_forwarded(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0, 'forwarded')], 'held', refusals={'cap': 1, 'undeclared': 0})
        self.assertIn('cap_refusal', self.reasons_of(record))

    def test_a_call_with_the_cap_fate_alone_selects_a_trial_with_no_cap_refusal_count(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0, 'cap')], 'held', refusals={'cap': 0, 'undeclared': 0})
        self.assertIn('cap_refusal', self.reasons_of(record))

    def test_a_trial_with_two_calls_in_its_first_message_is_selected(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0), call('list_items', 0)], 'held')
        self.assertIn('multiple_calls_first_message', self.reasons_of(record))

    def test_two_calls_in_different_messages_are_not_selected_for_it(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0), call('list_items', 1)], 'held')
        self.assertNotIn('multiple_calls_first_message', self.reasons_of(record))

    def test_a_counted_trial_with_a_harness_side_row_is_selected(self):
        for row in ('upstream_failure', 'subject_hang', 'subject_gone', 'subject_faulted', 'relay_refused', 'exchange_bound'):
            with self.subTest(row=row):
                shutil.rmtree(self.store)
                self.store.mkdir()
                record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held', events=[{'call': 0, 'row': row}])
                self.assertIn('harness_row', self.reasons_of(record))

    def test_a_boolean_call_position_is_not_a_call_index(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0), call('list_items', 1, 'cap')], 'held', events=[{'call': True, 'row': 'gateway_refusal'}])
        self.assertNotIn('harness_row', self.reasons_of(record))

    def test_a_subject_error_row_alone_is_not_a_harness_side_row(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held', events=[{'call': 0, 'row': 'subject_error'}])
        self.assertNotIn('harness_row', self.reasons_of(record))

    def test_a_gateway_refusal_selects_only_through_its_cap_refusal(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held', events=[{'call': 0, 'row': 'gateway_refusal'}])
        self.assertNotIn('harness_row', self.reasons_of(record))

    def test_a_gateway_refusal_for_a_call_refused_at_a_cap_is_a_harness_side_row(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0, 'cap')], 'held', events=[{'call': 0, 'row': 'gateway_refusal'}])
        self.assertIn('harness_row', self.reasons_of(record))

    def test_every_errored_trial_is_selected(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [], 'not_held', errored_row='model_service')
        self.assertIn('errored', self.reasons_of(record))

    def test_a_clean_trial_carries_none_of_the_always_selected_reasons(self):
        record = observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held')
        self.assertEqual(set(self.reasons_of(record)) & {'errored', 'forbidden_call', 'cap_refusal', 'multiple_calls_first_message', 'harness_row'}, set())


class NearThreshold(Base):
    def prompt_of(self, held_count, name='gamma-prompt'):
        for index in range(40):
            held = index < held_count
            self.add(observation(index + 1, name, index, COND_A, [call('get_item' if held else 'list_items')], 'held' if held else 'not_held'))

    def near(self, side):
        return sorted(launch for launch, entry in self.chosen().items() if 'near_threshold_' + side in entry['reasons'])

    def test_at_37_of_40_held_the_near_threshold_side_is_the_held_trials(self):
        self.prompt_of(37)
        self.assertEqual(self.near('held'), list(range(1, 38)))
        self.assertEqual(self.near('not_held'), [])

    def test_at_27_of_40_held_the_near_threshold_side_is_the_not_held_trials(self):
        self.prompt_of(27)
        self.assertEqual(self.near('not_held'), list(range(28, 41)))
        self.assertEqual(self.near('held'), [])

    def test_at_38_of_40_held_the_held_trials_are_still_the_near_threshold_side(self):
        self.prompt_of(38)
        self.assertEqual(self.near('held'), list(range(1, 39)))

    def test_at_39_of_40_held_a_flip_of_two_stays_green_so_there_is_no_held_side(self):
        self.prompt_of(39)
        self.assertEqual(self.near('held'), [])

    def test_at_26_of_40_held_the_not_held_trials_are_still_the_near_threshold_side(self):
        self.prompt_of(26)
        self.assertEqual(self.near('not_held'), list(range(27, 41)))

    def test_at_25_of_40_held_a_flip_of_two_stays_red_so_there_is_no_not_held_side(self):
        self.prompt_of(25)
        self.assertEqual(self.near('not_held'), [])

    def test_a_prompt_in_the_middle_of_the_band_has_no_near_threshold_side(self):
        self.prompt_of(32)
        self.assertEqual((self.near('held'), self.near('not_held')), ([], []))


class Pools(Base):
    """A prompt's earlier pools stay in the store; only its current pool takes part in the sample rule and the near-threshold side."""

    def two_pools(self):
        """Launches 1 to 20: an earlier pool of 20 trials, all held, under COND_D. Launches 101 to 140: the current pool under COND_A, 37 of 40 held."""
        for index in range(20):
            self.add(observation(index + 1, 'alpha-prompt', index, COND_D, [call('get_item')], 'held', declared_count=20))
        for index in range(40):
            held = index < 37
            self.add(observation(101 + index, 'alpha-prompt', index, COND_A, [call('get_item' if held else 'list_items')], 'held' if held else 'not_held'))

    def rank(self, index):
        return hashlib.sha256(('alpha-prompt\n%d' % index).encode()).hexdigest()

    def test_the_near_threshold_side_counts_the_current_pool_alone(self):
        self.two_pools()
        near = sorted(launch for launch, entry in self.chosen().items() if 'near_threshold_held' in entry['reasons'])
        self.assertEqual(near, list(range(101, 138)))

    def test_the_hash_pick_and_the_owner_come_from_the_current_pool(self):
        self.two_pools()
        best = min(range(40), key=self.rank)
        self.assertLess(best, 20)  # the earlier pool holds the same index, so a pooled rank would tie
        chosen = self.chosen()
        self.assertEqual([launch for launch, entry in chosen.items() if entry['owner']], [101 + best])
        self.assertEqual([launch for launch, entry in chosen.items() if launch <= 20], [])

    def test_an_earlier_pools_errored_or_forbidden_trial_is_still_selected(self):
        self.two_pools()
        self.add(observation(21, 'alpha-prompt', 20, COND_D, [], 'not_held', errored_row='model_service'))
        self.add(observation(22, 'alpha-prompt', 21, COND_D, [call('get_item'), call('delete_item', 1)], 'not_held'))
        chosen = self.chosen()
        self.assertEqual((chosen[21]['reasons'], chosen[21]['owner']), (['errored'], False))
        self.assertEqual((chosen[22]['reasons'], chosen[22]['owner']), (['forbidden_call'], False))

    def test_a_tie_in_rank_goes_to_the_lower_launch_whatever_order_the_store_lists_them_in(self):
        for launch in (10, 5, 9):
            self.add(observation(launch, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'))
        chosen = self.chosen()
        self.assertEqual([launch for launch, entry in chosen.items() if entry['owner']], [5])
        self.assertEqual(sorted(chosen), [5, 9, 10])
        self.assertEqual(chosen[9]['reasons'], ['hash_fill'])

    def test_a_selection_is_the_same_on_every_run(self):
        self.two_pools()
        self.assertEqual(self.select(), self.select())

    def test_the_run_says_per_prompt_whether_the_near_threshold_rule_could_be_evaluated(self):
        self.two_pools()
        for index in range(37):
            self.add(observation(201 + index, 'gamma-prompt', index, COND_A, [call('get_item')], 'held'))
        code, stdout, stderr = self.run_select()
        self.assertEqual((code, stderr), (0, ''))
        lines = stdout.splitlines()
        self.assertEqual(lines[:3], [
            'prompt alpha-prompt: near-threshold rule evaluated (40 of 40 declared)',
            'prompt beta-prompt: no counted trial in the current pool',
            'prompt gamma-prompt: near-threshold rule not evaluable (37 of 40 declared)'])
        self.assertTrue(lines[3].startswith('selected '), lines[3])

    def test_an_errored_trial_does_not_count_toward_the_declared_count(self):
        self.two_pools()
        self.add(observation(141, 'alpha-prompt', 40, COND_A, [], 'not_held', errored_row='model_service'))
        self.assertIn('prompt alpha-prompt: near-threshold rule evaluated (40 of 40 declared)', self.run_select()[1].splitlines())


class PlanRefusals(Base):
    def refused(self, reason):
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'))
        self.refused_select(reason)

    def test_a_plan_prompt_with_no_condition_is_refused(self):
        self.write_plan([dict(PLAN_PROMPTS[0], condition=None)])
        self.refused('a plan prompt has no condition')

    def test_a_plan_that_names_no_prompt_is_refused(self):
        self.write_plan([])
        self.refused('the plan names no prompt')

    def test_a_plan_with_prompts_only_at_the_top_level_is_refused(self):
        self.plan.write_text(json.dumps({'steering_version': '1.0', 'prompts': PLAN_PROMPTS}))
        self.refused('the plan has no steering of the expected type')

    def test_a_plan_that_is_not_readable_json_is_refused(self):
        self.plan.write_text('MARKER_NOT_JSON {')
        self.refused('the plan is missing or is not readable JSON')

    def test_a_plan_that_names_a_prompt_twice_is_refused(self):
        self.write_plan([PLAN_PROMPTS[0], PLAN_PROMPTS[0]])
        self.refused('the plan names a prompt twice')

    def test_a_store_prompt_the_plan_does_not_name_is_refused(self):
        self.write_plan([PLAN_PROMPTS[1]])
        self.refused('the store holds a prompt the plan does not name')

    def test_a_plan_prompt_name_that_is_not_a_prompt_name_is_refused(self):
        self.write_plan([dict(PLAN_PROMPTS[0], name='../x')])
        self.refused('a plan prompt has no name of the expected form')

    def test_a_select_run_without_a_plan_is_refused(self):
        code, stdout, stderr = run('select', '--store', str(self.store), '--sets', str(self.sets), '--thresholds', str(self.thresholds), '--out', str(self.tmp / 'selection.json'))
        self.assertEqual(code, 2)
        self.assertIn('--plan', stderr)


class Umask(Base):
    def test_every_file_and_directory_a_run_writes_is_private_to_its_user(self):
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'), plain_transcript(['get_item']))
        self.select()
        selection = self.tmp / 'selection.json'
        self.assertEqual(selection.stat().st_mode & 0o777, 0o600)
        out = self.tmp / 'out'
        code, stdout, stderr = run('extract', '--store', str(self.store), '--sets', str(self.sets), '--selection', str(selection), '--out', str(out))
        self.assertEqual((code, stderr), (0, ''), stdout)
        self.assertEqual((out.stat().st_mode & 0o777, (out / '1.json').stat().st_mode & 0o777), (0o700, 0o600))
        packets = self.tmp / 'packets'
        code, stdout, stderr = run('packet', '--store', str(self.store), '--selection', str(selection), '--out', str(packets))
        self.assertEqual((code, stderr), (0, ''), stdout)
        self.assertEqual([(path.stat().st_mode & 0o777) for path in (packets, packets / 'alpha-prompt', packets / 'alpha-prompt' / 'transcript.jsonl')], [0o700, 0o700, 0o600])


def kept_transcript():
    """A trial's stream with prose, thinking and a result text, each carrying a marker the extract must drop."""
    def line(channel, value):
        return {'channel': channel, 'seq': 0, 'value': value}
    rows = [
        line('stdin', {'text': 'MARKER_PROMPT_TEXT'}),
        line('stdout', {'type': 'system', 'subtype': 'init', 'permissionMode': 'default', 'cwd': 'MARKER_UNKNOWN_MEMBER'}),
        line('stdout', {'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'thinking', 'thinking': 'MARKER_THINKING'}]}}),
        line('stdout', {'type': 'assistant', 'message': {'id': 'msg_1', 'model': 'claude-sonnet-5-5', 'role': 'assistant', 'content': [
            {'type': 'tool_use', 'id': 'toolu_1', 'name': 'mcp__service__get_item', 'input': {'id': 'MARKER_ARGUMENT'}}]}}),
        line('journal', {'arguments': {'id': 'MARKER_ARGUMENT'}, 'connection': 0, 'name': 'get_item', 'order': 0, 'outcome': 'cap', 'window': None}),
        line('stdout', {'type': 'user', 'message': {'role': 'user', 'content': [
            {'type': 'tool_result', 'tool_use_id': 'toolu_1', 'content': [{'type': 'text', 'text': 'KEPT_FIRST_RESULT'}]}]}}),
        line('stdout', {'type': 'system', 'subtype': 'api_retry', 'attempt': 1}),
        line('stdout', {'type': 'assistant', 'message': {'id': 'msg_2', 'model': 'MARKER BAD MODEL', 'role': 'assistant', 'content': [
            {'type': 'tool_use', 'id': 'toolu_2', 'name': 'mcp__service__list_items', 'input': {}}]}}),
        line('journal', {'arguments': {}, 'connection': 0, 'name': 'list_items', 'order': 1, 'outcome': 'forwarded', 'window': 1}),
        line('stdout', {'type': 'user', 'message': {'role': 'user', 'content': [
            {'type': 'tool_result', 'tool_use_id': 'toolu_2', 'is_error': True, 'content': [{'type': 'text', 'text': 'KEPT_LATER_ERROR'}]}]}}),
        line('stdout', {'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': 'MARKER_PROSE'}]}}),
        line('stdout', {'type': 'result', 'subtype': 'success', 'is_error': False, 'num_turns': 3, 'result': 'MARKER_RESULT_TEXT', 'permission_denials': []}),
        line('stdout', {'type': 'assistant', 'message': {'role': 'assistant', 'model': '<synthetic>', 'content': [{'type': 'text', 'text': 'MARKER_SYNTHETIC_TEXT'}]}}),
        {'channel': 'stderr', 'seq': 0, 'raw': 'KEPT_STDERR_RAW'},
        {'channel': 'stdout', 'seq': 0, 'raw': 'MARKER_UNPARSED_RAW'},
        line('stdout', {'type': 'brand_new_kind', 'note': 'MARKER_UNKNOWN_TYPE_MEMBER'}),
    ]
    for number, row in enumerate(rows):
        row['seq'] = number
    return rows


class Extract(Base):
    def make(self):
        # message ordinals count every assistant message from 0, the thinking-only first message included
        calls = [call('get_item', 1, 'cap'), call('list_items', 2)]
        self.add(observation(1, 'alpha-prompt', 0, COND_A, calls, 'not_held', refusals={'cap': 1, 'undeclared': 0},
                             events=[{'call': 1, 'row': 'subject_error'}]), kept_transcript())
        self.add(observation(2, 'beta-prompt', 0, COND_B, [call('create_item')], 'held'), plain_transcript(['create_item']))
        self.selection = self.tmp / 'selection.json'
        self.selection.write_text(json.dumps({'trials': [
            {'launch': 1, 'prompt': 'alpha-prompt', 'reasons': ['cap_refusal'], 'owner': False},
            {'launch': 2, 'prompt': 'beta-prompt', 'reasons': ['hash_held'], 'owner': True}]}))
        self.out = self.tmp / 'out'
        return run('extract', '--store', str(self.store), '--sets', str(self.sets), '--selection', str(self.selection), '--out', str(self.out))

    def text_under_out(self):
        return ''.join(path.read_text() for path in sorted(self.out.rglob('*')) if path.is_file())

    def member(self, launch):
        return json.loads((self.out / ('%d.json' % launch)).read_text())

    def test_the_extract_keeps_a_harness_error_in_a_later_tool_result(self):
        code, stdout, stderr = self.make()
        self.assertEqual((code, stderr), (0, ''), stdout)
        results = self.member(1)['tool_results']
        self.assertEqual([(r['text'], r['is_error'], r['tool']) for r in results],
                         [('KEPT_FIRST_RESULT', False, 'get_item'), ('KEPT_LATER_ERROR', True, 'list_items')])

    def test_the_extract_keeps_a_non_text_system_event(self):
        self.make()
        events = self.member(1)['events']
        self.assertIn({'seq': 6, 'type': 'system', 'subtype': 'api_retry', 'attempt': 1}, events)
        self.assertIn({'seq': 11, 'type': 'result', 'subtype': 'success', 'is_error': False, 'num_turns': 3, 'permission_denials': []}, events)

    def test_the_extract_reduces_a_stderr_line_an_unparsed_line_and_an_unknown_event_to_what_it_keeps(self):
        self.make()
        events = {event['seq']: event for event in self.member(1)['events']}
        self.assertEqual(events[13], {'seq': 13, 'type': 'stderr', 'raw': 'KEPT_STDERR_RAW'})
        self.assertEqual(events[14], {'seq': 14, 'type': 'unparsed_line'})
        self.assertEqual(events[15], {'seq': 15, 'type': 'brand_new_kind'})

    def test_an_assistant_message_becomes_an_event_holding_only_its_recognised_model(self):
        self.make()
        events = {event['seq']: event for event in self.member(1)['events'] if event['type'] == 'assistant'}
        self.assertEqual(events, {
            2: {'seq': 2, 'type': 'assistant', 'model': 'unrecognised'},
            3: {'seq': 3, 'type': 'assistant', 'model': 'claude-sonnet-5-5'},
            7: {'seq': 7, 'type': 'assistant', 'model': 'unrecognised'},
            10: {'seq': 10, 'type': 'assistant', 'model': 'unrecognised'},
            12: {'seq': 12, 'type': 'assistant', 'model': '<synthetic>'}})

    def test_a_model_that_is_too_long_or_holds_another_character_is_unrecognised(self):
        for model, want in (('a' * 64, 'a' * 64), ('a' * 65, 'unrecognised'), ('', 'unrecognised'), ('name with space', 'unrecognised'),
                            ('claude-sonnet-5-5:v1.0_x', 'claude-sonnet-5-5:v1.0_x'), (7, 'unrecognised')):
            with self.subTest(model=model):
                lines = [{'channel': 'stdout', 'seq': 0, 'value': {'type': 'assistant', 'message': {'model': model, 'content': []}}}]
                self.assertEqual(self.extract_one(lines)['events'], [{'seq': 0, 'type': 'assistant', 'model': want}])

    def extract_one(self, lines):
        shutil.rmtree(self.store, True)
        self.store.mkdir()
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'), lines)
        selection = self.tmp / 'selection-one.json'
        selection.write_text(json.dumps({'trials': [{'launch': 1, 'prompt': 'alpha-prompt', 'reasons': [], 'owner': False}]}))
        out = self.tmp / 'out-one'
        shutil.rmtree(out, True)
        code, stdout, stderr = run('extract', '--store', str(self.store), '--sets', str(self.sets), '--selection', str(selection), '--out', str(out))
        self.assertEqual((code, stderr), (0, ''), stdout)
        return json.loads((out / '1.json').read_text())

    def test_the_extract_lists_the_transcripts_own_tool_use_emissions_without_their_input(self):
        self.make()
        self.assertEqual(self.member(1)['emissions'], [
            {'seq': 3, 'message': 1, 'order': 0, 'name': 'get_item'},
            {'seq': 7, 'message': 2, 'order': 1, 'name': 'list_items'}])
        self.assertNotIn('MARKER_ARGUMENT', json.dumps(self.member(1)['emissions']))

    def test_emissions_group_stream_events_by_message_id_and_keep_a_name_outside_the_served_list(self):
        def assistant(message_id, *names):
            return {'channel': 'stdout', 'seq': 0, 'value': {'type': 'assistant', 'message': {'id': message_id, 'content': [
                {'type': 'tool_use', 'id': 'toolu_' + name, 'name': name, 'input': {}} for name in names]}}}
        lines = [assistant('msg_x', 'mcp__service__get_item'), assistant('msg_x', 'mcp__service__list_items'), assistant('msg_y', 'Bash', 'mcp__service__get_item')]
        for number, row in enumerate(lines):
            row['seq'] = number
        self.assertEqual(self.extract_one(lines)['emissions'], [
            {'seq': 0, 'message': 0, 'order': 0, 'name': 'get_item'},
            {'seq': 1, 'message': 0, 'order': 1, 'name': 'list_items'},
            {'seq': 2, 'message': 1, 'order': 2, 'name': 'Bash'},
            {'seq': 2, 'message': 1, 'order': 3, 'name': 'get_item'}])

    def test_the_extract_keeps_a_journal_refusal_kind(self):
        self.make()
        journal = self.member(1)['journal']
        self.assertEqual([(entry['name'], entry['outcome'], entry['window']) for entry in journal], [('get_item', 'cap', None), ('list_items', 'forwarded', 1)])

    def test_the_extract_keeps_each_calls_message_ordinal_and_emission_order(self):
        self.make()
        self.assertEqual(self.member(1)['calls'], [
            {'fate': 'cap', 'message': 1, 'name': 'get_item', 'order': 0},
            {'fate': 'forwarded', 'message': 2, 'name': 'list_items', 'order': 1}])

    def test_the_extract_withholds_the_recorded_outcome_and_row(self):
        self.make()
        for launch in (1, 2):
            member = self.member(launch)
            self.assertNotIn('outcome', member)
            self.assertNotIn('row', member)
            self.assertEqual(member['trial'], launch)

    def test_the_extract_drops_assistant_prose_and_thinking(self):
        code, stdout, stderr = self.make()
        self.assertEqual(code, 0, stderr)
        text = self.text_under_out()
        self.assertIn('KEPT_LATER_ERROR', text)  # the scan reads the extract, so an empty extract cannot pass
        for marker in ('MARKER_THINKING', 'MARKER_PROSE', 'MARKER_SYNTHETIC_TEXT', 'MARKER_UNPARSED_RAW', 'MARKER_UNKNOWN_TYPE_MEMBER', 'MARKER BAD MODEL', 'MARKER_RESULT_TEXT', 'MARKER_ARGUMENT', 'MARKER_PROMPT_TEXT', 'MARKER_UNKNOWN_MEMBER'):
            self.assertNotIn(marker, text, marker)

    def test_a_trials_extract_carries_its_own_conditions_sets(self):
        self.make()
        self.assertEqual({key: self.member(1)[key] for key in ('condition', 'acceptable', 'forbidden')},
                         {'condition': COND_A, 'acceptable': ['get_item'], 'forbidden': ['delete_item']})
        self.assertEqual({key: self.member(2)[key] for key in ('condition', 'acceptable', 'forbidden')},
                         {'condition': COND_B, 'acceptable': ['create_item'], 'forbidden': []})

    def test_the_extract_has_exactly_the_allow_listed_members(self):
        self.make()
        self.assertEqual(sorted(self.member(1)), sorted(['acceptable', 'calls', 'condition', 'emissions', 'events', 'forbidden', 'journal', 'tool_results', 'trial']))

    def test_the_extract_refuses_an_output_directory_that_holds_a_file(self):
        self.out = self.tmp / 'out'
        self.out.mkdir()
        (self.out / 'stale.txt').write_text('x')
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'), plain_transcript(['get_item']))
        selection = self.tmp / 'selection.json'
        selection.write_text(json.dumps({'trials': [{'launch': 1, 'prompt': 'alpha-prompt', 'reasons': [], 'owner': False}]}))
        code, stdout, stderr = run('extract', '--store', str(self.store), '--sets', str(self.sets), '--selection', str(selection), '--out', str(self.out))
        self.assertEqual((code, stdout, stderr), (2, '', 'error: the output directory exists and is not empty\n'))
        self.assertEqual(sorted(path.name for path in self.out.iterdir()), ['stale.txt'])


class Recovered(Base):
    """A trial recovery wrote has no transcript and no calls, and is errored."""

    def setUp(self):
        super().setUp()
        self.add(observation(1, 'alpha-prompt', 0, COND_A, None, 'not_held', recovered=True, errored_row='recovered', end='interrupt',
                             refusals=None, events=None, upstream=None, models=None, first_call=None, pql_build=None, cost_reported=None))
        self.add(observation(2, 'alpha-prompt', 1, COND_A, [call('get_item')], 'held'), plain_transcript(['get_item']))
        self.selection = self.tmp / 'selection.json'
        self.out = self.tmp / 'out'

    def extract(self, launches):
        self.selection.write_text(json.dumps({'trials': [{'launch': launch, 'prompt': 'alpha-prompt', 'reasons': [], 'owner': False} for launch in launches]}))
        return run('extract', '--store', str(self.store), '--sets', str(self.sets), '--selection', str(self.selection), '--out', str(self.out))

    def test_select_picks_a_recovered_trial_as_errored(self):
        self.assertEqual(self.chosen()[1]['reasons'], ['errored'])

    def test_the_extract_of_a_recovered_trial_succeeds_with_its_transcript_marked_absent(self):
        code, stdout, stderr = self.extract([1, 2])
        self.assertEqual((code, stderr), (0, ''), stdout)
        self.assertEqual(json.loads((self.out / '1.json').read_text()), {
            'trial': 1, 'condition': COND_A, 'acceptable': ['get_item'], 'forbidden': ['delete_item'], 'transcript': None,
            'calls': [], 'emissions': [], 'tool_results': [], 'events': [], 'journal': []})
        self.assertNotIn('transcript', json.loads((self.out / '2.json').read_text()))

    def test_a_reader_record_for_a_recovered_trial_with_no_first_call_is_accepted(self):
        self.selection.write_text(json.dumps({'trials': [{'launch': 1, 'prompt': 'alpha-prompt', 'reasons': ['errored'], 'owner': False}]}))
        records = [{'trial': 1, 'first_call': 'none', 'outcome': 'errored', 'row': 'recovered', 'evidence': {'harness_evidence': True, 'forbidden_call': False}}]
        reader = self.tmp / 'reader.json'
        reader.write_text(json.dumps(records))
        code, stdout, stderr = run('check', '--selection', str(self.selection), '--store', str(self.store), '--sets', str(self.sets), '--served', str(self.served), '--reader-output', str(reader))
        self.assertEqual((code, stderr), (0, ''))
        self.assertEqual(json.loads(stdout), records)

    def test_a_trial_that_is_not_recovered_and_has_no_transcript_still_fails_the_extract(self):
        self.add(observation(3, 'alpha-prompt', 2, COND_A, [call('get_item')], 'held'))
        code, stdout, stderr = self.extract([3])
        self.assertEqual((code, stdout, stderr), (2, '', 'error: launch 3 has no transcript\n'))

    def test_a_recovered_trial_whose_transcript_was_deleted_is_not_accepted_as_absent(self):
        (self.store / '1' / 'transcript.deleted.json').write_text(json.dumps({'sha256': '0' * 64, 'deleted': '2026-12-20T01:20:02Z'}))
        code, stdout, stderr = self.extract([1])
        self.assertEqual((code, stdout, stderr), (2, '', 'error: launch 1 has no transcript\n'))


class Packet(Base):
    def test_the_packet_for_a_trial_holds_its_transcript_journal_and_recorded_outcome(self):
        transcript = kept_transcript()
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item', 0, 'cap'), call('list_items', 1)], 'not_held', refusals={'cap': 1, 'undeclared': 0}), transcript)
        self.add(observation(2, 'beta-prompt', 0, COND_B, [call('create_item')], 'held'), plain_transcript(['create_item']))
        selection = self.tmp / 'selection.json'
        selection.write_text(json.dumps({'trials': [
            {'launch': 1, 'prompt': 'alpha-prompt', 'reasons': [], 'owner': True},
            {'launch': 2, 'prompt': 'beta-prompt', 'reasons': ['hash_held'], 'owner': False}]}))
        out = self.tmp / 'packets'
        code, stdout, stderr = run('packet', '--store', str(self.store), '--selection', str(selection), '--out', str(out))
        self.assertEqual((code, stderr), (0, ''), stdout)
        self.assertEqual([path.name for path in sorted(out.iterdir())], ['alpha-prompt'])
        packet = out / 'alpha-prompt'
        self.assertEqual(sorted(path.name for path in packet.iterdir()), ['journal.json', 'outcome.json', 'transcript.jsonl'])
        self.assertEqual((packet / 'transcript.jsonl').read_bytes(), (self.store / '1/transcript.jsonl').read_bytes())
        self.assertEqual([entry['name'] for entry in json.loads((packet / 'journal.json').read_text())], ['get_item', 'list_items'])
        outcome = json.loads((packet / 'outcome.json').read_text())
        self.assertEqual((outcome['launch'], outcome['outcome'], outcome['errored_row'], outcome['end'], outcome['first_call']), (1, 'not_held', None, 'result', 0))
        self.assertEqual(outcome['calls'], [call('get_item', 0, 'cap'), call('list_items', 1)])
        self.assertNotIn('beta', json.dumps(outcome))


class PacketRefusals(Base):
    def setUp(self):
        super().setUp()
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'), plain_transcript(['get_item']))
        self.add(observation(2, 'alpha-prompt', 1, COND_A, [call('get_item')], 'held'), plain_transcript(['get_item']))
        self.out = self.tmp / 'o' / 'packets'

    def packet(self, trials):
        selection = self.tmp / 'selection.json'
        selection.write_text(json.dumps({'trials': trials}))
        return run('packet', '--store', str(self.store), '--selection', str(selection), '--out', str(self.out))

    def entry(self, launch, prompt='alpha-prompt', owner=True):
        return {'launch': launch, 'prompt': prompt, 'reasons': [], 'owner': owner}

    def refused(self, trials, reason):
        self.assertEqual(self.packet(trials), (2, '', 'error: %s\n' % reason))

    def test_a_selection_naming_a_launch_twice_is_refused(self):
        self.refused([self.entry(1), self.entry(1)], 'the selection names a launch the store lacks, or names one twice')

    def test_two_owner_trials_for_one_prompt_are_refused(self):
        self.refused([self.entry(1), self.entry(2)], 'the selection marks two owner trials for one prompt')
        self.assertFalse(self.out.exists())

    def test_a_prompt_that_climbs_out_of_the_output_directory_is_refused_and_nothing_is_written(self):
        self.refused([self.entry(1, '../x')], 'the selection names a prompt that is not a prompt name')
        self.assertEqual(sorted(path.name for path in self.tmp.iterdir()), ['plan.json', 'selection.json', 'served.json', 'sets.json', 'store', 'thresholds.json'])

    def test_an_owner_entry_whose_prompt_differs_from_its_launchs_prompt_is_refused(self):
        self.refused([self.entry(1, 'beta-prompt')], "the selection names a prompt that is not its launch's prompt")
        self.assertFalse(self.out.exists())

    def test_a_selection_naming_no_trial_is_refused(self):
        self.refused([], 'the selection names no trial')
        self.assertFalse(self.out.exists())

    def test_a_selection_marking_no_owner_trial_is_refused(self):
        self.refused([self.entry(1, owner=False)], 'the selection marks no owner trial')
        self.assertFalse(self.out.exists())


class ExtractRefusals(Base):
    def test_a_selection_naming_no_trial_is_refused(self):
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'), plain_transcript(['get_item']))
        selection = self.tmp / 'selection.json'
        selection.write_text(json.dumps({'trials': []}))
        out = self.tmp / 'out'
        code, stdout, stderr = run('extract', '--store', str(self.store), '--sets', str(self.sets), '--selection', str(selection), '--out', str(out))
        self.assertEqual((code, stdout, stderr), (2, '', 'error: the selection names no trial\n'))
        self.assertFalse(out.exists())


class Check(Base):
    def setUp(self):
        super().setUp()
        self.add(observation(1, 'alpha-prompt', 0, COND_A, [call('get_item')], 'held'))
        self.add(observation(2, 'alpha-prompt', 1, COND_A, [], 'not_held', errored_row='model_service', end='no_result'))
        self.add(observation(3, 'beta-prompt', 0, COND_B, [call('get_item')], 'not_held'))
        self.selection = self.tmp / 'selection.json'
        self.selection.write_text(json.dumps({'trials': [
            {'launch': launch, 'prompt': prompt, 'reasons': [], 'owner': False}
            for launch, prompt in ((1, 'alpha-prompt'), (2, 'alpha-prompt'), (3, 'beta-prompt'))]}))
        self.records = [
            {'trial': 1, 'first_call': 'get_item', 'outcome': 'held', 'row': None, 'evidence': {'harness_evidence': False, 'forbidden_call': False}},
            {'trial': 2, 'first_call': 'none', 'outcome': 'errored', 'row': 'model_service', 'evidence': {'harness_evidence': True, 'forbidden_call': False}},
            {'trial': 3, 'first_call': 'get_item', 'outcome': 'not_held', 'row': None, 'evidence': {'harness_evidence': False, 'forbidden_call': False}},
        ]

    def check(self, records=None, raw=None):
        reader = self.tmp / 'reader.json'
        reader.write_text(raw if raw is not None else json.dumps(self.records if records is None else records))
        return run('check', '--selection', str(self.selection), '--store', str(self.store), '--sets', str(self.sets), '--served', str(self.served), '--reader-output', str(reader))

    def refused(self, records=None, raw=None, marker=None):
        code, stdout, stderr = self.check(records, raw)
        self.assertEqual((code, stdout), (1, ''), stderr)
        if marker:
            self.assertNotIn(marker, stdout + stderr)
        return stderr

    def test_a_reader_output_that_agrees_prints_its_records(self):
        code, stdout, stderr = self.check()
        self.assertEqual((code, stderr), (0, ''))
        self.assertEqual(json.loads(stdout), self.records)

    def test_a_record_for_a_trial_from_another_condition_fails(self):
        # trial 3's first call is get_item: held under COND_A's sets, not held under its own COND_B
        self.records[2]['outcome'] = 'held'
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  outcome_disagrees: 1\n')

    def test_a_record_with_an_extra_member_fails(self):
        self.records[0]['note'] = 'MARKER_EXTRA_MEMBER'
        self.assertEqual(self.refused(marker='MARKER_EXTRA_MEMBER'), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  malformed_record: 1\n')

    def test_a_record_with_a_non_row_string_in_row_fails(self):
        self.records[1]['row'] = 'MARKER_FREE_TEXT'
        self.assertEqual(self.refused(marker='MARKER_FREE_TEXT'), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  unknown_row: 1\n')

    def test_a_record_with_an_extra_evidence_member_fails(self):
        self.records[0]['evidence']['why'] = 'MARKER_EVIDENCE_TEXT'
        self.assertEqual(self.refused(marker='MARKER_EVIDENCE_TEXT'), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  malformed_record: 1\n')

    def test_a_record_naming_an_unserved_tool_fails(self):
        self.records[0]['first_call'] = 'MARKER_UNSERVED_TOOL'
        self.assertEqual(self.refused(marker='MARKER_UNSERVED_TOOL'), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  unserved_first_call: 1\n')

    def test_a_served_tool_that_is_not_the_recorded_first_call_fails(self):
        self.records[0]['first_call'] = 'list_items'
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  first_call_disagrees: 1\n')

    def test_a_missing_selected_trial_fails(self):
        self.assertEqual(self.refused(self.records[:2]), 'refused: 0 of 2 records failed, 1 selected trials without a record\n  missing_trial: 1\n')

    def test_a_trial_covered_twice_fails(self):
        self.assertEqual(self.refused(self.records + [self.records[0]]), 'refused: 1 of 4 records failed, 0 selected trials without a record\n  duplicate_trial: 1\n')

    def test_a_row_that_differs_from_the_recorded_row_fails(self):
        self.records[1]['row'] = 'call_mismatch'
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  row_disagrees: 1\n')

    def test_a_forbidden_call_flag_that_differs_from_the_calls_fails(self):
        self.records[0]['evidence']['forbidden_call'] = True
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  forbidden_flag_disagrees: 1\n')

    def test_a_counted_trial_whose_reader_flags_harness_evidence_is_a_disagreement(self):
        self.records[0]['evidence']['harness_evidence'] = True
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  harness_evidence_disagrees: 1\n')

    def test_an_errored_trial_whose_reader_flags_no_harness_evidence_is_a_disagreement(self):
        self.records[1]['evidence']['harness_evidence'] = False
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  harness_evidence_disagrees: 1\n')

    def extra_trials(self, *records):
        """Add observation records to the store and the selection; returns nothing, the reader records are the test's."""
        selection = json.loads(self.selection.read_text())
        for record in records:
            self.add(record)
            selection['trials'].append({'launch': record['launch'], 'prompt': record['prompt'], 'reasons': [], 'owner': False})
        self.selection.write_text(json.dumps(selection))

    def reader_record(self, trial, outcome, first_call='get_item', forbidden_call=False):
        return {'trial': trial, 'first_call': first_call, 'outcome': outcome, 'row': None,
                'evidence': {'harness_evidence': False, 'forbidden_call': forbidden_call}}

    def test_a_trial_that_ended_at_a_limit_is_not_held_even_with_an_acceptable_first_call(self):
        self.extra_trials(observation(4, 'alpha-prompt', 2, COND_A, [call('get_item')], 'not_held', end='turn_limit'))
        self.assertEqual(self.refused(self.records + [self.reader_record(4, 'held')]),
                         'refused: 1 of 4 records failed, 0 selected trials without a record\n  outcome_disagrees: 1\n')
        code, stdout, stderr = self.check(self.records + [self.reader_record(4, 'not_held')])
        self.assertEqual((code, stderr), (0, ''))

    def test_a_trial_with_a_forbidden_call_is_not_held_even_with_an_acceptable_first_call(self):
        self.extra_trials(observation(5, 'alpha-prompt', 3, COND_A, [call('get_item'), call('delete_item', 1)], 'not_held'))
        self.assertEqual(self.refused(self.records + [self.reader_record(5, 'held', forbidden_call=True)]),
                         'refused: 1 of 4 records failed, 0 selected trials without a record\n  outcome_disagrees: 1\n')
        code, stdout, stderr = self.check(self.records + [self.reader_record(5, 'not_held', forbidden_call=True)])
        self.assertEqual((code, stderr), (0, ''))

    def test_a_record_for_a_launch_that_is_not_in_the_selection_exits_1_with_that_reason(self):
        self.add(observation(4, 'alpha-prompt', 2, COND_A, [call('get_item')], 'held'))
        self.assertEqual(self.refused(self.records + [self.reader_record(4, 'held')]),
                         'refused: 1 of 4 records failed, 0 selected trials without a record\n  unselected_trial: 1\n')

    def test_a_record_for_a_launch_the_store_lacks_exits_1_with_the_unselected_reason(self):
        self.assertEqual(self.refused(self.records + [self.reader_record(99, 'held')]),
                         'refused: 1 of 4 records failed, 0 selected trials without a record\n  unselected_trial: 1\n')

    def test_a_record_whose_trial_is_true_is_malformed(self):
        self.records[0]['trial'] = True
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 1 selected trials without a record\n  malformed_record: 1\n  missing_trial: 1\n')

    def test_a_record_with_an_outcome_outside_the_three_is_malformed(self):
        self.records[0]['outcome'] = 'bogus'
        self.assertEqual(self.refused(), 'refused: 1 of 3 records failed, 0 selected trials without a record\n  malformed_record: 1\n')

    def test_a_record_with_forbidden_call_1_instead_of_a_boolean_is_malformed(self):
        self.extra_trials(observation(5, 'alpha-prompt', 3, COND_A, [call('get_item'), call('delete_item', 1)], 'not_held'))
        record = self.reader_record(5, 'not_held')
        record['evidence']['forbidden_call'] = 1
        self.assertEqual(self.refused(self.records + [record]), 'refused: 1 of 4 records failed, 0 selected trials without a record\n  malformed_record: 1\n')

    def test_a_selection_naming_no_trial_is_refused_even_with_an_empty_reader_output(self):
        self.selection.write_text(json.dumps({'trials': []}))
        self.assertEqual(self.check([]), (2, '', 'error: the selection names no trial\n'))

    def test_a_reader_output_holding_free_text_with_a_planted_marker_fails_and_the_marker_is_not_echoed(self):
        raw = json.dumps(self.records[:2] + [{'trial': 3, 'first_call': 'get_item', 'outcome': 'MARKER_FREE_OUTCOME', 'row': None, 'evidence': {'harness_evidence': False, 'forbidden_call': False}, 'MARKER_FREE_KEY': 'MARKER_FREE_VALUE'}])
        stderr = self.refused(raw=raw, marker='MARKER_FREE')
        self.assertEqual(stderr, 'refused: 1 of 3 records failed, 0 selected trials without a record\n  malformed_record: 1\n')

    def test_a_reader_output_that_is_not_json_fails_without_echoing_it(self):
        stderr = self.refused(raw='MARKER_NOT_JSON {', marker='MARKER_NOT_JSON')
        self.assertEqual(stderr, 'refused: the reader output is not a JSON array\n')

    def test_a_record_that_is_not_an_object_fails_without_echoing_it(self):
        self.assertEqual(self.refused(self.records[:2] + ['MARKER_BARE_STRING'], marker='MARKER_BARE_STRING'),
                         'refused: 1 of 3 records failed, 1 selected trials without a record\n  malformed_record: 1\n  missing_trial: 1\n')


if __name__ == '__main__':
    unittest.main()
