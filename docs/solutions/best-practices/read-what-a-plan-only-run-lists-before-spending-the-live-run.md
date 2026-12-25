---
title: Read what a plan-only run lists before spending the live run
date: 2026-12-25
category: best-practices
module: live grading
problem_type: workflow_issue
component: development_workflow
severity: medium
applies_when:
  - An approved live grade is meant to show what a new rule finds on a real subject
  - A subject file was moved to a new version of its format before a live grade
  - Live runs are limited in number or cost money
tags: [live-grading, plan-only, rows, hints, replay, workflow]
---

# Read what a plan-only run lists before spending the live run

## Context

After collection 1.4 was sealed, three real subjects were each graded live once, with the owner's approval for one run each. One purpose was to try 1.4's new rules on live data. The subject files were already in format version 1.3, and it was assumed that this was enough.

It was not. The files declared `rows` locations for the offline mode only. The live row count had nothing to read in any of the three runs, and empty answers could still earn credit. The plan-only runs made beforehand had shown this: each report listed 0 live row locations and most commands and tools as unproven. Only the call and cost totals were read.

The gap was closed in replay, without another live call, but a replay is weaker evidence. An edited check gets a new id, so a masked response can turn it red (finding FR-1 in `docs/specs/conformance-collection-1.4-findings.md`).

## Guidance

Before you use an approval for a live run:

1. Write down which rules the run is meant to try.
2. Run `--plan-only --json` and read the `listed` object in the report on the last line of standard error, not only the totals.
   - `rows`: with no entry in `locations`, the row rule reads nothing. `unproven` names what is left out.
   - `exclusions`: with no entry in `entries`, no `must_not_run` declaration is tried.
3. If a recording of the subject exists, replay it with the exact file you will grade live. A plan-only run starts no server, so its `hints` is `null`. The replay shows whether a tool's hints contradict the file.
4. Correct the file, then state the plan again. The approval covers the digest of the file.

## Why This Matters

A run that tries none of the new rules still exits normally and looks like a good result. The live grade is the step that costs calls and approval, and the steps that show the gap are free.

## When to Apply

- Before the first live grade under a new collection version.
- After any change to a subject file's `live` section.

## Examples

What the three plan-only reports held before the runs:

| Subject | Live row locations | Unproven, of those read |
|---|---|---|
| 1 | 0 | 55 of 65 |
| 2 | 0 | 146 of 190 |
| 3 | 0 | 105 of 114 |

The one red that came from our own file, two readers declared as writers, had also appeared in a replay made before the seal (`docs/plans/2026-12-24-conformance-1.4-change-list.md`, "The engine trial"). The corrected copy existed and was not the file that was graded.
