# Peer-review gate — phase 3 PR17, slice e, baselines and anchoring (2026-11-28)

**Mode:** build.

**Reviewers:**
- peer-code-reviewer;
- peer-test-reviewer, with mutations in scratch copies made with `git archive`.

The design note's own reviews are in `2026-11-28-phase3-pr17-design-note-reviews.md`.

**macOS runs.** Every `macos_evidence` test ran in the main session, outside the tool sandbox (KTD19), with `-tags 'necessity_test macos_evidence'`. Automatic updates were on throughout, by the owner's choice (GKD9's condition not met).

## The build's stops

| # | stop | disposition |
|---|---|---|
| 1 | The build stopped on `created_at`. The schema requires a date-time, and the design note did not say which time an anchor writes | An engine design point, not a reading of the sealed text: the note now says the value is a real time, the later of now and one second after the replaced baseline's `created_at`, in UTC (465c240) |
| 2 | A stray mutation table at the worktree root stopped a dispatch before it started | The file was moved to scratch, and the dispatch ran again |
| 3 | The rebase onto PR16b (#35) conflicted in `pending.txt`, `unmapped-rules.txt`, `rule-ledger.json` and the arming guard's test. The first resolution took PR17's copy of the guard test, which dropped PR16b's guard fixes | Main's copy restored, with the digest pins of the four test files PR17 changes updated (39cc4f9) |

## Round 1 (the build, before the rebase onto #35)

**Verdicts:**
- **code:** no Blocker, one Major.
- **test:** one Blocker, four Majors. Every AE16, AE19, AE31 and AE33 test reaches the real `judge.Judge` and N2 to N7.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | The record is the commit point, and no `Run`-level test guards it: the publish guard mutated to `if prepared != nil` kept the whole suite green | code (Major), test (Blocker) | Reproduced | The `Record`, `Missing` and `Prepare` fault rows assert that `baselines/` holds no hash-named file, `store.ReadBaseline` finds none, and standard error never says the baseline is in use |
| 2 | An anchor whose missing-id list cannot be written was never run: the only `Missing` row was an N5 refusal | test (Major) | Reproduced | A `MissingAnchored` row: exit 70, a stored record, no published baseline |
| 3 | No test read the human scorecard's QE4 lines; dropping them, renaming them "Missing" or skipping the mask survived | code (Minor), test (Major) | Reproduced | AE16 runs without `--json` and asserts each cause line and the path line in order, with no "Missing", plus a masked-cause row |
| 4 | A store root that cannot be resolved, or a nil read seam, could fall back to no baseline | test (Major) | Reproduced | `TestPR17ReadRootFault`: each exits 70 under QE17, and the judge is never called |
| 5 | The schema's patterns, enums and conditionals had no invalid rows, so the named reader could accept too much | test (Major) | Reproduced for seven constraints | An invalid row beside a valid one for each, asserting its rule under E-59 |
| 6 | Minors: `created_at` with a later now and a non-UTC clock; the order between causes, a generated check's `path` and a prefix command; no list after a QE15 rejection; the anchored baseline's digest and path; an invalid `anchor.baseline`; directory links and modes in the reader; the reader's open; the link failure naming the wrong file; the temporary file after a successful link; X11 with an empty retired list; a 16 MiB bound no specification states | code, test | Confirmed | Each fixed with a row that failed first (8d8c0a7). The reader opens with `O_NOFOLLOW` and `O_NONBLOCK` and re-checks the file with `fstat`. The link failure names the temporary file that holds the bytes. The bound is derived from QS11 and QE10: 144 MiB |
| 7 | The build's mutation table applied seven boundary mutations as one row, and some rows changed only a message string | test (Minor) | Confirmed | The fix round's table applies each mutation on its own |
| 8 | Nits: the record-failure line repeated "record was not stored"; `TestPR17Anchor` exported one of its two baselines; regular expressions and the schema shape rebuilt per call | code | Confirmed | Each fixed |

## The fix round's other items

- **`case-143`** left `pending.txt`. The macOS mode requires it to pass 25 of 25: an `anchor` request ending `anchored` with exit 0, each repeat in a home of its own, with the published baseline's bytes checked by the pinned Python validator. `pending.txt` is empty.
- **QE19** moved to the ledger, so `unmapped-rules.txt` is empty. QE17's darwin root test is named in its entry.

## The evidence run (8d8c0a7)

- The full suite passed 6,035 tests, with the two known skips. `case-069`, `case-070` and `case-143` each passed 25 of 25.
- The parity replay ran 54 forms in 31,551 runs: 0 mismatches, 0 not evaluated.

## Round 2 (confirmation, head 8d8c0a7)

**Verdict:** test reviewer, no Blocker or Major. The Blocker and the four Majors are fixed, and each sampled mutation failed its named test.

| # | finding | disposition |
|---|---|---|
| 9 | `MissingAnchored` does not kill dropping the list-fault conjunct before preparing, a near-equivalent mutation that leaves only an extra temporary file | Carried to PR18: assert no `.baseline-*` file, or drop the conjunct |
| 10 | The `exit_codes` conditional's invalid twin is rejected by another branch, so `{"exit_codes": null}` with words is untested | Carried to PR18 |
| 11 | The 144 MiB bound's comment overstates its premise: a stored literal keeps its original spelling, and out-of-scope entries carry forward | Carried to PR18: state the bound as practical |
| 12 | The bound tests move about 1 GB of I/O in the untagged suite | Carried to PR18 |
| 13 | Nits: the masked-cause row masks an engine word; dead pending branches in the macOS mode now the list must be empty | Left as they are |
