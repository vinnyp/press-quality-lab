#!/usr/bin/env python3
"""Fail-closed controls for the manual QT5 plan generator and driver."""
import base64
import copy
import hashlib
import json
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
M = runpy.run_path(str(ROOT / 'scripts/record-offline.py'))


def key(words=None, home='seed', book=None, step=None):
    return dict(words=words or [], offline_args=[], env=[], runbook=book,
                step=step, computation=None, home=home)


def subject(budget=3):
    return {'commands': [{'words': [], 'budget_seconds': budget}], 'offline': [], 'runbooks': []}


def document(k):
    stream = {'bytes': 0, 'sha256': hashlib.sha256(b'').hexdigest(), 'cut': False, 'head': '', 'kept': ''}
    return {'behaviour_version': '2.0', 'form': 'synthetic', 'form_sha256': '0' * 64,
            'system': 'macos', 'invocations': [{'key': k, 'run': {
                'end': {'kind': 'exit', 'code': 0}, 'stdout': stream, 'stderr': dict(stream),
                'home_changes': [], 'planted': None, 'leak_scan': {'bound_reached': False, 'leaks': []},
                'printed_value': None}}]}


class RecordOfflineTests(unittest.TestCase):
    def test_dropped_call(self):
        k = key()
        plan = {'keys': [{'key': k}, {'key': key(['other'])}]}
        with self.assertRaisesRegex(ValueError, 'calls differ'):
            M['validate'](document(k), plan)

    def test_changed_result(self):
        first = document(key())
        second = copy.deepcopy(first)
        second['invocations'][0]['run']['end']['code'] = 1
        with self.assertRaisesRegex(ValueError, 'end.code'):
            M['agree'](first, second)

    def test_existing_file(self):
        with tempfile.TemporaryDirectory() as temp:
            source, target = Path(temp) / 'new', Path(temp) / 'existing'
            source.write_bytes(b'new')
            target.write_bytes(b'foreign')
            with self.assertRaises(FileExistsError):
                M['publish'](source, target)
            self.assertEqual(target.read_bytes(), b'foreign')

    def test_home_path(self):
        k = key()
        value = document(k)
        raw = b'/ho' + b'me/synthetic/private\n'
        value['invocations'][0]['run']['stdout'] = {
            'bytes': len(raw), 'sha256': hashlib.sha256(raw).hexdigest(), 'cut': False,
            'head': raw.decode(), 'kept': base64.b64encode(raw).decode()}
        with self.assertRaises(ValueError):
            M['validate'](value, {'keys': [{'key': k}]})

    def test_conflicting_inputs_and_renamed_cases(self):
        for ids in [('original', 'a-later'), ('renamed', 'also-renamed')]:
            rows = [{'id': i, 'form': 'synthetic', 'subject': subject(b), 'calls': [key()]}
                    for i, b in zip(ids, [3, 4])]
            plans, findings = M['plans'](rows)
            self.assertEqual(plans, {})
            self.assertEqual(findings[0]['cases'], list(ids))
            self.assertEqual([v['budget_seconds'] for v in findings[0]['inputs']], [3, 4])

    def test_runbook_order_and_captures(self):
        s = subject()
        s['runbooks'] = [{'name': 'book', 'steps': [
            {'name': 'z-prior', 'words': [], 'budget_seconds': 2, 'checks': []},
            {'name': 'a-later', 'words': [], 'budget_seconds': 5, 'checks': [
                {'expected': {'computation': {'argv': ['/bin/cat', '{CAPTURE:z-prior}'],
                    'budget_seconds': 1, 'declared_files': [], 'captures': ['z-prior']}}}]}]}]
        first = key(home='runbook', book='book', step='z-prior')
        second = key(home='runbook', book='book', step='a-later')
        computation = key(home='scratch', book='book', step='a-later')
        computation.update(words=None, computation=['/bin/cat', '{CAPTURE:z-prior}'])
        plans, findings = M['plans']([{'id': 'renamed', 'form': 'synthetic', 'subject': s,
                                     'calls': [computation, second, first]}])
        self.assertEqual(findings, [])
        calls = plans['synthetic']['keys']
        self.assertEqual([c['key'] for c in calls], [first, second, computation])
        self.assertEqual([c['budget_seconds'] for c in calls], [2, 5, 1])
        self.assertEqual(calls[2]['capture_steps'], ['z-prior'])

    def test_refusal_order(self):
        s = subject()
        s['commands'][0]['refusal'] = {'env': {}}
        calls = []
        for role in reversed(M['ROLES']):
            k = key()
            k['refusal'] = {'command': [], 'role': role, 'env': {}}
            calls.append(k)
        plans, findings = M['plans']([{'id': 'renamed', 'form': 'synthetic',
                                      'subject': s, 'calls': calls}])
        self.assertEqual(findings, [])
        self.assertEqual([c['key']['refusal']['role'] for c in plans['synthetic']['keys']],
                         ['read_first', 'unconfirmed', 'read_refused', 'flag', 'confirmed',
                          'read_confirmed', 'read_last', 'read_repeat'])

    def test_platform_specific_source_digest(self):
        responses = [mock.Mock(stdout=json.dumps({'GoFiles': ['main.go', 'native_darwin.go']})),
                     mock.Mock(stdout=json.dumps({'GoFiles': ['main.go', 'native_linux.go']}))]
        with mock.patch.object(M['subprocess'], 'run', side_effect=responses):
            with self.assertRaisesRegex(ValueError, 'platform-specific compiled source manifest'):
                M['portable_sources']('synthetic')

    def test_single_file_form_digest(self):
        with tempfile.TemporaryDirectory() as temp:
            source = Path(temp)
            program = source / 'renamed-form.txt'
            program.write_bytes(b'synthetic nonprogram\n')
            with mock.patch.object(M['C']['subprocess'], 'run', side_effect=AssertionError('must not build a one-file form')):
                self.assertEqual(M['C']['form_digest']('renamed-form', source),
                                 hashlib.sha256(b'synthetic nonprogram\n').hexdigest())
            program.write_bytes(b'changed synthetic nonprogram\n')
            self.assertNotEqual(M['C']['form_digest']('renamed-form', source),
                                hashlib.sha256(b'synthetic nonprogram\n').hexdigest())

    def test_literal_inputs(self):
        s = subject()
        s['offline'] = [{'applies_to': [[]], 'env': {'SYNTHETIC': 'literal'}, 'stdin': 'bytes\n'}]
        s['secret'] = {'path': 'token', 'token': 'synthetic-token'}
        k = key(home='planted')
        k['env'] = ['SYNTHETIC']
        k['stdin'] = hashlib.sha256(b'bytes\n').hexdigest()
        result = M['call_inputs'](k, s)
        self.assertEqual(result['env'], {'SYNTHETIC': 'literal'})
        self.assertEqual(result['stdin'], 'bytes\n')
        self.assertEqual(result['secret'], s['secret'])


if __name__ == '__main__':
    unittest.main()
