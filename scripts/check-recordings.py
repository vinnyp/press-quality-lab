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


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('sets', nargs='+', type=Path)
    args = parser.parse_args()
    failed = False
    for path in args.sets:
        for finding in check(path):
            print(path.name + ': ' + finding)
            failed = True
    return int(failed)


if __name__ == '__main__':
    sys.exit(main())
