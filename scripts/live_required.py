"""Independent live required-set mirror for collection 1.4; never evaluates outcomes.

It follows QL43's table, QL66 (the hint check), QL67 and QL68 (what must not run, and the
gap), and QP23 (the rows a check reads). The subject file may be version 1.1, 1.2, 1.3, 1.4 or 1.5."""
import argparse
import copy
import hashlib
import importlib.util
from pathlib import Path
import sys

import jsonschema
from referencing import Registry, Resource

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
_spec = importlib.util.spec_from_file_location('collection_ids', Path(__file__).with_name('collection_ids.py'))
ids = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ids)


def validate(subject):
    schemas = [ids.load(p) for p in (KIT / 'schema').glob('*.json')]
    registry = Registry().with_resources((s['$id'], Resource.from_contents(s)) for s in schemas)
    schema = ids.load(KIT / 'schema/subject-file.schema.json')
    jsonschema.Draft202012Validator(schema, registry=registry).validate(subject)
    if subject['subject_file_version'] not in ('1.1', '1.2', '1.3', '1.4', '1.5') or 'live' not in subject:
        raise ValueError('a 1.1, 1.2, 1.3, 1.4 or 1.5 subject with live declarations is required')


# credit-and-routes.md section 2, in the order of its table (QL26's `gaps` follow it).
DIMENSIONS = ['availability', 'execution', 'graceful-failure', 'robustness', 'response-correctness',
              'determinism', 'provenance-honesty', 'completeness-signaling', 'output-conformance',
              'flag-conformance', 'bounding', 'discoverability', 'error-message-quality',
              'token-economy', 'side-effect-integrity', 'idempotency', 'destructive-guard',
              'pii-secret-hygiene']


ROW_FAMILIES = ('byte_bound', 'exit_codes', 'store_unchanged', 'determinism', 'source_label')


def key_of(entry):
    """QE25's entry: `{"words": w}` for a command, `{"tool": n}` for a tool."""
    return {'tool': entry['name']} if 'name' in entry else {'words': entry['words']}


def row_param(owner, store=False):
    """QP23, QS13: the `rows` parameter of QL43, from the description that governs the run: a
    command's or tool's `live` description, or for the store run of `source_label` its `store`
    description when it has one. `None` for `none`, no `rows`, or no description for this run.
    The location is the description without its reason; a reason, its own or the object's,
    enters an id only as whether there is one."""
    rows = owner.get('rows') if owner else None
    if not isinstance(rows, dict):
        return None
    name = 'store' if store and 'store' in rows else 'live'
    if name not in rows:
        return None
    description = rows[name]
    reason = description.get('may_be_empty', rows['may_be_empty'])
    return {'location': {k: v for k, v in description.items() if k != 'may_be_empty'}, 'may_be_empty': reason is not None}


def is_placeholder(value):
    return isinstance(value, dict) and set(value) == {'placeholder'}


def object_value(value):
    return isinstance(value, dict) and 'placeholder' not in value


def computation(value, directory):
    names = list(value['declared_files'])
    if not value['argv'][0].startswith('/'):
        names.append(value['argv'][0])
    return dict(argv=value['argv'], budget_seconds=value['budget_seconds'],
                captures=value['captures'], files={p: ids.file_digest(directory / p) for p in names})


def build(subject, mode='live', **kwargs):
    """QL43's ordered checks (`build_ex` also returns what QL67 and QL68 did)."""
    return build_ex(subject, mode, **kwargs)[0]


def build_ex(subject, mode='live', *, directory=Path('.'), observations=None, scope=('conformance',)):
    """Return QL43's ordered checks, with QE7 fields and QE8 targets, and `info`: the checks
    and runbooks each entry that must not run removed (QL67), the dimensions that got a gap
    check (QL68), and the destructive tools the scope leaves out (QL12).

    Observations contain help_walk (argv arrays) and search_samples (record keys).
    They affect targets only, never placement, crediting, preimages or ids.
    The scope is QL1's: `conformance`, then `destructive` when it includes it.
    """
    validate(subject)
    if mode not in ('live', 'replay'):
        raise ValueError('mode must be live or replay')
    if list(scope) not in (['conformance'], ['conformance', 'destructive']):
        raise ValueError('live and replay accept only the scopes conformance and conformance+destructive (QL1)')
    destructive = 'destructive' in scope
    directory = Path(directory)
    live = subject['live']
    commands = sorted(subject['commands'], key=lambda c: c['words'] != [])
    entries = {tuple(c['words']): c for c in live['commands']}
    offline = {tuple(c['words']): c for c in commands}
    mcp = live['mcp'] if object_value(live['mcp']) else None
    tools = {t['name']: t for t in mcp['tools']} if mcp else {}
    sync = live['sync'] if object_value(live['sync']) else None
    seed = subject['seed']
    seed = ids.seed(directory / seed) if isinstance(seed, str) else seed
    env = {n: hashlib.sha256(v.encode('utf-8')).hexdigest() for n, v in live['env'].items()}
    result = []
    removed = []  # QL67: the generated checks an entry that must not run took out.

    def reaches(entry):
        # QL12: an entry that must not run may leave out `calls`; it is read as reaching the API.
        return 'calls' not in entry or entry['calls'] is not None

    def allowed(entry):
        # QL15: a writer declared not remote-safe never runs; a destructive command
        # runs only in a scope that includes `destructive` (R16); QL12: a destructive tool
        # runs only in such a scope. QL67 is applied after these, in `add`.
        return entry is None or (entry['remote_safe'] is not False
                                 and (destructive or 'words' not in entry
                                      or offline.get(tuple(entry['words']), {}).get('class') != 'destructive')
                                 and (destructive or entry.get('destructive') is not True))

    def invocation(entry):
        if 'name' in entry:
            args = copy.deepcopy(entry.get('arguments', {}))  # QL12: an entry that must not run may omit it
            if entry['per_grade_arg']:
                args[entry['per_grade_arg']['argument']] = '{PER_GRADE}'
            return dict(tool=entry['name'], arguments=args)
        args = list(entry['live_args'])
        if entry['per_grade_arg']:
            args.append(entry['per_grade_arg']['flag'] + '={PER_GRADE}')
        return dict(words=entry['words'], args=args)

    def resolve_run(entry, args=None):
        if entry is None or 'name' in entry:
            return entry
        words = entry['words'] + (entry['live_args'] if args is None else args)
        key = max((w for w in offline if list(w) == words[:len(w)]), key=len, default=None)
        return entries.get(key)

    def volatile(used):
        found = []
        seen = set()
        for entry in used:
            if not entry:
                continue
            identity = ids.canon({'tool': entry['name']} if 'name' in entry else {'words': entry['words']})
            if identity not in seen and any(entry['volatile'].values()):
                found.append(dict(invocation={'tool': entry['name']} if 'name' in entry else {'words': entry['words']}, **entry['volatile']))
                seen.add(identity)
        return found

    def add(family, probe, dimension, parameters, entry=None, *, count=1,
            inv=None, no_inv=False, multi=False, used=None, credit=True, selector=None,
            authored=None, runs=None, owner=None):
        if inv is None and entry is not None and not no_inv:
            inv = invocation(entry)
        budget = None
        if inv is not None and not multi:
            budget = entry.get('budget_seconds') if entry and 'name' in entry else offline.get(tuple(inv['words']), {}).get('budget_seconds', 10)
        # QP23: a command or tool with a `live` location gives its checks one more parameter,
        # and a reason in `may_be_empty` makes them neither crediting nor empty-satisfiable.
        rows = row_param(owner, store=(family == 'source_label' and probe == 'store')) if family in ROW_FAMILIES or (family == 'mcp' and probe in ('call', 'bounding')) else None
        if rows is not None:
            parameters = dict(parameters, rows=rows)
            if rows['may_be_empty']:
                credit = False
        pre = dict(scheme='pql-check-id-live-1', family=family, probe=probe,
                   runbook=None, step=None, index=None, earlier=[], dimension=dimension,
                   predicate=None, path=None, invocation=inv, env=env if inv is not None else {},
                   budget_seconds=budget, seed=seed, store=subject['store'],
                   bookkeeping=sorted(subject['bookkeeping'], key=lambda p: p.encode('utf-8')),
                   origin=live['origin'], base_path=live['base_path'],
                   volatile=volatile(used if used is not None else [entry]), parameters=parameters, expected=None)
        empty = family in ('byte_bound', 'determinism') or (family == 'mcp' and probe == 'bounding')
        if rows is not None and rows['may_be_empty']:
            empty = False
        asserts = False
        if authored:
            pre.update(authored['pre'])
            empty, asserts = authored['empty'], authored['asserts']
        digest = ids.live_id(pre, credentials=live['credentials'], environment={})
        actual = runs if runs is not None else [resolve_run(entry)]
        blocked = [e for e in actual if e and e.get('must_not_run')]
        if blocked:
            removed.append(dict(entries=blocked, family=family, probe=probe, dimension=dimension,
                                crediting=credit, runbook=None))
            return None
        if count is None:
            targets = {'from_run': 'help_walk' if family == 'discovery' else 'search_samples'}
        else:
            targets = [dict(kind='invocation', id=digest + ('#' + str(i + 1) if count > 1 else ''), tier=mode) for i in range(max(1, count))]
            if family == 'store_unchanged' and isinstance(subject['store'], str):
                targets.append(dict(kind='artifact', id=subject['store'], tier=mode))
        if selector is None:
            selector = 'leak_probe' if family == 'key_leak' else family
            if probe:
                selector += '/' + {'key_unset': 'unset', 'canary_bad_key': 'rejected'}.get(probe, probe)
            if entry:
                selector += ':' + (entry['name'] if 'name' in entry else (' '.join(entry['words']) or 'bare'))
        required = dict(id=digest, kind='plain', dimension=dimension, record=pre['runbook'],
                        crediting=credit, empty_satisfiable=empty, asserts_emptiness=asserts,
                        precondition='precondition computation printed true' if asserts else None,
                        declared_count=None, condition=None, condition_a=None)
        result.append(dict(selector=selector, family=family, probe=probe, dimension=dimension,
                           preimage=pre, id=digest, required=required, targets=targets))
        return digest

    once_owners = {ids.canon(key_of(entry))
                   for _, resolved, blocked in selected_runbooks(subject, live, entries, tools, offline, mode, destructive)
                   if not blocked for _, entry in resolved if entry and entry['remote_safe'] == 'once'}

    declared = [c['words'] for c in commands if c['words']]
    add('discovery', None, 'discoverability', dict(declared_count=subject['declared_count'], commands=sorted(declared, key=lambda w: ids.canon(w).encode())),
        count=len(observations['help_walk']) if observations is not None else None)
    bare = entries.get(())
    if allowed(bare):
        add('bare', None, 'availability', {'exit_codes': offline.get((), {}).get('exit_codes')}, bare,
            inv=invocation(bare) if bare else {'words': [], 'args': []})
    for family, dimension in [('byte_bound', 'bounding'), ('exit_codes', 'execution'), ('store_unchanged', 'side-effect-integrity')]:
        selected = []
        for c in commands:
            entry = entries.get(tuple(c['words']))
            if (c['class'] != 'safe' and not isinstance(c['class'], dict)) or not allowed(entry):
                continue
            qualifies = (entry is None or entry['local_writes'] is False or isinstance(entry['local_writes'], dict)) if family == 'store_unchanged' else c[family] is not None
            if qualifies:
                selected.append((c, entry))
        if not selected:
            add(family, None, dimension, {}, no_inv=True, selector=family + '/empty_target')
        for c, entry in selected:
            params = {} if family == 'store_unchanged' else {'bound' if family == 'byte_bound' else 'exit_codes': c[family]}
            add(family, None, dimension, params, entry, inv=invocation(entry) if entry else dict(words=c['words'], args=[]),
                selector=family + '/' + (' '.join(c['words']) or 'bare'), owner=c)
    reached = [entries[tuple(c['words'])] for c in commands if tuple(c['words']) in entries and reaches(entries[tuple(c['words'])]) and allowed(entries[tuple(c['words'])])]
    reads = [c for c in reached if c['remote_effect'] == 'none']
    for c in reads:
        add('determinism', None, 'determinism', {}, c, count=2, multi=True, owner=offline.get(tuple(c['words'])))
    for c in reads:
        if c['prints_source'] is True:
            add('source_label', 'remote', 'provenance-honesty', live['source_field'], c, owner=offline.get(tuple(c['words'])))
    for c in reached:
        arms = (['key_unset', 'canary_bad_key'] if c['needs_credential'] is True else []) + ['injected_429', 'injected_5xx', 'closed_port']
        for arm in arms:
            if c['remote_safe'] == 'once' and arm in ('injected_429', 'injected_5xx'):
                identity = ids.canon(key_of(c))
                prior = any(r['family'] in ('bare', 'byte_bound', 'exit_codes', 'store_unchanged')
                            and r['preimage']['invocation'] is not None
                            and r['preimage']['invocation'].get('words') == c['words'] for r in result)
                if identity in once_owners or prior or arm == 'injected_5xx':
                    continue
                once_owners.add(identity)
            add('error_path', arm, 'graceful-failure' if arm in ('key_unset', 'canary_bad_key') else 'robustness',
                dict(arm=arm, exit_codes=offline[tuple(c['words'])]['exit_codes'], fallback=c['fallback'], network_down=c['network_down']), c)
    if mcp:
        for probe, dim in [('start', 'availability'), ('listing', 'discoverability')]:
            add('mcp', probe, dim, dict(revision=mcp['revision'], tools=sorted(tools)))
        # QL66, QL43: the hint check, placed once and never crediting; one object for each
        # declared tool, sorted by name, with the destructive declaration or null.
        add('mcp', 'hints', 'discoverability',
            dict(tools=[dict(name=t['name'], remote_effect=t['remote_effect'], destructive=t.get('destructive'))
                        for t in sorted(mcp['tools'], key=lambda t: t['name'].encode('utf-8'))]),
            credit=False, no_inv=True)
        for t in tools.values():
            if not allowed(t):
                continue
            valid = invocation(t)['arguments']
            probes = [('call', 'execution', valid, 1)]
            if t['remote_effect'] == 'none' and t['invalid_arguments'] is not None:
                probes += [('invalid', 'graceful-failure', t['invalid_arguments'], 1), ('recovers', 'robustness', [t['invalid_arguments'], valid], 2)]
            if t['result_bound'] is not None:
                probes.append(('bounding', 'bounding', valid, 1))
            for probe, dim, args, count in probes:
                add('mcp', probe, dim, dict(calls=t.get('calls'), arguments=args, bound=t['result_bound']), t,
                    inv=dict(tool=t['name'], arguments=args), count=count, multi=count > 1, owner=t)
        budget = mcp['output_budget']
        if is_placeholder(budget):
            add('mcp', 'forced_budget', 'completeness-signaling', dict(output_budget=budget), no_inv=True)
        if object_value(budget) and allowed(tools[budget['tool']]) and tools[budget['tool']]['remote_safe'] != 'once':
            add('mcp', 'forced_budget', 'completeness-signaling', dict(budget=1024 if budget['unit'] == 'bytes' else 2, output_budget=budget),
                tools[budget['tool']], inv=dict(tool=budget['tool'], arguments=budget['arguments']), count=3, multi=True)
    if is_placeholder(live['mcp']):
        # QL13: no tool is known, so only the two checks of the server itself have a place.
        add('mcp', 'start', 'availability', live['mcp'], no_inv=True)
        add('mcp', 'listing', 'discoverability', live['mcp'], no_inv=True)
    if is_placeholder(live['sync']):
        # QL52: nothing is declared absent, so every sync check is placed.
        for probe in ('run', 'list', 'search', 'nonsense', 'count', 'completeness', 'enumeration'):
            add('sync', probe, 'execution' if probe == 'run' else 'completeness-signaling' if probe in ('completeness', 'enumeration') else 'response-correctness',
                live['sync'], no_inv=True, credit=probe == 'run')
        for c in reads:
            if c['prints_source'] is True and c['network_down'] == 'store':
                add('source_label', 'store', 'provenance-honesty', live['source_field'], c, owner=offline.get(tuple(c['words'])))
    sync_run = entries.get(tuple(sync['command'])) if sync else None
    sync_shared = bool(sync_run and sync_run['remote_safe'] == 'once' and (
        ids.canon(key_of(sync_run)) in once_owners or any(
            r['family'] in ('bare', 'byte_bound', 'exit_codes', 'store_unchanged')
            and r['preimage']['invocation'] is not None
            and r['preimage']['invocation'].get('words') == sync_run['words'] for r in result)))
    # QL15: only the sync family's own invocation can make its shared home.
    if sync and not sync_shared:
        params = copy.deepcopy(sync)
        if sync['seed_records']:
            params['seed_records'] = computation(sync['seed_records'], directory)
        run = entries.get(tuple(sync['command']))
        if allowed(run):
            for probe in ('run', 'list', 'search', 'nonsense', 'count', 'completeness', 'enumeration'):
                if probe in ('search', 'nonsense') and sync['search'] == 'absent':
                    continue
                if probe == 'nonsense' and not sync['search']['empty_on_no_match']:
                    continue
                if probe == 'count' and sync['count'] == 'absent':
                    continue
                if probe == 'enumeration' and sync['enumeration'] is None:
                    continue
                declaration = sync['search' if probe == 'nonsense' else probe] if probe in ('list', 'search', 'nonsense', 'count') else sync['list']
                target_entry = run if probe == 'run' else entries.get(tuple(declaration['words']))
                credit = True if probe in ('run', 'enumeration') else (sync['end_marker'] is not None or sync['enumeration'] is not None) if probe == 'completeness' else sync['requests'] != 'not_pinned'
                count = (len(observations['search_samples']) if observations is not None else None) if probe == 'search' else 3 if probe == 'enumeration' else 1
                # QL67: the sync command takes every sync check with it, and the list, search
                # or count command the checks that run it; the enumeration reads the list.
                actual_runs = [resolve_run(run)]
                if probe != 'run':
                    actual_runs.append(resolve_run(target_entry, declaration.get('store_only_args', [])))
                add('sync', probe, 'execution' if probe == 'run' else 'completeness-signaling' if probe in ('completeness', 'enumeration') else 'response-correctness',
                    params, no_inv=True, count=count, used=[target_entry], credit=credit, runs=actual_runs)
        for c in reads:
            # QL53 changes the stimulus and home, never the live arguments.
            if c['prints_source'] is True and c['network_down'] == 'store':
                add('source_label', 'store', 'provenance-honesty', live['source_field'], c,
                    owner=offline.get(tuple(c['words'])), runs=[resolve_run(c), resolve_run(run)])
    add_runbooks(subject, live, entries, tools, offline, mode, directory, add, invocation, destructive, removed)
    add('key_leak', None, 'pii-secret-hygiene', dict(credentials=[{k: c[k] for k in ('env', 'location', 'secret')} for c in live['credentials']],
        floor=8, key_file=live['key_file'], store_max_bytes=live['store_max_bytes']))
    # QL68: for each dimension on which QL67 removed a crediting check, look for a crediting
    # check left on it. A check with no command, not observed with `empty_target`, is not one.
    gaps = []
    for dimension in DIMENSIONS:
        lost = [r for r in removed if r['dimension'] == dimension and r['crediting']]
        if not lost:
            continue
        if any(r['dimension'] == dimension and r['required']['crediting'] and not r['selector'].endswith('/empty_target')
               for r in result):
            continue
        excluded = []
        for r in lost:
            for e in r['entries']:
                if key_of(e) not in excluded:
                    excluded.append(key_of(e))
        order = [key_of(c) for c in live['commands']] + [key_of(t) for t in (mcp['tools'] if mcp else [])]
        excluded.sort(key=order.index)
        add('exclusion', 'gap', dimension, dict(excluded=excluded), no_inv=True, selector='exclusion/gap:' + dimension)
        gaps.append(dimension)
    declared = [key_of(c) for c in live['commands']] + [key_of(t) for t in (mcp['tools'] if mcp else [])]
    info = dict(removed=removed, gaps=gaps,
                destructive_tools=[t['name'] for t in (mcp['tools'] if mcp else []) if t.get('destructive') is True and not destructive],
                declared=declared)
    # QL15: stream, exit and home checks read one forwarded run of a once writer.
    for entry in entries.values():
        if entry['remote_safe'] != 'once':
            continue
        if any(r['family'] is None and r['preimage']['invocation']
               and r['preimage']['invocation'].get('words', [])[:len(entry['words'])] == entry['words']
               for r in result):
            continue
        shared = [r for r in result if r['family'] in ('bare', 'byte_bound', 'exit_codes', 'store_unchanged')
                  and r['preimage']['invocation'] is not None
                  and r['preimage']['invocation'].get('words') == entry['words']]
        if shared:
            for row in shared:
                row['targets'][0]['id'] = shared[0]['id']
    return result, info


def selected_runbooks(subject, live, entries, tools, offline, mode, destructive=False):
    runbooks = [r for r in subject['runbooks'] if any(m['runbook'] == r['name'] and mode in m['modes'] for m in live['modes'])]
    runbooks += [r for r in live['runbooks'] if mode in r['modes']]

    def resolve(step):
        call = step.get('call', {'words': step.get('words')})
        if 'tool' in call:
            entry = tools[call['tool']]
            call = copy.deepcopy(call)
            if entry['per_grade_arg']:
                call['arguments'][entry['per_grade_arg']['argument']] = '{PER_GRADE}'
            return call, entry
        matches = [w for w in offline if list(w) == call['words'][:len(w)]]
        entry = entries.get(max(matches, key=len)) if matches else None
        args = [entry['per_grade_arg']['flag'] + '={PER_GRADE}'] if entry and entry['per_grade_arg'] else []
        return dict(words=call['words'], args=args), entry

    owned = set()
    selected = []
    for rb in runbooks:
        cli_words = [s.get('call', {'words': s.get('words')}).get('words') for s in rb['steps']]
        targets = [max((w for w in offline if list(w) == words[:len(w)]), key=len, default=None)
                   for words in cli_words if words is not None]
        # QA7, QL15: a runbook that uses a destructive command is in the required
        # set only in a scope that includes `destructive`.
        if not destructive and any(offline.get(w, {}).get('class') == 'destructive' for w in targets):
            continue
        resolved = [resolve(s) for s in rb['steps']]
        if any(e and (e['remote_safe'] is False or (not destructive and 'words' in e and offline[tuple(e['words'])]['class'] == 'destructive')
                      or (not destructive and e.get('destructive') is True)) for _, e in resolved):
            continue
        # QL15: the steps from a repeat of a run-once writer on leave; the steps before it stay.
        kept, once = [], set()
        for step, (inv, entry) in zip(rb['steps'], resolved):
            if entry and entry['remote_safe'] == 'once':
                writer = ids.canon(key_of(entry))
                if writer in owned or writer in once:
                    break
                once.add(writer)
            kept.append((step, inv, entry))
        rb = dict(rb, steps=[step for step, _, _ in kept])
        resolved = [(inv, entry) for _, inv, entry in kept]
        # QL67, applied after QL12, QL15 and QL16: a runbook with a step that uses an entry
        # that must not run leaves the required set; each of its checks is a removed check.
        blocked = []
        for _, e in resolved:
            if e and e.get('must_not_run') and e not in blocked:
                blocked.append(e)
        selected.append((rb, resolved, blocked))
        if blocked:
            continue
        owned.update(once)
    return selected


def add_runbooks(subject, live, entries, tools, offline, mode, directory, add, invocation, destructive=False, removed=None):
    for rb, resolved, blocked in selected_runbooks(subject, live, entries, tools, offline, mode, destructive):
        if blocked:
            for step, (_, entry) in zip(rb['steps'], resolved):
                words = step.get('call', {'words': step.get('words')}).get('words')
                target = max((w for w in offline if words is not None and list(w) == words[:len(w)]), key=len, default=None)
                for check in step['checks']:
                    if check['dimension'] in ('cli-mcp-parity', 'steering', 'tool-description-efficacy'):
                        continue
                    if check['dimension'] == 'destructive-guard' and not destructive:
                        continue
                    removed.append(dict(entries=blocked, family=None, probe=None, dimension=check['dimension'],
                                        crediting=authored_credit(check, step, rb, entry, resolved,
                                            step_destructive=offline.get(target, {}).get('class') == 'destructive'),
                                        runbook=rb['name']))
            continue
        kept = [(step, inv, entry) for step, (inv, entry) in zip(rb['steps'], resolved)]
        earlier = []
        for step, inv, entry in kept:
            current = []
            for index, check in enumerate(step['checks']):
                if check['dimension'] in ('cli-mcp-parity', 'steering', 'tool-description-efficacy'):
                    continue
                if check['dimension'] == 'destructive-guard' and not destructive:
                    continue  # QA8: a destructive-refusal check runs only in a scope with `destructive`.
                source = check['expected']
                expected = copy.deepcopy(source)
                if 'computation' in source:
                    expected['computation'] = computation(source['computation'], directory)
                expected['reads'] = source.get('computation', {}).get('reads', [])
                expected['precondition'] = None
                if check['precondition']:
                    comp = check['precondition']['computation']
                    expected['precondition'] = {'computation': dict(computation(comp, directory), reads=comp.get('reads', []))}
                predicate, dim = check['predicate'], check['dimension']
                asserts = predicate == 'stdout_empty' or (predicate == 'row_count' and source == {'literal': 0})
                empty = predicate in ('stdout_not_contains', 'stdout_bytes_at_most') or (predicate == 'row_count' and 'computation' in source) or check.get('compares') is not None
                words = step.get('call', {'words': step.get('words')}).get('words')
                target = max((w for w in offline if words is not None and list(w) == words[:len(w)]), key=len, default=None)
                credit = authored_credit(check, step, rb, entry, resolved,
                                         step_destructive=offline.get(target, {}).get('class') == 'destructive')
                pre = dict(runbook=rb['name'], step=step['name'], index=index, earlier=list(earlier),
                           predicate=predicate, path=check['path'], expected=expected, budget_seconds=step['budget_seconds'])
                params = dict(exit_codes=check['exit_codes'], expects_truncation=check.get('expects_truncation', False), compares=check.get('compares'))
                current.append(add(None, None, dim, params, entry, inv=inv, credit=credit,
                    selector=rb['name'] + '/' + step['name'] + '/' + str(index),
                    authored=dict(pre=pre, empty=empty, asserts=asserts), runs=[entry]))
            earlier.extend(current)


def authored_credit(check, step, rb, entry, resolved, step_destructive=False):
    """QA3, routes section 2, QL39, QL45 and QL46 placement conditions."""
    dim, predicate, source = check['dimension'], check['predicate'], check['expected']
    comps = [s['computation'] for s in (source, check['precondition']) if s and 'computation' in s]
    if any(c['captures'] or any('{CAPTURE:' in a for a in c['argv']) for c in comps):
        return False
    if dim in ('side-effect-integrity', 'pii-secret-hygiene', 'cli-mcp-parity'):
        return False
    if dim == 'graceful-failure' and not ((predicate == 'exit_code' and source.get('literal') not in (None, 0)) or (check['exit_codes'] and 0 not in check['exit_codes'])):
        return False
    conditions = {'output-conformance': ('stdout_json_equals', 'json_path_equals', 'row_count'), 'error-message-quality': ('stderr_contains',), 'token-economy': ('stdout_bytes_at_most',)}
    if dim in conditions and predicate not in conditions[dim]:
        return False
    if dim == 'destructive-guard' and not step_destructive:
        return False  # credit-and-routes.md section 2: the step's command is destructive.
    if dim in ('determinism', 'idempotency') and not check.get('compares'):
        return False
    if dim == 'determinism':
        same = ('predicate', 'path', 'expected')
        call = step.get('call', {'words': step.get('words')})
        if not any(other is not step and other.get('call', {'words': other.get('words')}) == call
                   and any(c['dimension'] == dim and all(c[k] == check[k] for k in same) for c in other['checks'])
                   for other in rb['steps']):
            return False
    if dim == 'idempotency':
        if not ('computation' in source and source['computation'].get('reads')):
            return False
        if not entry or sum(e == entry for _, e in resolved) < 2:
            return False
    if any(c.get('reads') for c in comps):
        if dim == 'response-correctness':
            return all(name == step['name'] for c in comps for name in c.get('reads', [])) and any(
                c['predicate'] == 'request_sequence' for c in step['checks'])
        if dim == 'completeness-signaling':
            return entry is not None and entry.get('end_marker') is not None
    if predicate in ('request_equals', 'request_sequence') and dim == 'flag-conformance':
        return 'tool' not in step.get('call', {})
    return True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('subject', type=Path)
    parser.add_argument('mode', choices=('live', 'replay'))
    parser.add_argument('--observations', type=Path)
    parser.add_argument('--selectors', action='store_true')
    parser.add_argument('--scope', choices=('conformance', 'conformance,destructive'), default='conformance')
    args = parser.parse_args()
    try:
        checks = build(ids.load(args.subject), args.mode, directory=args.subject.parent,
                       observations=ids.load(args.observations) if args.observations else None,
                       scope=args.scope.split(','))
        print('\n'.join(c['selector'] for c in checks) if args.selectors else ids.canon(checks))
        return 0
    except (ValueError, OSError, KeyError, TypeError, jsonschema.ValidationError) as exc:
        print('refused: ' + str(exc), file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
