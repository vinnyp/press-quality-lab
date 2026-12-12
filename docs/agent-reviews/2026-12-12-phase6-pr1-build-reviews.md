# Phase 6 PR1 (steering units U1 to U4): build review log

PR1 of `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md` groups U1 to U4: the steering kit's scripts and ledger checks, the gateway that serves a subject's MCP tools to an agent over a framed local socket, the steering probe that drives a pinned agent through that gateway, and the relay probe. U5, the paid probe, is not in this pull request; it runs only after the owner approves its count and cost.

The change went through two review rounds after the per-unit builds and a simplify pass. Every finding was checked against the code before it was acted on. Every fix was written by codex in its own worktree, gated by `./gate.sh`, and committed to the branch by the orchestrator.

## Round 1 (build, `ce-code-review`)

- **Reviewers:** correctness, project standards, testing, maintainability, security, reliability and learnings, run as Claude reviewers; and an independent cross-model pass on codex (independence verified; the peer's reasoning effort was requested as high and not confirmed by its receipt).
- **Range:** `origin/main..e0c1b11e`, the four units plus the simplify commit.
- **Result:** six findings after merge; the validator confirmed all six. Verdict: not ready.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 1 | P0 | The steering ledger test passed without evaluating anything when the kit was absent. | Yes: the loop `continue`d past a missing kit and the test reported a pass. | Fixed in 8035455e: the test skips and says the ledger was not evaluated. |
| 2 | P1 | A single trial could exceed the approved spending ceiling: the gate checked the running total only after a trial. | Yes. | Fixed in 8035455e: the planned trials times the per-trial cap must fit the ceiling before any trial starts, and the cap is printed with the approval line. Tightened in round 2, row 10. |
| 3 | P1 | The gateway's mask skipped JSON numbers, so a numeric credential was served in clear. | Yes. | Fixed in 7854d784: numbers are masked, and a masked number is served as a string. |
| 4 | P2 | The gateway's invalid-request and end-reason branches survived mutation. | Yes. | Fixed in 7854d784 with rows for each branch. The end-reason rows were later corrected in round 2, row 3. |
| 5 | P2 | The spending gate's missing-cost and plan-complete branches had no test. | Yes. | Fixed in 8035455e. |
| 6 | P2 | A faulted subject answer was served as `result: null` and journaled as forwarded. | Yes. | Fixed in 7854d784: an answer of no known kind is refused with a fixed text and journaled `subject_faulted`. Widened in round 2, row 4. |

Two further changes came out of applying these. 4b745d88 keeps a response that the masking walk makes too large for one frame on the connection, as a too-large tool error, and refuses a server config that leaves any fixed text empty. 5736325e updates the probe's helper test for that config rule. The gate had stayed green when 4b745d88 broke the helper test, because the gate compiles the `steering_probe` tests but does not run them (plan KTD9). Every later fix brief therefore ran `go test -tags=steering_probe ./internal/steeringprobe/...` before the gate.

## Round 2 (build, different model)

- **Reviewers:** `peer-code-reviewer`, `peer-test-reviewer` and `peer-security-reviewer` on agy, briefed with paths (`review-gate brief --for cross-model`), range `origin/main..5736325e`. All three returned rc 0 with non-empty bodies.
- **Lenses:** code and test (Tier 1); security (Tier 2: the gateway masks credentials and enforces a spending ceiling). No other lens applies: the change adds no schema, no public interface and no deployment.
- **Verdict:** each reviewer would ship after its blockers were fixed.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 1 | Blocker | The probe masked a capture by encoding it to JSON, masking the text, then decoding it. Encoding escapes `&`, `<` and `>`, so a credential containing them was written in clear; a numeric credential inside raw JSON became unquoted stars and broke decoding. | Yes, by reading `RunTrials`. | Fixed in c5b3ff28: every string field is masked directly, and raw JSON is decoded with numbers kept, masked (keys, strings and numbers) and re-encoded without HTML escaping. Rows HTML, Number and Escaped, plus check-evidence masking. |
| 2 | Blocker | `TestReadOnlyRelaySubject` asserted nothing about the forwarded reply, so a masker with no credentials passed. | Yes. | Fixed in 9b934e5c: the reply must be a non-error result holding the masked form and no form of the fixture credential, and the journal must read `forwarded` then `refused_outside_forwarded_set`. |
| 3 | Major | After a call times out, the MCP client ends the subject and answers every later call with `ServerEnded` and the stored end reason, not `Timeout`. The gateway classified those later calls as past the bound, and two test rows fixed that wrong contract in place. | Yes: `internal/mcp/client.go`, `Call` and the timeout branch of the exchange. | Fixed in 668d96b7: only `Timeout` is past the bound (and marks the subject exited); `ServerEnded` or `Crashed` is subject gone. A real-process test calls a hanging tool, then a normal one. |
| 4 | Major | A reply preceded by a malformed or foreign line comes back with a valid kind and `Faulted` set; the gateway ignored `Faulted`. | Yes: the exchange records the fault and continues to the reply. | Fixed in 668d96b7: `Faulted` is refused whatever the kind. |
| 5 | Major | When the client returned an error together with a timeout, crash or cut, the gateway returned the fixed tool error and dropped the error. | Yes. | Fixed in 668d96b7: the outcome is recorded, then the error ends `Serve`. |
| 6 | Major | The read-only probe's setup left out parts of what `pql` passes: credential forms, Basic-pair masking, the subject's environment values and pacing. | Yes, against `cmd/pql/live_source.go`. | Fixed in 9b934e5c, with a unit row for each. A subject file that declares `response_credentials` is refused, because the probe does not learn credentials from responses. |
| 7 | Major | `ReadOnlyForwarded` checked a configured subset but returned every read-only tool. | Yes. | Fixed in c5b3ff28. |
| 8 | Major | The probe set's cleanups ran the 5-second wait on the serving goroutine before closing the listener. | Yes: cleanups run in reverse order of registration. | Fixed in c5b3ff28. |
| 9 | Medium | `scan.sh` flagged a test variable in `internal/gateway/server_test.go`. | Yes: the scan failed. | Renamed in 668d96b7. The same rule later flagged a constant added in 9b934e5c, which 61adbe6d renamed. The branch history still holds both lines, so 010e2589 allows those two findings in `.gitleaksignore` by fingerprint. |
| 10 | Low | After an earlier trial overshot its cap, the next trial could still carry the total past the ceiling. | Yes. | Fixed in c5b3ff28: a trial does not start when the spent total plus its cap would exceed the ceiling. |
| 11 | Low | `Listen` accepted an empty token. | Yes. | Fixed in 092b976a. |
| 12 | Minor | Masking walked object keys in map order, so two keys that mask to the same text resolved differently from run to run. | Yes. | Fixed in 092b976a: keys are walked in sorted order. |
| 13 | Minor | A `tools/call` whose params, name or arguments had the wrong shape was accepted. | Yes. | Fixed in 092b976a: answered with -32602 before the subject is called. |
| 14 | Minor | Nothing checked at setup that the tool list fits in one frame. | Yes. | Fixed in 092b976a. |
| 15 | Test gaps | Untested: `error_result` forwarding, key masking, an oversized RPC error, the at-limit result size; `Prepare`'s refusals; report containment; the canary's `result` events; the relay refusal kind; `readProbeEnvironment` and `gatewayChecks`; the count-limited plan. | Yes: each named branch had no row. | Rows added in 092b976a (gateway), 4d90990c (probe) and c5b3ff28 (count-limited plan). No row exposed a production defect. |
| 16 | Test flake | `TestServerSubjectProtocol` used a 1-second call bound under `-race`. | Yes. | Fixed in 668d96b7: real-process calls use a 10-second bound; only the hang uses a short one. |
| 17 | Minor | The helper's `CloseWrite` could race; stdout and stderr have no byte cap; a scientific-notation cost is refused; `relay_probe.go` does not check the build path; a `null` arguments value was accepted. | Partly: the `null` case is closed by row 13. | Deferred: the probe is a test-only, owner-run harness with a ceiling on spend; none of these lets a credential out or lets spending pass the ceiling. |
| 18 | Low | The relay sink does not learn credentials a response issues. | Yes. | Closed by row 6: such a subject is refused. |

No Blocker or Major remains open.

## Independent mutation checks

The same codex pass wrote each fix and the tests that check it, so the tests that guard the four most load-bearing fixes were re-checked by the orchestrator with `mutation-verify.sh`, serially and in place on 010e2589, each with a knock-out that deselects only the hazard test or row (`go test -v -count=1 <one package>` plus `-skip '^Name$'` or `-skip '^Name$/^row$'`, scope shown by exactly one fewer `=== RUN ` line). No control mutant was run, so each matched text's specificity rests on the knock-out alone.

| Rule | Mutation | Verdict and matched text | Knock-out |
|---|---|---|---|
| A call after the subject ended is `subject_gone` | `server.go`: `case answer.ServerEnded \|\| answer.Crashed:` → `case answer.Crashed:` | CAUGHT, `server_process_test.go:181: later result =` | `-skip '^TestServerSubjectTimeoutThenGone$'`: exit 0 on the mutant, text gone |
| A faulted reply is refused whatever its kind | `server.go`: `case answer.Faulted \|\| (answer.Kind` → `case (answer.Kind` | CAUGHT, `server_test.go:214: result = {}` | `-skip '^TestServerCallEnds$/^Faulted$'`: exit 0, text gone |
| No trial starts whose cap would cross the ceiling | `approval.go`: removed `\|\| new(big.Rat).Add(sum, cap).Cmp(ceiling) > 0` | CAUGHT, `probe_test.go:161: calls=2 stop="cost_ceiling" err=""; want calls=1 stop="cost_ceiling"` | `-skip '^TestApprovalLimits$/^OvershotCap$'`: exit 0, text gone |
| A numeric credential inside raw capture JSON is masked | `runner_support_test.go`: the number branch's `masked != value.String()` → `false && …` | CAUGHT, `runner_test.go:165: unmasked credential in` | `-skip '^TestRunnerMasksCaptures$/^Number$'`: exit 0, text gone |

## Mutation record for the added rule tests

`CODING_STANDARDS.md` asks for the mutation that broke each added rule and the test that failed on it. Each row below was run by the codex pass that wrote the test, one mutation at a time, with the named test or row as the command (`go test -count=1 [-tags=steering_probe] <package> -run '<test>'`), and the test passed again once the rule was restored. These are the author's runs; the independent checks above re-ran four of them with a knock-out.

**Round 1 fixes**

| Test | Mutation | Failure |
|---|---|---|
| `TestServerNumericCredential/{CallResult,RPCData,SchemaDefault,Array}` | Numeric masking disabled | served `482913775` instead of `"*********"` |
| `TestServerCallEnds/{Faulted,UnknownKind}` | Kind check bypassed | `result = null` |
| `TestServerInvalidRequests/{FractionID,ObjectID,BoolID,Version}` | Each id or version guard bypassed, separately | `result:{}` instead of -32600 |
| `TestServerInvalidRequests/StringParams` | Params refusal bypassed | tool refusal instead of -32602 |
| `TestApprovalLimits/ExactBudget` | Equality rejected | `calls=0`, want 4 |
| `TestApprovalLimits/ExcessBudget` | Budget comparison reversed | `calls=4`, want 0 |
| `TestApprovalLimits/ShortPlan` | Trial count used instead of the smaller of count and names | budget refused, want two calls |
| `TestApprovalLimits/{MissingCap,ZeroCap,NegativeCap,InvalidCap}` | A valid cap substituted | `calls=1`, want 0 and the cap error |
| `TestApprovalLimits/{MissingCost,InvalidCost}` | Success returned | `plan_complete`, want `cost_unknown` |
| `TestApprovalLimits/CallbackError` | Success returned | `plan_complete`, want `trial_error` |
| `TestApprovalLimits/ExactCount` | `>=` changed to `>` | `plan_complete`, want `trial_count` |
| `TestApprovalLimits/Ceiling` | Running ceiling check disabled | five callbacks, want three |
| `TestServerRequiresFixedTexts` (seven rows) | Each field's check removed | `empty <field>: error = <nil>` |
| `TestServerCallFrameSize/MarkupFits` | HTML escaping restored in masking, then in response encoding | too-large error instead of the whole result |
| `TestServerCallFrameSize/EnvelopeExceeds` | Frame-overflow substitution removed | `Serve: gateway frame exceeds bound` |

**Round 2 fixes**

| Test | Mutation | Failure |
|---|---|---|
| `TestServerCallEnds/Timeout` | Timeout left out of the subject-exited state | `SubjectExited:false` |
| `TestServerCallEnds/{EndedTimeout,EndedCeiling}` | Stored end reason classified as past the bound | result text `"late"` |
| `TestServerCallEnds/Faulted` | `Faulted` ignored | result `{}` |
| `TestServerCallError` (timeout, crash and cut rows) | Client error swallowed | `Serve error = <nil> want synthetic teardown failure` |
| `TestServerSubjectTimeoutThenGone` | Stored timeout reused for the later call | later result contained `"late"` |
| `TestRunnerMasksCaptures/HTML` | Masking by encoded text restored | `unmasked credential in report.json` |
| `TestRunnerMasksCaptures/Number` | Masking by encoded text restored | `invalid character '*' looking for beginning of value` |
| `TestRunnerMasksCaptures/Escaped` | Masking by encoded text restored | `unmasked credential in report.json` |
| `TestRunnerMasksCaptures` (evidence) | Check-evidence masking removed | credential in the report |
| `TestReadOnlyForwarded` | Every read-only tool returned | `map[echo_result:1 read_other:1]` |
| `TestApprovalLimits/OvershotCap` | Cap check before each trial removed | `calls=2`, want one |
| `TestApprovalLimits/Count` | All names used for the plan | `planned trial budgets exceed PQL_PROBE_CEILING_USD` |
| `TestListenerClosesBeforeWait` | Original cleanup order restored | `serving wait ran before listener close` |
| `TestReadOnlyRelaySubject` | Masker built with no credentials | reply held the fixture credential |
| `TestReadOnlySetup/{form,basic_pair,environment,pacing,response_credentials}` | Each setting dropped, separately | the row's mask or relay assertion |
| `TestServerInvalidRequests` (params, name and arguments rows) | Validation bypassed | a result instead of -32602 |
| `TestServerAnswerBranches/ErrorResult` | `error_result` refused | `"faulted"` instead of the masked error result |
| `TestServerAnswerBranches/RPCSize` | Error bytes left out of the size check | `response = null` |
| `TestServerAnswerBranches/AtLimit` | `>` changed to `>=` | `"large"` instead of `{"ok":true}` |
| `TestServerCredentialKeys/{result,rpc_error,schema}` | Key masking disabled | served frames held the credential key |
| `TestServerCredentialKeys/collision` | Key order reversed | `"first"` instead of `"last"` |
| `TestServerRPCErrorFrameBound` | Overflow handling bypassed, then `error` kept | the response assertion |
| `TestServerToolListFrameBound` | Bound relaxed by one byte | `oversized tool list: <nil>` |
| `TestListenRequiresToken` | Token check removed | `empty token: <nil>` |

The probe guard rows added in 4d90990c were each broken through a Go source overlay that changed one rule and left the tracked source unchanged:

| Test | File | Mutation (from → to) | Failure |
|---|---|---|---|
| `TestPrepareRefusals/NeitherCredential` | `internal/steeringprobe/launch.go` | `(c.APIKey == "") == (c.SubscriptionToken == "")` → `false && (c.APIKey == "") == (c.SubscriptionToken == "")` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/BothCredentials` | `internal/steeringprobe/launch.go` | `(c.APIKey == "") == (c.SubscriptionToken == "")` → `false && (c.APIKey == "") == (c.SubscriptionToken == "")` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/RelativeExecutable` | `internal/steeringprobe/launch.go` | `!filepath.IsAbs(c.Executable)` → `false && !filepath.IsAbs(c.Executable)` | `probe_test.go:317: launch=&{<local-path> -p --input-format stream-json --output-format stream-json --verbose -…` |
| `TestPrepareRefusals/BROKEN` | `internal/steeringprobe/launch.go` | `!ok \|\| key == "" \|\| strings.ContainsAny(pair, "\x00")` → `false && (!ok \|\| key == "" \|\| strings.ContainsAny(pair, "\x00"))` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/=value` | `internal/steeringprobe/launch.go` | `!ok \|\| key == "" \|\| strings.ContainsAny(pair, "\x00")` → `false && (!ok \|\| key == "" \|\| strings.ContainsAny(pair, "\x00"))` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/PROFILE=valueNUL` | `internal/steeringprobe/launch.go` | `!ok \|\| key == "" \|\| strings.ContainsAny(pair, "\x00")` → `false && (!ok \|\| key == "" \|\| strings.ContainsAny(pair, "\x00"))` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/HOME` | `internal/steeringprobe/launch.go` | `reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_T…` → `(reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_…` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/PATH` | `internal/steeringprobe/launch.go` | `reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_T…` → `(reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_…` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/CLAUDE_CONFIG_DIR` | `internal/steeringprobe/launch.go` | `reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_T…` → `(reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_…` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/ANTHROPIC_API_KEY` | `internal/steeringprobe/launch.go` | `reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_T…` → `(reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_…` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/ANTHROPIC_AUTH_TOKEN` | `internal/steeringprobe/launch.go` | `reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_T…` → `(reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_…` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestPrepareRefusals/CLAUDE_CODE_OAUTH_TOKEN` | `internal/steeringprobe/launch.go` | `reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_T…` → `(reserved \|\| key == "ANTHROPIC_API_KEY" \|\| key == "ANTHROPIC_AUTH_…` | `probe_test.go:317: launch=&{/synthetic/claude -p --input-format stream-json --output-format stream-json --verb…` |
| `TestAPIKeyExcludesOAuth` | `internal/steeringprobe/launch.go` | `env["ANTHROPIC_API_KEY"] = c.APIKey` → `env["ANTHROPIC_API_KEY"] = c.APIKey  env["CLAUDE_CODE_OAUTH_TOKEN"] = …` | `probe_test.go:349: API-key launch contains OAuth token variable` |
| `TestReportContainment/Inside` | `internal/steeringprobe/report.go` | `rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)…` → `false && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.S…` | `probe_test.go:393: error=<nil>; want "report directory is inside repository"` |
| `TestReportContainment/SymlinkIntoRepository` | `internal/steeringprobe/report.go` | `rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)…` → `false && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.S…` | `probe_test.go:393: error=<nil>; want "report directory is inside repository"` |
| `TestReportContainment/SiblingPrefix` | `internal/steeringprobe/report.go` | `rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)…` → `strings.HasPrefix(destination, root) \|\| (rel != ".." && !strings.Has…` | `probe_test.go:384: report directory is inside repository` |
| `TestReportContainment/InvalidStatus` | `internal/steeringprobe/report.go` | `c.Status != checkPassed && c.Status != checkFailed && c.Status != chec…` → `false && c.Status != checkPassed && c.Status != checkFailed && c.Statu…` | `probe_test.go:393: error=<nil>; want "invalid check status"` |
| `TestCanaryEventScope/ResultOnly` | `internal/steeringprobe/observations.go` | `if event.Type == "result" { 			var result string` → `if false && event.Type == "result" { 			var result string` | `observations_test.go:137: canary status = unknown, want failed` |
| `TestCanaryEventScope/SystemOnly` | `internal/steeringprobe/observations.go` | `if event.Type == "assistant" {` → `if event.Type == "assistant" \|\| event.Type == "system" {` | `observations_test.go:137: canary status = failed, want passed` |
| `TestCanaryEventScope/UserOnly` | `internal/steeringprobe/observations.go` | `if event.Type == "assistant" {` → `if event.Type == "assistant" \|\| event.Type == "user" {` | `observations_test.go:137: canary status = failed, want passed` |
| `TestCanaryEventScope/EmptyMarker` | `internal/steeringprobe/observations.go` | `marker == "" \|\| len(texts) == 0` → `len(texts) == 0` | `observations_test.go:137: canary status = failed, want unknown` |
| `TestProbeRelayStaging/WrongName` | `internal/unconfined/relay_probe.go` | `!filepath.IsAbs(path) \|\| filepath.Base(path) != "pql-relay"` → `!filepath.IsAbs(path)` | `relay_test.go:58: relay refusal = relay_unusable: resolved pql-relay path required; want relay_unusable "absol…` |
| `TestProbeRelayStaging/Symlink` | `internal/unconfined/relay_probe.go` | `filepath.Base(resolved) != "pql-relay"` → `false && filepath.Base(resolved) != "pql-relay"` | `relay_test.go:58: relay refusal = <nil>; want relay_unusable "resolved pql-relay path required"` |
| `TestReadProbeEnvironment/Route` | `internal/steeringprobe/sets_test.go` | `if !strings.Contains(c.route, "{marker}") {` → `if false && (!strings.Contains(c.route, "{marker}")) {` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_SESSION_ROUTE must contain {marker}"` |
| `TestReadProbeEnvironment/Executable` | `internal/steeringprobe/sets_test.go` | `if !filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs(c.output)…` → `if false && (!filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs…` | `sets_unit_test.go:80: error=<nil>; want "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and P…` |
| `TestReadProbeEnvironment/Output` | `internal/steeringprobe/sets_test.go` | `if !filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs(c.output)…` → `if false && (!filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs…` | `sets_unit_test.go:80: error=<nil>; want "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and P…` |
| `TestReadProbeEnvironment/Model` | `internal/steeringprobe/sets_test.go` | `if !filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs(c.output)…` → `if false && (!filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs…` | `sets_unit_test.go:80: error=<nil>; want "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and P…` |
| `TestReadProbeEnvironment/Prompt` | `internal/steeringprobe/sets_test.go` | `if !filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs(c.output)…` → `if false && (!filepath.IsAbs(c.launch.Executable) \|\| !filepath.IsAbs…` | `sets_unit_test.go:80: error=<nil>; want "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and P…` |
| `TestReadProbeEnvironment/MalformedTurns` | `internal/steeringprobe/sets_test.go` | `if err != nil \|\| turns <= 0 {` → `if false && (err != nil \|\| turns <= 0) {` | `sets_unit_test.go:80: error=<nil>; want "positive PQL_PROBE_MAX_TURNS required"` |
| `TestReadProbeEnvironment/ZeroTurns` | `internal/steeringprobe/sets_test.go` | `if err != nil \|\| turns <= 0 {` → `if false && (err != nil \|\| turns <= 0) {` | `sets_unit_test.go:80: error=<nil>; want "positive PQL_PROBE_MAX_TURNS required"` |
| `TestReadProbeEnvironment/NegativeTurns` | `internal/steeringprobe/sets_test.go` | `if err != nil \|\| turns <= 0 {` → `if false && (err != nil \|\| turns <= 0) {` | `sets_unit_test.go:80: error=<nil>; want "positive PQL_PROBE_MAX_TURNS required"` |
| `TestReadProbeEnvironment/MissingTurns` | `internal/steeringprobe/sets_test.go` | `if err != nil \|\| turns <= 0 {` → `if false && (err != nil \|\| turns <= 0) {` | `sets_unit_test.go:80: error=<nil>; want "positive PQL_PROBE_MAX_TURNS required"` |
| `TestReadProbeEnvironment/Set` | `internal/steeringprobe/sets_test.go` | `if c.set != "synthetic" && c.set != "read-only" {` → `if false && (c.set != "synthetic" && c.set != "read-only") {` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_SET must be synthetic or read-only"` |
| `TestReadProbeEnvironment/APIKey` | `internal/steeringprobe/sets_test.go` | `if c.apiKey == "" \|\| c.subscription == "" {` → `if false && (c.apiKey == "" \|\| c.subscription == "") {` | `sets_unit_test.go:80: error=<nil>; want "synthetic set requires PQL_PROBE_API_KEY and PQL_PROBE_SUBSCRIPTION_T…` |
| `TestReadProbeEnvironment/Subscription` | `internal/steeringprobe/sets_test.go` | `if c.apiKey == "" \|\| c.subscription == "" {` → `if false && (c.apiKey == "" \|\| c.subscription == "") {` | `sets_unit_test.go:80: error=<nil>; want "synthetic set requires PQL_PROBE_API_KEY and PQL_PROBE_SUBSCRIPTION_T…` |
| `TestReadProbeEnvironment/Steering` | `internal/steeringprobe/sets_test.go` | `if !json.Valid([]byte(c.steering)) {` → `if false && (!json.Valid([]byte(c.steering))) {` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_STEERING must hold the steering form configuration"` |
| `TestReadProbeEnvironment/CredentialValue` | `internal/steeringprobe/sets_test.go` | `if value == "" {` → `if false && (value == "") {` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_CREDENTIAL_VALUE required"` |
| `TestReadProbeEnvironment/Subject` | `internal/steeringprobe/sets_test.go` | `if !filepath.IsAbs(c.subject) {` → `if false && (!filepath.IsAbs(c.subject)) {` | `sets_unit_test.go:80: error=<nil>; want "absolute PQL_PROBE_SUBJECT required"` |
| `TestReadProbeEnvironment/MalformedBudget` | `internal/steeringprobe/sets_test.go` | `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); err != nil {` → `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); false && err != n…` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"` |
| `TestReadProbeEnvironment/ZeroBudget` | `internal/steeringprobe/sets_test.go` | `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); err != nil {` → `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); false && err != n…` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"` |
| `TestReadProbeEnvironment/NegativeBudget` | `internal/steeringprobe/sets_test.go` | `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); err != nil {` → `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); false && err != n…` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"` |
| `TestReadProbeEnvironment/MissingBudget` | `internal/steeringprobe/sets_test.go` | `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); err != nil {` → `if _, err := positiveDecimal(c.launch.MaxBudgetUSD); false && err != n…` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"` |
| `TestReadProbeEnvironment/CredentialKind` | `internal/steeringprobe/sets_test.go` | `default: 			return c, fmt.Errorf("PQL_PROBE_CREDENTIAL_KIND must be ap…` → `default:  c.apiKey = value` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_CREDENTIAL_KIND must be api-key or subscription"` |
| `TestReadProbeEnvironment/MalformedTools` | `internal/steeringprobe/sets_test.go` | `if err := json.Unmarshal([]byte(raw), &c.tools); err != nil {` → `if err := json.Unmarshal([]byte(raw), &c.tools); false && err != nil {` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_TOOLS: unexpected end of JSON input"` |
| `TestReadProbeEnvironment/WrongToolsType` | `internal/steeringprobe/sets_test.go` | `if err := json.Unmarshal([]byte(raw), &c.tools); err != nil {` → `if err := json.Unmarshal([]byte(raw), &c.tools); false && err != nil {` | `sets_unit_test.go:80: error=<nil>; want "PQL_PROBE_TOOLS: json: cannot unmarshal object into Go value of type …` |
| `TestReadProbeEnvironment/Synthetic` | `internal/steeringprobe/sets_test.go` | `c.set != "synthetic" && c.set != "read-only"` → `c.set == "synthetic"` | `sets_unit_test.go:85: PQL_PROBE_SET must be synthetic or read-only` |
| `TestReadProbeEnvironment/ReadOnlyAPI` | `internal/steeringprobe/sets_test.go` | `c.apiKey = value` → `c.apiKey = ""` | `sets_unit_test.go:102: environment={launch:{Executable:/synthetic/claude APIKey: SubscriptionToken: MCPConfig:…` |
| `TestReadProbeEnvironment/ReadOnlySubscription` | `internal/steeringprobe/sets_test.go` | `c.subscription = value` → `c.subscription = ""` | `sets_unit_test.go:102: environment={launch:{Executable:/synthetic/claude APIKey: SubscriptionToken: MCPConfig:…` |
| `TestGatewayChecksOffline/NotConnected` | `internal/steeringprobe/sets_test.go` | `full := connected` → `full := true` | `sets_unit_test.go:226: check={Name:gateway_full_tools_no_deferred Status:passed Evidence:connected=false tools…` |
| `TestGatewayChecksOffline/Connected` | `internal/steeringprobe/sets_test.go` | `full := connected` → `full := !connected` | `sets_unit_test.go:226: check={Name:gateway_full_tools_no_deferred Status:failed Evidence:connected=true tools=…` |
| `TestGatewayChecksOffline/MissingTool` | `internal/steeringprobe/sets_test.go` | `full = full && seen[name]` → `full = full && (seen[name] \|\| name != "")` | `sets_unit_test.go:226: check={Name:gateway_full_tools_no_deferred Status:passed Evidence:connected=true tools=…` |
| `TestGatewayChecksOffline/DeferredTools` | `internal/steeringprobe/sets_test.go` | `full && string(deferred) == "[]"` → `full` | `sets_unit_test.go:226: check={Name:gateway_full_tools_no_deferred Status:passed Evidence:connected=true tools=…` |
| `TestGatewayChecksOffline/ForwardedCall` | `internal/steeringprobe/sets_test.go` | `matches := call.Outcome == "forwarded"` → `matches := call.Outcome != "forwarded"` | `sets_unit_test.go:226: check={Name:forwarded_call_returned Status:unknown Evidence:}; want forwarded_call_retu…` |
| `TestGatewayChecksOffline/RefusedCall` | `internal/steeringprobe/sets_test.go` | `matches = strings.HasPrefix(call.Outcome, "refused_")` → `matches = !strings.HasPrefix(call.Outcome, "refused_")` | `sets_unit_test.go:226: check={Name:refused_call_returned Status:unknown Evidence:}; want refused_call_returned…` |
| `TestProbeRelayStaging/Relative` | `internal/unconfined/relay_probe.go` | `!filepath.IsAbs(path) \|\| filepath.Base(path) != "pql-relay"` → `filepath.Base(path) != "pql-relay"` | `relay_test.go:66: relay refusal = <nil>; want relay_unusable "absolute pql-relay path required"` |
| `TestProbeRelayStaging/Relative` | `internal/unconfined/relay_probe.go` | `return nil, &RelayRefusal{"relay_unusable", err}` → `return nil, err` | `relay_test.go:66: relay refusal = absolute pql-relay path required; want relay_unusable "absolute pql-relay pa…` |
| `TestProbeRelayStaging/WrongName` | `internal/unconfined/relay_probe.go` | `return nil, &RelayRefusal{"relay_unusable", err}` → `return nil, err` | `relay_test.go:66: relay refusal = absolute pql-relay path required; want relay_unusable "absolute pql-relay pa…` |
| `TestProbeRelayStaging/Symlink` | `internal/unconfined/relay_probe.go` | `return nil, &RelayRefusal{"relay_unusable", err}` → `return nil, err` | `relay_test.go:66: relay refusal = resolved pql-relay path required; want relay_unusable "resolved pql-relay pa…` |
| `TestProbeRelayStaging/Permissions` | `internal/unconfined/relay_probe.go` | `return nil, &RelayRefusal{"relay_unusable", err}` → `return nil, err` | `relay_test.go:74: relay refusal = relay permissions; want relay_unusable "relay permissions"` |
| `TestProbeRelayStaging/Permissions` | `internal/throwaway/relay.go` | `info.Mode().Perm()&0022 != 0` → `false && info.Mode().Perm()&0022 != 0` | `relay_test.go:74: relay refusal = <nil>; want relay_unusable "relay permissions"` |

## Checks on the final head

- `./check.sh` passed (the gate, the binary build, the kit digests, the published cases and the live corpus).
- `go test -count=1 -tags=steering_probe ./internal/steeringprobe/... ./internal/gateway/...` passed.
- `SCAN_COMMITS=$(git merge-base HEAD origin/main)..HEAD ./scan.sh` passed.
