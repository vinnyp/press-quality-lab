#!/usr/bin/env python3
"""Report specification changes using committed git objects only."""
import argparse
import json
import re
import subprocess
import sys

# PR2 first changed the judge in 5ca6e942 (#103). Its main parent is the
# last pre-PR2 tree, before any of this plan's specification changes.
PRE_PR2 = '194a519d3dab824baa30b935b03f6cb11ad587a7'
OLD_FOLDERS = {
    'judge': 'judge-1.0',
    'conformance': 'conformance-collection-1.5',
    'steering': 'steering-collection-1.2',
}
LIMITS = ('This report compares numbered rule blocks, case ids and expected '
          'results, changed case inputs, recording file bytes, and removed or '
          'newly waived mistakes. '
          'It does not judge correctness, run cases or mistakes, compare engine '
          'code, or cover unnumbered prose, schemas, added cases, added recordings '
          'and other mistake edits. Whitespace and line wrapping in rule text '
          'are ignored; wording changes are retained. Only committed objects '
          'are read, never working-tree contents.')
RULE = re.compile(r'^\s*[-*]\s+\*\*([A-Z]+[0-9]+[a-z]*)[.:]')
RANGE = re.compile(r'([A-Z]+)([0-9]+)([a-z]*)\s*(?:to|through|[-–—])\s*([A-Z]+)?([0-9]+)([a-z]*)')


class CannotCompare(Exception):
    """Missing or unreadable evidence must never look like no changes."""


def git(*args, data=None):
    proc = subprocess.run(['git', *args], input=data, stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE, check=False)
    if proc.returncode:
        raise CannotCompare('git could not read ' + ' '.join(args[:3]) +
                            '; fetch the compared commits and tags from origin '
                            '(git fetch --unshallow origin if shallow; '
                            'git fetch origin --tags otherwise)')
    return proc.stdout


def commit(ref):
    return git('rev-parse', '--verify', ref + '^{commit}').decode().strip()


class Tree:
    def __init__(self, revision):
        self.commit = commit(revision)
        self.files = {}
        self.paths = set()
        for entry in git('ls-tree', '-rtz', self.commit, '--', 'docs/specs').split(b'\0'):
            if not entry:
                continue
            info, path = entry.split(b'\t', 1)
            mode, kind, oid = info.decode().split()
            self.paths.add(path.decode())
            if kind == 'blob':
                self.files[path.decode()] = (mode, oid)
        # One cat-file process, rather than one process per case in large kits.
        wanted = [p for p in self.files if p.endswith('.md') or
                  p.endswith('/case.json') or '/mistakes/' in p or
                  p.endswith('.expected.json') or p.endswith('/expected.json') or
                  p in ('docs/specs/approved.json', 'docs/specs/waived-mistakes.json')]
        request = ''.join(self.files[p][1] + '\n' for p in wanted).encode()
        raw = git('cat-file', '--batch', data=request)
        self.blobs = {}
        pos = 0
        for path in wanted:
            end = raw.index(b'\n', pos)
            header = raw[pos:end].split()
            if len(header) != 3 or header[1] != b'blob':
                raise CannotCompare(f'{self.commit}:{path}: unreadable git blob')
            size = int(header[2])
            self.blobs[path] = raw[end + 1:end + 1 + size]
            pos = end + 2 + size

    def text(self, path):
        if path not in self.blobs or self.files[path][0] not in ('100644', '100755'):
            raise CannotCompare(f'{self.commit}:{path}: missing or unreadable file')
        try:
            return self.blobs[path].decode('utf-8')
        except UnicodeError as exc:
            raise CannotCompare(f'{self.commit}:{path}: not UTF-8') from exc

    def document(self, path):
        try:
            return json.loads(self.text(path))
        except ValueError as exc:
            raise CannotCompare(f'{self.commit}:{path}: invalid JSON') from exc

    def folder(self, spec):
        for name in (spec, OLD_FOLDERS[spec]):
            prefix = 'docs/specs/' + name + '/'
            if any(p.startswith(prefix) for p in self.files):
                return prefix
        raise CannotCompare(f'{self.commit}: missing {spec} specification; fetch its complete commit')


def rule_texts(tree, prefix):
    blocks = {}
    for path in sorted(tree.files):
        if not path.startswith(prefix) or '/' in path[len(prefix):] or not path.endswith('.md'):
            continue
        if path.rsplit('/', 1)[1] in ('CHANGES.md', 'CASES.md', 'README.md'):
            continue
        current, lines = None, []
        def save():
            if current:
                blocks.setdefault(current, []).append(' '.join(' '.join(lines).split()))
        for line in tree.text(path).splitlines():
            match = RULE.match(line)
            if match or line.startswith('#'):
                save()
                current = match[1] if match else None
                lines = []
            if current:
                lines.append(line)
        save()
    # Locations are not identity: moving a block within a spec changes nothing.
    return {key: sorted(value) for key, value in blocks.items()}


def expectations(value):
    """Read the result positions used by the three case runners.

    Judge and conformance use expect; conformance also uses live_expect.
    Steering uses each step's expect and the independent literal claims.
    Input objects may themselves contain an expected member: it is input.
    """
    result = {key: value[key] for key in ('expect', 'live_expect', 'claims') if key in value}
    if 'steps' in value:
        result['steps'] = [expectations(step) for step in value['steps']]
    return result


def case_inputs(value):
    result = {key: item for key, item in value.items()
              if key not in ('expect', 'live_expect', 'claims', 'steps')}
    if 'steps' in value:
        result['steps'] = [case_inputs(step) for step in value['steps']]
    return result


def cases(tree, prefix):
    result, folders = {}, {}
    # Index once: walking the complete tree for each case makes large kits slow.
    for path, entry in tree.files.items():
        if path.startswith(prefix + 'cases/'):
            relative = path[len(prefix + 'cases/'):]
            folder, separator, filename = relative.partition('/')
            if separator:
                folders.setdefault(folder, {})[filename] = (path, entry)
    for files in folders.values():
        if 'case.json' not in files:
            continue
        path, _ = files['case.json']
        value = tree.document(path)
        ident = value['id']
        if ident in result:
            raise CannotCompare(f'{tree.commit}: duplicate case id {ident}')
        extra, inputs = {}, {}
        for filename, (path, entry) in files.items():
            if filename == 'case.json':
                continue
            if (filename == 'expected.json' or filename.endswith('/expected.json') or
                    filename.endswith('.expected.json')):
                extra[filename] = tree.document(path)
            else:
                inputs[filename] = entry
        result[ident] = ((expectations(value), extra), (case_inputs(value), inputs))
    return result


def mistakes(tree, prefix):
    result = {}
    for path in sorted(tree.files):
        if path.startswith(prefix + 'mistakes/') and path.endswith('.json'):
            value = tree.document(path)
            ident = value['id']
            if ident in result:
                raise CannotCompare(f'{tree.commit}: duplicate mistake id {ident}')
            result[ident] = value
    return result


def waivers(tree):
    path = 'docs/specs/waived-mistakes.json'
    if path not in tree.paths:
        return {}
    value = tree.document(path)
    if not isinstance(value, dict) or any(not isinstance(reason, str) or not reason.strip()
                                          for reason in value.values()):
        raise CannotCompare(f'{tree.commit}:{path}: expected an object of ids to nonempty reasons')
    return value


def row_has_rule(cell, rule):
    if re.search(r'(?<![a-zA-Z0-9_])' + re.escape(rule) + r'(?![a-zA-Z0-9_])', cell):
        return True
    parts = re.fullmatch(r'([A-Z]+)([0-9]+)([a-z]*)', rule)
    for span in RANGE.finditer(cell):
        first_prefix, first, first_suffix, last_prefix, last, last_suffix = span.groups()
        if parts[1] == first_prefix and last_prefix in (None, first_prefix):
            if (int(first), first_suffix) <= (int(parts[2]), parts[3]) <= (int(last), last_suffix):
                return True
    return False


def change_rows(text):
    rows, headers = [], None
    for line in text.splitlines():
        if not line.startswith('|'):
            headers = None
            continue
        cells = [cell.strip() for cell in line.strip().strip('|').split('|')]
        if all(re.fullmatch(r'[-: ]+', cell) for cell in cells):
            continue
        if 'rule' in [cell.lower() for cell in cells]:
            headers = [cell.lower() for cell in cells]
        elif headers:
            rows.append(dict(zip(headers, cells + [''] * max(0, len(headers) - len(cells)))))
    return rows


def reason(cell):
    return bool(re.search(r'\bnone:\s*\S', cell, re.I))


def compare(base, head):
    specs, errors = {}, []
    old_waivers, new_waivers = waivers(base), waivers(head)
    for name in OLD_FOLDERS:
        old, new = base.folder(name), head.folder(name)
        change_path = new + 'CHANGES.md'
        old_rows = change_rows(base.text(change_path)) if change_path in base.paths else []
        rows = [row for row in change_rows(head.text(change_path)) if row not in old_rows]
        before, after = rule_texts(base, old), rule_texts(head, new)
        changed = sorted(k for k in before.keys() & after.keys() if before[k] != after[k])
        added, removed = sorted(after.keys() - before.keys()), sorted(before.keys() - after.keys())
        old_cases, new_cases = cases(base, old), cases(head, new)
        old_mistakes, new_mistakes = mistakes(base, old), mistakes(head, new)
        def recordings(tree, folder):
            return {p[len(folder):]: entry[1] for p, entry in tree.files.items()
                    if p.startswith(folder + 'recordings/')}
        old_records, new_records = recordings(base, old), recordings(head, new)
        specs[name] = {
            'rules_changed': changed, 'rules_added': added, 'rules_removed': removed,
            'cases_removed': sorted(old_cases.keys() - new_cases.keys()),
            'expectations_changed': sorted(k for k in old_cases.keys() & new_cases.keys()
                                           if old_cases[k][0] != new_cases[k][0]),
            'inputs_changed': sorted(k for k in old_cases.keys() & new_cases.keys()
                                     if old_cases[k][1] != new_cases[k][1]),
            'recordings_changed': sorted(k for k in old_records.keys() & new_records.keys()
                                        if old_records[k] != new_records[k]),
            'recordings_removed': sorted(old_records.keys() - new_records.keys()),
            'mistakes_removed': sorted(old_mistakes.keys() - new_mistakes.keys()),
            'mistakes_waived': sorted(new_mistakes.keys() & (new_waivers.keys() - old_waivers.keys())),
        }
        for rule in sorted(changed + added + removed):
            matching = [row for row in rows if row_has_rule(row.get('rule', ''), rule)]
            if not matching:
                errors.append(f'{name} {rule}: missing CHANGES.md row')
                continue
            def sufficient(row):
                if rule in removed and 'why' in row and 'seeded mistake' not in row:
                    return bool(row['why'])
                case, mistake = row.get('cases', ''), row.get('seeded mistake', '')
                return bool((case and not re.match(r'^none\b', case, re.I) or reason(case)) and
                            (reason(mistake) or any(re.search(r'(?<![\w-])' + re.escape(ident) + r'(?![\w-])', mistake)
                                                   for ident in new_mistakes)))
            if not any(sufficient(row) for row in matching):
                errors.append(f'{name} {rule}: CHANGES.md row needs a case or none: reason, '
                              'and a mistake id or none: reason')
    return {'base': base.commit, 'commit': head.commit, 'specifications': specs,
            'errors': errors, 'limitations': LIMITS}


def report(revision='HEAD', base_ref=None):
    if git('rev-parse', '--is-shallow-repository').strip() == b'true':
        raise CannotCompare('shallow checkout: fetch full history with git fetch --unshallow origin and tags with git fetch origin --tags')
    head = Tree(revision)
    if base_ref is None:
        approved = head.document('docs/specs/approved.json')
        if (not isinstance(approved, dict) or not isinstance(approved.get('approved'), list) or
                any(not isinstance(entry, dict) or not isinstance(entry.get('name'), str) or
                    not entry['name'].strip() for entry in approved['approved'])):
            raise CannotCompare('docs/specs/approved.json: expected an approved list of named sets')
        entries = approved['approved']
        base_ref = 'refs/tags/' + entries[-1]['name'] if entries else PRE_PR2
    return compare(Tree(base_ref), head)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('commit', nargs='?', default='HEAD')
    parser.add_argument('--base')
    parser.add_argument('--json', action='store_true')
    args = parser.parse_args()
    try:
        result = report(args.commit, args.base)
    except (CannotCompare, KeyError, TypeError, ValueError, OSError) as exc:
        message = 'Could not compare: ' + str(exc)
        if args.json:
            print(json.dumps({'error': message, 'limitations': LIMITS}))
        else:
            print(message, file=sys.stderr)
        return 2
    if args.json:
        print(json.dumps(result, indent=2))
    else:
        print(f"Comparing {result['base']} to {result['commit']}")
        for name, changes in result['specifications'].items():
            print(name + ':')
            if not any(changes.values()):
                print('  No changes in the reported categories.')
            for category, items in changes.items():
                if items:
                    print('  ' + category.replace('_', ' ') + ': ' + ', '.join(items))
        for error in result['errors']:
            print('ERROR: ' + error)
        print(LIMITS)
    return 1 if result['errors'] else 0


if __name__ == '__main__':
    sys.exit(main())
