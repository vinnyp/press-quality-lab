#!/usr/bin/env python3
"""Prepare one candidate commit against fetched public main; never push.

All object content is read raw. Reports and decoded scanner inputs are private;
matching text and paths are withheld. The decoding/search implementation remains
behind inspect_content so its independent replacement has one integration seam.
File digests cover sorted [path, mode, raw blob SHA-256] tuples, including deletions.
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
import signal
import shlex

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


def clean_env():
    env = {k: v for k, v in os.environ.items() if not k.startswith(('GIT_', 'GITLEAKS_'))}
    env.update(GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
               GIT_CONFIG_SYSTEM=os.devnull, GIT_NO_REPLACE_OBJECTS='1',
               GIT_TERMINAL_PROMPT='0')
    return env


def run(argv, **kwargs):
    kwargs.setdefault('env', clean_env())
    process = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                               start_new_session=True, **kwargs)
    try:
        stdout, stderr = process.communicate(timeout=120)
    except BaseException:
        os.killpg(process.pid, signal.SIGKILL)
        process.communicate()
        raise
    return subprocess.CompletedProcess(argv, process.returncode, stdout, stderr)


def git(repo, *args):
    result = run(['git', '-C', str(repo), '-c', 'user.name=Synthetic',
                  '-c', 'user.email=synthetic@users.noreply.github.com', *args])
    if result.returncode:
        raise Refused('git operation failed')
    return result.stdout


def object_bytes(repo, kind, oid):
    size = int(git(repo, 'cat-file', '-s', oid))
    if size > LIMIT:
        raise Refused('object size limit')
    return git(repo, 'cat-file', kind, oid)


def blob(repo, rev, path):
    return object_bytes(repo, 'blob', rev + ':' + path)


@contextlib.contextmanager
def public_repository(args, scratch):
    source = Path(args.repo).resolve()
    if git(source, 'rev-parse', '--is-shallow-repository').strip() != b'false':
        raise Refused('shallow source')
    if git(source, 'for-each-ref', 'refs/replace').strip():
        raise Refused('replace refs')
    common = Path(os.fsdecode(git(source, 'rev-parse', '--git-common-dir').strip()))
    if not common.is_absolute():
        common = source / common
    if (common / 'info/grafts').exists():
        raise Refused('grafts')
    repo = scratch / 'repository'
    repo.mkdir()
    git(repo, 'init', '-q')
    git(repo, 'fetch', '--no-tags', '--', args.public_url, 'refs/heads/main:refs/heads/public-main')
    main = git(repo, 'rev-parse', 'refs/heads/public-main').decode().strip()
    git(repo, 'fetch', '--no-tags', '--', str(source), args.commit)
    commit = git(repo, 'rev-parse', 'FETCH_HEAD^{commit}').decode().strip()
    base = git(repo, 'rev-parse', '--verify', args.base + '^{commit}').decode().strip()
    if run(['git', '-C', str(repo), 'merge-base', '--is-ancestor', base, main]).returncode:
        raise Refused('base is not public')
    yield repo, base, commit, main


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
            result.append([path.decode('utf-8'), mode.decode(), None])
            continue
        try:
            raw = object_bytes(repo, 'blob', oid.decode())
        except Refused:
            result.append([path.decode('utf-8'), mode.decode(), None])
            continue
        result.append([path.decode('utf-8'), mode.decode(), sha(raw)])
    return result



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
    changed = {row[0] for row in changes(repo, base, commit)}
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
                if not isinstance(name, str) or name not in files and name not in changed or name in claims or str(PurePosixPath(name)) != name or '..' in PurePosixPath(name).parts:
                    raise Refused('published path absent or claimed twice')
                claims.add(name)
            published.update(rules)
    problems = []
    if counts != {'case': totals['cases'], 'mistake': totals['mistakes']}:
        problems.append('manifest counts do not add up')
    if any(name != path and name not in claims for name in changed):
        problems.append('unclaimed changed path')
    surviving = set()
    for name in git(repo, 'ls-tree', '-rz', '--name-only', commit).decode().split('\0'):
        if name.startswith((prefix + 'cases/', prefix + 'mistakes/')) and name.endswith('.json'):
            try:
                evidence = read_json(blob(repo, commit, name))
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


def inspect_content(raw, entries, identity=False):
    """Single replacement boundary for the decoding/search worker's module."""
    return scan_item(raw, entries, identity=identity)


def raw_commit(repo, commit, allow_signature):
    raw = object_bytes(repo, 'commit', commit)
    headers, separator, message = raw.partition(b'\n\n')
    if not separator or b'\0' in message:
        raise Refused('commit message structure')
    allowed = {b'tree', b'parent', b'author', b'committer'}
    if allow_signature:
        allowed.add(b'gpgsig')
    previous = None
    for line in headers.split(b'\n'):
        if line.startswith(b' '):
            if previous != b'gpgsig' or not allow_signature:
                raise Refused('commit header continuation')
        else:
            previous = line.split(b' ', 1)[0]
            if previous not in allowed:
                raise Refused('commit header')
    parents = [line[7:].decode('ascii') for line in headers.split(b'\n') if line.startswith(b'parent ')]
    return raw, message, parents


def helper_digests():
    root = Path(__file__).parent
    paths = [Path(__file__), root / 'private-text-scan.py']
    if (root / 'private_forms.py').exists():
        paths.append(root / 'private_forms.py')
    return {p.name: sha(p.read_bytes()) for p in paths}


def evaluate(args, report, salt):
    entries = SCAN.load_entries(args.deny_list)
    search_control(entries)
    records, problems, files = [], [], []
    total = 0
    doubtful_count = 0
    incomplete = False
    with tempfile.TemporaryDirectory(prefix='work-', dir=report) as temporary:
        scratch = Path(temporary)
        decoded_dir = scratch / 'decoded'
        decoded_dir.mkdir()
        def inspect(raw, kind, commit=None, path=None, mode=None, published=True, identity=False):
            nonlocal total, doubtful_count, incomplete
            ordinal = len(records) + 1
            record = dict(item=ordinal, kind=kind, commit=commit, blob=None,
                          mode=mode, path=path, published=published)
            records.append(record)
            if kind == 'blob':
                record['blob'] = sha(raw) if raw is not None else None
            try:
                if raw is None:
                    raise Refused('unreadable object')
                decoded, doubtful, hits = inspect_content(raw, entries, identity)
                total += sum(map(len, decoded))
                if total > TOTAL:
                    raise Refused('total decoded size limit')
                for n, data in enumerate(decoded):
                    (decoded_dir / (str(ordinal) + '-' + str(n))).write_bytes(data)
                record.update(forms=len(decoded), bytes=sum(map(len, decoded)), hits=hits,
                              doubtful=[{'form': n, 'answer_key': str(ordinal) + ':' + str(n)} for n in doubtful])
                doubtful_count += bool(doubtful)
                record['decoded_text'] = 'omitted: search hit' if hits else [data.decode('utf-8', errors='replace') for data in decoded]
                problems.extend('item ' + str(ordinal) + ': ' + hit for hit in hits)
                return bool(hits)
            except (Refused, UnicodeError, ValueError):
                incomplete = True
                record.update(refused=True, decoded_text='omitted: could not check')
                problems.append('item ' + str(ordinal) + ': could not check ' + kind)
                return True
        try:
            pr_raw = Path(args.pr_text).read_bytes()
        except OSError:
            pr_raw = None
        with public_repository(args, scratch) as (repo, base, commit, main):
            commits = git(repo, 'rev-list', commit, '^' + main).decode().splitlines()
            if len(commits) != 1:
                problems.append('history: requires exactly one nonpublic commit')
            message = b''
            for rev in commits:
                parents = []
                try:
                    raw = object_bytes(repo, 'commit', rev)
                    inspect(raw, 'raw commit', rev, identity=True)
                    raw, msg, parents = raw_commit(repo, rev, args.allow_signature)
                    if rev == commit:
                        message = msg
                    if parents != [base]:
                        problems.append('history: only parent must be base')
                    # Email exemption applies only to identity headers, never message.
                    headers = raw.partition(b'\n\n')[0].split(b'\n')
                    identities = [line for line in headers if line.startswith((b'author ', b'committer '))]
                    other_headers = [line for line in headers if not line.startswith((b'author ', b'committer '))]
                    inspect(b'\n'.join(identities), 'author and committer', rev, identity=True)
                    inspect(b'\n'.join(other_headers), 'commit headers', rev)
                    inspect(msg, 'commit message', rev)
                except (Refused, ValueError, UnicodeError):
                    inspect(None, 'raw commit', rev)
                paths = git(repo, 'diff-tree', '--root', '-m', '--no-commit-id', '--no-renames', '--name-only', '-r', '-z', rev).split(b'\0')
                for raw_path in sorted(set(paths) - {b''}):
                    path = raw_path.decode('utf-8', errors='surrogateescape')
                    hit = inspect(raw_path, 'path', rev, path)
                    label = 'path withheld, position ' + str(len(records)) if hit else path
                    records[-1]['path'] = label
                    if path == 'scan.sh' or 'gitleaks' in path.lower() or PurePosixPath(path).name == '.gitattributes':
                        problems.append('item ' + str(len(records)) + ': protected scanner path changed')
                    for parent in parents:
                        previous = git(repo, 'ls-tree', '-z', parent, '--', path)
                        if not previous:
                            continue
                        old_mode, old_kind, old_oid = previous.split(b'\t', 1)[0].split()
                        try:
                            if old_kind != b'blob':
                                raise Refused('submodule')
                            old_data = object_bytes(repo, 'blob', old_oid.decode())
                        except (Refused, ValueError):
                            old_data = None
                        inspect(old_data, 'previous blob', rev, label, old_mode.decode(), False)
                        records[-1]['blob'] = old_oid.decode()
                    row = git(repo, 'ls-tree', '-z', rev, '--', path)
                    if not row:
                        inspect(b'', 'deleted blob', rev, label, 'deleted', False)
                        continue
                    mode, kind, oid = row.split(b'\t', 1)[0].split()
                    try:
                        if kind != b'blob':
                            raise Refused('submodule')
                        data = object_bytes(repo, 'blob', oid.decode())
                    except (Refused, ValueError):
                        data = None
                    inspect(data, 'blob', rev, label, mode.decode(), True)
                    records[-1]['blob'] = oid.decode()
            for raw, kind in ((args.branch.encode(), 'branch'), (args.pr_title.encode(), 'pull request title'),
                              (pr_raw, 'pull request text')):
                inspect(raw, kind)
            try:
                raw = blob(repo, commit, args.manifest)
            except Refused:
                raw = None
            inspect(raw, 'manifest including drop reasons', commit, args.manifest)
            raw = raw if raw is not None else b''
            try:
                manifest, issues = manifest_check(repo, base, commit, args.manifest, raw)
                problems.extend('manifest: ' + issue for issue in issues)
            except (Refused, ValueError, TypeError, KeyError):
                incomplete = True
                problems.append('manifest: could not check manifest')
            files = changes(repo, base, commit)
            try:
                scan_raw = blob(repo, base, 'scan.sh')
            except Refused:
                scan_raw = b'exit 2\n'
                inspect(None, 'base scanner')
            git(repo, 'checkout', '--detach', commit)
            scanner = scratch / 'base-scan.sh'
            scanner.write_bytes(scan_raw)
            env = clean_env()
            env.update(SCAN_COMMITS=main + '..' + commit, TMPDIR=str(scratch))
            scanned = run(['bash', str(scanner)], cwd=repo, env=env)
            if scanned.returncode:
                problems.append('scanner: base scan.sh did not pass')
                if not re.search(rb':[0-9]+: (?:home path|email|secret)(?:\n|$)', scanned.stdout):
                    incomplete = True
            version = run(['gitleaks', 'version'])
            if version.returncode or version.stdout.strip() != b'8.30.1':
                incomplete = True
                problems.append('scanner: pinned gitleaks unavailable')
            else:
                leak_report = scratch / 'leaks.json'
                leaks = run(['gitleaks', 'dir', '--no-banner', '--redact', '--ignore-gitleaks-allow',
                             '--report-format', 'json', '--report-path', str(leak_report),
                             '--exit-code', '1', str(decoded_dir)], cwd=scratch)
                if leaks.returncode:
                    if leaks.returncode == 1:
                        try:
                            hits = read_json(leak_report.read_bytes())
                            item_ids = {int(Path(hit['File']).name.split('-')[0]) for hit in hits}
                            if not item_ids or any(n < 1 or n > len(records) for n in item_ids):
                                raise ValueError()
                            problems.extend('item ' + str(n) + ': decoded forms secret' for n in sorted(item_ids))
                            for n in sorted(item_ids):
                                record = records[n - 1]
                                record['decoded_text'] = 'omitted: search hit'
                                record.setdefault('hits', []).append('decoded forms secret')
                                if record['kind'] == 'path':
                                    old_path = record['path']
                                    record['path_sha256'] = sha(old_path.encode())
                                    label = 'path withheld, position ' + str(n)
                                    for other in records:
                                        if other['path'] == old_path:
                                            other['path'] = label
                        except (OSError, ValueError, TypeError, KeyError):
                            incomplete = True
                            problems.append('scanner: decoded forms could not check')
                    else:
                        incomplete = True
                        problems.append('scanner: decoded forms could not check')
            try:
                commit_digest = sha(object_bytes(repo, 'commit', commit))
            except Refused:
                commit_digest = None
            approval = dict(commit=commit, base=base, manifest_path=args.manifest,
                            public_url=args.public_url, public_main=main, branch=args.branch,
                            allow_signature=args.allow_signature, raw_commit_sha256=commit_digest,
                            message_sha256=sha(message), pr_title_sha256=sha(args.pr_title.encode()),
                            pr_text_sha256=sha(pr_raw) if pr_raw is not None else None, manifest_sha256=sha(raw),
                            files_sha256=sha(dumps(files)), helpers=helper_digests(), salt=salt,
                            private_list_sha256=sha(bytes.fromhex(salt) + Path(args.deny_list).read_bytes()))
        try:
            dispositions = Path(args.dispositions).read_bytes() if args.dispositions else b''
            answers = read_json(dispositions) if dispositions else {}
        except (OSError, ValueError, Refused):
            inspect(None, 'dispositions')
            dispositions, answers = b'', {}
        for record in records:
            for doubtful in record.get('doubtful', []):
                answer = answers.get(doubtful['answer_key']) if isinstance(answers, dict) else None
                if not isinstance(answer, str) or not answer.strip():
                    problems.append('item ' + str(record['item']) + ': doubtful form needs disposition')
                else:
                    doubtful['answered'] = True
        approval['dispositions_sha256'] = sha(dispositions)
    # Filter all finding text before persistence, including manifest rule ids.
    safe = [p.split(':', 1)[0] + ': finding details omitted' if any(SCAN.fold(e) in SCAN.fold(p) for e in entries) else p for p in problems]
    return approval, dict(items=records, findings=safe, counts=dict(findings=len(problems), doubtful=doubtful_count)), files, (2 if incomplete else 1 if problems else 0)


def check(args):
    outside(args.deny_list)
    report = Path(args.report)
    outside(report)
    report.mkdir(mode=0o700)
    os.chmod(report, 0o700)
    approval, result, files, status = evaluate(args, report, os.urandom(32).hex())
    (report / 'report.json').write_bytes(dumps(result))
    # Paths with hits must also be withheld from the separate file list.
    safe_files = []
    for position, row in enumerate(files, 1):
        path, mode, digest = row
        _, _, hits = inspect_content(path.encode(), SCAN.load_entries(args.deny_list))
        hidden = hits or any(r.get('path_sha256') == sha(path.encode()) for r in result['items'])
        safe_files.append(['path withheld, position ' + str(position) if hidden else path, mode, digest])
    (report / 'files.json').write_bytes(dumps(safe_files))
    print('findings: ' + str(result['counts']['findings']))
    print('doubtful items: ' + str(result['counts']['doubtful']))
    if not status:
        encoded = dumps(approval)
        (report / 'approval.json').write_bytes(encoded)
        print(sha(encoded))
    return status


def before_push(args):
    raw = Path(args.approval).read_bytes()
    if sha(raw) != args.digest:
        raise Refused('approval digest mismatch')
    approved = read_json(raw)
    report = Path(args.approval).parent
    if any(report.glob('work-*')):
        raise Refused('leftover work folder')
    args.base, args.manifest = approved['base'], approved['manifest_path']
    actual, result, _, status = evaluate(args, report, approved['salt'])
    if status or actual != approved:
        raise Refused('approved inputs changed')
    print('git -c push.followTags=false -C ' + shlex.quote(str(Path(args.repo).resolve())) +
          ' push --no-follow-tags -- ' + shlex.quote(args.public_url) + ' ' +
          shlex.quote(approved['commit'] + ':refs/heads/' + args.branch))
    return 0


def main():
    def interrupted(signum, frame):
        raise Refused('interrupted')
    signal.signal(signal.SIGINT, interrupted)
    signal.signal(signal.SIGTERM, interrupted)
    parser = Parser(description=__doc__)
    sub = parser.add_subparsers(dest='mode', required=True)
    checking = sub.add_parser('check')
    pushing = sub.add_parser('before-push')
    for command in (checking, pushing):
        for name in ('repo', 'commit', 'public-url', 'branch', 'pr-title', 'pr-text', 'deny-list'):
            command.add_argument('--' + name, required=True)
        command.add_argument('--allow-signature', action='store_true')
        command.add_argument('--dispositions')
    for name in ('base', 'manifest', 'report'):
        checking.add_argument('--' + name, required=True)
    for name in ('approval', 'digest'):
        pushing.add_argument('--' + name, required=True)
    try:
        args = parser.parse_args()
        if run(['git', 'check-ref-format', '--branch', args.branch]).returncode:
            raise Refused('branch')
        outside(args.deny_list)
        return check(args) if args.mode == 'check' else before_push(args)
    except Exception as error:
        print('refused: ' + type(error).__name__, file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
