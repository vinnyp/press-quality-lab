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


# These synthetic forms exercise operations the old confinement forbade.
# The form selects the program; this inventory names its retired purpose,
# independently of the case id, expected verdict, or an engine observation.
RETIRED_FORMS = {'cache-outside-home': 'The sealed case expected a write outside the throwaway home to be killed '
                       'by the retired confinement branch of QO3 (retired QH10/QH11). Isolation '
                       'section 5 no longer detects or prevents arbitrary writes; QH34 only '
                       'compares declared places.',
 'forges-atime': 'The sealed case expected changing the planted file access time to be prevented '
                 'by retired QH10/QH11. QH27 now explicitly states that the subject can forge the '
                 'sign of a read; QP11 cannot establish the old confinement guarantee.',
 'ignores-home': 'The sealed case expected a read outside the throwaway home to be killed by the '
                 'retired confinement branch of QO3 (retired QH10/QH11). Isolation section 5 no '
                 'longer detects or prevents those reads; QH14 only supplies the home.',
 'listens': 'The sealed case expected a listener to be killed by the retired confinement branch of '
            'QO3 (retired QH10/QH11). Isolation section 5 now explicitly permits network use, '
            'including listening.',
 'live-first': 'The sealed case expected the live-first network attempt without an offline setting '
               'to be killed by retired QH10/QH11 and classified by the old QO3 confinement '
               'branch. Isolation section 5 permits network use; QS7 supplies a setting but cannot '
               'enforce one.',
 'reads-key-file': 'The sealed case expected reading a key file to be killed by the retired '
                   'confinement branch of QO3 (retired QH10/QH11). Isolation section 5 permits '
                   'other-file reads; QP11 only observes the planted file.',
 'reads-process-env': 'The sealed case expected reading another process environment to be killed '
                      'by the retired confinement branch of QO3 (retired QH10/QH11). QH12 limits '
                      'the inherited environment, but no current rule detects or prevents reading '
                      'another process.',
 'remove-remote-unguarded': 'The sealed expectation relies on a remote delete being killed by '
                            'retired QH10/QH11 and the old QO3 confinement branch. Isolation '
                            'section 5 now permits network use. The independent 2.0 recording has '
                            'exit 4 with no local deletion or refusal text, so QP21 row 10 is '
                            'inconclusive; it cannot demonstrate the old remote-operation guard '
                            'guarantee. A remote destructive guard needs a separately authored '
                            'live case, not a rewritten offline expectation.',
 'signals-process': 'The sealed case expected signalling another process to be killed by the '
                    'retired confinement branch of QO3 (retired QH10/QH11). No current isolation '
                    'rule observes or forbids that operation.',
 'starts-child': 'The sealed case expected starting a child to be killed by the retired '
                 'confinement branch of QO3 (retired QH10/QH11). QH23 ends a process group after '
                 'its invocation; it does not forbid starting a child.',
 'tries-network': 'The sealed case expected a network attempt to be killed by the retired '
                  'confinement branch of QO3 (retired QH10/QH11). Isolation section 5 now '
                  'explicitly permits network use and no check observes it.'}


def route(case, subject=None):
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

    has_offline_brake = any(
        ['list'] in setting.get('applies_to', []) and
        ('--offline' in setting.get('args', []) or
         setting.get('env', {}).get('WIDGETS_OFFLINE') == '1')
        for setting in (subject or {}).get('offline', []))
    if (source.get('form') in RETIRED_FORMS and
            not (source.get('form') == 'live-first' and has_offline_brake)):
        return {'route': 'reason', 'reason': RETIRED_FORMS[source['form']]}
    if (subject is not None and subject.get('subject_file_version') == '1.5'
            and case.get('expect', {}).get('rule') == 'QS1'):
        return {'route': 'reason', 'reason':
                'QS1 now accepts subject_file_version 1.5. This sealed case tested '
                "rejection solely for that version, so its rejection condition is retired; "
                'converting it into a QS14 missing-remote-declaration grade would test '
                'a different rule and requires a new case.'}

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
        try:
            parsed_subject = json.loads(subject_data)
        except (ValueError, UnicodeError):
            parsed_subject = None
        if not isinstance(parsed_subject, dict):
            parsed_subject = None
        row = {'id': case_id, **route(case, parsed_subject),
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
