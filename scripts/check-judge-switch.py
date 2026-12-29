#!/usr/bin/env python3
"""Verify that current case expectations differ only in the judge version.

Baseline inputs and every file other than case.json remain outside this update.
"""
import copy
import json
from pathlib import Path


def update_versions(value):
    if isinstance(value, dict):
        for key, member in value.items():
            if key == 'rulebook_version' and member == '1.0':
                value[key] = '1.1'
            else:
                update_versions(member)
    elif isinstance(value, list):
        for member in value:
            update_versions(member)


def check(root=Path('.')):
    count = 0
    for current, sealed in [('conformance', 'conformance-collection-1.5'),
                            ('steering', 'steering-collection-1.2')]:
        for path in sorted((root / 'docs/specs' / current / 'cases').glob('*/case.json')):
            original = root / 'docs/specs' / sealed / 'cases' / path.parent.name / path.name
            before = json.loads(original.read_text())
            after = json.loads(path.read_text())
            expected = copy.deepcopy(before)
            if "expect" in expected:
                update_versions(expected["expect"])
            for step in expected.get("steps", []):
                update_versions(step["expect"])
            if after != expected:
                raise ValueError(f'{path}: changed beyond judge version')
            count += 1
    if not count:
        raise ValueError('no cases checked')
    return count


if __name__ == '__main__':
    print(f'{check()} cases preserve sealed expectations apart from judge version')
    import runpy
    runpy.run_path(str(Path(__file__).with_name('check-baseline-switch.py')), run_name='__main__')
