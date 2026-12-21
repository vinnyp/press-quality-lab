#!/usr/bin/env python3
"""Controls for the private text scan script.

Proves the three modes through the real command line: deny finds a listed name in a
diff, a commit message and a brief, through case and separator folding; it refuses a
missing or empty list and refuses when its planted-line self-test cannot find a
variant; leaks tells a literal assignment from a command substitution and finds the
`sk-ant-` shape; values reads its patterns from standard input. In every mode the
output (standard output and standard error) never holds the matched text or a list
entry. It does not prove the search is complete for text the folding rules do not
cover, and it does not read any real list. Every value here is synthetic, and the
`sk-ant-` shaped value is built at run time so no tracked file holds it.
"""
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/private-text-scan.py'
MARKER = 'zqxmarker'


def run(*args, stdin=''):
    result = subprocess.run([sys.executable, '-I', '-B', str(SCRIPT), *args], input=stdin, capture_output=True, text=True, timeout=60)
    return result.returncode, result.stdout, result.stderr


class Scan(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp, True)

    def write(self, name, text):
        path = self.tmp / name
        path.write_text(text, encoding='utf-8')
        return str(path)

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
        self.assertIn('3 hit', out)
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
        self.assertIn('0 hit', out)

    def test_an_empty_list_and_a_missing_list_each_refuse_with_exit_two(self):
        f = self.write('t.txt', 'text\n')
        empty = self.write('empty.txt', '# only a comment\n\n   \n')
        for lst in (empty, str(self.tmp / 'missing.txt')):
            with self.subTest(lst=lst):
                code, out, err = run('deny', '--list', lst, f)
                self.assertEqual(code, 2, out + err)
                self.assertNotIn('deny-list entry', out)

    def test_the_self_test_refuses_when_the_matcher_cannot_find_the_planted_variant(self):
        # Upper-casing the entry gives STRASSE, which a lower-casing matcher cannot read
        # as the entry, so the planted line is not found and the search must refuse
        # even though the text under search holds the entry itself.
        lst = self.write('list.txt', 'stra\u00dfe-zqxmarker\n')
        f = self.write('t.txt', 'stra\u00dfe zqxmarker\n')
        code, out, err = run('deny', '--list', lst, f)
        self.assertEqual(code, 2, out + err)
        self.assertNotIn('deny-list entry', out)
        self.assert_no_marker(out, err)

    def test_help_states_the_folding(self):
        code, out, err = run('deny', '--help')
        self.assertEqual(code, 0)
        self.assertIn('case', out.lower())
        self.assertIn('_', out)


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
        self.assertEqual(out.strip(), '')  # the match is case sensitive: wrong case is no hit
        code, out, err = run('values', hit, miss, stdin='Zqxmarker-VALUE-123\n')
        self.assertEqual(code, 1, out + err)
        self.assertEqual(out.strip(), hit)
        self.assert_no_marker(out, err)

    def test_empty_standard_input_refuses(self):
        f = self.write('t.log', 'text\n')
        for stdin in ('', '\n\n'):
            with self.subTest(stdin=stdin):
                code, out, err = run('values', f, stdin=stdin)
                self.assertEqual(code, 2, out + err)


if __name__ == '__main__':
    unittest.main()
