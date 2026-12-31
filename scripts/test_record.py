#!/usr/bin/env python3
"""Independent recorder witnesses; every negative row starts with a clean run."""
import base64
import copy
import contextlib
import io
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import Mock, patch

ROOT = Path(__file__).resolve().parents[1]
R = runpy.run_path(str(ROOT / 'scripts/record.py'))
C = runpy.run_path(str(ROOT / 'scripts/check-recordings.py'))


def key(home='seed', words=None):
    return dict(home=home, words=words or [], offline_args=[], env=[], runbook=None, step=None, computation=None)


class RecorderTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='record-test-')
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.seed = self.root / 'seed'
        self.seed.mkdir()
        for name in ('changed', 'removed', 'renamed'):
            (self.seed / name).write_text('before')
        self.program = self.root / 'program'
        self.output = self.root / 'recordings/example.json'
        self.plan = {'keys': [{'key': key(), 'budget_seconds': 3}]}
        self.write('pass')

    def write(self, body):
        self.program.write_text('#!' + sys.executable + '\n' + body + '\n')
        self.program.chmod(0o700)

    def record(self):
        return R['record']('example', self.plan, self.seed, self.output, self.program)

    def document(self):
        return json.loads(self.output.read_text())

    def test_could_not_start_and_shell_reserved_exit_codes(self):
        self.program.write_bytes(b'not an executable format')
        self.assertEqual(self.record(), 0)
        run = self.document()['invocations'][0]['run']
        self.assertEqual(run['end'], {'kind': 'could_not_start'})
        self.assertEqual(run['stdout'], R['stream'](b'', 0))
        self.assertEqual(run['stderr'], R['stream'](b'', 0))
        self.assertEqual(run['home_changes'], [])
        self.assertEqual(C['check'](self.output), [])
        for mutate in (
                lambda r: r['stdout'].update(bytes=1, kept='eA==', head='x', sha256=R['digest'](b'x')),
                lambda r: r['home_changes'].append(dict(path='new', kind='file', change='created', sha256=R['digest'](b'x'))),
                lambda r: r.update(printed_value={'value': None}),
                lambda r: r['leak_scan']['leaks'].append({'place':'stdout','encoding':'plain'})):
            changed = self.document()
            mutate(changed['invocations'][0]['run'])
            self.assertTrue(C['check_behaviour2'](changed))
            if changed['invocations'][0]['run']['leak_scan']['leaks']:
                self.assertIn('unstarted program has a result', C['check_behaviour2'](changed))
        for code in (126, 127):
            with self.subTest(code=code):
                self.write('raise SystemExit(' + str(code) + ')')
                home = self.root / ('exit-' + str(code))
                home.mkdir()
                end, streams, counts = R['execute']([str(self.program)], home, {}, None, 3)
                self.assertEqual(end, {'kind': 'exit', 'code': code})
                self.assertEqual(streams, [b'', b''])
                self.assertEqual(counts, [0, 0])

    def test_home_changes_and_special(self):
        self.write("""import os
from pathlib import Path
Path('created').write_text('after')
Path('changed').write_text('after')
Path('removed').unlink()
Path('renamed').rename('destination')
Path('directory').mkdir()
os.symlink('created', 'link')
os.mkfifo('pipe')
""")
        self.assertEqual(self.record(), 0)
        got = self.document()['invocations'][0]['run']['home_changes']
        expected = [
            ('changed', 'file', 'modified', R['digest'](b'after')),
            ('created', 'file', 'created', R['digest'](b'after')),
            ('destination', 'file', 'created', R['digest'](b'before')),
            ('directory', 'directory', 'created', None),
            ('link', 'link', 'created', None),
            ('pipe', 'special', 'created', None),
            ('removed', 'file', 'removed', None),
            ('renamed', 'file', 'removed', None)]
        self.assertEqual([(c['path'], c['kind'], c['change'], c['sha256']) for c in got], expected)
        self.assertEqual(C['check'](self.output), [])

    def test_repeat_and_changed_program_never_replace(self):
        self.write("print('first')")
        self.assertEqual(self.record(), 0)
        saved = self.output.read_bytes()
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            self.assertEqual(self.record(), 0)
        self.assertEqual(output.getvalue(), '')
        self.write("print('second')")
        with contextlib.redirect_stdout(output):
            self.assertEqual(self.record(), 1)
        self.assertIn('$.form_sha256: value differs', output.getvalue())
        for field in ('bytes', 'sha256', 'head', 'kept'):
            self.assertIn('stdout.' + field + ': value differs', output.getvalue())
        self.assertEqual(self.output.read_bytes(), saved)
        self.assertEqual(list(R['differences']({'system': 'linux'}, {'system': 'macos'})),
                         ['$.system: value differs'])

    def test_all_leaks_and_masking_before_digests(self):
        token = 'synthetic-secret-token'
        (self.seed / 'secret').write_text(token)
        self.plan['keys'][0].update(key=key('planted'), secret={'path': 'secret', 'token': token})
        # The witness spells out the nine forms instead of using recorder code.
        self.write("""import base64, sys
from pathlib import Path
s = Path('secret').read_bytes()
forms = [s, base64.b64encode(s), base64.b64encode(s).rstrip(b'='),
 base64.urlsafe_b64encode(s), base64.urlsafe_b64encode(s).rstrip(b'='),
 s.hex().encode(), s.hex().upper().encode(),
 ''.join('%%%02X' % b for b in s).encode(), ''.join('%%%02x' % b for b in s).encode()]
for index, value in enumerate(forms):
 Path('leak-' + str(index)).write_bytes(value)
 sys.stdout.buffer.write(value + b'\\n')
 sys.stderr.buffer.write(value + b'\\n')
""")
        self.assertEqual(self.record(), 0)
        doc = self.document()
        run = doc['invocations'][0]['run']
        names = ['plain', 'base64', 'base64-nopad', 'base64url', 'base64url-nopad',
                 'hex-lower', 'hex-upper', 'percent-upper', 'percent-lower']
        self.assertEqual(run['planted'], {'atime_moved': True, 'same_file': True})
        self.assertEqual({(l['place'], l['encoding']) for l in run['leak_scan']['leaks'] if l['place'] in ('stdout', 'stderr')},
                         {(place, encoding) for place in ('stdout', 'stderr') for encoding in names})
        for index, encoding in enumerate(names):
            self.assertIn({'place': 'home/leak-' + str(index), 'encoding': encoding}, run['leak_scan']['leaks'])
        self.assertFalse(any(l['place'] == 'home/secret' for l in run['leak_scan']['leaks']))
        self.assertFalse(run['leak_scan']['bound_reached'])
        self.assertEqual(C['check'](self.output), [])
        self.assertIn('pqlcanary' + '0' * 32, run['stdout']['head'])
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(self.record(), 0)

    def test_privacy_in_each_encoding_and_json(self):
        names = {'synthetic-user', 'synthetic-host'}
        R['privacy']('https://example.invalid/reference', names)
        with self.assertRaises(ValueError):
            R['privacy']('/', names)
        texts = ['synthetic-user', 'synthetic-host', '/ho' + 'me/synthetic/private',
                 'synthetic' + '@' + 'example.invalid', '/tmp/private']
        for value in texts:
            variants = list(R['encodings'](value.encode()).values()) + [b'value=' + base64.b64encode(value.encode()), json.dumps(value).encode(),
                json.dumps({'message': value}, ensure_ascii=True).encode(),
                ''.join('\\u%04x' % ord(c) for c in value).encode()]
            for variant in variants:
                with self.subTest(value=texts.index(value), variant=variants.index(variant)):
                    with self.assertRaises(ValueError):
                        R['privacy'](variant, names)

    def test_program_private_output_refused(self):
        for value in (str(Path.home()), R['getpass'].getuser(), R['socket'].gethostname()):
            for encode in ('base64', 'json'):
                with self.subTest(encode=encode):
                    text = base64.b64encode(value.encode()).decode() if encode == 'base64' else json.dumps(value)
                    self.write('print(' + repr(text) + ')')
                    with self.assertRaises(ValueError):
                        self.record()
                    self.assertFalse(self.output.exists())

    def test_plan_duplicate_and_build_mismatch(self):
        self.plan['keys'].append(copy.deepcopy(self.plan['keys'][0]))
        with self.assertRaisesRegex(ValueError, 'repeated'):
            self.record()
        self.plan['keys'].pop()
        with self.assertRaisesRegex(ValueError, 'source digest'):
            R['record']('example', self.plan, self.seed, self.output, self.program, '0' * 64)
        self.assertFalse(self.output.exists())

    def test_group_past_five_seconds_refused(self):
        # Force just the observation of a group left after our own child was
        # reaped. No orphan or unrelated process is signalled by this witness.
        namespace = R['end_group'].__globals__
        proc = subprocess.Popen([sys.executable, '-c', 'pass'], start_new_session=True)
        proc.wait()
        observations = iter((True, False))
        with patch.dict(namespace, group_exists=lambda _: next(observations)):
            with patch.object(R['time'], 'monotonic', side_effect=[0, 6]):
                with self.assertRaisesRegex(ValueError, '5 seconds'):
                    R['end_group'](proc)
        def teardown(child):
            child.wait()
            raise ValueError('process group still present after 5 seconds')
        mock = Mock(side_effect=teardown)
        with patch.dict(R['execute'].__globals__, end_group=mock, group_exists=lambda _: True):
            with self.assertRaisesRegex(ValueError, '5 seconds'):
                R['execute']([sys.executable, '-c', 'pass'], self.root, {}, None, 3)
        self.assertEqual(mock.call_count, 1)
        child = mock.call_args.args[0]
        self.assertTrue(child.stdout.closed)
        self.assertTrue(child.stderr.closed)

    def test_ended_group_permission_error(self):
        with patch.object(os, 'killpg', side_effect=[PermissionError(), ProcessLookupError()]):
            self.assertTrue(R['group_exists'](123))
            self.assertFalse(R['group_exists'](123))
        child = Mock(pid=123)
        with patch.object(os, 'killpg', side_effect=[PermissionError(), PermissionError(), ProcessLookupError()]):
            R['end_group'](child)
        child.wait.assert_called_once_with()

    def test_computation_template_is_not_absolute(self):
        for template in ('{SEED}/data.json', '{SUBJECT_DIR}/bin/subject', '{CAPTURE:first}'):
            R['privacy'](template, set())
        with self.assertRaisesRegex(ValueError, 'absolute path'):
            R['privacy']('/tmp/data.json', set())

    def test_computation_expands_templates_and_captures_bytes(self):
        (self.seed / 'number').write_text('42')
        (self.root / 'fixture').write_text('43')
        computation = self.root / 'computation'
        computation.write_text('#!' + sys.executable + '\nimport sys\nfrom pathlib import Path\n'
                               'assert Path(sys.argv[1]).read_bytes() == b"42"\n'
                               'assert Path(sys.argv[2]).read_bytes() == b"42"\n'
                               'assert Path(sys.argv[3]).read_bytes() == bytes([255])\n'
                               'assert Path(sys.argv[4]).read_bytes() == b"43"\nprint(42)\n')
        computation.chmod(0o700)
        self.write('import sys\nsys.stdout.buffer.write(bytes([255]))')
        first = dict(key('runbook'), runbook='book', step='first')
        second = dict(key('scratch'), words=None, runbook='book', step='second',
                      computation=['computation', '{SEED}/number', '{SUBJECT_DIR}/seed/number', '{CAPTURE:first}',
                                   '{SUBJECT_DIR}/fixture'])
        self.plan['keys'] = [{'key': first, 'budget_seconds': 3}, {'key': second, 'budget_seconds': 3,
                                                              'declared_files': ['fixture']}]
        self.assertEqual(self.record(), 0)
        self.assertEqual(self.document()['invocations'][1]['run']['printed_value'], {'value': 42})

    def test_budget_and_cut_stream(self):
        self.write("import sys\nsys.stdout.buffer.write(b'a' * ((1 << 20) + 7))\nsys.stderr.buffer.write(b'z' * 80000)")
        self.assertEqual(self.record(), 0)
        run = self.document()['invocations'][0]['run']
        self.assertEqual(run['stdout']['bytes'], (1 << 20) + 7)
        self.assertTrue(run['stdout']['cut'])
        self.assertEqual(len(base64.b64decode(run['stdout']['kept'])), 1 << 20)
        self.assertEqual(run['stderr']['bytes'], 80000)
        self.assertEqual(C['check'](self.output), [])
        # A second path for the budget uses another output created by this test.
        self.output = self.root / 'recordings/budget.json'
        self.write('import time\ntime.sleep(10)')
        self.plan['keys'][0]['budget_seconds'] = 0.1
        self.assertEqual(self.record(), 0)
        self.assertEqual(self.document()['invocations'][0]['run']['end'],
                         {'kind': 'signal', 'signal': 'SIGKILL', 'by': 'budget'})

    def test_schema_and_format_mutations(self):
        self.assertEqual(self.record(), 0)
        original = self.document()
        self.assertEqual(C['check_behaviour2'](original), [])
        mutations = [lambda d: d.update(system='other'),
            lambda d: d.update(behaviour_version='other'),
            lambda d: d['invocations'].append(copy.deepcopy(d['invocations'][0])),
            lambda d: d['invocations'][0]['run']['stdout'].update(sha256='0' * 64),
            lambda d: d['invocations'][0]['run']['stdout'].update(bytes=1),
            lambda d: d['invocations'][0]['run']['stdout'].update(head='wrong'),
            lambda d: d['invocations'][0]['run']['stdout'].update(cut=True),
            lambda d: d['invocations'][0]['run'].update(planted={'same_file': True, 'atime_moved': True}),
            lambda d: d['invocations'][0]['run'].update(printed_value={'value': None}),
            lambda d: d['invocations'][0]['key'].update(env=['Z', 'A']),
            lambda d: d['invocations'][0]['key'].update(extra=True),
            lambda d: d['invocations'][0]['run']['end'].update(kind='signal', signal='SIGKILL', by='confinement')]
        for mutate in mutations:
            changed = copy.deepcopy(original)
            mutate(changed)
            self.assertTrue(C['check_behaviour2'](changed))

    def test_tracked_new_format_is_checked(self):
        self.assertEqual(self.record(), 0)
        namespace = C['check_tracked'].__globals__
        # A fixture supplies a tracked recording; no git state is changed.
        listing = subprocess.CompletedProcess([], 0, b'recordings/example.json\0')
        with patch.dict(namespace, ROOT=self.root):
            with patch.object(subprocess, 'run', return_value=listing):
                self.assertEqual(C['check_tracked'](), [])
                document = self.document()
                document['system'] = 'invalid'
                self.output.write_text(json.dumps(document))
                self.assertEqual(C['check_tracked'](), ['recordings/example.json: schema violation'])
                document['system'] = 'macos'
                document['behaviour_version'] = '1.2'
                self.output.write_text(json.dumps(document))
                self.assertEqual(C['check_tracked'](), ['recordings/example.json: schema violation'])

    def test_computation_values_and_private_copy(self):
        call = self.plan['keys'][0]
        call['key'] = dict(home='scratch', words=None, offline_args=[], env=[],
                           runbook='book', step='step', computation=['computation'])
        computation = self.root / 'computation'
        outputs = ['null', '{"n":1e9999}', '1e-9999', '9' * 32,
                   '{"a":1,"a":2}', '9' * 33, '1e10000', 'NaN', 'null true', '"\\ud800"']
        for index, text in enumerate(outputs):
            self.output = self.root / ('recordings/computation-' + str(index) + '.json')
            computation.write_text('#!' + sys.executable + '\nprint(' + repr(text) + ')\n')
            computation.chmod(0o700)
            self.assertEqual(self.record(), 0)
            document = R['load'](self.output, preserved=True)
            run = document['invocations'][0]['run']
            self.assertEqual(run['printed_value'] is not None, index < 4)
            if index == 0:
                self.assertEqual(run['printed_value'], {'value': None})
            self.assertEqual(C['check'](self.output), [])
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(self.record(), 0)
        # Only a computation's executable may name these absolute paths.
        R['check_key'](dict(call['key'], computation=['/bin/echo', 'null']))
        for args in (['/tmp/program'], ['/bin/echo', '/tmp/data']):
            with self.assertRaises(ValueError):
                R['check_key'](dict(call['key'], computation=args))

    def test_calibration_and_planted_replacement(self):
        with patch.object(os, 'utime', return_value=None):
            with patch.object(Path, 'stat') as mocked:
                # Only the calibration's file stat is held fixed.
                mocked.return_value.st_atime_ns = 1
                mocked.return_value.st_mtime_ns = 2
                with self.assertRaisesRegex(ValueError, 'calibration'):
                    R['calibrate'](self.root)
        (self.seed / 'secret').write_text('synthetic-secret-token')
        self.plan['keys'][0].update(key=key('planted'), secret={'path': 'secret', 'token': 'synthetic-secret-token'})
        with patch.dict(R['record'].__globals__, calibrate=lambda _: (_ for _ in ()).throw(ValueError('forced calibration'))):
            with self.assertRaisesRegex(ValueError, 'forced calibration'):
                self.record()
        self.write("from pathlib import Path\np=Path('secret')\ns=p.read_bytes()\np.rename('original-secret')\np.write_bytes(s)")
        self.assertEqual(self.record(), 0)
        self.assertFalse(self.document()['invocations'][0]['run']['planted']['same_file'])

    def test_runbook_and_stdin(self):
        self.write("import sys\nfrom pathlib import Path\np=Path('shared')\nprint(p.read_text() if p.exists() else 'absent')\np.write_bytes(sys.stdin.buffer.read())")
        first = dict(key('runbook'), runbook='book', step='first', stdin=R['digest'](b'input'))
        second = dict(key('runbook'), runbook='book', step='second')
        self.plan['keys'] = [dict(key=first, budget_seconds=3, stdin='input'), dict(key=second, budget_seconds=3)]
        self.assertEqual(self.record(), 0)
        runs = [entry['run'] for entry in self.document()['invocations']]
        self.assertEqual(runs[0]['stdout']['head'], 'absent\n')
        self.assertEqual(runs[1]['stdout']['head'], 'input\n')
        self.assertEqual(C['check'](self.output), [])

    def test_privacy_large_unbroken_text_is_bounded(self):
        # Measured at 0.052 seconds for 400,000 bytes on the development host;
        # five seconds leaves margin for slower CI and bounds the old regex.
        source = R.get('__source__', (ROOT / 'scripts/record.py').read_text())
        driver = "import sys; ns={'__file__':sys.argv[1],'__name__':'privacy_probe'}; exec(compile(sys.stdin.read(),'<privacy-probe>','exec'),ns); ns['privacy']('a'*400000,set())"
        result = subprocess.run([sys.executable, '-I', '-B', '-c', driver, str(ROOT / 'scripts/record.py')],
                                input=source, capture_output=True, text=True, timeout=5)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

    def test_subject_private_copy_has_no_neighbors(self):
        self.write("import pathlib,sys,json\nprint(json.dumps(sorted(p.name for p in pathlib.Path(sys.argv[0]).parent.iterdir())))")
        self.assertEqual(self.record(), 0)
        self.assertEqual(self.document()['invocations'][0]['run']['stdout']['head'], '["subject"]\n')

    def test_utf8_head_replaces_each_bad_byte(self):
        stream = R['stream'](b'abc\xf0\x9f', 5)
        self.assertEqual(stream['head'], 'abc' + '\ufffd' * 2)

    def test_checker_decodes_stream_privacy(self):
        self.assertEqual(self.record(), 0)
        original = self.document()
        values = [str(Path.home()), R['getpass'].getuser(), R['socket'].gethostname(),
                  '/tmp/private', 'synthetic' + '@' + 'example.invalid', 'pqlcanary' + 'a' * 32]
        for value in values:
            for raw in (base64.b64encode(value.encode()), json.dumps(value).encode(),
                        json.dumps({'message': value}).encode()):
                changed = copy.deepcopy(original)
                changed['invocations'][0]['run']['stdout'] = R['stream'](raw, len(raw))
                self.assertTrue(C['check_behaviour2'](changed))

    def test_go_build_and_source_selection_guard(self):
        build_dir = self.root / 'built'
        build_dir.mkdir()
        program, sha = R['build']('known-good', None, build_dir, None)
        self.assertTrue(program.is_file())
        self.assertRegex(sha, '^[0-9a-f]{64}$')
        # Build only: no corpus form is run or recorded by this test.
        with self.assertRaisesRegex(ValueError, 'source digest'):
            R['build']('known-good', None, build_dir, '0' * 64)
        namespace = R['build'].__globals__
        source = self.root / 'selected.go'
        source.write_text('before')
        def tool(args, **kwargs):
            if args[1] == 'list':
                return subprocess.CompletedProcess(args, 0, json.dumps({'Dir': str(self.root), 'GoFiles': ['selected.go']}).encode())
            self.assertEqual(args[:3], ['go', 'build', '-trimpath'])
            source.write_text('after')
            return subprocess.CompletedProcess(args, 0, b'')
        with patch.object(namespace['subprocess'], 'run', side_effect=tool):
            with self.assertRaisesRegex(ValueError, 'build differs'):
                R['build']('synthetic', None, build_dir, None)

    def test_file_masking_across_chunks_and_scan_bound(self):
        (self.seed / 'secret').write_text('synthetic-secret-token')
        self.plan['keys'][0].update(key=key('planted'), secret={'path': 'secret', 'token': 'synthetic-secret-token'})
        self.write("from pathlib import Path\ns=Path('secret').read_bytes()\nPath('boundary').write_bytes(b'x'*65520+s+b'z')\nPath('large').write_bytes(b'x' * (16 << 20) + s)")
        self.assertEqual(self.record(), 0)
        run = self.document()['invocations'][0]['run']
        by_path = {change['path']: change for change in run['home_changes']}
        self.assertEqual(by_path['boundary']['sha256'], R['digest'](b'x' * 65520 + b'pqlcanary' + b'0' * 32 + b'z'))
        self.assertTrue(run['leak_scan']['bound_reached'])
        self.assertIn({'place': 'home/boundary', 'encoding': 'plain'}, run['leak_scan']['leaks'])
        self.assertFalse(any(leak['place'] == 'home/large' for leak in run['leak_scan']['leaks']))
        self.assertEqual(C['check'](self.output), [])

    def test_refusal_read_backs_share_homes_and_report_no_changes(self):
        self.write("from pathlib import Path\nimport sys\np=Path('state')\nprint(p.read_text() if p.exists() else 'absent')\np.write_text(sys.argv[1])")
        roles = ['unconfirmed', 'read_refused', 'confirmed', 'read_confirmed', 'read_last', 'read_repeat']
        self.plan['keys'] = []
        for role in roles:
            invocation = key(words=['read_last' if role == 'read_repeat' else role])
            invocation['refusal'] = {'command': ['delete'], 'role': role, 'env': {}}
            self.plan['keys'].append({'key': invocation, 'budget_seconds': 3})
        self.assertEqual(self.record(), 0)
        runs = [entry['run'] for entry in self.document()['invocations']]
        self.assertEqual([run['stdout']['head'] for run in runs],
                         ['absent\n', 'unconfirmed\n', 'absent\n', 'confirmed\n', 'absent\n', 'read_last\n'])
        for role, run in zip(roles, runs):
            if role.startswith('read_'):
                self.assertEqual(run['home_changes'], [])
        self.assertEqual(C['check'](self.output), [])

    def refusal_plan(self, entries):
        self.plan['keys'] = []
        for role, words in entries:
            invocation = key(words=words)
            invocation['refusal'] = {'command': ['delete'], 'role': role, 'env': {}}
            self.plan['keys'].append({'key': invocation, 'budget_seconds': 3})

    def test_refusal_distinct_calls_start_from_seed(self):
        self.write("from pathlib import Path\nimport sys\np=Path('changed')\nprint(p.read_text())\nif sys.argv[1] == 'delete': p.write_text(' '.join(sys.argv[2:]))")
        self.refusal_plan([
            ('confirmed', ['delete', '--yes', 'first']),
            ('read_confirmed', ['read', 'first']),
            ('confirmed', ['delete', 'second', '--yes']),
            ('read_confirmed', ['read', 'second'])])
        self.assertEqual(self.record(), 0)
        runs = [entry['run'] for entry in self.document()['invocations']]
        self.assertEqual([run['stdout']['head'] for run in runs],
                         ['before\n', '--yes first\n', 'before\n', 'second --yes\n'])
        self.assertEqual([runs[i]['home_changes'] for i in (1, 3)], [[], []])
        self.assertEqual(C['check'](self.output), [])

    def test_refusal_orphan_read_back_is_refused(self):
        for role in ('read_refused', 'read_confirmed', 'read_repeat'):
            with self.subTest(role=role):
                parent = {'read_refused': 'unconfirmed', 'read_confirmed': 'confirmed', 'read_repeat': 'read_last'}[role]
                self.refusal_plan([(parent, ['read']), (role, ['read'])])
                self.output = self.root / (role + '-control.json')
                self.assertEqual(self.record(), 0)
                self.output = self.root / (role + '-orphan.json')
                self.refusal_plan([(role, ['read'])])
                with self.assertRaisesRegex(ValueError, 'no matching earlier call'):
                    self.record()
                self.assertFalse(self.output.exists())
                plan = self.root / 'orphan-plan.json'
                plan.write_text(json.dumps(self.plan))
                result = subprocess.run([sys.executable, '-I', '-B', str(ROOT / 'scripts/record.py'),
                                         'example', '--plan', str(plan), '--seed', str(self.seed),
                                         '--source', str(self.program), '--output', str(self.output)],
                                        capture_output=True, text=True)
                self.assertEqual((result.returncode, result.stdout, result.stderr),
                                 (1, '', 'recording refused: refusal read-back has no matching earlier call\n'))
                self.assertFalse(self.output.exists())

    def test_refusal_ambiguous_read_back_is_refused(self):
        self.refusal_plan([('confirmed', ['delete', '--yes', 'first']),
                           ('read_confirmed', ['read'])])
        self.assertEqual(self.record(), 0)
        self.output = self.root / 'ambiguous.json'
        self.refusal_plan([('confirmed', ['delete', '--yes', 'first']),
                           ('confirmed', ['delete', 'second', '--yes']),
                           ('read_confirmed', ['read'])])
        with self.assertRaisesRegex(ValueError, 'ambiguous refusal read-back'):
            self.record()
        self.assertFalse(self.output.exists())

    def test_refusal_multiple_read_backs_and_baselines(self):
        self.write("from pathlib import Path\nimport sys\np=Path('changed')\nprint(p.read_text())\np.write_text(sys.argv[1])")
        self.refusal_plan([('confirmed', ['delete']),
                           ('read_confirmed', ['count']),
                           ('read_confirmed', ['list']),
                           ('read_last', ['count']),
                           ('read_last', ['list']),
                           ('read_repeat', ['count']),
                           ('read_repeat', ['list'])])
        self.assertEqual(self.record(), 0)
        runs = [entry['run'] for entry in self.document()['invocations']]
        self.assertEqual([r['stdout']['head'] for r in runs],
                         ['before\n', 'delete\n', 'count\n', 'before\n', 'before\n', 'count\n', 'list\n'])

    def test_only_planted_invocations_are_scanned(self):
        self.write("import os\nfrom pathlib import Path\nos.write(1,b'x' * (1 << 20))\nPath('large').write_bytes(b'x' * (16 << 20))")
        self.assertEqual(self.record(), 0)
        document = self.document()
        run = document['invocations'][0]['run']
        self.assertEqual(run['leak_scan'], {'bound_reached': False, 'leaks': []})
        self.assertEqual(C['check_behaviour2'](document), [])
        for field, value in [('bound_reached', True), ('leaks', [{'place': 'stdout', 'encoding': 'plain'}])]:
            changed = copy.deepcopy(document)
            changed['invocations'][0]['run']['leak_scan'][field] = value
            self.assertIn('non-planted invocation has a leak scan result', C['check_behaviour2'](changed))

    def test_source_mutants_are_caught(self):
        source = (ROOT / 'scripts/record.py').read_text()
        rows = [
            ("    if canary:\n        bound = any(count >= STREAM_LIMIT for count in counts)", "    if True:\n        bound = any(count >= STREAM_LIMIT for count in counts)", 'test_only_planted_invocations_are_scanned'),
            ("return {'kind': 'could_not_start'}, [b'', b''], [0, 0]", "raise", 'test_could_not_start_and_shell_reserved_exit_codes'),
            (".replace('{SEED}', str(inputs / 'seed'))", "", 'test_computation_expands_templates_and_captures_bytes'),
            (".replace('{SUBJECT_DIR}', str(inputs))", "", 'test_computation_expands_templates_and_captures_bytes'),
            ("arg = arg.replace('{CAPTURE:' + name + '}', str(home / name))", "pass", 'test_computation_expands_templates_and_captures_bytes'),
            ("captures[name] = base64.b64decode(previous['kept'])", "captures[name] = base64.b64decode(previous['kept']).decode('utf-8', errors='replace')", 'test_computation_expands_templates_and_captures_bytes'),
            ("shutil.copyfile(original, target)", "pass", 'test_computation_expands_templates_and_captures_bytes'),
            ("paths = re.sub(r'\\{(?:SEED|SUBJECT_DIR|CAPTURE:[^{}]+)\\}', 'relative', paths)", "pass", 'test_computation_template_is_not_absolute'),
            ("except PermissionError:\n", "except InterruptedError:\n", 'test_ended_group_permission_error'),
            ("except (ProcessLookupError, PermissionError):", "except ProcessLookupError:", 'test_ended_group_permission_error'),
            ("if before.get(path) == after.get(path):", "if True:", 'test_home_changes_and_special'),
            ("if value in data)", "if False)", 'test_all_leaks_and_masking_before_digests'),
            ("if any(name in text for name in names):", "if False:", 'test_program_private_output_refused'),
            ("if key in seen:", "if False:", 'test_plan_duplicate_and_build_mismatch'),
            ("if expected and expected != before:", "if False:", 'test_plan_duplicate_and_build_mismatch'),
            ("deadline = time.monotonic() + 5", "deadline = time.monotonic() + 50", 'test_group_past_five_seconds_refused'),
            ("if not teardown_attempted and (proc.poll() is None or group_exists(proc.pid)):",
             "if proc.poll() is None or group_exists(proc.pid):", 'test_group_past_five_seconds_refused'),
            ("budget_kill = True", "budget_kill = False", 'test_budget_and_cut_stream'),
            ("return {'value': value}", "return None", 'test_computation_values_and_private_copy'),
            ("'\\ufffd' * (error.end - error.start)", "'\\ufffd'", 'test_utf8_head_replaces_each_bad_byte'),
            ("sha.update(masked(pending, canary))", "sha.update(pending)", 'test_file_masking_across_chunks_and_scan_bound'),
            ("refusal_calls.setdefault(group, []).append(shared)", "shared = ('refusal',) + group; refusal_calls.setdefault(group, []).append(shared)", 'test_refusal_distinct_calls_start_from_seed'),
            ("refusal_read.add(group)", "pass", 'test_refusal_distinct_calls_start_from_seed'),
            ("group += (canonical(key['words']),)", "pass", 'test_refusal_multiple_read_backs_and_baselines'),
            ("earlier = refusal_calls.get(group, [])", "earlier = refusal_calls.pop(group, [])", 'test_refusal_multiple_read_backs_and_baselines'),
            ("if not earlier:", "if False:", 'test_refusal_orphan_read_back_is_refused'),
            ("if len(earlier) != 1:", "if False:", 'test_refusal_ambiguous_read_back_is_refused'),
            ("'read_refused': 'unconfirmed'", "'read_refused': 'read_refused'", 'test_refusal_read_backs_share_homes_and_report_no_changes'),
            ("if path.stat().st_atime_ns == before:", "if False:", 'test_calibration_and_planted_replacement'),
            ("            calibrate(root)", "            pass", 'test_calibration_and_planted_replacement'),
            ("and (info.st_dev, info.st_ino) == (old.st_dev, old.st_ino)", "", 'test_calibration_and_planted_replacement'),
            ("build(form, source, private, source_sha256)", "build(form, source, root, source_sha256)", 'test_subject_private_copy_has_no_neighbors'),
            ("(?<![A-Za-z0-9+.-])[A-Za-z][A-Za-z0-9+.-]*://", "[A-Za-z][A-Za-z0-9+.-]*://", 'test_privacy_large_unbroken_text_is_bounded'),
            ("if key['home'] == 'runbook' else ('call', index)", "if False else ('call', index)", 'test_runbook_and_stdin'),
        ]
        rows.extend(("if value in data)", "if value in data and name != " + repr(name) + ")",
                     'test_all_leaks_and_masking_before_digests') for name in R['ENCODINGS'])
        for old, new, witness in rows:
            if witness is None:
                continue
            self.assertIn(old, source)
            namespace = {'__file__': str(ROOT / 'scripts/record.py'), '__name__': 'record_mutant'}
            namespace['__source__'] = source.replace(old, new)
            exec(compile(namespace['__source__'], '<recorder-mutant>', 'exec'), namespace)
            result = unittest.TestResult()
            with patch.dict(globals(), R=namespace), contextlib.redirect_stdout(io.StringIO()):
                RecorderTest(witness).run(result)
            self.assertTrue(result.failures or result.errors, old)

    def test_checker_source_mutants_are_caught(self):
        source = (ROOT / 'scripts/check-recordings.py').read_text()
        rows = [
            ("if key['home'] != 'planted' and (run['leak_scan']['bound_reached'] or run['leak_scan']['leaks']):", "if False:", 'test_only_planted_invocations_are_scanned'),
            ("if run['end']['kind'] == 'could_not_start' and (run['leak_scan']['leaks'] or run['printed_value'] is not None):", 'if False:', 'test_could_not_start_and_shell_reserved_exit_codes'),
            ('if not validator.is_valid(document):', 'if False:', 'test_schema_and_format_mutations'),
            ("or RECORDER['digest'](raw) != stream['sha256']", '', 'test_schema_and_format_mutations'),
            ("if is_behaviour2(document):", 'if False:', 'test_tracked_new_format_is_checked'),
            ("RECORDER['privacy'](", 'ignore_privacy(', 'test_checker_decodes_stream_privacy'),
        ]
        for old, new, witness in rows:
            self.assertIn(old, source)
            namespace = {'__file__': str(ROOT / 'scripts/check-recordings.py'), '__name__': 'checker_mutant',
                         'ignore_privacy': lambda *args, **kwargs: None}
            exec(compile(source.replace(old, new), '<checker-mutant>', 'exec'), namespace)
            result = unittest.TestResult()
            with patch.dict(globals(), C=namespace), contextlib.redirect_stdout(io.StringIO()):
                RecorderTest(witness).run(result)
            self.assertTrue(result.failures or result.errors, old)

    def test_cli_refuses_and_compares(self):
        plan = self.root / 'plan.json'
        plan.write_text(json.dumps(self.plan))
        args = [sys.executable, '-I', '-B', str(ROOT / 'scripts/record.py'), 'example',
                '--plan', str(plan), '--seed', str(self.seed), '--source', str(self.program), '--output', str(self.output)]
        first = subprocess.run(args, capture_output=True, text=True)
        self.assertEqual((first.returncode, first.stdout, first.stderr), (0, '', ''))
        self.write("print('changed')")
        second = subprocess.run(args, capture_output=True, text=True)
        self.assertEqual(second.returncode, 1)
        self.assertIn('stdout.head', second.stdout)
        self.assertEqual(second.stderr, '')


if __name__ == '__main__':
    unittest.main()
