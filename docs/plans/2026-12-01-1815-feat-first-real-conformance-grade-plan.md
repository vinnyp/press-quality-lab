---
title: First Real Conformance Grade - Plan
type: feat
date: 2026-12-01
topic: first-real-conformance-grade
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# First Real Conformance Grade - Plan

> **Phase numbers.** This plan predates 2026-12-02, when live and replay grading became phase 5. A phase number from 5 on here uses the old numbering: the steering phases it calls 5 to 7 are now 6 to 8 (see §5 of the [engine plan](2026-11-21-engine-plan.md)).

Ids in this plan carry an `F` prefix (FR, FKD, FA, FF, FAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective:** The owner holds a conformance grade of one real printed CLI that they can trust: each red is shown by hand to be a real CLI defect or a recorded spec-caused verdict, each not-measured reason has been followed, and each place where collection specification 1.1 gives a wrong or unreachable verdict for a real CLI is recorded.
- **Means:** phase 4 of the engine plan (`docs/plans/2026-11-21-engine-plan.md` §5), extended with authored checks and a baseline attempt. The first grade has generated checks only. The seed and its expected values get an independent review before any authored check relies on them. Authored checks then cover every dimension they can credit offline, control copies show each crediting check can fail, and `pql anchor` is tried after the hand-checks (FKD12, FKD14, FKD17).
- **Product authority:** the owner. The decisions below were settled with the owner on 2026-12-01. A specification 1.2 and phase 5 are not active scope.
- **Authority order:** sealed collection specification 1.1 and judge specification 1.0 over this plan; this plan's Product Contract over any later Planning Contract. Neither sealed folder is edited.
- **Execution profile:** agents prepare the subject and run every grade and anchor under the owner's standing run limits (FR1, FR2). The public repository receives a plan pull request, engine fix pull requests as needed, and one closing pull request (FR25).
- **Stop conditions:** stop and report to the owner when a sealed clause reads two ways (FR19); when a step would need the network, an API key, a module download or the owner's real store (FR1); when a run's standing is not `named` (FR2); or when a public file, commit or pull request would carry anything about the subject (FR26).
- **Who ships:** the lead session authors the plan, the findings note and the closing summary. Agents run the subject and draft the private records. The owner approves each upstream report and merges each pull request.
- **Open blockers:** none.

---

## Product Contract

### Summary

Grade the owner's chosen real CLI in the default scope, offline and confined, with every command's declaration stating what the command actually does. Start with a generated-only grade and work through its reds and not-measured reasons. Then review the seed and expected values independently and blind, add authored checks on every dimension they can credit offline, prove the checks can fail with control grades, hand-check every red, gap and green, and try the anchor. Record what spec 1.1 got wrong in a public, subject-neutral findings note, and keep the subject's evidence and defects private.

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
- FKD3. **Authored checks reach every dimension the subject can be exercised on offline.** They exercise the authored-check machinery, check real output against a known seed, and cover realistic workflows; FKD22 narrows this for the two probe-only Safety dimensions. Governs FR12, FR13, FR15. (session-settled: user-directed — chosen over the plan's generated-only scope, a focused set of dimensions, and workflow-led coverage.)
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
- FKD19. **The subject binary runs only inside `pql`; the seed helper runs under the agent's own sandbox in a throwaway home.** Diagnostic reruns are reduced, never-anchored grades. Governs FR1. (session-settled: user-approved — chosen over hand-wrapping the helper in pql's profile and over asking before each helper run, 2026-12-01.)
- FKD20. **A network-only command is declared honestly, and a gap that causes is a spec finding.** Governs FR29. (session-settled: user-approved — chosen over declaring such commands `destructive` to keep the anchor reachable and over a per-command ruling, 2026-12-01.)
- FKD21. **No fallback scope.** Phase 4 closes only when every success criterion holds; the engine plan's deadline-risk warning on 2027-02-06 applies. (session-settled: user-directed — chosen over closing on the engine plan's done-when after a dated stop, and over deciding at the halfway check, 2026-12-01.)
- FKD22. **Authored checks on `side-effect-integrity` and `pii-secret-hygiene` are optional.** They never credit and can only lower the verdict. Governs FR12. (session-settled: user-approved — chosen over keeping them required, 2026-12-01.)
- FKD23. **Probe declarations come from documentation or source, every green is hand-checked, and the checks are proven able to fail.** Governs FR4, FR5, FR10, FR14, FR33, FR34. These close the peer-review gate's findings of 2026-12-01, each verified against the sealed text.

### Requirements

**Runs and limits**

- FR1. Every phase 4 build and run uses a scratch copy with module downloads off, no API key, no access to the owner's real store, and no API credit. A step that would need any of these stops and goes to the owner.
  - The subject binary runs only inside `pql grade` and `pql anchor`, each invocation in pql's own throwaway home (QH14). A diagnostic rerun is a `pql grade` of a copy of the subject file, never anchored.
  - The seed helper and the offline builds run under the agent's own shell sandbox, with a throwaway home and a rule that refuses any read or write of the owner's real store path, shown once to refuse a planted read. Each run's log records that the rule was in force, and a digest of the owner's real store before and after checks it was not written.
  - `pql` itself runs with the owner's own home, so its store and baselines persist between grades (QE4, QE17).
- FR2. Grades and anchors run on an arm64 Mac on the named macOS 27.2 release, with `pql` built with no tags from a clean `main` commit that includes the 27.2 promotion, so its commit is recorded (QR4). Each run's record states the `pql` commit, the subject binary's digest and the standing; a run whose standing is not `named` stops and goes to the owner, and no anchor runs on it.
- FR3. Each run, including failed and superseded ones, stays in the private run log, and a later run never overwrites an earlier one. Every record in pql's store for the subject file has a run-log entry, and every run-log entry has its record.

**Subject file**

- FR4. Every command the CLI's source makes discoverable is declared with a safety class. Commands that discovery skips by QD2 (hidden ones, `help`, `completion`) are read from source, logged and left undeclared, as a stated coverage limit. Discovery's result is compared with the declared list: a mismatch traced to a source-reading error is corrected with the source passage cited; any other mismatch stays ledger evidence. A command that deletes data or sends data out is `destructive`.
- FR5. Each declaration states what the command does, taken from documentation or source, with its source logged. A later change is logged with its reason. Beyond the fixed rules below, a declaration is never chosen for the verdict it produces.
  - A declaration a probe uses as its expected value (the command list, `declared_count`, `exit_codes`, `byte_bound`, a bare-binary entry) never comes from an observed run. `exit_codes` is `[0]` wherever source shows a normal return exits 0, except for a command that needs the network, which takes the equally true `null` (QS6) with that reason logged, and a spec finding records that the two differ only in whether QP4 runs the command; where documentation and source say nothing, `exit_codes` and `byte_bound` are `null` and the `bounding` fact is `none`, and the resulting `empty_target` or N/A is recorded.
  - Every `budget_seconds` is set before the first grade by one stated rule, generous enough that exceeding it reads as a hang (R22), and logged. A budget is raised after a red only when a cited source sets it; that raise with a regrade resolves the row as a subject-file mistake.
- FR6. Offline settings carry only what keeps the subject off the network, each with a source citation or a confined grade without it that ended in `confined_kill`. The subject's learning is not switched off.
- FR7. A read found to write the store is declared `writes: true`. The write is recorded as a spec finding (the store-unchanged probe sees only commands declared as not writing), and as a CLI defect too when the CLI's documentation promises that the read does not write.
- FR29. A command that needs the network is declared `writes: true` when any path of its declared invocation may write outside the bookkeeping paths (QS6), and `writes: false` otherwise. When an honest declaration puts it in any generated probe and the confinement kills it, the gap is recorded as a spec finding.
- FR30. A bookkeeping path is declared only for a file that documentation or source shows the subject writes routinely and that holds no seeded data, whenever it is added. When it is added after a store-unchanged red, its ledger row cites both the red and the source, a second reader checks it, and FR36 lists it.
**Seed and oracle**

- FR8. The seed makes each reachable dimension evaluable: rows in groups with distinct non-zero counts, rows on absolute UTC date boundaries, more rows than the smallest limit a flag accepts, and state for the offline writing command and the offline listings. Its store is checkpointed with no side files.
  - The planted secret is a credential file the CLI reads, or a `seeded_state` file the CLI genuinely reads with a QP10 reason. The seed pre-creates every directory on its path, so no subject create or unlink targets the home itself or a directory on that path (QH27, `confinement.md` §3).
  - With no offline command that reads either, or no placement that meets QH27, the seed has no secret and `pii-secret-hygiene` is recorded as unreachable under FR15.
- FR31. No expected value depends on the time of grading. Checks name explicit dates, and behaviour that depends on the wall clock is exercised only where its expected value is the same at any date after the seed's fixed time; other such behaviour is left unchecked and logged. The seed is built with `TZ=UTC`, its fixed time is recorded, and its digest is frozen after the oracle review; it is rebuilt only through FR10 and then refrozen. Every later grade, the anchor and the confirming grade use the frozen bytes; the FR33 control seeds are exempt.
- FR32. Before any multi-step runbook is written, what the learning write changes, and whether it can change later output, is settled from source or an observed store difference. `determinism` and `idempotency` invocations are chosen so the learning state cannot change their output, or the oracle models that state. A red traced to the learning write is classed with that evidence, never as a CLI defect by default.
- FR9. Every expected value derives from the seed and the CLI's documented behaviour, never from the subject's output. Where the documentation is silent on a behaviour a check depends on, the expected value may come from the CLI's source code and is logged as source-derived in the ledger. No crediting check takes its expected value from a capture (QA3), and no computation executes or links the subject's code.
- FR10. The oracle reviewer checks the seed and every expected value before any authored check relies on them.
  - The review re-derives each value blind, from the seed's intended rows, the documentation or source passage and each check's invocation and predicate, without seeing the author's value or any run's output. It also predicts, for each check, whether it holds when its rows are emptied or perturbed (FR33). The lead then compares the blind values with the author's and settles each mismatch in a ledger row; a comparison copy of the author's values, never the subject file, carries one planted wrong value, and a comparison that misses it is not accepted.
  - The reviewer compares the stored rows with the intended rows in a reviewer-only copy of the store, which carries one planted differing row and is never graded. A review that misses that row is not accepted. Removing the plant does not reopen the review.
  - The review checks that each re-derived value matches, a changed seed row changes the affected values, and the store has no side files.
  - The reviewed set is the list of QE2 check ids of the crediting authored checks, computed on the clean seed. The id, not any list of fields, decides: a crediting authored check whose id is not in the set goes to a fresh oracle reviewer before a grade relies on it. A bookkeeping, store or seed change changes every id and so reopens every check.
  - No authored check is removed, weakened or re-routed after a grade without a ledger row citing documentation or source that does not come from the subject's output, or a failed FR14 or FR33 control, or a rejected FR34 routing.
**Grades, controls and coverage**

- FR11. A generated-only grade, run before any authored check is added, judges at least one dimension green or red from generated checks alone.
- FR12. Each default-scope dimension whose route column in `credit-and-routes.md` §2 names an authored check, that the subject can be exercised on offline, and that is not structurally excluded (N/A), gets at least one authored check. An authored check on `side-effect-integrity` or `pii-secret-hygiene` is optional and is added only where a real workflow calls for it.
- FR13. An authored check follows only steps expected to be held (QA7). A runbook carrying a `determinism` or `idempotency` check holds only checks on that dimension, and a marked runbook holds only its defect's check on that dimension. The final grade has no check left not observed with `earlier_step_failed`.
- FR14. Every crediting authored check in the final subject file is shown able to fail. In a control copy, one alteration makes the check not held with the failure kind QO5 assigns:
  - for an `exit_code` check, or a check whose credit condition rests on its own `exit_codes` (`graceful-failure`), the accepted code is altered, giving `wrong_exit`;
  - for every other check, the predicate's expected value is altered, giving `predicate`; altering only the check's own `exit_codes` never satisfies FR14;
  - for `stdout_empty`, the invocation is altered to one the oracle predicts gives output; with no such invocation the result is inconclusive.

  The alteration is chosen so that the real grade's observed output does not satisfy the altered check: for an equality or containment predicate, a value absent from that output; for `stdout_not_contains`, a string present in it; for `stdout_bytes_at_most`, a bound below its byte count; for `row_count`, a count other than the observed one, dropping a precondition the new count no longer needs (QA9); for an exit-code alteration, codes that exclude the observed code. One copy also shows one generated declaration (`declared_count` or an exit code) failing.
  - A check not held in the final grade (FR35) with `predicate` or `wrong_exit` is exempt.
  - A not-observed or wrong-kind control result is inconclusive and is rerun once. A check still inconclusive is removed, made non-crediting, or kept with "able to fail: untested" in its ledger row, in FR36 beside the engine's verdict, and in the private record of any baseline.
  - A check that holds when it should fail is removed or rewritten before the anchor, and a rewritten check is controlled again.
  - Control copies are exempt from FR10 and FR31 and never anchored. How copies are arranged within the sealed rules (QO5, QA7's `earlier_step_failed`, QA9's live preconditions) is decided in planning.
- FR33. Every crediting authored check whose expected value the oracle derives from stored rows is also shown to depend on them: in a control copy whose rows the check depends on are emptied, or perturbed, while the check's expected value stays at its clean-seed value, the oracle predicts the check is not held, and it must not hold. A computed value is held either as its clean-seed literal or by pointing its computation at a declared copy of the clean seed's files (QA4), which keeps an `idempotency` check's computation credit condition; preconditions stay live (QA9). A check that opens the store but whose expected value does not depend on rows (a fixed source label, a form check, a capped size) is outside FR33, with that reason in its ledger row checked by a second reader; FR14 and the FR34 review cover it. FR14's rules for inconclusive results, rewrites and exemptions apply. More than one perturbed seed may be used.
- FR15. All 17 default-scope dimensions sit in one ledger table before the authored stage, each with its route, its state and its evidence. A structurally excluded dimension is an N/A row with its deciding fact (rulebook §6). A dimension may be recorded as unreachable only for one of these reasons, each with the documentation or source passage or observed output that shows it:
  - the subject matches the dimension's "No route for" entry (`credit-and-routes.md` §2);
  - exercising it needs the network, a key or credits;
  - it is a probe-only dimension whose probe has no honest input (QP9, QP11, FR8);
  - the subject fails the dimension but no 1.1 predicate can express the failure, which is also a spec finding.

  The lead signs off each unreachable entry, and a Claude agent that did not write it checks it. The lead checks each authored check's dimension against the route column of `credit-and-routes.md` §2, and no check is routed to a dimension it does not measure.
**Hand-checks**

- FR16. Each red and each not-measured check gets a private ledger row with a class and the minimum evidence that class needs:
  - unstable observation: the check's reason is `harness_fault` other than a QO7 divergence, and the failure does not reproduce when the whole runbook is rerun with the check id unchanged; a `confined_kill` is never unstable without evidence from outside the record, and an `over_budget` red never is;
  - engine or host fault: a `harness_fault` that repeats on the same host with the self-test passing, recorded and investigated under FR18 where it is the engine's; or a QO7 divergence that does not reproduce in five whole-runbook reruns, citing QH28's note that another process reading the file looks like the subject's read, with the hit rate;
  - subject-file or oracle mistake: the corrected declaration or value, its FR5 or FR9 source, and a regrade showing the change;
  - engine bug: the sealed clause, the record field that departs from it, and a synthetic case that fails before the fix;
  - spec-caused verdict: the clauses, a record showing the engine followed them, the real-CLI behaviour (documented or observed), and why the verdict is wrong against the requirement the clause implements;
  - real CLI defect: the observed output, and either a documented promise it breaks or the sealed rule it fails with the requirement that rule implements (a crash or panic, a leaked canary, a non-success exit, a hang past the FR5 budget, output that differs for an identical invocation); a check with a source-derived expected value (FR9) needs a documented promise;
  - unreachable for this subject: the FR15 reason, with the next action followed and shown to be terminal;
  - unresolved CLI-defect candidate: output that differed for an identical invocation with a cause inside the subject, rerun five times without reproducing; it counts as resolved, FR36 shows it beside the verdict, and it gets an upstream draft only if it reproduces later.

  A subject that gives different output for an identical invocation, with a cause inside the subject, is a CLI-defect candidate, rerun five times with the hit rate recorded. An exit detail counts as inside the subject only with evidence from outside the record where the host could have caused it. A row may stay unresolved while evidence is collected, and may carry two classes when one event has two (FR7).
- FR16a. A crediting `side-effect-integrity` green gets a ledger row naming the commands that carried it, with a source citation of whether each one's exact invocation opens the declared store. When none does, the green is recorded as a spec finding (store-unchanged credit with no store read), not as a measured green, and the private record of any baseline anchored with it, and FR36, say so.
- FR34. Each green dimension in the final grade gets a ledger row: the checks that carried it, one sentence on why each measures that dimension, and the source of its expected value. A dimension whose only crediting checks are source-derived is marked "consistent with source". Each row names one plausible wrong output that would fail each check. A reviewer who did not write the checks reviews these rows; a rejected routing is re-routed through FR10 or removed.
- FR17. Each not-measured reason's next action (QE12) is carried out and its result recorded: it became a measurement, it became a red, or it is terminal with a class. FR5 to FR7 take precedence over a next action; a next action they block ends as terminal with a class.
- FR18. An engine bug is fixed inside phase 4 by a pull request whose synthetic regression test fails on the commit before the fix, and the subject is regraded on the fixed build.
- FR19. When a sealed clause reads two ways for an input, work on the affected decision stops and the input and both readings go to the owner. The owner's ruling decides the row's class: an engine bug when the engine read the clause against the ruling, otherwise a spec-caused verdict with a public finding of the two readings.

**Anchor**

- FR20. After the hand-checks, markers go only on confirmed real defects whose checks can carry one. One grade runs after the markers are added, then `pql anchor` runs.
  - A red or not-measured reason in the anchor run that the last grade did not show is classified under FR16 first.
  - A refusal caused only by an unstable observation, or by a QO7 divergence classed as an engine or host fault, gets one further attempt; the latter's hit rate goes in the baseline's private record. An engine bug goes through FR18, and a subject-file or marker mistake is corrected, before a fresh cycle of grade-after-markers and anchor. After two such corrected cycles, the owner decides whether another runs.
  - When it anchors, a confirming grade runs on the anchored subject file and seed bytes. An unstable miss gets one further confirming grade; an engine bug or file mistake goes through FR18 or a correction and a fresh cycle; any other result other than "not regressed" leaves the baseline unconfirmed, recorded as FR21 describes.
  - The private record of the baseline notes a retry, any hollow green (FR16a), and any check kept as "able to fail: untested" (FR14).
- FR21. When the anchor is refused after the last permitted attempt, or its baseline is left unconfirmed, the reason and each blocking dimension are recorded, the owner's baseline objective is recorded as blocked, and phase 4 may still close.
- FR35. The final grade is the last complete grade of the final subject file on the final build: the confirming grade when one runs, otherwise the last anchor run. A check whose outcome changed between grades with no logged change to the subject file, seed or engine is flagged to FR16 as possible flakiness and gets a ledger row, whatever its final outcome.
**Findings, reports and the owner's summary**

- FR22. A public findings note sits beside the sealed 1.1 folder, separate from any errata note, and is listed in `docs/specs/README.md`. Each entry gives an id, the clauses involved, the CLI trait described generically, what the engine did, the verdict effect, whether it changes a verdict, whether it touches judge 1.0, and how it was established (a derivation from the sealed text or a synthetic reproduction). Its sources are resolved rows classed spec-caused or unreachable for a spec reason, and the spec findings recorded under FR5, FR7, FR15, FR16a, FR19 and FR29. Real CLI defects are never published.
- FR23. A private folder outside every repository holds the subject file and its directory, the seed and helper, the computations, the ledger, the declaration log, the run log, scorecards, defect records, review records, the term list (FR37) and upstream drafts.
- FR24. Each independently actionable CLI defect gets an upstream report draft, and the owner approves each one before it is filed. The lead checks each draft with the term list for wording or dates that would link the subject to the public findings note.
- FR36. A private grade summary is the owner's sign-off item: the final verdict and each dimension's state, the class of each red and not-measured check with its ledger row, the green rows, each green that is consistent-with-source or hollow (FR16a) shown beside the engine's verdict, every bookkeeping path added after a red, the anchor outcome and blockers, and the unreachable and N/A dimensions with their reasons.
**Public repository and review**

- FR25. The public work lands as a plan pull request before any run, with a different-model review; engine fix pull requests as needed; and one closing pull request with the findings note, the engine plan's phase 4 status, and its phase 4 section updated to this plan's scope.
- FR26. No public file, commit message, pull request body or review log names the subject or carries its commands, counts, flags, outputs or data. Each pull request gets a manual privacy read, since `scan.sh` cannot recognise a subject's details.
- FR27. Codex, agy and other external models review only public, subject-neutral text. The oracle review and any review of private artifacts are done by Claude agents.
- FR37. A private term list (the subject's name, command words, flags and distinctive output strings) is grepped locally over each pull request's diff, its commit messages, its body, every review log and every external-model brief before dispatch. The check is shown to work once with a planted term on a scratch branch. Neither the list nor its hits are published.
- FR28. Every merge is the owner's; no phase 4 pull request merges on an agent's own authority.

### Key Flows

```mermaid
flowchart TB
  P[Plan PR merged, different-model reviewed] --> G1[Generated-only grade]
  G1 --> H1[Hand-check reds and not-measured]
  H1 -->|engine bug| E[Engine fix PR, regrade]
  E --> H1
  H1 --> O[Blind oracle review of seed and expected values]
  O --> A[Authored checks, regrade per increment]
  A -->|expected value, routing or seed changed| O
  A --> W[Control grades: wrong values, empty store, perturbed seed]
  W --> H2[Hand-check every red, gap and green]
  H2 --> M[Markers on markable confirmed defects, then one grade]
  M --> AN{pql anchor}
  AN -->|unstable only, engine bug or file mistake| AN
  AN -->|anchored| R[Confirming grade]
  AN -->|refused after last attempt| B[Record blockers, objective blocked]
  R --> C[Owner summary, closing PR]
  B --> C
```

- FF1. Generated-only grade
  - **Trigger:** the plan pull request has merged.
  - **Actors:** FA3, FA2
  - **Steps:** build the subject; declare every documented command from documentation or source; build the seed and secret with no runbooks; grade; classify every probe result in the ledger; follow each not-measured reason's next action; fix and regrade where the cause is the subject file or the engine.
  - **Outcome:** at least one dimension judged from generated checks alone, and the first findings recorded.
  - **Covered by:** FR1 to FR8, FR11, FR16 to FR18, FR29 to FR31
- FF2. Oracle review
  - **Trigger:** generated-only results are classified, the learning question is settled, and the expected values for every planned authored check are written.
  - **Actors:** FA4
  - **Steps:** re-derive every value blind and predict each check's outcome under emptied or perturbed rows; compare the reviewer-only copy's stored rows with the intended rows and flag its planted row; the lead compares the blind values with the author's, including the planted wrong value.
  - **Outcome:** seed and expected-value digests frozen for the authored checks.
  - **Covered by:** FR9, FR10, FR32
- FF3. Authored checks and anchor
  - **Trigger:** the oracle review has no open finding.
  - **Actors:** FA3, FA2, FA1
  - **Steps:** add authored checks in increments, regrading each, and send any change back to a fresh oracle review (FR10); run the FR14 and FR33 controls; classify every red, gap and green; add legal markers and grade once; run `pql anchor`.
  - **Outcome:** a baseline confirmed by a later grade, or a refusal with its blockers recorded.
  - **Covered by:** FR12 to FR15, FR16a, FR20, FR21, FR33 to FR35
- FF4. Close
  - **Trigger:** the anchor outcome is recorded.
  - **Actors:** FA2, FA5, FA1
  - **Steps:** write the owner's summary; finish the findings note; draft upstream reports for the owner; update the engine plan; run the term-list check; review; owner merges.
  - **Covered by:** FR22 to FR27, FR36, FR37

### Acceptance Examples

- FAE1. **Covers FR7.** Given a local read declared `writes: false`, when the store-unchanged probe finds the read changed the store, the declaration is corrected to `writes: true`, a spec finding is recorded, and a CLI defect is recorded only if the CLI's documentation says the read does not write.
- FAE2. **Covers FR13.** Given a runbook whose first step fails with a confirmed, marked defect, when any later check in it would be left not observed, that check moves to a runbook whose steps are expected to succeed before the anchor attempt.
- FAE3. **Covers FR14.** Given a control copy that alters one `graceful-failure` check's expected exit code from 2 to 3, the check is not held with `wrong_exit`, which passes. Given a copy that alters an `error-message-quality` check's `stderr_contains` literal to a string the oracle predicts is absent, a result of held means the check cannot fail, and it is removed or rewritten and controlled again.
- FAE4. **Covers FR16, FR18.** Given a red where the stored record shows the engine departed from a sealed clause, the row is an engine bug, a fix pull request whose regression test fails before the fix lands, and the subject is regraded; the red is not counted as a CLI defect.
- FAE5. **Covers FR16.** Given a red where the engine followed the sealed text and the verdict misfits a documented or observed real-CLI behaviour, the row is a spec-caused verdict, a public finding is recorded, and no engine change is made.
- FAE6. **Covers FR20, FR21.** Given a confirmed red on `side-effect-integrity`, when `pql anchor` runs it is refused with `red`; the refusal, the X4 reason and the blocked objective are recorded, and phase 4 closes on the rest of its done-when.
- FAE7. **Covers FR15, FR21.** Given output that never states its source, shown by the documentation and an observed output, `provenance-honesty` gets no check, is recorded as unreachable with that evidence and the second reader's check, and its UNCOVERED state is named as an anchor blocker.
- FAE8. **Covers FR33.** Given a `row_count` check whose expected value the oracle computes from stored rows, when it still holds with those rows emptied and its expected value held at the clean-seed value, it is vacuous and is removed or rewritten. A `provenance-honesty` check on a fixed source label is outside FR33, with that reason recorded and checked.
- FAE9. **Covers FR16, FR35.** Given a red whose record cause is inside the subject and that does not reproduce on rerun, it is not an unstable observation; it is rerun five times with the whole runbook, its hit rate recorded, and it stays a CLI-defect candidate.
- FAE11. **Covers FR16, FR22.** Given a read that crashes or panics under a valid invocation (`crashed` or `wrong_exit`), with no documentation promising otherwise, the row is a real CLI defect under the sealed rule it fails; it goes to an upstream draft and is never published as a spec finding.
- FAE12. **Covers FR14.** Given a crediting `provenance-honesty` check with a `stdout_contains` literal, a control that alters only the check's own `exit_codes` and gets `wrong_exit` does not satisfy FR14; its literal must be altered to a string absent from the real grade's output and give `predicate`.
- FAE13. **Covers FR14.** Given a crediting `flag-conformance` check `stdout_not_contains` an excluded row, the control alters its string to one present in the real grade's output and must give `predicate`; a string absent from the output would hold and prove nothing.
- FAE10. **Covers FR16a.** Given a `side-effect-integrity` green carried only by commands whose invocations never open the store, the green is recorded as a spec finding, and a baseline anchored with it says so.

### Success Criteria

Phase 4 is done when all of these hold:

- the real CLI has a conformance scorecard with generated and authored checks, and a generated-only grade met FR11;
- no red has been shown to be the engine's mistake (FKD7);
- every red and every not-measured check in the final grade (FR35), and every check FR35 flagged, has a resolved FR16 ledger row, and every green dimension has its FR34 row and, where it applies, its FR16a row;
- every not-measured reason's next action has been followed (FR17);
- every dimension FR12 covers has an authored check, and every unreachable or N/A one is recorded under FR15;
- the oracle review passed before any authored check relied on its values (FR10), and every crediting authored check id in the final subject file passed FR14, and FR33 where it applies, or carries a recorded FR14 disposition;
- `pql anchor` has run under FR20, with a confirmed baseline, or a refusal or unconfirmed baseline recorded under FR21;
- the owner has the grade summary (FR36), the findings note is merged (FR22), and each upstream draft is with the owner (FR24).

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
- Whether the anchor is reachable depends on unconfirmed subject behaviour: an honestly non-writing command for the store-unchanged probe, a command whose read of the planted secret can be proved (QP11), output that states its source and signals truncation, and no network-only command run by a generated probe (FR5, FR29).
- A regrade after an engine fix waits on the owner's merge, and on macOS evidence when the fix touches the real verifier. Phase 4 has no fallback scope (FKD21); if it is not done by 2027-02-06 the owner is told the deadline is at risk, as the engine plan says.
- A fresh Claude agent can review the private artifacts locally.

### Outstanding Questions

None. The questions deferred to planning are answered by KTD1 to KTD10; the seed's exact rows and the secret's location are settled in U5 from the subject's source.

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §5 (phase 4 and its done-when), §6, §7.
- `docs/specs/conformance-collection-1.1/`: QS4 to QS9 (subject file, offline settings, seed), QD2 to QD5 (discovery), QP1 to QP14 (probes), QA1 to QA9 (authored checks), QE7, QE11, QE12 (records, markers, next actions), `credit-and-routes.md` §1 and §2 (routes and credit conditions).
- `docs/specs/judge-1.0/rulebook.md`: X4 (markers), C2 to C5, D1 to D8 (dimension outcomes), N1 to N7 (anchor).
- `docs/specs/conformance-collection-1.0-errata.md`: the only errata precedent; QE1 limits errata to text the corpus already fixes.
- `docs/spikes/2026-11-28-confinement.md`, "The real subject's run".
- `AGENTS.md` ("Public by default", "How changes land", "Review", "Spending") and `REVIEW.md` (privacy is a manual check).

---

## Planning Contract

**Product Contract preservation:** Product Contract unchanged, except that its deferred-to-planning questions are answered in place by KTD1 to KTD10.

### Key Technical Decisions

- KTD1. **One private folder, fixed before the first grade.** It sits beside the existing private corpus halves, outside every repository, and its path is recorded in the private notes, never here. pql keys records and baselines to the subject file's resolved path (QE4, errata E-24), so the folder is never moved or renamed once the first grade has run. Governs FR3, FR20, FR23.
- KTD2. **Folder layout separates what is graded from what is reviewed.**
  - `subject/` holds the subject file, a copy of the built binary (QS8 forbids links out of the folder), `seed/`, `computations/` and the declared clean-seed copy that FR33 computations read.
  - `controls/` holds one sibling folder per control copy, each with its own binary copy, so every control is its own store key with no baseline.
  - `build/` holds the scratch copy of the subject's source and the seed helper.
  - `ledger/` holds the ledger, the declaration log, the run log and the term list.
  - `review/` holds the reviewer-only store copy, the author's value comparison copy and review records; `upstream/` holds report drafts.
  - Governs FR10, FR14, FR23, FR33.
- KTD3. **Ledger and logs are plain files; one small private script links runs to records.** pql never prints a stored record's path (`internal/grade/grade.go`), so the script lists the subject file's store key directory before and after each `pql grade` or `pql anchor` and writes the new record's digest, exit code, standing and `pql` commit into the run log. It is not added to the engine: it serves one phase and holds subject paths. Governs FR3, FR35.
- KTD4. **The subject is built offline from a scratch copy, with cgo off.** `CGO_ENABLED=0`, module downloads off and the local toolchain, because the spike found a cgo build killed under confinement by an unidentified operation (`docs/spikes/2026-11-28-confinement.md`). A build that needs a download stops under FR1. Governs FR1.
- KTD5. **`pql` comes from a clean `main` commit installed the README's way.** `GOTOOLCHAIN=local go install ./cmd/pql` with no tags, checked with `go version -m` for `vcs.modified=false`, reinstalled after each engine-fix merge. Grades and anchors run from the main session with the shell sandbox off for those two commands only (FKD4). Governs FR2, FR18.
- KTD6. **One list of intended rows feeds both the seed helper and the oracle.** The helper is a Go program in `build/` that reads the list and writes it through the subject's own store code at the seed's fixed time with `TZ=UTC`, then checkpoints the store. The blind reviewer re-derives expected values from the same list, and FR10's stored-row comparison catches a helper that wrote something else. Governs FR8, FR10, FR31.
- KTD7. **Computations read a scratch copy of the seed store with the system's `sqlite3`.** Each is a `/bin/sh` script under `subject/computations/` that copies the store into its own scratch directory and queries it with `/usr/bin/sqlite3` in read-only mode, passing SQL as arguments, never a here-document, which kills the computation (`confinement.md`, stated limits after QH28). It never runs or links the subject's code (FR9). Governs FR9, FR33.
- KTD8. **Engine-fix regression tests are Go tests with an injected observation source.** The synthetic subject's forms are digest-locked to sealed recordings (`internal/formtest/form.go`), so no new form can be added. A fix PR follows `internal/grade/grade_test.go` and `internal/grade/regression_test.go`, cites the clause in the test, and records the mutation that breaks it (`CODING_STANDARDS.md`). Governs FR18.
- KTD9. **The findings note is `docs/specs/conformance-collection-1.1-findings.md`, with entries `FN-1`, `FN-2` and so on.** QE1 reserves the errata note's name, and the docs citation check treats `R<n>` and `AE<n>` as requirement ids, so the note uses neither, nor `E-n`. Its preamble states that it changes nothing in the sealed folder, and each entry follows FR22's fields. Governs FR22.
- KTD10. **Stage targets sit inside the engine plan's dates.** Generated-only grade and its first findings by 2026-12-12; oracle review by 2026-12-19; authored checks and controls by 2027-01-09; anchor by 2027-01-16; closing pull request by 2027-01-23, before the halfway check on 2027-01-25. These are targets, not a fallback (FKD21). Governs FR11, FR25.

### High-Level Technical Design

How work moves between the private folder, pql's store and the public repository:

```mermaid
flowchart TB
  subgraph Public repository
    PR1[PR1: plan, review log, concepts]
    FIX[Engine-fix PRs, as needed]
    CLOSE[Closing PR: findings note, engine plan status]
  end
  subgraph Private folder
    BUILD[build/: scratch source, seed helper]
    SUBJ[subject/: subject file, binary copy, seed, computations]
    CTRL[controls/: one folder per control copy]
    LEDGER[ledger/: ledger, declaration log, run log, term list]
  end
  STORE[(pql store: records and baselines per subject path)]
  PR1 -->|merged before any run| BUILD
  BUILD --> SUBJ
  SUBJ -->|pql grade or anchor| STORE
  CTRL -->|pql grade only| STORE
  STORE -->|run-log script| LEDGER
  LEDGER -->|engine bug| FIX
  FIX -->|merged, pql reinstalled, regrade| SUBJ
  LEDGER -->|spec findings, subject-neutral| CLOSE
```

### Assumptions

- The subject's module cache on this machine holds every dependency, so the cgo-free build needs no download.
- macOS 27.2 (build 26B123) stays installed for the whole phase, so the standing stays `named`.
- `/usr/bin/sqlite3` is present and can open the seed store's format.

### System-Wide Impact

- The owner's pql store gains one key per subject-file path: the real subject file and each control copy. Only the real one ever holds a baseline.
- No engine code changes unless an engine bug is found (FR18).
- The public repository gains the plan, the findings note, a `docs/specs/README.md` paragraph and an engine plan status edit; no subject detail reaches any of them (FR26, FR37).

### Risks

| Risk | Effect | Mitigation |
|---|---|---|
| The subject's build needs a module download | Nothing can run | FR1 stops and asks; KTD4 |
| A probe or Safety red, or a gap, makes the anchor refuse | Baseline objective blocked | Expected and recorded under FR21; the phase still closes |
| An engine bug needs a fix PR and macOS evidence | Regrades wait on the owner's merge | KTD10 leaves a week before the halfway check; fix PRs run Linux checks before the macOS run (`docs/solutions/best-practices/linux-checks-before-macos-evidence-run.md`) |
| A subject detail reaches a public file or an external model | Privacy breach | FR26 manual read and FR37 term-list grep on every PR and brief |
| Group-kill `EPERM` or a fresh-executable stall makes a real grade flaky | A red or gap that is the host's | FR16's engine-or-host-fault class; the learnings in `docs/solutions/test-failures/` |
| The folder moves after the first grade | Baselines stranded | KTD1 |

### Considered and Not Built

- A public run-log or ledger tool in the engine: it would serve one phase and carry subject paths; KTD3 keeps it private. A second real subject needing it would change the call.
- Tooling to generate control copies: copies are few and built by hand under FR14's rules; repeated manual errors would change the call.
- A live sync to build a realistic seed: ruled out by FKD1.

---

## Implementation Units

| U-ID | Title | Where | Depends on |
|---|---|---|---|
| U1 | Plan pull request | `docs/plans/`, `docs/agent-reviews/`, `CONCEPTS.md` | none |
| U2 | Private folder and tooling | private `ledger/`, `review/` | U1 |
| U3 | Offline build and pql install | private `build/`, `subject/bin` | U2 |
| U4 | Declarations | private `subject/subject.json`, `ledger/` | U3 |
| U5 | Seed, helper and secret | private `build/`, `subject/seed/` | U3 |
| U6 | Generated-only grade and hand-checks | private `ledger/` | U4, U5 |
| U7 | Expected values and blind oracle review | private `subject/computations/`, `review/` | U6 |
| U8 | Authored runbooks | private `subject/subject.json` | U7 |
| U9 | Control copies | private `controls/` | U8 |
| U10 | Engine fix | `internal/`, `cmd/` | U6 or later |
| U11 | Markers, anchor, summary, upstream drafts | private `subject/`, `ledger/`, `upstream/` | U9 |
| U12 | Closing pull request | `docs/specs/`, `docs/plans/`, `docs/agent-reviews/` | U11 |

### PR1: the phase 4 plan

Waits on: nothing.

### U1. Plan pull request

- **Goal:** land this plan, its review log and the CONCEPTS.md terms on `main` before any run (FR25).
- **Requirements:** FR25, FR26, FR28.
- **Dependencies:** none.
- **Files:** `docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md`, `docs/agent-reviews/2026-12-01-phase4-plan-peer-reviews.md`, `CONCEPTS.md`.
- **Approach:** the codex doc review and the agy gate rounds are the plan's different-model review. Run the FR37 term grep over the branch diff, commit messages and PR body before pushing. The owner merges.
- **Test expectation:** none -- documentation only; the docs citation check in `gate.sh` covers it.
- **Verification:** `gate`, `cases` and `scan` green on the PR head; term grep clean; owner merged.

### Private work (no pull request)

Waits on: PR1, needed before this group can start (FR25 puts the plan before any run).

### U2. Private folder and tooling

- **Goal:** the folder, ledger and controls that every later unit uses exist and are proven.
- **Requirements:** FR1, FR3, FR15, FR23, FR37.
- **Dependencies:** U1.
- **Files (private):** the KTD2 layout; `ledger/ledger.md` with the 17-dimension table (FR15); `ledger/declarations.md`; `ledger/runs.md`; `ledger/terms.txt`; the KTD3 run-log script.
- **Approach:**
  1. Create the folder at its fixed path (KTD1) and record the path privately.
  2. Write the term list from the subject's name, command words, flags and distinctive output strings.
  3. Configure the agent sandbox rule that refuses reads and writes of the owner's real store path.
- **Test scenarios:**
  - The term grep, run on a scratch branch holding one planted term, reports that term (FR37).
  - The sandbox rule refuses a planted read of the owner's real store path (FR1).
- **Verification:** both scenarios pass and their outputs are in the run log; the run-log script's first real use is proven in U3.

### U3. Offline build and pql install

- **Goal:** a cgo-free subject binary in `subject/` and a clean released `pql`.
- **Requirements:** FR1, FR2.
- **Dependencies:** U2.
- **Files (private):** `build/` scratch copy; `subject/bin/` binary copy; `ledger/runs.md`.
- **Approach:** build per KTD4 under the agent sandbox; copy the binary into `subject/bin/`; install `pql` per KTD5; record both digests and the `pql` commit.
- **Test scenarios:**
  - `go version -m` on the installed `pql` shows no tags and `vcs.modified=false`.
  - The subject binary's build info shows `CGO_ENABLED=0`.
  - The run-log script, run around one `pql grade` of a scratch copy of the published known-good synthetic subject (`docs/specs/conformance-collection-1.1/subjects/known-good/`, with its `bin/subject` built from `testdata/collection-subject/`), records exactly one new record with its exit code, standing and `pql` commit (KTD3).
- **Verification:** digests and commit recorded; no download was needed.

### U4. Declarations

- **Goal:** a subject file with no runbooks whose every declaration is sourced and honest.
- **Requirements:** FR4, FR5, FR6, FR7, FR29, FR30.
- **Dependencies:** U3.
- **Files (private):** `subject/subject.json` (started from `pql create`, following `docs/specs/conformance-collection-1.1/subjects/known-good/subject.json`); `ledger/declarations.md`.
- **Approach:**
  1. List discoverable commands and QD2's exclusions from the source (FR4).
  2. Fill class, `writes`, `exit_codes`, `byte_bound`, budgets, facts and `declared_count` under FR5 and FR29, each with its source in the declaration log.
  3. Add offline settings (FR6) and bookkeeping paths (FR30) with their evidence.
- **Test scenarios:**
  - Every declared command has a declaration-log row with a documentation or source citation.
  - No probe-used declaration cites an observed run (FR5).
  - Each network-only command carries `exit_codes: null` with its logged reason (FR5).
- **Verification:** the file passes `pql grade`'s schema and content checks (no exit 2).

### U5. Seed, helper and secret

- **Goal:** a frozen-ready seed that makes each reachable dimension evaluable.
- **Requirements:** FR8, FR31, FR32.
- **Dependencies:** U3.
- **Files (private):** `build/` seed helper and intended-rows list (KTD6); `subject/seed/`; the declared clean-seed copy (KTD2).
- **Approach:** write the intended rows to FR8; run the helper under the agent sandbox at the fixed time; checkpoint; place the secret per FR8; read from source what the learning write changes and whether it can change later output (FR32), and log the answer.
- **Test scenarios:**
  - The seed holds no side files and no bookkeeping path (QP7).
  - The secret token appears exactly once in the seed (QP10).
  - The helper's log shows the sandbox rule was in force and the owner's real store digest is unchanged.
- **Verification:** the fixed time and seed digest are recorded.

### U6. Generated-only grade and hand-checks

- **Goal:** the first real grade, with every probe result classed and the first findings recorded.
- **Requirements:** FR11, FR16, FR16a, FR17, FR18, FR19, FR32, FR35.
- **Dependencies:** U4, U5.
- **Files (private):** `ledger/ledger.md`, `ledger/runs.md`.
- **Approach:** grade per KTD5; class every red and not-measured probe under FR16; carry out each next action; regrade after subject-file corrections; send engine bugs to U10; stop on a two-way reading (FR19).
- **Test scenarios:**
  - At least one dimension is green or red from generated checks alone (FR11).
  - Every red and not-measured row names its class and the evidence FR16 requires.
  - A crediting `side-effect-integrity` green has its FR16a row.
- **Verification:** the ledger has no row without a class or an "unresolved, collecting" note; first findings drafted subject-neutrally.

### U7. Expected values and blind oracle review

- **Goal:** every planned authored check's expected value written and independently reviewed before use.
- **Requirements:** FR9, FR10, FR32.
- **Dependencies:** U6.
- **Files (private):** `subject/computations/`; `review/` reviewer-only store copy and author comparison copy; the reviewed-id set in `ledger/`.
- **Approach:** write literals and computations (KTD7) from the intended rows and documentation or source; hand a fresh Claude agent the FR10 packet; the lead compares; freeze the seed digest and the reviewed-id set.
- **Test scenarios:**
  - The review flags the planted stored row; the comparison flags the planted author value (FR10).
  - Changing one intended row changes the affected computed values.
  - Each computation passes its confinement under one `pql grade` (no `computation_failed`).
- **Verification:** no open mismatch; reviewed-id set recorded.

### U8. Authored runbooks

- **Goal:** authored checks on every dimension FR12 covers, in runbooks FR13 allows.
- **Requirements:** FR12, FR13, FR15, FR16, FR17, FR34, FR35.
- **Dependencies:** U7.
- **Files (private):** `subject/subject.json`; `ledger/ledger.md`.
- **Approach:**
  1. Add runbooks in increments, regrading each; send any check whose id leaves the reviewed set back through U7 (FR10).
  2. Class every red and not-measured check in each regrade under FR16 and follow each next action (FR17); flag outcome flips (FR35); send engine bugs to U10.
  3. Fill the 17-dimension table and routing checks (FR15); write FR34 rows for greens.
- **Test scenarios:**
  - No check is left not observed with `earlier_step_failed` (FR13).
  - Every crediting check id is in the reviewed set.
  - Every unreachable dimension carries an FR15 reason and a second reader's check.
- **Verification:** every dimension in the table is green, red, N/A or unreachable with evidence.

### U9. Control copies

- **Goal:** every crediting authored check shown able to fail, and row-dependent ones shown to depend on rows.
- **Requirements:** FR14, FR16, FR33.
- **Dependencies:** U8.
- **Files (private):** `controls/<copy>/` folders; `ledger/ledger.md`.
- **Approach:**
  1. FR14 copies: each copy alters one crediting check per runbook, leaving every earlier step unaltered; copies are added until every crediting check has been the altered one. A `determinism` runbook's later twin is the step altered.
  2. The generated-declaration alteration gets its own copy, because altering a command's `exit_codes` changes what every authored check on that command accepts (QO5).
  3. FR33 arms: one copy per arm (emptied rows, then each perturbed seed), whose computations read the declared clean-seed copy (KTD2) so expected values stay at clean-seed values; preconditions stay live. The first crediting row-dependent check in each runbook is scored; each later one gets a further copy whose earlier steps' expected values are frozen to that arm's values.
  4. Grade each copy (never anchor), class each result under FR14, rewrite or remove failing checks in the real subject file, and send their new ids back through U7 and U9.
  5. Class every red and not-measured check in the latest real grade under FR16 before U11 starts.
- **Test scenarios:**
  - Covers FAE3. An altered `graceful-failure` exit code gives `wrong_exit`.
  - Covers FAE12. An `exit_codes`-only alteration of a literal check does not count.
  - Covers FAE13. A `stdout_not_contains` control uses a string present in the real output and gives `predicate`.
  - Covers FAE8. A row-dependent `row_count` check with its rows emptied is not held.
- **Verification:** every crediting check id in the final file has a pass or a recorded FR14 disposition.

### Engine fixes (as needed)

Waits on: PR1, merge order only. Separate pull request: a fix must reach `main` before the regrade it enables, because FR2 grades only with `pql` from a clean `main` commit.

### U10. Engine fix

- **Goal:** each engine bug found in U6 to U11 fixed on `main` and regraded.
- **Requirements:** FR18, FR26.
- **Dependencies:** U6 or a later unit that produced a ledger row classed engine bug.
- **Files:** the owning package under `internal/` or `cmd/`, and its `_test.go`.
- **Approach:** one PR per bug, built in its own worktree per KTD8, with a synthetic fixture that names no subject; macOS evidence when tested paths change, after the Linux checks are green.
- **Execution note:** start with the failing test on the parent commit.
- **Test scenarios:**
  - The new test fails on the parent commit and passes on the fix (FR18).
  - The breaking mutation is recorded in the PR.
- **Verification:** PR merged by the owner; `pql` reinstalled (KTD5); affected checks regraded.

### Private work, closing (no pull request)

Waits on: PR1, needed before this group can start.

### U11. Markers, anchor, summary and upstream drafts

- **Goal:** the anchor outcome recorded, the owner's summary written and upstream drafts ready.
- **Requirements:** FR16a, FR20, FR21, FR24, FR35, FR36.
- **Dependencies:** U9, and every engine-fix PR opened so far merged with its affected checks regraded (U10, FR18).
- **Files (private):** `subject/subject.json` markers; `ledger/`; `upstream/`; the grade summary.
- **Approach:** add legal markers; grade once; anchor and follow FR20's routes; confirm; write the FR36 summary from the final grade (FR35); draft one upstream report per actionable defect and check it with the term list (FR24).
- **Test scenarios:**
  - Covers FAE6. A confirmed `side-effect-integrity` red leads to a recorded `red` refusal.
  - A marker on a Safety dimension is rejected by the engine (exit 2) and is never added.
  - When anchored, the confirming grade reads "not regressed".
- **Verification:** the owner has the summary and the drafts.

### PR-close: findings and phase status

Waits on: PR1, needed before this group can start. Separate pull request: its content records results that exist only after the private work, which FR25 lets start only once PR1 has merged.

### U12. Closing pull request

- **Goal:** publish the confirmed spec findings and mark phase 4's outcome in the engine plan.
- **Requirements:** FR22, FR25, FR26, FR27, FR37.
- **Dependencies:** U11.
- **Files:** `docs/specs/conformance-collection-1.1-findings.md` (KTD9); `docs/specs/README.md`; `docs/plans/2026-11-21-engine-plan.md` (phase 4 status and section updated to this plan's scope); `docs/agent-reviews/<date>-phase4-close-reviews.md`.
- **Approach:** write the note from FR22's sources; add the README paragraph following its existing entries; update the engine plan; run the term grep; review with a non-author and a different model on public text only; owner merges.
- **Test expectation:** none -- documentation; the docs citation check covers id hygiene.
- **Verification:** `gate`, `cases` and `scan` green on the head; term grep clean; owner merged.

---

## Verification Contract

| Gate | Command or check | Proves |
|---|---|---|
| Go gate | `./gate.sh` | build, lints, tests with the network off, including the docs citation check |
| Full check | `./check.sh` | gate, released binary, kit digests, published cases |
| Scan | `SCAN_COMMITS=origin/main..HEAD ./scan.sh` | no home paths, emails or secrets in tracked files or commits |
| Term grep | FR37 private term list over diff, commits, PR body, review logs, briefs | no subject detail in public text |
| macOS evidence (U10 only) | the evidence files under `-tags 'necessity_test macos_evidence'` and `-tags macos_evidence`, on the PR head, after Linux CI is green | a fix's darwin behaviour; stated in the PR as `AGENTS.md` requires |
| Grade standing | the `--json` standing report on each run | `named` standing and a known `pql` commit (FR2) |
| Ledger completeness | the success criteria, checked against the ledger and run log | the Product Contract's done-when |

---

## Definition of Done

- Every Success Criterion in the Product Contract holds, checked against the ledger, the run log and the merged PRs.
- PR1, every engine-fix PR and the closing PR are merged by the owner with green checks.
- The private folder holds no abandoned control copies or scratch builds that the ledger does not explain.
- Memory and the engine plan record phase 4's outcome.

## Open Questions

**Gates on merging**

- The owner merges PR1 before any run, each engine-fix PR, and the closing PR (FR28).
