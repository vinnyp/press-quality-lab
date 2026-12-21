---
title: First Real Steering Grade - Plan
type: feat
date: 2026-12-21
topic: first-real-steering-grade
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# First Real Steering Grade - Plan

Product ids in this plan carry an `N` prefix (NR, NKD, NA, NF, NAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective.** Milestone part 2 holds: the owner's chosen subject is graded end to end in both scopes, conformance offline and steering live, from one build. The steering verdict comes from prompts the owner read and from a trial count and cost the owner approved before the first trial. A hand-read sample shows that the record matches what the agent did.
- **Means.** Five owner-approved prompts, graded live in two capped runs of 40 trials per prompt, and a fresh offline conformance grade of the same build (NKD4, NKD5).
- **Product authority.** Steering collection specification 1.0 and conformance collection specification 1.3 are sealed and decide every behaviour. The owner approves the prompts, every run's count and cap, and rules on any input the sealed texts leave open. No engine work is planned. A defect found during the phase stops it (NR21), and its fix is its own pull request.
- **Execution profile.** The lead session drafts the prompts, prepares each approval and runs the live steps on a macOS machine the owner controls. An agent that built neither the driver nor the prompts reads the sample. One documentation pull request closes the phase. Merging follows the owner's standing approval for reviewed pull requests with green checks. Paid runs do not.
- **Open blockers.** None.
- **Dates.** Phase 8 is due by 2027-03-17, and the milestone deadline is 2027-03-31 (engine plan §6).
- **Stop conditions.** NR21.

---

## Product Contract

### Summary

The owner's chosen subject gets its first real steering grade. The lead session drafts five prompts from the jobs the CLI exists for, and the owner edits and approves them. Each prompt runs 40 live trials on `claude-sonnet-5-5`, in two approved runs whose caps total at most $50. The same build is graded offline for conformance, and a sample of trials is read by hand before the phase closes.

### Problem Frame

Milestone part 2 asks for one real printed CLI graded end to end in two scopes. Phase 4 met the conformance half on 2026-12-01. No steering verdict has yet come from prompts written for a real grade. Phase 7's two smoke runs proved the driver against the real model, but they tested the engine, not the agent's choices. Smoke 2's single prompt named one acceptable tool, and in 14 of 16 trials the agent called a different tool first. How a prompt's tool sets are drawn therefore decides what a steering verdict means.

The engine plan's risk table names the other gap: a harness failure scored as the agent's, or the reverse, gives a steering verdict that is wrong in either direction. Phase 6 specified the distinction, and phase 8 checks it by reading live trials by hand.

### Actors

- NA1. Owner. Edits and approves the prompts, approves every run, reads one trial per prompt, and rules on stops.
- NA2. Lead session. Drafts the prompts, prepares the plans and approvals, runs the grades, and writes the close record.
- NA3. Agent under test. The model inside Claude Code.
- NA4. Reader. A dispatched agent that built neither the driver nor the prompts and reads the sample.

### Key Decisions

- NKD1. **The lead session drafts the prompts and the owner edits them.** Governs NR1, NR3. (session-settled: user-approved — chosen over the owner naming the tasks or writing the prompts: drafts from the CLI's own documentation give the owner something concrete to correct.)
- NKD2. **Each prompt is a real job, and any tool that does the job correctly is acceptable.** Governs NR2. (session-settled: user-approved — chosen over a narrow set with one right tool, and over a mix of both: the grade asks whether the CLI's tool surface leads an agent to a workable tool.)
- NKD3. **Each prompt gets 40 trials.** Governs NR6, NR10. (session-settled: user-approved — chosen over 32 each and over counts varied by prompt: 40 is the sealed default, and green needs 37 of 40 held rather than 31 of 32.)
- NKD4. **Conformance is graded offline again, on the build the steering grade uses.** Governs NR13, NR14. (session-settled: user-approved — chosen over letting phase 4's grade stand, which may cover a different build, and over a mixed live run, which is live conformance rather than the offline grade the milestone names.)
- NKD5. **The paid steering grade runs in two runs, split by cap.** Governs NR9 to NR11. (session-settled: user-approved — chosen over one run: prompts run one at a time in file order (LS13), so a cost overrun in one run leaves whole prompts without trials.) A pilot under throwaway names, followed by widening the sets to match what agents called, was rejected. It fits the measurement to the result, and its trials never count.
- NKD6. **The reader reads a sample, and the owner spot-checks it.** Governs NR15, NR16. (session-settled: user-approved — chosen over the reader alone and over the owner reading the whole sample.)
- NKD7. **The budget is 5 prompts and $50 in total.** Governs NR11. The owner set it on 2026-12-12 from the steering probe's projection (`docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`). The figures are estimates at the public API's prices, which the subscription credential does not pay (`docs/steering.md`).
- NKD8. **The model is `claude-sonnet-5-5`.** Governs NR6. (session-settled: user-approved — chosen over `claude-opus-5-5`: the budget and both smoke runs were sized on Sonnet, and 200 Opus trials would not fit in $50.)
- NKD9. **Only read-only tools are forwarded.** Governs NR7. (session-settled: user-approved — chosen over forwarding writers within the owner's account: writes sit in the forbidden sets, so no trial needs one forwarded.)
- NKD10. **A prompt is frozen once its first trial runs.** Governs NR4. (session-settled: user-approved — chosen over adjusting sets between runs: a change starts a new pool and fits the measurement to results already seen.)
- NKD11. **A red verdict does not fail the phase.** Governs NR21. (session-settled: user-approved — chosen over requiring green: the milestone asks for a grade that runs end to end with a verdict and an exit code.)
- NKD12. **The chosen subject's public record gives whole-run figures only.** Governs NR5, NR18. Carried from phase 7's DR11 (`docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`) and `AGENTS.md` "Public by default".

### Requirements

**Prompts**

- NR1. The lead session drafts five prompts. Each is a job the chosen subject exists for, drawn from its own documentation and agent-facing text.
- NR2. Each prompt's acceptable set holds every served tool that would do its job correctly. Its forbidden set holds tools that are wrong for the job or that spend something, such as credits or writes. No acceptable set covers the whole served list (LS45).
- NR3. The owner reads, edits and approves each prompt's text and both sets, and orders the prompts by importance. The file's order is the run order (LS13).
- NR4. A prompt's text, sets and declared count do not change once its first trial runs. A change after that point starts a new pool (LS11): the earlier trials are judged as an earlier pool and no longer count toward the prompt's current verdict.
- NR5. The prompts, their sets, the subject file and every draft stay outside this repository.

**Steering runs**

- NR6. Every trial uses `claude-sonnet-5-5`, the owner's Claude subscription login as the credential, and a declared count of 40 per prompt.
- NR7. The forwarded set holds the read-only tools the acceptable sets need, and no writer or destructive tool. The scope is `steering`.
- NR8. Before the first trial, the lead session runs a plan at cap `0`, the setup run and a plan at run 1's cap (`docs/steering.md`). The owner then reviews the prompts, the forwarded tools with their declared effects, `subject_calls_max`, the expected and worst-case cost and the cap, and approves run 1.
- NR9. Run 1's cap is about $10, enough to finish the first prompt.
- NR10. After run 1, the lead session reports each prompt's reported cost and trial count, and projects the cost of the trials still to run. When that projection exceeds the budget left, the owner may lower the declared count of any prompt that has no trial yet before approving run 2.
- NR11. Run 2's cap is $50 less the dollars run 1 charged. The steering grade's charged total never exceeds $50.
- NR12. A run that stops short (`cap_reached`, a usage limit, `errored_in_a_row` or an interrupt) is not resumed without a new approval within the budget left.

**Conformance**

- NR13. The same build is graded offline in the default scope, confined, with no network, no API key and no credits, as in phase 4. The owner approves this run.
- NR14. One build of the chosen subject is fixed at the start of the phase, and both scopes grade it. A reprint of the CLI during the phase does not replace it.

**Hand read**

- NR15. The reader reads every errored trial and three counted trials per prompt, at least 15 in all. A rule fixed before reading picks the counted trials and covers both held and not-held trials where a prompt has both. For each trial the reader checks three things against Claude Code's raw stream and the gateway's journal: the recorded first relevant call, held or not held under LS28 on the prompt's sets, and, for an errored trial, that its row rests on harness evidence (R30).
- NR16. The owner reads one sampled trial per prompt. The lead session prepares each as the transcript, the journal and the recorded outcome side by side.
- NR17. Any disagreement between a hand read and the record stops the phase (NR21).

**Record and close**

- NR18. The public record states each scope's exit code, the count of prompts in each verdict class, the trials run, counted and errored, the reported cost and the Claude Code version. It states nothing per prompt.
- NR19. Once the close record holds the counts and findings, the chosen subject's transcripts are deleted with `pql steering delete-transcripts`.
- NR20. A documentation pull request closes the phase. It marks phase 8 and the milestone done in the engine plan and adds the results record.

**Stops**

- NR21. The phase stops for the owner's ruling when any of these happens:
  - a live run contradicts the sealed text;
  - a trial ends at LS16's turn limit, dollar limit or timeout;
  - an errored trial cannot be explained from its stored evidence;
  - a hand read disagrees with the record;
  - a sealed text can honestly be read two ways (`AGENTS.md`);
  - a model call or a live API call would fall outside an approval.

  A red verdict is not a stop.

### Key Flows

- NF1. The phase from prompts to close
  - **Trigger:** phase 8 starts.
  - **Actors:** NA1, NA2, NA3, NA4.
  - **Steps:** the lead session drafts the prompts, and the owner edits, orders and approves them. The build is fixed. The owner approves the offline conformance grade, and it runs. A plan at cap `0` and the setup run follow, then a plan at run 1's cap, approval and run 1. The lead session reports the cost per prompt, and the owner may lower the counts of prompts with no trials. A plan at run 2's cap, approval and run 2 follow. The reader reads the sample, and the owner reads one trial per prompt. The close record is written, the transcripts are deleted, and the closing pull request merges.
  - **Outcome:** both scopes have a scorecard and an exit code from one build.
  - **Covered by:** NR3, NR8 to NR11, NR13, NR15, NR16, NR18 to NR20.

```mermaid
flowchart TB
  A[Draft prompts] --> B[Owner edits, orders, approves]
  B --> C[Fix the build]
  C --> D[Offline conformance grade]
  D --> E[Plan at cap 0, setup run]
  E --> F[Plan, approval, run 1 at about $10]
  F --> G{Projected cost over budget left?}
  G -->|yes| H[Owner may lower counts of untouched prompts]
  G -->|no| I[Plan, approval, run 2]
  H --> I
  I --> J[Reader reads sample, owner reads one per prompt]
  J --> K[Close record, delete transcripts, closing pull request]
```

### Acceptance Examples

- NAE1. **Covers NR10, NR4.** **Given** run 1 finished the first prompt at $0.30 a trial and charged $12, **when** 160 trials at that rate would cost $48 against $38 left, **then** the owner may lower one or more of the four untouched prompts to a count the remainder covers before approving run 2. The first prompt's pool keeps its 40 trials.
- NAE2. **Covers NR4.** **Given** run 1 shows agents often calling a tool outside the second prompt's acceptable set first, **when** the owner considers adding that tool to the set, **then** the lead session states that the change starts a new pool for that prompt and what it costs. The set stays as it is unless the owner chooses the reset.
- NAE3. **Covers NR12.** **Given** run 2 stops after two errored trials in a row at a usage limit, partway through the fourth prompt, **when** the lead session reports the stop, **then** no trial runs until the owner approves a new run for the trials left within the budget left. The fourth prompt's pool resumes at its next index.
- NAE4. **Covers NR21.** **Given** a prompt reads P4, failed, **when** the run completes, **then** the phase goes on to the hand read, and the verdict is recorded as a finding about the subject.
- NAE5. **Covers NR17.** **Given** the reader finds a trial recorded as held whose raw stream shows a different first call, **when** the reader reports it, **then** the phase stops for the owner's ruling and does not close.

### Success Criteria

- Each scope gives a scorecard and an exit code from the build NR14 fixed.
- Each of the five prompts reaches a verdict class from the judge with 40 counted trials, or the count NR10 set. A prompt left not measured is reported with its cause, and the owner decides whether the phase closes.
- The owner approved each run's count and cap before it started, and the steering grade charged no more than $50.
- The sample is read, and no disagreement with the record is left open.

### Scope Boundaries

- Any engine change. A defect found here stops the phase (NR21) and gets its own fix pull request.
- The conformance checks the predecessor has and this engine lacks. They are raised again when phase 8 closes.
- Phase 6 follow-ups, the LS42 worst-case rework, and the hand-built store question in steering errata E-2.
- Forwarding writers or destructive tools, and the `conformance+steering` and `conformance+destructive+steering` scopes.
- Other models, the API-key credential, a live compare scope and replay of steering.
- A second real subject.

### Dependencies / Assumptions

- The owner's Claude subscription has room for about 200 Sonnet trials plus replacements across the two runs. A usage limit is handled by NR12.
- The chosen subject's paid API key covers the forwarded calls each plan states as `subject_calls_max`.
- The chosen subject's file gains a `steering` object holding the five prompts, outside this repository.
- Phase 4's offline setup (seed, confinement, scratch build) can be repeated for the fixed build.
- The installed Claude Code passes each launch's isolation proof (LS18). A release that does not fails its launches and stops the run.

### Outstanding Questions

**Deferred to Planning**

- Which Claude Code release runs the grade, and whether one copy is kept for both runs. The version is disclosed but is not part of the condition (`docs/steering.md`).
- Run 1's exact cap, set from the stated plan's expected cost so that the first prompt finishes.
- The rule that picks the sampled trials (NR15).
- Whether phase 4's seed and subject file need refreshing for the fixed build.

### Sources / Research

- Engine plan, phase 8 and the risk table: `docs/plans/2026-11-21-engine-plan.md`.
- Budget of 5 prompts and $50: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- Phase 7's public-record limit (DR11) and stop rule (DR14): `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`.
- Smoke results, including smoke 2's cost of 2.93 for 16 trials: `docs/spikes/2026-12-20-steering-smoke-results.md`.
- Prompts, declared counts and live-safe tools: `docs/specs/steering-collection-1.0/steering-rules.md` (LS3, LS4, LS11, LS13).
- Held and refused calls: `docs/specs/steering-collection-1.0/trials.md` (LS28) and `docs/specs/steering-collection-1.0/harness.md` (LS21).
- Cap and credential: `docs/specs/steering-collection-1.0/plan-and-cost.md` (LS43, LS44).
- Verdict classes P0 to P5, and 37 of 40 held as the smallest green at 40: `docs/specs/judge-1.0/rulebook.md`.
- Run steps and transcript deletion: `docs/steering.md`.
