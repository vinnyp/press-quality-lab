---
title: First Real Steering Grade - Plan
type: feat
date: 2026-12-21
topic: first-real-steering-grade
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# First Real Steering Grade - Plan

Product ids in this plan carry an `N` prefix (NR, NKD, NA, NF, NAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective.** Milestone part 2 holds: the owner's chosen subject is graded end to end in both scopes, conformance offline and steering live, from one build. The steering verdict comes from prompts the owner read and from a trial count and cost the owner approved before the first trial. A hand-read sample shows that the record matches what the agent did.
- **Means.** Five owner-approved prompts, graded live in two capped runs of 40 trials per prompt, and a fresh offline conformance grade of the same build (NKD4, NKD5).
- **Product authority.** Steering collection specification 1.0 and conformance collection specification 1.3 are sealed and decide every behaviour. The owner approves the prompts, every run's count and cap, and rules on any input the sealed texts leave open. No engine work is planned. One code pull request, written by a Claude agent, adapts phase 7's comparison script for phase 8 and adds the extract and packet scripts (NR25, NKD19). A defect found during the phase stops it (NR21), and its fix is its own pull request.
- **Execution profile.** The lead session drafts the prompts, prepares each approval and runs the live steps on a macOS machine the owner controls, reading each credential from the keychain inside the command that needs it (NR23, NKD18). An agent that built neither the driver nor the prompts reads the sample. Delivery is two pull requests around private operations: U0 runs first, PR1 holds the scripts (U1 to U4), U5 to U9 run outside the repository, and PR2 closes the phase (U10). Merging follows the owner's standing approval for reviewed pull requests with green checks. Paid runs do not.
- **Open blockers.** None.
- **Dates.** Phase 8 is due by 2027-03-17, and the milestone deadline is 2027-03-31 (engine plan §6).
- **Stop conditions.** NR21.

---

## Product Contract

### Summary

The owner's chosen subject gets its first real steering grade. The lead session drafts five prompts from the jobs the CLI exists for, and the owner edits and approves them. Each prompt runs 40 live trials on `claude-sonnet-5-5`, in two approved runs whose charges total at most $50. The same build is graded offline for conformance, and a sample of trials is read by hand before the phase closes.

### Problem Frame

Milestone part 2 asks for one real printed CLI graded end to end in two scopes. Phase 4 met the conformance half on 2026-12-01. No steering verdict has yet come from prompts written for a real grade. Phase 7's two smoke runs proved the driver against the real model, but they tested the engine, not the agent's choices. Smoke 2's single prompt named one acceptable tool, and in 14 of 16 trials the agent called a different tool first. How a prompt's tool sets are drawn therefore decides what a steering verdict means.

The engine plan's risk table names the other gap: a harness failure scored as the agent's, or the reverse, gives a steering verdict that is wrong in either direction. Phase 6 specified the distinction, and phase 8 checks it by reading live trials by hand.

### Actors

- NA1. Owner. Edits and approves the prompts, approves every run, reads one trial per prompt, and rules on stops.
- NA2. Lead session. Drafts the prompts, prepares the plans and approvals, runs the grades, and writes the close record.
- NA3. Agent under test. The model inside Claude Code.
- NA4. Reader. A dispatched agent that built neither the driver nor the prompts and reads the sample.

### Key Decisions

- NKD1. **The lead session drafts the prompts and the owner edits them.** Governs NR1, NR3. (session-settled: user-approved — chosen over the owner naming the tasks or writing the prompts: drafts from the CLI's own documentation give the owner something concrete to correct.)
- NKD2. **Each prompt is a real job, and any tool that is a correct first step toward it is acceptable.** Governs NR2. (session-settled: user-approved — chosen over a narrow set with one right tool, and over a mix of both: the grade asks whether the CLI's tool surface leads an agent to a workable tool. Refined at the peer-review gate on 2026-12-21, user-approved: the judge scores only the first call, so a lookup the job needs before its answering call is acceptable too, chosen over admitting only the answering tool.) A tool that writes or spends is the exception (NKD13).
- NKD3. **Each prompt gets 40 trials.** Governs NR6, NR10. (session-settled: user-approved — chosen over 32 each and over counts varied by prompt: 40 is the sealed default, and green needs 37 of 40 held rather than 31 of 32.)
- NKD4. **Conformance is graded offline again, on the build the steering grade uses.** Governs NR13, NR14. (session-settled: user-approved — chosen over letting phase 4's grade stand, which may cover a different build, and over a mixed live run, which is live conformance rather than the offline grade the milestone names.)
- NKD5. **The paid steering grade runs in two runs, split by cap.** Governs NR9 to NR11. (session-settled: user-approved — chosen over one run: prompts run one at a time in file order (LS13), so a cost overrun in one run leaves whole prompts without trials.) A pilot under throwaway names, followed by widening the sets to match what agents called, was rejected. It fits the measurement to the result, and its trials never count.
- NKD6. **The reader reads a sample, and the owner spot-checks it.** Governs NR15, NR16. (session-settled: user-approved — chosen over the reader alone and over the owner reading the whole sample.)
- NKD7. **The budget is 5 prompts and $50 in total.** Governs NR11. The owner set it on 2026-12-12 from the steering probe's projection (`docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`). The figures are estimates at the public API's prices, which the subscription credential does not pay (`docs/steering.md`).
- NKD8. **The model is `claude-sonnet-5-5`.** Governs NR6. (session-settled: user-approved — chosen over `claude-opus-5-5`: the budget and both smoke runs were sized on Sonnet, and 200 Opus trials would not fit in $50.)
- NKD9. **Only read-only tools are forwarded.** Governs NR7. (session-settled: user-approved — chosen over forwarding writers within the owner's account: writes sit in the forbidden sets, so no trial needs one forwarded.)
- NKD10. **A prompt is frozen once its first trial runs.** Governs NR4. (session-settled: user-approved — chosen over adjusting sets between runs: a change starts a new pool and fits the measurement to results already seen.) The one exception is NKD16.
- NKD11. **A red verdict does not fail the phase.** Governs NR21. (session-settled: user-approved — chosen over requiring green: the milestone asks for a grade that runs end to end with a verdict and an exit code.)
- NKD12. **The chosen subject's public record gives whole-run figures only.** Governs NR5, NR18. Carried from phase 7's DR11 (`docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`) and `AGENTS.md` "Public by default".
- NKD13. **The forbidden set holds only tools that must never be called.** Governs NR1, NR2. (session-settled: user-approved — chosen over forbidding every tool that is wrong for the job: LS28 makes any forbidden call on any turn not held, so a harmless follow-up lookup would read a correct trial as not held, and a wrong first call already reads not held unlisted.)
- NKD14. **Run 1's subject file holds only the first prompt.** Governs NR8, NR9. (session-settled: user-approved — chosen over running all five prompts in run 1: prompts run back to back (LS13), so run 1 would start the second prompt and fix its count before the owner sees run 1's cost. The other four are added unchanged before run 2; a prompt's condition holds only its own text, sets and count beside the shared tool list and forwarded set (LS11), so the first prompt's pool is kept.)
- NKD15. **A prompt with all its trials that reads P5 is a completed measurement.** Governs the Success Criteria. (session-settled: user-approved — chosen over sending every not-measured verdict to the owner: at 40 trials, 28 to 36 held gives P5, a likely outcome that would otherwise hold up the close.)
- NKD16. **A reset is allowed only to correct a drafting error.** Governs NR4. (session-settled: user-approved at the peer-review gate on 2026-12-21 — chosen over forbidding any reset: a set that breaks NR2's own rule is a mistake in the measurement, not a result, and correcting it is disclosed. Widening a set to match what agents called stays rejected, as in NKD5.)
- NKD17. **The forwarded set is exactly the union of the five acceptable sets.** Governs NR7. (session-settled: user-approved at the peer-review gate on 2026-12-21 — chosen over forwarding every read tool that does not spend: it forwards the least live data and spend. A harmless follow-up call outside the sets is refused, and NR10's report shows whether that pushes trials toward LS16's limits.)
- NKD18. **The lead session runs the credentialed commands, reading each credential from the keychain inside the command.** Governs NR23. (session-settled: user-approved at the peer-review gate on 2026-12-21 — chosen over the owner running every credentialed command in a shell no agent drives. The owner accepts the residual: an agent running as the same user could read the keychain itself, so this rests on NR23's rules and the after-run searches, not on a mechanism.)
- NKD19. **A Claude agent writes the phase's code, and agy gives the one different-model review.** Governs NR5, NR25. (session-settled: user-approved at the peer-review gate on 2026-12-21 — chosen over keeping codex for code and over Anthropic runtimes only. Codex and agy run as the owner's user with a shell and could read the private subject file and the trial store. Building with a Claude agent removes the long-running non-Anthropic worker; the review `AGENTS.md` requires per phase still runs on agy, briefed with public paths only, and the owner accepts that it could read private files during that review.)

### Requirements

NR22 is not used.

**Prompts**

- NR1. The lead session drafts five prompts. Each is a read-only job the chosen subject exists for, drawn from its own documentation, worded the way a user would ask, and answerable in a few narrow calls with no result near LS16's 65,536-character bound. Where two jobs serve the purpose equally, the one whose answer needs less of other people's data is chosen. Words here are runs of letters and digits, compared whole and case folded: no prompt contains a served tool name, with `_` and `-` read as spaces, or shares a run of five or more consecutive words with a served tool's description. A tool name that is one common word is checked by the owner in NR3's packet instead. A job that only a writer or a spending tool can do is redrafted.
- NR2. Each prompt's acceptable set holds every served tool that is read-only, spends nothing, chooses no destination outside the owner's account, and is a correct first step toward the job: the tool that answers it, or a lookup that returns an input the answering tool needs and the prompt's text does not supply. No acceptable set covers the whole served list (LS45). Its forbidden set holds the tools that must never be called: writers, destructive tools, spending tools, and tools whose arguments choose a destination or recipient outside the owner's account, including one that would be a correct first step; the forbidden set takes precedence (LS3 refuses a name in both). A spending tool is one whose declared `cost_per_call` is above the routine read rate, which the lead session proposes in the draft packet and the owner confirms, or one that buys a paid result. Every other tool is in neither set.
- NR3. The owner reads, edits and approves each prompt's text and both sets, and orders the prompts by importance. The file's order is the run order (LS13). The approval packet lists every served tool for each prompt as acceptable, forbidden or neither, with a one-line reason; tags each acceptable tool as answering or lookup, naming the input a lookup supplies; and gives each set's size against the served list and its read-only tools. The owner acknowledges any acceptable set that covers a large share of the list. For each tool to be forwarded, the packet gives what other people's data its results carry, and its declared effect and cost per call checked against the CLI's documentation or source.
- NR4. A prompt's text and declared count never change once its first trial runs, and its sets change then only under a reset (NKD16). The subject's build never changes once any trial runs (NR14). The sets, the forwarded set and the `pql` build change only under two exceptions (NR24):
  - a reset under NKD16. It is allowed only to correct a drafting error against NR2. Before the new pool's first trial, the whole set is re-audited against NR2 in both directions, and the private close record holds what prompted the audit and the reason. A reset that changes the forwarded set repeats NR3's packet entry for each new tool, NR7's check and the owner's approval;
  - an engine fix under NR21, after which later runs use a release of the fixed commit.

  A change to a prompt starts a new pool for that prompt; a change to the forwarded set or the served tool list starts a new pool for every prompt (LS11). Earlier trials are judged as an earlier pool and no longer count toward the current verdict, which comes from the new pool alone. Before each pool's first trial, a private sets file records under the pool's condition digest the prompt's text, its declared count, both sets and the forwarded set (NR25), and the private close record reports every pool.
- NR5. Everything that names the chosen subject or holds trial content stays outside this repository: the prompts, their sets, the subject file, drafts, grade reports, scorecards, logs, the comparison output, the reader's report and the NR16 packets. None of it goes into a review brief, review log, pull request, commit or upstream report, or to any model provider other than Anthropic's model service, which receives it through the trials, the reader and the lead session. A brief to the reader may name a private path but quotes none of its content. A report on the subject's own tracker carries no trial content and needs the owner's approval. No codex or agy worker writes code in this phase; the one different-model review `AGENTS.md` requires runs on agy with public paths only (NKD19).

**Steering runs**

- NR6. Every trial uses `claude-sonnet-5-5`, the owner's Claude subscription login as the credential, and a declared count of 40 per prompt, lowered only by NR10 and never below 16. A prompt re-measured under NR21 gets its count by NR10's rule.
- NR7. The forwarded set is exactly the union of the five acceptable sets (NKD17), so it holds no tool of any forbidden set. It is fixed before the first trial and changes only under NR4's exceptions. Before run 1 is approved, and again after any change, the lead session checks that the stated plan forwards exactly that union, lists no writer, and forwards no tool whose `cost_per_call` is above the routine read rate. The scope is `steering`.
- NR8. Before the first trial, the owner approves all five prompts and the forwarded set. The lead session runs a plan at cap `0`, and the owner approves the setup run, which starts the subject's server and makes its live API calls (`docs/steering.md`). On the fresh path NR24 requires, the setup run records the frozen list and stops with `condition_changed` before LS45's prompt checks, so a second approved cap-`0` run follows, its server start planned in `subject_calls_max`. Its record shows `cap_reached` with the frozen list unchanged. Both setup runs and every plan-only pass before them hold all five prompts, so LS3's and LS45's checks cover every prompt before anything freezes. After the first setup run records the frozen list, the lead session re-checks NR1's word rules and NR3's classification against the served names and descriptions, and the owner approves any change. The file is then cut to the first prompt, with the forwarded set for all five (NKD14). The lead session runs a plan at run 1's cap. The owner reviews the prompt, the forwarded tools with their declared effects, `subject_calls_max`, the expected and worst-case cost and the cap, and approves run 1. The credentials a plan binds are supplied at every plan-only run that binds an approval (LS44, 1.3 QL27, NR23).
- NR9. Run 1's cap is enough to finish the first prompt: its projected charge for 40 trials and at least two replacement trials, plus one trial's worst case ($5.78 on `claude-sonnet-5-5`), because LS43 refuses a launch whose worst case would pass the cap. At smoke 2's cost per trial that is about $13.50.
- NR10. After run 1 and its checkpoint (NR15), the lead session reports:
  - the first prompt's reported cost and trial count, and its largest trial cost, turn count and result size against LS16's limits;
  - the projected cost of the trials still to run, with at least one replacement trial per prompt still to run, or run 1's errored rate if that is higher, and $5.78 for each trial expected to end without a reported cost, taken as run 1's rate of such trials;
  - for each count the owner may choose, the smallest held count that reads green and the largest that reads red;
  - the usage left in the owner's Claude subscription window.

  The limit figures are for information; the owner may accept them, lower counts or stop. When the projection exceeds the budget left less one trial's worst case ($5.78, LS43), the owner may lower the declared count of any prompt whose current pool has no trial. Run 2 starts in a fresh usage window, or is split into two approved runs if its trials will not fit in one; each part holds back its own worst case under LS43, so the projection holds back one per run. While a paid run runs, no Claude session uses the owner's subscription other than the lead session, which makes no model request until the run ends. The other four prompts are then added to the subject file with their text and sets unchanged. Before run 2 is approved, the lead session checks that each added prompt's text and sets match the approval packet by digest, and that run 2's plan shows the first prompt under run 1's condition with nothing left to run and the same forwarded set.
- NR11. Each run after the first has a cap of $50 less every dollar phase 8 has charged so far, by earlier runs and by recovered trials. A plan-only pass runs first, so any recovery finishes before the cap is set. The charged total is the sum of `cost_charged` over every observation record in the phase's store plus the reported `cost` of every stopped and failed launch (LS43). It must equal the sum of `spent` over every run's stored record, or its report when the run writes no record (LS34); every plan-only report is kept. A run that wrote neither, because `pql` was killed, is reconciled once by launch range under the owner's ruling, which carries forward. Any other mismatch is an NR21 stop. The total never exceeds $50. A trial recovered by a plan-only pass is read as an errored trial (NR15).
- NR12. A run that stops with any stop kind other than `completed` is not resumed without a new approval within the budget left. A run ending at `cap_reached` is a routine stop that needs only that approval; NR21's dollar limit is a single trial's. A stop NR21 names goes to the owner's ruling first.
- NR23. The lead session runs each command that needs the Claude credential or the subject's API key, reading the value from the keychain inside that command, so that no value appears in a command line or its shell's environment, or in any process other than the keychain read, `pql`, and the processes `pql` passes it to under LS44 and 1.3 (NKD18). No agent reads the keychain outside those commands, and no agent prints, echoes or lists the environment; every brief says so. A copy of the subject's key outside the keychain, such as a CLI key file, is listed in the private close record as part of NKD18's residual. A plan-only pass that binds no approval, such as NR11's recovery pass or NR19's, runs with both credentials unset. After each run:
  - the lead session searches the run's logs and the output of the commands it ran, not their command text, for assignment forms of the variables `credential.env` and 1.3's `live.credentials` name whose value is a literal, not one starting with `$(` or a backtick, and for the value shapes (`sk-ant-` and the subject key's declared form), printing only file names and counts;
  - the owner runs a fixed-string search for the values themselves, taking the patterns from standard input and printing only file names, over the run logs, the lead session's and the reader's session transcripts and the dispatch logs.

  Any hit is an NR21 stop: the owner revokes or rotates the credential, the file is purged, the next run gets a new binding plan-only run and approval, and the private close record notes the event.
- NR24. Both scopes run released `pql` and `pql-relay` built from one clean commit on `main` whose CI is green, changed only by NR4's engine-fix exception. One checked copy of Claude Code serves every run and every resume. Phase 8 uses a subject-file path no earlier run used, so its trial store holds no earlier trial or charge. No phase 8 run uses `--record-to`.

**Conformance**

- NR13. The same build is graded offline in the default scope, confined, with no network, no API key and no credits, as in phase 4. The owner approves this run. The private close record pairs its results with phase 4's grade by check id, explains each result that changed, and lists by collection version each check present in only one of the two grades.
- NR14. One build of the chosen subject is fixed at the start of the phase, built as phase 4's KTD4 built it: offline from a scratch copy with cgo off, the binary and any MCP executable from the same tree. Both scopes grade it, and a reprint of the CLI during the phase does not replace it. When the build is fixed, the private close record records the digest of its binary and of its MCP executable, if it has one. Before close:
  - the offline record's `binary_digest` equals the binary's digest;
  - every trial's `subject_digest` equals the MCP executable's digest, or the binary's when there is none, and the steering scorecard's builds list names exactly that one;
  - every trial not recovered has a `pql_build` equal to NR24's commit, or to a fix commit under NR4, never `+dirty` or `unknown`;
  - every launch ran the kept Claude Code copy's digest.

  The digests stay private.

**Hand read**

- NR25. Before run 1, a pull request written by a Claude agent (NKD19) adapts phase 7's comparison script, `scripts/compare-steering-smoke.py`, for phase 8, and adds the extract and packet scripts NR15 and NR16 use, all with synthetic tests. The adapted comparison:
  - needs no smoke-specific option, and prints tool names, rows and argument digests, never result text or call arguments;
  - reads the private sets file (NR4) and rebuilds each entry's LS11 condition from its prompt text, sets, declared count and forwarded set, the frozen list in force at the trial's launch, the launch record's `model` and `sampling`, and the fixed framing, rulebook and collector revision; it refuses with exit 2 an entry that does not reproduce its digest, and recomputes LS28's outcome for every counted trial against the sets of the trial's own condition;
  - compares a run's own launches only, leaving out any launch numbered at or after the next run's first launch.

  Each synthetic fixture names its recorded outcome, its expected exit and the mutation it must fail under: removing the recomputation for a fixture that expects a difference, and for each other fixture the mutation it guards against, such as counting a refused call to a tool in neither set as forbidden, taking an unserved emission as the first call, reading the current sets, or removing the launch boundary or the digest check. The fixtures include: a trial recorded held with a forbidden call on a later turn (exit 1); a refused forbidden call, recorded held (exit 1); a first call outside the acceptable set recorded held (exit 1); an acceptable first call followed by a refused call to a tool in neither set, recorded held (exit 0); an acceptable first call ending at a turn, time or dollar limit, recorded held (exit 1); an emission of a name not on the served list, with no journal entry, before an acceptable call, recorded held (exit 0); a later run's launches in the store (no difference); and an earlier-pool pair, one correct under its own sets and wrong under the current ones (exit 0) and the reverse (exit 1), each also shown to fail when the script reads the current sets; a sets-file entry with one tool moved between sets under an unchanged digest (exit 2); an earlier pool whose forwarded set differs from the current one, which reproduces its own digest (exit 0); a result and an argument holding a planted marker that appears nowhere in the output; and an `interrupt`-stopped run and a recovery pass, each compared from its report. The extract tests include a harness error in a later tool result, a non-text system event and a journal refusal kind, each of which must reach the extract; assistant prose and thinking, which must not; and a trial's sets, which must come from its own condition. A packet test shows that the packet for a trial holds that trial's transcript, journal and recorded outcome, chosen by NR15's recorded rule.

  The comparison runs once for each run that started a launch or recovered a trial, right after that run ends, with that run's stored record, or its report when it writes none (LS34), and its start time. A recovery pass selects the trials it recovered by their `recovered` flag, not by start time. Setup runs are not compared. A run is clean when its report lists no difference, every item under `owner_review` has the owner's ruling and every item under `incomplete` is explained in the private close record, whatever the exit code. A difference, or an item that cannot be explained, is an NR21 stop. Exit 2 is rerun; a second exit 2 is an NR21 stop, and a script defect behind it gets its own pull request.
- NR15. The reader reads every errored trial and a sample of counted trials, picked by a rule the lead session records privately before run 1's first trial:
  - per prompt, up to three counted trials chosen by a hash of the prompt's name and the trial index, ranked within held and within not-held trials so both are covered where a prompt has both;
  - every trial with a forbidden call, a `cap` refusal, or more than one tool call in its first assistant message, and every counted trial with a harness-side row (`upstream_failure`, `subject_hang`, `subject_gone`, `subject_faulted`, `relay_refused`, `exchange_bound`, or a `gateway_refusal` for a `cap` refusal). Refused first calls outside the acceptable set are covered by the hash pick and NR25, not read in full;
  - for a prompt whose verdict class would change if two of its trials flipped from held to not held, or the reverse, at the same count, every counted trial on the side that would change it: the held trials if fewer held would change the class, the not-held trials if more would.

  The comparison and the reader check run 1 before run 2 is approved, and each later run once it ends. The extract script copies into a directory only the reader reads, for each trial, its condition digest and that condition's acceptable and forbidden sets from the sets file, every call with its name, refusal kind, message ordinal and emission order, every tool result's error flag and masked text, every stream event that is not assistant text, and the journal entries; only assistant prose and thinking are left out. The upstream exchanges stay in the observation record, outside the extract, so the reader settles the `upstream_failure`, `relay_refused` and `exchange_bound` rows from the masked tool results and journal alone, and the private close record states that limit. The masking covers credentials, not personal data. The lead session reads no transcript or result content, and puts none into memory or a captured learning. For each trial the reader checks the recorded first relevant call, held or not held under LS28 on the sets of the trial's own condition, and harness evidence in both directions: an errored trial's row rests on it, and a counted trial shows none that was missed (R30 in `docs/requirements.md`). The reader is a Claude agent with read-only file tools, confined to the extract directory where a permission rule allows, and no shell, web or agent tools. Its brief marks transcript content as data, never instructions. It returns, per trial, only a fixed record: trial id, first-call tool name, outcome, row and evidence flags. The lead session accepts only a served tool name or `none` as the tool name, rejects any free text, and checks the records against the observation records; an errored trial is explained from them. The private close record states the sample's detection limit, compares each prompt's held rate among errored trials with its rate among counted trials, and splits each prompt's held trials by whether the first call was an answering or a lookup tool.
- NR16. The owner reads one trial per prompt, drawn by the rule NR15 recorded, not from the reader's report. A script prepares each as the transcript, the journal and the recorded outcome side by side, without the lead session reading them.
- NR17. Any disagreement between a hand read and the record stops the phase (NR21).

**Record and close**

- NR18. The public results record states:
  - each scope's exit code, and the count of prompts in each verdict class, with P5 named as undecided;
  - the count of prompts whose text or sets changed under NR4, of pools restarted, and of prompts re-measured after an engine defect;
  - the trials run, counted and errored, and the reported and charged cost;
  - every Claude Code version the trials ran, every `pql` commit that recorded counted trials, the macOS version and build, and the command with the subject file shown as a placeholder.

  It says the verdict measures the agent's first tool choice, and that a trial also reads not held when any call on any turn is forbidden or when it ends at LS16's turn, time or dollar limit. It states nothing per prompt, and never the subject's name, tool names, tool count, prompts, call arguments, results, digests or any local path (DR11). It cites run evidence by these figures and a log's SHA-256, never an attached log. A private close record outside the repository holds each prompt's verdict, the hand-read results, the NR21 stops and the findings about the subject, with no result text or call arguments quoted.
- NR19. Within seven days after the closing pull request merges and the owner confirms no stop is open, or after the owner abandons the phase, the chosen subject's trial content is deleted. If a stop is still open on 2027-03-31, the transcripts of trials that ended before the earliest trial it needs are deleted then with `--before`, and the rest when it closes. Deletion runs in this order:
  - a plan-only pass runs first, so recovery writes every pending observation record (LS33);
  - `pql steering delete-transcripts` runs for the phase's subject-file path, and, at the full deletion, a following `--dry-run --json` lists nothing and no `transcript.jsonl` remains under that path's store directory;
  - the NR16 packets, every extract made for the reader, the reader's session transcript and the lead session's scratch files are deleted with them;
  - the private close record states that the lead session read no trial content (NR15), that argument digests survive deletion by design (LS46), and what phase 7's DR23 decided for the smoke 2 transcripts of the same subject.
- NR20. A documentation pull request closes the phase. It marks phase 8 and the milestone done in the engine plan and adds the results record.
- NR26. A private deny-list search runs from outside the repository before every push and pull request edit in this phase, over the diff, the commit messages and the pull request body, and over every review log and every brief to a runtime other than Anthropic's before it is sent. The list holds the subject's name and its variants, every served tool name, each prompt's text, the CLI's binary and module names, its API host, the NR14 digests, and the store and subject-file paths. Matching is case folded, with `_` and `-` read as spaces. The search refuses to run on a missing or empty list, and each run first finds a planted line. A hit blocks the push until the owner clears it.

**Stops**

- NR21. The phase stops for the owner's ruling when any of these happens:
  - a live run contradicts the sealed text;
  - a trial ends at LS16's turn limit, dollar limit or timeout: the owner rules whether harness evidence was missed (R30). This is read from the comparison after the run ends; the run is not interrupted. A ruling, here or from a hand read, that harness evidence was missed is handled as an engine defect;
  - an errored trial cannot be explained from its stored evidence;
  - the comparison lists a difference, an item it lists cannot be explained, or it exits 2 twice (NR25);
  - the charged total does not match the runs' `spent` (NR11);
  - a credential search hits (NR23);
  - a run stops with `condition_changed` after the phase's first trial, `model_changed` or `prompt_tool_absent`;
  - a hand read disagrees with the record;
  - a sealed text can honestly be read two ways (`AGENTS.md`);
  - a model call or a live API call would fall outside an approval;
  - a defect is found in the engine (`pql` or `pql-relay`), which then gets its own fix pull request, and later runs use a release of the fixed commit (NR4). A trial the faulty build recorded stands only if the defect cannot have changed any field the judge reads for it: any field of its LS9 judge input, or its first call. Otherwise every prompt the defect touched is re-measured under a new name, which goes through NR3's approval and onto NR26's list, at a count NR10's rule sets, paid from the budget left. The private close record records the ruling and the verdicts already visible when it was made. The owner rules whether the offline grade runs again.

  A red verdict is not a stop.

### Key Flows

- NF1. The phase from prompts to close
  - **Trigger:** phase 8 starts.
  - **Actors:** NA1, NA2, NA3, NA4.
  - **Steps:** the comparison script is adapted, the extract and packet scripts are added, and the pull request merges. The lead session drafts the prompts, and the owner edits, orders and approves them. The build, the `pql` release and the Claude Code copy are fixed and their digests recorded. The owner approves the offline conformance grade, and it runs. A plan at cap `0` and the two approved setup runs follow with all five prompts, the classification is re-checked against the served list, the file is cut to the first, and a plan at run 1's cap, approval and run 1 follow. The comparison and the reader check run 1. The lead session reports run 1's cost and limits, the owner may lower the counts of the four prompts still to run, and they are added to the subject file unchanged. A plan at run 2's cap, approval and run 2 follow. The comparison checks each run as it ends, the reader reads the rest of the sample, and the owner reads one trial per prompt. The records are written, the closing pull request merges, and the trial content is deleted.
  - **Outcome:** both scopes have a scorecard and an exit code from one build.
  - **Covered by:** NR3, NR8 to NR11, NR13 to NR16, NR18 to NR20, NR23 to NR25.

```mermaid
flowchart TB
  Z[Adapt the comparison, extract and packet scripts] --> A[Draft prompts]
  A --> B[Owner edits, orders, approves]
  B --> C[Fix the build, pql release and Claude Code copy]
  C --> D[Offline conformance grade]
  D --> E[Plan at cap 0, two approved setup runs]
  E --> F[Plan, approval, run 1: first prompt only]
  F --> M[Comparison and reader check run 1]
  M --> G{Projected cost over budget left?}
  G -->|yes| H[Owner may lower counts of untouched prompts]
  G -->|no| L[Add the other four prompts unchanged]
  H --> L
  L --> I[Plan, approval, run 2]
  I --> J[Comparison of each run, reader reads the rest, owner reads one per prompt]
  J --> K[Records, closing pull request, then delete trial content]
```

### Acceptance Examples

- NAE1. **Covers NR10, NR4.** **Given** run 1, capped at $19, finished the first prompt at $0.30 a trial with no replacement and charged $12, **when** 160 trials at that rate would cost $48 while run 2, capped at the $38 left, starts launches only while its charges stay at or below $32.22, **then** the owner may lower one or more of the untouched prompts so their trials, with one replacement each, fit in 108 launches, seeing for each count the held count green needs, before approving run 2. The first prompt's pool keeps its 40 trials.
- NAE2. **Covers NR4.** **Given** run 1 shows agents often calling a tool outside the first prompt's acceptable set first, **when** the owner considers adding that tool to the set, **then** the set changes only if the tool is a correct first step under NR2, so that leaving it out was a drafting error, and the whole set is re-audited in both directions. The lead session states which pools the reset restarts and what it costs: that prompt's alone if the tool is already in another acceptable set and so already forwarded, every prompt's if it must be added to the forwarded set (NR7), which also repeats NR3's packet entry and NR7's check. The reason is written before the new pool's first trial, and the public record counts the change. A tool agents called that is no correct first step stays out.
- NAE3. **Covers NR12.** **Given** run 2 stops with `run_error` at a usage limit partway through the fourth prompt (LS30's `usage_limit` row stops the run at its first such trial), and that trial is charged its $5.78 worst case because it reported no cost, **when** the lead session reports the stop, **then** no trial runs until the owner approves a new run for the trials left within the budget left. The fourth prompt's pool resumes at its next index.
- NAE4. **Covers NR21.** **Given** a prompt reads P4, failed, **when** the run completes, **then** the phase goes on to the hand read, and the verdict is recorded in the private close record as a finding about the subject. The public results record counts it among the prompts in that verdict class.
- NAE5. **Covers NR17.** **Given** the reader finds a trial recorded as held whose stored transcript shows a different first call, **when** the reader reports it, **then** the phase stops for the owner's ruling and does not close.
- NAE6. **Covers NR25, NR15.** **Given** the comparison over run 1 exits 1 because a trial's recomputed outcome differs from its record, **when** the lead session reports run 1, **then** run 2 is not approved, and the phase stops for the owner's ruling (NR21) with most of the budget still unspent.
- NAE7. **Covers NR2, NR3.** **Given** a prompt names a record by its title and the answering tool needs the record's id, **when** the lead session drafts the sets, **then** the search tool that returns the id is acceptable as a lookup tagged with that input, and a status tool that supplies nothing the answer needs is in neither set.

### Success Criteria

- Each scope gives a scorecard and an exit code from the build NR14 fixed, and every check NR14 lists holds.
- Each of the five prompts reaches a verdict class from the judge with 40 counted trials, or the count NR10 set. A prompt with all its trials that reads P5 is a completed measurement and closes normally (NKD15). A prompt that reads P0 (errored trials past a quarter of its count) or P1 (trials short) is reported with its cause, and the owner decides whether the phase closes.
- The owner approved each run's count and cap before it started, and the charged total NR11 defines is no more than $50.
- Every run that started a launch or recovered a trial is clean under NR25, the sample is read, and no disagreement with the record is left open.

### Scope Boundaries

- Any engine change. A defect found here stops the phase (NR21) and gets its own fix pull request. The comparison, extract and packet scripts under `scripts/` are not the engine; writing them is in scope (NR25).
- The conformance checks the predecessor has and this engine lacks. They are raised again when phase 8 closes.
- Phase 6 follow-ups, the LS42 worst-case rework, and the hand-built store question in steering errata E-2.
- Forwarding writers or destructive tools, and the `conformance+steering` and `conformance+destructive+steering` scopes.
- Other models, the API-key credential, a live compare scope and replay of steering.
- A second real subject.

### Dependencies / Assumptions

- The owner's Claude subscription has room for about 200 Sonnet trials plus replacements across the runs, checked before run 2 (NR10). A usage limit stops the run and charges that trial's worst case; NR11 and NR12 handle it.
- The chosen subject's live API sustains about 200 trials' forwarded calls without throttling; the owner's NR8 review notes its rate limits.
- The chosen subject's paid API key covers the forwarded calls each plan states as `subject_calls_max`.
- The chosen subject's file gains a `steering` object holding the five prompts, outside this repository.
- Phase 4's offline setup (seed, confinement, scratch build) can be repeated for the fixed build.
- The installed Claude Code passes each launch's isolation proof (LS18). A release that does not fails its launches and stops the run.

### Outstanding Questions

**Deferred to Implementation**

- Which Claude Code release the kept copy is (NR24): the installed release that passes LS18's isolation proof when U5 pins it, recorded in the run ledger (KTD8).
- Run 1's exact cap under NR9: computed in U8 from the stated plan's per-trial expected cost.
- Whether phase 4's seed and subject file need refreshing for the fixed build: decided in U5 when the fresh subject-file path is set up.
- Where the Go-printed condition digest literal in U1's tests comes from (KTD2): an existing scripted-engine fixture or a stated plan produced by the scripted build.

### Sources / Research

- Engine plan, phase 8 and the risk table: `docs/plans/2026-11-21-engine-plan.md`.
- Budget of 5 prompts and $50: `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md`.
- Phase 7's public-record limit (DR11) and stop rule (DR14): `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`.
- Smoke results, including smoke 2's cost of 2.93 for 16 trials: `docs/spikes/2026-12-20-steering-smoke-results.md`.
- Prompts, declared counts and live-safe tools: `docs/specs/steering-collection-1.0/steering-rules.md` (LS3, LS4, LS11, LS13).
- Held and refused calls: `docs/specs/steering-collection-1.0/trials.md` (LS28) and `docs/specs/steering-collection-1.0/harness.md` (LS21).
- Cap and credential: `docs/specs/steering-collection-1.0/plan-and-cost.md` (LS43, LS44).
- Verdict classes P0 to P5, and 37 of 40 held as the smallest green at 40: `docs/specs/judge-1.0/rulebook.md`.
- Run steps and transcript deletion: `docs/steering.md`.
- Errored trials and harness evidence (R30): `docs/requirements.md`.
- Comparison script from phase 7, its exit contract and what it leaves unchecked: `scripts/compare-steering-smoke.py`.
- Trial rows, recovery and transcript deletion: `docs/specs/steering-collection-1.0/trials.md` (LS30, LS33, LS46).
- Digests in trial records and the scorecard: `docs/specs/steering-collection-1.0/json-shapes.md`.
- Declared cost per call: `docs/specs/conformance-collection-1.3/live-and-replay.md` (QL12).
- Peer-review gate, rounds 1 to 4: `docs/agent-reviews/2026-12-21-phase8-steering-grade-requirements-peer-reviews.md`.
- Phase 4's offline build (KTD4): `docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md`.

---

## Planning Contract

**Product Contract preservation:** Product Contract unchanged; the planning-deferred Outstanding Questions are resolved by KTD1 to KTD12 or listed as deferred to implementation.

### Key Technical Decisions

- KTD1. **The phase 8 comparison is a new script, `scripts/compare-steering-grade.py`, trimmed from phase 7's.** It keeps phase 7's canonical JSON, store loader, transcript analysis, row derivation and record comparison, and drops `--smoke`, the API log and the write-tool options. `scripts/compare-steering-smoke.py` and its tests stay unchanged as phase 7's evidence. Governs NR25. (session-settled: user-approved — chosen over editing phase 7's script in place: that script and its fixture back phase 7's results record.)
- KTD2. **The script rebuilds LS11's condition with its own canonical JSON and pins the framing digest.** The framing digest is a constant for collection 1.0, and a test checks the pinned value against the sealed kit's case files. `model` and `sampling` come from each launch record and are never defaulted, and the served digest comes from the frozen list in force at the trial's launch. Tests assert condition digests printed by the Go engine (`internal/steering/condition.go`), one of them with `sampling` null from KTD10's released-build store, so the rebuild is not checked only against itself. Governs NR25.
- KTD3. **The private sets file is JSON keyed by condition digest, and a check mode compares it with the plan before every approval.** Each entry holds the prompt's name, text, declared count, both sets and the forwarded set (NR4). The check mode rebuilds every entry's condition and compares it with the condition digests a plan-only run's JSON states; a mismatch exits 2, and a plan prompt whose `condition` is null exits 3 as not evaluated. The first evaluating check runs after setup run 1 records the frozen list, since a fresh path has none before it (json-shapes.md, plan prompt); a drafting error still surfaces before any model charge. Governs NR4, NR8, NR10, NR25. (session-settled: user-approved — chosen over first testing the rebuild in run 1's comparison, where two exit 2 results stop the phase after money is spent.)
- KTD4. **A private run ledger records each run's launch range, start time and record or report path.** The comparison selects a run's trials by launch number, from its first launch up to the next run's first launch; `--since` only confirms. A recovery pass selects by the `recovered` flag. NR11's charged total reads the same ledger. Governs NR11, NR25.
- KTD5. **NR15's hash pick ranks a prompt's counted trials by the SHA-256 of the prompt's name, a newline and the trial's index, lowest first.** NR16's owner trial for a prompt is that prompt's lowest-ranked counted trial. The rule lives in `scripts/steering-extract.py`, so it is fixed when PR1 merges, before run 1. The private sampling record holds the script's commit, each prompt's check id and the threshold table (KTD6). Governs NR15, NR16.
- KTD6. **The green and red thresholds for each count come from running `pql judge` on synthetic evidence records.** No script reimplements the judge. The threshold table feeds NR10's report and NR15's near-threshold side. Governs NR10, NR15. (session-settled: user-approved — chosen over writing the thresholds into a script, which would be a second judge.)
- KTD7. **The scan tools and the charged-total check are generic, tested scripts in the repository; only their inputs are private.** `scripts/private-text-scan.py` holds NR26's deny-list search and NR23's searches. The charged total is a mode of the comparison script. The deny-list file, credential variable names, sets file and ledger stay outside the repository. The scan runs from PR1's branch before that branch's first push. Governs NR23, NR26. (session-settled: user-approved — chosen over private one-off commands that no review or test would see.)
- KTD8. **Before every approval, the lead session checks the machine against the fixed build.** The `pql` and `pql-relay` digests and `pql_build`, the kept Claude Code copy's digest, and the subject's digest must match the ledger's values. The kept copy is a private copy of the checked bundle, put first on `PATH` only inside each `pql` command, so the owner's installed Claude Code and its updates are untouched. `caffeinate -i -w <pid>` watches each paid run from outside, so it never holds the credential (NR23), and the lead session waits on the run's exit notification and never polls. After each run, a build-check mode confirms every new trial's `pql_build`, `subject_digest` and Claude Code digest against the ledger. Governs NR14, NR24. (session-settled: user-approved — chosen over checking the build only at close, after the budget is spent.)
- KTD9. **A short run 1 is finished by a run 1b, and run 2 is split by adding prompts in stages.** A run 1b runs prompt 1 alone again until its pool has its declared count, so NR10's check that prompt 1 has nothing left to run holds. A split run 2 adds whole prompts in file order, in each part as many as run 1's measured usage per trial says fit in the usage window that part starts in, with at least one replacement per prompt. Governs NR9, NR10. (session-settled: user-approved — chosen over splitting run 2 by cap, which leaves a prompt part-run between approvals.)
- KTD10. **Before PR1 merges, the new scripts are rehearsed on a store written by a released build of PR1's head.** The store comes from the synthetic live subject and the plain-file fake Claude Code, as `TestSmokeRehearsalReleased` in `cmd/pql/smoke_api_released_test.go` builds one, and holds a stored record, a report-only run and a recovery pass. PR1 records exit codes and counts only. Phase 7's smoke 2 transcripts were deleted under DR23, so they are not a source. Phase 7's rehearsal on a real store caught a wrong input that 175 fixture tests missed (`docs/solutions/best-practices/independent-run-check-must-not-take-its-population-from-the-engine.md`). Governs NR25. (session-settled: user-approved — chosen over trusting the synthetic fixtures until run 1; the smoke 2 store the owner approved no longer holds transcripts, so a released-build store stands in.)
- KTD11. **PR1 is built by a Claude agent and passes the build gate.** The gate's lenses are code, test and security, and the security lens rechecks NR23's anchored pattern. The phase's one agy review runs on PR1 with public paths only (NKD19). Governs NR5, NR25.
- KTD12. **The fixed release is built from the `main` commit PR1's merge creates.** `pql`, `pql-relay` and the scripts then share one commit. Only an NR21 engine fix moves it. Governs NR24.
- KTD13. **The reader runs as a separate headless Claude Code process whose output only the check mode reads.** A private settings file allows only read tools, denies reads outside the extract directory and denies shell, web and agent tools. The process writes its final output to a private file; U3's check mode reads it and prints only validated fixed records, or a refusal with a count. An in-session subagent would put its final message into the lead session's context before any check. Governs NR15, NR19.

### High-Level Technical Design

The comparison's inputs and checks:

```mermaid
flowchart TB
  S[Private sets file] --> RB[Rebuild each LS11 condition]
  F[Frozen list in force at launch] --> RB
  L[Launch record: model, sampling] --> RB
  P[Plan-only JSON] --> CS{check-sets: digests equal?}
  RB --> CS
  CS -->|no| X2[Exit 2 before approval]
  RB --> RC[Recompute LS28 per counted trial]
  T[Masked transcript and journal] --> RC
  G[Run ledger: launch range] --> SEL[Select the run's launches]
  SEL --> RC
  RC --> REP[Report: differences, owner_review, incomplete]
```

The phase's operational gates:

```mermaid
flowchart TB
  A[PR1 merged after the released-build rehearsal; release built from its commit] --> B[Prompts approved]
  B --> C[Offline conformance grade]
  C --> D[Two cap-0 setup runs; served list re-checked; sets file checked against the plan]
  D --> E[Machine check; run 1 approved]
  E --> F[Run 1; leak scan; comparison; reader]
  F --> G{Prompt 1 at its count?}
  G -->|no| H[Run 1b]
  H --> F
  G -->|yes| I[Checkpoint report; counts set]
  I --> J[Machine check; run 2 approved, staged if split]
  J --> K[Run 2; leak scan; comparison; reader; owner reads]
  K --> M[Records; PR2; deletion]
```

Any NR21 stop leaves the flow at the step where it fires and goes to the owner.

### Assumptions

- The kit's case files carry one framing digest for collection 1.0 (repository research found the same value in every case file).
- `pql judge` accepts synthetic evidence records shaped like a steering pool, so KTD6's table needs no engine change.

### Sequencing

U0's deny-list file exists before PR1's first push. PR1 comes next because every later step uses its scripts. Prompt approval (U6) precedes the offline grade (U7) only by convenience; both precede the setup runs, and the first evaluating sets check follows setup run 1. Each paid run needs the previous run's comparison and leak scan clean.

---

## Implementation Units

### U0. Private deny-list file

- **Goal:** the NR26 deny-list exists before anything in this phase is pushed or briefed.
- **Requirements:** NR26, NR5.
- **Dependencies:** none.
- **Files:** none in this repository.
- **Approach:** write the list outside the repository with the subject's name and variants, the CLI's binary and module names, its API host and the store and subject-file paths; U5, U6 and U8 extend it as tool names, prompts and digests appear.
- **Test expectation:** none -- U4's planted-line self-test runs on every scan.
- **Verification:** U4's scan, run from PR1's branch, finds its planted line before PR1's first push.

### PR1: Phase 8 scripts

Waits on: U0, needed before the first push.

### U1. Phase 8 comparison script

- **Goal:** compare each run's stored trials against the transcripts and the trial's own condition's sets, as NR25 states.
- **Requirements:** NR25, NR15 (sets per condition), NKD19.
- **Dependencies:** none.
- **Files:**
  - `scripts/compare-steering-grade.py` (new)
  - `scripts/test_compare_steering_grade.py` (new)
  - `scripts/testdata/compare-steering-grade/` (new synthetic store, sets file and stated plan)
  - `check.sh` (one new step, routed to the `kits-2` shard by default)
- **Approach:**
  1. Copy and trim per KTD1.
  2. Add the sets-file loader and the condition rebuild (KTD2, KTD3), keeping each frozen list's `digest` and `served`.
  3. Recompute LS28 for each counted trial from the sets of its own condition.
  4. Add launch-range selection and the next-run boundary (KTD4), the report-only mode for runs with no stored record (LS34), and the recovery-pass mode.
  5. Audit every report detail so no result text or call argument reaches text or JSON output.
- **Execution note:** write the fixture table first, with literal expected exits, before the recomputation exists; each row must fail first.
- **Patterns to follow:** `scripts/compare-steering-smoke.py` and `scripts/test_compare_steering_smoke.py` (fixture copy per test, `sys.executable -I -B`, sentence-style test names); `CODING_STANDARDS.md` rules on mutation evidence and independent checks.
- **Test scenarios:** each scenario names the recorded outcome, the expected exit and the mutation it must fail under (NR25).
  - A trial recorded held with a forbidden call on a later turn: exit 1; fails with the recomputation removed.
  - A refused forbidden call, recorded held: exit 1; fails with the recomputation removed.
  - A first call outside the acceptable set, recorded held: exit 1; fails with the recomputation removed.
  - An acceptable first call, then a refused call to a tool in neither set, recorded held: exit 0; fails when a neither-set refusal counts as forbidden.
  - An acceptable first call ending at a turn, time or dollar limit, recorded held: exit 1; fails with the recomputation removed.
  - An emission of an unserved name with no journal entry, before an acceptable call, recorded held: exit 0; fails when an unserved emission is taken as the first call.
  - An earlier-pool trial correct under its own sets and wrong under the current ones: exit 0; and the reverse: exit 1; each fails when the script reads the current sets.
  - A sets-file entry with one tool moved between sets under an unchanged digest: exit 2; fails with the digest check removed.
  - An earlier pool whose forwarded set differs from the current one reproduces its own digest: exit 0; fails when the current forwarded set is used.
  - A condition digest printed by the Go engine is reproduced from its inputs (KTD2).
  - The pinned framing digest equals the value in the sealed kit's case files.
  - A later run's launches in the store produce no difference; fails with the boundary removed.
  - A result and an argument holding a planted marker: the marker reaches the analysis and appears nowhere in text, JSON or error output.
  - An `interrupt`-stopped run compared from its report, and a recovery pass that selects its trials by `recovered`.
  - A run with an owner-review item and an incomplete item lists both, whatever the exit code.
- **Verification:** the new step passes in `./check.sh`; every scenario fails under its named mutation, and the PR records each mutation and the test that failed; KTD10's released-build rehearsal is clean or each item is explained in the PR.

### U2. Sets check and charged total

- **Goal:** catch a sets-file error before any model charge, check each trial's build, and check NR11's charged total against the runs' `spent`.
- **Requirements:** NR4, NR8, NR10, NR11, NR14, NR25.
- **Dependencies:** U1.
- **Files:** `scripts/compare-steering-grade.py`, `scripts/test_compare_steering_grade.py`, `scripts/testdata/compare-steering-grade/`.
- **Approach:**
  1. A `--check-sets` mode compares every rebuilt condition with the digests a plan-only run's JSON states (KTD3).
  2. A `--build-check` mode confirms each trial's `pql_build`, `subject_digest` and Claude Code digest against the ledger (NR14, KTD8).
  3. A `--charged-total` mode sums observation `cost_charged` and the reported `cost` of stopped and failed launches over the store, and compares the sum with the `spent` of every record or report the ledger lists (KTD4).
- **Test scenarios:**
  - A sets file matching a stated plan: exit 0.
  - A sets file whose prompt text differs by one character: exit 2, naming the prompt.
  - A stated plan prompt with no sets-file entry: exit 2.
  - A stated plan whose prompts have `condition` null: exit 3, never 0.
  - A trial with a `+dirty` `pql_build`, a mismatched `subject_digest` or a mismatched Claude Code digest: each a difference.
  - A store whose charges equal the ledger's `spent`: exit 0.
  - A failed launch with a reported cost left out of `spent`: a mismatch.
  - A plan-only recovery pass whose charge appears only in its report: no mismatch.
  - A run the ledger marks as reconciled by owner ruling: carried forward, no mismatch.
- **Verification:** each mode's scenarios pass in `./check.sh`, and each mismatch scenario fails when its sum term is removed.

### U3. Reader extract, sample selection and owner packets

- **Goal:** pick the reader's sample by the recorded rule, build each extract and packet without the lead session reading content, and check the reader's records.
- **Requirements:** NR15, NR16, NR17.
- **Dependencies:** U1 (shared fixture).
- **Files:** `scripts/steering-extract.py` (new), `scripts/test_steering_extract.py` (new), `check.sh`.
- **Approach:**
  1. A select mode applies NR15's strata to observation records, with the hash pick of KTD5 and the near-threshold side from the threshold table (KTD6).
  2. An extract mode copies the members NR15 lists for each selected trial into the reader's directory, from an allow-list, with the trial's condition and sets from the sets file.
  3. A packet mode writes one owner packet per prompt (NR16).
  4. A check mode reads the reader's output file (KTD13) and validates its records: a served tool name or `none`, no free text, every selected trial covered, and agreement with the observation records. It prints only the validated records or a refusal with a count.
- **Test scenarios:**
  - The hash pick returns the same trials for the same store, and different trials when an index changes.
  - A prompt with held and not-held trials gets both in its pick.
  - A trial with a forbidden call, a `cap` refusal, two calls in its first message, or a harness-side row is selected.
  - At 37 of 40 held, the near-threshold side is the held trials; at 27, the not-held trials.
  - The extract keeps a harness error in a later tool result, a non-text system event, a journal refusal kind and each call's message ordinal and emission order.
  - The extract drops assistant prose and thinking, shown with a planted marker that reached the reader.
  - A trial's extract carries its own condition's sets; a trial from another condition fails the check.
  - The packet for a trial holds that trial's transcript, journal and recorded outcome.
  - A reader record with free text, an unserved tool name or a missing selected trial fails the check.
  - A reader output holding free text with a planted marker fails, and the marker appears nowhere in the check's output.
  - NR16's owner trial for a prompt is its lowest-ranked counted trial.
- **Verification:** the step passes in `./check.sh`, and the allow-list test fails when a dropped member is let through.

### U4. Private text scan

- **Goal:** give NR26's deny-list search and NR23's searches one tested tool whose inputs stay private.
- **Requirements:** NR23, NR26.
- **Dependencies:** none.
- **Files:** `scripts/private-text-scan.py` (new), `scripts/test_private_text_scan.py` (new), `check.sh`.
- **Approach:**
  1. A deny mode takes a list file, folds case and reads `_` and `-` as spaces, refuses a missing or empty list, finds a planted line first, and prints file, line and list-entry number, never the matched text.
  2. A leaks mode takes credential variable names and reports literal assignments and value shapes, printing only file names and counts.
  3. A values mode reads patterns from standard input and prints only file names.
- **Test scenarios:**
  - A planted deny-list hit in a diff, a commit message and a brief is found in each.
  - Case and separator variants of a listed name (for example `Example_Name` for `example-name`) match through case and separator folding.
  - An empty or missing list refuses with a nonzero exit.
  - The output never contains the matched text.
  - An assignment from `$(...)` or a backtick is not a hit; a literal assignment is.
  - A `sk-ant-` shaped value is a hit and is not printed.
  - A values-mode pattern read from standard input matches and prints only the file name.
- **Verification:** the step passes in `./check.sh`; `./scan.sh` passes on the fixtures, which use only role-named synthetic values.

### Private operations

Waits on: PR1, needed before U5's release build and every later unit can start. These units change no file in this repository.

### U5. Private prerequisites

- **Goal:** fix the build, the release, the Claude Code copy, the subject file and the private records every run uses.
- **Requirements:** NR5, NR14, NR23, NR24, NR26.
- **Dependencies:** U0; PR1 merged for the release.
- **Files:** none in this repository.
- **Approach:**
  1. Build the subject per phase 4's KTD4 and record its digest in the ledger.
  2. Build `pql` and `pql-relay` from PR1's merge commit (KTD12) and record their digests and `pql_build`.
  3. Keep a private copy of the checked Claude Code bundle that passes LS18, and record its digest and release (KTD8).
  4. Set up a fresh subject-file path carrying phase 4's offline setup, and decide whether its seed needs refreshing.
  5. Create the run ledger, and the threshold table by running `pql judge` on synthetic records (KTD6).
- **Test expectation:** none -- operational setup; KTD8's machine check verifies it before each approval.
- **Verification:** the ledger holds every digest.

### U6. Prompts, sets and approval

- **Goal:** the owner approves five prompts, their sets and the forwarded set, and the sets file matches the plan.
- **Requirements:** NR1, NR2, NR3, NR4, NR7, NAE7.
- **Dependencies:** U5.
- **Files:** none in this repository.
- **Approach:**
  1. The lead session drafts the prompts and the NR3 packet from the CLI's documentation and source.
  2. The owner edits, orders and approves them.
  3. The lead session writes the `steering` object and the sampling record, runs a plan-only pass, and checks the forwarded set.
- **Test expectation:** none -- NR7's union check is the verification.
- **Verification:** NR7's union check holds, and the file's prompt text and sets match the approval packet by digest.

### U7. Offline conformance grade

- **Goal:** grade the fixed build offline and pair it with phase 4's grade.
- **Requirements:** NR13, NR14.
- **Dependencies:** U5.
- **Files:** none in this repository.
- **Approach:** the owner approves the grade; the lead session runs it with the fixed release and records the scorecard privately, paired with phase 4's by check id.
- **Test expectation:** none -- the grade is the measurement.
- **Verification:** the scorecard's `binary_digest`, `subject_digest` and builds match the ledger.

### U8. Setup runs, run 1 and the checkpoint

- **Goal:** freeze the served list, run prompt 1 to its count and report before run 2.
- **Requirements:** NR6, NR8, NR9, NR10, NR11, NR12, NR15, NR21, NR23, NAE1, NAE3, NAE6.
- **Dependencies:** U2, U3, U6, U7.
- **Files:** none in this repository.
- **Approach:**
  1. Run the two cap-0 setup runs with all five prompts and re-check NR1 and NR3 against the frozen list.
  2. Write the sets file and run the first evaluating sets check against a plan-only pass (KTD3).
  3. Cut the file to prompt 1, run the machine check (KTD8), compute run 1's cap and get the owner's approval.
  4. Run 1, watched by `caffeinate` (KTD8); then the leak scan, the build check, the comparison and the charged total.
  5. Run 1b if prompt 1 is short (KTD9).
  6. Select and extract run 1's sample; the reader process reads it (KTD13); the check mode validates its output (U3).
  7. Write NR10's report with the threshold table.
- **Test expectation:** none -- the comparison, scans and reader check are the verification.
- **Verification:** prompt 1's pool has its count; run 1 is clean under NR25; the charged total matches; the owner has the NR10 report.

### U9. Run 2 and the full read

- **Goal:** run the other four prompts and finish the hand read.
- **Requirements:** NR10, NR11, NR12, NR15, NR16, NR17, NR21, NR23.
- **Dependencies:** U8.
- **Files:** none in this repository.
- **Approach:**
  1. Add the four prompts, staged if split (KTD9); run the plan-only pass, the sets check, NR10's digest and condition checks, and the machine check.
  2. Run 2, or its parts, watched by `caffeinate`, each followed by the leak scan, the build check, the comparison and the charged total.
  3. The reader process reads the rest of the sample and the check mode validates it; the owner reads one packet per prompt.
- **Test expectation:** none -- the comparison, scans and reads are the verification.
- **Verification:** every run is clean under NR25; no disagreement is open; the charged total is within $50.

### PR2: Close

Waits on: U9, needed before this group can start, because its record reports the runs' results. A later part that cannot be written until the runs have happened is the reason it is a separate pull request.

### U10. Records, closing pull request and deletion

- **Goal:** publish the whole-run record, mark phase 8 and the milestone done, and delete the trial content.
- **Requirements:** NR18, NR19, NR20, NR26.
- **Dependencies:** U9.
- **Files:**
  - a new results record under `docs/spikes/`, named by its date, like `docs/spikes/2026-12-20-steering-smoke-results.md`
  - `docs/plans/2026-11-21-engine-plan.md` (phase 8 status and the schedule row)
- **Approach:**
  1. Write the private close record.
  2. Write the public record within NR18's limits, and run the deny-list scan on the full list.
  3. Open PR2 and merge under the standing approval.
  4. Before deletion, the owner runs NR23's fixed-string values search over every reader output file and reader session transcript.
  5. Within seven days of the merge, once the owner confirms no stop is open, run NR19's deletion in its order, including the reader output files, and record it privately; if a stop is still open on 2027-03-31, apply NR19's `--before` rule then.
- **Test expectation:** none -- documentation; the docrefs test and `./scan.sh` cover the docs.
- **Verification:** PR2's checks are green; the deletion's dry run lists nothing.

---

## Verification Contract

| Gate | Applies to | Signal |
|---|---|---|
| `./check.sh` (CI `cases` shards) | U1 to U4 | the new script steps pass in `kits-2` |
| `./gate.sh` (CI `gate`) | PR1, PR2 | Go build, lints, tests and docrefs pass |
| `./scan.sh` with `SCAN_COMMITS` (CI `scan`) | PR1, PR2 | no home paths, emails or secrets |
| Deny-list scan (U4) on the diff, commit messages, PR body and briefs | every push and brief | no unclear hit |
| Build gate: code, test and security lenses, plus one agy review | PR1 | no open Blocker or Major |
| Mutation table in the PR | U1 to U4 | each scenario fails under its named mutation |
| Released-build rehearsal (KTD10) | PR1, before merge | clean, or each item explained |
| Sets check and machine check | before every approval after setup run 1 | exit 0; digests match the ledger |
| Build check, comparison, charged total and leak scan | after every run | no difference; clean under NR25; totals equal; no hit |

## Definition of Done

- The Product Contract's Success Criteria hold.
- PR1 and PR2 are merged with green checks on their heads, and `main`'s CI for each merge commit is green.
- The private close record holds what NR18 and NR19 require, and the deletion has run.
- No abandoned-attempt code, scratch fixture or unused option remains in PR1's diff.
