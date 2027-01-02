"""Bounded, in-memory private-name search. No entry is included in diagnostics.

scan returns a dict with hits, doubtful, refused, refusals, decoded and warnings.
Decoded text is private report material: callers must never publish it. Entry
numbers are one-based. Limits apply independently to each queued item, not to a
whole file or run. self_test must succeed before a caller trusts a clean scan.
"""
import base64
import binascii
import bz2
import html
import hashlib
from html.parser import HTMLParser
import io
import json
import lzma
import quopri
import re
import unicodedata
import urllib.parse
import zipfile
import zlib
from collections import Counter, deque


class LimitError(Exception):
    """An individual item exceeded a caller's limit."""


class UnsupportedEncoding(Exception):
    """A declared encoding cannot be decoded with the standard library."""


class TextContent(HTMLParser):
    """Keep text while respecting quoted attributes and complete comments."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.parts = []

    def handle_data(self, data):
        self.parts.append(data)


def strip_markup(text):
    text = re.sub(r'\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07]*?(?:\x07|\x1b\\)|[PX^_][^\x1b]*\x1b\\|[ -/]*[@-~])', '', text)
    parser = TextContent()
    try:
        parser.feed(text)
        parser.close()
    except (AssertionError, NotImplementedError):
        return html.unescape(text)
    return html.unescape(''.join(parser.parts))


def normalize(text):
    if text.isascii():
        return text.casefold()
    text = ''.join(c for c in text if unicodedata.category(c) != 'Cf')
    return unicodedata.normalize('NFKC', text).casefold()


def signature(data):
    return data.startswith((b'\x1f\x8b', b'BZh', b'\xfd7zXZ\x00', b'PK\x03\x04', b'PK\x05\x06', b'\x28\xb5\x2f\xfd'))


def zlib_header(data):
    return (len(data) >= 2 and data[0] & 15 == 8 and data[0] >> 4 <= 7
            and (256 * data[0] + data[1]) % 31 == 0)


def printable(data):
    text = data.decode('utf-8', 'replace')
    return bool(text) and sum((c.isprintable() or c.isspace()) and c != '\ufffd' and not 0xD800 <= ord(c) <= 0xDFFF for c in text) / len(text) >= .85


def json_strings(text):
    """Iterative lexical traversal: duplicates, NaN and arbitrary depth survive.

    Returns (value, pointer, source line, sibling fields, is key) for string tokens.
    Invalid JSON still has all of its raw text searched by the caller.
    """
    def tokens():
        # A repeated regex alternative over a multi-megabyte string allocates
        # a backtracking frame for every character. Scan quote boundaries instead.
        position = 0
        boundary = re.compile(r'["\\]')
        other = re.compile(r'[^\s{}\[\]:,]+')
        while position < len(text):
            start = position
            char = text[position]
            if char.isspace():
                position += 1
                continue
            if char == '"':
                position += 1
                while position < len(text):
                    match = boundary.search(text, position)
                    if match is None:
                        position = len(text)
                        break
                    position = match.end()
                    if match.group() == '"':
                        break
                    position += 1
            elif char in '{}[]:,':
                position += 1
            else:
                position = other.match(text, position).end()
            yield start, text[start:position]
    stack = []
    records = []
    line, end = 1, 0
    for start, raw in tokens():
        line += text.count('\n', end, start)
        end = start
        frame = stack[-1] if stack else None
        if raw == ',':
            if frame:
                frame['key_next'] = frame['object']
                if not frame['object']:
                    frame['index'] += 1
            continue
        if raw == ':':
            continue
        if raw in ('}', ']'):
            if stack:
                stack.pop()
            continue
        node = None
        if frame:
            part = frame['key'] if frame['object'] else str(frame['index'])
            node = (frame['path'], part)
        if raw in ('{', '['):
            stack.append(dict(object=raw == '{', path=node, key='',
                              key_next=raw == '{', index=0, fields={}))
            continue
        if raw.startswith('"'):
            try:
                value = json.loads(raw)
            except (ValueError, RecursionError):
                continue
            is_key = bool(frame and frame['object'] and frame['key_next'])
            if is_key:
                frame['key'] = value
                frame['key_next'] = False
                node = (frame['path'], value)
            elif frame and frame['object']:
                frame['fields'][frame['key']] = value
            parts = []
            while node is not None:
                node, part = node
                parts.append(part.replace('~', '~0').replace('/', '~1'))
            pointer = '/' + '/'.join(reversed(parts)) if parts else ''
            records.append((value, pointer, line, frame['fields'] if frame else {}, is_key))
    return records


def nul_only(data):
    """Further UTF-16 readings of NULs cannot reveal a non-NUL character."""
    return bool(data) and not data.strip(b'\x00')


def text_reading(data):
    """Choose the one display reading; other readings remain searchable."""
    try:
        text = data.decode('utf-8')
        if all(unicodedata.category(c) not in ('Cc', 'Cs') or c in '\t\r\n' for c in text):
            return text
    except UnicodeError:
        pass
    codecs = ('utf-16',) if data.startswith((b'\xff\xfe', b'\xfe\xff')) else ('utf-16-le', 'utf-16-be')
    for codec in codecs:
        try:
            text = data.decode(codec)
            if text and all(c.isprintable() for c in text) and sum(c.isascii() for c in text) * 2 >= len(text):
                return text
        except UnicodeError:
            pass
    return None


def scan(data, entries, path=None, *, max_bytes=32 * 1024 * 1024,
         max_depth=12, max_children=200000, declared=False, reading=False):
    """Search bytes and path, retaining provenance and private decoded forms.

    A refusal records only an exception class, never its message. Guess failures
    are not errors. Recognized damaged archives and unsupported declarations are.
    The original raw bytes are always searched, including invalid UTF-8.
    Identical byte forms are searched once, retaining the first provenance.
    reading disables name matching and retains decoded_bytes, including binary
    guesses, for the caller's credential search. These bytes are private material.
    """
    result = dict(hits=[], doubtful=[], refused=False, refusals=[], decoded=[], warnings=[])
    if reading:
        result['decoded_bytes'] = []
        result['bodies'] = []
    try:
        patterns = [normalize(e) for e in entries]
        if not patterns or any(not p for p in patterns):
            raise ValueError()
    except Exception as error:
        result['refused'] = True
        result['refusals'].append(dict(line=1, pointer='', chain='/', exception=type(error).__name__))
        return result
    for number, entry in enumerate(patterns, 1):
        if len(entry) < 4:
            result['warnings'].append(dict(entry=number, kind='short_entry'))
    queue = deque([(data, '', 1, (), 0, False, True)])
    if declared and not printable(data) and not signature(data) and b'\x00' not in data:
        result['refused'] = True
        result['refusals'].append(dict(line=1, pointer='', chain='/', exception='UnsupportedEncoding'))
        return result
    if path is not None:
        queue.append((str(path).encode('utf-8', 'surrogatepass'), '', 1, ('path',), 0, False, True))
    seen = set()
    visible_seen = set()
    found = set()
    masked_keys = set()
    declared_blobs = set()
    token_seen = set()

    pointer_variants, search_rules = [], []
    for pattern in patterns:
        words = pattern.split()
        spellings = (pattern, ''.join(words), '.'.join(words), '_'.join(words),
                     ' '.join(reversed(words)), pattern[::-1])
        pointer_variants.append(spellings)
        required = Counter(words)
        search_rules.append((words, spellings if len(words) > 1 else (pattern,), required,
                             [(word, re.compile(re.escape(word))) for word in required]))

    def safe_pointer(pointer):
        for part in pointer.split('/'):
            folded = normalize(part.replace('~1', '/').replace('~0', '~'))
            if part in masked_keys or any(v and v in folded for group in pointer_variants for v in group):
                pointer = pointer.replace(part, '[masked]')
        return pointer

    def location(pointer, line, chain):
        pointer = safe_pointer(pointer)
        return dict(line=line, pointer=pointer, chain=' > '.join((pointer or '/', *chain)))

    def refuse(pointer, line, chain, error, source=None, encoding=None):
        result['refused'] = True
        record = dict(**location(pointer, line, chain), exception=type(error).__name__)
        if reading:
            record['data'] = blob if source is None else source
            record['listed'] = visible
            if encoding is not None:
                record['encoding'] = encoding
        result['refusals'].append(record)

    def mark_key(pointer, chain):
        if 'JSON key' in chain:
            masked_keys.add(pointer.rsplit('/', 1)[-1])

    def search(text, pointer, line, chain, kind=None):
        if reading:
            return
        folded = normalize(text)
        for number, (words, variants, required, word_patterns) in enumerate(search_rules, 1):
            for variant in variants:
                offset = folded.find(variant)
                if offset >= 0:
                    key = (number, pointer, line, chain, kind or 'name')
                    if key not in found:
                        mark_key(pointer, chain)
                        found.add(key)
                        result['hits'].append(dict(**location(pointer, line + folded.count('\n', 0, offset), chain), entry=number, kind=kind or 'name'))
                    break
            if len(words) > 1 and all(word in folded for word in required):
                positions = [(m.start(), word, m.end()) for word, pattern in word_patterns for m in pattern.finditer(folded)]
                positions.sort()
                counts, left = {}, 0
                for right, (start, index, finish) in enumerate(positions):
                    counts[index] = counts.get(index, 0) + 1
                    while left <= right and finish - positions[left][0] > 200:
                        old = positions[left][1]
                        counts[old] -= 1
                        if not counts[old]:
                            del counts[old]
                        left += 1
                    key = (number, pointer, line, chain, 'parts')
                    if all(counts.get(word, 0) >= count for word, count in required.items()) and key not in found:
                        mark_key(pointer, chain)
                        found.add(key)
                        result['hits'].append(dict(**location(pointer, line, chain), entry=number, kind='parts'))
                        break

    while queue:
        blob, pointer, line, chain, depth, guessed, visible = queue.popleft()
        chosen = text_reading(blob) if reading else None
        guessed = guessed and blob not in declared_blobs
        identity = blob
        if identity in seen and (not reading or not visible or identity in visible_seen):
            continue
        seen.add(identity)
        if visible:
            visible_seen.add(identity)
        if reading and chain:
            result['decoded_bytes'].append(blob)
        source_identity = hashlib.sha256(blob).hexdigest() if reading else None
        children = []
        try:
            if len(blob) > max_bytes or depth > max_depth:
                raise LimitError()
            child_seen = set()
            opaque_guess = guessed and not printable(blob) and not signature(blob) and b'\x00' not in blob
            # Non-Latin UTF-16 may contain no zero byte. Search both byte
            # orders directly, without recursively treating guesses as UTF-16.
            if b'\x00' not in blob and len(blob) >= 32 and len(blob) % 2 == 0:
                for codec in ('utf-16-le', 'utf-16-be'):
                    decoded = blob.decode(codec, 'surrogatepass')
                    before = len(result['hits'])
                    search(decoded, pointer, line, chain + (codec,))
                    if reading or len(result['hits']) > before:
                        result['decoded'].append(dict(**location(pointer, line, chain + (codec,)), text=decoded, listed=visible and decoded == chosen))

            def child(value, label, ptr=pointer, source_line=line, guess=False, display=True):
                if isinstance(value, str):
                    try:
                        value = value.encode('utf-8', 'surrogateescape')
                    except UnicodeEncodeError:
                        value = value.encode('utf-8', 'surrogatepass')
                if reading and label.startswith('utf-16') and nul_only(value):
                    result['decoded_bytes'].append(value)
                    return
                if (value, display) in child_seen or (value in seen and (not reading or not visible or not display or value in visible_seen)):
                    if reading and label.startswith('zip'):
                        try:
                            repeated = value.decode('utf-8')
                            result['decoded'].append(dict(**location(ptr, source_line, chain + (label,)), text=repeated, listed=visible and text_reading(value) == repeated))
                        except UnicodeError:
                            pass
                    return
                child_seen.add((value, display))
                if value != blob:
                    # A shrinking UTF-16 step cannot expand indefinitely. Long
                    # NUL-padded numbers otherwise exhaust nesting on guesses.
                    next_depth = depth if label.startswith('utf-16') and len(value) < len(blob) else depth + 1
                    child_visible = visible and display and (not label.startswith('utf-16') or (chosen is not None and text_reading(value) == chosen))
                    # Bind every step to its actual source bytes and location,
                    # including direct declared decodings and nested bodies.
                    next_chain = chain + ((ptr + '@' + source_identity, label) if reading else (label,))
                    children.append((value, ptr, source_line, next_chain, next_depth, guess, child_visible))
                if len(children) > max_children:
                    raise LimitError()

            # The display rule reads a complete short UTF-16 body too. This
            # does not add short speculative readings of UTF-8 or fragments.
            if reading and chosen and len(blob) < 32 and not blob.startswith((b'\xff\xfe', b'\xfe\xff')) and chosen != blob.decode('utf-8', 'surrogateescape'):
                for codec in ('utf-16-le', 'utf-16-be'):
                    if blob.decode(codec, 'surrogatepass') == chosen:
                        child(chosen, codec)
                        break

            search(blob.decode('utf-8', 'surrogateescape'), pointer, line, chain)
            compressed = signature(blob) and not blob.startswith(b'\x28\xb5\x2f\xfd')
            # Bounded streaming decompression; never allocate the unbounded output.
            if opaque_guess and not zlib_header(blob):
                search(blob.decode('utf-8', 'surrogateescape'), pointer, line, chain)
                continue
            if blob.startswith((b'\x1f\x8b', b'BZh', b'\xfd7zXZ\x00')):
                label = 'gzip' if blob.startswith(b'\x1f\x8b') else ('bzip2' if blob.startswith(b'BZh') else 'xz')
                for value in compressed_members(blob, label, max_bytes):
                    child(value, label)
            elif blob.startswith((b'PK\x03\x04', b'PK\x05\x06')):
                with zipfile.ZipFile(io.BytesIO(blob)) as archive:
                    end = blob.rfind(b'PK\x05\x06')
                    if end < 0 or end + 22 + int.from_bytes(blob[end + 20:end + 22], 'little') != len(blob):
                        raise ValueError('trailing zip bytes')
                    child(archive.comment, 'zip-comment')
                    for info in archive.infolist():
                        child(info.filename, 'zip-name')
                        child(info.comment, 'zip-comment')
                        header = info.header_offset
                        start = header + 30 + int.from_bytes(blob[header + 26:header + 28], 'little')
                        end = start + int.from_bytes(blob[header + 28:header + 30], 'little')
                        if end > len(blob):
                            raise ValueError('incomplete local extra')
                        for extra, label in ((info.extra, 'zip-extra'), (blob[start:end], 'zip-extra-local')):
                            child(extra, label)
                            offset = 0
                            while offset + 4 <= len(extra):
                                size = int.from_bytes(extra[offset + 2:offset + 4], 'little')
                                if offset + 4 + size > len(extra):
                                    raise ValueError('incomplete extra field')
                                child(extra[offset + 4:offset + 4 + size], label + '-field')
                                offset += 4 + size
                            if offset != len(extra):
                                raise ValueError('trailing extra bytes')
                        with archive.open(info) as member:
                            child(member.read(max_bytes + 1), 'zip')
            else:
                try:
                    decoder = zlib.decompressobj()
                    value = decoder.decompress(blob, max_bytes + 1)
                except zlib.error:
                    decoder = None
                if decoder is not None and (decoder.eof or len(value) > max_bytes):
                    for value in compressed_members(blob, 'zlib', max_bytes):
                        child(value, 'zlib')
                    compressed = True
            if compressed:
                queue.extendleft(reversed(children))
                continue
            if opaque_guess:
                search(blob.decode('utf-8', 'surrogateescape'), pointer, line, chain)
                continue
            text = blob.decode('utf-8', 'surrogateescape')
            if reading and guessed and any(0xDC80 <= ord(c) <= 0xDCFF for c in text) and not blob.startswith((b'\xff\xfe', b'\xfe\xff')) and b'\x00' not in blob:
                continue
            if reading and not guessed and chain and any(0xDC80 <= ord(c) <= 0xDCFF for c in text) and not blob.startswith((b'\xff\xfe', b'\xfe\xff')) and b'\x00' not in blob:
                refuse(pointer, line, chain, UnsupportedEncoding())
            result['decoded'].append(dict(**location(pointer, line, chain), text=text, listed=visible and text == chosen))
            if (guessed and len(blob) >= 16 and printable(blob) and any(0xDC80 <= ord(c) <= 0xDCFF for c in text)) or (not guessed and any(ord(c) < 32 and c not in '\t\n\r' for c in text)):
                result['doubtful'].append(location(pointer, line, chain))
            if blob.startswith((b'\xff\xfe', b'\xfe\xff')):
                child(blob.decode('utf-16', 'surrogatepass'), 'utf-16')
            elif b'\x00' in blob and len(blob) >= 32 and len(blob) % 2 == 0:
                for codec in ('utf-16-le', 'utf-16-be'):
                    child(blob.decode(codec, 'surrogatepass'), codec)
            json_mode = text.lstrip().startswith(('{', '['))
            if reading and json_mode:
                # The publication reader treats malformed or excessively deep
                # JSON as plain lines. Building every full pointer in a broken
                # chain of opening objects would take quadratic space and time.
                try:
                    json.loads(text, parse_int=lambda value: value, parse_float=lambda value: value)
                except (ValueError, RecursionError):
                    json_mode = False
            leaves = json_strings(text) if json_mode else []
            if leaves:
                search(' '.join(v for v, _, _, _, _ in leaves), pointer, line, chain + ('JSON fields',), 'parts')
            for value, ptr, source_line, fields, is_key in leaves:
                child(value, 'JSON key' if is_key else 'JSON', ptr, line + source_line - 1)
                if not is_key and (ptr.endswith('/kept') or (ptr.endswith('/body') and (fields.get('body_encoding') or fields.get('encoding')))):
                    encoding = fields.get('body_encoding', fields.get('encoding', 'base64')).casefold()
                    if reading:
                        result['bodies'].append(dict(text=value, pointer=ptr, line=source_line,
                                                     encoding=encoding, parent=location(pointer, line, chain)['chain']))
                    if encoding not in ('base64', 'hex', 'utf-8', 'utf8', 'text', 'identity', 'gzip', 'zlib', 'bzip2', 'xz'):
                        refuse(ptr, line + source_line - 1, chain + ('declared encoding',), UnsupportedEncoding(), value.encode('utf-8', 'surrogatepass'), encoding)
                    elif encoding in ('base64', 'hex'):
                        try:
                            raw = (base64.b64decode(re.sub(r'\s+', '', value).translate(str.maketrans('-_', '+/')) + '=' * (-len(re.sub(r'\s+', '', value)) % 4), validate=True)
                                   if encoding == 'base64' else bytes.fromhex(value))
                            if raw and not printable(raw) and not signature(raw) and not zlib_header(raw) and b'\x00' not in raw:
                                refuse(ptr, line + source_line - 1, chain + ('declared encoding',), UnsupportedEncoding(), raw, encoding)
                            declared_blobs.add(raw)
                            child(raw, encoding, ptr, line + source_line - 1)
                            if raw.startswith(b'\x28\xb5\x2f\xfd'):
                                raise UnsupportedEncoding()
                        except Exception as error:
                            refuse(ptr, line + source_line - 1, chain + ('declared encoding',), error, value.encode('utf-8', 'surrogatepass'), encoding)
            cleaned = strip_markup(text)
            if not leaves:
                child(cleaned, 'markup')
            if not leaves and ('%' in text or '+' in text):
                child(urllib.parse.unquote_to_bytes(blob.replace(b'+', b' ')), 'URL/form')
            if not leaves and re.search(r'=[0-9a-fA-F]{2}|=\r?\n', text):
                child(quopri.decodestring(blob), 'quoted-printable')
            if '\\' in text:
                escaped = re.sub(r'\\(?:u([0-9a-fA-F]{4})|x([0-9a-fA-F]{2})|([nrt"\\/]))',
                                 lambda m: chr(int(m[1] or m[2], 16)) if m[1] or m[2] else {'n': '\n', 'r': '\r', 't': '\t'}.get(m[3], m[3]), text)
                search(escaped, pointer, line, chain + ('escapes',))
                if not leaves:
                    child(escaped, 'escapes')
            # Token boundaries include '=', URL separators and newlines. Trying
            # all four alignments also finds encodings glued to a short prefix.
            token_line, previous = line, 0
            # Duplicate tokens in one blob share decoding, but a JSON child
            # must retain its more precise pointer when processed first.
            token_seen.clear()
            for match in re.finditer(r'[A-Za-z0-9+_/-]{%d,}={0,2}' % (2 if reading else 4), text):
                token_line += text.count('\n', previous, match.start())
                previous = match.start()
                token = match.group()
                if token in token_seen:
                    continue
                token_seen.add(token)
                for segment in (token, *token.split('/')):
                    for offset in range(4):
                        candidate = segment[offset:]
                        if len(candidate) < (2 if reading else 4):
                            continue
                        try:
                            value = base64.b64decode(candidate.translate(str.maketrans('-_', '+/')) + '=' * (-len(candidate) % 4), validate=True)
                            child(value, 'base64', source_line=token_line, guess=True, display=offset == 0 and segment == token and len(token) > 32)
                        except (ValueError, binascii.Error):
                            pass
                        if len(candidate) % 2 == 0 and re.fullmatch('[0-9a-fA-F]+', candidate):
                            child(bytes.fromhex(candidate), 'hex', source_line=token_line, guess=True, display=offset == 0 and segment == token and len(token) > 32)
            # Whitespace wrapping is an independent candidate, not a replacement
            # for searching the original tokens.
            if '\n' in text and re.fullmatch(r'[A-Za-z0-9+_ /\r\n\t=-]+', text):
                child(re.sub(r'\s+', '', text), 'unwrap')
            queue.extendleft(reversed(children))
        except Exception as error:
            # A later broken member does not erase the earlier decoded ones.
            queue.extendleft(reversed(children))
            if not guessed or isinstance(error, LimitError):
                refuse(pointer, line, chain, error)
    return result


def compressed_members(blob, label, max_bytes):
    """Read all members, refusing truncation, trailing bytes and oversized output."""
    total = 0
    while blob:
        if label in ('gzip', 'zlib'):
            decoder = zlib.decompressobj(31 if label == 'gzip' else 15)
            value = decoder.decompress(blob, max_bytes - total + 1)
        else:
            decoder = bz2.BZ2Decompressor() if label == 'bzip2' else lzma.LZMADecompressor()
            value = decoder.decompress(blob, max_length=max_bytes - total + 1)
        total += len(value)
        if total > max_bytes:
            raise LimitError()
        if not decoder.eof:
            raise ValueError('incomplete member')
        yield value
        blob = decoder.unused_data


def self_test():
    """Plant a synthetic name in supported forms; raise if any is missed."""
    name = 'Zqxvoria Plenwick'
    raw = name.encode()
    forms = [raw, base64.b64encode(raw), raw.hex().encode(),
             zlib.compress(raw), bz2.compress(raw), lzma.compress(raw),
             name.encode('utf-16'), name.encode('utf-16-le'), name.encode('utf-16-be'),
             b'\xfe\xff' + name.encode('utf-16-be'),
             ''.join('\\u%04x' % ord(c) for c in name).encode(),
             urllib.parse.quote_plus(name).encode(),
             name.replace(' ', '.').encode(), name[::-1].encode()]
    encoded = base64.b64encode(raw)
    zipped = io.BytesIO()
    with zipfile.ZipFile(zipped, 'w') as archive:
        archive.writestr('synthetic.txt', raw, compress_type=zipfile.ZIP_DEFLATED)
    compressor = zlib.compressobj(wbits=31)
    gzip = compressor.compress(raw) + compressor.flush()
    forms += [gzip, zipped.getvalue(), b'\xff' + raw,
              base64.urlsafe_b64encode(b'\xfb\xff' + raw),
              base64.b64encode(b'\xfb\xff' + raw),
              b'\n'.join(encoded[i:i + 8] for i in range(0, len(encoded), 8)),
              b'\n'.join(raw.hex().encode()[i:i + 8] for i in range(0, len(raw.hex()), 8)),
              ''.join('=%02X' % c for c in raw).encode(),
              raw[:4] + b'=\n' + raw[4:],
              ''.join('\\x%02x' % c for c in raw).encode(),
              name.replace('v', '\x1b[31mv\x1b[0m').encode(),
              name.replace('v', '<b>v</b>').encode(),
              name.replace('v', '\u00adv').encode(),
              name.replace(' ', '_').encode(), name.replace(' ', '').encode(),
              ' '.join(reversed(name.split())).encode(),
              ' filler '.join(name.split()).encode(),
              json.dumps(dict(zip(('first', 'last'), name.split()))).encode(),
              json.dumps({'response': {'body': base64.b64encode(gzip).decode(),
                                       'body_encoding': 'base64'}}).encode()]
    for value in (encoded, raw.hex().encode()):
        forms += [b'payload=' + value, b'https://example.invalid/' + value + b'/end']
        forms += [b'X' * offset + value for offset in range(4)]
    forms += [name.replace('v', '\x1b]8;;https://example.invalid\x07v\x1b]8;;\x07').encode(),
              name.replace('v', '<b title=">">v</b>').encode()]
    for codec in ('utf-16-le', 'utf-16-be'):
        if not scan(('Ζξηπ' * 4).encode(codec), ['Ζξηπ'])['hits']:
            raise AssertionError('private forms self-test failed')
    for form in forms:
        if not scan(form, [name])['hits']:
            raise AssertionError('private forms self-test failed')
    return True
