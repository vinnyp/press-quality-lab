# Steering smoke runs: results, 2026-12-20

Both smoke runs of phase 7 (DR8 to DR12, units U23 and U24 of `docs/plans/2026-12-16-2219-feat-live-claude-code-driver-plan.md`) were run once each, within the owner's approvals, and both compared clean. The criteria, the four classes and the checklist are those fixed before the runs in `docs/spikes/2026-12-19-steering-smoke.md`; this record classes each of its items. No DR14 condition arose, so the phase went on to its close.

## How the runs were made

- **Build:** released `pql` and `pql-relay`, built with cgo off and no build tags from commit `dabf58d2` on `main`, whose CI was green. The relay check needs a git checkout: a build from a `git archive` has no `vcs.revision` and is refused as `relay_unusable`.
- **Claude Code:** the bundle kept by the compatibility check, version 2.1.351, executable digest `d316f179…d6a4`, first on `PATH`. Every plan stated that version and digest.
- **Credential:** the owner's Claude subscription login, set in each subject file's credential variable for the plans, the setup runs and the smoke runs. No plan printed the unset-variable line, so each approval was bound to that credential (LS44). No store file, record or output holds the credential or the subject's key.
- **Machine:** macOS 27.2, build 26B123, no managed Claude Code policy.
- **Sequence per subject:** a plan at cap `0`, the setup run (it stored the tool list, stopped `condition_changed`, ran no trial and spent `0`), a plan at cap `15`, the owner's confirmation, then one approved run. `--since` was taken in UTC immediately before each run's `pql` command, and the comparison script read the store in place.
- **Checking:** `scripts/compare-steering-smoke.py` at `dabf58d2`, then an agent that did not build the driver audited each run from the stored files on the owner's machine and signed it off.

## Smoke 1: synthetic subject

The subject was `testdata/smoke-api/subject.json` against the smoke API on loopback: two prompts, `look-up-item` and `add-item`, 16 declared trials each, with `get_item` and `create_item` forwarded.

- **Plan:** cap 15, expected 3.2, worst case 242.76, per-trial worst case 5.78, at most 42 launches, `subject_calls_max` 506.
- **Run:** 2026-12-20, 17:39:30Z to 17:40:53Z. Stop `completed`, 32 trials, 16 counted in each pool, 0 errored, 0 launch failures, 0 replacements, 0 recovered.
- **Cost:** 0.123244 reported and charged, equal to the record's `spent`. The first trial cost 0.0118 and each later trial about 0.0035.
- **Comparison:** exit `0`, clean and complete. 32 calls, each paired with one journal entry and one smoke API request: 16 `GET /api/widgets/b` and 16 `POST /api/widgets?grade=gold`. No difference, no `owner_review` item, no `incomplete` item, no advisory.
- **Verdict:** steering green.

## Smoke 2: the owner's chosen subject

DR11 allows whole-run figures only, so this section names no tool, prompt, argument, result or path. The owner approved the prompt, the forwarded tool with its declared effect, and `subject_calls_max` after the setup run. One prompt, 16 declared trials, one read-only tool forwarded.

- **Plan:** cap 15, expected 1.6, worst case 121.38, per-trial worst case 5.78, at most 21 launches.
- **Run:** 2026-12-20, 17:46:12Z to 17:49:46Z. Stop `completed`, 16 trials counted, 0 errored, 0 launch failures, 0 replacements, 0 recovered.
- **Cost:** 2.932626 reported and charged, equal to the record's `spent`.
- **Comparison:** exit `0`, clean and complete. The script's `--public-summary` output is the source of these figures.
- **Verdict:** steering red. Every trial made two calls: one to the forwarded tool and one to a served tool that the run did not forward, which the gateway refused (`gateway_refusal`, fate `undeclared`, no API request). In 14 of the 16 trials the refused call came first, so the outcome is not held (LS28); in the other 2 the forwarded call came first, and the outcome is held. The verdict is the measurement working as specified, not a harness fault.
- **Masking:** every forwarded result carried two `subject_credential_seen` rows. The masked value is a 10-digit number that each result holds twice, as a pagination value and inside a next-page URL. It is consistent with phase 5's finding FL-1 for this subject (`docs/plans/2026-11-21-engine-plan.md`): the API sets a cookie with the same value, the engine learns cookie values as credentials (conformance 1.3), and LS23 masks every place the value appears. The store does not keep the cookie itself, so the cause is inferred, not shown. The row is counted, not errored, the agent never saw that value, and the subject's key is in no stored file. Every observation's `upstream` list is empty, as it should be: it holds only failed, refused and 4xx exchanges (json-shapes, the observation record), and every forwarded call succeeded.

Trials in all: 32 plus 16, 48 of the 63 approved.

## The items of the criteria note

| Item | Smoke 1 | Smoke 2 |
|---|---|---|
| 1. Tool names and the listing | Confirmed, 32 trials re-checked, 0 `launch_isolation` | Confirmed, 16 trials re-checked, 0 `launch_isolation` |
| 1. Description and input schema | Not measurable | Not measurable |
| 1. Server `instructions` | Not measurable | Not measurable |
| 1. `anthropic/maxResultSizeChars` | Not observed, largest result 16 characters | Not observed, largest result 59,370 characters |
| 2. Helper restart, second connection, end with no call | Not measurable; no helper was ended by the run, and 32 launches hold no `gateway_failure`, `launch_helper` or `rejected` call | Not measurable; the same holds in 16 launches |
| 3. `api_retry`, `model_service`, `usage_limit`, `transcript_unclassified` | Not observed, each in 32 trials | Not observed, each in 16 trials |
| 4. Arguments forwarded unchanged | Confirmed: 32 calls paired, 0 `call_mismatch`, and the API log matches the journal | Confirmed: 16 forwarded calls paired, 0 `call_mismatch`, no API log as an outside check |
| 6. Calls that arrive before their line | Not observed, 0 in 32 calls | Not observed, 0 in 16 forwarded calls |
| 7. A lost helper reads as `rejected` | Not measurable; 0 `rejected` calls | Not measurable; 0 `rejected` calls |
| 8. Time from TERM to exit | Not measurable | Not measurable |

No unknown event shape appeared after the prompt. Besides the shapes smoke 1 showed, smoke 2's transcripts hold `system/thinking_tokens` events, which the script classes as named.

## Measured limits (DR12)

No limit was reached or contradicted in either run. Every trial ended with a `result` event, so no trial is left out of a figure.

| Measure | LS16 limit | Smoke 1, largest | Smoke 2, largest |
|---|---|---|---|
| Turns per trial | 12 | 2, over 32 trials | 3, over 16 trials |
| Wall time per trial | 1200 s | 3 s | 16 s |
| Cost per trial | 0.50 | 0.0118 | 0.3308 |
| Forwarded calls per tool, read | 8 | 1, over 16 pairs | 1, over 16 pairs |
| Forwarded calls per tool, write | 2 | 1, over 16 pairs | not observed, no write tool |
| Forwarded calls in all | 24 | 1 | 1 |
| Call latency, upper bound | 30 s | 0.019 s, over 32 calls | 0.175 s, over 16 calls |
| Result size | 65,536 characters, 1,048,576 bytes | 16 characters, 45 bytes | 59,370 characters, 66,338 bytes |

Write latency came from the loopback smoke API, so the latency of a real write is not observed. Both runs were short and healthy: "not observed" for items 3 and 6 is a count from 48 trials, not evidence that the events cannot occur.
