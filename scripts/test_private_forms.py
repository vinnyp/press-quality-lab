#!/usr/bin/env python3
"""Synthetic controls for decoding, provenance, refusal and name search."""
import base64
import bz2
import gzip
import importlib.util
import io
import json
import lzma
from pathlib import Path
import quopri
import tracemalloc
import unittest
from unittest import mock
import urllib.parse
import zipfile
import zlib

SPEC = importlib.util.spec_from_file_location('private_forms', Path(__file__).with_name('private_forms.py'))
forms = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(forms)
NAME = 'Zqxvoria Plenwick'
OTHER = 'Ordinary Velvex'


def fixtures(name):
    raw = name.encode()
    encoded = base64.b64encode(raw)
    archive = io.BytesIO()
    with zipfile.ZipFile(archive, 'w') as out:
        out.writestr('payload.txt', raw, compress_type=zipfile.ZIP_DEFLATED)
    result = {
        'plain': raw, 'gzip': gzip.compress(raw, mtime=0), 'zlib': zlib.compress(raw),
        'bzip2': bz2.compress(raw), 'xz': lzma.compress(raw), 'zip': archive.getvalue(),
        'utf16': name.encode('utf-16'), 'utf16le': name.encode('utf-16-le'),
        'utf16be': name.encode('utf-16-be'),
        'utf16be_marked': b'\xfe\xff' + name.encode('utf-16-be'), 'invalid_utf8': b'\xff' + raw,
        'duplicate': b'{"x":"' + encoded + b'","x":"safe"}',
        'deep': b'[' * 1500 + json.dumps(name).encode() + b']' * 1500,
        'nan': ('{"n":NaN,"v":' + json.dumps(name) + '}').encode(),
        'surrogate': ('{"s":"\\ud800","v":' + json.dumps(name) + '}').encode(),
        'form': urllib.parse.quote_plus(name).encode(),
        'escapes_x': ''.join('\\x%02x' % c for c in raw).encode(),
        'escapes_u': ''.join('\\u%04x' % ord(c) for c in name).encode(),
        'ansi': name.replace('v', '\x1b[31mv\x1b[0m').encode(),
        'html': name.replace('v', '<b>v</b>').encode(),
        'html_attribute': name.replace('v', '<b title=">">v</b>').encode(),
        'ansi_osc': name.replace('v', '\x1b]8;;https://example.invalid\x07v\x1b]8;;\x07').encode(),
        'outside_json_escapes': b'{"x":"safe"} ' + ''.join('\\u%04x' % ord(c) for c in name).encode(),
        'soft_hyphen': name.replace('v', '\u00adv').encode(),
        'quoted_printable': ''.join('=%02X' % c for c in raw).encode(),
        'qp_wrap': raw[:4] + b'=\n' + raw[4:],
        'b64_wrapped': b'\n'.join(encoded[i:i+8] for i in range(0, len(encoded), 8)),
        'hex_wrapped': b'\n'.join(raw.hex().encode()[i:i+8] for i in range(0, len(raw.hex()), 8)),
        'b64_url': base64.urlsafe_b64encode(raw),
        'b64_equals': b'payload=' + encoded,
        'hex_equals': b'payload=' + raw.hex().encode(),
        'b64_path': b'https://example.invalid/' + encoded + b'/end',
        'hex_path': b'https://example.invalid/' + raw.hex().encode() + b'/end',
        'nested': json.dumps({'response': {'body': base64.b64encode(gzip.compress(raw, mtime=0)).decode(), 'encoding': 'base64'}}).encode(),
    }
    for offset in range(4):
        result['b64_prefix_%d' % offset] = b'X' * offset + encoded
        result['hex_prefix_%d' % offset] = b'X' * offset + raw.hex().encode()
    for separator in ('', '.', '_'):
        result['joined_' + repr(separator)] = name.replace(' ', separator).encode()
    result['reverse_words'] = ' '.join(reversed(name.split())).encode()
    result['reverse_chars'] = name[::-1].encode()
    result['parts'] = (' filler '.join(name.split())).encode()
    result['json_parts'] = json.dumps(dict(zip(('first', 'last'), name.split()))).encode()
    return result


class PrivateForms(unittest.TestCase):
    def test_all_forms_and_clean_twins(self):
        positive, negative = fixtures(NAME), fixtures(OTHER)
        for label, blob in positive.items():
            with self.subTest(form=label):
                result = forms.scan(blob, [NAME])
                self.assertTrue(result['hits'], label)
                if label in ('gzip', 'zlib', 'bzip2', 'xz', 'zip'):
                    self.assertTrue(any(label in h['chain'].split(' > ') for h in result['hits']), label)
                if label == 'form':
                    self.assertTrue(any('URL/form' in h['chain'] for h in result['hits']), label)
                if label in ('duplicate', 'deep', 'nan', 'surrogate'):
                    self.assertTrue(any('JSON' in h['chain'] for h in result['hits']), label)
                self.assertFalse(result['refused'], (label, result['refusals']))
                clean = forms.scan(negative[label], [NAME])
                self.assertFalse(clean['hits'], label)
                self.assertFalse(clean['refused'], (label, clean['refusals']))

    def test_deep_paths_use_linear_memory(self):
        tracemalloc.start()
        try:
            result = forms.json_strings('[' * 10000)
            peak = tracemalloc.get_traced_memory()[1]
        finally:
            tracemalloc.stop()
        self.assertEqual(result, [])
        self.assertLess(peak, 12 * 1024 * 1024)

    def test_declared_control_doubt(self):
        clean = forms.scan(b'{"kept":"cHVibGljIGJvZHk="}', [NAME])
        self.assertEqual(clean['doubtful'], [])
        result = forms.scan(b'{"kept":"AAAA"}', [NAME])
        self.assertEqual(len(result['doubtful']), 1)
        self.assertEqual(result['doubtful'][0]['pointer'], '/kept')
        self.assertIn('base64', result['doubtful'][0]['chain'])

    def test_ascii_normalization(self):
        self.assertTrue(forms.scan(b'zQXVORIA PLENWICK', [NAME])['hits'])
        self.assertTrue(forms.scan('Ｚｑｘｖｏｒｉａ Plenwick'.encode(), [NAME])['hits'])

    def test_source_declarations(self):
        raw = b"pattern = r'(?<![x])'"
        clean = forms.scan(raw, [NAME])
        self.assertFalse(clean['refused'], clean['refusals'])
        planted = forms.scan(raw + b' ' + NAME.encode(), [NAME])
        self.assertTrue(planted['hits'])
        self.assertFalse(planted['refused'])
        # Python versions differ on which text makes the parser give up, so
        # raise each of its errors directly.
        for error in (AssertionError, NotImplementedError):
            with mock.patch.object(forms.TextContent, 'feed', side_effect=error):
                found = forms.scan(raw + b' ' + NAME.encode(), [NAME])
                try:
                    text = forms.strip_markup('a &amp; b')
                except error:
                    self.fail('a parser error escaped')
            self.assertTrue(found['hits'])
            self.assertFalse(found['refused'], found['refusals'])
            self.assertEqual(text, 'a & b')

    def test_declared_input(self):
        self.assertFalse(forms.scan(b'ordinary body', [NAME], declared=True)['refused'])
        self.assertTrue(forms.scan(b'\x81\x82\x83', [NAME], declared=True)['refused'])

    def test_plain_data(self):
        for text in ('x marks the spot', '(read only)', '8080', 'An ordinary English file with several lines.\nNothing unusual here.'):
            result = forms.scan(text.encode(), [NAME])
            self.assertEqual((result['hits'], result['refused'], result['doubtful']), ([], False, []))
            planted = forms.scan((text + ' ' + NAME).encode(), [NAME])
            self.assertTrue(planted['hits'])
            self.assertFalse(planted['refused'])

    def test_ordinary_binary_and_declared_body(self):
        self.assertFalse(forms.scan(b'\xff %41 + ordinary', [NAME])['refused'])
        for field in ('encoding', 'body_encoding'):
            result = forms.scan(json.dumps(dict(body='opaque', **{field: 'brotli'})).encode(), [NAME])
            self.assertTrue(result['refused'])
        self.assertFalse(forms.scan(b'{"body":"ordinary text","body_encoding":"utf8"}', [NAME])['refused'])

    def test_unmarked_utf16_without_zero_bytes(self):
        for codec in ('utf-16-le', 'utf-16-be'):
            for encode in (lambda b: b, base64.b64encode):
                result = forms.scan(encode(('Ζξηπ' * 4).encode(codec)), ['Ζξηπ'])
                self.assertTrue(result['hits'])
                self.assertTrue(any(d['text'] == 'Ζξηπ' * 4 for d in result['decoded']))
                self.assertFalse(forms.scan(encode('Ωψφχ'.encode(codec)), ['Ζξηπ'])['hits'])

    def test_normalization(self):
        self.assertTrue(forms.scan('Cafe\u0301 \u200bＰＬＥＮＷＩＣＫ'.encode(), ['Café Plenwick'])['hits'])
        self.assertFalse(forms.scan('Cafe\u0301 other'.encode(), ['Café Plenwick'])['hits'])

    def test_provenance_and_masked_keys(self):
        blob = b'{\n"response":{"body":"WnF4dm9yaWEgUGxlbndpY2s="}}'
        result = forms.scan(blob, [NAME])
        self.assertTrue(any(h['pointer'] == '/response/body' and h['line'] == 2 and 'base64' in h['chain'] for h in result['hits']))
        self.assertTrue(any(d['text'] == NAME and d['pointer'] == '/response/body' for d in result['decoded']))
        multiline = forms.scan(b'plain text\nmore text\nWnF4dm9yaWEgUGxlbndpY2s=', [NAME])
        self.assertTrue(any(h['line'] == 3 and 'base64' in h['chain'] for h in multiline['hits']))
        result = forms.scan(json.dumps({NAME: NAME}).encode(), [NAME])
        self.assertTrue(any(h['pointer'] == '/[masked]' for h in result['hits']))
        self.assertNotIn(NAME, repr(result['hits']))
        for key in (base64.b64encode(NAME.encode()).decode(), 'Zqxvoria filler Plenwick'):
            key_result = forms.scan(json.dumps({key: 'safe'}).encode(), [NAME])
            self.assertTrue(any(h['pointer'] == '/[masked]' for h in key_result['hits']))
            self.assertNotIn(key, repr(key_result['hits']))
        self.assertTrue(forms.scan(b'safe', [NAME], path=NAME)['hits'])

    def test_parts_and_distance(self):
        self.assertTrue(any(h['kind'] == 'parts' for h in forms.scan(b'Plenwick filler Zqxvoria', [NAME])['hits']))
        self.assertFalse(forms.scan(b'Plenwick' + b' ' * 201 + b'Zqxvoria', [NAME])['hits'])
        self.assertFalse(forms.scan(b'Zqxvoria', ['Zqxvoria Zqxvoria'])['hits'])
        self.assertTrue(forms.scan(b'Zqxvoria filler Zqxvoria', ['Zqxvoria Zqxvoria'])['hits'])
        self.assertEqual(forms.scan(b'safe', ['abc'])['warnings'], [dict(entry=1, kind='short_entry')])

    def test_missing_or_empty_entries(self):
        for entries in (None, [], ['']):
            result = forms.scan(b'ordinary text', entries)
            self.assertTrue(result['refused'])
            self.assertEqual(result['hits'], [])

    def test_refusals_and_limits(self):
        self.assertTrue(forms.scan(b'\x1f\x8bbroken', [NAME])['refused'])
        self.assertFalse(forms.scan(base64.b64encode(b'\x1f\x8bbroken'), [NAME])['refused'])
        for encoding in ('br', 'brotli', 'zstd', 'unknown'):
            result = forms.scan(json.dumps(dict(body='opaque', encoding=encoding)).encode(), [NAME])
            self.assertTrue(result['refused'])
        self.assertTrue(forms.scan(b'{"kept":"AQIDBA=="}', [NAME])['refused'])
        self.assertFalse(forms.scan(b'{"kept":""}', [NAME])['refused'])
        self.assertTrue(forms.scan(b'{"kept":"AQIDBA==","kept":""}', [NAME])['refused'])
        self.assertTrue(forms.scan(b'abcdef', [NAME], max_bytes=5)['refused'])
        self.assertFalse(forms.scan(b'abcdef', [NAME], max_bytes=6)['refused'])
        self.assertTrue(forms.scan(gzip.compress(NAME.encode()), [NAME], max_depth=0)['refused'])
        self.assertTrue(forms.scan(b'YWJj ZGVm', [NAME], max_children=0)['refused'])
        with mock.patch.object(forms, 'json_strings', side_effect=RuntimeError(NAME)):
            result = forms.scan(b'{"x":"ok"}', [NAME])
        self.assertEqual(result['refusals'][0]['exception'], 'RuntimeError')
        self.assertNotIn(NAME, repr(result['refusals']))

    def test_doubtful(self):
        result = forms.scan(base64.b64encode(b'printable content with one bad byte \xff'), [NAME])
        self.assertTrue(result['doubtful'])
        self.assertFalse(forms.scan(base64.b64encode(b'\x01\x02\x03\xff\xfe'), [NAME])['doubtful'])

    def test_both_alphabets(self):
        # Prefix bytes force + and / in the standard alphabet, - and _ in URL form.
        for encode in (base64.b64encode, base64.urlsafe_b64encode):
            self.assertTrue(forms.scan(encode(b'\xfb\xff' + NAME.encode()), [NAME])['hits'])

    def test_gzip_headers_do_not_cause_false_refusals(self):
        for stamp in (0, 1, 17, 255, 65535, 123456789):
            value = base64.b64encode(gzip.compress(NAME.encode(), mtime=stamp)).decode()
            for blob in (value.encode(), json.dumps(dict(body=value, body_encoding='base64')).encode()):
                result = forms.scan(blob, [NAME])
                self.assertTrue(result['hits'])
                self.assertFalse(result['refused'], result['refusals'])

    def test_self_test(self):
        self.assertTrue(forms.self_test())
        with mock.patch.object(forms, 'scan', return_value={'hits': []}):
            with self.assertRaises(AssertionError):
                forms.self_test()
        for fail_greek in (False, True):
            with mock.patch.object(forms, 'scan', side_effect=lambda data, entries: {'hits': [] if (entries == ['Ζξηπ']) == fail_greek else [{}]}):
                with self.assertRaises(AssertionError):
                    forms.self_test()


if __name__ == '__main__':
    unittest.main()
