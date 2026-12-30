#!/usr/bin/env python3
"""Check U11's format-only changes against the sealed collection artifacts."""
import copy
import json
from pathlib import Path


def upgrade(document):
    result = copy.deepcopy(document)
    if isinstance(result, dict) and 'baseline_version' in result:
        result['baseline_version'] = result['spec_version'] = '2.0'
        if result.get('lane') == 'offline':
            result.pop('standings', None)
            result['rules'] = {'judge': 'a' * 64, 'conformance': 'b' * 64, 'approved': None}
    elif isinstance(result, dict) and result.get('part') == 'facts':
        # Preserve an intentionally unsupported specification in a negative
        # witness; upgrading it would erase the rejection being demonstrated.
        if result.get('spec_version') != '1.1':
            result['spec_version'] = '2.0'
        if document.get('spec_version') != '1.5':
            result['recording_version'] = '2'
    return result


def check(root=Path('.')):
    count = 0
    for current, sealed in [('conformance', 'conformance-collection-1.5'),
                            ('steering', 'steering-collection-1.2')]:
        base = root / 'docs/specs' / current
        original = root / 'docs/specs' / sealed
        for category in ('cases', 'examples'):
            for path in sorted((base / category).rglob('*.json')):
                if current == 'conformance' and category == 'cases':
                    case_path = base / 'cases' / path.relative_to(base / 'cases').parts[0] / 'case.json'
                    predecessor = original / case_path.relative_to(base)
                    if not predecessor.exists():
                        if json.loads(case_path.read_text()).get('input', {}).get('mode') != 'offline':
                            raise ValueError(f'{case_path}: new case has no sealed predecessor')
                        continue
                    if json.loads(predecessor.read_text()).get('input', {}).get('mode') == 'offline':
                        continue
                relative = path.relative_to(base)
                additions = {'baseline-20-offline.json': 'baseline-01.json', 'baseline-20-replay.json': 'baseline-93.json', 'recording-set-200.json': 'recording-set-01.json'}
                if path.name in additions:
                    relative = relative.with_name(additions[path.name])
                before_path = original / relative
                if not before_path.exists():
                    added = json.loads(path.read_text())
                    if 'baseline_version' in added or added.get('part') == 'facts':
                        raise ValueError(f'{path}: new artifact has no sealed predecessor')
                    continue
                before = json.loads(before_path.read_text())
                if not isinstance(before, dict) or not ('baseline_version' in before or before.get('part') == 'facts'):
                    continue
                after = json.loads(path.read_text())
                if after != before and after != upgrade(before):
                    raise ValueError(f'{path}: changed beyond baseline or recording format')
                count += 1
    base = root / 'docs/specs/conformance/schema'
    sealed = root / 'docs/specs/conformance-collection-1.5/schema'
    for name in ('baseline.schema.json', 'recording-set.schema.json'):
        before = json.loads((sealed / name).read_text())
        after = json.loads((base / name).read_text())
        normalized = copy.deepcopy(after)
        normalized['title'] = before['title']
        if name.startswith('recording'):
            facts = normalized['$defs']['facts']
            facts['properties']['spec_version'] = before['$defs']['facts']['properties']['spec_version']
            facts['if'] = before['$defs']['facts']['if']
        else:
            for key in ('baseline_version', 'spec_version'):
                normalized['properties'][key] = before['properties'][key]
            normalized['required'] = before['required']
            normalized['properties'].pop('rules')
            # Only the two new version/provenance constraints may be added.
            if len(normalized['allOf']) != len(before['allOf']) + 2:
                raise ValueError('unexpected baseline schema constraints')
            normalized['allOf'] = normalized['allOf'][:-2]
        if normalized != before:
            raise ValueError(f'{name}: changed beyond version or required provenance')
    return count


if __name__ == '__main__':
    print(f'{check()} baseline and recording artifacts preserve sealed content')
