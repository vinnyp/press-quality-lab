#!/usr/bin/env python3
"""Search text for private content without ever printing it.

Three searches whose inputs (a deny list, credential names, secret values) stay
private. Output is only file names, line numbers, entry numbers and counts: never
the matched text, a list entry or a value.

  deny    search files for the entries of a list file
  leaks   search for literal assignments of named variables and for value shapes
  values  search for fixed strings read from standard input

Exit 0: nothing found. Exit 1: at least one hit. Exit 2: refused or error, including
a run that searched no file or only empty input. Every mode states how many files and
bytes it searched.
"""
import argparse
import bisect
import os
import re
import sys
import tempfile
import unicodedata

TOKEN = r'[A-Za-z0-9_\-]'
BUILTIN_SHAPES = [re.compile(r'sk-ant-' + TOKEN + r'{8,}')]


class Refused(Exception):
    pass


SEPARATORS = re.compile(r'(?:\\[nt]|[\s_\-])+')
PLAIN_SEPARATORS = re.compile(r'[\s_\-]+')
LINE_BREAK = re.compile('\r\n|[\n\r\x0b\x0c\x1c\x1d\x1e\x85\u2028\u2029]')


def fold_with_origins(text, escapes=True):
    """The folded text and, for each folded character, its offset in `text`.

    Folding: case folded; every run of whitespace, `_`, `-` and, unless `escapes` is
    false, the two-character escapes backslash-n and backslash-t (as JSON strings
    hold them) becomes one space; nothing else is normalised.
    """
    folded, origins, pos = [], [], 0

    def word(segment, start):
        low = segment.lower()
        if len(low) == len(segment):
            folded.append(low)
            origins.extend(range(start, start + len(segment)))
        else:
            for offset, char in enumerate(segment):
                part = char.lower()
                folded.append(part)
                origins.extend([start + offset] * len(part))

    for match in (SEPARATORS if escapes else PLAIN_SEPARATORS).finditer(text):
        word(text[pos:match.start()], pos)
        folded.append(' ')
        origins.append(match.start())
        pos = match.end()
    word(text[pos:], pos)
    return ''.join(folded), origins


def fold(text, escapes=True):
    return fold_with_origins(text, escapes)[0]


def read_bytes(path):
    if path == '-':
        return sys.stdin.buffer.read()
    with open(path, 'rb') as handle:
        return handle.read()


def read_text(path):
    return read_bytes(path).decode('utf-8', errors='replace')


def check_stdin_use(paths, list_path=None):
    """Standard input is read once: refuse a second use of `-` before reading it."""
    if paths.count('-') > 1:
        raise Refused('standard input is given more than once')
    if list_path == '-' and '-' in paths:
        raise Refused('standard input holds the list, so it cannot also be searched')


NOT_REGULAR = 'a search path is not a regular file, a directory or standard input'


def refuse_unreadable_directory(error):
    raise Refused('cannot read a directory under a search path')


def expand(paths):
    """Files to search: a file, a directory (recursively, sorted), or `-`.

    A directory that cannot be listed, a symbolic link to a directory and anything
    that is not a regular file are refused, never skipped.
    """
    for path in paths:
        if path == '-':
            yield path
        elif os.path.isdir(path):
            for base, dirs, names in os.walk(path, onerror=refuse_unreadable_directory):
                dirs.sort()
                if any(os.path.islink(os.path.join(base, d)) for d in dirs):
                    raise Refused('a search path holds a symbolic link to a directory')
                for name in sorted(names):
                    member = os.path.join(base, name)
                    if not os.path.isfile(member):
                        raise Refused(NOT_REGULAR if os.path.exists(member) else 'cannot read a search path')
                    yield member
        elif os.path.isfile(path):
            yield path
        elif os.path.exists(path):
            raise Refused(NOT_REGULAR)
        else:
            raise Refused('cannot read a search path')


class Tally:
    """How many files and bytes a search read."""

    def __init__(self):
        self.files = 0
        self.bytes = 0

    def require_any(self):
        if not self.files:
            raise Refused('no file was searched')
        if not self.bytes:
            raise Refused('every file searched was empty')

    def summary(self):
        return f'{self.files} file(s), {self.bytes} byte(s) searched'


def read_searched(paths, tally):
    """(path, text) for each file to search, read one at a time and counted."""
    for path in expand(paths):
        try:
            raw = read_bytes(path)
        except OSError:
            raise Refused('cannot read a search path')
        tally.files += 1
        tally.bytes += len(raw)
        yield path, raw.decode('utf-8', errors='replace')


def label(path):
    return '<stdin>' if path == '-' else path


def load_entries(path):
    try:
        text = read_bytes(path).decode('utf-8-sig', errors='replace')
    except OSError:
        raise Refused('the list is missing or unreadable')
    entries = [line.strip() for line in text.splitlines()]
    entries = [e for e in entries if e and not e.startswith('#')]
    if not entries:
        raise Refused('the list has no entries')
    refuse_invisible(entries, 'list entry', 'list entries')
    return entries


def refuse_invisible(items, singular, plural):
    """Refuse, by count only, any item holding a control or format character."""
    invisible = sum(1 for e in items if any(unicodedata.category(c) in ('Cc', 'Cf') for c in e))
    if invisible:
        raise Refused(f'{invisible} {singular if invisible == 1 else plural} hold{"s" if invisible == 1 else ""} a control or format character')


def search_deny(paths, entries):
    """([(file, line number, entry number)], files searched).

    The whole file is folded, so an entry split by a line break, a tab or a run of
    whitespace is found; the line number is where the match starts in the file. The
    text is searched twice, folded with the escapes backslash-n and backslash-t read as
    separators and folded without, so a literal backslash before an entry that starts
    with `n` or `t` is found too; a line is reported once per entry.
    """
    folded = {escapes: [fold(e, escapes) for e in entries] for escapes in (True, False)}
    tally = Tally()
    hits = []
    for path, text in read_searched(paths, tally):
        break_ends = [m.end() for m in LINE_BREAK.finditer(text)]
        found = set()
        for escapes in (True, False):
            text_folded, origins = fold_with_origins(text, escapes)
            for index, entry in enumerate(folded[escapes], 1):
                start = text_folded.find(entry)
                while start != -1:
                    found.add((bisect.bisect_right(break_ends, origins[start]) + 1, index) if origins else (1, index))
                    start = text_folded.find(entry, start + 1)
        hits.extend((label(path), number, index) for number, index in sorted(found))
    tally.require_any()
    return hits, tally


def variant(entry):
    """The entry in another case, with its separators swapped."""
    swapped = ''.join('_' if c in '- ' else '-' if c == '_' else c for c in entry)
    return swapped.upper()


def canonical(entry):
    """The entry in lower case with every run of separators as one space, built without `fold`."""
    return PLAIN_SEPARATORS.sub(' ', entry.lower()).strip()


def self_test(entries):
    """Plant a variant and a canonical spelling of the first entry; require both found."""
    for spelling in (variant(entries[0]), canonical(entries[0])):
        with tempfile.TemporaryDirectory() as tmp:
            planted = os.path.join(tmp, 'planted.txt')
            with open(planted, 'w', encoding='utf-8') as handle:
                handle.write('planted ' + spelling + ' line\n')
            found, _ = search_deny([planted], entries[:1])
        if not found:
            raise Refused('the search did not find its planted line')


def cmd_deny(args):
    check_stdin_use(args.paths, args.list)
    entries = load_entries(args.list)
    self_test(entries)
    hits, tally = search_deny(args.paths, entries)
    for name, number, index in hits:
        print(f'{name}:{number}: deny-list entry {index}')
    print(f'{len(hits)} hit(s), {tally.summary()}')
    return 1 if hits else 0


def assignment_pattern(name):
    # NAME=v, NAME="v", export NAME=v, "NAME": "v", NAME: v. The value is what follows.
    # A quote around the name may carry the backslash a JSON string puts before it. The
    # value side does not consume one, so an escaped-quoted value starts with the
    # backslash and counts as a literal, `$(` after it included.
    #
    # The name starts after a character that cannot continue a name, or right after a
    # JSON escape \n, \t or \r. The quote may carry any run of backslashes (a key nested
    # in several JSON strings). An opening quote on the value is skipped and the two
    # characters after it kept; unquoted, the run up to a space is kept.
    quote = r'(?:\\*["\'])?'
    return re.compile(
        r'(?:(?<![A-Za-z0-9_])|(?<=\\[ntr]))' + quote + re.escape(name) + quote
        + r'\s*[=:]\s*(?:(["\'])(.{0,2})|(\S*))')


def is_literal(match):
    """A literal unless empty or a command substitution; a quote opening a quoted value
    followed by the same quote is an empty value, by anything else (a space, the other
    quote) a literal."""
    opening, quoted, bare = match.groups()
    value = quoted if opening else bare
    if not value or value.startswith('$(') or value.startswith('`'):
        return False
    return not (opening and value[0] == opening)


def refuse_empty(names):
    if any(not n for n in names):
        raise Refused('an empty --var or --shape is refused: it would match everything')


def cmd_leaks(args):
    refuse_empty(args.var + args.shape)
    check_stdin_use(args.paths)
    patterns = [assignment_pattern(n) for n in args.var]
    shapes = BUILTIN_SHAPES + [re.compile(re.escape(p) + TOKEN + '+') for p in args.shape]
    found = False
    tally = Tally()
    for path, text in read_searched(args.paths, tally):
        assigned = sum(1 for line in text.splitlines() for p in patterns for m in p.finditer(line) if is_literal(m))
        shaped = sum(len(s.findall(text)) for s in shapes)
        if assigned or shaped:
            found = True
            print(f'{label(path)}: {assigned} assignment hit(s), {shaped} shape hit(s)')
    tally.require_any()
    print(tally.summary())
    return 1 if found else 0


def cmd_values(args):
    if '-' in args.paths:
        raise Refused('standard input holds the patterns, so it cannot also be searched')
    text = read_bytes('-').decode('utf-8-sig', errors='replace')
    patterns = [line for line in (l.strip() for l in text.splitlines()) if line]
    if not patterns:
        raise Refused('no patterns on standard input')
    refuse_invisible(patterns, 'pattern', 'patterns')
    found = False
    tally = Tally()
    for path, text in read_searched(args.paths, tally):
        if any(p in text for p in patterns):
            found = True
            print(path)
    tally.require_any()
    print(tally.summary())
    return 1 if found else 0


def parser():
    top = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = top.add_subparsers(dest='mode', required=True)

    deny = sub.add_parser('deny', help='search for the entries of a deny list', description=(
        'LIST is a file with one entry per line; blank lines and lines starting with # are '
        'ignored, and entries are numbered from 1 among the rest. PATH is a file, a directory '
        '(searched recursively; an unreadable directory or a symbolic link to one is refused) '
        'or - for standard input. Matching folds case, reads _ and - as spaces and reads every '
        'run of whitespace, including a line break, and the escapes \\n and \\t, as one space, in '
        'the entry and the text, and nothing else (a letter whose upper case '
        'is a different spelling, such as sharp s, is not folded). Before searching, a '
        'variant of the first entry is planted in a temporary file and must be found, or the '
        'run refuses; so does a list entry holding a control or format character (the list is read '
        'as UTF-8, a leading byte-order mark ignored). Searching no file, or only empty input, '
        'refuses. Prints <file>:<line>: deny-list entry <n>, then the hit count and the number '
        'of files and bytes searched.'))
    deny.add_argument('--list', required=True)
    deny.add_argument('paths', nargs='+', metavar='PATH')
    deny.set_defaults(run=cmd_deny)

    leaks = sub.add_parser('leaks', help='search for literal assignments and value shapes', description=(
        'Reports, per file, the lines that assign a literal to a named variable and the '
        'values shaped like a credential. Assignment forms covered: NAME=value, NAME="value", '
        'export NAME=value, "NAME": "value" and NAME: value. A value starting with $( or a '
        'backtick, and an empty value, is not a hit. Shapes: sk-ant- followed by at least 8 '
        'token characters, and each --shape PREFIX followed by at least 1. Prints only '
        '<file>: <n> assignment hit(s), <n> shape hit(s), then the number of files and bytes '
        'searched. An empty --var or --shape is refused. Not covered: os.environ["NAME"] = "v" '
        'and setenv(...) forms; a value in URL-, base64- or JSON-escaped form; binary or '
        'compressed files, which are decoded with replacement characters and so are not '
        'searched as their content.'))
    leaks.add_argument('--var', action='append', required=True, metavar='NAME')
    leaks.add_argument('--shape', action='append', default=[], metavar='PREFIX')
    leaks.add_argument('paths', nargs='+', metavar='PATH')
    leaks.set_defaults(run=cmd_leaks)

    values = sub.add_parser('values', help='search for fixed strings read from standard input', description=(
        'Reads fixed-string patterns from standard input, one per line (never from the '
        'command line, so they stay out of process listings), and prints only the names of '
        'files that contain any of them, then the number of files and bytes searched. The match '
        'is case sensitive. Not covered: a value set through os.environ["NAME"] = "v" or setenv(...) '
        'and not written out in full; a value in URL-, base64- or JSON-escaped form (only '
        'the literal text is searched); binary or compressed files, which are decoded with '
        'replacement characters and so are not searched as their content.'))
    values.add_argument('paths', nargs='+', metavar='PATH')
    values.set_defaults(run=cmd_values)
    return top


def main():
    args = parser().parse_args()
    try:
        return args.run(args)
    except Refused as error:
        print(f'refused: {error}', file=sys.stderr)
        return 2
    except Exception as error:  # a failure to search is never a clean result
        print(f'error: {type(error).__name__}', file=sys.stderr)
        return 2


if __name__ == '__main__':
    sys.exit(main())
