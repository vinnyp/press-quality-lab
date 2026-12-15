"""Resolve runnable Go engine-test references in the steering case catalogue."""
import os
import re
import subprocess


GATE_TAGS = ('', 'scripted', 'necessity_test', 'scripted,necessity_test')


def engine_test_problems(root, cases):
    problems = []
    environment = dict(os.environ, GOTOOLCHAIN='local', GOPROXY='off', GOFLAGS='-mod=readonly')
    for path, name in sorted(set(re.findall(r'`([^`\s]+_test\.go):([A-Za-z_]\w*)`', cases))):
        source = root / path
        reference = path + ':' + name
        if not source.is_file():
            problems.append('missing engine test file: ' + reference)
            continue
        text = source.read_text()
        function = re.search(r'^func\s+' + re.escape(name) + r'\s*\([^)]*\)\s*\{', text, re.M)
        if not function:
            problems.append('missing engine test function: ' + reference)
            continue
        body = text[function.end():]
        body = re.sub(r'\A(?:\s+|//[^\n]*\n|/\*.*?\*/)*', '', body, flags=re.S)
        if re.match(r't\.Skip(?:f|Now)?\s*\(', body):
            problems.append('skipped engine test: ' + reference)
            continue
        for tags in GATE_TAGS:
            command = ['go', 'test', '-list', '^' + name + '$']
            if tags:
                command += ['-tags', tags]
            command += ['./' + str(source.parent.relative_to(root))]
            result = subprocess.run(command, cwd=root, env=environment, text=True,
                                    stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
            if result.returncode == 0 and name in result.stdout.splitlines():
                break
        else:
            problems.append('engine test not runnable by gate: ' + reference)
    return problems
