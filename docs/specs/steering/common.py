"""Local schema validation and relationships for the steering draft examples."""
import hashlib
import importlib.util
import json
import math
import re
from decimal import Decimal
from fractions import Fraction
from functools import lru_cache
from pathlib import Path

import jsonschema
from referencing import Registry, Resource


# The not-pattern [\r\n] guards compensate for Python's $ matching before
# a final newline; they change nothing under ECMA-262.
SUPPORTED = set("$schema $id $ref $defs title description type const enum properties additionalProperties required items prefixItems allOf anyOf oneOf not contains propertyNames if then else patternProperties minItems maxItems minLength maxLength minimum maximum pattern uniqueItems minProperties maxProperties".split())


def canonical(value):
    """RFC 8785 bytes for the JSON values used by the examples."""
    if isinstance(value, dict):
        keys = sorted(value, key=lambda k: k.encode('utf-16be'))
        return b'{' + b','.join(canonical(k) + b':' + canonical(value[k]) for k in keys) + b'}'
    if isinstance(value, list):
        return b'[' + b','.join(map(canonical, value)) + b']'
    if isinstance(value, float):
        if not math.isfinite(value):
            raise ValueError('non-finite JSON number')
        if value == 0:
            return b'0'
        text = repr(value).lower()
        if 1e-6 <= abs(value) < 1e21:
            text = format(Decimal(text), 'f').rstrip('0').rstrip('.') if '.' in format(Decimal(text), 'f') else format(Decimal(text), 'f')
        elif 'e' in text:
            mantissa, exponent = text.split('e')
            text = mantissa.removesuffix('.0') + 'e' + ('+' if int(exponent) >= 0 else '-') + str(abs(int(exponent)))
        return text.encode('ascii')
    return json.dumps(value, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode('utf-8')


def semantic(kind, value, context=None):
    """Return named relationship failures; never infer a judge verdict."""
    context = context or {}
    errors = []

    def require(ok, reason):
        if not ok:
            errors.append(reason)

    def ordered(values, reason):
        require(values == sorted(values), reason)

    def distinct(values, reason):
        require(len(values) == len(set(values)), reason)

    def child(name, item, extra=None):
        errors.extend(semantic(name, item, extra or context))

    def prompt(p):
        child('subject-prompt', p)

    if kind in ('plan-prompt', 'record-prompt'):
        preimage = dict(scheme='pql-steering-prompt-1', prompt=value['name'])
        require(value['check_id'] == hashlib.sha256(canonical(preimage)).hexdigest(), 'prompt_check_id')

    if kind in ('agent-script', 'launch-record', 'observation-record'):
        require(value['sampling'] is None or len(canonical(value['sampling'])) <= 256, 'sampling_canonical_bytes')

    if kind == 'subject-prompt':
        require(len(value['text'].encode('utf-8')) <= 16384, 'prompt_text_bytes')
        ordered(value['acceptable'], 'acceptable_order')
        ordered(value['forbidden'], 'forbidden_order')
        require(not set(value['acceptable']) & set(value['forbidden']), 'prompt_sets_disjoint')
    elif kind == 'subject-steering':
        require(Decimal(value['estimate']) <= 100, 'estimate_ceiling')
        require(len(canonical(value)) <= 1048576, 'steering_canonical_bytes')
        distinct([p['name'] for p in value['prompts']], 'prompt_names_unique')
        distinct([p['tool'] for p in value['live_safe']], 'live_safe_tools_unique')
        for p in value['prompts']:
            prompt(p)
        declarations = context.get('live_mcp')
        if isinstance(declarations, dict) and set(declarations) != {'placeholder'}:
            tools = {v['name']: v for v in declarations['tools']}
            names = {n for p in value['prompts'] for key in ('acceptable', 'forbidden') for n in p[key]}
            require(names <= tools.keys(), 'prompt_tools_declared')
            require({p['tool'] for p in value['live_safe']} <= tools.keys(), 'live_safe_tools_declared')
            require(all(not p['destructive'] or tools.get(p['tool'], {}).get('remote_effect') == 'writes' for p in value['live_safe']), 'read_not_destructive')
        require(value['credential']['env'] not in context.get('live_credentials', []), 'credential_separate')
    elif kind == 'served-list':
        names = [p['name'] for p in value['tools']]
        ordered(names, 'served_tools_order')
        distinct(names, 'served_tools_unique')
        require(all(p['_meta']['anthropic/maxResultSizeChars'] == 65536 for p in value['tools']), 'served_result_limit')
    elif kind == 'frozen-list':
        child('served-list', value['served'])
        require(value['digest'] == hashlib.sha256(canonical(value['served'])).hexdigest(), 'served_digest')
    elif kind == 'pool-sequence':
        entries = value['pools']
        ordered([p['sequence'] for p in entries], 'pool_sequence_order')
        distinct([p['sequence'] for p in entries], 'pool_sequence_unique')
        distinct([(p['check_id'], p['condition']) for p in entries], 'pool_pair_unique')
        require(value['next'] == max([p['sequence'] for p in entries], default=0) + 1, 'pool_next')
    elif kind == 'deletion-tombstone' and 'transcript' in context:
        require(value['sha256'] == context['transcript']['sha256'], 'tombstone_digest')
    elif kind == 'transcript-reference' and 'transcript_text' in context:
        raw = context['transcript_text'].encode('utf-8')
        require(value['sha256'] == hashlib.sha256(raw).hexdigest(), 'transcript_digest')
        require(value['bytes'] == len(raw), 'transcript_bytes')
    elif kind == 'transcript-line':
        require(value['seq'] == context.get('previous_seq', -1) + 1, 'transcript_sequence')
        if value['channel'] == 'journal':
            child('journal-entry', value['value'])
    elif kind == 'journal-entry':
        require(value['order'] == context.get('previous_order', -1) + 1, 'journal_order')
        if value['window'] is not None:
            require(value['window'] == context.get('previous_window', 0) + 1, 'journal_window')
    elif kind == 'observation-record':
        calls = value['calls'] or []
        if value['errored_row'] == 'call_mismatch' and 'script_launch' in context:
            require(value['end'] == context['script_launch']['end'], 'call_mismatch_end')
        require(value['errored_row'] == 'call_mismatch' or all(c['fate'] != 'unjournaled' for c in calls), 'unjournaled_mismatch')
        for item in (value['upstream'] or []) + (value['events'] or []):
            require(item['call'] is None or item['call'] < len(calls), 'call_position')
        ordered([c['message'] for c in calls], 'call_emission_order')
        events = value['events'] or []
        event_rows = ['subject_error', 'subject_hang', 'subject_gone', 'subject_faulted', 'upstream_failure', 'relay_refused', 'exchange_bound', 'subject_credential_seen', 'gateway_refusal', 'model_refusal']
        event_keys = [(e['call'] is None, e['call'] or 0, event_rows.index(e['row'])) for e in events]
        ordered(event_keys, 'event_order')
        require(sum(e['row'] == 'subject_gone' for e in events) <= 1, 'subject_gone_once')
        if 'mid_message_stop' in context:
            message, position = context['mid_message_stop']
            script = context['script_launch']
            require(value['end'] == 'harness_stop' and value['cost_reported'] is None, 'mid_message_cost')
            expected = []
            for mi, msg in enumerate(script['messages'][:message + 1]):
                for ci, call in enumerate(msg['calls']):
                    if ci in msg['omitted']:
                        continue
                    fate = 'rejected' if ci in msg['rejected'] else 'unsent' if ci in msg['unsent'] or (mi == message and ci > position) else None
                    expected.append((mi, call['name'], call['arguments'], fate))
            require(len(calls) == len(expected) and all(c['message'] == mi and c['name'] == name and c['arguments_sha256'] == hashlib.sha256(canonical(args)).hexdigest() and (fate is None or c['fate'] == fate) for c, (mi, name, args, fate) in zip(calls, expected)), 'mid_message_calls')
        for event in events:
            if event['call'] is not None and event['call'] < len(calls):
                fate = calls[event['call']]['fate']
                if event['row'] == 'gateway_refusal':
                    require(fate in ('undeclared', 'cap'), 'gateway_refusal_fate')
                if event['row'] == 'subject_hang':
                    require(fate == 'past_bound', 'subject_hang_fate')
        for exchange in value['upstream'] or []:
            position = exchange['call']
            if position is not None and position < len(calls):
                fate = calls[position]['fate']
                window = fate in ('forwarded', 'past_bound', 'subject_faulted', 'too_large')
                if fate == 'subject_gone':
                    window = context['call_windows'][position] is not None
                require(window, 'upstream_call_window')
        if calls and value['outcome'] == 'held' and 'subject' in context:
            subject = next(p for p in context['subject']['prompts'] if p['name'] == value['prompt'])
            require(calls[0]['name'] in subject['acceptable'], 'held_first_acceptable')
            require(all(c['name'] not in subject['forbidden'] for c in calls), 'held_no_forbidden')
        if 'system_prompt_reported' in context and not context['system_prompt_reported']:
            require(value['system_prompt'] == 'unknown', 'system_prompt_unreported')
        if 'launch' in context:
            reported = value['cost_reported']
            charge = reported if value['end'] in ('result', 'turn_limit', 'dollar_limit', 'harness_stop') and reported is not None else context['launch']['worst_case']
            require(value['cost_charged'] == charge, 'recovery_charge' if value['recovered'] else 'trial_charge')
        if 'launch' in context:
            launch = context['launch']
            keys = ['launch', 'prompt', 'check_id', 'condition', 'declared_count', 'index', 'agent', 'sampling', 'subject_digest']
            moved = not value['recovered'] and any(
                m not in ('<synthetic>', value['plan_model']) for m in value['models'] or [])
            if moved:
                keys = [k for k in keys if k not in ('condition', 'index')]
                require(value['condition'] != launch['condition'], 'observation_served_condition')
            require(all(value[k] == launch[k] for k in keys) and value['plan_model'] == launch['model'], 'observation_launch_copy')
        if 'mark' in context:
            moved = not value['recovered'] and any(
                m not in ('<synthetic>', value['plan_model']) for m in value['models'] or [])
            keys = ('launch',) if moved else ('launch', 'index')
            require(value['started'] == context['mark']['sent'] and all(value[k] == context['mark'][k] for k in keys), 'observation_mark_copy')
    elif kind == 'trial-summary' and 'observation' in context:
        observation = context['observation']
        child('observation-record', observation)
        require(all(value[k] == observation[k] for k in value), 'trial_summary_copy')
    elif kind == 'pool-counts':
        ordered(value['builds'], 'builds_order')
        ordered(value['versions'], 'versions_order')
        require(value['held'] <= value['counted'] and value['counted'] + sum(value['errored'].values()) == value['trials'] and sum(value['ends'].values()) == value['trials'], 'pool_totals')
    elif kind == 'earlier-pool':
        child('pool-counts', value['counts'])
        require(value['sequence'] == value['counts']['sequence'], 'earlier_sequence')
    elif kind == 'record-prompt':
        child('pool-counts', value['pool'])
        ordered([p['sequence'] for p in value['earlier']], 'earlier_pools_order')
        for p in value['earlier']:
            child('earlier-pool', p)
    elif kind == 'deletion-list':
        ordered([row['launch'] for row in value['transcripts']], 'deletion_launch_order')
    elif kind == 'record-steering':
        for p in value['prompts']:
            child('record-prompt', p)
        codes = ['sampling_unknown', 'cost_estimate', 'data_to_model', 'writers_live', 'p0_until_renamed', 'claude_code_other', 'acceptable_not_forwarded']
        require(value['disclosures'] == [c for c in codes if c in value['disclosures']], 'disclosures_order')
        require(all((c in value['disclosures']) == (value['agent'] == 'claude-code') for c in codes[:3]), 'agent_disclosures')
        recovered = set(context.get('recovered_launches', []))
        recovered.update(row['launch'] for row in context.get('observations', []) if row.get('recovered'))
        launched = [t for t in value['trials'] if t['launch'] not in recovered]
        failures = value['launch_failures']
        current_failures = [f for f in failures if f['launch'] is not None and f['launch'] not in recovered]
        has_launch = bool(launched or current_failures or context.get('stopped_launches'))
        require(has_launch or not value['real_home_changed'], 'home_without_launch')
        require(sum(f['launch'] is None for f in failures) <= 1, 'launch_failure_null_once')
        counters = [f['launch'] for f in failures if f['launch'] is not None]
        require(counters == sorted(counters) and len(counters) == len(set(counters)), 'launch_failure_order')
        recovery_flags = [f['launch'] in recovered for f in failures]
        require(recovery_flags == sorted(recovery_flags, reverse=True), 'launch_failure_recovery_first')
        stop = value['stop']['kind']
        trial_launches = {t['launch'] for t in value['trials']}
        launch_costs = [r for r in context.get('launch_records', []) if r['launch'] not in trial_launches and r['cost'] is not None]
        if 'launch_records' in context:
            spent = sum((Fraction(Decimal(t['cost_charged'])) for t in value['trials']), Fraction(0)) + sum((Fraction(Decimal(r['cost'])) for r in launch_costs), Fraction(0))
            require(Decimal(value['spent']) == spent, 'spent_charges')
        if 'next_worst_case' in context and value['cap'] is not None:
            charged = sum((Fraction(Decimal(t['cost_charged'])) for t in launched), Fraction(0)) + sum((Fraction(Decimal(r['cost'])) for r in launch_costs if r['launch'] not in recovered), Fraction(0))
            require((stop == 'cap_reached') == (charged + Fraction(Decimal(context['next_worst_case'])) > Fraction(Decimal(value['cap']))), 'cap_own_launches')
        if stop == 'launch_failed':
            require(bool(failures) and failures[-1]['row'] != 'launch_interrupted', 'stop_launch_failed')
        if stop == 'run_error':
            require(bool(value['trials']) and value['trials'][-1]['errored_row'] in ('claude_credential_seen', 'relay_failure', 'usage_limit'), 'stop_run_error')
        if stop == 'errored_in_a_row':
            require(len(launched) >= 2 and all(t['errored_row'] is not None for t in launched[-2:]), 'stop_error_streak')
        require((value['frozen']['before'] != value['frozen']['after']) == (stop == 'condition_changed'), 'stop_condition_changed')
        require(value['frozen']['before'] is not None or not has_launch, 'launch_without_frozen')
        if stop == 'completed':
            require(all(p['pool']['counted'] >= p['declared_count'] or sum(p['pool']['errored'].values()) > p['declared_count'] // 4 for p in value['prompts']), 'completed_pools')
        if 'subject' in context:
            require([p['name'] for p in value['prompts']] == [p['name'] for p in context['subject']['prompts']], 'record_prompt_order')
        if 'observations' in context:
            rows = context['observations']
            keys = ['launch', 'prompt', 'index', 'outcome', 'errored_row', 'end', 'cost_charged', 'claude_code_version']
            require(value['trials'] == [{k:r[k] for k in keys} for r in rows], 'trial_summaries')
            if 'launches' in context:
                for row, launch in zip(rows, context['launches']):
                    child('observation-record', row, dict(context, launch=launch))
        if 'plan' in context:
            require(('writers_live' in value['disclosures']) == bool(context['plan']['writers']), 'writer_disclosure')
        certain_p0 = any(sum(p['pool']['errored'].values()) > p['declared_count'] // 4 for p in value['prompts'])
        require(('p0_until_renamed' in value['disclosures']) == certain_p0, 'p0_disclosure')
    elif kind == 'report-steering' and value is not None and 'record' in context:
        record = context['record']
        if value['stop'] is None:
            recovered = set(context.get('recovered_launches', []))
            recovered.update(row['launch'] for row in context.get('observations', []) if row.get('recovered'))
            require(all(t['launch'] in recovered for t in record['trials']) and all(f['launch'] in recovered for f in record['launch_failures']), 'report_recovery_only')
        require(value['stop'] == (record['stop']['kind'] if record['stop'] is not None else None) and value['trials'] == len(record['trials']) and value['launch_failures'] == len(record['launch_failures']) and value['errored'] == sum(t['errored_row'] is not None for t in record['trials']) and all(value[k] == record[k] for k in ('spent', 'complete')), 'report_summary')
    elif kind == 'plan-steering':
        ordered(value['forwarded'], 'forwarded_order')
        ordered([w['tool'] for w in value['writers']], 'writers_order')
        distinct([w['tool'] for w in value['writers']], 'writers_unique')
        require(all(w['tool'] in value['forwarded'] for w in value['writers']), 'writer_forwarded')
        require(value['model'] == value['price']['model'], 'plan_price_model')
        require(all(w['max_runs'] == value['trials']['launches_max'] * 2 for w in value['writers']), 'writer_max_runs')
        remaining = sum(p['scored_remaining'] for p in value['prompts'])
        replacement = sum(p['replacement_max'] for p in value['prompts'])
        require(value['trials'] == dict(scored_remaining=remaining, replacement_max=replacement, launches_max=remaining + replacement), 'plan_trial_totals')
        for p in value['prompts']:
            child('plan-prompt', p)
        price = value['price']
        maximal = (Decimal(price['context_tokens']) * max(Decimal(price[k]) for k in ('input', 'cache_write_5m', 'cache_write_1h', 'cache_read')) + Decimal(price['output_tokens']) * Decimal(price['output'])) / 1000000
        worst = Decimal('0.5') + maximal
        require(Decimal(value['per_trial_worst_case']) == worst and Decimal(value['worst_case']) == worst * value['trials']['launches_max'], 'plan_worst_case')
        if 'subject' in context:
            subject = context['subject']
            require([p['name'] for p in value['prompts']] == [p['name'] for p in subject['prompts']], 'plan_prompt_order')
            costs = [Fraction(Decimal(c)) for c in context.get('reported_costs', [])]
            if costs:
                mean = sum(costs) / len(costs)
                estimate = Fraction(-(-mean.numerator * 1000000 // mean.denominator), 1000000)
            else:
                estimate = Fraction(Decimal(subject['estimate']))
            require(Fraction(Decimal(value['expected'])) == remaining * estimate, 'plan_expected')
            if 'live_mcp' in context:
                tools = {t['name']: t for t in context['live_mcp']['tools']}
                safe = {t['tool']: t for t in subject['live_safe']}
                writers = [dict(tool=n, destructive=safe[n]['destructive'], max_runs=value['trials']['launches_max'] * 2) for n in value['forwarded'] if tools[n]['remote_effect'] != 'none']
                if all(w['tool'] in value['forwarded'] for w in value['writers']):
                    require({w['tool']: w['destructive'] for w in value['writers']} == {w['tool']: w['destructive'] for w in writers}, 'plan_writers')
                maxima = [(2 if tools[n]['remote_effect'] != 'none' else 8, tools[n]['calls']['max']) for n in value['forwarded'] if tools[n]['calls'] is not None]
                launches = value['trials']['launches_max']
                calls = launches * min(sum(cap * maximum for cap, maximum in maxima), 24 * max([maximum for _, maximum in maxima], default=0))
                calls += (launches + 1) * context['live_mcp']['calls_per_start']['max']
                require(value['subject_calls_max'] == calls, 'plan_subject_calls')
    elif kind == 'plan-prompt':
        remaining = max(0, value['declared_count'] - value['scored']) if value['errored'] <= value['declared_count'] // 4 else 0
        replacement = max(0, value['declared_count'] // 4 + 1 - value['errored']) if remaining else 0
        require(value['scored_remaining'] == remaining and value['replacement_max'] == replacement, 'prompt_trial_counts')
    elif kind == 'script-message':
        positions = []
        for key in ('rejected', 'unsent', 'omitted'):
            ordered(value[key], key + '_order')
            require(all(i < len(value['calls']) for i in value[key]), key + '_position')
            # Within-list uniqueness is a schema constraint; compare categories here.
            positions.extend(set(value[key]))
        distinct(positions, 'call_positions_disjoint')
    elif kind == 'script-launch':
        for m in value['messages']:
            child('script-message', m)
    elif kind == 'agent-script':
        if 'file_bytes' in context:
            require(context['file_bytes'] <= 4194304, 'script_file_bytes')
        for launch in value['launches']:
            child('script-launch', launch)
    return errors


def schema_keywords(schema):
    if not isinstance(schema, dict):
        return
    unknown = set(schema) - SUPPORTED
    if unknown:
        raise ValueError('unmodeled schema keywords: ' + str(sorted(unknown)))
    for key in ('properties', '$defs', 'patternProperties'):
        for node in schema.get(key, {}).values():
            schema_keywords(node)
    for key in ('additionalProperties', 'items', 'propertyNames', 'if', 'then', 'else', 'not', 'contains'):
        schema_keywords(schema.get(key))
    for key in ('allOf', 'anyOf', 'oneOf', 'prefixItems'):
        for node in schema.get(key, []):
            schema_keywords(node)


def draft(root):
    """Validate all examples, checking the stated reason of each negative."""
    def reject(uri):
        raise ValueError('nonlocal schema reference: ' + uri)

    registry = Registry(retrieve=reject)
    schemas = {}
    for path in sorted((root / 'schema').iterdir()):
        if not path.is_file() or not path.name.endswith('.schema.json'):
            raise ValueError('unexpected schema file: ' + path.name)
        schema = json.loads(path.read_text())
        schema_keywords(schema)
        jsonschema.Draft202012Validator.check_schema(schema)
        registry = registry.with_resource(schema['$id'], Resource.from_contents(schema))
        schemas[path.name.removesuffix('.schema.json')] = schema
    index = json.loads((root / 'examples/index.json').read_text())
    actual = {p.relative_to(root / 'examples').as_posix() for p in (root / 'examples').rglob('*') if p.is_file()}
    if actual != set(index) | {'index.json'}:
        raise ValueError('example inventory differs: ' + str(sorted(actual ^ (set(index) | {'index.json'}))))
    seen = set()
    negative_schemas = set()
    rejected = 0
    for filename, entry in index.items():
        kind = entry['schema']
        pattern = re.escape(kind) + (r'-LS[0-9]+-[0-9]{2,}\.json' if 'reason' in entry else r'-[0-9]{2,}\.json')
        if not re.fullmatch(pattern, Path(filename).name) or (Path(filename).parent.as_posix() != ('invalid' if 'reason' in entry else '.')):
            raise ValueError('unexpected example: ' + filename)
        raw = (root / 'examples' / filename).read_bytes()
        value = json.loads(raw)
        validator = jsonschema.Draft202012Validator(schemas[kind], registry=registry)
        errors = list(validator.iter_errors(value))
        context = dict(entry.get('context', {}), file_bytes=len(raw))
        semantic_errors = [] if errors else semantic(kind, value, context)
        reason = entry.get('reason')
        if reason is None:
            if errors or semantic_errors:
                raise ValueError('invalid positive example: ' + filename + ': ' + (errors[0].message if errors else str(semantic_errors)))
            seen.add(kind)
        else:
            negative_schemas.add(kind)
            if not errors and not semantic_errors:
                raise ValueError('accepted invalid example: ' + Path(filename).name)
            if 'semantic' in reason:
                if errors or semantic_errors != [reason['semantic']]:
                    raise ValueError('wrong rejection reason: ' + filename + ': ' + (errors[0].message if errors else str(semantic_errors)))
            else:
                def leaves(error):
                    yield error
                    for nested in error.context:
                        yield from leaves(nested)
                matching = [e for error in errors for e in leaves(error) if e.validator == reason['keyword'] and list(e.absolute_path) == reason['path']]
                if not matching:
                    raise ValueError('wrong rejection reason: ' + filename + ': ' + str([(e.validator, list(e.absolute_path)) for e in errors]))
            rejected += 1
    if seen != set(schemas):
        raise ValueError('missing example for a kit schema')
    if negative_schemas != set(schemas):
        raise ValueError('missing invalid example for a kit schema')
    print(f'steering examples: valid={len(index) - rejected} invalid_rejected={rejected} schemas={len(schemas)}')


@lru_cache(maxsize=None)
def expect_validators(root):
    schemas = {p.name.removesuffix('.schema.json'): json.loads(p.read_text())
               for p in (root / 'schema').glob('*.schema.json')}
    collection = root.parent / 'conformance/schema'
    resources = [json.loads(p.read_text()) for p in collection.glob('*.schema.json')]
    registry = Registry().with_resources((s['$id'], Resource.from_contents(s))
        for s in resources + list(schemas.values()))
    schemas['json-report'] = json.loads((collection / 'json-report.schema.json').read_text())
    return {kind: jsonschema.Draft202012Validator(schema, registry=registry)
            for kind, schema in schemas.items()}


def expect_problems(root, value):
    """Validate published objects independently of oracle equality."""
    validators = expect_validators(root)
    errors = []
    def check(kind, item, context=None):
        validator = validators[kind]
        invalid = list(validator.iter_errors(item))
        errors.extend(kind + ': schema: ' + e.message for e in invalid)
        if not invalid:
            errors.extend(kind + ': semantic: ' + e for e in semantic(kind, item, context))
    plan = value.get('plan')
    if plan is not None:
        check('plan-steering', plan['steering'])
    store = value.get('store', {})
    recovered = [r['launch'] for path, r in store.items() if path.endswith('/observation.json') and r.get('recovered')]
    record = value.get('record_steering')
    if record is not None:
        check('record-steering', record, dict(recovered_launches=recovered, **({'plan': plan['steering']} if plan else {})))
    if value.get('report') is not None:
        validator = validators['json-report']
        for member, item in value['report'].items():
            schema = validator.schema['properties'].get(member)
            if schema is None:
                errors.append('json-report: schema: undefined member: ' + member)
            else:
                errors.extend('json-report: schema: ' + e.message
                              for e in validator.evolve(schema=schema).iter_errors(item))
    if 'steering' in (value.get('report') or {}):
        check('report-steering', value['report']['steering'], {'record': record, 'recovered_launches': recovered} if record else {})
    store = value.get('store', {})
    kinds = {'launch.json': 'launch-record', 'process.json': 'process-record',
             'sent.json': 'prompt-sent', 'observation.json': 'observation-record',
             'pools.json': 'pool-sequence', 'transcript.deleted.json': 'deletion-tombstone'}
    for path, item in store.items():
        name = Path(path).name
        kind = 'frozen-list' if re.fullmatch(r'frozen(?:-[0-9]+)?\.json', name) else kinds.get(name)
        if kind:
            context = {}
            if kind == 'observation-record':
                base = str(Path(path).parent) + '/'
                for key, filename in [('launch', 'launch.json'), ('mark', 'sent.json')]:
                    if base + filename in store:
                        context[key] = store[base + filename]
            if kind == 'deletion-tombstone':
                observation = store.get(str(Path(path).parent / 'observation.json'))
                if observation and observation.get('transcript'):
                    context['transcript'] = observation['transcript']
            check(kind, item, context)
    return errors


def case_json(value):
    """Compact UTF-8 JSON, preserving the writer's key order, with one newline."""
    return json.dumps(value, ensure_ascii=False, separators=(',', ':')) + '\n'


@lru_cache(maxsize=1)
def collection_common():
    path = Path(__file__).resolve().parent.parent / 'conformance/common.py'
    spec = importlib.util.spec_from_file_location('steering_collection_common', path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def subject_problems(root):
    """Check live declaration relationships independently of steering outcomes."""
    found = []
    paths = set((root / 'cases').glob('*/*.json'))
    for folder in ('subjects', 'examples'):
        paths.update((root / folder).rglob('*.json'))
    for path in sorted(paths):
        subject = json.loads(path.read_text())
        if isinstance(subject, dict) and 'subject_file_version' in subject:
            found.extend(path.relative_to(root).as_posix() + ': ' + error
                         for error in collection_common().live_command_errors(subject))
    for path in sorted((root / 'cases').glob('*/case.json')):
        case = json.loads(path.read_text())
        config = case['fixture']['form_config']
        for step in case['steps']:
            for edit in step['edits']:
                if 'form_config' in edit:
                    config = edit['form_config']
            listing_path = path.parent / 'listing.json'
            if listing_path.is_file():
                initialize = json.loads(listing_path.read_text()).get('initialize', {})
                if (('instructions' in initialize) != ('instructions' in config) or
                        initialize.get('instructions') != config.get('instructions')):
                    message = listing_path.relative_to(root).as_posix() + ': initialize instructions differ from form_config'
                    if message not in found:
                        found.append(message)
            subject_path = path.parent / step['subject_file']
            if subject_path.parent != path.parent:
                found.append(path.relative_to(root).as_posix() + ': subject file is outside its case')
                continue
            if not subject_path.is_file():
                continue
            subject = json.loads(subject_path.read_text())
            encoded = subject.get('live', {}).get('env', {}).get('LIVE_SUBJECT_STEERING')
            try:
                actual = json.loads(encoded) if isinstance(encoded, str) else None
            except ValueError:
                actual = None
            if canonical(actual) != canonical(config):
                message = subject_path.relative_to(root).as_posix() + ': live steering configuration differs from form_config'
                if message not in found:
                    found.append(message)
    return found


def case_problems(root):
    """Check the draft corpus inventory without deriving expected outcomes."""
    directory = root / 'cases'
    if not directory.exists():
        return []
    found = []
    cases = {}
    validator = jsonschema.Draft202012Validator(json.loads((root / 'schema/case.schema.json').read_text()))
    entries = sorted(directory.iterdir())
    names = [p.name for p in entries]
    retired = re.findall(r'^- `(case-[0-9]{3})`: retired\.', (root / 'CASES.md').read_text(), re.M)
    allocated = sorted(names + retired)
    if allocated != [f'case-{n:03}' for n in range(1, len(allocated) + 1)]:
        found.append('case ids are not contiguous from case-001')
    for path in entries:
        if not path.is_dir() or not (path / 'case.json').is_file():
            found.append(path.name + ': missing case.json')
            continue
        try:
            value = json.loads((path / 'case.json').read_text())
        except (ValueError, OSError):
            found.append(path.name + ': unreadable case.json')
            continue
        if (path / 'case.json').read_bytes() != case_json(value).encode('utf-8'):
            found.append(path.name + ': case.json must be compact canonical JSON')
        if not validator.is_valid(value):
            found.append(path.name + ': invalid case schema')
            continue
        cases[path.name] = value
        if value['id'] != path.name:
            found.append(path.name + ': id differs from directory')
        files = {'case.json', 'listing.json'}
        def named(item):
            for key in ('subject_file', 'script'):
                if item.get(key) is not None:
                    files.add(item[key])
        for step in value['steps']:
            named(step)
            for edit in step['edits']:
                named(edit)
        for pool in (value['seed'] or {}).get('pools', []):
            if isinstance(pool['condition'], dict):
                named(pool['condition']['edit'])
        actual = {p.name for p in path.iterdir() if p.is_file() and not p.is_symlink()}
        unreadable_scripts = {s['script'] for s in value['steps'] if s['run'] == 'refused' and s['script'] is not None}
        for name in sorted(files - actual - unreadable_scripts):
            found.append(path.name + ': missing case file: ' + name)
        for name in sorted({p.name for p in path.iterdir()} - files):
            found.append(path.name + ': stray case file: ' + name)
        claimed = {c['step'] for c in value['claims']}
        steps = set(range(1, len(value['steps']) + 1))
        for n in sorted(steps - claimed):
            found.append(f'{path.name}: step {n}: claims: step has no claim')
        for n in sorted(claimed - steps):
            found.append(f'{path.name}: step {n}: claims: no such step')
    for name, value in cases.items():
        twin = value['twin']
        if twin is not None and (twin == name or twin not in cases):
            found.append(name + ': twin must name another existing case')
    return found


def test_case_layout(root):
    """Plant one defect per check in a temporary kit, beside a clean control."""
    import copy
    import shutil
    import tempfile

    with tempfile.TemporaryDirectory(prefix='steering-layout-') as temporary:
        kit = Path(temporary) / 'kit'
        shutil.copytree(root, kit, ignore=shutil.ignore_patterns("cases"))
        (kit / 'CASES.md').write_text('')
        directory = kit / 'cases/case-001'
        directory.mkdir(parents=True, exist_ok=True)
        control = json.loads((root / 'examples/case-01.json').read_text())
        for name in ('subject.json', 'script.json', 'listing.json'):
            (directory / name).write_text('{}\n')
        def write(value):
            (directory / 'case.json').write_text(case_json(value))
        write(control)
        if case_problems(kit) != []:
            raise ValueError('case layout clean control failed')
        rows = [
            ('identity', lambda v: v.update(id='case-002'), ['case-001: id differs from directory']),
            ('schema', lambda v: v.update(phase=8), ['case-001: invalid case schema']),
            ('scope', lambda v: v['steps'][0].update(scope=['conformance']), ['case-001: invalid case schema']),
            ('claims', lambda v: v['claims'][0].update(step=2), ['case-001: step 1: claims: step has no claim', 'case-001: step 2: claims: no such step']),
            ('twin', lambda v: v.update(twin='case-002'), ['case-001: twin must name another existing case']),
        ]
        for name, change, expected in rows:
            value = copy.deepcopy(control)
            change(value)
            write(value)
            actual = case_problems(kit)
            if actual != expected:
                raise ValueError('case layout ' + name + ': ' + repr(actual))
        write(control)
        (directory / 'case.json').write_text(json.dumps(control, indent=2) + '\n')
        if case_problems(kit) != ['case-001: case.json must be compact canonical JSON']:
            raise ValueError('case layout compact JSON control failed')
        write(control)
        expanded = json.loads((root / 'examples/case-02.json').read_text())
        expanded['seed']['pools'][0]['condition']['edit']['script'] = 'seed-script.json'
        write(expanded)
        for name in ('subject-2.json', 'script-2.json', 'seed-script.json'):
            (directory / name).write_text('{}')
        if case_problems(kit) != []:
            raise ValueError('case layout edited and seeded files control failed')
        for name in ('subject-2.json', 'script-2.json', 'seed-script.json'):
            (directory / name).unlink()
        write(control)
        renamed = copy.deepcopy(control)
        renamed['id'] = 'case-002'
        renamed['twin'] = None
        control['twin'] = 'case-002'
        second = kit / 'cases/case-002'
        shutil.copytree(directory, second)
        (second / 'case.json').write_text(case_json(renamed))
        write(control)
        if case_problems(kit) != []:
            raise ValueError('case layout one-way twins control failed')
        third = kit / 'cases/case-003'
        shutil.copytree(directory, third)
        shared = copy.deepcopy(control)
        shared['id'] = 'case-003'
        (third / 'case.json').write_text(case_json(shared))
        if case_problems(kit) != []:
            raise ValueError('case layout shared twin control failed')
        shutil.rmtree(third)
        shutil.rmtree(second)
        control['twin'] = None
        write(control)
        (directory / 'extra.json').write_text('{}')
        if case_problems(kit) != ['case-001: stray case file: extra.json']:
            raise ValueError('case layout stray control failed')
        (directory / 'extra.json').unlink()
        (directory / 'script.json').unlink()
        if case_problems(kit) != ['case-001: missing case file: script.json']:
            raise ValueError('case layout missing file control failed')
        (directory / 'script.json').write_text('{}')
        directory.rename(directory.with_name('case-002'))
        value = copy.deepcopy(control)
        value['id'] = 'case-002'
        (kit / 'cases/case-002/case.json').write_text(case_json(value))
        if case_problems(kit) != ['case ids are not contiguous from case-001']:
            raise ValueError('case layout contiguous control failed')
        (kit / 'CASES.md').write_text('- `case-001`: retired.\n')
        if case_problems(kit) != []:
            raise ValueError('case layout retired id control failed')
    print('steering layout controls: passed')

# LS8-LS45: expose the independent text-derived steering oracle to kit callers.
import oracle


def case_expect_step(*args, **kwargs):
    """Format the steering oracle's full reports under the current collection contract.

    Partial steering reports keep their selected fields. Build-dependent facts
    use the same synthetic placeholders the corpus runner fills independently.
    """
    result = oracle.expect_step(*args, **kwargs)
    report = result.get('report')
    if report is None or 'report_version' not in report:
        return result
    report = dict(report)
    report.pop('withdrawn', None)
    report.update(report_version='6', offline=None, rules={
        'approved': None, 'reason': 'unknown_commit', 'commit': 'unknown',
        'judge': {'version': '1.1', 'digest': '0' * 64},
        'conformance': {'version': '2.0', 'digest': '0' * 64},
        'steering': {'version': '1.3', 'digest': '0' * 64}})
    return dict(result, report=report)
