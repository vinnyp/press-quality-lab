"""Controls for the U9 judge-version-only expectation check."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location('judge_switch', Path(__file__).with_name('check-judge-switch.py'))
SWITCH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SWITCH)


class JudgeSwitchControls(unittest.TestCase):
    def test_only_output_versions_change(self):
        original = {'id': 'case-001', 'baseline': {'rulebook_version': '1.0'},
                    'expect': {'exit_code': 0, 'judge_output': {'rulebook_version': '1.0'}}}
        with tempfile.TemporaryDirectory(prefix='pql-judge-switch-') as temporary:
            root = Path(temporary)
            sealed = root / 'docs/specs/conformance-collection-1.5/cases/case-001/case.json'
            current = root / 'docs/specs/conformance/cases/case-001/case.json'
            for path in (sealed, current):
                path.parent.mkdir(parents=True)
            sealed.write_text(json.dumps(original))
            expected = copy.deepcopy(original)
            expected['expect']['judge_output']['rulebook_version'] = '1.1'
            current.write_text(json.dumps(expected))
            self.assertEqual(SWITCH.check(root), 1)
            for label in ('exit', 'baseline', 'verdict'):
                with self.subTest(label=label):
                    mutant = copy.deepcopy(expected)
                    if label == 'exit':
                        mutant['expect']['exit_code'] = 4
                    elif label == 'baseline':
                        mutant['baseline']['rulebook_version'] = '1.1'
                    else:
                        mutant['expect']['judge_output']['verdict'] = 'changed'
                    current.write_text(json.dumps(mutant))
                    with self.assertRaisesRegex(ValueError, 'changed beyond judge version'):
                        SWITCH.check(root)


if __name__ == '__main__':
    unittest.main()
