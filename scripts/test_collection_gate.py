"""Plant a measured check behind a failed 1.1 gate."""
import hashlib
import importlib.util
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

SCRIPTS = Path(__file__).resolve().parent
KIT = SCRIPTS.parent / (SCRIPTS / 'kitpath.txt').read_text().strip()
spec = importlib.util.spec_from_file_location('case_ids', SCRIPTS / 'check-case-ids.py')
checker = importlib.util.module_from_spec(spec)
spec.loader.exec_module(checker)


class GateControls(unittest.TestCase):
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
