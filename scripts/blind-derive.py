"""Prepare answer-free collection inputs and compare independently derived answers."""
import argparse
import base64
import copy
import json
import shutil
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[1]
OFFLINE_KIT = ROOT / Path(__file__).with_name("offline-kitpath.txt").read_text().strip()
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
STEERING_KIT = ROOT / Path(__file__).with_name('steering-kitpath.txt').read_text().strip()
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
        source = (OFFLINE_KIT / 'recordings' / recording).resolve()
        if not source.is_relative_to((OFFLINE_KIT / 'recordings').resolve()):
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


STEERING_README = """# Independent steering derivation

Derive each answer from the kit text only:
`@STEERING_KIT@/*.md` except `CASES.md`, its schemas,
`testdata/live-subject/README.md`, judge 1.0's rulebook and contract, and
collection @COLLECTION_VERSION@'s text except its `CASES.md`.
Never consult `oracle.py`, `runner.py`, `common.py`, either `CASES.md`, or
any case's committed files. Use only these answer-free packets for case inputs.

Each case directory contains its input files, a case.json without answers
or answer-bearing annotations, and questions.json with step numbers and
claim paths. Steps are numbered from 1. Paths use identifier keys, dotted
keys, numeric array indexes, and bracketed JSON-string keys (including
keys containing dots or slashes).

Write answers.json in this form:
`{"case-NNN": [{"step": 1, "path": "...", "value": null, "basis": "LSn …"}]}`.
Use the actual derived JSON value. For an answer the text does not decide,
use `{"value": "undecided", "basis": "…"}` in that answer's step/path row.
""".replace("@STEERING_KIT@", STEERING_KIT.relative_to(ROOT).as_posix()).replace(
    "@COLLECTION_VERSION@", KIT.name.removeprefix("conformance-collection-"))


def steering_cases():
    return {p.parent.name: p.parent for p in
            sorted((STEERING_KIT / 'cases').glob('case-*/case.json'))}


def steering_packets(destination, start, end):
    selected = [p for name, p in steering_cases().items()
                if start <= int(name[5:]) <= end]
    if not selected:
        raise ValueError('no cases selected')
    destination.mkdir(parents=True, exist_ok=True)
    with (destination / 'README.md').open('x') as output:
        output.write(STEERING_README)
    for source in selected:
        case = load(source / 'case.json')
        questions = [dict(step=c['step'], path=c['path']) for c in case['claims']]
        for key in ('claims', 'summary', 'covers', 'rules', 'twin'):
            case.pop(key, None)
        for step in case['steps']:
            step.pop('expect', None)
        target = destination / source.name
        target.mkdir()
        for path in sorted(source.rglob('*')):
            if path.is_file() and path != source / 'case.json':
                copied = target / path.relative_to(source)
                copied.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(path, copied)
        for name, value in (('case.json', case), ('questions.json', questions)):
            with (target / name).open('x') as output:
                output.write(json.dumps(value, indent=2) + '\n')
    print(f'wrote {len(selected)} packets')
    return 0


def steering_compare(path):
    inventory, answers = steering_cases(), load(path)
    totals = dict(agreements=0, disagreements=0, undecided=0, missing=0)
    for name in sorted(inventory.keys() | answers.keys()):
        expected = load(inventory[name] / 'case.json')['claims'] if name in inventory else []
        rows = {}
        for row in answers.get(name, []):
            key = (row['step'], row['path'])
            if key in rows:
                raise ValueError('duplicate answer: ' + name + ' ' + str(key))
            rows[key] = row
        for claim in expected:
            key = (claim['step'], claim['path'])
            row = rows.pop(key, None)
            if row is None or 'value' not in row:
                category = 'missing'
            elif row['value'] == 'undecided':
                category = 'undecided'
            elif json.dumps(row['value'], sort_keys=True) == json.dumps(claim['value'], sort_keys=True):
                category = 'agreements'
            else:
                category = 'disagreements'
            totals[category] += 1
            label = {'agreements': 'agreement', 'disagreements': 'disagreement'}.get(category, category)
            detail = '' if row is None else (
                f" committed={json.dumps(claim['value'], sort_keys=True)}"
                f" derived={json.dumps(row.get('value', MISSING), sort_keys=True)}"
                f" basis={json.dumps(row.get('basis', ''))}")
            print(f"{name}: {label} step={key[0]} path={key[1]}{detail}")
        for (step, claim_path), row in rows.items():
            totals['disagreements'] += 1
            print(f"{name}: disagreement step={step} path={claim_path} committed={json.dumps(MISSING)}"
                  f" derived={json.dumps(row.get('value', MISSING))} basis={json.dumps(row.get('basis', ''))}")
    print('totals: ' + ' '.join(f'{key}={value}' for key, value in totals.items()))
    return int(any(totals[key] for key in ('disagreements', 'undecided', 'missing')))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    pack = commands.add_parser('packets')
    pack.add_argument('--out', required=True, type=Path)
    pack.add_argument('--from', dest='start', type=int, default=None)
    pack.add_argument('--to', dest='end', type=int, default=sys.maxsize)
    diff = commands.add_parser('compare')
    diff.add_argument('derived', type=Path)
    for command in (pack, diff):
        command.add_argument('--kit', choices=('live', 'steering'), default='live')
    args = parser.parse_args()
    try:
        if args.command == 'compare':
            return steering_compare(args.derived) if args.kit == 'steering' else compare(args.derived)
        destination = args.out.resolve()
        if destination.is_relative_to(ROOT.resolve()):
            raise ValueError('packet directory must be outside the repository')
        start = args.start if args.start is not None else (1 if args.kit == 'steering' else 182)
        if args.kit == 'steering':
            return steering_packets(destination, start, args.end)
        selected = [p for name, p in cases().items() if start <= int(name[5:]) <= args.end]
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
