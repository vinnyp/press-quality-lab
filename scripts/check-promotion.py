#!/usr/bin/env python3
"""Validate immutable objects; list problems through the first gate: mode/size, list parse, log parse."""
import argparse
import datetime
from collections import Counter
from decimal import Decimal, DecimalException
import hashlib
from functools import lru_cache
import json
import os
from pathlib import Path
import re
import subprocess
import sys

KIT = Path(__file__).with_name('certified-kitpath.txt').read_text().strip() + '/'
LIST = 'named/list.jsonl'
# This is deliberately a named, closed subset, not a permissive schema reader.
KEYWORDS = set('$schema $id $ref $defs title description type const enum properties additionalProperties required items oneOf uniqueItems minItems maxItems minLength maxLength minimum maximum pattern'.split())


def check_keywords(node):
    if not isinstance(node, dict):
        return
    unknown = set(node) - KEYWORDS
    if unknown:
        raise ValueError('unmodeled schema keywords: ' + ', '.join(sorted(unknown)))
    for key in ('properties', '$defs'):
        for child in node.get(key, {}).values():
            check_keywords(child)
    for key in ('items', 'additionalProperties'):
        check_keywords(node.get(key))
    for child in node.get('oneOf', []):
        check_keywords(child)
    if '$ref' in node and not node['$ref'].startswith('#/$defs/'):
        raise ValueError('unsupported schema reference')


def valid(value, schema, root=None):
    root = schema if root is None else root
    if isinstance(schema, bool):
        return schema
    if '$ref' in schema and not valid(value, root['$defs'][schema['$ref'][8:]], root):
        return False
    types = {'object': isinstance(value, dict), 'array': isinstance(value, list),
             'string': isinstance(value, str), 'boolean': type(value) is bool,
             'null': value is None, 'number': type(value) in (int, Decimal),
             'integer': type(value) in (int, Decimal) and value == int(value)}
    if 'type' in schema:
        allowed = [schema['type']] if isinstance(schema['type'], str) else schema['type']
        if not any(types[t] for t in allowed):
            return False
    # JSON bool and number equality differ from Python equality.
    def equal(a, b):
        if isinstance(a, dict) and isinstance(b, dict):
            return a.keys() == b.keys() and all(equal(a[k], b[k]) for k in a)
        if isinstance(a, list) and isinstance(b, list):
            return len(a) == len(b) and all(equal(x, y) for x, y in zip(a, b))
        return type(a) is type(b) and a == b or type(a) in (int, Decimal) and type(b) in (int, Decimal) and a == b
    if 'const' in schema and not equal(value, schema['const']):
        return False
    if 'enum' in schema and not any(equal(value, x) for x in schema['enum']):
        return False
    if 'oneOf' in schema and sum(valid(value, x, root) for x in schema['oneOf']) != 1:
        return False
    if isinstance(value, dict):
        props = schema.get('properties', {})
        if not set(schema.get('required', [])) <= set(value):
            return False
        for key, child in value.items():
            if not valid(child, props.get(key, schema.get('additionalProperties', True)), root):
                return False
    if isinstance(value, list):
        if schema.get('uniqueItems') and any(equal(x, y) for i, x in enumerate(value) for y in value[i+1:]):
            return False
        if not schema.get('minItems', 0) <= len(value) <= schema.get('maxItems', sys.maxsize):
            return False
        if not all(valid(x, schema.get('items', True), root) for x in value):
            return False
    if isinstance(value, str):
        if not schema.get('minLength', 0) <= len(value) <= schema.get('maxLength', sys.maxsize):
            return False
        if 'pattern' in schema and re.fullmatch(schema['pattern'], value) is None:
            return False
    if type(value) in (int, Decimal):
        if 'minimum' in schema and value < schema['minimum'] or 'maximum' in schema and value > schema['maximum']:
            return False
    return True


def load(raw):
    def pairs(items):
        result = {}
        for key, value in items:
            if key in result:
                raise ValueError('duplicate key')
            result[key] = value
        return result
    def number(text):
        try:
            n = Decimal(text)
        except DecimalException as error:
            raise ValueError("invalid decimal") from error
        if not n.is_finite() or n.copy_abs() > 9007199254740991:
            raise ValueError('unsafe number')
        return n
    def constant(_):
        raise ValueError('non-JSON number')
    result = json.loads(raw.decode('utf-8'), object_pairs_hook=pairs,
                        parse_int=number, parse_float=number, parse_constant=constant)
    def strings(v):
        if isinstance(v, str):
            if any(c in '\r\n' or 0xd800 <= ord(c) <= 0xdfff or 0xfdd0 <= ord(c) <= 0xfdef or ord(c) & 0xffff in (0xfffe, 0xffff) for c in v):
                raise ValueError('forbidden string character')
        elif isinstance(v, dict):
            for k, x in v.items():
                strings(k)
                strings(x)
        elif isinstance(v, list):
            for x in v:
                strings(x)
    strings(result)
    return result


GIT_ENV = {k: v for k, v in os.environ.items() if not k.startswith('GIT_')}
GIT_ENV.update(GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull)


@lru_cache(maxsize=1)
def repository_root():
    return subprocess.check_output(['git', 'rev-parse', '--show-toplevel'], env=GIT_ENV, stderr=subprocess.PIPE).decode().strip()


def git(*args):
    return subprocess.check_output(['git', '--no-replace-objects', '-C', repository_root(), *args], env=GIT_ENV, stderr=subprocess.PIPE)


@lru_cache(maxsize=None)
def tree(commit):
    result = {}
    for record in git('ls-tree', '--full-tree', '-r', '-z', commit).split(b'\0'):
        if record:
            meta, path = record.split(b'\t', 1)
            mode, kind, oid = meta.decode().split()
            result[path.decode('utf-8', 'surrogateescape')] = (mode, kind, oid)
    return result


def blob(commit, path):
    return git('cat-file', 'blob', tree(commit)[path][2])


def digest(data):
    return hashlib.sha256(data).hexdigest()


def parse_list(raw, schema):
    lines = raw.splitlines(keepends=True)
    if not lines or lines[0] != b'{"format_version":"1"}\n':
        raise ValueError('header')
    seen, active = {}, {}
    entries = []
    for line in lines[1:]:
        if not line.endswith(b'\n') or b'\r' in line or b'\n' in line[:-1]:
            raise ValueError('line ending')
        entry = load(line[:-1])
        if not isinstance(entry, dict) or 'kind' not in entry or not valid(entry, schema):
            raise ValueError('entry schema')
        datetime.date.fromisoformat(entry['date'])
        evidence = entry['evidence_sha256']
        if entry['kind'] == 'promotion':
            if evidence in seen:
                raise ValueError('reused evidence')
            seen[evidence] = entry
            active[evidence] = entry
        else:
            if evidence not in active:
                raise ValueError('inactive withdrawal')
            del active[evidence]
        entries.append(entry)
    if any(n > 64 for n in Counter(e["release"] for e in active.values()).values()):
        raise ValueError("active bound")
    return entries, active


def validate(base, head):
    base = git('rev-parse', '--verify', '--end-of-options', base + '^{commit}').decode().strip()
    head = git('rev-parse', '--verify', '--end-of-options', head + '^{commit}').decode().strip()
    bt, ht = tree(base), tree(head)
    changed = sorted(p for p in bt.keys() | ht.keys() if bt.get(p) != ht.get(p))
    if not any(p.lower() == LIST or p.lower().startswith('named/logs/') for p in changed):
        return []
    problems = []
    def refuse(code, condition):
        if condition and code not in problems:
            problems.append(code)
    refuse('QR13:other_path', any(p != LIST and not p.startswith('named/logs/') for p in changed))
    refuse('QR13:existing_log', any(p.lower().startswith('named/logs/') and p in bt for p in changed))
    added = [p for p in changed if p not in bt]
    refuse('QR14:file_mode', any(ht[p][0] != '100644' for p in added) or LIST not in ht or ht.get(LIST, ('',))[0] != '100644')
    # Object sizes are checked before reading any untrusted blob or parsing any JSON.
    sizes = {p: int(git('cat-file', '-s', ht[p][2])) for p in changed if p in ht and ht[p][1] == 'blob'}
    old_size = int(git('cat-file', '-s', bt[LIST][2]))
    refuse('QR14:line_size', sizes.get(LIST, old_size) - old_size > 4096)
    refuse('QR14:log_size', any(sizes.get(p, 0) > 1048576 for p in added if p.startswith('named/logs/')))
    schemas = {}
    for name in ('named-list', 'promotion-log', 'suite-manifest'):
        schemas[name] = load(blob(base, KIT + 'schema/' + name + '.schema.json'))
        check_keywords(schemas[name])
    if any(p in problems for p in ('QR14:file_mode', 'QR14:line_size', 'QR14:log_size')):
        return problems
    old = blob(base, LIST)
    new = blob(head, LIST) if LIST in ht else b''
    suffix = new[len(old):]
    refuse('QR13:append_one', not new.startswith(old) or not suffix.endswith(b'\n') or suffix.count(b'\n') != 1)
    try:
        parse_list(old, schemas['named-list'])
    except (ValueError, TypeError, KeyError, RecursionError) as error:
        raise ValueError('invalid base list') from error
    try:
        entries, active = parse_list(new, schemas['named-list'])
    except (ValueError, TypeError, KeyError, RecursionError):
        refuse('QR14:list_parse', True)
        return problems
    if not suffix or not entries:
        return problems
    entry = entries[-1]
    logs = [p for p in added if p.startswith('named/logs/')]
    expected = [] if entry['kind'] == 'withdrawal' else ['named/logs/' + entry['evidence_sha256'] + '.json']
    refuse('QR13:log_set', logs != expected or any(p not in added for p in expected))
    if entry['kind'] == 'withdrawal' or any(p not in ht for p in expected):
        return problems
    raw = blob(head, expected[0])
    try:
        log = load(raw)
    except (ValueError, RecursionError):
        refuse('QR14:log_schema', True)
        return problems
    refuse('QR14:log_schema', not valid(log, schemas['promotion-log']))
    counts_disagree = False
    results = log.get('tests', []) if isinstance(log, dict) else []
    if isinstance(results, list):
        for result in results:
            if isinstance(result, dict) and type(result.get('passed_runs')) in (int, Decimal) and type(result.get('runs')) in (int, Decimal):
                count = result['passed_runs']
                counts_disagree |= result.get('result') == 'passed' and count != result.get('runs') or result.get('result') == 'failed' and count >= result['runs']
    refuse('QR14:result_count', counts_disagree)
    if not valid(log, schemas['promotion-log']):
        return problems
    manifest_raw = blob(base, KIT + 'suite/manifest.json')
    manifest = load(manifest_raw)
    if not valid(manifest, schemas['suite-manifest']):
        raise ValueError('invalid base manifest')
    for field in ('tested_paths', 'roles', 'tests'):
        values = [x if isinstance(x, str) else x['role' if field == 'roles' else 'id'] for x in manifest[field]]
        if len(set(values)) != len(values):
            raise ValueError('duplicate base manifest names')
    roles = {x['role']: x['tag_sets'] for x in manifest['roles']}
    if any(x['role'] not in roles for x in manifest['tests']):
        raise ValueError('unknown base manifest role')
    catalog = load(blob(base, KIT + 'census/catalog.json'))
    ids = [x['id'] for x in manifest['tests']]
    actual = [x['id'] for x in log['tests']]
    runs = {x['id']: x['runs'] for x in manifest['tests']}
    refuse('QR14:test_runs', any(x['id'] in runs and x['runs'] != runs[x['id']] for x in log['tests']))
    refuse('QR14:test_missing', any(i not in actual for i in ids))
    refuse('QR14:test_duplicate', len(actual) != len(set(actual)))
    refuse('QR14:test_name', any(i not in ids for i in actual))
    known = [i for i in actual if i in ids]
    refuse('QR14:test_order', known != sorted(known, key=ids.index))
    refuse('QR14:test_result', any(x['result'] != 'passed' for x in log['tests']))
    refuse('QR14:census_name', any(x['operation'] not in {c['operation'] for c in catalog['entries']} for x in log['census_unknown']))
    refuse('QR14:census_unknown', bool(log['census_unknown']))
    refuse('QR14:host', log['host'] != {'os_version': entry['release'], 'os_build': entry['build'], 'arch': entry['arch']})
    refuse('QR14:commit', log['tested_commit'] != entry['tested_commit'])
    refuse('QR14:log_version', log['spec_version'] != entry['spec_version'])
    refuse('QR14:evidence_digest', digest(raw) != entry['evidence_sha256'])
    fields = ('manifest_sha256', 'subject_profile_sha256', 'computation_profile_sha256')
    refuse('QR14:log_digests', any(log[f] != entry[f] for f in fields))
    gate = blob(base, KIT + 'release-gate.md').decode()
    profiles = re.findall(r'\| (?:subject|computation) \|[^\n]*`([0-9a-f]{64})`', gate)
    if len(profiles) != 2:
        raise ValueError('base profile digest table not found')
    refuse('QR14:entry_digests', [entry[f] for f in fields] != [digest(manifest_raw), *profiles])
    refuse('QR14:scale', log['budget_scale'] not in manifest['scales'])
    refuse('QR14:tree_clean', log['tree_clean'] is not True)
    refuse('QR14:roles', not set(roles) <= {b['role'] for b in log['binaries']})
    refuse('QR14:role_name', any(b['role'] not in roles for b in log['binaries']))
    pin = blob(base, '.go-version').decode().strip()
    required = dict(go_version='go' + pin, cgo_enabled='0', goos='darwin', goarch=log['host']['arch'], goarm64='v8.0', gofips140=None, goexperiment=None, gcflags=None, ldflags=None, vcs_revision=log['tested_commit'], vcs_modified=False)
    refuse('QR14:provenance', any(any(b[k] != v for k, v in required.items()) or b['tags'] not in roles.get(b['role'], [b['tags']]) for b in log['binaries']))
    tested = entry['tested_commit']
    try:
        is_commit = git('cat-file', '-t', tested).strip() == b'commit'
        git('merge-base', '--is-ancestor', tested, base)
        ancestor = is_commit
    except subprocess.CalledProcessError:
        ancestor = False
    refuse('QR12:tested_ancestor', not ancestor)
    if not ancestor:
        return problems
    try:
        tt = tree(tested)
    except subprocess.CalledProcessError:
        tt = {}
    def path_entry(commit, path):
        try:
            return git('ls-tree', '--full-tree', '-z', commit, '--', path.rstrip('/'))
        except subprocess.CalledProcessError:
            return b''
    compared = [(path_entry(tested, p), path_entry(base, p)) for p in manifest['tested_paths']]
    refuse('QR12:tested_paths_missing', any(not a or not b for a, b in compared))
    refuse('QR12:tested_paths_changed', any(a != b for a, b in compared))
    req = 'scripts/suite-requirements.txt'
    # Bound the read by the trusted base object, without inventing a format limit.
    requirements_size_ok = req in tt and req in bt and git('cat-file', '-s', tt[req][2]) == git('cat-file', '-s', bt[req][2])
    refuse('QR14:requirements', not requirements_size_ok or log['requirements_sha256'] != digest(blob(tested, req)))
    versions = []
    for p in bt:
        match = re.fullmatch(r'docs/specs/conformance-collection-(\d+)\.(\d+)/KIT.sha256', p)
        if match:
            folder = p.rsplit('/', 1)[0] + '/'
            listed = []
            for line in blob(base, p).decode('utf-8').splitlines():
                record = re.fullmatch(r'[0-9a-f]{64}  (.+)', line)
                if not record:
                    raise ValueError('invalid base kit digest file')
                name = record[1]
                if name.startswith('/') or any(part in ('', '.', '..') for part in name.split('/')):
                    raise ValueError('invalid base kit digest path')
                listed.append(folder + name)
            if all(path in bt for path in listed):
                versions.append(tuple(map(int, match.groups())))
    if not versions:
        raise ValueError('no sealed base collection specification')
    refuse('QR14:spec_version', entry['spec_version'] != '.'.join(map(str, max(versions))))
    prior = [x for x in active.values() if x['evidence_sha256'] != entry['evidence_sha256']]
    refuse('QR14:duplicate_active', any(all(x[k] == entry[k] for k in ('release', 'build', 'tested_commit')) for x in prior))
    return problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--base', required=True)
    parser.add_argument('--head', required=True)
    args = parser.parse_args()
    try:
        problems = validate(args.base, args.head)
    except Exception as error:
        print('promotion check cannot run: ' + str(error), file=sys.stderr)
        return 2
    if problems:
        print('\n'.join(problems))
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
