---
title: Run the parity replay on its own, apart from the necessity evidence run
date: 2026-12-07
category: best-practices
module: macOS evidence
problem_type: workflow_issue
component: development_workflow
severity: low
applies_when:
  - A change's macOS evidence runs the evidence packages under the necessity tag set
  - A change touches a path that TestParityReplay compiles
  - Someone reads a parity replay report and compares its extras with an earlier phase's
tags: [macos-evidence, parity-replay, necessity-test, evidence-run, workflow]
---

# Run the parity replay on its own, apart from the necessity evidence run

## Context

`CODING_STANDARDS.md` (Confinement harness) says a change's macOS evidence runs every evidence file the gate compiles under both tag sets. Followed literally, the run with `-tags 'necessity_test macos_evidence'` over the evidence packages also compiles and runs `TestParityReplay` (`internal/confine/parity_full_darwin_test.go`). That test fails at once with "PQL_PARITY_FORMS and PQL_PARITY_REPORT are required" when those two variables are unset. At the seal of collection 1.2 the necessity run exited 1 for that reason alone, although every other test passed (`docs/specs/conformance-collection-1.2-seal.md`, the evidence table).

Phase 3 had already settled the practice (`docs/plans/2026-11-28-phase3-pr16b-ledger-note.md`, Evidence), but it lived only in that plan note.

## Guidance

Run the macOS evidence for the necessity tag set as two runs on the same commit:

1. The evidence packages with `-tags 'necessity_test macos_evidence' -skip '^TestParityReplay$'`.
2. The replay on its own, whenever the change touches a path it compiles:

   ```sh
   PQL_PARITY_FORMS=all PQL_PARITY_REPORT=<report> go test -count=1 -timeout=360m \
     -tags 'necessity_test macos_evidence' -run '^TestParityReplay$' -v ./internal/confine
   ```

   Keep `<report>` outside the checkout. The run's log and the report's SHA-256 go in the pull request.

Plan for the replay's length. At the 1.2 seal it took about 92 minutes on an Apple-silicon Mac and passed with 54 forms and 33,886 runs.

## Why This Matters

A run that exits 1 for a test that never started reads as a failed evidence run, and a reviewer has to dig through the log to see that nothing failed. Skipping the replay without running it separately is worse: the ledger names `TestParityReplay` for QT5, so a change on its path would merge without the evidence that clause needs.

## When to Apply

- Every macOS evidence run under the necessity tag set.
- When reading a replay report's `extras`. Extras are inventory, not failures: the harness lists invocations a grade ran that its scripted context did not serve. Phase 3's replays reported 0. The 1.2 seal's replay reported 65, all from case-179, whose five grades each ran 13 such invocations, and a replay at `main` listed the same 65. A count of 65 from case-179 is therefore the baseline, not a regression. A change in that count or a new case in the list is worth a look.

## Examples

What the 1.2 seal ran first, which exited 1:

```sh
go test -count=1 -timeout=240m -tags 'necessity_test macos_evidence' <the evidence packages>
```

What phase 3 ran, and what to run instead: the same command with `-skip '^TestParityReplay$'`, then the replay command above.
