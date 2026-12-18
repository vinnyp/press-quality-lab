# Phase 7 PR2 (the trial loop): build review log

**Plan:** `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`, second pull request (U6 to U8).

**Mode:** build. **Range reviewed:** `origin/main..c6eeca2d`. **Fixes:** round 1 `b8bd8eff`, `d42fa00e`, `86ef5c6a`; round 2 `673e7269`, `26e9cbbb`, `cdb4bab6`, `e85ea3c1`, `23618c59`; owner readings `71a419c3`, `2cfddbc6`, `a6ab5db2`, `37ed1979`; rounds 4 to 9 `bc15065c`, `e7c4360f`, `1f0b315b`, `9ca1c51f`, `1e34c2eb`, `84285bf0`, `4a096346`, `e56d53ae`, `9d896e7c`. **persona-version:** cache/1.4.0.

**Design round:** none for this pull request. The trial loop was designed in the plan, which had its own reviews (`docs/agent-reviews/2026-12-17-phase7-build-plan-reviews.md`).

**Outcome:** passed after nine rounds. Every Blocker and Major is fixed, or decided by an owner reading recorded in the steering 1.0 errata (E-3 to E-10). Findings 18 to 22, 35, 41 and 72 are not changed, each with its reason below; finding 41 is carried to the live driver's unit. Two properties stay UNPROVEN by mutation: the helper-close wait not holding the observation lock (a mutant deadlocks instead of failing) and the unreachable `tearingDown` guard.

**tier-rationale:** code and test lenses always run. Security ran because the gateway decides what reaches a live subject and scans for a subscription credential. The measurement lens ran because the change decides which trials count. No other lens applies: there is no schema, no new public interface, no deployment and no performance claim.

**Per-lens runtime:**

- peer-code-reviewer: runtime=agy (gemini-4-neon-high), rc 0
- peer-test-reviewer: runtime=agy, rc 124 twice. The output was cut off at the time limit, so this run is not a pass. Its findings were checked as claims. It was run again on the finished code (`86ef5c6a`) as a Claude `peer-test-reviewer` in round 2.
- peer-security-reviewer: runtime=agy (gemini-4-neon-high), rc 0
- peer-experiment-reviewer: runtime=Claude. This persona is not available to the different-model route.

Round 2, on `86ef5c6a`, each reviewer in its own clone of the repository:

- peer-test-reviewer: runtime=Claude, over `origin/main..86ef5c6a`. The brief named the fix and test files written by the same pass and asked for their mutants to be run again.
- peer-code-reviewer: runtime=Claude, over the fixes only, `c6eeca2d..86ef5c6a`, checking seven claims the fixes make.

The source repository was unchanged around round 2 (`repo-state-check compare` exit 0).

Round 3, on `23618c59`: peer-code-reviewer, runtime=Claude, over the round 2 fixes only, `86ef5c6a..23618c59`, in its own clone. It ran nine mutants through `mutation-verify.sh` with knock-outs; all were caught. The source repository was unchanged around it.

Round 4, on `a6ab5db2`: peer-code-reviewer, runtime=Claude, over the builds for the owner's readings, `23618c59..a6ab5db2`, in its own clone. Nine mutants through `mutation-verify.sh` with knock-outs; all caught. The source repository was unchanged around it.

The owner ruled on the five readings on 2026-12-17; they are entries E-3 to E-7 of `docs/specs/steering-collection-1.0-errata.md`. Round 4 raised three more inputs, ruled the same day as E-8 to E-10.

Round 5, on `e7c4360f`: peer-code-reviewer, runtime=Claude, over `a6ab5db2..e7c4360f`, including the hand merge of two builds written in parallel. Thirteen mutants through `mutation-verify.sh` with knock-outs; all caught, two properties left UNPROVEN (the wait not holding the lock, and the error dedup). It reproduced a data race under `-race` that the gate does not run. The owner ruled the same day on the overlap of E-9 with a failed agent launch; it is recorded in E-9.

Round 6, on `1e34c2eb`: peer-code-reviewer, runtime=Claude, over `e7c4360f..1e34c2eb`, including a second hand merge. Eight mutants through `mutation-verify.sh` with knock-outs; seven caught, one survived (finding 61). A scratch test with a production-shaped relay client found the doubled fault text (finding 59).

Round 7, on `84285bf0`: peer-code-reviewer, runtime=Claude, over `1e34c2eb..84285bf0`. Six mutants through `mutation-verify.sh` with knock-outs; all caught. A temporary test with `RelayEnded` derived from the same error as `RelayError`, as production wires them, found the race in finding 65.

Round 8, on `4a096346`: peer-code-reviewer, runtime=Claude, over `84285bf0..4a096346`. Three mutants through `mutation-verify.sh` with knock-outs; all caught. Probes with a relay that ends right after the acknowledgement found findings 69 and 70.

Round 9, on `e56d53ae`: peer-code-reviewer, runtime=Claude, over `4a096346..e56d53ae`. Three mutants through `mutation-verify.sh` with knock-outs; all caught, and a fourth (the `ClientEnd` half) survived (finding 74). The fix for finding 73 is the reviewer's own proposed change; the orchestrator wrote its tests and broke each rule to check a test fails, three breaks, all caught.

The source repository was unchanged around the agy runs.

**First round:** `ce-code-review` on `ca53f88d` (run 20261217-141952-d9f85ad9). Verdict: ready with fixes. Fixed in `1bdc41d7` and `c6eeca2d`. Its own cross-model step was not used, because agy and codex run here only through the agent-dispatch commands.

Codex wrote the fixes and their tests, each build in its own worktree. The orchestrator read every diff and landed it.

## Verify-the-reviewer dispositions

`CR` is the first round. Each finding was checked against the code or the sealed text before it was acted on.

| # | Severity | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|---|
| 1 | P1 | A call's arguments reached the subject before they were scanned for the Claude credential | CR | Reproduced | Fixed in `c6eeca2d` |
| 2 | P2 | A call waiting for its relay window was still sent after the trial had stopped | CR | Reproduced | Fixed in `c6eeca2d` |
| 3 | P2 | Refusal tests accepted any error | CR | Confirmed | Fixed in `1bdc41d7` |
| 4 | Major | A trial that ends at a limit can be errored as `gateway_failure` by its own teardown, and so be replaced instead of counted | measurement | Confirmed in the code against LS28 and LS30. The scripted agent cannot cause it; a live one would | Fixed in `b8bd8eff` |
| 5 | Minor | An agent that reports `harness_stop` or `interrupt` with no evidence gives a scored trial | measurement | Confirmed | Fixed in `b8bd8eff` |
| 6 | Medium | An unknown end kind became `gateway_failure` instead of an engine fault | security | Confirmed | Fixed in `b8bd8eff` |
| 7 | Nit | Evidence with no launch row is dropped silently before the prompt | measurement | Confirmed | Fixed in `b8bd8eff` |
| 8 | High, Major | The call scan searched raw JSON, so one escaped character hid the credential; the tool name was not scanned | security, code | Confirmed against `steeringExchangeCredential`, which scans decoded values | Fixed in `d42fa00e` |
| 9 | High | A `tools/call` before the prompt reached the subject | security | Confirmed. LS24 serves only `initialize` and `tools/list` during a launch | Fixed in `d42fa00e` |
| 10 | Major | An interrupt and the subject's shutdown ran at once, so the agent could receive `result: null` first | code | Confirmed by reading | Fixed in `d42fa00e` |
| 11 | Major | A pool's sequence number was written before the last launch checks, and launch-time store errors were not engine faults | code | Confirmed against `json-shapes.md` §21. The early write was already on `main` | Fixed in `d42fa00e` |
| 12 | Gate failure | `internal/steering` gained a start-up task, which `TestLinuxInitialisationTasks` refuses | full check | Confirmed; caused by `ca53f88d` | Fixed in `d42fa00e` |
| 13 | Blocker | No test failed when the run ignored an agent that may still be running | test (cut off) | Confirmed: the rule works and had no run-level test | Tests added in `b8bd8eff` |
| 14 | Major | No test failed when the run ignored an interrupt that arrived while a trial was stored | test (cut off) | Confirmed | Tests added in `b8bd8eff` |
| 15 | Major, Minor | `api_retry` followed by `model_service`, a call withheld after an earlier one, and a failed prompt mark with an interrupt had no test | test (cut off) | Confirmed | Tests added in `b8bd8eff` |
| 16 | Minor | An interrupt during a finished trial's teardown makes that trial errored | measurement | True. LS30 says "during the trial", and the sealed text does not say whether teardown is part of it | Owner reading E-5 (2026-12-17): the trial keeps its end. `2cfddbc6` |
| 17 | Minor | A helper that disconnects cleanly before any call leaves no evidence, so the trial counts as not held | measurement | True, and already on `main`. LS30 has no row for it | Owner reading E-6 (2026-12-17): `gateway_failure`. `2cfddbc6` |
| 18 | Minor | When the request bound is reached while the subject starts, `launch_subject` is recorded | measurement | True. It follows LS30's table order, and the run stops the same way | Not changed: the subject's failed start gives `launch_subject`, which LS30 orders before `launch_helper`; E-10 keeps the request bound itself `launch_helper` |
| 19 | Minor | A relay window that fails to open leaves a `forwarded` journal entry for a call never sent | code | True. The relay has ended, so the trial is already errored at run level | Not changed |
| 20 | Low | The `relay_failure` exemption holds even if a credential is reported afterwards | security | True. That call's arguments were scanned on arrival and the relay has ended | Not changed |
| 21 | Nit, Low | `stopAgent` has no nil check on one path | code, security | The agent is never nil there | Not changed |
| 22 | Nit | A call withheld after the trial's end leaves no trace | measurement | True, and intended: nothing after the end is counted | Not changed |
| 23 | Major | The new diagnostic line is masked without the Claude credential, so an agent's stop error could print it | round 2 code | Reproduced by the reviewer; confirmed in `steeringTrialDiagnostic`, whose masker never holds that credential | Fixed in `e85ea3c1` |
| 24 | Major | A relay fault acknowledged when the lifetime window closes no longer errors the trial, while the same fault on a tool-call window does | round 2 code | Confirmed: `transportFailed` is silent once the end is fixed, and teardown always runs after it. A subject stopped mid-request leaves no such fault | Fixed in `e85ea3c1` |
| 25 | Minor | Nothing tests that the interrupt is recorded before the subject is closed | round 2 code, test | Confirmed; the test reviewer reports the mutant may be equivalent at trial level | Not added. No trial-level test can see the order: any later report records the interrupt, and the subject's empty answer at teardown is already withheld (`d42fa00e`). The helper keeps its own test |
| 26 | Minor | `interrupt` or `harness_stop` with only an `api_retry` row is not an engine fault | round 2 code | Confirmed against LS29 and LS30 | Fixed in `26e9cbbb` |
| 27 | Minor | A tool call before the prompt is recorded as `launch_helper`; LS21 forwards "every other call" and LS30's `launch_helper` names other evidence | round 2 code | The code follows LS24 step 7, which serves only `initialize` and `tools/list`. No sealed text names this input | Owner reading E-7 (2026-12-17): `launch_helper`, as built |
| 28 | Nit | Teardown calls of `transportFailed` cannot add a row; comments on `transportFailed` and `LaunchOptions.End` are incomplete | round 2 code | Confirmed | Fixed in `e85ea3c1` |
| 29 | Major | LS30's row order is pinned for 2 of 12 adjacent pairs; `TestTrialLogRowTiming` takes its expected row from the code under test | round 2 test | Confirmed by the reviewer's mutants (3 swaps survive the full suite in both builds) | Tests added in `cdb4bab6` |
| 30 | Major | A helper serve failure before the prompt has no test | round 2 test | Confirmed by mutant | Test added in `673e7269` |
| 31 | Major | `TestSteeringLoggedUnmappedLaunchEvidence` passes when the prompt is sent anyway | round 2 test | Confirmed by mutant | Tests added in `cdb4bab6` |
| 32 | Minor | No test sets `RelayEnded`; the interrupt and relay rechecks before the mark are untested | round 2 test | Confirmed by mutants | Tests added in `cdb4bab6` |
| 33 | Minor | The trial token's mask, the whole evidence list in `assertLoggedTrial`, the journal's copies of a call's slices, and stop counts that pin teardown's extra call | round 2 test | Confirmed | Tests added in `cdb4bab6` and `23618c59` (callback copies). The scripted test's total stop count stays: its agent cannot tell an evidence stop from teardown's without a race, which a five-times run showed |
| 34 | Major | A trial holding both `request_bound` and an earlier run-level row stops the run as `run_error`; LS31 puts `request_bound` first | round 2 test | Confirmed against LS31's order, but the sealed oracle (`oracle.py` `errored_row` and `trial_stop`) decides it as the code does: `run_error`. Already on `main` | Owner reading E-4 (2026-12-17): follow the oracle, as built |
| 35 | Nit | `steeringServeError`, `steeringEndedServeError` and `steeringWithoutWithheld` walk errors the same way | round 2 code | True | Not changed: each keeps a different set of errors, and the tests pin all three |
| 36 | Major | A relay fault on the lifetime window is `gateway_failure` with no sealed text naming it, and it is recorded after the end although `pql` learns of it during the trial | round 3 code | True: LS30 names no row, and the fault frame arrives during the trial | Owner reading E-3 (2026-12-17): `gateway_failure`, stopping the trial at once. `a6ab5db2` |
| 37 | Minor | A relay `unknown relay invocation` close error becomes a trial row | round 3 code | Confirmed in `internal/relay/handler.go` and the relay client | `a6ab5db2` |
| 38 | Minor | An agent-reported `harness_stop` is accepted when its only row was added by teardown after the end | round 3 code | Confirmed | `2cfddbc6` |
| 39 | Nit | `TestSteeringLoggedConcurrentCauses` was weakened to at least one stop; the loop gives exactly two | round 3 code | Confirmed by the reviewer's trace | `2cfddbc6` |
| 40 | Nit | The diagnostic's second credential check, after masking, has no realistic trigger | round 3 code | True: masking writes asterisks | Kept as defence in depth, with a comment. `2cfddbc6` |
| 41 | Risk | An engine fault's error is printed by `cmd/pql/main.go` with only the subject masker, so a stop error holding the Claude credential could reach standard error | round 3 code | True, and already on `main`. No released build has a live agent | Not changed here. The live driver's unit gives terminal output a masker holding the Claude credential before the first live run |
| 42 | Gate | `TestScaling` in `internal/judge` failed in both test parts of the full check on `23618c59` | full check | The package is unchanged by this branch. Alone it passed at 21x against a limit of 40; the machine was running three check parts, a reviewer's mutants and the secret scan | Not a defect. The final full check ran with nothing else heavy beside it |
| 43 | Major | A helper that closes cleanly just before the prompt-sent mark is never noticed; the prompt goes to a Claude Code with no tools | round 4 code | Confirmed: `Serve` returns nil on EOF and the check reads the mark once | Owner reading E-9 (2026-12-17): the launch fails as `launch_helper`. `e7c4360f` |
| 44 | Major | An "unknown relay invocation" at a tool-call close is an engine fault but leaves the agent running until its own end | round 4 code | Confirmed: no row, so the stop channel never closes | The agent is stopped on an engine fault, with no row. `bc15065c` |
| 45 | Minor | The detached unknown-close route reaches the run only through the relay client failing, shown to the operator as a relay fault | round 4 code | Confirmed in `internal/unconfined/relay_client.go` | End-to-end test added; the message names the cause. `bc15065c` |
| 46 | Minor | Claude Code exiting with no result while its helper closes can be read as `gateway_failure` or `no_result` | round 4 code | True: the outcome depended on which pql noticed first | Owner reading E-8 (2026-12-17): wait up to 5 s, Claude Code's own end wins. `e7c4360f` |
| 47 | Minor | A relay fault before the prompt is always `launch_helper`; `launch_relay` and `launch_subject` could apply | round 4 code | True | Owner reading E-10 (2026-12-17): the row of the launch step in progress. `e7c4360f` |
| 48 | Minor | A credential-scan engine fault now also adds `gateway_failure` through the lost-helper check | round 4 code | Confirmed | The check is skipped when an engine fault is held. `bc15065c` |
| 49 | Nit | The `tearingDown` part of the lost-helper check cannot be reached by a test | round 4 code | Confirmed: its mutant survived | Kept, with a comment saying why. `bc15065c` |
| 50 | Nit | The same engine-fault error is joined into the result two or three times | round 4 code | Confirmed | Joined once. `bc15065c` |
| 51 | Major | The engine stop calls the agent's Stop while its Launch still runs, against the Agent contract; a data race under `-race` | round 5 code | Reproduced: two data-race reports in five runs of `TestSteeringLoggedUnmappedLaunchEvidence` | The engine stop is armed only after the prompt. `1e34c2eb` |
| 52 | Minor | A relay engine fault before the prompt ends as exit 70 or a stored `launch_relay` failure, by timing | round 5 code | Confirmed by reading `addCurrentLaunchRows` and the cause watcher | The engine fault is checked first on both paths. `1e34c2eb` |
| 53 | Minor | No test reaches the relay engine-fault guard in `reportLocked` | round 5 code | Confirmed: its mutant survived | Test added. `1e34c2eb` |
| 54 | Minor | The error dedup helper keeps no duplicate any test relies on | round 5 code | Confirmed: its mutant survived; the one copy comes from elsewhere | Removed (`1f0b315b`) |
| 55 | Minor | A request bound before the prompt became `launch_relay` or `launch_subject` at steps 2 and 3 | round 5 code | True; E-10 was about relay faults in E-3's sense | Restored to `launch_helper` at every step, and E-10 says so (`1f0b315b`). Tests: `9ca1c51f` |
| 56 | Minor | A helper that closes while Claude Code's own launch fails: `launch_helper` (E-9) or the agent's row | round 5 code | True: pql cannot tell it from the driver's cleanup | Owner reading 2026-12-17, added to E-9: the agent's row, as built |
| 57 | Minor | A launch row held at step 2 or 3 does not stop the launch, which goes on to start Claude Code and can charge its cost | round 5 code | Confirmed; older than this change, now reachable through E-10 | The launch fails right after step 3. `9ca1c51f` |
| 58 | Nit | The wait's interrupt and engine-stop cases are also covered by other paths | round 5 code | True | Kept as defence in depth |
| 59 | Minor | With the dedup helper removed, a real relay client's fault appears twice in the error: teardown and the observation defer both return the same pointer | round 6 code | Confirmed by the reviewer's scratch test; the fixture's `Relay.Close` returned nil, unlike the real client | Joined once again, and the fixtures return the client's fault as the real client does. `84285bf0` |
| 60 | Minor | The observation defer reads the relay's fault twice; a failure between the reads drops the engine fault | round 6 code | Confirmed by reading | One read, through one helper used at all three sites. `84285bf0` |
| 61 | Minor | The second launch check's marker is not tested | round 6 code | Confirmed: its mutant survived | Test order added. `84285bf0` |
| 62 | Minor | A step-2 launch row lets step 3 start the subject's server before the launch fails | round 6 code | True; LS24 runs the steps in order and a failed step gives its row | The launch fails at step 2. `84285bf0` |
| 63 | Nit | A comment credits the wrong launch check with skipping the listener's setup | round 6 code | True | Corrected. `84285bf0` |
| 64 | Nit | A plain Launch error also suppresses the helper-close row, beyond E-9's wording | round 6 code | True | Kept: a plain Launch error is reported as itself and is not hidden behind `launch_helper`; a comment says so (`84285bf0`, wording `4a096346`) |
| 65 | Major | The observation defer reads the relay's fault, then its end; a fault landing between the two is stored as `relay_failure` or `launch_relay` and the engine fault is lost | round 7 code | Confirmed by the reviewer's temporary test; the fixtures had modelled the two reads as independent | The end is read first and passed on, so the fault read after it always sees the fault. `4a096346` |
| 66 | Minor | A step-2 launch failure leaves the trial's lifetime window open | round 7 code | Confirmed: the open path did not close it, unlike the subject-start failure path | The window is closed after the lock is released. `4a096346` |
| 67 | Nit | A test message names step 3 for a step-2 row | round 7 code | True | Corrected. `4a096346` |
| 68 | Nit | A comment calls a plain Launch error an engine fault | round 7 code | True: nothing types it so | Reworded. `4a096346` |

| 69 | Major | Closing the lifetime window after a step-2 failure fails when the relay itself has ended, turning a stored `launch_relay` failure into a run-ending engine fault | round 8 code | Confirmed by the reviewer's probe: the real client answers every call with its end | A close that fails only because the relay ended is taken as already reported (`e56d53ae`) |
| 70 | Major | The same close wraps a relay-carried engine fault so the run prints `relay_fault` twice and no longer names the cause | round 8 code | Confirmed by the same probe | Fixed by the same change; a test row counts `relay_fault` once (`e56d53ae`) |
| 71 | Minor | No test covers a failed close becoming an engine fault | round 8 code | Confirmed: its mutant survived | Test row added (`e56d53ae`) |
| 72 | Nit | Nothing marks the opened-window wrapper as consumed only by the gateway start | round 8 code | True | Not changed: the type's comment already says the caller closes the window |

| 73 | Major | The subject-start (step 3) close has the same flaw: a relay that ended aborts the run as an engine fault | round 9 code | Confirmed by the reviewer's throwaway test | The step-3 path uses the same relay-ended check, and a test row covers it (`9d896e7c`) |
| 74 | Minor | No test reaches the `ClientEnd` half of the relay-ended check | round 9 code | Confirmed: its mutant survived | Rows for a cancelled relay at steps 2 and 3 (`9d896e7c`) |
| 75 | Minor | The failed-close row used an error the real client never returns there | round 9 code | True: a real close timeout comes back as the relay's own fault | The row now returns "close already pending", which the client does return (`9d896e7c`) |
| 76 | Nit | A comment credits the launch row with reporting a relay end that can happen during the close | round 9 code | True | Reworded to name the run-level relay end (`9d896e7c`) |
