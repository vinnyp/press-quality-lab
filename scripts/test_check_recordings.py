#!/usr/bin/env python3
"""Publication checker controls: each row changes one passing document."""
import base64
import copy
import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('certified-kitpath.txt').read_text().strip())
CHECK = runpy.run_path(str(ROOT / 'scripts/check-recordings.py'))


class CheckRecordingsTest(unittest.TestCase):
    def test_committed_sets(self):
        paths = [KIT / 'recordings' / name for name in ('known-good-get', 'known-good-list', 'known-good-sync-503', 'short-random')]
        for path in paths:
            self.assertEqual(CHECK['check'](path), [])
        result = subprocess.run([sys.executable, '-I', '-B', str(ROOT / 'scripts/check-recordings.py'),
                                 *map(str, paths)], capture_output=True, text=True)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

    def test_single_mutation_rows(self):
        source = KIT / 'recordings/known-good-get'
        facts = json.loads((source / 'facts.json').read_text())
        exchange = json.loads(next((source / 'exchanges').glob('*.jsonl')).read_text())
        email = 'synthetic' + '@' + 'example.invalid'
        mutations = [
            ('identity', facts, lambda d: d['synthetic'].pop('loopback_identity'),
             ['schema violation', 'missing or false identity fact']),
            ('synthetic', facts, lambda d: d['synthetic'].pop('synthetic_credentials'),
             ['schema violation', 'missing or false synthetic-value fact']),
            ('email', exchange, lambda d: d['response'].__setitem__('body', email), ['email-like value']),
            ('supplied', exchange, lambda d: d['request']['headers'][0].__setitem__(1, 'pql-synthetic-fixture-key'), ['unmasked supplied value']),
            ('schema', exchange, lambda d: d['response'].__setitem__('status', 99), ['schema violation']),
            ('false-identity', facts, lambda d: d['synthetic'].__setitem__('loopback_identity', False), ['missing or false identity fact']),
            ('false-synthetic', facts, lambda d: d['synthetic'].__setitem__('synthetic_credentials', False), ['missing or false synthetic-value fact']),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'document.json'
            for name, passing, mutate, expected in mutations:
                with self.subTest(name=name):
                    path.write_text(json.dumps(passing))
                    self.assertEqual(CHECK['check'](path), [])
                    changed = copy.deepcopy(passing)
                    mutate(changed)
                    path.write_text(json.dumps(changed))
                    self.assertEqual(CHECK['check'](path), ['document.json: ' + f for f in expected])
                    result = subprocess.run([sys.executable, '-I', '-B', str(ROOT / 'scripts/check-recordings.py'), str(path)], capture_output=True, text=True)
                    self.assertEqual(result.returncode, 1)
                    self.assertEqual(result.stdout.splitlines(), ['document.json: document.json: ' + f for f in expected])
                    self.assertEqual(result.stderr, '')

    def test_encoded_supplied_values(self):
        source = KIT / 'recordings/known-good-get'
        passing = json.loads(next((source / 'exchanges').glob('*.jsonl')).read_text())
        from jsonschema import Draft202012Validator
        validator = Draft202012Validator(json.loads((ROOT / Path(__file__).with_name('current-kitpath.txt').read_text().strip() / 'schema/recording-set.schema.json').read_text()))
        self.assertEqual(CHECK['check_document'](passing, validator), [])
        value = 'pql-synthetic-fixture-key'
        for text in (value, value.encode().hex(), base64.b64encode(value.encode()).decode(),
                     ''.join('%' + format(b, '02X') for b in value.encode()),
                     ''.join('\\u' + format(ord(c), '04x') for c in value), ' '.join(value)):
            changed = copy.deepcopy(passing)
            changed['response']['body'] = text
            self.assertEqual(CHECK['check_document'](changed, validator), ['unmasked supplied value'])

    def test_emails_anywhere_including_binary_body(self):
        source = KIT / 'recordings/known-good-get'
        passing = json.loads(next((source / 'exchanges').glob('*.jsonl')).read_text())
        from jsonschema import Draft202012Validator
        validator = Draft202012Validator(json.loads((ROOT / Path(__file__).with_name('current-kitpath.txt').read_text().strip() / 'schema/recording-set.schema.json').read_text()))
        self.assertEqual(CHECK['check_document'](passing, validator), [])
        for text in ('a' + '@' + 'example.invalid', 'noreply' + '@' + 'anthropic.com', 'x' + '@' + 'users.noreply.github.com'):
            for location in ('body', 'header', 'binary'):
                changed = copy.deepcopy(passing)
                if location == 'body':
                    changed['response']['body'] = text
                elif location == 'header':
                    changed['response']['headers'].append(['x-test', text])
                else:
                    changed['response']['body'] = base64.b64encode(b'\xff' + text.encode()).decode()
                    changed['response']['body_encoding'] = 'base64'
                self.assertEqual(CHECK['check_document'](changed, validator), ['email-like value'])


if __name__ == '__main__':
    unittest.main()
