# Peer-review gate — phase5-live-replay-requirements (2026-12-02)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-security-reviewer, peer-privacy-reviewer, peer-architecture-reviewer, agent-quality-lab:peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Design round:** none. This round reviews the requirements-only plan; the measurement design is reviewed again in design mode when conformance collection specification 1.2 is drafted.

**Document:** `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`, after one ce-doc-review round (its fixes applied; that round's cross-model pass ran on codex).

**Tier rationale.** PRD tier: product manager, staff engineer and test (retargeted to "can each row become an objective acceptance test, and does every verification obligation have an injection path?"). Tier 2: security (credentials, a relay forwarding a real key, remote writes on a real account, a public repository); measurement methodology (the plan changes what live and replay verdicts mean). By document shape: privacy (recordings of a real account's API data), architecture (a new mode, a relay process, a recording store, a new id scheme beside the sealed offline path). Not run: interface (no published CLI surface changes beyond a mode flag and refusals, which the test and staff lenses covered), database (no release door), plan reviewer (lock is not being declared this round).

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude; also a different-model pass, runtime=agy (gemini-4-neon-high), rc 0, body 24980 bytes. The first agy attempt returned rc 2 (dirty-tree refusal: the plan is uncommitted), so the pass ran against a throwaway clone holding the current plan text.
- peer-privacy-reviewer: runtime=claude
- peer-architecture-reviewer: runtime=claude
- agent-quality-lab:peer-experiment-reviewer: runtime=claude (persona outside peer-reviewer-agents, so the Claude pass is its only pass)

## Findings

Severity labels are each reviewer's own. Row ids are the plan's (LR requirements, LAE acceptance examples, LKD key decisions).

### peer-product-manager-reviewer

Verdict: sound after fixing Majors.
- MAJOR P1: exchange equality (LR26) fails on volatile response fields, so sync idempotency may never be measured, and its next action does not converge.
- MAJOR P2: the replay recording key is unstated; keyed by check id, any edited check needs a new paid live grade.
- MAJOR P3: the real-subject success criterion can be met by a grade that measured nothing.
- MAJOR P4: LR14 and LR11's not-run rules (writers declared not safe, unfilled declarations) have no failing case.
- MAJOR P5: LR47's warning covers only the spec seal, not the build or the real grade.
- MINOR P6–P17: plan-only approval path and approval mode on the record; concurrent real-store use voids a grade; LR10 is live-only; a mangled key in the declared location; canary bad-key lockouts; "complete" undefined; replay timing in "identical records"; missing LAEs for MCP, sync, LR14, LR41, LR43; replay evidence tier; subject-file upgrade path; chatty CLIs under LR25; failure-by-status-code not pre-checked.
- NIT P18–P19: the predecessor-engine sentence; the fake API's bypass host.

### peer-staff-software-engineer-reviewer

Verdict: proceed after addressing Blockers.
- BLOCKER: LR29 keeps the planted-secret file probe (QP10–QP13), whose read proof needs QH27's confinement kill, so `pii-secret-hygiene` is always HARNESS in live and replay and no grade can be green or anchored. LR32's "as a planted-secret probe" reads two ways.
- MAJOR: LR7 exempts only QO1 and QR1; QO4/QH24, QA1, QA4, QO6, QH16–QH20, QH9, QD2, QD6 also assume confinement.
- MAJOR: discovery runs unconfined with the key and network (QD6's stated limit no longer holds).
- MAJOR: server-supplied absolute URLs bypass the relay and give false reds; the upstream origin is undeclared.
- MAJOR: exchange equality undefined; no volatile response parts.
- MAJOR: whether a computation reading recorded requests credits under QA3 reads two ways.
- MAJOR: the import-guard assumption is wrong: the guard covers all of `cmd/pql`, which is the launcher.
- MINOR: leak precedence vs LR24; replay re-classing a recorded refusal; wrong declared location; LR10 vs LR42; exit codes for new refusals; MCP home and lifecycle; concurrent upstream intervals; "complete"; cost estimate.
- NIT: config paths; encodings list.

### peer-test-reviewer

Verdict: trustworthy after fixing Blockers.
- BLOCKER T1: the corpus is one-sided: no known-good green in live or replay, no repaired twin per not-measured cause.
- MAJOR T2: planted-secret probe in live and replay (as the staff engineer's Blocker).
- MAJOR T3: confinement-dependent controls (QH24, QH17, QH8, QH26/27) have no live reading.
- MAJOR T4: a writer declared not safe can run through discovery or MCP invalid arguments.
- MAJOR T5: LR25 as written can never make a hanging subject red.
- MAJOR T6: no order for the new reasons; a leak can be hidden by LR24.
- MAJOR T7: five remote-failed classes have no injection path; the HTTPS upstream is untested in CI.
- MAJOR T8: repeated declared-safe writes get 409s and give false reds.
- MAJOR T10: exchange equality undefined.
- MAJOR T11: two readings of QA3 for recorded requests, both failing.
- MAJOR T13: rows missing from the guard list and missing defect forms.
- MAJOR T14: the real-home guard misses SQLite side files; "real home" undefined.
- MINOR T9, T12, T15–T20; NIT T21.

### peer-security-reviewer

Claude pass verdict: ship after fixing High.
- HIGH: the relay's upstream origin is undeclared, unpinned and outside the approval digest.
- HIGH: a credential the engine did not supply (keychain, real-home lookup) is forwarded upstream, most easily in the key-unset probe.
- HIGH: discovery runs unconfined with the real key (QD6).
- MEDIUM: masking encodings; relay not bound to loopback; robustness stimuli on remote writers; synthetic-only recordings unenforced; unmasked key on disk before the scan and in used homes.
- LOW: recording identity; closed-port probe carries the real key; relay-seen leaks uncounted; open environment allowlist; computations and QA5; LKD14 overstates LKD3.
- INFO: canary bad-key lockouts; phase 5 grades must never run under `pull_request_target`.

Different-model pass (agy) verdict: ship after fixing Critical and High.
- SEC-1 (rated Critical): masking misses partial percent-encoding, JSON escapes, compressed bodies, Basic-auth composites, response-issued tokens and cookies, and QE18's 8-byte floor.
- SEC-2 (rated Critical): relay network edge: follows redirects carrying custom-header or query credentials; upstream https not required; no loopback-only bind, path prefix or Host check.
- SEC-3 (High): approval digest omits upstream, credential names, mode, scope, subject-file and binary digests.
- SEC-4 (High): discovery, non-credential commands, unsafe writers in error paths, reserved environment variables.
- SEC-5 (High): real-home guard misses WAL, config-directory entries, metadata-preserving swaps; no fail-closed on unreadable metadata.
- SEC-6 to SEC-10 (Medium/Low): LR32 fail-open on scan bounds and leaks in other families; MCP startup binding and destructive-tool gating; computations read masked exchanges only; recording permissions and integrity; replay ignores credential-location state.

### peer-privacy-reviewer

Verdict: privacy-sound as requirements once four Medium items enter 1.2.
- MEDIUM: nothing enforces that real recordings stay out of the repository; "synthetic" undefined; recording directory permissions.
- MEDIUM: composed credential forms (Basic auth) escape masking and the leak probe.
- MEDIUM: no deletion path for a recording set and what is derived from it.
- MEDIUM (subject-dependent): "safe" remote writes say nothing about third parties they reach.
- LOW: relayed requests not scanned for the key; the guard detects writes not reads; scorecard values in agent transcripts; response-issued secrets recorded.
- INFO: other declared environment values as unsalted digests in ids; real-home cause must name a home-relative path.

### peer-architecture-reviewer

Verdict: build after addressing Blockers.
- BLOCKER A1: offline-authored runbooks enter the live required set and go red on a correct subject; no per-runbook mode declaration.
- MAJOR A2: relay packaging is a one-way door (a second executable, or new macOS launcher evidence).
- MAJOR A3: exchange attribution to invocations, process lifetime and MCP server lifetime undefined.
- MAJOR A4: a relay fault reads as a subject fault.
- MAJOR A5: a key-leak scan with no containment cannot soundly credit (1.1's own reasoning).
- MAJOR A6: planted-secret probe in live (as the staff engineer's Blocker).
- MAJOR A7: bypass via absolute URLs gives false reds, not not-measured.
- MAJOR A8: a recording set has no identity or completion marker.
- MAJOR A9: remote state shared across checks; "safe" should mean repeat-safe.
- MINOR A10–A15; NIT A16.

### agent-quality-lab:peer-experiment-reviewer

Verdict: not yet sound for its decision.
- BLOCKER B1: offline-authored checks run in live without their offline settings and go red (as A1).
- BLOCKER B2: replay re-derives each exchange's class from status and the key replay sends, giving unreachable greens or false reds.
- MAJOR M1: the oracle depends on the requests the subject chose to make (a first-page-only sync goes green).
- MAJOR M2: LR34's stimuli have no manipulation check; fallback on server errors; backoff punished.
- MAJOR M3: no class for relay faults.
- MAJOR M4: LR25 lacks a host-speed control and defines "outstanding" time loosely.
- MAJOR M5: LR32 can be read as holding after a scan bound; a CLI storing its key in its own config file goes red.
- MAJOR M6: no control arm in the success criteria.
- MINOR m1–m7; NIT n1–n3.

## Verify-the-reviewer dispositions

Every Blocker and Major (and every agy Critical/High) was checked against the plan, collection 1.1 and the code before acceptance. Resolution belongs to the owner-adjudicated revision of the plan; "accept" here means the finding is real and the plan must change.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Offline-authored runbooks enter the live/replay required set and go red on a correct subject | architecture A1, experiment B1 | QE3 places every in-scope authored check; corpus subjects carry `--offline` settings (`subjects/*/subject.json`); LR8–LR14 have no mode field | accept: per-runbook modes, default offline only |
| 2 | Planted-secret file probe cannot observe without confinement, so live/replay `pii-secret-hygiene` is always HARNESS | staff (Blocker), architecture A6, test T2 | QP1 always places it; QP11's fourth condition needs QH27's kill | accept: QP10–QP13 leave the live/replay required set |
| 3 | A key-leak scan with no containment cannot soundly credit `pii-secret-hygiene` | architecture A5, security, experiment M5 | 1.1 lets only the confinement-backed probe credit; the owner ruled "keep crediting, state scan bounds" in the doc review, before this evidence | owner decision (re-raised with new evidence) |
| 4 | Replay re-derives exchange classes; canaries undistinguished | experiment B2, staff, architecture A12, test T9 | LR40 covers remote-failed only; LR42 does not name its canary against LR34's | accept: replay keeps recorded class; two distinct canaries |
| 5 | No known-good green, repaired twins or named-check reds in the success criteria | test T1, experiment M6 | success criteria list only guard-fires cases | accept |
| 6 | Relay inside `pql` changes the frozen darwin dependency list and the launcher | staff, architecture A2 | `cmd/pql/hidden*.go` runs `__pql_launcher` from the same binary; `importguard_test.go:202,225` | accept; the round-1 assumption text is wrong. Packaging is an owner decision |
| 7 | Discovery runs unconfined with the key and network | security, staff, test T4, agy SEC-4 | QD6's limit rests on "full confinement, in an empty home" | accept: discovery gets no key and a refusing relay |
| 8 | Other confinement-dependent rules (QH24 known-fast control, QA1, QA4/QH17, QH8, QD2) have no live reading | staff, test T3, architecture A13, experiment M4 | QO4 makes red depend on QH24, which runs under confinement | accept: 1.2 gives each a live/replay reading; an unconfined known-fast control |
| 9 | Upstream origin undeclared, unpinned and outside the approval | security, agy SEC-2/SEC-3, staff | LR9 declares only the setting; LR20's digest lists no destination | accept: declared https origin, relay never follows redirects, digest binds origin, credential names, mode, scope, subject-file and binary digests |
| 10 | A credential the engine did not supply is forwarded upstream | security | LR23 has no class for a foreign value | accept: foreign-credential class, never forwarded; key-unset arm forwards nothing |
| 11 | Relay not loopback-bound, no capability prefix or Host check | security, agy SEC-2 | LR22 silent | accept; the per-invocation prefix also gives attribution (#13) |
| 12 | A relay fault reads as a subject fault | architecture A4, experiment M3 | LR22 classes only upstream failures | accept: relay faults map to `harness_fault` |
| 13 | Exchanges not attributed to invocations; process and MCP lifetimes undefined | architecture A3, staff | no row | accept |
| 14 | Absolute URLs and redirects to the upstream origin bypass the relay and give false reds | staff, architecture A7 | plan's Dependencies claims not-measured but no row delivers it | accept, plus a pre-drafting fact check |
| 15 | Exchange equality undefined; volatile response parts not declarable | PM P1, staff, test T10, experiment m2 | LR13 covers request parts only | accept |
| 16 | QA3 reading for recorded requests and responses | staff, test T11, architecture A14, experiment M1 | QA3: "uses any of the subject's captured output" | accept: responses may credit; request-derived values are non-crediting; completeness needs a request assertion or a response-proved end |
| 17 | LR25 never reds a hang and lacks a host control | test T5, experiment M4 | subtraction rule as written | accept: subject-time budget with the deadline extended by the union of outstanding time |
| 18 | Repeated declared-safe writes get 409s and give false reds | test T8, architecture A9 | LKD4 repeats writes; 4xx is "answered" | accept: "safe" means repeat-safe; otherwise once per grade |
| 19 | No order for the new reasons; LR24 can hide a leak | test T6, staff | 1.1 §2 fixes an order the plan does not extend | accept: leak first |
| 20 | Masking list inherits 1.1's canary-shaped encodings | security, agy SEC-1, privacy | `credit-and-routes.md` §4; QE18's 8-byte floor | accept: 1.2 defines its own list, decodes content-encoding, masks every declared credential and auth headers and cookies |
| 21 | Real-home guard misses WAL and config-directory entries; "real home" undefined | test T14, agy SEC-5, privacy | QP8 already treats side files | accept |
| 22 | Recording set has no identity or completion marker | architecture A8, security, agy SEC-9 | LR41 checks version, masking, completeness, base path only | accept: content digest written last |
| 23 | Replay recording key unstated | PM P2 | LR38 says "within each check" | accept: key by invocation identity, stated in LR38 |
| 24 | Success can close on an all-not-measured live grade | PM P3 | phase 4's done-when required a judged dimension | accept |
| 25 | Writers declared not safe and unfilled declarations have no failing case | PM P4, test T4/T13 | guard list omits LR11, LR14 | accept |
| 26 | Phase 5 warning covers only the seal | PM P5, staff | LR47 as amended in round 1 | accept: stop date and a named cut list |
| 27 | Real recordings can land in the repository; synthetic undefined | privacy, security, agy SEC-9 | LR18 is a promise; `scan.sh` cannot see private hosts or data | accept: engine refuses a git working tree for non-synthetic recordings; gate test that tracked recordings are synthetic; 0700/0600 |
| 28 | LR34 stimuli: no manipulation check; fallback on server errors; Retry-After; faults forwarded | experiment M2, security | LR34 as written | accept |
| 29 | Unmasked key on disk before the scan; used homes kept | security | LR17's scan-then-keep order | accept |
| 30 | Retention: no delete path | privacy | LR4, LR41 | accept (Minor-weight row) |
| 31 | "Safe" writes may reach third parties | privacy | LR11 | accept: definition of safe |
| 32 | LR10 applies to replay; exit codes for new refusals | PM, staff, test T16/T17 | LR10 vs LR42; QE16 closed table | accept |
| 33 | Predecessor-engine sentence conflicts with requirements.md "Parity with the predecessor engine's outputs" | PM P18 | that line excludes output parity, not capability | reject: no conflict; the sentence is the owner's framing |

Minor and Low findings not listed above are carried into the revision where they touch a row being rewritten; the rest are deferred to the collection 1.2 drafting round.

## Gate status

Not passed. Blockers 1, 2, 4 and 5 and every accepted Major must be resolved in the plan, and items 3 and 6 need the owner's ruling, before a second round.

## Owner rulings after round 1

- Disposition 6 (relay packaging): the relay lives inside `pql`, with new macOS launcher evidence (plan LKD15, LR53). Chosen over a separate relay executable.
- Disposition 3 (key-leak crediting): the probe keeps crediting `pii-secret-hygiene`, with the scan widened and failing closed, and the scorecard stating that writes outside the scanned places are unseen (plan LKD16, LR32). Chosen over a non-crediting probe.

## Revision after round 1

The plan was rewritten to resolve every accepted disposition: LKD15 to LKD18 added; LR7, LR9 to LR11, LR13 to LR25, LR29, LR30, LR32 to LR34, LR37, LR38, LR40 to LR42, LR45 and LR47 rewritten; LR48 to LR55 added; LAE10 to LAE16 added; success criteria rewritten (control arm, named-check reds, one-input twins, per-behaviour judged check); Dependencies corrected (the import guard covers all of `cmd/pql`). Repository citation test (`internal/docrefs`) passes.

## Round 2

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-architecture-reviewer, peer-security-reviewer (fresh instance), agent-quality-lab:peer-experiment-reviewer. All runtime=claude. Product manager and privacy not re-run: their accepted items (dispositions 23 to 27, 30, 31) are checked by the staff, test and security lenses this round. No different-model pass this round.

### Round 2 verdicts

- peer-staff-software-engineer-reviewer: proceed after addressing Blockers (1 Blocker, 7 Major, 11 Minor, 3 Nit).
- peer-test-reviewer: trustworthy after fixing Majors (0 Blocker, 7 Major, 8 Minor, 1 Nit).
- peer-architecture-reviewer: build after addressing Majors (0 Blocker, 7 Major, 9 Minor, 1 Nit).
- peer-security-reviewer: ship after fixing Medium (0 Critical, 0 High, 6 Medium, 5 Low, 3 Info).
- agent-quality-lab:peer-experiment-reviewer: not yet sound (1 Blocker, 10 Major, 10 Minor, 1 Nit).

Every reviewer confirmed round-1 Blockers 1, 2 and 4 resolved, and the owner rulings written as ruled. The round-1 dispositions left partly resolved are 5, 13, 14, 16, 17, 18, 23 and 24, which are carried into the table below.

### Round 2 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R2-1 | Success criteria require three defect forms to be red (writes the real home, ignores `--help` on a writer, more calls than declared) that rows make not-measured or give no verdict | staff (Blocker), test F1, architecture A6, experiment X3 | LR16, LR29/LAE12 and LR21 as written; judge C2 gives Unobserved, never Failed | accept: split into red forms and not-measured-cause forms with green twins; over-calling is reported, not judged |
| R2-2 | LR51's shortfall against declared calls makes truncation, every LR34 arm and closed-port not-measured; one figure serves cost and bypass | experiment X1 (Blocker), test F3, staff, architecture A2 | LR11 one figure; LR51 "fall short of its declared calls" | accept: declared minimum and maximum calls; LR34 arms exempt; response-proved incompleteness decides first |
| R2-3 | LR51 fires on any absolute self-link in a response | staff, architecture A2, experiment X2 | LR51 "carries an absolute URL"; fake API serves absolute next links while the known-good form must be green | accept: fire only on a redirect to the origin or a declared followed part with no relayed follow-up |
| R2-4 | MCP tool calls cannot carry a per-invocation path segment; replay key undefined for tool calls and probes | test F4, staff, architecture A3/A10, experiment X7 | server takes its base once (LR12, LR50) | accept: serialized tool calls, attribution by call window; replay keys for tool calls and generated probes |
| R2-5 | LR14 "discovery included" contradicts LAE12 and triggers QD4's cascade | test F2, staff, architecture A8 | QD4 `collection-rules.md:191` | accept: a help request against the refusing relay is not a run |
| R2-6 | LR30's "proves completeness" cannot be fixed before collection; any request assertion unlocks credit | test F6, staff, architecture A4, experiment X13 | QA3 `collection-rules.md:266` "fixed from the subject file before collection" | accept: structural credit conditions (an assertion pinning the request sequence, or a declared end-of-data marker); pair each condition with its dimension |
| R2-7 | Leak scan misses the canary bad key and other values the engine placed | test F5, staff, experiment X19 | LR32 "any declared credential" | accept: every value placed in a credential variable |
| R2-8 | Whole-grade key-leak check is voided by any remote failure anywhere in the grade | staff | LR24/LR50/LR52 read literally over every invocation | accept: LR24 and LR51 do not apply to the key-leak check; order of LR16 vs leak stated |
| R2-9 | Real-home guard: an absent path vs unreadable metadata; concurrent real use | test F7, staff, architecture A12 | LR16 silent on absence | accept: absence is a recorded state; plan tells the owner to quiesce the real subject |
| R2-10 | Launcher evidence: undefined content, sealed carry-forward made conditional, no fallback | test F12, security S6, staff, architecture A7, experiment X20 | QR2 `release-gate.md:37-43`; `importguard_test.go:198-235` | accept: evidence is the published confinement suite on the relay-carrying commit before 1.2 seals; a failure returns LKD15 to the owner |
| R2-11 | LR25: no ceiling on the extended deadline; unreachable branch; real Retry-After backoff punished | architecture A1, staff, experiment X4/X15 | QO4 `collection-rules.md:149-153` ends every invocation at its budget | accept: absolute ceiling; a recorded Retry-After up to a cap counts as outstanding; over budget with any remote-failed exchange is not-measured |
| R2-12 | Run-once writers make green unreachable and give a false red in the anchor-confirming grade | architecture A5, experiment X8 | remote state persists between grades | accept: per-grade nonce in declared writer arguments, treated as volatile; single run feeds every generated check that reads one invocation |
| R2-13 | Non-interactive approval digest is reusable | security S1 | digest has no nonce (LR20) | accept: single-use nonce from the plan-only run |
| R2-14 | Relay's outbound connection follows `pql`'s proxy and CA variables | security S2 | LR15 strips them for the subject only | accept: direct dial, system roots, test root only in a test build |
| R2-15 | Undeclared auth headers forwarded upstream | security S3 | LR23 checks declared locations only | accept: undeclared `Authorization`, `Proxy-Authorization`, `Cookie` are foreign |
| R2-16 | `pql`'s own stderr and report not masked | security S4 | LR17's list of places | accept |
| R2-17 | "Synthetic" is self-declared by a loopback origin; worktree detection unspecified | security S5, staff, architecture A14 | LR9, LR18 | accept: positive fake-API identity plus synthetic credentials; ancestor `.git` file or directory after resolving links |
| R2-18 | Records "in a location the owner names" conflicts with QE17 | staff | QE17 `collection-contract.md:256` | accept: records stay in the store; only recordings live outside |
| R2-19 | LR38 credential states omit the supplied key; replay's canary bad key | test F9, staff, architecture A9, experiment X12 | LR38, LR42 | accept |
| R2-20 | Answered 4xx from remote-state drift gives a false red; LR24 over-blocks request-only predicates | experiment X5 | LR22 classes 404/422 as answered | accept |
| R2-21 | A 401/403 on an invocation given no key is charged to the subject | experiment X6 | LR23 "no declared credential location carried the supplied key" | accept: subject's own result only when the key was given and not sent, or in the canary bad-key arm |
| R2-22 | Masking short values changes outcomes; short credentials flood leak reds | experiment X9, architecture A16 | 1.1 guaranteed masking never changes an outcome (`collection-contract.md:257`) | accept: computations read exchanges unmasked in memory; non-secret credential parts; detection floor |
| R2-23 | Scan bounds make a large real store HARNESS on every grade | architecture A11, experiment X10 | QP13 16 MiB per file (`collection-rules.md:255`) | accept: bounds sized from the declared store |
| R2-24 | No independent mutant source (private half) for 1.2 | experiment X11 | `CONCEPTS.md` "Private half"; collection 1.0/1.1 practice | owner decision |
| R2-25 | Owner sign-off can close all four behaviours unmeasured | test F13, staff, experiment X21 | success criteria | owner decision |
| R2-26 | Ids: origin not keyed; relay prefix and port must stay out; "declared live environment value" ambiguous | experiment X17, test F10, staff | LR3 | accept |
| R2-27 | QE17, QR3 and QE23 require a named or flagged standing | architecture A17 | `release-gate.md:45`, `collection-contract.md:256` | accept: a "no confinement standing" value |
| R2-28 | LR6 vs LR49 wording | architecture A15 | — | accept |
| R2-29 | LR34: no check the injected fault was served; retries not planned; arms underspecified | test F8, staff, architecture A13, experiment X19 | LR19, LR34 | accept |
| R2-30 | LR40 drops LR24's answered-retry exception | test F11 | — | accept |
| R2-31 | LR48 makes a comparison not-measured, which the judge decides | staff | judge §11 B1 | accept: refuse the baseline with an exit code |
| R2-32 | LR43's live outcomes must live inside the recording set | staff | R27 | accept |
| R2-33 | Replay computations should read the exchanges actually served | experiment X14 | LR30 | accept |
| R2-34 | LR26 naming optional gives a false red | experiment X16 | — | accept: required for crediting determinism and idempotency |
| R2-35 | Discovery's new cause cascade unspecified | experiment X18 | QD4/QD5 | accept: discovery alone |
| R2-36 | Requests on an ended invocation's segment; detached descendants | security S7, architecture | 1.1 killed setsid only under confinement (`confinement.md:28`) | accept: refused and recorded; detached descendants a stated limit |
| R2-37 | Credential-file exclusion from the leak scan is unbounded | security S8, staff | LR32 | accept |
| R2-38 | Recording sets read with links or special files | security S9 | LR41 | accept |
| R2-39 | Prefix randomness, home permissions, stale homes after a hard kill | security S10 | LR15, LR22 | accept |
| R2-40 | Undecodable content encoding; response-issued tokens | security S11, architecture | LR17 | accept |
| R2-41 | No repository secret holds a real credential; no non-synthetic grade in any workflow | security S12 | LR55 | accept |
| R2-42 | Unconfined computations are an unstated regression from QA4 | security S14 | Dependencies | accept: stated |
| R2-43 | `CONCEPTS.md` omits the foreign class | security S13, staff, architecture | `CONCEPTS.md:73` | accept |
| R2-44 | Fake API needs test-only seams; 1.1 corpus must pass on the relay-carrying binary | test F14/F15 | success criteria | accept |
| R2-45 | Cut list removes a validity control first | experiment X22 | LR47 | accept: replay CI lane first |
| R2-46 | Plan-only path needs the key's value | staff | LR10 | accept |
| R2-47 | LR13 "each check it affects" undefined | architecture A16 | — | accept |

### Round 2 gate status

Not passed. Two Blockers (R2-1, R2-2), all accepted Majors and Mediums, and two owner decisions (R2-24, R2-25) are open.

## Owner rulings after round 2

- R2-24: collection 1.2 gets a private half, as 1.1 did (plan LKD19, LR56).
- R2-25: phase 5 closes only when all four behaviours are judged, live and in replay; no sign-off substitutes (plan LKD20).
- New owner direction: live and replay grading must reach at least parity with the predecessor engine's live testing. A read-only audit of the predecessor (kept outside the repository; no code copied) found gaps closed by plan LKD21, LR57, LR58 and additions to LR5, LR18, LR32 and LR33.

## Revision after round 2

Every accepted round-2 disposition was applied; LKD19 to LKD21, LR56 to LR58 and LAE17 to LAE20 added; `CONCEPTS.md` lists the foreign class. Citation test passes.

## Round 3

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude); peer-security-reviewer different-model pass (runtime=agy, against a throwaway clone holding the current plan text, since the plan is uncommitted).

### Round 3 verdicts

- peer-staff-software-engineer-reviewer: proceed after addressing Blockers (1 Blocker, 8 Major, 10 Minor, 2 Nit). Round-2 dispositions applied; four partly (R2-4, R2-8, R2-23, R2-47).
- peer-test-reviewer: trustworthy after fixing Blockers (1 Blocker, 10 Major, 7 Minor, 1 Nit). Round-2 dispositions all present.
- agent-quality-lab:peer-experiment-reviewer: not yet sound (1 Blocker, 9 Major, 5 Minor, 1 Nit). Round-2 dispositions all resolved as written.
- peer-security-reviewer, different-model (agy, gemini-4-neon-high, rc 0, body 23641 bytes): ship after fixing High (3 High, 6 Medium, 3 Low, 1 Info).

The new defects sit almost entirely in the rows added for parity (LR57, LR58, the LR32 shape scan, the LR33 forced budget) and in LKD20.

### Round 3 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R3-1 | LR57 credits `response-correctness` and `completeness-signaling` outside LR30's conditions; a first-page or wrong-filter sync goes green | experiment (Blocker), staff (Blocker), test | LR30 vs LR57 as written | accept: LR57 credits only under LR30; the sync declaration supplies the pinned request sequence, an end-of-data marker or an engine enumeration (R3-4) |
| R3-2 | LR57's list, search and count commands may read the API, so a corrupt store passes | test (Blocker), experiment, staff | LR29 drops offline settings; corpus subjects read the store only via `--offline` (QS7) | accept: declared store-only arguments; any relayed request from those invocations makes the check not-measured |
| R3-3 | "No other" vs seed, truncating list, set vs multiset; key path in output undeclared | experiment, test, staff | LR35 "seed plus one application" | accept |
| R3-4 | Replacing the predecessor's independent enumeration loses first-page detection when no marker exists | experiment | predecessor's sync audit enumerates upstream keys independently (private audit) | accept: optional engine enumeration before and after the sync; a key in both and missing from the store is red; a key in one only is drift |
| R3-5 | LR58 determinism: holds on empty or identical failures; volatile output parts undefined; self-agreement; relay URL echoed | experiment, test, staff | C3 `rulebook.md:104`; `credit-and-routes.md:33,53`; QA3 | accept |
| R3-6 | Generated probes in live have no arguments (FN-2 trap) | staff | `conformance-collection-1.1-findings.md` FN-2 | accept: per-command live arguments |
| R3-7 | Volatile parts scoped by runtime behaviour; ids fixed before collection | staff | QE3 | accept: declared per command or tool |
| R3-8 | Generated checks on a not-remote-safe writer stay required, blocking PASSED | staff | QP1; D4, V2 | accept |
| R3-9 | LR51's unfollowed-link signal fires on correct early stops | test, staff | LR51 as written | accept: positive evidence only |
| R3-10 | Secret-shape scan reds on API data; shape matches not masked | experiment, test, staff, agy S9 | LR32, LR17 | accept |
| R3-11 | Forced budget with no precondition the result exceeds it | experiment, test, staff | LR33 | accept |
| R3-12 | LKD20 met by checks that read no response; stop date undefined; closure facts unchecked | experiment, test, staff | LR35 maps behaviours to dimensions only | accept: qualifying check per behaviour; stop date returns scope to the owner; three more pre-drafting facts |
| R3-13 | LR24's drift sentence contradicts LR23/LAE7; vacuous over no assertions; 3xx/304 | test, experiment, staff | `rulebook.md:10` "every" over an empty set | accept |
| R3-14 | "The computation fails" makes LAE13's red `computation_failed` | test | QA6 `collection-rules.md:283-287` | accept: the engine checks the marker as part of the predicate |
| R3-15 | "Red on no other check" cannot hold; write expected red sets | all three Claude lenses | — | accept |
| R3-16 | Private half: catalogue author not independent; scope omits crediting, LR16, LR32, LR57, LR58 | experiment, test, staff | LKD19's own rationale | accept: authored by a different model; digest recorded before the build merges |
| R3-17 | LKD21 parity has no acceptance criterion; known predecessor false greens | test, staff, experiment | `docs/requirements.md:48` | accept |
| R3-18 | MCP: server-start replay key; key-leak exemption from LR50; background exchanges after start; one process holds the credential for all tools | staff, agy S4, test | LR38, LR50 | accept |
| R3-19 | Scan bounds sized from an undeclared store size | staff | QS9 declares a path only | accept |
| R3-20 | Synthetic rule: gate test reads masked values; may pass vacuously; loopback `http` with a real key | staff, test, agy S6 | LR9, LR18 | accept |
| R3-21 | LR41 omits the upstream origin | staff, agy S12 | — | accept |
| R3-22 | LR53 evidence can go stale before the seal | staff | — | accept |
| R3-23 | LR34 arms skip no-credential commands; fallback signal undefined; LR58 fallback stimulus and key | staff, test, experiment, agy S10 | — | accept |
| R3-24 | Anchor confirmation needs a second paid live grade | staff | success criteria | accept: stated, approved separately |
| R3-25 | Coverage counts must come from the judge's output | test, staff | AGENTS.md "no rollups" | accept |
| R3-26 | A foreign key in a declared custom location is recorded unmasked | agy S1 | LR17 masks by value and by four header names | accept: mask every declared credential location by location |
| R3-27 | Computations receive unmasked exchanges with real credentials | agy S2 | LR17/LR30 after R2-22 | accept: credential locations removed and secret values masked before computations; non-secret parts passed as is; delivered by pipe |
| R3-28 | Go 1.27 honours `SSL_CERT_FILE`/`SSL_CERT_DIR` on macOS | agy S3 | go1.27.4 package `crypto/x509`, file `root.go` lines 136-149 | accept |
| R3-29 | Nonce not engine-issued or atomic; digest omits seed, computations, declared files | agy S5 | LR20 | accept |
| R3-30 | Dot segments in relay paths | agy S7 | LR22 | accept |
| R3-31 | Sampled API values passed as CLI arguments (option injection) | agy S8 | LR57 | accept |
| R3-32 | MCP raw frames and stderr unscanned; credential file not checked as a regular file | agy S9 | LR32 | accept |
| R3-33 | Decoded size unbounded | agy S11 | LR22 | accept |
| R3-34 | Background MCP exchange during a call is charged to it | test | LR50 | accept: stated limit |
| R3-35 | `CONCEPTS.md` wording on remote failures and replay | staff | `CONCEPTS.md:73,77` | accept |
| R3-36 | A literal declared environment value may collide with a credential variable | agy | QS7 collision rule | accept |
| R3-37 | Search field, sample size, nonsense query semantics undeclared | experiment, test | — | accept |

### Round 3 gate status

Not passed. Three Blockers (R3-1, R3-2 and the LR57 cluster around them) and all accepted Majors and Highs are open. No owner decision is needed: each fix sits inside rulings already made.

## Revision after round 3

Every round-3 disposition was applied (R3-1 to R3-37), with LAE21 to LAE24 added and two `CONCEPTS.md` wordings corrected. Citation test passes.

## Round 4 (focused)

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude). Scope: the rows changed in round 3 (LKD20, LKD21, LR5, LR9, LR10, LR11, LR13, LR14, LR17, LR18, LR19, LR20, LR22, LR23, LR24, LR30, LR32, LR33, LR34, LR38, LR41, LR47, LR50, LR51, LR53, LR56, LR57, LR58, LAE21 to LAE24, success criteria) and their interactions with the rest. Pass rule: no Blocker or Major remains.

### Round 4 verdicts

- peer-staff-software-engineer-reviewer: proceed after addressing Majors (0 Blocker, 5 Major, 9 Minor, 2 Nit). 33 of 37 round-3 dispositions fully applied; R3-1, R3-4, R3-23, R3-27 partly.
- peer-test-reviewer: not passed (1 Blocker, 7 Major, 10 Minor, 2 Nit).
- agent-quality-lab:peer-experiment-reviewer: not yet sound (0 Blocker, 6 Major, 10 Minor, 2 Nit).

Every Major and the Blocker sit in rows round 3 rewrote: LR57's crediting and enumeration, and the rows it touches (LR30, LR32, LR33, LR34, LR51, LR58, LR17/LR30).

### Round 4 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R4-1 | LR57 "pinned, or marker, or enumeration" can unlock every check; a marker-only wrong-collection sync credits `response-correctness` | test (Blocker), staff, experiment | plan LR57 vs LR30 per-dimension pairing | accept: each check keeps its dimension's LR30 condition |
| R4-2 | Enumeration not proved complete; no replay key, no owner invocation, no failure rule; store membership undefined | staff, test, experiment | LR38, LR50, LR57 | accept: enumeration is an engine invocation, follows links to the marker or is declared unpaged, keyed for replay; unanswered → not-measured |
| R4-3 | Pinned page count turns data growth into a red | staff, experiment | LR30 "their count" | accept: pages until marker or no link; volatile query parts ignored |
| R4-4 | Shape exemption scoped to "that invocation" reds a synced token later listed | experiment, test | LR32 | accept: any recorded response of the grade |
| R4-5 | Forced-budget green twin contradicts `empty_target` (C2, D4, V2) | experiment, test | `rulebook.md:103,118` | accept: the check leaves the required set and is listed |
| R4-6 | LR51 shortfall rule fires on store-only, closed-port and help invocations, or is vacuous | experiment | plan LR51 | accept: minimum declared for invocations that reach the API; exemptions listed |
| R4-7 | LR34 fallback needs a source field in one arm but not another | staff, test | LR34, LR58 | accept: without a source field, a fallback success is not observed in every arm |
| R4-8 | LR17 vs LR30 on what computations receive | staff | plan lines 98, 124 | accept: LR30 points at LR17's delivery |
| R4-9 | Determinism required on commands that never reach the API, making PASSED unreachable | test | LR58 "read command" | accept: only commands that reach the API |
| R4-10 | Marker check inverted for truncation checks | test | LR30 | accept |
| R4-11 | Undeclared observables: seed keys, search key path, count path, truncation signal | test, staff | LR57, LR33 | accept |
| R4-12 | Sync semantics (removals) undeclared | experiment | LR57 | accept: declared, and a tenth pre-drafting fact |
| R4-13 | Run-once writer asymmetry; later-grade success | staff, test | LR11, LR14 | accept |
| R4-14 | Per-grade argument breaks replay keys | staff | LR38, LR11 | accept |
| R4-15 | Masks collapse distinct values; replay serves masks; entropy shapes | staff, test, experiment | LR17 | accept |
| R4-16 | Supplied secret below the detection floor | staff | LR32 | accept |
| R4-17 | LR5 per-behaviour counts overlap; one check closing two behaviours | staff, test, experiment | LR35 | accept: qualifying counts; one check, one behaviour |
| R4-18 | Auth can close with no real-API rejection | experiment, staff | LKD20 | accept: canary bad-key arm or LR23 401/403 required (flagged to the owner) |
| R4-19 | MCP: auth on every call, `tools/list` exchanges, exchanges between calls | experiment, staff, test | LR23, LR50 | accept |
| R4-20 | LR51 second signal needs a record key; LR13 link pointer stale | staff, test | — | accept |
| R4-21 | LR24 request chain undefined; next action for generated probes | experiment, test | — | accept |
| R4-22 | LR9 identity check in replay | test | LR21 | accept |
| R4-23 | LR58 silent fallback; unnamed reasons; segment in base URL | experiment, staff, test | — | accept |
| R4-24 | LR33 precondition without equal exchanges | experiment | LR26 | accept |
| R4-25 | Nits: six vs nine facts; CONCEPTS wording; LR34 "remote-safe command" | all | plan:262, CONCEPTS.md:73,81 | accept |

## Revision after round 4

Every round-4 disposition was applied (R4-1 to R4-25); new success-criteria twins and red forms added; LAE22 extended to replay. Citation test passes.

### Owner rulings after round 4

- LKD20 tightening kept: auth and errors closes only on a real-API rejection (canary bad-key arm or an LR23-judged 401/403); one check qualifies for one behaviour only.
- Next: a focused round 5 on LR57 and the rows round 4 changed.

## Round 5 (focused)

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude). Scope: LR57 and the rows round 4 changed (LKD20, LR5, LR9, LR11, LR13, LR14, LR17, LR23, LR24, LR30, LR32, LR33, LR34, LR38, LR50, LR51, LR58, LAE22, success criteria). Pass rule: no Blocker or Major remains.

### Round 5 verdicts

- peer-staff-software-engineer-reviewer: proceed after addressing Blockers (2 Blocker, 3 Major, 13 Minor, 2 Nit).
- peer-test-reviewer: not passed (0 Blocker, 6 Major, 10 Minor, 3 Nit).
- agent-quality-lab:peer-experiment-reviewer: not yet sound (1 Blocker, 4 Major, 10 Minor, 4 Nit).

All findings sit in round-4 fixes: LR33's forced budget, LR57's crediting and enumeration, and the scoping of LR34 and LR58.

### Round 5 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R5-1 | LR33 removes a check from the required set on evidence | all three (Blocker ×2) | R21 `docs/requirements.md:138`; QE3 `collection-contract.md:122` | accept: check stays required; fits → `precondition_unmet`; tool and arguments declared |
| R5-2 | LR57 completeness crediting depends on runtime ("carry", "credits nothing") | staff (Blocker), test, experiment | QA3 `collection-rules.md:266`; `rulebook.md:34` | accept: crediting by declaration; incomplete enumeration → `precondition_unmet` |
| R5-3 | "or signals truncation" credits a page-1 sync | experiment | LR57 (b) | accept: only the whole-set branch passes |
| R5-4 | Enumeration cannot end on a missing link, so it never completes on marker-less APIs | staff | R3-4's purpose | accept: ends on a page with no link part after linked pages |
| R5-5 | Sampled membership reintroduces a tolerance | experiment | LKD21 | accept: sample can only be red |
| R5-6 | Search and count cannot be declared absent | all three | LR12 precedent | accept |
| R5-7 | LR34 and LR58 source label run on commands that never reach the API | experiment, test | R4-9 scoped determinism only | accept |
| R5-8 | Sync that fails partway is judged | test, staff | QA7 precedent | accept: judged only on the sync's own success exit |
| R5-9 | Capped search reds | test, staff | LR57 search | accept |
| R5-10 | Wrong-collection marker-only form listed as red | test, experiment, staff | D7 | accept: stated limit; moved to green twins as non-crediting |
| R5-11 | LKD20 depends on three unstated facts (bad-key status, MCP tool reaching API, key unchanged) | staff | LR23, LR34, LR33 | accept: facts added (13); derived credentials in a declared response part forwarded |
| R5-12 | Behaviour assignment rule; MCP condition is a relay fact | all three | LKD20, LR5 | accept: fixed partition by family; structural MCP condition |
| R5-13 | Sync treatments: deletion signal, full refresh, seed cursor; seed computation; pinned sequence declaration | staff, experiment, test | — | accept |
| R5-14 | LR30 truncation check reds when data shrinks; declared limit as a stop | staff, experiment | — | accept |
| R5-15 | LR50 taint lands on the server start, not later calls | all three | — | accept |
| R5-16 | LR51: MCP results, seed keys | staff, test, experiment | — | accept |
| R5-17 | Replay per-grade value: reuse the recorded value | experiment | supersedes R4-14's "fresh value" | accept |
| R5-18 | Minors and nits: LR9 wording and canaries, LR14 order, LR17 not-secret masking, LR23 MCP 401, LR38 path, LR58 pairwise, CONCEPTS refusal wording, twin coverage | various | — | accept |
| R5-19 | Enumeration max page count; offset paging under concurrent writes | test | — | accept: declared maximum; stated limit |

## Revision after round 5

Every round-5 disposition was applied (R5-1 to R5-19). Citation test passes.

## Round 6 (narrow)

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude). Scope: LR33, LR34, LR57, LR58, LKD20, the Goal Capsule facts and the success criteria. Pass rule: no Blocker or Major remains.

### Round 6 verdicts

- peer-staff-software-engineer-reviewer: not passed (0 Blocker, 3 Major, 10 Minor, 1 Nit); every other round-5 disposition in scope holds.
- peer-test-reviewer: trustworthy after fixing Majors (0 Blocker, 3 Major, 8 Minor, 4 Nit).
- agent-quality-lab:peer-experiment-reviewer: not yet sound (0 Blocker, 6 Major, 10 Minor, 5 Nit).

First round with no Blocker. The Majors converge on five points in LR57, LR34 and LR58.

### Round 6 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R6-1 | Enumeration membership by sampled search makes crediting evidence-dependent | all three | QA3 `collection-rules.md:266`; `rulebook.md:34` | accept: enumeration credits by declaration; a truncating list makes it `precondition_unmet`; search fallback dropped |
| R6-2 | Enumeration ignores the declared deletion mark | all three | LR57 treatment | accept |
| R6-3 | Canary keys have no declared form; fact 11 tests a well-formed key | experiment, test | LR10, LR34, QP10 | accept: key form declared, canaries follow it; fact restated |
| R6-4 | Marker test reads the sync's last exchange in time | staff | LR57 (b) | accept: last page in page order of the paged record request |
| R6-5 | A sync that crashes after answered pages is never red (R22) | experiment (Major), staff (Minor) | R22 `docs/requirements.md:141`; QA7 `collection-rules.md:288-296` | accept: sync-run check on `execution` |
| R6-6 | Canary arm has no pass rule; "In every arm" excuses a rejected key | experiment (Major), test, staff | LR11 fallback kinds | accept |
| R6-7 | Source-label store run reds a correct non-success exit under a closed port | experiment | LR34 closed-port arm | accept |
| R6-8 | Placement "only when declared" needs explicit none (R21) for sync, forced budget, source field, pin, marker | test, experiment | R21 | accept |
| R6-9 | MCP closure with minimum 0; LKD20 assignment precedence; "remote-safe tool" for read tools | all three | LR11, LR51 | accept |
| R6-10 | Forced budget: which unbudgeted call; budget passed upstream | staff, test | LR33 | accept |
| R6-11 | Determinism "pairwise in order" fails on concurrent paging | experiment, test | LR58 | accept: paired by request |
| R6-12 | Facts: env key and home, unlimited list printing keys, paging shape, incremental sync, MCP calls during call; live-call facts need approval; floor order | test, staff, experiment | AGENTS.md Spending | accept |
| R6-13 | Derived-credential 401; injected exchanges outside LR23 | staff, experiment | LR23 | accept |
| R6-14 | LR14 run-once on a non-forwarded arm; canary second request | test | LR14, LR34 | accept |
| R6-15 | Success criteria: stale enumeration form; missing forms (5xx, closed port, search miss, absent-records treatment, enumeration red, source label missing, list reads API) | all three | — | accept |
| R6-16 | Nits: (b) ordering, floor set, cursor declaration, live-run success for label | various | — | accept |

## Revision after round 6

Every round-6 disposition was applied (R6-1 to R6-16). Citation test passes.

## Round 7 (verify only)

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude). Scope: confirm R6-1 to R6-16 and flag only a Blocker or Major in the sentences round 6 changed (LKD20, Goal Capsule facts, LR10, LR14, LR23, LR33, LR34, LR57, LR58, success criteria). Pass rule: no Blocker or Major.

### Round 7 verdicts

- peer-staff-software-engineer-reviewer: not passed (3 Major). R6-1 to R6-16: 15 resolved, R6-10 partly.
- peer-test-reviewer: not passed (2 Major). Same tally.
- agent-quality-lab:peer-experiment-reviewer: not passed (3 Major). Same tally.

No Blocker. Every Major sits in a sentence round 6 added.

### Round 7 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R7-1 | Sync-run check has no Held rule; "otherwise not-measured" blocks the known-good form; a redirected sync that exits 1 has no verdict | staff, test | plan LR57 sync-run sentence | accept: closed outcome set, LR24 and answered 4xx/5xx first, then red, then held |
| R7-2 | Sync-run check credits by default and can close LKD20's sync behaviour on an exit code | staff, experiment | LKD20 "a crediting LR57 check" | accept: sync closes only on a store check or idempotency |
| R7-3 | Second canary request refused with no class | staff | LR22 classes | accept: answered with the first rejection's status, classed injected |
| R7-4 | Forced budget passed upstream as a page size never judged (R6-10 part 2) | all three | LR33 prefix rule | accept: declared budget part; unbudgeted, budgeted, unbudgeted; requests compared outside it |
| R7-5 | Record floor hides a page-1 sync when a page is smaller than the floor | experiment | LR57 floor order | accept: marker predicate and enumeration red decided first; enumeration floor on keys both hold |
| R7-6 | 401 on a derived credential judged as the subject's own; session eviction by the harness's fresh homes makes it red | experiment | LR15 fresh homes; reverses part of R6-13 | accept: remote-refused with a named cause; refresh a stated limit |

## Revision after round 7

R7-1 to R7-6 applied, with matching success-criteria forms. Citation test passes.

## Round 8 (verify only)

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude). Scope: confirm R7-1 to R7-6 and flag only a Blocker or Major in the sentences round 7 changed (LKD20 sync clause, LR5, LR23 derived credential, LR33 forced budget, LR34 canary retry, LR57 sync-run check and floor order, success criteria). Pass rule: no Blocker or Major.

### Round 8 verdicts

- peer-staff-software-engineer-reviewer: not passed (2 Major). R7-1 to R7-6 resolved except R7-4's paged case.
- peer-test-reviewer: not passed (2 Major). R7-1 to R7-6 resolved.
- agent-quality-lab:peer-experiment-reviewer: not passed (2 Major). R7-1 to R7-6 resolved, R7-1 and R7-4 with gaps.

No Blocker. All three name the same two sentences.

### Round 8 verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R8-1 | Sync-run "closed set" overrides the causes that decide any check (relay fault, unmatched replay request, foreign credential, ceiling) and its 4xx/5xx branch drops LR24's carve-outs, hiding a failed pinned request and a subject's own 401 | all three | LR24, LR23, LR25, LR39, LR52, LAE7, R22 | accept: general causes first; failed assertion red first; then LR24 as written |
| R8-2 | Forced budget "match" forbids a budgeted call that stops paging earlier | all three | LR33 | accept: prefix rule; more requests or undeclared divergence → `precondition_unmet` |

## Revision after round 8

R8-1 and R8-2 applied, with red forms (key left out → 401 → exit 1; pinned malformed request → 400 → exit 1; exit 1 after a retried 503), a paged green twin for the budget, and not-measured forms for a derived-credential 401 and a relay stop. Citation test passes.

### Owner ruling after round 8

Run a final verify-only round 9 on the two round-8 sentences, then commit and open the docs PR whatever it finds; any Major still open is recorded here and carried to the collection 1.2 spec gate.

## Round 9 (verify only, final)

**Reviewers:** peer-staff-software-engineer-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer (runtime=claude). Scope: R8-1 and R8-2 only (LR57's sync-run sentence and LR33's forced-budget comparison) and the success-criteria forms added for them.

### Round 9 verdicts

- peer-staff-software-engineer-reviewer: not passed (1 Major). R8-1 and R8-2 applied.
- peer-test-reviewer: not passed (2 Major). R8-2 resolved; R8-1 partly.
- agent-quality-lab:peer-experiment-reviewer: not passed (2 Major). R8-1 and R8-2 resolved as written.

No Blocker. All three name the same sentence (LR57's sync-run order) and the same two defects. The forced-budget fix (R8-2) is confirmed by all three.

### Round 9 dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| R9-1 | The pinned assertion decided before LR24 includes LR30's continuation clause, so a sequence cut short by a remote failure (503 without an answered retry, a remote-refused 401/403, an answered 4xx) is red; LR24's 4xx rule becomes unreachable under marker-only paging; two not-measured forms become red | all three | LR30 continuation clause; LR24 "whatever its outcome" | applied, not re-verified: request mismatch first, then LR24 (its "held" = every request sent matched), then early stop with every exchange answered as red; LR30 and the floor-order sentence use the same split; forms added |
| R9-2 | LR22's exchange bounds missing from the sync-run check's general causes | test, experiment | LR22 "reaching a bound makes the checks that rely on it not-measured" | applied, not re-verified; form added |

## Gate outcome

Not passed as a clean round: nine rounds, the last three verify-only. Blockers fell to zero at round 6; distinct Majors fell from about 12 (round 4) to 6, 6, 2 and 2 (rounds 6 to 9), each round's Majors sitting in the previous round's fix sentences. Per the owner's ruling after round 8, the plan is committed with R9-1 and R9-2 applied but not re-verified. Both are carried to the collection 1.2 spec gate, which must verify LR57's sync-run order and LR30's continuation clause before 1.2 is sealed.
