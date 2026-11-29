# Peer-review gate — phase 3 PR17 design note, slice e (2026-11-28)

**Mode:** design.

**Reviewers:**
- peer-code-reviewer, because the slice's risk is in the contracts it meets: the judge's anchor block, `baseline.schema.json`, the store's write path and the corpus runner;
- a different-model review on agy (gemini-4-argon-high). Its first two attempts passed the dispatcher's 15-minute bound and were killed with no result, so it ran on the revised note with a 30-minute bound.

## Round 1 (note at 386836c, code)

**Verdict:** no Blocker, seven Majors.

| # | finding | verify | disposition |
|---|---|---|---|
| 1 | The cause rule gives the wrong cause, or none, for 26 of `case-137`'s 29 missing ids: step words read as commands, and a counterpart key that is not unique | Reproduced by the reviewer's script over `case-137` and `case-132` | A six-step rule, keyed by identity, pinned by an engine test of both cases' causes |
| 2 | A temporary file left in `baselines/` by a failed write would stop every later grade of the subject at exit 70 | Confirmed against `Store.Write` | Temporary files in the key directory; the reader takes only hash names, through `Lstat` |
| 3 | The write order's claim fails on a crash, a failed removal, and unsynced renames; removal could delete an identical earlier baseline | Confirmed | The record is the commit point; publication by link, never replacing |
| 4 | Exit 2 for an unusable named file is not settled by QE16's closed table, and E-18 shows the owner rules on this kind of gap; KTD15 requires the invalid examples' own rules | Confirmed by grep of the sealed folders and both errata | Put to the owner, who ruled E-59; the invalid examples are reader rows; GKD8 amended for `--accept` |
| 5 | The engine validating its own baselines is not KTD15's oracle, and no baseline ever reaches the Python validator | Confirmed against `validate-corpus-records.py` and the runner | Exported baselines validated by `check.sh`; hand-written Go shapes |
| 6 | Resolving the store before the pre-check breaks two store guards, and a builder would weaken them | Confirmed against `grade_test.go` and `prediction_scripted_test.go` | A separate read seam; the guards restated; the order pinned |
| 7 | Several ledger mutations break no engine rule, and QE1's governance clauses have no proof route | Confirmed | Engine mutations; the owner ruled QE1 is mapped by its engine clauses |
| 8 | Minors: undefined outcomes, choice rows that pass by accident, X11 on a stored baseline, the list's lifecycle, carried-over preimages, `created_at` within one second, `openInput`, the prediction's consumers | Confirmed | Each fixed |

## Round 1b (note at 42332b4, agy)

**Verdict:** no Blocker, three Majors.

| # | finding | verify | disposition |
|---|---|---|---|
| 9 | Step 2's longest-prefix match always finds the bare binary, and misses a removed child command | Confirmed against QP1 to QP6 and `plan.go` | Exact word equality for a generated check |
| 10 | Step 4 misses authored checks left out because their runbook is destructive (QE3, QA7) | Confirmed against `plan.go` | Step 4 covers them |
| 11 | `check.sh`'s export cannot see the macOS run, conflicts with the corpus validator, and "fails if none" is not one-to-one | Confirmed against `check.sh` and `validate-corpus-records.py` | Its own step, paired with a literal list; `case-143` validated inside its macOS run |
| 12 | Minors: three more prediction consumers, store failures on the scorecard, empty flag values, the read seam in `fixtureAt`, QE1 and QE17 mutations, QE16's runtime limit | Confirmed | Each fixed |

## Round 2 (delta, 386836c to b92303e, code)

**Verdict:** no Blocker, one Major.

| # | finding | verify | disposition |
|---|---|---|---|
| 13 | X11 on an anchor exits 70 even when the user's retired list caused it, against QE6 | Confirmed against QE6 and the note | X11 attributed by the input that can fire it |
| 14 | Minors: step 5 against QT6's counterpart, causes outside QE4's list, directory syncs, the record after a list failure, the read seam's default, the AE17 refusal row, `--accept` end to end, the AE19 fixture, KTD15's boundary rows, `case-143`'s validation | Confirmed | Each fixed |

## Round 3 (confirmation, b92303e to f14a4d2, code)

**Verdict:** no Blocker or Major.

| # | finding | disposition |
|---|---|---|
| 15 | X11's attribution rests on a reader that did not check X11's baseline clauses, which the schema cannot express | The reader refuses each under QE17, with a row for each; "accepted regressions" dropped from the exit-2 condition |
| 16 | The attribution rows leave the stored-baseline branch unpinned | Two more rows |
| 17 | The boundary rows counted bytes and listed four limits | Characters, and every limit in the schema |
| 18 | Nits: a reading's wording, the QT6 contrast, the `cmd/pql` literals and a nil read seam, `os.File.Sync`, the list's order | Fixed |
