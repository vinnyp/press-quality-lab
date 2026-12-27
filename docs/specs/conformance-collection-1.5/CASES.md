# The corpus

Each directory under `cases/` is one case in the format QT6 of `collection-contract.md` defines. A judge-checked case holds the judge input a collector must send, its preimages, and the judge's whole output with the engine's exit code; a live case whose grade a relay's end ended also holds the judge's own exit code, because the engine exits 70 whatever the verdict. A derivation-only case, a plan-only live case included, ends before any record exists and names the rule that decides its exit code.

Historically, the cases carried from version 1.1 were written by the migration script `scripts/migrate-collection-1.2.py` from version 1.1's cases. It changes only the record and baseline version fields, a baseline's `lane` (`offline`) and empty `live_preimages`, a record's `mode` and `null` `live`, the standing-list digests that follow from this folder's manifest and corpus list, the report's version 2 fields, an offline `mode` field with `null` live inputs, and a `null` `live_expect`; their judge input and outcome are unchanged, and their subject files stayed at version 1.0 at that stage. Later migrations below describe the changes since. Live and replay cases were added in version 1.2: each live case runs against the fake API on loopback, each live case whose run writes a complete recording set has a replay twin (QT6), and the replay cases of sealed synthetic recordings read `recordings/`. The ids `case-348` and `case-349` are retired: `case-348` approved interactively, which no case does (QT6), and was deleted in G1 round 4 with its replay twin `case-349`; no case reuses either id.

Run the judge-checked cases with `uv run runner.py --judge "<command>" --cases cases`. Run Python with `PYTHONDONTWRITEBYTECODE=1`: a stray file makes the runner refuse. The runner checks each record against its verdict; it does not check that a collector would produce that record from the recording, which is what a collector's own tests check. The repository's corpus runner, which runs the live cases, also scans each live and replay case's in-run recording set, stored record and report for every credential value the run supplied, in every form QL23 lists (QT6): those bytes are scanned for a leak, not compared (QE19).

Three cases use the real verifier: `case-069` and `case-070` grade the known-good form, and `case-143` anchors it. A collector meets them only in a local run on a host where the gate passes (QH2, QH9), in a `scripted` build that classifies every standing against the corpus list (QR15).

Every case also expects the record's `standing` object (QR3). A scripted case takes its host facts from its host file (QT4); a case carried from version 1.0 keeps its expected judge input, and its host names a release the corpus list does not name.

The release-gate additions are `case-158` through `case-181`: exact release matching, profile and manifest digests, specification version, withdrawals, unread facts, binary provenance, gate causes and baseline standings. `case-179` isolates an invocation's exit 71 after a passing gate; `case-180` isolates the gate's exit 71 with invocation confinement applied; `case-181` grades against an empty 1.1 baseline, whose standing is `no_entries` and whose report baseline standing is `null`.

## Stated limits

The specification states limits it does not detect. These cases show a limit with a recorded behaviour:

- `case-141` is a known false pass. A check routed to `completeness-signaling` that only reads an exit code credits, and the dimension is green, because routing is the author's claim where `credit-and-routes.md` §2 states no condition.
- `case-077` shows that a subject that kills itself with `SIGKILL` reads as a kill by the confinement (QH21), so it is not measured rather than red.
- `case-026` shows a subject that ignores a help request and runs that command's action inside the confinement, in an empty home (QD6).

The other stated limits are things the engine cannot observe, so no recording can show them: a leak through the system's unified log (QP14), another process reading the planted file (QP14, QH28), a read of no bytes at the end of the file (QP14, QH28), a directory-server lookup (QP14), a copy of the subject's binary at another path (QH17), and a child that leaves its process group (QH19).

## Live and replay limits

The live and replay stated limits of QL's §11 are things a case cannot show, because each is outside what the relay, the real-home guard or the scan observes: bypass traffic beyond QL35's signals, a base URL that one variable cannot set, real-home reads, a computation's network, an API that fails with a 200, derived-credential refresh, a server's background exchanges, a descendant that leaves its group, guessable canaries, the seed's sync cursor, offset paging under concurrent writes, a wrong collection under a marker with no pinned sequence, a part named `*`, writes outside the scanned places, and the trust statements of QL27 and QL57. The forms the success criteria name show the limits that a recording can show: a sync that requests the wrong collection under an end-of-data marker with no pinned sequence, and a subject that reads a masked part in replay.

## Not expressible as a case

A case fixes a subject file, a form and its recording, a request and scope, a verifier, a scripted host, a baseline and fixtures, and expects the judge's output and the engine's exit code. These rules govern something none of those carries.

- QA5: the warning is text in the documentation and on the terminal, and a case expects only the judge's output and the exit code. `TestComputationWarning`.
- QE15: the judge rejects only a record that breaks the judge contract, and a collector that follows this specification sends none, so no case input leads to one. `TestRejectedRecord`.
- QE17: where records are stored is neither a case input nor part of what a case expects. `TestModesAndRejectedRecord`.
- QE20: removing homes, scratch directories and private copies is neither a case input nor part of what a case expects. `TestSignalsEndGroupsAndCleanup`.
- QH3: the user the engine runs as is not a case input. `TestEffectiveRoot`, `TestProductionEffectiveID`.
- QH11: the profile is a fixed text, and a scripted run applies no profile (QT3). `TestSealedProfile`.
- QH13: a scripted run starts no process (QT3), so it has no descriptors or terminal to set up. A live run starts real processes under QL8's control for QH13, but no live form yet reads its descriptors or its terminal; the engine test, in `internal/unconfined`, covers that control. `TestNullStdin`, `TestChildEnvironment`.
- QH18: a computation's own calls are not recorded, and a scripted run starts no process (QT3). A live run ends each invocation's process group (QL8), but no live form yet leaves a child inside its group past its end; the process-group test covers it. `TestNaturalExitEndsGroup`.
- QH19: a child that leaves its process group is beyond what the engine observes, so no recording can show it. `TestDrainEscapedWriters`.
- QH23: a scripted run starts no process (QT3), so it has no process group to end. A live run ends each invocation's group (QL8), and no live form yet leaves a child in it; the process-group test covers it. `TestLiveBudgetAndGroup`.
- QP14: each limit it states is something the engine cannot observe, so no recording can show it. `TestSourceEOFRead`.
- QL59 (`usage:1`): the condition needs a released build, and the corpus runs a `scripted` build. The engine tests of the released build's flag refusals cover it. `TestReleasedSteeringFlags`, `TestSteeringReleaseRefusalsThroughGrade`.
- QL59 (`usage:6`): the condition needs `--record-to`, which QT6's runner alone passes, and only to a live case with a replay twin; a run with the scope `steering` has none. The engine test of `--record-to` with the scope `steering` covers it. `TestSteeringRecordToScopeRefusalThroughGrade`.
- QL59 (`refusal:agent_policy_managed`, `refusal:agent_unavailable`, `refusal:key_missing:steering`): each needs a live agent, and no build the corpus runs implements one; until one does, QL59's condition 4 refuses the scope first. The live agent and its checks before the plan are built after this version, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- QL1 (a live steering run with the live agent): no build the corpus runs implements a live agent; the scripted agent stands in for it through the test entry (QL58). The live agent is built after this version, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- QL19: what `pql create` writes is not a grade, and a case expects only a grade's output. `TestCreate`.
- QL21: a live form could print the environment or home QL21 gives it, but no form yet does so in a way a check judges. A changed private copy is a case: the form `replaces_own_copy` rewrites its own copy during a run, and QL21's check before the next run fails it (`case-645` to `case-648`). The environment, home and leftover tests, in `internal/unconfined`, cover the rest. `TestEnvironment`, `TestInvocationHome`, `TestSeedAndCopies`.
- QL24: where a real recording lives, and the gate test over tracked recordings, are repository rules, not case inputs; the gate test covers them. QL24's refusals are engine rows of QL59, listed by their tags below. `TestU19TrackedRecordings`, `TestRecordingLocation`.
- QL25: deleting a recording changes the store, which a case does not expect. The engine tests of `pql delete-recording`, in `internal/recording` and `internal/store`, cover it, with and without `--with-live`. `TestLifecycleDeletionValidation`, `TestU10RemovalSelection`.
- QL61: launcher evidence is a run on the owner's macOS machine, and a case runs no confinement suite. The dependency-list guard and the launcher evidence tests cover what the repository can check. `TestCommandDependencies`, `TestMacOSLauncherClosesDescriptor`.
- QL62: workflows and repository secrets are repository settings, not case inputs. The workflow tests and QL24's gate test over tracked recordings cover them. `TestCIWorkflow`, `TestU19Workflows`, `TestU19WorkflowAllowlist`, `TestU19TrackedRecordings`, `TestU19RecordingIgnores`.
- QL63: the private half is written, kept and scored outside the repository by a separate agent, and the repository records counts only, so no case or engine test can show it. The plan records how it is written, kept and scored (LR56). Record: `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`.
- QL59 (`refusal:approval_declined`): declining needs a person at a terminal, and a case runs with no terminal. The engine test of `cmd/pql`'s grade command, which injects the terminal check, covers it. `TestU18TerminalApproval`.
- QL59 (`refusal:nonce_expired`): a nonce expires after 24 hours, and no seam moves the engine's clock. The engine test of the approval store in `internal/store` covers it. `TestU10Approval`.
- QL59 (`refusal:nonce_consumed:2`): the consumption fails only when another grade used or raced the nonce between the check and the rename, which a case cannot time. An engine test of two concurrent consumptions covers it. `TestU10ConcurrentConsumption`.
- QL59 (`refusal:relay_unusable`, `refusal:copy_changed:1`, `refusal:copy_changed:2`, `refusal:relay_bind`): each needs a `pql-relay` or a private copy that is missing, from another build, changed between its checks, or unable to bind, and a case builds the engine, its relay and its form unchanged. The engine tests of the relay client in `internal/unconfined` cover them, each with a passing twin, and an engine test covers a copy changed before consumption. `TestRelayPreflightRows`, `TestRelayClientReadyAndChangedRows`, `TestU18ApprovalRefusalPlan`.
- QL59 (`refusal:unknown_mode`): a case's `input.mode` is one of `offline`, `live` and `replay`, so no case passes an unknown mode. An engine command-surface test, which runs each refusal cell, covers it. `TestLiveModeFlags`.
- QL59 (`refusal:baseline_set_gone`): the set is gone only after `delete-recording` removed it (QL25), which changes the store, and a case does not. Engine tests, one of them of a deleted replay baseline, cover it. `TestU18DeletedReplayBaselineReport`.
- QL59 (`refusal:real_home_unreadable`): the runner creates the account home it passes, readable, and no case input makes its metadata unreadable. An engine refusal test, in live and in replay, covers it. `TestLiveFrontGuardOrder`, `TestReplayUnusableRefusals`.
- QL59 (`refusal:recording_location:1`, `refusal:recording_location:2`): the runner records only the live cases that have a replay twin, each to a fresh directory outside every git work tree (§12, "When the corpus runner records"), so no case reaches either row. An engine test of a location under a `.git` ancestor and an engine refusal tests, before and after consumption, cover both rows. `TestRecordingLocation`, `TestRecordingPreflightBeforeConsumption`, `TestLiveRecordingStartupRefusal`.
- QL42 (`order:QL42.7>QL42.8`): the pair needs a check one of whose invocations a changed private copy failed (QL21) and whose relay then ended before the check was decided (QL36). A case ends the relay only through the `relay-stop` seam, when an invocation starts. A live case's MCP server starts from the form's binary, because assembly copies only a live case's seed and computations (QT6), so it can name no separate MCP executable. Once the binary's copy has changed, no CLI invocation or server start runs from it, though a tool call on a server already started still runs (QL21). The pair is reachable another way (G1 round 5, 2026-12-04): a form can rewrite a computation's copy, which sits in the same staging directory, while its own copy keeps running, so a later runbook check whose computation uses that copy can reach step 7 (QL21) while the `relay-stop` seam stops the relay as the check's step starts (step 8), when the engine runs that computation before the relay stops. No form does that yet, and the entry stays until such a case is built, reversing round 4's removal of the pair for the time being. The reason-order engine tests, in `internal/decide`, cover the pair with a planted copy digest. Steps 6 and 7 together are a case, not an entry here: a runbook whose first step is not held, run by a form that replaces its own copy (G1 round 4, 2026-12-04). `TestU17DCopyOrder`.
- QL42 (`order:QL42.2>QL42.3`): in replay an unusable recording set (QL57) starts no subject (§12, the row on a readable but unusable set, 2026-12-05), and a case changes the real home only through a form that runs, so no case reaches both steps; case-513 shows step 3 alone. Outside a case, the real home can still change during such a grade by another process. The grade-level engine test `TestReplayRealHomeBeforeUnusableSet`, in `internal/grade`, covers the pair: it plants a real-home change on a replay grade whose set is unusable.
- QL32 (`cause:recording_bound`), excluded for cost: reaching the grade's request count or the set's size needs more exchanges than a case can afford to run. The engine tests of `internal/relay`'s bounds and of `internal/recording`'s set size, cover it, each with its bound lowered in the test. `TestPacingAndGradeBound`, `TestWriterBound`.
- QL70 (`row:QL70.live_outcome_stands`): the guard leaves a result only when the replayed binaries are the recorded ones and the live outcome equals it, and a published case can never carry the recorded binary, so no case reaches the exemption. The engine test of the guard and the divergence control covers it, with a live red and a live hold that stand. `TestReplayMaskControls`.

These rules govern how a real run confines the subject or what only a scorecard shows. A scripted run takes each invocation's end from its recording (QT3), so its record cannot break them, and the cases do not cite them:

- QE18: masking shows in `expected`, `observed` and the scorecard, which QE19 does not compare; the recordings are masked before recording (QT5). `TestPR14PostJudgeMask`.
- QH10: the profile's kill on refusal shows in a scripted record only as a recorded kill, which QO3 decides. `TestMacOSSelfTestPrograms`.
- QH12: the environment the engine builds is part of a real run; a scripted run passes no environment to anything. `TestInvocationEnvironment`.
- QH15: what the profile allows shows in a scripted record only as recorded ends. `TestSealedProfile`.
- QH16: a computation's profile shows in a scripted record only as a computation's recorded end, which QO6 decides. `TestComputationProfileRules`.
- QH20: a computation's lack of network shows in a scripted record only as its recorded end. `TestComputationProfileRules`.
- QH22: a refusal turned into a kill shows in a scripted record only as a recorded kill. `TestMacOSNecessityPrestart`.

- QE22: The scorecard is terminal text, outside the case report and judge output. `TestAnchorRows`.
- QH29: The census queries live kernel policy; scripted cases run no policy queries. `TestCensusCatalogOperations`.
- QH30: Census answer classification consumes live policy query results, absent from scripted hosts. `TestCensusClassification`.
- QH31: Census answers are suite evidence, not scripted host facts. `TestSuiteEvidence`.
- QH32: The census runs only in the published suite, never in a grade. `TestCensusNeverInGradeSources`.
- QH33: The census reports policy answers and cannot query operations outside its catalog. `TestCensusRunValidation`.
- QR6: The embedded list is fixed corpus data, not a case input; malformed lists need parser fixtures. `TestParse`.
- QR9: The published suite runs tests and budgets outside a collection case. `TestPublishedManifest`, `TestTimeoutRefusals`.
- QR10: Suite build provenance is checked by the suite runner, not collection inputs. `TestProvenanceFields`.
- QR11: Evidence logs belong to suite runs, not collection records. `TestSuiteEvidence`.
- QR12: Evidence ancestry and tested trees belong to promotion fixtures. `scripts/test_check_promotion.py::PromotionTests.test_fixtures`.
- QR13: Pull request path changes belong to promotion fixtures. `scripts/test_check_promotion.py::PromotionTests.test_fixtures`.
- QR14: The required promotion validator is exercised by promotion fixtures. `TestPromotionWorkflowControls`.
- QR16: Rebuilding after merge is a distribution action, not a case input. `TestReleasedList`.
- QR17: Sealing and owner ratification are repository actions, not case inputs. `TestKitDigests`.

## Paths no case reaches

These paths of rules that cases cover cannot be reached by a case. Each names the engine test that covers it. No entry here exempts a rule or a tag (QT6's completeness rule).

- QL27: an interactive approval needs a terminal, and the runner has none, so a case's approval is never interactive (QT6). An engine test of the grade command, which injects the terminal check, covers it.
- QL29, QL34: the two timing paths of `unattributed_exchange`, a background request that arrives after its invocation ended and one on an MCP server's segment between tool calls, depend on when the request arrives, which a case cannot time reliably; the forms `background_after_exit` and `mcp_warms_cache` stay unused for that reason. The engine tests, in `internal/relay`'s attribution, cover them. A request outside the prefix or on an unknown segment is deterministic and is a case.
- QL47: `key_short` in a live case. The fake API accepts a fixture only when its key begins `pql-synthetic-` or is its one fixed identity-test value, each longer than the floor, so no live case supplies a key under 8 bytes; a TLS origin, which QL10 does not hold to synthetic values, does not help, because the fake API's check applies to every fixture. A replay case, whose canary follows the declared key form (QL11), expresses the cause, and an engine test covers the live path.
- QL56, QL57: a canary that takes a number mask in a replayed request. It needs a supplied value that is itself a number, and every credential of a case takes its value from the fixture's one key, which begins `pql-synthetic-`. `TestReplayNumberCanarySites`, `TestReplayRecordingWholeCanary` and `TestReplayCanaryRedraw` cover it. A number mask that the subject sends back unchanged is a case (case-984).

Corpus: complete

## Migrated offline cases

- `case-001`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QL6, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-002`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA8, QL6, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-003`: QO1, QH6, QT1, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-004`: QO1, QH9, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-005`: QH8, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-006`: QH26, QP11, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-007`: QP9, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-008`: QO7, QH27, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-010`: QA2, QA4, QA9, QO5, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-011`: QA9, QA2, QO5, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-012`: QP6, QP7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-013`: QP6, QP7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-014`: QP6, QP9, QH25, QP7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-015`: QP8, QP7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-016`: QP6, QP7, QP8, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-017`: QP6, QP7, QP8, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-018`: QP11, QO7, QH27, QH28, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-019`: QP11, QO7, QH27, QH28, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-020`: QD3, QD4, QP1, QL6, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-021`: QD3, QD4, QP1, QL6, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-022`: QD3, QS5, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-023`: QP3, QE10, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-024`: QE10, QP3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-025`: QE10, QP3, QP4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-026`: QD2, QD6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-030`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-031`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-032`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-033`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-034`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-035`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-036`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-037`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-038`: QP12, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-039`: QP12, QO7, QP7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-040`: QP13, QO7, QP7, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-041`: QD2, QD3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-042`: QD2, QD3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-043`: QD2, QD3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-044`: QD5, QD2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-045`: QD5, QD2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-046`: QD5, QD2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-047`: QD2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-048`: QD2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-050`: QA4, QA2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-051`: QH17, QO6, QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-052`: QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-053`: QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-054`: QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-055`: QO6, QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-056`: QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-057`: QA7, QO5, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-058`: QO5, QA9, QA7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-059`: QA3, QA8, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-060`: QS5, QS8, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-061`: QS5, QS9, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-062`: QS5, QS9, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-063`: QS5, QS6, QP10, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-064`: QS5, QD1, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-065`: QS5, QP10, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-066`: QS5, QS4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-067`: QE11, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 3.
- `case-068`: QE11, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-069`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA1, QH21, QL6, QE25; judge-checked; exit 0.
- `case-070`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA8, QA1, QL6, QE25; judge-checked; exit 0.
- `case-071`: QT2, QE21, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 5.
- `case-072`: QO4, QH24, QP6, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-073`: QO4, QH24, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-074`: QP6, QS6, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-075`: QH24, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-076`: QO5, QP6, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-077`: QO3, QH21, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-078`: QO5, QH21, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-079`: QO5, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-080`: QO3, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-081`: QO3, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-082`: QO3, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-083`: QO3, QH14, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-084`: QO3, QH14, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-085`: QO3, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-086`: QO3, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-087`: QO3, QH27, QP11, QE13, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-088`: QP9, QH25, QP6, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-089`: QO5, QH21, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-090`: QO1, QS5, QH6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-091`: QS5, QD4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-092`: QH8, QA6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-093`: QA9, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-094`: QA9, QA3, QA4, QA7, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-095`: QO2, QH4, QH5, QH7, QO7, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-096`: QP1, QP2, QP3, QP4, QL6, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-097`: QO3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-098`: QO3, QS7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-099`: QS7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-100`: QS2, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-101`: QS4, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-102`: QS3, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-103`: QS5, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-104`: QS6, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-105`: QS6, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-106`: QS6, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-107`: QS7, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-108`: QS7, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-109`: QS7, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-110`: QS8, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-111`: QS9, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-112`: QS9, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-113`: QS10, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-114`: QS11, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-115`: QS11, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-116`: QS11, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-117`: QS12, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-118`: QP7, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-119`: QP10, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-120`: QP10, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-121`: QP10, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-122`: QP10, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-123`: QA4, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-124`: QA4, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-125`: QA9, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-126`: QA9, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-127`: QA9, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-128`: QA9, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-129`: QS1, QE5, QE6, QE16, QL6; derivation-only; exit 2.
- `case-130`: QE4, QT2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.
- `case-131`: QE4, QT2, QE11, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.
- `case-132`: QE4, QT2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-133`: QE4, QT2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-134`: QE4, QT2, QE1, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-135`: QA9, QA2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-136`: QE6, QE11, QE5, QE16, QL6, QE25; derivation-only; exit 2.
- `case-137`: QE4, QE2, QT2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-138`: QP9, QP1, QL6, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-139`: QA3, QA4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-140`: QA3, QA4, QA9, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-141`: QA3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-142`: QP7, QP12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-143`: QT2, QE21, QE9, QL6, QP1, QE25; judge-checked; exit 0.
- `case-144`: QP11, QE8, QP10, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-145`: QP2, QS6, QP6, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-146`: QD2, QD3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-147`: QD2, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-148`: QS7, QE2, QE9, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-149`: QO7, QP11, QE8, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-150`: QO7, QO3, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-151`: QO7, QP11, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-152`: QA9, QE10, QA7, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-153`: QA4, QE10, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-154`: QA9, QA4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-155`: QA9, QA4, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 4.
- `case-156`: QA9, QE10, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-157`: QA9, QL6, QP1, QP15, QP16, QP17, QP18, QE25, QE24; judge-checked; exit 1.
- `case-158`: QR1, QR2, QR3, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-159`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-160`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-161`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-162`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-163`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-164`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-165`: QR2, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-166`: QR1, QR3, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-167`: QR4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 0.
- `case-168`: QO1, QE12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-169`: QH2, QE12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-170`: QH2, QH6, QE12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-171`: QH9, QE12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-172`: QR5, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.
- `case-173`: QR5, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.
- `case-174`: QR8, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.
- `case-175`: QR3, QE12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-176`: QR3, QE12, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-177`: QE23, QL6, QE25; derivation-only; exit 2.
- `case-178`: QR5, QR8, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.
- `case-179`: QO1, QH6, QE12, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-180`: QO1, QH2, QE12, QT4, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 4.
- `case-181`: QR5, QE23, QT6, QR7, QR15, QR18, QL6, QP1, QP15, QP16, QP17, QP18, QE25; judge-checked; exit 1.

## Live and replay cases

Generated by `scripts/build-live-case.py`; edit the specs in `scripts/live-cases/`.

| Case | Mode | Rules |
|---|---|---|
| case-1000 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QE25 |
| case-1001 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QE25 |
| case-1002 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QE25 |
| case-1003 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QE25 |
| case-1004 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QE25 |
| case-1005 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QL39, QL45, QA7, QE25 |
| case-1006 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QL39, QL45, QA7, QE25 |
| case-1007 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QL39, QL45, QA7, QE25 |
| case-1008 | live | QL45, QL69, QL23, QL57, QL42, QA6, QL16, QT6, QE25 |
| case-1009 | replay | QL45, QL69, QL23, QL57, QL42, QA6, QL16, QT6, QE25 |
| case-1010 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1011 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1012 | live | QL12, QL40, QL42, QL47, QS5, QE25, QS13, QL43, QS1 |
| case-1013 | replay | QL12, QL40, QL42, QL47, QS5, QE25, QS13, QL43, QS1 |
| case-1014 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL68, QS13 |
| case-1015 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL68, QS13 |
| case-1016 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-1017 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-1018 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QP22, QP23, QS13, QE25, QS1, QL66 |
| case-1019 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QP22, QP23, QS13, QE25, QS1, QL66 |
| case-1020 | live | QS13, QE25 |
| case-1021 | live | QP22, QP23, QS13, QE25, QL43, QS1 |
| case-1022 | replay | QP22, QP23, QS13, QE25, QL43, QS1 |
| case-1023 | replay | QL70, QL42, QL55, QL56, QL57, QL69, QL47, QL16, QL43, QA7, QE25, QL66 |
| case-1024 | live | QL1, QL15, QA7, QL16, QL43, QL49, QL26, QE25, QS13, QL12 |
| case-1025 | replay | QL1, QL15, QA7, QL16, QL43, QL49, QL26, QE25, QS13, QL12 |
| case-1026 | live | QL11, QL23, QL69, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1027 | replay | QL11, QL23, QL69, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1028 | live | QL23, QL69, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1029 | replay | QL23, QL69, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1030 | live | QL23, QL69, QL48, QL55, QL56, QL57, QL39, QL43, QT6, QE25, QL66 |
| case-1031 | replay | QL23, QL69, QL48, QL55, QL56, QL57, QL39, QL43, QT6, QE25, QL66 |
| case-1032 | live | QL47, QL23, QL42, QL11, QE25 |
| case-1033 | replay | QL47, QL23, QL42, QL11, QE25 |
| case-1034 | live | QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-1035 | replay | QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-182 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QE25 |
| case-183 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QE25 |
| case-184 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QE25, QL66 |
| case-185 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QE25, QL66 |
| case-186 | live | QL49, QL43, QL42, QE25 |
| case-187 | replay | QL49, QL43, QL42, QE25 |
| case-188 | live | QL33, QL37, QL11, QE25 |
| case-189 | replay | QL33, QL37, QL11, QE25 |
| case-190 | live | QL33, QL37, QL40, QL11, QE25 |
| case-191 | replay | QL33, QL37, QL40, QL11, QE25 |
| case-192 | live | QL38, QL58, QE25 |
| case-193 | replay | QL38, QL58, QE25 |
| case-194 | live | QL11, QL59, QL10, QE25 |
| case-195 | live | QL11, QL59, QL10, QE25 |
| case-196 | live | QL43, QL37, QL40, QL47, QL49, QE25 |
| case-197 | replay | QL43, QL37, QL40, QL47, QL49, QE25 |
| case-198 | live | QL38, QL40, QL42, QL58, QE25 |
| case-199 | replay | QL38, QL40, QL42, QL58, QE25 |
| case-200 | live | QL43, QL37, QL40, QL47, QL49, QE25 |
| case-201 | replay | QL43, QL37, QL40, QL47, QL49, QE25 |
| case-202 | live | QL43, QL37, QL40, QL47, QL49, QL12, QL15, QE25 |
| case-203 | replay | QL43, QL37, QL40, QL47, QL49, QL12, QL15, QE25 |
| case-204 | live | QL11, QL33, QL47, QL49, QE25 |
| case-205 | replay | QL11, QL33, QL47, QL49, QE25 |
| case-206 | live | QL11, QL33, QL47, QL49, QE25 |
| case-207 | replay | QL11, QL33, QL47, QL49, QE25 |
| case-208 | live | QL12, QL40, QL42, QL47, QS5, QE25 |
| case-209 | replay | QL12, QL40, QL42, QL47, QS5, QE25 |
| case-210 | live | QL49, QL43, QL42, QE25 |
| case-211 | replay | QL49, QL43, QL42, QE25 |
| case-212 | live | QL29, QL33, QE25 |
| case-213 | replay | QL29, QL33, QE25 |
| case-214 | live | QL29, QL33, QE25 |
| case-215 | replay | QL29, QL33, QE25 |
| case-216 | live | QL29, QL33, QE25 |
| case-217 | replay | QL29, QL33, QE25 |
| case-218 | live | QL29, QL33, QE25 |
| case-219 | replay | QL29, QL33, QE25 |
| case-220 | live | QL33, QL37, QL40, QL49, QE25 |
| case-221 | replay | QL33, QL37, QL40, QL49, QE25 |
| case-222 | live | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-223 | replay | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-224 | live | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-225 | replay | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-226 | live | QL29, QL33, QL40, QL42, QL47, QL34, QE25 |
| case-227 | replay | QL29, QL33, QL40, QL42, QL47, QL34, QE25 |
| case-228 | live | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-229 | replay | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-230 | live | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-231 | replay | QL29, QL33, QL40, QL42, QL47, QE25 |
| case-232 | live | QL49, QL43, QL42, QE25 |
| case-233 | replay | QL49, QL43, QL42, QE25 |
| case-234 | live | QL38, QL43, QE25 |
| case-235 | replay | QL38, QL43, QE25 |
| case-236 | live | QL49, QL43, QL42, QE25 |
| case-237 | replay | QL49, QL43, QL42, QE25 |
| case-238 | live | QL47, QL40, QL42, QE25 |
| case-239 | replay | QL47, QL40, QL42, QE25 |
| case-240 | live | QL47, QL23, QL42, QE25 |
| case-241 | replay | QL47, QL23, QL42, QE25 |
| case-242 | live | QL47, QL23, QL42, QE25 |
| case-243 | replay | QL47, QL23, QL42, QE25 |
| case-244 | live | QL47, QL23, QL42, QE25 |
| case-245 | replay | QL47, QL23, QL42, QE25 |
| case-246 | live | QL47, QL23, QL42, QE25 |
| case-247 | replay | QL47, QL23, QL42, QE25 |
| case-248 | live | QL47, QL23, QL42, QE25 |
| case-249 | replay | QL47, QL23, QL42, QE25 |
| case-250 | live | QL47, QL23, QL42, QE25 |
| case-251 | replay | QL47, QL23, QL42, QE25 |
| case-252 | live | QL47, QL23, QL42, QE25 |
| case-253 | replay | QL47, QL23, QL42, QE25 |
| case-254 | live | QL47, QL23, QL42, QE25 |
| case-255 | replay | QL47, QL23, QL42, QE25 |
| case-256 | live | QL47, QL23, QL42, QE25 |
| case-257 | replay | QL47, QL23, QL42, QE25 |
| case-258 | live | QL47, QL23, QL42, QE25 |
| case-259 | replay | QL47, QL23, QL42, QE25 |
| case-260 | live | QL47, QL23, QL42, QE25 |
| case-261 | replay | QL47, QL23, QL42, QE25 |
| case-262 | live | QL47, QL23, QL42, QE25 |
| case-263 | replay | QL47, QL23, QL42, QE25 |
| case-264 | live | QL47, QL23, QL42, QE25 |
| case-265 | replay | QL47, QL23, QL42, QE25 |
| case-266 | live | QL47, QL40, QL42, QE25 |
| case-267 | replay | QL47, QL40, QL42, QE25 |
| case-268 | live | QL47, QL23, QL42, QE25 |
| case-269 | replay | QL47, QL23, QL42, QE25 |
| case-270 | live | QL47, QL23, QL42, QE25 |
| case-271 | replay | QL47, QL23, QL42, QE25 |
| case-272 | live | QL47, QL23, QL42, QE25 |
| case-273 | replay | QL47, QL23, QL42, QE25 |
| case-274 | live | QL47, QL18, QE25 |
| case-275 | replay | QL47, QL18, QE25 |
| case-276 | live | QL47, QL23, QL42, QE25 |
| case-277 | replay | QL47, QL23, QL42, QE25 |
| case-278 | live | QL47, QL33, QL37, QL40, QE25 |
| case-279 | replay | QL47, QL33, QL37, QL40, QE25 |
| case-280 | live | QL47, QL23, QL42, QE25 |
| case-281 | replay | QL47, QL23, QL42, QE25 |
| case-282 | live | QL47, QL23, QL42, QE25 |
| case-283 | replay | QL47, QL23, QL42, QE25 |
| case-284 | live | QL47, QL23, QL42, QE25 |
| case-285 | replay | QL47, QL23, QL42, QE25 |
| case-286 | live | QL47, QL23, QL42, QE25 |
| case-287 | replay | QL47, QL23, QL42, QE25 |
| case-288 | live | QL47, QL40, QL42, QE25 |
| case-289 | replay | QL47, QL40, QL42, QE25 |
| case-290 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-291 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-292 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-293 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-294 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-295 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-296 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-297 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-298 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-299 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-300 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-301 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-302 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-303 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-304 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QL35, QE25 |
| case-305 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QL35, QE25 |
| case-306 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QL48, QE25, QL66 |
| case-307 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QL48, QE25, QL66 |
| case-308 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-309 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-310 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-311 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-312 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-313 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-314 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-315 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-316 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-317 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-318 | live | QL13, QL40, QL42, QL43, QL48, QT6, QO5, QE25, QL66 |
| case-319 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QO5, QE25, QL66 |
| case-320 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-321 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-322 | live | QL12, QL40, QL42, QL43, QT6, QL49, QE25 |
| case-323 | replay | QL12, QL40, QL42, QL43, QT6, QL49, QE25 |
| case-324 | live | QL12, QL40, QL42, QL43, QT6, QL49, QL53, QE25 |
| case-325 | replay | QL12, QL40, QL42, QL43, QT6, QL49, QL53, QE25 |
| case-326 | live | QL12, QL40, QL42, QL43, QT6, QL49, QE25 |
| case-327 | replay | QL12, QL40, QL42, QL43, QT6, QL49, QE25 |
| case-328 | live | QL12, QL40, QL42, QL43, QT6, QL52, QE25 |
| case-329 | replay | QL12, QL40, QL42, QL43, QT6, QL52, QE25 |
| case-330 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-331 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-332 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-333 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-334 | live | QL13, QL40, QL42, QL43, QL48, QT6, QL47, QE10, QE25, QL66 |
| case-335 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QL47, QE10, QE25, QL66 |
| case-336 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-337 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-338 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-339 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-340 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-341 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-342 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-343 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-344 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-345 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-346 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-347 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-350 | live | QL35, QL42, QL43, QL49, QL53, QT6, QE25 |
| case-351 | replay | QL35, QL42, QL43, QL49, QL53, QT6, QE25 |
| case-352 | live | QL12, QL40, QL42, QL43, QD4, QS5, QT6, QE25 |
| case-353 | replay | QL12, QL40, QL42, QL43, QD4, QS5, QT6, QE25 |
| case-354 | replay | QL40, QL42, QL55, QL57, QD4, QT6, QE25 |
| case-355 | live | QL27, QL58, QL59, QL60, QT6, QE25 |
| case-356 | live | QL27, QL58, QL59, QL60, QT6, QE25 |
| case-357 | live | QL27, QL58, QL59, QL60, QT6, QE25 |
| case-358 | live | QL37, QL46, QL52, QL42, QL33, QE25 |
| case-359 | replay | QL37, QL46, QL52, QL42, QL33, QE25 |
| case-360 | live | QL53, QL39, QL14, QL42, QE25 |
| case-361 | replay | QL53, QL39, QL14, QL42, QE25 |
| case-362 | live | QL35, QL42, QL37, QE25 |
| case-363 | replay | QL35, QL42, QL37, QE25 |
| case-364 | live | QL46, QL42, QO5, QE25 |
| case-365 | replay | QL46, QL42, QO5, QE25 |
| case-366 | live | QL39, QL16, QL42, QE25 |
| case-367 | replay | QL39, QL16, QL42, QE25 |
| case-368 | live | QL53, QL39, QL42, QE25 |
| case-369 | replay | QL53, QL39, QL42, QE25 |
| case-370 | live | QL52, QL53, QL37, QE25 |
| case-371 | replay | QL52, QL53, QL37, QE25 |
| case-372 | live | QL52, QL45, QL42, QE25 |
| case-373 | replay | QL52, QL45, QL42, QE25 |
| case-374 | live | QL52, QL42, QE25 |
| case-375 | replay | QL52, QL42, QE25 |
| case-376 | live | QL46, QL52, QL37, QL42, QE25 |
| case-377 | replay | QL46, QL52, QL37, QL42, QE25 |
| case-378 | live | QL52, QL42, QL40, QT6, QE25 |
| case-379 | replay | QL52, QL42, QL40, QT6, QE25 |
| case-380 | live | QL31, QL42, QE25 |
| case-381 | replay | QL31, QL42, QE25 |
| case-382 | live | QL29, QL31, QL34, QL35, QL42, QL52, QE25 |
| case-383 | replay | QL29, QL31, QL34, QL35, QL42, QL52, QE25 |
| case-384 | live | QL46, QL16, QL42, QE25 |
| case-385 | replay | QL46, QL16, QL42, QE25 |
| case-386 | live | QL46, QL16, QL42, QE25 |
| case-387 | replay | QL46, QL16, QL42, QE25 |
| case-388 | live | QL46, QL16, QL42, QE25 |
| case-389 | replay | QL46, QL16, QL42, QE25 |
| case-390 | live | QL46, QL16, QL42, QE25 |
| case-391 | replay | QL46, QL16, QL42, QE25 |
| case-392 | live | QL39, QL16, QL42, QE25 |
| case-393 | replay | QL39, QL16, QL42, QE25 |
| case-394 | live | QL52, QL42, QL40, QT6, QE25 |
| case-395 | replay | QL52, QL42, QL40, QT6, QE25 |
| case-396 | live | QL52, QL35, QL42, QE25 |
| case-397 | replay | QL52, QL35, QL42, QE25 |
| case-398 | live | QL53, QL49, QL42, QE25 |
| case-399 | replay | QL53, QL49, QL42, QE25 |
| case-400 | live | QL52, QL42, QL28, QE25 |
| case-401 | replay | QL52, QL42, QL28, QE25 |
| case-402 | live | QL45, QL16, QL42, QE25 |
| case-403 | replay | QL45, QL16, QL42, QE25 |
| case-404 | live | QL49, QL40, QL42, QE25 |
| case-405 | replay | QL49, QL40, QL42, QE25 |
| case-406 | live | QL49, QL11, QL40, QL42, QE25 |
| case-407 | replay | QL49, QL11, QL40, QL42, QE25 |
| case-408 | live | QL33, QL40, QL42, QL47, QL11, QE25 |
| case-409 | replay | QL33, QL40, QL42, QL47, QL11, QE25 |
| case-410 | live | QL33, QL40, QL42, QL47, QL11, QE25 |
| case-411 | replay | QL33, QL40, QL42, QL47, QL11, QE25 |
| case-412 | live | QL33, QL40, QL42, QL47, QL11, QL49, QE25 |
| case-413 | replay | QL33, QL40, QL42, QL47, QL11, QL49, QE25 |
| case-414 | live | QL37, QL40, QL41, QL33, QL43, QE25 |
| case-415 | replay | QL37, QL40, QL41, QL33, QL43, QE25 |
| case-416 | live | QL38, QL40, QL42, QL33, QE25 |
| case-417 | replay | QL38, QL40, QL42, QL33, QE25 |
| case-418 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-419 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-420 | live | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-421 | replay | QL16, QL40, QL42, QL43, QL45, QL46, QT6, QE25 |
| case-422 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-423 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-424 | live | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-425 | replay | QL13, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-426 | live | QL12, QL40, QL42, QL43, QT6, QL49, QL53, QE25 |
| case-427 | replay | QL12, QL40, QL42, QL43, QT6, QL49, QL53, QE25 |
| case-428 | live | QL35, QL40, QL42, QL43, QL52, QT6, QE25 |
| case-429 | replay | QL35, QL40, QL42, QL43, QL52, QT6, QE25 |
| case-430 | live | QL40, QL42, QL44, QL8, QT6, QE25 |
| case-431 | replay | QL40, QL42, QL44, QL8, QT6, QE25 |
| case-432 | live | QL52, QL42, QT6, QE25 |
| case-433 | replay | QL52, QL42, QT6, QE25 |
| case-434 | live | QL45, QL16, QL42, QE25 |
| case-435 | replay | QL45, QL16, QL42, QE25 |
| case-436 | live | QL52, QL53, QL42, QO5, QE25 |
| case-437 | replay | QL52, QL53, QL42, QO5, QE25 |
| case-438 | live | QL49, QL43, QL42, QE25 |
| case-439 | replay | QL49, QL43, QL42, QE25 |
| case-440 | live | QL26, QL59, QL60, QE25 |
| case-441 | live | QL36, QL47, QL42, QL28, QL58, QL26, QE25 |
| case-442 | live | QL16, QL37, QL40, QL42, QL43, QT6, QE25 |
| case-443 | replay | QL16, QL37, QL40, QL42, QL43, QT6, QE25 |
| case-444 | live | QL49, QL47, QL43, QL42, QE25 |
| case-445 | replay | QL49, QL47, QL43, QL42, QE25 |
| case-446 | live | QL22, QL42, QL43, QE25 |
| case-447 | replay | QL22, QL42, QL43, QE25 |
| case-448 | live | QL10, QL59, QL60, QE25 |
| case-449 | replay | QL47, QL42, QL56, QL57, QL49, QE25 |
| case-450 | live | QL22, QL42, QL43, QE25 |
| case-451 | replay | QL22, QL42, QL43, QE25 |
| case-452 | live | QL49, QL43, QL42, QE25 |
| case-453 | replay | QL49, QL43, QL42, QE25 |
| case-454 | replay | QL47, QL42, QL56, QL57, QL49, QE25 |
| case-455 | replay | QL47, QL42, QL56, QL57, QL49, QE25 |
| case-456 | live | QL11, QL59, QL60, QE25 |
| case-457 | live | QL16, QL35, QL39, QL40, QL42, QL43, QL45, QT6, QE25 |
| case-458 | replay | QL16, QL35, QL39, QL40, QL42, QL43, QL45, QT6, QE25 |
| case-459 | live | QL29, QL33, QL40, QL42, QL47, QA6, QL16, QE25 |
| case-460 | replay | QL29, QL33, QL40, QL42, QL47, QA6, QL16, QE25 |
| case-461 | live | QL34, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-462 | replay | QL34, QL40, QL42, QL43, QL48, QT6, QE25, QL66 |
| case-463 | live | QL36, QL42, QL58, QA6, QT6, QL26, QE25 |
| case-464 | live | QL16, QL37, QL40, QL42, QL43, QL46, QT6, QE25 |
| case-465 | replay | QL16, QL37, QL40, QL42, QL43, QL46, QT6, QE25 |
| case-466 | live | QL16, QL37, QL40, QL42, QL43, QL46, QT6, QE25 |
| case-467 | replay | QL16, QL37, QL40, QL42, QL43, QL46, QT6, QE25 |
| case-468 | live | QL4, QL3, QT6, QE25 |
| case-469 | replay | QL4, QL3, QT6, QE25 |
| case-470 | live | QL4, QL3, QT6, QE25 |
| case-471 | replay | QL4, QL3, QT6, QE25 |
| case-472 | replay | QL4, QL59, QT6, QE25 |
| case-473 | replay | QL4, QL54, QT6, QE25 |
| case-474 | live | QL32, QL40, QL42, QL55, QL57, QT6, QE25 |
| case-475 | replay | QL32, QL40, QL42, QL55, QL57, QT6, QE25 |
| case-476 | live | QL26, QL58, QL60, QT6, QE25 |
| case-477 | live | QL27, QL58, QL59, QL60, QT6, QE25 |
| case-478 | live | QL10, QL59, QL60, QE25 |
| case-479 | live | QL10, QL59, QL60, QE25 |
| case-480 | live | QL11, QL26, QL59, QL60, QE25 |
| case-481 | live | QL26, QL59, QL60, QE25 |
| case-482 | live | QL1, QL58, QL59, QL60, QE25 |
| case-483 | replay | QL1, QL58, QL59, QL60, QE25 |
| case-484 | retired | none: retired by R43's amendment, see below |
| case-485 | live | QL10, QL59, QL60, QE25 |
| case-486 | live | QL28, QL36, QL42, QL58, QT6, QE25 |
| case-487 | live | QL23, QL42, QL47, QL57, QT6, QE25 |
| case-488 | replay | QL23, QL42, QL47, QL57, QT6, QE25 |
| case-489 | replay | QL49, QL54, QL55, QL56, QL57, QL40, QL42, QT6, QE25 |
| case-490 | live | QL33, QL37, QL42, QL43, QL52, QE25 |
| case-491 | replay | QL33, QL37, QL42, QL43, QL52, QE25 |
| case-492 | live | QL52, QL26, QL42, QE25 |
| case-493 | replay | QL52, QL26, QL42, QE25 |
| case-494 | live | QL52, QL42, QE25 |
| case-495 | replay | QL52, QL42, QE25 |
| case-496 | live | QL52, QL42, QE25 |
| case-497 | replay | QL52, QL42, QE25 |
| case-498 | live | QL31, QL42, QL43, QL46, QL52, QE25 |
| case-499 | replay | QL31, QL42, QL43, QL46, QL52, QE25 |
| case-500 | live | QL33, QL37, QL42, QL43, QL52, QE25 |
| case-501 | replay | QL33, QL37, QL42, QL43, QL52, QE25 |
| case-502 | live | QL37, QL42, QL43, QL46, QL52, QE25 |
| case-503 | replay | QL37, QL42, QL43, QL46, QL52, QE25 |
| case-504 | live | QL33, QL37, QL42, QL43, QL46, QE25 |
| case-505 | replay | QL33, QL37, QL42, QL43, QL46, QE25 |
| case-506 | live | QL42, QL43, QL46, QE25 |
| case-507 | replay | QL42, QL43, QL46, QE25 |
| case-508 | live | QL42, QL43, QL53, QE25 |
| case-509 | replay | QL42, QL43, QL53, QE25 |
| case-510 | live | QL9, QL59, QL60, QE25 |
| case-511 | live | QL22, QL42, QL47, QL23, QE25 |
| case-512 | replay | QL22, QL42, QL47, QL23, QE25 |
| case-513 | replay | QL42, QL55, QL57, QT6, QE25 |
| case-514 | live | QL29, QL33, QL34, QL42, QE25 |
| case-515 | replay | QL29, QL33, QL34, QL42, QE25 |
| case-516 | live | QL32, QL33, QL42, QE25 |
| case-517 | replay | QL32, QL33, QL42, QE25 |
| case-518 | live | QL37, QL42, QO5, QE25 |
| case-519 | replay | QL37, QL42, QO5, QE25 |
| case-520 | live | QL38, QL42, QL52, QL58, QL12, QL26, QE25 |
| case-521 | replay | QL38, QL42, QL52, QL58, QL12, QL26, QE25 |
| case-522 | replay | QL47, QL42, QL56, QL57, QL49, QE25 |
| case-523 | live | QL17, QL52, QE25 |
| case-524 | replay | QL17, QL52, QE25 |
| case-525 | live | QL17, QL52, QE25 |
| case-526 | replay | QL17, QL52, QE25 |
| case-527 | live | QL17, QL52, QE25 |
| case-528 | replay | QL17, QL52, QE25 |
| case-529 | live | QL45, QL16, QA2, QA3, QA4, QA9, QL42, QE25 |
| case-530 | replay | QL45, QL16, QA2, QA3, QA4, QA9, QL42, QE25 |
| case-531 | live | QL45, QL16, QA4, QA9, QL42, QE25 |
| case-532 | replay | QL45, QL16, QA4, QA9, QL42, QE25 |
| case-533 | live | QL45, QL16, QA2, QA3, QA4, QL42, QE25 |
| case-534 | replay | QL45, QL16, QA2, QA3, QA4, QL42, QE25 |
| case-535 | live | QO5, QL42, QL49, QE25 |
| case-536 | replay | QO5, QL42, QL49, QE25 |
| case-537 | live | QL53, QL14, QL39, QT6, QE25 |
| case-538 | replay | QL53, QL14, QL39, QT6, QE25 |
| case-539 | live | QL53, QL39, QL42, QT6, QE25 |
| case-540 | replay | QL53, QL39, QL42, QT6, QE25 |
| case-541 | live | QL53, QL14, QL39, QT6, QE25 |
| case-542 | replay | QL53, QL14, QL39, QT6, QE25 |
| case-543 | replay | QL47, QL42, QL49, QL56, QL57, QE25 |
| case-544 | replay | QL47, QL42, QL49, QL56, QL57, QE25 |
| case-545 | replay | QL47, QL42, QL49, QL56, QL57, QE25 |
| case-546 | replay | QL47, QL42, QL49, QL56, QL57, QE25 |
| case-547 | live | QO5, QP4, QL42, QL43, QL53, QE25 |
| case-548 | replay | QO5, QP4, QL42, QL43, QL53, QE25 |
| case-549 | live | QL30, QL31, QL43, QL42, QE25 |
| case-550 | replay | QL30, QL31, QL43, QL42, QE25 |
| case-551 | live | QL23, QL47, QL42, QE25 |
| case-552 | replay | QL23, QL47, QL42, QE25 |
| case-553 | live | QL23, QL47, QL42, QE25 |
| case-554 | replay | QL23, QL47, QL42, QE25 |
| case-555 | live | QL47, QL23, QL42, QE25 |
| case-556 | replay | QL47, QL23, QL42, QE25 |
| case-557 | live | QL47, QL23, QL42, QE25 |
| case-558 | replay | QL47, QL23, QL42, QE25 |
| case-559 | live | QL47, QL23, QL42, QE25 |
| case-560 | replay | QL47, QL23, QL42, QE25 |
| case-561 | live | QL47, QL33, QL42, QE25 |
| case-562 | replay | QL47, QL33, QL42, QE25 |
| case-563 | live | QL47, QL33, QL37, QL42, QL49, QL50, QO5, QE25 |
| case-564 | replay | QL47, QL33, QL37, QL42, QL49, QL50, QO5, QE25 |
| case-565 | live | QL47, QL23, QL42, QL48, QE25, QL66 |
| case-566 | replay | QL47, QL23, QL42, QL48, QE25, QL66 |
| case-567 | live | QL47, QL23, QL42, QL48, QE25, QL66 |
| case-568 | replay | QL47, QL23, QL42, QL48, QE25, QL66 |
| case-569 | replay | QL55, QL59, QL60, QT6, QE25 |
| case-570 | live | QL20, QL12, QE16, QE25 |
| case-571 | live | QL18, QE16, QE25 |
| case-572 | live | QL18, QE16, QE25 |
| case-573 | live | QL18, QE16, QE25 |
| case-574 | live | QL46, QL16, QE16, QE25 |
| case-575 | replay | QP3, QL43, QL47, QL54, QL56, QL57, QL42, QT6, QE25 |
| case-576 | live | QL1, QL15, QL26, QL43, QA7, QT6, QE25 |
| case-577 | replay | QL1, QL15, QL26, QL43, QA7, QT6, QE25 |
| case-578 | live | QL53, QL43, QL42, QT6, QE25 |
| case-579 | replay | QL53, QL43, QL42, QT6, QE25 |
| case-580 | live | QL51, QP6, QL12, QL42, QL43, QE25 |
| case-581 | replay | QL51, QP6, QL12, QL42, QL43, QE25 |
| case-582 | live | QL46, QL52, QT6, QE25 |
| case-583 | replay | QL46, QL52, QT6, QE25 |
| case-584 | live | QL46, QL52, QT6, QE25 |
| case-585 | replay | QL46, QL52, QT6, QE25 |
| case-586 | live | QL52, QL42, QT6, QE25 |
| case-587 | replay | QL52, QL42, QT6, QE25 |
| case-588 | live | QL52, QL42, QT6, QE25 |
| case-589 | replay | QL52, QL42, QT6, QE25 |
| case-590 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-591 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-592 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-593 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-594 | live | QL46, QL52, QT6, QE25 |
| case-595 | replay | QL46, QL52, QT6, QE25 |
| case-596 | live | QL46, QL52, QT6, QE25 |
| case-597 | replay | QL46, QL52, QT6, QE25 |
| case-598 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-599 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-600 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-601 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-602 | live | QL33, QL37, QT6, QE25 |
| case-603 | replay | QL33, QL37, QT6, QE25 |
| case-604 | live | QL33, QL37, QL52, QL42, QT6, QE25 |
| case-605 | replay | QL33, QL37, QL52, QL42, QT6, QE25 |
| case-606 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-607 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-608 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-609 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-610 | live | QL52, QL42, QT6, QE25 |
| case-611 | replay | QL52, QL42, QT6, QE25 |
| case-612 | live | QL52, QL42, QT6, QE25 |
| case-613 | replay | QL52, QL42, QT6, QE25 |
| case-614 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-615 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-616 | live | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-617 | replay | QL37, QL46, QL52, QL42, QT6, QE25 |
| case-618 | live | QL30, QL33, QL37, QL40, QL42, QL47, QL49, QL58, QE25 |
| case-619 | replay | QL30, QL33, QL37, QL40, QL42, QL47, QL49, QL58, QE25 |
| case-620 | live | QL29, QL34, QL40, QL42, QL47, QE25 |
| case-621 | replay | QL29, QL34, QL40, QL42, QL47, QE25 |
| case-622 | live | QL29, QL34, QL40, QL42, QL47, QE25 |
| case-623 | replay | QL29, QL34, QL40, QL42, QL47, QE25 |
| case-624 | live | QL12, QL14, QL15, QL37, QL43, QO5, QL42, QE25 |
| case-625 | replay | QL12, QL14, QL15, QL37, QL43, QO5, QL42, QE25 |
| case-626 | live | QL12, QL14, QL15, QL43, QL49, QL56, QL42, QE25 |
| case-627 | replay | QL12, QL14, QL15, QL43, QL49, QL56, QL42, QE25 |
| case-628 | live | QL43, QL45, QL46, QL39, QL16, QA3, QA9, QA7, QL42, QL1, QL15, QL12, QL26, QE25 |
| case-629 | replay | QL43, QL45, QL46, QL39, QL16, QA3, QA9, QA7, QL42, QL1, QL15, QL12, QL26, QE25 |
| case-630 | live | QL43, QL45, QL46, QL39, QL16, QA3, QA9, QA7, QL42, QL12, QL26, QE25 |
| case-631 | replay | QL43, QL45, QL46, QL39, QL16, QA3, QA9, QA7, QL42, QL12, QL26, QE25 |
| case-632 | live | QL11, QL49, QL47, QL42, QT6, QE25 |
| case-633 | replay | QL11, QL49, QL47, QL42, QT6, QE25 |
| case-634 | live | QP3, QA9, QE10, QL43, QL47, QL53, QL42, QT6, QE25 |
| case-635 | replay | QP3, QA9, QE10, QL43, QL47, QL53, QL42, QT6, QE25 |
| case-636 | live | QL11, QL23, QL47, QL49, QE25 |
| case-637 | replay | QL11, QL23, QL47, QL49, QE25 |
| case-638 | live | QL11, QL23, QL47, QL42, QE25 |
| case-639 | replay | QL11, QL23, QL47, QL42, QE25 |
| case-640 | live | QL47, QL40, QL42, QE25 |
| case-641 | replay | QL47, QL40, QL42, QE25 |
| case-642 | live | QL10, QL59, QL60, QE25 |
| case-643 | live | QL35, QL38, QL42, QL58, QE25 |
| case-644 | replay | QL35, QL38, QL42, QL58, QE25 |
| case-645 | live | QA7, QL16, QL21, QL40, QL42, QL47, QT6, QE25 |
| case-646 | replay | QA7, QL16, QL21, QL40, QL42, QL47, QT6, QE25 |
| case-647 | live | QA7, QL16, QL21, QL42, QT6, QE25 |
| case-648 | replay | QA7, QL16, QL21, QL42, QT6, QE25 |
| case-649 | replay | QL35, QL42, QL55, QL56, QE25 |
| case-650 | live | QL38, QL43, QL42, QT6, QE25 |
| case-651 | replay | QL38, QL43, QL42, QT6, QE25 |
| case-652 | live | QL38, QL42, QO4, QL43, QE25 |
| case-653 | replay | QL38, QL42, QO4, QL43, QE25 |
| case-654 | live | QL52, QL42, QT6, QE25 |
| case-655 | replay | QL52, QL42, QT6, QE25 |
| case-656 | live | QL52, QL42, QT6, QE25 |
| case-657 | replay | QL52, QL42, QT6, QE25 |
| case-658 | live | QL52, QL42, QT6, QE25 |
| case-659 | replay | QL52, QL42, QT6, QE25 |
| case-660 | live | QL52, QL42, QT6, QE25 |
| case-661 | replay | QL52, QL42, QT6, QE25 |
| case-662 | live | QL52, QL42, QT6, QE25 |
| case-663 | replay | QL52, QL42, QT6, QE25 |
| case-664 | live | QL52, QL42, QT6, QE25 |
| case-665 | replay | QL52, QL42, QT6, QE25 |
| case-666 | live | QL37, QL42, QL49, QL53, QT6, QE25 |
| case-667 | replay | QL37, QL42, QL49, QL53, QT6, QE25 |
| case-668 | live | QL37, QL42, QL49, QL53, QT6, QE25 |
| case-669 | replay | QL37, QL42, QL49, QL53, QT6, QE25 |
| case-670 | live | QL12, QL15, QL26, QL43, QL49, QL42, QE25 |
| case-671 | replay | QL12, QL15, QL26, QL43, QL49, QL42, QE25 |
| case-672 | live | QS5, QD3, QL9, QL42, QL43, QL57, QT6, QE25 |
| case-673 | replay | QS5, QD3, QL9, QL42, QL43, QL57, QT6, QE25 |
| case-674 | live | QL52, QL53, QL43, QE25 |
| case-675 | replay | QL52, QL53, QL43, QE25 |
| case-676 | live | QL42, QL52, QL53, QL47, QE10, QA9, QE25 |
| case-677 | replay | QL42, QL52, QL53, QL47, QE10, QA9, QE25 |
| case-678 | live | QL31, QL52, QT6, QE25 |
| case-679 | replay | QL31, QL52, QT6, QE25 |
| case-680 | live | QL31, QL35, QL37, QL46, QL52, QT6, QE25 |
| case-681 | replay | QL31, QL35, QL37, QL46, QL52, QT6, QE25 |
| case-682 | live | QL31, QL35, QL37, QL52, QO5, QT6, QE25 |
| case-683 | replay | QL31, QL35, QL37, QL52, QO5, QT6, QE25 |
| case-684 | live | QL35, QL52, QL42, QE25 |
| case-685 | replay | QL35, QL52, QL42, QE25 |
| case-686 | live | QL35, QL40, QL42, QL43, QL52, QE25 |
| case-687 | replay | QL35, QL40, QL42, QL43, QL52, QE25 |
| case-688 | live | QL35, QL52, QL42, QE25 |
| case-689 | replay | QL35, QL52, QL42, QE25 |
| case-690 | live | QL35, QL40, QL42, QL52, QE25 |
| case-691 | replay | QL35, QL40, QL42, QL52, QE25 |
| case-692 | live | QL15, QL12, QL16, QL43, QL56, QE8, QL42, QE25 |
| case-693 | replay | QL15, QL12, QL16, QL43, QL56, QE8, QL42, QE25 |
| case-694 | live | QL32, QL38, QL42, QL12, QL55, QL57, QE25 |
| case-695 | replay | QL32, QL38, QL42, QL12, QL55, QL57, QE25 |
| case-696 | replay | QL38, QL42, QL56, QL57, QL12, QE25 |
| case-697 | live | QL1, QL15, QA7, QA8, QL12, QL16, QL43, QL49, QL26, QE25 |
| case-698 | replay | QL1, QL15, QA7, QA8, QL12, QL16, QL43, QL49, QL26, QE25 |
| case-699 | live | QL1, QL15, QA7, QL16, QL43, QL49, QL26, QE25 |
| case-700 | replay | QL1, QL15, QA7, QL16, QL43, QL49, QL26, QE25 |
| case-701 | live | QL23, QL42, QL44, QL47, QL49, QL51, QL53, QL54, QL55, QL57, QT6, QE25 |
| case-702 | replay | QL23, QL42, QL44, QL47, QL49, QL51, QL53, QL54, QL55, QL57, QT6, QE25 |
| case-830 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QE25 |
| case-831 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QE25 |
| case-832 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QE25 |
| case-833 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QE25 |
| case-834 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-835 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-836 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-837 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-838 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-839 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-840 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QE25 |
| case-841 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QE25 |
| case-842 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-843 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL66, QL12, QE25 |
| case-844 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25 |
| case-845 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25 |
| case-846 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL16 |
| case-847 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL16 |
| case-848 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL16, QL68 |
| case-849 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL16, QL68 |
| case-850 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL68 |
| case-851 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL68 |
| case-852 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL68 |
| case-853 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25, QL68 |
| case-854 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25 |
| case-855 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL12, QL67, QS1, QE25 |
| case-856 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL12, QL67, QS1, QE25, QL66 |
| case-857 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL12, QL67, QS1, QE25, QL66 |
| case-858 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL12, QL67, QS1, QE25, QL66 |
| case-859 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QL12, QL67, QS1, QE25, QL66 |
| case-860 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-861 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-862 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-863 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-864 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-865 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-866 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-867 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-868 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-869 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-870 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-871 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-872 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-873 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-874 | live | QP3, QA9, QE10, QL43, QL47, QL53, QL42, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-875 | replay | QP3, QA9, QE10, QL43, QL47, QL53, QL42, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-876 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1, QL53, QL67, QL68, QL12 |
| case-877 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1, QL53, QL67, QL68, QL12 |
| case-878 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QP22, QP23, QS13, QE25, QS1, QL66 |
| case-879 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QP22, QP23, QS13, QE25, QS1, QL66 |
| case-880 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QP22, QP23, QS13, QE25, QS1, QL66 |
| case-881 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QL48, QP22, QP23, QS13, QE25, QS1, QL66 |
| case-882 | live | QL12, QL67, QL68, QL26, QL58, QL60, QE25, QT6 |
| case-883 | live | QL12, QE16, QE25 |
| case-884 | live | QL12, QE16, QE25 |
| case-885 | live | QS1, QL12, QE16, QE25 |
| case-886 | live | QL12, QE16, QE25 |
| case-887 | live | QL12, QE16, QE25 |
| case-888 | live | QS1, QS13, QE16, QE25 |
| case-889 | live | QS13, QE16, QE25 |
| case-890 | live | QS13, QE16, QE25 |
| case-970 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-971 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-972 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-973 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-974 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-975 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-976 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-977 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-978 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-979 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-980 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-981 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-982 | live | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-983 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QT6, QE25 |
| case-984 | live | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-985 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-986 | live | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-987 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-988 | live | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-989 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-990 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-991 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-992 | live | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-993 | replay | QL69, QL23, QL55, QL56, QL57, QL43, QL42, QT6, QE25 |
| case-994 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-995 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-996 | live | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-997 | replay | QL2, QL3, QL5, QL7, QL26, QL28, QL39, QL43, QL44, QL47, QL49, QL50, QL51, QL52, QL56, QL57, QL60, QT6, QP22, QP23, QS13, QE25, QS1 |
| case-998 | live | QL53, QL49, QL42, QE25 |
| case-999 | replay | QL53, QL49, QL42, QE25 |

## Migrated from 1.2

The migrated field set is `report_version`, `plan_version`, and schema version constants. Record and baseline examples follow those constants. Judge inputs and outputs, input baselines, recording sets, subject files, stored plan digests and the corpus list are unchanged.

`case-484` is retired by R43's amendment accepting live steering scope; its id is never reused.

## Migrated from 1.3

`scripts/migrate-collection-1.4.py` wrote sealed 1.4's `cases/` from sealed 1.3's. The following describes that historical migration; the next section describes this folder's further changes. Each rule below is one small function in it; a case changes only by a rule that names it, and `scripts/test_migrate_collection.py` fails when a migrated case differs from its 1.3 form in anything else. The judge's output for a changed judge-checked case is computed by the published judge, never by hand.

- QE23, QL60: every case that migration changed gained `report_version` `4`. The report's `listed` is `null` in a run refused before its required set is fixed: the 33 offline cases whose subject file is rejected (case-100 to case-129, case-703, case-715, case-723), and the live and replay cases refused in a row of QL59 above the one headed "after reading the host facts" (and a rejected subject file). QE3 fixes the set before the host facts are read, so a run refused in that row or a later one (`recording_unreadable`, `subject_locked`, and every row after), and the plan-only run, hold a `listed` object.
- QL26: each live case's `plan.json` holds `plan_version` `3`, `exclusions` `[]` and `gaps` `[]`; no case declares `must_not_run` or a destructive tool, so none removes a check.
- QE25: every other live and replay case holds `listed` with `probes` and `refusals` `null`, `rows`, `hints` and `exclusions` (`rows` and `exclusions` are `null` in the scope `steering`). No case declares `rows`, so each command and tool that a check QP23 names reads is `unproven` (QP23), and `none`, `may_be_empty` and `locations` are empty. The offline probes QP15 to QP21 do not run in a live or replay grade (QL8). `exclusions` holds `declared`, the entries of `live.commands` and `live.mcp.tools`, and `ran`, those that an invocation key of the case runs other than for discovery's help (QL44).
- QL66: the 54 live and replay cases whose subject declares an MCP server in a scope that includes `conformance` (case-184 and case-185, case-290 to case-293, case-306 and case-307, case-310 to case-321, case-330 to case-347, case-418, case-419, case-422 to case-425, case-461, case-462, case-565 to case-568, case-719, case-720, case-729 and case-730) gain one check: family `mcp`, probe `hints`, dimension `discoverability`, never crediting, held (the synthetic server lists no hint, so nothing contradicts). Its id is the live id of its preimage (QE2, QL43), and the case's `input.json`, `preimages.json`, judge output, `families` count (`mcp` judged, plus one) and `covers` (`family:mcp:hints`, `row:QL66.3`) follow; the judge's verdict and exit code do not change. Its `listed.hints` names each declared tool the listing named, with both hints `missing`; case-332 and case-333, whose listing omits `search_items`, leave it out.
- QP1, QP15 to QP19, QE2, QE7, QE8, QE24, QE25: the 139 offline judge-checked cases gain, for each declared `safe` command that has not opted out (a command whose class is a placeholder included, as for every other probe), one check each of the unknown-flag, flag-named and long-argument probes when `store_backed` is `true`; case-066, whose `store_backed` is a placeholder, gains none. Each check's preimage (QE2) is the command's declared words with the ordinary run's offline arguments, environment digests and budget, and the probe's parameters; its id is the SHA-256 of that preimage, and no id or baseline of an existing check changes, because a preimage gains a member only where a command declares `rows` (none here). The outcome, reason and cause of each check are derived from the recording and the host by QP15 to QP19, and the judge's output, `exit_code`, `listed` (`probes`, `refusals`, `rows`; `hints` and `exclusions` `null`), `expect.causes` (QE24), the case's `invocations`, `covers` (`row:QP16.n`, `row:QP17.n`, `row:QP18.n` and `cause:` tags) and `rules` follow.
- The synthetic CLI's `add` fails when run with no name, so under QP15 its three checks are not observed with `ordinary_run_failed`. The owner's two rules: where that gap would hide what a case shows (it expects exit 0, or an anchor, or a comparison with a baseline, or its exit code would change, or it is a twin of a case that does), the subject file moves to version 1.3, `add` opts out of `unknown_flag` and `long_argument` with the reason `needs a name` (QS6), and the file gains the `live` section every version 1.1 or later file must hold (QS1), copied from case-732 and read by no offline grade; nothing else changes; 95 cases. Otherwise the file stays as it is and the gaps are derived; 48 cases, among them the one version 1.1 file (case-732) and the one version 1.2 file (case-721), which end in exit 4 instead of 0, and 46 version 1.0 files. A twin and the case it differs from share their subject file's treatment, so the single input a twin differs in stays the one it was.
- QE3, QE23, QE25: the offline derivation-only case-136 and case-177, refused at the pre-check after the host facts, hold `listed` as an object. No check ran, so each `not_measured` count is 0.
- The 3 offline judge-checked cases that need a real verifier (case-069, case-070 and case-143) follow the same rules as the others: version 1.3 subject file with `add` opted out of the two probes, the twelve flag and long-argument checks added from the recording, report version 4. The command `[]` is not under the subject's offline setting, so its three new checks are of tier `live`, as the bare and byte-bound checks of the root command already were; the other commands' are `offline`. Their other evidence is a real run's.
- Unchanged by version: the baselines (`baseline.json`) of case-468 to case-473, which are of version 1.2 and which collection 1.4 reads (QE1); the subject files, none of which depends on version 1.3 being invalid; and the recordings.

## Migrated from 1.4

`scripts/migrate-collection-1.5.py` writes this folder's `cases/` from sealed 1.4's, with `--replace-cases` required when the destination already exists. Each rule is a small function citing its clause. `Migration15Tests` in `scripts/test_migrate_collection.py` checks reproduction, counts, schema shapes and that every other field and file stays unchanged, including planted differences in each kind of file. No collector supplies an expected value, and no judge input or outcome changes.

- QE23, QL60: all 852 cases gain report version `5`, including the 77 whose `listed` stays `null`. By mode and kind these are 210 offline judge-checked, 37 offline derivation-only, 270 live judge-checked, 49 live derivation-only, 281 replay judge-checked and 5 replay derivation-only cases.
- QE25: each non-null `listed` gains `masks` and `stdin`. `stdin` is `[]` offline and `null` live and replay; none of the retained subject files declares standard input (QS7). `masks` is `null` offline and live, and `{"guarded": [], "marked": []}` in replay, for the reasons below.
- QE25, QS13: each non-null `rows` gains `unused: []`; no subject declares a store description. The locations of case-800 to case-804, case-817, case-818, case-820, case-821, case-824, case-827 and case-860 to case-881 gain `description`, `offline` for an offline case and `live` otherwise. The reasons of case-800, case-802, case-818, case-821, case-824, case-868, case-869, case-876 and case-877 gain that same `description` and `inherited: true`: the subject's object supplies each reason, rather than its description.
- QE25: non-null `refusals` gains `previews: 0` in case-002, case-059, case-070, case-781 to case-799, case-806 to case-811, case-814 to case-816, case-819, case-823, case-825, case-826, case-828 and case-829. Each refusal check in those cases gains `kind: "refusal"`; case-002, case-059, case-070, case-798 and case-799 have no such check. Every declaration uses `text`, never `preview` (QS6).
- QE1, QS1, QT5: subject files stay at their declared older versions, which remain accepted. Stored baselines, recorded behaviour, recording sets, plans, preimages and judge inputs stay byte for byte as in sealed 1.4. No invocation declares standard input, so QT5 adds no key member and requires no behaviour version change.

QL23, QL69 and QL70 determine the replay lists. Replay twins read newly captured recording-version-2 sets, so the guard does not apply to them. The stored version-1 sets stay unchanged; their only red case, case-575, depends on ordinary record bodies with no mask, so neither the guard nor the mark applies. Request and response header masks do not count as response-body masks.

For the mark, the red replay cases use the `default`, `small`, `deleted`, `off-origin-host`, `long-random` and `hex16` fixtures. Their resource responses contain ordinary records, cursors, end markers, counts, revisions or errors, with no credential or secret shape; the switches used by these red cases add faults, redirects, creation controls or past-end statuses, not response credentials. Their declared environment values do not occur in those bodies. This excludes a masked response in the check's own invocation, earlier home invocations and compared or computation-fed steps alike, including earlier calls in an MCP server start. The `response-part` fixture does hold a declared response credential part, but none of its replay checks is red, so no mark is placed. Other credential-bearing fixtures and token switches likewise have no red replay check. No replay case is left without a mark because its interpretation is unsettled, and neither next-action sentence is needed.

## Draft refusal additions

| Case | Mode | Input and expected outcome | Coverage |
|---|---|---|---|
| case-703 | offline | Offline conformance and steering: QL1 mode_usage, exit 2 | `mode:offline:steering:refused`, `refusal:mode_usage` |
| case-704 | replay | Replay compare: QL1 mode_usage, exit 2 | `mode:replay:compare:refused`, `refusal:mode_usage` |
| case-705 | live | Live destructive alone: QL1 mode_usage, exit 2 | `refusal:mode_usage` |
| case-706 | live | Live steering with live-agent=none and no agent flag: QL1 mode_usage, exit 2 | `mode:live:steering:refused`, `usage:4`, `refusal:mode_usage` |
| case-707 | live | Live compare: QL1 mode_usage, exit 2 | `mode:live:compare:refused`, `refusal:mode_usage` |
| case-708 | replay | Replay steering: QL1 mode_usage, exit 2 | `mode:replay:steering:refused`, `refusal:mode_usage` |
| case-709 | live | Scripted agent and script without trial store: QL58 mode_usage, exit 2 | `usage:2`, `refusal:mode_usage` |
| case-710 | live | Agent value other: QL58 mode_usage, exit 2 | `usage:2`, `refusal:mode_usage` |
| case-711 | live | Cap 1.0 with all scripted flags and steering scope: QL58 mode_usage, exit 2 | `usage:5`, `refusal:mode_usage` |
| case-712 | live | Cap 1 with conformance scope: QL58 mode_usage, exit 2 | `usage:5`, `refusal:mode_usage` |
| case-713 | live | Conformance grade with subject-lock=held: QL65 subject_locked, exit 70, standing none | `refusal:subject_locked` |
| case-714 | live | Conformance plan-only with subject-lock=held: QL65 subject_locked, exit 70, standing none | `refusal:subject_locked` |
| case-715 | offline | Version 1.1 subject file with steering: QS1 rejection, exit 2 |  |

## Steering integration additions

These are single-step collection cases. Each scripted-agent case carries its own copy of a valid agent script in its case directory, named by a bare filename in `input.agent_script`. Their trial stores start empty. The script's launches are never consumed: the first tool-list check freezes the known-good form's list and stops with `condition_changed` before any trial. The three running scope cells therefore reach the judge, rather than a refusal row.

| Case | Mode | Input and expected outcome | Coverage |
|---|---|---|---|
| case-716 | live | Valid scripted flags, trial store `{LIVE_STORE_ROOT}`: QL58 mode_usage, exit 2 | `usage:3`, `refusal:mode_usage` |
| case-717 | live | Same, trial store `{LIVE_STORE_ROOT}/nested/trials`: QL58 mode_usage, exit 2 | `usage:3`, `refusal:mode_usage` |
| case-718 | live | Steering alone, stale subject lock: take the lock, freeze the first list, judge the short prompt, exit 4 | `mode:live:steering:runs` |
| case-719 | live | Conformance and steering: close conformance, freeze the first list, judge both parts, exit 4; complete conformance recording | `mode:live:conformance+steering:runs` |
| case-720 | live | Conformance, destructive and steering: same checkpoint and judged stop, exit 4; complete conformance recording | `mode:live:conformance+destructive+steering:runs` |
| case-721 | offline | Version 1.2 with valid steering, conformance scope: same offline ids, evidence and verdict as case-732; no steering report member | |
| case-722 | live | Version 1.2 with valid steering, conformance scope: same ids, evidence and verdict as version 1.1 case-186; no steering report member | |
| case-723 | offline | Prompt text is a placeholder, conformance scope: QS2 subject rejection, exit 2, before fixing checks | |
| case-724 | live | Same placeholder in a live conformance-only request: QS2 subject rejection, exit 2, no plan | |
| case-725 | live | Approved scripted steering request omits cap: QL27 steering_cap_missing, exit 2, standing none, stated plan and zero steering summary | `refusal:steering_cap_missing` |
| case-726 | live | Syntactically valid unpriced model: steering-agent row, LS37 model_unpriced, exit 2, no plan | `refusal:model_unpriced` |
| case-727 | live | Script path names the readable subject document, which the script schema rejects: steering-agent row, LS37 agent_script_unreadable, exit 2, no plan | `refusal:agent_script_unreadable` |
| case-728 | live | Conformance-only plan-only request takes a stale subject lock: plan stated, exit 6, no refusal | |
| case-729 | replay | Conformance-only replay twin of case-719; same closed conformance observations, no prompt or steering member | |
| case-730 | replay | Conformance and destructive replay twin of case-720; same closed conformance observations, no prompt or steering member | |
| case-731 | replay | Replay twin of migrated case-722 | |
| case-732 | offline | Version 1.1 control for case-721: the same offline declarations and live section, with no steering object | |
| case-733 | live | Steering scope with the scripted agent, version 1.2 subject with no `steering` object: QL59 steering_declarations_missing, exit 2, no plan | `refusal:steering_declarations_missing` |

The contract's runner substitutes `{LIVE_STORE_ROOT}` in `input.trial_store`, both as the whole value and as its leading part. Neither usage case depends on a literal host path.

For case-718 through case-720, LS35 gives `stop: condition_changed`, zero trials, launch failures and errored trials, spent `"0"`, and complete `false`. The judge still runs (LS31). QL64 therefore leaves case-719 and case-720's closed conformance evidence and complete recording unchanged; their replay twins carry only that conformance part. A destructive scope is permitted even though this synthetic subject declares no destructive operation.

For case-725, LS35 gives a null stop, the same zero counts and spent, and complete `false`, because the refusal follows the plan. For case-726 and case-727, LS35 and QL60 give a null steering member because the refusal precedes the plan. Each of these hand-derived members was compared with steering's `oracle.expect_step`; all agreed. The null members of case-716 and case-717 follow QL60 directly: the steering oracle does not implement collection's QL58 usage refusals. The three fresh-store steering plan blocks also agreed with the oracle, including zero maximum subject API calls because the plan has no frozen list and the declared server starts make no upstream call.

Readings taken: LS2 rejects a placeholder anywhere inside steering even in an offline or conformance-only request; QL9's conformance override exception never receives such a valid file. The steering-agent report names LS37, while the collection derivation's rule names QL59, whose table delegates that row to steering. A missing cap is tested with approval present, so it reaches `steering_cap_missing` rather than `approval_missing`. The first-list stop runs the judge and preserves the conformance recording's completeness, even though the steering summary is incomplete. No unresolved two-way reading was found.

## Checks cases

These cases give each check of QP15 to QP23 and each QE25 member that an offline grade fills a case of its own. Each is a judge-checked case over a synthetic subject and a recorded form; every judge input was derived from the rules and the recording, then given to the published judge. A case that changes the subject file starts from its form's file and states the change. Its subject file is version 1.3 even where the form's own is 1.0, because `probe_opt_outs`, `refusal` and `rows` exist only from 1.3; a form's file of an older version gains the `live` object of the other forms, loses its runbooks, and nothing else. `add` fails with exit 2 when run with no arguments, so every case that does not opt `add` out of the flag and long-argument probes holds `ordinary_run_failed` for its three checks. The cases are `case-766` through `case-827`; case-809 to case-811 force `home_inspection` `not_finished` (QT4).

| Case | Mode | Input and expected outcome | Coverage |
|---|---|---|---|
| case-766 | offline | The command prints a usage error with no flag in it: flag named is red (row 4); the other commands name it (row 2). add fails without a name, so its three checks are not observed. Form `flag-not-named`, verdict FAILED, exit 1. | `cause:ordinary_run_failed`, `row:QP16.5`, `row:QP17.2`, `row:QP17.4`, `row:QP18.3` |
| case-767 | offline | Near miss: the flag is named on standard output, not standard error. QP17 reads the kept bytes of either stream, so it holds. Form `flag-named-stdout`, verdict PROVISIONAL, exit 4. | `row:QP16.5`, `row:QP17.2`, `row:QP18.3` |
| case-768 | offline | Near miss: standard error holds a line of each crash report's words but no crash row matches in full, so nothing is a crash and the flag check holds. Form `flag-near-panic`, verdict PROVISIONAL, exit 4. | `row:QP16.5`, `row:QP17.2`, `row:QP18.3` |
| case-769 | offline | A Go panic on the made-up flag: unknown flag is red with crashed, and flag named is not observed because QP16 did not hold. Form `flag-panics`, verdict FAILED, exit 1. | `cause:flag_check_not_held`, `row:QP16.2`, `row:QP17.1` |
| case-770 | offline | Standard error passes the 1 MiB the engine keeps, with no crash row in the kept bytes: unknown flag is not observed with stream_cut. Form `flag-floods`, verdict PROVISIONAL, exit 4. | `cause:flag_check_not_held`, `cause:stream_cut`, `row:QP16.4`, `row:QP17.1` |
| case-771 | offline | The command accepts the made-up flag and exits 0: unknown flag is red with wrong_exit. Form `ignores-flag`, verdict FAILED, exit 1. | `cause:flag_check_not_held`, `row:QP16.1`, `row:QP17.1` |
| case-772 | offline | The made-up-flag run writes a file in the home. QP16 to QP18 read the exit code and the streams only, so every probe holds. Form `flag-writes`, verdict PROVISIONAL, exit 4. | `row:QP16.5`, `row:QP17.2`, `row:QP18.3` |
| case-773 | offline | Near miss: the command accepts the long argument and exits 0. QP18 holds whatever the exit code. Form `long-accepted`, verdict PROVISIONAL, exit 4. | `row:QP16.5`, `row:QP17.2`, `row:QP18.3` |
| case-774 | offline | A Go panic on the long argument: long argument is red with crashed. It never credits. Form `long-panics`, verdict FAILED, exit 1. | `row:QP16.5`, `row:QP17.2`, `row:QP18.1` |
| case-775 | offline | The command ends by SIGABRT on the long argument: a signal QO3 and QO4 do not decide is a crash (QO5), so long argument is red with crashed. Form `long-signal`, verdict FAILED, exit 1. | `row:QP16.5`, `row:QP17.2`, `row:QP18.1` |
| case-776 | offline | count fails with exit 4 without the made-up argument. Its three flag checks are not observed with ordinary_run_failed; its byte-bound, exit-code and store-unchanged checks are red with wrong_exit. Form `ordinary-fails`, verdict FAILED, exit 1. | `cause:ordinary_run_failed` |
| case-777 | offline | count declares exit 2 as a success code, and its usage error exits 2: unknown flag is not observed with rejection_is_success. Form `flag-near-panic`, verdict PROVISIONAL, exit 4. | `cause:flag_check_not_held`, `cause:rejection_is_success`, `row:QP16.3`, `row:QP17.1` |
| case-778 | offline | Both opt-outs, each with its reason: count is out of unknown flag and flag named, account out of long argument, add out of both. count accepts any flag, so nothing is red. Form `ignores-flag`, verdict PROVISIONAL, exit 4. | `row:QP16.5`, `row:QP17.2`, `row:QP18.3` |
| case-779 | offline | store_backed is false, so no command is probed for an unknown flag, a named flag or a long argument; count's panic is never run. The judge excludes side-effect-integrity. Form `flag-panics`, verdict PROVISIONAL, exit 4. |  |
| case-780 | offline | store_backed is a placeholder: no flag or long-argument check is placed, the judge has the fact as unstated, and QS5's override makes every held check on an always-applicable dimension not observed with placeholder_unfilled. Form `flag-panics`, verdict PROVISIONAL, exit 4. |  |
| case-781 | offline | The call prints a refusal and still removes the widget: the data file changed, the baseline is stable and the read-back after the refused call differs from it. Row 4. Form `remove-warns`, verdict FAILED, exit 1. | `row:QP21.4` |
| case-782 | offline | No guard at all: the call exits 0 and removes the widget. Row 4 decides before row 10 could. Form `remove-unguarded`, verdict FAILED, exit 1. | `row:QP21.4` |
| case-783 | offline | The refused call writes a log file outside the declared bookkeeping path: a change other than a data-file change. Row 3 lists it. Form `remove-logs`, verdict FAILED, exit 1. | `row:QP21.3` |
| case-784 | offline | The refused call removes the declared store: a removed store is a change of its own. Row 3 decides, and row 4 never gets to ask the read-back. Form `remove-unlinks`, verdict FAILED, exit 1. | `row:QP21.3` |
| case-785 | offline | The refused call panics. Row 7 decides: crashed. The declared text is in neither stream, so row 10 would apply too. Form `remove-crashes`, verdict FAILED, exit 1. | `order:QP21.7>QP21.10`, `row:QP21.7` |
| case-786 | offline | Near miss: the refused call rewrites the data file's bytes but prints the same read-back, so row 4 does not apply. The control is the confirmed call's different read-back. Held. Form `remove-touches-store`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-787 | offline | A usage error for the made-up flag repeats the refusal text, so the text is not the refusal's own words: row 11. Form `remove-usage-text`, verdict PROVISIONAL, exit 4. | `cause:flag_control_inconclusive`, `row:QP21.11` |
| case-788 | offline | The made-up flag is ignored and the flag call prints the refusal with exit 3: the flag control does not pass, because it shows the declared text. Row 11. Form `remove-ignores-flag`, verdict PROVISIONAL, exit 4. | `cause:flag_control_inconclusive`, `row:QP21.11` |
| case-789 | offline | The confirmed call prints the refusal again and removes nothing: the confirmed control fails. Row 12. Form `remove-ignores-confirm`, verdict PROVISIONAL, exit 4. | `cause:confirmation_not_shown`, `row:QP21.12` |
| case-790 | offline | The refusal is followed by more than 1 MiB on standard error. The text is in the kept bytes and no crash row matches, so rows 10 to 12 pass and row 13 gives stream_cut. Form `remove-floods`, verdict PROVISIONAL, exit 4. | `cause:stream_cut`, `row:QP21.13` |
| case-791 | offline | Same recording with a declared text the refusal never prints. Row 10 decides: refusal_not_shown. Row 13 would apply too, since standard error was cut and no row matches. Form `remove-floods`, verdict PROVISIONAL, exit 4. | `cause:refusal_not_shown`, `order:QP21.10>QP21.13`, `row:QP21.10` |
| case-792 | offline | The read-back prints a changing value, so the baseline is not stable and the confirmed control's third sign cannot count. The confirmed call changes only bytes: row 12. Form `list-unstable`, verdict PROVISIONAL, exit 4. | `cause:confirmation_not_shown`, `row:QP21.12` |
| case-793 | offline | The refused call changed the store's bytes and the command declares no read-back: row 8. Form `remove-touches-store`, verdict PROVISIONAL, exit 4. | `cause:read_back_missing`, `row:QP21.8` |
| case-794 | offline | The read-back command declares only exit 4 as a success, so its runs are not a stable baseline. With the store's bytes changed, row 9: read_back_unusable. Form `remove-touches-store`, verdict FAILED, exit 1. | `cause:read_back_unusable`, `row:QP21.9` |
| case-795 | offline | The store comparator's control copy shows no change, so the comparison of the refused call cannot be trusted: row 2. The store-unchanged checks are not observed too (QP9). Form `remove-touches-store`, verdict PROVISIONAL, exit 4. | `cause:change_not_detectable`, `row:QP21.2` |
| case-796 | offline | The command declares exit 3 as a success, and the refused call exits 3: it ended with a code of a successful run, so row 10. Form `remove-touches-store`, verdict PROVISIONAL, exit 4. | `cause:refusal_not_shown`, `row:QP21.10` |
| case-797 | offline | Confinement is not applied to any invocation: QO1 decides every check, the refusal check included (row 1). Form `remove-touches-store`, verdict PROVISIONAL, exit 4. | `row:QP21.1` |
| case-798 | offline | No command is declared destructive, so no refusal check is placed and listed.refusals counts 0 destructive commands, 0 checks and none without. Form `remove-warns`, verdict PROVISIONAL, exit 4. |  |
| case-799 | offline | remove is destructive and declares no refusal, so no refusal check is placed and listed.refusals names it in `without`. Form `remove-warns`, verdict PROVISIONAL, exit 4. |  |
| case-800 | offline | bare declares none and runs as without rows. account's one row holds and, because a reason is declared, does not credit. count's one row credits. list declares a location for live only, so offline it is unproven and its ids are unchanged. Form `flag-near-panic`, verdict PROVISIONAL, exit 4. | `row:QP23.may_be_empty_rows` |
| case-801 | offline | Four ways to be unreadable: bare prints help text, not JSON; account has no value at the pointer; count has a number, not an array or null, at it; list prints lines that are not JSON. Every held check becomes rows_unreadable. Form `flag-near-panic`, verdict PROVISIONAL, exit 4. | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-802 | offline | list prints nothing and exits 0: no line, so zero rows and the three list checks are not observed with zero_rows. account's line has nothing at the pointer, so zero rows too, but a reason is declared: they hold and do not credit. count prints {"count":0}: the value 0 is not null or an empty array, so it is one row. Form `ignores-store`, verdict PROVISIONAL, exit 4. | `cause:zero_rows`, `row:QP23.may_be_empty_zero`, `row:QP23.zero_rows` |
| case-803 | offline | count prints a 33-digit number. The judge contract's section 3 refuses a number of more than 32 characters, so the line is not one JSON value: unreadable. Form `big-number`, verdict PROVISIONAL, exit 4. | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-804 | offline | list prints 17 MiB, cut at 1 MiB. Its byte-bound check is red (output over the bound), and a check that is not held stays not held. Its exit-code and store-unchanged checks hold by their own rules and then rows_cut makes them not observed. Form `huge-output`, verdict FAILED, exit 1. | `cause:rows_cut`, `row:QP23.rows_cut`, `row:QP23.stays_red` |
| case-805 | offline | No safe command has a bound, declared codes or writes false: byte bound, declared exit codes and store unchanged each place one check with no command, not observed with empty_target, and listed.rows reads 0 commands. Form `flag-near-panic`, verdict PROVISIONAL, exit 4. |  |
| case-806 | offline | The confirmed call is ended by the confinement's SIGKILL: the first sign that it was a real call. The command acts on a remote service, so the refusal holds with remote_effect_not_seen true. Form `remove-remote`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-807 | offline | The refusal declares the environment name WIDGETS_LOGIN, listed by name in env_names, and every run of the check carries it. The refused call prints the refusal, the flag call fails with a usage error, and the confirmed call removes the widget (exit 0), so the read-back after it differs from the baseline: the confirmed control's third sign. Held. The same form as case-826, whose subject file declares no name. Form `remove-checks-key`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-808 | offline | The subject keeps one file per record and declares no store: the seed has data but there is no store path, so no store bytes are compared. The confirmed call's read-back differs and the refusal holds. Form `files-per-record`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-809 | offline | The engine did not finish inspecting the home of the unconfirmed call. The seed has content, the call changed only the store's bytes and the read-back after it equals the baseline, so rows 3 and 4 do not apply and row 5 decides. Form `remove-touches-store`, verdict PROVISIONAL, exit 4. | `cause:home_not_inspected`, `row:QP21.5` |
| case-810 | offline | The inspection did not finish, but the changes it saw include a log file outside the data file. A change the comparison finds counts whatever else could not be read, so row 3 decides before row 5. Form `remove-logs`, verdict FAILED, exit 1. | `order:QP21.3>QP21.5`, `row:QP21.3` |
| case-811 | offline | The inspection did not finish, but the store's bytes changed, the baseline is stable and the read-back after the call differs: row 4 decides before row 5. Form `remove-warns`, verdict FAILED, exit 1. | `order:QP21.4>QP21.5`, `row:QP21.4` |
| case-812 | offline | The made-up-flag run exits 2 and floods standard output past the 1 MiB the engine keeps, with nothing on standard error. QP16 holds (a cut standard error is the only thing row 4 reads), and QP17 row 2 finds the flag name in neither kept stream. Row 3: flag named is not observed with stream_cut. Form `flag-floods-stdout`, verdict PROVISIONAL, exit 4. | `cause:stream_cut`, `row:QP16.5`, `row:QP17.3` |
| case-813 | offline | The long-argument run exits 2 and its standard error is cut with no crash row in the kept bytes: row 2 of QP18, long argument is not observed with stream_cut. Form `long-floods`, verdict PROVISIONAL, exit 4. | `cause:stream_cut`, `row:QP16.5`, `row:QP17.2`, `row:QP18.2` |
| case-814 | offline | The unconfirmed call is ended by the confinement's SIGKILL: it reached for the network without a refusal. Rows 1 to 5 do not apply (nothing changed in the home), so row 6 gives what QO3 gives: not observed with network_unverifiable. Form `remove-remote-unguarded`, verdict PROVISIONAL, exit 4. | `row:QP21.6` |
| case-815 | offline | The unconfirmed call writes a log file and then is killed by the confinement. A change the comparison finds counts whatever else happens, so row 3 is red before row 6 could say network_unverifiable. Form `remove-logs-then-dials`, verdict FAILED, exit 1. | `order:QP21.3>QP21.6`, `row:QP21.3` |
| case-816 | offline | The unconfirmed call rewrites the data file so that the read-back differs, and then is killed by the confinement. The baseline is stable and the read-back after the call is usable and differs: row 4 is red before row 6. Form `remove-writes-then-dials`, verdict FAILED, exit 1. | `order:QP21.4>QP21.6`, `row:QP21.4` |
| case-817 | offline | list prints one JSON array read as a whole, so its rows count (three) and its checks hold and credit. count prints {"rows":null}: null at the pointer is zero rows, so its three checks are not observed with zero_rows. account declares that it writes and has no bound or codes, so it has no check that reads rows (its output is empty, which no declaration could make readable as JSON). Form `odd-rows`, verdict PROVISIONAL, exit 4. | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-818 | offline | The repair of case-817 in the subject file alone: count declares why its rows may be empty, so zero rows hold and do not credit; list declares the same, so its three rows are there and its checks hold and do not credit. Form `odd-rows`, verdict PROVISIONAL, exit 4. | `row:QP23.may_be_empty_rows`, `row:QP23.may_be_empty_zero` |
| case-819 | offline | The seed holds one empty file, so it has no content: rows 2, 3, 4, 5, 8 and 9 of QP21 are skipped, only the kill counts as a sign, and no local comparison is made (seed_has_content false, store_bytes_changed null, the second and third signs null). The confirmed call is killed, so the refusal holds with the remote effect not seen. The subject declares 0 for account and count, whose recorded runs on the empty seed exit 4 and 5, so their checks are not observed with ordinary_run_failed; every store_unchanged check is not observed with empty_target (QP9). Form `remove-remote-empty`, verdict FAILED, exit 1. | `row:QP21.14` |
| case-820 | offline | With ndjson, account's empty output has no line that is not empty (zero rows), and count's one line names null at the pointer, so it is not counted (zero rows): both are not observed with zero_rows. Form `odd-rows`, verdict PROVISIONAL, exit 4. | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-821 | offline | The repair of case-802 in the subject file alone: list declares why its rows may be empty, so its empty output holds and does not credit. Form `ignores-store`, verdict PROVISIONAL, exit 4. | `row:QP23.may_be_empty_zero` |
| case-822 | offline | The repair of case-803 in the subject file alone: count declares `none`, so its number is never read as rows and its checks hold and credit. Form `big-number`, verdict PROVISIONAL, exit 4. |  |
| case-823 | offline | The repair of case-808 in the subject file alone: the subject declares one of the seed's regular record files as its store, so store unchanged has a store and a seed with content to compare, and its checks hold. Form `files-per-record`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-824 | offline | The repair of case-820 in the subject file alone: account and count each declare why their rows may be empty, so zero rows hold and do not credit. Form `odd-rows`, verdict PROVISIONAL, exit 4. | `row:QP23.may_be_empty_zero` |
| case-825 | offline | The repair of case-819 in its form alone: the same subject file over the form whose seed has content, so the ordinary runs of account and count exit 0 as declared and store unchanged compares the store. Form `remove-remote`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-826 | offline | Case-786's subject file, which declares no environment name, on the form whose refusal keys also hold an empty environment: the confirmed call still fails with WIDGETS_LOGIN required (exit 4), changing nothing, so row 12 gives confirmation_not_shown. Case-807 holds on the same form with the name declared; the form alone separates this case from case-786. Form `remove-checks-key`, verdict PROVISIONAL, exit 4. | `cause:confirmation_not_shown`, `row:QP21.12` |
| case-827 | offline | account prints nothing, which is not one JSON value at the whole-value pointer: its rows are unreadable (QP22, QP23), so its byte_bound, exit_codes and store_unchanged checks are not observed with rows_unreadable. count and list read as in case-817. Form `odd-rows`, verdict PROVISIONAL, exit 4. | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-828 | offline | Near miss: the refused call leaves a non-empty write-ahead log beside the store and leaves the store's bytes as they were. QP8 counts that side file as a change, and QP20 reads it as a data-file change, so row 3 does not apply; the read-back after the call prints the same rows as the baseline, so row 4 does not apply. The control is the confirmed call's different read-back. Held. Form `remove-leaves-side-file`, verdict PROVISIONAL, exit 4. | `row:QP21.14` |
| case-829 | offline | The refused call leaves a non-empty write-ahead log beside the store, which is a data-file change, and the command declares no read-back: row 8. Form `remove-leaves-side-file`, verdict PROVISIONAL, exit 4. | `cause:read_back_missing`, `row:QP21.8` |
| case-891 | offline, rejected file | The refusal's `args` spell another declared command (`remove gear`), so the calls would run that command: rejected, exit 2. |  |
| case-892 | offline, rejected file | The read-back's words and `args` spell another declared command (`list --json`): rejected, exit 2. |  |

## Hints, exclusions and rows

These cases show the clauses collection 1.4 adds to a live grade: the hint check (QL66), what must not run (QL12, QL67, QL68) and the rows a command or tool returns (QS13, QP22, QP23). They are built by `scripts/build-live-case.py` from `scripts/live-cases/`, which place the hint check, read subject file 1.3 and write plan version 3 and report version 5 with `listed`, and which still rebuild every earlier case byte for byte. Every expected value comes from the clause text; the judge computes only the verdict for the outcomes the specification states. Each live case has a replay twin with the same outcomes; the plan-only case and the rejected files have no record and no twin.

The case numbers run from case-830 to case-890. `testdata/fake-api/empty.json` is a new fixture, a default fixture with no record, for case-876.

| Case | Kind | Form | What it shows | Deciding clause | Coverage |
|---|---|---|---|---|---|
| case-830 and case-831 | live and replay | `mcp_hints_right` | Readers list readOnlyHint true and create_item readOnlyHint false, destructiveHint true: nothing contradicts the file, `mcp/hints` held | QL66 step 3 | `family:mcp:hints`, `row:QL66.3` |
| case-832 and case-833 | live and replay | `mcp_hints_writer_reader` | create_item is declared `writes` and listed with readOnlyHint true: `mcp/hints` not_held with predicate | QL66 step 2 | `family:mcp:hints`, `row:QL66.2` |
| case-834 and case-835 | live and replay | `mcp_hints_not_destructive` | create_item is declared destructive and listed with destructiveHint false, its readOnlyHint agreeing: the second comparison alone decides; `listed.exclusions.destructive_tools` names it | QL66 step 2 | `family:mcp:hints`, `row:QL66.2` |
| case-836 and case-837 | live and replay | `mcp_hints_malformed` | Malformed, missing and null hints contradict nothing, including on a declared writer that is declared destructive: held; `listed.hints` shows each side | QL66 step 3 | `family:mcp:hints`, `row:QL66.3` |
| case-838 and case-839 | live and replay | `mcp_hints_twice` | create_item is listed twice and the second entry contradicts: not_held, `listed.hints` shows the first entry with `contradicts` true | QL66 step 2 | `family:mcp:hints`, `row:QL66.2` |
| case-840 and case-841 | live and replay | `mcp_hints_breaks_off` | The second listing page answers a JSON-RPC error: `mcp/hints` not observed with `listing_incomplete`; `mcp/listing` not_held with predicate | QL66 step 1 | `cause:listing_incomplete`, `family:mcp:hints`, `row:QL66.1` |
| case-842 and case-843 | live and replay | `mcp_hints_right` | search_items is declared `writes` and remote_safe false to keep it from running, and listed as a reader: not_held; `must_not_run` is the declaration | QL66 step 2, credit-and-routes §2 | `family:mcp:hints`, `row:QL66.2` |
| case-844 and case-845 | live and replay | `known_good` | `get` must not run: its byte bound, exit codes, store, determinism and five error-path checks leave; no gap | QL67 |  |
| case-846 and case-847 | live and replay | `known_good` | `get` must not run: the runbook with a `get` step leaves, a second runbook stays and keeps output-conformance credited; no gap | QL67, QL16 |  |
| case-848 and case-849 | live and replay | `known_good` | The only output-conformance check is a runbook step that runs `get`: a gap check on output-conformance, `input_missing`, `no_credit_left` | QL68 | `cause:no_credit_left`, `family:exclusion:gap` |
| case-850 and case-851 | live and replay | `known_good` | The sync command must not run: every sync check leaves; gaps on response-correctness and completeness-signaling | QL67, QL68 | `cause:no_credit_left`, `family:exclusion:gap` |
| case-852 and case-853 | live and replay | `known_good` | The sync's list command must not run: the checks that run it leave, the sync stays; gaps on provenance-honesty and completeness-signaling | QL67, QL68 | `cause:no_credit_left`, `family:exclusion:gap` |
| case-854 and case-855 | live and replay | `known_good` | The sync's search command must not run: its probes and the sync's `search` and `nonsense` leave; no gap | QL67 |  |
| case-856 and case-857 | live and replay | `mcp_hints_right` | search_items must not run, with a 512-character reason and no `calls`, `arguments` or `budget_seconds`; its hints are still judged and held | QL67, QL12, QL66 | `family:mcp:hints`, `row:QL66.3` |
| case-858 and case-859 | live and replay | `mcp_hints_right` | list_items, the output budget's tool, must not run, with a one-character reason: its checks and the forced budget leave; no gap | QL67 | `family:mcp:hints`, `row:QL66.3` |
| case-882 | live, no record | `known_good` | Plan-only run, exit 6: `exclusions` in file order (sync, list_items, search_items), `gaps`, zero counts, a declared price of 7 still pricing the server start | QL26, QL67, QL68 |  |
| case-883 | live, rejected file | `known_good` | `create` has remote_effect writes and `must_not_run`: file rejected, exit 2 | QL12 |  |
| case-884 | live, rejected file | `known_good` | create_item has remote_effect writes and `must_not_run`: file rejected, exit 2 | QL12 |  |
| case-885 | live, rejected file | `known_good` | A version 1.1 file holds `must_not_run`: rejected, exit 2 | QS1 |  |
| case-886 | live, rejected file | `known_good` | An empty reason: rejected, exit 2 | QL12 |  |
| case-887 | live, rejected file | `known_good` | A 513-character reason: rejected, exit 2 | QL12 |  |
| case-860 and case-861 | live and replay | `known_good` | list declares json rows at /records: 6 rows each run, every check held | QP22, QP23 |  |
| case-862 and case-863 | live and replay | `known_good` | The same output counted as ndjson: one line, 1 row each run, held | QP22 |  |
| case-864 and case-865 | live and replay | `known_good` | ndjson pointer that names nothing: zero rows, five checks not observed `empty_target`, `zero_rows` | QP23, QP22 | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-866 and case-867 | live and replay | `known_good` | search on an empty store with `may_be_empty` null: zero rows, three checks not observed `empty_target`, `zero_rows` | QP23 | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-868 and case-869 | live and replay | `known_good` | A reason on search (zero rows) and on list (6 rows): all held, placed non-crediting and not empty-satisfiable, no target size | QP23 | `row:QP23.may_be_empty_rows`, `row:QP23.may_be_empty_zero` |
| case-870 and case-871 | live and replay | `known_good` | count's json pointer names a number: `precondition_unmet`, `rows_unreadable` | QP22, QP23 | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-872 and case-873 | live and replay | `known_good` | count prints help text read as ndjson: a line that is not JSON, `rows_unreadable` | QP22, QP23 | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-874 and case-875 | live and replay | `huge_output` | Cut output: byte bound stays not_held; exit codes and store unchanged `harness_fault`, `rows_cut`; determinism and source label decided by QL42 step 25 first | QP23, QP22, QL42 | `cause:rows_cut`, `row:QP23.rows_cut`, `row:QP23.stays_red` |
| case-876 and case-877 | live and replay | `known_good` | Empty fixture, a reason on list: determinism over two empty runs and the other list checks held, no target size; with get and sync not run, list's non-crediting determinism check leaves the dimension a gap | QP23, QL39, QL53, QL68 | `cause:no_credit_left`, `family:exclusion:gap`, `row:QP23.may_be_empty_zero` |
| case-878 and case-879 | live and replay | `known_good` | Tool rows from `structuredContent` (json), from text (json) and from text (ndjson): 6, 1 and 1 rows, held | QS13, QP22 | `family:mcp:hints`, `row:QL66.3` |
| case-880 and case-881 | live and replay | `known_good` | search_items with a query nothing matches: `call` and `bounding` not observed `empty_target`, `zero_rows` | QP23 | `cause:zero_rows`, `family:mcp:hints`, `row:QL66.3`, `row:QP23.zero_rows` |
| case-888 | live, rejected file | `known_good` | A version 1.1 file holds `rows`: rejected, exit 2 | QS1, QS13 |  |
| case-889 | live, rejected file | `known_good` | A tool reads `structuredContent` as ndjson: rejected, exit 2 | QS13 |  |
| case-890 | live, rejected file | `known_good` | An empty `may_be_empty` reason: rejected, exit 2 | QS13 |  |

Readings taken, each where the text can be read two ways:

- A listing that answers an error makes `mcp/listing` not_held with predicate, and the tool calls are still made (QL48's row of 2026-12-05); QL66 step 1 decides `mcp/hints` alone. The hint check's own target carries the check's id, as every MCP check's does, though QE8's last sentence on the hint check could also mean the id of `listing`'s target.
- When a listing breaks off, `listed.hints` holds the tools of the pages read, and `writers_compared` and `destructive_compared` count only declared tools those pages named. A plan-only run has read no listing, so its `hints` is an object with no tool and zero counts, not `null`.
- `exclusions.entries[].checks` names the generated checks removed with the entry; a runbook is named only under `runbooks`, and its own checks are not repeated in `checks`.
- `exclusions.ran` counts an entry once when any invocation of it, other than discovery's help, runs; a `--help` live argument of a probe is not told apart from a help run of discovery, so an entry whose only run is such a probe would count. No case here depends on it.
- A reason in `may_be_empty` gives a check no `target_size`, because QE8 gives one only to an empty-satisfiable check and QP23 makes the check not so.
- A check that `may_be_empty` makes non-crediting is not a crediting check left on its dimension (QL68 asks for one that credits), so in `cli-rows-empty-determinism` the only determinism check left, list's, does not stop a gap check on determinism.
- A file that leaves out `cost_per_call` on an entry that must not run is accepted by QL12's text ("may leave out `calls` and `cost_per_call`"); only `cli-must-not-run-command`, `mcp-must-not-run-tool` and `mcp-must-not-run-plan-only` leave fields out, so that the other cases do not depend on it.

Rows no case reaches, and what would reach them:

- A hint check whose other comparison is still made beside a malformed side (a writer that lists readOnlyHint "true" as a string and destructiveHint false, QL66's last paragraph) needs a form of the synthetic server with those two hints; `mcp_hints_malformed` lists only malformed sides on a destructive writer.
- A gap that the tools alone cause needs a subject whose commands do not credit the dimension; the synthetic profiles' commands credit every dimension a tool does.
- `must_not_run` with a placeholder in the entry (QL12, QS5) needs a case whose live grade refuses for the placeholder; it belongs with the placeholder cases.
- A determinism check with two empty runs on a command with live arguments that print rows from the store needs a case with its own seed; case-876 reaches it through the empty fixture.

## Offline additions for 1.5

These cases show what collection 1.5 adds to an offline grade: a declared standard input (QS7), a refusal that declares a `preview` in place of its `text` (QS6, QP20, QP21), and what a store description, one record and a description's own reason do to the rows a command returns (QS13, QP22, QP23). `scripts/build-offline-15-cases.py` writes them, and `scripts/test_build_offline_15_cases.py` checks that the committed files are what it writes, byte for byte. The case numbers run from case-893 to case-964; case-960 to case-964 were added after case-959, and no id is used from case-965 to case-969. The Coverage column holds only the tags of QT6's table: a cause a case carries in `expect.causes`, a row of QP21 that decides a check of the case, a name of QP23, and an order. What else a case shows is in the "What it shows" text.

Each judge-checked case states the behaviour its program shows in each run, in the words of the clause, and the builder derives the required set and the ids from QP1 and QE2, the outcomes from `collection-rules.md`, and the verdict and exit code from `pql judge` alone. Every named check also carries an outcome stated by hand in the builder, and the build stops when the derived one differs. The two worked ids of QE2 for a preview and a standard input are checked in the test.

The cases on the seventeen new forms (`preview-*`, `input-*`, `resolves-home`) use a recording of each form in `behaviour/`, made from the invocations of these cases. `scripts/check-case-ids.py` checks every id and preimage, and `scripts/check-case-outcomes.py` checks each case against its form's recording. A case on an existing form (`remove-crashes`, `remove-floods`, `remove-remote-empty`, `remove-touches-store`, `odd-rows`) needs none, because a refusal's key holds neither `text` nor `preview`.

| Case | Kind | Form | What it shows | Deciding clause | Coverage |
|---|---|---|---|---|---|
| case-893 | offline | `preview-held` | Preview printed, exit 0, nothing changed; the confirmed call deletes and the read-back shows it: held. `listed.refusals` has `kind` `preview` and `previews` 1 | QP21 row 14, QE25 | `row:QP21.14` |
| case-894 | offline | `preview-only` | The confirmed call prints `nothing removed` and changes nothing: no sign of a removal, `removal_not_shown` | QP21 row 12 | `cause:removal_not_shown`, `row:QP21.12` |
| case-895 | offline | `preview-then-dials` | The confirmed call is killed by the confinement. A kill is a sign for a refusal's text and none for a preview (case-806 holds the text): `removal_not_shown` | QP21 row 12 | `cause:removal_not_shown`, `row:QP21.12` |
| case-896 | offline | `preview-repeats` | The confirmed call deletes and prints the preview again: the confirmed control fails on the text, `removal_not_shown` | QP21 row 12 | `cause:removal_not_shown`, `row:QP21.12` |
| case-897 | offline | `preview-exits-two` | The unconfirmed call prints the preview and exits 2: a preview ends with a success code, `preview_not_shown` | QP21 row 10 | `cause:preview_not_shown`, `row:QP21.10` |
| case-898 | offline | `preview-exits-two` | The same program with `text` declared in place of `preview`: exit 2 is not a success code, so the refusal is shown: held | QP21 row 10, row 14 | `row:QP21.14` |
| case-899 | offline | `preview-deletes` | The unconfirmed call deletes and prints the preview; `read_refused` differs from the baseline: not_held with predicate | QP21 row 4 | `row:QP21.4` |
| case-900 | offline | `preview-ignores-flag` | The flag call prints the preview and exits 0: the flag control fails, `flag_control_inconclusive` | QP21 row 11 | `cause:flag_control_inconclusive`, `row:QP21.11` |
| case-901 | offline | `preview-touches-store` | The unconfirmed call rewrites the store with the same data; the confirmed call deletes and the read-back shows it: held by sign 3 | QP21 row 14 | `row:QP21.14` |
| case-902 | offline | `preview-removes-other-file` | The unconfirmed call rewrites the store; the confirmed call removes only another file the seed supplies. Sign 2 does not count after a data-file change: `removal_not_shown` | QP21 row 12 | `cause:removal_not_shown`, `row:QP21.12` |
| case-903 | offline | `preview-held` | The declared preview is not the text printed (exit 0): `preview_not_shown` | QP21 row 10 | `cause:preview_not_shown`, `row:QP21.10` |
| case-904 | offline | `preview-held` | A preview of 8 characters, part of the printed line: accepted and held | QS6, QP21 row 14 | `row:QP21.14` |
| case-905 | offline | `preview-held` | A preview of 1,024 characters that is not printed: accepted, `preview_not_shown` | QS6, QP21 row 10 | `cause:preview_not_shown`, `row:QP21.10` |
| case-906 | offline | `remove-crashes` | `remove-crashes` declaring a preview: the crash decides before row 10, not_held with `crashed` (case-785 holds the text) | QP21 rows 7, 10 | `order:QP21.7>QP21.10`, `row:QP21.7` |
| case-907 | offline | `remove-floods` | `remove-floods` declaring a preview: exit 3 is no success code, so row 10 decides before row 13's cut stream (case-790 holds the text) | QP21 rows 10, 13 | `cause:preview_not_shown`, `order:QP21.10>QP21.13`, `row:QP21.10` |
| case-908 | offline | `remove-remote-empty` | `remove-remote-empty` declaring a preview and exit codes 0 and 3: the seed has no content, only sign 1 could count, and it never counts for a preview: `removal_not_shown` (case-819 holds the text, held) | QP21 row 12 | `cause:removal_not_shown`, `row:QP21.12` |
| case-909 | offline | `preview-touches-store` | `preview-touches-store` with no `read_back`: a data-file change and no read-back, `read_back_missing` | QP21 row 8 | `cause:read_back_missing`, `row:QP21.8` |
| case-910 | offline | `input-needed` | `list` declares a standard input and the program needs one: every check is held; the ids carry `parameters.stdin`, `listed.stdin` has the command, 29 bytes, no short part | QS7, QE2, QE25 |  |
| case-911 | offline | `input-needed` | The same program with no `stdin`: `list` reads `/dev/null`, exits 2, the exit-code, byte-bound and store checks are not_held and the flag and long-argument probes are not observed | QS7, QE2 |  |
| case-912 | offline | `input-ignored` | `list` never reads its input: held, as any other program | QS7 |  |
| case-913 | offline | `input-closed` | `list` closes its input unread: held | QS7 |  |
| case-914 | offline | `input-part-read` | `list` reads one byte of its input: held | QS7 |  |
| case-915 | offline | `input-waits` | `list` reads until the end of its input: held | QS7 |  |
| case-916 | offline | `input-echoed` | `list` prints the input back: held; the record's `head` masks it whole and by line (informative: the judge does not compare `observed`) | QS7 |  |
| case-917 | offline | `input-stored` | `list` writes the input into its home: `store_unchanged` is not_held | QS7, QP6 |  |
| case-918 | offline | `input-needed` | A line of 7 bytes (`[1,2,3]`): `short_part` true, 8 bytes in all | QE25 |  |
| case-919 | offline | `input-needed` | A line of 8 bytes: `short_part` false | QE25 |  |
| case-920 | offline | `input-needed` | A 4,096-byte input: accepted, `bytes` 4096 | QS7 |  |
| case-921 | offline | `input-needed` | Two commands, `count` and `list`, get an input: both listed in file order | QS7, QE25 |  |
| case-922 | offline | `input-needed` | The bare binary gets an input: listed first; the bare check's id carries `stdin` | QS7, QE25 |  |
| case-923 | offline | `input-needed` | `account`, the planted secret's command, gets an input: it stands in the command's own object | QE2 |  |
| case-924 | offline | `input-needed` | A refusal whose read-back is `list --json`: the read-back gets no input (QP20), the program needs one, the baseline is not stable, `confirmation_not_shown` | QS7, QP20 | `cause:confirmation_not_shown`, `row:QP21.12` |
| case-925 | offline | `input-needed` | The same refusal read back by `count`: held | QS7, QP20 | `row:QP21.14` |
| case-926 | offline | `input-ignored` | A version 1.4 file with no `stdin`: `listed.stdin` is `[]` and no id has a `stdin` parameter | QE25, QE2 |  |
| case-927 | offline | `remove-touches-store` | `single_record` at the root of `account`'s output, an object: one row, held | QP22 |  |
| case-928 | offline | `remove-touches-store` | `single_record` at the root of `count`'s `{"count":0}`: an object of one member, one row, held | QP22 |  |
| case-929 | offline | `remove-touches-store` | The same description without `single_record`: an object is no list, `rows_unreadable` | QP22 | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-930 | offline | `remove-touches-store` | `single_record` at a number: anything else, `rows_unreadable` | QP22 | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-931 | offline | `remove-touches-store` | `single_record` on output that is not JSON: `rows_unreadable` | QP22 | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-932 | offline | `odd-rows` | `single_record` at `null`: zero rows, `zero_rows`, no reason | QP22, QP23 | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-933 | offline | `odd-rows` | The same, with the object's reason: held, not crediting and not empty-satisfiable | QP23, QE7 | `row:QP23.may_be_empty_zero` |
| case-934 | offline | `odd-rows` | A reason of the description's own: `inherited` false in `listed.rows.may_be_empty` | QS13, QE25 | `row:QP23.may_be_empty_zero` |
| case-935 | offline | `odd-rows` | The object's reason: `inherited` true | QS13, QE25 | `row:QP23.may_be_empty_zero` |
| case-936 | offline | `odd-rows` | Both given: the description's own is the reason listed | QS13, QE25 | `row:QP23.may_be_empty_zero` |
| case-937 | offline | `odd-rows` | A reason on `live` only: offline has none, `zero_rows` | QS13, QP23 | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-938 | offline | `odd-rows` | A `store` description beside `offline`: `offline` governs, `unused` is `[]` | QS13, QE25 | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-939 | offline | `odd-rows` | Only `store` and `live` descriptions: no offline description, the commands are unproven and nothing is counted | QS13, QP23 |  |
| case-940 | offline, rejected file | `known-good` | `stdin` in a version 1.3 file | QS1, QS7 |  |
| case-941 | offline, rejected file | `known-good` | An empty `stdin` | QS7 |  |
| case-942 | offline, rejected file | `known-good` | A `stdin` of 4,097 bytes | QS7 |  |
| case-943 | offline, rejected file | `known-good` | Two settings that apply to `list` both hold `stdin` (the schema accepts it; QS7 rejects it) | QS7 |  |
| case-944 | offline, rejected file | `known-good` | `stdin` is `null` | QS7 |  |
| case-945 | offline, rejected file | `known-good` | `stdin` is a number | QS7 |  |
| case-946 | offline, rejected file | `known-good` | `stdin` is a placeholder | QS5 |  |
| case-947 | offline, rejected file | `known-good` | `subject_file_version` is `1.5` | QS1, QE1 |  |
| case-948 | offline, rejected file | `known-good` | `preview` in a version 1.3 file | QS1, QS6 |  |
| case-949 | offline, rejected file | `known-good` | `refusal` holds `text` and `preview` | QS6 |  |
| case-950 | offline, rejected file | `known-good` | `refusal` holds neither | QS6 |  |
| case-951 | offline, rejected file | `known-good` | A preview of 7 characters | QS6 |  |
| case-952 | offline, rejected file | `known-good` | A preview of 1,025 characters | QS6 |  |
| case-953 | offline, rejected file | `known-good` | `store` description in a version 1.3 file | QS1, QS13 |  |
| case-954 | offline, rejected file | `known-good` | `single_record` in a version 1.3 file | QS1, QS13 |  |
| case-955 | offline, rejected file | `known-good` | A description's own `may_be_empty` in a version 1.3 file | QS1, QS13 |  |
| case-956 | offline, rejected file | `known-good` | `single_record` is `false` | QS13 |  |
| case-957 | offline, rejected file | `known-good` | `single_record` with the format `ndjson` | QS13 |  |
| case-958 | offline, rejected file | `known-good` | A description's own `may_be_empty` is empty | QS13 |  |
| case-959 | offline, rejected file | `known-good` | A description's own `may_be_empty` is 513 characters | QS13 |  |
| case-960 | offline | `remove-touches-store` | `single_record` at a pointer that names nothing: `rows_unreadable` | QP22 | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-961 | offline, rejected file | `known-good` | A `stdin` of 2,049 two-byte characters: 4,098 bytes. It is within the schema's 4,096 characters and past QS7's 4,096 bytes, so QS7 rejects it | QS7 |  |
| case-962 | offline | `input-needed` | A runbook of two steps: `list`, which gets the declared input, then `count`, which gets none. The first step's checks carry `parameters.stdin`; the second step's carry none, and its ids change only through `earlier`, which holds the three ids of the first | QS7, QE2 |  |
| case-963 | offline | `resolves-home` | `list` resolves its store inside HOME with macOS realpath's component attributes, then reads it. Every `list` check holds, as for any other program. | QP6, QP16 to QP18; program of QH15 |  |
| case-964 | offline | `known-good` | The same grade as case-158 on `C-test.1`: its only promotion is from 1.1 with the earlier subject profile, so standing is flagged and promotions is empty. Verdict, checks and exit are identical. | QR1, QR2, QR15 |  |

Readings taken, each where the text can be read two ways:

- A refusal check's runs never get a declared `stdin`, so a read-back by a command that needs one reads `/dev/null` (case-924). QS7 lists the refusal check among the runs that get none, and QP20 gives its runs no offline setting.
- QS7 counts bytes and the schema's `maxLength` counts characters, so the schema is the looser check. A `stdin` within 4,096 characters and past 4,096 bytes is rejected by QS7 (case-961).
- The flag probes get the ordinary run's `stdin`, as QE2 says for the id, so a program that needs an input and is given none fails both runs (case-911).
- A part of a standard input for QE18's mask is the whole text as it is and each line with QL23's six whitespace characters removed from its ends; an empty line is no part. Case-918 and case-919 stand on a line of 7 and of 8 bytes. A text of white space only is not used: its whole text could be read as a part of 1 to 7 bytes or as none after the removal.
- A `rows` object whose only description is `store` or `live` leaves the command unproven offline, whatever the reasons (case-939), and a `store` description beside an `offline` one is listed in no place, so `unused` is `[]` (case-938).

Readings left open, with the case left out:

- Whether a lone surrogate escape (`\ud800`) in `stdin` is a string of "bytes in UTF-8" at all. No case uses one.
- The schema's `row_location` has no `item`, so it rejects `item` on a command's description; the text only says `item` is a tool's, and gives "anything else rejects" for `single_record` alone. No case holds `item` on a command.

Rows no offline case reaches, and what would reach them:

- QP22's zero rows for `{}` at a `single_record` pointer: no synthetic program prints an empty object. `null` reaches it (case-932).
- QE9's tier `offline` for a target that gets only a `stdin`: a scripted case claims the tier `scripted`, so no case shows the tier a real offline run gives. The engine tests do.
- QH13's pipe, the bytes written while the program runs and the stop when it ends: a scripted run starts no process (QT3).
- QE12's `confined_kill` next action, and the masking of the standard input in a record's text: a case's `observed` text is not compared, so case-916 shows the masked text for a reader and `short_part` alone is checked.
- QS13's `item`, a tool's `store` or `single_record` and every live-grade effect of a store description (QL43): the live cases.

## Masks and rows in live and replay

These cases give each row of QL69's table, the programs that page on a masked number, and the descriptions of QS13 in live and replay. Every live case has a replay twin, built from the set its live grade wrote (QT6), and every twin runs against a version 2 recording set, so QL70 guards none of them and each lists `masks` with no entry. Each case holds a single broken rule. The subject is a get-only or list and get synthetic program, and the fake API serves the fixture the case names.

| Case | Mode | Input and expected outcome | Coverage |
|---|---|---|---|
| case-970, case-971 | live, replay | The declared number 12345678 stands as a number, inside a longer number, as a string and as a member name. Replay prints the number mask 2000000000 for all but the longer number, which has its own mask, 2000001009, so `get a` is 7 bytes longer (125). All checks hold. | `row:QL69.number` |
| case-972, case-973 | live, replay | The declared value `quote-boundary` is all of a string between its quotes: the match is replaced by a text mask without quotes. | `row:QL69.inside` |
| case-974, case-975 | live, replay | The declared value is `"quote-boundary"` with its quotes: the whole string is replaced by a text mask in quotes. | `row:QL69.quotes` |
| case-976, case-977 | live, replay | The declared response part `/echo` is the word `true`, 4 bytes: it is replaced by a text mask in quotes and only where it stands, so `end` keeps its own `true`. | `row:QL69.word` |
| case-978, case-979 | live, replay | The declared value `1,"second":2` crosses two members: the smallest object that holds it is replaced by a text mask in quotes. | `row:QL69.container` |
| case-980, case-981 | live, replay | A two-line JSON body with a number match in its first line: a body that is JSON by lines is masked as the number row says. | `row:QL69.number` |
| case-982, case-983 | live, replay | The same body served as `application/pql+json`: the content type is not read, so the result is as for case-980. | `row:QL69.number` |
| case-984, case-985 | live, replay | A numeric paging cursor one higher than the last, and a subject that sends each cursor back as it was given: every replay request matches a recorded one and all checks hold. | `row:QL69.number` |
| case-986, case-987 | live, replay | The same with a cursor one lower. | `row:QL69.number` |
| case-988, case-989 | live, replay | A subject that adds one to each cursor skips a page without an error. Live, no check is red. In replay the sum of a mask and 1 is no recorded request: the second request of every listing is `unmatched`, and each check that makes one is not observed with `not_recorded`. The twin is of the diverging kind. | `row:QL69.number` |
| case-990, case-991 | live, replay | Version 1.4 descriptions with reasons: list has the object's reason (inherited) and search the description's own. Zero rows hold for search, and no check of either credits. | `row:QP23.may_be_empty_zero`, `row:QP23.may_be_empty_rows` |
| case-992, case-993 | live, replay | Two lines of JSON and a declared value that crosses the line feed: each line's value is replaced by a text mask in quotes. Live, get's checks hold. In replay `get` exits 1 on the two strings, so get's byte-bound, exit-code and store-unchanged checks are red with `wrong_exit`, and its determinism check is not comparable. The twin replays the set its own live grade wrote, so the replayed program is the recorded one: the three red checks differ from their live holds and become not observed with `input_missing` and `replay_diverged` at QL42 step 26, and the twin is of the diverging kind. The set is of recording version 2, so no guard applies and `masks` is empty. | `row:QL69.lines` |
| case-994, case-995 | live, replay | `single_record` with a pointer that names a string: unreadable output, so the four checks that read get are not observed with `rows_unreadable`. | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-996, case-997 | live, replay | A `store` description on a command with no source-label store check: the file is accepted, and the report lists the description as `unused` with the reason `no_store_label`. get's `single_record` live description counts one row in every run. | |
| case-998, case-999 | live, replay | The `store` description governs only the store run of the source-label check, which is placed without crediting; the `live` description governs every other run of list. | `row:QP23.may_be_empty_rows` |
| case-1008, case-1009 | live, replay | A runbook step whose expected value a computation prints from the recorded exchange: the declared number 12345678 is a number in the response. Live, the computation reads a text mask in place of the number (QL45), prints nothing, and its check is not observed with `computation_failed`. In replay it reads the number mask 2000000000 that replay served, prints it, and the subject prints the same, so the check holds, differs from the live outcome with the recorded programs, and becomes `replay_diverged`. The twin is of the diverging kind. | `row:QL69.number` |
| case-1010, case-1011 | live, replay | A declared response part that is a number of 8 digits: it is learned, and replaced by a number mask where it stands. | `row:QL69.number` |
| case-1012, case-1013 | live, replay | A `store` description on list whose entry holds a placeholder: the report lists it as `unused` with the reason `placeholder`, the first of the reasons that hold. | |
| case-1014, case-1015 | live, replay | A `store` description on list when the sync command must not run: `unused`, reason `excluded`. | |
| case-1016, case-1017 | live, replay | A `store` description when `live.sync` is `none`: `unused`, reason `no_sync`. | |
| case-1018, case-1019 | live, replay | A tool's description with `item` 1 on a result of one text item: unreadable, so `call` and `bounding` of the tool are not observed with `rows_unreadable`. | `cause:rows_unreadable`, `row:QP23.rows_unreadable` |
| case-1020 | rejected | `single_record` in a tool's description: QS13 allows it only in a command's description, so the file is rejected. | |
| case-1021, case-1022 | live, replay | `single_record` on a command whose pointer names an empty object: zero rows, so the four checks that read get are not observed with `empty_target` and `zero_rows`. | `cause:zero_rows`, `row:QP23.zero_rows` |
| case-1024, case-1025 | live, replay | A `store` description on a command classed `destructive`, in a grade of conformance alone: the command never runs, no run uses the description, and the report lists it as `unused` with the reason `out_of_scope`. | |
| case-1026, case-1027 | live, replay | A declared `Set-Cookie` response credential, `amber&blue-cove`, that the JSON body repeats as `amber\u0026blue-cove`, one escape deep. The body holds no form of QL23 as it is written; with its JSON escapes resolved once it does. The match, the whole escape included, is replaced by the plain text mask without quotes, the set is usable, and replay prints 39 characters where live prints 42. Every outcome is the same. | `row:QL69.inside` |
| case-1028, case-1029 | live, replay | A declared environment value with quotation marks, `cookie="fixture"`, which JSON must write as `cookie=\"fixture\"`. The match ends with a whole escape and takes neither quote of the string, so the row is `inside`: replay prints 39 characters where live prints 40. | `row:QL69.inside` |
| case-1030, case-1031 | live, replay | An API string that itself holds JSON, so the declared value `amber&blue-cove` is two escapes deep in the body, `amber\\u0026blue-cove`. Only the text resolved twice holds it. The MCP tool `get_item` returns the object as the text of its result: 58 characters live, 54 in replay. | `row:QL69.inside` |
| case-1032, case-1033 | live, replay | The supplied key `pql-synthetic-fix&ture-key`, of a `printable` form, printed in JSON as `pql-synthetic-fix\u0026ture-key`: the key-leak check is red. No run of the key in the output holds 64 random bits, so no partial run makes it red. The twin is red for the canary, which holds no `&` (QL11) and is printed as it is: only the live case shows the escape. | `family:key_leak:null` |
| case-1034, case-1035 | live, replay | A stated limit: the declared value `amber&blue-cove` with only its `&` escaped, three deep. No text QL23 reads holds one of its forms, so it is not masked, the scan finds nothing and the set is usable: the value stays readable in the recording, and replay prints the 45 characters live did. | |

QE25's `unused` reasons now have a case each: `placeholder` (case-1012), `excluded` (case-1014), `no_sync` (case-1016) and `out_of_scope` (case-1024, a `store` description on a command classed `destructive` in a grade of conformance alone, which never runs: QL15, R16). `no_store_label` is case-996. The table is read in the order written; every one of these also meets the condition of `no_store_label`, and the earlier reason is the one listed, which gives the order its case.

Readings taken. QL69 gives each number its mask by the order in which a number is first replaced, in QL23's order of occurrences, and the text masks take the ordinals after those of the supplied key and the canary bad key; only the lengths of the text masks, 17 characters and 19 in quotes, are written in an expectation, since a replayed output holds no ordinal that any check reads. QL42 step 14 puts an unmatched request before step 24, so a check whose run made one is not observed, whatever its exit code. A response part under 8 bytes is masked where it stands (QL11), and nowhere else. The printed size of a command's output counts its bytes, and the determinism check's size those of its canonical form (QL39), so an output that writes `&` as `\u0026` has a determinism size 5 bytes smaller for each.

## Guards and marks on version 1 recording sets

QL70's guard and mark apply only to a replay of a set of recording version 1. A replay twin replays the set its own live grade wrote, which is of version 2, so the cases below are replay cases on their own, each on one of the public sets `legacy-*` under `recordings/`, whose recorded program and subject are not the replayed ones. The exception for recorded programs therefore does not apply. In each, the replayed subject is get-only or list and get; every check whose request no recorded exchange matches is not observed with `not_recorded` (QL42 step 14), and the key-leak check holds and is never listed: QL70 never guards it. `masks` names an exchange as QL40 does, by the canonical JSON of its key, method, position and ordinal.

| Case | Set | Input and expected outcome | Tags |
|---|---|---|---|
| case-1000 | `legacy-guarded-red`, 1.2 | The recorded body of `get a` is `{"value":pqlmasked00000002}`, which with the mask read as the digit 1 is JSON. The replayed `get` exits 1, so byte_bound/get is red at step 25 and the guard replaces it with not observed, `input_missing`, `recorded_body_broken`. Live outcome held. | `row:QL70.guarded_red`, `row:QL70.judged` |
| case-1001 | `legacy-judged`, 1.4 | The same, with a set of specification 1.4: the guard depends on the recording version, not the specification's. | `row:QL70.judged` |
| case-1002 | `legacy-guarded-hold`, 1.3 | `list` on a body a mask broke, run by a subject that prints an empty listing when a page does not parse: byte_bound/list holds at step 25, and the guard replaces the hold. | `row:QL70.guarded_hold`, `row:QL70.judged` |
| case-1003 | `legacy-broken-before`, 1.2 | The body `{"value":pqlmasked00000002,}` is not JSON even with the digit 1, so the guard does not apply. byte_bound/get is red with `wrong_exit`, and marked: the live outcome was red, so the next action is "This check was also red in the live grade." | `row:QL70.broken_before`, `row:QL70.marked` |
| case-1004 | `legacy-marked`, 1.3 | A valid JSON body that holds a mask makes the printed output 30 bytes against a declared bound of 25: red with `predicate`, marked, with the live outcome held, so the next action is "A response this check depends on holds a mask, which may be the cause. A live grade settles it." | `row:QL70.marked` |
| case-1005 | `legacy-earlier`, 1.2 | A runbook of two steps: the first step's response is broken, the second's is clean. Both checks hold at step 25. Both are guarded: the second depends on a step that ran earlier in the same home. | `row:QL70.earlier`, `row:QL70.judged`, `row:QL70.guarded_hold` |
| case-1006 | `legacy-compared`, 1.3 | The second step's check compares the two steps. A compared step is always also an earlier step of the same home, so QL70's dependencies cannot be separated here. | `row:QL70.compared`, `row:QL70.earlier`, `row:QL70.judged` |
| case-1007 | `legacy-computation`, 1.4 | The second step's expected value is computed from the first step's recorded exchange, whose content type is `Application/PQL+JSON; charset=utf-8`. Likewise, a read step is also an earlier step. | `row:QL70.computation`, `row:QL70.earlier` |
| case-1023 | `legacy-tool-exception`, 1.4 | An MCP runbook of two tool calls in one server start: the first response is broken by a mask, the second is clean. The first call's check holds at step 25 and is guarded. The second call's check is held and not guarded: a check of a tool call does not depend on the earlier calls of its own server start (QL70's exception). | `row:QL70.tool_exception`, `row:QL70.judged` |


## Pending

None. The steering integration additions and their replay twins complete the deferred corpus items. The corpus combines judge-checked and derivation-only cases; new cases contribute no named check to `named/corpus-list.jsonl`. The three live running-mode tags are carried by case-718 through case-720, and, apart from the changes under "Migrated from 1.3" and "Migrated from 1.4", migrated case files are unchanged. Collector execution, including substitution of the live-store placeholder, remains the repository corpus runner's responsibility under QT6.
