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

Product ids in this plan carry a `D` prefix (DR, DKD, DA, DF, DAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective.** The owner can run a steering grade with the real Claude Code and get a scorecard from it, within a trial count and dollar cap they approved. Phase 8's first real steering grade can then start with no known engine work left.
- **Means.** The Claude Code driver behind the agent interface, which is slice k of the engine plan's phase 7 (KTD1), proved first by the 64 sealed driver cases and then by two capped smoke runs.
- **Product authority.** Steering collection specification 1.0 and conformance collection specification 1.3 are sealed and decide the driver's behaviour. The owner rules on any input they leave open and approves the count and cap of every paid run. Phase 8's grade and its prompts are not active scope.
- **Execution profile.** Six pull requests in the order of KTD18. The lead session plans, reviews and runs the live steps. Coding agents build the units, and the scorer and the comparison script's author build none of the driver. Merging follows the owner's standing approval for reviewed pull requests with green checks. Paid runs and anything that changes a sealed text do not.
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
- DR5. Dated entries in the steering 1.0 errata note record, with the owner's rulings of 2026-12-16:
  - the owner's reading of LS15 with its evidence;
  - every departure DR7 makes from the corpus as sealed;
  - that the helper also receives the name of the declared credential variable, never its value, which LS16's list of its arguments leaves out;
  - that a cost inside a `result` event `pql` cannot classify counts as not reported, as case 111 expects, where LS29 read alone would charge it;
  - that the transcript's `stdin` channel holds one line with the prompt's text and none of `pql`'s control requests, as the cases expect, where `json-shapes.md` §22 read alone would store both.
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

  Note (2026-12-20, owner): a fourth class, **not measurable**, applies to an item nothing `pql` stores can show either way. Such an item is named before the runs and is never reported as confirmed; the smoke criteria note (`docs/spikes/2026-12-19-steering-smoke.md`) defines it, and the results record (`docs/spikes/2026-12-20-steering-smoke-results.md`) uses it.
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

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §5: phase 7's scope and done-when, and the `claude_code` member the driver must fill in.
- `docs/specs/steering-collection-1.0/harness.md` (LS14 to LS26) and `plan-and-cost.md` (LS37 to LS45): the driver's rules.
- `docs/specs/steering-collection-1.0/CASES.md`, "Driver and parser cases, run from phase 7", and `corpus-inputs.md`: the 64 cases and the fake Claude Code executable they need. No such executable exists in the corpus runner yet.
- `docs/specs/steering-collection-1.0/readings.md` §18: the stated limits, the unpinned Claude Code version among them.
- `docs/spikes/2026-12-12-steering-probe.md`: the measured costs and limits, and the checks left to the smoke run.
- `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md` U16, KTD16 and KTD18: the work phase 6 moved here.
- Seams in the engine: `internal/agent/agent.go`, `cmd/pql/steering_run.go`, `cmd/pql/live_front.go`, `internal/plan/stated_steering.go` and `internal/corpusrunner/steering_walking_test.go`.

---

## Planning Contract

**Product Contract preservation.** Changed: DR5 now names three readings the owner settled during planning on 2026-12-16. The questions deferred to planning are answered by KTD1, KTD13, KTD16 and KTD17. No other requirement changed.

The design was chosen in a bake-off of three. Its reasons, measurements and rejected options are in `docs/agent-reviews/2026-12-16-phase7-live-claude-code-driver-bakeoff.md`.

### Key Technical Decisions

**Structure**

- KTD1. **The driver is split across three packages `pql` already has.** (session-settled: user-approved — chosen over a second live trial loop and over a new package: one loop cannot drift from itself, and DR21 bars a new package.)
  - `internal/steering` holds the rules with no I/O: LS16's arguments, LS17's environment, LS18's proof and the stream parser.
  - `internal/throwaway` holds file work: finding the executable, the managed-policy check, the bundle copy and each trial's directories. It takes the user name as a parameter, because importing `os/user` there reorders the frozen list.
  - `internal/unconfined` holds the process and implements `agent.Agent` and `agent.CredentialScanner`.
  - `cmd/pql` only connects them.
- KTD2. **One locked trial log owns a trial's end.** It holds the phase, the end kind, the cost, the transcript and the single entry through which anything asks for a stop. The end and the cost are set once. Later evidence can add a run-level row, such as a Claude credential in late output, but never changes either. Today a late error rewrites both (`cmd/pql/steering_run.go`, `steeringTrialError`).
- KTD3. **The gateway asks the trial log before it forwards a call and before it returns a result.** (session-settled: user-approved — chosen over taking events as they arrive: in the two-process model that forwarded 379 of 400 calls the trial should have stopped, and this rule forwarded none.)
  - On arrival, before the journal entry is written, the driver drains what Claude Code has already written on both channels and parses it. A trial that has ended for any reason withholds the call: no entry, no count, no forwarding.
  - On completion, the driver scans the arguments and the result and adds the journal line to the transcript. If that stops the trial, the result is not returned.
  - The drain ends at the bytes waiting when the call arrived, plus the rest of one line. It waits for that line's ending for one short fixed time, then scans the partial bytes and forwards the call.
- KTD4. **One reader owns each pipe, and one owner ends the process.** Drain requests go to the reader, because a second reader blocks behind the first and a read with a past deadline returns nothing. A stop request only records evidence and signals the owner, which sends TERM, waits 2 seconds, sends KILL and reaps. It can be called many times and never waits for the reader. After the stop, output is still scanned but not stored, within the bounded drain `internal/unconfined/process.go` already uses.
- KTD5. **A call in progress when a trial stops finishes within its own 30-second bound.** (session-settled: user-approved — chosen over cutting it off: a write is not left half done.) Its journal line follows the stopping line in the transcript. An interrupt still cuts the call off, as today.

**Launch**

- KTD6. **The Claude credential has its own masker and its own path.** The driver and the trial store use that masker, and the gateway never holds it. The credential joins the approval bindings after the subject's own checks and never joins the bindings that reach the subject or the relay. Issue, verify and consume receive the same binding.
- KTD7. **The process is recorded before anything is written to its standard input.** It goes first to the workspace's group record, then to the trial's `process.json`. If either write fails, the driver stops the group and the run exits 70. LS24's 30 seconds start when the process starts, not before the executable is digested.
- KTD8. **One function names the launch row.** It takes all the launch's evidence and returns the first row in LS30's table order. Immediately before the prompt-sent mark, the driver drains the output once more and checks that Claude Code is still running.
- KTD9. **Standard input closes after the prompt.** The phase 6 probe did this on 2.1.346 and the documentation neither supports nor forbids it. If smoke 1 shows calls cut short, the phase stops under DR14 and the fix keeps it open until the result.

**Corpus**

- KTD10. **The fake Claude Code runs from a synthetic app bundle.** (session-settled: user-approved — chosen over a bare executable: every case then exercises bundle detection and copying.) A resource file in the bundle tells it which capture to replay, because LS16 and LS17 leave no argument or variable for that. The arguments and environment it accepts are written from the specification, never taken from the renderer.
- KTD11. **The five special cases build the sealed subject through Go's build overlay.** A new helper in `internal/formtest/suitebuild` adds one runner-owned file to the build without touching `testdata/live-subject`. The sealed sources' digest check still runs, and the build-boundary guard already allows that package. A trial build during planning compiled and returned a raw protocol error the sealed form cannot produce. This replaces the bake-off's temporary source copy, which the build helper refuses.
- KTD12. **Case 148's seam lands with the first live cases.** The corpus runs on the scripted test build, so that build accepts the live agent one pull request before released builds do.

**Evidence**

- KTD13. **DR1's check is an opt-in test in `cmd/pql` that uses production code.** (session-settled: user-approved — chosen over keeping it in `internal/steeringprobe`: the import guard bars `cmd/` from that package.) It reports every row, counts its starts in a file and refuses a sixth. It stays after the phase for a rerun under a new approval. No probe code is promoted, and the probe package is deleted at the close.
- KTD14. **Where a sealed rule and a sealed case differ, the driver follows the case and the errata records it.** Governed by DR5. (session-settled: user-approved — chosen over the literal rule text: the cases pass as sealed.)
  - Case 111: a cost inside a `result` event `pql` cannot classify counts as not reported, so the trial is charged its worst case.
  - The transcript's `stdin` channel holds one line with the prompt's text, and none of `pql`'s control requests.
- KTD15. **Three notices go to standard error, and no sealed output changes.** (session-settled: user-approved — chosen over leaving them to the guide.)
  - Beside the approval string: the cap, the worst case and `subject_calls_max`, because the string itself shows `0:0` for the scope `steering`.
  - When a plan is stated without the Claude credential set: the approval will accept any Claude credential.
  - When a first run stops with `condition_changed` after storing the tool list: the setup succeeded, and the next step is a new plan.
- KTD16. **The smoke API is a small test program around `fakeapi.New`.** It listens on a free loopback port and stays up across the setup run and the smoke run, because the port is part of the subject file. Someone who did not build the driver writes the comparison script, which uses no engine code.
- KTD17. **The scorer also reruns the 47 private cases.** (session-settled: user-approved — chosen over scoring M66 to M70 alone: the trial loop those cases cover is changed in this phase.)

**Delivery**

- KTD18. **The work ships as six pull requests in the bake-off's order.** (session-settled: user-approved — chosen over one driver pull request: the compatibility check can end the phase before the driver exists, and the loop change is judged against unchanged phase 6 cases.) Two items move earlier than the bake-off placed them: case 148's seam (KTD12) and LS37's two agent refusals, which land with the code that looks for Claude Code.

### High-Level Technical Design

The diagrams show intended shape and order. They do not fix names or signatures.

**Components and the two credentials.**

```mermaid
flowchart TB
  subgraph pql
    W[cmd/pql trial loop]
    L[Trial log]
    D[Driver: internal/unconfined]
    P[Rules and parser: internal/steering]
    T[Copy and directories: internal/throwaway]
    G[Gateway]
    S[Trial store]
  end
  C[Claude Code copy]
  H[Gateway helper]
  R[pql-relay]
  X[Subject server]
  A[Subject API]
  W --> D
  D --> P
  D --> T
  D -->|arguments, environment, Claude credential| C
  C -->|stream and standard error| D
  D --> L
  C --> H
  H -->|socket| G
  G -->|arrival and completion| L
  G --> X
  X --> R
  R -->|subject credential| A
  L --> S
```

The Claude credential reaches the driver, the Claude Code copy and the store's masker only. The helper learns the variable's name, never its value.

**One trial.**

```mermaid
sequenceDiagram
  participant W as Trial loop
  participant D as Driver
  participant C as Claude Code
  participant G as Gateway
  participant X as Subject
  W->>D: launch
  D->>D: digest the copy
  D->>C: start
  D->>W: process recorded
  C->>G: helper hello
  D->>C: initialize, mcp_status, get_context_usage
  C-->>D: replies
  D->>D: LS18 proof, drain, still running?
  W->>W: store the prompt-sent mark
  D->>C: prompt, then close standard input
  C-->>D: assistant line with a tool call
  C->>G: the call
  G->>D: arrival
  D->>D: drain and parse waiting output
  alt trial still open
    G->>X: forward
    X-->>G: result
    G->>D: completion, scan, journal line
    G-->>C: result
  else trial has ended
    G-->>D: withhold, no journal entry
  end
  C-->>D: result event
  D->>C: TERM, 2 seconds, KILL
  W->>W: pair calls, store transcript and record
```

**A trial's phases.** `Ended` is entered once.

```mermaid
stateDiagram-v2
  [*] --> Launching
  Launching --> Started: process recorded
  Started --> Proved: hello and LS18 hold
  Proved --> Marked: still running, mark stored
  Marked --> Running: prompt written
  Launching --> LaunchFailed
  Started --> LaunchFailed
  Proved --> LaunchFailed
  Marked --> Ended: prompt write fails
  Running --> Ended: result, timeout, exit, stop row or interrupt
  Ended --> Stored: group gone, output scanned
  LaunchFailed --> [*]
  Stored --> [*]
```

**Before any trial.** LS37 and QL59 fix the order.

```mermaid
flowchart TB
  A[Live scope with steering] --> B{Model priced?}
  B -->|no| R2[Refuse, exit 2]
  B -->|yes| C{Managed policy found?}
  C -->|yes| R2
  C -->|no| D{Claude Code usable?}
  D -->|no| R2
  D -->|yes| E{Credential set, for a grade?}
  E -->|no| R2
  E -->|yes| F[State the plan, check the approval]
  F --> G{Bundle copied?}
  G -->|no| X[Exit 70, no cause, no steering lines]
  G -->|yes| H{Digest as planned?}
  H -->|no| Y[copy_changed, exit 70, steering lines]
  H -->|yes| I[Consume the nonce and run]
```

**Which build runs which agent.**

| Build | Agent named | `live-agent=none` seam | Live scope with steering |
|---|---|---|---|
| released, until PR4 | none | not available | refused, `mode_usage` |
| released, from PR4 | none | not available | `claude-code` |
| scripted, from PR3 | none | absent | `claude-code` |
| scripted | none | given | refused, `mode_usage` (case 148) |
| scripted | `scripted` | either | the scripted agent, as in phase 6 |

### Conventions that fail the gate if missed

- `pql`'s macOS dependency list is compared byte for byte, order included. A new import must already come before its importer in `internal/importguard/testdata/pql-darwin-deps.txt`. `os/exec` is not used.
- Every test file that starts a process has a reviewed digest in `internal/importguard/pr16_safety_test.go`. Adding or editing one needs a new digest.
- Production source may not contain the word "sentinel" (`internal/importguard/pr18_test.go`).
- File calls such as `os.Open` and `os.Remove` stay in `internal/throwaway` and the other packages its guard names.
- A child process's environment is built from nothing, each key once, and never added to `pql`'s own.
- A macOS group kill can return a permission error for a group that has already exited. Reuse the handling in `internal/throwaway/groups.go`.

### Assumptions

- A copied bundle can run a full session. Only `--version` has been shown. U5 settles it before the trial loop changes or the Claude Code process is built.
- Claude Code writes a tool call's line before it sends the call, as the phase 6 captures suggest. If it does not, the transcript still records the order `pql` saw. Smoke 1 reports it.
- The synthetic bundle needs no signature on Linux. Running the corpus on macOS may need an ad hoc one.

### System-Wide Impact

- **Spending.** From PR4, a released `pql` can spend money on a model. The approval, the cap and the worst-case charge already exist and are not changed.
- **Phase 6 behaviour.** The scripted agent uses the changed trial loop. Its cases must pass with no edit to a case or an expected file.
- **The user's Claude Code.** `pql` reads the installed copy and never writes to it. Each run copies about 315 MB, once, and removes it with the workspace.
- **Interface.** `--agent` with no value means `claude-code` for a live steering scope. `mode_usage` no longer occurs for one in a released build.

### Risks

| Risk | Found by | Response |
|---|---|---|
| A copied bundle cannot run a session, or an LS18 field was renamed | U5, at no model cost | Stop; the owner rules |
| The trial-loop change alters phase 6 behaviour | PR2's unchanged cases | Fix inside PR2 |
| Claude Code restarts its helper in normal use | U5 when idle, smoke 1 on a call | Trials error as `gateway_failure`; the owner rules |
| A descendant keeps a pipe open or survives the stop | U10's tests | Bounded drain; a survivor is named in the guide |
| `pql` dies between the process start and its record | Not tested; a few system calls wide | Accepted. The process has no prompt and loses its input |
| `corpus-3` runs out of time | CI timing in PR3 | It takes 8 of 60 minutes today. Cases 118, 226 and 228 add about 3 minutes of waiting. Split the shard only if it passes 45 |
| Claude Code updates itself between U5 and the smoke runs | U22's checklist | The smoke runs use the bundle U5 checked, kept outside the repository |
| One failed launch uses up a smoke approval | The setup run's checklist (U22) | Check the credential, version and disk space first. A rerun needs a new approval (DR10) |

### Considered and not built

- Naming the changed field on `approval_mismatch`, and the exact reason on `agent_unavailable`. The guide lists the causes. Reconsider if the owner meets either without being able to tell why.
- Removing `/tmp/pql-gateway-*` directories a killed run leaves. They are empty or hold one socket. Reconsider if they collect.
- Refusing a credential that carries organisation-delivered settings. The sealed text already states this limit (LS15, `readings.md` §18), and no file or report shows them before a launch. U5 records whether one appears afterwards.

---

## Implementation Units

| U-ID | Title | Files touched | Depends on |
|---|---|---|---|
| U1 | What macOS accepts in an altered bundle copy | `docs/spikes/` | none |
| U2 | Launch rules and isolation proof | `internal/steering/` | none |
| U3 | Finding and copying Claude Code | `internal/throwaway/` | none |
| U4 | Compatibility check | `cmd/pql/` (test only) | U2, U3 |
| U5 | Run the check and record it | `docs/spikes/` | U1, U4 |
| U6 | One description of the agent in the trial loop | `cmd/pql/`, `internal/plan/` | PR1 merged |
| U7 | Trial log, launch rows and stop | `internal/steering/`, `cmd/pql/` | U6 |
| U8 | Gateway callbacks | `internal/gateway/`, `cmd/pql/` | U7 |
| U9 | Stream parser | `internal/steering/` | U7 |
| U10 | Claude Code process | `internal/unconfined/`, `internal/throwaway/`, `internal/agent/` | U2, U3, U8, U9 |
| U11 | Claude credential | `internal/grade/`, `internal/store/`, `cmd/pql/` | U10 |
| U12 | Plan, refusals and stored fields | `internal/grade/`, `internal/plan/`, `cmd/pql/` | U3, U10, U11 |
| U13 | Fake Claude Code | `internal/corpusrunner/testdata/`, `cmd/pql/` | U2 |
| U14 | Cases that need no special subject | `internal/corpusrunner/`, `scripts/` | U12, U13 |
| U15 | The five special-subject cases | `internal/formtest/suitebuild/`, `internal/corpusrunner/` | U14 |
| U16 | Released build accepts live steering | `cmd/pql/`, `internal/grade/` | U15 |
| U17 | Steering lines on an exit-70 refusal | `internal/grade/` | U12 |
| U18 | Notices on standard error | `internal/grade/`, `cmd/pql/` | U16 |
| U19 | Errata and user documents | `docs/`, `README.md`, `AGENTS.md` | U16, U17, U18 |
| U20 | Private scoring | outside the repository | PR4 merged |
| U21 | Smoke API and comparison script | `testdata/`, `scripts/` | U16 |
| U22 | Smoke criteria and checklist | `docs/spikes/` | U5 |
| U23 | Smoke 1, synthetic subject | `docs/spikes/` | PR5 merged |
| U24 | Smoke 2, chosen subject | `docs/spikes/` | U23 |
| U25 | Close the phase | `docs/plans/`, `internal/steeringprobe/`, `gate.sh`, `.github/` | U24 |

### PR1: launch rules, bundle copy and the compatibility check

Waits on: nothing.

### U1. What macOS accepts in an altered bundle copy

**Goal:** Record whether macOS still starts a copied bundle after its `Info.plist`, its signature files or its executable change.

**Requirements:** DR1, DR4.

**Dependencies:** none.

**Files:** create `docs/spikes/2026-12-17-claude-code-compatibility.md`, dated for the day it runs.

**Approach:** Run `--version` on an unaltered copy and on one copy per altered file. No session starts, so none counts against DR1's five.

**Test expectation:** none -- this is a measurement with no code.

**Verification:** The note states, for each alteration, whether the copy ran or was killed, with the macOS and Claude Code versions.

### U2. Launch rules and isolation proof

**Goal:** Produce LS16's arguments and LS17's environment, and judge LS18's replies row by row.

**Requirements:** DR3, DR20; KTD1.

**Dependencies:** none.

**Files:** create `internal/steering/launch.go`, `internal/steering/isolation.go` and their tests.

**Approach:**
1. Render from the sealed profile object and a set of values. Return an error for a missing value, never an empty argument.
2. Evaluate every row and return them all, so the check can report each one.
3. Compare the 95% token share in whole numbers.

**Patterns to follow:** `internal/steering/profile.go` for pure, strict parsing.

**Test scenarios:**
- A passing set of replies passes. For each row of LS18's table, one edit to that set fails that row and no other.
- `mcp_tools` tokens at exactly 95% of the sum pass, and one token fewer fails.
- `mcpInstructions` must be empty when the served list has no instructions, and may hold only `service` entries when it has.
- An extra, missing or duplicated served tool name fails the `mcpServers` row.
- The arguments and environment equal tables written in the test from LS16 and LS17, order included.
- `ANTHROPIC_API_KEY` is never in the environment, even when it is set for `pql`.

**Verification:** Breaking any one row, argument or variable fails a test that names it.

### U3. Finding and copying Claude Code

**Goal:** Resolve `claude` as LS15 says, detect managed policy, and copy the executable or its whole bundle.

**Requirements:** DR4, DR20; DAE12; DKD1; KTD1.

**Dependencies:** none.

**Files:** create `internal/throwaway/claude_find.go`, `internal/throwaway/claude_policy.go`, `internal/throwaway/claude_bundle.go` and their tests. The existing `internal/throwaway/live.go` copy still describes the executable.

**Approach:**
1. Walk `PATH` by hand, resolve links, and require a regular executable file that does not begin with `#!`.
2. Read LS15's policy locations under a root a test can replace.
3. Walk the bundle through a rooted directory handle. Return a distinct error that names the entry DR4 rejects. A link with an absolute target counts as leaving the bundle, even when it points inside the installed one, because the copy would then run the installed files.

**Patterns to follow:** `LiveCopy` and its `Changed` check in `internal/throwaway/live.go`.

**Test scenarios:**
- A missing, non-executable, directory or `#!` `claude` is rejected, and a link to a native file resolves.
- Each managed-policy path on macOS and Linux is found under the test root. A dotfile and a `.txt` file in `managed-settings.d` are not.
- A bundle with an inner link keeps modes and the link.
- **Covers DAE12's error text; U12 covers the rest.** A link that leaves the bundle fails with an error naming the link. A named pipe and an absolute link into the installed bundle fail the same way.
- A file laid out like a bundle but with no `Info.plist` is copied alone.
- A source file swapped for a link during the copy is not followed.

**Verification:** The tests pass on Linux with a synthetic bundle, breaking any one LS15 rule fails a test that names it, and the dependency list is unchanged.

### U4. Compatibility check

**Goal:** Run the real Claude Code through the launch and proof with no prompt.

**Requirements:** DR1, DR21; DKD3; KTD13.

**Dependencies:** U2, U3.

**Files:** create `cmd/pql/claude_compat_test.go`; change `gate.sh`, `internal/importguard/gate_test.go` and `internal/importguard/pr16_safety_test.go`.

**Approach:**
1. Skip unless one environment variable opts in. The gate clears that variable and confirms it is gone at the top of `gate.sh`, before any step, because this test runs in every `go test` step and not in one of its own.
2. Use U2's renderer and proof, U3's copy, the real helper and the gateway's listener with the synthetic subject's tool list.
3. Write the start count before each start.
4. Report each row, the exit status, the time from TERM to exit, what closing standard input does with no prompt, and whether the fresh configuration directory gained a `remote-settings.json`.
5. Write raw replies only to a directory the owner names outside the repository.

**Execution note:** Prove the check offline first, against a small stand-in executable, so no real start is spent on a harness fault.

**Test scenarios:**
- Without the variable the test skips and starts nothing.
- With a counter file at five it refuses before starting a process.
- Against the stand-in, a reply with one changed field reports that row as failed and the others as held.
- A stand-in that ignores TERM is killed after 2 seconds and reported as such.

**Verification:** The offline run reports every row. No test log holds a credential value.

### U5. Run the check and record it

**Goal:** Settle whether a copied bundle runs a full session on the installed version.

**Requirements:** DR1, DR2; DAE4.

**Dependencies:** U1, U4.

**Files:** complete U1's note.

**Approach:**
1. Start 1: full proof, then close standard input.
2. Start 2: kill the helper while idle. A restart on the next tool call cannot be seen without a prompt, so smoke 1 covers it.
3. Start 3: TERM after the proof. Two starts stay spare.
4. Check LS15's policy locations against the current documentation.
5. Record organisation-delivered settings as the limit the sealed text already states, with what the starts showed.
6. Keep one copy of the checked bundle outside the repository and record its version and executable digest. The smoke runs use it.

**Test expectation:** none -- this is an approved live check with no prompt.

**Verification:** The note lists every row and the exact commit, macOS build and command. The raw replies are deleted. **If any row fails, the phase stops here for the owner.**

### PR2: the trial loop

This group is separate because the owner chose the bake-off's order (KTD18): the loop change is judged against phase 6's unchanged cases.

Waits on: PR1, needed before this group can start, because a failed check ends the phase.

### U6. One description of the agent in the trial loop

**Goal:** The shared loop reads the agent's tier, sampling, version, copy and build identity from one description instead of assuming the scripted agent.

**Requirements:** DR3; KTD1.

**Dependencies:** PR1 merged.

**Files:** `cmd/pql/steering_run.go`, `cmd/pql/steering_trial.go`, `internal/plan/stated_steering.go` and their tests.

**Approach:**
1. Replace the literal tier and sampling values in the loop and the stated plan.
2. Send the helper's real build identity (`gatewaywire.BuildIdentity`) for any agent whose helper is a real process.
3. Move the transcript rebuilt from the script, unchanged, into a function only the scripted agent uses.

**Execution note:** Run the phase 6 cases before the first edit and after each step.

**Test scenarios:**
- Every phase 6 steering case passes with no change to a case or an expected file.
- A description with tier `live` gives `live` in the plan, the pool choice and the stored record.
- A helper hello with the real build identity is accepted, and one with `"pql"` is refused.

**Verification:** The diff touches no file under `docs/specs/`.

### U7. Trial log, launch rows and stop

**Goal:** A trial ends once, with one end kind and one cost, whatever arrives later.

**Requirements:** DR3; KTD2, KTD4, KTD8.

**Dependencies:** U6.

**Files:** create `internal/steering/trial_log.go`, `internal/steering/launch_row.go` and their tests; change `internal/steering/decision.go`, `cmd/pql/steering_run.go`, `cmd/pql/steering_trial.go`, `cmd/pql/steering_decision.go`.

**Approach:**
1. Put the state machine in `internal/steering` with no I/O. The scripted agent uses it too.
2. Route interrupts, the request bound, gateway errors and relay faults through the one stop entry.
3. Record for each row whether its evidence came before or after the end. Today six rows share one flag, `record_bound` is always taken as before the end, and `cmd/pql/steering_decision.go` sets fixed values.
4. Do not call the agent's stop while holding the lock its output callback takes.

**Test scenarios:**
- After a `result`, each of these leaves the end and the cost unchanged: a gateway error, a second helper, a relay fault, an interrupt, the request bound and a failed write.
- A Claude credential seen after the end adds its run row and changes nothing else.
- A row seen before the end and another seen after it keep their own timing, for each pair of rows that shared the flag.
- An upstream report read after a `result` that passes the 4,096 bound gives `record_bound` and keeps the end `result`, as `json-shapes.md` §20 says.
- A failed prompt write ends the trial as `no_result`, charged the worst case.
- For every pair of launch failures, the row returned is the earlier one in LS30's table.
- Two stops at the same moment signal once, under the race detector.

**Verification:** The phase 6 cases pass unchanged.

### U8. Gateway callbacks

**Goal:** The trial log decides whether a call is forwarded and whether its result is returned.

**Requirements:** DR3; KTD3, KTD5.

**Dependencies:** U7.

**Files:** `internal/gateway/server.go`, `internal/gateway/gateway.go`, `cmd/pql/steering_gateway.go`, `cmd/pql/steering_trial.go` and their tests.

**Approach:**
1. Put the arrival callback in `respond`, before the call is journaled or counted. Put the completion callback there too, after the result is final. The deferred record in `call` is too early for it.
2. A withheld call returns its own error type, which the trial loop does not report as a gateway fault.
3. Report a second helper before closing its socket.
4. Stop the trial when the relay client reports a fault, not at the next call.

**Patterns to follow:** how `cmd/pql/steering_gateway.go` already passes the gateway a window callback.

**Test scenarios:**
- A call withheld on arrival leaves no journal entry, no count and no request at the subject.
- Two calls are queued and the first result stops the trial. The second is withheld.
- A call that arrives during the 2-second grace after TERM is withheld.
- A completion that stops the trial keeps the entry as `forwarded` and returns nothing to the agent.
- A call in progress at a stop finishes, and its line follows the stopping line.
- A second helper's evidence is recorded before its socket closes.
- A relay that dies between calls stops the trial at once.

**Verification:** The phase 6 cases pass unchanged, and the gateway tests pass repeatedly under the race detector.

### PR3: the driver, behind the released build's refusal

This group is separate because the owner chose the bake-off's order (KTD18): the driver and its cases land while a released build still refuses a live steering scope.

Waits on: PR2, needed before this group can start, because the driver uses its trial log and callbacks.

### U9. Stream parser

**Goal:** Turn Claude Code's output lines into calls, messages, evidence, an end and a cost.

**Requirements:** DR3; KTD14.

**Dependencies:** U7.

**Files:** create `internal/steering/stream.go` and its test.

**Approach:**
1. Take one line at a time and return the first row that stops the trial.
2. Keep cost as an exact decimal, never a float.
3. Decide `api_retry` and `call_mismatch` only at the end, as LS30 says.

**Test scenarios:**
- Each sealed capture gives the calls, end, cost and rows its case expects.
- One edited line per LS27 to LS30 rule gives that rule's row, beside an unedited control.
- Case 111's line gives `transcript_unclassified`, no reported cost and the worst-case charge.
- An assistant message split over several lines with one id counts as one message.
- 4,096 calls are kept, and the next one gives `record_bound`.
- 64 MiB of stream is kept, and the line that crosses it is dropped with `transcript_truncated`.
- A negative, string or boolean cost is unclassified.

**Verification:** Expected values come from the specification or the sealed cases, and each rule has a mutant that fails.

### U10. Claude Code process

**Goal:** Start, prove, prompt, read and stop one Claude Code process for each trial.

**Requirements:** DR3, DR4, DR20, DR21; DAE1, DAE2, DAE3, DAE4; KTD3, KTD4, KTD5, KTD7, KTD8, KTD9.

**Dependencies:** U2, U3, U8, U9.

**Files:** create `internal/unconfined/claude.go`, `internal/unconfined/claude_reader.go`, `internal/throwaway/claude_trial.go` and their tests; change `internal/agent/agent.go`, `cmd/pql/steering_run.go` and `cmd/pql/claude_compat_test.go`.

**Approach:**
1. Make each trial's `home`, `config` and `work` fresh, and check the ancestors of `work` for instruction files.
2. Digest the copy, start it, record it, then run LS24's steps in order.
3. Scan whole lines for the credential, plus enough of a partial line to catch a value split across reads. Bound standard error in memory and keep scanning past the bound.
4. After `result`, stop the group without waiting for an exit. On an exit or a timeout, read the pipe to its end before choosing the end kind.
5. Remove the trial's directories after its transcript is written, and on every error path.
6. Move U4's check onto this launch path.

**Execution note:** Build the test process first. It must be able to exit, hang, flood, ignore TERM and leave a child holding the pipe.

**Patterns to follow:** `Launcher.StartInDirectory` in `internal/unconfined/unconfined.go`, the bounded drain in `internal/unconfined/process.go`, and `RecordGroup` in `internal/throwaway/groups.go`.

**Test scenarios:**
- **Covers DAE3.** The copy's bytes change between two launches. The second gives `launch_agent` and starts nothing.
- **Covers DAE2.** The installed file is removed after the first trial. The next trial starts from the copy.
- **Covers DAE4.** A renamed report field gives `launch_isolation`, and no prompt is written.
- An exit before the hello, during the control exchange and just before the mark each gives `launch_agent` and no charge.
- `mcp_status` reporting `failed` ends the polling at once.
- A line that both stops the trial and calls a tool, then the call itself: the subject receives nothing.
- A line written in two pieces around the call is parsed whole before the call is forwarded.
- A `result` already in the pipe when the process exits is used.
- A process that ignores TERM is killed after 2 seconds and leaves no member of its group.
- A child that keeps the pipe open does not hold the trial past the bounded drain.
- A credential split across two reads is found, on each channel.
- A process record that cannot be written stops the group and exits 70.
- `pql` killed at each point of a trial: the next run recovers it as LS33 says, stops the orphan, and leaves an unrelated process with a reused id alone.

**Verification:** The tests pass repeatedly under the race detector on Linux, and once on the owner's macOS machine.

### U11. Claude credential

**Goal:** The Claude credential reaches Claude Code and nothing else.

**Requirements:** DR3, DR20; KTD6.

**Dependencies:** U10.

**Files:** `internal/grade/grade.go`, `internal/grade/live_front.go`, `internal/livemask/recording_field.go`, `internal/store/trials.go`, `internal/store/approvals.go`, `cmd/pql/steering_run.go`, `internal/gateway/journal_arguments_test.go` and the tests beside each.

**Approach:**
1. Create a second masker that holds the Claude credential only. The store and the terminal output apply both maskers. The gateway and the relay keep the subject's, which goes on learning the credentials the API issues and each trial's helper token.
2. Mask stored text and call arguments with asterisks, as QL23 asks outside a recording set. Keep the spans the store's scan needs. The store writes `pqlmasked` and a number today.
3. Keep the credential out of the copy that fills the subject's bindings, the synthetic-value check and the recording check.

**Test scenarios:**
- The value appears in none of: the subject's environment, the relay's configuration and exchanges, the helper's environment, the store, the scorecard and both output streams.
- The value in a tool result gives `claude_credential_seen`, not `subject_credential_seen`.
- Every full form QL23 lists is masked in a stored file with asterisks of the same length, and a partial run is not.
- A credential the API issued during the run and a trial's helper token are masked in the stored transcript and in the arguments' digest.
- The four plan and grade combinations of set, changed, unset and empty give LS44's results.
- A run against a loopback API with a Claude credential that is not a synthetic value is accepted.

**Verification:** Removing any one exclusion fails a test.

### U12. Plan, refusals and stored fields

**Goal:** A live steering plan names the real Claude Code, refuses what LS37 lists, and stores what ran.

**Requirements:** DR3, DR4, DR6, DR20; DAE5, DAE10, DAE11, DAE12; KTD1, KTD12, KTD18.

**Dependencies:** U3, U10, U11.

**Files:** `internal/grade/live_front.go`, `internal/grade/grade.go`, `internal/grade/presentation.go`, `internal/plan/stated.go`, `internal/plan/stated_steering.go`, `cmd/pql/grade.go`, `cmd/pql/live_front.go`, `cmd/pql/live_seams_scripted.go`, `cmd/pql/live_seams_released.go` and their tests.

**Approach:**
1. Check policy, then the executable and its `--version`, through a hook `cmd/pql` supplies, because `internal/grade` may not import `internal/unconfined`.
2. Fill the plan's `claude_code` and `credential` members. Add `steering_trials_spend` and `steering_data_to_model` after `remote_writes`, because QL26 fixes the order. `internal/plan/stated.go` adds `remote_writes` last today.
3. Copy Claude Code after the approval is verified and before the nonce is consumed.
4. Do not read an agent script for the live agent, or ask one for its sampling.
5. In the scripted build, accept no agent as `claude-code` and honour `live-agent=none`. The released build still refuses.
6. Write the two disclosures no code has today:
   - QL7's scorecard sentence that Claude Code ran unconfined with the user's credential, and its shorter first sentence for the scope `steering` alone, which applies to the scripted agent too;
   - QL45's addition to the warning printed before a live run.

**Test scenarios:**
- **Covers DAE5.** No `claude` on `PATH` gives `agent_unavailable`, exit 2.
- **Covers DAE10.** A policy file gives `agent_policy_managed`, exit 2, and no approval.
- When two causes apply, the one LS37 lists first is reported, for each neighbouring pair.
- `--version` that exits non-zero, prints nothing, prints too much or hangs gives `agent_unavailable`.
- `--version` runs without the Claude credential.
- **Covers DAE11's refusal; U17 covers its steering lines.** A copy whose digest differs from the plan gives `copy_changed`, exit 70, and the nonce is still usable.
- **Covers DAE12.** A bundle that cannot be copied gives exit 70 with no cause, and the nonce is still usable.
- A live plan with a writer lists `remote_writes` before the two live notices.
- The scorecard and the warning match QL7 and QL45 for `steering` and `conformance+steering`, under the live and the scripted agent.
- The stored launch record names the copy, and the plan names the installed file.
- The released build still refuses with `mode_usage`.

**Verification:** Case 098's plan matches in the scripted build.

### U13. Fake Claude Code

**Goal:** A native executable that replays a sealed capture the way `corpus-inputs.md` describes.

**Requirements:** DR7; KTD10.

**Dependencies:** U2.

**Files:** create `internal/corpusrunner/testdata/fake-claude/`; change `cmd/pql/live_seams_scripted.go`, `cmd/pql/steering_run.go` and `cmd/pql/source_release_test.go` for the `trial-timeout` seam; add tests beside each.

**Approach:**
1. Install it as an app bundle linked as `claude` on the case's `PATH`.
2. Answer `--version` with the version the case names. Reject any other argument or variable outside its own tables, and exit non-zero.
3. Write each stream line before making the calls in it, through the real helper.
4. Log each control request id with its subtype, for the runner's check.
5. Read the capture's path from the bundle's resource file, so a test can supply its own capture.
6. Pass `trial-timeout` to the trial timer, and remove it from the seams sent to `pql-relay`, which refuses a name it does not know. Add it to the seam list `cmd/pql/source_release_test.go` pins.

**Test scenarios:**
- One added, missing or reordered argument, and one added or missing variable, each makes it exit non-zero.
- Each edit kind `corpus-inputs.md` lists changes the replay as described.
- A second copy of the bundle behaves the same as the first.
- The `trial-timeout` seam accepts 1 and 1199 and refuses 0 and 1200. The released build has no such seam.
- With `trial-timeout=1` the relay starts, and a trial that hangs ends with the end kind `timeout` after about 1 second.

**Verification:** Its tables cite LS16 and LS17, and no file of the renderer is imported.

### U14. Cases that need no special subject

**Goal:** 59 of the 64 driver cases pass in both output forms.

**Requirements:** DR7, DR20; KTD12, KTD14.

**Dependencies:** U12, U13.

**Files:** `internal/corpusrunner/steering_walking_test.go`, `internal/corpusrunner/steering_values_test.go`, `internal/corpusrunner/steering-pending.txt`, `scripts/validate-steering-records.py`, `scripts/test_validate_steering_records.py`, `internal/importguard/pr16_safety_test.go`.

**Approach:**
1. Remove the phase 7 skip. List the five special cases as pending, and let the pending check accept phase 7.
2. Give each case its own `PATH`, the Claude credential variable its subject file names, and the live store under its temporary home. Seed and read trials there, because a live run cannot name another trial store.
3. Plan in that same home. Save the store's `steering` directory before planning and restore it after, so planning does not repair a seeded crash early and the pending approval stays where the run looks for it.
4. Replace the live values `corpus-inputs.md` lists under "Live-driver values" with their stand-ins, in the output only: Claude Code's path and digest in the plan and the launch records, and each process record's group and start. Seeded records keep their own values.
5. Replace control ids in the output as DR7 says, after checking them.
6. For case 115, compare everything except the fields DR7 lists. Choose the case by its edit, not its number.
7. Give case 148 the `live-agent=none` seam.

**Patterns to follow:** the seeded launch records in `internal/corpusrunner/steering_seed_test.go`, which already name a Claude Code copy.

**Test scenarios:**
- A repeated, badly formed or unmatched control id fails the case before replacement.
- A changed byte elsewhere in a transcript still fails the case after replacement.
- A live path, digest, group or start that is not the actual value is reported, not replaced.
- A seeded crash is still there for the run to recover after planning, and the run accepts the plan's approval.
- With case 115's exception in place, a change to any other field still fails it.
- An engine test stops a trial at its 4,097th call while calls are in progress.
- Case 148 without the seam fails.
- The validator fails if a pending case is not one of the five.

**Verification:** `corpus-3` passes in CI, with its time recorded in the pull request.

### PR4: every case, and the released build

This group is separate because the owner chose the bake-off's order (KTD18): a released build accepts a live steering scope only once all 64 cases pass.

Waits on: PR3, needed before this group can start, because its cases run the driver.

### U15. The five special-subject cases

**Goal:** Cases 238, 239, 241, 243 and 244 pass, and nothing is pending.

**Requirements:** DR7; KTD11.

**Dependencies:** U14.

**Files:** `internal/formtest/suitebuild/build.go`; create `internal/corpusrunner/testdata/live-subject-overlay/`; change `internal/corpusrunner/steering_walking_test.go`, `internal/corpusrunner/steering-pending.txt` and, for any new test that starts a process, `internal/importguard/pr16_safety_test.go`.

**Approach:**
1. Add a build helper that takes one extra file for a package. Check the sealed sources' digest as today.
2. The extra file wraps the subject's existing hooks for a second upstream call, an oversized error and an issued session credential.
3. For cases 238 and 244, declare the issuing response part in the runner's temporary subject file. The runner's API issues `synthetic-issued-session` on the request the subject sends before its first listing. It holds that reply until the call has started, so the request begins before the call and is reported after it. The subject alone cannot do this. The wrapper around the API lives in the corpus runner, not in `internal/fakeapi`.

**Test scenarios:**
- Each of the five cases passes, and fails when its extra behaviour is turned off.
- The API's held reply has a time limit, and reaching it fails the case with a message that says so.
- A changed byte in the sealed subject still fails its digest check when the helper is used.
- The pending list is empty, and the runner fails if any driver case is skipped.

**Verification:** All 64 cases pass in both output forms in CI.

**Note, 2026-12-19:** the held-reply design in the approach above deadlocked on the report barrier of LS18 and LS24, which makes the engine wait for any exchange begun before the prompt. So the runner sequences the subject's lifetime request after the prompt and before the call, through gate files the fake Claude Code honours (`<control log>.gate`, `.prompt`, `.begun`, `.passed`). This still meets corpus-inputs.md's "begins before the call and reports after it".

### U16. Released build accepts live steering

**Goal:** A released `pql` states a live steering plan and runs it.

**Requirements:** DR6; DKD4; DF1.

**Dependencies:** U15.

**Files:** `cmd/pql/live_front.go`, `cmd/pql/live_seams_released.go`, `internal/grade/grade.go`, `cmd/pql/steering_released_test.go`, `cmd/pql/steering_refusal_process_test.go`, `cmd/pql/steering_flags_test.go`, `cmd/pql/steering_scripted_test.go`.

**Approach:**
1. Read the stored tool list and trials whenever the scope includes steering, not only when the scripted hook is set.
2. Change the tests that pin the old refusal. Keep the rows for scopes that are still refused.

**Test scenarios:**
- A released binary with a stand-in `claude` states a plan with its path, digest and version.
- A released binary's second plan reads the list its first run stored.
- `destructive+steering`, a compare scope and the scripted flags are still refused.
- **Covers DAE6.** Charges plus one worst case above the cap stop the run with `cap_reached` before the next launch.
- **Covers DAE9.** A first run at cap `0` stores the list and stops with `condition_changed`, no trial, and no Claude Code session.

**Verification:** The released-binary tests pass on Linux, and one plan-only run passes on the owner's macOS machine with the installed Claude Code.

### U17. Steering lines on an exit-70 refusal

**Goal:** A QL59 refusal with exit 70 writes the steering lines LS34 asks for.

**Requirements:** DR16; DAE11.

**Dependencies:** U12.

**Files:** `internal/grade/grade.go`, `internal/grade/live_recovery.go`, `internal/grade/steering_grade_regression_test.go`.

**Approach:**
1. Classify the refusal before deciding whether the run is an engine fault.
2. Keep the cause of a QL21 `plan.Fault` in `classify`. It keeps the cause for QE16 only today, so a `copy_changed` from `cmd/pql/live_source.go` reads as an engine fault.

**Test scenarios:**
- **Covers DAE11.** A changed copy gives exit 70 with steering lines, whether `cmd/pql/live_front.go` or `cmd/pql/live_source.go` finds it.
- A QL59 refusal after recovery and before the plan gives recovery's lines only.
- A bundle that cannot be copied gives exit 70 with no lines.
- The existing engine-fault tests still pass unchanged.

**Verification:** Treating every exit 70 alike fails a test in each direction.

### U18. Notices on standard error

**Goal:** The owner sees the real spending limit, a missing credential and a successful setup.

**Requirements:** DR9, DR10, DR22; KTD15.

**Dependencies:** U16.

**Files:** `internal/grade/live_front.go`, `internal/grade/presentation.go` and their tests.

**Test scenarios:**
- The figures beside the approval string equal the stated plan's.
- The credential notice appears when the variable is unset or empty, and not when it is set.
- The setup notice appears on the first `condition_changed`, and not when a later run finds a changed list.
- The report, the plan, the scorecard and standard output are byte-identical with and without the notices.

**Verification:** No sealed case's expected file changes.

### U19. Errata and user documents

**Goal:** The documents say what `pql` now does, and the errata holds every ruling.

**Requirements:** DR5, DR18; KTD14.

**Dependencies:** U16, U17, U18.

**Files:** `docs/specs/steering-collection-1.0-errata.md`, `docs/steering.md`, `docs/live-grading.md`, `README.md`, `AGENTS.md`.

**Approach:**
1. Add dated errata entries for each item of DR5.
2. Rewrite the guide around the owner's path: set the credential, plan, setup run, plan again, review, approve, run.
3. State in the guide:
   - the cap limits spending, not the worst case shown in the first plan;
   - the digest covers the executable only;
   - the setup run does not test the Claude login;
   - a stop can take about 30 seconds while a call finishes;
   - a process left behind by a crash is stopped at the next steering run;
   - what each refusal cause can mean.
4. Update the package list in `AGENTS.md`, and the lines in the other files that say released builds refuse live steering.

**Test expectation:** none -- documents only. The citation tests in `internal/docrefs` cover their references.

**Verification:** No tracked user document says released builds refuse live steering or calls the kits drafts.

### PR5: scoring fixes and the smoke tools

This group is separate because DR17 scores the merged driver, so fixes for survivors can only follow PR4's merge.

Waits on: PR4, needed before this group can start, because scoring runs against its merge.

### U20. Private scoring

**Goal:** M66 to M70 are caught, and the private cases still pass.

**Requirements:** DR17; DA4; KTD17.

**Dependencies:** PR4 merged.

**Files:** none in the repository. Counts go in U25's closing record.

**Approach:**
1. A dispatched scorer that did not build the driver reruns the 47 private cases and seeds each of the five mistakes.
2. It returns counts and the rule ids of survivors, and nothing else.
3. Each survivor gets a public test in this pull request, then a new score.

**Test expectation:** none -- the scorer's cases are the test. Any fix carries its own.

**Verification:** Five of five are caught, or the owner has accepted a survivor by id. The private cases pass 47 of 47.

### U21. Smoke API and comparison script

**Goal:** Smoke 1 has an API to call and an independent check of what `pql` recorded.

**Requirements:** DR8, DR12; KTD16.

**Dependencies:** U16.

**Files:** create `testdata/smoke-api/`, `scripts/compare-steering-smoke.py`, `scripts/test_compare_steering_smoke.py` and a tracked synthetic subject file with its two prompts beside the API program.

**Approach:**
1. The read prompt needs `get_item` and the write prompt needs `create_item`, both served by the ordinary synthetic subject.
2. The API appends each request, redacted, to its own log.
3. The script pairs stream calls, journal lines and API requests. It also recomputes errored rows, costs and DR12's figures.
4. It has a mode for a subject with no API log, for smoke 2.
5. Write a capture for the rehearsal, its stream and its control replies, for the ordinary subject's served tools. The sealed captures list the steering form's tools, so LS18's proof would refuse them here.

**Execution note:** The script's author did not work on U6 to U16 and does not read the driver's code.

**Test scenarios:**
- A stored corpus trial compares clean.
- A dropped journal line, a changed argument, an extra API request and a wrong cost are each reported.
- A missing log or an unreadable transcript is an error, never a clean result.
- The API keeps its port and its log across two client runs.

**Verification:** A whole run against the fake Claude Code with the rehearsal capture, through the released binary, compares clean. It calls `get_item` and `create_item`.

### U22. Smoke criteria and checklist

**Goal:** What counts as confirmed is fixed before money is spent.

**Requirements:** DR11, DR13.

**Dependencies:** U5.

**Files:** create `docs/spikes/2026-12-17-steering-smoke.md`, dated for the day it is written.

**Approach:**
1. For each DR13 item, write what confirms it, what contradicts it and what leaves it not observed.
2. Add three criteria:
   - calls that arrive before their line;
   - a helper that exits without a restart, which reads as `rejected`;
   - the time from TERM to exit.
3. Write the checklist for each run:
   - the credential is set, and the plan-only run printed no credential notice;
   - the bundle U5 kept comes first on `PATH`, and the plan names its version and digest;
   - the owner confirms the subscription has room for the run's most trials, and no other session is using it heavily;
   - there is free disk space, and the API is still on its port.

**Test expectation:** none -- documents only.

**Verification:** The file merges before the first setup run.

### PR6: smoke runs and the close

This group is separate because DR11 runs each smoke with a released build at a commit on `main`, so its record cannot be in the pull request that puts the tools there.

Waits on: PR5, needed before this group can start, because the runs use its merged tools and criteria.

### U23. Smoke 1, synthetic subject

**Goal:** The engine works with the real model on a subject whose API we control.

**Requirements:** DR8, DR10, DR11, DR12, DR13, DR14, DR22; DF2; DAE7, DAE8.

**Dependencies:** PR5 merged.

**Files:** the smoke record from U22.

**Approach:**
1. Make the plan with the credential set, then the setup run at cap `0`, then the second plan.
2. Run once at a $15 cap.
3. Someone who did not build the driver compares the run before anything else is spent.
4. Report the result to the owner, who decides whether smoke 2 goes ahead.

**Test expectation:** none -- an approved paid run.

**Verification:** Both pools hold 16 counted trials, every errored trial is explained, and the comparison is clean. Any DR14 condition stops the phase.

### U24. Smoke 2, chosen subject

**Goal:** LS16's limits are measured on a real CLI.

**Requirements:** DR9, DR10, DR11, DR12, DR13, DR14, DR22.

**Dependencies:** U23.

**Files:** the smoke record, with run totals only.

**Approach:**
1. Before the first plan, rerun U22's checklist.
2. After the setup run, show the owner the second plan, the prompt, the tools with their effects, and `subject_calls_max`. Include the subject file itself, because the plan omits the prompt's text.
3. Run once, after the owner approves.
4. Keep everything that names the subject outside the repository, the comparison script's output included. None of it goes into a review brief, a review log or a pull request, or to another model provider. The person or agent that checks the run works from the files on the owner's machine.

**Test expectation:** none -- an approved paid run.

**Verification:** The pool holds 16 counted trials and the comparison is clean. The record names no tool, prompt, argument or path.

### U25. Close the phase

**Goal:** The record is complete and nothing temporary is left.

**Requirements:** DR19, DR23.

**Dependencies:** U24.

**Files:** `docs/plans/2026-11-21-engine-plan.md`, `AGENTS.md`, `gate.sh`, `.github/workflows/ci.yml`, `internal/importguard/`, `internal/docrefs/parts_test.go`; delete `internal/steeringprobe/` and `internal/unconfined/relay_probe.go`.

**Approach:**
1. Record the phase's result, the scoring counts and the smoke figures in the engine plan.
2. Ask the owner whether to delete the chosen subject's transcripts, and carry it out. Delete the bundle copy U5 kept.
3. Delete the probe package, its build tag, its gate steps, its CI part and the tests that require them. Keep the audit files the scripted build uses, without the old tag.

**Test scenarios:**
- The gate fails if a file with the removed build tag is added back.
- The gate's part list and the workflow's matrix still agree.

**Verification:** The gate is green with no mention of the old tag outside history and records. A reviewer has read the workflow diff, because a pull request that changes the workflow runs its own definition.

---

## Verification Contract

| Check | Applies to | What it proves |
|---|---|---|
| `./gate.sh` | every pull request | Build, lints, unit tests in every tag set, the import guard and the frozen dependency list |
| `./check.sh` | every pull request | The sealed digests, the published cases and record validation |
| `PQL_LIVE_CORPUS=1 go test -tags scripted ./internal/corpusrunner` | PR2 to PR6 | The steering corpus: phase 6 cases unchanged in PR2, 59 driver cases in PR3, all 64 from PR4 |
| Race detector, 20 repeats, on `internal/gateway`, `internal/unconfined` and the trial tests in `cmd/pql` | PR2, PR3 | Stops, drains and group kills hold under repeated runs. `gate.sh` turns cgo off and CI has no race run, so this is a separate run with `CGO_ENABLED=1`, and the pull request states its command and result |
| `SCAN_COMMITS=origin/main..HEAD ./scan.sh` | every pull request | No home path, email or secret in the files or commits |
| Mutation evidence | U2, U3, U7 to U12, U14, U17 | Each guarded rule has a mutant that fails for the stated reason, recorded in the review log |
| macOS run at the final head, after Linux is green | PR1, PR3, PR4 | A real bundle is copied and starts, and the process tests hold, stated as `AGENTS.md` requires |
| Compatibility check | PR1, once | DR1's rows on the installed version |
| Comparison script and a non-builder's sign-off | U23, U24 | What `pql` stored matches the stream, the journal and, for smoke 1, the API's log |
| Peer-review gate | every pull request; the security lens on PR3 and PR4 | No open Blocker or Major at merge |

A check that could not run its subject is reported as not run, never as a pass.

---

## Definition of Done

- Every requirement of the Product Contract is met, or the phase is stopped with a question for the owner.
- All 64 driver cases and every phase 6 case pass in CI in both output forms. The pending list is empty, and no sealed file has changed.
- A released build runs a live steering grade on the owner's Mac from a copied bundle.
- The frozen dependency list is unchanged.
- Each rule of DR20 has a test that fails when the rule is broken.
- Both smoke runs are recorded, compared and within their approvals, and every DR13 item has a result.
- Private scoring is recorded as counts only.
- The errata, the guide, `AGENTS.md`, `README.md` and the engine plan describe what was built.
- `internal/steeringprobe` is gone. No abandoned attempt, test-only leftover or dead code remains in any diff.
- The raw replies and the bundle copy from U5 are deleted, and the owner has decided what happens to the chosen subject's transcripts.
- Each branch and worktree is removed when its pull request closes.
