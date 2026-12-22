# Peer-review gate — phase8-pr1-build (2026-12-21)

**Mode:** build. **Reviewers:** peer-code-reviewer, peer-test-reviewer, peer-security-reviewer, peer-experiment-reviewer (measurement lens), plus one cross-model peer-code-reviewer pass on agy. **persona-version:** cache/1.4.0.

**Design round:** none. The measurement design was settled in the plan, `docs/plans/2026-12-21-1429-feat-first-real-steering-grade-plan.md`, which passed four peer-review rounds in requirements mode (`docs/agent-reviews/2026-12-21-phase8-steering-grade-requirements-peer-reviews.md`). This round adds the measurement lens on the build itself.

**Per-lens runtime:**

- peer-code-reviewer: runtime=claude, in an isolated clone
- peer-test-reviewer: runtime=claude, in an isolated clone
- peer-security-reviewer: runtime=claude, in an isolated clone
- peer-experiment-reviewer: runtime=claude, in an isolated clone; this persona lives outside peer-reviewer-agents, so the Claude pass is its only pass
- peer-code-reviewer (cross-model): runtime=agy, rc 0, body 19,017 bytes, state clean

**Tier rationale.** Tier 1 (code and test) runs on every build. Tier 2: security fires, because `scripts/private-text-scan.py` is the guard that keeps private names and credentials out of this public repository, and the plan asks this lens to recheck the credential search's anchored pattern. The measurement lens fires, because the change adds checks whose verdicts decide whether a paid grade may continue. No privacy trigger: the scripts read only the owner's local store, and every test input is synthetic. The cross-model pass ran once, on public paths only, after a deny-list scan of its brief.

**Range:** `origin/main..HEAD`. The gate reviewed `fcd66e98..a0c3db7c`; the fixes below land in `97fdb9a2`, `16b91a1a`, `5667d533`, `05836517` and the commit after it.

## Round 1 (code review)

Before this gate, a multi-reviewer code review of `fcd66e98..be2fe3c8` (correctness, security, adversarial, project standards, testing, maintainability, learnings) reduced 29 reviewer findings to 14, and a validator confirmed every P0 and P1. Fixed in `28b3a016`, `157adaf8` and `a0c3db7c`:

- Seven checks reported clean on empty or unreadable input: a scan that searched no file, a walk that skipped an unreadable or linked directory, `--check-sets` over a plan with no prompt, `--charged-total` over an empty store and ledger, and the extract's `select`, `extract` and `check` over no trial.
- Two flipped-verdict routes: a trial stored as `harness_stop` or `interrupt` with no errored row, and a trial judged under another prompt's sets.
- A launch stopped by `condition_changed` was rebuilt under the wrong frozen list, so every comparison exited 2.
- Surviving mutants in all three suites; a deny search that missed entries split by line breaks or JSON escapes; a leaks search that missed escaped quotes; a default worst case applied where json-shapes makes the member required (now refused).

## Round 2 (build gate)

### peer-code-reviewer

- **Major:** `select` grouped counted trials by prompt only, so an earlier pool could supply the owner trial, the hash picks and the near-threshold count.
- **Major:** the reader check validated the harness-evidence flag's type and never compared it with the record.
- **Minor:** a moved pool's own sets entry was never rebuilt; a backslash before an entry starting with `n` or `t` hid it from the deny search; `deny --list - -` read an empty standard input as one file searched; failed and stopped launches are dated by file time.
- **Nit:** all-digit strings pass the output filter; the per-tool read limit applies to every forwarded tool.

### peer-security-reviewer

- **Medium:** the leaks search missed `NAME=value` after a JSON `\n`, `\t` or `\r` escape, the shape an environment dump takes inside a JSON log, and a key quoted two JSON levels deep.
- **Low:** the same backslash-folding hole as the code lens; `--var` names typed by hand are not checked against the plan.
- **Info:** extracts and packets written with the default umask; stderr lines copied raw into the extract; the integer-digit guard disabled; 64-hex and decimal strings pass the output filter.

### peer-experiment-reviewer (measurement)

- **Blocker:** the reader check never compared the harness-evidence flag, so a reader-found disagreement exited 0.
- **Major:** a scan of empty input read clean; a deny-list entry with a byte-order mark or format character never matched, and the self-test planted the mis-loaded entry; `select` mixed pools; the reader's extract carried the recorded outcome and row, so a reader could copy them back; exit 0 claimed "evaluated in full" while `models`, `declared_count`, `tier` and index uniqueness went unchecked.
- **Minor:** joined or dotted spellings of a deny entry are missed; `leaks` and `values` limits undocumented; the near-threshold rule cannot fire on a partial pool and said nothing; `--charged-total` added 0 for an unreconciled run.

### peer-test-reviewer

- **Blocker:** the member-by-member check of the stored run record had no test; disabling it left all 89 tests passing. The check itself was correct.
- **Major:** logic carried over from the phase 7 script lost its tests in the trim; stop-kind, transcript-digest, `call_mismatch` owner-review and `first_call` mutants survived, and the journal, cap, limit and transcript-file checks had no test.
- **Minor:** the harness-evidence flag (as above); stderr, unparsed and unknown-type rows absent from the allow-list fixture; the FIFO mutant waited out a 60 s timeout.
- **Nit:** a test used `end='max_turns'`; `self.setUp()` inside subtest loops.

### peer-code-reviewer (agy)

- **Blocker:** `--charged-total` exited 0 over a ledger run with no record, report or reconciled value, and ignored a report beside a record.
- **Major:** `select` mixed pools (as above); the extract dropped `<synthetic>` assistant messages, which LS30's `model_service` row rests on; `transcript_truncated` was derived without errata E-17 to E-19.
- **Minor:** the served model could be `<synthetic>`, sampling went unchecked, and a recovered trial's pool and prompt were not compared with its launch; stored decimals accepted JSON numbers, negatives, NaN and Infinity; frozen lists recorded in the same second broke the before-the-stop choice; `leaks` missed a leading-space or inner-quote value and accepted an empty `--var` or `--shape`; `--build-check` skipped the Claude Code copy of failed and stopped launches.
- **Nit:** the E-20 cost bound counted the significand only; a boolean call position; an unchecked packet prompt.
- It argued that comparing the harness-evidence flag would reject the reader's finding. The fix reports a mismatch as a disagreement, which is how the finding reaches the owner.

## Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Harness-evidence flag never compared | measurement, code, test | accept: the check compared four members and only typed the flag | fixed: `harness_evidence_disagrees`, exit 1, both directions tested |
| 2 | Run-record member check untested | test | accept: mutant survived | fixed: record-entry, order, duplicate and member-set cases |
| 3 | Charged total clean on unreadable runs | agy, measurement | accept: reproduced | fixed: both-sources refused (exit 2), unreadable run exit 3 naming it, no setup exemption (every run's spend counts) |
| 4 | `select` mixes pools | code, measurement, agy | accept: probe reproduced | fixed: required `--plan`; owner, hash picks and near-threshold from each prompt's current pool; launch order; evaluability printed per prompt |
| 5 | Extract carries outcome and row | measurement | accept: neither is in the plan's list of extract contents | fixed: withheld; transcript tool-use emissions and assistant models added |
| 6 | `<synthetic>` messages dropped | agy | accept: LS30 | fixed: an `assistant` event per message holding only its model |
| 7 | Judge-input fields unchecked | measurement | accept: each edit exited 0 | fixed: `models`, `declared_count`, `tier`, index uniqueness; the rest listed under not measurable; help no longer says "in full" |
| 8 | `transcript_truncated` derivation | agy | accept: errata E-17 to E-19 | fixed: E-18 shapes, E-19 raw objects; the 64 MiB case cannot be counted from the store, so a stored row it would explain is incomplete (exit 3) |
| 9 | Carried-over logic untested | test | accept: four survivors | fixed: 64 ported cases, 92 mutants caught |
| 10 | Leaks misses escaped-context assignments | security, agy | accept: reproduced | fixed, tested; an escaped-quoted `$(...)` stays a hit on purpose |
| 11 | Empty input reads clean | measurement | accept: reproduced | fixed: zero bytes searched is refused; output states bytes |
| 12 | Byte-order mark and format characters | measurement | accept: reproduced | fixed: `utf-8-sig`, Cc/Cf entries refused, canonical self-test plant (punctuation kept, so a valid entry such as `a.b` still loads) |
| 13 | Backslash folding hides `n`/`t` entries | code, security | accept: reproduced | fixed: union of escape and plain folds |
| 14 | Standard input twice | code, measurement | accept | fixed: refused |
| 15 | Moved-pool entry, served model, sampling, recovered pool | code, agy | accept | fixed; a verified moved pool now compares clean |
| 16 | Stored decimals | agy | accept | fixed: json-shapes §20 rule |
| 17 | Same-second frozen lists | agy | accept: `recorded` has second precision | fixed: `frozen-<n>.json` order |
| 18 | Build check skips failed and stopped launches | agy | accept | fixed |
| 19 | E-20 digit bound | agy | accept | fixed |
| 20 | File-time dating | code | accept as Minor | documented in `--help`: compare in place or copy with times preserved |
| 21 | Umask, packet prompt, boolean position, test literal, allow-list rows, FIFO timeout, limits in help | security, agy, test, measurement | accept | fixed |
| 22 | Partial-pool near-threshold | measurement | accept | fixed: printed per prompt |
| 23 | Joined or dotted deny spellings | measurement | correct; a separator-free pass would flood short entries with false hits | deferred: the owner lists such spellings in the private list |
| 24 | `--var` names from the plan | security | correct, Low | deferred: the run procedure supplies the names |
| 25 | Output-filter digits, per-tool read limit on writers, raw stderr, digit guard | code, security | Nit/Info, no route found | no change |
| 26 | Test-literal quirks, `setUp` in subtests | test | Nit | no change |

A defect no reviewer raised: the released-build rehearsal showed that `select --plan` read `prompts` at the plan's top level, while the stated plan holds them under `steering`. The test fixtures had the same wrong shape. Fixed in `05836517`, with a refusal test.

## Mutation record

Gate-run mutants, through `mutation-verify.sh` with `--expect-fail-output`, a pytest `--deselect` knock-out (`--knockout-expect-output '1 deselected'`, the same unittest files run under pytest offline) and a control:

| file | mutant | status |
|---|---|---|
| compare | `end_without_row`, `condition_prompt`, `condition_launch`, `sent_text`, `list_before_stop`, empty plan, empty charged total, worst-case refusal, later-run boundary, own-pool sets | CAUGHT (test lens) |
| compare | `end_without_row` | CAUGHT (security lens) |
| scan | `require_any` in deny and in leaks, self-test, escape fold, unreadable-directory refusal, linked-directory refusal | CAUGHT (test lens) |
| scan | leaks `require_any`, escaped-quote allowance, `$(` exclusion | CAUGHT (security lens) |
| extract | empty store, empty selection, no owner trial | CAUGHT (test lens) |
| extract | empty selection | CAUGHT (security lens) |
| scan | FIFO guard | UNPROVEN at review (60 s wait); the round 2 test now fails in 5 s |

Fix-pass mutants, applied by hand by the fix authors, each run against the whole suite and restored against a snapshot. Without a knock-out these are UNPROVEN as attribution, but each failure named the hazard test: scan 12 rows, extract 21 rows, comparison 43 rows, ported comparison tests 92 mutants, plan read 1. Equivalent or weak rows: removing only the tie-break or only the sorted load in `select` (each alone gives the same order); reversing the numbered frozen lists with one numbered list; one E-20 mutant failed with an uncaught `ValueError` rather than an assertion.

## Round 3 (delta re-review)

One fresh peer-code-reviewer (runtime=claude, isolated clone at `05836517`) re-checked `a0c3db7c..05836517`: the round 2 fixes were written by the same pass as their tests. **Verdict:** ship-ready; every Blocker and Major disposition (#1 to #9, #11, #12) holds, and no fix adds a false clean.

Mutants, serial and in place through `mutation-verify.sh`, `ast.parse` syntax check, pytest `--deselect` knock-out with `--knockout-expect-output '1 deselected'`, and a control that went red for its own reason; all CAUGHT:

| # | mutant | matched test |
|---|---|---|
| 1 | harness-evidence comparison disabled | `Check::test_a_counted_trial_whose_reader_flags_harness_evidence_is_a_disagreement` |
| 2 | record-entry comparison forced equal | `RecordEntries::test_a_wrong_member_in_a_trial_summary_is_a_record_entry_difference` |
| 3 | unreadable ledger run not recorded | `ChargedTotal::test_a_run_whose_spend_cannot_be_read_is_not_evaluated_and_never_counts_as_zero` |
| 4 | current-pool filter dropped | `Pools::test_the_hash_pick_and_the_owner_come_from_the_current_pool` |
| 5 | outcome and row put back in the extract | `Extract::test_the_extract_withholds_the_recorded_outcome_and_row` |
| 6 | `<synthetic>` read as unrecognised | `Extract::test_an_assistant_message_becomes_an_event_holding_only_its_recognised_model` |
| 7a | index uniqueness disabled | `JudgeInputFields::test_two_trials_of_one_pool_with_the_same_index_…` |
| 7b | models check disabled | `JudgeInputFields::test_models_that_the_transcript_does_not_hold_are_a_difference` |
| 8a | E-18 shape check disabled | `TranscriptTruncation::test_an_assistant_event_whose_message_or_content_is_not_readable_…` |
| 8b | E-17 scope widened | `TranscriptTruncation::test_the_unverified_truncation_is_scoped_…` |
| 9 | ported `first_call` check disabled | `CallRecord::test_a_first_call_of_null_with_calls_present_is_a_difference` |
| 11 | empty-input refusal disabled | `DenyTests::test_empty_input_is_refused_and_an_empty_file_among_non_empty_ones_is_not` |
| 12a | list decoded without `utf-8-sig` | `DenyTests::test_a_list_starting_with_a_byte_order_mark_finds_its_first_entry` |
| 12b | Cc/Cf refusal disabled | `DenyTests::test_an_entry_holding_a_format_or_control_character_…` |
| 12c | canonical self-test plant dropped | `DenyTests::test_the_self_test_also_requires_a_canonical_spelling_…` |

| # | finding | verify | disposition |
|---|---|---|---|
| 27 | `values` patterns lack the byte-order-mark and Cc/Cf hardening | accept: same class as #12 | fixed |
| 28 | `select` refuses a store holding a prompt the plan no longer names | accept as Minor: LS9 keeps such pools as not judged; the phase 8 store is fresh | documented in `--help` |
| 29 | a stream line whose `model` or `id` is not a string gives a false `models` difference | correct; errata E-18 does not decide this shape, and Claude Code does not send it | not changed; recorded as an input the sealed text leaves open, for the owner |
| 30 | a tab inside a list entry is refused; a redundant digit check | Nit | no change |

**Result:** no open Blocker or Major.
