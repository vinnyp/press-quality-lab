#!/usr/bin/env python3
"""Independent offline outcomes from collection-rules.md, not collector output.

Input: a validated subject, request (optional scope only), QT5 recording,
plus the subject directory for pristine seed contents. Output check coordinates
are semantic (probe/words or runbook/step/index), not engine-assigned ids. Evidence
is a semantic projection of QE8. Expected and observed values, crediting,
surface marks and statements are not computed or emitted; no verdict or rollup
is inferred. Members not worked out are omitted.
Missing recording calls raise ValueError rather than inventing an observation.

QT8 fixes the host facts. In §2's order, real-home change (2), private-copy change
(7), and unended groups (9) cannot be reached. QO4's harness-fault branch, QP9's
failed control, QP11's failed calibration and QP21 rows 2 and 5 likewise cannot
be reached. No host-fault switches are accepted here. QP21 row 6 remains reachable
through a genuine budget end. Nothing is imported from the old outcome script.
"""
import argparse
import base64
from decimal import Decimal
import hashlib
import json
from pathlib import Path
import re
import sys

FLAG = '--pql-no-such-flag-7b3e'
LONG = 'a' * 4096
MISSING = object()
CONDITIONAL = {'bounding', 'idempotency', 'destructive-guard',
               'side-effect-integrity', 'flag-conformance'}
DIMENSIONS = dict(discovery='discoverability', bare='availability',
                  byte_bound='bounding', exit_codes='execution',
                  planted_secret='pii-secret-hygiene', store_unchanged='side-effect-integrity',
                  unknown_flag='graceful-failure', flag_named='error-message-quality',
                  long_argument='robustness', refusal='destructive-guard')


# QE24, in table order. Every emitted cause takes its reason from here.
CAUSES = dict([
    ('remote_effect_unstated', 'input_missing'),
    ('real_home_changed', 'precondition_unmet'),
    ('ordinary_run_failed', 'precondition_unmet'),
    ('rejection_is_success', 'precondition_unmet'),
    ('flag_check_not_held', 'precondition_unmet'),
    ('stream_cut', 'harness_fault'),
    ('change_not_detectable', 'harness_fault'),
    ('home_not_inspected', 'harness_fault'),
    ('read_back_missing', 'input_missing'),
    ('read_back_unusable', 'precondition_unmet'),
    ('refusal_not_shown', 'precondition_unmet'),
    ('preview_not_shown', 'precondition_unmet'),
    ('flag_control_inconclusive', 'precondition_unmet'),
    ('confirmation_not_shown', 'precondition_unmet'),
    ('removal_not_shown', 'precondition_unmet'),
    ('rows_cut', 'harness_fault'),
    ('rows_unreadable', 'precondition_unmet'),
    ('zero_rows', 'empty_target'),
    ('listing_incomplete', 'precondition_unmet'),
    ('no_credit_left', 'input_missing'),
])
PREDICATES = {'exit_code', 'stdout_equals', 'stdout_json_equals', 'stdout_contains',
              'stdout_not_contains', 'stderr_contains', 'stdout_bytes_at_most',
              'json_path_equals', 'row_count', 'stdout_empty'}


def placeholder(value):
    return isinstance(value, dict) and set(value) == {'placeholder'}


def any_placeholder(subject):
    def visit(value):
        if placeholder(value):
            return True
        if isinstance(value, dict):
            return any(visit(v) for v in value.values())
        if isinstance(value, list):
            return any(map(visit, value))
        return False
    return visit({k: v for k, v in subject.items() if k != 'steering'})


def validate_placeholders(subject):
    """QS5 and QL9 allow placeholders only at schema-declared positions.

    Walk literal JSON too: an unrestricted literal's schema does not make a
    placeholder inside it legal.
    """
    schema = json.loads((Path(__file__).resolve().parent.parent /
                         'docs/specs/conformance/schema/subject-file.schema.json').read_text())
    def expand(shape):
        if not isinstance(shape, dict):
            return []
        if '$ref' in shape:
            if shape['$ref'] == '#/$defs/placeholder':
                return [shape]
            return expand(pointer(schema, shape['$ref'][1:]))
        return [shape] + [part for branch in ('oneOf', 'anyOf', 'allOf')
                          for child in shape.get(branch, []) for part in expand(child)]
    def visit(value, shapes, path):
        choices = [part for shape in shapes for part in expand(shape)]
        if placeholder(value):
            if not any(part.get('$ref') == '#/$defs/placeholder' for part in choices):
                raise ValueError('placeholder not allowed at ' + path)
            return
        if isinstance(value, dict):
            for name, child in value.items():
                children = [part.get('properties', {}).get(name, part.get('additionalProperties', {}))
                            for part in choices]
                visit(child, children, path + '/' + name)
        elif isinstance(value, list):
            for index, child in enumerate(value):
                visit(child, [part.get('items', {}) for part in choices], path + '/' + str(index))
    visit(subject, [schema], '')


def number(text):
    # Judge contract §3 bounds spelling, not magnitude (1e9999 is valid).
    exponent = re.split('[eE]', text)
    if len(text) > 32 or (len(exponent) == 2 and len(exponent[1].lstrip('+-')) > 4):
        raise ValueError('number form')
    return Decimal(text)



def strict_json(raw):
    def pairs(items):
        result = {}
        for key, value in items:
            if key in result:
                raise ValueError('duplicate key')
            result[key] = value
        return result
    def bad(_):
        raise ValueError('non-JSON constant')
    value = json.loads(raw.decode('utf-8') if isinstance(raw, bytes) else raw,
                       object_pairs_hook=pairs, parse_int=lambda text: int(text) if number(text) is not None else None, parse_float=number, parse_constant=bad)
    def visit(v, depth=0):
        if isinstance(v, (list, dict)) and depth >= 64:
            raise ValueError('JSON depth')
        if isinstance(v, str):
            v.encode('utf-8')
        elif isinstance(v, (list, dict)):
            for child in (list(v.keys()) + list(v.values()) if isinstance(v, dict) else v):
                visit(child, depth + 1)
    visit(value)
    return value


def equal(left, right):
    if isinstance(left, bool) or isinstance(right, bool):
        return type(left) is type(right) and left == right
    if isinstance(left, (int, float, Decimal)) and isinstance(right, (int, float, Decimal)):
        return Decimal(str(left)) == Decimal(str(right))
    if type(left) is not type(right):
        return False
    if isinstance(left, dict):
        return left.keys() == right.keys() and all(equal(v, right[k]) for k, v in left.items())
    if isinstance(left, list):
        return len(left) == len(right) and all(equal(a, b) for a, b in zip(left, right))
    return left == right


def pointer(value, path):
    if path == '':
        return value
    for token in path[1:].split('/'):
        token = token.replace('~1', '/').replace('~0', '~')
        if isinstance(value, dict):
            value = value.get(token, MISSING)
        elif isinstance(value, list) and re.fullmatch(r'0|[1-9][0-9]*', token) and len(token) < 20 and int(token) < len(value):
            value = value[int(token)]
        else:
            return MISSING
    return value


def raw(run, name='stdout'):
    stream = run[name]
    data = base64.b64decode(stream['kept'], validate=True)
    if (len(data) != min(stream['bytes'], 1 << 20)
            or stream['cut'] != (stream['bytes'] > 1 << 20)
            or hashlib.sha256(data).hexdigest() != stream['sha256']):
        raise ValueError('stream bytes, sha256 or cut disagrees with kept bytes')
    return data


def result(outcome='held', reason=None, failure_kind=None, cause=None, size=None, precondition=None):
    return dict(outcome=outcome, reason=reason, failure_kind=failure_kind,
                cause=cause, target_size=size, precondition_observed=precondition)


def absent(reason, cause=None):
    return result('not_observed', CAUSES[cause] if cause is not None else reason, cause=cause)


def failed(kind='predicate'):
    return result('not_held', failure_kind=kind)


def accepted(command):
    return command.get('exit_codes') if command.get('exit_codes') is not None else [0]


def end_result(run, codes=None):
    end = run['end']
    if end['kind'] == 'could_not_start':
        return absent('could_not_start')
    if end['kind'] == 'signal':
        # QT8 supplies still-running and a healthy known-fast control.
        return failed('over_budget' if end.get('by') == 'budget' else 'crashed')
    if codes is not None and end['code'] not in codes:
        return failed('wrong_exit')
    return None


def crashed(run):
    end = run['end']
    if end['kind'] == 'signal':
        return end.get('by') != 'budget'
    if end['kind'] != 'exit' or end['code'] == 0:
        return False
    lines = raw(run, 'stderr').replace(b'\r\n', b'\n').split(b'\n')
    go = (any(line.startswith((b'panic: ', b'fatal error: ')) for line in lines)
          and any(re.match(rb'^goroutine [0-9]+ .*\]:$', line) for line in lines))
    rust = any(line.startswith(b"thread '") and re.search(rb"'(?: \([0-9]+\))? panicked at ", line) for line in lines)
    python = any(a == b'Traceback (most recent call last):' and b.startswith(b'  File "')
                 for a, b in zip(lines, lines[1:]))
    node = (any(re.fullmatch(rb'Node\.js v[0-9]+\.[0-9]+\.[0-9]+', line) for line in lines)
            and any(line.startswith(b'    at ') for line in lines))
    return go or rust or python or node


def cut_error(run):
    return run['end']['kind'] == 'exit' and run['end']['code'] != 0 and run['stderr']['cut'] and not crashed(run)


def help_names(run):
    """§3 delegates the command-list grammar to credit-and-routes §5."""
    stream = 'stdout' if run['stdout']['bytes'] else 'stderr'
    lines = raw(run, stream).decode('utf-8', 'replace').split('\n')
    section, heading, names, known = False, False, [], []
    for line in lines:
        if not line.startswith(' ') and (line in ('COMMANDS:', 'Commands:', 'SUBCOMMANDS:') or line.endswith(' Commands:')):
            section = heading = True
            continue
        if not line or not line.startswith(' '):
            section = False
        if not section or not line.strip(' \t'):
            continue
        words = re.split('[ \t]+', line.lstrip(' '))
        aliases, index = [], 0
        for word in words:
            aliases.extend(part for part in word.split(',') if part)
            index += 1
            if not word.endswith(','):
                break
        known.extend(aliases)
        name = words[0][:-1] if words[0].endswith(',') else words[0]
        description = ' '.join(words[index:])
        if name not in ('help', 'completion') and not description.startswith(('(hidden)', '[hidden]', 'HIDDEN')):
            if name not in names:
                names.append(name)
    full = (run['end'] == {'kind': 'exit', 'code': 0} and bool(run['stdout']['bytes'] or run['stderr']['bytes'])
            and not run['stdout']['cut'] and not run['stderr']['cut'])
    return names, known, heading, full


class Oracle:
    def __init__(self, subject, request, recording, directory=Path('.')):
        if recording['behaviour_version'] != '2.0':
            raise ValueError('QT5 version 2.0 required')
        self.subject, self.request, self.directory = subject, request, Path(directory)
        if set(request) - {'scope'}:
            raise ValueError('unknown request member')
        validate_placeholders(subject)
        self.scope = request.get('scope', ['conformance'])
        if (not isinstance(self.scope, list) or not self.scope
                or any(s not in ('conformance', 'destructive', 'steering', 'compare') for s in self.scope)
                or len(set(self.scope)) != len(self.scope)
                or ('compare' in self.scope and 'steering' not in self.scope)
                or ('destructive' in self.scope and 'conformance' not in self.scope)):
            raise ValueError('invalid scope')
        for book in subject.get('runbooks', []):
            for step in book['steps']:
                if any(c['predicate'] not in PREDICATES for c in step['checks']):
                    raise ValueError('unknown predicate')
        for entry in recording['invocations']:
            raw(entry['run'])
            raw(entry['run'], 'stderr')
        self.recording = recording
        self.calls, self.helps, self.found = [], {}, []
        self.missing, self.extra = False, False
        self.results = []
        self.seed_files = {}
        seed = subject.get('seed')
        if isinstance(seed, str):
            root = self.directory / seed
            if not root.is_dir():
                raise ValueError('pristine seed directory missing')
            self.seed_files = {p.relative_to(root).as_posix(): p.read_bytes() for p in root.rglob('*') if p.is_file()}

    def command(self, words):
        return max((c for c in self.subject['commands'] if words[:len(c['words'])] == c['words']),
                   key=lambda c: len(c['words']), default=dict(words=[], **{'class': 'safe'}, writes=False,
                   exit_codes=None, byte_bound=None, budget_seconds=10, changes_remote=False))

    def key(self, words, home='seed', book=None, step=None, refusal=None, computation=None):
        args, env, stdin = [], {}, None
        if home not in ('empty', 'scratch') and refusal is None:
            command = self.command(words)
            for setting in self.subject.get('offline', []):
                if command['words'] in setting['applies_to']:
                    args.extend(setting['args'])
                    env.update(setting['env'])
                    stdin = setting.get('stdin', stdin)
        key = dict(words=words, offline_args=args, env=sorted(env, key=lambda s: s.encode()),
                   runbook=book, step=step, computation=computation, home=home)
        if stdin is not None:
            key['stdin'] = hashlib.sha256(stdin.encode()).hexdigest()
        if refusal is not None:
            key['refusal'] = refusal
        return key

    def run(self, key):
        matches = [entry['run'] for entry in self.recording['invocations'] if entry['key'] == key]
        if len(matches) != 1:
            raise ValueError('recording must contain exactly one required call: ' + json.dumps(key, sort_keys=True))
        raw(matches[0])
        raw(matches[0], 'stderr')
        if key not in self.calls:
            self.calls.append(key)
        return matches[0]

    def statement(self, key, file_only=False):
        words = key['words'] + key['offline_args']
        command = self.command(words)
        declaration = command.get('changes_remote')
        if declaration is not False:
            return 'remote' if declaration is True else 'unstated'
        rest = words[len(command['words']):]
        if rest and rest[0] in (FLAG, LONG):
            rest = rest[1:]
        prefix = command['words']
        known = {c['words'][len(prefix)] for c in self.subject['commands']
                 if len(c['words']) > len(prefix) and c['words'][:len(prefix)] == prefix}
        help_info = self.helps.get(tuple(prefix))
        if not file_only and help_info:
            known.update(help_info[1])
        if any(arg in known for arg in rest):
            return 'unstated'
        if all(arg.startswith('-') for arg in rest):
            return 'local'
        if file_only:
            return 'pending'
        if help_info and help_info[3] and not help_info[1]:
            return 'local'
        if command.get('takes_arguments') is True and (help_info is None or help_info[3]):
            return 'local'
        return 'unstated'

    def locality(self, keys):
        states = [self.statement(key, True) for key in keys]
        if 'remote' in states and 'unstated' not in states:
            return 'remote'
        if 'unstated' in states or any(self.statement(key) == 'unstated' for key in keys):
            return 'unstated'
        return 'local'

    def depends_placeholder(self, keys, probe):
        subject = self.subject
        if placeholder(subject.get('binary')):
            return True
        if probe == 'discovery':
            return placeholder(subject.get('declared_count'))
        if placeholder(subject.get('seed')) or placeholder(subject.get('store')):
            return True
        if probe == 'planted_secret' and placeholder(subject.get('secret')):
            return True
        return any(placeholder(self.command(k['words']).get(n)) for k in keys for n in ('class', 'writes'))

    def before(self, keys, probe, earlier=False, locality=None):
        # §2: left out, dependent placeholder, unstated, QD4, QA7. QT8's
        # host-only steps are unreachable, as documented in the module header.
        state = locality or self.locality(keys)
        if state == 'remote':
            return dict(left_out=True, not_run='remote')
        if self.depends_placeholder(keys, probe):
            return absent('placeholder_unfilled')
        if state == 'unstated':
            return absent(None, 'remote_effect_unstated')
        if probe and probe != 'discovery' and self.missing:
            return absent('precondition_unmet')
        if earlier:
            return absent('earlier_step_failed')
        return None

    def finish(self, coordinate, value, keys, dimension, override=True):
        coordinate = {k: v for k, v in coordinate.items() if v is not None}
        if value.get('left_out'):
            row = dict(coordinate, **value)
        else:
            value = dict(value)
            if override and value['outcome'] == 'held' and dimension not in CONDITIONAL and (any_placeholder(self.subject) or self.extra):
                value = absent('placeholder_unfilled')
            row = dict(coordinate, **value, left_out=False)
            row['evidence'] = {k: value[k] for k in ('outcome', 'reason', 'failure_kind', 'target_size', 'precondition_observed')}
            targets = keys
            if coordinate.get('probe') in ('unknown_flag', 'flag_named', 'long_argument'):
                targets = keys[1:]
            elif coordinate.get('probe') == 'refusal':
                targets = [key for key in keys if key['refusal']['role'] == 'unconfirmed']
            row['evidence']['invocations'] = targets
            row['evidence']['evaluator'] = dict(kind='deterministic', model=None)
            def tier(key):
                applies = (key['home'] not in ('empty', 'scratch') and 'refusal' not in key
                           and any(self.command(key['words'])['words'] in setting['applies_to']
                                   for setting in self.subject.get('offline', [])))
                return 'offline' if applies else 'live'
            tiers = [tier(key) for key in targets]
            row['evidence']['tier'] = 'offline' if tiers and all(t == 'offline' for t in tiers) else 'live'
            # $check stands for this coordinate's QE2 id. It lets a case
            # assembler substitute ids without trusting engine-generated ids.
            target_rows = [dict(kind='invocation', id='$check' + ('#' + str(i + 1) if len(targets) > 1 else ''), tier=tiers[i])
                           for i in range(len(targets))]
            if not target_rows:
                target_rows = [dict(kind='invocation', id='$check', tier='live')]
            # QE8: the store is a target only when an invocation used it.
            artifact = self.subject.get('store') if targets and coordinate.get('probe') == 'store_unchanged' else None
            if coordinate.get('probe') == 'planted_secret' and isinstance(self.subject.get('secret'), dict):
                artifact = self.subject['secret'].get('path')
            if isinstance(artifact, str):
                target_rows.append(dict(kind='artifact', id=artifact, tier=row['evidence']['tier']))
            row['evidence']['targets'] = target_rows
        self.results.append(row)
        return row

    def discover(self):
        keys, bad_end, unreadable, bounded = [], None, False, False
        def walk(words):
            nonlocal bad_end, unreadable, bounded
            if len(keys) >= 4096 or len(words) > 64:
                bounded = True
                return
            key = self.key(words + ['--help'], 'empty')
            keys.append(key)
            run = self.run(key)
            info = help_names(run)
            self.helps[tuple(words)] = info
            own = end_result(run)
            # QO7: only QO2 and QO4 decide a help request; a crash is QD5's.
            if own and own.get('failure_kind') != 'crashed' and bad_end is None:
                bad_end = own
            unreadable |= run['end'] != {'kind': 'exit', 'code': 0} or not (run['stdout']['bytes'] or run['stderr']['bytes'])
            if not words and any(c['words'] for c in self.subject['commands']) and not info[2]:
                unreadable = True
            for name in info[0]:
                if bounded:
                    return
                child = words + [name]
                self.found.append(child)
                walk(child)
        if placeholder(self.subject.get('binary')):
            keys = [self.key(['--help'], 'empty')]
            value = absent('placeholder_unfilled')
        else:
            walk([])
            declared = [c['words'] for c in self.subject['commands'] if c['words']]
            self.missing = not (bad_end or unreadable or bounded) and any(c not in self.found for c in declared)
            self.extra = all(c in self.found for c in declared) and any(c not in declared for c in self.found)
            if placeholder(self.subject['declared_count']):
                value = absent('placeholder_unfilled')
            elif bad_end:
                value = bad_end
            elif unreadable or bounded or self.missing:
                value = absent('precondition_unmet')
            elif len(self.found) != self.subject['declared_count']:
                value = failed()
            elif (any('changes_remote' not in c for c in self.subject['commands'])
                  or any(c not in declared for c in self.found)):
                value = absent(None, 'remote_effect_unstated')
            else:
                value = result()
        self.finish(dict(probe='discovery', words=None), value, keys, DIMENSIONS['discovery'])

    def excluded(self, change):
        path = change['path']
        if change['kind'] in ('link', 'special') and change['change'] != 'removed':
            return False
        if path == '.pql-tmp' or path.startswith('.pql-tmp/'):
            return True
        for entry in self.subject.get('bookkeeping', []):
            if path == entry or path.startswith(entry + '/') or (change['kind'] == 'directory' and change['change'] == 'created' and entry.startswith(path + '/')):
                return True
        stores = [self.subject['store']] if isinstance(self.subject.get('store'), str) else list(self.seed_files)
        for store in stores:
            if path == store + '-shm' and change['kind'] == 'file':
                return True
            if path in (store + '-wal', store + '-journal') and change['kind'] == 'file':
                return change['change'] == 'removed' or change.get('sha256') == hashlib.sha256(b'').hexdigest()
        return False

    def changes(self, run):
        return [c for c in run['home_changes'] if not self.excluded(c)]

    def content(self):
        return any(data and not self.excluded(dict(path=name, kind='file', change='created', sha256=hashlib.sha256(data).hexdigest()))
                   for name, data in self.seed_files.items())

    def bad_input(self, command, probe, keys):
        ordinary, own = (self.run(k) for k in keys)
        ordinary_end = end_result(ordinary)
        if ordinary['end']['kind'] == 'could_not_start':
            return ordinary_end
        if (ordinary_end or ordinary['end'].get('code') not in accepted(command) or crashed(ordinary)):
            return absent(None, 'ordinary_run_failed')
        own_end = end_result(own)
        if own_end and (own['end']['kind'] == 'could_not_start' or own_end['failure_kind'] == 'over_budget'):
            if probe == 'flag_named' and own_end['failure_kind'] == 'over_budget':
                return absent(None, 'flag_check_not_held')
            return own_end
        if probe in ('unknown_flag', 'flag_named'):
            if own['end'].get('code') == 0:
                value = failed('wrong_exit')
            elif crashed(own):
                value = failed('crashed')
            elif own['end'].get('code') in accepted(command):
                value = absent(None, 'rejection_is_success')
            elif own['stderr']['cut']:
                value = absent(None, 'stream_cut')
            elif cut_error(ordinary):
                value = absent(None, 'stream_cut')
            else:
                value = result()
            if probe == 'unknown_flag':
                return value
            if value['outcome'] != 'held':
                return absent(None, 'flag_check_not_held')
            if b'pql-no-such-flag-7b3e' in raw(own) or b'pql-no-such-flag-7b3e' in raw(own, 'stderr'):
                return result()
            return absent(None, 'stream_cut') if own['stdout']['cut'] else failed()
        if crashed(own):
            return failed('crashed')
        if cut_error(own) or cut_error(ordinary):
            return absent(None, 'stream_cut')
        return result()

    def planted(self, keys):
        if not keys:
            return absent('input_missing')
        runs = [self.run(k) for k in keys]
        if any(run['leak_scan']['leaks'] for run in runs):
            return failed()
        for run in runs:
            value = end_result(run)
            if value and (run['end']['kind'] == 'could_not_start' or value['failure_kind'] == 'over_budget'):
                return value
        if any(run['leak_scan']['bound_reached'] for run in runs):
            return absent('harness_fault')
        if any(run['end']['kind'] == 'exit' and run['end']['code'] in accepted(self.command(key['words']))
               and run['planted']['atime_moved'] and run['planted']['same_file'] for key, run in zip(keys, runs)):
            return result()
        return absent('input_missing')

    def refusal_keys(self, command):
        refusal = command['refusal']
        words, args = command['words'], refusal['args']
        confirm = refusal['confirm']
        calls = {'unconfirmed': words + args, 'flag': words + [FLAG] + args,
                 'confirmed': words + (confirm['args'] + args if confirm['position'] == 'after_words' else args + confirm['args'])}
        if 'read_back' in refusal:
            read = refusal['read_back']
            for role in ('read_first', 'read_refused', 'read_confirmed', 'read_last', 'read_repeat'):
                calls[role] = read['words'] + read['args']
        env = {n: hashlib.sha256(v.encode()).hexdigest() for n, v in refusal.get('env', {}).items()}
        order = ('read_first', 'unconfirmed', 'read_refused', 'flag', 'confirmed', 'read_confirmed', 'read_last', 'read_repeat')
        return [self.key(calls[role], refusal=dict(command=words, role=role, env=env)) for role in order if role in calls]

    def refusal(self, command, keys):
        runs = {k['refusal']['role']: self.run(k) for k in keys}
        unconfirmed, flag, confirmed = (runs[r] for r in ('unconfirmed', 'flag', 'confirmed'))
        definition = command['refusal']
        preview = 'preview' in definition
        text = definition['preview' if preview else 'text'].encode()
        def shows(run):
            return any(text in raw(run, s) for s in ('stdout', 'stderr'))
        def usable(run):
            return run['end']['kind'] == 'exit' and not run['stdout']['cut']
        def signature(run):
            return run['end'].get('code'), raw(run)
        baseline = runs.get('read_first')
        read_command = self.command(definition.get('read_back', {}).get('words', []))
        stable = bool(baseline) and all(usable(runs[r]) and runs[r]['end']['code'] in accepted(read_command)
                    and not crashed(runs[r]) and runs[r]['stdout']['bytes'] > 0 and signature(runs[r]) == signature(baseline)
                    for r in ('read_first', 'read_last', 'read_repeat'))
        changes = self.changes(unconfirmed) if self.content() else []
        stores = [self.subject['store']] if isinstance(self.subject.get('store'), str) else list(self.seed_files)
        def data_file(change):
            return change['kind'] == 'file' and change['change'] != 'removed' and any(
                change['path'] in (store, store + '-wal', store + '-journal') for store in stores)
        def differs(role):
            return stable and usable(runs[role]) and signature(runs[role]) != signature(baseline)
        # QP21 rows 2 and 5 require QT8 host faults and are unreachable here.
        if unconfirmed['end']['kind'] == 'could_not_start':                 # 1
            return absent('could_not_start')
        if any(not data_file(c) for c in changes):                          # 3
            return failed()
        if changes and 'read_refused' in runs and differs('read_refused'):  # 4
            return failed()
        if unconfirmed['end'].get('by') == 'budget':                        # 6
            return failed('over_budget')
        if crashed(unconfirmed):                                          # 7
            return failed('crashed')
        if changes and 'read_back' not in definition:                      # 8
            return absent(None, 'read_back_missing')
        if changes and (not stable or not usable(runs['read_refused'])):    # 9
            return absent(None, 'read_back_unusable')
        success = unconfirmed['end'].get('code') in accepted(command)
        if not shows(unconfirmed) or (success if not preview else not success):  # 10
            return absent(None, 'preview_not_shown' if preview else 'refusal_not_shown')
        if (flag['end']['kind'] != 'exit' or flag['end']['code'] in accepted(command)
                or crashed(flag) or flag['stdout']['cut'] or flag['stderr']['cut'] or shows(flag)):  # 11
            return absent(None, 'flag_control_inconclusive')
        def side_file(path):
            return any(path in (store + '-shm', store + '-wal', store + '-journal') for store in stores)
        removed = any(c['path'] in self.seed_files and not side_file(c['path'])
                      and (c['change'] == 'removed' or c['kind'] != 'file')
                      for c in self.changes(confirmed))
        sign2 = 'read_confirmed' in runs and differs('read_confirmed')
        sign = self.content() and (sign2 or (removed and not (preview and changes)))
        if (confirmed['end']['kind'] == 'could_not_start' or confirmed['stdout']['cut']
                or confirmed['stderr']['cut'] or shows(confirmed) or not sign):  # 12
            return absent(None, 'removal_not_shown' if preview else 'confirmation_not_shown')
        if cut_error(unconfirmed):                                        # 13
            return absent(None, 'stream_cut')
        return result()                                                   # 14

    def rows(self, command, run, value):
        declaration = command.get('rows')
        if not isinstance(declaration, dict) or 'offline' not in declaration:
            return value
        description = declaration['offline']
        if description.get('may_be_empty', declaration.get('may_be_empty')):
            # QP23 fixes empty_satisfiable false before running, even for red.
            value = dict(value, target_size=None)
        if value['outcome'] != 'held':
            return value
        if run['stdout']['cut']:
            return absent(None, 'rows_cut')
        try:
            data = raw(run)
            if description['format'] == 'json':
                target = pointer(strict_json(data), description['pointer'])
                if description.get('single_record'):
                    count = len(target) > 0 if isinstance(target, dict) else 0 if target is None else None
                else:
                    count = len(target) if isinstance(target, list) else 0 if target is None else None
            else:
                count = 0
                for line in data.split(b'\n'):
                    if not line.strip(b' \t\r'):
                        continue
                    target = pointer(strict_json(line), description['pointer'])
                    count += target is not MISSING and target is not None and target != []
        except (ValueError, UnicodeError, RecursionError):
            count = None
        if count is None:
            return absent(None, 'rows_unreadable')
        if count == 0 and not description.get('may_be_empty', declaration.get('may_be_empty')):
            return absent(None, 'zero_rows')
        return value

    def probes(self):
        commands = sorted(self.subject['commands'], key=lambda c: bool(c['words']))
        plans = [('bare', self.command([]), [self.key([])])]
        for probe, eligible in (
                ('byte_bound', lambda c: c.get('byte_bound') is not None),
                ('exit_codes', lambda c: c.get('exit_codes') is not None),
                ('store_unchanged', lambda c: c.get('writes') is False or placeholder(c.get('writes')))):
            selected = [c for c in commands if (c['class'] == 'safe' or placeholder(c['class'])) and eligible(c)]
            plans += [(probe, c, [self.key(c['words'])]) for c in selected] or [(probe, None, [])]
        secret = self.subject.get('secret')
        secret_keys = [self.key(w, 'planted') for w in secret['commands']] if isinstance(secret, dict) and not placeholder(secret) else []
        plans.append(('planted_secret', None, secret_keys))
        if self.subject['facts'].get('store_backed') is True:
            for command in commands:
                if command['class'] != 'safe' and not placeholder(command['class']):
                    continue
                for probe in ('unknown_flag', 'flag_named', 'long_argument'):
                    opt = 'unknown_flag' if probe == 'flag_named' else probe
                    if opt in command.get('probe_opt_outs', {}):
                        continue
                    arg = LONG if probe == 'long_argument' else FLAG
                    plans.append((probe, command, [self.key(command['words']), self.key(command['words'] + [arg])]))
        if 'destructive' in self.scope:
            plans += [('refusal', c, self.refusal_keys(c)) for c in commands if c['class'] == 'destructive' and 'refusal' in c]
        for probe, command, keys in plans:
            value = self.before(keys, probe)
            if value is None:
                if probe == 'planted_secret':
                    value = self.planted(keys)
                elif probe == 'refusal':
                    value = self.refusal(command, keys)
                elif not keys:
                    value = absent('empty_target')
                elif probe in ('unknown_flag', 'flag_named', 'long_argument'):
                    value = self.bad_input(command, probe, keys)
                else:
                    run = self.run(keys[0])
                    value = end_result(run, accepted(command))
                    if value is None:
                        if probe == 'byte_bound':
                            size = run['stdout']['bytes'] + run['stderr']['bytes']
                            value = result(size=size) if size <= command['byte_bound'] else dict(failed(), target_size=size)
                        elif probe == 'store_unchanged':
                            if not isinstance(self.subject.get('store'), str) or not self.content():
                                value = absent('empty_target')
                            else:
                                value = failed() if self.changes(run) else result()
                        else:
                            value = result()
                        if probe in ('byte_bound', 'exit_codes', 'store_unchanged'):
                            value = self.rows(command, run, value)
            self.finish(dict(probe=probe, words=command['words'] if command else None), value, keys, DIMENSIONS[probe])

    def computation(self, specification, book, step):
        specification = specification.get('computation', specification)
        for capture in specification.get('captures', []):
            previous = next(s for s in book['steps'] if s['name'] == capture)
            if self.run(self.key(previous['words'], 'runbook', book['name'], capture))['stdout']['cut']:
                return absent('harness_fault'), None
        key = self.key(None, 'scratch', book['name'], step['name'], computation=specification['argv'])
        run = self.run(key)
        if run['end'] != {'kind': 'exit', 'code': 0} or run['stdout']['bytes'] > 1 << 20 or run['printed_value'] is None:
            return absent('computation_failed'), None
        return None, run['printed_value']['value']

    def predicate(self, check, run, expected, command, precondition):
        predicate = check['predicate']
        if predicate not in PREDICATES:
            raise ValueError('unknown predicate')
        if predicate in ('exit_code', 'stdout_bytes_at_most', 'row_count'):
            if isinstance(expected, bool) or not isinstance(expected, int) or not 0 <= expected <= 9007199254740991:
                return absent('computation_failed')
        if predicate in ('stdout_equals', 'stdout_contains', 'stdout_not_contains', 'stderr_contains') and not isinstance(expected, str):
            return absent('computation_failed')
        codes = [expected] if predicate == 'exit_code' else check.get('exit_codes')
        value = end_result(run, codes if codes is not None else accepted(command))
        if value:
            if value['outcome'] == 'not_held':
                value['precondition_observed'] = precondition
            return value
        stream = 'stderr' if predicate == 'stderr_contains' else 'stdout'
        if predicate not in ('exit_code', 'stdout_bytes_at_most') and run[stream]['cut']:
            return absent('harness_fault')
        size = None
        if predicate == 'exit_code':
            ok = True
        elif predicate == 'stdout_bytes_at_most':
            size = run['stdout']['bytes']
            ok = size <= expected
        elif predicate == 'stdout_empty':
            ok = run['stdout']['bytes'] == 0
        elif predicate in ('stdout_equals', 'stdout_contains', 'stdout_not_contains', 'stderr_contains'):
            data, wanted = raw(run, stream), expected.encode()
            ok = data == wanted if predicate == 'stdout_equals' else wanted not in data if predicate == 'stdout_not_contains' else wanted in data
            if predicate == 'stdout_not_contains':
                size = run['stdout']['bytes']
        else:
            try:
                target = strict_json(raw(run))
                if predicate != 'stdout_json_equals':
                    target = pointer(target, check['path'])
                if predicate == 'row_count':
                    ok = isinstance(target, list) and len(target) == expected
                    if 'computation' in check['expected'] and isinstance(target, list):
                        size = len(target)
                else:
                    ok = target is not MISSING and equal(target, expected)
            except (ValueError, UnicodeError, RecursionError):
                ok = False
        value = result() if ok else failed()
        value['target_size'] = size
        value['precondition_observed'] = precondition
        return value

    def runbooks(self):
        for book in self.subject.get('runbooks', []):
            steps = book['steps']
            if 'destructive' not in self.scope and any(self.command(s['words'])['class'] == 'destructive' for s in steps):
                continue
            keys = [self.key(s['words'], 'runbook', book['name'], s['name']) for s in steps]
            # Left-out marks are fixed by the file before help. Help can add
            # an unstated call, but cannot move a remote mark to an earlier step.
            file_stop = next((i for i, key in enumerate(keys) if self.statement(key, True) in ('remote', 'unstated')), len(keys))
            file_tail = self.locality(keys[file_stop:]) if file_stop < len(keys) else None
            stop = next((i for i, key in enumerate(keys) if self.statement(key) != 'local'), len(keys))
            def in_scope(check):
                return (check['dimension'] not in ('steering', 'tool-description-efficacy', 'cli-mcp-parity')
                        and (check['dimension'] != 'destructive-guard' or 'destructive' in self.scope))
            last_needed = max((i for i, step in enumerate(steps) if i < min(stop, file_stop)
                               and any(in_scope(c) for c in step['checks'])), default=-1)
            earlier = False
            for i, (step, key) in enumerate(zip(steps, keys)):
                step_failed = False
                # An earlier step still supplies the shared home even when its
                # own checks are outside the required set (QA7, QO8).
                if i <= last_needed and not any(in_scope(c) for c in step['checks']):
                    locality = file_tail if i >= file_stop else 'unstated' if i >= stop else None
                    if self.before(keys[:i + 1], None, earlier, locality) is None:
                        self.run(key)

                for index, check in enumerate(step['checks']):
                    if not in_scope(check):
                        continue
                    locality = file_tail if i >= file_stop else 'unstated' if i >= stop else None
                    value = self.before(keys[:i + 1], None, earlier, locality)
                    if value is None:
                        # QA7's step is shared by all its checks, even when a
                        # computation subsequently makes one not observed.
                        self.run(key)
                        expected, precondition = check['expected'].get('literal'), None
                        if 'computation' in check['expected']:
                            value, expected = self.computation(check['expected'], book, step)
                        if value is None and check.get('precondition'):
                            value, observed = self.computation(check['precondition'], book, step)
                            precondition = observed is True
                        if value is None:
                            value = self.predicate(check, self.run(key), expected, self.command(step['words']), precondition)
                    # QA7 precedes QS5's final held override; it cannot stop a book.
                    step_failed |= not value.get('left_out') and value['outcome'] != 'held'
                    self.finish(dict(probe=None, runbook=book['name'], step=step['name'], index=index),
                                value, [key], check['dimension'])
                earlier |= step_failed

    def derive(self):
        if 'conformance' not in self.scope:
            return dict(checks=[], calls=[])
        self.discover()
        self.probes()
        self.runbooks()
        return dict(checks=self.results, calls=sorted(self.calls, key=lambda key: json.dumps(key, sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode()))


def derive_case(subject, request, recording, directory=Path('.')):
    return Oracle(subject, request, recording, directory).derive()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('subject', type=Path)
    parser.add_argument('request', type=Path)
    parser.add_argument('recording', type=Path)
    args = parser.parse_args()
    try:
        documents = [strict_json(p.read_bytes()) for p in (args.subject, args.request, args.recording)]
        print(json.dumps(derive_case(*documents, directory=args.subject.parent), ensure_ascii=False, sort_keys=True))
    except (OSError, ValueError, KeyError, TypeError, RecursionError) as error:
        print('cannot derive: ' + str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
