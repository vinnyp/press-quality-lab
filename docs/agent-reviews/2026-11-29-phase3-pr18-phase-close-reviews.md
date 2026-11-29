# Peer-review gate — phase 3 PR18, the phase close (2026-11-29)

**Mode:** build.

**Reviewers:**
- peer-code-reviewer;
- peer-test-reviewer, with mutations in scratch copies made with `git archive`.

**macOS runs.** Every `macos_evidence` test ran in the main session, outside the tool sandbox (KTD19), with `-tags 'necessity_test macos_evidence'`. Automatic updates were on throughout, by the owner's choice (GKD9's condition not met).

## Round 1 (head 1a6f84d)

The change removes the unbuilt machinery, adds KTD11's final check, and closes the Minors carried from PR16b and PR17.

**Verdicts:**
- **code:** no Blocker, one Major.
- **test:** one Blocker, on the same defect.

Both reviewers traced every former unbuilt site and found none reachable by a valid subject file. The four guards on a caller's invariant now panic as `plan.Fault`, and the run ends with exit 70 under QE16, carrying the rule in its cause.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | The faster bound test made the named reader's Over row a sparse file of NUL bytes, which the parse refuses at any size. Raising or removing `ParseBaseline`'s byte bound left the suite green. The same mutation failed the row on `main` | code (Major), test (Blocker) | Reproduced | The named reader gets valid JSON padded past the limit through its open seam, with no file on disk. The sparse file stays for the stored reader |
| 2 | Minors: <ul><li>the final check missed respellings and never showed it walked any file;</li><li>level 4's empty-outcome guard had no row;</li><li>the Under rows sat one byte under the limit;</li><li>the arming guard missed nested, map-key and alias forms;</li><li>an exported function with no callers would now panic on any generated check</li></ul> | code, test | Reproduced | Each fixed with a row that failed first (149cb5b, 40ecbe6). The function is deleted |
| 3 | A Nit asked `TestCanonicalizationFault` to expect a QE2 fault | build session | QS11 rejects such a literal in the subject file, with exit 2, before planning runs | Withdrawn: the plan's plain error is a guard the run cannot reach |

## Round 2 (confirmation, head 40ecbe6)

**Verdict:** test reviewer, no Blocker or Major. Each sampled mutation failed its named test.

| # | finding | disposition |
|---|---|---|
| 4 | Lowering the named reader's read cap, so that it truncates rather than refuses, survived | A second Over row ends in spaces past the limit (0d53665) |
| 5 | The final check missed underscore, hyphen and joined spellings. The arming guard missed a pointer to an alias, an alias in another file, and a defined type | Each caught, with a control row (0d53665) |

## The second private scoring round's feedback (6539c51)

The scoring returned two rule ids, and the owner ruled on both:
- **QE3 and QT2:** `pql anchor` takes `--scope` as `pql grade` does. GKD8 is amended to match.
- **QP12:** hex-lower and hex-upper rows are added to `TestSourceLeakScan`, with an untagged test of every encoding `credit-and-routes.md` §4 lists.

## Round 3 (head 6539c51)

**Verdicts:** code and test reviewers, no Blocker or Major.

The code reviewer traced the anchor's scope through both judge calls, the required set, the missing-id list, the scorecard and the stored record. It also checked §12's carry-forward of a wider baseline's out-of-scope entries with a scripted probe.

| # | finding | raised-by | disposition |
|---|---|---|---|
| 6 | The anchor-scope tests were not named in QE3's or QT2's ledger entries | code | Added (a ledger commit) |
| 7 | The arming guard's real-tree walk was never shown to pass the other files in. The final check's string pattern missed a no-separator spelling and matched inside other words | code, test | A directory helper with temp-directory controls, an anchored pattern, and alias twins checked both ways (6971969) |
| 8 | Nits: the anchor's parsed scope; formatting in two test files | code | Fixed (6971969) |

**Noted, not a defect.** After an anchor in a scope narrower than its baseline, the missing-id list names the baseline's out-of-scope ids, as QE4's text requires. Passing that list back as `--retired` does not retire them, because rulebook §12 carries them forward.

## The phase close

A focused re-score on head 6971969 found the anchor case's record right on QE19's fields, and the QP12 mistake caught by `TestSourceLeakScan`. Round 2 of the private scoring therefore ends with 0 wrong records and 0 survivors, with QO1 and QS7 waived by the owner.

The final macOS evidence ran at 6971969 on macOS 27.2 (26B123):
- the full suite: 6108 passed, 2 known skips, 0 failed, with the three real-verifier cases passing;
- the parity replay: 54 forms, 31551 runs, 0 mismatches, 0 not evaluated, 0 extras.

The engine plan's phase 3 is marked done in the same pull request.
