#!/usr/bin/env python3
"""Inventory sealed offline inputs for U13, without executing the engine.

A real route means the input can be evaluated under the current rules, not that
its sealed verdict survives. Host-dependent values are filled independently under
QE19; obsolete host switches are never carried into a real case. Fault routes
retain the fault's purpose through QT8 engine tests instead of a case seam.
"""
import argparse
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SEALED = ROOT / 'docs/specs/conformance-collection-1.5/cases'
OUTPUT = ROOT / 'testdata/offline-case-match.json'

# Values here are raw host input, not case ids, titles, verdicts or engine output.
FAULTS = {
    'private_copy': ('changed', 'QH8', 'TestOfflineFaults/changed_copy'),
    'read_calibration': ('not_moved', 'QH26', 'TestOfflineFaults/read_not_moved'),
    'store_control': ('not_detected', 'QP9', 'TestOfflineFaults/blind_comparison'),
    'known_fast': ('over', 'QH24', 'TestOfflineFaults/slow_control'),
    'home_inspection': ('not_finished', 'QP13', 'TestOfflineFaults/unreadable_home'),
}


def route(case):
    """Classify the input; deliberately independent of its id and expected result."""
    source = case['input']
    host = source.get('host') or {}
    faults = []
    for field, (value, rule, test) in FAULTS.items():
        if host.get(field) == value:
            faults.append({'input': '/input/host/' + field, 'value': value,
                           'rule': rule, 'test': 'cmd/pql/offline_faults_test.go:' + test})
    if faults:
        return {'route': 'fault', 'faults': faults,
                'reason': 'The input forces a machine fault; QT8 covers it through the real source boundary.'}

    retired = []
    if source.get("form") == "resolves-home":
        retired.append("home resolution only exercised the retired QH15 macOS profile; system-dependent source violates QT5")
    if host.get('self_test') == 'failed':
        retired.append('failed confinement self-test (retired QH9)')
    confinement = host.get('confinement')
    if confinement and not confinement['applied']:
        retired.append('confinement not applied (retired QH6)')
    for role, variant in (host.get('variants') or {}).items():
        if not variant['applied']:
            retired.append(role + ' confinement unavailable (retired QH2/QH6)')
    if host.get('read_control') == 'not_killed':
        retired.append('read control not killed (retired read-trap confinement)')
    if host.get('kill_attribution'):
        retired.append('host-specific kill attribution (retired QH21)')
    if retired:
        return {'route': 'reason', 'reason': '; '.join(retired)
                + '; current offline collection has no such input or rule.'}

    anchor = case.get('expect', {}).get('judge_output', {}).get('anchor') or {}
    if anchor.get('reason') == 'test_run' or anchor.get('rule') == 'N1':
        return {'route': 'reason',
                'reason': 'Judge rule N1 test_run is never reached by a real run; judge case-045 covers N1.'}

    # The form, subject declarations, baseline, request and fixtures remain real
    # inputs, including invalid subjects rejected before any program is started.
    return {'route': 'real',
            'reason': 'Evaluate the subject, form, request, scope, baseline and fixtures under current rules; '
                      'replace scripted host facts independently as QE19 requires.'}


def inventory(source):
    rows = []
    seen = set()
    for path in sorted(source.glob('*/case.json')):
        data = path.read_bytes()
        case = json.loads(data)
        if case['input'].get('mode') != 'offline':
            continue
        case_id = case['id']
        if case_id != path.parent.name or case_id in seen:
            raise ValueError('duplicate or misplaced case: ' + case_id)
        seen.add(case_id)
        subject = path.parent / case['input']['subject_file']
        # Read the subject even for rejections: malformed bytes are case input.
        subject_data = subject.read_bytes()
        row = {'id': case_id, **route(case),
               'input': {'case_sha256': hashlib.sha256(data).hexdigest(),
                         'subject_sha256': hashlib.sha256(subject_data).hexdigest(),
                         'form': case['input']['form'],
                         'request': case['input']['request'],
                         'scope': case['input']['scope'],
                         'baseline': case['input']['baseline'],
                         'fixtures': case['input']['fixtures']}}
        rows.append(row)
    if not rows:
        raise ValueError('no offline cases on disk')
    return {'format_version': '1', 'cases': rows}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--cases', type=Path, default=SEALED)
    parser.add_argument('--output', type=Path, default=OUTPUT)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    result = inventory(args.cases)
    if args.check:
        if json.loads(args.output.read_text()) != result:
            raise ValueError('match list differs from the inputs on disk')
    else:
        with args.output.open('x') as output:
            output.write(json.dumps(result, indent=2) + '\n')
    counts = {kind: sum(row['route'] == kind for row in result['cases'])
              for kind in ('real', 'fault', 'reason')}
    print(json.dumps({'cases': len(result['cases']), **counts}, sort_keys=True))


if __name__ == '__main__':
    main()
