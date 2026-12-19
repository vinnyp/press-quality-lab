# Peer-review gate — phase7-pr4-build (2026-12-19)

**Mode:** build. **Reviewers:** peer-code-reviewer, peer-test-reviewer, peer-security-reviewer. **persona-version:** cache/1.4.0.

**Design round:** none. The change carries no new gate, threshold or verdict: it adds the five special-subject corpus cases, opens the released build to live steering, and adds notices on standard error.

**Range:** round 1 over `0c23840a..7d04c4bc` (plan `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`, PR4, units U15 to U19).

**Tier rationale:** Tier 1 (code, test) always. Tier 2 security, because the plan's Verification Contract asks for it on PR3 and PR4: from PR4 a released build spends money through the installed Claude Code. No other Tier 2 or Tier 3 lens applies: no schema, no workflow, no interface change beyond the released build accepting a scope the plan already states.

**Per-lens runtime:**

- peer-code-reviewer: runtime=claude, and a second pass runtime=agy (rc 0, body 13,039 bytes), the different-model pass.
- peer-test-reviewer: runtime=claude.
- peer-security-reviewer: runtime=claude.

Each Claude reviewer worked in its own clone at `7d04c4bc`. A repository-state snapshot before and after the round showed no change by the reviewers.

## Owner rulings during the PR

- **Case 243** (2026-12-19): in steering only, the gateway reads a subject's reply to a forwarded call up to 16 MiB, then masks and measures it as `harness.md` says. A longer line is cut, its outcome is `too_large` and it counts `subject_faulted`. Conformance keeps QL48's 1 MiB cut. Errata E-21.
- **Claude Code's standard error** (2026-12-19): no total byte bound; errata E-22.
- **A missing Claude Code executable at run time** (2026-12-19, raised by the code review): the `copy_changed` refusal, as for subject files; other copy failures stay engine faults.

## Round 1 findings and dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Live mode leaves a `pql-relay` refusal (`relay_bind`, relay `copy_changed`) unwrapped, so it is classified QE16 and loses LS34's lines; only replay wraps it | code (agy) Major | Confirmed: `cmd/pql/live_front.go` wraps `*unconfined.RelayRefusal` inside `if o.Mode == "replay"` only; `newLiveCommandSource` returns it raw. Pre-existing since phase 5, but U17's goal (DAE11) | fixed in `8a9bd7c5`: `classifyRelayRefusal` in both modes; tests in `cmd/pql/live_refusal_class_test.go` and `internal/grade` |
| 2 | A `plan.Fault` other than QL21 `copy_changed` staying an engine fault is untested | test Major | Confirmed by the reviewer's mutant: `return true` in `isRefusalError`'s `plan.Fault` branch passes `internal/grade` under both tags | fixed in `8a9bd7c5`: `TestIsRefusalError` and `TestSteeringOtherSourceFaultsStayEngineFaults` |
| 3 | The spending notice prints `cap <nil>` for a plan with no cap, and says the approval string shows `0:0` in mixed scopes, where it carries the conformance figures | code (agy) Major; code Minor and Nit; security Low | Confirmed: `presentation.go` formats `block["cap"]` with `%v` and adds the `0:0` sentence for every plan with a `steering` block | fixed in `3878ab8b` and `fc742a57`: `no cap` with the `steering_cap_missing` consequence; the approval-string sentence true for every scope and for `--json` |
| 4 | `rawMembers` reads member keys with the 1 MiB bound inside a 16 MiB reply | code (agy) Minor | Confirmed: `internal/mcp/raw.go` calls `strictjson.Read(..., rpcBounds(), nil)` | fixed in `05564050`: `rawMembersBound` |
| 5 | The 16 MiB bound covers every line read during a call, not only the call's reply | security Low | Confirmed against E-21, which covers the reply only; not a two-way reading, since the ruling names the reply | fixed in `05564050`: only a response to this call (matching id, no `method`, one of `result` or `error`) is read past 1 MiB; other lines keep the pre-PR4 cut |
| 6 | No gate-level test proves `StartServer` passes the steering options | code Minor; test Minor | Confirmed by both reviewers' mutant; only corpus case 243 catches it | fixed in `98049cc1`: `TestStartServerReadsOverMessageBoundErrorReply` drives `StartServer` |
| 7 | The gate-file order for cases 238 and 244 is protected only some of the time | test Minor | Confirmed by the reviewer: the mutant failed 2 of 8 runs | fixed in `96f5890e`: a request-time check plus a `.passed` file from the fake; the break failed 6 of 6 runs |
| 8 | `TestSteeringSpecialCasesNeedTheirBehaviour` accepts any error; 238 and 244 fail on the runner's own timeout | code Minor; test Minor | Confirmed: on the sealed build the subject sends no marked request and the sequencer times out | fixed in `96f5890e`: requires a comparison failure; the session cases turn off only the issued credential |
| 9 | The U15 change of approach is recorded only in a commit message | code Minor | Confirmed | fixed in `270efac7` |
| 10 | The guide misplaces refusals before and after the plan | code (agy) Minor; code Nit | To check against QL59 in the fix | fixed in `9a7ef019`: order taken from QL59, LS37 and the code |
| 11 | The first-member rule of `unwrapFirst` is untested | test Minor | Confirmed by the reviewer's mutant | fixed in `8a9bd7c5`: `TestIsRefusalError` join rows |
| 12 | The released first run never checks `Setup succeeded` on standard error | test Minor | Confirmed | fixed in `aa8c7d9b` |
| 13 | The `steeringDriverSkipError` defer never fires | code Nit; test Nit | Confirmed: pending cases go through `ratchet`, not `t.Skip` | fixed in `96f5890e`: the defer and its test removed; `TestSteeringPendingListIsEmpty` and the ratchet hold the rule |
| 14 | Subtest name with a space, `name taken` | code (agy) Nit | Confirmed against `CODING_STANDARDS.md` | fixed in `bda161fa` |
| 15 | A missing Claude Code executable at run time is an engine fault, while a subject file that cannot be staged is `copy_changed` | code, biggest risks | Confirmed: `internal/grade/live_front.go` returns `StageClaude`'s error raw. Not settled by the sealed text | owner ruling 2026-12-19: `copy_changed`; fixed in `d38bcfec` (a missing planned executable path; other copy failures stay engine faults), errata E-23 |
| 16 | The interactive approval path prints no spending notice | security Low | True; KTD15 places the notices on the plan-only run, where the approval string is shown | not changed: outside KTD15's scope |
| 17 | Memory at the 16 MiB bound: several parsed copies per reply, and masked `RPCError` values kept for the trial | code, security, biggest risks | True and bounded by the call bound and the per-trial call cap; follows from the owner's ruling | accepted cost, recorded here |
| 18 | Gate files last a whole case, so only a case's first launch is sequenced | code, biggest risks | True; cases 238 and 244 make one launch | not changed: no case makes a second launch |
| 19 | `plannedNotices` returns a nil plan; the identical-output test fires the limit notice in both runs | test Nits | True; the limit notice is covered by `TestPlanNoticesStayOffStandardOutputAndReport` | not changed |

Mutation evidence from round 1: the code reviewer ran eight mutants through `mutation-verify.sh`; seven were caught with knock-outs, and the gateway wiring mutant (row 6) survived the package tests. The test reviewer ran ten through the tool, all caught, and found the inert control behind row 2. The corpus mutants stay UNPROVEN under the tool's rule, because its knock-out cannot name a hyphenated row such as `case-243`; they were checked by hand.
