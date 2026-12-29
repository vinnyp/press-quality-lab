"""Check the schema mutation generator's two forbidden-property forms."""
import importlib.util
from pathlib import Path
import unittest

SPEC = importlib.util.spec_from_file_location('conformance_common',
    Path(__file__).resolve().parents[1] / 'docs/specs/conformance/common.py')
COMMON = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(COMMON)


class ForbiddenMemberControls(unittest.TestCase):
    def test_every_forbidden_form_is_mutated(self):
        constraints = [({'properties': {'standing': {'not': {}}, 'steering': False,
                                        'nullable': {'type': 'null'},
                                        'not_string': {'not': {'type': 'string'}},
                                        'open': {}}}, None),
                       ({'properties': {'standing': {'not': {}}, 'other': False}}, None),
                       (True, None)]
        self.assertEqual(COMMON.forbidden_members(constraints), {'standing', 'steering', 'other'})


if __name__ == '__main__':
    unittest.main()
