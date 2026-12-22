# Engine plan: from the judge to the first real grade

**Date:** 2026-11-21. **Status:** draft for the owner's approval. The milestone, deadline and command name in it are the owner's decisions of 2026-11-21. **Language:** Go, chosen by a trial of six independent judge builds, three in Go and three in Rust.

## 1. Goal and stop rule

The goal is a measurement engine for agent-facing command-line tools that a person can trust: green means everything the run was asked to measure was measured and held, red names a real defect, and anything else says what was not measured and what to do next.

This plan covers the work up to one milestone. The owner set the rule on 2026-11-21:

- **Milestone.** Both of these are true:
  1. The Go judge passes every case of the version 1.0 judge specification, the published cases and the privately kept ones.
  2. The engine grades one real printed CLI end to end, in two scopes: conformance, offline with no model call; and steering, with live trials against a model. In each: subject file in, evidence collected, the judge called, a scorecard and an exit code out.
- **Deadline.** 2027-03-31, the end of the first quarter. The owner first set two months and extended it when steering was confirmed as part of the milestone.
- **If the milestone is not reached by then,** the effort stops. This repository is left as it stands with a note saying so, and the predecessor engine carries on unchanged.

**Early warning.** On 2027-01-23, phase 5's warning date, the owner is told plainly whether the milestone is on course. The test is in §6. (It was 2027-01-25, halfway, until phase 5 became live and replay grading on 2026-12-02.)

## 2. What already exists

- **The judge specification, version 1.0,** sealed on 2026-11-19, in `docs/specs/judge-1.0/`: the rulebook, the judge contract, the input and output schemas, a prose description of the evidence record, 383 cases and a runner. More cases and a catalogue of seeded rule-level mistakes are kept privately and used only to score a build. A build never sees them.
- **A scoring harness,** kept privately with those cases. It runs every case twice against a judge binary, classifies each wrong output as a false green, a false red or other, and measures whether a build's own tests notice each catalogued mistake.
- **A Go quality gate:** build, `vet`, `staticcheck`, `exhaustive` and `errcheck` at pinned versions, with the network off.
- **What the trial taught.** All six builds passed every case they were given on the first attempt. All six were wrong at the JSON boundary, in different ways, and nowhere else. Neither language's toolchain stopped any catalogued mistake at compile time. The specification, not the build, took the time: each outside review of it found real problems that same-family checks had agreed were absent.

Nothing is ported from the predecessor engine. Its code is reference only and its outputs are not an oracle.

## 3. What is not yet specified

Version 1.0 specifies the judge and nothing else. The judge takes a finished evidence record. Everything that produces that record is undecided, and none of it can be built well until it is written down:

- the subject file: its format, its placeholders, and how a command is declared safe, destructive or unclassified;
- check identity: how a check gets an id that is stable across runs;
- authored checks: the runbook format, ordered steps and time budgets, and how a computed expected value is supplied;
- generated checks: which probes exist, how commands are discovered, and which dimension each probe feeds;
- how the required set is fixed before collection;
- how the evidence fields the judge relies on are produced: target size, observed precondition, tier, evaluator;
- how the engine verifies that the subject made no network request, on each supported system;
- the store: where run records and baselines live and in what form;
- the engine's own failures: what the grade command does when the judge rejects the record the engine itself built.

And for steering:

- how prompts are authored and named in the subject file, and the fixed framing text sent with each;
- which harness drives the agent under test, who supplies its credentials, and how the model and its sampling settings are recorded;
- how a condition digest is computed from the subject's surface, the model, the prompt, the framing, the declared count and the rulebook version;
- how a trial's first relevant tool call is found, and how a failure of the harness is told apart from a failure of the agent;
- how declared counts, trial indexes and replacement of errored trials are managed across runs, and how every trial is stored;
- how cost is stated before a run, approved, and capped for an unattended run;
- the scripted agent used for tests, and how released builds are kept from exposing it.

These are two **collection specifications**, one for conformance (phase 2) and one for steering (phase 6). Live and replay grading (phase 5) is a third: conformance collection specification 1.2. They are the largest risk in the plan (§7).

The conformance items are now specified in `docs/specs/conformance-collection-1.0/`, ratified and sealed on 2026-11-24 (`docs/specs/conformance-collection-1.0-seal.md`). It also specifies what the list above left out: how the subject and each computation are confined on macOS and how a refusal is told from the subject's own end; the self-test and the other controls the engine runs on itself; the order in which reasons a check is not measured are decided; masking and cleanup; and a scripted test entry (its QT1 to QT6) so the corpus runs without a sandbox. Version 1.1, ratified and sealed on 2026-12-01 (`docs/specs/conformance-collection-1.1-seal.md`), replaces 1.0's list of macOS versions with a proof the confinement passes on the grading machine, and records whether each grade's release is named or flagged; a release is named by a promotion to `named/list.jsonl`, not by a new version.

The steering items are specified in steering collection specification 1.0, `docs/specs/steering-collection-1.0/`, written in phase 6 ([phase 6 plan](2026-12-11-1225-feat-steering-collection-spec-plan.md)). With it comes a minimal conformance collection specification 1.3, which lets live mode accept the scopes that include steering. The owner ratifies the two together, with the amendments to R43 and R62, and they are sealed together. The harness is Claude Code run headless, with the owner's Claude subscription as its only credential. The subject's tools are its MCP server's tools, which the agent reaches through a gateway inside `pql`. The harness never reports sampling settings, so steering 1.0 refuses a live compare scope.

## 4. Shape of the engine

One Go module, `github.com/vinnyp/press-quality-lab`, and one binary. The command is `pql`.

| Package | Does | Does not |
|---|---|---|
| `internal/judge` | Turns input bytes into output bytes and an exit code, by the rulebook. Pure: no file, clock, environment or network. | Collect anything. |
| `internal/record` | The evidence record's types and the one builder the engine uses to write it. | Decide any outcome above a single check. |
| `internal/subject` | Reads and creates the subject file; reports unfilled placeholders. | Run anything. |
| `internal/collect` | Runs authored and generated checks against the subject, and reports per check what it saw. | Decide requiredness, routing, rollups, comparison or verdicts. Those are the judge's. |
| `internal/store` | Keeps run records and baselines. | Hold state that a family can use to change a verdict. |
| `internal/scorecard` | Renders the judge's output for a person. | Recompute anything. |
| `internal/relay` | Runs the loopback HTTP relay for live and replay grades, inside `pql-relay` only. It hands out the per-grade prefix and per-invocation segments, vets requests, forwards upstream, injects faults, attributes exchanges, classes them and enforces the size bounds. It serves from one of three upstreams: forward, playback or refuse. | Decide any check's outcome. Write files: it streams each exchange to `pql`, where `internal/recording` writes it. |
| `internal/relaywire` | The frames `pql` and `pql-relay` exchange over their pipes. | Import anything beyond the standard library's encoding and I/O packages. |
| `internal/recording` | Owns the recording-set format. It masks before writing, confirms by scan, writes the digest and completion marker, enforces permissions and the git-worktree refusal, validates a set for replay and matches requests for playback. | Talk to the network. |
| `internal/mcp` | Runs the stdio JSON-RPC client: protocol negotiation, tool listing, one tool call at a time, result classing and teardown. | Start processes itself: it is given a launched server's pipes. |
| `internal/agent` | The interface to the agent under test and its observation types: `Launch` returns a session report or a launch failure, `Send` returns observations, `Stop` ends the agent. Its scripted implementation lives in `internal/scripted`. | Import anything beyond the standard library. |
| `internal/gatewaywire` | The gateway helper's hello frame and the byte framing between the helper and `pql`. | Import any `pql` package except `strictjson`. |
| `internal/gateway` | The MCP server the agent under test calls: the per-trial freeze and normalisation of the subject's tools, forwarding and refusal, caps, per-call bounds, masking and the call journal. It reaches the subject through `mcp.Launcher` and the relay through window callbacks its caller supplies. | Import `unconfined`, `relay`, `confine`, `judge`, `store` or `standing`. |
| `internal/steering` | Runs steering trials and reports per trial what it saw: conditions and their canonical form, pools, trial order, replacement and the errored-trial cap's certainty, the steering figures of the stated plan, and the trials in the judge's input. | Import `mcp`, `gateway`, `relay`, `relaywire`, `unconfined` or `confine`. Decide a verdict. |
| `internal/unconfined` | Implements the live and replay collection interface. It holds the unconfined launcher, the environment built from nothing, homes, budgets with the relay's interval extension and the ceiling, the real-home guard and the known-fast control. | Import `golang.org/x/sys`. Read the real store's contents. |
| `cmd/pql` | `judge` (standard input to standard output, the contract's form), `create`, `grade`, `anchor`, `delete-recording`. | |
| `cmd/pql-relay` | The relay's own executable, installed beside `pql` and started by it for each live or replay grade. It alone links `net/http`, `crypto/tls` and `crypto/x509`, so `pql`, which the confinement runs as its launcher, stays free of them (phase 5 plan, LKD15). | Run without `pql`, write files, or decide anything. |

Three rules hold the shape together:

1. **The grade command calls the judge through the same bytes-in, bytes-out function the `judge` subcommand exposes.** For every record the judge decides, the exit code, the scorecard and the stored record are all read from that one output document. The engine's own exit codes, for a run that ends before a record reaches the judge or a record the judge rejects, are those of the collection specification's closed table (its QE14 and QE16). There is no second place where a verdict is decided.
2. **The judge owns its own JSON reading and writing.** Go's standard decoder does not report repeated keys, does not keep a number's written form, and has no depth limit of the kind the contract sets. The judge has a small strict reader for the contract's input rules and a writer for its exact output form. Number comparison is exact decimal, as the rulebook requires, with no floating-point step.
3. **Every closed list in the rulebook is a Go type with named constants,** so the `exhaustive` check in the gate flags a `switch` that misses one.

Cobra (`github.com/spf13/cobra`) is the approved command framework, under `cmd/` only. Everything else is kept to the standard library unless the collection specification shows a need. The gate runs with the network off, so every dependency is a deliberate, reviewed addition.

## 5. Phases

Items in each phase are numbered and cited as "phase.item": 0.2 is the second item of phase 0. The slices in the tables of phases 3 and 7 are cited by their letters. Phase numbers from 5 on changed on 2026-12-02, when live and replay grading became phase 5: the steering phases that were 5 to 7 are now 6 to 8.

### Phase 0: foundation

**Status:** done. The last of its items to land, 0.2, came with the pull request that added `docs/requirements.md`. The `cases` check became required on `main` once the judge's pull request turned it green, as 0.4 says.

1. This repository, local first: licence, the published specification, this plan.
2. The requirements this engine answers are brought across from the predecessor project, edited for this repository, so that the requirement and acceptance-example numbers the rulebook cites can be read here. They are in [`docs/requirements.md`](../requirements.md).
3. The Go gate, a script that runs the published cases against the built judge, and a scan for secrets and personal paths. One CI workflow runs all three on every pull request.
4. Changes land by pull request only. A ruleset on `main` requires a pull request, the `gate` and `scan` checks, and an up-to-date branch; the `cases` check becomes required when the judge turns it green.

**Done when:** the repository is published; the `gate` and `scan` checks are green and required on `main`; the `cases` check is red only because the judge is not built; and the requirements can be read in this repository.

### Phase 1: the judge

**Status:** done, with the pull request that added `internal/judge`. The judge gave no wrong output on any case, published or private, so part 1 of the milestone holds. No catalogued mistake survives CI, and the reviews left no open blocker. No input was found on which the judge is wrong while the specification is clear, so no new private case was added, and none on which the specification is unclear.

1. Built by a coding agent from a written brief, given only the published specification. The brief says to implement the rules for every input the schemas allow, not only for the cases given, and to write tests of the rules themselves.
2. CI runs the build's own tests and all 383 published cases.
3. Scored privately against every case, published and private. The bar: zero wrong outputs.
4. Measured privately against the catalogue of seeded mistakes. The bar: no catalogued mistake survives CI. A survivor is fed back to the builder as the rule id whose tests are missing, never as the private input that would catch it.
5. Reviewed twice by reviewers who did not build it, one reading the code against the rulebook and one judging whether the tests prove the rules, and once by a different model.
6. Any input found on which the judge is wrong and the specification is clear becomes a new private case. Any input on which the specification is unclear goes to the owner, because settling it may mean a version 1.1.

**Done when:** part 1 of the milestone holds, no catalogued mistake survives CI, and the reviews have no open blocker.

### Phase 2: the conformance collection specification

**Status:** done on 2026-11-24, with the pull request that removed the spike's code. The spike passed for macOS 27.0.1 and 27.2, and Linux is stated as unsupported. The owner ratified the specification, sealed as `docs/specs/conformance-collection-1.0/` (`docs/specs/conformance-collection-1.0-seal.md`), with a synthetic subject of 54 forms recorded on macOS, a public corpus of 152 cases, and a private half kept outside the repository. A reader on a different model derived every case from the text alone and agreed with the corpus, and the reviews left no open blocker.

1. A short spike first, in week 1: can the engine verify, on macOS and on Linux, that a child process made no network request? Answered in `docs/spikes/2026-11-28-confinement.md`: on macOS, with `sandbox-exec`; version 1.0 supports macOS only, and Linux is stated as unsupported. The requirements say a check is not measured when this cannot be verified, so without a mechanism every offline grade would be not-measured.
2. The specification of the conformance items in §3, written by the plan's author with the owner's decisions, in the same form as the judge specification: stable rule ids, closed lists, worked cases.
3. A synthetic subject: a small CLI kept in this repository's test data, in a known-good form and in forms each carrying one seeded defect.
4. A collection corpus built on it, two-sided as the requirements demand: every not-measured case has a repaired twin that grades green, the known-good subject grades green, and each seeded defect grades red on the named check.
5. Reviewed by a standards reviewer and by a different model, then ratified by the owner and sealed as `docs/specs/conformance-collection-1.0/`.

**Done when:** the network spike is answered, the specification is sealed, and the synthetic subject and its corpus exist and are reviewed.

### Phase 3: the grade command

**Status:** done on 2026-11-29, with the pull request that closed the grade plan (`docs/plans/2026-11-24-2115-feat-grade-command-plan.md`, its PR18). Every case of the public corpus of 152 passes through `grade`: the scripted cases in continuous integration on Linux, and the three real-verifier cases on macOS 27.2 (build 26B123). The known-good synthetic subject is green and exits zero. An agent that did not build the engine scored the private half: all 72 cases gave the right record, and every catalogued mistake it evaluated was caught. The owner waived two mistakes, QO1 and QS7, by id. macOS 27.0.1 is unverified for phase 3, as the grade plan's GKD9 allows, and the owner accepted that on 2026-11-29. The reviews left no open blocker.

Built in slices. Each slice lands with its corpus cases passing through the real `grade` command, and each is a separate pull request.

| Slice | Delivers | Proved by (requirements' acceptance examples) |
|---|---|---|
| a | Subject file, `create`, placeholders | AE20 |
| b | Command discovery and generated probes on the synthetic subject | AE8, AE27, AE30 |
| c | Authored checks, ordered runbooks, time budgets, computed expected values | AE22, AE23 |
| d | Safety classes and the no-network check | AE9, AE24 |
| e | The store; saving, comparing and re-anchoring a baseline | AE16 to AE19, AE31, AE33 |
| f | The scorecard, and agreement of exit code, scorecard and stored record | AE21 |

Its test entry is the specification's scripted verifier and host (QT1 to QT6): continuous integration on Linux runs every scripted corpus case through `grade` against the recorded behaviour. The real verifier is proved by local runs on a macOS version the specification names, each stated in its pull request as `AGENTS.md` requires; the corpus's real-verifier cases run there. Phase 3 also repeats the spike's demonstration that each self-test mode is necessary: granting only that mode's operation makes it fail.

**Done when:** every collection-corpus case passes through `grade` (the scripted cases in continuous integration, the real-verifier cases on a local macOS run), and the known-good synthetic subject is green and exits zero.

### Phase 4: the first real conformance grade

**Status:** done, with the pull request that closed the phase 4 plan (`docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md`, its PR-close). Its start conditions were met on 2026-12-01: collection specification 1.1 was ratified and sealed with pull request #40, and the promotion naming macOS 27.2 (build 26B123, arm64) merged with #42. The real CLI was graded offline in the default scope on that named release. Every dimension in scope is green, an expected failure on a marked known defect of the CLI, or N/A by the subject's declared facts; no dimension was left unreachable. `pql anchor` accepted the baseline, and the grade that confirmed it reads not regressed. No red was the engine's mistake, so no engine-fix pull request was needed. Three findings about the specification are published in `docs/specs/conformance-collection-1.1-findings.md`. The CLI's own defects are recorded privately, outside this repository.

The phase 4 plan extended this phase with authored checks and a baseline attempt. Its scope:

1. One real printed CLI, chosen by the owner. Its subject file, seed, computations and every record of its runs stay outside this repository.
2. Graded offline in the default scope, under one standing set of limits: no network, no API key, no access to the owner's real store, and grades only on a named release.
3. A generated-only grade first. Every red, gap and green is checked by hand: is a red a real defect in the CLI, or a mistake in the subject file, the engine or the specification? Every not-measured reason's next action is followed: does it turn into a measurement?
4. The seed and its expected values are reviewed blind, by an agent that wrote neither, before any authored check relies on them.
5. Authored checks on every dimension that is not excluded, that the subject can be exercised on offline, and whose route in `credit-and-routes.md` §2 names an authored check (on `side-effect-integrity` and `pii-secret-hygiene`, which only a probe credits, an authored check is optional), and control copies that show each crediting authored check can fail and, where it depends on stored rows, that it depends on them.
6. `pql anchor`, tried after the hand-checks.
7. What the real subject shows the specification got wrong is recorded as findings in a public note that never names the subject. A fix that changes a verdict is a new specification version, not an edit. Defects of the CLI itself stay private.

**Starts when** collection specification 1.1, which grades on any macOS release whose confinement passes its proof and records each grade's standing, has been ratified and sealed, and the first promotion naming macOS 27.2 has merged. A baseline anchored before then would store the standing flagged for good (`docs/plans/2026-11-29-1703-feat-collection-1-1-release-gate-plan.md`).

**Done when:** the real CLI has a conformance scorecard with generated and authored checks; at least one dimension is judged green or red from generated checks alone; no red has been shown to be the engine's mistake; every red, gap and green has been checked by hand; every not-measured reason's next action has been followed; the blind oracle review passed before any authored check relied on its values; every crediting authored check passed its controls or carries a recorded disposition; `pql anchor` has run, with a confirmed baseline, or a refusal or an unconfirmed baseline recorded; the findings note is merged; and the owner has the private grade summary and the upstream defect drafts.

### Phase 5: live and replay grading

**Status:** done on 2026-12-08, with the pull request that closed the phase 5 plan (`docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`, its PR2); its requirements are R43 to R100 and AE37 to AE60. Collection specification 1.2 was ratified and sealed with #52 (`docs/specs/conformance-collection-1.2-seal.md`), after the launcher evidence passed on macOS. The 176 offline cases carried from 1.1 pass under 1.2 with their judge input and outcomes unchanged, and the 519 live and replay cases cover every new rule on Linux CI.

- **The private half.** An agent that did not build the engine scored the merged build against the 59 seeded mistakes: 57 caught, none survived, and 2 not placeable, because the engine has no data path that either mistake could break. The owner accepted those 2 as not placeable. The scoring ran the private cases through the engine for the first time, not only through the judge, and the engine disagreed with the expected records of seven groups of cases. In every one the engine followed 1.2 and the expected record was wrong. The private half was corrected with the owner's approval, and `docs/specs/conformance-collection-1.2-errata.md` gives its old and new digests. All its cases now pass through the engine.
- **The real CLI.** The owner's chosen CLI and its MCP server were graded live, in three rounds of approved runs, 391 calls in all. The first two rounds' reds were mistakes in the subject file, not in the engine or the CLI, except one: the CLI's incremental sync sends a request the API rejects, a defect recorded privately with a draft report for the owner. In the last round 185 checks held, none failed, and each of the four behaviours (response handling, sync, MCP and auth and errors) had a qualifying check held in both the live grade and its replay. A dispatched agent that read only the fields each check names, with the owner's leave, checked every green crediting check whose expected value reads exchanges against its recording, and all agreed.
- **No anchor.** `pql anchor` refused both the live and the replay grade as PROVISIONAL, `gaps`. Three read commands of the CLI have no truthful bounded live run, and 1.2 has no truthful way to declare a command that must not run live (finding FL-2). The replay also diverges where a masked cookie value stands in a JSON number (FL-1). The owner ruled that the phase closes without a live or replay baseline.
- **Parity.** The predecessor's live checks were reconciled against 1.2, outside this repository: of 51 units, 44 map to a rule of 1.2 and 7 to a stated exclusion. Two smaller defect classes within mapped units remain uncaught: a check on aggregate totals, and a write-shaped command declared read-only. The owner confirmed the reconciliation.
- **The MCP opening.** A check after the grade found that the engine named the `_meta` members of MCP revision `2026-07-28` differently from the published revision. The engine now sends both sets, so the sealed corpus is unchanged (errata E-2).
- **Findings.** Six findings about 1.2 are published in `docs/specs/conformance-collection-1.2-findings.md`. The CLI's own defects are recorded privately, outside this repository.

1. Two opt-in grade modes, live and replay, beside the offline default (R43). A live grade runs the real CLI and its MCP server against their real API through a relay inside `pql`, with no sandbox, in fresh homes, after the owner approves the exact stated plan; a replay grade re-runs the checks against a recording of a live grade's exchanges.
2. Specified as conformance collection specification 1.2, which replaces 1.1 in the binary; the 1.1 corpus is migrated to 1.2 by script with its judge input and outcomes unchanged. 1.2 gets a different-model review, the owner's ratification and a seal, like 1.0 and 1.1.
3. A fake API, a synthetic live subject and a corpus that cover every new rule, runnable on Linux CI; the relay, recording sets, the MCP client and the unconfined source (§4).
4. The launcher evidence of R95 on macOS before the seal, and a round of the private half (R98).
5. The real CLI graded live and anchored, its recording replayed and anchored, and the live anchor confirmed by a second approved live grade.

**Starts when** phase 4 is done. Met on 2026-12-01.

**Dates:** done by 2027-01-30; warning date 2027-01-23; stop date 2027-02-13. Steering's three phases took 46 days in the earlier schedule, so steering must start by 2027-01-30 to keep two weeks of slack before the deadline and by 2027-02-13 to finish at all.

**Done when:** collection specification 1.2 is ratified and sealed with its launcher evidence; the 1.1 corpus passes under 1.2 with its judge input and outcomes unchanged; the synthetic subject covers every new rule in the corpus on Linux CI; and the real CLI has an owner-approved live grade covering its network commands and MCP tools, anchored, and a replay grade from its recording.

### Phase 6: the steering collection specification

**Status:** done on 2026-12-16, with the pull request that closed the [phase 6 plan](2026-12-11-1225-feat-steering-collection-spec-plan.md) (its PR3). On 2026-12-12 phase 7's slices g, h and j moved here, so phase 6 builds the scripted steering pipeline through the grade command. Phase 7 keeps slice k, and slice i is dropped for steering 1.0. Its groundwork merged with #63 and a follow-up, #64; the paid probe's record and its reader of the session report merged with #65. On 2026-12-16 the owner ratified steering collection 1.0 and conformance collection 1.3, and both were sealed with #68 (`docs/specs/steering-collection-1.0-seal.md`, `docs/specs/conformance-collection-1.3-seal.md`), after the launcher evidence passed on macOS 27.2. #68 also built the scripted agent and slices g, h and j: every phase-6 case of the steering corpus passes through the test entry on Linux CI and on macOS.

An agent that did not build the engine scored the private half against the merged build. The first round, on `32832ac2`, found three engine faults in the disclosures and prompt lines of runs whose judge does not run, a fault in the corpus harness's seeding of trial costs, a seeded mistake no test caught (the subject server stopping after LS25's lifetime window closed), and expected records in the private half that the text does not produce. #71 fixed the seeder, #72 added the LS25 test, #73 fixed a race in a relay test helper that the reruns exposed, #74 fixed the disclosures and prompt lines, and #75 made an earlier pool's `judged` follow LS10 in every run. The owner approved the corrections to the private half, recorded in `docs/specs/steering-collection-1.0-errata.md` with its digests. The cases' final round, on #75's head `1d5e75fc` (merged as `094a1a93`), gave the expected result for all 47 private cases. The catalogue's final round ran on `e227191c`, with M23 and M24 checked again on `1d5e75fc`, and accounts for all 73 catalogued mistakes. 66 were caught and none survived. M17 (its forwarded-set variant) was not run again; its first-round result, caught, stands. No private case can score M42, and the owner accepted it by id. M66 to M70 need the live driver, and the owner deferred them by id to phase 7. The reviews left no open blocker.

1. The steering items in §3, specified in the same form and reviewed the same way, with the owner's decisions on the harness, the model, the credentials and the unit of cost. A paid probe of the harness came first, run on 2026-12-12 within a count and cost the owner approved (`docs/spikes/2026-12-12-steering-probe.md`).
2. A minimal conformance collection specification 1.3 that lets live mode accept the scopes that include steering, with the amendments to R43 and R62.
3. A scripted agent behind the same interface as the live one, reachable only through a test entry to the grade command that released builds reject.
4. These slices, run end to end through the grade command with the scripted agent:

   | Slice | Delivers | Proved by |
   |---|---|---|
   | g | Prompts in the subject file, the framing, the scripted agent and the test entry | AE11, AE35 |
   | h | Trials, declared counts, replacement, storage and pooling by condition | AE12 to AE14, AE29, AE36 |
   | j | Cost statement, approval and the budget cap | AE10, AE25 |

5. A steering collection corpus run through that entry: the prompt sent is the authored prompt plus the framing and nothing else; scripted trial sequences reach each of the rulebook's results; errored trials are replaced; pools change when a condition changes.
6. Ratified by the owner and sealed as `docs/specs/steering-collection-1.0/`, together with conformance 1.3.

**Done when:** both specifications are sealed, the scripted agent exists behind the agent interface, slices g, h and j pass every steering-corpus case that the scripted agent can reach through the test entry, and a released build rejects that entry.

### Phase 7: steering in the grade command

**Status:** done on 2026-12-20, with the pull request that closed the [phase 7 plan](2026-12-16-2219-feat-live-claude-code-driver-plan.md) (its PR6). Slices g, h and j moved to phase 6 on 2026-12-12. Slice i, the two-arm comparison (AE15), is dropped for steering 1.0: its harness reports no sampling settings, so a live compare can only read not-measured, and steering 1.0 refuses a live compare scope.

The driver merged in five pull requests: #77 (the copy of the installed Claude Code and the compatibility check, `docs/spikes/2026-12-17-claude-code-compatibility.md`), #78 (the trial loop), #79 (the live driver, its credential masking and the corpus runner), with fixes #80 and #81, #82 (the special-subject cases and live steering in released builds) and #84 (the smoke criteria, the smoke API and an independent comparison script). #83 added the advisory `race` job. Errata E-3 to E-25 of `docs/specs/steering-collection-1.0-errata.md` record the owner's readings made while building it. All 64 driver cases and every phase 6 case pass in CI. A plan-only run of the released build at `76fe091d` on macOS 27.2 (build 26B123), with the credential variables unset, exited 6 and stated Claude Code 2.1.353, the version installed then (the smoke runs used the checked 2.1.351 bundle), cap 0, worst case 121.38 and `subject_calls_max` 44 (output SHA-256 `755e2203…a906`). An agent that did not build the driver scored the private half at `76fe091d`: its digest `e5591464…f737` matched, all 47 private cases gave the expected result (41 steering and 6 conformance 1.3), and M66 to M70 were all caught, with no survivor.

Both smoke runs ran once each on 2026-12-20, from `dabf58d2`, with Claude Code 2.1.351, and compared clean (`docs/spikes/2026-12-20-steering-smoke-results.md`). The synthetic subject's run made 32 trials, 16 counted in each pool, at a reported cost of 0.12, with steering green. The owner's chosen subject's run made 16 counted trials at a reported cost of 2.93, with steering red: in 14 trials the agent's first call was refused at the gateway because the run did not forward it. Neither run errored a trial, failed a launch or reached an LS16 limit. Together they used 48 of the 63 approved trials, under a cap of 15 each.

Phase 7 also scores the five catalogued mistakes of the steering private half that need the live driver, M66 to M70, once the driver merges. The stated plan's `claude_code` member is `null` until the driver fills in the Claude Code version; LS36's `claude_code_other` disclosure compares trial versions with it, so the driver must set it. Until then the engine compares them with an empty version and, under Claude Code, would raise the disclosure whenever a prompt's current pool holds a trial that records a version, where the oracle skips the disclosure while the member is `null`.

| Slice | Delivers | Proved by |
|---|---|---|
| k | The live harness behind the agent interface: the Claude Code driver and its transcript parser | the corpus cases sealed in phase 6 that need the driver, and a counted, capped smoke run, its count and cost approved by the owner first |

**Done when:** every steering-corpus case passes through the test entry, including the cases that need the Claude Code driver, and the live harness has completed its counted, capped smoke run.

### Phase 8: the first real steering grade

**Status:** done on 2026-12-22, with the pull request that closed the [phase 8 plan](2026-12-21-1429-feat-first-real-steering-grade-plan.md) (its PR2), and with it the milestone. #88 added the comparison, reader extract and private text scan scripts. The owner approved five prompts, their sets and every paid run within $50. The real CLI was graded in both scopes from one released build at `4599aee8` with Claude Code 2.1.354 on macOS 27.2 (build 26B123) (`docs/spikes/2026-12-22-steering-grade-results.md`). Offline in the default scope it exited 3, with all 82 checks paired by check id with phase 4's grade and none changed. The steering grade ran 200 trials, all counted, none errored, at a charged cost of $31.57, and exited 1: four prompts green and one red. The red prompt's not-held trials ended at LS16's per-trial dollar limit; the owner ruled that no harness evidence was missed. A reader that built neither the driver nor the prompts read a sample of 15 trials and agreed with the record on every one, and the owner read one trial per prompt. No engine defect was found.

1. The same real CLI, with prompts the owner has read.
2. The planned trial count and expected cost are stated and the owner approves them before the first live trial. No run in this plan spends on a model without the owner's approval of that run's count and cost.
3. A sample of trials is read by hand: did the agent make the call the record says, and is each errored trial the harness's failure?

**Done when:** part 2 of the milestone holds in both scopes; the owner approved the planned count and cost before the first live trial; and a sample of trials has been read by hand.

### After the milestone, outside this plan

An operator agent grading an unseen CLI from the documentation alone; a third family; moving the real fleet.

## 6. Schedule

These are estimates. The trial showed that a build takes hours and a specification takes days, so the dates are driven by the two collection specifications and the two real grades.

| By | Reached |
|---|---|
| 2026-11-28 | Phase 0 done. Judge built and scored. Network spike answered. |
| 2026-12-05 | Phase 1 done: milestone part 1. |
| 2026-12-19 | Phase 2 done. Reached on 2026-11-24. |
| 2027-01-16 | Phase 3 done. Reached on 2026-11-29. |
| | Collection specification 1.1 sealed and macOS 27.2 promoted to the named list; phase 4 waits for both. Reached on 2026-12-01. |
| 2027-01-23 | **Halfway check**, on phase 5's warning date (it was 2027-01-25 and its earlier test, phase 3 done and a first real conformance grade, was met on 2026-12-01). On course if phase 5 is done, which it was on 2026-12-08. Otherwise the owner is told that steering's start is at risk and is offered the cut list, in this order: the replay CI lane, the MCP `bounding` check, and the replay divergence control (R85). |
| 2027-01-30 | Phase 4 done. Reached on 2026-12-01 with the phase 4 closing pull request. |
| 2027-01-30 | Phase 5 done: live and replay grading. Reached on 2026-12-08 with the phase 5 closing pull request. |
| 2027-02-13 | Phase 5's stop date: if it is not done, the owner rules on its scope (the plan's LKD20); nothing closes by default. Phase 6 done: steering 1.0 and conformance 1.3 sealed, and the scripted steering pipeline (slices g, h and j) running through the grade command. Reached on 2026-12-16 with the phase 6 closing pull request. |
| 2027-03-06 | Phase 7 done: the Claude Code driver (slice k) and its approved smoke run. Reached on 2026-12-20 with the phase 7 closing pull request. |
| 2027-03-17 | Phase 8 done: the milestone. Done on 2026-12-22 with the phase 8 closing pull request. |
| 2027-03-31 | Deadline. Two weeks of slack. |

## 7. Risks

| Risk | What happens | Response |
|---|---|---|
| The no-network check cannot be made on one system | Offline grades there are all not-measured | Spike in week 1. If only one system works, the milestone is reached on that system and the other is stated as unsupported. |
| The collection specification is wrong in ways only a real CLI shows | Phase 4 turns into specification work | Phase 4 has two weeks. The real subject is looked at during phase 2, read-only, to find surprises early. |
| A real subject exposes a gap in judge 1.0 | A version 1.1, a re-seal, and every case re-derived where it changes | Version policy already written. Settle with the owner the same day; do not work around it in the engine. |
| The collection build is weaker than the judge build, because its corpus is new | Wrong evidence that the judge then grades faithfully | The corpus and synthetic subject are finished and reviewed before any collection code is written. |
| `sandbox-exec` is deprecated | A later macOS may drop it or reject the profile, and every grade there is not measured | Version 1.0 named the versions that passed, macOS 27.0.1 and 27.2; macOS 26.7.2 already rejects the profile. Version 1.1 grades on any release where the confinement passes its proof before any check, so a release that rejects the profile is reported with that cause, never measured; a release joins the named list by a promotion, not a new specification. |
| Private cases leak into builds through repeated feedback | The private half stops being an independent check | Feedback names a rule id only. New private cases are added from review findings, so the set grows. |
| Live steering costs more than expected | The owner declines the run, or the cap stops it short and the dimension is not-measured | The rulebook's minimum trial count and the number of prompts fix the cost in advance. It is put to the owner in phase 6, before anything is built around it. |
| A harness failure is scored as the agent's failure, or the reverse | A steering verdict that is wrong in either direction | The distinction is specified in phase 6 with cases for each, and a sample of live trials is read by hand in phase 8. |
| Steering starts late because live and replay grading overruns | The two weeks of slack are spent before phase 6 | The halfway check on phase 5's warning date, 2027-01-23, with the cut list in §6. At the stop date, 2027-02-13, the owner rules on phase 5's scope. |
| Same-model reviews agree and are wrong | A defect ships that every check passed | Every specification and every phase gets one different-model review. |

## 8. Decisions for the owner

Settled on 2026-11-21: the repository, its licence, where specifications live, the milestone and its deadline, and the command name `pql`.

Still to come, each put with a recommendation at the phase named:

1. Phase 2: which real CLI is the subject of phases 4, 5 and 8. Settled on 2026-11-21; it is kept out of this repository.
2. Phase 2: the subject file's format. Settled: strict JSON, one file.
3. Phase 2: how a computed expected value is supplied, and with it whether the engine must be a single binary with no other runtime. Settled: any executable, run under its own confinement, and `pql` stays one binary.
4. Phase 6: the harness that drives the agent under test, the model, and who supplies credentials.
5. Phase 6: the unit cost is stated in, and the budget for the first live run.
6. After the milestone: whether the engine also ships as a Claude Code plugin.
