#!/usr/bin/env python3
"""QT5/QT6 controls for the current schemas and recording publication check."""
import base64
import copy
import hashlib
import importlib.util
import shutil
import json
import os
from pathlib import Path
import runpy
import re
import tempfile
import unittest

from jsonschema import Draft202012Validator
from referencing import Registry, Resource

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance'
CHECK = runpy.run_path(str(ROOT / 'scripts/check-recordings.py'))
SCRATCH = os.environ.get('PQL_SCHEMA_SCRATCH')


def validator(name):
    resources = [(p.name, Resource.from_contents(json.loads(p.read_text())))
                 for p in (KIT / 'schema').glob('*.json')]
    return Draft202012Validator(json.loads((KIT / 'schema' / name).read_text()),
                                registry=Registry().with_resources(resources))


def recording():
    stream = {'bytes': 0, 'sha256': hashlib.sha256(b'').hexdigest(),
              'cut': False, 'head': '', 'kept': ''}
    return {'behaviour_version': '2.0', 'form': 'synthetic', 'form_sha256': '0' * 64,
            'system': 'linux', 'invocations': [{
                'key': {'words': ['show'], 'offline_args': [], 'env': [], 'runbook': None,
                        'step': None, 'computation': None, 'home': 'seed'},
                'run': {'end': {'kind': 'exit', 'code': 0}, 'stdout': copy.deepcopy(stream),
                        'stderr': copy.deepcopy(stream), 'home_changes': [], 'planted': None,
                        'leak_scan': {'bound_reached': False, 'leaks': []}, 'printed_value': None}}]}


class CurrentSchemasTest(unittest.TestCase):
    def assert_valid(self, v, document):
        self.assertEqual(list(v.iter_errors(document)), [])

    def test_current_cases_cite_defined_rules(self):
        # QT6: rules, expect.rule and covers cite definitions, never retired clauses.
        defined = {m for path in KIT.glob('*.md')
                   for m in re.findall(r'\*\*(Q[A-Z][0-9]+)\.', path.read_text())}
        self.assertTrue(defined)
        paths = list((KIT / 'cases').glob('*/case.json'))
        self.assertTrue(paths)
        failures = []
        for path in paths:
            case = json.loads(path.read_text())
            citations = set(case['rules'])
            if case.get('expect', {}).get('rule'):
                citations.add(case['expect']['rule'])
            for tag in case['covers']:
                citations.update(re.findall(r'Q[A-Z][0-9]+', tag))
            if not case['rules'] or citations - defined:
                failures.append((case['id'], sorted(citations - defined)))
        self.assertEqual(failures, [])

    def test_recording_shape(self):
        # QT5: literal required members, each omitted alone from a passing run.
        v = validator('behaviour.schema.json')
        d = recording()
        self.assert_valid(v, d)
        paths = [(), ('invocations', 0), ('invocations', 0, 'key'),
                 ('invocations', 0, 'run'), ('invocations', 0, 'run', 'end'),
                 ('invocations', 0, 'run', 'stdout'), ('invocations', 0, 'run', 'stderr'),
                 ('invocations', 0, 'run', 'leak_scan')]
        for path in paths:
            obj = d
            for part in path:
                obj = obj[part]
            for member in obj:
                with self.subTest(path=path, missing=member):
                    changed = copy.deepcopy(d)
                    target = changed
                    for part in path:
                        target = target[part]
                    del target[member]
                    self.assertFalse(v.is_valid(changed))
        for path, names in [((), ['violating', 'subject_profile_sha256', 'computation_profile_sha256',
                                  'launcher_sha256', 'commit', 'variants']),
                            (('invocations', 0), ['unconfined', 'confined']),
                            (('invocations', 0, 'run'), ['markers', 'decoys', 'killed'])]:
            for name in names:
                changed = copy.deepcopy(d)
                target = changed
                for part in path:
                    target = target[part]
                target[name] = None
                self.assertFalse(v.is_valid(changed), name)
        # Each newly named nested observation also has a positive control.
        for field, value in [
                ('planted', {'atime_moved': True, 'same_file': True}),
                ('home_changes', [{'path': 'cache', 'kind': 'file', 'change': 'created', 'sha256': '1' * 64}]),
                ('leak_scan', {'bound_reached': False, 'leaks': [{'place': 'stdout', 'encoding': 'plain'}]}),
                ('printed_value', {'value': None}),
                ('end', {'kind': 'signal', 'signal': 'SIGKILL', 'by': 'budget'})]:
            positive = copy.deepcopy(d)
            positive['invocations'][0]['run'][field] = value
            self.assert_valid(v, positive)
            target_path = ('invocations', 0, 'run', field)
            if field == 'home_changes':
                target_path += (0,)
                value = value[0]
            for member in value:
                changed = copy.deepcopy(positive)
                target = changed
                for part in target_path:
                    target = target[part]
                del target[member]
                self.assertFalse(v.is_valid(changed), (field, member))
            if field == 'leak_scan':
                for member in ['place', 'encoding']:
                    changed = copy.deepcopy(positive)
                    del changed['invocations'][0]['run']['leak_scan']['leaks'][0][member]
                    self.assertFalse(v.is_valid(changed), member)
        for path, member in [(('invocations', 0, 'run', 'planted'), 'control_end'),
                             (('invocations', 0, 'run', 'home_changes'), 'control_detected')]:
            changed = copy.deepcopy(d)
            if member == 'control_end':
                changed['invocations'][0]['run']['planted'] = {
                    'atime_moved': False, 'same_file': True, 'control_end': None}
            else:
                changed['invocations'][0]['run']['home_changes'] = {'changes': [], 'control_detected': True}
            self.assertFalse(v.is_valid(changed), member)
        changed = copy.deepcopy(d)
        changed['system'] = 'macos'
        self.assert_valid(v, changed)
        changed['system'] = 'windows'
        self.assertFalse(v.is_valid(changed))
        for version in ['1.0', '1.1', '1.2', '3.0']:
            changed = copy.deepcopy(d)
            changed['behaviour_version'] = version
            self.assertFalse(v.is_valid(changed))
        for end in [{'kind': 'could_not_start'}, {'kind': 'signal', 'signal': 'SIGTERM', 'by': None},
                    {'kind': 'signal', 'signal': 'SIGKILL', 'by': 'budget'},
                    {'kind': 'signal', 'signal': 'SIGKILL', 'by': 'other'}]:
            changed = copy.deepcopy(d)
            changed['invocations'][0]['run']['end'] = end
            self.assert_valid(v, changed)
        for by in ['confinement', 'memory', 'code_signing', 'before_marker', None]:
            changed = copy.deepcopy(d)
            changed['invocations'][0]['run']['end'] = {'kind': 'signal', 'signal': 'SIGKILL', 'by': by}
            self.assertFalse(v.is_valid(changed))
        changed = copy.deepcopy(d)
        changed['invocations'][0]['run']['stdout']['cut'] = True
        self.assert_valid(v, changed)
        changed['invocations'][0]['run']['stdout']['kept'] = None
        self.assertFalse(v.is_valid(changed))
        # Computation, stdin, refusal and planted calls remain usable as case keys.
        for key in [dict(d['invocations'][0]['key'], stdin='1' * 64),
                    dict(d['invocations'][0]['key'], home='runbook', runbook='r', step='s'),
                    dict(d['invocations'][0]['key'], home='scratch', runbook='r', step='s',
                         computation=['/bin/cat'], words=None),
                    dict(d['invocations'][0]['key'], refusal={'command': ['remove'], 'role': 'unconfirmed', 'env': {}})]:
            changed = copy.deepcopy(d)
            changed['invocations'][0]['key'] = key
            self.assert_valid(v, changed)

    def test_current_cases(self):
        v = validator('case.schema.json')
        cases = [json.loads(p.read_text()) for p in sorted((KIT / 'cases').glob('*/case.json'))]
        self.assertEqual(len(cases), 986)
        steering = ROOT / 'docs/specs/steering'
        resources = [(p.name, Resource.from_contents(json.loads(p.read_text())))
                     for p in (steering / 'schema').glob('*.json')]
        sv = Draft202012Validator(json.loads((steering / 'schema/case.schema.json').read_text()),
                                  registry=Registry().with_resources(resources))
        for p in sorted((steering / 'cases').glob('*/case.json')):
            self.assert_valid(sv, json.loads(p.read_text()))
        self.assertEqual({c['input']['mode'] for c in cases}, {'offline', 'live', 'replay'})
        for c in cases:
            self.assert_valid(v, c)

    def test_case_shape(self):
        # QT6: all current cases, plus offline and derivation-only examples.
        v = validator('case.schema.json')
        cases = [json.loads(p.read_text()) for p in sorted((KIT / 'cases').glob('*/case.json'))]
        self.assertEqual(len(cases), 986)
        offline = copy.deepcopy(next(c for c in cases if c['kind'] == 'judge-checked' and 'judge_exit_code' not in c['expect']))
        offline['input'].update(mode='offline', live=None, form='synthetic')
        offline['invocations'] = []
        offline['live_expect'] = None
        offline['expect'] = {k: offline['expect'][k] for k in ('exit_code', 'judge_output', 'report')}
        offline['expect'].update(statements=[], left_out=None, unstated=[], unstated_calls=[],
                                 calls=[recording()['invocations'][0]['key']])
        self.assert_valid(v, offline)
        examples = [offline, next(c for c in cases if c['input']['mode'] == 'live'),
                    next(c for c in cases if c['input']['mode'] == 'replay'),
                    next(c for c in cases if c['kind'] == 'derivation-only')]
        for c in examples:
            self.assert_valid(v, c)
            for member in ['id', 'rules', 'kind', 'expect', 'twin', 'input',
                           'named_check', 'invocations', 'covers', 'live_expect']:
                changed = copy.deepcopy(c)
                del changed[member]
                self.assertFalse(v.is_valid(changed), member)
            for member in ('verifier', 'host'):
                changed = copy.deepcopy(c)
                changed['input'][member] = None
                self.assertFalse(v.is_valid(changed), member)
        for member in offline['input']:
            changed = copy.deepcopy(offline)
            del changed['input'][member]
            self.assertFalse(v.is_valid(changed), member)
        for member in offline['expect']:
            changed = copy.deepcopy(offline)
            del changed['expect'][member]
            self.assertFalse(v.is_valid(changed), member)
        for member in ['host', 'machine_facts', 'standing', 'baseline_standing', 'judge_exit_code']:
            changed = copy.deepcopy(offline)
            changed['expect'][member] = None
            self.assertFalse(v.is_valid(changed), member)
        duplicate = copy.deepcopy(offline)
        duplicate['expect']['calls'] *= 2
        self.assertFalse(v.is_valid(duplicate))
        offline['input']['approve'] = False
        self.assert_valid(v, offline)
        offline['input']['approve'] = True
        self.assertFalse(v.is_valid(offline))
        changed = copy.deepcopy(examples[1])
        changed['input']['approve'] = False
        self.assertFalse(v.is_valid(changed))

    def test_source_manifest(self):
        # QT5: only selected source files, ordered by relative UTF-8 path.
        with tempfile.TemporaryDirectory(dir=SCRATCH) as tmp:
            root = Path(tmp)
            (root / 'go.mod').write_text('module synthetic.invalid/fixture\n\ngo 1.27.4\n')
            files = {'main.go': b'package main\nfunc main() {}\n',
                     'chosen.go': b'//go:build form_synthetic\n\npackage main\n',
                     'ignored.go': b'//go:build form_other\n\npackage main\n'}
            for name, data in files.items():
                (root / name).write_bytes(data)
            manifest = [[name, 'file', hashlib.sha256(files[name]).hexdigest()]
                        for name in ['chosen.go', 'main.go']]
            expected = hashlib.sha256(json.dumps(manifest, ensure_ascii=False,
                                                separators=(',', ':')).encode()).hexdigest()
            self.assertEqual(CHECK['form_digest']('synthetic', root), expected)
            (root / 'ignored.go').write_bytes(files['ignored.go'] + b'// unused\n')
            self.assertEqual(CHECK['form_digest']('synthetic', root), expected)
            (root / 'chosen.go').write_bytes(files['chosen.go'] + b'// changed\n')
            self.assertNotEqual(CHECK['form_digest']('synthetic', root), expected)

    def test_publication(self):
        # QT5: digest, repeated keys, encoded home paths and unmasked canaries.
        with tempfile.TemporaryDirectory(dir=SCRATCH) as tmp:
            root = Path(tmp)
            source = root / 'source.txt'
            source.write_bytes(b'synthetic source\n')
            self.assertEqual(CHECK['check_offline'](source, source),
                             (0, ['recordings path is not a directory']))
            folder = root / 'recordings'
            self.assertEqual(CHECK['check_offline'](folder, source), (0, ['nothing was evaluated: no offline recordings']))
            folder.mkdir()
            d = recording()
            d['form_sha256'] = hashlib.sha256(source.read_bytes()).hexdigest()
            path = folder / 'synthetic.json'
            def check(document):
                path.write_text(json.dumps(document))
                return CHECK['check_offline'](folder, source)
            self.assertEqual(check(d), (1, []))
            changed = copy.deepcopy(d)
            changed['form_sha256'] = '0' * 64
            self.assertEqual(check(changed), (1, ['synthetic.json: form source digest differs']))
            changed = copy.deepcopy(d)
            changed['invocations'].append(copy.deepcopy(changed['invocations'][0]))
            self.assertEqual(check(changed), (1, ['synthetic.json: repeated invocation key']))
            for raw in [('/' + 'home/synthetic/private').encode(), ('pqlcanary' + '1' * 32).encode()]:
                for text in [raw, base64.b64encode(raw), raw.hex().encode()]:
                    changed = copy.deepcopy(d)
                    changed['invocations'][0]['run']['stdout'] = {
                        'bytes': len(text), 'sha256': hashlib.sha256(text).hexdigest(),
                        'cut': False, 'head': text.decode(), 'kept': base64.b64encode(text).decode()}
                    self.assertEqual(check(changed), (1, ['synthetic.json: invalid key or private encoded text']))


class DraftAuditTests(unittest.TestCase):
    def setUp(self):
        self.scratch = tempfile.TemporaryDirectory(prefix='pql-draft-audit-')
        self.addCleanup(self.scratch.cleanup)
        self.root = Path(self.scratch.name)
        shutil.copytree(KIT / 'schema', self.root / 'schema')
        for path in KIT.glob('*.md'):
            shutil.copyfile(path, self.root / path.name)
        (self.root / 'examples').mkdir()
        spec = importlib.util.spec_from_file_location('draft_audit_common', KIT / 'common.py')
        self.common = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.common)

    def test_case_modes_select_from_the_shared_folder(self):
        cases = self.root / 'cases'
        cases.mkdir()
        # Both are derivation-only, so this selection control starts no judge or subject.
        for name in ('case-101', 'case-482'):
            shutil.copytree(KIT / 'cases' / name, cases / name)
        for mode in ('offline', 'live-replay', None):
            with self.subTest(mode=mode):
                self.assertEqual(self.common.collection_cases(KIT, cases, 'unused', 1, mode), 0)

    def test_current_schema_audit_reaches_examples(self):
        # Audit succeeds before the deliberately absent examples stop the full runner.
        with self.assertRaisesRegex(self.common.Error, '^no examples$'):
            self.common.draft(self.root)

    def test_stale_exemption_is_rejected(self):
        path = self.root / 'schema/behaviour.schema.json'
        schema = json.loads(path.read_text())
        del schema['$defs']['run']['properties']['home_changes']['items']['then']
        path.write_text(json.dumps(schema))
        with self.assertRaisesRegex(self.common.Error, 'allowlist path no longer resolves:.*home_changes/items/then'):
            self.common.draft(self.root)

    def test_unlisted_open_object_is_rejected(self):
        path = self.root / 'schema/behaviour.schema.json'
        schema = json.loads(path.read_text())
        del schema['$defs']['run']['additionalProperties']
        path.write_text(json.dumps(schema))
        with self.assertRaisesRegex(self.common.Error, r'open object: schema/behaviour.schema.json /\$defs/run$'):
            self.common.draft(self.root)


if __name__ == '__main__':
    unittest.main()
