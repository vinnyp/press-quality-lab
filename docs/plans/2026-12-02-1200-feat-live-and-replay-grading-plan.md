---
title: Live and Replay Grading - Plan
type: feat
date: 2026-12-02
topic: live-and-replay-grading
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Live and Replay Grading - Plan

Ids in this plan carry an `L` prefix (LR, LKD, LF, LAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective.** The owner can grade a printed CLI and its MCP server on what they do over the network: how they handle real API responses, how sync writes the store, whether MCP tools work against the real API, and how auth and error paths behave. A green still means everything required was measured and held, and a red still names a real defect.
- **Means.** Two opt-in grade modes, live and replay, specified as conformance collection specification 1.2 and built as the new phase 5, ahead of steering.
- **Product authority.** The owner ratifies collection specification 1.2 and the new requirements, and approves each live grade's planned count and cost before it runs. Steering, and the three two-way readings phase 4 deferred, are not active scope.
- **Open blockers.** None for planning. Facts about the owner's chosen subject are confirmed in U1, before drafting collection specification 1.2 begins, by a read-only look at the subject and, for the facts that need the API, by live calls the owner approves by count and cost first: its CLI and MCP server take their API base from one setting (LR9); its MCP server speaks over stdio, and whether it runs from the CLI's executable or its own (LR12, LKD24); that setting accepts a plain-HTTP loopback address with a port and path prefix; which response parts the subject follows as links (redirects, next-page links), and that it follows them through the base URL; the API reports failure through status codes; which response parts vary between identical calls (LR13); it needs a credential, and has at least one command that needs it and is remote-safe (LR34); it reads its key from an environment variable and finds its home through the environment; it has a sync command and a list command that reads the store alone, shows every record without a limit and prints each record's key, and which of search and count it has (LR57); whether the sync's paged responses carry a link part, an end-of-data marker or both, and whether the sync is incremental; how many records the owner's account holds, which 1.2's floor for LR57 is set without reference to; how its sync treats records (adds and updates only, removes those a response marks deleted, or removes those absent from the responses); the CLI sends a key of its declared form (LR10) unchanged, without rejecting it locally, and the API answers a key of that form that is invalid with a 401 or 403 (LR34); its MCP server has at least one tool whose remote effect is none or that is a remote-safe writer, that calls the API during the call, and makes no upstream call between tool calls (LR33, LR50); and it sends the supplied key unchanged, or only credentials a response issued in a declared credential part (LR23). These decide whether LKD20 can be met. If one fails, the owner sees the gap and its effect on the success criteria before any build starts.
- **Execution profile.** Two pull requests. PR1 carries the requirements and engine-plan amendments, collection 1.2, its corpus, the fake API, the synthetic forms and the engine, and is sealed at its merge (KTD1). PR2 closes the phase after PR1 merges. Code is built by coding agents in a dedicated worktree, each range gated by the peer-review gate; the specification text stays with the plan's author.
- **Plan authority.** Sealed specifications (judge 1.0, collection 1.1, and 1.2 once sealed), then `docs/requirements.md`, then this Product Contract, then the Key Technical Decisions, then the units. A unit overrides none of them.
- **Stop conditions.** Stop and return to the owner when:
  - a subject fact fails in U1;
  - U7's early launcher evidence fails (LR53);
  - G1 leaves an open Blocker or Major;
  - a sealed text can honestly be read two ways (`AGENTS.md`);
  - a live call would run without the owner's approval of its count and cost.
- **Who finishes.** The owner ratifies 1.2 and the new requirements, approves each live call plan, and merges PR1 and PR2. Merging needs the owner's explicit approval.

---

## Product Contract

### Summary

pql gains two opt-in grade modes beside today's offline grade. A live grade runs the subject unconfined against its real API, through an engine relay that records every exchange and judges the subject against what the API actually returned. A replay grade re-runs the same checks against those recordings, free and repeatable.

### Problem Frame

pql grades a CLI only offline, under a macOS confinement that blocks the network. Any network attempt makes a check not-measured. The printed CLIs it grades do their real work over the network: they fetch from a remote API, sync results into a local store, and serve MCP tools that call the API.

Phase 4 graded the owner's chosen subject this way. Its network-only commands were declared honestly and left as gaps (`docs/specs/conformance-collection-1.1-findings.md`, FN-2), and its MCP server was never started. The defects that matter most to an agent using such a CLI went unmeasured: a misread response field, a sync that duplicates rows, an MCP tool that fails against the API, a CLI that exits 0 on a rejected key.

The predecessor engine could test live, so a pql without it is a regression; the modes cover at least what it measured live (LKD21). Turning the network on is not enough by itself. An API outage would read as a CLI defect, changing remote data would read as nondeterminism, and an incomplete recording could pass a replay. Removing the confinement also removes what several 1.1 rules rest on. The modes have to keep the project's guarantee under those conditions.

### Key Decisions

- LKD1. **Live and replay grading is the new phase 5, before steering.** (session-settled: user-directed — chosen over folding it into the steering specification, doing it after steering, or running both in parallel: phase 4 finished about six weeks early, and the work fits before steering.) Governs LR47.
- LKD2. **MCP tool calls are check sources; CLI-to-MCP parity stays out.** (session-settled: user-directed — chosen over CLI-only now and over parity now: parity needs a new judge version.) Governs LR12, LR33.
- LKD3. **Network on, fresh home set by environment only, no sandbox, any OS.** (session-settled: user-directed — chosen over the real home, over no isolation, and over a network-allowed sandbox limited to macOS.) Computations lose 1.1's confinement too (QA4); that is stated, not hidden (LR30). Governs LR7, LR15, LR16.
- LKD4. **Remote writes run when the subject file declares them remote-safe, including the repeats generated probes make.** (session-settled: user-directed — chosen over never running remote writes, over running them only in the destructive scope, and over skipping remote writers in generated probes; the owner saw that probes repeat writes on the account.) Governs LR11, LR14, LR29.
- LKD5. **Cost is stated and approved, with no cap.** (session-settled: user-directed — chosen over a hard cap that stops the run and over no gate.) The time ceiling of LR25 bounds measurement, not cost, and does not reopen this decision. Governs LR19, LR20, LR21.
- LKD6. **The engine watches the traffic, and replay is built now.** (session-settled: user-directed — chosen over checks that hold for any data with no traffic view, and over the relay without replay.) Governs LR22, LR30, LR37 to LR44.
- LKD7. **Traffic that bypasses the base URL is a stated limit.** (session-settled: user-directed — chosen over confining replay, or replay and live, on macOS.) Governs LR5, LR39, LR51.
- LKD8. **A live grade is attended by definition, so R39's cap does not apply to it.** (session-settled: user-directed — chosen over ruling R39 steering-only and over capping unattended live grades: approving the exact printed plan is attended approval.) A single-use approval keeps that premise true (LR20). Governs LR20, LR46.
- LKD9. **The relay may inject labelled faults for error-path checks.** (session-settled: user-directed — chosen over real stimuli only, which would leave rate-limit and server-error handling unmeasured.) Governs LR34.
- LKD10. **The vehicle is conformance collection specification 1.2; the three phase-4 readings stay out of it.** (session-settled: user-directed — chosen over bundling the readings into 1.2 and over naming it 2.0.) A sibling specification cannot work: 1.1 accepts only subject-file version 1.0 and rejects extra fields, so it would break R15's single subject file. Governs LR45.
- LKD11. **New requirements are appended to `docs/requirements.md` after R42.** (session-settled: user-directed — chosen over a companion requirements document and over carrying them only in this plan and the specification.) Governs LR46.
- LKD12. **Judge 1.0 stays unchanged; a remote failure reports an existing closed reason with a cause beside it.** The judge's list of not-observed reasons is closed (rulebook §13), rule C2 passes any listed reason as given, and collection 1.1's QE12 already hangs causes and next actions under one reason. A new reason would mean judge 1.1 and a re-anchor of every baseline. Governs LR24, LR27, LR52.
- LKD13. **Live and replay checks use their own id scheme.** Collection 1.1 tags an offline invocation with no offline setting as tier `live` (QE9), and its id preimage has no mode key (QE2), so an offline baseline the user names (QE4) would compare as Same against a live result. A distinct scheme makes those entries Missing, which is not-measured. Separate baseline lanes alone guard only automatic selection. Governs LR3.
- LKD14. **The real-home guard reads file metadata only.** The engine never reads the contents of the real store or config, so the guard compares metadata, never contents. It cannot stop a subject that finds the real home without the environment from reading them; that is a stated limit. Governs LR16.
- LKD15. **The relay runs as `pql`'s companion executable, `pql-relay`, and `pql` itself stays free of TLS.** (revised 2026-12-02, owner ruling, after U7's early evidence run failed; first session-settled as the relay inside `pql`, chosen then over this separate executable so that `pql` stayed one binary.) U7 linked the relay's HTTP and TLS code into `pql` and ran the published confinement suite at commit 0fed44a on macOS 27.2 (build 26B123) with `pql-suite run --scale 1`: 11 of the 12 subject confinement tests passed none of their runs. `TestMacOSKnownFast` passes at d3e6b70, the commit before, and passes again with U7's footprint removed. The cause: on darwin, `crypto/tls` brings in `crypto/x509`, which adds the CoreFoundation and Security frameworks to the binary's load commands even when the code supplies its own root pool, and the launcher, which is `pql` itself under the subject profile, is killed while they load. So the relay, its upstream transport and its TLS set-up live in `cmd/pql-relay`, a second executable built from the same module and installed beside `pql`. `pql` starts it for each live or replay grade, checks its digest against the approved plan (LR20) and talks to it over pipes (KTD23). `pql` never links `internal/relay`, `crypto/tls`, `crypto/x509` or `net/http`, so its darwin dependency list stays close to 1.1's and the launcher loads what it loaded under 1.1. The import guard keeps forbidding those packages in `cmd/pql` on darwin, and a change to `pql`'s frozen darwin dependency list still needs LR53's evidence. The owner accepted two binaries to install and the amendment of LR22 and LR53 as the cost. Governs LR22, LR45, LR53.
- LKD16. **The key-leak probe credits `pii-secret-hygiene` within stated scan bounds.** (session-settled: user-directed — chosen over a non-crediting probe, which would leave the dimension uncovered so that no live or replay grade could be green or anchored; the owner confirmed this after the architecture review showed that 1.1 lets the dimension credit only because the confinement limits where the subject writes.) The scan is widened and fails closed (LR32), and the scorecard says that writes outside the scanned places are unseen. Governs LR29, LR32.
- LKD17. **Each runbook declares the modes it runs in; the default is offline only.** Authored checks written for seeded data under an offline setting turn red on a correct subject when run live without that setting, so a runbook enters a live or replay required set only when it says so. Governs LR29, LR49.
- LKD18. **Replay serves each exchange with the class the live grade recorded.** Working the class out again from the status code and the key replay sends would make a recorded bad-key refusal or an injected fault either never measurable or a false red. Governs LR40, LR42.
- LKD19. **Collection 1.2 has a private half.** (session-settled: user-directed — chosen over relying on the public corpus and the build review alone: one author writes the specification, the engine, the fake API and every defect form, and the relay, masking, attribution and replay matching are where code that fits the cases without following the rules would hide.) It is run as collections 1.0 and 1.1 ran theirs, as soon as the build merges. Governs LR56.
- LKD20. **Phase 5 closes only when all four behaviours are judged on the owner's chosen subject.** (session-settled: user-directed — chosen over requiring at least one judged behaviour with sign-off for the rest, and over letting sign-off cover all four.) Each behaviour needs a crediting check that the judge decides as Held or Failed, in the live grade and in a replay of it, and only these checks qualify: for response handling, a check whose expected value reads exchanges under LR30's conditions; for sync, a crediting LR57 check of the store (list, search, count or enumeration), never the sync's own run, or an authored idempotency check; for MCP, an `execution` check of a tool call declared with a minimum of at least one call (LR11), so LR51's shortfall rule guarantees an answered upstream exchange; for auth and errors, LR34's canary bad-key arm judged or a 401 or 403 judged under LR23, so the real API has rejected something. Checks are assigned by family: LR57 checks and the authored idempotency check to sync, LR33 checks to MCP, LR34 checks and any check judged under LR23 to auth and errors (that assignment taking precedence), authored tool-call checks to MCP, and every other qualifying check to response handling; closure combines the live grade's and its replay's per-check results. If phase 5 reaches its stop date (LR47) with a behaviour not judged, the owner rules on the scope; the phase never closes by default. Governs LR35, LR47 and the success criteria.
- LKD21. **Live and replay grading covers at least what the predecessor engine measured live.** (session-settled: user-directed — the owner asked for parity at least.) Parity means the predecessor's defect classes are caught, not that its verdicts are reproduced; its labelled false greens (`docs/requirements.md` on the predecessor's known false greens) are not carried over. An audit of the predecessor's live checks, kept outside the repository, found these gaps, now closed by LR57 and LR58 and additions to LR5, LR18, LR32 and LR33: generated sync checks of store against responses and against the subject's list, search and count commands; generated determinism and source-label probes; a forced small output budget for MCP truncation; a scan for known secret shapes; a coverage count on the scorecard; and a personal-data check on tracked recordings. Two of its features are reshaped, not copied: its independent enumeration of upstream records survives as an optional engine enumeration made before and after the sync, through the relay and in the plan, where only a record present in both counts (LR57); and its tolerance on sync completeness gives way to that exact two-sided comparison, which separates drift from loss without a threshold. Static comparison against a vendored API description and live probing while authoring a runbook are not live grading and stay out. Governs LR57, LR58.
- LKD22. **Collection 1.2 replaces 1.1 in the binary, and the 1.1 corpus is migrated by script.** (session-settled: user-directed — chosen over a binary that keeps writing 1.1 records for offline grades and 1.2 records for live and replay: one record version per binary, as the 1.0 to 1.1 move did.) Governs LR45 and the first success criterion.
- LKD23. **The relay rewrites a redirect's `Location` into the invocation's segment when it points into the declared origin and base path.** (session-settled: user-directed — chosen over passing every redirect back unchanged: real APIs redirect with absolute paths, which would leave the relay's prefix, be refused as unattributable and make every running check not-measured.) The relay still never follows a redirect, and it records both values. Governs LR22, LR51.
- LKD24. **The MCP server may run from its own executable.** (session-settled: user-approved — chosen over requiring the server to run from the CLI's binary: the owner's chosen subject ships its MCP server as a second executable, so a one-binary rule would leave its MCP behaviour unjudged and LKD20 unmet.) The subject file names that executable when it differs from the CLI's; it is copied, digested and approved like the CLI's binary. Governs LR12, LR20, LR43, LR44.
- LKD25. **A comparison that removes declared volatile parts is sized by what remains.** (session-settled: user-directed, from the plan's peer review — chosen over keeping the whole output's size and stating the gap on the scorecard: a declaration that marks a whole array volatile would leave nothing compared and still let determinism or idempotency hold.) A check that compares outputs or exchange bodies with declared volatile parts removed takes the size of the remainder as its target size (judge C3), so a comparison with nothing left is not observed with `empty_target`, never Held. Governs LR26, LR58.
- LKD26. **Deleting a recording removes its replay results by default, and its live results only when asked.** (session-settled: user-directed, from the plan's peer review — chosen over always removing the live grade's results, which would drop a paid anchor with every recording, and over never removing them, which would leave real response-derived output with no deletion path.) Every live record and live baseline entry carries the digest of the recording set its grade wrote. `delete-recording` removes the set, the replay records and the replay baselines tied to it; an explicit option also removes the live records and live baseline entries that carry its digest. The user guide states what stays until then. Governs LR48.

### Requirements

**Modes and labelling**

- LR1. The grade command takes a mode, separate from scope: `offline` (the default), `live` or `replay`; live and replay accept only the `conformance` and `conformance+destructive` scopes, and any other scope is rejected as usage.
- LR2. Live and replay grades claim the tier `live`; every target and the evidence of a live grade carry `live`, and every target and the evidence of a replay grade carry `replay`.
- LR3. Live and replay checks take their ids from a scheme the offline grade never uses, shared by live and replay. The preimage carries the declared upstream origin and base path and each declared volatile part (LR13). It never carries a credential value or a digest of one, the base-URL setting's value, the relay's port or path prefix, or the per-grade value of LR11; other declared environment values enter as QE2 says. Two live grades of one subject file give the same ids.
- LR4. The engine keeps one baseline per mode, ties a replay baseline to one recording set by its digest (LR37), and never selects another mode's or another recording set's baseline by itself; live and replay grades may be anchored under the judge's rules.
- LR5. Every live and replay scorecard and stored record states, as fields, the mode, that the filesystem was not confined and the home was set by environment only, and that traffic bypassing the base URL was not observed. It also states, from the judge's per-check results, how many checks were judged and how many were not measured per family, how many qualifying checks (LKD20) each behaviour has in that grade, by LKD20's definitions, and how many exchanges were recorded.
- LR6. The offline grade is unchanged for every runbook declared for offline, which every runbook is by default (LR49): R16's default-grade guarantee and AE9 still hold, a subject file's live declarations do nothing in an offline grade, and a version 1.0 file moved to the new version with live declarations added keeps its offline check ids.
- LR7. Live and replay grades are exempt from QO1 and from QR1's named or flagged standing; they run on any OS, and their records, baselines, scorecards and QE23 reports carry the standing value "none", which says that no confinement standing applies. Collection 1.2 gives every 1.1 rule that rests on the confinement (QA1, QA4 to QA6, QD2, QD6, QO3, QO4, QO6, QP10 to QP13, and QH2 to QH27) an explicit live and replay reading: a control that stands in for it, or a stated limit. An unconfined known-fast control stands in for QH24. QH3 (never as root) still applies.

**What the subject file declares**

- LR8. A new subject-file version holds the live declarations, so one subject file serves offline, live and replay grades (R15); collection 1.2 still reads version 1.0 files for offline grades, and the create command emits every live declaration as a placeholder.
- LR9. The subject file declares the base-URL setting through which both the CLI and its MCP server take their API base, and the upstream origin and base path the relay forwards to: `https`, with no user information or credential in it, except a loopback `http` origin for the repository's fake API, which is accepted only when every credential the grade supplies is one of the repository's synthetic values and the origin answers the fake API's fixed identity check before the subject starts; in replay, the identity facts the recording set holds (LR18) stand in for the check. The engine's canaries count as synthetic values. Without these declarations, a live or replay grade is refused before anything runs.
- LR10. The subject file names each credential by its environment variable and where it travels in a request (a header or parameter name), never its value, and may mark a part of a composite credential (such as a Basic-auth user name) as not secret: masked, but never scanned as a leak. A credential variable that the subject file's declared environment also sets is rejected. It also declares the key's form (a prefix, length and alphabet), which every canary follows. A missing name is a placeholder. In a live grade a named variable with no value stops the grade before the cost statement; the plan-only run (LR19) and a replay grade need no value.
- LR11. For each command and MCP tool, the subject file declares:
  - its remote effect (none or writes), and whether a remote writer is remote-safe;
  - whether a live run may write the local store (separately from the offline `writes` flag);
  - whether it reaches the API (its declared maximum calls is at least one) and, if so, its minimum and maximum calls per invocation, and its cost per call in one unit declared for the whole file;
  - whether it fails or falls back to the store when the network is down, and whether it falls back on server errors, rate limits, or both;
  - whether it needs the credential;
  - for a remote writer, the argument the engine fills with a fresh value for each grade, if it has one;
  - the arguments its generated probes pass in live and replay, if it needs any (QS7's offline settings do not apply there);
  - for a read command, the arguments that make it read the store alone, if it has them.

  An unfilled declaration keeps it from running live, and its checks are not observed with `placeholder_unfilled`. A writer is remote-safe only when its effect stays within data the owner's account controls, notifies no one else, and, with its per-grade argument filled, is the same with the same success when repeated within a grade and in a later grade. A writer whose effect differs on repeat within a grade even so may be declared remote-safe once, and then runs once per grade (LR14); it must still give the same success in a later grade.
- LR12. The subject file declares how to start the MCP server over stdio, from the subject's binary or from an MCP executable it names (LKD24), without a shell, and its calls per server start, or that the subject has no MCP surface; when that declaration is missing, the MCP checks are not observed with `placeholder_unfilled`.
- LR13. The subject file may declare, per command or tool, volatile request parts that replay matching ignores, volatile response parts that exchange equality ignores (LR26), volatile output parts that output comparison ignores (LR58), the response parts the subject follows as links (LR30, LR57), and an end-of-data marker in a paged response (LR30); and, for the whole file, a pacing interval between calls. A writer's per-grade argument (LR11) is always a volatile request part. A volatile part enters the ids of exactly the checks whose invocations are of that command or tool, a set fixed before collection, and is listed on the scorecard.
- LR14. A remote writer or MCP tool declared not remote-safe never runs in any family. A help request from discovery (QD2), made with no credential against the refusing relay of LR29, is not a run. No check of a runbook that uses such a writer, and no generated check whose only target is such a writer or tool, is in the live or replay required set; the scorecard lists those checks and why. A command or tool classed `destructive` still runs only in a scope that includes `destructive` (R16). A writer declared to run once runs once per grade: in the first authored runbook in declared order that uses it, if one does, or else in the first generated probe that needs it and is forwarded upstream; LR34's injected arms forward a retry upstream and so count as repeats. Every generated check that reads only that invocation's streams, exit and home is judged on that run; every other check that would repeat it leaves the live and replay required set and is listed on the scorecard, as for a writer that is not remote-safe.

**Isolation, credentials and privacy**

- LR15. The engine builds the subject's environment from nothing: a fresh throwaway home, mode 0700, with its config, data, cache and temporary directories inside it, the store path, the base-URL setting, the declared environment, the credential for a command or tool declared to need it, and a closed allowlist that 1.2 lists. Proxy, certificate, loader and engine variables are never passed, and a declaration that sets one is rejected. The MCP server shares the home of its runbook. Homes and staging files left by a run that was killed are removed when the engine next starts.
- LR16. Before the first subject process starts, and after the last one ends but before the judge is called, the engine compares the file type, inode, size, modification time and change time, read without following links, of the declared store, its `-wal` and `-journal` files, and every entry under the config paths the subject file declares relative to the home. It resolves them against both the home in the engine's environment and the account database's home. A path's absence is a recorded state: absent before and after is unchanged, and any other difference is a change. Any change, or metadata that exists but cannot be read, makes every check not-measured with the cause that the real home changed, naming the path relative to the home; a found key leak is decided first (LR52). The stated plan (LR19) tells the owner to stop other users of the real subject during the grade.
- LR17. The credentials reach only the processes that need them and the relay. Every value the engine places in a credential variable, the canary bad key included, is masked at any length everywhere `pql` writes or emits: recordings, records kept or rejected, causes, scorecards, both of its own streams and the QE23 report. Upstream errors are reported without their query string. The masking list is 1.2's own: 1.1's encodings, partial percent-encoding, JSON string escapes, base64 at every byte offset for a value of 8 bytes or more, and composite Basic-auth forms. Masking and its scan also read the text with whitespace and ANSI escape sequences removed, and base64 with its line breaks ignored, and they mask any run of at least 16 characters of a secret value the engine placed that holds at least 64 random bits of its declared form. Bodies are decoded from their content encoding before masking and scanning; a body in an encoding the engine cannot decode makes masking unconfirmed. Every declared credential location (LR10), whatever value it carries, the `Authorization`, `Proxy-Authorization`, `Cookie` and `Set-Cookie` headers, any response part the subject file declares as a credential, and every match of LR32's known secret shapes are always masked. Masking happens before any byte reaches disk; a scan, which leaves out the masks the engine wrote, confirms it before a file is kept; and an artifact whose masking cannot be confirmed is discarded and its recording marked unusable. Predicates read exchanges unmasked in memory. Computations receive exchanges through a pipe, never a file, with every credential location removed and every secret credential value masked; parts marked not secret are passed as they are, and are masked only in their declared location. Each distinct masked value gets its own mask within a recording set, so distinct values stay distinct. 1.2's list of known secret shapes holds only prefixed, structured shapes. Replay serves the recorded masks; where a mask stands in a part the subject reads, replay can diverge from live (LR43), a stated limit.
- LR18. Recordings of a subject that is not synthetic stay outside the repository in a location the owner names, written with mode 0700 directories, 0600 files and no links; records and baselines stay in the engine's store (QE17). The engine refuses to write a recording inside a git working tree, found by resolving links and looking for a `.git` file or directory at any ancestor, unless the recording is synthetic. A recording is synthetic only when its upstream was a loopback origin that answered the fake API's fixed identity check and every credential the grade supplied was one of the repository's synthetic values; the engine writes both facts into the recording set when it records them. A gate test recognises recordings by their content, not their names, requires at least the corpus's count of them, and fails on any tracked recording without both facts or holding an email-like value. The subject file may declare arguments that expose personal data; no generated probe sets them. Anything the repository says about a real grade is counts only.
- LR48. The owner can delete a recording set together with every record and baseline derived from it, and, by an explicit option, the live records and live baseline entries of the grade that wrote it (LKD26); naming a replay baseline whose recording set is gone is refused with a code from QE16's table and a next action.

**Cost and approval**

- LR19. Before the subject starts, the engine states the plan: for each command and tool, the planned invocations (with the remote-write repeats of LR29), the declared maximum calls and cost per call, the calls per MCP server start, the canary bad-key calls and the forwarded retries of LR34, the extra calls of LR33's forced budget and LR57's enumerations, the totals, and which remote writers run and how many times. Discovery makes no upstream call (LR29). The engine can state the plan, its digest and a nonce and exit without running anything. The nonce has at least 128 bits from a cryptographic source and is held as pending in the engine's store.
- LR20. Nothing runs without explicit approval of that exact plan, given interactively or by a non-interactive approval that names the digest of the whole stated plan, its totals and the nonce of the plan-only run. The digest covers each command and tool with its planned invocations, calls and cost per call, each remote writer with its run count, the upstream origin, the credential variable names and locations, the mode, the scope, the nonce, and the digests of the subject file, the binary and any MCP executable LR12 names, the seed, the computations and the declared files (QE2). A mismatch in any is refused; only a pending nonce the engine issued is accepted, and it is consumed atomically before the relay or the subject starts, so a second or concurrent use is refused; the approval is recorded with whether it was interactive or by digest; and the run has no cap and no stop for cost.
- LR21. After a live grade, the engine reports the calls observed through the relay, their cost at the declared prices and any overrun of the plan, and states that calls bypassing the base URL were not counted; an overrun is reported, never judged. In a replay grade the relay sends nothing upstream and no approval is needed; the scorecard states that requests bypassing the base URL are neither prevented nor observed, and that the engine supplied only canaries.

**The relay and remote failures**

- LR22. The relay runs as `pql`'s companion executable, `pql-relay`, which `pql` starts for the grade and checks against the approved plan's digest (LKD15), at the subject's base URL, with no TLS interception. It binds to loopback only, serves only a per-grade path prefix of at least 128 bits from a cryptographic source with a segment per invocation, and refuses any other `Host`, absolute-form requests and `CONNECT`. It refuses a path with a dot segment, raw or percent-encoded, and any path that would leave its invocation's segment or the declared base path. It dials the declared origin directly, ignoring every proxy variable, and verifies TLS against the operating system's roots only, ignoring `SSL_CERT_FILE` and `SSL_CERT_DIR` (which Go honours on macOS too); a test root exists only in a test build, and a gate test shows a release build rejects it whatever those variables say. It answers injected faults itself without forwarding, never follows a redirect (it passes the redirect back, rewriting a `Location` that points into the declared origin and base path into the invocation's segment and recording both values, LKD23), and bounds each exchange's size, before and after decoding its content encoding, and each recording set's size; reaching a bound makes the checks that rely on it not-measured. It records every exchange and classes each one as answered, remote-failed (a 5xx, 429 or 408, an upstream timeout, refusal, reset or TLS failure), remote-refused (LR23), injected (the engine's own stimulus), foreign (LR23), or unmatched (replay only). A request the relay refuses before forwarding, for its `Host`, form, path or segment, or because it cannot be attributed (LR50), is not an exchange and takes none of these classes: it is kept as a refusal record, and the checks it touches are not-measured.
- LR23. A 401 or 403 is judged as the subject's own result only when the invocation was given a key and no declared credential location carried it, or when the request carried the canary bad key of LR34. Otherwise it is remote-refused: on a request with the supplied key in its declared form, and on any request of an invocation given no key. A request carrying a credential the engine did not supply is foreign: in a declared location with any other value, or in an `Authorization`, `Proxy-Authorization` or `Cookie` header the subject file does not declare. A value that a recorded response of the grade issued in a declared response credential part, sent back in a declared credential location, is the subject's own derived credential: forwarded and masked, never foreign; a 401 or 403 on a request carrying it is remote-refused, with a cause naming the derived credential, because the engine cannot tell expiry from revocation; refresh handling is a stated limit. This rule classes forwarded exchanges only; an injected exchange is judged by its arm (LR34). A 401 or 403 on a tool call declared not to need the key is remote-refused. The server process holds the credential for its whole runbook, which the scorecard states; the supplied key sent during a tool call declared not to need it is recorded and listed, not foreign. The relay never forwards a foreign request, records it masked, and makes the check not-measured with that cause.
- LR24. A check with any remote-failed or remote-refused exchange is not observed with `precondition_unmet` and a cause naming the exchange, whatever its outcome would have been, unless every remote-failed exchange was followed by an answered retry of the same request. This rule does not apply to a check whose predicate reads only recorded requests (LR31), nor to the key-leak check (LR32). A request chain is a request with its retries and the redirects the subject followed. A check that expects its step to succeed, whose step carries at least one request assertion (LR31) that held, and whose request chain ended in an answered 4xx that LR23 does not judge as the subject's own result, is not-measured with the cause that the remote state differs from what the check expects. Without a request assertion such a check is judged, and its cause's next action suggests adding one, or, for a generated probe, checking its declared live arguments.
- LR25. A check's time budget measures the subject's own time. Its deadline is extended by the union of the intervals in which an upstream request was outstanding, or in which a `Retry-After` delay from a remote-failed or injected exchange was due (each delay counted up to a cap 1.2 states), plus the relay's own time. The extended deadline never passes an absolute ceiling: the budget plus the declared maximum calls times a per-exchange bound 1.2 states. Over budget is red only when the unconfined known-fast control kept within its bound on that host and the check had no remote-failed exchange; otherwise it is not-measured with the cause that the remote side was slow. Reaching the ceiling ends the invocation and makes its checks not-measured with that cause.
- LR26. Two exchanges are equal when their status and their bodies, without the declared volatile response parts, are the same; headers are not compared. A check that relies on two exchanges being equal (determinism, idempotency, a repeated run) names them; only a check that names them credits `determinism` or `idempotency`. Such a check takes as its target size the size of what it compares once the declared volatile parts are removed (LKD25): the compared outputs outside the declared volatile output parts when it compares outputs (LR58's determinism, an idempotency check on what the subject's commands show), and the compared bodies outside the declared volatile response parts only when it compares the exchanges themselves. A comparison with nothing left is not observed with `empty_target`, never Held. When they differ, the check is not-measured with the cause that the remote data changed; its next action is to declare the varying part volatile (which re-ids the check and needs a new anchor) or to record live again, since a replay of that recording reproduces the change.
- LR27. Each cause carries a next action in QE12's form, restated for `precondition_unmet` per cause instead of 1.1's single seed-the-data text; causes appear in the stored record and scorecard and never in the judge's input.
- LR28. An incidental remote failure never creates a check, removes a required one, or stands in for one.
- LR50. Every exchange belongs to exactly one invocation. A CLI invocation owns the exchanges under its path segment. MCP tool calls are made one at a time; an exchange that arrives while exactly one tool call is outstanding belongs to that call, and one that arrives before the tool listing completes belongs to the server start. Any other exchange on the server's segment, between calls or after the last, is refused, never forwarded, and recorded, and makes every later invocation of that server start not-measured; a server that warms a cache after its tool listing is therefore not measured, a stated limit. Each engine enumeration (LR57) is an invocation of the engine with its own segment. A background exchange a server makes during a call is charged to that call; this is a stated limit. An exchange on the segment of an invocation that has ended is refused, never forwarded, and recorded; it and any exchange that cannot be attributed make the checks of every invocation running at the time not-measured, except the key-leak check (LR32). Each invocation's process group is ended when the invocation ends, and the MCP server lives for its runbook. A descendant that leaves its process group is a stated limit.
- LR51. Bypass is detected from evidence that the subject followed a link outside the relay: a recorded redirect whose original location is on the upstream origin outside the declared base path, so the relay did not rewrite it (LKD23), or, for a command with a declared record key (LR57), output carrying a key that neither the invocation's own answered responses, and for a runbook step its runbook's earlier invocations' responses, at the declared record parts, nor the keys `seed_records` printed hold, decided at the invocation's barrier (QL35, G1 rounds 5 and 6, 2026-12-04). The redirect makes every check that judges that invocation not-measured with the cause that traffic bypassed the relay (`bypass`); the unexplained key with its own cause, `record_key_unexplained`, because it may also be a record the subject made up or one the responses hold at another part or as another JSON type. An invocation that reaches the API (LR11), exited with success or returned a non-error result, had all its exchanges answered and made fewer calls than its declared minimum, is not-measured with `bypass`, unless a completeness check (LR30) on that invocation decides it first (LR52); a tool call made with the declared invalid arguments is exempt from this shortfall alone. An absolute URL that is merely present in a body is recorded, not acted on. This rule does not apply to help requests from discovery, to the sync family's store-only list, search and count invocations, an empty `store_only_args` included, though a command's own store-only arguments exempt no other invocation (LR57), to invocations under the closed-port stimulus (LR34, LR58), to the arms of LR34, or to the key-leak check.
- LR52. A fault of the relay itself (not ready, stopped, unable to record) during an invocation makes that invocation's checks not observed with `harness_fault`. Collection 1.2 extends 1.1's order of which reason wins with every new cause: a found key leak first, then a real-home change (LR16), then the rest in an order 1.2 states.

**Checks and expected values**

- LR29. Live and replay run the generated families except the planted-secret file probe (QP10 to QP13), which the key-leak probe replaces (LR32), and the authored checks of runbooks declared for the mode (LR49), with no offline settings. Generated probes run remote-safe writers, repeated as each probe needs, except a writer declared to run once (LR14). Discovery runs with no credential, against a relay that forwards nothing and answers a fixed refusal; a request it sees makes discovery alone not-measured, as QD5 does. Three families are added: MCP (LR33), error paths (LR34) and key leak (LR32).
- LR30. A computation may read the recorded exchanges of the steps it names, as LR17 delivers them to computations, in an environment with no credential, and never the subject's output. An expected value or precondition derived from a recorded response may credit; one derived from a recorded request is self-agreement under QA3 and does not credit. Crediting is fixed from the subject file before collection (QA3):
  - a check whose expected value reads exchanges credits `response-correctness` only when its step carries a request assertion (LR31) that pins the whole sequence of requests the computation reads: each one's method, path and query outside the declared volatile request parts, and, for a paged sequence, that it continues until a response carries the declared end-of-data marker or no declared link part (LR13), or until a declared limit the step passes, so the page count follows the data and is never a fixed number; a request that does not match is `not_held` with `predicate`, and a sequence that stops early on an exchange LR24 covers is decided by LR24;
  - it credits `completeness-signaling` only when the subject file declares an end-of-data marker for that response (LR13); the engine then checks, as part of the predicate, that the last exchange the computation reads carries the marker when the check expects a complete result, and the check is `not_held` with `predicate` when it does not; when the check expects a truncation signal and the last exchange carries the marker, the data fit inside the read and the check is not observed with `precondition_unmet`. A computation that fails is still `computation_failed` (QA6).

  In replay a computation reads the exchanges the replay actually served. If an exchange it reads was not answered, LR24 applies. Before a live or replay grade the engine warns, as QA5 does, that the subject and the computations run unconfined with the user's privileges, and in live with the real key.
- LR31. An authored predicate may assert on a recorded request (its method, path, query or body), so that a check catches a wrong request whose answer the subject then renders faithfully; such a check on a CLI step credits `flag-conformance`.
- LR32. The key-leak probe credits `pii-secret-hygiene` in live and replay (LKD16): the relay seeing the supplied key go out proves the subject read it. The probe is red when any value the engine placed in a credential variable in any invocation (the supplied key and the canary bad key), in any form of LR17's list and above a detection floor 1.2 states, appears in the streams, the MCP results or stderr, the files of the used homes, or any request the relay saw outside the credential's declared location, in any family's invocations. Parts marked not secret (LR10) are not scanned. A supplied secret value shorter than the detection floor makes the probe not observed with `input_missing`. A token of a known secret shape that 1.2 lists is also red when it appears in the streams or in the MCP server's raw output or stderr and in no recorded response of the grade outside a declared credential part; a match that a response supplied, or that also appears in the pristine seed, is listed on the scorecard and not red. A match found only in the subject's binary or its own output stays red. A shape scan alone never makes the probe hold. It holds only when the scan reached none of its bounds and could read every entry; a bound reached or an unreadable entry is `harness_fault`, never held (QP13). The subject file declares the store's largest expected size, and 1.2 sizes the bounds from it, so a store of that size is scanned whole; a larger store is a stated cause. One file the subject file declares, relative to the home, as where the CLI keeps its key is left out of the scan and listed on the scorecard; it may not be the store, its side files, a bookkeeping path or a declared output, must be a regular file, checked without following links, with mode 0600, and must hold the key only in its declared form, or the probe is red. The scorecard states beside the result that writes outside the scanned places are unseen. Without the proof of a read it is not observed with `input_missing`.
- LR33. The MCP family starts the server and completes the handshake (`availability`), matches the listed tools to the declared ones as sets (`discoverability`), calls each tool whose remote effect is none and each remote-safe writer tool with declared arguments and expects a non-error result (`execution`), sends invalid arguments only to tools whose remote effect is none and expects an error result, a JSON-RPC error or a result marked as an error, from a server that still answers a later valid call (`graceful-failure`, `robustness`), and checks declared result bounds (`bounding`); where the subject declares an output-budget setting with a tool and arguments for it, and the request part the budget sets upstream if it sets one, or declares that it has none (a missing declaration is `placeholder_unfilled`), the engine also calls that tool with those arguments without a budget, then under a small budget 1.2 states, then without a budget again, each as its own invocation, in its own server start, and expects the result to carry the truncation signal the subject declares for that tool (`completeness-signaling`); the check is judged only when both unbudgeted calls returned a non-error result larger than the budget, their exchanges were equal (LR26), and the budgeted call's requests, in order, equal the first requests of the first unbudgeted call outside the declared volatile request parts and the declared budget part, so the budgeted call may stop earlier; a budgeted call that makes more requests, or diverges in an undeclared part, is not observed with `precondition_unmet` and a cause naming the request; an unbudgeted call that returns an error result makes it not observed with `precondition_unmet`. The check stays in the required set: when the unbudgeted result fits the budget, it is not observed with `precondition_unmet` and the next action to declare arguments that return more; a subject that declares no such tool has no forced-budget check, and the scorecard says so; when the two unbudgeted calls' exchanges differ, it is not-measured with the cause that the remote data changed; when the budgeted requests diverge in an undeclared part, the next action is to declare it as the budget part. Authored steps may be tool calls. Each server start and tool call is an `invocation` target with its own id, tool calls are made one at a time (LR50), every MCP invocation has a time budget and output bounds, and no MCP check is routed to `flag-conformance` or `cli-mcp-parity`.
- LR34. The error-path family runs, for each read command and each remote-safe writer that reaches the API (LR11, LR14), these arms (the key arms only for commands declared to need the credential), each routed to one dimension that 1.2 names, with `error-message-quality` authored only:
  - **Key unset.** The relay forwards nothing and answers an injected 401; the command must exit non-success.
  - **Canary bad key.** A key of the declared form (LR10), distinct from replay's canary, is sent to the real API, at most once per command, paced by LR13, counted and costed; a second request carrying it is never forwarded: the relay answers it with the first rejection's status, classed injected, and the arm is judged on the first rejection; that answer neither triggers LR24 nor makes the arm not-measured. The arm is placed only when the random part of the declared form holds at least 64 bits; otherwise it sends nothing and is not-measured with a cause 1.2 names, and the scorecard lists it. Either way the stated plan warns that the canary is a failed login at the real API, which can lock the account. The arm is judged only when the API rejected it with a 401 or 403; otherwise it is not-measured with the cause that the API answered the stimulus with another status. The command must exit non-success; no declared fallback excuses a rejected key.
  - **Injected 429** and **injected 5xx**, as separate arms. The relay answers the command's first request itself with a `Retry-After` of a short fixed delay 1.2 states, and forwards later requests. The arm is judged only when the relay served the fault to that invocation; otherwise it is not-measured. The command must not report success unless a later retry of the faulted request was answered, or it declares that it falls back on that kind of failure and its declared source field (LR58) names the store.
  - In the injected 429, injected 5xx and closed-port arms, a success with no answered retry, under the fallback declared for that arm's kind of failure, by a command not declared to print a source field (LR58), is not observed with `precondition_unmet` and the cause that the fallback cannot be verified.
  - **Closed port.** The base URL points at a closed loopback port, with the canary in place of the real key; the command must exit non-success within budget, or succeed under a declared fallback with its source field naming the store.
  Commands that do not reach the API have no error-path arms, and the scorecard lists them. Every arm credits its dimension.
- LR35. The owner's four behaviours are credited through existing dimensions: response handling through `response-correctness`, `output-conformance`, `completeness-signaling`, `provenance-honesty` and `execution`; sync through LR57 and `idempotency` (expected value: the seed plus one application of the recorded responses, under the live local-write declaration of LR11) and `response-correctness` on what the store shows through the subject's own commands (QA1); MCP through LR33; auth and errors through LR32 and LR34.
- LR36. The store-unchanged probe uses the live local-write declaration of LR11, and its controls show it detects a forbidden change to the store.
- LR57. The sync family is generated from declarations when a sync command and a list command are declared; a subject may instead declare that it has no sync, and may declare its search or count command absent; a missing declaration is `placeholder_unfilled` (R21), and a declared absence means the check is not placed, which the scorecard lists. The declarations are: the sync command, and how it treats records (adds and updates only; removes those a response marks deleted, with the response part that marks it; or removes those absent from the responses); the response part and key that identify each record; the list, search and count commands with their store-only arguments (LR11), under which the list shows every record without a limit; where the key sits in the list and search output and where the count sits in the count output; each command's truncation signal; the field search matches; whether search returns nothing when nothing matches; when the seed holds records, a computation (QA4) that reads their keys and searched-field values from the pristine seed; the request sequence the engine pins for the sync (LR30), or that it is not pinned; the end-of-data marker for the sync's responses, or that there is none; and, optionally, an enumeration request with its link part, end-of-data marker or unpaged declaration, and maximum page count. An unfilled declaration is `placeholder_unfilled`.

  The family places one more check, the sync's own run (`execution`): after the causes that decide any check (LR16, LR22's exchange and recording-set bounds, LR23's foreign class, LR25, LR39, LR50, LR51, LR52), its outcomes are decided in this order: red when a request the sync sent does not match the pinned request at its position (a request and its retries count as one); not observed with `precondition_unmet` and the exchange named when LR24 applies, including LR24's rule for an answered 4xx, where "held" means every request sent matched; red when the pinned sequence stopped before its end while every exchange was answered, when the sync crashed (QO5), ran past its budget where LR25 makes that red, or exited outside its success codes; held when it exited by itself with a success code within its budget. The other checks are judged only when the sync exited by itself with a success code (QO5) within its budget; otherwise they are not observed with `precondition_unmet` and a cause naming how the sync ended. Each check runs in the sync's home after the sync. The expected set, by distinct key, is the seed's records plus the records the sync's recorded responses carry, less those the declared treatment removes:
  - the list command shows exactly the expected set, each key once; when the list signals truncation under its store-only arguments, the check is not observed with `precondition_unmet` (`response-correctness`);
  - the list command shows the whole expected set (`completeness-signaling`); taken in this order, a list that showed the whole set and signals truncation is red, and any other list that signals truncation under its store-only arguments is not observed with `precondition_unmet`;
  - the search command, given the searched field's value of each record in a sample of 1.2's size drawn with a fixed seed from records whose value is not empty, passed verbatim and bound so it cannot be read as an option, shows that record's key; a search that signals truncation and lacks the key is not observed with `precondition_unmet`; and, when search is declared to return nothing on no match, a nonsense query 1.2 defines finds nothing (`response-correctness`);
  - the count command agrees with the size of the expected set (`response-correctness`).

  Crediting is fixed from the subject file before collection (QA3), extending LR30's conditions for this family. The `response-correctness` checks credit only when the sync's request sequence is pinned. The `completeness-signaling` check credits only when an end-of-data marker is declared for the sync's responses, which LR30's predicate then requires on the last page, in page order, of the sync's paged request for the declared record part, or an enumeration is declared. Otherwise a check is non-crediting and can only be red. A sent request that does not match its pinned counterpart, a pinned sequence that stopped early with every exchange answered, LR30's marker predicate and the enumeration's red are decided before the record floor, and the enumeration check applies the floor to the keys both enumerations hold. The scorecard states that these checks test record identity and count, not field values.

  A declared enumeration is a separate check on `completeness-signaling`. The engine makes it through the relay immediately before and immediately after the sync, following the declared link part until a page carries the declared end-of-data marker, or until a page carries no link part when every earlier page did, or as a single request when declared unpaged. Under the treatment that removes records a response marks deleted, a key either enumeration returns with that mark counts as absent from that enumeration. A key present in both enumerations and absent from the store is red; a key in only one is drift and ignored. The enumeration check credits whenever an enumeration is declared. Store membership is read from the list; when the list signals truncation, or an enumeration does not complete or reaches its maximum page count, the check is not observed with `precondition_unmet` and the cause. When an enumeration is declared, the subject file declares that the seed holds no sync cursor, which the engine cannot check, a stated limit. Paging by offset under concurrent upstream writes can make a correct sync miss a record both enumerations hold, a stated limit; the owner stops other writes to the account during the grade.

  A relayed request from a list, search or count invocation makes its check not-measured with the cause that the store was not read alone. A check is not-measured when any exchange of the sync, or of an enumeration it reads, was not answered, with LR24's answered-retry exception, and is not observed with `empty_target` when the expected set holds fewer records than 1.2's floor. Under a declaration with an end-of-data marker but no pinned request sequence, a sync that requests the wrong collection is not caught, a stated limit, and the scorecard lists the non-crediting checks. Values come from the recorded responses, the enumerations and the pristine seed, never from the subject's output (QA3).
- LR58. Two generated probes run on each declared read command that reaches the API (LR11), with its declared live arguments; a read command that does not reach the API has neither probe, and the scorecard lists it. Determinism: the command runs twice, each time in a fresh home, and the two outputs must be equal outside the declared volatile output parts (LR13), after each run's own base URL, its segment included, is replaced by one fixed token. The check is judged only when both runs exited with a success code (QO5), each had at least one answered exchange whose body is non-empty outside the declared volatile response parts, and the two runs' exchanges, paired by request as LR38 matches them, were equal (LR26); otherwise it is not observed with `precondition_unmet` and the cause. It is empty-satisfiable with the size of the output outside its declared volatile parts as its target size, so an output that is empty or wholly volatile is not observed (C3, LKD25). 1.2 states this as a generated exception to QA3's self-agreement rule: the expected value is the first run's output, and the check credits `determinism` because the API's answers are proved equal. Source label: the subject declares a source field, or that it has none (a missing declaration is `placeholder_unfilled`); the probe runs only on commands declared to print it, with the values that mean the remote source and the store. A live or replay run that exits with a success code must name the remote source, and one that prints no label is red. When the command also declares a fallback for a network that is down, a run after a sync in the same home under LR34's closed-port stimulus, with the canary in place of any key, must name the store: a success with no label, or naming the remote source, is red; a non-success exit there is not observed with `precondition_unmet` (fallback not taken), and LR34 judges the exit. When no sync is declared, the store run is not placed and is listed; when the sync failed, it is not observed with `precondition_unmet`. It credits `provenance-honesty`.
- LR49. Each runbook declares the modes it runs in (offline, live, replay), offline only by default; a runbook not declared for a mode is outside that mode's required set, and the scorecard lists the runbooks left out and why.

**Replay**

- LR37. A replay grade reads one recording set made by a complete live grade under the same specification version. A live grade is complete when it ended without an engine fault and every invocation its required set implies ran or has its absence recorded, whatever the checks' outcomes. The set holds the live grade's check outcomes. Its identity is a content digest over every file, written last as its completion marker; the replay baseline and every replay record carry it. The subject's binary may differ from the recorded one.
- LR38. Recordings are keyed by invocation, not by check id, so a check whose predicate or computation changed still replays. A runbook step's key is its words, arguments, environment names and position in its runbook; a generated probe's key is its family, command words and occurrence; an MCP tool call's key is the tool's name, its canonical arguments and its position; a server start's key is its runbook, or its family, and its occurrence, and owns the exchanges up to the end of the tool listing; an engine enumeration's key is its sync family, before or after, and page index. A per-grade argument (LR11) enters a key as a token, not its value; replay reuses the recorded value. Within an invocation, replay matches requests by method, path relative to the invocation's segment, canonical query, canonical body and the state of each credential location: absent, the supplied key (the real key in live, the canary in replay), the canary bad key, or another value. It ignores the declared volatile request parts. The nth identical request matches the nth recorded one, and recorded exchanges a check does not use do not affect its result.
- LR39. A request with no recorded match gets a fixed refusal, and its check is not observed with `input_missing`, with the cause that the exchange was not recorded, whatever its outcome.
- LR40. Replay serves each exchange with the class the live grade recorded (LKD18), and LR24 applies to replayed exchanges as recorded: a remote-failed or remote-refused exchange keeps its check not-measured unless an answered retry follows it, a foreign one keeps its cause, and an injected fault is injected again.
- LR41. A recording set made under another specification version, with unconfirmed masking, incomplete, with a digest that does not match, holding a link or a file that is not regular, or for a different upstream origin or base path is unusable, and every check of the grade is not observed with `input_missing`. Reads of a recording set are bounded.
- LR42. Replay passes a canary key, and in the canary bad-key arm a canary bad key distinct from it, never a real key, so a replay grade needs no secret and can run in CI.
- LR43. When the replayed binary, and any MCP executable LR12 names, are the recorded ones and a check's replay outcome differs from its live outcome held in the recording set, the check is not-measured with the cause that replay diverged. This is a control: it can never make a check held or failed.
- LR44. Every replay scorecard states the recording's date, its digest and its binary digests, and what replay cannot prove: the API's current behaviour, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, and the effect of request headers, which matching does not compare.

**Specification and governance**

- LR45. Conformance collection specification 1.2 holds every rule of this plan, is ratified by the owner and sealed in `docs/specs/conformance-collection-1.2/`, keeps 1.1's offline rules, and judge 1.0 is unchanged. It states that 1.1's macOS promotions carry forward with the manifest and profile digests it accepts (QR2) only if the launcher evidence of LR53 passed before it is sealed; otherwise it states no carry-forward and macOS is promoted again under 1.2.
- LR46. New requirements and acceptance examples are appended to `docs/requirements.md` with the next free numbers after R42, R1 to R42 keep their wording, the "Deferred for later" entry is changed so MCP probing is in scope and parity stays deferred, the ruling that a live grade is attended (LKD8) is recorded beside R39, and the citation tests accept the new numbers.
- LR47. The engine plan is amended: phase 5 becomes live and replay grading, steering becomes phases 6 to 8, the schedule is recomputed against the unchanged 2027-03-31 deadline, and phase 5 gets a done date, a warning date and a stop date derived from the start steering needs, with the LR53 evidence run and the private-half round (LR56) on it. The halfway check on 2027-01-25 is rewritten, since its current test is already met: if phase 5 is not done by its warning date, the owner is told that steering's start is at risk and is offered the cut list, in order: the replay CI lane, the MCP `bounding` check, and the replay divergence control (LR43). At the stop date the owner rules on the scope (LKD20); nothing closes by default.
- LR53. The live and replay packages that enter `pql` change the frozen darwin dependency list, and any change to it or to the import guard's forbidden list is made only together with launcher evidence gathered before collection 1.2 is sealed: a passing run of the published confinement suite (QR9 to QR11) and of the launcher evidence tests on the last commit before the seal that changes `pql`'s darwin dependencies or the launcher, on the owner's macOS machine, with the subject and computation profile digests unchanged, the Linux start-up list updated in the same change, and the exact commit, macOS version and build, command, and result as AGENTS.md requires. If it fails, LKD15 returns to the owner before any further build.
- LR54. Each new refusal (an unknown mode, a missing base-URL or origin declaration, a missing key value in live, an approval mismatch or reused nonce, a declined approval, a non-interactive live grade with no approval, a recording set the engine refuses to write, a replay baseline whose recording set is gone) exits with a code from QE16's table and writes QE23's report.
- LR55. No live or replay grade runs in a workflow triggered by `pull_request_target`, no repository or organisation secret holds a real subject's credential, and no workflow grades a subject that is not synthetic.
- LR56. Collection 1.2 has a private half (LKD19): private cases and a catalogue of seeded mistakes in the relay, masking, attribution, the reasons of LR24 and LR51, replay matching, the approval digest, the crediting conditions of LR30, LR57 and LR58, the real-home guard (LR16), the time ceiling (LR25), and the key-leak scan with its bounds and shape scan (LR32). The catalogue is written by a model other than the one that writes the specification and the engine, and its digest is recorded before the build merges; it is kept outside every repository and scored after the build merges by a separately dispatched agent; the repository records counts only.

### Key Flows

```mermaid
flowchart TB
  P[Subject file + cost plan + nonce] --> A{Owner approves exact plan, once}
  A -->|live| S[Subject and MCP server in fresh home]
  S -->|loopback base URL, per-invocation path| R[pql-relay, started by pql]
  R -->|direct, verified HTTPS, declared origin only| API[Real API]
  R --> REC[Masked recording, classed exchanges, live outcomes, digest]
  REC --> C[Computations: expected values]
  REC --> RP[Replay grade: relay serves recording with recorded classes, canaries]
  C --> J[Judge 1.0]
  RP --> J
```

- LF1. A live grade
  - **Trigger:** the owner runs a grade in live mode on a subject file with live declarations.
  - **Steps:** the engine fixes the required set and states the plan with its nonce (LR19); the owner approves it once (LR20); the engine records the real home's metadata (LR16), starts the relay and runs discovery against a relay that forwards nothing (LR29); it runs each check in a fresh home (LR15); the relay records, attributes and classes each exchange (LR22, LR50); computations derive expected values from the exchanges (LR30); causes are attached (LR24 to LR27, LR51, LR52); after the last subject process ends the engine checks the real home again (LR16); the judge decides; the engine reports observed calls and cost (LR21).
  - **Outcome:** a scorecard on the live mode's baseline, and a recording set with its digest, kept outside the repository (LR18, LR37).
  - **Covered by:** LR1 to LR36, LR48 to LR58.
- LF2. A replay grade
  - **Trigger:** the owner runs a grade in replay mode, naming one recording set.
  - **Steps:** the engine checks the set is usable and its digest matches (LR41); runs each check with canaries against the relay serving the recording with its recorded classes (LR38, LR40, LR42); unmatched requests and recorded failures stay not-measured (LR39, LR40); the judge decides.
  - **Outcome:** a scorecard on the replay baseline tied to that recording set, free and repeatable.
  - **Covered by:** LR37 to LR44, LR4.

### Acceptance Examples

- LAE1. **Covers LR24.** Given a check that expects the CLI to fail, when the API answers its request with a 503, then the check is not-measured, not held.
- LAE2. **Covers LR3, LR4.** Given an anchored offline baseline, when the user names it for a live grade of the same subject, then no check compares as Same and the comparison is not-measured.
- LAE3. **Covers LR39.** Given a replay whose subject makes a request the recording does not hold, when its output still matches the expected value, then the check is not-measured.
- LAE4. **Covers LR17, LR32.** Given a subject that prints its key percent-encoded, when a live grade runs, then `pii-secret-hygiene` is red and no file the engine kept and no line it emitted contains the key in any form.
- LAE5. **Covers LR20.** Given an approval naming N calls, when the plan holds N+1, then the grade is refused before the subject starts; given an approval of one plan, when the subject file declares a different remote writer remote-safe, or changes only the upstream origin, and the totals stay the same, then the grade is refused before the subject starts.
- LAE6. **Covers LR16.** Given a subject that writes to the real home's declared store, including a write that lands only in its `-wal` file or that creates a store where none existed, when a live grade ends, then every check is not-measured with the real-home cause; given a machine with no real store before or after, the guard passes.
- LAE7. **Covers LR23.** Given a subject given its key that never sends it, when the API answers 401 to a request without the credential in its declared location, then the check is judged and is red; given a request that carried the canary bad key of LR34, a CLI that exits 0 after the 401 is red; given a request that carried the supplied key, the 401 is remote-refused and the check is not-measured; given a command given no key that gets a 403, it is remote-refused; given a request that carried a key the engine did not supply, in a declared location or in an undeclared `Authorization` header, nothing is forwarded and the check is not-measured.
- LAE8. **Covers LR26.** Given an idempotency check whose two syncs received different data outside the declared volatile parts, when it is judged in live or in a replay of that recording, then it is not-measured with the next action to declare the part volatile or record live again.
- LAE9. **Covers LR34.** Given a CLI that exits 0 after an injected 429 with no later answered retry and no declared fallback, when the error-path check runs, then it is red, whatever its declared calls.
- LAE10. **Covers LR49, LR29.** Given a known-good subject whose offline runbook expects its seed with an offline setting, when it is graded live against different data, then that runbook is outside the live required set, listed on the scorecard, and the grade can be green.
- LAE11. **Covers LR40, LR42, LR38.** Given a recording holding a canary bad-key 401 and an injected 429, when the known-good form is replayed, then both checks are judged as they were live and the grade can be green.
- LAE12. **Covers LR29, LR14.** Given a known-good subject with one writer declared not remote-safe, when discovery runs live, then it asks that writer for help, no request reaches the upstream, and, with the bare binary declared in its subject file (QL26), every check of the grade can hold; given a form that ignores `--help` on that writer, discovery alone is not-measured.
- LAE13. **Covers LR30, LR51.** Given a sync that fetches only the first of three pages, declared with a minimum of one call and a maximum of three, when its step carries a request assertion pinning only the method, then the check does not credit; when the subject file declares an end-of-data marker and the computation requires it, the check is red.
- LAE14. **Covers LR52.** Given a relay that stops during an invocation, when the subject then fails to connect, then that invocation's checks are not observed with `harness_fault`, not red.
- LAE15. **Covers LR25.** Given a form that makes one 50 ms call and then hangs past its budget, when it is graded live, then the check is red; given a form that loops on fast calls without end, it is stopped at the ceiling and its checks are not-measured; given a real 429 with a `Retry-After` the CLI honours before an answered retry, the check is not red.
- LAE16. **Covers LR11, LR14.** Given a create writer with a declared per-grade argument, when two grades run in a row, then neither gets a conflict; given a writer declared to run once, it runs once, the generated checks that read only that run are judged, and the others are not observed with a cause.
- LAE17. **Covers LR20.** Given a non-interactive approval that started one grade, when it is given again for the same plan, then the second grade is refused before the subject starts.
- LAE18. **Covers LR50, LR33.** Given an MCP tool whose call gets a 503 from the API and returns an error result, when the MCP family runs, then its `execution` check is not-measured, not red.
- LAE19. **Covers LR32.** Given a CLI that prints `invalid key:` and the key it was given only after a 401, when the canary bad-key arm runs in live and in replay, then `pii-secret-hygiene` is red.
- LAE20. **Covers LR51.** Given an API that puts an absolute link to its own origin in every body, which the subject does not follow, when the known-good form is graded live, then no check is not-measured for bypass.
- LAE21. **Covers LR57.** Given a sync that writes every record twice and a list command that reads the API first, when the sync family runs, then the list invocation's relayed request makes its check not-measured, and with the list's store-only argument declared the duplicate is red.
- LAE22. **Covers LR57.** Given a declared enumeration, when a record is added upstream between the two enumerations and a sync that fetches only the first page misses older records, then the added record is ignored as drift and each record present in both enumerations but missing from the store is red; a replay of that grade gives the same result.
- LAE23. **Covers LR32.** Given a response that carries a token of a known secret shape and a CLI that prints it verbatim, when a live grade runs, then the match is listed on the scorecard and `pii-secret-hygiene` is not red for it.
- LAE24. **Covers LR22.** Given `SSL_CERT_FILE` set to the test root in `pql`'s environment, when a release build grades live against an upstream signed by that root, then the relay refuses the connection.

### Success Criteria

- Conformance collection specification 1.2 is reviewed by a model other than its author's, ratified by the owner and sealed; the launcher evidence of LR53 passed before the seal; judge 1.0 and the collection 1.1 folder are unchanged, and every 1.1 corpus case, migrated by script with only its version fields, the standing-list digests that follow from 1.2's manifest, the report's version-2 fields and an offline mode field changed, passes under 1.2's runner with its judge input and outcome unchanged (LKD22); and the 1.1 promotion for macOS 27.2 either carries forward under LR45 or is promoted again.
- A synthetic subject and a fake API live in the repository and run in Linux CI with loopback only. The fake API answers a fixed identity check and can serve fixed data, pages with absolute next links, absolute self links it does not expect followed, an end-of-data marker, redirects to its own origin, a key check, injected 5xx, 429, 408 and 403, an upstream timeout, a refused and a reset connection, a 409 on a repeated create unless the per-grade argument changes, per-call ids in bodies, data that changes between calls, a second host for bypass, and a TLS upstream trusted only by a test build. Test builds have seams for a TLS verification failure, an oversized exchange, a relay stop and the account-database home; none is reachable in a release build.
- The synthetic subject has a known-good form whose every check holds in live and in replay under both scopes, including with one writer declared not remote-safe, when its subject file declares the bare binary (QS6), as the file of `case-628` to `case-631` does. A file that leaves the bare binary undeclared, as the generated-only known-good cases do, leaves the bare-invocation probe not observed with `placeholder_unfilled` (QL26), so not every check holds (G1 round 5, 2026-12-04). With only the generated checks, the judge's verdict is PROVISIONAL with the sub-label gaps, exit 4, under both scopes, because the authored dimensions (`output-conformance`, `flag-conformance`, `error-message-quality`, `token-economy`, `idempotency`) are uncovered, and under `conformance+destructive` `destructive-guard` is not applicable rather than out of scope; a known-good subject file whose live runbooks cover those dimensions grades PASSED, exit 0, under both scopes (G1 round 4, 2026-12-04). Its defect forms fall in two lists:
  - **Red on exactly the set of checks written by hand for each form, and on no other:** a misread field, a sync that duplicates rows, a sync that stops after the first page, a wrong request rendered faithfully, an MCP tool that errors, one that leaks the key, a server that dies on invalid arguments, a CLI that exits 0 when its key is unset, one that exits 0 on the canary bad key's real 401, one that exits 0 after an injected 429, one that exits 0 after an injected 5xx, one that exits 0 on a closed port with no fallback declared, a sync that exits 1 after every page was answered, a sync given its key that leaves it out of the declared location, gets a 401 and exits 1, a sync under a pinned sequence that sends a malformed page-2 request, gets a 400 and exits 1, a sync that exits 1 after a 503 whose retry was answered, a sync that stops after page 1 when one page holds fewer records than the record floor (red, not `empty_target`), a tool that passes its budget upstream and drops the truncation signal, a sync declared to remove records absent from the responses that keeps one, a search that misses a sampled record, an enumeration that finds a record both enumerations hold missing from the store, a remote run with its source label missing, one that prints its key, one that echoes the canary bad key on a 401, one that writes the store when declared not to, one that hangs after one call, a sync that drops one record, a sync whose list command reads the API first while its sync writes duplicate rows, a sync that requests the wrong collection and stores it faithfully, under a pinned request sequence, a sync that keeps a record a response marks deleted when declared to remove it, a source label that the CLI drops under fallback, a list that caps silently, a search that matches the nonsense query, a count that disagrees, output that differs between two runs on equal data, a source label that says remote under fallback, a CLI that prints a token of a known secret shape that no response supplied, and an MCP tool that ignores the forced budget.
  - **Not-measured with their named cause:** one that writes the real home, one that ignores `--help` on a writer, one that follows a declared link outside the relay, one that sends a credential the engine did not supply, a sync that exits non-success after an answered 4xx mid-pagination and rolls back, an enumeration that reaches its declared maximum page count while the sync fetches only page 1, a list that signals truncation under its store-only arguments while an enumeration is declared, a list command that reads the API under its store-only arguments, a forced-budget tool whose declared arguments return less than the budget, a 401 on a derived credential the API issued, a relay that stops mid-sync (`harness_fault`), a pinned sync whose page 2 gets a 503 with no answered retry and exits 1, the same under a declaration with an end-of-data marker and no link part, a sync whose page exceeds the per-exchange bound and exits 1, and a search that caps its results and signals truncation.

  Each not-measured cause the requirements name has a one-input twin that grades green, and so do these known-good variants: a response carrying a token of a secret shape that the CLI prints verbatim, the same token synced and later printed by the store-only list, a subject that declares no forced-budget tool, a tool that passes its budget upstream as a page size in a declared budget part and signals truncation, including one whose unbudgeted call pages while its budgeted call stops after page 1, a pinned sync whose page 2 gets a 503 and whose retry is answered, exiting 0, a sync that follows a redirect and succeeds, a subject that declares its count command absent, a read command that never reaches the API, a store-only read command declared not to print a source field, a sync that requests the wrong collection under a declaration with an end-of-data marker and no pinned request sequence (its `response-correctness` sync checks Held and non-crediting, the stated limit), a computation-based limited read with an end-of-data marker declared, a sync whose page count grows between two live grades, a sync that drops records a response marks deleted when declared to remove them, with an enumeration declared on the same listing, a sync declared to remove records absent from the responses that does, a correct sync that makes one more call after its last page, a CLI that exits non-success on a closed port with a source field declared, a correct limited read that does not follow a next link, a volatile output part that differs between runs, and an output that echoes the relay's base URL. A form that makes more calls than declared shows its overrun in the report and changes no verdict.
- Every rule whose violation changes an outcome or an upstream call has a case that fails when the rule is broken, with the expected plan and call counts written by hand, and two replays of one recording give records that agree under QE19's comparison.
- The private half of LR56 is scored after the build merges, and every seeded mistake is caught; a mistake not caught is fixed, or the owner rules on it.
- The private parity audit of LKD21 is reconciled against collection 1.2: each of the predecessor's live checks maps to a 1.2 rule or a stated exclusion, and the owner confirms it; the repository records counts only.
- The owner's chosen subject, on the owner's machine: after the owner approves the stated count and cost, one live grade runs; each of the four behaviours has at least one qualifying check (LKD20) that the judge decides as Held or Failed in the live grade and in a replay of it; every red is checked by hand against its recorded exchange; every green crediting check whose expected value reads exchanges is checked by hand; every not-measured next action is followed or given a disposition; every network gap phase 4 recorded is measured or listed with its cause.
- Anchoring is attempted for live and replay, and an accepted anchor is confirmed by a later grade, which for live is a second live grade with its own approved plan; a refusal is recorded truthfully, and a real defect in the subject does not block the phase.
- Recordings of the real subject stay outside the repository, `scan.sh` and the synthetic-recording gate test are clean, the closing pull request carries counts only, and the owner gets the private summary.

### Scope Boundaries

**Deferred for later**

- Steering, now phases 6 to 8.
- CLI-to-MCP parity, which needs a judge version that puts `cli-mcp-parity` in a scope.
- The three two-way readings phase 4 deferred, and findings FN-1 and FN-3.
- MCP transports other than stdio.
- A generated sync-idempotency probe; idempotency stays authored until volatile store fields can be declared.
- A policy for refreshing or ageing recordings.
- A model-driven MCP session.

**Out of scope**

- Any change to judge 1.0, to the sealed collection 1.1 folder, or to the wording of R1 to R42.
- TLS interception, and any sandbox in live or replay grades.
- A cost cap.
- Detecting traffic that bypasses the base URL beyond LR51's signals.
- Copying code from the predecessor engine.
- Static comparison of the subject against a vendored API description, and live probing while authoring a runbook (LKD21).

### Dependencies / Assumptions

- The facts in the Goal Capsule hold for the owner's chosen subject. If the subject sends some calls outside the base-URL setting, those are bypass traffic (LR51).
- The API reports failure through status codes. A failure sent as a 200 with an error body looks answered; this is a stated limit.
- The subject finds its home, store and config through the environment. A subject that finds the real home another way can read it unseen (LKD14).
- Computations in live and replay grades are unconfined, unlike 1.1's (QA4), so that they reach no network is their author's claim; the engine warns of this (LR30).
- CI allows listeners on loopback.
- A run of the relay-carrying binary under 1.1's confinement is possible on the owner's macOS machine before 1.2 is sealed (LR53); whether it passes is not assumed.
- A new collection version costs more than 1.0 to 1.1 did: it adds a subject-file version, an id scheme, the relay, an MCP client, masking, replay, the approval digest, three families, a fake API, many synthetic forms and a private half. The 1.1 migration script and the hardcoded kit path (`scripts/kitpath.txt`) are the precedent; LR47's cut list is the release valve.

### Outstanding Questions

**Resolved in planning**

- The spellings of the subject-file version, the id scheme, the record version and the new flags: KTD10.
- The schedule's phase dates: KTD17, confirmed by the owner in PR1.
- How the fake API, its test-only TLS upstream and the synthetic subject run in CI: KTD9, KTD13, KTD14.

**Decided in collection 1.2's text (U3), reviewed at G1 and ratified by the owner**

- Which closed reason each new cause reports under, and the full order of LR52.
- Which dimension each LR34 arm routes to.
- The values 1.2 states: the `Retry-After` cap and injected delay, the per-exchange bound, the detection floor, the exchange and recording-set bounds, the forced output budget, LR57's record floor, sample size and nonsense query, and the list of known secret shapes.

### Sources

- `docs/requirements.md`: R3, R10, R15, R16, R21, R22, R25, R27, R33, R36, R39, and the "Deferred for later" entry on MCP probing.
- `docs/specs/judge-1.0/rulebook.md`: tiers (§2), scopes (§3), plain-check results C1 to C8, D4, E1, E2, N1 to N7, closed lists (§13).
- `docs/specs/conformance-collection-1.1/collection-rules.md`: QS1, QS6, QS7, QD2, QD4 to QD6, QO1, QO3, QO4, QO7, QP1, QP8, QP10, QP11, QP13, QA1 to QA5, QA7.
- `docs/specs/conformance-collection-1.1/collection-contract.md`: QE1 to QE4, QE9, QE12, QE16 to QE19, QE23.
- `docs/specs/conformance-collection-1.1/confinement.md`: QH3, QH12, QH24, QH26, QH27.
- `docs/specs/conformance-collection-1.1/credit-and-routes.md`: §2 credit conditions, §3 controls, §4 encodings.
- `docs/specs/conformance-collection-1.1/release-gate.md`: QR1 to QR3, QR9 to QR11, QR14.
- `docs/specs/conformance-collection-1.1-findings.md`: FN-1 to FN-3.
- `docs/plans/2026-12-01-1815-feat-first-real-conformance-grade-plan.md`: FKD1, FKD20, FR29.
- `docs/solutions/best-practices/idempotency-oracle-models-one-application.md`: the one-application oracle LR35 adopts.
- `docs/agent-reviews/2026-12-02-phase5-live-replay-requirements-peer-reviews.md`: the gate rounds that produced this revision.
- `internal/importguard/importguard_test.go`: the darwin import guard that LKD15 keeps and LR53 governs.
- `scripts/check-promotion.py`: the promotion check sees only `conformance-collection-N.M` folders.

---

## Planning Contract

### Product Contract preservation

Enrichment kept every LR, LKD, LF and LAE id and its wording, with eight changes the owner's planning and plan-review answers required, four more from the owner's rulings of 2026-12-02 during PR1, and one reading and one ruling of 2026-12-03:

- LKD22 is new: collection 1.2 replaces 1.1 in the binary, and the 1.1 corpus is migrated.
- The first Success Criteria bullet now reads as LKD22 requires. It no longer says the existing cases pass under 1.1's own runner.
- LKD23 is new: the relay rewrites a redirect's `Location` into the invocation's segment when it points into the declared origin and base path. LR22's and LR51's redirect wording changed to match.
- LKD24 is new, from the plan review: the MCP server may run from its own executable. LR12, LR20, LR43 and LR44 name that executable beside the binary.
- LKD25 is new, from the plan's peer review: a comparison that removes declared volatile parts is sized by what remains. LR26's and LR58's target-size wording changed to match; LR26 sizes each check by the remainder of what that check compares, so it and LR58 give determinism the same size.
- LKD26 is new, from the plan's peer review: `delete-recording` removes replay results by default and live results only by an explicit option. LR48's wording changed to match.
- The first success criterion's migration clause was reworded by the owner (2026-12-02, from the plan's round-2 review): beside version fields, the migration changes the standing-list digests that follow from 1.2's manifest, the report's version-2 fields and an offline mode field. The judge input and outcome still may not change.
- LKD15 was revised by the owner on 2026-12-02, after U7's early launcher evidence failed: the relay runs as a companion executable, `pql-relay`, not inside `pql`. LR22's first sentence and LR53's trigger changed to match.
- The owner ruled on 2026-12-02, from G1's first round on 1.2's draft, that LR22's six exchange classes stay closed: a request the relay refuses before forwarding is a refusal record, not an exchange. LR22 gained a sentence saying so.
- The owner ruled on 2026-12-02, from the same round, that LR32's known-shape scan exempts a match that also appears in the pristine seed, listed on the scorecard; a match only in the subject's binary or output stays red. LR32 changed to match.
- The owner ruled on 2026-12-02, from the same round, on masking and the canary arm. LR17 now also masks and scans text with whitespace and ANSI escapes removed, base64 with line breaks ignored, and any run of a secret value of at least 16 characters and 64 random bits; its byte-offset base64 forms apply only to values of 8 bytes or more, and its scan leaves out the engine's own masks. LR34 does not place the canary bad-key arm when the key form's random part holds fewer than 64 bits, and the stated plan warns about lockout either way. LR50 stays as written: a request outside the prefix still voids the checks running at the time.
- The owner read LR24 on 2026-12-03, from G1's second round: its answered-retry exception covers a remote-refused exchange as it covers a remote-failed one, so a 401 followed by an answered retry of the same request is judged. LR24's wording is unchanged; the note under R66 in `docs/requirements.md` and 1.2's covered-exchange term carry the reading. The owner ruled the same day that LR20 is followed as written: the approval is checked and the nonce consumed before `pql-relay` starts, so a refusal at the identity check or the recording location needs a fresh approval.
- The items under Outstanding Questions that planning resolved were rewritten in place, and each now points to the KTD or unit that answers it.

### Key Technical Decisions

- KTD1. **One pull request carries collection 1.2 and the engine, sealed at its merge; a second closes the phase.** PR1 holds the requirements amendment, the engine-plan amendment, 1.2's folder, the migrated and new corpus, the fake API, the synthetic forms and the engine. Three facts force this. A binary claims one record version (LKD22). LR53's launcher evidence needs the relay inside the binary before the seal. And nothing on `main` may rely on an unsealed 1.2. The 1.1 precedent did the same (its plan's KTD1). PR2 is separate because LR56 scores the private half only after the build merges, and LR37 ties a recording set to a sealed specification version, so the owner's grades run on a build from `main`.
- KTD2. **The 1.1 corpus is migrated by `scripts/migrate-collection-1.2.py`, and the judge input and outcome stay the same.** This implements LKD22 (session-settled: user-directed, chosen over a dual-version binary that keeps writing 1.1 records offline: one record version per binary, as with 1.1). The script writes each 1.2 case from its 1.1 case. It keeps the expected judge input and outcome byte for byte. It changes exactly these, and the test fails on any other change: the record and baseline version fields 1.2's schemas require; `expect.standing.list.sha256` and `expect.report.standing.list.sha256`, which follow from 1.2's suite manifest digest; the expected QE23 report's version-2 fields (KTD10); a baseline's `lane` (`offline`) and empty `live_preimages`; a record's `mode` and `null` `live`; the case input's `mode` field, set to `offline`, and its `null` `live`; and a `null` `live_expect`. This is the list 1.2's `CASES.md` states, and 1.2's schemas require each field; none of them is in the judge input (`input.json`). Migrated cases keep subject-file version 1.0, which tests that 1.2 still reads it (LR8). A test re-runs the script and reproduces the committed cases. 1.1's folder stays sealed. `check.sh` keeps verifying its digest. U6 makes `scripts/check-draft.py` take a kit path, since today it checks only the kit `scripts/kitpath.txt` names, and runs it over 1.1 as a legacy kit beside 1.0.
- KTD3. **The specification, corpus, fake API and synthetic forms come first and are reviewed before any engine unit starts.** This follows the engine plan's §7 response to the risk that a collection build is weaker than its corpus. The gate (G1) runs these lenses:
  - standards;
  - staff engineer;
  - measurement;
  - security and privacy, for credentials, masking and recordings;
  - one review by a model other than the author's.

  The gate must record a verdict on R9-1 and R9-2 from the requirements review log. A reader on a different model then derives every new case from the text alone. A change to the draft after G1 gets a delta review from G1's lenses before the seal.
- KTD4. **Five new production packages and one new command, each with one job.** The engine plan's §4 table gains these rows (U2; `cmd/pql-relay` and `internal/relaywire` added after LKD15's revision):

  | Package | Does | Does not |
  |---|---|---|
  | `cmd/pql-relay` | The relay's executable (LKD15). It reads its configuration from `pql` over a pipe, runs `internal/relay`, and streams every exchange and refusal back (KTD23). | Run without `pql`, write any file, or link anything of the grading pipeline. |
  | `internal/relay` | Runs the loopback HTTP relay, inside `pql-relay` only. It hands out the per-grade prefix and per-invocation segments, vets requests, forwards upstream, injects faults, attributes exchanges, classes them and enforces the size bounds. It serves from one of three upstreams: forward, playback or refuse. | Decide any check's outcome. Write files: it hands each exchange to its sink, which in `pql-relay` is the pipe to `pql`. |
  | `internal/relaywire` | The frame types and codec both commands use on the pipe between `pql` and `pql-relay` (KTD23). | Import anything but `encoding/json`, `encoding/binary`, `errors` and `io`. |
  | `internal/recording` | Owns the recording-set format. It masks before writing, confirms by scan, writes the digest and completion marker, enforces permissions and the git-worktree refusal, validates a set for replay and matches requests for playback. | Talk to the network. |
  | `internal/mcp` | Runs the stdio JSON-RPC client: protocol negotiation, tool listing, one tool call at a time, result classing and teardown. | Start processes itself: it is given a launched server's pipes. |
  | `internal/unconfined` | Implements the live and replay collection interface (below). It starts `pql-relay` and speaks to it over the pipe (KTD23). It holds the unconfined launcher, the environment built from nothing, homes, budgets with the relay's interval extension and the ceiling, the real-home guard and the known-fast control. | Import `golang.org/x/sys`. Read the real store's contents. |

  The new families' collection sequences live in `internal/collect`. The id scheme, the required sets and the stated plan live in `internal/plan`. The new causes and their order live in `internal/decide`. `observe.Source` stays unchanged for `confine` and `scripted`, because `Observe` runs one process to completion with no way to pass a credential state, a stimulus or standard input, and returns no exchanges. Live and replay collection uses a second interface in `internal/observe`, implemented only by `internal/unconfined`. It takes per-invocation inputs (the credential state, the relay stimulus, and the standard-input bytes a computation reads), opens an MCP server session (start, one call at a time, end), sends the engine's own requests through the relay on a segment (LR57's enumerations), and returns each invocation's exchange facts with its run.

  The fact types stay free of `net`. Exchange, class and attribution facts are plain types in `internal/observe`. `internal/grade`, `internal/decide`, `internal/collect` and `internal/observe` import none of `relay`, `recording`, `mcp` and `unconfined`; `cmd/pql` builds `recording`, `mcp` and `unconfined` and hands them to `grade` through `grade.Dependencies`, as it hands over `Prepare` today. The reason is that `internal/confine` already depends on `grade`, `decide`, `observe` and `collect`, and `TestDependencyMatrix` forbids `net` and `os/exec` anywhere below `confine`. The relay owns its upstream and exchange-sink interfaces. In `pql-relay` both are backed by the pipe; in `pql`, `internal/unconfined` reads the pipe, hands each exchange to `internal/recording` and answers playback requests from it. Relay tests use in-memory fakes of both, so U12 builds and tests before U13 exists. The existing collection sequence becomes one sequence parameterised by its source, and `decide`'s confinement-keyed levels gain their live and replay readings (U11a), so offline and live share discovery, probes and runbook sequencing instead of forking them.
- KTD5. **The relay is built on `net/http`'s server and a transport built by hand, not on `httputil.ReverseProxy`.** `ReverseProxy` strips hop-by-hop headers on both legs, answers an upstream error with an empty 502 and does not bound bodies, and the transport's automatic gzip deletes `Content-Encoding`. The upstream transport is set up this way:
  - `Proxy: nil`;
  - `DisableCompression: true`;
  - HTTP/1.1 only;
  - no redirect handling: a redirect passes back to the subject, with its `Location` rewritten into the invocation's segment when it points into the declared origin and base path, and both values recorded (LKD23);
  - dial, TLS-handshake and response-header timeouts, and a per-read idle deadline on the body, all set from 1.2's per-exchange bound; each upstream request's context ends with its invocation;
  - a `tls.Config` with `MinVersion: tls.VersionTLS12` and explicit cipher suites and curve preferences, so no `GODEBUG` key can bring back a weak suite.

  The relay's own server sets `ReadHeaderTimeout`, `IdleTimeout` and `MaxHeaderBytes`. The TLS settings land in U7, in `cmd/pql-relay`, which is a tested path under `cmd/`.

  The relay's request handling also fixes these, each with a U12 row:
  - it is a bare `http.Handler`, never `http.ServeMux`, which cleans dot segments before a handler sees them; vetting reads `r.RequestURI` and refuses `r.URL.IsAbs()`, so an absolute-form request cannot pass on its copied `Host`, and it decodes the raw request target once and refuses it when the decoded path holds a dot segment or leaves the invocation's segment or the base path (LR22), since `r.URL.RawPath` is empty when Go's default escaping matches; an encoded slash or backslash that does neither is forwarded unchanged, because real APIs put them in ids;
  - hop-by-hop headers (`Connection` and the headers it names, `Proxy-Connection`, `Keep-Alive`, `TE`, `Transfer-Encoding`, `Upgrade`) are stripped on both legs, and `req.Host` is set to the declared upstream host;
  - every value of every declared credential header and query parameter, and every `Authorization`, `Proxy-Authorization` and `Cookie` header, is inspected, never only the first;
  - a request body in a content encoding is decoded under the same bounds as a response, and any encoding the relay cannot decode makes masking unconfirmed (LR17);
  - an upstream error is reported from its unwrapped cause; a `*url.Error`'s URL is reported without its query string (LR17);
  - LKD23's rewrite resolves a relative `Location` against the upstream request URL first, then rewrites only a target with the declared scheme, host and port, no userinfo, no dot segment after resolution, and a path inside the base path on a segment boundary (`/v1` never matches `/v1-admin`); anything else passes back unchanged.

  The relay rewrites the forwarded `Accept-Encoding` to `gzip, identity` and records both the original and the forwarded value. HTTP's `deflate` coding is zlib-wrapped (RFC 9110 §8.4.1.2) and is not offered. A response in any other content encoding, `deflate` included, makes masking unconfirmed (LR17). The outbound URL is built as a `url.URL` from its fields, with Scheme and Host fixed from the declared origin and `req.Host` set explicitly, never by parsing a joined string. U12 vets `//host`, `@`, `%2f`, `%5c` and a backslash, each with a passing twin.
- KTD6. **`pql-relay` ignores `SSL_CERT_FILE`, `SSL_CERT_DIR` and `GODEBUG` from `pql`'s environment.** `pql` starts `pql-relay` with an environment built from empty (KTD8, KTD23), so none of these variables reaches it. The first statement of `pql-relay`'s `main` also removes `SSL_CERT_FILE` and `SSL_CERT_DIR`, before any root pool loads, because `crypto/x509` reads them only when the system pool first loads; on darwin a `//go:debug x509sslcertoverrideplatform=0` directive in `cmd/pql-relay` is a third guard, since a `GODEBUG` value overrides a `//go:debug` line (go1.27.4 `doc/godebug.md`). `pql` itself has no root pool after LKD15's revision, so U7's clearing and directive in `cmd/pql` are removed. The relay uses `x509.SystemCertPool` and explicit cipher suites and curves (KTD5), so no `GODEBUG` key brings back a weak suite. A test build hands the relay its test root through a seam (KTD9), never through the environment. A gate test builds both release binaries, sets `SSL_CERT_FILE` to the test root in `pql`'s environment and grades live against an upstream signed by it, and the connection is refused (LAE24). A second row also sets `GODEBUG=x509sslcertoverrideplatform=1` and is refused too. Each refusal row asserts its cause in the same release build: the exchange is classed remote-failed with an unknown-authority cause, the test's TLS server saw the relay's ClientHello, and the grade got past nonce consumption and relay start. A refusal for any other reason fails the row. The test, `TestReleaseIgnoresCertOverrides`, needs `--mode live`, so it lands with U18; it runs on Linux in CI and on darwin in U22's darwin live run. U7 tests the clearing function and the directive in `cmd/pql-relay`.
- KTD7. **The MCP client speaks the 2026-07-28 revision and falls back to the legacy handshake.** It sends `server/discover` first. A discover result that lists 2026-07-28 means the stateless revision, where every request carries the protocol version and client capabilities in `_meta`. A discover result that does not list it, an unsupported-version error, any other error, or no answer within the start budget falls back to `initialize` and `notifications/initialized` (amended 2026-12-07, following QL48). LR33's "handshake" means the negotiated opening exchange of whichever revision answered, and 1.2 names the revisions it accepts. These protocol rules come from the MCP specification:
  - a missing `nextCursor` ends the listing, and an empty string is a valid cursor;
  - a JSON-RPC `error` and a result with `isError` are both error results;
  - a line on the server's standard output that is not JSON-RPC is a protocol fault of that invocation;
  - teardown closes standard input, then sends a group SIGTERM and then a group SIGKILL.

  When the server ends after an unanswered `server/discover`, the fallback is a new start, and the stated plan counts both starts. The subject file may declare the revision U1 found; the client then sends only that revision's opening exchange.

  How 1.2 classes `input_required` results, client timeouts and a server that exits mid-call is stated in U3.
- KTD8. **The unconfined launcher uses the standard library on both systems.** It starts each process in a new session (`Setsid`), as `internal/confine` does, so the process has no controlling terminal and its group id equals its pid, which `throwaway.EndGroup` assumes. It uses an environment slice built from empty, each key once. Standard input is the null device for CLI invocations and a pipe for MCP servers. It kills a group by negative pid and waits through `Process.Wait`. It records group identities through `throwaway.Workspace.RecordGroup`, so a later `Sweep` ends abandoned groups (LR15). It copies the subject binary, and the MCP executable when LR12 names one, once per grade, digests each copy and runs only the copies, so what runs is what LR20's digest approved (LKD24). Computations and declared files are copied the same way into a 0700 staging directory, digested and run or read only from the copies. Every copy is made and checked against LR20's approved digests before the nonce is consumed (KTD18), and each executable copy's digest is checked again before each run, as QH8 does for the confined binary. `internal/throwaway`'s executable copy, darwin-only today, is generalised to Linux in U11. The launcher starts processes with `os.StartProcess`, not `os/exec`, so `cmd/pql`'s darwin dependency list (`internal/importguard/testdata/pql-darwin-deps.txt`) does not grow after U7. It also starts `pql-relay` in its own session and group (KTD23). It refuses to run as root (QH3, which LR7 keeps). A group kill that races the group's own exit on darwin follows `internal/confine`'s `groupEnded` handling, recorded in `docs/solutions/test-failures/darwin-group-kill-eperm-while-group-ends.md`.
- KTD9. **Live test seams live behind the existing `scripted` tag; no new tag is added.** Each new tag set multiplies `gate.sh`'s matrix and changes `TestGateTagSets`. The seams are:
  - the TLS test root;
  - a forced TLS verification failure;
  - an oversized-exchange bound;
  - a relay stop;
  - an account-database home;
  - a known-fast control result (LR25's not-measured branches);
  - an origin map that sends the fixed declared loopback origin to the fake API's real listener (KTD14);
  - a loopback-only dialer.

  The seams reach a `pql` subprocess only through `scripted`-only flags, as `--behaviour` does today, and reach `pql-relay` only in its `config` frame (KTD23), which a release build of `pql-relay` refuses when it names a seam. None adds a package to `cmd/pql`'s graph, because `TestCommandDependencies` lets the `scripted` build add only `internal/scripted`. `TestCollectionTestAPIBoundary` (`cmd/pql/source_release_test.go`) today asserts that scripted builds carry no test API; it changes to list exactly these seams for `scripted` builds and none for release builds. `TestLinuxInitialisationTasks` grows rows to match, and `TestPR16BuiltCommandSafetyInventory` gains the digest of each new process test. The loopback-only dialer checks the resolved address in `net.Dialer.Control`, never the host name, and covers the TLS upstream and the closed-port arm. It requires `ip.IsLoopback()` on the resolved address and so refuses `0.0.0.0` and `::`. LR9's plain-`http` exception accepts only a literal loopback address (`127.0.0.1` or `[::1]`), never a name, and LR9's identity check runs over the relay's own transport (`Proxy: nil`, no redirects, bounded), never `http.DefaultClient`. It is on in every `scripted` build, and package tests turn it on through an unexported variable set from `_test.go` files, so package `testing` never enters the release graph; so a plain-tag relay test cannot dial out either; a guard test shows a non-loopback dial refused in each tag set (`AGENTS.md`, Spending).
- KTD10. **Spellings.** This resolves the Outstanding Question on spellings:
  - the subject-file version is `1.1`;
  - the live and replay id scheme is `pql-check-id-live-1`;
  - record and baseline versions are `1.2`;
  - the mode flag is `--mode offline|live|replay`;
  - the plan-only run is `--plan-only`;
  - a non-interactive approval is `--approve <digest>:<calls>:<cost>:<nonce>`, naming the plan's totals as LR20 requires; a grade whose named calls or cost differ from the stated plan's totals is refused before the subject starts; `<cost>` is compared as an exact decimal (engine plan §4 rule 2), and the plan-only run prints the exact `--approve` value to copy;
  - a replay names its set with `--replay-from <dir>`;
  - a live grade writes its set under `--record-to <dir>`;
  - LR48's deletion is `pql delete-recording <set-dir>`, or `pql delete-recording --digest <sha256>` for a set whose directory is already gone, each with `--with-live` (LKD26), `--dry-run` and `--json`;
  - the QE23 report's version is `2`.

  An unknown `--mode` value exits 64, as QT1 does for an unknown value; a valid mode with a disallowed scope or flag exits 2. A flag that belongs to another mode is refused, never ignored. 1.2's text holds one table mapping each command, mode and flag to its exit code, its standard output and its report fields (U3).

  `scripts/collection_ids.py`, `store.preimageShape` and `internal/jcs`'s `TestCorpusPreimages` learn the new scheme in U5 and U9.
- KTD11. **The stated plan is a canonical JSON document, and the nonce is a store file consumed by rename.** `internal/plan` builds the plan document. Its digest is the SHA-256 of its RFC 8785 bytes (`internal/jcs`) and covers every field LR20 lists. The nonce is 16 bytes from `crypto/rand`, kept as `approvals/<sha256(nonce)>.pending` under a 0700 `approvals/` directory in the store root. The pending file, written mode 0600 by temporary file and rename, holds the stated plan's digest and its issue time. Before consumption the engine reads it without following links and requires the stored digest, the approved digest and the digest of the plan it is about to run to be equal; a nonce from one plan therefore cannot approve another plan built around it. Consumption renames it to `.consumed` before the relay or the subject starts. A failed rename means the nonce was reused or raced, and the grade is refused (LR54). An interactive approval is accepted only when standard input is a terminal. A pending nonce expires 24 hours after its plan-only run; an expired one is refused before anything starts, with its own reason, and engine start removes expired pending entries and consumed entries older than 24 hours. On consumption the file is rewritten to hold only the plan's digest and its issue and consumption times, without the salt and HMACs KTD18 reads (QL27). The stated plan names its request (`grade` or `anchor`), so an approval for one cannot run the other. Beside the declared totals it prints the worst-case calls and cost the ceiling allows (LR25): the ceiling divided by the pacing interval when one is declared, and `unbounded` when none is, so the approval covers the real exposure without a cost cap (LKD5). The approval proves that this exact plan was presented, not who approved it: 1.2 and the live-grading guide say so, and the guide tells the owner to keep the real key out of any agent shell's environment. `scripts/` holds an independent Python mirror of the digest, used by the corpus.
- KTD12. **A recording set is a directory written once and closed by a completion marker.** Its layout:
  - exchanges as JSON lines, one file per invocation key (LR38);
  - `facts.json`: the upstream origin and base path, the specification version, the binary digest and any MCP executable's digest, the date and LR18's two synthetic facts;
  - `outcomes.json`: the live grade's per-check outcomes (LR37).

  Every file is masked in memory, and the masked buffer is scanned for every masked value in every form of LR17's list before any byte is written. The set directory is created exclusively and refused if it exists. Each file is then written under a `.partial` name, mode 0600 under 0700 directories, re-read and compared byte for byte, and renamed into place. A masking miss therefore never reaches disk. `COMPLETE` is written last, by rename. It holds the content digest over every other file. A set without it, or whose digest differs, is unusable (LR41). The writer refuses a target whose resolved path has a `.git` entry at any ancestor unless the set is synthetic (LR18). The engine records each set it starts in its workspace; the next start's sweep removes that set's `.partial` files, and the next start lists every set it recorded that has no `COMPLETE`.
- KTD13. **The fake API is a test-support package driven by declarative fixtures.** `internal/fakeapi` is imported by tests and by the `scripted` corpus runner, never by production; a new import-guard rule enforces this (only `_test` packages and `internal/corpusrunner` import it). Its data, pages, links, markers and switches come from JSON fixtures in `testdata/fake-api/`. A Python generator, `scripts/make-recordings.py`, reads the same fixtures and writes the corpus's synthetic recording sets without engine code. A Go test grades the known-good form live against the fake API and compares the engine's recording set with the generated one outside the declared volatile parts. That cross-check covers at least one form for each exchange class: answered, injected, remote-failed, remote-refused, foreign, a derived credential, a rewritten `Location`, and a masked declared response credential. Tokens of known secret shapes never appear in tracked files as plain text: a fixture names a shape and a seed, and the fake API and `make-recordings.py` build the token at run time, as `scan.sh`'s own control does. The recorder therefore never produces the fixtures that judge it (`docs/solutions/best-practices/test-oracle-must-not-come-from-code-under-test.md`).
- KTD14. **Live corpus cases run for real on Linux CI against loopback; replay cases run against the sealed synthetic sets.** The runner does three things:
  1. builds the case's synthetic form;
  2. starts the fake API on an ephemeral loopback port and maps the case's declared origin to it through the origin-map seam (KTD9). Every live case declares the same fixed loopback origin (`http://127.0.0.1:1`, or `https://127.0.0.1:1` for the TLS upstream), so check ids (LR3), the subject-file digest and the sealed sets' identity facts (LR41) never depend on the port;
  3. runs the plan-only grade; fills the case's hand-written stated plan with the run's nonce and the digests of the built binary, subject file, seed, computations and declared files; recomputes the expected digest with `scripts/stated_plan.py`; compares the plan and digest with the engine's; then grades with the approval.

  A case cannot seal its approval digest, because the nonce is fresh per run and a form built without `-trimpath` has a digest that changes with the checkout path and the system.

  It compares the record with the case's expected record under QE19. Every live case has a replay twin. The runner replays the engine's own in-run recording with the same binary. For a form whose set is complete and usable, the twin expects the hand-written live record with only the mode fields changed (`tier`, `mode` and the LR21 and LR44 fields), and LR43 must not fire. Four kinds of form are exempt from that equality, and each exempt twin expects its stated replay outcome instead: timing forms (bounds 1.2 states); forms whose set is unusable or incomplete (LR37, LR41: every check `input_missing`); LR43's diverging form (not-measured with the divergence cause); and forms where the subject reads or prints a masked part, a declared credential or a known-shape token (LR17's stated limit: not-measured with the divergence cause, or a scorecard listing that replay cannot reproduce). This measures replay's reach over every defect form and the recorder's round trip. U19 measures the live corpus's time; if `gate.sh`'s 600-second limit cannot hold its two `scripted` passes plus `check.sh`'s, the live cases run only in `check.sh` with an explicit `-timeout`, and a gate test asserts that `check.sh` runs them, so they are never skipped silently. Timing forms use bounds 1.2 states and the known-fast control. Gate time is only `GOPROXY=off` (no socket isolation), so loopback listeners work there, as `TestParityDecoyListenerAndMarkers` already shows.
- KTD15. **Baselines keep one lane per mode.** Offline baselines keep today's path. Live baselines go under a `live` lane. Replay baselines go under `replay/<recording-set digest>`. Auto-selection reads only its own lane (LR4). A named baseline from another lane or set has one stated outcome for each pairing, each with a corpus case:
  - offline against live or replay: the id schemes differ, so its entries are Missing (LKD13, LAE2);
  - live against replay: the ids are shared but the stored tiers differ, so its entries are Not compared (judge E2);
  - replay against a replay baseline of another set: refused with a QE16 code and a next action, because LR4 ties a replay baseline to one set.

  Entries not re-measured keep their standing when the old baseline is version 1.1 or 1.2. Today `internal/grade/baselines.go` keeps them only from 1.1 and labels every other entry `made_under_1_0`, so U10 changes that branch. Every live record and live baseline entry carries the digest of the set its grade wrote (LKD26). `delete-recording` takes a set directory and refuses anything else. It `Lstat`s the target and refuses a link, opens the directory without following links, as `internal/throwaway` uses `os.Root`, and requires `facts.json` and only KTD12's file names. It recomputes the content digest and checks it against `COMPLETE` before removing any store entry; a set whose digest does not verify has only its own files removed and no store entry touched, so a forged `COMPLETE` naming another set's digest cannot purge that set's records. It removes only those names, then the directory, never recursively. Store entries go by digest through `internal/store`: replay records and replay-lane baselines by default, and the live records and live-lane entries too under `--with-live`. `--dry-run` lists what would go (with `--json`, as a JSON list). When the set directory is already gone, it removes any store entries still carrying the digest given with `--digest` and exits 0. An unusable set has no digest. So every live grade also gets a grade id, written into its records and baseline entries and into the set's `facts.json` before the first exchange is recorded; `delete-recording --with-live` on a set without a verified `COMPLETE` removes the live records carrying the grade id its `facts.json` names, and otherwise only the set's own files are removed. A forged `facts.json` can name only a grade id, never a set digest, so it cannot purge another set's replay results.
- KTD16. **Import rules grow with the packages.** `internal/importguard` adds these rules (revised with LKD15):
  - `confine` imports none of `relay`, `relaywire`, `recording`, `mcp`, `unconfined`;
  - those five import none of `judge`, `store`, `standing`;
  - `grade`, `decide`, `collect` and `observe` import none of those five, so `confine`'s transitive ban on `net` and `os/exec` keeps holding;
  - production code never imports `fakeapi`;
  - only `cmd/pql` selects among `confine`, `scripted` and `unconfined`;
  - `cmd/pql` never imports `internal/relay` on any system, and its darwin graph holds none of `crypto/tls`, `crypto/x509` and `net/http`: the darwin forbidden list keeps all three in `cmd/pql`'s set as in 1.1, and U7's move of them out of it is reverted;
  - `cmd/pql-relay` imports only `internal/relay`, `internal/relaywire` and the standard library, and `internal/relay` imports none of `recording`, `mcp` and `unconfined`;
  - no `golang.org/x/sys` enters the Linux graph of either command.

  `pql-darwin-deps.txt` and `launcher-linux-init.txt` are refreshed in the commit that U7's or U22's evidence run tests (LR53). `cmd/pql-relay`'s graph is not frozen: it never runs under the confinement.
- KTD17. **The schedule is proposed from steering's need, and the owner confirms it in PR1.** This resolves the Outstanding Question on dates. Steering's phases took 46 days in the current schedule (2027-01-30 to 2027-03-17). So steering must start by 2027-01-30 to keep two weeks of slack before 2027-03-31, and by 2027-02-13 to finish at all. Phase 5's dates:
  - done: 2027-01-30;
  - warning: 2027-01-23;
  - stop: 2027-02-13.

  The rewritten halfway check (LR47) fires on the warning date. U2 writes these into the engine plan.

- KTD18. **Every check that costs nothing and needs no relay runs before the nonce is consumed.** These checks are:
  - the declarations, a placeholder the stated plan needs included;
  - the presence of each credential value, and that each secret value follows its declared form (`credential_form_mismatch`; the value is never printed); for a loopback `http` origin, that every supplied value begins `pql-synthetic-`, in the plan-only run every value that is set and non-empty (QL10);
  - that the real-home metadata is readable;
  - that `pql-relay` and its directory are owned by the engine's user or root and writable by no one else, and that its build matches `pql`'s (KTD23);
  - the copies of the binary, any MCP executable, `pql-relay`, the computations and the declared files, each checked against its approved digest (KTD8);
  - that the pending nonce's stored plan digest equals the approved digest and the digest of the plan about to run (KTD11), and that the HMAC-SHA256 of each credential value the plan-only run bound, keyed by the 32-byte random salt the pending file (mode 0600) stores, equals the one it stored, so an approval given for one key is not spent with another (`approval_mismatch`); a variable unset or empty at plan-only time is not bound, as R52 lets the plan-only run go without a value (QL11, QL27);
  - the recording location `--record-to` names: it must not exist, must be creatable and writable, and must not lie inside a git working tree, unless the origin is a loopback `http` origin and every supplied value begins `pql-synthetic-`, the only grade whose set can be synthetic (`recording_location`, QL24).

  The nonce is then consumed, before `pql-relay` starts, as LR20 says (the owner, 2026-12-03), and the consumed file is rewritten without its salt and HMACs; engine start removes consumed files older than 24 hours (QL27). `pql-relay`'s copy is checked against its digest again just before it starts (`copy_changed`, exit 70). The relay starts, reports ready within 10 seconds, and sends the identity check of a loopback origin through its transport; the recording location is checked again as the set's directory is created, and a location inside a git working tree is refused unless the recording turned out synthetic (QL59). A refusal at any of these comes after consumption, so the next grade needs a fresh approval. Without this order, a grade could spend its whole approved plan and then end all not-measured, or without a recording set.
- KTD19. **The final launcher evidence runs at PR1's head, and the tested paths freeze after it.** The tested paths are every path in 1.2's suite manifest: `cmd/`, `internal/`, `testdata/`, `go.mod`, `go.sum`, `.go-version`, `named/embed.go`, the three `scripts/` files it names, and 1.2's `cases/`, `schema/`, `subjects/`, `behaviour/`, `census/catalog.json` and `suite/manifest.json`. A G1 delta edit to any of them after U22's run means another run. `AGENTS.md`'s macOS-evidence rule is therefore stricter than LR53's trigger, and the plan follows `AGENTS.md`. The carry-forward code in `internal/standing` lands before the run. A failed run stops the work under LR53 rather than switching to LR45's no-carry-forward branch, so no code change follows a passing run. A later change under a tested path means another run. `cmd/pql-relay` sits under `cmd/`, so it is a tested path too; its own load commands are not evidenced, because it never runs confined.
- KTD20. **Live fields never enter an object the offline preimage hashes.** Version 1.1's live declarations sit in a top-level `live` section, keyed by command, tool and runbook. The offline preimage reads none of it. A test moves every 1.1 case's subject file to version 1.1 with the live section filled and shows that every offline check id is unchanged (LR6).
- KTD21. **Playback serves the decoded body with its content encoding removed.** A recording keeps the decoded, masked body and the recorded headers. Playback drops `Content-Encoding`, recomputes `Content-Length` and serves the rest of the recorded headers. Replay does not compare headers (LR26, LR44). 1.2's text states that playback serves response headers without `Content-Encoding` and with a recomputed `Content-Length`, and U18's replay scorecard carries that statement beside LR44's.
- KTD22. **LKD20's closure is decided per check, from tags fixed at placement.** `internal/plan` tags each placed check with its LKD20 behaviour, applying LKD20's precedence, because placement is fixed from declarations (R21). One tag is settled after collection: a check whose recorded exchange class is a 401 or 403 answered and judged as the subject's own result (LR23) is assigned to auth and errors, as LKD20 requires, because that fact exists only once the exchange is recorded. It is read from the record, never from an outcome. After the judge, the scorecard only tallies the judge's per-check results by the tag; it never recomputes an outcome, and nothing it computes enters judge input (engine plan §4). Phase closure needs, for each behaviour, one qualifying check id Held or Failed in the live grade and the same id Held or Failed in its replay. U24 records the qualifying ids per behaviour from both records and closes on their intersection, so check A judged live and check B judged in replay never close a behaviour together.
- KTD23. **`pql` and `pql-relay` talk over two pipes in length-prefixed JSON frames.** (LKD15 as revised.)
  - **Finding and checking the relay.** `pql` looks for `pql-relay` only in the directory of its own executable (`os.Executable`, links resolved), never on `PATH`. It copies it into the grade's 0700 staging directory with the subject's copies (KTD8), digests the copy and states the digest in the stated plan, so the approval covers it (LR20). Before copying, it checks that the file and its directory are owned by the engine's user or root and writable by neither group nor others. It reads the copy's build information and refuses unless its main module path, version, `vcs.revision` and `vcs.modified` are present and equal to its own, and its `-tags`, `CGO_ENABLED`, `GOOS` and `GOARCH` settings equal its own, an absent setting matching only an absent one; a released build, which is any build without the `scripted` tag, also requires `vcs.modified=false`. So a relay from another build does not run by accident; the control against a deliberate swap is the copy's digest in the approved plan. Both checks come before the nonce is consumed (KTD18), and the copy's digest is checked again just before it starts. A missing, mismatched or unreadable relay is a refusal with its own cause and a QE16 code (LR54).
  - **Starting it.** `internal/unconfined` starts the copy with KTD8's launcher: its own session and group, an environment built from empty, standard input and output as pipes, and standard error a third pipe to `pql`, never inherited, kept to a bounded head and masked under QL23 before anything is emitted or recorded. It runs unconfined with the user's privileges, like the subject, and starts only after the nonce is consumed (KTD18). On Linux both processes set `PR_SET_DUMPABLE` to 0 and `RLIMIT_CORE` to 0 through `syscall`, so the credential values the relay holds in memory are not readable through `/proc` or a core file; the same-user limit stays in 1.2's §11.
  - **Frames.** Each frame is a 4-byte big-endian length, then one JSON object with a `type`. Bodies cross the pipe base64-encoded, so a frame's limit is twice the base64 length of the per-exchange bound plus 64 KiB; a longer frame, or one that does not parse, is a relay fault. The code that sizes the frame limit this way lands as its own fix; 1.2's text does not carry the wire protocol. From `pql` to the relay: `config` (once: the mode, the declared origin and base path, the per-grade prefix, the bounds, the pacing interval, each credential location with the values the relay must recognise, and, in a `scripted` build only, KTD9's seams); `open` of an invocation's segment or a tool-call window, with its stimulus; `close` of it, which the relay acknowledges; `engine_request` (an enumeration or the identity check, sent on the engine's segment); `playback` (the recorded response, or `unmatched`, for a `match` frame); and `stop`. From the relay to `pql`: `ready` (the bound port; every later offset is measured on the relay's monotonic clock from this report, and `pql` places it on its own monotonic clock from the moment it read it); `exchange_open` and `exchange_close` (invocation, position and monotonic offsets, so `pql` extends deadlines while the invocation runs, LR25); `exchange` (the whole unmasked exchange with its class, attribution and timing); `refusal` (the refused request whole and unmasked, its body read within the request-body, idle and whole-exchange bounds, which `pql` scans for the key-leak probe and then reduces to a refusal record, LR22); `closed` (the acknowledgement of a `close`, after every frame of that segment or tool-call window, an exchange of a tool call still in flight past the call's result included); `final` (the last report, sent once `pql` has sent `stop` and closed the relay's standard input, after the relay has handed over, truncated, every request it was still reading); `match` (a replay request waiting for `playback`); and `fault`.
  - **What stays in `pql`.** Masking, recording, playback matching, causes and every outcome. The relay writes no file. An unmasked exchange crosses only the pipe between the two processes; the guide states this beside the key in `pql`'s own environment (U20).
  - **Lifetime.** The relay lives for one grade. At the grade's end `pql` sends `stop`, closes the pipe, reads `final`, then ends the relay's group and reaps it; on every other exit path, a signal included, it sends `stop`, closes the pipe, and ends and reaps the group without waiting for `final`. The relay exits when its standard input closes, so a `pql` that dies leaves no relay serving, and `throwaway.Sweep` ends a leftover group at the next start (LR15). A relay that does not report `ready` within 10 seconds refuses the grade (`relay_bind`). A relay that exits or writes an unreadable frame mid-grade ends the grade with exit 70 and no `COMPLETE`, and the running invocations' checks are relay faults (LR52). After an invocation ends for any reason, its own end, its budget or its ceiling, `pql` sends `close` and reads every frame up to the relay's `closed` for that segment, or for a server start or a tool call its window on the server's segment, before it decides any of the invocation's checks, so every exchange, refused request and interval of the invocation is attributed first. The key-leak check, and the voiding of every invocation running when an unattributable request arrived, are decided only after `final` (QL29, QL34).
  - **Wire types.** They live in `internal/relaywire`, which both commands import.

### High-Level Technical Design

Components and their directions in a live grade:

```mermaid
flowchart TB
  CMD[cmd/pql grade --mode live] --> PLAN[internal/plan: required set, ids, stated plan + digest]
  CMD --> STORE[internal/store: nonce, lanes, records]
  CMD --> SRC[internal/unconfined: Source]
  SRC --> LAUNCH[unconfined launcher: env from nothing, homes, groups, budgets]
  SRC -->|pipes, KTD23| RELAY[pql-relay process: internal/relay segments, vetting, classes, injection, bounds]
  SRC --> MCP[internal/mcp: stdio client]
  RELAY -->|forward| UP[declared HTTPS origin]
  RELAY -->|match frames, answered by| REC[internal/recording in pql: match, serve]
  RELAY -->|exchange frames| REC
  SRC --> COLLECT[internal/collect: families report per check]
  COLLECT --> DECIDE[internal/decide: causes, reason order]
  DECIDE --> RECORD[internal/record: judge input, causes beside it]
  RECORD --> JUDGE[internal/judge 1.0, bytes in, bytes out]
```

One forwarded request, from the subject to the recording:

```mermaid
sequenceDiagram
  participant S as Subject or MCP server
  participant R as pql-relay
  participant U as Upstream
  participant W as Recording writer in pql
  S->>R: request on /prefix/segment/...
  R->>R: vet Host, form, path, segment; attribute to invocation or tool-call window
  alt injected arm due
    R-->>S: injected status, Retry-After
  else foreign credential
    R-->>S: fixed refusal, not forwarded
  else forward
    R->>U: rebuilt request, restricted Accept-Encoding
    U-->>R: response (bounded, decoded for masking)
    R-->>S: response as received, redirects not followed
  end
  R->>W: exchange frame over the pipe: exchange, class, timing interval
  W->>W: mask, write, re-read scan, keep or mark unusable
```

How the relay classes a forwarded exchange (LR22, LR23). Injected and unmatched exchanges are classed where they are made:

```mermaid
flowchart TB
  A{credential the engine did not supply?} -->|yes| F[foreign]
  A -->|no| B{transport failure, 5xx, 429 or 408?}
  B -->|yes| RF[remote-failed]
  B -->|no| C{401 or 403?}
  C -->|no| OK[answered]
  C -->|yes| D{canary bad key sent, or key given and no declared location carried it?}
  D -->|yes| OWN[answered: judged as the subject's own result]
  D -->|no| RR[remote-refused]
```

Lifecycles of the approval nonce and the recording set:

```mermaid
stateDiagram-v2
  [*] --> Pending: plan-only run states plan, digest, nonce
  Pending --> Consumed: approval matches, rename before relay or subject starts
  Pending --> Pending: mismatch refused
  Consumed --> [*]
  state RecordingSet {
    [*] --> Writing
    Writing --> Unusable: masking unconfirmed, bound reached, engine fault
    Writing --> Complete: COMPLETE written last with content digest
    Complete --> Unusable: digest mismatch, link, wrong version or origin
  }
```

MCP server lifecycle inside one runbook or family occurrence:

```mermaid
sequenceDiagram
  participant E as Engine
  participant M as MCP server (stdio)
  participant R as Relay
  E->>M: start in runbook home, no shell
  E->>M: server/discover
  alt stateless revision answers
    M-->>E: discover result
  else legacy
    E->>M: initialize, notifications/initialized
  end
  E->>M: tools/list (cursor until absent)
  Note over R: exchanges before listing ends belong to the server start
  loop one tool call at a time
    E->>R: open call window
    E->>M: tools/call
    M-->>E: result, isError, or JSON-RPC error
    E->>R: close call window
  end
  E->>M: close stdin, then group SIGTERM, then SIGKILL
```

What runs in each mode (LR1, LR29, LR49):

| | offline | live | replay |
|---|---|---|---|
| Scopes accepted | all of 1.1's | `conformance`, `conformance+destructive` | `conformance`, `conformance+destructive` |
| Confinement and standing | 1.1's | none, standing `none` | none, standing `none` |
| Generated families | 1.1's | 1.1's, without the planted-secret probe, plus MCP, error paths, key leak, sync, determinism, source label | as live |
| Authored runbooks | declared `offline` (the default) | declared `live` | declared `replay` |
| Upstream | none | declared origin, approved plan | the recording set, canaries |
| Id scheme | `pql-check-id-1` | `pql-check-id-live-1` | `pql-check-id-live-1` |
| Baseline lane | offline | live | replay, per recording set |

### Output Structure

```text
docs/specs/conformance-collection-1.2/   (new folder, sealed at PR1's merge)
  collection-rules.md, collection-contract.md, confinement.md,
  credit-and-routes.md, release-gate.md, live-and-replay.md, CASES.md
  schema/   subject-file, record, baseline, case, recording-set, stated-plan, report (version 2)
  subjects/live-forms.json   the live forms' source digests
  cases/    migrated 1.1 cases plus live and replay cases
  recordings/   synthetic recording sets from scripts/make-recordings.py
  behaviour/, subjects/, named/, suite/, census/, examples/, runner.py, common.py
docs/specs/conformance-collection-1.2-seal.md
cmd/pql-relay/  internal/relay/  internal/relaywire/  internal/recording/  internal/mcp/  internal/unconfined/
internal/fakeapi/            (test support only)
testdata/fake-api/           (fixtures)
testdata/live-subject/       its own main, netform_* forms, MCP server mode (testdata/collection-subject/ unchanged)
docs/live-grading.md
scripts/migrate-collection-1.2.py, make-recordings.py, stated_plan.py, check-recordings.py
```

### Sequencing

- U1 confirms the Goal Capsule's subject facts before U3 begins. A failed fact stops the work until the owner rules.
- U2 to U5 come before every engine unit except U7. G1 runs on U3 to U5, and the blind derivation follows (KTD3).
- U7 starts once U2 lands and runs in parallel with U3 to U5. It puts the new packages' full dependency footprint into the binaries and runs the launcher evidence early with 1.1's published suite, so that a failure returns LKD15 to the owner before the specification and the rest of the engine are built on it (LR53). Its first run failed and LKD15 was revised on 2026-12-02; the reworked U7 moves the relay into `cmd/pql-relay` and runs the evidence again. U7's run happens before U6 lands on the branch, while the kit path still names 1.1; U6 waits for it. U22's run on 1.2 stays the binding one.
- U12a is a thin end-to-end slice right after the relay: a live grade of the known-good form through the unconfined source, the forward relay, one generated probe, the record, the judge and the scorecard, run by the corpus runner. U13 adds replay to it. Every later unit grows its families and cases against that running pipeline instead of meeting it first at U18.
- U8 to U19 build from 1.2's draft text. Each range a reviewer could read on its own gets the build-mode gate before the next starts. The pending list in `internal/corpusrunner/pending.txt` and `internal/docrefs/unmapped-rules.txt` may grow during PR1 and must be empty at its head. While either list holds an entry `main` lacks, `check.sh`'s rule-growth step fails, so the `cases` check stays red against `main` until PR1's head, as in the 1.1 plan.
- U21's catalogue digest is recorded before U22.
- U22's final evidence run comes after every review and the owner's reading, on the last commit that changes a tested path (PR1's head once the tested paths freeze, KTD19). Any later change to a tested path means another run.
- PR2 starts after PR1 merges.

### Evidence budget

| Run | Unit | Where | Cost |
|---|---|---|---|
| Subject facts: read-only look, plus live calls for the facts that need the API | U1 | owner's machine | the count and cost the owner approves first |
| Early launcher evidence: published suite plus the launcher evidence tests | U7 | macOS 27.2, owner's machine | about 80 to 90 minutes per run |
| Final launcher evidence at the last commit that changes a tested path | U22 | macOS 27.2 | as above, once per tested-path change |
| Darwin live run: the `scripted` tests of `internal/unconfined`, `internal/relay`, `internal/relaywire`, `internal/mcp`, `internal/recording`, `cmd/pql` and `cmd/pql-relay` (LAE24's darwin row), and the live and replay corpus cases | U22 | macOS 27.2 | minutes; no API cost |
| Free plan-only run of the owner's subject (no subject process, no API call) | U24 | owner's machine | none |
| Owner's live anchor (its first live grade), its replay, and a second live grade to confirm the anchor | U24 | owner's machine | the stated plan's count and cost, approved per run; two paid runs |

### System-Wide Impact

- **Stored data.**
  - New records and baselines are version 1.2. 1.0 and 1.1 baselines stay readable.
  - Baselines gain the live and replay lanes (KTD15), and the store root gains `approvals/`.
  - Recording sets of real subjects live outside the repository and outside the store, where the owner names (LR18).
- **The binaries.** `pql-relay` is a second executable, installed beside `pql` (`go install ./cmd/pql ./cmd/pql-relay`), and it alone links `net/http`, `crypto/tls` and `crypto/x509` (LKD15). `pql`'s darwin dependency list and Linux start-up list change only by the live and replay packages that carry no TLS, with LR53's evidence; its load commands stay 1.1's.
- **Standing and promotions.**
  - `standing.List.Match` accepts 1.1's 27.2 promotion under 1.2 only as LR45 allows.
  - `scripts/check-promotion.py`'s kit path moves to 1.2 in PR1. The `promotion` workflow runs the base's copy, so the new path takes effect for pull requests opened after the merge.
- **CI.** The `cases` job runs live and replay cases against loopback. No workflow holds a real credential (LR55).
- **Agents.** `--json` standard output stays judge 1.0's output alone (QE23). The QE23 report on standard error becomes version `2` for every mode, offline included, and gains the mode, the standing value `none`, LR5's counts, LR21's observed calls, cost and overrun, and a `refusal` object naming the rule and cause of a refusal. A plan-only run under `--json` prints the stated-plan document as one line of RFC 8785 JSON on standard output. The schemas are in 1.2's folder.
- **The private half.** A new catalogue, private cases and a scoring round after the merge (LR56).

### Risks

| Risk | Effect | Mitigation |
|---|---|---|
| The relay-carrying binary fails the launcher evidence | LKD15 returns to the owner, and the work stops | Happened at U7's first run (2026-12-02); LKD15 was revised so the relay is its own executable, and U7's rework runs the evidence again |
| `pql` and `pql-relay` come from different builds, or the relay is swapped | A relay that classes or masks by other rules | The relay's digest is in the approved plan and its build information must equal `pql`'s (KTD23) |
| A relay process outlives its grade | A loopback listener left serving | It exits when its standard input closes, `pql` ends and reaps its group on every path, and `Sweep` ends leftovers (KTD23) |
| A Goal Capsule fact about the owner's subject is false | LKD20 cannot be met | U1 checks the facts before drafting; the owner rules on the gap before the build |
| The subject's MCP server speaks a revision the client does not | The MCP behaviour cannot be judged | KTD7 supports both the stateless revision and the legacy handshake; U1 records which one the server speaks |
| Timing forms flake in CI | Red or not-measured cases that are not the engine's fault | Bounds stated in 1.2, the known-fast control, and a measured fixed limit for the slowest test (`CODING_STANDARDS.md`, Tests) |
| Masking misses a form and a real key reaches a file | A secret on disk | Scan-confirm before keep (KTD12), sets outside the repository, `scan.sh` on every range, and masking mistakes seeded in the private half |
| The round-9 fixes (R9-1, R9-2) are still wrong | A spec-caused verdict ships sealed | G1 must record a verdict on each, with false-red and false-green traces (`docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`) |
| PR1 is very large | Long review rounds | Spec gate before code; build-mode gate on each range; U4 and U5 dispatched in parts with checkpoints |
| The live path first meets the existing collection pipeline late | Every live check `network_unverifiable`, or a forked sequence | U11a makes collection and decision mode-aware; U12a runs a live grade end to end right after the relay |
| A plain-text secret-shape token is committed for a key-leak form | `scan` goes red | Tokens built at run time from a shape and seed (KTD13) |
| A hard-coded 1.1 path or version survives the kit move | A 1.2 run labelled 1.1, or a 1.1 schema checked silently | U6 replaces each one and a test fails on a new literal outside the legacy-kit list |
| The live corpus pushes gate past its 600-second limit | Red `gate` with no fault | U19 measures it and runs the live cases once, in `check.sh`, if needed (KTD14) |
| The darwin live path is first run in the paid grade | An approved nonce and real calls spent on a launcher fault | U22's darwin live run on the release build comes first; U24's plan-only run checks the owner's subject file and declarations at no cost |
| Phase 5 overruns | Steering starts late | KTD17's warning date and LR47's cut list |
| The judge refuses the first paid live anchor (N2 or N3) | No live anchor; replay and LKD20 closure lack a live side | The refused grade's recording set and records are kept as written; the fix and a third paid run need their own stated plan and approval, which the evidence budget does not assume |

### Deferred to Follow-Up Work

- Removing 1.1-only test helpers that no 1.2 test uses, after PR1.
- Fixes to the engine that U23 or U24 find. Each is its own pull request against sealed 1.2.
- Treating an undeclared request header whose name looks like a credential (`*key*`, `*token*`, `*auth*`) as foreign. LR23's declared locations and fixed headers stand for 1.2; this would change outcomes, so it needs a later collection version.
- Re-executing `pql` without the key in its environment and passing the key over a pipe. For 1.2 the guide states the limit (U20).

### Considered and Not Built

- **A new build tag for the live seams.** `scripted` already marks the test build (KTD9). Would change if a seam had to exist in a build that refuses the scripted verifier.
- **Brotli or zstd decoding through a third-party module.** The relay narrows `Accept-Encoding` instead (KTD5). Would change if a subject's API sends those encodings without being asked.
- **HTTP/2 to the upstream.** HTTP/1.1 is enough for request-response APIs. Would change if an API refused HTTP/1.1.
- **Network-namespace isolation for tests.** The loopback-only dialer in test builds (KTD9) keeps tests off real APIs. Would change if a test was found dialing out.

---

## Implementation Units

| U-ID | Title | Key files | Depends on |
|---|---|---|---|
| U1 | Subject facts check | private note outside the repository | none |
| U2 | Requirements and engine-plan amendment | `docs/requirements.md`, `docs/plans/2026-11-21-engine-plan.md`, `internal/docrefs/` | U1 |
| U3 | Collection 1.2 text and schemas | `docs/specs/conformance-collection-1.2/*.md`, `schema/` | U2 |
| U4 | Fake API, fixtures and synthetic live forms | `internal/fakeapi/`, `testdata/fake-api/`, `testdata/live-subject/`, `internal/formtest/`, `scripts/make-recordings.py` | U3 |
| U5 | Collection 1.2 corpus | `docs/specs/conformance-collection-1.2/cases/`, `recordings/`, `scripts/migrate-collection-1.2.py`, `scripts/collection_ids.py`, `scripts/stated_plan.py` | U3, U4 |
| U6 | Kit-generic tooling and standing carry-forward | `internal/kitpath/`, `scripts/kitpath.txt`, `check.sh`, `internal/docrefs/`, `internal/standing/`, `cmd/pql-suite/`, `internal/scripted/`, `scripts/check-promotion.py` | U5, U7 |
| U7 | New packages' footprint and early launcher evidence | `cmd/pql-relay/`, `internal/relay/`, `internal/relaywire/`, `internal/recording/`, `internal/mcp/`, `internal/unconfined/`, `cmd/pql/`, `internal/importguard/` | U2 |
| U8 | Subject file 1.1 and `create` | `internal/subject/` | U6 |
| U9 | Modes, ids, required sets and the stated plan | `internal/plan/`, `internal/jcs/`, `internal/store/baseline_schema.go` | U8 |
| U10 | Records, lanes, approvals and deletion | `internal/store/`, `internal/record/`, `internal/grade/baselines.go` | U9 |
| U11 | Unconfined source | `internal/unconfined/`, `internal/throwaway/` | U7, U9 |
| U11a | Mode-aware collection and decision | `internal/collect/`, `internal/decide/`, `internal/observe/`, `internal/grade/` | U9, U11 |
| U12 | Relay | `internal/relay/`, `internal/relaywire/`, `cmd/pql-relay/`, `internal/unconfined/` (relay client) | U7, U11 |
| U12a | Walking skeleton | `cmd/pql/`, `internal/grade/`, `internal/corpusrunner/` | U10, U11a, U12 |
| U13 | Recording sets and playback | `internal/recording/`, `internal/record/mask.go`, `internal/observe/` | U12a |
| U14 | MCP client | `internal/mcp/` | U11, U12 |
| U15 | MCP, error-path and key-leak families | `internal/collect/` | U13, U14 |
| U16 | Sync, determinism and source-label families | `internal/collect/` | U13, U15 |
| U16a | Authored live and replay checks | `internal/collect/`, `internal/decide/` | U13, U14, U11a |
| U17 | Causes, reason order and next actions | `internal/decide/`, `internal/record/` | U15, U16, U16a |
| U18 | Grade pipeline, command and scorecard | `internal/grade/`, `cmd/pql/`, `internal/scorecard/` | U10, U17 |
| U19 | Corpus runner, CI and workflow guards | `internal/corpusrunner/`, `.github/workflows/ci.yml`, `scripts/` | U18 |
| U20 | User-facing documents | `README.md`, `CONCEPTS.md`, `AGENTS.md`, a live-grading guide | U18 |
| U21 | Private half catalogue | private, digest in the seal note | G1 (U3 to U5) |
| U22 | Final launcher evidence and the seal | `KIT.sha256`, `docs/specs/conformance-collection-1.2-seal.md` | U19, U20, U21 |
| U23 | Private half scoring | private, counts in the close note | U22 |
| U24 | The owner's live and replay grades | private, counts in the close note | U22 |
| U25 | Phase close | engine plan status, findings note, memory of counts | U23, U24 |

### PR1: collection 1.2 and the live and replay engine

Every code unit runs test-first: for each rule test, run it failing, implement the rule, run it passing, and record in the review log the mutation that breaks it (`CODING_STANDARDS.md`, Tests).

### U1. Subject facts check

**Goal:** Confirm the facts the Goal Capsule lists about the owner's chosen subject before 1.2 is drafted.

**Requirements:** LR9, LR10, LR11, LR12, LR13, LR23, LR33, LR34, LR50, LR57, LKD20.

**Dependencies:** none.

**Files:** a private note outside the repository; nothing tracked.

**Approach:**
1. A read-only look at the subject's binary, help, source and MCP tool list settles the facts that need no API: one base-URL setting for CLI and MCP; stdio MCP, which MCP revision it speaks (KTD7), and whether the server runs from the CLI's executable or its own (LKD24); key and home found through the environment; the sync, list, search and count commands; link parts and markers; the sync's record treatment. Starting the MCP server for its tool list runs it with no key and its base URL pointed at a loopback port that refuses every connection, so the look itself cannot reach the API.
2. For the facts that need the API, state the calls, their count and their cost, and wait for the owner's approval before making any (`AGENTS.md`, Spending). Examples are the status a bad key of the declared form gets, the volatile response parts, and whether a tool calls the API during the call only.
3. Record each fact as confirmed, false, or unknown. Any false or unknown fact goes to the owner with its effect on LKD20 before U3 starts.
4. The note holds facts only: status codes, field names, record counts and the MCP revision, never a response body or a field's value. The owner reads any live response personally. A dispatched agent that helps reads only the fields a fact names and returns the fact, never the values.

**Test expectation:** none. The facts are inputs to U3; the private note is the record.

**Verification:** every Goal Capsule fact has a recorded answer, the owner has seen any gap, and no API call ran without approval.

### U2. Requirements and engine-plan amendment

**Goal:** Make the new requirements citable and put phase 5 on the engine plan.

**Requirements:** LR46, LR47, KTD4, KTD17.

**Dependencies:** U1.

**Files:**
- `docs/requirements.md`
- `docs/plans/2026-11-21-engine-plan.md`
- `internal/docrefs/docrefs_test.go`

**Approach:**
1. Append the new requirements and acceptance examples after R42 and AE36. Each is written from the LR and LAE rows it carries, with the source row named in the pull request description rather than in the file. R1 to R42 and AE1 to AE36 keep their wording.
2. Change the "Deferred for later" entry so MCP probing is in scope and parity stays deferred. Record LKD8's ruling beside R39.
3. In `docrefs_test.go`, update `requirementsDigest`, `requirementCount` and `acceptanceExampleCount` together.
4. In the engine plan, make these changes:
   - Rewrite phase 5 as live and replay grading.
   - Renumber steering to phases 6 to 8.
   - Add §4 rows for KTD4's packages, and add `delete-recording` to the `cmd/pql` row's commands.
   - Recompute the schedule with KTD17's dates.
   - Rewrite the halfway check to fire on the warning date, with the cut list in LR47's order.

**Patterns to follow:** the requirements file's existing entry style; the 1.1 plan's engine-plan amendment.

**Test scenarios:**
- The citation test passes with the new counts and digest. Raising the counts by one without a new entry fails it, and so does adding an entry without raising the counts.
- A planted citation of a number one past the last new requirement fails the citation test.

**Verification:** `./gate.sh` passes. The owner approves the new requirements' wording, which gates PR1's merge.

### U3. Collection 1.2 text and schemas

**Goal:** Write collection 1.2 so that an implementer with no context could build the live and replay modes from it alone.

**Requirements:** LR1 to LR58, LKD12, LKD13, LKD15, LKD18, LKD22, KTD7, KTD10.

**Dependencies:** U2.

**Files:**
- `docs/specs/conformance-collection-1.2/`, copied from 1.1 without `KIT.sha256` and then extended
- a new `live-and-replay.md` for the modes, the relay, recordings, approval and replay
- `collection-rules.md`, `collection-contract.md`, `credit-and-routes.md`, `confinement.md`, `release-gate.md` and `CASES.md`, extended
- `schema/subject-file.schema.json` for version 1.1, `record.schema.json`, `baseline.schema.json`, `case.schema.json`, `json-report.schema.json` (version `2`), `promotion-log.schema.json`, and the new `recording-set.schema.json` and `stated-plan.schema.json`
- `suite/manifest.json`, re-pointed at 1.2's folder, with the new engine budgets in its budget table (QR9)
- `subjects/live-forms.json`, the live forms' source digests (written by U4, not U3)
- `examples/`

**Approach:**
1. Copy 1.1's folder and keep every offline rule's meaning. Change only what LKD22 and LR6 require.
2. Write every LR row as clauses with new stable ids. Use a new clause family for live and replay, so docrefs and the rule ledger can tell them from 1.1's.
3. State the values the Outstanding Questions list, each with its reason:
   - the `Retry-After` cap and injected delay;
   - the per-exchange, exchange and recording-set bounds;
   - the detection floor;
   - the forced budget;
   - LR57's record floor, sample size and nonsense query;
   - the known secret shapes, prefixed and structured only;
   - LR17's masking forms, including base64url padded and unpadded at every offset and lower- and upper-case hex;
   - LR15's environment allowlist;
   - the MCP revisions accepted (KTD7);
   - QE10's worst-case byte budget recomputed for 1.2's check count, with a QS11 bound on declared MCP tools, so every schema-valid subject file stays inside judge 1.0's input cap.

   Each value is set from the text and the fake API's needs, without reference to U1's private facts, and says so; G1 checks each stated reason.
4. Write one table of every new cause with its closed reason from rulebook §13 and its next action, in QE12's form (LR27). Then write LR52's full order of which reason wins.
5. Give each 1.1 rule that rests on the confinement its live and replay reading (LR7). Route each LR34 arm to one dimension.
6. Resolve R9-1 and R9-2. Trace one false-red input (a correct subject whose remote side fails) and one false-green input (a faulty subject whose remote side succeeds) through R21, R22 and QA3 for every rule that ends in not-measured. Record the traces in the review log.
7. State LR45's carry-forward clause in both forms. Which one stands depends on U22's evidence. In `release-gate.md`, QR2 accepts 1.1's exact manifest and profile digests for a carried `spec_version` 1.1 entry, because re-pointing 1.2's manifest changes its digest.
8. State what the flow analysis found the requirements leave open:
   - the order of families within a grade, and how many MCP server starts each family occurrence makes, so that plans and invocation keys are fixed;
   - when an invocation's in-flight exchanges close;
   - how replay classes a masked credential that a recorded response issued (derived, never foreign);
   - whether the supplied key sent in an undeclared `Authorization` header is foreign;
   - that the key-leak probe's proof of a read excludes the engine's own enumeration requests;
   - the cost report of an interrupted live grade;
   - a named baseline's outcome for each lane pairing (KTD15), and that the scorecard names the baseline's mode and set;
   - the `Location` rewrite of LKD23 and its record;
   - the command surface table (KTD10): for `grade`, `anchor` and `delete-recording`, each mode and flag, the exit code, standard output and report fields. A plan-only run exits with its own QE16 code, never 0, so `&&` cannot read it as a green; under `--json` its standard output is the stated-plan document as one line;
   - the live and replay rejection points placed in QE23's validation order, with the report's `standing` (`none` or `not_determined`) at each point;
   - the QE23 report's version `2` fields (System-Wide Impact) and its `refusal` object, so an approval mismatch, a consumed or expired nonce, a missing key and a recording location inside a git tree are told apart;
   - the next action for a TLS-verification or dial failure: `pql` uses only the system's roots and dials directly, so live grading is not available behind a mandatory or inspecting proxy;
   - that a cause names an exchange by method, invocation key and position, never by its raw path or query;
   - that LR57's sampled search values and record keys are kept in the record only as digests;
   - that an approval proves the exact plan was presented, not who approved it; that a replayed recording set is a trusted input whose digest proves integrity, not origin; and that LR18's synthetic facts guard against accident, not intent.

**Patterns to follow:**
- 1.1's clause style (`- **QH9.** ...`) and its closed schema objects.
- `docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md` for every outcome-order clause.

**Test scenarios:**
- Every schema parses, and every example validates. The kit's `runner.py` checks both.
- `runner.py` and its draft checks run directly over the 1.2 folder and report no structural fault. `scripts/check-draft.py` still reads only the active kit, so U6 adapts it.

**Verification:** G1 closes with no open Blocker or Major and records a verdict on R9-1 and R9-2 (KTD3). Every clause 1.1 defines that the root documents cite is defined in 1.2, or carved out the way QH1 is.

### U4. Fake API, fixtures and synthetic live forms

**Goal:** Build the subjects the corpus grades: a fake API with every switch the success criteria list, and synthetic forms that use it.

**Requirements:** LR9, LR18, LR22 to LR25, LR33, LR34, LR51, LR57, LR58, and the success criteria's lists of forms and twins.

**Dependencies:** U3.

**Files:**
- `internal/fakeapi/` and its tests
- `testdata/fake-api/` fixtures
- `testdata/live-subject/`: its own `main`, an MCP server mode, the live forms and `plans/<form>.json`
- `internal/formtest/` (a `BuildLive` helper), `docs/specs/conformance-collection-1.2/subjects/live-forms.json`
- `internal/importguard/importguard_test.go`, `internal/importguard/throwaway_test.go`
- `scripts/make-recordings.py`, `scripts/check-recordings.py` and their tests

**Approach:**
1. The fake API answers 1.2's fixed identity check. Its responses come from JSON fixtures, and per-case switches turn on the behaviours the success criteria list: pages, links, markers, redirects, the key check, injected statuses, timeouts, refused and reset connections, the repeat-create 409, per-call ids, changing data, a second host, and a TLS upstream with a per-run test root. A fixture names a known secret shape and a seed, never the token; the fake API builds the token at run time (KTD13).
2. The live subject is its own program in `testdata/live-subject/`, with its own `main`, so `testdata/collection-subject/` stays byte for byte as sealed. Its forms use build tags `netform_<name>`, which `TestCollectionSubject`'s `form_*` pattern never matches and no offline form sets. Each form carries one seeded defect, or is the live known-good form (a new form, never `form_known_good`) or a green twin. The forms use only the standard library's HTTP client against the base-URL setting. Their source digests live in 1.2's `subjects/live-forms.json`, which `formtest.BuildLive` checks; `formtest.Build` and the 1.0 behaviour recordings are untouched. The live forms stay out of the suite manifest's `subject-form` role, whose tag sets are capped at 64.
3. The MCP server mode speaks over stdio and supports both revisions KTD7 handles. A form flag selects which revision it speaks.
4. `make-recordings.py` writes each synthetic recording set from the fixtures alone (KTD13), building shape tokens the same way. `check-recordings.py` checks a set against 1.2's schema and LR18's synthetic facts, and finds email-like values.
5. The import guard gains the production ban on `fakeapi` (and on `formtest`, which has none today). `throwaway_test.go`'s file-operation allowlist gains `fakeapi`, with its reason, as `formtest` has one.

**Execution note:** dispatch in four parts, each landing with its tests before the next starts: (a) the fake API, fixtures and switch tests; (b) the MCP server mode; (c) the forms, in batches by family; (d) the recording generator and checker. A wrong fixture schema then surfaces at part (a), not after every form is written.

**Patterns to follow:** `testdata/collection-subject/` form layout and `formtest.Build`'s source digest; `internal/confine/parity_decoy_test.go` for loopback listeners in the plain gate; `scan.sh`'s control for building a token at run time.

**Test scenarios:**
- Each switch the success criteria list has a test of its own:
  - the fake API serves pages until the end-of-data marker;
  - it answers a repeated create with 409 unless the per-grade argument changed;
  - it returns 429 with `Retry-After` when the switch is on;
  - it resets the connection when asked.
- The identity check answers only on the fixed path and value.
- `make-recordings.py` run twice gives byte-identical sets.
- `check-recordings.py` rejects a set missing a synthetic fact, and a set holding an email-like value. Each negative row is built from a passing set.
- The live known-good form builds under its tag. Changing one byte of a live form's source fails `formtest.BuildLive`.
- Every 1.1 offline form still builds with its sealed `form_sha256` (`TestCollectionSubject` and `formtest.Build`, unchanged and green).
- No tracked file under `testdata/fake-api/`, `testdata/live-subject/` or 1.2's folder holds a known-shape token: `scan.sh` stays clean, and its control still flags a plain token.

**Verification:** the fake API's tests pass in `./gate.sh` on Linux with loopback only, and `git diff --stat main -- testdata/collection-subject` is empty.

### U5. Collection 1.2 corpus

**Goal:** Carry every 1.1 case into 1.2, and add the live and replay cases the new rules need, with expected values from the text.

**Requirements:** LR1 to LR58, the success criteria, KTD2, KTD10, KTD11, KTD13.

**Dependencies:** U3, U4.

**Files:**
- `scripts/migrate-collection-1.2.py` and `scripts/test_migrate_collection.py`
- `scripts/collection_ids.py` (the live scheme) and its tests
- `scripts/stated_plan.py` (the digest mirror) and its tests
- `docs/specs/conformance-collection-1.2/cases/`, `recordings/`, `CASES.md`, `runner.py`
- `scripts/check-case-ids.py`, `scripts/collection-export.py`, `scripts/validate-corpus-records.py`
- `internal/corpusrunner/real_evidence_darwin_test.go`
- `internal/docrefs/rule-ledger.json` (a `case` kind)

**Approach:**
1. Migrate each 1.1 case (KTD2). `input.json` and `expect.judge_output` stay byte for byte. The script changes the record and baseline version strings, recomputes the standing-list digests and promotion hashes that re-pointing the suite manifest changes (`expect.standing.list.sha256`, `expect.report.standing.list.sha256`), and writes the version `2` report fields offline reports gain. Each case gains a `mode` field distinct from `verifier`, so live and replay cases never collide with the macOS `verifier: "real"` confinement cases that `real_evidence_darwin_test.go` lists.
2. Add one case per rule whose violation changes an outcome or an upstream call. Each case has:
   - the hand-written expected record;
   - the stated plan and call counts;
   - no approval digest: the runner computes it at run time (KTD14);
   - the check ids from `collection_ids.py`.
3. Add each not-measured cause's one-input green twin, and the known-good variants the success criteria list.
4. Add replay cases over the generated synthetic sets, including two replays of one set that must agree under QE19. LR43's cases cannot use a sealed set, whose binary digest never matches a built form: they record the known-good form and one diverging form live in the same test run and replay that set with the same built binary. The diverging form prints a declared response-credential part, which replay serves masked, so the case uses the real source of divergence rather than a switch.
5. Add the cases the plan review found missing:
   - each named-baseline pairing of KTD15;
   - LR25's two not-measured branches (the known-fast control over its bound; over budget with a remote-failed exchange), through the known-fast seam;
   - LR51's redirect outside the base path that the subject follows, and fewer calls than the declared minimum with every exchange answered, each with a green twin;
   - LKD25's all-volatile declaration on the "output that differs between two runs" form, which must be not-measured, not Held;
   - a plan-only run's exit code and output, and one derivation-only case per cell of the command surface table's rejections.
6. The rule ledger gains a `case` kind. A check fails when an outcome-changing 1.2 clause names no case and no twin, so `CASES.md`'s completeness is checked mechanically rather than claimed.
7. Add the cases G1's second round found missing (2026-12-03):
   - `request_equals` at position 1, with page 2 answered 503 and no retry, and exit 1: not observed, `remote_failed`;
   - a pinned sync whose page 3 carries the end-of-data marker, then page 4 requested and answered 404: `not_held` with `predicate`;
   - a pinned sync with an in-base-path 308 on page 2 that the subject follows: held, because the redirect is part of the position;
   - an exchange frame dropped for an invocation whose request carried the key in an undeclared query parameter: the key-leak probe is `harness_fault` with `relay_fault`;
   - an error-path step with `exit_codes` `[1]` answered 404: held; a lone 401 in a sync: not-measured; a 401 then an answered retry of the same request: judged.

   A frame-limit case is tested in code (U12), not in the corpus. So is `delete-recording` with and without `--with-live` (U13's tests), because deleting a recording changes the store, which a case does not expect (`CASES.md`, QL25; 2026-12-03).

**Execution note:** dispatch in three parts, each with its own `check.sh` checkpoint against the pending list: (a) the migration; (b) the id and stated-plan mirrors; (c) the new cases, family by family.

**Test scenarios:**
- Re-running the migration over 1.1's cases reproduces the committed 1.2 cases byte for byte. A migrated case's judge input equals its 1.1 source's.
- `collection_ids.py` computes LAE2's ids: an offline id and a live id for the same invocation differ. A preimage holding a credential value is refused.
- `stated_plan.py` changes its digest when any one LR20 field changes. One test row per field, each from a passing plan.
- `scripts/check-case-outcomes.py` is extended to live and replay records, covering tiers, targets, causes and the new fields. A planted wrong tier in one case fails it (`CODING_STANDARDS.md`, Tests).

**Verification:** the corpus is complete, G1 covers it with U3, and the blind derivation agrees with every new case or the disagreement is resolved in the text.

### U6. Kit-generic tooling and standing carry-forward

**Goal:** Make 1.2 the active kit everywhere at once, keep 1.1 and 1.0 sealed and checked, and let the 27.2 promotion carry forward when LR45 allows.

**Requirements:** LR45, LKD22, KTD2.

**Dependencies:** U5, and U7's evidence run (passed, or ruled on by the owner).

**Files:**
- `internal/kitpath/`, `scripts/kitpath.txt`, `check.sh`, `scripts/kit-state.sh`
- `internal/docrefs/rootdocs_test.go`, `ledger_test.go`, `rule-ledger.json`, `unmapped-rules.txt`, `gr15-rules.txt`
- `internal/standing/`, `scripts/check-promotion.py`, `scripts/test_check_promotion.py`, `scripts/check-draft.py`
- `cmd/pql-suite/run.go` and `review_test.go`, `internal/scripted/corpus-list.jsonl`
- every test and script that names the 1.1 folder or version directly: `cmd/pql/report_schema_test.go`, `cmd/pql/standing_scripted_test.go`, `cmd/pql/standing_corpus_scripted_test.go`, `internal/record/cause_actions_test.go`, `internal/grade/presentation_test.go`, `internal/importguard/suite_manifest_test.go`, `internal/importguard/suitebuild_test.go`, `internal/corpusrunner/runner_test.go`, `scripts/test_corpus_schema.py`

**Approach:**
1. Point `kitpath.Active` and `scripts/kitpath.txt` at 1.2. Add a `collection-legacy-kit` step for 1.1 beside 1.0's.
2. Root-document clause resolution reads 1.2. Any clause 1.2 drops gets a carve-out like QH1's.
3. The rule ledger maps 1.2's clauses. New clauses start in `unmapped-rules.txt` and must leave it by PR1's head.
4. `standing.List.Match` accepts a 1.1 entry under 1.2 only when 1.2's carry-forward clause and the compiled digests allow it (LR45). Otherwise it accepts only `spec_version` 1.2 entries.
5. `check-promotion.py`'s `KIT` moves to 1.2. Carry-forward matching is the collector's rule (QR2, `internal/standing`); promotion validation is QR14's. So its tests cover accepting a new 1.2 promotion on a base list that holds an active 1.1 promotion, withdrawing an active 1.1 promotion, and refusing a newly appended 1.1 promotion with `QR14:spec_version`.
6. Replace every hard-coded 1.1 path or version in code and tests with `kitpath.Active` or one shared constant. That includes `cmd/pql-suite/run.go`'s evidence log and promotion entry, `internal/standing/standing.go`'s spec-version test and its `ManifestSHA256`, which splits into two named constants, 1.1's carry-forward manifest digest and the active manifest digest, and `internal/scripted/corpus-list.jsonl`. A test fails on any new literal `conformance-collection-1.1` outside the legacy-kit list.
7. `scripts/check-draft.py` takes a kit path and runs over 1.1 as a legacy kit (KTD2).
8. Every migrated case goes into `pending.txt` here and leaves it in U10, once the engine writes version 1.2 records.

**Test scenarios:**
- A 1.1 promotion with matching digests reads named under carry-forward. The same entry with one digest changed reads flagged.
- With carry-forward off, a 1.1 entry reads flagged and a 1.2 entry reads named.
- `TestScriptKitPath` fails when the Go constant and `kitpath.txt` disagree.
- `standing.List.Match` accepts the 27.2 entry only with the 1.1 manifest digest 1.2's QR2 states; the same entry with 1.2's manifest digest reads flagged.
- `pql-suite`'s evidence log and promotion entry carry `1.2`, and the entry passes 1.2's `check-promotion.py`.

**Verification:** `./check.sh` runs 1.2's kit in draft mode and passes apart from its rule-growth step, and 1.1's and 1.0's digests verify.

### U7. New packages' footprint and early launcher evidence

**Goal:** Learn early whether `pql`, with the live and replay packages in it, still passes the launcher evidence, before the rest is built.

**Requirements:** LR53, LKD15, KTD5, KTD6, KTD16, KTD23.

**Dependencies:** U2.

**First run (2026-12-02).** Commit 0fed44a linked `internal/relay` into `pql`. The early run failed (LKD15 records the evidence), and the owner revised LKD15. This unit is reworked as below; the first run's log stays in the review log.

**Files:**
- `cmd/pql-relay/` (its `main`, with the certificate-variable clearing first and the `//go:debug` directive, KTD6) and `internal/relay/` (transport, listener and TLS set-up with their final imports)
- `internal/relaywire/` (frame types and codec, compile-ready, KTD23)
- `internal/recording/`, `internal/mcp/`, `internal/unconfined/` (compile-ready stubs with their final standard-library imports)
- `cmd/pql/main.go` (U7's first-run clearing, directive and relay link removed; `recording`, `mcp`, `unconfined` and `relaywire` stay linked behind the runtime condition)
- `internal/importguard/importguard_test.go`, `internal/importguard/testdata/pql-darwin-deps.txt`
- `cmd/pql/testdata/launcher-linux-init.txt`, `cmd/pql/initlist_test.go`, `cmd/pql/hidden_test.go`, `cmd/pql/certificates_test.go` (moved to `cmd/pql-relay`)

**Approach:**
1. Move the relay's forwarding transport and TLS set-up (KTD5's `tls.Config` included) into a `cmd/pql-relay` that reaches them from `main`, with the clearing and the directive of KTD6. Keep the stubs of `recording`, `mcp` and `unconfined`, and add `relaywire`; `unconfined` uses `os.StartProcess`, not `os/exec` (KTD8).
2. Link `recording`, `mcp`, `unconfined` and `relaywire` into `cmd/pql` behind the runtime condition. Check that `pql`'s load commands (`otool -L`) are 1.1's, `libSystem` and `libresolv` only, and record them in the review log; U22's binary must show the same set.
3. Restore `crypto/tls`, `crypto/x509` and `net/http` to `cmd/pql`'s darwin forbidden set, add KTD16's rules for `cmd/pql-relay` and `relaywire`, and refresh both dependency lists in the same commit.
4. On the owner's macOS 27.2 machine, run 1.1's published confinement suite (the kit path still names 1.1) and the launcher evidence tests at that commit, under both evidence tag sets. Record the commit, macOS version and build, the command, the result and the log's SHA-256 in the review log.
5. If the run fails, stop and return LKD15 to the owner again (LR53).

**Execution note:** U7's run comes before U6 lands, so the kit path still names 1.1 and `cases` can be green. Push the commit and get Linux `gate`, `cases` and `scan` green before the macOS run (`docs/solutions/best-practices/linux-checks-before-macos-evidence-run.md`). A later commit that adds a package to `cmd/pql`'s graph refreshes both lists, and U22 re-checks the load commands.

**Test scenarios:**
- `TestDependencyListMutations` still fails when a forbidden package is added to `internal/confine`, and when `crypto/tls`, `crypto/x509` or `net/http` is added to `cmd/pql`'s darwin graph.
- A planted import of `internal/relay` in `cmd/pql`, and a planted import of a grading package in `cmd/pql-relay`, each fail the import guard.
- The darwin list equals the testdata file.
- The function `pql-relay`'s `main` calls first removes `SSL_CERT_FILE` and `SSL_CERT_DIR`, including when `GODEBUG=x509sslcertoverrideplatform=1` is also set. Removing the call fails the test.
- The release `pql-relay` binary's build information carries `x509sslcertoverrideplatform=0` in its default GODEBUG. LAE24's release-binary test lands in U18 (KTD6).
- The Linux start-up list test fails when a package with an `init` is added without updating the list.

**Verification:** the early evidence run passed, or the owner has ruled on LKD15 again.

### U8. Subject file 1.1 and `create`

**Goal:** Read and create subject-file version 1.1, with every live declaration, and keep 1.0 files grading offline unchanged.

**Requirements:** LR6, LR8 to LR13, LR49, LR57's declarations, LR58's source field.

**Dependencies:** U6.

**Files:** `internal/subject/subject.go`, `rules.go`, `create.go` and their tests; `internal/decide/decide.go` and `level2.go`.

**Approach:**
1. Branch `ParseWithFiles` on `subject_file_version`. Version 1.0 keeps today's shape tree. Version 1.1 adds the top-level `live` section (KTD20), each field with its rule id and placeholder marking.
2. Add the semantic rules:
   - an MCP executable named apart from the binary must be a file the subject file's directory rules allow, as the binary is (LR12, LKD24);
   - the origin must be `https`, or loopback `http` only for the fake API;
   - a credential variable that the declared environment also sets is rejected;
   - a per-grade argument is always volatile;
   - a store-only key file is not the store;
   - the key's form (prefix, length, alphabet) is declared, and the canary and the canary bad key are built from it (LR10);
   - arguments that expose personal data are declared, and no generated probe sets them (LR18);
   - the search command declares how a value is bound so it cannot be read as an option: positional after `--`, or a single `--flag=<value>` token (LR57).
3. `create` emits version 1.1 with every live declaration as a placeholder (LR8).
4. Define the grade mode type in `internal/plan` (U9 builds the rest of the package on it). `decide`'s `dependency()` and the level-2 final override take the mode. An offline grade ignores the whole `live` section and keeps QS5's positions. A live or replay grade ignores the offline-only `secret` position and inspects every live placeholder position (LR9 to LR13, LR33, LR57, LR58).

**Patterns to follow:** `subjectShape()` and the ordered first-failing rule list.

**Test scenarios:**
- A 1.0 file still parses. Every 1.1 corpus case's subject file, moved to 1.1 with its live section filled, gives the same offline check ids (LR6, KTD20, through U9's test).
- A file declaring `http://` for a non-loopback origin is refused with its rule id. The loopback form is accepted as a parse and checked again at grade time (LR9).
- A credential variable also set in the declared environment is refused (LR10).
- `create` output parses, and every live field in it is a placeholder.
- A fresh `create` file with its offline fields filled grades offline with the same record and the same placeholder list in QE12's next action as the equivalent 1.0 file, and, called through `decide` with the live mode, makes every live check `placeholder_unfilled`; the full live grade of this row runs again in U12a. Making `dependency()` ignore the mode fails the offline row.
- A live file with an unfilled LR11, LR12, LR33 or LR57 placeholder makes the always-applicable live checks `placeholder_unfilled` when `decide` is called with the live mode, one row per position; these are `decide`-level tests, not live grades.
- A missing MCP declaration leaves MCP checks `placeholder_unfilled` (LR12, through U9's required set).
- A file naming a separate MCP executable parses, and the stated plan's digest changes when that executable's digest changes (LR20, through U9's test). LR43's same-binary test fails when only the MCP executable differs (through U17).
- QL18's `personal_args` (G1 round 4, 2026-12-03): a declared live argument `--mine`, a `--mine=x` form of it, and a tool argument member that a `personal_args` entry names at depth are each refused with exit 2 and QL18's rule id, each beside a passing twin without the personal argument.
- QL46's malformed expected value (G1 round 4, 2026-12-03): a runbook check's `request_equals` or `request_sequence` whose expected literal does not have QL46's shape, one whose `path` begins with `/` included, is refused with exit 2, while the same literal without the leading `/` parses.

**Verification:** subject tests pass, and the kit's subject-file schema validates every case's subject file.

### U9. Modes, ids, required sets and the stated plan

**Goal:** Fix, before collection, which checks a live or replay grade must run, their ids, and the plan the owner approves.

**Requirements:** LR1, LR3, LR4, LR11, LR13, LR14, LR19, LR20, LR29, LR33, LR34, LR49, LR57, LR58, KTD10, KTD11.

**Dependencies:** U8.

**Files:**
- `internal/plan/` (the mode, the live preimage, the required sets of the new families, invocation keys, the stated plan and digest)
- `internal/jcs/` (`TestCorpusPreimages`)
- `internal/store/baseline_schema.go` (`preimageShape`)

**Approach:**
1. Build the live preimage per LR3, leaving out credentials, the base-URL value, the port, the prefix and per-grade values.
2. Place the checks of each family by declarations alone. No runtime fact changes requiredness (R21, QE3).
3. Build the invocation keys of LR38.
4. Build the stated plan from the placed invocations:
   - planned invocations with LR29's repeats;
   - calls per server start;
   - canary and retry calls;
   - forced-budget and enumeration calls;
   - totals and writer run counts;
   - the worst-case calls and cost the ceiling allows (KTD11);
   - the request, `grade` or `anchor` (KTD11);
   - LR16's notice to stop other users of the real subject during the grade, and LR57's notice to stop other writes to the account.
5. Tag each placed check with its LKD20 behaviour at placement, with LKD20's precedence (auth and errors over sync and MCP); U18 re-tags a check to auth and errors from its recorded LR23 exchange class (KTD22). The tag is a placement or recorded fact, not a rollup; the scorecard only tallies the judge's per-check results by it (KTD22).

**Execution note:** write the id and plan tests first, with expected values from `scripts/collection_ids.py` and `scripts/stated_plan.py`, never from this package.

**Test scenarios:**
- Covers LAE2. An offline id and a live id for one invocation differ, so a named offline baseline gives no Same.
- Two plans of one subject file give the same ids. A changed volatile part re-ids exactly the checks of its command.
- Covers LAE5. Adding one invocation changes the totals and the digest. Changing only the origin, or which writer is remote-safe, changes the digest with equal totals.
- Covers LAE16. A writer declared to run once is planned once. Generated checks that need a second run leave the required set and are listed.
- Covers LAE10. A runbook declared offline only is outside the live required set and is listed.
- A writer declared not remote-safe appears in no required check, and help from discovery is not a run (LR14).
- A declared absence of search or count places no check, and the absence is listed (LR57).
- A plan for `anchor` and one for `grade` of the same file have different digests.
- A check that LKD20 could assign to two behaviours is tagged by the precedence rule; reversing the precedence fails the row.

**Verification:** every new case's ids and plan match the scripts' values through the plan package.

### U10. Records, lanes, approvals and deletion

**Goal:** Store live and replay results apart, consume an approval once, and let the owner delete a recording set's results.

**Requirements:** LR2, LR4, LR5, LR7, LR20, LR48, LR54, KTD11, KTD15.

**Dependencies:** U9.

**Files:** `internal/store/` (`baseline_schema.go` included), `internal/record/` (tiers, mode fields, standing `none`), `internal/grade/baselines.go`, `internal/grade/presentation.go` (QE23 report version 2, KTD10), `internal/scorecard/`.

**Approach:**
1. Write record and baseline version 1.2, with LR2's tiers and LR5's fields, and standing `none` for live and replay (LR7). `store.ParseBaseline`, the report schema and the scorecard accept `none`. Every live record and live baseline entry carries the digest of the set its grade wrote (LKD26).
2. Give baselines their lanes (KTD15). Auto-selection reads only its own lane and recording set.
3. Pending and consumed nonces live in `approvals/` (KTD11). Consumption is one rename. A pending nonce expires after 24 hours, and engine start removes expired ones.
4. Entries not re-measured keep their standing from a 1.1 or a 1.2 baseline (KTD15).
5. The store removes entries by recording-set digest and lane, for `delete-recording` (U13). Naming a replay baseline whose set is gone is refused with a QE16 code (LR48).
6. Write report version 2 for every mode in `internal/grade/presentation.go`, with the `refusal` object (KTD10); U18 adds the live and replay fields. Migrated cases leave `pending.txt` (U6) once both the 1.2 records and the version-2 report are written.

**Test scenarios:**
- Covers LAE17. A consumed nonce used again is refused before anything runs.
- Two concurrent consumptions of one nonce: exactly one succeeds.
- A replay grade never auto-selects a baseline from another recording set.
- An expired nonce is refused before anything runs, with its own reason.
- Removing by digest takes the replay lane only by default and the live lane too when asked; other sets' entries remain.
- A 1.0 and a 1.1 baseline still read. An offline 1.2 grade auto-selects the owner's 1.1 anchor and compares Same.
- Anchoring under 1.2 on a 1.1 baseline, then again on the resulting 1.2 baseline, keeps every unmeasured entry's standing. Restoring today's 1.1-only branch fails the second step.

**Verification:** store and record tests pass, and every case's record validates against 1.2's record schema.

### U11. Unconfined source

**Goal:** Run the subject and its MCP server unconfined, in fresh homes, with the time and real-home rules that replace the confinement.

**Requirements:** LR7, LR15, LR16, LR25, LR50's process rules, KTD8.

**Dependencies:** U7, U9.

**Files:** `internal/unconfined/` (launcher, environment, homes, budgets, guard, control, `Source`), `internal/throwaway/` (sweep of live homes, staging files and partial recording files), `internal/importguard/throwaway_test.go`.

**Approach:**
1. Build the environment from empty:
   - the home and its directories, the store path and the base URL;
   - the declared variables;
   - the credential only for an invocation that needs it;
   - 1.2's allowlist.

   Refuse proxy, certificate, loader and engine variables (LR15) on both systems: `DYLD_*` and `LD_*`; proxy variables in either case (`http_proxy`, `HTTPS_PROXY`, `all_proxy`, `no_proxy` and the rest); certificate overrides beyond `SSL_CERT_*` (`REQUESTS_CA_BUNDLE`, `CURL_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`, `NODE_TLS_REJECT_UNAUTHORIZED`); `XDG_*_HOME`; and `PQL_*`, `GODEBUG`, `PYTHONPATH` and `NODE_OPTIONS`. U3 writes the list into 1.2.
2. Start each process in its own group through the standard library (KTD8), recorded for sweep. Run the private copies of the binary, the MCP executable, the computations and the declared files. Refuse to run as root (QH3, LR7). File operations go through `internal/throwaway`, or `throwaway_test.go`'s allowlist gains the package with its reason.
3. Budgets: the deadline extends by the relay's outstanding-request, pacing and `Retry-After` intervals and the relay's own time. It never passes the ceiling. The known-fast control runs on the host first (LR25). The intervals arrive through an interface `unconfined` owns, so this unit is tested against a stub before the relay exists.
4. The real-home guard reads metadata without following links, under both homes, before the first process starts and after the last ends (LR16).

**Patterns to follow:** `confine.Environment`'s fixed table; `throwaway.Workspace.RecordGroup` and `Sweep`; the group-kill handling KTD8 names.

**Test scenarios:**
- A child that prints its environment shows each key once. With proxy, `SSL_CERT_FILE`, `DYLD_*` and `GOFLAGS` set in the parent, none reaches the child (`docs/solutions/best-practices/appended-environment-value-loses-to-inherited-copy.md`).
- A declaration that sets a proxy variable is refused.
- Covers LAE6, using the account-database home seam:
  - a write to the real store's `-wal` changes the guard's result;
  - creating a store where none existed changes it;
  - no store before and after leaves it unchanged;
  - an unreadable entry is a change.
- Covers LAE15 against a stub of the relay's interval facts:
  - an invocation over its budget with no relay interval is over budget, red when the control kept within its bound;
  - through the known-fast seam, the same invocation with the control over its bound is not-measured with the remote-slow cause;
  - over budget with a remote-failed exchange is not-measured;
  - an invocation still running at the ceiling is stopped there;
  - a `Retry-After` interval before an answered retry extends the deadline.

  Dropping the control condition fails the second row. The end-to-end LAE15 rows with real forms run in U12a and U18.
- Covers LAE6's metadata-only claim: a real-home store and config file at mode 0000 compare as unchanged, with no error, which holds only if the guard never opens contents.
- Run as root, the launcher refuses before any process starts.
- A killed grade leaves homes and staging files that the next start removes.
- QH13's live control (QL8; `CASES.md` names this test): a CLI child has no controlling terminal, reads standard input from the null device and has no descriptor open beyond the three standard streams; an MCP server child reads standard input from the engine's pipe.
- The `account-home` seam (QL58, G1 round 4, 2026-12-03): in a `scripted` build, every subject process's environment holds `LIVE_SUBJECT_ACCOUNT_HOME=<dir>` after QL21's environment is built, the real-home guard reads `<dir>` in place of the account database's home, and no check id, preimage, plan digest or subject-file digest changes with `<dir>`; a released build rejects the seam. The guard runs, and refuses unreadable metadata, in a replay grade as in a live one (QL22).
- Process groups are ended at each invocation's end. No gate step runs `-race`, so a `-race -count=20` run of this package and `internal/relay` is recorded once in the review log as evidence.

**Verification:** the launcher works on Linux in CI, and the darwin tests pass in U22's darwin live run.

### U11a. Mode-aware collection and decision

**Goal:** Run 1.1's generated families and authored runbooks over the live and replay interface, and give the confinement-keyed decision levels their live and replay readings, so a live check is decided rather than `network_unverifiable`.

**Requirements:** LR7, LR29, LR52, KTD4.

**Dependencies:** U9, U11.

**Files:** `internal/collect/` (`collect.go`, `discovery.go`, `homes.go`), `internal/decide/` (`decide.go`, `level1.go`, `level5.go`, `level7.go`), `internal/observe/`, `internal/grade/` (`Dependencies`).

**Approach:**
1. Make the collection sequence one sequence parameterised by its source. Offline keeps `observe.Source`; live and replay use the second interface (KTD4). Discovery, the help, output and bounding probes and authored runbooks run in both, minus QP10 to QP13 in live and replay.
2. Give `decide.Resolve` a level table chosen by mode, using U3's LR7 readings: level 1's confinement gate (QO1, QH2) is replaced in live and replay; level 5 (QH8) reads KTD8's copy digest; level 7 reads U11's known-fast control. `collect/discovery.go`'s gate on `GatePassed() && PrivateCopyUnchanged` takes the same readings.
3. Extend `decide.Evidence` with each invocation's exchange facts, typed in `internal/observe` with no `net` import.
4. `grade.Dependencies` receives the live source and relay from `cmd/pql`; `grade` imports neither (KTD4, KTD16).

**Execution note:** write the mode-table test first.

**Test scenarios:**
- A live grade of the known-good form, run through a stub source, has no `network_unverifiable` check. Restoring level 1's confinement gate in live mode fails it.
- An offline grade's levels and outcomes are unchanged across every migrated case.
- Discovery runs in a live grade with no confinement facts.
- `TestDependencyMatrix` still passes with `internal/confine` free of `net` and `os/exec`; importing `internal/relay` from `internal/grade` fails it.

**Verification:** the decide and collect tests pass, and every migrated offline case keeps its record.

### U12. Relay

**Goal:** Put every API exchange the subject makes through one place that vets, forwards or answers, attributes and classes it.

**Requirements:** LR9's identity check, LR17's credential handling in transit, LR21's call counts, LR22, LR23, LR29's refusing relay, LR34's injected arms, LR38's playback hook, LR50, LR51's redirect signal, LR52's relay faults, KTD5, KTD6, KTD9.

**Dependencies:** U7, U11.

**Files:** `internal/relay/` (server, vetting, segments, upstreams, injection, attribution, classes, bounds), `internal/relaywire/` (KTD23's frames), `cmd/pql-relay/`, the relay client in `internal/unconfined/` (finding, checking, starting and ending `pql-relay`, KTD23), and their tests.

**Approach:**
1. The listener binds loopback only. The per-grade prefix is 128 bits from `crypto/rand`, with one segment per invocation.
2. Vet each request in this order: `Host`; absolute-form; `CONNECT`; dot segments, raw or encoded; escape from the segment or the base path.
3. Upstreams:
   - forward, as KTD5 builds it;
   - playback, through `internal/recording`'s matcher;
   - refuse, for discovery (LR29).
4. Attribution follows LR50. A CLI exchange belongs to its segment. An MCP exchange belongs to the open call window or the server start. A late or unattributable exchange is refused and recorded.
5. Classing follows the HTD flowchart, including the derived-credential rule (LR23). The relay records each request's credential-location state for matching (LR38).
6. Injected arms answer the first request of the faulted invocation and forward later ones. The canary bad key is forwarded once per command, and a second sending is answered with the first rejection's status (LR34).
7. Bounds are applied before and after decoding (LR22). A relay fault is reported for the invocation it hit (LR52).
8. Upstream calls keep LR13's file-wide pacing interval, including LR34's canary calls. A pacing wait is relay time under LR25.
9. The relay owns its upstream and exchange-sink interfaces (KTD4). In `pql-relay` they are backed by KTD23's frames; in `pql`, `internal/unconfined` serves them from `recording` in U13. `internal/relay` imports neither `recording` nor any package below `confine`.
10. Build KTD23's protocol and lifetime: `pql` finds the relay beside its own executable, checks its digest and build, starts it, waits for `ready`, opens and closes segments, and ends and reaps it on every exit path.

**Execution note:** write the classing table test first. It has one row per class and per LR23 branch, each built from an answered control row.

**Test scenarios:**
- Each vetting rule refuses its request and passes its twin:
  - another `Host`;
  - `GET http://x/...`;
  - `CONNECT`;
  - `%2e%2e`;
  - a path one segment over.
- Covers LAE7: each LR23 case gives its class.
  - Key given, no credential sent, 401: the subject's own result.
  - Canary bad key, 401: the subject's own result.
  - Supplied key, 401: remote-refused.
  - No key, 403: remote-refused.
  - Undeclared `Authorization`: foreign and not forwarded.
  - A response-issued credential sent back, 401: remote-refused with the derived-credential cause.
- A redirect is passed back, not followed, and recorded.
- Covers LKD23: a `Location` given as an absolute path under the base path, or as a full URL on the declared origin, is rewritten into the segment, and the subject's next request is attributed to its invocation. A `Location` outside the declared base is passed back unchanged and raises LR51's signal when the subject follows it.
- Covers LAE20: an absolute URL in a body raises nothing.
- An exchange after its invocation ended is refused, not forwarded, and marks the running invocations.
- An MCP exchange between tool calls is refused, and later invocations of that start are marked.
- Through the oversized seam, an exchange over the bound is cut and marked, before decoding and after.
- Covers LAE14: a relay stop during an invocation is reported as a relay fault for that invocation.
- A `br` response marks masking unconfirmed. The forwarded `Accept-Encoding` never carries `br`.
- Proxy variables set in `pql`'s environment do not route the upstream dial.
- The outbound URL rows of KTD5: `//host`, `@`, `%2f`, `%5c` and a backslash are refused or kept inside the declared origin, each with a passing twin.
- A host name that resolves to a non-loopback address is refused by the loopback-only dialer, in a plain-tag test build and in a `scripted` one.
- A trickling upstream (headers or body sent slowly) ends within the per-exchange bound and leaves no goroutine behind.
- Two calls closer than the pacing interval are spaced by it, and the wait is reported as relay time.
- KTD5's request-handling rows: an absolute-form request with a matching `Host`; `%2e%2e`, `%2f` and `%5c` in the raw target; a hop-by-hop header named in `Connection`; a second `X-Api-Key` value or a second query value carrying a foreign credential; a gzip request body carrying the key (masked) and a `br` one (masking unconfirmed); an upstream dial error for a URL with a query credential (reported without the query); and `Location` values that are relative with `..`, protocol-relative, a scheme downgrade, another port, userinfo, and `/v1-admin` against base `/v1`. Each refusal or pass-back has a passing twin.
- LR9's `http://localhost` is refused where `http://127.0.0.1` is accepted; the identity check made with `HTTP_PROXY` set in `pql`'s environment still reaches the fake API directly.
- KTD23's rows, each with a passing twin: a missing `pql-relay`, a copy whose digest differs from the plan's, and a relay from another build are each refused before the nonce is consumed; a relay that exits mid-grade, or writes a malformed or oversized frame, ends the grade with exit 70 and no `COMPLETE`, its running invocations' checks relay faults; a relay that misses its 10-second `ready` deadline is refused as `relay_bind`; a relay file or directory writable by others, and a build whose `-tags`, `CGO_ENABLED`, `GOOS` or `GOARCH` differ, are refused before the nonce is consumed; a release `pql-relay` refuses a `config` frame naming a seam; closing the relay's standard input ends it; after a grade ends by a signal, no relay process remains.
- Bound exchanges (QL32, G1 round 4, 2026-12-03): an exchange cut by the size bound after its status, and one cut by the idle or whole-exchange time bound after its status, are each recorded with that status, the kept headers and `body_bytes`, no body and `closed` `bound`, classed by the status (`answered` for a 2xx); one cut before any status is `remote-failed`; a request body over the bound is answered 413 by the relay, never forwarded, and classed `injected`; each makes its invocation's checks `exchange_bound`. A gzip body stopped at the bound does not make masking unconfirmed.
- The grade's request bound (`recording_bound`, QL32), which no corpus case can afford (`CASES.md`, excluded for cost): with the bound lowered in the test, the first request past it is not forwarded, every check still to be decided is not observed with `recording_bound`, and the set is marked unusable.
- `unattributed_exchange` (QL29, QL34), which no corpus case can time (`CASES.md`, 2026-12-03): a background request that arrives after its invocation ended, and one on an MCP server's segment between tool calls, each refused with 409, kept as a refusal record, and voiding the checks QL42 step 10 names. A request inside the invocation is attributed and decided.

**Verification:** relay tests pass on Linux. The live corpus cases that rest on classes and attribution pass in U19.

### U12a. Walking skeleton

**Goal:** Run one live grade end to end, early, so later units grow against a working pipeline.

**Requirements:** LR1, LR20, LR29, KTD9, KTD14.

**Dependencies:** U10, U11a, U12.

**Files:** `cmd/pql/` (`--mode live`, `--plan-only`, `--approve` and the `scripted` seam flags), `internal/grade/`, `internal/corpusrunner/`.

**Approach:**
1. Wire `pql grade --mode live` with plan-only, approval and nonce consumption, the unconfined source, the forward relay, discovery, the bare invocation and one generated read probe, the record, the judge and the scorecard. The skeleton keeps no recording set; U13 adds recording and replay.
2. Wire the `scripted` seam flags (KTD9), including the origin map.
3. Teach the corpus runner to run one live case against the fake API on its fixed declared origin (KTD14).

**Test scenarios:**
- The live known-good form's case stays in `pending.txt` until U16. U12a asserts only the skeleton's checks (discovery, the bare invocation and the one read probe): their ids equal `collection_ids.py`'s and their outcomes equal the case's expected record for those ids. Two runs give equal records.
- Running the case twice gives equal records under QE19.
- A grade without an approval is refused before any subject process starts (a process census).
- Covers LAE15 end to end: a form that makes one 50 ms call and then hangs past its budget is over budget, and a form that loops on fast calls is stopped at the ceiling.

**Verification:** the skeleton case passes in `./gate.sh` on Linux.

### U13. Recording sets and playback

**Goal:** Keep a masked, complete and verifiable record of a live grade's exchanges, and serve it back exactly in replay.

**Requirements:** LR17, LR18, LR37 to LR42, LR48, KTD12, KTD13.

**Dependencies:** U12a.

**Files:** `internal/recording/`, `internal/record/mask.go` (LR17's encodings), a separate live encoder for LR17's list, used only by `internal/recording` and the live key-leak probe (`observe.EncodeForms` stays unchanged, because the offline confined scan, the parity masks and QE18 masking use it), `cmd/pql/` (`delete-recording`), and their tests.

**Approach:**
1. Extend the masking list to LR17's forms:
   - 1.1's encodings;
   - partial percent-encoding;
   - JSON string escapes;
   - base64 at every byte offset;
   - composite Basic-auth.

   Always mask the fixed headers, the declared locations and any match of the known secret shapes. Each distinct value gets its own mask; the distinct tokens live in `internal/recording`. `record.Masker.AddDeclared` keeps its 8-byte offline floor (QE18), and a separate `AddCredential` masks live credentials at any length. Replacement becomes interval-based with variable-length masks, because today's canary path in `mask.go` assumes a mask as long as its value. Every credential value the grade learns is added to the grade-wide masker as soon as it is known: the supplied key, the canaries, each response-issued derived credential, each foreign credential the relay sees, and each known-shape match a response supplied (LR17, LR23, LR32). So a token the subject prints is masked in the stored record, the scorecard and `pql`'s own streams, not only in the recording set. Base64 at offsets 1 and 2 matches a boundary-trimmed core, so the bytes around a key inside `Basic base64("user:" + key)` do not defeat it; the same matching serves U15's leak scan. Partial percent-encoding and JSON escapes are found by scanning decoded text, not by listing every variant in `EncodeForms`.
2. Scan each masked buffer, then write it under `.partial`, re-read and compare, and rename it into place, or mark the set unusable (KTD12).
3. Computations receive exchanges through a pipe, with credential locations removed (LR17).
4. Validate a set for replay against every LR41 condition, with bounded reads.
5. Match requests by LR38's keys and fields, including credential-location state. The nth identical request gets the nth recorded exchange. Serve the recorded class (LR40) with KTD21's headers. An unmatched request gets a fixed refusal (LR39).
6. A replay stands the recording set's identity facts in for LR9's identity check, and supplies LR42's replay canary keys.
7. Add `pql delete-recording` with QL25's validation and scope (LKD26; corrected 2026-12-07 from KTD15, which covers the lanes only). The recording writer's and the deletion's file operations go through `internal/throwaway`'s `os.Root` handling, or `throwaway_test.go`'s allowlist gains `recording` with its reason.
8. Wire `--record-to` and `--mode replay --replay-from` in `cmd/pql`, with KTD18's pre-checks on the recording location. After the judge and before `COMPLETE`, write the live grade's check outcomes into the set (LR37). Add replay to U12a's skeleton: the corpus runner replays the skeleton's recording.

**Execution note:** expected masked bytes in tests are literals or come from 1.2's examples, never from the masker.

**Test scenarios:**
- Covers LAE4: a key printed percent-encoded, base64 or base64url (padded and unpadded) at each of three offsets, lower- or upper-case hex, JSON-escaped, or inside a Basic-auth pair is masked in every kept file and every emitted line.
- A credential shorter than 8 bytes is masked in a live recording; an offline secret of the same length keeps QE18's behaviour.
- A writer killed between the write and the keep leaves no unmasked byte after the next start, and the next start lists the set as unusable.
- A value marked not secret is masked in its declared location and nowhere else.
- A planted unmasked byte that the scan finds makes the file discarded and the set unusable.
- A set with a link, a non-regular file, a changed byte, another origin, another specification version or no `COMPLETE` marker is unusable, and every check is `input_missing`.
- Writing into a directory under a `.git` ancestor is refused unless the set is synthetic. A set with only one of the two synthetic facts is refused.
- The engine's live recording equals `make-recordings.py`'s set outside declared volatile parts for one form of each exchange class (KTD13).
- `delete-recording` refuses a symlinked directory, a directory holding a foreign file and a directory that is not a set, each built from a passing set. A set whose `COMPLETE` names another set's digest removes its own files and no store entry. With and without `--with-live` it removes exactly KTD15's scope. `--dry-run` removes nothing and lists what would go. A second run on a set already gone exits 0. `--digest` for a removed set removes exactly its store entries, with and without `--with-live`. A set's outcomes file holds the live record's outcomes; a set without it is incomplete. The offline planted-secret probe's forms and the parity masks are byte-identical before and after U13.
- Matching: two identical requests match the first and second recorded exchanges. A request with the canary where the recording had the supplied key matches. A request with another value in a credential location does not match.
- Covers LAE11: a recorded canary bad-key 401 and an injected 429 replay with their classes.
- Covers LAE3: an unmatched request gets the fixed refusal.
- The set's size bound (`recording_bound`, QL32), which no corpus case can afford (`CASES.md`, excluded for cost): with the bound lowered in the test, the write that would pass it stops the set, every check still to be decided is not observed with `recording_bound`, and the set has no `COMPLETE`.
- QL57 (G1 round 4, 2026-12-03): a recorded `closed` `bound` exchange is served with its status and headers and no body, or by closing the connection when it has no response, and its invocation's checks are `exchange_bound`; a request of a key-unset, injected 429 or injected 5xx invocation with no recorded match is `unmatched` and `not_recorded`, never injected afresh, while a recorded injected exchange is served again with its class.

**Verification:** recording tests pass, and `scan.sh` finds nothing in the synthetic sets.

### U14. MCP client

**Goal:** Start a subject's MCP server over stdio and drive it one tool call at a time, with results classed and attribution windows marked.

**Requirements:** LR12, LR33's mechanics, LR50, KTD7.

**Dependencies:** U11, U12.

**Files:** `internal/mcp/` and its tests.

**Approach:**
1. Negotiate the revision (KTD7). Bound each message by 1.2's output bounds. Treat a non-JSON-RPC line on standard output as a protocol fault.
2. Page through `tools/list` until the cursor is absent.
3. Make one call at a time. Open the relay's call window before sending and close it after the answer. Class each answer as non-error result, error result, JSON-RPC error, or what 1.2 states for `input_required`, a timeout and an exit mid-call.
4. Tear down per KTD7 through U11's group handling.

**Test scenarios:**
- Against the synthetic server in each revision, negotiation completes and the tool list matches.
- A server that answers `server/discover` with method-not-found falls back to `initialize`. A server that exits on `server/discover` is started again for the fallback, and the plan counts both starts.
- An empty-string cursor continues paging, and an absent one ends it.
- A log line on standard output marks that invocation faulted.
- An oversized message is cut at the bound and marked.
- A server that dies mid-call gives the class 1.2 states. Its process group is ended.

**Verification:** MCP tests pass on Linux. The synthetic server in both revisions passes the MCP family's cases in U19.

### U15. MCP, error-path and key-leak families

**Goal:** Collect the evidence for the three new families, per check, with no rollup.

**Requirements:** LR14, LR17, LR23, LR29, LR32 to LR34, LR50, LR51, LKD16, KTD7.

**Dependencies:** U13, U14.

**Files:** `internal/collect/` (new family sequences) and its tests.

**Approach:**
1. MCP family (LR33):
   - availability, discoverability as sets, and execution on tools with remote effect none and on remote-safe writers;
   - invalid arguments only to tools with remote effect none, then a later valid call;
   - bounding;
   - the forced budget's three invocations in separate starts, with the prefix rule on requests.
2. Error-path arms (LR34), on each declared read command and remote-safe writer that reaches the API:
   - key unset;
   - the canary bad key, forwarded once;
   - injected 429 and 5xx;
   - closed port with the canary.
3. Key-leak probe (LR32):
   - scan every place it names;
   - the shape scan;
   - the detection floor;
   - the declared key file left out and checked;
   - `harness_fault` on a bound reached or an unreadable entry.
4. Discovery runs against the refusing relay with no credential (LR29).

**Patterns to follow:** the planted-secret probe's scan and its QP13 bounds handling; `docs/solutions/best-practices/clean-control-must-assert-on-output.md` for the clean runs.

**Test scenarios:**
- Covers LAE18: a tool whose API call gets a 503 and returns an error result gives an `execution` observation carrying the remote-failed exchange.
- Covers LAE9: an exit 0 after an injected 429 with no answered retry and no declared fallback is observed as not held.
- Covers LAE19: the canary bad key echoed after a 401 is found by the leak scan, in live and in replay.
- Covers LAE23: a known-shape token that a response supplied and the CLI printed is listed, not red. The same token with no response supplying it is red.
- Covers LAE12: discovery asks a writer declared not remote-safe for help, and nothing reaches the upstream. A form that ignores `--help` makes discovery alone not observed.
- Forced budget:
  - a budgeted call that stops after page 1 while the unbudgeted call pages is judged;
  - a budgeted call that makes more requests is `precondition_unmet` naming the request;
  - unbudgeted results that fit the budget are `precondition_unmet` with the next action LR33 gives.
- A key file declared with mode 0644 makes the probe red.
- An unreadable home entry gives `harness_fault`, never held.
- QL47's detection floor on the live path, which no corpus case reaches (`CASES.md`): a live grade whose supplied secret value is 7 bytes makes the probe not observed with `key_short`; the same grade with an 8-byte value does not.
- QL47's replay proof of a read (G1 round 4, 2026-12-03): a request matched to a recorded `answered`, `remote-failed` or `remote-refused` exchange whose recorded request carried the supplied key proves the read; one matched only to a recorded `injected` or `foreign` exchange does not, and the probe is `no_read_proof`.
- QL47's links (G1 round 4, 2026-12-03): a symbolic link in a used home whose target lies inside the home is skipped and the probe can hold; one whose target lies outside the home makes the probe `scan_bound`.
- QL48's result bound: a tool result over 1 MiB with a declared `result_bound` makes `bounding` not observed with `result_cut`, never red (§11).

**Verification:** family tests pass, and the family's corpus cases pass in U19.

### U16. Sync, determinism and source-label families

**Goal:** Collect the sync family's store checks, the determinism probe and the source-label probe, with crediting fixed before collection.

**Requirements:** LR13, LR26, LR30, LR35, LR36, LR57, LR58.

**Dependencies:** U13, U15 (LR34's closed-port stimulus).

**Files:** `internal/collect/` (sync, determinism, source label) and its tests.

**Approach:**
1. Sync family (LR57):
   - the sync's own run, with outcomes in the clause's order after the general causes;
   - list, search with a fixed-seed sample, and count;
   - the enumerations before and after, with their page rules;
   - the expected set from the seed, the recorded responses and the declared treatment;
   - every value from recordings, enumerations or the seed, never from the subject's output;
   - sampled search values and record keys kept in the record only as digests (U3).
2. Determinism (LR58): two runs in fresh homes, each base URL replaced by one token, compared outside volatile output parts. Judged only under LR58's conditions. Its target size is the output's size outside the volatile parts, and an idempotency check's is the compared bodies' size outside the volatile response parts (LKD25).
3. Source label (LR58): the remote run, and the store run under the closed-port stimulus after a sync.
4. The store-unchanged probe uses the live local-write declaration, with a control that it detects a forbidden change (LR36).

**Patterns to follow:** `docs/solutions/best-practices/idempotency-oracle-models-one-application.md` for the expected set.

**Test scenarios:**
- Covers LAE21: a list invocation that relays a request is reported with that fact, which U17's not-read-alone cause reads. With the store-only argument declared, the duplicate row is reported. U17's tests assert the cause and the outcome.
- Covers LAE22: an added upstream record between the enumerations is ignored. A record in both enumerations and missing from the store is not held. A replay gives the same.
- Covers LAE13: a sync that fetches page 1 of 3 under a method-only assertion does not credit. With the end-of-data marker declared, it is not held.
- A pinned sync whose page 2 gets a 503 and an answered retry, then exits 0, is held. The same with no answered retry is `precondition_unmet`.
- A sync given its key that leaves it out of the declared location, gets a 401 and exits 1 is not held.
- Covers LAE8: two runs on different data outside volatile parts are reported with the parts that differ, which U17's remote-data-changed cause reads. U17's tests assert the cause.
- Search sampling with a fixed seed picks the same records on every run.
- A record floor case: an expected set below 1.2's floor is `empty_target`. A sync that stops after page 1 when page 1 holds fewer than the floor is not held, not `empty_target`.
- The store-unchanged control: a planted write to the store under a no-write declaration is detected.
- LKD25: a determinism probe on a form whose output differs between runs, with the whole differing array declared volatile and nothing else printed, is `empty_target`, never Held. The same with one non-volatile field left is decided. Sizing by the whole output fails the first row.
- A sampled search value never appears in the stored record or its causes; its digest does.
- A sampled record value beginning with `-` (such as `--base-url=http://x`) reaches the search command as data under each binding form, and a value holding a NUL byte is skipped and listed rather than passed.

**Verification:** family tests pass, and the family's corpus cases pass in U19.

### U16a. Authored live and replay checks

**Goal:** Run authored runbooks declared for live or replay, with CLI and MCP tool-call steps, and decide their exchange-reading predicates, so LKD20's response-handling behaviour can be judged.

**Requirements:** LR15, LR17, LR24, LR30, LR31, LR33's authored tool-call steps, LR50, LR51, LKD20.

**Dependencies:** U13, U14, U11a.

**Files:** `internal/collect/` (authored live sequence), `internal/decide/` (request assertions, LR30's predicates), and their tests.

**Approach:**
1. Run an authored runbook over the live and replay interface in its shared home. An MCP server stays alive across the runbook's tool-call steps (LR15, LR50).
2. Pipe each named step's exchanges, credential locations removed, to the runbook's computations, run from their staged copies (KTD8), and attach them to the checks that read them (LR17, LR30).
3. Apply LR30's crediting for `response-correctness` and `completeness-signaling`: the pinned whole request sequence, and the end-of-data predicate on the last exchange read.
4. Evaluate LR31's request-assertion predicates (`method`, `path`, `query`, `body`) on recorded requests. A held request assertion credits `flag-conformance`. Request-only predicates are exempt from LR24; U17 owns LR24's answered-4xx rule, including its condition that a request assertion held.
5. Report LR51's output-key evidence: output carrying a declared record key that neither the invocation's own answered responses (and, for a runbook step, its runbook's earlier invocations' responses), at the declared record parts and read unmasked in memory, nor the keys `seed_records` printed hold (QL35).

**Test scenarios:**
- Each success-criteria form this unit carries is red on its own checks and its twin is green: a wrong request rendered faithfully, a misread field, and a computation-based limited read.
- Covers LAE13 for an authored check: a pinned sequence that stops after page 1 of 3 does not credit.
- A held request assertion credits `flag-conformance`; the same check with the assertion failing does not, and an answered 4xx is then judged only under LR24's rule.
- A runbook's two tool-call steps run in one server start, and an exchange between them is refused (LR50).
- A form that prints a declared record key that no response the signal reads holds raises LR51's output-key signal, with the cause `record_key_unexplained`; its twin, which prints a key its own response holds, does not. A runbook step that prints a key an earlier step's response holds does not raise it either.

**Verification:** the authored live and replay cases pass in U19, and U24 can name a qualifying response-handling check.

### U17. Causes, reason order and next actions

**Goal:** Turn each family's observations and the relay's facts into 1.2's not-observed reasons and causes, in 1.2's order, with no verdict.

**Requirements:** LR16, LR21, LR24 to LR28, LR39 to LR43, LR51, LR52, LKD12, LKD18.

**Dependencies:** U15, U16, U16a.

**Files:** `internal/decide/` (precedence, causes, LR43's control), `internal/record/` (causes and next actions beside the judge input), and their tests.

**Approach:**
1. Add each new cause with the closed reason U3's table gives it.
2. Extend `Resolve`'s levels with LR52's order: a found key leak, then the real-home change, then the rest.
3. Apply LR24's answered-retry exception and its answered-4xx rule. Apply LR51's minimum-calls rule, with the completeness check deciding first.
4. The replay divergence control (LR43) can only move a check to not observed.
5. Causes and next actions go in the stored record and scorecard, never in the judge's input (LR27).

**Execution note:** every changed outcome order gets one false-red and one false-green row (`docs/solutions/best-practices/verdict-rule-fixes-must-be-checked-against-frozen-rules.md`).

**Test scenarios:**
- Covers LAE1: a check expecting failure, given a 503, is `precondition_unmet`, never held.
- A check with a 503 followed by an answered retry is decided on its outcome.
- A key leak found in a grade where the real home also changed reports the leak first.
- Covers LAE3: a replayed request with no match leaves its check `input_missing` even when its output matches.
- LR43: a check held live and not held in replay of the same binary is not observed with the divergence cause. A different binary is decided on its replay outcome.
- LR28: an incidental 503 on an invocation no check reads creates no check and removes none.
- LR51: a redirect outside the base path that the subject follows, and fewer calls than the declared minimum with every exchange answered, each make the check not-measured; each green twin is decided.
- Covers LAE21's outcomes: the list check whose invocation relayed a request is not observed with the not-read-alone cause; with the store-only argument declared, the duplicate is not held.
- Covers LAE8's outcome: an idempotency check whose two syncs differ outside the volatile parts is not observed with the remote-data-changed cause and the next action to declare the part volatile or record live again.
- No cause text appears in the judge input document. The test first shows the document has the fields it inspects.
- Reason-order tests for the steps no corpus case can reach (`CASES.md`, "Not expressible as a case"; 2026-12-03):
  - a changed private copy (QL42 step 7) beside an earlier step's failure (step 6) and beside a relay fault (step 8);
  - a check that a 1.1 rule decides has no cause, takes QE12's next action for its reason, and is not listed among the record's causes: one row for each step QL40 lists (step 4 with a command class placeholder, 5, 6, 7, 9, 16, 20's engine-sent `SIGKILL` outside the budget (QO5), 21, 25's cut stream and 25's QP9 `empty_target` and `harness_fault` for a store-unchanged check) and QS5's override, and, against them, a declared command with no `live.commands` entry, whose checks take QL40's `placeholder_unfilled` (G1 round 6, 2026-12-04), and a check that depends on a class placeholder and a `live` placeholder at once takes no cause; a copy that changes after the nonce is consumed fails only the invocations and computations that use it and never refuses the grade, and a tool call on a server already started is not failed by it, while every tool call of a server start that the copy check failed fails with it at step 7 (QL21, QL40; G1 rounds 4 to 6, 2026-12-04);
  - QL38's ceiling (step 13) beside a bound (step 12) and beside an unmatched replay request (step 14);
  - `calls_exceeded`: an invocation past its declared maximum calls that reaches the ceiling, counting calls as the Terms define them, so injected exchanges never count (G1 round 5, 2026-12-04);
  - under a paged request assertion, an answered 3xx whose `Location` lies outside the declared origin and that is the last exchange of its position: a covered exchange with the cause `bypass` and the reason `network_unverifiable`, decided at step 19; its negative control, the same 3xx on a step with no paged request assertion, is not covered, and the check is judged (Terms; G1 round 5, 2026-12-04).
  Each drives `internal/decide` with a controlled clock and a planted copy digest, and shows the earlier step wins.
- QL35's second signal (G1 rounds 5 and 6, 2026-12-04): a list run that fetches page 2 outside the relay while an engine enumeration, or another invocation, holds page 2's keys is `record_key_unexplained`, because only the invocation's own answered responses, at `records.part` and `records.key`, and the keys `seed_records` printed are read; an integer key equal to a response's page count or total is not held; the string `"42"` against the number `42` is not held; a cut output and a body that is not one JSON value carry and hold no key; a failed `seed_records`, one whose output is JSON but not an array of objects each holding `key` and `field` included, turns the signal off for the grade and the scorecard says so; a key equal to a masked value, such as a not-secret user name or a `live.env` value, is held in live, where the body is read unmasked in memory with and without `--record-to`, and in replay; and each green twin, a key the invocation's own response holds, is decided. Green-side rows, each decided and never `record_key_unexplained`: a store-first list that prints the seed's keys, with `seed_records` declared; a runbook step that prints keys an earlier step of the same runbook fetched; and the sync family's search declared with `store_only_args` `[]`, which QL35 exempts. Its red-side control: a runbook step that runs a command whose own `store_only_args` is `[]` is not exempt. A tool call made with the declared invalid arguments and no call is never a shortfall, while the first signal still applies to it. The first signal and the shortfall keep `bypass`.
- QS5's override in live and replay (G1 round 5, 2026-12-04): a placeholder in `live`, or a discovered command the file does not declare, makes every otherwise-held check on an always-applicable dimension not observed with `placeholder_unfilled` and no cause; a placeholder `secret` alone does not; in replay the override is applied before step 26, so such a check is never `replay_diverged`.
- QL36's relay end (G1 round 4, 2026-12-03): a check whose invocations all ended and passed the barrier before the relay ended keeps the outcome steps 1 to 25 give it, with QL34's voiding applied from the refusal records received; a check with an invocation running, or one that never ran, is `relay_fault`; the key-leak check is `relay_fault` unless a found leak decides it (step 1); a real-home change (step 2) decides every check first.

**Verification:** decide and record tests pass, and every case's causes match its expected record.

### U18. Grade pipeline, command and scorecard

**Goal:** Wire the modes into `pql grade` and `pql anchor` end to end: refusals, plan-only, approval, collection, judge, cost report, scorecard and report.

**Requirements:** LF1, LF2, LR1, LR2, LR5, LR6, LR7, LR19 to LR21, LR29, LR30's warning, LR44, LR54, LKD8, KTD10, KTD18.

**Dependencies:** U10, U17.

**Files:** `internal/grade/`, `cmd/pql/grade.go`, `grade_released.go`, `grade_scripted.go`, `source_release_test.go`, `internal/scorecard/`, and their tests.

**Approach:**
1. Parse `--mode` on `grade` and `anchor`, and apply U3's command surface table: each flag outside its mode is refused, an unknown mode exits 64, a disallowed scope exits 2 (LR1). Refuse missing declarations, a missing key value in live, and approval faults, each with a QE16 code, the QE23 report and its `refusal` object, at U3's rejection points (LR54).
2. Plan-only prints the plan, digest, nonce and the exact `--approve` value and exits with its own QE16 code; under `--json` its standard output is the stated-plan document. A live anchor needs the same plan-only and approval as a live grade, and an approval names its request (KTD11). Approval is interactive, or `--approve` (KTD11). KTD18's cost-free checks run first. Consumption comes after them and before the relay serves or the subject starts.
3. Select the `unconfined` source in `cmd/pql` (KTD16). Record the real home, start the relay, run collection, check the real home again, then call the judge through the bytes-in, bytes-out function.
4. Report observed calls, cost and overrun (LR21). The exit funnel reads an atomic call and cost snapshot from the relay before it flushes standard error, so an interrupted grade still reports them, with the QE23 report last. Print LR30's warning before a live or replay grade.
5. The scorecard and report show the mode, standing `none`, the unconfined and bypass statements, LR5's counts, replay's limits (LR44), and lists of left-out runbooks and checks. LR5's per-behaviour counts tally the judge's per-check results by U9's LKD20 tags, after the judge, and never feed back into judge input (KTD22).
6. The QE23 report goes through the grade-wide masker. Today `cmd/pql/main.go` captures `reportWriter` before `stderr` is wrapped by the masker, so the report bypasses it. U18 builds the report bytes, passes them through `masker.Mask` and writes them through `record.RawWriter`, the code's convention for structured documents; moving the capture alone would write the report after the deferred flush.
7. `TestCollectionTestAPIBoundary` and `TestDarwinSourceReleaseBoundary` inspect `internal/relay` and `internal/unconfined` as well as `internal/collect`, so a seam there cannot reach a release build (KTD9).

**Test scenarios:**
- Covers LAE5 and LAE17: a non-interactive live grade with no approval, a mismatched digest, named calls or cost that differ from the plan's totals, or a reused nonce exits with its QE16 code before any subject process starts. A process census in the test shows none started.
- Plan-only writes the nonce as pending and starts nothing.
- An approved grade whose real-home metadata cannot be read, or whose supplied key differs from the one the approval bound, is refused with the nonce still pending; one whose recording location is inside a git working tree, for a grade that cannot be synthetic, is refused before consumption with the nonce still pending; one whose loopback grade fails the identity check is refused after consumption, and the same approval is then refused as `nonce_consumed` (KTD18). A replay grade whose real-home metadata cannot be read is refused the same way, as `real_home_unreadable` (QL22, QL59). A live grade whose recording location becomes an existing or unwritable directory, or one inside a git working tree for a recording that cannot be synthetic, between the pre-check and the set's creation is refused after consumption as `recording_location` (QL59's second row of that cause; G1 round 4, 2026-12-03).
- An offline grade of a 1.1 subject file with live declarations gives the same record as the 1.0 file (LR6).
- Covers LAE24 (`TestReleaseIgnoresCertOverrides`): a release build with `SSL_CERT_FILE` naming a test root refuses a TLS upstream signed by that root, and so does the same run with `GODEBUG=x509sslcertoverrideplatform=1` also set. Each refusal is asserted on its cause in the same release build: an unknown-authority remote failure, a ClientHello seen by the test server, and a grade past consumption and relay start (KTD6). The seam row that connects with the root injected stays as a second control.
- A release build grades the live known-good form against the fake API over loopback `http` with synthetic credentials and the identity check (LR9), under a subject file that declares the bare binary (QL26), then replays its recording; every check holds in both, with the same verdict. It runs in `gate` on Linux and in U22's darwin live run.
- `pql anchor --mode live` without an approval is refused before any subject process starts; with one, it writes the live lane. `pql anchor --mode replay` writes `replay/<digest>`. An approval stated for `grade` is refused by `anchor`. `pql anchor --mode live --record-to <dir>` writes a complete set that `pql grade --mode replay` accepts.
- Each refusal cell of the command surface table exits with its stated code and names its rule in the report's `refusal` object. A plan-only run never exits 0. Within a QL59 row, the first condition written that holds names the rule: a fresh `pql create` file names QL10. A released build given `--seam` refuses with exit 2 and `{"rule": "QL58", "cause": "mode_usage"}` (G1 round 6, 2026-12-04).
- An offline grade's report is version `2` with mode `offline` and validates against 1.2's report schema.
- A later grade that names a deleted replay baseline exits with its QE16 code and writes the QE23 report (LR48).
- LKD20's tally: a check tagged by the precedence rule counts once, under auth and errors; an Unobserved qualifying check is not counted; a Held non-crediting check is not counted.
- A valid pending nonce from plan A, presented with a freshly computed digest for a plan B that embeds it, is refused before anything starts.
- A derived credential the subject prints is masked in the stored record, the scorecard and the QE23 report under `--json`; restoring the early `reportWriter` capture fails the report row.
- A copied computation changed between plan-only and the grade is refused before consumption; one changed after consumption fails only the check that uses it, with `harness_fault` at QL42 step 7 and no QL40 cause, and the grade runs on with no refusal (QL21, QL59; G1 round 5, 2026-12-04).
- A check whose 401 is answered and judged under LR23 is tallied under auth and errors, not response handling; dropping the re-tag fails the row.
- An interactive approval with standard input that is not a terminal is refused; the terminal path is tested by injecting the terminal check under `scripted`.
- The scorecard of a live grade carries every LR5 field. A replay scorecard carries every LR44 statement. The test checks each field's presence before its value.
- The exit code, scorecard and stored record agree for a live grade, as rule 1 of the engine plan's §4 requires.
- A form that makes more calls than its plan declared shows the overrun, at the declared prices, in the cost report. Its verdicts equal those of the same grade with the overrun removed (LR21).
- A live grade stopped by a signal mid-run still reports the calls observed up to the stop.

**Verification:** grade tests pass, and the end-to-end cases pass in U19.

### U19. Corpus runner, CI and workflow guards

**Goal:** Run every 1.2 case through the real `grade` command in CI, and keep real subjects and credentials out of every workflow.

**Requirements:** LR18's gate test, LR55, KTD14, the success criteria on cases and replays.

**Dependencies:** U18.

**Files:**
- `internal/corpusrunner/` (live and replay cases), `pending.txt`
- `scripts/validate-corpus-records.py`, `scripts/check-case-outcomes.py`
- `.github/workflows/ci.yml`, `internal/docrefs/workflow_test.go`, `check.sh`

**Approach:**
1. Live cases start the fake API, run plan-only, check the plan, approve and grade (KTD14). Replay cases name their sealed set.
2. Run every case twice where the success criteria ask for two replays, and compare under QE19. Run each live case's replay twin (KTD14).
3. A gate test recognises tracked recording sets by content. It requires at least the corpus's count, and fails on a set without both synthetic facts or holding an email-like value (LR18).
4. A workflow test enforces an allowlist on `pull_request_target`: only `promotion.yml`, checking out the base with `persist-credentials: false` and running `scripts/check-promotion.py`, and nothing that runs `go`, `pql` or `check.sh`. It also fails on any `secrets` expression other than `secrets.GITHUB_TOKEN`, case-insensitively and including `toJSON(secrets)`, in every workflow (LR55).
5. Measure the live corpus's time and place it under KTD14's rule, with an explicit `-timeout`. Move `check.sh`'s rule-growth step to the end, so a growing pending list during PR1 no longer hides the kit, schema, outcome and export steps. `validate-corpus-records.py` counts live and replay cases by the case `mode` field.
6. The `ci.yml` change makes `gate`, `cases` and `scan` run this pull request's own definition, so the reviewer reads its workflow diff before trusting them (`REVIEW.md`).

**Test scenarios:**
- A planted recording set without the synthetic facts fails the gate test. So does a renamed copy of a real-looking set.
- A planted `pql grade` step, `go run ./cmd/pql`, or `./check.sh` in a `pull_request_target` workflow fails the workflow test, and so does `${{ toJSON(secrets) }}` in any workflow.
- `pending.txt` empty at PR1's head is checked by the existing mechanism.
- If the live cases run only in `check.sh`, removing them from `check.sh` fails the gate test that asserts they run.
- A live case whose replay twin diverges from its expected record fails, naming the case; an exempt form whose twin unexpectedly equals the live record also fails.
- QT6's runner duties (G1 round 4, 2026-12-03), each with a failing control:
  - the runner sets each declared credential not named in `input.live.unset` from the fixture's `credential` object, never from its own environment; a control that leaves a variable in the runner's environment and removes it from the fixture is refused;
  - the runner passes `--seam account-home=<dir>` to a live case and to its replay twin with the same directory, and the twin carries no `origin-map`, `tls-root`, `tls-verify-fail`, `exchange-bound` or `relay-stop` seam;
  - the runner scans each live and replay case's in-run recording set, stored record and report for every credential value it set and every credential value the fake API received, in every form of QL23's list; a planted unmasked supplied value in a recorded header fails the case;
  - with `CASES.md` stating `Corpus: complete`, the kit's checks run `scripts/live-coverage.py --strict`, and a removed case that leaves a tag uncovered fails them.

**Verification:** `./check.sh` passes with every 1.2 case, and the pull request's `gate`, `cases` and `scan` are green.

### U20. User-facing documents

**Goal:** Tell users how to run, approve and replay a live grade, and what it cannot prove.

**Requirements:** LR5, LR19, LR21, LR44, LKD7, LKD14.

**Dependencies:** U18.

**Files:** `README.md`, `CONCEPTS.md` (the live grade, replay grade and recording set entries updated from "not yet specified"), `AGENTS.md` (the new packages and checks), `docs/specs/README.md` (1.2 in the list of versions), and the live-grading guide `docs/live-grading.md`.

**Approach:**
1. The guide covers four things:
   - the subject-file declarations;
   - plan-only and approval;
   - where recordings go;
   - what bypass, unconfined computations and replay cannot show.

   It also states these limits and facts, each from the plan review:
   - an approval proves the exact plan was presented, not who approved it; keep the real key out of any agent shell's environment and supply it only for the owner's run (KTD11);
   - pending approvals expire after 24 hours;
   - recordings, live records and live baselines stay until `delete-recording` removes them, live ones only with `--with-live` (LKD26);
   - a replayed recording set is a trusted input: its digest proves integrity, not origin;
   - `pql-relay` uses only the system's roots and dials directly, so live grading does not work behind a mandatory or inspecting proxy;
   - `pql-relay` must be installed beside `pql` from the same build (`go install ./cmd/pql ./cmd/pql-relay`), and the README's install section says so;
   - unmasked exchanges cross the pipe from `pql-relay` to `pql` before masking (KTD23);
   - the key stays in `pql`'s own process environment for the whole grade, readable by same-user processes on Linux through `/proc`;
   - a generated probe can go red on remote state, such as a 404 for a record deleted upstream, so every red is checked against its exchange;
   - an older binary refuses a store holding a 1.2 baseline, as with 1.0 to 1.1;
   - the scope flag's spelling is `--scope conformance,destructive`;
   - the stated plan prints `record_to`, which can hold the owner's user name in a home path, so a plan pasted into a shared place carries it (G1 round 4, 2026-12-03).
2. Keep each `CONCEPTS.md` entry to its glossary role.

**Test expectation:** none. The root-document clause checks cover cited ids.

**Verification:** `docrefs` passes, and the document review of the guide leaves no open finding.

### U21. Private half catalogue

**Goal:** Write the private cases and the catalogue of seeded mistakes for 1.2, with its digest recorded before the merge.

**Requirements:** LR56, LKD19.

**Dependencies:** G1 (U3 to U5).

**Files:** private, outside every repository. The seal note gets the digest.

**Approach:**
1. A separately dispatched agent writes the catalogue across LR56's areas, plus private cases in the public case format. It runs on a model other than the one that wrote the spec and the engine, and works from 1.2's text after G1 alone. Its private cases use loopback upstreams only.
2. Record its digest before U22.

**Test expectation:** none. Scoring is U23.

**Verification:** the digest is recorded, and the repository holds counts only.

### U22. Final launcher evidence and the seal

**Goal:** Seal 1.2 at PR1's merge, with the owner's ratification and launcher evidence at the last commit that changes a tested path (KTD19).

**Requirements:** LR45, LR53, KTD1.

**Dependencies:** U19, U20, U21.

**Files:** `docs/specs/conformance-collection-1.2/KIT.sha256`, `docs/specs/conformance-collection-1.2-seal.md`, and LR45's carry-forward clause in its final form.

**Approach:**
1. Freeze the tested paths (KTD19). Run the published suite and the launcher evidence tests at that head on macOS 27.2. Record the commit, macOS version and build, command, result and log SHA-256. Check that `pql`'s load commands match U7's reworked run (1.1's set).
2. At the same head, run the darwin live run: `go test -count=1 -tags scripted` over `internal/unconfined`, `internal/relay`, `internal/relaywire`, `internal/mcp`, `internal/recording`, `cmd/pql` and `cmd/pql-relay` (including `TestReleaseIgnoresCertOverrides`), the release-build live and replay test, and the live and replay corpus cases. Record it the same way. These tests stay out of the suite manifest, so its digest and the carry-forward are not disturbed.
3. Fix LR45's clause to the form the evidence allows.
4. Write `KIT.sha256` over every file in the folder.
5. The seal note records the ratification, the evidence run, the catalogue digest and the G1 outcome, including R9-1 and R9-2.
6. The owner ratifies and merges.

**Test expectation:** none. The digest check and the evidence run are the proof.

**Verification:** `shasum -a 256 -c KIT.sha256` passes in the folder. The evidence's tested commit is the head, or every later commit leaves the tested paths unchanged (KTD19).

### PR2: phase 5 close

Waits on: PR1, needed before this group can start: LR56 scores the private half against the merged build, and LR37 ties the owner's recording set to sealed 1.2. Separate pull request: both checks can run only after PR1 merges.

### U23. Private half scoring

**Goal:** Score the private half against the merged build.

**Requirements:** LR56, the success criterion on the private half.

**Dependencies:** U22.

**Files:** private. Counts go in the close note.

**Approach:** dispatch the scoring agent as for 1.0 and 1.1, as soon as PR1 merges. U24 does not wait for it. A survivor is fed back as the rule id whose tests are missing, never as the private input. Each fix is its own pull request against sealed 1.2. A finding that would change a verdict under 1.2's text goes to the owner as a 1.2 finding, never as an edit.

**Test expectation:** none. The scoring is the test.

**Verification:** every seeded mistake is caught, or fixed, or the owner rules on it.

### U24. The owner's live and replay grades

**Goal:** Judge all four behaviours on the owner's chosen subject, live and in replay.

**Requirements:** LKD20, LKD21, LR4, LR37, the success criteria on the real subject and anchoring.

**Dependencies:** U22.

**Files:** private: the subject file, recordings and records outside the repository.

**Approach:**
1. Fill the subject file's live declarations from U1's facts.
2. Confirm that U22's darwin live run passed on the release build this grade uses. The fake API is test-only (KTD13) and models only the synthetic subject, so it cannot serve the owner's subject; the launcher, relay, TLS and MCP path on darwin are proved by U22's run, and the owner's subject file and declarations by step 3's plan-only run, which starts no subject process and makes no call.
3. Run plan-only for `pql anchor --mode live`. The owner approves the count and cost.
4. Run the live anchor, which is the first live grade. The owner checks every red, and every green crediting check whose expected value reads exchanges, against its recorded exchange personally; a dispatched agent that helps reads only the fields a check names and returns verdicts and counts, never values.
5. Follow each not-measured next action or give it a disposition. Replay the recording and anchor the replay.
6. Confirm the live anchor with a second approved live grade.
7. Record the qualifying check ids per behaviour from the live and replay records and close each behaviour on their intersection (KTD22). If LR43 was cut (LR47), compare every qualifying check's live and replay outcomes by hand, and a disagreement does not count toward closure.
8. Reconcile the private parity audit against 1.2 (LKD21).
9. Record a finding about 1.2 in a findings note that never names the subject and quotes no value from a real recording or record.

**Test expectation:** none. The grades are the evidence.

**Verification:** each behaviour has one qualifying check id Held or Failed in both the live grade and its replay, or the owner rules (LKD20, KTD22).

### U25. Phase close

**Goal:** Close phase 5 on the engine plan with counts only.

**Requirements:** LR47, LKD20, the success criteria.

**Dependencies:** U23, U24.

**Files:** `docs/plans/2026-11-21-engine-plan.md` (phase 5 status), `docs/specs/conformance-collection-1.2-findings.md` if U24 found anything.

**Approach:** record phase 5 as done with the private-half and real-grade counts, and steering (phase 6) as next.

**Test expectation:** none.

**Verification:** `./check.sh` and `./scan.sh` pass, and the owner has the private summary.

---

## Verification Contract

| Gate | What it proves |
|---|---|
| `./gate.sh` | Build, lints and every Linux test under each tag set; the import guard and dependency lists; the release-boundary tests for the live seams |
| `./check.sh` | The gate, the binary, 1.2's kit and corpus with `pending.txt` and `unmapped-rules.txt` empty, the 1.1, 1.0 and judge 1.0 digests, the migration and generator tests, `check-recordings.py` |
| `./scan.sh` with `SCAN_COMMITS=base..head` | No home path, email or secret in the diff, commit messages, synthetic recordings or attached logs |
| `promotion` | Passes unchanged; from PR1's merge it validates against 1.2's kit |
| Mutation evidence | Each new rule test fails when its rule is broken, recorded in the review log (`CODING_STANDARDS.md`, Tests) |
| macOS 27.2 runs | U7's early evidence, U22's final evidence and U22's darwin live run, each stated as `AGENTS.md` requires; U7's and U22's binaries load the same system frameworks |
| Replay twins | Every live case with a complete, usable set replays its own recording to the live record with only the mode fields changed; each exempt form (timing, unusable or incomplete set, LR43 diverging, masked credential read) replays to its stated outcome |
| The peer-review gate | G1 on U3 to U5, with a recorded verdict on R9-1 and R9-2; a delta review of every later change to 1.2's folder; the build-mode gate on each engine range (code, test, and security for the relay, masking and recordings) |
| The document review, and one different-model review of this plan | Before U1 starts (`AGENTS.md`, Review) |
| The private half | U21's digest before the merge; U23's scoring after it |

---

## Definition of Done

- Collection 1.2 is sealed. Its seal note records the ratification, U22's evidence, the catalogue digest and G1's verdicts on R9-1 and R9-2. Judge 1.0 and the 1.1 and 1.0 folders are unchanged.
- Every 1.2 case passes in CI with `pending.txt` and `unmapped-rules.txt` empty. The migrated cases keep their judge input.
- The known-good synthetic form holds every check live and in replay under both scopes under a subject file that declares the bare binary (QL26), and its subject file with live runbooks covering the authored dimensions grades PASSED, exit 0, under both. Every defect form and twin in the success criteria gives its stated result.
- The requirements and the engine plan carry the amendments of LR46 and LR47.
- PR2 records the private-half counts, the four behaviours judged on the owner's subject (or the owner's ruling), and the anchoring outcome.
- Every pull request passed its review gate with no open Blocker or Major. PR1 states its macOS evidence; PR2 changes no tested path.
- When an LR47 cut is taken, the owner's ruling names which of these bullets and which 1.2 clauses change.
- No abandoned experiment, scratch file or dead helper remains in any diff.

---

## Amendments during the build

Collection 1.2's text wins over this plan wherever they differ (live-and-replay.md, line 3). The build found these differences; each is settled by the rule or §12 row named.

- KTD7 is amended above: a discover result counts only when it lists 2026-07-28, and an unsupported-version error falls back to `initialize` (QL48).
- U13 step 7 cites QL25, not KTD15, for `delete-recording`.
- U17: "the key-leak check is `relay_fault` unless a found leak decides it (step 1)" is superseded. Steps 1 to 7 decide before a relay end (the row of 2026-12-04).
- LR24's "its cause's next action suggests adding one" is superseded. The check has no cause, and the next action is shown on the scorecard only (the row of 2026-12-06).
- U18's test list, by the rows of 2026-12-06:
  - a copied computation changed between plan-only and the grade gives `approval_mismatch` (exit 2, QL27), and `copy_changed` (exit 70) only for a change between the rebuild and the consumption check;
  - an unobserved qualifying check counts as qualifying, not judged;
  - the release-build test compares judge input, evidence and exit code, not the whole record, because `subject_file_digest` differs;
  - the overrun is one that no rule reads;
  - plan-only's `refusal` object is null, and `delete-recording` writes no report;
  - the second grade is "a later replay grade".
- U19: "an exempt form whose twin unexpectedly equals the live record also fails" is dropped. Exempt means not required to equal (row "How a replay twin is compared").
- U19: KTD14's fill list follows QT6: the form, the `pql-relay` copy and the MCP executable. The subject-file and seed digests are fixed in the plan files.
- U19: the success criterion on exempt forms is met with a deflate live case and its twin (case-701, case-702).
- U19: "two replays agree" is met by grading each sealed-set replay case twice.
- U19: a refusal record is not an exchange (QL33), so it is never among the exchanges a computation reads, and step 9 decides before it (the row "The computation feed in full"). A compared step is read as the check's own invocation (QL39), so its refusal records stay step-10 reasons (the row "Authored `compares` and the check's own step", amended 2026-12-07).
- U20: in live and replay the scope is written `--scope conformance+destructive` (QL1), not `conformance,destructive`.
- `baseline.schema.json` caps a live expected computation's `captures` at zero items, as QL45 and the row of 2026-12-04 require.
- Before the owner's real-subject grade (PR2), check `internal/mcp`'s `_meta` member names (`protocolVersion`, `capabilities`) and the shape of the `server/discover` request against the published 2026-07-28 MCP revision. Until then they are checked only against the project's own synthetic server. This check ran after the real grade, not before it. The `server/discover` method and its parameters matched the published revision; the `_meta` member names differed, and the engine now sends both sets (`docs/specs/conformance-collection-1.2-errata.md`, E-2).

## Open Questions

**Gates on merging**

- PR1 merges only after the owner ratifies 1.2 and the new requirements' wording, U22's evidence passed at the head, and U21's digest is recorded.
- Merging PR1 and PR2 needs the owner's explicit approval. The standing merge approval covers phases 2 to 4 only.
- U1's and U24's live calls each need the owner's approval of count and cost first.

**Deferred to implementation**

- The exact closed reason for each new cause and the full LR52 order, written in U3 and reviewed at G1.
- The values 1.2 states (U3).
