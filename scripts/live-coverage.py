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


def uncovered(kit=KIT, specs=ROOT / 'scripts/live-cases'):
    schema = json.loads((kit / 'schema/case.schema.json').read_text())
    pattern = schema['properties']['covers']['items']['pattern']
    tokens = {s.replace('\\.', '.') for s in pattern.removeprefix('^(?:').removesuffix(')$').split('|')}
    cases = [json.loads(p.read_text()) for p in (kit / 'cases').glob('*/case.json')]
    covered = {t for c in cases for t in c['covers']}
    rules = set(re.findall(r'\*\*(QL[0-9]+)\.', (kit / 'live-and-replay.md').read_text()))
    text = (kit / 'CASES.md').read_text()
    exempt = set()
    for section in ('Not expressible as a case', 'Live and replay limits'):
        if '## ' + section + '\n' in text:
            body = text.split('## ' + section + '\n', 1)[1].split('\n## ', 1)[0]
            if section == 'Not expressible as a case':
                covered.update(t for t in re.findall(r'`([^`]+)`', body) if t in tokens)
                covered.update(re.findall(r'\bcause:[a-z_]+\b', body))
                covered.update('cause:' + n for n in re.findall(r'`([a-z_]+)`', body) if 'cause:' + n in tokens)
            exempt.update(re.findall(r'\bQL[0-9]+\b', body))
    cited = {r for c in cases for r in c['rules']}
    tags = set()
    for path in specs.glob('*.json'):
        if path.name == 'ids.json':
            continue
        tag = json.loads(path.read_text()).get('plan_item', [])
        tags.update([tag] if isinstance(tag, str) else tag)
    return {'covers': sorted(tokens - covered), 'rules': sorted(rules - cited - exempt, key=lambda r: int(r[2:])),
            'plan_items': [item for item in PLAN_ITEMS if item not in tags]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--strict', action='store_true')
    args = parser.parse_args()
    missing = uncovered()
    for category, values in missing.items():
        print(category + ':')
        for value in values:
            print('  ' + value)
    return int(args.strict and any(missing.values()))


if __name__ == '__main__':
    sys.exit(main())
