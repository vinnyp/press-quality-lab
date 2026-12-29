#!/usr/bin/env python3
"""Prove each negative schema witness has a one-field positive control."""
import copy
import json
from pathlib import Path
import sys

from jsonschema import Draft202012Validator
from referencing import Registry, Resource

KINDS = ('case', 'record', 'json-report', 'stated-plan', 'recording-set', 'baseline', 'subject-file')


def check(root, repairs):
    registry = Registry()
    for path in (root / 'schema').glob('*.schema.json'):
        schema = json.loads(path.read_text())
        resource = Resource.from_contents(schema)
        registry = registry.with_resource(path.as_uri(), resource)
        registry = registry.with_resource(schema.get('$id', path.as_uri()), resource)
    examples = {path.name: path for path in (root / 'examples/invalid').glob('*.json')
                if path.name.split('-Q')[0] in KINDS}
    if examples.keys() != repairs.keys():
        raise ValueError(f'repair inventory differs: missing {sorted(examples.keys() - repairs.keys())}; '
                         f'extra {sorted(repairs.keys() - examples.keys())}')
    for name, path in sorted(examples.items()):
        schema = root / 'schema' / (name.split('-Q')[0] + '.schema.json')
        validator = Draft202012Validator({'$ref': schema.as_uri()}, registry=registry)
        document = json.loads(path.read_text())
        if validator.is_valid(document):
            raise ValueError(f'{name}: negative witness is accepted')
        repair = repairs[name]
        if not repair['path']:
            raise ValueError(f'{name}: repair must select one field')
        fixed = copy.deepcopy(document)
        parent = fixed
        for member in repair['path'][:-1]:
            parent = parent[member]
        member = repair['path'][-1]
        if repair['delete']:
            del parent[member]
        else:
            parent[member] = repair['value']
        # Python equates True with 1; JSON Schema keeps their types distinct.
        if json.dumps(fixed, sort_keys=True) == json.dumps(document, sort_keys=True):
            raise ValueError(f'{name}: repair changed nothing')
        errors = list(validator.iter_errors(fixed))
        if errors:
            raise ValueError(f'{name}: one-field repair still fails: {errors[0].message}')
    return len(examples)


if __name__ == '__main__':
    repository = Path(__file__).resolve().parents[1]
    repairs = json.loads(Path(__file__).with_name('invalid-example-repairs.json').read_text())
    try:
        print(f'{check(repository / "docs/specs/conformance", repairs)} negative examples have one-field positive controls')
    except (ValueError, KeyError, IndexError, TypeError) as exc:
        print(str(exc), file=sys.stderr)
        sys.exit(1)
