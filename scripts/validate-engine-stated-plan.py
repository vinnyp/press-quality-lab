#!/usr/bin/env python3
"""Validate an engine-written stated plan against the collection schema."""
import json
from pathlib import Path
import sys

from jsonschema import Draft202012Validator
from referencing import Registry, Resource

schemas = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('current-kitpath.txt').read_text().strip() + '/schema')
registry = Registry()
for path in schemas.glob('*.json'):
    document = json.loads(path.read_text())
    registry = registry.with_resource(document.get('$id', path.name),
                                      Resource.from_contents(document))
steering = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('steering-kitpath.txt').read_text().strip() + '/schema')
schema = json.loads((schemas / 'stated-plan.schema.json').read_text())
document = json.loads(Path(sys.argv[1]).read_text())
Draft202012Validator(schema, registry=registry).validate(document)
if 'steering' in document:
    steering_schemas = [json.loads(path.read_text()) for path in steering.glob('*.json')]
    steering_registry = Registry().with_resources((s['$id'], Resource.from_contents(s)) for s in steering_schemas)
    steering_schema = next(s for s in steering_schemas if s['$id'] == 'plan-steering.schema.json')
    Draft202012Validator(steering_schema, registry=steering_registry).validate(document['steering'])
