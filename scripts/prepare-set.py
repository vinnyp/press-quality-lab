#!/usr/bin/env python3
"""Prepare one candidate commit against fetched public main; never push.

All object content is read raw. Reports and decoded scanner inputs are private;
matching text and paths are withheld. private_forms supplies every decoded form
and its provenance through inspect_content.
File digests cover sorted [path, mode, raw blob SHA-256] tuples, including deletions.
"""
import argparse
import contextlib
from collections import OrderedDict
import io
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import tempfile
import signal
import shlex
import private_forms

LIMIT = 32 * 1024 * 1024
CACHE_BYTES = 128 * 1024 * 1024
READ_CACHES = {}
NOTICE = "Surnames, user names and hosts each need an entry of their own."
HOME = re.compile(r'/Use[r]s/[^/\s]+|/ho[m]e/[^/\s]+|/roo[t](?:/|\b)|(?i:[A-Za-z]:(?:\\+|/)Use[r]s(?:\\+|/)[^\\/\s"]+)')
EMAIL = re.compile(r'(?<![A-Za-z0-9.!#$%&\x27*+/=?^_`{|}~-])[A-Za-z0-9.!#$%&\x27*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}')
ALLOWED = re.compile(r'(?:noreply@anthropic[.]com|[^@]+@users[.]noreply[.]github[.]com)\Z')
SPEC = importlib.util.spec_from_file_location('private_scan', Path(__file__).with_name('private-text-scan.py'))
SCAN = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SCAN)


class Refused(Exception):
    pass


class Interrupted(BaseException):
    """Cancellation must escape per-item decoding/refusal handlers."""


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


@contextlib.contextmanager
def repository_reads(repo):
    """Retain bounded immutable blobs only for this private repository read."""
    key = str(repo)
    previous = READ_CACHES.get(key)
    state = dict(objects=OrderedDict(), bytes=0, trees={})
    READ_CACHES[key] = state
    try:
        yield state
    finally:
        if previous is None:
            READ_CACHES.pop(key, None)
        else:
            READ_CACHES[key] = previous


def object_bytes(repo, kind, oid):
    state = READ_CACHES.get(str(repo)) if re.fullmatch(r'[0-9a-f]{40,64}', oid) else None
    key = (kind, oid)
    if state is not None and key in state['objects']:
        data = state['objects'][key]
        if len(data) > LIMIT:
            raise Refused('object size limit')
        return data
    size = int(git(repo, 'cat-file', '-s', oid))
    if size > LIMIT:
        raise Refused('object size limit')
    data = git(repo, 'cat-file', kind, oid)
    if state is not None:
        while state['objects'] and state['bytes'] + len(data) > CACHE_BYTES:
            _, evicted = state['objects'].popitem(last=False)
            state['bytes'] -= len(evicted)
        if len(data) <= CACHE_BYTES:
            state['objects'][key] = data
            state['bytes'] += len(data)
    return data


def tree_entries(repo, rev):
    state = READ_CACHES.get(str(repo)) if re.fullmatch(r'[0-9a-f]{40,64}', rev) else None
    if state is not None and rev in state['trees']:
        return state['trees'][rev]
    result = {}
    for row in git(repo, 'ls-tree', '-rz', '--full-tree', rev).split(b'\0'):
        if row:
            meta, name = row.split(b'\t', 1)
            result[name] = tuple(meta.split())
    if state is not None:
        state['trees'][rev] = result
    return result


def blob(repo, rev, path):
    entry = tree_entries(repo, rev).get(path.encode('utf-8', 'surrogateescape'))
    if entry is None or entry[1] != b'blob':
        raise Refused('git operation failed')
    return object_bytes(repo, 'blob', entry[2].decode())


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
    with repository_reads(repo):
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
    tree = tree_entries(repo, commit)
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
    files = {name.decode('utf-8') for name in tree_entries(repo, commit)}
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
    for name in sorted(name.decode('utf-8') for name in tree_entries(repo, commit)):
        if name.startswith((prefix + 'cases/', prefix + 'mistakes/')) and name.endswith('.json'):
            try:
                evidence = read_json(blob(repo, commit, name))
                if isinstance(evidence, dict) and isinstance(evidence.get('rules'), list):
                    surviving.update(r for r in evidence['rules'] if isinstance(r, str))
            except (ValueError, Refused, RecursionError):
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


class Findings(list):
    """Compatibility labels with the scanner's complete finding locations."""
    def __init__(self, locations):
        self.locations = locations
        super().__init__(sorted({hit['label'] for hit in locations}))


class Decoded(list):
    def __init__(self, forms):
        self.locations = [{k: v for k, v in form.items() if k != 'text'} for form in forms]
        super().__init__(form['text'].encode('utf-8', 'surrogatepass') for form in forms)


def inspect_content(raw, entries, identity=False, path=None, declared=False):
    """One decoding path for names, homes, emails, credentials and gitleaks."""
    result = private_forms.scan(raw, entries, path=path, declared=declared, max_bytes=LIMIT)
    if result['refused']:
        raise Refused('private forms limit or decoding refusal')
    locations = [dict(hit, label='deny-list entry ' + str(hit['entry'])) for hit in result['hits']]
    for form in result['decoded']:
        text = form['text']
        location = {key: form[key] for key in ('line', 'pointer', 'chain')}
        for match in HOME.finditer(text):
            locations.append(dict(location, line=form['line'] + text.count('\n', 0, match.start()), label='home path'))
        if not identity:
            for match in EMAIL.finditer(text):
                if not ALLOWED.fullmatch(match.group()):
                    locations.append(dict(location, line=form['line'] + text.count('\n', 0, match.start()), label='email'))
        with searched_stdin(text.encode('utf-8', 'surrogatepass')), contextlib.redirect_stdout(io.StringIO()):
            status = SCAN.cmd_leaks(argparse.Namespace(
                var=['ANTHROPIC_API_KEY', 'OPENAI_API_KEY'], shape=[], paths=['-']))
        if status == 1:
            offsets = {match.start() for pattern in SCAN.BUILTIN_SHAPES for match in pattern.finditer(text)}
            cursor = 0
            for row in text.splitlines(keepends=True):
                for name in ('ANTHROPIC_API_KEY', 'OPENAI_API_KEY'):
                    offsets.update(cursor + match.start() for match in SCAN.assignment_pattern(name).finditer(row.splitlines()[0]) if SCAN.is_literal(match))
                cursor += len(row)
            if not offsets:
                raise Refused('credential provenance unavailable')
            for offset in sorted(offsets):
                locations.append(dict(location, line=form['line'] + text.count('\n', 0, offset), label='credential'))
        elif status != 0:
            raise Refused('leaks search failed')
    return Decoded(result['decoded']), result['doubtful'], Findings(locations)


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
    records, problems, files = [], [], []
    doubtful_count = 0
    incomplete = False
    with tempfile.TemporaryDirectory(prefix='work-', dir=report) as temporary:
        scratch = Path(temporary)
        decoded_dir = scratch / 'decoded'
        decoded_dir.mkdir()
        def inspect(raw, kind, commit=None, path=None, mode=None, published=True, identity=False):
            nonlocal doubtful_count, incomplete
            ordinal = len(records) + 1
            record = dict(item=ordinal, kind=kind, commit=commit, blob=None,
                          mode=mode, path=path, published=published)
            records.append(record)
            if kind == 'blob':
                record['blob'] = sha(raw) if raw is not None else None
            try:
                if raw is None:
                    raise Refused('unreadable object')
                decoded, doubtful, hits = inspect_content(raw, entries, identity, path=path)
                # One disk file per item keeps a large corpus from creating millions
                # of tiny files. Offsets map gitleaks lines back to scanner provenance.
                offsets = []
                with (decoded_dir / str(ordinal)).open('wb') as output:
                    first_line = 1
                    for data, location in zip(decoded, decoded.locations):
                        offsets.append(dict(location, first_line=first_line))
                        output.write(data + b'\n')
                        first_line += data.count(b'\n') + 1
                record.update(forms=len(decoded), bytes=sum(map(len, decoded)), hits=list(hits),
                              hit_locations=hits.locations, form_locations=offsets,
                              doubtful=[dict(d, answer_key=str(ordinal) + ':' + str(n)) for n, d in enumerate(doubtful, 1)])
                doubtful_count += len(doubtful)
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
                current_tree = tree_entries(repo, rev)
                parent_trees = {parent: tree_entries(repo, parent) for parent in parents}
                paths = git(repo, 'diff-tree', '--root', '-m', '--no-commit-id', '--no-renames', '--name-only', '-r', '-z', rev).split(b'\0')
                for raw_path in sorted(set(paths) - {b''}):
                    path = raw_path.decode('utf-8', errors='surrogateescape')
                    hit = inspect(raw_path, 'path', rev, path)
                    label = 'path withheld, position ' + str(len(records)) if hit else path
                    records[-1]['path'] = label
                    if path == 'scan.sh' or 'gitleaks' in path.lower() or PurePosixPath(path).name == '.gitattributes':
                        problems.append('item ' + str(len(records)) + ': protected scanner path changed')
                    for parent in parents:
                        previous = parent_trees[parent].get(raw_path)
                        if not previous:
                            continue
                        old_mode, old_kind, old_oid = previous
                        try:
                            if old_kind != b'blob':
                                raise Refused('submodule')
                            old_data = object_bytes(repo, 'blob', old_oid.decode())
                        except (Refused, ValueError):
                            old_data = None
                        inspect(old_data, 'previous blob', rev, label, old_mode.decode(), False)
                        records[-1]['blob'] = old_oid.decode()
                    row = current_tree.get(raw_path)
                    if not row:
                        inspect(b'', 'deleted blob', rev, label, 'deleted', False)
                        continue
                    mode, kind, oid = row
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
                            item_ids = {int(Path(hit['File']).name) for hit in hits}
                            if not item_ids or any(n < 1 or n > len(records) for n in item_ids):
                                raise ValueError()
                            problems.extend('item ' + str(n) + ': decoded forms secret' for n in sorted(item_ids))
                            for n in sorted(item_ids):
                                record = records[n - 1]
                                record['decoded_text'] = 'omitted: search hit'
                                record.setdefault('hits', []).append('decoded forms secret')
                                for hit in hits:
                                    if int(Path(hit['File']).name) == n:
                                        source = max((f for f in record['form_locations'] if f['first_line'] <= hit['StartLine']), key=lambda f: f['first_line'])
                                        record.setdefault('hit_locations', []).append(dict(
                                            line=source['line'] + hit['StartLine'] - source['first_line'],
                                            pointer=source['pointer'], chain=source['chain'], label='decoded forms secret'))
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
        apply_dispositions(records, answers, problems)
        approval['dispositions_sha256'] = sha(dispositions)
    # Filter all finding text before persistence, including manifest rule ids.
    safe = [p.split(':', 1)[0] + ': finding details omitted' if any(SCAN.fold(e) in SCAN.fold(p) for e in entries) else p for p in problems]
    return approval, dict(items=records, warnings=entry_warnings(entries), findings=safe, counts=dict(findings=len(problems), doubtful=doubtful_count)), files, (2 if incomplete else 1 if problems else 0)


def require_self_test():
    if private_forms.self_test() is not True:
        raise Refused('private forms self-test failed')


def entry_warnings(entries):
    return [NOTICE] + ['Warning: short entry ' + str(n) for n, e in enumerate(entries, 1)
                       if len(private_forms.normalize(e)) < 4]


def apply_dispositions(records, answers, problems):
    questions = [(r, d) for r in records for d in r.get('doubtful', [])]
    matched = set()
    if isinstance(answers, dict):
        groups = [dict(answer_key=k, reason=v) for k, v in answers.items()]
    elif isinstance(answers, list):
        groups = answers
    else:
        groups = []
        problems.append('dispositions: invalid answers')
    for group in groups:
        if not isinstance(group, dict) or not isinstance(group.get('reason'), str) or not group['reason'].strip():
            problems.append('dispositions: invalid answer')
            continue
        if set(group) == {'answer_key', 'reason'}:
            selected = [d for _, d in questions if d['answer_key'] == group['answer_key']]
            count = 1
        elif set(group) == {'path', 'chain', 'count', 'reason'} and type(group['count']) is int and group['count'] > 0:
            selected = [d for r, d in questions if r['path'] == group['path'] and d['chain'] == group['chain']]
            count = group['count']
        else:
            selected, count = [], 1
        if len(selected) != count or any(d['answer_key'] in matched for d in selected):
            problems.append('dispositions: answer count mismatch or duplicate')
            continue
        for doubtful in selected:
            matched.add(doubtful['answer_key'])
            doubtful['answered'] = True
    for record, doubtful in questions:
        if doubtful['answer_key'] not in matched:
            problems.append('item ' + str(record['item']) + ': doubtful form needs disposition')


def check(args):
    require_self_test()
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
    for warning in result['warnings']:
        print(warning)
    print('findings: ' + str(result['counts']['findings']))
    print('doubtful items: ' + str(result['counts']['doubtful']))
    if not status:
        encoded = dumps(approval)
        (report / 'approval.json').write_bytes(encoded)
        print(sha(encoded))
    return status


def before_push(args):
    require_self_test()
    raw = Path(args.approval).read_bytes()
    if sha(raw) != args.digest:
        raise Refused('approval digest mismatch')
    approved = read_json(raw)
    report = Path(args.approval).parent
    if any(report.glob('work-*')):
        raise Refused('leftover work folder')
    args.base, args.manifest = approved['base'], approved['manifest_path']
    actual, result, _, status = evaluate(args, report, approved['salt'])
    for warning in result['warnings']:
        print(warning)
    if status or actual != approved:
        raise Refused('approved inputs changed')
    print('git -c push.followTags=false -C ' + shlex.quote(str(Path(args.repo).resolve())) +
          ' push --no-follow-tags -- ' + shlex.quote(args.public_url) + ' ' +
          shlex.quote(approved['commit'] + ':refs/heads/' + args.branch))
    return 0


def main():
    def interrupted(signum, frame):
        raise Interrupted()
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
    except (Exception, Interrupted) as error:
        print('refused: ' + type(error).__name__, file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
