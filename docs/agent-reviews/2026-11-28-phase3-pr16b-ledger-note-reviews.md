# Peer-review gate — phase 3 PR16b ledger note (2026-11-28)

**Mode:** design.

**Reviewer:** peer-test-reviewer, with mutations in scratch copies. The note follows the slice d end-to-end note, whose design had its different-model review on agy (`docs/agent-reviews/2026-11-28-phase3-pr16-design-note-reviews.md`).

**The research.** Five research agents mapped the 34 rules, running mutations in scratch copies. Their table is the note's.

## Round 1 (note at ed2f7a1)

**Verdict:** no Blocker, two Majors. Every mutation the reviewer spot-checked failed its named test: QA6, QE8, QE10, QH5, QH10, QH12, QH16, QH18, QH20, QH21, QH22, QH24, QS6, QS9, QT1, QP6 and QT6.

| # | finding | verify | disposition |
|---|---|---|---|
| 1 | Skipping `TestParityReplay` breaks KTD18: #34 changed paths the replay compiles since #33's run, and the ledger names it for QT5 | Confirmed by `git diff` between the two merges | The full replay runs on PR16b's head |
| 2 | "Every pending real case ends as predicted" had nothing to check against: the predictions record the real cases only as "excluded" | Confirmed against `pr13-prediction.json` and the scripted-only reader | The macOS mode's own prediction table, and a pending-pass control |
| 3 | QH23's Linux test sees the sweep's group kill, not the kill when each invocation ends | Reproduced: `killGroup` made a no-op stayed green | Both sites named, each with its own test |
| 4 | The limit routes were quoted short, and the ledger requires the whole line | Confirmed through `ledgerProblems` | The whole `CASES.md` lines |
| 5 | Minors: `TestSealedProfile` for the computation profile's rules; QH21's code-signing witness and a `kevent` seam; QH28's unfailable row; the scripted runner's literal; QA7's existing tests; QH6's other route; the two runs' overlap | Confirmed | Each fixed in the note |

## Found while building

| # | finding | disposition |
|---|---|---|
| 6 | Codex stopped on QP13's "reached" for a file of exactly 16 MiB | Settled by PR10's design note: a bound is reached when bytes past it were left unscanned. Not two-way |
| 7 | Codex stopped when the note's QH6 row asked for no second run of a markerless key | The caller's reading was wrong: QH6's "by another route" means outside the confinement. The note corrected |
