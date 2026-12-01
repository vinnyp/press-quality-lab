---
title: First Real Conformance Grade - Plan
type: feat
date: 2026-12-01
topic: first-real-conformance-grade
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
---

# First Real Conformance Grade - Plan

Ids in this plan carry an `F` prefix (FR, FKD, FA, FF, FAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective:** The owner holds a conformance grade of one real printed CLI that they can trust: each red is shown by hand to be a real CLI defect or a recorded spec-caused verdict, each not-measured reason has been followed, and each place where collection specification 1.1 gives a wrong or unreachable verdict for a real CLI is recorded.
- **Means:** phase 4 of the engine plan (`docs/plans/2026-11-21-engine-plan.md` §5), extended with authored checks and a baseline attempt. The first grade has generated checks only. The seed and its expected values get an independent review before any authored check relies on them. Authored checks then cover every reachable dimension, and `pql anchor` is tried after the hand-checks (FKD12, FKD14, FKD17).
- **Product authority:** the owner. The decisions below were settled with the owner on 2026-12-01. A specification 1.2 and phase 5 are not active scope.
- **Authority order:** sealed collection specification 1.1 and judge specification 1.0 over this plan; this plan's Product Contract over any later Planning Contract. Neither sealed folder is edited.
- **Execution profile:** agents prepare the subject and run every grade and anchor under the owner's standing run limits (FR1, FR2). The public repository receives a plan pull request, engine fix pull requests as needed, and one closing pull request (FR25).
- **Stop conditions:** stop and report to the owner when a sealed clause reads two ways (FR19); when a step would need the network, an API key, a module download or the owner's real store (FR1); when a run's standing is not `named` (FR2); or when a public file, commit or pull request would carry anything about the subject (FR26).
- **Who ships:** the lead session authors the plan, the findings note and the closing summary. Agents run the subject and draft the private records. The owner approves each upstream report and merges each pull request.
- **Open blockers:** none.

---

## Product Contract

### Summary

Grade the owner's chosen real CLI in the default scope, offline and confined, with every command's declaration stating what the command actually does. Start with a generated-only grade and work through its reds and not-measured reasons. Then review the seed and expected values independently, add authored checks on every reachable dimension, and try one anchor. Record what spec 1.1 got wrong in a public, subject-neutral findings note, and keep the subject's evidence and defects private.

### Problem Frame

The engine has graded only the synthetic subject kept in this repository. Every case in the public and private corpora passes, but those cases were written against the specification, so they cannot show where the specification itself misfits a real CLI. The engine plan names this as a risk: "The collection specification is wrong in ways only a real CLI shows" (`docs/plans/2026-11-21-engine-plan.md` §7).

Phase 4 is also the first half of milestone part 2. The halfway check on 2027-01-25 asks whether the real CLI's first conformance grade has run, and phase 4 is due on 2027-01-30.

A reading of the sealed text before any run already shows that a real subject may not reach a baseline. A probe's check has no record (QE7), a marker must name a runbook (QE11), and judge rule X4 rejects any marker on a Safety dimension. So a confirmed red from a probe or on `side-effect-integrity`, `idempotency` or `pii-secret-hygiene` cannot be marked, and N2 refuses the anchor. A dimension left not measured or uncovered makes the run PROVISIONAL `gaps`, which N3 also refuses (`docs/specs/judge-1.0/rulebook.md` X4, C5, D1 to D8, N2, N3).

The phase 2 spike ran the subject once, confined and offline (`docs/spikes/2026-11-28-confinement.md`, "The real subject's run"). It returned exactly the seeded rows for a local-only read, printed an empty list and exited 0 for a store that did not exist, was killed for a live-first read without its offline setting, and wrote its store on seeded reads. The subject's own source opens its local reads read-only, so whether an ordinary read writes the store is not settled.

### Actors

- FA1. **Owner:** holds product authority, approves each upstream report, merges pull requests.
- FA2. **Lead session:** authors this plan, the findings note and the closing summary; classifies findings; never delegates a specification reading.
- FA3. **Run agents:** build the subject, write the subject file, seed and computations, run grades and anchors, and draft ledger rows and defect records.
- FA4. **Oracle reviewer:** a fresh Claude agent that wrote neither the seed nor the computations.
- FA5. **Different-model reviewer:** reviews public, subject-neutral text only.
- FA6. **The CLI's generator project:** receives upstream defect reports the owner approves.

### Key Decisions

- FKD1. **Every phase 4 run happens under one standing set of limits.** Governs FR1. (session-settled: user-directed — chosen over asking before each run and over one approved live sync for a realistic seed: offline and keyless keeps every run free and inside the phase 2 approval's terms.)
- FKD2. **Default scope only.** The `destructive` scope stays out, as the engine plan's phase 4 says. Governs FR11, FR12.
- FKD3. **Authored checks reach every dimension the subject can be exercised on offline.** They exercise the authored-check machinery, check real output against a known seed, and cover realistic workflows. Governs FR12, FR13, FR15. (session-settled: user-directed — chosen over the plan's generated-only scope, a focused set of dimensions, and workflow-led coverage.)
- FKD4. **Agents run the grades.** Their own shell sandbox is off for `pql grade` and `pql anchor` only, because `pql` refuses to measure inside another sandbox (`nested_sandbox`, QE12). Governs FR2. (session-settled: user-directed — chosen over the owner running grades by hand and over agents iterating while the owner runs the final grade.)
- FKD5. **Real CLI defects are recorded privately and reported upstream, each report approved by the owner.** Phase 4 does not fix the CLI. Governs FR23, FR24. (session-settled: user-directed — chosen over a private record only and over patching the scratch copy to regrade.)
- FKD6. **Specification 1.2 is separate work.** Phase 4 records verdict-changing findings and can close with them open. Governs FR22. (session-settled: user-approved — chosen over sealing 1.2 inside phase 4 and over fixing only findings that make a red wrong.)
- FKD7. **A red caused by spec 1.1 itself is not the engine's mistake.** The engine plan's "no red has been shown to be the engine's mistake" covers code that departs from the sealed text. Governs FR16, FR18. (session-settled: user-approved — chosen over letting any wrong red block the close and over a per-case owner ruling.)
- FKD8. **Findings are split.** Spec findings go public without the subject; everything about the subject stays private. Governs FR22, FR23, FR26. (session-settled: user-approved — chosen over keeping everything private and over one public note of spec findings and abstracted CLI defects.)
- FKD9. **Learning stays on.** Offline settings carry only what keeps the subject off the network, so the CLI is graded as it runs by default. Governs FR6. (session-settled: user-approved — chosen over grading with learning off and over two grades compared.)
- FKD10. **A read that writes the store is declared as writing.** QS6 makes `writes` a statement of what a command does, not of what its documentation calls it. Governs FR5, FR7. (session-settled: user-approved — chosen over keeping such reads declared non-writing to take the probe's red, which the sealed text makes a subject-file mistake, and over deciding after the first grade.)
- FKD11. **Anchor after the hand-checks; a refusal is a recorded outcome, not a goal met.** Governs FR20, FR21. (session-settled: user-approved — chosen over ending phase 4 without a baseline attempt.)
- FKD12. **Generated checks first, the oracle review second, authored checks third.** The first grade surfaces specification findings before authored work depends on them. Governs FR10, FR11. (session-settled: user-approved — chosen over the same order without an oracle review, over writing everything before one grade, and over building the oracle before any grade.)
- FKD13. **The seed is written by a helper in the scratch copy that calls the CLI's own store code at a fixed time.** Governs FR8. (session-settled: user-directed — chosen in phase 2 over raw SQL after a first run and over a loopback mock API with sync: the helper keeps the store in the CLI's real format with no network.)
- FKD14. **The approach is the bake-off's selected synthesis.** One private ledger links each check to its declaration, expected source, evidence and next action; declarations are honest and logged; workflows are short and isolated. Governs FR5, FR13, FR14, FR16. (session-settled: user-approved — selected from three independent designs with an independent judge, and accepted with the scope on 2026-12-01.)
- FKD15. **External models see only public, subject-neutral text.** Governs FR27. (session-settled: user-approved — accepted with the scope on 2026-12-01.)
- FKD16. **Where the CLI's documentation is silent, an expected value may come from its source, and a red there needs a documented promise to be a CLI defect.** Governs FR9, FR16. (session-settled: user-approved — the document review's recommendation, accepted 2026-12-01, over leaving such behaviour without an oracle.)
- FKD17. **An anchor refused only by an unstable observation gets one further attempt.** Governs FR20. (session-settled: user-approved — chosen over a single attempt whatever happens and over asking the owner each time, 2026-12-01.)
- FKD18. **The hand-checks cover a hollow `side-effect-integrity` green, and the planted secret is conditional on an offline reader.** Governs FR8, FR16a. (session-settled: user-approved — the document review's recommendations, accepted 2026-12-01.)

### Requirements

**Runs and limits**

- FR1. Every phase 4 run of the subject (build, subject-file filling, seed building, grade, anchor) builds from a scratch copy with module downloads off, runs confined, offline, without an API key, without access to the owner's real store, in a throwaway home, and spends no API credit. A step that would need any of these stops and goes to the owner.
- FR2. Grades and anchors run on an arm64 Mac on the named macOS 27.2 release, with `pql` built with no tags from a clean `main` commit that includes the 27.2 promotion, so its commit is recorded (QR4). Each run's record states the `pql` commit, the subject binary's digest and the standing; a run whose standing is not `named` stops and goes to the owner, and no anchor runs on it.
- FR3. Each run, including failed and superseded ones, stays in the private run log; a later run never overwrites an earlier one.

**Subject file**

- FR4. Every command discovery finds is declared with a safety class. Commands that need the network are declared so that no probe invokes them, and a command that deletes or sends data out is `destructive`.
- FR5. Each declaration states what the command does, with its source (documentation, source code or an observed run) logged. A later change is logged with its reason, and a declaration is never chosen for the verdict it produces.
- FR6. Offline settings carry only what keeps the subject off the network. The subject's learning is not switched off.
- FR7. A read found to write the store is declared `writes: true`. The write is recorded as a spec finding (the store-unchanged probe sees only commands declared as not writing), and as a CLI defect too when the CLI's documentation promises that the read does not write.

**Seed and oracle**

- FR8. The seed makes each reachable dimension evaluable: rows in groups with distinct non-zero counts, rows on date boundaries, more rows than the smallest limit a flag accepts, state for the offline writing command and the offline listings, and, when an offline command can read one, a planted secret file the CLI reads. With no such command, `pii-secret-hygiene` is recorded as unreachable under FR15.
- FR9. Every expected value derives from the seed and the CLI's documented behaviour, never from the subject's output. Where the documentation is silent on a behaviour a check depends on, the expected value may come from the CLI's source code and is logged as source-derived in the ledger. No crediting check takes its expected value from a capture (QA3).
- FR10. Before any authored check relies on them, the oracle reviewer checks the seed and every computation, and any computation or seed change made after that review goes to a fresh oracle reviewer before a crediting check uses it. The review checks that the stored rows match the intended rows, each expected value re-derived from the seed and documentation matches, a changed seed row changes the affected values, and no credited check could hold against an empty store.

**Grades and coverage**

- FR11. A generated-only grade, run before any authored check is added, judges at least one dimension green or red from generated checks alone.
- FR12. Each dimension the subject can be exercised on offline gets at least one authored check. An authored check on `side-effect-integrity` or `pii-secret-hygiene` is labelled supplemental, since only their probes credit.
- FR13. Every authored check in the required set, crediting or not, runs where no earlier runbook step can fail and leave it not observed, because any not-observed check makes its dimension HARNESS (judge D4). Multi-step workflows hold only steps expected to succeed.
- FR14. One grade of a copy of the subject file, with one deliberately wrong literal and one wrong computed value, shows both checks not held. That copy is never anchored.
- FR15. A dimension the subject cannot reach offline is recorded with its reason. No check is routed to a dimension it does not measure.

**Hand-checks**

- FR16. Each red and each not-measured check gets one private ledger row, classed as an unstable observation, a subject-file or oracle mistake, an engine bug, a spec-caused verdict, or a real CLI defect, with the evidence that class needs. A row may stay unresolved while evidence is collected. A red on a check whose expected value is source-derived (FR9) is never classed a real CLI defect without a documented promise.
- FR16a. A crediting `side-effect-integrity` green also gets a ledger row naming the commands that carried it. When none of them opens the declared store, the green is recorded as a spec finding (store-unchanged credit with no store read), not as a measured green.
- FR17. Each not-measured reason's next action (QE12) is carried out and its result recorded: it became a measurement, it became a red, or it is terminal with a class.
- FR18. An engine bug is fixed inside phase 4 by a pull request with a synthetic regression test, and the subject is regraded on the fixed build.
- FR19. When a sealed clause reads two ways for an input, work on the affected decision stops and the input and both readings go to the owner.

**Anchor**

- FR20. After the hand-checks, markers go only on confirmed real defects whose checks can carry one, and `pql anchor` runs once. A red or not-measured reason in the anchor run that the last hand-checked grade did not show is classified under FR16 first; when the refusal comes only from an unstable observation, one further anchor attempt is made. When it anchors, one more grade confirms the subject is not regressed against the baseline.
- FR21. When the anchor is refused for any other reason, its reason and each blocking dimension are recorded, the owner's baseline objective is recorded as blocked, and phase 4 may still close.

**Findings and reports**

- FR22. A public findings note sits beside the sealed 1.1 folder, separate from any errata note. Each entry gives an id, the clauses involved, the CLI trait described generically, what the engine did, the verdict effect, whether it changes a verdict, whether it touches judge 1.0, and how it was established. Only confirmed findings are published.
- FR23. A private folder outside every repository holds the subject file and its directory, the seed and helper, the computations, the ledger, the declaration log, the run log, scorecards, defect records, review records and upstream drafts.
- FR24. Each independently actionable CLI defect gets an upstream report draft, and the owner approves each one before it is filed. Each draft is checked for wording or dates that would link the subject to the public findings note.

**Public repository and review**

- FR25. The public work lands as a plan pull request before any run, with a different-model review; engine fix pull requests as needed; and one closing pull request with the findings note, the engine plan's phase 4 status, and its phase 4 section updated to this plan's scope.
- FR26. No public file, commit message, pull request body or review log names the subject or carries its commands, counts, flags, outputs or data. Each pull request gets a manual privacy read, since `scan.sh` cannot recognise a subject's details.
- FR27. Codex, agy and other external models review only public, subject-neutral text. The oracle review and any review of private artifacts are done by Claude agents.
- FR28. Every merge is the owner's; no phase 4 pull request merges on an agent's own authority.

### Key Flows

```mermaid
flowchart TB
  P[Plan PR merged, different-model reviewed] --> G1[Generated-only grade]
  G1 --> H1[Hand-check reds and not-measured]
  H1 -->|engine bug| E[Engine fix PR, regrade]
  E --> H1
  H1 --> O[Oracle review of seed and computations]
  O --> A[Authored checks, regrade per increment]
  A -->|computation or seed changed| O
  A --> W[Wrong-value control grade]
  W --> H2[Hand-check every row]
  H2 --> M[Markers on markable confirmed defects]
  M --> AN{pql anchor}
  AN -->|anchored| R[Regrade: not regressed]
  AN -->|refused| B[Record blockers, objective blocked]
  R --> C[Closing PR: findings note, plan status]
  B --> C
```

- FF1. Generated-only grade
  - **Trigger:** the plan pull request has merged.
  - **Actors:** FA3, FA2
  - **Steps:** build the subject; write the declarations, seed and secret with no runbooks; grade; classify every probe result in the ledger; follow each not-measured reason's next action; fix and regrade where the cause is the subject file or the engine.
  - **Outcome:** at least one dimension judged from generated checks alone, and the first findings recorded.
  - **Covered by:** FR4 to FR8, FR11, FR16 to FR18
- FF2. Oracle review
  - **Trigger:** generated-only results are classified, and the computations for every planned authored check are written.
  - **Actors:** FA4
  - **Steps:** compare the stored rows with the intended rows; re-derive each expected value; perturb the seed and confirm the values move; check empty-store vacuity.
  - **Outcome:** seed and computation digests frozen for the authored checks.
  - **Covered by:** FR9, FR10
- FF3. Authored checks and anchor
  - **Trigger:** the oracle review has no open finding.
  - **Actors:** FA3, FA2, FA1
  - **Steps:** add authored checks in increments, regrading each, and send any new or changed computation or seed back to a fresh oracle review (FR10); run the wrong-value control; classify every row; add legal markers; run `pql anchor` once.
  - **Outcome:** a baseline, or a refusal with its blockers recorded.
  - **Covered by:** FR12 to FR15, FR20, FR21
- FF4. Close
  - **Trigger:** the anchor outcome is recorded.
  - **Actors:** FA2, FA5, FA1
  - **Steps:** finish the findings note; draft upstream reports for the owner; update the engine plan; review; owner merges.
  - **Covered by:** FR22 to FR26

### Acceptance Examples

- FAE1. **Covers FR7.** Given a local read declared `writes: false`, when the store-unchanged probe finds the read changed the store, the declaration is corrected to `writes: true`, a spec finding is recorded, and a CLI defect is recorded only if the CLI's documentation says the read does not write.
- FAE2. **Covers FR13.** Given a runbook whose first step fails with a confirmed, marked defect, when any later step's check, on any dimension, would be left not observed, that later check is moved to its own runbook before the anchor attempt.
- FAE3. **Covers FR14.** Given the wrong-value copy of the subject file, when it is graded and either altered check holds, the predicates are not evaluating as assumed, and authored results are not trusted until the cause is found.
- FAE4. **Covers FR16, FR18.** Given a red where the stored record shows the engine departed from a sealed clause, the row is an engine bug, a fix pull request with a synthetic regression lands, and the subject is regraded; the red is not counted as a CLI defect.
- FAE5. **Covers FR16.** Given a red where the engine followed the sealed text and the verdict misfits ordinary real-CLI behaviour, the row is a spec-caused verdict, a public finding is recorded, and no engine change is made.
- FAE6. **Covers FR20, FR21.** Given a confirmed red on `side-effect-integrity`, when `pql anchor` runs it is refused with `red`; the refusal, the X4 reason and the blocked objective are recorded, and phase 4 closes on the rest of its done-when.
- FAE7. **Covers FR15, FR21.** Given output that never states its source, `provenance-honesty` gets no check, is recorded as unreachable with that reason, and its UNCOVERED state is named as an anchor blocker.

### Success Criteria

Phase 4 is done when all of these hold:

- the real CLI has a conformance scorecard with generated and authored checks, and a generated-only grade met FR11;
- no red has been shown to be the engine's mistake (FKD7);
- every red and every not-measured check in the final grade has a resolved FR16 ledger row, and each remaining red is classed a real CLI defect or a spec-caused verdict with its finding recorded;
- every not-measured reason's next action has been followed (FR17);
- every reachable dimension has an authored check, and every unreachable one is recorded with its reason (FR12, FR15);
- the oracle review passed before any authored check relied on its values (FR10);
- `pql anchor` has run under FR20, with a baseline or a recorded refusal (FR21);
- the findings note is merged (FR22), and each upstream draft is with the owner (FR24).

### Scope Boundaries

- Live API calls and any command run that needs the network, a key or credits (per FR1; phase 5 takes up live use).
- The `destructive` scope (FKD2).
- Fixing the CLI, or patching the scratch copy to show a red would turn green (FKD5).
- Drafting or sealing specification 1.2, or a judge 1.1 (FKD6).
- A second real subject.
- A grade with the subject's learning off (FR6).
- Publishing any private artifact listed in FR23.

### Dependencies / Assumptions

- The subject builds offline from cached modules. If a module is missing, preparation stops under FR1.
- At least one offline listing gives stable values derived from the seed, and the offline writing command has a post-state that can be predicted from the seed and one application.
- Whether an ordinary read writes the store is unknown. The phase 2 run saw a write and attributed it to the subject's learning step; the subject's source opens its local reads read-only. The first grade settles it.
- Whether the anchor is reachable depends on unconfirmed subject behaviour: an honestly non-writing command for the store-unchanged probe, a command whose read of the planted secret can be proved (QP11), and output that states its source and signals truncation.
- A fresh Claude agent can review the private artifacts locally.

### Outstanding Questions

**Deferred to Planning**

- Where the private folder lives and how it is laid out.
- Target dates for each stage inside the 2027-01-25 and 2027-01-30 marks.
- The seed's exact rows, the planted secret's location, and whether a `seeded_state` secret is needed when no command reads the credential file offline.
- How the ledger, declaration log and run log are kept.
- The findings note's file name and entry format beside the sealed folder.
- How the engine plan's phase 4 section is reworded to this plan's scope.

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §5 (phase 4 and its done-when), §6, §7.
- `docs/specs/conformance-collection-1.1/`: QS4 to QS9 (subject file, offline settings, seed), QD2 to QD5 (discovery), QP1 to QP14 (probes), QA1 to QA9 (authored checks), QE7, QE11, QE12 (records, markers, next actions), `credit-and-routes.md` §1 and §2 (routes and credit conditions).
- `docs/specs/judge-1.0/rulebook.md`: X4 (markers), C2 to C5, D1 to D8 (dimension outcomes), N1 to N7 (anchor).
- `docs/specs/conformance-collection-1.0-errata.md`: the only errata precedent; QE1 limits errata to text the corpus already fixes.
- `docs/spikes/2026-11-28-confinement.md`, "The real subject's run".
- `AGENTS.md` ("Public by default", "How changes land", "Review", "Spending") and `REVIEW.md` (privacy is a manual check).
