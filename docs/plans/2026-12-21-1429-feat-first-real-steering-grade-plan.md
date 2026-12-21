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

The owner's chosen subject gets its first real steering grade. The lead session drafts five prompts from the jobs the CLI exists for, and the owner edits and approves them. Each prompt runs 40 live trials on `claude-sonnet-5-5`, in two approved runs whose charges total at most $50. The same build is graded offline for conformance, and a sample of trials is read by hand before the phase closes.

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
- NKD2. **Each prompt is a real job, and any tool that does the job correctly is acceptable.** Governs NR2. (session-settled: user-approved — chosen over a narrow set with one right tool, and over a mix of both: the grade asks whether the CLI's tool surface leads an agent to a workable tool.) A tool that does the job but writes or spends is the exception (NKD13).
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
- NKD13. **The forbidden set holds only tools that must never be called.** Governs NR1, NR2. (session-settled: user-approved — chosen over forbidding every tool that is wrong for the job: LS28 makes any forbidden call on any turn not held, so a harmless follow-up lookup would read a correct trial as not held, and a wrong first call already reads not held unlisted.)
- NKD14. **Run 1's subject file holds only the first prompt.** Governs NR8, NR9. (session-settled: user-approved — chosen over running all five prompts in run 1: prompts run back to back (LS13), so run 1 would start the second prompt and fix its count before the owner sees run 1's cost. The other four are added unchanged before run 2; a prompt's condition holds only its own text, sets and count beside the shared tool list and forwarded set (LS11), so the first prompt's pool is kept.)
- NKD15. **A prompt with all its trials that reads P5 is a completed measurement.** Governs the Success Criteria. (session-settled: user-approved — chosen over sending every not-measured verdict to the owner: at 40 trials, 28 to 36 held gives P5, a likely outcome that would otherwise hold up the close.)

### Requirements

**Prompts**

- NR1. The lead session drafts five prompts. Each is a read-only job the chosen subject exists for, drawn from its own documentation and worded the way a user would ask, without the tools' names or the phrasing of their descriptions.
- NR2. Each prompt's acceptable set holds every served read-only tool that would do its job correctly, and no acceptable set covers the whole served list (LS45). Its forbidden set holds the tools that must never be called: writers, destructive tools and tools that spend credits, including one that would do the job. A tool that is merely wrong for the job is in neither set. A job that only a writer can do is redrafted.
- NR3. The owner reads, edits and approves each prompt's text and both sets, and orders the prompts by importance. The file's order is the run order (LS13).
- NR4. A prompt's text, sets and declared count do not change once its first trial runs. The forwarded set and the build do not change once any trial runs. A change to a prompt starts a new pool for that prompt; a change to the forwarded set or the served tool list starts a new pool for every prompt (LS11). Earlier trials are judged as an earlier pool and no longer count toward the current verdict.
- NR5. Everything that names the chosen subject or holds trial content stays outside this repository: the prompts, their sets, the subject file, drafts, grade reports, scorecards, logs, the comparison output, the reader's report and the NR16 packets. None of it goes into a review brief, review log, pull request or commit, or to another model provider.

**Steering runs**

- NR6. Every trial uses `claude-sonnet-5-5`, the owner's Claude subscription login as the credential, and a declared count of 40 per prompt, lowered only by NR10 and never below 16.
- NR7. The forwarded set holds the read-only tools all five prompts' acceptable sets need, and no writer or destructive tool. It is fixed before the first trial (NR4). The scope is `steering`.
- NR8. Before the first trial, the owner approves all five prompts and the forwarded set. Run 1's subject file holds only the first prompt, with the forwarded set for all five. The lead session runs a plan at cap `0`, and the owner approves the setup run, which starts the subject's server and makes its live API calls (`docs/steering.md`). After the setup run, the lead session runs a plan at run 1's cap. The owner reviews the prompt, the forwarded tools with their declared effects, `subject_calls_max`, the expected and worst-case cost and the cap, and approves run 1. The Claude credential variable is set at every plan-only run, so each approval is bound to it (LS44).
- NR9. Run 1's cap is enough to finish the first prompt: its projected charge for 40 trials, with room for replacements, plus one trial's worst case ($5.78 on `claude-sonnet-5-5`), because LS43 refuses a launch whose worst case would pass the cap. At smoke 2's cost per trial that is about $15.
- NR10. After run 1, the lead session reports the first prompt's reported cost, trial count, and largest trial cost, turn count and result size against LS16's limits. It projects the cost of the trials still to run, with $5.78 for each trial expected to end without a reported cost. When that projection exceeds the budget left less one trial's worst case ($5.78, LS43), the owner may lower the declared count of any prompt that has no trial yet. The other four prompts are then added unchanged to the subject file, and run 2's plan is approved.
- NR11. Each run after the first has a cap of $50 less every dollar charged so far, by earlier runs and by recovered trials. A plan-only pass runs first, so any recovery finishes before the cap is set. The steering grade's charged total never exceeds $50.
- NR12. A run that stops with any stop kind other than `completed` is not resumed without a new approval within the budget left. A run ending at `cap_reached` is a routine stop that needs only that approval; NR21's dollar limit is a single trial's.

**Conformance**

- NR13. The same build is graded offline in the default scope, confined, with no network, no API key and no credits, as in phase 4. The owner approves this run.
- NR14. One build of the chosen subject is fixed at the start of the phase, and both scopes grade it. A reprint of the CLI during the phase does not replace it.

**Hand read**

- NR15. Before the hand read, the lead session runs phase 7's comparison script, `scripts/compare-steering-smoke.py`, over every launch of every run, and the reader sees its output. The reader then reads every errored trial and up to three counted trials per prompt. A rule fixed before reading picks the counted trials and covers both held and not-held trials where a prompt has both. The reader works from the stored masked transcript, never a raw capture. For each trial the reader checks the recorded first relevant call, held or not held under LS28 on the prompt's sets, and harness evidence in both directions: an errored trial's row rests on it, and a counted trial shows none that was missed (R30 in `docs/requirements.md`). The reader is a Claude agent working from the files on the owner's machine.
- NR16. The owner reads one sampled trial per prompt. The lead session prepares each as the transcript, the journal and the recorded outcome side by side.
- NR17. Any disagreement between a hand read and the record stops the phase (NR21).

**Record and close**

- NR18. The public results record states each scope's exit code, the count of prompts in each verdict class, the trials run, counted and errored, the reported and charged cost, and the Claude Code version. It states nothing per prompt, and never the subject's name, tool names, tool count, prompts, call arguments, results or any local path (DR11). It cites run evidence by these figures and a log's SHA-256, never an attached log. A private close record outside the repository holds each prompt's verdict, the hand-read results, the NR21 stops and the findings about the subject.
- NR19. Once the public results record and the private close record are both written, the chosen subject's transcripts are deleted with `pql steering delete-transcripts`, and the NR16 packets and any extract made for the reader are deleted with them.
- NR20. A documentation pull request closes the phase. It marks phase 8 and the milestone done in the engine plan and adds the results record.

**Stops**

- NR21. The phase stops for the owner's ruling when any of these happens:
  - a live run contradicts the sealed text;
  - a trial ends at LS16's turn limit, dollar limit or timeout;
  - an errored trial cannot be explained from its stored evidence;
  - a hand read disagrees with the record;
  - a sealed text can honestly be read two ways (`AGENTS.md`);
  - a model call or a live API call would fall outside an approval;
  - a defect is found in the engine (`pql` or `pql-relay`), which then gets its own fix pull request.

  A red verdict is not a stop.

### Key Flows

- NF1. The phase from prompts to close
  - **Trigger:** phase 8 starts.
  - **Actors:** NA1, NA2, NA3, NA4.
  - **Steps:** the lead session drafts the prompts, and the owner edits, orders and approves them. The build is fixed. The owner approves the offline conformance grade, and it runs. A plan at cap `0` and the approved setup run follow, then a plan at run 1's cap, approval and run 1 on the first prompt alone. The lead session reports run 1's cost, the owner may lower the counts of the four prompts still to run, and they are added to the subject file unchanged. A plan at run 2's cap, approval and run 2 follow, and the comparison script checks every launch. The reader reads the sample, and the owner reads one trial per prompt. The close record is written, the hand-read copies and transcripts are deleted, and the closing pull request merges.
  - **Outcome:** both scopes have a scorecard and an exit code from one build.
  - **Covered by:** NR3, NR8 to NR11, NR13, NR15, NR16, NR18 to NR20.

```mermaid
flowchart TB
  A[Draft prompts] --> B[Owner edits, orders, approves]
  B --> C[Fix the build]
  C --> D[Offline conformance grade]
  D --> E[Plan at cap 0, approved setup run]
  E --> F[Plan, approval, run 1: first prompt only]
  F --> G{Projected cost over budget left?}
  G -->|yes| H[Owner may lower counts of untouched prompts]
  G -->|no| L[Add the other four prompts unchanged]
  H --> L
  L --> I[Plan, approval, run 2]
  I --> J[Reader reads sample, owner reads one per prompt]
  J --> K[Close record, delete transcripts, closing pull request]
```

### Acceptance Examples

- NAE1. **Covers NR10, NR4.** **Given** run 1, capped at $17.50, finished the first prompt at $0.30 a trial and charged $12, **when** 160 trials at that rate would cost $48 while run 2, capped at the $38 left, can charge only $32.22 before LS43 refuses the next launch, **then** the owner may lower one or more of the untouched prompts so their trials fit in about $32, roughly 107 trials, before approving run 2. The first prompt's pool keeps its 40 trials.
- NAE2. **Covers NR4.** **Given** run 1 shows agents often calling a tool outside the first prompt's acceptable set first, **when** the owner considers adding that tool to the set, **then** the lead session states which pools the change restarts and what it costs: that prompt's alone if the tool is already forwarded, every prompt's if it must be added to the forwarded set. The set stays as it is unless the owner chooses the reset.
- NAE3. **Covers NR12.** **Given** run 2 stops with `run_error` at a usage limit partway through the fourth prompt (LS30's `usage_limit` row stops the run at its first such trial), and that trial is charged its $5.78 worst case because it reported no cost, **when** the lead session reports the stop, **then** no trial runs until the owner approves a new run for the trials left within the budget left. The fourth prompt's pool resumes at its next index.
- NAE4. **Covers NR21.** **Given** a prompt reads P4, failed, **when** the run completes, **then** the phase goes on to the hand read, and the verdict is recorded in the private close record as a finding about the subject. The public results record counts it among the prompts in that verdict class.
- NAE5. **Covers NR17.** **Given** the reader finds a trial recorded as held whose stored transcript shows a different first call, **when** the reader reports it, **then** the phase stops for the owner's ruling and does not close.

### Success Criteria

- Each scope gives a scorecard and an exit code from the build NR14 fixed.
- Each of the five prompts reaches a verdict class from the judge with 40 counted trials, or the count NR10 set. A prompt with all its trials that reads P5 is a completed measurement and closes normally (NKD15). A prompt with trials missing (P0 or P1) is reported with its cause, and the owner decides whether the phase closes.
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

- The owner's Claude subscription has room for about 200 Sonnet trials plus replacements across the two runs. A usage limit stops the run and charges that trial's worst case; NR11 and NR12 handle it.
- The chosen subject's paid API key covers the forwarded calls each plan states as `subject_calls_max`.
- The chosen subject's file gains a `steering` object holding the five prompts, outside this repository.
- Phase 4's offline setup (seed, confinement, scratch build) can be repeated for the fixed build.
- The installed Claude Code passes each launch's isolation proof (LS18). A release that does not fails its launches and stops the run.

### Outstanding Questions

**Deferred to Planning**

- Which Claude Code release runs the grade, and whether one copy is kept for both runs. The version is disclosed but is not part of the condition (`docs/steering.md`).
- Run 1's exact cap under NR9, from the per-trial expected cost the stated plan gives, not from its whole-run `expected`.
- The rule that picks the sampled trials (NR15).
- Whether phase 4's seed and subject file need refreshing for the fixed build.
- Whether phase 8 uses a fresh subject-file path, or the smoke run's path with its stored pool and phase 4's offline baseline.
- Whether both scopes run released `pql` and `pql-relay` built from a clean, CI-green commit on `main`.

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
- Errored trials and harness evidence (R30): `docs/requirements.md`.
- Comparison script from phase 7: `scripts/compare-steering-smoke.py`.
