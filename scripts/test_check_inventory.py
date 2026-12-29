"""Exercise the inventory CLI with independent case files and summary mutations."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).with_name('check-inventory.py')


class InventoryTests(unittest.TestCase):
    def test_inventory_controls(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            cases = root / 'docs/specs/conformance/cases'
            for name, mode in [('renamed-a', 'offline'), ('b', 'offline'), ('c', 'offline'), ('live', 'live')]:
                directory = cases / name
                directory.mkdir(parents=True)
                (directory / 'case.json').write_text(json.dumps({'input': {'mode': mode}}))
            original = [{'part': 1, 'parts': 2, 'evaluated_ids': ['renamed-a', 'c']},
                        {'part': 2, 'parts': 2, 'evaluated_ids': ['b']}]
            def run(rows):
                paths = []
                for n, row in enumerate(rows):
                    path = root / f'summary-{n}.json'
                    path.write_text(row if isinstance(row, str) else json.dumps(row))
                    paths.append(str(path))
                return subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), '--root', str(root), *paths],
                                      capture_output=True, text=True)
            self.assertEqual(run(original).returncode, 0)
            mutations = {
                'missing part': [{'part': 1, 'parts': 2, 'evaluated_ids': ['renamed-a', 'b', 'c']}],
                'duplicate part': [original[0], dict(original[1], part=1)],
                'different totals': [original[0], dict(original[1], parts=3)],
                'extra part': [*original, {'part': 3, 'parts': 2, 'evaluated_ids': ['b']}],
                'missing id': [dict(original[0], evaluated_ids=['renamed-a']), original[1]],
                'empty ids': [original[0], dict(original[1], evaluated_ids=[])],
                'extra id': [original[0], dict(original[1], evaluated_ids=['b', 'extra'])],
                'repeated id': [original[0], dict(original[1], evaluated_ids=['b', 'renamed-a'])],
                'repeat within part': [dict(original[0], evaluated_ids=['renamed-a', 'renamed-a']), original[1]],
                'malformed': [*original, '{'],
                'empty': [*original, ''],
                'wrong type': [*original, []],
                'boolean part': [dict(original[0], part=True), original[1]],
                'no summaries': [],
            }
            for name, rows in mutations.items():
                with self.subTest(name=name):
                    self.assertNotEqual(run(rows).returncode, 0)
            missing = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), '--root', str(root), str(root / 'absent')], capture_output=True)
            self.assertNotEqual(missing.returncode, 0)
            (cases / 'b/case.json').write_text('{}')
            self.assertNotEqual(run(original).returncode, 0)

    def test_empty_disk(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / 'docs/specs/conformance/cases').mkdir(parents=True)
            summary = root / 'empty.json'
            summary.write_text('{"part":1,"parts":1,"evaluated_ids":[]}')
            result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), '--root', str(root), str(summary)], capture_output=True)
            self.assertNotEqual(result.returncode, 0)


if __name__ == '__main__':
    unittest.main()
