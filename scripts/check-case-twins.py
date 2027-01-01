"""Compare current live cases with their replay twins (QT6 and §12)."""
import argparse
import json
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance'


def load(path):
    return json.loads(path.read_bytes())


def twin_problems(cases, specs):
    """QT6 and §12: compare non-exempt expectations, never collector output."""
    rulebook = (Path(__file__).resolve().parents[1] /
                'docs/specs/judge/rulebook.md').read_text()
    steering_row = next(line for line in rulebook.splitlines()
                        if re.match(r'\s*\| Steering \|', line))
    steering_dimensions = set(re.findall(r'`([^`]+)`', steering_row))
    mapping = load(specs / 'ids.json')
    exempt = set()
    for name, allocation in mapping.items():
        source = load(specs / (name + '.json'))
        if isinstance(source['replay'], dict) and source['replay']['exempt'] in (
                'timing', 'unusable', 'diverging', 'masked_part'):
            exempt.add(allocation['case'])
    problems = []
    for path in sorted(cases.glob('*/case.json')):
        live = load(path)
        if live['input'].get('mode') != 'live':
            continue
        twin_id = (live['input'].get('live') or {}).get('replay_twin')
        if not twin_id or live['id'] in exempt:
            continue
        twin_dir = cases / twin_id
        twin = load(twin_dir / 'case.json')
        for case, mode in ((live, 'live'), (twin, 'replay')):
            listed = case['expect']['report'].get('listed')
            if listed is not None and ((mode == 'live' and listed.get('masks') is not None) or
                                       (mode == 'replay' and not isinstance(listed.get('masks'), dict))):
                problems.append(case['id'] + ': listed.masks disagrees with mode')
        records = [load(path.parent / 'input.json'), load(twin_dir / 'input.json')]
        mixed_scope = 'steering' in live['input']['scope']
        sets = [{r['id'] for r in record['required']} for record in records]
        exclusive_checks = sets[0] ^ sets[1]
        different_sets = sets[0] != sets[1]
        if different_sets:
            exclusive = []
            for directory, case, mode in ((path.parent, live, 'live'), (twin_dir, twin, 'replay')):
                subject = load(directory / case['input']['subject_file'])
                declaration = subject.get('live', {})
                books = {r['name'] for r in declaration.get('runbooks', []) if r['modes'] == [mode]}
                books.update(r['runbook'] for r in declaration.get('modes', []) if r['modes'] == [mode])
                preimages = load(directory / 'preimages.json')
                allowed = {identifier for identifier, pre in preimages.items() if pre.get('runbook') in books}
                if mixed_scope:
                    # Judge required-check kind identifies prompts, independent of ids.
                    record = records[len(exclusive)]
                    allowed |= {r['id'] for r in record['required'] if r['kind'] == 'prompt'}
                exclusive.append(allowed & exclusive_checks)
            if sets[0] - sets[1] != exclusive[0] or sets[1] - sets[0] != exclusive[1]:
                problems.append(live['id'] + ' / ' + twin_id + ': required difference is not mode-only runbooks')
        live_baseline = (live['input']['baseline'] is not None and
                         load(path.parent / live['input']['baseline'])['lane'] == 'live')

        def normalize(value, route=()):
            if isinstance(value, dict):
                omitted = set()
                if route in (('record', 'evidence', '*'),
                             ('record', 'evidence', '*', 'targets', '*'),
                             ('record', 'baseline', 'entries', '*')):
                    omitted.add('tier')
                if mixed_scope:
                    if route in (('record',), ('expect',), ('expect', 'report'),
                                 ('expect', 'judge_output')):
                        omitted |= {'scope', 'steering', 'claimed_tier'}
                    if route in (('record', 'live', 'approval'),
                                 ('expect', 'report', 'live', 'approval')):
                        omitted.add('steering_cap')
                if route == ('expect', 'report', 'listed'):
                    omitted.add('masks')
                if route == ('expect', 'report'):
                    omitted.add('mode')
                if route in (('expect', 'report', 'live'), ('record', 'live')):
                    omitted |= {'grade_id'}
                if route in (('expect', 'report', 'live', 'summary'), ('record', 'live', 'summary')):
                    omitted |= {'plan', 'cost_report'}
                if route == ('live_expect',):
                    omitted |= {'plan_digest_matches', 'observed_calls'}
                if live_baseline:
                    if route in (('expect',), ('expect', 'report')):
                        omitted.add('baseline_standing')
                    if route == ('expect', 'judge_output'):
                        omitted.add('comparison')
                return {k: normalize(v, route + (k,)) for k, v in value.items() if k not in omitted}
            if isinstance(value, list):
                rows = value
                if route in (('expect', 'report', 'live', 'statements'), ('record', 'live', 'statements')):
                    rows = [s for s in rows if s not in (
                        "Replay cannot prove the API's current behaviour, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, or the effect of request headers, which matching does not compare.",
                        "Playback serves response headers without Content-Encoding and with a recomputed Content-Length; headers outside the kept and always-masked lists have the value pqlheader.",
                        "Replay cannot see requests holding masked values other than values the engine placed. A recording's digest proves integrity, not origin; synthetic facts guard against accident, not intent.") and not (isinstance(s, str) and re.fullmatch(
                            r'Recording date: [^;]+; digest: [^;]+; binary digest: [^;]+; MCP executable digest: [^;]+\.', s))]
                if mixed_scope and route == ('expect', 'judge_output', 'dimensions'):
                    rows = [r for r in rows if r['dimension'] not in steering_dimensions]
                if mixed_scope and route == ('expect', 'judge_output', 'groups'):
                    rows = [r for r in rows if r['group'] != 'Steering']
                key = ('check_id' if route in (('record', 'evidence'),
                       ('live_expect', 'causes')) else 'id' if route in (('record', 'required'), ('expect', 'judge_output', 'checks')) else None)
                if route == ('record', 'evidence', '*', 'targets'):
                    rows = sorted(rows, key=lambda r: (r['kind'], r['id'], r['tier']))
                if key:
                    rows = sorted((r for r in rows if r[key] not in exclusive_checks), key=lambda r: r[key])
                return [normalize(v, route + ('*',)) for v in rows]
            return value

        for field, a, b in [('record', records[0], records[1]),
                            ('expect', live['expect'], twin['expect']),
                            ('live_expect', live['live_expect'], twin['live_expect'])]:
            if normalize(a, (field,)) != normalize(b, (field,)):
                problems.append(live['id'] + ' / ' + twin_id + ': ' + field + ' differs')
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('cases', type=Path, nargs='?', default=KIT / 'cases')
    parser.add_argument('--specs', type=Path, default=Path(__file__).with_name('live-cases'))
    args = parser.parse_args()
    try:
        if not any(load(path)['input'].get('mode') == 'live'
                   and (load(path)['input'].get('live') or {}).get('replay_twin')
                   for path in args.cases.glob('*/case.json')):
            raise ValueError('no live/replay twins checked')
        problems = twin_problems(args.cases, args.specs)
        for problem in problems:
            print(problem)
        return int(bool(problems))
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(str(error), file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
