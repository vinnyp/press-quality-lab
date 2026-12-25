---
title: First Live Baseline - Plan
type: feat
date: 2026-12-25
topic: first-live-baseline
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# First Live Baseline - Plan

Ids in this plan carry a `B` prefix (BR, BKD, BF, BAE), so the repository's citation check does not read them as the requirements' R, F and AE numbers. Real tools are named only by the numbers the collection 1.4 close-out uses.

## Goal Capsule

- **Objective.** The owner can grade a real tool against its live API and learn whether it got worse since the last accepted grade.
- **Means.** Corrected subject files under collection 1.4, a rehearsal in replay, then a live anchor of tool 1 and a live grade compared with it, and a free test that a broken build is caught.
- **Product authority.** The owner approves each live run separately, with its exact plan and call count. The next collection version, new model prices for steering and the test reliability fixes are not active scope.
- **Open blockers.** None.

---

## Product Contract

### Summary

Tool 1 gets the first live baseline of a real tool, and a second live grade is compared with it. Its subject file first says what must not run live and where result rows are, so the baseline cannot rest on empty answers. The files of tools 2 and 3 get the same kinds of correction, checked without a live call.

### Problem Frame

No real tool has a live baseline. A live grade can say what is wrong today, but it has nothing to compare with, so it cannot show a regression. Each earlier anchor of tool 1 was refused, first for reds and then for checks that were not measured.

Collection 1.4 removed the last known obstacle in the rules: a command that must not run live can now say so. The live grades made after its seal did not show this, because the subject files had not been updated. Tool 1's grade held one red, caused by its own file, and left four checks not measured. Three of those were commands with no live entry (`docs/plans/2026-12-24-conformance-1.4-close-out.md`). The fourth was the byte bound. It does not refuse an anchor, because the file declares that the tool has no output bound, so that dimension does not apply (judge rule D2).

The same grades counted no rows, because no file declared a live row location. When rows were added in replay, checks that had passed on empty output stopped passing. A baseline taken from the present file could therefore record passes that rest on no data.

### Key Decisions

- BKD1. **The work ends with a comparison, not with an accepted anchor.** Governs BR9, BR10, BR11. (session-settled: user-directed — chosen over stopping at the baseline, and over a comparison with no spare run: the comparison shows that the baseline can be used, and replay cannot rule out every refusal.)
- BKD2. **The first baseline includes row checks.** Governs BR3, BR4. (session-settled: user-directed — chosen over the smallest baseline and over rows only where they work today: a later change to `rows` gives the checks new ids, which would need another live run and a new baseline.)
- BKD3. **Tool 1 goes first.** Governs BR8. Its remaining obstacles are all in its subject file. Tool 3 has real defects, and 49 commands of tool 2 need values the file does not have.
- BKD4. **A live anchor is attempted directly, with no live grade before it.** Governs BR8, BR11. The judge returns every check's result for a refused anchor too, so a grade first would spend a run to learn the same thing.
- BKD5. **The file follows the tool, not the result.** Governs BR5. A declaration changed only to clear a check would make the baseline worthless.
- BKD6. **Two commands of tool 1 are declared as possibly empty.** Governs BR3, BR4. (session-settled: user-directed — chosen over leaving their rows undeclared, and over repairing the tool first: the reason is true and keeps an accepted anchor possible.) With a filter these commands need, the tool cannot filter stored records and returns none, even when matching records are stored. The cost is that their row-dependent checks earn no credit, and an empty live answer from either also holds. The behaviour is reported as a defect of the tool. The sealed rule describes such a reason as saying why an empty answer is right (QS13). Here the reason states what is true of the run, so the close-out also records that the rules have no declaration for "empty because of a known defect". An MCP tool that mirrors one of these commands gets the same declaration only if it is shown to behave the same way.
- BKD7. **An unused spare may repeat the compared grade.** Governs BR11. (session-settled: user-directed — chosen over a spare for the anchor only: a temporary API failure would otherwise end the work with no usable comparison.) At most three live runs in all.
- BKD8. **A deliberately broken build is graded in replay.** Governs BR17. (session-settled: user-directed — chosen over stating that detection was not tested: both live runs use one version of the tool, so they cannot show that a worse tool is caught.)

### Requirements

**Subject file of tool 1**

- BR1. Each reader, command or tool, that must not run live says so, with a true reason. A remote writer that is not safe to run is declared so, which needs no reason (QL15). Every other declaration of these entries describes what the entry really does.
- BR2. Each command that has no live entry today gets one. A reader either runs within bounds or declares that it must not run. A remote writer follows BR1.
- BR3. Each live command and tool that a row check reads has one recorded state: a row location, `none` with evidence that it returns no rows, a location with a reason why it may be empty, or undeclared because collection 1.4 cannot count its rows, with the cause. None is unproven without an explanation. Each location's count is compared with recorded output, so that it counts result rows and not other data.
- BR4. Each command and tool that reads the local store returns rows in the run that checks it, where the tool can do so. Each use of that exception is listed with its cause. The rows come from the seed, the live arguments or the setup sync, whichever reaches the home that run starts in. Among the generated command checks, only the sync's own checks and the source-label store runs see what the sync fetched. An MCP tool may also see what an earlier tool call of the same server start stored. The cause of an empty run is recorded with the change it leads to.
- BR5. Every changed declaration has one private record with its old value, its new value, the cause and the evidence: the tool's source, its help or its recorded output. No change is without a record.
- BR6. Live arguments of commands, arguments of tools and runbook steps, seed records, and the literal expected values that depend on them stay valid through the compared grade and the spare run, and beyond them for as long as the tool allows. Dates, record ids and time windows relative to the present are left out where the command works without them. Each one that remains has a stated last valid day, and either evidence that it returns rows or a place by name in the "no evidence" count of BR15. An argument is changed in preference to the seed. Changing an argument later gives new ids to the checks that use it. Changing the seed gives a new id to every check that carries its digest, in practice the whole baseline. Either needs a new anchor.

**Rehearsal**

- BR7. Before any live approval is asked for, the exact file goes through these free checks: an offline grade, a replay of the existing recording, and a plan-only run whose lists of rows, exclusions and gaps have been read. Each red, each check that is not measured and each other difference from the last grade in the same mode is explained. Where ids changed, checks are matched by family, probe and command or tool. If the seed changed, the other edits are replayed first without it, so that its effect can be told apart.
- BR14. A red or a check that is not measured stops the request for a live run when its cause would also make the live anchor be refused. One explained by the replay alone does not (BAE4). One seen only in the offline grade does not, when its cause is known and does not affect a live check (BAE6). One whose cause is not known does. The request also stops when an applicable dimension in the scope of BR8 would be left with no crediting check, which would refuse the anchor although nothing is red or unmeasured.
- BR15. The request for approval gives the owner:
  - three counts of the live checks: shown to hold in replay, supported by other evidence, and with no evidence, with the last two listed by name;
  - the last valid day of BR6 that comes first;
  - the remaining daily quota against the plan's largest number of calls;
  - the number of planned runs that write remotely, which is 0 unless each one is named;
  - where the recording will be kept.

**Live runs of tool 1**

- BR8. The first live run is an anchor in the scope `conformance`, started only after the owner approves its plan and call count.
- BR9. When the anchor is accepted, a live grade of the same file in the same scope is compared with that baseline, before the first last valid day of BR6. Every subject, relay, computation and declared-file digest in the two plans is equal (the plan's own digest always differs), and both runs use one build of `pql` and `pql-relay`, or the comparison is not used.
- BR16. Every live run writes a recording to a private place outside the repository. The recording is confirmed usable after the run, or its absence is reported.
- BR10. A red, a check that is not measured, or a baseline entry that is missing or not compared is traced to the tool, the file, the live data or the engine, citing the recorded exchange where there is one. When the evidence does not settle it, the result is "cause not determined". An entry missing because a command returned no rows is traced before anyone anchors again, since the tool itself may have got worse.
- BR11. One spare live run exists. It may repeat a refused anchor, or a compared grade that came out not measured, or either run when it ended early. It is used only after the cause is found in the run's own report, record or recording, or, for an interrupted run, in what is known of the interruption. After an anchor that was refused or ended early, the cause is corrected in the file, which is then anchored, or it was a temporary condition that has passed. After an accepted anchor, only a temporary condition allows it. The evidence that a temporary condition has passed fits its cause:
  - a failure of the provider: its status notice, or one probe call that the owner approves separately;
  - a fault on this machine, such as a slow host, a relay fault or an interruption: what was changed or has ended;
  - a used-up quota or a refused key: the remaining quota on the new day, or the key shown to work by the approved probe call.

  Live data that changed between runs or within one run, or a search that is empty that day, is not a temporary condition. The spare needs its own approval. The results of all runs are reported, not only the best.

**Free test that a worse tool is caught**

- BR17. A throwaway build of tool 1, broken in one known way, is graded in replay against a recording from BR16, with the same file apart from the path of the binary.
  - **Named beforehand:** the break and the check that should notice it. The break gives a wrong result with a success exit, not a crash. When an anchor was accepted, the check is one of the held entries of that baseline, with the same id.
  - **Caught:** the check holds for the unchanged build in a replay of the same recording, and is red for the broken build for the expected cause.
  - **Not caught:** the check holds for both builds. This is reported as a miss and is not replaced by a later success.
  - **Not tested:** the check does not hold for the unchanged build, the named check is not measured on the broken build or is red there for another cause, or there is no usable recording. Another break or check may then be tried.
  - Every break and check tried is reported with its result. The broken build never runs live, gets no real key and is deleted afterwards.

**Tools 2 and 3**

- BR12. The subject files of tools 2 and 3 get the corrections of BR1 to BR3 and BR5 that apply to them, and the file corrections the close-out names for them, and are graded offline and in replay only. This is done when each correction is made or listed with the reason it was not, and every remaining red and unmeasured check is listed by cause. Known defects of the tools and missing argument values may remain. This work does not hold up the live runs of tool 1.

**Record**

- BR13. A public close-out note states:
  - each run's planned and observed calls, any overrun, its result, and whether the digests of the compared runs were equal;
  - the comparison's result, with the counts of entries that are the same, regressed, missing and not compared;
  - how many commands and tools are in each state of BR3, as counts only;
  - what a comparison cannot show: an entry that starts returning nothing reads as not measured only when it has a row location and no reason to be empty. One with a reason, one declared `none` and an undeclared one can still hold. A fall in the number of rows is not seen. Wrong values are seen only where a check reads them;
  - what BR17 showed, with the kind of break. It covers one break and one check, in replay. The same red on a held entry in a live grade would be a regression (judge rules E3 and R1), but a replay result is not compared with a live baseline, so that comparison was not itself run;
  - the last valid day of BR6 that comes first, for arguments and seed records;
  - each defect found in a tool and each gap found in the rules or the engine.

  The public note holds no name of a command or tool and no digest of a real subject. A private note holds those, and says where the file, the baseline and the recordings are, how to repeat the comparison, and when to anchor again.

### Key Flows

- BF1. The baseline is accepted
  - **Trigger:** The rehearsal of BR7 is complete and nothing stops the request (BR14).
  - **Steps:** The owner approves the anchor's plan. The anchor runs and is accepted. The owner approves the grade's plan. The grade runs and is compared with the baseline.
  - **Outcome:** Two live runs and a comparison. If it is not measured, BF3 follows.
  - **Covers:** BR7, BR8, BR9, BR10, BR14, BR15, BR16
- BF2. The baseline is refused, or the anchor ends early
  - **Trigger:** The anchor is refused, or ends without a result.
  - **Steps:** The cause is traced. The file is corrected where it was wrong and rehearsed again, or the temporary condition is shown to have passed. The owner approves the spare run, which is a second anchor.
  - **Outcome:** If it is accepted, the comparison of BR9 follows, with no spare left. If not, the work stops and records why.
  - **Covers:** BR10, BR11, BR13
- BF3. The compared grade is not measured, or ends early
  - **Trigger:** The comparison comes out not measured, or the grade ends without a result.
  - **Steps:** The cause is traced. If it was a temporary condition (BR11) that has passed and the spare is unused, the owner may approve it as a second compared grade.
  - **Outcome:** A second result, reported beside the first. For any other cause, or with the spare used, the work ends with the objective not shown.
  - **Covers:** BR10, BR11, BR13

A run that ended early counts as a live run. More live runs than these need a new decision by the owner.

```mermaid
flowchart TB
  A[Correct the file] --> B[Rehearse without live calls]
  B --> C{Owner approves the live anchor?}
  C -->|yes| D[Live anchor]
  C -->|no| S[Stop and record]
  D -->|accepted| P{Owner approves the grade?}
  P -->|yes| E[Live grade]
  P -->|no| S
  E -->|regressed or not regressed| F[Close-out]
  E -->|not measured or ended early| H{Temporary cause passed, spare unused?}
  H -->|yes| P
  H -->|no| F
  D -->|refused or ended early| G{Cause traced, spare unused?}
  G -->|file was wrong| A
  G -->|temporary cause passed| C
  G -->|any other case| S
```

### Acceptance Examples

- BAE1. **Covers BR1.** Given a tool that only reads but costs quota or never ends, when its entry is corrected, then it is declared a reader that must not run, and the hint check no longer contradicts it.
- BAE2. **Covers BR3.** Given a tool whose result adds a text hint after its JSON, when rows are declared for the file, then this tool stays undeclared and the report lists it as unproven.
- BAE3. **Covers BR4.** Given a command that looks back 24 hours and finds nothing because the seed's records are older, when its empty run is traced, then its live arguments look back further. The seed is not given fresh dates, because they would be too old again a day later. The sync is not widened, because that run never sees what the sync fetched, and the command is not declared as possibly empty.
- BAE4. **Covers BR7.** Given a check that turns red in the replay only because a masked value broke the recorded answer (finding FR-1), when the rehearsal is read, then the red is explained by that evidence and does not stop the request for approval. It does not show that the rows can be read live, so the check is listed with the evidence for that, or with none.
- BAE5. **Covers BR10.** Given a compared grade where one search with no stated reason to be empty returns no rows that day, when the result is reported, then it reads as not measured. The cause is the live data only if the recorded answer held no rows, and then the spare is not used. If the answer held rows and the tool printed none, the cause is the tool. The file is not changed to hide either.
- BAE6. **Covers BR14.** Given the two reds of tool 1's offline grade that are known defects of the tool, when no live check has the same cause, then they are listed and do not stop the request.
- BAE7. **Covers BR11.** Given an accepted anchor and a compared grade in which the API answered one request with a server error, when that condition has passed and the spare is unused, then the owner may approve a second compared grade, and both results are reported.
- BAE8. **Covers BR17.** Given a broken build whose expected check is red, when the unchanged build is also red on that check in a replay of the same recording, then nothing was tested and another check may be chosen. Given a broken build on which the check still holds, then the result is a miss, whatever a later try shows.

### Success Criteria

- A live baseline of a real tool exists, and a later live grade has been compared with it. The results read as follows:
  - **Not regressed:** the baseline could be used, on that day.
  - **Regressed:** the binary did not change, so the cause is a false alarm, a tool that does not behave the same twice, or live data that changed and may have exposed an older defect. The criterion is not met. The cause is traced and is not reported as the tool getting worse, and the baseline is not relied on until it is settled. The spare does not cover this result.
  - **Not measured, or no comparison:** the criterion is not met, and the close-out says so.
- A broken build was caught in replay (BR17). A miss, or a test that could not be made, does not meet this criterion and is reported as what it is.
- Every baseline entry that depends on rows was earned on output that held rows, for each command or tool with a declared location and no stated reason why it may be empty. The close-out note gives the count of each state of BR3, so a small covered share cannot pass unseen.
- The criterion the collection 1.4 close-out left open, a baseline for a tool with a reader that must not run live, is shown. If it is not, the close-out explains why and the criterion is not met.
- No live run changed remote data, and none went over its approved plan. The engine does not stop a run for cost, so an overrun is reported.

### Scope Boundaries

- No live run or baseline for tools 2 and 3.
- No change to a sealed specification or to the engine. A gap found here is recorded for a later version.
- No fix to the tools themselves. A defect found in a tool is reported.

**Deferred for later**

- A next collection version for findings FR-1 to FR-5 and the older open findings.
- A steering version with prices for the newer models.
- The macOS setup error of issue #54 and the tests with one-second limits.

<!-- ce-section: work-relationships -->
### How This Work Fits Together

This plan covers the first live baseline only. The rest is the current understanding and not a committed roadmap.

- Next collection version
  - Can proceed independently of this plan.
  - Still to decide: which findings it takes. What this plan finds may add to them.
- Steering prices for newer models
  - Can proceed independently of this plan. It needs its own seal, which it could share with the next collection version.
- Test reliability
  - Can proceed independently of this plan. It changes no rule.

### Dependencies / Assumptions

- The owner's key for tool 1 still works, and its daily quota covers each run on the day it is made (BR15).
- The seed, the live arguments and one bounded sync are together enough to meet BR4. A subject file declares one sync command and one record shape, so the sync alone may not fit several kinds of data. If BR4 cannot be met for some command, planning returns to the owner before a weaker declaration is used.
- Two live runs close together return similar enough data to compare. BR10 says what happens when they do not.

### Outstanding Questions

**Deferred to Planning**

- Which of the three commands with no live entry has a truthful bounded run.
- Which seed records, live arguments and sync arguments give each store read its rows, and how many calls a changed sync adds.
- Which live arguments reliably return rows.
- Which break and which check BR17 uses.
- Where a live baseline is kept, so that it lasts and stays private.

### Sources / Research

- `docs/plans/2026-12-24-conformance-1.4-close-out.md`: the last grades and what stopped each tool.
- `docs/specs/conformance-collection-1.4-findings.md`: FR-1 (replay of an edited file) and FR-2 (a text hint after JSON).
- `docs/specs/conformance-collection-1.2-findings.md`: FL-2, the earlier obstacle.
- `docs/specs/judge-1.0/rulebook.md` §11 and §12: comparison and anchoring.
- `docs/specs/conformance-collection-1.4/live-and-replay.md`: QL12, QL66 to QL68. `docs/specs/conformance-collection-1.4/collection-rules.md`: QS13, QP22, QP23.
- `docs/solutions/best-practices/read-what-a-plan-only-run-lists-before-spending-the-live-run.md`: what to read before a live run.
- `docs/live-grading.md`: approvals, baseline lanes and replay.
