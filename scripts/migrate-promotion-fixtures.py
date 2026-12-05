"""Rebuild the draft promotion fixtures from the sealed predecessor's trees."""
import hashlib
from pathlib import Path
import shutil
import re

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / 'docs/specs/conformance-collection-1.1/promotions'
KIT = ROOT / 'docs/specs/conformance-collection-1.2'


def migrate():
    target = KIT / 'promotions'
    for source in sorted(SOURCE.rglob('*')):
        if not source.is_file():
            continue
        name = source.relative_to(SOURCE).as_posix()
        destination = target / name.replace('conformance-collection-1.1', KIT.name)
        destination.parent.mkdir(parents=True, exist_ok=True)
        raw = source.read_bytes().replace(b'conformance-collection-1.1', KIT.name.encode())
        raw = re.sub(rb'("spec_version"\s*:\s*")1\.1(")', rb'\g<1>1.2\2', raw)
        destination.write_bytes(raw)
        destination.chmod(source.stat().st_mode & 0o777)
    for tree in (target / 'trees/base', target / 'provenance-tag-order/base'):
        folder = tree / 'docs/specs' / KIT.name
        for source in sorted((KIT / 'schema').glob('*.json')):
            shutil.copyfile(source, folder / 'schema' / source.name)
        (folder / 'KIT.sha256').write_text(''.join(
            hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(folder).as_posix() + '\n'
            for p in sorted(folder.rglob('*')) if p.is_file() and p.name != 'KIT.sha256'))
    # Only the copied predecessor paths are retired; nothing outside these
    # declared fixture trees is removed.
    for path in sorted(target.rglob('conformance-collection-1.1')):
        shutil.rmtree(path)


if __name__ == '__main__':
    migrate()
