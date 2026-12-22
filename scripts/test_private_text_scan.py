#!/usr/bin/env python3
"""Controls for the private text scan script.

Proves the three modes through the real command line: deny finds a listed name in a
diff, a commit message and a brief, through case and separator folding; it refuses a
missing or empty list and refuses when its planted-line self-test cannot find a
variant; leaks tells a literal assignment from a command substitution and finds the
`sk-ant-` shape; values reads its patterns from standard input. In every mode the
output (standard output and standard error) never holds the matched text or a list
entry. It proves the search never reports a clean result over a file it did not read:
a missing or unreadable path, an unreadable or linked subdirectory, a path that is not
a regular file and a run that searched no file are each refused with exit 2 and a named
reason, and every result states how many files were searched. It proves deny finds an
entry split across lines, a tab, a run of whitespace or a JSON escape, and that leaks
reads assignments inside a JSON string, after a JSON newline, tab or return escape, behind any run of backslashes and in quoted values with a leading space or an inner quote. It proves deny also finds an entry after a literal backslash, reads a list with a byte-order mark, refuses an entry holding a control or format character, refuses standard input used twice and refuses a run whose input is all empty. It does not prove the search is complete for text the folding rules do not
cover, and it does not read any real list. Every value here is synthetic, and the
`sk-ant-` shaped value is built at run time so no tracked file holds it.
"""
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/private-text-scan.py'
MARKER = 'zqxmarker'


CANNOT_READ = 'cannot read a search path'
NO_FILE = 'no file was searched'
NOT_REGULAR = 'not a regular file, a directory or standard input'
UNREADABLE_DIR = 'cannot read a directory under a search path'
LINKED_DIR = 'symbolic link to a directory'
NO_BYTES = 'every file searched was empty'
# One argument list and standard input per mode, over the given search paths.
MODES = {
    'deny': lambda lst, paths: (['deny', '--list', lst, *paths], ''),
    'leaks': lambda lst, paths: (['leaks', '--var', 'SYNTH_KEY', *paths], ''),
    'values': lambda lst, paths: (['values', *paths], 'zqxpattern\n'),
}


def run(*args, stdin='', timeout=60):
    result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), *args], input=stdin, capture_output=True, text=True, timeout=timeout)
    return result.returncode, result.stdout, result.stderr


class Scan(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)

    def write(self, name, text):
        path = self.tmp / name
        path.write_text(text, encoding='utf-8')
        return str(path)

    def make_unreadable(self, path, mode=0):
        if os.geteuid() == 0:
            self.skipTest('permissions do not bind the superuser')
        os.chmod(path, mode)
        self.addCleanup(os.chmod, path, 0o700)

    def assert_refused(self, args, reason, stdin='', timeout=60):
        try:
            code, out, err = run(*args, stdin=stdin, timeout=timeout)
        except subprocess.TimeoutExpired:
            self.fail(f'the scan did not refuse within {timeout} s: it is blocked reading a path that is not a regular file')
        self.assertEqual(code, 2, out + err)
        self.assertIn(reason, err)
        self.assertEqual(out, '')
        self.assert_no_marker(out, err)

    def assert_no_marker(self, *outputs):
        for out in outputs:
            self.assertNotIn(MARKER, out.lower())


class DenyTests(Scan):
    def test_planted_hit_in_a_diff_a_commit_message_and_a_brief_is_found_in_each(self):
        lst = self.write('list.txt', '# comment\n\nzqxmarker-alpha\nother-entry\n')
        diff = self.write('change.diff', '+++ b/x\n+ plain line\n+ uses Zqxmarker_Alpha here\n')
        commit = self.write('commit.txt', 'docs: subject\n\nbody mentions zqxmarker-alpha\n')
        brief = self.write('brief.md', 'line one\nline two\nZQXMARKER ALPHA\n')
        code, out, err = run('deny', '--list', lst, diff, commit, brief)
        self.assertEqual(code, 1, out + err)
        self.assertIn(f'{diff}:3: deny-list entry 1', out)
        self.assertIn(f'{commit}:3: deny-list entry 1', out)
        self.assertIn(f'{brief}:3: deny-list entry 1', out)
        self.assertEqual(len([l for l in out.splitlines() if 'deny-list entry' in l]), 3)
        self.assertRegex(out, r'3 hit\(s\), 3 file\(s\), \d+ byte\(s\) searched')
        self.assert_no_marker(out, err)

    def test_a_directory_is_searched_recursively_and_standard_input_is_searched(self):
        lst = self.write('list.txt', 'zqxmarker-alpha\n')
        (self.tmp / 'sub').mkdir()
        (self.tmp / 'sub' / 'nested.txt').write_text('has ZQXMARKER_ALPHA\n')
        code, out, err = run('deny', '--list', lst, str(self.tmp / 'sub'))
        self.assertEqual(code, 1, out + err)
        self.assertIn('nested.txt:1: deny-list entry 1', out)
        code, out, err = run('deny', '--list', lst, '-', stdin='x\nZqxmarker alpha\n')
        self.assertEqual(code, 1, out + err)
        self.assertIn(':2: deny-list entry 1', out)
        self.assert_no_marker(out, err)

    def test_case_and_separator_variants_of_a_listed_name_match(self):
        lst = self.write('list.txt', 'example-name\n')
        for variant in ('Example_Name', 'EXAMPLE NAME', 'example_name'):
            with self.subTest(variant=variant):
                f = self.write('v.txt', f'before {variant} after\n')
                code, out, err = run('deny', '--list', lst, f)
                self.assertEqual(code, 1, out + err)
                self.assertIn(':1: deny-list entry 1', out)

    def test_clean_text_exits_zero(self):
        lst = self.write('list.txt', 'example-name\n')
        f = self.write('clean.txt', 'nothing listed here\n')
        code, out, err = run('deny', '--list', lst, f)
        self.assertEqual(code, 0, out + err)
        self.assertIn('0 hit(s), 1 file(s), 20 byte(s) searched', out)

    def test_an_empty_list_and_a_missing_list_each_refuse_with_exit_two(self):
        f = self.write('t.txt', 'text\n')
        empty = self.write('empty.txt', '# only a comment\n\n   \n')
        for lst in (empty, str(self.tmp / 'missing.txt')):
            with self.subTest(lst=lst):
                code, out, err = run('deny', '--list', lst, f)
                self.assertEqual(code, 2, out + err)
                self.assertNotIn('deny-list entry', out)
        self.assert_refused(['deny', '--list', empty, f], 'the list has no entries')
        self.assert_refused(['deny', '--list', str(self.tmp / 'missing.txt'), f], 'the list is missing or unreadable')

    def test_the_self_test_refuses_when_the_matcher_cannot_find_the_planted_variant(self):
        # Upper-casing the entry gives STRASSE, which a lower-casing matcher cannot read
        # as the entry, so the planted line is not found and the search must refuse
        # even though the text under search holds the entry itself.
        lst = self.write('list.txt', 'stra\u00dfe-zqxmarker\n')
        f = self.write('t.txt', 'stra\u00dfe zqxmarker\n')
        code, out, err = run('deny', '--list', lst, f)
        self.assertEqual(code, 2, out + err)
        self.assertNotIn('deny-list entry', out)
        self.assertIn('the search did not find its planted line', err)
        self.assert_no_marker(out, err)

    def test_an_entry_split_across_lines_by_a_double_space_or_a_json_escape_is_found(self):
        lst = self.write('list.txt', 'alpha-zqxmarker widget\nsecond entry\n')
        cases = {
            'wrapped': ('x\ny\nsay alpha\nzqxmarker   widget now\n', 3),
            'doubled': ('x\nalpha  zqxmarker\twidget\n', 2),
            'newline escape': ('{"a":1}\n{"t":"say alpha\\nzqxmarker\\twidget"}\n', 2),
            'carriage return': ('x\r\nalpha\r\nZQXMARKER_widget\r\n', 2),
        }
        for name, (text, line) in cases.items():
            with self.subTest(case=name):
                f = self.write('t.txt', text)
                code, out, err = run('deny', '--list', lst, f)
                self.assertEqual(code, 1, out + err)
                self.assertIn(f'{f}:{line}: deny-list entry 1\n', out)
                self.assertRegex(out, r'1 hit\(s\), 1 file\(s\), \d+ byte\(s\) searched')
                self.assert_no_marker(out, err)

    def test_a_literal_backslash_before_an_entry_starting_with_n_or_t_is_found(self):
        for entry, letter in (('nzqxtool', 'n'), ('tzqxtool', 't')):
            lst = self.write('list.txt', entry + '\n')
            cases = {
                'path': f'x\nC:\\{entry}\n',
                'json': f'x\n{{"p":"C:\\\\{entry}"}}\n',
            }
            for name, text in cases.items():
                with self.subTest(letter=letter, case=name):
                    f = self.write('t.txt', text)
                    code, out, err = run('deny', '--list', lst, f)
                    self.assertEqual(code, 1, out + err)
                    self.assertIn(f'{f}:2: deny-list entry 1\n', out)
                    self.assertRegex(out, r'1 hit\(s\), 1 file\(s\), \d+ byte\(s\) searched')
                    self.assert_no_marker(out, err)

    def test_an_escape_only_match_and_a_plain_only_match_are_both_reported_once_per_line(self):
        lst = self.write('list.txt', 'alpha-zqxwidget\nnzqxtool\n')
        f = self.write('t.txt', 'say alpha\\nzqxwidget\nC:\\nzqxtool and alpha zqxwidget\n')
        code, out, err = run('deny', '--list', lst, f)
        self.assertEqual(code, 1, out + err)
        lines = [l for l in out.splitlines() if 'deny-list entry' in l]
        self.assertEqual(lines, [f'{f}:1: deny-list entry 1', f'{f}:2: deny-list entry 1', f'{f}:2: deny-list entry 2'])

    def test_a_list_starting_with_a_byte_order_mark_finds_its_first_entry(self):
        lst = self.tmp / 'bom.txt'
        lst.write_bytes(b'\xef\xbb\xbfzqxmarker-alpha\nsecond-entry\n')
        f = self.write('t.txt', 'has zqxmarker alpha here\n')
        code, out, err = run('deny', '--list', str(lst), f)
        self.assertEqual(code, 1, out + err)
        self.assertIn(f'{f}:1: deny-list entry 1\n', out)
        self.assert_no_marker(out, err)

    def test_an_entry_holding_a_format_or_control_character_is_refused_by_count_only(self):
        f = self.write('t.txt', 'text\n')
        for name, entry in {'zero width space': 'zqxmarker\u200balpha', 'tab inside': 'zqxmarker\talpha', 'soft hyphen': 'zqxmarker\u00adalpha'}.items():
            with self.subTest(case=name):
                lst = self.write('list.txt', 'fine-entry\n' + entry + '\n')
                code, out, err = run('deny', '--list', lst, f)
                self.assertEqual(code, 2, out + err)
                self.assertIn('1 list entry holds a control or format character', err)
                self.assertEqual(out, '')
                self.assert_no_marker(out, err)

    def test_the_self_test_also_requires_a_canonical_spelling_of_the_entry_to_match(self):
        import importlib.util
        spec = importlib.util.spec_from_file_location('private_text_scan_under_test', SCRIPT)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        planted = []
        real = module.search_deny

        def only_finds_upper_case(paths, entries):
            text = Path(paths[0]).read_text(encoding='utf-8')
            planted.append(text)
            return ([('f', 1, 1)] if text != text.lower() else []), 1

        module.search_deny = only_finds_upper_case
        try:
            with self.assertRaises(module.Refused) as caught:
                module.self_test(['Zqx-Marker  alpha'])
        finally:
            module.search_deny = real
        self.assertIn('planted line', str(caught.exception))
        self.assertTrue(any('zqx marker alpha' in t for t in planted), planted)

    def test_standard_input_given_twice_or_as_a_path_when_it_holds_the_list_is_refused(self):
        lst = self.write('list.txt', 'example-name\n')
        f = self.write('t.txt', 'text\n')
        self.assert_refused(['deny', '--list', lst, '-', '-'], 'standard input is given more than once', 'x\n')
        self.assert_refused(['deny', '--list', lst, '-', f, '-'], 'standard input is given more than once', 'x\n')
        self.assert_refused(['deny', '--list', '-', '-'], 'standard input holds the list', 'example-name\n')
        self.assert_refused(['deny', '--list', '-', f, '-'], 'standard input holds the list', 'example-name\n')
        code, out, err = run('deny', '--list', '-', f, stdin='example-name\n')
        self.assertEqual(code, 0, out + err)

    def test_empty_input_is_refused_and_an_empty_file_among_non_empty_ones_is_not(self):
        lst = self.write('list.txt', 'example-name\n')
        empty = self.write('empty.txt', '')
        self.assert_refused(['deny', '--list', lst, empty], NO_BYTES)
        self.assert_refused(['deny', '--list', lst, '-'], NO_BYTES, '')
        self.assert_refused(['deny', '--list', lst, empty, empty], NO_BYTES)

    def test_an_empty_directory_and_a_run_that_searches_no_file_refuse(self):
        lst = self.write('list.txt', 'example-name\n')
        (self.tmp / 'empty').mkdir()
        (self.tmp / 'onlydirs' / 'inner').mkdir(parents=True)
        for target in ('empty', 'onlydirs'):
            with self.subTest(target=target):
                self.assert_refused(['deny', '--list', lst, str(self.tmp / target)], NO_FILE)

    def test_a_zero_byte_file_among_non_empty_ones_counts_as_searched(self):
        lst = self.write('list.txt', 'example-name\n')
        zero = self.write('zero.txt', '')
        full = self.write('full.txt', 'abc\n')
        code, out, err = run('deny', '--list', lst, zero, full)
        self.assertEqual(code, 0, out + err)
        self.assertIn('0 hit(s), 2 file(s), 4 byte(s) searched', out)

    def test_files_are_counted_across_every_search_path_and_directory(self):
        lst = self.write('list.txt', 'example-name\n')
        (self.tmp / 'dir' / 'sub').mkdir(parents=True)
        (self.tmp / 'dir' / 'a.txt').write_text('a\n')
        (self.tmp / 'dir' / 'sub' / 'b.txt').write_text('b\n')
        f = self.write('c.txt', 'c\n')
        code, out, err = run('deny', '--list', lst, str(self.tmp / 'dir'), f, '-', stdin='d\n')
        self.assertEqual(code, 0, out + err)
        self.assertIn('0 hit(s), 4 file(s), 8 byte(s) searched', out)

    def test_help_states_the_folding(self):
        code, out, err = run('deny', '--help')
        self.assertEqual(code, 0)
        self.assertIn('case', out.lower())
        self.assertIn('_', out)


class RefusalTests(Scan):
    """A path that cannot be read as a file or directory is refused in every mode."""

    def test_a_missing_search_path_is_refused_in_each_mode(self):
        lst = self.write('list.txt', 'example-name\n')
        for mode, build in MODES.items():
            with self.subTest(mode=mode):
                args, stdin = build(lst, [str(self.tmp / 'missing.txt')])
                self.assert_refused(args, CANNOT_READ, stdin)

    def test_an_unreadable_file_is_refused_in_each_mode(self):
        lst = self.write('list.txt', 'example-name\n')
        locked = self.write('locked.txt', 'text\n')
        self.make_unreadable(locked)
        for mode, build in MODES.items():
            with self.subTest(mode=mode):
                args, stdin = build(lst, [locked])
                self.assert_refused(args, CANNOT_READ, stdin)

    def test_an_unreadable_subdirectory_is_refused_in_each_mode(self):
        lst = self.write('list.txt', 'example-name\n')
        (self.tmp / 'tree' / 'locked').mkdir(parents=True)
        (self.tmp / 'tree' / 'locked' / 'f.txt').write_text('example name zqxpattern\n')
        (self.tmp / 'tree' / 'ok.txt').write_text('fine\n')
        self.make_unreadable(self.tmp / 'tree' / 'locked')
        for mode, build in MODES.items():
            with self.subTest(mode=mode):
                args, stdin = build(lst, [str(self.tmp / 'tree')])
                self.assert_refused(args, UNREADABLE_DIR, stdin)

    def test_a_symbolic_link_to_a_directory_is_refused_in_each_mode(self):
        lst = self.write('list.txt', 'example-name\n')
        (self.tmp / 'real').mkdir()
        (self.tmp / 'real' / 'f.txt').write_text('example name zqxpattern\n')
        (self.tmp / 'tree').mkdir()
        (self.tmp / 'tree' / 'ok.txt').write_text('fine\n')
        os.symlink(self.tmp / 'real', self.tmp / 'tree' / 'linked')
        for mode, build in MODES.items():
            with self.subTest(mode=mode):
                args, stdin = build(lst, [str(self.tmp / 'tree')])
                self.assert_refused(args, LINKED_DIR, stdin)

    def test_a_fifo_as_a_search_path_or_inside_a_directory_is_refused_in_each_mode(self):
        lst = self.write('list.txt', 'example-name\n')
        fifo = str(self.tmp / 'pipe')
        os.mkfifo(fifo)
        (self.tmp / 'tree').mkdir()
        os.mkfifo(self.tmp / 'tree' / 'pipe')
        for mode, build in MODES.items():
            for target in (fifo, str(self.tmp / 'tree')):
                with self.subTest(mode=mode, target=target):
                    args, stdin = build(lst, [target])
                    self.assert_refused(args, NOT_REGULAR, stdin, timeout=5)

    def test_an_empty_directory_is_refused_in_leaks_and_values(self):
        lst = self.write('list.txt', 'example-name\n')
        (self.tmp / 'empty').mkdir()
        for mode in ('leaks', 'values'):
            with self.subTest(mode=mode):
                args, stdin = MODES[mode](lst, [str(self.tmp / 'empty')])
                self.assert_refused(args, NO_FILE, stdin)


class LeaksTests(Scan):
    def test_command_substitutions_are_not_hits_and_literals_are(self):
        not_hits = self.write('safe.sh', 'SYNTH_KEY=$(security find-generic-password -w)\nSYNTH_KEY=`security find-generic-password`\nSYNTH_KEY="$(cmd)"\nexport SYNTH_KEY=$(cmd)\n')
        code, out, err = run('leaks', '--var', 'SYNTH_KEY', not_hits)
        self.assertEqual(code, 0, out + err)
        bare = self.write('bare.sh', 'SYNTH_KEY=literalzqxmarker\n')
        quoted = self.write('quoted.sh', 'export SYNTH_KEY="literalzqxmarker"\n')
        jsonish = self.write('c.json', '{"SYNTH_KEY": "literalzqxmarker"}\n')
        for f in (bare, quoted, jsonish):
            with self.subTest(f=f):
                code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
                self.assertEqual(code, 1, out + err)
                self.assertIn(f'{f}: 1 assignment hit(s), 0 shape hit(s)', out)
                self.assert_no_marker(out, err)

    def test_an_assignment_inside_a_json_string_with_escaped_quotes_is_a_hit(self):
        for name, text in {
            'escaped literal': '{"content":"{\\"SYNTH_KEY\\": \\"literalzqxmarker\\"}"}\n',
            'escaped substitution stays a hit': '{"command":"SYNTH_KEY=\\"$(security find-generic-password -w)\\" run"}\n',
        }.items():
            with self.subTest(case=name):
                f = self.write('log.jsonl', text)
                code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
                self.assertEqual(code, 1, out + err)
                self.assertIn(f'{f}: 1 assignment hit(s), 0 shape hit(s)', out)
                self.assert_no_marker(out, err)

    def test_an_assignment_after_a_json_newline_tab_or_return_escape_is_a_hit(self):
        for escape in ('\\n', '\\t', '\\r'):
            for name, tail, hits in (('literal', 'literalzqxmarker', 1), ('substitution', '$(cmd)', 0), ('longer name', None, 0)):
                with self.subTest(escape=escape, case=name):
                    key = 'OTHER_SYNTH_KEY' if tail is None else 'SYNTH_KEY'
                    f = self.write('log.jsonl', '{"content":"PATH=/usr/bin' + escape + key + '=' + (tail or 'literalzqxmarker') + '"}\n')
                    code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
                    self.assertEqual(code, 1 if hits else 0, out + err)
                    if hits:
                        self.assertIn(f'{f}: 1 assignment hit(s), 0 shape hit(s)', out)
                    self.assert_no_marker(out, err)

    def test_a_key_quoted_behind_any_run_of_backslashes_is_a_hit(self):
        for count in (1, 2, 3, 5):
            with self.subTest(backslashes=count):
                q = '\\' * count + '"'
                f = self.write('log.jsonl', '{' + q + 'SYNTH_KEY' + q + ': ' + q + 'literalzqxmarker' + q + '}\n')
                code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
                self.assertEqual(code, 1, out + err)
                self.assertIn(f'{f}: 1 assignment hit(s), 0 shape hit(s)', out)
                self.assert_no_marker(out, err)

    def test_a_quoted_value_with_a_leading_space_or_an_inner_quote_is_a_hit(self):
        for name, text, hits in (
            ('leading space', 'SYNTH_KEY=" literalzqxmarker"\n', 1),
            ('leading space single quote', "SYNTH_KEY=' literalzqxmarker'\n", 1),
            ('inner double quote', "SYNTH_KEY='\"literalzqxmarker\"'\n", 1),
            ('inner single quote', 'SYNTH_KEY="\'literalzqxmarker\'"\n', 1),
            ('empty double', 'SYNTH_KEY=""\n', 0),
            ('empty single', "SYNTH_KEY=''\n", 0),
            ('quoted substitution', 'SYNTH_KEY="$(cmd)"\n', 0),
            ('quoted backtick', "SYNTH_KEY='`cmd`'\n", 0),
        ):
            with self.subTest(case=name):
                f = self.write('t.sh', text)
                code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
                self.assertEqual(code, 1 if hits else 0, out + err)
                if hits:
                    self.assertIn(f'{f}: 1 assignment hit(s), 0 shape hit(s)', out)
                self.assert_no_marker(out, err)

    def test_an_empty_var_or_shape_is_refused(self):
        f = self.write('t.txt', 'text\n')
        self.assert_refused(['leaks', '--var', '', f], 'an empty --var or --shape')
        self.assert_refused(['leaks', '--var', 'SYNTH_KEY', '--var', '', f], 'an empty --var or --shape')
        self.assert_refused(['leaks', '--var', 'SYNTH_KEY', '--shape', '', f], 'an empty --var or --shape')

    def test_a_name_that_only_ends_with_the_variable_name_and_an_empty_value_are_no_hit(self):
        for name, text in {
            'longer name': 'OTHER_SYNTH_KEY=literalzqxmarker\n',
            'empty quoted value': 'SYNTH_KEY=""\n',
            'empty value': 'SYNTH_KEY=\n',
        }.items():
            with self.subTest(case=name):
                f = self.write('t.sh', text)
                code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
                self.assertEqual(code, 0, out + err)
                self.assertEqual(out, f'1 file(s), {len(text.encode())} byte(s) searched\n')

    def test_the_sk_ant_shape_needs_eight_token_characters(self):
        seven = self.write('seven.txt', 'seen sk-' + 'ant-' + 'abcdefg end\n')
        eight = self.write('eight.txt', 'seen sk-' + 'ant-' + 'abcdefgh end\n')
        code, out, err = run('leaks', '--var', 'SYNTH_KEY', seven)
        self.assertEqual(code, 0, out + err)
        code, out, err = run('leaks', '--var', 'SYNTH_KEY', eight)
        self.assertEqual(code, 1, out + err)
        self.assertIn(f'{eight}: 0 assignment hit(s), 1 shape hit(s)', out)

    def test_every_run_states_the_number_of_files_searched(self):
        a = self.write('a.txt', 'clean\n')
        b = self.write('b.txt', 'SYNTH_KEY=literalzqxmarker\n')
        code, out, err = run('leaks', '--var', 'SYNTH_KEY', a, b)
        self.assertEqual(code, 1, out + err)
        self.assertEqual(out.splitlines()[-1], '2 file(s), 33 byte(s) searched')

    def test_an_sk_ant_shaped_value_is_a_hit_and_is_not_printed(self):
        value = 'sk-' + 'ant-' + 'zqxmarker' + 'ABCDEFGH12345678'
        f = self.write('log.txt', f'token seen: {value}\n')
        code, out, err = run('leaks', '--var', 'SYNTH_KEY', f)
        self.assertEqual(code, 1, out + err)
        self.assertIn(f'{f}: 0 assignment hit(s), 1 shape hit(s)', out)
        self.assert_no_marker(out, err)
        self.assertNotIn('ABCDEFGH', out + err)

    def test_an_extra_shape_prefix_is_a_hit(self):
        f = self.write('log.txt', 'key zqxpfx_ABCDEFGH12345678 seen\n')
        code, out, err = run('leaks', '--var', 'SYNTH_KEY', '--shape', 'zqxpfx_', f)
        self.assertEqual(code, 1, out + err)
        self.assertIn('0 assignment hit(s), 1 shape hit(s)', out)
        self.assert_no_marker(out, err)


class ValuesTests(Scan):
    def test_a_pattern_read_from_standard_input_matches_and_only_the_file_name_prints(self):
        hit = self.write('hit.log', 'a line with Zqxmarker-VALUE-123 inside\n')
        miss = self.write('miss.log', 'nothing here\n')
        code, out, err = run('values', hit, miss, stdin='zqxmarker-VALUE-123\n')
        self.assertEqual(code, 0, out + err)
        self.assertEqual(out, '2 file(s), 52 byte(s) searched\n')  # the match is case sensitive: wrong case is no hit
        code, out, err = run('values', hit, miss, stdin='Zqxmarker-VALUE-123\n')
        self.assertEqual(code, 1, out + err)
        self.assertEqual(out, f'{hit}\n2 file(s), 52 byte(s) searched\n')
        self.assert_no_marker(out, err)

    def test_patterns_starting_with_a_byte_order_mark_find_their_first_value(self):
        f = self.write('hit.log', 'a line with zqxmarker-FIRST inside\n')
        code, out, err = run('values', f, stdin='\ufeffzqxmarker-FIRST\nother\n')
        self.assertEqual(code, 1, out + err)
        self.assertIn(f'{f}\n', out)
        self.assert_no_marker(out, err)

    def test_a_pattern_holding_a_zero_width_space_is_refused_by_count_only(self):
        f = self.write('t.log', 'text\n')
        self.assert_refused(['values', f], '1 pattern holds a control or format character', 'fine\nzqxmarker\u200balpha\n')

    def test_empty_input_is_refused_in_leaks_and_values(self):
        empty = self.write('empty.txt', '')
        self.assert_refused(['leaks', '--var', 'SYNTH_KEY', empty], NO_BYTES)
        self.assert_refused(['values', empty], NO_BYTES, 'zqxpattern\n')

    def test_empty_standard_input_refuses(self):
        f = self.write('t.log', 'text\n')
        for stdin in ('', '\n\n'):
            with self.subTest(stdin=stdin):
                self.assert_refused(['values', f], 'no patterns on standard input', stdin)

    def test_help_in_leaks_and_values_states_what_the_search_does_not_cover(self):
        for mode in ('leaks', 'values'):
            with self.subTest(mode=mode):
                code, out, err = run(mode, '--help')
                self.assertEqual(code, 0, out + err)
                text = ' '.join(out.split())
                self.assertIn('Not covered', text)
                self.assertIn('setenv', text)
                self.assertIn('base64', text)
                self.assertIn('binary', text)

    def test_standard_input_among_the_search_paths_is_refused(self):
        f = self.write('t.log', 'text\n')
        self.assert_refused(['values', '-'], 'cannot also be searched', 'secretvalue\n')
        self.assert_refused(['values', f, '-'], 'cannot also be searched', 'secretvalue\n')


if __name__ == '__main__':
    unittest.main()
