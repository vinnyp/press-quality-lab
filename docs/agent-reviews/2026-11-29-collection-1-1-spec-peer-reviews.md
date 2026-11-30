# Peer-review gate — collection-1-1-spec (2026-11-29)

**Mode:** design. **Reviewers:** peer-standards-reviewer, peer-staff-software-engineer-reviewer, peer-security-reviewer, peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Design round:** Round 1 (design).

**Per-lens runtime:**

- peer-standards-reviewer: runtime=__ (agy | codex | claude; if substituted: from <runtime>, rc <N>, reason)
- peer-staff-software-engineer-reviewer: runtime=__ (agy | codex | claude; if substituted: from <runtime>, rc <N>, reason)
- peer-security-reviewer: runtime=__ (agy | codex | claude; if substituted: from <runtime>, rc <N>, reason)
- peer-experiment-reviewer: runtime=__ (agy | codex | claude; if substituted: from <runtime>, rc <N>, reason)

## Findings

### peer-standards-reviewer

(paste findings)

### peer-staff-software-engineer-reviewer

(paste findings)

### peer-security-reviewer

(paste findings)

### peer-experiment-reviewer

(paste findings)

## Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 |  |  |  |  |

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
