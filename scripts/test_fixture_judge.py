"""Frozen historical replies remain independent of runner-control mutations."""
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location('fixture_judge', Path(__file__).with_name('fixture_judge.py'))
FIXTURE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(FIXTURE)


class FixtureJudgeTests(unittest.TestCase):
    def test_reply_is_frozen_and_unknown_input_fails(self):
        with tempfile.TemporaryDirectory(prefix='pql-fixture-judge-') as temporary:
            root = Path(temporary)
            case = root / 'cases/case-001'
            case.mkdir(parents=True)
            request = {'required': [], 'evidence': []}
            output = {'rulebook_version': '1.0', 'exit_code': 4}
            document = {'kind': 'judge-checked', 'expect': {'exit_code': 4, 'judge_output': output}}
            (case / 'case.json').write_text(json.dumps(document))
            (case / 'input.json').write_text(json.dumps(request))
            table = root / 'replies.json'
            FIXTURE.freeze(root / 'cases', table)
            document['expect']['judge_output'] = {'changed': True}
            (case / 'case.json').write_text(json.dumps(document))
            result = subprocess.run([sys.executable, '-I', '-B', str(SPEC.origin), str(table)],
                                    input=json.dumps(request), capture_output=True, text=True, check=False)
            self.assertEqual(result.returncode, 4)
            self.assertEqual(json.loads(result.stdout), output)
            unknown = subprocess.run([sys.executable, '-I', '-B', str(SPEC.origin), str(table)],
                                     input='{}', capture_output=True, text=True, check=False)
            self.assertEqual(unknown.returncode, 70)
            self.assertEqual(unknown.stdout, '')
            duplicate = root / 'cases/case-002'
            duplicate.mkdir()
            document['expect']['judge_output'] = output
            (duplicate / 'case.json').write_text(json.dumps(document))
            (duplicate / 'input.json').write_text(json.dumps(request))
            with self.assertRaisesRegex(ValueError, 'conflicting replies'):
                FIXTURE.freeze(root / 'cases', table)
            with self.assertRaisesRegex(ValueError, 'no judge-checked replies'):
                FIXTURE.freeze(root / 'absent', table)


if __name__ == '__main__':
    unittest.main()
