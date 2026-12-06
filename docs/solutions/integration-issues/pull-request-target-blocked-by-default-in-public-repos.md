---
title: The promotion check fails at startup because GitHub blocks pull_request_target in public repositories by default
date: 2026-12-06
category: integration-issues
module: github actions promotion workflow
problem_type: integration_issue
component: development_workflow
symptoms:
  - "The required `promotion` check ends in `startup_failure` with zero jobs on every push to a pull request"
  - "`gh run view` says the run likely failed because of a workflow file issue, although `.github/workflows/promotion.yml` is unchanged"
  - "The `ci` workflow, triggered by `pull_request`, starts and runs normally on the same pull request"
root_cause: config_error
resolution_type: config_change
severity: high
retire_when: "GitHub drops or reverses its default policy for pull_request_target in public repositories; check the 'Default policy for pull_request_target' section of GitHub's 'Securely using pull_request_target' page"
tags: [github-actions, pull-request-target, promotion, startup-failure, actions-policy, required-check]
---

# The promotion check fails at startup because GitHub blocks pull_request_target in public repositories by default

## Problem

The `promotion` workflow is a required check and runs on `pull_request_target`, so it uses the base revision's definition (see AGENTS.md, Checks). From 2026-12-02 it ended in `startup_failure` with no jobs on every push to a pull request. A required check that never starts blocks every merge.

## Symptoms

- Every `promotion` run on the pull request shows `startup_failure`, and its job list is empty.
- `gh run view <id>` says "This run likely failed because of a workflow file issue." The workflow file on `main` had not changed for weeks.
- The `ci` workflow (`pull_request`) runs on the same head.

## What Didn't Work

- Suspecting the pull request itself. The affected pull request was very large (thousands of files, millions of inserted lines), but size played no part.
- Suspecting the workflow file, its pinned actions, the repository's Actions permissions, or the branch ruleset. The pinned `actions/checkout` commit still resolved, and none of these had changed between the last success and the first failure.

## Solution

GitHub enforces a default policy, from 2026-12-02, that blocks `pull_request_target` workflows in public repositories that have no Actions event policy. This repository is public and had none:

```sh
gh api repos/{owner}/{repo}/actions/policies    # {"total_count":0,"policies":[]}
```

With the owner's approval, a repository Actions event policy was added that allows the events the repository's workflows use:

```sh
gh api -X POST repos/{owner}/{repo}/actions/policies --input - <<'EOF'
{"name":"allow-repo-workflow-events","enforcement":"active",
 "rules":[{"type":"restrict_action_events",
   "parameters":{"allowed_events":["pull_request","push","pull_request_target"]}}]}
EOF
```

Editing the pull request's description (the workflow also triggers on `edited`) started a new `promotion` run, which passed. The workflow itself stayed unchanged, so the check still runs `main`'s definition on every pull request.

## Why This Works

The default block applies only to repositories without an event policy. Once the repository has one, GitHub uses that policy instead of the default, and the policy names `pull_request_target`.

## Prevention

- The policy is an allowlist. A workflow triggered by any event it does not name, such as `workflow_dispatch` or `schedule`, will not start. Adding a trigger to a workflow means adding its event to the repository's Actions event policy, and that is a repository security setting for the owner to approve.
- When any workflow ends in `startup_failure` with zero jobs, read the repository's Actions event policies first (`gh api repos/{owner}/{repo}/actions/policies`, or Settings, Actions, Policies) before suspecting the workflow file.
- Do not move `promotion` to `pull_request` to get around the block: that would run the pull request's own definition, which is what the check exists to avoid.

## Related Issues

- AGENTS.md, Checks and How changes land: why `promotion` runs from the base revision's definition.
