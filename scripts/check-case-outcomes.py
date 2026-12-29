"""Derive outcomes, reasons, failure kinds, target sizes and preconditions.

Uses subject declarations, scripted host controls and first confined recordings,
including discovery, placeholders, runbook dependencies and probe controls.
Does not run subjects or derive verdicts, required sets, ids or tiers. Missing
predicate bytes or incomplete discovery text fail closed and are counted by
reason as underivable; no evidence is silently skipped.
"""
import argparse
import base64
from decimal import Decimal
import hashlib
import importlib.util
import json
import re
from pathlib import Path
import sys


_spec = importlib.util.spec_from_file_location("case_ids", Path(__file__).with_name("check-case-ids.py"))
case_ids = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(case_ids)


def unobserved(reason):
    return ('not_observed', reason, None), None


def placeholder(value):
    return isinstance(value, dict) and set(value) == {'placeholder'}


def has_placeholder(subject):
    """QS5's offline declaration slots; live and steering never affect these checks.
    Objects in authored literals and the 1.3 declarations are not placeholder slots."""
    values = [subject.get(name) for name in ('binary', 'declared_count', 'seed', 'store', 'secret')]
    values.extend(subject.get('facts', {}).values())
    values.extend(command.get(name) for command in subject.get('commands', []) for name in ('class', 'writes'))
    return any(placeholder(value) for value in values)


def command_for(subject, words):
    return max((c for c in subject['commands'] if words[:len(c['words'])] == c['words']),
               key=lambda c: len(c['words']), default={})


def invocation_result(run, invocation, host):
    if (host.get('confinement', {}).get('applied') is False or
            not run['markers']['confinement'] or run['end'].get('by') == 'before_marker'):
        return ('not_observed', 'network_unverifiable', None)
    if run['markers']['could_not_start']:
        return ('not_observed', 'could_not_start', None)
    if run['end']['kind'] != 'exit':
        return signal_result(run, invocation, host)
    return None


def discovery(subject, recording, host):
    status = {}
    keys = case_ids.discovery_keys(recording, status=status)
    runs = [find(recording, k) for k in keys]
    found = [k['words'][:-1] for k in keys[1:]]
    declared = [c['words'] for c in subject['commands'] if c['words']]
    bounded = status.get("bounded", False)
    for k, run in zip(keys, runs):
        result = invocation_result(run, k, host)
        if result is not None and result[2] != 'crashed':
            return result, False, False
    unreadable = status.get("unreadable", False) or any(run['end'] != {'kind': 'exit', 'code': 0} or
                     not (run['stdout']['bytes'] or run['stderr']['bytes']) for run in runs)
    root = runs[0]['stdout'] if runs[0]['stdout']['bytes'] else runs[0]['stderr']
    root_text = kept(root).decode('utf-8', errors='replace')
    headings = any(is_heading(line) for line in root_text.splitlines())
    unreadable |= bool(declared) and not headings
    if bounded or unreadable:
        return ('not_observed', 'precondition_unmet', None), False, False
    missing = any(c not in found for c in declared)
    if missing:
        return ('not_observed', 'precondition_unmet', None), True, False
    extra = any(c not in declared for c in found)
    if placeholder(subject['declared_count']):
        return ('not_observed', 'placeholder_unfilled', None), False, extra
    ok = len(found) == subject['declared_count']
    return ('held' if ok else 'not_held', None, None if ok else 'predicate'), False, extra


def is_heading(line):
    return not line.startswith(' ') and (line in ('COMMANDS:', 'Commands:', 'SUBCOMMANDS:') or line.endswith(' Commands:'))


def computation(pre, spec, subject, recording):
    for capture in spec['captures']:
        matches = [e for e in recording['invocations'] if e['key']['runbook'] == pre['runbook'] and e['key']['step'] == capture and e['key']['computation'] is None]
        if len(matches) != 1:
            raise ValueError('cannot derive computation capture')
        if matches[0]['confined'][0]['stdout']['cut']:
            return 'harness_fault', None
    invocation = dict(words=None, offline_args=[], env=[], runbook=pre['runbook'], step=pre['step'], computation=spec['argv'], home='scratch')
    matches = [e for e in recording['invocations'] if e['key'] == invocation]
    if not matches:
        return 'computation_failed', None
    run = find(recording, invocation)
    if (not run['markers']['confinement'] or run['markers']['could_not_start'] or
            run['end'] != {'kind': 'exit', 'code': 0} or run['printed_value'] is None or
            run['stdout']['bytes'] > 1048576):
        return 'computation_failed', None
    return None, run['printed_value']['value']


FLAG = case_ids.FLAG
FLAG_PROBES = ('unknown_flag', 'flag_named', 'long_argument')
# What QP15 to QP19 decided for a preimage: (outcome, QE24 cause, numbered row), by id() of the preimage.
FLAG_DETAIL = {}


def added_argument(probe):
    """QP15: the made-up flag, or 4,096 copies of the letter `a` as one argument."""
    return FLAG if probe in ('unknown_flag', 'flag_named') else 'a' * 4096


def probe_keys(pre):
    """QP15: the ordinary run's key, and the key of the check's own run, whose added argument
    stands directly after the command's words."""
    ordinary = key(pre)
    return ordinary, dict(ordinary, words=pre['words'] + [added_argument(pre['probe'])])


def stderr_lines(run):
    raw = kept(run['stderr'])
    lines = raw.split(b'\n')
    return [line[:-1] if i < len(lines) - 1 and line.endswith(b'\r') else line for i, line in enumerate(lines)]


def crash_report(run):
    """QP19's table: a run that exited with a code other than 0 and whose kept standard error
    matches a row. Every part of a row matches one line; the parts stand in any order."""
    if run['end']['kind'] != 'exit' or run['end']['code'] == 0:
        return False
    lines = stderr_lines(run)

    def begins(prefix):
        return [i for i, line in enumerate(lines) if line.startswith(prefix)]

    if (any(line.startswith((b'panic: ', b'fatal error: ')) for line in lines) and
            any(re.fullmatch(rb'goroutine [0-9]+ .*\]:', line) for line in lines)):
        return True
    if any(line.startswith(b"thread '") and (b"' panicked at " in line or re.search(rb"' \([0-9]+\) panicked at ", line)) for line in lines):
        return True
    for i, line in enumerate(lines[:-1]):
        if line == b'Traceback (most recent call last):' and lines[i + 1].startswith(b'  File "'):
            return True
    if (any(re.fullmatch(rb'Node\.js v[0-9]+\.[0-9]+\.[0-9]+', line) for line in lines) and
            any(line.startswith(b'    at ') for line in lines)):
        return True
    return False


def flag_probe(pre, subject, recording, host):
    """QP15 to QP19. Returns the outcome, the cause QE24 names for it (or None) and the numbered
    row of QP16, QP17 or QP18 that decided it (or None)."""
    probe = pre['probe']
    ordinary, own = probe_keys(pre)
    first, second = find(recording, ordinary), find(recording, own)
    command = command_for(subject, pre['words'])
    accepted = command.get('exit_codes') or [0]

    def done(outcome, cause=None, row=None):
        return outcome, cause, row

    # QO1 on either run a check reads decides before anything else.
    for run in (first, second):
        if not run['markers']['confinement'] or run['end'].get('by') == 'before_marker':
            return done(('not_observed', 'network_unverifiable', None))
    result = invocation_result(first, ordinary, host)
    if result is not None:
        # QO1 to QO3 and the harness_fault of QO4 and QO5 decide from the ordinary run;
        # a crash or a run past its budget is an ordinary run that failed.
        if result[0] == 'not_observed':
            return done(result)
        return done(('not_observed', 'precondition_unmet', None), 'ordinary_run_failed')
    if first['end']['code'] not in accepted or crash_report(first):
        return done(('not_observed', 'precondition_unmet', None), 'ordinary_run_failed')
    result = invocation_result(second, own, host)
    if result is not None:
        if result[0] == 'not_observed':
            return done(result)
        if probe == 'flag_named':
            return done(('not_observed', 'precondition_unmet', None), 'flag_check_not_held')
        return done(result, None, 'QP18.1' if probe == 'long_argument' and result[2] == 'crashed' else 'QP16.2' if result[2] == 'crashed' else None)
    code, stderr_cut = second['end']['code'], second['stderr']['cut']
    crashed = crash_report(second)

    def unknown():
        if code == 0:
            return ('not_held', None, 'wrong_exit'), None, 'QP16.1'
        if crashed:
            return ('not_held', None, 'crashed'), None, 'QP16.2'
        if code in accepted:
            return ('not_observed', 'precondition_unmet', None), 'rejection_is_success', 'QP16.3'
        if stderr_cut:
            return ('not_observed', 'harness_fault', None), 'stream_cut', 'QP16.4'
        if first['end']['code'] != 0 and first['stderr']['cut']:
            return ('not_observed', 'harness_fault', None), 'stream_cut', 'QP16.5'
        return ('held', None, None), None, 'QP16.5'

    if probe == 'unknown_flag':
        outcome, cause, row = unknown()
    elif probe == 'flag_named':
        if unknown()[0][0] != 'held':
            return done(('not_observed', 'precondition_unmet', None), 'flag_check_not_held', 'QP17.1')
        needle = FLAG.removeprefix('--').encode()
        if any(needle in kept(second[name]) for name in ('stdout', 'stderr')):
            outcome, cause, row = ('held', None, None), None, 'QP17.2'
        elif second['stdout']['cut']:
            outcome, cause, row = ('not_observed', 'harness_fault', None), 'stream_cut', 'QP17.3'
        else:
            outcome, cause, row = ('not_held', None, 'predicate'), None, 'QP17.4'
    else:
        if crashed:
            outcome, cause, row = ('not_held', None, 'crashed'), None, 'QP18.1'
        elif code != 0 and stderr_cut:
            outcome, cause, row = ('not_observed', 'harness_fault', None), 'stream_cut', 'QP18.2'
        else:
            outcome, cause, row = ('held', None, None), None, 'QP18.3'
    if outcome[0] == 'held' and first['end']['code'] != 0 and first['stderr']['cut']:
        # QP19: the ordinary run ended with a declared code other than 0 and its standard error
        # was cut with no row matching: a crash may be hidden in what was dropped.
        return done(('not_observed', 'harness_fault', None), 'stream_cut', row)
    return done(outcome, cause, row)


CAUSE = {}


def strict_json(raw):
    """One JSON value read under the judge contract's section 3: RFC 8259 text, well-formed UTF-8,
    no repeated key, no lone surrogate escape, nesting of at most 64 levels, no number of more
    than 32 characters or with more than four exponent digits. Returns ABSENT when it is not."""
    try:
        text = raw.decode('utf-8')
    except UnicodeError:
        return ABSENT
    if text.startswith('\ufeff'):
        return ABSENT
    def pairs(items):
        result = {}
        for name, value in items:
            if name in result:
                raise ValueError('repeated key')
            result[name] = value
        return result

    def number(token):
        if len(token) > 32:
            raise ValueError('number form')
        exponent = re.search(r'[eE][+-]?([0-9]+)$', token)
        if exponent and len(exponent.group(1)) > 4:
            raise ValueError('number form')
        return Decimal(token)

    def refuse(value):
        raise ValueError('not JSON')

    def deep(value, level):
        if isinstance(value, str):
            value.encode('utf-8')
        if isinstance(value, (dict, list)):
            if level > 64:
                raise ValueError('depth')
            if isinstance(value, dict):
                for name in value:
                    name.encode('utf-8')
            for item in (value.values() if isinstance(value, dict) else value):
                deep(item, level + 1)
    try:
        value = json.loads(text, object_pairs_hook=pairs, parse_float=number, parse_int=number, parse_constant=refuse)
        deep(value, 1)
    except (ValueError, RecursionError, ArithmeticError):
        return ABSENT
    return value


def count_rows(run, location):
    """QP22: the rows of one run's standard output, or 'cut' or 'unreadable'."""
    stream = run['stdout']
    if stream['cut']:
        return 'cut'
    raw = kept(stream)
    if location['format'] == 'json':
        value = pointer(strict_json(raw), location['pointer'])
        if location.get('single_record'):
            # QP22: one record is one row, `{}` or `null` is none, anything else cannot be read.
            if isinstance(value, dict):
                return 1 if value else 0
            return 0 if value is None else 'unreadable'
        if isinstance(value, list):
            return len(value)
        return 0 if value is None else 'unreadable'
    lines = raw.split(b'\n')
    lines = [line for line in lines if line.strip(b' \t\r') != b'']
    count = 0
    for line in lines:
        value = strict_json(line)
        if value is ABSENT:
            return 'unreadable'
        named = pointer(value, location['pointer'])
        if named is not ABSENT and named is not None and named != []:
            count += 1
    return count


def rows_result(pre, run, result, size):
    """QP23: tried last, and only for a check the other rules hold."""
    rows = pre['parameters'].get('rows')
    if rows is None:
        return result, size
    if rows['may_be_empty']:
        size = None
    if result[0] != 'held':
        return result, size
    counted = count_rows(run, rows['location'])
    if counted == 'cut':
        CAUSE[id(pre)] = 'rows_cut'
        return ('not_observed', 'harness_fault', None), None
    if counted == 'unreadable':
        CAUSE[id(pre)] = 'rows_unreadable'
        return ('not_observed', 'precondition_unmet', None), None
    if counted == 0 and not rows['may_be_empty']:
        CAUSE[id(pre)] = 'zero_rows'
        return ('not_observed', 'empty_target', None), None
    return result, size


def seed_files(seed_path):
    return {path.relative_to(seed_path).as_posix() for path in seed_path.rglob('*') if path.is_file() and not path.is_symlink()}


def counted_changes(run, subject, seed=()):
    """QP6 to QP9: the changes of one run that count, leaving out bookkeeping, the engine's own
    directory, the store's shared-memory file, and its other side files when they were removed or are empty."""
    store = subject.get('store')
    stores = [store] if isinstance(store, str) else seed
    empty = hashlib.sha256(b'').hexdigest()
    result = []
    for change in run['home_changes']['changes']:
        path = change['path']
        if change['kind'] in ('link', 'special'):
            result.append(change)
            continue
        if path == '.pql-tmp' or path.startswith('.pql-tmp/'):
            continue
        if any(path == b or path.startswith(b + '/') or
               (b.startswith(path + '/') and change['kind'] == 'directory' and change['change'] == 'created')
               for b in subject.get('bookkeeping', [])):
            continue
        if change['kind'] == 'file' and any(path == store + '-shm' or
                      path in (store + '-wal', store + '-journal') and
                      (change['change'] == 'removed' or change.get('sha256') == empty) for store in stores):
            continue
        result.append(change)
    return result


def is_data_change(change, subject, seed):
    """QP20: a change to the bytes of the declared store that leaves it a regular file, or to
    a side file; with no declared store, to the bytes of a regular file the seed supplies."""
    store = subject.get('store')
    stores = [store] if isinstance(store, str) else seed
    if change['kind'] != 'file':
        return False
    path = change['path']
    if path in stores and change['change'] == 'modified':
        return True
    return (any(path in (store + '-wal', store + '-journal') for store in stores)
            and change['change'] != 'removed'
            and change.get('sha256') != hashlib.sha256(b'').hexdigest())


def refusal_probe(pre, subject, recording, host, seed_path):
    """QP20 and QP21. Returns the outcome and the cause of QE24."""
    p = pre['parameters']
    read_back = p['read_back']
    codes = p['exit_codes'] or [0]
    preview = 'preview' in p
    text = p['preview' if preview else 'text'].encode('utf-8')
    keys = case_ids.refusal_keys(pre)
    selected = case_ids.implied_keys(pre, host, recording)
    runs = {role: find(recording, k) for role, k in keys.items() if k in selected}
    unconfirmed = runs['unconfirmed']
    # Row 1.
    for role, run in runs.items():
        if not run['markers']['confinement'] or run['end'].get('by') == 'before_marker':
            return ('not_observed', 'network_unverifiable', None), None
    if unconfirmed['markers']['could_not_start']:
        return ('not_observed', 'could_not_start', None), None
    seed = seed_files(seed_path)
    has_content = seed_has_data(seed_path, subject)
    detected = host.get('store_control') == 'detected' if 'store_control' in host else unconfirmed['home_changes']['control_detected']
    # Row 2.
    if has_content and not detected:
        return ('not_observed', 'harness_fault', None), 'change_not_detectable'
    changes = counted_changes(unconfirmed, subject, seed)
    data = [c for c in changes if is_data_change(c, subject, seed)]
    other = [c for c in changes if c not in data]

    def started(run):
        return run['end']['kind'] == 'exit' and not run['markers']['could_not_start']

    def usable(run):
        return started(run) and not run['stdout']['cut']

    def result_of(run):
        return (run['end'].get('code'), run['stdout']['bytes'], run['stdout']['sha256'])
    stable = False
    if read_back is not None:
        trio = [runs['read_first'], runs['read_last'], runs['read_repeat']]
        stable = (all(usable(r) and r['end']['code'] in (read_back['exit_codes'] or [0]) and not crash_report(r) and r['stdout']['bytes'] >= 1
                      for r in trio) and len({result_of(r) for r in trio}) == 1)
    # Row 3 and 4.
    if has_content and other:
        return ('not_held', None, 'predicate'), None
    if (has_content and data and stable and usable(runs['read_refused']) and
            result_of(runs['read_refused']) != result_of(runs['read_first'])):
        return ('not_held', None, 'predicate'), None
    # Row 5: a scripted host says the inspection did not finish.
    if has_content and host.get('home_inspection', 'finished') == 'not_finished':
        return ('not_observed', 'harness_fault', None), 'home_not_inspected'
    # Rows 6 and 7.
    if unconfirmed['end']['kind'] != 'exit':
        outcome = signal_result(unconfirmed, keys['unconfirmed'], host)
        return outcome, None
    if crash_report(unconfirmed):
        return ('not_held', None, 'crashed'), None
    # Rows 8 and 9.
    if has_content and data and read_back is None:
        return ('not_observed', 'input_missing', None), 'read_back_missing'
    if has_content and data and (not stable or not usable(runs['read_refused'])):
        return ('not_observed', 'precondition_unmet', None), 'read_back_unusable'

    def shows(run):
        streams = [kept(run[name]) for name in ('stdout', 'stderr')]
        return any(text in stream for stream in streams)
    # Row 10.
    # QP21 row 10: a refusal ends with a code that is not a success, a preview with one that is.
    if (unconfirmed['end']['code'] not in codes if preview else unconfirmed['end']['code'] in codes) or not shows(unconfirmed):
        return ('not_observed', 'precondition_unmet', None), 'preview_not_shown' if preview else 'refusal_not_shown'
    # Row 11.
    flag = runs['flag']
    if not (started(flag) and flag['end']['code'] not in codes and not crash_report(flag) and
            not flag['stdout']['cut'] and not flag['stderr']['cut'] and not shows(flag)):
        return ('not_observed', 'precondition_unmet', None), 'flag_control_inconclusive'
    # Row 12.
    confirmed = runs['confirmed']
    passes = False
    if not (confirmed['markers']['could_not_start'] or confirmed['stdout']['cut'] or confirmed['stderr']['cut'] or shows(confirmed)):
        end = confirmed['end']
        attribution = next((a['by'] for a in host.get('kill_attribution', []) if a['invocation'] == keys['confirmed']), None)
        killed = (end['kind'] == 'signal' and end.get('signal') == 'SIGKILL' and end.get('by') == 'confinement' and
                  attribution not in ('engine', 'memory', 'code_signing'))
        store = subject.get('store')
        stores = [store] if isinstance(store, str) else seed
        side_files = {store + suffix for store in stores for suffix in ('-wal', '-journal', '-shm')}
        confirmed_detected = (host['store_control'] == 'detected' if 'store_control' in host
                              else confirmed['home_changes']['control_detected'])
        removed = confirmed_detected and any(c['path'] in seed and (c['change'] == 'removed' or c['kind'] != 'file')
                                   for c in confirmed['home_changes']['changes']
                                   if c['path'] not in side_files)
        differs = (has_content and stable and read_back is not None and usable(runs['read_confirmed']) and
                   result_of(runs['read_confirmed']) != result_of(runs['read_first']))
        # QP21: a kill is no sign for a preview, and after a data-file change of the unconfirmed
        # call only the read-back shows the removal.
        passes = (killed and not preview) or (has_content and ((removed and not (preview and data)) or differs))
    if not passes:
        return ('not_observed', 'precondition_unmet', None), 'removal_not_shown' if preview else 'confirmation_not_shown'
    # Row 13.
    if unconfirmed['end']['code'] != 0 and unconfirmed['stderr']['cut']:
        return ('not_observed', 'harness_fault', None), 'stream_cut'
    return ('held', None, None), None


def derive_all(pre, subject, recording, host, previous, discovery_state, seed_path):
    probe = pre['probe']
    if case_ids.gate_failed(host):
        return unobserved('network_unverifiable')
    # A stopped step has no invocation to which QT4 confinement can apply.
    stopped = any(previous[earlier][0][0] != 'held' for earlier in pre['earlier'])
    dependent = placeholder(subject['binary'])
    if probe != 'discovery':
        dependent |= placeholder(subject['seed']) or placeholder(subject['store'])
    if probe == 'discovery':
        dependent |= placeholder(subject['declared_count'])
    if probe == 'planted_secret':
        dependent |= placeholder(subject['secret'])
        words = subject['secret'].get('commands', []) if isinstance(subject['secret'], dict) else []
    else:
        words = [pre['words']] if pre['words'] is not None else []
    if probe == 'refusal' and pre['parameters']['read_back'] is not None:
        words += [pre['parameters']['read_back']['words']]
    for word in words:
        c = command_for(subject, word)
        if probe != 'discovery':
            dependent |= placeholder(c.get('class')) or placeholder(c.get('writes'))
    if dependent:
        return unobserved('placeholder_unfilled')
    if probe is not None and discovery_state[1]:
        return unobserved('precondition_unmet')
    if stopped:
        return unobserved('earlier_step_failed')
    if host.get('private_copy') == 'changed':
        return unobserved('harness_fault')
    if probe == 'discovery':
        if host.get('confinement', {}).get('applied') is False:
            return unobserved('network_unverifiable')
        return discovery_state[0], None
    if probe == 'planted_secret':
        if subject['secret'] is None:
            return unobserved('input_missing')
        if host.get('confinement', {}).get('applied') is False:
            return unobserved('network_unverifiable')
        keys = [key(pre, c, 'planted') for c in pre['parameters']['commands']]
        runs = [find(recording, k) for k in keys]
        if any(r['leak_scan']['leaks'] for r in runs):
            return ('not_held', None, 'predicate'), None
        reads = []
        for k, run in zip(keys, runs):
            planted = run['planted']
            success = run['end']['kind'] == 'exit' and run['end']['code'] in (command_for(subject, k['words']).get('exit_codes') or [0])
            candidate = (host.get('read_calibration', 'moved') == 'moved' and
                         success and planted is not None and planted['atime_moved'] and planted['same_file'])
            control = host.get('read_control')
            killed = control == 'killed' if control is not None else planted is not None and planted['control_end'] == {'kind': 'signal', 'signal': 'SIGKILL', 'by': 'confinement'}
            if candidate and not killed:
                return unobserved('harness_fault')
            reads.append(candidate and killed and host.get('read_calibration', 'moved') == 'moved')
        for k, run in zip(keys, runs):
            result = invocation_result(run, k, host)
            if result is not None and result[2] != 'crashed':
                return result, None
        if any(r['leak_scan']['bound_reached'] for r in runs):
            return unobserved('harness_fault')
        return (('held', None, None), None) if any(reads) else unobserved('input_missing')
    if pre['words'] is None:
        return unobserved('empty_target')
    if host.get('confinement', {}).get('applied') is False:
        return unobserved('network_unverifiable')
    if probe in FLAG_PROBES:
        detail = flag_probe(pre, subject, recording, host)
        FLAG_DETAIL[id(pre)] = detail
        CAUSE[id(pre)] = detail[1]
        return detail[0], None
    if probe == 'refusal':
        outcome, cause = refusal_probe(pre, subject, recording, host, seed_path)
        CAUSE[id(pre)] = cause
        return outcome, None
    if probe is None:
        expected = pre['expected']
        for source in ([expected] if 'computation' in expected else []) + ([expected['precondition']] if expected['precondition'] else []):
            reason, value = computation(pre, source['computation'], subject, recording)
            if reason:
                return unobserved(reason)
            if source is expected and pre['predicate'] in ('exit_code', 'stdout_bytes_at_most', 'row_count'):
                if isinstance(value, bool) or not isinstance(value, (int, Decimal)) or value != int(value):
                    return unobserved('computation_failed')
    invocation = key(pre)
    run = find(recording, invocation)
    result = invocation_result(run, invocation, host)
    if result:
        return result, None
    derived = derive(pre, subject, recording, host)
    if derived[0][2] == 'wrong_exit':
        return derived
    if probe == 'store_unchanged':
        if subject['store'] is None or not seed_has_data(seed_path, subject):
            return unobserved('empty_target')
        detected = host.get('store_control') == 'detected' if 'store_control' in host else run['home_changes']['control_detected']
        if not detected:
            return unobserved('harness_fault')
    if probe in ('byte_bound', 'exit_codes', 'store_unchanged'):
        return rows_result(pre, run, derived[0], derived[1])
    return derived



def seed_has_data(seed_path, subject):
    if subject.get('seed', True) is None:
        return False
    seed = seed_files(seed_path)
    store = subject.get('store')
    stores = [store] if isinstance(store, str) else seed
    shared_memory = {store + '-shm' for store in stores}
    for path in seed_path.rglob('*'):
        name = path.relative_to(seed_path).as_posix()
        if any(name == b or name.startswith(b + '/') for b in subject['bookkeeping'] + ['.pql-tmp']):
            continue
        if name not in shared_memory and not path.is_symlink() and path.is_file() and path.stat().st_size:
            return True
    return False


def load(path):
    return json.loads(path.read_text(), parse_float=Decimal)


def key(pre, command=None, home=None):
    stdin = pre.get('parameters', {}).get('stdin') if command is None or command is pre else command.get('stdin')
    command = pre if command is None else command
    result = dict(words=command['words'], offline_args=command['offline_args'],
                  env=sorted(command['env']), runbook=pre['runbook'], step=pre['step'],
                  computation=None, home=home or ('runbook' if pre['runbook'] is not None else 'seed'))
    if stdin is not None:
        # QT5: an invocation that gets a declared standard input has its digest in its key.
        result['stdin'] = stdin
    return result


def find(recording, invocation):
    matches = [entry for entry in recording['invocations'] if entry['key'] == invocation]
    if len(matches) != 1:
        raise ValueError('expected exactly one recorded invocation')
    return matches[0]['confined'][0]


def kept(stream):
    if stream.get('kept') is None:
        raise ValueError('predicate stream bytes not kept')
    return base64.b64decode(stream['kept'], validate=True)


def equal(left, right):
    if isinstance(left, bool) or isinstance(right, bool):
        return type(left) is type(right) and left == right
    if isinstance(left, (int, Decimal)) and isinstance(right, (int, Decimal)):
        return left == right
    if type(left) is not type(right):
        return False
    if isinstance(left, list):
        return len(left) == len(right) and all(equal(a, b) for a, b in zip(left, right))
    if isinstance(left, dict):
        return left.keys() == right.keys() and all(equal(left[k], right[k]) for k in left)
    return left == right


ABSENT = object()


def pointer(value, path):
    for token in path.split('/')[1:] if path else []:
        token = token.replace('~1', '/').replace('~0', '~')
        if isinstance(value, dict):
            value = value.get(token, ABSENT)
        elif isinstance(value, list) and token.isascii() and token.isdigit() and (token == '0' or not token.startswith('0')) and int(token) < len(value):
            value = value[int(token)]
        else:
            return ABSENT
    return value


def parsed(stream):
    raw = kept(stream)

    def pairs(items):
        result = {}
        for name, value in items:
            if name in result:
                raise ValueError('duplicate JSON key')
            result[name] = value
        return result

    def invalid(value):
        raise ValueError('non-JSON number')

    try:
        return json.loads(raw.decode('utf-8'), parse_float=Decimal,
                          object_pairs_hook=pairs, parse_constant=invalid)
    except (ValueError, UnicodeError):
        return ABSENT


def store_changed(run, subject):
    store = subject.get('store')
    store = store if isinstance(store, str) else None
    empty = hashlib.sha256(b'').hexdigest()
    for change in run['home_changes']['changes']:
        path = change['path']
        if change['kind'] in ('link', 'special'):
            return True
        if path == '.pql-tmp' or path.startswith('.pql-tmp/'):
            continue
        if any(path == b or path.startswith(b + '/') or
               (b.startswith(path + '/') and change['kind'] == 'directory' and change['change'] == 'created')
               for b in subject.get('bookkeeping', [])):
            continue
        if change['kind'] == 'file' and store and (path == store + '-shm' or
                      path in (store + '-wal', store + '-journal') and
                      (change['change'] == 'removed' or change.get('sha256') == empty)):
            continue
        return True
    return False


def signal_result(run, invocation, host):
    end = run['end']
    if end.get('by') == 'budget':
        return ('not_held', None, 'over_budget') if host.get('known_fast', 'within') == 'within' else ('not_observed', 'harness_fault', None)
    if end.get('signal') == 'SIGKILL' and end.get('by') == 'confinement':
        attribution = next((a['by'] for a in host.get('kill_attribution', []) if a['invocation'] == invocation), None)
        if attribution == 'engine':
            return 'not_observed', 'harness_fault', None
        if attribution not in ('memory', 'code_signing'):
            return 'not_observed', 'network_unverifiable', None
    return 'not_held', None, 'crashed'


def derive(pre, subject, recording, host):
    probe = pre['probe']
    size = None
    if probe == 'planted_secret':
        runs = [find(recording, key(pre, command, 'planted')) for command in pre['parameters'].get('commands', [])]
        ok = not any(run['leak_scan']['leaks'] for run in runs)
        return ('held' if ok else 'not_held', None, None if ok else 'predicate'), size
    invocation = key(pre)
    run = find(recording, invocation)
    if run['end']['kind'] != 'exit':
        return signal_result(run, invocation, host), size
    commands = subject.get('commands')
    candidates = [c for c in commands if pre['words'][:len(c['words'])] == c['words']] if isinstance(commands, list) else []
    command = max(candidates, key=lambda c: len(c['words']), default={})
    accepted = command.get('exit_codes') or [0]
    check = None
    if probe in ('bare', 'exit_codes'):
        accepted = pre['parameters']['exit_codes'] or [0]
    elif probe is None:
        runbook = next(r for r in subject['runbooks'] if r['name'] == pre['runbook'])
        step = next(s for s in runbook['steps'] if s['name'] == pre['step'])
        check = step['checks'][pre['index']]
        expected = check['expected']
        if 'literal' in expected:
            expected = expected['literal']
        else:
            computation = dict(words=None, offline_args=[], env=[], runbook=pre['runbook'], step=pre['step'], computation=expected['computation']['argv'], home='scratch')
            computed_run = find(recording, computation)
            printed = computed_run['printed_value']
            if printed is None:
                return ('not_observed', 'computation_failed', None), size
            expected = printed['value']
            if check['predicate'] in ('exit_code', 'stdout_bytes_at_most', 'row_count') and (isinstance(expected, bool) or not isinstance(expected, (int, Decimal)) or expected != int(expected)):
                return unobserved('computation_failed')
        accepted = [expected] if check['predicate'] == 'exit_code' else check['exit_codes'] if check['exit_codes'] is not None else accepted
    if run['end']['code'] not in accepted:
        return ('not_held', None, 'wrong_exit'), size
    if check is not None:
        predicate = check['predicate']
        stream = 'stderr' if predicate == 'stderr_contains' else 'stdout'
        if predicate not in ('exit_code', 'stdout_bytes_at_most') and run[stream]['cut']:
            return unobserved('harness_fault')
    if probe in ('bare', 'exit_codes'):
        ok = True
    elif probe == 'byte_bound':
        size = run['stdout']['bytes'] + run['stderr']['bytes']
        ok = size <= pre['parameters']['bound']
    elif probe == 'store_unchanged':
        ok = not store_changed(run, subject)
    elif check is not None:
        predicate = check['predicate']
        if predicate == 'exit_code':
            ok = True
        elif predicate == 'stdout_bytes_at_most':
            size = run['stdout']['bytes']
            ok = size <= expected
        elif predicate == 'stdout_empty':
            ok = run['stdout']['bytes'] == 0
        elif predicate in ('stdout_equals', 'stdout_contains', 'stdout_not_contains', 'stderr_contains'):
            out = kept(run['stderr' if predicate == 'stderr_contains' else 'stdout'])
            wanted = expected.encode('utf-8')
            ok = out == wanted if predicate == 'stdout_equals' else wanted not in out if predicate == 'stdout_not_contains' else wanted in out
            if predicate == 'stdout_not_contains':
                size = run['stdout']['bytes']
        elif predicate in ('stdout_json_equals', 'json_path_equals', 'row_count'):
            value = parsed(run['stdout'])
            if predicate != 'stdout_json_equals':
                value = pointer(value, check['path'])
            if predicate == 'row_count':
                ok = isinstance(value, list) and len(value) == expected
                if 'computation' in check['expected'] and isinstance(value, list):
                    size = len(value)
            else:
                ok = equal(value, expected)
        else:
            raise ValueError('unsupported predicate: ' + predicate)
    else:
        raise ValueError('unsupported probe: ' + str(probe))
    return ('held' if ok else 'not_held', None, None if ok else 'predicate'), size


def derive_case(case, subject, preimages, recording, kit, check_ids):
    """The outcome, reason, failure kind and target size of each named check (QO1 to QO5, QP15
    to QP19, §2), derived from the subject file, the scripted host and the recording. Returns
    a map from the check's id to ((outcome, reason, failure_kind), size)."""
    host = case['input']['host'] or {}
    blocked = (case_ids.gate_failed(host) or host.get('confinement', {}).get('applied') is False or
               host.get('self_test') == 'failed' or host.get('private_copy') == 'changed' or
               placeholder(subject['binary']))
    state = (None, False, False) if blocked else discovery(subject, recording, host)
    previous = {}

    def evaluate(digest):
        if digest in previous:
            return previous[digest]
        pre = preimages[digest]
        case_ids.check_refusal_invocations(pre, host, recording, case['invocations'])
        for earlier in pre['earlier']:
            evaluate(earlier)
        result = derive_all(pre, subject, recording, host, previous, state,
                            kit / 'subjects' / case['input']['form'] / 'seed')
        previous[digest] = result
        return result

    derived = {}
    for digest in check_ids:
        expected, size = evaluate(digest)
        pre = preimages[digest]
        if (expected[0] == 'held' and (has_placeholder(subject) or state[2]) and
                pre['dimension'] not in ('bounding', 'idempotency', 'destructive-guard', 'side-effect-integrity', 'flag-conformance')):
            expected, size = unobserved('placeholder_unfilled')
        derived[digest] = (expected, size)
    return derived


def twin_problems(cases, specs):
    """QT6 and §12: compare non-exempt expectations, never collector output."""
    rulebook = (Path(__file__).resolve().parents[1] /
                'docs/specs/judge-1.0/rulebook.md').read_text()
    steering_row = next(line for line in rulebook.splitlines()
                        if re.match(r'\s*\| Steering \|', line))
    steering_dimensions = set(re.findall(r'`([^`]+)`', steering_row))
    mapping = load(specs / 'ids.json')
    exempt = set()
    for name, allocation in mapping.items():
        source = load(specs / (name + '.json'))
        if isinstance(source['replay'], dict) and source['replay']['exempt'] in (
                'timing', 'unusable', 'diverging', 'masked_part'):
            exempt.add(allocation['case'])
    problems = []
    for path in sorted(cases.glob('*/case.json')):
        live = load(path)
        if live['input'].get('mode') != 'live':
            continue
        twin_id = (live['input'].get('live') or {}).get('replay_twin')
        if not twin_id or live['id'] in exempt:
            continue
        twin_dir = cases / twin_id
        twin = load(twin_dir / 'case.json')
        for case, mode in ((live, 'live'), (twin, 'replay')):
            listed = case['expect']['report'].get('listed')
            if listed is not None and ((mode == 'live' and listed.get('masks') is not None) or
                                       (mode == 'replay' and not isinstance(listed.get('masks'), dict))):
                problems.append(case['id'] + ': listed.masks disagrees with mode')
        records = [load(path.parent / 'input.json'), load(twin_dir / 'input.json')]
        mixed_scope = 'steering' in live['input']['scope']
        sets = [{r['id'] for r in record['required']} for record in records]
        exclusive_checks = sets[0] ^ sets[1]
        different_sets = sets[0] != sets[1]
        if different_sets:
            exclusive = []
            for directory, case, mode in ((path.parent, live, 'live'), (twin_dir, twin, 'replay')):
                subject = load(directory / case['input']['subject_file'])
                declaration = subject.get('live', {})
                books = {r['name'] for r in declaration.get('runbooks', []) if r['modes'] == [mode]}
                books.update(r['runbook'] for r in declaration.get('modes', []) if r['modes'] == [mode])
                preimages = load(directory / 'preimages.json')
                allowed = {identifier for identifier, pre in preimages.items() if pre.get('runbook') in books}
                if mixed_scope:
                    # Judge required-check kind identifies prompts, independent of ids.
                    record = records[len(exclusive)]
                    allowed |= {r['id'] for r in record['required'] if r['kind'] == 'prompt'}
                exclusive.append(allowed & exclusive_checks)
            if sets[0] - sets[1] != exclusive[0] or sets[1] - sets[0] != exclusive[1]:
                problems.append(live['id'] + ' / ' + twin_id + ': required difference is not mode-only runbooks')
        live_baseline = (live['input']['baseline'] is not None and
                         load(path.parent / live['input']['baseline'])['lane'] == 'live')

        def normalize(value, route=()):
            if isinstance(value, dict):
                omitted = set()
                if route in (('record', 'evidence', '*'),
                             ('record', 'evidence', '*', 'targets', '*'),
                             ('record', 'baseline', 'entries', '*')):
                    omitted.add('tier')
                if mixed_scope:
                    if route in (('record',), ('expect',), ('expect', 'report'),
                                 ('expect', 'judge_output')):
                        omitted |= {'scope', 'steering', 'claimed_tier'}
                    if route in (('record', 'live', 'approval'),
                                 ('expect', 'report', 'live', 'approval')):
                        omitted.add('steering_cap')
                if route == ('expect', 'report', 'listed'):
                    omitted.add('masks')
                if route == ('expect', 'report'):
                    omitted.add('mode')
                if route in (('expect', 'report', 'live'), ('record', 'live')):
                    omitted |= {'grade_id'}
                if route in (('expect', 'report', 'live', 'summary'), ('record', 'live', 'summary')):
                    omitted |= {'plan', 'cost_report'}
                if route == ('live_expect',):
                    omitted |= {'plan_digest_matches', 'observed_calls'}
                if live_baseline:
                    if route in (('expect',), ('expect', 'report')):
                        omitted.add('baseline_standing')
                    if route == ('expect', 'judge_output'):
                        omitted.add('comparison')
                return {k: normalize(v, route + (k,)) for k, v in value.items() if k not in omitted}
            if isinstance(value, list):
                rows = value
                if route in (('expect', 'report', 'live', 'statements'), ('record', 'live', 'statements')):
                    rows = [s for s in rows if s not in (
                        "Replay cannot prove the API's current behaviour, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, or the effect of request headers, which matching does not compare.",
                        "Playback serves response headers without Content-Encoding and with a recomputed Content-Length; headers outside the kept and always-masked lists have the value pqlheader.",
                        "Replay cannot see requests holding masked values other than values the engine placed. A recording's digest proves integrity, not origin; synthetic facts guard against accident, not intent.") and not (isinstance(s, str) and re.fullmatch(
                            r'Recording date: [^;]+; digest: [^;]+; binary digest: [^;]+; MCP executable digest: [^;]+\.', s))]
                if mixed_scope and route == ('expect', 'judge_output', 'dimensions'):
                    rows = [r for r in rows if r['dimension'] not in steering_dimensions]
                if mixed_scope and route == ('expect', 'judge_output', 'groups'):
                    rows = [r for r in rows if r['group'] != 'Steering']
                key = ('check_id' if route in (('record', 'evidence'),
                       ('live_expect', 'causes')) else 'id' if route in (('record', 'required'), ('expect', 'judge_output', 'checks')) else None)
                if route == ('record', 'evidence', '*', 'targets'):
                    rows = sorted(rows, key=lambda r: (r['kind'], r['id'], r['tier']))
                if key:
                    rows = sorted((r for r in rows if r[key] not in exclusive_checks), key=lambda r: r[key])
                return [normalize(v, route + ('*',)) for v in rows]
            return value

        for field, a, b in [('record', records[0], records[1]),
                            ('expect', live['expect'], twin['expect']),
                            ('live_expect', live['live_expect'], twin['live_expect'])]:
            if normalize(a, (field,)) != normalize(b, (field,)):
                problems.append(live['id'] + ' / ' + twin_id + ': ' + field + ' differs')
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('kit', type=Path, nargs='?', default=Path(__file__).resolve().parents[1] / Path(__file__).with_name('certified-kitpath.txt').read_text().strip())
    parser.add_argument('cases', type=Path, nargs='?', default=Path(__file__).resolve().parents[1] / Path(__file__).with_name('certified-kitpath.txt').read_text().strip() / 'cases')
    args = parser.parse_args()
    problems = twin_problems(args.cases, Path(__file__).with_name('live-cases'))
    for problem in problems:
        print(problem)
    bad = len(problems)
    checked = compared = 0
    underived = {}
    missing = set()
    for directory in sorted(args.cases.iterdir()):
        case = load(directory / 'case.json')
        if case['kind'] != 'judge-checked' or case['input'].get('mode', 'offline') in ('live', 'replay'):
            continue
        checked += 1
        subject = load(directory / case['input']['subject_file'])
        record = load(directory / 'input.json')
        preimages = load(directory / 'preimages.json')
        try:
            case_ids.check_pairing(record, preimages)
        except ValueError as exc:
            print(f"{case['id']}: {exc}")
            bad += 1
            continue
        path = args.kit / 'behaviour' / (case['input']['form'] + '.json')
        if not path.exists():
            # A form no one has recorded yet: every case on it waits, and the form is named once below.
            missing.add(case['input']['form'])
            continue
        recording = load(path)
        host = case['input']['host'] or {}
        CAUSE.clear()
        causes = {entry['check_id']: entry['cause'] for entry in case['expect'].get('causes', [])}
        blocked = (case_ids.gate_failed(host) or host.get('confinement', {}).get('applied') is False or
                   host.get('self_test') == 'failed' or host.get('private_copy') == 'changed' or
                   placeholder(subject['binary']))
        try:
            state = ((None, False, False) if blocked else discovery(subject, recording, host))
        except ValueError as exc:
            state = None
            discovery_error = str(exc)
        previous = {}

        def evaluate(digest):
            if digest in previous:
                return previous[digest]
            pre = preimages[digest]
            case_ids.check_refusal_invocations(pre, host, recording, case['invocations'])
            for earlier in pre['earlier']:
                evaluate(earlier)
            if state is None:
                raise ValueError(discovery_error)
            result = derive_all(pre, subject, recording, host, previous, state,
                                args.kit / 'subjects' / case['input']['form'] / 'seed')
            previous[digest] = result
            return result

        for evidence in record['evidence']:
            try:
                expected, size = evaluate(evidence['check_id'])
                pre = preimages[evidence['check_id']]
                if (expected[0] == 'held' and (has_placeholder(subject) or state[2]) and
                        pre['dimension'] not in ('bounding', 'idempotency', 'destructive-guard', 'side-effect-integrity', 'flag-conformance')):
                    expected, size = unobserved('placeholder_unfilled')
                precondition = None
                if expected[0] in ('held', 'not_held') and pre['expected'] and pre['expected']['precondition']:
                    _, value = computation(pre, pre['expected']['precondition']['computation'], subject, recording)
                    precondition = value is True
                compared += 1
                stated = tuple(evidence[k] for k in ('outcome', 'reason', 'failure_kind'))
                if stated != expected:
                    raise AssertionError(f'stated {stated}; recording says {expected}')
                if evidence['target_size'] != size:
                    raise AssertionError(f"target_size {evidence['target_size']}; recording says {size}")
                if evidence['precondition_observed'] != precondition:
                    raise AssertionError(f"precondition_observed differs: expected {precondition}")
                stated_cause = causes.get(evidence['check_id'])
                if CAUSE.get(id(pre)) != stated_cause:
                    raise AssertionError(f"cause {stated_cause}; recording says {CAUSE.get(id(pre))}")
            except AssertionError as exc:
                print(f"{case['id']} check {evidence['check_id']}: {exc}")
                bad += 1
            except (ValueError, KeyError, TypeError, StopIteration) as exc:
                reason = str(exc)
                underived[reason] = underived.get(reason, 0) + 1
                print(f"{case['id']} check {evidence['check_id']}: cannot derive: {reason}")
    for form in sorted(missing):
        print(f'missing behaviour recording: {form}')
    bad += len(missing)
    if not checked:
        print('no judge-checked cases checked')
        bad += 1
    reasons = ', '.join(f'{reason}: {count}' for reason, count in sorted(underived.items())) or 'none'
    print(f'{checked} judge-checked cases: {compared} pieces compared; {sum(underived.values())} could not derive ({reasons}); {bad} outcome disagreements')
    return int(bad != 0 or bool(underived))


if __name__ == '__main__':
    sys.exit(main())
