"""Text-derived steering oracle; inputs are validated subject and store facts.

Listing facts use {"initialize": <raw result>, "pages": [<raw list result>]}.
Credential forms and gateway responses are modeled here in memory; callers may
also supply a listing string masker. Pools are keyed by (check id, condition),
after recovery.
Observation records passed to a plan belong to that subject-file path.
"""
import base64
import hashlib
import json
from pathlib import Path
import re
import shlex
from fractions import Fraction

from common import canonical


# LS11: digest the RFC 8785 bytes, not a pretty-printed representation.
def digest(value):
    return hashlib.sha256(canonical(value)).hexdigest()


# LS29-LS41: require a single table with exactly the specified columns and row order.
def table(text, headers, names):
    blocks = re.findall(r'(?:^[ \t]*\|[^\n]*\n)+', text, re.M)
    matches = []
    for block in blocks:
        rows = [[c.strip() for c in line.strip().strip('|').split('|')]
                for line in block.splitlines()]
        if rows[0] == headers:
            matches.append(rows)
    if len(matches) != 1:
        raise ValueError('missing or changed table: ' + headers[0])
    rows = matches[0]
    if any(len(row) != len(headers) for row in rows) or not all(
            re.fullmatch(r':?-+:?', c) for c in rows[1]):
        raise ValueError('malformed table: ' + headers[0])
    rows = rows[2:]
    if [row[0].strip('`') for row in rows] != names:
        raise ValueError('missing or reordered rows: ' + headers[0])
    return rows


# LS11, LS16, LS29-LS31, LS37, LS41: load values from this kit's own text.
def read_texts(root):
    root = Path(root)
    texts = {p.name: p.read_text(encoding='utf-8') for p in root.glob('*.md')}
    prices = table(texts['plan-and-cost.md'], ['Model', 'Base input', '5-minute cache write',
        '1-hour cache write', 'Cache read', 'Output', 'Largest output, tokens', 'Context ceiling, tokens'],
        ['claude-sonnet-5-6', 'claude-opus-5-6', 'claude-sonnet-5-5', 'claude-opus-5-5',
         'claude-haiku-5-5'])
    price_keys = ['model', 'input', 'cache_write_5m', 'cache_write_1h', 'cache_read',
                  'output', 'output_tokens', 'context_tokens']
    price_rows = {}
    for row in prices:
        values = [c.strip('`') for c in row]
        values[-2:] = map(int, values[-2:])
        price_rows[values[0]] = dict(zip(price_keys, values))
    profile_keys = ('server_name protocol turn_limit trial_timeout_seconds dollar_limit '
        'per_tool_cap_read per_tool_cap_write all_tools_cap call_bound_seconds result_size_chars '
        'result_bytes frame_bytes max_retries hello_seconds connect_seconds status_poll_ms').split()
    harness = texts['harness.md']
    profile = {}
    for key, value, _ in table(harness, ['Key', 'Value', 'Why this value'], profile_keys):
        key = key.strip('`')
        value = re.match(r'`([^`]+)`', value).group(1).strip('"')
        profile[key] = value if key in ('server_name', 'protocol', 'dollar_limit') else int(value)
    flags = re.search(r'\*\*Flags\.\*\*.*?in this order: (.*?)\. No ', harness).group(1)
    profile['arguments'] = shlex.split(' '.join(re.findall(r'`([^`]+)`', flags)))
    profile['arguments'] = [s.replace('<file>', '{mcp_config}').replace('<model>', '{model}')
                            for s in profile['arguments']]
    environment_names = ('HOME CLAUDE_CONFIG_DIR PATH CLAUDE_CODE_OAUTH_TOKEN '
        'CLAUDE_CODE_SUBPROCESS_ENV_SCRUB CLAUDE_CODE_DISABLE_CLAUDE_MDS '
        'CLAUDE_CODE_DISABLE_AUTO_MEMORY ENABLE_TOOL_SEARCH MCP_PROTOCOL_NEGOTIATION '
        'CLAUDE_CODE_MAX_RETRIES DISABLE_AUTOUPDATER DISABLE_TELEMETRY DISABLE_ERROR_REPORTING '
        'CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC').split()
    placeholders = {'HOME': '{home}', 'CLAUDE_CONFIG_DIR': '{config}',
                    'CLAUDE_CODE_OAUTH_TOKEN': '{credential}'}
    profile['environment'] = {}
    for name, value in table(harness, ['Name', 'Value'], environment_names):
        name = name.strip('`')
        profile['environment'][name] = (placeholders[name] if name in placeholders
            else re.match(r'`([^`]+)`', value).group(1))
    fixed = texts['fixed-texts.md']
    fixed_rows = re.findall(r'^### ([a-z0-9_]+)\n(?:(?!^### |^## ).)*?^```text\n(.*?)\n```',
                            fixed, re.M | re.S)
    fixed_names = ('framing refusal subject_gone past_bound subject_faulted result_too_large '
        'method_not_found invalid_request sampling_unknown cost_estimate data_to_model writers_live p0_until_renamed claude_code_other acceptable_not_forwarded').split()
    if [key for key, _ in fixed_rows] != fixed_names:
        raise ValueError('missing or reordered fixed texts')
    trials = texts['trials.md']
    ends = table(trials, ['End kind', 'When', 'Cost charged'],
                 'result turn_limit dollar_limit timeout harness_stop interrupt no_result'.split())
    row_names = ('launch_interrupted launch_relay launch_subject launch_agent launch_helper launch_isolation '
        'operator_interrupt claude_credential_seen relay_failure request_bound usage_limit recovered model_service '
        'transcript_truncated transcript_unclassified permission_mode call_mismatch gateway_failure record_bound '
        'subject_error subject_gone subject_hang subject_faulted upstream_failure relay_refused exchange_bound '
        'subject_credential_seen gateway_refusal model_refusal real_home_changed').split()
    rows = table(trials, ['Row', 'Level', 'Evidence'], row_names)
    levels = ['launch'] * 6 + ['run'] * 5 + ['trial'] * 8 + ['counted'] * 11
    if [row[1] for row in rows] != levels:
        raise ValueError('changed row levels')
    stops = table(trials, ['Stop kind', 'When', 'Judge', 'Exit', '`steering.complete`'],
        'completed cap_reached condition_changed prompt_tool_absent prompt_vacuous model_changed launch_failed run_error errored_in_a_row request_bound interrupt'.split())
    refusal_section = texts['plan-and-cost.md'].split('- **LS37.')[1].split('- **LS38.')[0]
    causes = re.findall(r'^  [1-4]\. .*?: `([a-z_]+)`;', refusal_section, re.M)
    # The final cause ends in a period rather than a semicolon.
    causes += re.findall(r'^  4\. .*?: `([a-z_]+)`\.', refusal_section, re.M)
    if causes != ['model_unpriced', 'agent_policy_managed', 'agent_unavailable', 'agent_script_unreadable']:
        raise ValueError('missing or reordered refusal causes')
    return dict(prices=price_rows, profile=profile, texts=dict(fixed_rows),
                agent_texts=dict(fixed_rows[:8]), ends=ends, rows=rows, stops=stops, causes=causes)


# LS8: the prompt name alone identifies the check.
def check_id(name):
    return digest({'scheme': 'pql-steering-prompt-1', 'prompt': name})


# LS11 and json-shapes §25: profile and agent-facing text jointly identify framing.
def framing(tables):
    return digest({'texts': tables['agent_texts'], 'profile': tables['profile']})


# LS12: retain only served fields, then mask strings before canonical encoding.
def served_list(listing, tables, mask=None):
    def masked(value):
        # LS12: keys are retained verbatim; a credential in a key fails launch.
        if isinstance(value, str):
            return mask(value) if mask else value
        if isinstance(value, dict):
            if mask and any(mask(k) != k for k in value):
                raise ValueError('launch_subject: credential in key')
            return {k: masked(v) for k, v in value.items()}
        if isinstance(value, list):
            return [masked(v) for v in value]
        return value

    instructions = listing['initialize'].get('instructions')
    if 'instructions' in listing['initialize'] and not isinstance(instructions, str):
        raise ValueError('launch_subject: instructions type')
    tools = []
    names = set()
    for page in listing['pages']:
        for raw in page['tools']:
            name = raw.get('name')
            if not isinstance(name, str) or not re.fullmatch(r'[A-Za-z0-9_./-]{1,128}', name) or name in names:
                raise ValueError('launch_subject: tool name')
            if mask and mask(name) != name:
                raise ValueError('launch_subject: credential in tool name')
            names.add(name)
            tool = {}
            for key, kind in [('name', str), ('description', str), ('inputSchema', dict), ('annotations', dict)]:
                if key in raw:
                    if not isinstance(raw[key], kind):
                        raise ValueError('launch_subject: ' + key + ' type')
                    tool[key] = raw[key] if key == 'name' else masked(raw[key])
            tool['_meta'] = {'anthropic/maxResultSizeChars': tables['profile']['result_size_chars']}
            tools.append(tool)
    if len(tools) > 128:
        raise ValueError('launch_subject: tool count')
    return {'instructions': masked(instructions), 'tools': sorted(tools, key=lambda t: t['name'])}


# LS4 and LS39: forwarding is restricted to the frozen served list and scope.
def forwarded(subject, frozen, scope):
    if frozen is None:
        return []
    names = {tool['name'] for tool in frozen['tools']}
    declarations = {t['name']: t for t in subject['live']['mcp']['tools']}
    return sorted(entry['tool'] for entry in subject['steering']['live_safe']
        if entry['tool'] in names and isinstance(declarations[entry['tool']]['remote_effect'], str)
        and (not entry['destructive'] or 'destructive' in scope))


# LS11: every listed condition component is present, with the default declared count.
def condition_object(tables, subject, script, prompt, frozen, scope, revision=1, model=None):
    return dict(scheme='pql-steering-condition-1', served=digest(frozen),
        forwarded=forwarded(subject, frozen, scope), model=model if model is not None else subject['steering']['model'],
        sampling=script['sampling'] if script is not None else None,
        prompt={key: sorted(prompt[key]) if key != 'text' else prompt[key]
                for key in ('text', 'acceptable', 'forbidden')},
        framing=framing(tables), declared_count=prompt.get('declared_count', 40),
        rulebook='1.0', collector_revision=revision)


# LS42: exact rational arithmetic avoids rounding before the prescribed mean ceiling.
def decimal(value):
    value = Fraction(value)
    denominator = value.denominator
    places = 0
    while denominator % 2 == 0:
        denominator //= 2
        places += 1
    fives = 0
    while denominator % 5 == 0:
        denominator //= 5
        fives += 1
    if denominator != 1:
        raise ValueError('non-terminating decimal')
    places = max(places, fives)
    integer = value.numerator * (10 ** places // value.denominator)
    if not places:
        return str(integer)
    digits = str(integer).zfill(places + 1)
    return (digits[:-places] + '.' + digits[-places:]).rstrip('0').rstrip('.')


# LS41-LS42: include a maximal turn beyond the profile's dollar limit.
def trial_worst_case(tables, model):
    if model not in tables['prices']:
        raise ValueError('LS37: model_unpriced')
    row = tables['prices'][model]
    turn = (row['context_tokens'] * max(Fraction(row[k]) for k in
            ('input', 'cache_write_5m', 'cache_write_1h', 'cache_read'))
            + row['output_tokens'] * Fraction(row['output'])) / 1000000
    return decimal(Fraction(tables['profile']['dollar_limit']) + turn)


# LS32 and LS42: average only reported observation costs for this model, then ceil.
def expected_trial_cost(records, model, estimate):
    costs = [Fraction(r['cost_reported']) for r in records
             if r['plan_model'] == model and r['cost_reported'] is not None]
    if not costs:
        return estimate
    scaled = sum(costs, Fraction()) * 1000000 / len(costs)
    return decimal(Fraction(-(-scaled.numerator // scaled.denominator), 1000000))


# LS39-LS42: state counts after recovery, without applying the cap to planned counts.
def plan(tables, subject, script_bytes, frozen, pools=None, records=(), cap=None,
         scope=('steering',), claude_code=None):
    steering = subject['steering']
    model = steering['model']
    worst = trial_worst_case(tables, model)
    script = json.loads(script_bytes) if script_bytes is not None else None
    pools = pools or {}
    prompts = []
    for prompt in steering['prompts']:
        cid = check_id(prompt['name'])
        condition = digest(condition_object(tables, subject, script, prompt, frozen, scope)) if frozen is not None else None
        scored, errored = pools.get((cid, condition), (0, 0)) if frozen is not None else (0, 0)
        count = prompt.get('declared_count', 40)
        remaining = 0 if scored >= count or errored * 4 > count else count - scored
        replacement = max(0, count // 4 + 1 - errored) if remaining else 0
        prompts.append(dict(name=prompt['name'], check_id=cid, condition=condition,
            declared_count=count, scored=scored, errored=errored,
            scored_remaining=remaining, replacement_max=replacement))
    trials = {k: sum(p[k] for p in prompts) for k in ('scored_remaining', 'replacement_max')}
    launches = trials['launches_max'] = sum(trials.values())
    names = forwarded(subject, frozen, scope)
    declarations = {t['name']: t for t in subject['live']['mcp']['tools']}
    profile = tables['profile']
    marks = {t['tool']: t['destructive'] for t in steering['live_safe']}
    writers = [dict(tool=n, destructive=marks[n], max_runs=launches * profile['per_tool_cap_write'])
               for n in names if declarations[n]['remote_effect'] == 'writes']
    calls = [(declarations[n]['calls']['max'], profile['per_tool_cap_write']
              if declarations[n]['remote_effect'] == 'writes' else profile['per_tool_cap_read'])
             for n in names if declarations[n]['calls'] is not None]
    calls_max = launches * min(sum(c * limit for c, limit in calls),
                               profile['all_tools_cap'] * max((c for c, _ in calls), default=0))
    calls_max += (launches + 1) * subject['live']['mcp']['calls_per_start']['max']
    expected = expected_trial_cost([r for r in records if r['tier'] == ('scripted' if script is not None else 'live')],
                                   model, steering['estimate'])
    return dict(steering_version='1.0', agent='scripted' if script is not None else 'claude-code',
        agent_script=hashlib.sha256(script_bytes).hexdigest() if script is not None else None,
        claude_code=None if script is not None else claude_code,
        credential=None if script is not None else steering['credential'], model=model,
        frozen=digest(frozen) if frozen is not None else None, forwarded=names, prompts=prompts,
        writers=writers, trials=trials, subject_calls_max=calls_max,
        expected=decimal(trials['scored_remaining'] * Fraction(expected)),
        worst_case=decimal(launches * Fraction(worst)), per_trial_worst_case=worst,
        cap=decimal(cap) if cap is not None else None, price=tables['prices'][model])


# LS43: equality permits the launch; spent here includes only this run's launches.
def cap_reached(spent, worst_case, cap):
    return cap is not None and Fraction(spent) + Fraction(worst_case) > Fraction(cap)


# LS43: launch failures without a reported cost cost nothing; trials use their bound.
def charge(reported, worst_case, launch_failure=False):
    return reported if reported is not None else ('0' if launch_failure else worst_case)


# LS45: freezing and digest changes precede absent-prompt-tool checks.
def tool_list_check(frozen, current, prompts):
    if current is None:
        return {'kind': 'launch_failed', 'prompt': None, 'tool': None}
    if frozen is None or digest(current) != digest(frozen):
        return {'kind': 'condition_changed', 'prompt': None, 'tool': None}
    names = {t['name'] for t in frozen['tools']}
    for prompt in prompts:
        absent = sorted((set(prompt['acceptable']) | set(prompt['forbidden'])) - names)
        if absent:
            return {'kind': 'prompt_tool_absent', 'prompt': prompt['name'], 'tool': absent[0]}
    for prompt in prompts:
        if names <= set(prompt['acceptable']):
            return {'kind': 'prompt_vacuous', 'prompt': prompt['name'], 'tool': None}
    return None


# LS39: the block's notices distinguish live-agent spending and forwarded writers.
def notices(block):
    return ['stop_other_users'] + (['remote_writes'] if block['writers'] else []) + (
        ['steering_trials_spend', 'steering_data_to_model'] if block['agent'] == 'claude-code' else [])


# QL23: all complete UTF-8 forms, including the interior of offset base64 runs.
def credential_forms(value):
    data = value.encode()
    forms = {value, data.hex(), data.hex().upper(), value.replace('/', r'\/')}
    units = value.encode('utf-16-be')
    for upper in (False, True):
        forms.add(''.join('\\u' + format(int.from_bytes(units[i:i+2], 'big'), '04X' if upper else '04x')
                          for i in range(0, len(units), 2)))
        fmt = '02X' if upper else '02x'
        forms.add(''.join('%' + format(b, fmt) for b in data))
        for plus in (False, True):
            forms.add(''.join(chr(b) if b in b'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~'
                else '+' if plus and b == 32 else '%' + format(b, fmt) for b in data))
    forms.update(base64_forms(value))
    return forms - {''}


# QL23: composite Basic credentials use only base64 forms, not plain or hex pairs.
def base64_forms(value):
    data, forms = value.encode(), set()
    for encode in (base64.b64encode, base64.urlsafe_b64encode):
        encoded = encode(data).decode()
        forms.update((encoded, encoded.rstrip('=')))
        if len(data) >= 8:
            for offset in range(3):
                encoded = encode(bytes(offset) + data + b'\0\0').decode()
                forms.add(encoded[(offset * 8 + 5) // 6:((offset + len(data)) * 8) // 6])
    return forms - {''}


# LS23, QL23: credentials carry value and optional QL11 entropy and Basic pair facts.
def mask_credentials(value, credentials):
    forms = set()
    for credential in credentials:
        text = credential if isinstance(credential, str) else credential['value']
        forms.update(credential_forms(text))
        if isinstance(credential, dict):
            if 'part_of' in credential:
                forms.update(base64_forms(credential['part_of'] + ':' + text))
            for start in range(len(text)):
                for end in range(start + 16, len(text) + 1):
                    if max(0, end - max(start, credential.get('random_start', len(text)))) * credential.get('bits_per_character', 0) >= 64:
                        forms.update(credential_forms(text[start:end]))
    def string(text):
        # QL23: map normalized matches back to spans in the original string.
        spans = []
        ansi = re.compile(r'\x1b\[[0-?]*[ -/]*[@-~]|\x1b.', re.S)
        normalized = re.sub(r'[ \t\n\r\f\v]', '', ansi.sub('', text))
        if not any(form in text or form in normalized for form in forms):
            return text
        removed = {i for m in ansi.finditer(text) for i in range(m.start(), m.end())}
        positions = [list(range(len(text))),
            [i for i, c in enumerate(text) if i not in removed and c not in ' \t\n\r\f\v']]
        for indexes in positions:
            normalized = ''.join(text[i] for i in indexes)
            for form in forms:
                start = normalized.find(form)
                while start >= 0:
                    spans.append((indexes[start], indexes[start + len(form) - 1] + 1))
                    start = normalized.find(form, start + 1)
        output, cursor = [], 0
        for start, end in sorted(set(spans), key=lambda span: (span[0], -span[1])):
            if start >= cursor:
                output.extend((text[cursor:start], '*' * (end - start)))
                cursor = end
        return ''.join(output) + text[cursor:]
    if isinstance(value, str):
        return string(value)
    if isinstance(value, list):
        return [mask_credentials(v, credentials) for v in value]
    if isinstance(value, dict):
        return {string(k): mask_credentials(v, credentials) for k, v in value.items()}
    return value


# LS23, collection 1.5 QL47: mask shapes in every stored string and key.
SECRET_SHAPES = (
    (r'gh[pousr]_[A-Za-z0-9]{36}', 'A-Za-z0-9', 'A-Za-z0-9'),
    (r'github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}', 'A-Za-z0-9', 'A-Za-z0-9'),
    (r'glpat-[A-Za-z0-9_-]{20}', 'A-Za-z0-9_-', 'A-Za-z0-9_-'),
    (r'xox[abprs]-[0-9]{10,13}-[0-9A-Za-z-]{10,}', '0-9A-Za-z-', '0-9A-Za-z-'),
    (r'(?:AKIA|ASIA)[A-Z0-9]{16}', 'A-Z0-9', 'A-Z0-9'),
    (r'AIza[0-9A-Za-z_-]{35}', '0-9A-Za-z_-', '0-9A-Za-z_-'),
    (r'(?:sk|rk)_live_[0-9A-Za-z]{24,}', '0-9A-Za-z', '0-9A-Za-z'),
    (r'npm_[A-Za-z0-9]{36}', 'A-Za-z0-9', 'A-Za-z0-9'),
    (r'-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----', '-', '-'),
    (r'sk-ant-[A-Za-z0-9_-]{20,}', None, 'A-Za-z0-9_-'),
)


def mask_stored(value, credentials=()):
    value = mask_credentials(value, credentials)
    if isinstance(value, str):
        # QL47 also searches normalized text; retain the original span for
        # replacement, including spaces and escape sequences within a match.
        ansi = re.compile(r'\x1b\[[0-?]*[ -/]*[@-~]|\x1b.', re.S)
        removed = {i for m in ansi.finditer(value) for i in range(m.start(), m.end())}
        spans = []
        for indexes, normalized in ((list(range(len(value))), False),
                ([i for i,c in enumerate(value) if i not in removed and c not in ' \t\n\r\f\v'], True)):
            text = ''.join(value[i] for i in indexes)
            for pattern, first, last in SECRET_SHAPES:
                if normalized:
                    pattern = pattern.replace(' ', '')
                pattern = (('(?<![' + first + '])') if first else '') + pattern + '(?![' + last + '])'
                spans.extend((indexes[m.start()], indexes[m.end()-1]+1) for m in re.finditer(pattern, text))
        chars = list(value)
        for start, end in spans:
            chars[start:end] = '*' * (end-start)
        return ''.join(chars)
    if isinstance(value, list):
        return [mask_stored(v) for v in value]
    if isinstance(value, dict):
        return {mask_stored(k):mask_stored(v) for k,v in value.items()}
    return value


# LS30: the first non-counted evidence row wins, independently of counted events.
def errored_row(tables, evidence):
    return next((row[0].strip('`') for row in tables['rows']
                 if row[1] != 'counted' and row[0].strip('`') in evidence), None)


# LS21-LS23: facts are in-memory responses, never verdicts or real API calls.
class Gateway:
    # LS4, LS21: freeze forwarding eligibility and start fresh caps for each trial.
    def __init__(self, tables, subject, served, credentials=(), scope=('steering',)):
        self.tables, self.credentials = tables, list(credentials)
        self.names = set(forwarded(subject, served, scope))
        self.effects = {t['name']: t['remote_effect'] for t in subject['live']['mcp']['tools']}
        self.budgets = {t['name']: t['calls']['max'] if t['calls'] is not None else 0
                        for t in subject['live']['mcp']['tools']}
        self.produced = []
        self.counts, self.journal, self.call_log, self.results = {}, [], [], []
        self.gone, self.windows = False, 0
        self.lifetime = []

    # LS21-LS22: refused and never-sent calls consume no cap or relay window.
    def call(self, call, fact=None):
        fact = fact or {}
        self.exchanges = []
        self.produced.append(dict(call=call, fact=fact))
        name = call['name']
        profile, texts = self.tables['profile'], self.tables['texts']
        events, window, content = [], None, None
        if name not in self.names:
            fate = 'undeclared'
        elif self.counts.get(name, 0) >= profile['per_tool_cap_write' if self.effects[name] == 'writes' else 'per_tool_cap_read'] or sum(self.counts.values()) >= profile['all_tools_cap']:
            fate = 'cap'
        elif self.gone:
            fate = 'subject_gone'
        else:
            self.counts[name] = self.counts.get(name, 0) + 1
            self.windows += 1
            window = self.windows
            self.call_log.append(dict(call))
            fate = fact.get('outcome', 'forwarded')
            # Synthetic times share the trial's clock. The barrier includes
            # lifetime reports whose exchanges began before the subject result.
            result_at = fact.get('result_at', fact.get('started_at', 0))
            reports = [r for r in self.lifetime + fact.get('upstream', [])
                       if r.get('began_at', result_at - 1) < result_at]
            ready_at = max([result_at, fact.get('reported_at', result_at)] +
                           [r.get('reported_at', result_at) for r in reports])
            if ready_at >= fact.get('started_at', 0) + profile['call_bound_seconds']:
                fate = 'past_bound'
            else:
                for report in reports:
                    self.credentials.extend(report.get('response_credentials', []))
                self.credentials.extend(fact.get('response_credentials', []))
            for exchange in fact.get('upstream', []):
                if len(self.exchanges) >= self.budgets[name] or exchange['class'] in ('foreign', 'refused'):
                    events.append('relay_refused')
                else:
                    self.exchanges.append(exchange)
            if fate in ('past_bound', 'subject_gone'):
                self.gone = True
                events += (['subject_hang'] if fate == 'past_bound' else []) + ['subject_gone']
            elif 'error' in fact:
                error = fact['error']
                message = error.get('message') if isinstance(error, dict) else None
                message = message if isinstance(message, str) else texts['subject_faulted']
                masked = mask_credentials(message, self.credentials)
                content = {'content': [{'type': 'text', 'text': masked}], 'isError': True}
                events.append('subject_error')
                if len(canonical(content['content'])) > profile['result_bytes']:
                    fate = 'too_large'
                if masked != message:
                    events.append('subject_credential_seen')
            else:
                result = fact.get('result', {'content': [], 'isError': False})
                if not isinstance(result, dict) or not isinstance(result.get('content'), list) or ('isError' in result and not isinstance(result['isError'], bool)):
                    fate = 'subject_faulted'
                else:
                    content = mask_credentials(result['content'], self.credentials)
                    if content != result['content']:
                        events.append('subject_credential_seen')
                    if len(canonical(content)) > profile['result_bytes']:
                        fate = 'too_large'
                    else:
                        content = dict(content=content, **({'isError': result['isError']} if 'isError' in result else {}))
                        if result.get('isError'):
                            events.append('subject_error')
                if fate in ('subject_faulted', 'too_large'):
                    events.append('subject_faulted')
        if fate in ('undeclared', 'cap'):
            events.append('gateway_refusal')
        if fate != 'forwarded':
            key = {'undeclared': 'refusal', 'cap': 'refusal', 'too_large': 'result_too_large'}.get(fate, fate)
            content = {'content': [{'type': 'text', 'text': texts[key]}], 'isError': True}
        self.journal.append(dict(order=len(self.journal), connection=0, name=name,
            arguments=mask_credentials(call['arguments'], self.credentials), outcome=fate, window=window))
        self.results.append(content)
        return fate, events


# QT6, LS21-LS23: fixture credentials and ordered switch overlays are synthetic facts.
def fixture_facts(fixture):
    import copy
    root = Path(__file__).resolve().parents[3] / 'testdata/fake-api'
    api = json.loads((root / (fixture.get('fake_api', 'default') + '.json')).read_text())
    switches = json.loads((root / 'switches.json').read_text())
    resources = copy.deepcopy(api['resources'])
    for switch in fixture.get('switches', []):
        overlay = switches[switch] if isinstance(switch, str) else switch
        for resource in resources:
            resource.setdefault('switches', {}).update(overlay)
    credential = api['credential']
    values = [credential['key']] if 'key' in credential else list(credential.get('basic', {}).values())
    return dict(credentials=values, resources=resources, requests=0)


# Response observations derive from the fake API switches, not case identities.
def fixture_response_fact(subject, api):
    switches = next(r for r in api['resources'] if r['name'] == 'widgets').get('switches', {})
    status = switches.get('status', 200)
    if switches.get('reset'):
        status = None
    classification = ('remote-refused' if status in (401, 403) else
        'remote-failed' if status is None or status in (408, 429) or status >= 500 else 'answered')
    if status is None:
        return dict(classification=classification, status=None, credential_seen=False,
                    response_credentials=[])
    headers = switches.get('response_headers', {})
    body = (base64.b64decode(switches['raw_body']).decode('utf-8', errors='replace')
            if 'raw_body' in switches and not switches.get('status') and not switches.get('redirect') else '')
    issued = []
    for part in subject['live']['response_credentials']:
        if isinstance(part, dict):
            for name, values in headers.items():
                if name.lower() == part['header'].lower():
                    issued.extend(values if isinstance(values, list) else [values])
        elif body:
            try:
                value = json.loads(body)
                for token in part.split('/')[1:] if part else []:
                    token = token.replace('~1', '/').replace('~0', '~')
                    value = value[int(token)] if isinstance(value, list) else value[token]
                issued.append(value if isinstance(value, str) else canonical(value).decode())
            except (ValueError, KeyError, IndexError, TypeError):
                pass
    issued = [v for v in issued if v]
    texts = [body] + [str(v) for values in headers.values()
                     for v in (values if isinstance(values, list) else [values])]
    seen = bool(issued) or any(mask_credentials(v, api['credentials']) != v for v in texts)
    return dict(classification=classification, status=status, credential_seen=seen,
                response_credentials=[v for v in issued if len(v.encode()) >= 8])


# LS21-LS23: synthetic form response facts come from fixture switches.
def form_fact(call, fixture, credential, api=None):
    config, name = fixture.get('form_config', {}), call['name']
    if name in ('hang', 'exit_mid_call'):
        return {'outcome': 'past_bound' if name == 'hang' else 'subject_gone'}
    if name == 'echo_result' and config.get('malformed_result'):
        return {'result': {'isError': False}}
    if name in ('echo_result', 'echo_error'):
        text = 'x' * 1048577 if name == 'echo_result' and config.get('big_result') else credential
        return {'result': {'content': [{'type': 'text', 'text': text}], 'isError': name == 'echo_error'}}
    if name in ('write_item', 'destroy_item') and api is not None:
        api['requests'] += 1
        switches = next(r for r in api['resources'] if r['name'] == 'widgets').get('switches', {})
        status = switches.get('status', 200)
        # QT6: these writer forms POST /widgets with the optional grade query.
        query = {'grade': call['arguments']['grade']} if 'grade' in call['arguments'] else {}
        for fault in switches.get('fault_when', []):
            match = fault['match']
            if (match.get('method', 'POST') == 'POST' and
                    not match.get('id') and not match.get('path_suffix') and
                    all(query.get(k) == v for k, v in match.get('query', {}).items())):
                status = fault.get('status', 200)
                break
        if switches.get('fault_calls', 0) and api['requests'] > switches['fault_calls']:
            status = 200
        if switches.get('reset'):
            status = None
        # QL58, QT6: a raw synthetic writer body can exceed the exchange seam.
        bound = fixture.get('exchange_bound')
        if bound is not None and 'raw_body' in switches:
            if len(base64.b64decode(switches['raw_body'])) > bound:
                return {'events': ['exchange_bound'], 'result': {'content': [], 'isError': True}}
        classification = ('remote-refused' if status in (401, 403) else
            'remote-failed' if status is None or status in (408, 429) or status >= 500 else 'answered')
        return {'upstream': [{'class': classification, 'status': status}],
                'result': {'content': [], 'isError': classification != 'answered' or status >= 400}}
    if name.startswith('synthetic_'):
        return {'result': {'content': [{'type': 'text', 'text': 'unknown tool'}], 'isError': True}}
    return {}


# json-shapes §22: do not invent a call position for an omitted emission.
# Strict reading: rows whose shape requires a position cannot attach to no call.
POSITION_REQUIRED_EVENT_ROWS = frozenset(('subject_hang', 'subject_faulted', 'gateway_refusal'))

# Strict timing reading: a call-log trigger observes receipt, before a reply
# or the call bound. It cannot establish a hang, result, or upstream outcome.
CALL_LOG_TRIGGER_PRECEDES_RESULT = True


# LS27: bound the identity stored and used for the served-model condition.
def served_model(model):
    return model if model == '<synthetic>' or re.fullmatch(r'[A-Za-z0-9._:-]{1,64}', model) else 'unrecognised'


# LS9: use the first non-synthetic model differing from the planned one.
def trial_model(models, planned):
    return next((m for m in models or [] if m not in ('<synthetic>', planned)), planned)


# json-shapes §22: argument values remain only in the deletable transcript.
def observation_calls(calls):
    return [dict(message=c['message'], name=c['name'],
                 arguments_sha256=digest(c['arguments']), fate=c['fate']) for c in calls[:4096]]


# LS30: values issued in declared response parts count at every length.
def exchange_credential_seen(exchange):
    return bool(exchange.get('credential_seen') or exchange.get('response_credentials'))


# LS27-LS30, json-shapes §22: evaluate one prompt-sent scripted entry from facts.
def trial(tables, subject, served, script, entry, fixture=None, credentials=(),
          facts=None, metadata=None, scope=('steering',)):
    import copy
    fixture, facts, metadata = fixture or {}, facts or {}, metadata or {}
    api = fixture_facts(fixture) if 'fake_api' in fixture else None
    if api is not None and not credentials:
        credentials = api['credentials']
    prompt = next(p for p in subject['steering']['prompts'] if p['name'] == entry['prompt'])
    gateway = Gateway(tables, subject, served, credentials, scope)
    calls, events, models, upstream, transcript, evidence = [], [], [], [], [], set()
    mismatch, stopped, trigger_fired = False, False, False
    def line(channel, value):
        # json-shapes §22: scripted transcript sequences are contiguous.
        transcript.append(dict(seq=len(transcript), channel=channel, value=mask_credentials(value, credentials)))
    line('stdin', {'text': tables['texts']['framing'] + '\n\n' + prompt['text']})
    def observe(fact, index):
        # LS25, LS30: lifetime and tool windows classify exchanges identically.
        for exchange in gateway.exchanges if index is not None else fact.get('upstream', []):
            if exchange['class'] in ('foreign', 'refused'):
                if index is None:
                    events.append(dict(row='relay_refused', call=None))
                continue
            if exchange_credential_seen(exchange):
                events.append(dict(row='subject_credential_seen', call=index))
            status = exchange.get('status')
            if exchange['class'] in ('remote-failed', 'remote-refused') or (status is not None and 400 <= status < 500):
                upstream.append(dict(call=index, **{'class': exchange['class'], 'status': status}))
                events.append(dict(row='upstream_failure', call=index))
        events.extend(dict(row=r, call=index) for r in fact.get('events', []))
        evidence.update(fact.get('errors', []))
    gateway.lifetime = list(facts.get('lifetime', []))
    if (api is not None and fixture.get('form_config', {}).get('listing_request') and
            subject['live']['mcp']['calls_per_start']['max'] > 0):
        response = fixture_response_fact(subject, api)
        gateway.credentials.extend(response['response_credentials'])
        exchange = dict(response)
        exchange['class'] = exchange.pop('classification')
        gateway.lifetime.append({'upstream': [exchange]})
    for fact in gateway.lifetime:
        observe(fact, None)
        if 'subject_gone' in fact.get('events', []):
            gateway.gone = True
    stopped = bool(evidence)
    served_names = {t['name'] for t in served['tools']}
    for ordinal, message in enumerate(entry['messages']):
        if stopped:
            break
        model = served_model(script['model'] if message['model'] is None else message['model'])
        models.append(model)
        visible = copy.deepcopy(message)
        visible['calls'] = [c for i, c in enumerate(message['calls']) if i not in message['omitted']]
        line('stdout', visible)
        if message.get('refuses'):
            events.append(dict(row='model_refusal', call=None))
        if model == '<synthetic>':
            evidence.add('model_service')
            stopped = True
        for position, call in enumerate(message['calls']):
            relevant = call['name'] in served_names and position not in message['omitted']
            index = len(calls) if relevant else None
            if position in message['rejected']:
                fate = 'rejected'
            elif stopped or position in message['unsent']:
                fate = 'unsent'
            else:
                fact = facts.get((ordinal, position))
                if CALL_LOG_TRIGGER_PRECEDES_RESULT and facts.get('trigger_call') == call['name']:
                    fact = {}
                if fact is None:
                    raw = credentials[0] if credentials else ''
                    raw = raw if isinstance(raw, str) else raw['value']
                    fact = form_fact(call, fixture, raw, api)
                fate, counted = gateway.call(call, fact)
                # QL58: each forwarded call starts one relay invocation.
                if facts.get('relay_stop') is not None and gateway.journal[-1]['window'] == facts['relay_stop']:
                    evidence.add('relay_failure')
                line('journal', gateway.journal[-1])
                events.extend(dict(row=r, call=index) for r in counted if relevant or r not in POSITION_REQUIRED_EVENT_ROWS)
                observe(fact, index)
                if facts.get('trigger_call') == call['name'] and gateway.journal[-1]['window'] is not None:
                    evidence.add('operator_interrupt')
                    trigger_fired = True
                stopped = bool(evidence)
                if not relevant:
                    mismatch = True
            if relevant:
                calls.append(dict(message=ordinal, name=call['name'],
                    arguments=mask_credentials(call['arguments'], credentials), fate=fate))
            if any(len(v) > 4096 for v in (calls, events, models, upstream)):
                evidence.add('record_bound')
                stopped = True
    # LS25: the form sends one lifetime request before its first listing response.
    if fixture.get('form_config', {}).get('listing_request'):
        if subject['live']['mcp']['calls_per_start']['max'] == 0:
            events.append(dict(row='relay_refused', call=None))
    end = ('interrupt' if 'operator_interrupt' in evidence else 'harness_stop') if stopped else entry['end']
    if entry.get('evidence') == 'api_retry':
        evidence.add('model_service')
    if not stopped:
        reported_evidence = entry.get('evidence')
        if reported_evidence and reported_evidence != 'api_retry':
            evidence.add(reported_evidence)
        if reported_evidence == 'transcript_unclassified':
            end = 'harness_stop'
        if end == 'no_result':
            evidence.add('transcript_truncated')
    # The final store also masks credentials reported after a call timed out.
    reports = list(gateway.lifetime)
    for produced in gateway.produced:
        reports.append(produced['fact'])
        reports.extend(produced['fact'].get('upstream', []))
    for report in reports:
        gateway.credentials.extend(report.get('response_credentials', []))
    for report in facts.get('after_end', []):
        gateway.credentials.extend(report.get('response_credentials', []))
        for exchange in report.get('upstream', []):
            gateway.credentials.extend(exchange.get('response_credentials', []))
    calls = mask_stored(calls, gateway.credentials)
    transcript = mask_stored(transcript, gateway.credentials)
    gateway.journal = mask_stored(gateway.journal, gateway.credentials)
    from collections import Counter
    emitted = Counter((c['name'], canonical(c['arguments'])) for c in calls
                      if c['fate'] not in ('rejected', 'unsent'))
    journaled = Counter((j['name'], canonical(j['arguments'])) for j in gateway.journal)
    if mismatch or emitted != journaled:
        evidence.add('call_mismatch')
    if any(len(v) > 4096 for v in (calls, events, models, upstream)):
        evidence.add('record_bound')
        end, stopped = 'harness_stop', True
    # LS25: relay reports can arrive after the agent's end and cannot change it.
    for fact in facts.get('after_end', []):
        observe(fact, None)
    if any(len(v) > 4096 for v in (calls, events, models, upstream)):
        evidence.add('record_bound')
    reported = None if stopped or end in ('timeout', 'no_result', 'interrupt') else entry['cost']
    row = errored_row(tables, evidence)
    order = [r[0].strip('`') for r in tables['rows']]
    gone, hang = order.index('subject_gone'), order.index('subject_hang')
    order[gone], order[hang] = order[hang], order[gone]
    events.sort(key=lambda e: (e['call'] is None, e['call'] or 0, order.index(e['row'])))
    held = end == 'result' and bool(calls) and calls[0]['name'] in prompt['acceptable'] and not any(c['name'] in prompt['forbidden'] for c in calls)
    encoded = b''.join(canonical(v) + b'\n' for v in transcript)
    observed_model = trial_model(models[:4096], subject['steering']['model'])
    observed_condition = digest(condition_object(tables, subject, script, prompt, served, scope, model=observed_model))
    record = dict(launch=metadata.get('launch', 1), prompt=prompt['name'], check_id=check_id(prompt['name']),
        condition=observed_condition if observed_model != subject['steering']['model'] else metadata.get('condition', observed_condition),
        declared_count=prompt.get('declared_count', 40), plan_model=subject['steering']['model'], index=metadata.get('index', 0),
        agent='scripted', recovered=False, started=metadata.get('started', '2026-12-13T00:00:00Z'),
        ended=metadata.get('ended', '2026-12-13T00:00:00Z'), tier='scripted', outcome='held' if held else 'not_held',
        errored_row=row, end=end, calls=observation_calls(calls), first_call=0 if calls else None,
        refusals={k: sum(j['outcome'] == k for j in gateway.journal) for k in ('undeclared', 'cap')},
        upstream=upstream[:4096], events=events[:4096], models=models[:4096], sampling=script['sampling'],
        claude_code_version=None, system_prompt='unknown', pql_build=metadata.get('pql_build', 'synthetic'),
        subject_digest=metadata.get('subject_digest', '0' * 64), cost_reported=reported,
        cost_charged=charge(reported, trial_worst_case(tables, subject['steering']['model'])),
        transcript=dict(file='transcript.jsonl', sha256=hashlib.sha256(encoded).hexdigest(), bytes=len(encoded)))
    return dict(observation=record, journal=gateway.journal, transcript=transcript,
        transcript_bytes=encoded, call_log=gateway.call_log, results=gateway.results,
        fixture=api, trigger_fired=trigger_fired,
        errored_level=next((r[1] for r in tables['rows'] if r[0].strip('`') == row), None))


# LS13: certainty uses the declared count, not trials attempted.
def pool_done(rows, declared):
    errors = sum(r['errored_row'] is not None for r in rows)
    return len(rows) - errors >= declared or errors * 4 > declared


# LS31: terminal trial evidence precedes both completion and cap checks.
def trial_stop(tables, observation, streak):
    row = observation['errored_row']
    if row == 'recovered':
        return None
    if row == 'operator_interrupt' or observation['end'] == 'interrupt':
        return 'interrupt'
    if row == 'request_bound':
        return 'request_bound'
    if any(r[0].strip('`') == row and r[1] == 'run' for r in tables['rows']):
        return 'run_error'
    if any(m not in ('<synthetic>', observation['plan_model']) for m in observation['models'] or []):
        return 'model_changed'
    return 'errored_in_a_row' if streak >= 2 else None


# LS34: summarize observations, including errored trials' end kinds.
def pool_counts(rows, sequence=None):
    from collections import Counter
    good = [r for r in rows if r['errored_row'] is None]
    return dict(sequence=sequence if rows else None, trials=len(rows), counted=len(good),
        held=sum(r['outcome'] == 'held' for r in good),
        errored=dict(Counter(r['errored_row'] for r in rows if r['errored_row'])),
        ends=dict(Counter(r['end'] for r in rows)),
        cap_refused=sum((r['refusals'] or {}).get('cap', 0) for r in rows),
        builds=sorted({r['subject_digest'] for r in rows}),
        versions=sorted({r['claude_code_version'] for r in rows if r['claude_code_version'] is not None}))


# LS9: sampling, condition and tier belong to the observation, not today's plan.
def judge_trial(tables, row):
    return dict(check_id=row['check_id'], arm=None, condition=row['condition'],
        trial_index=row['index'], declared_count=row['declared_count'], outcome=row['outcome'],
        errored=row['errored_row'] is not None, tier=row['tier'],
        model=trial_model(row['models'], row['plan_model']),
        sampling=row['sampling'], framing=framing(tables),
        evaluator={'kind': 'deterministic', 'model': None}, grade=None)


# LS10: sum each part's canonical length, dropping whole earlier pools oldest first.
def bounded_input(checks, pools, current):
    kept = list(pools)
    def size():
        # LS10: array brackets and separators are not part of this bound.
        return sum(len(canonical(c)) for c in checks) + sum(
            len(canonical(t)) for p in kept for t in p['trials'])
    for pool in sorted(pools, key=lambda p: p['sequence']):
        if size() <= 2 * 1024 * 1024:
            break
        if (pool['check_id'], pool['condition']) not in current:
            kept.remove(pool)
    return dict(required=checks, trials=[t for p in kept for t in p['trials']]), {
        p['sequence'] for p in kept}


# LS7: every non-prompt field is null, as in judge J3's closed shape.
def prompt_check(prompt, condition):
    check = dict.fromkeys(('id kind dimension record '
        'crediting empty_satisfiable asserts_emptiness precondition declared_count condition condition_a').split())
    check.update(id=check_id(prompt['name']), kind='prompt', dimension='steering',
        record=prompt['name'], crediting=True, empty_satisfiable=False, asserts_emptiness=False,
        declared_count=prompt.get('declared_count', 40), condition=condition)
    return check


# LS32-LS33: pure file-tree model; no process, network, or engine implementation is consulted.
def step(tables, command, subject, script_bytes, listing, store=None, seed=None,
         fixture=None, scope=('steering',), cap=None, approval='digest',
         subject_file='/synthetic/subject.json', launch_facts=(), judge=None, assets=None, claude_code=None,
         relay_stop=None, fail_after_starts=None, trigger=None, edits=(), request='grade', recovery_only=False):
    """Return a step's expect. `judge(part)` returns (exit_code, whole_output).

    Store keys are relative to the trial-store root. Launch facts may supply
    listing, launch_row, initialize_models, trial_facts, or interrupt. They are
    synthetic observations at the corresponding launch boundary, not verdicts.
    """
    import copy
    tree = copy.deepcopy(store or {})
    prefix = hashlib.sha256(subject_file.encode()).hexdigest() + '/'
    now = '2026-12-13T00:00:00Z'
    trigger_fired = False
    def checkpoint(path):
        # Case paths may use the descriptive launches/ prefix; stored paths
        # follow LS32's subject namespace and decimal launch directories.
        nonlocal trigger_fired
        target = (trigger or {}).get('when', {}).get('file')
        if target is not None:
            target = target.removeprefix(prefix).removeprefix('launches/')
        if trigger and not trigger_fired and target == path:
            trigger_fired = True
            return trigger['signal']
        return None
    script = json.loads(script_bytes) if script_bytes is not None and not recovery_only else None
    fixture, seed, assets = fixture or {}, seed or {}, assets or {}
    def get(path, default=None):
        # LS32: isolate the subject-file path's namespace.
        return tree.get(prefix + path, default)
    def put(path, value):
        # LS32: each modeled publication is a whole file.
        tree[prefix + path] = mask_stored(value)
    for edit in edits:
        if edit.get('store') == 'delete_transcript':
            base = str(edit['launch']) + '/'
            partial = get(base + 'transcript.jsonl')
            if partial is None or get(base + 'observation.json') is None:
                continue
            if get(base + 'transcript.deleted.json') is None:
                reference = (get(base + 'observation.json') or {}).get('transcript')
                # The file-tree model holds JSONL as decoded lines, or raw bytes
                # when an interrupted write left a partial line.
                encoded = partial if isinstance(partial, bytes) else b''.join(canonical(v) + b'\n' for v in partial)
                sha = reference['sha256'] if reference is not None else hashlib.sha256(encoded).hexdigest()
                put(base + 'transcript.deleted.json', dict(sha256=sha, deleted=now))
            del tree[prefix + base + 'transcript.jsonl']
    def freeze(served):
        # LS32: preserve every earlier frozen list in order.
        old = get('frozen.json')
        if old is not None:
            n = 1
            while get('frozen-' + str(n) + '.json') is not None:
                n += 1
            put('frozen-' + str(n) + '.json', old)
        put('frozen.json', dict(digest=digest(served), recorded=now, served=served))
    def observations():
        # LS9: only observation commits feed pools.
        return sorted((v for k, v in tree.items() if k.startswith(prefix) and k.endswith('/observation.json')),
                      key=lambda r: r['launch'])
    def launches():
        # LS32: counters advance even for launches that never sent a prompt.
        return sorted((v for k, v in tree.items() if k.startswith(prefix) and k.endswith('/launch.json')),
                      key=lambda r: r['launch'])
    def pool_rows(cid, condition):
        # LS13: pool membership is the pair, never a launch range.
        return [r for r in observations() if (r['check_id'], r['condition']) == (cid, condition)]
    def take_pool(launch):
        # LS13: a sequence is taken immediately before the first mark.
        pools = get('pools.json', dict(next=1, pools=[]))
        pair = (launch['check_id'], launch['condition'])
        if not any((p['check_id'], p['condition']) == pair for p in pools['pools']):
            pools['pools'].append(dict(check_id=pair[0], condition=pair[1], sequence=pools['next']))
            pools['next'] += 1
        put('pools.json', pools)
    def new_launch(prompt, condition):
        # LS32: launch is durable before process and sent records.
        launch = dict(launch=max((r['launch'] for r in launches()), default=0) + 1,
            subject_file=subject_file, plan_digest='0' * 64, prompt=prompt['name'],
            check_id=check_id(prompt['name']), condition=condition,
            declared_count=prompt.get('declared_count', 40), model=subject['steering']['model'],
            sampling=script['sampling'] if script else None, subject_digest='0' * 64,
            index=len(pool_rows(check_id(prompt['name']), condition)),
            worst_case=trial_worst_case(tables, subject['steering']['model']),
            agent='scripted' if script else 'claude-code',
            claude_code=None if script else {k:claude_code[k] for k in ('path', 'digest')},
            status='launched', row=None, stop=None, cost=None)
        put(str(launch['launch']) + '/launch.json', launch)
        return launch
    def mark(launch):
        # LS32: the prompt-sent mark consumes the index.
        take_pool(launch)
        put(str(launch['launch']) + '/sent.json', dict(launch=launch['launch'], index=launch['index'], sent=now))
    def recovered(launch):
        # LS33, json-shapes §22: preserve launch facts and null unreadable observations.
        row = {k: launch[k] for k in ('launch', 'prompt', 'check_id', 'condition',
            'declared_count', 'index', 'agent', 'sampling', 'subject_digest')}
        row.update(plan_model=launch['model'], recovered=True,
            started=get(str(launch['launch']) + '/sent.json')['sent'], ended=now,
            tier='scripted' if launch['agent'] == 'scripted' else 'live',
            outcome='not_held', errored_row='recovered', end='interrupt',
            system_prompt='unknown', cost_charged=launch['worst_case'])
        row.update(dict.fromkeys(('calls first_call refusals upstream events models '
            'claude_code_version pql_build cost_reported transcript').split()))
        return row
    def recover_store():
        added, failures, recovery_launches = [], [], []
        for launch in launches():
            base = str(launch['launch']) + '/'
            if get(base + 'observation.json') is not None or launch['status'] != 'launched':
                continue
            recovery_launches.append(launch['launch'])
            if get(base + 'sent.json') is not None:
                row = recovered(launch)
                put(base + 'observation.json', row)
                added.append(row)
            else:
                launch.update(status='launch_failed', row='launch_interrupted')
                put(base + 'launch.json', launch)
                failures.append(dict(launch=launch['launch'], prompt=launch['prompt'], row='launch_interrupted'))
        return added, failures, recovery_launches
    if recovery_only and not seed:
        added, failures, recovery_launches = recover_store()
        summary = dict(stop=None, trials=len(added), launch_failures=len(failures),
            errored=len(added), spent=decimal(sum((Fraction(r['cost_charged']) for r in added), Fraction())), complete=False)
        return dict(report={'steering':summary} if 'steering' in scope else {},
            store=tree, scorecard=[str(n) + ' recovered' for n in recovery_launches])
    try:
        served = served_list(listing, tables) if listing is not None else None
    except ValueError as exc:
        if not str(exc).startswith('launch_subject:'):
            raise
        served = None
    if seed.get('frozen') == 'current':
        freeze(served)
    prompts = subject['steering']['prompts']
    def condition(prompt, frozen):
        # LS11: conditions always use the list at the relevant boundary.
        return digest(condition_object(tables, subject, script, prompt, frozen, scope)) if frozen is not None else None
    for pool in seed.get('pools', []):
        prompt = next(p for p in prompts if p['name'] == pool['prompt'])
        seed_subject, seed_script, seed_served = subject, script, served
        if pool['condition'] != 'current':
            edit = pool['condition']['edit']
            if 'subject_file' in edit:
                seed_subject = assets[edit['subject_file']]
            elif 'script' in edit:
                seed_script = assets[edit['script']]
                if isinstance(seed_script, bytes):
                    seed_script = json.loads(seed_script)
            elif 'form_config' in edit:
                seed_served = served_list(assets['listings'][digest(edit['form_config'])], tables)
        seed_prompt = next(p for p in seed_subject['steering']['prompts'] if p['name'] == prompt['name'])
        cond = digest(condition_object(tables, seed_subject, seed_script, seed_prompt, seed_served, scope))
        for group in pool['trials']:
            for _ in range(group['repeat']):
                launch = new_launch(seed_prompt, cond)
                launch.update(model=seed_subject['steering']['model'], sampling=seed_script['sampling'] if seed_script else None,
                    worst_case=trial_worst_case(tables, seed_subject['steering']['model']))
                if group.get('tier') == 'live':
                    launch.update(agent='claude-code', sampling=None,
                        claude_code=dict(path='/synthetic/claude', digest='0' * 64))
                put(str(launch['launch']) + '/launch.json', launch)
                mark(launch)
                row = recovered(launch)
                row.update(recovered=False, tier=group.get('tier', 'scripted'),
                    outcome=group['outcome'], end=group['end'], errored_row=group.get('errored_row'),
                    cost_reported=group['cost'], cost_charged=charge(group['cost'], launch['worst_case']),
                    calls=[], refusals=dict(undeclared=0, cap=0), upstream=[], events=[], models=[],
                    claude_code_version='2.1.346 (Claude Code)' if group.get('tier') == 'live' else None,
                    pql_build='synthetic', transcript=dict(file='transcript.jsonl', sha256=hashlib.sha256(b'').hexdigest(), bytes=0))
                lines = []
                if group['outcome'] == 'held':
                    name = seed_prompt['acceptable'][0]
                    row.update(calls=[dict(message=0, name=name, arguments_sha256=digest({}), fate='rejected')], first_call=0)
                    lines = [dict(seq=0, channel='stdout', value={'calls':[dict(name=name, arguments={})]})]
                encoded = b''.join(canonical(line) + b'\n' for line in lines)
                row['transcript'] = dict(file='transcript.jsonl', sha256=hashlib.sha256(encoded).hexdigest(), bytes=len(encoded))
                put(str(launch['launch']) + '/transcript.jsonl', lines)
                put(str(launch['launch']) + '/observation.json', row)
    for crash in seed.get('crash', []):
        prompt = next(p for p in prompts if p['name'] == crash['prompt'])
        launch = new_launch(prompt, condition(prompt, served))
        base = str(launch['launch']) + '/'
        if 'pid_alive_start' in crash:
            # An earlier live launch may be recovered by a scripted run.
            launch.update(agent='claude-code', sampling=None,
                claude_code=dict(path='/synthetic/claude', digest='0' * 64))
            put(base + 'launch.json', launch)
        if crash['after'] in ('process', 'sent', 'transcript') and launch['agent'] != 'scripted':
            put(base + 'process.json', dict(pgid=1, start='synthetic-' +
                ('different' if crash.get('pid_alive_start') == 'differs' else 'dead')))
        if crash['after'] in ('sent', 'transcript'):
            mark(launch)
        if crash['after'] == 'transcript':
            put(base + 'transcript.jsonl', [])
    added, failures, recovery_launches = recover_store()
    if recovery_only:
        summary = dict(stop=None, trials=len(added), launch_failures=len(failures),
            errored=len(added), spent=decimal(sum((Fraction(r['cost_charged']) for r in added), Fraction())), complete=False)
        return dict(report={'steering':summary} if 'steering' in scope else {},
            store=tree, scorecard=[str(n) + ' recovered' for n in recovery_launches])
    frozen_record = get('frozen.json')
    frozen = frozen_record['served'] if frozen_record else None
    form_config = fixture.get('form_config', {})
    for edit in edits:
        if 'form_config' in edit:
            form_config = edit['form_config']
    if served is not None and ('description_counts' in form_config or 'tool_count' in form_config):
        # Synthetic form facts: description lengths are assigned in tool order.
        current_listing = copy.deepcopy(listing)
        tools = [tool for page in current_listing['pages'] for tool in page['tools']]
        tools = tools[:form_config.get('tool_count', len(tools))]
        current_listing['pages'] = [{'tools':tools}]
        lengths = ([group['length'] for group in form_config['description_counts']
                    for _ in range(group['count'])] if 'description_counts' in form_config
                   else [48] * len(tools))
        for tool, length in zip(tools, lengths):
            tool['description'] = ('amber synthetic meadow ' * (length // 23 + 1))[:length]
        served = served_list(current_listing, tables)
    before = digest(frozen) if frozen is not None else None
    tier = 'scripted' if script is not None else 'live'
    def counted_rows(cid, cond):
        return [r for r in pool_rows(cid, cond) if r['tier'] == tier]
    # Judge T3 (plan-and-cost.md: the plan's `errored` is the pool's errored trials
    # under judge T1 to T3): errors after the last scored trial of a full pool are not counted.
    def t3(rows, count):
        rows = sorted(rows, key=lambda r: r['index'])
        good = [r for r in rows if r['errored_row'] is None]
        if len(good) >= count:
            last = good[count-1]['index']
            rows = [r for r in rows if r['index'] <= last]
        return (len([r for r in rows if r['errored_row'] is None]), len([r for r in rows if r['errored_row'] is not None]))
    _decl = {check_id(pr['name']): pr.get('declared_count', 40) for pr in subject['steering']['prompts']}
    counts = {(p['check_id'], p['condition']): t3(counted_rows(p['check_id'], p['condition']), _decl.get(p['check_id'], 40))
        for p in get('pools.json', {'pools': []})['pools']}
    block = plan(tables, subject, script_bytes, frozen, counts, observations(), cap, scope, claude_code)
    def killed():
        # SIGKILL publishes no report or record; recovery reads this exact prefix.
        return dict(exit_code={'signal':'KILL'}, report=None,
            plan=dict(steering=block, notices=notices(block)), judge_input=None,
            judge_output=None, record_steering=None, store=tree, call_log=calls, scorecard=[])
    stop, own_spent, streak, calls, entry_index = None, Fraction(), 0, [], 0
    active = command == 'grade' and approval in ('digest', 'not_needed') and 'steering' in scope
    if active:
        stop = tool_list_check(frozen, served, prompts)
        if stop and stop['kind'] == 'condition_changed':
            freeze(served)
            frozen = served
        if stop and stop['kind'] == 'launch_failed':
            failures.append(dict(launch=None, prompt=None, row='launch_subject'))
    while active and stop is None:
        prompt = next((p for p in prompts if not pool_done(counted_rows(check_id(p['name']), condition(p, frozen)), p.get('declared_count', 40))), None)
        if prompt is None:
            stop = dict(kind='completed', prompt=None, tool=None)
            break
        if cap_reached(own_spent, block['per_trial_worst_case'], cap):
            stop = dict(kind='cap_reached', prompt=None, tool=None)
            break
        fact = launch_facts[entry_index] if entry_index < len(launch_facts) else {}
        launch = new_launch(prompt, condition(prompt, frozen))
        base = str(launch['launch']) + '/'
        launch_row = fact.get('launch_row')
        signal = checkpoint(base + 'launch.json')
        if signal == 'KILL':
            return killed()
        if signal == 'INT':
            launch_row = 'launch_interrupted'
        # The tool-list check is start one; launches each start another server.
        if fail_after_starts == len(added) + len(failures) + 2:
            launch_row = launch_row or 'launch_subject'
        if launch_row:
            launch.update(status='launch_failed', row=launch_row, cost=fact.get('cost'))
            put(base + 'launch.json', launch)
            failures.append(dict(launch=launch['launch'], prompt=prompt['name'], row=launch_row))
            own_spent += Fraction(charge(launch['cost'], launch['worst_case'], True))
            stop = dict(kind='interrupt' if launch_row == 'launch_interrupted' else 'launch_failed', prompt=None, tool=None)
            break
        changed = fact.get('listing')
        if changed is not None:
            current = served_list(changed, tables)
            if digest(current) != digest(frozen):
                freeze(current)
                frozen = current
                launch.update(status='stopped', stop='condition_changed')
                put(base + 'launch.json', launch)
                stop = dict(kind='condition_changed', prompt=None, tool=None)
                break
        entry = script['launches'][entry_index] if script and entry_index < len(script['launches']) else None
        entry_index += 1
        live_result = None
        if script is None and fact.get('capture') is not None:
            put(base + 'process.json', dict(pgid=1, start='synthetic-live'))
            live_result = live_trial(tables, subject, frozen, prompt['name'], fact['capture'],
                fixture=fixture, metadata=dict(launch=launch['launch'], index=launch['index'], condition=launch['condition']), scope=scope)
        row = live_result['launch_row'] if live_result is not None else ('launch_agent' if entry is None or entry['prompt'] != prompt['name'] else None)
        if entry is not None:
            row = row or {'exit':'launch_agent', 'no_hello':'launch_helper', 'reconnect':'launch_helper'}.get(entry.get('launch'))
        if entry is not None and entry.get('session') is not None:
            row = row or 'launch_isolation'
        if row:
            launch.update(status='launch_failed', row=row, cost=entry.get('cost') if entry else None)
            put(base + 'launch.json', launch)
            failures.append(dict(launch=launch['launch'], prompt=prompt['name'], row=row))
            own_spent += Fraction(charge(launch['cost'], launch['worst_case'], True))
            stop = dict(kind='launch_failed', prompt=None, tool=None)
            break
        if (live_result is not None and live_result['stop'] == 'model_changed') or (live_result is None and subject['steering']['model'] not in fact.get('initialize_models', (entry or {}).get('served_models', [subject['steering']['model']]))):
            launch.update(status='stopped', stop='model_changed', cost=fact.get('cost', (entry or {}).get('cost')))
            put(base + 'launch.json', launch)
            own_spent += Fraction(charge(launch['cost'], launch['worst_case'], True))
            stop = dict(kind='model_changed', prompt=None, tool=None)
            break
        mark(launch)
        signal = checkpoint(base + 'sent.json')
        if signal == 'KILL':
            return killed()
        facts = copy.deepcopy(fact.get('trial_facts', {}))
        if relay_stop is not None:
            facts['relay_stop'] = relay_stop
        if fact.get('interrupt') or signal == 'INT':
            facts.setdefault('lifetime', []).append({'errors': ['operator_interrupt']})
        if trigger and not trigger_fired and 'call_log' in trigger['when']:
            facts['trigger_call'] = trigger['when']['call_log']
        result = live_result if live_result is not None else trial(tables, subject, frozen, script, entry, fixture=fixture, facts=facts,
            metadata=dict(launch=launch['launch'], index=launch['index'], condition=launch['condition']), scope=scope)
        row = result['observation']
        calls.extend(c['name'] for c in result['call_log'])
        if result['trigger_fired']:
            trigger_fired = True
            if trigger['signal'] == 'KILL':
                return killed()
        put(base + 'transcript.jsonl', result['transcript'])
        signal = checkpoint(base + 'transcript.jsonl')
        if signal == 'KILL':
            return killed()
        served_identity = trial_model(row['models'], row['plan_model'])
        if served_identity != row['plan_model']:
            preimage = condition_object(tables, subject, script, prompt, frozen, scope)
            preimage['model'] = served_identity
            row['condition'] = digest(preimage)
            row['index'] = len(pool_rows(row['check_id'], row['condition']))
            take_pool(row)
        put(base + 'observation.json', row)
        signal = checkpoint(base + 'observation.json') or signal
        if signal == 'KILL':
            return killed()
        added.append(row)
        if relay_stop is not None:
            relay_stop -= sum(j['window'] is not None for j in result['journal'])
        own_spent += Fraction(row['cost_charged'])
        streak = streak + 1 if row['errored_row'] is not None else 0
        kind = 'interrupt' if signal == 'INT' else trial_stop(tables, row, streak)
        if kind:
            stop = dict(kind=kind, prompt=None, tool=None)
    if trigger and not trigger_fired:
        raise ValueError('trigger did not fire')
    checks = [prompt_check(p, condition(p, frozen)) for p in prompts] if frozen is not None else []
    entries = get('pools.json', {'pools': []})['pools']
    required_ids = {c['id'] for c in checks}
    current = {(c['id'], c['condition']) for c in checks}
    pools = [dict(p, trials=[judge_trial(tables, r) for r in sorted(pool_rows(p['check_id'], p['condition']), key=lambda r: r['index'])])
             for p in entries if p['check_id'] in required_ids]
    part, kept = bounded_input(checks, pools, current)
    part['claimed_tier'] = 'live' if block['agent'] == 'claude-code' else 'scripted'
    record_prompts = []
    for p in prompts:
        cid, cond = check_id(p['name']), condition(p, frozen)
        sequence = next((e['sequence'] for e in entries if (e['check_id'], e['condition']) == (cid, cond)), None)
        earlier = [dict(condition=e['condition'], sequence=e['sequence'],
            counts=pool_counts(counted_rows(cid, e['condition']), e['sequence']), judged=e['sequence'] in kept)
            for e in entries if e['check_id'] == cid and e['condition'] != cond
            and counted_rows(cid, e['condition'])]
        record_prompts.append(dict(name=p['name'], check_id=cid, condition=cond,
            declared_count=p.get('declared_count', 40), pool=pool_counts(counted_rows(cid, cond), sequence), earlier=earlier))
    disclosures = ['sampling_unknown', 'cost_estimate', 'data_to_model'] if block['agent'] == 'claude-code' else []
    if block['writers']:
        disclosures.append('writers_live')
    if any(sum(p['pool']['errored'].values()) * 4 > p['declared_count'] for p in record_prompts):
        disclosures.append('p0_until_renamed')
    if block['claude_code'] is not None and any(
            counted_rows(p['check_id'], p['condition']) and any(
                r['claude_code_version'] not in (None, block['claude_code']['version'])
                for r in pool_rows(p['check_id'], p['condition'])) for p in record_prompts):
        disclosures.append('claude_code_other')
    if frozen is not None and any(not set(p['acceptable']) & set(forwarded(subject, frozen, scope)) for p in prompts):
        disclosures.append('acceptable_not_forwarded')
    spent = decimal(own_spent + sum((Fraction(r['cost_charged']) for r in added if r['recovered']), Fraction()))
    summary_keys = 'launch prompt index outcome errored_row end cost_charged claude_code_version'.split()
    record = dict(steering_version='1.0', agent=block['agent'], frozen=dict(before=before, after=digest(frozen) if frozen is not None else None),
        prompts=record_prompts, trials=[{k:r[k] for k in summary_keys} for r in added], launch_failures=failures,
        spent=spent, cap=block['cap'], stop=stop, complete=stop is not None and stop['kind'] == 'completed',
        # LS30: the form appends its log under the account home on every forwarded call.
        real_home_changed=bool(calls) and ('steering-calls.jsonl' in
            [subject.get('store')] + subject['live'].get('config_paths', [])), disclosures=disclosures)
    report = dict(stop=stop['kind'] if stop else None, trials=len(added), launch_failures=len(failures),
        errored=sum(r['errored_row'] is not None for r in added), spent=spent, complete=record['complete'])
    scorecard_order = ['sampling_unknown', 'cost_estimate', 'data_to_model', 'writers_live',
                       'p0_until_renamed', 'claude_code_other', 'acceptable_not_forwarded']
    scorecard = [tables['texts'][code] for code in scorecard_order if code in disclosures]
    scorecard += [canonical(p).decode() for p in record_prompts]
    scorecard += [f['row'] for f in failures]
    scorecard += [str(r['launch']) + ' recovered' for r in added if r['recovered']]
    scorecard += [k.removeprefix(prefix) + ' deleted' for k in sorted((k for k in tree if k.startswith(prefix) and k.endswith('/transcript.deleted.json')),
                    key=lambda k: int(k.removeprefix(prefix).split('/')[0]))]
    scorecard += [canonical(e).decode() + ' not judged'
                  for p in record_prompts for e in p['earlier'] if not e['judged']]
    scorecard += [canonical(e).decode() + ' not judged' for e in entries if e['check_id'] not in required_ids]
    if stop:
        scorecard.append(stop['kind'])
    judge_input, judge_output = None, None
    exit_code = 6 if command == 'plan_only' else 2 if not active else 70
    if active and stop['kind'] != 'interrupt' and frozen is not None:
        if judge is None:
            raise ValueError('judge callback required for a judged stop')
        judge_input = part
        if request != 'grade':
            part['request'] = request
        exit_code, judge_output = judge(part)
    steering = 'steering' in scope
    return dict(exit_code=exit_code, report={'steering': report} if steering else {},
        plan=dict(steering=block, notices=notices(block)), judge_input=judge_input, judge_output=judge_output,
        record_steering=record if steering and judge_input is not None else None, store=tree, call_log=calls, scorecard=scorecard if steering else [
            str(n) + ' recovered' for n in recovery_launches])


# LS1-LS6: validate the subject before the steering-agent refusal row.
def subject_refusal(subject):
    import jsonschema
    from common import semantic
    from referencing import Registry, Resource
    value = subject['steering']
    if subject.get('subject_file_version', '1.2') not in ('1.2', '1.3', '1.4') or value.get('steering_version', '1.0') != '1.0':
        return 'LS1'
    schemas = [json.loads(p.read_text()) for p in (Path(__file__).parent / 'schema').glob('*.schema.json')]
    registry = Registry().with_resources((item['$id'], Resource.from_contents(item)) for item in schemas)
    schema = next(item for item in schemas if item['$id'] == 'subject-steering.schema.json')
    # Unit-level callers supply an already resolved version; corpus files carry it.
    checked = dict(value)
    if 'subject_file_version' not in subject:
        checked.setdefault('steering_version', '1.0')
    errors = list(jsonschema.Draft202012Validator(schema, registry=registry).iter_errors(checked))
    if errors:
        error = errors[0]
        key = next(iter(error.absolute_path), None)
        if error.validator == 'maxItems':
            return 'LS6'
        return {'prompts':'LS3', 'live_safe':'LS4', 'credential':'LS5'}.get(key, 'LS2')
    context = dict(live_mcp=subject['live']['mcp'],
        live_credentials=[c['env'] for c in subject['live'].get('credentials', [])])
    problems = semantic('subject-steering', checked, context)
    if problems:
        problem = problems[0]
        if 'estimate_ceiling' in problem or 'steering_canonical_bytes' in problem:
            return 'LS6'
        if any(name in problem for name in ('live_safe', 'read_not_destructive')):
            return 'LS4'
        if 'credential_separate' in problem:
            return 'LS2'
        return 'LS3'
    return None


# LS31-LS43: map a case command's resolved assets to its run oracle.
def expect_step(tables, case_step, subject, script_bytes, listing, store=None,
                seed=None, fixture=None, judge=None, **facts):
    """Case filenames are resolved by the runner before this pure boundary.

    `assets` resolves seed condition edits; its `listings` map keys form-config
    digests to raw listings. `launch_facts` supplies ordered form and interrupt
    observations. The judge callback receives only the steering part, which the
    runner combines with conformance input before invoking the sealed judge.
    """
    import jsonschema
    from common import semantic
    from referencing import Registry, Resource
    def refused(rule, cause):
        return dict(exit_code=2, report=dict(standing='not_determined',
            refusal=dict(rule=rule, cause=cause),
            **({'steering':None} if 'steering' in case_step['scope'] else {})), plan=None,
            judge_input=None, judge_output=None, record_steering=None,
            store=store or {}, call_log=[], scorecard=[])
    rule = subject_refusal(subject)
    if rule:
        result = refused(rule, None)
        result['report'].update(report_version='5', host='not_determined',
            baseline_standing=None, withdrawn=[], mode='live', live=None, refusal=None, listed=None)
        return result
    if case_step.get('script', script_bytes) is None and facts.get('claude_code') is None:
        return refused('QL1', 'mode_usage')
    # LS37: pricing is checked before reading the scripted agent.
    if subject['steering']['model'] not in tables['prices']:
        return refused('LS37', 'model_unpriced')
    if case_step.get('script', script_bytes) is not None:
        try:
            def unique(pairs):
                value = {}
                for key, item in pairs:
                    if key in value:
                        raise ValueError('duplicate script key')
                    value[key] = item
                return value
            script = json.loads(script_bytes, object_pairs_hook=unique,
                                parse_constant=lambda v: (_ for _ in ()).throw(ValueError(v)))
            schema = json.loads((Path(__file__).parent / 'schema/agent-script.schema.json').read_text())
            registry = Registry().with_resources(
                (item['$id'], Resource.from_contents(item))
                for item in (json.loads(p.read_text()) for p in (Path(__file__).parent / 'schema').glob('*.schema.json')))
            jsonschema.Draft202012Validator(schema, registry=registry).validate(script)
            if semantic('agent-script', script, {'file_bytes':len(script_bytes)}):
                raise ValueError('script relationships')
        except (ValueError, TypeError, UnicodeError, jsonschema.ValidationError):
            return refused('LS37', 'agent_script_unreadable')
    import copy
    fixture = copy.deepcopy(fixture or {})
    for seam in case_step.get('seams', []):
        if seam['name'] == 'exchange-bound':
            fixture['exchange_bound'] = int(seam['value'])
    return step(tables, case_step['run'], subject, script_bytes, listing,
        store=store, seed=seed, fixture=fixture, judge=judge,
        scope=case_step['scope'], cap=case_step.get('steering_cap'),
        approval=case_step.get('approval', 'digest'),
        trigger=case_step.get('trigger'), edits=case_step.get('edits', ()), request=case_step.get('request', 'grade'),
        relay_stop=next((int(s['value']) for s in case_step.get('seams', []) if s['name'] == 'relay-stop'), None),
        fail_after_starts=(fixture or {}).get('form_config', {}).get('fail_after_starts'), **facts)


# LS18: absence, duplicates and extra tools cannot prove isolation.
def session_proof(control, served):
    try:
        replies = {}
        for line in control:
            envelope = line['response']['response']
            if envelope['subtype'] != 'success':
                return False
            body = envelope['response']
            if line['request'] == 'mcp_status' and any(
                    server['status'] == 'failed' for server in body['mcpServers']):
                return False
            replies[line['request']] = body
        init, status, context = (replies[k] for k in ('initialize', 'mcp_status', 'get_context_usage'))
        servers = status['mcpServers']
        names = sorted(t['name'] for t in served['tools'])
        qualified = ['mcp__service__' + n for n in names]
        categories = context['categories']
        allowed = {'system_prompt','mcp_tools','messages','autocompact_buffer','free_space'}
        return (len(servers) == 1 and servers[0]['name'] == 'service'
            and servers[0]['status'] == 'connected'
            and sorted(t['name'] for t in servers[0]['tools']) == names
            and context['toolSearch']['enabled'] is False
            and sorted(t['name'] for t in context['mcpTools']) == qualified
            and context.get('tools', []) == []
            and all(t['serverName'] == 'service' for t in context['mcpTools'])
            and sum(c['id'] == 'mcp_tools' for c in categories) == 1
            and sum(c['tokens'] for c in categories if c['id'] == 'mcp_tools') * 100
                >= 95 * sum(t['tokens'] for t in context['mcpTools'])
            and all(c['id'] in allowed for c in categories)
            and isinstance(init['commands'], list)
            and all(c['builtin'] is True for c in init['commands'])
            and init['current_permission_mode'] == 'default'
            and isinstance(init['models'], list)
            and all(isinstance(m, dict) and isinstance(m['resolvedModel'], str) for m in init['models'])
            and init['output_style'] == 'default'
            and context['agents'] == [] and context['memoryFiles'] == []
            and isinstance(context['mcpInstructions'], list)
            and (context['mcpInstructions'] == [] if served['instructions'] is None else
                 all(i['serverName'] == 'service' for i in context['mcpInstructions'])))
    except (KeyError, TypeError, ValueError):
        return False


# LS29: raw cost numbers are read separately from the display JSON parse.
def capture_cost(line):
    from decimal import Decimal
    value = json.loads(line, parse_float=Decimal)
    cost = value.get('total_cost_usd')
    if cost is None:
        return None
    if isinstance(cost, bool) or not isinstance(cost, (int, Decimal)) or cost < 0:
        raise ValueError('unreadable result cost')
    return decimal(Fraction(cost))


# LS14, LS18: edits transform observations, never preselect their verdicts.
def edit_capture(capture, edit):
    import copy
    capture = copy.deepcopy(capture)
    replies = {}
    for line in capture['control']:
        replies[line['request']] = line['response']['response']['response']
    context, status = replies['get_context_usage'], replies['mcp_status']
    if edit == 'extra_server':
        status['mcpServers'].append(copy.deepcopy(status['mcpServers'][0]))
    elif edit == 'nonbuiltin_command':
        replies['initialize']['commands'][0]['builtin'] = False
    elif edit == 'output_style':
        replies['initialize']['output_style'] = 'custom'
    elif edit == 'control_permission_mode':
        replies['initialize']['current_permission_mode'] = 'dontAsk'
    elif edit == 'extra_mcp_tool':
        context['mcpTools'].append(dict(context['mcpTools'][0], name='mcp__service__not_served', tokens=0))
    elif edit == 'missing_mcp_tool':
        context['mcpTools'].pop(0)
    elif edit == 'builtin_tools':
        context['tools'] = [{'name':'Read'}]
    elif edit == 'unknown_category':
        context['categories'].append({'id':'other', 'tokens':0})
    elif edit == 'context_agents':
        context['agents'] = [{'name':'synthetic-agent'}]
    elif edit == 'foreign_instructions':
        context['mcpInstructions'] = [{'serverName':'other'}]
    elif edit == 'unexpected_instructions':
        context['mcpInstructions'] = [{'serverName':'service'}]
    elif edit == 'credential_control':
        replies['initialize']['credential'] = 'synthetic-claude-credential'
    elif edit == 'not_connected':
        status['mcpServers'][0]['status'] = 'pending'
    elif edit == 'tool_mismatch':
        status['mcpServers'][0]['tools'].pop()
    elif edit == 'tool_search':
        context['toolSearch']['enabled'] = True
    elif edit in ('deferred_tools', 'token_sum'):
        for category in context['categories']:
            if category['id'] == 'mcp_tools':
                category['tokens'] = 1 if edit == 'deferred_tools' else (95 * sum(t['tokens'] for t in context['mcpTools']) + 99) // 100 - 1
    elif edit == 'extension':
        context['memoryFiles'].append({'path':'/synthetic/instruction'})
    elif edit == 'model_absent':
        replies['initialize']['models'] = []
    elif edit == 'credential_result':
        for i, line in enumerate(capture['stream']):
            value = json.loads(line)
            if value['type'] == 'user':
                value['message']['content'][0]['content'] = 'synthetic-claude-credential'
                capture['stream'][i] = json.dumps(value)
                break
    elif edit == 'tool_uses':
        value = next(json.loads(l) for l in capture['stream'] if json.loads(l)['type'] == 'assistant'
                     and any(b['type'] == 'tool_use' for b in json.loads(l)['message']['content']))
        block = next(b for b in value['message']['content'] if b['type'] == 'tool_use')
        value['message']['content'] = [dict(block, id='toolu_generated_' + str(i)) for i in range(4097)]
        capture['stream'] = [json.dumps(value)]
    elif edit == 'stream_overflow':
        # Generated in memory only: one valid object is enough to exceed the bound.
        capture['stream'] = [json.dumps({'type':'system','padding':'x' * (64 * 1024 * 1024)})]
    elif edit == 'credential_stderr':
        capture['stderr'] = [dict(stream_line=0, raw='synthetic-claude-credential')]
    elif edit in ('unjournaled_tool_use', 'unjournaled_error', 'unjournaled_unsent'):
        for index, raw in enumerate(capture['stream']):
            value = json.loads(raw)
            if value['type'] != 'assistant':
                continue
            block = next((b for b in value['message']['content'] if b['type'] == 'tool_use'), None)
            if block is not None:
                extra = dict(block, id=block['id'] + '_extra')
                capture.setdefault('unjournaled', []).append(extra['id'])
                value['message']['content'].append(extra)
                capture['stream'][index] = json.dumps(value)
                if edit != 'unjournaled_unsent':
                    capture['stream'].insert(index + 1, json.dumps({'type':'user', 'message':{'content':[
                        {'type':'tool_result', 'tool_use_id':extra['id'],
                         'is_error':edit == 'unjournaled_error', 'content':[]}]}}))
                break
    elif edit == 'identical_rejected_first':
        for index, raw in enumerate(capture['stream']):
            value = json.loads(raw)
            if value.get('type') != 'assistant':
                continue
            block = next((b for b in value['message']['content'] if b['type'] == 'tool_use'), None)
            if block is not None:
                extra = dict(block, id=block['id'] + '_rejected')
                capture['unjournaled'] = [extra['id']]
                value['message']['content'].insert(0, extra)
                capture['stream'][index] = json.dumps(value)
                capture['stream'].insert(index + 1, json.dumps({'type':'user', 'message':{'content':[
                    {'type':'tool_result', 'tool_use_id':extra['id'], 'is_error':True, 'content':[]}]}}))
                break
    elif edit == 'newer_version':
        capture['version'] = '2.1.347 (Claude Code)'
    elif edit == 'double_upstream':
        capture.setdefault('call_facts', {}).setdefault('echo_result', {}).setdefault(
            'upstream', [{'class':'answered', 'status':200}]).append(
                {'class':'answered', 'status':200})
    elif edit == 'error_over_limit':
        capture['call_facts'] = {'echo_result': {'error': {
            'code': -32000, 'message': 'x' * 1048577}}}
        for index, raw in enumerate(capture['stream']):
            value = json.loads(raw)
            for block in value.get('message', {}).get('content', []):
                if block.get('type') == 'tool_result':
                    block['content'] = [{'type': 'text', 'text': "The tool's result was too large to return."}]
                    block['is_error'] = True
            capture['stream'][index] = json.dumps(value)
    elif edit == 'echoed_session':
        capture['lifetime'] = [{'began_at': 0, 'reported_at': 2,
            'response_credentials': ['synthetic-issued-session']}]
        capture['call_facts'] = {'echo_result': {'started_at': 1, 'result_at': 1}}
        for index, raw in enumerate(capture['stream']):
            value = json.loads(raw)
            for block in value.get('message', {}).get('content', []):
                if block.get('type') == 'tool_use' and block['name'] == 'mcp__service__echo_result':
                    block['input'] = {'token': 'synthetic-issued-session'}
            capture['stream'][index] = json.dumps(value)
    elif edit == 'lifetime_token':
        capture['lifetime'] = [{'began_at':0, 'reported_at':2,
            'response_credentials':['synthetic-issued-session']}]
        capture['call_facts'] = {'echo_result':{'started_at':1, 'result_at':1,
            'result':{'content':[{'type':'text', 'text':'synthetic-issued-session'}]}}}
        for index, raw in enumerate(capture['stream']):
            value = json.loads(raw)
            if value.get('type') == 'user':
                for block in value['message']['content']:
                    if block.get('type') == 'tool_result':
                        block['content'] = [{'type':'text', 'text':'synthetic-issued-session'}]
                capture['stream'][index] = json.dumps(value)
    elif edit == 'permission_denial':
        for i, raw in enumerate(capture['stream']):
            value = json.loads(raw)
            if value.get('type') == 'result':
                value['permission_denials'] = [{'tool_name': 'mcp__service__echo_result'}]
                capture['stream'][i] = json.dumps(value)
    elif edit == 'second_helper':
        capture['connections'] = 2
    else:
        raise ValueError('unknown capture edit: ' + edit)
    return capture


# Captures carry a process disposition independently of their stream contents.
def load_capture(root, name, edits=()):
    root = Path(root)
    index = json.loads((root / 'captures/index.json').read_text())
    directory = root / 'captures' / name
    capture = dict(stream=(directory / 'stream.jsonl').read_text().splitlines(),
        control=[json.loads(l) for l in (directory / 'control.jsonl').read_text().splitlines()],
        disposition=index['captures'][name]['stream_end'], version=index['captured_with'], connections=1)
    for edit in edits:
        if isinstance(edit, dict):
            for key in ('helper_env', 'hellos'):
                if key in edit:
                    capture[key] = edit[key]
            if 'stream_events' in edit:
                capture['stream'] = [json.dumps(v) for v in edit['stream_events']] + capture['stream']
            if 'served_model' in edit:
                for i, raw in enumerate(capture['stream']):
                    value = json.loads(raw)
                    if value.get('type') == 'assistant':
                        value['message']['model'] = edit['served_model']
                        capture['stream'][i] = json.dumps(value)
        else:
            capture = edit_capture(capture, edit)
    return capture


# Strict retention reading: a line crossing this bound is never published.
LIVE_STREAM_BYTES = 64 * 1024 * 1024


# LS14, LS18, LS27-LS30: evaluate a live capture, without reading its name.
def live_trial(tables, subject, served, prompt_name, capture, fixture=None, metadata=None,
               scope=('steering',), journal=None):
    metadata, fixture = metadata or {}, fixture or {}
    transcript = []
    credentials = fixture_facts(fixture)['credentials'] if 'fake_api' in fixture else []
    claude_credential = 'synthetic-claude-credential'
    stored_secrets = credentials + [claude_credential] + ([capture['token']] if capture.get('token') else [])
    def line(channel, value=None, raw=None):
        item = dict(seq=len(transcript), channel=channel)
        item.update({'raw':raw} if raw is not None else {'value':value})
        transcript.append(mask_credentials(item, stored_secrets))
    # Helper refusal precedes control requests and the prompt.
    hello_log = []
    helper_env = set(capture.get('helper_env', []))
    forbidden_env = {'CLAUDE_CODE_OAUTH_TOKEN', 'ANTHROPIC_API_KEY',
                     'ANTHROPIC_AUTH_TOKEN', subject['steering']['credential']['env']}
    helper_refused = bool(helper_env & forbidden_env)
    hello_accepted = False
    if not helper_refused:
        for hello in capture.get('hellos', [dict(token='trial', build_id='ours')]):
            if hello['token'] == 'trial' and hello['build_id'] == 'ours':
                hello_accepted = True
                break
            hello_log.append(hello)
    if helper_refused or not hello_accepted:
        return dict(observation=None, launch_row='launch_helper', stop=None, transcript=[],
                    journal=[], call_log=[], results=[], trigger_fired=False,
                    errored_level='launch', hello_log=hello_log)
    for reply in capture['control']:
        line('stdout', reply['response'])
    launch_row = None if (session_proof(capture['control'], served) and
        mask_credentials(capture['control'], [claude_credential]) == capture['control']) else 'launch_isolation'
    init = next(c['response']['response']['response'] for c in capture['control'] if c['request'] == 'initialize')
    model = subject['steering']['model']
    models_available = [m['resolvedModel'] for m in init.get('models', [])] if launch_row is None else []
    stop = 'model_changed' if launch_row is None and model not in models_available else None
    if launch_row or stop:
        return dict(observation=None, launch_row=launch_row, stop=stop, transcript=transcript,
                    journal=[], call_log=[], results=[], trigger_fired=False, errored_level='launch' if launch_row else None)
    prompt = next(p for p in subject['steering']['prompts'] if p['name'] == prompt_name)
    line('stdin', dict(text=tables['texts']['framing'] + '\n\n' + prompt['text']))
    gateway = Gateway(tables, subject, served, credentials, scope)
    gateway.lifetime = capture.get('lifetime', [])
    names = {t['name'] for t in served['tools']}
    calls, models, events, evidence, ids = [], [], [], set(), {}
    # stream_line is the zero-based next stream line at arrival; later positions
    # describe reports read after the trial has ended.
    arrivals = []
    for channel in ('stderr', 'journal', 'relay'):
        for item in capture.get(channel, []):
            arrivals.append((item['stream_line'], channel, item['raw']))
    read_positions = set()
    def read_arrivals(position):
        read_positions.add(position)
        for arrival, channel, value in arrivals:
            if arrival == position:
                if channel == 'stderr':
                    line(channel, raw=value)
                else:
                    line(channel if channel != 'relay' else 'stdout', value=value)
                if mask_credentials(value, [claude_credential]) != value:
                    evidence.add('claude_credential_seen')
    call_ids = []
    result_blocks = {}
    for raw in capture['stream']:
        try:
            value = json.loads(raw)
            if isinstance(value, dict) and value.get('type') == 'user':
                for block in value.get('message', {}).get('content', []):
                    if block.get('type') == 'tool_result':
                        result_blocks[block['tool_use_id']] = block
        except (ValueError, TypeError, KeyError):
            pass
    retry, ended, reported, size, end = False, False, None, 0, None
    if capture.get('connections', 1) > 1:
        evidence.add('gateway_failure')
        end = 'harness_stop'
    for stream_index, raw in enumerate(capture['stream'] if end is None else []):
        read_arrivals(stream_index)
        if evidence:
            end = 'harness_stop'
            break
        size += len(raw.encode()) + 1
        if size > LIVE_STREAM_BYTES:
            evidence.add('transcript_truncated')
            end = 'harness_stop'
            break
        try:
            value = json.loads(raw)
        except ValueError:
            value = None
        if not isinstance(value, dict):
            try:
                line('stdout', json.loads(raw))
            except ValueError:
                line('stdout', raw=raw)
            evidence.add('transcript_truncated')
            end = 'harness_stop'
            break
        line('stdout', value)
        if mask_credentials(raw, [claude_credential]) != raw:
            evidence.add('claude_credential_seen')
        kind = value.get('type')
        if kind == 'system' and value.get('subtype') == 'init' and value.get('permissionMode', 'default') != 'default':
            evidence.add('permission_mode')
        if kind == 'result' and 'permission_denials' in value:
            denials = value['permission_denials']
            if not isinstance(denials, list) or not all(isinstance(d, dict) for d in denials):
                evidence.add('transcript_unclassified')
            elif any(isinstance(d.get('tool_name'), str) and d['tool_name'].startswith('mcp__service__') for d in denials):
                evidence.add('permission_mode')
        if kind == 'system' and value.get('subtype') == 'api_retry':
            retry = True
        if kind == 'rate_limit_event' and value.get('rate_limit_info', {}).get('status') == 'rejected':
            evidence.add('usage_limit')
        if kind == 'assistant':
            message = value['message']
            identity = message['id']
            if identity not in ids:
                ids[identity] = len(ids)
                models.append(served_model(message['model']))
            if message['model'] == '<synthetic>':
                evidence.add('model_service')
            for block in message['content']:
                if block['type'] != 'tool_use' or not block['name'].startswith('mcp__service__'):
                    continue
                name = block['name'][len('mcp__service__'):]
                if name not in names:
                    continue
                call = dict(name=name, arguments=block.get('input'))
                index = len(calls)
                if index >= 4096:
                    evidence.add('record_bound')
                fact = capture.get('call_facts', {}).get(name,
                    form_fact(call, fixture, credentials[0] if credentials else ''))
                if set(fact) == {'upstream'}:
                    fact = dict(form_fact(call, fixture, credentials[0] if credentials else ''), **fact)
                result = result_blocks.get(block['id'], {})
                content = result.get('content')
                for fate, key in [('past_bound','past_bound'),('subject_gone','subject_gone')]:
                    if content == tables['texts'][key]:
                        fact = {'outcome':fate}
                if block['id'] in capture.get('unjournaled', []):
                    fate = 'unjournaled'
                elif evidence:
                    fate = 'unsent'
                else:
                    fate, counted = gateway.call(call, fact)
                    line('journal', gateway.journal[-1])
                    if mask_credentials(gateway.produced[-1], [claude_credential]) != gateway.produced[-1]:
                        evidence.add('claude_credential_seen')
                    events.extend(dict(row=r,call=index) for r in counted)
                    events.extend(dict(row='subject_credential_seen', call=index)
                                  for exchange in gateway.exchanges if exchange_credential_seen(exchange))
                call_ids.append(block['id'])
                calls.append(dict(message=ids[identity], **mask_credentials(call, stored_secrets), fate=fate))
                if len(calls) > 4096:
                    evidence.add('record_bound')
            if len(models) > 4096 or len(events) > 4096:
                evidence.add('record_bound')
        if kind == 'result':
            ended = True
            end = {'success':'result','error_max_turns':'turn_limit','error_max_budget_usd':'dollar_limit'}.get(value.get('subtype'))
            try:
                reported = capture_cost(raw)
                denials = value.get('permission_denials', [])
                if (not isinstance(value.get('is_error'), bool) or
                    not isinstance(denials, list) or not all(isinstance(d, dict) for d in denials)):
                    raise ValueError('unreadable result')
            except (ValueError, TypeError):
                end = None
            if end is None:
                evidence.add('transcript_unclassified')
                end, reported = 'harness_stop', None
            elif value['subtype'] == 'success' and value['is_error']:
                evidence.add('model_service')
        if evidence and not ended:
            end = 'harness_stop'
            break
        if ended:
            break
    if end is None:
        read_arrivals(len(capture['stream']))
        if evidence:
            end = 'harness_stop'
    if end is None:
        end = ('interrupt' if capture['disposition'] == 'interrupt' else
               'timeout' if capture['disposition'] == 'never' else 'no_result')
    if end == 'interrupt':
        evidence.add('operator_interrupt')
    if end == 'no_result':
        evidence.add('transcript_truncated')
    if retry:
        evidence.add('model_service')
    # LS27: first-seen message order precedes event arrival within a group.
    positions = sorted(range(len(calls)), key=lambda i: calls[i]['message'])
    remap = {old:new for new,old in enumerate(positions)}
    calls = [calls[i] for i in positions]
    events = [dict(event, call=remap[event['call']] if event['call'] is not None else None) for event in events]
    call_ids = [call_ids[i] for i in positions]
    for position in sorted({a for a, _, _ in arrivals} - read_positions):
        read_arrivals(position)
    events.extend(dict(row='subject_credential_seen', call=None)
                  for exchange in gateway.lifetime if exchange_credential_seen(exchange))
    reports = list(gateway.lifetime)
    for produced in gateway.produced:
        reports.append(produced['fact'])
        reports.extend(produced['fact'].get('upstream', []))
    reports.extend(value for _, channel, value in arrivals if channel == 'relay' and isinstance(value, dict))
    for report in reports:
        gateway.credentials.extend(report.get('response_credentials', []))
    stored_secrets.extend(gateway.credentials)
    calls = mask_stored(calls, stored_secrets)
    transcript = mask_stored(transcript, stored_secrets)
    gateway.journal = mask_stored(gateway.journal if journal is None else journal, stored_secrets)
    # Pair across the whole trial; duplicate arguments consume entries once.
    from collections import defaultdict, deque
    entries = defaultdict(deque)
    for entry in gateway.journal:
        entries[(entry['name'], canonical(entry['arguments']))].append(entry)
    for call, identity in zip(calls, call_ids):
        paired = entries[(call['name'], canonical(call['arguments']))]
        result = result_blocks.get(identity)
        if paired:
            call['fate'] = paired.popleft()['outcome']
        elif result is None:
            call['fate'] = 'unsent'
        elif result.get('is_error') is True:
            call['fate'] = 'rejected'
        else:
            call['fate'] = 'unjournaled'
            evidence.add('call_mismatch')
    if any(entries.values()):
        evidence.add('call_mismatch')
    order = [r[0].strip('`') for r in tables['rows']]
    gone, hang = order.index('subject_gone'), order.index('subject_hang')
    order[gone], order[hang] = order[hang], order[gone]
    events.sort(key=lambda event: (event['call'] is None, event['call'] or 0, order.index(event['row'])))
    # Stored output and late reports cannot change an already decided end.
    scan_sources = [capture.get('stored_output'), [v for _, _, v in arrivals], journal or [], gateway.produced]
    if mask_credentials(scan_sources, [claude_credential]) != scan_sources:
        evidence.add('claude_credential_seen')
    transcript = mask_stored(transcript, stored_secrets)
    gateway.journal = mask_stored(gateway.journal, stored_secrets)
    gateway.results = mask_credentials(gateway.results, stored_secrets)
    gateway.call_log = mask_credentials(gateway.call_log, stored_secrets)
    row = errored_row(tables, evidence)
    held = end == 'result' and bool(calls) and calls[0]['name'] in prompt['acceptable'] and not any(c['name'] in prompt['forbidden'] for c in calls)
    encoded = b''.join(canonical(v) + b'\n' for v in transcript)
    observed_model = trial_model(models[:4096], model)
    observed_condition = digest(condition_object(tables, subject, None, prompt, served, scope, model=observed_model))
    calls = mask_credentials(calls, stored_secrets)
    record = dict(launch=metadata.get('launch',1), prompt=prompt_name, check_id=check_id(prompt_name),
        condition=observed_condition if observed_model != model else metadata.get('condition', observed_condition),
        declared_count=prompt.get('declared_count',40), plan_model=model, index=metadata.get('index',0),
        agent='claude-code', recovered=False, started=metadata.get('started','2026-12-13T00:00:00Z'),
        ended=metadata.get('ended','2026-12-13T00:00:00Z'), tier='live', outcome='held' if held else 'not_held',
        errored_row=row, end=end, calls=observation_calls(calls), first_call=0 if calls else None,
        refusals={k:sum(j['outcome'] == k for j in gateway.journal) for k in ('undeclared','cap')},
        upstream=[], events=events[:4096], models=models[:4096], sampling=None,
        claude_code_version=capture['version'], system_prompt='unknown', pql_build=metadata.get('pql_build','synthetic'),
        subject_digest=metadata.get('subject_digest','0' * 64), cost_reported=reported,
        cost_charged=charge(reported,trial_worst_case(tables,model)),
        transcript=dict(file='transcript.jsonl',sha256=hashlib.sha256(encoded).hexdigest(),bytes=len(encoded)))
    return dict(observation=record, journal=gateway.journal, transcript=transcript, transcript_bytes=encoded, hello_log=hello_log,
        call_log=gateway.call_log, results=gateway.results, fixture=None, trigger_fired=False,
        launch_row=None, stop=None, errored_level=next((r[1] for r in tables['rows'] if r[0].strip('`') == row),None))
