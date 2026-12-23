"""Required invocation coverage is independent of recording agreement."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SPEC = importlib.util.spec_from_file_location("check_behaviour", Path(__file__).with_name("check-behaviour.py"))
CHECKER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(CHECKER)


class RequiredKeysTest(unittest.TestCase):
    def test_required_invocation(self):
        source = Path(__file__).resolve().parents[1] / "docs/specs/conformance-collection-1.3"
        recording = json.loads((source / "behaviour/known-good.json").read_text())
        required = {"known-good": [entry["key"] for entry in recording["invocations"]]}
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "schema").mkdir()
            (root / "behaviour").mkdir()
            (root / "schema/behaviour.schema.json").write_bytes((source / "schema/behaviour.schema.json").read_bytes())
            target = root / "behaviour/known-good.json"
            target.write_text(json.dumps(recording))
            CHECKER.check(root, required)
            missing = recording["invocations"].pop()["key"]
            target.write_text(json.dumps(recording))
            with self.assertRaisesRegex(ValueError, "missing required invocation") as caught:
                CHECKER.check(root, required)
            self.assertIn(json.dumps(missing, sort_keys=True, separators=(",", ":")), str(caught.exception))
            target.unlink()
            with self.assertRaisesRegex(ValueError, "missing required invocation"):
                CHECKER.check(root, required)


if __name__ == "__main__":
    unittest.main()
