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

## Round 2 (fixes `7d04c4bc..47c89f75`)

**Reviewers:** peer-code-reviewer runtime=claude; peer-test-reviewer runtime=claude; peer-code-reviewer runtime=agy (rc 0, body 16,106 bytes), the different-model pass. Each Claude reviewer worked in its own clone at `47c89f75`.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 20 | The E-23 fix calls `os.Lstat` in `internal/grade`, which `TestThrowawayFilesystemGuard` (KTD20) forbids, so the gate fails | test Blocker; code (agy) Blocker | Confirmed: `go test -run '^TestThrowawayFilesystemGuard$' ./internal/importguard/` failed with `grade/live_front.go: forbidden os.Lstat`. The fix batch had run filtered tests only | fixed in `5000dcff`: `internal/throwaway` wraps `ErrClaudeExecutableMissing`; grade classifies it with `errors.Is` |
| 21 | A same-id server request over 16 MiB whose `method` straddles the 1 MiB cut is kept as a cut reply | code (agy) Major; test Minor; code Nit | Confirmed: `rawLeadingMembers` drops a member whose value is cut, and the mutant `hasMethod && false` survived | fixed in `828d4039`: `replyPrefix` refuses any prefix `prefixMethod` finds a method in; rows for a method inside and across the cut |
| 22 | `replyObject` does not require `jsonrpc` "2.0", a valid object, or exactly one of `result` and `error` under test | code (agy) Minor; test Minor; code Minor | Confirmed by surviving mutants | fixed in `828d4039`, with rows for each; a malformed line with the call's id is handled as with the option off, the reading row 5 settled |
| 23 | An id cut in half at 1 MiB (`completeOnly`) is untested | test Minor; code Nit | Confirmed by surviving mutant | fixed in `828d4039` |
| 24 | `rawEnd` can return one past the end on a prefix ending in a backslash inside a string | code (agy) Minor | Confirmed by reading `internal/mcp/raw.go` | fixed in `828d4039`, with `TestRawEndNeverExceedsData` |
| 25 | The no-cap notice implies adding `--steering-cap` later works; the rebuilt plan would differ | code Minor | Confirmed against `live_front.go`'s digest comparison | fixed in `973623bf` |
| 26 | `steering_cap_missing` is tried before `approval_missing`, against QL59's order and conformance 1.3 CASES.md | code Minor | Confirmed. Pre-existing since phase 6, reachable from released builds from this PR | fixed in `70855420`, with a row for neither approval nor cap; corpus cases `case_356` and `case_725` pass |
| 27 | The live relay refusal is tested in two halves joined only by matching shape | test Minor | Confirmed | fixed in `8a99035e`: `TestSteeringLiveRelayRefusalThroughGrade` runs the command through grade |
| 28 | Subtest names with `/`, spaces and hyphens | code (agy) Minor | Confirmed against `CODING_STANDARDS.md` | fixed in `94611ed9` and `a1e0fabd` |
| 29 | `held.noIssue` is written after the server starts and read by its handlers (a data race) | test Minor | Confirmed by reading | fixed in `a1e0fabd`: `atomic.Bool`; the held-reply tests pass under `-race` |
| 30 | `steeringComparisonFailure` has no unit test | test Minor | Confirmed | fixed in `a1e0fabd` |
| 31 | A gate the fake never passed is reported as "began after the call" | code Nit | Confirmed | fixed in `a1e0fabd` |
| 32 | The guide lists `key_missing` as applying to a plan-only run, omits two causes, and omits E-23 under `copy_changed` | code Minor; code (agy) Minor | Confirmed against QL59 and LS44 | fixed in `a1e0fabd` |
| 33 | Test comments say "1 MiB + 1" for a line about 1 MiB plus its envelope | test Nit | Confirmed | fixed in `828d4039` |
| 34 | A line over 16 MiB with the call's id and a `jsonrpc` other than "2.0" keeps 16 MiB of the cut line, not 1 MiB | fix batch B, open after the fix | True; the outcome (`too_large`, cut) is the same as with the option off, and the version member may lie past the cut | accepted: only the bytes kept differ, within the E-21 bound |

Mutation evidence, round 2: the code reviewer's seven mutants through `mutation-verify.sh`, six caught with knock-outs, the `completeOnly` mutant surviving (row 23). The test reviewer's mutants: ten caught with knock-outs and three survivors (rows 21 to 23). The corpus-level mutants for rows 7 and 8 stay UNPROVEN under the tool's rule, because its knock-out cannot name a hyphenated row. Each fix batch break-checked its own new tests by hand. Round 3 re-runs those mutants through the tool.

## Round 3 (fixes `47c89f75..0bac8c8d`)

**Reviewers:** peer-code-reviewer runtime=claude; peer-test-reviewer runtime=claude. The agy pass was dispatched and timed out (rc 124 after its internal retry, body 306 bytes). Codex egress is not approved for this repository, so the Claude peer-code-reviewer already in the round is the fallback for that lens. This round has no different-model pass; rounds 1 and 2 each had one. Each Claude reviewer worked in its own clone at `0bac8c8d`, and ran the whole affected packages, all green.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 35 | The row-26 fix returns `approval_missing` before the plan is shown on standard error, against the sealed reading of 2026-12-06 (conformance 1.3 `live-and-replay.md`, "A non-interactive live grade with no approval") that the corpus runner relies on; the new row asserted only the cause | code Major; test Major | Confirmed by reading `internal/grade/live_front.go`: the early branch set `approvalErr` and returned before `show(d.Stderr, false)`; the code reviewer's probe showed `planOnStderr=false` for steering against `true` for conformance | fixed in `405f1396`: the early branch gives `steering_cap_missing` only when an approval is present, so a missing approval takes the show-then-refuse path; the row asserts the plan, `Plan digest:` and `Nonce:` lines. Mutant restoring the round-2 code through `mutation-verify.sh`: CAUGHT, matched `no-approval no-cap grade must show its plan, digest and nonce on standard error`, knock-out `-skip '^TestSteeringCapApprovalBinding$'` exited 0 with one fewer `=== RUN ` line |
| 36 | An executable removed during the copy is an engine fault, not `copy_changed` | code Minor; test Nit | Confirmed: the `Lstat` ran only before the copy | fixed in `22c3ab5b`: a failed stage looks again inside `internal/throwaway`; `TestStageClaudeExecutableRemovedDuringCopy` through the existing `beforeOpen` seam |
| 37 | The guide still describes the old no-cap notice | code Minor | Confirmed | fixed in `f16992ea` |
| 38 | The log cites commits from before they were applied to the branch | code Minor | Confirmed | fixed in this log: rows 20, 25, 26 and 28 now cite `5000dcff`, `973623bf`, `70855420` and `94611ed9` |
| 39 | `TestSteeringComparisonFailure` uses old text and made-up inputs | test Nit | Confirmed | fixed in `95ca7fdf`: a row for each string `held.err()` returns, all expected false; two of them also with a `step 1 differs` prefix, a shape the walk never produces (see row 42) |
| 40 | A line over 16 MiB with an invalid escape before its `method` and the call's id keeps 16 MiB, not 1 MiB | code Nit | True; the outcome is the same cut as with the option off | accepted with row 34 |
| 41 | The row-27 mutant and the corpus runner's harness mutants ran with a `-run` filter, not the whole package | code; test Minor | True: a whole-package scripted `cmd/pql` run does not fit one foreground run | recorded UNPROVEN under the tool's rule; both reviewers' hand runs caught them |

Mutation evidence, round 3: the code reviewer's nine mutants and the test reviewer's nine, all CAUGHT through `mutation-verify.sh` with whole-package knock-outs, except row 41's two. The round-2 survivors (rows 21 to 23) are now caught.

## Round 4 (fixes `0bac8c8d..13b23868`)

**Reviewer:** peer-code-reviewer runtime=claude, in its own clone at `13b23868`. Whole-package runs green: `internal/importguard`, `internal/throwaway`, `internal/grade` (plain and `-tags scripted`), and `-tags scripted ./internal/corpusrunner`. No Blocker, Major or Minor.

Mutation evidence, round 4, through `mutation-verify.sh`:
- **Row 35:** re-run on its own. CAUGHT, matched `no-approval no-cap grade must show its plan, digest and nonce on standard error`; knock-out `-skip '^TestSteeringCapApprovalBinding$'`.
- **Row 36:** the deferred check removed. CAUGHT on each row of `TestStageClaudeExecutableRemovedDuringCopy` with row-level knock-outs. The control went red for its own reason.
- **Row 39:** UNPROVEN. It ran under a `-run` filter, the same limit as row 41.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 42 | The `step_*` rows of `TestSteeringComparisonFailure` test a shape the walk never produces, since it returns held-reply errors unwrapped; `step 1 differs: the fake Claude Code did not record passing its gate` would count as a comparison failure | code Nit | True: `steeringWalkCaseOff` returns the held error before any step is compared | not changed: the input cannot occur; this log's row 39 wording corrected |
| 43 | The pre-copy `Lstat` no longer changes any outcome; the deferred check covers it | code Nit | True by the reviewer's surviving probe mutant | not changed: kept as a fast path that skips copying a bundle whose executable is gone, with no change in outcome |
| 44 | `_ = source` dead assignment in `claude_bundle_test.go` | code Nit | True | not changed: test-only style |
| 45 | The row-35 assertion does not compare the shown digest with the report's `live.summary.plan` | code Nit | True | not changed: the conformance missing-approval tests and corpus cases already hold that the shown plan is the reported one, through the same code path |
| 46 | `case o.Approve == "" && !o.ApproveSet` inside the `!missing` branch can never match | code Nit | True, and older than this PR | not changed: dead but harmless; left for a later cleanup |
