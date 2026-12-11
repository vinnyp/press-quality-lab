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

- **Objective.** The owner can trust a live steering grade of one real printed CLI. Every authored prompt is measured by trials whose text, tools, isolation, outcome rules and cost are fixed in a sealed specification. Phase 7 can then build steering into the grade command without inventing behaviour, and phase 8 can run the milestone's live steering grade.
- **Means.** Steering collection specification 1.0, a minimal conformance collection specification 1.3, the SR3 amendments to R43 and R62, a scripted agent behind the agent interface, and a steering corpus run through the test entry (engine plan §5, phase 6).
- **Product authority.** The owner ratifies steering 1.0, conformance 1.3 and the SR3 amendments together, and approves the count and cost of every paid run, including the SR45 probe. The rest of phase 7's grade-command build, phase 8's live grade, and the predecessor-parity gaps deferred on 2026-12-11 are not active scope.
- **Open blockers.** None for planning. The SR45 probe gates the seal, not planning.
- **Dates.** Phase 6 is due by 2027-02-13, and the milestone deadline is 2027-03-31 (engine plan §6).
- **Stop conditions.** Stop and return to the owner when:
  - the SR45 probe fails any of its checks;
  - a sealed text or requirement can honestly be read two ways (`AGENTS.md`);
  - the different-model review leaves an open Blocker or Major;
  - a model or live API call would run without the owner's approval of its count and cost.
- **Who finishes.** The owner ratifies the specifications and the amendments and approves merges.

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
- SKD6. **Either a subscription token or an API key, named by the subject file.** Governs SR8. (session-settled: user-directed — chosen over a subscription token only and an API key only.)
- SKD7. **Cost is stated and capped in dollars as Claude Code reports them.** Governs SR30, SR31. (session-settled: user-approved — chosen over tokens and a trial count alone.)
- SKD8. **Upstream API errors during a trial count normally.** Governs SR21. (session-settled: user-approved — chosen over errored-and-replaced and errored only before the first call.)
- SKD9. **R43 is amended and a minimal conformance 1.3 is sealed with steering 1.0.** Governs SR2, SR3. (session-settled: user-approved — chosen over reading a steering scope as implying live mode, and over a separate steering command, which would have meant rewording R32 and the engine plan.)
- SKD10. **Steering baselines work under a stated reading of R29 against E11.** Governs SR41. (session-settled: user-approved — chosen over refusing live steering anchors in 1.0 and over asking for a judge 1.1.)
- SKD11. **An unattended run is approved by plan digest and nonce plus a dollar cap.** Governs SR32, SR33. (session-settled: user-approved — chosen over a dollar cap alone, which strains R62, and attended-only runs.)
- SKD12. **Write tools may be declared live-safe.** Governs SR7, SR30, SR44. (session-settled: user-directed — chosen over reads-only in 1.0: more realistic later behaviour, accepting that a wrong call can reach the account.)
- SKD13. **A pql-owned gateway fronts the subject's server.** Governs SR14 to SR17. (session-settled: user-approved — chosen over refusing undeclared calls at the relay: a server can act locally before it sends HTTP, and without a gateway the Claude credential would reach the subject and nothing would freeze the tool list or log the agent's calls.)
- SKD14. **A live-safe writer stays inside the owner's account and notifies no one.** Governs SR7. (session-settled: user-approved — chosen over any declared writer: forty trials of a writer that messages or charges a third party would reach real people.)
- SKD15. **A live compare scope is refused.** Governs SR29, SR42. (session-settled: user-approved — chosen over running it with a warning: with no sampling reported, its comparison can only read not-measured, so arm A's trials would buy nothing.)
- SKD16. **The subject's server starts fresh for each trial.** Governs SR14, SR43. (session-settled: user-approved — chosen over one server per run: a long-lived server lets one trial's local state change what the next trial sees.)
- SKD17. **A rebuilt subject continues its pool.** Governs SR24, SR27. (session-settled: user-approved — chosen over putting the subject build in the condition, which would restart every pool on each rebuild; each trial records the build instead.)
- SKD18. **Harness limits are sized on the real subject as well as the synthetic one.** Governs SR18, SR45. (session-settled: user-approved — chosen over sizing on the synthetic subject alone: limits too tight for a real CLI would score harness-made reds against the agent, and fixing them later restarts every pool.)
- SKD19. **The corpus does not reach K1 to K4.** Governs SR38. (session-settled: user-approved — chosen over adding an arm-A declaration to conformance 1.3: no steering 1.0 path runs a compare scope, and judge 1.0's own cases cover K1 to K4.)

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
- SR7. The subject file marks each MCP tool that is safe to run live in steering, writers included. A writer may be marked only when its effect stays within data the owner's account controls and notifies no one else, R53's first two conditions for remote-safe. A live-safe writer classed destructive is forwarded only in a scope that includes `destructive` (R16, R56); in any other scope it gets the fixed refusal and still counts as called. The marking is steering's own and leaves collection 1.2's `remote_safe` and finding FL-2 unchanged.
- SR8. The subject file names the model by its full model id. It also names the environment variable that holds the Claude credential, and that credential's kind: subscription token or API key.

**Harness and isolation**

- SR9. The agent under test is Claude Code, run headless as one fresh process per trial. It has no built-in tools, no session persistence and no model fallback, pql's gateway is its only MCP server, and the gateway's tools are callable without a permission prompt.
- SR10. Each trial runs with an empty Claude Code configuration, home and working directory, created under the system's temporary directory with no ancestor holding instruction files. Its environment is built from a closed list the specification gives: the one Claude credential, the home and configuration redirects, the switches that turn off auto-update, telemetry, error reporting and other nonessential traffic, and the switches SR45 shows are needed for every tool definition to load up front and for the subject's server to stay attached through its start. The values of those last switches are part of SR18's harness profile. No user or project instructions, plugins, hooks, skills, memory or settings reach the model.
- SR11. Isolation is proven for each trial from Claude Code's own session report, never inferred from launch flags. The proof requires the gateway to be connected with the full frozen tool list and no deferred tools, and no other MCP server, plugin, skill or tool. What the report cannot show (instructions, hooks, memory) is proven by SR10's construction and checked once by SR45. The proof passes before the prompt is sent; SR45 shows how Claude Code allows that. A failed proof stops the run; a served model or tool list that differs from the plan falls under SR23 instead. A machine with managed Claude Code policy is refused before the plan is stated.
- SR12. The text pql sends is the declared framing followed by the authored prompt, byte for byte, and nothing else (R13, AE11). The framing is one fixed, neutral text per specification version. It names no tool, set or criterion, and authors cannot change it.
- SR13. Every trial records Claude Code's version and, if SR45 shows Claude Code reports it, a digest of its system prompt; otherwise the record says it is unknown. Neither is part of the condition. pql runs Claude Code from an absolute path resolved before the plan is stated. The stated plan names that path, the executable's digest and version, the credential kind and any cap, and its digest covers them; a different executable at launch stops the run.

**The gateway and live calls**

- SR14. A pql-owned MCP gateway stands between Claude Code and the subject's MCP server. It:
  - starts a fresh server for each trial, with an environment built from nothing and a fresh home;
  - freezes the server's tool list for the trial;
  - logs every call the agent makes;
  - keeps the Claude credential away from the subject, and the subject's credentials away from Claude Code.
- SR15. A call to a tool marked live-safe is forwarded to the subject's server one call at a time (R92), and its API traffic goes through the phase 5 relay. A call to any other tool, or a forwarded call past the harness profile's per-trial cap for that tool or for all tools, gets the fixed refusal result before it reaches the subject's server, and still counts as called.
- SR16. The gateway exposes only tools. It refuses the server's other features and every server-to-client request, including requests for model completions. It ignores tool-list change notices for the rest of the trial.
- SR17. The refusal text is neutral: it neither tells the agent to stop nor reveals any pass criterion. The framing digest covers it.

**A trial**

- SR18. A trial runs until one of these ends it: Claude Code's result, its turn limit, pql's wall-clock timeout, or a per-trial dollar limit. The harness profile is a closed set of values fixed per specification version, with no author override: the turn limit, timeout, per-trial dollar limit, per-trial call caps, and the permission and environment settings of SR9 and SR10. Each limit is set from SR45's measurements so that no probe trial that finished normally comes near it, and the specification records those measurements.
- SR19. A call is the model's tool-use emission to a name the gateway serves. The first relevant call is the first such call in the transcript's emission order, including within one message, and refused, malformed and argument-invalid calls all count. A call Claude Code rejected itself, or that the trial's end left unsent, counts from the transcript alone. Every other call must appear in the gateway log, and every logged call in the transcript, compared as a multiset within each message. A mismatch is a harness failure.
- SR20. A trial is held if and only if its first relevant call is acceptable and it never calls a forbidden tool (rulebook S2). A trial that ends at the turn limit, the timeout or the per-trial dollar limit (SR43) is not held; it is errored instead only when a harness failure in SR21's table is evidenced (R30).
- SR21. A trial is errored only on evidence on the harness side (S3), under a closed table the specification publishes. Each row is marked trial-level or run-level. Claude Code start or auth failure and failed isolation happen before the prompt is sent, so they are launch rows that SR26 handles: no trial, no index, and the run stops. The trial rows cover model-service errors and usage limits, a truncated or malformed transcript, an SR19 mismatch, gateway or relay failure, and operator interrupt. It places every phase 5 relay outcome, including R92 refusals, exchanges past their limits and a credential found in a response, in a named row as errored or counted. Subject tool errors, the subject's server exiting or hanging after a good start, subject API failures, gateway refusals and the model's own refusals all count normally, and each is kept in the trial record.
- SR22. A run stops at the first failure SR21's table marks run-level, instead of recording errored trial after errored trial.
- SR23. When the tool list or the main-loop model actually served differs from the plan, nothing is errored. The trial is kept under the condition it ran in, and the run stops.

**Conditions, pools and storage**

- SR24. The condition covers:
  - the frozen tool list, with descriptions, schemas and server instructions;
  - the live-safe marking;
  - the served model;
  - sampling;
  - the prompt's text and both sets;
  - the framing digest;
  - the declared count;
  - the rulebook version, the steering specification version and the collector revision.

  The framing digest covers the framing text, the refusal text and the harness profile. The collector revision is a number the engine raises when a fix changes how trials are observed or recorded, so pools gathered by a defective collector become earlier pools. Tool lists are compared in one canonical form: tools sorted by name, and each tool's description and schema and the server instructions compared byte for byte.
- SR25. Trials are pooled by prompt, arm and condition across runs, with indexes from zero and no gaps (X6). A run resumes an unfilled pool, and a full pool under an unchanged condition runs no new trials. There is no way to restart a pool under the same condition.
- SR26. Errored trials are replaced up to the error cap, and the engine stops running a prompt once P0 is certain. A launch that fails before the prompt is sent is not a trial and takes no index; the run records it and stops. A run also stops after two errored trials in a row, counted in run order across prompts.
- SR27. Every trial is stored durably as it completes, with its calls, first relevant call, refusals (undeclared-tool and cap refusals told apart), upstream errors, end kind, served model, versions, pql build, subject executable digest, reported cost and transcript. The observation record that judge input is built from is stored apart from the transcript, so the owner can delete transcripts without changing any pool; the record shows when one was deleted. Every stored artifact, the gateway log included, is masked and scanned under R59 before it is kept, and lives in the engine store (QE17). Its launch is recorded before it starts, and a prompt-sent mark is stored durably just before pql sends the prompt, so an interrupted run never loses a paid trial or silently reruns one. On recovery, a launch with the mark is a trial, errored under the operator-interrupt row, holding its index and charged its worst-case cost; a launch without the mark is a launch failure with no index. Concurrent steering runs on one subject are refused.
- SR28. Judge input holds only prompts in the current required set and stays within the judge's 16 MiB limit (X12), dropping earlier pools in one deterministic order. The scorecard lists every earlier pool; one left out of judge input shows its condition and counts and is labelled not judged. Beside each judge result, the scorecard shows how many of that pool's trials ended by each end kind, how many had a call refused at a cap, and which subject builds they ran.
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
- SR34. The Claude credential reaches only Claude Code, and never the gateway's child, the relay or the subject. The subject's credentials reach only its server and the relay, never Claude Code's arguments, configuration or environment. The gateway masks every subject credential value, in the forms QL23 searches, out of every message it forwards to Claude Code, tool results and error responses alike. Every record masks both credentials.

**Scripted agent, test entry and corpus**

- SR35. The agent under test sits behind one interface. It returns observations only: calls in emission order, the end, any harness failure, the model, sampling, the cost, and the text received. It never returns an outcome. Claude Code and the scripted agent both implement it.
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
- SR44. Declared writers mean trials can change the live account. The record discloses this, and the specification states it under the judge's stated limit on independent trials (rulebook §9.5).

**Evidence before the seal**

- SR45. Before the harness profile and SR21's table are drafted, a small paid probe runs on the real Claude Code, with its count and cost approved by the owner first. It runs against the synthetic live subject with a tool list as large as the owner's chosen subject's, and includes a negative-control prompt built to be failed, which shows the harness can report not held. A few further trials run against the owner's chosen subject with read-only tools only, and the harness limits are sized from both sets of trials. It shows that:
  - both credential kinds start an isolated session with the gateway attached, and how the session report is obtained before the prompt is sent;
  - full tool descriptions reach the model, with no deferred tool loading;
  - the emission order of parallel calls is visible;
  - a subject server as slow to start as the real one stays attached, and the owner's chosen subject lists identical tools across several fresh starts;
  - a forwarded call and a refused call both reach the gateway with no permission prompt, and their results reach the model;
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

### Scope Boundaries

**Deferred for later**

- Replay of steering trials.
- The engine's own model-API harness, and any harness that reports sampling.
- CLI commands through a shell, and the CLI with its skill file, as steering surfaces.
- Codex or agy as the agent under test.
- Any conformance 1.3 change beyond SR2, including the predecessor-parity gaps deferred on 2026-12-11.
- Phase 7's grade-command slices beyond SR39, the live smoke run (slice k), and phase 8's live grade and prompt choice.

**Outside this specification**

- Model evaluators, which judge 1.0's X9 rejects.
- Any change to a sealed folder. Corrections go in errata notes.

### Dependencies / Assumptions

- Claude Code 2.1.345 has these, checked in its binary but not run: a headless stream-json output; strict MCP configuration; removal of built-in tools; a hidden but accepted turn limit; a per-run dollar limit; a redirectable configuration folder; a subscription-token login; a per-run cost and model report. SR45 confirms them.
- Claude Code can defer MCP tool definitions behind its tool search, and an MCP start timeout shorter than the subject's start time drops the server. Either would make every trial a false red, so SR45 checks both and SR11 checks the first on every trial.
- Under a subscription token, the plan's usage limits bound how fast trials can run, and the dollar figure is an estimate at API prices.
- The phase 5 relay, MCP client, fresh homes and environment built from nothing (QL14, QL21, QL33) carry over for the subject's side.
- The judge treats every trial as independent (rulebook §9.5), and declared writers make that limit wider (SR44).

### Outstanding Questions

**Deferred to Planning**

- How the phase 6 and phase 7 split falls beyond SR39. The engine plan lists the scripted agent and test entry under both.
- The harness profile's values (turn limit, timeout, per-trial dollar limit, per-trial call caps), set from SR45's measurements.
- How the isolation proof completes before the prompt is sent, which SR45 settles.
- The framing and refusal texts, which the owner reads at ratification.
- How the gateway connects to Claude Code while `pql` stays free of `net/http`.
- The deterministic order in which SR28 drops earlier pools from judge input.
- SR45's approved count and cost, and how the synthetic subject is given a tool list as large as the chosen subject's.
- How deferred tool loading is turned off, if SR45 finds it on.

### Sources / Research

- `docs/plans/2026-11-21-engine-plan.md` §3, §5 (phases 6 to 8), §7 and §8.
- `docs/specs/judge-1.0/rulebook.md` §4, §4a, §9 to §11; `docs/specs/judge-1.0/evidence-record.md`; `docs/specs/judge-1.0-errata.md` items 3, 4 and 7.
- `docs/requirements.md`: R13, R14, R16, R28 to R32, R39, R43, R53, R54, R56, R59, R61, R62, R92; AE9 to AE15, AE25, AE29, AE34 to AE36.
- `docs/specs/conformance-collection-1.2/live-and-replay.md` (QL1, QL3, QL4, QL12, QL14, QL21, QL26, QL27, QL33, QL44), `collection-rules.md`, `collection-contract.md` (QE2, QE17, QT1 to QT6), and `schema/subject-file.schema.json`.
- `docs/specs/conformance-collection-1.2-findings.md` (FL-2).
- `docs/solutions/best-practices/judge-agreement-does-not-validate-a-case-record.md`: why SR38 compares whole records.
- The predecessor engine's steering harness documentation, outside this repository. It was read as reference only.
