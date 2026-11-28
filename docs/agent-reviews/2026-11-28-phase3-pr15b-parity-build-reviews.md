# Peer-review gate — phase 3 PR15b, parity (2026-11-28)

**Mode:** build.

**Reviewers:**
- peer-code-reviewer;
- peer-test-reviewer, with mutations in scratch copies.

The design note had its different-model review on agy (`docs/agent-reviews/2026-11-28-phase3-pr15-design-note-reviews.md`).

**macOS runs.** The parity harness and its replays ran in the main session, outside the tool sandbox (KTD19). Codex wrote them and never ran them. Automatic updates were on throughout, by the owner's choice (GKD9's condition not met).

## Found while building

| # | finding | verify | disposition |
|---|---|---|---|
| 1 | A planted probe's per-command budget sits in `parameters.commands`, and `collect` passed its null top-level budget, so the darwin source refused every planted invocation. This was a defect in PR15a (#32), hidden by the smoke harness's own budget patch | Found by codex building the full replay. Confirmed against the planner and `collect` | `collect` takes the command's budget. Rows through `Collect` and `Serve`, and the harness patch removed |
| 2 | The smoke set named `known-good`'s `list --json` in a seed home, which is not recorded | The caller's brief error | Recorded keys only |

## The first full replay (72f08ba)

It covered 54 forms in 27,219 runs, in 1 hour 16 minutes. It found 222 mismatches in 7 forms, and 7 `live-first` runs not evaluated. Every mismatch was triaged as a hypothesis:

| cause | forms | verify | disposition |
|---|---|---|---|
| `observe.ProjectEnd` named only SIGKILL, so a crash ending in SIGABRT projected an empty signal name | `crashes` | Confirmed | An observer defect, fixed: every darwin signal is named |
| `throwaway.CompareHomes` reported every link and special file present before and after as modified. QP6 compares paths, kinds and regular-file bytes, and QT5 records "every change the run made" | `creates-link`, `links-decoy` | Confirmed against QP6, QT5, E-43 and every recording, which shows links only as `created`. No decision changes: the store-unchanged probe runs in a fresh seed copy, which holds no link | An observer defect from PR10 (#26), fixed |
| The harness never substituted `{SUBJECT_DIR}`, and kept the scripted stand-in for `bin/subject` | `help-hidden`, `help-stderr`, `known-good`, `live-first` | Confirmed | A harness defect, fixed |
| The launcher's could-not-start exit was 72. Every recording shows 71, and QH7 names no code | `not-executable` | Confirmed: no decision reads the code | Put to the owner, who ruled E-56: the launcher exits 71 |

## Round 1 (head 72f08ba)

**Verdicts:**
- **code:** no Blocker, one Major.
- **test:** no Blocker, four Majors.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 3 | The 239 targeted keys that need no 25-run repeat ran once, not five times | code (Major) | Confirmed against the note and the plan | Five runs, with counts per category in the report |
| 4 | `Serve`'s planted budget was untested, and the harness's own patch hid it | code, test (Major) | Reproduced by mutation | The patch removed, and rows through `Serve` |
| 5 | The harness's copy of the planted facts, which keeps its `control_end` check independent of `collect`, was untested | test (Major) | Reproduced by mutation | A shared-pointer row |
| 6 | The clause that brings process, token and network decoys into the repeats was untested | test (Major) | Reproduced by mutation | Selection pinned at 57 |
| 7 | The fake source ignored `Spec`, so nothing showed which subject each targeted key resolved against | test (Major) | Reproduced by mutation | The 30 checked against their naming case, and 9 `live-first` keys |
| 8 | Minors: the token decoy reset dropped the file decoys, the peer process was polled once, planted digests were overwritten unchecked, a missing leak aborted the grade, 27.2 was not asserted, and about a dozen untested seams | code, test | Confirmed | Each fixed |

## Round 2 (delta, 72f08ba to de21171)

**Verdict:** no Blocker or Major from either reviewer. The link change and exit 71 were each checked against every decision path.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 9 | A SIGTERM reaching the peer after the last inspection was reaped silently | code (Minor) | Confirmed by reading | Reported as not evaluated, through a seam |
| 10 | The smoke test ignored replacement failures, out-of-range signals panicked, a SIGKILLed peer counted as touched, and several leftover survivors | test (Minor) | Reproduced by mutation | Each has a row |

## Round 3 (confirmation, de21171 to d8b8ef5)

**Verdict:** test reviewer, no Blocker or Major. 18 of 19 mutations turn a test red.

| # | finding | disposition |
|---|---|---|
| 11 | The new peer seam faked its victim as process 123, so a regression reaching `Kill` could signal a real process | A reaped child replaces it (ea7f83f) |
| 12 | `TestParityEnvironmentValues` used one check, so reading only the first survived | A second check |

## Replays at ea7f83f and fix round 5

The replay at ea7f83f covered every form with 0 mismatches, but 14 `live-first` runs were not evaluated: "unrecorded parity key".

| # | finding | verify | disposition |
|---|---|---|---|
| 13 | Seven runbook and computation keys are recorded without `--offline`. A targeted replay planned the rest of a runbook from the canonical subject file, which adds it, so it served keys the recording does not hold | Confirmed against `live-first`'s recording | Every step of a targeted runbook replays from its own recorded key (2021f52), with a Linux row and a mutation |

## The final replay (2021f52)

It covered 54 forms in 30,455 runs, with 0 mismatches, 0 extras and 0 keys that could not be served:
- 15,054 runs of served contexts, five grades each;
- 11,750 targeted 25-run repeats;
- 3,285 runs of the invocations no case serves, five each;
- 366 positive-control runs.

The owner ruled on 2026-11-28 that this coverage stands for the 30 invocations named by a case but never served and the 209 named by no case (U32 step 7).

**One grade was not evaluated.** `huge-output`'s case-152, repeat 5, reported its grade-wide self-test failed. Its other four repeats passed.

| # | finding | verify | disposition |
|---|---|---|---|
| 14 | A self-test witness failed once under the replay's load | Not reproduced: 200 isolated runs and 400 runs in four concurrent loops passed the suite. Two fixture-only failures came up, `lstat /dev/fd/1: bad file descriptor` while building the test's paths, before any witness ran | It fails closed: such a grade is `network_unverifiable`, never a pass. `huge-output` ran again at 2021f52, clean. PR16's grade wiring reports the failed witness, so a recurrence is diagnosable |

The full run and the rerun are named in the pull request.

## Evidence

- `gate.sh` and `check.sh` pass at each fix head.
- The final replay at 2021f52, and the `huge-output` rerun, are named in the pull request.
