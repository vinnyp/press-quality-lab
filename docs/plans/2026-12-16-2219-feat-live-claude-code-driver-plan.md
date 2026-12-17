---
title: Live Claude Code Driver - Plan
type: feat
date: 2026-12-16
topic: live-claude-code-driver
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Live Claude Code Driver - Plan

Ids in this plan carry a `D` prefix (DR, DKD, DA, DF, DAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective.** The owner can run a steering grade with the real Claude Code and get a scorecard from it, within a trial count and dollar cap they approved. Phase 8's first real steering grade can then start with no known engine work left.
- **Means.** The Claude Code driver behind the agent interface, which is slice k of the engine plan's phase 7, proved first by the 64 sealed driver cases and then by two capped smoke runs.
- **Product authority.** Steering collection specification 1.0 and conformance collection specification 1.3 are sealed and decide the driver's behaviour. The owner rules on any input they leave open and approves the count and cap of every paid run. Phase 8's grade and its prompts are not active scope.
- **Open blockers.** None.
- **Dates.** Phase 7 is due by 2027-03-06, and the milestone deadline is 2027-03-31 (engine plan §6).
- **Stop conditions.** Stop and return to the owner when:
  - the compatibility check fails (DR1);
  - a live run shows Claude Code behaving in a way the sealed text does not allow for (DR14);
  - a sealed text can honestly be read two ways (`AGENTS.md`);
  - a model or live API call would fall outside the approval in DR10.

---

## Product Contract

### Summary

`pql` gains a driver that starts the installed Claude Code from a private copy, proves the session is isolated, sends the prompt and reports what the agent did. The 64 driver cases sealed in phase 6 run against it in continuous integration. Two capped smoke runs, one on the synthetic subject and one on the owner's chosen subject, then show it working with the real model.

### Problem Frame

Phase 6 built the steering pipeline: the gateway, the trial store, the cost cap, the judge input and the scorecard. Only the scripted agent drives it. A released `pql` refuses every live scope that includes steering, so no one can measure how a real agent uses a CLI's tools. The second half of the milestone depends on that measurement.

Claude Code has also changed since the specification was written from a probe of 2.1.346. From 2.1.347 on, Claude Code on macOS is a signed app bundle instead of a single file. LS15 says `pql` copies the resolved file and runs every trial from the copy. Checked on macOS 27.2 on 2026-12-16 with `--version` alone:

| Release | Original in place | Whole bundle copied | Executable copied alone |
|---|---|---|---|
| 2.1.346 | not run | not a bundle | runs |
| 2.1.347 | runs | runs | killed by the system's signature check |
| 2.1.349 | runs | runs | killed by the system's signature check |
| 2.1.351 | runs | runs | killed by the system's signature check |

A driver that copied only the executable would fail every launch on a current macOS install.

### Actors

- DA1. Owner. Approves the runs, reads the smoke prompt for the chosen subject, and rules on anything the sealed text leaves open.
- DA2. Agent under test. The model inside Claude Code.
- DA3. Engine. `pql`, with its gateway, relay and trial store.
- DA4. Scorer. A dispatched agent that did not build the driver and scores the private half.

### Key Decisions

- DKD1. **`pql` copies the app bundle that holds the executable.** Governs DR3, DR4. (session-settled: user-approved — chosen over running the installed copy in place, which contradicts LS15 and needs steering 1.1 and conformance 1.4, and over staying on 2.1.346: current releases work and steering stays at 1.0.)
- DKD2. **The smoke covers the synthetic subject and the owner's chosen subject.** Governs DR8, DR9. (session-settled: user-approved — chosen over the synthetic subject alone and over one synthetic prompt: the harness limits and write flows are measured before phase 8 pays for trials.)
- DKD3. **The compatibility check comes before the driver is built.** Governs DR1. (session-settled: user-approved — chosen over finding out at the smoke run: the isolation proof reads undocumented fields, and a renamed one fails every launch.)
- DKD4. **Released builds accept live steering when the driver merges.** Governs DR6. The smoke run needs a released build, and no run starts without its own approval.
- DKD5. **Only the phase 6 follow-ups the driver touches are in scope.** Governs DR16.

### Requirements

**Compatibility check**

- DR1. Before the driver is built, the installed Claude Code's session report is checked against every field LS18 reads, in at most five starts with no prompt and no model call. Where that Claude Code is an app bundle, every start runs from a copy of the bundle, as a trial's does: a copy has so far been run with `--version` alone. The check:
  - starts Claude Code with LS16's flags and LS17's environment and fresh home, and passes only when every row of LS18's table holds, its required value included;
  - confirms against Claude Code's current documentation that LS15's managed-policy locations still hold, because a moved location would let a managed machine pass unrefused;
  - uses the same starts to see what Claude Code does when its helper exits and when `pql` stops it.
- DR2. The check's result is recorded in a dated public note that names the Claude Code version and says which rows held. The raw replies can hold account fields, so they stay outside the repository and are deleted once the note is written.

**The driver**

- DR3. The driver implements every rule the sealed text gives a live agent, for `claude-code`, the one live agent of steering 1.0:
  - launch and isolation: LS14 to LS19, LS24;
  - the transcript parser and its evidence: LS27 to LS30;
  - the stored process record, the Claude Code version and the `claude_code_other` disclosure: LS32, LS36;
  - the stated plan's `claude_code` and `credential` members: LS39;
  - the Claude credential's routing, masking and approval binding: LS23, LS44;
  - the model it starts, its stop kinds, recovery of a Claude Code process a crashed run left behind, and its refusal causes: LS5, LS31, LS33, LS37;
  - the 1.3 rules that name the agent: QL1, QL2, QL7, QL11, QL21, QL26, QL27 and QL59, and QL58's `live-agent` and `trial-timeout` seams.

  The list is a guide. The first sentence governs.
- DR4. When the resolved executable sits inside a macOS app bundle, `pql` copies the whole bundle and runs the copied executable. The plan states the installed executable's path and digest, and the launch record states the copy's, as LS15 and LS39 say.
  - An executable is inside a bundle when its resolved path is `<name>.app/Contents/MacOS/<file>` and `<name>.app/Contents/Info.plist` exists.
  - The copy keeps file modes and the links that stay inside the bundle. A bundle that cannot be copied is an engine fault: exit 70 before the nonce is consumed, with no refusal cause and no steering lines, and standard error names the reason. A link that leaves the bundle, or a file that is not a regular file, a directory or a link, is such a bundle.
  - The digest identifies the executable only, not the rest of the bundle, and the user guide says so.
  - Detection and copying are tested on Linux with a synthetic bundle-shaped directory. The macOS run shows only that the system accepts the copy.
- DR5. Dated entries in the steering 1.0 errata note record the owner's reading of LS15 with its evidence, and every departure DR7 makes from the corpus as sealed, with the owner's rulings of 2026-12-16.
- DR6. A released build runs a live scope that includes steering, and refuses one before the plan only for the causes the sealed specifications list. Its plan reads the subject's stored tool list and trials, which a released build does not do today.
- DR7. All 64 phase-7 cases of the steering corpus pass through the test entry in continuous integration on Linux, and the corpus runner skips no case. No sealed file changes.
  - The runner gains the fake Claude Code executable that `corpus-inputs.md` describes.
  - Cases 238, 239, 241, 243 and 244 need behaviour the sealed synthetic subject does not have: a second upstream call, an oversized error, or a session credential issued by its API. The runner supplies it from test code. A case that cannot run that way goes to the owner.
  - Cases 238 and 244 expect a credential to be masked that their subject files do not declare. The runner declares the response part that issues it in its temporary copy of the file, and the call's result in case 244 holds no credential. (Owner, 2026-12-16.)
  - 41 cases expect a stored transcript with the capture's fixed control request ids, while LS18 makes each id fresh and random. The runner first checks that every stored id has LS18's form, is used once and matches its request. It then puts the capture's id in its place, in the output only, and recomputes the transcript's digest and byte count. The same replacement applies to a tombstone's digest, computed from the transcript the step before left. (Owner, 2026-12-16.)
  - Case 115 expects 4,096 calls to be handled after LS30 says `pql` stops Claude Code at once. The engine follows LS30. The runner compares everything in the case's expected result except the call log, the cap-refusal count in the record and its scorecard line, and the store digest. An engine test covers the 4,096 bound, with calls still in flight at the stop. (Owner, 2026-12-16.)
  - Case 148 expects a build with no live agent. The runner gives it 1.3's `live-agent=none` seam, which exists for that state.
- DR20. Each rule `CASES.md` leaves to the live agent (LS15, LS16, LS17, LS23, LS37 and LS44) has an engine test that fails when the rule is broken, the managed-policy refusal and a copy changed before the run included.
- DR21. The driver leaves `pql`'s frozen macOS dependency list unchanged, because QL61 ties a change to evidence gathered before 1.3's seal. No new package enters `pql`, the list's order does not change, and neither does the import guard's forbidden list. If the driver cannot fit, the phase stops for the owner's ruling.

**The smoke runs**

- DR8. The first smoke run uses the synthetic subject and the fake API, with one read prompt and one write prompt at 16 declared trials each. Both prompts' tools reach the fake API through the relay, and the write tool is marked live-safe with `destructive` `false`, because LS4 forwards no other write tool in this scope. If no trial forwards a write, the write limits are reported as not observed and the owner rules on whether to run again.
- DR9. The second smoke run uses the owner's chosen subject with only read-only tools marked live-safe and one prompt at 16 declared trials. From the plan stated after DR22's setup run, the owner first approves the prompt, the tools the agent can call with their declared effects, and `subject_calls_max`, the most calls the run can make to the subject's API.
- DR22. Each smoke run follows one setup run on the same subject file, with `--steering-cap 0`. LS45 makes the first run record the subject's tool list and stop with `condition_changed` before any trial, and LS43 lets no trial start at a cap of `0`, so a setup run makes no model call. It starts the subject's server once, within the subject's declared `calls_per_start`. The owner approved one setup run for each subject on 2026-12-16. A setup run is not a smoke run.
- DR10. The two setup runs and the two smoke runs use the scope `steering` alone, so none of them runs a conformance check. The owner's approval of 2026-12-16 covers one run each of DR8 and DR9 on `claude-sonnet-5-5`: at most 63 trials in all, replacements included, and a cap of $15 for each run. LS43 charges a trial that reports no cost its worst case of $5.78, so a run survives one such trial and up to $3.44 of other charges. Any other run, a rerun after a defect or after `cap_reached` included, needs a new approval. The plan-only run behind each approval has the Claude credential set, so the approval is bound to it (LS44).
- DR11. Each smoke run uses a released build at a commit on `main` and the real Claude Code. The public record states its counts, reported cost and Claude Code version. For the chosen subject it gives figures for the run as a whole, and never its name, tool names, tool count, prompt, call arguments, results or any local path. Evidence shown to the owner from that run stays outside the repository.
- DR12. The smoke record compares the measured turns, wall time, call latency and result sizes, write calls included, with the limits of LS16, over every launched trial, errored ones included. Call latency comes from the timestamps in Claude Code's stream, so it includes Claude Code's own overhead and is reported as an upper bound. A limit no trial reached is reported as not contradicted in that many trials, with the largest value seen. Write figures come from the fake API on loopback, so latency of a real write is reported as not observed.
- DR13. The smoke record lists each item phase 6 left to the live agent as confirmed, contradicted or not observed, and says whether the evidence came from a trial or from DR1's starts. What counts as confirmed is written down before the first smoke run. An item that nothing reached does not keep the phase open. The items are:
  - how Claude Code treats each field the gateway serves;
  - helper restart and stop signalling;
  - the event shapes of `api_retry`, `model_service`, `usage_limit` and `transcript_unclassified`;
  - whether Claude Code forwards a call's arguments unchanged;
  - LS16's limits on the chosen subject.
- DR14. The phase stops for the owner's ruling when a live run contradicts the sealed text, when a trial ends at LS16's turn limit, dollar limit or timeout, or when an errored trial cannot be explained from its stored evidence. The engine does not work around it.

**Carried from phase 6**

- DR16. A run refused under QL59 with exit 70 after its plan is stated, as a changed Claude Code copy is, writes LS36's steering lines to its scorecard, as LS34 says. A QL59 refusal after recovery but before the plan writes recovery's lines. An engine fault, meaning an exit 70 that is neither a refusal of QL59's table nor a stop of LS31, still writes none.
- DR17. A scorer that did not build the driver scores the catalogued mistakes M66 to M70 against the merged driver. A survivor goes back to the builder as a rule id only. Each of the five is caught, or the owner accepts it by id.

**Documents**

- DR18. `docs/steering.md` tells a user how to run a live steering grade, and no longer says that released builds refuse one or that the specifications are drafts. `AGENTS.md` no longer calls them drafts either.
- DR19. The engine plan records phase 7's result and the smoke runs' figures.
- DR23. Before the phase closes, the owner decides whether the chosen subject's smoke transcripts are deleted with `pql steering delete-transcripts`. They hold results from a live account, and nothing else deletes them.

### Key Flows

- DF1. A live steering grade
  - **Trigger:** The owner runs `pql grade` in live mode with a scope that includes steering.
  - **Actors:** DA1, DA2, DA3
  - **Steps:** `pql` finds Claude Code and states the plan with its path, digest, version, counts and dollars. The owner approves it with a cap. `pql` copies Claude Code, checks the copy and runs the trials. Each launch proves isolation before its prompt is sent.
  - **Outcome:** The judge's verdict, a scorecard and an exit code, with every trial stored.
  - **Covered by:** DR3, DR4, DR6
- DF2. Phase 7 from start to close
  - **Trigger:** Planning is done.
  - **Actors:** DA1, DA3, DA4
  - **Steps:** The compatibility check passes. The driver lands with its 64 cases. The scorer reports on M66 to M70. The setup run and smoke run on the synthetic subject come next, then the same pair on the chosen subject.
  - **Outcome:** The smoke record and the closing documents are merged, or the phase is stopped with a question for the owner.
  - **Covered by:** DR1, DR7, DR8, DR9, DR14, DR17, DR19, DR22, DR23

```mermaid
flowchart TB
  A[Compatibility check, no model call] --> B{Every LS18 row holds?}
  B -->|no| S[Stop: owner rules]
  B -->|yes| C[Driver and 64 cases]
  C --> D[Score M66 to M70]
  D --> E[Setup run, then smoke 1: synthetic subject]
  E --> F{Sealed text holds?}
  F -->|no| S
  F -->|yes| G[Setup run, owner approves the plan, then smoke 2: chosen subject]
  G --> H{Sealed text holds?}
  H -->|no| S
  H -->|yes| I[Close phase 7]
```

### Acceptance Examples

- DAE1. **Covers DR4.** Given Claude Code 2.1.351 installed as an app bundle on macOS, when an approved run launches a trial, then the copied executable starts and the launch record names the copy.
- DAE2. **Covers DR4.** Given an approved run in progress, when the installed Claude Code is updated or removed, then the remaining trials still run from the copy.
- DAE3. **Covers DR3.** Given a copied executable whose bytes change between two launches, when the next launch is due, then no trial starts, the launch row is `launch_agent` and the run stops with `launch_failed`.
- DAE4. **Covers DR1, DR3.** Given a Claude Code release that renames a field LS18 reads, when a trial launches, then no prompt is sent, nothing is spent, and the run stops with `launch_failed`.
- DAE5. **Covers DR6.** Given a machine where `claude` is not on the `PATH`, when the owner asks for a live steering plan, then `pql` refuses with `agent_unavailable`, exit 2.
- DAE6. **Covers DR10.** Given a smoke run with a $15 cap, when the dollars already charged plus one trial's worst case of $5.78 exceed $15, then the next trial does not start and the run stops with `cap_reached`.
- DAE7. **Covers DR13.** Given smoke runs in which no usage limit, model-service error or retry occurs, when the phase closes, then the record lists those event shapes as not observed.
- DAE8. **Covers DR14.** Given a smoke trial that reads as `call_mismatch` because Claude Code forwarded a call with arguments that differ from its transcript, when the run ends, then the phase stops and the owner sees the evidence. A `call_mismatch` with a cause the sealed readings already state is explained in the record and does not stop the phase.
- DAE9. **Covers DR22.** Given a subject file with no stored tool list, when its setup run is approved with a cap of `0`, then the run stores the list and stops with `condition_changed`, no trial and no model call, and the next plan states the full `subject_calls_max`.
- DAE10. **Covers DR6, DR20.** Given a machine with a managed Claude Code settings file, when the owner asks for a live steering plan, then `pql` refuses with `agent_policy_managed`, exit 2, and issues no approval.
- DAE11. **Covers DR16.** Given an approved plan, when the copy's digest differs from the plan's before the nonce is consumed, then `pql` refuses with `copy_changed`, exit 70, and its scorecard holds the steering lines.
- DAE12. **Covers DR4.** Given a synthetic bundle holding a link to a file outside it, when an approved run copies the bundle, then the run ends with exit 70, no refusal cause and no trial, the nonce is not consumed, and standard error names the link.

### Success Criteria

- Each smoke run reaches the judge with every prompt's pool at 16 counted trials.
- Every errored smoke trial is explained from its stored evidence.
- For every smoke trial, someone who did not build the driver checks the recorded calls against Claude Code's raw stream and the gateway's journal, and for DR8 against the fake API's own request log.
- A smoke prompt that reads red does not fail the phase when that check holds. The smoke tests the engine, not the agent's choices.
- Phase 8 needs only prompts, approvals, a setup run and a run. Items left as not observed are handed to it as known risks.

### Scope Boundaries

**Deferred for later**

- Phase 8: the first real steering grade, its prompts and its budget of $50 for 5 prompts. DR9's prompt is not one of phase 8's, so its trials do not count towards that grade.
- A steering version that pins, or follows, a Claude Code release. It is written only if DR1 or DR14 leads the owner to ask for one.
- Phase 6 follow-ups the driver does not touch: splitting the `kits-1` CI shard, the `CopiedExecutables` comparison, stronger private cases, a public test for `writers_live`, and a doubled error message. Computing the worst case from LS42's rule instead of from fixed values waits for the steering version that adds a model: for the three models of the sealed price table, today's figures are already the rule's.
- Two open questions for the owner that no run in this phase reaches: the hand-built store in steering errata E-2, and the server-start choice in conformance 1.2 errata E-3.

**Outside this phase**

- The API-key credential, a live compare scope and replay of steering, which steering 1.0 excludes.
- Conformance checks the predecessor has and this engine lacks. They wait until phase 8 closes.

### Dependencies / Assumptions

- The Claude subscription credential is available to the check and the smoke runs, and its usage limits leave room for 63 trials.
- The chosen subject's file already runs live conformance grades. It needs the subject-file version that holds a `steering` object before DR9, and stays outside this repository.
- Dollar figures are estimates at public API prices. The expected cost is about $1.20 for DR8 and $0.85 for DR9, projected from the phase 6 probe.
- The chosen subject's API calls in DR9 are paid for by the owner's account with that service. The plan stated after the setup run gives their maximum.
- Not yet tested: that macOS refuses a copied bundle whose `Info.plist` or signature files changed after the copy. DR1's check tests it with `--version`, which starts no session and is not one of its five starts.
- Evidence for DR4 needs macOS, so it comes from a run on the owner's machine, stated as `AGENTS.md` requires.

### Outstanding Questions

**Deferred to Planning**

- Whether the driver takes over code from `internal/steeringprobe`, which the import guard bars `cmd/` from importing, and whether that package stays once the driver exists.
- Where the driver's code lives, given DR21.
- How the fake API is served for DR8, since today only Go tests start it, and which synthetic form gives both prompts a tool that reaches it.
- Whether the scorer also reruns the 47 private cases against the merged driver.

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §5: phase 7's scope and done-when, and the `claude_code` member the driver must fill in.
- `docs/specs/steering-collection-1.0/harness.md` (LS14 to LS26) and `plan-and-cost.md` (LS37 to LS45): the driver's rules.
- `docs/specs/steering-collection-1.0/CASES.md`, "Driver and parser cases, run from phase 7", and `corpus-inputs.md`: the 64 cases and the fake Claude Code executable they need. No such executable exists in the corpus runner yet.
- `docs/specs/steering-collection-1.0/readings.md` §18: the stated limits, the unpinned Claude Code version among them.
- `docs/spikes/2026-12-12-steering-probe.md`: the measured costs and limits, and the checks left to the smoke run.
- `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md` U16, KTD16 and KTD18: the work phase 6 moved here.
- Seams in the engine: `internal/agent/agent.go`, `cmd/pql/steering_run.go`, `cmd/pql/live_front.go`, `internal/plan/stated_steering.go` and `internal/corpusrunner/steering_walking_test.go`.
