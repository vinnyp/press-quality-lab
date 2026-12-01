# Peer-review gate — collection-1-1-release-gate (2026-11-29)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-architecture-reviewer, peer-security-reviewer, peer-standards-reviewer, agent-quality-lab:peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Design round:** none.

**Document:** `docs/plans/2026-11-29-1703-feat-collection-1-1-release-gate-plan.md`, reviewed at commit 4529343. It had already been through one document-review round (coherence, feasibility, scope, product, security and adversarial lenses, with a GPT cross-model pass), whose fixes were in that commit.

**Tier rationale.**
- **Standing set (requirements tier):** product manager, staff engineer, and the test lens retargeted to "can each row become an objective acceptance test, and does every verification obligation have an injection path?".
- **Architecture:** the plan crosses the judge/collector split, the confinement gate, the stored record and baseline, and a list built into the binary.
- **Security (Tier 2):** untrusted subject programs run under `sandbox-exec`, the gate now admits releases nobody reviewed, and anyone's evidence log can promote a release.
- **Standards:** the result becomes a sealed public specification version plus a versioned list format that contributors follow.
- **Measurement methodology (required):** the change alters what decides whether a check is measured at all, and what a named or flagged result claims. This persona belongs to another plugin, so it ran only on the Claude route.
- **Not run:** privacy (no personal data beyond the log-hygiene point security raised), interface (no `writing-agent-prds` document), and the plan reviewer, which the tier reference makes mandatory only before the caller declares lock.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude
- peer-architecture-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude; also agy (gemini-4-argon-high), rc 0, body 16,015 bytes
- peer-standards-reviewer: runtime=claude; also agy (gemini-4-argon-high), rc 0, body 36,893 bytes
- agent-quality-lab:peer-experiment-reviewer: runtime=claude (outside peer-reviewer-agents, so no cross-model route)

Each brief named the document and its sources by path, and carried the dispatch preamble. The repository-state check after the reviews found only the two files the author changed afterwards: this log and the plan.

## Round 1 (head 4529343)

### Verdicts

| Lens | Verdict |
|---|---|
| product manager | sound after fixing 5 Majors; no Blocker |
| staff engineer | 2 Blockers, 3 Majors |
| test | 1 Blocker, 6 Majors |
| architecture | 4 Majors |
| security | no Critical or High; 4 Medium |
| standards | 1 Blocker, 8 Majors |
| measurement | 5 Majors; no Blocker |
| security, Gemini | 4 findings rated Major |
| standards, Gemini | 2 Blockers, 4 Majors |

The lenses agreed on most of the substance. The table merges findings that one fix resolves, and names every lens that raised each one.

### Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | "The self-test or a control fails" (VR2) reads two ways. Read broadly, it makes a known-fast overrun, a changed private copy or an unmoved read calibration end the whole grade, which 1.0 never does | standards (Blocker), staff (Blocker), test, product manager, standards Gemini (Blocker), security Gemini | Confirmed. QO1 has three grade-wide conditions (`collection-rules.md:135-138`), and QO4 limits a known-fast overrun to timed-out checks. Sealed `case-073` forces `known_fast: over` | Fixed. VR1 names the self-test and census; every other control keeps its 1.0 outcome. VAE4 pins `case-073` |
| 2 | "The published confinement suite" is never defined, so what "named" certifies can drift, and CI has nothing to check a log against | staff (Blocker), architecture, measurement, product manager, standards | Confirmed: no such suite exists, and the spike suite was removed | Fixed. VR23 freezes a manifest with each QH9 program and its necessity, the clean programs, the read calibration, the census under both profiles and the real-verifier cases, at 25 of 25. VR20 records the manifest digest |
| 3 | The examples never catch a standing recomputed after a promotion, which VKD7 exists to prevent. VAE4 asserted on a stored record nothing reads back | test (Blocker) | Confirmed: `internal/store` exposes only `ReadBaseline` and `ParseBaseline` | Fixed. VAE5 promotes 27.4 after a flagged anchor and checks the comparison and a later anchor |
| 4 | The corpus has nowhere to assert a standing: QE19 compares only the judge input and exit code, and the case format's `judge_expect` holds only those | test, architecture, standards, staff, standards Gemini (Blocker) | Confirmed against `case.schema.json` | Fixed. VR31 extends QE19 and the case format, and VR32 gives the scripted host raw system facts |
| 5 | VR18's rule ("only the new entry and its log change after the tested commit") fails whenever `main` moves, because the ruleset requires an up-to-date branch | product manager, staff, architecture, security, standards | Confirmed: engine plan §5 phase 0.4 | Fixed. VR26 uses AGENTS.md's form: every later commit leaves the manifest's tested paths unchanged. VAE16 |
| 6 | A real 27.2 log could be attached to an entry claiming 27.4, since the log need not record its host | security Gemini | Confirmed: no row tied the log's host facts to the entry | Fixed. VR25's log records version, build, architecture, commit and digests; VR27 compares them and refuses a reused log digest. VAE15 |
| 7 | A withdrawal "lands the same way" as a promotion, so it would need a passing log that cannot exist | security Gemini, standards, test | Confirmed | Fixed. VR24 takes a withdrawal with no log; VR27 refuses one naming no active promotion. VAE17 |
| 8 | Which digests CI compares is unnamed, which leaves a stale-profile hole | standards, security, test | Confirmed | Fixed. VR27 names each comparison, including the entry against the head's rendered profiles |
| 9 | "A pull request that changes anything else is not a promotion" defines a class but refuses nothing, and append-only is enforced nowhere | security, architecture | Confirmed | Fixed. VR24 triggers on paths, and any change to the list or logs must be exactly one append, checked against the base's bytes. VAE14 |
| 10 | A contributor's log can carry a home path, user name or host name into the public repository | security, product manager, security Gemini | Confirmed: `kern.hostname` is readable, and `scan.sh` does not catch host names | Fixed. VR25 makes the log free of them by construction, and VR27 refuses one that has them |
| 11 | The census can fail open on a query error, an unreached entry or a renamed operation. One process querying many names stops at the first kill, and the subject and computation profiles expect different answers | security, measurement, security Gemini, standards Gemini | Confirmed: spike record line 143 | Fixed. VR4 runs one query per process under both profiles, and passes only on a definite answer for every entry. VR6 records unknown names. VAE11, VAE12 |
| 12 | VKD8's spike has no pass bar | measurement, staff, standards | Confirmed | Fixed. VR5 sets the bar before the spike runs: identical answers in 25 of 25, and a stated time limit. The published suite runs the census either way |
| 13 | A withdrawal never reaches a "named" stored earlier, so a false promotion's labels last for ever | measurement, architecture | Confirmed: it follows from VKD7 | Fixed, keeping VKD7. VR8 and VR9 store the matched promotion, and VR12 notes a withdrawal when a stored "named" is read. VAE6. VKD12's wording now says a withdrawal acts forward |
| 14 | "Every rendered variant" can be read as fixed or per invocation, and no case forces a release that rejects only the computation variant | test, standards, staff | Confirmed: QT4's `confinement` is one value | Fixed. VR1 and VR2 name the subject and computation variants, checked before any check runs; per-invocation variants stay under QH6. VR32 gives each variant's result. VAE3 |
| 15 | Nothing covers a system that is not macOS once QH1 goes | product manager, staff | Confirmed: QH1 is 1.0's only such clause | Fixed. VR7 and VR16; VAE13 |
| 16 | VR11's cause list lacks actions, mixes in a confined kill (QO3), misses an absent `sandbox-exec` and an unsupported architecture, and needs an order | product manager, standards, staff, measurement, standards Gemini | Confirmed | Fixed. VR16 gives a first-match list with an action for each cause; VR17 covers a confined kill on a flagged release |
| 17 | Exit 71's next action told the reader to leave its own sandbox | security | Accepted: agents read next actions | Fixed. VR16 addresses the person running `pql` |
| 18 | Matching is undefined: string or numeric, and whether entries proven under one profile name a release under another | standards, test, product manager, measurement | Confirmed. Today's code compares exactly (`internal/observe/derivations.go:4`) | Fixed. VR19 compares `kern.osproductversion` byte for byte and requires the entry's profile digests to equal the binary's. VKD11's headline now reads "the macOS version, not the build or architecture". Its decision, over matching the build, is unchanged. VAE7 |
| 19 | A test-only list could reach the released build, letting a user make any release named | test, security, standards | Accepted | Fixed. VR21 limits the corpus list to the `scripted` build and refuses a substitute. VAE18 |
| 20 | Where a baseline entry's standing lives, and which entries take the new standing on an anchor | architecture, staff, standards Gemini | Confirmed: the judge's entry shape forbids extra fields, and N7 carries entries forward | Fixed. VR9 keeps the standing beside the judge's entry, keyed by check id, and takes the anchor's standing only for in-scope Held or Failed results |
| 21 | Which runs show which standing, and the flagged sentence is false when the gate failed | standards Gemini, measurement, product manager, security | Confirmed | Fixed. VR11 covers grades, comparisons and anchors. VR13 fixes the sentence for each case: what neither standing witnesses, how to promote, and the gate-failed text |
| 22 | QE1 as inherited makes every list addition a specification change, and the list has no version string | standards | Confirmed: QE1 line 8 | Fixed. VR18 makes entries data with their own format version, and VR30 updates QE1 |
| 23 | The `--json` channel is only "documented", not normative | standards | Accepted | Fixed. VR14 requires 1.1 to name it normatively, on every run, including a rejected one |
| 24 | The seed 27.2 entry has no evidence log that meets the entry format | staff, standards | Confirmed | Fixed. VR22 runs the published suite on 27.2 before sealing, under the same CI check |
| 25 | "One `pql` release" names a process that does not exist | staff, product manager | Confirmed: the only install is `go install` from a checkout | Fixed. VR28 defines it as a merge to `main` and a rebuild, and covers the README update |
| 26 | The Problem Frame claimed naming adds the refusals only the profile's text shows; nothing witnesses those on any release | measurement | Confirmed: `confinement.md:301` | Fixed. The Problem Frame now says what naming adds and what neither standing witnesses |
| 27 | VR3 cannot be falsified as written | standards, test, security, architecture | Accepted | Fixed. VR3 now says 1.1 applies 1.0's profile text, self-test programs and control decisions unchanged, and adds only the census |
| 28 | The flagged path is never exercised on real hardware, and the anchor fixture is hand-written | measurement, test | Accepted | Fixed. VR33 runs a test build whose list leaves out 27.2, and derives the fixture from the Linux tests' output |
| 29 | Minor items | various | Accepted | Fixed: an empty baseline is not named (VR10); an unreadable version gives flagged (VR8); a confined kill on a flagged release (VR17); free text is never generated into code (VR20); a time limit for promotion runs is noted under Dependencies |
| 30 | Wrong line references (`confinement.md:304`, QT1 and QT4 lines), VKD9's order, and a `/tmp` source path | product manager, standards, staff, measurement | Confirmed | Fixed |
| 31 | VR19's full CI validator should not block the seal | product manager (Minor) | Rejected. VR22 needs it to validate the seed entry, and VR27's checks are structural | No change |
| 32 | The cut-over from 1.0, and whether CI keeps the 1.0 corpus | staff | Accepted as a planning question | Deferred to Planning (Outstanding Questions) |

No owner-settled decision was reopened. Two decisions changed wording only:
- VKD11's headline now says what it matched against.
- VKD12 now says a withdrawal acts forward, which the measurement and architecture lenses showed it already did.

## Round 2 (delta, head 9b5bfc2)

**Runtime:** the same seven lenses, all on the Claude route, each briefed with round 1's log and asked to confirm its own findings and report new Blockers or Majors. The repository-state check found the tree unchanged afterwards. The test lens briefly edited the plan to prove the citation check fires, then restored it byte for byte; the check confirms this.

**Verdicts:** no Blocker. Every round-1 finding a lens raised was confirmed resolved, except row 18's two clauses, which round 2's row 38 completes. Every lens raised new Majors in what the revision added. Requirements were renumbered again in the fix (VR1 to VR36, VAE1 to VAE20).

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 33 | A promotion pull request can change tested code at or before its tested commit and still pass, because VR26 compared only later commits. CI also runs the pull request's own validator | security, architecture, standards, test, staff | Confirmed: `.github/workflows/ci.yml` runs on `pull_request`, so the head's code runs | Fixed. VR25: such a pull request changes nothing else against its base. VR27: the tested paths at the tested commit equal the base's. VR28: the validator runs from the base revision. VAE16 |
| 34 | The census cannot tell "unknown" from a query error. The spike's catalog mode skips every negative return | measurement, standards, test, staff | Confirmed: `files.h:19` at 490d650 | Fixed. VR4 gives a closed answer set decided from the raw result. VR6 makes the spike show a distinct signal, and fails closed (unknown counts as an error) if none exists. VR7 bounds unknown answers. VR34 injects raw results. VAE13 |
| 35 | The census counts any kill as a refusal, and its rule fails in one direction only | security, measurement, test | Accepted | Fixed. VR4 counts a kill only when QH21 attributes it after a readiness marker. VR5 is two-sided, and fails on an unknown for an operation the profile names. VR24 adds a census necessity case. VR6's bar requires every expected answer |
| 36 | Real-verifier cases cannot carry a sealed standing while they run against the live list, and QE19's QH1 sentence has no replacement | architecture, standards, staff | Confirmed: `CASES.md:7`, `collection-contract.md:239` | Fixed. VR33 runs them in a `scripted` build with the real verifier against the corpus list, and counts them on any host where the gate passes. VR32 lists every 1.0 clause that names QH1 |
| 37 | The corpus list has no home and no required entries, so a recomputed standing, a dropped digest check or a mishandled withdrawal passes every example | standards, test | Accepted | Fixed. VR34 seals it as a file in 1.1's folder, with the entries that expose each of those bugs, and leaves 27.2 out. VAE5, VAE8, VAE9 |
| 38 | The profile digests have no fixed object, since the rendered text varies per subject | product manager, measurement, standards, architecture | Confirmed: QT5 already defines it (`collection-contract.md:278`) | Fixed. VR20 matches against 1.1's stated digests as QT5 defines them, plus an accepted manifest digest |
| 39 | Under its own rules the list can be neither created nor changed in format | architecture, standards, product manager | Confirmed | Fixed. VR19: the file starts empty in 1.1's pull request, and a format change is a new specification version with a new file |
| 40 | Nothing says which promotion a record stores when several match | standards, staff | Accepted | Fixed. VR9 stores every active match in list order, and VR13 notes only when all are withdrawn or missing. VAE8 |
| 41 | Conformance compares only the record, not the baseline's standing, the withdrawal note or the `--json` channel | test | Accepted | Fixed. VR33 |
| 42 | No promotion guide stands behind the scorecard's pointer, and nothing says who writes the entry | product manager | Accepted | Fixed. VR30 adds the guide, covering failing runs and the grounds for a withdrawal. VR26: the suite writes the entry |
| 43 | Log fields can carry a host name that CI cannot detect, and no result value says "not evaluated" | test, security, staff, measurement | Accepted | Fixed. VR26: every field has a closed form, with no free text or output, and a size bound. VR24: passed, failed or not evaluated, and only 25 of 25 passes count |
| 44 | Minor items | various | Accepted | Fixed. An empty baseline reads "no entries" (VR11). The rejected-run channel (VR15). A confined kill on a named release (VR17). The architecture condition (VR2). `--named-list` is parsed and rejected with exit 2 (VR22). An unparseable list stops `pql` from starting (VR22). Free text is printable and shown only as quoted data (VR21). The named sentence is as candid as the flagged one, and stale binaries are told to rebuild (VR14). The suite's tested paths (VR24). A terms section (VR32). Every 1.0 case carried forward (VR33). VAE3's observable outcome |

## Round 3 (delta, head 1ebd58a)

**Runtime:** the same seven lenses on the Claude route, briefed with rows 33 to 44. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. Every round-2 finding was confirmed resolved, except that row 33's workflow half and part of row 37 remained open. The product manager lens raised Minors only. The security lens raised one High, which architecture, staff and test raised as a Major. The owner ruled on one new decision (VKD13). No requirement was renumbered; two examples were added (VAE21, VAE22).

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 45 | Under `pull_request` the workflow file comes from the head, so a promotion pull request can rewrite its own required check | security (High), architecture, staff, test | Confirmed: `.github/workflows/ci.yml:2-3`; no CODEOWNERS file | Fixed. VR28: the check's definition and every program it runs come from the base revision. VR30: the maintainer confirms the files changed. VAE21 |
| 46 | The census pass rule reads two ways for an unknown answer on an operation the profile does not name | security, standards, measurement, test | Confirmed: VR5's second clause against VR7 and VAE14 | Fixed. VR4 gives each entry an accepted-answer set per profile, and VR5 checks membership and VR7's bound. VAE14 depends on VR6's outcome |
| 47 | Real-verifier cases cannot fix their host facts, and X or Y could be a real release | architecture, standards, test, staff, measurement | Confirmed: `case-069` has `"host": null` | Fixed. VR33 compares host facts with the machine's own values, and reports not evaluated where the gate fails. VR34: X, Y, Z and W are strings no macOS release reports |
| 48 | The corpus could not catch a dropped digest check, a prefix match, or a dropped second match, and no corpus case can tell VR10's update rule from its mutations | test, standards | Confirmed | Fixed. VR34 adds Z, W and two active promotions of X, and requires a failing case for every clause of VR20 and VR10. VR33 compares matched promotions. VR35's fixture now separates in-scope from carried entries. VAE5, VAE7, VAE8, VAE9 |
| 49 | A run with uncommitted edits under a tested path can name a clean commit | measurement, staff | Accepted | Fixed. VR26 records the working-tree check and makes every result not evaluated when it fails. VAE22 |
| 50 | A named release's backing run goes stale as later commits change tested code | measurement, architecture | Owner decision | The owner chose to disclose the tested commit and not re-flag (VKD13). VR14 names the commit |
| 51 | Tested paths fail open when files move, and the manifest digest reads as a set | staff, standards | Accepted | Fixed. VR24: tested paths are directory subtrees, including the runner, writers, catalog and module files, and excluding the list and logs. VR27: an absent path fails, and the tested commit must be on `main`. VR20: one manifest digest |
| 52 | A rejected run's `--json` document has no single expected value, and the scripted host has no fact for "not macOS" or an unreadable version | test, staff | Accepted | Fixed. VR15 fixes where host facts are read. VR34 adds the system kind and an unreadable version |
| 53 | Minor items | various | Accepted | Fixed. The list's bootstrap exemption and line format (VR19). The seal order and an unchanged seal (VR23). Logs are never changed (VR25). The list's format version in the identity (VR9, VR13). Necessity cases fail for the seeded reason (VR24). The QH1 clauses and terms (VR32). Carried 1.0 hosts (VR33). The AGENTS.md amendment (VR27). Where the list lives (VR14) |

## Round 4 (delta, head c9f36c0)

**Runtime:** six lenses on the Claude route: staff, test, architecture, security, standards and measurement. The product manager lens raised only Minors in round 3 and did not rerun. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker, Critical or High. Every round-3 finding was confirmed resolved. Architecture, measurement and security found no Major. Security's two Mediums concern the mechanism behind VR28. Staff, test and standards each raised Majors. No requirement was renumbered.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 54 | The suite's 25-of-25 bar depends on machine speed, and no row states the budget scale the spike needed | staff | Confirmed: spike record lines 19 and 192 | Fixed. VR24 states the accepted scales and that a scale stretches only the engine's own budgets. VR26 logs the scale, VR28 refuses an unaccepted one, and VR30 says when to raise it |
| 55 | VAE21 passes under the mutation it targets, and nothing says how to show which revision supplied the check | test, security, architecture | Accepted | Fixed. VAE21's fixture makes the validator accept everything and adds a passing job with the required check's name, and the pull request cannot merge. Its evidence is a structural workflow test plus one demonstration pull request. VR28: a read-only token, no secrets, and no head-defined check can satisfy it |
| 56 | The validator's refusals have no rule requiring a failing case for each clause, and neither has VR27's "on `main`" clause | test | Accepted | Fixed. VR34 extends the single-clause rule to every refusal of VR25, VR27 and VR28, and to VR11 and VR13, tested over base and head trees built in a temporary repository |
| 57 | VR11's mixed branch has no example that can catch its mutation | test | Confirmed: VAE10 anchored on 27.2, which is flagged | Fixed. VAE10 anchors on X, which is named. VR34 covers VR11's four branches |
| 58 | The profile digest is now a match key, yet its bytes are not pinned, and later versions could carry promotions forward silently | standards | Confirmed: QT5 (`collection-contract.md:278`) leaves per-instance lines undefined | Fixed. VR20 defines the digested bytes exactly, with values and a worked derivation. VR19: every later version states whether promotions carry forward, and without that statement none do |
| 59 | Between merge and seal, "1.1" names a text that can still change | standards | Accepted, following judge 1.0's `1.0-draft` precedent | Fixed. VR23: the engine reports `1.1-draft` until the seal, and nothing normative changes between merge and seal |
| 60 | Minor items | various | Accepted | Fixed. VR4's single-answer wording. Untracked and ignored files count (VR26, VAE22). The named sentence says what CI checked and names each tested commit beside the binary's own (VR9, VR14). Z splits into a subject-only and a computation-only digest difference. Corpus releases contain a non-numeric character. LF line ends (VR19). Exit 70 for an unparseable list (VR22). QE16 and QT1 are rewritten. More terms (VR32). Host facts are read independently of the engine (VR33). VR30 covers re-appending after a conflict |

## Round 5 (delta, head 9ea823e)

**Runtime:** staff, test and standards on the Claude route; the other lenses had nothing open. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. Every round-4 finding was confirmed resolved except row 59. The Majors left all came from clauses round 4 added.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 61 | The freeze between merge and seal read two ways, and `1.1-draft` broke the version-string form with no rule for reading draft-era files | standards, staff, test | Confirmed: `collection-contract.md:10`; `record.schema.json:29-30` pins `spec_version` | Fixed by removing the draft string. VR23 freezes the folder from the merge, so the seal adds only its digest file, `1.1` names one text, and records written before the seal are 1.1 records. Row 59's `1.1-draft` is withdrawn |
| 62 | "Without that statement, none carry forward" could not be applied, because entries do not record their specification version | standards | Accepted | Fixed. VR21: each entry records its version. VR20 matches only 1.1, or a version 1.1 says carries forward. VR28 refuses a version other than the base's. VR34 adds a release V under another version |
| 63 | The binary's own commit cannot appear in a sealed expected document | staff, test | Confirmed: `check.sh` builds `bin/pql` in the checkout | Fixed. VR34's scripted host supplies the binary's commit as a raw fact, so expected documents hold a fixed value, and the known and unknown cases are both injectable |
| 64 | "A scale stretches only the engine's own budgets" could not be tested without a list of budgets | test | Confirmed: spike record line 19 | Fixed. VR24 lists every budget as scaled or fixed. VR34 tests the table at the largest accepted scale |
| 65 | The working-tree check missed ignored files, and a root `go.work` or `vendor/` could change the build outside every tested path | test | Accepted: the repository ignores a root `go.work` | Fixed. VR24 builds the suite with workspace and vendor resolution off. VAE22 adds an ignored file and a root `go.work` or `vendor/`. VR34 covers VR26 |
| 66 | Whether GitHub can guarantee that no head-defined check satisfies the required one is unverified | staff, test | Unverified: it needs a live pull request | VR28 names VAE21's demonstration as the test, and VR30's maintainer check as the control if the host cannot guarantee it |
| 67 | Nothing tests that the released build embeds the committed list | test (also architecture, round 4) | Accepted | Fixed. VR35 adds a Linux test that the released build's list identity equals the committed file's SHA-256 |

## Round 6 (delta, head afc134a)

**Runtime:** staff, test and standards on the Claude route. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. Rows 61, 62, 64, 66 and 67 were confirmed resolved. Rows 63 and 65 were half-resolved. Three new Majors came from round 5's text, and each was raised by at least two lenses.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 68 | Freezing at the merge but sealing after the first real 27.2 run leaves no path if that run fails, and nothing enforces the freeze before the digest file exists | standards, staff | Confirmed: `check.sh` verifies a folder only through its digest file | Fixed. VR23: the owner ratifies before the merge, and the merge adds the digest file, so 1.1 is sealed at the merge. The pull request carries a full 27.2 suite run as its macOS evidence. If the promotion afterwards cannot pass, 1.1 stays sealed with no entry and the fix is a new version. The Goal Capsule and VR31 are updated |
| 69 | "The commit the binary was built from (or unknown)" has no rule for a dirty build, and the real derivation is never tested | standards, test | Confirmed: nothing reads build information today | Fixed. VR9 defines the rule (the revision when the build records an unmodified tree, otherwise unknown). VR33 has the case runner apply it. VR35 adds a Linux test building from clean and dirty temporary repositories |
| 70 | VAE22's root `go.work` or `vendor/` clause follows from no requirement, and making those files tested paths breaks VR27 | staff, test | Confirmed: `.gitignore` ignores `go.work` | Fixed. VR26 adds a presence check for `go.work`, `go.work.sum` and `vendor/` at the module root, separate from the tested paths, and records the Go toolchain. VR28 refuses an unpinned toolchain. VR34 covers each of VR26's checks |

## Round 7 (delta, head 25d3b70)

**Runtime:** staff, test and standards on the Claude route. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. Rows 68, 69 and 70 were confirmed resolved. All three lenses raised the same two new Majors, both from round 6's text.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 71 | VR23's pre-merge evidence must meet refusals defined against a base that has no validator, no tested paths and no 1.1, and nothing names who checks it | standards, staff, test | Confirmed: VR19 exempts 1.1's own pull request from VR25 and VR28 | Fixed. VR23: the owner runs the head's validator with the head taken as the base, applying every VR28 refusal except VR25's and VR27's, and records the command and result. The entry is not appended. The 27.2 promotion then runs its own suite at a commit on `main`, since a squash merge leaves the pre-merge head off `main`. VR19 points to VR23 |
| 72 | "The pinned toolchain" names no pin. `go.mod` says 1.27.3, while `gate.sh` and CI say 1.27.4 | standards, staff, test | Confirmed: `go.mod:3`, `gate.sh:16` | Fixed. VR28: the pin is the base revision's `gate.sh` `PINNED_GO`, and 1.1 states no toolchain value. VR24 makes `gate.sh` a tested path and has the suite set `GOFLAGS`, `GOEXPERIMENT` and `CGO_ENABLED` itself. VR30 names the toolchain as a prerequisite. VR34 injects the toolchain value and covers VR24's build settings |

## Round 8 (delta, head 0104682)

**Runtime:** staff, test and standards on the Claude route. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. Rows 71 and 72 were confirmed resolved. Round 7's text produced three new Majors.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 73 | The pre-seal validator run was a separate, untested mode that skipped all of VR27, including the check that every manifest path exists | test, staff | Confirmed: VR26's comparison treats a path missing from both trees as equal | Fixed. VR23 runs the head's unmodified validator over a temporary repository whose base is the head and whose head adds the entry and its log, with every refusal of VR25, VR27 and VR28 applied. That is the construction VR34's tests already use. The log is attached to the pull request, not committed |
| 74 | Putting the pin in `gate.sh` tied a sealed rule to a general script with no extraction rule, and made every lint bump invalidate open promotions | standards | Confirmed: `gate.sh` changed in 6 of 48 commits, and carries other tool pins | Fixed. The pin is `go.mod`'s `toolchain` directive, which 1.1's pull request adds. `gate.sh` is no longer a tested path. VR28 compares byte for byte, and a base without the directive refuses every promotion |
| 75 | The environment rule left out `GOTOOLCHAIN` and `GOENV`, and the recorded toolchain was not tied to the binaries that ran | standards | Accepted | Fixed. VR24 sets `GOTOOLCHAIN=local` and `GOENV=off` and inherits no other `GO` variable. VR26 records the Go version from each built binary's build information. VR32 defines "the base's" specification version |

## Round 9 (delta, head a905a1b)

**Runtime:** staff, test and standards on the Claude route. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. Rows 73, 74 and 75 were confirmed resolved. Round 9 raised five new Majors, all in the build-provenance and bootstrap mechanisms rounds 6 to 8 had written into the requirements:
- `go.mod`'s `toolchain` line is rewritten or deleted by the `go` command, and "byte for byte the directive" reads two ways (staff, standards);
- "sealed" and "newest" were undefined (standards);
- how VR23's temporary repository is built decides whether the tested commit exists in it (standards);
- the suite runner's own build inherits the caller's environment (standards, test);
- the Go version is the only check made against each binary, so other leaked build settings pass (test).

**Owner decision (2026-11-29):** each round's exact wording had surfaced new gaps in that wording. The owner directed that these mechanisms be lifted into requirement-level obligations that 1.1 must meet, followed by one confirming round. 1.1's own text gets a standards review and a review by a different model before it is sealed (VR31), and that is where the mechanism is reviewed.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 76 | Round 9's five mechanism Majors (above) | staff, standards, test | Confirmed against `go.mod`, the Go toolchain documentation and today's darwin evidence builds | Lifted to obligations. VR24: only the tested paths at the tested commit decide what the suite builds and runs, the runner included; 1.1 defines how, and names one pin the gate keeps equal to gate and CI. VR26: provenance for every binary, the runner included, enough to show it came from the tested commit with the pinned toolchain and the suite's settings, or every result is not evaluated. VR28 refuses provenance that does not match. VR23: 1.1 defines how the pre-seal run is built so the tested commit counts as on `main`. VR32 defines "sealed" and "newest". VR27: "the base or one of its ancestors". An Outstanding Question carries rows 63 to 76 into 1.1's drafting as inputs |

## Round 10 (confirming, head ff1de76)

**Runtime:** staff, test and standards on the Claude route, briefed to judge the plan as a requirements document and not to raise a mechanism that 1.1 is now obliged to define. The repository-state check found the tree unchanged.

**Verdicts:** no Blocker. All three lenses confirmed that row 76 carries the five round-9 issues as clear obligations. Their Majors are regressions the lift introduced.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 77 | The lift removed VR26's root-file outcome, so VAE22's `go.work`/`vendor/` clause again followed from no requirement (row 70 reopened) | staff, test, standards | Confirmed: `git diff a905a1b ff1de76` | Fixed by keeping row 70's fail-closed outcome. VR26: a `go.work`, `go.work.sum` or `vendor/` at the module root makes every result not evaluated |
| 78 | VR34 lost its test duty for VR24's build-environment and pin-equality rules, and for VR26's working-tree check | test, standards | Confirmed: the a905a1b text carried "VR24's build settings" | Fixed. VR34 names each of them, with an objective form for the environment rule |
| 79 | "Nothing in the caller's environment may change a build" cannot be met: the installed toolchain and the module and build caches must be trusted | standards | Accepted. VR28 already concedes a consistently faked log cannot be detected | Fixed. VR24: 1.1 names the trusted inputs and states that the provenance check does not detect their alteration. "The gate" now reads "a gate check … `gate.sh` and CI", so it does not collide with VR32's defined term |

**Final check (head e4d0dfe):** the three round-10 reviewers confirmed rows 77 to 79 resolved and found no new Blocker or Major in the changed sentences.

## Gate result

**Passed at e4d0dfe.** No Blocker, Critical, Major or High finding is open. Two items remain, and both are carried forward:
- Whether GitHub can stop a check defined by the head from satisfying the required check (VR28) is unverified. VAE21's demonstration pull request is its test, and VR30's maintainer check is the stated control if the host cannot guarantee it.
- Rows 63 to 76 go into 1.1's drafting as inputs (Outstanding Questions). 1.1's own text gets a standards review and a review by a different model before it is sealed (VR31).

The plan's different-model coverage was a GPT pass in the earlier document review and Gemini's security and standards lenses in round 1.
