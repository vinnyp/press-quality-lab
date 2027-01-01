#!/usr/bin/env python3
"""Tests of the independent recording oracle, with literal response assertions."""
import hashlib
import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
ORACLE = runpy.run_path(str(ROOT / 'scripts/make-recordings.py'))


class MakeRecordingsTest(unittest.TestCase):
    def definition(self, name='known-good-list'):
        return json.loads((KIT / 'recordings/definitions' / (name + '.json')).read_text())

    def rows(self, files):
        return [json.loads(line) for name, data in files.items() if name.endswith('.jsonl')
                for line in data.splitlines()]

    def api(self, switches=None):
        config = json.loads((ROOT / 'testdata/fake-api/default.json').read_text())
        config['resources'][0]['switches'].update(switches or {})
        return ORACLE['FixtureAPI'](config, 'http://127.0.0.1:50000')

    def request(self, target='/api/widgets', method='GET', key='pql-synthetic-fixture-key'):
        return dict(method=method, target=target, headers=[['X-API-Key', key]] if key else [])

    def test_prewrite_scan_rejects_unmasked_traffic(self):
        definition = self.definition('known-good-get')
        masker = ORACLE['Masker']
        original = masker.text
        calls = 0

        def broken(self, text):
            nonlocal calls
            calls += 1
            # Leave the first traffic text raw, then allow the final scan
            # to detect the actual supplied value in it.
            if calls == 1:
                return text
            return original(self, text)

        with mock.patch.object(masker, 'text', broken):
            with self.assertRaisesRegex(ValueError, '^unmasked value before write$'):
                ORACLE['generate'](definition)

    def test_recording_spec_version(self):
        for declared, expected in [('1.2', '1.2'), ('1.3', '1.3'), ('1.4', '1.4'), (None, '1.4')]:
            with self.subTest(declared=declared):
                definition = self.definition('known-good-get')
                definition['facts'].pop('spec_version', None)
                if declared is not None:
                    definition['facts']['spec_version'] = declared
                files = ORACLE['generate'](definition)
                self.assertEqual(json.loads(files['facts.json'])['spec_version'], expected)

    def test_reproducible_and_committed(self):
        definitions = sorted(p for p in (KIT / 'recordings/definitions').glob('*.json')
                             if p.name != 'legacy-masking-witnesses.json')
        self.assertEqual([p.stem for p in definitions], ['known-good-get', 'known-good-list', 'known-good-sync-503', 'short-random'])
        for definition in definitions:
            with self.subTest(definition=definition.stem), tempfile.TemporaryDirectory() as tmp:
                directories = [Path(tmp) / 'first', Path(tmp) / 'second']
                for output in directories:
                    subprocess.run([sys.executable, '-I', '-B', str(ROOT / 'scripts/make-recordings.py'),
                                    str(definition), str(output)], check=True)
                def contents(directory):
                    return {str(p.relative_to(directory)): p.read_bytes() for p in directory.rglob('*') if p.is_file()}
                self.assertEqual(contents(directories[0]), contents(directories[1]))
                self.assertEqual(contents(directories[0]), contents(KIT / 'recordings' / definition.stem))

    def test_live_outcomes(self):
        directory = KIT / 'cases/case-182'
        preimages = json.loads((directory / 'preimages.json').read_text())
        checks = json.loads((directory / 'case.json').read_text())['expect']['judge_output']['checks']
        for name, words in [('known-good-list', ['list']), ('known-good-get', ['get'])]:
            with self.subTest(name=name):
                check_ids = [i for i, p in preimages.items() if p['family'] == 'byte_bound'
                             and p['invocation'] and p['invocation']['words'] == words]
                self.assertEqual(len(check_ids), 1)
                check = next(c for c in checks if c['id'] == check_ids[0])
                self.assertEqual(check['result'], 'held_crediting')
                expected = [{'check_id': check_ids[0], 'outcome': 'held', 'reason': None, 'failure_kind': None}]
                definition = self.definition(name)
                self.assertEqual(definition['outcomes'], expected)
                files = ORACLE['generate'](definition)
                self.assertEqual(json.loads(files['outcomes.json']), {'part': 'outcomes', 'outcomes': expected})

    def test_declared_words_equal_credential(self):
        definition = self.definition('known-good-get')
        words = ['pql-synthetic-fixture-key']
        key = {'kind': 'probe', 'family': 'byte_bound', 'probe': None,
               'words': words, 'occurrence': 1}
        definition['invocations'][0]['argv'] = words
        definition['facts']['per_grade'] = [{'invocation': {'words': words}, 'value': 'pql-' + 'a' * 32}]
        request = definition['invocations'][0]['requests'][0]
        request['target'] += '?echo=pql-synthetic-fixture-key'
        request['headers'].append(['Accept-Encoding', 'pql-synthetic-fixture-key'])
        files = ORACLE['generate'](definition)
        self.assertEqual(json.loads(files['facts.json'])['per_grade'],
                         [{'invocation': {'words': ['pql-synthetic-fixture-key']}, 'value': 'pql-' + 'a' * 32}])
        row = self.rows(files)[0]
        self.assertEqual(row['key'], key)
        self.assertEqual(row['request']['headers'], [['X-API-Key', 'pqlmasked00000001'],
                                                   ['Accept-Encoding', 'pqlmasked00000001']])
        self.assertEqual(row['request']['target'], 'widgets/a?echo=pqlmasked00000001')
        self.assertEqual(row['request']['accept_encoding'],
                         {'original': 'pqlmasked00000001', 'forwarded': 'gzip, identity'})
        expected_name = 'exchanges/' + hashlib.sha256(
            b'{"family":"byte_bound","kind":"probe","occurrence":1,"probe":null,"words":["pql-synthetic-fixture-key"]}').hexdigest() + '.jsonl'
        self.assertIn(expected_name, files)

    def test_page_computation(self):
        rows = self.rows(ORACLE['generate'](self.definition()))
        self.assertEqual(len(rows), 3)
        bodies = [json.loads(row['response']['body']) for row in rows]
        self.assertEqual([[r['id'] for r in b['records']] for b in bodies], [['a', 'b'], ['c', 'd'], ['e', 'f']])
        self.assertEqual([b['end'] for b in bodies], [False, False, True])
        self.assertEqual([b.get('cursor') for b in bodies], ['2', '4', None])
        self.assertEqual([b.get('next') for b in bodies], ['/api/widgets?cursor=2', '/api/widgets?cursor=4', None])
        # Renaming a definition never changes its response rules.
        definition = self.definition()
        definition['facts']['grade_id'] = '12' * 16
        self.assertEqual([r['response'] for r in rows],
                         [r['response'] for r in self.rows(ORACLE['generate'](definition))])

    def test_get_and_retry(self):
        rows = self.rows(ORACLE['generate'](self.definition('known-good-get')))
        self.assertEqual(rows[0]['response']['body'], '{"id":"a"}\n')
        rows = self.rows(ORACLE['generate'](self.definition('known-good-sync-503')))
        self.assertEqual([r['response']['status'] for r in rows], [200, 503, 200, 200])
        self.assertEqual([r['class'] for r in rows], ['answered', 'remote-failed', 'answered', 'answered'])
        self.assertEqual(rows[1]['response']['headers'], [['retry-after', '2']])
        self.assertIsNone(rows[1]['response']['body'])
        self.assertEqual([r['id'] for r in json.loads(rows[2]['response']['body'])['records']], ['c', 'd'])

    def test_fault_counters_and_matches(self):
        api = self.api({'fault_when': [
            {'match': {'cursor': '2', 'method': 'GET', 'path_suffix': '/widgets', 'query': {'x': 'y'}}, 'first_n': 1, 'status': 503},
            {'match': {'id': 'a'}, 'first_n': 2, 'status': 429}]})
        for target, expected in [('/api/widgets?cursor=2&x=y&x=y', 200),
                                 ('/api/widgets?cursor=2&x=y', 503),
                                 ('/api/widgets?cursor=2&x=y', 200),
                                 ('/api/widgets/a', 429), ('/api/widgets/a', 429), ('/api/widgets/a', 200)]:
            self.assertEqual(api.answer(self.request(target))[0], expected)

    def test_fault_skip(self):
        for action, status in [({'status': 401}, 401),
                               ({'status': 503, 'retry_after': '3'}, 503),
                               ({'redirect': '/api/widgets/a', 'redirect_status': 308}, 308)]:
            api = self.api({'fault_when': [dict(match={'path_suffix': '/widgets'}, skip=2, first_n=2, **action)]})
            self.assertEqual(api.answer(self.request(key=''))[0], 401)
            self.assertEqual(api.answer(self.request('/api/widgets/a'))[0], 200)
            responses = [api.answer(self.request()) for _ in range(5)]
            self.assertEqual([r[0] for r in responses], [200, 200, status, status, 200])
            if status == 503:
                self.assertEqual(responses[2][1], [['Retry-After', '3']])
            if status == 308:
                self.assertEqual(responses[2][1], [['Location', '/api/widgets/a']])
        api = self.api({'fault_when': [dict(match={}, skip=1, first_n=1, status=503),
                                       dict(match={}, skip=1, first_n=1, status=401)]})
        self.assertEqual([api.answer(self.request())[0] for _ in range(4)], [200, 503, 401, 200])
        for skip in (-1, True, 1.5):
            with self.assertRaisesRegex(ValueError, 'invalid fault skip'):
                self.api({'fault_when': [dict(match={}, skip=skip, status=401)]})

    def test_short_random_recording(self):
        definition = self.definition('short-random')
        self.assertEqual(definition['fixture'], 'short-random.json')
        self.assertEqual(definition['credentials'][0]['value'], 'pql-synthetic-zz')
        row = self.rows(ORACLE['generate'](definition))[0]
        self.assertEqual(row['credentials'], [{'env': 'LIVE_SUBJECT_API_KEY', 'state': 'supplied'}])
        self.assertEqual(row['response']['status'], 200)
        self.assertEqual(row['request']['headers'], [['X-API-Key', 'pqlmasked00000001']])

    def test_identity_and_authentication(self):
        api = self.api({'status': 503})
        identity = '/.well-known/pql-fake-api-identity'
        self.assertEqual(api.answer(self.request(identity, key='')), (200, [], b'pql-fake-api-identity-1'))
        self.assertEqual(api.answer(self.request(identity))[0], 404)
        self.assertEqual(api.answer(self.request(identity, method='POST', key=''))[0], 404)
        self.assertEqual(api.answer(self.request(key='pql-synthetic-wrong'))[0], 401)
        self.assertEqual(api.answer(self.request())[0], 503)

    def test_past_end_strict_ids_and_absolute_links(self):
        api = self.api({'past_end_status': 410, 'strict_ids': True, 'absolute_links': True})
        self.assertEqual(api.answer(self.request('/api/widgets?cursor=6'))[0], 410)
        self.assertEqual(api.answer(self.request('/api/widgets?cursor=9'))[0], 410)
        self.assertEqual(api.answer(self.request('/api/widgets/absent'))[0], 404)
        body = json.loads(api.answer(self.request())[2])
        self.assertEqual(body['next'], 'http://127.0.0.1:50000/api/widgets?cursor=2')
        self.assertEqual(body['records'][0]['self'], 'http://127.0.0.1:50000/api/widgets/a')
        item = json.loads(api.answer(self.request('/api/widgets/a'))[2])
        self.assertEqual(item['name'], 'Amber')
        self.assertEqual(item['self'], 'http://127.0.0.1:50000/api/widgets/a')
        api = self.api()
        self.assertEqual(api.answer(self.request('/api/widgets?cursor=7'))[0], 400)
        self.assertEqual(json.loads(api.answer(self.request('/api/widgets?cursor=6'))[2]), {'records': [], 'end': True})

    def test_masks_and_runtime_tokens(self):
        definition = self.definition('known-good-get')
        definition['switches'] = {'widgets': {'issued_credential': {'shape': 'github', 'seed': 'oracle-test'},
                                            'response_headers': {'X-Issued': {'issued': {'shape': 'gitlab', 'seed': 'header-test'}}}}}
        definition['response_credentials'] = ['/credential', {'header': 'X-Issued'}]
        row = self.rows(ORACLE['generate'](definition))[0]
        self.assertEqual(row['request']['headers'], [['X-API-Key', 'pqlmasked00000001']])
        self.assertRegex(json.loads(row['response']['body'])['credential'], r'^pqlmasked[0-9a-f]{8}$')
        self.assertRegex(dict(row['response']['headers'])['x-issued'], r'^pqlmasked[0-9a-f]{8}$')
        self.assertEqual(ORACLE['token']({'shape': 'github', 'seed': 'oracle-test'}),
                         'gh' + 'p_' + hashlib.sha256(b'oracle-test').hexdigest()[:36])
        masker = ORACLE['Masker']([{'value': 'pql-synthetic-fixture-key'}])
        value = 'pql-synthetic-fixture-key'
        import base64
        for encoded in (value, value.encode().hex(), base64.b64encode(value.encode()).decode(),
                        ''.join('%' + format(b, '02x') for b in value.encode()),
                        ''.join('\\u' + format(ord(c), '04x') for c in value),
                        ' '.join(value), value[:4] + '\x1b[31m' + value[4:]):
            self.assertEqual(masker.text(encoded), 'pqlmasked00000001')

    def test_other_documented_switches(self):
        api = self.api({'limit_param': 'limit', 'pad_bytes': 5, 'call_ids': True,
                        'changing': True, 'grow': {'after': 1, 'records': [{'id': 'z'}]}})
        first = json.loads(api.answer(self.request('/api/widgets?limit=1'))[2])
        self.assertEqual([r['id'] for r in first['records']], ['a'])
        self.assertEqual(first['records'][0]['pad'], 'xxxxx')
        self.assertEqual((first['call_id'], first['revision'], first['cursor']), ('1', 1, '1'))
        second = json.loads(api.answer(self.request('/api/widgets?cursor=6'))[2])
        self.assertEqual([r['id'] for r in second['records']], ['z'])
        self.assertTrue(second['end'])
        api = self.api({'repeat_create': True, 'per_grade_param': 'grade'})
        self.assertEqual([api.answer(self.request(t, method='POST'))[0] for t in
                          ('/api/widgets?grade=one', '/api/widgets?grade=one', '/api/widgets?grade=two')],
                         [201, 409, 201])
        api = self.api({'redirect': '{SELF}/api/widgets', 'redirect_status': 307})
        self.assertEqual(api.answer(self.request()), (307, [['Location', 'http://127.0.0.1:50000/api/widgets']], b''))
        self.assertEqual(self.api({'reset': True}).answer(self.request()), (None, [], b''))
        for encoding in ('gzip', 'deflate'):
            api = self.api({'raw_body': 'AP9ub3QtanNvbg==', 'content_encoding': encoding})
            status, headers, data = api.answer(self.request())
            self.assertEqual((status, data), (200, b'\0\xffnot-json'))
            self.assertIn(['Content-Encoding', encoding], headers)
        api = self.api({'raw_body': 'CwWAeyJvayI6dHJ1ZX0D', 'content_encoding': 'br'})
        self.assertEqual(api.answer(self.request())[2], b'{"ok":true}')

    def test_pointer_masks_and_credential_locations(self):
        data = b'{"records":[{"key":"first"},{"key":"second"}],"a/b":{"~x":"third"}}'
        self.assertEqual(ORACLE['pointer_values'](data, '/records/*/key'), ['first', 'second'])
        self.assertEqual(ORACLE['pointer_values'](data, '/a~1b/~0x'), ['third'])
        self.assertEqual(ORACLE['pointer_values'](data, '/absent'), [])
        self.assertEqual(ORACLE['pointer_values'](b'', '/credential'), [])
        definition = self.definition('known-good-get')
        definition['switches'] = {'widgets': {'token': {'shape': 'pem', 'seed': 'multiline'}}}
        row = self.rows(ORACLE['generate'](definition))[0]
        self.assertRegex(json.loads(row['response']['body'])['credential'], r'^pqlmasked[0-9a-f]{8}$')
        masker = ORACLE['Masker']([{'value': 'pql-synthetic-fixture-key'}])
        witness = 'gh' + 'p_' + 'a' * 36
        self.assertEqual(masker.text('token=' + witness), 'token=pqlmasked00000002')
        masker = ORACLE['Masker']([{'value': 'pql-synthetic-fixture-key'}])
        headers = masker.headers([['Set-Cookie', 'session=issued; HttpOnly'], ['X-Unknown', 'discard']], response=True)
        self.assertEqual(headers, [['set-cookie', 'session=pqlmasked00000002; HttpOnly'], ['x-unknown', 'pqlheader']])
        for fixture in ('scheme.json', 'cookie.json'):
            config = json.loads((ROOT / 'testdata/fake-api' / fixture).read_text())
            # The fixture alone specifies its credential name and value.
            credential = config['credential']
            if 'header' in credential:
                headers = [[credential['header'], credential.get('scheme', '') + ' ' + credential['key']]]
            else:
                headers = [['Cookie', credential['cookie'] + '=' + credential['key']]]
            api = ORACLE['FixtureAPI'](config, 'http://127.0.0.1:50000')
            self.assertEqual(api.answer(dict(method='GET', target='/api/widgets', headers=headers))[0], 200)

    def test_complete_digest_includes_directory_entry(self):
        files = {'exchanges/a.jsonl': b'one', 'facts.json': b'two'}
        expected_preimage = ('[["exchanges","directory",null],'
            '["exchanges/a.jsonl","file","' + hashlib.sha256(b'one').hexdigest() + '"],'
            '["facts.json","file","' + hashlib.sha256(b'two').hexdigest() + '"]]').encode()
        self.assertEqual(ORACLE['content_digest'](files), hashlib.sha256(expected_preimage).hexdigest())

    def test_definition_validation_and_exclusive_output(self):
        for mutation in ('origin', 'credential', 'fixture'):
            definition = self.definition()
            if mutation == 'origin':
                definition['origin'] = 'http://example.invalid:50000'
            elif mutation == 'credential':
                definition['credentials'][0]['value'] = 'not-synthetic'
            else:
                definition['fixture'] = '../outside.json'
            with self.subTest(mutation=mutation), self.assertRaises(ValueError):
                ORACLE['generate'](definition)
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / 'set'
            ORACLE['write_set']({'outcomes.json': b'{}'}, output)
            with self.assertRaises(FileExistsError):
                ORACLE['write_set']({'outcomes.json': b'changed'}, output)
            self.assertEqual((output / 'outcomes.json').read_bytes(), b'{}')


if __name__ == '__main__':
    unittest.main()
