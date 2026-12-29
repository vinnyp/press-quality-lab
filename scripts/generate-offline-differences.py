#!/usr/bin/env python3
"""Regenerate U9's reviewed inventory from TestOfflineDifferenceCapture output.

Run the capture with PQL_OFFLINE_DIFFERENCES pointing to a new scratch directory,
then pass that directory here. Existing per-member rule annotations are retained;
a new difference requires an explicit review before the inventory can be written.
The capture runs programs only through the synthetic scripted corpus harness.
"""
import argparse
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
INVENTORY = ROOT / 'testdata/offline-legacy-differences.json'


def generate(captures, review):
    annotations = {entry['id']: entry for entry in review['cases']}
    cases = []
    for path in sorted(captures.glob('case-*.differences.json')):
        changes = json.loads(path.read_text())
        if not changes:
            continue
        case_id = path.name.removesuffix('.differences.json')
        annotation = annotations[case_id]
        reviewed = {change['member']: change for change in annotation['differences']}
        for change in changes:
            agreed = reviewed[change['member']]
            values = {key: value for key, value in agreed.items() if key != 'rules'}
            observed_values = {key: value for key, value in change.items() if key != 'rules'}
            same = json.dumps(observed_values, sort_keys=True) == json.dumps(values, sort_keys=True)
            # The sole known omission may not erase its reviewed required cause.
            missing_cause = (agreed['new'] == 'remote_effect_unstated'
                             and change['member'].startswith('/causes/')
                             and (not change['new_present'] or change['new'] is None)
                             and json.dumps([change['old'], change['old_present']])
                             == json.dumps([agreed['old'], agreed['old_present']]))
            if not same and not missing_cause:
                raise ValueError(f'{case_id}: unreviewed value change at {change["member"]}')
            change['rules'] = agreed['rules']
            if not change['rules']:
                raise ValueError(f'{case_id}: unreviewed {change["member"]}')
        # These causes are required by QS14/QO8/QD3. A separate worker fixes
        # their missing record causes; regeneration must not bless the defect.
        for change in annotation['differences']:
            if change['member'].startswith('/causes/') and change['new'] == 'remote_effect_unstated':
                if any(value['member'] == change['member'] for value in changes):
                    existing = next(value for value in changes if value['member'] == change['member'])
                    if existing != change:
                        if existing['new_present'] and existing['new'] is not None:
                            raise ValueError(f'{case_id}: wrong remote-effect cause')
                        changes[changes.index(existing)] = change
                else:
                    changes.append(change)
        changes.sort(key=lambda value: value['member'])
        cases.append({'id': case_id, 'explanation': annotation['explanation'],
                      'differences': changes})
    missing = set(annotations) - {entry['id'] for entry in cases}
    if missing:
        raise ValueError('listed cases passed or were not captured: ' + ', '.join(sorted(missing)))
    return {'cases': cases}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('captures', type=Path)
    parser.add_argument('--review', type=Path, default=INVENTORY)
    parser.add_argument('--output', type=Path, default=INVENTORY)
    args = parser.parse_args()
    result = generate(args.captures, json.loads(args.review.read_text()))
    lines = ['{', '  "cases": [']
    for index, entry in enumerate(result['cases']):
        lines += ['    {', '      "id": ' + json.dumps(entry['id']) + ',',
                  '      "explanation": ' + json.dumps(entry['explanation']) + ',',
                  '      "differences": [']
        for number, change in enumerate(entry['differences']):
            comma = ',' if number + 1 < len(entry['differences']) else ''
            lines.append('        ' + json.dumps(change, ensure_ascii=False) + comma)
        lines += ['      ]', '    }' + (',' if index + 1 < len(result['cases']) else '')]
    lines += ['  ]', '}']
    args.output.write_text('\n'.join(lines) + '\n')


if __name__ == '__main__':
    main()
