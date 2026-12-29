#!/usr/bin/env python3
"""Independent KTD15 count and schema oracle for corpus runner exports."""
import argparse
import json
from pathlib import Path
import sys


def pending_entries(pending):
    return {line.strip() for line in pending.read_text().splitlines()
            if line.strip() and not line.strip().startswith('#')}


def expected_cases(cases, pending, shard=None, offline_cases=None, offline_differences=None):
    excluded = pending_entries(pending)
    expected = set()
    found = set()
    documents = {}
    directories = sorted(cases.iterdir())
    if offline_cases is not None:
        offline = [p for p in sorted(offline_cases.iterdir())
                   if json.loads((p / 'case.json').read_text())['input'].get('mode') == 'offline']
        if not directories or not offline:
            raise ValueError('empty case collection')
        directories += offline
    for directory in directories:
        case = json.loads((directory / 'case.json').read_text())
        if case['id'] != directory.name:
            raise ValueError('case id mismatch: ' + directory.name)
        if case['id'] in found:
            raise ValueError('overlapping case id: ' + case['id'])
        found.add(case['id'])
        documents[case['id']] = case
        if (case['kind'] == 'judge-checked' and (case['input']['verifier'] == 'scripted'
                    or case['input'].get('mode') in ('live', 'replay'))
                and case['id'] not in excluded):
            expected.add(case['id'])
    if offline_differences is not None:
        inventory = json.loads(offline_differences.read_text())
        listed = set()
        for entry in inventory['cases']:
            name = entry['id']
            if name in listed:
                raise ValueError('duplicate offline difference case: ' + name)
            listed.add(name)
            if name not in documents:
                raise ValueError('unknown offline difference case: ' + name)
            case = documents[name]
            if case['input'].get('mode') != 'offline' or 'steering' in case['input'].get('scope', []):
                raise ValueError('non-offline case in difference inventory: ' + name)
            if not entry['differences'] or any(not change.get('rules') for change in entry['differences']):
                raise ValueError('offline difference entry has no rule: ' + name)
            if any(change['member'] == '/record_present' and change['new_present']
                   and change['new'] is True for change in entry['differences']):
                if name not in excluded:
                    expected.add(name)
    if excluded - found:
        raise ValueError('unknown pending cases')
    if shard is None:
        return expected
    selected = set()
    for name in expected:
        case = documents[name]
        mode = case['input'].get('mode')
        owner = name
        if mode == 'replay' and (case['input'].get('live') or {}).get('recording') == 'twin':
            owners = [other['id'] for other in documents.values()
                      if other['input'].get('mode') == 'live'
                      and (other['input'].get('live') or {}).get('replay_twin') == name]
            if len(owners) != 1:
                raise ValueError('twin must have exactly one live owner: ' + name)
            owner = owners[0]
        if mode in ('live', 'replay'):
            assigned = 'live-a' if owner[-1] in '024' else 'live-b'
        else:
            assigned = 'rest'
        if assigned == shard:
            selected.add(name)
    return selected


def validate(kit, cases, pending, copies, shard=None, offline_cases=None, offline_differences=None):
    # Import only in validation, so count controls run with plain isolated Python.
    expected = expected_cases(cases, pending, shard, offline_cases, offline_differences)
    wanted = {name + '.record.json' for name in expected}
    actual = {p.name for p in copies.iterdir()}
    # Baselines are validated only when a real path stores one.
    baselines = {name + '.baseline.json' for name in expected} & actual
    wanted |= baselines
    if actual != wanted:
        raise ValueError('export file set differs: missing=' + repr(sorted(wanted - actual))
                         + ' extra=' + repr(sorted(actual - wanted)))
    if not expected:
        count = len(pending_entries(pending))
        print(f'nothing to validate: {count} pending')
        return
    import jsonschema
    from referencing import Registry, Resource
    # Resolve only resources in the sealed schema directory; never fetch refs.
    registry = Registry()
    for path in sorted((kit / 'schema').glob('*.schema.json')):
        document = json.loads(path.read_text())
        resource = Resource.from_contents(document)
        registry = registry.with_resource(path.name, resource)
    # Schema refs resolve against the sealed kit, not implementation copies.
    for suffix, schema_name in (('.record.json', 'record'), ('.baseline.json', 'baseline')):
        schema_path = kit / 'schema' / (schema_name + '.schema.json')
        schema = json.loads(schema_path.read_text())
        validator = jsonschema.Draft202012Validator(
            schema, registry=registry)
        for name in sorted(expected):
            if schema_name == 'baseline' and name + suffix not in baselines:
                continue
            document = json.loads((copies / (name + suffix)).read_text())
            if schema_name == 'baseline' and set(document.get('standings', {})) != {e['check_id'] for e in document['baseline']['entries']}:
                raise jsonschema.ValidationError('QR5 standings key set differs')
            validator.validate(document)
            if schema_name == 'record' and document['judge_rejected']:
                raise ValueError('corpus record was judge rejected: ' + name)
    print(f'corpus exports: {len(expected)} records and {len(baselines)} baselines validated')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--kit', type=Path, required=True)
    parser.add_argument('--offline-kit', type=Path)
    parser.add_argument('--offline-differences', type=Path)
    parser.add_argument('--pending', type=Path, required=True)
    parser.add_argument('--copies', type=Path, required=True)
    parser.add_argument('--shard', choices=('live-a', 'live-b', 'rest'))
    args = parser.parse_args()
    validate(args.kit, args.kit / 'cases', args.pending, args.copies, args.shard, args.offline_kit / 'cases' if args.offline_kit else None, args.offline_differences)


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError) as error:
        sys.exit(str(error))
