"""Exercise current judge checks with the prepared offline uv dependencies."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent


class CurrentJudgeControls(unittest.TestCase):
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

    def test_current_judge_kit_checks_schemas(self):
        text = (SCRIPTS.parent / 'check.sh').read_text()
        functions = text[text.index('check_current_judge_kit() {'):text.index('check_current_judge_cases() {')]
        with tempfile.TemporaryDirectory(prefix='pql-current-kit-') as temporary:
            root = Path(temporary)
            kit = root / 'docs/specs/judge'
            shutil.copytree(SCRIPTS.parent / 'docs/specs/judge', kit)
            shutil.copytree(SCRIPTS, root / 'scripts', ignore=shutil.ignore_patterns('__pycache__'))
            subprocess.run(['git', '-C', str(root), 'init', '-q'], check=True)
            subprocess.run(['git', '-C', str(root), 'add', 'docs/specs/judge'], check=True)
            command = functions + '\nstep() { :; }; need() { command -v "$1" >/dev/null; }; check_current_judge_kit'
            def run():
                return subprocess.run(['bash', '-euo', 'pipefail', '-c', command], cwd=root,
                    env=dict(os.environ, ROOT=str(root)), capture_output=True, text=True, check=False)
            positive = run()
            self.assertEqual(positive.returncode, 0, positive.stdout + positive.stderr)
            (kit / 'examples/case-01.input.json').write_text('{}')
            # Stage the defect so integrity passes and schemas alone refuse it.
            subprocess.run(['git', '-C', str(root), 'add', 'docs/specs/judge'], check=True)
            negative = run()
            self.assertNotEqual(negative.returncode, 0, negative.stdout + negative.stderr)
            self.assertIn('ValidationError', negative.stderr)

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
            self.assertIn("test -tags judge_1_1 -run ^TestJudgeSelectedVersion$ -count=1 ./cmd/pql", result.stdout)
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


if __name__ == "__main__":
    unittest.main()
