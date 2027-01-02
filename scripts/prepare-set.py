#!/usr/bin/env python3
"""Prepare one candidate commit against fetched public main; never push.

All object content is read raw. The owner's report contains complete review text
in a private folder. new_text supplies the public comparison, name matches and
decoded forms; credential checks inspect those forms independently.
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
import shutil
import unicodedata

try:
    import private_forms
    import new_text
except ImportError:
    print('could not evaluate: publication helpers unavailable', file=sys.stderr)
    sys.exit(2)

LIMIT = 32 * 1024 * 1024
CACHE_BYTES = 128 * 1024 * 1024
# A full public-tree scan took 122 seconds; keep margin above that run.
SCANNER_SECONDS = 300
READ_CACHES = {}
NOTICE = "Surnames, user names and hosts each need an entry of their own."
HOME = re.compile(r'/Use[r]s/[^/\s]+|/ho[m]e/[^/\s]+|/roo[t](?:/|\b)|(?i:[A-Za-z]:(?:\\+|/)Use[r]s(?:\\+|/)[^\\/\s"]+)')
EMAIL = re.compile(r'(?<![A-Za-z0-9.!#$%&\x27*+/=?^_`{|}~-])[A-Za-z0-9.!#$%&\x27*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}')
ALLOWED = re.compile(r'(?:noreply@anthropic[.]com|[^@]+@users[.]noreply[.]github[.]com)\Z')
SPEC = importlib.util.spec_from_file_location('private_scan', Path(__file__).with_name('private-text-scan.py'))
SCAN = importlib.util.module_from_spec(SPEC)
try:
    SPEC.loader.exec_module(SCAN)
except Exception:
    print('could not evaluate: credential scanner unavailable', file=sys.stderr)
    sys.exit(2)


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


def run(argv, *, timeout=120, **kwargs):
    kwargs.setdefault('env', clean_env())
    process = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                               start_new_session=True, **kwargs)
    try:
        stdout, stderr = process.communicate(timeout=timeout)
    except BaseException:
        try:
            os.killpg(process.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        process.communicate()
        raise
    return subprocess.CompletedProcess(argv, process.returncode, stdout, stderr)


def git(repo, *args):
    result = run(['git', '-C', str(repo), '-c', 'gc.auto=0', '-c', 'maintenance.auto=false',
                  '-c', 'user.name=Synthetic',
                  '-c', 'user.email=synthetic@users.noreply.github.com', *args])
    if result.returncode:
        raise Refused('git operation failed')
    return result.stdout


@contextlib.contextmanager
def repository_reads(repo):
    """Retain bounded immutable blobs only for this private repository read."""
    key = str(repo)
    previous = READ_CACHES.get(key)
    batch = subprocess.Popen(['git', '-C', str(repo), 'cat-file', '--batch'],
                             stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=clean_env())
    state = dict(objects=OrderedDict(), bytes=0, trees={}, batch=batch)
    READ_CACHES[key] = state
    try:
        yield state
    finally:
        batch.stdin.close()
        batch.stdout.close()
        batch.wait(timeout=120)
        if previous is None:
            READ_CACHES.pop(key, None)
        else:
            READ_CACHES[key] = previous


def object_bytes(repo, kind, oid):
    state = READ_CACHES.get(str(repo)) if '\n' not in oid and '\0' not in oid else None
    key = (kind, oid)
    if state is not None and key in state['objects']:
        data = state['objects'][key]
        if len(data) > LIMIT:
            raise Refused('object size limit')
        return data
    if state is not None:
        batch = state['batch']
        batch.stdin.write(oid.encode('utf-8') + b'\n')
        batch.stdin.flush()
        header = batch.stdout.readline().split()
        if len(header) != 3 or header[1] != kind.encode():
            raise Refused('object read failed')
        size = int(header[2])
        if size > LIMIT:
            raise Refused('object size limit')
        data = batch.stdout.read(size)
        if len(data) != size or batch.stdout.read(1) != b'\n':
            raise Refused('object read incomplete')
    else:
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
    folded_names = set()
    for row in git(repo, 'ls-tree', '-rtz', '--full-tree', rev).split(b'\0'):
        if row:
            meta, name = row.split(b'\t', 1)
            folded = name.decode('utf-8').casefold()
            if name in result or folded in folded_names:
                raise Refused('duplicate or case-colliding tree path')
            folded_names.add(folded)
            entry = tuple(meta.split())
            if entry[1] != b'tree':
                result[name] = entry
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
    source_commit = git(source, 'rev-parse', '--verify', '--end-of-options', args.commit + '^{commit}').decode('ascii').strip()
    git(repo, 'fetch', '--no-tags', '--', str(source), source_commit)
    commit = git(repo, 'rev-parse', 'FETCH_HEAD^{commit}').decode().strip()
    base = git(repo, 'rev-parse', '--verify', args.base + '^{commit}').decode().strip()
    if run(['git', '-C', str(repo), 'merge-base', '--is-ancestor', base, main]).returncode:
        raise Refused('base is not public')
    if run(['git', '-C', str(repo), 'fsck', '--strict', '--no-reflogs']).returncode:
        raise Refused('strict object check failed')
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



def is_rule_file(name, prefix):
    tail = name.removeprefix(prefix + 'cases/')
    return ((name.startswith(prefix + 'cases/') and
             (name.endswith('/case.json') or ('/' not in tail and tail.endswith('.json')))) or
            (name.startswith(prefix + 'mistakes/') and name.endswith('.json')))


def read_rules(repo, commit, path):
    try:
        evidence = read_json(blob(repo, commit, path))
        rules = evidence.get('rules') if isinstance(evidence, dict) else None
        if not isinstance(rules, list) or not rules or any(not isinstance(rule, str) or
                not re.fullmatch(r'[A-Za-z][A-Za-z0-9]*(?:[.][0-9]+)*', rule) for rule in rules):
            raise ValueError()
        return set(rules)
    except (ValueError, Refused, RecursionError):
        raise Refused('case rules could not be read')


def manifest_check(repo, base, commit, path, raw):
    value = read_json(raw)
    if not isinstance(value, dict) or set(value) != {'set', 'items'}:
        raise Refused('manifest members')
    if value['set'] not in ('judge', 'conformance', 'steering') or path != 'docs/specs/' + value['set'] + '/published.json':
        raise Refused('manifest location or set')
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
            # Coverage comes from the published case statements, not claims.
            actual_rules = set()
            for name in paths:
                if is_rule_file(name, prefix) and name in files:
                    actual_rules.update(read_rules(repo, commit, name))
            published.update(actual_rules)
    problems = []
    if any(name != path and name not in claims for name in changed):
        problems.append('unclaimed changed path')
    surviving = set()
    for name in sorted(name.decode('utf-8') for name in tree_entries(repo, commit)):
        if is_rule_file(name, prefix):
            surviving.update(read_rules(repo, commit, name))
    problems.extend('last test dropped: ' + rule for rule in sorted(dropped - published - surviving))
    return value, problems, counts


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


def without_identities(raw):
    headers, separator, message = raw.partition(b'\n\n')
    return b'\n'.join(line for line in headers.split(b'\n')
                      if not line.startswith((b'author ', b'committer '))) + separator + message


def unapproved_email(raw):
    text = raw.decode('utf-8', errors='replace')
    return any(not ALLOWED.fullmatch(match.group()) for match in EMAIL.finditer(text))


def credential_findings(raw, identity=False):
    """Names have one matcher, in new_text; this checks credentials only."""
    text = raw.decode('utf-8', errors='replace')
    findings = []
    if HOME.search(text):
        findings.append('home path')
    if not identity and unapproved_email(raw):
        findings.append('email')
    variables = [name for name in ('ANTHROPIC_API_KEY', 'OPENAI_API_KEY') if name in text]
    # An assignment cannot exist without its literal variable name. Avoid
    # retrying the escaped-quote regex at every byte of unrelated binary forms.
    if not variables and not any(pattern.search(text) for pattern in SCAN.BUILTIN_SHAPES):
        return findings
    with searched_stdin(text.encode('utf-8')), contextlib.redirect_stdout(io.StringIO()):
        status = SCAN.cmd_leaks(argparse.Namespace(var=variables, shape=[], paths=['-']))
    if status == 1:
        findings.append('credential')
    elif status != 0:
        raise Refused('credential search could not evaluate')
    return findings


def raw_commit(repo, commit, allow_signature):
    raw = object_bytes(repo, 'commit', commit)
    headers, separator, message = raw.partition(b'\n\n')
    if not separator or b'\0' in message:
        raise Refused('commit message structure')
    allowed = {b'tree', b'parent', b'author', b'committer'}
    if allow_signature:
        allowed.add(b'gpgsig')
    previous = None
    seen = set()
    for line in headers.split(b'\n'):
        if line.startswith(b' '):
            if previous != b'gpgsig' or not allow_signature:
                raise Refused('commit header continuation')
        else:
            previous = line.split(b' ', 1)[0]
            if previous != b'parent' and previous in seen:
                raise Refused('duplicate commit header')
            seen.add(previous)
            if previous not in allowed:
                raise Refused('commit header')
    parents = [line[7:].decode('ascii') for line in headers.split(b'\n') if line.startswith(b'parent ')]
    return raw, message, parents


def helper_digests():
    root = Path(__file__).parent
    paths = [Path(__file__), root / 'private-text-scan.py']
    paths.extend([root / 'private_forms.py', root / 'new_text.py'])
    return {p.name: sha(p.read_bytes()) for p in paths}


def line_digest(value):
    return sha(json.dumps(value, sort_keys=True, ensure_ascii=True, separators=(',', ':')).encode('utf-8'))


def file_exception(path, raw):
    try:
        text = raw.decode('utf-8')
    except UnicodeError:
        reason = 'not UTF-8'
    else:
        if text.startswith('\ufeff'):
            reason = 'byte order mark'
        elif any(unicodedata.category(c) == 'Cc' and c not in '\n\r\t' for c in text):
            reason = 'control character'
        else:
            return None
    value = dict(kind='file', path=path, sha256=sha(raw), reason=reason)
    return dict(value, digest=line_digest(value), needs_answer=True)


def answer_check(result, exceptions, answers, problems):
    if not isinstance(answers, dict) or set(answers) != {'list_digest', 'answers'} or not isinstance(answers['answers'], list):
        problems.append('answers: whole list needs approval')
        return
    if answers['list_digest'] != result['digest']:
        problems.append('answers: list digest changed')
    required = {line['digest']: line for line in result['lines'] if line['needs_answer'] and not line['stop']}
    required.update({line['digest']: line for line in exceptions})
    seen = set()
    for answer in answers['answers']:
        if not isinstance(answer, dict) or set(answer) not in ({'digest', 'reason'}, {'digest', 'reason', 'path', 'sha256'}) or not isinstance(answer['digest'], str) or not isinstance(answer['reason'], str) or not answer['reason'].strip():
            problems.append('answers: invalid answer')
            continue
        digest = answer['digest']
        if digest not in required or digest in seen:
            problems.append('answers: unknown or duplicate digest')
            continue
        line = required[digest]
        if line.get('kind') == 'file':
            if set(answer) != {'digest', 'reason', 'path', 'sha256'} or answer['path'] != line['path'] or answer['sha256'] != line['sha256']:
                problems.append('answers: file path and raw digest required')
                continue
        elif set(answer) != {'digest', 'reason'}:
            problems.append('answers: invalid unit answer')
            continue
        seen.add(digest)
    if seen != set(required):
        problems.append('answers: individual digest and reason required')


def gitleaks_check(folder, payloads, problems):
    version = run(['gitleaks', 'version'])
    if version.returncode or version.stdout.strip() != b'8.30.1':
        raise Refused('pinned gitleaks unavailable')
    folder.mkdir()
    # Prefix every numeric file, including the control, to defeat magic-byte skips.
    token = b'gh' + b'p_' + b'7rQ9vLm2Nf8sKp4Wx6Yt3Za5Bc0De1Fg2Hi3'
    for number, forms in enumerate([[token], *payloads]):
        with (folder / str(number)).open('wb') as output:
            output.write(b'Publication scanner input\n')
            for raw in forms:
                output.write(raw + b'\n')
    report = folder.parent / 'gitleaks.json'
    scan = run(['gitleaks', 'dir', '--no-banner', '--redact', '--ignore-gitleaks-allow',
                '--report-format', 'json', '--report-path', str(report), '--exit-code', '1', str(folder)], timeout=SCANNER_SECONDS)
    if scan.returncode != 1:
        raise Refused('gitleaks control not evaluated')
    try:
        hits = read_json(report.read_bytes())
        numbers = {int(Path(hit['File']).name) for hit in hits}
        if not any(Path(hit['File']).name == '0' and hit['RuleID'] == 'github-pat' for hit in hits):
            raise ValueError()
        if any(n < 0 or n > len(payloads) for n in numbers):
            raise ValueError()
    except (OSError, ValueError, TypeError, KeyError):
        raise Refused('gitleaks report not evaluated')
    if numbers - {0}:
        problems.append('scanner: decoded forms secret')


def name_self_test(entries):
    try:
        new_text.self_test(entries)
    except new_text.CouldNotRead as error:
        observed = set(re.findall(r'[0-9]+', str(error)))
        numbers = [str(n) for n in range(1, len(entries) + 1) if str(n) in observed]
        print('Name self-test entry numbers: ' + (', '.join(numbers) or 'unavailable'), file=sys.stderr)
        raise


def evaluate(args, report, salt):
    deny_raw = Path(args.deny_list).read_bytes()
    entries = new_text.load_entries(deny_raw)
    name_self_test(entries)
    problems, items, exceptions, credentials, display = [], [], [], [], []
    with tempfile.TemporaryDirectory(prefix='work-', dir=report) as temporary:
        scratch = Path(temporary)
        with public_repository(args, scratch) as (repo, base, commit, main):
            commits = git(repo, 'rev-list', commit, '^' + main).decode().splitlines()
            if len(commits) != 1:
                problems.append('history: requires exactly one nonpublic commit')
            vocabulary = new_text.Vocabulary()
            public_tree = tree_entries(repo, main)
            public_files = []
            for path, (mode, kind, oid) in sorted(public_tree.items()):
                if kind == b'blob':
                    public_files.append((object_bytes(repo, 'blob', oid.decode()), path.decode('utf-8')))
                else:
                    public_files.append((path, None))
            vocabulary.add_many(public_files, args.workers)
            # Public commit headers/messages also supply public units.
            vocabulary.add(object_bytes(repo, 'commit', main), None)
            def inspect(raw, kind, path=None, whole=False, identity=False):
                items.append(dict(id=len(items) + 1, kind=kind, path=path, data=raw, whole=whole))
                credentials.extend(credential_findings(raw, identity))
            message = b''
            for rev in commits:
                raw, msg, parents = raw_commit(repo, rev, args.allow_signature)
                if parents != [base]:
                    problems.append('history: only parent must be base')
                if rev == commit:
                    message = msg
                inspect(raw, 'raw commit', identity=True)
                credentials.extend(credential_findings(without_identities(raw)))
                headers = raw.partition(b'\n\n')[0].split(b'\n')
                for header in headers:
                    identity = header.startswith((b'author ', b'committer '))
                    if identity:
                        display.append(dict(kind=header.split(b' ', 1)[0].decode(), text=header.decode('utf-8')))
                display.append(dict(kind='commit message', text=msg.decode('utf-8')))
            files = changes(repo, base, commit)
            manifest_raw = blob(repo, commit, args.manifest)
            manifest, issues, counts = manifest_check(repo, base, commit, args.manifest, manifest_raw)
            problems.extend('manifest: ' + issue for issue in issues)
            expected = dict(case=args.expected_cases, mistake=args.expected_mistakes)
            if counts != expected:
                problems.append('manifest: expected totals mismatch')
            prefix = 'docs/specs/' + manifest['set'] + '/'
            for path, mode, digest in files:
                inspect(path.encode(), 'path', path, True)
                permitted = path.startswith(prefix) or (manifest['set'] == 'conformance' and
                    (path.startswith('testdata/offline-subject/') or path == 'cmd/pql/offline_faults_test.go'))
                if not permitted:
                    problems.append('path outside set')
                if mode == 'deleted':
                    continue
                if mode != '100644':
                    problems.append('mode must be 100644')
                    continue
                raw = blob(repo, commit, path)
                exception = file_exception(path, raw)
                if exception:
                    exceptions.append(exception)
                inspect(raw, 'blob', path)
            pr_raw = Path(args.pr_text).read_bytes()
            for raw, kind, whole in ((args.pr_title.encode(), 'pull request title', True),
                                     (pr_raw, 'pull request text', False),
                                     (args.branch.encode(), 'branch', True)):
                inspect(raw, kind, whole=whole)
                display.insert(0, dict(kind=kind, text=raw.decode('utf-8')))
            for item in manifest['items']:
                if item['status'] == 'dropped':
                    display.append(dict(kind='drop reason', text=item['reason']))
            comparison = new_text.compare(vocabulary, entries, items, args.workers)
            for line in comparison['lines']:
                if line['stop']:
                    problems.append('names: new standalone listed entry')
            for raw in comparison['decoded']:
                credentials.extend(credential_findings(raw, identity=True))
            if any(unapproved_email(raw) for raw in comparison['decoded']):
                # Decoded bytes carry no provenance in the shared interface.
                # Re-read only ordinary sources for emails, so an encoded copy
                # of an author header cannot borrow the identity exemption.
                ordinary = [dict(item, data=without_identities(item['data']))
                            if item['kind'] == 'raw commit' else item for item in items]
                ordinary_decoded = new_text.compare(vocabulary, entries, ordinary, args.workers)['decoded']
                if any(unapproved_email(raw) for raw in ordinary_decoded):
                    credentials.append('email')
            if credentials:
                problems.extend('credential search: ' + finding for finding in sorted(set(credentials)))
            gitleaks_check(scratch / 'decoded', [[i['data']] for i in items] + [comparison['decoded']], problems)
            scan_raw = blob(repo, base, 'scan.sh')
            git(repo, 'checkout', '--detach', commit)
            scanner = scratch / 'base-scan.sh'
            scanner.write_bytes(scan_raw)
            env = clean_env()
            env.update(SCAN_COMMITS=main + '..' + commit, TMPDIR=str(scratch))
            forbidden_mode = any(mode not in ('100644', 'deleted') for _, mode, _ in files)
            scanned = run(['bash', str(scanner)], cwd=repo, env=env, timeout=SCANNER_SECONDS) if not forbidden_mode else None
            if scanned is not None and scanned.returncode:
                if not re.search(rb':[0-9]+: (?:home path|email|secret)(?:\n|$)', scanned.stdout):
                    raise Refused('base scanner not evaluated')
                problems.append('scanner: base scan.sh did not pass')
            dispositions = Path(args.dispositions).read_bytes() if args.dispositions else b''
            answers = read_json(dispositions) if dispositions else None
            answer_check(comparison, exceptions, answers, problems)
            approval = dict(commit=commit, base=base, manifest_path=args.manifest,
                public_url=args.public_url, public_main=main, branch=args.branch,
                allow_signature=args.allow_signature, raw_commit_sha256=sha(object_bytes(repo, 'commit', commit)),
                message_sha256=sha(message), pr_title_sha256=sha(args.pr_title.encode()), pr_text_sha256=sha(pr_raw),
                manifest_sha256=sha(manifest_raw), files_sha256=sha(dumps(files)), helpers=helper_digests(), salt=salt,
                private_list_sha256=sha(bytes.fromhex(salt) + deny_raw),
                dispositions_sha256=sha(dispositions), list_digest=comparison['digest'], expected_totals=expected)
            order = {kind: n for n, kind in enumerate(('pull request title', 'pull request text', 'branch', 'commit message', 'author', 'committer', 'drop reason'))}
            display.sort(key=lambda item: order[item['kind']])
            short_entries = comparison['counts']['short_entries']
            result = dict(front=display, short_entries=short_entries, lines=comparison['lines'], digest=comparison['digest'],
                counts=comparison['counts'], public_hits=comparison['public_hits'], exceptions=exceptions,
                findings=problems, expected_totals=expected, totals=counts, files=files)
    return approval, result, files, 1 if problems else 0


def require_self_test():
    if private_forms.self_test() is not True:
        raise Refused('private forms self-test failed')


def write_private(path, raw):
    with path.open('xb') as output:
        os.chmod(path, 0o600)
        if isinstance(raw, bytes):
            output.write(raw)
        else:
            for chunk in raw:
                output.write(chunk)


def json_chunks(value):
    encoder = json.JSONEncoder(sort_keys=True, ensure_ascii=True, indent=2)
    for chunk in encoder.iterencode(value):
        yield chunk.encode('utf-8')
    yield b'\n'


def report_parts(result, files):
    yield 'Findings:'
    for finding in result['findings']:
        yield finding
    for item in result['front']:
        yield item['kind'] + ':'
        yield item['text']
        yield json.dumps(item['text'], ensure_ascii=True)
    yield 'New list:'
    for line in result['lines']:
        yield line['kind'] + ': ' + line['text'] + (' may also read as ' + ' / '.join(line['readings']) if line.get('readings') else '')
        yield 'Escaped: ' + json.dumps(line['text'], ensure_ascii=True)
        shown = dict(line, files=line['files'][:3], other_files=max(0, len(line['files']) - 3))
        yield dumps({key: value for key, value in shown.items() if key not in ('text', 'escaped', 'members', 'origins')}).decode()
    yield 'List digest: ' + result['digest']
    yield 'Files requiring individual acceptance:'
    yield dumps(result['exceptions']).decode()
    yield 'Counts and file digests:'
    yield dumps(dict(counts=result['counts'], public_hits=result['public_hits'], short_entries=result['short_entries'], files=files)).decode()


def report_chunks(result, files):
    for part in report_parts(result, files):
        for line in part.split('\n'):
            # Escape before measuring columns, and retain only a small block
            # of wrapped output rather than copying the whole report.
            line = ''.join(json.dumps(c, ensure_ascii=True)[1:-1] if unicodedata.category(c) in ('Cc', 'Cf', 'Cs') else c for c in line)
            if not line:
                yield b'\n'
            for offset in range(0, len(line), 6400):
                block = line[offset:offset + 6400]
                wrapped = [block[start:start + 100] for start in range(0, len(block), 100)]
                yield ('\n'.join(wrapped) + '\n').encode('utf-8')


def leftovers(report):
    folders = sorted(p.name for p in report.glob('work-*'))
    if folders:
        print('Earlier run left work folders: ' + ', '.join(folders), file=sys.stderr)
        raise Refused('leftover work folders')


def check(args):
    require_self_test()
    outside(args.deny_list)
    report = Path(args.report)
    outside(report)
    if report.exists():
        leftovers(report)
        raise Refused('report already exists')
    report.mkdir(mode=0o700)
    approval, result, files, status = evaluate(args, report, os.urandom(32).hex())
    write_private(report / 'report.json', json_chunks(result))
    write_private(report / 'files.json', dumps(files))
    write_private(report / 'report.txt', report_chunks(result, files))
    print(NOTICE)
    print('findings: ' + json.dumps(result['findings'], ensure_ascii=True))
    print('short entries: ' + ', '.join(map(str, result['short_entries'])))
    print('new list digest: ' + result['digest'])
    print('new list counts: ' + json.dumps(result['counts'], sort_keys=True))
    if not status:
        encoded = dumps(approval)
        write_private(report / 'approval.json', encoded)
        print('approval digest: ' + sha(encoded))
    return status


def isolated_prefix():
    # Environment assignments are shell-quoted individually. No inherited Git
    # override, configuration or helper can reach the printed push.
    env = dict(PATH=os.defpath,
               GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
               GIT_CONFIG_SYSTEM=os.devnull, GIT_NO_REPLACE_OBJECTS='1', GIT_TERMINAL_PROMPT='0')
    return 'env -i HOME="${HOME:?HOME is required}" ' + ' '.join(shlex.quote(k + '=' + v) for k, v in env.items())


def before_push(args):
    require_self_test()
    raw = Path(args.approval).read_bytes()
    if sha(raw) != args.digest:
        raise Refused('approval digest mismatch')
    approved = read_json(raw)
    report = Path(args.approval).parent
    outside(report)
    leftovers(report)
    args.base, args.manifest = approved['base'], approved['manifest_path']
    actual, result, _, status = evaluate(args, report, approved['salt'])
    if status or actual != approved:
        raise Refused('approved inputs changed')
    existing = run(['git', 'ls-remote', '--heads', '--', args.public_url, 'refs/heads/' + args.branch], cwd=report)
    if args.branch == 'main' or existing.returncode or existing.stdout.strip():
        raise Refused('remote branch exists or could not be read')
    folder = Path(tempfile.mkdtemp(prefix='push-', dir=report))
    with public_repository(args, folder) as (repo, base, commit, main):
        if commit != approved['commit'] or main != approved['public_main']:
            raise Refused('public or candidate commit changed')
        # Give the approved commit a durable ref; no source refs, tags, hooks or
        # configuration are copied. Fetch has already materialized raw objects.
        git(repo, 'update-ref', 'refs/heads/approved', commit)
    pr = Path(args.pr_text).read_bytes()
    if sha(pr) != approved['pr_text_sha256']:
        raise Refused('pull request text changed')
    copy = folder / 'pr.txt'
    write_private(copy, pr)
    git_program = shutil.which('git') or 'git'
    gh_program = shutil.which('gh') or 'gh'
    command = [git_program, '-C', str(repo), '-c', 'core.hooksPath=' + os.devnull,
               '-c', 'credential.helper=', '-c', 'credential.helper=!' + shlex.quote(gh_program) + ' auth git-credential',
               '-c', 'push.followTags=false', '-c', 'push.recurseSubmodules=no',
               'push', '--no-follow-tags', '--force-with-lease=refs/heads/' + args.branch + ':',
               '--', args.public_url, commit + ':refs/heads/' + args.branch]
    print(isolated_prefix() + ' ' + shlex.join(command))
    print(isolated_prefix() + ' ' + shlex.join([gh_program, 'pr', 'create', '--repo', args.public_url,
        '--head', args.branch, '--base', 'main', '--title', args.pr_title, '--body-file', str(copy)]))
    return 0


def main():
    def interrupted(signum, frame):
        raise Interrupted()
    for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, interrupted)
    parser = Parser(description=__doc__)
    sub = parser.add_subparsers(dest='mode', required=True)
    checking = sub.add_parser('check')
    pushing = sub.add_parser('before-push')
    for command in (checking, pushing):
        for name in ('repo', 'commit', 'public-url', 'branch', 'pr-title', 'pr-text', 'deny-list'):
            command.add_argument('--' + name, required=True)
        for name in ('expected-cases', 'expected-mistakes'):
            command.add_argument('--' + name, type=int, required=True)
        command.add_argument('--workers', type=int, default=4)
        command.add_argument('--allow-signature', action='store_true')
        command.add_argument('--dispositions', '--answers', dest='dispositions')
    for name in ('base', 'manifest', 'report'):
        checking.add_argument('--' + name, required=True)
    for name in ('approval', 'digest'):
        pushing.add_argument('--' + name, required=True)
    old_umask = os.umask(0o077)
    try:
        args = parser.parse_args()
        if not 1 <= args.workers <= 32:
            raise Refused('worker count')
        if args.expected_cases < 0 or args.expected_mistakes < 0:
            raise Refused('negative totals')
        if run(['git', 'check-ref-format', '--branch', args.branch]).returncode:
            raise Refused('branch')
        outside(args.deny_list)
        return check(args) if args.mode == 'check' else before_push(args)
    except (Exception, Interrupted) as error:
        # Entry values and scanner payloads must never appear in diagnostics.
        detail = ': ' + str(error) if isinstance(error, Refused) else ''
        print('refused: ' + type(error).__name__ + detail, file=sys.stderr)
        return 2
    finally:
        os.umask(old_umask)


if __name__ == '__main__':
    sys.exit(main())
