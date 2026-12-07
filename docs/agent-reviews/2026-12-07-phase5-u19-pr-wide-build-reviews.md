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
