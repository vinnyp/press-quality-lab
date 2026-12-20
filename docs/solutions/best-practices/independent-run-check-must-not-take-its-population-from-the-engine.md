---
title: An independent check of a run must not take its population from the engine
date: 2026-12-20
category: best-practices
module: scripts/compare-steering-smoke.py
problem_type: best_practice
component: testing_framework
severity: high
applies_when:
  - Writing a script that checks a live or smoke run of pql independently of the engine's own report
  - Writing a criteria note that says what a run proves or confirms
  - Deciding which launches, trials or requests a run comparison covers
tags: [measurement, false-green, population, smoke, steering, independent-check, criteria-note]
---

# An independent check of a run must not take its population from the engine

## Context

Phase 7's smoke runs grade real subjects through the live Claude Code driver. PR5 added the criteria note that says what each smoke run proves (`docs/spikes/2026-12-19-steering-smoke.md`) and a script that compares a run's store, API log and stored record against what the run should hold (`scripts/compare-steering-smoke.py`). Both were first written on one belief: the engine's trial records are the run, and the engine's own checks are the evidence. Six review rounds, with code, test and measurement lenses, took that belief apart one case at a time (`docs/agent-reviews/2026-12-19-phase7-pr5-build-peer-reviews.md`).

## What went wrong

- **A property confirmed by construction.** The note's first item said isolation is confirmed when every trial's isolation proof passed. A failed proof is a launch failure, never a trial (steering 1.0, harness.md LS18 and LS30), so the trial list could not contain a counter-example. The script now re-checks the stored isolation replies itself.
- **Items with no instrument.** Items about the helper's end, a second connection, and the time from TERM to exit had nothing in the store that could show their opposite. They needed a fourth class, not measurable, instead of a default "confirmed".
- **The record chose the population.** The script compared only the launches the stored record listed. A launch the record left out was never checked. A launch stopped at LS24 step 3 or 8 is charged to `spent` but listed in neither record array, so it was skipped too. A launch recovery should have resolved and did not was skipped as well.
- **Clean meant nothing was measured.** A run with no launch, or one with a condition reserved for the owner (a limit end, an unclassifiable transcript, a `call_mismatch`), still exited 0.
- **The wrong input.** The script was first given the report on standard error, then the verdict on standard output, as `--record`. Neither is the stored record, which lives beside the trial store (`internal/store/store.go`). Only running the script on a real rehearsal store showed this.

## Guidance

- **Derive the population twice.** Take the engine's list, and also derive the run's members from evidence the engine did not choose: launch numbers above the run's first listed launch, and the times stored with each launch at or after the run's start (`--since`). Report a member the list leaves out. Trust a launch file's own time only for a launch whose file is written once (stopped or failed).
- **Never confirm from a filtered population.** Before writing "confirmed when X held for every trial", ask whether a trial can exist when X fails. If it cannot, read the evidence X rests on directly.
- **Name the evidence that could show the opposite.** An item with none is not measurable. Say so in the note, and keep the class apart from "not observed".
- **A clean result has preconditions.** Something was launched, every selected item was evaluated, and no owner-review condition is present. Give each failure its own exit code, in a fixed order of precedence (the script uses 2, 1, 4, 3, 0).
- **Run it on real output.** A rehearsal on a real store (`TestSmokeRehearsalReleased` in `cmd/pql/smoke_api_released_test.go`) found the wrong `--record` input, which 175 unit tests on fixtures had missed.

The condition in `CODING_STANDARDS.md` under Tests states this as a rule.

## Why this matters

A comparison script is the evidence a smoke run is trusted on before money is spent on the next one. A script whose population comes from the engine agrees with the engine by construction, the same gap `docs/solutions/best-practices/test-oracle-must-not-come-from-code-under-test.md` describes for test expects, and every green result it prints is unearned.

## When to apply

Any new run comparison, criteria note or coverage report that claims to check pql independently: the later smoke runs of phase 7, and any phase that adds a live mode.

## Related

- `docs/solutions/best-practices/judge-agreement-does-not-validate-a-case-record.md`: a check that grades green must show that the run measured something.
- `docs/solutions/best-practices/clean-control-must-assert-on-output.md`: a positive control asserts on output, not on exit status.
