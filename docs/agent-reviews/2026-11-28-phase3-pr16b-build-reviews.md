# Peer-review gate — phase 3 PR16b, the corpus's macOS mode and the ledger (2026-11-28)

**Mode:** build.

**Reviewers:**
- peer-code-reviewer;
- peer-test-reviewer, with mutations in scratch copies.

**macOS runs.** Every `macos_evidence` test ran in the main session, outside the tool sandbox (KTD19), with `-tags 'necessity_test macos_evidence'`. Automatic updates were on throughout, by the owner's choice (GKD9's condition not met).

## The first evidence run (99dd8d3)

The full suite passed 5,823 tests. `case-069` and `case-070` passed 25 of 25 each. Two failures:

| # | finding | verify | disposition |
|---|---|---|---|
| 1 | `TestParitySmoke` failed with "executable has no planned private copy", and the full parity replay left every grade that serves a computation not evaluated | Confirmed: #34 made copies up front, and the parity harness built its own `Copies` without the plan's executables. #34's evidence ran with `-tags macos_evidence` alone, which never compiles the harness | The harness prepares its copies as the builder does (9ddbb03). A coding standard now requires both tag sets |

The rerun at 9ddbb03: `internal/confine` passed 684 tests, and the parity replay ran 30,476 runs with 0 mismatches.

## Round 1 (head 9ddbb03)

**Verdicts:**
- **code:** no Blocker, one Major.
- **test:** no Blocker or Major. 52 mutations across 30 of the 34 rules; every new test failed under its own mutation.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 2 | QH21's ledger entry named only Linux tests, which cannot see the kqueue clauses, and the tests that prove them were in no ledger entry | code (Major) | Reproduced: removing either retry failed only the unlisted darwin test | Both moved into a `macos_evidence` file and added to QH21 |
| 3 | `TestLauncherStart` pinned the `SandboxExec` constant, not the start | code, test | Reproduced: a relative `sandbox-exec` at the launch call stayed green | The start path asserted in an evidence test |
| 4 | The arming guard missed a dot import in a `cmd/pql` production file, and an elided literal type | test | Reproduced by probe | Both caught, with control rows |
| 5 | QS9's `.pql-tmp` as a regular file or empty directory was untested | test | Reproduced | Rows added |
| 6 | QH21's group end before the reap could not be seen | test | Reproduced | Nil-safe `endGroup` and `wait4` seams, and an order row |
| 7 | Minors: the pending prediction check untested off macOS, `case-143` run once against KTD18's 25, the parity copy's planned digest unset, the QE4 rule matched as a substring, bare citations, the two review logs missing | code, test | Confirmed | Each fixed |

## The second evidence run (803b307)

The fix round changed `internal/confine/process_darwin.go`, a path the parity replay compiles, so both runs ran again:
- the full suite passed 5,842 tests, with the two known skips;
- `case-069` and `case-070` passed 25 of 25, and `case-143` ended as predicted in each of its 25;
- the parity replay ran 54 forms in 30,476 runs: 0 mismatches, 0 not evaluated.

## Round 2 (confirmation, 9ddbb03 to 803b307)

**Verdict:** test reviewer, no Blocker. One Major.

| # | finding | disposition |
|---|---|---|
| 8 | QA1's new evidence entry claimed "from the private copy", which `TestMacOSRealCorpus` cannot tell apart | The citation narrowed to the confinement half. QA1 names "the private copy QH8 describes", which QH8's entries prove. The corpus package ran again: 39 passed |
| 9 | Minors: a wait-side ESRCH mutation would hang rather than fail; the parity harness derives its planned digest from the source, not the plan; pointer and map elided literals | Carried to PR18. Each touches a `confine` test file, which would force another parity replay |
