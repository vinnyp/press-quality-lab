# Plan review: phase 7 build plan (2026-12-17)

**Document:** `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`, reviewed at commit 73d1c6f8. The Product Contract was out of scope: it passed its own review and gate on 2026-12-16.

**Reviewers:** five Claude reviewers (coherence, feasibility, scope, security, adversarial) and one different-model pass, peer-staff-software-engineer-reviewer on agy (gemini-4-neon-high), rc 0. This is the different-model plan review `AGENTS.md` asks for before the phase is built.

**Follow-up:** one more Claude reviewer read U4, U7 and U11 to U17 against the code, without being told what the other model had found. Where it raised the same problem, the fix was applied. Where only the other model raised it, the fix went to the owner, although each was confirmed in the code.

The repository-state comparison around the round was clean.

## Applied

| # | Finding | Raised by | Verify | Change |
|---|---|---|---|---|
| 1 | No unit writes QL7's live-agent scorecard sentence or QL45's warning text | agy (QL7), follow-up (both) | Confirmed: neither text is in the code. QL7's shorter sentence for the scope `steering` is also missing under the scripted agent | U12 step 6 and a test |
| 2 | `trial-timeout` would reach `pql-relay`, which refuses unknown names; no unit passes it to the trial timer; a test pins the list of seams | agy, follow-up | Confirmed in `cmd/pql/live_seams_scripted.go`, `cmd/pql-relay/seams_scripted.go` and `cmd/pql/source_release_test.go` | U13 |
| 3 | The two live notices would land before `remote_writes`, against QL26's order | follow-up | Confirmed in `internal/plan/stated.go` | U12 step 2 and a test |
| 4 | The free rehearsal of smoke 1 has no capture to replay: the sealed ones list other tools | feasibility, agy | Confirmed: the rehearsal's subject serves `get_item` and `create_item` | U13 step 5, U21 step 5 |
| 5 | Claude Code is likely to update between U5 and the smoke runs, and the plan does not say what then | adversarial | Confirmed: the probe saw several versions within days, and a rerun of the check needs a new approval | U5 keeps the checked bundle; the smoke runs use it; U25 deletes it |
| 6 | Nothing checks that the subscription has room left before a paid run | adversarial | Confirmed: the plan only assumes it | U22's checklist |
| 7 | An absolute link into the installed bundle could count as staying inside, and the copy would then run the installed files | security | Confirmed as a gap in U3. It would break DAE2. The installed bundle has no links today | U3 |
| 8 | Nothing keeps the second smoke run's evidence out of review briefs and logs | security | Confirmed: DR11 covers only what is shown to the owner | U24 step 4 |
| 9 | The race-detector runs cannot happen in the gate, which turns cgo off | feasibility | Confirmed: `gate.sh` exports `CGO_ENABLED=0` and no workflow uses `-race` | Verification Contract |
| 10 | U3 has no mutation evidence, though it holds LS15's rules | coherence | Confirmed | Verification Contract and U3 |
| 11 | DAE11 and DAE12 are each split over two units that claim the whole | coherence | Confirmed | U3 and U12 labels |
| 12 | "Before any driver code exists" is untrue: U2 and U3 come first | coherence | Confirmed | Assumptions |
| 13 | The compatibility test runs in every `go test` step, so the gate must clear its variable before all of them | agy, follow-up | Confirmed. agy's further claim, that `TestGateExecutionControls` would fail, does not hold when the variable is cleared at the top | U4 step 1 |
| 14 | The fake Claude Code does not answer `--version`, and the scripted build would still ask the live agent's script for its sampling | follow-up | Confirmed | U13 step 2, U12 step 4 |

## Applied with the owner's approval

Only the other model raised these. Each was confirmed in the code, and the owner approved all seven on 2026-12-17.

| # | Finding | Verify | Change |
|---|---|---|---|
| P1 | The trial store masks a secret as `pqlmasked` and a number. QL23 asks for asterisks outside a recording set | `internal/store/trials.go` calls `RecordingField`. 30 sealed case files hold runs of asterisks and none holds `pqlmasked` | U11: mask with asterisks in the trial store, and keep the spans its scan needs |
| P2 | With a separate masker, the store would miss values learned during a run: credentials the subject's API issues, and each trial's helper token | `cmd/pql/live_source.go` and `cmd/pql/steering_trial.go` add those to the subject's masker only | U11: the store applies both maskers, the subject's and the Claude credential's, with a test for each kind of value |
| P3 | One flag says whether evidence came after a trial's end, shared by six rows, and `record_bound` is fixed as before it. A late row can change the end of an earlier one | `internal/steering/decision.go`. `json-shapes.md` §20 keeps the end the trial had | U7: add that file, and record the timing for each row |
| P4 | Planning against a copy of the whole store puts the pending approval in the copy, so the real run refuses it as `nonce_unknown` | Approvals and trials are siblings under one root, and a live run cannot name another trial store | U14: copy and restore only the trial part of the store around planning |
| P5 | The corpus runner does not map live paths, digests and process ids to their stand-ins, set the Claude credential, or read the live store's location | `internal/corpusrunner/steering_values_test.go` and `steering_walking_test.go`, against `corpus-inputs.md` "Live-driver values" | U14: name the three changes and test the mapping |
| P6 | Cases 238 and 244 need the fake API to issue a credential while the call is in progress. A change to the subject alone cannot do that | Both cases use the default fake API, which issues none | U15: the runner's API issues it and holds that reply until the call has started |
| P7 | A copy changed before the run loses its cause on one path, so it would still count as an engine fault | `classify` in `internal/grade/grade.go` keeps a plan fault's cause for QE16 only, and `cmd/pql/live_source.go` returns QL21 | U17: keep the cause for QL21 and test both paths |

## Not taken

| Finding | Raised by | Reason |
|---|---|---|
| Raise the $15 cap, because two trials with no reported cost end a run | adversarial | The owner set the cap with that limit stated in DR10. The smoke runs do not set out to cause such endings, and a timeout stops the phase anyway (DR14) |
| Re-check the whole copied bundle before each trial | security | DR4 settles what the digest covers, and the guide says so. U1 records what macOS does with an altered copy |
| Reword DKD4, because released builds accept live steering in PR4 | coherence | It is a product decision, and the Planning Contract's table gives the exact point |
| List the audit files in U25, and pin DR20's test names | agy | U25's steps already name the audit files. Mutation evidence covers DR20 |
| Keep standard input open after the prompt | adversarial | KTD9 gives the evidence for closing it, and what happens if smoke 1 contradicts that |
