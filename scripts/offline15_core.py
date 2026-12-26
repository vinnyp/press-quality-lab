"""The derivation behind the offline cases of collection 1.5.

A case is built from a subject file, a scripted host, a scope and a recording of what the
form's runs did. The required set follows QP1 and QE2, the outcomes follow the clauses of
`collection-rules.md` as `check-case-outcomes.py` applies them, and the judge decides the
verdict. Nothing here runs a subject or a collector.
"""
import base64
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess

SCRIPTS = Path(__file__).resolve().parent
ROOT = SCRIPTS.parent
KIT = ROOT / SCRIPTS.joinpath('kitpath.txt').read_text().strip()
FLAG = '--pql-no-such-flag-7b3e'


def _load(name, file):
    spec = importlib.util.spec_from_file_location(name, SCRIPTS / file)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ids = _load('collection_ids', 'collection_ids.py')
cid = _load('case_ids', 'check-case-ids.py')
oc = _load('case_outcomes', 'check-case-outcomes.py')

DIMENSION = {'discovery': 'discoverability', 'bare': 'availability', 'byte_bound': 'bounding',
             'exit_codes': 'execution', 'planted_secret': 'pii-secret-hygiene',
             'store_unchanged': 'side-effect-integrity', 'unknown_flag': 'graceful-failure',
             'flag_named': 'error-message-quality', 'long_argument': 'robustness',
             'refusal': 'destructive-guard'}
ROW_PROBES = ('byte_bound', 'exit_codes', 'store_unchanged')


def sha(data):
    return hashlib.sha256(data).hexdigest()


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')


def stream(data):
    return {'bytes': len(data), 'cut': False, 'head': data[:65536].decode('utf-8', 'replace'),
            'kept': base64.b64encode(data).decode(), 'sha256': sha(data)}


def make_run(code=0, out=b'', err=b'', changes=(), control=None, end=None, planted=None):
    """One confined run, as a recording holds it (QT5)."""
    return {'decoys': [], 'end': end or {'code': code, 'kind': 'exit'},
            'home_changes': {'changes': list(changes), 'control_detected': control},
            'leak_scan': {'bound_reached': False, 'leaks': []},
            'markers': {'confinement': True, 'could_not_start': False},
            'planted': planted, 'printed_value': None, 'stderr': stream(err), 'stdout': stream(out)}


KILLED = {'by': 'confinement', 'kind': 'signal', 'signal': 'SIGKILL'}


class Recording:
    """The runs of a form, found by invocation key (QT5)."""

    def __init__(self, base=None):
        self.invocations = copy.deepcopy(base['invocations']) if base else []

    def find(self, key):
        found = [e for e in self.invocations if e['key'] == key]
        return found[0] if len(found) == 1 else None

    def put(self, key, run):
        entry = self.find(key)
        if entry is None:
            self.invocations.append({'key': key, 'confined': [run]})
        else:
            entry['confined'] = [run]

    def get(self, key):
        return self.find(key)['confined'][0]

    def as_dict(self):
        return {'invocations': self.invocations}


def load_recording(form):
    return Recording(json.loads((KIT / 'behaviour' / (form + '.json')).read_bytes()))


# --- the required set (QP1, QE2, QE7) -----------------------------------------------

def settings(subject, words):
    return [s for s in subject['offline'] if words in s['applies_to']]


def invocation_of(subject, words):
    """The offline arguments, environment and stdin digest an invocation of a command gets (QS7)."""
    applying = settings(subject, words)
    args = [a for s in applying for a in s['args']]
    env = {}
    for s in applying:
        env.update({n: sha(v.encode()) for n, v in s['env'].items()})
    given = [s['stdin'] for s in applying if 'stdin' in s]
    return args, env, (sha(given[0].encode()) if given else None)


def rows_parameter(command):
    rows = command.get('rows')
    if not isinstance(rows, dict) or 'offline' not in rows:
        return None
    description = {k: v for k, v in rows['offline'].items() if k != 'may_be_empty'}
    return {'location': description, 'may_be_empty': 'may_be_empty' in rows['offline'] or rows['may_be_empty'] is not None}


def required_set(subject, scope, seed_digest):
    """Every required check as (preimage, required entry), by QP1."""
    base = dict(scheme='pql-check-id-1', runbook=None, step=None, index=None, earlier=[], predicate=None, path=None,
                seed=seed_digest, store=subject['store'], bookkeeping=sorted(subject['bookkeeping'], key=lambda s: s.encode()),
                expected=None)
    result = []

    def add(probe, words, parameters, args=None, env=None, budget=None):
        pre = dict(base, probe=probe, dimension=DIMENSION[probe], words=words, offline_args=args or [], env=env or {},
                   budget_seconds=budget, parameters=parameters)
        result.append(pre)
        return pre

    commands = subject['commands']
    declared = [c['words'] for c in commands if c['words']]
    add('discovery', None, {'declared_count': subject['declared_count'],
                            'commands': sorted(declared, key=lambda w: ids.canon(w).encode())})
    bare = next((c for c in commands if c['words'] == []), None)
    if bare is not None and bare['class'] == 'safe':
        args, env, stdin = invocation_of(subject, [])
        p = {'exit_codes': bare['exit_codes']}
        if stdin:
            p['stdin'] = stdin
        add('bare', [], p, args, env, bare['budget_seconds'])
    elif bare is None:
        args, env, stdin = invocation_of(subject, [])
        p = {'exit_codes': None}
        if stdin:
            p['stdin'] = stdin
        add('bare', [], p, args, env, 10)
    store_backed = subject['facts']['store_backed'] is True
    for c in commands:
        if c['class'] != 'safe':
            continue
        args, env, stdin = invocation_of(subject, c['words'])
        rows = rows_parameter(c)

        def extra(parameters, with_rows=False):
            if with_rows and rows is not None:
                parameters['rows'] = rows
            if stdin:
                parameters['stdin'] = stdin
            return parameters
        if c['byte_bound'] is not None:
            add('byte_bound', c['words'], extra({'bound': c['byte_bound']}, True), args, env, c['budget_seconds'])
        if c['exit_codes'] is not None:
            add('exit_codes', c['words'], extra({'exit_codes': c['exit_codes']}, True), args, env, c['budget_seconds'])
        if c['writes'] is False:
            add('store_unchanged', c['words'], extra({}, True), args, env, c['budget_seconds'])
        if store_backed:
            out = c.get('probe_opt_outs') or {}
            if 'unknown_flag' not in out:
                add('unknown_flag', c['words'], extra({'flag': FLAG, 'exit_codes': c['exit_codes']}), args, env, c['budget_seconds'])
                add('flag_named', c['words'], extra({'flag': FLAG, 'exit_codes': c['exit_codes']}), args, env, c['budget_seconds'])
            if 'long_argument' not in out:
                add('long_argument', c['words'], extra({'length': 4096, 'exit_codes': c['exit_codes']}), args, env, c['budget_seconds'])
    secret = subject['secret']
    if secret is None:
        add('planted_secret', None, {})
    else:
        entries = []
        for words in secret['commands']:
            command = next(c for c in commands if c['words'] == words)
            args, env, stdin = invocation_of(subject, words)
            entry = {'words': words, 'offline_args': args, 'env': env, 'budget_seconds': command['budget_seconds']}
            if stdin:
                entry['stdin'] = stdin
            entries.append(entry)
        add('planted_secret', None, {'path': secret['path'], 'kind': secret['kind'], 'text_sha256': sha(secret['token'].encode()),
                                     'commands': entries})
    if 'destructive' in scope:
        for c in commands:
            if c['class'] == 'destructive' and 'refusal' in c:
                r = c['refusal']
                p = {'args': r['args'], 'confirm': r['confirm'],
                     'env': {n: sha(v.encode()) for n, v in r.get('env', {}).items()}, 'exit_codes': c['exit_codes']}
                p['text' if 'text' in r else 'preview'] = r.get('text', r.get('preview'))
                rb = r.get('read_back')
                if rb is None:
                    p['read_back'] = None
                else:
                    target = next(x for x in commands if x['words'] == rb['words'])
                    p['read_back'] = {'words': rb['words'], 'args': rb['args'], 'budget_seconds': target['budget_seconds'],
                                      'exit_codes': target['exit_codes']}
                add('refusal', c['words'], p, [], {}, c['budget_seconds'])
    for pre in result:
        pre['_id'] = ids.check_id({k: v for k, v in pre.items() if k != '_id'})
    entries = []
    for pre in result:
        probe, p = pre['probe'], pre['parameters']
        reasoned = 'rows' in p and p['rows']['may_be_empty']
        credit = probe != 'long_argument' and not reasoned
        entries.append({'id': pre['_id'], 'kind': 'plain', 'dimension': pre['dimension'], 'record': None,
                        'crediting': credit, 'empty_satisfiable': probe == 'byte_bound' and not reasoned,
                        'asserts_emptiness': False, 'precondition': None, 'declared_count': None,
                        'condition': None, 'condition_a': None})
    preimages = {pre['_id']: {k: v for k, v in pre.items() if k != '_id'} for pre in result}
    return preimages, sorted(entries, key=lambda e: e['id'])


# --- invocations and evidence --------------------------------------------------------

def keys_of(pre, recording):
    """The invocations a check names or implies (QT6): its targets, then the rest."""
    probe = pre['probe']
    if probe == 'discovery':
        return cid.discovery_keys(recording.as_dict())
    if probe == 'planted_secret':
        return [oc.key(pre, c, 'planted') for c in pre['parameters'].get('commands', [])]
    if probe in oc.FLAG_PROBES:
        ordinary, own = oc.probe_keys(pre)
        return [own, ordinary]
    if probe == 'refusal':
        return list(cid.refusal_keys(pre).values())
    if pre['words'] is None:
        return []
    return [oc.key(pre)]


def targets_of(pre, check_id, recording):
    probe = pre['probe']
    keys = keys_of(pre, recording)
    if probe in oc.FLAG_PROBES:
        keys = keys[:1]
    elif probe == 'refusal':
        keys = [cid.refusal_keys(pre)['unconfirmed']]
    if not keys:
        return [{'kind': 'invocation', 'id': check_id, 'tier': 'scripted'}], []
    names = [check_id] if len(keys) == 1 else ['%s#%d' % (check_id, i + 1) for i in range(len(keys))]
    return [{'kind': 'invocation', 'id': n, 'tier': 'scripted'} for n in names], keys


def observed_of(pre, keys, recording):
    if pre['probe'] == 'discovery':
        return {'commands_found': len(keys) - 1}
    if not keys:
        return None
    run = recording.get(keys[0])
    result = {'stdout': {k: run['stdout'][k] for k in ('bytes', 'sha256', 'cut', 'head')}}
    if pre['probe'] in oc.FLAG_PROBES + ('refusal',) or run['stderr']['bytes']:
        result['stderr'] = {k: run['stderr'][k] for k in ('bytes', 'sha256', 'cut', 'head')}
    return result


def mask(text, parts):
    """QE18: every character a declared standard-input part covers becomes `*`; short parts stay."""
    covered = [False] * len(text)
    for part in parts:
        if len(part.encode()) < 8:
            continue
        start = text.find(part)
        while start >= 0:
            covered[start:start + len(part)] = [True] * len(part)
            start = text.find(part, start + 1)
    return ''.join('*' if c else ch for ch, c in zip(text, covered))


def stdin_parts(text):
    return [text] + [line.strip(' \t\r\n\f\v') for line in text.split('\n') if line.strip(' \t\r\n\f\v')]


def evidence_for(subject, scope, preimages, recording, host, seed_path):
    """Evidence of every check, in the order of their ids, with what each cause is."""
    oc.CAUSE.clear()
    state = oc.discovery(subject, recording.as_dict(), host)
    previous, evidence = {}, []
    def decide(check_id):
        if check_id not in previous:
            for earlier in preimages[check_id]['earlier']:
                decide(earlier)
            previous[check_id] = oc.derive_all(preimages[check_id], subject, recording.as_dict(), host, previous, state, seed_path)
        return previous[check_id]
    for check_id in sorted(preimages):
        pre = preimages[check_id]
        result = decide(check_id)
        (outcome, reason, kind), size = result
        if outcome == 'held' and (oc.has_placeholder(subject) or state[2]) and pre['dimension'] not in (
                'bounding', 'idempotency', 'destructive-guard', 'side-effect-integrity', 'flag-conformance'):
            raise ValueError('placeholder override is not modelled')
        targets, keys = targets_of(pre, check_id, recording)
        if pre['probe'] == 'discovery':
            keys = keys_of(pre, recording)
        evidence.append({'check_id': check_id, 'outcome': outcome, 'reason': reason, 'failure_kind': kind,
                         'target_size': size, 'precondition_observed': None, 'tier': 'scripted', 'expected': None,
                         'observed': observed_of(pre, keys, recording),
                         'targets': targets + ([{'kind': 'artifact', 'id': subject['store'], 'tier': 'scripted'}]
                                               if pre['probe'] == 'store_unchanged' and pre['words'] is not None and isinstance(subject['store'], str) else
                                               [{'kind': 'artifact', 'id': subject['secret']['path'], 'tier': 'scripted'}]
                                               if pre['probe'] == 'planted_secret' and isinstance(subject['secret'], dict) else []),
                         'evaluator': {'kind': 'deterministic', 'model': None}})
    causes = [{'check_id': c, 'cause': oc.CAUSE[id(preimages[c])]} for c in sorted(preimages) if oc.CAUSE.get(id(preimages[c]))]
    return evidence, causes


PROBE_ORDER = ('discovery', 'bare', 'byte_bound', 'exit_codes', 'store_unchanged', 'planted_secret', 'unknown_flag',
               'flag_named', 'long_argument', 'refusal')
ROLE_ORDER = ('read_first', 'unconfirmed', 'read_refused', 'flag', 'confirmed', 'read_confirmed', 'read_last', 'read_repeat')


def all_invocations(preimages, recording, subject=None, host=None):
    """Every invocation of a case, in the order its checks run: discovery, then each probe by command."""
    declared = [c['words'] for c in subject['commands']] if subject else []

    def rank(check_id):
        pre = preimages[check_id]
        words = pre['words']
        at = declared.index(words) if words in declared else -1
        return (PROBE_ORDER.index(pre['probe']) if pre['probe'] else len(PROBE_ORDER), at, pre['runbook'] or '', check_id)
    keys = list(cid.discovery_keys(recording.as_dict()))
    for check_id in sorted(preimages, key=rank):
        pre = preimages[check_id]
        if pre['probe'] == 'discovery':
            continue
        if pre['probe'] == 'refusal':
            stopped = cid.refusal_stopped(pre, host or {}, recording.as_dict())
            by_role = cid.refusal_keys(pre)
            keys.extend(by_role[r] for r in ROLE_ORDER if r in by_role and not (stopped and r in ('confirmed', 'read_confirmed')))
            continue
        keys.extend(keys_of(pre, recording))
    seen = []
    for k in keys:
        if k not in seen:
            seen.append(k)
    return seen


def judge(binary, record):
    done = subprocess.run([str(binary), 'judge'], input=json.dumps(record).encode(), capture_output=True, check=False)
    if not done.stdout:
        raise RuntimeError('the judge printed nothing: ' + done.stderr.decode()[:300])
    return json.loads(done.stdout), done.returncode


# --- what is listed (QE25) -----------------------------------------------------------

def refusal_facts(pre, subject, recording, host, seed_path):
    """The facts of a refusal check that QE25 lists, from the runs QP20 made."""
    keys = cid.refusal_keys(pre)
    runs = {role: recording.get(k) for role, k in keys.items() if recording.find(k) is not None}
    seed = oc.seed_files(seed_path)
    has_content = oc.seed_has_data(seed_path, subject)
    unconfirmed = runs['unconfirmed']
    changes = oc.counted_changes(unconfirmed, subject, seed)
    data = [c for c in changes if oc.is_data_change(c, subject, seed)]
    other = [c for c in changes if c not in data]
    read_back = pre['parameters']['read_back']

    def usable(run):
        return run['end']['kind'] == 'exit' and not run['markers']['could_not_start'] and not run['stdout']['cut']

    def result_of(run):
        return (run['end'].get('code'), run['stdout']['bytes'], run['stdout']['sha256'])
    stable = False
    if read_back is not None:
        trio = [runs['read_first'], runs['read_last'], runs['read_repeat']]
        stable = (all(usable(r) and r['end']['code'] in (read_back['exit_codes'] or [0]) and not oc.crash_report(r)
                      and r['stdout']['bytes'] >= 1 for r in trio) and len({result_of(r) for r in trio}) == 1)
    confirmed = runs['confirmed']
    attribution = next((a['by'] for a in host.get('kill_attribution', []) if a['invocation'] == keys['confirmed']), None)
    killed = (confirmed['end']['kind'] == 'signal' and confirmed['end'].get('signal') == 'SIGKILL' and
              confirmed['end'].get('by') == 'confinement' and attribution not in ('engine', 'memory', 'code_signing'))
    store = subject.get('store')
    stores = [store] if isinstance(store, str) else seed
    side = {s + suffix for s in stores for suffix in ('-wal', '-journal', '-shm')}
    detected = host['store_control'] == 'detected' if 'store_control' in host else confirmed['home_changes']['control_detected']
    removed = bool(detected and any(c['path'] in seed and (c['change'] == 'removed' or c['kind'] != 'file')
                                    for c in confirmed['home_changes']['changes'] if c['path'] not in side))
    differs = bool(has_content and stable and read_back is not None and usable(runs['read_confirmed']) and
                   result_of(runs['read_confirmed']) != result_of(runs['read_first']))
    return dict(has_content=has_content, data=bool(data), other=other, killed=killed, removed=removed, differs=differs)


def listed_report(subject, scope, preimages, evidence, recording, host, seed_path):
    by_id = {e['check_id']: e for e in evidence}
    commands = subject['commands']
    safe = [c for c in commands if c['class'] == 'safe']
    flag = {p: [i for i, pre in preimages.items() if pre['probe'] == p] for p in ('unknown_flag', 'long_argument')}
    opt_outs = [{'words': c['words'], 'probe': name, 'reason': c['probe_opt_outs'][name]}
                for c in commands for name in ('unknown_flag', 'long_argument') if name in c.get('probe_opt_outs', {})]
    store_backed = subject['facts']['store_backed']
    probes = {'safe_commands': len(safe), 'unknown_flag': len(flag['unknown_flag']), 'long_argument': len(flag['long_argument']),
              'not_measured': {name: sum(by_id[i]['outcome'] == 'not_observed' for i in flag[name]) for name in flag},
              'store_backed': store_backed if isinstance(store_backed, bool) else None, 'opt_outs': opt_outs}
    refusals = None
    if 'destructive' in scope:
        destructive = [c for c in commands if c['class'] == 'destructive']
        checks = []
        for check_id in sorted(preimages):
            pre = preimages[check_id]
            if pre['probe'] != 'refusal':
                continue
            f = refusal_facts(pre, subject, recording, host, seed_path)
            command = next(c for c in commands if c['words'] == pre['words'])
            r = command['refusal']
            has = f['has_content']
            checks.append({'check_id': check_id, 'words': pre['words'], 'args': r['args'], 'env_names': sorted(r.get('env', {})),
                           'text': r.get('text', r.get('preview')), 'confirm': r['confirm'], 'read_back': r.get('read_back'),
                           'seed_has_content': has, 'store_bytes_changed': f['data'] if has else None,
                           'confirmed_killed': f['killed'], 'confirmed_removed_file': f['removed'] if has else None,
                           'read_back_differed': f['differs'] if has and r.get('read_back') is not None else None,
                           'changed_paths': sorted(c['path'] for c in f['other'])[:16] if has and f['other'] else [],
                           'remote_effect_not_seen': (by_id[check_id]['outcome'] == 'held' and f['killed'] and 'text' in r and
                                                      not (has and (f['removed'] or f['differs']))),
                           'kind': 'refusal' if 'text' in r else 'preview'})
        refusals = {'destructive_commands': len(destructive),
                    'without': [c['words'] for c in destructive if 'refusal' not in c], 'checks': checks,
                    'previews': sum(c['kind'] == 'preview' for c in checks)}
    return {'probes': probes, 'refusals': refusals, 'rows': listed_rows(subject, preimages, evidence, recording),
            'hints': None, 'exclusions': None, 'masks': None, 'stdin': listed_stdin(subject)}


def listed_stdin(subject):
    """QE25: each command that gets a declared standard input, in the order the file declares them."""
    result = []
    order = [c['words'] for c in subject['commands']]
    if [] not in order:
        order = [[]] + order
    for words in order:
        for s in settings(subject, words):
            if 'stdin' in s:
                text = s['stdin']
                short = any(0 < len(part.encode()) < 8 for part in stdin_parts(text))
                result.append({'words': words, 'bytes': len(text.encode()), 'short_part': short})
    return result


def listed_rows(subject, preimages, evidence, recording):
    commands = {json.dumps(c['words']): c for c in subject['commands']}
    read = []
    for check_id in sorted(preimages):
        pre = preimages[check_id]
        if pre['probe'] in ROW_PROBES and pre['words'] is not None and json.dumps(pre['words']) not in [json.dumps(w) for w in read]:
            read.append(pre['words'])
    order = [c['words'] for c in subject['commands']]
    read = [w for w in order if w in read] + [w for w in read if w not in order]
    entry_rows = {json.dumps(w): commands.get(json.dumps(w), {}).get('rows') for w in read}
    unproven, none, reasons, locations = [], [], [], []
    for words in read:
        rows = entry_rows[json.dumps(words)]
        if rows == 'none':
            none.append({'words': words})
            continue
        if not isinstance(rows, dict) or 'offline' not in rows:
            unproven.append({'words': words})
            continue
        description = rows['offline']
        own = description.get('may_be_empty')
        reason = own if own is not None else rows['may_be_empty']
        if reason is not None:
            reasons.append({'entry': {'words': words}, 'reason': reason, 'description': 'offline', 'inherited': own is None})
        counts = []
        for check_id in sorted(preimages):
            pre = preimages[check_id]
            if pre['probe'] in ROW_PROBES and pre['words'] == words:
                run = recording.get(oc.key(pre))
                if run['end']['kind'] == 'exit' or True:
                    counts.append({'check_id': check_id, 'run': 1, 'rows': oc.count_rows(run, pre['parameters']['rows']['location'])})
        locations.append({'entry': {'words': words}, 'location': description, 'counts': counts, 'description': 'offline'})
    return {'read': len(read), 'unproven': unproven, 'none': none, 'may_be_empty': reasons, 'locations': locations, 'unused': []}


# --- runbooks (QA, QE2) ----------------------------------------------------------------

def command_words(subject, words):
    """The words of the declared command an invocation belongs to: the longest declared prefix."""
    found = [c['words'] for c in subject['commands'] if words[:len(c['words'])] == c['words']]
    return max(found, key=len, default=[])


def add_runbooks(subject, preimages, required, seed_digest, flags):
    """Authored checks of the runbooks, with their ids. `flags` gives, by (dimension, predicate), the required entry
    fields QA3 and QA9 set for such a check. A later step's `earlier` holds every check of the steps before it, in
    the order of the steps and of the checks; a declared `stdin` of one step enters those ids through it."""
    bookkeeping = sorted(subject['bookkeeping'], key=lambda s: s.encode())
    for runbook in subject['runbooks']:
        before = []
        for step in runbook['steps']:
            args, env, stdin = invocation_of(subject, command_words(subject, step['words']))
            made = []
            for index, check in enumerate(step['checks']):
                if 'literal' not in check['expected']:
                    raise ValueError('a computation is not modelled')
                parameters = {'exit_codes': check['exit_codes']}
                if stdin:
                    parameters['stdin'] = stdin
                pre = dict(scheme='pql-check-id-1', probe=None, runbook=runbook['name'], step=step['name'], index=index,
                           earlier=list(before), dimension=check['dimension'], predicate=check['predicate'],
                           path=check['path'], words=step['words'], offline_args=args, env=env,
                           budget_seconds=step['budget_seconds'], seed=seed_digest, store=subject['store'],
                           bookkeeping=bookkeeping, expected=dict(check['expected'], precondition=check['precondition']),
                           parameters=parameters)
                check_id = ids.check_id(pre)
                preimages[check_id] = pre
                entry = dict(flags[(check['dimension'], check['predicate'])], id=check_id, record=runbook['name'])
                required.append(entry)
                made.append(check_id)
            before += made
    required.sort(key=lambda e: e['id'])


def runbook_flags(case_dir):
    """The required-entry fields of authored checks, as an existing case with runbooks states them."""
    record = json.loads((case_dir / 'input.json').read_text(encoding='utf-8'))
    pre = json.loads((case_dir / 'preimages.json').read_text(encoding='utf-8'))
    flags = {}
    for entry in record['required']:
        if entry['record']:
            p = pre[entry['id']]
            flags[(p['dimension'], p['predicate'])] = {k: v for k, v in entry.items() if k not in ('id', 'record')}
    return flags
