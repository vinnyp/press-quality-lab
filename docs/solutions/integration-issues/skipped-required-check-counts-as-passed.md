---
title: A required check skipped by a job-level if counts as passed, so skipping CI on drafts lets an unevaluated head merge
date: 2026-12-06
category: integration-issues
module: github actions ci workflow
problem_type: integration_issue
component: development_workflow
symptoms:
  - "A draft pull request's `gate`, `cases` and `scan` show as skipped, and GitHub's merge box treats them as satisfied"
  - "Right after `gh pr ready`, `gh pr merge --squash --match-head-commit <head>` would succeed before the ready-for-review run's jobs appear"
  - "A push to a draft and `gh pr ready` seconds apart can end with a non-draft pull request whose required checks are all skipped"
root_cause: wrong_api
resolution_type: config_change
severity: high
tags: [github-actions, required-check, draft-pull-request, skipped-check, concurrency, false-pass]
---

# A required check skipped by a job-level if counts as passed, so skipping CI on drafts lets an unevaluated head merge

## Problem

Drafts are pushed often, and the `ci` workflow's `cases` job is expected to grow by 20 to 60 minutes once the live corpus runs. To spare that wait, PR #53 first gave `gate`, `cases` and `scan` a job-level `if` that skipped them on draft pull requests. Its `AGENTS.md` sentence called that "safe only because a draft cannot be merged". A peer review before merge showed the belief was wrong.

## Root cause

GitHub concludes a job skipped by a job-level `if` as **success**. Required checks are judged per head SHA, from the newest run of each check name. Two routes follow:

1. **The window after "ready".** The draft-time `synchronize` run left skipped (passing) `gate`, `cases` and `scan` on head H, and `promotion` had passed on H too. When the pull request is marked ready, the `ready_for_review` run's jobs reach H only after Actions creates them, which takes seconds and sometimes minutes. Until then every required check on H reads as passed, so a merge succeeds. A scripted ship step (`gh pr ready N && gh pr checks N --watch --required && gh pr merge …`) can do exactly that, because `gh pr checks` does not count a skipped check as a failure.
2. **A stale draft flag.** The draft flag comes from the event payload, not the pull request's current state. If a `synchronize` event carrying `draft: true` is queued after the `ready_for_review` event for the same head, the workflow's `cancel-in-progress` cancels the ready run, and the later run skips its jobs. The pull request is ready, its required checks are skipped and count as passed, and no further run comes until the next push.

That breaks the repository's rule that a check which could not evaluate its subject never reports a pass (`AGENTS.md`, Tests).

## Solution

Do not skip a required job. Make it fail on a draft instead (PR #53):

```yaml
jobs:
  gate:
    runs-on: ubuntu-24.04
    steps:
      - name: Refuse a draft pull request
        if: github.event_name == 'pull_request' && github.event.pull_request.draft
        run: |
          echo "draft: not evaluated; mark the pull request ready for review to run CI"
          exit 1
      # ...the real steps follow, unchanged
```

A draft's own runs now end red in seconds. The post-ready window shows failed, then pending, never passed. The stale-flag race ends with failed checks on a ready pull request, which blocks the merge instead of allowing it. Push runs skip the refusal step, because its first clause is false, and run in full.

A re-run of a failed draft run reuses the original event payload, so it still sees `draft: true` and fails again. Recovery is a new push, or converting to draft and marking ready again (`AGENTS.md`, Checks).

The same change tightened the `main` ruleset: squash merges only, and the four required checks pinned to the GitHub Actions app, so a status with the same name from another source cannot satisfy them.

## Prevention

`TestCIWorkflow` in `internal/docrefs/workflow_test.go` holds this for `ci.yml`. It requires the refusal step as each job's first step, spelled exactly. It rejects a job-level `if`, `concurrency`, `continue-on-error` or `defaults`, and any top-level key other than `name`, `on`, `concurrency`, `permissions` and `jobs`. The test covers `ci.yml` only. Any other workflow that runs a required check must not skip it on a condition either: fail it in a first step, or leave it running.
