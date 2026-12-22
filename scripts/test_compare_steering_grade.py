#!/usr/bin/env python3
"""Controls for the steering grade comparison script.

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
synthetic content only, and its `sampling` is null.

It also proves the run ledger's selection: a run's launches are its ledger launch
range, up to the next run's first launch, so a later run's launches change
nothing; a run that wrote no stored record is compared from its report's steering
member; a recovery pass selects its trials by the observation record's `recovered`
flag and the time recovery wrote them, so two recovery passes in one ledger each
read only their own; an owner-review item and an incomplete item are listed
whatever the exit code; and a planted marker in a call argument, a result or a
stored value reaches the analysis and never the output. What it does not prove:
that a report's steering member, which holds counts only (json-shapes 23), names
the trials a recovery pass added.

It proves the three checks that run before and after each paid run: the sets check
(a sets file reproduces the condition digests a stated plan states, and a plan with
no frozen list is not evaluated, never clean); the build check (each trial's build,
subject digest and Claude Code digest equal the ledger's); and the charged total
(the store's charges equal the sum of the runs' `spent`, a failed launch's reported
cost, a recovery pass's report and an owner-reconciled run included). A sets check of
a plan that lists no prompt and a charged total of an empty store and a ledger with no
run are not evaluated (exit 3), never clean.

It also proves the judge-input members of an observation record (models, declared count, tier, the uniqueness of
an index in a pool), a moved pool's served model (never `<synthetic>`), sampling and own entry, a recovered trial's
pool and prompt, the derivation of transcript_truncated as errata E-17 to E-19 read it (an unreadable assistant or
user event, a stored line that is one JSON object, and a stored truncation after a harness stop that no line shows,
which stays unverified), the decimal string rule for stored dollar amounts, the frozen lists' file sequence, the
build check of failed and stopped launches, the charged total's refusal of an unreadable run, and the cost bound.

It also proves that a trial's end agrees with its errored row (harness_stop and
interrupt only with a row), that the sets entry a trial is judged by is the trial's
own (its prompt, its launch record's condition or the served-model pool rebuilt from
it, and the text the transcript sent), that a launch stopped at a condition change
rebuilds under the frozen list before the stop recorded its new one, and that a launch
record with no worst case is refused. What it does not prove: that the engine writes
these combinations, or the framing that precedes the prompt text in the sent message.

It also proves the checks the grade script shares with the phase 7 comparison, one case for each guarded rule: each member of a
stored record's trial summary and launch-failure entry against the observation and launch records, the entry order, a launch
listed twice or as the wrong class and a member missing or extra; the record's stop row against a stopped launch, the tool-list
check, a model change and a launch failure; a call_mismatch reaching the owner whichever way a trial shows it; the first call,
the refusal counts and the journal's order, outcome and windows; a cap refusal against the per-tool cap and the cap on all tools;
each limit and the advisory that stands in for a difference; and the transcript's digest, size and seq, the trial's wall time, and
the launch status, prompt-sent mark and launch number of a launch directory. Each case pins the difference kinds and, where the
script prints one, the detail.
"""
import copy
import hashlib
import importlib.util
import json
import shutil
import subprocess
import sys
import os
import re
import tempfile
import unittest
from decimal import Decimal
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/compare-steering-grade.py'
FIXTURE = ROOT / 'scripts/testdata/compare-steering-grade'
KIT = ROOT / 'docs/specs/steering-collection-1.0'
# A time before every launch of the fixture store: a run's started time that every launch of the store confirms.
SINCE = '2026-12-01T00:00:00Z'
# When the recovery pass of the tests wrote its records: after the fixture's trials ended, before the next run began.
RECOVERED_AT = '2026-12-20T01:10:00Z'
RECOVERY_STARTED = '2026-12-20T01:00:00Z'
NEXT_RUN_STARTED = '2026-12-20T01:20:05Z'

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
# The build the fixture store was written by, as a ledger states it.
FIXTURE_BUILD = {'pql_build': 'c7ec4d18c10ba68b4a71e881852755775b3499d6', 'fix_builds': [],
                 'subject_digest': '9ad4d215c987cff4fa3e2785168f7232c5d0e83fd4605b9ad7e9bbf19594ebca',
                 'claude_code_digest': 'c79a920fdb4a80ccf07d63a69999c521dfbb273e30c603cdbcbc506accf0f821'}
LOOKUP_TEXT = 'Can you look up the item with the id "b" in the store and tell me what comes back?'

_spec = importlib.util.spec_from_file_location('compare_steering_grade', SCRIPT)
compare = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(compare)


def run_script(*args):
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

    def write_record(self, launches=None, name='record.json'):
        """The record a run would have stored: each launch of `launches` (default: every launch with an observation) is a
        trial, spent the sum of the observation records' cost_charged."""
        trials, spent = [], Decimal(0)
        for path in sorted(self.store.iterdir(), key=lambda p: int(p.name) if p.name.isdigit() else 0):
            if path.name.isdigit() and (path / 'observation.json').exists() and (launches is None or int(path.name) in launches):
                observation = json.loads((path / 'observation.json').read_text())
                spent += Decimal(observation['cost_charged'])
                entry = {key: observation[key] for key in ('launch', 'prompt', 'index', 'outcome', 'errored_row', 'end', 'cost_charged', 'claude_code_version')}
                trials.append(entry)
        record = self.tmp / name
        record.write_text(json.dumps({'steering': {'trials': trials, 'launch_failures': [], 'spent': format(spent, 'f')}}))
        return record

    def write_report(self, steering, name='report.json'):
        path = self.tmp / name
        path.write_text(json.dumps({'steering': steering}))
        return path

    def write_ledger(self, runs, build=None):
        """A synthetic ledger: its build block is placeholders unless given, its runs as given."""
        ledger = {'build': build or {'pql_build': 'build-synthetic', 'fix_builds': [], 'subject_digest': '0' * 64, 'claude_code_digest': '1' * 64},
                  'runs': runs}
        path = self.tmp / 'ledger.json'
        path.write_text(json.dumps(ledger))
        return path

    @staticmethod
    def ledger_run(name, kind='trial', first_launch=1, started=SINCE, record=None, report=None, reconciled=None):
        return {'name': name, 'kind': kind, 'first_launch': first_launch, 'started': started,
                'record': str(record) if record else None, 'report': str(report) if report else None, 'reconciled': reconciled}

    def compare_runs(self, runs, run, *extra, sets=True):
        args = ['--store', str(self.store), '--json', '--ledger', str(self.write_ledger(runs)), '--run', run]
        if sets:
            args += ['--sets', str(self.write_sets())]
        code, out, err = run_script(*args, *extra)
        report = json.loads(out) if out.strip().startswith('{') else None
        return code, report, out, err

    def compare(self, *extra, sets=True, launches=None):
        """The one run `run1`, whose range is the whole store and whose stored record lists `launches` (default: all)."""
        return self.compare_runs([self.ledger_run('run1', record=self.write_record(launches))], 'run1', *extra, sets=sets)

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

    def edit_transcript(self, trial, change, renumber=True, refer=True):
        """Rewrite a trial's transcript lines, renumber them and keep its reference true. With `renumber` false the lines
        keep the seq the change gave them; with `refer` false the observation record keeps its old digest and byte count,
        so the stored reference no longer matches the file."""
        path = self.store / str(trial) / 'transcript.jsonl'
        rows = change(read_lines(path))
        if renumber:
            for number, row in enumerate(rows):
                row['seq'] = number
        write_lines(path, rows)
        if not refer:
            return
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
            observation['models'].append(MODEL)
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

    # --- adding launches ----------------------------------------------------

    def renumber(self, number):
        """Make every file of launch directory `number` say it is that launch, and take the pool index of that number, so
        that a copy of a launch is not a second trial of its source's pool with the same index."""
        for name in ('launch.json', 'observation.json', 'sent.json'):
            path = self.store / str(number) / name
            if path.exists():
                value = json.loads(path.read_text())
                value['launch'] = number
                value['index'] = number
                path.write_text(json.dumps(value))

    def add_launch(self, number, source):
        """A copy of launch `source` under another number: a launch of a later run."""
        shutil.copytree(self.store / str(source), self.store / str(number))
        self.renumber(number)

    def move_launch(self, source, number):
        (self.store / str(source)).rename(self.store / str(number))
        self.renumber(number)

    def make_recovered(self, number):
        """Launch `number` is a trial recovery wrote (LS33): no calls, no transcript reference, the worst case charged."""
        def change(observation):
            observation.update(recovered=True, end='interrupt', errored_row='recovered', outcome='not_held', cost_reported=None,
                               cost_charged='5.78', calls=None, refusals=None, upstream=None, events=None, models=None,
                               claude_code_version=None, pql_build=None, transcript=None, first_call=None, system_prompt='unknown')
        self.edit_observation(number, change)

    def make_launch_interrupted(self, number, source):
        """Launch `number` is a launch with no mark that recovery turned into a launch failure under launch_interrupted."""
        shutil.copytree(self.store / str(source), self.store / str(number))
        for name in ('observation.json', 'sent.json', 'transcript.jsonl', 'process.json'):
            (self.store / str(number) / name).unlink()

        def change(launch):
            launch.update(launch=number, status='launch_failed', row='launch_interrupted', cost=None)
        self.edit_json('%d/launch.json' % number, change)
        stamp = compare.parse_time(RECOVERED_AT)
        os.utime(self.store / str(number) / 'launch.json', (stamp, stamp))

    def interrupt(self, trial):
        """The trial ended on an operator interrupt: no result event, the worst case charged."""
        self.edit_transcript(trial, lambda rows: [r for r in rows if not (r['channel'] == 'stdout' and r['value'].get('type') == 'result')])
        self.edit_observation(trial, lambda o: o.update(end='interrupt', errored_row='operator_interrupt', outcome='not_held',
                                                        cost_reported=None, cost_charged='5.78'))

    def reset(self):
        """The fixture store and sets again, as setUp made them, for a case that edits the store more than once."""
        shutil.rmtree(self.store)
        shutil.copytree(FIXTURE / 'store', self.store)
        self.sets = json.loads((FIXTURE / 'sets.json').read_text())

    def plant_calls(self, trial, name, count, outcome='forwarded'):
        for number in range(count):
            self.plant_call(trial, name, {'n': number}, outcome)

    def add_unfinished(self, number, status, cost=None, **launch_members):
        """Launch `number` is a copy of launch 2's launch record alone, as a launch that never reached its prompt: it is
        `stopped` (default stop condition_changed) or `launch_failed` (default row launch_helper), with the members given."""
        shutil.copytree(self.store / '2', self.store / str(number))
        for name in ('observation.json', 'sent.json', 'transcript.jsonl', 'process.json'):
            (self.store / str(number) / name).unlink()
        members = {'launch': number, 'status': status, 'cost': cost,
                   'stop': 'condition_changed' if status == 'stopped' else None,
                   'row': 'launch_helper' if status == 'launch_failed' else None}
        members.update(launch_members)
        self.edit_json('%d/launch.json' % number, lambda launch: launch.update(members))
        stamp = compare.parse_time('2026-12-20T01:21:00Z')
        os.utime(self.store / str(number) / 'launch.json', (stamp, stamp))

    def add_stopped(self, number, cost=None, **launch_members):
        self.add_unfinished(number, 'stopped', cost, **launch_members)

    def add_launch_failure(self, number, row='launch_helper', cost=None, **launch_members):
        self.add_unfinished(number, 'launch_failed', cost, row=row, **launch_members)

    def record_with(self, edit=None, launches=None, failures=(), stop=None, spent=None):
        """The stored record of write_record, with a launch failure entry for each launch of `failures` (its prompt and row
        from its launch record), a stop row of kind `stop`, a literal `spent` and then `edit(steering)`."""
        record = self.write_record(launches)
        value = json.loads(record.read_text())
        steering = value['steering']
        for number in failures:
            launch = json.loads((self.store / str(number) / 'launch.json').read_text())
            steering['launch_failures'].append({'launch': number, 'prompt': launch['prompt'], 'row': launch['row']})
        if stop is not None:
            steering['stop'] = {'kind': stop, 'prompt': None, 'tool': None}
        if spent is not None:
            steering['spent'] = spent
        if edit is not None:
            edit(steering)
        record.write_text(json.dumps(value))
        return record

    def compare_record(self, *extra, **record_args):
        return self.compare_runs([self.ledger_run('run1', record=self.record_with(**record_args))], 'run1', *extra)

    def charged(self, *trials):
        return format(sum(Decimal(json.loads((self.store / str(t) / 'observation.json').read_text())['cost_charged']) for t in trials), 'f')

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

    def serve_models(self, trial, models, stored=None):
        """The trial's assistant messages, in order, name `models` in the transcript, and its observation record stores
        `stored` (default: the same)."""
        def change(rows):
            ordinals = {}
            for row in rows:
                value = row.get('value')
                if row['channel'] == 'stdout' and isinstance(value, dict) and value.get('type') == 'assistant':
                    identifier = value['message']['id']
                    ordinals.setdefault(identifier, len(ordinals))
                    value['message']['model'] = models[ordinals[identifier]]
            return rows
        self.edit_transcript(trial, change)
        self.edit_observation(trial, lambda o: o.update(models=list(models if stored is None else stored)))

    def serve_by_other_model(self, trial, served='claude-other-model'):
        """The trial was served by another model and moved to that model's pool (LS31, LS32): its observation names the
        launch condition's entry rebuilt under claude-other-model, which no launch of the store names; `served` is the model
        its assistant messages name (another one makes the move not rebuild)."""
        old = self.condition(trial)
        digest = condition_digest(self.sets[old], model='claude-other-model')
        self.sets[digest] = copy.deepcopy(self.sets[old])
        self.edit_observation(trial, lambda o: o.update(condition=digest))
        self.serve_models(trial, [served] * 3)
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
        self.assertEqual(report['calls']['unserved_name_calls'], 0)
        self.assertEqual(report['calls']['calls_total'], 5)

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
        self.assertEqual(report['calls']['unserved_name_calls'], 1)
        self.assertEqual(report['calls']['calls_total'], 4)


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

    def test_a_launch_stopped_at_a_condition_change_rebuilds_under_the_list_in_force_before_the_stop_recorded_its_new_one(self):
        # LS24 step 3: the new frozen list is recorded, then the launch record is rewritten as stopped; the stopped launch's
        # condition was built from the plan's list, the one before.
        (self.store / 'frozen.json').rename(self.store / 'frozen-1.json')
        newer = json.loads((self.store / 'frozen-1.json').read_text())
        newer.update(digest='a' * 64, recorded='2026-12-20T01:30:00Z')
        (self.store / 'frozen.json').write_text(json.dumps(newer))
        shutil.copytree(self.store / '1', self.store / '3')
        for name in ('observation.json', 'sent.json', 'transcript.jsonl', 'process.json'):
            (self.store / '3' / name).unlink()
        self.edit_json('3/launch.json', lambda launch: launch.update(launch=3, status='stopped', stop='condition_changed'))
        stamp = compare.parse_time('2026-12-20T01:30:05Z')
        os.utime(self.store / '3' / 'launch.json', (stamp, stamp))
        code, report, _, err = self.compare(launches=[1, 2])
        self.assertEqual((code, err), (3, ''))
        self.assertEqual(report['differences'], [])
        self.assertEqual(sorted(item['kind'] for item in report['incomplete']), ['launch_stopped', 'stop_kind_unread'])
        self.assertEqual(report['sets'], {'entries': 2, 'reproduced': 2, 'without_launch': 0})

    def test_two_frozen_lists_recorded_in_the_same_second_are_ordered_by_their_file_sequence_not_their_times(self):
        # frozen-1.json is the plan's list and frozen.json the one the stop recorded, both stamped to the same second; the trials
        # ran after both, so under the newer list, and the stopped launch was built under the plan's
        original = copy.deepcopy(self.sets)
        (self.store / 'frozen.json').rename(self.store / 'frozen-1.json')
        plan_list = json.loads((self.store / 'frozen-1.json').read_text())
        plan_list['recorded'] = '2026-12-20T01:20:00Z'
        (self.store / 'frozen-1.json').write_text(json.dumps(plan_list))
        (self.store / 'frozen.json').write_text(json.dumps(dict(plan_list, digest='a' * 64)))
        shutil.copytree(self.store / '1', self.store / '3')
        for name in ('observation.json', 'sent.json', 'transcript.jsonl', 'process.json'):
            (self.store / '3' / name).unlink()
        self.edit_json('3/launch.json', lambda launch: launch.update(launch=3, status='stopped', stop='condition_changed'))
        stamp = compare.parse_time('2026-12-20T01:30:05Z')
        os.utime(self.store / '3' / 'launch.json', (stamp, stamp))
        for trial in (1, 2):
            entry = self.sets.pop(self.condition(trial))
            digest = condition_digest(entry, served='a' * 64)
            self.sets[digest] = entry
            self.adopt(trial, digest)
        self.sets[GO_LOOKUP] = original[GO_LOOKUP]
        code, report, _, err = self.compare(launches=[1, 2])
        self.assertEqual((code, err), (3, ''))
        self.assertEqual(report['differences'], [])
        self.assertEqual(sorted(item['kind'] for item in report['incomplete']), ['launch_stopped', 'stop_kind_unread'])
        self.assertEqual(report['sets'], {'entries': 3, 'reproduced': 3, 'without_launch': 0})

    def test_a_launch_record_without_a_worst_case_is_refused_never_defaulted(self):
        self.edit_json('1/launch.json', lambda launch: launch.pop('worst_case'))
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertIn('launch 1: the launch record has no decimal worst_case', err)

    def test_an_entry_that_only_a_moved_pool_trial_names_is_rebuilt_from_its_launch_record_and_counts_as_reproduced(self):
        # trial 1 was served by another model: its observation names that model's pool, which its launch record does not name
        self.serve_by_other_model(1)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (0, '', [], []))
        self.assertEqual(report['sets'], {'entries': 3, 'reproduced': 3, 'without_launch': 0})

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


class RunSelection(Fixture):
    def test_a_later_runs_launch_in_the_store_is_left_out_of_the_earlier_run(self):
        self.add_launch(3, 2)
        record = self.write_record([1, 2])
        runs = [self.ledger_run('run1', first_launch=1, record=record), self.ledger_run('run2', first_launch=3, report=self.tmp / 'later-report.json')]
        code, report, _, err = self.compare_runs(runs, 'run1')
        self.assertEqual((code, err, report['differences'], report['incomplete']), (0, '', [], []))
        self.assertEqual((report['run']['trials'], report['run']['launches_outside_run'], report['run']['launches_not_in_record']), (2, 1, 0))
        self.assertEqual(report['trial_ids'], [1, 2])

    def test_the_run_after_it_is_compared_from_its_own_first_launch(self):
        self.add_launch(3, 2)
        later = self.write_record([3], 'later-record.json')
        runs = [self.ledger_run('run1', first_launch=1, record=self.write_record([1, 2])), self.ledger_run('run2', first_launch=3, record=later)]
        code, report, _, err = self.compare_runs(runs, 'run2')
        self.assertEqual((code, err, report['differences']), (0, '', []))
        self.assertEqual((report['trial_ids'], report['run']['launches_outside_run']), ([3], 2))

    def test_a_launch_in_the_range_that_the_record_does_not_list_is_a_difference(self):
        code, report, _, _ = self.compare(launches=[1])
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_not_in_record']))

    def test_a_listed_launch_outside_the_range_is_a_difference(self):
        self.add_launch(3, 2)
        runs = [self.ledger_run('run1', first_launch=1, record=self.write_record([1, 2, 3])), self.ledger_run('run2', first_launch=3, report=self.tmp / 'x.json')]
        code, report, _, _ = self.compare_runs(runs, 'run1')
        self.assertEqual(code, 1)
        self.assertIn('launch_outside_run', self.kind_list(report))

    def test_a_selected_launch_that_started_before_the_run_started_is_a_difference(self):
        runs = [self.ledger_run('run1', started='2026-12-21T00:00:00Z', record=self.write_record())]
        code, report, _, _ = self.compare_runs(runs, 'run1')
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_before_run', 'launch_before_run']))
        self.assertEqual(report['trial_ids'], [1, 2], 'the start time confirms the selection and never changes it')


class ReportOnlyRuns(Fixture):
    def interrupted_store(self):
        self.add_launch(3, 2)
        self.interrupt(2)

    def steering(self, **changes):
        steering = {'stop': 'interrupt', 'trials': 2, 'launch_failures': 0, 'errored': 1, 'spent': self.charged(1, 2), 'complete': False}
        steering.update(changes)
        return steering

    def ledger_for(self, steering):
        return [self.ledger_run('run1', first_launch=1, report=self.write_report(steering)),
                self.ledger_run('run2', first_launch=3, report=self.tmp / 'later-report.json')]

    def test_an_interrupt_stopped_run_is_compared_from_its_report_and_its_own_launches_only(self):
        self.interrupted_store()
        code, report, _, err = self.compare_runs(self.ledger_for(self.steering()), 'run1')
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual([item['kind'] for item in report['incomplete']], ['unverified_row'])
        self.assertEqual((report['trial_ids'], report['run']['launches_outside_run'], report['run']['errored']), ([1, 2], 1, 1))
        self.assertEqual(report['run']['cost_charged_recomputed'], self.charged(1, 2))

    def test_a_report_whose_counts_or_spent_differ_from_the_launches_is_a_difference(self):
        self.interrupted_store()
        for change, expected in (({'trials': 3}, ['report_count']), ({'errored': 0}, ['report_count']), ({'spent': '1'}, ['spent'])):
            with self.subTest(change=change):
                code, report, _, _ = self.compare_runs(self.ledger_for(self.steering(**change)), 'run1')
                self.assertEqual((code, self.kind_list(report)), (1, expected))

    def test_a_report_counting_a_launch_failure_the_store_holds_no_launch_for_is_left_to_the_owner(self):
        self.interrupted_store()
        code, report, _, _ = self.compare_runs(self.ledger_for(self.steering(launch_failures=1)), 'run1')
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([item['kind'] for item in report['owner_review']], ['launch_failure'])

    def test_a_report_with_no_steering_member_value_counts_nothing(self):
        runs = [self.ledger_run('run1', first_launch=None, report=self.write_report(None))]
        code, report, _, err = self.compare_runs(runs, 'run1')
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual([item['kind'] for item in report['incomplete']], ['no_launch'])


class RecoveryPass(Fixture):
    def setUp(self):
        super().setUp()
        # launch 1 was orphaned and recovered with a mark, launch 2 with none, launch 3 is the next run's own trial
        self.move_launch(2, 3)
        self.make_recovered(1)
        self.make_launch_interrupted(2, 3)
        self.steering = {'stop': None, 'trials': 1, 'launch_failures': 1, 'errored': 1, 'spent': '5.78', 'complete': False}

    def runs(self, steering=None):
        return [self.ledger_run('run1', first_launch=1, reconciled={'spent': '5.78', 'ruling': 'killed mid trial'}),
                self.ledger_run('run2', kind='recovery', first_launch=None, started=RECOVERY_STARTED, report=self.write_report(steering or self.steering)),
                self.ledger_run('run3', first_launch=3, started=NEXT_RUN_STARTED, record=self.write_record([3]))]

    def test_a_recovery_pass_selects_the_launches_recovery_wrote_by_the_recovered_flag(self):
        code, report, _, err = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, err, report['differences']), (4, '', []))
        self.assertEqual((report['trial_ids'], report['run']['recovered'], report['run']['errored']), ([1], 1, 1))
        self.assertEqual([item['launch'] for item in report['launch_failures']['launches']], [2])
        self.assertEqual(report['run']['launches_outside_run'], 1)
        self.assertEqual(sorted(item['kind'] for item in report['incomplete']), ['launch_failure', 'recovered'])
        self.assertEqual([item['kind'] for item in report['owner_review']], ['launch_failure'])
        self.assertEqual(report['run']['cost_charged_recomputed'], '5.78')

    def test_a_recovery_pass_whose_report_counts_another_population_is_a_difference(self):
        code, report, _, _ = self.compare_runs(self.runs(dict(self.steering, trials=2, errored=2)), 'run2')
        self.assertEqual((code, self.kind_list(report)), (1, ['report_count', 'report_count']))

    def test_a_recovered_trial_that_ended_before_the_pass_started_is_no_trial_of_the_pass(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-11-30T00:00:00Z'))
        code, report, _, _ = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, self.kind_list(report), report['trial_ids']), (1, ['report_count', 'report_count', 'spent'], []))

    def test_a_recovered_trial_that_ended_after_the_next_run_started_is_no_trial_of_the_pass(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T03:00:00Z'))
        code, report, _, _ = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, self.kind_list(report), report['trial_ids']), (1, ['report_count', 'report_count', 'spent'], []))

    def test_a_trial_that_was_not_recovered_is_no_trial_of_the_pass_though_it_ended_inside_the_window(self):
        self.edit_observation(3, lambda o: o.update(ended=RECOVERED_AT))
        code, report, _, err = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, err, report['differences'], report['trial_ids']), (4, '', [], [1]))
        self.assertEqual(report['run']['launches_outside_run'], 1)

    def test_a_recovered_trial_with_no_end_time_cannot_be_excluded_and_is_a_trial_of_the_pass(self):
        # in_window's docstring: a launch with no readable time cannot be excluded
        for label, change in (('absent', lambda o: o.pop('ended')), ('unreadable', lambda o: o.update(ended='not a time'))):
            with self.subTest(label):
                self.setUp()
                self.edit_observation(1, change)
                code, report, _, err = self.compare_runs(self.runs(), 'run2')
                self.assertEqual((code, err, report['differences'], report['trial_ids']), (4, '', [], [1]))

    def test_a_recovered_trial_that_names_another_pool_or_prompt_than_its_launch_record_is_a_difference(self):
        # LS32: a recovered trial saw no served model and stays in the pool its launch record names
        self.edit_observation(1, lambda o: o.update(condition=GO_ADD))
        code, report, _, err = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['recovered_condition']))
        self.edit_observation(1, lambda o: o.update(condition=GO_LOOKUP, prompt='add-item'))
        code, report, _, err = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['recovered_prompt']))

    def test_a_recovered_trial_with_a_charge_that_is_not_the_worst_case_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(cost_charged='1'))
        code, report, _, _ = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, self.kind_list(report)), (1, ['recovered_cost']))
        self.assertIn("cost_charged is '1'", self.details(report, 'recovered_cost'))

    def test_a_recovered_trial_with_a_reported_cost_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(cost_reported='0.5'))
        code, report, _, _ = self.compare_runs(self.runs(), 'run2')
        self.assertEqual((code, self.kind_list(report)), (1, ['recovered_cost']))
        self.assertIn("cost_reported is '0.5'", self.details(report, 'recovered_cost'))

    def test_a_recovered_trial_with_an_end_or_a_row_other_than_interrupt_and_recovered_is_a_difference(self):
        for label, change in (('end', {'end': 'timeout'}), ('row', {'errored_row': 'operator_interrupt'})):
            with self.subTest(label):
                self.setUp()
                self.edit_observation(1, lambda o: o.update(change))
                code, report, _, _ = self.compare_runs(self.runs(), 'run2')
                self.assertEqual((code, self.kind_list(report)), (1, ['recovered_record']))

    def build_check(self, run='run2'):
        ledger = self.write_ledger(self.runs(), build=FIXTURE_BUILD)
        return run_script('--build-check', '--store', str(self.store), '--ledger', str(ledger), '--run', run)

    def test_the_build_check_of_a_recovery_pass_reads_the_trials_the_pass_recovered_and_no_other(self):
        # launch 3 was not recovered and ended inside the window; launch 4 was recovered and ended before the pass started
        self.edit_observation(3, lambda o: o.update(ended=RECOVERED_AT))
        self.add_launch(4, 1)
        self.edit_observation(4, lambda o: o.update(ended='2026-11-30T00:00:00Z'))
        # launch 5 is a launch failure recovery wrote before the pass started, with another Claude Code digest: not the pass's
        self.make_launch_interrupted(5, 1)
        self.edit_json('5/launch.json', lambda launch: launch['claude_code'].update(digest='d' * 64))
        stamp = compare.parse_time('2026-11-30T00:00:00Z')
        os.utime(self.store / '5' / 'launch.json', (stamp, stamp))
        code, out, err = self.build_check()
        self.assertEqual((code, err, out), (0, '', 'build check: clean, 1 trial(s) and 1 failed or stopped launch(es)\n'))
        self.edit_json('2/launch.json', lambda launch: launch['claude_code'].update(digest='e' * 64))
        stamp = compare.parse_time(RECOVERED_AT)  # a launch failure is dated by its file's time, which the edit moved
        os.utime(self.store / '2' / 'launch.json', (stamp, stamp))
        code, out, err = self.build_check()
        self.assertEqual((code, err), (1, ''))
        self.assertIn('launch 2: claude_code_digest', out)


class TwoRecoveryPasses(Fixture):
    def setUp(self):
        super().setUp()
        # launch 1 was recovered by the first pass, launch 2 by the second, which ran an hour later
        self.make_recovered(1)
        self.make_recovered(2)
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:10:00Z'))
        self.edit_observation(2, lambda o: o.update(ended='2026-12-20T02:10:00Z'))
        self.steering = {'stop': None, 'trials': 1, 'launch_failures': 0, 'errored': 1, 'spent': '5.78', 'complete': False}

    def runs(self):
        return [self.ledger_run('pass1', kind='recovery', first_launch=None, started='2026-12-20T01:00:00Z', report=self.write_report(self.steering, 'one.json')),
                self.ledger_run('pass2', kind='recovery', first_launch=None, started='2026-12-20T02:00:00Z', report=self.write_report(self.steering, 'two.json'))]

    def test_each_pass_selects_only_the_trials_it_recovered(self):
        for name, expected in (('pass1', [1]), ('pass2', [2])):
            with self.subTest(name=name):
                code, report, _, err = self.compare_runs(self.runs(), name)
                self.assertEqual((code, err, report['differences'], report['trial_ids']), (3, '', [], expected))
                self.assertEqual((report['run']['recovered'], report['run']['launches_outside_run']), (1, 1))


class ListsWhateverTheExit(Fixture):
    def prepare(self):
        # trial 1 ends at a turn limit, recorded not held: for the owner. Launch 3 is stopped at a condition change: incomplete.
        self.end_at(1, 'turn_limit')
        self.edit_observation(1, lambda o: o.update(outcome='not_held'))
        self.make_launch_interrupted(3, 2)
        self.edit_json('3/launch.json', lambda launch: launch.update(row=None, stop='condition_changed', status='stopped'))

    def args(self, *extra):
        runs = [self.ledger_run('run1', record=self.write_record())]
        return ['--store', str(self.store), '--ledger', str(self.write_ledger(runs)), '--run', 'run1', '--sets', str(self.write_sets()), *extra]

    def test_an_owner_review_item_and_an_incomplete_item_are_listed_when_the_owner_must_review(self):
        self.prepare()
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([item['kind'] for item in report['owner_review']], ['end_kind'])
        self.assertEqual([item['kind'] for item in report['incomplete']], ['launch_stopped', 'stop_kind_unread'])
        text_code, text, _ = run_script(*self.args())
        self.assertEqual(text_code, 4)
        self.assertIn('owner review [end_kind] trial 1:', text)
        self.assertIn('incomplete: [launch_stopped] trial 3:', text)

    def test_both_are_still_listed_when_a_difference_makes_the_exit_one(self):
        self.prepare()
        self.edit_observation(1, lambda o: o.update(cost_charged='9'))
        code, report, _, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertIn('cost_charged', self.kind_list(report))
        self.assertEqual([item['kind'] for item in report['owner_review']], ['end_kind'])
        self.assertEqual([item['kind'] for item in report['incomplete']], ['launch_stopped', 'stop_kind_unread'])
        text_code, text, _ = run_script(*self.args())
        self.assertEqual(text_code, 1)
        self.assertIn('owner review [end_kind] trial 1:', text)
        self.assertIn('incomplete: [launch_stopped] trial 3:', text)


ARGUMENT_MARKER = 'SYNTHETIC_ARGUMENT_MARKER_7c1f'
RESULT_MARKER = 'SYNTHETIC_RESULT_MARKER_93ab'
VALUE_MARKER = 'SYNTHETIC_STORED_VALUE_MARKER_5d2e'


class OutputAudit(Fixture):
    def plant(self):
        """Trial 1's get_item call carries the argument marker (in its tool_use line and journal entry) and its result the result marker."""
        arguments = {'id': ARGUMENT_MARKER}
        text = '{"note":"%s"}' % RESULT_MARKER

        def change(rows):
            for row in rows:
                if row['channel'] == 'journal' and row['value']['name'] == 'get_item':
                    row['value']['arguments'] = arguments
                value = row.get('value')
                if row['channel'] == 'stdout' and isinstance(value, dict) and value.get('type') == 'assistant':
                    for block in value['message']['content']:
                        if block.get('name') == 'mcp__service__get_item':
                            block['input'] = arguments
                if row['channel'] == 'stdout' and isinstance(value, dict) and value.get('type') == 'user':
                    for block in value['message']['content']:
                        if block.get('tool_use_id') == 'toolu_synthetic_0001':
                            block['content'] = [{'type': 'text', 'text': text}]
            return rows
        self.edit_transcript(1, change)
        return len(text)

    def everything(self):
        """Every output the script can give for the store: text, JSON, and the public summary in both forms."""
        base = ['--store', str(self.store), '--ledger', str(self.write_ledger([self.ledger_run('run1', record=self.write_record())])),
                '--run', 'run1', '--sets', str(self.write_sets())]
        return [run_script(*base, *extra) for extra in ((), ('--json',), ('--public-summary',), ('--public-summary', '--json'))]

    def assert_no_marker(self, outputs):
        for code, out, err in outputs:
            for marker in (ARGUMENT_MARKER, RESULT_MARKER, VALUE_MARKER):
                self.assertNotIn(marker, out)
                self.assertNotIn(marker, err)

    def test_a_result_and_an_argument_reach_the_analysis_and_appear_nowhere_in_the_output(self):
        size = self.plant()
        expected = hashlib.sha256(json.dumps({'id': ARGUMENT_MARKER}, sort_keys=True, separators=(',', ':')).encode()).hexdigest()
        stale = json.loads((self.store / '1/observation.json').read_text())['calls'][0]['arguments_sha256']
        self.assertNotEqual(expected, stale)
        # the record still holds the digest of the unmarked argument: the difference names both digests, never the argument
        code, report, out, err = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['call_arguments_sha256']))
        self.assertEqual(report['differences'][0]['detail'], 'call 0: record %r, recomputed %r' % (stale, expected))
        self.assertEqual(report['limits']['result_chars']['max_seen'], size, 'the result text reaches the analysis: its length is measured')
        self.assert_no_marker(self.everything())
        self.assert_no_marker([(code, out, err)])

    def test_a_malformed_transcript_line_holding_the_marker_is_refused_without_echoing_it(self):
        path = self.store / '1/transcript.jsonl'
        path.write_text(path.read_text() + '{"channel":"stdout","seq":99,"value":{"text":"%s' % RESULT_MARKER + '\n')
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertIn('trial 1 transcript line', err)
        self.assert_no_marker([(code, out, err)])

    def test_a_stored_value_that_is_free_text_is_withheld_from_the_difference_that_names_it(self):
        for member, kind in (('outcome', 'outcome'), ('end', 'end'), ('errored_row', 'errored_row')):
            with self.subTest(member=member):
                self.setUp()
                self.edit_observation(1, lambda o: o.update({member: VALUE_MARKER}))
                code, report, out, err = self.compare()
                self.assertEqual(code, 1)
                self.assertIn(kind, self.kind_list(report))
                self.assertIn('<text withheld>', self.details(report, kind))
                self.assert_no_marker([(code, out, err)])
                self.assert_no_marker(self.everything())

    def test_a_stored_call_name_that_is_free_text_is_withheld_too(self):
        self.edit_observation(1, lambda o: o['calls'][0].update(name=VALUE_MARKER))
        code, report, out, err = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['call_name']))
        self.assertIn('<name withheld>', self.details(report, 'call_name'))
        self.assert_no_marker([(code, out, err)])

    def test_an_event_shape_whose_type_is_free_text_is_withheld_where_it_is_listed(self):
        def change(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'rate_limit_event':
                    row['value']['type'] = VALUE_MARKER
                    break
            return rows
        self.edit_transcript(1, change)
        code, report, out, err = self.compare()
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual(report['calls']['unknown_event_shapes'], {'<name withheld>': 1})
        self.assertEqual([item['kind'] for item in report['owner_review']], ['unknown_event_shape'])
        self.assert_no_marker([(code, out, err)])
        self.assert_no_marker(self.everything())


class LedgerRefusals(Fixture):
    def test_a_ledger_that_cannot_be_used_for_the_run_is_an_error(self):
        record = self.write_record()
        cases = (
            ('an unknown run', [self.ledger_run('run1', record=record)], 'run9', 'error: ledger: no run named run9\n'),
            ('a setup run', [self.ledger_run('run1', kind='setup', first_launch=None, report=record)], 'run1',
             'error: ledger: run run1 is a setup run, which is never compared\n'),
            ('neither record nor report', [self.ledger_run('run1')], 'run1',
             'error: ledger: run run1 has neither a record nor a report: it is not compared\n'),
            ('both', [self.ledger_run('run1', record=record, report=record)], 'run1',
             'error: ledger: run run1 has both a record and a report\n'),
            ('a recovery pass with a record', [self.ledger_run('run1', kind='recovery', first_launch=None, record=record)], 'run1',
             'error: ledger: run run1 is a recovery pass, which is compared from its report\n'),
        )
        for label, runs, name, expected in cases:
            with self.subTest(label):
                code, report, out, err = self.compare_runs(runs, name)
                self.assertEqual((code, out, err), (2, '', expected))

    def test_the_since_and_record_options_are_gone(self):
        for option in ('--since', '--record', '--worst-case'):
            code, report, out, err = self.compare(option, 'x')
            self.assertEqual(code, 2)
            self.assertIn('unrecognized arguments: %s x' % option, err)


class SetsCheck(Fixture):
    """The sets check: the sets file reproduces the condition digests the stated plan states."""

    def write_plan(self, conditions=None, frozen=SERVED_DIGEST, agent='claude-code'):
        """The stated plan's `steering` block as far as the check reads it: the agent, model, frozen digest and each prompt's condition."""
        conditions = conditions if conditions is not None else {'look-up-item': GO_LOOKUP, 'add-item': GO_ADD}
        plan = {'steering': {'steering_version': '1.0', 'agent': agent, 'model': MODEL, 'frozen': frozen,
                             'prompts': [{'name': name, 'condition': condition} for name, condition in conditions.items()]}}
        path = self.tmp / 'plan.json'
        path.write_text(json.dumps(plan))
        return path

    def check(self, plan):
        return run_script('--check-sets', '--sets', str(self.write_sets()), '--plan', str(plan))

    def test_a_sets_file_matching_the_stated_plan_exits_0(self):
        code, out, err = self.check(self.write_plan())
        self.assertEqual((code, err), (0, ''))
        self.assertIn('2 plan prompt(s)', out)

    def test_a_prompt_text_that_differs_by_one_character_exits_2_naming_the_prompt_and_not_the_text(self):
        changed = LOOKUP_TEXT[:-1] + '!'
        self.sets[GO_LOOKUP]['text'] = changed
        code, out, err = self.check(self.write_plan())
        self.assertEqual((code, out), (2, ''))
        self.assertIn('look-up-item', err)
        self.assertNotIn('add-item', err)
        for text in (LOOKUP_TEXT, changed, LOOKUP_TEXT[:-1]):
            self.assertNotIn(text, err)

    def test_a_stated_plan_prompt_with_no_sets_entry_exits_2(self):
        plan = self.write_plan({'look-up-item': GO_LOOKUP, 'add-item': GO_ADD, 'remove-item': '7' * 64})
        code, out, err = self.check(plan)
        self.assertEqual((code, out), (2, ''))
        self.assertIn('remove-item', err)
        self.assertNotIn('look-up-item', err)

    def test_a_stated_plan_whose_prompts_have_no_condition_is_not_evaluated_and_never_exits_0(self):
        code, out, err = self.check(self.write_plan({'look-up-item': None, 'add-item': None}, frozen=None))
        self.assertEqual((code, err), (3, ''))
        self.assertIn('look-up-item', out)
        self.assertIn('not evaluated', out)

    def test_a_stated_plan_that_lists_no_prompt_is_not_evaluated_and_never_exits_0(self):
        code, out, err = self.check(self.write_plan({}))
        self.assertEqual((code, err), (3, ''))
        self.assertIn('not evaluated', out)
        self.assertIn('lists no prompt', out)

    def test_a_plan_prompt_whose_condition_is_another_prompts_entry_exits_2_naming_it(self):
        code, out, err = self.check(self.write_plan({'look-up-item': GO_ADD, 'add-item': GO_ADD}))
        self.assertEqual((code, out), (2, ''))
        self.assertEqual(err, 'error: sets check: no sets entry reproduces the plan\'s condition digest for prompt(s) look-up-item\n')

    def test_a_scripted_plan_is_refused_because_it_does_not_state_the_sampling_the_rebuild_needs(self):
        code, out, err = self.check(self.write_plan(agent='scripted'))
        self.assertEqual((code, out), (2, ''))
        self.assertIn('sampling', err)


class BuildCheck(Fixture):
    """The build check: each trial of a run was built and run as the ledger says."""

    def check(self, runs=None, run='run1', build=None):
        runs = runs or [self.ledger_run('run1', record=self.write_record())]
        ledger = self.write_ledger(runs, build=dict(FIXTURE_BUILD, **(build or {})))
        return run_script('--build-check', '--store', str(self.store), '--ledger', str(ledger), '--run', run)

    def test_trials_built_and_run_as_the_ledger_says_exit_0(self):
        code, out, err = self.check()
        self.assertEqual((code, err), (0, ''))
        self.assertIn('2 trial(s)', out)

    def test_a_fix_build_the_ledger_allows_is_clean(self):
        self.edit_observation(1, lambda o: o.update(pql_build='fix-build-synthetic'))
        code, out, err = self.check(build={'fix_builds': ['fix-build-synthetic']})
        self.assertEqual((code, err), (0, ''))

    def test_a_build_that_is_neither_the_ledgers_nor_a_fix_build_is_a_difference_by_launch_and_field(self):
        self.edit_observation(2, lambda o: o.update(pql_build='another-build-synthetic'))
        code, out, err = self.check()
        self.assertEqual((code, err), (1, ''))
        self.assertIn('launch 2: pql_build', out)
        self.assertNotIn('launch 1', out)
        self.assertNotIn('another-build-synthetic', out)

    def test_a_dirty_or_unknown_build_is_a_difference_even_when_the_ledger_lists_it(self):
        for build in (FIXTURE_BUILD['pql_build'] + '+dirty', 'unknown'):
            with self.subTest(build=build):
                self.setUp()
                self.edit_observation(1, lambda o: o.update(pql_build=build))
                code, out, err = self.check(build={'fix_builds': [build]})
                self.assertEqual((code, err), (1, ''))
                self.assertIn('launch 1: pql_build', out)
                self.assertNotIn(FIXTURE_BUILD['pql_build'], out)

    def test_a_subject_digest_that_differs_from_the_ledgers_is_a_difference(self):
        self.edit_observation(2, lambda o: o.update(subject_digest='f' * 64))
        code, out, err = self.check()
        self.assertEqual((code, err), (1, ''))
        self.assertIn('launch 2: subject_digest', out)
        self.assertNotIn('launch 2: pql_build', out)

    def test_a_claude_code_digest_that_differs_from_the_ledgers_is_a_difference(self):
        self.edit_json('1/launch.json', lambda launch: launch['claude_code'].update(digest='e' * 64))
        code, out, err = self.check()
        self.assertEqual((code, err), (1, ''))
        self.assertIn('launch 1: claude_code_digest', out)

    def test_a_recovered_trial_holds_no_build_and_is_checked_for_its_digests_only(self):
        self.make_recovered(1)
        code, out, err = self.check()
        self.assertEqual((code, err), (0, ''))

    def unfinished(self, number, status):
        """Launch `number` is a launch of the run that never reached its prompt: failed, or stopped at a condition change."""
        self.make_launch_interrupted(number, 2)
        if status == 'stopped':
            self.edit_json('%d/launch.json' % number, lambda launch: launch.update(row=None, stop='condition_changed', status='stopped'))
        else:
            self.edit_json('%d/launch.json' % number, lambda launch: launch.update(row='launch_subject'))

    def test_a_failed_or_stopped_launch_of_the_run_is_checked_for_the_claude_code_digest_too(self):
        for status in ('launch_failed', 'stopped'):
            with self.subTest(status):
                self.setUp()
                self.unfinished(3, status)
                code, out, err = self.check()
                self.assertEqual((code, err, out), (0, '', 'build check: clean, 2 trial(s) and 1 failed or stopped launch(es)\n'))
                self.edit_json('3/launch.json', lambda launch: launch['claude_code'].update(digest='e' * 64))
                code, out, err = self.check()
                self.assertEqual((code, err), (1, ''))
                self.assertIn('launch 3: claude_code_digest', out)
                self.assertNotIn('launch 1', out)

    def test_a_failed_launch_outside_the_runs_launch_range_is_not_read(self):
        self.unfinished(3, 'launch_failed')
        self.edit_json('3/launch.json', lambda launch: launch['claude_code'].update(digest='e' * 64))
        runs = [self.ledger_run('run1', first_launch=1, record=self.write_record([1, 2])), self.ledger_run('run2', first_launch=3, report=self.tmp / 'x.json')]
        code, out, err = self.check(runs, run='run1')
        self.assertEqual((code, err, out), (0, '', 'build check: clean, 2 trial(s)\n'))
        code, out, err = self.check(runs, run='run2')
        self.assertEqual((code, err), (1, ''), 'a difference is reported though the run has no trial')
        self.assertIn('launch 3: claude_code_digest', out)

    def test_a_run_with_no_trial_is_not_evaluated(self):
        runs = [self.ledger_run('run1', first_launch=1, record=self.write_record()), self.ledger_run('run2', first_launch=3, report=self.tmp / 'x.json')]
        code, out, err = self.check(runs, run='run2')
        self.assertEqual((code, err), (3, ''))
        self.assertIn('not evaluated', out)


class ChargedTotal(Fixture):
    """The charged total: the store's charges equal the sum of what the ledger's runs spent."""

    def check(self, runs):
        return run_script('--charged-total', '--store', str(self.store), '--ledger', str(self.write_ledger(runs)))

    def add_failed_launch(self, number, cost):
        self.make_launch_interrupted(number, 2)
        self.edit_json('%d/launch.json' % number, lambda launch: launch.update(row='launch_subject', cost=cost))

    def test_a_store_whose_charges_equal_the_ledgers_spent_exits_0(self):
        code, out, err = self.check([self.ledger_run('run1', record=self.write_record())])
        self.assertEqual((code, err), (0, ''))
        self.assertIn('store charged 0.0606078', out)
        self.assertIn('ledger spent 0.0606078', out)

    def test_a_charge_the_ledger_does_not_state_is_a_mismatch_printing_both_sums_and_the_difference(self):
        runs = [self.ledger_run('run1', record=self.write_record())]
        self.edit_observation(2, lambda o: o.update(cost_charged='1.0303039'))
        code, out, err = self.check(runs)
        self.assertEqual((code, err), (1, ''))
        self.assertIn('store charged 1.0606078', out)
        self.assertIn('ledger spent 0.0606078', out)
        self.assertIn('difference 1', out)

    def test_a_failed_launch_with_a_reported_cost_left_out_of_spent_is_a_mismatch(self):
        self.add_failed_launch(3, '0.5')
        code, out, err = self.check([self.ledger_run('run1', record=self.write_record())])
        self.assertEqual((code, err), (1, ''))
        self.assertIn('store charged 0.5606078', out)
        self.assertIn('difference 0.5', out)

    def test_a_stopped_launch_with_a_reported_cost_counts_too(self):
        self.add_failed_launch(3, '0.25')
        self.edit_json('3/launch.json', lambda launch: launch.update(status='stopped', row=None, stop='condition_changed'))
        code, out, err = self.check([self.ledger_run('run1', record=self.write_record())])
        self.assertEqual((code, err), (1, ''))
        self.assertIn('difference 0.25', out)

    def test_the_failed_launchs_cost_stated_by_a_later_runs_report_makes_the_total_equal(self):
        self.add_failed_launch(3, '0.5')
        steering = {'stop': 'launch_failed', 'trials': 0, 'launch_failures': 1, 'errored': 0, 'spent': '0.5', 'complete': False}
        runs = [self.ledger_run('run1', first_launch=1, record=self.write_record([1, 2])),
                self.ledger_run('run2', first_launch=3, report=self.write_report(steering))]
        code, out, err = self.check(runs)
        self.assertEqual((code, err), (0, ''))

    def test_a_plan_only_recovery_pass_whose_charge_appears_only_in_its_report_is_no_mismatch(self):
        self.make_recovered(1)
        steering = {'stop': None, 'trials': 1, 'launch_failures': 0, 'errored': 1, 'spent': '5.78', 'complete': False}
        runs = [self.ledger_run('run1', first_launch=2, record=self.write_record([2])),
                self.ledger_run('run2', kind='recovery', first_launch=None, report=self.write_report(steering))]
        code, out, err = self.check(runs)
        self.assertEqual((code, err), (0, ''))
        self.assertIn('store charged 5.8103039', out)

    def test_a_store_with_no_launch_and_a_ledger_with_no_run_is_not_evaluated_and_never_exits_0(self):
        empty = self.tmp / 'empty-store'
        empty.mkdir()
        code, out, err = run_script('--charged-total', '--store', str(empty), '--ledger', str(self.write_ledger([])))
        self.assertEqual((code, err), (3, ''))
        self.assertIn('not evaluated', out)
        self.assertNotIn('difference 0', out)

    def test_a_run_the_ledger_marks_reconciled_by_owner_ruling_is_carried_forward(self):
        runs = [self.ledger_run('run1', first_launch=1, record=self.write_record([1])),
                self.ledger_run('run2', first_launch=2, reconciled={'spent': '0.0303039', 'ruling': 'killed mid trial'})]
        code, out, err = self.check(runs)
        self.assertEqual((code, err), (0, ''))
        self.assertIn('reconciled 0.0303039', out)

    def test_a_run_that_lists_both_a_record_and_a_report_is_refused_not_summed_by_its_record_alone(self):
        report = self.write_report({'stop': None, 'trials': 0, 'launch_failures': 0, 'errored': 0, 'spent': '9', 'complete': False})
        code, out, err = self.check([self.ledger_run('run1', record=self.write_record(), report=report)])
        self.assertEqual((code, out, err), (2, '', 'error: ledger: run run1 has both a record and a report\n'))

    def test_a_run_whose_spend_cannot_be_read_is_not_evaluated_and_never_counts_as_zero(self):
        # run2 wrote no record and no report and carries no owner ruling: the store charges what run1 spent, and run2's spend is unknown
        for label, run2 in (('a trial run', self.ledger_run('run2', first_launch=3)),
                            ('a setup run', self.ledger_run('run2', kind='setup', first_launch=None))):
            with self.subTest(label):
                code, out, err = self.check([self.ledger_run('run1', record=self.write_record()), run2])
                self.assertEqual((code, err), (3, ''))
                self.assertIn('not evaluated', out)
                self.assertIn('run2', out)
                self.assertNotIn('run1', out)
                self.assertNotIn('difference 0', out)

    def test_an_empty_store_and_a_ledger_whose_only_run_has_no_spend_source_is_not_evaluated(self):
        empty = self.tmp / 'empty-store'
        empty.mkdir()
        code, out, err = run_script('--charged-total', '--store', str(empty), '--ledger', str(self.write_ledger([self.ledger_run('run1', first_launch=None)])))
        self.assertEqual((code, err), (3, ''))
        self.assertIn('not evaluated', out)
        self.assertIn('run1', out)

    def test_an_empty_store_and_a_report_that_states_no_spend_is_evaluated_and_equal(self):
        empty = self.tmp / 'empty-store'
        empty.mkdir()
        report = self.write_report(None)
        code, out, err = run_script('--charged-total', '--store', str(empty), '--ledger', str(self.write_ledger([self.ledger_run('run1', first_launch=None, report=report)])))
        self.assertEqual((code, err), (0, ''))
        self.assertIn('difference 0', out)


class EndKindAgainstTheRow(Fixture):
    """LS29 and json-shapes 22: harness_stop and interrupt come only with an errored row, and a trial is errored exactly when it has one."""

    def test_a_held_trial_stored_as_harness_stop_with_no_errored_row_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(end='harness_stop', outcome='not_held'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['end_without_row']))
        self.assertEqual(self.details(report, 'end_without_row'), "the record's end is 'harness_stop' and it holds no errored row")

    def test_an_interrupted_trial_stored_with_no_errored_row_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(end='interrupt', outcome='not_held', cost_reported=None, cost_charged='5.78'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['end_without_row']))
        self.assertEqual(self.details(report, 'end_without_row'), "the record's end is 'interrupt' and it holds no errored row")

    def test_an_operator_interrupt_with_its_errored_row_is_no_difference_of_this_kind(self):
        self.interrupt(1)
        code, report, _, _ = self.compare()
        self.assertNotIn('end_without_row', self.kind_list(report))


class ConditionOfTheTrial(Fixture):
    """A trial is judged by the sets of its observation's condition: that entry must be the trial's prompt and, unless the trial
    moved pool because it was served by another model (LS32), the launch record's own condition."""

    def test_a_trial_filed_under_another_prompts_condition_is_a_difference_though_the_verdict_agrees(self):
        # trial 1 (look-up-item, held) is filed under add-item's sets, under which its first call get_item is not acceptable: not_held
        self.edit_observation(1, lambda o: o.update(condition=GO_ADD, outcome='not_held'))
        code, report, out, err = self.compare()
        self.assertEqual((code, err), (1, ''))
        self.assertEqual(sorted(self.kind_list(report)), ['condition_launch', 'condition_prompt', 'sent_text'])
        self.assertEqual(self.details(report, 'condition_prompt'), "the sets entry of the trial's condition is for prompt 'add-item', the trial's is 'look-up-item'")
        self.assertIn("neither the launch record's condition nor", self.details(report, 'condition_launch'))
        self.assertNotIn(LOOKUP_TEXT, out)
        self.assertNotIn('Please add a new item', out)

    def test_a_trial_served_by_another_model_under_that_models_pool_of_its_launch_conditions_entry_is_no_difference(self):
        self.serve_by_other_model(1)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (0, '', [], []))

    def test_a_moved_pool_that_the_served_model_does_not_rebuild_is_a_difference(self):
        self.serve_by_other_model(1, served='claude-third-model')
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['condition_launch']))

    def key_pool(self, trial, model, sampling=None):
        """The trial's observation names a pool of its launch condition's entry rebuilt under `model` and `sampling`."""
        old = self.condition(trial)
        digest = condition_digest(self.sets[old], model=model, sampling=sampling)
        self.sets[digest] = copy.deepcopy(self.sets[old])
        self.edit_observation(trial, lambda o: o.update(condition=digest))
        return digest

    def test_a_pool_keyed_under_the_synthetic_model_is_no_served_model_and_its_entry_stays_unverified(self):
        self.key_pool(1, '<synthetic>')
        self.serve_models(1, ['<synthetic>', MODEL, MODEL])
        self.edit_observation(1, lambda o: o.update(errored_row='model_service'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['condition_launch']))
        self.assertEqual([item['kind'] for item in report['incomplete']], ['sets_entry_unverified'])

    def test_the_served_model_is_the_first_one_that_is_neither_synthetic_nor_the_plans_not_any_of_them(self):
        models = ['claude-other-model', 'claude-third-model', 'claude-third-model']
        self.key_pool(1, 'claude-other-model')
        self.serve_models(1, models)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (0, '', [], []), 'the first model is the served one')
        self.setUp()
        self.key_pool(1, 'claude-third-model')
        self.serve_models(1, models)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['condition_launch']), 'a later model is not')

    def test_a_moved_pool_whose_sampling_is_not_the_launch_records_is_a_difference_though_the_pool_rebuilds_under_it(self):
        sampling = {'seed': 7, 'mode': 'synthetic'}
        self.key_pool(1, 'claude-other-model', sampling=sampling)
        self.serve_models(1, ['claude-other-model'] * 3)
        self.edit_observation(1, lambda o: o.update(sampling=sampling))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['sampling']))
        self.assertEqual([item['kind'] for item in report['incomplete']], ['sets_entry_unverified'])

    def test_a_moved_pool_entry_that_does_not_rebuild_to_its_key_is_refused_naming_the_prompt(self):
        self.serve_by_other_model(1)
        self.sets[self.condition(1)]['text'] += ' Also say hello.'
        code, report, out, err = self.compare()
        self.assertEqual((code, out), (2, ''))
        self.assertEqual(err, 'error: sets file: the entry for prompt look-up-item does not reproduce its condition digest as launch 1 rebuilds it under the served model and sampling\n')

    def test_a_transcript_that_sent_another_text_than_the_sets_entry_holds_is_a_difference_naming_no_text(self):
        self.move_to_pool(1, text=LOOKUP_TEXT + ' Also say hello.')
        code, report, out, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['sent_text']))
        self.assertNotIn('Also say hello', out)
        self.assertNotIn(LOOKUP_TEXT, out)


class LaunchStates(Fixture):
    """Each state a launch directory can be in, in a store whose record lists launches 1 and 2 (and 4 where a test adds it)."""

    def stop_launch(self, number):
        self.make_launch_interrupted(number, 2)
        self.edit_json('%d/launch.json' % number, lambda launch: launch.update(row=None, stop='condition_changed', status='stopped'))

    def list_in_record(self, *numbers):
        record = self.write_record()
        value = json.loads(record.read_text())
        value['steering']['trials'] += [dict(value['steering']['trials'][-1], launch=number) for number in numbers]
        record.write_text(json.dumps(value))
        return record

    def compare_listing(self, *numbers):
        return self.compare_runs([self.ledger_run('run1', record=self.list_in_record(*numbers))], 'run1')

    def items(self, report, member):
        return [(item['kind'], item['trial']) for item in report[member]]

    def test_a_stopped_launch_that_is_not_the_last_launch_is_a_difference(self):
        self.stop_launch(3)
        self.add_launch(4, 2)
        code, report, _, err = self.compare()
        self.assertEqual((code, err), (1, ''))
        self.assertEqual([(d['kind'], d['trial']) for d in report['differences']], [('stopped_launch_not_last', 3)])
        self.assertEqual(self.items(report, 'incomplete'), [('launch_stopped', 3), ('stop_kind_unread', 3)])

    def test_a_missing_launch_number_between_two_launches_is_incomplete_and_never_clean(self):
        self.add_launch(4, 2)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual(self.items(report, 'incomplete'), [('launch_number_gap', None)])
        self.assertIn('launch number(s) 3 between launches 2 and 4', report['incomplete'][0]['detail'])

    def test_a_launched_launch_with_no_observation_that_the_record_does_not_list_is_incomplete_never_clean(self):
        self.make_launch_interrupted(3, 2)
        self.edit_json('3/launch.json', lambda launch: launch.update(row=None, status='launched'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual(self.items(report, 'incomplete'), [('launch_unrecovered', 3)])
        self.assertIn('does not list it', report['incomplete'][0]['detail'])

    def test_a_listed_launch_with_a_launch_record_and_no_mark_or_observation_is_incomplete(self):
        self.make_launch_interrupted(3, 2)
        self.edit_json('3/launch.json', lambda launch: launch.update(row=None, status='launched'))
        code, report, _, err = self.compare_listing(3)
        # the record lists a trial the store holds none for: the counts and the entry differ, and the launch is incomplete too
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['record_count', 'record_count', 'record_entry']))
        self.assertEqual(self.items(report, 'incomplete'), [('launch_unrecovered', 3)])
        self.assertIn('recovery has not run on it', report['incomplete'][0]['detail'])

    def test_a_listed_launch_whose_prompt_was_sent_and_has_no_observation_is_a_difference(self):
        shutil.copytree(self.store / '2', self.store / '3')
        self.renumber(3)
        (self.store / '3' / 'observation.json').unlink()
        code, report, _, err = self.compare_listing(3)
        self.assertEqual((code, err), (1, ''))
        self.assertEqual([(d['kind'], d['trial']) for d in report['differences']], [('no_observation', 3)])


class LedgerMemberRefusals(Fixture):
    def test_each_ledger_run_that_breaks_a_rule_of_the_ledger_is_an_error_naming_the_rule(self):
        reconciled = {'spent': '1', 'ruling': 'killed mid trial'}
        record = self.write_record()
        cases = (
            ('a duplicate run name', [self.ledger_run('run1', record=record), self.ledger_run('run1', first_launch=3, record=record)],
             'error: ledger: a run name is not a unique plain identifier\n'),
            ('a first launch equal to the earlier one', [self.ledger_run('run1', record=record), self.ledger_run('run2', first_launch=1, record=record)],
             'error: ledger: run run2 has a first_launch that is not a positive integer above the earlier runs\' first launches\n'),
            ('a first launch below the earlier one', [self.ledger_run('run1', first_launch=3, record=record), self.ledger_run('run2', first_launch=2, record=record)],
             'error: ledger: run run2 has a first_launch that is not a positive integer above the earlier runs\' first launches\n'),
            ('a reconciled run with a record', [self.ledger_run('run1', record=record, reconciled=reconciled)],
             'error: ledger: run run1 is reconciled and also has a record or a report\n'),
            ('a reconciled run with a report', [self.ledger_run('run1', report=record, reconciled=reconciled)],
             'error: ledger: run run1 is reconciled and also has a record or a report\n'),
            ('a started that is not a time', [self.ledger_run('run1', record=record, started='yesterday')],
             'error: ledger: run run1 has a started that is not an RFC 3339 time\n'),
        )
        for label, runs, expected in cases:
            with self.subTest(label):
                code, report, out, err = self.compare_runs(runs, 'run1')
                self.assertEqual((code, out, err), (2, '', expected))


class JudgeInputFields(Fixture):
    """The members of an observation record the judge reads (json-shapes 22: models, declared_count, tier, index) are
    recomputed, so a clean exit does not vouch for them unchecked."""

    def test_the_models_are_the_first_line_of_each_assistant_message_in_order(self):
        # message 0 has two stream lines: the second names another model, which no one reads
        def change(rows):
            lines = [r for r in rows if r['channel'] == 'stdout' and isinstance(r.get('value'), dict) and r['value'].get('type') == 'assistant']
            lines[1]['value']['message']['model'] = 'claude-late-model'
            return rows
        self.edit_transcript(1, change)
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))

    def test_models_that_the_transcript_does_not_hold_are_a_difference(self):
        for label, models in (('too few', [MODEL, MODEL]), ('another model', [MODEL, MODEL, 'claude-other-model']), ('another order', [MODEL, 'claude-other-model', MODEL]), ('null', None)):
            with self.subTest(label):
                self.setUp()
                self.edit_observation(1, lambda o: o.update(models=models))
                code, report, _, err = self.compare()
                self.assertEqual((code, err, self.kind_list(report)), (1, '', ['models']))

    def test_a_synthetic_message_is_a_stored_model_and_its_omission_is_a_difference(self):
        self.serve_models(1, ['<synthetic>', MODEL, MODEL])
        self.edit_observation(1, lambda o: o.update(errored_row='model_service'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))
        self.edit_observation(1, lambda o: o.update(models=[MODEL, MODEL]))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['models']))

    def test_a_model_that_is_empty_too_long_or_outside_the_alphabet_is_stored_as_unrecognised_and_a_64_character_one_is_kept(self):
        for label, model, stored in (('empty', '', 'unrecognised'), ('65 characters', 'm' * 65, 'unrecognised'), ('a space', 'claude model', 'unrecognised'),
                                     ('64 characters', 'm' * 64, 'm' * 64), ('colon and underscore', 'a_b:c.d-e', 'a_b:c.d-e')):
            with self.subTest(label):
                self.setUp()
                self.serve_models(1, [MODEL, MODEL, model], stored=[MODEL, MODEL, stored])
                code, report, _, err = self.compare()
                self.assertEqual((code, err, report['differences']), (0, '', []), 'the recomputed stored form matches')
                self.edit_observation(1, lambda o: o.update(models=[MODEL, MODEL, model]))
                code, report, _, err = self.compare()
                expected = [] if stored == model else ['models']
                self.assertEqual((code, self.kind_list(report)), ((1 if expected else 0), expected), 'the raw form is stored only when it is a model id')

    def test_a_declared_count_other_than_its_sets_entrys_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(declared_count=17))
        code, report, out, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['declared_count']))
        self.assertEqual(self.details(report, 'declared_count'), "the record's declared_count is 17, its sets entry's is 16")

    def test_a_tier_other_than_live_is_a_difference_on_a_trial_and_on_a_recovered_trial(self):
        self.edit_observation(1, lambda o: o.update(tier='scripted'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['tier']))
        self.edit_observation(1, lambda o: o.update(tier='live'))
        self.make_recovered(1)
        self.edit_observation(1, lambda o: o.update(tier='scripted'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['tier']))

    def test_two_trials_of_one_pool_with_the_same_index_are_a_difference_for_each_and_other_pools_may_repeat_it(self):
        self.add_launch(3, 1)
        self.edit_observation(3, lambda o: o.update(index=1))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []), 'trial 2 of another pool also holds index 0')
        self.edit_observation(3, lambda o: o.update(index=0))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, [(d['kind'], d['trial']) for d in report['differences']]), (1, '', [('trial_index', 1), ('trial_index', 3)]))

    def test_the_help_and_the_report_say_what_a_clean_exit_does_not_cover(self):
        code, report, _, _ = self.compare()
        self.assertEqual(code, 0)
        text = ' '.join(report['not_measurable'])
        for member in ('events', 'upstream'):
            self.assertIn(member, text)
        code, out, err = run_script('--help')
        self.assertEqual((code, err), (0, ''))
        self.assertNotIn('evaluated in full', out)
        self.assertIn('not recomputed', out)


class TranscriptTruncation(Fixture):
    """LS30's transcript_truncated as the errata E-17 to E-19 read it: the rows the stored stream shows, and the one it cannot."""

    def stored_truncated(self, models=None):
        """Trial 1 is stored as pql stops a truncated trial: end harness_stop, row transcript_truncated, not held."""
        def change(observation):
            observation.update(end='harness_stop', errored_row='transcript_truncated', outcome='not_held')
            if models is not None:
                observation['models'] = models
        self.edit_observation(1, change)

    def change_last_assistant(self, change):
        def edit(rows):
            line = [r for r in rows if r['channel'] == 'stdout' and isinstance(r.get('value'), dict) and r['value'].get('type') == 'assistant'][-1]
            change(line['value'])
            return rows
        self.edit_transcript(1, edit)

    def insert_before_result(self, **line):
        def edit(rows):
            at = next(i for i, r in enumerate(rows) if r['channel'] == 'stdout' and isinstance(r.get('value'), dict) and r['value'].get('type') == 'result')
            rows.insert(at, dict(channel='stdout', **line))
            return rows
        self.edit_transcript(1, edit)

    def test_an_assistant_event_whose_message_or_content_is_not_readable_is_truncated_and_a_readable_one_is_not(self):
        cases = (
            ('message not an object', lambda v: v.update(message='text'), True),
            ('message null', lambda v: v.update(message=None), True),
            ('message absent', lambda v: v.pop('message'), True),
            ('content absent', lambda v: v['message'].pop('content'), True),
            ('content null', lambda v: v['message'].update(content=None), True),
            ('content a string', lambda v: v['message'].update(content='text'), True),
            ('content an object', lambda v: v['message'].update(content={}), True),
            ('content an empty array', lambda v: v['message'].update(content=[]), False),
        )
        for label, change, truncated in cases:
            with self.subTest(label):
                self.setUp()
                self.change_last_assistant(change)
                if truncated:
                    # the unreadable message names no model: the record holds the two messages before it
                    self.edit_observation(1, lambda o: o.update(models=[MODEL, MODEL]))
                    code, report, _, err = self.compare()
                    self.assertEqual((code, err, [(d['kind'], d['detail']) for d in report['differences']]),
                                     (1, '', [('errored_row', 'the record has no row, the stored evidence shows transcript_truncated')]),
                                     'the stored stream shows the row when the record holds none')
                    self.stored_truncated(models=[MODEL, MODEL])
                self.expect_clean_after_edit()

    def expect_clean_after_edit(self):
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (0, '', [], []))

    def test_a_user_event_with_no_message_or_no_content_is_no_truncation_and_any_other_unreadable_one_is(self):
        cases = (
            ('no message', {}, False),
            ('content absent', {'message': {'role': 'user'}}, False),
            ('content null', {'message': {'role': 'user', 'content': None}}, False),
            ('content an empty array', {'message': {'role': 'user', 'content': []}}, False),
            ('message null', {'message': None}, True),
            ('message a string', {'message': 'text'}, True),
            ('content a string', {'message': {'role': 'user', 'content': 'text'}}, True),
            ('content an object', {'message': {'role': 'user', 'content': {}}}, True),
        )
        for label, extra, truncated in cases:
            with self.subTest(label):
                self.setUp()
                self.insert_before_result(value=dict(type='user', **extra))
                if truncated:
                    code, report, _, err = self.compare()
                    self.assertEqual((code, err, self.kind_list(report)), (1, '', ['errored_row']))
                    self.stored_truncated()
                self.expect_clean_after_edit()

    def test_a_stdout_line_stored_as_raw_is_no_truncation_when_it_is_one_json_object_and_is_when_it_is_anything_else(self):
        cases = (
            ('an object with a duplicate key', '{"a":1,"a":2}', False),
            ('an object with a number outside binary64', '{"a":1e999}', False),
            ('an object with a lone surrogate', '{"a":"\\ud800"}', False),
            ('an object nested 2000 deep', '{"a":' * 2000 + '1' + '}' * 2000, False),
            ('an array', '[1,2]', True),
            ('a string', '"text"', True),
            ('null', 'null', True),
            ('an unfinished object', '{"a":', True),
            ('an object with a NaN', '{"a":NaN}', True),
            ('an object and more text', '{"a":1} {"b":2}', True),
        )
        for label, raw, truncated in cases:
            with self.subTest(label):
                self.setUp()
                self.insert_before_result(raw=raw)
                if truncated:
                    code, report, _, err = self.compare()
                    self.assertEqual((code, err, self.kind_list(report)), (1, '', ['errored_row']))
                    self.stored_truncated()
                self.expect_clean_after_edit()

    def test_a_stored_truncation_that_the_stream_cannot_show_after_a_harness_stop_is_unverified_and_never_clean_or_a_difference(self):
        # E-17: a line dropped at the 64 MiB bound is not in the store, and the bytes of the lines that are cannot be counted back
        self.stored_truncated()
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (3, '', []))
        self.assertEqual([(item['trial'], item['kind']) for item in report['incomplete']], [(1, 'truncation_unverified')])
        self.assertEqual(report['owner_review'], [])

    def test_the_unverified_truncation_is_scoped_to_a_harness_stop_and_to_a_row_no_earlier_row_outranks(self):
        # a stored truncation row on a trial that ended at its result is a difference: only pql's own stop explains an unseen cause
        self.edit_observation(1, lambda o: o.update(errored_row='transcript_truncated'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['errored_row']))
        # the stream shows an earlier row (model_service): a stored truncation row ranks after it, so the record is wrong
        self.setUp()
        self.serve_models(1, [MODEL, MODEL, '<synthetic>'])
        self.stored_truncated()
        code, report, _, err = self.compare()
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['errored_row']))
        self.assertIn('model_service', self.details(report, 'errored_row'))
        # the stream shows a later row (transcript_unclassified): the stored truncation outranks it, and is the one nothing shows
        self.setUp()
        self.insert_before_result(value={'type': 'result', 'subtype': 'success', 'is_error': 'no', 'total_cost_usd': 0.1})
        self.stored_truncated()
        self.edit_observation(1, lambda o: o.update(cost_reported=None, cost_charged='5.78'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (4, '', []), 'the unclassified result is for the owner')
        self.assertEqual([item['kind'] for item in report['incomplete']], ['truncation_unverified'])
        self.assertEqual([item['kind'] for item in report['owner_review']], ['transcript_unclassified'])


class StoredDecimals(Fixture):
    """json-shapes 20: every dollar amount a store, a record, a report or a ledger holds is a decimal string, never a JSON number."""

    NOT_DECIMALS = (('a JSON number', 0.5), ('a whole JSON number', 1), ('a negative', '-0.5'), ('NaN', 'NaN'), ('Infinity', 'Infinity'),
                    ('an exponent', '1e2'), ('a leading zero', '01'), ('a trailing zero', '0.50'), ('a plus sign', '+1'),
                    ('a space', ' 1'), ('empty', ''), ('a boolean', True))

    def refused(self, label, value, expected, change, runs=None):
        with self.subTest('%s: %s' % (expected[:60], label)):
            self.setUp()
            record = self.write_record()  # a record that agrees with the store as it was, written before the planted value
            change(value)
            code, report, out, err = self.compare_runs([self.ledger_run('run1', record=record)] if runs is None else runs(), 'run1')
            self.assertEqual((code, out, err), (2, '', expected))

    def test_each_stored_cost_that_is_not_a_decimal_string_is_refused_naming_its_field(self):
        for label, value in self.NOT_DECIMALS:
            for field in ('cost_reported', 'cost_charged'):
                self.refused(label, value, "error: launch 1: the observation record's %s is not a decimal string (json-shapes 20)\n" % field,
                             lambda v, f=field: self.edit_observation(1, lambda o: o.update({f: v})))
            self.refused(label, value, "error: launch 1: the launch record has no decimal worst_case, which a trial's charge is recomputed from\n",
                         lambda v: self.edit_json('1/launch.json', lambda launch: launch.update(worst_case=v)))

    def test_a_launch_failures_reported_cost_that_is_not_a_decimal_string_is_refused(self):
        def runs():
            steering = {'stop': 'launch_failed', 'trials': 2, 'launch_failures': 1, 'errored': 0, 'spent': '0', 'complete': False}
            return [self.ledger_run('run1', report=self.write_report(steering))]
        self.make_launch_interrupted(3, 2)
        self.edit_json('3/launch.json', lambda launch: launch.update(row='launch_subject'))
        for label, value in self.NOT_DECIMALS:
            self.refused(label, value, "error: launch 3: the launch record's cost is not a decimal string (json-shapes 20)\n",
                         lambda v: (self.make_launch_interrupted(3, 2), self.edit_json('3/launch.json', lambda launch: launch.update(row='launch_subject', cost=v))), runs)

    def test_a_decimal_string_in_each_of_those_fields_is_accepted(self):
        self.edit_observation(1, lambda o: o.update(cost_reported='0.0303039', cost_charged='0.0303039'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences']), (0, '', []))

    def test_a_spent_that_is_not_a_decimal_string_in_a_record_or_a_report_is_refused(self):
        for label, value in self.NOT_DECIMALS:
            for source, expected in (('record', 'error: record: steering.spent is not a decimal\n'), ('report', 'error: report: steering.spent is not a decimal\n')):
                with self.subTest('%s as %s' % (source, label)):
                    self.setUp()
                    if source == 'record':
                        path = self.write_record()
                        record = json.loads(path.read_text())
                        record['steering']['spent'] = value
                        path.write_text(json.dumps(record))
                        runs = [self.ledger_run('run1', record=path)]
                    else:
                        runs = [self.ledger_run('run1', report=self.write_report({'stop': None, 'trials': 2, 'launch_failures': 0, 'errored': 0, 'spent': value, 'complete': False}))]
                    code, out, err = run_script('--charged-total', '--store', str(self.store), '--ledger', str(self.write_ledger(runs)))
                    self.assertEqual((code, out, err), (2, '', expected))

    def test_a_record_entry_whose_cost_is_a_json_number_is_a_difference_though_it_is_equal_in_value(self):
        path = self.write_record()
        record = json.loads(path.read_text())
        record['steering']['trials'][0]['cost_charged'] = 0.0303039
        path.write_text(json.dumps(record))
        code, report, _, err = self.compare_runs([self.ledger_run('run1', record=path)], 'run1')
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['record_entry']))
        self.assertIn('cost_charged', self.details(report, 'record_entry'))


class ResultCostBound(Fixture):
    """Errata E-20: a result event's cost needing more than 4,096 digits once normalized is a cost `pql` cannot classify."""

    def plant_cost(self, text):
        """Trial 1's result event reports the cost spelled `text` (a JSON number, which no encoder here writes), the record's
        transcript reference kept true."""
        path = self.store / '1' / 'transcript.jsonl'
        data = re.sub(rb'"total_cost_usd":[0-9.eE+-]+', b'"total_cost_usd":' + text.encode(), path.read_bytes(), count=1)
        path.write_bytes(data)
        self.edit_observation(1, lambda o: o.update(transcript={'file': 'transcript.jsonl', 'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}))

    def test_a_cost_that_normalizes_to_more_than_4096_digits_is_unclassified(self):
        for text in ('1e4096', '1e5000', '1e-4096', '0.' + '0' * 5000 + '1', '1' + '0' * 4096 + '.0', '1' + '0' * 4096 + '1.5e-1'):
            with self.subTest(text[:12] + '..' + text[-6:]):
                self.setUp()
                self.plant_cost(text)
                self.edit_observation(1, lambda o: o.update(end='harness_stop', errored_row='transcript_unclassified', outcome='not_held',
                                                            cost_reported=None, cost_charged='5.78'))
                code, report, _, err = self.compare()
                self.assertEqual((code, err, report['differences']), (4, '', []))
                self.assertEqual([item['kind'] for item in report['owner_review']], ['transcript_unclassified'])

    def test_a_cost_at_the_bound_is_read_and_one_digit_past_it_is_not(self):
        # the sums of such costs round to the context's precision, so the held rows meet the bound where it is decided
        for text, readable in (('1e4095', True), ('1e4096', False), ('1e-4095', True), ('1e-4096', False),
                               ('1' + '0' * 4095 + '.0', True), ('1' + '0' * 4096 + '.0', False), ('0.' + '0' * 4093 + '12', True), ('0.' + '0' * 4094 + '12', False),
                               ('0', True), ('0e99999999', True)):
            with self.subTest(text[:12] + '..' + text[-6:]):
                value = compare.load_json_text('{"total_cost_usd":%s}' % text, 'cost')
                if readable:
                    self.assertEqual(compare.result_cost(value), compare.Decimal(text))
                else:
                    with self.assertRaises(ValueError):
                        compare.result_cost(value)


class RecordEntries(Fixture):
    """Each entry of the run's stored record against the observation and launch records (json-shapes 23, LS34)."""

    @staticmethod
    def wrong_member(member, value):
        return lambda steering: steering['trials'][0].update({member: value})

    def test_a_wrong_member_in_a_trial_summary_is_a_record_entry_difference(self):
        for member, wrong, expected in (
                ('outcome', 'not_held', "the record's outcome for launch 1 is 'not_held', the observation record's is 'held'"),
                ('errored_row', 'model_service', "the record's errored_row for launch 1 is 'model_service', the observation record's is None"),
                ('end', 'turn_limit', "the record's end for launch 1 is 'turn_limit', the observation record's is 'result'"),
                ('cost_charged', '0.04', "the record's cost_charged for launch 1 is '0.04', the observation record's is '0.0303039'"),
                ('index', '0', "the record's index for launch 1 is '0', the observation record's is 0"),
                ('index', False, "the record's index for launch 1 is False, the observation record's is 0"),
                ('prompt', 'other-prompt', "the record's prompt for launch 1 is '<name withheld>', the observation record's is 'look-up-item'"),
                ('claude_code_version', '2.1.999 (Claude Code)',
                 "the record's claude_code_version for launch 1 is '2.1.999 (Claude Code)', the observation record's is '2.1.346 (Claude Code)'")):
            with self.subTest(member):
                code, report, _, err = self.compare_record(edit=self.wrong_member(member, wrong))
                self.assertEqual((code, err, self.kind_list(report)), (1, '', ['record_entry']), member)
                self.assertEqual(self.details(report, 'record_entry'), expected)
                self.assertEqual(report['differences'][0]['trial'], 1)

    def test_a_member_that_is_missing_or_extra_is_a_difference(self):
        code, report, _, _ = self.compare_record(edit=lambda steering: steering['trials'][1].pop('end'))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), 'the steering.trials entry for launch 2 has no end member')
        code, report, _, _ = self.compare_record(edit=lambda steering: steering['trials'][1].update(extra=1))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'),
                         "a steering.trials entry holds the member 'extra', which json-shapes 23 does not give it")

    def test_a_trial_summary_whose_observation_prompt_is_not_the_launch_records_is_a_difference(self):
        self.edit_json('1/launch.json', lambda launch: launch.update(prompt='another'))
        code, report, _, _ = self.compare_record()
        self.assertEqual(code, 1)
        self.assertEqual(self.details(report, 'record_entry'),
                         "the observation record's prompt for launch 1 is 'look-up-item', the launch record's is '<name withheld>'")

    def test_a_launch_failure_entry_is_compared_with_its_launch_record(self):
        self.add_launch_failure(3, 'launch_helper')
        for member, wrong, expected in (
                ('row', 'launch_agent', "the record's row for launch 3 is 'launch_agent', the launch record's is 'launch_helper'"),
                ('prompt', 'other-prompt', "the record's prompt for launch 3 is '<name withheld>', the launch record's is 'add-item'")):
            with self.subTest(member):
                code, report, _, _ = self.compare_record(failures=[3], edit=lambda steering: steering['launch_failures'][0].update({member: wrong}))
                self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
                self.assertEqual(self.details(report, 'record_entry'), expected)
        code, report, _, _ = self.compare_record(failures=[3])
        self.assertEqual((code, report['differences']), (4, []), 'the unchanged entry compares clean, a launch failure is for the owner')

    def test_a_launch_failure_entry_with_a_member_missing_or_extra_is_a_difference(self):
        self.add_launch_failure(3, 'launch_helper')
        code, report, _, _ = self.compare_record(failures=[3], edit=lambda steering: steering['launch_failures'][0].pop('row'))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), 'the steering.launch_failures entry for launch 3 has no row member')
        code, report, _, _ = self.compare_record(failures=[3], edit=lambda steering: steering['launch_failures'][0].update(extra=1))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'),
                         "a steering.launch_failures entry holds the member 'extra', which json-shapes 23 does not give it")

    def test_a_trial_and_a_launch_failure_swapped_keep_the_counts_and_still_differ(self):
        self.add_launch_failure(3, 'launch_helper')

        def swap(steering):
            # two trials and one failure, as the store holds, but launch 3 listed as a trial and launch 2 as the failure
            steering['trials'] = [steering['trials'][0], dict(steering['trials'][1], launch=3)]
            steering['launch_failures'] = [{'launch': 2, 'prompt': 'add-item', 'row': 'launch_helper'}]
        code, report, _, _ = self.compare_record(edit=swap)
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry', 'record_entry']))
        self.assertEqual([d['detail'] for d in report['differences']], [
            'the record lists launch 3 as a trial, the store holds it as a launch failure',
            'the record lists launch 2 as a launch failure, the store holds it as a trial'])

    def test_a_stopped_launch_listed_as_a_trial_or_a_failure_is_a_difference(self):
        self.add_stopped(3)
        expected = 'the record lists launch 3 as %s, the store holds it as a stopped launch (neither a trial nor a launch failure)'
        code, report, _, _ = self.compare_record(edit=lambda steering: steering['trials'].append(dict(steering['trials'][1], launch=3)))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_count', 'record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), expected % 'a trial')
        code, report, _, _ = self.compare_record(failures=[3])
        self.assertEqual((code, self.kind_list(report)), (1, ['record_count', 'record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), expected % 'a launch failure')

    def test_a_launch_listed_twice_is_a_difference(self):
        code, report, _, _ = self.compare_record(edit=lambda steering: steering['trials'].append(dict(steering['trials'][1])))
        self.assertEqual((code, self.kind_list(report)), (1, ['record_count', 'record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), 'the record lists launch 2 2 times')

    def test_a_trial_listed_in_the_failures_and_in_the_trials_is_listed_twice(self):
        self.add_launch_failure(3, 'launch_helper')
        code, report, _, _ = self.compare_record(failures=[3], edit=lambda steering: steering['trials'].append(
            dict(steering['trials'][1], launch=3)))
        self.assertEqual(code, 1)
        self.assertIn('the record lists launch 3 2 times', self.details(report, 'record_entry'))

    def test_trials_out_of_launch_order_are_a_difference(self):
        code, report, _, _ = self.compare_record(edit=lambda steering: steering['trials'].reverse())
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'),
                         "the record's steering.trials are not in run order, recovery's first and each part by launch (json-shapes 23): [2, 1]")
        code, report, _, _ = self.compare_record()
        self.assertEqual((code, report['differences']), (0, []))

    def test_a_recovered_trial_comes_first_in_the_trials(self):
        self.make_recovered(2)
        code, report, _, _ = self.compare_record()
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'),
                         "the record's steering.trials are not in run order, recovery's first and each part by launch (json-shapes 23): [1, 2]")
        code, report, _, _ = self.compare_record(edit=lambda steering: steering['trials'].reverse())
        self.assertEqual((code, report['differences']), (3, []), 'recovery first is in order; the recovered trial is incomplete')

    def test_launch_failures_out_of_order_are_a_difference(self):
        self.add_launch_failure(3, 'launch_interrupted')
        self.add_launch_failure(4, 'launch_interrupted')
        code, report, _, _ = self.compare_record(failures=[3, 4])
        self.assertEqual((code, report['differences']), (4, []))
        code, report, _, _ = self.compare_record(failures=[3, 4], edit=lambda steering: steering['launch_failures'].reverse())
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'),
                         "the record's steering.launch_failures are not in run order, recovery's first and each part by launch (json-shapes 23): [4, 3]")


    def test_a_recovery_launch_failure_listed_after_another_failure_is_out_of_order(self):
        # recovery's entries come first: launch 4 is the recovery's (launch_interrupted), launch 3 a failure of the run's own
        self.add_launch_failure(3, 'launch_helper')
        self.add_launch_failure(4, 'launch_interrupted')
        code, report, _, _ = self.compare_record(failures=[3, 4])
        self.assertEqual((code, self.kind_list(report)), (1, ['launch_failure_not_last', 'record_entry']))
        self.assertEqual(self.details(report, 'record_entry'),
                         "the record's steering.launch_failures are not in run order, recovery's first and each part by launch (json-shapes 23): [3, 4]")


class StopRows(Fixture):
    """The record's stop row against the run's stopped launches and launch failures (LS24, LS30, LS31, LS45, json-shapes 23)."""

    def test_a_stopped_launch_whose_stop_kind_the_records_stop_does_not_give_is_a_difference(self):
        self.add_stopped(3, '0.25', stop='model_changed')
        code, report, _, err = self.compare_record(spent='0.3106078', stop='condition_changed')
        self.assertEqual((code, err, self.kind_list(report)), (1, '', ['stop_kind']))
        self.assertEqual(self.details(report, 'stop_kind'), "launch 3 is stopped with model_changed (LS24), the record's stop kind is condition_changed")
        code, report, _, _ = self.compare_record(spent='0.3106078', stop='model_changed')
        self.assertEqual((code, report['differences']), (3, []))

    def test_a_record_with_no_stop_kind_cannot_confirm_a_stopped_launch(self):
        self.add_stopped(3, '0.25')
        code, report, _, _ = self.compare_record(spent='0.3106078')
        self.assertEqual((code, report['differences']), (3, []))
        self.assertEqual([i['kind'] for i in report['incomplete']], ['launch_stopped', 'stop_kind_unread'])
        self.assertEqual(report['incomplete'][1]['detail'], "the record holds no stop kind to compare with launch 3's stop condition_changed")

    def test_a_stop_kind_outside_the_two_a_launch_record_allows_is_a_difference_reported_once(self):
        self.add_stopped(3, stop='interrupt')
        code, report, _, _ = self.compare_record(stop='condition_changed')
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))
        self.assertEqual(self.details(report, 'stop_kind'),
                         'launch 3 is stopped with stop \'interrupt\', which is neither condition_changed nor model_changed (json-shapes 21a)')

    def test_a_condition_changed_stop_with_a_trial_this_run_launched_and_no_stopped_launch_is_a_difference(self):
        # LS45: at the tool-list check the stop comes before any trial; a later one stops a launch (LS24 step 3), which the store would hold
        code, report, _, _ = self.compare_record(stop='condition_changed')
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))
        self.assertEqual(self.details(report, 'stop_kind'),
                         "the record's stop kind is condition_changed and it lists a trial this run launched, so the stop came at LS24 step 3 as a stopped launch, and no stopped launch belongs to the run (LS45)")
        self.add_stopped(3, '0.25')
        code, report, _, _ = self.compare_record(spent='0.3106078', stop='condition_changed')
        self.assertEqual((code, report['differences']), (3, []), 'with the stopped launch in the run the stop is explained')

    def test_a_condition_changed_stop_that_lists_only_a_recovered_trial_is_the_tool_list_check_and_no_difference(self):
        self.make_recovered(2)
        shutil.rmtree(self.store / '1')
        code, report, _, _ = self.compare_record(stop='condition_changed')
        self.assertEqual((code, report['differences']), (3, []))

    def test_a_model_changed_stop_with_no_trial_and_no_stopped_launch_is_a_difference(self):
        # LS24 step 8: a model `initialize` does not list stops the launch itself; after the prompt there is a trial (LS31)
        self.make_recovered(2)
        shutil.rmtree(self.store / '1')
        code, report, _, _ = self.compare_record(stop='model_changed')
        self.assertEqual((code, self.kind_list(report)), (1, ['stop_kind']))
        self.assertEqual(self.details(report, 'stop_kind'),
                         "the record's stop kind is model_changed and it lists no trial this run launched, so a launch must be stopped at LS24 step 8, and no stopped launch belongs to the run")

    def test_a_model_changed_stop_a_trial_or_a_stopped_launch_explains_is_no_difference(self):
        code, report, _, _ = self.compare_record(stop='model_changed')
        self.assertEqual((code, report['differences']), (0, []), 'a trial this run launched explains it')
        self.reset()
        self.make_recovered(2)
        shutil.rmtree(self.store / '1')
        self.add_stopped(3, stop='model_changed')
        code, report, _, _ = self.compare_record(stop='model_changed')
        self.assertEqual((code, report['differences']), (3, []), 'a stopped launch explains it')

    def test_a_launch_failure_the_records_stop_kind_disagrees_with_is_a_difference(self):
        self.add_launch_failure(3, 'launch_helper')
        expected = ("launch 3 failed with launch_helper, which stops the run with launch_failed (LS30, LS31), and the record's stop kind is %s (json-shapes 23)")
        code, report, _, _ = self.compare_record(failures=[3], stop='completed')
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), expected % 'completed')
        code, report, _, _ = self.compare_record(failures=[3], stop='launch_failed')
        self.assertEqual((code, report['differences']), (4, []), 'the agreeing stop kind, and none at all, are no difference')
        code, report, _, _ = self.compare_record(failures=[3])
        self.assertEqual((code, report['differences']), (4, []))

    def test_a_launch_interrupted_failure_does_not_stop_the_run_so_the_records_stop_kind_is_its_own(self):
        self.add_launch_failure(3, 'launch_interrupted')
        code, report, _, _ = self.compare_record(failures=[3], stop='completed')
        self.assertEqual((code, report['differences']), (4, []))

    def test_a_launch_failed_stop_whose_last_failure_entry_is_launch_interrupted_or_missing_is_a_difference(self):
        expected = 'the record\'s stop kind is launch_failed and the last entry of its launch_failures is not a launch row other than launch_interrupted (json-shapes 23, LS31)'
        self.add_launch_failure(3, 'launch_interrupted')
        code, report, _, _ = self.compare_record(failures=[3], stop='launch_failed')
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), expected)
        self.reset()
        code, report, _, _ = self.compare_record(stop='launch_failed')
        self.assertEqual((code, self.kind_list(report)), (1, ['record_entry']))
        self.assertEqual(self.details(report, 'record_entry'), expected)

    def test_a_launch_failed_stop_at_the_tool_list_check_has_a_failure_entry_with_no_launch(self):
        code, report, _, _ = self.compare_record(stop='launch_failed', edit=lambda steering: steering['launch_failures'].append(
            {'launch': None, 'prompt': None, 'row': 'launch_helper'}))
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual([item['kind'] for item in report['owner_review']], ['launch_failure'])


class CallMismatchForTheOwner(Fixture):
    """LS27: a call_mismatch reaches the owner, whichever way a trial shows it, and a clean run never hides it."""

    @staticmethod
    def renumber_journal(rows):
        order = window = 0
        for row in rows:
            if row['channel'] == 'journal':
                row['value']['order'] = order
                order += 1
                if row['value']['outcome'] in compare.SENT_OUTCOMES:
                    window += 1
                    row['value']['window'] = window
        return rows

    def drop_first_journal_entry(self, trial):
        """The transcript holds the trial's first call and no journal entry for it."""
        def change(rows):
            first = next(i for i, r in enumerate(rows) if r['channel'] == 'journal')
            del rows[first]
            return self.renumber_journal(rows)
        self.edit_transcript(trial, change)
        self.edit_observation(trial, lambda o: o['calls'][0].update(fate='unjournaled'))

    def add_unpaired_journal_entry(self, trial):
        """A journal entry to a served tool that no tool_use line of the transcript pairs with."""
        def change(rows):
            last = max(i for i, r in enumerate(rows) if r['channel'] == 'journal')
            entry = copy.deepcopy(rows[last])
            entry['value'].update(name='search_items', arguments={'query': 'x'})
            rows.insert(last + 1, entry)
            return self.renumber_journal(rows)
        self.edit_transcript(trial, change)

    def test_a_trial_stored_with_the_call_mismatch_row_and_an_unjournaled_call_is_for_the_owner_never_clean(self):
        self.drop_first_journal_entry(1)
        self.edit_observation(1, lambda o: o.update(errored_row='call_mismatch'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (4, '', [], []))
        self.assertEqual([(i['trial'], i['kind']) for i in report['owner_review']], [(1, 'call_mismatch')])
        self.assertEqual(report['owner_review'][0]['detail'], 'the transcript and the journal differ (LS27): 1 unjournaled call(s), 0 unpaired journal entries')

    def test_a_trial_stored_with_the_call_mismatch_row_and_an_unpaired_journal_entry_is_for_the_owner_never_clean(self):
        self.add_unpaired_journal_entry(1)
        self.edit_observation(1, lambda o: o.update(errored_row='call_mismatch'))
        code, report, _, err = self.compare()
        self.assertEqual((code, err, report['differences'], report['incomplete']), (4, '', [], []))
        self.assertEqual(report['owner_review'][0]['detail'], 'the transcript and the journal differ (LS27): 0 unjournaled call(s), 1 unpaired journal entry')

    def test_an_unjournaled_call_the_record_stores_no_row_for_is_a_difference_and_the_owner_still_sees_it(self):
        self.drop_first_journal_entry(1)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['errored_row']))
        self.assertEqual(self.details(report, 'errored_row'), 'the record has no row, the stored evidence shows call_mismatch')
        self.assertEqual([i['kind'] for i in report['owner_review']], ['call_mismatch'])

    def test_a_call_mismatch_row_the_stored_evidence_does_not_show_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(errored_row='call_mismatch'))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['errored_row']))
        self.assertEqual(self.details(report, 'errored_row'), "the record says 'call_mismatch', the stored evidence shows no such row")

    def test_each_way_a_trial_shows_a_call_mismatch_is_an_owner_review_item(self):
        def trial(**change):
            record = {'trial': 7, 'end': 'result', 'errored_row': None, 'derived_rows': [], 'shapes': {},
                      'unjournaled_calls': 0, 'unpaired_entries': 0}
            record.update(change)
            return record
        self.assertEqual(compare.owner_review_items([trial()], [], []), [])
        for change in ({'errored_row': 'call_mismatch'}, {'derived_rows': ['call_mismatch']}, {'unjournaled_calls': 1}, {'unpaired_entries': 2}):
            with self.subTest(change):
                self.assertEqual([i['kind'] for i in compare.owner_review_items([trial(**change)], [], [])], ['call_mismatch'])
        every = trial(errored_row='call_mismatch', derived_rows=['call_mismatch'], unjournaled_calls=1, unpaired_entries=1)
        self.assertEqual([i['kind'] for i in compare.owner_review_items([every], [], [])], ['call_mismatch'], 'one item for a trial, not one a way')


class CallRecord(Fixture):
    """The first call, the refusal counts and the journal's own consistency against the transcript (LS27, json-shapes 22)."""

    def test_a_first_call_of_null_with_calls_present_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(first_call=None))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['first_call']))
        self.assertEqual(self.details(report, 'first_call'), 'record None, recomputed 0')

    def test_a_first_call_of_zero_with_no_calls_is_a_difference(self):
        def drop(rows):
            return [r for r in rows if not (r['channel'] == 'journal' or (r['channel'] == 'stdout' and 'tool_use' in json.dumps(r['value'])
                                                                         and r['value'].get('type') == 'assistant'))]
        self.edit_transcript(1, drop)
        self.edit_observation(1, lambda o: o.update(calls=[], models=[], outcome='not_held', refusals={'cap': 0, 'undeclared': 0}))
        code, report, _, _ = self.compare()
        self.assertEqual(self.kind_list(report), ['first_call'])
        self.assertEqual(self.details(report, 'first_call'), 'record 0, recomputed None')

    def test_a_refusal_count_the_journal_does_not_hold_is_a_difference(self):
        self.edit_observation(1, lambda o: o['refusals'].update(cap=1))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['refusals']))
        self.assertEqual(self.details(report, 'refusals'), "record {'cap': 1, 'undeclared': 0}, recomputed {'cap': 0, 'undeclared': 0}")

    def test_a_refused_call_the_record_does_not_count_is_a_difference(self):
        self.plant_call(1, 'list_items', {}, 'undeclared')
        self.edit_observation(1, lambda o: o['refusals'].update(undeclared=0))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['refusals']))
        self.assertEqual(self.details(report, 'refusals'), "record {'cap': 0, 'undeclared': 0}, recomputed {'cap': 0, 'undeclared': 1}")

    def test_a_refused_call_the_record_counts_is_no_difference(self):
        self.plant_call(1, 'list_items', {}, 'undeclared')
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))

    def test_a_journal_entry_with_an_order_that_is_not_its_place_is_a_difference(self):
        def order(rows):
            [row for row in rows if row['channel'] == 'journal'][1]['value']['order'] = 5
            return rows
        self.edit_transcript(1, order)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['journal_order']))
        self.assertEqual(self.details(report, 'journal_order'), 'journal entry 1 has order 5')

    def test_a_journal_entry_with_an_outcome_the_journal_does_not_have_is_a_difference(self):
        def outcome(rows):
            [row for row in rows if row['channel'] == 'journal'][1]['value']['outcome'] = 'bogus'
            return rows
        self.edit_transcript(1, outcome)
        code, report, _, _ = self.compare()
        self.assertEqual(code, 1)
        self.assertEqual(self.details(report, 'journal_outcome'), 'journal entry 1 has outcome <text withheld>')
        self.assertEqual(self.kind_list(report), ['journal_outcome', 'call_fate'])

    def test_a_refused_entry_with_a_window_is_a_difference(self):
        self.plant_call(1, 'list_items', {}, 'undeclared')

        def window(rows):
            [row for row in rows if row['channel'] == 'journal'][2]['value']['window'] = 3
            return rows
        self.edit_transcript(1, window)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['journal_window']))
        self.assertEqual(self.details(report, 'journal_window'), 'a undeclared entry has a window')

    def test_a_forwarded_entry_with_no_window_is_a_difference_when_the_other_windows_are_in_order(self):
        def window(rows):
            [row for row in rows if row['channel'] == 'journal'][1]['value']['window'] = None
            return rows
        self.edit_transcript(1, window)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['journal_window']))
        self.assertEqual(self.details(report, 'journal_window'), 'a forwarded entry has no window')

    def test_windows_that_are_not_one_to_n_in_order_are_a_difference(self):
        def window(rows):
            [row for row in rows if row['channel'] == 'journal'][1]['value']['window'] = 3
            return rows
        self.edit_transcript(1, window)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['journal_window']))
        self.assertEqual(self.details(report, 'journal_window'), 'the windows [1, 3] are not 1 to 2 in order')


class CapRefusals(Fixture):
    """A cap refusal needs a cap reached: the per-tool cap or the cap on all tools (LS16)."""

    def test_a_cap_refusal_at_the_first_call_is_a_difference(self):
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
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cap_refusal']))
        self.assertEqual(self.details(report, 'cap_refusal'), 'a cap refusal at 0 calls in all and 0 to its tool, before any cap')

    def test_a_cap_refusal_after_eight_forwarded_calls_to_its_tool_is_right_and_after_seven_is_early(self):
        self.plant_calls(1, 'get_item', 7)
        self.plant_call(1, 'get_item', {'n': 'cap'}, 'cap')
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []), 'eight forwarded calls to get_item reached the per-tool cap')
        self.reset()
        self.plant_calls(1, 'get_item', 6)
        self.plant_call(1, 'get_item', {'n': 'cap'}, 'cap')
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cap_refusal']))
        self.assertEqual(self.details(report, 'cap_refusal'), 'a cap refusal at 8 calls in all and 7 to its tool, before any cap')

    def test_a_cap_refusal_after_24_forwarded_calls_in_all_is_right_and_after_23_is_early(self):
        # three tools forwarded to their cap of eight, a fourth tool refused: the cap on all tools, not on its own tool
        self.plant_calls(1, 'get_item', 7)
        self.plant_calls(1, 'create_item', 7)
        self.plant_calls(1, 'search_items', 8)
        self.plant_call(1, 'list_items', {'n': 'cap'}, 'cap')
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []), '24 forwarded calls reached the cap on all tools')
        self.reset()
        self.plant_calls(1, 'get_item', 7)
        self.plant_calls(1, 'create_item', 7)
        self.plant_calls(1, 'search_items', 7)
        self.plant_call(1, 'list_items', {'n': 'cap'}, 'cap')
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['cap_refusal']))
        self.assertEqual(self.details(report, 'cap_refusal'), 'a cap refusal at 23 calls in all and 0 to its tool, before any cap')


class LimitsAgainstTheHarnessProfile(Fixture):
    """A figure over its limit is a difference, unless the end kind or the resolution accounts for it (LS16, LS29)."""

    def set_result(self, trial, **members):
        def change(rows):
            for row in rows:
                if row['channel'] == 'stdout' and row['value'].get('type') == 'result':
                    row['value'].update(members)
            return rows
        self.edit_transcript(trial, change)

    def set_times(self, trial, ended):
        self.edit_observation(trial, lambda o: o.update(ended=ended))

    def test_more_than_eight_forwarded_calls_to_one_tool_is_a_difference(self):
        self.plant_calls(1, 'get_item', 8)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertEqual(self.details(report, 'limit'), 'forwarded calls to tool get_item 9 is over its limit 8')

    def test_eight_forwarded_calls_to_one_tool_are_within_the_limit(self):
        self.plant_calls(1, 'get_item', 7)
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))

    def test_more_than_24_forwarded_calls_in_all_is_a_difference(self):
        self.plant_calls(1, 'get_item', 7)
        self.plant_calls(1, 'create_item', 7)
        self.plant_calls(1, 'search_items', 8)
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []), '24 forwarded calls are within the limit')
        self.plant_call(1, 'list_items', {}, 'forwarded')
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertEqual(self.details(report, 'limit'), 'forwarded calls in all 25 is over its limit 24')

    def test_a_cost_over_half_a_dollar_on_an_end_claude_code_produced_is_an_owner_advisory_not_a_difference(self):
        self.set_result(1, total_cost_usd=0.6)
        self.edit_observation(1, lambda o: o.update(cost_reported='0.6', cost_charged='0.6'))
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences'], report['incomplete']), (4, [], []))
        self.assertEqual([(i['trial'], i['kind']) for i in report['advisories']], [(1, 'limit_advisory_owner')])
        self.assertEqual(report['advisories'][0]['detail'],
                         'a trial whose end Claude Code produced (result) reports cost 0.6, over its limit 0.5: Claude Code itself went past it, so this is for the owner')
        self.assertEqual([i['kind'] for i in report['owner_review']], ['limit_advisory_owner'])

    def test_a_turn_count_over_the_limit_on_an_end_claude_code_produced_is_an_owner_advisory_not_a_difference(self):
        self.set_result(1, num_turns=13)
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual(report['advisories'][0]['detail'],
                         'a trial whose end Claude Code produced (result) reports turns 13, over its limit 12: Claude Code itself went past it, so this is for the owner')

    def test_a_wall_time_over_the_limit_by_more_than_the_resolution_is_a_difference_and_by_no_more_is_an_advisory(self):
        self.set_times(1, '2026-12-20T01:40:03Z')
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (4, []))
        self.assertEqual(report['advisories'][0]['detail'], 'wall time 1201.0 is over its limit 1200 by no more than the 1 s resolution: for the owner')
        self.set_times(1, '2026-12-20T01:40:04Z')
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertEqual(self.details(report, 'limit'), 'wall time 1202.0 is over its limit 1200')

    def test_a_wall_time_of_a_trial_that_timed_out_is_no_difference_of_the_limit(self):
        self.end_at(1, 'timeout')
        self.set_times(1, '2026-12-20T01:41:00Z')
        code, report, _, _ = self.compare()
        self.assertNotIn('limit', self.kind_list(report))

    def test_a_result_over_65536_characters_is_an_advisory_and_over_result_bytes_is_a_difference(self):
        def result_text(length):
            def change(rows):
                for row in rows:
                    if row['channel'] == 'stdout' and row['value'].get('type') == 'user':
                        block = row['value']['message']['content'][0]
                        if block['tool_use_id'] == 'toolu_synthetic_0001':
                            block['content'][0]['text'] = 'x' * length
                return rows
            self.edit_transcript(1, change)
        result_text(70000)
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual([(a['trial'], a['kind']) for a in report['advisories']], [(1, 'limit_advisory')])
        self.assertEqual(report['advisories'][0]['detail'],
                         'a forwarded result of 70000 characters is over result_size_chars 65536: item 1 evidence, not a difference')
        result_text(1100000)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['limit']))
        self.assertEqual(self.details(report, 'limit'), 'a result of 1100027 canonical bytes is over result_bytes 1048576')

    def test_a_calls_latency_over_30_seconds_is_an_advisory_and_a_negative_one_is_a_difference(self):
        def result_at(stamp):
            def change(rows):
                for row in rows:
                    if row['channel'] == 'stdout' and row['value'].get('type') == 'user' \
                            and row['value']['message']['content'][0]['tool_use_id'] == 'toolu_synthetic_0001':
                        row['value']['timestamp'] = stamp
                return rows
            self.edit_transcript(1, change)
        result_at('2026-01-01T00:00:31.000Z')
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))
        self.assertEqual([a['kind'] for a in report['advisories']], ['limit_advisory'])
        self.assertEqual(report['advisories'][0]['detail'],
                         "a call's upper-bound latency is 31.000 s, over 30: the stream's overhead is part of it, so this is advice and not a difference")
        result_at('2025-12-31T23:59:59.000Z')
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['latency_negative']))
        self.assertEqual(self.details(report, 'latency_negative'), "a call's result line is 1.000 s before its tool_use line")


class TranscriptAndLaunchFiles(Fixture):
    """The transcript against its reference, and the files of a launch directory (json-shapes 21a, 22)."""

    def tamper_digit(self, trial, refer):
        def change(rows):
            rows[-1]['value']['num_turns'] = 3
            return rows
        self.edit_transcript(trial, change, refer=refer)

    def test_a_transcript_edited_without_its_reference_changes_only_its_digest(self):
        self.tamper_digit(1, refer=False)
        self.assertEqual(self.store.joinpath('1', 'transcript.jsonl').stat().st_size,
                         json.loads((self.store / '1' / 'observation.json').read_text())['transcript']['bytes'])
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_digest']))
        self.assertEqual(self.details(report, 'transcript_digest'), "the transcript's SHA-256 differs from the observation record's reference")

    def test_a_transcript_edited_and_referenced_again_has_no_digest_difference(self):
        self.tamper_digit(1, refer=True)
        code, report, _, _ = self.compare()
        self.assertNotIn('transcript_digest', self.kind_list(report))

    def test_a_reference_digest_that_is_not_the_files_is_a_difference(self):
        self.edit_observation(1, lambda o: o['transcript'].update(sha256='0' * 64))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_digest']))

    def test_a_reference_byte_count_that_is_not_the_files_is_a_difference(self):
        self.edit_observation(1, lambda o: o['transcript'].update(bytes=1))
        code, report, _, _ = self.compare()
        size = (self.store / '1' / 'transcript.jsonl').stat().st_size
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_bytes']))
        self.assertEqual(self.details(report, 'transcript_bytes'), "the transcript's size is %d bytes, the reference says 1" % size)

    def test_an_observation_that_names_no_transcript_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(transcript=None))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_reference']))

    def test_a_gap_in_the_transcripts_seq_is_a_difference_naming_the_first_line(self):
        def gap(rows):
            rows[8]['seq'] = 99
            return rows
        self.edit_transcript(1, gap, renumber=False)
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['transcript_seq']))
        self.assertEqual(self.details(report, 'transcript_seq'), 'line 8 has seq 99')

    def test_a_trial_that_ended_before_it_started_or_whose_times_are_no_times_is_a_difference(self):
        self.edit_observation(1, lambda o: o.update(ended='2026-12-20T01:19:00Z'))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['wall_time']))
        self.assertEqual(self.details(report, 'wall_time'), 'the trial ended before it started')
        self.reset()
        self.edit_observation(1, lambda o: o.update(ended='soon'))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['wall_time']))
        self.assertEqual(self.details(report, 'wall_time'), 'started or ended is not a time')

    def test_a_launch_record_that_says_failed_or_stopped_beside_an_observation_record_is_a_difference(self):
        for status in ('launch_failed', 'stopped'):
            with self.subTest(status):
                self.reset()
                self.edit_json('1/launch.json', lambda launch: launch.update(status=status))
                code, report, _, _ = self.compare()
                self.assertEqual((code, self.kind_list(report)), (1, ['launch_status']))
                self.assertEqual(self.details(report, 'launch_status'), "the launch record says '%s' and an observation record exists" % status)

    def test_a_launch_record_that_says_launched_beside_an_observation_record_is_no_difference(self):
        code, report, _, _ = self.compare()
        self.assertEqual((code, report['differences']), (0, []))

    def compare_unfinished(self, status, **launch_members):
        """Launch 3 never reached its prompt, as `status` says; a failed launch is one the record lists."""
        self.add_unfinished(3, status, **launch_members)
        return self.compare_record(failures=[3] if status == 'launch_failed' else ())

    def test_a_stopped_or_failed_launch_with_a_prompt_sent_mark_is_a_difference(self):
        for status in ('stopped', 'launch_failed'):
            with self.subTest(status):
                self.reset()
                self.add_unfinished(3, status)
                shutil.copy(self.store / '2' / 'sent.json', self.store / '3' / 'sent.json')
                self.edit_json('3/sent.json', lambda mark: mark.update(launch=3))
                code, report, _, _ = self.compare_record(failures=[3] if status == 'launch_failed' else ())
                self.assertEqual((code, self.kind_list(report)), (1, ['sent_present']))
                self.assertEqual(self.details(report, 'sent_present'),
                                 "launch 3 is '%s' and its directory holds a prompt-sent mark (sent.json)" % status)

    def test_a_stopped_or_failed_launch_that_names_another_launch_is_a_difference(self):
        for status in ('stopped', 'launch_failed'):
            with self.subTest(status):
                self.reset()
                code, report, _, _ = self.compare_unfinished(status, launch=9)
                self.assertEqual((code, self.kind_list(report)), (1, ['launch_number']))
                self.assertEqual(self.details(report, 'launch_number'), 'the launch record says launch 9, its directory is 3')

    def test_an_observation_record_with_no_prompt_sent_mark_is_a_difference(self):
        (self.store / '2' / 'sent.json').unlink()
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['sent_missing']))
        self.assertEqual(self.details(report, 'sent_missing'), 'the launch directory holds an observation record and no prompt-sent mark (sent.json)')

    def test_a_prompt_sent_mark_that_is_not_the_observations_started_time_is_a_difference(self):
        self.edit_json('2/sent.json', lambda mark: mark.update(sent='2026-12-20T01:20:09Z'))
        code, report, _, _ = self.compare()
        self.assertEqual((code, self.kind_list(report)), (1, ['started_sent']))


class HelpText(Fixture):
    def test_the_help_says_a_store_is_compared_in_place_or_copied_with_its_file_times_preserved(self):
        # a failed or stopped launch has no observation or mark to date it, so its launch file's time dates it
        code, out, err = run_script('--help')
        self.assertEqual((code, err), (0, ''))
        text = ' '.join(out.split())
        self.assertIn('Compare a store in place, or copy it with its file times preserved (cp -p)', text)
        self.assertIn("a failed or stopped launch is dated by its launch file's time", text)


if __name__ == '__main__':
    unittest.main()
