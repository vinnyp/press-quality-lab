# Design note: PR16b, the corpus's macOS mode and the ledger

**Plan group:** `docs/plans/2026-11-24-2115-feat-grade-command-plan.md` PR16, second of two pull requests. **Unit:** U35.

This note is the ledger note the slice d end-to-end note, `docs/plans/2026-11-28-phase3-pr16-slice-d-end-to-end-design-note.md`, asks PR16b to open with. That note's PR16b half holds here, with what PR16a (#34) built. Its review is logged in `docs/agent-reviews/2026-11-28-phase3-pr16b-ledger-note-reviews.md`.

## What PR16b makes true

- `case-069` and `case-070` pass the corpus's macOS mode 25 times out of 25 on the released build (KTD6, KTD18), and leave `pending.txt`.
- KTD22's unmapped list holds only slice e's rules: QE1, QE4, QE5, QE16, QE17, QE19 and QT2.
- The builder guard carried from #34 covers a bare-name call inside package `confine`, and a dot import.

## The macOS mode

- **Repeats.** The repeat count goes from 1 to 25 for each real case off `pending.txt`. A repeat that is not evaluated fails (KTD18). The first repeat's time is reported.
- **The pending list's rule** replaces PR16a's per-case expectations:
  - every real case off the list passes;
  - every real case on it must not pass, and must end as `real_evidence_darwin_test.go`'s own table predicts. The scripted predictions record the real cases only as "excluded", so they cannot serve. The table holds one row, `case-143`: exit 70, with QE4 on standard error;
  - a control row shows that a pending real case that passes fails the run, so `case-143`'s ratchet stays.
- **`pending.txt`** loses `case-069` and `case-070`.
- **The scripted runner.** `runner_test.go`'s literal of all real-verifier cases stays the three. `realPending`, which today requires every real case to stay pending, becomes "the real cases on the list are exactly `{case-143}`", and its control row in `controls_test.go` changes with it.

## Proof forms

- **A `test` proof** builds on Linux, untagged or with `scripted`. A `_darwin_test.go` file is neither.
- **A `macos_evidence` proof** may also carry `necessity_test`. The macOS run then passes `-tags necessity_test,macos_evidence` for those files. A run with only `macos_evidence` skips them.
- **A citation** is the rule id in the proof's first body comment line, or for evidence in its name, doc comment or a `t.Run` name. Citations missing from that place are moved there.

## The rules

Each row names the proof and a mutation the build runs, and the test it must fail. The research's runs are in the review log. A mutation that no test caught becomes a new row, written to fail first.

| Rule | Proof | Work | Mutation, and the test that fails |
|---|---|---|---|
| QA1 | a new `grade` test: a seeded store file with distinctive bytes, a fake source returning other stdout; the record's streams are the run's bytes, not the store's. QA1 is not a GR15 rule, so it takes no evidence entry | new test | read the store's bytes into `observed`: the new test |
| QA6 | `TestComputationEnds`, `TestComputationParserAndDepth`, `TestSystemExecutableAbsent` | none | non-zero exits accepted: `TestComputationEnds`; both 1 MiB guards removed: `TestComputationParserAndDepth/PastLimit` |
| QA7 | `TestRunbookStopping`, `TestRunbookStops`, `TestRoundABookCleanup`, `TestDestructiveRunbookScope`, `TestServingSpecs` (each step's own budget), `TestOverridesDoNotStopRunbook` | a reorder row, if the reorder mutation is caught by none | stop condition disabled: `TestRunbookStopping` |
| QE8 | `TestTargets`, `TestEvidenceFieldsAndOrder`, `TestPR10TargetSize` | none | the `#N` suffix threshold: `TestTargets` |
| QE10 | `TestBounds`, `TestPR10StreamObjects`; evidence `TestMacOSHugeOutputDrain` | none | the 4 MiB prefix comparison (`record.go`'s second, not the all-digest one, which no record within QS11's check count reaches): `TestBounds` |
| QH4 | a new untagged `TestLauncherStart`: `SandboxExec` is `/usr/bin/sandbox-exec`, and both profiles' arguments end with the launcher's fixed form. Evidence `TestMacOSCoreSession` | new test, citation | a relative `sandbox-exec`: the new test |
| QH5 | `TestMarkerProtocol`, `TestNewMarker` | citations | `HasPrefix` to `Contains`: `TestMarkerProtocol` |
| QH6 | `TestInvocationConfinement`, `TestExit71Attribution`, `TestRoundAControlsFromProbe`; evidence `TestMacOSNecessityPrestart` | a row that a markerless probe leaves the control suite unrun. "Never runs the program by another route" means never outside the confinement, not never again: a second check sharing the key is served by the same confined route, as parity showed. It is proved by `TestLauncherStart`, which pins every start to the absolute `sandbox-exec` with the launcher's fixed form | run the suite after a markerless probe: the new row |
| QH10 | `TestSealedProfile`; evidence `TestMacOSSelfTestPrograms` | citations | the default deny's kill removed: `TestSealedProfile` |
| QH11 | `TestPathParameters`; evidence `TestMacOSNecessity` | citation | a path spliced into the profile text: `TestPathParameters` |
| QH12 | `TestInvocationEnvironment`, `TestPR16ResolverComputation`; evidence `TestMacOSEnvironmentDescriptorProbe` | a row that `EmptyHome`'s `.pql-tmp` is empty | `PATH` extended: `TestInvocationEnvironment` |
| QH13 | `TestLaunchPlan`; evidence `TestMacOSEnvironmentDescriptorProbe` and `TestMacOSCoreSession` (a new session with no terminal through the real `Start`) | an evidence row for stdin `/dev/null`, and the `TestMacOSCoreSession` citation | no new session: `TestLaunchPlan` |
| QH15 | `TestSealedProfile`; evidence `TestMacOSAllowances` | citation | an extra service on the log line: `TestSealedProfile` |
| QH16 | `TestComputationProfileRules`, `TestSealedProfile`; evidence `TestMacOSComputationOperations` | citation on `TestSealedProfile` | `process-fork` removed: `TestComputationProfileRules` |
| QH18 | `TestComputationProfileRules`, `TestSealedProfile`; evidence `TestMacOSComputationGroupEnd` | citation on `TestSealedProfile` | `setpgid` allowed: `TestComputationProfileRules` |
| QH19 | `limit`, with the route the whole `CASES.md` line: `- QH19: a child that leaves its process group is beyond what the engine observes, so no recording can show it.` Evidence `TestMacOSComputationSurvivorIsolation`, for its "stays inside the computation's confinement" | citation | none: a stated limit |
| QH20 | `TestComputationProfileRules`, `TestSealedProfile` (which also catches an allowance not spelled `(allow network`); evidence `TestMacOSComputationOperations` | citation on `TestSealedProfile` | `network-outbound` allowed: `TestComputationProfileRules` |
| QH21 | `TestAttributionRawTable` (its marker, SIGKILL and exit-detail-0 rows are the code-signing limit's witness), `TestExitDetail`; evidence: the `ESRCH` registration row moved into a `macos_evidence` file | citation; a seam on the two `kevent` calls, as `TestPollRetriesEINTR` has for poll, and a deterministic `EINTR` row through it | memory-or-signing narrowed: `TestAttributionRawTable`; the retry removed: the seam row |
| QH22 | `TestAttributionRawTable`; evidence `TestMacOSNecessityPrestart` | citations | the marker guard widened: `TestAttributionRawTable` |
| QH23 | `TestEndGroupWaitsForMember`, for the sweep's and the grade end's group kill; evidence `TestMacOSComputationGroupEnd`, for the group end when each invocation ends (`killGroup` and `endGroup` in `confine/process_darwin.go`) | citation on the evidence test | the sweep's group kill removed: `TestEndGroupWaitsForMember`; `killGroup`'s kill made a no-op: `TestMacOSComputationGroupEnd` |
| QH24 | `TestKnownFastWithin`, `TestBudgetControl`; evidence `TestMacOSKnownFastControl` | none | the two-second bound widened: `TestKnownFastWithin` |
| QH28 | `TestSourceReadDecisionOracle`, which witnesses both sentences at the decision level; evidence `TestSourceHarnessRead` | an evidence row: a zero-byte read at the file's end, under real confinement, moves the access time and is a proved read | the control guard disabled: `TestSourceReadDecisionOracle` |
| QO3 | `TestOtherInvocationEnds`, `TestNextActionsSealed` | citation on the second | the kill reason changed: `TestOtherInvocationEnds` |
| QP6 | `TestStoreProbeRules`, `TestHomeSnapshots` | a plan row: a `safe` command with `writes: true` gets no store key | the content comparison dropped: `TestHomeSnapshots` |
| QP8 | `TestStoreProbeRules`, `TestStoreTargetExclusions` | rows with an empty side file then a later changed file | the empty side file's `continue` made a return: the new rows |
| QP12 | `TestLeakScan`, `TestPlantedCombination`; evidence `TestSourceLeakScan` | a stdout-leak row | the stdout scan removed: the new row |
| QP13 | `TestScanLiteralBounds`, `TestStreamScanBounds`, `TestPlantedPrecedence` | rows for one file past 16 MiB, a stream canary ending at 1 MiB + 1, and a cut stream | each bound +1, and `cut` dropped: the new rows |
| QP14 | `limit`, with the route the whole `CASES.md` line: `- QP14: each limit it states is something the engine cannot observe, so no recording can show it.` | none | none: a stated limit |
| QS6 | `TestMayServe`, `TestPlantedInvocationBudget`, `TestAcceptedExitCodes`, `TestDeclarationClauses` | none | the serve brake disabled: `TestMayServe` |
| QS9 | `TestSeedResolvedPaths`, `TestFileContentRules`, `TestDeclarationClauses`, `TestPR8FileRules` | none | the `.pql-tmp` guard disabled: `TestSeedResolvedPaths` |
| QT1 | `TestReleasedTestFlags`, `TestScriptedIncompleteFlags` | citations to the first line | the released build accepting `--behaviour`: `TestReleasedTestFlags` |
| QT3 | `TestCorpusProjection`, `TestMissingInvocation`, and a new scripted row that the scripted source's controls name the system and come from the host | new row | `SystemNamed` false on the scripted source: the new row |
| QT4 | `TestHostOverrides`, `TestInputRefusals`, and new rows: a kill-attribution entry naming a key whose first confined run is a budget kill, or an exit, exits 2 under QT4 | new rows | the attribution refusal reduced to a presence check: the new rows |
| QT6 | `internal/corpusrunner/runner_test.go`'s `TestCorpus`, `TestCreateThenGrade`, `TestRejudgeControls`, `TestEveryCaseAssembles`, `TestFixtureKinds`, `TestChangedFormRejected`, and `internal/collectionkit/cases_test.go`'s `TestCorpusTwinChains` and `TestCorpusOrderTags` for `twin`, `covers` and `invocations`; evidence `TestMacOSRealCorpus_QH1_QH2_QE9_QE19` | citations | the form digest check skipped: `TestChangedFormRejected` |

**GR15 rules** (QH10, QH11, QH12, QH13, QH15, QH16, QH18, QH20, QH22, QH23) each have the `macos_evidence` entry the table names.

**Clauses with no proof and no bullet.** If a clause above still has neither once the build is done, it goes to the owner, not quietly to a limit. QP14's four named limits are stated only in `CASES.md`'s prose, and its generic bullet covers them. The build reports any other clause it finds unproved, among them QA1's "under the subject's confinement" and QO3's child-process and bind-or-listen bullets, which the build checks against existing tests.

## The carried guard

`internal/importguard/pr16_safety_test.go`'s builder guard also flags:
- an identifier `ProductionBuilder` or `BuildDarwinSource` in a test file of package `confine`, or in any file that dot-imports `confine`;
- a positional `Dependencies` literal, or a `Builder` key on any composite literal.

Each form has a control row. The placeholder iteration of `TestPR16BuilderCallSite` asserts that `BIN` is absent.

## Evidence

- **macOS run 1:** the full suite once, on the final commit: `GOOS=darwin GOARCH=arm64 go test -p 1 -json -count=1 -timeout 4h -tags necessity_test,macos_evidence -skip '^TestParityReplay$' <the evidence packages>`. It includes `TestMacOSRealCorpus`, with its 25 repeats.
- **macOS run 2:** the full parity replay, `TestParityReplay` with `PQL_PARITY_FORMS=all`, on the same commit. #34 changed the darwin source on the replay's path since #33's replay, so that replay no longer counts, and the ledger names `TestParityReplay` for QT5 (KTD18).
- Both logs' SHA-256 values go in the pull request.
