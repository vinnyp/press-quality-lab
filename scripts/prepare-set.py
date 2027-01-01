#!/usr/bin/env python3
"""Prepare a synthetic/private set for owner review; never pushes.

Decode at most 8 layers and 32 MiB per item (64 MiB total decoded output).
Search raw text and decoded forms. Names split across JSON fields are out of
scope. A dropped-only rule survives only if a base cases/ or mistakes/ JSON
object has it in a `rules` array; unreadable/non-JSON evidence cannot establish
survival and the rule is reported. This deliberately requires explicit evidence.
All report labels are ordinal: hostile paths and errors must not expose a name.
The report is private, but text from a matching item is omitted entirely.
Author/committer emails are recorded without the repository-content email ban
(the repository explicitly exempts those identities); deny and secret searches
still apply. SHA-256 fields are searched and decoded too; binary digest forms alone do not
need a doubtful entry when the key is sha256 or ends in _sha256 and the value
is 64 lowercase hex.
The file digest hashes sorted JSON tuples [path, mode, blob SHA-256], with a
deleted file represented by mode "deleted" and SHA-256 of empty bytes.
"""
import argparse
import base64
import binascii
import contextlib
import io
import hashlib
import html
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import tempfile
import urllib.parse
import zlib

DEPTH = 8
LIMIT = 32 * 1024 * 1024
TOTAL = 64 * 1024 * 1024
# Schema-defined encoded fields (recursive JSON objects):
# conformance/schema/behaviour.schema.json $defs.stream.kept: standard base64
# conformance/schema/recording-set.schema.json request/response.body:
#     standard base64 when sibling body_encoding == base64; utf8 otherwise.
ENCODED_FIELDS = {'kept': 'base64', 'body': 'body_encoding'}
HOME = re.compile(r'/Use[r]s/[^/\s]+|/ho[m]e/[^/\s]+|/roo[t](?:/|\b)|(?i:[A-Za-z]:(?:\\+|/)Use[r]s(?:\\+|/)[^\\/\s"]+)')
EMAIL = re.compile(r'(?<![A-Za-z0-9.!#$%&\x27*+/=?^_`{|}~-])[A-Za-z0-9.!#$%&\x27*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}')
ALLOWED = re.compile(r'(?:noreply@anthropic[.]com|[^@]+@users[.]noreply[.]github[.]com)\Z')
SPEC = importlib.util.spec_from_file_location('private_scan', Path(__file__).with_name('private-text-scan.py'))
SCAN = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SCAN)


class Refused(Exception):
    pass


class Parser(argparse.ArgumentParser):
    def error(self, message):
        raise Refused('invalid arguments')


def run(argv, **kwargs):
    return subprocess.run(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                          check=False, **kwargs)


def git(repo, *args):
    result = run(['git', '-C', str(repo), '-c', 'user.name=Synthetic',
                  '-c', 'user.email=synthetic@users.noreply.github.com', *args])
    if result.returncode:
        raise Refused('git operation failed')
    return result.stdout


def outside(path):
    """Check resolved ancestors, including bare repos and untracked children."""
    current = Path(path).resolve()
    if not current.is_dir():
        current = current.parent
    for parent in (current, *current.parents):
        if (parent / '.git').exists() or ((parent / 'HEAD').is_file() and (parent / 'objects').is_dir()):
            raise Refused('private path is inside a repository')
    if run(['git', '-C', str(current), 'rev-parse', '--git-dir']).returncode == 0:
        raise Refused('private path is inside a repository')


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def dumps(value):
    return (json.dumps(value, sort_keys=True, ensure_ascii=True, indent=2) + '\n').encode()


def unique(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise Refused('duplicate JSON member')
        result[key] = value
    return result


def read_json(raw):
    return json.loads(raw, object_pairs_hook=unique,
                      parse_constant=lambda _: (_ for _ in ()).throw(Refused('nonfinite JSON')))


def changes(repo, base, commit):
    paths = git(repo, 'diff', '--name-only', '-z', '--no-renames', base, commit, '--').split(b'\0')
    tree = {}
    for row in git(repo, 'ls-tree', '-rz', '--full-tree', commit).split(b'\0'):
        if row:
            meta, name = row.split(b'\t', 1)
            mode, kind, oid = meta.split()
            tree[name] = (mode, kind, oid)
    result = []
    for path in sorted(p for p in paths if p):
        if path not in tree:
            result.append([path.decode('utf-8'), 'deleted', sha(b'')])
            continue
        mode, kind, oid = tree[path]
        if kind != b'blob':
            raise Refused('changed object is not a blob')
        raw = git(repo, 'cat-file', 'blob', oid.decode())
        result.append([path.decode('utf-8'), mode.decode(), sha(raw)])
    return result


def snapshot(args, base, manifest):
    commit = git(args.repo, 'rev-parse', '--verify', args.commit + '^{commit}').decode().strip()
    base = git(args.repo, 'rev-parse', '--verify', base + '^{commit}').decode().strip()
    manifest_raw = git(args.repo, 'show', commit + ':' + manifest)
    return dict(commit=commit, base=base, manifest_path=manifest,
                files_sha256=sha(dumps(changes(args.repo, base, commit))),
                message_sha256=sha(git(args.repo, 'show', '-s', '--format=%B', commit)),
                pr_text_sha256=sha(Path(args.pr_text).read_bytes()),
                manifest_sha256=sha(manifest_raw))


def digest_field(key, value):
    return (key == 'sha256' or key.endswith('_sha256')) and isinstance(value, str) and bool(re.fullmatch(r'[0-9a-f]{64}', value))


def strings(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, dict):
        for key, member in value.items():
            yield key
            yield from strings(member)
    elif isinstance(value, list):
        for member in value:
            yield from strings(member)


def digests(value):
    if isinstance(value, dict):
        for key, member in value.items():
            if digest_field(key, member):
                yield member
            yield from digests(member)
    elif isinstance(value, list):
        for member in value:
            yield from digests(member)


def compressed(data):
    return data.startswith(b'\x1f\x8b') or (len(data) >= 2 and data[0] & 15 == 8
        and (data[0] * 256 + data[1]) % 31 == 0)


def required_decodes(value):
    if isinstance(value, dict):
        for key, member in value.items():
            if key == 'kept' or (key == 'body' and value.get('body_encoding') == 'base64'):
                if not isinstance(member, str):
                    raise Refused('encoded field has wrong type')
                try:
                    yield base64.b64decode(member, validate=True)
                except (ValueError, binascii.Error):
                    raise Refused('encoded field cannot decode')
            yield from required_decodes(member)
    elif isinstance(value, list):
        for member in value:
            yield from required_decodes(member)


def inflate(raw):
    decoder = zlib.decompressobj(47)
    output = decoder.decompress(raw, LIMIT + 1)
    if len(output) > LIMIT or decoder.unconsumed_tail:
        raise Refused('decoded size limit')
    if not decoder.eof or decoder.unused_data:
        raise Refused('compressed stream incomplete or trailing data')
    return output


def forms(raw):
    """Breadth-first, deduplicated decoding; binary forms are searched too."""
    raw.decode('utf-8')  # every input file must be UTF-8
    queue, seen, output, doubtful = [(raw, 0)], set(), [], []
    digest_forms = set()
    total = 0
    while queue:
        data, depth = queue.pop(0)
        if data in seen:
            continue
        seen.add(data)
        total += len(data)
        if len(data) > LIMIT or total > TOTAL:
            raise Refused('decoded size limit')
        if depth > DEPTH:
            raise Refused('decoded depth limit')
        if compressed(data):
            output.append(data)
            queue.append((inflate(data), depth + 1))
            continue
        try:
            text = data.decode('utf-8')
        except UnicodeDecodeError:
            output.append(data)
            if data not in digest_forms:
                doubtful.append(len(output))
            continue
        output.append(data)
        if data not in digest_forms and any((ord(char) < 32 and char not in '\t\n\r') or ord(char) == 127 for char in text):
            doubtful.append(len(output))
        candidates = []
        try:
            value = read_json(text)
        except (json.JSONDecodeError, ValueError):
            value = None
        if value is not None:
            for digest in digests(value):
                digest_forms.update((bytes.fromhex(digest), base64.b64decode(digest)))
            candidates.extend(s.encode() for s in strings(value) if s != text)
            candidates.extend(required_decodes(value))
        # JSON quoted substrings also cover escapes in non-JSON surrounding text.
        for match in (re.finditer(r'"(?:[^"\\]|\\.)*"', text) if value is None else []):
            try:
                decoded = json.loads(match.group())
                if decoded != text:
                    candidates.append(decoded.encode())
            except ValueError:
                pass
        unescaped = html.unescape(text)
        if unescaped != text:
            candidates.append(unescaped.encode())
        if re.search(r'%[0-9a-fA-F]{2}', text):
            candidates.append(urllib.parse.unquote_to_bytes(text))
        for match in re.finditer(r'(?<![A-Za-z0-9_+/=-])[A-Za-z0-9_+/-]{4,}={0,2}(?![A-Za-z0-9_+/=-])', text):
            token = match.group()
            if re.fullmatch(r'(?:[0-9a-fA-F]{2}){2,}', token):
                candidates.append(bytes.fromhex(token))
            try:
                candidates.append(base64.b64decode(token + '=' * (-len(token) % 4), altchars=b'-_', validate=True))
            except (ValueError, binascii.Error):
                pass
        for candidate in candidates:
            if candidate != data and candidate not in seen:
                queue.append((candidate, depth + 1))
    return output, doubtful


def manifest_check(repo, base, commit, path, raw):
    value = read_json(raw)
    if not isinstance(value, dict) or set(value) != {'set', 'totals', 'items'}:
        raise Refused('manifest members')
    if value['set'] not in ('judge', 'conformance', 'steering') or path != 'docs/specs/' + value['set'] + '/published.json':
        raise Refused('manifest location or set')
    totals = value['totals']
    if not isinstance(totals, dict) or set(totals) != {'cases', 'mistakes'} or any(type(n) is not int or n < 0 for n in totals.values()):
        raise Refused('manifest totals')
    if not isinstance(value['items'], list):
        raise Refused('manifest items')
    ids, claims, published, dropped, counts = set(), set(), set(), set(), {'case': 0, 'mistake': 0}
    prefix = str(PurePosixPath(path).parent) + '/'
    files = set(git(repo, 'ls-tree', '-rz', '--name-only', commit).decode().split('\0'))
    for item in value['items']:
        if not isinstance(item, dict):
            raise Refused('manifest item')
        status = item.get('status')
        fields = {'id', 'kind', 'rules', 'status', 'published_as' if status == 'published' else 'reason'}
        if set(item) != fields or status not in ('published', 'dropped'):
            raise Refused('manifest item members')
        identity, kind, rules = item['id'], item['kind'], item['rules']
        if not isinstance(identity, str) or not identity or identity in ids or kind not in counts:
            raise Refused('manifest id or kind')
        ids.add(identity)
        counts[kind] += 1
        if not isinstance(rules, list) or not rules or any(not isinstance(r, str) or not re.fullmatch(r'[A-Za-z][A-Za-z0-9]*(?:[.][0-9]+)*', r) for r in rules):
            raise Refused('manifest rules')
        if status == 'dropped':
            if not isinstance(item['reason'], str) or not item['reason'].strip():
                raise Refused('drop reason missing')
            dropped.update(rules)
        else:
            paths = item['published_as']
            if not isinstance(paths, list) or not paths:
                raise Refused('published path missing')
            for name in paths:
                if not isinstance(name, str) or name not in files or name in claims or str(PurePosixPath(name)) != name or '..' in PurePosixPath(name).parts:
                    raise Refused('published path absent or claimed twice')
                claims.add(name)
            published.update(rules)
    problems = []
    if counts != {'case': totals['cases'], 'mistake': totals['mistakes']}:
        problems.append('manifest counts do not add up')
    added = git(repo, 'diff', '--diff-filter=A', '--no-renames', '--name-only', '-z', base, commit, '--').decode().split('\0')
    if any(name.startswith((prefix + 'cases/', prefix + 'mistakes/')) and name not in claims for name in added if name):
        problems.append('unclaimed added file')
    surviving = set()
    for name in git(repo, 'ls-tree', '-rz', '--name-only', base).decode().split('\0'):
        if name.startswith((prefix + 'cases/', prefix + 'mistakes/')) and name.endswith('.json'):
            try:
                evidence = read_json(git(repo, 'show', base + ':' + name))
                if isinstance(evidence, dict) and isinstance(evidence.get('rules'), list):
                    surviving.update(r for r in evidence['rules'] if isinstance(r, str))
            except (ValueError, Refused):
                pass
    problems.extend('last test dropped: ' + rule for rule in sorted(dropped - published - surviving))
    return value, problems


@contextlib.contextmanager
def searched_stdin(data):
    """Existing searches consume an in-memory stream, never a decoded disk copy."""
    previous = sys.stdin
    stream = io.TextIOWrapper(io.BytesIO(data or b'\n'), encoding='utf-8')
    sys.stdin = stream
    try:
        yield
    finally:
        sys.stdin = previous
        stream.close()


def search_control(entries):
    for spelling in (SCAN.variant(entries[0]), SCAN.canonical(entries[0])):
        with searched_stdin(spelling.encode()):
            found, _ = SCAN.search_deny(['-'], entries[:1])
        if not found:
            raise Refused('deny search control failed')


def scan_item(raw, entries, identity=False):
    decoded, doubtful = forms(raw)
    hits = set()
    for data in decoded:
        text = data.decode('utf-8', errors='replace')
        for index, entry in enumerate(entries, 1):
            if entry.encode().lower() in data.lower():
                hits.add('deny-list entry ' + str(index))
        if HOME.search(text):
            hits.add('home path')
        if not identity and any(not ALLOWED.fullmatch(m.group()) for m in EMAIL.finditer(text)):
            hits.add('email')
        with searched_stdin(data):
            deny_hits, _ = SCAN.search_deny(['-'], entries)
        hits.update('deny-list entry ' + str(index) for _, _, index in deny_hits)
        with searched_stdin(data), contextlib.redirect_stdout(io.StringIO()):
            status = SCAN.cmd_leaks(argparse.Namespace(
                var=['ANTHROPIC_API_KEY', 'OPENAI_API_KEY'], shape=[], paths=['-']))
        if status == 1:
            hits.add('credential')
        elif status != 0:
            raise Refused('leaks search failed')
    return decoded, doubtful, sorted(hits)


def check(args):
    outside(args.deny_list)
    Path(args.deny_list).read_bytes().decode('utf-8-sig')
    entries = SCAN.load_entries(args.deny_list)
    search_control(entries)
    report = Path(args.report)
    outside(report)
    report.mkdir(mode=0o700)  # must be new
    os.chmod(report, 0o700)
    problems, records, total = [], [], 0
    with tempfile.TemporaryDirectory(prefix='work-', dir=report) as temporary:
        scratch = Path(temporary)
        def inspect(raw, kind):
            nonlocal total
            ordinal = len(records) + 1
            try:
                decoded, doubtful, hits = scan_item(raw, entries, identity=(kind == 'author and committer'))
                total += sum(map(len, decoded))
                if total > TOTAL:
                    raise Refused('total decoded size limit')
                records.append(dict(item=ordinal, kind=kind, forms=len(decoded), bytes=sum(map(len, decoded)), hits=hits, doubtful=[{'form': n, 'what was done': ''} for n in doubtful]))
                if hits:
                    problems.extend('item ' + str(ordinal) + ': ' + hit for hit in hits)
                    records[-1]['decoded_text'] = 'omitted: search hit'
                else:
                    records[-1]['decoded_text'] = [data.decode('utf-8', errors='replace') for data in decoded]
            except (Refused, UnicodeDecodeError):
                records.append(dict(item=ordinal, kind=kind, refused=True, decoded_text='omitted: could not check'))
                problems.append('item ' + str(ordinal) + ': decoding refused')
        approval = snapshot(args, args.base, args.manifest)
        base, commit = approval['base'], approval['commit']
        commits = git(args.repo, 'rev-list', base + '..' + commit).decode().splitlines()
        parents = git(args.repo, 'show', '-s', '--format=%P', commit).decode().split()
        if len(commits) != 1 or parents != [base]:
            problems.append('requires one commit with only the base as parent')
        for rev in commits:
            inspect(git(args.repo, 'show', '-s', '--format=%B', rev), 'commit message')
            inspect(git(args.repo, 'show', '-s', '--format=%an <%ae>%n%cn <%ce>', rev), 'author and committer')
            changed_paths = git(args.repo, 'diff-tree', '--root', '-m', '--no-commit-id', '--no-renames', '--name-only', '-r', '-z', rev).split(b'\0')
            all_paths = git(args.repo, 'ls-tree', '-rz', '--name-only', rev).split(b'\0')
            for path in sorted(set(all_paths + changed_paths) - {b''}):
                inspect(path, 'path')
            for path in changed_paths:
                if not path:
                    continue
                obj = run(['git', '-C', str(args.repo), 'cat-file', 'blob', rev + ':' + path.decode('utf-8')])
                if obj.returncode == 0:
                    inspect(obj.stdout, 'blob')
                elif git(args.repo, 'ls-tree', rev, '--', path.decode('utf-8')):
                    raise Refused('changed object could not be read')
        inspect(Path(args.pr_text).read_bytes(), 'pull request text')
        raw = git(args.repo, 'show', commit + ':' + args.manifest)
        inspect(raw, 'manifest including drop reasons')
        manifest, manifest_problems = manifest_check(args.repo, base, commit, args.manifest, raw)
        problems.extend(manifest_problems)
        # Use the committed scan.sh in an isolated clone, never the worktree.
        clone = scratch / 'clone'
        cloned = run(['git', 'clone', '--no-checkout', '--no-hardlinks', '--', str(Path(args.repo).resolve()), str(clone)])
        if cloned.returncode:
            raise Refused('scan clone failed')
        git(clone, 'checkout', '--detach', commit)
        scan_raw = git(clone, 'show', commit + ':scan.sh')
        if not scan_raw:
            raise Refused('scan script missing')
        env = dict(os.environ, SCAN_COMMITS=base + '..' + commit, TMPDIR=str(scratch))
        scanned = run(['bash', 'scan.sh'], cwd=clone, env=env)
        # Never persist scanner output: it may name a private path.
        scan_refused = False
        if scanned.returncode:
            problems.append('scan.sh did not pass')
            scan_refused = not bool(re.search(rb':[0-9]+: (?:home path|email|secret)(?:\n|$)', scanned.stdout))
    # Diagnostics may themselves contain rule ids supplied by the manifest.
    safe_problems = []
    for problem in problems:
        if any(SCAN.fold(e) in SCAN.fold(problem) for e in entries):
            safe_problems.append('finding details omitted')
        else:
            safe_problems.append(problem)
    manifest_hit = any(record.get('hits') or record.get('refused') for record in records if record['kind'] == 'manifest including drop reasons')
    dropped = ('omitted: manifest search hit' if manifest_hit else
               [item for item in manifest['items'] if item['status'] == 'dropped'])
    (report / 'report.json').write_bytes(dumps(dict(items=records, findings=safe_problems, dropped_items=dropped,
        counts=dict(items=len(records), decoded_forms=sum(r.get('forms', 0) for r in records),
                    decoded_bytes=sum(r.get('bytes', 0) for r in records)))))
    if problems:
        print('findings: ' + str(len(problems)))
        # An incomplete decode is a refusal even when other searches found hits.
        return 2 if scan_refused or any(r.get('refused') for r in records) else 1
    encoded = dumps(approval)
    (report / 'approval.json').write_bytes(encoded)
    print(sha(encoded))
    return 0


def before_push(args):
    raw = Path(args.approval).read_bytes()
    if sha(raw) != args.digest:
        raise Refused('approval digest mismatch')
    approval = read_json(raw)
    if snapshot(args, approval['base'], approval['manifest_path']) != approval:
        raise Refused('approved commit or content changed')
    print(approval['commit'] + ': only this commit may be pushed')
    return 0


def main():
    parser = Parser(description=__doc__)
    sub = parser.add_subparsers(dest='mode', required=True)
    checking = sub.add_parser('check')
    pushing = sub.add_parser('before-push')
    for command in (checking, pushing):
        for name in ('repo', 'commit', 'pr-text'):
            command.add_argument('--' + name, required=True)
    for name in ('base', 'manifest', 'deny-list', 'report'):
        checking.add_argument('--' + name, required=True)
    for name in ('approval', 'digest'):
        pushing.add_argument('--' + name, required=True)
    try:
        args = parser.parse_args()
        return check(args) if args.mode == 'check' else before_push(args)
    except Exception as error:
        # No exception text: it can include a path, list entry or hostile content.
        print('refused: ' + type(error).__name__, file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
