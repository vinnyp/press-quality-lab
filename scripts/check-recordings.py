#!/usr/bin/env python3
"""Check synthetic recording documents for schema and publication defects."""
import argparse
import base64
import json
import math
from pathlib import Path
import re
import runpy
import subprocess
import sys

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
EMAIL = re.compile(r"[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}")


# This module shares only the standalone recorder's publication and key rules;
# neither script imports or invokes the Go collector.
RECORDER = runpy.run_path(str(ROOT / 'scripts/record.py'))
BEHAVIOUR2 = ROOT / 'docs/specs/conformance/schema/behaviour.schema.json'


def is_behaviour2(document):
    if not isinstance(document, dict):
        return False
    # A damaged version member must not let a new recording evade the check.
    entries = document.get('invocations', [])
    return (document.get('behaviour_version') == '2.0'
            or isinstance(document.get('system'), str) and 'invocations' in document
            or isinstance(entries, list) and any(isinstance(entry, dict) and 'run' in entry for entry in entries))


def check_behaviour2(document):
    validator = Draft202012Validator(json.loads(BEHAVIOUR2.read_text()))
    if not validator.is_valid(document):
        return ['schema violation']
    findings, keys = [], set()
    try:
        RECORDER['privacy'](document['form'])
        for entry in document['invocations']:
            key, run = entry['key'], entry['run']
            RECORDER['check_key'](key)
            canonical = RECORDER['canonical'](key)
            if canonical in keys:
                findings.append('repeated invocation key')
            keys.add(canonical)
            if (run['planted'] is not None) != (key['home'] == 'planted'):
                findings.append('planted observation disagrees with key')
            if key['computation'] is None and run['printed_value'] is not None:
                findings.append('subject has computation value')
            if run['end']['kind'] == 'could_not_start' and (run['leak_scan']['leaks'] or run['printed_value'] is not None):
                findings.append('unstarted program has a result')
            paths = []
            for change in run['home_changes']:
                RECORDER['privacy'](change['path'])
                paths.append(change['path'])
            if paths != sorted(set(paths), key=lambda p: p.encode()):
                findings.append('home changes must be unique and byte-sorted')
            if key.get('refusal', {}).get('role', '').startswith('read_') and paths:
                findings.append('read-back holds home changes')
            streams = {}
            for name in ('stdout', 'stderr'):
                stream = run[name]
                raw = base64.b64decode(stream['kept'], validate=True)
                streams[name] = raw
                if base64.b64encode(raw).decode() != stream['kept']:
                    findings.append('noncanonical stream base64')
                if (len(raw) != min(stream['bytes'], 1 << 20) or stream['cut'] != (stream['bytes'] > 1 << 20)
                        or RECORDER['digest'](raw) != stream['sha256']
                        or RECORDER['utf8_bytes'](raw[:65536]) != stream['head']):
                    findings.append(name + ': stream metadata differs from kept bytes')
                RECORDER['privacy'](raw)
                RECORDER['privacy'](stream['head'])
            if key['home'] != 'planted' and (run['leak_scan']['bound_reached'] or run['leak_scan']['leaks']):
                findings.append('non-planted invocation has a leak scan result')
            if key['home'] == 'planted' and any(run[name]['bytes'] >= 1 << 20 for name in ('stdout', 'stderr')) and not run['leak_scan']['bound_reached']:
                findings.append('stream reached scan bound')
            leak_keys = set()
            for leak in run['leak_scan']['leaks']:
                RECORDER['privacy'](leak['place'])
                pair = (leak['place'], leak['encoding'])
                if pair in leak_keys:
                    findings.append('duplicate leak')
                leak_keys.add(pair)
            expected_value = None
            if key['computation'] is not None and not run['stdout']['cut']:
                try:
                    expected_value = RECORDER['printed_value'](streams['stdout'])
                except (ValueError, UnicodeError, RecursionError):
                    pass
            if RECORDER['json_text'](expected_value) != RECORDER['json_text'](run['printed_value']):
                findings.append('computation value differs from stdout')
            if run['printed_value'] is not None:
                for value in RECORDER['string_values'](run['printed_value']):
                    RECORDER['privacy'](value)
    except (ValueError, TypeError, KeyError, UnicodeError):
        findings.append('invalid key or private encoded text')
    return findings


def form_digest(form, source):
    """QT5: hash one source file, or the build-selected source manifest."""
    # Single-file forms use the same source selection as the manual recorder.
    single = source / (form + '.txt') if source.is_dir() else source
    if single.is_file():
        return RECORDER['digest'](single.read_bytes())
    result = subprocess.run(['go', 'list', '-json', '-tags', 'form_' + form.replace('-', '_'), '.'],
                            cwd=source, check=True, capture_output=True, text=True)
    info = json.loads(result.stdout)
    names = info.get('GoFiles', []) + info.get('CgoFiles', [])
    if not names:
        raise ValueError('no compiled source files')
    manifest = [[name, 'file', RECORDER['digest']((source / name).read_bytes())]
                for name in sorted(names, key=lambda name: name.encode())]
    return RECORDER['digest'](RECORDER['canonical'](manifest).encode())


def check_offline(path, source, required=None):
    """Check the current corpus independently of legacy recording sets."""
    findings = []
    seen = set()
    required = required or {}
    if path.exists() and not path.is_dir():
        return 0, ['recordings path is not a directory']
    files = sorted(path.glob('*.json')) if path.exists() else []
    if not files:
        findings.append('nothing was evaluated: no offline recordings')
    for file in files:
        try:
            document = RECORDER['load'](file, preserved=True)
            problems = check_behaviour2(document)
            if not problems:
                seen.add(document['form'])
                keys = {RECORDER['canonical'](entry['key']) for entry in document['invocations']}
                for key in required.get(document['form'], []):
                    if RECORDER['canonical'](key) not in keys:
                        problems.append('missing required invocation ' + RECORDER['canonical'](key))
                if file.stem != document['form']:
                    problems.append('recording name differs from form')
                if document['form_sha256'] != form_digest(document['form'], source):
                    problems.append('form source digest differs')
        except (OSError, ValueError, subprocess.CalledProcessError):
            problems = ['cannot evaluate recording or source']
        findings.extend(file.name + ': ' + problem for problem in problems)
    for form in sorted(required.keys() - seen):
        for key in required[form]:
            findings.append(form + ': missing required invocation ' + RECORDER['canonical'](key))
    return len(files), findings


def check_tracked():
    result = subprocess.run(['git', 'ls-files', '-z'], cwd=ROOT, check=True, capture_output=True)
    findings = []
    count = 0
    for raw in result.stdout.split(b'\0'):
        if not raw:
            continue
        relative = Path(raw.decode())
        if 'recordings' not in relative.parts or relative.suffix != '.json':
            continue
        count += 1
        path = ROOT / relative
        try:
            document = RECORDER['load'](path)
        except (OSError, ValueError):
            findings.append(relative.as_posix() + ': invalid JSON')
            continue
        if is_behaviour2(document):
            try:
                document = RECORDER['load'](path, preserved=True)
                problems = check_behaviour2(document)
            except (ValueError, UnicodeError, RecursionError):
                problems = ['invalid JSON number or text']
            findings.extend(relative.as_posix() + ': ' + finding for finding in problems)
    if not count:
        findings.append('nothing was evaluated: no tracked recordings')
    return findings


def strings(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, list):
        for item in value:
            yield from strings(item)
    elif isinstance(value, dict):
        for key, item in value.items():
            yield key
            yield from strings(item)
        if value.get('body_encoding') == 'base64' and isinstance(value.get('body'), str):
            try:
                yield base64.b64decode(value['body'], validate=True).decode('utf-8', errors='replace')
            except ValueError:
                pass


def supplied_value_present(text):
    # A supplied value always starts with this prefix. Recognize its encoded
    # prefix too, without recovering or reporting any credential value.
    prefix = 'pql-synthetic-'
    patterns = {prefix, prefix.encode().hex(), prefix.encode().hex().upper()}
    for fmt in ('02x', '02X'):
        patterns.add(''.join('%' + format(b, fmt) for b in prefix.encode()))
    for fmt in ('04x', '04X'):
        patterns.add(''.join('\\u' + format(ord(c), fmt) for c in prefix))
    for encoder in (base64.b64encode, base64.urlsafe_b64encode):
        for offset in range(3):
            encoded = encoder(b'\0' * offset + prefix.encode() + b'\0\0').decode()
            patterns.add(encoded[math.ceil(offset * 8 / 6):(offset + len(prefix)) * 8 // 6])
    normalized = re.sub(r'\x1b\[[0-?]*[ -/]*[@-~]|\x1b.', '', text)
    normalized = re.sub(r'[ \t\n\r\f\v]', '', normalized)
    return any(pattern in candidate for pattern in patterns for candidate in (text, normalized))


def check_document(document, validator):
    findings = []
    if not validator.is_valid(document):
        findings.append('schema violation')
    if isinstance(document, dict) and document.get('part') == 'facts':
        synthetic = document.get('synthetic', {})
        if not isinstance(synthetic, dict) or synthetic.get('loopback_identity') is not True:
            findings.append('missing or false identity fact')
        if not isinstance(synthetic, dict) or synthetic.get('synthetic_credentials') is not True:
            findings.append('missing or false synthetic-value fact')
    values = list(strings(document))
    if any(EMAIL.search(value) for value in values):
        findings.append('email-like value')
    if any(supplied_value_present(value) for value in values):
        findings.append('unmasked supplied value')
    return findings


def check(path):
    validator = Draft202012Validator(json.loads((KIT / 'schema/recording-set.schema.json').read_text()))
    findings = []
    files = sorted(p for p in path.rglob('*') if p.is_file() and p.name != 'COMPLETE') if path.is_dir() else [path]
    if not files:
        return ['empty recording set']
    facts = 0
    for file in files:
        label = str(file.relative_to(path)) if path.is_dir() else file.name
        try:
            data = file.read_text()
            documents = [json.loads(line) for line in data.splitlines()] if file.suffix == '.jsonl' else [RECORDER['load'](file)]
        except (OSError, ValueError):
            findings.append(label + ': invalid JSON')
            continue
        for i, document in enumerate(documents, 1):
            if isinstance(document, dict) and document.get('part') == 'facts':
                facts += 1
            prefix = label + (f':{i}' if file.suffix == '.jsonl' else '')
            if is_behaviour2(document):
                try:
                    document = RECORDER['load'](file, preserved=True)
                    problems = check_behaviour2(document)
                except (ValueError, UnicodeError, RecursionError):
                    problems = ['invalid JSON number or text']
            elif isinstance(document, dict) and 'behaviour_version' in document:
                old_schema = json.loads((KIT / 'schema/behaviour.schema.json').read_text())
                problems = check_document(document, Draft202012Validator(old_schema))
            else:
                problems = check_document(document, validator)
            findings.extend(prefix + ': ' + finding for finding in problems)
    if path.is_dir() and facts != 1:
        findings.append('expected exactly one facts document')
    return findings


# These corpus witnesses use plain legacy masks. They describe the check's
# dependency edges separately because a recording set stores invocations, not
# the predicates, comparisons or computation captures of its replay consumer.
LEGACY_MASK = re.compile(r'pqlmasked[0-9a-f]{8}')


def one_json(text):
    try:
        json.loads(text, parse_constant=lambda value: (_ for _ in ()).throw(ValueError(value)))
        return True
    except (ValueError, TypeError):
        return False


def check_legacy_witness(path, witness):
    facts = json.loads((path / 'facts.json').read_text())
    outcomes = json.loads((path / 'outcomes.json').read_text())['outcomes']
    rows = [json.loads(line) for file in sorted((path / 'exchanges').glob('*.jsonl'))
            for line in file.read_text().splitlines()]
    selected = [r for r in rows if r['key'] == witness['source']['key'] and
                r['position'] == witness['source']['position']]
    if len(selected) != 1:
        return ['expected exactly one source exchange']
    row = selected[0]
    response = row['response']
    body = response['body']
    if response['body_encoding'] == 'base64':
        body = base64.b64decode(body).decode('utf-8')
    has_mask = bool(LEGACY_MASK.search(body or ''))
    shape = (('json_mask' if has_mask else 'json_clear') if one_json(body) else
             'broken_mask' if has_mask and one_json(LEGACY_MASK.sub('1', body)) else
             'broken_before')
    content_type = next((v for n, v in response['headers'] if n.lower() == 'content-type'), '')
    media = content_type.split(';', 1)[0].strip().lower()
    json_media = media == 'application/json' or media.endswith('+json')
    check = witness['check']
    key = row['key']
    dependency = None
    for name in ('judged', 'earlier', 'compared', 'computation'):
        if key in check.get(name, []):
            dependency = name
            break
    if (dependency == 'earlier' and key['kind'] == 'tool_call' and
            any(k['kind'] == 'tool_call' and k['start'] == key['start'] for k in check['judged']) and
            key not in check.get('compared', []) and key not in check.get('computation', [])):
        dependency = 'tool_exception'
    if dependency is None:
        return ['source is not a dependency']
    live = next(o['outcome'] for o in outcomes if o['check_id'] == check['id'])
    replay = witness['replay']['outcome']
    same_binaries = (witness['replay']['binary_digest'] == facts['binary_digest'] and
                     witness['replay']['mcp_executable_digest'] == facts['mcp_executable_digest'])
    guard = (facts['recording_version'] == '1' and check['family'] != 'key_leak' and
             replay in ('held', 'not_held') and shape == 'broken_mask' and json_media and
             dependency != 'tool_exception' and not (same_binaries and live == replay))
    # The exception is for the guard alone; earlier calls still count for marks.
    divergence = same_binaries and replay in ('held', 'not_held') and replay != live
    mark = check['family'] != 'key_leak' and replay == 'not_held' and has_mask and not guard and not divergence
    actual = dict(spec_version=facts['spec_version'], recording_version=facts['recording_version'],
                  body_shape=shape, content_type=content_type, live_outcome=live,
                  replay_outcome=replay, guard=guard, mark=mark, dependency=dependency)
    return [name + ' differs' for name, value in actual.items() if witness.get(name) != value]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('sets', nargs='*', type=Path)
    parser.add_argument('--tracked', action='store_true')
    parser.add_argument('--witnesses', type=Path)
    parser.add_argument('--offline-recordings', type=Path)
    parser.add_argument('--required-keys', type=Path, help='JSON object mapping forms to required invocation keys')
    parser.add_argument('--source', type=Path, default=ROOT / 'testdata/offline-subject')
    args = parser.parse_args()
    if not args.sets and not args.tracked and args.offline_recordings is None:
        parser.error('supply a recording or --tracked')
    tracked = check_tracked() if args.tracked else []
    for finding in tracked:
        print(finding)
    failed = bool(tracked)
    if args.offline_recordings is not None:
        required = json.loads(args.required_keys.read_text()) if args.required_keys else None
        count, problems = check_offline(args.offline_recordings, args.source, required)
        print(f'current offline recordings: {count}')
        for problem in problems:
            print(problem)
        failed = failed or bool(problems)
    witnesses = json.loads(args.witnesses.read_text()) if args.witnesses else []
    supplied = {path.name for path in args.sets}
    for witness in witnesses:
        if witness['set'] not in supplied:
            print(witness['set'] + ': witness set was not supplied')
            failed = True
    for path in args.sets:
        problems = check(path)
        for witness in witnesses:
            if witness['set'] == path.name:
                problems.extend(check_legacy_witness(path, witness))
        for finding in problems:
            print(path.name + ': ' + finding)
            failed = True
    return int(failed)


if __name__ == '__main__':
    sys.exit(main())
