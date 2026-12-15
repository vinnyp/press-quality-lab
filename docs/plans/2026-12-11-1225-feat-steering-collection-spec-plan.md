---
title: Steering Collection Specification - Plan
type: feat
date: 2026-12-11
topic: steering-collection-spec
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Steering Collection Specification - Plan

Ids in this plan carry an `S` prefix (SR, SKD, SA, SF, SAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective.** The owner can trust a live steering grade of one real printed CLI. Every authored prompt is measured by trials whose text, tools, isolation, outcome rules and cost are fixed in a sealed specification. Phase 6 also builds the scripted pipeline through the grade command, so phase 7 adds only the live Claude Code driver and its smoke run without inventing behaviour, and phase 8 can run the milestone's live steering grade.
- **Means.** Steering collection specification 1.0, a minimal conformance collection specification 1.3, the SR3 amendments to R43 and R62, a scripted agent behind the agent interface, and a steering corpus run through the test entry (engine plan §5, phase 6). The engine runs that corpus end to end through the grade command (KTD1, KTD5).
- **Product authority.** The owner ratifies steering 1.0, conformance 1.3 and the SR3 amendments together, and approves the count and cost of every paid run, including the SR45 probe. The Claude Code driver and its live smoke run (phase 7), phase 8's live grade, and the predecessor-parity gaps deferred on 2026-12-11 are not active scope.
- **Open blockers.** None. The SR45 probe (U5) gates the specification text, not the start of work.
- **Dates.** Phase 6 is due by 2027-02-13, and the milestone deadline is 2027-03-31 (engine plan §6).
- **Execution profile.** Three pull requests (KTD1). PR1 lands groundwork that adds no package to the released `pql`. The paid probe (U5) runs on PR1's merged code. PR2 holds the amendments, both specifications, the engine build, the corpus and the seal. PR3 closes the phase. Code units are dispatched to coding workers in dedicated worktrees, gated by `./gate.sh`, and reviewed before they land on the branch.
- **Stop conditions.** Stop and return to the owner when:
  - the SR45 probe fails any of its checks, including when no way to read the session report before the prompt leaves the model's context untouched for the subscription credential;
  - a sealed text or requirement can honestly be read two ways (`AGENTS.md`);
  - the different-model review leaves an open Blocker or Major;
  - a model or live API call would run without the owner's approval of its count and cost;
  - the macOS launcher evidence fails.
- **Who finishes.** The agent builds, reviews and opens each pull request. The owner approves the probe's count and cost, runs the macOS launcher evidence on their machine, ratifies the specifications and the amendments, and merges each pull request.

---

## Product Contract

### Summary

Steering collection specification 1.0 defines a live steering trial. Claude Code runs headless in an empty configuration, with one MCP server: a gateway that `pql` owns. The gateway fronts the subject's real MCP server, forwards calls to tools the subject file declares safe to run live, refuses every other call, and logs everything. Each trial is journaled, approved as part of an exact stated plan, and priced in dollars. A scripted agent and a corpus prove the rules on Linux CI.

### Problem Frame

The milestone (engine plan §1) needs one real printed CLI graded on steering with live trials against a model. Judge specification 1.0 already decides a steering verdict from finished trials (rulebook §9: S1 to S3, T1 to T4, P0 to P5, K1 to K4). Nothing yet says how a trial is run, isolated, observed, attributed, stored, priced or tested. The engine plan's §3 lists these as unspecified, and its risk table names a harness failure scored as the agent's, or the reverse, as a risk phase 6 must close.

Two sealed texts currently forbid live steering. R43 and collection 1.2's QL1 accept only the conformance scopes in live mode. Collection 1.2's subject file reserves a `prompts` object that holds nothing but a version string.

The predecessor engine ran steering through Claude Code headless. It scored set membership by majority vote, with no interval, no declared framing, no recorded sampling and no budget cap. Its own successor plan says no steering number from it is a reliable baseline (`docs/requirements.md` "Steering is designed new, not ported"). This plan keeps its harness and replaces everything around it.

### Actors

- SA1. Owner. Authors the prompts and the live-safe declarations, approves each stated plan and the probe, and ratifies the specifications.
- SA2. Agent under test. The model inside Claude Code whose tool choices the trials observe (requirements actor A3).
- SA3. Subject. The printed CLI's MCP server and the real API behind it.
- SA4. Engine. `pql`, with its MCP gateway, the phase 5 relay, the trial journal and the judge.

### Key Decisions

- SKD1. **The subject's tools are its MCP server tools.** Governs SR6, SR14. (session-settled: user-approved — chosen over CLI commands through a shell, both surfaces, and the CLI with its skill file: the first relevant call is unambiguous, and the engine already has an MCP client.)
- SKD2. **Claude Code headless is the harness.** Governs SR9, SR10, SR40. (session-settled: user-directed — chosen over the engine's own model-API loop, which would have met R13 exactly and allowed live compare, and over a pluggable harness interface: the owner preferred real agent behaviour and accepted that sampling is never reported.)
- SKD3. **Tool calls run live, and trials run to the end.** Governs SR15, SR18. (session-settled: user-directed — chosen over a real server offline with a seeded store, stopping at the first call, and stub answers: realistic behaviour after the first call.)
- SKD4. **Undeclared tools are refused but still count as called.** Governs SR7, SR15. (session-settled: user-approved — chosen over hiding write tools and letting everything through.)
- SKD5. **Claude Code's version is recorded per trial and does not start a new pool.** Governs SR13. (session-settled: user-directed — chosen over putting the version in the framing digest and pinning one version: cheaper over time, at the cost that one verdict can span two releases.)
- SKD6. **Either a subscription token or an API key, named by the subject file.** Governs SR8. (session-settled: user-directed — chosen over a subscription token only and an API key only.) Revised by the owner on 2026-12-12: steering 1.0 accepts a subscription token only; the API-key kind waits for a later version, because no API key was available for the SR45 probe.
- SKD7. **Cost is stated and capped in dollars as Claude Code reports them.** Governs SR30, SR31. (session-settled: user-approved — chosen over tokens and a trial count alone.)
- SKD8. **Upstream API errors during a trial count normally.** Governs SR21. (session-settled: user-approved — chosen over errored-and-replaced and errored only before the first call.)
- SKD9. **R43 is amended and a minimal conformance 1.3 is sealed with steering 1.0.** Governs SR2, SR3. (session-settled: user-approved — chosen over reading a steering scope as implying live mode, and over a separate steering command, which would have meant rewording R32 and the engine plan.)
- SKD10. **Steering baselines work under a stated reading of R29 against E11.** Governs SR41. (session-settled: user-approved — chosen over refusing live steering anchors in 1.0 and over asking for a judge 1.1.)
- SKD11. **An unattended run is approved by plan digest and nonce plus a dollar cap.** Governs SR32, SR33. (session-settled: user-approved — chosen over a dollar cap alone, which strains R62, and attended-only runs.)
- SKD12. **Write tools may be declared live-safe.** Governs SR7, SR30, SR44. (session-settled: user-directed — chosen over reads-only in 1.0: more realistic later behaviour, accepting that a wrong call can reach the account.)
- SKD13. **A pql-owned gateway fronts the subject's server.** Governs SR14 to SR17. (session-settled: user-approved — chosen over refusing undeclared calls at the relay: a server can act locally before it sends HTTP, and without a gateway the Claude credential would reach the subject and nothing would freeze the tool list or log the agent's calls.)
- SKD14. **A live-safe writer stays inside the owner's account and notifies no one.** Governs SR7. (session-settled: user-approved — chosen over any declared writer: forty trials of a writer that messages or charges a third party would reach real people.) The owner narrowed it on 2026-12-11 so that a live-safe writer's effect is also not visible to anyone outside the account, because a tool result can carry third-party text that steers the agent toward a writer.
- SKD15. **A live compare scope is refused.** Governs SR29, SR42. (session-settled: user-approved — chosen over running it with a warning: with no sampling reported, its comparison can only read not-measured, so arm A's trials would buy nothing.)
- SKD16. **The subject's server starts fresh for each trial.** Governs SR14, SR43. (session-settled: user-approved — chosen over one server per run: a long-lived server lets one trial's local state change what the next trial sees.)
- SKD17. **A rebuilt subject continues its pool.** Governs SR24, SR27. (session-settled: user-approved — chosen over putting the subject build in the condition, which would restart every pool on each rebuild; each trial records the build instead.)
- SKD18. **Harness limits are sized on the real subject as well as the synthetic one.** Governs SR18, SR45. (session-settled: user-approved — chosen over sizing on the synthetic subject alone: limits too tight for a real CLI would score harness-made reds against the agent, and fixing them later restarts every pool.)
- SKD19. **The corpus does not reach K1 to K4.** Governs SR38. (session-settled: user-approved — chosen over adding an arm-A declaration to conformance 1.3: no steering 1.0 path runs a compare scope, and judge 1.0's own cases cover K1 to K4.)
- SKD20. **The condition covers what the agent is served.** Governs SR14, SR24. (session-settled: user-approved — chosen over passing the subject's tool fields through with the condition unchanged: annotations and metadata keys change how Claude Code calls a tool, and the scope changes which calls are forwarded.)
- SKD21. **One harness profile serves both credential kinds.** Governs SR10, SR18. (session-settled: user-approved — chosen over bare mode for an API key with the profile in the condition: the model sees the same context whichever credential runs it.) Revised by the owner on 2026-12-12: with SKD6 revised, 1.0 has one credential kind, so the profile serves the subscription token alone; the rule stands for any kind a later version adds.
- SKD22. **A mismatch found before the prompt stops the run with no trial.** Governs SR23, SR30. (session-settled: user-approved — chosen over keeping the trial under its new condition: no money is spent on a trial in a pool no plan approved.)
- SKD23. **Errors before the model's first response still spend the error budget.** Governs SR21, SR26. (session-settled: user-approved — chosen over treating them as launch failures with no index: the requirements and SAE2 stand, and the specification states that a prompt can stay at P0 until it is renamed or its condition changes.)

### Requirements

**Specification form and versions**

- SR1. Steering collection specification 1.0 takes the form of the conformance collection specifications: stable rule ids, closed lists, worked cases, schemas, a runner and a digest kit. It is sealed as `docs/specs/steering-collection-1.0/`.
- SR2. A minimal conformance collection specification 1.3 changes only what live steering needs, and publishes the changes as a closed list. Before drafting, its author sweeps `live-and-replay.md` and its schemas for every clause that assumes live means conformance only. The list holds at least:
  - QL1's table, made total over mode and scope, so that live mode accepts the steering scopes, replay stays conformance-only, and offline steering and the test entry each have a stated outcome;
  - a subject-file version holding a steering object whose schema steering 1.0 owns (prompts, the live-safe marking, model, credential and cost estimate of SR6 to SR8 and SR31);
  - QL3 and QL4, so that a live prompt check takes the id steering 1.0 defines and the live lane may hold prompt entries;
  - QL26, QL27 and the stated-plan schema, so that one plan and one approval cover a mixed scope and steering's dollar cap applies to steering trials only;
  - every schema's version constant, with 1.2 recording sets, baselines and named-list promotions carried forward as usable.

  A 1.2 file moved to the new version with only steering content added keeps every offline and live check id. Every 1.2 case keeps its judge input and outcome; only version fields change.
- SR3. R43 is amended so that live mode accepts the steering scopes while replay accepts only the conformance scopes. R62's "no cap and no stop for cost", and the 2026-12-02 answer that a live grade is attended by definition, are amended or given a stated reading so that they govern conformance scopes only. Each change is reworded in place and listed with its date in the requirements preamble, as R64, R74 and R95 were, with the requirements digest updated in the same pull request.
- SR4. Steering 1.0 is reviewed by a standards reviewer and by a different model. It keeps a private half outside every repository, a set of private cases and a catalogue of seeded mistakes, recorded by digest in its seal note. The owner ratifies it together with conformance 1.3 and the SR3 amendments.

**Prompts and the subject file**

- SR5. Prompts live in the subject-file version that conformance 1.3 defines. Their structure is validated in every mode, and a scope without steering places no prompt checks, as AE9 requires.
- SR6. Each prompt has the following, and the two sets name tools of the subject's MCP server:
  - a stable name, from which its check id is derived alone (R31);
  - its text;
  - a non-empty acceptable set;
  - a forbidden set, which may be empty and is disjoint from the acceptable set;
  - an optional declared count of at least 16, which is 40 when absent (T4).

  A prompt whose sets name a tool absent from the frozen tool list stops the run before any trial, naming the prompt and the tool.
- SR7. The subject file marks each MCP tool that is safe to run live in steering, writers included. A writer may be marked only when its effect stays within data the owner's account controls and notifies no one else, R53's first two conditions for remote-safe, and is not visible to anyone outside the owner's account. A live-safe writer classed destructive is forwarded only in a scope that includes `destructive` (R16, R56); in any other scope it gets the fixed refusal and still counts as called. The marking is steering's own and leaves collection 1.2's `remote_safe` and finding FL-2 unchanged.
- SR8. The subject file names the model by its full model id. It also names the environment variable that holds the Claude credential, and that credential's kind, which in 1.0 is always a subscription token (SKD6 as revised on 2026-12-12).

**Harness and isolation**

- SR9. The agent under test is Claude Code, run headless as one fresh process per trial. It has no built-in tools, no session persistence and no model fallback, pql's gateway is its only MCP server, and the gateway's tools are callable without a permission prompt.
- SR10. Each trial runs with an empty Claude Code configuration, home and working directory, created under the system's temporary directory with no ancestor holding instruction files. Its environment is built from a closed list the specification gives: the one Claude credential, the home and configuration redirects, the switches that turn off auto-update, telemetry, error reporting and other nonessential traffic, the switch that keeps Claude Code's credentials out of the processes it starts, and the switches SR45 shows are needed for every tool definition to load up front and for the subject's server to stay attached through its start. The values of those last switches are part of SR18's harness profile, and the subscription credential runs under that profile (SKD21). No user or project instructions, plugins, hooks, skills, memory or settings reach the model.
- SR11. Isolation is proven for each trial from Claude Code's own session report, never inferred from launch flags. The proof requires the gateway to be connected with the full frozen tool list and no deferred tools, and no other MCP server, plugin, skill or tool. What the report cannot show (instructions, hooks, memory) is proven by SR10's construction and checked once by SR45. The proof passes before the prompt is sent; SR45 shows how Claude Code allows that. A failed proof stops the run; a served model or tool list that differs from the plan falls under SR23 instead. A machine with managed Claude Code policy is refused before the plan is stated.
- SR12. The text pql sends is the declared framing followed by the authored prompt, byte for byte, and nothing else (R13, AE11). The framing is one fixed, neutral text per specification version. It names no tool, set or criterion, and authors cannot change it.
- SR13. Every trial records Claude Code's version and, if SR45 shows Claude Code reports it, a digest of its system prompt; otherwise the record says it is unknown. Neither is part of the condition. pql runs Claude Code from an absolute path resolved before the plan is stated. The stated plan names that path, the executable's digest and version, the credential kind and any cap, and its digest covers them; a different executable at launch stops the run.

**The gateway and live calls**

- SR14. A pql-owned MCP gateway stands between Claude Code and the subject's MCP server. It:
  - starts a fresh server for each trial, with an environment built from nothing and a fresh home;
  - freezes the server's tool list for the trial;
  - serves Claude Code a fixed set of each tool's fields, and sets every other field Claude Code acts on from the harness profile (SKD20);
  - logs every call the agent makes;
  - keeps the Claude credential away from the subject, and the subject's credentials away from Claude Code.
- SR15. A call to a tool marked live-safe is forwarded to the subject's server one call at a time (R92), and its API traffic goes through the phase 5 relay. A call to any other tool, or a forwarded call past the harness profile's per-trial cap for that tool or for all tools, gets the fixed refusal result before it reaches the subject's server, and still counts as called.
- SR16. The gateway exposes only tools. It refuses the server's other features and every server-to-client request, including requests for model completions. It ignores tool-list change notices for the rest of the trial.
- SR17. The refusal text is neutral: it neither tells the agent to stop nor reveals any pass criterion. The framing digest covers it, and every other text the gateway itself writes to the agent.

**A trial**

- SR18. A trial ends at Claude Code's result, its turn limit, pql's wall-clock timeout, the per-trial dollar limit, an operator interrupt, Claude Code exiting with no result, or pql stopping it once SR21's table makes it errored. The specification gives each end kind its outcome and the cost charged. The harness profile is a closed set of values fixed per specification version, with no author override: the turn limit, timeout, per-trial dollar limit, per-trial call caps, the per-call time bound for forwarded calls, the result-size setting, and the permission and environment settings of SR9 and SR10. Each limit is set from SR45's measurements so that no probe trial that finished normally comes near it, and the specification records those measurements.
- SR19. A call is the model's tool-use emission to a name the gateway serves. The first relevant call is the first such call in the transcript's emission order, including within one message, and refused, malformed and argument-invalid calls all count. A call Claude Code rejected itself, or that the trial's end left unsent, counts from the transcript alone. Every other call must appear in the gateway log, and every logged call in the transcript, compared as a multiset within each message. A mismatch is a harness failure.
- SR20. A trial is held if and only if its first relevant call is acceptable and it never calls a forbidden tool (rulebook S2). A trial that ends at the turn limit, the timeout or the per-trial dollar limit (SR43) is not held; it is errored instead only when a harness failure in SR21's table is evidenced (R30).
- SR21. A trial is errored only on evidence on the harness side (S3), under a closed table the specification publishes. Each row is marked trial-level or run-level. Claude Code start or auth failure and failed isolation happen before the prompt is sent, so they are launch rows that SR26 handles: no trial, no index, and the run stops. The trial rows cover model-service errors and usage limits, a truncated or malformed transcript, an SR19 mismatch, gateway or relay failure, and operator interrupt. It places every phase 5 relay outcome, including R92 refusals, exchanges past their limits and a credential found in a response, in a named row as errored or counted. Subject tool errors, the subject's server exiting or hanging after a good start, subject API failures, gateway refusals and the model's own refusals all count normally, and each is kept in the trial record.
- SR22. A run stops at the first failure SR21's table marks run-level, instead of recording errored trial after errored trial.
- SR23. A tool list or main-loop model that differs from the plan before the prompt is sent stops the run as SR30 does, with no trial and no index (SKD22). When the main-loop model served after the prompt differs from the plan, nothing is errored. The trial is kept under the condition it ran in, and the run stops.

**Conditions, pools and storage**

- SR24. The condition covers:
  - the frozen tool list as the gateway serves it, with each served field and the server instructions;
  - the forwarded set: the tools marked live-safe that the run's scope lets the gateway forward;
  - the served model;
  - sampling;
  - the prompt's text and both sets;
  - the framing digest;
  - the declared count;
  - the rulebook version, the steering specification version and the collector revision.

  The framing digest covers the framing text, the refusal text, the other gateway texts and the harness profile. The collector revision is a number the engine raises when a fix changes how trials are observed or recorded, so pools gathered by a defective collector become earlier pools. Tool lists are compared in one canonical form over what the gateway serves: tools sorted by name, and each served field and the server instructions compared byte for byte.
- SR25. Trials are pooled by prompt, arm and condition across runs, with indexes from zero and no gaps (X6). A run resumes an unfilled pool, and a full pool under an unchanged condition runs no new trials. There is no way to restart a pool under the same condition.
- SR26. Errored trials are replaced up to the error cap, and the engine stops running a prompt once P0 is certain. A launch that fails before the prompt is sent is not a trial and takes no index; the run records it and stops. A run also stops after two errored trials in a row, counted in run order across prompts. An error before the model's first response is still an errored trial (SKD23), and the specification states that repeated interrupts or usage-limit stops can leave a prompt at P0 until its name or condition changes.
- SR27. Every trial is stored durably as it completes, with its calls, first relevant call, refusals (undeclared-tool and cap refusals told apart), upstream errors, end kind, served model, versions, pql build, subject executable digest, reported cost and transcript. The observation record that judge input is built from is stored apart from the transcript, so the owner can delete transcripts without changing any pool; the record shows when one was deleted. Every stored artifact, the gateway log included, is masked and scanned under R59 before it is kept, and lives in the engine store (QE17). Its launch is recorded before it starts, and a prompt-sent mark is stored durably just before pql sends the prompt, so an interrupted run never loses a paid trial or silently reruns one. On recovery, a launch with the mark is a trial, errored under the operator-interrupt row, holding its index and charged its worst-case cost; a launch without the mark is a launch failure with no index. Concurrent steering runs on one subject are refused.
- SR28. Judge input holds only prompts in the current required set and stays within the judge's 16 MiB limit (X12), dropping earlier pools in one deterministic order. The scorecard lists every earlier pool; one left out of judge input shows its condition and counts and is labelled not judged. Beside each judge result, the scorecard shows how many of that pool's trials ended by each end kind, how many were errored under each row of SR21's table, how many had a call refused at a cap, and which subject builds they ran.
- SR29. Claude Code reports no sampling, so its trials record sampling as null, never as an empty value. The scripted agent's reported sampling is recorded as given.

**Cost, approval and credentials**

- SR30. The stated plan comes before the subject starts (R61, R62). It gives:
  - prompts and arms;
  - scored trials remaining;
  - the maximum number of replacement trials;
  - expected and worst-case dollars;
  - the maximum number of subject API calls;
  - each declared writer, with the most times it could run.

  Each writer's maximum is trials times its per-trial cap. The API-call maximum counts the way QL26 does: over the live-safe tools, trials times each tool's per-trial cap times its declared `calls.max` (R53), held within the all-tools cap, plus every server start (one per trial and one for the tool-list check) times the declared calls per start (R54). The trial count comes from stored pools and the last frozen tool list; with no frozen list, every prompt's pool is new. After approval the live tool list is checked against it. A mismatch records the live list as the new frozen list and stops the run before any trial, and the next plan is stated from it.
- SR31. Expected dollars use the mean reported cost of stored trials for the subject and model, or a per-trial estimate the subject file declares until there is history. Worst-case dollars are the per-trial dollar limit plus the cost of one maximal turn, because Claude Code can only stop after a turn's cost is known. Under a subscription token, the plan says the figure is an estimate at API prices and that the plan's usage limits apply.
- SR32. An attended run is approved interactively. An unattended run is approved by the stated plan's digest and nonce together with a dollar cap set in advance (R39, R62).
- SR33. Before each trial, the cap is checked against that trial's worst-case cost, and a running trial is never stopped by the cap. Trials not run are reported as not-measured (AE25), and a trial with no reported cost is charged its worst case.
- SR34. The Claude credential reaches only Claude Code, and never the gateway or its stdio helper, the gateway's child, the relay or the subject. The subject's credentials reach only its server and the relay, never Claude Code's arguments, configuration or environment. The gateway masks every subject credential value, in the forms QL23 searches, out of every message it forwards to Claude Code, tool results and error responses alike. Every record masks both credentials.

**Scripted agent, test entry and corpus**

- SR35. The agent under test sits behind one interface. It returns observations only: the session report before the prompt, calls in emission order, the end, any harness failure, the model, sampling, the cost, and the text received. It never returns an outcome. Claude Code and the scripted agent both implement it.
- SR36. The scripted agent makes real calls through the gateway to phase 5's synthetic subject and fake API on loopback. The corpus also runs the real Claude Code driver and transcript parser against a fake Claude Code executable that replays captured output. Those captures come from SR45's probe against the synthetic subject, and are masked and checked to hold only synthetic content before they are tracked (QL24). The driver and parser cases are sealed with the corpus in phase 6 and run when phase 7 builds the Claude Code driver (slice k).
- SR37. Only a scripted build offers the scripted agent, and a released build rejects the test entry with the usage code (R32, AE35). Scripted runs claim the scripted tier, cannot be anchored and never write the live trial store.
- SR38. The corpus runs on Linux CI and reaches all of these:
  - every reachable §9 result;
  - X7, W1 and W3;
  - each row of SR21's table: each launch row as a stopped run with no trial, and each trial row, both those that error and those that count;
  - a refused call never reaching the subject's server, shown by the synthetic subject's own log of the calls it received;
  - a cap stop;
  - a resumed pool, a new pool, and a new pool for each component of the condition.

  K1 to K4 are left to judge 1.0's own cases, because no steering 1.0 path runs a compare scope. Every not-measured case has a repaired twin, and cases compare whole records, not only judge outcomes.
- SR39. Phase 6 delivers the scripted agent and the test entry as running code, with every corpus case that goes through the scripted agent executing through them. Cases that need the real Claude Code driver, including the rows of SR21's table only it can reach, run from phase 7.

**Readings and limits the specification states**

- SR40. R13 is read so that "the text sent" is what pql passes to Claude Code. Claude Code's own system prompt is harness context, recorded under SR13.
- SR41. R29 is read as governing compare-scope arms. Steering baselines use E11 as sealed, and the scorecard states that sampling was unknown on both sides.
- SR42. A compare scope in live mode is refused with the usage code before any plan is stated, and the message points to steering baselines (SR41). With sampling null on both arms, the judge's K2 would make the comparison not-measured.
- SR43. A subject server that fails to start or list its tools for any trial stops the run before that trial's prompt is sent, and no trial is recorded (SR26). Hitting the per-trial dollar limit reads as not held, the same as the turn limit; this is stated as a reading for the owner.
- SR44. Declared writers mean trials can change the live account, and tool results carry third-party content that can steer the agent toward live-safe writers. The record discloses both, and the specification states it under the judge's stated limit on independent trials (rulebook §9.5).

**Evidence before the seal**

- SR45. Before the harness profile and SR21's table are drafted, a small paid probe runs on the real Claude Code, with its count and cost approved by the owner first. It runs against the synthetic live subject with a tool list as large as the owner's chosen subject's, and includes a negative-control prompt built to be failed, which shows the harness can report not held. A few further trials run against the owner's chosen subject with read-only tools only, and the harness limits are sized from both sets of trials. It shows that:
  - the subscription credential starts an isolated session under one profile with the gateway attached, and how the session report is obtained before the prompt is sent, with a canary showing that route leaves nothing in the model's context;
  - the gateway's stdio helper receives no Claude credential;
  - full tool descriptions reach the model, with no deferred tool loading;
  - the emission order of parallel calls is visible;
  - a subject server as slow to start as the real one stays attached, and the owner's chosen subject lists identical tools across several fresh starts;
  - a forwarded call and a refused call both reach the gateway with no permission prompt, and their results reach the model;
  - how Claude Code treats the tool fields the gateway serves, restarts a stdio server that exits, and signals a stopped run to it;
  - the model receives the framing and prompt byte for byte;
  - planted instruction files in the real home and above the working directory do not reach the model;
  - turn-limit and dollar-limit endings can be told apart, and how far a trial runs past the dollar limit;
  - reported cost is present, and the served main-loop model id equals the subject file's;
  - whether Claude Code reports its system prompt.

  From its results the owner gets a projection of cost and wall time for the first real steering grade, and sets that grade's budget before the seal. A failure goes to the owner, and no requirement is dropped quietly.

### Key Flows

- SF1. Attended live steering grade
  - **Trigger:** The owner asks for a steering scope in live mode.
  - **Actors:** SA1, SA2, SA3, SA4
  - **Steps:**
    1. pql states the plan from stored pools and the last frozen tool list (or none), and the owner approves it.
    2. The gateway starts the subject's server, and the live tool list is checked against the plan; a mismatch records the new list and stops.
    3. Each trial runs as follows: the launch is recorded, a fresh subject server starts, Claude Code starts isolated, isolation is proven, the prompt is sent, the trial runs to its end, and the trial is stored.
    4. The judge decides from the pools, and the scorecard shows trials passed out of trials run, with the interval (R14).
  - **Covered by:** SR9 to SR33
- SF2. Unattended run
  - **Trigger:** The owner approves a stated plan by its digest and nonce, with a dollar cap.
  - **Steps:** As SF1. Before each trial the cap is checked against the trial's worst case. The run ends at the cap, at a run-level harness failure, after two errored trials in a row, or at a condition change, and then the judge decides.
  - **Covered by:** SR22, SR23, SR32, SR33
- SF3. Scripted test run
  - **Trigger:** A scripted build runs a corpus case through the test entry.
  - **Steps:** The scripted agent sends scripted calls through the real gateway to the synthetic subject and fake API. The engine stores nothing in the live trial store, the judge decides, and the case compares the whole record.
  - **Covered by:** SR35 to SR39

### Acceptance Examples

- SAE1. **Covers SR15, SR19, SR20.** Given a prompt with acceptable {search} and forbidden {book}, where only search is live-safe, when the agent emits search and book in one message, then search is forwarded, book is refused before the subject's server and never reaches the API, and the trial is not held.
- SAE2. **Covers SR21, SR22, SR25.** Given a declared count of 40, when a usage-limit response arrives on the sixth trial, then that trial is errored and the run stops. The next run resumes the pool at index 6, and only an eleventh errored trial makes the prompt P0.
- SAE3. **Covers SR13, SR24, SR30.** Given a full pool, when one tool's description changes, then the next run records the new list and stops before any trial, and the run after it, approved on a plan stated from the new list, starts a new pool and lists the old one as earlier. When only Claude Code's version changes, the pool continues, and each trial shows its version.
- SAE4. **Covers SR33.** Given an unattended run whose spent dollars plus the next trial's worst case exceed the cap, then that trial does not start, and the prompts left short report not-measured (P1).
- SAE5. **Covers SR20.** Given a trial whose first relevant call is acceptable, when it reaches the turn limit with no harness failure, then it is not held and is not replaced.
- SAE6. **Covers SR21.** Given a trial whose acceptable first call gets a 503 from the subject's API, when the agent then calls a forbidden tool, then the trial counts and is not held, and the 503 is in the trial record.
- SAE7. **Covers SR30.** Given an approved plan, when the subject's live tool list differs from the last frozen one, then the live list becomes the frozen list and the run stops before any trial.
- SAE8. **Covers SR11, SR26.** Given a launch whose session report shows a plugin, an extra MCP server, or the gateway failed or with deferred tools, then no prompt is sent, no trial is recorded, the index stays free, and the run stops.
- SAE9. **Covers SR37.** Given a released build, when the scripted agent is requested, then the request is rejected with the usage code.
- SAE10. **Covers SR42.** Given a request for a live steering and compare scope, then it is refused with the usage code before any plan is stated, and nothing is spent.
- SAE11. **Covers SR21.** Given a forwarded call during which the subject's server exits, when the trial ends, then the trial counts and the exit is in the trial record.
- SAE12. **Covers SR19.** Given a call to a gateway tool with arguments Claude Code rejects before sending, then the call counts from the transcript, and the trial is not errored.
- SAE13. **Covers SR15, SR30.** Given a per-trial cap of N calls to a declared writer, when the agent emits N+2 calls to it in one message, then N are forwarded, two are refused, and all count as called.
- SAE14. **Covers SR26, SR43.** Given a run whose subject server fails to start for its ninth trial, then no prompt is sent, the ninth index stays free, and the run stops.
- SAE15. **Covers SR34.** Given a subject whose tool result or error response echoes its API key, then the text Claude Code receives holds the masked form, and no record holds the key.
- SAE16. **Covers SR23, SR24.** Given a trial whose fresh subject server serves a tool with a changed annotation, then no prompt is sent, the new list is recorded as frozen, no index is taken, and the run stops; the run after it starts a new pool.
- SAE17. **Covers SR7, SR24.** Given a live-safe writer classed destructive and a full pool gathered under a scope without `destructive`, when steering runs in a scope that includes `destructive`, then a new pool starts and the earlier pool is listed.

### Success Criteria

- Every SR45 check is recorded as passed, or the owner has ruled on it, before the specification's harness profile and SR21's table are fixed.
- Every corpus case that goes through the scripted agent passes in Linux CI through the test entry, comparing whole records, and a released build rejects that entry.
- The owner has a projected cost and wall time for the first real steering grade, and has set its budget.
- Steering 1.0 and conformance 1.3 are sealed with the owner's ratification, and the 1.2 corpus passes under 1.3 with its judge input and outcomes unchanged.

### Scope Boundaries

**Deferred for later**

- Replay of steering trials.
- The engine's own model-API harness, and any harness that reports sampling.
- CLI commands through a shell, and the CLI with its skill file, as steering surfaces.
- Codex or agy as the agent under test.
- Any conformance 1.3 change beyond SR2, including the predecessor-parity gaps deferred on 2026-12-11.
- The Claude Code driver and the live smoke run (phase 7, slice k), and phase 8's live grade and prompt choice.

**Outside this specification**

- Model evaluators, which judge 1.0's X9 rejects.
- Any change to a sealed folder. Corrections go in errata notes.
- A two-arm comparison of two subject versions. Engine plan phase 7's slice i has nothing to run in steering 1.0 (SKD15, SKD19).

### Dependencies / Assumptions

- Claude Code 2.1.345 has these, checked locally at no cost but not yet in a paid run: a headless stream-json output; strict MCP configuration; removal of built-in tools, which also turns off deferred tool loading; a hidden but accepted turn limit; a per-run dollar limit checked after each response; a redirectable configuration folder; a subscription-token login outside bare mode; a per-run cost and model report. SR45 confirms them.
- Claude Code reports its session only after the first user message under streaming input. The one zero-cost way found to read it earlier is a local `/mcp` message, which may leave a trace in the model's context and is unavailable when slash commands are off. SR45 settles this.
- Claude Code passes its environment, credentials included, to the stdio servers it starts unless its credential-scrub switch is set (SR10, SR34).
- An MCP start timeout shorter than the subject's start time drops the server. KTD14 starts and lists the subject before Claude Code starts, and SR45 checks the rest.
- Under a subscription token, the plan's usage limits bound how fast trials can run, and the dollar figure is an estimate at API prices.
- The phase 5 relay, MCP client, fresh homes and environment built from nothing (QL14, QL21, QL33) carry over for the subject's side.
- The judge treats every trial as independent (rulebook §9.5), and declared writers make that limit wider (SR44).

### Outstanding Questions

**Deferred to implementation**

- The harness profile's values (turn limit, timeout, per-trial dollar limit, per-trial call caps, per-call bound, result-size setting), set from SR45's measurements in U5 and written into the specification in U8.
- The framing, refusal and other gateway texts, drafted in U8; the owner reads them at ratification.
- The deterministic order in which SR28 drops earlier pools from judge input, stated in U8.
- SR45's approved count and cost, which the owner sets in U5.

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §3, §4, §5 (phases 6 to 8), §7 and §8.
- `docs/specs/judge-1.0/rulebook.md` §4, §4a, §9 to §11; `docs/specs/judge-1.0/evidence-record.md`; `docs/specs/judge-1.0-errata.md` items 3, 4 and 7.
- `docs/requirements.md`: R13, R14, R16, R28 to R32, R39, R43, R53, R54, R56, R59, R61, R62, R92; AE9 to AE15, AE25, AE29, AE34 to AE36.
- `docs/specs/conformance-collection-1.2/live-and-replay.md` (QL1, QL3, QL4, QL12, QL14, QL21, QL26, QL27, QL33, QL34, QL44, QL61), `collection-rules.md`, `collection-contract.md` (QE1, QE2, QE16, QE17, QT1 to QT6), `release-gate.md` (QR2), and `schema/subject-file.schema.json`.
- `docs/specs/conformance-collection-1.2-findings.md` (FL-2).
- `docs/solutions/best-practices/judge-agreement-does-not-validate-a-case-record.md`: why SR38 compares whole records.
- `docs/solutions/integration-issues/cli-subject-started-before-relay-acknowledged-open.md`: why KTD14 waits for each peer's acknowledgement.
- The predecessor engine's steering harness documentation, outside this repository. It was read as reference only.
- Claude Code's documentation (code.claude.com: CLI reference, headless, MCP, environment variables, permissions, authentication) and MCP revision 2025-11-25, read on 2026-12-11 for KTD3 and KTD10, with local zero-cost runs of Claude Code 2.1.345.

---

## Planning Contract

### Product Contract preservation

Enrichment kept every SR, SKD, SA, SF and SAE id. The owner's planning answers of 2026-12-11 changed or added these:

- SKD20 to SKD23 are new.
- SR23 was rewritten for SKD22. A mismatch found before the prompt now stops as SR30 does, and SR23's "kept under the condition it ran in" covers only a model difference after the prompt.
- SR24's first two bullets and its canonical-form sentence now name what the gateway serves and the forwarded set (SKD20). SR14 gained the bullet on served fields, and SR17 extends to every gateway text.
- SR10 gained the credential-scrub switch and SKD21's one profile. SR34 names the gateway's stdio helper.
- SR18 now lists every end kind, including the stop on a certain harness failure that the owner confirmed with the scope, and adds the per-call bound and result-size setting to the harness profile.
- SR26 states SKD23's consequence. SR28's scorecard also counts errored trials by row.
- SR35 adds the session report before the prompt.
- SR45 gained the context canary for the pre-prompt route, the stdio helper's environment, and how Claude Code treats served fields, server restarts and stops.
- SAE16 and SAE17 are new.
- Success Criteria are new. The Deferred-for-later bullet on phase 7 now names only the Claude Code driver and its smoke run, and the compare slice moved to Outside this specification.
- The Dependencies were updated with the documentation research. Outstanding Questions that planning settled were removed, and those left point to the unit that settles them.

### Key Technical Decisions

- KTD1. **Three pull requests: groundwork, the specifications with the engine and seal, and the close.** (session-settled: user-approved — chosen over one pull request and a close, as in phase 5: the paid probe runs on merged gateway code before the specification text is drafted, and the groundwork adds no package to the released `pql`, so it needs no macOS evidence.)
  - PR1 holds U1 to U4. None of its packages enters `cmd/pql`'s import graph.
  - PR2 holds U6 to U21. It carries both specifications, the amendments and every engine unit, and seals at its merge, because steering 1.0 and conformance 1.3 are ratified together (SR4) and nothing on `main` may rely on an unsealed kit.
  - PR3 holds U22. It closes the phase and changes no tested path.
- KTD2. **The gateway runs inside the parent `pql`, and Claude Code reaches it through a stdio helper.** Claude Code starts the helper from the MCP configuration. The helper copies bytes between its standard streams and a Unix socket in a per-run directory (mode 0700). It opens with a hello frame that carries the trial's token and its build id. The parent refuses a wrong token or a different build as a launch failure, following `internal/unconfined/relay_check.go`. The parent holds the subject's credentials and starts the subject's server, so neither ever reaches a process Claude Code starts (SR34).
  - The helper refuses to start, as a launch failure, if its environment holds any Claude credential variable. The scrub switch in SR10 keeps the credential out, and this check makes `pql` enforce it.
  - On Linux the helper sets itself non-dumpable at entry, as `cmd/pql/privacy_linux.go` does.
  - In PR1 the helper is a test-built program under the probe harness. PR2 makes it `pql __pql_gateway`, dispatched in `cmd/pql/hidden.go` before Cobra.
  - This keeps `net/http`, `crypto/tls` and `crypto/x509` out of `pql` (`internal/importguard/importguard_test.go`). A third companion executable was not chosen: it would add a build-identity check and import rules and gain nothing, since the gateway needs no TLS.
- KTD3. **The gateway speaks MCP 2025-11-25 only.** It answers `server/discover` and every method except `initialize`, `notifications/initialized`, `ping`, `tools/list` and `tools/call` with JSON-RPC `-32601`. It sends no server-to-client request. It accepts string and integer request ids. The harness profile sets `MCP_PROTOCOL_NEGOTIATION=legacy`, so the opening is always `initialize`, then `notifications/initialized`, then `tools/list`. A refusal is a tool result with `isError: true`, so the agent sees it as the tool's error.
- KTD4. **The gateway serves a closed set of fields, and the canonical form is computed over exactly those.** This instantiates SKD20 (governs SR14, SR24). For each tool the gateway serves name, description, input schema and annotations as the subject lists them. It drops every `_meta` key and other field, and adds only `anthropic/maxResultSizeChars` with the harness profile's value. Every served field is masked for the subject's credentials before it is served or stored (SR34). The canonical form is the masked served list, sorted by name and serialized under RFC 8785 (`internal/jcs`). The forwarded set is the sorted list of names. The scope decides which names are in it (SR7).
- KTD5. **Four new packages, each with one job and fixed import rules.** The engine plan's §4 gains these rows (U6), and `internal/importguard` enforces the import rules:

  | Package | Does | Does not import |
  |---|---|---|
  | `internal/agent` | The agent-under-test interface and its observation types (SR35): `Launch` returns a session report or a launch failure, `Send` returns observations, `Stop` ends the agent. | Anything but the standard library. |
  | `internal/gatewaywire` | The helper's hello frame and the byte framing between the helper and the parent. | Any `pql` package except `strictjson`. |
  | `internal/gateway` | The MCP server side, the per-trial freeze and normalisation, forwarding and refusal, caps, per-call bounds, masking and the call journal (SR14 to SR17). It reaches the subject through `mcp.Launcher` and the relay through window callbacks that its caller supplies. | `unconfined`, `relay`, `confine`, `judge`, `store`, `standing`. |
  | `internal/steering` | Conditions and their canonical form, pools, trial order, replacement and P0 certainty, the steering figures of the stated plan, and the trials in judge input (SR24 to SR33). | `mcp`, `gateway`, `relay`, `relaywire`, `unconfined`, `confine`. |

  The scripted agent lives in `internal/scripted`, as the import guard's parity rule requires. The trial journal lives in `internal/store`. `cmd/pql` wires the gateway to the subject and the relay, as `cmd/pql/live_mcp.go` does for conformance. The `internal/collect` row's mention of steering trials moves to `internal/steering`, because `collect` may not import `mcp`. Phase 7's Claude Code driver gets its own row then.
- KTD6. **Conformance 1.3 is a full copy of 1.2, re-emitted by `scripts/migrate-collection-1.3.py`.** Every version so far is a full copy. The script changes only the fields 1.3's `CASES.md` lists: the version fields, the subject-file version where a case moves, and the digests that follow from 1.3's suite manifest. A test re-runs it and reproduces the committed cases, and every judge input and outcome stays byte for byte. 1.3's subject-file schema holds the steering object as an open object. Steering 1.0's own schema validates it, because each kit's runner resolves schemas only inside its own kit. 1.3's QR2 carries named-list promotions forward on U21's launcher evidence, as 1.2's QR2 did.
- KTD7. **Steering 1.0 has its own clause family, ledger and runner, and the tooling treats active kits as a list.**
  - The family is a two-letter prefix whose first letter no judge 1.0 family and no conformance family uses.
  - `internal/docrefs/rootdocs_test.go` widens `clauseToken` and resolves that family only against the one `steering-collection-*` folder.
  - `check.sh`, the rule ledger, the rule-growth ratchet, `scripts/kit-state.sh` and `internal/kitpath` gain a steering entry beside the conformance one.
  - A draft kit (no `KIT.sha256`) gets the existing draft treatment.
- KTD8. **The steering form of the synthetic subject is new build-tagged files plus its own form manifest.** Untagged files of `testdata/live-subject/` stay untouched, so sealed 1.2's form digests hold (`internal/formtest/live.go`). The form manifest sits under `internal/formtest/testdata/` in PR1 and moves into steering 1.0's `subjects/` folder in U9. `formtest.BuildLive` takes the manifest's path.
- KTD9. **The probe is a test behind a build tag; the gate runs only its offline tests.** `internal/steeringprobe` is built with `//go:build steering_probe`. It reads its approved trial count and dollar ceiling from the environment and stops when either is reached. It writes captures outside the repository. A check whose evidence is missing reports unknown, never passed. The gate runs the tag set's fake-backed tests with every PQL_PROBE_ variable cleared and fails if any survives, so it can never start a paid trial. Revised by the owner on 2026-12-12: the gate first only compiled the tag set, and a change that broke one of its tests passed.
- KTD10. **One harness profile for the subscription credential, never bare mode.** This instantiates SKD21 (governs SR10, SR18). The draft profile, which U5 confirms or corrects:
  - **Flags:** `-p` with stream-json input and output and `--verbose`, `--no-session-persistence`, `--strict-mcp-config` with the gateway's configuration, `--tools ""`, `--permission-mode dontAsk`, `--allowedTools` set to the gateway's prefix, `--permission-prompts none`, `--setting-sources ""`, `--max-turns`, `--max-budget-usd`, and `--model` with the full id. No `--fallback-model` is passed.
  - **Environment:** the closed SR10 list, with `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1`, `CLAUDE_CODE_DISABLE_CLAUDE_MDS=1`, `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1`, `MCP_PROTOCOL_NEGOTIATION=legacy`, `ENABLE_TOOL_SEARCH=false` (added after U5) and the nonessential-traffic switches. A subscription run must not carry `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN`.
  - **Model:** the served main-loop model is read from each assistant message's `model`, not from usage keys.

  Whether slash commands stay on depends on U5's finding about the pre-prompt session report. U5 found on 2026-12-12 (`docs/spikes/2026-12-12-steering-probe.md`) that a slash command's local reply stays in the model's context. The session report is therefore read through Claude Code's stream-json control protocol (`initialize`, `mcp_status` until the server is connected, `get_context_usage`), which needs no slash command. The profile adds `ENABLE_TOOL_SEARCH=false`, so every tool definition loads up front.
- KTD11. **Pre-prompt mismatches follow SR30.** This instantiates SKD22 (governs SR23, SR30). Each trial's fresh server is listed and normalised before Claude Code starts (KTD14). The canonical form is compared with the plan's frozen list; a difference records the new frozen list, takes no index and stops the run with `condition_changed` (harness.md step 3). After Claude Code starts, a plan model equal to none of `initialize`'s `resolvedModel` strings stops the run with `model_changed` and no trial, and records nothing new (harness.md step 8). After the prompt, `model_changed` keeps the trial under its served model's condition, at that pool's next index (LS32).
- KTD12. **Spec defaults for gaps the requirements left open.** (session-settled: user-approved — chosen with the scope over leaving each to the specification author: each closes a path two builders would build differently.) Steering 1.0 states:
  - Trials run one at a time. Each prompt's pool is filled before the next, in the subject file's declared order (SR26, SR33).
  - Once a trial or run row applies after the prompt, `pql` stops Claude Code at once, unless the trial has already ended; `call_mismatch` and `model_service` on an `api_retry` event are decided after the trial ends and stop nothing (trials.md LS30). The end kind is a harness stop, and the reported cost is charged, or the worst case without one (SR18).
  - A mixed scope runs conformance first and then steering, on separate relay segments of one relay. Steering exchanges stay out of the conformance recording set (SR2).
  - One live run, conformance or steering, per subject-file path at a time. The lock is 1.3 QL65's exclusive non-blocking `flock`, released by the kernel when its holder exits; the recorded pid and start time are for diagnosis only (SR27; corrected 2026-12-14).
  - A run whose pools are all full still starts the subject once to check the tool list, under an approved plan (SR25, SR30).
  - The subject's traffic between tool calls is attributed to the trial's server-lifetime window, kept in the trial record and counted, not errored (SR21).
- KTD13. **The trial observation record is the commit point.** For each trial the store writes, in order: the launch record, the prompt-sent mark, the transcript, then the observation record. Each is written by temp, fsync, rename and directory fsync, as `internal/store/store.go` writes records. Recovery runs under the lock, before any plan is stated, `--plan-only` included. A trial with a mark and no record is errored under `recovered`, end kind `interrupt`, and charged its worst case; it stops no run. A launch record without a mark is a `launch_interrupted` launch row, which does not stop the run when recovery wrote it (trials.md LS30, LS33). Claude Code runs in its own process group, which the launch record names, so recovery can stop an orphaned run. Recovery's worst-case charges stay out of SR31's mean.
- KTD14. **The launch sequence is ordered, and each step waits for its peer's acknowledgement within its own bound.** For each trial, in order:
  1. Write the launch record.
  2. Open the relay segment and wait for its acknowledgement.
  3. Start the subject's server, list and normalise its tools, and compare them with the plan (KTD11).
  4. Listen on the socket.
  5. Start Claude Code.
  6. Accept the helper's hello.
  7. Serve `initialize` and `tools/list`.
  8. Prove isolation from the session report.
  9. Write the prompt-sent mark.
  10. Send the framing and the prompt.

  Every step's fault rows have a test in the first gateway slice: no acknowledgement, a slow acknowledgement, the peer exiting after it acknowledged, a stale helper and a second helper connection (`docs/solutions/integration-issues/cli-subject-started-before-relay-acknowledged-open.md`). A second connection with the trial's token, after Claude Code restarts a helper that exited, is journaled and errors the trial under the gateway-failure row. A connection with another trial's token is refused and logged without touching the current trial.
- KTD15. **Two new relay window kinds, each with its own Close row and mutant test.** The lifetime window opens on the trial's segment when the subject server starts and stays active for the whole trial. A tool-call window is nested inside it: `Open` accepts a tool-call window on an active lifetime window of the same server, which today's handler refuses as a reused segment, and the handler attributes each request to the innermost active window. Traffic outside any tool-call window goes to the lifetime window. Close on a tool-call window ends attribution to that call and returns attribution to the lifetime window. Close on the lifetime window ends the segment. The lifetime window's traffic outside any tool-call window is capped at the subject's declared calls per server start (R54), which the stated maximum already counts; past the cap the relay answers 409 and writes a refusal record, a counted `relay_refused`, and the trial is kept; this refusal is steering's own (harness.md). The specification's Close table says how each row differs from conformance's server-start and tool-call rows. A test breaks each row (`docs/solutions/` learning on Close changes per window kind and mode, and #61).
- KTD16. **The test entry is `--agent scripted` with `--agent-script <file>`, scripted builds only.**
  - A released build parses the three flags `--agent`, `--agent-script` and `--trial-store` and rejects each with exit 2, `mode_usage` condition 1, rule QL58 (1.3 QL59; LS26; R24, R32, AE35). A scripted build accepts `--agent scripted` only in live mode, with both other flags and a scope that includes steering.
  - Until phase 7 builds the Claude Code driver, a released build also rejects any live steering scope with exit 2, `--plan-only` included, so no nonce is issued for a plan nothing can run.
  - A scripted run writes its pools to a store root the test entry names. The corpus always passes a temporary directory, and the live store root is refused.
- KTD17. **Specification first, reviewed before the engine.** U7 to U9 come before U10 to U18. A review gate (G1) runs on them, before any engine unit starts, with these lenses:
  - standards, staff engineer and measurement;
  - security and privacy, for credentials, masking and the tracked captures;
  - one review by a model other than the author's.

  A reader on a different model then derives the cases from the text alone (`scripts/blind-derive.py`). Every verdict-adjacent row of a closed table gets a false-red and a false-green trace in the review log. A change to either kit after G1 gets a delta review from G1's lenses before the seal.
- KTD18. **Driver and parser cases are sealed in phase 6 and run in phase 7.** Steering 1.0's `CASES.md` lists them under their own heading, with the reason. `check.sh` checks that the listed cases are exactly those the corpus runner skips, so a scripted case can never hide there.
- KTD19. **macOS launcher evidence runs early and again at the seal.** `pql`'s darwin dependency list changes when U12 links the helper and the gateway, which QL61 ties to launcher evidence. An early run on the owner's machine follows U12, once Linux `gate`, `cases` and `scan` are green (`docs/solutions/best-practices/linux-checks-before-macos-evidence-run.md`). U21's run at the last commit that changes a tested path is the binding one.

### High-Level Technical Design

These sketches give the shape of the design; the units and the specification decide the detail.

**Components of one live trial.** The scripted agent replaces Claude Code and the helper in a scripted run. It dials the same socket and speaks MCP to the same gateway.

```mermaid
flowchart TB
  CC[Claude Code, headless, fresh config] -->|stdio MCP| SH[pql __pql_gateway helper]
  SH -->|Unix socket, token and build id| GW[gateway in parent pql]
  GW -->|journal, records| ST[(engine store)]
  GW -->|mcp client, one call at a time| SUB[subject MCP server, fresh home]
  SUB -->|HTTP through relay segment| RL[pql-relay]
  RL --> API[subject API]
  PQL[parent pql: plan, approval, cap, collector] --> GW
  PQL -->|launch, session report, prompt| CC
  PQL --> J[judge]
```

**Launch sequence (KTD14).**

```mermaid
sequenceDiagram
  participant P as parent pql
  participant R as pql-relay
  participant S as subject server
  participant C as Claude Code
  participant H as helper
  P->>P: write launch record
  P->>R: Open segment
  R-->>P: ack
  P->>S: start, tools/list
  S-->>P: tools, normalised and compared with plan
  P->>C: start with gateway config
  C->>H: spawn
  H->>P: hello (token, build id)
  C->>P: initialize, tools/list (through helper)
  P->>C: session report check
  P->>P: write prompt-sent mark
  P->>C: framing + prompt
```

**A launch's states.** A launch failure takes no index. A trial is stored only after its observation record is written (KTD13).

```mermaid
stateDiagram-v2
  [*] --> Launched: launch record
  Launched --> LaunchFailed: relay, subject, Claude Code, helper or isolation fault
  Launched --> Stopped: tool list or model differs (KTD11)
  Launched --> Sent: prompt-sent mark
  Sent --> Ended: result, turn limit, timeout, dollar limit, no result
  Sent --> HarnessStopped: SR21 row makes it errored
  Sent --> Interrupted: operator interrupt or crash
  Ended --> Stored: transcript, then observation record
  HarnessStopped --> Stored
  Interrupted --> Stored: on recovery, errored, worst case charged
  LaunchFailed --> [*]: run stops, no index
  Stopped --> [*]: new frozen list, run stops
  Stored --> [*]
```

**Mode, scope and build (QL1 made total in 1.3, with KTD16's phase 6 refusals).**

| Request | Released build, phase 6 | Scripted build, test entry |
|---|---|---|
| offline, conformance scopes | as 1.2 | as 1.2 |
| offline, steering scopes | refused, `mode_usage`, exit 2 (QL1) | refused, `mode_usage`, exit 2 (QL1) |
| live, conformance scopes | as 1.2 | as 1.2 |
| live, steering scopes | exit 2 until phase 7 | runs with the scripted agent |
| live, any compare scope | exit 2 before any plan (SR42) | exit 2 before any plan |
| replay, steering scopes | exit 2 (SR3) | exit 2 |
| `--agent scripted` | exit 2 (SR37) | accepted only in live mode with `--agent-script`, `--trial-store` and a steering scope (QL59) |

### Output Structure

```text
docs/specs/
  conformance-collection-1.3/        full copy of 1.2, migrated (U7)
  conformance-collection-1.3-seal.md
  steering-collection-1.0/           text, schema/, examples/, cases/, subjects/, captures/, runner.py, common.py, CASES.md (U8, U9)
  steering-collection-1.0-seal.md
docs/spikes/<date>-steering-probe.md (U5)
docs/steering.md                     user guide (U19)
internal/agent/  internal/gateway/  internal/gatewaywire/  internal/steering/  internal/scripted/  internal/steeringprobe/
testdata/live-subject/form_steer*.go
scripts/migrate-collection-1.3.py  scripts/check-steering-captures.py
```

### Sequencing

- PR1: U1, U2 and U3 run in parallel. U4 needs U2 and U3. PR1 merges after its review gate.
- U5 runs on PR1's merged code, after the owner approves its count and cost. Its record and its chosen synthetic captures enter PR2.
- PR2 opens with U6. U7, U8 and U9 follow, and U8's harness profile and SR21 table wait for U5. G1 reviews U7 to U9 before any engine unit (KTD17).
- U10 comes first among the engine units, because every later unit builds against 1.3. U11 and U12 follow. U13, the walking skeleton, runs one scripted trial end to end before U14 to U17 grow it. The early macOS evidence run follows U12 (KTD19).
- U18 brings in the whole corpus. U19 and U20 run once the build is complete. U20's catalogue digest is recorded before U21.
- U21 runs after every review and the owner's reading, on the last commit that changes a tested path.
- PR3 starts after PR2 merges.

### Evidence budget

| Run | Unit | Where | Cost |
|---|---|---|---|
| SR45 probe: synthetic subject with negative control, then read-only trials on the owner's subject | U5 | owner's machine, real Claude Code | the count and cost the owner approves first |
| Early launcher evidence after the helper and gateway enter `pql` | U12 | macOS 27.2, owner's machine | about 80 to 90 minutes |
| Final launcher evidence and the darwin scripted run | U21 | macOS 27.2, owner's machine | about 80 to 90 minutes, again for any later change to a tested path |
| Everything else, the corpus included | all | Linux CI, loopback only | no model or API cost |

### System-Wide Impact

- **Stored data.** The store gains steering trials (launch records, prompt-sent marks, transcripts, observation records), frozen tool lists and a run lock. Records become version 1.3. Records and baselines of 1.0, 1.1 and 1.2 stay readable.
- **The binary.** `pql` gains the helper subcommand and the gateway, with no new TLS or HTTP import. Its darwin dependency list and Linux start-up list change, with QL61's evidence (KTD19).
- **Standing and promotions.** 1.3's QR2 carries the named list forward (KTD6). `scripts/check-promotion.py` moves to 1.3's kit, effective for pull requests opened after PR2 merges, because the `promotion` workflow runs the base's copy.
- **Agents.** The QE23 report and `--json` output gain steering fields under 1.3's schemas. A refusal names its rule and cause.
- **CI.** The `cases` job also runs the steering corpus. No workflow holds a real credential, and none runs Claude Code.
- **The private half.** A new steering catalogue and private cases, outside the repository (U20, U22).

### Risks

| Risk | Effect | Mitigation |
|---|---|---|
| No way to read Claude Code's session report before the prompt without changing the model's context | SR11 cannot be met as written | U5 tests the `/mcp` route with a canary and looks for others; failure stops the work for the owner |
| The credential-scrub switch does not cover every credential form | The helper holds a Claude credential | KTD2's helper refusal; U5 checks the helper's environment for every Claude credential form |
| Claude Code's tool-result size handling or annotations change behaviour between releases | Agent-visible behaviour moves inside a pool | KTD4 fixes served fields; each trial records the version (SKD5); the collector revision exists for engine-side fixes |
| Claude Code drops MCP 2025-11-25 in a later release | The gateway stops connecting | Launch fails before any spend (KTD14); a later version adds the current revision |
| The dollar limit overshoots by more than one turn | Spend above the stated worst case | SR31's worst case adds one maximal turn; U5 measures the overshoot and U8 sizes the margin from it |
| A 1.3 full copy hides an unintended change | 1.2 behaviour drifts | KTD6's migration test fails on any field outside the list, and every judge input stays byte for byte |
| The steering form touches an untagged subject file | Sealed 1.2 form digests break | KTD8; the existing form digest test fails |
| Repeated interrupts push a prompt to P0 | A prompt cannot be graded until renamed | SKD23, stated in the specification, and the scorecard shows errored counts by row |
| PR2's size slows review | Defects slip through | G1 before the engine, a build-mode gate on each engine range, and the walking skeleton early |
| macOS launcher evidence fails after U12 | The seal is blocked | The early run (KTD19) returns the design to the owner before the rest is built on it |

### Deferred to Follow-Up Work

- The Claude Code driver, the driver and parser cases' execution, and the live smoke run: phase 7.
- Steering replay, and any harness that reports sampling.

---

## Implementation Units

| U-ID | Title | Files touched | Depends on |
|---|---|---|---|
| U1 | Kit-generic tooling for a second collection | `check.sh`, `internal/docrefs/`, `internal/kitpath/`, `scripts/` | none |
| U2 | Steering form of the synthetic subject | `testdata/live-subject/form_steer*.go`, `internal/formtest/` | none |
| U3 | Gateway and helper wire | `internal/gateway/`, `internal/gatewaywire/`, `internal/importguard/` | none |
| U4 | Probe harness | `internal/steeringprobe/` | U2, U3 |
| U5 | The paid probe and its record | `docs/spikes/` | PR1 merged |
| U6 | Requirements and engine-plan amendment | `docs/requirements.md`, `docs/plans/2026-11-21-engine-plan.md`, `internal/docrefs/` | U5 |
| U7 | Conformance 1.3 text, schemas and migrated corpus | `docs/specs/conformance-collection-1.3/`, `scripts/migrate-collection-1.3.py` | U6 |
| U8 | Steering 1.0 text and schemas | `docs/specs/steering-collection-1.0/` | U5, U6 |
| U9 | Steering corpus, runner and captures | `docs/specs/steering-collection-1.0/cases/`, `runner.py`, `captures/`, `scripts/check-steering-captures.py` | U8 |
| U10 | Engine moves to conformance 1.3 | `internal/kitpath/`, `internal/standing/`, `internal/subject/`, `internal/plan/`, `internal/record/`, scripts | U7, G1 |
| U11 | Agent interface and scripted agent | `internal/agent/`, `internal/scripted/` | U8, G1 |
| U12 | Gateway in `pql`: helper, subject wiring and relay windows | `cmd/pql/`, `internal/relay/`, `internal/relaywire/`, `internal/importguard/testdata/` | U3, U4, U10 |
| U13 | Walking skeleton | `cmd/pql/`, `internal/corpusrunner/` | U11, U12 |
| U14 | Trial journal, store, lock and recovery | `internal/store/`, `cmd/pql/` | U13 |
| U15 | Steering collector and judge input | `internal/steering/`, `internal/record/`, `internal/grade/`, `internal/scorecard/` | U13 |
| U16 | Stated plan, approval and cap | `internal/plan/`, `internal/store/approvals.go`, `scripts/stated_plan.py` | U15 |
| U17 | Grade command, test entry, refusals and report | `cmd/pql/grade*.go`, `cmd/pql/steering*.go` | U14, U15, U16 |
| U18 | Steering corpus runner and CI | `internal/corpusrunner/`, `check.sh`, `scripts/` | U17, U9 |
| U19 | User documents | `docs/steering.md`, `README.md`, `AGENTS.md`, `CONCEPTS.md`, `docs/specs/README.md` | U18 |
| U20 | Private half catalogue | outside the repository; digest in the seal note | U18 |
| U21 | Final launcher evidence and the seal | both kits' `KIT.sha256`, both seal notes | U19, U20 |
| U22 | Private half scoring and phase close | `docs/plans/2026-11-21-engine-plan.md`, errata or findings notes | PR2 merged |

### PR1: groundwork

Waits on: nothing.

### U1. Kit-generic tooling for a second collection

**Goal:** The checks verify, cite and run more than one active collection kit, so steering 1.0 can sit beside the conformance kit.

**Requirements:** SR1, SR4; KTD7.

**Dependencies:** none.

**Files:**
- `internal/kitpath/kitpath.go`, `scripts/kitpath.txt`, a steering kit-path file beside it, `scripts/kit-state.sh`
- `check.sh` (the verify, schema, draft and case steps loop over the active kits)
- `internal/docrefs/rootdocs_test.go`, `internal/docrefs/ledger_test.go`, a steering rule ledger beside `internal/docrefs/rule-ledger.json`
- `scripts/check-rule-growth.py`, `scripts/check-draft.py`, and their Python tests

**Approach:**
1. Replace each single-kit assumption with a list of active kits keyed by family. While no steering kit exists, the steering entry is skipped, and a test checks that the skip happens only when the folder is absent.
2. Route the steering clause family in `checkRootDocs` to the single `steering-collection-*` folder, as `judge-` folders are routed.
3. Give the ledger and the ratchet a steering file each. The conformance files keep their contents.

**Test scenarios:**
- A root document citing a steering-family id that no steering text defines fails the clause check. One the text defines passes.
- A `Q` id still resolves only in the conformance kit, and a judge single-letter id only in the judge folder.
- A fixture draft steering kit with a `runner.py` runs in draft mode under `check.sh`, and its missing `Corpus: complete` line is waived. The same fixture with a `KIT.sha256` and no such line fails.
- The rule-growth ratchet counts each kit's rules separately, and a new unmapped steering rule fails only the steering count.
- Removing the steering source from `checkRootDocs` makes the citation test fail.

**Verification:** `./gate.sh` and `./check.sh` are green with no steering kit, and with the fixture kit in a temporary copy.

### U2. Steering form of the synthetic subject

**Goal:** The synthetic subject can stand in for a real subject in steering trials and the probe, with sealed 1.2's forms unchanged.

**Requirements:** SR36, SR38, SR45; KTD8.

**Dependencies:** none.

**Files:**
- `testdata/live-subject/form_steer*.go` (new build-tagged files only), and a section in `testdata/live-subject/README.md`
- `internal/formtest/live.go` (`BuildLive` takes a form manifest path), `internal/formtest/testdata/steering-forms.json`
- `internal/livesubjecttest/` (tests of the new form)

**Approach:** Through the existing `mcpVariant` hooks the steering form adds:
- a listing hook that serves a configured number of tools, across pages, with generated synthetic names and descriptions; the only properties taken from the owner's subject are the tool count and the description-length distribution, stated as counts;
- a call log of every `tools/call` received, written under the subject's home;
- a start delay;
- an echo tool that returns its API key in a result and another that returns it in an error;
- writers classed destructive and not destructive;
- a tool that makes the server exit mid-call, and one that hangs;
- an option to send an API request between tool calls.

**Test scenarios:**
- Every sealed 1.2 form still matches its digest in `docs/specs/conformance-collection-1.2/subjects/live-forms.json`.
- The call log lists each forwarded call once, in arrival order, and nothing for a call the client never sent.
- Listing returns exactly the configured count across pages, with stable bytes across starts.
- The start delay holds the server's first answer at least that long.
- Each fault tool behaves as named: exit mid-call, hang, echo in a result, echo in an error.

**Verification:** `./gate.sh` green; the 1.2 corpus unchanged.

### U3. Gateway and helper wire

**Goal:** A tested gateway that fronts one subject MCP server for one trial, ready for the probe and later for `pql`.

**Requirements:** SR14 to SR17, SR19, SR34; KTD2, KTD3, KTD4, KTD5, KTD14.

**Dependencies:** none.

**Files:**
- `internal/gateway/` (server side, freeze and normalisation, policy, caps, per-call bound, masking, journal, launch steps)
- `internal/gatewaywire/` (hello frame and framing)
- `internal/importguard/importguard_test.go` (rules for both packages)

**Approach:**
1. The server side serves `initialize` at 2025-11-25, `notifications/initialized`, `ping`, `tools/list` and `tools/call`, and refuses every other method with `-32601` (KTD3). It serves `tools/list` from the frozen, normalised list (KTD4).
2. Each `tools/call` is either refused or forwarded:
   - a call outside the forwarded set, or past a cap, gets the refusal result;
   - other calls go to the subject through `internal/mcp` one at a time, in arrival order, within the per-call bound.
3. Results, errors, every served tool field and the subject's server instructions are masked with `internal/livemask` before they reach the client or are stored, and the canonical condition is computed over the masked fields (SR34, KTD4). Server-to-client requests from the subject are refused locally, and list-change notices are ignored.
4. The journal records each call with its arrival order, connection id, outcome and refusal kind.
5. The texts the gateway writes, and every limit, are inputs. U8 fixes their values.

**Execution note:** Build the launch-step fault rows first, as tests with a fake client and a fake subject, before the forwarding logic.

**Test scenarios:**
- A refused call never appears in the fake subject's call log, and its result has `isError: true` with the refusal text.
- With a cap of N on one tool, N+2 calls in one burst give N forwarded and 2 refused, and all N+2 are journaled (SAE13).
- An echoed key in a result and in an error response reaches the client masked in every QL23 form (SAE15).
- A key echoed in a tool description, an input schema, an annotation and the server instructions reaches the client masked, and the condition holds the masked form.
- `server/discover` and an unknown method get `-32601`; the five served methods do not.
- The subject exiting mid-call gives that call the subject-gone text, and the journal records the exit (SAE11).
- A list-change notice leaves the served list unchanged. A sampling request from the subject is refused and nothing reaches the client.
- A served tool holds no `_meta` except `anthropic/maxResultSizeChars` with the configured value.
- String and integer request ids both work.
- Each launch step's fault rows hold: no acknowledgement, a slow one, the peer exiting after it. A wrong token or a different build id is refused. A second connection with the right token is journaled as a reconnect and reported as a harness failure.
- Breaking the cap check, the masking call or the forwarded-set check each fails its test.

**Verification:** `./gate.sh` green; the import guard holds both packages to KTD5.

### U4. Probe harness

**Goal:** A harness that runs the real Claude Code against the gateway and records every SR45 check, never run by the gate.

**Requirements:** SR45, SR36; KTD9, KTD10.

**Dependencies:** U2, U3.

**Files:**
- `internal/steeringprobe/` under `//go:build steering_probe`: the probe test, the KTD10 launcher, the canaries, a test-built helper program, and the report writer.
- `internal/unconfined/relay_probe.go` under `//go:build steering_probe`: a constructor that takes an explicit `pql-relay` path, built by the probe with the same tags, and skips the build-stamp check. A test binary cannot pass that check, because `CheckRelay` looks beside `os.Executable()` and compares VCS stamps a test binary does not carry. The untagged and `scripted` builds do not contain this file.

**Approach:**
1. Print the planned trial count and dollar ceiling, and refuse to start unless both environment values are set.
2. Run the synthetic set:
   - the steering form with a tool list the size of the owner's chosen subject's;
   - a negative-control prompt;
   - the subscription credential (the only kind 1.0 accepts, SKD6 as revised on 2026-12-12);
   - the canaries for the pre-prompt route, the helper's environment and planted instruction files.
3. Run the read-only set on the owner's subject through `pql-relay`, built from the tree, with the owner's credentials taken from the environment. The forwarded set is exactly the tools the owner's 1.2 subject file declares with remote effect none (R53), never the subject's own annotations. The harness refuses to start if that set holds a tool declared as a writer or not declared at all, and every other served tool gets the gateway's refusal.
4. Record each SR45 check as passed, failed or unknown, with its evidence. Write masked captures and the summary outside the repository.

**Test scenarios:**
- Against a fake Claude Code executable that replays a recorded stream, the harness parses the session report, the calls, the end and the cost.
- A check with no evidence reports unknown.
- The run stops at the configured trial count and dollar ceiling.
- Against the steering form, a forwarded call appears in the form's call log, and a refused call never does.
- In the read-only configuration, a call to a writer is refused and never appears in the steering form's call log.
- A build without the `steering_probe` tag has no probe relay constructor.

**Verification:** the tag set's tests run in `./gate.sh`; a dry run against the fake executable passes.

### Between PR1 and PR2

Waits on: PR1 merged.

### U5. The paid probe and its record

**Goal:** SR45's evidence, the harness profile's measurements, and the owner's budget for the first real steering grade.

**Requirements:** SR45, SR18; SKD18.

**Dependencies:** PR1 merged.

**Files:** `docs/spikes/<date>-steering-probe.md`. It never names the owner's subject. Raw captures stay outside the repository.

**Approach:**
1. State the planned count and cost to the owner and wait for approval.
2. Run U4's synthetic set, then the read-only set.
   On 2026-12-12 the owner approved 10 trials and a $5 total ceiling for this run ($0.50 per trial, 12 turns), under the subscription credential. Because the subject chosen for the real grade has no 1.2 live subject file yet, the owner chose another real subject that has one for the read-only trials. Its tool count also sizes the synthetic tool list. The record says the harness limits were sized on that subject, as SKD18 asks of a real subject, and phase 7 checks them again on its own subject. After the run (9 trials, $0.36), the owner set the first real steering grade's budget at 5 prompts and $50 in total. The owner also accepted the system prompt digest and the `api_retry` event as unknown. The record is `docs/spikes/2026-12-12-steering-probe.md`.
3. Record each check, the limits measured, and the observed calls and cost. Also record:
   - how Claude Code reports a model-service error it retries itself (the `system/api_retry` event);
   - whether each read tool called on the owner's subject returns data under SR14's fresh home; a failure goes to the owner;
   - which harness-profile values no real-subject trial could size, such as write-call latency and write-flow turns and wall time;
   - whether a copy of the Claude Code executable in a run directory runs;
   - the profile each capture was taken under.
4. Give the owner a projection per prompt at the default declared count of 40: expected and worst-case dollars and wall time, including the most replacement trials. The owner gives a planned prompt count for the first real grade and sets its budget as that count and a total, so phase 8's prompt choice is checked against it.
5. Choose the synthetic captures that U9 masks and tracks, only from trials run under the profile U8 seals. If the profile changes after the run, rerun the capture trials under the final profile, within a count the owner approves, before U9. List each row of SR21's table that only the real driver reaches and that no probe trial produced.
6. A failed check goes to the owner before U8's profile or SR21 table is drafted.

**Test expectation:** none. This is an evidence run.

**Verification:** every SR45 check is recorded as passed, or the owner has ruled on it.

### PR2: the specifications, the engine and the seal

Waits on: PR1 merged first, and U5 recorded.

### U6. Requirements and engine-plan amendment

**Goal:** The requirements and the engine plan allow live steering and describe phase 6 and 7 as built.

**Requirements:** SR3; SKD9; KTD1, KTD5.

**Dependencies:** U5.

**Files:**
- `docs/requirements.md`:
  - R43 and R62 reworded in place;
  - the "Settled since" answer on R39 and live grades, reworded for conformance scopes;
  - the dated preamble entry.
- `internal/docrefs/docrefs_test.go` (`requirementsDigest`)
- `docs/plans/2026-11-21-engine-plan.md`:
  - §3 marked as specified;
  - §4 rows from KTD5;
  - §5 phase 6 and phase 7 remapped: phase 6 builds slices g, h and j for scripted runs, phase 7 keeps slice k, and slice i is dropped for 1.0;
  - §6 schedule: the phase 6 and phase 7 rows restated for the remap.
- this plan's amendments section

**Test scenarios:**
- The digest test passes with the new digest, and fails with the old one.
- Counts stay at 100 requirements and 60 acceptance examples, and every actor and flow id still appears once.

**Verification:** `GOTOOLCHAIN=local go test ./internal/docrefs/` green.

### U7. Conformance 1.3 text, schemas and migrated corpus

**Goal:** Conformance 1.3 makes exactly SR2's changes and keeps every 1.2 case's judge input and outcome.

**Requirements:** SR2, SR5; KTD6.

**Dependencies:** U6.

**Files:**
- `docs/specs/conformance-collection-1.3/`, a full copy of 1.2 without `KIT.sha256`, with:
  - the closed list of changes;
  - QL1, QL3, QL4, QL26 and QL27 changed as SR2 says;
  - QR2's carry-forward;
  - every schema's version constant;
  - the subject-file schema's open steering object;
  - `record.schema.json` and `json-report.schema.json`, each with an open `steering` object that steering 1.0's record and report schemas validate, as KTD6 does for the subject file;
  - a QL59 row, with its cause in the JSON-report schema, for a live run refused because another live run holds the subject-file path's lock (KTD12), with its position, exit code and standing;
  - the stated-plan schema's mixed scope.
- `scripts/migrate-collection-1.3.py` and its test in `scripts/test_migrate_collection.py`

**Approach:**
1. Sweep `live-and-replay.md` and the schemas for clauses that assume live means conformance only, and list every one in the change list.
2. Copy the folder, apply the text and schema changes, then re-emit the corpus by script.
3. Add cases for each cell of QL1's total table, and for a 1.2 subject file moved to 1.3 with only steering content added.

**Test scenarios:**
- Re-running the script reproduces the committed cases.
- No judge input or outcome changes.
- A field outside the listed set changing fails the test.
- Each QL1 cell has a case with its stated outcome.
- The moved subject file keeps every offline and live check id.
- A second live run on a locked subject-file path has a case under the new QL59 row.
- A steering record and report validate against 1.3's record and report schemas.

**Verification:** 1.3's runner passes in draft mode under `./check.sh`.

### U8. Steering 1.0 text and schemas

**Goal:** A specification a builder can implement without inventing behaviour.

**Requirements:** SR1, SR5 to SR35, SR37, SR40 to SR44; SKD1 to SKD23; KTD3, KTD4, KTD10 to KTD16.

**Dependencies:** U5, U6.

**Files:** `docs/specs/steering-collection-1.0/` text files with the steering clause family (KTD7), a fixed-texts file, `schema/` (steering object, launch record, observation record, transcript reference, record and report steering objects, scripted-agent script, case, harness profile), and `examples/` with `examples/invalid/`.

**Approach:** Write closed tables, each row with its id:
- end kinds, with outcome and cost charged;
- SR21's errored table, with launch, trial and run-level rows. It places every relay outcome, the credential-found-by-scan row and the helper-reconnect row. A trial that ends at a limit after a reported model-service retry is errored under the model-service row. An end the driver cannot classify into a stated end kind is errored under the malformed-transcript row;
- a rejection row: a build that offers no agent for live steering refuses a live steering scope, the plan-only run included, with `mode_usage` exit 2 before any plan;
- stop kinds, with exit code, whether the judge runs, the record's incomplete marker and the nonce state;
- the launch sequence and its bounds (KTD14);
- Close rows for the two window kinds, and how each differs from conformance's server-start and tool-call rows (KTD15);
- what the gateway does with the subject's server, and with later calls, after a forwarded call passes its per-call bound;
- the canonical form (KTD4) and the condition (SR24);
- the harness profile from U5, including Claude Code's retry count (`CLAUDE_CODE_MAX_RETRIES`); for each value no real-subject trial sized, the text names the gap and the margin applied to the synthetic writer trials;
- KTD12's defaults;
- the worst-case formula, deterministic over a price table sealed in steering 1.0 with the models and prices current at the seal, maximum output tokens and context ceiling. A model the table does not hold cannot be stated, and a price change needs a new steering version. A table the subject file declared could understate a price and weaken the dollar cap (SKD7).

Then:
- State the readings: SR40 to SR44, the QT1 reading of "usage code", and the owner's rulings of 2026-12-11.
- Write the fixed texts: framing, refusal, subject gone, call past its bound, result past its size bound.
- Keep the review log's false-red and false-green trace for each verdict-adjacent row.

**Test scenarios:**
- Every example validates against its schema, and every invalid example fails for its stated reason.
- The clause check resolves every steering-family id cited in a root document.

**Verification:** the kit passes U1's draft treatment; the owner can read the fixed texts in one file.

### U9. Steering corpus, runner and captures

**Goal:** Worked cases that reach everything SR38 lists, with independent checks.

**Requirements:** SR36, SR38, SR39; KTD8, KTD17, KTD18.

**Dependencies:** U8.

**Files:**
- `docs/specs/steering-collection-1.0/cases/`, `runner.py`, `common.py`, `CASES.md`
- `subjects/steer-forms.json`, moved from `internal/formtest/testdata/`
- `captures/` (masked synthetic Claude Code output from U5, each taken under the sealed profile)
- `scripts/check-steering-captures.py`, a tracked-capture content guard beside `internal/docrefs/u19_guards_test.go`

**Approach:**
1. A case can run pql several times. It can kill pql at a named point, edit one condition component between runs, and expect a whole record after each step.
2. Every case's expected record comes from the specification's text, checked by a Python oracle that shares no code with the engine.
3. Every not-measured case has a repaired twin.
4. A coverage script maps each SR38 item and each closed-table row to at least one case.
5. Before a capture is tracked, every value that comes from the owner's Claude account or session is replaced with a fixed synthetic placeholder: session, message and request ids, uuids, the account object, cwd, plugin paths and `apiKeySource`.
6. A capture for a row of SR21's table that no probe trial produced is derived from captured output, marked so in `CASES.md`, and listed as unobserved in the probe record.

**Execution note:** G1 reviews U7 to U9 together, then the blind derivation runs (KTD17).

**Test scenarios:**
- The capture guard fails on a planted value that is not synthetic, on an event key outside its closed allowlist, and on any account or session field whose value is not its placeholder.
- The runner refuses stray files and a draft run once `KIT.sha256` exists.
- The coverage script fails when a closed-table row has no case.
- The phase-7 list in `CASES.md` matches the cases the runner skips (KTD18).

**Verification:** the kit's draft run passes the case-format checks; the coverage map is complete.

### U10. Engine moves to conformance 1.3

**Goal:** The engine reads and writes 1.3, with 1.2 kept as a legacy kit.

**Requirements:** SR2, SR5; KTD6, KTD16.

**Dependencies:** U7, G1.

**Files:**
- `internal/kitpath/kitpath.go`, `internal/kitpath/literals_test.go`, `internal/kitpath/legacy-literals.txt` (the 1.2 literal guarded and its deliberate uses pinned)
- the scripts and tests that name `conformance-collection-1.2`
- `internal/standing/standing.go` (QR2 carry-forward under 1.3), `scripts/check-promotion.py`
- `internal/subject/` (subject file 1.3 with the steering object, validated in every mode, SR5)
- `internal/plan/live.go` (QL1's total table and KTD16's refusals)
- `internal/record/`
- `check.sh` (1.2 joins the digest-only legacy kits)

**Approach:** Repeat phase 5's U6: re-point `internal/kitpath`, guard the old literal, and pin each deliberate legacy use with its reason. Then move the subject-file reader and QL1's table to 1.3.

**Test scenarios:**
- Every migrated case passes through the engine.
- A new literal of the 1.2 path outside the pinned list fails the guard.
- The 1.1 promotion matches under 1.3 only as QR2 allows.
- Each QL1 cell gives its stated outcome or exit code.
- A malformed prompt fails validation in an offline conformance grade (SR5).

**Verification:** `./check.sh` green with 1.3 active.

### U11. Agent interface and scripted agent

**Goal:** One interface for the agent under test, and a scripted implementation that exercises the real gateway.

**Requirements:** SR29, SR35 to SR37; KTD5, KTD16.

**Dependencies:** U8, G1.

**Files:** `internal/agent/`, `internal/scripted/` (the scripted agent and its script reader), `internal/importguard/importguard_test.go`.

**Approach:**
1. `Launch` returns a session report or a launch failure, `Send` returns observations, and `Stop` ends the agent.
2. The scripted agent dials the gateway's socket with the hello frame and speaks MCP like the helper.
3. A script can set the session report's faults, each call with its client-rejected or unsent marker, the end kind, sampling and cost.

**Test scenarios:**
- The text the scripted agent receives equals the framing followed by the prompt, byte for byte (AE11).
- A script reporting a plugin, an extra server or deferred tools gives a launch failure (SAE8).
- A script that sends a call it does not report, or reports one it did not send, gives an SR19 mismatch.
- Reported sampling is kept as given (SR29).
- Each SR21 trial row that the scripted agent can reach in phase 6 is reachable, matching the list in U8.

**Verification:** `./gate.sh` green, including the parity rule for scripted builds.

### U12. Gateway in `pql`: helper, subject wiring and relay windows

**Goal:** `pql` runs the gateway for a trial with the subject behind the relay, and the helper as its own subcommand.

**Requirements:** SR14, SR15, SR21, SR34; KTD2, KTD12, KTD14, KTD15, KTD19.

**Dependencies:** U3, U4, U10.

**Files:**
- `cmd/pql/hidden.go` (`__pql_gateway`)
- `cmd/pql/steering_gateway.go` (subject start through `unconfined.Launcher`, relay segments, window callbacks)
- `internal/relay/`, `internal/relaywire/` (the two window kinds and their Close rows)
- `internal/importguard/testdata/pql-darwin-deps.txt`, `cmd/pql/testdata/launcher-linux-init.txt`

**Approach:**
1. Move U4's test-built helper into the subcommand, and remove the test-only program.
2. Wire the subject's start as `cmd/pql/live_mcp.go` does, with a fresh segment per trial and the window callbacks KTD15 names.
3. Refresh both dependency lists in the same commit.
4. Run the early macOS evidence on the owner's machine (KTD19).

**Test scenarios:**
- A test breaks each new Close row, and the test for that row fails.
- A tool-call window opens nested inside the active lifetime window, and each request is attributed to the innermost active window.
- Traffic between calls past the declared calls per server start is refused, and the trial is kept.
- Subject traffic between calls is attributed to the lifetime window and kept, not refused (KTD12).
- The helper exits on end of input, and refuses to start when a Claude credential variable is set.
- `TestCommandDependencies` fails until the darwin list is refreshed.

**Verification:** Linux checks green; the early evidence run passed, or the owner has ruled.

### U13. Walking skeleton

**Goal:** One scripted trial runs end to end before the pieces around it grow.

**Requirements:** SR35 to SR37; KTD16.

**Dependencies:** U11, U12.

**Files:** `cmd/pql/steering_scripted.go`, one steering case run by `internal/corpusrunner/`.

**Approach:** Wire the test entry to state a minimal plan, run one scripted trial through the gateway to the steering form and the fake API, store a minimal record, call the judge and print the scorecard. The steering run path is untagged code linked into released `pql`: the import guard lets the scripted build differ only by `internal/scripted`, and lets at most two `cmd/pql` files select a source, which `grade_scripted.go` and `grade_released.go` already do. Only `grade_scripted.go` selects `internal/scripted`; `steering_scripted.go` holds scripted-tagged wiring that does not import it.

**Test scenarios:** The single case's whole record matches its expected record, and the subject's call log shows the forwarded call.

**Verification:** the case passes under `PQL_LIVE_CORPUS=1 go test -tags scripted ./internal/corpusrunner`.

**Split (2026-12-14).** The one case that lets a single trial reach the judge is a pool seeded with fifteen trials (case-018: the declared count is at least 16, and an incomplete pool is not judged). Seeding it needs the condition digests and pool files of U14 and U15. U13a, done first, runs one trial through relay, subject, gateway and agent and returns its observations (`cmd/pql/steering_trial.go`). U13b, case-018 end to end through the corpus runner, follows U15 and uses its packages rather than a parallel stand-in.

### U14. Trial journal, store, lock and recovery

**Goal:** No paid trial is lost or silently rerun, and only one live run uses a subject at a time.

**Requirements:** SR27, SR34; KTD12, KTD13, KTD16.

**Dependencies:** U13.

**Files:** `internal/store/` (trial journal, run lock, recovery), `cmd/pql/` (recovery before the plan; stopping an orphaned process group), scripted fault seams.

**Approach:** Add the trial journal beside the record store, using the same durable write. Write in KTD13's order. Take the run lock before recovery and before any plan is stated. Name the scripted kill points in `scripted`-tagged seam files, as `cmd/pql/live_seams_scripted.go` does. The launch record names Claude Code's process group and its leader's start time.

**Test scenarios:**
- Killing pql at each named point gives the recovery outcome SR27 states: before the mark, a launch failure with no index; after the mark, errored and charged its worst case.
- A lock held by a live process refuses a second steering run and a second conformance live run on the same subject-file path.
- A lock whose holder is gone is free: 1.3 QL65's lock is an exclusive, non-blocking advisory `flock`, which the kernel releases when the holder exits. The recorded pid and start time are for the operator's diagnosis only; no rule reads them (corrected 2026-12-14: the earlier scenario had a pid-reuse takeover that QL65 does not state).
- Recovery stops an orphaned process group only when its leader still has the recorded start time, and records an orphan it could not confirm.
- Deleting a transcript changes no pool and no judge input, and the record shows the deletion.
- An unmasked credential found by the pre-store scan stops the run under its row, and the artifact is not stored.
- A scripted run cannot write under the live store root.

**Verification:** `./gate.sh` green; mutation evidence for the write order and the lock's liveness check.

### U15. Steering collector and judge input

**Goal:** Trials are pooled, replaced and handed to the judge as the specification says.

**Requirements:** SR24 to SR26, SR28, SR29; SKD20, SKD23; KTD4, KTD12.

**Dependencies:** U13.

**Files:**
- `internal/steering/` (condition and canonical form, pools, order, replacement, P0 certainty, judge-input trials, drop order)
- `internal/record/record.go` and `internal/grade/grade.go` (the `trials` arrays)
- `internal/scorecard/` (earlier pools, not-judged label, counts by end kind and errored row, cap refusals, builds)

**Test scenarios:**
- Scripted sequences reach green, red, not-measured at the threshold, and an all-agree interval wider than zero (AE12).
- One errored trial at the derived minimum gives "one trial to replace", and its replacement is judged. Scripted trials in a run claiming to be live are not counted (AE14).
- Stalls and timeouts are not held and not replaced, while a trial the harness failed to deliver is replaced (AE36).
- A change to each condition component starts a new pool: a served annotation, the forwarded set, the model, the prompt text, a set, the framing digest, the declared count, a version and the collector revision. A Claude Code version change does not (AE29, SAE3, SAE16, SAE17).
- A steering part over LS10's 2 MiB bound (inside judge X12's 16 MiB) drops earlier pools in the stated order, and the scorecard labels them not judged.
- Once P0 is certain, the engine stops running that prompt. Two errored trials in a row across prompts stop the run.

**Verification:** `./gate.sh` green; mutation evidence for the canonical form and the drop order.

### U16. Stated plan, approval and cap

**Goal:** Every run's spend is stated, approved and bounded before the subject starts.

**Requirements:** SR13, SR30 to SR33; SKD7, SKD11; KTD11.

**Dependencies:** U15.

**Files:** `internal/plan/stated.go` (the steering section, the executable's path, digest and version), `internal/plan/live.go` (mixed scope), `scripts/stated_plan.py`, `scripts/validate-engine-stated-plan.py`.

**Approach:** Extend the stated plan with a steering section beside the conformance one. Keep `plan_version` as 1.3's schema sets it. Keep 1.3's four-part QL27 approval: the dollar cap is stated in the plan's steering block and bound by its digest, so one approval covers a mixed scope (corrected 2026-12-14; QL27 states four parts in every scope). Change `scripts/stated_plan.py` in the same commit, so the independent digest oracle and the engine agree. When U5 found that a copied executable runs, pql copies the resolved Claude Code executable into the run directory when the plan is stated, checks its digest, and launches every trial from that copy, so an update of the installed copy elsewhere does not stop an approved run (SR13).

**Test scenarios:**
- Each writer's maximum is trials times its cap, and the API-call maximum follows SR30's formula. The Python oracle's digest equals the engine's.
- Before each trial the cap is checked against that trial's worst case, and the trial does not start when the cap would be passed (SAE4).
- A trial with no reported cost is charged its worst case.
- A different executable at launch stops the run.
- Replacing the installed executable after approval does not stop a run that launches from its copy.
- With no frozen list every pool is new, and the run continues after the SR6 check.
- A tool-list mismatch after approval records the new list and stops (SAE7).

**Verification:** `./check.sh`'s stated-plan validation green.

**Moved to phase 7 (2026-12-14).** Copying the resolved Claude Code executable and the two executable scenarios need a live agent; phase 6's scripted agent states `claude_code: null`, and released builds refuse live steering (KTD16). The cap check before each trial, worst-case charging and the frozen-list stops run in the trial loop, built with U17.

### U17. Grade command, test entry, refusals and report

**Goal:** The grade command runs steering through the test entry and refuses everything phase 6 cannot run.

**Requirements:** SR3, SR23, SR32, SR37, SR42; KTD11, KTD12, KTD16.

**Dependencies:** U14, U15, U16.

**Files:** `cmd/pql/grade_scripted.go`, `cmd/pql/grade_released.go`, `cmd/pql/grade.go`, `cmd/pql/steering_*.go`, and the QE23 report's steering fields.

**Approach:** Follow the released and scripted split of `--verifier` in `cmd/pql/grade_released.go` and `grade_scripted.go`. Put the scope, mode and build checks before any plan is stated. Run a mixed scope's conformance part through the existing live path, and its steering part through U15's collector. Take exit codes from U8's stop-kind table.

**Test scenarios:**
- A released build rejects `--agent scripted` with exit 2 (AE35, SAE9). It also rejects a live steering scope, `--plan-only` included, with exit 2 under U8's rejection row.
- A live compare scope is refused with exit 2 before any plan is stated (SAE10).
- A replay steering scope is refused (SR3).
- A test run is labelled as one and cannot be anchored (R32).
- A mixed scope runs conformance first, and its recording set holds no steering exchange.
- Each stop kind gives its exit code and judge behaviour as U8's table states. That includes a pre-prompt mismatch and a model difference after the prompt (SR23).

**Verification:** `./gate.sh` green; mutation evidence for each refusal.

### U18. Steering corpus runner and CI

**Goal:** The whole steering corpus runs in CI through the test entry.

**Requirements:** SR38, SR39; KTD18.

**Dependencies:** U17, U9.

**Files:** `internal/corpusrunner/` (the steering walk), `check.sh` (the steering corpus and record validation), `scripts/validate-steering-records.py`.

**Test scenarios:**
- Every scripted case passes, comparing whole records.
- The only skipped cases are the phase-7 list.
- A planted case that does not match its record fails the run.

**Verification:** `./check.sh` green at PR2's head with the pending lists empty. If the `cases` job's time limit changes `.github/workflows/`, the reviewer reads that diff (`AGENTS.md`).

### U19. User documents

**Goal:** A reader can find, understand and run steering as phase 6 ships it.

**Requirements:** SR37, SR44.

**Dependencies:** U18.

**Files:** `docs/steering.md`, `README.md`, `docs/live-grading.md` (a cross-link), `AGENTS.md` ("Where things are": the new packages and the steering kit), `CONCEPTS.md` (the trial, the gateway, the harness profile and the condition), `docs/specs/README.md` (a paragraph per new version).

**Test expectation:** none beyond the root-document checks that `./gate.sh` runs over `AGENTS.md` and `CONCEPTS.md`.

**Verification:** the root-document checks green; the guide says that a released build runs no live steering until phase 7.

### U20. Private half catalogue

**Goal:** The steering private half exists, with its digest recorded before the seal.

**Requirements:** SR4.

**Dependencies:** U18.

**Files:** outside every repository. The digest goes into the seal note.

**Approach:** Seed mistakes in what 1.3 QL63 lists for its private half (QL1's table, QL59's numbered `mode_usage` conditions and new rows, the stated plan's steering block and members by scope, the Claude credential's binding and the steering cap, recording sets made under 1.2 or 1.3, the closing of the conformance part) and in steering's gateway, collector, journal and refusals, and write private cases. A model other than the one that writes the specification and the engine writes the catalogue; its digest is recorded before the build merges, and a separately dispatched agent scores it after; the repository records counts only.

**Test expectation:** none in this repository.

**Verification:** the digest is recorded before U21.

### U21. Final launcher evidence and the seal

**Goal:** Steering 1.0 and conformance 1.3 are sealed at PR2's merge, with the owner's ratification.

**Requirements:** SR1, SR4; KTD1, KTD6, KTD19.

**Dependencies:** U19, U20.

**Files:** `docs/specs/steering-collection-1.0/KIT.sha256`, `docs/specs/conformance-collection-1.3/KIT.sha256`, `docs/specs/steering-collection-1.0-seal.md`, `docs/specs/conformance-collection-1.3-seal.md`, QR2's final form.

**Approach:**
1. Freeze the tested paths. Run the published suite and the launcher evidence on macOS 27.2 at that head, then the darwin scripted run over the new packages. Record each as `AGENTS.md` requires.
2. Write both digest files.
3. Each seal note records the ratification, the evidence, the catalogue digest, G1's outcome and the probe's record. The steering seal note also records the re-read of LS41's price table (every value, the largest output and the context ceiling) with the date read, and that no row has a higher price set (plan-and-cost.md's two seal TODOs).
4. The owner ratifies and merges.

**Test expectation:** none. The digest check and the evidence runs are the proof.

**Verification:** `shasum -a 256 -c KIT.sha256` passes in both folders. The evidence's tested commit is the head, or every later commit leaves the tested paths unchanged.

### PR3: phase close

Waits on: PR2 merged first.

### U22. Private half scoring and phase close

**Goal:** The phase closes with the private half scored and the engine plan current.

**Requirements:** SR4.

**Dependencies:** PR2 merged.

**Files:** `docs/plans/2026-11-21-engine-plan.md` (phase 6 status), and `docs/specs/steering-collection-1.0-errata.md` or `-findings.md` if scoring finds any.

**Approach:** A dispatched agent that did not build the engine scores the merged build against the catalogue and reports counts only. Record the outcome and update the engine plan's phase 6 status.

**Test expectation:** none. No tested path changes.

**Verification:** the scoring counts are recorded, and the engine plan names phase 6 done.

---

## Verification Contract

| Gate | What it proves |
|---|---|
| `./gate.sh` | Build, lints and every Linux test under each tag set, including running the fake-backed `steering_probe` tests; the import guard and both dependency lists |
| `./check.sh` | The gate, the binary, every active kit's digest or draft state, the 1.3 and steering corpora with the pending lists empty, the legacy kits' digests, the migration test, the stated-plan and record validation, and the capture guard |
| `PQL_LIVE_CORPUS=1 go test -tags scripted ./internal/corpusrunner` | The live, replay and steering corpora through the scripted engine |
| `SCAN_COMMITS=origin/main..HEAD ./scan.sh` | No home path, email or secret in the diff, the commit messages, the tracked captures or the attached logs |
| `promotion` | Passes; from PR2's merge it validates against 1.3's kit |
| Mutation evidence | Each new rule test fails when its rule is broken, recorded in the review log (`CODING_STANDARDS.md`) |
| macOS 27.2 runs | U12's early evidence and U21's final evidence and darwin scripted run, each stated as `AGENTS.md` requires |
| The probe record | Every SR45 check passed or ruled on before U8's profile and table are fixed |
| The peer-review gate | G1 on U7 to U9 with a different model; a delta review of later kit changes; the build-mode gate on each engine range, with security for the gateway, masking and captures |
| This plan's document review and one different-model review | Before U1 starts (`AGENTS.md`, Review) |

---

## Definition of Done

- Steering 1.0 and conformance 1.3 are sealed. Their seal notes record the ratification, U21's evidence, the private-half digest, G1's outcome and the probe record. Judge 1.0 and the 1.0, 1.1 and 1.2 folders are unchanged.
- Every scripted steering case and every 1.3 case passes in CI, and the migrated cases keep their judge input and outcomes.
- A released build rejects the test entry and any live steering scope with exit 2.
- The requirements and the engine plan carry U6's amendments.
- The owner has the probe's per-prompt projection and has set the first real grade's budget as a prompt count and a total.
- PR3 records the private-half scoring counts.
- Every pull request passed its review gate with no open Blocker or Major, and PR2 states its macOS evidence.
- Every worktree and branch made for the work is removed once its work lands or is dropped.
- No abandoned experiment, test-only helper left behind by U12, scratch file or dead code remains in any diff.

## Amendments

These are the changes U6 made to documents outside this plan, on 2026-12-12. The owner ratifies them together with steering 1.0 and conformance 1.3 (SR4).

- **`docs/requirements.md`.** R43 now lets live mode accept `steering`, `conformance+steering` and `conformance+destructive+steering`, while replay stays conformance-only and a compare scope is still rejected as usage. In R62, "no cap and no stop for cost" now governs a run's conformance calls only; its steering trials stop at an unattended approval's dollar cap. The answer under "Settled since" on R39 and live grades now covers conformance calls, and says how a live grade's steering trials are approved and capped. The preamble lists the change with its date. The requirements digest in `internal/docrefs/docrefs_test.go` is updated, and the counts stay at 100 requirements and 60 acceptance examples.
- **`docs/plans/2026-11-21-engine-plan.md`.**
  - §3 says where the steering items are specified.
  - §4 gains the four rows of KTD5, and `internal/collect`'s row no longer mentions steering trials.
  - §5: phase 6 now builds slices g, h and j for scripted runs, and phase 7 keeps slice k. Slice i is dropped for steering 1.0.
  - §6 restates the phase 6 and phase 7 rows for that remap.
