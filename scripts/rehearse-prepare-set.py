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
import random
import importlib.util
import shutil
import signal
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/prepare-set.py'
LOG_ROOT = None
HOLDOUT_COUNTS = (('judge', 300), ('conformance', 300), ('steering', 150))


def execute(argv, **kwargs):
    process = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                               start_new_session=True, **kwargs)
    try:
        stdout, stderr = process.communicate(timeout=900)
    except BaseException:
        # Give prepare-set its cancellation path so it can reap scanner groups
        # that it started in their own sessions. Then reap our whole group.
        try:
            os.killpg(process.pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
        try:
            process.communicate(timeout=5)
        except subprocess.TimeoutExpired:
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            process.communicate()
        raise
    return subprocess.CompletedProcess(argv, process.returncode, stdout, stderr)


def run(argv, cwd=None):
    env = {k: v for k, v in os.environ.items() if not k.startswith(('GIT_', 'GITLEAKS_'))}
    env.update(GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_SYSTEM=os.devnull)
    result = execute(argv, cwd=cwd, env=env)
    if result.returncode:
        if LOG_ROOT is not None:
            (LOG_ROOT / 'fixture-failure.json').write_text(json.dumps(dict(argv=argv,
                returncode=result.returncode, stdout=result.stdout.decode(errors='backslashreplace'),
                stderr=result.stderr.decode(errors='backslashreplace')), indent=2))
        raise RuntimeError('fixture operation failed; inspect fixture-failure.json')
    return result.stdout.decode().strip()


def git(repo, *args):
    return run(['git', '-C', str(repo), '-c', 'gc.auto=0', '-c', 'maintenance.auto=false',
                '-c', 'user.name=Synthetic', '-c',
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
    result = execute(command)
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


def synthetic_entries():
    # Keep the complete marker out of public source words. A public word is
    # correctly marked rather than stopped by the publication name matcher.
    return ['Vezqu' + 'loria Tras' + 'pelwick'] + ['Qzvaxoria%02d Pelquendor%02d' % (n, n) for n in range(19)]


def rehearsal(root, kind):
    folder = root / kind
    folder.mkdir()
    repo = folder / 'candidate'
    repo.mkdir()
    git(repo, 'init', '-q', '-b', 'main')
    # The baseline is the public tree, except the collection being published.
    prefix = 'docs/specs/' + kind
    tracked = git(ROOT, 'ls-files', '-z').split('\0')
    excluded = tuple(prefix + '/' + name + '/' for name in ('cases', 'mistakes', 'recordings'))
    for name in tracked:
        if name and not name.startswith(excluded):
            target = repo / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes((ROOT / name).read_bytes())
    git(repo, 'add', '.')
    git(repo, 'commit', '-qm', 'public baseline')
    base = git(repo, 'rev-parse', 'HEAD')
    remote = folder / 'public.git'
    run(['git', 'clone', '-q', '--bare', str(repo), str(remote)])
    prefix = 'docs/specs/' + kind
    paths = []
    for collection in (['cases', 'mistakes', 'recordings'] if kind == 'conformance' else ['cases', 'mistakes']):
        source = ROOT / prefix / collection
        target = repo / prefix / collection
        shutil.copytree(source, target)
        paths.extend(str(p.relative_to(repo)) for p in target.rglob('*') if p.is_file())
    manifest = prefix + '/published.json'
    items = []
    for statement in sorted((repo / prefix / 'cases').glob('*/case.json')):
        value = json.loads(statement.read_bytes())
        claims = sorted(str(p.relative_to(repo)) for p in statement.parent.rglob('*') if p.is_file())
        items.append(dict(id=value['id'], kind='case', rules=value['rules'], status='published', published_as=claims))
    for statement in sorted((repo / prefix / 'mistakes').glob('*.json')):
        value = json.loads(statement.read_bytes())
        items.append(dict(id=value['id'], kind='mistake', rules=value['rules'], status='published',
                          published_as=[str(statement.relative_to(repo))]))
    claimed = {p for item in items for p in item['published_as']}
    items[0]['published_as'].extend(sorted(set(paths) - claimed))
    expected = Counter(item['kind'] for item in items)
    (repo / manifest).write_text(json.dumps(dict(set=kind, items=items)))
    git(repo, 'add', '.')
    git(repo, 'commit', '-qm', 'publish synthetic rehearsal')
    commit = git(repo, 'rev-parse', 'HEAD')
    deny = folder / 'entries'
    entries = synthetic_entries()
    deny.write_text('\n'.join(entries) + '\n')
    pr = folder / 'pr'
    pr.write_text('Publish public synthetic cases for a local rehearsal.')
    common = dict(repo=repo, commit=commit, public_url=remote, branch='public-rehearsal',
                  pr_title='Public rehearsal', pr_text=pr, deny_list=deny,
                  expected_cases=expected['case'], expected_mistakes=expected['mistake'])
    report = folder / 'first'
    result, first = cli(folder, common, 'check', report,
        ['--base', base, '--manifest', manifest, '--report', str(report)])
    if result.returncode != 1:
        raise RuntimeError('initial check did not evaluate; inspect its time log')
    value = json.loads((report / 'report.json').read_bytes())
    if any(line['stop'] for line in value['lines']):
        raise RuntimeError('public inputs produced a false name stop')
    exceptional = [line for line in value['lines'] if line['needs_answer']] + value['exceptions']
    answers = folder / 'answers.json'
    answers.write_text(json.dumps(dict(list_digest=value['digest'], answers=[
        dict(digest=line['digest'], reason='Rehearsal only: reviewed made-up public fixture',
             **(dict(path=line['path'], sha256=line['sha256']) if line['kind'] == 'file' else {})) for line in exceptional]), indent=2))
    answer_counts = Counter(line['kind'] for line in exceptional)
    answer_counts['whole_list'] = 1
    # The rehearsal simulates the owner's answers openly. It is never an
    # unattended approval policy for a private set.
    print(kind + ': rehearsal answers written to ' + str(answers), flush=True)
    print(kind + ': answers by kind ' + json.dumps(dict(answer_counts), sort_keys=True), flush=True)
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
                        files=len(paths), answers=json.loads(answers.read_text()), answers_by_kind=dict(answer_counts),
                        new_list_counts=value['counts'], expected_totals=dict(expected),
                        report_bytes=(approved / 'report.json').stat().st_size)
    measurements['may_also_read_as'] = sum(bool(line.get('readings')) for line in value['lines'])
    measurements['reading_samples'] = [dict(text=line['text'], readings=line['readings'])
                                       for line in value['lines'] if line.get('readings')][:10]
    print(kind + ': lines by kind ' + json.dumps(value['counts'], sort_keys=True), flush=True)
    print(kind + ': may also read as ' + str(measurements['may_also_read_as']), flush=True)
    (folder / 'metrics.json').write_text(json.dumps(measurements, indent=2))
    if kind == 'conformance':
        recording = None
        for path in sorted((repo / prefix / 'recordings').glob('*/exchanges/*.jsonl')):
            rows = [json.loads(row) for row in path.read_bytes().splitlines()]
            for row in rows:
                response = row.get('response')
                if isinstance(response, dict) and isinstance(response.get('body'), str):
                    response['body'] = base64.b64encode(gzip.compress(entries[0].encode(), mtime=0)).decode()
                    response['body_encoding'] = 'base64'
                    response.setdefault('headers', []).append(['content-encoding', 'gzip'])
                    recording = path
                    break
            if recording is not None:
                path.write_text(''.join(json.dumps(row) + '\n' for row in rows))
                break
        if recording is None:
            raise RuntimeError('no recorded response body in exchange JSONL')
        git(repo, 'add', '.')
        tree = git(repo, 'write-tree')
        common['commit'] = git(repo, 'commit-tree', tree, '-p', base, '-m', 'synthetic planted recording')
        planted = folder / 'planted'
        result, measured = cli(folder, common, 'check', planted,
            ['--base', base, '--manifest', manifest, '--report', str(planted)])
        value = json.loads((planted / 'report.json').read_bytes())
        hits = [line for line in value['lines'] if 1 in line['entries'] and line['stop']]
        if result.returncode != 1 or not hits:
            raise RuntimeError('planted gzip name was missed')
        measurements['planted'] = dict(**measured, hits=hits, report_bytes=(planted / 'report.json').stat().st_size)
        (folder / 'metrics.json').write_text(json.dumps(measurements, indent=2))
    print(kind + ': approved; metrics saved')


def measure_list(root):
    """Hold out public material without changing any folding or display rule."""
    sys.path.insert(0, str(SCRIPT.parent))
    import new_text
    tracked = [name for name in git(ROOT, 'ls-files', '-z').split('\0') if name]
    held = set()
    selected = {}
    for kind, count in HOLDOUT_COUNTS:
        prefix = ROOT / 'docs/specs' / kind
        cases = sorted((prefix / 'cases').glob('*/case.json'))[:count]
        if len(cases) != count:
            raise RuntimeError('not enough cases for holdout')
        selected[kind] = len(cases)
        for case in cases:
            held.update(str(path.relative_to(ROOT)) for path in case.parent.rglob('*') if path.is_file())
    held.update(name for name in tracked if '/mistakes/' in name or '/recordings/' in name)
    public = [((ROOT / name).read_bytes(), name) for name in tracked if name not in held]
    items = []
    for name in sorted(held):
        items.append(dict(id=len(items) + 1, path=name, kind='path', data=name.encode(), whole=True))
        items.append(dict(id=len(items) + 1, path=name, kind='file', data=(ROOT / name).read_bytes()))
    entries = ['Zqxvoria Plenwick'] + ['Qzvaxoria%02d Pelquendor%02d' % (n, n) for n in range(19)]
    started = time.monotonic()
    vocabulary = new_text.Vocabulary()
    vocabulary.add_many(public, 4)
    result = new_text.compare(vocabulary, entries, items, 4)
    spec = importlib.util.spec_from_file_location('prepare_sample', SCRIPT)
    prepare = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(prepare)
    exceptions = [exception for item in items if item['kind'] == 'file'
                  for exception in [prepare.file_exception(item['path'], item['data'])] if exception]
    report = dict({k: v for k, v in result.items() if k != 'decoded'}, exceptions=exceptions)
    with (root / 'list-report.json').open('w') as output:
        json.dump(report, output, ensure_ascii=True, indent=2)
    def group(row):
        return dict(kind=row['kind'], text=row['text'], count=row['count'],
                    characters=len(row['text']), files=len(row['files']), digest=row['digest'])
    metrics = dict(seconds=round(time.monotonic() - started, 3), cases=selected,
                   public_files=len(public), held_files=len(held), counts=result['counts'],
                   report_bytes=(root / 'list-report.json').stat().st_size,
                   answers=1 + result['counts']['needs_answer'] + len(exceptions),
                   file_exceptions=len(exceptions), sample_seed=6027,
                   ten_largest_groups=[group(r) for r in sorted(result['lines'], key=lambda r: (-r['count'], r['digest']))[:10]],
                   ten_longest_units=[group(r) for r in sorted(result['lines'], key=lambda r: (-len(r['text']), r['digest']))[:10]])
    metrics['may_also_read_as'] = sum(bool(line.get('readings')) for line in result['lines'])
    metrics['reading_samples'] = [dict(text=line['text'], readings=line['readings'])
                                 for line in result['lines'] if line.get('readings')][:10]
    sample = random.Random(metrics['sample_seed']).sample(result['lines'], min(40, len(result['lines'])))
    sample_result = dict(report, lines=sample, front=[], findings=[], short_entries=result['counts']['short_entries'])
    (root / 'list-sample.txt').write_bytes(b''.join(prepare.report_chunks(sample_result, [])))
    (root / 'list-metrics.json').write_text(json.dumps(metrics, ensure_ascii=True, indent=2))
    print('Holdout counts: ' + json.dumps(result['counts'], sort_keys=True), flush=True)
    print('Holdout seconds: ' + str(metrics['seconds']), flush=True)


def main():
    global LOG_ROOT
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scratch', required=True, type=Path)
    parser.add_argument('--measure-list', action='store_true')
    parser.add_argument('--set', choices=('judge', 'conformance', 'steering'))
    args = parser.parse_args()
    if not args.scratch.is_absolute() or not args.scratch.is_dir() or any(args.scratch.iterdir()):
        parser.error('scratch must be an empty absolute directory created with mktemp -d')
    LOG_ROOT = args.scratch
    if args.measure_list:
        measure_list(args.scratch)
        return
    for kind in ([args.set] if args.set else ('judge', 'conformance', 'steering')):
        rehearsal(args.scratch, kind)


if __name__ == '__main__':
    main()
