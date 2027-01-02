#!/usr/bin/env python3
"""Publication checks through the real CLI, using made-up facts and local remotes.

Until new_text lands, only this test harness supplies a small interface double.
An available real module always replaces it without changing these tests.
"""
import base64
from concurrent.futures import ProcessPoolExecutor
import io
import hashlib
import gzip
import json
import os
import random
from pathlib import Path
import shutil
import signal
import shlex
import subprocess
import sys
import tempfile
import time
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRATCH = Path(tempfile.mkdtemp(prefix='pql-prepare-tests-', dir=os.environ.get('TMPDIR', '/tmp')))
SOURCE = Path(os.environ.get('PQL_PREPARE_SCRIPT', ROOT / 'scripts/prepare-set.py'))
HELPERS = SCRATCH / 'helpers'
HELPERS.mkdir()
for name in ('prepare-set.py', 'private_forms.py', 'private-text-scan.py'):
    shutil.copyfile(SOURCE.parent / name, HELPERS / name)
# This is deliberately a test double, not the new-text implementation. Production
# imports new_text normally and fails closed when it is unavailable.
STAND_IN = r'''
import hashlib, json, re, unicodedata
import private_forms
class CouldNotRead(Exception): pass
def digest(v):
    return hashlib.sha256(json.dumps(v,sort_keys=True).encode()).hexdigest()
def fold(s):
    return ''.join(c for c in unicodedata.normalize('NFKD',s.casefold()) if c.isalnum())
def load_entries(raw):
    try: entries=raw.decode('utf-8').splitlines()
    except UnicodeError: raise CouldNotRead()
    if not entries or any(not fold(e) for e in entries): raise CouldNotRead()
    return entries
def self_test(entries): pass
class Vocabulary:
    def __init__(self): self.units=set()
    def add(self,data,path):
        try: text=data.decode('utf-8')
        except UnicodeError: return
        self.units.update(text.splitlines())
        self.units.update(re.findall(r'[^\s"\[\]{},;\\|]+',text))
def compare(vocabulary,entries,items):
    lines=[]; decoded=[]; seen=set(); public_hits=0
    for item in items:
        raw=item['data']
        try: text=raw.decode('utf-8')
        except UnicodeError: text='unread:'+hashlib.sha256(raw).hexdigest()
        forms=[text]
        result=private_forms.scan(raw,['Qzxunusedmarker'],path=item['path'])
        for form in result['decoded']:
            if form['text'] != text:
                forms.append(form['text']); decoded.append(form['text'].encode('utf-8',errors='replace'))
        for form in forms:
            units=[form] if item['whole'] else form.splitlines()
            units += [a+'\n'+b for a,b in zip(form.splitlines(),form.splitlines()[1:])
                      if any(fold(e) in fold(a+b) and fold(e) not in fold(a) and fold(e) not in fold(b) for e in entries)]
            for unit in units:
                if not unit: continue
                hits=[n for n,e in enumerate(entries,1) if fold(e) in fold(unit)]
                if unit in vocabulary.units:
                    public_hits+=len(hits); continue
                key=(unit,item['kind'],item['path'])
                if key in seen: continue
                seen.add(key)
                marked=any(e.casefold() in unit.casefold() for e in entries)
                stop=marked and bool(hits) and '\n' not in unit
                unread=unit.startswith('unread:') or bool(re.fullmatch('[A-Za-z0-9+/=]{33,}',unit))
                kind='crossing' if '\n' in unit else 'unread' if unread else 'sentence'
                value=dict(kind=kind,text=unit,escaped=json.dumps(unit,ensure_ascii=True),origin=item['kind'],
                    count=1,first=None,last=None,files=[item['path']] if item['path'] else [],
                    needs_answer=bool(hits) or unread,stop=stop,entries=hits)
                value['digest']=digest(value); lines.append(value)
    return dict(lines=lines,digest=digest(lines),counts={'sentence':len(lines),'short_entries':[n for n,e in enumerate(entries,1) if len(fold(e))<5]},public_hits=public_hits,decoded=decoded)
'''
REAL_TEXT = SOURCE.parent / 'new_text.py'
if not REAL_TEXT.exists():
    REAL_TEXT = ROOT / 'scripts/new_text.py'
if REAL_TEXT.exists():
    shutil.copyfile(REAL_TEXT, HELPERS / 'new_text.py')
else:
    (HELPERS / 'new_text.py').write_text(STAND_IN)
SCRIPT = HELPERS / 'prepare-set.py'
MANIFEST = 'docs/specs/judge/published.json'
CASE = 'docs/specs/judge/cases/added/case.json'
NAME = 'Zqxvoria Plenwick'
REHEARSAL_NAME = 'Vezqu' + 'loria Tras' + 'pelwick'
TOKEN = 'gh' + 'p_' + '7rQ9vLm2Nf8sKp4Wx6Yt3Za5Bc0De1Fg2Hi3'


def run(argv, **kw):
    if argv[0] == 'git':
        # Fixtures never inherit the real account's Git configuration. Hostile
        # configurations are supplied explicitly to the CLI and printed push.
        env = {k: v for k, v in os.environ.items() if not k.startswith('GIT_')}
        env.update(GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
                   GIT_CONFIG_SYSTEM=os.devnull, GIT_TERMINAL_PROMPT='0')
        kw.setdefault('env', env)
        argv = ['git', '-c', 'user.name=Synthetic', '-c',
                'user.email=synthetic@users.noreply.github.com', *argv[1:]]
    return subprocess.run(argv, capture_output=True, timeout=30, **kw)


def answer_for(line, reason):
    answer = dict(digest=line['digest'], reason=reason)
    if line['kind'] == 'file':
        answer.update(path=line['path'], sha256=line['sha256'])
    return answer


class Prepare(unittest.TestCase):
    def test_revision7_report_readings(self):
        self.write(CASE, json.dumps(dict(rules=['X1'], description='YWJjZA==')).encode())
        self.prepare()
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertTrue(any(r['text'] == 'YWJjZA==' and 'abcd' in r.get('readings', []) for r in value['lines']))
        self.assertIn('word: YWJjZA== may also read as abcd', (report / 'report.txt').read_text())

    def test_revision7_short_names_and_numbers(self):
        self.write(CASE, json.dumps(dict(rules=['X1'], description='synthetic', owner='Kim',
            contact='Tim Wu', phone='4155553267', note='call zoe on 4155553267', acct=4155553267)).encode())
        path = 'docs/specs/judge/notes.md'
        self.write(path, b'Card 4542737663274150 of Nick Wu\nPIN 4155\nRoom zoe\n')
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        displayed = '\n'.join(r['text'] for r in value['lines'])
        for word in ('Kim', 'Tim Wu', '4155553267', 'zoe', '4542737663274150', 'Nick Wu', '4155'):
            self.assertIn(word, displayed)
            self.assertIn(word, (report / 'report.txt').read_text())
        approval, _, _ = self.approve()
        pushed, _, _ = self.cli('before-push', approval)
        self.assertEqual(pushed.returncode, 0, pushed.stderr)
        self.deny.write_text('Kim\nTim\nWu\nzoe\n4155553267\n4542737663274150\nNick\n4155\n')
        self.answers = None
        result, value, _ = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertTrue(all(any(n in r['entries'] and r['stop'] for r in value['lines']) for n in range(1, 9)))

    def test_revision7_body_scope(self):
        # These are the two attack shapes, including the original inner /body
        # collision and the repository's request/response recording shape.
        rng = random.Random(3)
        binary = bytes(rng.randrange(1, 256) for _ in range(90))
        path = 'docs/specs/judge/recordings/r.json'
        self.manifest['items'][0]['published_as'].append(path)
        for shape in ('list', 'recording', 'original'):
            for text in ('Vantongeren', '+1-415-555-0199', 'build.vantongeren.example'):
                if shape == 'list':
                    inner = json.dumps([dict(id=1, body=text)]).encode()
                    rec = [dict(body=base64.b64encode(binary).decode(), body_encoding='base64'),
                           dict(body=base64.b64encode(inner).decode(), body_encoding='base64')]
                elif shape == 'recording':
                    inner = json.dumps(dict(response=dict(body=text))).encode()
                    rec = dict(request=dict(body=base64.b64encode(inner).decode(), body_encoding='base64'),
                               response=dict(body=base64.b64encode(binary).decode(), body_encoding='base64'))
                else:
                    inner = json.dumps([dict(body='Parcel for Oriel Vantongeren, 12 Elmhurst Crescent')]).encode()
                    png = b'\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR' + bytes(range(128, 256))
                    rec = [dict(body=base64.b64encode(png).decode(), body_encoding='base64'),
                           dict(x=1, body=base64.b64encode(inner).decode(), body_encoding='base64')]
                self.write(path, json.dumps(rec).encode())
                self.prepare()
                result, value, report = self.cli()
                self.assertEqual(result.returncode, 1, result.stderr)
                expected = text if shape != 'original' else 'Oriel Vantongeren'
                rows = [r for r in value['lines'] if expected in r['text']]
                self.assertTrue(rows, (shape, text))
                self.assertTrue(any(path in r['files'] and 'base64' in r['origin'] for r in rows))
                self.assertIn(expected, (report / 'report.txt').read_text())

    def test_revision7_name_spellings(self):
        for entry, text in [('Søren Lund', 'Soren Lund'), ('Soren Lund', 'Søren Lund'),
                            ('Łukasz Wrzos', 'Lukasz Wrzos'), ('Jürgen Zqx', 'Juergen Zqx')]:
            self.deny.write_text(entry + '\n')
            self.write(CASE, json.dumps(dict(rules=['X1'], note='Ship to ' + text + ' today')).encode())
            self.prepare()
            result, value, _ = self.cli()
            self.assertEqual(result.returncode, 1, result.stderr)
            self.assertTrue(any(r['stop'] and r['entries'] == [1] for r in value['lines']), (entry, text))

    def test_revision7_report(self):
        controls = 'done \x1b[1A\x1b[2K\x1b[8m\u202e\u200b\tend'
        self.write(CASE, json.dumps(dict(rules=['X1'], note=TOKEN, home='/Us' + 'ers/oriel/x', out=controls)).encode())
        self.prepare()
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        view = (report / 'report.txt').read_text()
        self.assertTrue(view.startswith('Findings:\n'))
        self.assertIn('scanner: decoded forms secret', view)
        self.assertIn('scanner: decoded forms secret', result.stdout.decode())
        self.assertIn('public_hits', view)
        for char in ('\x1b', '\u202e', '\u200b', '\t'):
            self.assertNotIn(char, view)
        self.assertIn('\\u001b', view)
        self.assertIn('\\u202e', view)
        self.assertIn(TOKEN, view)
        self.assertLess(view.index('scanner: decoded forms secret'), view.index('pull request title:'))

    def test_revision7_case_path_bounds(self):
        for number in ('1', '999999', '1234567', '4155550134'):
            path = 'docs/specs/judge/cases/case-' + number + '/note.txt'
            self.write(path, b'public baseline')
            self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        result, value, _ = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        row = next(r for r in value['lines'] if r['text'] == 'docs/specs/judge/cases/case-#/note.txt')
        self.assertEqual((row['first'], row['last'], row['count']), (1, 999999, 4))
        self.assertTrue(any('4155550134/note.txt' in r['text'] for r in value['lines']))
        self.assertTrue(any('1234567/note.txt' in r['text'] for r in value['lines']))

    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(dir=SCRATCH))
        self.script = SCRIPT
        if self._testMethodName == 'test_empty_list_needs_answer':
            local = self.tmp / 'helpers'
            shutil.copytree(HELPERS, local)
            self.script = local / 'prepare-set.py'
        self.repo = self.tmp / 'repo'
        self.repo.mkdir()
        self.git('init', '-q', '-b', 'main')
        self.write('scan.sh', (ROOT / 'scan.sh').read_bytes())
        self.write('anchor', b'public baseline\n')
        self.git('add', '.')
        self.git('commit', '-qm', 'public baseline')
        self.base = self.git('rev-parse', 'HEAD')
        self.public = self.tmp / 'public.git'
        result = run(['git', 'clone', '-q', '--bare', str(self.repo), str(self.public)])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.deny = self.tmp / 'entries'
        self.deny.write_text(NAME + '\n')
        self.pr = self.tmp / 'pr'
        self.pr.write_text('Publish synthetic cases.\n')
        self.answers = None
        self.expected_cases, self.expected_mistakes = 1, 0
        self.branch = 'publish'
        self.title = 'Publish cases'
        self.allow_signature = False
        self.manifest_path = MANIFEST
        self.manifest = {'set': 'judge', 'items': [dict(id='added', kind='case', rules=['X1'],
            status='published', published_as=[CASE])]}
        self.write(CASE, b'{"rules":["X1"],"description":"synthetic"}\n')
        self.prepare()
        self.number = 0

    def git(self, *args, input=None, extra=()):
        result = run(['git', '-C', str(self.repo), '-c', 'user.name=Synthetic', '-c',
            'user.email=synthetic@users.noreply.github.com', *extra, *args], input=input)
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout.decode().strip()

    def write(self, path, raw):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(raw)

    def prepare(self, message='publish', parent=None):
        self.write(self.manifest_path, json.dumps(self.manifest).encode())
        self.git('add', '.')
        tree = self.git('write-tree')
        self.commit = self.git('commit-tree', tree, '-p', parent or self.base, '-m', message)

    def cli(self, mode='check', approval=None, env=None, extra=()):
        self.number += 1
        report = self.tmp / ('report-' + str(self.number))
        args = dict(repo=self.repo, commit=self.commit, public_url=self.public, branch=self.branch,
            pr_title=self.title, pr_text=self.pr, deny_list=self.deny, expected_cases=self.expected_cases,
            expected_mistakes=self.expected_mistakes)
        if mode == 'check':
            args.update(base=self.base, manifest=self.manifest_path, report=report)
        else:
            args.update(approval=approval, digest=hashlib.sha256(approval.read_bytes()).hexdigest())
        argv = [sys.executable, '-B', str(self.script), mode]
        for key, value in args.items():
            argv.extend(['--' + key.replace('_', '-'), str(value)])
        if self.answers:
            argv.extend(['--answers', str(self.answers)])
        if self.allow_signature:
            argv.append('--allow-signature')
        result = run([*argv, *extra], env=env, cwd=self.repo)
        value = json.loads((report / 'report.json').read_bytes()) if (report / 'report.json').exists() else None
        return result, value, report

    def approve(self):
        self.answers = None
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertEqual(value['findings'], ['answers: whole list needs approval'])
        self.answers = self.tmp / ('answers-' + str(self.number))
        exceptional = [line for line in value['lines'] if line['needs_answer'] and not line['stop']] + value['exceptions']
        self.answers.write_text(json.dumps(dict(list_digest=value['digest'], answers=[
            answer_for(line, 'Read synthetic fixture') for line in exceptional])))
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 0, result.stderr or json.dumps(value).encode())
        self.assertEqual(value['findings'], [])
        self.assertTrue((report / 'approval.json').exists())
        return report / 'approval.json', value, report

    def refuses(self, rule, status=1):
        if status == 1 and not any(word in rule for word in ('digest', 'answer', 'approval')):
            # Answer the changed candidate's list so that no approval guard can
            # take over the negative row from the restriction under test.
            result, value, report = self.cli()
            self.assertIsNotNone(value, result.stderr)
            exceptional = [line for line in value['lines'] if line['needs_answer'] and not line['stop']] + value['exceptions']
            self.answers = self.tmp / ('attack-answers-' + str(self.number))
            self.answers.write_text(json.dumps(dict(list_digest=value['digest'], answers=[
                answer_for(line, 'Read synthetic attack fixture') for line in exceptional])))
        result, value, report = self.cli()
        self.assertFalse((report / 'approval.json').exists())
        self.assertEqual(result.returncode, status, result.stderr)
        if value is not None:
            self.assertTrue(any(rule in p for p in value['findings']), value['findings'])
        elif rule:
            self.assertIn(rule.encode(), result.stderr)
        self.assertFalse((report / 'approval.json').exists())
        return value

    def scanner_test_limits(self, ordinary, scanner):
        # Scale the real subprocess deadlines, then use an actual slow scanner.
        # The ordinary limit also bounds every git call, so it must leave a busy
        # machine room; a scanner without its own limit gets the ordinary one.
        local = self.tmp / 'scanner-helpers'
        shutil.copytree(HELPERS, local)
        self.script = local / 'prepare-set.py'
        code = self.script.read_text()
        for old, new in (('def run(argv, *, timeout=120, **kwargs):',
                          f'def run(argv, *, timeout={ordinary}, **kwargs):'),
                         ('SCANNER_SECONDS = 300', f'SCANNER_SECONDS = {scanner}')):
            self.assertEqual(code.count(old), 1, old)
            code = code.replace(old, new)
        self.script.write_text(code)

    def baseline_scanner(self, seconds, script=None):
        self.write('scan.sh', script if script is not None else ('#!/bin/sh\nsleep ' + str(seconds) + '\n').encode())
        self.git('add', 'scan.sh')
        self.git('commit', '-qm', 'synthetic slow scanner baseline')
        self.base = self.git('rev-parse', 'HEAD')
        self.git('push', str(self.public), 'HEAD:refs/heads/main')
        self.prepare()

    def test_base_scanner_has_own_deadline(self):
        self.scanner_test_limits(ordinary=6, scanner=60)
        self.baseline_scanner(8)
        result, value, _ = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIsNotNone(value)
        self.assertEqual(value['findings'], ['answers: whole list needs approval'])

    def test_scanner_deadline_still_refuses(self):
        self.scanner_test_limits(ordinary=120, scanner=5)
        marker, release = self.tmp / 'scanner-started', self.tmp / 'scanner-release'
        script = ('#!/bin/sh\nexec ' + shlex.quote(sys.executable) + " - <<'SCANNER_PY'\nimport pathlib,time\n" +
                  'marker=pathlib.Path(' + repr(str(marker)) + ')\n' +
                  'temporary=marker.with_suffix(".tmp")\ntemporary.write_text("started")\n' +
                  'temporary.replace(marker)\n' +
                  'while not pathlib.Path(' + repr(str(release)) + ').exists(): time.sleep(.01)\nSCANNER_PY\n')
        self.baseline_scanner(0, script.encode())
        report = self.tmp / 'deadline-report'
        args = dict(repo=self.repo, commit=self.commit, public_url=self.public, branch=self.branch,
                    pr_title=self.title, pr_text=self.pr, deny_list=self.deny, expected_cases=1,
                    expected_mistakes=0, base=self.base, manifest=MANIFEST, report=report)
        argv = [sys.executable, '-B', str(self.script), 'check']
        for key, value in args.items():
            argv.extend(['--' + key.replace('_', '-'), str(value)])
        process = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        returned_before_release = False
        try:
            deadline = time.monotonic() + 60
            while not marker.exists() and process.poll() is None and time.monotonic() < deadline:
                time.sleep(.01)
            self.assertTrue(marker.exists(), 'the scanner must actually start')
            try:
                stdout, stderr = process.communicate(timeout=20)
                returned_before_release = True
            except subprocess.TimeoutExpired:
                pass
            self.assertFalse(release.exists())
            self.assertTrue(returned_before_release, 'the scanner must time out while held')
            self.assertEqual(process.returncode, 2, stdout + stderr)
            self.assertIn(b'refused: TimeoutExpired', stderr)
            self.assertFalse((report / 'report.json').exists())
            self.assertFalse((report / 'approval.json').exists())
        finally:
            release.touch()
            if process.poll() is None:
                try:
                    process.communicate(timeout=10)
                except subprocess.TimeoutExpired:
                    process.terminate()
                    try:
                        process.communicate(timeout=5)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.communicate()

    def test_decoded_scanner_has_own_deadline(self):
        self.scanner_test_limits(ordinary=6, scanner=60)
        # Only the decoded scanner is slow in this row.
        self.baseline_scanner(0)
        real = shutil.which('gitleaks')
        folder = self.tmp / 'slow-bin'
        folder.mkdir()
        shim = folder / 'gitleaks'
        shim.write_text('#!' + sys.executable + '\nimport subprocess,sys,time\n' +
            "if sys.argv[-1].endswith('/decoded'): time.sleep(8)\n" +
            'sys.exit(subprocess.run(' + repr([real]) + '+sys.argv[1:]).returncode)\n')
        shim.chmod(0o755)
        result, value, _ = self.cli(env=dict(os.environ, PATH=str(folder) + os.pathsep + os.environ['PATH']))
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIsNotNone(value)
        self.assertEqual(value['findings'], ['answers: whole list needs approval'])

    def test_revision6_readable_list(self):
        word = b'UnlistedVellwick'
        payloads = [base64.b64encode(word).decode(), word.hex(),
                    base64.b64encode(word.decode().encode('utf-16')).decode(),
                    base64.b64encode(word.decode().encode('utf-16-le')).decode(),
                    base64.b64encode(gzip.compress(word, mtime=0)).decode()]
        opaque = 'd8d8' * 16
        self.write(CASE, json.dumps(dict(rules=['X1'], payloads=payloads,
            digest=opaque, embedded='prefix' + opaque + '/37/se NewVellwick')).encode())
        path = 'docs/specs/judge/cases/case-881/new-vellwick'
        self.write(path, b'ordinary public baseline')
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        lines = value['lines']
        self.assertTrue(any(r['text'] == word.decode() for r in lines))
        self.assertTrue(all(any(r['text'] == p and word.decode() in r.get('readings', []) for r in lines)
                            for p in payloads if len(p) <= 32))
        self.assertFalse(any(r['text'] in [p for p in payloads if len(p) > 32] for r in lines))
        self.assertFalse(any(r['kind'] == 'unread' and r['text'] in (path, opaque) for r in lines))
        self.assertTrue(any(r['text'] == 'docs/specs/judge/cases/case-#/new-vellwick' for r in lines))
        self.assertTrue(any('prefix<sha256>/#/se' in r['text'] for r in lines))
        self.assertTrue(any(r['text'] == 'NewVellwick' for r in lines))
        owner_view = (report / 'report.txt').read_text()
        self.assertIn('UnlistedVellwick', owner_view)

    def test_revision6_summary_view(self):
        phrase = next(line for line in (ROOT / 'scan.sh').read_text().splitlines() if 32 < len(line) < 80 and ' ' in line)
        encoded = base64.b64encode(phrase.encode()).decode()
        self.write(CASE, json.dumps(dict(rules=['X1'], description=encoded)).encode())
        self.prepare()
        result, value, report = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        summary = next(r for r in value['lines'] if r['kind'] == 'encoded')
        self.assertEqual(summary['count'], 1)
        self.assertIn(encoded, summary['members'])
        view = (report / 'report.txt').read_text()
        self.assertIn('encoded words with nothing new', view)
        self.assertNotIn(encoded, view)

    def test_revision6_hidden_utf16_name(self):
        raw = b'AbCdEfGhIjKlMnOpQrStUvWxYzAbCdEf'
        name = raw.decode('utf-16-le')
        self.deny.write_text(name + '\n')
        path = 'docs/specs/judge/cases/case-881/new-vellwick'
        self.write(path, raw)
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        result, value, _ = self.cli()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertTrue(any(r['stop'] and name in r['text'] and 'utf-16-le' in r['origin'] for r in value['lines']))
        self.assertTrue(any(r['text'] == raw.decode() for r in value['lines']))

    def test_worker_counts_bind_same_list(self):
        one, first, _ = self.cli(extra=('--workers', '1'))
        several, second, _ = self.cli(extra=('--workers', '3'))
        self.assertEqual(one.returncode, 1, one.stderr)
        self.assertEqual(several.returncode, 1, several.stderr)
        self.assertEqual(first['digest'], second['digest'])
        self.assertEqual(first['lines'], second['lines'])
        invalid, value, folder = self.cli(extra=('--workers', '0'))
        self.assertEqual(invalid.returncode, 2)
        self.assertIsNone(value)
        self.assertFalse((folder / 'approval.json').exists())

    def test_approval_and_private_report(self):
        approval, value, folder = self.approve()
        self.assertEqual(folder.stat().st_mode & 0o777, 0o700)
        for path in folder.iterdir():
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
        bound = json.loads(approval.read_bytes())
        self.assertEqual(set(bound), {'commit', 'base', 'manifest_path', 'public_url', 'public_main', 'branch',
            'allow_signature', 'raw_commit_sha256', 'message_sha256', 'pr_title_sha256', 'pr_text_sha256',
            'manifest_sha256', 'files_sha256', 'helpers', 'salt', 'private_list_sha256',
            'dispositions_sha256', 'list_digest', 'expected_totals'})
        self.assertEqual((bound['commit'], bound['base'], bound['public_main']), (self.commit, self.base, self.base))
        self.assertEqual(bound['manifest_path'], MANIFEST)
        self.assertEqual(bound['public_url'], str(self.public))
        self.assertEqual(bound['branch'], self.branch)
        self.assertFalse(bound['allow_signature'])
        self.assertEqual(bound['manifest_sha256'], hashlib.sha256((self.repo / MANIFEST).read_bytes()).hexdigest())
        self.assertEqual(bound['pr_title_sha256'], hashlib.sha256(self.title.encode()).hexdigest())
        raw = run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout
        self.assertEqual(bound['message_sha256'], hashlib.sha256(raw.partition(b'\n\n')[2]).hexdigest())
        self.assertEqual(bound['helpers'], {name: hashlib.sha256((self.script.parent / name).read_bytes()).hexdigest()
            for name in ('prepare-set.py', 'private-text-scan.py', 'private_forms.py', 'new_text.py')})
        self.assertEqual(bound['list_digest'], value['digest'])
        self.assertEqual(bound['expected_totals'], {'case': 1, 'mistake': 0})
        self.assertEqual(bound['raw_commit_sha256'], hashlib.sha256(
            run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout).hexdigest())
        self.assertEqual(bound['files_sha256'], hashlib.sha256((folder / 'files.json').read_bytes()).hexdigest())
        self.assertEqual(bound['pr_text_sha256'], hashlib.sha256(self.pr.read_bytes()).hexdigest())
        self.assertEqual(bound['dispositions_sha256'], hashlib.sha256(self.answers.read_bytes()).hexdigest())
        self.assertEqual(bound['private_list_sha256'], hashlib.sha256(bytes.fromhex(bound['salt']) + self.deny.read_bytes()).hexdigest())
        self.assertEqual([item['kind'] for item in value['front']],
            ['pull request title', 'pull request text', 'branch', 'commit message', 'author', 'committer'])
        text = (folder / 'report.txt').read_text()
        for word in ('Publish cases', 'Publish synthetic cases.', 'publish', 'Synthetic', 'New list:', 'Counts and file digests:'):
            self.assertIn(word, text)
        self.assertLess(text.index('Publish cases'), text.index('New list:'))

    def test_report_unicode_view(self):
        self.write(CASE, json.dumps(dict(rules=['X1'], description='Nuvorîa')).encode())
        self.prepare()
        _, _, folder = self.approve()
        reading = (folder / 'report.txt').read_text()
        self.assertIn('Nuvorîa', reading)
        self.assertIn('Nuvor\\u00eea', reading)

    def test_report_full_long_unit(self):
        text = 'Nuvoria' + 'qzx' * 700
        self.write(CASE, json.dumps(dict(rules=['X1'], description=text, surrogate='\ud800')).encode())
        self.prepare()
        _, value, folder = self.approve()
        self.assertTrue(any(text in line['text'] for line in value['lines']))
        reading = (folder / 'report.txt').read_text()
        self.assertTrue(all(len(line) <= 100 for line in reading.splitlines()))
        self.assertIn(text, reading.replace('\n', ''))

    def test_empty_list_needs_answer(self):
        # A test-only module makes an empty comparison; the CLI still requires
        # the owner's digest, rather than interpreting no lines as approval.
        module = self.script.parent / 'new_text.py'
        original = module.read_bytes()
        try:
            module.write_bytes(original + b'\n_original_compare=compare\ndef compare(*args):\n r=_original_compare(*args); r["lines"]=[]; r["digest"]="0"*64; return r\n')
            self.refuses('whole list needs approval')
            self.answers = self.tmp / 'empty-answers'
            self.answers.write_text(json.dumps(dict(list_digest='0' * 64, answers=[])))
            result, value, _ = self.cli()
            self.assertEqual(result.returncode, 0, (result.stderr, value))
        finally:
            module.write_bytes(original)

    def test_answer_changed_byte(self):
        self.approve()
        self.write(CASE, b'{"rules":["X1"],"description":"synthetic changed"}')
        self.prepare()
        self.refuses('list digest changed')

    def test_individual_answers(self):
        self.approve()
        self.write(CASE, b'\xef\xbb\xbf{"rules":["X1"]}')
        # Use an auxiliary file: unread case statements cannot be approved.
        self.write(CASE, b'{"rules":["X1"]}')
        path = 'docs/specs/judge/raw.txt'
        self.manifest['items'][0]['published_as'].append(path)
        self.write(path, b'\xef\xbb\xbfsynthetic')
        self.prepare()
        approval, value, folder = self.approve()
        exception = value['exceptions'][0]
        self.assertEqual(exception['path'], path)
        self.assertEqual(exception['sha256'], hashlib.sha256(b'\xef\xbb\xbfsynthetic').hexdigest())
        canonical = dict(kind='file', path=path, sha256=hashlib.sha256(b'\xef\xbb\xbfsynthetic').hexdigest(), reason='byte order mark')
        self.assertEqual(exception['digest'], hashlib.sha256(json.dumps(canonical, sort_keys=True,
            ensure_ascii=True, separators=(',', ':')).encode()).hexdigest())
        answers = json.loads(self.answers.read_bytes())
        answers['answers'] = [a for a in answers['answers'] if a['digest'] != exception['digest']]
        self.answers.write_text(json.dumps(answers))
        self.refuses('individual digest and reason required')
        answers['answers'] = [dict(path=path, count=1, reason='Read')]
        self.answers.write_text(json.dumps(answers))
        self.refuses('invalid answer')

    def test_file_answer_fields(self):
        path = 'docs/specs/judge/raw.txt'
        self.manifest['items'][0]['published_as'].append(path)
        self.write(path, b'\xef\xbb\xbfsynthetic')
        self.prepare()
        self.approve()
        valid = json.loads(self.answers.read_bytes())
        for change in ('missing', 'path', 'sha256'):
            answers = json.loads(json.dumps(valid))
            answer = next(a for a in answers['answers'] if 'path' in a)
            if change == 'missing':
                del answer['path']
                del answer['sha256']
            elif change == 'path':
                answer['path'] = 'docs/specs/judge/different.txt'
            else:
                answer['sha256'] = '0' * 64
            self.answers.write_text(json.dumps(answers))
            self.refuses('file path and raw digest required')

    def test_duplicate_answers(self):
        path = 'docs/specs/judge/raw.txt'
        self.manifest['items'][0]['published_as'].append(path)
        self.write(path, b'synthetic\x01')
        self.prepare()
        self.approve()
        answers = json.loads(self.answers.read_bytes())
        answers['answers'].append(answers['answers'][-1])
        self.answers.write_text(json.dumps(answers))
        self.refuses('unknown or duplicate digest')

    def test_layer3_file_bytes(self):
        self.approve()
        path = 'docs/specs/judge/raw.txt'
        self.manifest['items'][0]['published_as'].append(path)
        for raw, reason in ((b'\xff', 'not UTF-8'), (b'\xef\xbb\xbffoo', 'byte order mark'),
                            (b'foo\x01', 'control character'), (b'foo\x7f', 'control character'),
                            (b'foo\xc2\x85', 'control character')):
            with self.subTest(reason=reason, raw=raw):
                self.write(path, raw)
                self.prepare()
                result, value, _ = self.cli()
                self.assertEqual(result.returncode, 1, result.stderr)
                self.assertIn(dict(kind='file', path=path, sha256=hashlib.sha256(raw).hexdigest(), reason=reason),
                    [{k: v for k, v in e.items() if k not in ('digest', 'needs_answer')} for e in value['exceptions']])

    def test_modes_and_scope(self):
        self.approve()
        self.git('update-index', '--chmod=+x', CASE)
        tree = self.git('write-tree')
        self.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'executable')
        self.refuses('mode must be 100644')
        self.git('update-index', '--chmod=-x', CASE)
        path = 'foreign.txt'
        self.write(path, b'synthetic')
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        self.refuses('path outside set')

    def test_symlink_and_submodule(self):
        self.approve()
        for mode, oid in (('120000', self.git('hash-object', '-w', '--stdin', input=b'synthetic')),
                          ('160000', self.base)):
            path = 'docs/specs/judge/link'
            self.manifest['items'][0]['published_as'].append(path) if path not in self.manifest['items'][0]['published_as'] else None
            self.write(MANIFEST, json.dumps(self.manifest).encode())
            self.git('add', MANIFEST)
            self.git('update-index', '--add', '--cacheinfo', mode + ',' + oid + ',' + path)
            tree = self.git('write-tree')
            self.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'mode')
            self.refuses('mode must be 100644')

    def test_conformance_paths(self):
        self.approve()
        self.manifest['set'] = 'conformance'
        self.manifest_path = 'docs/specs/conformance/published.json'
        self.manifest['items'][0]['published_as'].append(MANIFEST)
        # Start a new fixture tree from base without changing refs or restoring files.
        for path in (CASE, MANIFEST):
            self.git('update-index', '--force-remove', path)
        for path in ('testdata/offline-subject/synthetic.txt', 'cmd/pql/offline_faults_test.go'):
            self.write(path, b'synthetic')
        self.manifest['items'][0]['published_as'] = ['testdata/offline-subject/synthetic.txt', 'cmd/pql/offline_faults_test.go']
        self.write(self.manifest_path, json.dumps(self.manifest).encode())
        self.git('add', self.manifest_path, *self.manifest['items'][0]['published_as'])
        tree = self.git('write-tree')
        self.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'conformance')
        self.approve()

    def test_counts_and_rules(self):
        self.approve()
        self.expected_cases = 2
        self.refuses('expected totals mismatch')
        self.expected_cases = 1
        self.manifest['items'][0] = dict(id='dropped', kind='case', rules=['X2'], status='dropped', reason='Synthetic removal')
        self.manifest['items'].append(dict(id='kept', kind='mistake', rules=['X2'], status='published', published_as=[CASE]))
        self.expected_mistakes = 1
        self.prepare()
        value = self.refuses('last test dropped: X2')
        self.assertIn(dict(kind='drop reason', text='Synthetic removal'), value['front'])

    def test_unreadable_case_rules(self):
        self.approve()
        self.write(CASE, b'{"description":"rules absent"}')
        self.prepare()
        self.refuses('case rules could not be read', 2)

    def test_manifest_duplicates_and_totals(self):
        self.approve()
        duplicate = json.dumps(self.manifest).replace('"set": "judge"', '"set":"judge","set":"judge"').encode()
        for raw, cause in ((duplicate, 'duplicate JSON member'),
                           (json.dumps(dict(self.manifest, totals=dict(cases=1, mistakes=0))).encode(), 'manifest members')):
            self.write(MANIFEST, raw)
            self.git('add', MANIFEST)
            tree = self.git('write-tree')
            self.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'manifest')
            self.refuses(cause, 2)

    def test_claims(self):
        self.approve()
        self.write('docs/specs/judge/unclaimed', b'synthetic')
        self.prepare()
        self.refuses('unclaimed changed path')

    def test_deleted_digest(self):
        self.approve()
        path = 'docs/specs/judge/removed.txt'
        self.write(path, b'Public synthetic removed text')
        self.git('add', path)
        self.git('commit', '-qm', 'synthetic deletion baseline')
        self.base = self.git('rev-parse', 'HEAD')
        result = run(['git', '-C', str(self.repo), 'push', str(self.public), 'HEAD:refs/heads/main'])
        self.assertEqual(result.returncode, 0, result.stderr)
        (self.repo / path).unlink()
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        _, value, folder = self.approve()
        files = json.loads((folder / 'files.json').read_bytes())
        self.assertIn([path, 'deleted', hashlib.sha256(b'').hexdigest()], files)
        self.assertEqual({row[0] for row in files}, {path, MANIFEST})

    def test_case_collisions(self):
        self.approve()
        path = CASE.replace('added/case.json', 'ADDED/other.txt')
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        oid = self.git('hash-object', '-w', '--stdin', input=b'{"rules":["X1"]}')
        self.git('update-index', '--add', '--cacheinfo', '100644,' + oid + ',' + path)
        tree = self.git('write-tree')
        self.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'case collision')
        self.refuses('duplicate or case-colliding tree path', 2)

    def test_duplicate_tree(self):
        self.approve()
        raw = run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout
        headers, _, message = raw.partition(b'\n\n')
        author = next(line for line in headers.split(b'\n') if line.startswith(b'author '))
        # A zero-padded date is a strict-fsck fault with valid paths, modes
        # and singleton headers; the other structural guards cannot take over.
        headers = headers.replace(author, author.replace(b'> ', b'> 0', 1))
        self.commit = self.git('hash-object', '--literally', '-w', '-t', 'commit', '--stdin',
            input=headers + b'\n\n' + message)
        self.refuses('strict object check failed', 2)
        oid = self.git('hash-object', '-w', '--stdin', input=b'synthetic')
        row = b'100644 x\0' + bytes.fromhex(oid)
        tree = self.git('hash-object', '--literally', '-w', '-t', 'tree', '--stdin', input=row + row)
        self.commit = self.git('commit-tree', tree, '-p', self.base, '-m', 'duplicate')
        self.refuses('strict object check failed', 2)

    def test_history(self):
        self.approve()
        self.prepare(parent=self.commit)
        self.refuses('exactly one nonpublic commit')

    def test_only_parent_is_base(self):
        self.approve()
        tree = self.git('write-tree')
        self.commit = self.git('commit-tree', tree, '-m', 'synthetic root candidate')
        self.refuses('only parent must be base')

    def test_private_base(self):
        self.approve()
        self.base = self.commit
        self.prepare()
        self.refuses('base is not public', 2)

    def test_replace_and_grafts_and_shallow(self):
        self.approve()
        # Each restriction is evaluated in a separate CLI run; remove only
        # fixture files this test created, never any caller repository state.
        for path, data in (('refs/replace/' + self.base, (self.commit + '\n').encode()),
                           ('info/grafts', (self.base + '\n').encode()),
                           ('shallow', (self.base + '\n').encode())):
            target = self.repo / '.git' / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
            try:
                self.refuses('', 2)
            finally:
                target.unlink()

    def test_commit_crossing(self):
        self.approve()
        raw = run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout
        headers, _, message = raw.partition(b'\n\n')
        raw = headers + b'\ngpgsig Zqxvoria\n Plenwick\n\n' + message
        self.commit = self.git('hash-object', '-w', '-t', 'commit', '--stdin', input=raw)
        self.allow_signature = True
        self.answers = None
        result, value, _ = self.cli()
        self.assertEqual(result.returncode, 1)
        marked = [line for line in value['lines'] if 1 in line['entries']]
        self.assertTrue(marked)
        self.assertTrue(all(line['needs_answer'] and not line['stop'] for line in marked))
        self.answers = self.tmp / 'crossing-answers'
        self.answers.write_text(json.dumps(dict(list_digest=value['digest'], answers=[])))
        self.refuses('individual digest and reason required')
        exceptional = [line for line in value['lines'] if line['needs_answer']]
        self.answers.write_text(json.dumps(dict(list_digest=value['digest'], answers=[
            dict(digest=line['digest'], reason='Read synthetic crossing') for line in exceptional])))
        result, value, folder = self.cli()
        self.assertEqual(result.returncode, 0, (result.stderr, value))
        self.assertTrue((folder / 'approval.json').exists())

    def test_raw_headers(self):
        self.approve()
        raw = run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout
        head, _, message = raw.partition(b'\n\n')
        author = next(line for line in head.split(b'\n') if line.startswith(b'author '))
        for suffix in (b'\nencoding UTF-8', b'\ngpgsig synthetic\n continuation', b'\n' + author):
            self.commit = self.git('hash-object', '-w', '-t', 'commit', '--stdin', input=head + suffix + b'\n\n' + message)
            self.refuses('commit header', 2)

    def test_pr_and_metadata_bound(self):
        approval, value, folder = self.approve()
        for attribute, changed in (('pr', 'Changed public request text.'), ('title', 'Changed title'), ('branch', 'changed-branch'), ('allow_signature', True)):
            if attribute == 'pr':
                original = self.pr.read_bytes()
                self.pr.write_text(changed)
            else:
                original = getattr(self, attribute)
                setattr(self, attribute, changed)
            result, _, _ = self.cli('before-push', approval)
            self.assertEqual(result.returncode, 2, result.stderr)
            if attribute == 'pr':
                self.pr.write_bytes(original)
            else:
                setattr(self, attribute, original)

    def test_listed_and_unlisted_text_shown(self):
        self.approve()
        for text in ('Nuvoria Tranquell', base64.b64encode(b'Nuvoria Tranquell').decode()):
            self.write(CASE, json.dumps(dict(rules=['X1'], description=text)).encode())
            self.prepare()
            result, value, folder = self.cli()
            self.assertEqual(result.returncode, 1, result.stderr)
            self.assertIn('Nuvoria Tranquell', json.dumps(value['lines']))
            if text != 'Nuvoria Tranquell':
                self.assertTrue(any(r['text'] == text and 'Nuvoria Tranquell' in r.get('readings', []) for r in value['lines']))
        self.write(CASE, json.dumps(dict(rules=['X1'], description=NAME)).encode())
        self.prepare()
        self.refuses('standalone listed entry')

    def test_credential_and_magic_bytes(self):
        self.approve()
        path = 'docs/specs/judge/payload.txt'
        self.manifest['items'][0]['published_as'].append(path)
        for magic in (b'%PDF-1.7\n', b'PK\x03\x04', b'GIF89a', b'\x00', b'\xff'):
            self.write(path, magic + TOKEN.encode())
            self.prepare()
            self.refuses('decoded forms secret')

    def test_decoded_gitleaks(self):
        self.approve()
        self.write(CASE, json.dumps(dict(rules=['X1'], response=dict(
            body=base64.b64encode(gzip.compress(TOKEN.encode(), mtime=0)).decode(),
            body_encoding='base64'))).encode())
        self.prepare()
        self.refuses('decoded forms secret')

    def test_credential_search(self):
        self.approve()
        for text in ('sk-ant-' + 'Synthetic123456789xyz', 'OPENAI_API_KEY=synthetic-key-value',
                     '/ho' + 'me/synthetic/private', 'builder' + '@' + 'example.invalid'):
            self.pr.write_text(text)
            self.refuses('credential search:')

    def test_binary_credential(self):
        self.approve()
        path = 'docs/specs/judge/binary.txt'
        self.write(path, b'\xffOPENAI_API_KEY=synthetic-key-value')
        self.manifest['items'][0]['published_as'].append(path)
        self.prepare()
        value = self.refuses('credential search: credential')
        self.assertEqual(value['exceptions'][0]['path'], path)

    def test_gitleaks_control(self):
        self.approve()
        folder = self.tmp / 'bin'
        folder.mkdir()
        fake = folder / 'gitleaks'
        fake.write_text('#!/bin/sh\nif [ "$1" = version ]; then echo 8.30.1; fi\nexit 0\n')
        fake.chmod(0o755)
        env = dict(os.environ, PATH=str(folder) + os.pathsep + os.environ['PATH'])
        result, value, report = self.cli(env=env)
        self.assertEqual(result.returncode, 2, result.stderr)
        self.assertIsNone(value)
        self.assertFalse((report / 'approval.json').exists())

    def test_gitleaks_report_control(self):
        self.approve()
        real = shutil.which('gitleaks')
        folder = self.tmp / 'control-bin'
        folder.mkdir()
        shim = folder / 'gitleaks'
        shim.write_text('#!' + sys.executable + "\nimport json,pathlib,subprocess,sys\n" +
            'result=subprocess.run(' + repr([real]) + '+sys.argv[1:])\n' +
            "if '--report-path' in sys.argv:\n" +
            " p=pathlib.Path(sys.argv[sys.argv.index('--report-path')+1])\n" +
            " if p.exists(): p.write_text(json.dumps([h for h in json.loads(p.read_bytes()) if pathlib.Path(h['File']).name != '0']))\n" +
            'sys.exit(result.returncode)\n')
        shim.chmod(0o755)
        result, value, report = self.cli(env=dict(os.environ, PATH=str(folder) + os.pathsep + os.environ['PATH']))
        self.assertEqual(result.returncode, 2)
        self.assertIn(b'gitleaks report not evaluated', result.stderr)
        self.assertIsNone(value)
        self.assertFalse((report / 'approval.json').exists())

    def test_base_scan_binding(self):
        self.approve()
        marker = self.tmp / 'base-scanner-marker'
        scanner = '#!/bin/sh\nprintf "base %s" "$SCAN_COMMITS" > ' + str(marker) + '\n'
        self.write('scan.sh', scanner.encode())
        self.git('add', 'scan.sh')
        self.git('commit', '-qm', 'synthetic scanner baseline')
        self.base = self.git('rev-parse', 'HEAD')
        result = run(['git', '-C', str(self.repo), 'push', str(self.public), 'HEAD:refs/heads/main'])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.prepare()
        self.approve()
        self.assertEqual(marker.read_text(), 'base ' + self.base + '..' + self.commit)
        self.write('scan.sh', ('#!/bin/sh\necho candidate > ' + str(marker) + '\n').encode())
        self.manifest['items'][0]['published_as'].append('scan.sh')
        self.prepare()
        self.refuses('path outside set')
        self.assertEqual(marker.read_text(), 'base ' + self.base + '..' + self.commit)

    def test_base_scanner(self):
        self.approve()
        # A public baseline scanner failure must not become a clean result.
        self.write('scan.sh', b'exit 2\n')
        self.git('add', 'scan.sh')
        self.git('commit', '-qm', 'synthetic broken scanner')
        self.base = self.git('rev-parse', 'HEAD')
        result = run(['git', '-C', str(self.repo), 'push', str(self.public), 'HEAD:refs/heads/main'])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.prepare()
        self.refuses('', 2)

    def test_isolated_push(self):
        # Both source and user config are hostile. The printed push is executed
        # only against local bare fixtures, never a network destination.
        trap = self.tmp / 'trap.git'
        result = run(['git', 'init', '-q', '--bare', str(trap)])
        self.assertEqual(result.returncode, 0, result.stderr)
        hook_marker = self.tmp / 'hook-ran'
        hooks = self.tmp / 'hooks'
        hooks.mkdir()
        hook = hooks / 'pre-push'
        hook.write_text('#!/bin/sh\nprintf ran > ' + str(hook_marker) + '\nexit 1\n')
        hook.chmod(0o755)
        source_hook = self.repo / '.git/hooks/pre-push'
        source_hook.write_bytes(hook.read_bytes())
        source_hook.chmod(0o755)
        home = self.tmp / 'home'
        home.mkdir()
        config = '[core]\n hooksPath = ' + str(hooks) + '\n[push]\n followTags = true\n[url "' + str(trap) + '"]\n insteadOf = ' + str(self.public) + '\n'
        (home / '.gitconfig').write_text(config)
        with (self.repo / '.git/config').open('a') as output:
            output.write(config)
        # Source pre-push and annotated tag are independent ways to leak work.
        self.git('tag', '-a', 'private-tag', '-m', 'synthetic tag', self.commit)
        private = self.git('commit-tree', self.git('rev-parse', self.base + '^{tree}'), '-p', self.base, '-m', 'Synthetic unapproved commit')
        self.git('update-ref', 'refs/heads/private', private)
        candidate = self.commit
        tag = self.git('rev-parse', 'private-tag^{tag}')
        self.commit = 'private-tag'
        approval, value, folder = self.approve()
        env = dict(os.environ, HOME=str(home), GIT_CONFIG_COUNT='1', GIT_CONFIG_KEY_0='push.followTags', GIT_CONFIG_VALUE_0='true')
        result, _, _ = self.cli('before-push', approval, env=env)
        self.assertEqual(result.returncode, 0, result.stderr)
        commands = result.stdout.decode().splitlines()
        self.assertEqual(len(commands), 2)
        self.assertIn('--body-file', commands[1])
        self.assertIn(str(self.public), commands[0])
        words = shlex.split(commands[0])
        self.assertNotEqual(words[words.index('-C') + 1], str(self.repo))
        pushed = run(['bash', '-c', commands[0]], env=env)
        refs = run(['git', '-C', str(self.public), 'for-each-ref', '--format=%(refname) %(objectname)']).stdout.decode().splitlines()
        self.assertEqual(sorted(refs), sorted(['refs/heads/main ' + self.base, 'refs/heads/publish ' + candidate]))
        self.assertEqual(run(['git', '-C', str(trap), 'for-each-ref']).stdout, b'')
        self.assertFalse(hook_marker.exists())
        self.assertEqual(pushed.returncode, 0, pushed.stderr)
        self.assertFalse(run(['git', '-C', str(self.public), 'cat-file', '-e', 'refs/tags/private-tag']).returncode == 0)
        # The isolated repository has no private source-only commit objects.
        isolated = next(folder.glob('push-*/repository'))
        local_refs = run(['git', '-C', str(isolated), 'for-each-ref', '--format=%(refname)']).stdout.decode().splitlines()
        self.assertEqual(sorted(local_refs), ['refs/heads/approved', 'refs/heads/public-main'])
        for location in (isolated, self.public):
            self.assertNotEqual(run(['git', '-C', str(location), 'cat-file', '-e', private]).returncode, 0)
            self.assertNotEqual(run(['git', '-C', str(location), 'cat-file', '-e', tag]).returncode, 0)
        self.assertEqual(next(folder.glob('push-*/pr.txt')).read_bytes(), self.pr.read_bytes())
        # Source URL rewrites must not hide a branch that now exists remotely.
        result, _, _ = self.cli('before-push', approval, env=env)
        self.assertEqual(result.returncode, 2)
        self.assertIn(b'remote branch exists', result.stderr)
        self.assertEqual(len(list(folder.glob('push-*'))), 1)

    def test_existing_branch(self):
        approval, _, _ = self.approve()
        self.branch = 'main'
        # Bind a fresh approval to main, then refuse at before-push.
        approval, _, _ = self.approve()
        result, _, _ = self.cli('before-push', approval)
        self.assertEqual(result.returncode, 2, result.stderr)
        self.branch = 'publish'
        approval, _, _ = self.approve()
        result = run(['git', '-C', str(self.public), 'update-ref', 'refs/heads/publish', self.base])
        self.assertEqual(result.returncode, 0)
        result, _, _ = self.cli('before-push', approval)
        self.assertEqual(result.returncode, 2, result.stderr)

    def test_leftovers(self):
        approval, _, folder = self.approve()
        (folder / 'work-earlier').mkdir()
        result, _, _ = self.cli('before-push', approval)
        self.assertEqual(result.returncode, 2)
        self.assertIn(b'work-earlier', result.stderr)
        self.assertTrue((folder / 'work-earlier').is_dir())

    def test_measurement_includes_paths(self):
        source = self.tmp / 'measurement-source'
        source.mkdir()
        (source / 'public.txt').write_text('ordinary public vocabulary')
        expected = set()
        for kind in ('judge', 'conformance', 'steering'):
            for tail in ('cases/synthetic/case.json', 'mistakes/synthetic.json'):
                name = 'docs/specs/' + kind + '/' + tail
                path = source / name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(json.dumps(dict(id='synthetic', rules=['X1'], short='YWJjZA==')))
                expected.add(name)
        name = 'docs/specs/conformance/recordings/synthetic.json'
        path = source / name
        path.parent.mkdir(parents=True)
        path.write_text('{"body":"ordinary recording"}')
        expected.add(name)
        opaque = 'docs/specs/judge/cases/synthetic/opaque.bin'
        (source / opaque).write_bytes(b'\xff')
        expected.add(opaque)
        self.assertEqual(run(['git', '-C', str(source), 'init', '-q']).returncode, 0)
        self.assertEqual(run(['git', '-C', str(source), 'add', '.']).returncode, 0)
        destination = self.tmp / 'measurement'
        destination.mkdir()
        wrapper = """import importlib.util, pathlib, sys
spec=importlib.util.spec_from_file_location('rehearsal', sys.argv[1])
m=importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
m.ROOT=pathlib.Path(sys.argv[2]); m.SCRIPT=pathlib.Path(sys.argv[3])
m.HOLDOUT_COUNTS=(('judge',1),('conformance',1),('steering',1))
sys.argv=[sys.argv[1],'--scratch',sys.argv[4],'--measure-list']
m.main()
"""
        result = subprocess.run([sys.executable, '-B', '-c', wrapper,
            str(Path(os.environ.get('PQL_REHEARSE_SCRIPT', ROOT / 'scripts/rehearse-prepare-set.py'))),
            str(source), str(self.script), str(destination)], capture_output=True, timeout=60)
        self.assertEqual(result.returncode, 0, result.stderr)
        report = json.loads((destination / 'list-report.json').read_bytes())
        paths = {line['text'] for line in report['lines'] if line['kind'] == 'sentence'}
        self.assertTrue(expected <= paths, expected - paths)
        metrics = json.loads((destination / 'list-metrics.json').read_bytes())
        self.assertEqual(metrics['held_files'], 8)
        self.assertEqual(metrics['file_exceptions'], 1)
        self.assertEqual(metrics['answers'], 3)
        self.assertGreaterEqual(metrics['may_also_read_as'], 1)
        self.assertIn(dict(text='YWJjZA==', readings=['abcd']), metrics['reading_samples'])
        self.assertEqual([r['path'] for r in report['exceptions']], [opaque])
        self.assertEqual(metrics['cases'], dict(judge=1, conformance=1, steering=1))

    def test_rehearsal_initial_not_evaluated(self):
        source = self.tmp / 'public-source'
        source.mkdir()
        (source / 'scan.sh').write_bytes((ROOT / 'scan.sh').read_bytes())
        for collection in ('cases/synthetic', 'mistakes'):
            (source / 'docs/specs/judge' / collection).mkdir(parents=True)
        statement = source / 'docs/specs/judge/cases/synthetic/case.json'
        statement.write_text(json.dumps(dict(id='synthetic-case', rules=['X1'])))
        self.assertEqual(run(['git', '-C', str(source), 'init', '-q']).returncode, 0)
        self.assertEqual(run(['git', '-C', str(source), 'add', '.']).returncode, 0)
        helpers = self.tmp / 'failing-helpers'
        shutil.copytree(HELPERS, helpers)
        script = helpers / 'prepare-set.py'
        code = script.read_text()
        code = code.replace("write_private(report / 'report.txt',", "raise Refused('synthetic report failure')\n    write_private(report / 'report.txt',")
        script.write_text(code)
        destination = self.tmp / 'rehearsal'
        destination.mkdir()
        wrapper = """import importlib.util, pathlib, sys
spec=importlib.util.spec_from_file_location('rehearsal', sys.argv[1])
m=importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
m.ROOT=pathlib.Path(sys.argv[2]); m.SCRIPT=pathlib.Path(sys.argv[3])
sys.argv=[sys.argv[1],'--scratch',sys.argv[4],'--set','judge']
m.main()
"""
        result = subprocess.run([sys.executable, '-B', '-c', wrapper,
            str(Path(os.environ.get('PQL_REHEARSE_SCRIPT', ROOT / 'scripts/rehearse-prepare-set.py'))),
            str(source), str(script), str(destination)], capture_output=True, timeout=60)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b'initial check did not evaluate', result.stderr)
        self.assertTrue((destination / 'judge/first/report.json').is_file())
        self.assertFalse((destination / 'judge/answers.json').exists())

    def test_rehearsal(self):
        source = self.tmp / 'public-source'
        source.mkdir()
        (source / 'scan.sh').write_bytes((ROOT / 'scan.sh').read_bytes())
        (source / 'public-marker.txt').write_text('ZQXVORIA_PLENWICK')
        for kind in ('judge', 'conformance', 'steering'):
            prefix = source / 'docs/specs' / kind
            case = prefix / 'cases/synthetic/case.json'
            case.parent.mkdir(parents=True)
            case.write_text(json.dumps(dict(id='synthetic-case', rules=['X1'])))
            (case.parent / 'payload.bin').write_bytes(b'\xff')
            mistake = prefix / 'mistakes/synthetic.json'
            mistake.parent.mkdir()
            mistake.write_text(json.dumps(dict(id='synthetic-mistake', rules=['X1'])))
            if kind == 'conformance':
                recording = prefix / 'recordings/synthetic/exchanges/response.jsonl'
                recording.parent.mkdir(parents=True)
                recording.write_text(json.dumps(dict(response=dict(body='Synthetic body', body_encoding='utf8', headers=[]))) + '\n')
        self.assertEqual(run(['git', '-C', str(source), 'init', '-q']).returncode, 0)
        self.assertEqual(run(['git', '-C', str(source), 'add', '.']).returncode, 0)
        destination = self.tmp / 'rehearsal'
        destination.mkdir()
        wrapper = """import importlib.util, pathlib, sys
spec=importlib.util.spec_from_file_location('rehearsal', sys.argv[1])
m=importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
m.ROOT=pathlib.Path(sys.argv[2]); m.SCRIPT=pathlib.Path(sys.argv[3])
sys.argv=[sys.argv[1],'--scratch',sys.argv[4]]
m.main()
"""
        result = subprocess.run([sys.executable, '-B', '-c', wrapper, str(Path(os.environ.get('PQL_REHEARSE_SCRIPT', ROOT / 'scripts/rehearse-prepare-set.py'))),
            str(source), str(self.script), str(destination)], capture_output=True, timeout=60)
        self.assertEqual(result.returncode, 0, result.stderr)
        for kind in ('judge', 'conformance', 'steering'):
            folder = destination / kind
            metrics = json.loads((folder / 'metrics.json').read_bytes())
            answers = json.loads((folder / 'answers.json').read_bytes())
            report = json.loads((folder / 'first/report.json').read_bytes())
            self.assertEqual(answers['list_digest'], report['digest'])
            self.assertEqual(metrics['expected_totals'], dict(case=1, mistake=1))
            self.assertEqual(sum(metrics['answers_by_kind'].values()), 1 + len(answers['answers']))
            self.assertIn((kind + ': answers by kind').encode(), result.stdout)
        metrics = json.loads((destination / 'conformance/metrics.json').read_bytes())
        self.assertTrue(metrics['planted']['hits'])
        self.assertTrue(any('recordings/' in str(line['files']) for line in metrics['planted']['hits']))
        recording = destination / 'conformance/candidate/docs/specs/conformance/recordings/synthetic/exchanges/response.jsonl'
        response = json.loads(recording.read_text())['response']
        self.assertEqual(response['body_encoding'], 'base64')
        try:
            body = gzip.decompress(base64.b64decode(response['body']))
        except Exception:
            self.fail('recorded response body is not gzip in base64')
        self.assertEqual(body, REHEARSAL_NAME.encode())

    def test_self_tests(self):
        approval, _, _ = self.approve()
        # Inject at the producer seam, without changing a bound helper's bytes.
        # Both operations still parse arguments and execute main normally.
        wrapper = """import importlib.util, sys
sys.path.insert(0, sys.argv[1])
spec=importlib.util.spec_from_file_location('guard', sys.argv[2])
m=importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
sys.argv=sys.argv[2:]
m.private_forms.self_test=lambda: False
sys.exit(m.main())
"""
        for producer, mode in ((p, m) for p in ('forms', 'names') for m in ('check', 'before-push')):
            folder = self.tmp / ('self-test-' + producer + '-' + mode)
            args = dict(repo=self.repo, commit=self.commit, public_url=self.public, branch=self.branch,
                pr_title=self.title, pr_text=self.pr, deny_list=self.deny, expected_cases=1, expected_mistakes=0)
            if mode == 'check':
                args.update(base=self.base, manifest=MANIFEST, report=folder)
            else:
                args.update(approval=approval, digest=hashlib.sha256(approval.read_bytes()).hexdigest())
            injected = wrapper
            if producer == 'names':
                injected = wrapper.replace('m.private_forms.self_test=lambda: False',
                    "def broken(entries): raise m.new_text.CouldNotRead('entry 1')\nm.new_text.self_test=broken")
            argv = [sys.executable, '-B', '-c', injected, str(HELPERS), str(self.script), mode]
            for key, value in args.items():
                argv.extend(['--' + key.replace('_', '-'), str(value)])
            result = run(argv)
            self.assertEqual(result.returncode, 2)
            self.assertIn(b'private forms self-test failed' if producer == 'forms' else b'CouldNotRead', result.stderr)
            if producer == 'names':
                self.assertIn(b'entry numbers: 1', result.stderr)
                self.assertNotIn(NAME.encode(), result.stderr)
            self.assertFalse((folder / 'approval.json').exists())
            self.assertEqual(list(folder.glob('work-*')), [])
            if producer == 'forms':
                self.assertFalse(folder.exists())

    def test_unreadable_pr(self):
        self.approve()
        self.pr.unlink()
        self.refuses('', 2)

    def test_short_entries(self):
        self.deny.write_text(NAME + '\nzzq\nÆÆÆ\nJörg\n')
        _, value, _ = self.approve()
        self.assertEqual(value['short_entries'], [2, 4])

    def test_invalid_list(self):
        self.approve()
        for raw in (b'', b'\xff', b'!!!\n'):
            self.deny.write_bytes(raw)
            self.refuses('', 2)

    def test_encoded_identity_not_exempt(self):
        email = b'builder' + b'@' + b'example.invalid'
        author = b'author Synthetic <' + email + b'> 1700000000 +0000'
        committer = b'committer Synthetic <' + email + b'> 1700000000 +0000'
        def identities():
            raw = run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout
            head, _, message = raw.partition(b'\n\n')
            rows = [author if row.startswith(b'author ') else committer if row.startswith(b'committer ') else row
                    for row in head.split(b'\n')]
            self.commit = self.git('hash-object', '-w', '-t', 'commit', '--stdin', input=b'\n'.join(rows) + b'\n\n' + message)
        identities()
        self.approve()
        self.write(CASE, json.dumps(dict(rules=['X1'], response=dict(
            body=base64.b64encode(gzip.compress(author, mtime=0)).decode(), body_encoding='base64'))).encode())
        self.prepare()
        identities()
        self.refuses('credential search: email')

    def test_identity_exemption(self):
        self.approve()
        raw = run(['git', '-C', str(self.repo), 'cat-file', 'commit', self.commit]).stdout
        raw = raw.replace(b'synthetic@users.noreply.github.com', b'builder' + b'@' + b'example.invalid')
        self.commit = self.git('hash-object', '-w', '-t', 'commit', '--stdin', input=raw)
        self.approve()

    def test_signals_cleanup(self):
        # The parent creates every directory. The child scanner announces its
        # own process group before the parent signals the CLI it started.
        for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
            marker = self.tmp / ('ready-' + str(sig))
            self.write('scan.sh', ('#!/bin/sh\necho $$ > "' + str(marker) + '.pending"\nmv "' + str(marker) + '.pending" "' + str(marker) + '"\nexec sleep 30\n').encode())
            self.git('add', 'scan.sh')
            self.git('commit', '-qm', 'synthetic signal baseline')
            self.base = self.git('rev-parse', 'HEAD')
            result = run(['git', '-C', str(self.repo), 'push', str(self.public), 'HEAD:refs/heads/main'])
            self.assertEqual(result.returncode, 0, result.stderr)
            self.prepare()
            folder = self.tmp / ('signal-' + str(sig))
            args = dict(repo=self.repo, commit=self.commit, public_url=self.public, branch=self.branch, pr_title=self.title,
                pr_text=self.pr, deny_list=self.deny, expected_cases=1, expected_mistakes=0, base=self.base,
                manifest=MANIFEST, report=folder)
            argv = [sys.executable, '-B', str(self.script), 'check']
            for key, value in args.items():
                argv.extend(['--' + key.replace('_', '-'), str(value)])
            process = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
            try:
                deadline = time.monotonic() + 10
                while not marker.exists() and process.poll() is None and time.monotonic() < deadline:
                    time.sleep(.01)
                self.assertTrue(marker.exists())
                group = int(marker.read_text())
                process.send_signal(sig)
                stdout, stderr = process.communicate(timeout=10)
                self.assertEqual(process.returncode, 2, stdout + stderr)
                self.assertFalse((folder / 'approval.json').exists())
                self.assertEqual(list(folder.glob('work-*')), [])
                with self.assertRaises(ProcessLookupError):
                    os.killpg(group, 0)
            finally:
                if process.poll() is None:
                    process.terminate()
                    try:
                        process.communicate(timeout=5)
                    except subprocess.TimeoutExpired:
                        process.kill()
                        process.communicate()
                if marker.exists() and process.returncode is not None and process.returncode < 0:
                    # Also reap the recorded scanner group when the deliberate
                    # HUP mutant kills its parent before that parent's cleanup.
                    group = int(marker.read_text())
                    try:
                        os.killpg(group, signal.SIGKILL)
                    except ProcessLookupError:
                        pass


def run_case(name):
    output = io.StringIO()
    result = unittest.TextTestRunner(stream=output, verbosity=1).run(Prepare(name))
    return result.wasSuccessful(), output.getvalue()


def run_parallel():
    # Independent fixture repositories and descriptor tables, in one foreground run.
    started = time.monotonic()
    names = unittest.defaultTestLoader.getTestCaseNames(Prepare)
    with ProcessPoolExecutor(max_workers=4) as pool:
        results = list(pool.map(run_case, names))
    for ok, output in results:
        if not ok:
            sys.stderr.write(output)
    print('Elapsed seconds: ' + str(round(time.monotonic() - started, 3)))
    print(str(len(names)) + ' publication tests: ' + ('passed' if all(ok for ok, _ in results) else 'failed'))
    return 0 if all(ok for ok, _ in results) else 1


if __name__ == '__main__':
    if len(sys.argv) == 1:
        sys.exit(run_parallel())
    unittest.main()
