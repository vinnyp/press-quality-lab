---
title: Simpler Grading and Specifications - Plan
type: refactor
date: 2026-12-28
topic: simplify-grading-and-specs
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Simpler Grading and Specifications - Plan

Ids in this plan carry a `W` prefix (WR, WKD, WF, WAE), so the repository's citation check does not read them as the requirements' R, F and AE numbers.
"The private half" is the set of test cases and seeded mistakes that is kept outside every repository today.

## Goal Capsule

- **Objective.** Someone other than the owner can take a new specification version from first draft to ready for approval, on an ordinary Linux or Mac laptop.
- **Means.** Offline grades without confinement, tested by real runs (KTD1), one current folder for each specification with versions marked by tags (WKD6), and every test case public and run by CI (WKD5).
- **Product authority.** The owner approves each version, and approves publishing the private half before it happens. This plan approves neither.
- **Open blockers.** None.
- **Execution profile.** Ten pull requests, listed under Implementation Units. Each boundary comes from a project rule or an owner decision. The first is a trial.
- **Stop conditions.** Stop and return to the owner if the trial (U3) fails its pass rule, if the rules can be read two ways, if private content could reach a remote unapproved, or if CI cannot stay within WR37's limit without skipping cases.
- **Who finishes.** The implementer takes each pull request to green and reviewed. The decisions listed at the end of Definition of Done stay with the owner.

---

## Product Contract

### Summary

An offline grade runs the tool in a temporary home, judges its output, and compares files before and after, the same way on Linux and Mac.
The confinement, the named list, the published confinement suite and the `promotion` check are removed.
Each specification becomes one folder that pull requests edit, and CI runs every case, including those that are private today.

### Problem Frame

A change to `pql`'s checks cannot be finished by anyone but the owner. Three things stand in the way.

The first is the Mac. An offline grade measures only on an arm64 Mac, because it depends on macOS confinement. A new collection version also needs macOS evidence before it is sealed. The confinement suite alone takes about 2 hours 20 minutes, and it is one of several runs.

The second is the private half. For collection 1.5 the engine is scored against 314 cases and 246 seeded mistakes that contributors cannot see or run. The judge and steering specifications have private sets of their own.

The third is size. Each version is a full copy of the one before. Collection 1.5 lists 5,634 files, and 3,616 of them are identical to 1.4's, so a reviewer cannot easily see what a version changes.

Certification is the visible part of this cost, but not the cause. A release that is not named is graded with the same verdicts and exit codes as one that is. The named list exists to vouch for the confinement, so it has no purpose without it.

### Key Decisions

- WKD1. **Remove the confinement and certification together** (session-settled: user-directed — chosen over removing certification alone, or keeping an optional confinement: the first keeps offline grading on the Mac, and the second leaves two offline modes to maintain). Governs WR1, WR2, WR13.
- WKD2. **Test only local deletes** (session-settled: user-directed — chosen over a stand-in server for remote deletes, never running the confirmed delete, or dropping the check: nothing would stop a confirmed remote delete from reaching a real service). Governs WR8, WR9.
- WKD3. **Trust the tool about the network, and say so** (session-settled: user-directed — chosen over a declaration for each command, or proxy settings that discourage network use: it matches how live grades state what they cannot see). Governs WR4, WR5.
- WKD4. **A contributor can finish a whole version** (session-settled: user-directed — chosen over limiting contributors to single checks or to bug fixes: the owner's part should be approval alone). Governs WR16 to WR24.
- WKD5. **Publish the private half** (session-settled: user-directed — chosen over keeping it as an advisory or an approval step, or retiring it: contributors can then run everything). The cost is accepted: it no longer catches code written to fit cases its author can see. Governs WR20 to WR22.
- WKD6. **One folder for each specification, with tagged versions** (session-settled: user-directed — chosen over folders that hold only changes, or full copies: a pull request then shows exactly what changed). Governs WR16 to WR19.
- WKD7. **Keep the planted-secret check with weaker proof.** Dropping it would lose the only offline check that a tool does not print a secret it reads. Governs WR10.
- WKD8. **Do not run commands that change a remote service** (session-settled: user-approved — chosen over running them and stating the risk: the confinement blocks these calls today, and nothing else would). This declaration is about changing remote data, not about using the network, which WKD3 still leaves to trust. Governs WR8, WR9.
- WKD9. **A declared remote command does not block green, through a new judge version** (session-settled: user-directed — chosen over a result of not fully measured under the present judge: a tool with remote commands can then still pass offline). The judge gains a state for a dimension that was not checked because its commands are remote. Governs WR9, WR31.
- WKD10. **Ask before an offline grade runs** (session-settled: user-approved — chosen over a warning alone: the tool runs with the user's own privileges, and live grades already need approval). Governs WR6.
- WKD11. **Run seeded mistakes before a version is approved, not on every pull request** (session-settled: user-approved — chosen over running all of them in CI each time: they are written descriptions today, and each needs its own build and test run). Governs WR22, WR27.
- WKD12. **One independent review for each version** (session-settled: user-approved — chosen over keeping every independent step used today: the contributor can arrange it alone). The cost is accepted: less protection against a rule that can be read two ways. Governs WR30.
- WKD13. **Ask every command for help, and warn** (session-settled: user-directed — chosen over not asking remote and undeclared commands: discovery then finds every command, as today). The cost is accepted: a tool that ignores `--help` runs the command for real. Governs WR32.
- WKD14. **The rules decide a version, not the engine** (session-settled: user-approved — chosen over tagging each engine fix: a fix can then reach users without a new approval). Governs WR26.
- WKD15. **Publish the private sets of all three specifications** (session-settled: user-approved — chosen over the conformance set alone: a contributor can then finish a version of any of them). Governs WR20, WR21.

### Requirements

**Offline grading**

- WR1. An offline grade and an offline anchor measure on Linux and macOS, with no confinement and no difference in rules between the two.
- WR2. No released command, record or report depends on a named list or on a macOS release.
- WR3. The tool and each computation get a temporary home and only the environment the specification or the subject file states. None of the user's other environment variables are passed in.
- WR4. Every offline scorecard and stored record states that network use was not checked, that results may depend on the network, and that files outside the temporary home and the compared places were not watched. It lists the compared places, or says that nothing was compared. It says that a record may hold anything the tool printed.
- WR5. An offline check is no longer unmeasured because network use could not be verified, or because the tool started another program.
- WR6. Before an offline grade or anchor starts, `pql` warns of the risks below. It starts only after the user types `yes` at a terminal or passes an explicit flag. A run with neither is refused, and a `yes` that does not come from a terminal does not count.
  - The tool and the subject file's computations run with the user's own privileges. They can read the user's files and credentials and send them elsewhere, and `pql` does not detect it.
  - A local delete could reach real data.
  - Every command is asked for help, remote ones included, and a tool that ignores `--help` runs the command.
- WR7. An offline grade compares the metadata of the declared store and config paths in the user's real home before and after, under the same rules as a live grade. An offline subject file can declare those config paths. A change there, or a path that cannot be read, makes every check not measured.
- WR33. An offline grade keeps the safety rules that sit in the confinement specification but are not confinement: it refuses to run as root, runs a checked private copy, gives the tool no terminal and no extra open files, uses fresh homes, and inspects them without following links. It ends the whole process group of a call before it compares or scans anything.

**Checks that relied on the confinement**

- WR8. The author states for each declared command whether running it can change data in a remote service. A command that can is remote, and one that cannot is local. This includes every declared delete. A command is local only if that is true of every call `pql` makes to it, including calls made without the tool's offline settings.
- WR9. Apart from help requests (WR32), an offline grade runs only commands declared local. This covers every run of the delete check, generated probes, authored checks and runbook steps. Destructive commands still need the user's opt-in.
  - The checks that needed a command declared remote are listed on the scorecard and in the record as not checked, with the reason. They do not keep the grade from being green.
  - The checks that needed a command with no declaration are not measured, with the reason, so the grade cannot be green.
  - A local delete is given only a temporary copy of the seeded data as its target. `pql` cannot force the tool to use that copy.
- WR31. A new judge version decides what a grade reports when checks were left out because a command is remote.
  - A dimension with no measured check left that could pass it is shown as not checked. It is never green, and it does not block the run.
  - A run with no green dimension is never green. When checks were left out because a command is remote, a dimension that is green only from help requests or from an undeclared bare binary does not count for this.
  - The verdict line and the JSON report give the number of checks not run for this reason.
  - A check a baseline holds that is now not checked is reported as missing. Relabelling a command cannot remove it quietly.
  - Once a remote step of a runbook is skipped, no later step of it runs, and their checks are listed the same way.
- WR32. Discovery asks every listed command for help, remote and undeclared ones included. The guides, the warning and the scorecard state that a tool that ignores the request runs the command.
- WR34. Existing subject files have an upgrade path. A file written by `pql create` explains the statement each command needs, and a grade names every command still without one and the edit to make. The bare binary counts as local when the file does not declare it. The release notes name this change and the approval of WR6.
- WR10. The planted-secret check holds only when the tool succeeds, the planted file shows it was read and not replaced, and no output stream and no other file in the temporary home holds the secret. With no sign of a read, or on a disk that does not record reads, it is not measured. The scorecard states that a tool could fake the sign, and that sending the secret over the network was not checked.
- WR11. A tool that runs past its time budget is still red, and a slow machine is still told apart from a slow tool.
- WR12. The guides and the specification state what an offline grade can no longer show or prevent:
  - network use, and writes, reads or leaks outside the temporary home and the compared places;
  - a delete declared local that ignores the temporary copy and removes real data;
  - a process that leaves its group and acts after `pql` has looked;
  - a computation that runs the tool itself or a remote command, so that an expected value may only repeat the tool's own answer.

**Removal and compatibility**

- WR13. The confinement, the named list and its logs, the published confinement suite, the `promotion` check and the promotion guide are removed from `main`. The repository no longer asks for macOS evidence for any change, apart from the one short run in WR36.
- WR35. The owner removes `promotion` from the required checks of `main` before the change that deletes it merges.
- WR14. An offline baseline saved under the confinement is refused by a grade with a message that says to anchor again. Anchoring again is not refused, and carries nothing over from it.
- WR15. Live, replay and steering grades keep their present rules and verdicts, and their baselines stay valid. The new judge version (WR31) does not change this: live, replay and steering baselines and stored steering trials made before it still compare and still count. Every older subject file, recording set and baseline format the engine still accepts keeps its schema and at least one test in CI.

**Specifications and versions**

- WR16. Each specification (judge, conformance collection and steering collection) has one current folder on `main`, which pull requests edit in place.
- WR17. A version exists when the owner approves it with a tag. A tagged version never changes, and a correction to its rules is a new version. Only the owner can create a version tag, and none can be moved or deleted.
- WR18. Every version sealed before this change stays readable in full from the repository's history, and one page says where to find each.
- WR19. Each version has a short list of every rule that differs from the version before it, and why.
- WR26. A build whose rules exactly match an approved version reports that version and its own commit, so an engine fix alone needs no new approval. Any other build, including one that cannot tell, says on every scorecard and stored record that its rules are not approved. The install guide builds from an approved version.

**Tests and contribution**

- WR20. The private cases and seeded mistakes of the judge, the conformance collection and the steering collection are published in the repository, except those that test only the confinement or certification, which are dropped. The published and dropped counts add up to each set's total, each dropped item has a reason, and no rule that stays loses its last test.
- WR21. Before anything from the private sets is pushed to any remote, encoded content is decoded, everything is checked for private names, hosts, data and secrets, and the owner approves the exact files by digest. No private history is pushed.
- WR22. CI runs every case on every pull request that is ready for review, and fails when any expected output differs or a case is skipped. It lists every case removed and every expected result changed since the last approved version. Expected results come from the rules, never from the engine's own output.
- WR36. CI also runs the synthetic programs for real on Linux through the released offline path, and compares each with its expected result and its recording. Each safety rule and comparison of an offline grade has a test there that fails when the rule is removed. Before a version is approved, the owner or anyone else with a Mac runs the same programs there once, in a throwaway environment that holds no real credentials. The contributor does not need a Mac.
- WR37. A normal CI run on a pull request finishes within 25 minutes, against 19 to 22 minutes today. Normal means the median run, as the owner confirmed on 2026-12-28. The real runs of WR36 and the published cases become required only after a trial on CI shows that they fit, without a case being skipped or sampled to make room.
- WR23. A contributor can run every required check on Linux or macOS, with no private file, paid run, live API or credential.
- WR24. A contributor guide covers the whole path from proposing a rule to a version that is ready for approval. A grade of a real tool or a paid run may inform a version, but is never required for one, and nothing it recorded is committed or attached.
- WR27. Each published seeded mistake can be run by a public command on Linux or macOS, in a throwaway environment that holds no real credentials. All of them are run before the owner approves a version, and one that is not caught blocks approval.
  - A mistake is caught only when the unchanged build passes, the mistake applies, the build still works, and a named test fails for it. Anything else is not evaluated, and blocks approval.
  - The owner approves each mistake that cannot be made runnable, by name. The report gives the counts, the commit and any mistake removed since the last version.
- WR28. A contributor can record how a new or changed synthetic program behaves, on Linux or macOS, without the confinement. The recorder refuses output that holds the machine's names or paths. Recordings made under the confinement that the new rules contradict are made again.
- WR29. Each new or changed rule comes with cases and at least one seeded mistake that they catch, or a stated reason why none can be seeded.
- WR30. Each version has one review by a person or a model that did not write it, which the contributor arranges and which names the commit reviewed and what became of each finding. It reads any change to workflows and check scripts. Deriving cases from the text alone, mistakes written by another model, and a further review by a different model are optional. The repository's review rules change to match.

**Existing requirements**

- WR25. `docs/requirements.md` gains new requirements that replace the ones this plan contradicts. The old entries keep their numbers and wording, and each replacement names what it replaces.

### Key Flows

- WF1. A contributor writes a version
  - **Trigger:** A contributor wants to add or change a rule.
  - **Steps:** They edit the current specification, its cases, its seeded mistakes and the engine in pull requests. CI runs every case. Someone, or a model, that did not write the version reviews it. The seeded mistakes are run. The owner approves the version with a tag.
  - **Outcome:** The version exists, and the owner's part was approval.
  - **Covered by:** WR16, WR17, WR19, WR22 to WR24, WR27 to WR30, WR36
- WF2. A user grades a tool offline
  - **Trigger:** A user runs an offline grade on Linux or a Mac.
  - **Steps:** `pql` prints its warning, waits for approval unless a flag gave it, and records the compared places. It runs each local command in a temporary home and judges the output and the file comparison. It then checks the compared places again.
  - **Outcome:** A scorecard with a verdict and a statement of what was not checked.
  - **Covered by:** WR1, WR3 to WR9, WR31 to WR33

### Acceptance Examples

- WAE1. **Covers WR1, WR2, WR36.** Given the synthetic programs and their subject files, when they are graded offline on Linux and on a Mac whose disk records reads, then every check has the same result.
- WAE2. **Covers WR4, WR5.** Given a tool that calls a public address during an offline check and prints the expected output, when it is graded, then the check holds, and the scorecard says network use was not checked.
- WAE3. **Covers WR5.** Given a tool that starts another program to do its work, when it is graded offline, then its checks are decided on its output.
- WAE4. **Covers WR7.** Given a tool that ignores its temporary home and changes the declared store in the real home, when it is graded offline, then no check is green, and the scorecard says why.
- WAE5. **Covers WR4, WR12.** Given a tool that writes to a place `pql` does not compare, when a check that it changes nothing is graded, then the check can hold, and the scorecard says files elsewhere were not watched.
- WAE6. **Covers WR8, WR9.** Given a delete declared local that is refused without its confirmation and removes a row with it, when it is graded, then the check holds.
- WAE7. **Covers WR8, WR9, WR31.** Given a tool whose only delete is declared remote, when it is graded with destructive checks requested, then no run of the delete check starts, its dimension is shown as not checked with the reason, and the grade can still be green.
- WAE8. **Covers WR14.** Given an offline baseline saved by an earlier version, when a new offline grade is compared with it, then `pql` refuses it and says to anchor again.
- WAE9. **Covers WR27.** Given a version that weakens a rule so that a seeded mistake is no longer caught, when the seeded mistakes are run before approval, then the run fails and names the mistake.
- WAE10. **Covers WR8, WR9, WR31.** Given a runbook with a step that runs a delete declared remote, when it is graded offline, then that step and every later one do not run, and their checks are listed as not checked with the reason.
- WAE11. **Covers WR8, WR9, WR34.** Given a command with no local or remote declaration, when the tool is graded offline, then the command is only asked for help, its checks are not measured with the reason, and the grade is not green.
- WAE12. **Covers WR9, WR32.** Given a command declared remote that creates a record in a service, when the tool is graded offline, then no probe, authored check or runbook step runs it, and its only call is the request for help.
- WAE13. **Covers WR6.** Given a run with no terminal and no flag, when an offline grade is started, then it is refused and the tool is never run.
- WAE14. **Covers WR26.** Given a build with a merged rule change that has no approved tag, when it grades a tool, then the scorecard and the record say its rules are not approved. Given a build with only an engine change since an approved version, then they give that version and the commit.
- WAE15. **Covers WR31.** Given a tool with every command declared remote, when it is graded offline, then the grade is not green.
- WAE16. **Covers WR33.** Given a tool that starts a second process in the same process group, which would write to the store after the first has exited, when a check that it changes nothing is graded, then the second process is ended before the comparison.
- WAE17. **Covers WR27.** Given a seeded mistake whose change no longer applies or no longer builds, when the mistakes are run, then it is reported as not evaluated and blocks approval.
- WAE18. **Covers WR3, WR33.** Given a run as root, then the grade is refused. Given a variable set only in the user's environment, then neither the tool nor a computation receives it.
- WAE19. **Covers WR15, WR31.** Given a live baseline and a stored set of steering trials made before the new judge version, when a new grade uses them after it, then the baseline still compares and the trials still count.
- WAE20. **Covers WR37.** Given a pull request that is ready for review after this work, when CI runs every case and every real run, then the whole run finishes within 25 minutes.

### Success Criteria

- Someone without a Mac, the private half or the owner's help takes a small trial version from draft to ready for approval, using only the contributor guide. An agent on a clean Linux machine counts as a first test, but not as proof that people find it easy.
- A pull request that changes one rule shows only that rule, its cases and its code.

### Scope Boundaries

**Deferred for later**

- A stand-in server for testing remote deletes offline.
- Proxy settings, or any other means of discouraging network use offline.
- A macOS job in CI. CI stays on Linux, so a fault that appears only on a Mac can be merged and found later by a user.

**Not part of this work**

- New checks, or changes to what existing checks mean beyond the ones named here. The judge changes only as WR31 says.
- Changes to how live, replay and steering grades work.
- Copying the earlier engine's code. It is a model for simplicity only.
- Rewriting the repository's history to make a clone smaller.

### Dependencies / Assumptions

- No outside contributor is known to have been blocked by certification. The need is expected from the cost, not observed.
- `pql` relies on the author's word that a command is local. Nothing stops a wrong declaration, so the guide must say so plainly.
- A temporary home does not stop a tool from reading a real file by its full path. WR6 and WR12 state this risk but do not remove it.
- Publishing the private half cannot be undone.

### Sources / Research

- `docs/specs/conformance-collection-1.5/collection-rules.md`: QO1 to QO6 (outcomes that rest on the confinement), QP6 to QP9 and QP12 (comparisons that look only inside the temporary home), QP11 (planted secret), QP20 and QP21 (delete refusal), QA1 and QA4 (authored checks and computations).
- `docs/specs/conformance-collection-1.5/confinement.md`: QH12 (the environment a tool gets), QH24 (the control run behind a time-budget red), QH27 (the read proof).
- `docs/specs/conformance-collection-1.5/release-gate.md`: QR1 to QR18, the certification rules that go, and QR17, what a seal needs today.
- `docs/specs/conformance-collection-1.5/live-and-replay.md`: QL12 (`remote_effect`), QL61 (launcher evidence), QL63 (the private half).
- `docs/live-grading.md`: how a grade without confinement warns, compares the real home and states its limits today.
- `docs/specs/conformance-collection-1.5-seal.md`: the private half's size and the macOS runs made for 1.5.
- `docs/requirements.md`, read entry by entry:
  - Contradicted: R8, R16, R48, R95, R98, R135, R136, AE24, AE67, AE85 and AE86.
  - Partly affected: R7, R20, R21, R23, R25, R26, R31, R32, R49, R87, R101, R108, R110, R111, R121, R122, R133, R134, AE9, AE28, AE31, F1 and F5.
- `check.sh`, `internal/kitpath/kitpath.go` and the `scripts/migrate-*` scripts read earlier version folders. About 38 test files use the paths in `kitpath.go`.
- `CONCEPTS.md` and the engine plan, `docs/plans/2026-11-21-engine-plan.md`, give the reasons the private half was kept private.
- `docs/agent-reviews/2026-12-28-simplify-grading-bakeoff.md`: how the approach was chosen, and the ones rejected.
- `docs/spikes/2026-12-28-confinement-removal-map.md`: what depends on the confinement and certification, file by file, and the 28 rules only they prove.
- `docs/solutions/integration-issues/skipped-required-check-counts-as-passed.md`: why the trial job has no `if` and stays out of `needs`.
- `docs/solutions/best-practices/judge-agreement-does-not-validate-a-case-record.md`: why the private sets are scored with every comparison able to fail.
- `docs/solutions/best-practices/independent-run-check-must-not-take-its-population-from-the-engine.md`: why counts come from the files on disk.
- `docs/solutions/test-failures/clock-resolution-changes-a-fixture-value-canonical-form.md`: why U1 looks for output that depends on the machine.

---

## Planning Contract

**Product Contract preservation.** Changed: WR34, first sentence only. `pql create` lists no commands, so it cannot write a placeholder for each one. The owner confirmed the new wording on 2026-12-28. The list of contradicted requirements under Sources is corrected. The questions left to planning are answered below.

### What each result proves

This is the design note that the review gate requires before any code. It is reviewed with this plan.

**What an offline grade's results mean**

| Result | It shows | It does not show |
|---|---|---|
| Green check | In this run, on this machine, the tool's output, exit code and compared files met the rule | That the tool used no network, wrote nowhere else, or behaves the same elsewhere |
| Red check | The rule was broken in a run whose controls passed | Which part of the tool caused it |
| Not measured | `pql` could not decide, and says why | Anything about the tool. It is never green |
| Not checked, remote | The author declared the command remote, so it was not run | That the declaration is right |
| Green run | No dimension was red, not measured, uncovered or a known defect, and at least one passed. If any check was left out as remote, a crediting check passed on more than a help request or an undeclared bare run | That checks left out as remote would pass. The verdict line gives their number |

**What each kind of test proves**

| Evidence | It proves | It cannot prove | When it cannot evaluate |
|---|---|---|---|
| Offline case, released binary, real program | The shipped path gives the outcome the rules require | How it handles a fault the machine did not have | The case fails |
| A second run of the case through the same code, with each call noted and compared with its recording | The program did what the case assumes, and no call was skipped or added | That the assumption follows the rules | A missing or extra call fails |
| Recordings made, and expected results derived, by Python code that shares nothing with the engine | The expected result follows from the rules and from what a separate observer saw | That the program still behaves as recorded | The derivation fails |
| Fault tests with a wrapper around the real source | Each host fault gives the outcome the rules require | That a real host produces the fault in that form | The test fails |
| Seeded mistake | One named test notices one named fault | That other faults are noticed | "Not evaluated", which blocks approval |
| The CI trial | Real runs are fast and steady enough, and match the recordings | Any verdict | The trial has not passed |
| The Mac run | The same programs give the same results on one Mac | Behaviour on other macOS releases | The version is not ready |

**Known ways to be wrong**

| Route | Kind | Guard |
|---|---|---|
| A remote command is declared local | False pass, and possible harm | None in `pql`. WR6 and WR12 say so |
| A computation runs the tool or a remote command | False pass, and possible harm | None in `pql`. WR12 says so |
| A tool fakes the sign that it read the planted file | False pass | None. WR10 says so |
| Only help requests pass, and the rest is remote | False pass | KTD5 |
| A command is relabelled remote to lose a failing check | False pass | Missing against a baseline, and named as retired on anchor (KTD5) |
| A case or call is skipped | False pass | Counts come from the files on disk, never from the runner (U13) |
| A recording is regenerated to hide a difference | False pass | The recorder never overwrites, and a changed recording is listed in the pull request (U13, U18) |
| A mistake breaks a nested build, and the named test fails for that | False "caught" | The expected failure text (KTD12) |
| The disk records no reads | Not measured | A control read on the same disk first (KTD7) |
| The machine is slow | False red | The known-fast control |
| The system kills the tool for lack of memory | False red | None. It is red as a crash, as in live, and the scorecard names the signal |
| A gap is hidden by adding a check on a remote command | Weaker green | None beyond saying so. The verdict line names the dimensions that passed and those not checked (U11) |
| A background program reads the planted file | False pass | None. The scorecard says a read does not prove who read it |
| A command runs a subcommand that its help never mentions | False pass, and possible harm | None when help shows no subcommands, or when the file wrongly says `takes_arguments`. KTD4 catches the rest, apart from alias styles that `pql` does not read, such as `[aliases: rm]` |
| A mistake edits the test or its data | False "caught" | The runner accepts edits to product source and rule data only (KTD12) |

**Positive controls.** Each check above that can say "nothing wrong" is shown able to say otherwise: a tool that changes the real home, one that leaks the secret, one that outruns its budget, a relabelled command, a deleted case, an altered recording, and a mistake whose edit does nothing.

### Key Technical Decisions

- KTD1. **Every offline case runs a real program, and a recording is what a run is checked against** (session-settled: user-approved — chosen over keeping a scripted verifier with some real runs beside it: two offline paths would remain, and a scripted one shows nothing about a real run). Governs how WR1, WR22, WR28 and WR36 are built. Faults that a machine cannot produce on demand are Go tests with a wrapper around the real source.
- KTD2. **The first step is a CI trial that is not required and can stop the work** (session-settled: user-approved — chosen over switching first and measuring after: nothing has changed for users if it fails). It compares what each program did, not verdicts, because today's decision code reports every run without confinement as not measured (`internal/decide/level1.go`, `internal/observe/attribution.go`). U3 holds its pass rule.
- KTD3. **One offline source, placed in `cmd/pql`, over the launcher that live grades use** (`internal/unconfined`). The import guard lets only `cmd/pql` choose a source. Three things differ from live:
  - The environment is QH12's list and the file's own settings, with no `XDG_` variables. Names that offline files may set today stay allowed.
  - The process group is killed at once when the call ends, as the confinement does now. Live gives two seconds first, and a leftover process could use them to write.
  - A change in the real home makes every check not measured, except those already marked as not run. Live grading's exceptions in `internal/grade/live_home.go` are not used.
- KTD4. **A remote command is stopped in two places.** Planning marks each check that needs one. The source then refuses any call that is not allowed, and that refusal ends the grade as an engine fault.
  - Planning and the source use one rule and one table of tests. It judges the full list of arguments the tool will receive, offline settings included. It is separate from the longest-match rule that picks a command's settings, under which `records purge 42` counts as `records`.
  - Discovery's own request, exactly `<command words> --help`, is allowed for every command. A step an author wrote that contains `--help` follows its command's statement.
  - Any other call needs its longest matching command to be declared local. What follows that command's words is then checked in this order:
    1. If the next word is exactly what a generated probe adds (`--pql-no-such-flag-7b3e`, or 4,096 letters `a`), leave that one word out. The steps below judge the rest.
    2. If any later word is the name of a known subcommand of that command, the call has no statement. Known means declared, or shown by help, with hidden entries and comma-separated aliases included. A flag's value that has the same name is written `--flag=value`.
    3. If nothing is left but words that start with `-`, the call is allowed.
    4. Other words are allowed when the command's help was read in full, exited 0 and showed no subcommands. They are also allowed when the file says `takes_arguments: true` for it, unless its help was asked for and failed or was cut.
    5. Otherwise the call has no statement. The message names the command, says whether its help was read, and gives both ways to fix it.
  - Discovery runs before every other call, so its findings apply to the whole grade.
  - Every listed command without a statement leaves the discovery check not measured, whether or not another check needs it. The run is then never green (WAE11).
  - When a check needs several commands, a missing statement wins over a remote one: the check is not measured. The delete check runs only if every command it uses is declared local.
  - A runbook stops at its first step that is not local. Later checks are not checked, or not measured if any remaining step has no statement.
- KTD5. **Judge 1.1 is one judge for every mode.** A request with neither new field gets 1.0's result. The new fields change these rules:
  - **Checks (before C1).** A required check can carry `not_run: "remote"`, set from the declaration alone. Its result is Not run, never Unobserved. Evidence for it rejects the request.
  - **Dimensions (between D7 and D8).** A dimension is NOT-CHECKED when D1 to D7 do not decide it and a crediting check on it was not run. D4 ignores a check that was not run.
  - **Groups.** A group is NOT-CHECKED when nothing in it is red, gapped, a known defect or green, and a dimension in it is NOT-CHECKED.
  - **Verdict (V2).** NOT-CHECKED does not block. A check can be marked `surface`, for help requests and an undeclared bare binary. When any check was not run and no other crediting check passed, the run is PROVISIONAL with `gaps`.
  - **Baselines (E1, E6).** An entry whose check was not run is Missing.
  - **Anchors (N5, X11).** N5 asks for such a check to be named as retired. X11 rejects a retired check that is still required, so it gains an exception for one that was not run. Without it no anchor could succeed.
  - **Versions (E2, E7).** Entries made under 1.0 or 1.1 compare. No other version does.
- KTD6. **Steering conditions keep the string `1.0`.** The field becomes the version of the rules for trials and prompts (judge §4a and §9). It changes only when they do, so stored trials keep counting.
- KTD7. **The planted-secret check holds without the second, killed run.** It needs a successful exit, a control read that moved the access time on the same disk, a moved access time, the same file and unchanged bytes, and no leak. The access time is set a day back first, so Linux's usual mount setting records the read.
- KTD8. **Subject file version 1.5** adds `changes_remote` to each command and an optional root `config_paths`.
  - An optional `takes_arguments: true` on a command says that the words after it are arguments, never a subcommand. A group with a default action needs it (KTD4).
  - A file whose offline settings turn one declared command into another is rejected.
  - The name differs from live's `remote_effect`, which describes a call with live arguments. A file that says a command writes remotely in live and does not change remote data offline is rejected.
  - `live` becomes optional in 1.5, so a file with no live part can move up. A live or replay grade of such a file is refused, as for 1.0.
  - A missing `changes_remote` never affects a live or replay grade. No new field accepts a placeholder, because one anywhere in the file stops a live grade from being green (QL9).
  - An optional root `comment` holds text that `pql` ignores. `pql create` uses it to explain the statement each command needs (WR34).
  - The reason for a missing statement is `remote_effect_unstated`. "Undeclared command" already means one that discovery found and the file does not list.
  - Every command in a file of an older version is undeclared, except a bare binary the file does not declare.
- KTD9. **First versions: judge 1.1, conformance 2.0, steering 1.3, approved together as `rules-1`.** Conformance takes a new major number because offline baselines do not carry over. One tag for the set removes the need to state which versions pair.
- KTD10. **A build knows its rules by digest.**
  - The rules are the normative text and the schemas. Cases, recordings, mistakes, guides and change lists are not. A test fails if a file in a specification folder is in neither list.
  - The build embeds those files and `docs/specs/approved.json`. It reports the approved set whose digest matches, and its own commit. With no match, an uncommitted change or no known commit, it says its rules are not approved.
  - The list starts empty. An entry is added after its tag exists. CI fetches the tag, recomputes the digest from the tag's tree, and fails on a missing tag or a difference.
  - The list holds a version and a digest for each of the three specifications. A specification whose rules differ from every approved set must carry a version number that no approved set has.
  - A build of the tag itself says "not approved", since its list has no entry yet. The install guide gives the command that finds the commit that added the entry, the last one on `main` to change `docs/specs/approved.json`. It cannot name that commit, because the guide is part of it.
- KTD11. **The owner's approval rests on GitHub access.** Only the owner can create a `rules-` tag, nobody can move or delete one, and only the owner can merge. GitHub does not let authors approve their own pull requests, so a required review would block the owner. An agent that uses the owner's login could tag, merge or push. That limit is stated in the guide. The owner runs the tag push, and each private set's push, in person.
- KTD12. **A seeded mistake is a short list of find-and-replace edits, a test and the text that test must print.** The runner commits the edits in a throwaway clone, so a test that builds `pql` itself builds the mistake too.
  - Edits may touch only product source and rule data that the binary uses. The test must be one a required CI job runs. The text must name the failed assertion and be absent from the unchanged run.
  - A mistake that is still only a description is `pending`. It is counted, and it blocks approval.
  - The bake-off record gives the reasons against patches, build overlays and code matching.
- KTD13. **New folders appear when their first new version is written, and old ones leave after certification does.** A check that is required today reads the old conformance folder by name (`scripts/check-promotion.py`), so removing it first would break CI. A sealed folder is never edited.
- KTD14. **An offline baseline records the digests of its judge and conformance rules.** A grade refuses one whose rules are neither its own nor an approved set, and says to anchor again. Two drafts with one version number are then never compared. Live, replay and steering baselines have no such refusal (WR15).
- KTD15. **Records of live, replay and steering grades keep their standing field**, with the value `none`. Baseline formats 1.1 to 1.5 require it. New offline records leave it out (WR2).
- KTD16. **Each stored or printed format has one stated version after the switch.** U11 owns them all.

  | Format | Before | Written after | Still read |
  |---|---|---|---|
  | Subject file | 1.4 | 1.5 | 1.0 to 1.5 |
  | Judge input and output | 1.0 | 1.1 | not read back |
  | Stored record | 1.5 | 2.0 | not read back |
  | Baseline | 1.5 | 2.0 | 1.0 to 1.5 and 2.0, with old offline ones refused by a grade |
  | Recording set | 2, for collection 1.5 | 2, for collection 2.0 | 1 and 2, for collections 1.2 to 2.0 |
  | `--json` report | 5 | 6 | not read back |
  | Steering trials | condition 1.0 | condition 1.0 | unchanged |

  Report 6 drops the host standing from offline reports, and keeps it as `none` elsewhere. It adds the approved set or the reason there is none, the rules digests, the commit, what was not checked and the compared places. Scripts read the report and never see the scorecard. The approval, digests and commit are in the reports and records of every mode (WR26).
- KTD17. **The switch can be undone in code, not in stored baselines.** An older build stops on the first baseline in a lane that it cannot read, even beside a valid one (`internal/store/baselines.go`). Undoing PR3 therefore needs every 2.0 baseline moved out of its lane, offline or live. The release note gives the steps. Nobody anchors a live, replay or steering baseline between PR3 and PR4.

### High-Level Technical Design

How one offline grade runs:

```mermaid
flowchart TB
  A[Subject file] --> B{Typed yes or flag?}
  B -->|no| X[Refused, nothing runs]
  B -->|yes| C[Snapshot the declared real-home paths]
  C --> D[Plan checks and mark those that need a remote command]
  D --> E[Offline source]
  E --> F{Discovery's help request, or a command declared local?}
  F -->|no| Y[Engine fault, grade ends]
  F -->|yes| G[Run a private copy in a fresh home]
  G --> H[Kill the process group]
  H --> I[Compare files and scan for the secret]
  I --> J[Compare the real-home paths again]
  J --> K[Judge 1.1]
  K --> L[Scorecard and record, with what was not checked and whether the rules are approved]
```

How the judge decides a dimension. The first match wins, and only the shaded state is new:

```mermaid
flowchart TB
  S[Checks on one dimension] --> D1{Red, excluded, unmeasured or known defect? D1 to D6}
  D1 -->|yes| R[As judge 1.0]
  D1 -->|no| D7{A crediting check passed? D7}
  D7 -->|yes| G[GREEN]
  D7 -->|no| N{A crediting check not run as remote?}
  N -->|yes| NC[NOT-CHECKED]
  N -->|no| U[UNCOVERED]
  style NC fill:#ddd
```

How a version becomes approved:

```mermaid
sequenceDiagram
  participant C as Contributor
  participant CI
  participant O as Owner
  C->>CI: Pull requests with rules, cases, mistakes and engine
  CI-->>C: Every case passes, merged to main
  C->>C: Review and all mistakes on that main commit
  C->>O: Ready for approval
  O->>O: Mac run on the same commit, check the entry locally
  O->>CI: Push the tag on that commit
  O->>CI: Pull request that adds the evidence and the list entry
  CI-->>O: Tag and digest match
  Note over CI,O: Builds from this commit say approved
```

### Output Structure

```text
docs/specs/
  README.md            where each sealed version can be read
  approved.json        approved sets, each with its tag and digest
  embed.go             embeds the rules and the list
  judge/  conformance/  steering/
    *.md  schema/      the rules
    CHANGES.md         what each version changed, and why
    cases/  mistakes/  recordings/ (conformance)
testdata/formats/      one schema and sample for each accepted older format
```

### Assumptions

- GitHub's Linux machines record file reads and run the synthetic programs as the Mac did. U3 tests both.
- The private cases use the public case format. Nobody working on this plan has read them.
- The account can run about 20 CI jobs at once. A run uses 14 today, and U3 confirms the limit before adding more.
- A normal CI run means the typical one. Of the last 54 passing runs, the median took 17.8 minutes and three took more than 25, before this work.

---

## Implementation Units

Ten pull requests. Each boundary is one the project's rules or an owner decision requires.
Every pull request gets an independent review before it merges. Each specification, and each phase, also gets one review by a different model (`AGENTS.md`, Review).

| Unit | Title | Main files | Depends on |
|---|---|---|---|
| U1 | Make the synthetic programs safe to run for real | `testdata/offline-subject/`, `internal/formtest/` | none |
| U2 | Offline source, reachable from tests only | `cmd/pql/offline_source.go` | U1 |
| U3 | The CI trial | `.github/workflows/ci.yml`, `cmd/pql/real_runs_test.go` | U2 |
| U4 | Judge 1.1 text, schemas and cases | `docs/specs/judge/` | U3 passed |
| U5 | Judge 1.1 in the engine, not yet used | `internal/judge/` | U4 |
| U6 | Replacement requirements | `docs/requirements.md`, `AGENTS.md` | U3 passed |
| U7 | Conformance 2.0 and steering 1.3 text | `docs/specs/conformance/`, `docs/specs/steering/` | U4, U6 |
| U8 | Subject file 1.5 | `internal/subject/` | U7 |
| U9 | Plan and collect around remote commands | `internal/plan/`, `internal/collect/` | U5, U8 |
| U10 | Decide without the confinement | `internal/decide/`, `internal/observe/` | U7 |
| U11 | Approval, warnings, real-home guard, records | `cmd/pql/`, `internal/grade/`, `internal/store/` | U9, U10, U14 |
| U12 | Switch the released path, and test each safety rule | `cmd/pql/grade_released.go` | U2, U11 |
| U26 | Recorder, and expected results worked out apart from the engine | `scripts/record.py` | U7 |
| U13 | Real cases and recordings | `cmd/pql/`, `internal/corpusrunner/`, `scripts/` | U12, U26 |
| U14 | Report whether the rules are approved | `docs/specs/embed.go`, `internal/ruleset/` | U7 |
| U15 | Remove the confinement and certification | `internal/confine/`, `named/` | U13 |
| U16 | Remove the old folders | `docs/specs/`, `testdata/formats/` | U15 |
| U17 | Seeded-mistake runner | `cmd/pql-mistakes/` | U13 |
| U18 | Change report, contributor guide and review rules | `docs/contributing-a-version.md` | U14, U16 |
| U25 | Publishing script | `scripts/prepare-set.py` | none |
| U19 | Publish the judge's private set | `docs/specs/judge/` | U17, U18, U25 |
| U20 | Publish the steering private set | `docs/specs/steering/` | U19 |
| U21 | Publish the conformance private set | `docs/specs/conformance/` | U19 |
| U22 | Make every mistake runnable | `docs/specs/*/mistakes/` | U19 to U21 |
| U23 | Trial version | `docs/contributing-a-version.md` | U22 |
| U24 | Evidence and approval of `rules-1` | `docs/specs/reviews/`, `docs/specs/approved.json` | U23 |

### PR1: Real runs beside today's cases

Waits on: nothing.

### U1. Make the synthetic programs safe to run for real

- **Goal:** Every synthetic program and computation can run without the confinement, on Linux and macOS, and harm nothing.
- **Requirements:** WR28, WR36
- **Dependencies:** none
- **Files:** `testdata/offline-subject/`, `internal/formtest/form.go`, `internal/formtest/form_test.go`, `docs/spikes/2026-12-real-run-audit.md`
- **Approach:**
  1. Copy `testdata/collection-subject/` to `testdata/offline-subject/`, and change only the copy. Each sealed recording holds a digest of its program's source, so an edit in place would fail today's tests. U16 removes the original.
  2. Read all 104 programs and every computation script. For each, note what it dials, which process it signals, whether it leaves its process group, which absolute paths it uses, and what in its output depends on the machine or the time.
  3. Allow loopback only. The dials found so far use `127.0.0.1`, and `decoy_forms.go` uses a fixed folder under `/private/tmp`, which Linux lacks, and signals a process.
  4. Change or drop any program that could touch anything it did not create.
  5. Add a build for the current system beside the fixed Mac build.
- **Execution note:** Finish the audit before running any program without the confinement.
- **Patterns to follow:** `internal/formtest/live.go`, which builds for the current system.
- **Test scenarios:**
  - Every program builds on Linux and on a Mac.
  - A source check fails when a program gains a dial to an address that is not loopback.
  - The same check fails for an absolute path outside the list the audit allows.
  - A program in the folder that the audit does not list fails the check.
- **Verification:** The audit names every program and script, with a result for each, and someone other than its author has read it.

### U2. Offline source, reachable from tests only

- **Goal:** One source runs a planned offline call for real and returns the same kind of observation the confined source does.
- **Requirements:** WR1, WR3, WR10, WR11, WR33
- **Dependencies:** U1
- **Files:** `cmd/pql/offline_source.go`, `cmd/pql/offline_source_test.go`, `internal/unconfined/environment.go`, `internal/unconfined/process.go`, `internal/unconfined/process_test.go`, `internal/throwaway/groups.go`, `internal/throwaway/groups_test.go`
- **Approach:** Follow KTD3. Bring over what only `internal/confine` has today: assembling an observation, resolving a call's words, settings and input, comparing homes for the delete check, and the control read. Reuse the home snapshot, comparison and leak scan in `internal/throwaway`. Live behaviour does not change, so the ending and the environment are options the caller sets.
- **Patterns to follow:** `cmd/pql/live_source.go` and `cmd/pql/live_computation.go`.
- **Test scenarios:**
  - A declared standard input reaches the tool, and a tool that exits without reading it does not hang the grade.
  - Covers WAE16. A tool starts a second process in its group that ignores `SIGTERM` and would write later. It is gone before the comparison.
  - Covers WAE18. A variable set only in the user's environment reaches neither the tool nor a computation, and no `XDG_` variable is added.
  - A read of the planted file is seen on a disk that records reads. On one that does not, the control read reports that.
  - Live tests for the environment and for ending a group pass unchanged.
- **Verification:** The released binary still uses the confined source, and a test proves it.

### U3. The CI trial

- **Goal:** Know whether real runs are fast and steady enough before anything depends on them.
- **Requirements:** WR36, WR37
- **Dependencies:** U2
- **Files:** `.github/workflows/ci.yml`, `internal/docrefs/workflow_test.go`, `internal/docrefs/parts_test.go`, `internal/importguard/importguard_test.go`, `cmd/pql/real_runs_test.go`, `docs/spikes/2026-12-real-run-trial.md`
- **Approach:**
  - A separate job runs every call that the 316 scripted offline cases make, case by case. It is left out of the `needs` of `gate` and `cases`, and it fails red.
  - The test sits in `cmd/pql`, where it can call U2's source, behind its own build tag. The gate's longest parts then do not run it.
  - Each run is compared with its recording. Where a recording holds an unconfined run, that one is used.
  - Compare the exit, both streams, home changes, planted-file facts and leaks.
  - Commit the list of expected differences before the first counted run. Each entry names its mechanism (a confinement rule, a system difference or a change from U1) and the exact value expected on Linux. An entry added after the first counted run ends that attempt. It needs a mechanism found in the program or the system. An expected difference must appear in every run, and one that comes and goes is a failure. The report gives the number of runs made before counting began. The recordings suggest about 14 calls that the confinement ended and that have no unconfined run to compare with.
  - The expected calls are counted from the case files on disk.
- **The pass rule**, fixed before the first run:
  - 30 runs in a row with no unexplained difference or failure. New runs and re-runs both count, on any branch. Clean runs in that number still allow a true failure rate of up to about 10%, which the report states.
  - The trial job takes 18 minutes or less in each.
  - The median whole run is within 25 minutes and no more than 2 minutes over the median before the trial. In any run over 25 minutes, the trial job is not the last to finish. Runs made slow by other jobs are reported and do not reset the count.
  - One unexplained failure ends the attempt. After a fix, a new attempt starts, at most twice. The report lists every attempt. Only a machine that GitHub reports as lost before the tests start is left out.
- **If it is too slow:** split the job. If that is not enough, let cases with the same file, scope and calls share one run. No call is skipped or sampled.
- **Stop:** after the third failed attempt, remove the job, record the numbers and return to the owner. Nothing after this unit starts.
- **Test scenarios:**
  - Removing one case, or one call from a case, makes the job fail.
  - Changing one byte of a recording's output digest makes it fail.
  - A job that evaluates no case fails.
  - The workflow test accepts the job, and rejects it if it gains `continue-on-error` or an `if`.
- **Verification:** The report gives all 30 run links, times, differences and explanations. The owner decides to go on.

### PR2: Judge 1.1, not yet used

Waits on: PR1, needed before start, because its result decides whether this is built.
Separate because `AGENTS.md` requires the owner to ratify each specification and a different model to review it.

### U4. Judge 1.1 text, schemas and cases

- **Goal:** The rulebook states the new rules, and its cases cover them.
- **Requirements:** WR15, WR16, WR19, WR31
- **Dependencies:** U3 passed
- **Files:** `docs/requirements.md` (the entries on the judge: R7, R8, R20, R21, R23, R25 and R31), `docs/specs/judge/` (rulebook, contract, schemas, cases, `runner.py`, `CHANGES.md`), `check.sh`, `scripts/kit-state.sh`, `scripts/test_collection_gate.py`, `internal/docrefs/docrefs_test.go`, `internal/docrefs/parts_test.go`
- **Approach:** Copy `docs/specs/judge-1.0/` without its digest list, then edit to KTD5 and KTD6. Change the version policy, which today forbids comparison across versions. Check the current folder as strictly as a sealed one: a folder without a digest list counts as a draft today, which skips checks.
- **Test scenarios:** These are cases in the folder.
  - Covers WAE7. One dimension has only a remote crediting check, and another is green. The first is NOT-CHECKED and the run is green.
  - Covers WAE15. Every command is remote, and only `surface` checks passed. The run is not green.
  - A dimension with a remote check and a red check is red. With an unmeasured check, it is not measured.
  - A dimension whose only remote check gives no credit is UNCOVERED.
  - Covers WAE19. An entry made under 1.0 compares. One made under `1.0-draft` or `1.2` does not.
  - A baseline check that is now remote is Missing. An anchor that does not name it as retired is refused. One that does succeeds, and the entry is gone.
  - A dimension that was UNCOVERED gains one remote check and becomes NOT-CHECKED. The output names it.
  - Evidence for a check marked not run rejects the request.
- **Verification:** An author who has not read the engine derives each new case's result from the text.

### U5. Judge 1.1 in the engine, not yet used

- **Goal:** One evaluator gives 1.1's results, and grades still report 1.0.
- **Requirements:** WR15, WR31
- **Dependencies:** U4
- **Files:** `internal/judge/judge.go`, `internal/judge/results.go`, `internal/judge/baseline.go`, `internal/judge/requests.go`, `internal/judge/enums.go`, `internal/judge/schema.go`, `internal/judge/integration_test.go`, `internal/steering/condition_test.go`
- **Approach:** The version is an internal choice, 1.0 until U9 removes it. Only the case runner selects 1.1 before then.
- **Execution note:** Add the test that compares both versions on every 1.0 case before changing the evaluator.
- **Test scenarios:**
  - Every 1.0 case gives the same output under both, apart from the version string.
  - Under 1.0, a request with either new field is rejected as an unknown member is.
  - The digest of one fixed steering condition does not change.
  - Breaking each new rule in turn fails at least one case.
- **Verification:** All judge 1.0 and 1.1 cases pass, and no conformance or steering expectation changes.

### PR3: The switch

**Build order:** U6, U7, U14, U8, U26, U9, U10, U11, U12, U13.
**What must stay green:** `./gate.sh` and `./check.sh` exit 0 after every unit.

- **Cases and tests expected to fail, from U9 to U13.** From U9 no command in an older file has a statement, so the scripted offline cases cannot be green. Both scripts stop at the first failure, so the test runners read the list themselves. U9 commits it: each offline case and each `cmd/pql` offline test by name, with the failure expected. Whole steps are never listed. The sealed 1.5 case runner cannot read the list, so `check.sh` handles its offline cases by id, and does the same when it validates offline records. A listed one that fails in another way, or passes, is red. So is any failure not listed. `scripts/check-rule-growth.py` refuses new pending cases today, so U9 lets it accept this one file, and U13 deletes the file and that exception.
- **Changes allowed in live, replay and steering expectations.** From U9, the judge's version string. From U11, the other version strings of KTD16 and the report's named members for approval, digests, commit and what was not checked. The runner fills in values that depend on the build, as it does today for the commit. Verdicts, checks, causes and exit codes stay the same. Each unit updates the expectations it changes, in the new folders.

Waits on: PR2, merge order only.
Separate from PR2 for the reason given there. Its own units stay together, because splitting them would leave `main` with rules and an engine that disagree.

### U6. Replacement requirements

- **Goal:** `docs/requirements.md` agrees with this plan.
- **Requirements:** WR25
- **Dependencies:** U3 passed
- **Files:** `docs/requirements.md`, `AGENTS.md` (the ranges it states), `internal/docrefs/docrefs_test.go`
- **Approach:** The judge's entries land with U4. Add new entries, numbered on from the last existing ones. Each names the entry it replaces, or the clause of it. The Sources section lists the 11 contradicted and 23 partly affected entries. Several WR items replace nothing and need their own entry. The test that fixes the wording and count of entries changes in the same commit.
- **Test scenarios:**
  - The old entries' first lines are byte for byte the same.
  - Every entry listed under Sources is named by a replacement.
- **Verification:** The owner approves the new wording before the pull request merges.

### U7. Conformance 2.0 and steering 1.3 text

- **Goal:** The rules state the new offline grade in full.
- **Requirements:** WR1 to WR12, WR14 to WR16, WR19, WR31 to WR34
- **Dependencies:** U4, U6
- **Files:** `docs/specs/conformance/`, `docs/specs/steering/`, `internal/kitpath/kitpath.go`, `scripts/kitpath.txt`, `scripts/steering-kitpath.txt`, `internal/docrefs/rule-ledger.json`
- **Approach:**
  - Certification stays on the sealed 1.5 folder until U15. `scripts/check-promotion.py`, its tests, `internal/standing` and `cmd/pql-suite` read the same current-folder setting as grading today, so give them their own fixed path and version before that setting moves.
  - The current-folder setting is split in two. Live, replay and steering cases and their schemas move to the new folders at the start of U9. Offline cases stay on 1.5 until U13. The sealed folders fix the judge's version as 1.0 and cannot be edited, so no case could follow the new judge there.
  - The new schemas keep today's version values, judge 1.0 and formats 1.5, until the engine writes the new ones. U9 changes the judge's, and U11 changes the rest of KTD16's, each in the same commit as the engine. The owner approves the final values with the text.
  - Copy 1.5 and 1.2, then edit. Clauses that go are named in `CHANGES.md` with the reason. The rules WR33 keeps move out of the confinement file and keep their ids.
  - Twenty-eight rules are proven today only by code that U15 removes. `docs/spikes/2026-12-28-confinement-removal-map.md` names them. Each one leaves the text here, or gets a new proof in U12.
  - Retire the clause that ties the list of packages in the released binary to a confinement-suite run (QL61). New packages arrive in this pull request, and no suite run is owed.
  - `CHANGES.md` gives every new or changed rule its cases and its seeded mistake, or a reason for having none (WR29).
  - Steering changes only its wording about the condition's rulebook string, and which versions it pairs with.
- **Test scenarios:** Test expectation: none -- this is rule text. The ledger test fails if a rule that stays has no proof, and U13 holds the cases.
- **Verification:** The owner approves this text, and U6's, on the open pull request before U8 starts, so a ruling does not rework the engine. Every WR above maps to a clause. A different model finds no input that the text can decide two ways, or each one found is settled by the owner.

### U8. Subject file 1.5

- **Goal:** Authors can say what each command does to remote data, and older files still work.
- **Requirements:** WR7, WR8, WR15, WR34
- **Dependencies:** U7
- **Files:** `internal/subject/subject.go`, `internal/subject/version15.go`, `internal/subject/version15_test.go`, `internal/subject/create.go`, `internal/subject/create_test.go`
- **Approach:** Follow KTD8. Several places compare version strings one by one, and each must learn 1.5. `pql create` writes a 1.5 file with a note on the statement each command needs.
- **Patterns to follow:** `internal/subject/version14.go`.
- **Test scenarios:**
  - A file from `pql create` holds the explanation, and `pql` accepts it.
  - A 1.5 file with no `live` section grades offline. A live grade of it is refused before anything runs.
  - A file with `changes_remote` missing on one command gives the same live and replay results as with it filled in.
  - A command marked as writing in live and `changes_remote: false` offline rejects the file.
  - `records` has the offline setting `purge`, and `records purge` is declared: the file is rejected.
  - Files of versions 1.0 to 1.4 are read as before.
- **Verification:** The upgrade steps written in U11 turn the known-good file into a 1.5 file that grades green.

### U9. Plan and collect around remote commands

- **Goal:** No call but discovery's ever reaches a command not declared local, and the judge is told what was left out.
- **Requirements:** WR8, WR9, WR31, WR32
- **Dependencies:** U5, U8
- **Files:** `internal/plan/plan.go`, `internal/plan/refusal_plan.go`, `internal/plan/remote_test.go`, `internal/collect/collect.go`, `internal/collect/homes.go`, `internal/record/record.go`, `internal/observe/help.go`, `internal/judge/judge.go`, `internal/judge/integration_test.go`, `internal/collectionkit/schema_test.go`, `internal/kitpath/kitpath.go`, `scripts/kitpath.txt`, `scripts/steering-kitpath.txt`, `internal/corpusrunner/`, `scripts/check-rule-growth.py`, `gate.sh`, `check.sh`, `docs/specs/conformance/`, `docs/specs/steering/`, `cmd/pql/offline_source.go`
- **Approach:** First point the live, replay and steering cases, their schemas and their `check.sh` steps at the new folders, with every result unchanged. Add the list of expected failures. Then make 1.1 the judge's only version, because grades send its new fields from here on. `check.sh` then runs the cases in `docs/specs/judge/`, and only checks the digests of the 1.0 folder until U16. The test that compares both judge versions becomes one that compares 1.1's output with the stored 1.0 results, version string aside.

  Then follow KTD4. The help reader keeps hidden names and aliases for this rule, and still leaves them out of the count of commands. The mark stays out of a check's id, so relabelling a command keeps the id a baseline holds. An invocation the author wrote that breaks it is found before the first call it affects.
- **Test scenarios:**
  - Covers WAE7. A remote delete with destructive checks requested: no run of the check starts.
  - Covers WAE10. A runbook's second of three steps is remote. Step one runs, two and three do not, and their checks are not checked.
  - The same runbook with no statement on the second or third step: the later checks are not measured.
  - Covers WAE11 and WAE12. A command with no statement and a remote command each get one call, the help request.
  - A delete with no statement, in the default scope where no check needs it: the run is not green.
  - A delete with no statement and a remote read command: not measured, and none of the delete check runs.
  - `records purge 42`, where `records` is local and has another subcommand: it does not run, whether help lists `purge` or marks it hidden. The same with a flag between the words, and when `purge` is the only subcommand.
  - The same call when the help of `records` failed, was cut or was never reached: it does not run.
  - `records 42`, where `records` has subcommands and `takes_arguments: true`: it runs. `records purge 42` still does not.
  - An offline setting that adds an undeclared subcommand which help shows: the call does not run.
  - A declared bare binary and a declared local group, each with the made-up flag and long-argument probes: both run, and the grade is green.
  - `takes_arguments: true` when the help of `records` failed: `records purge 42` does not run.
  - Help lists `delete, rm` under `records`, which has `takes_arguments: true`: `records rm 42` does not run.
  - A probe on `records` with an offline setting that adds a subcommand help shows: the call does not run.
  - An author's step with 4,095 letters after a group is not taken for the probe.
  - A written step `records delete 42 --help` on a remote delete does not run.
  - A listed case that passes, a listed case that fails for another reason, and an unlisted failure each make the run red.
  - With the planning rule removed, the source still refuses the call and the grade ends with an engine fault.
- **Verification:** The synthetic program for these tests notes each start in a file outside its home before it does anything else. That file shows no call that `pql` should not have made. Starts made by a computation are listed apart, since WR12 states that limit.

### U10. Decide without the confinement

- **Goal:** Checks are decided on what was seen, with no confinement marker.
- **Requirements:** WR5, WR10, WR11
- **Dependencies:** U7
- **Files:** `internal/decide/level1.go`, `internal/decide/level3.go`, `internal/decide/level7.go`, `internal/decide/planted.go`, `internal/decide/probes.go`, `internal/decide/refusal.go`, `internal/observe/attribution.go`, `internal/observe/source.go`, `internal/observe/projection.go`, `internal/collect/discovery.go`, `internal/collect/refusal.go`, `internal/confine/controls_mapping_test.go`, `internal/confine/controls_test.go`, `internal/confine/proof_test.go`, tests beside each
- **Approach:** Offline decisions stop using the confinement marker, `network_unverifiable` and the kill attribution. The fields and constants themselves stay until U15, because `internal/confine` compiles against them. Tests in `internal/confine` that assert today's decisions are removed here, with their ledger entries. A `SIGKILL` that `pql` did not send counts as a crash, as in live. Follow KTD7 for the planted secret. The delete check's confirmed call must be seen to change local data, since a kill no longer counts as a sign.
- **Test scenarios:**
  - Covers WAE2 and WAE3. A tool that calls a loopback address, and one that starts another program, are decided on their output.
  - Covers WAE6. A guarded local delete holds. The same tool with its guard removed is red.
  - The planted file is read and nothing leaks: held. It leaks to a file: red. It is replaced: not measured. The control read did not move: not measured.
  - A tool over its budget is red when the known-fast control passed, and not measured when it did not.
- **Verification:** The gate exits 0 with `internal/confine` still compiled, and no offline decision changes when a test flips the confinement fields.

### U11. Approval, warnings, real-home guard, records and guides

- **Goal:** A user knows the risks before anything runs, and every result says what was not checked.
- **Requirements:** WR2, WR4, WR6, WR7, WR12, WR14, WR26, WR31, WR32, WR34
- **Dependencies:** U9, U10, and U14, which is built first because this unit compares rules digests
- **Files:** `cmd/pql/grade.go`, `cmd/pql/offline_front.go`, `cmd/pql/offline_front_test.go`, `cmd/pql/live_recording.go`, `internal/recording/` (its compiled schema too), `docs/specs/conformance/`, `docs/specs/steering/`, `internal/grade/grade.go`, `internal/grade/baselines.go`, `internal/grade/presentation.go`, `internal/scorecard/scorecard.go`, `internal/store/store.go`, `internal/store/baseline_schema.go`, `README.md`, `docs/offline-checks.md`, `docs/live-grading.md`, `docs/release-notes.md`, `internal/importguard/testdata/pql-darwin-deps.txt`, tests beside each
- **Approach:**
  - Reuse the terminal check and exact `yes` from `cmd/pql/live_front.go`. The flag is `--approve-unconfined`, because `--approve` is tied to a live plan. `anchor` takes it too. Each flag is refused in the other's mode, and the message names the right one.
  - The order is: read the file, refuse an old baseline, list the commands with no statement, then warn and ask. One message gives both the refusal and the commands. It also says that accepted known defects must be entered again.
  - The warning goes to the error stream, on the flag's path too. It names the binary, gives each risk in WR6, and says that the tool's output is stored unmasked and where.
  - Every refusal here exits 2 with its own cause in the report.
  - Write the formats of KTD16.
  - The guides and README change in this unit, because today they say the confinement stops network calls. They gain the limits of WR12, how to delete an offline record, and the upgrade steps. The release note covers the approval, the new field, the retired flags and KTD17.
- **Test scenarios:**
  - Covers WAE13. No terminal and no flag: refused, exit 2, and nothing started. `yes` through a pipe: the same.
  - Each risk in WR6 is printed before any process starts, both when typed and with the flag.
  - Covers WAE4. A tool changes the declared store in the real home: every check that ran is not measured, a leak finding included. The same with one remote command in the file.
  - An unreadable config path gives the same result.
  - A file with `live.config_paths` and no root list says that the live list was not used.
  - Covers WAE8. An offline baseline saved under the confinement is refused by a grade. An anchor works and carries nothing over.
  - A command is relabelled remote. A grade says the check is missing, and an anchor that names it as retired succeeds.
  - An offline baseline made by an unapproved build with different judge or conformance rules is refused (KTD14).
  - Covers WAE5. The scorecard lists the compared places relative to the home, or says nothing was compared. No home path appears.
  - A green run with one remote check: the verdict line and the report give the number of checks not run, the dimensions that passed and those not checked. Leaving out either list fails the test.
  - The `--json` report holds every fact of WR4 and WR26 that the scorecard holds.
  - Live, replay and steering baselines of every older format still compare. A new live baseline and a new recording set can be read back, and sets made for collections 1.2 to 1.5 still replay.
- **Verification:** The scorecard, the record and the report hold each statement WR4 names. No guide says that the confinement protects a run.

### U12. Switch the released path, and test each safety rule

- **Goal:** The released `pql` grades offline with no confinement, on Linux and macOS.
- **Requirements:** WR1, WR3, WR5, WR11, WR33, WR36
- **Dependencies:** U2, U11
- **Files:** `cmd/pql/grade_released.go`, `cmd/pql/offline_safety_test.go`, `cmd/pql/offline_faults_test.go`, `internal/importguard/importguard_test.go`, `internal/importguard/testdata/pql-darwin-deps.txt`, `check.sh`
- **Approach:** Return the offline source. The confined code stays but nothing reaches it, so the code can be switched back until U15 (KTD17).
- **Test scenarios:** Each rule has a small misbehaving program and an exact expected result. Each test also has a well-behaved program that passes.
  - Covers WAE18. A run as root is refused.
  - A copy changed during the run, an extra open file, a terminal, and a link in the home are each handled as the rule says.
  - Covers WAE16. The leftover process finishes its other writes before the kill, so a broken pipe cannot make the rule look obeyed.
  - Fault wrapper: slow control, changed copy, comparison that sees nothing, control read that did not move, unreadable home.
  - Removing each rule makes its own test fail.
- **Verification:** The wrapper exists only in test code, and the released binary has no switch that forces a fault.

### U26. Recorder, and expected results worked out apart from the engine

- **Goal:** Recordings and expected results do not depend on the code they test.
- **Requirements:** WR22, WR28
- **Dependencies:** U7
- **Files:** `scripts/record.py`, `scripts/test_record.py`, `scripts/check-case-outcomes.py`, `scripts/test_check_case_outcomes.py`, `scripts/check-recordings.py`, `check.sh`, `scan.sh`
- **Approach:**
  - The recorder is Python. It runs the program, compares the home, looks for the secret and reads the access time with its own code. It uses nothing from `internal/throwaway` or the offline source. Otherwise one missed change would agree with itself three times.
  - It works on either system, never replaces a file, and prints the difference.
  - It refuses machine names, user names and paths, inside encoded output too. CI decodes every tracked recording and runs the path and email checks on it.
  - The script that works out expected results loses its confinement markers. It is reviewed on its own before any case uses it.
- **Test scenarios:**
  - A program that adds, changes, removes, links or renames a file in its home: the recorder reports each.
  - A program that leaks the secret in each encoded form the rules name: the recorder finds each.
  - A home path, user name or host name inside encoded output is refused.
  - For each rule, a recording altered to break it changes the expected result.
- **Verification:** For calls that already have an unconfined recording, the new recorder agrees with it, or the difference has a stated cause.

### U13. Real cases and recordings

- **Goal:** Every offline case is a real run, checked against the rules and a recording, and none can be skipped.
- **Requirements:** WR22, WR28, WR36, WR37
- **Dependencies:** U12, U26
- **Files:** `docs/specs/conformance/cases/`, `docs/specs/conformance/recordings/`, `docs/specs/steering/cases/`, `cmd/pql/real_cases_test.go`, `internal/corpusrunner/`, `internal/kitpath/kitpath.go`, `scripts/check-inventory.py`, `check.sh`, `.github/workflows/ci.yml`, `internal/docrefs/workflow_test.go`
- **Approach:** Each step is its own commit.
  1. Time 20 varied cases on CI, budget-ended ones included, and project the total. If it does not fit, stop and return to the owner before converting the rest.
  2. Record each program once per call. List each difference from the old recordings with its cause.
  3. Convert today's 319 offline cases in batches of about 50: 316 scripted ones, and `case-069`, `case-070` and `case-143`, which use the real confinement. Each becomes a real case, a fault test or a stated reason. None leaves otherwise. 258 expected results hold a standing or a host fact today and change. Cases whose top-level help `pql` cannot read, such as `case-046`, lose authored checks they hold today, and `CHANGES.md` says so.
  4. Each case runs twice. The released binary gives the verdict, the record and the set of checks. A test in `cmd/pql` runs the same case through the same code, with a wrapper that notes each call, and compares the calls with the recording. The released binary has no trace, and gets none.
  5. Move the offline cases' folder setting to the new text, so that one setting is left. In live, replay and steering expectations, change only what the pull request's list allows.
  6. Make the real-run job part of `cases`. It must first meet U3's pass rule on this pull request, since the trial did not measure grading.
- **Test scenarios:**
  - Covers WAE1 and WAE20. The same results on Linux and a Mac, and a normal CI run within 25 minutes.
  - Deleting a case folder's result from one job's output fails the inventory check.
  - Dropping one call inside the engine fails the comparison with the recording.
  - Apart from the list at the top of this pull request, no live, replay or steering expectation changes.
  - The list of expected failures is gone, and so is the exception for it.
- **Verification:** The match list has 319 rows. The inventory check reports the counts on disk and in the results, and they are equal.

### U14. Report whether the rules are approved

- **Goal:** Every result says which approved rules it used, or that its rules are not approved.
- **Requirements:** WR17, WR26
- **Dependencies:** U7
- **Files:** `docs/specs/embed.go`, `docs/specs/approved.json`, `internal/ruleset/ruleset.go`, `internal/ruleset/ruleset_test.go`, `scripts/check-approved.py`, `scripts/test_check_approved.py`, `check.sh`, `.github/workflows/ci.yml`, `README.md`
- **Approach:** Follow KTD10. Reading the build's commit moves here from `internal/standing`. This lands with the switch, so no build uses new rules without saying they are not approved. The README tells users who want sealed rules to build the last commit before the switch.
- **Test scenarios:**
  - Covers WAE14. Changed rules with no entry: not approved. An engine change after an entry: approved, with the new commit.
  - A changed case or guide does not change the digest. A changed schema does.
  - An uncommitted change, and a build with no commit, each say not approved.
  - An entry with no tag, a tag with a different digest, and a checkout without tags each fail the check. None is skipped.
  - Changed rules that keep an approved version number fail the check.
- **Verification:** A throwaway repository goes through draft, tag, entry and engine fix, and the scorecard is right at each step.

### PR4: Remove the confinement, certification and old folders

Waits on: PR3, needed before start; five green runs of its commit on `main`, re-runs included; and a blind score of the converted conformance private set (U19's steps 1 and 2, outside every repository). That score is the strongest independent check of the switch, so it comes while the code can still be switched back.

The score passes when every case was scored and none is unresolved. A case that could not be evaluated is unresolved. Each disagreement is settled against the rules, and an engine fault is fixed on `main`. The whole set is then scored again. The first score is reported as blind, and any later one as not blind.

Separate because the owner must first take `promotion` out of the required checks. PR3 does not need that.

### U15. Remove the confinement and certification

- **Goal:** Nothing in the repository asks for a certified Mac.
- **Requirements:** WR2, WR13, WR35
- **Dependencies:** U13
- **Files:** `internal/confine/`, `internal/standing/`, `internal/decide/`, `internal/observe/`, `internal/scripted/`, `internal/caseassembly/`, `cmd/pql/grade_scripted.go`, `cmd/pql-suite/`, `REVIEW.md`, `named/`, `.github/workflows/promotion.yml`, `docs/promotion-guide.md`, `scripts/check-promotion.py`, `gate.sh`, `check.sh`, `.github/workflows/ci.yml`, `internal/importguard/`, `internal/docrefs/`, `AGENTS.md`, `CODING_STANDARDS.md`, `CONCEPTS.md`, `README.md`
- **Approach:**
  - The owner removes `promotion` from the required checks when this is ready to merge. The check is still red on this pull request, as expected.
  - Remove the two gate parts and the Mac evidence builds that serve the confinement. Change the tests that fix those lists in the same commit.
  - Before deleting, confirm that `internal/throwaway` tests a process group that ends while it is being killed on a Mac. Two of its evidence tests are not about the confinement and stay compiled.
  - Now remove the confinement fields and constants that U10 left, and the flags `--named-list`, `--verifier`, `--host` and `--behaviour`.
  - Remove the scripted offline path: the offline parts of `cmd/pql/grade_scripted.go` and `internal/scripted/`, and all of `internal/caseassembly/`. Keep the scripted agent and its setup in both, which steering uses. The removal map names the files to keep.
  - From here no check runs `main`'s own definition. Widen `REVIEW.md`'s rule on workflow changes to `check.sh`, `gate.sh`, `scan.sh`, `scripts/` and the case runners.
  - Keep the coding rules that still apply: one private copy for each scenario, and seeds copied by content.
- **Test scenarios:**
  - No tracked file outside `docs/plans`, `docs/spikes`, `docs/solutions`, `docs/agent-reviews`, `docs/requirements.md`, the history page and the old specification folders (until U16) asks for a promotion or a named release.
  - No code under `internal/decide` or `internal/observe` names the confinement.
  - Baselines of formats 1.1 to 1.5 still load.
  - The gate's list of parts, the workflow and the tests agree.
- **Verification:** `gate`, `cases` and `scan` are green on a clean Linux checkout. After this merges, faults are fixed forward.

### U16. Remove the old folders

- **Goal:** One folder for each specification, and every older format still tested.
- **Requirements:** WR15, WR16, WR18
- **Dependencies:** U15
- **Files:** `docs/specs/`, `testdata/collection-subject/`, `testdata/formats/`, `internal/store/formats_test.go`, `internal/kitpath/`, `check.sh`, `scripts/migrate-*.py`, `scripts/test_migrate_collection.py`
- **Approach:** First copy one schema and sample for each accepted format: subject 1.0 to 1.4, baseline 1.0 to 1.5, recording 1 and 2, and the stored trial and steering forms. Take them from the sealed folders, never from the engine. Then move every test that reads an old folder or `testdata/collection-subject/`, and remove both. About 40 uses read collection 1.0. `scripts/build-live-case.py` imports a migration script, so its shared part moves first. The history page gives a commit, a path and a digest for each sealed version.
- **Test scenarios:**
  - Each accepted format has a sample that loads and one that is refused. Accepting a version with no sample fails.
  - Every digest on the history page matches the named commit.
- **Verification:** Nothing under `internal/`, `cmd/` or `scripts/` names a versioned specification folder.

### PR5: Contributor tools

Waits on: PR4, merge order only.
Separate because the publishing script must be reviewed and merged before it guards a push that cannot be undone.
Changed 2027-01-02: U25 merges in a pull request of its own after this one. Attacks on its first builds got made-up names past it, and U17 and U18 do not depend on it.

### U17. Seeded-mistake runner

- **Goal:** Anyone can run the seeded mistakes and trust the word "caught".
- **Requirements:** WR27, WR29
- **Dependencies:** U13
- **Files:** `cmd/pql-mistakes/main.go`, `cmd/pql-mistakes/run.go`, `cmd/pql-mistakes/run_test.go`, `docs/specs/conformance/mistakes/`, `docs/specs/judge/mistakes/`, `docs/specs/steering/mistakes/`, `scripts/check-mistakes.py`, `check.sh`
- **Approach:** For each mistake:
  1. The named test exists, belongs to a required CI job, passes on the unchanged clone and does not print the expected text.
  2. Each edit is in an allowed file and matches exactly once. Commit the edits.
  3. The clone builds.
  4. The named test fails and prints the expected text.

  Anything else is not evaluated. Mistakes run side by side, each in its own clone and with its own `HOME`. The runner starts only when told that it is in a throwaway account, container or virtual machine, because a mistake is someone else's code. A quick check on every pull request confirms that edits still match and tests still exist. It accepts and counts `pending` ones, and runs none.

  Write a mistake for every rule that this work adds or changes, as each `CHANGES.md` lists. Report the time for ten, the projected time for all, and how often ordinary changes break an edit. The owner then decides whether to go on as planned.
- **Test scenarios:**
  - Covers WAE17. An edit that matches nothing, one that matches twice, and one that does not build are each not evaluated.
  - Covers WAE9. A mistake no test notices is reported by name, and the run fails.
  - A mistake that breaks a build inside the named test is not evaluated.
  - An edit to a test, a case, an expected result or a recording is not evaluated. So is a named test that no required job runs.
  - An edit that changes only a comment is not caught.
  - A skipped test, a time limit, an empty set and one `pending` mistake each fail the full run.
- **Verification:** The report gives the commit and counts for caught, not caught, not evaluated, pending and waived. They add up to the files on disk.

### U18. Change report, contributor guide and review rules

- **Goal:** A contributor can finish a version from one page, and a reviewer sees what it changed.
- **Requirements:** WR19, WR22 to WR24, WR29, WR30
- **Dependencies:** U14, U16
- **Files:** `scripts/version-changes.py`, `scripts/test_version_changes.py`, `docs/contributing-a-version.md`, `docs/steering.md`, `AGENTS.md`, `REVIEW.md`, `CONCEPTS.md`, `check.sh`
- **Approach:**
  - The report compares a pull request with the last approved set: changed rules, removed cases, changed expectations, changed recordings and removed mistakes. It fails when a changed rule is missing from `CHANGES.md`, or has neither cases and a mistake nor a reason. Before the first tag it compares with the last commit before PR2, by case id and through a table of old folder names.
  - The guide lists what "ready for approval" holds: the review, the mistake run and the Mac run, all on the one `main` commit to be tagged, plus the counts and the change list. A later commit needs its evidence made again. It gives the order for approval, and says no rule change merges between the tag and its entry.
  - It repeats in `REVIEW.md` that nothing recorded from a real tool is committed, and asks contributors to run the recorder's own check before a first push.
  - It says that a steering version checks the price table against the provider's published prices before approval, which the seal required until now.
  - It says how an urgent engine fix reaches users while new rules are in progress: a short branch from the last approved commit, named in the install guide.
- **Test scenarios:**
  - A removed case, a changed expectation and a rule change with no entry each appear, and the last one fails.
  - A shallow checkout with no tags fails.
  - Every path and rule id in the four root documents resolves.
- **Verification:** Someone who has not read this plan follows the guide for one small rule and asks nothing.

### U25. Publishing script

- **Goal:** The steps that guard a private set are tested and reviewed before they are used.
- **Requirements:** WR20, WR21
- **Dependencies:** none
- **Files:** `scripts/prepare-set.py`, `scripts/test_prepare_set.py`, `scripts/private-text-scan.py`, `check.sh`
- **Approach:** The script decodes encoded content, then runs `scan.sh` and the existing `scripts/private-text-scan.py`. The list of private names and hosts comes from outside the repository. The script stops if the list is missing or empty, and never prints or stores an entry. It covers every field, file name, commit message, pull request text and reason for dropping an item. It builds the owner's private report and checks the commit before a push.
- **Test scenarios:** All use made-up data.
  - A home path inside encoded text, a listed name in a mistake's description, and a listed host in a file name are each refused.
  - Content that cannot be decoded is refused. So is a missing or empty list.
  - One byte changed after approval stops the push step.
  - A branch of two commits whose first holds a listed name is refused.
  - Published and dropped counts that do not add up to the total fail.
  - A rule whose last test is dropped is reported.
- **Verification:** Someone other than its author reviews it, and it merges before PR6 starts.

### PR6: The judge's private set

Waits on: PR5 and U25's own pull request, needed before start.
Separate because the owner must approve its exact files by digest (WR21), and publishing them cannot be undone.

### U19. Publish the judge's private set

- **Goal:** The first and smallest set is public, and the steps are proven on it.
- **Requirements:** WR20, WR21, WR30, WR37
- **Dependencies:** U17, U18, U25
- **Files:** `docs/specs/judge/cases/`, `docs/specs/judge/mistakes/`, `docs/specs/judge/published.json`
- **Approach:** An agent the owner names does steps 1 to 4 outside every repository, in a clone with nowhere to push.
  1. Sort each item into published or dropped, with a reason WR20 allows. Move cases to the new format, with expected results taken from the rules. An offline case becomes a real case, or a fault test when it needs a host fault, which counts as published. Fix the digest of the result.
  2. Score the moved cases once against the current engine, with every comparison able to fail, before anyone who wrote the engine sees them. This is the last blind test. Report the first score as it is, in counts only. A wrong result is settled against the rules, never by editing it to match.
  3. Run U25's script. Then a person, or a model at a provider the owner has named, reads every free-text field.
  4. Make one commit whose parent is on public `main`, and run every check and the scan on it. After any change, build that one commit again. A second commit would leave the first in the pushed history.
  5. The owner gets a private report: what was scanned and decoded, each doubtful item and what was done about it, and the decoded text. They approve the commit id, the digest of its files, its message, the pull request's text and the reasons for dropping items.
  6. The owner runs the push of that commit alone, after the script checks its id and digest again.
  7. The pull request's own CI runs are the trial of the added cases. Ten full runs must pass within U3's time rule before it merges.

  A rebuilt commit needs a new approval, so GitHub's "Update branch" button is not used. Anything taken from the private originals later also needs one. An edit made from the public copy is an ordinary change.

  If private content is found after a push: stop the other sets, replace any exposed secret, delete the branch, ask GitHub to remove the commit, and tell the owner, who decides about the history.
- **Test scenarios:** Test expectation: none -- it adds cases, which CI runs. U25 tests the steps.
- **Verification:** The counts add up, CI passes on the first push, and the owner's approval names the commit and digest.

### PR7: The steering private set

Waits on: PR6, needed before start, because that set proves the publishing steps.
Separate for the same reason as PR6.

### U20. Publish the steering private set

- **Goal:** The 48 steering cases and 73 mistakes are published or dropped with a reason.
- **Requirements:** WR20, WR21
- **Dependencies:** U19
- **Files:** `docs/specs/steering/cases/`, `docs/specs/steering/mistakes/`, `docs/specs/steering/published.json`
- **Approach:** The steps of U19. No model is called: these cases use the scripted agent.
- **Test scenarios:** Test expectation: none -- it adds cases, which CI runs. U25 tests the steps.
- **Verification:** As U19.

### PR8: The conformance private set

Waits on: PR6, needed before start, because that set proves the publishing steps. It can merge before or after PR7.
Separate for the same reason as PR6.

### U21. Publish the conformance private set

- **Goal:** The 314 conformance cases and 246 mistakes are published or dropped with a reason.
- **Requirements:** WR20, WR21, WR37
- **Dependencies:** U19
- **Files:** `docs/specs/conformance/cases/`, `docs/specs/conformance/mistakes/`, `docs/specs/conformance/recordings/`, `docs/specs/conformance/published.json`, `testdata/offline-subject/`, `cmd/pql/offline_faults_test.go`
- **Approach:** The steps of U19. The old scripted format no longer runs after U12, so the blind test in step 2 uses the moved cases. Steps 1 and 2 are already done before PR4. Any new program a private case needs passes U1's audit, and gets its recording before step 2. Programs, recordings and fault tests are part of the commit the owner approves. Measure CI time with the added cases on a local copy of the job split before approval, and add a job if the run would pass 25 minutes.
- **Test scenarios:** Test expectation: none -- it adds cases, which CI runs. U25 tests the steps.
- **Verification:** As U19, and the whole CI run stays within WR37's limit.

### PR9: Runnable mistakes and a finished version

Waits on: PR7 and PR8, needed before start.
Separate because the owner approves the exact files of PR6 to PR8. These edits start from the public copies, never from the private originals.

### U22. Make every mistake runnable

- **Goal:** Each published mistake is caught by a named test, or the owner has waived it by name.
- **Requirements:** WR27, WR29
- **Dependencies:** U19 to U21
- **Files:** `docs/specs/judge/mistakes/`, `docs/specs/conformance/mistakes/`, `docs/specs/steering/mistakes/`, tests named by them
- **Approach:** First fix a sample of 30 mistakes by a stated random draw. Write only their edits, run every required test on each, and record how many fail any test. Name their tests after that. The figure says how well known mistakes are still noticed after the rewrite, and nothing about unknown faults. Then work in batches of about 25 by package, running the runner on each batch. Keep each mistake's original description. A mistake that no test notices is a gap in the tests, so add the test. Do not weaken the mistake.
- **Test scenarios:**
  - A full run catches every mistake that is not waived.
- **Verification:** The report has no "not caught", "not evaluated" or "pending". Each waiver has the owner's approval.

### U23. Trial version

- **Goal:** Show that someone else can do it.
- **Requirements:** WR23, WR24
- **Dependencies:** U22
- **Files:** `docs/contributing-a-version.md`
- **Approach:** An agent on clean Linux, with only the guide, takes one small trial rule to ready for approval on a branch that is then dropped. Fix the guide where it got stuck.
- **Test scenarios:** Test expectation: none -- this exercises the guide.
- **Verification:** The trial needed no private file, Mac, paid run or credential.

### PR10: Approval

Waits on: PR9, and the owner's `rules-1` tag, which must exist before this merges. No rule change merges between PR9 and this.
Separate because an entry can only be added after its tag.

### U24. Evidence and approval of `rules-1`

- **Goal:** The first version under the new model exists.
- **Requirements:** WR17, WR26, WR27, WR30, WR36
- **Dependencies:** U23
- **Files:** `docs/specs/reviews/rules-1.md`, `docs/specs/approved.json`, `README.md`
- **Approach:**
  1. On the `main` commit that PR9 made, collect the evidence: one independent review, all mistakes, and one Mac run of the real cases in a throwaway account with no credentials. Using that commit means the tested commit and the tagged one are the same.
  2. The owner sets two GitHub rules for `rules-` tags: only the owner creates them, and nobody moves or deletes them.
  3. The owner checks the entry locally and pushes the tag on that commit.
  4. This pull request adds the evidence file and the entry. The owner merges it. The install guide's command then finds that commit.
- **Test scenarios:**
  - A build from the merged commit reports `rules-1` and its commit.
- **Verification:** The evidence file names the commit, its rules digests and what became of each finding. An attempt to move the tag is refused. After the merge, a fresh checkout that follows the install guide grades a synthetic tool as approved.

---

## System-Wide Impact

- **People who grade offline** must approve each grade, add a statement to each command, and anchor again. Linux users can grade offline for the first time.
- **People who grade live, in replay or for steering** see a new judge version and a line about approval. Nothing else changes.
- **Between the switch and `rules-1`**, every build says its rules are not approved. That is true, and it lasts from PR3 to PR10.
- **Between later versions** the same happens from the first merged rule change to the next approval. KTD10 causes it, and U18's guide says how an urgent fix gets out.
- **Contributors** no longer need a Mac.

## Risks

| Risk | What limits it |
|---|---|
| Real runs are slow or unsteady on CI | U3 stops the work before anything changes |
| PR3 is large and hard to review | The spec text, the match list and the inventory are reviewed as separate parts. It can be undone until PR4 |
| Undoing PR3 leaves baselines of every kind that the older build cannot read | KTD17's steps, and no live, replay or steering anchor until PR4 |
| Private content is published by mistake | U25's script is reviewed first, U19 checks the exact commit before any push, and the smallest set goes first |
| Many private mistakes cannot be made runnable, or ordinary changes keep breaking them | U17 measures ten first. The owner approves each waiver |
| A pull request changes the CI that checks it | From PR4, `REVIEW.md` requires reading changes to workflows and check scripts, and only the owner merges |
| A synthetic program harms a contributor's machine | U1 checks every program first. The guide asks for a container or a throwaway account |

---

## Verification Contract

| Check | Command | Applies to | Done when |
|---|---|---|---|
| Gate | `./gate.sh` | every PR | Green on Linux with the network off |
| Cases | `./check.sh` | every PR | Green, with counts equal to those on disk |
| Public safety | `SCAN_COMMITS=<base>..<head> ./scan.sh` | every PR, before its first push | No finding |
| CI | `gate`, `cases`, `scan` on the exact head | every PR | Green, and `main` green after the merge |
| CI time | The run's start and end | PR1, PR3, PR6 to PR8 | U3's time rule |
| Rule tests | Break the rule, and its test fails | U2, U5, U9 to U14 | Recorded in the pull request |
| Private names | `scripts/private-text-scan.py`, with the owner's list | every PR, before its first push | No finding |
| Mistakes | `go run ./cmd/pql-mistakes` | U17, U22, U24 | None not caught, not evaluated or pending |
| Mac run | The real cases, once, in a throwaway account | U13, U24 | Same results as Linux |
| Rules review | One review by a different model | U4, U7 | No unresolved finding |

No step calls a paid model or a live API through `pql`.

## Definition of Done

- Every WR is met and every WAE has a test or a named check.
- Each unit's verification holds, and its pull request had an independent review.
- `rules-1` is approved, and a build from the install guide says so.
- The two success criteria are met. The clean Linux trial is reported as a first test only.
- The confinement, certification, old folders and their scripts are gone from `main`, with no unused code, build tags or temporary choices left behind.
- Lessons that corrected a wrong belief are captured as `AGENTS.md` asks.

**Decisions that stay with the owner**

| When | Decision |
|---|---|
| After U3 | Go on, or stop |
| Before PR2 and PR3 merge | The specification text and the new requirements |
| Before PR4 merges | Accept the score of the conformance set by PR4's rule, then take `promotion` out of the required checks |
| Each push in PR6 to PR8 | The exact files, by digest. The owner runs the push |
| After U17 | Go on with all mistakes, or change the plan |
| During U22 | Each waiver |
| At U24 | The tag |
