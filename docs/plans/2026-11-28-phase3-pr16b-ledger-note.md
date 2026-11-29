# Design note: PR16b, the corpus's macOS mode and the ledger

**Plan group:** `docs/plans/2026-11-24-2115-feat-grade-command-plan.md` PR16, second of two pull requests. **Unit:** U35.

This note is the ledger note the slice d end-to-end note, `docs/plans/2026-11-28-phase3-pr16-slice-d-end-to-end-design-note.md`, asks PR16b to open with. That note's PR16b half holds here, with what PR16a (#34) built. Its review is logged in `docs/agent-reviews/2026-11-28-phase3-pr16b-ledger-note-reviews.md`.

## What PR16b makes true

- `case-069` and `case-070` pass the corpus's macOS mode 25 times out of 25 on the released build (KTD6, KTD18), and leave `pending.txt`.
- KTD22's unmapped list holds only slice e's rules: QE1, QE4, QE5, QE16, QE17, QE19 and QT2.
- The builder guard carried from #34 covers a bare-name call inside package `confine`, and a dot import.

## The macOS mode

- **Repeats.** The repeat count goes from 1 to 25 for each real case off `pending.txt`. A repeat that is not evaluated fails (KTD18). The first repeat's time is reported.
- **The pending list's rule** replaces PR16a's literal expectations:
  - every real case off the list passes;
  - every one on it ends as predicted, and `case-143` ends with exit 70 at QE4's gap.
- **`pending.txt`** loses `case-069` and `case-070`.
- **The scripted runner.** Its literal for the real cases still on the list changes from three to `{case-143}`.

## Proof forms

- **A `test` proof** builds on Linux, untagged or with `scripted`. A `_darwin_test.go` file is neither.
- **A `macos_evidence` proof** may also carry `necessity_test`. The macOS run then passes `-tags necessity_test,macos_evidence` for those files. A run with only `macos_evidence` skips them.
- **A citation** is the rule id in the proof's first body comment line, or for evidence in its name, doc comment or a `t.Run` name. Citations missing from that place are moved there.

## The rules

Each row names the proof and a mutation the build runs, and the test it must fail. The research's runs are in the review log. A mutation that no test caught becomes a new row, written to fail first.

| Rule | Proof | Work | Mutation, and the test that fails |
|---|---|---|---|
| QA1 | a new `grade` test: a seeded store file with distinctive bytes, a fake source returning other stdout; the record's streams are the run's bytes, not the store's. Evidence: `TestSourceNeverReads` | new test, citation | read the store's bytes into `observed`: the new test |
| QA6 | `TestComputationEnds`, `TestComputationParserAndDepth`, `TestSystemExecutableAbsent` | none | non-zero exits accepted: `TestComputationEnds`; both 1 MiB guards removed: `TestComputationParserAndDepth/PastLimit` |
| QA7 | `TestRunbookStopping`, `TestRunbookStops`, `TestRoundABookCleanup`, `TestDestructiveRunbookScope` | a reorder row and a QS5-override row, if neither mutation is caught | stop condition disabled: `TestRunbookStopping` |
| QE8 | `TestTargets`, `TestEvidenceFieldsAndOrder`, `TestPR10TargetSize` | none | the `#N` suffix threshold: `TestTargets` |
| QE10 | `TestBounds`, `TestPR10StreamObjects`; evidence `TestMacOSHugeOutputDrain` | none | the 4 MiB threshold at its comparison: `TestBounds` |
| QH4 | a new untagged `TestLauncherStart`: `SandboxExec` is `/usr/bin/sandbox-exec`, and both profiles' arguments end with the launcher's fixed form. Evidence `TestMacOSCoreSession` | new test, citation | a relative `sandbox-exec`: the new test |
| QH5 | `TestMarkerProtocol`, `TestNewMarker` | citations | `HasPrefix` to `Contains`: `TestMarkerProtocol` |
| QH6 | `TestInvocationConfinement`, `TestExit71Attribution`, `TestRoundAControlsFromProbe`; evidence `TestMacOSNecessityPrestart` | a row that a markerless probe leaves the control suite unrun | run the suite after a markerless probe: the new row |
| QH10 | `TestSealedProfile`; evidence `TestMacOSSelfTestPrograms` | citations | the default deny's kill removed: `TestSealedProfile` |
| QH11 | `TestPathParameters`; evidence `TestMacOSNecessity` | citation | a path spliced into the profile text: `TestPathParameters` |
| QH12 | `TestInvocationEnvironment`, `TestPR16ResolverComputation`; evidence `TestMacOSEnvironmentDescriptorProbe` | a row that `EmptyHome`'s `.pql-tmp` is empty | `PATH` extended: `TestInvocationEnvironment` |
| QH13 | `TestLaunchPlan`; evidence `TestMacOSEnvironmentDescriptorProbe` | an evidence row for stdin `/dev/null` and a new session through the real `Start` | no new session: `TestLaunchPlan` |
| QH15 | `TestSealedProfile`; evidence `TestMacOSAllowances` | citation | an extra service on the log line: `TestSealedProfile` |
| QH16 | `TestComputationProfileRules`; evidence `TestMacOSComputationOperations` | none | `process-fork` removed: `TestComputationProfileRules` |
| QH18 | `TestComputationProfileRules`; evidence `TestMacOSComputationGroupEnd` | none | `setpgid` allowed: `TestComputationProfileRules` |
| QH19 | `limit`: `CASES.md`'s bullet "QH19: a child that leaves its process group is beyond what the engine observes". Evidence `TestMacOSComputationSurvivorIsolation`, for its "stays inside the computation's confinement" | citation | none: a stated limit |
| QH20 | `TestComputationProfileRules`; evidence `TestMacOSComputationOperations` | none | `network-outbound` allowed: `TestComputationProfileRules` |
| QH21 | `TestAttributionRawTable`, `TestExitDetail`; evidence: the registration and interrupt rows moved into a `macos_evidence` file | citation; the `EINTR` retries and the `ESRCH` branch get evidence rows | memory-or-signing narrowed: `TestAttributionRawTable`; the retry removed: the new evidence row |
| QH22 | `TestAttributionRawTable`; evidence `TestMacOSNecessityPrestart` | citations | the marker guard widened: `TestAttributionRawTable` |
| QH23 | `TestEndGroupWaitsForMember`; evidence `TestMacOSComputationGroupEnd` | citation | the group kill removed: `TestEndGroupWaitsForMember` |
| QH24 | `TestKnownFastWithin`, `TestBudgetControl`; evidence `TestMacOSKnownFastControl` | none | the two-second bound widened: `TestKnownFastWithin` |
| QH28 | `TestSourceReadDecisionOracle`; evidence `TestSourceHarnessRead` | a row for its second sentence, a moved access time with a killed control held whatever the read's size | the control guard disabled: `TestSourceReadDecisionOracle` |
| QO3 | `TestOtherInvocationEnds`, `TestNextActionsSealed` | citation on the second | the kill reason changed: `TestOtherInvocationEnds` |
| QP6 | `TestStoreProbeRules`, `TestHomeSnapshots` | a plan row: a `safe` command with `writes: true` gets no store key | the content comparison dropped: `TestHomeSnapshots` |
| QP8 | `TestStoreProbeRules`, `TestStoreTargetExclusions` | rows with an empty side file then a later changed file | the empty side file's `continue` made a return: the new rows |
| QP12 | `TestLeakScan`, `TestPlantedCombination`; evidence `TestSourceLeakScan` | a stdout-leak row | the stdout scan removed: the new row |
| QP13 | `TestScanLiteralBounds`, `TestStreamScanBounds`, `TestPlantedPrecedence` | rows for one file past 16 MiB, a stream canary ending at 1 MiB + 1, and a cut stream | each bound +1, and `cut` dropped: the new rows |
| QP14 | `limit`: `CASES.md`'s bullet "QP14: each limit it states is something the engine cannot observe" | none | none: a stated limit |
| QS6 | `TestMayServe`, `TestPlantedInvocationBudget`, `TestAcceptedExitCodes`, `TestDeclarationClauses` | none | the serve brake disabled: `TestMayServe` |
| QS9 | `TestSeedResolvedPaths`, `TestFileContentRules`, `TestDeclarationClauses`, `TestPR8FileRules` | none | the `.pql-tmp` guard disabled: `TestSeedResolvedPaths` |
| QT1 | `TestReleasedTestFlags`, `TestScriptedIncompleteFlags` | citations to the first line | the released build accepting `--behaviour`: `TestReleasedTestFlags` |
| QT3 | `TestCorpusProjection`, `TestMissingInvocation`, and a new scripted row that the scripted source's controls name the system and come from the host | new row | `SystemNamed` false on the scripted source: the new row |
| QT4 | `TestHostOverrides`, `TestInputRefusals`, and new rows: a kill-attribution entry naming a key whose first confined run is a budget kill, or an exit, exits 2 under QT4 | new rows | the attribution refusal reduced to a presence check: the new rows |
| QT6 | `TestCorpus`, `TestCreateThenGrade`, `TestRejudgeControls`, `TestEveryCaseAssembles`, `TestFixtureKinds`, `TestChangedFormRejected`; evidence `TestMacOSRealCorpus_QH1_QH2_QE9_QE19` | citations | the form digest check skipped: `TestChangedFormRejected` |

**GR15 rules** (QH10, QH11, QH12, QH13, QH15, QH16, QH18, QH20, QH22, QH23) each have the `macos_evidence` entry the table names.

**Clauses with no proof and no bullet.** If a clause above still has neither once the build is done, it goes to the owner, not quietly to a limit. Two are known now:
- QH21's statement that the code-signing kill is a limit;
- QP14's four named limits, which `CASES.md` states only in prose.

The generic bullet covers QP14. The build reports what is left of QH21.

## The carried guard

`internal/importguard/pr16_safety_test.go`'s builder guard also flags:
- an identifier `ProductionBuilder` or `BuildDarwinSource` in a test file of package `confine`, or in any file that dot-imports `confine`;
- a positional `Dependencies` literal, or a `Builder` key on any composite literal.

Each form has a control row. The placeholder iteration of `TestPR16BuilderCallSite` asserts that `BIN` is absent.

## Evidence

- **macOS run 1:** the full suite once, with `-p 1` and `-tags necessity_test,macos_evidence`, on the final commit. `-skip '^TestParityReplay$'` leaves out PR15b's full parity replay, which ran at #33 and which PR16b does not touch.
- **macOS run 2:** the macOS mode with 25 repeats.
- Both logs' SHA-256 values go in the pull request.
