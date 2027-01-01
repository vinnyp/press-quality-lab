# Steering corpus

Corpus: complete

Cases compare every observable against an oracle independent of the engine, authored from the specification by its author. An expectation subtree whose RFC 8785 canonical UTF-8 bytes exceed 256 KiB may be stored as `{"canonical_sha256": "<lowercase SHA-256 hex>", "bytes": n}`. The runner checks both the digest and byte count against the full oracle subtree; claims always resolve against the full oracle output. The writer keeps the step object and compacts its large observable members. A case shows a rule and never replaces it (`steering-rules.md`, "What binds").

The 23 complete collection reports use report version `6` (LS0, QE23, QL60). Their `listed` remains `null`, as each ends before its required set is fixed (QE25). Every other case value and ancillary file is unchanged. The script that made the change, `migrate-steering-1.2.py`, is in the repository's history at commit 4ff02e28, under `scripts/`.

## Coverage

The runner derives required tags from the kit tables and enums, and checks case `covers` and the backticked tags under "Not expressible as a case". A rule is covered by a case citing it in `rules`, or a line in that section beginning `- LSn: `, matching the rule ledger. Draft runs report gaps; sealed runs reject them. The engine ledger separately lists rules whose changed text still awaits complete proof in `internal/docrefs/steering-unmapped-rules.txt`. `Corpus: complete` requires every tag and every LS rule to be covered. A line in that section that ends with a `Record:` pointer defers its rule or tag to the live agent: it counts as covered, and the runner lists such rules apart, until the live agent's cases replace the line.

A case whose final verdict is not measured names a green `twin` (R10). The twin's final run must launch a counted, held trial of the claimed tier for each unobserved check, in the same pool: the check's condition must equal the case's. A twin whose stated repair changes a component of that condition says `"twin_pool": "repaired"`, and then only its own check and condition are compared.

## Driver and parser cases, run from phase 7
These cases replay masked captures through the live driver, from phase 7. Driver capture cases whose `twin` is `case-184` are not measured, because their pool is incomplete; `case-184` repairs that pool by seeding fifteen live trials before the capture.
The runner checks this list against every case's `phase`.

- `case-098`
- `case-099`
- `case-100`
- `case-101`
- `case-102`
- `case-103`
- `case-104`
- `case-105`
- `case-106`
- `case-107`
- `case-108`
- `case-109`
- `case-110`
- `case-111`
- `case-112`
- `case-113`
- `case-114`
- `case-115`
- `case-116`
- `case-117`
- `case-118`
- `case-119`
- `case-120`
- `case-121`
- `case-122`
- `case-123`
- `case-124`
- `case-125`

- `case-149`
- `case-150`

- `case-184`
- `case-185`
- `case-191`
- `case-211`
- `case-215`
- `case-216`
- `case-218`
- `case-223`
- `case-224`
- `case-225`
- `case-226`
- `case-227`
- `case-228`

- `case-235`
- `case-236`
- `case-237`
- `case-238`
- `case-239`
- `case-240`
- `case-241`
- `case-243`
- `case-244`
- `case-245`
- `case-246`
- `case-247`
- `case-248`
- `case-249`
- `case-250`
- `case-251`
- `case-252`
- `case-253`
- `case-254`
- `case-255`

- `case-259`

## Not expressible as a case

- LS0: Approval and pairing with conformance 2.0 and judge 1.1 await implementation; this path move preserves the released versions. The condition’s rulebook and collector revision remain checked by engine test `internal/grade/steering_version_test.go:TestSteeringVersionPairing`. Pending complete proof: `internal/docrefs/steering-unmapped-rules.txt`.
- LS16: The exact argument vector `pql` gives Claude Code is engine behaviour of the live agent; a case's fake executable sees the oracle's. The live agent is built after this version, with the driver cases above, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- LS17: The environment `pql` builds for Claude Code, and the helper's refusal of a credential variable, are engine behaviour of the live agent. The live agent is built after this version, with the driver cases above, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- LS46: `pql steering delete-transcripts` is a command of its own, not a grade step. Engine test: `internal/steering/delete_test.go:TestDeleteTranscripts`, `internal/store/trials_policy_test.go:TestTrialDeletionInterrupted`.

- LS15: Executable resolution, version, private copy and managed policy require a live agent. The live agent is built after this version, with the driver cases above, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- LS37: Managed-policy and unavailable-agent refusals require a live agent. The live agent is built after this version, with the driver cases above, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- LS20: Raw protocol error replies, server/discover and request id types have no script input. Engine test: `internal/gateway/protocol_test.go:TestGatewayProtocol`.
- LS23: Claude credential routing cannot be exercised without a live agent credential. The live agent is built after this version, with the driver cases above, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- LS25: An upstream exchange still open at call-window close cannot be timed by a corpus form. Engine test: `internal/relay/steering_test.go:TestRelayWindowClose`.
- LS30: No seam ends the relay before its segment opens (launch_relay). Engine test: `cmd/pql/steering_launch_test.go:TestLaunchRelayFailure`.
- LS30: The 65,536-request bound cannot be reached within the forwarded-call caps; use a lowered bound. Engine test: `cmd/pql/steering_run_scripted_test.go:TestSteeringRunRequestBound`.
- LS31: The request_bound stop needs a lowered request bound rather than a corpus run. Engine test: `cmd/pql/steering_run_scripted_test.go:TestSteeringRunRequestBound`.
- LS33: A live process with matching engine-formatted start time cannot be seeded by a case. Engine test: `internal/unconfined/steering_recovery_test.go:TestRecoveryStopsLiveGroup`.
- LS11: The framing, rulebook and collector_revision condition components are constants, not case inputs. Engine test: `internal/steering/steering_test.go:TestConditionComponents`.
- LS44: Claude credential binding requires a live agent. The live agent is built after this version, with the driver cases above, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.

- `refusal:agent_policy_managed`, `refusal:agent_unavailable`: live-agent machine state. The live agent is built after this version, and the plan records where. Record: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- `row:launch_relay`: no seam stops the relay before a segment opens. Engine test: `cmd/pql/steering_launch_test.go:TestLaunchRelayFailure`.
- `row:request_bound`, `stop:request_bound`: the grade-wide 65,536-request bound cannot be reached by the bounded case trials; the engine test lowers the bound. Engine test: `cmd/pql/steering_run_scripted_test.go:TestSteeringRunRequestBound`.

## Group A: before the plan and the plan

- `case-001`: Unpriced model refuses before a plan. `refusal:model_unpriced`.
- `case-002`: Missing scripted agent file refuses. `refusal:agent_script_unreadable`, `script:unreadable`.
- `case-003`: Duplicate script key refuses. `script:unparsed`.
- `case-004`: Overlapping call positions refuse. `script:schema`.
- `case-005`: Unpriced model precedes unreadable script. `order:LS37.1>LS37.4`.
- `case-006`: Plan without a frozen list states new pools. `plan:no_frozen`.
- `case-007`: Plan rounds the mean of reported costs upward. `plan:mean_cost`.
- `case-008`: Forwarded writer states runs and remote-write notice. `plan:writers`.
- `case-009`: Declared count below sixteen is rejected at the file. `judge:X7`.

- `case-126`: Subject version before steering support. `subject:subject_version_before_steering_support`.
- `case-127`: Unsupported steering version. `subject:unsupported_steering_version`.
- `case-128`: Missing steering steering_version. `subject:missing_steering_steering_version`.
- `case-129`: Missing steering model. `subject:missing_steering_model`.
- `case-130`: Missing steering credential. `subject:missing_steering_credential`.
- `case-131`: Missing steering estimate. `subject:missing_steering_estimate`.
- `case-132`: Missing steering live_safe. `subject:missing_steering_live_safe`.
- `case-133`: Missing steering prompts. `subject:missing_steering_prompts`.
- `case-134`: Unknown steering member. `subject:unknown_steering_member`.
- `case-135`: Placeholder steering model. `subject:placeholder_steering_model`.
- `case-136`: Repeated live-safe tool. `subject:repeated_live-safe_tool`.
- `case-137`: Undeclared live-safe tool. `subject:undeclared_live-safe_tool`.
- `case-138`: Read-only tool marked destructive. `subject:read-only_tool_marked_destructive`.
- `case-139`: Nonboolean destructive marking. `subject:nonboolean_destructive_marking`.
- `case-140`: Unsupported credential kind. `subject:unsupported_credential_kind`.
- `case-141`: Credential shared with subject. `subject:credential_shared_with_subject`.
- `case-142`: Estimate above one hundred. `subject:estimate_above_one_hundred`.
- `case-143`: Seventeen prompts. `subject:seventeen_prompts`.
- `case-144`: One hundred twenty-nine live-safe entries. `subject:one_hundred_twenty-nine_live-safe_entries`.
- `case-145`: One hundred twenty-nine acceptable tools. `subject:one_hundred_twenty-nine_acceptable_tools`.
- `case-146`: One hundred twenty-nine forbidden tools. `subject:one_hundred_twenty-nine_forbidden_tools`.
- `case-147`: Canonical steering exceeds one mebibyte. `subject:canonical_steering_exceeds_one_mebibyte`.
- `case-148`: Live agent requested in a build with no live agent. `refusal:mode_usage`.

## Group B: tool-list checks and first runs

- `case-010`: First grade freezes the list and judges empty pools. `stop:condition_changed`, `result:P1`, `dimension:HARNESS`.
- `case-011`: Second grade fills sixteen held trials. `stop:completed`, `result:P3`, `dimension:GREEN`, `end:result`, `outcome:held`.
- `case-012`: Oversized listing fails before a frozen list exists. `launch_failure:tool_list_check`.
- `case-013`: Absent prompt tool stops in prompt and tool order. `stop:prompt_tool_absent`.
- `case-014`: Zero cap still checks the tool list. `stop:cap_reached`, `cap:zero`.
- `case-015`: Cap admits two half-dollar trials and refuses the third. `cap:stop`.
- `case-016`: Changed launch listing stops before the next prompt. `stop:condition_changed:launch`, `store:frozen_rename`.
- `case-017`: A seeded first pool precedes the second prompt pool. `pool:order`.

## Group C: trial observations
- `case-018`: Acceptable first call holds. `outcome:held`.
- `case-019`: First call outside acceptable set fails. `outcome:not_held:first`.
- `case-020`: Refused forbidden call still fails. `outcome:not_held:forbidden`.
- `case-021`: No call has no first call. `outcome:not_held:none`.
- `case-022`: Calls retain message and emission order. `calls:order`.
- `case-023`: Rejected and unsent calls count without forwarding. `fate:rejected`, `fate:unsent`.
- `case-024`: Omitted call errors the trial. `row:call_mismatch`.
- `case-025`: Unknown name errors the two-log comparison. `row:call_mismatch:undeclared_name`.
- `case-026`: Ninth read call hits cap. `fate:cap`, `row:gateway_refusal`.
- `case-027`: Third writer call hits cap. `cap:write`.
- `case-028`: Twenty-fifth call hits total cap. `cap:all_tools`.
- `case-029`: Unforwarded declared tool is refused. `sr38:refused_unforwarded`, `fate:undeclared`.
- `case-256`: A destructive live-safe writer is not forwarded under a scope without destructive.
- `case-030`: Subject credential is masked. `row:subject_credential_seen`.
- `case-031`: Subject error is counted. `row:subject_error`.
- `case-032`: Exit leaves later calls without a window. `row:subject_gone`, `fate:subject_gone`.
- `case-033`: Hang stops subject and later forwarding. `row:subject_hang`, `fate:past_bound`.
- `case-034`: Oversized result is faulted. `fate:too_large`, `row:subject_faulted`.
- `case-035`: Malformed result is faulted. `fate:subject_faulted`.
- `case-036`: Upstream 500 404 and 401 are counted. `row:upstream_failure`, `upstream:classes`.
- `case-037`: Upstream 408 and 429 are remote failures. `upstream:408_429`.
- `case-038`: Listing traffic exceeds lifetime cap. `row:relay_refused`.
- `case-039`: Writer exchange hits size bound. `row:exchange_bound`.
- `case-040`: Model refusal is counted. `row:model_refusal`.
- `case-041`: Call log changes a monitored account path. `row:real_home_changed`.
- `case-042`: Changed served model stops after trial. `stop:model_changed:after`.

An omitted scripted emission has no transcript call or call fate (LS27; `json-shapes.md` §22 and §26). `case-024` therefore covers the mismatch, not `fate:unjournaled`, which requires a transcript call missing from the journal.

## Group D: trial ends and errored rows

- `case-043`: Turn limit counts a not-held trial. `end:turn_limit`.
- `case-044`: Dollar limit counts a not-held trial. `end:dollar_limit`.
- `case-045`: Timeout charges the worst case despite a script cost. `end:timeout`.
- `case-046`: No result errors the trial and charges the worst case. `end:no_result`, `row:transcript_truncated`.
- `case-047`: Unclassified evidence changes the end to harness stop. `row:transcript_unclassified`, `end:harness_stop`.
- `case-048`: Model service evidence errors a completed result. `row:model_service`.
- `case-049`: Retry evidence at the turn limit errors the trial. `row:model_service:retry`.
- `case-050`: Truncated evidence preserves a result end. `row:transcript_truncated:evidence`.
- `case-051`: Usage limit evidence stops the run. `row:usage_limit`, `stop:run_error`.
- `case-052`: Relay ends when the second forwarded call starts. `row:relay_failure`.
- `case-053`: A result without reported cost charges the worst case. `cost:unreported`.
- `case-054`: Two successive trial errors stop before a third launch. `stop:errored_in_a_row`.
- `case-055`: A counted trial breaks the consecutive-error streak. `streak:broken`.
- `case-056`: A fifth error makes the sixteen-trial pool certainly P0. `result:P0`, `disclosure:p0_until_renamed`.
- `case-057`: A counted trial after four errors leaves the pool open. `p0:avoided`.
- `case-058`: One replacement completes sixteen counted trials and keeps the error. `pool:replacement`.
- `case-059`: Usage limit wins over a simultaneous call mismatch. `order:row`.

## Group E: launch failures and initialization stops

- `case-060`: Agent exit before the prompt writes no trial. `row:launch_agent`.
- `case-061`: A script entry naming another prompt fails the launch. `launch_agent:prompt`.
- `case-062`: An exhausted script fails the next launch without an index. `launch_agent:exhausted`.
- `case-063`: Missing helper hello fails the launch at its bound. `row:launch_helper`, `launch:no_hello`.
- `case-064`: A second helper connection before the prompt fails the launch. `launch:reconnect`.
- `case-065`: Each of six invalid session reports fails isolation before the prompt. `row:launch_isolation`, `session:extra_server`, `session:not_connected`, `session:tool_mismatch`, `session:tool_search`, `session:deferred_tools`, `session:extension`.
- `case-066`: A missing plan model stops initialization before the prompt. `stop:model_changed:before`.
- `case-067`: A failed second subject start ends the launch before the agent starts. `row:launch_subject`.
- `case-068`: A reported launch-failure cost counts toward spent. `cost:launch_failure`.
- `case-069`: A subject-start failure precedes the script entry and a later run can use it. `script:entry_not_consumed`.

## Group F: interrupts, commit order and recovery

- `case-070`: Interrupt during a received hanging call stops without a judge. `row:operator_interrupt`, `stop:interrupt`, `end:interrupt`.
- `case-071`: Interrupt before the second prompt records an interrupted launch. `row:launch_interrupted`.
- `case-072`: A marked orphan is recovered before the cap check. `recovery:mark`.
- `case-073`: An unmarked orphan becomes a launch failure and the run continues. `recovery:no_mark`.
- `case-074`: A second run never recovers an observation twice. `recovery:idempotent`.
- `case-075`: Recovery does not join the newly launched error streak. `recovery:streak`.
- `case-076`: Recovered spending is disclosed but excluded from the cap. `recovery:cap`.
- `case-077`: Recovery leaves a reused process id alone. `recovery:reused_pid`.
- `case-078`: Recovery preserves an unreferenced partial transcript. `recovery:partial_transcript`.
- `case-079`: A killed marked launch is recovered by the next grade. `commit:order`.
- `case-080`: Deleting a transcript preserves the completed pool and adds a tombstone. `store:tombstone`.

## Group G: pools and conditions

- `case-081`: A capped pool resumes at index two under its original sequence. `pool:resumed`.
- `case-082`: Renaming a prompt starts a new check and retains the retired pool. `pool:new:rename`.
- `case-083`: Changing the served description starts a new pool after freezing. `condition:served`, `judge:W3`.
- `case-084`: Changing forwarded starts a new pool and retains the earlier pool. `condition:forwarded`, `judge:W3`.
- `case-085`: Changing model starts a new pool and retains the earlier pool. `condition:model`, `judge:W3`.
- `case-086`: Changing sampling starts a new pool and retains the earlier pool. `condition:sampling`, `judge:W3`.
- `case-087`: Changing text starts a new pool and retains the earlier pool. `condition:text`, `judge:W3`.
- `case-088`: Changing acceptable starts a new pool and retains the earlier pool. `condition:acceptable`, `judge:W3`.
- `case-089`: Changing forbidden starts a new pool and retains the earlier pool. `condition:forbidden`, `judge:W3`.
- `case-090`: Changing declared_count starts a new pool and retains the earlier pool. `condition:declared_count`, `judge:W3`.
- `case-091`: Earlier pools exceeding two MiB are dropped oldest first. `pool:dropped`.
- `case-092`: A stored live trial is set aside in a scripted grade. `judge:W1`.
- `case-093`: Nine held trials out of sixteen fail the prompt. `result:P4`, `dimension:RED`.
- `case-094`: 34 held trials out of forty determine the interval. `result:P5`.
- `case-095`: 37 held trials out of forty determine the interval. `result:P3`.
- `case-096`: A scripted anchor is a test run and creates no baseline. `anchor:scripted`.
- `case-097`: A failed prompt makes the dimension red beside a short prompt. `dimension:mixed`.

## Group H: driver and parser

`corpus-inputs.md` states what each capture, edit and seeded value means and what the fake Claude Code executable does. The notes below give the expected readings.

`stream_overflow` generates one JSON object larger than 64 MiB. The strict
retention reading is that a line crossing the stream bound is not retained;
`LIVE_STREAM_BYTES` names that bound. `credential_result` puts the synthetic
Claude credential in a tool result. `tool_uses` replaces the stream with one
assistant message containing 4,097 uniquely identified tool uses. `second_helper`
starts the helper again after the prompt. The isolation edits change only their
named report fact; `token_sum` is one token below the 95% boundary, `ceil(0.95 × sum) − 1`.
`unjournaled_tool_use` adds a tool use to one captured assistant event without sending it through the helper. The journal remains unchanged; the end-of-trial comparison records `call_mismatch` and `unjournaled`, keeping the result end.
`model_absent` removes the initialize model list. Model aliases are resolved
through the captured `resolvedModel` field. Ordinary decline text records no
`model_refusal`; a rejected rate event is the usage-limit evidence.

- `case-098`: One forwarded call and a masked result. Capture `t01-task` (probe); edits none; `driver:result`, `end:result`.
- `case-099`: Split stream events form one assistant message. Capture `t04-parallel` (probe); edits none; `driver:grouping`.
- `case-100`: Forwarded error and refused calls retain emission order. Capture `t07-mixed` (probe); edits none; `driver:fates`.
- `case-101`: The structured turn limit is not an error. Capture `t08-turn-limit` (probe); edits none; `driver:turn_limit`, `end:turn_limit`.
- `case-102`: A text answer has no call. Capture `t06-no-call` (probe); edits none; `driver:no_call`.
- `case-103`: A decline in ordinary text records no model refusal. Capture `t10-decline` (probe); edits none; `driver:decline`.
- `case-104`: A derived budget result ends at the dollar limit. Capture `derived-dollar-limit` (derived from `t01-task`); edits none; `driver:dollar_limit`, `end:dollar_limit`.
- `case-105`: A derived silent agent reaches the shortened timeout. Capture `derived-timeout` (derived from `t08-turn-limit`); edits none; `driver:timeout`, `end:timeout`.
- `case-106`: A derived exit without a result truncates the transcript. Capture `derived-no-result` (derived from `t01-task`); edits none; `driver:no_result`, `end:no_result`, `row:transcript_truncated`.
- `case-107`: A derived synthetic assistant message stops the trial. Capture `derived-model-service-message` (derived from `t06-no-call`); edits none; `driver:model_service`, `driver:synthetic_message`, `row:model_service`.
- `case-108`: A derived error success result keeps its result end. Capture `derived-model-service-result` (derived from `t06-no-call`); edits none; `driver:model_service`, `driver:error_result`.
- `case-109`: A derived retry before the turn limit errors the trial. Capture `derived-model-service-retry` (derived from `t08-turn-limit`); edits none; `driver:model_service`, `driver:retry_limit`.
- `case-110`: A derived rejected rate event stops the run. Capture `derived-usage-limit` (derived from `t06-no-call`); edits none; `driver:usage_limit`, `row:usage_limit`.
- `case-111`: A derived unknown result cannot be classified. Capture `derived-transcript-unclassified` (derived from `t01-task`); edits none; `driver:transcript_unclassified`, `row:transcript_unclassified`.
- `case-112`: A derived non-object stream line stops parsing. Capture `derived-non-json-line` (derived from `t01-task`); edits none; `driver:transcript_truncated`, `driver:non_json`.
- `case-113`: A generated stream crosses sixty-four mebibytes. Capture `t01-task` (probe); edits `stream_overflow`; `driver:transcript_truncated`, `driver:stream_bound`.
- `case-114`: A generated result contains the synthetic Claude credential. Capture `t01-task` (probe); edits `credential_result`; `row:claude_credential_seen`, `driver:credential`.
- `case-115`: A generated assistant message emits four thousand ninety-seven calls. Capture `t01-task` (probe); edits `tool_uses`; `row:record_bound`, `driver:record_bound`.
- `case-116`: A generated second helper connection follows the prompt. Capture `t01-task` (probe); edits `second_helper`; `row:gateway_failure`, `driver:second_helper`.
- `case-117`: The session report fails isolation: extra_server. Capture `t01-task` (probe); edits `extra_server`; `driver:isolation`, `driver:isolation:extra_server`, `row:launch_isolation`.
- `case-118`: The session report fails isolation: not_connected. Capture `t01-task` (probe); edits `not_connected`; `driver:isolation`, `driver:isolation:not_connected`, `row:launch_isolation`.
- `case-119`: The session report fails isolation: tool_mismatch. Capture `t01-task` (probe); edits `tool_mismatch`; `driver:isolation`, `driver:isolation:tool_mismatch`, `row:launch_isolation`.
- `case-120`: The session report fails isolation: tool_search. Capture `t01-task` (probe); edits `tool_search`; `driver:isolation`, `driver:isolation:tool_search`, `row:launch_isolation`.
- `case-121`: The session report fails isolation: deferred_tools. Capture `t01-task` (probe); edits `deferred_tools`; `driver:isolation`, `driver:isolation:deferred_tools`, `row:launch_isolation`.
- `case-122`: The session report fails isolation: extension. Capture `t01-task` (probe); edits `extension`; `driver:isolation`, `driver:isolation:extension`, `row:launch_isolation`.
- `case-123`: The session report fails isolation: token_sum. Capture `t01-task` (probe); edits `token_sum`; `driver:isolation`, `driver:isolation:token_sum`, `row:launch_isolation`.
- `case-124`: The initialize report omits the planned model. Capture `t01-task` (probe); edits `model_absent`; `driver:model_changed`, `stop:model_changed`.
- `case-125`: A repeated captured task passes the session proof. Capture `t09-task-repeat` (probe); edits none; `driver:proof`, `driver:repeat`.
- `case-149`: Stream tool use absent from the gateway journal. `fate:unjournaled`, `row:call_mismatch`.
- `case-150`: Journal control without the added stream tool use, followed by a served-tool permission denial. `driver:result`, `end:result`.

- `case-151`: Serving the acceptable tools lets two repaired prompt trials complete their pools. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-152`: A repaired entry completes the current pool for case-014. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-153`: A repaired entry completes the current pool for case-015. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-154`: A repaired entry completes the current pool for case-016. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-155`: A repaired entry completes the current pool for case-042. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-156`: A repaired entry completes the current pool for case-043. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-157`: A repaired entry completes the current pool for case-044. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-158`: A repaired entry completes the current pool for case-045. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-159`: A repaired entry completes the current pool for case-046. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-160`: A repaired entry completes the current pool for case-047. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-161`: A repaired entry completes the current pool for case-048. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-162`: A repaired entry completes the current pool for case-049. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-163`: A repaired entry completes the current pool for case-050. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-164`: A repaired entry completes the current pool for case-051. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-165`: A repaired entry completes the current pool for case-052. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-166`: A repaired entry completes the current pool for case-053. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-167`: A repaired entry completes the current pool for case-054. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-168`: A repaired entry completes the current pool for case-055. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-169`: A repaired entry completes the current pool for case-056. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-170`: A repaired entry completes the current pool for case-057. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-171`: A repaired entry completes the current pool for case-059. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-172`: A repaired entry completes the current pool for case-060. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-173`: A repaired entry completes the current pool for case-061. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-174`: A repaired entry completes the current pool for case-062. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-175`: A repaired entry completes the current pool for case-063. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-176`: A repaired entry completes the current pool for case-064. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-177`: A repaired entry completes the current pool for case-065. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-178`: A repaired entry completes the current pool for case-066. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-179`: A repaired entry completes the current pool for case-068. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-180`: A repaired entry completes the current pool for case-076. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-181`: A repaired entry completes the current pool for case-077. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-182`: A repaired entry completes the current pool for case-078. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-183`: A sufficient recovery-run cap completes the interrupted pool and repairs case-079. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.

- `case-184`: Uses t01-task with fifteen seeded live trials; repairs the one-of-sixteen incomplete pool in driver cases pointing here, as well as their defective captures. LS9, LS11, LS13, LS31, LS45, LS27, LS28, LS34, LS35; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-185`: Uses t04-parallel with fifteen seeded live trials; repairs case-099’s parallel capture pool. LS9, LS11, LS13, LS31, LS45, LS27, LS28, LS34, LS35; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-191`: Uses t01-task with the one-second timeout seam and fifteen seeded live trials; repairs case-105’s timeout capture. LS9, LS11, LS13, LS31, LS45, LS27, LS28, LS34, LS35; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-211`: Uses t09-task-repeat with fifteen seeded live trials; repairs case-125’s repeated-task capture. LS9, LS11, LS13, LS31, LS45, LS27, LS28, LS34, LS35; `stop:completed`, `dimension:GREEN`, `result:P3`.
- `case-214`: A vacuous acceptable set stops before any trial. LS45, LS31, LS35; `stop:prompt_vacuous`.
- `case-215`: Unjournaled stream call with an error result is rejected. LS27, LS30, LS32; `fate:rejected`.
- `case-216`: Unjournaled stream call with no result is unsent. LS27, LS30, LS32; `fate:unsent`.
- `case-217`: A declared writer with no frozen list is not forwarded. LS39, LS40, LS4, LS5, LS41; `plan:writers`.
- `case-218`: Claude credential in standard error stops the run. LS30, LS31, LS32; `row:claude_credential_seen`.
- `case-219`: A completed pool repairs case-214. LS9, LS11, LS13, LS31, LS45; `stop:completed`, `dimension:GREEN`, `result:P3`.

- `case-223`: A held trial with an API retry is errored. LS28, LS30; `row:model_service`.
- `case-224`: Two model swaps fill the served pool and free the plan index. LS11, LS31, LS32; `stop:model_changed`.
- `case-225`: Init permission mode stops the trial. LS30; `row:permission_mode`.
- `case-226`: A credential variable in the helper environment fails launch. LS17, LS24, LS30, LS32; `row:launch_helper`.
- `case-227`: A refused hello followed by a correct hello runs the trial. LS24, LS27, LS28; `outcome:held`.
- `case-228`: Only refused hellos fail launch. LS24, LS30, LS32; `row:launch_helper`.

- `case-235`: An identical rejected call consumes the forwarded entry before the later call. LS27, LS30.
- `case-236`: A current live pool measured under an older version discloses it. LS11, LS36.
- `case-237`: An empty current pool does not disclose other Claude Code versions. LS36.
- `case-238`: A lifetime-issued session token is masked in the later tool result and store. LS23, LS32.
- `case-239`: A second upstream call exceeds the declared one-call window. LS25, LS30.
- `case-240`: Deleting a recovered unpublished transcript records its file digest. LS33, LS46, LS32.
- `case-241`: A full held pool includes a trial with a refused second upstream call. LS25, LS28, LS30, LS13.

- `case-242`: Earlier live-only condition is absent from a scripted record’s earlier pools (LS13; `json-shapes.md` §23).
- `case-243`: Oversized JSON-RPC error becomes `too_large` and counts `subject_error` (LS21, LS30).
- `case-244`: Echoed lifetime credential pairs after masking; call digest matches stored journal arguments (LS23, LS27; `json-shapes.md` §22).

- `case-245`: `initialize.commands` has a command whose builtin is false; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `nonbuiltin_command`; `driver:isolation`, `row:launch_isolation`.
- `case-246`: `initialize.output_style` is custom; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `output_style`; `driver:isolation`, `row:launch_isolation`.
- `case-247`: `initialize.current_permission_mode` is dontAsk; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `control_permission_mode`; `driver:isolation`, `row:launch_isolation`.
- `case-248`: `mcpTools` has an entry for an unserved name; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `extra_mcp_tool`; `driver:isolation`, `row:launch_isolation`.
- `case-249`: `mcpTools` lacks one served name; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `missing_mcp_tool`; `driver:isolation`, `row:launch_isolation`.
- `case-250`: `get_context_usage.tools` is non-empty; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `builtin_tools`; `driver:isolation`, `row:launch_isolation`.
- `case-251`: `categories` has an id outside the closed list; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `unknown_category`; `driver:isolation`, `row:launch_isolation`.
- `case-252`: `get_context_usage.agents` is non-empty; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `context_agents`; `driver:isolation`, `row:launch_isolation`.
- `case-253`: `mcpInstructions` names another server while served instructions are non-null; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `foreign_instructions`; `driver:isolation`, `row:launch_isolation`.
- `case-254`: `mcpInstructions` is non-empty while served instructions are null; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `unexpected_instructions`; `driver:isolation`, `row:launch_isolation`.
- `case-255`: A control reply holds the synthetic Claude credential; no prompt is sent, the launch row is `launch_isolation`, and the run stops `launch_failed` with zero trials, zero errored trials, one launch failure and zero spend (LS18, LS24, LS30, LS31). Capture `t01-task`; edit `credential_control`; `driver:isolation`, `row:launch_isolation`.
- `case-257`: A subject credential in a lifetime-window response is counted with no call.

- `case-258`: Tombstones are listed in numeric launch order. LS36, LS46; `store:tombstone`.
- `case-259`: A subject that serves instructions passes the isolation proof's instructions row. LS18, LS31; `stop:completed`, `dimension:GREEN`, `result:P3`, `driver:isolation`.
- `case-260`: The absent tool is the first in code-point order across both sets. LS45, LS31, LS35; `stop:prompt_tool_absent`.
- `case-261`: A forbidden tool the list lacks stops the run. LS45, LS31, LS35; `stop:prompt_tool_absent`.
- `case-262`: After eight calls exhaust a read tool, the server exits mid-call. A later call to the exhausted tool gets `cap`, while a tool below its cap gets `subject_gone`; neither reaches the subject. LS21, LS22, LS27, LS30; `fate:cap`, `fate:subject_gone`, `row:subject_gone`.

## Retired cases

Retired ids are never reused. These duplicate repairs now share their retained twin.

- `case-186`: retired. The identical clean capture repair is `case-184`.
- `case-187`: retired. The identical clean capture repair is `case-184`.
- `case-188`: retired. The identical clean capture repair is `case-184`.
- `case-189`: retired. The identical clean capture repair is `case-184`.
- `case-190`: retired. The identical clean capture repair is `case-184`.
- `case-192`: retired. The identical clean capture repair is `case-184`.
- `case-193`: retired. The identical clean capture repair is `case-184`.
- `case-194`: retired. The identical clean capture repair is `case-184`.
- `case-195`: retired. The identical clean capture repair is `case-184`.
- `case-196`: retired. The identical clean capture repair is `case-184`.
- `case-197`: retired. The identical clean capture repair is `case-184`.
- `case-198`: retired. The identical clean capture repair is `case-184`.
- `case-199`: retired. The identical clean capture repair is `case-184`.
- `case-200`: retired. The identical clean capture repair is `case-184`.
- `case-201`: retired. The identical clean capture repair is `case-184`.
- `case-202`: retired. The identical clean capture repair is `case-184`.
- `case-203`: retired. The identical clean capture repair is `case-184`.
- `case-204`: retired. The identical clean capture repair is `case-184`.
- `case-205`: retired. The identical clean capture repair is `case-184`.
- `case-206`: retired. The identical clean capture repair is `case-184`.
- `case-207`: retired. The identical clean capture repair is `case-184`.
- `case-208`: retired. The identical clean capture repair is `case-184`.
- `case-209`: retired. The identical clean capture repair is `case-184`.
- `case-210`: retired. The identical clean capture repair is `case-184`.
- `case-212`: retired. The identical clean capture repair is `case-184`.
- `case-213`: retired. The identical clean capture repair is `case-184`.
- `case-220`: retired. The identical clean capture repair is `case-184`.
- `case-221`: retired. The identical clean capture repair is `case-184`.
- `case-222`: retired. The identical clean capture repair is `case-184`.
- `case-229`: retired. The identical clean capture repair is `case-184`.
- `case-230`: retired. The identical clean capture repair is `case-184`.
- `case-231`: retired. The identical clean capture repair is `case-184`.
- `case-232`: retired. The identical clean capture repair is `case-184`.
- `case-233`: retired. The identical clean capture repair is `case-184`.
- `case-234`: retired. The identical clean capture repair is `case-184`.
