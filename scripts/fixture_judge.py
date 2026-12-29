"""Frozen input/output replies for historical runner controls, not grading."""
import json
from pathlib import Path
import sys


def key(document):
    return json.dumps(document, sort_keys=True, separators=(',', ':'), ensure_ascii=False)


def freeze(cases, destination):
    """Capture replies before a control mutates its case or expectation."""
    replies = {}
    for path in sorted(cases.glob('*/case.json')):
        case = json.loads(path.read_text())
        if case['kind'] != 'judge-checked':
            continue
        request = key(json.loads(path.with_name('input.json').read_text()))
        expect = case['expect']
        reply = {'output': expect['judge_output'],
                 'exit': expect.get('judge_exit_code', expect['exit_code'])}
        if request in replies and replies[request] != reply:
            raise ValueError('fixture input has conflicting replies')
        replies[request] = reply
    if not replies:
        raise ValueError('fixture has no judge-checked replies')
    destination.write_text(json.dumps(replies, ensure_ascii=False) + '\n')


def reply(table, request):
    frozen = json.loads(table.read_text())
    return frozen[key(request)]


if __name__ == '__main__':
    try:
        result = reply(Path(sys.argv[1]), json.load(sys.stdin))
        print(json.dumps(result['output'], ensure_ascii=False))
        sys.exit(result['exit'])
    except (OSError, ValueError, KeyError, IndexError) as exc:
        print('fixture judge refused: ' + str(exc), file=sys.stderr)
        sys.exit(70)
