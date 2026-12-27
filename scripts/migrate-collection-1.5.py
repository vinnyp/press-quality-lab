"""Migrate collection 1.5's cases from sealed 1.4, without running a collector.

Cases and the QR15 corpus list are written. Existing cases require --replace-cases.
Inputs, recordings,
baselines and judge inputs retain their original bytes (QE1, QS1, QT5).
"""

import argparse
import importlib.util
import hashlib
import json
from pathlib import Path
import shutil

ROOT = Path(__file__).resolve().parents[1]


def load(path):
    return json.loads(path.read_bytes())


def owner(subject, entry):
    """QE25: row entries name a declared command or MCP tool."""
    if 'words' in entry:
        return next(c for c in subject['commands'] if c['words'] == entry['words'])
    return next(t for t in subject['live']['mcp']['tools'] if t['name'] == entry['tool'])


def rows_descriptions(rows, subject, mode):
    """QE25, QS13: 1.3 locations govern offline or live; object reasons are inherited.

    No sealed case declares a store description, or a description-local reason.
    Older subjects are intentionally retained, rather than rewritten as version 1.4.
    """
    if rows is None:
        return
    description = 'offline' if mode == 'offline' else 'live'
    if 'unused' in rows:
        return
    for location in rows['locations']:
        declared = owner(subject, location['entry'])['rows']
        if declared[description] != location['location']:
            raise ValueError('row location disagrees with its subject declaration')
        location['description'] = description
    for reason in rows['may_be_empty']:
        declared = owner(subject, reason['entry'])['rows']
        if declared['may_be_empty'] != reason['reason']:
            raise ValueError('row reason disagrees with its subject declaration')
        reason['description'] = description
        reason['inherited'] = True
    if any(isinstance(c.get('rows'), dict) and 'store' in c['rows'] for c in subject['commands']):
        raise ValueError('a new store description needs its own migration rule')
    rows['unused'] = []


def refusal_kinds(refusals, subject):
    """QE25: every sealed refusal declares text; previews count zero."""
    if refusals is None:
        return
    for check in refusals['checks']:
        declared = owner(subject, dict(words=check['words']))['refusal']
        if 'preview' in declared or declared['text'] != check['text']:
            raise ValueError('a new refusal declaration needs its own migration rule')
        check['kind'] = 'refusal'
    refusals['previews'] = 0


def standard_input(subject, mode):
    """QE25, QS7: no 1.4 case has the new subject-1.4 stdin declaration."""
    if any('stdin' in setting for setting in subject.get('offline', [])):
        raise ValueError('a new stdin declaration needs its own migration rule')
    return [] if mode == 'offline' else None


def replay_masks(mode):
    """QE25, QL70: twins read version 2, so none is guarded.

    No red check depends on a masked response body in the sealed cases. The fixtures
    of red cases emit ordinary records, cursors, counts and errors, not credentials.
    Header masks do not count. The response-part fixture has masked bodies, but its
    checks are never red. CASES.md records the fixture/dependency audit.
    """
    return dict(guarded=[], marked=[]) if mode == 'replay' else None


def upgrade_report(report, subject, mode, masks=None):
    """QE23, QL60: version 5, including reports whose listed is null."""
    report['report_version'] = '5'
    listed = report['listed']
    if listed is None:
        return
    rows_descriptions(listed['rows'], subject, mode)
    refusal_kinds(listed['refusals'], subject)
    listed['masks'] = replay_masks(mode) if masks is None else masks
    listed['stdin'] = standard_input(subject, mode)


def hints_listed(subject, case, check_held):
    """QL66 is unchanged; retain the sealed migration's listing derivation."""
    spec = importlib.util.spec_from_file_location('collection_14_hints', ROOT / 'scripts/migrate-collection-1.4.py')
    previous = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(previous)
    return previous.hints_listed(subject, case, check_held)


def refresh_corpus(source, target):
    """QR15: retain history and references, changing only the three named fields.

    The historical control keeps its old profile and manifest. The version-only
    control takes current digests; the digest controls retain their single fault.
    Case identities are replaced in raw bytes, preserving every other byte.
    """
    source, target = Path(source), Path(target)
    kit = target if (target / 'suite/manifest.json').exists() else ROOT / 'docs/specs/conformance-collection-1.5'
    manifest = hashlib.sha256((kit / 'suite/manifest.json').read_bytes()).hexdigest()
    helper_spec = importlib.util.spec_from_file_location('promotion_profiles', ROOT / 'scripts/migrate-promotion-fixtures.py')
    helper = importlib.util.module_from_spec(helper_spec)
    helper_spec.loader.exec_module(helper)
    subject = helper.profile_digests(kit)['subject']
    old_raw = (source / 'named/corpus-list.jsonl').read_bytes()
    lines = old_raw.splitlines(keepends=True)
    for index, raw in enumerate(lines[1:], 1):
        entry = json.loads(raw)
        if entry['kind'] != 'promotion' or entry['release'] == 'C-test.1':
            continue
        replacements = {'spec_version': '1.0' if entry['release'] == 'V-test.1' else '1.5'}
        if entry['release'] != 'W-test.1':
            replacements['manifest_sha256'] = manifest
        if entry['release'] != 'Z-test.subject':
            replacements['subject_profile_sha256'] = subject
        for field, value in replacements.items():
            raw = raw.replace(('"' + field + '":"' + entry[field] + '"').encode(),
                              ('"' + field + '":"' + value + '"').encode())
        lines[index] = raw
    new_raw = b''.join(lines)
    path = target / 'named/corpus-list.jsonl'
    previous = path.read_bytes() if path.exists() else old_raw
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(new_raw)
    identities = {hashlib.sha256(raw).hexdigest().encode() for raw in (previous, old_raw)}
    new_identity = hashlib.sha256(new_raw).hexdigest().encode()
    for case in (target / 'cases').glob('*/case.json'):
        raw = case.read_bytes()
        for identity in identities:
            raw = raw.replace(identity, new_identity)
        case.write_bytes(raw)
    return new_raw


def migrate(source, target, replace=False):
    """QE1, QS1, QT5: older inputs stay valid; copy every unnamed file verbatim."""
    source_kit, target_kit = Path(source), Path(target)
    source, target = source_kit / 'cases', target_kit / 'cases'
    if source.resolve() == target.resolve():
        raise ValueError('source and destination cases must differ')
    if target.exists() and not replace:
        raise ValueError('cases already exist; use --replace-cases')
    target.mkdir(parents=True, exist_ok=True)
    counts = {}
    for directory in sorted(source.iterdir()):
        if not directory.is_dir():
            shutil.copy2(directory, target / directory.name)
            continue
        destination = target / directory.name
        shutil.copytree(directory, destination, dirs_exist_ok=True)
        case = load(directory / 'case.json')
        subject = load(directory / case['input']['subject_file'])
        report = case['expect']['report']
        upgrade_report(report, subject, case['input']['mode'])
        (destination / 'case.json').write_text(json.dumps(case, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')
        key = (case['input']['mode'], case['kind'])
        counts[key] = counts.get(key, 0) + 1
    refresh_corpus(source_kit, target_kit)
    return counts


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--kit-1-4', type=Path, required=True)
    parser.add_argument('--kit-1-5', type=Path, required=True)
    parser.add_argument('--replace-cases', action='store_true')
    args = parser.parse_args()
    try:
        counts = migrate(args.kit_1_4, args.kit_1_5, args.replace_cases)
    except ValueError as error:
        parser.error(str(error))
    for key, count in sorted(counts.items()):
        print(*key, count)


if __name__ == '__main__':
    main()
