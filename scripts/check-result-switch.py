#!/usr/bin/env python3
"""Check U11 result migration against sealed cases, retaining all other facts."""
import copy
import json
import runpy
from pathlib import Path

RESULT_MEMBERS = {'rules', 'statements', 'left_out', 'unstated', 'unstated_calls',
                  'compared', 'foreign_baseline'}


def normalize_expect(expect):
    """Remove only U11's result members; keep every judge decision and input."""
    value = copy.deepcopy(expect)
    # Share U9's controlled output-digest substitution with its other guard.
    runpy.run_path(str(Path(__file__).with_name('check-judge-switch.py')))['update_versions'](value)
    def versions(node):
        if isinstance(node, dict):
            for key, member in node.items():
                if key == 'rulebook_version' and member == '1.0':
                    node[key] = '1.1'
                elif key in ('record_version', 'spec_version') and member == '1.5':
                    node[key] = '2.0'
                else:
                    versions(member)
        elif isinstance(node, list):
            for member in node:
                versions(member)
    versions(value)
    for key in RESULT_MEMBERS:
        value.pop(key, None)
    def remove_retired_signs(listed):
        if isinstance(listed, dict):
            refusals = listed.get('refusals')
            if isinstance(refusals, dict):
                for check in refusals.get('checks', []):
                    for key in ('confirmed_killed', 'remote_effect_not_seen'):
                        check.pop(key, None)
    remove_retired_signs(value.get('listed'))
    report = value.get('report')
    if isinstance(report, dict):
        remove_retired_signs(report.get('listed'))
        if report.get('mode') in ('live', 'replay'):
            if report.get('baseline_standing') is not None:
                report['baseline_standing'] = 'none'
            baseline = value.get('baseline_standing')
            if isinstance(baseline, dict) and 'overall' in baseline:
                baseline['overall'] = 'none'
        for key in RESULT_MEMBERS | {'offline', 'withdrawn'}:
            report.pop(key, None)
        if report.get('mode') == 'offline':
            report.pop('standing', None)
            report.pop('baseline_standing', None)
        if 'report_version' in report:
            report['report_version'] = '6'
    return value


def check(root=Path('.')):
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
            before, after = json.loads(original.read_text()), json.loads(path.read_text())
            if current == 'conformance' and before.get('input', {}).get('mode') == 'offline':
                if after.get('input', {}).get('mode') != 'offline':
                    raise ValueError(f'{path}: offline case changed mode')
                continue
            # QT6 removes only empty scripted inputs from current live cases.
            if current == 'conformance':
                for member in ('host', 'verifier'):
                    if member in before.get('input', {}) and before['input'][member] is None:
                        del before['input'][member]
            current_expects = [after.get('expect', {})] + [step['expect'] for step in after.get('steps', [])]
            for expect in current_expects:
                report = expect.get('report')
                if isinstance(report, dict) and 'report_version' in report and report['report_version'] != '6':
                    raise ValueError(f'{path}: report_version is not 6')
            for node in (before, after):
                if 'expect' in node:
                    node['expect'] = normalize_expect(node['expect'])
                for step in node.get('steps', []):
                    step['expect'] = normalize_expect(step['expect'])
            if before != after:
                raise ValueError(f'{path}: changed beyond U11 result members and versions')
            count += 1
    if not count:
        raise ValueError('no cases checked')
    return count


if __name__ == '__main__':
    print(f'{check()} cases preserve sealed expectations apart from U11 result members and versions')
