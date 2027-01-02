#!/usr/bin/env python3
"""Opt-in single-guard controls. Copies helpers into caller-owned scratch only.

Run: python3 -B scripts/mutate-prepare-set.py --scratch ABSOLUTE_DIRECTORY
Does not run in check.sh. Each mutated helper is tested by its own focused test;
all mutants must fail an assertion, rather than fail to import or build.
"""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
# name, helper, exact replacement, test. One logical fault per row.
MUTANTS = [
    ('home_line', 'prepare-set.py', "line=form['line'] + text.count('\\n', 0, match.start()), label='home path'", "line=form['line'], label='home path'", 'test_decoded_locations'),
    ('email_line', 'prepare-set.py', "line=form['line'] + text.count('\\n', 0, match.start()), label='email'", "line=form['line'], label='email'", 'test_decoded_locations'),
    ('credential_line', 'prepare-set.py', "line=form['line'] + text.count('\\n', 0, offset), label='credential'", "line=form['line'], label='credential'", 'test_decoded_locations'),
    ('credential_provenance', 'prepare-set.py', "if not offsets:\n                raise Refused('credential provenance unavailable')", 'if False:\n                pass', 'test_credential_provenance_required'),
    ('interrupt_passthrough', 'prepare-set.py', 'raise Interrupted()', "raise Refused('interrupted')", 'test_signals_during_scan'),
    ('declared_promotion', 'private_forms.py', 'guessed = guessed and blob not in declared_blobs', 'guessed = guessed', 'forms:test_declared_control_doubt'),
    ('ascii_casefold', 'private_forms.py', 'if text.isascii():\n        return text.casefold()', 'if text.isascii():\n        return text', 'forms:test_ascii_normalization'),
    ('binary_doubt', 'private_forms.py', "or (not guessed and any(ord(c) < 32 and c not in '\\t\\n\\r' for c in text))", "or False", 'test_doubtful_requires_answers'),
    ('declared_seam', 'prepare-set.py', 'path=path, declared=declared, max_bytes=LIMIT', 'path=path, declared=False, max_bytes=LIMIT', 'test_declared_item_seam'),
    ('deep_case', 'prepare-set.py', 'except (ValueError, Refused, RecursionError):', 'except (ValueError, Refused):', 'test_deep_public_case'),
    ('check_self_test', 'prepare-set.py', 'def check(args):\n    require_self_test()', 'def check(args):\n    pass', 'test_search_control'),
    ('push_self_test', 'prepare-set.py', 'def before_push(args):\n    require_self_test()', 'def before_push(args):\n    pass', 'test_search_control'),
    ('assignment_address', 'private_forms.py', "r'[A-Za-z0-9+_/-]{4,}={0,2}'", "r'(?<![=A-Za-z0-9+_/-])[A-Za-z0-9+_/-]{4,}={0,2}(?![A-Za-z0-9+_/-])'", 'test_cli_address'),
    ('assignment_cookie', 'private_forms.py', "r'[A-Za-z0-9+_/-]{4,}={0,2}'", "r'(?<![=A-Za-z0-9+_/-])[A-Za-z0-9+_/-]{4,}={0,2}(?![A-Za-z0-9+_/-])'", 'test_cli_cookie'),
    ('wrapped', 'private_forms.py', "if '\\n' in text and re.fullmatch", "if False and re.fullmatch", 'test_cli_wrapped'),
    ('plus', 'private_forms.py', "blob.replace(b'+', b' ')", 'blob', 'test_cli_plus'),
    ('fields', 'private_forms.py', "if leaves:\n                search(", "if False:\n                search(", 'test_cli_fields'),
    ('accent', 'private_forms.py', "unicodedata.normalize('NFKC', text).casefold()", 'text.casefold()', 'test_cli_accent'),
    ('gzip', 'private_forms.py', "child(value, 'gzip')", 'pass', 'test_cli_token_gzip'),
    ('pr_text', 'prepare-set.py', "(pr_raw, 'pull request text')", "(b'clean', 'pull request text')", 'test_cli_token_pr'),
    ('message', 'prepare-set.py', "inspect(msg, 'commit message', rev)", "inspect(b'clean', 'commit message', rev)", 'test_cli_token_message'),
    ('file_name', 'prepare-set.py', "hit = inspect(raw_path, 'path', rev, path)", "hit = inspect(b'clean', 'path', rev)", 'test_cli_token_path'),
    ('branch', 'prepare-set.py', "(args.branch.encode(), 'branch')", "(b'clean', 'branch')", 'test_cli_branch'),
    ('private_base', 'prepare-set.py', "if run(['git', '-C', str(repo), 'merge-base', '--is-ancestor', base, main]).returncode:", 'if False:', 'test_cli_below_base'),
    ('unclaimed', 'prepare-set.py', "if any(name != path and name not in claims for name in changed):", 'if False:', 'test_cli_extra'),
    ('group_count', 'prepare-set.py', 'if len(selected) != count or any(', 'if not selected or any(', 'test_grouped_dispositions'),
    ('unanswered', 'prepare-set.py', "if doubtful['answer_key'] not in matched:", 'if False:', 'test_doubtful_requires_answers'),
    ('omit_hit_text', 'prepare-set.py', "'omitted: search hit' if hits else", "'omitted: search hit' if False else", 'test_locations_warnings_and_omission'),
    ('short_warnings', 'prepare-set.py', 'if len(private_forms.normalize(e)) < 4]', 'if False]', 'test_locations_warnings_and_omission'),
    ('provenance', 'prepare-set.py', "locations = [dict(hit, label=", "locations = [dict(hit, pointer='', label=", 'test_locations_warnings_and_omission'),
    ('source_declaration', 'private_forms.py', 'except (AssertionError, NotImplementedError):\n        return html.unescape(text)', 'except (AssertionError, NotImplementedError):\n        raise', 'forms:test_source_declarations'),
    ('declared_input', 'private_forms.py', 'if declared and not printable(data)', 'if False and not printable(data)', 'forms:test_declared_input'),
]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scratch', type=Path, required=True)
    args = parser.parse_args()
    if not args.scratch.is_absolute() or not args.scratch.is_dir():
        parser.error('scratch must be an absolute existing directory')
    for name, helper, old, new, test in MUTANTS:
        folder = args.scratch / name
        folder.mkdir()
        for source in ('prepare-set.py', 'private_forms.py', 'private-text-scan.py'):
            shutil.copyfile(ROOT / 'scripts' / source, folder / source)
        path = folder / helper
        text = path.read_text()
        if text.count(old) != 1:
            raise RuntimeError('mutation anchor is not unique: ' + name)
        path.write_text(text.replace(old, new))
        env = dict(os.environ, PQL_PREPARE_SCRIPT=str(folder / 'prepare-set.py'), TMPDIR=str(folder))
        if test.startswith('forms:'):
            shutil.copyfile(ROOT / 'scripts/test_private_forms.py', folder / 'test_private_forms.py')
            command = [sys.executable, '-B', str(folder / 'test_private_forms.py'), 'PrivateForms.' + test.split(':')[1]]
        else:
            command = [sys.executable, '-B', str(ROOT / 'scripts/test_prepare_set.py'), 'Prepare.' + test]
        result = subprocess.run(command, capture_output=True, env=env, timeout=60)
        (folder / 'test.log').write_bytes(result.stdout + result.stderr)
        if result.returncode != 1 or b'FAIL:' not in result.stderr or b'ERROR:' in result.stderr:
            raise RuntimeError('mutant was not caught by its assertion: ' + name)
        print(name + ': caught by ' + test, flush=True)


if __name__ == '__main__':
    main()
