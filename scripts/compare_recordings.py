#!/usr/bin/env python3
"""Compare independent recorder runs with sealed program facts and known deltas.

Run manually, outside check.sh: python -I -B scripts/compare_recordings.py
No recording is added to the repository. --form restricts a diagnostic run.
The historical kit stores offline behaviour under behaviour/, not recordings/.
"""
import argparse
import copy
import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance-collection-1.5'
R = runpy.run_path(str(ROOT / 'scripts/record.py'))
FIELDS = ('end', 'stdout.bytes', 'stdout.sha256', 'stdout.cut', 'stdout.head', 'stdout.kept',
          'stderr.bytes', 'stderr.sha256', 'stderr.cut', 'stderr.head', 'stderr.kept',
          'home_changes.changes')


def diagnostic_privacy(data, names=None, executable=False):
    """Preserve refusal, and show its text with host identities redacted."""
    original = R['privacy']
    try:
        return original(data, names, executable)
    except ValueError as error:
        names = R['private_names']() if names is None else names
        offending = ''
        for text in R['decoded_texts'](data):
            try:
                original(text, names, executable)
            except ValueError:
                offending = text
        for name in sorted(names, key=len, reverse=True):
            offending = offending.replace(name, '<private>')
        raise ValueError(str(error) + ': ' + repr(offending[:320])) from None


def identity(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':'))


def read(path):
    return json.loads(path.read_text())


def value(run, field):
    result = run
    for part in field.split('.'):
        if not isinstance(result, dict):
            return None
        result = result.get(part)
    return result


def projection(run, old=False):
    result = copy.deepcopy(run)
    end = {'kind': 'could_not_start'} if old and result.get('markers', {}).get('could_not_start') else result['end']
    result['end'] = {k: end[k] for k in ('kind', 'code', 'signal') if k in end}
    result['end']['budget'] = end.get('by') == 'budget'
    if not old:
        result['home_changes'] = {'changes': result['home_changes']}
    return result


def compare(case, key, before, after, deltas):
    """Compare every fact, with exact known replacements, never a wildcard."""
    problems, messages = [], []
    for field in FIELDS:
        expected, actual = value(before, field), value(after, field)
        rows = [r for r in deltas if r['case'] == case and r['key'] == key and r['field'] == field]
        if field in ('home_changes.changes', 'leak_scan.leaks'):
            expected = sorted(expected or [], key=identity)
            actual = sorted(actual or [], key=identity)
        if field == 'end' and expected == actual and isinstance(actual, dict) and actual.get('kind') == 'could_not_start':
            # QT5 now represents the exec failure directly on both sides; the
            # historical launcher-exit replacement does not describe this end.
            messages.append(f'{case} end: exec failure agrees; legacy launcher-exit delta no longer applies')
            continue
        if rows:
            row, = rows
            replacement = row['expected'].get({'darwin': 'darwin', 'linux': 'linux'}[sys.platform], row['expected'].get('all'))
            if field in ('home_changes.changes', 'leak_scan.leaks'):
                replacement = sorted(replacement or [], key=identity)
            messages.append(f"{case} {field}: {row['mechanism']}: {row['reason']}")
            if actual != replacement:
                problems.append(f'{case} {field}: differs from the stated replacement')
            elif actual == expected:
                problems.append(f'{case} {field}: stated difference is stale')
        elif actual != expected:
            stream, _, member = field.partition('.')
            if stream in ('stdout', 'stderr') and member in ('head', 'kept'):
                known = [r for r in deltas if r['case'] == case and r['key'] == key
                         and r['field'] == stream + '.sha256']
                if known:
                    # A known exact digest change covers its head and kept
                    # spelling too; the sha256 field is checked above.
                    messages.append(f"{case} {field}: {known[0]['reason']}")
                    continue
                if member == 'kept' and expected is None:
                    messages.append(f'{case} {field}: old recording omitted kept bytes; count, digest, cut and head compared')
                    continue
            # Counts and digests already identify an unexplained byte change.
            # Never publish raw new output that might contain private text.
            problems.append(f'{case} {field}: unexplained difference')
    return problems, messages


def calls(form, cases):
    """The sealed form plan supplies budgets; cases supply literal inputs."""
    specs = {identity(c['key']): c for c in read(ROOT / f'testdata/offline-subject/plans/{form}.json')['invocations']}
    needed, owners = {}, {}
    for path, case in cases:
        subject = read(path.parent / case['input']['subject_file'])
        for key in case['invocations']:
            name = identity(key)
            owners.setdefault(name, []).append(case['id'])
            if name in needed:
                continue
            spec = copy.deepcopy(specs[name])
            spec.pop('store_control', None)
            spec.pop('planted', None)
            env = {}
            if 'refusal' in key:
                command = next(c for c in subject['commands'] if c['words'] == key['refusal']['command'])
                env = command['refusal'].get('env', {})
            elif key['home'] != 'empty' and key['computation'] is None:
                command = max((c for c in subject['commands'] if key['words'][:len(c['words'])] == c['words']),
                              key=lambda c: len(c['words']), default={'words': []})
                for setting in subject['offline']:
                    if command['words'] in setting['applies_to']:
                        env.update(setting['env'])
                        if 'stdin' in setting:
                            spec['stdin'] = setting['stdin']
            spec['env'] = env
            if key['computation']:
                for book in subject['runbooks']:
                    for step in book['steps']:
                        for check in step['checks']:
                            candidates = [check['expected'].get('computation'), check.get('precondition')]
                            for candidate in candidates:
                                if candidate and candidate.get('computation'):
                                    candidate = candidate['computation']
                                if candidate and candidate['argv'] == key['computation']:
                                    spec['declared_files'] = candidate['declared_files']
            if key['home'] == 'planted':
                spec['secret'] = {k: subject['secret'][k] for k in ('path', 'token')}
            needed[name] = spec
    # The form plan preserves runbook and refusal order across the union.
    ordered = [needed[identity(c['key'])] for c in specs.values() if identity(c['key']) in needed]
    return {'keys': ordered}, owners


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--form', action='append')
    args = parser.parse_args()
    cases = {}
    for path in sorted((KIT / 'cases').glob('*/case.json')):
        case = read(path)
        if case['input']['mode'] == 'offline' and case['input']['verifier'] == 'scripted':
            cases.setdefault(case['input']['form'], []).append((path, case))
    if args.form and set(args.form) - cases.keys():
        parser.error('requested form has no sealed offline case')
    deltas = read(ROOT / 'testdata/real-runs/expected-differences.json')['differences']
    failures = 0
    R['record'].__globals__['privacy'] = diagnostic_privacy
    with tempfile.TemporaryDirectory(prefix='pql-compare-') as temp:
        for form, entries in sorted(cases.items()):
            if args.form and form not in args.form:
                continue
            print(f'{form}: recording', flush=True)
            try:
                plan, owners = calls(form, entries)
                output = Path(temp) / (form + '.json')
                source = KIT / 'subjects' / form
                # This fixture deliberately exercises an exec failure.
                nonprogram = ROOT / 'testdata/offline-subject' / (form + '.txt')
                R['record'](form, plan, source / 'seed', output,
                            source=nonprogram if nonprogram.is_file() else None, computation_root=source)
                recorded = {identity(e['key']): projection(e['run']) for e in read(output)['invocations']}
                sealed = read(KIT / 'behaviour' / (form + '.json'))
                count = 0
                for entry in sealed['invocations']:
                    name = identity(entry['key'])
                    if name not in owners:
                        continue
                    # real_runs_test.go uses unconfined when supplied, otherwise
                    # the first confined run. Only program facts are compared.
                    old = projection(entry.get('unconfined') or entry['confined'][0], old=True)
                    for case in owners[name]:
                        problems, messages = compare(case, entry['key'], old, recorded[name], deltas)
                        for message in messages + problems:
                            print(f'{form}: {message}', flush=True)
                        failures += len(problems)
                    count += 1
                if count != len(recorded):
                    raise ValueError('sealed recording is missing a required key')
                print(f'{form}: compared {count} keys', flush=True)
            except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError) as error:
                # Error messages from the recorder are fixed, without private
                # output; OSError paths and argv are deliberately not printed.
                reason = str(error) if isinstance(error, ValueError) else type(error).__name__
                print(f'{form}: REFUSED: {reason}', flush=True)
                failures += 1
    print(f'comparison problems: {failures}')
    return int(bool(failures))


if __name__ == '__main__':
    sys.exit(main())
