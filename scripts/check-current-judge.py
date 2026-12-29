"""Validate the current judge's tracked file set or its schema examples."""
import argparse
import json
import os
from pathlib import Path
import stat
import subprocess
import sys


def integrity(root):
    if not root.is_dir() or root.is_symlink():
        raise ValueError('current judge must be a regular directory')
    repository = Path(subprocess.check_output(
        ['git', '-C', str(root), 'rev-parse', '--show-toplevel'], text=True).strip())
    relative = root.resolve().relative_to(repository.resolve()).as_posix()
    entries = subprocess.check_output(
        ['git', '-C', str(repository), 'ls-files', '--stage', '-z', '--', relative])
    expected = {}
    for entry in entries.split(b'\0'):
        if not entry:
            continue
        metadata, name = entry.split(b'\t', 1)
        mode, digest, stage = metadata.split()
        if stage != b'0' or mode not in (b'100644', b'100755'):
            raise ValueError('index entry is not a regular unconflicted file: ' + os.fsdecode(name))
        expected[os.fsdecode(name)[len(relative) + 1:]] = digest
    if not expected:
        raise ValueError('current judge has no tracked files')
    actual = set()
    for directory, directories, files in os.walk(root, followlinks=False):
        parent = Path(directory)
        for name in directories + files:
            entry = parent / name
            mode = entry.lstat().st_mode
            if stat.S_ISDIR(mode):
                if not any(entry.iterdir()):
                    raise ValueError('empty directory: ' + str(entry))
            elif stat.S_ISREG(mode):
                actual.add(entry.relative_to(root).as_posix())
            else:
                raise ValueError('not regular: ' + str(entry))
    if actual != expected.keys():
        raise ValueError(f'untracked files: {sorted(actual - expected.keys())}; missing files: {sorted(expected.keys() - actual)}')
    for name, digest in expected.items():
        actual_digest = subprocess.check_output(
            ['git', '-C', str(repository), 'hash-object', '--no-filters', '--', str(root / name)]).strip()
        if actual_digest != digest:
            raise ValueError('changed from index: ' + name)
    if 'CASES.md' not in actual:
        raise ValueError('missing CASES.md')


def schemas(root):
    import jsonschema
    validators = {}
    for kind in ('input', 'output'):
        schema = json.loads((root / f'schema/judge-{kind}.schema.json').read_text())
        jsonschema.Draft202012Validator.check_schema(schema)
        validators[kind] = jsonschema.Draft202012Validator(schema)
    examples = sorted((root / 'examples').glob('*.json'))
    if not examples:
        raise ValueError('no schema examples')
    for example in examples:
        if example.name.endswith('.input.json'):
            kind = 'input'
        elif example.name.endswith('.expected.json'):
            kind = 'output'
        else:
            raise ValueError('unknown example: ' + example.name)
        validators[kind].validate(json.loads(example.read_text()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('root', type=Path)
    parser.add_argument('--schemas', action='store_true')
    args = parser.parse_args()
    try:
        if args.schemas:
            schemas(args.root)
        else:
            integrity(args.root.absolute())
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        print('current judge refused: ' + str(exc), file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
