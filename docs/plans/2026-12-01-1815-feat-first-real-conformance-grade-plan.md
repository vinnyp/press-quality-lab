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

**Deferred to Planning**

- Where the private folder lives and how it is laid out.
- Target dates for each stage inside the 2027-01-25 and 2027-01-30 marks.
- The seed's exact rows and the planted secret's location.
- How the ledger, declaration log, run log and term list are kept.
- The findings note's file name and entry format beside the sealed folder.
- How the engine plan's phase 4 section is reworded to this plan's scope.

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §5 (phase 4 and its done-when), §6, §7.
- `docs/specs/conformance-collection-1.1/`: QS4 to QS9 (subject file, offline settings, seed), QD2 to QD5 (discovery), QP1 to QP14 (probes), QA1 to QA9 (authored checks), QE7, QE11, QE12 (records, markers, next actions), `credit-and-routes.md` §1 and §2 (routes and credit conditions).
- `docs/specs/judge-1.0/rulebook.md`: X4 (markers), C2 to C5, D1 to D8 (dimension outcomes), N1 to N7 (anchor).
- `docs/specs/conformance-collection-1.0-errata.md`: the only errata precedent; QE1 limits errata to text the corpus already fixes.
- `docs/spikes/2026-11-28-confinement.md`, "The real subject's run".
- `AGENTS.md` ("Public by default", "How changes land", "Review", "Spending") and `REVIEW.md` (privacy is a manual check).
