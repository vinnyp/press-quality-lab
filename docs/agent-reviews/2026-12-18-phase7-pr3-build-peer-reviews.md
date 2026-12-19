# Phase 7 PR3 (the live Claude Code agent): build review log

**Plan:** `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`, third pull request (U9 to U14).

**Mode:** build. **Range reviewed:** round 1 `origin/main..c7afc726`; each later round reviews only the fixes since the round before. **persona-version:** cache/1.4.0.

**Design round:** none for this pull request. The live agent was designed in the plan, which had its own reviews (`docs/agent-reviews/2026-12-17-phase7-build-plan-reviews.md`).

**Code review:** `ce-code-review` run `20261218-111535-b08af7f5`, status complete, verdict "Ready with fixes"; its three P2 findings were fixed in `c7afc726` before the peer-review gate.

**Outcome:** passed after five rounds. Every Blocker, Critical, High and Major is fixed, or decided by an owner reading recorded in the steering 1.0 errata (E-17 to E-20). The findings not changed are listed with their reasons in the table; the residuals are carried forward as the table says.

**tier-rationale:** code and test lenses always run. Security ran because the change handles the Claude credential, scans Claude Code's output for it and masks what is stored. The measurement lens (peer-experiment-reviewer) ran in round 1 because the change decides which trials count and how a trial ends. Reliability ran in round 1 because the change owns a process lifecycle: launch, stop, reap and pipe draining. No other lens applies: there is no schema, no new public interface, no deployment and no performance claim; the denial-of-service findings came from the security lens.

**Per-lens runtime:**

- Round 1, on `c7afc726`: peer-code-reviewer runtime=agy, rc 0; peer-security-reviewer runtime=agy, rc 0; peer-test-reviewer, peer-reliability-reviewer and peer-experiment-reviewer runtime=Claude, each in its own clone. The experiment reviewer is not available to the different-model route.
- Round 2, on `b2d5812f` (fixes `c7afc726..b2d5812f`): peer-security-reviewer runtime=agy, rc 0; peer-code-reviewer and peer-test-reviewer runtime=Claude, each in its own clone.
- Round 3, on `25ff869e` (fixes `b2d5812f..25ff869e`): same three lenses and runtimes.
- Round 4, on `c451ed20` (fixes `25ff869e..c451ed20`): peer-security-reviewer runtime=agy, rc 0; peer-code-reviewer runtime=Claude, in its own clone.
- Round 5, on `d8daefe2` (fixes `c451ed20..d8daefe2`): peer-security-reviewer runtime=agy, rc 0, focused on the number code. Its fixes (`94fc46ee`) were checked by mutation by the orchestrator, who did not write them (below).

Every brief named the files where one pass wrote both a fix and its tests, and asked for their mutants to be run through `mutation-verify.sh` with a knock-out. Each round's `repo-state-check compare` showed only the orchestrator's own commits and dispatch worktrees.

**Fix commits:** code review `c7afc726`; round 1: F1 `1906f3ce`, F2a `f91053bf`, F2b `b2d5812f`, F3 `48c0814f`, F4a `6a22df12`, F4b `520abf48`, F5 `bfc0cdb8`, F6 `6d87abbe`, scan fingerprint `3768fee5`; round 2: r2a `53468cdb`, r2b `744245ae`, r2c `25ff869e`; round 3: r3a `72f97e4f`, r3b `c451ed20`; round 4: r4a `117c62c4`, r4b `d8daefe2`; round 5: r5a `94fc46ee`. Owner readings: E-17 `74a20a74`, E-18 and E-19 `aee501ef`, `b3c330bd` and `93b0023b`, E-20 `b3c330bd`.

**Fixed time limits** (CODING_STANDARDS.md), measured on macOS 27.2 at `94fc46ee`, against their bounds: `TestStreamCostHugeExponent` 0.01 s against 500 ms (the check moved after the parse took 1.89 s); `TestStreamRepeatedChunksLinear` 0.30 s against 10 s (the old merge passed 10 s at 8,201 chunks); `TestNormalizeLongExponent` times only its zero row, about 1 ms against 500 ms, where parsing the 2 MiB exponent as a big integer took 8.5 s (its padded rows were timed at first, but they reached 0.85 s under the full check's load, and the old algorithm trims leading zeros so it was as fast there as the new one: 0.90 ms against 0.88 ms; their limit was removed in the last commit, and the zero row's mutant was caught with a knock-out); `TestNormalizeSaturatedExponent` under 0.01 s against 750 ms; `TestCanonicalLongExponent` 0.01 s against 500 ms; `TestCanonicalSaturatedExponent` 0.01 s against 750 ms; `TestServerIntegerIDLinear` 0.01 s against 1 s (the old check took 2.2 s). The Linux runner's times are in the pull request's CI logs.

**Residuals carried forward:** stderr has no byte bound (row 19, needs an owner reading); `usage_limit` arriving after a `model_service` stop (row 21, to confirm in the smoke run); the drain deadline counting callback time, `outputMu` held across the prompt write and the 1 ms leader poll (rows 26, 29, 30); the refusal diagnostic not passing through the masking writer (row 15, no leak today); tool arguments the store cannot canonicalize (row 42b); no cumulative stdout bound before the prompt (row 46); the replay reader's quadratic exponent compare (row 101, pre-existing, a follow-up); the isolation proof's unbounded token sum (row 103, PR4); a `[null]` content block and a `tool_result` without `tool_use_id` read differently from the oracle (row 99, an owner reading in a later pull request). The `clearCallbacks` defers are proven only under `-race`, which the gate does not run (row 63).

## Verify-the-reviewer dispositions

Each finding was checked against the code, the sealed text or the oracle before it was acted on.

### Round 1 (on `c7afc726`)
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Launch scan includes subject masker (gateway token echoed in mcp_status) -> every real launch launch_isolation | code(agy) Blocker | accept: case-114 capture echoes --token; gateway masker shared; LS18 Claude credential only | fix F5 |
| 2 | Send returns empty out on ctx.Done after end fixed (E-5) | code(agy) Blocker | accept by trace | fix F1 |
| 3 | Timeout stops before end fixed | code(agy) Blocker, measurement Major, reliability Minor | accept: establishEnd contract; reproduced by measurement overlay test | fix F1 |
| 4 | Argument digests skip Claude masker | code(agy) Blocker, security Medium | accept by trace; regraded Major (precondition = Claude credential in arguments, which already stops the run) | fix F4a |
| 5 | Cost spelling not normalized; unbounded exponent | code(agy) Major | accept: schema pattern + oracle decimal(Fraction) | fix F3 |
| 6 | 64 MiB counter excludes launch control replies | code(agy) Major | accept by trace (edge: within launch bytes of 64 MiB) | fix later pass F6 |
| 7 | First call in arrival order, not grouped by message id | measurement Major | accept: LS27 text; reproduced by overlay test | fix F3 |
| 8 | ClaudeResult.Err ignored by live driver | reliability Major | accept by grep: only preflight reads it | fix later pass F2 |
| 9 | Stop bound 2.5 s vs EndLiveGroup 2s+5s | reliability Major, code(agy) Minor | accept: no spec bound; code's own choice | fix F1 |
| 10 | Newline-split credential not detected/masked on stdout | security High | reject: oracle scans each stream line alone (oracle.py ~1745 mask_credentials(raw)); LS32(4) masks each line | no change |
| 11 | JSON-escaped credential not detected on stdout | security High | reject: oracle scans raw line text without JSON decoding; storage already decodes before masking | no change, residual |
| 12 | pendingClaude defers stop until newline | security Medium, code(agy) Minor | accept | fix F5 |
| 13 | record.go maskValue misses numbers | security Medium | accept | fix F4a |
| 14 | gitleaks flags hex literal (scan.sh fails) | security Low | accept: reproduced | fix F4a |
| 15 | refuse diagnostic bypasses masking writer | security Low | accept, no current leak (gateway errors are static sentinels or OS errors) | deferred: needs diagnostic plumbing through the trial options; residual |
| 16 | model_service before result validation | code(agy) Minor | accept: oracle adds model_service only for a readable result | fix F3 |
| 17 | json.Valid vs strictjson in liveSteeringTranscript | code(agy) Minor | accept | fixed |
| 18 | preflight non-refusal errors exit 2; StageClaude error omits QL21 | code(agy) Minor | reject both: preflight errors already exit 70 through Run's classifier (test added); DAE12 requires an uncopyable bundle to end with exit 70 and no refusal cause, which the code does | test only |
| 19 | stderr arrivals unbounded | reliability Minor, code(agy) Minor | spec sets no stderr bound; needs owner reading, not a quiet cap | residual, owner |
| 20 | Malformed assistant/user message dropped silently | measurement Minor | accept: follow oracle | fix F3 |
| 21 | usage_limit after model_service stop not seen | measurement Minor | defer: verdict unchanged; smoke to confirm event order | residual |
| 22 | 64 MiB line without newline not stopped at once | measurement Minor | accept with #6 | later F6 |
| 23 | CredentialOmitted test timing-dependent (fails under -race) | reliability Minor | accept: reviewer reproduced 2/2 under -race | later F2 |
| 24 | process start time read after possible reap | reliability Minor | accept | later F2 |
| 25 | callbacks cleared without outputMu (race on StopError path) | reliability Minor | accept | later F2 |
| 26 | drain deadline counts callback time | reliability Minor | defer: unlikely at 1 MiB results | residual |
| 27 | launch failures drop cause; no stderr tail | reliability Minor | accept | fix F5 |
| 28 | proc.Wait unbounded when group not ended | reliability Minor | accept | later F2 |
| 29 | outputMu held across prompt write | reliability Nit | defer | residual |
| 30 | 1 ms leader poll | reliability Nit | defer | residual |
| 31 | cost after harness stop not kept | measurement Nit | known choice (worst case charged, safe side) | no change |
| 32 | unit-test expectations hand-written | measurement Nit | noted; corpus is the independent oracle | no change |
| 33 | credentialFound production wiring untested (M7, M10 survived) | test Major | accept: mutants survived | later F2 (production-wiring tests via a trial-level case) |
| 34 | pendingClaude branch untested (M3 survived) | test Major | accept; branch removed by F5, which must test the before-end overlong line through the real wiring | F5 + F2 |
| 35 | usage_limit suppressing model_service untested | test Minor | accept | later F2 |
| 36 | TestClaudeHeldPipe wall-clock bound | test Minor | partly addressed in c7afc726 (clock starts after the pid line) | no further change |
| 37 | fake-claude checks token non-empty only | test Minor | accept, cheap | later F2 |
| 38 | rejection sticky across repeated tool_result | test Nit | no spec meaning given | no change |
| 39 | claudeEncodingRows copied three times | test Nit | each guards its own surface | no change |

### Round 2 security, second model (`c7afc726..b2d5812f`)
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 40 | token-shaped hex literal in steering_launch_scan_test.go fails scan.sh | security High | accept: reproduced, scan.sh exit 1 | fix r2a + fingerprint for bfc0cdb8 |
| 41 | strictjson depth = line length on 64 MiB untrusted line: stack overflow | security High | accept: json.Valid stopped at 10,000 before 520abf48; strictjson recurses | fix r2a (10,000 cap, raw beyond) |
| 42a | line strictjson accepts but jcs.Canonical rejects: exit 70 | security Medium | accept by trace (WriteTranscript canonicalizes) | fix r2a |
| 42b | tool_use input / tool_result content with duplicate keys or >2^53 ints abort steeringTrialFacts | security Medium | precondition not shown: Claude Code emits Node JSON (no duplicates, binary64 numbers); abort is fail-closed | residual |
| 43 | launch stderr tail masks only the Claude credential, not the gateway token | security Low | the error reaches the terminal through main's masker, which holds the gateway token (AddValue on the shared live masker); token is per trial | no change |
| 44 | post-result omitted-credential wiring test race-sensitive | security Low | accept | fix r2a |
| 45 | big.Int.SetString on an unbounded exponent | security Low | accept | fix r2a |
| 46 | no cumulative pre-prompt stdout cap after overflow removal | security Info | per-line retention bounded; launch has a 30 s deadline; arrivals before the prompt grow with output rate | residual |

### Round 2 code lens, Claude
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 47 | malformed assistant/user message -> transcript_truncated unrecorded | code Minor | spec silent, oracle crashes | owner ruling: fail closed; errata E-18 |
| 48 | transcript strict vs parser permissive | code Minor | true; store format forces raw | owner ruling: accept split; errata E-19 |
| 49 | Partial callback lacks != "" guards | code Minor | accept by trace (invariant only) | fix r2b |
| 50 | claudeStopBound leaves 1 s for scans, drain, fsync | code Minor | accept | fix r2b |
| 51 | OmittedAfterResult wiring row flaky under -race | code Minor | same as #44 | fix r2a |
| 52 | absent permissionMode gives permission_mode | code Minor (pre-existing) | accept: trials.md:56 "reports a permissionMode other than default"; oracle.py:1748 defaults to 'default' | fix r2b |
| 53 | dead scanner parameter, double scan | code Nit | accept | fix r2b |
| 54 | MaskTrialArguments default omits Claude credential | code Nit | accept | fix r2b |
| 55 | dead power>4096 check in streamCost | code Nit | accept (r2a adds exponent pre-check) | fix r2b if still dead |
| 56 | interrupt adds transcript_truncated after-end row | code Nit | no stored effect | fix r2b |
| 57 | Stop() with no process returns stale resultErr | code Nit | no effect: a process fault ends the run | no change |
| 58 | .gitleaksignore names a branch commit | code Nit | the fingerprint is needed for the PR's commit-range scan; harmless after squash | no change |

### Round 2 test lens, Claude
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 59 | trials.MaskArguments wiring at steering_run.go:359 unproven (optional variadic) | test Major | accept: variadic default omits Claude credential; mutant timed out (UNPROVEN) | fix r2b item 5 (required parameter: omission no longer compiles) |
| 60 | "message":null guard not caught | test Minor | accept (mutant survived) | fix r2c |
| 61 | UnterminatedCredential stop done by the test's callback | test Minor | accept | fix r2c (trial-level, time-bounded) |
| 62 | AfterEnd==false assertions depend on read alignment | test Minor | accept by trace | fix r2c |
| 63 | clearCallbacks defers, Launch waitProcess/StartTime wiring unproven | test Minor | accept; clearCallbacks only under -race | r2c covers the Launch-level fault test; defers: residual (race detector suggestion) |
| 64 | InterruptWaitBound 8 s vs 10 s guard, swaps internals | test Minor | accept | fix r2c (injectable bound) |
| 65 | diagnostic tail: no credential across the 4096 cut | test Minor | accept | fix r2c |
| 66 | dead scanner parameter | test Nit | same as #53 | fix r2b |

### Round 3 security, second model (`b2d5812f..25ff869e`)
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 67 | huge exponent: strictjson.Normalize big-parses before the zero check; jcs.number calls it after a 0 ParseFloat | security High | accept by code read (json.go Normalize, jcs.go number) | fix r3a |
| 68 | transcript depth 10,000 + TranscriptLine wrapper exceeds encoding/json's 10,000 on read | security Medium | accept by trace | fix r3a (9,999) |
| 69 | E-18 bypassed by null or absent content | security Medium | accept: Go slice decodes null/absent without error | fix r3a |
| 70 | dead store.MaskTrialArguments omits Claude credential | security Low | accept: no callers after 744245ae | fix r3a (remove) |
| 71 | stderr window scan beside the single reader scan | security Info | intended (credentials across stderr line endings) | no change |

### Round 3 code lens, Claude
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 72 | depth 10,000 value + envelope fails WriteTrial | code Major | accept: reviewer reproduced; same as #68 | fix r3a; E-19 wording to 9,999 |
| 73 | E-18 misses null/absent content | code Minor | same as #69; absent content also crashes the oracle, inside the E-18 ruling | fix r3a; E-18 wording names null and absent |
| 74 | cost digit and exponent bounds unrecorded | code Minor | true: engine bound beyond LS29 | owner question |
| 75 | fixed test time limits lack a recorded measurement | code Minor | accept (CODING_STANDARDS.md:41) | record measurements in the review log |
| 76 | TestSteeringClaudeStopMargin checks a constant | code Minor | accept | fix r3b (derive from unconfined values or delete) |
| 77 | stopBound literal 12 s in a test | code Nit | accept | fix r3b |
| 78 | trialArgumentMasker defined twice | code Nit | accept | fix r3b |
| 79 | claim 8 wording: stderr window second pass | code Nit | deliberate (SplitStderr) | no change; noted |
| 80 | reflect/unsafe field access panics on rename | code Nit | accept | fix r3b (clear failure) |

### Round 3 test lens, Claude
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 81 | depth boundary 10,000 aborts the run | test Major | same as #68/#72 | fix r3a; boundary rows 9,999/10,000/10,001 through the store in r3b if r3a lacks them |
| 82 | E-18 null/absent content | test Major | accept; oracle check: user pre-pass swallows errors, so null/absent user content is skipped | owner ruling: assistant fails closed, user null/absent ignored (E-18 reworded, b3c330bd); fix r3a then r3b |
| 83 | production masker choice untested; MaskTrialArguments still exported | test Major | accept: mutant survived a subset | r3a removes MaskTrialArguments; r3b adds a run-level argument-masking case |
| 84 | omitted-credential assertions weakened (End harness_stop) | test Minor | accept: harness_stop does not depend on alignment | fix r3b; check an omitted-tail-after-end case exists |
| 85 | huge-exponent test proves only by timing; 6-digit boundary unpinned | test Minor | accept | fix r3b (7-digit row; allocation-free check) |
| 86 | reflect/unsafe into unconfined | test Minor | same as #80 | fix r3b |
| 87 | SingleReaderMatcher counts calls; scoped scan no-op | test Minor | accept | fix r3b (drop or reshape) |
| 88 | StopMargin constant arithmetic; permissionMode null row; duplicate masker helper | test Nit | accept | fix r3b |
| 89 | cost bounds | (code #74) | owner ruling: keep, errata E-20 | done |

### Round 4 security, second model (`25ff869e..c451ed20`)
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 90 | ParseFloat exponent saturation at 10,000 bypasses the underflow check; Normalize big.Int quadratic | security High | accept: reproduced by reviewer; the jcs comment's invariant is false | fix r4a (linear Normalize) |
| 91 | other Normalize callers (mcp ids, replay readers) quadratic | security Low (pre-existing) | accept | fixed by r4a at the root |
| 92 | strings.ToLower full copy in jcs.number | security Low | accept | fix r4a |
| 93 | verified fixes | security Info | — | none |

### Round 4 code lens, Claude
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 94 | E-18 says the oracle fails on shapes it reads as empty | code Minor | accept (reviewer ran the oracle logic) | owner ruling: keep failing closed; E-18 reworded |
| 95 | E-20 wording too broad for a zero cost | code Minor | accept: zero returns before the exponent check | E-20 reworded |
| 96 | streamCost exponent check order unguarded after timing removed | code Minor | accept (probe: mutant survives at 3.86 s) | fix r4b |
| 97 | dead f != 0 guard in jcs.number | code Nit | accept | fix r4b (after r4a) |
| 98 | shadowed content variable in stream.go | code Nit | accept | fix r4b |
| 99 | [null] content block and tool_result without tool_use_id differ from the oracle | code Nit (pre-existing) | unruled readings outside E-18 | residual: owner reading in a later PR |
| 100 | timing-test measurements to record | code risk | accept | record in review log |

### Round 5 security, second model (`c451ed20..d8daefe2`)
| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 101 | replay_schema compareRecordingNumbers big.Int on normalized exponents | security High (pre-existing, phase 5) | accept by code read; input is a local recording file, not live trial input; outside this PR's range | residual: follow-up PR using the linear exponent helper |
| 102 | gateway numeric id big.Int.SetString quadratic | security Medium (pre-existing, PR2) | accept; source is Claude Code's MCP client; one-line equivalent fix | fix r5a |
| 103 | isolation proof big.Rat sum over up to millions of mcpTools entries | security Medium (pre-existing, PR1) | accept by code read; source is the copied Claude Code's control reply, not model output | residual: bound the sum in PR4 (changes which rows a malformed reply fails needs a spec check) |
| 104 | repeated assistant message id re-marshals accumulated content: O(K^2) | security Medium | accept by code read (stream.go 193-209) | fix r5a |
| 105 | adjustedExponent MinInt64 negation | security Low | unreachable from Normalize; accept | fix r5a |

## Round 5 fix verification

- Stream merge: mutant `if !joined.dirty` -> `if true` CAUGHT, matched 'merged message differs from expected bytes'; knock-out `go test -v -count=1 ./internal/steering/ -skip '^TestStreamRepeatedChunksLinear$'` (one fewer RUN) removed it; control not run (two controls tried: one baseline-text refusal, one crash refusal).
- Gateway id: mutant drops "." from ".eE" CAUGHT, matched '--- FAIL: TestServerIntegerIDLinear/Fraction'; knock-out `-skip '^TestServerIntegerIDLinear$/^Fraction$'` (one fewer RUN) removed it; control not run.
