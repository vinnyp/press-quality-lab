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
