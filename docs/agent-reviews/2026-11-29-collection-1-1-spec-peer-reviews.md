# Peer-review gate — collection-1-1-spec (2026-11-29)

**Mode:** design. **Reviewers:** peer-standards-reviewer, peer-staff-software-engineer-reviewer, peer-security-reviewer, peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Design round:** Round 1 (design).

**Per-lens runtime:**

- peer-standards-reviewer: runtime=claude, plus a different-model pass on agy (Gemini)
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude
- peer-experiment-reviewer: runtime=claude

Each round below records its findings and how each was verified and resolved.

## Round 1 (design)

**Reviewed:** the collection 1.1 draft at c8d26ab to 5cf0a27: `release-gate.md`, the 1.1 rewrites of `confinement.md`, `collection-rules.md`, `collection-contract.md` and `CASES.md`, the schemas, the catalog, the draft manifest and the corpus list, against the plan's requirements and the sealed 1.0 folder.

**Lenses:** standards (Claude), staff engineer (Claude), security (Claude), measurement (Claude, agent-quality-lab's experiment reviewer), and a different-model standards pass on Gemini through agy. The measurement lens runs because the gate and the census decide whether a grade measures and whether a release is named. Security runs because the promotion check reads untrusted pull requests under `pull_request_target`.

**Owner decisions this round (2026-11-29):** the census accepts no `unknown` answer (chosen over a tightened bound of 16); if the host cannot keep a head-defined check from satisfying the required one, the maintainer runs the base revision's validator against the exact head before merging (chosen over a repair exception to append-only, and over both).

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 1 | QR2, QR11 and the Variant term cite QT5's recording digests, which QR18 says are not the promotion digests | standards (Blocker), security, measurement, staff | Confirmed: three different digest pairs reproduce from the three definitions | Fixed: all cite QR18 |
| 2 | The suite never defines when one run of a test passes, so a skipped or missing test can count | measurement (Blocker) | Confirmed: tree has environment-dependent skips | Fixed: QR9 run and result rules from `go test -json` events |
| 3 | The unknown signal rests on a control that never errored, and 16 unknowns could hide allowed operations | measurement | Confirmed: spike record says so | Owner decision: no unknown answer is accepted (QH31) |
| 4 | The evidence log's "closed form" is not closed: free test ids, roles and names can publish arbitrary text permanently | security | Confirmed against the schema | Fixed: ids, roles and names come from the manifest and catalog, once each, in order |
| 5 | Python's `$` matches before a trailing newline, Go's does not, so one list line can pass CI and stop every rebuilt pql | security | Confirmed: `re.search` behaviour | Fixed: whole-string pattern semantics and no CR/LF in strings (QR6), byte range for the reason |
| 6 | The tree check can be fooled by git configuration and index flags | security | Confirmed in a scratch repo by the reviewer | Fixed: hash files against `git ls-tree`, isolate git config, refuse skip-worktree and assume-unchanged |
| 7 | `uv` resolves Python dependencies from the network during the suite | security, staff | Confirmed: the spike shows `uv run` without `--offline` | Fixed: offline, hash-locked `scripts/suite-requirements.txt`, digest in the log |
| 8 | The workflow hardening is incomplete for `pull_request_target` | security | Accepted | Fixed: QR14 lists no event interpolation, no cache, no persisted credentials, pinned actions, mode and size checks, argument lists |
| 9 | Fallback control cannot catch a malformed line | security, staff | Confirmed | Owner decision: the maintainer runs the base validator (QR14) |
| 10 | The kit's cases, schemas, subjects and recordings are read by suite tests but are not tested paths | staff | Confirmed: `real_evidence_darwin_test.go` reads `cases/` | Fixed: added to the tested paths |
| 11 | The suite could digest constants rather than what the engine renders | security, staff | Accepted | Fixed: the runner renders its own template and compares (QR10) |
| 12 | `cause: null` claims the gate passed on runs rejected before it | standards, staff | Confirmed on the pre-check derivation cases | Fixed: `not_run`; the engine's order is stated (QE23) |
| 13 | The census is said to be added to every grade in the frozen note | standards | Confirmed | Fixed |
| 14 | The seal pull request breaks QR13 and QR14 as written, and untouched pull requests are not said to pass | standards | Confirmed: VR19's carve-out was not carried | Fixed: QR13's applicability |
| 15 | No conformance class for the suite runner and the validator | standards | Accepted | Fixed: three classes named; validator fixtures under `promotions/` |
| 16 | The manifest and catalog have no schemas; tag sets and roles missing; result and run count can disagree | standards, staff, measurement | Confirmed | Fixed: two schemas, roles and tag sets, a oneOf tying result to count |
| 17 | Where build and architecture are read from is undefined | standards, staff | Confirmed | Fixed: `kern.osversion`, `hw.machine`; QH9 keys on `arch` |
| 18 | The scorecard's sentences do not cover every standing and gate outcome | standards, staff | Confirmed | Fixed: QE22's table |
| 19 | "Cannot be parsed" is open-ended | standards | Confirmed | Fixed: QR6 lists every failure, schema included |
| 20 | Weakening a manifest test changes what a promotion attests without a spec change | standards | Accepted | Fixed: such a change is a change of the specification (QR9) |
| 21 | The withdrawal note's scope is ambiguous for a baseline with mixed entries | standards, staff | Confirmed | Fixed: per entry, deduplicated, list order (QR8); a mixed case |
| 22 | `machine_facts` does not reach the report's host and commit | staff | Confirmed on case-143 | Fixed: every substituted path listed (QE19) |
| 23 | case-143 anchors but expects no baseline standing; `baseline_standing` means two things across cases | staff | Confirmed | Fixed: QT6 defines it as the compared or written baseline; corpus regenerated |
| 24 | No case shows a named release still runs the gate | measurement | Confirmed | Fixed: two named cases with a failed gate |
| 25 | The false-pass register was not updated for 1.1 | measurement | Confirmed | Fixed: `credit-and-routes.md` §3 |
| 26 | A per-invocation exit 65 is blamed on the release | measurement | Accepted | Fixed: `invocation_rejected` |
| 27 | Promotions cap at 64 without a rule | security, standards, staff | Confirmed | Fixed: QR3 bound, QR14 refusal, duplicate refusal |
| 28 | Minors and nits: carry-forward digests, observable form of QR1, "collection specification", budgets for measured bounds, log format changes, "active" wording, branch layout, list bytes, date meaning, standings keys, `--json` parsing, `--named-list` without a value, reruns, QH9 necessity, QH2's single observation, per-profile naming in the catalog, QH30's exact signal | all | Each checked against the text | Fixed |
| 29 | Plan drift: the plan's units still describe a three-variant probe and the census in the grade | staff | Confirmed | The specification is the authority; the units are read against it |
| 30 | The host facts' read point excludes the subject-file rules of §4 and §5 that errata E-9 orders with §1 | Gemini | Confirmed: `internal/grade/grade.go` reads the host after the subject parse and the baseline files | Fixed: QE23 states the engine's order |
| 31 | QE12 mixes the gate's cause with an invocation's, and the case rejecting only the computation variant cannot fail a collector that ignores the variants | Gemini | Confirmed on the generated case | Fixed: two cause tables; the case's per-invocation confinement is applied |
| 32 | QO1 does not carry 1.0's errata E-15 | Gemini | Confirmed | Fixed |
| 33 | An anchor's entry with `failed_expected`, and dropped entries, have no stated standing | Gemini | Confirmed against judge 1.0's results | Fixed: QR5 |
| 34 | The list parser's integrity rules (a later header, a reused digest, a withdrawal of nothing) are unstated | Gemini | Confirmed | Fixed: QR6 |
| 35 | A trailing newline passes the reason's pattern under Python's `$` | security, kit check | Confirmed: the invalid example was accepted | Fixed: the pattern refuses CR and LF by lookahead |

**Result of round 1:** every Blocker and Major is fixed or decided by the owner. The kit's draft check reaches every subschema (833 of 833), and 141 judge-checked cases pass. A delta round confirms the fixes.

## Round 2 (delta, 5cf0a27 to 654e3e3)

**Lenses:** the same five. Each confirmed its round-1 findings against the diff.

**Confirmed resolved:** every round-1 Blocker and Major, except those listed below as round-2 findings.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 36 | The validator's conformance clause has no fixtures and no coverage rule | measurement, Gemini | Confirmed: no `promotions/` folder | Fixed: QR14 gives a fixture schema, a build procedure and a coverage rule. The fixtures are built with the validator, before the seal |
| 37 | QR17's two-commit repository cannot contain the real tested commit | standards | Confirmed | Fixed: a clone whose `main` is the pull request's head commit |
| 38 | The `machine_facts` substitution misses case-143's written baseline entries | staff | Confirmed | Fixed: QE19 adds those entries' host fields |
| 39 | Only the reason's pattern refuses a trailing newline | security, Gemini | Confirmed under Python `re.search` | Fixed: every pattern in the four promotion-facing schemas, with invalid examples |
| 40 | The runner's role, the default provenance values and the binaries a log must hold are unstated | Gemini | Confirmed | Fixed: QR10 states each value and the `pql-suite` role |
| 41 | The withdrawal note's order, the scorecard's separators, the baseline sentence and the "were or were not" rule are unstated | Gemini | Confirmed | Fixed: QR8 and QE22; promotions now store build and architecture |
| 42 | `CASES.md`, twins and guard isolation would fail the repository's corpus check on 1.1 | Gemini | Confirmed by running the check against 1.1 | Fixed: every 1.1 rule accounted for, twins added, one gate fact per case |
| 43 | The suite runner has no conformance clause | Gemini | Confirmed | Fixed: QR11 |
| 44 | Clean programs built from a file written at run time carry no commit stamp | Gemini | Confirmed against the evidence tests | Fixed in the text: every build is of a package directory in the tested paths (QR10). The tests change in the suite unit |

Review-log row 6 corrected: the security reviewer ran only the `status.showUntrackedFiles=no` case; the skip-worktree half rests on documented git behaviour.

## Round 3 (confirming, to 6f5e137, then e68ef91 and 9641c18)

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 45 | 1.1 never says whether 1.0's errata rulings bind it | standards | Confirmed: rulings such as E-17 and E-21 settle clauses 1.1 copies | Fixed: QE1 |
| 46 | The fixture coverage rule cannot be met for two refusals the parser already makes, and commit ids are unknowable | measurement | Confirmed | Fixed: fixed identity, placeholders filled after the tested commit, the two refusals named as covered by QR6 |
| 47 | No case isolates one invocation's confinement from the gate, or the gate's exit 71 | Gemini | Confirmed: no 1.1 case had variants applied and confinement not applied | Fixed: two generated cases |
| 48 | QR5's `no_entries` branch has no case, and the report's value when the judge compares nothing is unstated | Gemini | Confirmed | Fixed: a generated case and QE23 |
| 49 | Fixture schema and baseline schema lack their result and standing ties; catalog `source` lacks the CR/LF exclusion | Gemini | Confirmed | Fixed |
| 50 | The census parser on this branch accepts values QH29 and QH30 refuse (a return below -1, a non-zero errno with a return other than -1, a space in a name) | Gemini | Confirmed against `internal/confine/census.go` | Carried into the census unit, as a code defect against the sealed-to-be text |
| 51 | The draft manifest has no role for subject forms or for overlay builds of the necessity tests | Gemini | Confirmed | Carried into the suite unit; the manifest is finalised there and gets a delta review by the same lenses and a different model before the seal |
| 52 | The repository's case-id and outcome checks fail on 1.1 because they read 1.0's host facts | Gemini | Confirmed by running both on 1.1 | Carried into the tooling unit |

**Gate result.** Passed at the commit holding this entry. No open Blocker or Major in the 1.1 text: the standards, staff, security and measurement lenses confirmed their findings resolved, and Gemini's confirming round's text findings are fixed. Rows 50 to 52 are code and tooling work in later units. The manifest's final roles, tests and budgets get their own delta review before the seal.

## Build round: the active kit (6630832) and the gate on proof (fb30297)

**Reviewed:** 315c9b7..6630832 (the repository's tooling on collection 1.1) and 6630832..fb30297 (the gate decides from proof), each by a code lens and a test lens in its own clone. The same pass wrote each change and its tests, so both briefs said so and asked for a mutant per new test.

**Lenses:** code and test (Claude) for each change. No Tier 2 or Tier 3 lens: the gate's measurement design was reviewed in the specification round, and neither change adds a trust boundary. The first dispatch of the 6630832 pair received briefs with no task body; both reviewers refused, and the briefs were rebuilt and checked before the second dispatch.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 1 | Moving the corpus runner to 1.1 left 32 of 176 cases fully compared; the 1.0 corpus no longer guarded the engine | code (Major), test (Minor) | Confirmed: 136 pending cases end on a run failure | Fixed in b86ed2c: a second pass over 1.0 compares all 149 cases; pending 1.1 cases fail only with an expected class |
| 2 | check.sh's draft-or-sealed switch has no test | code, test (Major) | Confirmed: `check-draft.py` copied the condition | Fixed: `scripts/kit-state.sh`, tested for draft, sealed, dangling link, changed byte and incomplete corpus |
| 3 | The Go pin test misses a quoted `"go-version":` key, a bare version, images, `GOTOOLCHAIN` and the toolchain refusal | code, test (Major) | Confirmed by the reviewers' surviving mutants | Fixed: a control row for each |
| 4 | 1.1 got none of `check-draft.py`'s mutation controls | test (Major) | Confirmed | Fixed: run on 1.1 where they can fire; the two that cannot in draft mode run on a sealed copy |
| 5 | QE21 and QH28 were unmapped although their text is unchanged | code | Confirmed: byte-identical definitions | Fixed: mappings restored; no other rule qualified |
| 6 | The GR15 parse runs past its list and still holds QH2 | code, test | Confirmed | Fixed |
| 7 | Rule and case counts check only each other | test | Confirmed | Fixed: a looser bold-id scan and a case-directory inventory |
| 8 | The macOS real-verifier test reads the 1.1 kit and cannot pass yet | code | Confirmed | Fixed: pinned to 1.0 until the engine writes 1.1 records |
| 9 | Nits: duplicated list entry, the kit path named in four places, a copy that follows links | code | Confirmed | Fixed |
| 10 | No test proves the darwin gate starts the computation variant: probing the subject variant twice survives every test, including the real-sandbox ones | code, test (Major) | Confirmed: both reviewers' mutant survived | Fixed in the next commit: the composition is untagged and tested with a counting fake |
| 11 | The grade-wide `sandbox_exec_exit` is untested and ignores QE12's first-match order | code (Minor), test (Major) | Confirmed against QE12's table | Fixed: QE12's order, a row per order case |
| 12 | Probe resets, the second probe's private copy and level 1's attribution are unproven | test | Confirmed | Fixed |
| 13 | The `network_unverifiable` next action and several names still cite QH1 | code | Confirmed: 1.1 removes QH1 | Fixed |
| 14 | One self-test flake in about 41 real runs on 27.2 | code | Not tied to either change | Watched in the 27.2 suite run |
| 15 | The scripted reader hard-codes both variants applied, so QH2 has no end-to-end proof yet | code, test | Confirmed: the variant cases are pending | Deferred to the host-facts change, which must replace the stub row |

## Specification delta from the census and standing build reviews

**Reviewed:** the build reviews of the census (547ddf9) and the standing package (9b22860) found four places where the 1.1 draft could be read two ways or left an input undecided. 1.1 is not sealed, so the text now states what the code does. The delta review of the documentation round covers these edits.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 53 | QR6's parse failures name a CR only in a string or a line ending, so a CR between JSON tokens could be read as parseable | standing code and test lenses | Confirmed: QR6 lists every failure | Fixed: a line holding a CR anywhere cannot be parsed |
| 54 | The 64-promotion bound is in QR3 and QR14 but not among QR6's parse failures, so a list over it has no stated outcome | standing code and test lenses | Confirmed | Fixed: more than 64 active promotions for one release cannot be parsed |
| 55 | QR4 accepts any `vcs.revision`, but the record schema holds only 40 lowercase hexadecimal characters | standing code lens | Confirmed against `record.schema.json` | Fixed: any other revision is `unknown` |
| 56 | QR8's "a list of the same format version" has no stored source, since baseline standings record no list identity | standing code and test lenses | Confirmed | Fixed: 1.1 has one list format, so a promotion missing from the binary's list counts |
| 57 | QH30 rules 2 and 3 do not say whether other bytes on standard output are allowed beside the readiness and result lines | census test lens | Confirmed | Fixed: standard output is exactly those lines; the code already failed closed |
| 58 | QR1 gives no bound for a host fact, so a real host nulled values over 32 bytes while the schema allows 32 characters, and a system that is not macOS had no rule for the three facts | host-facts code lens | Confirmed against `record.schema.json` and QT4 | Fixed: a fact that is not UTF-8 or is longer than 32 characters is `null`, and on any other system all three are `null` |

## Build round: the census (547ddf9), the standing package (9b22860) and host facts (75e436b)

**Reviewed:** adfcb7f..547ddf9, 547ddf9..9b22860 and 9b22860..75e436b, each by a code lens and a test lens in its own clone. The same pass wrote each change and its tests, so every brief said so and asked for a mutant per new test. The caller ran the census suite tests on macOS 27.2 (26B123) before the reviews and after the fixes.

**Lenses:** code and test (Claude) for each change. No Tier 2 or Tier 3 lens: the census and standing designs were reviewed in the specification round, and none of the three changes adds a trust boundary; the promotion check's security review belongs to its own change.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 16 | The guard that keeps the census out of grades exempts every census file, so a wrapper there called from the grade's control suite passes | census code and test (Major) | Confirmed: both reviewers' mutant survived | Fixed in d5b655f: every name the census files declare is guarded, and `Copies.Start` refuses the census mode without the census run's permit |
| 17 | Census answers paired with the wrong entry, swapped catalog fields, unchecked run arguments, rendering drift from QH2 and `rc=-1 errno=0` pass the Linux tests | census test | Confirmed | Fixed in d5b655f |
| 18 | No test queries an unknown name on a real host | census test | Confirmed: the spike harness was removed | Fixed in d5b655f; passes on 27.2 under both profiles |
| 19 | Re-promotion after a withdrawal, the 64-promotion bound's scope, list identity with entries, QR4 without a revision, case-variant releases and both variant assignments of each QE12 pair are untested | standing code and test (two Majors) | Confirmed by surviving mutants | Fixed in d5b655f |
| 20 | No test ties the manifest and profile digest constants to their sources | caller | Confirmed | Fixed in d5b655f |
| 21 | Level 1, discovery and the gate cause each decide "gate failed" their own way | standing code | Confirmed | Fixed in d5b655f: one predicate on the controls |
| 22 | Four readings of the 1.1 draft and one bound on the host facts | census and standing lenses, host-facts code | Confirmed | Settled in the text: rows 53 to 58 |
| 23 | Removing 136 cases from the pending list made `check.sh` fail, because the record schema check uses the same list and the engine still writes 1.0 records; the Go comparison checked nothing 1.1 adds | host-facts code (Blocker), test (Major) | Confirmed with check.sh's own commands | Fixed in the next commit: the cases return to the list until the record change, both ratchets agree, and an in-process test compares every case's standing and host facts |
| 24 | An interrupt during the gate waits for the whole gate | host-facts code (Major) | Confirmed by the reviewer's blocking probe | Fixed in the next commit |
| 25 | The self-test's architecture check reads the compiler's architecture, not the host's `arch` fact QH9 names | caller, from the host-facts code review | Confirmed against QH9 | Fixed in the next commit |
| 26 | The binary commit's source, the real host's kind, the legacy-shape default, variant exits outside int64, promotion order and the root refusal's order are unguarded | host-facts code and test | Confirmed by surviving mutants | Fixed in the next commit |
| 59 | QO1's "the grade's own" condition could be read to make confinement that fails for every invocation (QT4's `confinement`) hold for every check, as 1.0's E-15 did, which contradicts QO1's per-invocation QH6 bullet; the generated case-179 took that reading | record-and-baseline build, from the engine's result | Confirmed: QO1's precedence and its QH6 bullet decide a check by its own invocation | Fixed: only the gate (QH2, QH9) or a system that is not macOS holds for every check; a check whose invocation is never made is decided by the later reasons; case-179 regenerated |
| 60 | The report schema caps `withdrawn` at 64 digests, but QR8's note names every withdrawn promotion of every named entry, and a baseline's entries can rest on different promotions | scorecard-and-report build | Confirmed: QS11 allows 3,587 required checks, each entry up to 64 promotions | Fixed: no cap beyond QR8's; the items are unique, and QE23 says so |
| 61 | QE23 decides the report by the word `--json`, but a flag parser also accepts `--json=true`, so the report and sentence B could disagree on whether `--json` was given | scorecard-and-report code lens | Confirmed: reproduced with `--json=true` and `--json --json=false` | Fixed: `--json` takes no value; `--json=` with anything is exit 64 with no report |
| 62 | a62e196 lifted the 64-digest cap from the report but not from a case's `expect.baseline_standing.withdrawn` | scorecard-and-report code lens | Confirmed | Fixed: no cap, items unique |
| 63 | When all 25 runs pass and QR10's provenance check then fails, the result is `not_evaluated` with 25 passing runs, which the log schema refused | suite-runner build | Confirmed against `promotion-log.schema.json` | Fixed: `passed` has 25 and `failed` fewer; a `not_evaluated` result keeps its runs' count, 0 to 25 |
| 64 | The QH9 necessity demonstrations build `pql` with a source overlay written at run time, which QR10's provenance forbids for a manifest test; the manifest has no role for a necessity build of `pql` | suite-runner build (carries row 51) | Confirmed: `necessity_build_darwin_test.go` writes the overlay at run time | Fixed: the manifest gains the role `pql-necessity` with the tag set `necessity_test`; the probe becomes tracked source under that tag; the corpus list and cases were regenerated for the new manifest digest |
| 65 | A manifest test id does not say which package's binary runs it, two packages can define the same Go test name, and a role can list several tag sets | suite-runner build | Confirmed against QR9 and the manifest schema | Fixed: each manifest test names a unique `id`, a `package` inside the tested paths and a `test` function; a run is `-test.run '^<test>$'` of that package's binary, built with its role's one tag set |
| 66 | The manifest schema accepts two roles with the same name, and the text does not say whether they combine | suite-runner build | Confirmed: the pinned validator accepts it | Fixed: role names, test ids and tested paths are unique; a repeat, or a test naming an unlisted role, makes the manifest invalid and every result `not_evaluated` |
| 67 | QR10 requires the log to record a binary's real tags, but the log's closed form cannot hold every tag Go accepts | suite-runner build | Confirmed: a `-tags SuiteProbe` build | Fixed: a value the log cannot hold means no log and no entry, every result `not_evaluated` |
| 68 | QR9 does not say where the scale applies, and a first build read it from the environment inside the released engine, so any user could stretch a real grade's budgets unrecorded | caller, reviewing the suite-runner build | Confirmed in the build's code before it was committed | Fixed: a scale applies only inside the suite's test binaries; a released `pql` reads none, and a subject's declared budget is never scaled |
| 69 | QR14 asks for a fixture per refusal that a validator missing only that refusal would accept, but a census name outside the catalog can only appear among the `unknown` names, which another refusal always catches | promotion-validator build | Confirmed against the log schema | Fixed: a refusal another always implies shares that refusal's fixture; this pair is named |
| 70 | Each promotion fixture held three full trees, about 18 MB across 66 fixtures, copying the kit's text and schemas into the sealed folder many times | caller, reviewing the validator build before committing it | Confirmed: 2,494 files | Fixed: a commit's tree directory lays its files over its parent's, `@@DELETE@@` removes a path, and tree names fall back to the shared `promotions/trees/` |
| 71 | Binary roles were inferred from build tags alone, so a subject-form build matched no role and an untagged probe program was logged as `pql`; the manifest had no role for either | suite-runner code lens | Confirmed: `real_evidence_darwin_test.go` builds a subject form | Fixed: each role names its package directories; a binary takes the role whose packages and tag sets match it, and no match or two matches makes every result `not_evaluated`; roles `subject-form` and `probe` added |
| 72 | QR10's closed environment did not name the two variables the runner adds for test processes, nor the directory a test runs in | suite-runner code lens | Confirmed | Fixed: QR10 names `PQL_SUITE_SCALE` and `PQL_SUITE_PROVENANCE_DIR`, and each test runs in its package's directory |
| 73 | QR11 lists whether the tree check passed, but a runner whose check fails could either write a `false` log or none | suite-runner code lens | Two readings confirmed | Fixed: no log and no entry after a failed check before building; the promotion check still refuses `tree_clean` false |
| 74 | Four readings the validator chose without the text: whether 4 KiB includes the LF, whether tags must follow the manifest's order, whether a case variant of `named/list.jsonl` touches the list, and whether year 0000 is a calendar date | promotion-validator code, test and security lenses | Confirmed: each fails closed in the validator but the text was silent; on a case-insensitive Mac a case variant could replace the embedded list | Fixed: 4,096 bytes with the LF; the manifest's order; paths folded to lower case, and no other `named/` path beside a list change; dates 0001 to 9999, which the released parser must refuse too |
| 75 | The fixture rule's `@@EVIDENCE@@` replacement named "the log that commit adds", which is ambiguous when a commit adds two logs | promotion-validator security lens | Confirmed | Fixed: the log whose path holds the placeholder; a commit with the placeholder and no such log is a fixture error |
| 76 | The symlink and gitlink refusal fixtures need those entries in a commit, but the sealed folder may hold only regular files | promotion-validator fix | Confirmed: the doc check refuses a symlink under `docs/` | Fixed: `@@SYMLINK@@` and `@@GITLINK@@` marker files make those entries when the runner builds the commit |
| 77 | One pass of the 13 manifest tests took 47 minutes on macOS 27.2, so 25 outer runs of every test came to about 20 hours; the two slowest tests already repeat their work 25 times inside | caller, timing a pass before the seal | Measured on this machine | Owner decision (VKD16): a test that repeats each observation 25 times inside, each in a fresh home, and fails unless all 25 pass, states `runs` 1; every other test states 25; the log records each test's runs |

## Delta review by a different model (after the build)

**Reviewed:** the 1.1 text at a762f0e, focused on rows 53 to 77, plus `docs/promotion-guide.md`, the README's support paragraph and AGENTS.md's exception. **Lens:** standards, on Gemini through agy (`review-gate cross-model`, rc 0). Verdict: publish with these changes. Every finding was checked against the text and the code.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 78 | The promotion fixtures' shared base tree still held the manifest and manifest schema from before roles named their packages | standards (Gemini, Blocker) | Confirmed | Fixed: the base tree's schemas and manifest match the kit's |
| 79 | QR13's case-folding sentence and the validator disagreed with the `case-other-named` fixture on whether any path under `named/` touches the list | standards (Gemini, Blocker) | Confirmed | Fixed: only a case variant of the list or of `named/logs/` touches it; a pull request that touches it may change only the exact paths; an ordinary change to `named/embed.go` still passes |
| 80 | QR9 read tag sets as sets while QR10 and the validator used the manifest's order, and the runner sorted tags | standards (Gemini, Major) | Confirmed in `cmd/pql-suite/provenance.go` | Fixed: tag sets are ordered lists of distinct tags, built and matched in order; schema `uniqueItems`; a reversed multi-tag fixture |
| 81 | The guide and QR11 named neither the files the runner writes nor what a failed run writes | standards (Gemini, Major) | Confirmed: the runner writes `promotion-log.json` and `promotion-entry.jsonl` | Fixed in QR11 and the guide |
| 82 | Unique budget names, the required `test_run_timeout`, the census test's id and the order of unknown names were in the runner but not the text | standards (Gemini, Major) | Confirmed | Fixed in QR9 and QR11 |
| 83 | QE23's sentences disagreed on `--json` together with `--json=false` | standards (Gemini, Minor) | Confirmed | Fixed: any `--json=` argument means exit 64 and no report |
| 84 | QT4 did not say a scripted host's facts are recorded as given when `kind` is `other`, which cases 168 and 177 rely on | standards (Gemini, Minor) | Confirmed | Fixed |
| 85 | The fixture rule did not name the result/count implied pair, the order of markers and replacements, or what `expect.refusal` means | standards (Gemini, Minor) | Confirmed | Fixed |
| 86 | The guide's fallback read as temporary, and it said every pull request adds a log | standards (Gemini, Nit) | Confirmed | Fixed |

## Final code review (c000c94) and the macOS suite run

**Reviewed:** the whole pull request, 3851f50 to c000c94, by Compound Engineering's code review: correctness, security, project standards, testing, maintainability, API contract and reliability lenses (Claude), a learnings search, and an adversarial pass by a different model on codex. An independent validator checked each finding against the code. Verdict: ready with fixes. Four maintainability findings were kept as residual risks and three were rejected; none broke a rule in `CODING_STANDARDS.md`.

| # | finding | raised by | verify | disposition |
|---|---|---|---|---|
| 87 | `pql-suite run` refused an `--out` that already existed only after every test had run, hours later | code review (correctness, P2) | Confirmed by the validator; a planted late check failed the new test | Fixed in 53e43d5: refused before any build, with the parent checked too; the test asserts no build or run call |
| 88 | An anchor whose baseline was published but whose cleanup then failed showed no baseline standing, though QE22 and QE23 say it shows that baseline's standing | code review (P2) | Confirmed by the validator; restoring the old guard failed the new test | Fixed in 53e43d5: the guard is `baselineInUse`; a cleanup-failure row asserts `baseline_standing` and the scorecard's `Baseline:` line |
| 89 | The manifest's fixed `test_run_timeout` of 1800 seconds was shorter than one run of `TestMacOSNecessity`, which repeats its work 25 times inside, so the suite failed it every time | the full suite run on macOS 27.2 at ecec8fa | Reproduced: the test passes alone in 1,917 seconds; the other 12 tests passed every run | Fixed in 7273465: 7200 seconds; the corpus named list, the cases that carry its digest, the compiled manifest digest and `KIT.sha256` regenerated from the new manifest. An independent code review (Claude) found no defect: each changed case differs only in the list digest, no old digest remains, the promotion fixtures' own manifests are independent, and the sealed folders are unchanged |
| 90 | The corpus migration and the real-verifier harness gave QE22's baseline standing only to the case with id `case-143`, so another anchor that writes a baseline was migrated with no baseline standing and run without the baseline check | the private scoring on 7273465: one private real-verifier case failed every repeat | Confirmed: the case passed once given `case-143`'s treatment; only `case-143` has that shape in the public corpus | Fixed in 0382c6e by codex: both test the case's content; the public corpus regenerates unchanged; a copy of `case-143` under another id migrates the same, and restoring the id test fails that test |
