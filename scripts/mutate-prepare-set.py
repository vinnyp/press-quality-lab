#!/usr/bin/env python3
"""Single-rule mutations, run in foreground against caller-owned copies only.

Run: python3 -B scripts/mutate-prepare-set.py --scratch ABSOLUTE_DIRECTORY
Each row must produce a failed assertion, never an import error or test error.
"""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
# One logical fault, one assertion-bearing CLI test per row.
MUTANTS = [
    ('raw_bytes_unit', "units.append(('unread', text, 'raw-bytes:sha256:' + hashlib.sha256(data).hexdigest(), False, False))", 'pass', 'test_raw_file_bytes_are_reviewable_and_public', 'new_text.py'),
    ('decoded_controls', 'if blob == data or not value:', "if blob == data or not value or '\\x01' in value:", 'test_decoded_controls_and_surrogates_are_searched', 'new_text.py'),
    ('decoded_surrogates', "blob = value.encode('utf-8', 'surrogatepass')", 'continue', 'test_unencodable_guess_is_listed', 'new_text.py'),
    ('shrinking_utf16', "next_depth = depth if label.startswith('utf-16') and len(value) < len(blob) else depth + 1", 'next_depth = depth + 1', 'test_shrinking_utf16_guess_does_not_exhaust_depth', 'private_forms.py'),
    ('token_provenance', 'token_seen.clear()', 'pass', 'test_provenance_and_masked_keys', 'private_forms.py', 'test_private_forms.py'),
    ('partial_members', "# A later broken member does not erase the earlier decoded ones.\n            queue.extendleft(reversed(children))", 'pass', 'test_partial_members_remain_searchable', 'private_forms.py'),
    ('public_encoded_path', "self.add(str(path).encode('utf-8'), None)", 'pass', 'test_public_encoded_path_is_public', 'new_text.py'),
    ('invalid_json_paths', 'if reading and json_mode:', 'if False:', 'test_invalid_deep_json_uses_plain_lines', 'private_forms.py'),
    ('binary_name_search', "searches.append((blob.decode('utf-8', 'surrogateescape'),", "searches.append(('',", 'test_raw_file_bytes_are_reviewable_and_public', 'new_text.py'),
    ('worker_order', 'results = pool.map(function, items, chunksize=16)', 'results = pool.map(function, reversed(items), chunksize=16)', 'test_worker_digest_is_order_independent', 'new_text.py'),
    ('cli_worker_digest', 'results = pool.map(function, items, chunksize=16)', 'results = pool.map(function, reversed(items), chunksize=16)', 'test_worker_counts_bind_same_list', 'new_text.py', 'test_prepare_set.py'),
    ('iterable_items', 'items = list(items)', 'pass', 'test_iterable_items_are_not_dropped', 'new_text.py'),
    ('worker_late_exit', 'if any(process.exitcode != 0 for process in processes):', 'if False:', 'test_worker_bad_exit_after_last_result_is_not_evaluated', 'new_text.py'),
    ('worker_death', "raise CouldNotRead('worker failed') from error", 'return', 'test_dead_worker_is_not_evaluated', 'new_text.py'),

    ('credential_prefilter', 'if not variables and not any(pattern.search(text) for pattern in SCAN.BUILTIN_SHAPES):', 'if not any(pattern.search(text) for pattern in SCAN.BUILTIN_SHAPES):', 'test_credential_search'),
    ('json_report_full_unit', "yield chunk.encode('utf-8')", "yield (json.dumps(json.loads(chunk)[:512]) if chunk.startswith('\"') and len(chunk) > 512 else chunk).encode('utf-8')", 'test_report_full_long_unit'),
    ('escape_before_wrap', "line = line.encode('utf-8', errors='backslashreplace').decode('utf-8')", 'pass', 'test_report_full_long_unit'),
    ('magic_bytes', "output.write(b'Publication scanner input\\n')", "output.write(b'')", 'test_credential_and_magic_bytes'),
    ('decoded_coverage', "+ [comparison['decoded']], problems)", "+ [[]], problems)", 'test_decoded_gitleaks'),
    ('control_report', "if not any(Path(hit['File']).name == '0'", "if False and not any(Path(hit['File']).name == '0'", 'test_gitleaks_report_control'),
    ('file_answer_fields', "if line.get('kind') == 'file':", "if line.get('kind') == 'file' and set(answer) != {'digest', 'reason'}:", 'test_file_answer_fields'),
    ('file_digest', "json.dumps(value, sort_keys=True, ensure_ascii=True, separators=(',', ':'))", "json.dumps({k: v for k, v in value.items() if k != 'sha256'}, sort_keys=True, ensure_ascii=True, separators=(',', ':'))", 'test_individual_answers'),
    ('list_read', 'entries = new_text.load_entries(deny_raw)', "entries = ['Qzxunusedmarker']", 'test_invalid_list'),
    ('list_answer', "problems.append('answers: whole list needs approval')", 'pass', 'test_empty_list_needs_answer'),
    ('utf8', "except UnicodeError:\n        reason = 'not UTF-8'", 'except UnicodeError:\n        return None', 'test_layer3_file_bytes'),
    ('manifest_members', "if not isinstance(value, dict) or set(value) != {'set', 'items'}:", 'if not isinstance(value, dict):', 'test_manifest_duplicates_and_totals'),
    ('duplicate_json', 'if key in result:', 'if False:', 'test_manifest_duplicates_and_totals'),
    ('conformance_paths', "manifest['set'] == 'conformance' and", 'False and', 'test_conformance_paths'),
    ('commit_header_duplicate', "if previous != b'parent' and previous in seen:", 'if False:', 'test_raw_headers'),
    ('parent', 'if parents != [base]:', 'if False:', 'test_only_parent_is_base'),
    ('list_digest', "if answers['list_digest'] != result['digest']:", 'if False:', 'test_answer_changed_byte'),
    ('individual', 'if seen != set(required):', 'if False:', 'test_individual_answers'),
    ('duplicate_answer', 'if digest not in required or digest in seen:', 'if digest not in required:', 'test_duplicate_answers'),
    ('bom', "if text.startswith('\\ufeff'):", 'if False:', 'test_layer3_file_bytes'),
    ('c1_controls', "elif any(unicodedata.category(c) == 'Cc' and c not in '\\n\\r\\t' for c in text):", "elif any((ord(c) < 32 and c not in '\\n\\r\\t') or ord(c) == 127 for c in text):", 'test_layer3_file_bytes'),
    ('controls', "elif any(unicodedata.category(c) == 'Cc' and c not in '\\n\\r\\t' for c in text):", 'elif False:', 'test_layer3_file_bytes'),
    ('mode', "if mode != '100644':", 'if False:', 'test_modes_and_scope'),
    ('scope', 'if not permitted:', 'if False:', 'test_modes_and_scope'),
    ('case_collision', 'if name in result or folded in folded_names:', 'if name in result:', 'test_case_collisions'),
    ('strict_objects', "if run(['git', '-C', str(repo), 'fsck', '--strict', '--no-reflogs']).returncode:", 'if False:', 'test_duplicate_tree'),
    ('counts', 'if counts != expected:', 'if False:', 'test_counts_and_rules'),
    ('claims', 'if any(name != path and name not in claims for name in changed):', 'if False:', 'test_claims'),
    ('rule_coverage', "dropped - published - surviving", "set()", 'test_counts_and_rules'),
    ('base_scanner', "scan_raw = blob(repo, base, 'scan.sh')", "scan_raw = blob(repo, commit, 'scan.sh')", 'test_base_scan_binding'),
    ('deleted_digest', "'deleted', sha(b'')", "'deleted', sha(b'changed')", 'test_deleted_digest'),
    ('raw_commit', "inspect(raw, 'raw commit', identity=True)", "inspect(msg, 'raw commit', identity=True)", 'test_commit_crossing'),
    ('history', 'if len(commits) != 1:', 'if False:', 'test_history'),
    ('public_base', "if run(['git', '-C', str(repo), 'merge-base', '--is-ancestor', base, main]).returncode:", 'if False:', 'test_private_base'),
    ('helper_bindings', 'helpers=helper_digests()', 'helpers={}', 'test_approval_and_private_report'),
    ('signature_binding', 'allow_signature=args.allow_signature, raw_commit_sha256=', 'raw_commit_sha256=', 'test_approval_and_private_report'),
    ('before_binding', 'if status or actual != approved:', 'if False:', 'test_pr_and_metadata_bound'),
    ('name_self_test', 'new_text.self_test(entries)', 'pass', 'test_self_tests'),
    ('case_rules', "rules = evidence.get('rules') if isinstance(evidence, dict) else None", "rules = ['X1']", 'test_unreadable_case_rules'),
    ('self_check', 'def check(args):\n    require_self_test()', 'def check(args):\n    pass', 'test_self_tests'),
    ('self_push', 'def before_push(args):\n    require_self_test()', 'def before_push(args):\n    pass', 'test_self_tests'),
    ('decoded_email', "if any(unapproved_email(raw) for raw in ordinary_decoded):", 'if False:', 'test_encoded_identity_not_exempt'),
    ('credential', "if credentials:\n                problems.extend", "if False:\n                problems.extend", 'test_credential_search'),
    ('remote_config', "'refs/heads/' + args.branch], cwd=report)", "'refs/heads/' + args.branch])", 'test_isolated_push'),
    ('remote_branch', "if args.branch == 'main' or existing.returncode or existing.stdout.strip():", "if args.branch == 'main' or existing.returncode:", 'test_existing_branch'),
    ('hup', '(signal.SIGINT, signal.SIGTERM, signal.SIGHUP)', '(signal.SIGINT, signal.SIGTERM)', 'test_signals_cleanup'),
    ('leftovers', 'if folders:', 'if False:', 'test_leftovers'),
    ('push_hooks', "'core.hooksPath=' + os.devnull", "'core.hooksPath=' + str(Path(args.repo) / '.git/hooks')", 'test_isolated_push'),
    ('raw_commit_fetch', "git(repo, 'fetch', '--no-tags', '--', str(source), source_commit)", "git(repo, 'fetch', '--no-tags', '--', str(source), args.commit)", 'test_isolated_push'),
    ('push_source', "git_program, '-C', str(repo), '-c',", "git_program, '-C', str(Path(args.repo)), '-c',", 'test_isolated_push'),
    ('pr_copy', "write_private(copy, pr)", "write_private(copy, b'Changed request')", 'test_isolated_push'),
    ('short_entries', "< 5]", "< 0]", 'test_short_entries'),
    ('binary_credential', "if credentials:\n                problems.extend", "if False:\n                problems.extend", 'test_binary_credential'),
    ('unicode_view', "yield line['kind'] + ': ' + line['text']", 'pass', 'test_report_unicode_view'),
    ('report_limit', "('\\n'.join(wrapped) + '\\n').encode('utf-8')", "('\\n'.join(wrapped) + '\\n')[:512].encode('utf-8')", 'test_report_full_long_unit'),
    ('measurement_paths', "items.append(dict(id=len(items) + 1, path=name, kind='path', data=name.encode(), whole=True))", 'pass', 'test_measurement_includes_paths', 'rehearse-prepare-set.py'),
    ('rehearsal_public_marker', "['Vezqu' + 'loria Tras' + 'pelwick']", "['Zqxvoria Plenwick']", 'test_rehearsal', 'rehearse-prepare-set.py'),
    ('rehearsal_initial_status', "if result.returncode != 1:\n        raise RuntimeError('initial check did not evaluate; inspect its time log')", 'pass', 'test_rehearsal_initial_not_evaluated', 'rehearse-prepare-set.py'),
    ('rehearsal_body', "response['body'] =", "response['unused_body'] =", 'test_rehearsal', 'rehearse-prepare-set.py'),
    ('rehearsal_silence', "print(kind + ': answers by kind ' + json.dumps(dict(answer_counts), sort_keys=True), flush=True)", 'pass', 'test_rehearsal', 'rehearse-prepare-set.py'),
    ('private_files', 'os.chmod(path, 0o600)', 'os.chmod(path, 0o644)', 'test_approval_and_private_report'),
]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--scratch', type=Path, required=True)
    parser.add_argument('--only', choices=[r[0] for r in MUTANTS])
    args = parser.parse_args()
    if not args.scratch.is_absolute() or not args.scratch.is_dir():
        parser.error('scratch must be an absolute existing directory')
    def one(row):
        name, old, new, test, *targets = row
        helper = targets[0] if targets else 'prepare-set.py'
        folder = args.scratch / name
        folder.mkdir()
        for source in ('prepare-set.py', 'private_forms.py', 'private-text-scan.py', 'new_text.py', 'rehearse-prepare-set.py'):
            path = ROOT / 'scripts' / source
            if path.exists():
                shutil.copyfile(path, folder / source)
        path = folder / helper
        text = path.read_text()
        if text.count(old) != 1:
            raise RuntimeError('mutation anchor is not unique: ' + name)
        path.write_text(text.replace(old, new))
        env = dict(os.environ, PQL_PREPARE_SCRIPT=str(folder / 'prepare-set.py'),
                   PQL_REHEARSE_SCRIPT=str(folder / 'rehearse-prepare-set.py'), TMPDIR=str(folder))
        suite, case = ('test_new_text.py', 'NewText') if helper in ('new_text.py', 'private_forms.py') else ('test_prepare_set.py', 'Prepare')
        if len(targets) > 1:
            suite = targets[1]
            case = {'test_private_forms.py': 'PrivateForms', 'test_prepare_set.py': 'Prepare',
                    'test_new_text.py': 'NewText'}[suite]
        test_source = folder / suite
        shutil.copyfile(ROOT / 'scripts' / suite, test_source)
        # The CLI suite resolves repository fixtures beside its original file.
        runner = ROOT / 'scripts' / suite if suite == 'test_prepare_set.py' else test_source
        result = subprocess.run([sys.executable, '-B', str(runner), case + '.' + test],
                                capture_output=True, env=env, timeout=60)
        (folder / 'test.log').write_bytes(result.stdout + result.stderr)
        if result.returncode != 1 or b'FAIL:' not in result.stderr or b'ERROR:' in result.stderr:
            raise RuntimeError('mutant not caught by its assertion: ' + name)
        return name + ': caught by ' + test
    rows = [r for r in MUTANTS if not args.only or r[0] == args.only]
    with ThreadPoolExecutor(max_workers=4) as pool:
        for outcome in pool.map(one, rows):
            print(outcome, flush=True)


if __name__ == '__main__':
    main()
