"""Report current conformance coverage; --strict enforces completeness."""
import argparse
import ast
import json
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('current-kitpath.txt').read_text().strip())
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


def exemption_entries(text):
    heading = '## Not expressible as a case\n'
    if heading not in text:
        return
    body = text.split(heading, 1)[1].split('\n## ', 1)[0]
    for entry in re.split(r'(?m)^- ', body)[1:]:
        yield entry


def names_test(entry):
    names = re.findall(r'\b(?:scripts/test_[A-Za-z0-9_]+\.py::[A-Za-z0-9_.:]+|Test[A-Z0-9_][A-Za-z0-9_]*)\b', entry)
    if not names:
        return False
    tracked = subprocess.run(['git', '-C', str(ROOT), 'ls-files', '-z'],
                             capture_output=True, check=True).stdout.decode().split('\0')
    go_names = set()
    for name in tracked:
        if name.endswith('_test.go') and (ROOT / name).is_file():
            go_names.update(re.findall(r'(?m)^func\s+(Test[A-Za-z0-9_]+)\s*\(', (ROOT / name).read_text()))
    for name in names:
        if not name.startswith('scripts/'):
            if name not in go_names:
                return False
            continue
        file, _, qualified = name.partition('::')
        if file not in tracked or not (ROOT / file).is_file():
            return False
        nodes = ast.parse((ROOT / file).read_text()).body
        for part in qualified.replace('::', '.').split('.'):
            node = next((n for n in nodes if isinstance(n, (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)) and n.name == part), None)
            if node is None:
                return False
            nodes = node.body
    return True


def names_evidence(entry):
    if re.search(r'\bTest[A-Z0-9_]|scripts/test_', entry):
        return names_test(entry)
    match = re.search(r'\bRecord: `([^`]+)`', entry)
    if not match:
        return False
    path = Path(match[1])
    if path.is_absolute() or '..' in path.parts or not (ROOT / path).is_file():
        return False
    tracked = subprocess.run(['git', '--literal-pathspecs', '-C', str(ROOT), 'ls-files', '--error-unmatch', '--', str(path)],
                             capture_output=True, check=False)
    return tracked.returncode == 0


def entries(text):
    """Only entries naming a test or tracked record grant exemptions."""
    for entry in exemption_entries(text):
        if not names_evidence(entry):
            continue
        head = entry.split(':', 1)[0]
        rules = re.findall(r'\bQ[A-Z][0-9]+\b', head)
        tags = [t for t in re.findall(r'`([^`]+)`', entry)
                if re.fullmatch(r'(?:route|credit|encoding|help|predicate|order|cause|family|refusal|term|usage|row):[^\s`]+', t)]
        yield ([] if tags else rules), tags


def uncovered(kit=KIT, specs=ROOT / 'scripts/live-cases'):
    schema = json.loads((kit / 'schema/case.schema.json').read_text())
    pattern = schema['properties']['covers']['items']['pattern']
    tokens = {re.sub(r'\\(.)', r'\1', s) for s in pattern.removeprefix('^(?:').removesuffix(')$').split('|')}
    cases = [json.loads(p.read_text()) for p in (kit / 'cases').glob('*/case.json')]
    covered = {t for c in cases for t in c['covers']}
    live = (kit / 'live-and-replay.md').read_text()
    rules = set(re.findall(r'\*\*(QL[0-9]+)\.', live))
    case_text = (kit / 'CASES.md').read_text()
    exemptions = list(entries(case_text))
    untested = [entry.split(':', 1)[0] + ': no test named'
                for entry in exemption_entries(case_text) if not names_evidence(entry)]
    exempt = {rule for heads, _ in exemptions for rule in heads}
    covered.update(t for _, listed in exemptions for t in listed if t in tokens)
    cited = {r for c in cases for r in c['rules']}
    # QT6 includes every specification file, not only the live extension.
    for path in kit.glob('*.md'):
        if path.name != 'CASES.md':
            rules.update(re.findall(r'\*\*(Q[A-Z][0-9]+)\.', path.read_text()))
    tags = set()
    for path in specs.glob('*.json'):
        if path.name == 'ids.json':
            continue
        source = json.loads(path.read_text())
        tag = source.get('plan_item', [])
        tags.update([tag] if isinstance(tag, str) else tag)
    missing = tokens - covered
    return {'covers': sorted(missing), 'rules': sorted(rules - cited - exempt, key=lambda r: (r[:2], int(r[2:]))),
            'refusals': sorted(t for t in missing if t.startswith('refusal:')),
            'terms': sorted(t for t in missing if t.startswith('term:')),
            'plan_items': [item for item in PLAN_ITEMS if item not in tags],
            'exemptions': untested, 'offline_fields': offline_missing_fields(cases)}


def offline_missing_fields(cases):
    """QE28/QR22 witnesses must contain the fields, beyond citing the rule."""
    offline = [c for c in cases if c.get('input', {}).get('mode') == 'offline']
    if not offline:
        return []
    reports = [c.get('expect', {}).get('report', {}).get('offline') or {} for c in offline]
    return [name for name, present in (
        ('left_out.checks', any((r.get('left_out') or {}).get('checks') for r in reports)),
        ('unstated_calls', any(r.get('unstated_calls') for r in reports)),
        ('foreign_baseline', any(r.get('foreign_baseline') is not None for r in reports)),
    ) if not present]


def term_information(kit=KIT):
    pattern = json.loads((kit / 'schema/case.schema.json').read_text())['properties']['covers']['items']['pattern']
    if 'term:' not in pattern:
        return 'Terms coverage unavailable: the case schema covers pattern has no term: tokens.'
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--strict', action='store_true')
    parser.add_argument('--kit', type=Path, default=KIT)
    parser.add_argument('--specs', type=Path, default=ROOT / 'scripts/live-cases')
    args = parser.parse_args()
    missing = uncovered(args.kit, args.specs)
    info = term_information(args.kit)
    if info:
        print(info)
    for category, values in missing.items():
        print(category + ':')
        for value in values:
            print('  ' + value)
    return int(args.strict and any(missing.values()))


if __name__ == '__main__':
    sys.exit(main())
