# Bake-off: how to build the simpler grading and specifications plan (2026-12-28)

**Outcome:** selected. **Subject:** `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md`. The plan's decisions were fixed inputs. This record chooses how to build it. It does not approve the work.

**Taking part:** three independent authors on three models (A Claude, B Codex, C Gemini), none of which saw another's work, and one independent judge, a fresh Codex context that read them under neutral labels. No dropouts. WR37 (the CI limit) and the last sentence of WR31's second point were added after the three were written.

## The selected approach

**Every offline case runs a real program, and a recording is something a run is checked against, not something it is fed.**

1. **Offline runner.** One offline source over `internal/unconfined`, the launcher live grades use. It refuses any call but help to a command not declared local, so a planning mistake stops the grade. Offline grades reuse the real-home comparison but not live grading's exceptions to it (`internal/grade/live_home.go`).
2. **Tests.** Each offline case runs through the released binary on Linux. The run is compared with the case's expected result and with one recording for each call. Faults a machine cannot produce on demand (a slow host, a changed copy, a disk that records no reads) are Go tests with a wrapper around the real source. CI compares the cases and calls that ran with the ones that exist.
3. **Judge 1.1.** One judge for every mode. A check can be marked not run because its command is remote. A dimension with only such checks left to pass it is NOT-CHECKED. A closed list says entries made under 1.0 and 1.1 compare, because without that mark 1.1 gives 1.0's results. Every 1.0 case is run through both to prove it. A check not run counts as missing against a baseline, and an anchor must name it as retired.
4. **Steering trials.** The condition keeps the rulebook string `1.0`, as steering 1.2 already says. It changes only when the rules for trials or prompts change (judge §4a and §9).
5. **Versions.** Three folders. One tag approves the set of three. A build embeds the rules and a list of approved sets. A set is added to the list only after its tag exists, and CI checks the entry against the tag's own tree. The owner must review a change to that list. A build with uncommitted changes, or that cannot tell, says its rules are not approved.
6. **Seeded mistakes.** Each is a small file of find-and-replace edits, the test that must fail and the text it must print. A runner commits the edit in a throwaway clone, builds, and runs that test. A quick check on every pull request confirms that each edit still applies.
7. **Older formats.** Each accepted format keeps a schema and a sample under `testdata/`, read by one test.

## Order of delivery

1. Real runs beside today's cases, on Linux, not required. Measures time, flakiness and differences from the recordings. **If this fails, stop here: nothing has changed for users.**
2. One folder for each specification, moved without changing a rule, with the format samples in place first.
3. The approved list, starting with the versions sealed today, and tag protection.
4. Judge 1.1 and steering's wording. Nothing uses the new state yet.
5. The switch: rules, cases, recordings and the released offline path in one pull request. The real runs become required here, if they fit WR37. Each old scripted case leaves only when matched to a real case, a fault test or a stated reason.
6. The owner removes `promotion` from the required checks. A pull request that only deletes then removes the confinement and certification.
7. The mistake runner, with a few public mistakes.
8. The private sets, one at a time, each scored once against the new engine first. **Cannot be undone.**
9. The remaining mistakes made runnable, in batches.
10. The contributor guide, a trial version by an agent on clean Linux, the Mac run, one review, all mistakes, and the owner's tag.

## Comparison

| Criterion | A | B | C |
|---|---|---|---|
| Trust | Enforces remote commands at launch; found that help alone could make a tool green. A named test failing was not proof enough | Best proof that a mistake was caught, and that every call ran. Did not say how an ordinary build gets a signed tag | Would call rules approved before the tag exists |
| Simplicity | One offline path; the scripted one goes | Keeps a smaller scripted path | Keeps the scripted path and adds a code-matching tool |
| Contributor path | One command for each task | Patches must be repaired often | Edits survive moved code, at the cost of a larger tool |
| Delivery risk | Tests its main bet first | Splits the switch across steps | Deletes old folders first and has no early trial |
| Cost of the move | Converts every offline case | Moderate | Highest tooling cost |

## Where the coordinator and the judge differ

The judge ranked B, A, C, with moderate confidence. It runs on the same model family as B's author. The decision went by evidence on each point:

| Point | Judge | Decision | Why |
|---|---|---|---|
| Which old baselines compare | limit it to unchanged lanes | A: a closed list | The judge's input has no lane, so the limit would need a new input. The judge's own rules do not change for those entries, and the engine refuses old offline baselines first |
| How approval is recorded | B's signed tag | A's list, with C's check for uncommitted changes | An ordinary build has no tag or signature to check, so B's way could leave approved builds marked as not approved. The judge names this gap |
| Fault tests | keep a small scripted harness | A's wrappers, with a match for each case that leaves | The judge accepts that this can give equal trust |
| Proof that a mistake is caught | B's | B's | A failed nested build can fail the named test. Several tests also replace the build flags A relied on |

From C: the retired rule for anchors and the check for uncommitted changes. From B: the throwaway clone, the expected failure text, the check of calls as well as cases, and the warning about live grading's exceptions.

## Checks made on the selected approach

- **A relabelled delete.** A baseline holds the delete check. The command is then declared remote. The check is not run, so rule E1 makes it missing and R2 makes the grade not measured. It is not green.
- **Rules merged without a tag.** The embedded rules match no approved entry, so the build says so. An entry with no tag fails CI. A pull request that also changes the CI check needs the owner's review.
- **A mistake that breaks a nested build.** The named test fails, but not with the expected text, so it is not evaluated. The edit is committed in the clone, so a test that builds from a snapshot has it.
- **A tool whose commands are all remote.** Only help and the bare binary are green, so WR31 keeps the run from being green.

Sources read: `internal/judge/baseline.go`, `internal/steering/condition.go`, `internal/unconfined/`, `internal/grade/live_home.go`, `internal/formtest/suitebuild/build.go`, `docs/specs/steering-collection-1.2/steering-rules.md`, the judge input schema, `ci.yml`.

## Still to be shown

- **CI time.** Today: 19 to 22 minutes. A rough local measurement gave about 5 minutes for 6,800 real calls one at a time, asking for help only and without grading. Step 1 measures it on CI. If every case is too slow, each distinct call runs once for real and its cases share that run.
- **The same behaviour on Linux without confinement.** Step 1 compares it with the recordings.
- **Read times on CI's disk**, which the planted-secret check needs.
- **How many private mistakes can be made runnable.** Nobody here has read them.
- **A design note** on what each result proves, reviewed before any code, which the peer-review gate requires.

## Corrections made while planning

Later research changed three points in this record. The plan holds the current text.

- **Owner review of the approved list.** GitHub cannot require it, because authors cannot approve their own pull requests. Approval rests on the owner being the only one who can create the tag and merge (KTD11).
- **Delivery order.** Moving the folders before certification is removed would break a required check, so new folders appear with their first new version and the old ones leave last (KTD13).
- **The CI trial.** It compares calls, output and time. It cannot compare verdicts, because today's decision code needs the confinement (KTD2).
