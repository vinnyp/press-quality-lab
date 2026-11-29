# Peer-review gate — phase 3 PR16a, the real verifier in `grade` (2026-11-28)

**Mode:** build.

**Reviewers:**
- peer-code-reviewer;
- peer-test-reviewer, with mutations in scratch copies.

The design note had its different-model review on agy (`docs/agent-reviews/2026-11-28-phase3-pr16-design-note-reviews.md`).

**macOS runs.** Every `macos_evidence` test ran in the main session, outside the tool sandbox (KTD19). Codex wrote them and never ran them. Automatic updates were on throughout, by the owner's choice (GKD9's condition not met).

## Found while building

| # | finding | verify | disposition |
|---|---|---|---|
| 1 | The new wiring reordered the darwin dependency list, with the package set unchanged. KTD14.2 requires the macOS launcher check whenever the list changes | Confirmed by diffing `go list -deps` | The list updated by the caller. The launcher check ran in each macOS suite below |
| 2 | The note let only `BIN` be absent for a missing system executable. With a missing middle directory, `BIN_PARENT` is absent too | Codex stopped and asked | The caller's design ruling, added to the note: `BIN_PARENT` is the deepest existing ancestor directory |
| 3 | The brief did not say what PR16a's macOS mode expects of `case-069` and `case-070` while they stay pending | Codex stopped and asked | A literal expectation per case: 069 and 070 pass, 143 ends at QE4's gap. PR16b moves to the pending list's rule |

## The first macOS run (b77b862)

1,774 passed and 33 failed. The released `pql grade` passed `case-069` and `case-070` through the corpus's macOS mode, and `case-143` ended as predicted. Each failure was triaged as a hypothesis:

| cause | tests | verify | disposition |
|---|---|---|---|
| Fixtures observed before reporting controls, which the new second guard refuses | PR15a's `TestSource*` | Confirmed: production always calls `Controls` first | Fixtures follow production's order |
| Fixtures built a run workspace with no owner identity | every `TestMacOSProduction*` | Confirmed against `throwaway.publish` | `BeginAt`, as `grade` does |
| A fixture started a relative executable the plan never copied | `TestMacOSSystemPrintfInPlace` | Confirmed: copies are now made up front | The fixture plans its copy |
| A survivor subtest failed under load | `TestMacOSComputationSurvivorIsolation` | Passed 5 of 5 alone | Every later suite ran with `-p 1` |

## The second macOS run (a320b46, `internal/confine` only)

410 passed and 4 failed. The engine was right in each case:

| # | test | verify | disposition |
|---|---|---|---|
| 4 | `ChangedBinary`, `ChangedComputation` expected `harness_fault` on later runbook steps | `collection-rules.md` §2 puts `earlier_step_failed` (4) before a changed copy (5) | The expectations derive the split from the subject file |
| 5 | `PlantedRead` expected `token_bytes` 41 | The sealed `known-good` recording shows 42 | 42 |
| 6 | `SeedCapture` exited 4 | The caller printed the judge output: the fixture replaced the step's only `determinism` check with a `row_count` check, which credits `output-conformance`, so `determinism` went uncovered | A new check beside the step's own |

## Round 1 (head b77b862)

**Verdicts:**
- **code:** no Blocker; no Major in production. One Major on the evidence, the failing fixtures above.
- **test:** no Blocker, three Majors.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 7 | No test could catch `SUBJECT` or `SUBJECT_COPY`, or a dropped planned digest, at the builder's call site (QH17) | code, test (Major) | Reproduced by mutation | `TestPR16BuilderCallSite`, on the real builder |
| 8 | Applying the bare binary's setting to a subcommand survived the whole suite (QS7) | test (Major) | Reproduced by mutation | Rows in `plan` and the resolver |
| 9 | The guard that only `main` arms the builder was empty on Linux, and the built-binary guard row was missing (KTD19) | code, test (Major) | Confirmed by reading | An untagged AST guard, and an inventory of subprocess tests |
| 10 | Minors: the second guard's wiring; a non-canonical `/usr/bin` path ending at exit 70; the rescan order; the absent `BIN` value; E-58 in a precondition; the darwin/amd64 gate step; the `--json` half of U18 on macOS | code, test | Each reproduced or confirmed | Each fixed |

## Round 2 (delta, b77b862 to b80c6f5)

**Verdicts:**
- **code:** no Blocker or Major.
- **test:** no Blocker, one Major.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 11 | The arming guard watched two identifiers. `confine.ProductionBuilder()` passed in a selector file, or an untagged test setting `Builder`, armed the builder unseen | test (Major) | Reproduced in a scratch copy, running only the import guard | The guard resolves the import alias, flags `Builder` writes, and flags the builder's selectors in untagged test files |
| 12 | Minors: the grade's subject base at the call site; the inventory's other process starters; the cleanup test's floor; the `--json` run against `input.json`; the amd64 exemption by suffix | code, test | Reproduced | Each fixed |

## Round 3 (confirmation, 775a571 to b0902d1)

**Verdict:** test reviewer, no Blocker or Major. The three arming bypasses and the call-site mutations each fail a named test.

| # | finding | disposition |
|---|---|---|
| 13 | The repository-wide builder guard sees only qualified selectors. An untagged test in package `confine`, or one with a dot import, calling the builder by bare name, passes it (Minor) | Carried to PR16b, so the macOS evidence's tested paths stay unchanged here |
| 14 | Nits: a type alias or positional `Dependencies` literal past the field check; the placeholder iteration's empty `BIN` assertion | Carried to PR16b |

## Ledger

QH1, QH2, QO1, QE9, QA4, QE20, QH9, QH17 and QE18 leave the unmapped list, which now holds 41 rules. QH2's second sentence, a profile the system rejects, is proved by `TestRoundAControlsFromProbe`'s exit row. QH9's proof includes `TestMacOSSelfTestPrograms`, run at this head: U16's second self-test run after PR15.

## Evidence

- `gate.sh` and `check.sh` pass at each fix head.
- The final macOS suite at b0902d1 is named in the pull request.
