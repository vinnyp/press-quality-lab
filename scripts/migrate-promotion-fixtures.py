"""Rebuild the draft promotion fixtures from the sealed predecessor's trees."""
import argparse
import hashlib
import re
import shutil
from pathlib import Path


def profile_digests(kit):
    """Render each variant from QH11 alone, following QR18's five steps."""
    text = (kit / 'confinement.md').read_text(encoding='utf-8')
    def block(after):
        return text.split(after, 1)[1].split('```', 2)[1].strip('\n')
    template = block('**QH11. A fixed template.**')
    process = block('  Computation block:')
    files = {'subject': block('  Subject file block:'),
             'computation': block('  Computation file block,')}
    result = {}
    for variant, target in (('subject', 'self'), ('computation', 'same-sandbox')):
        lines = []
        for line in template.splitlines():
            if line == '{{PROCESS_RULES}}':
                if variant == 'computation':
                    lines.extend(process.splitlines())
            elif line == '{{FILE_RULES}}':
                lines.extend(files[variant].splitlines())
            else:
                lines.append(line.replace('{{PROCESS_TARGET}}', target))
        result[variant] = hashlib.sha256(('\n'.join(lines) + '\n').encode('utf-8')).hexdigest()
    return result


def migrate(predecessor, kit):
    old_subject = profile_digests(predecessor)['subject'].encode()
    new_subject = profile_digests(kit)['subject'].encode()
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
        raw = raw.replace(old_digest, new_digest).replace(old_subject, new_subject)
        # These fixtures corrupt the first hex digit only. Move their suffix to
        # the target profile while preserving that same single digest fault.
        if old_subject != new_subject:
            def wrong_subject(match):
                first = match[2]
                if first == new_subject[:1]:
                    first = b'0' if new_subject[:1] != b'0' else b'1'
                return match[1] + first + new_subject[1:] + match[3]
            raw = re.sub(rb'("subject_profile_sha256"\s*:\s*")([0-9a-f])' + re.escape(old_subject[1:]) + rb'(")',
                         wrong_subject, raw)
        destination.write_bytes(raw)
        destination.chmod(source.stat().st_mode & 0o777)
    for tree in (target / 'trees/base', target / 'provenance-tag-order/base'):
        folder = tree / 'docs/specs' / kit.name
        for source in sorted((kit / 'schema').glob('*.json')):
            shutil.copyfile(source, folder / 'schema' / source.name)
        # The fixture gate is a digest-table excerpt. Keep that shape: full
        # prose contains fixture replacement markers that are data here.
        gate = kit / 'release-gate.md'
        rows = re.findall(r'^  \| (?:subject|computation) \|[^\n]*$', gate.read_text(), re.MULTILINE)
        if len(rows) != 2:
            raise ValueError('cannot find target QR18 digest rows')
        (folder / 'release-gate.md').write_text('\n'.join(rows) + '\n')
        for source in sorted(folder.glob('*.md')):
            if source.name != 'release-gate.md' and (kit / source.name).is_file():
                shutil.copyfile(kit / source.name, source)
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
