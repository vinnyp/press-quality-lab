#!/usr/bin/env python3
"""Repair the steering draft's synthetic live declarations, preserving compact JSON.

The steering fixture's echo tools return text, not records at /records, and its
other read tools do not implement that listing budget or truncation signal.
It therefore declares no forced output-budget setting. Steering's live-safe
marking is independent of conformance's remote-safe marking; its writers are
excluded from conformance probes.
"""
import json
from pathlib import Path


def repair(root):
    changed = []
    paths = set((root / 'cases').glob('*/*.json'))
    for folder in ('subjects', 'examples'):
        paths.update((root / folder).rglob('*.json'))
    for path in sorted(paths):
        subject = json.loads(path.read_text())
        if not isinstance(subject, dict) or 'subject_file_version' not in subject:
            continue
        live = subject.get('live')
        if not isinstance(live, dict):
            continue
        mcp = live.get('mcp')
        tools = mcp.get('tools', []) if isinstance(mcp, dict) else []
        dirty = False
        for entry in live['commands'] + tools:
            if entry.get('remote_effect') == 'writes' and entry.get('remote_safe') is None:
                entry['remote_safe'] = False
                dirty = True
        for tool in tools:
            # A declaration of zero API calls means the tool never reaches it.
            if tool.get('calls') == {'min': 0, 'max': 0}:
                tool['calls'] = None
                dirty = True
        budget = mcp.get('output_budget') if isinstance(mcp, dict) else None
        if isinstance(budget, dict) and budget.get('tool') == 'list_items':
            if not any(tool['name'] == 'list_items' for tool in tools):
                mcp['output_budget'] = 'none'
                dirty = True
        if dirty:
            path.write_text(json.dumps(subject, ensure_ascii=False, separators=(',', ':')) + '\n')
            changed.append(path.relative_to(root).as_posix())
    return changed


if __name__ == '__main__':
    root = Path(__file__).resolve().parents[1] / 'docs/specs/steering-collection-1.0'
    changed = repair(root)
    print(f'steering subjects repaired: {len(changed)}')
    for name in changed:
        print(name)
