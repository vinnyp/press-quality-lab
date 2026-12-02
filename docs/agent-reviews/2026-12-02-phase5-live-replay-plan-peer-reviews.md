# Peer-review gate — phase5-live-replay-plan (2026-12-02)

**Mode:** design. **Reviewers:** peer-staff-software-engineer-reviewer, peer-plan-reviewer, peer-security-reviewer, peer-privacy-reviewer, peer-architecture-reviewer, peer-interface-reviewer, agent-quality-lab:peer-experiment-reviewer (measurement lens), and peer-staff-software-engineer-reviewer and peer-security-reviewer on agy as the different-model pass. **persona-version:** cache/1.4.0.

**Subject:** `docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md` at commit ce003f8 (round 1). The Claude reviewers read the same text in the working tree before that commit was made; the agy reviewers read the commit.

**Design round:** Round 1 (design). The plan is the design note for a measurement-shaped change: it states what each live and replay verdict means, how a remote failure is attributed away from the subject, what each check does not prove, and which corpus case shows each rule can fire.

**Tier rationale:**
- Design-mode baseline: the staff engineer lens on the plan.
- Tier 2:
  - security, for the real key, TLS, the relay as external input, and a public repository;
  - privacy, because real API data enters recordings and records;
  - plan, because coding agents execute the plan;
  - measurement, because the plan defines new checks, verdicts and not-measured routes. That persona lives outside `peer-reviewer-agents`, so it ran by direct Agent-tool dispatch with a hand-derived brief, and the Claude pass is its only pass.
- Tier 3:
  - architecture, for four new packages and a second collection interface;
  - interface, for new flags, a subcommand, subject-file, record and report formats.
- Not run: standards, because collection 1.2's own text gets its own G1 gate (KTD3); reliability, because the relay's timeouts and teardown were covered by the security and architecture lenses.
- Different-model pass: the staff engineer and security lenses on agy. `AGENTS.md` requires one review of each phase plan by a different model.

**Per-lens runtime:**

- peer-staff-software-engineer-reviewer: runtime=claude
- peer-plan-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude
- peer-privacy-reviewer: runtime=claude
- peer-architecture-reviewer: runtime=claude
- peer-interface-reviewer: runtime=claude
- agent-quality-lab:peer-experiment-reviewer (measurement): runtime=claude (direct dispatch; no cross-model route exists for this persona)
- peer-staff-software-engineer-reviewer (different model): runtime=agy, model gemini-4-neon-high; rc 0, body 32,411 bytes, state warn(1). The warning was the author's own plan edit in the source tree during the run; the review ran on commit ce003f8 in an isolated workspace.
- peer-security-reviewer (different model): runtime=agy, model gemini-4-neon-high; rc 0, body 24,083 bytes, state warn(1), the same author edit. Its first two launches were refused before starting (rc 2): once because the plan was still uncommitted, and once because the author's edits had dirtied the tree after the staff run began. The third launch ran on commit ce003f8 with the dirty-tree guard relaxed, since the brief targeted that commit.

Before this gate, a non-interactive ce-doc-review round ran and its corrections were applied, with the owner's LKD24 ruling.

A repo-state comparison around the Claude round found only the author's own commit ce003f8 and no new dirty paths.

## Round 1

### Findings

#### peer-staff-software-engineer-reviewer (Claude)

Verdict: proceed after addressing the Majors.

- Major S1: no unit owns LR7's engine side or the second-source plumbing. `decide` level 1 marks every check `network_unverifiable` without the confinement gate, and discovery is gated on it.
- Major S2: the first end-to-end live grade comes at U18, after eleven engine units; U10's and U13's integration rows depend on it.
- Major S3: KTD14 binds the fake API to an ephemeral port while LR3 puts the declared origin in the live id preimage.
- Major S4: KTD15's "named cross-lane baselines are Missing" is wrong for live against replay (judge E2: Not compared) and for replay set A against set B (compared across different data).
- Major S5: KTD19 misdescribes the tested paths; the 1.2 suite manifest is never re-pointed; U7's ordering against U6 is unstated.
- Major S6: no named run exercises the darwin live path before the owner's paid grade.
- Major S7: key-leak forms and fixtures need tokens of known secret shapes, which `scan.sh` would flag.
- Major S8: the owner's anchored 1.1 baseline has no migration path; `internal/grade/baselines.go` keeps unmeasured standings only from a 1.1 baseline.
- Minors: gate time with the live corpus; `-race` not run by any gate; LAE24 refusal rows not asserted on cause; seam channel to the `pql` subprocess; KTD7's fallback after a server exits; U1's tool listing can call the API; the cut list against the Definition of Done; `check.sh`'s rule-growth step hides later steps; CASES.md coverage is a manual claim; migrated cases' subject-file version.
- Nits: the `form_live_` prefix and `replay` already in use; one-letter flag names; LKD order; `docs/specs/README.md`.

#### peer-plan-reviewer

Verdict: execute after fixing the Blockers.

- Blocker P1: live forms beside the offline forms in `testdata/collection-subject/` break `TestCollectionSubject` (every `form_*` tag needs a sealed behaviour recording) and `formtest.Build` (any change to the shared `main.go` changes every offline form's digest).
- Blocker P2: check ids depend on the fake API's ephemeral port (same as S3).
- Major P3: U7's step 4 and its execution note contradict each other on which kit path the run uses.
- Major P4: the 1.2 suite manifest and the code's hard-coded 1.1 values (`cmd/pql-suite/run.go`, `internal/standing/standing.go`, `internal/scripted/corpus-list.jsonl`, a scripted test) are in no unit; KTD19's tested-path list is wrong.
- Major P5: `internal/confine` depends on `grade`, `decide`, `observe` and `collect`, and the import guard forbids `net` anywhere below it; wiring the relay into `grade` would trip it.
- Major P6: U11's LAE15 tests need the relay, which U12 builds later.
- Major P7: U4 and U5 are each too large for one dispatch.
- Spec coverage gap (raised as Major): LR30 and LR31 for authored checks, LR33's authored tool-call steps, and parts of LR7, LR9, LR10, LR16, LR18, LR42, LR51 and LR57 have no unit.
- Minors: U3's `check-draft.py` step cannot run as written; U6's verification; U10's `delete-recording` precedes the recording format; existing guards unnamed; U7's footprint and `os/exec`; LAE24's darwin run unwired; test-first order; interactive approval untested; U21's dependency; U19's workflow change.

#### peer-security-reviewer (Claude)

Verdict: safe to build after fixing the Mediums; no Critical or High.

- Medium SEC1: masking is confirmed by scanning after the write, so a masking miss reaches disk, and partial sets are never swept.
- Medium SEC2: `delete-recording` path handling is unspecified (a recursive remove of a user-supplied path).
- Medium SEC3: the approval binds the plan, not a person; a same-user agent shell that inherits the key can approve and run a paid grade. The property is enforced mechanically only in `scripted` builds and CI.
- Lows: the key stays in `pql`'s process environment; undeclared credential-like headers are forwarded; masking forms lack base64url and hex; other `GODEBUG` keys can weaken TLS; relay timeouts incomplete; pending nonces never expire; the loopback dialer's check point; how the outbound URL is built.
- Infos: synthetic facts are self-asserted; a recording set is a trusted input; computations and declared files are digested before use and run later.

#### peer-privacy-reviewer

Verdict: privacy-sound as a plan; no Critical or High.

- Medium PRI1: deleting a recording leaves the live grade's record, which holds response-derived output, with no deletion path.
- Medium PRI2: U1 and U24 may put real response bodies into an agent's context.
- Medium PRI3: the generated search probe puts real record values into argv, records and causes.
- Lows: causes name exchanges by raw path; incomplete sets persist; scan after write; the metadata-only guard has no test; the findings note may quote values.
- Infos: the email-like check is proportionate; ageing of recordings is deferred.

#### peer-architecture-reviewer

Verdict: sound, build it after folding in the Majors.

- Major A1: no unit adapts the existing collection and decision path to live mode (same as S1).
- Major A2: new live forms in `testdata/collection-subject/` change the digest of every offline form (same as P1); `form_live_first` already exists.
- Major A3: the 1.2 suite manifest is never mentioned (same as S5 and P4).
- Major A4: U7's binary may not load the system frameworks the final binary loads, because the TLS and root-pool code may be unreachable.
- Major A5: the configuration the owner pays for (a release build, live, on darwin) is first exercised end to end in the paid grade.
- Minors: corpus runtime in CI; LR5's counts have no home; the overrun bound; computation time-of-check gap.
- Nits: relay and recording dependency direction; pending-nonce growth; KTD9's no-real-API claim holds only in `scripted` builds.

#### peer-interface-reviewer

Verdict: sound after fixing the Majors.

- Major I1: a plan-only run's exit code and machine output are unspecified; exit 0 would read as green.
- Major I2: the QE23 report changes shape without a version change, and System-Wide Impact said `--json` output gains fields, contradicting QE23.
- Major I3: `pql anchor` in live and replay has no specified surface or approval.
- Major I4: `delete-recording`'s argument, validation, scope, exit codes and idempotency are unstated.
- Major I5: the flag-by-mode matrix and the rejection order in QE23 are missing.
- Major I6: LR54's refusals cannot be told apart by a machine.
- Minors: `--recording` against `--recordings`; cost formatting in `--approve`; "rejected as usage" against QE16; `create`'s placeholders in offline grades; TLS and proxy next actions; LR21's cost missing from the report.
- Nits: `delete-recording` on the engine plan's `cmd/pql` row; a 1.0 baseline row; the scope flag's spelling; pending-nonce cleanup.

#### agent-quality-lab:peer-experiment-reviewer (measurement)

Verdict: sound enough once the fixes are in; no Blockers.

- Major M1: a broad volatile declaration lets determinism and idempotency hold on nothing, because the target size is the whole output's.
- Major M2: LR25's "known-fast control over its bound" branch has no positive control.
- Major M3: replay's reach over the defect forms is not tested, and the recorder's round trip is checked only on the known-good form.
- Major M4: LKD20's closure is computed per grade, not per check.
- Major M5: the LAE24 release refusal rows can pass without the root rule being tested.
- Minors: LR51's other two signals have no forms; how the LR43 control form diverges; cutting LR43 removes LKD20's safety net; thresholds could be set after seeing the subject; "no live call without approval" holds only in `scripted` builds.
- Nit: LR24's answered 4xx can go red on remote state.

#### peer-staff-software-engineer-reviewer (agy, different model)

Verdict: proceed after addressing the Blockers.

- Blocker X1: `cmd/pql-suite/run.go` hard-codes `"1.1"` in the evidence log and promotion entry (lines 173, 349), which breaks U22's evidence and every 1.2 promotion.
- Blocker X2: authored live and replay runbooks (LR30, LR31, LR33's tool-call steps) have no unit (same as the plan reviewer's coverage gap).
- Blocker X3: adding live placeholders to `decide.dependency()`, which has no mode, would turn offline checks `placeholder_unfilled` (breaking LR6) and misses LR11, LR12, LR33 and LR57's positions.
- Blocker X4: `pql anchor` in live and replay is unwired, unapproved and its baseline standing unhandled (same as I3); the evidence budget undercounts live runs.
- Blocker X5: `formtest.Build` reads the sealed 1.0 behaviour recordings and cannot build live forms; the suite manifest caps tag sets at 64.
- Major X6: `throwaway_test.go` restricts file operations under `internal/`; no production ban on `formtest` exists; eleven tests and scripts name the 1.1 folder directly.
- Major X7: the migration changes more than version fields (standing-list digests, report fields), and the corpus scripts need live and replay wiring.
- Major X8: integration comes last (same as S2).
- Major X9: U7 links only the relay, not the other three packages.
- Major X10: U6 conflates QR2's carry-forward with QR14's promotion validation.
- Major X11: the `scripted` seams have no stated channel and escape the release-boundary tests.
- Minors: LR13's pacing interval has no unit; `record.Masker`'s 8-byte floor and static encodings against LR17; an interrupted grade's cost report; QE10's byte budget for 1.2's check count.
- Nit: the Definition of Done asks PR2 for macOS evidence.

#### peer-security-reviewer (agy, different model)

Verdict: ship after fixing the Highs.

- High XS1: the approval nonce is not bound to the stated plan's digest. LR20 puts the nonce in the plan digest, so a pending nonce from one plan-only run can approve a different plan built around it.
- High XS2: masking against the real code. `cmd/pql/main.go` captures `reportWriter` before `stderr` is wrapped by the masker, so the QE23 report is unmasked. `record.Masker`'s canary replacement assumes a mask as long as its value. Credentials learned during a grade (derived, foreign, known-shape) never reach the grade-wide masker. Static encoding forms cannot cover partial percent-encoding, JSON escapes or offset base64.
- High XS3: relay boundary gaps: `*url.Error` leaks the query string; compressed request bodies go uninspected; only the first value of a credential header or query parameter is checked; `ServeMux` cleaning, absolute-form `Host` copying and `RawPath`; hop-by-hop headers; `Location` rewrite edge cases.
- Medium: recordings written before the scan, outside `throwaway`'s sweep, without exclusive creation.
- Medium: `delete-recording` trusts the `COMPLETE` digest and follows links.
- Medium: computations and the MCP executable are not copied and re-checked before use; `internal/throwaway`'s executable copy is darwin-only.
- Medium: DNS rebinding and default-client inheritance around LR9's loopback exception and the identity check.
- Medium: LR57's option binding for search values has no declaration and no `-`-prefixed test.
- Lows: the workflow guard's substring checks; the environment blocklist covers only macOS loader variables.

### Verify-the-reviewer dispositions

Each Blocker and Major was checked against the plan text and the code before acting. Owner rulings are marked.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Live forms beside offline forms break sealed digests and `TestCollectionSubject` | P1, A2, X5 | Confirmed: `internal/collectionkit/subject_test.go:175-232` requires a 1.1 behaviour recording per `form_*` tag; `internal/formtest/form.go` digests every Go file a form compiles, reading `kitpath.Collection10`; `main.go` is untagged; `form_live_first.go` exists; the suite manifest schema caps tag sets at 64 | Fixed: U4 puts the live subject in `testdata/live-subject/` with its own `main` and `netform_*` tags, digests in 1.2's `subjects/live-forms.json` checked by `formtest.BuildLive`, live forms out of the suite manifest, and a check that `testdata/collection-subject/` is unchanged |
| 2 | Check ids depend on the fake API's port | P2, S3 | Confirmed: LR3 puts the declared origin in the preimage; KTD14 bound `127.0.0.1:0` | Fixed: KTD14 declares one fixed loopback origin in every case and maps it to the real listener through a `scripted` origin-map seam (KTD9); U12a tests equal records across two runs |
| 3 | No unit adapts collection and decision to live mode | S1, A1 | Confirmed: `internal/decide/level1.go:10` and `internal/collect/discovery.go:17` gate on the confinement | Fixed: new U11a (mode-chosen level table, one collection sequence over both sources, exchange facts in `decide.Evidence`) with a test that a live grade has no `network_unverifiable` check |
| 4 | `decide.dependency()` has no mode | X3 | Confirmed: `internal/decide/decide.go:63-82` | Fixed: U8 step 4 makes `dependency()` and the level-2 override take the mode, with offline-unchanged and per-position live rows |
| 5 | Authored live checks (LR30, LR31, LR33 tool steps) have no unit | X2, plan reviewer's coverage gap | Confirmed by reading U8 to U19: LR31 appears in no unit | Fixed: new U16a, with rows for the success criteria's authored forms, LR31's crediting and LR24's interaction, one-server runbooks and LR51's output-key signal |
| 6 | `pql anchor` in live and replay unspecified | I3, X4 | Confirmed: `cmd/pql/grade.go` runs a full collection for `anchor`; KTD10 named only `grade` | Fixed: KTD11 puts the request in the stated plan; U18 wires `anchor` with approval and lanes; U24 anchors live as its first paid run, so two paid runs suffice |
| 7 | Hard-coded 1.1 values in `cmd/pql-suite`, `standing`, scripted lists and tests | X1, P4, X6 | Confirmed: `cmd/pql-suite/run.go:173,349`; nine or more tests and scripts name `conformance-collection-1.1` | Fixed: U6 steps 6 and 7 replace each with `kitpath.Active` or one constant, list every file, and add a test against a new literal |
| 8 | 1.2 suite manifest not re-pointed; KTD19's tested paths wrong | S5, P4, A3 | Confirmed: 1.1's `suite/manifest.json` lists `go.mod`, scripts and its own kit folders | Fixed: U3 re-points the manifest with the new budgets; QR2 accepts 1.1's digests for carried entries; KTD19 lists every manifest path; U6 tests the 27.2 entry's match |
| 9 | `confine`'s transitive `net` ban | P5 | Confirmed: `go list -deps ./internal/confine` includes `grade`, `decide`, `observe`, `collect`; `importguard_test.go` checks `Deps` | Fixed: KTD4 keeps fact types net-free in `observe` and hands the relay to `grade` through `grade.Dependencies`; KTD16 adds the rule; U11a tests it |
| 10 | Integration comes last | S2, A5, X8 | Confirmed from the unit graph | Fixed: new U12a walking skeleton after the relay; U13 adds replay to it; U18 adds a release-build live and replay test |
| 11 | U7 kit-path contradiction and representativeness | P3, A4, X9 | Confirmed from U7's text | Fixed: U6 now depends on U7's run; U7 links all four packages with their final imports and reachable root-pool and TLS code, records load commands, and U22 compares them |
| 12 | Darwin live path untested before the paid grade | S6, A5 | Confirmed: U22's run held only confinement tests | Fixed: U22 step 2 adds a darwin live run outside the suite manifest; U24 adds a free dry run against the fake API |
| 13 | Secret-shape tokens would fail `scan.sh` | S7 | Confirmed: `scan.sh` builds its control token at run time; no `.gitleaks.toml` exists | Fixed: KTD13 and U4 build tokens at run time from a shape and seed |
| 14 | Baseline standings from a 1.1 or 1.2 baseline | S8, X4 | Confirmed: `internal/grade/baselines.go:99` keys on `"1.1"` only | Fixed: KTD15 and U10 carry standings from 1.1 and 1.2, with a two-step re-anchor test and an offline Same against the 1.1 anchor |
| 15 | Cross-lane named baselines | S4 | Confirmed: judge rule E2 makes a stored-tier mismatch Not compared | Fixed: KTD15 states each pairing (Missing, Not compared, refused) with a corpus case each (U5) |
| 16 | Plan-only exit, report version, rejection order, refusal fields, flag matrix | I1, I2, I5, I6 | Confirmed: 1.1's report schema is closed with `report_version` `"1"`; System-Wide Impact contradicted QE23 | Fixed: KTD10 and U3 add the command surface table, plan-only's own QE16 code and `--json` plan document, report version `2` for every mode with a `refusal` object, and the rejection points; System-Wide Impact corrected; U18 rows |
| 17 | `delete-recording` semantics and scope | I4, SEC2, PRI1 | Confirmed from KTD15 and U10 | Owner ruling LKD26 (replay results by default, live results by `--with-live`); KTD15 states validation without following links, no recursive remove, `--dry-run`, idempotency; LR48 amended; U13 rows |
| 18 | Volatile declarations let comparisons hold on nothing | M1 | Confirmed: LR58 set the target size to the output's size; judge C3 sees only that size | Owner ruling LKD25 (size by the remainder); LR26 and LR58 amended; U16 row with the mutation; U5 case |
| 19 | LR25's not-measured branches untested | M2 | Confirmed: no seam forces the control over its bound | Fixed: known-fast seam (KTD9); U11 rows, with dropping the control condition failing; U5 cases |
| 20 | Replay reach and recorder round trip | M3 | Confirmed: KTD13 cross-checked only the known-good form | Fixed: KTD14 replay twins for every live case except timing forms; KTD13 cross-check per exchange class |
| 21 | LKD20 closure per check | M4 | Confirmed: LR5 counts per grade; no package owned the classification | Fixed: KTD22; U9 tags checks at placement; U18 tallies after the judge; U24 closes on the intersection of ids |
| 22 | LAE24 refusal not asserted on cause | M5, staff minor | Confirmed: the positive control ran a different binary | Fixed: KTD6 and U18 assert the unknown-authority cause, the ClientHello and progress past consumption in the release build |
| 23 | Masking miss reaches disk; partial sets unswept | SEC1, privacy low | Confirmed from KTD12's order | Fixed: KTD12 scans in memory before writing, writes `.partial`, renames, and sweeps; U13 crash row |
| 24 | Approval binds the plan, not the person | SEC3 | Confirmed: release builds rely on procedure | Fixed within LKD8: KTD11 adds a 24-hour expiry and the request in the plan; 1.2 and the guide state the limit and tell the owner to keep the key out of agent shells |
| 25 | Real bodies in agent context; search values in records | PRI2, PRI3 | Confirmed from U1, U24 and LR57 | Fixed: U1 and U24 limit what a helping agent reads and returns; U3 and U16 keep sampled values as digests, with a row |
| 26 | U11 tested before the relay exists | P6 | Confirmed from the dependency table | Fixed: U11 takes an interval-facts interface tested against a stub; end-to-end LAE15 rows move to U12a |
| 27 | U4 and U5 too large | P7 | Judgement | Fixed: each gets an execution note splitting it into parts with checkpoints |
| 28 | Migration changes more than version fields; corpus scripts | X7 | Confirmed: re-pointing the manifest changes its digest and the standing-list digests in every case | Fixed: KTD2 and U5 step 1 state what changes; U5 adds the case `mode` field and the scripts |
| 29 | `throwaway_test.go` and the missing `formtest` ban | X6 | Confirmed: `internal/importguard/throwaway_test.go:19-24` | Fixed: U4, U11 and U13 route file operations through `throwaway` or the allowlist; U4 adds the `fakeapi` and `formtest` bans |
| 30 | `check-promotion.py` conflates QR2 and QR14 | X10 | Confirmed from `release-gate.md` QR14 | Fixed: U6 step 5 rewritten with the three QR14 rows |
| 31 | Seams' channel and release-boundary tests | X11 | Confirmed: `TestCollectionTestAPIBoundary` inspects only `internal/collect` | Fixed: KTD9 states `scripted`-only flags and no new package in `cmd/pql`; U18 widens both boundary tests |
| 32 | Nonce not bound to the plan | XS1 | Confirmed: LR20's digest covers the nonce; KTD11 stored only `sha256(nonce)` | Fixed: KTD11 stores the plan digest in the pending file and requires stored, approved and current digests equal before consumption; KTD18 checks it; U18 row with plan A's nonce under plan B |
| 33 | Report unmasked; masker lengths; learned credentials; static forms | XS2 | Confirmed: `cmd/pql/main.go` assigns `reportWriter := stderr` before the masker wrap; `internal/record/mask.go` copies `to[j-start]` byte for byte | Fixed: U18 moves the capture after the wrap, with a row; U13 makes replacement interval-based, adds every learned credential to the grade-wide masker, and matches offset base64 by a trimmed core |
| 34 | Relay boundary gaps | XS3 | Confirmed against KTD5 and U12's text | Fixed: KTD5 adds the bare handler, raw-target vetting, hop-by-hop stripping, every-value credential inspection, request-body decoding, `*url.Error` scrubbing and the `Location` rules; U12 rows for each |
| 35 | Computation and MCP copies; loopback rebinding; option binding; `COMPLETE` forgery; exclusive creation | agy Mediums | Confirmed against KTD8, KTD9, KTD12, KTD15 and U8 | Fixed: KTD8 and KTD18 copy and check every executable and file before consumption and before each run; KTD9 requires `IsLoopback` on the resolved address and literal loopback for LR9; KTD15 recomputes the digest before touching the store; KTD12 creates the set directory exclusively; U8 and U16 add the binding declaration and rows |
| 36 | Workflow guard and environment blocklist | agy Lows | Confirmed against U19 and U11 | Fixed: U19 allowlists `pull_request_target` workflows and any `secrets` expression; U11 lists the cross-system variables |

Minors and Nits were applied where the fix was a sentence or a test row: flag names (`--replay-from`, `--record-to`), exact-decimal cost, exit 64 against 2, TLS and proxy next action, LR21 in the report, `create`'s placeholders offline, pending-nonce cleanup, the worst-case overrun in the stated plan, staged copies of computations, KTD5's TLS settings and timeouts, the outbound URL rows, the dialer's check on the resolved address and in plain test builds, base64url and hex masking, KTD7's fallback start, U1's tool listing, LR13 pacing, the masker's floor, the interrupted cost snapshot, QE10's budget, the cut list against the Definition of Done, rule-growth moved last, a `case` kind in the rule ledger, migrated cases keeping subject-file 1.0, the guide's path and statements, U21's dependency, U19's workflow note, test-first order, interactive approval, the real-home guard at mode 0000, exchange naming without raw paths, LR51's forms, LR43's diverging form, thresholds set without U1's facts, LKD order and `docs/specs/README.md`. Two Lows were deferred to a later collection version because they change outcomes: treating undeclared credential-like headers as foreign, and re-executing `pql` without the key in its environment (stated as a limit in the guide instead).

### Outcome

Round 1 left no Blocker or Major undispositioned. Because the revision was large, a delta round followed.

## Round 2 (delta)

**Subject:** the working-tree revision on top of commit ce003f8, read against `git diff ce003f8 -- docs/plans/` and the round 1 disposition table.

**Reviewers:** peer-staff-software-engineer-reviewer and peer-plan-reviewer, runtime=claude, briefed by `review-gate brief` with the dispatch preamble. The different-model requirement was met in round 1. A repo-state comparison around the round was clean.

### Findings

#### peer-plan-reviewer

Verdict: execute after fixing the Majors; no Blockers. Of the 36 dispositions, 33 hold; #4 and #28 hold in part; #20's fix contradicted the plan's own replay rules.

- Major: KTD2 and the first success criterion still said "only version fields change", while U5 step 1 also changes standing digests, report fields and a `mode` field.
- Major: the replay-twin rule ("every live case except timing forms") contradicts LR43's diverging form, unusable or incomplete sets (LR37, LR41) and LR17's masked-read limit.
- Major: KTD22's tags fixed at placement cannot follow LKD20's "judged under LR23" branch, which is known only after collection.
- Major: U8's mode rows need the mode type (U9) and a live grade (U12a).
- Major: no case the U12a skeleton can pass.
- Major: growing `observe.EncodeForms` changes the offline confined scan, the parity masks and QE18 masking.
- Minors: report write order against the deferred flush; `--digest` named once; who wires `--record-to` and `--replay-from`; the live anchor's recording set; `testing.Testing()` in the release graph; `%2f` refusals beyond LR22; LR24's answered-4xx in two units; one manifest constant for two versions; hand-written plans in two places. Gap: nothing writes the set's outcomes (LR37).

#### peer-staff-software-engineer-reviewer

Verdict: proceed after the Majors.

- Major: LR26 and LR58, both amended under LKD25, gave determinism different target sizes (exchange bodies against output), and idempotency stayed exposed.
- Major: the KTD2 and success-criterion conflict (same as the plan reviewer's).
- Major: migrated cases leave `pending.txt` in U10, but no unit before U18 writes report version 2, and the corpus runner compares the report with `reflect.DeepEqual`.
- Major: U24's free dry run cannot run: `internal/fakeapi` is test-only and models only the synthetic subject.
- Major: a live grade whose set ended unusable has no set digest, so `--with-live` cannot reach its records.
- Minors: replay twins and LR32 listings; `testing.Testing()`; LR57's engine requests have no interface operation; `--digest`; the worst case is unbounded without a pacing interval; a refused first anchor. Nits: LR45's second form; KTD6's unit.

### Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 37 | Migration changes more than version fields | both | Confirmed: plan's KTD2 and success criterion against U5 step 1 | Owner ruling (2026-12-02): the success criterion is reworded to name the standing-list digests, the report's version-2 fields and the offline mode field, with judge input and outcome unchanged; recorded as the eighth Product Contract change; KTD2 lists exactly what changes and its test fails on anything else |
| 38 | LR26 against LR58 target size | staff | Confirmed: LR26 sized by bodies, LR58 by output; LKD25 itself says "the size of the remainder" of what is compared | Fixed within LKD25: LR26 sizes each check by the remainder of what it compares, outputs for determinism and idempotency on what the subject's commands show, bodies only when exchanges are compared |
| 39 | Replay-twin rule contradicts replay rules | plan, staff minor | Confirmed against LR17, LR37, LR41 and U5 step 4 | Fixed: KTD14 names the equal-record cases and four exempt kinds, each with its expected replay outcome; the Verification Contract and U19's row follow |
| 40 | LKD20's LR23 branch after collection | plan | Confirmed: LKD20 assigns by "judged under LR23" | Fixed: KTD22 re-tags from the recorded exchange class, never from an outcome; U9 and U18 rows |
| 41 | U8 rows before the mode and a live grade exist | plan | Confirmed: `internal/decide/decide.go:63` takes only the subject; U8 depended only on U6 | Fixed: U8 defines the mode type; its rows are `decide`-level; the live-grade row runs again in U12a |
| 42 | No skeleton case | plan | Confirmed: LR29, LR32, LR34 and LR58 checks are in every live required set | Fixed: the known-good case stays pending until U16; U12a asserts only the skeleton checks' ids and outcomes |
| 43 | `EncodeForms` is shared with offline code | plan | Confirmed: `internal/confine/source_darwin.go:128`, `internal/throwaway/parity.go:32`, `internal/record/mask.go:16,46` | Fixed: a separate live encoder; `EncodeForms` unchanged, with a byte-identical row |
| 44 | Report version 2 before U18 | staff | Confirmed: `internal/grade/presentation.go:29` writes `"1"`; `internal/corpusrunner/common_test.go:223` | Fixed: U10 writes report version 2 and the migrated cases leave `pending.txt` after it |
| 45 | U24's dry run cannot run | staff | Confirmed: `fakeapi` is importable only by tests | Fixed: dropped; U22's darwin live run carries the risk and U24 checks the owner's subject by a plan-only run |
| 46 | Unusable sets' live records unreachable | staff | Confirmed from KTD15's own sentence | Fixed: every live grade has a grade id in its records and `facts.json`; `--with-live` uses it for a set without a verified `COMPLETE` |

Minors applied: the report is masked with `masker.Mask` and written through `record.RawWriter`; `--digest` in KTD10 with U13 rows; U13 wires `--record-to` and `--replay-from` and writes the set's outcomes; a live anchor's set replays (U18 row); the loopback dialer is injected from `_test.go` files, never `testing.Testing()`; LR22 refusals by decoded path only; U17 owns LR24's answered-4xx; two manifest constants; the worst case is `unbounded` without a pacing interval; LR57's engine requests are an interface operation; a refused first anchor is a risk row. Not changed: the hand-written plans' location (U5 writes per-case plans from U4's form files, so both exist by design), LR45's second form (1.2 text, settled at G1) and KTD6's unit (U18 holds the release-build test).

### Outcome

No Blocker or Major remains undispositioned after round 2. One owner ruling (the success criterion) was taken. The plan is ready for ce-work.
