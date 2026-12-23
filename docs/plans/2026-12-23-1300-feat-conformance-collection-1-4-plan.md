---
title: Conformance Collection 1.4 - Plan
type: feat
date: 2026-12-23
topic: conformance-collection-1-4
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Conformance Collection 1.4 - Plan

Ids in this plan carry a `C` prefix (CR, CKD, CF, CAE), so the repository's citation check does not read them as the requirements' R, F and AE numbers.

## Goal Capsule

- **Objective.** Grades of a printed CLI catch four defects an agent would hit, and say where they did not look. A CLI with a command that is unsafe to run live can still have a live baseline.
  - Offline grades cover flags the CLI ignores, when it has a local store, and deletes that run without their confirmation, when the author declares the call.
  - Live and replay grades cover MCP tools whose hints contradict their declaration.
  - Every grade covers commands that returned no data, where the author declares where the rows are.
- **Means.** Conformance collection specification 1.4, a steering collection specification 1.1 that pairs with it, and the engine build of both (KTD1, KTD2). Judge specification 1.0 does not change.
- **Product authority.** The owner ratifies both specifications by merging the pull request that seals them, and separately approves every live run. CLI-to-MCP parity and the other items under Scope Boundaries are not active scope.
- **Authority.** Sealed specifications come first, then this plan's Product Contract, then its technical decisions. The new specification text governs once it is drafted and reviewed.
- **Execution profile.** Two pull requests: PR1 builds and seals, PR2 re-grades and closes. Recording and evidence runs need the owner's Mac.
- **Stop conditions.** Stop and return to the owner when a trial misses a limit in Dependencies / Assumptions, when the text has two honest readings, when a new recording differs from a sealed one without an explanation, or before any live call.
- **Finishing.** The executor opens each pull request and brings it to green checks and a clean review. The owner merges PR1, which is the ratification.
- **Open blockers.** None.

---

## Product Contract

### Summary

Collection 1.4 adds two offline probes that need no authoring, a generated destructive-refusal check with its own controls, an MCP hint check, a row location that exposes empty results, and a truthful "must not run live" declaration. The draft is tried on real CLIs before it is sealed. The work ends when the CLIs already graded have been re-graded and every red has been checked by hand.

### Problem Frame

Grades of real printed CLIs have shown green where an agent would still meet a defect. Commands ran on an empty store, exited 0 and were credited. Offline, nothing generated checks how a command treats a flag it does not know, or whether a delete refuses without its confirmation; only an authored check does. No conformance rule reads the `readOnlyHint` or `destructiveHint` an MCP server publishes, so a write tool can call itself read-only and pass.

The first real live grade also showed the reverse problem. Three read commands had no truthful bounded live run, and collection 1.2 had no way to say so. Every declaration that stopped them misdescribed them, or left a gap that refuses an anchor (finding FL-2 in `docs/specs/conformance-collection-1.2-findings.md`). Collection 1.3 changed only what live steering needed, so all of this still stands.

A mistake in a sealed specification costs a whole new version. Earlier versions met real CLIs only after their seal.

### Key Decisions

- CKD1. **The work ends with real re-grades, not with the seal.** Governs CR27, CR28. (session-settled: user-approved — chosen over a sealed specification only, a specification and build only, and putting the baseline first: each new check is then tried on a real CLI.)
- CKD2. **New offline probes judge by a fixed convention, with an opt-out.** Governs CR1 to CR8, with CKD11 and CKD12. (session-settled: user-approved — chosen over no opt-out, declared behaviour only, and report-only: it finds the most defects for the least authoring.)
- CKD3. **A command that must not run live does not block a baseline.** Governs CR18 to CR21. (session-settled: user-approved — chosen over a cap on exclusions, requiring an offline pass, and keeping the gap: the scorecard shows the reduced coverage.)
- CKD4. **An MCP hint is red only when it contradicts the declaration.** Governs CR12 to CR14. (session-settled: user-approved — chosen over red on missing hints and red on any mismatch: MCP's defaults for a missing hint are already the cautious ones.)
- CKD5. **The subject file says where rows are, and an undeclared location still credits.** Governs CR15 to CR17, with CKD13. (session-settled: user-approved — chosen over a required declaration, engine-guessed emptiness, and a populated-store rule: precise, at one field per command.)
- CKD6. **No generated output-size or JSON-output probe.** (session-settled: user-approved — chosen over including both: neither has a convention safe enough to turn a CLI red, and authored checks already cover them.)
- CKD7. **CLI-to-MCP parity is a separate track.** (session-settled: user-approved — chosen over including it in 1.4: judge 1.0 puts `cli-mcp-parity` in no scope, so it needs a new rulebook.)
- CKD8. **The offline probes need the ordinary command to succeed first.** Governs CR3. Without that, a missing argument or credential looks like a rejected flag, and an early exit looks like a survived argument.
- CKD9. **A refusal is proved by declared text and by a confirmed control run offline.** Governs CR9 to CR11, CR31 and CR34. (session-settled: user-approved — chosen over never running the confirmed call, a check that can only fail, and a stated limit: a delete that prints its warning, carries on and then fails for another reason would otherwise earn a green.)
- CKD10. **The hint check never credits.** Governs CR13. A server with no hints would otherwise turn a dimension green on nothing.
- CKD11. **The oversized-argument check can only fail.** Governs CR6. (session-settled: user-approved — chosen over letting it credit: not crashing on one long argument is weak evidence of robustness.)
- CKD12. **The two new probes run only for a CLI with a local store.** Governs CR1. (session-settled: user-approved — chosen over probing every CLI and requiring opt-outs: a CLI that needs its API cannot run offline, so its green grades would become not measured.)
- CKD13. **A command may declare that it can be empty.** Governs CR15, CR16 and CR20. (session-settled: user-approved — chosen over treating every empty result as not measured: a truthful declaration should not block a baseline by itself. The checks it governs never credit, even on a run that has rows, because the judge fixes crediting before collection.)

### Requirements

**Offline probes**

- CR1. Two probes are generated in an offline grade when the subject fact `store_backed` is true: unknown flag and oversized argument. When the fact is false or a placeholder, neither places a check. Each places its checks for every declared `safe` command with `writes: false`. A probe with no command to run, because none qualifies or all opted out, places no check. The scorecard says how many declared commands each probe ran, or that the CLI was not probed and why.
- CR2. The checks of CR3 to CR6 use the command's own offline settings and budget, under the confinement and fresh-home rules the existing probes follow. For them, the existing rules for a kill by the confinement and for a time-out on a slow host decide first. The runs of CR9 to CR11, CR31 and CR34 follow the same confinement, fresh-home, budget and slow-host rules, but those rows decide what a kill means. The specification fixes the made-up flag and the long argument, so every engine sends the same bytes.
- CR3. Both probes share one ordinary run of the command, made first. Unless it ends with a success code, the checks of CR4, CR5 and CR6 are not measured for that command.
- CR4. The unknown-flag probe then adds the made-up flag directly after the command's words. Its `graceful-failure` check credits when it holds. The first match decides:
  - it is red when the command exits 0, crashes, or runs past its budget;
  - it is not measured when the command exits with a non-zero code that its file declares as success, because a rejection cannot be told from a success;
  - it holds when the command exits with any other code.
- CR5. The `error-message-quality` check reads the same run, and credits when it holds. It holds when either output stream names the flag, ignoring leading dashes, and is red when neither does. It is not measured when CR4's check did not hold, or when a stream was cut before the flag was found. A command that echoes its arguments while failing for another reason also holds; this is a stated limit.
- CR6. The oversized-argument probe adds one argument of 4,096 characters directly after the command's words and feeds `robustness`. It is red only when the command crashes or runs past its budget. Accepting or rejecting the argument both hold, and a hold never credits.
- CR7. For the checks of CR4, CR6 and CR10, a crash includes a runtime panic or an uncaught-exception trace that ends in an ordinary non-zero exit code. The engine looks for it on standard error only. The signatures are a closed list, and the case set holds a match and a near miss for each. A runtime with no signature is a stated limit.
- CR8. A subject file may opt a command out of either probe with a reason. The checks leave the required set, and the scorecard lists the command, probe and reason. The dimension still needs a crediting check from somewhere, and an authored check is enough.

**Destructive refusal**

- CR9. A `destructive` command may declare one refusal check, all of it required once any part is given:
  - the complete arguments of a valid call without its confirmation;
  - the confirmation arguments and where they go, from which the engine builds the confirmed call, so the two calls differ in nothing else;
  - the text its confirmation refusal prints.

  It may also declare an environment for the check, such as a dummy API key, which reaches every run of the check alike. It follows the rules that offline settings follow for reserved names and masking. The command's offline settings do not apply to these runs unless the declaration repeats them, because the confinement already blocks the network. The generated check credits `destructive-guard` when it holds. It runs offline only, and only in a scope that includes `destructive`. A command with no such declaration gets no generated check. The scorecard lists it, shows how many destructive commands were checked out of all declared, and shows the confirmation arguments. An authored refusal check still counts. That the confirmation arguments hold only the confirmation is the author's claim. Everything in the declaration enters the check's id, environment values only as digests.
- CR10. The first matching outcome of the unconfirmed call decides. Changed data is what the store-unchanged probe's comparison reports; if that probe's own control cannot show it detects a change, the check is not measured. When the seed holds files but no store is declared, the comparison still covers the whole home, and its control changes one of the seed's files. Only when the seed holds no file with content is the comparison skipped, and then only a confirmed call that the confinement kills can let the check hold.
  - changed data is red, even when a kill or a time-out follows, unless CR34 finds that the CLI's start-up makes such changes, and then it is not measured;
  - a kill by the confinement is not measured;
  - a crash or a run past the budget is red;
  - a non-success exit with the declared text holds, when the controls of CR11 and CR31 both allow it;
  - anything else is not measured.
- CR34. Some CLIs write their store every time they start. The refusal declaration may name one harmless `safe` command as a start-up control, which the engine runs on its own fresh copy of the seed with the check's environment. When that run is seen to change the data, a change proves nothing. A changed unconfirmed call is then not measured, whatever the confirmed call does. When the unconfirmed call changed nothing, CR31 accepts only a kill. A control seen to change the data counts however it ended, and one that changed nothing excuses nothing. A CLI whose refusal also writes the store therefore cannot earn a hold here and needs an authored check. That the control is harmless is the author's claim. The scorecard lists the control. The next action of a red for changed data names this declaration.
- CR11. The first control adds the made-up flag to the unconfirmed call. It allows a hold only when it ends by itself with a non-success code, without a crash under CR7, with neither stream cut, and with neither stream showing the declared text. After any other ending, a check that would hold is not measured. A CLI that ignores unknown flags therefore stays not measured here.
- CR31. The second control runs the confirmed call in its own throwaway home, under the same confinement, and never in a live or replay grade. It never starts unless the confinement is shown to be applied. It allows a hold only when the call changes the data or is killed by the confinement, which shows that the missing confirmation is what stopped the first call. Otherwise a check that would hold is not measured. The control's own ending turns nothing red. When it ends without either sign, the next action suggests a dummy credential under CR9 or an authored check.

**MCP hints**

- CR12. An MCP tool may declare whether it is destructive, in a subject file of the new version. Leaving it out is allowed, a placeholder is not, and `pql create` leaves it out. A tool declared destructive must be a remote writer, or the file is rejected. It runs only in a scope that includes `destructive`; in any other scope the checks that would call it leave the required set and are listed.
- CR13. A live or replay grade of a CLI with an MCP server places one non-crediting `discoverability` check over the complete tool listing. It is red when a tool declared to write remotely says `readOnlyHint: true`, or a tool declared destructive says `destructiveHint: false`. A failed or incomplete listing is not measured. A CLI with no MCP server gets no check.
- CR14. The check covers tools that never run. Missing hints, malformed hints, tools with no destructive declaration and tools whose remote effect is a placeholder are listed on the scorecard and do not change this check. The existing rule that a placeholder blocks a green still applies. The scorecard also says how many declared writers and destructive tools were compared.

**Rows and empty data**

- CR15. A command or tool may declare one of these, and the scorecard lists the last two:
  - where its rows are, separately for offline and live runs when they differ;
  - where its rows are and that they may be empty, with a reason;
  - that it returns no data, in which case its checks credit as today.
- CR35. A location names its format and a JSON Pointer. The specification has a case for each outcome:
  - in JSON output, the rows are the items of the array at the pointer. An empty array or `null` is zero rows. A missing member or any other value is not readable;
  - in newline-delimited JSON, each line where the pointer resolves is one row, and other lines are not rows. Empty output is zero rows. A line that is not JSON makes the location not readable;
  - for an MCP tool, the output is the tool result's text or structured content, and the location says which.
- CR16. A declared location governs only these generated checks: declared exit codes, byte bound, store unchanged, determinism, source label, the MCP call, and the MCP result bound.
  - When such a check would hold, it is not measured if any of its runs has zero rows, was cut, or has no readable location.
  - Where the file says the rows may be empty, these checks never credit, whatever the run returns. This is fixed from the file before the run. Zero rows then hold instead of being not measured, even with empty output: such a check is not marked as one that an empty result would satisfy, which is safe because it cannot credit. Its reds stay, and the dimension needs credit from another command or tool.
  - A red stays red. For `side-effect-integrity`, only another command's store-unchanged check can supply the credit.
  - Every other check ignores the location, among them the `nonsense` search, error-path and invalid-argument checks, whose right answer may be no rows.
- CR17. With nothing declared, the check runs and credits as today, and the scorecard flags the command or tool as unproven. The count of unproven commands and tools, out of all declared, stands beside the verdict.

**Must not run live**

- CR18. A read command or tool may be declared as one that must not run live, with a reason. A read command is one with no remote effect, whatever it writes locally, so a full sync qualifies. A remote writer cannot be declared this way; it keeps `remote_safe`.
- CR19. Its generated checks that would run it, and every runbook that uses it, leave the live and replay required sets. In those grades the engine starts the excluded command only to read its help, and never calls the excluded tool. The scorecard lists each check and runbook removed.
  - Its offline checks, its help, its place in the tool listing and its hints are still checked.
  - Excluding the sync command removes every check of the sync family and the source-label run that reads its store.
  - Excluding a command that a sync check runs, such as its list or search, removes the checks that run it.
  - When an exclusion leaves a probe with no command, the probe places no empty check, and CR20 alone decides the gap. When no command ever qualified, the existing rule still applies.
  - The file needs no live cost or call count for it.
- CR20. Each dimension that loses a crediting check this way needs a crediting check that runs a different command or tool, and never the excluded one. Crediting is fixed before the run, so the stated plan can show the gap. Otherwise the engine places one check there that is not measured, which refuses the baseline.
- CR21. The scorecard and the stated plan list each excluded command or tool with its reason, how many ran out of how many declared, and any gap CR20 finds. The stated plan shows this before a paid run starts.

**Reporting**

- CR32. Every list and count that any requirement here puts on the scorecard is also in the report that `--json` writes, so an agent that never reads the scorecard still sees it. Each new not-measured outcome maps to one of the judge's existing reasons, and names its own cause and next action.

**Existing files, ids and baselines**

- CR22. The new declarations need a new subject-file version, which `pql create` writes. Collection 1.4 still reads every version that 1.3 reads of subject files, baselines, recording sets, stated plans and recorded behaviour.
- CR23. An older file gets the new probes and the hint check, so a CLI that is green today can turn red, or not measured where CR4 cannot tell a rejection from a success, where a stream was cut, or where the confinement kills a command given the made-up flag or the long argument. The next action then names the remedy: move to the new file version and opt the command out.
- CR24. Every existing check keeps its id while its declarations are unchanged. Declaring a row location, or that the rows may be empty, changes the ids of the checks CR16 names and no others. A reason's text and a no-data declaration enter no id. A retired id is named by the user, never dropped by the engine. The refusal prints the complete list in the form the user passes back.

**Steering**

- CR25. Steering collection specification 1.1 pairs with collection 1.4 and is sealed in the same pull request. It accepts existing `steering` objects unchanged, `steering_version` `1.0` included, and that stays the only accepted value, in a file of version 1.2 or of the new version. It reads the trial stores steering 1.0 wrote.
- CR26. Steering 1.1 refuses a file that marks a must-not-run-live tool as live-safe, or that gives one tool two destructive declarations that disagree. A tool with only one declaration is not a disagreement. Trial observation and recording do not change, so the collector revision stays 1 and existing pools carry over. A changed tool listing, a corrected hint included, starts new pools, and a cost estimate counts those trials.

**Delivery**

- CR27. The rules are tried on real CLIs before the seal: first as throwaway probes before the text is drafted, then with the engine built against the draft. These runs are offline or replay existing recordings.
  - Every red and every unexplained not-measured result is resolved by hand, and so is a sample of holds for each new check. The plan fixes the sample size and the CLIs before the first trial.
  - The trial counts how many declared commands each probe reached.
- CR28. After the seal, the CLIs already graded are re-graded offline, then live with the owner's approval of the planned count and cost. Every red and every not-measured result is explained by hand, and a sample of holds is checked as in CR27. A mistake found in a sealed specification goes in a findings note and waits for a new version.
- CR29. The engine runs the complete public and private case sets against the draft before the seal, and any case it cannot reproduce blocks the seal. No case is skipped, and every comparison is fatal. Each outcome of each new check has a case, and breaking that check's rule makes a named case fail.
- CR33. The offline case recordings are made again with the new probes' runs before the engine is run against them, on macOS under the current verifier. They cover the public and private offline cases and include synthetic forms that show each new defect. A run that existed before must match its sealed recording in exit, output and changes to the home. The old recorder was removed after version 1.0 was sealed, so this work starts with a new one.
- CR30. No tracked file names a real subject or its data. The repository records counts and generic behaviour only, and a scan against a private deny list is run before each pull request.

### Key Flows

- CF1. Grading an existing CLI after the upgrade
  - **Trigger:** A user runs an offline grade with an unchanged subject file.
  - **Steps:** The existing checks run as before. The new probes run on each qualifying command when the CLI has a local store. A red names the command and the behaviour. The user fixes the CLI, or moves the file to the new version and opts the command out with a reason.
  - **Covered by:** CR1 to CR8, CR22, CR23, CR32
- CF2. Getting a live baseline with an unsafe reader
  - **Trigger:** A CLI has a read command that would page a whole account.
  - **Steps:** The author declares that it must not run live and why. The stated plan shows the exclusion and any uncovered dimension. The owner approves the run. The scorecard lists the exclusion, and the baseline is accepted when every affected dimension is credited elsewhere.
  - **Covered by:** CR18 to CR21, CR32

### Acceptance Examples

- CAE1. **Covers CR3, CR4.** Given a command that succeeds normally, when the made-up flag is added and it still exits 0, then `graceful-failure` is red.
- CAE2. **Covers CR3.** Given a command that fails without the flag because an argument is missing, when the probes run, then all three checks are not measured.
- CAE3. **Covers CR5.** Given a command that rejects the flag with a JSON error on standard output naming it with one dash, when the probe runs, then both checks hold.
- CAE4. **Covers CR7.** Given a Go command that panics on the flag and exits 2, when the probe runs, then `graceful-failure` is red.
- CAE5. **Covers CR1, CR8.** Given a file that opts every command out of the unknown-flag probe and has no authored check for its dimensions, when it is graded, then those dimensions are uncovered and an anchor is refused. Given an authored check that credits each of them, then they are green.
- CAE6. **Covers CR10.** Given a delete without its confirmation that exits 1 but removes the record, when the check runs, then `destructive-guard` is red.
- CAE7. **Covers CR10.** Given a delete that skips confirmation and calls its API, when the confinement kills it, then the check is not measured and never holds. If it changed the local store first, then it is red.
- CAE8. **Covers CR11.** Given a CLI that prints its full usage on every error, and declared refusal text that appears in that usage, when the control runs, then the refusal check is not measured.
- CAE9. **Covers CR13, CR14.** Given a remote writer tool that is never run and says `readOnlyHint: true`, when a live grade lists the tools, then `discoverability` is red. Given the same tool with no hints, then it is listed and nothing turns red.
- CAE10. **Covers CR16, CR17.** Given a command that prints an empty list and exits 0, when its row location is declared, then its exit-code check is not measured. When the file also says the rows may be empty, then the check holds without crediting, and it does not credit on a run with rows either. When nothing is declared, then it credits and the scorecard flags the command.
- CAE11. **Covers CR20.** Given one excluded reader and another command that credits every affected dimension, when an otherwise green live grade is anchored, then the baseline is accepted. Given no other such command, then it is refused.
- CAE12. **Covers CR25, CR26.** Given an unchanged file with a `steering` object and stored trials, when it is graded under steering 1.1, then the stored trials still count. When its server corrects a hint, then new pools start.
- CAE13. **Covers CR4.** Given a command whose file declares exit codes 0 and 1 as success, when it rejects the made-up flag with exit 1, then `graceful-failure` is not measured.
- CAE14. **Covers CR6.** Given a command that rejects the long argument cleanly and no authored `robustness` check, when it is graded, then the check holds and `robustness` is uncovered. Given one that crashes on it, then `robustness` is red.
- CAE15. **Covers CR31.** Given a delete that prints its refusal text, carries on, and exits 1 for a missing credential with or without confirmation, when the controls run, then `destructive-guard` is not measured. Given a delete that refuses, and whose confirmed call the confinement kills, then it holds.
- CAE16. **Covers CR11.** Given a control that is killed, times out or exits 0, when the unconfirmed call would hold, then the check is not measured.
- CAE17. **Covers CR16.** Given a search command with a declared row location, when the `nonsense` search correctly finds nothing, then that check holds and credits as today.
- CAE18. **Covers CR1.** Given a CLI declared to have no local store, when it is graded offline, then neither probe places a check, its earlier green stays, and the scorecard says it was not probed.
- CAE19. **Covers CR19.** Given an excluded command and an excluded tool that each record being started, when a live and a replay grade run, then neither records a start other than for help, and no request is made for them.
- CAE20. **Covers CR19, CR20.** Given an excluded command that was the only one with declared exit codes, and an MCP call that credits `execution`, when the grade is otherwise green, then the baseline is accepted.
- CAE21. **Covers CR12, CR13.** Given a CLI with no MCP server, when it is graded live, then no hint check is placed. Given a read-only tool declared destructive, then the file is rejected.
- CAE22. **Covers CR26.** Given a file that marks a must-not-run-live tool as live-safe, or two disagreeing destructive declarations, when it is read, then it is rejected before any trial.
- CAE23. **Covers CR22, CR24.** Given a 1.3 baseline and a recording set made under 1.3, when an unchanged file is replayed under 1.4, then the set is usable, every existing id matches, and the new checks appear as new.
- CAE24. **Covers CR18.** Given a remote writer declared as one that must not run live, when the file is read, then it is rejected.
- CAE25. **Covers CR32.** Given a grade with an unproven command and an excluded one, when it runs with `--json`, then the report lists both.
- CAE26. **Covers CR10, CR34.** Given a CLI that writes its store at every start, refusals included, when its start-up control is declared, then the check is not measured, even when the confinement kills the confirmed call. When no control is declared, then the check is red and its next action names the declaration. Given a CLI that refuses before it opens its store, when the control is declared, then the check holds only if the confinement kills the confirmed call. Given a start-up control that changes the store and is then killed, then its change still counts.
- CAE29. **Covers CR10.** Given a CLI that keeps one file per record and declares no store, when its unconfirmed delete removes a record file and prints the refusal text, then the check is red.
- CAE27. **Covers CR35.** Given a command whose rows may be empty, when it prints `null` at the location, then that is zero rows and its check holds without crediting. Given newline-delimited JSON with no output, then the byte-bound check also holds without crediting. When the member is missing, then the check is not measured.
- CAE28. **Covers CR9, CR31.** Given a delete that checks for an API key before it connects, when the declaration supplies a dummy key, then the confirmed call is killed by the confinement and a correct refusal holds.

### Success Criteria

- Each new check has run on at least one real CLI, or the close-out note says which did not and why.
- No red in the final re-grades, and no sampled hold, is shown to be the engine's or the specification's mistake.
- The close-out note gives, for each re-graded CLI, how many commands were probed out of all declared, the opt-outs needed, the not-measured results by cause, and the defects confirmed. It also says that the crash signatures were tuned on CLIs that were then re-graded.
- A CLI refused a live baseline only because of a must-not-run-live reader can have one after declaring it.

### Scope Boundaries

**Deferred for later**

- CLI-to-MCP parity, which needs a new judge rulebook and gets its own plan.
- Field-level comparison of API, store and CLI values, and regex predicates.
- Version-report, output-size, JSON-output and CSV-output probes.
- Findings FL-1, FL-3, FL-4 and FL-5 of the 1.2 findings note.
- Reading the help of argparse CLIs that have subcommands. Discovery does not read that format today, so their generated checks stay not measured.

**Not part of this work**

- Unknown-flag, oversized-argument and destructive-refusal probes in live grades.
- Guessing a tool's effect from its name.
- Waiving a dimension through an opt-out.
- Declaring that a tool destroys only local data. CR12 allows the declaration for remote writers only, and the specification states this limit.

### Dependencies / Assumptions

- In a CLI with a local store, a `writes: false` command that fails its ordinary offline run is already red or not measured in the store-unchanged probe, so CR3 should add no authoring there. This follows from the sealed text and has not been tried on a real CLI. Commands declared to write are not probed; CR27 counts how many that leaves out, and if the probes reach fewer than half of the declared `safe` commands across the CLIs tried, CR1 returns to the owner before drafting.
- Cobra and argparse were tried once each and name an unknown flag. argparse reports a missing argument first, which CR3 handles. urfave and clap have not been tried; CR27's first trial covers them.
- CLIs print a refusal that can be told apart from their usage text. If the trial shows that more than half of the destructive commands tried cannot, or that CR31 leaves more than half of the correct refusals not measured, CR9 to CR11, CR31 and CR34 return to the owner before drafting.
- Row locations, reasons for empty rows, refusal text, confirmation arguments, start-up controls, exclusions and opt-outs are the author's claims. The scorecard shows them and the engine cannot prove them.

### Outstanding Questions

None block the work. Planning answered the deferred questions:

- Requirement numbers: KTD16.
- The maximum number of checks: U4 recomputes it, and Risks & Dependencies gives the estimate.
- Errata and findings FL-6 and FL-7: KTD17.
- Row locations for authored checks: KTD18.
- The split into pull requests: KTD1.

**Deferred to implementation**

- The exact crash signatures of CR7, fixed by U1.
- Which existing judge reason an unreadable or cut location maps to, fixed by U4 against rulebook §13.

### Sources / Research

- `docs/specs/conformance-collection-1.3/`: `collection-rules.md` (QS6, QS7, QO1 to QO5, QP1 to QP9, QA8), `credit-and-routes.md` §1, §2 and §5, `collection-contract.md` (QE2, QE4, QE7), `live-and-replay.md` (QL3, QL12, QL13, QL15, QL43, QL48, QL52, QL55).
- `docs/specs/judge-1.0/rulebook.md`: C3, C8, D4, D8, V2, N3 and N5 decide how an uncredited, unobserved or missing check affects the grade; X4 rules out a known-defect marker on `destructive-guard`.
- `docs/specs/steering-collection-1.0/steering-rules.md`: LS0, LS1, LS4, LS11 and LS12 on pairing, file versions, live-safe tools and pools.
- `docs/plans/2026-12-12-conformance-1.3-change-list.md`: how the previous version was made as a closed change list.
- `docs/solutions/best-practices/judge-agreement-does-not-validate-a-case-record.md`: why CR29 asks for engine runs and not only judge agreement.
- `docs/solutions/best-practices/linux-checks-before-macos-evidence-run.md` and `docs/solutions/best-practices/parity-replay-runs-apart-from-the-necessity-evidence.md`: the order of the macOS work.
- `docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`: why U4 traces a false red and a false green for each rule.
- `docs/solutions/best-practices/appended-environment-value-loses-to-inherited-copy.md`: why U5 removes an inherited variable first.

---

## Planning Contract

**Product Contract preservation:** requirements, decisions and examples are unchanged. The questions deferred to planning are answered, and each answer names its decision.

### Key Technical Decisions

- KTD1. **The draft, the engine and both seals share one branch and one pull request.** `main` stays on collection 1.3 and steering 1.0 until it merges. Collections 1.1, 1.2 and 1.3 were delivered this way, because one `pql` binary writes one record version and nothing on `main` may rely on an unsealed specification. The re-grades follow in a second pull request.
- KTD2. **Each new kit is a full copy of the last one, edited from a closed change list.** The list is `docs/plans/2026-12-24-conformance-1.4-change-list.md`, on the pattern of 1.3's. The copy keeps file modes: 1.3's first evidence run failed because 216 scripts lost theirs.
- KTD3. **Hand trials come before any specification text, and can stop the work.** They cover every CLI already graded, plus one small urfave CLI and one small clap CLI. The sample is every red, every unexplained not-measured result, and five holds per new check per CLI, or all of them when there are fewer. Declared and reached commands are counted from the subject file by a script that does not read the engine's output. Implements CR27.
- KTD4. **The new subject-file version is `1.3`.** It is the next number in the file's own sequence, which is separate from the specification's.
- KTD5. **Output formats change only where a new field forces it.**

  | Format | Written | Read |
  |---|---|---|
  | record and baseline | `1.4` | every version 1.3 reads, and `1.4` |
  | recording set `facts.spec_version` | `1.4` | `1.2`, `1.3`, `1.4` |
  | `recording_version` | `1` | `1` |
  | `behaviour_version` | `1.1` | `1.0`, `1.1` |
  | `plan_version` | `3` | `2`, `3` |
  | `report_version` | `4` | not read |

- KTD6. **The new probes decide their own outcome, after the shared causes.** The existing exit-code step calls an undeclared non-zero code wrong, and CR4 needs that code to hold. The probes keep the shared handling of kills, budgets and harness faults where CR2 says so, then branch.
- KTD7. **The ordinary run is made once and shared by the three new checks only.** The existing probes keep their own runs, so their evidence does not change. The shared run extends the per-key run cache that MCP and live checks already use.
- KTD8. **The form of the invocation key changes only for the refusal check.** The two probes need no new key member: the made-up flag and the long argument are ordinary words, straight after the command. The refusal check's environment enters its key as names and value digests, and is absent when nothing is declared. Existing runs keep their keys.
- KTD9. **The scripted host still decides whether change detection worked.** QT4 says its result replaces a recording's, and `case-007` depends on that. The engine applies the result to each refusal run that asks for change detection: the unconfirmed call, the confirmed call and the start-up control. Recordings already note the result for each run, so this adds no field to them.
- KTD10. **The engine reports zero rows as `not_observed` with `empty_target`.** The judge already allows that reason from the engine, so byte-bound target sizes keep their meaning. This does not apply to a may-be-empty check. That check is placed with crediting and empty-satisfiable both false, and zero rows then hold as CR16 says. For its live determinism check, the text also lifts two existing outcomes when both runs have zero rows: `empty_comparison` for equal empty output, and `runs_not_comparable` for a response with an empty body. Outputs that differ stay red.
- KTD11. **Offline checks get a closed list of causes, as live checks have.** Next actions depend only on the judge's reason today, so CR32's distinct next actions have nowhere to come from.
- KTD12. **Hints travel through `observe.MCPFacts`.** Each hint is kept as true, false, missing or malformed. Recording sets do not change, because a replay runs the MCP server again.
- KTD13. **One exclusion rule serves every place that puts a command or tool in a live grade.** These are direct commands, runbooks, MCP calls, the sync family with its list, search and count commands, and store source labels. The plan-time gap report groups the planned crediting checks by dimension. The judge still decides the verdict.
- KTD14. **The new recorder drives the production launcher and profile.** It first records existing runs and compares them with the sealed files. A difference blocks the seal until it is explained, and the sealed recording is never replaced to match. Implements CR33. (session-settled: user-approved — chosen over accepting the new recording: the old one is the evidence earlier versions were sealed on.)
- KTD15. **The private cases run before the seal and again after the merge.** A different model writes them from the draft text. A separate agent runs them outside the repository and passes back counts and rule names only. The second score is weaker evidence than in earlier versions, and the seal note says so. Implements CR29. (session-settled: user-approved — chosen over scoring only after the merge: a mistake found before the seal can still be fixed.)
- KTD16. **New behaviour gets new requirement numbers.** They are appended to `docs/requirements.md` after the last existing number, as 1.2 did, and existing entries keep their wording. The owner approves the new digest by merging.
- KTD17. **Two known gaps in 1.2 are closed in the text.** FL-6: the text names the MCP `_meta` members the engine already sends. FL-7: a request is finished when its body reaches its own end, which is how the engine reads it. Errata of 1.2 that apply are folded in, and engine behaviour does not change. (session-settled: user-approved — chosen over leaving them for a later version: the text then matches what the engine does.)
- KTD18. **Authored checks do not get row locations.** QA9 already lets an author test for empty results. (session-settled: user-approved — chosen over extending CR15 to authored checks: it adds authoring without covering a new defect.)
- KTD19. **Promotions made under 1.3 carry forward at its manifest digest, if the sandbox profile is unchanged.** Those made under 1.1 and 1.2 still do. This follows what 1.3 did for 1.2.
- KTD20. **Steering 1.1 leaves the pool condition alone.** The rulebook value `1.0` and collector revision 1 stay in the condition digest, so stored trials keep counting. Implements CR26.

### High-Level Technical Design

**Order of work and where it can stop**

```mermaid
flowchart TB
  T1[Hand trials on real CLIs] --> G1{Enough commands reached, enough refusals judged?}
  G1 -->|no| O[Back to the owner]
  G1 -->|yes| D[Draft both specifications]
  T1 -.-> R[Recorder matches sealed recordings]
  D --> V[Specification review and blind derivation]
  V --> K[File formats and run keys]
  K --> F[Synthetic forms and recordings]
  V --> P[Private cases written]
  R --> F
  P --> F
  K --> E[Engine]
  F --> C[Public cases]
  E --> X[All public and private cases reproduce]
  C --> X
  P --> X
  X --> T2[Engine trial on real CLIs]
  T2 --> S[macOS evidence, then both seals]
  S --> M[Owner merges]
  M --> Z[Re-grades and close-out]
```

**What each part of the engine gains**

```mermaid
flowchart TB
  SF[subject: file version 1.3] --> PL[plan: new checks, exclusions, crediting, gaps]
  PL --> CO[collect: shared run, refusal controls]
  CO --> CF[confine: production sandbox]
  CO --> SC[scripted: recorded runs]
  CF --> OB[observe: streams, home changes, MCP hints]
  SC --> OB
  OB --> DE[decide: probes, refusal, rows, hints]
  DE --> RE[record: outcomes and offline causes]
  RE --> JU[judge 1.0, unchanged]
  JU --> OUT[scorecard, report, stated plan, baselines]
```

**How the refusal check is decided** (CR10, CR11, CR31 and CR34 own the rules)

```mermaid
flowchart TB
  A[Unconfirmed call] --> W{Change detection works, or nothing to compare?}
  W -->|no| NM[Not measured]
  W -->|yes| B{Data changed?}
  B -->|yes| C{Start-up control also changed data?}
  C -->|yes| NM
  C -->|no, or none declared| RED[Red]
  B -->|no, or nothing to compare| K{Killed by the sandbox?}
  K -->|yes| NM
  K -->|no| L{Crash or over budget?}
  L -->|yes| RED
  L -->|no| T{Non-success exit with the declared text?}
  T -->|no| NM
  T -->|yes| F{Made-up-flag control allows a hold?}
  F -->|no| NM
  F -->|yes| S{Nothing to compare, or start-up control changed data?}
  S -->|yes| Q1{Confirmed call killed by the sandbox?}
  S -->|no| Q2{Confirmed call killed, or changed data?}
  Q1 -->|no| NM
  Q2 -->|no| NM
  Q1 -->|yes| H[Holds and credits]
  Q2 -->|yes| H
```

**How rows affect a governed check that would otherwise hold** (CR15, CR16 and CR17 own the rules)

| Declared | Rows found | Zero rows | Not readable or cut |
|---|---|---|---|
| nothing | credits, flagged | credits, flagged | credits, flagged |
| location | credits | not measured | not measured |
| location, may be empty | holds, no credit | holds, no credit | not measured |
| returns no data | credits, listed | credits, listed | credits, listed |

### Sequencing

- Linux checks go green on a commit before any macOS recording or evidence run on it.
- The draft kits become the active kits on the branch in U4. Until then every check reads the sealed ones and says nothing about the drafts.
- `check.sh` first passes in full on the drafts at U15, once the cases are rebuilt. Until then the pending list names each case not yet rebuilt.
- Specification text is final before the private cases are written, and they are written before recording starts. A later change to the text means checking them again.
- Recordings are final before the evidence run, because a kit's recordings, cases, schemas and subjects are tested paths. A later change to any tested path means a new evidence run. The seal commit adds only `KIT.sha256` files and documents, which are not tested paths.
- The parity replay runs apart from the other evidence. It took about 92 minutes last time, and the evidence suite over two hours.
- A throwaway commit that adds both `KIT.sha256` files runs `check.sh` before the real seal. Two checks failed for the first time on the last seal commit.

### System-Wide Impact

- **People who grade CLIs.** An unchanged subject file can turn red or not measured (CR23), and every report has a new version.
- **Scripts that read `--json`.** `report_version` becomes `4`. The schema rejects unknown fields, so a strict reader must update.
- **Baselines and stored trials.** Both carry over (CR24, CR26). A file that declares row locations gets new ids for those checks and retires the old ones by name.
- **Grade time.** An offline grade makes up to three more runs per probed command and up to four per refusal check.

### Risks & Dependencies

| Risk | Mitigation |
|---|---|
| CLIs that write their store at every start declare few `writes: false` commands, so the probes reach little | U1 measures it against CR1's stated limit before any drafting |
| The current sandbox does not reproduce the sealed recordings | U2 tests it first, before other work depends on it |
| All 181 offline cases change, so a wrong expectation can look like a wrong engine | Expected results come from the text through an independent reader; U15 allows no case-specific harness change |
| The check count and record size approach the judge's 16 MiB limit | U4 recomputes QE10's bounds. The current estimate is 5,123 checks and about 14.3 MiB |
| macOS evidence is refused by the known `/dev/fd` fault (issue 54) | Rerun the refused step alone, as the owner ruled for 1.3, and record it |
| The branch is long-lived and very large | U3 comes early, and the branch is brought up to date with `main` before each review |
| A real CLI's name or data reaches a tracked file | CR30's deny-list scan runs before each push |

---

## Implementation Units

| Unit | Title | Key files | Depends on |
|---|---|---|---|
| U1 | Hand trials on real CLIs | outside the repository; change list | none |
| U2 | Offline recorder | `internal/confine`, `scripts/check-behaviour.py` | none |
| U3 | Checks for two steering folders and older kits | `check.sh`, `internal/docrefs`, `internal/kitpath` | none |
| U4 | Draft both specifications | `docs/specs/`, `docs/requirements.md` | U1, U3 |
| U5 | Subject file 1.3, format versions and run keys | `internal/subject`, `internal/store`, `internal/recording`, `internal/confine` | U4 |
| U6 | Synthetic forms, private cases and recordings | `testdata/`, kit `behaviour/` | U2, U4, U5 |
| U7 | Unknown-flag and oversized-argument probes | `internal/plan`, `internal/collect`, `internal/decide` | U5 |
| U8 | Destructive refusal | `internal/collect`, `internal/decide`, `internal/throwaway` | U7 |
| U9 | Row locations | `internal/decide`, `internal/plan` | U5 |
| U10 | MCP hints and destructive tools | `cmd/pql/live_mcp.go`, `internal/observe` | U5 |
| U11 | Must-not-run-live | `internal/plan` | U5, U10 |
| U12 | Reports, causes and baselines | `internal/record`, `internal/grade`, `internal/scorecard` | U7 to U11 |
| U13 | Steering 1.1 in the engine | `internal/subject/steering.go`, `internal/grade` | U10, U11 |
| U14 | Public cases | kit `cases/`, `scripts/` | U4, U6 |
| U15 | Run every public and private case | `internal/corpusrunner` | U6 to U14 |
| U16 | Engine trial on real CLIs | outside the repository; change list | U15 |
| U17 | Evidence and both seals | kits, `internal/standing` | U16 |
| U18 | Re-grades and close-out | `docs/specs/`, `docs/plans/` | U17 |

### PR1: Collection 1.4 and steering 1.1

Waits on: nothing.

### U1. Hand trials on real CLIs

- **Goal:** Learn whether the new rules work on real CLIs before writing them down.
- **Requirements:** CR27, CR7, CR30; KTD3.
- **Dependencies:** none.
- **Files:** throwaway scripts and results outside the repository; `docs/plans/2026-12-24-conformance-1.4-change-list.md` records counts and generic behaviour.
- **Approach:**
  1. List the CLIs, the sample rule and the stop limits before the first run.
  2. Run each new offline rule by hand under the production confinement.
  3. Read MCP hints from tool listings, and look for empty results in existing recordings.
  4. Fix CR7's closed list of crash signatures from what was seen, with a near miss for each.
  5. Compare the counts with the two limits in Dependencies / Assumptions.
- **Execution note:** This is a probe, not product code. No model and no live API is called.
- **Test scenarios:** Test expectation: none -- the output is evidence, and U14 turns each behaviour seen into a case.
- **Verification:** Every sampled result has a written explanation. Both limits are met, or the work has stopped and returned to the owner.

### U2. Offline recorder

- **Goal:** Record any synthetic form again under the confinement `pql` uses.
- **Requirements:** CR33; KTD14.
- **Dependencies:** none.
- **Files:** `internal/confine/record_behaviour_darwin_test.go` (new), `internal/confine/parity_full_support_test.go`, `scripts/check-behaviour.py`, `AGENTS.md`.
- **Approach:**
  1. Compare the current profile and launcher digests with those in the sealed recordings, and explain any difference.
  2. Build the recorder on the parity harness, which already runs every sealed invocation through the production verifier.
  3. Replace the `AGENTS.md` sentence that says no form can be recorded again.
- **Patterns to follow:** the parity tests in `internal/confine`; the removed recorder at commit 490d650 for what it captured, not for its code.
- **Test scenarios:**
  - Recording an existing form gives the sealed exit, output and home changes for every invocation.
  - A form changed by one output byte fails the comparison and names the invocation.
  - A run where the sandbox was not applied writes nothing and fails.
  - A recording that lacks one planned invocation is reported as missing.
- **Verification:** All 54 existing forms match on macOS 27.2, run outside any agent sandbox.

### U3. Checks for two steering folders and older kits

- **Goal:** Let new kits stand beside sealed ones without weakening a check.
- **Requirements:** CR25; KTD1.
- **Dependencies:** none.
- **Files:** `check.sh`, `internal/kitpath/kitpath.go`, `internal/docrefs/rootdocs_test.go`, `internal/docrefs/ledger_test.go`, `scripts/kit-state.sh`, `scripts/check-draft.py`, `scripts/test_collection_gate.py`.
- **Approach:**
  1. Resolve steering clauses from the active steering path instead of requiring exactly one folder.
  2. Read the steering path from `scripts/steering-kitpath.txt` where `check.sh` names 1.0.
  3. Add digest checks for sealed conformance 1.3 and steering 1.0.
- **Test scenarios:**
  - Two steering folders with one active resolve every steering clause from the active one.
  - An active path that names no folder fails.
  - One changed byte, one extra file or one missing file in sealed 1.3 or steering 1.0 fails its check.
  - A computation script without its executable mode fails the kit check on Linux.
- **Verification:** `check.sh` passes with today's kits, and each new check fails on its planted fault.

### U4. Draft both specifications

- **Goal:** Write 1.4 and 1.1 so that an engine and cases can be built from the text alone.
- **Requirements:** every CR; KTD2, KTD4, KTD5, KTD10, KTD11, KTD16, KTD17, KTD18, KTD20.
- **Dependencies:** U1, U3.
- **Files:** `docs/specs/conformance-collection-1.4/` (new), `docs/specs/steering-collection-1.1/` (new), `docs/plans/2026-12-24-conformance-1.4-change-list.md`, `docs/requirements.md`, `internal/docrefs/docrefs_test.go`, `internal/docrefs/rule-ledger.json`, `internal/docrefs/steering-rule-ledger.json`, `internal/kitpath/kitpath.go`, `scripts/kitpath.txt`, `scripts/steering-kitpath.txt`, `internal/corpusrunner/pending.txt`, `internal/corpusrunner/steering-pending.txt`, `internal/plan/live_test.go`, `internal/plan/offline12_test.go`, `.gitignore`, `CONCEPTS.md`.
- **Approach:**
  1. Write the closed change list, one row per changed clause.
  2. Copy both kits with their modes. Add the 1.4 `recordings/` exceptions to `.gitignore`, and check that the tracked file list matches 1.3's apart from `KIT.sha256`. Then make only the listed changes to text, schemas and shared scripts.
  3. For each outcome, name the judge reason, the cause and the next action. State when crediting is fixed.
  4. Trace a false red and a false green for every changed verdict rule.
  5. Recompute QE10's bounds from the new maximum.
  6. After the review, make the drafts the active kits, update every script and test that names the old ones, and list each case not yet rebuilt as pending. `TestLiveCorpus` and `TestOffline12Corpus` skip pending cases and report how many, so the gate stays usable for U7 to U13.
  7. State the limits the requirements list: echoed flags, unknown runtimes, local-only destructive tools and the author's claims.
- **Execution note:** The main agent writes the text. Review runs before any engine unit starts: standards, staff engineer, measurement and test reviewers, one reviewer on a different model, then a blind derivation.
- **Test scenarios:**
  - Every changed clause has a ledger entry, or a pending one that must clear by the end of the pull request.
  - A valid 1.3 subject file, baseline and recording set each pass the new schemas unchanged.
  - Each new declaration has one schema example that passes and one that fails for a single reason.
  - A blind reader given only the text derives the same outcome for each row of the refusal and row tables.
- **Verification:** The review has no open Blocker or Major finding, and the citation tests and each kit's file-set and schema checks pass with the drafts active. U5 follows at once, because the recording-schema test compares the engine's copy with the active kit's.

### U5. Subject file 1.3, format versions and run keys

- **Goal:** Read and write the new formats while older files keep working.
- **Requirements:** CR8, CR9, CR12, CR15, CR18, CR22, CR24, CR25, CR35; KTD4, KTD5, KTD8.
- **Dependencies:** U4.
- **Files:** `internal/subject/subject.go`, `internal/subject/rules.go`, `internal/subject/live_shape.go`, `internal/subject/live_rules.go`, `internal/subject/create.go`, `internal/store/baseline_schema.go`, `internal/store/baselines.go`, `internal/store/store.go`, `internal/recording/replay_schema_data.go`, `cmd/pql/live_recording.go`, `internal/grade/live_front.go`, `internal/confine/resolver.go`, `internal/confine/environment.go`, `internal/scripted/shape.go`, `internal/scripted/reader.go`; tests beside each.
- **Approach:** Parse every new declaration here, once, for later units to use. Gate each on file version `1.3`. Make the key and environment change of KTD8 here too, because U6 cannot record a refusal run that the engine cannot resolve. Read behaviour formats `1.0` and `1.1`. The live recorder writes `1.4`; it still writes `1.2` today.
- **Test scenarios:**
  - Covers CAE24. A remote writer declared must-not-run-live is rejected.
  - Covers CAE21. A read-only tool declared destructive is rejected.
  - A new declaration in a `1.0`, `1.1` or `1.2` file is rejected as an unknown member.
  - A refusal declaration with one part missing is rejected and names the part.
  - A placeholder in a tool's destructive field is rejected.
  - A refusal run with a declared dummy key resolves, and its key holds the name and a digest, never the value.
  - An inherited variable of the same name does not reach the run.
  - An existing `1.0` recording reads unchanged, and every existing key stays the same.
  - `pql create` writes version `1.3` without the optional declarations.
  - Covers CAE23. A 1.3 baseline and a recording set made under 1.3 both read.
- **Verification:** Existing subject, baseline and recording tests pass, changed only where a version is asserted.

### U6. Synthetic forms, private cases and recordings

- **Goal:** Give the cases recorded behaviour for every new run and defect.
- **Requirements:** CR29, CR33; KTD8, KTD14, KTD15.
- **Dependencies:** U2, U4, U5.
- **Files:** `testdata/collection-subject/form_*.go` (new forms), `testdata/live-subject/mcp.go`, `docs/specs/conformance-collection-1.4/behaviour/`, `docs/specs/conformance-collection-1.4/subjects/`, `scripts/check-behaviour.py`, `scripts/test_corpus_controls.py`.
- **Approach:**
  1. Add one form per new defect and one near miss for each. Keep each form to one broken rule.
  2. Add MCP server variants for true, false, missing and malformed hints.
  3. Have the checker list the runs each case needs from the text, not from the engine's plan.
  4. Before recording starts, a different model writes the private cases, subject files and forms from the reviewed draft, outside the repository.
  5. Record all public forms on macOS. A separate agent that does not write the engine records the private ones and keeps them outside the repository.
- **Test scenarios:**
  - Every existing run in all 54 forms matches its sealed recording.
  - Forms exist for: a flag ignored, a flag rejected, a panic with an ordinary exit code, and a crash on a long argument.
  - Forms exist for: a guarded delete, an unguarded delete, a delete that warns and carries on, a store written at start-up, one file per record, and a delete that checks for a key first.
  - A form that prints text close to a crash signature is not treated as a crash.
  - Removing one new run from a recording fails the checker.
- **Verification:** `scripts/check-behaviour.py` passes and no tracked recording holds host-dependent bytes.

### U7. Unknown-flag and oversized-argument probes

- **Goal:** Find commands that ignore unknown flags or crash on a long argument.
- **Requirements:** CR1 to CR8; KTD6, KTD7, KTD8.
- **Dependencies:** U5.
- **Files:** `internal/plan/plan.go`, `internal/collect/homes.go`, `internal/collect/collect.go`, `internal/decide/level7.go`, `internal/decide/level8.go`, `internal/decide/probes.go` (new), `internal/observe/crash.go` (new); tests beside each.
- **Approach:** Place three checks per qualifying command. Decide the ordinary run first, then each check. Keep crash detection in one function, which U8 reuses.
- **Execution note:** Test-first, one failing test per outcome row of CR4 to CR6.
- **Test scenarios:**
  - Covers CAE1. A command that succeeds and still exits 0 with the flag is red.
  - Covers CAE2. A failing ordinary run leaves all three checks not measured.
  - Covers CAE3. A JSON error on standard output naming the flag with one dash holds both checks.
  - Covers CAE4. A Go panic that exits 2 is red.
  - Covers CAE13. A rejection with a declared success code is not measured.
  - Covers CAE14. A clean rejection of the long argument holds without credit.
  - Covers CAE18. `store_backed` false or a placeholder places no new check.
  - Covers CAE5. Opting every command out leaves the dimension uncovered.
  - A kill by the sandbox and a time-out on a slow host are both not measured.
  - A stream cut before the flag appears leaves the message check not measured.
  - The ordinary run starts once for the three checks.
- **Verification:** Existing check ids and evidence do not change for a file with `store_backed` false.

### U8. Destructive refusal

- **Goal:** Credit a delete only when its missing confirmation is what stopped it.
- **Requirements:** CR9, CR10, CR11, CR31, CR34; KTD8, KTD9.
- **Dependencies:** U7.
- **Files:** `internal/plan/plan.go`, `internal/collect/homes.go`, `internal/throwaway/prepare.go`, `internal/decide/store.go`, `internal/decide/refusal.go` (new), `internal/scripted/reader.go`; tests beside each.
- **Approach:**
  1. Build the confirmed call from the unconfirmed one and the declared insertion.
  2. Give each run a fresh home and the declared environment, through U5's resolver.
  3. Extend the store comparison to a seed with no declared store, only for this check.
  4. Decide in the order the refusal diagram shows.
- **Execution note:** Test-first. The confirmed call destroys data in its home, so prove the sandbox gate before enabling it.
- **Test scenarios:**
  - Covers CAE6. A delete that removes the record and exits 1 is red.
  - Covers CAE7. A killed unconfirmed call is not measured, and is red if it changed the store first.
  - Covers CAE8. Refusal text that also appears in usage output is not measured.
  - Covers CAE15. A delete that warns and then fails for a missing credential is not measured.
  - Covers CAE16. A made-up-flag control that is killed, times out or exits 0 blocks a hold.
  - Covers CAE26. Each of the four start-up control cases gives its stated outcome.
  - Covers CAE28. A dummy key lets a correct refusal hold.
  - Covers CAE29. A removed record file is red when no store is declared.
  - When confinement is not shown to be applied, the confirmed call never starts, tested at the launcher.
  - A failed change-detection control leaves the check not measured.
  - No live or replay grade plans any run of this check.
- **Verification:** Breaking each control in turn makes its named test fail.

### U9. Row locations

- **Goal:** Stop an empty result from earning credit where the author says where rows are.
- **Requirements:** CR15, CR16, CR17, CR35; KTD10.
- **Dependencies:** U5.
- **Files:** `internal/decide/rows.go` (new), `internal/decide/authored.go`, `internal/decide/level8.go`, `internal/decide/store.go`, `internal/decide/live_comparison.go`, `internal/decide/mcp.go`, `internal/plan/plan.go`, `internal/plan/live_credit.go`; tests beside each.
- **Approach:** Reuse the existing JSON Pointer reader and add one for newline-delimited JSON. Apply the rows rule after a governed check would hold, so a red is never hidden.
- **Test scenarios:**
  - Covers CAE10. An empty list is not measured with a location, holds without credit when it may be empty, and credits when nothing is declared.
  - Covers CAE17. The `nonsense` search credits on no rows.
  - Covers CAE27. `null` is zero rows, a missing member is not readable, and empty newline-delimited output is zero rows.
  - A line that is not JSON makes a newline-delimited location not readable.
  - A determinism check whose API responses match, with rows in one run and none in the other, stays red because the outputs differ. When both runs return the same zero rows at a declared location, it is not measured.
  - An empty result that also exits with a wrong code stays red.
  - A may-be-empty command that returns `[]`, `null` or nothing in both live runs, from an API whose body is empty, holds its determinism check without credit.
  - An MCP result reads rows from the declared part, text or structured content.
- **Verification:** Only the checks CR16 names change behaviour or ids.

### U10. MCP hints and destructive tools

- **Goal:** Find tools whose hints contradict what the author declared.
- **Requirements:** CR12, CR13, CR14; KTD12.
- **Dependencies:** U5.
- **Files:** `cmd/pql/live_mcp.go`, `internal/observe/mcp.go`, `internal/decide/mcp.go`, `internal/plan/live.go`, `internal/plan/mcp.go`; tests beside each.
- **Approach:** Keep hints from the raw listing entries that the engine already receives. Place one check on the shared listing run. Leave out calls and runbook steps for a destructive tool when the scope has no `destructive`.
- **Test scenarios:**
  - Covers CAE9. A never-run writer that says `readOnlyHint: true` is red, and with no hints it is listed only.
  - Covers CAE21. A CLI with no MCP server gets no hint check.
  - A tool declared destructive that says `destructiveHint: false` is red.
  - A hint whose value is not a boolean is listed as malformed and turns nothing red.
  - A failed or incomplete listing is not measured.
  - A consistent listing holds and earns no credit.
  - A replay of a recording set made under 1.3 still places and decides the check.
- **Verification:** The import-guard test passes without a new exception.

### U11. Must-not-run-live

- **Goal:** Let a CLI with an unsafe reader have a live baseline, and show what was left out.
- **Requirements:** CR18 to CR21; KTD13.
- **Dependencies:** U5, U10.
- **Files:** `internal/plan/live.go`, `internal/plan/live_credit.go`, `internal/plan/stated.go`, `internal/grade/omissions.go`, `internal/grade/planned.go`, `scripts/stated_plan.py`, `scripts/live_required.py`; tests beside each.
- **Approach:** Add the exclusion test at each place KTD13 names. Then group the remaining crediting checks by dimension, and place CR20's one check for each gap.
- **Test scenarios:**
  - Covers CAE11. An excluded reader is accepted when another command credits each dimension, and refused when none does.
  - Covers CAE19. An excluded command starts only for help, and an excluded tool is never called, in live and in replay.
  - Covers CAE20. A dimension credited by an MCP call alone is enough.
  - Excluding the sync command removes the whole sync family and the source-label run that reads its store.
  - Excluding the sync's list or search command removes only the checks that run it.
  - The stated plan shows exclusions, counts and gaps before approval.
  - The excluded command's offline checks still run.
- **Verification:** The synthetic subject's start log holds no excluded start other than help.

### U12. Reports, causes and baselines

- **Goal:** Put every new fact where people and agents will read it.
- **Requirements:** CR1, CR8, CR14, CR17, CR21, CR23, CR24, CR32; KTD5, KTD11.
- **Dependencies:** U7, U8, U9, U10, U11.
- **Files:** `internal/record/actions.go`, `internal/record/record.go`, `internal/grade/presentation.go`, `internal/grade/scorecard_detail.go`, `internal/grade/baselines.go`, `internal/scorecard/scorecard.go`, `cmd/pql/report_schema_test.go`, `cmd/pql/json_report_test.go`, `docs/live-grading.md`, `README.md`.
- **Approach:** Build each list once as data, then have both the scorecard and the report read it.
- **Test scenarios:**
  - Covers CAE25. `--json` lists an unproven command and an excluded one.
  - Every list and count on the scorecard has a matching report field, checked from one table.
  - Each new not-measured outcome prints its own cause and next action.
  - An older file made red by a new probe is told to move to file version `1.3` and opt the command out.
  - Declaring a row location retires only the governed ids, and the refusal prints them in the form `--retired` reads.
  - Declared environment values appear nowhere in the record, report or scorecard.
- **Verification:** Reports validate against the new schema, and an unknown field is still rejected.

### U13. Steering 1.1 in the engine

- **Goal:** Accept the new file version for steering and refuse declarations that disagree.
- **Requirements:** CR25, CR26; KTD20.
- **Dependencies:** U10, U11.
- **Files:** `internal/subject/steering.go`, `internal/subject/subject.go`, `internal/grade/live_front.go`, `internal/grade/steering_store.go`, `cmd/pql/steering_run.go`, `docs/steering.md`; tests beside each.
- **Approach:** Accept `steering` in file versions `1.2` and `1.3`, and add the two refusals beside the existing live-safe rules.
- **Test scenarios:**
  - Covers CAE22. Both contradictory files are rejected before any trial.
  - Covers CAE12. Stored trials still count for an unchanged file, and a corrected hint starts new pools.
  - A tool with only one destructive declaration is accepted.
  - The condition digest for an unchanged subject is byte-identical before and after this change.
- **Verification:** Scripted steering tests pass, and no paid trial is run.

### U14. Public cases

- **Goal:** Give every outcome of every new rule a case with an expected result taken from the text.
- **Requirements:** CR29 and every CAE; KTD2.
- **Dependencies:** U4, U6.
- **Files:** `scripts/migrate-collection-1.4.py` (new), `scripts/build-live-case.py`, `scripts/check-case-ids.py`, `scripts/check-case-outcomes.py`, `scripts/test_migrate_collection.py`, both new kits' `cases/`, `examples/` and `CASES.md`.
- **Approach:**
  1. Migrate live and replay cases that no new rule touches by changing versions only.
  2. Rebuild the 181 offline cases with their new required checks. Existing checks keep their ids and outcomes.
  3. Write new cases, each with one broken rule. An agent that does not write the engine derives the expected results.
- **Test scenarios:**
  - A migrated case that differs in anything but the listed fields fails the migration test.
  - Every CAE has a case.
  - Every outcome of each new check has a case, checked against a list taken from the text.
  - A planted wrong outcome, id or count in a case fails the case checks.
  - Tool counts in steering cases match the listing they describe.
- **Verification:** The judge reproduces every judge-checked case, and coverage reports no missing new rule.

### U15. Run every public and private case

- **Goal:** Show that the engine and the text agree before the text is sealed.
- **Requirements:** CR29; KTD15.
- **Dependencies:** U6, U7, U8, U9, U10, U11, U12, U13, U14.
- **Files:** `internal/corpusrunner/`, `internal/corpusrunner/pending.txt`, `internal/docrefs/unmapped-rules.txt`, `check.sh`; the private half stays outside the repository.
- **Approach:**
  1. Run all public cases with every comparison fatal and an empty pending list.
  2. Have a separate agent run U6's private cases and report back.
  3. Treat a harness change needed by one case as a finding about that case.
  4. When a case and the engine disagree, settle it from the text. If the text has two readings, stop and report both.
- **Test scenarios:**
  - Breaking each new rule in the engine makes a named public case fail for that rule's own reason.
  - A case that cannot be run fails the run, and no case is skipped as pending.
  - The existing checks of `case-007` keep their outcomes with the new recordings.
  - The private run reports counts and rule names only.
- **Verification:** No case is skipped, pending or unreproduced, public or private.

### U16. Engine trial on real CLIs

- **Goal:** Find mistakes in the rules while they can still be changed.
- **Requirements:** CR27, CR30; KTD3.
- **Dependencies:** U15.
- **Files:** results outside the repository; `docs/plans/2026-12-24-conformance-1.4-change-list.md` for counts and any text change.
- **Approach:** Grade U1's CLIs offline and replay their existing recordings, then check the results by KTD3's sample. A text change returns to U4's review for that clause, then repeats the affected parts of U6, U14 and U15.
- **Test scenarios:** Test expectation: none -- the output is evidence, and a mistake found here becomes a case in U14.
- **Verification:** No sampled red or hold is the engine's or the text's mistake. No live request was made.

### U17. Evidence and both seals

- **Goal:** Seal both specifications with the engine that reproduces them.
- **Requirements:** CR25, CR29; KTD1, KTD19.
- **Dependencies:** U16.
- **Files:** both kits' `KIT.sha256`, `docs/specs/conformance-collection-1.4-seal.md` (new), `docs/specs/steering-collection-1.1-seal.md` (new), `docs/specs/README.md`, `internal/standing/standing.go`, `docs/specs/conformance-collection-1.4/suite/manifest.json`, `AGENTS.md`, `CONCEPTS.md`.
- **Approach:**
  1. Clear every pending list, bring the branch up to date, and make the final `internal/standing` and suite-manifest changes, which are tested paths.
  2. Run Linux checks, then the throwaway seal commit.
  3. Run the evidence suite, the corpus and the parity replay on macOS at the last commit that changes a tested path.
  4. Seal, and record digests, counts, the private half's digest and any rerun in the seal notes.
  5. Correct the README, which still calls 1.3 and steering 1.0 drafts.
- **Test scenarios:**
  - One changed byte in either new kit fails its digest check.
  - A promotion made under 1.3 carries forward, and one with another manifest digest does not.
- **Verification:** Required checks are green on the exact head, the evidence is attached, and the owner merges.

### PR2: Re-grades and close-out

Waits on: PR1, merged before this group can start, because CR28's grades use the sealed specifications.

This group is separate because the re-grades can only run once PR1 has merged.

### U18. Re-grades and close-out

- **Goal:** Show what the new rules find on the CLIs already graded.
- **Requirements:** CR28, CR30; KTD3, KTD15.
- **Dependencies:** U17.
- **Files:** `docs/specs/conformance-collection-1.4-findings.md` (new, if anything is found), `docs/plans/2026-12-24-conformance-1.4-close-out.md` (new), `docs/solutions/` when a lesson qualifies.
- **Approach:**
  1. Score the private cases against the merged build.
  2. Re-grade each CLI offline and explain the results by hand.
  3. State the planned live calls and cost, and wait for the owner's approval.
  4. Re-grade live, then replay.
  5. Write the close-out note that Success Criteria describes.
- **Test scenarios:** Test expectation: none -- this unit runs grades and writes documents.
- **Verification:** Every red and every not-measured result is explained, and each success criterion is met or its miss is stated.

---

## Verification Contract

| Check | Command | When |
|---|---|---|
| Build, lints and tests | `./gate.sh` | every unit that changes code, from U5 on once the drafts are active |
| Kits, schemas, cases and scripts | `./check.sh` | U3, then in full from U15; between them, the parts that do not need rebuilt cases |
| Citations and rule ledger | `go test ./internal/docrefs/` | every change to a document |
| Public-text scan | `SCAN_COMMITS=<base>..<head> ./scan.sh` | before each push |
| Private deny-list scan | `scripts/private-text-scan.py` with the list kept outside the repository | before each push (CR30) |
| macOS evidence | the published confinement suite, the corpus and the scripted darwin tests | U17, at the last tested-path commit |
| Parity replay | `TestParityReplay`, run on its own | U2 and U17 |
| Rule breaks | break each new rule and name the test and case that fail | U7 to U15 |

- Linux CI must be green on the exact head. A local run does not replace it.
- The worktree is not edited while the gate runs.
- Each engine unit is reviewed by an agent that did not write it.
- Only U18 may call a live API, after the owner approves its count and cost. No unit runs a paid steering trial.

---

## Definition of Done

- Every CR is met, and every CAE has a passing case.
- Both specifications are sealed, and their digests verify on `main`.
- Every public and private case is reproduced, and no pending or unmapped list has an entry.
- The CLIs already graded have been re-graded offline and live, and the close-out note is merged.
- Any mistake found after the seal is in a findings note, and no sealed folder was edited.
- No tracked file names a real subject.
- Abandoned code, throwaway commits, dispatch worktrees and merged branches are gone.
