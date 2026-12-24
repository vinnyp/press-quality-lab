"""Bring the published cases of the 1.4 draft up to the 1.4 text, from sealed 1.3.

Only `cases/` is written, and only the cases a named rule changes; every other
case folder is copied byte for byte. Each change is a small function whose comment
cites the clause it follows. Expected values come from the specification's text:
the judge's output for a changed judge-checked case is computed by the published
judge (`pql judge`, the one implementation of the judge specification), never by hand.

Scope of this migration: every live and replay case, and every offline case whose
expected run is refused before its required set is fixed (a rejected subject file).
Offline cases that need new recordings, and the offline judge-checked cases, are left
as they are.

Run: scripts/migrate-collection-1.4.py --kit-1-3 <sealed 1.3 folder> --kit-1-4 <1.4 draft folder>
     --judge <pql binary> --assets <testdata/live-subject/assets>
"""

import argparse
import copy
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


ids = module('collection_ids', ROOT / 'scripts/collection_ids.py')

# Offline cases whose run is refused at the pre-check, after the host facts, are left:
# their required set is built from the new probes (QP15 to QP23), which wait for new
# recordings. Whether such a refusal is "before the required set is fixed" is a two-way
# reading; see the report of this migration.
LEFT_OFFLINE = set()

# QL59, QL60: the refusal causes whose row is headed "after reading the host facts" or later;
# QE3 fixes the required set before the host facts are read, so `listed` is an object. `identity_check` has two rows; the first is before the pre-check.
AFTER_PRECHECK = {'subject_locked', 'recording_unreadable', 'relay_unusable', 'approval_declined', 'approval_missing', 'steering_cap_missing',
                  'approval_mismatch', 'nonce_unknown', 'nonce_expired', 'nonce_consumed',
                  'copy_changed', 'real_home_unreadable', 'recording_location', 'relay_bind'}

# QP23: the families, and the MCP probes, whose checks read a run's rows.
ROW_FAMILIES = {'byte_bound', 'exit_codes', 'store_unchanged', 'determinism', 'source_label'}
ROW_MCP_PROBES = {'call', 'bounding'}

FAMILY_ORDER = ['discovery', 'bare', 'byte_bound', 'exit_codes', 'store_unchanged', 'determinism',
                'source_label', 'error_path', 'mcp', 'sync', 'key_leak', 'exclusion']

# What the synthetic conformance MCP server's listing names, by fixture form (the fixture's
# README): every tool it serves, except one form that leaves search_items out. It lists no
# hints at all.
LISTING_OMITS = {'mcp_listing_missing': {'search_items'}}


def load(path):
    return json.loads(Path(path).read_text(encoding='utf-8'))


def dump(value):
    return json.dumps(value, indent=2, ensure_ascii=False) + '\n'


def write(path, value):
    path.write_text(dump(value), encoding='utf-8')


# --- QE23, QL60: the report, version 4 --------------------------------------------------

def report_version_4(report):
    """QE23, QL60: `report_version` is `4` in every mode, offline included."""
    report['report_version'] = '4'


def listed_refused(report):
    """QL60: `listed` is `null` in a run refused before its required set is fixed."""
    report['listed'] = None


# --- QL26: the stated plan, version 3 ----------------------------------------------------

def plan_version_3(plan):
    """QL26: `plan_version` `3`, with `exclusions` and `gaps`, each `[]` when none (no case
    declares `must_not_run` or a tool `destructive`, so none removes a check)."""
    plan['plan_version'] = '3'
    plan['exclusions'] = []
    plan['gaps'] = []


# --- QE25: what is listed ----------------------------------------------------------------

def is_object(value):
    return isinstance(value, dict) and 'placeholder' not in value


def declared_entries(subject):
    """QE25: arrays follow the file's order, commands before tools. Entries are QE25's
    `{"words": w}` or `{"tool": n}`."""
    live = subject['live']
    entries = [dict(words=c['words']) for c in live['commands']]
    if is_object(live['mcp']):
        entries += [dict(tool=t['name']) for t in live['mcp']['tools']]
    return entries


def entry_of(subject, invocation, declared=False):
    """The declared entry an invocation is of: a tool, or the longest declared command whose
    words begin the invocation's words (QL12). With `declared`, a command that only the
    offline declarations hold (it has no `live.commands` entry, so its run is a placeholder
    QL43 still places) is an entry too: QP23 names the checks of the required set, whether or
    not a run was made."""
    if invocation is None:
        return None
    if 'tool' in invocation:
        return dict(tool=invocation['tool'])
    words = invocation['words']
    known = [c['words'] for c in subject['live']['commands']]
    if declared:
        known += [c['words'] for c in subject['commands'] if c['words'] not in known]
    matches = [w for w in known if words[:len(w)] == w]
    return dict(words=max(matches, key=len)) if matches else None


def rows_listed(subject, preimages, scope):
    """QE25 Rows, QP22, QP23: in a scope that includes `conformance` or `destructive`, over
    the commands and tools of which a check QP23 names, in the required set, reads a run.
    No case declares `rows` (a 1.3 member) or `none`, so every one of them is unproven.
    `rows` is `null` in the scope `steering`."""
    if list(scope) == ['steering']:
        return None
    for entry in subject['live']['commands'] + (subject['live']['mcp']['tools'] if is_object(subject['live']['mcp']) else []):
        if entry.get('rows') is not None or entry.get('must_not_run') is not None:
            raise ValueError('a case declares rows or must_not_run; this migration does not derive it')
    read = []
    for pre in preimages:
        # A steering prompt check (steering 1.1) has no family and reads no rows.
        family = pre.get('family')
        named = family in ROW_FAMILIES or (family == 'mcp' and pre['probe'] in ROW_MCP_PROBES)
        entry = entry_of(subject, pre['invocation'], declared=True) if named else None
        if entry is not None and entry not in read:
            read.append(entry)
    # QE25: the order the file declares, commands before tools.
    order = [dict(words=c['words']) for c in subject['commands']] + declared_entries(subject)
    read.sort(key=order.index)
    return dict(read=len(read), unproven=read, none=[], may_be_empty=[], locations=[])


def ran_count(subject, keys, preimages=(), not_run=()):
    """QE25 Exclusions: how many entries of `live.commands` and `live.mcp.tools` the grade
    ran at least once other than for help. The parenthesis names QL44, so the help that does
    not count is discovery's help run (QL44); every other invocation key of QL56 counts as a
    run of the entry it is of: a probe, a step or a tool call. An entry the run never starts
    (a writer that is not remote-safe, QL15) has only its discovery help key, so it is not
    counted.

    A grade whose relay ended (QL36) or whose recording could not be used (QL55) ran nothing
    after that point; `not_run` holds the ids of the checks the case expects not observed with
    `relay_fault` or `recording_unusable`. When there are such checks, only an entry that a
    check outside them judges, by its invocation or, for the sync family, by the declared
    sync commands, counts."""
    if not_run:
        ran = []
        for pre, check_id in preimages:
            if check_id in not_run or pre.get('family') in (None, 'discovery', 'key_leak') and not pre.get('invocation'):
                continue
            if pre.get('family') == 'discovery':
                continue
            if pre.get('family') == 'sync':
                sync = subject['live']['sync']
                found = [sync['command'], sync['list']['words']] + [sync[n]['words'] for n in ('search', 'count') if is_object(sync[n])]
                entries = [entry_of(subject, dict(words=w)) for w in found]
            else:
                entries = [entry_of(subject, pre['invocation'])]
            for entry in entries:
                if entry is not None and entry not in ran:
                    ran.append(entry)
        return len(ran)
    ran = []
    for key in keys:
        if key['kind'] == 'probe' and key.get('family') == 'discovery':
            continue
        if key['kind'] in ('probe', 'step') and 'words' in key:
            entry = entry_of(subject, dict(words=key['words']))
        elif key['kind'] == 'tool_call':
            entry = dict(tool=key['tool'])
        else:
            continue
        if entry is not None and entry not in ran:
            ran.append(entry)
    return len(ran)


def exclusions_listed(subject, keys, preimages=(), not_run=()):
    """QE25 Exclusions, in a live or replay grade: no entry declares `must_not_run` and no
    dimension lost a crediting check (QL67, QL68), so only the two counts are not empty."""
    declared = declared_entries(subject)
    return dict(declared=len(declared), ran=ran_count(subject, keys, preimages, not_run), entries=[], gaps=[], destructive_tools=[])


def hints_listed(subject, case, check_held):
    """QE25 Hints, QL66: for each declared tool the listing named, in the file's order, what
    the file declares, the two hints, and whether they contradict. The synthetic server lists
    no hint, so each is `missing` and nothing contradicts (a comparison with a missing side
    contradicts nothing)."""
    omitted = LISTING_OMITS.get(case['input']['form'], set())
    tools = [t for t in subject['live']['mcp']['tools'] if t['name'] not in omitted]
    return dict(writers_compared=sum(t['remote_effect'] == 'writes' for t in tools),
                destructive_compared=sum(t.get('destructive') is True for t in tools),
                tools=[dict(tool=t['name'], remote_effect=t['remote_effect'], destructive=t.get('destructive'),
                            read_only_hint='missing', destructive_hint='missing', contradicts=False)
                       for t in tools])


def insert_sorted(rows, row, key):
    """QT6 holds the required set sorted by id and the evidence by check id. A mixed-scope case
    holds its steering prompt check after the sorted conformance checks (steering 1.1); the new
    row goes into the sorted run and leaves that tail where it was."""
    run = 1
    while run < len(rows) and rows[run - 1][key] < rows[run][key]:
        run += 1
    head, tail = rows[:run], rows[run:]
    return sorted(head + [row], key=lambda r: r[key]) + tail


# --- QL66: the hint check ----------------------------------------------------------------

def hint_check(subject, mode, preimages, required, evidence, judge_input_mode):
    """QL66, QE2, QL3, QL43: one check, family `mcp`, probe `hints`, dimension
    `discoverability`, never crediting, placed once when `live.mcp` is an object. Its id is
    the live id of the listing's preimage with its probe and parameters replaced; it has no
    invocation, and one invocation target holding its own id, as the listing has.
    Returns the new required entry, its evidence and its preimage."""
    live = subject['live']
    listing = next(p for p in preimages.values() if p.get('family') == 'mcp' and p['probe'] == 'listing')
    pre = copy.deepcopy(listing)
    pre['probe'] = 'hints'
    # QL43: for `hints`, one object for each declared tool, sorted by name.
    pre['parameters'] = dict(tools=[dict(name=t['name'], remote_effect=t['remote_effect'], destructive=t.get('destructive'))
                                    for t in sorted(live['mcp']['tools'], key=lambda t: t['name'].encode('utf-8'))])
    if pre['invocation'] is not None or pre['env'] != {} or pre['budget_seconds'] is not None:
        raise ValueError('the listing check holds an invocation; the hint check must not')
    digest = ids.live_id(pre, credentials=live['credentials'], environment={})
    row = dict(id=digest, kind='plain', dimension='discoverability', record=None, crediting=False,
               empty_satisfiable=False, asserts_emptiness=False, precondition=None, declared_count=None,
               condition=None, condition_a=None)
    start = next(e for r, e in zip(required, evidence) if preimages[r['id']].get('family') == 'mcp' and preimages[r['id']]['probe'] == 'start')
    held = copy.deepcopy(start)
    held['check_id'] = digest
    held['targets'] = [dict(kind='invocation', id=digest, tier=start['targets'][0]['tier'])]
    return row, held, pre


def hint_check_outcome(preimages, evidence_by_id):
    """QL66 steps 1 to 3 for a listing that reached its last page with no tool contradicting
    the file: held. The start and the listing must have been observed; a case where they were
    not is not derived here."""
    for probe in ('start', 'listing'):
        row = next(i for i, p in preimages.items() if p.get('family') == 'mcp' and p['probe'] == probe)
        result = evidence_by_id[row]
        if result['outcome'] == 'not_observed':
            raise ValueError('the server start or the listing was not observed; QL66 step 1 applies, not derived')


# --- QL5: the summary's counts -----------------------------------------------------------

def families_with_hint(summary):
    """QL5, QL66: the hint check is judged and counted in the `mcp` family, which QL3 orders
    before `sync`; its family list keeps QL3's order."""
    families = summary['families']
    bucket = next(f for f in families if f['family'] == 'mcp')
    bucket['judged'] += 1
    families.sort(key=lambda f: FAMILY_ORDER.index(f['family']))


# --- the judge ---------------------------------------------------------------------------

def run_judge(binary, document):
    result = subprocess.run([str(binary), 'judge'], input=ids.canon(document), text=True, capture_output=True, check=False)
    if result.returncode not in (0, 1, 2, 3, 4, 5, 6):
        raise ValueError('judge failed: ' + result.stderr)
    output = json.loads(result.stdout)
    if output['outcome'] not in ('verdict', 'refused'):
        raise ValueError('judge rejected the input: ' + result.stdout[:300])
    return output


# --- a case ------------------------------------------------------------------------------

def add_rules(case, *names):
    for name in names:
        if name not in case['rules']:
            case['rules'].append(name)


# --- QP15 to QP19, QE24, QE25: the ordinary offline cases ----------------------------------

import hashlib

outcomes = module('check_case_outcomes', ROOT / 'scripts/check-case-outcomes.py')

# Forms whose recordings lack the made-up-flag and long-argument runs: their cases are left. None now: the four that lacked them were recorded later.
FORMS_WITHOUT_NEW_RUNS = set()

# QP1, credit-and-routes.md §1: the probe, the dimension it feeds, and whether it credits.
FLAG_PROBE_TABLE = [('unknown_flag', 'graceful-failure', True),
                    ('flag_named', 'error-message-quality', True),
                    ('long_argument', 'robustness', False)]

# Cases a collector can only run on the real verifier, in a local run on macOS. Their evidence
# is the real runs', which a migration cannot derive.
REAL_VERIFIER = 'real'

# Where the older subject files stay as they are, for the corpus to show what such a file gets
# (the owner's brief): the one version 1.1 and the one version 1.2 file are cases of their own.
KEEP_OLD_FILE = {'case-721', 'case-732'}

OPT_OUT_REASON = 'needs a name'
OPT_OUT_WORDS = ['add']


def sha(text):
    return hashlib.sha256(text.encode('utf-8')).hexdigest()


def offline_setting(subject, words):
    """QS7: the arguments, in file order, and the environment every applying setting gives."""
    args, env = [], {}
    for setting in subject['offline']:
        if words in setting['applies_to']:
            args += setting['args']
            env.update(setting['env'])
    return args, env


def is_safe_candidate(command):
    """QS5, QP1: a `safe` command, and a command whose class is a placeholder, which still
    enters the required set with its own check, not observed with `placeholder_unfilled`."""
    return command['class'] == 'safe' or outcomes.placeholder(command['class'])


def placed_flag_checks(subject):
    """QP1: with `store_backed` `true`, one check of each probe for every declared `safe`
    command that has not opted out of it (QS6), in file order. An opt-out of `unknown_flag`
    takes the flag-named probe out as well."""
    if subject['facts'].get('store_backed') is not True:
        return []
    placed = []
    for command in subject['commands']:
        if not is_safe_candidate(command):
            continue
        opted = command.get('probe_opt_outs') or {}
        for probe, dimension, crediting in FLAG_PROBE_TABLE:
            if probe in ('unknown_flag', 'flag_named') and 'unknown_flag' in opted:
                continue
            if probe == 'long_argument' and 'long_argument' in opted:
                continue
            placed.append((command, probe, dimension, crediting))
    return placed


def flag_preimage(base, subject, command, probe, dimension):
    """QE2: the preimage of one of QP15's checks. `words` is the command's declared words;
    `offline_args`, `env` and `budget_seconds` are the ordinary run's."""
    args, env = offline_setting(subject, command['words'])
    if probe == 'long_argument':
        parameters = dict(exit_codes=command['exit_codes'], length=4096)
    else:
        parameters = dict(exit_codes=command['exit_codes'], flag=outcomes.FLAG)
    return dict(bookkeeping=base['bookkeeping'], budget_seconds=command['budget_seconds'], dimension=dimension,
                earlier=[], env={name: sha(value) for name, value in env.items()}, expected=None, index=None,
                offline_args=args, parameters=parameters, path=None, predicate=None, probe=probe, runbook=None,
                scheme=base['scheme'], seed=base['seed'], step=None, store=base['store'], words=command['words'])


def stream_of(stream):
    return {name: stream[name] for name in ('bytes', 'sha256', 'cut', 'head')}


def flag_evidence(check_id, outcome, run, tier):
    return dict(check_id=check_id, outcome=outcome[0], reason=outcome[1], failure_kind=outcome[2],
                target_size=None, precondition_observed=None, tier=tier, expected=None,
                observed=dict(stdout=stream_of(run['stdout']), stderr=stream_of(run['stderr'])),
                targets=[dict(kind='invocation', id=check_id, tier=tier)],
                evaluator=dict(kind='deterministic', model=None))


def invocation_key(pre, words):
    return dict(words=words, offline_args=pre['offline_args'], env=sorted(pre['env']), runbook=None,
                step=None, computation=None, home='seed')


def probes_listed(subject, placed, results):
    """QE25 Probes, offline: the declared `safe` commands, the checks each of the two probes placed
    and how many of them were not observed, `store_backed`, and each opt-out with its reason."""
    count = lambda probe: sum(1 for item in placed if item[1] == probe)
    missed = lambda probe: sum(1 for item in placed if item[1] == probe and results[item[4]][0][0] == 'not_observed')
    store_backed = subject['facts'].get('store_backed')
    opt_outs = []
    for command in subject['commands']:
        for probe in ('unknown_flag', 'long_argument'):
            if probe in (command.get('probe_opt_outs') or {}):
                opt_outs.append(dict(words=command['words'], probe=probe, reason=command['probe_opt_outs'][probe]))
    return dict(safe_commands=sum(1 for c in subject['commands'] if c['class'] == 'safe'),
                unknown_flag=count('unknown_flag'), long_argument=count('long_argument'),
                not_measured=dict(unknown_flag=missed('unknown_flag'), long_argument=missed('long_argument')),
                store_backed=None if outcomes.placeholder(store_backed) else store_backed, opt_outs=opt_outs)


def refusals_listed(subject, scope):
    """QE25 Refusals, offline, in a scope that includes `destructive`: no file here declares
    `refusal` (a version 1.3 member), so no refusal check is placed and every destructive command
    is listed without one."""
    if 'destructive' not in scope:
        return None
    destructive = [c for c in subject['commands'] if c['class'] == 'destructive']
    if any(c.get('refusal') for c in destructive):
        raise ValueError('a case declares refusal; this migration does not derive it')
    return dict(destructive_commands=len(destructive), without=[c['words'] for c in destructive], checks=[])


def offline_rows_listed(subject, preimages, scope):
    """QE25 Rows, QP22, QP23: the commands of which a byte-bound, declared-exit-code or
    store-unchanged check of the required set reads a run. No file declares `rows`, so each is
    unproven; an offline grade lists no tool."""
    if list(scope) == ['steering']:
        return None
    read = []
    for pre in preimages:
        if pre['probe'] in ('byte_bound', 'exit_codes', 'store_unchanged') and pre['words'] is not None:
            entry = dict(words=pre['words'])
            if entry not in read:
                read.append(entry)
    order = [dict(words=c['words']) for c in subject['commands']]
    read.sort(key=order.index)
    return dict(read=len(read), unproven=read, none=[], may_be_empty=[], locations=[])


def opted_out_subject(subject, live):
    """The owner's rule 2: version 1.3, and `probe_opt_outs` for `unknown_flag` and
    `long_argument` on `add` with the reason "needs a name". A version 1.1 or later file must
    hold a `live` section (QS1; the schema requires it), which an offline grade never reads: it is
    the one of the version 1.1 offline case, case-732, a section with no placeholder, so the file
    gains no placeholder (QS5)."""
    changed = copy.deepcopy(subject)
    found = False
    for command in changed['commands']:
        if command['words'] == OPT_OUT_WORDS and command['class'] == 'safe':
            command['probe_opt_outs'] = dict(unknown_flag=OPT_OUT_REASON, long_argument=OPT_OUT_REASON)
            found = True
    if not found:
        return None
    changed['subject_file_version'] = '1.3'
    changed['live'] = copy.deepcopy(live)
    return changed


def build_offline(case, source, kit_14, binary, opt_out, live=None):
    """Bring one offline judge-checked case to the 1.4 text; returns the new files and the
    facts the report of the migration needs. Nothing is written."""
    subject_name = case['input']['subject_file']
    subject = load(source / subject_name)
    if opt_out:
        subject = opted_out_subject(subject, live)
        if subject is None:
            return None
    record = load(source / 'input.json')
    preimages = load(source / 'preimages.json')
    recording = load(kit_14 / 'behaviour' / (case['input']['form'] + '.json'))
    host = case['input']['host'] or {}
    tier = record['evidence'][0]['tier'] if record['evidence'] else 'scripted'
    base = next(p for p in preimages.values() if p['probe'] == 'bare')
    template = next(r for r in record['required'] if r['kind'] == 'plain')
    placed = []
    for command, probe, dimension, crediting in placed_flag_checks(subject):
        pre = flag_preimage(base, subject, command, probe, dimension)
        check_id = ids.check_id(pre)
        placed.append((command, probe, dimension, crediting, check_id, pre))
    new_pre = {i: p for *_, i, p in placed}
    merged = dict(preimages)
    merged.update(new_pre)
    merged = dict(sorted(merged.items()))
    required = list(record['required'])
    evidence = list(record['evidence'])
    results = {}
    derived = outcomes.derive_case(case, subject, merged, recording, kit_14, [i for *_, i, _ in placed])
    causes, rows, keys = [], [], []
    for command, probe, dimension, crediting, check_id, pre in placed:
        outcome, size = derived[check_id]
        results[check_id] = (outcome, size)
        run = outcomes.find(recording, outcomes.probe_keys(pre)[1])
        entry = dict(template)
        entry.update(id=check_id, dimension=dimension, record=None, crediting=crediting, empty_satisfiable=False,
                     asserts_emptiness=False, precondition=None, declared_count=None, condition=None, condition_a=None)
        required.append(entry)
        evidence.append(flag_evidence(check_id, outcome, run, tier))
        ordinary, own = outcomes.probe_keys(pre)
        for item in (ordinary, own):
            if item not in keys:
                keys.append(item)
        # QE24's cause and the numbered row come from QP15 to QP19, unless an earlier rule decided
        # (QO1, a placeholder, QD4, QS5's override), which leaves the outcome as it stands.
        detail = outcomes.FLAG_DETAIL.get(id(merged[check_id]))
        if detail is not None and detail[0] == outcome:
            if detail[1] is not None:
                causes.append(dict(check_id=check_id, cause=detail[1]))
            if detail[2] is not None:
                rows.append(detail[2])
    required.sort(key=lambda r: r['id'])
    evidence.sort(key=lambda e: e['check_id'])
    document = copy.deepcopy(record)
    document['required'], document['evidence'] = required, evidence
    output = run_judge(binary, document)
    return dict(subject=subject, record=document, preimages=merged, output=output, placed=placed, results=results,
                causes=sorted(causes, key=lambda c: c['check_id']), rows=rows, keys=keys,
                listed=dict(probes=probes_listed(subject, [p[:4] + (p[4],) for p in placed], results),
                            refusals=refusals_listed(subject, case['input']['scope']),
                            rows=offline_rows_listed(subject, list(merged.values()), case['input']['scope']),
                            hints=None, exclusions=None))


def apply_offline(case, built):
    """Write the built values into the case's expectation, `invocations` and tags."""
    expect = case['expect']
    expect['judge_output'] = built['output']
    expect['exit_code'] = built['output']['exit_code']
    report = expect['report']
    report_version_4(report)
    report['listed'] = built['listed']
    if built['causes']:
        expect['causes'] = built['causes']
    else:
        expect.pop('causes', None)
    last = max((i for i, k in enumerate(case['invocations']) if k['home'] == 'seed' and k['runbook'] is None), default=-1)
    add = [k for k in built['keys'] if k not in case['invocations']]
    case['invocations'][last + 1:last + 1] = add
    tags = [f'row:{row}' for row in built['rows']] + [f"cause:{c['cause']}" for c in built['causes']]
    case['covers'] = sorted(set(case['covers']) | set(tags))
    add_rules(case, 'QP1', 'QP15', 'QP16', 'QP17', 'QP18', 'QE25', *(['QE24'] if built['causes'] else []))


def migrate_offline_rejection(case):
    """An offline run refused when the subject file is validated: no host facts, no required
    set. QE23, QL60: version 4, `listed` `null`."""
    report_version_4(case['expect']['report'])
    listed_refused(case['expect']['report'])
    add_rules(case, 'QE25')


def offline_precheck(case):
    standing = case['expect']['report']['standing']
    return isinstance(standing, dict) and standing.get('cause') == 'not_run'


def migrate_offline_precheck(case, directory):
    """QE3, QE5, QE23: an offline run refused at the pre-check, after the host facts, has its
    required set fixed, so `listed` is an object. No check ran, so none was observed or not
    decided: each `not_measured` is null (QE25)."""
    subject = load(directory / case['input']['subject_file'])
    placed = placed_flag_checks(subject)
    count = lambda probe: sum(1 for item in placed if item[1] == probe)
    scope = case['input']['scope']
    rows = []
    for command in subject['commands']:
        if not is_safe_candidate(command):
            continue
        reads = (command['byte_bound'] is not None or command['exit_codes'] is not None or command['writes'] is False)
        if reads:
            rows.append(dict(words=command['words']))
    report = case['expect']['report']
    report_version_4(report)
    report['listed'] = dict(
        probes=dict(safe_commands=sum(1 for c in subject['commands'] if c['class'] == 'safe'),
                    unknown_flag=count('unknown_flag'), long_argument=count('long_argument'),
                    not_measured={p: None if count(p) else 0 for p in ("unknown_flag", "long_argument")},
                    store_backed=None if outcomes.placeholder(subject['facts'].get('store_backed')) else subject['facts'].get('store_backed'),
                    opt_outs=[dict(words=c['words'], probe=probe, reason=c['probe_opt_outs'][probe])
                              for c in subject['commands'] for probe in ('unknown_flag', 'long_argument')
                              if probe in (c.get('probe_opt_outs') or {})]),
        refusals=refusals_listed(subject, scope),
        rows=None if list(scope) == ['steering'] else dict(read=len(rows), unproven=rows, none=[], may_be_empty=[], locations=[]),
        hints=None, exclusions=None)
    add_rules(case, 'QE25')



def refused_after_precheck(case, directory):
    """QL59, QL60, QE3: a refusal in a row headed "after reading the host facts" or later, and
    the plan-only run, are refused with the required set fixed (QE3 fixes it before the host
    facts are read)."""
    report = case['expect']['report']
    has_plan = (directory / 'plan.json').exists()
    refusal = report['refusal']
    if refusal is None:
        after = case['expect']['exit_code'] == 6 and report['standing'] == 'none'
    else:
        cause = refusal['cause']
        after = cause in AFTER_PRECHECK or (cause == 'identity_check' and 'refusal:identity_check:2' in case['covers'])
    if has_plan and not after:
        raise ValueError('a stated plan before the required set is fixed: ' + case['id'])
    return after


def required_preimages(case, directory, subject, assets):
    """The required set's preimages. A judge-checked case holds them in `preimages.json`;
    a derivation-only case that was refused after the plan was stated holds only its plan, so
    the independent required-set mirror derives them from the subject file (QL43)."""
    if (directory / 'preimages.json').exists():
        return list(load(directory / 'preimages.json').values())
    mirror = module('live_required', ROOT / 'scripts/live_required.py')
    with tempfile.TemporaryDirectory(prefix='pql-migrate-assembly-') as temporary:
        assembly = Path(temporary)
        shutil.copy2(directory / 'subject.json', assembly / 'subject.json')
        builder = module('build_live_case', ROOT / 'scripts/build-live-case.py')
        builder.ASSETS = Path(assets)
        builder.assemble_assets(assembly, subject)
        rows = mirror.build(subject, case['input']['mode'], directory=assembly, scope=case['input']['scope'])
    return [r['preimage'] for r in rows]


def migrate_live(case, source, target, binary, assets, notes):
    """Every live and replay case (QL60, QE25, QL26, QL66)."""
    subject = load(source / 'subject.json')
    report = case['expect']['report']
    scope = case['input']['scope']
    derivation = case['kind'] == 'derivation-only'
    report_version_4(report)
    add_rules(case, 'QE25')
    if (source / 'plan.json').exists():
        plan = load(source / 'plan.json')
        plan_version_3(plan)
        write(target / 'plan.json', plan)
    if derivation:
        if not refused_after_precheck(case, source):
            listed_refused(report)
            return
        preimages = [] if list(scope) == ['steering'] else required_preimages(case, source, subject, assets)
        report['listed'] = dict(probes=None, refusals=None, rows=rows_listed(subject, preimages, scope),
                                hints=None, exclusions=exclusions_listed(subject, case['invocations']))
        return
    judge_input = load(source / 'input.json')
    preimages = load(source / 'preimages.json')
    # A check that was not observed because its invocation never started or never ran again
    # has no run of its own: a placeholder left in the entry (QS5, `placeholder_unfilled`), a
    # private copy that changed or a relay that ended (QL21, QL36, `harness_fault`), a recording
    # that cannot be used (QL55), a server that ended (QL48, `mcp_server_ended`), or an earlier
    # step of its runbook that failed (QA6, `earlier_step_failed`).
    not_run = {c['check_id'] for c in case['live_expect']['causes']
               if c['cause'] in ('relay_fault', 'recording_unusable', 'placeholder_unfilled', 'mcp_server_ended')}
    not_run |= {e['check_id'] for e in judge_input['evidence']
                if e['outcome'] == 'not_observed' and e['reason'] in ('harness_fault', 'placeholder_unfilled', 'earlier_step_failed')}
    mcp = is_object(subject['live']['mcp']) and 'conformance' in scope
    hints = None
    if mcp:
        # QL66: the family places the hint check once.
        if (source / 'baseline.json').exists():
            raise ValueError('an MCP case with a baseline is not derived: ' + case['id'])
        results = {e['check_id']: e for e in judge_input['evidence']}
        before = run_judge(binary, judge_input)
        if before != case['expect']['judge_output']:
            raise ValueError('the judge does not reproduce the 1.3 output of ' + case['id'])
        hint_check_outcome(preimages, results)
        row, held, pre = hint_check(subject, case['input']['mode'], preimages, judge_input['required'], judge_input['evidence'], None)
        judge_input['required'] = insert_sorted(judge_input['required'], row, 'id')
        judge_input['evidence'] = insert_sorted(judge_input['evidence'], held, 'check_id')
        preimages[row['id']] = pre
        write(target / 'input.json', judge_input)
        write(target / 'preimages.json', preimages)
        output = run_judge(binary, judge_input)
        notes.append((case['id'], before['exit_code'], output['exit_code']))
        case['expect']['judge_output'] = output
        if 'judge_exit_code' in case['expect']:
            case['expect']['judge_exit_code'] = output['exit_code']
        else:
            case['expect']['exit_code'] = output['exit_code']
        families_with_hint(report['live']['summary'])
        for tag in ('family:mcp:hints', 'row:QL66.3'):
            if tag not in case['covers']:
                case['covers'].append(tag)
        case['covers'].sort()
        add_rules(case, 'QL66')
        hints = hints_listed(subject, case, True)
    report['listed'] = dict(probes=None, refusals=None, rows=rows_listed(subject, list(preimages.values()), scope),
                            hints=hints, exclusions=exclusions_listed(subject, case['invocations'], list(zip(preimages.values(), preimages)), not_run))


def dump_like(original, value):
    """Write `value` in the style `original` is in, so a file differs from its source only in
    what the migration changes."""
    for ensure in (False, True):
        for newline in ('\n', ''):
            if json.dumps(json.loads(original), indent=2, ensure_ascii=ensure) + newline == original:
                return json.dumps(value, indent=2, ensure_ascii=ensure) + newline
    raise ValueError('a case file is in a style this migration does not write')


def twin_components(cases):
    parent = {name: name for name in cases}

    def root(name):
        while parent[name] != name:
            parent[name] = parent[parent[name]]
            name = parent[name]
        return name

    for name, (_, case) in cases.items():
        if case['twin'] in cases:
            parent[root(name)] = root(case['twin'])
    groups = {}
    for name in cases:
        groups.setdefault(root(name), []).append(name)
    return list(groups.values())


def migrate_offline_judge(source_root, target_root, kit_14, binary, log):
    """The owner's rules for the ordinary offline cases. Each case is built as it stands (rule 3,
    its new checks and gaps derived) and, where the new gaps would hide what it shows, with
    `add` opted out of the two probes it cannot pass (rule 2). A twin pair differs in one input,
    so a twin component takes one rule."""
    cases = {}
    for directory in sorted(p for p in source_root.iterdir() if p.is_dir()):
        case = load(directory / 'case.json')
        if case['input']['mode'] == 'offline' and case['kind'] == 'judge-checked':
            cases[directory.name] = (directory, case)
    live = load(source_root / 'case-732' / 'subject.json')['live']
    eligible = {n: v for n, v in cases.items() if v[1]['input']['verifier'] != REAL_VERIFIER and
                v[1]['input']['form'] not in FORMS_WITHOUT_NEW_RUNS}
    as_is = {n: build_offline(case, directory, kit_14, binary, False) for n, (directory, case) in eligible.items()}
    needs = {}
    for name, (directory, case) in eligible.items():
        old = case['expect']['exit_code']
        needs[name] = (old == 0 or case['input']['baseline'] is not None or case['input']['request'] != 'grade' or
                       as_is[name]['output']['exit_code'] != old)
    result = {}
    for component in twin_components(eligible):
        wants = any(needs[n] for n in component) and not (set(component) & KEEP_OLD_FILE)
        for name in component:
            directory, case = eligible[name]
            built = build_offline(case, directory, kit_14, binary, True, live) if wants else None
            rule = 2 if built is not None else 3
            built = built or as_is[name]
            result[name] = (rule, built)
    for name, (rule, built) in sorted(result.items()):
        directory, case = eligible[name]
        target = target_root / name
        old_exit = case['expect']['exit_code']
        document = copy.deepcopy(case)
        apply_offline(document, built)
        write_text = lambda file, value, original: (target / file).write_text(dump_like(original, value), encoding='utf-8')
        if rule == 2:
            original = (directory / case['input']['subject_file']).read_text(encoding='utf-8')
            write_text(case['input']['subject_file'], built['subject'], original)
        write_text('input.json', built['record'], (directory / 'input.json').read_text(encoding='utf-8'))
        write_text('preimages.json', built['preimages'], (directory / 'preimages.json').read_text(encoding='utf-8'))
        write(target / 'case.json', document)
        log.append(dict(case=name, rule=rule, version=load(directory / case['input']['subject_file'])['subject_file_version'],
                        form=case['input']['form'], old=old_exit, new=document['expect']['exit_code'],
                        as_is=as_is[name]['output']['exit_code'], twin=case['twin'],
                        gaps=sorted({c['cause'] for c in built['causes']}), placed=len(built['placed'])))
    return result


def migrate(kit_13, kit_14, binary, assets):
    source_root = Path(kit_13) / 'cases'
    target_root = Path(kit_14) / 'cases'
    # The draft's cases were extended by hand after this ran, so it never replaces them.
    if target_root.exists() and any(target_root.iterdir()):
        raise SystemExit(f'refusing to replace the cases in {target_root}: use an empty folder')
    target_root.mkdir(parents=True, exist_ok=True)
    notes = []
    counts = {}
    for source in sorted(p for p in source_root.iterdir() if p.is_dir()):
        target = target_root / source.name
        case = load(source / 'case.json')
        mode = case['input']['mode']
        if mode == 'offline':
            migrates = case['kind'] == 'derivation-only' and source.name not in LEFT_OFFLINE
            if migrates and (case['expect']['report']['standing'] == 'not_determined' or offline_precheck(case)):
                pass
            elif migrates:
                raise ValueError('an offline derivation-only case that is neither a file rejection nor a pre-check refusal: ' + source.name)
        else:
            migrates = True
        shutil.copytree(source, target)
        if migrates:
            if mode == 'offline' and offline_precheck(case):
                migrate_offline_precheck(case, source)
            elif mode == 'offline':
                migrate_offline_rejection(case)
            else:
                migrate_live(case, source, target, binary, assets, notes)
            write(target / 'case.json', case)
        counts[(mode, case['kind'], 'changed' if migrates else 'left')] = counts.get((mode, case['kind'], 'changed' if migrates else 'left'), 0) + 1
    log = []
    # The recordings and seeds are the draft's own, wherever the cases are written.
    recordings = Path(kit_14) if (Path(kit_14) / 'behaviour').exists() else ROOT / 'docs/specs/conformance-collection-1.4'
    migrate_offline_judge(source_root, target_root, recordings, binary, log)
    judged = {entry['case'] for entry in log}
    for key in [k for k in counts if k[:2] == ('offline', 'judge-checked')]:
        counts[key] -= len(judged)
    counts[('offline', 'judge-checked', 'changed')] = len(judged)
    return counts, notes, log


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--kit-1-3', required=True, type=Path)
    parser.add_argument('--kit-1-4', required=True, type=Path)
    parser.add_argument('--judge', required=True, type=Path)
    parser.add_argument('--log', type=Path)
    parser.add_argument('--assets', type=Path, default=ROOT / 'testdata/live-subject/assets')
    args = parser.parse_args()
    counts, notes, log = migrate(args.kit_1_3, args.kit_1_4, args.judge, args.assets)
    json.dump(log, open(args.log, 'w'), indent=1) if args.log else None
    for key in sorted(counts):
        print(*key, counts[key])
    print(len(notes), 'cases gained the hint check')
    return 0


if __name__ == '__main__':
    sys.exit(main())
