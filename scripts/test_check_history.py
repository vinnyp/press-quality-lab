"""Small object-only archive controls; never configure a shared repository."""
import hashlib
import importlib.util
from pathlib import Path
import subprocess
import shutil
import unittest

spec = importlib.util.spec_from_file_location('history', Path(__file__).with_name('check-history.py'))
history = importlib.util.module_from_spec(spec)
spec.loader.exec_module(history)


class HistoryTest(unittest.TestCase):
    def test_archive(self):
        root = Path(subprocess.check_output(['sh', '-c', 'set -eu; p=$(mktemp -d "${TMPDIR:-/tmp}/pql-history.XXXXXX"); test -n "$p"; printf "%s" "$p"'], text=True))
        self.addCleanup(shutil.rmtree, root)
        def git(*args):
            return subprocess.check_output(['git', '-C', str(root), '-c', 'user.name=Synthetic', '-c', 'user.email=fixture@users.noreply.github.com', *args], text=True).strip()
        git('init', '-q')
        folders = ['docs/specs/judge-' + str(i) + '.0/' for i in range(10)]
        checksum = hashlib.sha256(b'rules\n').hexdigest()
        manifest = checksum + '  rules.md\n'
        digest = hashlib.sha256(manifest.encode()).hexdigest()
        for folder in folders:
            target = root / folder
            target.mkdir(parents=True)
            (target / 'rules.md').write_bytes(b'rules\n')
            (target / 'KIT.sha256').write_text(manifest)
        git('add', '.')
        git('commit', '-qm', 'test: seal synthetic archive')
        seal = git('rev-parse', 'HEAD')
        (root / 'later').write_text('later')
        git('add', '.')
        git('commit', '-qm', 'test: synthetic archive tip')
        tip = git('rev-parse', 'HEAD')
        trees = [git('rev-parse', tip + ':' + folder.rstrip('/')) for folder in folders]
        def page(archive=tip, sealing=seal, tree=None, sha=digest, count=10):
            return 'The commit `' + archive + '`\n' + '\n'.join('| `' + folder + '` | `' + sealing + '` | `' + (tree or trees[i]) + '` | `' + sha + '` |' for i, folder in enumerate(folders[:count]))
        self.assertEqual(history.check(root, page()), 10)
        shallow = root / '.git/shallow'
        shallow.write_text(tip + '\n')
        try:
            with self.assertRaisesRegex(history.NotEvaluated, 'could not evaluate: full history is required'):
                history.check(root, page())
        finally:
            shallow.unlink()
        duplicate = page().splitlines()
        duplicate[-1] = duplicate[1]
        with self.assertRaisesRegex(ValueError, 'ten distinct folders'):
            history.check(root, '\n'.join(duplicate))
        with self.assertRaisesRegex(ValueError, 'malformed history row'):
            history.check(root, page().replace(' | `', ' | invalid `', 1))
        for count in (0, 9):
            with self.subTest(count=count), self.assertRaisesRegex(ValueError, 'ten distinct folders'):
                history.check(root, page(count=count))
        for data, message in [
            (page(archive=seal, sealing=tip), 'not an ancestor'),
            (page(tree='0' * 40), 'git tree differs'),
            (page(sha='0' * 64), 'KIT.sha256 digest differs'),
            (page(archive='0' * 40), 'could not evaluate'),
            (page(sealing='0' * 40), 'could not evaluate'),
        ]:
            with self.subTest(message=message), self.assertRaisesRegex(ValueError, message):
                history.check(root, data)
        with self.assertRaisesRegex(ValueError, 'malformed history row'):
            history.check(root, page() + '\n| extra unparsed row |')
        # Each commit changes one rule; tree and outer digest stay truthful.
        for fault in ('changed', 'unlisted', 'missing', 'duplicate', 'empty', 'symlink', 'seal_digest'):
            with self.subTest(fault=fault):
                target = root / folders[0]
                (target / 'rules.md').write_bytes(b'rules\n')
                (target / 'KIT.sha256').write_text(manifest)
                if (target / 'extra').exists():
                    (target / 'extra').unlink()
                if fault == 'changed':
                    (target / 'rules.md').write_bytes(b'wrong\n')
                elif fault == 'unlisted':
                    (target / 'extra').write_text('unlisted')
                elif fault == 'missing':
                    (target / 'rules.md').unlink()
                elif fault in ('duplicate', 'empty', 'seal_digest'):
                    (target / 'KIT.sha256').write_text(manifest * 2 if fault == 'duplicate' else '' if fault == 'empty' else manifest.replace('  ', ' *'))
                elif fault == 'symlink':
                    (target / 'rules.md').unlink()
                    (target / 'rules.md').symlink_to('KIT.sha256')
                git('add', '.')
                git('commit', '-qm', 'test: synthetic fault ' + fault)
                current = git('rev-parse', 'HEAD')
                changed_tree = git('rev-parse', current + ':' + folders[0].rstrip('/'))
                changed_digest = hashlib.sha256((target / 'KIT.sha256').read_bytes()).hexdigest()
                text = page(archive=current).replace(trees[0], changed_tree)
                # Only this row's outer digest changes. Other rows stay valid.
                lines = text.splitlines()
                lines[1] = lines[1].replace(digest, changed_digest)
                if fault != 'seal_digest':
                    with self.assertRaises(ValueError):
                        history.verify_tree(root, current, folders[0], changed_digest)
                with self.assertRaises(ValueError):
                    history.check(root, '\n'.join(lines))
                # Restore only fixture-owned files for the next independent fault.
                if (target / 'rules.md').is_symlink():
                    (target / 'rules.md').unlink()
                (target / 'rules.md').write_bytes(b'rules\n')
                (target / 'KIT.sha256').write_text(manifest)
                if (target / 'extra').exists():
                    (target / 'extra').unlink()
                git('add', '.')
                git('commit', '-qm', 'test: restore synthetic control')


if __name__ == '__main__':
    unittest.main()
