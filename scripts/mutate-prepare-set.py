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
    ('opaque_zlib_guess', '# Bounded streaming decompression; never allocate the unbounded output.', '# Bounded streaming decompression; never allocate the unbounded output.\n            if opaque_guess:\n                continue', 'test_short_zlib_words', 'private_forms.py'),
    ('zlib_word_annotation', 'elif forms.signature(blob) or forms.zlib_header(blob):', 'elif forms.signature(blob):', 'test_short_zlib_words', 'new_text.py'),
    ('declared_zlib_header', ' and not zlib_header(raw)', '', 'test_short_zlib_words', 'private_forms.py'),
    ('original_short_words', "if readings and len(word) > 32 and '%' not in word:", "if readings:", 'test_original_words_property', 'new_text.py'),
    ('original_percent_words', "if readings and len(word) > 32 and '%' not in word:", 'if readings and len(word) > 32:', 'test_original_and_long_sentence', 'new_text.py'),
    ('short_reading_annotation', "row['readings'] = list(_word_decoded(text))", "row['readings'] = []", 'test_original_and_long_sentence', 'new_text.py'),
    ('umlaut_short_entry', 'if long_entry or standalone:', 'if len(pattern) >= 5 or standalone:', 'test_name_spelling_mappings', 'new_text.py'),
    ('long_sentence_placeholder', "'<encoded, %d characters>' % len(match[0])", "' / '.join(replacements[match[0]]) if match[0] in replacements else match[0]", 'test_original_and_long_sentence', 'new_text.py'),
    ('sentence_word_boundaries', "value = pattern.sub(lambda match: '<encoded, %d characters>' % len(match[0])\n                                if match[0] in replacements else match[0], value)", "for word in replacements:\n                value = value.replace(word, '<encoded, %d characters>' % len(word))", 'test_original_and_long_sentence', 'new_text.py'),
    ('body_pointer_collision', "if (value, origin) in declared_values:", "if (value, origin) in declared_values or any(f['text'] == value and f['pointer'] in {r['pointer'] for r in result['refusals']} for f in result['decoded'] if f['chain'].endswith('JSON')):", 'test_revision7_body_scope', 'new_text.py', 'test_prepare_set.py'),
    ('body_whole_chain', "next_chain = chain + ((ptr + '@' + source_identity, label) if reading else (label,))", 'next_chain = chain + (label,)', 'test_body_identity_includes_value_and_chain', 'private_forms.py'),
    ('body_literal_identity', "if body['encoding'] not in _JSON_BODY_SOURCES}\n    declared_parents =", '}\n    declared_parents =', 'test_body_identity_includes_value_and_chain', 'new_text.py'),
    ('body_compression_source', ", 'gzip', 'zlib', 'bzip2', 'xz'", '', 'test_body_identity_includes_value_and_chain', 'new_text.py'),
    ('public_listed_units', "for kind, text, origin, escaped, hidden in units:\n            if hidden:", "for kind, text, origin, escaped, hidden in units:\n            if False:", 'test_public_hidden_readings_are_not_vocabulary', 'new_text.py'),
    ('public_hidden_origin', 'return (kind, text) in self.units or source_digest in self.name_sources', 'return (kind, text) in self.units or bool(self.name_sources)', 'test_public_hidden_readings_are_not_vocabulary', 'new_text.py'),
    ('listed_crossing_stays_public', "if crossing and not origin.startswith('hidden:')", 'if False', 'test_crossings_M7_and_keys', 'new_text.py'),
    ('case_path_six_digits', "text = re.sub(r'(?<=cases/case-)[0-9]{1,6}(?=/)', '#', text)", "text = re.sub(r'(?<=cases/case-)[0-9]+(?=/)', '#', text)", 'test_case_path_bounds_and_range', 'new_text.py'),
    ('case_path_range', "return kind, text, tuple(map(int, numbers))", 'return kind, text, None', 'test_case_path_bounds_and_range', 'new_text.py'),
    ('report_findings_first', "yield 'Findings:'\n    for finding in result['findings']:\n        yield finding", 'pass', 'test_revision7_report'),
    ('stdout_finding_kinds', "print('findings: ' + json.dumps(result['findings'], ensure_ascii=True))", 'pass', 'test_revision7_report'),
    ('report_public_hits', "public_hits=result['public_hits'], ", '', 'test_revision7_report'),
    ('report_terminal_controls', "if unicodedata.category(c) in ('Cc', 'Cf', 'Cs')", "if unicodedata.category(c) == 'Cs'", 'test_revision7_report'),
    ('report_reading_annotation', "' may also read as ' + ' / '.join(line['readings'])", "''", 'test_revision7_report_readings'),
    ('measured_reading_count', "metrics['may_also_read_as'] = sum(bool(line.get('readings')) for line in result['lines'])", "metrics['may_also_read_as'] = 0", 'test_measurement_includes_paths', 'rehearse-prepare-set.py'),
    ('digest_printable_utf16', 'return forms.text_reading(bytes.fromhex(text)) is None', "return not any(all(c.isprintable() for c in bytes.fromhex(text).decode(codec)) for codec in ('utf-16-le', 'utf-16-be'))", 'test_non_ascii_utf16_digests', 'new_text.py'),
    ('digest_readable_utf8', 'return forms.text_reading(bytes.fromhex(text)) is None', "return forms.text_reading(bytes.fromhex(text)) is None or bytes.fromhex(text).isascii()", 'test_english_hex_readings', 'new_text.py'),
    ('digest_readable_utf16_le', "else ('utf-16-le', 'utf-16-be')", "else ('utf-16-be',)", 'test_english_hex_readings', 'private_forms.py'),
    ('digest_readable_utf16_be', "else ('utf-16-le', 'utf-16-be')", "else ('utf-16-le',)", 'test_english_hex_readings', 'private_forms.py'),
    ('digest_half_ascii', 'return forms.text_reading(bytes.fromhex(text)) is None', 'return True', 'test_utf16_ascii_threshold', 'new_text.py'),
    ('utf16_ascii_majority', 'sum(c.isascii() for c in text) * 2 >= len(text)', 'sum(c.isascii() for c in text) * 2 > len(text)', 'test_utf16_ascii_threshold', 'private_forms.py'),
    ('utf16_ascii_minority', 'sum(c.isascii() for c in text) * 2 >= len(text)', 'sum(c.isascii() for c in text) * 2 >= len(text) - 2', 'test_utf16_ascii_threshold', 'private_forms.py'),
    ('digest_hidden_non_latin', "for form in result['decoded']:", "for form in [f for f in result['decoded'] if f.get('listed')]:", 'test_digest_hidden_non_latin_name', 'new_text.py'),
    ('encoded_name_context', 'if hits and folded != text:', "if hits and folded != text and kind != 'encoded':", 'test_folded_hits_have_readable_context', 'new_text.py'),
    ('folded_name_context', 'if hits and folded != text:', 'if False:', 'test_folded_hits_have_readable_context', 'new_text.py'),
    ('long_numbered_word', " and _fold('word', value, escaped, path)[0] != 'numbered'", '', 'test_numbered_names_design_3', 'new_text.py'),
    ('digest_prefix_is_word', "if kind == 'word' and text == runs[0][0]:", "if kind == 'word' and (text == runs[0][0] or re.fullmatch(r'sha256[:-][0-9a-f]{64}', text)):", 'test_digest_prefix_is_a_longer_word', 'new_text.py'),
    ('path_fold_scope', '        if path_unit:', '        if path:', 'test_case_numbers_only_fold_in_paths', 'new_text.py'),
    ('measurement_file_answers', "answers=1 + result['counts']['needs_answer'] + len(exceptions)", "answers=1 + result['counts']['needs_answer']", 'test_measurement_includes_paths', 'rehearse-prepare-set.py'),
    ('declared_body_once', "if (value, origin) in declared_values:", 'if False:', 'test_declared_binary_has_one_listing', 'new_text.py'),
    ('base_scanner_deadline', 'cwd=repo, env=env, timeout=SCANNER_SECONDS) if not forbidden_mode', 'cwd=repo, env=env) if not forbidden_mode', 'test_base_scanner_has_own_deadline'),
    ('decoded_scanner_deadline', "str(folder)], timeout=SCANNER_SECONDS)", "str(folder)])", 'test_decoded_scanner_has_own_deadline'),
    ('bounded_scanner', 'process.communicate(timeout=timeout)', 'process.communicate()', 'test_scanner_deadline_still_refuses'),
    ('invalid_utf16_is_hidden', 'chosen is not None and text_reading(value) == chosen', 'text_reading(value) == chosen', 'test_digest_binary_readings_do_not_add_unread_lines', 'private_forms.py'),
    ('short_complete_utf16', "if reading and chosen and len(blob) < 32 and not blob.startswith((b'\\xff\\xfe', b'\\xfe\\xff')) and chosen != blob.decode('utf-8', 'surrogateescape'):", 'if False:', 'test_short_complete_utf16_reading', 'private_forms.py'),
    ('summary_view', "if key not in ('text', 'escaped', 'members', 'origins')", "if key not in ('text', 'escaped')", 'test_revision6_summary_view'),
    ('folded_members', "if kind in ('numbered', 'digests', 'encoded') or folded != text:", "if kind in ('numbered', 'digests', 'encoded'):", 'test_embedded_digest_answer_changes', 'new_text.py'),
    ('utf16_readability', 'if text and all(c.isprintable() for c in text) and sum(c.isascii() for c in text) * 2 >= len(text):', 'if False:', 'test_readable_encoded_words', 'private_forms.py'),
    ('visible_after_guess', 'if (value, display) in child_seen or', 'if any(old == value for old, _ in child_seen) or', 'test_visible_decoding_after_hidden_guess', 'private_forms.py'),
    ('visible_reader_upgrade', 'if (value, origin) in seen and (not seen[value, origin] or hidden):', 'if (value, origin) in seen:', 'test_visible_decoding_after_hidden_guess', 'new_text.py'),
    ('encoded_json_units', 'for value in readings for k, t, _, e, _ in _decoded_units(value, origin)', 'for value in readings for k, t, _, e, _ in _plain_units(value, origin)', 'test_encoded_public_json_count', 'new_text.py'),
    ('cli_readable_encoding', "if kind == 'word' and value in replacements:", 'if False:', 'test_revision6_readable_list', 'new_text.py', 'test_prepare_set.py'),
    ('cli_hidden_utf16', "for form in result['decoded']:", "for form in [f for f in result['decoded'] if f.get('listed')]:", 'test_revision6_hidden_utf16_name', 'new_text.py', 'test_prepare_set.py'),
    ('hidden_utf16_names', "for form in result['decoded']:", "for form in [f for f in result['decoded'] if f.get('listed')]:", 'test_utf16_hidden_name', 'new_text.py'),
    ('single_reading', "hidden=not form.get('listed', True)", 'hidden=False', 'test_utf16_hidden_name', 'new_text.py'),
    ('encoded_replaced', "if kind == 'word' and value in replacements:", 'if False:', 'test_readable_encoded_words', 'new_text.py'),
    ('readable_hex', "return forms.text_reading(bytes.fromhex(text)) is None", "return True", 'test_readable_hex_is_not_digest', 'new_text.py'),
    ('digest_anywhere', "return [m for m in re.finditer(r'(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])', text)", 'return [m for m in re.finditer(r"(?!)", text)', 'test_digest_runs_and_lengths', 'new_text.py'),
    ('digest_length', "r'(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])'", "r'[0-9a-f]{64}'", 'test_digest_runs_and_lengths', 'new_text.py'),
    ('case_paths', "text = re.sub(r'(?<=cases/case-)[0-9]{1,6}(?=/)', '#', text)", 'pass', 'test_case_paths_are_readable_and_folded', 'new_text.py'),
    ('path_never_unread', "path_unit = whole and path is not None and text == str(path)", 'path_unit = False', 'test_case_paths_are_readable_and_folded', 'new_text.py'),
    ('random_one_line', "child(value, 'base64', source_line=token_line, guess=True, display=offset == 0 and segment == token and len(token) > 32)", "child(value, 'base64', source_line=token_line, guess=True, display=True)", 'test_random_base64_one_unread_line', 'private_forms.py'),
    ('empty_encoded_count', "record('encoded', text, origin, item, hits)", 'pass', 'test_encoded_nothing_new_count', 'new_text.py'),
    ('raw_bytes_unit', "units.append(('unread', text, 'raw-bytes:sha256:' + hashlib.sha256(data).hexdigest(), False, False))", 'pass', 'test_raw_file_bytes_are_reviewable_and_public', 'new_text.py'),
    ('decoded_controls', 'if blob == data or not value:', "if blob == data or not value or '\\x01' in value:", 'test_decoded_controls_and_surrogates_are_searched', 'new_text.py'),
    ('decoded_surrogates', "blob = value.encode('utf-8', 'surrogatepass')", "blob = b''", 'test_unencodable_guess_is_listed', 'new_text.py'),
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
    ('escape_before_wrap', "line = ''.join(json.dumps(c, ensure_ascii=True)[1:-1] if unicodedata.category(c) in ('Cc', 'Cf', 'Cs') else c for c in line)", 'pass', 'test_report_full_long_unit'),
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
    ('short_entries', "short_entries = comparison['counts']['short_entries']", 'short_entries = []', 'test_short_entries'),
    ('canonical_entry_count', "short_entries = comparison['counts']['short_entries']", "short_entries = [n for n, entry in enumerate(entries, 1) if sum(c.isalnum() for c in unicodedata.normalize('NFKD', unicodedata.normalize('NFKD', entry).casefold())) < 5]", 'test_short_entries'),
    ('binary_credential', "if credentials:\n                problems.extend", "if False:\n                problems.extend", 'test_binary_credential'),
    ('unicode_view', "yield line['kind'] + ': ' + line['text'] + (' may also read as ' + ' / '.join(line['readings']) if line.get('readings') else '')", 'pass', 'test_report_unicode_view'),
    ('report_limit', "('\\n'.join(wrapped) + '\\n').encode('utf-8')", "('\\n'.join(wrapped) + '\\n')[:512].encode('utf-8')", 'test_report_full_long_unit'),
    ('measurement_paths', "items.append(dict(id=len(items) + 1, path=name, kind='path', data=name.encode(), whole=True))", 'pass', 'test_measurement_includes_paths', 'rehearse-prepare-set.py'),
    ('rehearsal_public_marker', "['Vezqu' + 'loria Tras' + 'pelwick']", "['Zqxvoria Plenwick']", 'test_rehearsal', 'rehearse-prepare-set.py'),
    ('rehearsal_initial_status', "if result.returncode != 1:\n        raise RuntimeError('initial check did not evaluate; inspect its time log')", 'pass', 'test_rehearsal_initial_not_evaluated', 'rehearse-prepare-set.py'),
    ('rehearsal_body', "response['body'] =", "response['unused_body'] =", 'test_rehearsal', 'rehearse-prepare-set.py'),
    ('rehearsal_silence', "print(kind + ': answers by kind ' + json.dumps(dict(answer_counts), sort_keys=True), flush=True)", 'pass', 'test_rehearsal', 'rehearse-prepare-set.py'),
    ('private_files', 'os.chmod(path, 0o600)', 'os.chmod(path, 0o644)', 'test_approval_and_private_report'),
]

# Exercise every nondecomposing spelling independently; a successful umlaut
# self-test must not cover for a missing ordinary-letter mapping (or vice versa).
for letter, spelling in (('ø', 'o'), ('ł', 'l'), ('đ', 'd'), ('ħ', 'h'),
                         ('æ', 'ae'), ('œ', 'oe'), ('þ', 'th'), ('ð', 'd')):
    MUTANTS.append(('name_mapping_' + spelling + '_' + str(ord(letter)),
                    repr(letter) + ': ' + repr(spelling), repr(letter) + ': ' + repr(letter),
                    'test_name_spelling_mappings', 'new_text.py'))
_UMLAUT_LINE = "expanded = unicodedata.normalize('NFC', entry.casefold()).translate(str.maketrans({'ä': 'ae', 'ö': 'oe', 'ü': 'ue'}))"
for letter, spelling in (('ä', 'ae'), ('ö', 'oe'), ('ü', 'ue')):
    MUTANTS.append(('name_umlaut_' + spelling, _UMLAUT_LINE,
                    _UMLAUT_LINE.replace(repr(spelling), repr(spelling[0])),
                    'test_name_spelling_mappings', 'new_text.py'))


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
