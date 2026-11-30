#!/usr/bin/env python3
"""Run the specification's promotion trees and independent strictness controls."""
import ast
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import unittest

import jsonschema

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance-collection-1.1'
FIXTURES = KIT / 'promotions'
SCRIPT = ROOT / 'scripts/check-promotion.py'
IDENTITY = ['-c', 'user.name=Synthetic', '-c', 'user.email=synthetic@users.noreply.github.com']
ENV = dict(os.environ, GIT_AUTHOR_NAME='Synthetic', GIT_COMMITTER_NAME='Synthetic',
           GIT_AUTHOR_EMAIL='synthetic@users.noreply.github.com',
           GIT_COMMITTER_EMAIL='synthetic@users.noreply.github.com',
           GIT_AUTHOR_DATE='2026-11-30T00:00:00Z', GIT_COMMITTER_DATE='2026-11-30T00:00:00Z',
           GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull)


def scratch():
    path = subprocess.check_output(['bash', '-c', 'set -eu; p=$(mktemp -d "${TMPDIR:-/tmp}/pql-promotion.XXXXXX"); test -n "$p"; printf "%s" "$p"'], text=True)
    if not path or not Path(path).is_absolute():
        raise RuntimeError('invalid scratch path')
    return Path(path)


OBJECTS = {}


def git(repo, *args, data=None):
    cacheable = args[0] in ("hash-object", "mktree")
    key = (str(repo), args, data)
    if cacheable and key in OBJECTS:
        return OBJECTS[key]
    result = subprocess.check_output(['git', '-C', str(repo), *IDENTITY, *args], input=data, env=ENV, stderr=subprocess.PIPE).decode().strip()
    if cacheable:
        OBJECTS[key] = result
    return result


def make_tree(repo, files):
    nodes = {}
    for path, (mode, raw) in sorted(files.items()):
        parts = path.split('/')
        node = nodes
        for part in parts[:-1]:
            node = node.setdefault(part, {})
        node[parts[-1]] = (mode, git(repo, 'hash-object', '-w', '--stdin', data=raw))
    def write(node):
        records = []
        for name, value in sorted(node.items()):
            if isinstance(value, dict):
                mode, kind, oid = '040000', 'tree', write(value)
            else:
                mode, oid = value
                kind = 'blob'
            records.append(f'{mode} {kind} {oid}\t{name}\0'.encode('utf-8', 'surrogateescape'))
        return git(repo, 'mktree', '-z', data=b''.join(records))
    return write(nodes)


def files_in(tree):
    result = {}
    for p in tree.rglob('*'):
        if p.is_symlink():
            result[p.relative_to(tree).as_posix()] = ('120000', os.readlink(p).encode())
        elif p.is_file():
            result[p.relative_to(tree).as_posix()] = ('100755' if p.stat().st_mode & 0o111 else '100644', p.read_bytes())
    return result


def build(repo, fixture, transform=None):
    description = json.loads((fixture / 'fixture.json').read_text())
    schema = json.loads((KIT / 'schema/promotion-fixture.schema.json').read_text())
    jsonschema.Draft202012Validator(schema).validate(description)
    git(repo, 'init', '--quiet')
    commits = {}
    head_files = None
    commit_files = {}
    for commit in description['commits']:
        local = fixture / commit['tree']
        tree_dir = local if local.is_dir() else FIXTURES / 'trees' / commit['tree']
        if not tree_dir.is_dir():
            raise ValueError('missing fixture tree: ' + commit['tree'])
        files = dict(commit_files[commit['parent']]) if commit['parent'] else {}
        for path, value in files_in(tree_dir).items():
            if value[1] == b'@@DELETE@@':
                files.pop(path, None)
            else:
                files[path] = value
        if transform:
            transform(commit['name'], files)
        if description['tested'] in commits:
            tested = commits[description['tested']].encode()
            files = {p: (m, b.replace(b'@@TESTED_COMMIT@@', tested)) for p, (m, b) in files.items()}
            candidates = [b for p, (_, b) in files.items() if p.startswith('named/logs/') and '@@EVIDENCE@@' in p]
            evidence = hashlib.sha256(candidates[0]).hexdigest().encode() if candidates else b''
            files = {p.replace('@@EVIDENCE@@', evidence.decode()): (m, b.replace(b'@@EVIDENCE@@', evidence)) for p, (m, b) in files.items()}
        commit_files[commit['name']] = files
        tree = make_tree(repo, files)
        parent = ['-p', commits[commit['parent']]] if commit['parent'] else []
        commits[commit['name']] = git(repo, 'commit-tree', tree, *parent, data=(commit['name'] + '\n').encode())
        if commit['name'] == description['head']:
            head_files = files
    return description, commits, head_files


def run(repo, description, commits, script=SCRIPT):
    return subprocess.run([sys.executable, '-I', '-B', str(script), '--base', commits[description['base']], '--head', commits[description['head']]], cwd=repo, capture_output=True, text=True)


class PromotionTests(unittest.TestCase):
    def repo(self):
        repo = scratch()
        self.addCleanup(shutil.rmtree, repo)
        return repo

    def runner_fixture(self):
        fixture = self.repo()
        description = {
            'commits': [
                {'name': 'tested', 'tree': 'root', 'parent': None},
                {'name': 'head', 'tree': 'overlay', 'parent': 'tested'}],
            'base': 'tested', 'tested': 'tested', 'head': 'head',
            'expect': {'result': 'accepted', 'refusal': None}}
        (fixture / 'fixture.json').write_text(json.dumps(description))
        (fixture / 'root').mkdir()
        (fixture / 'root' / 'kept').write_bytes(b'original')
        (fixture / 'root' / 'removed').write_bytes(b'old')
        (fixture / 'overlay').mkdir()
        return fixture

    def test_overlay_replaces_file(self):
        fixture = self.runner_fixture()
        (fixture / 'overlay' / 'kept').write_bytes(b'replacement')
        desc, commits, files = build(self.repo(), fixture)
        self.assertEqual(files, {'kept': ('100644', b'replacement'),
                                 'removed': ('100644', b'old')})

    def test_overlay_deletes_file(self):
        fixture = self.runner_fixture()
        (fixture / 'overlay' / 'removed').write_bytes(b'@@DELETE@@')
        repo = self.repo()
        desc, commits, files = build(repo, fixture)
        self.assertEqual(files, {'kept': ('100644', b'original')})
        self.assertEqual(git(repo, 'ls-tree', '--name-only', commits[desc['head']]), 'kept')

    def test_local_tree_precedes_shared(self):
        fixture = self.runner_fixture()
        description = json.loads((fixture / 'fixture.json').read_text())
        description['commits'][0]['tree'] = 'base'
        (fixture / 'fixture.json').write_text(json.dumps(description))
        (fixture / 'root').rename(fixture / 'base')
        _, _, files = build(self.repo(), fixture)
        self.assertEqual(files, {'kept': ('100644', b'original'),
                                 'removed': ('100644', b'old')})

    def test_shared_tree_fallback(self):
        fixture = self.runner_fixture()
        description = json.loads((fixture / 'fixture.json').read_text())
        description['commits'][0]['tree'] = 'base'
        (fixture / 'fixture.json').write_text(json.dumps(description))
        _, _, files = build(self.repo(), fixture)
        self.assertEqual(files['named/list.jsonl'], ('100644', b'{"format_version":"1"}\n'))
        self.assertNotIn('kept', files)

    def test_missing_tree_fails(self):
        fixture = self.runner_fixture()
        description = json.loads((fixture / 'fixture.json').read_text())
        description['commits'][1]['tree'] = 'nonexistent-tree'
        (fixture / 'fixture.json').write_text(json.dumps(description))
        with self.assertRaisesRegex(ValueError, '^missing fixture tree: nonexistent-tree$'):
            build(self.repo(), fixture)

    def test_fixtures(self):
        accepted = self.repo()
        lists = []
        for fixture in sorted(p.parent for p in FIXTURES.glob('*/fixture.json')):
            with self.subTest(fixture=fixture.name):
                repo = self.repo()
                desc, commits, files = build(repo, fixture)
                result = run(repo, desc, commits)
                refusal = desc['expect']['refusal']
                # Shared implied refusals have explicit whole-list literals below.
                expected = SHARED.get(fixture.name, [refusal] if refusal else [])
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr),
                                 (1 if refusal else 0, expected, ''))
                if not refusal:
                    target = accepted / (fixture.name + '.jsonl')
                    target.write_bytes(files['named/list.jsonl'][1])
                    lists.append(str(target))
        env = dict(os.environ, PQL_PROMOTION_LISTS=os.pathsep.join(lists), GOPROXY='off', GOTOOLCHAIN='local')
        checked = subprocess.run(['go', 'test', './internal/standing', '-run', '^TestPromotionValidatorAcceptedLists$', '-count=1'], cwd=ROOT, env=env, capture_output=True, text=True)
        self.assertEqual(checked.returncode, 0, checked.stdout + checked.stderr)
        # Prove that the Go cross-check actually reads and refuses its input.
        bad = accepted / 'invalid.jsonl'
        bad.write_bytes(b'not json\n')
        env['PQL_PROMOTION_LISTS'] = str(bad)
        rejected = subprocess.run(['go', 'test', './internal/standing', '-run', '^TestPromotionValidatorAcceptedLists$', '-count=1'], cwd=ROOT, env=env, capture_output=True, text=True)
        self.assertEqual(rejected.returncode, 1, rejected.stdout + rejected.stderr)
        self.assertIn('QR6: header', rejected.stdout)


    def test_untouched_non_utf8_path(self):
        def change(commit, files):
            if commit == 'head':
                files['unrelated-\udcff.txt'] = ('100644', b'Synthetic change\n')
        repo = self.repo()
        desc, commits, _ = build(repo, FIXTURES / 'untouched', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

    def test_tag_order_fail_closed(self):
        # The text does not say how a different ordering or duplicate spelling
        # of a manifest tag set is compared. Require its exact listed form.
        original_digest = hashlib.sha256((FIXTURES / 'trees/base/docs/specs/conformance-collection-1.1/suite/manifest.json').read_bytes()).hexdigest().encode()
        for tags, expected in [(['necessity_test', 'macos_evidence'], []),
                               (['macos_evidence', 'necessity_test'], ['QR14:provenance']),
                               (['necessity_test', 'macos_evidence', 'macos_evidence'], ['QR14:provenance'])]:
            def change(commit, files):
                path = 'docs/specs/conformance-collection-1.1/suite/manifest.json'
                old_digest = hashlib.sha256(files[path][1]).hexdigest().encode()
                manifest = json.loads(files[path][1])
                manifest['roles'][1]['tag_sets'] = [['necessity_test', 'macos_evidence']]
                raw = (json.dumps(manifest, separators=(',', ':')) + '\n').encode()
                files[path] = ('100644', raw)
                new_digest = hashlib.sha256(raw).hexdigest().encode()
                for name, (mode, contents) in list(files.items()):
                    files[name] = (mode, contents.replace(old_digest, new_digest).replace(original_digest, new_digest))
                if commit == 'head':
                    path = 'named/logs/@@EVIDENCE@@.json'
                    log = json.loads(files[path][1])
                    log['binaries'][1]['tags'] = tags
                    files[path] = ('100644', (json.dumps(log, separators=(',', ':')) + '\n').encode())
            with self.subTest(tags=tags):
                repo = self.repo()
                desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
                result = run(repo, desc, commits)
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr),
                                 (1 if expected else 0, expected, ''))

    def test_schema_examples(self):
        spec = importlib.util.spec_from_file_location('promotion_validator', SCRIPT)
        validator = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(validator)
        for schema, value, expected in [
                ({'type': ['string', 'null']}, None, True),
                ({'type': ['string', 'null']}, 1, False),
                ({'const': {'v': True}}, {'v': 1}, False),
                ({'enum': [[True]]}, [1], False)]:
            oracle = jsonschema.Draft202012Validator(schema)
            self.assertEqual(oracle.is_valid(value), expected)
            self.assertEqual(validator.valid(value, schema), expected)
        for prefix in ('named-list', 'promotion-log', 'promotion-fixture'):
            schema = json.loads((KIT / ('schema/' + prefix + '.schema.json')).read_text())
            validator.check_keywords(schema)
            oracle = jsonschema.Draft202012Validator(schema)
            for path in sorted((KIT / 'examples').rglob(prefix + '*.json')):
                with self.subTest(example=path.name):
                    raw = path.read_bytes()
                    expected = oracle.is_valid(json.loads(raw))
                    try:
                        actual = validator.valid(validator.load(raw), schema)
                    except ValueError:
                        actual = False
                    self.assertEqual(actual, expected)

    def test_unknown_schema_keyword(self):
        def change(_, files):
            path = 'docs/specs/conformance-collection-1.1/schema/named-list.schema.json'
            schema = json.loads(files[path][1])
            schema['unevaluatedProperties'] = False
            files[path] = ('100644', json.dumps(schema).encode())
        repo = self.repo()
        desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout), (2, ''))
        self.assertIn('unmodeled schema keywords: unevaluatedProperties', result.stderr)
        mutant = self.repo() / 'validator.py'
        source = SCRIPT.read_text()
        self.assertIn('check_keywords(schemas[name])', source)
        mutant.write_text(source.replace('check_keywords(schemas[name])', 'pass'))
        unguarded = run(repo, desc, commits, mutant)
        self.assertEqual((unguarded.returncode, unguarded.stdout, unguarded.stderr), (0, '', ''))


    def test_strict_appended_lines(self):
        # Every malformed value replaces a single field of an otherwise passing promotion.
        variants = {
            'duplicate': lambda b: b.replace(b'"kind":"promotion"', b'"kind":"promotion","kind":"promotion"'),
            'nan': lambda b: b.replace(b'"release":"X-test.1"', b'"release":NaN'),
            'infinity': lambda b: b.replace(b'"release":"X-test.1"', b'"release":Infinity'),
            'negative_infinity': lambda b: b.replace(b'"release":"X-test.1"', b'"release":-Infinity'),
            'huge_exponent': lambda b: b.replace(b'"release":"X-test.1"', b'"release":1e999999999999999999999'),
            'object_required': lambda b: b'[]\n',
            'second_header': lambda b: b'{"format_version":"1"}\n',
            'trailing_garbage': lambda b: b[:-1] + b'{}\n',
            'unsafe': lambda b: b.replace(b'"release":"X-test.1"', b'"release":9007199254740992'),
            'surrogate': lambda b: b.replace(b'X-test.1', b'X-\\ud800'),
            'noncharacter': lambda b: b.replace(b'X-test.1', b'X-\\uffff'),
            'utf8': lambda b: b.replace(b'X-test.1', b'X-\xff'),
            'cr': lambda b: b[:-1] + b'\r\n',
            'missing_lf': lambda b: b[:-1],
            'extra_lf': lambda b: b + b'\n',
            'extra_field': lambda b: b.replace(b'"kind":"promotion"', b'"extra":true,"kind":"promotion"'),
            'escaped_lf': lambda b: b.replace(b'X-test.1', b'X-\\n'),
            'escaped_cr': lambda b: b.replace(b'X-test.1', b'X-\\r'),
            'year_zero': lambda b: b.replace(b'2026-11-30', b'0000-11-30'),
            'invalid_date': lambda b: b.replace(b'2026-11-30', b'2026-02-30'),
        }
        for name, mutate in variants.items():
            def change(commit, files):
                if commit == 'head':
                    mode, raw = files['named/list.jsonl']
                    header, line = raw.split(b'\n', 1)
                    updated = mutate(line)
                    self.assertNotEqual(updated, line)
                    files['named/list.jsonl'] = (mode, header + b'\n' + updated)
            with self.subTest(name=name):
                repo = self.repo()
                desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
                result = run(repo, desc, commits)
                expected = ['QR14:list_parse']
                if name in ('missing_lf', 'extra_lf'):
                    expected.insert(0, 'QR13:append_one')
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, expected, ''))

    def test_guard_removals(self):
        # Mutate a scratch copy, never the validator being shipped. Each change
        # disables one decision while leaving its diagnostics and all peers intact.
        source = SCRIPT.read_text()
        for code, fixture_name in MUTATIONS.items():
            with self.subTest(code=code, fixture=fixture_name):
                marker = "refuse('" + code + "', "
                self.assertIn(marker, source)
                mutant = self.repo() / 'validator.py'
                lines = source.splitlines(keepends=True)
                nodes = [n for n in ast.walk(ast.parse(source))
                         if isinstance(n, ast.Call) and isinstance(n.func, ast.Name)
                         and n.func.id == 'refuse' and n.args[0].value == code]
                for node in sorted(nodes, key=lambda n: (n.lineno, n.col_offset), reverse=True):
                    condition = node.args[1]
                    self.assertEqual(condition.lineno, condition.end_lineno)
                    i = condition.lineno - 1
                    lines[i] = lines[i][:condition.col_offset] + 'False' + lines[i][condition.end_col_offset:]
                mutant.write_text(''.join(lines))
                repo = self.repo()
                desc, commits, _ = build(repo, FIXTURES / fixture_name)
                control = run(repo, desc, commits)
                result = run(repo, desc, commits, mutant)
                expected = SHARED.get(fixture_name, [desc['expect']['refusal']])
                self.assertEqual((control.returncode, control.stdout.splitlines(), control.stderr), (1, expected, ''))
                remaining = [problem for problem in expected if problem != code]
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr),
                                 (1 if remaining else 0, remaining, ''))
                self.assertNotEqual(result.returncode, 2, result.stderr)


SHARED = {
    'result-count': ['QR14:log_schema', 'QR14:result_count'],
    'unknown-census': ['QR14:census_name', 'QR14:census_unknown'],
    'missing-tested-path': ['QR12:tested_paths_missing', 'QR12:tested_paths_changed'],
    'unknown-role': ['QR14:roles', 'QR14:role_name'],
}
MUTATIONS = {
    'QR13:other_path': 'other-path', 'QR13:existing_log': 'changed-log',
    'QR14:file_mode': 'log-mode', 'QR14:line_size': 'line-size',
    'QR14:log_size': 'log-size', 'QR13:append_one': 'two-entries',
    'QR14:list_parse': 'inactive-withdrawal', 'QR13:log_set': 'extra-log',
    'QR14:log_schema': 'log-schema', 'QR14:test_order': 'test-order',
    'QR14:test_missing': 'test-missing', 'QR14:test_duplicate': 'test-duplicate',
    'QR14:test_name': 'test-unknown',
    'QR14:result_count': 'result-count',
    'QR14:test_result': 'test-failed', 'QR14:census_name': 'unknown-census',
    'QR14:census_unknown': 'known-census-unknown', 'QR14:host': 'host',
    'QR14:commit': 'commit', 'QR14:log_version': 'log-version',
    'QR14:evidence_digest': 'evidence-digest', 'QR14:log_digests': 'log-digests',
    'QR14:entry_digests': 'entry-digests', 'QR14:scale': 'scale',
    'QR14:tree_clean': 'tree-clean', 'QR14:roles': 'missing-role',
    'QR14:role_name': 'extra-role', 'QR14:provenance': 'provenance-goos',
    'QR12:tested_ancestor': 'tested-not-ancestor',
    'QR12:tested_paths_missing': 'missing-both-tested-paths',
    'QR12:tested_paths_changed': 'changed-tested-path',
    'QR14:requirements': 'requirements', 'QR14:spec_version': 'spec-version',
    'QR14:duplicate_active': 'duplicate-active',
}

if __name__ == '__main__':
    unittest.main()
