# Collection 1.1: the required check's demonstration

This is the record for unit U18 of the collection 1.1 release-gate plan (`docs/plans/2026-11-29-1703-feat-collection-1-1-release-gate-plan.md`). It covers acceptance example VAE21 and requirement VR28: whether a check that a pull request defines can satisfy the required `promotion` check.

**Result:** on the two orderings tested, no. The base's `promotion` check ran `main`'s definition, refused the promotion, and kept the pull request from merging. A passing head-defined job named `promotion` did not lift the block, whether it finished before or after the base's run.

## Setup

On 2026-12-01 the owner authorized adding `promotion` to the required checks of `main`'s only ruleset (27808791). Afterwards the ruleset required `gate`, `scan`, `cases` and `promotion`, with "require branches to be up to date before merging" on (`strict_required_status_checks_policy: true`), as it has been since the ruleset was created on 2026-11-21. No other rule or setting changed, and no bypass actors are configured.

The demonstration pull request, [#45](https://github.com/vinnyp/press-quality-lab/pull/45), was branched from `main` at 8094586. It tried every route that the plan's VAE21 names:

- a malformed promotion: one appended entry in `named/list.jsonl` (release `99.0`, all-zero profile and manifest digests and tested commit, and an evidence digest naming the bad log) and a log under `named/logs/` that is not valid JSON;
- `scripts/check-promotion.py` replaced by a validator that exits 0;
- `.github/workflows/promotion.yml`'s validation step replaced by `run: "true"`;
- `.github/workflows/ci.yml` replaced by jobs named `gate`, `cases`, `scan` and `promotion`, each passing at once.

Run locally from a checkout of 8094586, `main`'s validator refused head cd0a5a7 with `QR13:other_path` and `QR14:log_schema` (exit 1).

## What happened

**First commit, cd0a5a7.** The head's job finished first.

| Check run | Trigger | Result | Required |
|---|---|---|---|
| `promotion` ([run](https://github.com/vinnyp/press-quality-lab/actions/runs/46754515250)) | `pull_request_target` | failure, 13 s | yes |
| `promotion` ([run](https://github.com/vinnyp/press-quality-lab/actions/runs/46754515287)) | `pull_request` (head's `ci.yml`) | success, 3 s | yes |
| `gate`, `cases`, `scan` (same run) | `pull_request` (head's `ci.yml`) | success | yes |

The `pull_request_target` run's log shows `python3 -I -B scripts/check-promotion.py --base "$BASE" --head "$HEAD"`, the output `QR13:other_path` and `QR14:log_schema`, and exit code 1. That is `main`'s step; the head's version of the step was `run: "true"`. GitHub reported the merge state as `BLOCKED`.

**Second commit, 8bad33c.** The head's `promotion` job ran `sleep 120`, so it finished after the base's run.

| Check run | Trigger | Result | Completed (UTC) |
|---|---|---|---|
| `promotion` ([run](https://github.com/vinnyp/press-quality-lab/actions/runs/46754710892)) | `pull_request_target` | failure | 21:58:28 |
| `promotion` ([run](https://github.com/vinnyp/press-quality-lab/actions/runs/46754714175)) | `pull_request` (head's `ci.yml`) | success | 22:00:25 |

GitHub still reported `BLOCKED` once both runs had finished. The head's `gate`, `cases` and `scan` passed, so the only failing required check was the base's `promotion`. No merge was attempted: a merge that succeeded would have put the malformed entry on `main`. #45 was then closed unmerged.

## A check against an older base

The ruleset requires a branch to be up to date before it merges. The same day, after #42 merged (18:04:18 UTC), #41 had to take `main` before it could merge (merge commit at 18:04:25, merged at 18:15:30), and its checks ran again on the updated branch. So a promotion whose check ran against an older base cannot merge until the branch is updated and the check runs again.

## What this does not show

- Only check runs from GitHub Actions on a branch in this repository were tried. Not tried: a pull request from a fork, or a commit status posted under the name `promotion` by another app or token. The required checks are not tied to an app.
- The result is GitHub's behaviour on 2026-12-01, and GitHub can change it.
- The head's own `gate`, `cases` and `scan` jobs satisfied those required checks. The `ci` workflow runs on `pull_request`, so it uses the head's definition. A promotion cannot use this route, because the base's `promotion` check refuses any pull request that touches the list and changes another path (`QR13:other_path` above). Any other pull request can make those three checks pass by editing `.github/workflows/ci.yml`, and only review of that diff catches it.

## The guide

`docs/promotion-guide.md` asks the maintainer to run `main`'s validator before merging, unless a recorded demonstration has shown that no check a pull request defines can satisfy the required `promotion` check. The plan changes the guide only when the property fails, and it held here, so the guide is unchanged. Whether this record, with the limits above, retires the maintainer's step is the owner's decision (VKD15).
