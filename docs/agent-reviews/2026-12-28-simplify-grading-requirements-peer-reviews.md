# Peer-review gate — simplify-grading-requirements (2026-12-28)

**Mode:** requirements. **Reviewers:** peer-product-manager-reviewer, peer-staff-software-engineer-reviewer, peer-test-reviewer, peer-architecture-reviewer, peer-security-reviewer, peer-privacy-reviewer, peer-experiment-reviewer. **persona-version:** cache/1.4.0.

**Target:** `docs/plans/2026-12-28-1441-refactor-simplify-grading-and-specs-plan.md`, uncommitted when reviewed.

**Design round:** Round 3 (design), below. It covers the build plan and its note on what each result proves.

**Gate outcome:** round 1 did not pass. The plan was revised. Round 2 left no Blocker and two Majors, both then fixed in the plan by its author; no reviewer has read those last edits.

**tier-rationale:** product, staff engineering and test are the standing set. Architecture: the plan removes a system boundary. Security: the plan runs tools without confinement and changes public contribution. Privacy: it publishes private tests. Measurement: it changes what green proves. No different-model pass in this round; an earlier document review of the plan had one, before the plan's last revision.

**Per-lens runtime:**

- peer-product-manager-reviewer: runtime=claude
- peer-staff-software-engineer-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude
- peer-architecture-reviewer: runtime=claude
- peer-security-reviewer: runtime=claude
- peer-privacy-reviewer: runtime=claude
- peer-experiment-reviewer: runtime=claude, dispatched directly because its persona belongs to another plugin

Each reviewer was pointed at its brief file rather than given the text inline. The repository's state was the same before and after the round.

## Round 1

Findings are condensed. Each reviewer returned a disposition for WR1 to WR30.

| Lens | Verdict | Rows objected to |
|---|---|---|
| Product | sound after fixing Blockers | WR6 to WR9, WR17, WR20, WR24, WR26, WR27, WR30 |
| Staff engineering | proceed after Blockers | WR1, WR6 to WR9, WR12 to WR14, WR20, WR22, WR26 to WR28 |
| Test | does not yet prove the behaviour | WR1, WR3, WR5 to WR10, WR15, WR17 to WR30 |
| Architecture | build after Blockers | WR1, WR2, WR4, WR5, WR7 to WR9, WR12, WR13, WR15 to WR17, WR26 |
| Security | ship after fixing Highs | WR3, WR6 to WR9, WR12, WR13, WR15, WR17, WR20 to WR22, WR26 to WR28, WR30 |
| Privacy | needs rework, no Critical | WR3 to WR7, WR9, WR10, WR12, WR20 to WR24, WR27, WR28, WR30 |
| Measurement | not yet sound | WR1, WR3 to WR5, WR7 to WR10, WR12, WR16, WR20, WR22, WR23, WR26 to WR29 |

WR11 is the only row that no lens objected to.

## Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Discovery runs `--help` on every command, remote and undeclared ones included; a tool that ignores it runs the action unconfined | all seven | confirmed: collection rules QD2 and QD6 | accept; owner decides whether help is asked of remote commands |
| 2 | "A remote command does not block green" cannot hold under judge 1.0 | staff, test, architecture, measurement | confirmed: judge rulebook D8 and V2; a dimension with no check is UNCOVERED and the run is PROVISIONAL | accept; owner decides |
| 3 | A grade could be green with little or nothing measured, or by relabelling a failing delete | product, measurement, security, test | confirmed as a consequence of WR9; V2 blocks it only while the judge is unchanged | accept; settled with 2 |
| 4 | CI never runs the real offline path; the scripted corpus starts no process | staff, test, measurement | confirmed: collection contract QT3 | accept |
| 5 | "Caught" is undefined for seeded mistakes, and the unrunnable list has no limit | product, staff, test, measurement | confirmed from WR27 | accept |
| 6 | "Local" may hold only under offline settings, which the delete check never applies | security | confirmed: QS7 and QP20 | accept |
| 7 | Safety rules that are not confinement sit in `confinement.md` | staff, architecture, security | confirmed: QH3, QH8, QH12, QH13, QH14, QH23, QH25 | accept |
| 8 | A push is publication; encoded recordings hide content from text scans | security, privacy | confirmed: `kept` is base64 in the collection contract | accept |
| 9 | The warning omits reading and sending the user's files | privacy, security, staff | confirmed from WR6 | accept |
| 10 | Existing subject files have no declaration, and the bare binary's default is unstated | product, staff, test, architecture, measurement | confirmed: the bare binary needs no entry | accept |
| 11 | An offline grade has no source of config paths, so the real-home comparison can be empty | six lenses | confirmed: QL22 reads `live.config_paths`; offline does not read `live` | accept |
| 12 | A build cannot know the latest tag, and an engine fix would read as unapproved | product, staff, test, architecture, security, measurement | confirmed by reasoning; the record's version string is fixed in `internal/store/store.go` | accept; owner decides on engine fixes |
| 13 | Private test sets also exist for the judge and steering | product, staff, privacy, measurement | confirmed: engine plan section 2, steering 1.0 seal note | accept; owner decides scope |
| 14 | `promotion` is a required check and refuses the pull request that removes it | staff, security | confirmed: the ruleset for `main`, and `scripts/check-promotion.py` | accept |
| 15 | Computations could run the subject and agree with it | staff, test, security, measurement | confirmed: QH17 is a confinement rule | accept |
| 16 | A process that outlives its call can write after the comparison | staff, test, architecture, security, privacy, measurement | confirmed from WR5 | accept |
| 17 | The planted-secret check needs a stated minimum of evidence | test, measurement | confirmed from WR10 | accept |
| 18 | Expected results and case counts can change unnoticed in the same pull request | test, measurement, security | confirmed from WR16 and WR22 | accept |
| 19 | Same results on Linux and macOS is never checked | test, measurement, architecture | confirmed: CI is Linux only and WR13 ends macOS evidence | accept |
| 20 | Older formats still accepted lose their fixtures when folders go | architecture, staff | confirmed: `internal/kitpath/kitpath.go` | accept |
| 21 | Tag protection should be a requirement | security, test | agreed | accept |
| 22 | Contributors' recordings and mistakes run unconfined on the owner's machine | security, privacy | agreed | accept |
| 23 | Minor wording and coverage points | several | not each checked | fold into the revision where they still apply |

## Round 2 (requirements, delta check)

**Reviewers:** peer-staff-software-engineer-reviewer, a fresh context, runtime=claude. **Scope:** the 23 findings above, and new Blockers or Majors that the revision introduced.

21 of the 23 findings were resolved. Findings 16 and 22 were partly resolved.

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 24 | A new judge version would stop live, replay and steering baselines and trials from counting | staff | confirmed: judge rulebook E2 and R2 compare nothing across versions | fixed: WR15 now requires them to keep counting, with WAE19; the mechanism is left to planning |
| 25 | WR33 and WAE16 promised to end processes that leave their group, against WR12 | staff | confirmed: QH19 and QH23 | fixed: both now cover the process group only |
| 26 | The planted-secret rule counted the planted file itself as a leak | staff | confirmed from WR10 | fixed: "no other file" |
| 27 | The Mac run lacked the throwaway environment required elsewhere | staff | confirmed from WR36 | fixed |

## Round 3 (design, the build plan)

**Target:** the same plan, from "Planning Contract" on, uncommitted when reviewed. **Reviewers:** staff engineer, plan execution, measurement, architecture, security, privacy and interface, all runtime=claude. The measurement persona belongs to another plugin and was dispatched directly. Each reviewer was pointed at its brief file. The repository's state was the same before and after.

**Tier rationale:** staff engineering is the design baseline. Plan execution: agents will build most of it. Measurement: it changes what a green result proves. Architecture: it removes a boundary and adds rule identification. Security and privacy: it runs tools without confinement and publishes private tests. Interface: it changes a file format, a flag and the report. Standards was left out, because the rule text is not written yet and U4 and U7 have their own review. A document review with a different model ran before this round.

**Substrate check:** the approval rests on GitHub tag rules. The repository is public and user-owned, and its ruleset interface answers, so tag rules are available. None exists yet, and U24 tests them.

**Outcome:** did not pass. One Blocker and the Majors below. All were checked against the code or the specification, accepted, and fixed in the plan.

| # | finding | severity | raised-by | verify | disposition |
|---|---|---|---|---|---|
| 28 | U10 removes names that `internal/confine` still compiles against until PR4 | Blocker (plan), Major (staff) | plan, staff | confirmed: `internal/confine/controls.go`, `census.go` and their tests | fixed: fields stay until U15, and the check moves there |
| 29 | A check not run would be Unobserved, so its dimension would block green | Major | interface | confirmed: C1 and D4 | fixed: KTD5 gives it its own result |
| 30 | A relabelled check could be neither named as retired nor left out | Major | staff, architecture | confirmed: X11 and N5 | fixed: KTD5 changes X11, with cases |
| 31 | A command with no statement could leave a run green, or hide behind a remote one | Major | architecture, measurement | confirmed: `internal/plan/plan.go` places no check for it | fixed: KTD4, U9 |
| 32 | Permission by longest match lets an unlisted subcommand run as its local parent | High | security | confirmed for subcommands. The example with a leading flag is wrong: QS6 already rejects such a step | fixed in the confirmed part: KTD4, U9 |
| 33 | The trial's time rule would fail on today's variation | Major | staff, plan, measurement | confirmed: 3 of the last 54 passing runs took more than 25 minutes, median 17.8 | fixed: U3. The owner confirmed that WR37 means the median run |
| 34 | The trial could be retried until it passes, with exceptions written after the data | Major | measurement | confirmed from U3 | fixed: three attempts, and expected differences committed first |
| 35 | Recordings and expected results would come from the engine's own comparison code | Major | measurement | confirmed: `internal/collect/homes.go` and the present recorder | fixed: U26 |
| 36 | Nothing shows which calls a released binary made | Major | staff | confirmed: only the scripted build has a trace | fixed: a second run through the same code, U13 |
| 37 | "Caught" could come from an edit to a test | Major | measurement | confirmed from KTD12 | fixed: KTD12, U17 |
| 38 | A check that never runs can hide a gap | Major | measurement | confirmed: it follows from WKD9 | accepted as a stated limit: the design note lists it and the verdict line names the dimensions |
| 39 | Undoing the switch leaves unreadable baselines in every lane | Major | staff, architecture, interface | confirmed: `internal/store/baselines.go` | fixed: KTD17 |
| 40 | No unit owned the new format versions or the JSON report | Major | plan, interface, staff | confirmed: fixed strings in three writers and report 5 | fixed: KTD16, U11 |
| 41 | The guides would claim a confinement for two more pull requests | Major | staff, interface | confirmed: `README.md`, `docs/offline-checks.md` | fixed: moved to U11 |
| 42 | `pql create` had no legal place for its explanation | Major | interface | confirmed: the file is strict, and QL9 counts placeholders | fixed: KTD8 |
| 43 | The publishing script was first reviewed after its first irreversible use | High | privacy | confirmed from the grouping | fixed: U25, merged in PR5 |
| 44 | The scan for private names was missing | Medium | security, privacy | confirmed: `scripts/private-text-scan.py` exists for it | fixed: U25 |
| 45 | PR3 gave an agent no green check for seven units, and U13 held five outcomes | Major | plan | confirmed | fixed: build order and expected red, U26, steps in U13 |
| 46 | Mistakes not yet runnable had no state, and U21 and U22 were too large | Major | plan | confirmed | fixed: `pending`, batches, and a decision after U17 |
| 47 | Lists the plan depends on were in a temporary folder | Major | plan | confirmed | fixed: `docs/spikes/2026-12-28-confinement-removal-map.md` |
| 48 | The tested commit would not be the tagged one | Minor | staff, plan, architecture | confirmed: squash merges only | fixed: U24 collects evidence on `main` |
| 49 | The blind score came after the switch could no longer be undone | Minor | architecture | confirmed | fixed: it is now a condition for PR4 |
| 50 | Approval rests on a login that agents also use | Medium | security | confirmed: the owner is the only collaborator | reduced: the owner runs the tag and private pushes. A separate account for agents was not adopted |
| 51 | Other Minor, Medium and Low points | several | each lens | read, not each checked in code | adopted where they made the plan clearer or safer. An unread twin file beside the planted secret was not: a tool that reads a whole folder would no longer be measured |

## Round 4 (design, check of the round 3 fixes)

**Reviewers:** staff engineer, measurement and security, new contexts, all runtime=claude. The repository's state was the same before and after. Each finding was checked against the code or the plan's text.

**Outcome:** did not pass. Most of round 3 was confirmed as resolved. The new permission rule of item 32 was wrong in both directions, and the build order of PR3 did not work.

| # | finding | severity | raised-by | verify | disposition |
|---|---|---|---|---|---|
| 52 | The permission rule refuses the probes `pql` itself generates, so the known-good tool can never be green | Blocker (measurement), High (security) | measurement, security | confirmed: `internal/plan/plan.go` adds the argument to the command's words | fixed: KTD4 allows the exact generated values, with green tests in U9 |
| 53 | Declaring the exact words is no way out, because discovery then reports a missing command | High | security | confirmed: that was the plan's own text | fixed: `takes_arguments` in KTD8 |
| 54 | A group whose only subcommand is hidden, or whose help could not be read, counts as having none | High | security | confirmed: `internal/observe/help.go` drops hidden names | fixed: KTD4, U9 |
| 55 | The rule did not say whether offline settings are part of the call | Medium | security | confirmed: they are kept apart until launch | fixed: KTD4 judges the full arguments, KTD8 rejects such a file |
| 56 | The blind score that opens PR4 had no pass rule | Major | measurement | confirmed | fixed: PR4 |
| 57 | A failure in the trial could still be explained afterwards | Major | measurement | confirmed | fixed: U3 |
| 58 | Nothing built or tested the line that names what was not checked | Major | measurement | confirmed: WR31 was missing from U11 | fixed: U11 |
| 59 | The first figure in U22 could not be produced, and claimed too much | Major | measurement | confirmed | fixed: U22 |
| 60 | The gate runs the cases that the plan expects to be red, and they turn red at U9 | Major | staff | confirmed: `TestCorpus` runs under `./gate.sh` | fixed: PR3 names the list |
| 61 | U9 and U11 need judge 1.1 before U12 switches to it | Major | staff | confirmed from U5 and U12 | fixed: the switch moves to U9 |
| 62 | Report 6 changes live, replay and steering expectations beyond version strings | Major | staff | confirmed: the runner compares whole reports | fixed: PR3 lists the members |
| 63 | The install guide cannot name the commit it is part of | Minor | staff | confirmed | fixed: KTD10, U24 |
| 64 | Three offline cases were not counted | Minor | staff | confirmed by name | fixed: U13 |

## Round 5 (design, check of the round 4 fixes)

**Reviewers:** staff engineer and security, new contexts, runtime=claude. Security applied KTD4's rule by script to the recorded calls of the 319 published offline cases and found no ordinary call of the known-good tool refused.

**Outcome:** security passed, with no High or Critical left. Staff found two Majors in the build order of PR3. Items 52, 53, 55 to 59, 61, 63 and 64 were confirmed as resolved.

| # | finding | severity | raised-by | verify | disposition |
|---|---|---|---|---|---|
| 65 | Live, replay and steering expectations would have to change inside sealed folders | Major | staff | confirmed: the sealed schema fixes the judge's version as 1.0 | fixed: those cases move to the new folders at the start of U9 |
| 66 | The first expected failure would stop both scripts and hide everything after it | Major | staff | confirmed: both use `set -e` | fixed: the runners read the list, and the scripts exit 0 |
| 67 | `takes_arguments` allowed a call when help had failed | Medium | security | confirmed from KTD4 | fixed: KTD4, U9 |
| 68 | A subcommand's alias in help was not counted as known | Medium | security | confirmed: `internal/observe/help.go` keeps the first name | fixed for comma-separated aliases. Other styles are a stated limit |
| 69 | Tools whose top-level help cannot be read lose authored checks | Medium | security | read in the report, not re-run | accepted: stated in U13, and the message says help was not read |
| 70 | The probe step could be read as allowing the whole call | Low | security | confirmed from the wording | fixed: KTD4 |

**Confirmation.** The same staff reviewer reread the changed text. Item 66 is resolved. Item 65 left one new Major, below, and no other Blocker or Major. The fix uses the reviewer's own wording and was not reviewed again.

| # | finding | severity | raised-by | verify | disposition |
|---|---|---|---|---|---|
| 71 | Nothing said when the new schemas' version values change, so live and replay records would fail from U9 to U11 | Major | staff | confirmed: the schemas fix the values, and the engine writes them as literals | fixed: U7, U9, U11 |

**Gate result:** every Blocker, Critical, High and Major is resolved in the plan. Nothing in the plan has been built.

## Review of the pull request

One reviewer, new context, checked that the four files are safe to publish and tested about 60 claims of the removal map against the code. Nothing private was found. The list of rules proven only by removed code was wrong: it held QE11 by mistake and missed five others. It was computed again from the ledger and is now 28, not 24. Two line references, the list of removed files and two asides were corrected as well.
