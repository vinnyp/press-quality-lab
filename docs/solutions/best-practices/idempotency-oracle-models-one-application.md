---
title: An idempotency check's expected value models the seed plus one application, however many times the runbook runs the command
date: 2026-12-01
category: best-practices
module: docs/specs/conformance-collection-1.1
problem_type: best_practice
component: testing_framework
severity: high
applies_when:
  - Writing an authored check on `idempotency` in a subject file
  - Writing the computation that supplies such a check's expected value
  - Removing an authored check on purpose from a subject file that already has an anchored baseline
tags: [idempotency, computation, oracle, false-green, subject-file, baseline, retired, anchor]
---

# An idempotency check's expected value models the seed plus one application

## Context

Phase 4 graded a real CLI with authored checks (`docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md`). An authored check on `idempotency` written for it ran a writing command twice in a runbook, then compared the store with the value a computation printed. The computation modelled the seed plus one application of the command for each run in the runbook: the seed plus two.

An independent review of the grade's checks found that the computation measured the opposite of idempotency. It agreed with a CLI that adds a second copy on repeat, and it would fail a CLI that leaves the store unchanged the second time. The check was removed.

The credit condition did not catch it. `credit-and-routes.md` §2 requires, for `idempotency`, only that "the expected value comes from a computation, and at least two steps of the check's runbook, anywhere in it, resolve to the same declared command, which has `writes: true` or is `destructive`". Nothing in the engine reads what the computation models.

## Guidance

- **Model one application.** The route column of the `idempotency` row says the runbook "checks the store against what a computation derives from the seed and one application". Write the computation to derive the store after exactly one application of the command, whatever number of times the runbook runs it. An idempotent CLI then holds and a CLI that accumulates fails.
- **Name the count in the computation.** Give the computation the one change it applies as an argument, and do not loop over the runbook's steps. A computation that reads the runbook's repeat count, or that is copied from an "apply each step" oracle, drifts back to seed plus N.
- **Check a green idempotency row against a twin.** Ask what the computation prints for a CLI that accumulates. If that output equals the expected value, the check is inverted.
- **Retire a check you remove on purpose.** The judge rulebook's open item O3 (§18, which explains rather than binds) records that "a check removed on purpose makes every grade not-measured until the baseline is re-anchored". The binding rules are N5 and QE4: `pql anchor` refuses with N5, `unretired_check`, while a baseline entry is absent from the required set and not named as retired. The grade lists the absent ids (QE4, "Missing ids", `collection-contract.md`), and that JSON array "is the form `pql anchor` accepts as its retired list". Pass it to `pql anchor` with `--retired`. The engine retires none by itself.

## Why This Matters

An inverted idempotency oracle is a false green: the grade says the CLI is safe to retry when it doubles data on retry. Only the computation's logic can be wrong here, since the predicate, the routing and the credit condition all pass, so a review of the green row is the one place it shows. The retirement step matters for the fix itself: removing the bad check without `--retired` leaves every later grade not-measured and the anchor refused.

## When to Apply

- Writing or reviewing any authored `idempotency` check.
- Reviewing a green dimension whose only crediting checks rest on a computation.
- Changing the set of authored checks after a baseline has been anchored.

## Examples

A runbook adds the same row twice and then lists the store.

- Inverted: the computation adds the row to the seed once per add step and prints a row count of seed plus two. An accumulating CLI matches it.
- Correct: the computation adds the row to the seed once and prints seed plus one. An idempotent CLI matches it, and an accumulating CLI shows one row too many.

The synthetic known-good subject's `add twice` runbook follows the correct form: its computation `count-after-add.sh` takes the seed and the one name added (`docs/specs/conformance-collection-1.1/subjects/known-good/`).

## Related

- `docs/solutions/best-practices/test-oracle-must-not-come-from-code-under-test.md`: the expected side of a test needs its own authority.
- `docs/specs/conformance-collection-1.1-findings.md`: the specification findings from the same grade.
