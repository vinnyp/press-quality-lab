---
title: A fix to one verdict rule must be checked against the frozen rules beside it
date: 2026-12-02
category: best-practices
module: live and replay grading requirements
problem_type: best_practice
component: documentation
severity: high
applies_when:
  - Drafting or revising verdict rules in a requirements plan or a collection specification
  - A rule makes a check leave the required set, or stop crediting, because of something the run observed
  - A rule gives one check its own ordered list of outcomes
  - A rule copies part of a sealed precedent such as a runbook's failure handling
tags: [specification, requirements, requiredness, crediting, reason-order, peer-review, false-red]
---

# A fix to one verdict rule must be checked against the frozen rules beside it

## Context

The requirements for live and replay grading ([plan](../../plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md)) went through nine rounds of the peer-review gate ([log](../../agent-reviews/2026-12-02-phase5-live-replay-requirements-peer-reviews.md)). From round 5 on, most Majors sat in the sentences written to fix the round before. Blockers reached zero at round 6. Distinct Majors went from about 12 at round 4 to 6, 6, 2 and 2 over rounds 6 to 9. Each fix was correct about its own row and broke a frozen rule beside it. Three shapes came back again and again.

**Evidence changing requiredness or crediting.** Several fixes resolved a hard case by saying the check no longer counts:

- a forced-budget check whose result fitted the budget left the required set;
- an incomplete enumeration "credits nothing";
- a sampled membership check "can only be red".

Each broke R21 ("Evidence cannot declare itself not required", `docs/requirements.md`). Each also broke QE3 ("Evidence never adds to it or removes from it", `docs/specs/conformance-collection-1.1/collection-contract.md`) and QA3 ("Whether a check credits is fixed from the subject file before collection", `docs/specs/conformance-collection-1.1/collection-rules.md`).

**A per-check outcome order overriding the general causes.** One sync-run check got "a closed set, decided in this order". It listed its own not-measured, red and held cases. It left out the causes that decide every check, so each of these turned a non-success exit red:

- a relay fault;
- a replay request the recording did not hold;
- a refused foreign credential;
- the ceiling;
- an exchange over the size bound.

R22 makes only the subject's own failure red, so this broke it. The next fix put a failed pinned-sequence assertion ahead of the remote-failure rule. The assertion included "continues until the end-of-data marker", so a remote failure that cut paging short still came out red.

**Half of a sealed precedent.** The sync gating copied QA7's "Every check of every later step is not observed with `earlier_step_failed`". It did not copy "A step is not held when any of its checks is not held or not observed" (`collection-rules.md` QA7). A sync that exited 1 then made every check not observed and none red, which broke R22 ("exits wrongly … grades red").

## Guidance

Before sending a revised verdict rule to the next review round, check the changed sentence against these rules:

1. **Requiredness and crediting come from declarations only.** A check is in the required set, and credits, because of the subject file, the rulebook and the scope (R21, QE3, QA3). When the run's data cannot decide the check, the check stays required and is not observed with `precondition_unmet` and a next action. Never write "is not placed", "credits nothing" or "is dropped" with a runtime condition.
2. **A per-check outcome order starts after the general reason order.** `collection-rules.md` §2 "Which reason wins" decides every check first. Any order a new rule gives one check is written as "after the causes that decide any check (…)", and the list names every general cause the new document adds, such as relay bounds, unmatched replay requests and harness faults. Check the list against every rule that ends in "not-measured".
3. **Separate the subject's mistake from where the data ran out.** An assertion that can fail because a remote failure cut the sequence short is two assertions. Judge "the request it sent was wrong" before the remote-failure rule. Judge "it stopped early" only after that rule, and only when every exchange was answered.
4. **Copy a precedent whole.** QA7 has two halves, and a rule that reuses one of them states both: the failed step is not held (red where R22 applies), and later steps are not observed.
5. **For each changed sentence, test one false-red and one false-green input.** Use a correct subject whose remote side fails, and a faulty subject whose remote side succeeds. Then trace each through R21, R22 and QA3. Most of the round-6 to round-9 Majors would have been caught this way.

## Why This Matters

A rule that drops a check when evidence makes it awkward hides a defect behind a green grade. A rule that ignores the general causes turns an outage or a harness limit into a red against the subject. Both are wrong verdicts with the engine following the text faithfully, which is a [spec-caused verdict](../../../CONCEPTS.md). Once a version is sealed, only a new version can fix it. Catching them in review costs one round. Missing them costs a collection version.

## When to Apply

Use this when writing or revising any rule that decides a check's outcome, requiredness or crediting: requirements plans, collection specification drafts, and their errata notes. It matters most once a review has run several rounds and the fixes are short sentences in dense rows.

## Examples

Before (round 4, forced budget, as the log records it):

> the check leaves the required set and is listed

After (current plan):

> The check stays in the required set: when the unbudgeted result fits the budget, it is not observed with `precondition_unmet` and the next action to declare arguments that return more

Before (round 8, sync-run check, abridged):

> its outcomes are decided in this order: red when a request assertion on the sync failed; not observed … when LR24 applies; red when the sync … exited outside its success codes; …

After (round 9):

> after the causes that decide any check (LR16, LR22's exchange and recording-set bounds, LR23's foreign class, LR25, LR39, LR50, LR51, LR52), its outcomes are decided in this order: red when a request the sync sent does not match the pinned request at its position …; not observed … when LR24 applies …; red when the pinned sequence stopped before its end while every exchange was answered, …

The round-9 fixes were applied but had not been re-verified when this was written. They go to the collection 1.2 specification gate.
