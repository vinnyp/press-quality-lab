"""Plant a measured check behind a failed 1.1 gate."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent
KIT = SCRIPTS.parent / (SCRIPTS / 'kitpath.txt').read_text().strip()
spec = importlib.util.spec_from_file_location('case_ids', SCRIPTS / 'check-case-ids.py')
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class GateControls(unittest.TestCase):
    def test_current_judge_integrity(self):
        spec = importlib.util.spec_from_file_location('current_judge', SCRIPTS / 'check-current-judge.py')
        current = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(current)
        faults = ('clean', 'extra', 'ignored extra', 'missing', 'changed', 'empty directory', 'symlink', 'fifo', 'no CASES', 'no repository', 'no git')
        for fault in faults:
            with self.subTest(fault=fault), tempfile.TemporaryDirectory(prefix='pql-current-') as temporary:
                root = Path(temporary)
                kit = root / 'judge'
                kit.mkdir()
                (kit / 'CASES.md').write_text('cases\n')
                (kit / 'rules.md').write_text('rules\n')
                subprocess.run(['git', '-C', str(root), 'init', '-q'], check=True)
                subprocess.run(['git', '-C', str(root), 'add', 'judge'], check=True)
                current.integrity(kit)  # Every negative starts from a passing control.
                if fault == 'clean':
                    continue
                if fault == 'extra':
                    (kit / 'extra').write_text('extra')
                elif fault == 'ignored extra':
                    (root / '.gitignore').write_text('ignored\n')
                    (kit / 'ignored').write_text('extra')
                elif fault == 'missing':
                    (kit / 'rules.md').unlink()
                elif fault == 'changed':
                    (kit / 'rules.md').write_text('changed')
                elif fault == 'empty directory':
                    (kit / 'empty').mkdir()
                elif fault == 'symlink':
                    (kit / 'link').symlink_to('rules.md')
                elif fault == 'fifo':
                    os.mkfifo(kit / 'pipe')
                elif fault == 'no CASES':
                    subprocess.run(['git', '-C', str(root), 'rm', '-q', '-f', 'judge/CASES.md'], check=True)
                elif fault == 'no repository':
                    outside = root / 'outside'
                    shutil.copytree(kit, outside)
                    shutil.rmtree(root / '.git')
                    kit = outside
                if fault == 'no git':
                    from unittest.mock import patch
                    with patch.dict(os.environ, PATH=str(root / 'absent')):
                        with self.assertRaises(FileNotFoundError):
                            current.integrity(kit)
                else:
                    reason = {'extra': 'untracked files', 'ignored extra': 'untracked files', 'missing': 'missing files', 'changed': 'changed from index', 'empty directory': 'empty directory', 'symlink': 'not regular', 'fifo': 'not regular', 'no CASES': 'missing CASES.md'}
                    if fault == 'no repository':
                        with self.assertRaises(subprocess.CalledProcessError):
                            current.integrity(kit)
                    else:
                        with self.assertRaisesRegex(ValueError, reason[fault]):
                            current.integrity(kit)

    def test_current_judge_schemas(self):
        with tempfile.TemporaryDirectory(prefix='pql-current-schema-') as temporary:
            kit = Path(temporary) / 'judge'
            shutil.copytree(SCRIPTS.parent / 'docs/specs/judge/schema', kit / 'schema')
            shutil.copytree(SCRIPTS.parent / 'docs/specs/judge/examples', kit / 'examples')
            def run():
                return subprocess.run(['uv', 'run', '--offline', '--with=jsonschema==4.23.0',
                    'python', '-I', '-B', str(SCRIPTS / 'check-current-judge.py'), '--schemas', str(kit)],
                    capture_output=True, text=True, check=False)
            positive = run()
            self.assertEqual(positive.returncode, 0, positive.stdout + positive.stderr)
            for kind in ('input', 'expected'):
                example = kit / f'examples/case-01.{kind}.json'
                original = example.read_bytes()
                try:
                    example.write_text('{}')
                    negative = run()
                    self.assertNotEqual(negative.returncode, 0, negative.stdout + negative.stderr)
                    self.assertIn('ValidationError', negative.stderr)
                finally:
                    example.write_bytes(original)

    def test_current_judge_steps(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        functions = text[text.index('check_sealed_kit() {'):text.index('# Preserve sealed predecessors')]
        with tempfile.TemporaryDirectory(prefix='pql-current-run-') as temporary:
            root = Path(temporary) / "with space and ' quote"
            root.mkdir()
            kit = root / 'docs/specs/judge'
            shutil.copytree(SCRIPTS.parent / 'docs/specs/judge', kit)
            (root / 'scripts').mkdir()
            shutil.copyfile(SCRIPTS / 'kit-state.sh', root / 'scripts/kit-state.sh')
            (root / 'bin').mkdir()
            # One published example supplies a schema-valid answer for this stub.
            output = json.loads((kit / 'examples/case-01.expected.json').read_text())
            shutil.rmtree(kit / 'cases')
            case = kit / 'cases/stub-case'
            case.mkdir(parents=True)
            (case / 'case.json').write_text(json.dumps({'id': 'stub-case', 'expect': {'exit_code': output['exit_code']}}))
            (case / 'input.json').write_text('{}')
            stub = root / 'bin/pql-judge-1.1'
            stub.write_text('#!/usr/bin/env python3\nimport json, sys\nassert sys.argv[1:] == ["judge"]\nsys.stdin.read()\nprint(' + repr(json.dumps(output)) + ')\nsys.exit(' + str(output['exit_code']) + ')\n')
            stub.chmod(0o755)
            scratch = root / 'scratch'
            scratch.mkdir()
            command = functions + '\nstep() { :; }; go() { printf "%s\n" "$*"; }; check_current_judge_cases'
            def run():
                return subprocess.run(['bash', '-euo', 'pipefail', '-c', command], cwd=root,
                    env=dict(os.environ, ROOT=str(root), TMPDIR=str(scratch)), capture_output=True, text=True, check=False)
            result = run()
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('build -tags judge_1_1 -o bin/pql-judge-1.1 ./cmd/pql', result.stdout)
            self.assertIn('1 cases ran; 1 passed; 0 failed', result.stdout)
            self.assertEqual(list(scratch.glob("pql-current-judge.*")), [])
            self.assertFalse((kit / 'KIT.sha256').exists())
            stub.write_text('#!/bin/sh\nexit 70\n')
            result = run()
            self.assertNotEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('1 cases ran; 0 passed; 1 failed', result.stdout)
            self.assertEqual(list(scratch.glob("pql-current-judge.*")), [])
            self.assertFalse((kit / 'KIT.sha256').exists())

    def test_kit_state(self):
        for state in ('draft', 'regular', 'dangling'):
            with self.subTest(state=state), tempfile.TemporaryDirectory(prefix='pql-state-') as temporary:
                root = Path(temporary)
                kit = root / 'source'
                kit.mkdir()
                (kit / 'CASES.md').write_text('Corpus: complete\n')
                if state == 'regular':
                    (kit / 'KIT.sha256').write_text('')
                if state == 'dangling':
                    (kit / 'KIT.sha256').symlink_to('absent')
                script = 'source "$1"; kit_state "$2" "$3"; printf "%s\n%s\n" "$COLLECTION_DRAFT" "$COLLECTION_KIT"'
                result = subprocess.run(['bash', '-eu', '-c', script, 'state', str(SCRIPTS / 'kit-state.sh'), str(kit), str(root)], capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout.splitlines(), ['1' if state == 'draft' else '0', str(root / 'kit' if state == 'draft' else kit)])

    def test_active_kits(self):
        with tempfile.TemporaryDirectory(prefix='pql-kits-') as temporary:
            root = Path(temporary)
            (root / 'scripts').mkdir()
            (root / 'scripts/kitpath.txt').write_text('conformance\n')
            (root / 'scripts/steering-kitpath.txt').write_text('steering\n')
            command = 'source "$1"; active_kits "$2"'
            def run():
                return subprocess.run(['bash', '-eu', '-c', command, 'kits', str(SCRIPTS / 'kit-state.sh'), str(root)], capture_output=True, text=True, check=False)
            for family in ('conformance', 'steering'):
                result = run()
                self.assertEqual(result.returncode, 1, result.stdout)
                self.assertIn(f'active {family} kit is missing: {family}', result.stderr)
                (root / family).mkdir()
            result = run()
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout, 'conformance conformance\nsteering steering\n')

    def test_steering_draft_steps(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        block = text.split('step collection-kit ', 1)[1].split('step collection-schemas ', 1)[0]
        block = block[block.index('(\n'):]
        schema = text.split('step collection-schemas ', 1)[1].split('step collection-controls ', 1)[0]
        schema = schema[schema.index('if [['):]
        with tempfile.TemporaryDirectory(prefix='pql-steering-') as temporary:
            root = Path(temporary)
            kit = root / 'steering-collection-fixture'
            kit.mkdir()
            (kit / 'CASES.md').write_text('Corpus: incomplete\n')
            (kit / 'common.py').write_text('def draft(root): return 0\n')
            (kit / 'runner.py').write_text('import sys\nassert sys.argv[1:] == ["--draft"], sys.argv\nprint("steering draft evaluated")\n')
            scratch = root / 'scratch'
            scratch.mkdir()
            # A local uv shim keeps the fixture independent of package downloads.
            tools = root / 'tools'
            tools.mkdir()
            uv = tools / 'uv'
            uv.write_text('#!/bin/sh\nshift 4\nexec python3 "$@"\n')
            uv.chmod(0o700)
            command = 'source "$1"; ROOT="$2"; kit_path=steering-collection-fixture; kit_state "$ROOT/$kit_path" "$3"; ' + block + schema
            def run():
                return subprocess.run(['bash', '-eu', '-o', 'pipefail', '-c', command, 'draft', str(SCRIPTS / 'kit-state.sh'), str(root), str(scratch)], env=dict(os.environ, PATH=str(tools) + ':' + os.environ['PATH']), capture_output=True, text=True, check=False)
            result = run()
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn('steering draft evaluated', result.stdout)
            self.assertFalse((kit / 'KIT.sha256').exists())
            controls = subprocess.run([sys.executable, '-I', '-B', str(SCRIPTS / 'check-draft.py'), str(kit)], env=dict(os.environ, PATH=str(tools) + ':' + os.environ['PATH']), capture_output=True, text=True, check=False)
            self.assertEqual(controls.returncode, 0, controls.stdout + controls.stderr)
            self.assertIn('active integrity and runner passed', controls.stdout)
            (kit / 'KIT.sha256').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.name + '\n' for p in sorted(kit.iterdir()) if p.name != 'KIT.sha256'))
            result = run()
            self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
            self.assertIn('missing Corpus: complete', result.stderr)
            self.assertNotIn('steering draft evaluated', result.stdout)
            (kit / 'CASES.md').write_text('Corpus: complete\n')
            (kit / 'KIT.sha256').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.name + '\n' for p in sorted(kit.iterdir()) if p.name != 'KIT.sha256'))
            result = run()
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            controls = subprocess.run([sys.executable, '-I', '-B', str(SCRIPTS / 'check-draft.py'), str(kit)], env=dict(os.environ, PATH=str(tools) + ':' + os.environ['PATH']), capture_output=True, text=True, check=False)
            self.assertEqual(controls.returncode, 0, controls.stdout + controls.stderr)
            self.assertIn('active integrity passed; steering runner runs in the cases step', controls.stdout)
            self.assertNotIn('active integrity and runner passed', controls.stdout)
            self.assertNotIn('steering draft evaluated', controls.stdout)
            cases = kit / 'CASES.md'
            data = cases.read_bytes()
            cases.write_bytes(data[:-1] + b' ')
            controls = subprocess.run([sys.executable, '-I', '-B', str(SCRIPTS / 'check-draft.py'), str(kit)], env=dict(os.environ, PATH=str(tools) + ':' + os.environ['PATH']), capture_output=True, text=True, check=False)
            self.assertNotEqual(controls.returncode, 0, controls.stdout + controls.stderr)
            self.assertIn('active integrity:', controls.stderr)
            self.assertIn('CASES.md: FAILED', controls.stderr)

    def test_sealed_integrity(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        block = text.split('step collection-kit ', 1)[1].split('step collection-schemas ', 1)[0]
        block = block[block.index('(\n') + 2:block.rindex('\n)')]
        for mutation in ('unchanged', 'changed byte', 'incomplete corpus'):
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory(prefix='pql-seal-') as temporary:
                root = Path(temporary)
                cases = root / 'CASES.md'
                cases.write_text('Corpus: complete\n')
                def seal():
                    (root / 'KIT.sha256').write_text(hashlib.sha256(cases.read_bytes()).hexdigest() + '  CASES.md\n')
                seal()
                if mutation == 'changed byte':
                    cases.write_text('Corpus: complete\nchanged\n')
                if mutation == 'incomplete corpus':
                    cases.write_text('Corpus: incomplete\n')
                    seal()
                command = 'source "$1"; kit_state "$2" "$3"; ' + block
                result = subprocess.run(['bash', '-eu', '-o', 'pipefail', '-c', command, 'sealed', str(SCRIPTS / 'kit-state.sh'), str(root), str(root)], capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode == 0, mutation == 'unchanged', result.stdout + result.stderr)
                if mutation == 'changed byte':
                    self.assertIn('FAILED', result.stdout + result.stderr)
                if mutation == 'incomplete corpus':
                    self.assertEqual(result.stderr, 'collection corpus is not complete: missing Corpus: complete\n')

    def test_older_kit_integrity(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        functions = text.split('\nrun_step gate check_gate', 1)[0]
        functions = functions[functions.index('check_sealed_kit() {'):]
        for kit in ('conformance-collection-1.3', 'steering-collection-1.0'):
            for fault in ('unchanged', 'changed byte', 'extra file', 'missing file'):
                with self.subTest(kit=kit, fault=fault), tempfile.TemporaryDirectory(prefix='pql-older-') as temporary:
                    root = Path(temporary)
                    directory = root / 'docs/specs' / kit
                    directory.mkdir(parents=True)
                    payload = directory / 'rules.md'
                    payload.write_bytes(b'sealed rules\n')
                    (directory / 'KIT.sha256').write_text(hashlib.sha256(payload.read_bytes()).hexdigest() + '  rules.md\n')
                    if fault == 'changed byte':
                        payload.write_bytes(b'Sealed rules\n')
                    elif fault == 'extra file':
                        (directory / 'extra').write_bytes(b'extra')
                    elif fault == 'missing file':
                        payload.unlink()
                    command = functions + '\ncheck_sealed_kit "$1"'
                    result = subprocess.run(['bash', '-eu', '-o', 'pipefail', '-c', command, 'older', str(directory)], capture_output=True, text=True, check=False)
                    self.assertEqual(result.returncode == 0, fault == 'unchanged', result.stdout + result.stderr)
                    if fault != 'unchanged':
                        self.assertIn({'changed byte': 'FAILED', 'extra file': 'unlisted file: extra', 'missing file': 'missing file: rules.md'}[fault], result.stdout + result.stderr)

    def test_legacy_kit_skips_active_paths(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        functions = text.split('\nrun_step gate check_gate', 1)[0]
        functions = functions[functions.index('check_sealed_kit() {'):]
        command = functions + """
BASELINE_SCHEMA_KIT=conformance
STEERING_SCHEMA_KIT=steering
step() { :; }
check_sealed_kit() { printf '%s\n' "$1"; }
check_legacy_kit conformance
check_legacy_kit steering
check_legacy_kit older
"""
        result = subprocess.run(['bash', '-eu', '-c', command], capture_output=True, text=True, check=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout, 'older\n')

    def test_missing_active_kit_stops_the_check(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        prepare = text[text.index('check_collection_state() {'):]
        prepare = prepare[:prepare.index('\n}\n') + 3]
        with tempfile.TemporaryDirectory(prefix='pql-missing-') as temporary:
            root = Path(temporary)
            shutil.copytree(SCRIPTS, root / 'scripts', ignore=shutil.ignore_patterns('__pycache__'))
            conformance = (SCRIPTS / 'kitpath.txt').read_text().strip()
            (root / conformance).mkdir(parents=True)
            command = 'ROOT="$PWD"; PART=all; STEP=; step() { STEP="$1"; }\n' + prepare + 'check_collection_state\necho prepared\n'
            result = subprocess.run(['bash', '-euo', 'pipefail', '-c', command], cwd=root, capture_output=True, text=True, check=False)
            self.assertNotEqual(result.returncode, 0, result.stdout)
            self.assertNotIn('prepared', result.stdout)
            self.assertIn('active steering kit is missing', result.stderr)

    def test_every_sealed_kit_is_verified(self):
        # The listed steps must cover each sealed folder whichever pair is active.
        root = SCRIPTS.parent
        sealed = {p.parent.name for p in (root / 'docs/specs').glob('*-collection-*/KIT.sha256')}
        self.assertTrue(sealed)
        real = tuple((SCRIPTS / name).read_text().strip() for name in ('kitpath.txt', 'steering-kitpath.txt'))
        # Active drafts also join the legacy loop when another pair is selected.
        sealed.update(Path(name).name for name in real)
        for active in (real, ('docs/specs/other-conformance', 'docs/specs/other-steering')):
            with self.subTest(active=active), tempfile.TemporaryDirectory(prefix='pql-steps-') as temporary:
                copy = Path(temporary)
                shutil.copyfile(root / 'check.sh', copy / 'check.sh')
                shutil.copytree(SCRIPTS, copy / 'scripts', ignore=shutil.ignore_patterns('__pycache__'))
                (copy / 'scripts/kitpath.txt').write_text(active[0] + '\n')
                (copy / 'scripts/steering-kitpath.txt').write_text(active[1] + '\n')
                result = subprocess.run(['bash', 'check.sh', '--list-steps'], cwd=copy, env=dict(os.environ, CHECK_PART='kits-1'), capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
                prefix = 'collection-legacy-kit-'
                listed = [line.removeprefix(prefix) for line in result.stdout.split() if line.startswith(prefix)]
                listed = [name if '-' in name else 'conformance-collection-' + name for name in listed]
                self.assertEqual(sorted(listed), sorted(sealed - {Path(name).name for name in active}))

    def test_active_computation_mode_control(self):
        with tempfile.TemporaryDirectory(prefix='pql-modes-') as temporary:
            root = Path(temporary)
            (root / 'go.mod').write_text('module github.com/vinnyp/press-quality-lab\n\ngo 1.27.3\n')
            for relative in ('internal/kitpath/kitpath.go', 'internal/collectionkit/modes_test.go'):
                target = root / relative
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(SCRIPTS.parent / relative, target)
            active = root / (SCRIPTS / 'kitpath.txt').read_text().strip()
            script = active / 'subjects/fixture/computations/check.sh'
            script.parent.mkdir(parents=True)
            script.write_bytes(b'#!/bin/sh\nexit 0\n')
            script.chmod(0o755)
            predecessor = root / 'docs/specs/conformance-collection-1.2/subjects/fixture/computations/check.sh'
            predecessor.parent.mkdir(parents=True, exist_ok=True)
            predecessor.write_bytes(script.read_bytes())
            predecessor.chmod(0o755)
            def run():
                return subprocess.run(['go', 'test', './internal/collectionkit', '-run', '^TestCollectionKitExecutableModes$', '-count=1'], cwd=root, env=dict(os.environ, GOTOOLCHAIN='local', GOPROXY='off', GOWORK='off'), capture_output=True, text=True, check=False)
            positive = run()
            self.assertEqual(positive.returncode, 0, positive.stdout + positive.stderr)
            script.chmod(0o644)
            negative = run()
            self.assertNotEqual(negative.returncode, 0, negative.stdout + negative.stderr)
            self.assertIn('computation shebang rule requires owner execute bit', negative.stdout)
            self.assertIn('copied executable rule requires an executable regular file', negative.stdout)

    def test_gate_branches(self):
        host = json.loads((KIT / 'cases/case-001/case.json').read_text())['input']['host']
        self.assertFalse(checker.gate_failed(host))
        for variant in ('subject', 'computation'):
            changed = json.loads(json.dumps(host))
            changed['variants'][variant] = {'applied': False, 'sandbox_exec_exit': 65}
            self.assertTrue(checker.gate_failed(changed))
        for field, value in (('kind', 'other'), ('arch', 'x86_64')):
            changed = json.loads(json.dumps(host))
            changed['system'][field] = value
            self.assertTrue(checker.gate_failed(changed))

    def test_invocation_failure_leaves_stopped_steps(self):
        spec = importlib.util.spec_from_file_location('outcomes', SCRIPTS / 'check-case-outcomes.py')
        outcomes = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(outcomes)
        host = json.loads((KIT / 'cases/case-179/case.json').read_text())['input']['host']
        self.assertFalse(checker.gate_failed(host))
        self.assertFalse(host['confinement']['applied'])
        # QO1 serves a first step; QA7 decides a later, unrun step.
        discovery_pre = {'probe': 'discovery', 'earlier': [], 'words': []}
        discovery_subject = {'binary': 'tool', 'declared_count': 0, 'commands': []}
        self.assertEqual(outcomes.derive_all(discovery_pre, discovery_subject, {}, host, {}, (None, False, False), None),
                         (('not_observed', 'network_unverifiable', None), None))
        pre = {'probe': None, 'earlier': [], 'words': []}
        subject = {'binary': 'tool', 'seed': 'seed', 'store': None, 'commands': []}
        self.assertEqual(outcomes.derive_all(pre, subject, {}, host, {}, (None, False, False), None),
                         (('not_observed', 'network_unverifiable', None), None))
        pre['earlier'] = ['first']
        previous = {'first': (('not_observed', 'network_unverifiable', None), None)}
        self.assertEqual(outcomes.derive_all(pre, subject, {}, host, previous, (None, False, False), None),
                         (('not_observed', 'earlier_step_failed', None), None))

        previous['first'] = (('held', None, None), None)
        self.assertEqual(outcomes.derive_all(pre, subject, {}, host, previous, (None, False, False), None),
                         (('not_observed', 'network_unverifiable', None), None))

    def test_invocation_free_checks(self):
        spec = importlib.util.spec_from_file_location('outcomes', SCRIPTS / 'check-case-outcomes.py')
        outcomes = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(outcomes)
        host = json.loads((KIT / 'cases/case-179/case.json').read_text())['input']['host']
        subject = {'binary': 'tool', 'seed': None, 'store': None, 'secret': None, 'commands': []}
        for probe, words, missing, reason in (
                ('byte_bound', None, False, 'empty_target'),
                ('byte_bound', [], True, 'placeholder_unfilled'),
                ('byte_bound', [], False, 'precondition_unmet'),
                ('planted_secret', None, False, 'input_missing')):
            with self.subTest(reason=reason):
                current = dict(subject)
                if missing:
                    current['binary'] = {'placeholder': 'binary'}
                pre = {'probe': probe, 'words': words, 'earlier': []}
                self.assertEqual(outcomes.derive_all(pre, current, {}, host, {},
                    (None, reason == 'precondition_unmet', False), None),
                    (('not_observed', reason, None), None))

    def test_measured_check_after_variant_failure(self):
        with tempfile.TemporaryDirectory(prefix='pql-gate-control-') as temporary:
            root = Path(temporary)
            case = json.loads((KIT / 'cases/case-170/case.json').read_text())
            host = case['input']['host']
            self.assertTrue(any(not v['applied'] for v in host['variants'].values()))
            directory = root / 'cases/case-170'
            shutil.copytree(KIT / 'cases/case-170', directory)
            shutil.copytree(KIT / 'behaviour', root / 'behaviour')
            shutil.copytree(KIT / 'subjects' / case['input']['form'], root / 'subjects' / case['input']['form'])
            def run():
                return subprocess.run(['python3', '-I', '-B', str(SCRIPTS / 'check-case-outcomes.py'), str(root), str(root / 'cases')], capture_output=True, text=True, check=False)
            positive = run()
            self.assertEqual(positive.returncode, 0, positive.stdout + positive.stderr)
            record_path = directory / 'input.json'
            record = json.loads(record_path.read_text())
            evidence = record['evidence'][0]
            self.assertEqual(evidence['reason'], 'network_unverifiable')
            evidence.update(outcome='held', reason=None, failure_kind=None)
            record_path.write_text(json.dumps(record))
            planted = run()
            self.assertEqual(planted.returncode, 1, planted.stdout + planted.stderr)
            expected = ("case-170 check " + evidence['check_id'] +
                        ": stated ('held', None, None); recording says ('not_observed', 'network_unverifiable', None)\n" +
                        positive.stdout.replace('0 outcome disagreements', '1 outcome disagreements'))
            self.assertEqual(planted.stdout, expected)
            self.assertEqual(planted.stderr, '')



if __name__ == '__main__':
    unittest.main()
