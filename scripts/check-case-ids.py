"""Cross-check current case identities, evidence, targets, calls and recorded streams."""
import argparse
import importlib.util
import json
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance'


def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


ids = module('collection_ids', 'collection_ids.py')
outcomes = module('expected_outcomes', 'expected_outcomes.py')


def streams(value, path=()):
    if isinstance(value, dict):
        if set(value) == {"bytes", "sha256", "cut", "head"}:
            yield path, value
        else:
            for name, child in value.items():
                yield from streams(child, path + (name,))
    elif isinstance(value, list):
        for index, child in enumerate(value):
            yield from streams(child, path + (index,))


def check_pairing(record, preimages):
    required = [entry["id"] for entry in record["required"] if entry["kind"] == "plain" and entry.get("not_run") != "remote"]
    evidence = [entry["check_id"] for entry in record["evidence"]]
    if (len(evidence) != len(set(evidence)) or sorted(evidence) != sorted(required)
            or any(digest not in preimages for digest in evidence)):
        raise ValueError("evidence check ids must pair one-to-one with required and exist in preimages")


def check_listed(case):
    """QE25: the members of `listed` that are null for the mode and scope, in every case with a report.
    `hints` may also be null for a reason only the subject or its run gives."""
    listed = (case["expect"].get("report") or {}).get("listed")
    if listed is None:
        return
    scope = case["input"]["scope"]
    live = case["input"].get("mode", "offline") != "offline"
    steering_alone = scope == ["steering"]
    null = {"probes": live, "refusals": live or "destructive" not in scope,
            "rows": steering_alone, "exclusions": not live or steering_alone}
    wrong = [name for name, want in null.items() if (listed[name] is None) != want]
    if steering_alone or not live:
        wrong += ["hints"] if listed["hints"] is not None else []
    if wrong:
        raise ValueError(case["id"] + ": listed members null or not against QE25: " + ", ".join(wrong))


def check_anchor_standings(case):
    """QR5: the keys of `standings` are exactly the check ids of `baseline.entries`. An anchor case's
    expected standings are the baseline the run writes, whose entries are the judge's anchor output; a
    `grade` case describes a baseline it was given, so it is not held to this."""
    standing = case["expect"].get("baseline_standing")
    if case["input"].get("request") != "anchor" or standing is None:
        return
    anchor = (case["expect"].get("judge_output") or {}).get("anchor")
    if anchor is None:
        raise ValueError(case["id"] + ": expected baseline standings, but the judge output has no anchor")
    written = {entry["check_id"] for entry in anchor["baseline"]["entries"]}
    standings = set(standing["entries"])
    if standings != written:
        raise ValueError(case["id"] + ": baseline standings differ from the anchor's entries against QR5: missing "
                         + ", ".join(sorted(written - standings)) + "; extra " + ", ".join(sorted(standings - written)))


def coordinate(value):
    if value.get('probe') is not None:
        return ('probe', value['probe'], tuple(value['words']) if isinstance(value.get('words'), list) else None)
    return ('authored', value.get('runbook'), value.get('step'), value.get('index'))


def check_offline(directory, case, record, preimages, root):
    subject = ids.load(directory / case['input']['subject_file'])
    form = root / 'subjects' / case['input']['form']
    for fixture in case['input']['fixtures']:
        if fixture['kind'] in ('link', 'special_file') and (fixture['path'] == 'seed' or fixture['path'].startswith('seed/')):
            raise ValueError('seed contains a link or special file: ' + fixture['path'])
    seed = subject['seed']
    if isinstance(seed, str):
        seed = ids.seed(form / seed)
    for digest, pre in preimages.items():
        if ids.check_id(pre) != digest:
            raise ValueError('preimage id mismatch: ' + digest)
        if pre['seed'] != seed:
            raise ValueError('seed digest mismatch: ' + digest)
    recording = outcomes.strict_json((root / 'recordings' / (case['input']['form'] + '.json')).read_bytes())
    # QT8 supplies healthy host facts. The independent oracle supplies calls,
    # semantic rows and evidence fields; verdicts remain the judge's decision.
    projection = outcomes.derive_case(subject, {'scope': case['input']['scope']}, recording, form)
    if projection['calls'] != case['expect']['calls']:
        raise ValueError('implied invocations differ from expected calls')
    rows = {coordinate(row): row for row in projection['checks'] if not row.get('left_out')}
    actual = [coordinate(preimages[row['check_id']]) for row in record['evidence']]
    if len(actual) != len(set(actual)) or set(actual) != set(rows):
        raise ValueError('semantic evidence rows must pair one-to-one with derived rows')
    omitted = {coordinate(row): row['not_run'] for row in projection['checks'] if row.get('left_out')}
    not_run = [(coordinate(preimages[row['id']]), row['not_run'])
               for row in record['required'] if row.get('not_run') is not None]
    if len(not_run) != len(dict(not_run)) or dict(not_run) != omitted:
        raise ValueError('not_run entries differ from derived left_out reasons')
    for evidence in record['evidence']:
        digest = evidence['check_id']
        row = rows.get(coordinate(preimages[digest]))
        if row is None:
            raise ValueError('missing semantic check: ' + digest)
        expected = row['evidence']
        for field in ('outcome', 'reason', 'failure_kind', 'target_size', 'precondition_observed'):
            if expected[field] != evidence[field]:
                raise ValueError(field + ' differs: ' + digest + ': derived ' + repr(expected[field])
                                 + ', recorded ' + repr(evidence[field]))
        targets = [dict(target, id=target['id'].replace('$check', digest))
                   if target['kind'] == 'invocation' else target for target in expected['targets']]
        if sorted(targets, key=lambda v: json.dumps(v, sort_keys=True)) != sorted(evidence['targets'], key=lambda v: json.dumps(v, sort_keys=True)):
            raise ValueError('target kinds, ids or tiers differ: ' + digest)
        if expected['tier'] != evidence['tier']:
            raise ValueError('evidence tier differs: ' + digest)
        runs = [entry['run'] for key in expected['invocations']
                for entry in recording['invocations'] if entry['key'] == key]
        if not runs:
            continue
        # A displayed head may be masked; QE10's byte count and digest
        # identify the recorded stream without requiring its display spelling.
        for route, stream in streams(evidence['observed']):
            names = [name for name in route if name in ('stdout', 'stderr')]
            if len(names) != 1 or not any(all(stream[field] == run[names[0]][field]
                    for field in ('bytes', 'sha256')) for run in runs):
                raise ValueError('stream differs from recording: ' + digest)

    return len(actual)


def check(cases, offline_only=False):
    checked = 0
    evidence_rows = 0
    for path in sorted(cases.glob('*/case.json')):
        case = ids.load(path)
        if offline_only and case['input'].get('mode', 'offline') != 'offline':
            continue
        check_listed(case)
        if case['kind'] != 'judge-checked':
            continue
        checked += 1
        check_anchor_standings(case)
        preimages = ids.load(path.parent / 'preimages.json')
        record = ids.load(path.parent / 'input.json')
        check_pairing(record, preimages)
        if set(preimages) != {entry['id'] for entry in record['required']}:
            raise ValueError(case['id'] + ': preimage keys differ from required')
        if case['input'].get('mode', 'offline') == 'offline':
            try:
                evidence_rows += check_offline(path.parent, case, record, preimages, cases.parent)
            except (ValueError, OSError, KeyError) as error:
                raise ValueError(case['id'] + ': ' + str(error)) from None
    if not checked:
        raise ValueError('no judge-checked cases checked')
    if not evidence_rows:
        raise ValueError('no offline evidence rows compared')
    print(f'{checked} judge-checked cases cross-checked; {evidence_rows} offline evidence rows compared')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('cases', type=Path, nargs='?', default=KIT / 'cases')
    parser.add_argument('--offline-only', action='store_true')
    args = parser.parse_args()
    try:
        check(args.cases, args.offline_only)
        return 0
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(str(error), file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
