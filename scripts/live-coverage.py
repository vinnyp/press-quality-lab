"""Report collection 1.2 live coverage; informational unless --strict."""
import argparse
import json
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / 'docs/specs/conformance-collection-1.2'
# U5 approach steps 3, 5 and 7, plan lines 911, 913-918 and 920-925:
# docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md
PLAN_ITEMS = (
    'U5.3:green-cause-twins', 'U5.3:known-good-variants',
    'U5.5:named-baseline-pairings', 'U5.5:known-fast-over', 'U5.5:over-budget-remote-failed',
    'U5.5:redirect-outside-followed', 'U5.5:answered-shortfall', 'U5.5:all-volatile',
    'U5.5:plan-only', 'U5.5:command-rejections',
    'U5.7:request-equals-page2-503', 'U5.7:sync-past-end-404',
    'U5.7:sync-in-base-308', 'U5.7:dropped-frame-undeclared-value',
    'U5.7:error-exit1-404', 'U5.7:sync-lone-401', 'U5.7:sync-401-retry',
)


# QL59's implicit rules (the remaining rows name their rules in the Step cell).
IMPLICIT_RULES = {
    'unknown_mode': ['QL58'], 'mode_usage': ['QL1', 'QL58'],
    'recording_unreadable': ['QL55'],
}
# A multi-rule step assigns these causes to the named rule, rather than
# every rule mentioned by the step.
CAUSE_RULES = {
    'copy_changed': ['QL21', 'QL29'], 'real_home_unreadable': ['QL22'],
}


def entries(text):
    """Only list entries in these two sections can grant exemptions.

    The current draft spells leading subjects without backticks. Accept both
    spellings, taking only the first id; subsequent ids and prose are references.
    """
    for section in ('Not expressible as a case', 'Live and replay limits'):
        heading = '## ' + section + '\n'
        if heading not in text:
            continue
        body = text.split(heading, 1)[1].split('\n## ', 1)[0]
        for entry in re.split(r'(?m)^- ', body)[1:]:
            subject = re.match(r'`?(QL[0-9]+)\b', entry)
            yield (subject.group(1) if subject else None,
                   re.findall(r'`([^`]+)`', entry))


def refusal_rows(text):
    """Return (rule, cause, occurrence, standing) in QL59 table order."""
    if '**QL59.' not in text:
        return []
    section = text.split('**QL59.', 1)[1].split('- **QL60.', 1)[0]
    counts = {}
    rows = []
    for line in section.splitlines():
        cells = [c.strip() for c in line.strip().strip('|').split('|')]
        if not line.strip().startswith('|') or len(cells) != 5:
            continue
        causes = re.findall(r'`([a-z_]+)`', cells[2])
        for cause in causes:
            references = re.findall(r'\bQL[0-9]+\b', cells[1])
            rules = IMPLICIT_RULES.get(cause, references)
            if cause in CAUSE_RULES:
                rules = [rule for rule in references if rule in CAUSE_RULES[cause]]
            for rule in dict.fromkeys(rules):
                pair = (rule, cause)
                counts[pair] = counts.get(pair, 0) + 1
                rows.append((rule, cause, counts[pair], cells[4].strip('`')))
    return rows


def uncovered(kit=KIT, specs=ROOT / 'scripts/live-cases'):
    schema = json.loads((kit / 'schema/case.schema.json').read_text())
    pattern = schema['properties']['covers']['items']['pattern']
    tokens = {s.replace('\\.', '.') for s in pattern.removeprefix('^(?:').removesuffix(')$').split('|')}
    cases = [json.loads(p.read_text()) for p in (kit / 'cases').glob('*/case.json')]
    covered = {t for c in cases for t in c['covers']}
    live = (kit / 'live-and-replay.md').read_text()
    rules = set(re.findall(r'\*\*(QL[0-9]+)\.', live))
    exemptions = list(entries((kit / 'CASES.md').read_text()))
    exempt = {subject for subject, _ in exemptions if subject}
    for _, listed in exemptions:
        covered.update(t for t in listed if t.startswith(('cause:', 'order:')) and t in tokens)
    cited = {r for c in cases for r in c['rules']}
    tags = set()
    sources = {}
    mapping_path = specs / 'ids.json'
    mapping = json.loads(mapping_path.read_text()) if mapping_path.exists() else {}
    for path in specs.glob('*.json'):
        if path.name == 'ids.json':
            continue
        source = json.loads(path.read_text())
        tag = source.get('plan_item', [])
        tags.update([tag] if isinstance(tag, str) else tag)
        for case_id in mapping.get(path.stem, {}).values():
            sources[case_id] = source.get('refusal')
    rows = refusal_rows(live)
    named = set()
    for case in cases:
        refusal = (case.get('live_expect') or {}).get('refusal')
        report = case.get('expect', {}).get('report', {})
        refusal = refusal or report.get('refusal')
        if not refusal:
            continue
        candidates = [r for r in rows if r[:2] == (refusal['rule'], refusal['cause'])]
        source = sources.get(case.get('id'))
        if source and source.get('rule') == refusal['rule'] and source.get('cause') == refusal['cause']:
            candidates = [r for r in candidates if r[2] == source.get('occurrence', 1)]
        else:
            candidates = [r for r in candidates if r[3] == report.get('standing')]
        # A refusal with no occurrence field proves a row only when unambiguous.
        if len(candidates) == 1:
            named.add(candidates[0][:3])
    missing_rows = []
    for rule, cause, occurrence, _ in rows:
        listed = any(subject == rule and (cause in values or 'cause:' + cause in values)
                     for subject, values in exemptions)
        if (rule, cause, occurrence) not in named and not listed:
            missing_rows.append(f'{rule}:{cause}:{occurrence}')
    term_names = ('request_chain', 'retry', 'position', 'covered_exchange')
    terms = [f'term:{name}' for name in term_names if f'term:{name}' in tokens and f'term:{name}' not in covered]
    return {'covers': sorted(tokens - covered), 'rules': sorted(rules - cited - exempt, key=lambda r: int(r[2:])),
            'refusals': missing_rows, 'terms': terms,
            'plan_items': [item for item in PLAN_ITEMS if item not in tags]}


def term_information(kit=KIT):
    pattern = json.loads((kit / 'schema/case.schema.json').read_text())['properties']['covers']['items']['pattern']
    if 'term:' not in pattern:
        return 'Terms coverage unavailable: the case schema covers pattern has no term: tokens.'
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--strict', action='store_true')
    args = parser.parse_args()
    missing = uncovered()
    info = term_information()
    if info:
        print(info)
    for category, values in missing.items():
        print(category + ':')
        for value in values:
            print('  ' + value)
    return int(args.strict and any(missing.values()))


if __name__ == '__main__':
    sys.exit(main())
