# Peer-review gate — collection-1-5-requirements (2026-12-25)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-standards-reviewer, peer-security-reviewer, peer-test-reviewer, agent-quality-lab:peer-experiment-reviewer. **persona-version:** cache/1.4.0 (the experiment reviewer by direct dispatch).

**Design round:** none. The document is requirements for a new version of the rules, not a design note. The measurement lens reviewed the requirements themselves, and the specification still needs its own review before the build.

**Target:** `docs/plans/2026-12-25-2223-feat-conformance-collection-1-5-plan.md`, uncommitted in the working tree during every round.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-standards-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude (retargeted: can each row become an objective acceptance test)
- agent-quality-lab:peer-experiment-reviewer: runtime=claude, hand-authored brief (persona outside peer-reviewer-agents, so the Claude pass is its only pass)

No gate lens ran on a different model. A document review before round 1 included different-model passes on codex; those are not a gate lens and are not counted as one.

**Tier rationale.** Requirements tier: product, staff engineer and test (retargeted) always. Standards was added because the document leads to a published specification, security because it changes masking and the confinement, and measurement because it changes when a check is red. Privacy, database, interface and architecture did not run: the document changes no personal data, database or component structure, and the interface of the new declarations is left to the specification.

**Repo state:** `repo-state-check` before and after round 1, compare exit 0.

## Round 1

Every reviewer read the whole document at SHA-256 `a110580c…a28b`. One Blocker. The security reviewer rates findings Critical to Info; its five Mediums are listed as such.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 1 | Blocker: VAE11 passes under the 1.4 profile, so FR-5 could ship unfixed | test (staff: Major; security: Medium) | Confirmed by a probe with the two file-system rules: a plain question about a directory above the home is answered in 1.4. Their guess that the root is the refused path is wrong: the trial's system log and crash report name `/private`, reached by resolving a path, and allowing the root does not help | Fixed: VR16, VAE11, VR26 (the case fails under the 1.4 profile) |
| 2 | Major: "the narrowest" permission has no test that can fail | test (security: Medium; standards, measurement: Nit) | Confirmed. The probe found the permission that is enough | Fixed: VR17 names the paths and what stays refused |
| 3 | Major: no rule for a command with no store description, or for a reason in an old file | product, standards, test | Confirmed: QS13, QP23 | Fixed: VR8, VAE6 |
| 4 | Major: the guard misses checks that depend on a broken response indirectly | staff, test (standards, measurement: Minor) | Confirmed: QL45, QL52, QL39 | Fixed: VR3, VAE15 |
| 5 | Major: a check that was red live stays red for a rebuilt program that a mask stops | measurement | Confirmed | Owner decision: not measured, with the live red shown; VKD9, VR4, VAE4 |
| 6 | Major: the guard and the divergence control have no order, and FR-1's first case has no example | standards, test (product: Nit) | Confirmed: QL42 step 26 | Fixed: VR3, VAE2 |
| 7 | Major: VR4 and VAE4 disagree on which reds are marked | standards (staff, test: Minor) | Confirmed, my wording | Fixed: VR4 |
| 8 | Major: "holds a mask" could mean a header, or only the literal mask text | standards, test | Confirmed: QL23 | Fixed: VR3, VR4, VAE14 |
| 9 | Medium: the guard would excuse a body that was never valid | security | Confirmed. All 16 affected bodies of tool 1's recording parse once each mask is a digit | Fixed: VR3, VAE14 |
| 10 | Major: "keeps its JSON type" lets a masked integer become one a client cannot read | measurement (staff: Minor) | Confirmed | Fixed: VR1, VAE1 |
| 11 | Major: VR1 and VR2 conflict for true, false, null and a match inside a number | staff, test (standards: Minor; security: Low) | Confirmed: QL23, FL-1 | Owner decision on the 8-byte floor: VKD11. Fixed: VR1, VR2 |
| 12 | Major: whether a masked page number replays is an outcome, not a planning detail | staff | Confirmed: FL-1 | Owner decision: it replays; VKD10, VR33, VAE16 |
| 13 | Medium: the new masks could protect less, or the scan could excuse look-alike text | security | Confirmed | Fixed: VR2 |
| 14 | Major: `{}` counts as a row, so an empty record earns credit | measurement (product, standards, test: Minor) | Confirmed | Fixed: `{}` is zero rows. Naming a member that only a real record has was not adopted: a record with empty members still counts as a row |
| 15 | Major: the offline location cannot say that it holds one record | product | Confirmed as a gap in the text | Fixed: VR7 |
| 16 | Major: nothing shows that a real break is still caught where a mask stands | measurement | Confirmed | Fixed: VR25, Success Criteria |
| 17 | Major: "never" and "only" clauses need no case | test | Confirmed | Fixed: VR26, VAE10, VAE17, VAE18 |
| 18 | Medium: standard-input text is masked only as a whole | security (staff, test: Minor) | Confirmed: QE18 | Fixed: VR14, VAE10 |
| 19 | Minor: no fallback if FR-5 is late | staff, product | Confirmed | Owner decision: seal without it after 2027-01-15; VKD12 |
| 20 | Minor: preview wording is stricter and looser than the refusal rule | product, standards, staff, test, measurement | Confirmed: QP20, QP21 | Fixed: VR10, VR11, VAE8 |
| 21 | Minor: which declarations change an id; re-anchoring | product, standards, test, measurement | Confirmed: QE2, QL43 | Fixed: VR21, VR28, VF2 |
| 22 | Minor: item position, recorded behaviour versions, model ids, guides, pass conditions, the source-label probe's name | several | Confirmed | Fixed: VR6, VR20, VR24, VR31, VR34, VKD7, Success Criteria |
| 23 | Minor: line-delimited and mislabelled JSON in old recordings | staff, test, standards | Confirmed | Stated limit in Dependencies: not guarded, still marked |

## Round 2

Every reviewer read the whole revised document at SHA-256 `f9378fd5…0311`. No Blocker. Five separate Majors, four of them introduced by the round 1 edits. Security found nothing above Low. `repo-state-check` compare exit 0.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 24 | Major: the guard is switched off for 1.5 recordings, where a mask can still break a body | measurement, test (product, standards, staff: Minor) | Confirmed: VR2 won over VR1, and an open question names such a match | Fixed: VR3 applies to every recording; VR1 masks more rather than leave a broken body; VAE1 |
| 25 | Major: tool 1's one live run cannot be a grade first and a baseline afterwards | product (staff, measurement: Minor) | Confirmed: the live guide, approval facts; judge N5 | Fixed: VR28, the run is an anchor |
| 26 | Major: a failed preview condition can be read as red | standards (test, measurement: Minor) | Confirmed, my wording; QP21 | Fixed: VR11, VAE8 |
| 27 | Major: the version without FR-5 is not defined | staff (standards, test: Minor; product: Nit) | Confirmed: QR2 | Fixed: VR35 |
| 28 | Major: paging and distinct masks have no negative case | test (security: Low) | Confirmed | Fixed: VR33, VAE1, VAE16 |
| 29 | Minor: VAE11 names no question, so a correct profile can fail it | staff, standards, test, measurement (security: Low) | Confirmed by the reviewers' own probes: a plain question beside the home is answered, resolving a path there is not | Fixed: VAE11 |
| 30 | Minor: a moved file that still holds one reason | standards, test, measurement | Confirmed | Fixed: VR8, VAE12 |
| 31 | Minor: VF1 contradicts VR4; VR4's marking leaves out one red | staff, standards, measurement | Confirmed, my wording | Fixed: VF1, VR4 |
| 32 | Minor: an MCP server's start and its earlier calls; a longer number sent back; a test for each route | staff, test | Confirmed: QL56, QL43 | Fixed: VR3, VR33, VR25, VR26, VAE15 |
| 33 | Low: a mask computed from a short number can be guessed back; the scan needs to know the engine's own masks | security | Confirmed | Fixed: VR1, VR2 |
| 34 | Low: a value inside a line of standard input is not masked | security | Confirmed | Stated limit: VR14, and the user guide |
| 35 | Minor: an error object counts as a single record | measurement | Confirmed; the array rule has the same limit | Stated limit: VR7 |
| 36 | Low and Nit: digit other than 0, content-type parameters, census wording, VR26's reach, VR31's precision | several | Confirmed | Fixed: VR3, VR17, VR26, VR31 |

## Round 3

The staff engineer, standards and test reviewers read the changed text at SHA-256 `5ab81613…af2b`; between them they had raised every round 2 Major themselves. No Blocker and no Major remains. `repo-state-check` compare exit 0. The Minors below were fixed and not reviewed again.

| # | Finding | Raised by | Verify | Disposition |
|---|---|---|---|---|
| 37 | Minor: VR35 carries forward promotions "made under 1.4", but the only one was made under 1.1 | all three | Confirmed: the named list | Fixed: VR35 |
| 38 | Minor: one broken early MCP response would excuse every later MCP red | standards | Confirmed; it came from the fix for finding 32 and goes against the owner's narrow guard | Fixed by narrowing: VR3 covers the server's start and not earlier calls. The rest is a stated limit in Dependencies; VAE3 |
| 39 | Minor: the retired list cannot be given to the plan-only run | staff | Confirmed: QL58, the plan-only check in the live front end | Fixed: VR28 |
| 40 | Minor: an unconfirmed preview call that runs past its budget is red too | standards | Confirmed: QP21, QO4 | Fixed: VR11 |
| 41 | Minor: outcomes of an unchanged file in replay; VR4 needs the same check id | test | Confirmed: VR3, VAE2 | Fixed: VR21, VR4 |

**Result:** the gate passes for the requirements. The specification, its cases and the build each still need their own review.
