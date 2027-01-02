# /// script
# dependencies = ["jsonschema==4.23.0"]
# ///
"""Current steering kit runner.

The runner checks text, schemas, layouts, oracle expectations and literal claims.

    python -I -B runner.py --draft
"""
import argparse
import copy
import hashlib
import json
import os
import subprocess
import tempfile
from pathlib import Path
import re
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))

KIT = Path(__file__).resolve().parent
TEXTS = ["steering-rules.md", "harness.md", "trials.md", "plan-and-cost.md", "json-shapes.md",
         "readings.md", "fixed-texts.md", "corpus-inputs.md", "CASES.md"]
ALLOWED_FILES = set(TEXTS) | {"runner.py", "common.py", "oracle.py", "KIT.sha256", "CHANGES.md"}
ALLOWED_DIRS = {"schema", "examples", "cases", "subjects", "captures", "mistakes"}
FIXED = ["framing", "refusal", "subject_gone", "past_bound", "subject_faulted",
         "result_too_large", "method_not_found", "invalid_request",
         "sampling_unknown", "cost_estimate", "data_to_model", "writers_live",
         "p0_until_renamed", "claude_code_other", "acceptable_not_forwarded"]
DEFINITION = re.compile(r"(?m)^- \*\*(LS([0-9]+))\. ")
BOLD = re.compile(r"\*\*(LS[0-9]+)\b")
CITATION = re.compile(r"(?<![A-Za-z0-9])(LS[0-9]+)(?![0-9A-Za-z])")


def problems(draft=False):
    found = []
    for path in sorted(KIT.rglob("*")):
        relative = path.relative_to(KIT)
        top = relative.parts[0]
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            found.append("not regular: " + relative.as_posix())
        elif "__pycache__" in relative.parts or path.suffix == ".pyc":
            found.append("stray file: " + relative.as_posix())
        elif len(relative.parts) == 1 and path.is_file() and top not in ALLOWED_FILES:
            found.append("unlisted file: " + relative.as_posix())
        elif len(relative.parts) == 1 and path.is_dir() and top not in ALLOWED_DIRS:
            found.append("unlisted directory: " + relative.as_posix())
    for name in TEXTS:
        if not (KIT / name).is_file():
            found.append("missing file: " + name)
    if found:
        return found
    texts = {name: (KIT / name).read_text(encoding="utf-8") for name in TEXTS}
    if not draft:
        found.extend(normative_problems(texts))
    defined = {}
    for name, text in texts.items():
        for match in DEFINITION.finditer(text):
            if match.group(1) in defined:
                found.append("duplicate rule: " + match.group(1))
            defined[match.group(1)] = int(match.group(2))
        loose = set(BOLD.findall(text))
        bold_defined = {m.group(1) for m in DEFINITION.finditer(text)}
        if loose != bold_defined:
            found.append(name + ": bold rule ids that are not definitions: "
                         + ", ".join(sorted(loose - bold_defined)))
    numbers = sorted(defined.values())
    if numbers != list(range(0, len(numbers))):
        found.append("rule numbers are not 0 to N without a gap")
    for name, text in texts.items():
        for cited in sorted(set(CITATION.findall(text)) - set(defined)):
            found.append(name + ": cites undefined rule " + cited)
    fixed = texts["fixed-texts.md"]
    for key in FIXED:
        block = re.search(r"(?ms)^### " + re.escape(key) + r"\n.*?^```text\n(.*?)\n```$", fixed)
        if not block or not block.group(1).strip():
            found.append("fixed text missing or empty: " + key)
    headings = re.findall(r"(?m)^### ([a-z0-9_]+)$", fixed)
    if sorted(headings) != sorted(FIXED):
        found.append("fixed-texts.md headings differ from the closed list")
    if "Corpus: complete" not in texts["CASES.md"].splitlines() and (KIT / "KIT.sha256").exists():
        found.append("a sealed kit needs Corpus: complete")
    return found


def normative_problems(texts):
    return [name + ': normative text contains TODO' for name, text in texts.items()
            if name != 'CASES.md' and 'TODO' in text]


def twin_problems(cases, outputs, records=None, inputs=None):
    by_id = {c['id']: c for c in cases}
    def verdict(case):
        output = outputs[case['id']]
        return (output.get('verdict') or {}).get('plain') if output else None
    def judge_input(case):
        return (inputs[case['id']] if inputs is not None else
                case['steps'][-1]['expect'].get('judge_input')) or {}
    found = []
    for case in cases:
        if outputs[case['id']] is None and case.get('twin') is not None:
            found.append(case['id'] + ': final step is not judged but declares twin ' + case['twin'])
        if verdict(case) != 'not_measured':
            continue
        twin = by_id.get(case.get('twin'))
        if twin is None or verdict(twin) != 'green':
            found.append(case['id'] + ': final not-measured verdict needs a green twin')
        else:
            record = records[twin['id']] if records is not None else twin['steps'][-1]['expect'].get('record_steering')
            part = judge_input(twin)
            tier = part.get('claimed_tier')
            required = {c['id']: c for c in part.get('required', [])}
            original = {c['id']: c for c in judge_input(case).get('required', [])}
            def repaired(check_id):
                check = required.get(check_id)
                if check is None:
                    return False
                if case.get('twin_pool') != 'repaired' and (
                        check_id not in original or check['condition'] != original[check_id]['condition']):
                    return False
                return any(
                    trial['check_id'] == check_id and trial['condition'] == check['condition']
                    and trial['tier'] == tier and not trial['errored'] and trial['outcome'] == 'held'
                    and any(row['prompt'] == check['record'] and row['index'] == trial['trial_index']
                            and row['outcome'] == 'held' and row['errored_row'] is None
                            for row in (record or {}).get('trials', []))
                    for trial in part.get('trials', []))
            checks = [c['id'] for c in outputs[case['id']].get('checks', [])
                      if c['result'] == 'unobserved']
            if (tier != judge_input(case).get('claimed_tier') or
                    not all(repaired(check_id) for check_id in checks)):
                found.append(case['id'] + ': green twin must launch a counted held trial in its final run')
    return found


def resolve(value, path):
    """path := key ('.' key | '[' digits ']' | '[' JSON-string ']')*.

    A key is an ASCII identifier; JSON-string keys address dots and slashes.
    Consume every byte so malformed separators cannot silently resolve.
    """
    first = re.match(r'[A-Za-z_][A-Za-z0-9_]*', path)
    if first is None:
        raise ValueError('invalid claim path')
    tokens, position = [first.group()], first.end()
    while position < len(path):
        match = re.match(r'\.([A-Za-z_][A-Za-z0-9_]*)|\[([0-9]+)\]|\[("(?:[^"\\\x00-\x1f]|\\.)*")\]', path[position:])
        if match is None:
            raise ValueError('invalid claim path')
        key, index, quoted = match.groups()
        tokens.append(key if key is not None else int(index) if index is not None else json.loads(quoted))
        position += match.end()
    for token in tokens:
        value = value[token]
    return value


EXPECT_LIMIT = 256 * 1024


def expectation(value):
    """Compact large child trees; keep the step's observable members visible."""
    from common import canonical
    def compact(part):
        data = canonical(part)
        if len(data) > EXPECT_LIMIT:
            return dict(canonical_sha256=hashlib.sha256(data).hexdigest(), bytes=len(data))
        return part
    return {key: compact(part) for key, part in value.items()}


def rule_text(texts, rule):
    text = next(t for t in texts.values() if re.search(r'^- \*\*' + rule + r'\.', t, re.M))
    return re.split(r'\n- \*\*LS[0-9]+\.', text.split('- **' + rule + '.', 1)[1])[0]


def required_tags(texts):
    tags = set()
    for rule, prefix in [('LS30', 'row'), ('LS29', 'end'), ('LS31', 'stop')]:
        tags.update(prefix + ':' + v for v in re.findall(r'^  \| `([^`]+)` \|', rule_text(texts, rule), re.M))
    tags.update('refusal:' + v for v in re.findall(r': `([a-z_]+)`[;.]', rule_text(texts, 'LS37')))
    shapes = texts['json-shapes.md']
    for name in ('session', 'launch', 'evidence'):
        line = next(l for l in shapes.splitlines() if l.startswith('| `' + name + '` |'))
        tags.update(name + ':' + v for v in re.findall(r'`"([^"\n]+)"`', line.split('|')[2]))
    line = next(l for l in shapes.splitlines() if l.startswith('| call fate |'))
    tags.update('fate:' + v for v in re.findall(r'`([a-z_]+)`', line.split(':', 1)[0]))
    keys = re.findall(r'^  \| `([^`]+)` \|', rule_text(texts, 'LS11'), re.M)
    # LS11: scheme and version/digest constants cannot be varied by case inputs.
    tags.update('condition:' + k for k in keys if k not in
                {'scheme', 'framing', 'rulebook', 'collector_revision', 'prompt'})
    tags.update('condition:' + k for k in ('text', 'acceptable', 'forbidden'))
    # Judge sections 9.3 and 6; SR38's judge and pool obligations.
    for prefix, values in [
        ('result', 'P0 P1 P3 P4 P5'), ('dimension', 'GREEN RED HARNESS'),
        ('judge', 'X7 W1 W3'), ('sr38', 'refused_unforwarded'),
        ('pool', 'resumed new:rename dropped order replacement'),
        # LS33 recovery states, charges, and error streak exclusion.
        ('recovery', 'mark no_mark idempotent partial_transcript reused_pid cap streak'),
        # LS37 refusal order and LS30 errored-row precedence.
        ('order', 'LS37.1>LS37.4 row'),
        # LS43 cap checks; LS21 per-tool and total caps.
        ('cap', 'stop zero write all_tools'),
        # LS32 commit order and transcript deletion; LS45 frozen-list history.
        ('commit', 'order'), ('store', 'tombstone frozen_rename'),
        # LS28 outcomes and LS27 emission order.
        ('outcome', 'held not_held:first not_held:forbidden not_held:none'),
        ('calls', 'order'),
        # LS39-LS42 plans and costs; LS8 anchoring; LS36 disclosure.
        ('plan', 'no_frozen mean_cost writers'), ('cost', 'unreported launch_failure'),
        ('anchor', 'scripted'), ('disclosure', 'p0_until_renamed data_to_model claude_code_other acceptable_not_forwarded'),
        ('notice', 'steering_data_to_model'),
        # LS26 script parsing and launch entry consumption.
        ('script', 'unreadable unparsed schema entry_not_consumed'),
        # LS14-LS19 and LS27-LS32: capture-backed driver and parser observations.
        ('driver', 'result grouping fates turn_limit no_call decline dollar_limit timeout '
                   'no_result model_service usage_limit transcript_unclassified '
                   'transcript_truncated isolation model_changed'),
        # LS24 early launch failures; LS13 replacement streak and P0 boundary.
        ('launch_agent', 'prompt exhausted'), ('launch_failure', 'tool_list_check'),
        ('streak', 'broken'), ('p0', 'avoided'),
        # LS30 exchange status classes; judge section 6 mixed dimensions.
        ('upstream', 'classes 408_429'), ('dimension', 'mixed')]:
        tags.update(prefix + ':' + v for v in values.split())
    return tags


def deferred_rules(texts):
    parts = texts['CASES.md'].split('## Not expressible as a case\n', 1)
    section = parts[1].split('\n## ', 1)[0] if len(parts) == 2 else ''
    rules = sorted(re.findall(r'^- (LS[0-9]+): .*Record: `docs/plans/[^`]+`\.$', section, re.M),
                   key=lambda rule: int(rule[2:]))
    tags = set()
    for line in section.splitlines():
        if re.match(r'^- `', line) and re.search(r'Record: `docs/plans/[^`]+`\.$', line):
            head = line.split(': ', 1)[0]
            tags.update(re.findall(r'`([^`]+)`', head))
    return rules + sorted(tags)


def coverage_problems(texts, cases):
    parts = texts['CASES.md'].split('## Not expressible as a case\n', 1)
    section = parts[1].split('\n## ', 1)[0] if len(parts) == 2 else ''
    exemptions = set(re.findall(r'`([^`]+)`', section))
    covered = {v for c in cases for v in c['covers']} | exemptions
    rules = {v for c in cases for v in c['rules']} | set(re.findall(r'^- (LS[0-9]+): ', section, re.M))
    required_rules = {m.group(1) for t in texts.values() for m in DEFINITION.finditer(t)}
    return (['uncovered tag: ' + v for v in sorted(required_tags(texts) - covered)] +
            ['uncovered rule: ' + v for v in sorted(required_rules - rules)])


def differences(left, right, path='expect'):
    if isinstance(left, dict) and set(left) == {'canonical_sha256', 'bytes'}:
        from common import canonical
        data = canonical(right)
        return [] if len(data) > EXPECT_LIMIT and left == dict(canonical_sha256=hashlib.sha256(data).hexdigest(), bytes=len(data)) else [path]
    if type(left) is not type(right):
        return [path]
    if isinstance(left, dict):
        return [path + '.' + k for k in sorted(left.keys() ^ right.keys())] + [
            p for k in sorted(left.keys() & right.keys()) for p in differences(left[k], right[k], path + '.' + k)]
    if isinstance(left, list):
        if len(left) != len(right):
            return [path]
        return [p for i, (a, b) in enumerate(zip(left, right)) for p in differences(a, b, path + '.' + str(i))]
    return [] if left == right else [path]


def checks(case, expected):
    """Check literal claims independently from oracle agreement."""
    found = []
    name = case['id']
    def problem(step, path, reason):
        found.append(f'{name}: step {step}: {path}: {reason}')
    for n, (step, actual) in enumerate(zip(case['steps'], expected), 1):
        for path in differences(step['expect'], actual):
            problem(n, path, 'stale expect')
        if not any(c['step'] == n for c in case['claims']):
            problem(n, 'claims', 'step has no claim')
    for claim in case['claims']:
        n, path = claim['step'], claim['path']
        try:
            actual = resolve(expected[n - 1], path)
        except (KeyError, IndexError, TypeError, ValueError):
            problem(n, path, 'claim path does not resolve')
            continue
        if differences(actual, claim['value']):
            problem(n, path, 'wrong claim')
    if not case['covers']:
        problem(1, 'covers', 'coverage tags missing')
    return found


def test_expect_controls(case, expected):
    """Each planted change must produce exactly its named diagnostic."""
    if checks(case, expected):
        raise ValueError('expect clean control failed')
    rows = [
        ('wrong claim', lambda c: c['claims'][0].update(value=999),
         f"{case['id']}: step {case['claims'][0]['step']}: {case['claims'][0]['path']}: wrong claim"),
        ('stale expect', lambda c: c['steps'][0]['expect'].update(exit_code=64),
         f"{case['id']}: step 1: expect.exit_code: stale expect"),
        ('no claim', lambda c: c.update(claims=[v for v in c['claims'] if v['step'] != 1]),
         f"{case['id']}: step 1: claims: step has no claim"),
        ('coverage', lambda c: c.update(covers=[]),
         f"{case['id']}: step 1: covers: coverage tags missing"),
        ('missing path', lambda c: c['claims'][0].update(path='absent'),
         f"{case['id']}: step {case['claims'][0]['step']}: absent: claim path does not resolve"),
        ('malformed path', lambda c: c['claims'][0].update(path='plan..steering'),
         f"{case['id']}: step {case['claims'][0]['step']}: plan..steering: claim path does not resolve"),
    ]
    for label, change, message in rows:
        planted = copy.deepcopy(case)
        change(planted)
        # Keep the stale-expect row independent of the claim guard.
        if label == 'stale expect':
            planted['claims'] = [dict(step=i, path='plan', value=s['expect']['plan'])
                                  for i, s in enumerate(planted['steps'], 1)]
        actual = checks(planted, expected)
        if actual != [message]:
            raise ValueError(label + ' control: ' + repr(actual))
        print('steering expect control: ' + message)


def case_expects(root, case, judge):
    from common import oracle, case_expect_step
    tables = oracle.read_texts(root)
    directory = root / 'cases' / case['id']
    store, outputs = {}, []
    listing = json.loads((directory / 'listing.json').read_text())
    fixture = copy.deepcopy(case['fixture'])
    assets = {}
    for pool in (case['seed'] or {}).get('pools', []):
        if isinstance(pool['condition'], dict):
            edit = pool['condition']['edit']
            for key in ('subject_file', 'script'):
                if key in edit:
                    assets[edit[key]] = json.loads((directory / edit[key]).read_text())
    for n, step in enumerate(case['steps']):
        subject = json.loads((directory / step['subject_file']).read_text())
        script = (directory / step['script']).read_bytes() if step['script'] is not None and (directory / step['script']).exists() else None
        for edit in step['edits']:
            if 'form_config' in edit:
                fixture['form_config'] = edit['form_config']
        launch_facts = []
        change = fixture['form_config'].get('change_after_starts')
        if change:
            changed = copy.deepcopy(listing)
            changed['pages'][0]['tools'].append(dict(name='late_tool', description=('amber synthetic meadow ' * 3)[:48], inputSchema={'type':'object', 'properties':{}, 'additionalProperties':False}, annotations={'readOnlyHint':True,'destructiveHint':False}))
            launch_facts = [{}] * max(0, change - 2) + [dict(listing=changed)]
        driver = fixture['form_config'].get('driver')
        live = {}
        if case['phase'] == 7:
            if driver is None or step['script'] is not None:
                raise ValueError(case['id'] + ': driver capture requires a live step')
            capture = oracle.load_capture(root, driver['capture'], driver.get('edits', []))
            launch_facts = [dict(capture=capture)]
            live['claude_code'] = dict(path='/synthetic/claude', digest='0' * 64, version=capture['version'])
        result = case_expect_step(tables, step, subject, script, listing, store=store,
            seed=case['seed'] if n == 0 or {'store':'seed'} in step['edits'] else None,
            fixture=fixture, judge=judge, launch_facts=launch_facts, assets=assets, **live)
        outputs.append(result)
        store = result['store']
    return outputs


def corpus(root, write=None):
    """Use the real judge for every oracle input; never duplicate verdict rules."""
    repo = root.parents[2]
    with tempfile.TemporaryDirectory(prefix='steering-judge-') as temporary:
        binary = str(Path(temporary) / 'pql')
        env = dict(os.environ, GOTOOLCHAIN='local', GOPROXY='off', GOFLAGS='-mod=readonly')
        subprocess.run(['go', 'build', '-o', binary, './cmd/pql'], cwd=repo, env=env, check=True)
        template = json.loads((root.parent / 'judge/examples/case-01.input.json').read_text())
        def judge(part):
            value = dict(template, request='grade', scope=['steering'], claimed_tier='scripted',
                         evidence=[], markers=[], baseline=None, retired=[], accepted_regressions=[])
            value.update(part)
            run = subprocess.run([binary, 'judge'], input=json.dumps(value), text=True, capture_output=True, check=False)
            if run.returncode not in (0, 1, 2, 3, 4, 5, 6):
                raise ValueError('judge failed: ' + run.stderr)
            return run.returncode, json.loads(run.stdout)
        found, control, cases, outputs, records, inputs = [], None, [], {}, {}, {}
        paths = sorted((root / 'cases').glob('*/case.json'))
        if write:
            paths = [root / 'cases' / write / 'case.json']
        for path in paths:
            case = json.loads(path.read_text())
            expected = case_expects(root, case, judge)
            cases.append(case)
            outputs[case['id']] = expected[-1]['judge_output']
            records[case['id']] = expected[-1]['record_steering']
            inputs[case['id']] = expected[-1]['judge_input']
            if write:
                for step, result in zip(case['steps'], expected):
                    step['expect'] = expectation(result)
                from common import case_json
                path.write_text(case_json(case))
            else:
                from common import expect_problems
                for step, full in zip(case['steps'], expected):
                    expanded = {k: full[k] if isinstance(v, dict) and set(v) == {'canonical_sha256', 'bytes'} else v for k, v in step['expect'].items()}
                    found.extend(case['id'] + ': ' + e for e in expect_problems(root, expanded))
                found.extend(checks(case, expected))
                if control is None and case['twin'] is not None and any(e['judge_input'] is not None for e in expected):
                    control = case, expected
        found.extend(twin_problems(cases, outputs, records, inputs))
        if control and not found:
            test_expect_controls(*control)
        print(f'steering cases: {len(cases)} ran')
        return found

def phase_list_problems(text, cases):
    heading = '## Driver and parser cases, run from phase 7'
    section = text.split(heading, 1)[1].split('\n## ', 1)[0] if heading in text else ''
    listed = re.findall(r'^- `(case-[0-9]{3})`$', section, re.M)
    wanted = {c['id'] for c in cases if c['phase'] == 7}
    return ([] if len(listed) == len(set(listed)) and set(listed) == wanted else
            ['driver phase list differs from phase 7 cases'])


def test_phase_list_control(text, cases):
    if phase_list_problems(text, cases):
        raise ValueError('phase list clean control failed')
    driver = next((c for c in cases if c['phase'] == 7), None)
    if driver is not None:
        planted = text.replace('- `' + driver['id'] + '`\n', '', 1)
        expected = ['driver phase list differs from phase 7 cases']
        if phase_list_problems(planted, cases) != expected:
            raise ValueError('phase list mismatch control failed')
        print('steering phase list control: ' + expected[0])


def test_profile_control(root):
    """Check the text-derived profile and plant one wrong timeout."""
    import jsonschema
    from common import oracle
    profile = oracle.read_texts(root)['profile']
    schema = json.loads((root / 'schema/harness-profile.schema.json').read_text())
    validator = jsonschema.Draft202012Validator(schema)
    errors = list(validator.iter_errors(profile))
    if errors:
        raise ValueError('text harness profile: ' + '; '.join(e.message for e in errors))
    planted = copy.deepcopy(profile)
    planted['trial_timeout_seconds'] += 1
    errors = list(validator.iter_errors(planted))
    if [(e.validator, list(e.path)) for e in errors] != [('const', ['trial_timeout_seconds'])]:
        raise ValueError('harness profile timeout control failed')
    print('steering profile control: wrong trial_timeout_seconds rejected')



def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--draft", action="store_true")
    parser.add_argument("--write-expect", metavar="case-NNN")
    args = parser.parse_args()
    if args.write_expect:
        if not re.fullmatch(r'case-[0-9]{3}', args.write_expect):
            parser.error('expected case-NNN')
        corpus(KIT, args.write_expect)
        return
    if args.draft:
        print("UNSEALED", flush=True)
    if args.draft and ((KIT / "KIT.sha256").exists() or (KIT / "KIT.sha256").is_symlink()):
        sys.exit("draft run refused: KIT.sha256 exists")
    found = problems(args.draft)
    for line in found:
        print(line, file=sys.stderr)
    if found:
        sys.exit(1)
    try:
        from common import draft, case_problems, test_case_layout, subject_problems
        test_profile_control(KIT)
        draft(KIT)
        cases = [json.loads(p.read_text()) for p in sorted((KIT / 'cases').glob('*/case.json'))]
        case_text = (KIT / 'CASES.md').read_text()
        texts = {name: (KIT / name).read_text() for name in TEXTS}
        print('deferred: ' + ', '.join(deferred_rules(texts)))
        coverage = coverage_problems(texts, cases)
        for message in coverage:
            print(message)
        if coverage and (not args.draft or 'Corpus: complete' in case_text.splitlines()):
            raise ValueError('; '.join(coverage))
        phase_errors = phase_list_problems(case_text, cases)
        if phase_errors:
            raise ValueError('; '.join(phase_errors))
        test_phase_list_control(case_text, cases)
        found = case_problems(KIT) + subject_problems(KIT)
        if found:
            raise ValueError("; ".join(found))
        test_case_layout(KIT)
        found = corpus(KIT)

        if found:
            raise ValueError("; ".join(found))
    except Exception as exc:
        sys.exit("draft failed: " + str(exc))
    print("steering kit draft: text checks passed")


if __name__ == "__main__":
    main()
