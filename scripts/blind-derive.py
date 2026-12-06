"""Prepare answer-free KTD3 inputs and compare independently derived answers."""
import argparse
import base64
import copy
import json
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance-collection-1.2'
MISSING = '<missing>'


def load(path):
    return json.loads(path.read_text())


def cases():
    return {p.parent.name: p.parent for p in sorted((KIT / 'cases').glob('case-*/case.json'))
            if int(p.parent.name[5:]) >= 182}


def packet(directory):
    case = load(directory / 'case.json')
    inputs = copy.deepcopy(case['input'])
    live = inputs['live']
    live.pop('plan', None)
    live.pop('replay_twin', None)
    switches = load(ROOT / 'testdata/fake-api/switches.json')
    live['switches'] = [switches[s] if isinstance(s, str) else s for s in live['switches']]
    fixture = load(ROOT / 'testdata/fake-api' / (live['fixture'] + '.json'))
    for resource in fixture['resources']:
        for switch in live['switches']:
            resource.setdefault('switches', {}).update(switch)
    readme = (ROOT / 'testdata/live-subject/README.md').read_text()
    rows = [line for line in readme.splitlines()
            if line.startswith('- ' + inputs['form'] + ' ') or line.startswith('| ' + inputs['form'] + ' |')]
    if inputs['form'] == 'known_good':
        rows = ['- known_good is the correct subject, built with no form tag.']
    result = dict(case=case['id'], input=inputs,
                  subject=load(directory / inputs['subject_file']), fixture=fixture,
                  form_readme_row=rows[0] if rows else None,
                  form_readme_context=readme, checks=[])
    if (directory / 'preimages.json').exists():
        preimages = load(directory / 'preimages.json')
        result['checks'] = [dict(id=r['id'], preimage=preimages[r['id']])
                            for r in load(directory / 'input.json')['required']]
    if inputs['baseline']:
        result['baseline'] = load(directory / inputs['baseline'])
    recording = live['recording']
    if recording == 'twin':
        result['recording_note'] = 'Use the recording set written by the live case.'
    elif recording:
        source = (KIT / 'recordings' / recording).resolve()
        if not source.is_relative_to((KIT / 'recordings').resolve()):
            raise ValueError('recording outside recordings')
        # outcomes.json is part of the set: QL57's divergence control reads it.
        result['recording_files'] = {str(p.relative_to(source)): base64.b64encode(p.read_bytes()).decode('ascii')
                                     for p in sorted(source.rglob('*'))
                                     if p.is_file()}
    return result


def committed(directory):
    case = load(directory / 'case.json')
    live = case['live_expect']
    causes = {r['check_id']: r['cause'] for r in live['causes']}
    checks = {}
    if (directory / 'input.json').exists():
        for e in load(directory / 'input.json')['evidence']:
            checks[e['check_id']] = dict(outcome=e['outcome'], reason=e['reason'],
                                         cause=causes.get(e['check_id']))
    return dict(case=case['id'], exit_code=case['expect']['exit_code'],
                refusal=live['refusal'], observed_calls=live['observed_calls'], checks=checks)


def compare(path):
    inventory = cases()
    answers = {}
    for line in path.read_text().splitlines():
        row = json.loads(line)
        if row['case'] in answers:
            raise ValueError('duplicate case: ' + row['case'])
        answers[row['case']] = row
    agreed = differing = 0
    counts = dict(outcome=0, reason=0, cause=0)
    for name in sorted(inventory.keys() | answers.keys()):
        if name not in answers:
            print(name + ': not derived')
            differing += 1
            continue
        if name not in inventory:
            print(name + ': unknown case')
            differing += 1
            continue
        expected, derived = committed(inventory[name]), answers[name]
        preimages_path = inventory[name] / 'preimages.json'
        preimages = load(preimages_path) if preimages_path.exists() else {}
        differences = 0

        def mismatch(check, preimage, field, want, got):
            nonlocal differences
            differences += 1
            print(f'{name} {check} {json.dumps(preimage, sort_keys=True)} {field}: '
                  f'committed={json.dumps(want)} derived={json.dumps(got)}')

        for field in ('exit_code', 'refusal', 'observed_calls'):
            got = derived.get(field, MISSING)
            if type(got) is not type(expected[field]) or got != expected[field]:
                mismatch('-', None, field, expected[field], got)
        actual = derived.get('checks', {})
        for check in sorted(expected['checks'].keys() | actual.keys()):
            want = expected['checks'].get(check, {})
            got = actual.get(check, {})
            for field in counts:
                left, right = want.get(field, MISSING), got.get(field, MISSING)
                if type(left) is not type(right) or left != right:
                    counts[field] += 1
                    mismatch(check, preimages.get(check), field, left, right)
        if differences:
            differing += 1
        else:
            agreed += 1
    print(f'cases agreed: {agreed}; cases differing: {differing}; '
          'checks differing by field: ' + json.dumps(counts, sort_keys=True))
    return int(differing != 0)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    pack = commands.add_parser('packets')
    pack.add_argument('--out', required=True, type=Path)
    pack.add_argument('--from', dest='start', type=int, default=182)
    pack.add_argument('--to', dest='end', type=int, default=sys.maxsize)
    diff = commands.add_parser('compare')
    diff.add_argument('derived', type=Path)
    args = parser.parse_args()
    try:
        if args.command == 'compare':
            return compare(args.derived)
        destination = args.out.resolve()
        if destination.is_relative_to(ROOT.resolve()):
            raise ValueError('packet directory must be outside the repository')
        selected = [p for name, p in cases().items() if args.start <= int(name[5:]) <= args.end]
        if not selected:
            raise ValueError('no cases selected')
        packets = [(p.name, packet(p)) for p in selected]
        destination.mkdir(parents=True, exist_ok=True)
        for name, value in packets:
            target = destination / (name + '.json')
            with target.open('x') as output:
                output.write(json.dumps(value, indent=2) + '\n')
        print(f'wrote {len(packets)} packets')
        return 0
    except (OSError, ValueError, KeyError, TypeError) as exc:
        print('refused: ' + str(exc), file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
