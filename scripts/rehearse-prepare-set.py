#!/usr/bin/env python3
"""Opt-in public-corpus rehearsal; never run by check.sh.

Run: python3 -B scripts/rehearse-prepare-set.py --scratch ABSOLUTE_DIRECTORY
The directory must be new and outside every repository. Uses only public cases
and synthetic entries, a local bare public-remote fixture, and unmodified CLIs.
Metrics, reports and repositories remain below that directory for inspection.
"""
import argparse
import base64
from collections import Counter
import gzip
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/prepare-set.py'


def run(argv, cwd=None):
    result = subprocess.run(argv, cwd=cwd, capture_output=True, timeout=900)
    if result.returncode:
        raise RuntimeError('fixture operation failed')
    return result.stdout.decode().strip()


def git(repo, *args):
    return run(['git', '-C', str(repo), '-c', 'user.name=Synthetic', '-c',
                'user.email=synthetic@users.noreply.github.com', *args])


def cli(folder, args, mode, report, extra=()):
    argv = [sys.executable, '-B', str(SCRIPT), mode]
    for key, value in args.items():
        argv += ['--' + key.replace('_', '-'), str(value)]
    argv += list(extra)
    metrics = folder / (report.name + '-' + mode + '.time')
    started = time.monotonic()
    darwin = sys.platform == 'darwin'
    command = ['/usr/bin/time', '-l' if darwin else '-v', *argv]
    result = subprocess.run(command, capture_output=True)
    elapsed = time.monotonic() - started
    metrics.write_bytes(result.stderr)
    match = re.search(rb'(\d+)\s+maximum resident set size' if darwin else
                      rb'Maximum resident set size \(kbytes\):\s*(\d+)', result.stderr)
    if not match:
        raise RuntimeError('missing memory measurement')
    rss = int(match[1]) * (1 if darwin else 1024)
    if elapsed > 900:
        raise RuntimeError('time budget exceeded')
    if rss > 8 * 1024 ** 3:
        raise RuntimeError('memory budget exceeded')
    return result, dict(seconds=round(elapsed, 3), peak_bytes=rss)


def rehearsal(root, kind):
    folder = root / kind
    folder.mkdir()
    repo = folder / 'candidate'
    repo.mkdir()
    git(repo, 'init', '-q', '-b', 'main')
    (repo / 'scan.sh').write_bytes((ROOT / 'scan.sh').read_bytes())
    git(repo, 'add', '.')
    git(repo, 'commit', '-qm', 'public baseline')
    base = git(repo, 'rev-parse', 'HEAD')
    remote = folder / 'public.git'
    run(['git', 'clone', '-q', '--bare', str(repo), str(remote)])
    prefix = 'docs/specs/' + kind
    paths = []
    for collection in (['cases', 'recordings'] if kind == 'conformance' else ['cases']):
        source = ROOT / prefix / collection
        target = repo / prefix / collection
        shutil.copytree(source, target)
        paths.extend(str(p.relative_to(repo)) for p in target.rglob('*') if p.is_file())
    manifest = prefix + '/published.json'
    items = [dict(id='public-rehearsal', kind='case', rules=['X1'], status='published', published_as=sorted(paths))]
    (repo / manifest).write_text(json.dumps(dict(set=kind, totals=dict(cases=1, mistakes=0), items=items)))
    git(repo, 'add', '.')
    git(repo, 'commit', '-qm', 'publish synthetic rehearsal')
    commit = git(repo, 'rev-parse', 'HEAD')
    deny = folder / 'entries'
    entries = ['Zqxvoria Plenwick'] + ['Qzvaxoria%02d Pelquendor%02d' % (n, n) for n in range(19)]
    deny.write_text('\n'.join(entries) + '\n')
    pr = folder / 'pr'
    pr.write_text('Publish public synthetic cases for a local rehearsal.')
    common = dict(repo=repo, commit=commit, public_url=remote, branch='public-rehearsal',
                  pr_title='Public rehearsal', pr_text=pr, deny_list=deny)
    report = folder / 'first'
    result, first = cli(folder, common, 'check', report,
        ['--base', base, '--manifest', manifest, '--report', str(report)])
    value = json.loads((report / 'report.json').read_bytes())
    if any('deny-list' in hit for item in value['items'] for hit in item.get('hits', [])):
        raise RuntimeError('public cases produced a false name hit')
    groups = Counter((item['path'], d['chain']) for item in value['items'] for d in item.get('doubtful', []))
    answers = folder / 'answers.json'
    answers.write_text(json.dumps([dict(path=p, chain=c, count=n, reason='Reviewed made-up public fixture')
                                   for (p, c), n in sorted(groups.items(), key=lambda row: str(row[0]))]))
    approved = folder / 'approved'
    result, checked = cli(folder, common, 'check', approved,
        ['--base', base, '--manifest', manifest, '--report', str(approved), '--dispositions', str(answers)])
    if result.returncode:
        problems = json.loads((approved / 'report.json').read_bytes())['findings']
        (folder / 'failure.json').write_text(json.dumps(problems))
        raise RuntimeError('full-size approval refused; inspect failure.json')
    import hashlib
    approval = approved / 'approval.json'
    result, pushed = cli(folder, common, 'before-push', approved,
        ['--approval', str(approval), '--digest', hashlib.sha256(approval.read_bytes()).hexdigest(),
         '--dispositions', str(answers)])
    if result.returncode:
        raise RuntimeError('before-push refused')
    measurements = dict(first=first, check=checked, before_push=pushed,
                        files=len(paths), groups=json.loads(answers.read_text()),
                        report_bytes=(approved / 'report.json').stat().st_size)
    (folder / 'metrics.json').write_text(json.dumps(measurements, indent=2))
    if kind == 'conformance':
        recording = next((repo / prefix / 'recordings').glob('*.json'))
        value = json.loads(recording.read_bytes())
        # Put the synthetic name in an actual response body in the recording.
        def plant(node):
            if isinstance(node, dict):
                if 'body' in node:
                    node['body'] = base64.b64encode(gzip.compress(entries[0].encode(), mtime=0)).decode()
                    node['body_encoding'] = 'base64'
                    return True
                return any(plant(v) for v in node.values())
            return isinstance(node, list) and any(plant(v) for v in node)
        if not plant(value):
            raise RuntimeError('no recording body')
        recording.write_text(json.dumps(value))
        git(repo, 'add', '.')
        tree = git(repo, 'write-tree')
        common['commit'] = git(repo, 'commit-tree', tree, '-p', base, '-m', 'synthetic planted recording')
        planted = folder / 'planted'
        result, measured = cli(folder, common, 'check', planted,
            ['--base', base, '--manifest', manifest, '--report', str(planted)])
        value = json.loads((planted / 'report.json').read_bytes())
        hits = [dict(path=r['path'], **h) for r in value['items'] for h in r.get('hit_locations', [])
                if h.get('entry') == 1 and 'gzip' in h['chain']]
        if not result.returncode or not hits:
            raise RuntimeError('planted gzip name was missed')
        measurements['planted'] = dict(**measured, hits=hits, report_bytes=(planted / 'report.json').stat().st_size)
        (folder / 'metrics.json').write_text(json.dumps(measurements, indent=2))
    print(kind + ': approved; metrics saved')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scratch', required=True, type=Path)
    parser.add_argument('--set', choices=('judge', 'conformance'))
    args = parser.parse_args()
    if not args.scratch.is_absolute() or not args.scratch.is_dir() or any(args.scratch.iterdir()):
        parser.error('scratch must be an empty absolute directory created with mktemp -d')
    for kind in ([args.set] if args.set else ('judge', 'conformance')):
        rehearsal(args.scratch, kind)


if __name__ == '__main__':
    main()
