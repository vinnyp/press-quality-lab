#!/usr/bin/env python3
"""Made-up publication inputs and independent, single-guard mutations."""
import argparse
import base64
import contextlib
import hashlib
import gzip
import unicodedata
import importlib.util
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import signal
import shlex
import sys
import time
import unittest
from unittest.mock import patch, Mock

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = Path(os.environ.get('PQL_PREPARE_SCRIPT', ROOT / 'scripts/prepare-set.py'))
sys.path.insert(0, str(SCRIPT.parent))
SCRATCH = Path(tempfile.mkdtemp(prefix='pql-prepare-tests-', dir=os.environ.get('TMPDIR', '/tmp')))
NAME = 'Zqx Synthetic Person'
HOST = 'zqx-private.invalid'
MANIFEST = 'docs/specs/judge/published.json'
CASE = 'docs/specs/judge/cases/added.json'
SPEC = importlib.util.spec_from_file_location('prepare', SCRIPT)
GUARD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(GUARD)


class Prepare(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(dir=SCRATCH))
        self.repo = self.tmp / 'repo'
        self.repo.mkdir()
        self.git('init', '-q', '-b', 'main')
        self.write('scan.sh', (ROOT / 'scan.sh').read_text())
        self.write('anchor', 'public baseline\n')
        self.base = self.commit('baseline')
        self.public = self.tmp / 'public'
        self.command(['git', 'clone', '-q', '--bare', '--', str(self.repo), str(self.public)])
        self.deny = self.tmp / 'deny'
        self.deny.write_text(NAME + '\n' + HOST + '\n')
        self.pr = self.tmp / 'pr'
        self.pr.write_text('Publish synthetic cases.\n')
        self.report = self.tmp / 'report'
        self.manifest = {'set': 'judge', 'totals': {'cases': 1, 'mistakes': 0}, 'items': [
            {'id': 'added', 'kind': 'case', 'rules': ['X1'], 'status': 'published', 'published_as': [CASE]}]}
        self.write(CASE, '{"rules":["X1"],"description":"synthetic"}')
        self.args = argparse.Namespace(repo=str(self.repo), commit='', public_url=str(self.public),
            branch='publish', pr_title='Publish cases', pr_text=str(self.pr), deny_list=str(self.deny),
            allow_signature=False, dispositions=None, base=self.base, manifest=MANIFEST, report=str(self.report))

    def command(self, argv, **kw):
        return subprocess.run(argv, capture_output=True, check=True, env=GUARD.clean_env(), **kw)

    def git(self, *args, input=None):
        return self.command(['git', '-C', str(self.repo), '-c', 'user.name=Synthetic',
            '-c', 'user.email=synthetic@users.noreply.github.com', *args], input=input).stdout.decode().strip()

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def commit(self, message):
        self.git('add', '.')
        self.git('commit', '-qm', message)
        return self.git('rev-parse', 'HEAD')

    def prepare(self, message='publish'):
        self.write(MANIFEST, json.dumps(self.manifest))
        self.args.commit = self.commit(message)
        return self.args.commit

    def evaluate(self):
        self.report.mkdir(mode=0o700, exist_ok=True)
        return GUARD.evaluate(self.args, self.report, '01' * 32)

    def evaluate_clean(self):
        # Owner answers all binary-form questions; no answer is inferred by the guard.
        approval, report, files, status = self.evaluate()
        questions = [d['answer_key'] for r in report['items'] for d in r.get('doubtful', [])]
        if questions:
            dispositions = self.tmp / 'answers'
            dispositions.write_text(json.dumps({q: 'Reviewed synthetic binary bytes' for q in questions}))
            self.args.dispositions = str(dispositions)
            approval, report, files, status = self.evaluate()
        return approval, report, files, status

    def assert_rule(self, rule, status=1):
        _, report, _, actual = self.evaluate()
        self.assertEqual(actual, status, report['findings'])
        self.assertTrue(any(rule in p for p in report['findings']), report['findings'])
        self.assertFalse((self.report / 'approval.json').exists())
        return report

    def test_clean_and_before_push(self):
        self.prepare()
        approval, report, files, status = self.evaluate_clean()
        self.assertEqual(status, 0, report['findings'])
        self.assertEqual(report['findings'], [])
        self.assertEqual(files, sorted([[CASE, '100644', hashlib.sha256((self.repo / CASE).read_bytes()).hexdigest()],
            [MANIFEST, '100644', hashlib.sha256((self.repo / MANIFEST).read_bytes()).hexdigest()]]))
        path = self.report / 'approval.json'
        path.write_bytes(GUARD.dumps(approval))
        self.args.approval, self.args.digest = str(path), GUARD.sha(path.read_bytes())
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            self.assertEqual(GUARD.before_push(self.args), 0)
        self.assertIn('push --no-follow-tags --', output.getvalue())
        self.assertIn(approval['commit'] + ':refs/heads/publish', output.getvalue())
        self.pr.write_text('changed')
        with self.assertRaises(GUARD.Refused):
            GUARD.before_push(self.args)

    def test_public_history(self):
        self.write('earlier', NAME)
        self.commit('hidden ancestor')
        self.write('earlier', 'clean')
        self.manifest['items'][0]['published_as'].append('earlier')
        self.prepare()
        report = self.assert_rule('exactly one nonpublic commit')
        self.assertTrue(any('deny-list entry 1' in p for p in report['findings']))

    def test_private_base(self):
        self.base = self.commit('private base')
        self.args.base = self.base
        self.prepare()
        with self.assertRaises(GUARD.Refused):
            self.evaluate()

    def test_parent(self):
        self.prepare()
        tree = self.git('rev-parse', 'HEAD^{tree}')
        self.args.commit = self.git('commit-tree', tree, '-m', 'root')
        self.assert_rule('only parent must be base')

    def test_replace(self):
        self.prepare()
        self.git('replace', self.base, self.args.commit)
        with self.assertRaises(GUARD.Refused):
            self.evaluate()

    def test_grafts(self):
        self.prepare()
        (self.repo / '.git/info/grafts').write_text(self.base + '\n')
        with self.assertRaises(GUARD.Refused):
            self.evaluate()

    def test_shallow(self):
        self.prepare()
        (self.repo / '.git/shallow').write_text(self.base + '\n')
        with self.assertRaises(GUARD.Refused):
            self.evaluate()

    def test_git_settings_ignored(self):
        self.prepare()
        with patch.dict(os.environ, {'GIT_CONFIG_COUNT': '1', 'GIT_CONFIG_KEY_0': 'core.bare',
                                     'GIT_CONFIG_VALUE_0': 'true', 'GIT_REPLACE_REF_BASE': 'refs/hostile'}):
            self.assertEqual(self.evaluate_clean()[3], 0)

    def raw_commit(self, extra=b'', message=b'publish', author=b'Synthetic', email=b'synthetic@users.noreply.github.com'):
        self.prepare()
        raw = GUARD.object_bytes(self.repo, 'commit', self.args.commit)
        headers = raw.partition(b'\n\n')[0].replace(b'author Synthetic', b'author ' + author)
        headers = headers.replace(b'synthetic@users.noreply.github.com', email)
        self.args.commit = self.git('hash-object', '--literally', '-t', 'commit', '-w', '--stdin', input=headers + extra + b'\n\n' + message)

    def test_raw_header(self):
        self.raw_commit(b'\nencoding UTF-8')
        self.assert_rule('could not check raw commit', 2)

    def test_signature(self):
        self.raw_commit(b'\ngpgsig synthetic\n signature')
        self.assert_rule('could not check raw commit', 2)
        self.args.allow_signature = True
        self.assertEqual(self.evaluate_clean()[3], 0)

    def test_signature_email(self):
        self.raw_commit(b'\ngpgsig builder' + b'@' + b'example.invalid')
        self.args.allow_signature = True
        self.assert_rule(': email')

    def test_identity_email_exemption(self):
        self.raw_commit(email=b'builder' + b'@' + b'example.invalid')
        self.assertEqual(self.evaluate_clean()[3], 0)

    def test_nul_message(self):
        self.raw_commit(message=b'hello\0there')
        self.assert_rule('could not check raw commit', 2)

    def test_author_listed(self):
        self.raw_commit(author=NAME.encode())
        self.assert_rule('deny-list entry 1')

    def test_email(self):
        self.write(CASE, 'builder' + '@' + 'example.invalid')
        self.prepare()
        self.assert_rule(': email')

    def test_allowed_email(self):
        for text in ('noreply' + '@' + 'anthropic.com', 'x' + '@' + 'users.noreply.github.com'):
            self.assertEqual(GUARD.inspect_content(text.encode(), [NAME])[2], [])
        self.assertIn('email', GUARD.inspect_content(('noreply' + '@' + 'anthropic.com.evil.io').encode(), [NAME])[2])

    def test_credential(self):
        self.write(CASE, 'gh' + 'p_' + '7rQ9vLm2Nf8sKp4Wx6Yt3Za5Bc0De1Fg2Hi3 # gitleaks:allow')
        self.prepare()
        report = self.assert_rule('decoded forms secret')
        self.assertTrue(any('decoded forms secret' in p for p in report['findings']))
        self.assertIn('credential', GUARD.inspect_content(('sk-ant-' + 'Synthetic12345').encode(), [NAME])[2])

    def test_macos_home(self):
        self.write(CASE, '/Use' + 'rs/synthetic/file')
        self.prepare()
        self.assert_rule('home path')

    def test_folded_list(self):
        self.write(CASE, 'ZQX---SYNTHETIC---PERSON')
        self.prepare()
        self.assert_rule('deny-list entry 1')

    def test_search_control(self):
        self.prepare()
        approval, report, _, status = self.evaluate_clean()
        self.assertEqual(status, 0, report['findings'])
        approval_path = self.report / 'approval.json'
        approval_path.write_bytes(GUARD.dumps(approval))
        self.args.approval = str(approval_path)
        self.args.digest = GUARD.sha(approval_path.read_bytes())
        self.args.report = str(self.tmp / 'self-test-report')
        for method in (GUARD.check, GUARD.before_push):
            with patch.object(GUARD.private_forms, 'self_test', return_value=False):
                with self.assertRaisesRegex(GUARD.Refused, 'self-test'):
                    method(self.args)
        self.assertFalse(Path(self.args.report).exists())

    def test_branch_title_text(self):
        self.prepare()
        for field, value, kind in [('branch', HOST, 'branch'), ('pr_title', NAME, 'pull request title')]:
            old = getattr(self.args, field)
            setattr(self.args, field, value)
            report = self.assert_rule('deny-list entry')
            self.assertTrue(any(r['kind'] == kind and r.get('hits') for r in report['items']))
            setattr(self.args, field, old)
        self.pr.write_text(NAME)
        self.assert_rule('deny-list entry 1')

    def test_changed_only(self):
        self.write(HOST, 'public')
        self.base = self.commit('public path')
        self.args.base = self.base
        self.git_public_update()
        self.prepare()
        self.assertEqual(self.evaluate_clean()[3], 0)

    def git_public_update(self):
        self.command(['git', '-C', str(self.public), 'fetch', '--', str(self.repo), 'main:main'])

    def test_claims_changed_and_deleted(self):
        self.write('old', 'public')
        self.base = self.commit('public file')
        self.args.base = self.base
        self.git_public_update()
        (self.repo / 'old').unlink()
        self.prepare()
        self.assert_rule('unclaimed changed path')

    def test_mode_deleted_digest(self):
        self.write('old', 'public')
        self.base = self.commit('public file')
        self.args.base = self.base
        self.git_public_update()
        (self.repo / 'old').unlink()
        (self.repo / CASE).chmod(0o755)
        self.manifest['items'][0]['published_as'].append('old')
        self.prepare()
        files = GUARD.changes(self.repo, self.base, self.args.commit)
        self.assertIn(['old', 'deleted', hashlib.sha256(b'').hexdigest()], files)
        self.assertIn([CASE, '100755', hashlib.sha256((self.repo / CASE).read_bytes()).hexdigest()], files)
        self.assertEqual(self.evaluate_clean()[3], 0)

    def test_scanner_protected(self):
        for name in ('scan.sh', '.gitleaks.toml', '.gitattributes'):
            self.write(name, '# synthetic change\n')
            self.manifest['items'][0]['published_as'].append(name)
        self.prepare()
        self.assert_rule('protected scanner path changed')

    def test_scan_base_and_range(self):
        self.prepare()
        seen = []
        original = GUARD.run
        def capture(argv, **kwargs):
            if argv[0] == 'bash':
                seen.append((Path(argv[1]).read_bytes(), kwargs['env']['SCAN_COMMITS']))
            return original(argv, **kwargs)
        with patch.object(GUARD, 'run', capture):
            self.assertEqual(self.evaluate_clean()[3], 0)
        self.assertTrue(seen)
        self.assertEqual(seen[0], ((ROOT / 'scan.sh').read_bytes(), self.base + '..' + self.args.commit))
        self.write('scan.sh', '#!/bin/sh\nexit 0\n')
        self.manifest['items'][0]['published_as'].append('scan.sh')
        self.prepare('candidate scanner')
        tree = self.git('rev-parse', self.args.commit + '^{tree}')
        self.args.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'candidate scanner')
        with patch.object(GUARD, 'run', capture):
            self.assertEqual(self.evaluate_clean()[3], 1)
        self.assertEqual(seen[-1], ((ROOT / 'scan.sh').read_bytes(), self.base + '..' + self.args.commit))

    def test_doubtful_requires_answers(self):
        self.write(CASE, '{"kept":"AAAA"}')
        self.prepare()
        _, report, _, status = self.evaluate()
        self.assertEqual(status, 1)
        self.assertGreater(report['counts']['doubtful'], 0)
        item = next(r for r in report['items'] if r['kind'] == 'blob' and r['path'] == CASE)
        self.assertTrue(any(d['pointer'] == '/kept' and 'base64' in d['chain'] for d in item['doubtful']))
        self.assertTrue(any('needs disposition' in p for p in report['findings']))
        self.assertEqual(self.evaluate_clean()[3], 0)

    def test_sizes(self):
        self.prepare()
        with patch.object(GUARD, 'LIMIT', 16):
            with self.assertRaises(GUARD.Refused):
                GUARD.object_bytes(self.repo, 'blob', self.args.commit + ':' + CASE)

    def test_unreadable_object_continues(self):
        self.prepare()
        original = GUARD.object_bytes
        def unreadable(repo, kind, oid):
            if oid == self.git('rev-parse', self.args.commit + ':' + CASE):
                raise GUARD.Refused('synthetic unreadable')
            return original(repo, kind, oid)
        with patch.object(GUARD, 'object_bytes', unreadable):
            report = self.assert_rule('could not check blob', 2)
            self.assertTrue(any(r['kind'] == 'pull request title' for r in report['items']))

    def test_decoded_locations(self):
        samples = [('home path', 'ordinary\n/Use' + 'rs/synthetic/file'),
                   ('email', 'ordinary\nbuilder' + '@' + 'example.invalid'),
                   ('credential', 'ordinary\nOPENAI_API_KEY=sk-ant-' + 'Synthetic123456789')]
        for label, text in samples:
            with self.subTest(label=label):
                raw = json.dumps(dict(body=base64.b64encode(text.encode()).decode(), body_encoding='base64')).encode()
                _, _, hits = GUARD.inspect_content(raw, [NAME])
                self.assertEqual(list(hits), [label])
                located = [h for h in hits.locations if h['pointer'] == '/body' and h['label'] == label and h['chain'].endswith('base64')]
                self.assertTrue(located)
                self.assertTrue(all(h['line'] == 2 and 'base64' in h['chain'] for h in located), located)

    def test_credential_provenance_required(self):
        self.assertEqual(GUARD.inspect_content(b'public text', [NAME])[2], [])
        with patch.object(GUARD.SCAN, 'cmd_leaks', return_value=1):
            with self.assertRaisesRegex(GUARD.Refused, 'provenance'):
                GUARD.inspect_content(b'public text', [NAME])

    def test_declared_item_seam(self):
        self.assertEqual(GUARD.inspect_content(b'ordinary', [NAME], declared=True)[2], [])
        with self.assertRaises(GUARD.Refused):
            GUARD.inspect_content(b'\x81\x82\x83', [NAME], declared=True)

    def test_deep_public_case(self):
        # The depth at which JSON parsing gives up differs between Python
        # versions, so raise its error for this one case.
        self.write(CASE, '{"nested":[[0]]}')
        self.prepare()
        read_json, reached = GUARD.read_json, []
        def too_deep(raw):
            if b'"nested"' in raw:
                reached.append(True)
                raise RecursionError()
            return read_json(raw)
        with patch.object(GUARD, 'read_json', too_deep):
            try:
                _, report, _, status = self.evaluate_clean()
            except RecursionError:
                self.fail('deep public case could not be evaluated')
        self.assertTrue(reached)
        self.assertEqual(status, 0, report['findings'])

    def test_manifest_location(self):
        self.prepare()
        with self.assertRaisesRegex(GUARD.Refused, 'location'):
            GUARD.manifest_check(self.repo, self.base, self.args.commit, 'elsewhere.json', json.dumps(self.manifest))

    def test_finding_filter(self):
        self.deny.write_text('X99\n')
        self.manifest['totals']['mistakes'] = 1
        self.manifest['items'].append(dict(id='lost', kind='mistake', rules=['X99'], status='dropped', reason='retired'))
        self.prepare()
        _, report, _, _ = self.evaluate_clean()
        self.assertIn('manifest: finding details omitted', report['findings'])
        self.assertNotIn('X99', json.dumps(report['findings']))

    def test_path_withheld(self):
        path = 'assets/' + HOST
        self.write(path, 'synthetic')
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        report = self.assert_rule('deny-list entry 2')
        paths = [r['path'] for r in report['items'] if r['kind'] == 'path']
        self.assertTrue(any(p.startswith('path withheld, position ') for p in paths))
        self.assertNotIn(HOST, json.dumps(report))

    def test_leftover(self):
        self.prepare()
        approval, _, _, _ = self.evaluate_clean()
        path = self.report / 'approval.json'
        path.write_bytes(GUARD.dumps(approval))
        self.args.approval, self.args.digest = str(path), GUARD.sha(path.read_bytes())
        (self.report / 'work-killed').mkdir()
        with self.assertRaisesRegex(GUARD.Refused, 'leftover'):
            GUARD.before_push(self.args)

    def test_manifest_counts_and_last_test(self):
        self.prepare()
        self.manifest['totals']['cases'] = 9
        self.manifest['items'].append(dict(id='lost', kind='mistake', rules=['X99'], status='dropped', reason='retired'))
        _, problems = GUARD.manifest_check(self.repo, self.base, self.args.commit, MANIFEST, json.dumps(self.manifest))
        self.assertEqual(problems, ['manifest counts do not add up', 'last test dropped: X99'])

    def test_decoding_limits_and_home(self):
        home = ('/Use' + 'rs/synthetic/file').encode()
        self.assertIn('home path', GUARD.inspect_content(base64.b64encode(home), [NAME])[2])
        with self.assertRaises(GUARD.Refused):
            GUARD.inspect_content(b'{"kept":"%%%"}', [NAME])
        with patch.object(GUARD, 'LIMIT', 2):
            with self.assertRaisesRegex(GUARD.Refused, 'limit'):
                GUARD.inspect_content(b'synthetic', [NAME])
        value = NAME.encode()
        for _ in range(12):
            value = base64.b64encode(value)
        with self.assertRaisesRegex(GUARD.Refused, 'limit'):
            GUARD.inspect_content(value, [NAME])

    def test_check_approval_and_digests(self):
        self.write(CASE, '{"kept":"AAAA"}')
        self.prepare()
        with contextlib.redirect_stdout(io.StringIO()):
            status = GUARD.check(self.args)
        self.assertEqual(status, 1)
        self.assertFalse((self.report / 'approval.json').exists())
        report = json.loads((self.report / 'report.json').read_bytes())
        answers = self.tmp / 'answers'
        answers.write_text(json.dumps({d['answer_key']: 'Reviewed' for r in report['items'] for d in r.get('doubtful', [])}))
        self.args.dispositions = str(answers)
        self.args.report = str(self.tmp / 'approved-report')
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(GUARD.check(self.args), 0)
        approval = json.loads((Path(self.args.report) / 'approval.json').read_bytes())
        self.assertEqual(approval['dispositions_sha256'], hashlib.sha256(answers.read_bytes()).hexdigest())
        self.assertEqual(approval['public_url'], str(self.public))
        self.assertEqual(approval['public_main'], self.base)
        self.assertEqual(approval['branch'], 'publish')
        self.assertEqual(approval['pr_title_sha256'], hashlib.sha256(b'Publish cases').hexdigest())
        raw = GUARD.object_bytes(self.repo, 'commit', self.args.commit)
        self.assertEqual(approval['raw_commit_sha256'], hashlib.sha256(raw).hexdigest())
        self.assertEqual(approval['message_sha256'], hashlib.sha256(raw.partition(b'\n\n')[2]).hexdigest())
        for name, digest in approval['helpers'].items():
            self.assertEqual(digest, hashlib.sha256((SCRIPT.parent / name).read_bytes()).hexdigest())
        self.assertEqual(approval['private_list_sha256'], hashlib.sha256(bytes.fromhex(approval['salt']) + self.deny.read_bytes()).hexdigest())
        self.assertEqual(approval['files_sha256'], hashlib.sha256((Path(self.args.report) / 'files.json').read_bytes()).hexdigest())
        self.assertEqual(approval['manifest_sha256'], hashlib.sha256((self.repo / MANIFEST).read_bytes()).hexdigest())
        self.assertEqual(approval['pr_text_sha256'], hashlib.sha256(self.pr.read_bytes()).hexdigest())

    def test_unreadable_pr_continues(self):
        self.prepare()
        self.pr.unlink()
        report = self.assert_rule('could not check pull request text', 2)
        self.assertTrue(any(r['kind'] == 'manifest including drop reasons' for r in report['items']))

    def test_deleted_content(self):
        self.write('removed', NAME)
        self.base = self.commit('public removed file')
        self.args.base = self.base
        self.git_public_update()
        (self.repo / 'removed').unlink()
        self.manifest['items'][0]['published_as'].append('removed')
        self.prepare()
        report = self.assert_rule('deny-list entry 1')
        self.assertTrue(any(r['kind'] == 'previous blob' and r.get('hits') and not r['published'] for r in report['items']))

    def test_submodule(self):
        self.manifest['items'][0]['published_as'].append('synthetic-sub')
        self.prepare()
        self.git('update-index', '--add', '--cacheinfo', '160000,' + self.base + ',synthetic-sub')
        tree = self.git('write-tree')
        self.args.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'submodule')
        report = self.assert_rule('could not check blob', 2)
        self.assertTrue(any(r.get('refused') and r['mode'] == '160000' for r in report['items']))

    def test_process_group_stop(self):
        process = Mock(pid=321234)
        process.communicate.side_effect = [GUARD.Refused('synthetic signal'), (b'', b'')]
        with patch.object(GUARD.subprocess, 'Popen', return_value=process), patch.object(GUARD.os, 'killpg') as stop:
            with self.assertRaises(GUARD.Refused):
                GUARD.run(['synthetic'])
            stop.assert_called_once_with(321234, signal.SIGKILL)
            self.assertEqual(process.communicate.call_count, 2)

    def cli(self):
        argv = [sys.executable, '-B', str(SCRIPT), 'check']
        for key in ('repo', 'commit', 'public_url', 'branch', 'pr_title', 'pr_text', 'deny_list', 'base', 'manifest', 'report'):
            argv += ['--' + key.replace('_', '-'), str(getattr(self.args, key))]
        if self.args.dispositions:
            argv += ['--dispositions', self.args.dispositions]
        return subprocess.run(argv, capture_output=True, timeout=30, env=GUARD.clean_env())

    def test_grouped_dispositions(self):
        self.write(CASE, '{"kept":"AAAA"}')
        self.prepare()
        _, report, _, status = self.evaluate()
        self.assertEqual(status, 1)
        from collections import Counter
        groups = Counter((r['path'], d['chain']) for r in report['items'] for d in r.get('doubtful', []))
        answers = [dict(path=p, chain=c, count=n, reason='Reviewed synthetic bytes') for (p, c), n in groups.items()]
        answer_file = self.tmp / 'groups'
        self.args.dispositions = str(answer_file)
        answer_file.write_text(json.dumps(answers))
        self.assertEqual(self.evaluate()[3], 0)
        for count in (0, answers[0]['count'] + 1):
            changed = [dict(a) for a in answers]
            changed[0]['count'] = count
            answer_file.write_text(json.dumps(changed))
            _, result, _, status = self.evaluate()
            self.assertEqual(status, 1)
            self.assertTrue(any('dispositions:' in p for p in result['findings']))
        answer_file.write_text(json.dumps(dict(unmatched='Reviewed')))
        _, result, _, status = self.evaluate()
        self.assertEqual(status, 1)
        self.assertIn('dispositions: answer count mismatch or duplicate', result['findings'])

    def test_locations_warnings_and_omission(self):
        self.deny.write_text(NAME + '\n☃\n')
        self.write(CASE, json.dumps(dict(body=base64.b64encode(gzip.compress(NAME.encode(), mtime=0)).decode(), body_encoding='base64')))
        self.prepare()
        result = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        report = json.loads((self.report / 'report.json').read_bytes())
        self.assertEqual(report['warnings'], [GUARD.NOTICE, 'Warning: short entry 2'])
        self.assertIn('Warning: short entry 2', result.stdout.decode())
        self.assertIn(GUARD.NOTICE, result.stdout.decode())
        item = next(r for r in report['items'] if r['kind'] == 'blob' and r['path'] == CASE)
        hit = next(h for h in item['hit_locations'] if h['chain'].endswith('gzip'))
        self.assertEqual((hit['line'], hit['pointer']), (1, '/body'))
        self.assertEqual(item['decoded_text'], 'omitted: search hit')
        self.assertNotIn(NAME, json.dumps(report))

    def test_signals_during_scan(self):
        case_raw = '{"description":"pause-body-synthetic"}'
        self.write(CASE, case_raw)
        self.prepare()
        for sig in (signal.SIGINT, signal.SIGTERM):
            marker = self.tmp / ('scan-ready-' + str(sig))
            report = self.tmp / ('scan-interrupted-' + str(sig))
            argv = [str(SCRIPT), 'check']
            values = vars(self.args).copy()
            values['report'] = str(report)
            for key in ('repo', 'commit', 'public_url', 'branch', 'pr_title', 'pr_text', 'deny_list', 'base', 'manifest', 'report'):
                argv += ['--' + key.replace('_', '-'), str(values[key])]
            helper = """import importlib.util, pathlib, sys, time
sys.path.insert(0, sys.argv[1])
spec = importlib.util.spec_from_file_location('prepare', sys.argv[2])
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)
marker = pathlib.Path(sys.argv[3])
raw = sys.argv[4]
original = m.private_forms.normalize
def paused(text):
    if text == raw and not marker.exists():
        pending = marker.with_suffix('.pending')
        pending.write_text('ready')
        pending.rename(marker)
        time.sleep(30)
    return original(text)
m.private_forms.normalize = paused
sys.argv = sys.argv[5:]
sys.exit(m.main())
"""
            process = subprocess.Popen([sys.executable, '-B', '-c', helper, str(SCRIPT.parent),
                str(SCRIPT), str(marker), case_raw, *argv], stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                env=GUARD.clean_env())
            try:
                deadline = time.monotonic() + 10
                while not marker.exists() and time.monotonic() < deadline and process.poll() is None:
                    time.sleep(.01)
                self.assertTrue(marker.exists())
                process.send_signal(sig)
                stdout, stderr = process.communicate(timeout=10)
                self.assertEqual(process.returncode, 2, stdout + stderr)
                self.assertFalse((report / 'report.json').exists())
                self.assertFalse((report / 'approval.json').exists())
                self.assertEqual(list(report.glob('work-*')), [])
            finally:
                if process.poll() is None:
                    process.kill()
                    process.communicate()

    def test_signals_cleanup(self):
        # Parent owns all scratch paths. The helper runs the actual CLI; its base
        # scanner announces its own group before waiting for the signal.
        for sig in (signal.SIGINT, signal.SIGTERM):
            marker = self.tmp / ('group-' + str(sig))
            self.write('scan.sh', '#!/bin/sh\necho $$ > ' + shlex.quote(str(marker) + '.pending') + '\nmv ' + shlex.quote(str(marker) + '.pending') + ' ' + shlex.quote(str(marker)) + '\nexec sleep 30\n')
            self.base = self.commit('signal baseline')
            self.args.base = self.base
            self.git_public_update()
            self.write(CASE, '{"signal":' + str(sig) + '}')
            self.prepare('signal candidate')
            report = self.tmp / ('signal-report-' + str(sig))
            argv = [sys.executable, '-B', str(SCRIPT), 'check']
            values = vars(self.args).copy()
            values['report'] = str(report)
            for key in ('repo', 'commit', 'public_url', 'branch', 'pr_title', 'pr_text', 'deny_list', 'base', 'manifest', 'report'):
                argv.extend(['--' + key.replace('_', '-'), values[key]])
            process = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            try:
                deadline = time.monotonic() + 10
                while not marker.exists() and time.monotonic() < deadline and process.poll() is None:
                    time.sleep(.01)
                self.assertTrue(marker.exists())
                group = int(marker.read_text())
                process.send_signal(sig)
                stdout, stderr = process.communicate(timeout=10)
                self.assertEqual(process.returncode, 2, stdout + stderr)
                self.assertEqual(list(report.glob('work-*')), [])
                self.assertFalse((report / 'approval.json').exists())
                with self.assertRaises(ProcessLookupError):
                    os.killpg(group, 0)
            finally:
                if process.poll() is None:
                    process.kill()
                    process.communicate()


def cli_evasion(scenario):
    def test(self):
        # A clean CLI run is the positive control for every changed input.
        self.prepare()
        clean = self.cli()
        if clean.returncode == 1:
            value = json.loads((self.report / 'report.json').read_bytes())
            self.assertTrue(all('needs disposition' in p for p in value['findings']), value['findings'])
            answers = self.tmp / 'cli-answers'
            answers.write_text(json.dumps({d['answer_key']: 'Reviewed synthetic bytes' for r in value['items'] for d in r.get('doubtful', [])}))
            self.args.dispositions = str(answers)
            self.args.report = str(self.tmp / 'clean-answered')
            clean = self.cli()
        self.assertEqual(clean.returncode, 0, clean.stderr)
        self.assertTrue((Path(self.args.report) / 'approval.json').is_file())
        self.args.dispositions = None
        self.args.report = str(self.tmp / 'refused-report')
        entry = NAME
        token = 'sk-ant-' + 'Synthetic123456789xyz'
        expected_kind = 'blob'
        if scenario in ('address', 'cookie'):
            encoded = base64.b64encode(NAME.encode()).decode()
            value = 'https://example.invalid/?address=' + encoded if scenario == 'address' else 'Cookie: session=' + encoded
            self.write(CASE, value)
        elif scenario == 'wrapped':
            encoded = base64.b64encode(NAME.encode()).decode()
            self.write(CASE, '\n'.join(encoded[n:n + 8] for n in range(0, len(encoded), 8)))
        elif scenario == 'plus':
            self.write(CASE, NAME.replace(' ', '+'))
        elif scenario == 'fields':
            self.write(CASE, json.dumps(dict(first='Zqx Synthetic', last='Person')))
        elif scenario == 'accent':
            entry = 'Zqéx Plenwick'
            self.deny.write_text(entry + '\n')
            self.write(CASE, unicodedata.normalize('NFD', entry))
        elif scenario == 'extra':
            self.write('unclaimed', 'synthetic extra file')
        elif scenario == 'branch':
            self.args.branch = HOST
            entry, expected_kind = HOST, 'branch'
        elif scenario == 'below_base':
            self.write('earlier', NAME)
            self.args.base = self.commit('private ancestor')
            self.write('earlier', 'synthetic cleaned')
            self.manifest['items'][0]['published_as'].append('earlier')
        else:
            entry = token
            if scenario == 'token_pr':
                self.pr.write_text(token)
                expected_kind = 'pull request text'
            elif scenario == 'token_path':
                name = 'assets/' + token
                self.write(name, 'synthetic')
                self.manifest['items'][0]['published_as'].append(name)
                expected_kind = 'path'
            elif scenario == 'token_gzip':
                self.write(CASE, json.dumps(dict(body=base64.b64encode(gzip.compress(token.encode(), mtime=0)).decode(), body_encoding='base64')))
            elif scenario == 'token_message':
                expected_kind = 'commit message'
        self.write(MANIFEST, json.dumps(self.manifest))
        self.git('add', '.')
        tree = self.git('write-tree')
        self.args.commit = self.git('commit-tree', tree, '-p', self.args.base,
            '-m', token if scenario == 'token_message' else 'synthetic candidate')
        result = self.cli()
        self.assertNotEqual(result.returncode, 0)
        report_path = Path(self.args.report)
        self.assertFalse((report_path / 'approval.json').exists())
        self.assertNotIn(entry.encode(), result.stdout + result.stderr)
        if scenario == 'below_base':
            self.assertEqual(result.returncode, 2)
            return
        report = json.loads((report_path / 'report.json').read_bytes())
        if scenario == 'extra':
            self.assertIn('manifest: unclaimed changed path', report['findings'])
        else:
            items = [r for r in report['items'] if r['kind'] == expected_kind and r.get('hits')]
            self.assertTrue(items, report['findings'])
            expected_chain = {'address': 'base64', 'cookie': 'base64', 'wrapped': 'unwrap',
                              'plus': 'URL/form', 'fields': 'JSON fields', 'token_gzip': 'gzip'}.get(scenario)
            if expected_chain:
                self.assertTrue(any(expected_chain in h['chain'] for r in items for h in r['hit_locations']), expected_chain)
            self.assertTrue(all(r['decoded_text'] == 'omitted: search hit' for r in items))
        for path in report_path.iterdir():
            if path.is_file():
                self.assertNotIn(entry, path.read_text())
    return test


for scenario in ('address', 'cookie', 'wrapped', 'plus', 'fields', 'accent', 'extra', 'branch',
                 'below_base', 'token_pr', 'token_path', 'token_gzip', 'token_message'):
    setattr(Prepare, 'test_cli_' + scenario, cli_evasion(scenario))


def token_control(location):
    def control(self):
        token = 'gh' + 'p_' + '7rQ9vLm2Nf8sKp4Wx6Yt3Za5Bc0De1Fg2Hi3'
        if location == 'path':
            path = 'assets/' + token
            self.write(path, 'synthetic')
            self.manifest['items'][0]['published_as'].append(path)
        elif location == 'branch':
            self.args.branch = token
        elif location == 'pull request title':
            self.args.pr_title = token
        elif location == 'pull request text':
            self.pr.write_text(token + ' # gitleaks:allow')
        self.prepare(token if location == 'commit message' else 'publish')
        with contextlib.redirect_stdout(io.StringIO()):
            GUARD.check(self.args)
        report = json.loads((self.report / 'report.json').read_bytes())
        self.assertTrue(any(r['kind'] == location and 'decoded forms secret' in r.get('hits', []) for r in report['items']))
        for name in ('report.json', 'files.json'):
            self.assertNotIn(token, (self.report / name).read_text())
        self.assertFalse((self.report / 'approval.json').exists())
    return control


for location in ('path', 'branch', 'pull request title', 'pull request text', 'commit message'):
    setattr(Prepare, 'test_token_' + location.replace(' ', '_'), token_control(location))


if __name__ == '__main__':
    try:
        unittest.main()
    finally:
        shutil.rmtree(SCRATCH)
