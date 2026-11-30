"""Plant a measured check behind a failed 1.1 gate."""
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent
KIT = SCRIPTS.parent / 'docs/specs/conformance-collection-1.1'
spec = importlib.util.spec_from_file_location('case_ids', SCRIPTS / 'check-case-ids.py')
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class GateControls(unittest.TestCase):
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
