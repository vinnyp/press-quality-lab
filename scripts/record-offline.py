#!/usr/bin/env python3
"""Manually generate QT5 recorder plans and record the real-route forms.

No engine is invoked. The tagged Go helper exposes caseassembly's independent
started-call oracle. Plans use case declarations, never the old form plans.
Run with --scratch NEW_DIRECTORY; --record explicitly enables subject execution.
Two runs per distinct budget are checked before any recording is published. Existing
output files are errors, including byte-identical files. Nothing runs in gate.
"""
import argparse
import concurrent.futures
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance-collection-1.5'
R = runpy.run_path(str(ROOT / 'scripts/record.py'))
C = runpy.run_path(str(ROOT / 'scripts/check-recordings.py'))
ROLES = ['read_first', 'unconfirmed', 'read_refused', 'flag', 'confirmed',
         'read_confirmed', 'read_last', 'read_repeat']


def identity(value):
    return R['canonical'](value)


def command(subject, words):
    candidates = [c for c in subject['commands'] if words[:len(c['words'])] == c['words']]
    return max(candidates, key=lambda c: len(c['words']),
               default={'words': [], 'budget_seconds': 10})


def call_inputs(key, subject):
    """QS6/7, QD2, QP20, QA4/7: literal inputs and ordering constraints."""
    result = {'key': key, 'env': {}}
    if key['home'] == 'empty':
        result['budget_seconds'] = 10
        return result
    cmd = command(subject, key['words'] or [])
    result['budget_seconds'] = cmd['budget_seconds']
    if 'refusal' in key:
        owner = next(c for c in subject['commands'] if c['words'] == key['refusal']['command'])
        result['env'] = owner['refusal'].get('env', {})
    elif key['computation'] is None:
        for setting in subject.get('offline', []):
            if cmd['words'] in setting['applies_to']:
                result['env'].update(setting['env'])
                if 'stdin' in setting:
                    result['stdin'] = setting['stdin']
    if key['home'] == 'planted':
        result['secret'] = {k: subject['secret'][k] for k in ('path', 'token')}
    if key['runbook'] is not None:
        book = next(b for b in subject['runbooks'] if b['name'] == key['runbook'])
        step = next(s for s in book['steps'] if s['name'] == key['step'])
        result['budget_seconds'] = step['budget_seconds']
        if key['computation'] is not None:
            candidates = []
            for check in step['checks']:
                expected = check.get('expected') or {}
                for candidate in (expected.get('computation'), check.get('precondition'), expected.get('precondition')):
                    if candidate and 'computation' in candidate:
                        candidate = candidate['computation']
                    if candidate and candidate.get('argv') == key['computation']:
                        candidates.append(candidate)
            if not candidates or any(c != candidates[0] for c in candidates):
                raise ValueError('ambiguous or absent computation declaration')
            spec = candidates[0]
            result['budget_seconds'] = spec['budget_seconds']
            result['declared_files'] = spec['declared_files']
            # Captures come from earlier real calls, never old recorded output.
            result['capture_steps'] = spec['captures']
    return result


def without_budget(spec):
    return {k: v for k, v in spec.items() if k != 'budget_seconds'}


def plans(rows):
    forms, owners, edges, findings, budgets = {}, {}, {}, [], {}
    for row in rows:
        form = row['form']
        if not row['calls']:
            continue
        target = forms.setdefault(form, {})
        graph = edges.setdefault(form, set())
        local = {}
        for key in row['calls']:
            name = identity(key)
            spec = call_inputs(key, row['subject'])
            R['check_key'](key)
            previous = target.get(name)
            budgets.setdefault((form, name), set()).add(spec['budget_seconds'])
            if previous is not None and without_budget(previous) != without_budget(spec):
                findings.append({'form': form, 'key': key, 'cases': [owners[(form, name)], row['id']],
                                 'cause': 'different recorder inputs for one key',
                                 'inputs': [previous, spec]})
            else:
                target[name] = spec
                owners[(form, name)] = row['id']
            local[name] = key
        # QA7: preserve each case's declared runbook step order. A computation
        # follows its step and precedes the next step; captures must be earlier.
        for book in row['subject'].get('runbooks', []):
            prior = []
            for step in book['steps']:
                members = [n for n, k in local.items() if k['runbook'] == book['name'] and k['step'] == step['name']]
                subject = [n for n in members if local[n]['computation'] is None]
                computations = [n for n in members if local[n]['computation'] is not None]
                graph.update((a, b) for a in prior for b in members)
                graph.update((a, b) for a in subject for b in computations)
                prior += members
        groups = {}
        for name, key in local.items():
            if 'refusal' in key:
                refusal = dict(key['refusal'])
                role = refusal.pop('role')
                groups.setdefault(identity(refusal), {})[role] = name
        for group in groups.values():
            ordered = [group[r] for r in ROLES if r in group]
            graph.update(zip(ordered, ordered[1:]))
    invalid = {f['form'] for f in findings}
    output = {}
    for form, entries in sorted(forms.items()):
        if form in invalid:
            continue
        ordered, remaining = [], set(entries)
        while remaining:
            ready = sorted(n for n in remaining if not any(b == n and a in remaining for a, b in edges[form]))
            if not ready:
                findings.append({'form': form, 'cause': 'case call ordering constraints conflict'})
                break
            for name in ready:
                ordered.append(entries[name])
                remaining.remove(name)
        if not remaining:
            output[form] = {'keys': ordered}
            multiple = [{'key': c['key'], 'budgets': sorted(budgets[(form, identity(c['key']))])}
                        for c in ordered if len(budgets[(form, identity(c['key']))]) > 1]
            if multiple:
                output[form]['multiple_budgets'] = multiple
                # Each variant is a whole form, preserving shared-home step order.
                # Calls without this budget retain one of their declared budgets.
                output[form]['runs'] = [
                    {'keys': [dict(c, budget_seconds=(budget if budget in budgets[(form, identity(c['key']))]
                                                    else min(budgets[(form, identity(c['key']))])))
                              for c in ordered]}
                    for budget in sorted({b for item in multiple for b in item['budgets']})]
    return output, findings


def validate(document, plan):
    problems = C['check_behaviour2'](document)
    expected = {identity(c['key']) for c in plan['keys']}
    actual = {identity(c['key']) for c in document['invocations']}
    if expected != actual:
        problems.append('recorded calls differ from independently derived plan')
    if problems:
        raise ValueError('; '.join(problems))


def agree(first, second):
    differences = list(R['differences'](first, second))
    if differences:
        raise ValueError('; '.join(differences))


def publish(source, destination):
    # Exclusive creation also handles a concurrent writer and dangling links.
    with destination.open('xb') as output:
        output.write(source.read_bytes())


def portable_sources(form):
    """QT5's source digest is a recording member too: both hosts must select it."""
    selected = []
    for system in ('darwin', 'linux'):
        env = dict(os.environ, GOOS=system, GOARCH='arm64', CGO_ENABLED='0',
                   GOPROXY='off', GOTOOLCHAIN='local', GOFLAGS='-mod=readonly')
        result = subprocess.run(['go', 'list', '-json', '-tags',
                                 'form_' + form.replace('-', '_'), './testdata/offline-subject'],
                                cwd=ROOT, env=env, capture_output=True, check=True)
        info = json.loads(result.stdout)
        selected.append(sorted(info.get('GoFiles', []) + info.get('CgoFiles', [])))
    if selected[0] != selected[1]:
        raise ValueError('platform-specific compiled source manifest: ' +
                         ', '.join(sorted(set(selected[0]) ^ set(selected[1]))))


def record_one(form, plan, scratch, output):
    started = time.monotonic()
    try:
        destination = output / (form + '.json')
        if destination.exists() or destination.is_symlink():
            raise ValueError('output already exists')
        plan_path = scratch / 'plans' / (form + '.json')
        source = KIT / 'subjects' / form
        nonprogram = ROOT / 'testdata/offline-subject' / (form + '.txt')
        if not nonprogram.is_file():
            portable_sources(form)
        docs = []
        runs = [(f'{index}-{repeat}', variant)
                for index, variant in enumerate(plan.get('runs', [{'keys': plan['keys']}]))
                for repeat in ('first', 'second')]
        first_target = None
        for run, variant in runs:
            plan_path.write_text(json.dumps(variant, indent=2) + '\n')
            target = scratch / (form + '-' + run + '.json')
            if first_target is None:
                first_target = target
            args = [sys.executable, '-I', '-B', str(ROOT / 'scripts/record.py'), form,
                    '--plan', str(plan_path), '--seed', str(source / 'seed'),
                    '--computation-root', str(source), '--output', str(target)]
            if nonprogram.is_file():
                args += ['--source', str(nonprogram)]
            result = subprocess.run(args, cwd=ROOT, capture_output=True,
                                    env=dict(os.environ, TMPDIR=str(scratch / 'temp')))
            (scratch / (form + '-' + run + '.log')).write_bytes(result.stdout + result.stderr)
            if result.returncode:
                raise ValueError('recorder refused ' + run + ' run')
            document = R['load'](target, preserved=True)
            validate(document, variant)
            docs.append(document)
        for document in docs[1:]:
            agree(docs[0], document)
        publish(first_target, destination)
        return {'form': form, 'seconds': round(time.monotonic() - started, 3), 'status': 'recorded'}
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        return {'form': form, 'seconds': round(time.monotonic() - started, 3),
                'status': 'finding', 'cause': str(error) if isinstance(error, ValueError) else type(error).__name__}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scratch', required=True, type=Path)
    parser.add_argument('--output', type=Path, default=ROOT / 'docs/specs/conformance/recordings')
    parser.add_argument('--record', action='store_true')
    parser.add_argument('--form', help='plan and record only this form')
    args = parser.parse_args()
    args.scratch.mkdir(exist_ok=True)
    for name in ('plans', 'first', 'second', 'temp'):
        (args.scratch / name).mkdir()
    result = subprocess.run(['go', 'run', '-tags', 'scripted', './scripts/record-plan-inputs'],
                            cwd=ROOT, capture_output=True, check=True)
    (args.scratch / 'inputs.json').write_bytes(result.stdout)
    routes = json.loads((ROOT / 'testdata/offline-case-match.json').read_text())
    real = {r['id'] for r in routes['cases'] if r['route'] == 'real'}
    rows = [r for r in json.loads(result.stdout) if r['id'] in real
            and (args.form is None or r['form'] == args.form)]
    generated, findings = plans(rows)
    for form, plan in generated.items():
        for item in plan.get('multiple_budgets', []):
            print(json.dumps(dict(form=form, **item)), flush=True)
        (args.scratch / 'plans' / (form + '.json')).write_text(json.dumps(plan, indent=2) + '\n')
    (args.scratch / 'plan-findings.json').write_text(json.dumps(findings, indent=2) + '\n')
    print(f'{len(generated)} plans; {len(findings)} input conflicts', flush=True)
    results = []
    if args.record:
        args.output.mkdir(parents=True, exist_ok=True)
        with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, (os.cpu_count() or 1) // 2)) as pool:
            futures = [pool.submit(record_one, form, plan, args.scratch, args.output) for form, plan in generated.items()]
            for future in concurrent.futures.as_completed(futures):
                row = future.result()
                results.append(row)
                print(json.dumps(row), flush=True)
    (args.scratch / 'results.json').write_text(json.dumps(results, indent=2) + '\n')
    return int(bool(findings) or any(r['status'] != 'recorded' for r in results))


if __name__ == '__main__':
    sys.exit(main())
