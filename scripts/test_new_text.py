#!/usr/bin/env python3
"""Synthetic revision 6 controls, including independent logical mutations.

Attack identifiers refer to the disposition table, rather than inventing a
mapping from the unpublished full attack review to its individual payloads.
"""
import base64
import bz2
import gzip
import importlib.util
import io
import json
import lzma
from pathlib import Path
import sys
import os
import random
import re
import unittest
from unittest import mock
import zipfile
import zlib

SPEC = importlib.util.spec_from_file_location('new_text', Path(__file__).with_name('new_text.py'))
nt = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = nt
SPEC.loader.exec_module(nt)
NAME = 'Zqxvoria Plenwick'


def item(data, path='candidate.txt', whole=False):
    return dict(id='1', kind='file', path=path, data=data, whole=whole)


def compare(data, public=b'', entries=None, path='candidate.txt', whole=False):
    vocabulary = nt.Vocabulary()
    if public:
        vocabulary.add(public, path)
    return nt.compare(vocabulary, entries or [NAME], [item(data, path, whole)])


def texts(report, kind=None):
    return [line['text'] for line in report['lines'] if kind is None or line['kind'] == kind]


def crash_worker(_):
    os._exit(7)


def exit_after_result(value):
    from multiprocessing.util import Finalize
    Finalize(None, os._exit, args=(7,), exitpriority=0)
    return value


class NewText(unittest.TestCase):
    def test_short_zlib_words(self):
        word = 'ÆÆÆ'
        encoded = base64.b64encode(zlib.compress(word.encode()))
        self.assertLessEqual(len(encoded), 32)
        report = compare(encoded, entries=[word])
        self.assertGreater(report['counts']['stop'], 0)
        row = next(r for r in report['lines'] if r['text'] == encoded.decode())
        self.assertIn(word, row['readings'])
        declared = json.dumps(dict(body=encoded.decode(), encoding='base64')).encode()
        self.assertFalse(texts(compare(declared, path='candidate.json'), 'unread'))
        self.assertTrue(nt.self_test([word]))

    def test_body_identity_includes_value_and_chain(self):
        encoded = base64.b64encode(b'Kim').decode()
        inner = [dict(body=encoded, encoding='base64', sibling=n) for n in (1, 2)]
        outer = [dict(body=base64.b64encode(json.dumps(v).encode()).decode(), encoding='base64') for v in inner]
        result = nt.forms.scan(json.dumps(outer).encode(), ['unused-name'], reading=True)
        bodies = [b for b in result['bodies'] if b['text'] == encoded]
        self.assertEqual(len(bodies), 2)
        self.assertEqual([b['pointer'] for b in bodies], ['/body', '/body'])
        self.assertEqual(len({b['parent'] for b in bodies}), 2)
        for body in bodies:
            self.assertIn(nt.hashlib.sha256(json.dumps(outer).encode()).hexdigest(), body['parent'])
        # Identity declarations retain their literal text, even when short.
        for encoding in ('text', 'identity', 'utf8', 'utf-8', 'gzip', 'zlib', 'bzip2', 'xz'):
            report = compare(json.dumps(dict(body='Kim', encoding=encoding)).encode(), path='sample.json')
            self.assertIn('Kim', texts(report))

    def test_public_hidden_readings_are_not_vocabulary(self):
        raw = b'AbCdEfGhIjKlMnOpQrStUvWxYzAbCdEf'
        hidden = raw.decode('utf-16-le')
        vocabulary = nt.Vocabulary()
        vocabulary.add(raw)
        self.assertNotIn(nt.reduced(hidden), vocabulary.public_words)
        self.assertNotIn(('word', hidden), vocabulary.units)
        report = nt.compare(vocabulary, [hidden], [item(hidden.encode())])
        self.assertTrue(any(r['text'] == hidden and r['stop'] for r in report['lines']))
        # These two ASCII bytes are a line end in the hidden UTF-16 reading.
        # Its word is unchanged, but it now belongs to a new source sentence.
        changed = nt.compare(vocabulary, [hidden], [item(raw + b'( ')])
        self.assertGreater(changed['counts']['stop'], 0)
        short = base64.b64encode(b'UnlistedVellwick')
        self.assertIn('UnlistedVellwick', texts(compare(b'UnlistedVellwick', short)))

    def test_case_path_bounds_and_range(self):
        paths = ['docs/specs/judge/cases/case-%s/file' % n for n in ('000001', '999999', '1234567', '4155550134')]
        report = nt.compare(nt.Vocabulary(), [NAME], [item(p.encode(), p, True) for p in paths])
        row = next(r for r in report['lines'] if r['text'] == 'docs/specs/judge/cases/case-#/file')
        self.assertEqual((row['first'], row['last'], row['count']), (1, 999999, 2))
        self.assertEqual(row['files'], sorted(paths[:2]))
        self.assertTrue(all(p in texts(report) for p in paths[2:]))

    def test_name_spelling_mappings(self):
        pairs = [('Søren Lund', 'Soren Lund'), ('Łukasz Wrzos', 'Lukasz Wrzos'),
                 ('Đar Vex', 'Dar Vex'), ('Ħar Vex', 'Har Vex'),
                 ('Æra Vex', 'Aera Vex'), ('Œra Vex', 'Oera Vex'),
                 ('Þar Vex', 'Thar Vex'), ('Ðar Vex', 'Dar Vex')]
        for listed, spelling in pairs:
            for entry, text in ((listed, spelling), (spelling, listed)):
                self.assertEqual(nt.matches(text, [entry]), {1: True}, (entry, text))
                self.assertTrue(compare(('Ship to ' + text).encode(), entries=[entry])['counts']['stop'])
        for entry, text in [('Jürgen Zqx', 'Juergen Zqx'), ('Mär Vex', 'Maer Vex'), ('Mör Vex', 'Moer Vex')]:
            self.assertEqual(nt.matches(text, [entry]), {1: True})
            self.assertEqual(nt.matches(' '.join(reversed(text.split())), [entry]), {1: True})
        self.assertEqual(nt.matches('Joerg', ['Jörg']), {1: True})
        self.assertEqual(nt.matches('prefixJoergsuffix', ['Jörg']), {})
        self.assertTrue(nt.self_test([NAME]))
        with mock.patch.object(nt, '_LOOKALIKES', str.maketrans({})):
            nt._reduced_cached.cache_clear()
            nt._patterns.cache_clear()
            try:
                with self.assertRaises(nt.CouldNotRead):
                    nt.self_test([NAME])
            finally:
                nt._reduced_cached.cache_clear()
                nt._patterns.cache_clear()

    def test_original_and_long_sentence(self):
        short = 'YWJjZA=='
        percent = '%41' * 20
        long = base64.b64encode(b'Long readable Vellwick sentence').decode()
        percent_prefix = '%41' + long
        report = compare(('Kim 4155553267 ' + short + ' ' + percent + ' ' + long + ' ' + percent_prefix).encode())
        sentence = next(t for t in texts(report, 'sentence') if t.startswith('Kim '))
        self.assertIn('Kim 4155553267 ' + short + ' ' + percent, sentence)
        self.assertIn('<encoded, %d characters>' % len(long), sentence)
        self.assertIn(percent_prefix, sentence)
        self.assertNotIn(' ' + long + ' ', sentence)
        rows = {r['text']: r for r in report['lines']}
        self.assertIn('abcd', rows[short]['readings'])
        self.assertIn('A' * 20, rows[percent]['readings'])

    def test_original_words_property(self):
        """Every short raw/body word survives display, independent of decoding."""
        rng = random.Random(7027)
        atoms = ['Kim', 'Jim', 'Nick', 'Ann', 'Wu', 'Ng', 'zoe',
                 '41553267', '4155553267', '454273766327', '4542737663274150',
                 'build.vantongeren.example', '2027-01-02', '4155550199',
                 'e000017', 'e999999', 'e1234567', 'public']
        vocabulary = nt.Vocabulary()
        vocabulary.add(b'public')
        short_words = re.compile(r'''[^\s"',;\\|()\[\]{}]+''')
        for number in range(3000):
            plain = ' '.join(rng.choices(atoms, k=rng.randrange(2, 9)))
            binary = bytes(rng.randrange(128, 256) for _ in range(35))
            plain += ' ' + base64.b64encode(binary[:rng.randrange(2, 25)]).decode()
            plain += ' ' + binary[:rng.randrange(2, 17)].hex() + ' ' + binary[:32].hex()
            # Body-only words and fresh numbers cannot be rescued by the
            # clear-text neighbour if a decoded document is dropped.
            text = ('Parcel for ' + ' '.join(rng.choices(atoms, k=5))
                    + ' at synthetic depot ' + str(rng.randrange(10**9, 10**10)))
            second_text = 'Delivery for ' + rng.choice(atoms) + ' ' + str(rng.randrange(10**11, 10**12))
            encoded = rng.choice([base64.b64encode(text.encode()).decode(), text.encode().hex()])
            body_encoding = rng.choice(['base64', 'hex', 'text'])
            body = dict(body=(base64.b64encode(text.encode()).decode() if body_encoding == 'base64' else
                              text.encode().hex() if body_encoding == 'hex' else text), body_encoding=body_encoding)
            nested = json.dumps([body, dict(body=base64.b64encode(second_text.encode()).decode(), body_encoding='base64'),
                                 dict(body=base64.b64encode(binary).decode(), body_encoding='base64')])
            shape = number % 4
            if shape == 0:
                raw, path, bodies = plain + '\n' + encoded, 'sample.txt', []
            elif shape == 1:
                raw, path, bodies = json.dumps(dict(note=plain, encoded=encoded)), 'sample.json', []
            elif shape == 2:
                raw, path, bodies = json.dumps([body, dict(note=plain)]), 'sample.json', [text]
            else:
                raw = json.dumps([dict(body=base64.b64encode(binary).decode(), body_encoding='base64'),
                                  dict(body=base64.b64encode(nested.encode()).decode(), body_encoding='base64'),
                                  dict(note=plain)])
                path, bodies = 'sample.json', [nested, text, second_text]
            report = nt.compare(vocabulary, [NAME], [item(raw.encode(), path)])
            displayed = set(short_words.findall('\n'.join(texts(report))))
            for source in [raw, *bodies]:
                for word in short_words.findall(source):
                    if len(word) > 32 or word == 'public':
                        continue
                    # The only generated short-word fold is the declared
                    # numbered-name family, whose range and files must stand.
                    numbered = re.fullmatch(r'([A-Za-z_-]+)([0-9]{1,6})', word)
                    if numbered:
                        rows = [r for r in report['lines'] if r['text'] == numbered[1] + '#']
                        self.assertTrue(any(r['first'] <= int(numbered[2]) <= r['last'] and path in r['files'] for r in rows),
                                        (number, raw, word))
                    else:
                        self.assertIn(word, displayed, (number, raw, word))

    def test_folded_hits_have_readable_context(self):
        value = 'd8d8' * 16
        report = compare(value.encode(), entries=['d8d8d8d8'])
        names = [r for r in report['lines'] if r['kind'] == 'name']
        self.assertEqual([r['text'] for r in names], [value])
        self.assertEqual(names[0]['origin'], 'raw')
        self.assertTrue(names[0]['needs_answer'])
        self.assertFalse(names[0]['stop'])
        self.assertEqual(report['counts']['needs_answer'], 1)
        report = compare(value.encode(), entries=[value])
        self.assertTrue(any(r['text'] == value and r['stop'] for r in report['lines']))
        self.assertEqual(compare(value.encode(), value.encode(), entries=[value])['lines'], [])

        phrase = b'public phrase with enough characters'
        encoded = base64.b64encode(phrase)
        report = compare(encoded, phrase, entries=[encoded.decode()])
        self.assertTrue(any(r['kind'] == 'name' and r['text'] == encoded.decode() and r['stop']
                            for r in report['lines']))

    def test_utf16_hidden_name(self):
        # The bytes are printable UTF-8 but spell a listed name in UTF-16 LE.
        raw = b'AbCdEfGhIjKlMnOpQrStUvWxYzAbCdEf'
        name = raw.decode('utf-16-le')
        report = compare(raw, entries=[name])
        self.assertIn(raw.decode(), texts(report))
        hidden = [r for r in report['lines'] if name in r['text']]
        self.assertTrue(hidden)
        self.assertTrue(any(r['stop'] for r in hidden))
        self.assertTrue(any('utf-16-le' in r['origin'] for r in hidden))
        self.assertEqual(texts(compare(raw)), [raw.decode()])
        public = compare(raw, raw, entries=[name])
        self.assertFalse(public['lines'])
        self.assertTrue(public['public_hits'])

    def test_readable_encoded_words(self):
        word = 'UnlistedVellwick'
        raw = word.encode()
        encodings = [base64.b64encode(raw), raw.hex().encode(),
                     base64.b64encode(word.encode('utf-16')),
                     base64.b64encode(word.encode('utf-16-le')),
                     base64.b64encode(word.encode('utf-16-be')),
                     base64.b64encode(gzip.compress(raw, mtime=0))]
        for encoded in encodings:
            with self.subTest(encoded=encoded):
                report = compare(encoded)
                if len(encoded) <= 32:
                    self.assertEqual(texts(report), [encoded.decode()])
                    self.assertIn(word, report['lines'][0]['readings'])
                else:
                    self.assertEqual(texts(report), [word])
                    self.assertTrue(report['lines'][0]['origin'].startswith('decoded:'))
                self.assertIn(raw, report['decoded'])
        for codec in ('utf-16', 'utf-16-le', 'utf-16-be'):
            report = compare(word.encode(codec))
            self.assertIn(word, texts(report))
            self.assertFalse(any(r['kind'] == 'sentence' and r['text'] != word for r in report['lines']))

    def test_short_complete_utf16_reading(self):
        word = 'Newword'
        for codec in ('utf-16', 'utf-16-le', 'utf-16-be'):
            raw = word.encode(codec)
            encoded = base64.b64encode(raw)
            report = compare(encoded)
            self.assertEqual(texts(report), [encoded.decode()], codec)
            self.assertIn(word, report['lines'][0]['readings'])
            self.assertIn(raw, report['decoded'])
            self.assertIn(word.encode(), report['decoded'])
            self.assertIn(word, texts(compare(raw)))

    def test_readable_hex_is_not_digest(self):
        raw = b'UnlistedVellwickReadableTextHere'
        self.assertEqual(len(raw), 32)
        report = compare(raw.hex().encode())
        self.assertEqual(texts(report), [raw.decode()])
        self.assertFalse(texts(report, 'digests'))

    def test_non_ascii_utf16_digests(self):
        # Fixed bytes are printable in each byte order, with no ASCII in either.
        values = ('4839d03c4354ae5c7115b97d5897859826fd0f5e8b9db07dcdc72ab03bbdaeaf',
                  '39483cd054435cae15717db997589885fd265e0f9d8b7db0c7cdb02abd3bafae')
        for value in values:
            raw = bytes.fromhex(value)
            for codec in ('utf-16-le', 'utf-16-be'):
                reading = raw.decode(codec)
                self.assertTrue(all(c.isprintable() and not c.isascii() for c in reading))
            with self.subTest(value=value):
                self.assertIsNone(nt.forms.text_reading(raw))
                self.assertTrue(nt._digest_bytes(value))
                report = compare(value.encode())
                self.assertEqual(texts(report), ['sha256 digests'])
                self.assertEqual(report['counts']['needs_answer'], 0)

    def test_english_hex_readings(self):
        for codec, phrase in (('utf-8', 'New words here!!New words here!!'),
                              ('utf-16-le', 'New words here!!'),
                              ('utf-16-be', 'New words here!!')):
            with self.subTest(codec=codec):
                raw = phrase.encode(codec)
                self.assertEqual(len(raw), 32)
                self.assertEqual(nt.forms.text_reading(raw), phrase)
                self.assertFalse(nt._digest_bytes(raw.hex()))
                report = compare(raw.hex().encode())
                self.assertIn(phrase, texts(report, 'sentence'))
                self.assertFalse(texts(report, 'digests'))
                self.assertFalse(texts(report, 'unread'))

    def test_utf16_ascii_threshold(self):
        for codec in ('utf-16-le', 'utf-16-be'):
            for ascii_count in (8, 7):
                phrase = 'Q' * ascii_count + '界' * (16 - ascii_count)
                raw = phrase.encode(codec)
                with self.subTest(codec=codec, ascii_count=ascii_count):
                    self.assertEqual(len(raw), 32)
                    expected = phrase if ascii_count == 8 else None
                    self.assertEqual(nt.forms.text_reading(raw), expected)
                    self.assertEqual(nt._digest_bytes(raw.hex()), ascii_count == 7)
                    report = compare(raw.hex().encode())
                    if ascii_count == 8:
                        self.assertIn(phrase, texts(report))
                        self.assertFalse(texts(report, 'digests'))
                    else:
                        self.assertEqual(texts(report), ['sha256 digests'])
                    self.assertEqual(report['counts']['needs_answer'], 0)
                    ordinary = compare(base64.b64encode(raw))
                    if ascii_count == 8:
                        self.assertIn(phrase, texts(ordinary))
                        self.assertFalse(texts(ordinary, 'unread'))
                    else:
                        self.assertEqual(len(texts(ordinary, 'unread')), 1)

    def test_digest_hidden_non_latin_name(self):
        name = '澄璃朔嵐瑠羽'  # Made-up name, never a display reading here.
        for codec in ('utf-16-le', 'utf-16-be'):
            for embedded in (False, True):
                phrase = ('界' + name + '界').center(16, '界') if embedded else '界' * 4 + '-' + name + '-' + '界' * 4
                raw = phrase.encode(codec)
                with self.subTest(codec=codec, embedded=embedded):
                    self.assertEqual(len(raw), 32)
                    self.assertTrue(nt._digest_bytes(raw.hex()))
                    report = compare(raw.hex().encode(), entries=[name])
                    hits = [r for r in report['lines'] if r['entries'] == [1]]
                    self.assertTrue(hits)
                    self.assertTrue(all(r['needs_answer'] for r in hits))
                    self.assertEqual(any(r['stop'] for r in hits), not embedded)
                    self.assertTrue(any(name in r['text'] and codec in r['origin'] for r in hits))
                    public = compare(raw.hex().encode(), raw.hex().encode(), entries=[name])
                    self.assertFalse(public['lines'])
                    self.assertIn(1, public['public_hits'])

    def test_digest_prefix_is_a_longer_word(self):
        value = 'd8d8' * 16
        for prefix in ('sha256:', 'sha256-', 'newprefix-'):
            report = compare((prefix + value).encode())
            self.assertEqual(texts(report), [prefix + '<sha256>'])
            self.assertFalse(texts(report, 'digests'))

    def test_digest_runs_and_lengths(self):
        value = 'd8d8' * 16
        for text in (value, 'prefix' + value + 'suffix', 'https://example.invalid/' + value):
            report = compare(text.encode())
            self.assertFalse(texts(report, 'unread'))
            self.assertFalse(any(value in t for t in texts(report)))
        report = compare((value + '/37/se NewVellwick').encode())
        self.assertIn('NewVellwick', texts(report))
        self.assertIn('<sha256>/#/se', texts(report))
        for size in (63, 65):
            raw = ('d8' * 33)[:size]
            report = compare(raw.encode())
            self.assertIn(raw, texts(report))
            self.assertFalse(texts(report, 'digests'))
        # A run inside a larger hex run is not exactly 64 digits.
        self.assertFalse(nt._digest_runs(value + 'a'))

    def test_digest_binary_readings_do_not_add_unread_lines(self):
        value = '2200' + 'd8d8' * 15
        self.assertTrue(nt._digest_bytes(value))
        report = compare(value.encode())
        self.assertEqual(texts(report), ['sha256 digests'])
        self.assertEqual(report['counts']['needs_answer'], 0)
        self.assertIn(bytes.fromhex(value), report['decoded'])

    def test_embedded_digest_answer_changes(self):
        first = compare(('prefix' + 'd8d8' * 16 + 'suffix').encode())
        second = compare(('prefix' + 'd9d9' * 16 + 'suffix').encode())
        self.assertEqual(texts(first), texts(second))
        self.assertNotEqual(first['digest'], second['digest'])

    def test_case_numbers_only_fold_in_paths(self):
        raw = 'cases/case-17/demo ' + 'd8d8' * 16 + ' NewVellwick'
        report = compare(raw.encode())
        self.assertIn('cases/case-17/demo <sha256> NewVellwick', texts(report, 'sentence'))
        self.assertIn('cases/case-17/demo', texts(report))

    def test_case_paths_are_readable_and_folded(self):
        paths = ['docs/specs/judge/cases/case-%d/new-vellwick' % n for n in (7, 891)]
        result = nt.compare(nt.Vocabulary(), [NAME], [dict(item(p.encode(), p, True), kind='path') for p in paths])
        self.assertEqual(texts(result), ['docs/specs/judge/cases/case-#/new-vellwick'])
        self.assertTrue(all(r['count'] == 2 for r in result['lines']))
        self.assertFalse(texts(result, 'unread'))
        vocabulary = nt.Vocabulary()
        vocabulary.add(b'ordinary', paths[0])
        result = nt.compare(vocabulary, [NAME], [dict(item(paths[1].encode(), paths[1], True), kind='path')])
        self.assertFalse(result['lines'])

    def test_declared_binary_has_one_listing(self):
        raw = b'\xd8\xd8' * 24
        encoded = base64.b64encode(raw).decode()
        report = compare(json.dumps(dict(body=encoded, encoding='base64')).encode(), path='candidate.json')
        self.assertEqual(texts(report, 'unread'), [raw.decode('utf-8', 'surrogateescape')])
        self.assertNotIn(encoded, texts(report))
        self.assertIn(raw, report['decoded'])

    def test_random_base64_one_unread_line(self):
        raw = b'\xd8\xd8' * 24
        encoded = base64.b64encode(raw)
        report = compare(encoded)
        self.assertEqual(texts(report), [encoded.decode()])
        self.assertEqual(report['counts']['unread'], 1)
        self.assertEqual(report['counts']['needs_answer'], 1)
        self.assertIn(raw, report['decoded'])

    def test_visible_decoding_after_hidden_guess(self):
        word = b'UnlistedVellwick longer spelling'
        encoded = base64.b64encode(word)
        report = compare(b'X' + encoded + b' ' + encoded)
        self.assertIn(word.decode(), texts(report))
        row = next(r for r in report['lines'] if r['text'] == word.decode())
        self.assertFalse(row['needs_answer'])

    def test_encoded_public_json_count(self):
        raw = b'{"x":"public phrase","x":"public phrase"}'
        # The candidate file itself is not JSON; use a plain text path while
        # keeping a vocabulary built from public JSON.
        vocabulary = nt.Vocabulary()
        vocabulary.add(raw, 'public.json')
        report = nt.compare(vocabulary, [NAME], [item(base64.b64encode(raw))])
        self.assertEqual(texts(report), ['encoded words with nothing new'])
        self.assertEqual(report['lines'][0]['count'], 1)

    def test_encoded_nothing_new_count(self):
        phrase = b'public phrase with enough characters'
        encodings = [base64.b64encode(phrase), phrase.hex().encode()]
        report = compare(b'\n'.join(encodings), phrase)
        rows = [r for r in report['lines'] if r['kind'] == 'encoded']
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]['count'], 2)
        self.assertEqual(sorted(rows[0]['members']), sorted(e.decode() for e in encodings))
        self.assertFalse(rows[0]['needs_answer'])
        self.assertEqual(texts(report), ['encoded words with nothing new'])

    def test_iterable_items_are_not_dropped(self):
        vocabulary = nt.Vocabulary()
        items = [item(b'first'), item(b'second'), item(NAME.encode())]
        expected = nt.compare(vocabulary, [NAME], items, 1)
        try:
            actual = nt.compare(vocabulary, [NAME], (value for value in items), 3)
        except Exception as error:
            self.fail('iterable input refused: ' + type(error).__name__)
        self.assertEqual(actual, expected)

    def test_worker_bad_exit_after_last_result_is_not_evaluated(self):
        with self.assertRaises(nt.CouldNotRead):
            list(nt.ordered_read(exit_after_result, [1], 2))

    def test_raw_file_bytes_are_reviewable_and_public(self):
        for raw in (b'\xffZqxvoria Plenwick', b'\xef\xbb\xbfwhole', b'whole\x01', 'whole\u0085'.encode()):
            report = compare(raw)
            unread = [r for r in report['lines'] if r['kind'] == 'unread' and any(o.startswith('raw-bytes:sha256:') for o in r['origins'])]
            self.assertEqual(len(unread), 1)
            self.assertEqual(unread[0]['text'].encode('utf-8', 'surrogateescape'), raw)
            self.assertTrue(unread[0]['needs_answer'])
            self.assertEqual(compare(raw, raw)['lines'], [])
            changed = compare(raw + b'!')['digest']
            self.assertNotEqual(changed, report['digest'])
        self.assertGreater(compare(b'\xffZqxvoria Plenwick')['counts']['stop'], 0)
        encoded = base64.b64encode(b'\xffZqxvoria Plenwick\x81')
        self.assertGreater(compare(encoded)['counts']['stop'], 0)
        self.assertEqual(compare(encoded, encoded)['lines'], [])

    def test_decoded_controls_and_surrogates_are_searched(self):
        raw = b'\x01Zqxvoria Plenwick'
        for body in (raw, gzip.compress(raw, mtime=0), bz2.compress(raw), lzma.compress(raw), zlib.compress(raw)):
            encoded = base64.b64encode(body).decode()
            report = compare(json.dumps(dict(body=encoded, encoding='base64')).encode(), path='candidate.json')
            self.assertGreater(report['counts']['stop'], 0)
            self.assertIn(raw, report['decoded'])
        report = compare(b'{"x":"\\ud800Zqxvoria Plenwick"}', path='candidate.json')
        self.assertGreater(report['counts']['stop'], 0)
        self.assertTrue(any('\ud800' in r['text'] for r in report['lines']))
        self.assertTrue(texts(report, 'unread'))

    def test_partial_members_remain_searchable(self):
        for encode in (lambda b: gzip.compress(b, mtime=0), bz2.compress, lzma.compress, zlib.compress):
            raw = b'\x01' + NAME.encode()
            body = encode(raw) + b'broken-tail'
            declared = json.dumps(dict(body=base64.b64encode(body).decode(), encoding='base64')).encode()
            report = compare(declared, path='candidate.json')
            self.assertGreater(report['counts']['stop'], 0)
            self.assertIn(raw, report['decoded'])
            self.assertTrue(any(row['kind'] == 'unread' and row['text'].encode('utf-8', 'surrogateescape') == body for row in report['lines']))

    def test_public_encoded_path_is_public(self):
        path = base64.b64encode(NAME.encode()).decode() + '.txt'
        vocabulary = nt.Vocabulary()
        vocabulary.add(b'ordinary body', path)
        report = nt.compare(vocabulary, [NAME], [item(path.encode(), path, True)])
        self.assertEqual(report['lines'], [])
        self.assertTrue(report['public_hits'])

    def test_invalid_deep_json_uses_plain_lines(self):
        raw = b'{"a":' * 3000 + json.dumps(NAME).encode()
        result = nt.forms.scan(raw, ['unused-name'], reading=True)
        self.assertFalse(any('JSON key' in f['chain'] for f in result['decoded']))
        report = compare(raw, path='candidate.json')
        self.assertGreater(report['counts']['stop'], 0)
        self.assertTrue(any(t.startswith('does not parse: ') for t in texts(report, 'unread')))

    def test_unencodable_guess_is_listed(self):
        report = compare(base64.b64encode(b'\xd8\xd8' * 16))
        self.assertEqual(texts(report, 'unread'), [base64.b64encode(b'\xd8\xd8' * 16).decode()])
        self.assertIn(('\ud8d8' * 16).encode('utf-8', 'surrogatepass'), report['decoded'])

    def test_shrinking_utf16_guess_does_not_exhaust_depth(self):
        raw = json.dumps(dict(estimate='0.' + '0' * (1 << 20) + '1')).encode()
        result = nt.forms.scan(raw, ['unused-name'], reading=True)
        self.assertFalse(result['refused'], [(r['exception'], r['chain']) for r in result['refusals']])
        self.assertTrue(texts(compare(raw, path='candidate.json')))
        with self.assertRaises(nt.CouldNotRead):
            with mock.patch.object(nt.forms, 'scan', return_value=dict(refusals=[dict(exception='LimitError')])):
                compare(raw)

    def test_worker_digest_is_order_independent(self):
        public = [(b'public words', 'public.txt'), (b'\xffpublic', 'public.bin')]
        items = [item(b'public words'), item(base64.b64encode(b'New synthetic sentence'), 'body.txt'),
                 item(b'\xffreviewable', 'binary.txt'), item(b'e00001 e00004', 'numbers.txt')]
        single = nt.Vocabulary(); single.add_many(public, 1)
        parallel = nt.Vocabulary(); parallel.add_many(public, 3)
        self.assertEqual(single.units, parallel.units)
        self.assertEqual(single.public_words, parallel.public_words)
        first = nt.compare(single, [NAME], items, 1)
        many = nt.compare(parallel, [NAME], items, 3)
        self.assertEqual(first, many)
        self.assertEqual(first['digest'], many['digest'])

    def test_dead_worker_is_not_evaluated(self):
        with self.assertRaises(nt.CouldNotRead):
            list(nt.ordered_read(crash_worker, [1, 2], 2))

    def test_words_and_sentences_design_4(self):
        # Every listed separator creates sentence context. Colon, URL syntax
        # and encoded padding remain in a word.
        for sep in [' ', '\t', ',', ';', '\\', '|', '"', "'", '[', ']', '\u2003', '“', '”']:
            report = compare(('alpha' + sep + 'beta').encode(), b'alpha\nbeta')
            self.assertIn('alpha' + sep + 'beta', texts(report, 'sentence'))
            self.assertNotIn('alpha', texts(report, 'word'))
            self.assertNotIn('alpha' + sep + 'beta', texts(report, 'word'))
        self.assertIn('https://example.invalid/a?b=c', texts(compare(b'https://example.invalid/a?b=c'), 'word'))
        short = compare(b'YWJjZA==')
        self.assertIn('YWJjZA==', texts(short, 'word'))
        self.assertIn('abcd', short['lines'][0]['readings'])
        self.assertNotIn('abcd', texts(short))
        self.assertIn('brand-new', texts(compare(b'brand-new', whole=True), 'sentence'))
        path_unit = compare(b'candidate.json', path='candidate.json', whole=True)
        self.assertIn('candidate.json', texts(path_unit, 'sentence'))
        self.assertFalse(texts(path_unit, 'unread'))
        multiline = compare(b'{"x":"alpha\\nbeta"}', b'alpha\nbeta', path='candidate.json')
        self.assertIn('alpha\nbeta', texts(multiline, 'sentence'))

    def test_public_units_not_public_bag_of_words(self):
        self.assertEqual(compare(b'alpha beta', b'alpha beta')['lines'], [])
        self.assertIn('beta alpha', texts(compare(b'beta alpha', b'alpha beta'), 'sentence'))
        self.assertIn('unknown', texts(compare(b'unknown', b'known')))
        vocabulary = nt.Vocabulary()
        vocabulary.add(b'plain', 'public/path')
        result = nt.compare(vocabulary, [NAME], [item(b'public/path', whole=True)])
        self.assertEqual(result['lines'], [])

    def test_full_text_and_decoded_layer_design_1(self):
        long = 'Z' * 260 + 'UnlistedVellwick'
        report = compare(long.encode())
        self.assertIn(long, texts(report))
        encoded = base64.b64encode(b'public phrase UnlistedVellwick')
        report = compare(encoded, b'public phrase')
        self.assertIn('UnlistedVellwick', texts(report, 'word'))
        self.assertNotIn('public', texts(report, 'word'))
        self.assertIn(b'public phrase UnlistedVellwick', report['decoded'])
        report = compare(base64.b64encode(b'public phrase'), b'public phrase')
        self.assertNotIn('public phrase', texts(report))
        self.assertEqual(texts(report), [base64.b64encode(b'public phrase').decode()])

    def test_decoded_json_uses_json_units(self):
        raw = b'{"x":"Zqxvoria \\u0050lenwick"}'
        report = compare(base64.b64encode(raw))
        self.assertGreater(report['counts']['stop'], 0)
        clean = b'{"x":"ordinary public body"}'
        vocabulary = nt.Vocabulary()
        vocabulary.add(clean, 'public.json')
        report = nt.compare(vocabulary, [NAME], [item(base64.b64encode(clean))])
        self.assertNotIn(clean.decode(), texts(report, 'sentence'))
        self.assertNotIn('ordinary public body', texts(report, 'sentence'))
        self.assertNotIn('ordinary', texts(report, 'word'))
        report = compare(base64.b64encode(b'{"green":"expect"}'), entries=['Greene'])
        self.assertEqual(report['counts']['stop'], 0)
        self.assertEqual(report['counts']['needs_answer'], 0)
        report = compare(base64.b64encode(b'{"first":"Zqxvoria","last":"Plenwick"}'))
        self.assertTrue(texts(report, 'crossing'))
        self.assertEqual(report['counts']['stop'], 0)

    def test_binary_decoded_forms_are_retained(self):
        raw = b'\xffsynthetic-credential-value\x81'
        report = compare(base64.b64encode(raw))
        self.assertIn(raw, report['decoded'])
        self.assertTrue(texts(report, 'unread'))

    def test_nul_only_guesses_do_not_recurse_as_utf16(self):
        raw = b'\x00' * 65536
        encoded = base64.b64encode(raw)
        result = nt.forms.scan(encoded, ['unused-name'], reading=True)
        self.assertFalse(result['refused'])
        self.assertIn(raw, result['decoded_bytes'])
        self.assertEqual(sum(bool(f['text']) and not f['text'].strip('\0') for f in result['decoded']), 1)
        self.assertTrue(texts(compare(encoded), 'unread'))

    def test_nested_nonprintable_utf16_is_preserved(self):
        raw = NAME.encode('utf-16-le').decode('latin-1').encode('utf-16-le')
        report = compare(base64.b64encode(raw))
        self.assertGreater(report['counts']['stop'], 0)
        self.assertIn(NAME.encode(), report['decoded'])

    def test_members_and_trailing_design_2(self):
        for encode in [lambda b: gzip.compress(b, mtime=0), bz2.compress, lzma.compress, zlib.compress]:
            encoded = base64.b64encode(encode(b'public text') + encode(NAME.encode()))
            report = compare(encoded, b'public text')
            self.assertGreater(report['counts']['stop'], 0)
            self.assertIn(NAME.encode(), report['decoded'])
            declared = json.dumps(dict(body=base64.b64encode(encode(b'clean') + b'trailing').decode(), encoding='base64')).encode()
            unread = compare(declared, path='candidate.json')['lines']
            self.assertTrue(any(row['kind'] == 'unread' and row['text'].encode('utf-8', 'surrogateescape') == encode(b'clean') + b'trailing' for row in unread))
        # Header-only guesses are ordinary short new words, never scanner errors.
        guess = base64.b64encode(b'\x1f\x8bbroken')
        self.assertIn(guess.decode(), texts(compare(guess)))
        self.assertFalse(texts(compare(guess), 'unread'))

    def test_zip_comments_extra_and_members(self):
        archive = io.BytesIO()
        info = zipfile.ZipInfo('public.txt')
        info.comment = NAME.encode()
        info.extra = b'\xfe\xca' + len(NAME.encode()).to_bytes(2, 'little') + NAME.encode()
        with zipfile.ZipFile(archive, 'w') as out:
            out.comment = NAME.encode()
            out.writestr(info, 'clean')
            out.writestr('second.txt', NAME)
        report = compare(base64.b64encode(archive.getvalue()))
        self.assertGreater(report['counts']['stop'], 0)
        origins = [origin for row in report['lines'] for origin in row['origins']]
        for label in ['zip-comment', 'zip-extra', 'zip']:
            self.assertTrue(any(label in origin for origin in origins), label)
        declared = json.dumps(dict(kept=base64.b64encode(archive.getvalue() + b'tail').decode())).encode()
        self.assertTrue(texts(compare(declared, path='candidate.json'), 'unread'))

    def test_zip_comment_locations_are_independent(self):
        for location in ('archive', 'member', 'empty'):
            archive = io.BytesIO()
            info = zipfile.ZipInfo('ordinary.txt')
            if location == 'member':
                info.comment = NAME.encode()
            with zipfile.ZipFile(archive, 'w') as output:
                if location in ('archive', 'empty'):
                    output.comment = NAME.encode()
                if location != 'empty':
                    output.writestr(info, 'ordinary body')
            report = compare(base64.b64encode(archive.getvalue()))
            self.assertGreater(report['counts']['stop'], 0, location)
            self.assertTrue(any(origin.endswith(' > zip-comment') for row in report['lines'] for origin in row['origins']), location)

    def test_zip_central_extra_is_independent(self):
        archive = io.BytesIO()
        info = zipfile.ZipInfo('ordinary.txt')
        info.extra = b'\xfe\xca' + len(NAME.encode()).to_bytes(2, 'little') + NAME.encode()
        with zipfile.ZipFile(archive, 'w') as output:
            output.writestr(info, 'ordinary body')
        raw = bytearray(archive.getvalue())
        start = 30 + int.from_bytes(raw[26:28], 'little')
        raw[start + 4:start + 4 + len(NAME)] = b'Q' * len(NAME)
        report = compare(base64.b64encode(raw))
        self.assertGreater(report['counts']['stop'], 0)
        self.assertTrue(any(origin.endswith(' > zip-extra-field') for row in report['lines'] for origin in row['origins']))

    def test_zip_local_extra_is_independent(self):
        archive = io.BytesIO()
        info = zipfile.ZipInfo('ordinary.txt')
        info.extra = b'\xfe\xca' + len(NAME.encode()).to_bytes(2, 'little') + NAME.encode()
        with zipfile.ZipFile(archive, 'w') as output:
            output.writestr(info, 'ordinary body')
        raw = bytearray(archive.getvalue())
        central = raw.index(b'PK\x01\x02')
        start = central + 46 + int.from_bytes(raw[central + 28:central + 30], 'little')
        raw[start + 4:start + 4 + len(NAME)] = b'Q' * len(NAME)
        report = compare(base64.b64encode(raw))
        self.assertGreater(report['counts']['stop'], 0)
        self.assertTrue(any('zip-extra-local-field' in origin for row in report['lines'] for origin in row['origins']))

    def test_numbered_names_design_3(self):
        result = compare(b'e02119 e00001 e999999')
        self.assertTrue(texts(result, 'numbered'))
        row = next(r for r in result['lines'] if r['kind'] == 'numbered')
        self.assertEqual((row['text'], row['count'], row['first'], row['last']), ('e#', 3, 1, 999999))
        self.assertNotIn('e#', texts(compare(b'e02119', b'e00001')))
        for text in [b'192.0.2.19', b'2027-01-01', b'12:34:56', b'+1-555-010-2345', b'e1234567', b'abc12def3']:
            self.assertIn(text.decode(), texts(compare(text), 'word'))
        self.assertIn('e02119', texts(compare(b'\\e02119'), 'word'))
        self.assertIn('alpha_#', texts(compare(b'alpha_12'), 'numbered'))

        long_name = 'Vellwick' * 6
        result = compare((long_name + '000001 ' + long_name + '000009').encode())
        self.assertEqual(texts(result, 'numbered'), [long_name + '#'])
        self.assertFalse(texts(result, 'unread'))
        self.assertEqual(compare((long_name + '000002').encode(), (long_name + '000001').encode())['lines'], [])

    def test_digest_context_design_7(self):
        # Lone surrogate code units in both byte orders make this an opaque
        # digest rather than plausible ASCII or UTF-16 text.
        value = ('d8d8' * 16)
        self.assertTrue(nt._digest_bytes(value))
        self.assertTrue(texts(compare(value.encode()), 'digests'))
        for prefix in ['sha256:', 'sha256-']:
            self.assertIn(prefix + '<sha256>', texts(compare((prefix + value).encode())))
        for key in ['sha256', 'digest', 'hash', 'content_sha256', 'payload_digest', 'body_hash']:
            self.assertTrue(texts(compare(json.dumps({key: value}).encode(), path='candidate.json'), 'digests'))
        self.assertTrue(texts(compare(json.dumps({'key': value}).encode(), path='candidate.json'), 'digests'))
        report = compare(('blob-' + value + '.json').encode(), path='blob-' + value + '.json', whole=True)
        self.assertIn('blob-<sha256>.json', texts(report))
        for raw in [b'ZqxvoriaPlenwickZqxvoriaPlenwick!!', (NAME[:16]).encode('utf-16-le')]:
            self.assertFalse(nt._digest_bytes(raw.hex()))
            self.assertFalse(texts(compare(('sha256:' + raw.hex()).encode()), 'digests'))

    def test_unicode_design_6_and_spelling_C1_M6(self):
        for text in ['ZQXVORIA_PLENWICK', 'Zqxvoria-Plenwick', 'Plenwick Zqxvoria',
                     'Zqxvória Plenwick', 'Zqxvo\u200bria Plenwick', 'Ｚｑｘｖｏｒｉａ Plenwick',
                     'Zqxvоria Plenwick']:
            report = compare(text.encode())
            self.assertGreater(report['counts']['stop'], 0, text)
        self.assertTrue(nt.matches('Cafe\u0301', ['Café']))
        self.assertFalse(nt.matches('ordinary', [NAME]))
        self.assertIn('café', texts(compare('café'.encode())))
        row = next(r for r in compare('café'.encode())['lines'] if r['text'] == 'café')
        self.assertEqual(row['escaped'], 'caf\\u00e9')

    def test_four_outcomes_design_5(self):
        self.assertGreater(compare(NAME.encode())['counts']['stop'], 0)
        report = compare(b'prefixZqxvoriaPlenwicksuffix')
        self.assertEqual(report['counts']['stop'], 0)
        self.assertGreater(report['counts']['needs_answer'], 0)
        self.assertGreater(compare(b'prefixZqxvoriaPlenwickSuffix')['counts']['stop'], 0)
        self.assertGreater(compare(b'prefixZQXVORIAPLENWICKsuffix')['counts']['stop'], 0)
        report = compare(NAME.encode(), NAME.encode())
        self.assertEqual(report['lines'], [])
        self.assertTrue(report['public_hits'])
        report = compare(b'new page here', b'page', entries=['page'])
        self.assertEqual(report['counts']['stop'], 0)
        self.assertGreater(report['counts']['needs_answer'], 0)
        report = compare(b'new pages here', b'page', entries=['page'])
        self.assertEqual(report['counts']['needs_answer'], 0)  # short word boundary

    def test_layer_two_is_needed_for_public_words(self):
        report = compare(NAME.encode(), b'Zqxvoria\nPlenwick')
        self.assertNotIn('Zqxvoria', texts(report, 'word'))
        self.assertNotIn('Plenwick', texts(report, 'word'))
        self.assertIn(NAME, texts(report, 'sentence'))
        self.assertGreater(report['counts']['stop'], 0)

    def test_crossings_M7_and_keys(self):
        for data, path in [(b'Zqxvoria\nPlenwick', 'candidate.txt'),
                           (b'{"first":"Zqxvoria","last":"Plenwick"}', 'candidate.json')]:
            report = compare(data, path=path)
            self.assertTrue(texts(report, 'crossing'))
            self.assertEqual(report['counts']['stop'], 0)
            self.assertGreater(report['counts']['needs_answer'], 0)
            unchanged = compare(data, data, path=path)
            self.assertEqual(unchanged['lines'], [])
            self.assertTrue(unchanged['public_hits'])
        # Raw JSON punctuation must not glue a key to a value.
        old = b'{"first":"Zqxvoria","last":"Plenwick"}'
        renamed = b'{"given":"Zqxvoria","family":"Plenwick"}'
        public_values = compare(renamed, old, path='candidate.json')
        self.assertEqual(public_values['counts']['needs_answer'], 0)
        self.assertTrue(public_values['public_hits'])
        report = compare(b'{"Zqxvoria":"Plenwick"}', path='candidate.json')
        self.assertEqual(report['counts']['needs_answer'], 0)
        # The review's exact fragments: JSON keys do not create "Greene".
        report = compare(b'{"green":"expect"}', path='candidate.json', entries=['Greene'])
        self.assertEqual(report['counts']['needs_answer'], 0)
        self.assertEqual(compare(b'Tate_said', entries=['Tate'])['counts']['stop'] > 0, True)
        self.assertFalse(nt.matches('potatoes', ['Tate']))
        self.assertFalse(nt.matches('x\u200bTate\u200by', ['Tate']))

    def test_json_jsonl_duplicate_keys_design_8(self):
        for path, data in [('candidate.json', b'{"x":"clean","x":"Zqxvoria Plenwick"}'),
                           ('candidate.jsonl', b'{"x":"clean"}\n{"x":"Zqxvoria Plenwick"}\n'),
                           ('candidate.json', b'{"Zqxvoria Plenwick":"safe","Zqxvoria Plenwick":"safe"}'),
                           ('candidate.json', b'{"x":"Zqxvoria \\u0050lenwick"}')]:
            self.assertGreater(compare(data, path=path)['counts']['stop'], 0)
        for data in [b'{broken', b'\xef\xbb\xbf{"x":"safe"}', b'{"x":NaN}', b'{"x":"safe"} trailing']:
            self.assertTrue(any(t.startswith('does not parse: ') for t in texts(compare(data, path='candidate.json'), 'unread')))
        records = nt.forms.json_strings('{"same":"one","same":"two"}')
        self.assertEqual(sum(r[4] for r in records), 2)
        self.assertTrue(texts(compare(b'\xff'), 'unread'))

    def test_unread_definition_design_9_C2_C6_H2_H4(self):
        for data in [b'A' * 33, b'F' * 33, b'%' + b'FF%' * 16 + b'FF', b'!' * 33]:
            self.assertTrue(texts(compare(data), 'unread'), data)
        self.assertFalse(texts(compare(b'A' * 32), 'unread'))
        good = base64.b64encode(b'A new ordinary readable sentence')
        self.assertFalse(texts(compare(good), 'unread'))
        for data in [b'{"body":"/w==","encoding":"base64"}', b'{"body":"opaque","encoding":"brotli"}', b'{"kept":"AQIDBA=="}']:
            self.assertTrue(texts(compare(data, path='candidate.json'), 'unread'))
        # Cut base64, Latin-1, base32, ascii85 and rot13 need not decode:
        # layer 1 must still show their entire spelling (or its unread line).
        raw = NAME.encode('latin-1')
        payloads = [base64.b64encode(raw)[:-3], base64.b32encode(raw), base64.a85encode(raw),
                    b'Mdkibevn Cyrajvpx', base64.b64encode(b'Zqxv\xf3ria Plenwick')]
        for payload in payloads:
            self.assertIn(payload.decode(), texts(compare(payload)))

    def test_clean_H6_M1_and_forms(self):
        for raw in [b'ordinary English text', b'x marks the spot', b'(read only)', b'8080',
                    b"pattern = r'(?<![x])'", b'{"kept":"cHVibGljIGJvZHk="}']:
            report = compare(raw, raw, path='candidate.json' if raw.startswith(b'{') else 'candidate.txt')
            self.assertEqual(report['lines'], [])
        for encode in [base64.b64encode, lambda b: b.hex().encode(),
                       lambda b: nt.forms.urllib.parse.quote_from_bytes(b).encode(),
                       lambda b: b''.join(('=%02X' % c).encode() for c in b),
                       lambda b: b''.join(('\\x%02x' % c).encode() for c in b)]:
            self.assertGreater(compare(encode(NAME.encode()))['counts']['stop'], 0)
        self.assertFalse(nt.forms.scan(base64.b64encode(b'\x1f\x8bbroken'), [NAME])['refused'])
        # No short UTF-16 guess on arbitrary fragments.
        result = nt.forms.scan('Ζξηπ'.encode('utf-16-le'), ['Ζξηπ'])
        self.assertFalse(result['hits'])
        long_name = 'Ζξηπ' * 4
        for codec in ('utf-16-le', 'utf-16-be'):
            report = compare(base64.b64encode(long_name.encode(codec)), entries=[long_name])
            self.assertGreater(report['counts']['stop'], 0)
            self.assertIn(long_name.encode(), report['decoded'])

    def test_unread_units_bind_each_body(self):
        public = b'{"body":"oldopaque","encoding":"brotli"}'
        candidate = b'[{"body":"newopaqueA","encoding":"brotli"},{"body":"newopaqueB","encoding":"brotli"}]'
        report = compare(candidate, public, path='candidate.json')
        self.assertEqual(set(texts(report, 'unread')), {'newopaqueA', 'newopaqueB'})
        before = compare(b'{"body":"newopaqueA","encoding":"brotli"}', path='candidate.json')
        after = compare(b'{"body":"newopaqueB","encoding":"brotli"}', path='candidate.json')
        left = next(r['digest'] for r in before['lines'] if r['kind'] == 'unread')
        right = next(r['digest'] for r in after['lines'] if r['kind'] == 'unread')
        self.assertNotEqual(left, right)

    def test_short_entries_require_word_boundaries(self):
        for text, entry in [('State', 'Tate'), ('NewTate', 'Tate'), ('PAGECount', 'page')]:
            self.assertFalse(nt.matches(text, [entry]))
        self.assertEqual(nt.matches('_Tate-', ['Tate']), {1: True})
        self.assertEqual(nt.matches('Tate', ['Tate']), {1: True})

    def test_casefolded_visual_aliases_are_conservative(self):
        for value, entry in [('WaIsh', 'Walsh'), ('PIenwick', 'Plenwick'),
                             ('Νame', 'Name'), ('Ηale', 'Hale'), ('Υard', 'Yard'),
                             ('Μark', 'Mark'), ('Ϲafe', 'Cafe')]:
            self.assertTrue(nt.matches(value, [entry]), value)
        # A fuzzy match does not turn a different literal public word into an
        # exemption for the owner's entry.
        self.assertGreater(compare(b'Walsh', b'Waish', entries=['Walsh'])['counts']['stop'], 0)

    def test_entries_and_self_test_M4(self):
        self.assertEqual(nt.load_entries(b'Zqxvoria\nPlenwick\n'), ['Zqxvoria', 'Plenwick'])
        for raw in [b'', b'\xff', b'---', b'valid\n\n', b'\xef\xbb\xbfvalid']:
            with self.assertRaises(nt.CouldNotRead):
                nt.load_entries(raw)
        self.assertTrue(nt.self_test([NAME, 'page', 'Tate', 'Café', 'a', 'ab']))
        with mock.patch.object(nt, 'matches', return_value={}):
            with self.assertRaisesRegex(nt.CouldNotRead, '^entry 0$'):
                nt.self_test([NAME])
        with mock.patch.object(nt, '_read', side_effect=nt.CouldNotRead('decoder failure')):
            with self.assertRaisesRegex(nt.CouldNotRead, '^entry 1$'):
                nt.self_test([NAME])
        self.assertEqual(compare(b'safe', entries=['page', 'Tate', 'Walsh'])['counts']['short_entries'], [1, 2])

    def test_provenance_digest_and_no_truncation(self):
        vocabulary = nt.Vocabulary()
        report = nt.compare(vocabulary, [NAME], [dict(item(b'newword', 'file%d.txt' % n), id=str(n)) for n in range(5)])
        row = next(r for r in report['lines'] if r['text'] == 'newword')
        self.assertEqual(row['files'], ['file0.txt', 'file1.txt', 'file2.txt', 'file3.txt', 'file4.txt'])
        self.assertEqual(row['count'], 5)
        self.assertNotEqual(compare(b'newword')['digest'], compare(b'newwore')['digest'])
        self.assertNotEqual(compare(b'newword')['lines'][0]['digest'], compare(b'newwore')['lines'][0]['digest'])
        moved = compare(b'newword', path='elsewhere.txt')
        self.assertNotEqual(compare(b'newword')['digest'], moved['digest'])
        self.assertEqual(compare(b'newword')['digest'], compare(b'newword')['digest'])

    def test_limits_are_not_evaluated(self):
        with mock.patch.object(nt.forms, 'scan', return_value=dict(decoded=[], refusals=[dict(exception='LimitError')])):
            with self.assertRaises(nt.CouldNotRead):
                compare(b'text')

    def test_mutation_controls(self):
        # Each row breaks one logical guard. Run the actual test under that
        # mutant; a syntax/import failure is an error and does not count.
        original_fold = nt._fold
        mutations = [
            ('test_words_and_sentences_design_4', nt, '_UNICODE_WORD', nt.re.compile(r'\S+')),
            ('test_words_and_sentences_design_4', nt, '_ASCII_WORD', nt.re.compile(r'\S+')),
            ('test_words_and_sentences_design_4', nt, '_ASCII_SEPARATOR', nt.re.compile(r'\s')),
            ('test_public_units_not_public_bag_of_words', nt.Vocabulary, 'add', lambda *a, **k: None),
            ('test_full_text_and_decoded_layer_design_1', nt, '_plain_units', lambda *a, **k: iter(())),
            ('test_decoded_json_uses_json_units', nt, '_decoded_json', lambda value: False),
            ('test_members_and_trailing_design_2', nt.forms, 'compressed_members', lambda blob, label, limit: [b'public text']),
            ('test_numbered_names_design_3', nt, '_fold', lambda kind, text, *a: (kind, text, None)),
            ('test_digest_context_design_7', nt, '_digest_bytes', lambda text: False),
            ('test_unicode_design_6_and_spelling_C1_M6', nt, 'reduced', lambda text, positions=False: (text.lower(), list(range(len(text)))) if positions else text.lower()),
            ('test_four_outcomes_design_5', nt, '_boundary', lambda *a: False),
            ('test_layer_two_is_needed_for_public_words', nt, 'matches', lambda *a: {}),
            ('test_digest_context_design_7', nt, '_digest_bytes', lambda text: True),
            ('test_casefolded_visual_aliases_are_conservative', nt, '_visual_name', lambda text: text),
            ('test_crossings_M7_and_keys', nt, 'matches', lambda *a: {}),
            ('test_json_jsonl_duplicate_keys_design_8', nt, '_valid_json', lambda *a: None),
            ('test_unread_definition_design_9_C2_C6_H2_H4', nt, '_opaque', lambda *a: False),
            ('test_entries_and_self_test_M4', nt, 'load_entries', lambda raw: []),
            ('test_provenance_digest_and_no_truncation', nt, 'digest', lambda value: 'constant'),
        ]
        for test, target, name, replacement in mutations:
            result = unittest.TestResult()
            with mock.patch.object(target, name, replacement):
                NewText(test).run(result)
            self.assertFalse(result.errors, (test, result.errors))
            self.assertTrue(result.failures, test)
        # Filter a real zip reader's comment: metadata guard must notice it.
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'nul_only', lambda data: False):
            NewText('test_nul_only_guesses_do_not_recurse_as_utf16').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'nul_only', lambda data: not nt.forms.printable(data)):
            NewText('test_nested_nonprintable_utf16_is_preserved').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_decoder = nt.forms.scan
        def drop_binary(*args, **kwargs):
            result = original_decoder(*args, **kwargs)
            result['decoded_bytes'] = []
            return result
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'scan', drop_binary):
            NewText('test_binary_decoded_forms_are_retained').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_boundary = nt._boundary
        result = unittest.TestResult()
        with mock.patch.object(nt, '_boundary', lambda text, first, last, case=True: original_boundary(text, first, last, True)):
            NewText('test_short_entries_require_word_boundaries').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        def generic_unread(*args, **kwargs):
            result = original_decoder(*args, **kwargs)
            for row in result['refusals']:
                row['data'] = b'could not read'
            return result
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'scan', generic_unread):
            NewText('test_unread_units_bind_each_body').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_json = nt.forms.json_strings
        def deduplicate_keys(text):
            seen = set()
            records = []
            for row in original_json(text):
                if row[4] and row[0] in seen:
                    continue
                if row[4]:
                    seen.add(row[0])
                records.append(row)
            return records
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'json_strings', deduplicate_keys):
            NewText('test_json_jsonl_duplicate_keys_design_8').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_read = nt._read
        def parse_whole_as_file(data, path, whole=False):
            return original_read(data, path, False if str(path).endswith('.json') else whole)
        result = unittest.TestResult()
        with mock.patch.object(nt, '_read', parse_whole_as_file):
            NewText('test_words_and_sentences_design_4').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_units = nt._plain_units
        def truncate_units(*args, **kwargs):
            for kind, text, origin, escaped, flag in original_units(*args, **kwargs):
                yield kind, text[:200], origin, escaped, flag
        result = unittest.TestResult()
        with mock.patch.object(nt, '_plain_units', truncate_units):
            NewText('test_full_text_and_decoded_layer_design_1').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_members = nt.forms.compressed_members
        def ignore_trailing(blob, label, limit):
            return original_members(blob[:-8] if blob.endswith(b'trailing') else blob, label, limit)
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'compressed_members', ignore_trailing):
            NewText('test_members_and_trailing_design_2').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_scan = nt.forms.scan
        def no_zip_metadata(*args, **kwargs):
            result = original_scan(*args, **kwargs)
            result['decoded'] = [d for d in result['decoded'] if 'zip-comment' not in d['chain'] and 'zip-extra' not in d['chain']]
            return result
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'scan', no_zip_metadata):
            NewText('test_zip_comments_extra_and_members').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        def no_local_extra(*args, **kwargs):
            result = original_scan(*args, **kwargs)
            result['decoded'] = [d for d in result['decoded'] if 'zip-extra-local' not in d['chain']]
            return result
        result = unittest.TestResult()
        with mock.patch.object(nt.forms, 'scan', no_local_extra):
            NewText('test_zip_local_extra_is_independent').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        result = unittest.TestResult()
        def no_central_extra(*args, **kwargs):
            result = original_scan(*args, **kwargs)
            result['decoded'] = [d for d in result['decoded'] if not d['chain'].endswith(' > zip-extra-field')]
            return result
        with mock.patch.object(nt.forms, 'scan', no_central_extra):
            NewText('test_zip_central_extra_is_independent').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        original_zip = nt.forms.zipfile.ZipFile
        for location in ('archive', 'member'):
            def omit_comment(*args, **kwargs):
                archive = original_zip(*args, **kwargs)
                if location == 'archive':
                    archive.comment = b''
                else:
                    for info in archive.infolist():
                        info.comment = b''
                return archive
            result = unittest.TestResult()
            with mock.patch.object(nt.forms.zipfile, 'ZipFile', omit_comment):
                NewText('test_zip_comment_locations_are_independent').run(result)
            self.assertFalse(result.errors)
            self.assertTrue(result.failures, location)
        def no_empty_zip(*args, **kwargs):
            source = args[0]
            if isinstance(source, io.BytesIO) and source.getvalue().startswith(b'PK\x05\x06'):
                raise zipfile.BadZipFile()
            return original_zip(*args, **kwargs)
        result = unittest.TestResult()
        with mock.patch.object(nt.forms.zipfile, 'ZipFile', no_empty_zip):
            NewText('test_zip_comment_locations_are_independent').run(result)
        self.assertFalse(result.errors)
        self.assertTrue(result.failures)
        self.assertIs(nt._fold, original_fold)


if __name__ == '__main__':
    unittest.main()
