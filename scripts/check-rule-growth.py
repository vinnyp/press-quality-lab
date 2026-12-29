#!/usr/bin/env python3
"""Ratchet the rule ledger; compare() also accepts fixture lists without git."""
import os
from pathlib import Path
import subprocess
import sys

LIST = 'internal/docrefs/unmapped-rules.txt'
LEDGER = 'internal/docrefs/rule-ledger.json'
STEERING_LIST = 'internal/docrefs/steering-unmapped-rules.txt'
STEERING_LEDGER = 'internal/docrefs/steering-rule-ledger.json'
KITS = [('conformance', LIST, LEDGER), ('steering', STEERING_LIST, STEERING_LEDGER)]
PENDING = 'internal/corpusrunner/pending.txt'
OFFLINE_DIFFERENCES = 'testdata/offline-legacy-differences.json'
PINS = 'internal/kitpath/legacy-pins.txt'
RUNNER = 'internal/corpusrunner/runner_test.go'


def entries(text):
    return {line.strip() for line in text.splitlines()
            if line.strip() and not line.strip().startswith('#')}


def compare(base, current, base_has_ledger):
    if current is None:
        return ['unmapped rule list removed']
    if base is None:
        return ['base ledger has no unmapped rule list'] if base_has_ledger else []
    return ['unmapped rule added: ' + rule for rule in sorted(entries(current) - entries(base))]


def compare_pending(base, current, base_has_runner, path=PENDING):
    # U9's exact, rule-backed differences are checked by the corpus, not a
    # pending-case allowance. U13 removes this file and this one exception.
    if path == OFFLINE_DIFFERENCES:
        return []
    if current is None:
        return ['pending case list removed']
    if base is None:
        return ['base runner has no pending case list'] if base_has_runner else []
    return ['pending case added: ' + case for case in sorted(entries(current) - entries(base))]


def check_pins(current):
    if current is None:
        return ['legacy pin list removed']
    return ['legacy test pin remains: ' + pin for pin in sorted(entries(current))]


def resolve_base():
    event = os.environ.get('RULE_EVENT', '')
    if os.environ.get('CI'):
        if event not in ('pull_request', 'push'):
            raise ValueError('CI needs RULE_EVENT pull_request or push')
        base = os.environ.get('RULE_PR_BASE' if event == 'pull_request' else 'RULE_PUSH_BEFORE', '')
        if not base or set(base) == {'0'}:
            raise ValueError('CI base commit missing')
    else:
        base = git('merge-base', 'HEAD', 'origin/main')
        print('rule growth: local base defaults to merge base with origin/main: ' + base)
    git('cat-file', '-e', base + '^{commit}')
    return base


def git(*args):
    return subprocess.check_output(['git', '-C', str(Path.cwd()), *args], text=True).strip()


def at_base(base, path):
    # ls-tree distinguishes an absent path from a broken/missing base commit.
    if not git('ls-tree', base, '--', path):
        return None
    return git('show', base + ':' + path)


def main():
    base = resolve_base()
    problems = []
    for family, listing, ledger in KITS:
        current = Path(listing).read_text() if Path(listing).exists() else None
        base_ledger = at_base(base, ledger)
        if family == 'steering' and base_ledger is None:
            previous = ''
        else:
            previous = at_base(base, listing)
        failures = compare(previous, current, base_ledger is not None)
        problems += [(family + ': ' if family == 'steering' else '') + p for p in failures]
    for listing in (PENDING, OFFLINE_DIFFERENCES):
        current = Path(listing).read_text() if Path(listing).exists() else None
        problems += compare_pending(at_base(base, listing), current,
                                    at_base(base, RUNNER) is not None, listing)
    pins = Path(PINS).read_text() if Path(PINS).exists() else None
    problems += check_pins(pins)
    if problems:
        raise ValueError('\n'.join(problems))
    print('rule growth: no unmapped rules or pending cases added')


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(str(error))
