# Outcome checker migration

This ledger maps the removed sandbox outcome derivation to the independent
current oracle, `expected_outcomes.py`. Test names without a filename are in
`test_expected_outcomes.py`. Recorded streams and semantic calls are inputs;
no collector output is used to calculate the expected outcome.

## Rules derived by the old checker

| Old derivation | Current rule | Current witness |
|---|---|---|
| `invocation_result`, `signal_result` | QO2, QO4, QO5: start failure, budget end, crash, exit | `test_end_order_and_exit_codes` |
| `discovery`, `is_heading` | QD2–QD5: walk order, names, missing/extra, request-count/depth bounds | `test_help_aliases_hidden_and_cut`, `test_discovery_missing_extra_count_and_unstated`, `test_discovery_bounds_signal_and_missing_section` |
| `command_for`, `has_placeholder`, `derive_all` | QS5, QS7, QD4, QA7, §2 order, final override | `test_locality_priority_and_placeholders`, `test_qs7_longest_prefix_and_refusal_exemption`, `test_runbook_remote_missing_and_earlier_failure`, `test_extra_commands_and_conditional_override` |
| `computation`, `parsed`, `equal`, `pointer`, `strict_json` | QA4, QA6: computations, preconditions, strict JSON, numeric equality | `test_computations_preconditions_and_captures`, `test_qa6_limit_precondition_exit_codes_and_qe8`, `test_strict_json`, `test_predicates_and_altered_recordings` |
| `flag_probe`, `probe_keys`, `crash_report` | QP15–QP19: controls, named flag, long input, crash signatures, cuts | `test_bad_input_controls_cuts_and_flag_named`, `test_bad_input_each_ordinary_and_long_cut`, `test_crash_reports_and_near_misses` |
| `count_rows`, `rows_result` | QP22–QP23: JSON/NDJSON rows, zero, cut, unreadable, red precedence | `test_rows_formats_reasons_and_red_precedence`, `test_rows_reason_removes_target_size_even_on_failure`, `test_rows_zero_scalar_and_strict_json_boundaries` |
| `counted_changes`, `is_data_change`, `store_changed`, `seed_has_data` | QP7–QP9: store changes, content, bookkeeping, side files | `test_store_exclusions_and_special_files`, `test_probe_store_end_precedes_empty_target_and_seed`, `test_refusal_side_files_empty_seed_and_controls` |
| `refusal_probe` | QP20–QP21: first-match rows, refusal, preview, confirmation/removal signs | `test_refusal_every_healthy_row`, `test_refusal_preview_and_signs`, `test_refusal_side_files_empty_seed_and_controls` |
| planted-secret branch | QP10–QP13, QO7: leak first, signs, bounds, start/end | `test_planted_secret_all_qo7_steps` |
| `derive` | QP3–QP6 and QA6: bare, bytes, exits, authored predicates | `test_shared_call_probe_mutations_and_missing_recording`, `test_predicates_and_altered_recordings`, `test_qa6_limit_precondition_exit_codes_and_qe8` |
| cause and target-size comparisons | QE8, QE24, QP6, QP23 | `test_qe24_table_and_row_reasons`, `test_cli_every_probe_authored_and_targets`, `test_rows_reason_removes_target_size_even_on_failure` |
| sandbox gate, marker, kill attribution, read-trap branches | retired confinement rules | `collection-contract.md` QE13 and QT8; `isolation.md` §5; `collection-rules.md` QO2–QO5, QP11, QP21.12. Healthy recordings have no host-fault knobs. |
| `twin_problems` | QT6 and corpus §12 | `test_check_case_twins.py` retains every twin control, including CLI failure on a changed twin |

## Every old offline probe control

| Removed test | Rule | Current witness or disposition |
|---|---|---|
| `test_refusal_held_is_derived` | QP20/QP21 | test_refusal_every_healthy_row |
| `test_refusal_outcome_is_checked` | QP21.10 | test_refusal_every_healthy_row |
| `test_refusal_cause_is_checked` | QP21/QE24 | test_refusal_every_healthy_row; test_qe24_table_and_row_reasons |
| `test_home_inspection_not_finished` | QT8; QP21.2 | Host fault belongs to engine tests; no QT5 host switch |
| `test_change_outside_the_data_file_decides_before_row_five` | QP21.3 before .5 | test_refusal_every_healthy_row (row 3); row 5 is QT8 host fault |
| `test_data_file_changes_include_created_side_files` | QP7/QP8/QP21 | test_store_exclusions_and_special_files; test_refusal_side_files_empty_seed_and_controls |
| `test_null_read_back_codes_mean_zero` | QP20 | test_refusal_null_read_back_exit_codes |
| `test_ordinary_cut_decides_unknown_before_named_flag` | QP16/QP17 | test_bad_input_each_ordinary_and_long_cut |
| `test_refusal_cut_stderr_requires_nonzero_exit` | QP21.13 | test_refusal_cut_only_on_nonzero_exit |
| `test_seed_content_excludes_shared_memory` | QP8/QP21; retired kill sign | test_store_exclusions_and_special_files; test_refusal_side_files_empty_seed_and_controls; isolation §5 and collection-rules QP21.12 replace confinement kill with a local sign |
| `test_confirmed_removal_excludes_side_files_without_store` | QP21.12 | test_refusal_side_files_empty_seed_and_controls |
| `test_read_back_placeholders_block_refusal` | QS5/QP20 | test_placeholder_locations_and_live_override |
| `test_offline_placeholder_members` | QS5 | test_placeholder_locations_and_live_override; test_forbidden_placeholder_positions |
| `test_literal_placeholder_keys_are_not_declarations` | QS5 | test_forbidden_placeholder_positions; test_placeholder_locations_and_live_override |
| `test_both_checkers_reject_confirmed_calls_after_confinement_failure` | retired QH6/QO3 | collection-contract QE13 and QT8; isolation §5: no confinement marker or host switch |
| `test_confirmed_comparison_uses_its_own_control` | QT8/QP9/QP21.5 | Host fault belongs to engine tests; no QT5 comparison-control switch |
| `test_listed_members_follow_mode_and_scope` | QE25 | test_collection_ids.py:test_listed_members_follow_mode_and_scope (report structure, not an outcome) |
| `test_anchor_standings_cover_the_written_baseline` | QR5 | test_collection_ids.py:test_anchor_standings_cover_the_written_baseline (baseline structure) |
| `test_kit_anchor_cases_hold_every_entry` | QR5 | test_collection_ids.py:test_kit_anchor_cases_hold_every_entry |
| `test_null_seed_has_no_content` | QP7/QP21.12 | test_refusal_side_files_empty_seed_and_controls; test_probe_store_end_precedes_empty_target_and_seed |
| `test_surrogate_escapes_are_decoded_before_validation` | QA6/judge contract §3 | test_escaped_surrogates_are_validated_after_decoding |
| `test_missing_kept_stream_refuses_derivation` | QT5 | test_invalid_scope_predicate_and_streams_fail_loudly |
| `test_crash_last_carriage_return_is_preserved` | QP19 | test_crash_trailing_carriage_return |
| `test_per_run_confinement_stops_confirmed_calls` | retired QH6/QO3 | collection-contract QE13, QT8 and isolation §5 |
| `test_refusal_target_ignores_offline_setting` | QS7/QE8 | test_qs7_longest_prefix_and_refusal_exemption; test_cli_every_probe_authored_and_targets |
| `test_real_refusal_evidence_tier_is_live` | QE8 | test_cli_every_probe_authored_and_targets |
| `test_refusal_runs_are_listed` | QP20/QT6 | test_check_case_ids.py:test_calls_are_complete; test_cli_every_probe_authored_and_targets |
| `test_ordinary_run_of_a_flag_check_is_listed` | QP15/QT6 | test_check_case_ids.py:test_calls_are_complete; test_cli_every_probe_authored_and_targets |
| `test_rows_are_counted` | QP22/QP23 | test_rows_formats_reasons_and_red_precedence |
| `test_zero_rows_is_checked` | QP23 | test_rows_formats_reasons_and_red_precedence |
| `test_ndjson_counts_a_zero_value` | QP22 | test_rows_zero_scalar_and_strict_json_boundaries |
| `test_json_rows_follow_the_judge_contract` | QP22/QA6 | test_rows_zero_scalar_and_strict_json_boundaries |

## Other old controls

| Control | Rule | Current witness or disposition |
|---|---|---|
| `test_check_behaviour.py:test_required_invocation` | QT5 required call coverage | Moved to `test_check_recordings.py:test_required_invocations`: missing keys and missing forms. Schema and duplicate-key checks remain in `test_current_collection_schemas.py:test_recording_shape` and `test_publication`; `test_check_case_ids.py:test_calls_are_complete` checks case call inventories. The standalone checker and its test are removed. |
| corpus `testOutcomeModes` | only offline outcomes derived; no invented live results | `test_empty_probes_opt_outs_and_offline_evidence`; independent twin and id CLIs |
| corpus `testReadCalibration` | QH26, QP11, retired read-trap | QT8 moves calibration faults to engine tests; `test_planted_secret_all_qo7_steps` covers the healthy recording path |
| corpus `testFixedHelpLimit` | QD5 fixed UTF-8 request limit | Retired byte/encoding prefilter: current `collection-rules.md` QD2 bounds only request count and depth; QO2 represents a request the system cannot start. The count/depth rules remain in `test_discovery_bounds_signal_and_missing_section`. |
| draft unchanged/store/failure-kind/signal | QP9, QO5, QA6 | `test_store_exclusions_and_special_files`, `test_end_order_and_exit_codes`, `test_predicates_and_altered_recordings`; confinement-attributed signal retired by QE13 |
| draft pairing, required/evidence dropped or duplicated | QE8 | `test_check_case_ids.py:test_pairing_and_preimage_set`; corpus `testPromptEvidencePairing` |
| draft target tier/size/artifact/evidence tier | QE8, QP6 | `test_check_case_ids.py:test_targets_and_tiers`; `test_destructive_scope_and_probe_candidates`, `test_rows_reason_removes_target_size_even_on_failure` |
| draft discovery count/order/held | QD2–QD5/QE8 | `test_discovery_missing_extra_count_and_unstated`, `test_discovery_bounds_signal_and_missing_section`, `test_cli_every_probe_authored_and_targets` |
| draft store/crash/read/scan-bound wrong hold | QP9, QO5, QP11, QP13 | `test_store_exclusions_and_special_files`, `test_end_order_and_exit_codes`, `test_planted_secret_all_qo7_steps` |
| draft private-copy/confinement wrong hold | QH8, retired QH6 | QT8 host faults; QE13 retires confinement reason |
| draft stream bytes mismatch | QE8/QT5 | `test_check_case_ids.py:test_observed_streams`; `test_invalid_scope_predicate_and_streams_fail_loudly` |
| draft empty case sets | QT6: nothing evaluated cannot pass | `test_check_case_ids.py:test_empty_cases_fail` |
| draft depth/request bounds | QD5 | `test_discovery_bounds_signal_and_missing_section`; the old fixed byte prefilter is absent from current QD2/QD5 (QO2 records a start failure) |
| draft empty seed | QP7/QP9 | `test_probe_store_end_precedes_empty_target_and_seed`, `test_refusal_side_files_empty_seed_and_controls` |
| draft help crash | QD5/QO7 | `test_discovery_bounds_signal_and_missing_section`, `test_discovery_keeps_walking_and_first_end_wins` |
| draft numeric precondition | QA6 | `test_computations_preconditions_and_captures`, `test_qa6_limit_precondition_exit_codes_and_qe8` |
| gate failed variants, per-run marker, precondition before failed invocation | retired QH6/QO3 | QE13, QT8 and isolation §5; healthy §2 order covered by `test_locality_priority_and_placeholders` and `test_runbook_remote_missing_and_earlier_failure` |

The `KIT.sha256` integrity controls exercise temporary current-kit copies:
`check-draft.py`'s collection and judge sealed controls; `test_collection_gate.py`'s
`test_sealed_integrity` and `test_sealed_kit_function_integrity`.

## Whole-corpus evidence comparison

`check-case-ids.py` derives every offline judge-checked case independently with
`expected_outcomes.py` and compares `outcome`, `reason`, `failure_kind`,
`target_size` and `precondition_observed`, as well as calls, targets, tiers and
recorded stream metadata. It compares both directions of the semantic evidence
row inventory, rejects repetitions, and pairs every `not_run` entry with a
left-out row and its reason. It prints the number of evidence rows compared and
refuses a run that compared none. The current corpus compares 8,179 evidence rows
without disagreements.

| Rule | Planted-defect control in `test_check_case_ids.py` |
|---|---|
| Each of the five evidence fields agrees with the oracle | `test_evidence_fields`, one field changed at a time |
| Every derived evidence row occurs exactly once, with no extra | `test_semantic_row_pairing`, separate missing, extra and repeated rows |
| A local row cannot become a remote omission | `test_local_cannot_be_marked_remote`, evidence removed and required entry marked remote |
| Required omission marks match derived left-out reasons both ways | `test_not_run_reasons`, extra, missing, wrong-reason and repeated marks |
| Nonempty comparison and exact reported count | `test_no_evidence_compared`, `test_compared_count` |

`test_rule_mutations_are_caught` disables each field comparison separately and
breaks each inventory condition and the nonempty floor. Each mutant must fail
its witness. `test_check_recordings.py` separately controls missing and empty
offline folders, a tracked scan with no recordings, and missing required calls
or forms; its mutation controls remove each corresponding guard.
