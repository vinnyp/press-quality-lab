#!/usr/bin/env python3
"""Compare evaluated offline case ids with an independent disk inventory."""
import argparse
from collections import Counter
import json
from pathlib import Path
import sys


def check(root, summaries):
    problems = []
    disk = set()
    cases = root / 'docs/specs/conformance/cases'
    for directory in sorted(cases.iterdir()):
        if directory.is_dir():
            case = json.loads((directory / 'case.json').read_text())
            if case['input']['mode'] == 'offline':
                disk.add(directory.name)
    ids = Counter()
    parts = Counter()
    totals = set()
    for path in summaries:
        try:
            summary = json.loads(path.read_text())
            part, total, evaluated = (summary[k] for k in ('part', 'parts', 'evaluated_ids'))
            if (type(part) is not int or type(total) is not int
                    or not 1 <= part <= total or not isinstance(evaluated, list)
                    or not evaluated or any(not isinstance(i, str) or not i for i in evaluated)):
                raise ValueError('invalid part, parts or evaluated_ids')
            parts[part] += 1
            totals.add(total)
            ids.update(evaluated)
        except (OSError, ValueError, KeyError, TypeError) as error:
            problems.append(f'{path}: malformed or missing summary: {error}')
    if len(totals) != 1:
        problems.append('summaries must name the same positive part count')
    else:
        total = next(iter(totals))
        # Avoid allocating a range chosen by an untrusted summary.
        if len(parts) != total or any(count != 1 for count in parts.values()):
            problems.append(f'expected exactly one summary for each part 1..{total}; got {dict(sorted(parts.items()))}')
    print(f'offline ids on disk: {len(disk)}; evaluated ids: {len(ids)}; evaluations: {sum(ids.values())}')
    if not disk or not ids:
        problems.append('offline inventory and evaluated count must be nonzero')
    problems.extend(f'missing id: {i}' for i in sorted(disk - ids.keys()))
    problems.extend(f'extra id: {i}' for i in sorted(ids.keys() - disk))
    problems.extend(f'repeated id: {i} ({n})' for i, n in sorted(ids.items()) if n != 1)
    for problem in problems:
        print(problem)
    return not problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--root', required=True, type=Path)
    parser.add_argument('summaries', nargs='+', type=Path)
    args = parser.parse_args()
    try:
        return 0 if check(args.root, args.summaries) else 1
    except (OSError, ValueError, KeyError, TypeError) as error:
        print(f'inventory error: {error}', file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
