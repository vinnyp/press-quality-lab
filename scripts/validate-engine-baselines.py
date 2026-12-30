#!/usr/bin/env python3
"""KTD15 independent schema oracle for the engine tests that publish baselines."""
import argparse
import json
from pathlib import Path

EXPECTED = {
    'TestPR17Anchor_2026-11-29T12_00_00Z.json',
    'TestPR17Anchor_2026-11-29T12_00_01Z.json',
    'TestPR17AE19_KnownDefect.json',
    'TestPR17AE19_Accept.json',
    'TestPR17AE31.json',
    'TestPR17AE33Lifecycle.json',
    'TestPR17OutsideScopeList.json',
    'TestPR17AnchorFaultOutput_Cleanup.json',
}


def validate_one(kit, baseline):
    import jsonschema
    from referencing import Registry, Resource
    registry = Registry()
    for path in sorted((kit / 'schema').glob('*.schema.json')):
        registry = registry.with_resource(path.name, Resource.from_contents(json.loads(path.read_text())))
    schema = json.loads((kit / 'schema/baseline.schema.json').read_text())
    validator = jsonschema.Draft202012Validator(schema, registry=registry)
    document = json.loads(baseline.read_bytes())
    # QR22: only current offline baselines omit standings and carry rules instead.
    offline_current = document.get('baseline_version') == '2.0' and document.get('lane') == 'offline'
    if not offline_current and set(document.get('standings', {})) != {e['check_id'] for e in document['baseline']['entries']}:
        raise jsonschema.ValidationError('QR5 standings key set differs')
    validator.validate(document)


def validate(kit, copies):
    actual = {p.name for p in copies.iterdir()}
    if actual != EXPECTED:
        raise ValueError('engine baseline export set differs: missing=' + repr(sorted(EXPECTED - actual))
                         + ' extra=' + repr(sorted(actual - EXPECTED)))
    for name in sorted(EXPECTED):
        validate_one(kit, copies / name)
    print(f'engine exports: {len(EXPECTED)} baselines validated')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--kit', type=Path, required=True)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument('--copies', type=Path)
    source.add_argument('--baseline', type=Path)
    args = parser.parse_args()
    if args.baseline:
        validate_one(args.kit, args.baseline)
    else:
        validate(args.kit, args.copies)
