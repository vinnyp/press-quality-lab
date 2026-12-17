# Peer-review gate — phase7-live-claude-code-driver-requirements (2026-12-16)

**Mode:** requirements, round 1. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-security-reviewer, peer-privacy-reviewer, peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Design round:** none. This is a requirements document. The specifications it builds from are sealed, and the implementation plan gets its own review.

**Document:** `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`, reviewed at commit 79a15390, fixed at 612a3b80, 3ae772c4 and e37a0567.

**Tier rationale:**

- PRD tier, always: product manager, staff software engineer, test (retargeted to whether each row can become an objective acceptance test).
- Tier 2, security: the driver handles the Claude credential and the subject's key, copies and runs an executable, and spends money under an approval.
- Tier 2, privacy: results from a live account go to the model provider and into stored transcripts.
- Measurement lens: the smoke runs' success criteria and the confirmed, contradicted or not observed record. `peer-experiment-reviewer` sits outside peer-reviewer-agents, so it ran only as a Claude Agent-tool pass.
- Architecture and standards: not run. The plan adds no process boundary, and both specifications are sealed.
- Plan reviewer: not run. It runs on the implementation plan.

A ce-doc-review round ran first on the same document. Its findings were decided by the owner before this gate: the smoke cap rose from $8 to $15 per run, DR15 was deferred, the compatibility check runs from a copied bundle, and the owner approves the chosen subject's maximum API calls.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude, plus a different-model pass on agy (gemini-4-neon-high), rc 0
- peer-test-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude
- peer-privacy-reviewer: runtime=claude
- peer-experiment-reviewer: runtime=claude (outside peer-reviewer-agents; no cross-model route)

The repository-state comparison around the round was clean.

## Verify-the-reviewer dispositions

Each Blocker and Major was checked against the sealed text, the oracle or the code before it was accepted.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | Major: the first run on a new subject file stops with no trial, so "one run each" buys nothing | staff, test, experiment, agy | Confirmed: LS45 stops with `condition_changed`; LS40 gives the full `subject_calls_max` only once a list is stored | Accepted. DR22, DAE9. The owner approved one setup run for each subject at a $0 cap |
| 2 | Blocker: cases 238, 239, 241, 243 and 244 cannot run through the real engine | agy | Facts confirmed: the oracle's edits supply subject behaviour that the sealed form has no switch for, and `response_credentials` is empty. The conclusion is not: nothing sealed bars the runner from supplying it in test code | Accepted as Major. DR7 says how the runner supplies it, and that a case it cannot run goes to the owner |
| 3 | Blocker: phase-6 case 148 breaks once a live agent exists | agy | Confirmed: it expects `mode_usage` from a build with no live agent and passes only the `account-home` seam | Accepted as Major. DR7 gives it 1.3's `live-agent=none` seam, whose stated purpose is that state |
| 4 | Blocker: DR16 leaves two readings open | agy; staff, test as Major | LS34 names a refused run and says its scorecard carries what the run did; LS35 separates a run refused after the plan; QL59 says a refusal writes the report and does not bar a scorecard | Corrected: one reading survives. DR16 states it, limits it to QL59's refusals after the plan, and keeps engine faults silent. DAE11 |
| 5 | Major: DR3's rule list is incomplete | test, staff, agy | Confirmed: `CASES.md` hands LS15, LS16, LS17, LS23, LS37 and LS44 to the live driver with no case; the parser, the plan block and six 1.3 rules were missing | Accepted. DR3 rewritten, DR20 added, DAE10 |
| 6 | Major: a released build ignores the stored tool list and trials | agy | Confirmed at `internal/grade/grade.go:694`: the snapshot is read only when `SteeringSampling` is set, which no released build does | Accepted. DR6 |
| 7 | Major: the frozen macOS dependency list is not mentioned | agy | Confirmed: `os/exec` is absent from it, and QL61 ties a change to evidence from before the seal | Accepted. DR21 |
| 8 | Major: bundle detection and copying are underspecified | staff, agy, security | Confirmed against LS15 and LS39 | Accepted. DR4 |
| 9 | Major: call latency cannot be measured from stored evidence | test | Corrected: the engine stores no time of its own, but Claude Code's `assistant` and `user` events carry a `timestamp` | DR12 names that source. Latency of a real write is reported as not observed |
| 10 | Major: DR14's trigger asks what a trial would have done | product, staff, test, experiment | Confirmed: it cannot be observed | Accepted. DR14 uses observable ends; DAE8 excludes the benign causes of `call_mismatch` |
| 11 | Major: DR13 names no items | product, experiment; staff, agy as Minor | Confirmed; the items are spread over the spike record and the readings | Accepted. DR13 lists them and fixes what counts as confirmed before the first smoke run |
| 12 | Major: the compatibility check does not say it uses the real launch or reads required values | security, experiment | Confirmed against LS16 to LS18 | Accepted. DR1 |
| 13 | Major: nobody independent checks that a trial was recorded correctly | experiment, test | Confirmed | Accepted. Success criteria |
| 14 | Privacy: the raw session replies, the public smoke record and the stored transcripts can hold account data | privacy | Confirmed | Accepted. DR2, DR11, DR23 |
| 15 | Security: the approval binds the credential only when it is set at the plan-only run | security | Confirmed: LS44 | Accepted. DR10 |
| 16 | Minor: DAE3 uses the launch row as the stop kind | test | Confirmed: `launch_agent` is the row, `launch_failed` the stop | Accepted. DAE3 |
| 17 | Minor: `AGENTS.md` still calls the sealed kits drafts | staff | Confirmed | Accepted. DR18 |
| 18 | Minor: DR17 has no pass rule; DR8 does not say its writes reach the fake API; the goal claims no engine work is left | product, test, agy | Confirmed | Accepted. DR17, DR8, Goal Capsule |

## Re-check of the fixes

A fresh peer-staff-software-engineer-reviewer (runtime=claude), which had written neither the plan nor the fixes, reviewed 79a15390..612a3b80 against the sealed text and all 64 driver cases. Its findings were fixed at 3ae772c4.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| R1 | Blocker: 41 driver cases expect the capture's fixed control request ids | re-check | Confirmed: LS18 makes each id fresh and random, and `corpus-inputs.md` does not list ids among the values the runner may replace. 40 expected transcripts hold the fixed ids; case 115 holds its store as a digest | Owner's ruling, 2026-12-16: the runner checks each id against LS18, then replaces it in the output only. DR7, DR5 |
| R2 | Major: cases 238 and 244 expect masking of a credential their subject files do not declare | re-check | Confirmed: `response_credentials` is empty in both, and only a declared part is learned | Owner's ruling, 2026-12-16: the runner declares the part in its temporary copy. DR7 |
| R3 | Major: case 115 conflicts with LS30's stop at once | re-check | Confirmed: it expects 8 forwarded calls and 4,088 cap refusals from one stream line that passes the 4,096 bound when it is read | Owner's ruling, 2026-12-16: the engine follows LS30 and the runner compares the case in part. DR7 |
| R4 | Major: no requirement names the scope of the setup and smoke runs | re-check | Confirmed: a mixed scope would also run conformance checks against the chosen subject's API | Accepted. DR10, DR8 |
| R5 | Major: a bundle that cannot be copied has no stated outcome | re-check | Confirmed: LS37's causes are closed and `launch_agent` needs a launch | Accepted. DR4, DAE12 |
| R6 | Minor: "engine fault" is ambiguous in DR16, and a refusal after recovery is missed | re-check | Confirmed against QE16 and LS34 | Accepted. DR16 |
| R7 | Minor: DR3 omits LS5, LS31, LS33, LS37, QL1, QL2 and QL58's seams | re-check | Confirmed | Accepted. DR3 |
| R8 | Minor: the dependency check compares the exact ordered list | re-check | Confirmed in `internal/importguard/importguard_test.go` | Accepted. DR21 |

The re-check agreed with disposition 4: LS34, LS36, errata E-2 and the oracle give one reading.

The same reviewer then checked 3ae772c4. It closed R1 to R5, R7 and R8, and found one new Major and three Minors. All four are fixed at e37a0567.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| R9 | Major: DR16's new definition of an engine fault also covers the `interrupt` stop and a `launch_failed` stop with no frozen list, whose scorecards hold steering lines | second check | Confirmed: LS31 says an engine fault is not a stop kind, and cases 012, 070 and 071 exit 70 with steering lines. The wording came from the re-check's own suggestion for R6 | Accepted. DR16, with the reviewer's replacement text |
| R10 | Minor: case 240's tombstone holds the digest of a transcript with the capture's ids | second check | Confirmed: its third step stores `transcript.deleted.json` and no transcript | Accepted. DR7 |
| R11 | Minor: DR7 could be read as comparing only five values of case 115 | second check | Confirmed | Accepted. DR7 |
| R12 | Minor: `pql`'s own stop could cut a helper frame and read as `gateway_failure`, which ranks above `record_bound` | second check | Confirmed: LS30's row order | Accepted. DR7's engine test covers calls in flight |

**Result:** the gate passes. No Blocker or Major is open. The reviewer stated that the gate passes once DR16's sentence is replaced, with no further review. No reviewer ran the engine, the oracle or Claude Code, so whether the driver fits `pql`'s frozen dependency list (DR21) and whether the five cases can be driven from test code (DR7) are unproven until the build.
