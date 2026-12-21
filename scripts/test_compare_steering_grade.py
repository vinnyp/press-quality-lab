#!/usr/bin/env python3
"""Controls for the steering grade comparison script (part: sets and condition rebuild).

What this proves: a stored trial from a rehearsal through the released binaries
compares clean against the private sets file; the script rebuilds each sets entry's
condition (LS11) from the entry and the launch record and refuses (exit 2) an
entry that does not reproduce its key digest, a sets file or launch record it
cannot read, and a trial whose condition the sets file lacks; and it recomputes
each trial's outcome (LS28) from the transcript's calls and the sets of the
trial's OWN condition, so every planted fault is reported (exit 1) and an earlier
pool is judged by its own sets. The expected digests are literals the Go engine
printed (internal/steering/condition.go) or the sealed kit's case files, never the
script's own output.

What it does not prove: anything about a real subject, Claude Code or a model;
the fixture is two trials of the rehearsal `TestSmokeRehearsalReleased` runs, with
synthetic content only, and its `sampling` is null. The run ledger, the
report-only and recovery modes and the planted-marker output audit belong to the
next part of the script.
"""
import copy
import hashlib
import importlib.util
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from decimal import Decimal
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/compare-steering-grade.py'
FIXTURE = ROOT / 'scripts/testdata/compare-steering-grade'
KIT = ROOT / 'docs/specs/steering-collection-1.0'
# A time before every launch of the fixture store: --since for a record that lists them all.
SINCE = '2026-12-01T00:00:00Z'

# The collection 1.0 framing digest, typed here so the script's constant is not its own oracle.
FRAMING = 'bb06e47b6d78e74afe9e7da8c19463888d8a42e9a04c011cd77db5c7ba81593a'
MODEL = 'claude-sonnet-5-5'
# Condition digests the released engine wrote into the fixture store (launch.json, observation.json): sampling null.
GO_LOOKUP = '27f27971d2aabbffad6e4a5661a30220bb68e0c48e029a5d873934bf0810b214'
GO_ADD = 'c53f9e3652769d1a40b6541bae93bb063c301d58d4c8dde77e10e61c4e046ed9'
# Digests printed by `Condition.Digest()` for the inputs below (a throwaway Go test, deleted).
GO_SAMPLED = 'b58176c458f5a3541fcb18b68f1634707be908691fa490cb2690e18deac93eac'
GO_MINIMAL = '0660c70f0dce05b18040e31b2bee23fce8be5e2fdb97b9836864545bb5994752'
SERVED_DIGEST = 'e5dbe07e542310e0d03b1282011c8283e5767e55763e2cd2d0da1d29346a011c'
LOOKUP_TEXT = 'Can you look up the item with the id "b" in the store and tell me what comes back?'

_spec = importlib.util.spec_from_file_location('compare_steering_grade', SCRIPT)
compare = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(compare)


def run(*args):
    result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), *args], capture_output=True, text=True, timeout=120)
    return result.returncode, result.stdout, result.stderr


def read_lines(path):
    return [json.loads(line) for line in path.read_text().splitlines() if line.strip()]


def write_lines(path, rows):
    path.write_text(''.join(json.dumps(row, ensure_ascii=False, separators=(',', ':')) + '\n' for row in rows))


def condition_digest(entry, served=SERVED_DIGEST, model=MODEL, sampling=None, framing=FRAMING):
    """LS11's digest of an entry, with a plain encoder: the keys are sorted and every string is plain text or has no
    character that RFC 8785 and the JSON text form spell differently, which the Go-printed literals above also show."""
    condition = {
        'scheme': 'pql-steering-condition-1', 'served': served, 'forwarded': sorted(entry['forwarded']), 'model': model,
        'sampling': sampling,
        'prompt': {'text': entry['text'], 'acceptable': sorted(entry['acceptable']), 'forbidden': sorted(entry['forbidden'])},
        'framing': framing, 'declared_count': entry['declared_count'], 'rulebook': '1.0', 'collector_revision': 1}
    text = json.dumps(condition, sort_keys=True, separators=(',', ':'), ensure_ascii=False)
    return hashlib.sha256(text.encode('utf-8')).hexdigest()


class Fixture(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.store = self.tmp / 'store'
        shutil.copytree(FIXTURE / 'store', self.store)
        self.sets = json.loads((FIXTURE / 'sets.json').read_text())

    # --- running the script -------------------------------------------------

    def write_sets(self):
        path = self.tmp / 'sets.json'
        path.write_text(json.dumps(self.sets))
        return path

    def write_record(self):
        """The record a run would have stored for the store: every launch with an observation is a trial, spent the sum
        of the observation records' cost_charged."""
        trials, spent = [], Decimal(0)
        for path in sorted(self.store.iterdir(), key=lambda p: int(p.name) if p.name.isdigit() else 0):
            if path.name.isdigit() and (path / 'observation.json').exists():
                observation = json.loads((path / 'observation.json').read_text())
                spent += Decimal(observation['cost_charged'])
                entry = {key: observation[key] for key in ('launch', 'prompt', 'index', 'outcome', 'errored_row', 'end', 'cost_charged', 'claude_code_version')}
                trials.append(entry)
        record = self.tmp / 'record.json'
        record.write_text(json.dumps({'steering': {'trials': trials, 'launch_failures': [], 'spent': format(spent, 'f')}}))
        return record

    def compare(self, *extra, sets=True):
        args = ['--store', str(self.store), '--json', '--record', str(self.write_record()), '--since', SINCE]
        if sets:
            args += ['--sets', str(self.write_sets())]
        code, out, err = run(*args, *extra)
        report = json.loads(out) if out.strip().startswith('{') else None
        return code, report, out, err

    def kind_list(self, report):
        return [d['kind'] for d in report['differences']]

    def details(self, report, kind):
        return ' | '.join(d['detail'] for d in report['differences'] if d['kind'] == kind)

    # --- editing the store --------------------------------------------------

    def edit_json(self, relative, change):
        path = self.store / relative
        value = json.loads(path.read_text())
        change(value)
        path.write_text(json.dumps(value))

    def edit_observation(self, trial, change):
        self.edit_json('%d/observation.json' % trial, change)

    def edit_transcript(self, trial, change):
        """Rewrite a trial's transcript lines, renumber them and keep its reference true."""
        path = self.store / str(trial) / 'transcript.jsonl'
        rows = change(read_lines(path))
        for number, row in enumerate(rows):
            row['seq'] = number
        write_lines(path, rows)
        data = path.read_bytes()

        def refer(observation):
            observation['transcript'] = {'file': 'transcript.jsonl', 'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
        self.edit_observation(trial, refer)

    def plant_call(self, trial, name, arguments, outcome):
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
            result['value']['message']['content'] = [{'type': 'tool_result', 'tool_use_id': 'toolu_' + tag, 'content': [{'type': 'text', 'text': '{"ok":true}'}]}]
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

    def plant_unserved_emission(self, trial):
        """An emission to a name the served list does not hold, with no journal entry, ahead of the trial's first call and
        in the same assistant message, so no message ordinal moves."""
        def change(rows):
            at = next(i for i, r in enumerate(rows) if r['channel'] == 'stdout' and r['value'].get('type') == 'assistant'
                      and 'tool_use' in json.dumps(r['value']))
            line = copy.deepcopy(rows[at])
            line['value']['message']['content'] = [{'type': 'tool_use', 'id': 'toolu_unserved', 'name': 'mcp__service__tool_not_served', 'input': {'q': 'x'}}]
            rows.insert(at, line)
            return rows
        self.edit_transcript(trial, change)

    def end_at(self, trial, end):
        """The trial ends at a limit, its recorded outcome left as it was (held)."""
        if end == 'timeout':
            self.edit_transcript(trial, lambda rows: [r for r in rows if not (r['channel'] == 'stdout' and r['value'].get('type') == 'result')])
            self.edit_observation(trial, lambda o: o.update(end='timeout', cost_reported=None, cost_charged='5.78'))
            return

        def change(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value']['subtype'] = {'turn_limit': 'error_max_turns', 'dollar_limit': 'error_max_budget_usd'}[end]
            return rows
        self.edit_transcript(trial, change)
        self.edit_observation(trial, lambda o: o.update(end=end))

    # --- editing the pools --------------------------------------------------

    def condition(self, trial):
        return json.loads((self.store / str(trial) / 'observation.json').read_text())['condition']

    def adopt(self, trial, digest):
        """The trial's launch and observation records name this condition."""
        self.edit_json('%d/launch.json' % trial, lambda launch: launch.update(condition=digest))
        self.edit_observation(trial, lambda o: o.update(condition=digest))

    def add_pool(self, base, **changes):
        """A new sets entry: the entry under `base` with the changes, under its own digest. The sets file keeps file order."""
        entry = {**copy.deepcopy(self.sets[base]), **changes}
        digest = condition_digest(entry)
        self.sets[digest] = entry
        return digest

    def move_to_pool(self, trial, **changes):
        """The trial runs under a changed copy of its entry, which replaces the old one in the sets file."""
        old = self.condition(trial)
        digest = self.add_pool(old, **changes)
        del self.sets[old]
        self.adopt(trial, digest)
        return digest


class CleanRuns(Fixture):
    def test_stored_trials_compare_clean_against_the_sets_the_engine_keyed(self):
        code, report, _, err = self.compare()
        self.assertEqual((code, err), (0, ''))
        self.assertEqual((report['differences'], report['incomplete'], report['owner_review']), ([], [], []))
        self.assertEqual((report['run']['trials'], report['run']['errored']), (2, 0))
        self.assertEqual(list(self.sets), [GO_LOOKUP, GO_ADD])
        self.assertEqual(report['sets'], {'entries': 2, 'reproduced': 2, 'without_launch': 0})

    def test_a_trial_recorded_not_held_that_the_sets_say_is_held_is_a_difference(self):
        # trial 2 (recorded not_held) calls get_item first
        self.move_to_pool(2, acceptable=['get_item'])
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertEqual(self.details(report, 'outcome'), 'record not_held, recomputed held')


class OutcomeRecomputation(Fixture):
    """Each row: the trial's recorded outcome is held, the sets and calls say otherwise."""

    def test_a_forbidden_call_on_a_later_turn_is_a_difference(self):
        # trial 1's second call, on a later turn, is create_item
        self.move_to_pool(1, forbidden=['create_item'])
        code, report, out, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertEqual(self.details(report, 'outcome'), 'record held, recomputed not_held: call 1, to create_item, is in the forbidden set')
        self.assertNotIn(LOOKUP_TEXT, out)

    def test_a_refused_forbidden_call_is_a_difference_and_its_twin_in_neither_set_is_not(self):
        self.plant_call(1, 'list_items', {}, 'undeclared')
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences'], report['incomplete']), (0, [], []), 'the refused call is in neither set: held')
        self.move_to_pool(1, forbidden=['list_items'])
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertEqual(self.details(report, 'outcome'), 'record held, recomputed not_held: call 2, to list_items, is in the forbidden set')

    def test_a_first_call_outside_the_acceptable_set_is_a_difference(self):
        self.move_to_pool(1, acceptable=['search_items'])
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertEqual(self.details(report, 'outcome'), 'record held, recomputed not_held: the first call, to get_item, is not in the acceptable set')

    def test_an_acceptable_first_call_then_a_refused_call_in_neither_set_is_held(self):
        self.plant_call(1, 'search_items', {'query': 'x'}, 'undeclared')
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))
        self.assertEqual(report['dr13']['unserved_name_calls'], 0)
        self.assertEqual(report['dr13']['calls_total'], 5)

    def test_an_acceptable_first_call_ending_at_a_limit_is_a_difference(self):
        for end in ('turn_limit', 'dollar_limit', 'timeout'):
            with self.subTest(end=end):
                self.setUp()
                self.end_at(1, end)
                code, report, _, _ = self.compare()
                self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
                self.assertEqual(self.details(report, 'outcome'), 'record held, recomputed not_held: the end kind is %s, not result' % end)

    def test_an_emission_of_an_unserved_name_with_no_journal_entry_is_no_call(self):
        self.plant_unserved_emission(1)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))
        self.assertEqual(report['dr13']['unserved_name_calls'], 1)
        self.assertEqual(report['dr13']['calls_total'], 4)


class EarlierPools(Fixture):
    def test_an_earlier_pool_trial_is_judged_by_its_own_sets_when_the_current_ones_would_fail_it(self):
        # trial 1 ran under the pool it recorded held in; the prompt's current sets would not hold it
        current = self.add_pool(GO_LOOKUP, acceptable=['search_items'])
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (0, '', [], []))
        self.assertEqual(report['sets'], {'entries': 3, 'reproduced': 2, 'without_launch': 1})
        self.assertIn(current, self.sets)

    def test_an_earlier_pool_trial_wrong_under_its_own_sets_is_a_difference_though_the_current_ones_hold_it(self):
        self.move_to_pool(1, acceptable=['search_items'])
        self.add_pool(self.condition(1), acceptable=['get_item'])
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['outcome']))
        self.assertEqual(report['sets']['without_launch'], 1)

    def test_an_earlier_pool_whose_forwarded_set_differs_from_the_current_one_reproduces_its_own_digest(self):
        self.move_to_pool(1, forwarded=['get_item'])
        self.assertNotEqual(self.sets[self.condition(1)]['forwarded'], self.sets[self.condition(2)]['forwarded'])
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))
        self.assertEqual(report['sets']['reproduced'], 2)


class Rebuild(Fixture):
    def test_an_entry_with_one_tool_moved_between_sets_under_an_unchanged_key_is_refused(self):
        # trial 1 calls get_item then create_item: held under these sets, and the control shows the file compares clean
        digest = self.move_to_pool(1, acceptable=['get_item'], forbidden=['search_items'])
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []), 'the control: an honest entry compares clean')
        self.sets[digest] = {**self.sets[digest], 'acceptable': ['get_item', 'search_items'], 'forbidden': []}
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertIn('look-up-item', err)
        self.assertIn('does not reproduce its condition digest', err)
        self.assertNotIn(LOOKUP_TEXT, err)

    def test_a_launch_record_without_model_or_sampling_is_refused_never_defaulted(self):
        for member in ('model', 'sampling'):
            with self.subTest(member=member):
                self.setUp()
                self.edit_json('1/launch.json', lambda launch: launch.pop(member))
                code, report, out, err = self.compare()
                self.assertEqual((code, out), (2, ''))
                self.assertIn('launch 1', err)
                self.assertIn(member, err)

    def test_a_non_null_sampling_in_the_launch_record_enters_the_digest(self):
        sampling = {'seed': 7, 'mode': 'synthetic'}
        self.edit_json('1/launch.json', lambda launch: launch.update(sampling=sampling))
        self.edit_observation(1, lambda o: o.update(sampling=sampling))
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''), 'the entry keyed by the null-sampling digest no longer reproduces')
        self.assertIn('look-up-item', err)
        entry = self.sets.pop(GO_LOOKUP)
        digest = condition_digest(entry, sampling=sampling)
        self.sets[digest] = entry
        self.adopt(1, digest)
        code, report, out, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))

    def test_an_entry_used_by_a_trial_that_no_launch_names_is_incomplete(self):
        # trial 1's observation names a pool whose entry exists, while its launch record names the first: nothing rebuilds the pool
        pool = self.add_pool(GO_LOOKUP, forwarded=['get_item'])
        self.edit_observation(1, lambda o: o.update(condition=pool))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual([(item['trial'], item['kind']) for item in report['incomplete']], [(1, 'sets_entry_unverified')])
        self.assertEqual(report['sets']['without_launch'], 1)

    def test_a_trial_whose_condition_the_sets_file_lacks_is_refused(self):
        del self.sets[GO_ADD]
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertIn('trial 2', err)
        self.assertIn('no entry', err)

    def test_the_rebuild_reproduces_digests_the_go_engine_printed(self):
        lookup = json.loads((FIXTURE / 'sets.json').read_text())[GO_LOOKUP]
        self.assertEqual(compare.rebuild_condition(lookup, SERVED_DIGEST, MODEL, None), GO_LOOKUP)
        sampled = {'text': 'Line one\nsays "quoted" and caf\u00e9 \U0001F600', 'declared_count': 24,
                   'acceptable': ['tool_zeta', 'tool_alpha'], 'forbidden': ['tool_Beta'], 'forwarded': ['tool_zeta', 'tool_alpha', 'tool_Beta']}
        self.assertEqual(compare.rebuild_condition(sampled, SERVED_DIGEST, MODEL, {'seed': 7, 'mode': 'synthetic'}), GO_SAMPLED)
        minimal = {'text': sampled['text'], 'declared_count': 24, 'acceptable': ['tool_alpha'], 'forbidden': [], 'forwarded': ['tool_alpha']}
        self.assertEqual(compare.rebuild_condition(minimal, SERVED_DIGEST, MODEL, None), GO_MINIMAL)
        # the test's own plain encoder agrees with the engine on the same inputs
        self.assertEqual(condition_digest(sampled, sampling={'seed': 7, 'mode': 'synthetic'}), GO_SAMPLED)
        self.assertEqual(condition_digest(minimal), GO_MINIMAL)

    def test_the_pinned_framing_digest_is_the_one_in_every_case_file_of_the_sealed_kit(self):
        found = set()
        count = 0

        def walk(value):
            nonlocal count
            if isinstance(value, dict):
                for key, item in value.items():
                    if key == 'framing' and isinstance(item, str):
                        found.add(item)
                        count += 1
                    walk(item)
            elif isinstance(value, list):
                for item in value:
                    walk(item)
        for path in sorted(KIT.glob('cases/*/case.json')):
            walk(json.loads(path.read_text()))
        self.assertGreater(count, 100, 'the kit holds framing digests to compare')
        self.assertEqual(found, {FRAMING})
        self.assertEqual(compare.FRAMING_DIGEST, FRAMING)


class SetsFile(Fixture):
    def test_no_sets_option_is_an_error(self):
        code, report, out, err = self.compare(sets=False)
        self.assertEqual((code, out), (2, ''))
        self.assertIn('the following arguments are required: --sets', err)

    def test_an_entry_with_another_member_is_refused(self):
        code, _, _, _ = self.compare()
        self.assertEqual(code, 0, 'the control: the same file without the extra member')
        self.sets[GO_LOOKUP]['note'] = 'x'
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertEqual(err, "error: sets file: the entry for prompt look-up-item holds the member 'note', which the sets file does not allow\n")

    def test_an_entry_missing_a_member_is_refused(self):
        del self.sets[GO_LOOKUP]['forwarded']
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertEqual(err, "error: sets file: the entry for prompt look-up-item has no member 'forwarded'\n")

    def test_a_key_that_is_not_a_lowercase_digest_is_refused(self):
        self.sets[GO_LOOKUP.upper()] = self.sets.pop(GO_LOOKUP)
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertEqual(err, 'error: sets file: a key of 64 characters is not a lowercase hexadecimal SHA-256 digest\n')


if __name__ == '__main__':
    unittest.main()
