# Grading steering

A steering grade measures whether an agent under test picks a subject's tools for an authored prompt. This guide covers what a steering grade measures, how it is scoped, planned, approved and stored, what its scorecard shows, and how to run the scripted form that phase 6 ships.

The rules are steering collection specification 1.0, `docs/specs/steering-collection-1.0/` (clauses LS0 to LS46), together with conformance collection specification 1.3, `docs/specs/conformance-collection-1.3/` (family QL, `live-and-replay.md`). The two pair: a collector conforms to either only together with the other. Both are drafts until the owner ratifies and seals them. Where this guide and a specification differ, the specification governs.

## What a released build runs

A released build runs no live steering. Live steering with a real agent, Claude Code, comes in phase 7 (the plan's record, `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`, KTD16). Until then:

- A released `pql` refuses every live scope that includes `steering`, the plan-only run included, with `mode_usage`, exit 2, before any plan is stated and before any nonce is issued (LS38, QL1, QL59 condition 4).
- It refuses `--agent`, `--agent-script` and `--trial-store` in every mode with `mode_usage`, exit 2 (QL58, QL59 condition 1). A released build lists these flags for no mode.
- It refuses every offline scope that includes `steering` the same way, in every build (QL1).
- A replay grade accepts no steering scope (QL1).

The one way to run a steering grade today is the scripted agent, which only a `scripted` build offers (see "Running a scripted grade").

## What a steering grade measures

A steering grade asks, for each authored prompt: when the agent under test is given this prompt and the subject's tools, does its first relevant call go to a tool the author called acceptable, with no call to a tool the author called forbidden?

- **Prompt check.** One check for each prompt of the subject file's `steering` object, placed after the conformance checks (LS7). Its id comes from the prompt's name alone (LS8).
- **Trial.** One prompt sent once to the agent. The trial's outcome, `held` or `not_held`, is decided by its tool calls alone (LS28, LS27). Trials run one at a time (LS13).
- **Judge.** The judge decides every verdict, from the trials, by the rules of judge specification 1.0 section 9. The engine reports trials and no verdict. A prompt with too few trials is reported as not measured, not as red.
- **Errored trial.** A trial that fails on evidence from the harness side, such as a model service error, is errored and replaced (LS30, LS13). It never counts as the agent's miss.

A steering grade does not grade the subject's commands or its MCP server's conformance. That is the conformance scope.

## Scope

`--scope` takes plus-separated tokens in live mode. The steering scopes are `steering`, `conformance+steering` and `conformance+destructive+steering` (QL1).

- `steering` alone runs the steering trials and no conformance check. `--record-to` is refused with it (QL59 condition 6).
- A mixed scope runs the conformance part first and closes it before the first trial (QL64). `--record-to` then records the conformance exchanges only: steering exchanges are never recorded.
- A scope without `steering` places no prompt check, whatever the subject file declares.
- A scope that includes `compare` is refused in live mode (QL1).

Steering reads the `steering` object of a subject file of version `1.2` (LS1). A grade whose subject file has no `steering` object, or whose `live.mcp` is `"none"`, is refused with `steering_declarations_missing`, exit 2 (QL59). The other live declarations are described in `docs/live-grading.md`.

## The subject file's `steering` object

The object holds `steering_version` (`"1.0"`), `model`, `credential`, `estimate`, `live_safe` and `prompts` (LS2).

- `model` is the full model id of the agent's main-loop model. The price table holds three: `claude-sonnet-5-5`, `claude-opus-5-5` and `claude-haiku-5-5` (LS41). Another id is refused with `model_unpriced`.
- `credential` names the environment variable that holds the Claude credential and its kind, `subscription` (LS2, LS5). It is not one of the subject's own credentials.
- `estimate` is the expected dollars of one trial until the trial store holds trials to average (LS42).
- `live_safe` lists the subject's MCP tools the agent may call live, each with a `destructive` flag. A tool that is not live-safe is refused when the agent calls it, and the call still counts as called (LS4, LS21). Marking a writer live-safe is the author's claim that its effect stays inside the owner's account, for every argument the model can choose (LS4).
- `prompts` holds 1 to 16 prompts. Each has a `name`, the `text` sent, its `acceptable` and `forbidden` tool sets, and an optional `declared_count` of 16 to 100 trials, 40 when absent (LS3).

## The condition, the pool and the trials

A prompt's condition is a digest of everything that decides what a trial measures: the served tool list, the forwarded set, the model, the prompt's text and sets, the framing and harness profile, and the declared count (LS11). A pool is the trials of one prompt check under one condition (LS13).

- Trials from earlier runs under the same condition join the same pool. A run starts no trial for a pool that is full, so a second grade of an unchanged subject runs nothing new (LS13).
- Any change to the condition starts a new, empty pool. The old pool stays in the store as an earlier pool and is listed on the scorecard, and on a size overflow it is left out of the judge's input and labelled not judged (LS10, LS36).
- Renaming a prompt starts a new check. Editing its text or sets keeps the check and changes its condition (LS8).
- A trial that the engine's model-service evidence errors is replaced by the next trial of the pool. A pool needs at most `floor(D / 4) + 1` errored trials to be certain to be P0, with `D` its declared count, and then runs no more (LS13). A run stops after two errored trials in a row.

## The gateway and the harness profile

Each trial runs the agent against one MCP server that `pql` owns, the gateway (LS20).

- The gateway fronts the subject's real MCP server. It serves the agent the subject's tool list, forwards calls to live-safe tools, refuses every other call, and logs every call (LS21).
- It caps forwarded calls: 8 per tool for a tool with no remote effect, 2 per live-safe writer, and 24 in all, per trial. A call past a cap is refused and still counts as called (LS16, LS21).
- It masks the subject's credential values out of every result before the agent sees it (LS23).

The harness profile is the closed set of values the agent runs under: the server name `service`, the turn limit, the trial timeout, the per-trial dollar limit, the caps above, and the result size bounds (LS16). It has no author override. Its canonical object is part of every condition, so a later profile change starts new pools.

Each trial starts with an isolation proof read from the agent's own session report. A report that shows any instruction, hook, plugin, extra server or deferred tool stops the launch before the prompt is sent (LS18).

## The stated plan, the cap and approval

A live steering grade is approved from an exact stated plan, as a live conformance grade is (`docs/live-grading.md`, QL27). The plan's `steering` block (LS39) states:

- the agent, the model, the frozen tool list's digest and the forwarded set;
- each prompt's check id, condition, declared count and its scored, errored and remaining trials (LS40);
- each live-safe writer and its most runs (`writers`);
- the most launches, the most API calls the subject can receive, and three dollar figures: expected, worst case, and one trial's worst case (LS42);
- the `--steering-cap` value, or `null`.

Facts about approval and cost:

- `--steering-cap <dollars>` caps the dollars of steering trials. It is a plain decimal such as `25` or `12.5`. It is refused without a steering scope (QL59 condition 5).
- A non-interactive grade needs a cap and is refused with `steering_cap_missing` without one. An interactive approval needs none (QL27).
- The plan-only run and the approving grade must be given the same cap, agent and script, because the plan holds them (QL27).
- Before each launch, `pql` adds the dollars this run has charged to the next trial's worst case. When the sum passes the cap, the run stops with `cap_reached`. A running trial is never stopped by the cap (LS43). A cap of `0` is allowed and stops before the first trial.
- The first thing a grade does after the approval is start the subject's server once to compare its tool list with the plan's frozen list. A different list is recorded as the new frozen list and the run stops with `condition_changed`, before any trial. The next plan states the new list (LS45).
- The dollar figures are an estimate at the public API's prices. Under a subscription credential the grade does not pay them, and the plan's usage limits apply (LS36, LS41).

## The trial store

The trial store keeps every trial under a directory named for the subject file's path (LS32). Each launch has a launch record, a process record, the prompt-sent mark, the masked transcript and an observation record. The observation record is the commit point: the judge reads only observation records, so deleting a transcript changes no pool and no verdict (LS32, LS9).

- The live trial store is a directory `steering/` in the engine's store. The scripted agent uses the directory `--trial-store` names, which must not be the live trial store or lie inside it (QL59 condition 3).
- Every live run first recovers orphaned launches of its subject file: a killed trial becomes an errored trial and is charged its worst case (LS33).
- Every stored file is masked and scanned for credentials before it is written (LS23). A transcript can still hold tool results from the live account, including other people's data. Treat the store as sensitive.
- The store keeps every transcript until `pql steering delete-transcripts <subject-file>` deletes it (LS46). The command takes the subject-file lock and runs no grade. It deletes the transcript of each trial that has an observation record, and leaves a tombstone, `transcript.deleted.json`, holding the transcript's digest; the observation record stays, so no pool or verdict changes. `--before <time>` limits it to trials that ended before an RFC 3339 time, `--dry-run` lists what it would delete, and `--json` writes that list as one JSON line. A subject file that was moved or deleted is named by its old absolute path. A held lock exits 70, a malformed argument 64. The scorecard lists each tombstone as deleted.

## What the scorecard shows

Beside each prompt's judge result the scorecard states trials held out of trials run with the interval, the trials by end kind and by errored row, the calls refused at a cap, and the subject builds and Claude Code versions the trials ran (LS36). It then lists, in this order: the disclosures that apply, the prompts as records, launch failures, recovered trials, deleted transcripts, earlier pools not judged, and the stop kind of the run.

Stop kinds are `completed`, `cap_reached`, `condition_changed`, `prompt_tool_absent`, `prompt_vacuous`, `model_changed`, `launch_failed`, `run_error`, `errored_in_a_row`, `request_bound` and `interrupt` (LS31). Every stop except `interrupt` runs the judge, and a prompt with trials missing is reported as not measured.

The disclosures include `sampling_unknown` (Claude Code reports no sampling), `cost_estimate`, `writers_live`, `p0_until_renamed`, `data_to_model` and `claude_code_other` (LS36).

A scripted grade is never anchored. Its trials claim the tier `scripted`, so the judge refuses an anchor of it (LS8).

## The scripted agent and its script

The scripted agent replaces the model and nothing else. It makes real calls through the real gateway, the real relay and the real subject server (LS26). It is not a live agent, reads no Claude credential, and its trials never enter the live trial store.

The script is a JSON file of at most 4 MiB (LS26, `docs/specs/steering-collection-1.0/json-shapes.md` section 26):

- `script_version` (`"1.0"`), `model`, `sampling` and `launches`, from 1 to 4,096 entries taken in run order.
- Each launch entry names the prompt the engine must be launching, whether and how the agent reaches the gateway, its messages and their calls, its end kind, its cost and any harness evidence.
- A script states observations only. The engine decides every outcome and every errored row, so a script cannot make a trial held except by making the call.

A script that cannot be read or fails its schema is refused with `agent_script_unreadable`, exit 2, before the plan (LS37). Examples are the `script.json` files under `docs/specs/steering-collection-1.0/cases/`.

## Running a scripted grade

Only a `scripted` build offers the scripted agent. Build `pql` and `pql-relay` from one clean checkout, both with the tag (the relay refuses a build that differs from `pql`'s):

```sh
GOTOOLCHAIN=local go build -tags scripted -o "$BIN/pql" ./cmd/pql
GOTOOLCHAIN=local go build -tags scripted -o "$BIN/pql-relay" ./cmd/pql-relay
```

Never install a `scripted` build as the released `pql`: it is for tests and continuous integration only.

The command form is the live grade of `docs/live-grading.md` with three flags added. State the plan first, then approve it with the same flags:

```sh
"$BIN/pql" grade <subject-file> --mode live --scope steering \
  --agent scripted --agent-script <script.json> --trial-store <dir> \
  --steering-cap 5 --plan-only --json
"$BIN/pql" grade <subject-file> --mode live --scope steering \
  --agent scripted --agent-script <script.json> --trial-store <dir> \
  --steering-cap 5 --approve <digest>:<calls>:<cost>:<nonce>
```

A scripted grade still calls the subject's real MCP server, so it needs a subject file whose origin is a loopback `http` origin, credential values that begin `pql-synthetic-`, and a fake API behind the origin (`--seam origin-map=...`). The repository's corpus runner supplies all three from `testdata/live-subject` and `internal/fakeapi`. The simplest way to run a whole scripted steering grade is to run one of its cases. This case fills a pool of 16 held trials and stops `completed`:

```sh
PQL_LIVE_CORPUS=1 GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly \
  go test -count=1 -tags scripted ./internal/corpusrunner \
  -run 'TestSteeringWalkingCorpus/case-011$' -v
```

The test builds the scripted `pql`, runs the case's plan-only, approval and grade against the synthetic subject, and compares the whole record, report and scorecard with the case's expected result. Leave off the `-run` pattern to walk every case; `./check.sh` does this.

To see the released refusal, run a released `pql` with `--mode live --scope steering --plan-only --json` and any subject file path. It exits 2 with `refusal` `{"rule": "QL1", "cause": "mode_usage"}`.

## What a steering grade cannot show

- It does not run a live agent in phase 6, so no steering number from a released build exists.
- With a live agent, Claude Code reports no sampling, so a baseline cannot say whether two runs sampled alike (LS8, `readings.md`).
- A trial's cost, the isolation proof and the agent's behavior depend on the Claude Code version. The version is recorded per trial and is not part of the condition, so one verdict can span versions (LS11, LS36).
- Settings an organization's server delivers to a Team or Enterprise credential leave no file the engine can check (LS15).
- The limits of this version are stated in `docs/specs/steering-collection-1.0/readings.md`.

## Related

- `docs/specs/steering-collection-1.0/`: the rules, LS0 to LS46, with `json-shapes.md`, `fixed-texts.md` and the corpus.
- `docs/specs/conformance-collection-1.3/live-and-replay.md`: QL1, QL27, QL58, QL59 and QL64, which govern scopes, approval, flags, refusals and mixed scopes.
- `docs/live-grading.md`: live and replay grading of conformance.
