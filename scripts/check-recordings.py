#!/usr/bin/env python3
"""Check synthetic recording documents for schema and publication defects."""
import argparse
import base64
import json
import math
from pathlib import Path
import re
import sys

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('kitpath.txt').read_text().strip())
EMAIL = re.compile(r"[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}")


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
            documents = [json.loads(line) for line in data.splitlines()] if file.suffix == '.jsonl' else [json.loads(data)]
        except (OSError, ValueError):
            findings.append(label + ': invalid JSON')
            continue
        for i, document in enumerate(documents, 1):
            if isinstance(document, dict) and document.get('part') == 'facts':
                facts += 1
            prefix = label + (f':{i}' if file.suffix == '.jsonl' else '')
            findings.extend(prefix + ': ' + finding for finding in check_document(document, validator))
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
    parser.add_argument('sets', nargs='+', type=Path)
    parser.add_argument('--witnesses', type=Path)
    args = parser.parse_args()
    failed = False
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
