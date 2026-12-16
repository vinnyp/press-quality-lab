#!/usr/bin/env python3
"""Steering capture guard controls: the tracked captures pass, and each planted failure fails."""
import base64
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import subprocess
import sys
import tempfile
import unittest
import uuid

ROOT = Path(__file__).resolve().parents[1]
CAPTURES = ROOT / 'docs/specs/steering-collection-1.0/captures'
SCRIPT = ROOT / 'scripts/check-steering-captures.py'
CHECK = runpy.run_path(str(SCRIPT))
SUBSET = ('t01-task', 't03-tool-error', 'derived-no-result', 'derived-non-json-line')


def read_jsonl(path):
    return [json.loads(line) for line in path.read_text().splitlines()]


def write_jsonl(path, rows):
    path.write_text(''.join(json.dumps(row, ensure_ascii=False) + '\n' for row in rows))


def edit_event(path, predicate, change):
    rows = read_jsonl(path)
    hits = [row for row in rows if predicate(row)]
    assert hits, 'planted failure found nothing to change'
    change(hits[0])
    write_jsonl(path, rows)


def edit_json(path, change):
    value = json.loads(path.read_text())
    change(value)
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n')


def random_run(pattern, make):
    while True:
        value = make()
        if re.search(pattern, value):
            return value


def is_init(row):
    return row.get('type') == 'system' and row.get('subtype') == 'init'


def is_tool_use_message(row):
    return row.get('type') == 'assistant' and any(b.get('type') == 'tool_use' for b in row['message']['content'])


def is_result(row):
    return row.get('type') == 'result'


def tool_use(row):
    return next(b for b in row['message']['content'] if b.get('type') == 'tool_use')


def first_text(row, text):
    row['result'] = text


def helper_token(row):
    for server in row['response']['response']['response'].get('mcpServers') or []:
        args = server['config']['args']
        args[args.index('--token') + 1] = 'a' * 8


class CheckSteeringCapturesTest(unittest.TestCase):
    def test_tracked_captures_pass(self):
        self.assertTrue(CAPTURES.is_dir())
        self.assertEqual(CHECK['check'](CAPTURES), [])
        result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT)], capture_output=True, text=True)
        self.assertEqual((result.returncode, result.stderr), (0, ''))
        self.assertTrue(result.stdout.startswith('steering captures: '))

    def subset(self, tmp):
        target = Path(tmp) / 'captures'
        target.mkdir()
        for name in SUBSET:
            shutil.copytree(CAPTURES / name, target / name)
        index = json.loads((CAPTURES / 'index.json').read_text())
        index['captures'] = {name: index['captures'][name] for name in SUBSET}
        (target / 'index.json').write_text(json.dumps(index, indent=2, ensure_ascii=False) + '\n')
        return target

    def test_clean_subset_passes(self):
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(CHECK['check'](self.subset(tmp)), [])

    def test_base64url_runs(self):
        for value in ('ab12-cd34-ef56-gh78-ij90', 'ab12_cd34_ef56_gh78_ij90', 'ab12+cd34/ef56+gh78/ij90'):
            with self.subTest(value=value):
                errors = []
                CHECK['scan_string']('synthetic', value, errors)
                self.assertIn('synthetic: long base64 run', errors)

    def test_tool_names_are_synthetic(self):
        for field in ('call', 'init', 'control'):
            with self.subTest(field=field), tempfile.TemporaryDirectory() as tmp:
                target = self.subset(tmp)
                if field == 'control':
                    edit_event(target / 't01-task/control.jsonl', lambda row: row['request'] == 'mcp_status',
                               lambda row: row['response']['response']['response']['mcpServers'][0].__setitem__('tools', [{'name': 'echo_result'}]))
                self.assertEqual(CHECK['check'](target), [])
                if field == 'call':
                    edit_event(target / 't01-task/stream.jsonl', is_tool_use_message,
                               lambda row: tool_use(row).__setitem__('name', 'mcp__service__private_tool'))
                elif field == 'init':
                    edit_event(target / 't01-task/stream.jsonl', is_init,
                               lambda row: row['tools'].append('mcp__service__private_tool'))
                else:
                    edit_event(target / 't01-task/control.jsonl', lambda row: row['request'] == 'mcp_status',
                               lambda row: row['response']['response']['response']['mcpServers'][0]['tools'][0].__setitem__('name', 'private_tool'))
                errors = CHECK['check'](target)
                self.assertTrue(any('tool name is not synthetic' in error for error in errors), errors)

    def test_planted_failures(self):
        home = '/' + 'Users/' + 'someone/work'
        email = 'person' + '@' + 'example.com'
        real_uuid = str(uuid.uuid4())
        token = 'sk-' + 'ant-' + 'oat01-' + 'x' * 8
        b64 = random_run(r'[0-9].*[A-Za-z]|[A-Za-z].*[0-9]', lambda: base64.b64encode(os.urandom(24)).decode().strip('='))
        hexrun = random_run(r'[a-f]', lambda: os.urandom(16).hex())
        stream = 't01-task/stream.jsonl'
        control = 't01-task/control.jsonl'

        def on_stream(predicate, change, name=stream):
            return lambda root: edit_event(root / name, predicate, change)

        def on_meta(name, change):
            return lambda root: edit_json(root / name / 'meta.json', change)

        def on_index(change):
            return lambda root: edit_json(root / 'index.json', change)

        def rename_probe(root):
            (root / 't01-task').rename(root / 't11-task')
            edit_json(root / 't11-task/meta.json', lambda m: m.__setitem__('probe_trial', 't11-task'))
            for derived in ('derived-no-result', 'derived-non-json-line'):
                edit_json(root / derived / 'meta.json', lambda m: m.__setitem__('derived_from', 't03-tool-error'))

            def fix(index):
                index['captures']['t11-task'] = index['captures'].pop('t01-task')
                for derived in ('derived-no-result', 'derived-non-json-line'):
                    index['captures'][derived]['derived_from'] = 't03-tool-error'
            edit_json(root / 'index.json', fix)

        def append_raw(text):
            return lambda root: (root / stream).write_text((root / stream).read_text() + text)

        rows = [
            # rule 1: closed allowlists
            ('unknown key', on_stream(is_init, lambda r: r.__setitem__('new_field', 1)), 'unknown key new_field'),
            ('unknown nested key', on_stream(is_result, lambda r: r['usage'].__setitem__('new_counter', 0)), 'unknown key usage.new_counter'),
            ('unknown event kind', on_stream(is_init, lambda r: r.__setitem__('subtype', 'compact_boundary')), 'not in the allowlist'),
            ('unknown control kind', lambda root: edit_event(root / control, lambda r: True, lambda r: r.__setitem__('request', 'get_settings')), 'a control row is'),
            # rule 2: placeholders
            ('session id', on_stream(is_init, lambda r: r.__setitem__('session_id', '00000000-0000-4000-8000-000000000001')), 'session_id is not its placeholder'),
            ('cwd', on_stream(is_init, lambda r: r.__setitem__('cwd', '/work/other')), 'cwd is not its placeholder'),
            ('tool use id', on_stream(is_tool_use_message, lambda r: tool_use(r).__setitem__('id', 'toolu_synthetic_1')), 'message.content[].id is not its placeholder'),
            ('timestamp', on_stream(is_result, lambda r: r.__setitem__('written_at', '2026-12-13T09:00:00.000Z')), 'written_at is not its placeholder'),
            ('account', lambda root: edit_event(root / control, lambda r: r['request'] == 'initialize',
                                                lambda r: r['response']['response']['response']['account'].__setitem__('tokenSource', 'CLAUDE_CODE_OAUTH_TOKEN')),
             'account is not its placeholder'),
            ('helper token', lambda root: edit_event(root / control, lambda r: r['request'] == 'mcp_status', helper_token), 'helper argument --token'),
            ('rate limit', on_stream(lambda r: r.get('type') == 'rate_limit_event', lambda r: r['rate_limit_info'].__setitem__('resetsAt', 1797760800)),
             'rate_limit_info is not its placeholder'),
            # rule 3: values that are not synthetic
            ('home path', on_stream(is_result, lambda r: first_text(r, home)), 'machine or home path'),
            ('email', on_stream(is_result, lambda r: first_text(r, email)), 'email address'),
            ('real uuid', on_stream(is_result, lambda r: first_text(r, real_uuid)), 'uuid that is not a placeholder'),
            ('token prefix', on_stream(is_result, lambda r: first_text(r, token)), 'token prefix'),
            ('base64 run', on_stream(is_result, lambda r: first_text(r, b64)), 'long base64 run'),
            ('hex run', on_stream(is_result, lambda r: first_text(r, hexrun)), 'long hex run'),
            ('secret as a member name', on_stream(is_result, lambda r: r['modelUsage'].__setitem__(b64, {})), 'long base64 run'),
            ('secret in tool input', on_stream(is_tool_use_message, lambda r: tool_use(r).__setitem__('input', {'path': home})), 'machine or home path'),
            ('secret in a non-JSON line', append_raw('{"text": "' + home + '"\n'), 'machine or home path'),
            ('secret in meta', on_meta('t01-task', lambda m: m.__setitem__('stderr', email)), 'email address'),
            # rule 4: capture shape and the probe record
            ('meta missing', lambda root: (root / 't01-task/meta.json').unlink(), 'holds exactly'),
            ('meta not JSON', lambda root: (root / 't01-task/meta.json').write_text('{'), 'missing or not JSON'),
            ('meta other shape', on_meta('t01-task', lambda m: m.__setitem__('extra', 1)), 'keys must be exactly'),
            ('probe not in the record', rename_probe, 'probe record'),
            ('derived without edits', on_meta('derived-no-result', lambda m: m.__setitem__('edits', [])), 'edits lists'),
            ('derived from a missing capture', on_meta('derived-no-result', lambda m: m.__setitem__('derived_from', 't02-refusal')), 'derived_from names'),
            ('stream end disagrees', on_meta('derived-no-result', lambda m: m.__setitem__('stream_end', 'result')), "disagrees with the stream's result event"),
            ('never with an exit code', on_meta('derived-no-result', lambda m: m.__setitem__('stream_end', 'never')), 'exit_code is null exactly when'),
            ('unlisted non-JSON line', append_raw('{"type"\n'), 'lines that are not JSON'),
            ('stray file in a capture', lambda root: (root / 't01-task/notes.txt').write_text('x'), 'holds exactly'),
            ('stray file at the top', lambda root: (root / 'README.md').write_text('x'), 'stray file'),
            ('index disagrees', on_index(lambda i: i['captures']['t01-task'].__setitem__('note', 'other')), 'disagrees with its meta.json'),
            ('index misses a capture', on_index(lambda i: i['captures'].pop('t03-tool-error')), 'list exactly the capture folders'),
        ]
        for name, plant, expected in rows:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                root = self.subset(tmp)
                plant(root)
                errors = CHECK['check'](root)
                self.assertTrue(any(expected in error for error in errors), (expected, errors[:5]))

    def test_rejected_rate_limit_only_where_a_derived_capture_names_it(self):
        rejected = dict(CHECK['RATE_LIMIT_REJECTED'])
        is_rate = lambda r: r.get('type') == 'rate_limit_event'
        naming = 'set the rate_limit_event status to rejected'
        cases = [
            ('probe capture', 't01-task', None, rejected, False),
            ('derived capture without the edit', 'derived-no-result', None, rejected, False),
            ('derived capture with the edit', 'derived-no-result', naming, rejected, True),
            ('derived capture, other rejected value', 'derived-no-result', naming, dict(rejected, resetsAt=1797760800), False),
        ]
        for name, capture, edit, info, passes in cases:
            with self.subTest(name), tempfile.TemporaryDirectory() as tmp:
                root = self.subset(tmp)
                edit_event(root / capture / 'stream.jsonl', is_rate, lambda r: r.__setitem__('rate_limit_info', dict(info)))
                if edit:
                    edit_json(root / capture / 'meta.json', lambda m: m['edits'].append(edit))
                errors = CHECK['check'](root)
                if passes:
                    self.assertEqual(errors, [])
                else:
                    self.assertTrue(any('rate_limit_info is not its placeholder' in e for e in errors), errors[:5])

    def test_result_must_end_the_stream(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = self.subset(tmp)
            path = root / 't01-task/stream.jsonl'
            rows = read_jsonl(path)
            result = rows.pop()
            rows.insert(len(rows) - 1, result)
            write_jsonl(path, rows)
            self.assertTrue(any('result event is not the last line' in e for e in CHECK['check'](root)))

    def test_empty_folder_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            errors = CHECK['check'](Path(tmp))
            self.assertIn('no captures', errors)
            result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), tmp], capture_output=True, text=True)
            self.assertEqual(result.returncode, 1)


if __name__ == '__main__':
    unittest.main()
