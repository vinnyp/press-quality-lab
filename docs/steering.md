# Grading steering

A steering grade measures whether an agent under test picks a subject's tools for an authored prompt. This guide covers what a steering grade measures, how to run it with Claude Code, how it is scoped, planned, approved and stored, what its scorecard shows, and how to run the scripted form the test corpus uses.

The rules are the steering collection specification, `docs/specs/steering/` (clauses LS0 to LS46), together with the conformance collection specification, `docs/specs/conformance/` (family QL, `live-and-replay.md`). The two pair: a collector conforms to either only together with the other. The current versions are steering 1.3 and conformance 2.0, which are not yet approved. Their sealed predecessors are steering 1.2 and conformance 1.5. Steering grades keep their rules and verdicts, and stored trials keep counting. Where this guide and a specification differ, the specification governs.

## What steering 1.2 changes for you

Steering 1.2 pairs with collection 1.5. It adds two priced models and keeps the earlier rules below:

- **Two more models are priced.** `claude-sonnet-5-6` and `claude-opus-5-6` use the same price rows as their 5.5 counterparts. Their trial worst cases are $5.78 and $11.06.
- **Stored trials keep counting.** The strings that name stored and stated forms stay as they were: the `steering` object's `steering_version` is still `"1.0"`, and so are the plan's, the record's and the report's, the agent script's `script_version` and the condition's rulebook. The collector revision stays `1`. Steering 1.2 reads every trial-store file steering 1.0 or 1.1 wrote, so a pool gathered under either still counts.
- **A file that marks a tool both live-safe and `must_not_run` is refused.** `must_not_run` is a collection 1.4 declaration in `live.mcp.tools` (`docs/live-grading.md`). A tool the engine must never call cannot be one the agent may call.
- **Two declarations of one tool must agree.** The `destructive` flag on a `live_safe` entry and the `destructive` declaration on the same tool in `live.mcp.tools` are both yours to give. A file whose two differ is refused. A tool entry that declares no `destructive` differs from nothing.
- **A changed listing starts new pools.** The served tool list is part of the condition, each tool's hints included. A server that changes anything it lists, a corrected hint among them, starts new pools for every prompt, and the plan's trials and dollars count them. This was already how steering 1.0 behaved. Version 1.1 states it. Fix a hint only when you accept new trials.
- **The `steering` object is read from a subject file of version `1.2` to `1.5`**, and is unchanged.
- **The steering rulings in the errata of steering 1.0** (entries E-1 to E-25) still bind the clauses that 1.2 keeps.

A changed model starts new pools. Adding a price row leaves pools under an unchanged model counting.

## Running a live steering grade

A live steering grade runs the installed Claude Code as the agent under test. Take these steps in order. The first run on a subject cannot start a trial, so the path has a setup run in it.

1. **Set the credential.** The subject file's `steering.credential.env` names an environment variable. Set it to the Claude subscription token you want the trials to use, in the shell that runs `pql`. `pql` passes the value to Claude Code as `CLAUDE_CODE_OAUTH_TOKEN` and to no other process (LS44). It never prints the value. Claude Code must be installed and found on `PATH` as a native executable, and the machine must have no managed Claude Code policy (see "Refusals before the plan").
2. **Plan.** State the plan with a cap of `0`:

   ```sh
   pql grade <subject-file> --mode live --scope steering --steering-cap 0 --plan-only --json
   ```

   A subject with no stored tool list has no frozen list, so the plan states `frozen` as `null`, an empty forwarded set, and the trials every prompt would need. The worst case in this plan is a bound on trials that this run will not start.
3. **Setup run.** Approve that plan with the string the plan prints (`<digest>:<calls>:<cost>:<nonce>`; for the scope `steering` the calls and cost parts read `0:0`, so check the figures `pql` prints beside the string, described below):

   ```sh
   pql grade <subject-file> --mode live --scope steering --steering-cap 0 --approve <digest>:0:0:<nonce>
   ```

   The run starts the subject's server once, records its tool list as the frozen list, and stops with `condition_changed` before any trial. A cap of `0` lets no trial start (LS43, LS45), so the setup run makes no model call. The server start counts against the subject's declared `calls_per_start`. The credential variable must be set for this run, but the setup run does not test the Claude login: no trial runs, so a token that is expired or wrong is found only by a later run.
4. **Plan again.** Run the plan-only command again with the cap you intend to spend, for example `--steering-cap 15`. This plan has the frozen list's digest, the forwarded set, each live-safe writer and its most runs, each prompt's check id and trial counts, the most launches, `subject_calls_max` (the most calls the run can make to the subject's API) and three dollar figures.
5. **Review.** Read the plan before you approve it:
   - the prompts, and which tools the agent can call, with their declared effects (`writers` lists the live-safe writers);
   - `subject_calls_max`;
   - `expected`, `worst_case` and `per_trial_worst_case`, and `cap`.
6. **Approve and run.** Give the grade the same flags as the plan-only run, with `--approve`. A non-interactive grade needs `--steering-cap`; an interactive one asks for the word `yes` and needs none.

   ```sh
   pql grade <subject-file> --mode live --scope steering --steering-cap 15 --approve <digest>:0:0:<nonce>
   ```

If the subject's tools change later, the next run records the new list and stops with `condition_changed` again. State a new plan from it. Every pool under the old condition stays in the store as an earlier pool (LS10).

### What the notices on standard error say

`pql` adds three lines to standard error, for the live steering path only. They change no report, plan, scorecard or standard output.

- A plan-only run prints a line with the plan's cap (or `no cap`), its worst case and its `subject_calls_max`, because the calls and cost in the approval string leave out the steering limits: they read `0:0` for the scope `steering` alone and count only the other scopes otherwise. With no cap, the line also says the plan cannot be graded non-interactively, and that to grade without a prompt you state a new plan with `--steering-cap` and approve that plan; a non-interactive grade of the no-cap plan is refused with `steering_cap_missing`.
- A plan-only run prints a line naming the declared Claude credential variable when it is unset or empty. It never prints a value. A plan stated with the variable unset binds no Claude credential, so its approval accepts any Claude credential (LS44). Set the variable and plan again if you want the approval tied to one.
- When a first run stops with `condition_changed` and no tool list was stored before it, a line says the setup succeeded and that the next step is a new plan. A later change of the list does not print it.

### What to know before you approve

- **The cap limits spending, not the worst case.** `--steering-cap` stops the next launch when the dollars charged so far plus that trial's worst case pass the cap (LS43). It does not lower the `worst_case` figure in a plan, and the first plan's worst case counts trials the setup run never starts. A trial that reports no cost is charged its worst case, $5.78 on `claude-sonnet-5-5`.
- **The digest covers the executable only.** The plan states the path, the digest and the version of the Claude Code executable. When Claude Code is a macOS app bundle, `pql` copies the whole bundle, because the system kills a lone copy of its executable (errata E-11 of steering 1.0), but the digest identifies the executable alone, not the rest of the bundle.
- **A stop can take about 30 seconds.** When a trial ends while a forwarded call is under way, `pql` lets that call finish within its own bound of 30 seconds (LS16), so a write is not left half done. An operator interrupt does not wait: it cuts the call off.
- **A crash leaves a process behind, and the next run stops it.** Every live run begins by recovering launches of the same subject file that have no result: a process still running is stopped, and its trial is stored as errored under `recovered` and charged its worst case (LS33). Run `pql` once more before you look for stray Claude Code processes by hand.
- **A trial can hold real data.** The store keeps transcripts that may hold tool results from the live account. See "The trial store".

### Refusals before the plan

Each refusal below exits 2 with its cause in the report's `refusal`, except the exit 70 ones named after the list. A cause can have more than one reason; the report names the rule. The refusals come in the order of QL59's table (`docs/specs/conformance/live-and-replay.md`) and LS37 (`docs/specs/steering/plan-and-cost.md`). The steering refusals before the plan come in this order: `mode_usage`, `steering_declarations_missing`, `model_unpriced`, `agent_policy_managed` and `agent_unavailable`. They are stated even in a plan-only run. `key_missing` comes next but applies to a grade only, never to a plan-only run (QL59, LS44). Two more causes of QL59 come between `key_missing` and the plan, and are listed below with the steering subset: `credential_form_mismatch` and `identity_check`. After the plan, `approval_missing` comes before `steering_cap_missing`, and `approval_mismatch` follows.

- `steering_declarations_missing`: the subject file is not version `1.2` to `1.5`, has no `steering` object, or its `live.mcp` is `"none"` or a placeholder.
- `model_unpriced`: the `model` is not one of the five in the price table.
- `agent_policy_managed`: the machine has managed Claude Code policy, a managed settings file or an MDM preference of the kinds LS15 lists. `pql` does not run Claude Code there. Settings that an organization's server delivers leave no file and are not found.
- `agent_unavailable`: `claude` is not on `PATH`, resolves to something that is not a native executable (a script is not supported), or its `--version` run fails, times out after 10 seconds or prints nothing.
- `key_missing`: in a grade, not a plan-only run, a credential variable is unset or empty. This covers the Claude credential's variable and each of the subject's own.
- `credential_form_mismatch`: a supplied credential value of a secret credential does not follow its declared form (QL11). A plan-only run refuses only a value that is set and non-empty.
- `identity_check`: a loopback `http` origin with a supplied credential value that does not begin `pql-synthetic-` (QL10). A plan-only run refuses only a value that is set and non-empty. The same cause is also given after the approval when the origin does not answer the identity check.
- `approval_missing`: a non-interactive grade has no approval. It is checked before `steering_cap_missing`.
- `steering_cap_missing`: a non-interactive grade has a plan with no cap.
- `approval_mismatch`: the flags, the subject file, or a bound credential value differ from the plan-only run's. An approval made with one Claude credential does not run with another.
- `mode_usage`: a flag or scope the mode does not take, such as `--steering-cap` without a steering scope, a cap that is not a plain decimal, or `--record-to` with the scope `steering`.

Some refusals exit 70. Two come before the plan, in this order: `subject_locked`, when another live run holds the lock on the same subject file, which refuses even a plan-only run and comes before `pql`'s pre-check, and `relay_unusable`, when `pql-relay` is missing, unreadable, wrongly owned, writable by others, or from another build. Two come after the approval is checked: `copy_changed`, when the copy of Claude Code, or of `pql-relay`, no longer has the approved digest, or when the Claude Code executable was removed after the approval (errata E-23), and `relay_bind`, when the relay cannot start, bind or report ready within 10 seconds. `real_home_unreadable` also exits 70 after the approval, but only when the scope includes conformance. An exit 70 with no refusal cause and a message about a bundle means `pql` could not copy the Claude Code app bundle.

### Claude Code's standard error

Claude Code's standard error has no total byte bound. `pql` scans all of it for the Claude credential as it arrives, keeps at most 1 MiB of it plus a 4 KiB tail for diagnostics, and the trial's time limit bounds the total (errata E-22 of steering 1.0).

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

Steering reads the `steering` object of a subject file of version `1.2` to `1.5` (LS1). A grade whose subject file has no `steering` object, or whose `live.mcp` is `"none"`, is refused with `steering_declarations_missing`, exit 2 (QL59). The other live declarations are described in `docs/live-grading.md`.

## The subject file's `steering` object

The object holds `steering_version` (`"1.0"`), `model`, `credential`, `estimate`, `live_safe` and `prompts` (LS2).

- `model` is the full model id of the agent's main-loop model. The price table holds five: `claude-sonnet-5-6`, `claude-opus-5-6`, `claude-sonnet-5-5`, `claude-opus-5-5` and `claude-haiku-5-5` (LS41). Another id is refused with `model_unpriced`.
- `credential` names the environment variable that holds the Claude credential and its kind, `subscription` (LS2, LS5). It is not one of the subject's own credentials.
- `estimate` is the expected dollars of one trial until the trial store holds trials to average (LS42).
- `live_safe` lists the subject's MCP tools the agent may call live, each with a `destructive` flag. A tool that is not live-safe is refused when the agent calls it, and the call still counts as called (LS4, LS21). Marking a writer live-safe is the author's claim that its effect stays inside the owner's account, for every argument the model can choose (LS4). A tool declared `must_not_run` cannot be marked, and a `destructive` flag that differs from the one in the tool's `live.mcp.tools` entry is refused (LS4).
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
- The price table is part of the rules. Before a steering version is approved, every value in it is read again from the provider's public pages (`docs/contributing-a-version.md`). Between versions a published price can change and the table does not.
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

The script is a JSON file of at most 4 MiB (LS26, `docs/specs/steering/json-shapes.md` section 26):

- `script_version` (`"1.0"`), `model`, `sampling` and `launches`, from 1 to 4,096 entries taken in run order.
- Each launch entry names the prompt the engine must be launching, whether and how the agent reaches the gateway, its messages and their calls, its end kind, its cost and any harness evidence.
- A script states observations only. The engine decides every outcome and every errored row, so a script cannot make a trial held except by making the call.

A script that cannot be read or fails its schema is refused with `agent_script_unreadable`, exit 2, before the plan (LS37). Examples are the `script.json` files under `docs/specs/steering/cases/`.

## Running a scripted grade

Only a `scripted` build offers the scripted agent; a released build refuses `--agent`, `--agent-script` and `--trial-store` (QL58). Build `pql` and `pql-relay` from one clean checkout, both with the tag (the relay refuses a build that differs from `pql`'s):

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

## What a steering grade cannot show

- With a live agent, Claude Code reports no sampling, so a baseline cannot say whether two runs sampled alike (LS8, `readings.md`).
- A trial's cost, the isolation proof and the agent's behavior depend on the Claude Code version. The version is recorded per trial and is not part of the condition, so one verdict can span versions (LS11, LS36).
- Settings an organization's server delivers to a Team or Enterprise credential leave no file the engine can check (LS15).
- The limits of this version are stated in `docs/specs/steering/readings.md`.

## Related

- `docs/specs/steering/`: the rules, LS0 to LS46, with `json-shapes.md`, `fixed-texts.md` and the corpus.
- `docs/specs/conformance/live-and-replay.md`: QL1, QL27, QL58, QL59 and QL64, which govern scopes, approval, flags, refusals and mixed scopes.
- `docs/live-grading.md`: live and replay grading of conformance.
