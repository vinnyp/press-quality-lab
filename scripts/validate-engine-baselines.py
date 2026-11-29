#!/usr/bin/env python3
"""KTD15 independent schema oracle for the engine tests that publish baselines."""
import argparse
import json
from pathlib import Path

EXPECTED = {
    'TestPR17Anchor.json',
    'TestPR17AE19_KnownDefect.json',
    'TestPR17AE19_Accept.json',
    'TestPR17AE31.json',
    'TestPR17AE33Lifecycle.json',
    'TestPR17OutsideScopeList.json',
    'TestPR17AnchorFaultOutput_Cleanup.json',
}


def validate(kit, copies):
    import jsonschema
    from referencing import Registry, Resource
    actual = {p.name for p in copies.iterdir()}
    if actual != EXPECTED:
        raise ValueError('engine baseline export set differs: missing=' + repr(sorted(EXPECTED - actual))
                         + ' extra=' + repr(sorted(actual - EXPECTED)))
    registry = Registry()
    for path in sorted((kit / 'schema').glob('*.schema.json')):
        registry = registry.with_resource(path.name, Resource.from_contents(json.loads(path.read_text())))
    schema = json.loads((kit / 'schema/baseline.schema.json').read_text())
    validator = jsonschema.Draft202012Validator(schema, registry=registry)
    for name in sorted(EXPECTED):
        validator.validate(json.loads((copies / name).read_text()))
    print(f'engine exports: {len(EXPECTED)} baselines validated')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--kit', type=Path, required=True)
    parser.add_argument('--copies', type=Path, required=True)
    args = parser.parse_args()
    validate(args.kit, args.copies)
