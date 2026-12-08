"""Controls for blinded inputs and complete field comparison."""
import contextlib
import copy
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('blind', Path(__file__).with_name('blind-derive.py'))
blind = importlib.util.module_from_spec(spec)
spec.loader.exec_module(blind)


class BlindTests(unittest.TestCase):
    def test_packet_answers_absent(self):
        # Answers are tested at answer-bearing locations: numbers and words such
        # as counts and exit codes also legitimately occur in fixture inputs.
        for number in (182, 183, 194, 354, 441, 476, 570, 590):
            with self.subTest(number=number):
                directory = blind.KIT / 'cases' / f'case-{number}'
                packet = blind.packet(directory)
                case = blind.load(directory / 'case.json')
                self.assertEqual(packet['subject'], blind.load(directory / 'subject.json'))
                self.assertEqual(packet['input']['form'], case['input']['form'])
                self.assertIn('fixture', packet)
                self.assertIn('checks', packet)
                self.assertEqual(set(packet), {'case', 'input', 'subject', 'fixture',
                    'form_readme_row', 'form_readme_context', 'checks'} |
                    ({'recording_note'} if case['input']['live']['recording'] == 'twin' else
                     {'recording_files'} if case['input']['live']['recording'] else set()) |
                    ({'baseline'} if case['input']['baseline'] else set()))
                self.assertNotIn('plan', packet['input']['live'])
                self.assertNotIn('replay_twin', packet['input']['live'])
                for row in packet['checks']:
                    self.assertEqual(set(row), {'id', 'preimage'})
                    self.assertEqual(row['preimage'], blind.load(directory / 'preimages.json')[row['id']])
                if 'recording_files' in packet:
                    self.assertIn('outcomes.json', packet['recording_files'])
                self.assertEqual({r['id'] for r in packet['checks']},
                    {r['id'] for r in blind.load(directory / 'input.json')['required']}
                    if (directory / 'input.json').exists() else set())

    def test_answer_locations_do_not_flow_to_packet(self):
        directory = blind.KIT / 'cases/case-441'
        original = blind.load

        def planted(path):
            value = original(path)
            if path.name == 'case.json':
                value['expect']['exit_code'] = 987654321
                value['live_expect']['observed_calls'] = 987654322
                value['live_expect']['causes'] = [{'check_id': 'answer', 'cause': 'PRIVATE_CAUSE'}]
                value['expect']['report']['refusal'] = {'rule': 'PRIVATE_RULE', 'cause': 'PRIVATE_REFUSAL'}
            elif path.name == 'input.json':
                for evidence in value['evidence']:
                    evidence.update(outcome='PRIVATE_OUTCOME', reason='PRIVATE_REASON')
            return value

        with patch.object(blind, 'load', side_effect=planted):
            packet = blind.packet(directory)
        self.assertTrue(packet['checks'])
        self.assertIn('subject', packet)
        encoded = json.dumps(packet)
        for answer in ('987654321', '987654322', 'PRIVATE_CAUSE', 'PRIVATE_RULE',
                       'PRIVATE_REFUSAL', 'PRIVATE_OUTCOME', 'PRIVATE_REASON'):
            self.assertNotIn(answer, encoded)

    def test_switches(self):
        packet = blind.packet(blind.KIT / 'cases/case-590')
        expected = [{'match': {'cursor': '2', 'method': 'GET'}, 'skip': 12,
                     'first_n': 1, 'status': 503}]
        for resource in packet['fixture']['resources']:
            self.assertEqual(resource['switches']['fault_when'], expected)

    def test_output_directory_guard(self):
        with tempfile.TemporaryDirectory(prefix='pql-blind-destination-') as tmp:
            outside = Path(tmp) / 'packets'
            with patch('sys.argv', ['blind-derive.py', 'packets', '--out', str(outside),
                                    '--from', '194', '--to', '194']), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(blind.main(), 0)
            self.assertTrue((outside / 'case-194.json').exists())
            with patch('sys.argv', ['blind-derive.py', 'packets', '--out', str(blind.ROOT),
                                    '--from', '194', '--to', '194']), contextlib.redirect_stderr(io.StringIO()) as errors:
                self.assertEqual(blind.main(), 2)
            self.assertIn('packet directory must be outside the repository', errors.getvalue())

    def test_compare_fields_missing_and_extra(self):
        with tempfile.TemporaryDirectory(prefix='pql-blind-test-') as tmp:
            directory = Path(tmp)
            (directory / 'case.json').write_text(json.dumps({'id': 'case-999',
                'expect': {'exit_code': 70}, 'live_expect': {'refusal': None,
                'observed_calls': 9, 'causes': [{'check_id': 'abc', 'cause': 'relay_fault'}]}}))
            (directory / 'input.json').write_text(json.dumps({'evidence': [
                {'check_id': 'abc', 'outcome': 'not_observed', 'reason': 'harness_fault'}]}))
            (directory / 'preimages.json').write_text(json.dumps({'abc': {'family': 'bare'}}))
            answer = {'case': 'case-999', 'exit_code': 70, 'refusal': None,
                      'observed_calls': 9, 'checks': {'abc': {'outcome': 'not_observed',
                      'reason': 'harness_fault', 'cause': 'relay_fault'}}}
            path = directory / 'answers.jsonl'

            def run(value):
                path.write_text(json.dumps(value) + '\n' if value else '')
                output = io.StringIO()
                with patch.object(blind, 'cases', return_value={'case-999': directory}), contextlib.redirect_stdout(output):
                    code = blind.compare(path)
                return code, output.getvalue().splitlines()

            self.assertEqual(run(answer), (0, ['cases agreed: 1; cases differing: 0; checks differing by field: {"cause": 0, "outcome": 0, "reason": 0}']))
            for field in ('exit_code', 'refusal', 'observed_calls', 'outcome', 'reason', 'cause'):
                changed = copy.deepcopy(answer)
                target = changed if field in changed else changed['checks']['abc']
                target[field] = 'wrong'
                code, lines = run(changed)
                self.assertEqual(code, 1)
                self.assertEqual(len(lines), 2)
                self.assertIn(field + ': committed=', lines[0])
                if target is changed['checks']['abc']:
                    self.assertIn('"family": "bare"', lines[0])
            code, lines = run(None)
            self.assertEqual(code, 1)
            self.assertEqual(lines[0], 'case-999: not derived')
            changed = copy.deepcopy(answer)
            del changed['checks']['abc']['cause']
            self.assertEqual(run(changed)[0], 1)
            changed = copy.deepcopy(answer)
            changed['checks']['extra'] = dict(outcome='held', reason=None, cause=None)
            self.assertEqual(len(run(changed)[1]), 4)


if __name__ == '__main__':
    unittest.main()
