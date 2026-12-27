---
title: Conformance Collection 1.5 - Plan
type: feat
date: 2026-12-25
topic: conformance-collection-1-5
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Conformance Collection 1.5 - Plan

Ids in this plan carry a `V` prefix (VR, VKD, VF, VAE), so the repository's citation check does not read them as the requirements' R, F and AE numbers. Tools 1 to 3 are those of `docs/plans/2026-12-25-first-live-baseline-close-out.md`.

## Goal Capsule

- **Objective.** Someone who changes a command-line tool and grades it again can act on the result. A red means the tool broke, and safe behaviour that could not be graded before can now be graded.
- **Means.** Conformance collection specification 1.5, a steering collection specification 1.2 that pairs with it, and the engine build of both. Judge specification 1.0 does not change.
- **Product authority.** The owner ratifies both specifications, and separately approves each live run and the paid steering run. This plan approves none of them.
- **Order of authority.** The Product Contract decides behaviour, and the Planning Contract decides how it is built. Once a specification is reviewed, its text decides over both, and a difference between them goes to the owner.
- **Execution profile.** Three pull requests. PR1 holds the engine, both specifications and both seals. PR2 holds the macOS promotion and exists only if FR-5 is sealed. PR3 holds the results of the grades. Merging, sealing and spending are attended.
- **Stop conditions.** Work stops and returns to the owner in these cases:
  - the tool behind FR-5 is still killed under the new permission (U1);
  - the specification text can honestly be read two ways;
  - tool 2's delete cannot meet VR11 (U1);
  - a real tool shows that a reviewed rule is wrong. A wrong case, or wording that does not change a rule, is repaired without stopping.
- **Who finishes.** The main agent writes the plan, the specifications and the reviews of findings. Dispatched agents write the code. The owner approves the seals, the live runs and the paid run.
- **Open blockers.** None.

---

## Product Contract

### Summary

Collection 1.5 fixes the seven findings recorded against 1.4. It is sealed together with steering 1.2, which adds prices for two newer models. Each fix is tried on the real tool that exposed it before the seal, except the masking itself, which VR25 tries on a copy and on a synthetic API. After the seal, the work ends with a live grade of all three tools and one small paid steering run.

### Problem Frame

Real grades under 1.4 found seven places where the rules give a wrong result or none (`docs/specs/conformance-collection-1.4-findings.md`). The counts below come from the stored grades of tools 1 to 3 and of the trial tools.

| Finding | What goes wrong | Found in |
|---|---|---|
| FR-1 | A masked value breaks a recorded response, so a replay fails a tool that is right | Tool 1: 4 false reds with an unmodified rebuild, and 10 checks not measured in replay |
| FR-2 | A text hint after a tool's JSON makes its rows unreadable | 12 results of tool 2, 13 of tool 3, and 5 MCP tools of tool 1 that avoid it with an argument |
| FR-3 | A delete that only previews and exits 0 earns nothing | Tool 2: 1 command |
| FR-4 | A command that reads standard input cannot be probed | Tool 1: 1 command, 3 checks |
| FR-5 | The confinement kills a tool that asks about its file system | A trial tool: 37 of 50 checks |
| FR-6 | A reason to be empty covers every run of a command | Tool 1: 2 commands, 7 checks without credit |
| FR-7 | One row location cannot fit an API answer and a store answer | Tool 1: 1 command, whose 8 checks can hold on empty output |

FR-1 is the only one that turns a correct tool red. FR-6 and FR-7 can hide a tool that has started returning nothing. FR-2 is wider than its note says: the note names two MCP tools, in two of the graded tools.

The FR-2 counts for tools 2 and 3 are counts of results, taken as one for each MCP tool. The records do not name the tool.

### Key Decisions

- VKD1. **All seven findings are fixed in one version.** Governs VR1 to VR19. (session-settled: user-directed — chosen over fixing only FR-1, FR-2, FR-6 and FR-7: the owner took the wider version, new macOS evidence included.)
- VKD2. **FR-1 is fixed in the recording and guarded in replay.** Governs VR1 to VR5. (session-settled: user-approved — chosen over better masks alone and the guard alone: masks cannot repair old recordings, and the guard alone leaves the checks unmeasured.) The guard covers only responses whose JSON a mask broke, as the owner chose on 2026-12-25 over any response that holds a mask: a wider guard would keep the affected checks from ever going red in replay, new masks included.
- VKD3. **A declared and proven preview passes.** Governs VR10 to VR12. (session-settled: user-approved — chosen over a hold without credit and a red: the data is protected, and the report says it was a preview.)
- VKD4. **Steering 1.2 adds the newer models' prices, and one paid run shows that they work.** Governs VR23, VR24 and VR31. (session-settled: user-directed — chosen over prices without a run and pairing only.)
- VKD5. **The work ends with live grades of all three tools.** Governs VR28 to VR30. (session-settled: user-directed — chosen over a live grade of tool 1 only and free grades only.)
- VKD6. **The author says which text item holds the data.** Governs VR6. Guessing would miscount a tool that returns one row in each item.
- VKD7. **"Store run" means the run the engine makes against the store on purpose, for the store check of source label.** Governs VR7 to VR9. The engine cannot say in advance where any other run will read, and both empty runs behind FR-6 in the latest live grade were this one.
- VKD8. **Only tool 1 gets a baseline.** Governs VR28 and VR29. Tool 3 has known defects, and tool 2 has commands whose values the file does not hold.
- VKD9. **A red stands in replay only for the program that was recorded.** Governs VR4. (session-settled: user-directed — chosen over keeping the red with a warning: a fixed tool that cannot read a broken response must not look broken.)
- VKD10. **A masked value that the tool sends back replays.** Governs VR33. (session-settled: user-directed — chosen over stating it as a limit: later pages would stay not measured even with the new masks.) The owner accepted the exception for short values on 2026-12-25, because a short number matches ordinary data by chance.
- VKD11. **A learned cookie value under 8 bytes is masked only in its own header.** Governs VR2. (session-settled: user-directed — chosen over masking at any length: it is what the engine does, and short values match ordinary data by chance.)
- VKD12. **FR-5 does not hold up the seal.** Governs VR16 to VR19. (session-settled: user-directed — chosen over waiting: if its evidence is not ready by 2027-01-15, version 1.5 is sealed with the other six fixes and FR-5 moves to a later version.) VR35 says what moves with it.

### Requirements

**Masked recordings (FR-1)**

- VR1. A JSON response body that parses before masking parses after it. This also holds for each line of a line-delimited body.
  - A string stays a string and a number stays a number. When a match lies inside a number, the whole number is replaced.
  - A masked integer is an integer that a client with 64-bit signed integers can read. Within one recording, equal numbers get equal masks and different numbers get different masks. A mask is never computed from the value it hides.
  - A masked value that is neither a string nor a number becomes a string.
  - When a match cannot be replaced in place and leave the body parsing, the engine masks more of the body, never less.
- VR2. The new masks protect as much as the old ones.
  - Every value that 1.4 masks is still masked, in every place, form and normalized text. A cookie value under 8 bytes that no declaration names is masked in its own header and is not looked for elsewhere on that account, as the engine does today.
  - No part of a masked value is kept.
  - The scan before a recording is kept, and the key-leak check, still look for every form. A scan passes over only the text the engine itself put there, never text that merely looks like a mask, so the recording must let a reader tell the two apart.
- VR3. In a replay, a check that would be red is not measured, with its own cause, when it depends on a response body that a mask broke.
  - **A mask broke the body** when its content type is `application/json` or ends in `+json`, it holds a mask, it does not parse, and it parses once each mask, in any form the engine writes, is replaced by a digit other than 0. Parameters and letter case in the content type are ignored. A body that was invalid before masking keeps its red.
  - **A check depends on a response** served to a run it judges, to the sync or an earlier step whose home it reads, or to a step it compares, and on any response its computation reads. For an MCP tool call it also depends on the responses served to the server's start, but not on those served to earlier calls of that start.
  - The guard is tried before the divergence control (QL42 step 26), and its cause is the one shown.
  - It applies to every recording. In one made under 1.5 it should find nothing, because of VR1.
- VR4. Reds that the guard leaves alone, and how they are marked:
  - A check whose id was also red live stays red when the replayed programs are the recorded ones. For any other program VR3 applies, and the report says that the check was red live.
  - The key-leak check. A leak found in replay is red, whatever masks the responses hold. The divergence control still applies to it, as in 1.4.
  - Any red on a response that a mask did not break.

  Every red left standing, except a key-leak red, is marked when the check depends on a response body that holds a mask, in any form the engine writes. The mark is on the scorecard and in the report, and its next action says that the mask may be the cause and that a live grade settles it, or, when the live outcome was red too, that the live grade was also red. A key-leak red is never marked.
- VR5. The guard never makes a check hold and never changes a live or offline grade. The scorecard lists the checks it changed.
- VR33. When a tool sends a masked value back in a later request, such as a page number, replay matches the recorded request, whether the body gave the value as a number, inside a longer number or inside text. Only the same value matches. A different one, a changed number included, is not recorded, as today. A value under 8 bytes that is masked only in its own place is the exception: sent back, it is not recorded, so the check is not measured and never red. This changes neither how a credential's state is read nor what the key-leak check looks for.

**Where rows are (FR-2, FR-6, FR-7)**

- VR6. A tool's row location may name one text item of the result by its position among the text items, the first being 0. Rows are then counted in that item alone. A missing item is unreadable, so the check is not measured. The position applies only to text, not to `structuredContent`.
- VR7. A command may describe its store answer separately from its API answer. Each description has its own row location and its own reason to be empty, and so does the offline location. Any of them may say that its answer is a single JSON record. An object with at least one member then counts as one row, `null` and `{}` count as zero, and anything else is unreadable. An error object, or a wrapper around an empty list, therefore counts as a row, so the author points at the record itself. Without that statement an object stays unreadable, as today.
- VR8. In a file of the new version:
  - the offline location and its reason govern offline runs only;
  - the store description governs the store run;
  - the API description governs every other live or replay run of the command, even if that run falls back to the store;
  - a command with no store description has its store run governed by the API description, reason included.

  A file of an earlier version keeps its meaning: its one reason governs every run of the command. The new version still accepts that one reason, and it stands for each description that gives none of its own.
- VR9. The row rule takes credit from a check only when a description that governs one of its runs gives a reason to be empty. This is fixed from the file before the run.

**Deletes that preview (FR-3)**

- VR10. A `destructive` command may declare the text its preview prints, in place of a refusal text. It declares one or the other, not both.
- VR11. The check holds and credits only when all of these are true:
  - the unconfirmed call exits with a success code, prints the declared text and changes no data, as the refusal check decides that (QP20, QP21);
  - the made-up-flag control allows it, as for a refusal;
  - the confirmed call is seen to change the data, by the refusal check's second or third sign. A call that was only killed does not count;
  - the confirmed call does not print the declared text, as for a refusal.

  When one of these fails, the check is not measured, except where the refusal check would be red: an unconfirmed call that changes data, crashes or runs past its budget.
- VR12. The scorecard counts previews separately from refusals. An unconfirmed call that changes data is red, as it is today.

**Standard input (FR-4)**

- VR13. The file may give a command a fixed text for its standard input in offline grades. It reaches the same runs that the command's offline arguments reach, and no live, replay, refusal-check or help run. The exact bytes are passed, with nothing added, followed by end of file. The text has a size limit, needs no new permission in the confinement, and a program that never reads it is judged as usual.
- VR14. The text is made up, never a real secret. That is the author's claim, and the engine still masks it wherever it writes: the whole text, and each of its lines without its line end and outer spaces, from 8 bytes up. The scorecard says when a part is too short to mask. Check ids hold only its digest. A stated limit: a value that is only part of a line, such as one member of a JSON object, is not masked when the command prints it alone. The user guide says so.
- VR15. A command with no such text reads the null device, as it does today.

**The confinement (FR-5)**

- VR16. The graded tool, when confined, can resolve a path inside its home and is answered, not killed. The author's computations keep the 1.4 profile. The tool behind FR-5 does this: the system asks about the file system of each directory above the home, and 1.4 refuses the first of them, `/private` on the owner's machine.
- VR17. The permission covers only that question, for the home, everything inside it, and the directories above it other than the root.
  - File contents, file names, the network, other processes and writes outside the home are refused as before.
  - A question about an unrelated volume, and a list of all mounted volumes, are still refused. Every answer in the profile's census stays as in 1.4, and a program can read no more of the root directory than it could.
  - If the tool turns out to need more, the owner decides. The profile is not widened further without that.
- VR18. Promotions recorded under the old confinement do not carry forward. A release is flagged until it is promoted again, which changes no verdict.
- VR19. This work includes one promotion, for the macOS release of the owner's machine.
- VR35. If FR-5 moves to a later version (VKD12), VR16 to VR19, VAE11, VAE17 and the confinement evidence in VR26 move with it. The profile then stays that of 1.4, and 1.5 states that every promotion 1.4 accepts carries forward, those made under earlier versions included. Any launcher evidence that standard input (VR13) needs is still gathered before the seal.

**Existing files and baselines**

- VR20. The new declarations need a new subject-file version. An old-version file that uses one is rejected. Collection 1.5 still reads every version of subject file, baseline, recording set and recorded behaviour that 1.4 reads, including those that 1.4 introduced. A written format whose shape changes takes a new version.
- VR21. A check keeps its id when its declarations are unchanged, and gets a new one when a declaration changes what it runs or how it is judged. That covers the standard-input text, the preview text, the text item, each location, the single-record statement and whether a reason is given. The wording of a reason never enters an id. Standard-input text given to one step of a runbook also changes the ids of the later steps, as offline arguments do today. A file moved to the new version with nothing else changed keeps every id. In an offline or live grade an unchanged file keeps its outcomes too, except where VR16 lets a run finish that 1.4 killed. In a replay VR3 also applies. The file therefore compares with its 1.4 baseline.
- VR22. Every list, count and new cause is in the `--json` report as well as on the scorecard, and each cause has a next action. The next action for a confined kill says how to find the refused operation in the system log.
- VR34. The user guides show each new declaration with an example. `pql create` writes the new version and leaves the optional declarations out.

**Steering 1.2**

- VR23. Steering 1.2 pairs with collection 1.5. It accepts existing `steering` objects unchanged, and stored trials still count.
- VR24. Its price table adds Claude Opus 5.6 (`claude-opus-5-6`) and Claude Sonnet 5.6 (`claude-sonnet-5-6`). Every value of every row, limits included, is checked against the provider's published figures on the day of the seal, and the check is dated and recorded.

**Delivery**

- VR25. Before the seal, each rule is tried on the real tool that showed its finding, offline or in replay. Every red and every not-measured result is explained by hand. VR1, VR2 and VR33 are tried in two parts instead, because only a live grade masks a response:
  - a private copy of tool 1's recording has its broken masks rewritten in the new form, and is replayed with the real tool. A break is named beforehand on one of its two masked endpoints: the unmodified build must hold the named check, and the broken build must be red and marked. The copy is labelled as edited, never anchors a baseline, and is deleted afterwards;
  - a live grade against the synthetic API exercises the masking, the scans and the paging, and its recording is replayed. That API sets a cookie of at least 8 digits and returns them as a bare number, inside a longer number and inside a string, and pages on both numbers. It also returns a cookie value that holds its own quotes.

  Tool 1's live grade (VR28) is the first real evidence for the masking itself. The close-out note says so.
- VR26. Before the seal, the engine reproduces every public and private case. Each new outcome has a case, and so does each "no", "never" and "only" that binds the engine, and each way a check can depend on a response (VR3). Breaking a rule makes a named case fail. A published case replays recorded behaviour and applies no profile, so macOS evidence shows the confinement change instead: the same program is answered under the new profile and killed under that of 1.4.
- VR27. After the seal, the three tools' files use the new declarations where they apply, and are graded offline and in replay before any live run.
- VR28. Tool 1 has one live run, and it is an anchor against the present baseline. The list of entries that are gone because their id changed, each with its successor or a reason, is prepared and tried during VR27, recorded with the approval, and given to the approved run. The anchor compares every unchanged entry with the present baseline, and is refused for a red, a gap, an entry missing from the list or a regression that was not accepted. Every other difference is explained in the close-out note. A refused anchor leaves the present baseline in place, and another run needs its own approval (VR30).
- VR29. Tools 2 and 3 are each graded live once, without a baseline. Tool 3's file is first corrected for the command whose two false reds needed a live run.
- VR30. Each live run needs the owner's approval of its planned calls and cost. A second attempt needs its own approval.
- VR31. One small steering grade runs on a 5.6 model, after the owner approves its trial count and cost. It passes when the model served is the one asked for, trials are scored, and the reported cost equals the tokens used times the new price row, to the precision reported. Calls to any other model are priced at that model's own row. It says nothing about the other new row, which rests on VR24.
- VR32. No tracked file, commit or pull request names a real subject or holds its data.

### Key Flows

- VF1. Trying a changed build against an old recording
  - **Trigger:** An author rebuilds a tool and replays an earlier live grade.
  - **Steps:** The checks run against the recording. A red with no mask behind it stands. A red that depends on a response a mask broke is reported as not measured, with the reason. If the check was red live, the report says so. A red that depends on a masked response that still parses stands, and is marked. The author grades live where a mask leaves doubt.
  - **Covered by:** VR3 to VR5, VR22
- VF2. Moving a file to the new version
  - **Trigger:** An author wants one of the new declarations.
  - **Steps:** The author changes the file's version and adds the declaration. The checks it governs get new ids, with the one addition for runbooks in VR21. When the baseline holds those checks, the author names the replaced ones as retired and anchors again.
  - **Covered by:** VR6 to VR10, VR13, VR20, VR21

### Acceptance Examples

- VAE1. **Covers VR1, VR2.** Given an API that sets a cookie of at least 8 digits and returns the same digits as a bare integer, when a live grade records it, then the recorded body parses, a client that reads the member as an integer succeeds, and the cookie's digits appear nowhere in the recording. The same holds for a supplied key made only of digits. When the body holds two different masked numbers, one of them twice, then the recording shows two different masks, one of them twice. When a cookie value holds its own quotes, or a supplied value is `true`, then the recorded body still parses.
- VAE2. **Covers VR3.** Given an old recording with a body that a mask broke, when an unmodified rebuild is replayed, then each check that held live and would now be red because of that body is not measured. When the recorded program is replayed with an edited file, whose new check has no live outcome, then that check is not measured either, with the same cause.
- VAE3. **Covers VR3.** Given a build that drops a row of a response, and a check that depends on no response holding a mask, when it is replayed, then the check is red.
- VAE4. **Covers VR4.** Given a check that was red live on a response that a mask broke, when the recorded program fails it again in replay, then it is red and marked. When a rebuilt program fails it, then it is not measured, and the report says that it was red live.
- VAE5. **Covers VR6.** Given a tool that returns its JSON and then a sentence, when the location names the first item, then its rows are counted. Given a tool that returns one JSON row in each item and no named item, then it is read as it is today.
- VAE6. **Covers VR7 to VR9.** Given a command whose store answer alone may be empty:
  - when its API run returns nothing, then its exit-code check and its remote source-label check are not measured, as for any empty answer without a reason today;
  - when only its store run returns nothing, then those two checks credit, and the store source-label check holds without credit.

  Given a command whose offline answer alone may be empty, then its live checks still credit. Given a command with an API location, no store description and no reason, when its store run returns nothing, then its store source-label check is not measured.
- VAE7. **Covers VR7.** Given a command that prints an array from its API and one object, holding no array, from its store, when each has its own location and the store's is declared a single record, then the array's items are counted for the API run and one row for the store run. When the store prints `{}`, then its run has no rows.
- VAE8. **Covers VR11.** Given a delete that previews and exits 0, when its confirmed call removes the record, then the check holds and is listed as a preview. When the confirmed call changes nothing, is only killed or prints the preview text, when the unconfirmed call does not print the text, or when the made-up-flag control fails, then the check is not measured.
- VAE9. **Covers VR12.** Given a delete that prints its preview text and also removes the record, then the check is red.
- VAE10. **Covers VR13 to VR15.** Given a command that stores a value read from standard input, when the file supplies a made-up value, then its three bad-input checks are measured. Without one, they are not measured, as today. Given a command that prints what it reads, when the text ends in a line end that the command drops, then the value appears in no record, report or scorecard, and no live, replay, refusal-check or help run receives it.
- VAE11. **Covers VR16, VR17.** Given a confined program that resolves a path inside its home, then it is answered, and the same program is killed under the 1.4 profile. When it lists a directory above its home other than the root, resolves a path to a directory beside its home, asks a plain question about an unrelated volume or reads the list of mounted volumes, then it is refused. A plain question that 1.4 already answers stays answered.
- VAE12. **Covers VR21.** Given an unchanged file and its 1.4 baseline, when it is graded under 1.5, then every baseline entry is compared and none is missing. The same holds when that file, one reason included, is moved to the new version with nothing else changed.
- VAE13. **Covers VR4.** Given a recording whose response bodies hold masks and a live grade with no leak, when a changed build prints its key in replay, then the key-leak check is red.
- VAE14. **Covers VR3, VR4.** Given a response body that holds a mask and still parses, once with a masked string and once with a masked number, when a changed build drops one of its rows in replay, then the check is red and marked. When the only mask is in a response header, then the red is not marked. When the body was invalid before masking, then a changed build's red stands.
- VAE15. **Covers VR3.** Given a runbook whose first step syncs and whose second lists the store, when the sync skips a page that a mask broke and the list is short, then the red list check is not measured. The same holds for a generated check that lists the store after a sync.
- VAE16. **Covers VR33.** Given an API that pages twice, each time on a different number that is masked, when the tool asks for each page in replay, then each recorded page is served for its own number and the checks are measured. When a changed build asks for a page with another number, then the request is not recorded.
- VAE17. **Covers VR18.** Given a promotion recorded under the old profile, when a release is graded under 1.5, then it is flagged and every verdict is unchanged.
- VAE18. **Covers VR23, VR24.** Given a trial store written by steering 1.1, when it is read under 1.2, then its trials count. The planned cost for each new model matches a sum done by hand.

### Success Criteria

- An unmodified rebuild of tool 1, replayed against the present recording, has no red that the live grade did not have.
- The deliberately broken build from the first live baseline is still caught in replay. A second break, on an endpoint whose responses hold a mask, is caught before the seal on the edited copy and again on tool 1's new recording.
- In a replay of tool 1's new recording, the 10 checks lost to masking are measured. An exception counts only when its cause is not a mask.
- Every MCP tool with a trailing hint has a row location, or a recorded reason why not.
- Tool 2's one previewing delete is listed as a preview. Tool 1's three standard-input checks are measured. The 7 checks of FR-6 credit again, except those of the store run. The FR-7 command's checks count rows in every run.
- The trial tool behind FR-5 has no confined kill left, or the system log names a different operation for each one. This does not apply if FR-5 moves to a later version (VKD12).
- Tool 1 has an accepted 1.5 baseline before about 2027-02-01, when the first value in its present file expires.
- The close-out note gives, for each finding, the real result before and after.

### Scope Boundaries

**Deferred for later**

- Findings FL-3, FL-4 and FL-5 of `docs/specs/conformance-collection-1.2-findings.md`.
- The refusal at start-up in issue #54. It appears to need no specification change, so it can be fixed on its own.
- A preview check for a delete that acts only on a remote API. VR11 needs a change the engine can see.
- Telling API runs from store runs beyond VR8.
- CLI-to-MCP parity, which needs a new judge rulebook.

**Not part of this work**

- Fixing defects in tools 1 to 3.
- Finding the ids that 49 commands of tool 2 need. That is a gap in its file, not in the rules.
- Baselines for tools 2 and 3.
- Judging whether a row's values are right, or whether there are fewer rows than before.

### Dependencies / Assumptions

- The macOS evidence, the recordings and the promotion need the owner's machine.
- The guard (VR3) has a cost on old recordings: a real break on a response that a mask broke shows as not measured in replay, and only a live grade can show it as red. In tool 1's present recording that is 16 of 80 responses, on two endpoints. Every masked body in it is broken. The endpoint behind the broken-build check holds no mask.
- The narrow guard leaves a small chance of a false red, when a tool cannot use a masked value in a body that still parses. That includes a value whose type the mask changed to text. The mark in VR4 shows it.
- The cause of FR-5 comes from the system log, a crash report and a small probe on macOS 27.2, not from the stored grades. A plain file-system question about those directories is already answered under 1.4. Resolving a path is not, and allowing the root directory as well does not change that. In the probe, allowing the home, its contents and the directories above it was enough, and the root, an unrelated volume and the mount list stayed refused. The probe used only these rules, not the whole profile, and not the real tool.
- Line-delimited JSON, and JSON sent under another content type, are not guarded in old recordings. A red there is still marked.
- An MCP server that keeps data from one call to the next can carry a broken response into a later call. That later red stands, unmarked. Excusing it would excuse every later call of the same start.
- A hint's wording was not read for tools 2 and 3. Some may appear only when the local store is empty.
- Live grades depend on each API's state and quota on the day.

### Sources / Research

- `docs/specs/conformance-collection-1.4-findings.md`: the seven findings and the clauses each cites.
- `docs/plans/2026-12-25-first-live-baseline-close-out.md`: the present baseline, the broken build and its limits.
- `docs/specs/conformance-collection-1.4/live-and-replay.md`: QL23 (masks), QL42 step 26 and QL57 (the divergence control), QL43 (the store run of the source-label check).
- `docs/specs/conformance-collection-1.4/collection-rules.md`: QS1, QS7, QS13, QP20 to QP23.
- `docs/specs/conformance-collection-1.4/confinement.md`: the `fs-info` rule and QH13. `docs/specs/conformance-collection-1.4/release-gate.md`: QR2 and QR18, by which a changed profile ends a promotion.
- `named/list.jsonl`: one promotion is active, for macOS 27.2.
- `docs/specs/steering-collection-1.1/steering-rules.md` (pairing, LS0) and `docs/specs/steering-collection-1.1/plan-and-cost.md` (LS41, the price table).
- `docs/plans/2026-12-23-1300-feat-conformance-collection-1-4-plan.md`: how 1.4 was built, tried and sealed.

---

## Planning Contract

**Product Contract preservation:** changed where the code or a planning decision required it. VR16 names the graded tool instead of any confined program. VR21 and VF2 state the effect on later runbook steps. VR26 and VR35 name macOS evidence for the confinement change, because a published case applies no profile. VR28 adds a red and a gap to what refuses an anchor. VR33 gains an exception for short values, which the owner confirmed. Every other requirement, decision and example keeps its meaning. The questions deferred to planning are answered below.

### Key Technical Decisions

**Delivery**

- KTD1. **The drafts, the engine and both seals share one branch and one pull request.** One `pql` binary writes one record version, and nothing on `main` may rely on an unsealed specification. Versions 1.1 to 1.4 were delivered this way.
- KTD2. **Each new kit is a full copy of the last one, edited from a closed change list.** The list is `docs/plans/2026-12-26-conformance-1.5-change-list.md`. It has one row for each changed clause, and it also holds the FR-5 text until that text joins the drafts. The copy keeps file modes.
- KTD3. **Three facts are settled by trial before any specification text is written.** They are whether the real tool behind FR-5 runs under the new permission, whether a pipe works as standard input under the production profile, and whether tool 2's delete can meet VR11. Each can change what is built.
- KTD4. **FR-5 is built last, as one commit on a branch stacked on the finished six fixes.** Those six take their full macOS evidence first. If FR-5 is late, its commit is left off and that evidence still counts. (session-settled: user-approved — chosen over taking the evidence once with FR-5 included: about 5 more hours of machine time make the 2027-01-15 fallback free.)
- KTD5. **FR-5 is ready when every macOS run the seal needs has passed on the commit that includes it, with Linux checks green.** Anything less on 2027-01-15 counts as late. That includes a real tool that is still killed for another operation while the owner has not decided what to do.
- KTD6. **The promotion is its own pull request, and the first work after the seal.** QR12 and QR14 accept only a run made on merged `main` under a sealed version. Nothing that touches a tested path merges until it does, and the owner's machine keeps its macOS version. Live grades do not wait for it, because the confinement does not apply to them.
- KTD7. **The private cases run before the seal and again after the merge.** A different model writes them from the reviewed text, and a separate agent runs them outside the repository. It reports counts and rule names only.
- KTD8. **New behaviour gets new requirement numbers, appended after the last existing one.** Existing entries keep their wording.

**Masked recordings**

- KTD9. **A masked number is an integer from 2,000,000,000 to 2,147,483,647.** This answers the first deferred question.
  - The range is the same whatever the hidden number's size, sign or fraction, so nothing is computed from it. Clients with 32-bit integers can read it too.
  - Masks are handed out in steps of 1,009, so a tool that adds or subtracts 1, or a common page size, does not land on another mask. A hit by other arithmetic stays possible, and the specification says so.
  - A mask may not occur in any raw text of the recording. On a clash the whole block moves. If no block fits, masking is unconfirmed and no recording is kept.
  - Numbers are keyed by their normalized value, so another spelling of a masked number gets the same mask.
- KTD10. **Each exchange line lists the spans the engine masked, in a new `recording_version` `2`.** The number alone could be taken for real data, and the list alone could collide with a real id, so both are needed. The list covers the target, headers, locations and both bodies. A span that stands for one whole supplied value also gives that value's ordinal. Refusal records have no list, because they are not replayed. The list counts toward the set's size bounds.
- KTD11. **The masking layer decides that a body is JSON by parsing it, not by its content type.** It runs after matches are resolved, on request and response bodies, in grades with and without a recording. This answers the second deferred question:

  | A match lies in | What is replaced |
  |---|---|
  | a number | the whole number, by a masked number |
  | a string's text | the matched text, widened over any escape it cuts |
  | a string's or name's quotes | the whole string, by a text mask in quotes |
  | `true`, `false` or `null` | the value, by a text mask in quotes |
  | several values | the smallest value that encloses them, by a text mask in quotes |
  | several lines | the top-level value of each line, with the line ends kept |

  The result is parsed again. If it does not parse, the replaced part grows to its parent, and at last to the whole body.
- KTD12. **A number that is searched for everywhere gets the same mask everywhere in the set.** That covers requests, bodies and text. In text only the run of digits is compared, so `item-12345678` is not read as a negative number. A value masked only in its own place is not replaced elsewhere. Implements VR33. (session-settled: user-approved — chosen over replacing every masked number everywhere: a declared `12` would turn dates and page numbers into masks.)
- KTD13. **In a live grade, the author's computations keep reading 1.4's text masks.** With a masked number the computation would succeed on the mask while the tool printed the real value, which is a false red in a live grade. Implements VR5. A stated limit: a check that this leaves unmeasured live is `replay_diverged` in a replay of the same build.
- KTD14. **The guard is one step between the QS5 override and the divergence control, and marks are added after both.** One selector gives the responses a check depends on, and both the guard and the mark use it. It is computed from what the check already carries, so the record stores no new dependency list. Only response bodies count. Recordings of version 1 have no span list, so masks in them are found by their pattern, in every form the engine writes. The guard applies to recordings of version 1 only. In version 2, KTD11 keeps every valid body valid, so a body that does not parse was invalid before masking and keeps its red. Version 1 did not record whether a body was valid before masking. A body that was invalid only because of the secret itself, such as an unquoted text key, therefore counts as broken there, a stated limit.

**Declarations**

- KTD15. **The new subject-file version is `1.4`, and its optional members enter a check id only when declared.** The resolved reason stays the boolean it is today. A file moved to the new version therefore keeps every id byte for byte.

  | Declaration | Form |
  |---|---|
  | row descriptions of a command | `rows.offline`, `rows.live`, `rows.store`, each with its own format, pointer and optional `may_be_empty` text |
  | single record | `single_record: true`, JSON only; `false` is rejected |
  | text item of a tool | `item`, an integer from 0, only with source `text` |
  | preview | `refusal.preview`, 8 to 1,024 characters, in place of `refusal.text` |
  | standard input | `stdin` on an offline setting, 1 to 4,096 bytes of UTF-8 |

  The top-level `may_be_empty` stays required and stands for each description that has none of its own.
- KTD16. **A store description that no run uses is accepted and listed as unused, with the reason.** This answers the third deferred question. Whether a store run exists also depends on the sync, the scope, the exclusions and the placeholders, so rejecting the file would let an unrelated edit break it.
- KTD17. **The rows listing shows each description's resolved reason and whether it was inherited.** A leftover top-level reason would otherwise keep FR-6 alive with every check green. The guide shows the full move of a reason.
- KTD18. **A preview uses the refusal check's table with two changed rows.** The unconfirmed call needs a success code and the declared text. The confirmed call needs the second or third sign, and a kill is not one. The row for a cut stream stays, because a declared success code can be other than 0. Preview has its own causes and next actions.
- KTD19. **Standard input goes through a pipe, with one writer that ends when the program does.** A program that never reads it is normal. The invocation key and the check id hold its digest, only when it is declared. Two settings that give text to one command reject the file. Opening `/dev/stdin` by name stays refused, a stated limit.

**Confinement**

- KTD20. **The permission is two fixed lines in the subject profile, and the computation profile does not change.** This answers the fourth deferred question. One line allows `fs-info` for the home and its contents. The other allows it for the home's ancestors except the root. The profile's digest does not depend on how many directories lie above the home. A probe with the 1.4 template on macOS 27.2 answered a resolved path in the home, and kept the root, a directory beside the home, an unrelated volume and the mount list refused.
- KTD21. **Without FR-5, promotions made under 1.1 to 1.4 carry forward at their manifest digests.** With it, none does, because the subject profile's digest changes. The drafts hold the first text, and the FR-5 commit replaces it.

**Formats**

- KTD22. **A format's version moves only where its shape changes.**

  | Format | Written | Read |
  |---|---|---|
  | subject file | `1.4` | `1.0` to `1.4` |
  | record | `1.5` | not read |
  | baseline | `1.5` | every version 1.4 reads, and `1.5` |
  | recording set `spec_version` | `1.5` | `1.2` to `1.5` |
  | `recording_version` | `2` | `1`, `2` |
  | `behaviour_version` | `1.2` where standard input is used | `1.0` to `1.2` |
  | `report_version` | `5` | not read |
  | `plan_version` | `3` | as in 1.4 |

- KTD23. **Steering 1.2 keeps collector revision 1 and the pool condition.** Neither holds a price or the steering version, so stored trials keep counting. A 5.6 model starts new pools.

**Grades after the seal**

- KTD24. **Tool 1's retired list is tried with a replay grade against the live baseline, not a replay anchor.** The grade works out its missing ids from ids alone. The retired list must equal them exactly, for the exact file that will be graded live. A replay anchor would be refused first for the checks a replay cannot measure, so it would prove nothing about the list. `--plan-only` does not accept a retired list.
- KTD25. **Tool 1's five MCP tools keep the argument that avoids the hint.** Dropping it changes the invocation, so the present recording could not test the new location, and a mistake would first show in the one approved anchor. Tools 2 and 3 name a text item instead. (session-settled: user-approved — chosen over moving all three tools to the new declaration: tool 1 has a baseline to protect.)
- KTD26. **The paid run uses Claude Sonnet 5.6 on a copy of the synthetic smoke subject, with 1 prompt and 16 trials.** This answers the fifth deferred question. Sixteen is the smallest count a plan accepts. The expected cost is about $0.07, the proposed cap about $6, and the stated worst case about $121. A setup run without a model call comes first and has its own approval. (session-settled: user-approved — chosen over a real tool or Opus 5.6: VR31 asks about the model, the scoring and the price, not about a real tool.)

### High-Level Technical Design

**Order of work and where it can stop**

```mermaid
flowchart TB
  T[U1 trials] --> G{All three facts allow the build?}
  G -->|no| O[Back to the owner]
  G -->|yes| D[U2 drafts, review, blind derivation]
  D --> E[U3 to U11 engine]
  D --> C[U12 and U13 forms, recordings, cases]
  E --> X[U14 every public and private case]
  C --> X
  X --> R[U15 trials on real tools]
  R --> B[U16 macOS evidence for six fixes]
  B --> F[U17 FR-5 commit and its evidence]
  F --> Q{Ready by 2027-01-15?}
  Q -->|yes| S1[U18 seal with FR-5]
  Q -->|no| S2[U18 seal without FR-5]
  S1 --> P[U19 promotion]
  S1 --> L[U20 and U21 grades]
  S2 --> L
  L --> Z[U22 close-out]
```

**How a masked number travels**

```mermaid
sequenceDiagram
  participant A as API
  participant L as pql, live
  participant S as Recording set
  participant T as Rebuilt tool
  participant R as pql, replay
  A->>L: body with number N, learned as a secret
  L->>L: at the end, mask N as M in bodies, targets and text
  L->>S: exchange lines with M and their span lists
  R->>T: recorded body with M
  T->>R: asks for page M
  R->>S: match on M
  S->>T: the page recorded for N
  Note over T,R: M plus or minus 1 is no mask, so it is not recorded
```

**How a check that would be red is settled in replay** (VR3 and VR4 own the rules)

```mermaid
flowchart TB
  A[Check would be red] --> K{Key-leak check?}
  K -->|yes| D[Divergence control]
  K -->|no| B{Depends on a body a mask broke?}
  B -->|no| D
  B -->|yes| P{Recorded programs, and red live?}
  P -->|yes| D
  P -->|no| N[Not measured, guard's cause; notes a live red]
  D --> E{Still red?}
  E -->|no| X[Not measured, as in 1.4]
  E -->|yes| M{Not key-leak, and depends on a body holding a mask?}
  M -->|yes| Y[Red and marked]
  M -->|no| Z[Red]
```

**Which description governs a run of a command** (VR8 owns the rules)

| Run | Description | Reason used |
|---|---|---|
| offline | `offline` | its own, else the top-level one |
| store run of the source-label check | `store`, else `live` | that description's own, else the top-level one |
| any other live or replay run | `live` | its own, else the top-level one |

### Sequencing

- The FR-5 text is reviewed with the drafts in U2, although it joins them in U17.
- Specification text is final before the private cases are written, and those are written before recording starts.
- Linux checks go green on a commit before any macOS run on it. Any later change to a tested path means a new run.
- The macOS runs go one at a time: launcher evidence, a parity replay of the new forms, the suite, then the full replay. Two 1.4 runs failed because a gate shared the machine.
- After any change to the six fixes, the FR-5 commit is regenerated, not merged by hand.
- Tool 1's anchor is planned early enough before 2027-02-01 to leave room for one more approval and run. An accept list cannot rescue it from a red or a gap.

### System-Wide Impact

- **People who grade tools.** An unchanged file keeps its ids and its offline and live outcomes. Replays of old recordings can show fewer reds.
- **Scripts that read `--json`.** `report_version` becomes `5`. The schema rejects unknown fields, so a strict reader must update.
- **Older `pql` builds.** They cannot read a 1.5 recording and call it unusable, never red.
- **Contributors.** With FR-5, macOS 27.2 is flagged from the seal until PR2 merges. No verdict changes.
- **Recorded data.** Masks hide as much as in 1.4. A recording now also shows where each mask stands, which was already visible for text masks.

### Risks & Dependencies

| Risk | Mitigation |
|---|---|
| A masking change lets part of a secret through | The scan before a recording is kept stays as it is. A property test draws random JSON and values, then checks that the body parses and the scan is clean |
| The real tool behind FR-5 is killed next for something else | U1 tries it on a scratch build before other FR-5 work |
| The FR-5 commit touches the 212 case files that hold the corpus list's digest | A script writes them, and the commit is regenerated from the finished six fixes |
| A test that reads the real named list fails between the seal and the promotion | The FR-5 commit rewrites it on made-up entries |
| New locations on tool 1's two masked endpoints cannot be proved in the old recording | U15 tries them on the edited copy, and U20 lists them before the live approval |
| The new masking meets a real API for the first time after the seal, so a wrong rule found there needs a new version | U15 runs it live against the synthetic API and on the edited copy of a real recording. The present baseline stays until an anchor is accepted |
| A rate limit or a real red refuses tool 1's one anchor | The present baseline stays, and the schedule leaves room for a second approval |
| macOS evidence is refused by the fault in issue #54 | Rerun the refused step alone and record it, as in 1.3 |
| The provider's published prices or limits change before the seal | VR24's check happens on the day of the seal |

---

## Implementation Units

| Unit | Title | Key files | Depends on |
|---|---|---|---|
| U1 | Trials that can stop the work | outside the repository; change list | none |
| U2 | Draft both specifications | `docs/specs/`, `docs/requirements.md` | U1 |
| U3 | Subject file 1.4 and format versions | `internal/subject`, `internal/store`, `internal/scripted` | U2 |
| U4 | Masks that keep JSON valid | `internal/livemask` | U2 |
| U5 | Recording version 2 and matching | `internal/livecapture`, `internal/recording` | U3, U4 |
| U6 | Replay guard and marks | `internal/decide`, `internal/grade` | U5 |
| U7 | Row descriptions and text items | `internal/plan/rows.go`, `internal/decide/rows.go` | U3 |
| U8 | Preview deletes | `internal/decide/refusal.go` | U3 |
| U9 | Standard input | `internal/confine` | U1, U3 |
| U10 | Reports and guides | `internal/record`, `internal/scorecard`, `docs/` | U6 to U9 |
| U11 | Steering 1.2 in the engine | `internal/plan/stated_steering.go` | U2, U3 |
| U12 | Synthetic subjects, private cases and recordings | `testdata/`, `internal/fakeapi`, kit `behaviour/` | U2, U3, U5, U9 |
| U13 | Public cases | kit `cases/`, `scripts/` | U2, U12 |
| U14 | Run every public and private case | `internal/corpusrunner` | U3 to U13 |
| U15 | Trials on the real tools | outside the repository; change list | U14 |
| U16 | macOS evidence for six fixes | `internal/standing`, suite manifest | U15 |
| U17 | FR-5: the confinement change | `internal/confine`, kit `confinement.md` | U1, U16 |
| U18 | Both seals | kits, seal notes | U16, and U17 if ready |
| U19 | Promotion of macOS 27.2 | `named/` | U18 with FR-5 |
| U20 | Re-grades and three live runs | outside the repository | U18 |
| U21 | Paid steering run | outside the repository | U18 |
| U22 | Close-out | `docs/plans/`, `docs/specs/` | U20, U21, and U19 if it exists |

A unit that adds or edits a test that starts a process also updates that file's pinned hash in `internal/importguard/pr16_safety_test.go`, as its last edit. This applies at least to U9, U10, U12 and U17.

### PR1: Collection 1.5 and steering 1.2

Waits on: nothing.

### U1. Trials that can stop the work

- **Goal:** Settle the three facts of KTD3 before anything is written down.
- **Requirements:** VR11, VR13, VR16, VR17, VR32; KTD3, KTD19, KTD20.
- **Dependencies:** none.
- **Files:** scratch builds and results outside the repository; `docs/plans/2026-12-26-conformance-1.5-change-list.md` (new) records counts and generic behaviour.
- **Approach:**
  1. On a scratch build with KTD20's two lines, grade the tool behind FR-5 offline. Read the system log for each confined kill that is left.
  2. Run a small program under the production launcher and profile with a pipe as standard input. Include a program that never reads and one that exits early.
  3. Run tool 2's delete once offline, confirmed, against a seed that holds the data. See whether a file goes or the read-back changes.
- **Execution note:** This is a probe, not product code. No model and no live API is called.
- **Test scenarios:** Test expectation: none -- the output is evidence for the drafts.
- **Verification:** Each fact has a written answer with its command and output kept outside the repository. A negative answer has gone to the owner before U2 starts.

### U2. Draft both specifications

- **Goal:** Write 1.5 and 1.2 so that an engine and cases can be built from the text alone.
- **Requirements:** every VR from VR1 to VR24, VR33 to VR35; KTD2, KTD8 to KTD23.
- **Dependencies:** U1.
- **Files:** `docs/specs/conformance-collection-1.5/` (new), `docs/specs/steering-collection-1.2/` (new), the change list, `docs/requirements.md`, `docs/specs/README.md`, `internal/docrefs/rule-ledger.json`, `internal/docrefs/steering-rule-ledger.json`, `internal/kitpath/kitpath.go`, `internal/kitpath/literals_test.go`, `scripts/kitpath.txt`, `scripts/steering-kitpath.txt`, `internal/corpusrunner/pending.txt`, `internal/standing/standing.go` and its tests, `internal/docrefs/u19_guards_test.go`, `check.sh`, `.gitignore`, `CONCEPTS.md`, `CODING_STANDARDS.md`.
- **Approach:**
  1. Write the closed change list. Give each outcome its reason, cause and next action.
  2. Copy both kits with their modes, then make only the listed changes to text, schemas and shared scripts.
  3. Trace one false red and one false green for each changed verdict rule.
  4. Write the FR-5 text in the change list, with both versions of the carry-forward clause (KTD21).
  5. State the limits: arithmetic that lands on a mask, a tool that rewrites a number's form, a supplied value built into a longer number, a value whose type the mask changed, a check that is unmeasured live because of KTD13, `/dev/stdin` by name, and a preview with no seed.
  6. Correct `CODING_STANDARDS.md`, which says that a masked number becomes a string. That stays true for reports and stops being true for recordings.
  7. After the review, make the drafts the active kits and list each case not yet rebuilt as pending. In the same change, set the active manifest digest to the new kit's, add 1.4's manifest to those that carry forward, and add the new kit's examples to the recording check's exemption. Otherwise the gate fails from here on.
- **Execution note:** The main agent writes the text. Review runs before any engine unit starts: standards, staff engineer, measurement, test and security reviewers, one reviewer on a different model, then a blind derivation.
- **Test scenarios:**
  - Every changed clause has a ledger entry, or a pending one that must clear by the end of PR1.
  - A valid 1.3 subject file, a 1.4 baseline and a 1.4 recording set each pass the new schemas unchanged.
  - Each new declaration has one schema example that passes and one that fails for a single reason.
  - A blind reader given only the text derives the same outcome for each row of KTD11's table, the guard diagram and the preview table.
- **Verification:** The review has no open Blocker or Major finding, and the citation, file-set and schema checks pass with the drafts active.

### U3. Subject file 1.4 and format versions

- **Goal:** Read and write the new formats while older files keep working.
- **Requirements:** VR6, VR7, VR8, VR10, VR13, VR20, VR21, VR34; KTD15, KTD22.
- **Dependencies:** U2.
- **Files:** `internal/subject/version14.go` (new), `internal/subject/subject.go`, `internal/subject/declarations.go`, `internal/subject/rules.go`, `internal/subject/live_rules.go`, `internal/subject/create.go`, `internal/plan/live.go`, `internal/grade/live_front.go`, `internal/grade/baselines.go`, `internal/grade/presentation.go`, `internal/record/probes.go`, `internal/store/store.go`, `internal/store/baselines.go`, `internal/store/baseline_schema.go`, `internal/store/baseline15_schema.go` (new), `internal/scripted/shape.go`, `internal/scripted/behaviour11.go`; tests beside each.
- **Approach:** Parse every new declaration here, once, for later units to use. Add `1.4` to each list that names file versions. `internal/record/probes.go` tells any file that is not `1.3` to move to `1.3`, so it needs the same change. The baseline's closed shapes gain the new parameters. The recording set's two versions belong to U5.
- **Patterns to follow:** `internal/subject/version13.go`, which gates the 1.3 members.
- **Test scenarios:**
  - A new declaration in a file of version `1.0` to `1.3` is rejected as an unknown member.
  - A file with both `refusal.text` and `refusal.preview`, or neither, is rejected.
  - `single_record: false`, a negative `item`, and `item` with source `structured` are each rejected.
  - Standard input of 0 bytes and of 4,097 bytes is rejected, and 4,096 bytes is accepted.
  - Two offline settings that give standard input to one command are rejected.
  - Covers VAE12. The ids of one file are the same as version `1.3` and as `1.4`, and one of them is pinned as a literal.
  - Two reasons with different wording give the same id, and adding or removing a reason changes it.
  - A 1.4 baseline compares with a 1.5 grade of the same file with nothing missing.
  - `pql create` writes version `1.4` without the optional declarations.
- **Verification:** Existing subject, baseline and behaviour tests pass, changed only where a version is asserted.

### U4. Masks that keep JSON valid

- **Goal:** Mask at least as much as today and leave every JSON body parsing.
- **Requirements:** VR1, VR2, VR5; KTD9, KTD11, KTD12, KTD13.
- **Dependencies:** U2.
- **Files:** `internal/livemask/jsonmask.go` (new), `internal/livemask/mask.go`, `internal/livemask/jsonparts.go`, `internal/livemask/request.go`, `internal/livemask/replay.go`, `internal/livemask/reference_test.go`, `cmd/pql/live_computation.go`; tests beside each.
- **Approach:**
  1. Add the JSON layer after match resolution in the existing transform, for texts flagged as bodies.
  2. Collect the numbers masked in JSON first, choose the block, then write every text. The renumbering loop may run more than once, so the choice must not depend on the pass.
  3. Give a declared numeric credential a masked number. Today it becomes a string.
  4. Use the same path for grades that keep no recording, so both kinds agree on when masking is unconfirmed.
  5. Keep 1.4's masks in the live computation feed.
- **Execution note:** Test-first, one failing test for each row of KTD11's table. The expected bytes are written out in the test, never produced by the code under test.
- **Test scenarios:**
  - Covers VAE1. A learned number of 8 digits becomes a masked number, and its digits appear nowhere in the output.
  - Covers VAE1. Two different numbers, one of them twice, give two masks, one of them twice.
  - Covers VAE1. A supplied key made only of digits and a supplied value `true` both leave a body that parses.
  - A match inside a longer number replaces the whole number, sign, fraction and exponent included.
  - `12345678` and `1.2345678e7` in one body get the same mask.
  - A match that starts inside `\u0012` leaves a valid string.
  - A cookie value that holds its own quotes, and a match that spans two members, leave a body that parses.
  - In a line-delimited body each line still parses and the number of lines is unchanged.
  - A declared credential `12` is masked in its place, and a `12` in a date elsewhere is not.
  - A real number inside the reserved range moves the block. A set where no block fits leaves masking unconfirmed.
  - No two masks differ by less than 1,009.
  - A live computation reads the same bytes as under 1.4 for a body with a masked number.
  - Random JSON with random values: a body that parsed still parses, the scan is clean, and equal and different numbers stay so.
- **Verification:** Every value the 1.4 tests expect masked is still masked, and the scan before a recording is kept is unchanged.

### U5. Recording version 2 and matching

- **Goal:** Store where masks stand, and serve a recorded page when the tool asks with a masked number.
- **Requirements:** VR2, VR20, VR33; KTD10, KTD12, KTD22.
- **Dependencies:** U3, U4.
- **Files:** `internal/livecapture/relay_store.go`, `internal/livecapture/relay_store_record.go`, `cmd/pql/live_recording.go`, `cmd/pql/replay_source.go`, `cmd/pql/live_source.go`, `internal/recording/replay_read.go`, `internal/recording/replay_schema_data.go`, `internal/recording/replay_match.go`, `internal/recording/replay_masks.go` (new), `internal/observe/live.go`; tests beside each.
- **Approach:**
  1. Write the span list from the spans the engine already holds in memory.
  2. Replace searched-for numbers in the request target, the request body, locations and kept link headers, not only in response bodies.
  3. In replay, map a supplied all-digit value to its masked number through the ordinal in the list.
  4. Classify each served response body once: no mask, holds a mask, or broken by a mask. Pass that and the content type to the evidence.
- **Test scenarios:**
  - Covers VAE16. Two pages on two masked numbers are each served for their own number, from a query, a path and a body.
  - Covers VAE16. A build that asks for a page number one higher or one lower is not recorded.
  - A number inside `item-12345678`, inside a longer number and in a string each match when sent back unchanged.
  - A short value masked only in its own place, sent back, is not recorded.
  - A credential's state is read as in 1.4 when the key is all digits.
  - A server that sends the literal text of a mask is not taken for one in a version 2 set.
  - Sets of versions `1.2`, `1.3` and `1.4` read and match as before.
  - A set of version `2` with a span outside its text, or with a missing list, is unusable.
  - A set whose lists push it past its size bound is refused when it is written, not when it is read.
- **Verification:** The digest of a set covers the lists, and every existing recording test passes.

### U6. Replay guard and marks

- **Goal:** Report a check as not measured when a mask broke what it depends on, and mark the reds that stay.
- **Requirements:** VR3, VR4, VR5, VR22; KTD14; VKD9.
- **Dependencies:** U5.
- **Files:** `internal/decide/replay_dependencies.go` (new), `internal/decide/decide.go`, `internal/grade/replay_front.go`, `internal/grade/grade.go`, `internal/grade/evidence.go`, `internal/grade/live_listed.go`, `internal/record/live_actions.go`; tests beside each.
- **Approach:** Build the selector from the ones that QL37 and QL45 already use. Share the test for "the recorded programs" with the divergence control. For an MCP call, drop the captures of earlier calls of the same start, but keep a call that the check names as a compared or read step.
- **Execution note:** Test-first, one failing test for each way a check can depend on a response.
- **Test scenarios:**
  - Covers VAE2. An unmodified rebuild on a broken body is not measured, and an edited file's new check is too.
  - Covers VAE3. A dropped row on a response without a mask is red and not marked.
  - Covers VAE4. The recorded program that was red live stays red and marked. A rebuilt one is not measured, and the report notes the live red.
  - Covers VAE13. A leak in replay is red whatever the masks, and never marked.
  - Covers VAE14. A dropped row in a body that still parses is red and marked, for a text mask and for a number mask. A mask only in a header adds no mark.
  - Covers VAE15. A list step after a sync that skipped a broken page is not measured.
  - A body that was invalid before masking keeps its red: always in a version 2 set, and in a version 1 set when it stays invalid once its masks are replaced by digits.
  - In a version 1 set, a body that was invalid only because of an unquoted text key is not measured, the stated limit.
  - The guard finds `Application/Problem+JSON; charset=utf-8` and ignores `text/plain`.
  - The guard applies to an MCP call after a broken response at the server's start, and not after one in an earlier call.
  - A CLI step after an MCP step in one runbook depends on that call.
  - A check that holds is never changed, and no live or offline grade reaches the guard.
  - A red that the divergence control replaces carries no mark.
- **Verification:** Removing any one source from the selector makes a named test fail.

### U7. Row descriptions and text items

- **Goal:** Count rows where the author says they are, separately for each kind of answer.
- **Requirements:** VR6, VR7, VR8, VR9, VR21; KTD15, KTD16, KTD17.
- **Dependencies:** U3.
- **Files:** `internal/plan/rows.go`, `internal/decide/rows.go`, `internal/grade/evidence.go`, `internal/record/rows.go`, `internal/record/listed.go`, `internal/record/live_listed.go`; tests beside each.
- **Approach:** Choose the description when the check is placed, so crediting stays fixed before the run. The listing holds one item for each description. The scorecard's side of the listing is U10's.
- **Test scenarios:**
  - Covers VAE5. A named first item is counted alone, a missing item is unreadable, and a tool without `item` reads as in 1.4.
  - Covers VAE6. An empty API run is not measured. An empty store run holds without credit, and the command's other checks credit.
  - Covers VAE6. An offline reason leaves live checks crediting. With no store description and no reason, an empty store run is not measured.
  - Covers VAE7. An array from the API and a single record from the store are each counted. `{}` and `null` have no rows, and an array at a single-record location is unreadable.
  - A top-level reason covers a description without its own, and the listing says it was inherited.
  - A store description on a command with no store run is listed as unused, with the reason, and no check changes.
  - A cut stream is still a cut stream for a named item and for a single record.
- **Verification:** Only checks whose declarations changed get new ids.

### U8. Preview deletes

- **Goal:** Credit a delete that previews, when the confirmed call proves that it would have deleted.
- **Requirements:** VR10, VR11, VR12, VR21, VR22; KTD18; VKD3.
- **Dependencies:** U3.
- **Files:** `internal/plan/refusal_plan.go`, `internal/decide/refusal.go`, `internal/record/refusal.go`, `internal/record/listed.go`, `internal/record/actions.go`; tests beside each.
- **Approach:** Change the two rows and leave the rest of the table alone. The invocation key holds no declared text, so existing recordings stay valid.
- **Test scenarios:**
  - Covers VAE8. A preview whose confirmed call removes the record holds, credits and is listed as a preview.
  - Covers VAE8. The check is not measured when the confirmed call changes nothing, is only killed or prints the preview text, when the unconfirmed call lacks the text, and when the made-up-flag control fails.
  - Covers VAE9. A preview that also removes the record is red.
  - A confirmed call that removes the record and is then killed holds, through the removal.
  - A preview that exits with a declared success code of 3 and has its standard error cut is not measured.
  - A preview with no seed is not measured, and its next action asks for a seed that holds the record.
  - Every existing refusal keeps its id and its outcome.
- **Verification:** Breaking each changed row makes its named test fail.

### U9. Standard input

- **Goal:** Measure commands that read standard input.
- **Requirements:** VR13, VR14, VR15, VR21; KTD19.
- **Dependencies:** U1, U3.
- **Files:** `internal/confine/process.go`, `internal/confine/process_darwin.go`, `internal/confine/resolver.go`, `internal/plan/plan.go`, `internal/record/record.go`, `internal/record/interim.go`, `internal/grade/grade.go`, `internal/grade/discovery_evidence.go`; tests beside each.
- **Approach:**
  1. Pass the read end of a pipe as descriptor 0. One writer sends the bytes, closes, and is joined after the program is reaped.
  2. Give the planted-secret check's read control the same text, since it stands for the same command.
  3. Treat a setting that holds only standard input as offline. The present test looks only at arguments and environment, so it would label those checks live.
  4. Mask the whole text and each trimmed line of 8 bytes or more, and list the parts that are too short.
- **Test scenarios:**
  - Covers VAE10. A command that stores what it reads has its three bad-input checks measured, and without the text they are not.
  - Covers VAE10. A command that prints what it reads without the line end shows the value in no record, report or scorecard.
  - Covers VAE10. No live, replay, refusal-check or help run gets the text.
  - The program receives exactly the declared bytes and then end of file.
  - A program that never reads, one that closes standard input at once, and one that exits before the write ends are each judged as usual, and no writer is left running.
  - A command without the text, and every computation, still reads the null device.
  - A check whose setting holds only standard input is reported as offline.
  - Text given to one runbook step changes the ids of that step and the later ones, and of no earlier one.
- **Verification:** The launcher and both profile digests are unchanged.

### U10. Reports and guides

- **Goal:** Put every new fact where people and agents will read it.
- **Requirements:** VR4, VR5, VR9, VR12, VR14, VR22, VR34; KTD16, KTD17.
- **Dependencies:** U6, U7, U8, U9.
- **Files:** `internal/scorecard/scorecard.go`, `internal/scorecard/listed.go`, `internal/record/actions.go`, `internal/grade/scorecard_detail.go`, `cmd/pql/report_schema_test.go`, `cmd/pql/json_report_test.go`, `docs/live-grading.md`, `docs/offline-checks.md`, `README.md`.
- **Approach:** Build each list once as data, then have both the scorecard and the report read it. The mark follows the path of the existing note for an unasserted 4xx, because a red has no reason and so gets no action from the table.
- **Test scenarios:**
  - Every list, count and cause on the scorecard has a matching report field, checked from one table.
  - The scorecard lists each check the guard changed, and says which were red live.
  - A mark's next action differs for a check that was also red live.
  - Previews and refusals are counted apart.
  - A confined kill's next action says how to find the refused operation in the system log.
  - Each guide example is a subject file that validates.
  - The declared standard input appears only as a length and a digest.
- **Verification:** Reports validate against the new schema, and an unknown field is still rejected.

### U11. Steering 1.2 in the engine

- **Goal:** Price the two newer models and pair with collection 1.5.
- **Requirements:** VR23, VR24; KTD23; VKD4.
- **Dependencies:** U2, U3.
- **Files:** `internal/plan/stated_steering.go`, `internal/plan/stated_steering_test.go`, `internal/subject/steering.go`, `internal/grade/steering_version_test.go`, `internal/grade/steering_refusal_test.go`, `internal/corpusrunner/steering_seed_cost_test.go`, `docs/steering.md`; the steering kit's `schema/price-row.schema.json` and `oracle.py`.
- **Approach:** Add the two rows. On 2026-12-25 the provider's pages gave them the same values as the 5.5 rows, but no value is taken as final before the day of the seal (VR24).
- **Test scenarios:**
  - Covers VAE18. A store written by steering 1.1 is read and its trials count.
  - Covers VAE18. The planned cost of each new model matches a sum worked out by hand in the test.
  - A 5.6 model starts new pools, and an unknown model is still refused as unpriced.
  - The condition digest of an unchanged subject is the same before and after.
  - Subject files of versions `1.2` to `1.4` are accepted with an unchanged `steering` object.
- **Verification:** Scripted steering tests pass, and no paid trial is run.

### U12. Synthetic subjects, private cases and recordings

- **Goal:** Give the cases recorded behaviour for every new run and defect.
- **Requirements:** VR25, VR26, VR32; KTD7.
- **Dependencies:** U2, U3, U5, U9.
- **Files:** `testdata/collection-subject/` (new forms), `testdata/live-subject/` (new forms), `testdata/fake-api/`, `internal/fakeapi/api.go`, `internal/livesubjecttest/`, the 1.5 kit's `behaviour/` and `subjects/`, `scripts/check-behaviour.py`, `scripts/make-recordings.py`, `scripts/check-recordings.py`.
- **Approach:**
  1. Give the fake API switches for a numeric cookie echoed bare, in a longer number and in a string, for a quoted cookie value, for numeric paging, and for line-delimited and `+json` bodies. Keep synthetic numbers below 2^53.
  2. Add live forms that page on an integer, ask for a changed number, drop a row and skip a page they cannot read.
  3. Add offline forms for each standard-input behaviour and each preview outcome. Keep each form to one broken rule.
  4. Before recording starts, a different model writes the private cases from the reviewed text.
  5. Write the guard's version 1 recordings with `scripts/make-recordings.py`, because the new engine cannot make a broken body. They use the old masks and synthetic data, and hold stated live outcomes, one of them red for VAE4. `scripts/check-recordings.py` validates them.
  6. Record the public forms on macOS. A separate agent records the private ones and keeps them outside the repository.
- **Test scenarios:**
  - Every run of an existing form matches its sealed recording.
  - Removing one new run from a recording fails the checker.
  - The checker takes the runs a case needs from the text, not from the engine's plan.
  - A form that gets standard input behaves the same when its parent is killed.
- **Verification:** `scripts/check-behaviour.py` passes, and no tracked recording holds host-dependent bytes.

### U13. Public cases

- **Goal:** Give every outcome of every new rule a case with an expected result taken from the text.
- **Requirements:** VR26 and every VAE except VAE11 and VAE17; KTD2.
- **Dependencies:** U2, U12.
- **Files:** `scripts/migrate-collection-1.5.py` (new), `scripts/build-live-case.py`, `scripts/check-case-ids.py`, `scripts/check-case-outcomes.py`, `scripts/live-cases/`, `scripts/test_migrate_collection.py`, both new kits' `cases/`, `examples/` and `CASES.md`.
- **Approach:**
  1. Migrate the cases that no new rule touches by changing versions only.
  2. Write new cases, each with one broken rule. An agent that does not write the engine derives the expected results from the text.
  3. Build two paging cases, one that asks for a number one higher and one that asks one lower.
- **Test scenarios:**
  - A migrated case that differs in anything but the listed fields fails the migration test.
  - Every "no", "never" and "only" that binds the engine, and each dependency in VR3, has a case, checked against a list taken from the text.
  - A planted wrong outcome, id or count fails the case checks.
  - Cases read an old recording of each version, and one new recording.
- **Verification:** The judge reproduces every judge-checked case, and coverage reports no missing new rule.

### U14. Run every public and private case

- **Goal:** Show that the engine and the text agree before the real trials.
- **Requirements:** VR26; KTD7.
- **Dependencies:** U3 to U13.
- **Files:** `internal/corpusrunner/`, `internal/corpusrunner/pending.txt`, `internal/docrefs/unmapped-rules.txt`, `internal/docrefs/steering-unmapped-rules.txt`, `check.sh`; the private half stays outside the repository.
- **Approach:**
  1. Run all public cases with every comparison fatal and an empty pending list.
  2. Have a separate agent run the private cases and report back.
  3. When a case and the engine disagree, settle it from the text. If the text has two readings, stop and report both.
- **Test scenarios:**
  - Breaking each new rule in the engine makes a named public case fail for that rule's own reason.
  - A case that cannot be run fails the run.
- **Verification:** No case is skipped, pending or unreproduced, public or private.

### U15. Trials on the real tools

- **Goal:** Find mistakes in the rules while they can still be changed.
- **Requirements:** VR25, VR27, VR32; KTD24, KTD25.
- **Dependencies:** U14.
- **Files:** results outside the repository; the change list for counts and any text change.
- **Approach:**

  | Finding | Tool | How |
  |---|---|---|
  | FR-1, guard | 1 | replay the present recording with an unmodified rebuild and with the existing broken build |
  | FR-1, masks | 1 | replay the private edited copy, whose directory name says that it is edited |
  | FR-1, masking and paging | synthetic | live grade on the loopback API, then its replay |
  | FR-2 | 2 and 3 | replay with text items named |
  | FR-3 | 2 | offline |
  | FR-4 | 1 | offline |
  | FR-6, FR-7 | 1 | replay with separate descriptions, on both recordings |

  Name the break for the edited copy before the first run. Explain every red and every not-measured result by hand. When a rule is wrong, ask the owner first. Any text change then returns to U2's review for that clause and repeats the affected parts of U12 to U14. Work out tool 1's retired list here as a first draft (KTD24).
- **Test scenarios:** Test expectation: none -- the output is evidence, and a mistake found here becomes a case in U13.
- **Verification:** The success criteria that need no live grade are met or their miss is explained, no live request to a real API was made, and the edited copy is deleted.

### U16. macOS evidence for six fixes

- **Goal:** Make version 1.5 ready to seal without FR-5.
- **Requirements:** VR26, VR35; KTD4, KTD21.
- **Dependencies:** U15.
- **Files:** `internal/standing/standing.go`, `internal/standing/carry_forward_test.go`, `docs/specs/conformance-collection-1.5/suite/manifest.json`, `docs/specs/conformance-collection-1.5/release-gate.md`.
- **Approach:**
  1. Clear every pending list, bring the branch up to date and make the last tested-path changes.
  2. Get Linux checks green on the pushed commit. Then make a throwaway commit with both `KIT.sha256` files and the kits listed in `check.sh`, run `check.sh`, and drop it.
  3. Run the macOS evidence in Sequencing's order, one run at a time.
- **Test scenarios:**
  - A promotion made under each of 1.1 to 1.4 carries forward, and one with another manifest or profile digest does not.
  - One changed byte in either new kit fails its digest check.
- **Verification:** The existing recordings match in the full replay, every run has passed at one commit, and its log digests are kept.

### U17. FR-5: the confinement change

- **Goal:** Let a tool resolve paths in its home, in a form that can be left out.
- **Requirements:** VR16, VR17, VR18, VR35; KTD4, KTD5, KTD20, KTD21; VKD12.
- **Dependencies:** U1, U16.
- **Files:** `internal/confine/profile.go`, `internal/confine/profile_test.go`, `internal/confine/allowance_necessity_darwin.go`, `internal/confine/necessity_allowances_test.go`, `internal/confine/necessity_profile_test.go`, `internal/standing/standing.go`, `internal/standing/carry_forward_test.go`, `internal/scripted/corpus-list.jsonl`, `scripts/migrate-promotion-fixtures.py`, one new form with its recording and case, `docs/requirements.md`, and in the 1.5 kit `confinement.md`, `release-gate.md`, `live-and-replay.md`, `named/corpus-list.jsonl`, `cases/` and `promotions/`.
- **Approach:**
  1. Work on a branch stacked on U16's commit, and keep the result as one commit.
  2. Add the two lines after the home's write permission, and move in the text reviewed in U2.
  3. Write the regenerated files by script. Extend the promotion-fixture script, which does not rewrite profile digests today.
  4. Rewrite the carry-forward test on made-up entries, so that it passes before and after the promotion.
  5. Point the profile test at the active kit. It compares with collection 1.0's text today.
  6. Grade the real tool again under the final build, then take the full macOS evidence.
- **Test scenarios:**
  - Covers VAE11. Resolving a path in the home is answered under the new profile, and the same program is killed under 1.4's.
  - Covers VAE11. Each of these is still refused: listing a directory above the home, resolving a directory beside it, asking about an unrelated volume, reading the mount list, and asking about the root.
  - Covers VAE17. A release promoted under the old profile is flagged, and every verdict is unchanged.
  - Removing either new line kills the resolve. Removing the line that 1.4 already has, which allows the question for the home's volume, still kills the plain question about the home.
  - A link inside the home that points outside it does not make the outside path resolvable.
  - A home on an external volume behaves as the text says.
  - The full census matches the catalog for both variants, and the computation digest is unchanged.
- **Verification:** KTD5 is met by 2027-01-15. Otherwise the commit is left off, and the owner is told that VR35 applies.

### U18. Both seals

- **Goal:** Seal both specifications with the engine that reproduces them.
- **Requirements:** VR20, VR24, VR26; KTD1, KTD5, KTD7.
- **Dependencies:** U16, and U17 if it is ready.
- **Files:** both kits' `KIT.sha256`, `docs/specs/conformance-collection-1.5-seal.md` (new), `docs/specs/steering-collection-1.2-seal.md` (new), `docs/specs/README.md`, `check.sh`, `scripts/kit-state.sh`, `AGENTS.md`, `CONCEPTS.md`.
- **Approach:**
  1. Move the FR-5 commit onto the pull request, or leave it off.
  2. On the day of the seal, compare every value of the price table with the provider's published figures, and record the date and source. A changed value is a tested-path change, so check the table once before U16 as well.
  3. Score the private cases, then ask the owner to approve both seals.
  4. Seal. The commit adds only digest files, `check.sh`'s kit list and documents.
- **Test scenarios:** Test expectation: none -- U16 tests the digests, and this unit adds no behaviour.
- **Verification:** Required checks are green on the exact head, the evidence is attached, the owner has approved the seals, and the seal note holds the private score taken before them. U22 adds the score taken after the merge.

### PR2: Promotion of macOS 27.2

Waits on: PR1, merged before this group can start, because the run must be made on merged `main` under a sealed version. This group exists only if FR-5 is sealed.

This group is separate because the release gate (QR12, QR14) accepts a promotion only from a run on merged `main`, in a pull request that changes nothing else.

### U19. Promotion of macOS 27.2

- **Goal:** Clear the flag on the owner's macOS release.
- **Requirements:** VR19; KTD6.
- **Dependencies:** U18.
- **Files:** `named/list.jsonl`, `named/logs/` (one new log).
- **Approach:** Build the suite from a clean checkout of merged `main`, as `docs/promotion-guide.md` says, and run it. It takes about 2 hours 20 minutes. Open a pull request with the one entry and its log.
- **Test scenarios:** Test expectation: none -- the `promotion` check decides whether the log counts.
- **Verification:** The `promotion` check is green, and a grade on macOS 27.2 with a rebuilt `pql` is no longer flagged.

### PR3: Grades and close-out

Waits on: PR1, merged before this group can start, because the grades use the sealed specifications. PR2 merges first when it exists, merge order only.

This group is separate because its results exist only after PR1 has merged.

### U20. Re-grades and three live runs

- **Goal:** Show what the new rules give on the three tools, and give tool 1 a 1.5 baseline.
- **Requirements:** VR27, VR28, VR29, VR30, VR32; KTD24, KTD25; VKD5, VKD8.
- **Dependencies:** U18.
- **Files:** subject files, records and recordings outside the repository.
- **Approach:**
  1. Move each file to version `1.4`, use the new declarations where they apply, and grade offline and in replay. Correct tool 3's file for its two false reds.
  2. Check that no runbook of tool 1 is declared for only one of live and replay. Then make its retired list, with a successor or reason for each entry, and require it to equal the missing ids of KTD24's replay grade.
  3. List tool 1's new locations that a broken body kept from being tried.
  4. For each live run, make the plan with `--plan-only` and read what it lists, not only its totals. Every new declaration must have something to read.
  5. State the calls and cost of one run, and wait for the owner's approval of that run.
  6. Run tool 1's anchor first, then tools 2 and 3. Replay each new recording with an unmodified rebuild. Replay tool 1's also with both broken builds.
- **Test scenarios:** Test expectation: none -- this unit runs grades.
- **Verification:** Tool 1's anchor is accepted or its refusal is explained, each live run stayed inside its approval, and every red and not-measured result has a written explanation.

### U21. Paid steering run

- **Goal:** Show that a 5.6 model is served, scored and priced as the table says.
- **Requirements:** VR30, VR31; KTD26; VKD4.
- **Dependencies:** U18.
- **Files:** a copy of `testdata/smoke-api/subject.json` and the results, outside the repository.
- **Approach:**
  1. Ask the owner to approve the setup run, which calls no model, and run it.
  2. State the trial count, expected cost, cap and worst case, and wait for a second approval.
  3. Run the trials. Work out the cost from the token counts in the stored transcripts before anything is deleted, because the record holds only the reported cost.
- **Test scenarios:** Test expectation: none -- this unit runs one grade.
- **Verification:** The model served is the one asked for, trials are scored, and the reported cost equals the hand sum to the precision reported. A stop because the model is not served is reported as such, not as a pass.

### U22. Close-out

- **Goal:** Record what changed for each finding, and what stays open.
- **Requirements:** VR25, VR28, VR32; every Success Criterion.
- **Dependencies:** U20, U21, and U19 if it exists.
- **Files:** `docs/plans/2026-12-26-conformance-1.5-close-out.md` (new), `docs/specs/conformance-collection-1.5-findings.md` (new, if anything is found), `docs/specs/conformance-collection-1.4-findings.md`, both seal notes, `docs/solutions/` when a lesson qualifies.
- **Approach:** Add the private score taken after the merge to the seal notes. Give the real result before and after for each finding. Say that tool 1's live grade is the first real evidence for the masking. Name each new rule that no real tool has shown yet.
- **Test scenarios:** Test expectation: none -- this unit writes documents.
- **Verification:** Each success criterion is met or its miss is stated, a separate reviewer has recomputed every number, and no tracked text names a real subject.

---

## Verification Contract

| Check | Command | When |
|---|---|---|
| Build, lints and tests | `./gate.sh` | every unit that changes code, from U3 on |
| Kits, schemas, cases and scripts | `./check.sh` | in full from U14; before that, the parts that do not need rebuilt cases |
| Citations and rule ledgers | `go test ./internal/docrefs/` | every change to a document |
| Pinned test hashes | `go test ./internal/importguard/` | after the last edit of each unit |
| Public-text scan | `SCAN_COMMITS=<base>..<head> ./scan.sh` | before each push |
| Private deny-list scan | `scripts/private-text-scan.py` with the list kept outside the repository | before each push (VR32) |
| macOS evidence | launcher evidence, the published confinement suite and the scripted darwin tests | U16, and again in U17 |
| Parity replay | `TestParityReplay`, run on its own | U16, and again in U17 |
| Rule breaks | break each new rule and name the test and case that fail | U4 to U9, U14, U17 |

- Linux CI must be green on the exact head. A local run does not replace it.
- The worktree is not edited while the gate runs, and no other heavy run shares the machine with a macOS run.
- Each engine unit is reviewed by an agent that did not write it. U4 and U5 also get a security review.
- Only U20 may call a real API, and only U21 may run paid trials, each after the owner's approval of that run.

---

## Definition of Done

- Every VAE has a passing case, except VAE11, which has macOS evidence, and VAE17, which has U17's test. Every VR is met, except where the close-out note explains the result of a live or paid run. VR35 decides which of them apply if FR-5 is left out.
- Both specifications are sealed, and their digests verify on `main`.
- Every public and private case is reproduced, and no pending or unmapped list has an entry.
- If FR-5 is sealed, macOS 27.2 is promoted again.
- The three live grades and the paid run are finished, or the close-out note says why one is not.
- Each finding from FR-1 to FR-7 has its result before and after in the close-out note.
- Any mistake found after the seal is in a findings note, and no sealed folder was edited.
- No tracked file, commit or pull request names a real subject.
- Abandoned code, throwaway commits, the edited recording copy, dispatch worktrees and merged branches are gone.
