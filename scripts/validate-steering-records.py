#!/usr/bin/env python3
"""Validate the scripted steering walk's copied records and trial-store files."""
import argparse
import json
from pathlib import Path
import re
import sys


# These cases need a special subject that a later change supplies.
SPECIAL_SUBJECT_CASES = frozenset({
    'case-238', 'case-239', 'case-241', 'case-243', 'case-244',
})


def pending_entries(path):
    entries = set()
    for line in path.read_text().splitlines():
        if not line.strip() or line.startswith('#'):
            continue
        name, separator, cause = line.partition(' ')
        if not separator or not cause.strip() or name in entries:
            raise ValueError('invalid pending entry: ' + line)
        entries.add(name)
    return entries


def inventory(kit, pending):
    cases = {}
    phase_seven = set()
    for path in sorted((kit / 'cases').glob('*/case.json')):
        case = json.loads(path.read_text())
        if case['id'] != path.parent.name:
            raise ValueError('case id mismatch: ' + path.parent.name)
        if case['phase'] not in (6, 7):
            raise ValueError('unknown phase: ' + case['id'])
        cases[case['id']] = case['steps']
        if case['phase'] == 7:
            phase_seven.add(case['id'])
    if not cases:
        raise ValueError('no cases found')
    invalid = pending - (phase_seven & SPECIAL_SUBJECT_CASES)
    if invalid:
        raise ValueError('invalid pending cases: ' + ', '.join(sorted(invalid)))
    return cases


def store_schema(path):
    name = path.name
    if name == 'frozen.json' or re.fullmatch(r'frozen-[1-9][0-9]*\.json', name):
        return 'frozen-list'
    schemas = {'pools.json': 'pool-sequence', 'launch.json': 'launch-record',
               'process.json': 'process-record', 'sent.json': 'prompt-sent',
               'observation.json': 'observation-record',
               'transcript.jsonl': 'transcript-line',
               'transcript.deleted.json': 'deletion-tombstone'}
    if name not in schemas:
        raise ValueError('unknown store file: ' + str(path))
    return schemas[name]


def validators(kit):
    import jsonschema
    from referencing import Registry, Resource
    schemas = {}
    registry = Registry()
    for path in sorted((kit / 'schema').glob('*.schema.json')):
        schema = json.loads(path.read_text())
        schemas[path.stem.removesuffix('.schema')] = schema
        registry = registry.with_resource(schema['$id'], Resource.from_contents(schema))
    return {name: jsonschema.Draft202012Validator(schema, registry=registry)
            for name, schema in schemas.items()}


def validate_step(directory, expected, checks):
    observed = json.loads((directory / 'observed.json').read_text())
    record = directory / 'record.json'
    if record.exists() != (expected['record_steering'] is not None):
        raise ValueError('record presence differs: ' + str(directory))
    if record.exists():
        document = json.loads(record.read_text())
        checks['record-steering'].validate(document['steering'])
        if document.get('judge_rejected') is not False:
            raise ValueError('record was judge rejected: ' + str(directory))
    if observed['plan'] is not None:
        checks['plan-steering'].validate(observed['plan']['steering'])
    if observed['report'] is not None and observed['report'].get('steering') is not None:
        checks['report-steering'].validate(observed['report']['steering'])
    root = directory / 'store'
    if not root.is_dir():
        raise ValueError('store copy missing: ' + str(directory))
    for path in sorted(root.rglob('*')):
        if path.is_dir():
            continue
        check = checks[store_schema(path)]
        if path.suffix == '.jsonl':
            for line in path.read_text().splitlines():
                check.validate(json.loads(line))
        else:
            check.validate(json.loads(path.read_text()))


def validate(kit, pending_path, copies):
    from jsonschema import ValidationError
    pending = pending_entries(pending_path)
    cases = inventory(kit, pending)
    actual = {path.name for path in copies.iterdir()}
    required = cases.keys() - pending
    if required - actual or actual - cases.keys():
        raise ValueError('copy cases differ: missing=' + repr(sorted(required - actual))
                         + ' extra=' + repr(sorted(actual - cases.keys())))
    checks = validators(kit)
    count, pending_failures = 0, set()
    for name in sorted(actual):
        directory = copies / name
        wanted = {str(n) for n in range(1, len(cases[name]) + 1)}
        found = {path.name for path in directory.iterdir()}
        if found != wanted:
            if name in pending:
                pending_failures.add(name)
                continue
            raise ValueError('step copies differ: ' + name)
        for n, step in enumerate(cases[name], 1):
            try:
                validate_step(directory / str(n), step['expect'], checks)
            except (ValueError, OSError, KeyError, ValidationError) as error:
                if name not in pending:
                    raise ValueError(f'{name} step {n}: {error}') from error
                pending_failures.add(name)
            count += 1
    print(f'steering exports: {count} steps checked; '
          f'{len(pending_failures)} pending cases have invalid or incomplete copies')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--kit', type=Path, required=True)
    parser.add_argument('--pending', type=Path, required=True)
    parser.add_argument('--copies', type=Path, required=True)
    args = parser.parse_args()
    validate(args.kit, args.pending, args.copies)


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, KeyError) as error:
        sys.exit(str(error))
