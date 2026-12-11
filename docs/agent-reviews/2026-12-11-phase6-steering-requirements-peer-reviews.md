# Peer-review gate — phase6-steering-requirements (2026-12-11)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-security-reviewer, peer-privacy-reviewer, peer-architecture-reviewer, peer-standards-reviewer, peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Design round:** none. This is round 1 of a requirements document; the specification it governs gets its own design-mode review before the seal (SR4).

**Document:** `docs/plans/2026-12-11-1225-feat-steering-collection-spec-plan.md` at commit 6f4dc014.

**Tier rationale:**

- PRD tier, always: product manager, staff software engineer, test (retargeted to "can each row become an objective acceptance test, and does every verification obligation have an injection path?").
- Tier 2, security: the plan handles a Claude credential, a subject API key, live writes and an unattended approval path.
- Tier 2, privacy: tool results from a live account flow to the model provider and into stored transcripts.
- Tier 3, architecture: a new gateway process boundary, reuse of the separate relay binary, and a trial journal shared across runs.
- Tier 3, standards: the plan sets what two sealed specifications must contain.
- Measurement lens: the plan defines what a trial measures and how failures are attributed. That lens (peer-experiment-reviewer) sits outside peer-reviewer-agents, so it ran only as a Claude Agent-tool pass.
- Plan reviewer: not run. It is mandatory before lock, not on round 1.

A ce-doc-review round ran alongside this gate on the same commit: coherence, feasibility, scope-guardian, adversarial, product-lens and security-lens reviewers, plus a codex cross-model pass on the last three and a whole-document read. Its findings are merged into the disposition table below.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude
- peer-privacy-reviewer: runtime=claude
- peer-architecture-reviewer: runtime=claude
- peer-standards-reviewer: runtime=claude, plus a different-model pass on agy (gemini-4-neon-high), rc 0. The first agy attempt returned rc 2 because the plan was uncommitted; it ran again after the commit.
- peer-experiment-reviewer: runtime=claude (outside peer-reviewer-agents; no cross-model route)

## Findings

Each lens's full return is summarised by theme; the disposition table records every Blocker and Major and how it was verified.

### peer-product-manager-reviewer

Blocker: a tool-list change left every later run stuck before its first trial (SR30 and SAE7 against SAE3). Majors: limits chosen by pql decide held against not held after a correct first call; launch failures use up the error budget with no way back; no cost projection before the build; live-safe undefined and writer runs unbounded; a prompt naming an unlisted tool is unspecified; moving to 1.3 could cost recording sets and check ids. Minors: probe gaps, phase 7 scope moving into phase 6, live compare spending for a certain not-measured, cross-model baselines, no not-held breakdown on the scorecard.

### peer-staff-software-engineer-reviewer

Blockers: SR21 against SR43 on a subject crash; the subject server's lifetime is undefined. Majors: R62, R44 and R45 still read literally against live steering; unbounded call and writer maxima; 1.2 relay causes not placed in SR21; the plan digest does not bind the harness; permission layer; SR19 agreement; isolation proof blind to instructions and sent after the prompt; system-prompt digest source; limits deferred with no rule; worst case not a bound; set naming a missing tool; operator interrupt and engine-defect recovery; credential boundary in both directions; phase 7 work moving into phase 6.

### peer-test-reviewer

Blockers: the isolation proof never requires the gateway to be present, so a dropped gateway makes every trial a false red; Claude Code fixtures have no provenance rule. Majors: refusal checked at the fake API rather than the subject's server; SR21 against SR43; SR19 agreement undefined; run-level split open; system-prompt digest source; instruction leakage unobservable; no credential canary on the scripted path; one mutation case per condition component; missing corpus paths; plan maxima with no oracle.

### peer-security-reviewer

High: approved writer maximum not enforced; subject credential and data can reach Claude Code and the model. Medium: R62 conflict and undefined steering digest fields; Claude Code executable identity and self-update; isolation proof coverage and fail-open window; system-prompt digest source would break SR34. Low: cost cap rests on client-reported numbers; fixture hygiene; gateway control channel; third-party content steering writer arguments.

### peer-privacy-reviewer

High: stored transcripts have no retention limit and cannot be erased without breaking a pool; a live-safe writer may contact third parties. Medium: the plan does not disclose that tool results go to the model provider; personal-data arguments unguarded; masking covers only the Claude credential; tracked fixtures have no content gate. Low: probe subject choice; telemetry opt-outs forbidden by SR10's wording.

### peer-architecture-reviewer

Majors: subject server and gateway lifetime; reverse credential boundary; SR43 contradicts SR21, R30 and rulebook S3; no SR21 row for R92 refusals; permission and validation layer against SR19; the scripted agent sits above the code most likely to misattribute; condition omits the specification version and no trial records the pql build. Minors: environment allowlist, tool-list volatility, run-level failures burning capacity, R62 reading, dollar overshoot, subject-file schema ownership, journal namespace and lock, live compare arm A.

### peer-standards-reviewer

Blockers: SR21 against SR43; SR11 against SR23 on a mismatched model; SR2's "changes only two things" cannot hold against 1.2's recording-set, promotion, schema-version and lane rules. Majors: condition omits specification version and harness identity; current condition and re-freeze undefined; SR22 open list; orphaned launch index; SR19 call identity; three meanings of "refusal"; harness profile undefined; amendment set and mode-by-scope table incomplete; earlier pools outside judge input have no result; subject-file field ownership and check-id stability; P0 pools never restartable; SR45 coverage. The agy pass agreed on every Blocker and added: SR42 misstates the first-match order (K3 can decide), compare-scope input contract missing, deterministic earlier-pool omission order and size bounds, prompt validation in every mode and X7 reachability.

### peer-experiment-reviewer

Majors: SR19 turns the agent's own malformed or parallel calls into errored trials; SR21 against SR43; deferred loading and a dropped server checked once though both vary by subject and version; agent settings neither pinned nor disclosed per pool; a full pool can never be invalidated; post-first-call events driven by the live-safe marking decide the forbidden clause; timeout and dollar limit can fire for harness reasons. Minors: censoring by replacement, SR22 open list, SR11 over-claims, dollar overshoot, tool-name mapping, fixture provenance, corpus gaps, no negative control in the probe.

## Verify-the-reviewer dispositions

Verified against the sealed texts and the plan before acceptance. "Applied" means corrected in the plan in this round; Rows 19 to 31 went to the owner, who chose auto-resolve: every proposed fix applied, and each decision took the recommended option (writers notify no one, live compare refused, a fresh server per trial, a rebuilt subject continues its pool).

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Subject crash: SR21 counts it, SR43 errors it | staff, test, standards, architecture, experiment, security; coherence, whole-doc (codex) | Accept. R30: "Only a harness failure makes a trial errored"; rulebook S3 agrees. | Applied: SR21 counts a server exit or hang after a good start; SR43's errored reading removed; SAE11 added. |
| 2 | Mismatched model is both failed isolation (SR11) and kept (SR23) | standards, agy | Accept. | Applied: SR11 hands model and tool-list mismatches to SR23. |
| 3 | Isolation proof never requires the gateway present or tools undeferred | test, experiment | Accept. Dependencies already name both false-red routes. | Applied: SR11 requires the gateway connected with the full frozen list and no deferred tools; SAE8 extended. |
| 4 | Tool-list change leaves every later run stuck; first run undefined | product manager, standards, staff, experiment, architecture, agy; whole-doc (codex) | Accept. SAE3 and SAE7 contradicted each other. | Applied: a mismatch records the live list as frozen and stops; no frozen list means new pools; SAE3, SAE7 and SF1 updated. |
| 5 | SR2's "changes only two things" cannot hold | standards, agy; feasibility, adversarial | Accept. `live-and-replay.md` lines 85 and 777 and the schemas' version constants confirm it. | Applied: SR2 is now a closed list after a sweep, with carry-forward of recording sets, baselines and promotions and check-id stability. |
| 6 | Unattended cap contradicts R62 and the 2026-12-02 "attended by definition" answer | standards, staff, security, architecture; adversarial, product-lens | Accept. R62 ends "the run has no cap and no stop for cost"; QL27 repeats it. | Applied: SR3 adds an R62 amendment or stated reading for ratification, with the R64/R74/R95 precedent and the requirements digest. |
| 7 | Writer and API-call maxima have no bound | security, staff, product manager, test; adversarial, security-lens | Accept. One turn can emit any number of calls. | Applied: per-trial call caps in the harness profile, enforced by the gateway; SR30 maxima derived from them; SAE13 added. |
| 8 | SR19 agreement relation undefined; locally rejected calls become errored | experiment, staff, standards, architecture, test, agy; adversarial, feasibility | Accept. SR19 itself says malformed and argument-invalid calls count. | Applied: SR19 defines the relation; calls Claude Code rejected or left unsent count from the transcript; SAE12 added. |
| 9 | Permission layer could deny every gateway call | staff, architecture | Accept as a premise to check. | Applied: SR9 requires gateway tools callable without a prompt; SR45 checks it. |
| 10 | SR22 run-level list is open | standards, test, experiment | Accept. | Applied: SR21 rows marked trial-level or run-level; SR22 cites them. |
| 11 | SR10 "built from nothing" forbids the variables a safe launch needs | architecture, security, staff, standards, privacy | Accept. | Applied: closed environment list including update and telemetry opt-outs; working directory under the temporary directory. |
| 12 | Worst case is not a bound (one-turn overshoot) | security, staff, architecture, feasibility, test, experiment | Accept. | Applied: SR31 worst case adds one maximal turn; SR45 measures the overshoot. |
| 13 | SR45 omits the MCP start timeout the Dependencies promise | coherence, test, standards, staff | Accept. | Applied: SR45 list completed (start timeout, permission, byte-for-byte text, instruction canary, model id, system-prompt source). |
| 14 | Prompt naming a tool absent from the frozen list | product manager, staff | Accept. | Applied: SR6 stops the run before any trial, naming the prompt and tool. |
| 15 | Earlier pools outside judge input cannot have a judged result | standards, agy | Accept. AGENTS.md forbids rollups outside the judge. | Applied: SR28 lists them with counts, labelled not judged, dropped in a deterministic order. |
| 16 | Null sampling makes K3 and K4 unreachable in the corpus | test, agy | Accept. | Applied: SR29 scoped to Claude Code; scripted sampling recorded as given. |
| 17 | Refusal checked at the fake API, not the subject's server | test | Accept. SKD13's own rationale says the relay is too late. | Applied: SR38 checks the synthetic subject's own call log. |
| 18 | S2 turn-limit reading is two-way | product manager | Reject. R30 states it: a timeout or turn-limit ending "scores as not held unless the failure is shown to be the harness's". | Not changed; limit sizing kept as a proposed fix (#22). |
| 19 | Credential boundary in both directions; subject key reaches the model in tool results | security, architecture, staff, privacy; security-lens (codex) | Accept. | Applied after owner approval (auto-resolve). |
| 20 | Claude Code executable identity, self-update and approval binding | security, staff, architecture | Accept. | Applied after owner approval (auto-resolve). |
| 21 | Prompt sent before the isolation proof; launch failures burn error budget | security, staff, product manager, architecture, standards, experiment | Accept. | Applied after owner approval (auto-resolve). |
| 22 | Limits decide verdicts but have no sizing rule; no end-kind breakdown | product manager, staff, experiment, test; adversarial | Accept. | Applied after owner approval (auto-resolve). |
| 23 | Condition cannot be retired after an engine defect; spec version missing | experiment, architecture, standards, staff | Accept. | Applied after owner approval (auto-resolve). |
| 24 | Relay causes and R92 refusals not placed in SR21 | staff, architecture; adversarial | Accept. | Applied after owner approval (auto-resolve). |
| 25 | Transcript retention and deletion against no-gap pools | privacy; security-lens (codex) | Accept. | Applied after owner approval (auto-resolve). |
| 26 | Fixture provenance and a real-driver corpus seam | test, architecture, experiment; privacy and security on content hygiene | Accept; reconciled: capture from the probe against the synthetic subject, masked and content-gated. | Applied after owner approval (auto-resolve). |
| 27 | Cost projection and first-run budget before the seal; probe first | product manager, staff; product-lens | Accept. Engine plan §7 puts live steering cost to the owner in phase 6. | Applied after owner approval (auto-resolve). |
| 28 | Live-safe writers may contact third parties | privacy, product manager | Accept. | Owner chose the recommendation (auto-resolve); recorded as a key decision. |
| 29 | Live compare scope pays for a certain not-measured | product manager, staff, architecture, test, agy; scope-guardian, adversarial | Accept. SR29 makes K2 certain once K1 passes. | Owner chose the recommendation (auto-resolve); recorded as a key decision. |
| 30 | Subject server lifetime: per trial or per run | staff, architecture, agy | Accept. | Owner chose the recommendation (auto-resolve); recorded as a key decision. |
| 31 | Subject binary digest outside the condition | adversarial | Accept as real; the remedy restarts pools on every rebuild. | Owner chose the recommendation (auto-resolve); recorded as a key decision. |
| 32 | Restore account state before each trial | adversarial (codex) | Reject. SKD12 accepted account drift with disclosure. | Not changed. |

## Round 2 (ce-doc-review, 2026-12-11)

The same six ce-doc-review reviewers ran again on commit 2ce1f872, because round 1's edits reached most requirements; codex (GPT-6.1 Terra, independence verified) re-ran the adversarial, product-lens and security-lens lenses and a whole-document read. No Blocker.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Failed isolation and Claude Code start failure called errored trials though they happen before the prompt and take no index | coherence, adversarial, whole-doc (codex) | Accept. Round 1's SR11/SR26 fix left SR21 and SAE8 unchanged. | Applied: launch rows in SR21; SAE8 and SR38 updated. |
| 2 | No recovery rule for a crash between launch record and prompt send | adversarial, whole-doc (codex) | Accept. SR27's promise could not be kept without it. | Applied: prompt-sent mark in SR27. |
| 3 | API-call maximum counts tool calls, not API calls | coherence, adversarial, feasibility | Accept. QL26 counts invocations × `calls.max` plus starts × calls per start. | Applied: SR30 counts as QL26 does. |
| 4 | SR10's closed environment list bars the switches that turn off deferred tools and set the MCP start timeout | feasibility | Accept. SR11 cannot pass otherwise. | Applied: switches added, values in the harness profile. |
| 5 | Destructive live-safe writer bypasses the destructive opt-in | security-lens | Accept. R16 and R56 require it for any destructive tool. | Applied in SR7. |
| 6 | SR20 omits the dollar-limit ending | coherence | Accept. | Applied. |
| 7 | SR11 relies on an SR45 check SR45 did not list | coherence | Accept. | Applied. |
| 8 | Real-driver corpus cases pull phase 7 work into phase 6 | scope-guardian | Accept. | Applied after owner approval (auto-resolve): sealed in phase 6, run from phase 7. |
| 9 | Subject key can reach the model through an error response | security-lens | Accept. | Applied after owner approval (auto-resolve). |
| 10 | "Two errored trials in a row" scope unstated | adversarial | Accept. | Applied after owner approval: counted in run order across prompts. |
| 11 | No canonical rule for comparing tool lists; fresh servers can differ every start | adversarial | Accept. | Applied after owner approval: canonical form plus SR45 check. |
| 12 | Cap refusals indistinguishable from undeclared-tool refusals | adversarial | Accept. | Applied after owner approval. |
| 13 | Harness limits sized on the synthetic subject only | adversarial | Accept. | Owner chose read-only trials on the real subject too (SKD18). |
| 14 | Corpus cannot reach K1 to K4 with no arm-A source | feasibility | Accept. | Owner chose to leave K1 to K4 to judge 1.0's cases (SKD19). |
| 15 | A rebuilt subject can keep a stale full pool | product-lens (codex) | Reject as re-litigation of SKD17, decided this session; descriptions are in the condition. | Not changed. |
| 16 | Collector-revision gate test; projection by declared count; upstream-error count on scorecard | adversarial, product-lens | Confidence 50; reported as FYI. | Not changed. |
