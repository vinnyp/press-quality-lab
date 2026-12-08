# U19 PR-wide build review (range 2bd26a3e..39420247)

Scope: U19's corpus run and the engine fixes it found (u19b to u19k), the corpus guards, the blind export, the live-grading guide, collection 1.2's row and case corrections, and the one `ci.yml` change. Range `2bd26a3e..39420247`; 2bd26a3e is PR1's last reviewed head.

**Lenses:** `peer-code-reviewer` and `peer-test-reviewer` (Tier 1), each in its own review clone. No Tier-2 or Tier-3 lens was added. The change has no new trust boundary, data flow or dependency. The workflow diff is one line (`timeout-minutes: 120` on `cases`), which the orchestrator read: no trigger, permission or secret changed. The measurement-shaped parts (the ceiling rule, refusal records, compared steps) are specified in collection 1.2's §12 rows, which carry their own review history.

**Author-wrote-both:** the same codex passes wrote the fixes and their tests. Both briefs said so and required mutation runs. Both reviewers reran the load-bearing mutants with `mutation-verify.sh` and a single-test knock-out.

## Verdicts

- **Code:** one ruling needed before merge. The engine fixes match collection 1.2 and their guards catch mutants.
- **Tests:** trustworthy. Every load-bearing engine fix fails when reverted. The gaps are in the guards around the corpus.

## Mutants caught by the reviewers

- **QL38 ceiling:**
  - the rule keyed on `t.Deadline > t.Budget`;
  - `Extended` computed from the capped deadline.
- **Relay:** the refusal own-time interval disabled.
- **Computation reads:** refusal reasons propagated into them.
- **QP9:** the shared-run store control skipped.
- **Approval sweep:**
  - the named nonce no longer spared;
  - the real clock in place of the injected one, in the store, the grade and persist;
  - nonce parsing disabled in grade.go.
- **Replay:** the real-home guard before an unusable set skipped.
- **Coverage:** the `Record:` tracking check bypassed.

## Dispositions

| # | Lens | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|---|
| 1 | code | Major | `readExchangeDecision` dropped step-10 refusal reasons for compared steps as well as computation reads. | Yes: a scratch test showed `held` at head. | Ruled from the text: QL39 reads compared steps as the check's own invocations, so their refusal records stay step-10 reasons. The row "Authored `compares` and the check's own step" now says so (amended 2026-12-07), and the plan records it. Engine fix and `TestU19ComparedRefusal` in u19m (55888acc), item 1. |
| 2 | code, test | Minor, Nit | The clause `step == 10 && r.Cause == "store_not_read_alone"` can never match. | Yes, by both reviewers (equivalent mutant). | Removed in u19m (55888acc), item 1. |
| 3 | code | Minor | The step 9 reading for refusal records was not recorded in the plan. | Yes | Accepted; the plan's "Amendments during the build" records it. |
| 4 | code, test | Minor | Replay `live.approval: null` has no unit guard; only the corpus step catches its removal. | Yes | Fixed in u19m (55888acc), item 2. |
| 5 | code | Minor | `TestU19StartupApprovalSweep/earlier_refusal` passes with nonce parsing knocked out. | Yes | Fixed in u19m (55888acc), item 3. |
| 6 | code, test | Minor | The static twin check skips evidence values, all statements, and every aggregate when the required sets differ, which is more than the row allows. | Yes, against the row "How a replay twin is compared" | Fixed in u19m (55888acc), item 4. Narrowed to the row's fields. A twin that then differs stops for a ruling. |
| 7 | code, test | Minor | `live-coverage.py` never checks that a named test exists. | Yes; all 62 current names resolve. | Fixed in u19m (55888acc), item 5. |
| 8 | test | Minor | The export filter has no control, and `--check`'s forbidden id set narrowed to offline cases. | Yes | Fixed in u19m (55888acc), item 6. `--check` again collects ids from every case. |
| 9 | test | Minor | No invalid example for the cap on QL45 live captures. | Yes | Fixed in u19m (55888acc), item 7: `examples/invalid/baseline-QL45-01.json`. |
| 10 | test | Minor | The refusal-only ceiling path is never run end to end. | Yes; no row has a negative-position own interval. | Fixed in u19m (55888acc), item 8: a `RelayClient` dispatch row. |
| 11 | test | Minor | `recordingProblems` stops a file's scan at its first decode error and reports nothing. | Yes | Fixed in u19m (55888acc), item 9. |
| 12 | test | Nit | `TestU19CasesBudget` matches an exact YAML substring. | Yes | Fixed in u19m (55888acc), item 10. |
| 13 | code | Nit | The corpus test's `forms` map is never written. | Yes | Fixed in u19m (55888acc), item 11. |
| 14 | test | Risk | The U18 work in the range was not mutation-tested in this round. | n/a | U18 had its own build review before 2bd26a3e. No change. |

## Round 2 (delta)

Range `39420247..8f785ff6`: u19l (the rule ledger maps collection 1.2's QL rules; the schema enums read the active kit), u19m (round 1's fixes), and the docs commits. **Lens:** `peer-test-reviewer`, which covered both the code and the tests, in its own review clone. The clone was unchanged afterwards.

**Verdict:** trustworthy after one Major. Every u19m fix the reviewer mutated fails when reverted, and the 1.2 enum policy pins exact values: a new enum value fails `TestSchemaEnums`.

**`check.sh` at 8f785ff6:** stopped at `collection-controls`. The new export control took its live and replay cases from the kit under check, and `check.sh` also runs the controls against collection 1.1, which has none. Fixed in 920eeba4: the control takes them from the active kit.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 15 | Major | Inverting the level-7 split between computation reads and compared steps leaves `decide` and `grade` green, and changes a held check to `network_unverifiable`. | Yes, by the reviewer's scratch test | Fixed in u19n (23d33322): `TestU19ReadRefusal` rows `RefusedSuccess` and `UnattributedSuccess` fail under the inversion. |
| 16 | Minor | `TestU19ReadRefusal` shares the `*LiveFacts` pointer, so the refusal lands on the check's own invocation too. | Yes | Fixed in u19n: the read step gets its own copy. |
| 17 | Minor | `live-coverage.py` accepts an untracked Python test file and crashes on a missing one. | Yes | Fixed in u19n: both report "no test named". |
| 18 | Minor | A recording that is pretty-printed after a bad line is neither flagged nor scanned. | Yes | Fixed in u19n: row `invalid_pretty_exchange`. |
| 19 | Minor | Three ledger entries (QL33, QL38, QL58) cite the weakest case that names the rule. | Yes | Fixed in u19n: cases 226, 520 and 482. |
| 20 | Nit | The twin check drops five exempt keys at any depth, not only at the row's routes. | Yes; on the corpus the result is the same | Fixed in u19n: each key is anchored to its route. |
| 21 | Nit | The coverage fixtures name real tests, so a rename breaks the suite. | n/a | Kept on purpose; the fixtures now say so in a comment. |
| 22 | Risk | The Python controls can't be knock-out-proven with `mutation-verify.sh`. | n/a | The reviewer and codex each ran the mutants by hand, and every one failed. No change. |

## Round 3 (final delta)

Range `03e81d78..72214b93`: a9123db5 (a real test name in the case builder's exemption fixtures), 5e74393f (the `nondeterministic` live form's nonce rounded to a microsecond), fe7565a7 (the survivor-isolation handshake files published by rename) and 72214b93 (the seal). **Lens:** `peer-code-reviewer`, read-only, with targeted test runs. It checked the seal note against the evidence summary, the KIT and text digests, the corpus counts and the tested paths.

**Verdict:** ready after the Minors; no Blocker or Major. Every digest, count, log hash and return code in the seal note matched its source. fe7565a7 is the last commit that changes a tested path.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 23 | Minor | `docs/specs/README.md` still calls 1.2 a draft whose files can change. | Yes | Fixed: it now reads like the 1.1 paragraph. |
| 24 | Minor | The seal note's parity-replay command omits `PQL_PARITY_REPORT`, and two other rows shorten their commands. | Yes | Fixed: every row gives the exact command, with placeholders for temporary paths. |
| 25 | Minor | The seal note understates what the migration changes. | Yes | Fixed: it points to the fields `CASES.md` lists. |
| 26 | Minor | The PR body had no macOS evidence block. | Yes | Fixed in the PR body. |
| 27 | Nit | Microsecond rounding keeps the nonce canonical only below 2^62 ns (about the year 2116), and the comment's "has no RFC 8785 form" holds for about 99.6% of raw values, not all. | Yes, by sampling | Kept: changing the form changes a tested path, which needs the full evidence again. Follow-up. |
| 28 | Nit | The `volatile_output` form still emits raw nanoseconds; it is safe only because its cases declare `/volatile` as volatile. | Yes | Kept for the same reason. Follow-up. |
| 29 | Nit | The case builder's fixtures depend on a real test name. | n/a | Kept on purpose, as in finding 21. |
| 30 | Risk | The `main` parity replay's report does not record its commit. | n/a | The checkout was at d7d06a13, checked before the run. No change. |

## Round 4 (the relay Open race)

Range `bbdf122a..5a1afad3`: 852839d9 (CLI invocations wait for the relay's `Open` acknowledgement; `TestThousandRacingWalks` walks until a refusal, up to 20,000), ce084cc4 (an unacknowledged `Open` ends the relay on its own bound) and 5a1afad3 (the `end_after_ack` row checks that the subject started). Linux CI's `cases` job had failed on case 384 because a CLI subject could send its first request before the relay installed its segment. **Lens:** `peer-test-reviewer`, which also covered the code lens: it mutated a detached checkout and read the relay and its client. It reviewed two rounds. Every mutant was run by the reviewer, not only by the author.

**Verdict:** the tests can be trusted after the round's fixes; no Blocker or Major remains.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 31 | Major | The Open wait reused `liveRelayBound`, which the `hang` row shortens to 50 ms. That row now also depended on the acknowledgement arriving within 50 ms; a 100 ms acknowledgement delay failed it. | Yes, reproduced | Fixed in ce084cc4: a separate `liveOpenBound`. |
| 32 | Major | An `Open` never acknowledged returned a bare deadline error. The relay kept running and the store reported `RelayFault:false, Complete:true`. | Yes, reproduced | Fixed in ce084cc4: `RelayClient.EndOnTimeout`, shared with `Close`, plus a `noack` row. Mutant (the timeout returns `ctx.Err()`) fails only `noack`. |
| 33 | Minor | The `end` row no longer reached a relay that exits while the subject runs. | Yes | Fixed in ce084cc4 and 5a1afad3: an `end_after_ack` row that checks the subject started and that `Invoke`'s own error carries the fault. Mutant (both invocation-end errors dropped) fails it; dropping either one alone survives, since each carries the fault. |
| 34 | Minor | `open_ready` caught a regression only if the subject launched within 500 ms. | Yes | Fixed in ce084cc4: 2 s. |
| 35 | Minor | No deterministic test checks that the relay acknowledges only after `handler.Open`; a swap is caught only with a 300 ms delay added. | Yes | Kept as a known gap: the worker did not reach it. Follow-up. |
| 36 | Nit | `openReady`'s cleanup could delete another waiter's channel under the same key. | Yes, by reading | Fixed in ce084cc4. |
| 37 | Nit | The `hang` row restored a hard-coded bound. | Yes | Fixed in 5a1afad3. |

`open_ready` mutant (Invoke back to a bare `relay.Open`): only `open_ready` fails, with `stdout="started_before_open_ack"`; the knock-out run with that row skipped passes. The racing-walks loop refused 944, 937 and 939 of 1,000 walks locally.
