"""Build judgment-only live case specifications using the independent mirrors.

Run with jsonschema 4.23.0. No collector is used to derive expected values.
"""
import argparse
import copy
from decimal import Decimal
import importlib.util
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
OFFLINE_KIT = ROOT / Path(__file__).with_name("certified-kitpath.txt").read_text().strip()
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
SPECS = ROOT / 'scripts/live-cases'
PROFILES = ROOT / 'scripts/live-profiles'
ASSETS = ROOT / 'testdata/live-subject/assets'


def module(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / (name + '.py'))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


required = module('live_required')
plans = module('stated_plan')
collection = module('migrate-collection-1.5')
ids = required.ids


def write(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')


def validate(value, schema):
    from referencing import Registry, Resource
    schemas = [ids.load(p) for p in (KIT / 'schema').glob('*.json')]
    registry = Registry().with_resources((s['$id'], Resource.from_contents(s)) for s in schemas)
    required.jsonschema.Draft202012Validator(ids.load(KIT / 'schema' / schema), registry=registry).validate(value)


def upgrade_report(report, subject, mode, masks=None):
    """QE23 and QL60: current report format for live and replay grades."""
    collection.upgrade_report(report, subject, mode, masks)
    report['report_version'] = '6'
    report.pop('withdrawn', None)
    report['rules'] = dict(approved=None, reason='unknown_commit', commit='unknown',
        judge=dict(version='1.1', digest='0' * 64),
        conformance=dict(version='2.0', digest='0' * 64),
        steering=dict(version='1.3', digest='0' * 64))
    if isinstance(report.get('refusal'), dict) and report['refusal']['rule'] == 'QL1':
        # QE23: mode/scope validation precedes parsing the approved-rules list.
        report['rules'] = None
    report['offline'] = None
    if report['baseline_standing'] is not None:
        report['baseline_standing'] = 'none'


def pointer(document, path):
    if path == '':
        return document
    if not path.startswith('/'):
        raise ValueError('JSON Patch path must be a JSON pointer')
    for part in path[1:].split('/'):
        part = part.replace('~1', '/').replace('~0', '~')
        document = document[int(part)] if isinstance(document, list) else document[part]
    return document


def patch(document, operations):
    """RFC 6902 operations, including root operations and array insertion."""
    document = copy.deepcopy(document)
    for op in operations:
        kind, path = op['op'], op['path']
        if kind == 'test':
            if ids.canon(pointer(document, path)) != ids.canon(op['value']):
                raise ValueError('JSON Patch test failed: ' + path)
            continue
        value = copy.deepcopy(pointer(document, op['from'])) if kind in ('copy', 'move') else copy.deepcopy(op.get('value'))
        if kind == 'move':
            if path.startswith(op['from'] + '/'):
                raise ValueError('JSON Patch move into descendant')
            document = patch(document, [dict(op='remove', path=op['from'])])
        if kind not in ('add', 'remove', 'replace', 'copy', 'move'):
            raise ValueError('unknown JSON Patch operation: ' + kind)
        if path == '':
            document = None if kind == 'remove' else value
            continue
        parent_path, _, raw = path.rpartition('/')
        parent = pointer(document, parent_path)
        part = raw.replace('~1', '/').replace('~0', '~')
        if isinstance(parent, list):
            index = len(parent) if part == '-' else int(part)
            if index < 0 or index > len(parent):
                raise ValueError('JSON Patch array index outside bounds')
            if kind in ('remove', 'replace'):
                parent[index]  # require an existing element
            if kind == 'remove':
                del parent[index]
            elif kind == 'replace':
                parent[index] = value
            else:
                parent.insert(index, value)
        else:
            if kind in ('remove', 'replace') and part not in parent:
                raise ValueError('JSON Patch path does not exist: ' + path)
            if kind == 'remove':
                del parent[part]
            else:
                parent[part] = value
    return document


def enumerate_spec(spec, mode=None):
    if spec['profile'] not in ('cli', 'mcp'):
        raise ValueError('unknown profile')
    subject = patch(ids.load(PROFILES / (spec['profile'] + '.json')), spec.get('patch', []))
    observations = spec.get('observations', ids.load(PROFILES / (spec['profile'] + '.observations.json')))
    rows, info = required.build_ex(subject, mode or spec['mode'], directory=ASSETS, observations=observations, scope=spec['scope'])
    return subject, rows, info


def outcomes(rows, values):
    selectors = {r['selector'] for r in rows}
    if selectors != set(values):
        raise ValueError('selector mismatch: missing=' + repr(sorted(selectors - set(values))) + ' extra=' + repr(sorted(set(values) - selectors)))
    result = []
    for row in rows:
        value = values[row['selector']]
        if value == '?':
            raise ValueError('undecided outcome: ' + row['selector'])
        if value == 'held':
            value = {'held': True}
        if not isinstance(value, dict) or len(set(value) & {'held', 'not_held', 'not_observed'}) != 1:
            raise ValueError('invalid outcome: ' + row['selector'])
        kind = next(k for k in ('held', 'not_held', 'not_observed') if k in value)
        if kind == 'held' and value[kind] is not True:
            raise ValueError('held must be true: ' + row['selector'])
        if kind == 'not_observed' and 'cause' not in value:
            raise ValueError('not_observed requires cause: ' + row['selector'])
        if set(value) - {kind, 'target_size', 'precondition_observed', 'cause'}:
            raise ValueError('unknown outcome field')
        evaluated = kind == 'held' or (kind == 'not_held' and value[kind] == 'predicate')
        if row['required']['empty_satisfiable'] and evaluated and 'target_size' not in value:
            raise ValueError('QE8 requires target_size: ' + row['selector'])
        if row['required']['asserts_emptiness'] and kind != 'not_observed' and 'precondition_observed' not in value:
            raise ValueError('QE8 requires precondition_observed: ' + row['selector'])
        # QE8 ids belong to the judging check, even when QL56 shares a recording.
        targets = copy.deepcopy(row['targets'])
        invocations = [t for t in targets if t['kind'] == 'invocation']
        for position, target in enumerate(invocations, 1):
            target['id'] = row['id'] + ('#' + str(position) if len(invocations) > 1 else '')
        result.append(dict(check_id=row['id'], outcome=kind,
            reason=value[kind] if kind == 'not_observed' else None,
            failure_kind=value[kind] if kind == 'not_held' else None,
            target_size=value.get('target_size'), precondition_observed=value.get('precondition_observed'),
            tier=row['targets'][0]['tier'], expected=None, observed=None,
            targets=targets, evaluator=dict(kind='deterministic', model=None)))
    return result


def refusal_row(refusal):
    """QL59 rows in table order; plan follows the plan-only rejection point."""
    rows = [
        ('QL58', 'unknown_mode', 64, 'not_determined', False, False),
        ('QL1 QL58', 'mode_usage', 2, 'not_determined', False, False),
        ('QL9 QL10 QL11 QL26', 'live_declarations_missing', 2, 'not_determined', False, False),
        ('QL11', 'key_missing credential_form_mismatch', 2, 'not_determined', False, False),
        ('QL10', 'identity_check', 2, 'not_determined', False, False),
        ('QL4 QL25', 'baseline_set_gone baseline_other_set', 2, 'not_determined', False, False),
        ('QL55', 'recording_unreadable', 2, 'none', False, False),
        ('QL29', 'relay_unusable', 70, 'none', False, False),
        ('QL27', 'approval_declined approval_missing approval_mismatch nonce_unknown nonce_expired nonce_consumed', 2, 'none', True, False),
        ('QL21 QL29', 'copy_changed', 70, 'none', True, False),
        ('QL22', 'real_home_unreadable', 70, 'none', True, False),
        ('QL24', 'recording_location', 2, 'none', True, False),
        ('QL27', 'nonce_consumed', 2, 'none', True, False),
        ('QL29', 'copy_changed', 70, 'none', True, False),
        ('QL29', 'relay_bind', 70, 'none', True, False),
        ('QL10', 'identity_check', 2, 'none', True, True),
        ('QL24 QL55', 'recording_location', 2, 'none', True, True),
    ]
    matches = [r[2:] for r in rows if refusal['rule'] in r[0].split() and refusal['cause'] in r[1].split()]
    if not matches:
        raise ValueError('unknown refusal row')
    occurrence = refusal.get('occurrence')
    if len(matches) > 1:
        if type(occurrence) is not int or not 1 <= occurrence <= len(matches):
            raise ValueError('refusal requires an in-range occurrence')
    elif 'occurrence' in refusal:
        raise ValueError('occurrence is only allowed for duplicate refusal rows')
    return matches[(occurrence or 1) - 1]


def baseline_standing(entries, named_list):
    """QL60: standing is none; preserve the historical withdrawal listing order."""
    active = {r['evidence_sha256'] for r in named_list if r.get('kind') == 'promotion'}
    active -= {r['evidence_sha256'] for r in named_list if r.get('kind') == 'withdrawal'}
    withdrawn = []
    for key in sorted(entries):
        entry = entries[key]
        if not isinstance(entry, dict) or entry['standing'] != 'named':
            continue
        promotions = [p['evidence_sha256'] for p in entry['promotions']]
        if not any(p in active for p in promotions):
            withdrawn.extend(p for p in promotions if p not in withdrawn)
    return dict(entries=entries, overall='none', withdrawn=withdrawn)


def recording_digest(name):
    if not name or name == 'twin' or Path(name).name != name:
        raise ValueError('baseline requires a set under recordings/, never twin')
    value = (OFFLINE_KIT / 'recordings' / name / 'COMPLETE').read_text().strip()
    if not re.fullmatch('[0-9a-f]{64}', value):
        raise ValueError('invalid recording digest')
    return value


def measured_baseline(document, output):
    """Judge §2: only measured plain checks have stored entries."""
    tiers = {e['check_id']: e['tier'] for e in document['evidence']}
    dimensions = {r['id']: r['dimension'] for r in document['required']}
    return dict(entries=[dict(check_id=r['id'], kind='plain', dimension=dimensions[r['id']],
        result='held' if r['result'] in ('held_crediting', 'held_non_crediting') else 'failed',
        rulebook_version=output['rulebook_version'], tier=tiers[r['id']], condition=None, k=None, n=None)
        for r in output['checks'] if r['result'] in ('held_crediting', 'held_non_crediting', 'failed', 'failed_expected')])


def make_baseline(spec, subject, rows, document, binary, destination, mapping):
    pairing = spec.get('baseline')
    if pairing is None:
        return None
    if '_baseline_file' in spec:
        result = copy.deepcopy(spec['_baseline_file'])
        validate(result, 'baseline.schema.json')
        return result
    kind = pairing['kind']
    preimages = {}
    live_preimages = {}
    if kind == 'offline':
        # A synthetic previous offline measurement: its id cannot match a live id.
        pre = dict(scheme='pql-check-id-1', probe='byte_bound', runbook=None, step=None,
            index=None, earlier=[], dimension='bounding', predicate=None, path=None,
            words=['list'], offline_args=['--offline'], env={}, budget_seconds=30,
            seed='0' * 64, store='data.json', bookkeeping=[], parameters=dict(bound=4096), expected=None)
        key = ids.check_id(pre)
        preimages[key] = pre
        baseline = dict(entries=[dict(check_id=key, kind='plain', dimension='bounding', result='held',
            rulebook_version='1.0', tier='scripted', condition=None, k=None, n=None)])
        standings = {key: dict(standing='flagged', os_version=None, os_build=None, arch=None, promotions=[])}
        lane = 'offline'
    elif kind == 'live':
        source = Path(pairing['from']).stem
        if source not in mapping:
            raise ValueError('unallocated baseline source: ' + source)
        directory = destination / mapping[source]['case']
        case = ids.load(directory / 'case.json')
        if case['kind'] != 'judge-checked' or case['input']['mode'] != 'live':
            raise ValueError('baseline source must have a live record')
        subject = ids.load(directory / 'subject.json')
        source_document = ids.load(directory / 'input.json')
        baseline = measured_baseline(source_document, case['expect']['judge_output'])
        live_preimages = ids.load(directory / 'preimages.json')
        summary = case['expect']['report']['live']
        standings = {e['check_id']: dict(standing='none', grade_id=summary['grade_id'],
            recording_digest=summary['summary']['recording_digest']) for e in baseline['entries']}
        lane = 'live'
    elif kind in ('replay_same', 'replay_other'):
        if spec['mode'] != 'replay':
            raise ValueError('replay baseline requires replay mode')
        own = recording_digest(spec.get('recording'))
        digest = own if kind == 'replay_same' else recording_digest(pairing['set'])
        if kind == 'replay_other' and digest == own:
            raise ValueError('replay_other requires another set')
        baseline = measured_baseline(document, judge(binary, document))
        live_preimages = {r['id']: r['preimage'] for r in rows}
        standings = {e['check_id']: dict(standing='none', grade_id=None, recording_digest=None)
                     for e in baseline['entries']}
        lane = 'replay/' + digest
    else:
        raise ValueError('unknown baseline kind')
    keys = {e['check_id'] for e in baseline['entries']}
    result = dict(baseline_version='1.5', spec_version='1.5', rulebook_version='1.0',
        subject_file_digest=hashlib.sha256((json.dumps(subject, indent=2, ensure_ascii=False) + '\n').encode()).hexdigest(), subject_file_path='subject.json', created_at='2026-12-03T00:00:00Z',
        baseline=baseline, standings=standings, lane=lane,
        preimages={k: v for k, v in preimages.items() if k in keys},
        live_preimages={k: v for k, v in live_preimages.items() if k in keys})
    validate(result, 'baseline.schema.json')
    return result


def check_spec(spec):
    if spec['refusal'] or spec.get('rejected_subject_file'):
        subject = patch(ids.load(PROFILES / (spec['profile'] + '.json')), spec.get('patch', []))
        rows, info = [], None
    else:
        subject, rows, info = enumerate_spec(spec)
    if spec['form'] not in ids.load(OFFLINE_KIT / 'subjects/live-forms.json'):
        raise ValueError('unknown live form: ' + spec['form'])
    if 'LIVE_SUBJECT_ACCOUNT_HOME' in subject.get('live', {}).get('env', {}):
        raise ValueError('LIVE_SUBJECT_ACCOUNT_HOME belongs in the account-home seam, not live.env')
    # QL12 defines store_only_args only for a read command and rejects the file
    # that gives it on a writer, an empty list included; only a case built to
    # show that rejection may carry one.
    commands = subject.get('live', {}).get('commands', [])
    writers = [c['words'] for c in (commands if isinstance(commands, list) else [])
               if isinstance(c, dict) and c.get('remote_effect') == 'writes' and c.get('store_only_args') is not None]
    if writers and spec.get('rejected_subject_file') != 'QL12':
        raise ValueError('QL12 rejects store_only_args on a writer: ' + repr(writers))
    evidence =[] if spec.get('plan_only') or spec['refusal'] or spec.get('rejected_subject_file') else outcomes(rows, spec['outcomes'])
    if spec['refusal']:
        refusal_row(spec['refusal'])
    nonheld = {r['selector'] for r, e in zip(rows, evidence) if e['outcome'] != 'held'}
    if spec['named'] is not None and spec['named'] not in nonheld:
        raise ValueError('named must select a non-held check')
    schema = ids.load(KIT / 'schema/case.schema.json')['properties']['covers']
    required.jsonschema.Draft202012Validator(schema).validate(spec['covers'])
    if not (ROOT / 'testdata/fake-api' / (spec['fixture'] + '.json')).is_file():
        raise ValueError('unknown fixture')
    switches = ids.load(ROOT / 'testdata/fake-api/switches.json')
    if any(not isinstance(s, dict) and s not in switches for s in spec['switches']):
        raise ValueError('unknown switch')
    if not spec.get('rejected_subject_file') and not spec.get('plan_only') and not spec['refusal'] and spec['replay'] != 'same':
        if spec['replay']['exempt'] not in ('timing', 'unusable', 'diverging', 'masked_part'):
            raise ValueError('unknown QT6 replay exemption')
        _, replay_rows, _ = enumerate_spec(spec, 'replay')
        outcomes(replay_rows, spec['replay']['outcomes'])
    if spec.get('plan_only') and spec['mode'] != 'live':
        raise ValueError('plan_only requires live mode')
    if spec.get('unset') and (spec['mode'] != 'live' or spec.get('plan_only')):
        raise ValueError('unset requires a live grade')
    if spec.get('rejected_subject_file'):
        if spec['refusal'] or spec.get('plan_only') or spec['baseline'] or spec['twin']:
            raise ValueError('rejected_subject_file cannot have refusal, plan, baseline or twin')
        if spec['rejected_subject_file'] not in spec['rules']:
            raise ValueError('rejected_subject_file must name a rejecting clause in rules')
    return subject, rows, evidence, info


def rules_of(spec, subject, rows):
    """The rules a case cites: its specification's, then QE25 (every live case lists what a
    verdict covers) and, for a case with the hint check, QL66."""
    rules = list(spec['rules'])
    for rule in ['QE25'] + (['QL66'] if any(r['preimage'].get('probe') == 'hints' for r in rows) else []):
        if rule not in rules:
            rules.append(rule)
    return rules


def hint_row(spec):
    """QL66's numbered row the hint check's outcome shows."""
    value = spec['outcomes'].get('mcp/hints')
    if value == 'held' or (isinstance(value, dict) and value.get('held') is True):
        return 'row:QL66.3'
    if isinstance(value, dict) and value.get('not_held') == 'predicate':
        return 'row:QL66.2'
    if isinstance(value, dict) and value.get('cause') == 'listing_incomplete':
        return 'row:QL66.1'
    return None


def outcome_causes(spec):
    return {'cause:' + value['cause'] for value in spec['outcomes'].values()
            if isinstance(value, dict) and value.get('not_observed') and value.get('cause')}


def covers(spec, rows=()):
    """QT6: outcomes prove covered branches; timing and chain facts are authored."""
    tags = {tag for tag in spec['covers']
            if not tag.startswith('cause:') or tag in outcome_causes(spec)}
    if any(r['preimage'].get('probe') == 'hints' for r in rows):
        tags.add('family:mcp:hints')
        tags.add(hint_row(spec))
    tags.discard(None)
    tags = {t for t in tags if not t.startswith('refusal:')}
    if spec.get('plan_only'):
        tags.add('refusal:plan_only')
    elif spec['refusal']:
        refusal_row(spec['refusal'])
        cause = spec['refusal']['cause']
        suffix = ':' + str(spec['refusal'].get('occurrence', 1)) if cause in (
            'identity_check', 'nonce_consumed', 'copy_changed', 'recording_location') else ''
        tags.add('refusal:' + cause + suffix)
    for value in spec['outcomes'].values():
        if not isinstance(value, dict):
            continue
        cause = value.get('cause')
        if cause in ('remote_failed', 'remote_refused', 'derived_credential_refused'):
            tags.add('term:covered_exchange:remote')
        elif cause == 'remote_state_differs':
            tags.add('term:covered_exchange:4xx')
        # bypass alone does not prove an off-origin redirect (QL35 also uses it).
    result = sorted(tags)
    required.jsonschema.Draft202012Validator(
        ids.load(KIT / 'schema/case.schema.json')['properties']['covers']).validate(result)
    return result


def scaffold(profile, operations=None):
    spec = dict(profile=profile, patch=operations or [], form='known_good', fixture='default', switches=[], seams=[],
        request='grade', scope=['conformance'], mode='live', approval='digest', baseline=None,
        rules=[], covers=[], named=None, twin=None, observations=ids.load(PROFILES / (profile + '.observations.json')),
        outcomes={}, observed=dict(calls=[], exchanges=[], refusals=[], refusals_not_kept=0, complete=True, behaviours={}),
        refusal=None, ends_early=False, replay='same', notes=[])
    _, rows, _ = enumerate_spec(spec)
    spec['outcomes'] = {r['selector']: '?' for r in rows}
    return spec


def invocation_keys(subject, rows, observations):
    """QL43 family order and QL56 keys; checks sharing a run share a key."""
    keys = []
    counts = {}
    def probe(family, probe, words):
        identity = ids.canon([family, probe, words])
        counts[identity] = counts.get(identity, 0) + 1
        keys.append(dict(kind='probe', family=family, probe=probe, words=words, occurrence=counts[identity]))
    mcp = subject['live']['mcp']
    start = None
    tool_position = 0
    steps = set()
    authored_words = [r['preimage']['invocation'].get('words', []) for r in rows
                      if r['family'] is None and r['preimage']['invocation']]
    once = {tuple(c['words']) for c in subject['live']['commands'] if c['remote_safe'] == 'once'}
    shared = {words for words in once
              if any(w[:len(words)] == list(words) for w in authored_words)}
    for row in rows:
        f, p, pre = row['family'], row['probe'], row['preimage']
        inv = pre['invocation']
        if f == 'discovery':
            for words in observations['help_walk']:
                probe(f, p, words)
        elif f == 'key_leak':
            continue
        elif f == 'mcp':
            if p == 'start':
                start = dict(kind='server_start', runbook=None, family='mcp', occurrence=1)
                keys.append(start)
            elif p in ('listing', 'bounding', 'hints'):
                continue
            elif p == 'forced_budget':
                budget = mcp['output_budget']
                for i in range(1, 4):
                    forced = dict(kind='server_start', runbook=None, family='mcp', occurrence=i + 1)
                    keys.append(forced)
                    args = copy.deepcopy(budget['arguments'])
                    setting = budget['setting']
                    if 'argument' in setting:
                        if i == 2:
                            args[setting['argument']] = 1024 if budget['unit'] == 'bytes' else 2
                    keys.append(dict(kind='tool_call', start=forced, tool=budget['tool'], arguments=args, position=1))
            else:
                tool_position += 1
                args = inv['arguments'][-1] if p == 'recovers' else inv['arguments']
                keys.append(dict(kind='tool_call', start=start, tool=inv['tool'], arguments=args, position=tool_position))
        elif f == 'sync':
            sync = subject['live']['sync']
            words = sync['command'] if p == 'run' else None
            if p in ('list', 'completeness'):
                if p == 'completeness':
                    continue
                words = sync['list']['words'] + sync['list']['store_only_args']
            elif p in ('search', 'nonsense'):
                # QL53 derives query text from the sampled record field.
                fixture = observations.get('search_queries')
                if fixture is None:
                    records = ids.load(ROOT / 'testdata/fake-api/default.json')['resources'][0]['records']
                    fixture = [next(r['name'] for r in records if r['id'] == key) for key in observations['search_samples']]
                queries = fixture if p == 'search' else ['zq-pql-no-such-record-7b3e']
                for query in queries:
                    probe(f, p, sync['search']['words'] + sync['search']['store_only_args'] + [sync['search']['query']['flag'] + '=' + query])
                continue
            elif p == 'count':
                words = sync['count']['words'] + sync['count']['store_only_args']
            elif p == 'enumeration':
                for when in ('before', 'after'):
                    keys.append(dict(kind='enumeration', when=when, page=1))
                continue
            if words is not None:
                probe(f, p, words)
        elif f is None:
            identity = (pre['runbook'], pre['step'])
            if identity in steps:
                continue
            steps.add(identity)
            runbooks = subject['runbooks'] + subject['live']['runbooks']
            rb = next(r for r in runbooks if r['name'] == pre['runbook'])
            pos = next(i for i, s in enumerate(rb['steps'], 1) if s['name'] == pre['step'])
            if 'words' in inv:
                keys.append(dict(kind='step', runbook=identity[0], step=identity[1], position=pos,
                    words=inv['words'] + inv['args'], env=sorted(subject['live']['env'])))
            else:
                server = dict(kind='server_start', runbook=identity[0], family=None, occurrence=1)
                if server not in keys:
                    keys.append(server)
                keys.append(dict(kind='tool_call', start=server, tool=inv['tool'], arguments=inv['arguments'], position=pos))
        elif inv is not None:
            words = inv['words'] + inv['args']
            if tuple(inv['words']) in once and f in ('bare', 'byte_bound', 'exit_codes', 'store_unchanged'):
                identity = tuple(inv['words'])
                if identity in shared:
                    continue
                shared.add(identity)
            for _ in range(2 if f == 'determinism' else 1):
                probe(f, p, words)
    return keys


# --- QE25, QL60: what is listed ------------------------------------------------------------

ROW_FAMILIES = required.ROW_FAMILIES
FAMILY_ORDER = ['discovery', 'bare', 'byte_bound', 'exit_codes', 'store_unchanged', 'determinism',
                'source_label', 'error_path', 'mcp', 'sync', 'key_leak', 'exclusion']
# What the synthetic conformance MCP server lists, by form (testdata/live-subject/README.md):
# every tool, with no hint at all, except one form that leaves search_items out.
LISTING_OMITS = {'mcp_listing_missing': {'search_items'}}


def is_object(value):
    return isinstance(value, dict) and 'placeholder' not in value


def declared_entries(subject):
    """QE25: the file's order, commands before tools."""
    live = subject['live']
    entries = [dict(words=c['words']) for c in live['commands']]
    if is_object(live['mcp']):
        entries += [dict(tool=t['name']) for t in live['mcp']['tools']]
    return entries


def entry_of(subject, invocation, declared=False):
    """The declared entry an invocation is of: a tool, or the longest declared command whose
    words begin the invocation's words (QL12)."""
    if invocation is None:
        return None
    if 'tool' in invocation:
        return dict(tool=invocation['tool'])
    words = invocation['words']
    known = [c['words'] for c in subject['live']['commands']]
    if declared:
        known += [c['words'] for c in subject['commands'] if c['words'] not in known]
    matches = [w for w in known if words[:len(w)] == w]
    return dict(words=max(matches, key=len)) if matches else None


def owner_of(subject, entry):
    """The object that holds an entry's `rows` (QS13): a command of the offline section, or a tool."""
    if 'tool' in entry:
        return next(t for t in subject['live']['mcp']['tools'] if t['name'] == entry['tool'])
    return next((c for c in subject['commands'] if c['words'] == entry['words']), {})


def unused_reason(subject, command, scope=()):
    """QE25: the first reason, in the order the table gives them, why no run uses a `store` description."""
    live = subject['live']
    entries = {tuple(c['words']): c for c in live['commands']}
    mine = entries.get(tuple(command['words']))
    sync = live['sync']
    sync_entry = entries.get(tuple(sync['command'])) if isinstance(sync, dict) and isinstance(sync.get('command'), list) else None
    if any('placeholder' in json.dumps(e) for e in (mine, sync_entry if isinstance(sync, dict) else None) if e is not None) \
            or (isinstance(sync, dict) and 'placeholder' in sync) or (isinstance(sync, dict) and 'placeholder' in json.dumps(sync.get('command'))):
        return 'placeholder'
    if any(isinstance(e, dict) and e.get('must_not_run') for e in (mine, sync_entry)):
        return 'excluded'
    if command.get('class') == 'destructive' and 'destructive' not in scope:
        return 'out_of_scope'
    if sync == 'none':
        return 'no_sync'
    return 'no_store_label'


def rows_listed(subject, rows, scope, counts):
    """QE25 Rows, QP22, QP23: over the commands and tools of which at least one check QP23
    names, in the required set, reads a run. `counts` maps a selector to the rows counted in
    each run the check reads: a number, `cut` or `unreadable`."""
    if list(scope) == ['steering']:
        return None
    read = []
    readers = {}
    for row in rows:
        pre = row['preimage']
        family = pre.get('family')
        named = family in ROW_FAMILIES or (family == 'mcp' and pre['probe'] in ('call', 'bounding'))
        entry = entry_of(subject, pre['invocation'], declared=True) if named else None
        if entry is None:
            continue
        key = ids.canon(entry)
        if entry not in read:
            read.append(entry)
        readers.setdefault(key, []).append(row)
    order = [dict(words=c['words']) for c in subject['commands']] + declared_entries(subject)
    read.sort(key=order.index)
    result = dict(read=len(read), unproven=[], none=[], may_be_empty=[], locations=[], unused=[])
    for entry in read:
        declared = owner_of(subject, entry).get('rows')
        if declared == 'none':
            result['none'].append(entry)
            continue
        governing = {}
        for row in sorted(readers[ids.canon(entry)], key=lambda r: r['id']):
            pre = row['preimage']
            name = 'store' if pre.get('family') == 'source_label' and pre.get('probe') == 'store' and isinstance(declared, dict) and 'store' in declared else 'live'
            if isinstance(declared, dict) and name in declared:
                governing.setdefault(name, []).append(row)
        if not governing:
            result['unproven'].append(entry)
            continue
        for name in ('live', 'store'):
            if name not in governing:
                continue
            description = declared[name]
            reason = description.get('may_be_empty', declared['may_be_empty'])
            if reason is not None:
                result['may_be_empty'].append(dict(entry=entry, reason=reason, description=name, inherited='may_be_empty' not in description))
            result['locations'].append(dict(entry=entry, location=description, counts=[
                dict(check_id=row['id'], run=run, rows=value)
                for row in governing[name] for run, value in enumerate(counts.get(row['selector'], []), 1)], description=name))
    for command in subject['commands']:
        declared = command.get('rows')
        if isinstance(declared, dict) and 'store' in declared:
            used = any(r['preimage'].get('family') == 'source_label' and r['preimage'].get('probe') == 'store'
                       and entry_of(subject, r['preimage']['invocation'], declared=True) == dict(words=command['words']) for r in rows)
            if not used:
                reason = unused_reason(subject, command, scope)
                result['unused'].append(dict(entry=dict(words=command['words']), reason=reason))
    return result


MARK_ACTIONS = dict(not_held='This check was also red in the live grade.',
                    other='A response this check depends on holds a mask, which may be the cause. A live grade settles it.')


def exchange_name(key, method, position, ordinal):
    """QL40, §12: the RFC 8785 form of `key`, `method`, `ordinal` and `position`."""
    return json.dumps(dict(key=key, method=method, ordinal=ordinal, position=position), sort_keys=True,
                      separators=(',', ':'), ensure_ascii=False)


def listed_masks(spec, rows):
    """QL70, QE25: what a replay's guard decided and what it marked, as the spec states them."""
    declared = spec.get('masks')
    if declared is None:
        return None
    ids_by_selector = {r['selector']: r['id'] for r in rows}
    result = dict(guarded=[], marked=[])
    for kind in ('guarded', 'marked'):
        for item in declared.get(kind, []):
            entry = dict(check_id=ids_by_selector[item['check']], exchange=exchange_name(**item['exchange']),
                         live_outcome=item['live_outcome'])
            if kind == 'marked':
                entry['next_action'] = MARK_ACTIONS['not_held' if item['live_outcome'] == 'not_held' else 'other']
            result[kind].append(entry)
    result['guarded'].sort(key=lambda e: e['check_id'])
    result['marked'].sort(key=lambda e: e['check_id'])
    return result


def ran_count(subject, keys, preimages=(), not_run=()):
    """QE25 Exclusions `ran`: the entries of `live.commands` and `live.mcp.tools` the grade ran at
    least once other than for help (QL44): every invocation key of QL56 but discovery's help runs
    counts as a run of the entry it is of. When a grade's relay ended or its recording could not
    be used, only an entry that a check outside `not_run` judges counts."""
    if not_run:
        ran = []
        for pre, check_id in preimages:
            if check_id in not_run or pre.get('family') in (None, 'discovery', 'key_leak') and not pre.get('invocation'):
                continue
            if pre.get('family') == 'discovery':
                continue
            if pre.get('family') == 'sync':
                # The command a sync check runs: `run` the sync, `list` and `completeness` and
                # `enumeration` the list, `search` and `nonsense` the search, `count` the count.
                sync = subject['live']['sync']
                name = {'run': 'command', 'list': 'list', 'completeness': 'list', 'enumeration': 'list',
                        'search': 'search', 'nonsense': 'search', 'count': 'count'}[pre['probe']]
                words = sync['command'] if name == 'command' else sync[name]['words']
                entries = [entry_of(subject, dict(words=words))]
            else:
                entries = [entry_of(subject, pre['invocation'])]
            for entry in entries:
                if entry is not None and entry not in ran:
                    ran.append(entry)
        return len(ran)
    ran = []
    for key in keys:
        if key['kind'] == 'probe' and key.get('family') == 'discovery':
            continue
        if key['kind'] in ('probe', 'step') and 'words' in key:
            entry = entry_of(subject, dict(words=key['words']))
        elif key['kind'] == 'tool_call':
            entry = dict(tool=key['tool'])
        else:
            continue
        if entry is not None and entry not in ran:
            ran.append(entry)
    return len(ran)


# QE25 orders removed checks by QL43's table, including its separate multi-probe rows.
EXCLUSION_CHECK_ORDER = {pair: index for index, pair in enumerate([
    ('discovery', None), ('bare', None), ('byte_bound', None), ('exit_codes', None),
    ('store_unchanged', None), ('determinism', None), ('source_label', 'remote'),
    ('source_label', 'store'), ('error_path', 'key_unset'), ('error_path', 'canary_bad_key'),
    ('error_path', 'injected_429'), ('error_path', 'injected_5xx'), ('error_path', 'closed_port'),
    ('mcp', 'start'), ('mcp', 'listing'), ('mcp', 'hints'), ('mcp', 'call'), ('mcp', 'invalid'),
    ('mcp', 'recovers'), ('mcp', 'bounding'), ('mcp', 'forced_budget'), ('sync', 'run'),
    ('sync', 'list'), ('sync', 'search'), ('sync', 'nonsense'), ('sync', 'count'),
    ('sync', 'completeness'), ('sync', 'enumeration'), ('key_leak', None), ('exclusion', 'gap')])}


def exclusions_listed(subject, info, keys, preimages=(), not_run=()):
    """QE25 Exclusions: each entry that declares `must_not_run` with its reason and what it
    removed (QL67), the counts, each gap (QL68) and each destructive tool the scope leaves out."""
    entries = []
    for entry in info['declared']:
        owner = owner_of_live(subject, entry)
        if not owner.get('must_not_run'):
            continue
        mine = [r for r in info['removed'] if entry in [required.key_of(e) for e in r['entries']]]
        mine.sort(key=lambda r: EXCLUSION_CHECK_ORDER.get((r['family'], r['probe']), len(EXCLUSION_CHECK_ORDER)))
        entries.append(dict(entry=entry, reason=owner['must_not_run'],
                            checks=[dict(family=r['family'], probe=r['probe'], dimension=r['dimension']) for r in mine if r['runbook'] is None],
                            runbooks=sorted({r['runbook'] for r in mine if r['runbook'] is not None}, key=[
                                b['name'] for b in subject['runbooks'] + subject['live']['runbooks']].index)))
    return dict(declared=len(info['declared']), ran=ran_count(subject, keys, preimages, not_run), entries=entries,
                gaps=info['gaps'], destructive_tools=info['destructive_tools'])


def owner_of_live(subject, entry):
    live = subject['live']
    if 'tool' in entry:
        return next(t for t in live['mcp']['tools'] if t['name'] == entry['tool'])
    return next(c for c in live['commands'] if c['words'] == entry['words'])


def hints_listed(subject, form, facts):
    """QE25 Hints, QL66: for each declared tool the listing named, in the file's order, what the
    file declares, the two hints of its first entry, and whether any of its entries contradicts.
    `facts` maps a tool to its listed entries' hints, each `true`, `false`, `missing` or
    `malformed`; with none given the synthetic server listed no hint at all."""
    tools = subject['live']['mcp']['tools']
    if facts is None:
        omitted = LISTING_OMITS.get(form, set())
        facts = {t['name']: [dict(read_only='missing', destructive='missing')] for t in tools if t['name'] not in omitted}
    listed = [t for t in tools if t['name'] in facts]
    rows = []
    for t in listed:
        first = facts[t['name']][0]
        contradicts = any((t['remote_effect'] == 'writes' and e['read_only'] is True)
                          or (t.get('destructive') is True and e['destructive'] is False) for e in facts[t['name']])
        rows.append(dict(tool=t['name'], remote_effect='placeholder' if isinstance(t['remote_effect'], dict) else t['remote_effect'], destructive=t.get('destructive'),
                         read_only_hint=first['read_only'], destructive_hint=first['destructive'], contradicts=contradicts))
    return dict(writers_compared=sum(t['remote_effect'] == 'writes' for t in listed),
                destructive_compared=sum(t.get('destructive') is True for t in listed), tools=rows)


def listed_object(subject, spec, rows, info, keys, evidence, preimage_pairs, scope, observed=None):
    """QE25 for a live or replay grade; `probes` and `refusals` are `null` there."""
    observed = observed or spec.get('observed', {})
    # A check whose invocation never started or never ran again has no run of its own: a
    # placeholder left in the entry, a private copy that changed or a relay that ended, a
    # recording that cannot be used, a server that ended, or an earlier step that failed. A
    # `harness_fault` with any other cause, such as `exchange_bound`, is of a run that was made.
    causes = {r['id']: spec['outcomes'][r['selector']].get('cause') for r in rows
              if isinstance(spec['outcomes'].get(r['selector']), dict)}
    not_run = {e['check_id'] for e in evidence if e['outcome'] == 'not_observed'
               and (e['reason'] in ('placeholder_unfilled', 'earlier_step_failed')
                    or e['reason'] == 'harness_fault' and not causes.get(e['check_id']))}
    not_run |= {i for i, c in causes.items() if c in ('relay_fault', 'recording_unusable', 'placeholder_unfilled', 'mcp_server_ended')}
    hints = None
    if is_object(subject['live']['mcp']) and 'conformance' in scope and observed.get('hints') != 'none_listed':
        hints = hints_listed(subject, spec['form'], observed.get('hints'))
    return dict(probes=None, refusals=None, rows=rows_listed(subject, rows, scope, observed.get('rows', {})),
                hints=hints, exclusions=exclusions_listed(subject, info, keys, preimage_pairs, not_run))


def judge(binary, document):
    result = subprocess.run([str(binary), 'judge'], input=ids.canon(document), text=True, capture_output=True, check=False)
    if result.returncode not in (0, 1, 2, 3, 4, 5, 6):
        raise ValueError('judge failed: ' + result.stderr)
    output = json.loads(result.stdout)
    if output['outcome'] != 'verdict':
        raise ValueError('judge rejected builder input: ' + result.stdout)
    return output


def behaviour_counts(subject, rows, results, observed_tags):
    """QL50 placement and qualifying counts; observed tags mark own 401/403s."""
    if not isinstance(observed_tags, dict) or set(observed_tags) - {r['selector'] for r in rows}:
        raise ValueError('behaviour tags must map known selectors')
    buckets = {name: dict(behaviour=name, qualifying=0, judged=0)
        for name in ('response_handling', 'sync', 'mcp', 'auth_and_errors')}
    for row in rows:
        if not row['required']['crediting']:
            continue
        f, p, pre = row['family'], row['probe'], row['preimage']
        tag = observed_tags.get(row['selector'])
        if tag is not None:
            if tag != 'auth_and_errors':
                raise ValueError('only an own 401/403 overrides a behaviour tag')
            qualifies = True
        elif f == 'sync' or (f is None and row['dimension'] == 'idempotency'):
            tag = 'sync'
            qualifies = f is None or p in ('list', 'search', 'nonsense', 'count', 'completeness', 'enumeration')
        elif f == 'mcp' or (pre['invocation'] and 'tool' in pre['invocation']):
            tag = 'mcp'
            tools = subject['live']['mcp']['tools']
            qualifies = f == 'mcp' and p == 'call' and next(t for t in tools if t['name'] == pre['invocation']['tool'])['calls']['min'] >= 1
        elif f == 'error_path':
            tag, qualifies = 'auth_and_errors', p == 'canary_bad_key'
        else:
            tag = 'response_handling'
            qualifies = bool(pre['expected'] and pre['expected'].get('reads'))
        if qualifies:
            buckets[tag]['qualifying'] += 1
            buckets[tag]['judged'] += results[row['id']]['result'] != 'unobserved'
    return [bucket for bucket in buckets.values() if bucket['qualifying']]


GENERATED_FILES = {'case.json', 'subject.json', 'input.json', 'preimages.json', 'plan.json', 'baseline.json'}


def prune_case(directory, keep):
    """Remove only this builder's obsolete files; foreign files fail closed."""
    if not directory.exists():
        return
    entries = list(directory.iterdir())
    if any(p.name not in GENERATED_FILES or not p.is_file() or p.is_symlink() for p in entries):
        raise ValueError('foreign file in generated case: ' + directory.name)
    for path in entries:
        if path.name not in keep:
            path.unlink()
    if not keep:
        directory.rmdir()


def assemble_assets(directory, subject):
    """QT6: copy declared live assets to their subject-relative locations."""
    paths = []
    if isinstance(subject.get('seed'), str):
        paths.append(subject['seed'])
    def gather(node):
        if isinstance(node, dict):
            for name, value in node.items():
                if name in ('computation', 'seed_records') and isinstance(value, dict):
                    argv = value.get('argv', [])
                    if argv and not Path(argv[0]).is_absolute():
                        paths.append(argv[0])
                gather(value)
        elif isinstance(node, list):
            for value in node:
                gather(value)
    gather(subject)
    for name in sorted(set(paths)):
        relative = Path(name)
        if relative.is_absolute() or '..' in relative.parts:
            raise ValueError('asset path must stay inside assembly')
        source = ASSETS / relative
        if source.is_dir():
            ids.seed(source)  # Reject links and special files before copying.
            shutil.copytree(source, directory / relative, dirs_exist_ok=True)
        else:
            if source.is_symlink() or not source.is_file():
                raise ValueError('asset is not a regular file')
            (directory / relative).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(source, directory / relative)


def stated_plan(subject_path, spec, binary):
    with tempfile.TemporaryDirectory(prefix='pql-live-assembly-') as temporary:
        directory = Path(temporary)
        assembled = directory / 'subject.json'
        shutil.copy2(subject_path, assembled)
        assemble_assets(directory, ids.load(subject_path))
        plan = plans.build(assembled, request=spec['request'], scope=spec['scope'], nonce='0' * 32,
            binary=binary, relay=binary)
    for name in ('binary', 'relay'):
        plan['digests'][name] = '0' * 64
    subject = ids.load(subject_path)
    if isinstance(subject['live']['mcp'], dict) and subject['live']['mcp']['executable']:
        plan['digests']['mcp_executable'] = '0' * 64
    return plan


def build_derivation(spec, case_id, binary, directory, subject):
    refusal = spec['refusal']
    rejected = spec.get('rejected_subject_file')
    code, standing, has_plan, identity_sent = ((2, 'not_determined', False, False) if rejected else
        refusal_row(refusal) if refusal else (6, 'none', True, False))
    has_plan = has_plan and spec['mode'] == 'live'
    refusal = {k: refusal[k] for k in ('rule', 'cause')} if refusal else None
    plan = stated_plan(directory / 'subject.json', spec, binary) if has_plan else None
    if plan:
        write(directory / 'plan.json', plan)
    summary = dict(plan=dict(digest='0' * 64, **plan['totals']), recording_digest=None,
        complete=False, families=[], authored=dict(judged=0, not_measured=0), behaviours=[],
        exchanges=[], refusals=[], refusals_not_kept=0, cost_report=None) if plan else None
    if identity_sent and summary:
        summary['cost_report'] = dict(calls=[dict(target=dict(engine='identity_check'), calls=1, cost='0')],
            total_calls=1, total_cost='0', overruns=[], bypass_counted=False)
    report = dict(report_version='4', host='not_determined' if standing == 'not_determined' else dict(os_version=None, os_build=None, arch=None), standing=standing, baseline_standing=None,
        withdrawn=[], mode=spec['mode'], live=dict(grade_id=None, summary=summary) if plan else None, refusal=refusal)
    if spec['mode'] == 'live' and 'steering' in spec['scope'] and plan is None:
        report['steering'] = None
    # QL60, QE3, QE25: `listed` is `null` in a run refused before the required set is fixed. The
    # set is fixed before the host facts are read, so it is an object from that row of QL59 on.
    after = bool(plan) or standing == 'none'
    report['listed'] = None
    rows = []
    if after:
        _, rows, info = enumerate_spec(spec)
        report['listed'] = listed_object(subject, dict(spec, outcomes={}), rows, info, [], [], [(r['preimage'], r['id']) for r in rows],
                                         spec['scope'], observed=dict(hints='none_listed'))
    upgrade_report(report, subject, spec['mode'], masks=listed_masks(spec, rows) if rows else None)
    live = dict(fixture=spec['fixture'], switches=spec['switches'], plan='plan.json' if plan else None,
        approval=spec['approval'] if plan else 'not_needed', recording=spec.get('recording') if spec['mode'] == 'replay' else None,
        replay_twin=None, seams=([dict(name='origin-map', value=subject['live']['origin'] + '=127.0.0.1:0')]
            if spec['mode'] == 'live' and isinstance(subject.get('live', {}).get('origin'), str) else []) + spec['seams'])
    for field in ('plan_only', 'unset'):
        if spec.get(field):
            live[field] = spec[field]
    case = dict(id=case_id, rules=rules_of(spec, subject, []), kind='derivation-only',
        expect=dict(exit_code=code, rule=rejected or (refusal['rule'] if refusal else 'QL26'), report=report), twin=None,
        input=dict(subject_file='subject.json', request=spec['request'], scope=spec['scope'], form=spec['form'],
            baseline=None, fixtures=[], mode=spec['mode'], live=live),
        named_check=None, invocations=[], covers=covers(spec),
        live_expect=dict(causes=[], plan_digest_matches=True if plan else None,
            observed_calls=0 if spec['mode'] == 'live' else None, refusal=refusal))
    validate(case, 'case.schema.json')
    validate(report, 'json-report.schema.json')
    write(directory / 'case.json', case)
    prune_case(directory, {'case.json', 'subject.json'} | ({'plan.json'} if plan else set()))
    return case


def build_one(spec, case_id, twin_id, binary, destination, mapping):
    subject, rows, evidence, info = check_spec(spec)
    mode = spec['mode']
    case_dir = destination / case_id
    write(case_dir / 'subject.json', subject)
    if spec.get('rejected_subject_file') or spec.get('plan_only') or spec['refusal']:
        return build_derivation(spec, case_id, binary, case_dir, subject)
    document = dict(request=spec['request'], scope=spec['scope'], claimed_tier='live', subject_facts=subject['facts'],
        required=sorted([r['required'] for r in rows], key=lambda r: r['id']),
        evidence=sorted(evidence, key=lambda e: e['check_id']), trials=[], markers=subject['markers'], baseline=None, retired=[], accepted_regressions=[])
    baseline = make_baseline(spec, subject, rows, document, binary, destination, mapping)
    if baseline and (case_dir / 'baseline.json').exists():
        # A rebuild keeps the form version the baseline file was written under (QE1 accepts 1.2 to 1.5).
        previous = ids.load(case_dir / 'baseline.json')
        baseline.update(baseline_version=previous['baseline_version'], spec_version=previous['spec_version'])
        # QL4 and WR15 retain the provenance of already measured baselines.
        versions = {entry['check_id']: entry['rulebook_version'] for entry in previous['baseline']['entries']}
        for entry in baseline['baseline']['entries']:
            if entry['check_id'] in versions:
                entry['rulebook_version'] = versions[entry['check_id']]
    if baseline:
        write(case_dir / 'baseline.json', baseline)
        document['baseline'] = baseline['baseline']
        if spec['baseline']['kind'] == 'replay_other':
            refused = copy.deepcopy(spec)
            refused['refusal'] = dict(rule='QL4', cause='baseline_other_set')
            case = build_derivation(refused, case_id, binary, case_dir, subject)
            write(case_dir / 'baseline.json', baseline)
            case['input']['baseline'] = 'baseline.json'
            write(case_dir / 'case.json', case)
            return case
    validate(document, 'judge-input.schema.json')
    write(case_dir / 'input.json', document)
    # The hint check's preimage follows the others (the order the published cases hold them in).
    write(case_dir / 'preimages.json', {r['id']: r['preimage'] for r in sorted(rows, key=lambda r: r['preimage'].get('probe') == 'hints')})
    plan = None
    if mode == 'live':
        # QT6 replaces these artifact digests and nonce before comparison.
        plan = stated_plan(case_dir / 'subject.json', spec, binary)
        write(case_dir / 'plan.json', plan)
    output = judge(binary, document)
    results = {r['id']: r for r in output['checks']}
    obs = spec['observed']
    families = []
    authored = dict(judged=0, not_measured=0)
    for row, e in zip(rows, evidence):
        if row['family'] is None:
            bucket = authored
        else:
            bucket = next((b for b in families if b['family'] == row['family']), None)
            if bucket is None:
                bucket = dict(family=row['family'], judged=0, not_measured=0)
                families.append(bucket)
        bucket['not_measured' if results[row['id']]['result'] == 'unobserved' else 'judged'] += 1
    families.sort(key=lambda b: FAMILY_ORDER.index(b['family']))
    costs = []
    if mode == 'live':
        targets = [(r['target'], r['cost_per_call']) for r in plan['invocations']]
        mcp = subject['live']['mcp']
        start_price = max((Decimal(t.get('cost_per_call', '0')) for t in mcp['tools']), default=Decimal(0)) if isinstance(mcp, dict) else Decimal(0)
        sync = subject['live']['sync']
        enumeration_price = next((r['cost_per_call'] for r in plan['invocations']
            if isinstance(sync, dict) and r['target'] == dict(words=sync['command'])), '0')
        targets += [(dict(engine='server_start'), start_price),
                    (dict(engine='enumeration'), enumeration_price), (dict(engine='identity_check'), '0')]
        for target, price in targets:
            for row in obs['calls']:
                if row['target'] == target and row['calls']:
                    costs.append(dict(target=target, calls=row['calls'], cost=plans.decimal_text(Decimal(price) * row['calls'])))
    cost_report = dict(calls=costs, total_calls=sum(r['calls'] for r in costs),
        total_cost=plans.decimal_text(sum((Decimal(r['cost']) for r in costs), Decimal(0))), overruns=[], bypass_counted=False) if mode == 'live' else None
    if cost_report is not None:
        for row in costs:
            target = row['target']
            if target.get('engine') == 'identity_check':
                continue
            maximum = next((r['max_calls'] for r in plan['invocations'] if r['target'] == target),
                plan['enumerations']['max_pages'] if target.get('engine') == 'enumeration' else
                plan['server_starts']['max_calls'] if target.get('engine') == 'server_start' else 0)
            excess = max(0, row['calls'] - maximum)
            if excess:
                price = Decimal(row['cost']) / row['calls']
                cost_report['overruns'].append(dict(target=target, calls_over=excess, cost_over=plans.decimal_text(price * excess)))
    summary = dict(plan=dict(digest='0' * 64, **plan['totals']) if plan else None,
        recording_digest=recording_digest(spec['recording']) if mode == 'replay' and spec.get('recording', 'twin') != 'twin' else ('0' * 64 if mode == 'replay' or twin_id else None), complete=obs['complete'], families=families, authored=authored,
        behaviours=behaviour_counts(subject, rows, results, obs['behaviours']), exchanges=sorted(obs['exchanges'], key=lambda r: ['injected', 'unmatched', 'foreign', 'remote-failed', 'remote-refused', 'answered'].index(r['class'])),
        refusals=sorted(obs['refusals'], key=lambda r: ['QL29', 'QL34', 'QL44'].index(r['rule'])),
        refusals_not_kept=obs['refusals_not_kept'], cost_report=cost_report)
    if isinstance(spec['replay'], dict) and spec['replay']['exempt'] == 'unusable':
        summary['recording_digest'] = None
        summary['complete'] = False
    host = dict(os_version=None, os_build=None, arch=None)
    report = dict(report_version='4', host=host, standing='none', baseline_standing=None, withdrawn=[], mode=mode,
        live=dict(grade_id='0' * 32 if mode == 'live' and not spec['refusal'] else None, summary=summary), refusal=spec['refusal'])
    expect = dict(exit_code=output['exit_code'], judge_output=output, host=host, standing='none', baseline_standing=None, report=report, machine_facts=True)
    if baseline:
        named_list = [json.loads(line) for line in (ROOT / 'named/list.jsonl').read_text().splitlines()][1:]
        standings = baseline_standing(baseline['standings'], named_list)
        expect['baseline_standing'] = standings
        report['baseline_standing'] = standings['overall'] if output['comparison']['result'] != 'none' else None
        report['withdrawn'] = standings['withdrawn']
    if spec['ends_early']:
        # QT6: the engine exits 70 whatever the verdict; the case runner compares
        # the judge's own exit, which judge_exit_code holds.
        expect['judge_exit_code'] = output['exit_code']
        expect['exit_code'] = 70
    kind = 'judge-checked'
    causes = [dict(check_id=r['id'], cause=spec['outcomes'][r['selector']]['cause']) for r in rows
        if isinstance(spec['outcomes'][r['selector']], dict) and spec['outcomes'][r['selector']].get('cause')]
    observations = spec.get('observations', ids.load(PROFILES / (spec['profile'] + '.observations.json')))
    keys = invocation_keys(subject, rows, observations)
    pairs = [(r['preimage'], r['id']) for r in rows]
    report['listed'] = listed_object(subject, spec, rows, info, keys, evidence, pairs, spec['scope'])
    upgrade_report(report, subject, mode, masks=listed_masks(spec, rows))
    case = dict(id=case_id, rules=rules_of(spec, subject, rows), kind=kind, expect=expect, twin=spec['twin'],
        input=dict(subject_file='subject.json', request=spec['request'], scope=spec['scope'], form=spec['form'], baseline='baseline.json' if baseline else None,
            fixtures=[], mode=mode, live=dict(fixture=spec['fixture'], switches=spec['switches'],
                plan='plan.json' if plan else None, approval=spec['approval'], recording=spec.get('recording', 'twin') if mode == 'replay' else None,
                replay_twin=twin_id, seams=([dict(name='origin-map', value=subject['live']['origin'] + '=127.0.0.1:0')] if mode == 'live' else []) + spec['seams'])),
        named_check=next((r['id'] for r in rows if r['selector'] == spec['named']), None),
        invocations=keys, covers=covers(spec, rows),
        live_expect=dict(causes=sorted(causes, key=lambda r: r['check_id']), plan_digest_matches=True if mode == 'live' else None,
            observed_calls=sum(r['calls'] for r in obs['calls'] if r['target'].get('engine') != 'identity_check') if mode == 'live' else None, refusal=spec['refusal']))
    if spec.get('unset'):
        case['input']['live']['unset'] = spec['unset']
    validate(case, 'case.schema.json')
    write(case_dir / 'case.json', case)
    keep = {'case.json', 'subject.json'}
    if kind == 'judge-checked':
        keep.update(('input.json', 'preimages.json'))
    if plan is not None:
        keep.add('plan.json')
    if baseline:
        keep.add('baseline.json')
    prune_case(case_dir, keep)
    return case


def build_specs(paths, *, binary, destination=None, mapping_file=None, cases_md=None):
    destination = destination or KIT / 'cases'
    mapping_file = mapping_file or SPECS / 'ids.json'
    cases_md = cases_md or KIT / 'CASES.md'
    mapping = ids.load(mapping_file) if mapping_file.exists() else {}
    highest = max([int(p.name[5:]) for p in destination.glob('case-*') if re.fullmatch(r'case-[0-9]+', p.name)] +
                  [int(i[5:]) for v in mapping.values() for i in v.values()] + [0])
    specifications = []
    # A retired case's id is never reused and its case is never rebuilt (CASES.md).
    retired = set(re.findall(r'^\| (case-[0-9]+) \| retired \|', cases_md.read_text(), re.M)) if cases_md.exists() else set()
    for path in sorted(paths):
        if path.stem in mapping and mapping[path.stem].get('case') in retired:
            continue
        spec = ids.load(path)
        check_spec(spec)
        if spec['mode'] == 'replay' and 'recording' not in spec:
            raise ValueError('standalone replay requires a recording-set source; QT6 does not infer one from the form')
        name = path.stem
        twin = spec['mode'] == 'live' and not spec['refusal'] and not spec.get('plan_only') and not spec['ends_early'] and not spec.get('rejected_subject_file')
        shown = outcome_causes(spec) if not spec['refusal'] and not spec.get('plan_only') and not spec.get('rejected_subject_file') else set()
        if twin and spec['replay'] != 'same':
            shown |= outcome_causes(spec['replay'])
        unsupported = sorted(tag for tag in spec['covers'] if tag.startswith('cause:') and tag not in shown)
        if unsupported:
            raise ValueError('cause tag not shown by either case: ' + ', '.join(unsupported))
        allocation = mapping.setdefault(name, {})
        for label in ['case'] + (['replay'] if twin else []):
            if label not in allocation:
                highest += 1
                allocation[label] = 'case-' + str(highest).zfill(3)
        specifications.append((name, spec, twin))
    ordered = []
    pending = list(specifications)
    while pending:
        ready = [item for item in pending if not item[1].get('baseline') or
                 item[1]['baseline'].get('kind') != 'live' or
                 Path(item[1]['baseline']['from']).stem in {i[0] for i in ordered}]
        if not ready:
            raise ValueError('missing or cyclic live baseline source')
        for item in ready:
            ordered.append(item)
            pending.remove(item)
    result = []
    for name, spec, twin in ordered:
        allocation = mapping[name]
        if spec['twin'] is not None:
            target = Path(spec['twin']).stem
            if target not in mapping:
                raise ValueError('unallocated one-input twin spec: ' + target + '; build --all first')
            spec = copy.deepcopy(spec)
            spec['twin'] = mapping[target]['case']
        if not twin and 'replay' in allocation:
            prune_case(destination / allocation['replay'], set())
        result.append(build_one(spec, allocation['case'], allocation.get('replay') if twin else None, binary, destination, mapping))
        if twin:
            replay = copy.deepcopy(spec)
            replay.update(mode='replay', approval='not_needed', twin=None, seams=[s for s in spec['seams'] if s['name'] in ('account-home', 'known-fast')])
            replay.pop('unset', None)
            if spec['baseline']:
                replay['_baseline_file'] = ids.load(destination / allocation['case'] / 'baseline.json')
            if spec['replay'] != 'same':
                replay['outcomes'] = spec['replay']['outcomes']
                if 'observed' in spec['replay']:
                    replay['observed'] = spec['replay']['observed']
                if spec['replay']['exempt'] == 'unusable':
                    replay['observations'] = copy.deepcopy(spec.get('observations', ids.load(PROFILES / (spec['profile'] + '.observations.json'))))
                    replay['observations']['help_walk'] = replay['observations']['help_walk'][:1]
                    replay['observed'] = dict(calls=[], exchanges=[], refusals=[], refusals_not_kept=0, complete=False, behaviours={})
            result.append(build_one(replay, allocation['replay'], None, binary, destination, mapping))
    write(mapping_file, mapping)
    heading = '## Live and replay cases\n'
    text = cases_md.read_text() if cases_md.exists() else ''
    # Only this section's table is generated: every later section, and a retired case's row,
    # is written by hand and kept.
    prefix, _, rest = text.partition(heading)
    prefix = prefix.rstrip()
    later = re.search(r'^## ', rest, re.M)
    suffix = '\n' + rest[later.start():] if later else ''
    lines = re.findall(r'^\| case-[0-9]+ \| retired \|.*$', rest[:later.start()] if later else rest, re.M)
    for allocation in mapping.values():
        for case_id in allocation.values():
            path = destination / case_id / 'case.json'
            if path.exists():
                case = ids.load(path)
                lines.append('| ' + case_id + ' | ' + case['input']['mode'] + ' | ' + ', '.join(case['rules']) + ' |')
    cases_md.write_text(prefix + '\n\n' + heading + '\nGenerated by `scripts/build-live-case.py`; edit the specs in `scripts/live-cases/`.\n\n| Case | Mode | Rules |\n|---|---|---|\n' + '\n'.join(sorted(lines)) + '\n' + suffix)
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest='command', required=True)
    skeleton = commands.add_parser('scaffold')
    skeleton.add_argument('profile', choices=('cli', 'mcp'))
    skeleton.add_argument('patch', nargs='?', type=Path)
    build = commands.add_parser('build')
    build.add_argument('spec', nargs='?', type=Path)
    build.add_argument('--all', action='store_true')
    args = parser.parse_args()
    try:
        if args.command == 'scaffold':
            print(json.dumps(scaffold(args.profile, ids.load(args.patch) if args.patch else None), indent=2))
        else:
            paths = sorted(p for p in SPECS.glob('*.json') if p.name != 'ids.json') if args.all else [args.spec]
            if not paths or paths == [None]:
                raise ValueError('supply a spec or --all')
            with tempfile.TemporaryDirectory(prefix='pql-case-judge-') as tmp:
                binary = Path(tmp) / 'pql'
                subprocess.run(['go', 'build', '-o', str(binary), './cmd/pql'], cwd=ROOT, check=True)
                for case in build_specs(paths, binary=binary):
                    print(case['id'])
        return 0
    except (ValueError, OSError, KeyError, TypeError, IndexError, required.jsonschema.ValidationError, subprocess.CalledProcessError) as exc:
        print('refused: ' + str(exc), file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
