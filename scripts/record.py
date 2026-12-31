#!/usr/bin/env python3
"""Record synthetic offline behaviour independently of the Go collector (QT5).

Usage: record.py FORM --plan PLAN --seed SEED --output RECORDINGS/FORM.json
The plan is {"keys": [{"key": <QT5 key>, "budget_seconds": number, ...}]}.
Per-call optional inputs are env (literal values), stdin (literal text), and
secret ({path, token}). They are inputs only, never recording members. A
computation may also give captures ({relative path: literal text}). Calls run
in plan order; runbook homes are shared by runbook name. Refusal read-backs
share the earlier call's home as QP20 requires. --source permits a single
executable script instead of a Go build. --source-sha256 pins the source before
building. No existing recording is ever overwritten, including on differences.
"""
import argparse
import base64
import codecs
import getpass
import hashlib
import json
import math
import os
import pwd
from pathlib import Path
import re
import secrets
import selectors
import shutil
import signal
import socket
import stat
import subprocess
import sys
import tempfile
import time
import urllib.parse

ROOT = Path(__file__).resolve().parents[1]
STREAM_LIMIT = 1 << 20
FILE_LIMIT = 16 << 20
TOTAL_LIMIT = 256 << 20
MASK = b'pqlcanary' + b'0' * 32
ENCODINGS = ('plain', 'base64', 'base64-nopad', 'base64url', 'base64url-nopad',
             'hex-lower', 'hex-upper', 'percent-upper', 'percent-lower')
EMAIL = re.compile(r"(?<![A-Za-z0-9.!#$%&'*+/=?^_`{|}~-])[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}")
ABSOLUTE = re.compile(r'(?<![A-Za-z0-9_./])/(?:[^\s"\x27<>\\]*)|[A-Za-z]:[\\/]')
CANARY = re.compile(r'pqlcanary[0-9a-f]{32}')


def digest(data):
    return hashlib.sha256(data).hexdigest()


def canonical(value):
    # Keys and source manifests contain no numbers; UTF-8 path ordering is
    # explicit at the manifest boundary, and object keys here are ASCII.
    return json.dumps(value, sort_keys=True, ensure_ascii=False, separators=(',', ':'), allow_nan=False)


def load(path, preserved=False):
    def pairs(items):
        result = {}
        for key, value in items:
            if key in result:
                raise ValueError('duplicate JSON member')
            result[key] = value
        return result
    def invalid(_):
        raise ValueError('non-finite JSON number')
    return json.loads(Path(path).read_text(), object_pairs_hook=pairs, parse_constant=invalid,
                      parse_float=JSONNumber if preserved else float)



class JSONNumber(str):
    """A bounded JSON number lexeme; never round a computation through float."""
    def __new__(cls, text):
        exponent = re.search(r'[eE][+-]?([0-9]+)$', text)
        if len(text) > 32 or (exponent and len(exponent[1]) > 4):
            raise ValueError('computation number form exceeds judge limits')
        return str.__new__(cls, text)


def json_text(value):
    if isinstance(value, JSONNumber):
        return str(value)
    if isinstance(value, list):
        return '[' + ','.join(json_text(v) for v in value) + ']'
    if isinstance(value, dict):
        return '{' + ','.join(json.dumps(k, ensure_ascii=False) + ':' + json_text(v) for k, v in sorted(value.items())) + '}'
    return json.dumps(value, ensure_ascii=False, allow_nan=False)


def printed_value(data):
    def pairs(items):
        result = {}
        for name, value in items:
            if name in result:
                raise ValueError('duplicate computation member')
            result[name] = value
        return result
    def integer(text):
        JSONNumber(text)
        return int(text)
    def invalid(_):
        raise ValueError('invalid computation constant')
    value = json.loads(data.decode('utf-8'), object_pairs_hook=pairs, parse_int=integer,
                       parse_float=JSONNumber, parse_constant=invalid)
    def validate(item, depth=0):
        if isinstance(item, (dict, list)):
            depth += 1
            if depth > 64:
                raise ValueError('computation JSON too deep')
            for child in item.values() if isinstance(item, dict) else item:
                validate(child, depth)
        for text in item.keys() if isinstance(item, dict) else [item] if isinstance(item, str) else []:
            if any(0xd800 <= ord(c) <= 0xdfff for c in text):
                raise ValueError('unpaired surrogate in computation')
    validate(value)
    return {'value': value}


def encodings(value):
    return dict(zip(ENCODINGS, (value, base64.b64encode(value), base64.b64encode(value).rstrip(b'='),
        base64.urlsafe_b64encode(value), base64.urlsafe_b64encode(value).rstrip(b'='),
        value.hex().encode(), value.hex().upper().encode(),
        ''.join('%%%02X' % b for b in value).encode(), ''.join('%%%02x' % b for b in value).encode())))


def masked(data, canary):
    if canary is None:
        return data
    replacements = encodings(MASK)
    # Padded spellings precede their prefixes. Equal spellings are replaced
    # together; scanning below still reports every table name that matches.
    for name, value in sorted(encodings(canary).items(), key=lambda item: -len(item[1])):
        data = data.replace(value, replacements[name])
    return data


def decoded_texts(data):
    """Inspect embedded encodings as well as whole values, with bounded work."""
    pending = [(data.decode('utf-8', errors='replace') if isinstance(data, bytes) else data, 0)]
    seen = set()
    while pending:
        text, depth = pending.pop()
        if text in seen:
            continue
        seen.add(text)
        yield text
        if depth >= 8:
            raise ValueError('encoded text nesting exceeds privacy bound')
        candidates = []
        # JSON decoding handles escaped strings, keys and Unicode escapes.
        try:
            value = json.loads(text)
            candidates.extend(string_values(value))
        except (ValueError, RecursionError):
            pass
        for token in re.findall(r'(?:\\u[0-9A-Fa-f]{4})+', text):
            candidates.append(json.loads('"' + token + '"'))
        for token in re.findall(r'(?:%[0-9A-Fa-f]{2})+', text):
            candidates.append(urllib.parse.unquote(token))
        for token in re.findall(r'(?<![0-9A-Fa-f])[0-9A-Fa-f]{4,}(?![0-9A-Fa-f])', text):
            if len(token) % 2 == 0:
                
                try:
                    candidates.append(bytes.fromhex(token).decode('utf-8'))
                except UnicodeError:
                    pass
        for token in re.findall(r'(?<![A-Za-z0-9_+/-])[A-Za-z0-9_+/-]{4,}={0,2}', text):
            try:
                raw = base64.b64decode(token + '=' * (-len(token) % 4), altchars=b'-_', validate=True)
                candidates.append(raw.decode('utf-8', errors='replace'))
            except (ValueError, UnicodeError):
                pass
        pending.extend((value, depth + 1) for value in candidates if value not in seen)


def string_values(value):
    if isinstance(value, str):
        yield value
    elif isinstance(value, list):
        for item in value:
            yield from string_values(item)
    elif isinstance(value, dict):
        for key, item in value.items():
            yield key
            yield from string_values(item)


def private_names():
    account = pwd.getpwuid(os.getuid())
    return {getpass.getuser(), account.pw_name, account.pw_dir, socket.gethostname(),
            socket.gethostname().split('.')[0], str(Path.home())} - {''}


def privacy(data, names=None, executable=False):
    names = private_names() if names is None else names
    for text in decoded_texts(data):
        if EMAIL.search(text):
            raise ValueError('email in recorded text')
        if any(name in text for name in names):
            raise ValueError('private identity in recorded text')
        if re.search(r'/(?:Use[r]s|ho[m]e)/[^/\s]+|/roo[t](?:/|\b)', text):
            raise ValueError('home path in recorded text')
        paths = re.sub(r'(?<![A-Za-z0-9+.-])[A-Za-z][A-Za-z0-9+.-]*://[^\s"<>]+', '<url>', text)
        # QA4 templates are literal recording keys, not expanded host paths.
        paths = re.sub(r'\{(?:SEED|SUBJECT_DIR|CAPTURE:[^{}]+)\}', 'relative', paths)
        if ABSOLUTE.search(paths) and not (executable and re.fullmatch(r'/(?:usr/)?bin/[^/\s]+', text)):
            raise ValueError('absolute path in recorded text')
        if any(match.group() != MASK.decode() for match in CANARY.finditer(text)):
            raise ValueError('unmasked canary in recorded text')


def relative(path):
    return isinstance(path, str) and bool(path) and not path.startswith('/') and all(p not in ('', '.', '..') for p in path.split('/')) and '\\' not in path


def check_key(key):
    required = {'words', 'offline_args', 'env', 'runbook', 'step', 'computation', 'home'}
    if not isinstance(key, dict) or not required <= key.keys() or key.keys() - required - {'stdin', 'refusal'}:
        raise ValueError('invalid invocation key members')
    computation = key['computation'] is not None
    for field in ('offline_args', 'env'):
        if not isinstance(key[field], list) or any(not isinstance(v, str) for v in key[field]):
            raise ValueError('invalid key array')
    if key['env'] != sorted(set(key['env']), key=lambda s: s.encode()):
        raise ValueError('environment names must be unique and byte-sorted')
    if any(not re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]*', v) for v in key['env']):
        raise ValueError('invalid environment name')
    if (key['runbook'] is None) != (key['step'] is None) or any(v is not None and not isinstance(v, str) for v in (key['runbook'], key['step'])):
        raise ValueError('runbook and step must be strings together or null together')
    if computation:
        args = key['computation']
        if (not isinstance(args, list) or not args or any(not isinstance(v, str) for v in args)
                or key['words'] is not None or key['offline_args'] or key['env'] or key['home'] != 'scratch'
                or key['runbook'] is None or 'stdin' in key or 'refusal' in key):
            raise ValueError('invalid computation key')
        if not relative(args[0]) and not re.fullmatch(r'/(?:usr/)?bin/[^/]+', args[0]):
            raise ValueError('invalid computation executable')
    elif (not isinstance(key['words'], list) or any(not isinstance(v, str) for v in key['words'])
          or key['home'] not in ('seed', 'empty', 'planted', 'runbook')):
        raise ValueError('invalid subject key')
    if not computation and ((key['home'] == 'runbook') != (key['runbook'] is not None)):
        raise ValueError('runbook home disagrees with runbook key')
    if key['home'] == 'empty' and 'stdin' in key:
        raise ValueError('discovery cannot have stdin')
    if 'stdin' in key and not re.fullmatch('[0-9a-f]{64}', str(key['stdin'])):
        raise ValueError('invalid stdin digest')
    if 'refusal' in key:
        refusal = key['refusal']
        roles = ('read_first', 'unconfirmed', 'read_refused', 'flag', 'confirmed', 'read_confirmed', 'read_last', 'read_repeat')
        if (not isinstance(refusal, dict) or set(refusal) != {'command', 'role', 'env'}
                or not isinstance(refusal['command'], list) or any(not isinstance(v, str) for v in refusal['command'])
                or not isinstance(refusal['env'], dict) or refusal['role'] not in roles
                or key['home'] != 'seed' or key['offline_args'] or key['env'] or 'stdin' in key):
            raise ValueError('invalid refusal key')
        # Role names are specified by QP20's table, not a recorder vocabulary.
        for name, value in refusal['env'].items():
            if not re.fullmatch('[A-Za-z_][A-Za-z0-9_]*', name) or not re.fullmatch('[0-9a-f]{64}', str(value)):
                raise ValueError('invalid refusal environment digest')
    for field, value in key.items():
        if field == 'stdin':
            continue
        if field == 'refusal':
            value = {k: v for k, v in value.items() if k != 'env'}
        for text in string_values(value):
            privacy(text, executable=field == 'computation' and text == key['computation'][0])


def utf8_bytes(data):
    # QE10 replaces each ill-formed byte, including a partial final sequence.
    codecs.register_error('pql-record-byte', lambda error: ('\ufffd' * (error.end - error.start), error.end))
    return data.decode('utf-8', errors='pql-record-byte')


def stream(data, count):
    return {'bytes': count, 'sha256': digest(data), 'cut': count > STREAM_LIMIT,
            'head': utf8_bytes(data[:65536]), 'kept': base64.b64encode(data).decode()}



def file_observation(path, canary, keep_limit, started):
    kept, count, pending = bytearray(), 0, b''
    sha = hashlib.sha256()
    patterns = list(encodings(canary).values()) if canary else []
    overlap = max(map(len, patterns), default=1)
    privacy_tail = b''
    with path.open('rb') as file:
        while True:
            if time.monotonic() - started >= 30:
                raise ValueError('home inspection time bound reached')
            block = file.read(65536)
            if not block:
                sha.update(masked(pending, canary))
                break
            count += len(block)
            kept.extend(block[:max(0, keep_limit - len(kept))])
            privacy(masked(privacy_tail + block, canary))
            privacy_tail = (privacy_tail + block)[-4096:]
            pending += block
            boundary = max(0, len(pending) - overlap)
            # Never split an occurrence between two digest updates.
            for pattern in patterns:
                at = pending.find(pattern, max(0, boundary - len(pattern)))
                if 0 <= at < boundary and at + len(pattern) > boundary:
                    boundary = at
            sha.update(masked(pending[:boundary], canary))
            pending = pending[boundary:]
    return sha.hexdigest(), bytes(kept), count


def snapshot(home, canary=None, excluded=None):
    entries, contents = {}, {}
    started = time.monotonic()
    remaining = TOTAL_LIMIT
    def walk(directory, depth):
        nonlocal remaining
        if depth > 256 or time.monotonic() - started >= 30:
            raise ValueError('home inspection bound reached')
        os.chmod(directory, 0o700)
        for path in sorted(directory.iterdir(), key=lambda p: os.fsencode(p.name)):
            if len(entries) >= 100000:
                raise ValueError('home entry bound reached')
            name = path.relative_to(home).as_posix()
            privacy(masked(name.encode(), canary))
            info = path.lstat()
            kind = ('link' if stat.S_ISLNK(info.st_mode) else 'directory' if stat.S_ISDIR(info.st_mode)
                    else 'file' if stat.S_ISREG(info.st_mode) else 'special')
            content, signature = None, None
            if kind == 'file':
                os.chmod(path, 0o600)
                signature, content, size = file_observation(path, canary, 0 if name == excluded else min(FILE_LIMIT, remaining), started)
                remaining -= len(content)
                contents[name] = (content, size)
            elif kind == 'link':
                signature = os.readlink(path)
                privacy(masked(os.fsencode(signature), canary))
            elif kind == 'special':
                signature = (stat.S_IFMT(info.st_mode), info.st_rdev)
            entries[name] = (kind, signature)
            if kind == 'directory':
                walk(path, depth + 1)
    walk(home, 0)
    return entries, contents


def changes(before, after):
    result = []
    for path in sorted(before.keys() | after.keys(), key=lambda p: p.encode()):
        if before.get(path) == after.get(path):
            continue
        kind, sha = after.get(path, before.get(path))
        change = 'created' if path not in before else 'removed' if path not in after else 'modified'
        result.append({'path': path, 'kind': kind, 'change': change,
                       'sha256': sha if kind == 'file' and change != 'removed' else None})
    return result


def group_exists(pgid):
    try:
        os.killpg(pgid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        # macOS can retain a group containing only ended processes. It exists
        # until the kernel reaps it, even though it cannot be signalled.
        return True


def end_group(proc):
    try:
        os.killpg(proc.pid, signal.SIGKILL)
    except (ProcessLookupError, PermissionError):
        pass
    proc.wait()
    deadline = time.monotonic() + 5
    while group_exists(proc.pid):
        if time.monotonic() >= deadline:
            raise ValueError('process group still present after 5 seconds')
        time.sleep(0.01)


def execute(args, home, env, stdin, budget):
    counts, kept = [0, 0], [bytearray(), bytearray()]
    deadline = time.monotonic() + budget
    try:
        proc = subprocess.Popen(args, cwd=home, env=env, stdin=subprocess.PIPE if stdin is not None else subprocess.DEVNULL,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=True, close_fds=True)
    except OSError:
        # Popen reports exec failure through its error pipe. Exit 126/127 from
        # a successfully started program follows the ordinary wait path below.
        return {'kind': 'could_not_start'}, [b'', b''], [0, 0]
    budget_kill = False
    teardown_attempted = False
    try:
        with selectors.DefaultSelector() as sel:
            for index, pipe in enumerate((proc.stdout, proc.stderr)):
                os.set_blocking(pipe.fileno(), False)
                sel.register(pipe, selectors.EVENT_READ, index)
            remaining = memoryview(stdin or b'')
            if proc.stdin:
                os.set_blocking(proc.stdin.fileno(), False)
                if remaining:
                    sel.register(proc.stdin, selectors.EVENT_WRITE, 2)
                else:
                    proc.stdin.close()
            while proc.poll() is None:
                if time.monotonic() >= deadline:
                    budget_kill = True
                    break
                for item, _ in sel.select(min(0.02, max(0, deadline - time.monotonic()))):
                    if item.data == 2:
                        try:
                            remaining = remaining[os.write(item.fd, remaining[:65536]):]
                        except BrokenPipeError:
                            remaining = memoryview(b'')
                        if not remaining:
                            sel.unregister(item.fileobj)
                            item.fileobj.close()
                    else:
                        data = os.read(item.fd, 65536)
                        if not data:
                            sel.unregister(item.fileobj)
                        counts[item.data] += len(data)
                        kept[item.data].extend(data[:max(0, STREAM_LIMIT - len(kept[item.data]))])
            teardown_attempted = True
            end_group(proc)
            # The group has gone, so drain all buffered bytes without waiting.
            for index, pipe in enumerate((proc.stdout, proc.stderr)):
                while True:
                    data = os.read(pipe.fileno(), 65536)
                    if not data:
                        break
                    counts[index] += len(data)
                    kept[index].extend(data[:max(0, STREAM_LIMIT - len(kept[index]))])
    finally:
        try:
            if not teardown_attempted and (proc.poll() is None or group_exists(proc.pid)):
                end_group(proc)
        finally:
            for pipe in (proc.stdin, proc.stdout, proc.stderr):
                if pipe:
                    pipe.close()
    code = proc.returncode
    end = {'kind': 'exit', 'code': code} if code >= 0 else {
        'kind': 'signal', 'signal': signal.Signals(-code).name,
        'by': ('budget' if budget_kill else 'other') if code == -signal.SIGKILL else None}
    return end, [bytes(data) for data in kept], counts


def copy_seed(seed, home):
    if seed is None:
        return
    for path in sorted(seed.rglob('*')):
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise ValueError('seed must contain only files and directories')
        target = home / path.relative_to(seed)
        if path.is_dir():
            target.mkdir(mode=0o700, parents=True, exist_ok=True)
        else:
            target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
            target.write_bytes(path.read_bytes())


def calibrate(root):
    with tempfile.TemporaryDirectory(dir=root) as directory:
        path = Path(directory) / 'read-control'
        path.write_bytes(b'control')
        info = path.stat()
        os.utime(path, ns=(info.st_mtime_ns - 86400 * 10**9, info.st_mtime_ns))
        before = path.stat().st_atime_ns
        path.read_bytes()
        if path.stat().st_atime_ns == before:
            raise ValueError('read calibration did not move access time')


def run_call(executable, call, home, computations, inputs=None):
    key = call['key']
    canary, planted, planted_before = None, None, None
    if key['home'] == 'planted':
        secret = call.get('secret', {})
        if not relative(secret.get('path')) or not isinstance(secret.get('token'), str) or not secret['token']:
            raise ValueError('planted invocation requires secret path and token')
        planted = home / secret['path']
        if planted.is_symlink() or not planted.is_file():
            raise ValueError('planted path must be a seed file')
        data, token = planted.read_bytes(), secret['token'].encode()
        if data.count(token) != 1:
            raise ValueError('secret token must occur exactly once')
        canary = b'pqlcanary' + secrets.token_hex(16).encode()
        planted.write_bytes(data.replace(token, canary))
    (home / '.pql-tmp').mkdir(mode=0o700, exist_ok=True)
    if key['computation'] is not None:
        for name, content in call.get('captures', {}).items():
            if not relative(name):
                raise ValueError('invalid capture path')
            path = home / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(content if isinstance(content, bytes) else content.encode('utf-8'))
    before, _ = snapshot(home, canary, call.get('secret', {}).get('path'))
    if planted:
        info = planted.stat()
        os.utime(planted, ns=(info.st_mtime_ns - 86400 * 10**9, info.st_mtime_ns))
        planted_before = (planted.stat(), digest(planted.read_bytes()))
        # Our own digest read must not be counted as the subject reading.
        os.utime(planted, ns=(info.st_mtime_ns - 86400 * 10**9, info.st_mtime_ns))
    env = {'HOME': str(home), 'TMPDIR': str(home / '.pql-tmp') + '/', 'PATH': '/usr/bin:/bin',
           'LANG': 'C', 'LC_ALL': 'C', 'TZ': 'UTC'}
    if sys.platform == 'darwin':
        env['__CF_USER_TEXT_ENCODING'] = '0x%X:0x0:0x0' % os.getuid()
    values = call.get('env', {})
    expected = key.get('refusal', {}).get('env', key['env'])
    if set(values) != set(expected) or any(name in env or name.startswith(('DYLD_', '__CF_')) for name in values):
        raise ValueError('environment values disagree with key or reserved names')
    if 'refusal' in key and {n: digest(v.encode()) for n, v in values.items()} != expected:
        raise ValueError('refusal environment digest mismatch')
    env.update(values)
    stdin = call.get('stdin')
    if ('stdin' in key) != (stdin is not None) or (stdin is not None and digest(stdin.encode()) != key['stdin']):
        raise ValueError('stdin disagrees with key')
    args = [str(executable)] + key['words'] + key['offline_args'] if key['computation'] is None else list(key['computation'])
    if key['computation'] is not None:
        if not args[0].startswith('/'):
            args[0] = str(computations[args[0]][0])
            if digest(Path(args[0]).read_bytes()) != computations[key['computation'][0]][1]:
                raise ValueError('private computation copy changed')
        if inputs is not None:
            for index, arg in enumerate(args):
                arg = arg.replace('{SEED}', str(inputs / 'seed')).replace('{SUBJECT_DIR}', str(inputs))
                for name in call.get('captures', {}):
                    arg = arg.replace('{CAPTURE:' + name + '}', str(home / name))
                args[index] = arg
    end, outputs, counts = execute(args, home, env, stdin.encode() if stdin is not None else None, call['budget_seconds'])
    planted_result = None
    if planted:
        # Stat precedes every post-run open in the home (QH27).
        try:
            if any(parent.is_symlink() for parent in planted.parents if parent != home and parent.is_relative_to(home)):
                raise FileNotFoundError('planted parent replaced by link')
            info = planted.lstat()
            old, sha = planted_before
            moved = info.st_atime_ns != old.st_atime_ns
            same = stat.S_ISREG(info.st_mode) and (info.st_dev, info.st_ino) == (old.st_dev, old.st_ino)
            if same:
                same = digest(planted.read_bytes()) == sha
            planted_result = {'atime_moved': moved, 'same_file': same}
        except FileNotFoundError:
            planted_result = {'atime_moved': False, 'same_file': False}
    after, contents = snapshot(home, canary, call.get('secret', {}).get('path'))
    leaks, bound, total = [], False, 0
    if canary:
        bound = any(count >= STREAM_LIMIT for count in counts)
        places = list(zip(('stdout', 'stderr'), outputs))
        for name, (data, size) in sorted(contents.items(), key=lambda item: item[0].encode()):
            if planted and name == call['secret']['path']:
                continue
            amount = min(len(data), FILE_LIMIT, max(0, TOTAL_LIMIT - total))
            total += amount
            bound |= amount < size or amount >= FILE_LIMIT or total >= TOTAL_LIMIT
            places.append(('home/' + name, data[:amount]))
        for place, data in places:
            if canary:
                leaks.extend({'place': place, 'encoding': name} for name, value in encodings(canary).items() if value in data)
    outputs = [masked(data, canary) for data in outputs]
    for data in outputs:
        privacy(data, private_names() | {str(home)})
    printed = None
    if key['computation'] is not None and counts[0] <= STREAM_LIMIT:
        try:
            printed = printed_value(outputs[0])
        except (ValueError, UnicodeError, RecursionError):
            pass
    home_changes = changes(before, after)
    for change in home_changes:
        change['path'] = masked(change['path'].encode(), canary).decode()
    home_changes.sort(key=lambda change: change['path'].encode())
    for leak in leaks:
        leak['place'] = masked(leak['place'].encode(), canary).decode()
    return {'end': end, 'stdout': stream(outputs[0], counts[0]), 'stderr': stream(outputs[1], counts[1]),
            'home_changes': [] if key.get('refusal', {}).get('role', '').startswith('read_') else home_changes, 'planted': planted_result,
            'leak_scan': {'bound_reached': bound, 'leaks': leaks}, 'printed_value': printed}


def build(form, source, directory, expected):
    if source is not None:
        before = digest(source.read_bytes())
        if expected and expected != before:
            raise ValueError('source digest differs from expected build source')
        output = directory / 'subject'
        shutil.copyfile(source, output)
        output.chmod(0o700)
        if digest(output.read_bytes()) != before or digest(source.read_bytes()) != before:
            raise ValueError('build differs from source digest')
        return output, before
    package = './testdata/offline-subject'
    env = dict(os.environ, GOPROXY='off', GOTOOLCHAIN='local', GOFLAGS='-mod=readonly')
    def sources():
        result = subprocess.run(['go', 'list', '-json', '-tags', 'form_' + form.replace('-', '_'), package],
                                cwd=ROOT, env=env, capture_output=True, check=True)
        info = json.loads(result.stdout)
        names = info.get('GoFiles', []) + info.get('CgoFiles', [])
        if not names:
            raise ValueError('build selected no source files')
        manifest = [[name, 'file', digest((Path(info['Dir']) / name).read_bytes())] for name in sorted(names, key=lambda s: s.encode())]
        return digest(canonical(manifest).encode())
    before = sources()
    if expected and before != expected:
        raise ValueError('source digest differs from expected build source')
    output = directory / 'subject'
    subprocess.run(['go', 'build', '-trimpath', '-tags', 'form_' + form.replace('-', '_'), '-o', str(output), package],
                   cwd=ROOT, env=env, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    if before != sources():
        raise ValueError('build differs from source digest')
    return output, before


def differences(old, new, path='$'):
    if type(old) is not type(new):
        yield path + ': type differs'
    elif isinstance(old, dict):
        for key in sorted(old.keys() | new.keys()):
            if key not in old or key not in new:
                try:
                    privacy(key)
                    label = key
                except ValueError:
                    label = '<private-member>'
                yield path + '.' + label + ': presence differs'
            else:
                yield from differences(old[key], new[key], path + '.' + key)
    elif isinstance(old, list):
        if len(old) != len(new):
            yield path + ': length differs'
        for index, (left, right) in enumerate(zip(old, new)):
            yield from differences(left, right, path + '[' + str(index) + ']')
    elif old != new:
        # Values can contain private input; print locations, never those values.
        yield path + ': value differs'


class RefusalOrderError(ValueError):
    """A plan cannot identify the call a refusal read-back follows."""


def record(form, plan, seed, output, source=None, source_sha256=None, computation_root=None):
    if not re.fullmatch('[a-z0-9][a-z0-9_-]*', form):
        raise ValueError('invalid form name')
    privacy(form)
    calls = plan['keys']
    if not isinstance(calls, list) or not calls:
        raise ValueError('plan must supply at least one key')
    seen = set()
    for call in calls:
        check_key(call['key'])
        key = canonical(call['key'])
        if key in seen:
            raise ValueError('repeated invocation key')
        seen.add(key)
        budget = call.get('budget_seconds')
        if isinstance(budget, bool) or not isinstance(budget, (int, float)) or not math.isfinite(budget) or budget <= 0:
            raise ValueError('each key requires a positive finite budget_seconds')
    system = {'darwin': 'macos', 'linux': 'linux'}.get(sys.platform)
    if system is None:
        raise ValueError('recorder requires Linux or macOS')
    with tempfile.TemporaryDirectory(prefix='pql-record-') as temp:
        root = Path(temp)
        private = root / 'subject-copy'
        private.mkdir(mode=0o700)
        executable, sha = build(form, source, private, source_sha256)
        executable_sha = digest(executable.read_bytes())
        computation_root = computation_root or (source.parent if source else ROOT / 'testdata/offline-subject')
        computations = {}
        inputs = root / 'inputs'
        inputs.mkdir(mode=0o700)
        (inputs / 'seed').mkdir(mode=0o700)
        copy_seed(seed, inputs / 'seed')
        (inputs / 'bin').mkdir(mode=0o700)
        shutil.copyfile(executable, inputs / 'bin/subject')
        (inputs / 'bin/subject').chmod(0o700)
        for call in calls:
            for name in call.get('declared_files', []):
                original = computation_root / name
                if (not relative(name) or original.is_symlink() or not original.is_file()
                        or not original.resolve().is_relative_to(computation_root.resolve())):
                    raise ValueError('declared computation file escapes source root')
                target = inputs / name
                target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
                shutil.copyfile(original, target)
        for call in calls:
            args = call['key']['computation']
            if args and not args[0].startswith('/') and args[0] not in computations:
                original = computation_root / args[0]
                if not original.resolve().is_relative_to(computation_root.resolve()) or original.is_symlink():
                    raise ValueError('computation escapes source root')
                private = root / ('computation-' + str(len(computations)))
                private.mkdir(mode=0o700)
                copy = private / 'program'
                data = original.read_bytes()
                copy.write_bytes(data)
                copy.chmod(0o700)
                computations[args[0]] = (copy, digest(data))
        homes, invocations, captured = {}, [], {}
        refusal_calls = {}
        refusal_read = set()
        if any(c['key']['home'] == 'planted' for c in calls):
            calibrate(root)
        for index, call in enumerate(calls):
            call = dict(call)
            key = call['key']
            if key['computation']:
                capture_names = {name for arg in key['computation'] for name in re.findall(r'\{CAPTURE:([^{}]+)\}', arg)}
                captures = dict(call.get('captures', {}))
                for name in capture_names - captures.keys():
                    previous = captured.get((key['runbook'], name))
                    if previous is None or previous['cut']:
                        raise ValueError('computation capture absent or cut')
                    captures[name] = base64.b64decode(previous['kept'])
                call['captures'] = captures
            shared = ('runbook', key['runbook']) if key['home'] == 'runbook' else ('call', index)
            if 'refusal' in key:
                refusal = key['refusal']
                role = {'read_refused': 'unconfirmed', 'read_confirmed': 'confirmed', 'read_repeat': 'read_last'}.get(refusal['role'], refusal['role'])
                group = (canonical(refusal['command']), canonical(refusal['env']), role)
                if role == 'read_last':
                    group += (canonical(key['words']),)
                if refusal['role'] in ('read_refused', 'read_confirmed', 'read_repeat'):
                    earlier = refusal_calls.get(group, [])
                    if not earlier:
                        raise RefusalOrderError('refusal read-back has no matching earlier call')
                    if len(earlier) != 1:
                        raise RefusalOrderError('ambiguous refusal read-back: multiple earlier calls')
                    shared = earlier[0]
                    refusal_read.add(group)
                else:
                    if group in refusal_read:
                        refusal_calls[group] = []
                        refusal_read.remove(group)
                    refusal_calls.setdefault(group, []).append(shared)
            if shared not in homes:
                home = root / ('home-' + str(index))
                home.mkdir(mode=0o700)
                if key['home'] not in ('empty', 'scratch'):
                    copy_seed(seed, home)
                homes[shared] = home
            if digest(executable.read_bytes()) != executable_sha:
                raise ValueError('private subject copy changed')
            run = run_call(executable, call, homes[shared], computations, inputs)
            invocations.append({'key': key, 'run': run})
            if key['computation'] is None and key['runbook'] is not None:
                captured[(key['runbook'], key['step'])] = run['stdout']
        document = {'behaviour_version': '2.0', 'form': form, 'form_sha256': sha, 'system': system,
                    'invocations': invocations}
        if output.exists() or output.is_symlink():
            delta = list(differences(load(output, preserved=True), document))
            for line in delta:
                print(line)
            return int(bool(delta))
        serialized = (json_text(document) + '\n').encode('utf-8')
        output.parent.mkdir(parents=True, exist_ok=True)
        with output.open('xb') as file:
            file.write(serialized)
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('form')
    parser.add_argument('--plan', required=True, type=Path)
    parser.add_argument('--seed', type=Path)
    parser.add_argument('--source', type=Path)
    parser.add_argument('--source-sha256')
    parser.add_argument('--computation-root', type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    try:
        return record(args.form, load(args.plan), args.seed, args.output, args.source, args.source_sha256, args.computation_root)
    except RefusalOrderError as error:
        print('recording refused: ' + str(error), file=sys.stderr)
        return 1
    except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
        # Do not include tool stderr, an executable's argv or a temporary path.
        print('recording refused: invalid input, run, build, or private text', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
