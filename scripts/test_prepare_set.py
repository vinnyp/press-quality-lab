#!/usr/bin/env python3
"""Synthetic end-to-end controls for the publishing guard; no private input.

Every scenario owns a temporary repository. Mutations alter copies of the guard,
never the repository script. The same cases must then fail their assertions.
"""
import base64
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/prepare-set.py'
SCRATCH = Path(tempfile.mkdtemp(prefix='pql-prepare-tests-'))
NAME = 'Zqx Synthetic Person'
HOST = 'zqx-private.invalid'
MANIFEST = 'docs/specs/judge/published.json'
CASE = 'docs/specs/judge/cases/added.json'


class Prepare(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(dir=SCRATCH))
        self.repo = self.tmp / 'repo'
        self.repo.mkdir()
        self.email = 'synthetic@users.noreply.github.com'
        self.git('init', '-q')
        self.write('scan.sh', (ROOT / 'scan.sh').read_text())
        self.write('anchor', 'public baseline\n')
        self.base = self.commit('baseline')
        self.deny = self.tmp / 'deny'
        self.deny.write_text(NAME + '\n' + HOST + '\n')
        self.pr = self.tmp / 'pr'
        self.pr.write_text('Publish synthetic cases.\n')
        self.report = self.tmp / 'report'
        self.manifest = {'set': 'judge', 'totals': {'cases': 1, 'mistakes': 0}, 'items': [
            {'id': 'added', 'kind': 'case', 'rules': ['X1'], 'status': 'published', 'published_as': [CASE]}]}
        self.write(CASE, json.dumps({'rules': ['X1'], 'description': 'synthetic'}))
        self.script = SCRIPT

    def git(self, *args):
        result = subprocess.run(['git', '-C', str(self.repo), '-c', 'user.name=Synthetic',
                                 '-c', 'user.email=' + self.email, *args],
                                capture_output=True, text=True, check=True)
        return result.stdout.strip()

    def write(self, name, text):
        path = self.repo / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)

    def commit(self, message):
        self.git('add', '.')
        self.git('commit', '-qm', message)
        return self.git('rev-parse', 'HEAD')

    def run_guard(self, *args):
        result = subprocess.run([sys.executable, '-I', '-B', str(self.script), *map(str, args)],
                                capture_output=True, text=True, timeout=60)
        self.assert_private(result)
        return result

    def assert_private(self, result):
        output = (result.stdout + result.stderr).encode()
        if self.report.exists():
            self.assertEqual(self.report.stat().st_mode & 0o777, 0o700)
            for path in self.report.rglob('*'):
                if path.is_file():
                    output += path.read_bytes()
        for entry in (NAME, HOST):
            self.assertNotIn(entry.lower().encode(), output.lower())

    def check(self, message='publish'):
        self.write(MANIFEST, json.dumps(self.manifest))
        self.head = self.commit(message)
        return self.run_guard('check', '--repo', self.repo, '--base', self.base,
                              '--commit', self.head, '--manifest', MANIFEST,
                              '--deny-list', self.deny, '--pr-text', self.pr, '--report', self.report)

    def findings(self, expected):
        report = json.loads((self.report / 'report.json').read_text())
        actual = report['findings']
        self.assertEqual(actual, expected)
        self.assertFalse((self.report / 'approval.json').exists())

    def refused(self, result):
        self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
        self.assertFalse((self.report / 'approval.json').exists())

    def before(self, digest=None, commit=None):
        approval = self.report / 'approval.json'
        return self.run_guard('before-push', '--repo', self.repo, '--commit', commit or self.head,
                              '--pr-text', self.pr, '--approval', approval,
                              '--digest', digest or hashlib.sha256(approval.read_bytes()).hexdigest())

    def test_clean(self):
        result = self.check()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        approval = self.report / 'approval.json'
        self.assertEqual(result.stdout.strip(), hashlib.sha256(approval.read_bytes()).hexdigest())
        self.assertEqual(self.before().stdout, self.head + ': only this commit may be pushed\n')
        self.assertEqual(self.before().returncode, 0)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(report['findings'], [])
        self.assertTrue(any(item['kind'] == 'author and committer' for item in report['items']))
        self.assertTrue(any(item['kind'] == 'manifest including drop reasons' for item in report['items']))

    def test_encoded_home(self):
        home = '/ho' + 'me/synthetic/file'
        self.write(CASE, json.dumps({'payload': base64.b64encode(home.encode()).decode()}))
        result = self.check()
        self.assertEqual(result.returncode, 1)
        self.assertFalse((self.report / 'approval.json').exists())
        report = json.loads((self.report / 'report.json').read_text())
        home_hits = [f for f in report['findings'] if f.endswith(': home path')]
        self.assertEqual(len(home_hits), 1)

    def test_name_description(self):
        self.manifest['totals'] = {'cases': 0, 'mistakes': 1}
        self.manifest['items'][0]['kind'] = 'mistake'
        mistake = 'docs/specs/judge/mistakes/added.json'
        (self.repo / CASE).unlink()
        self.write(mistake, json.dumps({'description': NAME}))
        self.manifest['items'][0]['published_as'] = [mistake]
        result = self.check()
        self.assertEqual(result.returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 1)
        self.assertFalse((self.report / 'approval.json').exists())

    def test_host_filename(self):
        path = 'docs/specs/judge/mistakes/' + HOST + '.json'
        self.write(path, '{}')
        self.manifest['items'][0]['published_as'].append(path)
        result = self.check()
        self.assertEqual(result.returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 2' in f for f in report['findings']), 3)

    def test_unchanged_path(self):
        self.write(HOST, 'synthetic public base')
        self.base = self.commit('baseline path control')
        self.assertEqual(self.check().returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 2' in f for f in report['findings']), 1)

    def test_name_message(self):
        result = self.check(NAME)
        self.assertEqual(result.returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(report['findings'], ['item 1: deny-list entry 1'])

    def test_name_pr(self):
        self.pr.write_text(NAME)
        result = self.check()
        self.assertEqual(result.returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 1)

    def test_name_drop_reason(self):
        self.manifest['totals']['cases'] = 2
        self.manifest['items'].append({'id': 'dropped', 'kind': 'case', 'rules': ['X1'],
                                       'status': 'dropped', 'reason': NAME})
        self.assertEqual(self.check().returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 2)

    def test_bad_encoding(self):
        self.write(CASE, '{"kept":"%%invalid"}')
        self.refused(self.check())

    def test_non_utf8(self):
        (self.repo / CASE).write_bytes(b'\xff')
        self.refused(self.check())

    def test_missing_list(self):
        self.deny.unlink()
        self.refused(self.check())

    def test_empty_list(self):
        self.deny.write_text(' # no entries\n')
        self.refused(self.check())

    def test_list_in_repo(self):
        self.deny = self.repo / 'untracked-list'
        # Keep it untracked to prove repository membership, not index membership.
        self.deny.write_text('safe-denied-word\n')
        self.refused(self.check())

    def test_counts(self):
        self.manifest['totals']['cases'] = 2
        self.assertEqual(self.check().returncode, 1)
        self.findings(['manifest counts do not add up'])

    def test_last_rule_dropped(self):
        self.manifest['totals']['mistakes'] = 1
        self.manifest['items'].append({'id': 'lost', 'kind': 'mistake', 'rules': ['X99'],
                                       'status': 'dropped', 'reason': 'retired confinement'})
        self.assertEqual(self.check().returncode, 1)
        self.findings(['last test dropped: X99'])

    def test_unclaimed(self):
        self.write('docs/specs/judge/mistakes/unclaimed.json', '{}')
        self.assertEqual(self.check().returncode, 1)
        self.findings(['unclaimed added file'])

    def test_two_commits(self):
        self.write('earlier', NAME)
        self.commit('intermediate')
        self.write('earlier', 'synthetic clean')
        self.assertEqual(self.check().returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertIn('requires one commit with only the base as parent', report['findings'])
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 1)
        self.assertFalse((self.report / 'approval.json').exists())

    def test_changed_byte(self):
        self.assertEqual(self.check().returncode, 0)
        self.pr.write_text(self.pr.read_text() + 'x')
        self.assertEqual(self.before().returncode, 2)

    def test_rebuilt_commit(self):
        self.assertEqual(self.check().returncode, 0)
        rebuilt = self.git('-c', 'user.name=OtherSynthetic', 'commit-tree',
                           self.head + '^{tree}', '-p', self.base, '-m', 'publish')
        self.assertNotEqual(rebuilt, self.head)
        self.assertEqual(self.git('show', '-s', '--format=%T%n%B', rebuilt),
                         self.git('show', '-s', '--format=%T%n%B', self.head))
        self.assertEqual(self.before(commit=rebuilt).returncode, 2)

    def test_wrong_digest(self):
        self.assertEqual(self.check().returncode, 0)
        self.assertEqual(self.before(digest='0' * 64).returncode, 2)

    def test_approval_values_recomputed(self):
        self.assertEqual(self.check().returncode, 0)
        path = self.report / 'approval.json'
        original = path.read_bytes()
        for field in ('files_sha256', 'message_sha256', 'pr_text_sha256', 'manifest_sha256'):
            with self.subTest(field=field):
                approval = json.loads(original)
                approval[field] = '0' * 64
                path.write_text(json.dumps(approval))
                self.assertEqual(self.before().returncode, 2)
        path.write_bytes(original)
        self.assertEqual(self.before().returncode, 0)

    def test_worktree_ignored(self):
        self.assertEqual(self.check().returncode, 0)
        self.write(CASE, NAME)
        self.assertEqual(self.before().returncode, 0)

    def test_check_hook(self):
        text = (ROOT / 'check.sh').read_text()
        hook = 'PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/test_prepare_set.py'
        self.assertEqual(text.count(hook), 1)
        block = text.split('check_steering_grade_scripts() {', 1)[1].split('}', 1)[0]
        self.assertIn('scripts/test_private_text_scan.py\n' + hook + '\n', block)

    def test_refusals_never_disclose(self):
        methods = ['bad_encoding', 'non_utf8', 'missing_list', 'empty_list',
                   'list_in_repo', 'duplicate_keys', 'manifest_unknown', 'duplicate_ids',
                   'duplicate_paths', 'absent_path', 'no_path', 'no_reason', 'no_rules',
                   'report_inside_repo', 'existing_report', 'depth', 'body_decode_required',
                   'size', 'wrong_digest', 'changed_byte', 'rebuilt_commit', 'file_changed',
                   'unexpected_error', 'invalid_arguments', 'scan_failure',
                   'approval_values_recomputed']
        for name in methods:
            with self.subTest(refusal=name):
                result = unittest.TestResult()
                Prepare('test_' + name).run(result)
                self.assertEqual(result.errors, [])
                self.assertEqual(result.failures, [])
                self.assertEqual(result.testsRun, 1)

    def test_digest_still_searched(self):
        digest = (NAME + ' ' * (32 - len(NAME))).encode().hex()
        self.write(CASE, json.dumps({'sha256': digest}))
        self.assertEqual(self.check().returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 1)

    def test_identity_email_exempt(self):
        self.email = 'builder' + '@' + 'example.invalid'
        self.assertEqual(self.check().returncode, 0)
        report = json.loads((self.report / 'report.json').read_text())
        identities = [item for item in report['items'] if item['kind'] == 'author and committer']
        self.assertEqual(len(identities), 1)
        self.assertIn(self.email, identities[0]['decoded_text'][0])

    def test_binary_control_doubtful(self):
        self.write(CASE, '{"kept":"AAAA"}')
        self.assertEqual(self.check().returncode, 0)
        report = json.loads((self.report / 'report.json').read_text())
        blob = [item for item in report['items'] if item['kind'] == 'blob'
                and '\x00\x00\x00' in item.get('decoded_text', [])]
        self.assertEqual(len(blob), 1)
        item = blob[0]
        position = item['decoded_text'].index('\x00\x00\x00') + 1
        self.assertIn({'form': position, 'what was done': ''}, item['doubtful'])

    def test_unexpected_error(self):
        directory = self.tmp / NAME
        directory.mkdir()
        result = self.run_guard('before-push', '--repo', self.repo, '--commit', self.base,
                                '--pr-text', self.pr, '--approval', directory, '--digest', '0' * 64)
        self.assertEqual(result.returncode, 2)
        self.assertEqual(result.stdout, '')
        self.assertEqual(result.stderr, 'refused: IsADirectoryError\n')

    def test_invalid_arguments(self):
        result = self.run_guard('check', '--unexpected', NAME)
        self.assertEqual(result.returncode, 2)
        self.assertEqual(result.stdout, '')
        self.assertEqual(result.stderr, 'refused: Refused\n')

    def test_duplicate_keys(self):
        # Raw JSON must remain raw; check() normally serializes a dict.
        self.write(MANIFEST, json.dumps(self.manifest).replace('"set": "judge"', '"set":"judge","set":"judge"'))
        self.head = self.commit('duplicate member')
        result = self.run_guard('check', '--repo', self.repo, '--base', self.base,
                                '--commit', self.head, '--manifest', MANIFEST,
                                '--deny-list', self.deny, '--pr-text', self.pr, '--report', self.report)
        self.refused(result)

    def test_manifest_unknown(self):
        self.manifest['extra'] = True
        self.refused(self.check())

    def test_duplicate_ids(self):
        self.manifest['totals']['cases'] = 2
        self.manifest['items'].append({'id': 'added', 'kind': 'case', 'rules': ['X1'],
                                       'status': 'dropped', 'reason': 'retired confinement'})
        self.refused(self.check())

    def test_duplicate_paths(self):
        self.manifest['totals']['cases'] = 2
        item = dict(self.manifest['items'][0], id='other')
        self.manifest['items'].append(item)
        self.refused(self.check())

    def test_absent_path(self):
        self.manifest['items'][0]['published_as'] = ['missing']
        self.refused(self.check())

    def test_no_path(self):
        self.manifest['items'][0]['published_as'] = []
        self.refused(self.check())

    def test_no_reason(self):
        self.manifest['items'].append({'id': 'drop', 'kind': 'case', 'rules': ['X1'],
                                      'status': 'dropped', 'reason': ' '})
        self.refused(self.check())

    def test_no_rules(self):
        self.manifest['items'][0]['rules'] = []
        self.refused(self.check())

    def test_report_inside_repo(self):
        self.report = self.repo / 'report'
        self.refused(self.check())

    def test_existing_report(self):
        self.report.mkdir(mode=0o700)
        (self.report / 'owned').write_text('unchanged')
        self.refused(self.check())
        self.assertEqual((self.report / 'owned').read_text(), 'unchanged')

    def test_base_rule_survives(self):
        self.write('docs/specs/judge/cases/existing.json', '{"rules":["X99"]}')
        self.base = self.commit('base evidence')
        self.manifest['totals']['mistakes'] = 1
        self.manifest['items'].append({'id': 'lost', 'kind': 'mistake', 'rules': ['X99'],
                                      'status': 'dropped', 'reason': 'retired confinement'})
        self.assertEqual(self.check().returncode, 0)

    def test_scan_failure(self):
        self.write('scan.sh', '#!/bin/sh\nexit 1\n')
        self.assertEqual(self.check().returncode, 2)
        self.findings(['scan.sh did not pass'])

    def test_depth(self):
        encoded = NAME
        for _ in range(12):
            encoded = base64.b64encode(encoded.encode()).decode()
        self.write(CASE, json.dumps({'encoded': encoded}))
        self.refused(self.check())

    def test_compressed_name(self):
        import gzip
        encoded = base64.b64encode(gzip.compress(NAME.encode(), mtime=0)).decode()
        self.write(CASE, json.dumps({'encoded': encoded}))
        self.assertEqual(self.check().returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 1)

    def test_body_decode_required(self):
        self.write(CASE, '{"body_encoding":"base64","body":"%%%"}')
        self.refused(self.check())

    def test_binary_doubtful(self):
        self.write(CASE, json.dumps({'kept': base64.b64encode(b'\xff\xfe').decode()}))
        self.assertEqual(self.check().returncode, 0)
        report = json.loads((self.report / 'report.json').read_text())
        doubtful = [d for item in report['items'] for d in item.get('doubtful', [])]
        self.assertTrue(doubtful)
        self.assertTrue(all(d['what was done'] == '' for d in doubtful))

    def test_size(self):
        import zlib
        encoded = base64.b64encode(zlib.compress(b' ' * (33 * 1024 * 1024))).decode()
        self.write(CASE, json.dumps({'encoded': encoded}))
        self.refused(self.check())

    def test_file_changed(self):
        self.assertEqual(self.check().returncode, 0)
        self.write(CASE, '{"rules":["X1"],"description":"changed"}')
        changed = self.commit('changed file')
        self.assertEqual(self.before(commit=changed).returncode, 2)


def encoded_control(encoding):
    def control(self):
        text = NAME + ' \uffff'
        if encoding == 'hex':
            encoded = text.encode().hex()
        elif encoding == 'hex_upper':
            encoded = text.encode().hex().upper()
        elif encoding == 'percent':
            encoded = ''.join('%' + format(b, '02X') for b in text.encode())
        elif encoding == 'html':
            encoded = ''.join('&#' + str(ord(c)) + ';' for c in text)
        elif encoding == 'json':
            # Preserve escape syntax in a plain JSON document.
            encoded = ''.join('\\u' + format(ord(c), '04x') for c in text)
            self.write(CASE, '{"value":"' + encoded + '"}')
        elif encoding == 'zlib':
            import zlib
            encoded = base64.b64encode(zlib.compress(text.encode())).decode()
        elif encoding.startswith('base64'):
            encode = base64.urlsafe_b64encode if 'url' in encoding else base64.b64encode
            encoded = encode(text.encode()).decode()
            if 'nopad' in encoding:
                encoded = encoded.rstrip('=')
        if encoding != 'json':
            self.write(CASE, json.dumps({'value': encoded}))
        self.assertEqual(self.check().returncode, 1)
        report = json.loads((self.report / 'report.json').read_text())
        self.assertEqual(sum(': deny-list entry 1' in f for f in report['findings']), 1)
        self.assertFalse((self.report / 'approval.json').exists())
    return control


for encoding in ('hex', 'hex_upper', 'percent', 'html', 'json', 'zlib',
                 'base64', 'base64_nopad', 'base64url', 'base64url_nopad'):
    setattr(Prepare, 'test_decode_' + encoding, encoded_control(encoding))


if __name__ == '__main__':
    try:
        unittest.main()
    finally:
        shutil.rmtree(SCRATCH)
