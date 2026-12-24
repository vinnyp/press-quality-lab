# The corpus

Each directory under `cases/` is one case in the format QT6 of `collection-contract.md` defines. A judge-checked case holds the judge input a collector must send, its preimages, and the judge's whole output with the engine's exit code; a live case whose grade a relay's end ended also holds the judge's own exit code, because the engine exits 70 whatever the verdict. A derivation-only case, a plan-only live case included, ends before any record exists and names the rule that decides its exit code.

The cases carried from version 1.1 are written into `cases/` by the migration script `scripts/migrate-collection-1.2.py` from version 1.1's cases. It changes only the record and baseline version fields, a baseline's `lane` (`offline`) and empty `live_preimages`, a record's `mode` and `null` `live`, the standing-list digests that follow from this folder's manifest and corpus list, the report's version 2 fields, an offline `mode` field with `null` live inputs, and a `null` `live_expect`; their judge input and outcome are unchanged, and their subject files stay at version 1.0. The live and replay cases are new: each live case runs against the fake API on loopback, each live case whose run writes a complete recording set has a replay twin (QT6), and the replay cases of sealed synthetic recordings read `recordings/`. The ids `case-348` and `case-349` are retired: `case-348` approved interactively, which no case does (QT6), and was deleted in G1 round 4 with its replay twin `case-349`; no case reuses either id.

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
- QH13: a scripted run starts no process (QT3), so it has no descriptors or terminal to set up. A live run starts real processes under QL8's control for QH13, but no live form yet reads its descriptors or its terminal; the engine test of plan unit U11, in `internal/unconfined`, covers that control. `TestNullStdin`, `TestChildEnvironment`.
- QH18: a computation's own calls are not recorded, and a scripted run starts no process (QT3). A live run ends each invocation's process group (QL8), but no live form yet leaves a child inside its group past its end; the process-group test of plan unit U11 covers it. `TestNaturalExitEndsGroup`.
- QH19: a child that leaves its process group is beyond what the engine observes, so no recording can show it. `TestDrainEscapedWriters`.
- QH23: a scripted run starts no process (QT3), so it has no process group to end. A live run ends each invocation's group (QL8), and no live form yet leaves a child in it; the process-group test of plan unit U11 covers it. `TestLiveBudgetAndGroup`.
- QP14: each limit it states is something the engine cannot observe, so no recording can show it. `TestSourceEOFRead`.
- QL59 (`usage:1`): the condition needs a released build, and the corpus runs a `scripted` build. The engine tests of the released build's flag refusals cover it. `TestReleasedSteeringFlags`, `TestSteeringReleaseRefusalsThroughGrade`.
- QL59 (`usage:6`): the condition needs `--record-to`, which QT6's runner alone passes, and only to a live case with a replay twin; a run with the scope `steering` has none. The engine test of `--record-to` with the scope `steering` covers it. `TestSteeringRecordToScopeRefusalThroughGrade`.
- QL59 (`refusal:agent_policy_managed`, `refusal:agent_unavailable`, `refusal:key_missing:steering`): each needs a live agent, and no build the corpus runs implements one; until one does, QL59's condition 4 refuses the scope first. The live agent and its checks before the plan are built after this version, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- QL1 (a live steering run with the live agent): no build the corpus runs implements a live agent; the scripted agent stands in for it through the test entry (QL58). The live agent is built after this version, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- QL19: what `pql create` writes is not a grade, and a case expects only a grade's output. `TestCreate`.
- QL21: a live form could print the environment or home QL21 gives it, but no form yet does so in a way a check judges. A changed private copy is a case: the form `replaces_own_copy` rewrites its own copy during a run, and QL21's check before the next run fails it (`case-645` to `case-648`). The environment, home and leftover tests of plan unit U11, in `internal/unconfined`, cover the rest. `TestEnvironment`, `TestInvocationHome`, `TestSeedAndCopies`.
- QL24: where a real recording lives, and the gate test over tracked recordings, are repository rules, not case inputs; the gate test of plan unit U19 covers them. QL24's refusals are engine rows of QL59, listed by their tags below. `TestU19TrackedRecordings`, `TestRecordingLocation`.
- QL25: deleting a recording changes the store, which a case does not expect. The engine tests of `pql delete-recording`, in `internal/recording` and `internal/store`, cover it, with and without `--with-live`. `TestLifecycleDeletionValidation`, `TestU10RemovalSelection`.
- QL61: launcher evidence is a run on the owner's macOS machine, and a case runs no confinement suite. The dependency-list guard and the launcher evidence tests cover what the repository can check. `TestCommandDependencies`, `TestMacOSLauncherClosesDescriptor`.
- QL62: workflows and repository secrets are repository settings, not case inputs. The workflow tests and QL24's gate test over tracked recordings cover them. `TestCIWorkflow`, `TestU19Workflows`, `TestU19WorkflowAllowlist`, `TestU19TrackedRecordings`, `TestU19RecordingIgnores`.
- QL63: the private half is written, kept and scored outside the repository by a separate agent, and the repository records counts only, so no case or engine test can show it. The plan records how it is written, kept and scored (LR56). Record: `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`.
- QL59 (`refusal:approval_declined`): declining needs a person at a terminal, and a case runs with no terminal. The engine test of `cmd/pql`'s grade command in plan unit U18, which injects the terminal check, covers it. `TestU18TerminalApproval`.
- QL59 (`refusal:nonce_expired`): a nonce expires after 24 hours, and no seam moves the engine's clock. The engine test of the approval store in `internal/store`, plan unit U10, covers it. `TestU10Approval`.
- QL59 (`refusal:nonce_consumed:2`): the consumption fails only when another grade used or raced the nonce between the check and the rename, which a case cannot time. U10's test of two concurrent consumptions covers it. `TestU10ConcurrentConsumption`.
- QL59 (`refusal:relay_unusable`, `refusal:copy_changed:1`, `refusal:copy_changed:2`, `refusal:relay_bind`): each needs a `pql-relay` or a private copy that is missing, from another build, changed between its checks, or unable to bind, and a case builds the engine, its relay and its form unchanged. The engine tests of the relay client in `internal/unconfined`, plan unit U12, cover them, each with a passing twin, and U18's test covers a copy changed before consumption. `TestRelayPreflightRows`, `TestRelayClientReadyAndChangedRows`, `TestU18ApprovalRefusalPlan`.
- QL59 (`refusal:unknown_mode`): a case's `input.mode` is one of `offline`, `live` and `replay`, so no case passes an unknown mode. U18's command-surface test, which runs each refusal cell, covers it. `TestLiveModeFlags`.
- QL59 (`refusal:baseline_set_gone`): the set is gone only after `delete-recording` removed it (QL25), which changes the store, and a case does not. U10's test and U18's test of a deleted replay baseline cover it. `TestU18DeletedReplayBaselineReport`.
- QL59 (`refusal:real_home_unreadable`): the runner creates the account home it passes, readable, and no case input makes its metadata unreadable. U18's refusal test, in live and in replay, covers it. `TestLiveFrontGuardOrder`, `TestReplayUnusableRefusals`.
- QL59 (`refusal:recording_location:1`, `refusal:recording_location:2`): the runner records only the live cases that have a replay twin, each to a fresh directory outside every git work tree (§12, "When the corpus runner records"), so no case reaches either row. U13's test of a location under a `.git` ancestor and U18's refusal tests, before and after consumption, cover both rows. `TestRecordingLocation`, `TestRecordingPreflightBeforeConsumption`, `TestLiveRecordingStartupRefusal`.
- QL42 (`order:QL42.7>QL42.8`): the pair needs a check one of whose invocations a changed private copy failed (QL21) and whose relay then ended before the check was decided (QL36). A case ends the relay only through the `relay-stop` seam, when an invocation starts. A live case's MCP server starts from the form's binary, because assembly copies only a live case's seed and computations (QT6), so it can name no separate MCP executable. Once the binary's copy has changed, no CLI invocation or server start runs from it, though a tool call on a server already started still runs (QL21). The pair is reachable another way (G1 round 5, 2026-12-04): a form can rewrite a computation's copy, which sits in the same staging directory, while its own copy keeps running, so a later runbook check whose computation uses that copy can reach step 7 (QL21) while the `relay-stop` seam stops the relay as the check's step starts (step 8), when the engine runs that computation before the relay stops. No form does that yet, and the entry stays until such a case is built, reversing round 4's removal of the pair for the time being. The reason-order engine tests of plan unit U17, in `internal/decide`, cover the pair with a planted copy digest. Steps 6 and 7 together are a case, not an entry here: a runbook whose first step is not held, run by a form that replaces its own copy (G1 round 4, 2026-12-04). `TestU17DCopyOrder`.
- QL42 (`order:QL42.2>QL42.3`): in replay an unusable recording set (QL57) starts no subject (§12, the row on a readable but unusable set, 2026-12-05), and a case changes the real home only through a form that runs, so no case reaches both steps; case-513 shows step 3 alone. Outside a case, the real home can still change during such a grade by another process. The grade-level engine test `TestReplayRealHomeBeforeUnusableSet`, in `internal/grade`, covers the pair: it plants a real-home change on a replay grade whose set is unusable.
- QL32 (`cause:recording_bound`), excluded for cost: reaching the grade's request count or the set's size needs more exchanges than a case can afford to run. The engine tests of plan unit U12, in `internal/relay`'s bounds, and of plan unit U13, in `internal/recording`'s set size, cover it, each with its bound lowered in the test. `TestPacingAndGradeBound`, `TestWriterBound`.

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

- QL27: an interactive approval needs a terminal, and the runner has none, so a case's approval is never interactive (QT6). U18's test of the grade command, which injects the terminal check, covers it.
- QL29, QL34: the two timing paths of `unattributed_exchange`, a background request that arrives after its invocation ended and one on an MCP server's segment between tool calls, depend on when the request arrives, which a case cannot time reliably; the forms `background_after_exit` and `mcp_warms_cache` stay unused for that reason. The engine tests of plan unit U12, in `internal/relay`'s attribution, cover them. A request outside the prefix or on an unknown segment is deterministic and is a case.
- QL47: `key_short` in a live case. The fake API accepts a fixture only when its key begins `pql-synthetic-` or is its one fixed identity-test value, each longer than the floor, so no live case supplies a key under 8 bytes; a TLS origin, which QL10 does not hold to synthetic values, does not help, because the fake API's check applies to every fixture. A replay case, whose canary follows the declared key form (QL11), expresses the cause, and U15's test covers the live path.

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
- `case-069`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA1, QH21, QL6; judge-checked; exit 0.
- `case-070`: QS6, QS7, QS9, QD1, QD2, QD3, QP1, QP2, QP3, QP4, QP5, QP6, QP7, QP9, QP10, QP11, QA2, QA3, QA4, QA7, QA9, QE2, QE3, QE7, QE8, QE9, QE14, QE19, QT2, QT3, QT4, QT5, QT6, QA8, QA1, QL6; judge-checked; exit 0.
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
- `case-143`: QT2, QE21, QE9, QL6; judge-checked; exit 0.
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
| case-484 | live | QL1, QL58, QL59, QL60, QE25 |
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
