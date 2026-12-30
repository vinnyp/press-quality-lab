"""Run the specification's promotion trees and independent strictness controls."""
import ast
import hashlib
import importlib.util
import json
import os
import shutil
import subprocess
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

import jsonschema

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / ((ROOT / 'scripts/certified-kitpath.txt').read_text().strip())
VERSION = KIT.name.rsplit('-', 1)[1]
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
        if mode == '160000':
            oid = raw.decode('ascii')
        else:
            oid = git(repo, 'hash-object', '-w', '--stdin', data=raw)
        node[parts[-1]] = (mode, oid)
    def write(node):
        records = []
        for name, value in sorted(node.items()):
            if isinstance(value, dict):
                mode, kind, oid = '040000', 'tree', write(value)
            else:
                mode, oid = value
                kind = 'commit' if mode == '160000' else 'blob'
            records.append(f'{mode} {kind} {oid}\t{name}\0'.encode('utf-8', 'surrogateescape'))
        return git(repo, 'mktree', '--missing', '-z', data=b''.join(records))
    return write(nodes)


def files_in(tree):
    result = {}
    for p in tree.rglob('*'):
        if p.is_file():
            raw = p.read_bytes()
            mode = '100755' if p.stat().st_mode & 0o111 else '100644'
            if raw.startswith(b'@@SYMLINK@@ '):
                mode, raw = '120000', raw[len(b'@@SYMLINK@@ '):]
            elif raw.startswith(b'@@GITLINK@@ '):
                mode, raw = '160000', raw[len(b'@@GITLINK@@ '):]
                if len(raw) != 40 or any(c not in b'0123456789abcdefABCDEF' for c in raw):
                    raise ValueError('invalid gitlink marker')
            result[p.relative_to(tree).as_posix()] = (mode, raw)
    return result


def build(repo, fixture, transform=None, tested_tag=False):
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
            if tested_tag:
                tested = git(repo, 'mktag', data=b'object '+tested+b'\ntype commit\ntag synthetic\ntagger Synthetic <synthetic@users.noreply.github.com> 1795996800 +0000\n\nsynthetic\n').encode()
            files = {p: (m, b.replace(b'@@TESTED_COMMIT@@', tested)) for p, (m, b) in files.items()}
            candidates = [b for p, (_, b) in files.items() if p.startswith('named/logs/') and '@@EVIDENCE@@' in p]
            if not candidates and any(b'@@EVIDENCE@@' in b or '@@EVIDENCE@@' in p for p, (_, b) in files.items()):
                raise ValueError('evidence placeholder without log')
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
    return subprocess.run([sys.executable, '-I', '-B', str(script), '--base', commits[description['base']], '--head', commits[description['head']]], cwd=repo, env=ENV, capture_output=True, text=True, check=False)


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
        _desc, _commits, files = build(self.repo(), fixture)
        self.assertEqual(files, {'kept': ('100644', b'replacement'),
                                 'removed': ('100644', b'old')})

    def test_overlay_deletes_file(self):
        fixture = self.runner_fixture()
        (fixture / 'overlay' / 'removed').write_bytes(b'@@DELETE@@')
        repo = self.repo()
        desc, commits, files = build(repo, fixture)
        self.assertEqual(files, {'kept': ('100644', b'original')})
        self.assertEqual(git(repo, 'ls-tree', '--name-only', commits[desc['head']]), 'kept')

    def test_overlay_symlink_marker(self):
        fixture = self.runner_fixture()
        (fixture / 'overlay' / 'link').write_bytes(b'@@SYMLINK@@ kept')
        repo = self.repo()
        desc, commits, files = build(repo, fixture)
        self.assertEqual(files['link'], ('120000', b'kept'))
        entry = git(repo, 'ls-tree', commits[desc['head']], '--', 'link')
        self.assertEqual(entry, '120000 blob ' + git(repo, 'hash-object', '--stdin', data=b'kept') + '\tlink')

    def test_overlay_gitlink_marker(self):
        fixture = self.runner_fixture()
        target = b'1234567890abcdef1234567890abcdef12345678'
        (fixture / 'overlay' / 'link').write_bytes(b'@@GITLINK@@ ' + target)
        repo = self.repo()
        desc, commits, files = build(repo, fixture)
        self.assertEqual(files['link'], ('160000', target))
        self.assertEqual(git(repo, 'ls-tree', commits[desc['head']], '--', 'link'),
                         '160000 commit 1234567890abcdef1234567890abcdef12345678\tlink')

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

    def test_migration_paths_digests_and_idempotence(self):
        spec = importlib.util.spec_from_file_location('promotion_migration', ROOT / 'scripts/migrate-promotion-fixtures.py')
        migration = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(migration)
        scratch_root = self.repo()
        predecessor = scratch_root / 'conformance-collection-1.3'
        target = scratch_root / 'conformance-collection-1.4'
        (target / 'schema').mkdir(parents=True)
        (target / 'schema/synthetic.schema.json').write_text('{}\n')
        old_manifest = b'{"tested_paths":["docs/specs/conformance-collection-1.3/schema"]}\n'
        expected_manifest = b'{"tested_paths":["docs/specs/conformance-collection-1.4/schema"]}\n'
        old_digest = hashlib.sha256(old_manifest).hexdigest()
        expected_digest = hashlib.sha256(expected_manifest).hexdigest()
        for tree in ('trees/base', 'provenance-tag-order/base'):
            folder = Path(tree) / 'docs/specs'
            source = predecessor / 'promotions' / folder / predecessor.name
            (source / 'suite').mkdir(parents=True)
            (source / 'schema').mkdir()
            (source / 'schema/synthetic.schema.json').write_text('{"old": true}\n')
            (source / 'suite/manifest.json').write_bytes(old_manifest)
            (source / 'KIT.sha256').write_text('stale\n')
            # The target starts with copied predecessor paths, as a draft does.
            shutil.copytree(source, target / 'promotions' / folder / predecessor.name)
        for folder, real in ((predecessor, '1.4'), (target, '1.5')):
            for name in ('confinement.md', 'release-gate.md'):
                shutil.copyfile(ROOT / ('docs/specs/conformance-collection-' + real) / name, folder / name)
        old_subject = '97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67'
        new_subject = 'd385a96b8e917357de155c56c2ed28290090d20a1ae95e565a0bb55955eb0079'
        entry = predecessor / 'promotions/entry.json'
        entry.write_text(json.dumps({'spec_version': '1.3', 'manifest_sha256': old_digest, 'subject_profile_sha256': old_subject}))
        (predecessor / 'promotions/wrong.json').write_text('{"subject_profile_sha256":"0' + old_subject[1:] + '"}\n')
        migration.migrate(predecessor, target)
        self.assertEqual(json.loads((target / 'promotions/wrong.json').read_bytes()),
                         {'subject_profile_sha256': '0' + new_subject[1:]})
        self.assertEqual(json.loads((target / 'promotions/entry.json').read_text()),
                         {'spec_version': '1.4', 'manifest_sha256': expected_digest, 'subject_profile_sha256': new_subject})
        self.assertFalse((target / 'KIT.sha256').exists())
        self.assertFalse(list((target / 'promotions').rglob(predecessor.name)))
        for tree in ('trees/base', 'provenance-tag-order/base'):
            folder = target / 'promotions' / tree / 'docs/specs' / target.name
            self.assertEqual((folder / 'suite/manifest.json').read_bytes(), expected_manifest)
            self.assertEqual((folder / 'schema/synthetic.schema.json').read_text(), '{}\n')
            self.assertEqual((folder / 'release-gate.md').read_text(),
                             '  | subject | 6,907 | 114 | `' + new_subject + '` |\n'
                             '  | computation | 7,349 | 121 | `587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396` |\n')
            expected_seal = ''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(folder).as_posix() + '\n'
                                    for p in sorted(folder.rglob('*')) if p.is_file() and p.name != 'KIT.sha256')
            self.assertEqual((folder / 'KIT.sha256').read_text(), expected_seal)
        def snapshot():
            return {p.relative_to(target): (p.read_bytes(), p.stat().st_mode & 0o777)
                    for p in target.rglob('*') if p.is_file()}
        first = snapshot()
        migration.migrate(predecessor, target)
        self.assertEqual(snapshot(), first)
        # Earlier migrations have identical profiles and must retain valid entries.
        shutil.copyfile(predecessor / 'confinement.md', target / 'confinement.md')
        shutil.copyfile(predecessor / 'release-gate.md', target / 'release-gate.md')
        migration.migrate(predecessor, target)
        self.assertEqual(json.loads((target / 'promotions/entry.json').read_bytes())['subject_profile_sha256'], old_subject)

    def test_profile_digests_from_confinement(self):
        spec = importlib.util.spec_from_file_location('promotion_profiles', ROOT / 'scripts/migrate-promotion-fixtures.py')
        migration = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(migration)
        folder = self.repo()
        text = (KIT / 'confinement.md').read_text()
        (folder / 'confinement.md').write_text(text)
        # There is no release-gate table to read in this isolated input.
        self.assertEqual(migration.profile_digests(folder), {
            'subject': 'd385a96b8e917357de155c56c2ed28290090d20a1ae95e565a0bb55955eb0079',
            'computation': '587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396'})
        text = text.replace('(allow fs-info (subpath (param "HOME")))\n', '').replace(
            '(allow fs-info (require-all (path-ancestors (param "HOME")) (require-not (literal (param "ROOT")))))\n', '')
        (folder / 'confinement.md').write_text(text)
        self.assertEqual(migration.profile_digests(folder), {
            'subject': '97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67',
            'computation': '587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396'})

    def test_shared_schema_bytes(self):
        for tree in (FIXTURES / 'trees/base', FIXTURES / 'provenance-tag-order/base'):
            folder = tree / ((ROOT / 'scripts/certified-kitpath.txt').read_text().strip())
            for source in (KIT / 'schema').glob('*.json'):
                self.assertEqual((folder / 'schema' / source.name).read_bytes(), source.read_bytes())
            expected = ''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(folder).as_posix() + '\n'
                               for p in sorted(folder.rglob('*')) if p.is_file() and p.name != 'KIT.sha256')
            self.assertEqual((folder / 'KIT.sha256').read_text(), expected)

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
        checked = subprocess.run(['go', 'test', './internal/standing', '-run', '^TestPromotionValidatorAcceptedLists$', '-count=1', '-v'], cwd=ROOT, env=env, capture_output=True, text=True, check=False)
        self.assertEqual(checked.returncode, 0, checked.stdout + checked.stderr)
        self.assertIn('--- PASS: TestPromotionValidatorAcceptedLists', checked.stdout)
        self.assertEqual(len(lists), 11)
        # Prove that the Go cross-check actually reads and refuses its input.
        bad = accepted / 'invalid.jsonl'
        bad.write_bytes(b'not json\n')
        env['PQL_PROMOTION_LISTS'] = str(bad)
        rejected = subprocess.run(['go', 'test', './internal/standing', '-run', '^TestPromotionValidatorAcceptedLists$', '-count=1', '-v'], cwd=ROOT, env=env, capture_output=True, text=True, check=False)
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
        # QR10 requires the manifest's exact tag order.
        original_digest = hashlib.sha256((FIXTURES / 'trees/base' / KIT.relative_to(ROOT) / 'suite/manifest.json').read_bytes()).hexdigest().encode()
        for tags, expected in [(['necessity_test', 'macos_evidence'], []),
                               (['macos_evidence', 'necessity_test'], ['QR14:provenance']),
                               (['necessity_test', 'macos_evidence', 'macos_evidence'], ['QR14:provenance'])]:
            def change(commit, files, tags=tags):
                path = ((ROOT / 'scripts/certified-kitpath.txt').read_text().strip() + '/suite/manifest.json')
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
                desc, commits, blob_files = build(repo, FIXTURES / 'accepted-promotion', change)
                result = run(repo, desc, commits)
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr),
                                 (1 if expected else 0, expected, ''))
                if not expected:
                    listing = self.repo() / 'tags.jsonl'
                    listing.write_bytes(blob_files['named/list.jsonl'][1])
                    env = dict(ENV, PQL_PROMOTION_LISTS=str(listing), GOPROXY='off', GOTOOLCHAIN='local')
                    checked = subprocess.run(['go', 'test', './internal/standing', '-run', '^TestPromotionValidatorAcceptedLists$', '-count=1', '-v'], cwd=ROOT, env=env, capture_output=True, text=True, check=False)
                    self.assertEqual(checked.returncode, 0, checked.stdout+checked.stderr)
                    self.assertIn('--- PASS: TestPromotionValidatorAcceptedLists', checked.stdout)

    def test_schema_examples(self):
        spec = importlib.util.spec_from_file_location('promotion_validator', SCRIPT)
        validator = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(validator)
        for schema, value, expected in [
                ({'type': ['string', 'null']}, None, True),
                ({'type': ['string', 'null']}, 1, False),
                ({'const': {'v': True}}, {'v': 1}, False),
                ({'enum': [[True]]}, [1], False),
                ({'type': 'array', 'uniqueItems': True}, ['a', 'a'], False),
                ({'type': 'array', 'uniqueItems': True}, ['a', 'b'], True)]:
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
            path = ((ROOT / 'scripts/certified-kitpath.txt').read_text().strip() + '/schema/named-list.schema.json')
            schema = json.loads(files[path][1])
            schema['oneOf'][0]['unevaluatedProperties'] = False
            files[path] = ('100644', json.dumps(schema).encode())
        repo = self.repo()
        desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout), (2, ''))
        self.assertIn('unmodeled schema keywords: unevaluatedProperties', result.stderr)
        mutant = self.repo() / 'validator.py'
        source = SCRIPT.read_text().replace("Path(__file__).with_name('certified-kitpath.txt')", "Path(" + repr(str(ROOT / 'scripts/certified-kitpath.txt')) + ")")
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
            def change(commit, files, mutate=mutate):
                if commit == 'head':
                    mode, raw = files['named/list.jsonl']
                    header, line = raw.split(b'\n', 1)
                    updated = mutate(line)
                    self.assertNotEqual(updated, line)
                    files['named/list.jsonl'] = (mode, header + b'\n' + updated)
            with self.subTest(name=name):
                repo = self.repo()
                desc, commits, _blob_files = build(repo, FIXTURES / 'accepted-promotion', change)
                result = run(repo, desc, commits)
                expected = ['QR14:list_parse']
                if name in ('missing_lf', 'extra_lf'):
                    expected.insert(0, 'QR13:append_one')
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, expected, ''))



    def test_tested_tag_and_gitlink(self):
        repo = self.repo()
        desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', tested_tag=True)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, ['QR12:tested_ancestor'], ''))
        def change(commit, files):
            if commit == 'head':
                files['named/logs/link'] = ('160000', b'1234567890abcdef1234567890abcdef12345678')
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, ['QR14:file_mode'], ''))

    def test_requirements_size_gate(self):
        raw = b'# synthetic\n' + b' ' * 1048576
        def change(commit, files):
            files['scripts/suite-requirements.txt'] = ('100644', raw if commit == 'tested' else b'# trusted base\n')
            if commit == 'head':
                path = 'named/logs/@@EVIDENCE@@.json'
                log = json.loads(files[path][1]); log['requirements_sha256'] = hashlib.sha256(raw).hexdigest()
                files[path] = ('100644', (json.dumps(log, separators=(',', ':'))+'\n').encode())
        def large_same(commit, files):
            change(commit, files)
            files['scripts/suite-requirements.txt'] = ('100644', raw)
        control_repo = self.repo(); control_desc, control_commits, _ = build(control_repo, FIXTURES / 'accepted-promotion', large_same)
        control = run(control_repo, control_desc, control_commits)
        self.assertEqual((control.returncode, control.stdout, control.stderr), (0, '', ''))
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        spec = importlib.util.spec_from_file_location('validator_requirements', SCRIPT)
        validator = importlib.util.module_from_spec(spec); spec.loader.exec_module(validator)
        oid = git(repo, 'rev-parse', commits[desc['tested']]+':scripts/suite-requirements.txt')
        with patch.object(validator, 'repository_root', return_value=str(repo)), patch.object(validator, 'git', wraps=validator.git) as calls:
            self.assertEqual(validator.validate(commits[desc['base']], commits[desc['head']]), ['QR12:tested_paths_changed', 'QR14:requirements'])
            self.assertNotIn(('cat-file', 'blob', oid), [call.args for call in calls.call_args_list])

    def test_case_paths(self):
        for name in ('case-list', 'case-logs', 'case-list-leaf', 'case-logs-leaf'):
            with self.subTest(fixture=name):
                repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / name)
                result = run(repo, desc, commits)
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, SHARED.get(name, ['QR13:other_path']), ''))

    def test_other_named_paths_untouched(self):
        for path in ('named/embed.go', 'NaMeD/other'):
            def change(commit, files, path=path):
                if commit == 'head':
                    files[path] = ('100644', b'synthetic\n')
            repo = self.repo()
            desc, commits, _ = build(repo, FIXTURES / 'untouched', change)
            result = run(repo, desc, commits)
            self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

    def test_early_ancestry_return(self):
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'tested-child-of-base')
        spec = importlib.util.spec_from_file_location('validator_ancestry', SCRIPT)
        validator = importlib.util.module_from_spec(spec); spec.loader.exec_module(validator)
        with patch.object(validator, 'repository_root', return_value=str(repo)), patch.object(validator, 'tree', wraps=validator.tree) as trees:
            self.assertEqual(validator.validate(commits[desc['base']], commits[desc['head']]), ['QR12:tested_ancestor'])
            self.assertNotIn((commits[desc['tested']],), [call.args for call in trees.call_args_list])

    def test_accepted_retest(self):
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'accepted-retest')
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

    def test_symlink_blob_mode(self):
        def change(commit, files):
            if commit == 'head':
                path = 'named/logs/@@EVIDENCE@@.json'
                files[path] = ('120000', files[path][1])
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, ['QR14:file_mode'], ''))

    def test_promotion_after_carried_entry(self):
        old = (FIXTURES / 'accepted-withdrawal/base-overlay/named/list.jsonl').read_bytes().splitlines()[1]
        old = old.replace(b'@@TESTED_COMMIT@@', b'0' * 40)
        old = old.replace(('"spec_version":"' + VERSION + '"').encode(), b'"spec_version":"1.1"')
        old = old.replace(hashlib.sha256((FIXTURES / 'trees/base' / KIT.relative_to(ROOT) / 'suite/manifest.json').read_bytes()).hexdigest().encode(),
                          b'ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1')
        def change(commit, files):
            if commit in ('base', 'head'):
                mode, raw = files['named/list.jsonl']
                header, _, rest = raw.partition(b'\n')
                if old not in rest:
                    files['named/list.jsonl'] = (mode, header + b'\n' + old + b'\n' + rest)
        repo = self.repo()
        desc, commits, files = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

        entries = [json.loads(line) for line in files['named/list.jsonl'][1].splitlines()]
        self.assertEqual([entry['spec_version'] for entry in entries[1:]], ['1.1', VERSION])
        self.assertEqual([entry['kind'] for entry in entries[1:]], ['promotion', 'promotion'])

    def test_withdraw_carried_entry(self):
        def change(commit, files):
            if 'named/list.jsonl' in files:
                mode, raw = files['named/list.jsonl']
                files['named/list.jsonl'] = (mode, raw.replace(
                    ('"spec_version":"' + VERSION + '"').encode(), b'"spec_version":"1.1"').replace(
                    hashlib.sha256((FIXTURES / 'trees/base' / KIT.relative_to(ROOT) / 'suite/manifest.json').read_bytes()).hexdigest().encode(),
                    b'ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1'))
        repo = self.repo()
        desc, commits, files = build(repo, FIXTURES / 'accepted-withdrawal', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))
        entries = [json.loads(line) for line in files['named/list.jsonl'][1].splitlines()]
        self.assertEqual(entries[1]['spec_version'], '1.1')
        self.assertEqual(entries[-1]['kind'], 'withdrawal')
        self.assertEqual(entries[-1]['evidence_sha256'], entries[1]['evidence_sha256'])

    def test_promotion_after_1_3_entry(self):
        old = json.loads((FIXTURES / 'accepted-withdrawal/base-overlay/named/list.jsonl').read_bytes().splitlines()[1])
        old.update(spec_version='1.3', tested_commit='0' * 40,
                   manifest_sha256='8ab3ca4271693d6d2658a9bec142a191b636edefdc95bdf6048ec550930e4c72')
        carried = json.dumps(old, separators=(',', ':')).encode()

        def change(commit, files):
            if commit in ('base', 'head'):
                mode, raw = files['named/list.jsonl']
                header, _, rest = raw.partition(b'\n')
                if carried not in rest:
                    files['named/list.jsonl'] = (mode, header + b'\n' + carried + b'\n' + rest)
        repo = self.repo()
        desc, commits, files = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))
        entries = [json.loads(line) for line in files['named/list.jsonl'][1].splitlines()]
        self.assertEqual([entry['spec_version'] for entry in entries[1:]], ['1.3', VERSION])

    def test_new_legacy_promotion_refused(self):
        for legacy, expected in ((False, (0, '', '')),
                                 *[(version, (1, 'QR14:spec_version\n', '')) for version in ('1.1', '1.2', '1.3')]):
            with self.subTest(legacy=legacy):
                def change(commit, files, legacy=legacy):
                    if legacy and commit == 'head':
                        for path, (mode, raw) in list(files.items()):
                            if path.startswith('named/'):
                                files[path] = (mode, raw.replace(('"spec_version":"' + VERSION + '"').encode(), ('"spec_version":"' + legacy + '"').encode()))
                repo = self.repo()
                desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
                result = run(repo, desc, commits)
                self.assertEqual((result.returncode, result.stdout, result.stderr), expected)

    def test_newest_numeric_version(self):
        def change(commit, files):
            for version in ('1.9', '1.10'):
                folder = 'docs/specs/conformance-collection-'+version+'/'
                files[folder+'KIT.sha256'] = ('100644', b'0'*64+b'  present\n')
                files[folder+'present'] = ('100644', b'synthetic')
            if commit == 'head':
                for path, (mode, raw) in list(files.items()):
                    if path.startswith('named/'):
                        files[path] = (mode, raw.replace(('"spec_version":"' + VERSION + '"').encode(), b'"spec_version":"1.10"'))
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout, result.stderr), (0, '', ''))

    def test_subdirectory_and_environment(self):
        repo = self.repo()
        desc, commits, _ = build(repo, FIXTURES / 'host-release')
        sub = repo / 'sub'; sub.mkdir()
        result = run(sub, desc, commits)
        self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr), (1, ['QR14:host'], ''))

    def test_git_root(self):
        spec = importlib.util.spec_from_file_location('validator_git', SCRIPT)
        validator = importlib.util.module_from_spec(spec)
        with patch.dict(os.environ, GIT_DIR='/synthetic/foreign', GIT_WORK_TREE='/synthetic/foreign', GIT_CONFIG_COUNT='1'):
            spec.loader.exec_module(validator)
        with patch.object(validator.subprocess, 'check_output', side_effect=[b'/synthetic/repo\n', b'blob']) as call:
            self.assertEqual(validator.git('cat-file', '-t', 'a'*40), b'blob')
            self.assertEqual(call.call_args.args[0][3], '/synthetic/repo')
            self.assertEqual(call.call_args.kwargs['env']['GIT_CONFIG_NOSYSTEM'], '1')
            self.assertEqual(call.call_args.kwargs['env']['GIT_CONFIG_GLOBAL'], os.devnull)
            self.assertFalse(set(call.call_args.kwargs['env']) & {'GIT_DIR', 'GIT_WORK_TREE', 'GIT_CONFIG_COUNT'})

    def test_raw_load(self):
        spec = importlib.util.spec_from_file_location('validator_raw', SCRIPT)
        validator = importlib.util.module_from_spec(spec); spec.loader.exec_module(validator)
        self.assertEqual(validator.load(b'{"x":"safe"}'), {'x':'safe'})
        for raw, error in [(b'{"x":"\\ud800"}', 'forbidden string character'),
                           (b'{"x":"\\uffff"}', 'forbidden string character'),
                           (b'{"x":"\\n"}', 'forbidden string character'),
                           (b'{"x":"\\r"}', 'forbidden string character'),
                           (b'{"x":9007199254740992}', 'unsafe number')]:
            with self.subTest(raw=raw), self.assertRaisesRegex(ValueError, '^'+error+'$'):
                validator.load(raw)
        with self.assertRaisesRegex(ValueError, '^header$'):
            validator.parse_list(b'{"format_version":"2"}\n', {})

    def test_invalid_base_list(self):
        def change(commit, files):
            if commit == 'tested': files['named/list.jsonl'] = ('100644', b'bad\n')
        repo = self.repo(); desc, commits, _ = build(repo, FIXTURES / 'accepted-promotion', change)
        result = run(repo, desc, commits)
        self.assertEqual((result.returncode, result.stdout), (2, ''))
        self.assertIn('invalid base list', result.stderr)

    def test_placeholder_requires_log(self):
        fixture = self.runner_fixture()
        (fixture / 'overlay' / 'kept').write_bytes(b'@@EVIDENCE@@')
        with self.assertRaisesRegex(ValueError, '^evidence placeholder without log$'):
            build(self.repo(), fixture)

    def test_semantic_removals(self):
        source = SCRIPT.read_text().replace("Path(__file__).with_name('certified-kitpath.txt')", "Path(" + repr(str(ROOT / 'scripts/certified-kitpath.txt')) + ")")
        rows = [
            ('surrogate', '0xd800 <= ord(c) <= 0xdfff', 'False', 'test_raw_load'),
            ('noncharacter', 'ord(c) & 0xffff in (0xfffe, 0xffff)', 'False', 'test_raw_load'),
            ('escaped newline', "c in '\\r\\n'", 'False', 'test_raw_load'),
            ('safe number', 'n.copy_abs() > 9007199254740991', 'False', 'test_raw_load'),
            ('header', "if not lines or lines[0] != b'{\"format_version\":\"1\"}\\n':", 'if not lines:', 'test_raw_load'),
            ('schema keyword', 'check_keywords(schemas[name])', 'pass', 'test_unknown_schema_keyword'),
            ('distinct tags', "schema.get('uniqueItems') and any(equal(x, y) for i, x in enumerate(value) for y in value[i+1:])", 'False', 'test_schema_examples'),
            ('tag order', "b['tags'] not in roles.get(b['role'], [b['tags']])", "sorted(b['tags']) not in [sorted(tags) for tags in roles.get(b['role'], [b['tags']])]", 'test_tag_order_fail_closed'),
            ('requirements size', "req in tt and req in bt and git('cat-file', '-s', tt[req][2]) == git('cat-file', '-s', bt[req][2])", 'req in tt', 'test_requirements_size_gate'),
            ('git environment', "if not k.startswith('GIT_')", 'if True', 'test_git_root'),
            ('case-fold paths', 'p.lower()', 'p', 'test_case_paths'),
            ('unrelated named path', "p.lower().startswith('named/logs/')", "p.lower().startswith('named/')", 'test_other_named_paths_untouched'),
            ('ancestry early return', 'if not ancestor:', 'if False:', 'test_early_ancestry_return'),
            ('active triple', "('release', 'build', 'tested_commit')", "('release', 'build')", 'test_accepted_retest'),
            ('symlink mode', "refuse('QR14:file_mode', any(ht[p][0] != '100644' for p in added) or LIST not in ht or ht.get(LIST, ('',))[0] != '100644')", "refuse('QR14:file_mode', False)", 'test_symlink_blob_mode'),
            ('calendar date', "datetime.date.fromisoformat(entry['date'])", 'pass', 'test_strict_appended_lines'),
            ('base list', "parse_list(old, schemas['named-list'])", 'pass', 'test_invalid_base_list'),
            ('file mode', "refuse('QR14:file_mode', any(ht[p][0] != '100644' for p in added) or LIST not in ht or ht.get(LIST, ('',))[0] != '100644')", "refuse('QR14:file_mode', False)", 'test_tested_tag_and_gitlink'),
            ('commit object', "is_commit = git('cat-file', '-t', tested).strip() == b'commit'", 'is_commit = True', 'test_tested_tag_and_gitlink'),
            ('repository root', 'repository_root(), *args', 'os.getcwd(), *args', 'test_git_root'),
            ('newest numeric', 'max(versions)', 'max(versions, key=lambda v: str(v))', 'test_newest_numeric_version'),
        ]
        for name, old, new, test in rows:
            with self.subTest(mutation=name):
                self.assertIn(old, source)
                folder = self.repo()
                mutant = folder / 'validator.py'; mutant.write_text(source.replace(old, new))
                harness = folder / 'test_mutant.py'
                harness.write_text(Path(__file__).read_text().replace('ROOT = Path(__file__).resolve().parents[1]', 'ROOT = Path('+repr(str(ROOT))+')', 1).replace("SCRIPT = ROOT / 'scripts/check-promotion.py'", 'SCRIPT = Path('+repr(str(mutant))+')', 1))
                result = subprocess.run([sys.executable, '-I', '-B', str(harness), 'PromotionTests.'+test], env=ENV, capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode, 1, result.stdout+result.stderr)
                self.assertIn('FAIL:', result.stderr)
                self.assertNotIn('ERROR:', result.stderr)

    def test_runner_marker_removals(self):
        source = Path(__file__).read_text().replace(
            'ROOT = Path(__file__).resolve().parents[1]', 'ROOT = Path('+repr(str(ROOT))+')', 1)
        for marker, test in [('SYMLINK', 'test_overlay_symlink_marker'),
                             ('GITLINK', 'test_overlay_gitlink_marker')]:
            with self.subTest(marker=marker):
                condition = "raw.startswith(b'@@" + marker + "@@ ')"
                self.assertIn(condition, source)
                harness = self.repo() / 'test_mutant.py'
                harness.write_text(source.replace(condition, 'False', 1))
                result = subprocess.run([sys.executable, '-I', '-B', str(harness),
                                         'PromotionTests.' + test], env=ENV, capture_output=True, text=True, check=False)
                self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
                self.assertIn('FAIL:', result.stderr)
                self.assertNotIn('ERROR:', result.stderr)

    def test_guard_removals(self):
        # Mutate a scratch copy, never the validator being shipped. Each change
        # disables one decision while leaving its diagnostics and all peers intact.
        source = SCRIPT.read_text().replace("Path(__file__).with_name('certified-kitpath.txt')", "Path(" + repr(str(ROOT / 'scripts/certified-kitpath.txt')) + ")")
        codes = {n.args[0].value for n in ast.walk(ast.parse(source)) if isinstance(n, ast.Call) and isinstance(n.func, ast.Name) and n.func.id == 'refuse'}
        self.assertEqual(codes, set(MUTATIONS))
        rows = list(MUTATIONS.items())
        for path in FIXTURES.glob('*/fixture.json'):
            code = json.loads(path.read_text())['expect']['refusal']
            if path.parent.name in {'log-symlink', 'log-gitlink', 'host-release', 'entry-manifest-digest', 'entry-computation-digest', 'log-manifest-digest', 'log-computation-digest', 'tested-child-of-base', 'line-size-exact', 'log-size-exact', 'case-list', 'case-logs', 'case-list-leaf', 'case-logs-leaf', 'provenance-tag-order'}:
                rows.append((code, path.parent.name))
        for code, fixture_name in rows:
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
                if fixture_name == 'log-gitlink':
                    # An extra gitlink also violates the log set. The mode gate
                    # must diagnose it before that later refusal.
                    remaining = ['QR13:log_set']
                self.assertEqual((result.returncode, result.stdout.splitlines(), result.stderr),
                                 (1 if remaining else 0, remaining, ''))
                self.assertNotEqual(result.returncode, 2, result.stderr)


SHARED = {
    'case-list-leaf': ['QR13:other_path', 'QR13:append_one'],
    'case-logs-leaf': ['QR13:other_path', 'QR13:append_one'],
    'case-list': ['QR13:other_path', 'QR13:append_one'],
    'case-logs': ['QR13:other_path', 'QR13:append_one'],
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
    'QR14:test_name': 'test-unknown', 'QR14:test_runs': 'test-runs',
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
