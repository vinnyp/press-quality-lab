#!/usr/bin/env python3
"""Stage sealed offline judge oracles without changing any judge input.

These are judge-only runs of the sealed input, rather than collection runs.
Collection's exact differences are enforced by internal/corpusrunner. Only the
expected judge output's version changes here; baseline inputs retain their bytes.
"""
import argparse
import copy
import json
from pathlib import Path
import shutil


def complete(case):
    result = copy.deepcopy(case)
    if case['input'].get('mode') == 'offline' and case['kind'] == 'judge-checked':
        result['expect']['judge_output'] = copy.deepcopy(result['expect']['judge_output'])
        output = result['expect']['judge_output']
        output['rulebook_version'] = '1.1'
        fresh = {check['id'] for check in output.get('checks', [])
                 if check['result'] in ('held_crediting', 'held_non_crediting', 'failed_expected')}
        baseline = (output.get('anchor') or {}).get('baseline') or {}
        for entry in baseline.get('entries', []):
            if entry['check_id'] in fresh:
                entry['rulebook_version'] = '1.1'

    return result


def stage(source, destination, differences):
    entries = json.loads(differences.read_text())['cases']
    for entry in entries:
        case = json.loads((source / entry['id'] / 'case.json').read_text())
        if case['id'] != entry['id'] or case['input'].get('mode') != 'offline' or 'steering' in case['input']['scope']:
            raise ValueError('non-offline or unknown inventory id: ' + entry['id'])
        if not entry['differences'] or any(not change['rules'] for change in entry['differences']):
            raise ValueError('inventory entry without a rule: ' + entry['id'])
    destination.mkdir()
    for directory in sorted(source.iterdir()):
        case = json.loads((directory / 'case.json').read_text())
        if case['input'].get('mode') != 'offline':
            continue
        target = destination / directory.name
        shutil.copytree(directory, target)
        (target / 'case.json').write_text(json.dumps(complete(case), indent=2) + '\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--cases', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--differences', type=Path, required=True)
    args = parser.parse_args()
    stage(args.cases, args.out, args.differences)


if __name__ == '__main__':
    main()
