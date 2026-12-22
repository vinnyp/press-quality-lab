# Peer-review gate — phase8-steering-grade-requirements (2026-12-21)

**Mode:** requirements, round 1. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-security-reviewer, peer-privacy-reviewer, agent-quality-lab:peer-experiment-reviewer. **persona-version:** cache/1.4.0 (the experiment reviewer by direct dispatch).

**Design round:** none. The document is a requirements plan for one grading phase. It adds no gate, threshold or verdict to the engine; the measurement lens reviewed it in this round instead.

**Target:** `docs/plans/2026-12-21-1429-feat-first-real-steering-grade-plan.md` at `a480831e`, after a ce-doc-review round whose fixes were applied first (LS43 cap headroom, the forwarded-set freeze under LS11, a private close record).

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude (retargeted: can each row become an objective acceptance test)
- peer-security-reviewer: runtime=claude
- peer-privacy-reviewer: runtime=claude
- agent-quality-lab:peer-experiment-reviewer: runtime=claude, hand-authored brief (persona outside peer-reviewer-agents, so the Claude pass is its only pass)
- different-model pass: agy (gemini-4-neon-high), rc 0, run during the ce-doc-review round on `54dbe225` with a hand-written, path-based brief (standards and measurement lens), not a `review-gate cross-model` brief. Verdict BLOCK: one Blocker (cap arithmetic under LS43), since fixed in `a480831e`.

**Tier rationale.** Requirements tier: product, staff engineer and test (retargeted) always. Tier 2: the measurement lens fires, since the phase produces verdicts and its hand read decides whether they are trusted. Security fires on the Claude credential, a paid subject key and live third-party content handled by agents. Privacy fires on other people's data in live tool results. No database, interface or architecture lens: the phase changes no engine code or contract. Every reviewer read the public repository only; none received the private subject file or any trial content.

**Repo state:** `repo-state-check` before and after the round, compare exit 0.

## Findings

### peer-product-manager-reviewer

- **Major F1:** NR2's acceptable set ("tools that would do the job") differs from what the judge scores (the first call). A job that needs a lookup first reads correct agents as not held.
- **Major F2:** the gate between runs checks cost only. A recording defect found after run 2 cannot be re-measured, since `pql`'s build is not in the condition and no pool restarts under the same condition (LS11).
- Minor: the comparison script's exits 1 and 4 are not stops; NR10 lowers counts without showing the verdict thresholds; subscription headroom for 160 trials is assumed; transcripts are deleted before the closing PR is reviewed.
- Nit: the NR21 limit bullet does not name the question for the owner; NAE1's "$32.22" wording.

### peer-staff-software-engineer-reviewer

- **Major F1:** the same NR2 first-call gap.
- **Major F2:** "tools that spend credits" is undefined; read literally it covers every API-reaching tool. NR7 does not exclude spending tools from forwarding.
- **Major F3:** NR21 does not say what becomes of trials an engine defect recorded; NR4's "build" is ambiguous between the subject's and `pql`'s.
- **Major F4:** "one build" has no evidence. The offline record's `binary_digest` and a trial's `subject_digest` name different executables when the subject has a separate MCP executable.
- Minor: forwarded-set reach; prompts against LS16's limits; prompts 2 to 5 never checked before the freeze; `condition_changed` after the first trial treated as routine; the script does not check outcomes against the sets; the public record lacks the `pql` commit, macOS version and command; the offline grade is not compared with phase 4's; the Claude Code copy is not pinned; "earlier runs" if the smoke path is reused; when a limit stop takes effect.
- Nit: NAE1's $17.50 cap is below NR9's own formula; an unstated count in NR10.

### peer-test-reviewer

- **Major F1:** held or not held against the sets is re-derived only on the hand-read sample (`scripts/compare-steering-smoke.py:856` checks only the part that needs no sets).
- **Major F2:** the script's result has no pass condition.
- **Major F3:** a sample of about 15 trials catches a 10% misattribution about 79% of the time, while verdicts near the boundary turn on one trial.
- **Major F4:** no evidence for one build.
- **Major F5:** nothing checks, before run 1, that every acceptable tool is forwarded.
- **Major F6:** NR4's freeze and NAE2's owner reset leave the oracle undefined.
- **Major F7:** no mechanical check keeps subject-identifying text out of the public repository; `scan.sh` covers paths, emails and secrets only.
- Minor: deletion leaves a launch with no observation record; unstated replacement and no-cost counts; NR1's description rule is not objective; mid-run `condition_changed` is not a stop; one Claude Code version in the public record.
- Nit: P0 is not "trials missing"; NAE1 allows 108 launches, not 107.

### peer-security-reviewer

- **High S1:** credential custody is unspecified. Nothing keeps the Claude token or the subject's paid key out of an agent's shell, and this project leaked keys through a dispatched agent before.
- **Medium S2:** the reader and the lead session take in untrusted live content with full tools; injected text could pass the hand read or drive exfiltration.
- **Medium S3:** agent session copies of trial content survive NR19.
- **Medium S4:** the forwarded set can hold forbidden or credit-spending tools, since LS4 forwards every live-safe served tool.
- Low: read tools that take a destination argument; build fixity cannot be checked as written.
- Info: NR5's ban on briefs collides with the reader's own brief.

### peer-privacy-reviewer

- **Medium:** trial content survives in the reader's and lead session's logs, which NR19 does not reach.
- **Medium:** nothing makes the amount of third-party data a factor in choosing jobs and forwarded tools.
- Low: NR5 does not cover upstream reports; deletion has gaps (no-record launches, other subject-file paths) and no deadline; argument digests outlive deletion (a limit of the sealed spec).
- Info: the stored masking is for credentials, not personal data.

### agent-quality-lab:peer-experiment-reviewer

- **Major F1:** the same NR2 first-call gap; smoke 2's 14 of 16 is consistent with it.
- **Major F2:** no whole-run LS28 recomputation against the sets; a missed refused forbidden call would read held.
- **Major F3:** script exits are not mapped to stops; the script is smoke-shaped (`--smoke 1|2`, read tools capped at 8) and never exits 0 without `--record` and `--since`.
- **Major F4:** the one-build claim is unverified and the spec will not catch a drift.
- **Major F5:** NAE2's mid-phase widening brings back the fit-to-result NKD5 rejected, and the public record would hide it.
- Minor: sets not shown to discriminate; forwarded-set coverage; the sample rule's timing and strata; replacement bias; the Claude Code copy not pinned.
- Nit: P5 should read as unobserved in public; the verdict measures first-call selection, not job success.

## Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | NR2 acceptable set excludes a needed first lookup | PM F1, staff F1, experiment F1 | accept: LS28 and judge S1 score the first call only (`trials.md`, `rulebook.md` §S1) | owner decision: yes, a correct first step is acceptable (NKD2, NR2, NR3) |
| 2 | Run gate checks cost only; late defect cannot be re-measured | PM F2, staff F3 | accept: build not in the condition and no restart (`steering-rules.md:139-141`) | fixed |
| 3 | Held/not held vs sets checked only on the sample | test F1, experiment F2, staff F9 | accept: script comment at `scripts/compare-steering-smoke.py:856` | fixed |
| 4 | Script exits not mapped to stops; script is smoke-shaped | PM, test F2, experiment F3 | accept: exit contract lines 35-51, `--smoke` required with choices 1 and 2 | fixed |
| 5 | Sample too small near the verdict boundary | test F3, experiment F8 | accept: 1 − 0.9^15 ≈ 0.79 | fixed |
| 6 | No evidence for one build | staff F4, test F4, experiment F4, security S6 | accept: subject build outside the condition; `subject_digest` names the MCP executable (`json-shapes.md:179`) | fixed |
| 7 | No pre-run-1 check that acceptable ⊆ forwarded | test F5 | accept | fixed |
| 8 | NAE2 reset vs NR4 freeze and NKD5 | test F6, experiment F5 | accept | owner decision: reset only for a drafting error, disclosed (NKD16, NR4, NAE2) |
| 9 | No deny-list scan for subject text before push | test F7 | accept: `scan.sh` scope per `AGENTS.md` | fixed |
| 10 | "Spend credits" undefined; NR7 does not exclude spending tools | staff F2, security S4 | accept: `cost_per_call` per tool (`live-and-replay.md:197`); LS4 forwards every live-safe served tool (`steering-rules.md:57`) | fixed; owner decision: forwarded set is exactly the union of the acceptable sets (NKD17, NR7) |
| 11 | Credential custody | security S1 | accept: precedent of a leaked key through a dispatched agent | fixed |
| 12 | Reader takes in untrusted content with full tools | security S2 | accept | fixed |
| 13 | Session copies survive deletion | security S3, privacy | accept: NR19 names store transcripts and packets only | fixed |
| 14 | Third-party data volume not a selection factor | privacy | accept | fixed |


Minor, Low and Nit findings, each checked against the plan and the sealed text, all accepted and fixed:

| # | finding | raised-by | disposition |
|---|---|---|---|
| 15 | Script exits are not stops | PM | fixed in NR21 and NR25 |
| 16 | Count-lowering without verdict thresholds | PM | fixed in NR10 |
| 17 | Subscription headroom assumed | PM | fixed in NR10, Dependencies |
| 18 | Transcripts deleted before the closing PR merges | PM, experiment, privacy | fixed in NR19 |
| 19 | Limit stop: question unnamed, and when it takes effect | PM, staff | fixed in NR21 |
| 20 | NAE1 cap below NR9's formula; 108 launches, not 107 | PM, staff, test | fixed in NAE1, NR9 |
| 21 | Prompts against LS16's limits | staff | fixed in NR1 |
| 22 | Prompts 2 to 5 unchecked before the freeze | staff | fixed in NR8 |
| 23 | `condition_changed` after the first trial, `model_changed`, `prompt_tool_absent` | staff, test | fixed in NR12, NR21 |
| 24 | Public record lacks `pql` commit, macOS version, command, every Claude Code version | staff, test | fixed in NR18 |
| 25 | Offline grade not compared with phase 4's | staff | fixed in NR13 |
| 26 | Claude Code copy, `pql` release and subject-file path left open | staff, experiment | fixed in NR24 |
| 27 | Unstated replacement and no-cost counts | test, staff | fixed in NR9, NR10 |
| 28 | NR1's description rule not objective | test | fixed in NR1 |
| 29 | No-record launches keep transcripts | test, privacy | fixed in NR19 |
| 30 | P0 is not "trials missing" | test | fixed in Success Criteria |
| 31 | Read tools that choose a destination | security | fixed in NR7 |
| 32 | Reader brief vs NR5's ban on briefs; upstream reports | security, privacy | fixed in NR5 |
| 33 | Argument digests outlive deletion | privacy | recorded in NR19 (a limit of the sealed spec) |
| 34 | Masking is not a privacy redaction | privacy | stated in NR15 |
| 35 | Sets not shown to discriminate | experiment | fixed in NR3 |
| 36 | Sampling rule timing and strata | experiment | fixed in NR15 |
| 37 | Replacement bias | experiment | fixed in NR15 |
| 38 | P5 named undecided; verdict measures first tool choice | experiment | fixed in NR18 |

**Round 1 outcome:** no Blocker. Every High and Major accepted; the owner decided rows 1, 8 and 10 on 2026-12-21 and approved every proposed fix. The revised plan goes to round 2 on the changed rows.

## Round 2 (delta, 2026-12-21)

**Target:** the plan at `0f2b5363`, against `a480831e`. Same six lenses, all runtime=claude, briefed by path with this log and `scripts/compare-steering-smoke.py` as sources. `repo-state-check` compare exit 0.

**Round-1 closure.** Every lens confirmed its round-1 Majors closed in substance, except: security S1 (credential custody) and S2 (untrusted content) partly closed; privacy's session-log Medium partly closed (the lead session's own log is kept with no limit).

**New findings.** No Blocker, Critical or High. Four Majors, each a contradiction the round-1 edits introduced:

- **The close rule cannot be met** (PM, staff S1, test T1, experiment F1). NR25 and the Success Criteria require exit 0, but the script's exit 4 (a limit-ended trial, a launch failure, a `call_mismatch`) and exit 3 (a recovered trial, a stopped launch, a setup run's `no_launch`) persist on every rerun, since the store is permanent. An owner ruling does not change the code.
- **The engine-defect path contradicts the `pql` freeze** (PM, staff S2, test T2, experiment F5/F6). NR4 and NR24 freeze `pql`'s build; NR21 expects later runs on a fixed build; NR18 names one commit; no row checks each trial's `pql_build`; the per-prompt ruling on faulty-build trials is made after verdicts are visible.
- **The oracle after a reset is wrong** (test T3, experiment F4). NR25 reads the current sets, so an earlier pool would be recomputed against the new sets.
- **The near-threshold stratum is one-sided** (experiment F2). It reads not-held trials only, so it can find only errors that would raise a verdict.

Mediums: credential custody (security; the Execution profile contradicts NR8, and the search misses bare values); untrusted content still reaches the lead session through the packets (security); the lead session's log has no limit (privacy).

Minors and Nits: run 2 has no replacement headroom (PM, experiment); the second cap-`0` run is certain on a fresh path (PM, staff, test, experiment); the refused-first stratum is unbounded under NKD17 (PM, staff, test); tools that pick a destination fall in no set (PM, staff, security); the lookup criterion is not checkable (experiment F3); reset audits only one direction (experiment F7); a forwarded-set reset skips NR3 and NR7 (security); NAE2 lost its two branches (test); no check before run 2 that prompt 1's condition is unchanged (test T6); no store-wide oracle for the $50 (test T5); deny-list gaps (staff, test, security, privacy); NR13's comparison has no pairing rule (test); NR25's synthetic cases unnamed (test); NR1's token rule (test); shared subscription during paid runs (staff); build provenance (staff, verified against phase 4's KTD4); no outer retention limit (privacy); no `--record-to` ban (security); the public construct statement (PM, experiment); reset count and wording (PM); NR22 unused (PM).

**Verification.** The exit contract and `exit_code` (script lines 35-51, 1882-1888); LS45 stops `condition_changed` before the prompt checks when `frozen` is null (`plan-and-cost.md`); `pql_build` and `subject_digest` fields (`json-shapes.md:178-179`); phase 4 KTD4's cgo-off scratch build. All accepted.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 39 | Close rule cannot be met | PM, staff, test, experiment | accept: `exit_code` returns 4 or 3 on a permanent store | fixed in round 2 |
| 40 | Engine-defect path vs `pql` freeze | PM, staff, test, experiment | accept: NR4, NR24, NR18 against NR21 | fixed in round 2 |
| 41 | Oracle after a reset | test, experiment | accept: NR25 reads current sets; condition per trial in the launch record | fixed in round 2 |
| 42 | One-sided near-threshold stratum | experiment | accept | fixed in round 2 |
| 43 | Credential custody partly closed | security | accept: Execution profile vs NR8 | fixed in round 2 |
| 44 | Untrusted content reaches the lead session | security | accept | fixed in round 2 |
| 45 | Lead session log unbounded | privacy | accept | fixed in round 2 |

**Round 2 outcome.** The owner decided credential handling on 2026-12-21: the lead session runs each credentialed command with a keychain read inside it, and the owner accepts that a same-user agent could read the keychain (NKD18, NR23). Row 43 is closed by that decision plus the value-shape and fixed-string searches. Every other round-2 finding is fixed: the close rule (NR25, Success Criteria), the engine-fix exception and `pql_build` check (NR4, NR14, NR18, NR21, NR24), per-condition recomputation (NR4, NR25), the two-sided near-threshold read (NR15), scripted packets and extracts with a fixed reader record (NR15, NR16), and each Minor and Nit. The revised plan goes to a round-3 delta with product, staff, test, experiment and security.

## Round 3 (delta, 2026-12-21)

**Target:** the plan at `67ea3be5`, against `0f2b5363`. Lenses: product, staff engineer, test, security, experiment (privacy not re-run: its round-2 findings were Medium and Low, and the round-2 fix for its Medium, scripted packets so the lead session reads no trial content, is what security re-checked). All runtime=claude, briefed by path. `repo-state-check` compare exit 0.

**Round-2 closure.** Every lens confirmed rows 39 to 45 closed in substance; security confirmed rows 43 and 44.

**New findings.** No Blocker, Critical or High.

- **Major: exit 4 hides incomplete items** (PM, test, experiment). The script ranks owner review above incomplete (`exit_code`, lines 1882-1888), so "explained, for 3; ruled, for 4" leaves an exit-4 run's unevaluated items unexplained.
- **Major: the engine-defect ruling cannot be blind** (PM, experiment; staff and test as Minor). Run scorecards and NR15's near-threshold stratum show verdicts before any defect is found.
- **Major: NR25's mutation clause reads backwards and does not test the per-condition lookup** (test, experiment). Missing cases: a negative control, a limit-ended held trial, a non-served emission, an earlier-pool pair under the current-sets mutation, and binding of the kept sets to the LS11 condition digest.
- **Major: NR11's charged-total oracle** (test; staff as Minor). It omits launch failures' reported cost (LS43, `case-068`) and compares against records that plan-only and interrupted runs never write (LS34).
- **Major: re-comparing an earlier run after a later run exits 1** (staff). `belongs_to_run` (lines 1264-1274) claims later launches, which then read `launch_not_in_record`.
- **Major: the scripted extract can hide missed harness evidence** (staff). Nothing says what it keeps, where it lives or how it is tested.
- **Medium: no response to a credential-search hit** (security).
- **Medium: non-Anthropic runtimes on the phase machine can read private files** (security). NR26 checks briefs, not what a worker reads.
- Minors and Lows: the lead session itself during paid runs; persistent exit 2; `--before` selects by time; re-measured prompt count; split run 2 holds back one worst case per run; route a missed-R30 ruling to the defect path; P0 boundary; harness-side rows read for every prompt; NR23's process clause, file-name-only searches, assignment-form patterns, stdin patterns, a key file outside the keychain; reader tool-name field limited to served names; reader read confinement; comparison output holds no result text; kept sets needed after run 1, not only at close; NR8 re-check against the served list; NR9's figure; NF1 and the diagram still show one setup run; NR4's exception scope; NR18's limit wording; NR1's one-word tool names.

**Verification.** `exit_code` and `belongs_to_run` read in the script; LS43's launch-failure charge (`plan-and-cost.md`, `case-068`); LS34's runs that write no record (`trials.md`). All accepted.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 46 | Exit 4 hides incomplete items | PM, test, experiment | accept | fixed in round 3 |
| 47 | Engine-defect ruling cannot be blind | PM, experiment, staff, test | accept | fixed in round 3 |
| 48 | NR25 mutation clause and missing cases | test, experiment | accept | fixed in round 3 |
| 49 | Charged-total oracle | test, staff | accept: LS43, LS34 | fixed in round 3 (NR11) |
| 50 | Re-comparison exits 1 | staff | accept: `belongs_to_run` | fixed in round 3 (NR25, NR15) |
| 51 | Extract can hide harness evidence | staff | accept | fixed in round 3 |
| 52 | No response to a credential hit | security | accept | fixed in round 3 |
| 53 | Non-Anthropic runtimes can read private files | security | accept | owner decision: a Claude agent writes the code, agy gives the one review with public paths, residual accepted (NKD19, NR5) |

**Round 3 outcome.** The owner decided on 2026-12-21 that a Claude agent writes the phase's code and agy gives the one different-model review with public paths only, accepting that agy could read private files during it (NKD19, NR5). Every other round-3 finding is fixed: the clean rule over the report's lists (NR25, NR21), the defect rule fixed in advance by the fields the judge reads (NR21), the named fixtures and the sets file bound to the condition digest (NR25, NR4), the charged total with launch failures and reports (NR11), one comparison per run with later launches left out (NR25, NR15), the extract's contents and tests (NR15, NR25), the response to a credential hit (NR23, NR21), and each Minor and Low. Round 4: staff engineer and test lenses on the round-3 edits, at the owner's choice.

## Round 4 (delta, 2026-12-21)

**Target:** the plan at `f049fa0a`, against `67ea3be5`. Lenses: staff engineer and test, at the owner's choice. Runtime=claude, briefed by path. `repo-state-check` compare exit 1, naming only the plan file: the snapshot was taken after my round-4 edits to it, and the reviewers changed nothing.

**Round-3 closure.** Both lenses confirmed rows 46, 47, 49, 50, 52 and 53 closed; row 48 closed in substance, and row 51 closed for contents and tests.

**New findings.** No Blocker.

- **Major: the sets-file digest cannot be rebuilt from the named inputs** (test T1, staff m2). LS11 also hashes the prompt text, the forwarded set, the model, sampling, the declared count and constants (`steering-rules.md:123-135`); the store holds no prompt text or forwarded set, and no fixture tests the refusal.
- **Major: the confined reader cannot apply LS28** (staff). The extract held no sets or condition.
- **Major: the credential search lost its anchor** (staff). Any assignment, including the lead session's own keychain-read command, would hit, and every hit forces a rotation.
- Minors and Nits: a named mutation for each fixture that expects no difference; the unserved-name fixture as an emission with no journal entry; the refused-forbidden fixture's recorded outcome; extract tests for system events, journal refusal kinds and dropped prose; the reader's limit on upstream rows; an output-privacy fixture; fixtures for report-only runs; a packet test; recovery passes selected by `recovered`; a killed run that writes neither record nor report; NR4's sentence on a prompt's sets against NKD10; LS9's field list in the defect rule; message ordinal and emission order in the extract; the Success Criteria's run wording; NF1's steps.

**Verification.** LS11's keys read at `steering-rules.md:123-135`; the plan's own NR15 and NR23 text; the script's `--since` selection at lines 1302-1304. All accepted.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 54 | Sets-file digest cannot be rebuilt | test T1, staff m2 | accept: LS11 keys | fixed in round 4 (NR4, NR25) |
| 55 | Confined reader has no sets | staff | accept | fixed in round 4 (NR15, NR25) |
| 56 | Credential search unanchored | staff | accept | fixed in round 4 (NR23) |
| 57 | Fixture mutations, wording and missing tests | test T2-T9, staff m3, m4, m6 | accept | fixed in round 4 (NR25, NF1, Success Criteria) |
| 58 | Killed run in the charged total | staff m5 | accept | fixed in round 4 (NR11) |
| 59 | NR4 sets sentence, LS9 field list, extract ordinals | staff m1, m7, n2 | accept | fixed in round 4 (NR4, NR21, NR15) |

**Round 4 outcome and gate close.** Every round-4 finding was a wording or test-list fix within decisions already made, so the owner's choice of a staff-and-test check closes the gate here with no further round. No Blocker, Critical, High or Major remains open. Residuals the owner accepted: NKD18 (same-user keychain reads) and NKD19 (agy could read private files during its one review). Before the credential searches first run, the security lens's ground is covered by the anchored pattern in NR23; a security re-check of that one row is recommended at the build gate for NR25's pull request.
