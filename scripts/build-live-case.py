"""Build judgment-only live case specifications using the independent mirrors.

Run with jsonschema 4.23.0. No collector is used to derive expected values.
"""
import argparse
import copy
from decimal import Decimal
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance-collection-1.2'
SPECS = ROOT / 'scripts/live-cases'
PROFILES = ROOT / 'scripts/live-profiles'


def module(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / (name + '.py'))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


required = module('live_required')
plans = module('stated_plan')
ids = required.ids


def write(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')


def validate(value, schema):
    from referencing import Registry, Resource
    schemas = [ids.load(p) for p in (KIT / 'schema').glob('*.json')]
    registry = Registry().with_resources((s['$id'], Resource.from_contents(s)) for s in schemas)
    required.jsonschema.Draft202012Validator(ids.load(KIT / 'schema' / schema), registry=registry).validate(value)


def pointer(document, path):
    if path == '':
        return document
    if not path.startswith('/'):
        raise ValueError('JSON Patch path must be a JSON pointer')
    for part in path[1:].split('/'):
        part = part.replace('~1', '/').replace('~0', '~')
        document = document[int(part)] if isinstance(document, list) else document[part]
    return document


def patch(document, operations):
    """RFC 6902 operations, including root operations and array insertion."""
    document = copy.deepcopy(document)
    for op in operations:
        kind, path = op['op'], op['path']
        if kind == 'test':
            if ids.canon(pointer(document, path)) != ids.canon(op['value']):
                raise ValueError('JSON Patch test failed: ' + path)
            continue
        value = copy.deepcopy(pointer(document, op['from'])) if kind in ('copy', 'move') else copy.deepcopy(op.get('value'))
        if kind == 'move':
            if path.startswith(op['from'] + '/'):
                raise ValueError('JSON Patch move into descendant')
            document = patch(document, [dict(op='remove', path=op['from'])])
        if kind not in ('add', 'remove', 'replace', 'copy', 'move'):
            raise ValueError('unknown JSON Patch operation: ' + kind)
        if path == '':
            document = None if kind == 'remove' else value
            continue
        parent_path, _, raw = path.rpartition('/')
        parent = pointer(document, parent_path)
        part = raw.replace('~1', '/').replace('~0', '~')
        if isinstance(parent, list):
            index = len(parent) if part == '-' else int(part)
            if index < 0 or index > len(parent):
                raise ValueError('JSON Patch array index outside bounds')
            if kind in ('remove', 'replace'):
                parent[index]  # require an existing element
            if kind == 'remove':
                del parent[index]
            elif kind == 'replace':
                parent[index] = value
            else:
                parent.insert(index, value)
        else:
            if kind in ('remove', 'replace') and part not in parent:
                raise ValueError('JSON Patch path does not exist: ' + path)
            if kind == 'remove':
                del parent[part]
            else:
                parent[part] = value
    return document


def enumerate_spec(spec, mode=None):
    if spec['profile'] not in ('cli', 'mcp'):
        raise ValueError('unknown profile')
    subject = patch(ids.load(PROFILES / (spec['profile'] + '.json')), spec.get('patch', []))
    observations = spec.get('observations', ids.load(PROFILES / (spec['profile'] + '.observations.json')))
    rows = required.build(subject, mode or spec['mode'], directory=PROFILES, observations=observations)
    return subject, rows


def outcomes(rows, values):
    selectors = {r['selector'] for r in rows}
    if selectors != set(values):
        raise ValueError('selector mismatch: missing=' + repr(sorted(selectors - set(values))) + ' extra=' + repr(sorted(set(values) - selectors)))
    result = []
    for row in rows:
        value = values[row['selector']]
        if value == '?':
            raise ValueError('undecided outcome: ' + row['selector'])
        if value == 'held':
            value = {'held': True}
        if not isinstance(value, dict) or len(set(value) & {'held', 'not_held', 'not_observed'}) != 1:
            raise ValueError('invalid outcome: ' + row['selector'])
        kind = next(k for k in ('held', 'not_held', 'not_observed') if k in value)
        if kind == 'held' and value[kind] is not True:
            raise ValueError('held must be true: ' + row['selector'])
        if kind == 'not_observed' and 'cause' not in value:
            raise ValueError('not_observed requires cause: ' + row['selector'])
        if set(value) - {kind, 'target_size', 'precondition_observed', 'cause'}:
            raise ValueError('unknown outcome field')
        evaluated = kind == 'held' or (kind == 'not_held' and value[kind] == 'predicate')
        if row['required']['empty_satisfiable'] and evaluated and 'target_size' not in value:
            raise ValueError('QE8 requires target_size: ' + row['selector'])
        if row['required']['asserts_emptiness'] and kind != 'not_observed' and 'precondition_observed' not in value:
            raise ValueError('QE8 requires precondition_observed: ' + row['selector'])
        result.append(dict(check_id=row['id'], outcome=kind,
            reason=value[kind] if kind == 'not_observed' else None,
            failure_kind=value[kind] if kind == 'not_held' else None,
            target_size=value.get('target_size'), precondition_observed=value.get('precondition_observed'),
            tier=row['targets'][0]['tier'], expected=None, observed=None,
            targets=row['targets'], evaluator=dict(kind='deterministic', model=None)))
    return result


def check_spec(spec):
    subject, rows = enumerate_spec(spec)
    evidence = [] if spec.get('plan_only') else outcomes(rows, spec['outcomes'])
    nonheld = {r['selector'] for r, e in zip(rows, evidence) if e['outcome'] != 'held'}
    if spec['named'] is not None and spec['named'] not in nonheld:
        raise ValueError('named must select a non-held check')
    schema = ids.load(KIT / 'schema/case.schema.json')['properties']['covers']
    required.jsonschema.Draft202012Validator(schema).validate(spec['covers'])
    if not (ROOT / 'testdata/fake-api' / (spec['fixture'] + '.json')).is_file():
        raise ValueError('unknown fixture')
    switches = ids.load(ROOT / 'testdata/fake-api/switches.json')
    if any(not isinstance(s, dict) and s not in switches for s in spec['switches']):
        raise ValueError('unknown switch')
    if not spec.get('plan_only') and not spec['refusal'] and spec['replay'] != 'same':
        if spec['replay']['exempt'] not in ('timing', 'unusable_or_incomplete', 'diverging', 'masked_part'):
            raise ValueError('unknown QT6 replay exemption')
        _, replay_rows = enumerate_spec(spec, 'replay')
        outcomes(replay_rows, spec['replay']['outcomes'])
    if spec.get('plan_only') and spec['mode'] != 'live':
        raise ValueError('plan_only requires live mode')
    if spec.get('unset') and (spec['mode'] != 'live' or spec.get('plan_only')):
        raise ValueError('unset requires a live grade')
    return subject, rows, evidence


def scaffold(profile, operations=None):
    spec = dict(profile=profile, patch=operations or [], form='known_good', fixture='default', switches=[], seams=[],
        request='grade', scope=['conformance'], mode='live', approval='digest', baseline=None,
        rules=[], covers=[], named=None, twin=None, observations=ids.load(PROFILES / (profile + '.observations.json')),
        outcomes={}, observed=dict(calls=[], exchanges=[], refusals=[], refusals_not_kept=0, complete=True, behaviours={}),
        refusal=None, ends_early=False, replay='same', notes=[])
    _, rows = enumerate_spec(spec)
    spec['outcomes'] = {r['selector']: '?' for r in rows}
    return spec


def invocation_keys(subject, rows, observations):
    """QL43 family order and QL56 keys; checks sharing a run share a key."""
    keys = []
    counts = {}
    def probe(family, probe, words):
        identity = ids.canon([family, probe, words])
        counts[identity] = counts.get(identity, 0) + 1
        keys.append(dict(kind='probe', family=family, probe=probe, words=words, occurrence=counts[identity]))
    mcp = subject['live']['mcp']
    start = None
    tool_position = 0
    steps = set()
    for row in rows:
        f, p, pre = row['family'], row['probe'], row['preimage']
        inv = pre['invocation']
        if f == 'discovery':
            for words in observations['help_walk']:
                probe(f, p, words)
        elif f == 'key_leak':
            continue
        elif f == 'mcp':
            if p == 'start':
                start = dict(kind='server_start', runbook=None, family='mcp', occurrence=1)
                keys.append(start)
            elif p in ('listing', 'bounding'):
                continue
            elif p == 'forced_budget':
                budget = mcp['output_budget']
                for i in range(1, 4):
                    forced = dict(kind='server_start', runbook=None, family='mcp', occurrence=i + 1)
                    keys.append(forced)
                    args = copy.deepcopy(budget['arguments'])
                    setting = budget['setting']
                    if 'argument' in setting:
                        if i == 2:
                            args[setting['argument']] = 1024 if budget['unit'] == 'bytes' else 2
                    keys.append(dict(kind='tool_call', start=forced, tool=budget['tool'], arguments=args, position=1))
            else:
                tool_position += 1
                args = inv['arguments'][-1] if p == 'recovers' else inv['arguments']
                keys.append(dict(kind='tool_call', start=start, tool=inv['tool'], arguments=args, position=tool_position))
        elif f == 'sync':
            sync = subject['live']['sync']
            words = sync['command'] if p == 'run' else None
            if p in ('list', 'completeness'):
                if p == 'completeness':
                    continue
                words = sync['list']['words'] + sync['list']['store_only_args']
            elif p in ('search', 'nonsense'):
                # QL53 derives query text from the sampled record field.
                fixture = observations.get('search_queries')
                if fixture is None:
                    records = ids.load(ROOT / 'testdata/fake-api/default.json')['resources'][0]['records']
                    fixture = [next(r['name'] for r in records if r['id'] == key) for key in observations['search_samples']]
                queries = fixture if p == 'search' else ['zq-pql-no-such-record-7b3e']
                for query in queries:
                    probe(f, p, sync['search']['words'] + sync['search']['store_only_args'] + [sync['search']['query']['flag'] + '=' + query])
                continue
            elif p == 'count':
                words = sync['count']['words'] + sync['count']['store_only_args']
            elif p == 'enumeration':
                for when in ('before', 'after'):
                    keys.append(dict(kind='enumeration', when=when, page=1))
                continue
            if words is not None:
                probe(f, p, words)
        elif f is None:
            identity = (pre['runbook'], pre['step'])
            if identity in steps:
                continue
            steps.add(identity)
            runbooks = subject['runbooks'] + subject['live']['runbooks']
            rb = next(r for r in runbooks if r['name'] == pre['runbook'])
            pos = next(i for i, s in enumerate(rb['steps'], 1) if s['name'] == pre['step'])
            if 'words' in inv:
                keys.append(dict(kind='step', runbook=identity[0], step=identity[1], position=pos,
                    words=inv['words'] + inv['args'], env=sorted(subject['live']['env'])))
            else:
                server = dict(kind='server_start', runbook=identity[0], family=None, occurrence=1)
                if server not in keys:
                    keys.append(server)
                keys.append(dict(kind='tool_call', start=server, tool=inv['tool'], arguments=inv['arguments'], position=pos))
        elif inv is not None:
            words = inv['words'] + inv['args']
            for _ in range(2 if f == 'determinism' else 1):
                probe(f, p, words)
    return keys


def judge(binary, document):
    result = subprocess.run([str(binary), 'judge'], input=ids.canon(document), text=True, capture_output=True, check=False)
    if result.returncode not in (0, 1, 2, 3, 4, 5, 6):
        raise ValueError('judge failed: ' + result.stderr)
    output = json.loads(result.stdout)
    if output['outcome'] != 'verdict':
        raise ValueError('judge rejected builder input: ' + result.stdout)
    return output


def behaviour_counts(subject, rows, results, observed_tags):
    """QL50 placement and qualifying counts; observed tags mark own 401/403s."""
    if not isinstance(observed_tags, dict) or set(observed_tags) - {r['selector'] for r in rows}:
        raise ValueError('behaviour tags must map known selectors')
    buckets = {name: dict(behaviour=name, qualifying=0, judged=0)
        for name in ('response_handling', 'sync', 'mcp', 'auth_and_errors')}
    for row in rows:
        if not row['required']['crediting']:
            continue
        f, p, pre = row['family'], row['probe'], row['preimage']
        tag = observed_tags.get(row['selector'])
        if tag is not None:
            if tag != 'auth_and_errors':
                raise ValueError('only an own 401/403 overrides a behaviour tag')
            qualifies = True
        elif f == 'sync' or (f is None and row['dimension'] == 'idempotency'):
            tag = 'sync'
            qualifies = f is None or p in ('list', 'search', 'nonsense', 'count', 'completeness', 'enumeration')
        elif f == 'mcp' or (pre['invocation'] and 'tool' in pre['invocation']):
            tag = 'mcp'
            tools = subject['live']['mcp']['tools']
            qualifies = f == 'mcp' and p == 'call' and next(t for t in tools if t['name'] == pre['invocation']['tool'])['calls']['min'] >= 1
        elif f == 'error_path':
            tag, qualifies = 'auth_and_errors', p == 'canary_bad_key'
        else:
            tag = 'response_handling'
            qualifies = bool(pre['expected'] and pre['expected'].get('reads'))
        if qualifies:
            buckets[tag]['qualifying'] += 1
            buckets[tag]['judged'] += results[row['id']]['result'] != 'unobserved'
    return [bucket for bucket in buckets.values() if bucket['qualifying']]


GENERATED_FILES = {'case.json', 'subject.json', 'input.json', 'preimages.json', 'plan.json', 'baseline.json'}


def prune_case(directory, keep):
    """Remove only this builder's obsolete files; foreign files fail closed."""
    if not directory.exists():
        return
    entries = list(directory.iterdir())
    if any(p.name not in GENERATED_FILES or not p.is_file() or p.is_symlink() for p in entries):
        raise ValueError('foreign file in generated case: ' + directory.name)
    for path in entries:
        if path.name not in keep:
            path.unlink()
    if not keep:
        directory.rmdir()


def stated_plan(subject_path, spec, binary):
    plan = plans.build(subject_path, request=spec['request'], scope=spec['scope'], nonce='0' * 32,
        binary=binary, relay=binary)
    for name in ('binary', 'relay'):
        plan['digests'][name] = '0' * 64
    subject = ids.load(subject_path)
    if isinstance(subject['live']['mcp'], dict) and subject['live']['mcp']['executable']:
        plan['digests']['mcp_executable'] = '0' * 64
    return plan


def build_derivation(spec, case_id, binary, directory, subject):
    plan = stated_plan(directory / 'subject.json', spec, binary)
    if plan:
        write(directory / 'plan.json', plan)
    summary = dict(plan=dict(digest='0' * 64, **plan['totals']), recording_digest=None,
        complete=False, families=[], authored=dict(judged=0, not_measured=0), behaviours=[],
        exchanges=[], refusals=[], refusals_not_kept=0, cost_report=None) if plan else None
    report = dict(report_version='2', host=dict(os_version=None, os_build=None, arch=None), standing='none', baseline_standing=None,
        withdrawn=[], mode=spec['mode'], live=dict(grade_id=None, summary=summary), refusal=None)
    live = dict(fixture=spec['fixture'], switches=spec['switches'], plan='plan.json' if plan else None,
        approval=spec['approval'], recording=spec.get('recording') if spec['mode'] == 'replay' else None,
        replay_twin=None, seams=([dict(name='origin-map', value=subject['live']['origin'] + '=127.0.0.1:0')]
            if spec['mode'] == 'live' else []) + spec['seams'])
    for field in ('plan_only', 'unset'):
        if spec.get(field):
            live[field] = spec[field]
    case = dict(id=case_id, rules=spec['rules'], kind='derivation-only',
        expect=dict(exit_code=6, rule='QL26', report=report), twin=None,
        input=dict(subject_file='subject.json', request=spec['request'], scope=spec['scope'], form=spec['form'],
            baseline=None, fixtures=[], verifier=None, host=None, mode=spec['mode'], live=live),
        named_check=None, invocations=[], covers=spec['covers'],
        live_expect=dict(causes=[], plan_digest_matches=True if plan else None,
            observed_calls=0, refusal=None))
    validate(case, 'case.schema.json')
    validate(report, 'json-report.schema.json')
    write(directory / 'case.json', case)
    prune_case(directory, {'case.json', 'subject.json'} | ({'plan.json'} if plan else set()))
    return case


def build_one(spec, case_id, twin_id, binary, destination):
    subject, rows, evidence = check_spec(spec)
    mode = spec['mode']
    case_dir = destination / case_id
    write(case_dir / 'subject.json', subject)
    if spec.get('plan_only'):
        return build_derivation(spec, case_id, binary, case_dir, subject)
    document = dict(request=spec['request'], scope=spec['scope'], claimed_tier='live', subject_facts=subject['facts'],
        required=sorted([r['required'] for r in rows], key=lambda r: r['id']),
        evidence=sorted(evidence, key=lambda e: e['check_id']), trials=[], markers=subject['markers'], baseline=spec['baseline'], retired=[], accepted_regressions=[])
    validate(document, 'judge-input.schema.json')
    if not spec['refusal']:
        write(case_dir / 'input.json', document)
        write(case_dir / 'preimages.json', {r['id']: r['preimage'] for r in rows})
    plan = None
    if mode == 'live':
        # QT6 replaces these artifact digests and nonce before comparison.
        plan = stated_plan(case_dir / 'subject.json', spec, binary)
        write(case_dir / 'plan.json', plan)
    output = judge(binary, document)
    results = {r['id']: r for r in output['checks']}
    obs = spec['observed']
    families = []
    authored = dict(judged=0, not_measured=0)
    for row, e in zip(rows, evidence):
        if row['family'] is None:
            bucket = authored
        else:
            bucket = next((b for b in families if b['family'] == row['family']), None)
            if bucket is None:
                bucket = dict(family=row['family'], judged=0, not_measured=0)
                families.append(bucket)
        bucket['not_measured' if results[row['id']]['result'] == 'unobserved' else 'judged'] += 1
    order = 'discovery bare byte_bound exit_codes store_unchanged determinism source_label error_path mcp sync key_leak'.split()
    families.sort(key=lambda b: order.index(b['family']))
    costs = []
    if mode == 'live':
        entries = subject['live']['commands']
        mcp = subject['live']['mcp']
        entries = [({'words': c['words']}, c['cost_per_call']) for c in entries] + ([({'tool': t['name']}, t['cost_per_call']) for t in mcp['tools']] if isinstance(mcp, dict) else [])
        for row in obs['calls']:
            price = '0' if row['target'].get('engine') else next(p for t, p in entries if t == row['target'])
            costs.append(dict(target=row['target'], calls=row['calls'], cost=plans.decimal_text(Decimal(price) * row['calls'])))
    cost_report = dict(calls=costs, total_calls=sum(r['calls'] for r in costs),
        total_cost=plans.decimal_text(sum((Decimal(r['cost']) for r in costs), Decimal(0))), overruns=[], bypass_counted=False) if mode == 'live' else None
    if cost_report is not None:
        for row in costs:
            target = row['target']
            if target.get('engine') == 'identity_check':
                continue
            maximum = next((r['max_calls'] for r in plan['invocations'] if r['target'] == target),
                plan['enumerations']['max_pages'] if target.get('engine') == 'enumeration' else 0)
            excess = max(0, row['calls'] - maximum)
            if excess:
                price = Decimal(row['cost']) / row['calls']
                cost_report['overruns'].append(dict(target=target, calls_over=excess, cost_over=plans.decimal_text(price * excess)))
    summary = dict(plan=dict(digest='0' * 64, **plan['totals']) if plan else None,
        recording_digest='0' * 64, complete=obs['complete'], families=families, authored=authored,
        behaviours=behaviour_counts(subject, rows, results, obs['behaviours']), exchanges=obs['exchanges'], refusals=obs['refusals'],
        refusals_not_kept=obs['refusals_not_kept'], cost_report=cost_report)
    if spec['refusal']:
        summary.update(recording_digest=None, complete=False, families=[], authored=dict(judged=0, not_measured=0),
            behaviours=[], exchanges=[], refusals=[], refusals_not_kept=0, cost_report=None)
    host = dict(os_version=None, os_build=None, arch=None)
    report = dict(report_version='2', host=host, standing='none', baseline_standing=None, withdrawn=[], mode=mode,
        live=dict(grade_id='0' * 32 if mode == 'live' and not spec['refusal'] else None, summary=summary), refusal=spec['refusal'])
    expect = dict(exit_code=output['exit_code'], judge_output=output, host=host, standing='none', baseline_standing=None, report=report, machine_facts=True)
    if spec['ends_early']:
        # QT6: the engine exits 70 whatever the verdict; the case runner compares
        # the judge's own exit, which judge_exit_code holds.
        expect['judge_exit_code'] = output['exit_code']
        expect['exit_code'] = 70
    kind = 'judge-checked'
    if spec['refusal']:
        kind = 'derivation-only'
        expect = dict(exit_code=2, rule=spec['refusal']['rule'], report=report)
    causes = [dict(check_id=r['id'], cause=spec['outcomes'][r['selector']]['cause']) for r in rows
        if isinstance(spec['outcomes'][r['selector']], dict) and spec['outcomes'][r['selector']].get('cause')]
    observations = spec.get('observations', ids.load(PROFILES / (spec['profile'] + '.observations.json')))
    case = dict(id=case_id, rules=spec['rules'], kind=kind, expect=expect, twin=spec['twin'],
        input=dict(subject_file='subject.json', request=spec['request'], scope=spec['scope'], form=spec['form'], baseline=None,
            fixtures=[], verifier=None, host=None, mode=mode, live=dict(fixture=spec['fixture'], switches=spec['switches'],
                plan='plan.json' if plan else None, approval=spec['approval'], recording=spec.get('recording', 'twin') if mode == 'replay' else None,
                replay_twin=twin_id, seams=([dict(name='origin-map', value=subject['live']['origin'] + '=127.0.0.1:0')] if mode == 'live' else []) + spec['seams'])),
        named_check=next((r['id'] for r in rows if r['selector'] == spec['named']), None),
        invocations=[] if kind == 'derivation-only' else invocation_keys(subject, rows, observations), covers=spec['covers'],
        live_expect=dict(causes=causes, plan_digest_matches=True if mode == 'live' else None,
            observed_calls=sum(r['calls'] for r in obs['calls'] if r['target'].get('engine') != 'identity_check') if mode == 'live' else None, refusal=spec['refusal']))
    if spec.get('unset'):
        case['input']['live']['unset'] = spec['unset']
    validate(case, 'case.schema.json')
    write(case_dir / 'case.json', case)
    keep = {'case.json', 'subject.json'}
    if kind == 'judge-checked':
        keep.update(('input.json', 'preimages.json'))
    if plan is not None:
        keep.add('plan.json')
    prune_case(case_dir, keep)
    return case


def build_specs(paths, *, binary, destination=None, mapping_file=None, cases_md=None):
    destination = destination or KIT / 'cases'
    mapping_file = mapping_file or SPECS / 'ids.json'
    cases_md = cases_md or KIT / 'CASES.md'
    mapping = ids.load(mapping_file) if mapping_file.exists() else {}
    highest = max([int(p.name[5:]) for p in destination.glob('case-*') if re.fullmatch(r'case-[0-9]+', p.name)] +
                  [int(i[5:]) for v in mapping.values() for i in v.values()] + [0])
    specifications = []
    for path in sorted(paths):
        spec = ids.load(path)
        check_spec(spec)
        if spec['mode'] == 'replay' and 'recording' not in spec:
            raise ValueError('standalone replay requires a recording-set source; QT6 does not infer one from the form')
        name = path.stem
        twin = spec['mode'] == 'live' and not spec['refusal'] and not spec.get('plan_only') and not spec['ends_early']
        allocation = mapping.setdefault(name, {})
        for label in ['case'] + (['replay'] if twin else []):
            if label not in allocation:
                highest += 1
                allocation[label] = 'case-' + str(highest).zfill(3)
        specifications.append((name, spec, twin))
    result = []
    for name, spec, twin in specifications:
        allocation = mapping[name]
        if spec['twin'] is not None:
            target = Path(spec['twin']).stem
            if target not in mapping:
                raise ValueError('unallocated one-input twin spec: ' + target + '; build --all first')
            spec = copy.deepcopy(spec)
            spec['twin'] = mapping[target]['case']
        if not twin and 'replay' in allocation:
            prune_case(destination / allocation['replay'], set())
        result.append(build_one(spec, allocation['case'], allocation.get('replay') if twin else None, binary, destination))
        if twin:
            replay = copy.deepcopy(spec)
            replay.update(mode='replay', approval='not_needed', twin=None, seams=[])
            replay.pop('unset', None)
            if spec['replay'] != 'same':
                replay['outcomes'] = spec['replay']['outcomes']
            result.append(build_one(replay, allocation['replay'], None, binary, destination))
    write(mapping_file, mapping)
    heading = '## Live and replay cases\n'
    text = cases_md.read_text() if cases_md.exists() else ''
    prefix = text.split(heading)[0].rstrip()
    lines = []
    for allocation in mapping.values():
        for case_id in allocation.values():
            path = destination / case_id / 'case.json'
            if path.exists():
                case = ids.load(path)
                lines.append('| ' + case_id + ' | ' + case['input']['mode'] + ' | ' + ', '.join(case['rules']) + ' |')
    cases_md.write_text(prefix + '\n\n' + heading + '\nGenerated by `scripts/build-live-case.py`; edit the specs in `scripts/live-cases/`.\n\n| Case | Mode | Rules |\n|---|---|---|\n' + '\n'.join(sorted(lines)) + '\n')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    skeleton = commands.add_parser('scaffold')
    skeleton.add_argument('profile', choices=('cli', 'mcp'))
    skeleton.add_argument('patch', nargs='?', type=Path)
    build = commands.add_parser('build')
    build.add_argument('spec', nargs='?', type=Path)
    build.add_argument('--all', action='store_true')
    args = parser.parse_args()
    try:
        if args.command == 'scaffold':
            print(json.dumps(scaffold(args.profile, ids.load(args.patch) if args.patch else None), indent=2))
        else:
            paths = sorted(p for p in SPECS.glob('*.json') if p.name != 'ids.json') if args.all else [args.spec]
            if not paths or paths == [None]:
                raise ValueError('supply a spec or --all')
            with tempfile.TemporaryDirectory(prefix='pql-case-judge-') as tmp:
                binary = Path(tmp) / 'pql'
                subprocess.run(['go', 'build', '-o', str(binary), './cmd/pql'], cwd=ROOT, check=True)
                for case in build_specs(paths, binary=binary):
                    print(case['id'])
        return 0
    except (ValueError, OSError, KeyError, TypeError, IndexError, required.jsonschema.ValidationError, subprocess.CalledProcessError) as exc:
        print('refused: ' + str(exc), file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
