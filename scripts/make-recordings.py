#!/usr/bin/env python3
"""Independent fixture oracle. Never loads, executes, or reads Go source.

Definitions supply facts (including illustrative binary/subject digests), argv,
request order and intervals. Resource switch overrides have the fixture's shape.
Responses use compact sorted JSON plus LF. No network or subject is consulted.
"""
import argparse
import base64
import copy
import hashlib
import json
import math
import os
from pathlib import Path
import re
from urllib.parse import parse_qs, quote, quote_plus, unquote, urlsplit

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
IDENTITY_PATH = '/.well-known/pql-fake-api-identity'
IDENTITY = 'pql-fake-api-identity-1'


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':'), ensure_ascii=False)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def token(spec):
    """Expand only the runtime shape witnesses documented by the fixtures."""
    digest = hashlib.sha256(spec['seed'].encode()).digest()
    h = digest.hex()
    shape = spec['shape']
    prefixes = {'github': ('gh' + 'p_', 36), 'gitlab': ('gl' + 'pat-', 20),
                'google': ('AI' + 'za', 35), 'stripe': ('sk' + '_live_', 24),
                'npm': ('np' + 'm_', 36), 'slack': ('xo' + 'xb-1234567890-', 20)}
    if shape in prefixes:
        prefix, size = prefixes[shape]
        return prefix + h[:size]
    if shape == 'github_fine':
        return 'github' + '_pat_' + h[:22] + '_' + h[:59]
    if shape == 'aws':
        return 'AK' + 'IA' + h[:16].upper()
    if shape == 'pem':
        return '-----BEGIN ' + 'PRIVATE KEY-----\n' + h + '\n-----END ' + 'PRIVATE KEY-----'
    def b64(data):
        return base64.urlsafe_b64encode(data).decode().rstrip('=')
    if shape == 'synthetic_jwt':
        return ('pql-synthetic-' + b64(b'{"alg":"HS256","typ":"JWT"}') + '.'
                + b64(b'{"sub":"fixture"}') + '.' + b64(digest))
    if shape == 'jwt':
        return b64(b'{"alg":"none"}') + '.' + b64(b'{"sub":"fixture"}') + '.pql-synthetic-' + h[:8]
    raise ValueError('unknown token shape')


def forms(value):
    """Whole-value spellings, including base64 runs at all byte offsets."""
    data = value.encode()
    out = {value, data.hex(), data.hex().upper(), value.replace('/', '\\/'),
           json.dumps(value, ensure_ascii=False)[1:-1]}
    for upper in (False, True):
        fmt = '02X' if upper else '02x'
        out.add(''.join('%' + format(b, fmt) for b in data))
        utf16 = value.encode('utf-16-be')
        out.add(''.join('\\u' + format(int.from_bytes(utf16[i:i+2], 'big'),
                                       '04X' if upper else '04x')
                        for i in range(0, len(utf16), 2)))
    for encoded in (quote(value, safe='-._~'), quote_plus(value, safe='-._~')):
        out.add(encoded)
        out.add(re.sub(r'%[0-9A-F]{2}', lambda m: m[0].lower(), encoded))
    for encoder in (base64.b64encode, base64.urlsafe_b64encode):
        text = encoder(data).decode()
        out.update((text, text.rstrip('=')))
        if len(data) >= 8:
            for offset in range(3):
                text = encoder(b'\0' * offset + data + b'\0\0').decode()
                out.add(text[math.ceil(offset * 8 / 6):(offset + len(data)) * 8 // 6])
    return out - {''}


ANSI = re.compile(r'\x1b\[[0-?]*[ -/]*[@-~]|\x1b.', re.DOTALL)


# Literal patterns from QL47; these are patterns, never expanded credentials.
SHAPES = [
    (r'gh[pousr]_[A-Za-z0-9]{36}', 'A-Za-z0-9_'),
    (r'github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}', 'A-Za-z0-9_'),
    (r'glpat-[A-Za-z0-9_-]{20}', 'A-Za-z0-9_-'),
    (r'xox[abprs]-[0-9]{10,13}-[0-9A-Za-z-]{10,}', '0-9A-Za-z-'),
    (r'(?:AKIA|ASIA)[A-Z0-9]{16}', 'A-Z0-9'),
    (r'AIza[0-9A-Za-z_-]{35}', '0-9A-Za-z_-'),
    (r'(?:sk|rk)_live_[0-9A-Za-z]{24,}', '0-9A-Za-z_'),
    (r'npm_[A-Za-z0-9]{36}', 'A-Za-z0-9_'),
    (r'-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----', 'A-Z-'),
]
SHAPE_PATTERNS = [re.compile('(?<![' + alphabet + '])' + pattern + '(?![' + alphabet + '])')
                  for pattern, alphabet in SHAPES]


class Masker:
    def __init__(self, credentials):
        self.values = []
        self.patterns = []
        self.declared = []
        for credential in credentials:
            self.add(credential['value'], credential.get('form'))

    def add(self, value, form=None):
        if not isinstance(value, str):
            raise ValueError('masked credential must be a string')
        if not value or value in self.values:
            return
        self.values.append(value)
        ordinal = len(self.values)
        self.patterns.extend((s, ordinal, True) for s in forms(value))
        if form:
            random = value[len(form.get('prefix', '')):]
            alphabet = form['alphabet']
            if alphabet == 'printable':
                random = random.rsplit('.', 1)[-1]
            bits = {'alnum': math.log2(62), 'alnum-lower': math.log2(36),
                    'hex-lower': 4, 'hex-upper': 4, 'base64': 6,
                    'base64url': 6, 'digits': math.log2(10), 'printable': 6}[alphabet]
            size = max(16, math.ceil(64 / bits))
            for start in range(len(random) - size + 1):
                for end in range(start + size, len(random) + 1):
                    self.patterns.extend((s, ordinal, False) for s in forms(random[start:end]))

    def text(self, text):
        # Map normalized characters back to their span in the original text.
        views = [(text, list(range(len(text))))]
        for whitespace in (True, False):
            removed = set()
            if whitespace:
                for m in ANSI.finditer(text):
                    removed.update(range(m.start(), m.end()))
            indices = [i for i, c in enumerate(text) if i not in removed and
                       c not in (' \t\n\r\f\v' if whitespace else '\r\n')]
            views.append((''.join(text[i] for i in indices), indices))
        discovered = []
        for view, indices in views:
            for value in self.declared:
                if value not in self.values:
                    for spelling in forms(value):
                        at = view.find(spelling)
                        if at >= 0:
                            discovered.append((indices[at], -len(spelling), value))
            discovered.extend((indices[m.start()], -len(m.group()), m.group())
                              for pattern in SHAPE_PATTERNS for m in pattern.finditer(view))
        for _, _, value in sorted(set(discovered)):
            self.add(value)
        matches = []
        for pattern, ordinal, whole in self.patterns:
            for view, indices in views:
                start = 0
                while (at := view.find(pattern, start)) >= 0:
                    matches.append((indices[at], indices[at + len(pattern) - 1] + 1,
                                    ordinal, whole))
                    start = at + 1
        matches.sort(key=lambda m: (m[0], -(m[1] - m[0]), not m[3], m[2]))
        cursor, result = 0, []
        for start, end, ordinal, _ in matches:
            if start < cursor:
                continue
            result.extend((text[cursor:start], f'pqlmasked{ordinal:08x}'))
            cursor = end
        return ''.join(result) + text[cursor:]

    def tree(self, obj):
        if isinstance(obj, str):
            return self.text(obj)
        if isinstance(obj, list):
            return [self.tree(x) for x in obj]
        if isinstance(obj, dict):
            return {self.text(k): self.tree(v) for k, v in obj.items()}
        return obj

    def headers(self, headers, response=False, kept=(), credential_names=()):
        allowed = {'content-encoding', 'content-length', 'content-type'}
        allowed.update({'cache-control', 'etag', 'last-modified', 'link', 'location',
                        'retry-after', 'vary'} if response else
                       {'accept', 'accept-encoding', 'user-agent'})
        allowed.update(n.lower() for n in kept)
        result = []
        for name, value in headers:
            lower = name.lower()
            if lower in {'authorization', 'proxy-authorization', 'cookie'} or lower in credential_names:
                self.add(value)
                value = self.text(value)
            elif lower == 'set-cookie':
                first, *attributes = value.split(';')
                cookie, equal, secret = first.partition('=')
                self.add(secret)
                value = cookie + equal + self.text(secret)
                if attributes:
                    value += ';' + ';'.join(attributes)
            elif lower in allowed:
                value = self.text(value)
            else:
                value = 'pqlheader'
            result.append([lower if response else name, value])
        return result


class FixtureAPI:
    """Python response rules from testdata/fake-api/README.md and JSON data."""
    def __init__(self, config, origin):
        for resource in config['resources']:
            for rule in resource.get('switches', {}).get('fault_when', []):
                skip = rule.get('skip', 0)
                if type(skip) is not int or skip < 0:
                    raise ValueError('invalid fault skip')
        self.config = copy.deepcopy(config)
        self.origin = origin
        self.base = config.get('base_path', '/api').rstrip('/')
        self.calls, self.counters, self.lists, self.creates = {}, {}, {}, set()

    def presented(self, request):
        c = self.config['credential']
        headers = {k.lower(): v for k, v in request['headers']}
        query = parse_qs(urlsplit(request['target']).query, keep_blank_values=True)
        value = headers.get(c.get('header', '').lower(), '')
        expected = token(c['issued']) if 'issued' in c else c.get('key', '')
        if 'query' in c:
            value = query.get(c['query'], [''])[0]
        if 'cookie' in c:
            cookies = dict(part.strip().split('=', 1) for part in headers.get('cookie', '').split(';') if '=' in part)
            value = cookies.get(c['cookie'], '')
        if 'basic' in c:
            value = headers.get('authorization', '')
            expected = 'Basic ' + base64.b64encode((c['basic']['user'] + ':' + c['basic']['secret']).encode()).decode()
        elif c.get('scheme'):
            scheme, _, rest = value.partition(' ')
            return value, scheme.lower() == c['scheme'].lower() and rest == expected
        return value, value == expected

    def answer(self, request):
        method, target = request['method'], urlsplit(request['target'])
        value, accepted = self.presented(request)
        if target.path == IDENTITY_PATH:
            forbidden = any(k.lower() in {'authorization', 'proxy-authorization', 'cookie'} and v
                            for k, v in request['headers'])
            return (200, [], IDENTITY.encode()) if method == 'GET' and not value and not forbidden else (404, [], b'')
        prefix = self.base + '/'
        parts = target.path[len(prefix):].split('/') if target.path.startswith(prefix) else []
        resource = next((r for r in self.config['resources'] if parts and r['name'] == parts[0]), None)
        if resource is None or len(parts) > 2:
            return 404, [['Content-Type', 'text/plain; charset=utf-8']], b'404 page not found\n'
        s = copy.deepcopy(resource.get('switches', {}))
        headers = []
        for name, values in sorted(s.get('response_headers', {}).items()):
            for v in values if isinstance(values, list) else [values]:
                headers.append([name, token(v['issued']) if isinstance(v, dict) else v])
        def empty(status):
            return status, headers, b''
        if not accepted:
            status = s.get('wrong_key_status' if value else 'absent_key_status', 401)
            if not value or status >= 300:
                return empty(status)
        name = resource['name']
        self.calls[name] = n = self.calls.get(name, 0) + 1
        query = parse_qs(target.query, keep_blank_values=True)
        get = lambda key: query.get(key, [''])[0]
        for i, rule in enumerate(s.get('fault_when', [])):
            m = rule['match']
            if ('cursor' in m and (len(parts) != 1 or get('cursor') != m['cursor']) or
                'id' in m and (method != 'GET' or len(parts) != 2 or unquote(parts[1]) != m['id']) or
                m.get('method', method) != method or
                not unquote(target.path).endswith(m.get('path_suffix', '')) or
                any(query.get(k) != [v] for k, v in m.get('query', {}).items())):
                continue
            counter = (name, i)
            self.counters[counter] = count = self.counters.get(counter, 0) + 1
            if count <= rule.get('skip', 0) or (rule.get('first_n', 0) and count - rule.get('skip', 0) > rule['first_n']):
                continue
            for key in ('delay_ms', 'reset', 'status', 'retry_after', 'redirect', 'redirect_status', 'fault_calls'):
                s.pop(key, None)
            s.update({k: v for k, v in rule.items() if k not in {'match', 'skip', 'first_n'}})
            break
        if s.get('reset'):
            return None, [], b''
        if s.get('status') and (not s.get('fault_calls') or n <= s['fault_calls']):
            if s.get('retry_after'):
                headers.append(['Retry-After', s['retry_after']])
            return empty(s['status'])
        if s.get('redirect'):
            headers.append(['Location', s['redirect'].replace('{SELF}', self.origin).replace('{HOST}', self.config.get('host', ''))])
            return empty(s.get('redirect_status', 302))
        records = resource['records']
        status = 200
        if method == 'POST':
            create = (name, get(s.get('per_grade_param', '')))
            if s.get('repeat_create') and create in self.creates:
                return empty(409)
            self.creates.add(create)
            status, body = 201, {'created': True}
        elif method != 'GET':
            return empty(405)
        elif len(parts) == 2:
            identifier = unquote(parts[1])
            found = next((r for r in records if r.get('id') == identifier), None)
            if s.get('strict_ids') and found is None:
                return empty(404)
            body = copy.deepcopy(found) if s.get('absolute_links') and found else {'id': identifier}
            if s.get('absolute_links'):
                body['self'] = self.origin + prefix + name + '/' + quote(identifier, safe='')
        else:
            self.lists[name] = self.lists.get(name, 0) + 1
            if s.get('grow') and self.lists[name] > s['grow']['after']:
                records.extend(copy.deepcopy(s['grow']['records']))
                resource['switches'].pop('grow')
            raw = get('cursor')
            if raw and not re.fullmatch(r'[+-]?[0-9]+', raw):
                return empty(400)
            offset = int(raw or '0')
            if raw and s.get('cursor_number'):
                cursors = {str(s['cursor_number']): resource['page_size'],
                           str(s['cursor_number'] + s['cursor_step']): 2 * resource['page_size']}
                if raw not in cursors:
                    return empty(400)
                offset = cursors[raw]
            if offset < 0 or offset > len(records) and not s.get('past_end_status'):
                return empty(400)
            if offset >= len(records) and s.get('past_end_status'):
                return empty(s['past_end_status'])
            size = resource['page_size']
            limit = get(s.get('limit_param', ''))
            if re.fullmatch(r'[+]?[0-9]+', limit) and int(limit) > 0:
                size = min(int(limit), len(records))
            end = min(offset + size, len(records))
            page = copy.deepcopy(records[offset:end])
            for i, record in enumerate(page):
                if s.get('absolute_links'):
                    record['self'] = self.origin + prefix + name + '/' + quote(str(record['id']), safe='')
                if s.get('pad_bytes'):
                    record['pad'] = 'x' * (s['pad_bytes'] // len(page) + (i < s['pad_bytes'] % len(page)))
            body = {'records': page, 'end': end == len(records)}
            if end < len(records):
                body['cursor'] = (s['cursor_number'] + (offset // resource['page_size']) * s['cursor_step']
                                  if s.get('cursor_number') else str(end))
                if s.get('links') or s.get('absolute_links'):
                    body['next'] = (self.origin if s.get('absolute_links') else '') + prefix + name + '?cursor=' + str(end)
        if s.get('call_ids'):
            body['call_id'] = str(n)
        if s.get('changing'):
            body['revision'] = n
        if s.get('next_link'):
            body['next'] = s['next_link']
        issued = s.get('issued_credential', s.get('token'))
        if issued:
            body['credential'] = token(issued)
        if s.get('number_echo'):
            number = s['number_echo']
            body.update(number=int(number), longer=int('9' + number), string=number)
            body[number] = 'member'
        if s.get('quoted_echo'):
            body['quoted'] = s['quoted_echo']
        data = (canonical(body) + '\n').encode()
        if s.get('json_lines'):
            data += b'{"line":2}\n'
        if 'raw_body' in s:
            data = base64.b64decode(s['raw_body'])
        # Recordings store decoded bodies, not compressed wire bytes (QL55).
        if s.get('content_encoding') == 'br':
            if s.get('raw_body') != 'CwWAeyJvayI6dHJ1ZX0D':
                raise ValueError('only the documented fixed br fixture can be decoded')
            data = b'{"ok":true}'
        if s.get('content_encoding'):
            headers.append(['Content-Encoding', s['content_encoding']])
        headers.append(['Content-Type', s.get('media_type', 'application/json')])
        return status, headers, data


def pointer_values(data, pointer):
    """QL14 JSON pointers, including wildcard arrays and object members."""
    try:
        value = json.loads(data)
    except (ValueError, UnicodeDecodeError):
        return []
    nodes = [value]
    for raw in pointer.split('/')[1:] if pointer else []:
        part = raw.replace('~1', '/').replace('~0', '~')
        following = []
        for node in nodes:
            if part == '*' and isinstance(node, (list, dict)):
                following.extend(node.values() if isinstance(node, dict) else node)
            elif isinstance(node, dict) and part in node:
                following.append(node[part])
            elif isinstance(node, list) and re.fullmatch(r'0|[1-9][0-9]*', part) and int(part) < len(node):
                following.append(node[int(part)])
        nodes = following
    return [node for node in nodes if isinstance(node, str)]


def body_fields(data, masker):
    if not data:
        return {'body': None, 'body_encoding': None}
    try:
        text = data.decode('utf-8')
    except UnicodeDecodeError:
        # Latin-1 preserves byte indices while masking byte-oriented bodies.
        masked = masker.text(data.decode('latin-1')).encode('latin-1')
        return {'body': base64.b64encode(masked).decode(), 'body_encoding': 'base64'}
    return {'body': masker.text(text), 'body_encoding': 'utf8'}


def content_digest(files):
    paths = set(files)
    for path in files:
        paths.update(str(parent) for parent in Path(path).parents if str(parent) != '.')
    entries = [[p, 'file', sha(files[p])] if p in files else [p, 'directory', None]
               for p in sorted(paths, key=lambda p: p.encode())]
    return sha(canonical(entries).encode())


def generate(definition):
    fixture = (ROOT / 'testdata/fake-api' / definition['fixture']).resolve()
    if not fixture.is_relative_to(ROOT / 'testdata/fake-api'):
        raise ValueError('fixture must be under testdata/fake-api')
    config = json.loads(fixture.read_text())
    for resource in config['resources']:
        resource['switches'].update(definition.get('switches', {}).get(resource['name'], {}))
    origin = definition['origin']
    parsed = urlsplit(origin)
    if parsed.scheme != 'http' or parsed.hostname not in {'127.0.0.1', '::1'} or not parsed.port or parsed.path or parsed.query or parsed.fragment or parsed.username:
        raise ValueError('loopback http origin with fixed port required')
    credentials = definition['credentials']
    if any(not c['value'].startswith('pql-synthetic-') for c in credentials):
        raise ValueError('every supplied value must be synthetic')
    api = FixtureAPI(config, origin)
    if api.answer({'method': 'GET', 'target': IDENTITY_PATH, 'headers': []}) != (200, [], IDENTITY.encode()):
        raise ValueError('identity check failed')
    masker = Masker(credentials)
    for value in definition.get('environment', {}).values():
        if len(value.encode()) >= 8:
            masker.declared.append(value)
    facts = dict(definition['facts'], part='facts', recording_version='1', spec_version=definition['facts'].get('spec_version', '1.4'),
                 origin=origin, base_path=config.get('base_path', '/api'),
                 synthetic={'loopback_identity': True, 'synthetic_credentials': True})
    # QL55: declared and computed fields are neither masked nor scanned.
    files = {'facts.json': (canonical(facts) + '\n').encode()}
    schema = Draft202012Validator(json.loads((KIT / 'schema/recording-set.schema.json').read_text()))
    occurrences = {}
    traffic_texts = []
    for invocation in definition['invocations']:
        words = invocation['argv']
        family, probe = invocation.get('family', 'sync'), invocation.get('probe', 'run')
        signature = canonical([family, probe, words])
        occurrences[signature] = occurrences.get(signature, 0) + 1
        key = {'kind': 'probe', 'family': family, 'probe': probe, 'words': words,
               'occurrence': occurrences[signature]}
        key = invocation.get('key', key)
        rows = []
        for position, request in enumerate(invocation['requests'], 1):
            if not request['target'].startswith('/') or request['target'].startswith('//'):
                raise ValueError('origin-form request target required')
            value, accepted = api.presented(request)
            status, headers, data = api.answer(request)
            if 'raw_body' in request:
                # One request may carry its own body, so that two steps of a runbook can differ.
                data = base64.b64decode(request['raw_body'])
            if 'content_type' in request:
                headers = [h for h in headers if h[0].lower() != 'content-type'] + [['Content-Type', request['content_type']]]
            c = config['credential']
            if value:
                masker.add(value)
            credential_names = {c['header'].lower()} if c.get('header') else set()
            request_headers = masker.headers(request['headers'], credential_names=credential_names)
            # Collect only credential values actually present in this response.
            for part in definition.get('response_credentials', []):
                if isinstance(part, dict):
                    for name, text in headers:
                        if name.lower() == part['header'].lower():
                            masker.add(text)
                else:
                    for text in pointer_values(data, part):
                        masker.add(text)
            # Tokens and issued headers in fixtures are known shape witnesses.
            for resource in config['resources']:
                switches = resource['switches']
                for name in ('token', 'issued_credential'):
                    if name in switches and any(spelling.encode() in data for spelling in forms(token(switches[name])) if spelling):
                        masker.add(token(switches[name]))
                for val in switches.get('response_headers', {}).values():
                    for item in val if isinstance(val, list) else [val]:
                        if isinstance(item, dict) and any(token(item['issued']) == v for _, v in headers):
                            masker.add(token(item['issued']))
            accept = next((v for k, v in request['headers'] if k.lower() == 'accept-encoding'), None)
            req = dict(method=request['method'], target=masker.text(request['target'][len(api.base) + 1:] if request['target'].startswith(api.base + '/') else request['target']),
                       headers=request_headers, accept_encoding={'original': masker.text(accept) if accept is not None else None, 'forwarded': 'gzip, identity'},
                       **body_fields(request.get('body', '').encode(), masker))
            response = None if status is None else dict(status=status,
                headers=masker.headers(headers, response=True, kept=definition.get('kept_headers', []) +
                    [p['header'] for p in definition.get('response_credentials', []) if isinstance(p, dict)]),
                **body_fields(data, masker))
            row = dict(part='exchange', key=key, position=position,
                       **{'class': ('remote-failed' if status is None or status in (408, 429) or status >= 500
                                  else 'remote-refused' if status in (401, 403) and (accepted or not credentials)
                                  else 'answered')},
                       request=req, response=response,
                       credentials=[{'env': c['env'], 'state': 'supplied' if accepted else 'other' if value else 'absent'} for c in credentials],
                       location=None, interval=request['interval'], closed='failed' if status is None else 'completed')
            # Only traffic texts participate in the pre-publication scan. The
            # key's words, ordinals, classes and other engine fields are declared
            # or computed, even when they happen to equal a credential.
            for message in (req, response):
                if message is None:
                    continue
                texts = [text for header in message['headers'] for text in header]
                if message is req:
                    texts.extend([req['target'], req['accept_encoding']['original']])
                body = message['body']
                if body is not None and message['body_encoding'] == 'base64':
                    body = base64.b64decode(body).decode('latin-1')
                texts.append(body)
                traffic_texts.extend(text for text in texts if text is not None)
            schema.validate(row)
            rows.append(canonical(row) + '\n')
        files['exchanges/' + sha(canonical(key).encode()) + '.jsonl'] = ''.join(rows).encode()
    outcomes = {'part': 'outcomes', 'outcomes': definition.get('outcomes', [])}
    schema.validate(facts)
    schema.validate(outcomes)
    files['outcomes.json'] = (canonical(outcomes) + '\n').encode()
    # Scan after all responses have taught the masker their values, including
    # against text retained from an earlier exchange.
    if any(masker.text(text) != text for text in traffic_texts):
        raise ValueError('unmasked value before write')
    files['COMPLETE'] = (content_digest(files) + '\n').encode()
    return files


def write_set(files, output):
    output.mkdir(mode=0o700, parents=True, exist_ok=False)
    for name, data in files.items():
        path = output / name
        path.parent.mkdir(mode=0o700, exist_ok=True)
        partial = path.with_name(path.name + '.partial')
        with partial.open('xb') as stream:
            os.chmod(partial, 0o600)
            stream.write(data)
        if partial.read_bytes() != data:
            raise ValueError('write verification failed')
        partial.rename(path)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('definition', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    write_set(generate(json.loads(args.definition.read_text())), args.output)


if __name__ == '__main__':
    main()
