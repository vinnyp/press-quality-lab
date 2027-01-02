"""Revision 5 publishing text layers. All returned text is private report material.

Callers supply every byte of public and candidate material. Worker processes
transform only those bytes. Diagnostic exceptions never include that text.
"""
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import unicodedata
from concurrent.futures import ProcessPoolExecutor
import multiprocessing
from collections import Counter
from functools import lru_cache

_SPEC = importlib.util.spec_from_file_location('private_forms', Path(__file__).with_name('private_forms.py'))
forms = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(forms)


class CouldNotRead(Exception):
    """The caller must treat this run as not evaluated."""


# Quotes include Unicode quotation punctuation. Braces and parentheses are
# Unicode bracket categories; colon and URL punctuation intentionally stay.
@lru_cache(maxsize=4096)
def separator(char):
    return (char.isspace() or char in '\"\',;\\|' or
            unicodedata.category(char) in ('Ps', 'Pe', 'Pi', 'Pf'))


_ASCII_WORD = re.compile(r"[^\s\"',;\\|()\[\]{}]+")
_ASCII_SEPARATOR = re.compile(r"[\s\"',;\\|()\[\]{}]")
_BRACKETS = ''.join(chr(n) for n in range(0x110000) if unicodedata.category(chr(n)) in ('Ps', 'Pe', 'Pi', 'Pf'))
_SEPARATOR_CLASS = r'''\s"',;\\|''' + re.escape(_BRACKETS)
_UNICODE_WORD = re.compile('[^' + _SEPARATOR_CLASS + ']+')
_UNICODE_SEPARATOR = re.compile('[' + _SEPARATOR_CLASS + ']')
_BAD_TEXT = re.compile(r'[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\ud800-\udfff]')


def words(text):
    if text.isascii():
        yield from ((match[0], match.start()) for match in _ASCII_WORD.finditer(text))
        return
    yield from ((match[0], match.start()) for match in _UNICODE_WORD.finditer(text))


# Confusable letters in the alphabets used by the supported text forms. NFKD
# handles compatibility letters (including fullwidth and mathematical alphabets).
_LOOKALIKES = str.maketrans({
    'а': 'a', 'ɑ': 'a', 'α': 'a', 'в': 'b', 'β': 'b', 'с': 'c', 'ϲ': 'c',
    'ԁ': 'd', 'е': 'e', 'ε': 'e', 'ҽ': 'e', 'ғ': 'f', 'ɡ': 'g', 'һ': 'h',
    'н': 'h', 'і': 'i', 'ι': 'i', 'ј': 'j', 'κ': 'k', 'к': 'k', 'ⅼ': 'l',
    'м': 'm', 'ο': 'o', 'о': 'o', 'ρ': 'p', 'р': 'p', 'ԛ': 'q', 'ѕ': 's',
    'τ': 't', 'т': 't', 'υ': 'u', 'ν': 'v', 'ѵ': 'v', 'ԝ': 'w', 'х': 'x',
    'χ': 'x', 'у': 'y', 'γ': 'y', 'ᴢ': 'z', 'ζ': 'z',
})


def reduced(text, positions=False):
    if positions or len(text) > 4096:
        return _reduce(text, positions)
    return _reduced_cached(text)


@lru_cache(maxsize=16384)
def _reduced_cached(text):
    return _reduce(text)


def _reduce(text, positions=False):
    if not positions:
        if text.isascii():
            return re.sub('[^a-z0-9]', '', text.casefold())
        value = unicodedata.normalize('NFKD', unicodedata.normalize('NFKD', text).casefold()).translate(_LOOKALIKES)
        return re.sub(r'[\W_]', '', value)
    chars, offsets = [], []
    for i, char in enumerate(text):
        decomposed = unicodedata.normalize('NFKD', unicodedata.normalize('NFKD', char).casefold())
        for c in decomposed:
            if unicodedata.category(c).startswith('M') or unicodedata.category(c) == 'Cf':
                continue
            for mapped in c.translate(_LOOKALIKES):
                if mapped.isalnum():
                    chars.append(mapped)
                    offsets.append(i)
    value = ''.join(chars)
    return (value, offsets) if positions else value


def load_entries(raw):
    """One UTF-8 name per line; blank lines, BOMs and comments are not syntax."""
    try:
        text = raw.decode('utf-8')
        entries = text.splitlines()
        if not entries or text.startswith('\ufeff') or any(not reduced(e) for e in entries):
            raise ValueError()
        return entries
    except (UnicodeError, ValueError, AttributeError) as error:
        raise CouldNotRead('entry list') from error


def _boundary(text, first, last, case=True):
    left, right = first - 1, last
    while left >= 0 and (unicodedata.category(text[left]).startswith('M') or unicodedata.category(text[left]) == 'Cf'):
        left -= 1
    while right < len(text) and (unicodedata.category(text[right]).startswith('M') or unicodedata.category(text[right]) == 'Cf'):
        right += 1
    before = left < 0 or not text[left].isalnum()
    after = right == len(text) or not text[right].isalnum()
    if not case:
        return before and after
    if left >= 0 and ((text[first].isupper() and text[left].islower()) or (text[first].islower() and text[left].isupper())):
        before = True
    if right < len(text) and ((text[right].isupper() and text[last - 1].islower()) or (text[right].islower() and text[last - 1].isupper())):
        after = True
    return before and after


def _visual_name(text):
    # Case folding merges glyphs that resemble different Latin letters in
    # their two cases. Match conservatively across those ambiguous classes.
    return text.translate(str.maketrans({'i': 'l', 'ı': 'l', 'ӏ': 'l',
                                        'v': 'n', 'h': 'n', 'η': 'n',
                                        'y': 'u', 'μ': 'm', 'σ': 'c'}))


@lru_cache(maxsize=64)
def _patterns(entries):
    return tuple((number, tuple(sorted({_visual_name(reduced(entry)), _visual_name(reduced(' '.join(reversed(entry.split()))))})))
                 for number, entry in enumerate(entries, 1))


def matches(text, entries):
    folded = _visual_name(reduced(text))
    patterns = _patterns(tuple(entries))
    if not any(pattern in folded for _, variants in patterns for pattern in variants):
        return {}
    _, offsets = reduced(text, True)
    result = {}
    for number, variants in patterns:
        for pattern in variants:
            offset = folded.find(pattern)
            while offset >= 0:
                first, last = offsets[offset], offsets[offset + len(pattern) - 1] + 1
                standalone = _boundary(text, first, last, len(pattern) >= 5)
                if len(pattern) >= 5 or standalone:
                    result[number] = result.get(number, False) or standalone
                offset = folded.find(pattern, offset + 1)
    return result


def self_test(entries):
    """Exercise the actual matcher and reader; failures name entry numbers only."""
    if not entries or any(not reduced(e) for e in entries):
        raise CouldNotRead('entry list')
    import base64
    for number, entry in enumerate(entries, 1):
        accented = ''.join(c + '\u0301' if c.isalpha() else c for c in entry)
        fullwidth = ''.join(chr(ord(c) + 0xFEE0) if '!' <= c <= '~' else c for c in entry)
        inverse = {}
        for source, target in _LOOKALIKES.items():
            inverse.setdefault(target, chr(source))
        lookalike = ''.join(inverse.get(c, c) for c in reduced(entry))
        forms_to_check = [entry, lookalike, entry.swapcase(), unicodedata.normalize('NFD', entry), accented, fullwidth,
                          '\u200b'.join(entry), entry.replace(' ', '-'), entry.replace(' ', '_'), entry.casefold().replace('l', 'I'),
                          entry.casefold().replace('i', 'l'), entry.casefold().replace('n', 'Ν'),
                          entry.casefold().replace('y', 'Υ'), entry.casefold().replace('h', 'Η'),
                          entry.casefold().replace('m', 'Μ'), entry.casefold().replace('c', 'Ϲ'),
                          ' '.join(reversed(entry.split()))]
        for text in forms_to_check:
            if 1 not in matches(text, [entry]):
                raise CouldNotRead('entry %d' % number)
        raw = entry.encode()
        encoded = base64.b64encode(raw)
        import io
        import zipfile
        archive = io.BytesIO()
        with zipfile.ZipFile(archive, 'w') as output:
            output.writestr('synthetic.txt', raw)
        encoded_forms = [encoded, raw.hex().encode(),
                         forms.urllib.parse.quote_from_bytes(raw).encode(),
                         ''.join('=%02X' % c for c in raw).encode(),
                         ''.join('\\u%04x' % ord(c) for c in entry).encode(),
                         base64.b64encode(entry.encode('utf-16')),
                         base64.b64encode(archive.getvalue()),
                         json.dumps({'body': encoded.decode(), 'encoding': 'base64'}).encode()]
        if len(entry.encode('utf-16-le')) >= 32:
            encoded_forms.extend(base64.b64encode(entry.encode(codec)) for codec in ('utf-16-le', 'utf-16-be'))
        if len(entry.split()) > 1:
            encoded_forms.extend([entry.replace(' ', '\n').encode(),
                                  json.dumps({'first': entry.split()[0], 'last': ' '.join(entry.split()[1:])}).encode()])
        for compressor in (forms.zlib.compress, forms.bz2.compress, forms.lzma.compress):
            encoded_forms.append(base64.b64encode(compressor(raw)))
        compressor = forms.zlib.compressobj(wbits=31)
        encoded_forms.append(base64.b64encode(compressor.compress(raw) + compressor.flush()))
        for blob in encoded_forms:
            try:
                units, searches, _ = _read(blob, 'self-test.json' if blob.startswith(b'{') else None)
            except CouldNotRead:
                raise CouldNotRead('entry %d' % number) from None
            if not any(1 in matches(text, [entry]) for _, text, *_ in units) and not any(1 in matches(text, [entry]) for text, _, _ in searches):
                raise CouldNotRead('entry %d' % number)
    return True


def canonical(value):
    return json.dumps(value, sort_keys=True, ensure_ascii=True, separators=(',', ':')).encode()


def digest(value):
    return hashlib.sha256(canonical(value)).hexdigest()


def _valid_json(text):
    def reject(_):
        raise ValueError()
    # Pairs preserve duplicate keys. The lexical traversal below visits every
    # occurrence; this parse is solely the grammar check.
    json.loads(text, object_pairs_hook=list, parse_constant=reject,
               parse_int=lambda value: value, parse_float=lambda value: value)


def _decoded_json(value):
    try:
        _valid_json(value)
        return True
    except (ValueError, RecursionError):
        return False


def _plain_units(text, origin, whole=False):
    for word, start in words(text):
        yield ('word', word, origin, start > 0 and text[start - 1] == '\\', False)
    for line in text.splitlines():
        if (_ASCII_SEPARATOR.search(line) if line.isascii() else _UNICODE_SEPARATOR.search(line)):
            yield ('sentence', line, origin, False, False)
    if whole:
        yield ('sentence', text, origin, False, False)


def _opaque(text):
    if len(text) <= 32:
        return False
    return bool(re.fullmatch(r'[A-Za-z0-9+/_=-]+|[0-9A-Fa-f]+|[!-u]+|(?:%[0-9A-Fa-f]{2})+', text))


def _read(data, path, whole=False):
    """Yield units plus name-search strings and all decoded UTF-8 forms."""
    try:
        text = data.decode('utf-8')
    except UnicodeError:
        text = data.decode('utf-8', 'surrogateescape')
    except AttributeError as error:
        raise CouldNotRead('input bytes') from error
    units, searches, decoded = [], [], []
    if (text.startswith('\ufeff') or _BAD_TEXT.search(text)):
        units.append(('unread', text, 'raw-bytes:sha256:' + hashlib.sha256(data).hexdigest(), False, False))
    seen = set()
    digest_values = set()
    json_leaf_values = set()

    def add_text(value, origin, json_mode=False, is_whole=False):
        if (value, origin) in seen:
            return
        seen.add((value, origin))
        if json_mode:
            records = forms.json_strings(value)
            values = []
            for string, pointer, line, fields, is_key in records:
                json_leaf_values.add(string)
                label = origin + ':' + str(line) + pointer
                key = pointer.rsplit('/', 1)[-1]
                if not is_key and key.endswith(('sha256', 'digest', 'hash')) and _digest_bytes(string):
                    digest_values.add(string)
                units.extend(('word', word, label, start > 0 and string[start - 1] == '\\', False) for word, start in words(string))
                if (_ASCII_SEPARATOR.search(string) if string.isascii() else _UNICODE_SEPARATOR.search(string)):
                    units.append(('sentence', string, label, False, False))
                searches.append((string, label, False))
                if not is_key:
                    values.append(string)
            if values:
                searches.append(('\n'.join(values), origin + ':values', True))
            # Raw words also expose spellings which JSON unescaping changes.
            parsed_words = {u[1] for u in units if u[0] == 'word'}
            units.extend(u for u in _plain_units(value, origin) if u[0] == 'word' and u[1] not in parsed_words)
        else:
            units.extend(_plain_units(value, origin, is_whole))
            lines = value.splitlines()
            searches.extend((line, origin + ':' + str(i), False) for i, line in enumerate(lines, 1))
            if len(lines) > 1:
                searches.append((value, origin + ':lines', True))

    extension = str(path or '').lower()
    json_mode = not whole and extension.endswith(('.json', '.jsonl'))
    if json_mode:
        pieces = text.splitlines() if extension.endswith('.jsonl') else [text]
        for i, piece in enumerate(pieces, 1):
            if not piece.strip() and extension.endswith('.jsonl'):
                continue
            try:
                _valid_json(piece)
                add_text(piece, 'raw' if len(pieces) == 1 else 'raw:%d' % i, True, whole)
            except (ValueError, RecursionError):
                add_text(piece, 'raw', False, whole)
                units.append(('unread', 'does not parse: ' + piece, 'raw', False, False))
    else:
        add_text(text, 'raw', False, whole)
    result = forms.scan(data, ['unused-name'], reading=True)
    for refusal in result['refusals']:
        if refusal['exception'] not in ('UnsupportedEncoding', 'ValueError', 'error', 'OSError', 'LZMAError', 'BadZipFile', 'NotImplementedError', 'UnicodeDecodeError'):
            raise CouldNotRead('decoder failure')
        opaque = refusal.get('data', data).decode('utf-8', 'surrogateescape')
        origin = refusal['chain'] + ':' + refusal.get('encoding', '')
        units.append(('unread', opaque, origin, False, False))
    decoded.extend(result.get('decoded_bytes', []))
    for blob in result.get('decoded_bytes', []):
        try:
            blob.decode('utf-8')
        except UnicodeError:
            # Binary guesses retain their encoded unit; any readable name
            # inside their bytes must also reach the one name matcher.
            searches.append((blob.decode('utf-8', 'surrogateescape'),
                             'decoded-bytes:sha256:' + hashlib.sha256(blob).hexdigest(), False))
    markup_unchanged = forms.strip_markup(text) == text
    for form in result['decoded']:
        value = form['text']
        try:
            blob = value.encode('utf-8')
        except UnicodeError:
            # Preserve lone surrogates as report units and searchable text.
            # Original decoded bytes are separately retained for credentials.
            blob = value.encode('utf-8', 'surrogatepass')
            units.append(('unread', value, 'decoded:' + form['chain'], False, False))
        if blob == data or not value:
            continue
        decoded.append(blob)
        # JSON key/value units have already been read with proper context.
        if form['chain'].endswith('unwrap'):
            continue
        if form['chain'].endswith(('JSON', 'JSON key')) and value in json_leaf_values:
            continue
        if markup_unchanged and value == text:
            continue
        add_text(value, 'decoded:' + form['chain'], _decoded_json(value))
    units = [('digests', text, origin, escaped, flag)
             if kind == 'word' and text in digest_values else (kind, text, origin, escaped, flag)
             for kind, text, origin, escaped, flag in units]
    # Long opaque guesses are visible even when none of the guessed decoders
    # can read them. No speculative UTF-16 interpretation excuses them.
    unread_words = {}
    for kind, word, origin, escaped, _ in list(units):
        if kind == 'word' and _fold(kind, word, escaped, path)[0] != 'digests' and _opaque(word):
            if word not in unread_words:
                unread_words[word] = not any(blob != word.encode('utf-8', 'surrogatepass') for blob in _word_decoded(word))
            if unread_words[word]:
                units.append(('unread', word, origin, escaped, False))
    return units, searches, decoded


def _word_decoded(word):
    # Test complete guesses here. The scanner also tries prefixed and URL
    # fragments, whose successful decoding cannot excuse an unread whole word.
    candidates = []
    try:
        candidates.append(forms.base64.b64decode(word.translate(str.maketrans('-_', '+/')) + '=' * (-len(word) % 4), validate=True))
    except ValueError:
        pass
    if re.fullmatch('[0-9a-fA-F]+', word) and len(word) % 2 == 0:
        candidates.append(bytes.fromhex(word))
    if '%' in word:
        candidates.append(forms.urllib.parse.unquote_to_bytes(word))
    for blob in candidates:
        if forms.signature(blob):
            result = forms.scan(blob, ['unused-name'], reading=True)
            if result['refused']:
                continue
            values = [f['text'] for f in result['decoded']]
        else:
            try:
                values = [blob.decode('utf-8')]
            except UnicodeError:
                continue
        for value in values:
            if value and all(c.isprintable() or c.isspace() for c in value):
                yield value.encode('utf-8')


def _digest_bytes(text):
    if not re.fullmatch('[0-9a-f]{64}', text):
        return False
    raw = bytes.fromhex(text)
    for codec in ('ascii', 'utf-16-le', 'utf-16-be'):
        try:
            value = raw.decode(codec)
            if value and all(c.isprintable() or c.isspace() for c in value):
                return False
        except UnicodeError:
            pass
    return True


def _fold(kind, text, escaped=False, path=None):
    if len(text) > 4096:
        return _fold_value(kind, text, escaped, path)
    return _fold_cached(kind, text, escaped, path)


@lru_cache(maxsize=16384)
def _fold_cached(kind, text, escaped=False, path=None):
    return _fold_value(kind, text, escaped, path)


def _fold_value(kind, text, escaped=False, path=None):
    if kind == 'digests':
        return 'digests', 'sha256 digests', None
    if kind in ('word', 'sentence') and path and text == str(path):
        filename = text.rsplit('/', 1)[-1]
        candidates = re.findall(r'(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])', filename)
        if candidates and all(_digest_bytes(c) for c in candidates):
            folded = text[:-len(filename)] + re.sub('[0-9a-f]{64}', '<sha256>', filename)
            return 'digests', folded, None
    if kind == 'word':
        match = re.fullmatch(r'sha256[:-]([0-9a-f]{64})', text)
        if match and _digest_bytes(match[1]):
            return 'digests', 'sha256 digests', None
    if kind == 'word' and not escaped:
        name = text.rstrip('0123456789')
        digits = text[len(name):]
        if name and digits and len(digits) <= 6 and all(c.isalpha() or c in '_-' for c in name):
            return 'numbered', name + '#', int(digits)
    return kind, text, None


def _vocabulary_item(pair):
    data, path = pair
    vocabulary = Vocabulary()
    vocabulary.add(data, path)
    return vocabulary.units, vocabulary.public_words


def _read_item(item):
    return _read(item['data'], item.get('path'), item.get('whole', False))


def ordered_read(function, items, workers):
    """Keep input order, and fail closed on any lost or failed worker."""
    if workers == 1:
        yield from map(function, items)
        return
    try:
        with ProcessPoolExecutor(max_workers=workers,
                                 mp_context=multiprocessing.get_context('spawn')) as pool:
            results = pool.map(function, items, chunksize=16)
            # Retain the handles until shutdown has reaped them, so a worker
            # that exits badly after returning its last result still refuses.
            processes = tuple(pool._processes.values())
            yield from results
        if any(process.exitcode != 0 for process in processes):
            raise CouldNotRead('worker exit')
    except Exception as error:
        raise CouldNotRead('worker failed') from error


class Vocabulary:
    def __init__(self):
        self.units = set()
        self.public_words = set()

    def add_many(self, files, workers=1):
        for units, public_words in ordered_read(_vocabulary_item, files, workers):
            self.units.update(units)
            self.public_words.update(public_words)

    def add(self, data, path=None):
        if path is not None:
            self.add(str(path).encode('utf-8'), None)
        units, searches, _ = _read(data, path)
        self.units.update(('crossing', text) for text, _, crossing in searches if crossing)
        self.units.update(('sentence', text) for text, origin, crossing in searches
                          if not crossing and origin.startswith('decoded-bytes:'))
        if path is not None:
            units.extend(_plain_units(str(path), 'path', True))
        for kind, text, origin, escaped, _ in units:
            folded, value, _ = _fold(kind, text, escaped, path)
            self.units.add((folded, value))
            if kind == 'word':
                self.public_words.add(reduced(text))


def compare(vocabulary, entries, items, workers=1):
    if not entries or any(not reduced(e) for e in entries):
        raise CouldNotRead('entry list')
    items = list(items)
    rows, decoded, public_hits = {}, [], Counter()
    public_names = {i for i, e in enumerate(entries, 1) if reduced(e) in vocabulary.public_words}

    @lru_cache(maxsize=16384)
    def small_matches(text):
        return matches(text, entries)

    def find_matches(text):
        return small_matches(text) if len(text) <= 4096 else matches(text, entries)

    def record(kind, text, origin, item, hits=None, crossing=False, escaped=False):
        original_kind = kind
        kind, folded, member = _fold(kind, text, escaped, item.get('path'))
        public = (kind, folded) in vocabulary.units
        hits = find_matches(text) if hits is None else hits
        if public:
            public_hits.update(hits)
            return
        # Raw spellings are searched before any permitted aggregation.
        stop = any(standalone and n not in public_names for n, standalone in hits.items()) and not crossing
        needs = bool(hits) or kind == 'unread'
        if original_kind == 'unread':
            kind = 'unread'
        key = (kind, folded)
        row = rows.setdefault(key, dict(kind=kind, text=folded, escaped='', origin=origin,
                                       count=0, first=None, last=None, files=[], needs_answer=False,
                                       stop=False, entries=[], members=[], origins=[]))
        if origin not in row['origins']:
            row['origins'].append(origin)
        row['count'] += 1
        file = str(item.get('path') or item['id'])
        if file not in row['files']:
            row['files'].append(file)
        row['needs_answer'] |= needs
        row['stop'] |= stop
        row['entries'] = sorted(set(row['entries']) | set(hits))
        if kind in ('numbered', 'digests'):
            row['members'].append(text)
        if member is not None:
            row['first'] = member if row['first'] is None else min(row['first'], member)
            row['last'] = member if row['last'] is None else max(row['last'], member)

    for index, (units, searches, forms_decoded) in enumerate(ordered_read(_read_item, items, workers)):
        item = items[index]
        decoded.extend(forms_decoded)
        for kind, text, origin, escaped, _ in units:
            record(kind, text, origin, item, escaped=escaped)
        # Search coherent strings separately from raw JSON token spellings.
        for text, origin, crossing in searches:
            hits = find_matches(text)
            if not hits:
                continue
            if crossing:
                # Only report matches that require a boundary crossing.
                individual = set()
                for line in text.splitlines():
                    individual.update(find_matches(line))
                hits = {n: False for n in hits if n not in individual}
                if hits:
                    record('crossing', text, origin, item, hits, True)
            elif not any(u[1] == text for u in units):
                record('sentence', text, origin, item, hits)
    lines = []
    for key in sorted(rows):
        row = rows[key]
        row['files'].sort()
        row['members'].sort()
        row['origins'].sort()
        row['origin'] = row['origins'][0]
        row['escaped'] = json.dumps(row['text'], ensure_ascii=True)[1:-1]
        row['digest'] = digest(row)
        lines.append(row)
    counts = dict(Counter(line['kind'] for line in lines))
    counts.update(needs_answer=sum(r['needs_answer'] for r in lines), stop=sum(r['stop'] for r in lines),
                  total=len(lines), short_entries=[i for i, e in enumerate(entries, 1) if len(reduced(e)) < 5])
    return dict(lines=lines, digest=digest(lines), counts=counts,
                public_hits=dict(sorted(public_hits.items())), decoded=list(dict.fromkeys(decoded)))
