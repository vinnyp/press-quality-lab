# Phase 7 live Claude Code driver: design bake-off

**Outcome: selected.** Design A, with parts of B and C and one rule added after judging. Nothing here changes the requirements in `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`. This record is input for the implementation plan, not a second plan.

One premise is still unproven, for every design: that a copied macOS app bundle can run a full Claude Code session. Only `--version` has been run from a copy. DR1's check settles it before the driver is built, and the work stops if it fails.

## Brief

Three designers worked separately on how to build all of the plan's requirements. Fixed for all three: the requirements, the sealed specifications, the owner's rulings (the whole bundle is copied; one setup run and one smoke run per subject; the corpus rulings of DR7) and the frozen dependency list of DR21. The comparison covered hard constraints, feasibility in the code as it is, how much of the real driver the 64 cases exercise, order of risk, effect on phase 6, quality of the smoke evidence and maintenance.

No Claude Code trial and no live API call was made.

## The candidates

| | A | B | C |
|---|---|---|---|
| Model | claude-opus-5-5 | gemini-4-neon-high | claude-sonnet-5-5 |
| Code layout | pure rules in `internal/steering`, process in `internal/unconfined`, files in `internal/throwaway` | the same split | pure rules in `internal/agent`, process and files in `cmd/pql` |
| Phase 6 trial loop | one loop, refactored in its own pull request | one loop, changed in the driver's pull request | a second live branch |
| Fake Claude Code | inside a synthetic app bundle, configured by a file in the bundle | a bare executable, configured by a file found above `HOME` | inside a synthetic app bundle |
| Cases 238, 239, 241, 243, 244 | temporary copy of the subject's source plus one file | a wrapper server | a new tagged file beside the sealed source |
| Released build accepts the live agent | after the cases pass | before most cases run | after the cases pass |
| `internal/steeringprobe` afterwards | reduced to the compatibility check | deleted | deleted |

## The selected design

**Layout (A and B).**

- `internal/steering`: the renderer for LS16's arguments and LS17's environment, LS18's proof returning every row, and the stream parser. Pure.
- `internal/unconfined`: the driver, implementing `agent.Agent`. It already starts `pql`'s other unconfined processes.
- `internal/throwaway`: the bundle copy, trial directories and managed-policy reads. It takes the user name as a parameter, because importing `os/user` there changes the frozen list.
- `cmd/pql`: wiring only.

**Trial log (A, with the added rule).** One locked log takes stream lines and journal entries. The gateway calls the driver when a tool call arrives and again when it completes.

- **On arrival, before the call is forwarded,** the driver reads and parses everything Claude Code has already written. If that stops the trial, the call is not forwarded.
- **On completion, before the result is returned,** the driver scans the arguments and the result and appends the journal entry. If that stops the trial, the result is not returned.

**Credential (A and B).** The Claude credential has its own masker, used by the driver and the trial store and never given to the gateway. It joins the approval bindings only after the subject's own checks have run, and it never joins the bindings that reach the subject or the relay.

**Corpus (A).** The fake runs from a synthetic bundle, so the cases exercise bundle detection and copying. Its accepted arguments and environment are written from the specification, not taken from the renderer.

**Tests (A and C).** Tests read the expected values from the sealed tables where they can. Each guarded rule has a paired mutant that must fail.

**Compatibility check (C's placement, A's contents).** An opt-in test in `cmd/pql` that uses the production code, reports every row and refuses a sixth start. It stays after the phase so it can be rerun under a new approval. `internal/steeringprobe` is deleted in the closing pull request (B and C).

**Smoke evidence (A and B).** A small test program serves the fake API on a free loopback port and stays up across the setup run and the smoke run. A separate script, written by someone who did not build the driver, compares the stored trials with the API's own log.

**Standard input (B).** The driver closes it after the prompt, as the phase 6 probe did on 2.1.346. If smoke 1 shows calls cut short, it stays open until the result.

### Order of work

1. `--version` on altered bundle copies. No code.
2. Pull request: pure rules, bundle copy and compatibility check. Run DR1, then record DR2's note. **Stop if it fails.**
3. Pull request: refactor the trial loop only. Phase 6's cases must pass unchanged.
4. Pull request: driver, fake and the cases that need no special subject. The released build still refuses the live agent.
5. Pull request: the remaining cases, case 148's seam and the released build's acceptance together, then LS37, DR16, the errata entries and the guide.
6. Scoring of M66 to M70 by someone who did not build the driver.
7. Pull request: the smoke API, the comparison script and DR13's written criteria.
8. Setup run and smoke 1, compared before anything else is spent. Then the owner's decision on smoke 2.
9. Closing pull request.

C's smaller slices are worth using inside steps 2 and 4 if a pull request grows too large to review.

## Existing code the plan must handle

Each was checked in the code during this run, except where marked.

| Where | What happens if it is missed | Found by |
|---|---|---|
| `cmd/pql/steering_run.go:314` sends build id `"pql"`; the helper sends its real identity | every live launch fails as `launch_helper` | A, B |
| `internal/grade/grade.go:546` reads an agent script for any agent when the scripted hook is set | every live case is refused as `agent_script_unreadable` in a scripted build | judge |
| `internal/grade/grade.go:694` reads the stored list and trials only when that hook is set | a released build never sees its own trials | A |
| `cmd/pql/steering_decision.go:126-139` marks stream evidence as found after the end | a trial stopped midway is not recorded as `harness_stop` | A |
| `internal/grade/grade.go:996-998` copies every approval binding to the subject's bindings | the Claude credential reaches the subject and the relay | A, B |
| `internal/grade/live_front.go:135-141` requires synthetic values for every binding on a loopback origin, and `:382-389` passes every binding to the recording check | a run against the fake API is refused if the Claude credential is added too early | judge |
| `cmd/pql/steering_run.go:195` and `internal/grade/grade.go:676` share one masker between the gateway and the store | the gateway holds the Claude credential, against LS23 | B |
| `cmd/pql/steering_run.go:395` masks call arguments with that same masker | once it is split, this call needs the store's masker | judge |
| `internal/plan/stated.go:336-348` adds no `steering_trials_spend` or `steering_data_to_model` notice | plan comparisons fail, as in case 098 | B |
| `internal/corpusrunner/steering_walking_test.go:301-326` isolates the planning step only through `--trial-store`, which live cases do not pass | the planning step repairs seeded crashes before the measured step | judge |
| Case 148 is a phase 6 case that already runs | it fails in any pull request that accepts the live agent without its seam | judge |
| `trial-timeout` is declared but not implemented | cases 105 and 191 cannot run | A |
| Cases 118, 226 and 228 wait out 30-second bounds, in two output forms | their CI shard needs the room (read by the judge, not timed) | A |
| `internal/importguard/pr16_safety_test.go` pins a digest for each test file that starts processes | the gate fails on each new or changed one | B |

The driver must also report no cost for a trial that ends in `timeout` or `no_result`. The scripted agent does this itself, so the loop does not.

## Independent assessment and reconciliation

The judge (gemini-4-neon-high) wrote no candidate and saw the designs under neutral numbers, without the coordinator's view. It is the same model family as design B's author, and the coordinator is the same family as design A's, so neither preference was counted as a vote.

The judge chose B as the base, then asked for A's fake, A's loop fix, A's renderer and A's order of pull requests to be added to it. The combined design is nearly the same as the one selected here. The differences were settled as follows.

| Judge's point | Checked | Result |
|---|---|---|
| A breaks DR21 by importing `os/user` | A never proposes the import; it does not say where the user name comes from | Not a violation. B's rule adopted |
| A's shared masker breaks LS23 | A says the credential "joins the masker", and the gateway uses that masker | Correct. B's separate masker adopted |
| B alone has no violations | The judge's own list gives B an unfixed `harness_stop` defect, and B opens the released build before case 148 is wired | Not supported |
| Delete the probe package; use a free port | Nothing in the requirements needs either kept | Adopted |

A is the base because its sequence and corpus carry over whole, while B's main contributions are additions to it.

**Rejected:** C's second live branch (two trial loops to keep in step) and its process start in `cmd/pql` (it bypasses the root and inherited-file checks in `internal/unconfined`); B's bare fake (no case would copy a bundle) and its single large driver pull request; A's shared masker and fixed port.

## Verification

**The case that breaks every candidate.** Claude Code writes a line that stops the trial, such as one holding its own credential, and that line also calls a tool. The sealed oracle marks the call `unsent`: it must not reach the subject. Claude Code's output and the gateway's socket are separate channels, so the call can reach `pql` first. None of the designs, nor the judge, prevented that. A small two-process model measured it, 400 trials for each rule:

| Rule | Calls wrongly forwarded | Journal entry logged before its line |
|---|---|---|
| Take events as they arrive | 379 | 379 |
| Read waiting output when the call completes | 395 | 0 |
| Read waiting output when the call arrives | 0 | 0 |

In a longer run of 20,000 calls, taking events as they arrive put 63% to 66% out of order, and reading first put none out of order. The same order matters to the corpus: 29 of the 64 cases expect a transcript with journal lines in it. The model leaves out the helper process and the subject's reply time, so it overstates how often this happens, not whether it can. It ran on macOS only, without competing load. A run under load did not finish and was stopped.

The rule works when the agent writes its line before it makes the call. The fake will do so. Whether Claude Code always does is not known; if it does not, the transcript still records the order `pql` saw, as `json-shapes.md` requires.

**Other checks.**

- **Dependency list.** Adding the selected design's imports to a scratch copy left `go list -deps` unchanged. Adding `os/user` to `internal/throwaway` changed it.
- **The five special cases.** A copy of the sealed subject's source plus one extra file built, and answered a tool call with a raw protocol error that the sealed form cannot produce. The other four behaviours use the same hook and were not built.
- **Bundle size.** The installed bundle holds 4 files and no links, about 315 MB, so DR4's link rule does not block it today.
- **Repository.** It was unchanged before and after the designers and the judge ran.

**Still needed.**

| Evidence | From | If it fails |
|---|---|---|
| A copied bundle runs a full session, and LS18's fields still hold | DR1's check | stop; the owner rules |
| Closing standard input does not cut calls short on current versions | smoke 1 | keep it open until the result |
| Claude Code does not restart its helper in normal use | DR1's check | trials would error as `gateway_failure`; the owner rules |
| The order in which Claude Code writes a line and makes its call | smoke 1 | recorded, no change |

**One question for the owner, answered.** LS16 lists the helper's arguments as socket, token, build id and frame bound. LS17 also makes the helper refuse the declared credential variable, so it needs that name; the existing `--credential-env` flag supplies it. The owner ruled on 2026-12-16 to keep the flag and add a line to the steering 1.0 errata.

## Participation

Three designers were launched and all three finished; the one recovery launch was not used. One judge ran once. The designers finished within about 10 minutes of the start and the judge took about 6 minutes. Model usage was not recorded.
