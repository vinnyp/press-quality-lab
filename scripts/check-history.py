#!/usr/bin/env python3
"""Verify the archive index from git objects without restoring a checkout."""
import hashlib
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys


class NotEvaluated(ValueError):
    """Required history could not be read."""


def git(root, *args):
    result = subprocess.run(['git', '-C', str(root), *args], capture_output=True)
    if result.returncode:
        raise NotEvaluated('could not evaluate: git ' + args[0] + ': ' + result.stderr.decode().strip())
    return result.stdout


def parse(text):
    commits = re.findall(r'The commit `([0-9a-f]{40})`', text)
    if len(commits) != 1:
        raise ValueError('history must name one archive commit')
    rows = []
    for line in text.splitlines():
        if not line.startswith('|'):
            continue
        if line == '| Folder | Sealed on `main` by | Git tree | SHA-256 of its `KIT.sha256` |' or re.fullmatch(r'\|(?:-+\|){4}', line):
            continue
        fields = re.fullmatch(r'\| `(docs/specs/(?:judge|conformance-collection|steering-collection)-[0-9]+\.[0-9]+/)` \| `([0-9a-f]{40})` \| `([0-9a-f]{40})` \| `([0-9a-f]{64})` \|', line)
        if not fields:
            raise ValueError('malformed history row: ' + line)
        rows.append(fields.groups())
    if len(rows) != 10 or len({row[0] for row in rows}) != 10:
        raise ValueError('history must list ten distinct folders; got ' + str(len(rows)))
    return commits[0], rows


def verify_tree(root, commit, folder, digest):
    manifest = git(root, 'show', commit + ':' + folder + 'KIT.sha256')
    if hashlib.sha256(manifest).hexdigest() != digest:
        raise ValueError(folder + ': KIT.sha256 digest differs at ' + commit)
    expected = {}
    for line in manifest.decode('utf-8').splitlines():
        match = re.fullmatch(r'([0-9a-f]{64}) [ *](.+)', line)
        if not match:
            raise ValueError(folder + ': invalid manifest entry')
        checksum, name = match.groups()
        path = PurePosixPath(name)
        if path.is_absolute() or '..' in path.parts or str(path) != name or name in expected or name == 'KIT.sha256':
            raise ValueError(folder + ': invalid or duplicate manifest path: ' + name)
        expected[name] = checksum
    if not expected:
        raise ValueError(folder + ': empty manifest')
    actual = {}
    entries = []
    for entry in git(root, 'ls-tree', '-rz', commit + ':' + folder.rstrip('/')).split(b'\0'):
        if not entry:
            continue
        metadata, raw_name = entry.split(b'\t', 1)
        mode, kind, oid = metadata.split()
        name = raw_name.decode('utf-8')
        if mode not in (b'100644', b'100755') or kind != b'blob':
            raise ValueError(folder + ': not a regular file: ' + name)
        if name != 'KIT.sha256':
            entries.append((name, oid))
    # Batch blob reads avoid one git process for each of the archive's files.
    result = subprocess.run(['git', '-C', str(root), 'cat-file', '--batch'],
                            input=b''.join(oid + b'\n' for _, oid in entries), capture_output=True)
    if result.returncode:
        raise NotEvaluated('could not evaluate: git cat-file --batch')
    offset = 0
    for name, oid in entries:
        end = result.stdout.find(b'\n', offset)
        header = result.stdout[offset:end].split()
        if len(header) != 3 or header[:2] != [oid, b'blob']:
            raise NotEvaluated('could not evaluate: missing blob for ' + folder + name)
        size = int(header[2])
        offset = end + 1
        payload = result.stdout[offset:offset + size]
        if len(payload) != size or result.stdout[offset + size:offset + size + 1] != b'\n':
            raise NotEvaluated('could not evaluate: truncated blob for ' + folder + name)
        actual[name] = hashlib.sha256(payload).hexdigest()
        offset += size + 1
    if offset != len(result.stdout):
        raise NotEvaluated('could not evaluate: unexpected git batch output')
    if actual != expected:
        raise ValueError(folder + ': tree files differ from KIT.sha256 at ' + commit)


def check(root, text):
    archive, rows = parse(text)
    if git(root, 'rev-parse', '--is-shallow-repository').strip() != b'false':
        raise NotEvaluated('could not evaluate: full history is required')
    for commit in {archive} | {row[1] for row in rows}:
        git(root, 'cat-file', '-e', commit + '^{commit}')
    for folder, seal, tree, digest in rows:
        result = subprocess.run(['git', '-C', str(root), 'merge-base', '--is-ancestor', seal, archive], capture_output=True)
        if result.returncode == 1:
            raise ValueError(folder + ': sealing commit is not an ancestor of archive commit')
        if result.returncode:
            raise NotEvaluated('could not evaluate: ancestry of ' + seal)
        actual = git(root, 'rev-parse', archive + ':' + folder.rstrip('/')).decode().strip()
        if actual != tree:
            raise ValueError(folder + ': git tree differs')
        for commit in dict.fromkeys((seal, archive)):
            verify_tree(root, commit, folder, digest)
    return len(rows)


def main():
    root = Path(__file__).resolve().parents[1]
    count = check(root, (root / 'docs/specs/history.md').read_text())
    print('history: verified ' + str(count) + ' sealed folders from git objects')


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, UnicodeError) as error:
        sys.exit(str(error))
