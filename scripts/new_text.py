"""Revision 7 publishing text layers. All returned text is private report material.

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
_JSON_BODY_SOURCES = ('utf-8', 'utf8', 'text', 'identity', 'gzip', 'zlib', 'bzip2', 'xz')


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
    'ø': 'o', 'ł': 'l', 'đ': 'd', 'ħ': 'h', 'æ': 'ae', 'œ': 'oe',
    'þ': 'th', 'ð': 'd',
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
    patterns = []
    for number, entry in enumerate(entries, 1):
        expanded = unicodedata.normalize('NFC', entry.casefold()).translate(str.maketrans({'ä': 'ae', 'ö': 'oe', 'ü': 'ue'}))
        spellings = (entry, expanded)
        variants = {_visual_name(reduced(s)) for spelling in spellings
                    for s in (spelling, ' '.join(reversed(spelling.split())))}
        patterns.append((number, tuple(sorted(variants))))
    return tuple(patterns)


def matches(text, entries):
    folded = _visual_name(reduced(text))
    patterns = _patterns(tuple(entries))
    if not any(pattern in folded for _, variants in patterns for pattern in variants):
        return {}
    _, offsets = reduced(text, True)
    result = {}
    for number, variants in patterns:
        long_entry = len(reduced(entries[number - 1])) >= 5
        for pattern in variants:
            offset = folded.find(pattern)
            while offset >= 0:
                first, last = offsets[offset], offsets[offset + len(pattern) - 1] + 1
                standalone = _boundary(text, first, last, long_entry)
                if long_entry or standalone:
                    result[number] = result.get(number, False) or standalone
                offset = folded.find(pattern, offset + 1)
    return result


def self_test(entries):
    """Exercise the actual matcher and reader; failures name entry numbers only."""
    if not entries or any(not reduced(e) for e in entries):
        raise CouldNotRead('entry list')
    planted = [('Søren Lund', 'Soren Lund'), ('Łukasz Wrzos', 'Lukasz Wrzos'),
               ('Đar Vex', 'Dar Vex'), ('Ħar Vex', 'Har Vex'),
               ('Æra Vex', 'Aera Vex'), ('Œra Vex', 'Oera Vex'),
               ('Þar Vex', 'Thar Vex'), ('Ðar Vex', 'Dar Vex'),
               ('Jürgen Zqx', 'Juergen Zqx'), ('Mär Vex', 'Maer Vex'),
               ('Mör Vex', 'Moer Vex')]
    for listed, spelling in planted:
        if not matches(spelling, [listed]):
            raise CouldNotRead('entry 0')
        # Umlaut expansion is directional; the other mappings are mutual.
        if not any(c in listed for c in 'äöü') and not matches(listed, [spelling]):
            raise CouldNotRead('entry 0')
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
        forms_to_check.append(entry.casefold().translate(_LOOKALIKES))
        forms_to_check.append(unicodedata.normalize('NFC', entry.casefold()).translate(str.maketrans({'ä': 'ae', 'ö': 'oe', 'ü': 'ue'})))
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
    raw_hidden = forms.text_reading(data) != text
    if (text.startswith('\ufeff') or _BAD_TEXT.search(text)):
        units.append(('unread', text, 'raw-bytes:sha256:' + hashlib.sha256(data).hexdigest(), False, False))
    seen = {}
    json_leaf_values = set()

    def add_text(value, origin, json_mode=False, is_whole=False, hidden=False):
        start_units = len(units)
        if (value, origin) in seen and (not seen[value, origin] or hidden):
            return
        seen[value, origin] = hidden
        if json_mode:
            records = forms.json_strings(value)
            values = []
            for string, pointer, line, fields, is_key in records:
                json_leaf_values.add(string)
                label = origin + ':' + str(line) + pointer
                units.extend(('word', word, label, start > 0 and string[start - 1] == '\\', False) for word, start in words(string))
                if (_ASCII_SEPARATOR.search(string) if string.isascii() else _UNICODE_SEPARATOR.search(string)):
                    units.append(('sentence', string, label, False, False))
                searches.append((string, label, False))
                if not is_key:
                    values.append(string)
            if values:
                searches.append(('\n'.join(values), ('hidden:' if hidden else '') + origin + ':values', True))
            # Raw words also expose spellings which JSON unescaping changes.
            parsed_words = {u[1] for u in units if u[0] == 'word'}
            units.extend(u for u in _plain_units(value, origin) if u[0] == 'word' and u[1] not in parsed_words)
        else:
            units.extend(_plain_units(value, origin, is_whole))
            lines = value.splitlines()
            searches.extend((line, origin + ':' + str(i), False) for i, line in enumerate(lines, 1))
            if len(lines) > 1:
                searches.append((value, ('hidden:' if hidden else '') + origin + ':lines', True))
        if hidden:
            units[start_units:] = [(k, t, o, e, True) for k, t, o, e, _ in units[start_units:]]

    extension = str(path or '').lower()
    json_mode = not whole and extension.endswith(('.json', '.jsonl'))
    if json_mode:
        pieces = text.splitlines() if extension.endswith('.jsonl') else [text]
        for i, piece in enumerate(pieces, 1):
            if not piece.strip() and extension.endswith('.jsonl'):
                continue
            try:
                _valid_json(piece)
                add_text(piece, 'raw' if len(pieces) == 1 else 'raw:%d' % i, True, whole, raw_hidden)
            except (ValueError, RecursionError):
                add_text(piece, 'raw', False, whole, raw_hidden)
                units.append(('unread', 'does not parse: ' + piece, 'raw', False, False))
    else:
        add_text(text, 'raw', False, whole, raw_hidden)
    result = forms.scan(data, ['unused-name'], reading=True)
    for refusal in result['refusals']:
        if refusal['exception'] not in ('UnsupportedEncoding', 'ValueError', 'error', 'OSError', 'LZMAError', 'BadZipFile', 'NotImplementedError', 'UnicodeDecodeError'):
            raise CouldNotRead('decoder failure')
        opaque = refusal.get('data', data).decode('utf-8', 'surrogateescape')
        origin = refusal['chain'] + ':' + refusal.get('encoding', '')
        units.append(('unread', opaque, origin, False, not refusal.get('listed', True)))
    # Suppression is bound to the actual declared value and its complete
    # parent chain, never to a pointer shared by unrelated decoded documents.
    declared_values = {(body['text'], ('raw' if body['parent'] == '/' else 'decoded:' + body['parent'])
                       + ':' + str(body['line']) + body['pointer']) for body in result['bodies']
                       if body['encoding'] not in _JSON_BODY_SOURCES}
    declared_parents = {'raw' if body['parent'] == '/' else 'decoded:' + body['parent']
                        for body in result['bodies'] if body['encoding'] not in _JSON_BODY_SOURCES}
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
    raw_words = [w for w, _ in words(text)]
    complete_words = bool(raw_words) and all(_word_decoded(w) for w in raw_words)
    for form in result['decoded']:
        value = form['text']
        try:
            blob = value.encode('utf-8')
        except UnicodeError:
            # Preserve lone surrogates as report units and searchable text.
            # Original decoded bytes are separately retained for credentials.
            blob = value.encode('utf-8', 'surrogatepass')
            units.append(('unread', value, 'decoded:' + form['chain'], False, True))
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
        add_text(value, 'decoded:' + form['chain'], _decoded_json(value), hidden=not form.get('listed', True) or (complete_words and ('quoted-printable' in form['chain'] or 'unwrap' in form['chain'])) or (whole and path is not None and text == str(path)))
    # Search material is retained separately from the display selection. The
    # fifth unit field marks a reading that must only be searched for names.
    path_unit = whole and path is not None and text == str(path)
    listed = []
    encoded_readings = set()
    for kind, value, origin, escaped, hidden in units:
        if (value, origin) in declared_values:
            hidden = True
        if path_unit and kind == 'word' and not hidden:
            continue
        if hidden or kind == 'unread' or path_unit:
            listed.append((kind, value, origin, escaped, hidden))
            continue
        replacements = {}
        for word, _ in words(value):
            folded_kind, _, _ = _fold('word', word, False, path)
            if folded_kind == 'digests' or _digest_runs(word):
                continue
            readings = _word_decoded(word)
            if readings and len(word) > 32 and '%' not in word:
                replacements[word] = readings
        if kind == 'word' and value in replacements:
            # An encoded word counts even when its decoded units are public.
            readings = replacements[value]
            if origin.startswith('decoded:') and readings in encoded_readings:
                listed.append(('encoded', value, origin, escaped, True))
            else:
                listed.append(('encoded', value, origin, escaped, False))
                encoded_readings.add(readings)
        elif kind == 'word' and _opaque(value) and not ('%' in value and _word_decoded(value)) and not _digest_runs(value) and _fold('word', value, escaped, path)[0] != 'numbered':
            listed.append(('unread', value, origin, escaped, False))
        else:
            pattern = _ASCII_WORD if value.isascii() else _UNICODE_WORD
            value = pattern.sub(lambda match: '<encoded, %d characters>' % len(match[0])
                                if match[0] in replacements else match[0], value)
            listed.append((kind, value, origin, escaped, False))
    searches = [(value, 'hidden:' + origin if crossing and origin.rsplit(':', 1)[0] in declared_parents else origin, crossing)
                for value, origin, crossing in searches]
    return listed, searches, decoded


@lru_cache(maxsize=16384)
def _word_decoded(word):
    # Only a complete decoding replaces the encoded word on the list. Guesses
    # at offsets remain available to the name and credential searches.
    candidates = []
    try:
        candidates.append(forms.base64.b64decode(word.translate(str.maketrans('-_', '+/')) + '=' * (-len(word) % 4), validate=True))
    except ValueError:
        pass
    if re.fullmatch('[0-9a-fA-F]+', word) and len(word) % 2 == 0:
        candidates.append(bytes.fromhex(word))
    if '%' in word:
        candidates.append(forms.urllib.parse.unquote_to_bytes(word))
    values = []
    for blob in candidates:
        if blob == word.encode('utf-8', 'surrogatepass'):
            continue
        value = forms.text_reading(blob)
        if value:
            values.append(value)
        elif forms.signature(blob) or forms.zlib_header(blob):
            result = forms.scan(blob, ['unused-name'], reading=True)
            if result['refused']:
                continue
            values.extend(f['text'] for f in result['decoded'] if f.get('listed') and f['text'])
    return tuple(dict.fromkeys(values))


def _decoded_units(value, origin):
    """Use JSON string units, including repeated keys, for a decoded body too."""
    if not _decoded_json(value):
        yield from _plain_units(value, origin)
        return
    parsed_words = set()
    for string, pointer, line, _, _ in forms.json_strings(value):
        label = origin + ':' + str(line) + pointer
        for word, start in words(string):
            parsed_words.add(word)
            yield 'word', word, label, start > 0 and string[start - 1] == '\\', False
        if (_ASCII_SEPARATOR.search(string) if string.isascii() else _UNICODE_SEPARATOR.search(string)):
            yield 'sentence', string, label, False, False
    yield from (unit for unit in _plain_units(value, origin)
                if unit[0] == 'word' and unit[1] not in parsed_words)


def _digest_runs(text):
    return [m for m in re.finditer(r'(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])', text)
            if _digest_bytes(m[0])]


def _digest_bytes(text):
    if not re.fullmatch('[0-9a-f]{64}', text):
        return False
    return forms.text_reading(bytes.fromhex(text)) is None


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
    if kind in ('word', 'sentence'):
        path_unit = path is not None and text == str(path)
        runs = _digest_runs(text)
        if runs:
            if kind == 'word' and text == runs[0][0]:
                return 'digests', 'sha256 digests', None
            for match in reversed(runs):
                text = text[:match.start()] + '<sha256>' + text[match.end():]
            text = re.sub(r'(?<=<sha256>/)[0-9]{1,6}(?=/)', '#', text)
        if path_unit:
            numbers = re.findall(r'(?<=cases/case-)[0-9]{1,6}(?=/)', text)
            text = re.sub(r'(?<=cases/case-)[0-9]{1,6}(?=/)', '#', text)
            if numbers:
                return kind, text, tuple(map(int, numbers))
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
    return vocabulary.units, vocabulary.public_words, vocabulary.name_sources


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
        self.name_sources = set()

    def add_many(self, files, workers=1):
        for units, public_words, name_sources in ordered_read(_vocabulary_item, files, workers):
            self.units.update(units)
            self.public_words.update(public_words)
            self.name_sources.update(name_sources)

    def add(self, data, path=None):
        if path is not None:
            self.add(str(path).encode('utf-8'), None)
        units, searches, _ = _read(data, path)
        source_digest = hashlib.sha256(data).hexdigest()
        self.name_sources.add(source_digest)
        self.units.update(('crossing', text) for text, origin, crossing in searches
                          if crossing and not origin.startswith('hidden:'))
        if path is not None:
            units.extend(_plain_units(str(path), 'path', True))
        for kind, text, origin, escaped, hidden in units:
            if hidden:
                continue
            folded, value, _ = _fold(kind, text, escaped, path)
            self.units.add((folded, text if folded == 'digests' else value))
            if kind == 'word' and not hidden:
                self.public_words.add(reduced(text))

    def has_name_unit(self, kind, text, source_digest):
        # Identical source bytes retain their own deterministic readings and
        # whole decoding chains. They add no hidden words to other sources.
        return (kind, text) in self.units or source_digest in self.name_sources


def compare(vocabulary, entries, items, workers=1):
    if not entries or any(not reduced(e) for e in entries):
        raise CouldNotRead('entry list')
    items = list(items)
    rows, decoded, public_hits = {}, [], Counter()
    candidate_paths = {str(item['path']) for item in items if item.get('path')}
    public_names = {i for i, e in enumerate(entries, 1) if reduced(e) in vocabulary.public_words}

    @lru_cache(maxsize=16384)
    def small_matches(text):
        return matches(text, entries)

    def find_matches(text):
        return small_matches(text) if len(text) <= 4096 else matches(text, entries)

    def record(kind, text, origin, item, hits=None, crossing=False, escaped=False):
        original_kind = kind
        kind, folded, member = _fold(kind, text, escaped, text if text in candidate_paths else item.get('path'))
        public = (kind, text if kind == 'digests' else folded) in vocabulary.units
        hits = find_matches(text) if hits is None else hits
        if public:
            public_hits.update(hits)
            return
        if kind == 'encoded':
            folded = 'encoded words with nothing new'
        # A permitted fold must not hide the context of a name match.
        if hits and folded != text:
            record('name', text, origin, item, hits, crossing, escaped)
            hits = {}
        # Raw spellings are searched before any permitted aggregation.
        stop = any(standalone and n not in public_names for n, standalone in hits.items()) and not crossing
        needs = bool(hits) or kind == 'unread'
        if original_kind == 'unread':
            kind = 'unread'
        key = (kind, folded)
        row = rows.setdefault(key, dict(kind=kind, text=folded, escaped='', origin=origin,
                                       count=0, first=None, last=None, files=[], needs_answer=False,
                                       stop=False, entries=[], members=[], origins=[]))
        if kind == 'word' and (len(text) <= 32 or '%' in text):
            row['readings'] = list(_word_decoded(text))
        if origin not in row['origins']:
            row['origins'].append(origin)
        row['count'] += 1
        file = str(item.get('path') or item['id'])
        if file not in row['files']:
            row['files'].append(file)
        row['needs_answer'] |= needs
        row['stop'] |= stop
        row['entries'] = sorted(set(row['entries']) | set(hits))
        if kind in ('numbered', 'digests', 'encoded') or folded != text:
            row['members'].append(text)
        if member is not None:
            low, high = (min(member), max(member)) if isinstance(member, tuple) else (member, member)
            row['first'] = low if row['first'] is None else min(row['first'], low)
            row['last'] = high if row['last'] is None else max(row['last'], high)

    for index, (units, searches, forms_decoded) in enumerate(ordered_read(_read_item, items, workers)):
        item = items[index]
        source_digest = hashlib.sha256(item['data']).hexdigest()
        decoded.extend(forms_decoded)
        # First search every reading, including readings not selected for display.
        units = [('sentence' if text in candidate_paths else kind, text, origin, escaped, hidden)
                 for kind, text, origin, escaped, hidden in units]
        unit_hits = [(unit, find_matches(unit[1])) for unit in units]
        for (kind, text, origin, escaped, hidden), hits in unit_hits:
            if hidden and hits:
                if vocabulary.has_name_unit('sentence', text, source_digest):
                    public_hits.update(hits)
                else:
                    record('sentence', text, origin, item, hits, escaped=escaped)
        for text, origin, crossing in searches:
            hits = find_matches(text)
            if not hits:
                continue
            if vocabulary.has_name_unit('crossing' if crossing else 'sentence', text, source_digest):
                public_hits.update(hits)
                continue
            if crossing:
                individual = set()
                for line in text.splitlines():
                    individual.update(find_matches(line))
                hits = {n: False for n in hits if n not in individual}
                if hits:
                    record('crossing', text, origin, item, hits, True)
            elif not any(u[1] == text and not u[4] for u in units):
                record('sentence', text, origin, item, hits)
        # Then decide what is listed. A decoded word that adds nothing has one
        # counted summary, not a second copy of its encoded spelling.
        for (kind, text, origin, escaped, hidden), hits in unit_hits:
            if hidden:
                continue
            if kind == 'encoded':
                if ('encoded', text) in vocabulary.units:
                    public_hits.update(hits)
                    continue
                readings = _word_decoded(text)
                if all((_fold(k, t, e, item.get('path'))[:2] in vocabulary.units)
                       for value in readings for k, t, _, e, _ in _decoded_units(value, origin)):
                    record('encoded', text, origin, item, hits)
                elif hits:
                    record('word', text, origin, item, hits)
            else:
                record(kind, text, origin, item, hits, escaped=escaped)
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
