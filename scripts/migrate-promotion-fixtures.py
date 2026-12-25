"""Rebuild the draft promotion fixtures from the sealed predecessor's trees."""
import argparse
import hashlib
import re
import shutil
from pathlib import Path


def migrate(predecessor, kit):
    source_promotions = predecessor / 'promotions'
    old_version = predecessor.name.removeprefix('conformance-collection-')
    new_version = kit.name.removeprefix('conformance-collection-')
    target = kit / 'promotions'
    manifest_path = Path('trees/base/docs/specs') / predecessor.name / 'suite/manifest.json'
    manifest = (source_promotions / manifest_path).read_bytes()
    old_digest = hashlib.sha256(manifest).hexdigest().encode()
    new_digest = hashlib.sha256(manifest.replace(predecessor.name.encode(), kit.name.encode())).hexdigest().encode()
    for source in sorted(source_promotions.rglob('*')):
        if not source.is_file():
            continue
        name = source.relative_to(source_promotions).as_posix()
        destination = target / name.replace(predecessor.name, kit.name)
        destination.parent.mkdir(parents=True, exist_ok=True)
        raw = source.read_bytes().replace(predecessor.name.encode(), kit.name.encode())
        raw = re.sub(rb'("spec_version"\s*:\s*")' + re.escape(old_version.encode()) + rb'(")',
                     lambda match: match[1] + new_version.encode() + match[2], raw)
        raw = raw.replace(old_digest, new_digest)
        destination.write_bytes(raw)
        destination.chmod(source.stat().st_mode & 0o777)
    for tree in (target / 'trees/base', target / 'provenance-tag-order/base'):
        folder = tree / 'docs/specs' / kit.name
        for source in sorted((kit / 'schema').glob('*.json')):
            shutil.copyfile(source, folder / 'schema' / source.name)
        (folder / 'KIT.sha256').write_text(''.join(
            hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(folder).as_posix() + '\n'
            for p in sorted(folder.rglob('*')) if p.is_file() and p.name != 'KIT.sha256'))
    # Only the copied predecessor paths are retired; nothing outside these
    # declared fixture trees is removed.
    for path in sorted(target.rglob(predecessor.name)):
        shutil.rmtree(path)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--predecessor', required=True, type=Path)
    parser.add_argument('--target', required=True, type=Path)
    args = parser.parse_args()
    migrate(args.predecessor, args.target)
