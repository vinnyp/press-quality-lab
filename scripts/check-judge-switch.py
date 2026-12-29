#!/usr/bin/env python3
"""Verify that current case expectations differ only in U9/U11 result members.

Baseline inputs and every file other than case.json remain outside this update.
"""
import copy
import json
import runpy
from pathlib import Path

# A judge output stated by digest hides its version. With "1.1" put back to
# "1.0" in its one rulebook_version, the new output has the old digest.
OUTPUT_DIGESTS = {
    '3a48401a5cfb140282c4da0760dd0cc0d84ca73803d8ec1d7639668b192a5e6a':
        '00ff9b25edbd04761d682cf46c0ff231022b425cd39bbeab53e588a4ab908699',
}


def update_versions(value):
    if isinstance(value, dict):
        for key, member in value.items():
            if key == 'rulebook_version' and member == '1.0':
                value[key] = '1.1'
            elif key == 'judge_output' and isinstance(member, dict) and member.get('canonical_sha256') in OUTPUT_DIGESTS:
                member['canonical_sha256'] = OUTPUT_DIGESTS[member['canonical_sha256']]
            else:
                update_versions(member)
    elif isinstance(value, list):
        for member in value:
            update_versions(member)


def check(root=Path('.')):
    normalize = runpy.run_path(str(Path(__file__).with_name("check-result-switch.py")))["normalize_expect"]
    count = 0
    for current, sealed in [('conformance', 'conformance-collection-1.5'),
                            ('steering', 'steering-collection-1.2')]:
        for path in sorted((root / 'docs/specs' / current / 'cases').glob('*/case.json')):
            original = root / 'docs/specs' / sealed / 'cases' / path.parent.name / path.name
            # New offline cases have no sealed expectation to preserve. Their
            # schema and outcomes are checked by the active kit's case runner.
            if not original.exists():
                added = json.loads(path.read_text())
                if current == 'conformance' and added.get('input', {}).get('mode') == 'offline':
                    continue
                raise ValueError(f'{path}: new case has no sealed predecessor')
            before = json.loads(original.read_text())
            after = json.loads(path.read_text())
            if current == 'conformance' and before.get('input', {}).get('mode') == 'offline':
                if after.get('input', {}).get('mode') != 'offline':
                    raise ValueError(f'{path}: offline case changed mode')
                continue
            expected = copy.deepcopy(before)
            if "expect" in expected:
                update_versions(expected["expect"])
            for step in expected.get("steps", []):
                update_versions(step["expect"])
            # QT6: version 2.0 drops these members; only an empty one may go.
            if current == 'conformance' and isinstance(expected.get('input'), dict):
                for member in ('verifier', 'host'):
                    if member in expected['input'] and expected['input'][member] is None:
                        del expected['input'][member]
            for node in (expected, after):
                if "expect" in node:
                    node["expect"] = normalize(node["expect"])
                for step in node.get("steps", []):
                    step["expect"] = normalize(step["expect"])
            if after != expected:
                raise ValueError(f'{path}: changed beyond judge version')
            count += 1
    if not count:
        raise ValueError('no cases checked')
    return count


if __name__ == '__main__':
    print(f'{check()} cases preserve sealed expectations apart from judge version and U11 result members')
    import runpy
    runpy.run_path(str(Path(__file__).with_name('check-baseline-switch.py')), run_name='__main__')
