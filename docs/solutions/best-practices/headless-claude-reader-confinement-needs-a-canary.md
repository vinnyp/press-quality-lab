---
title: A headless Claude Code reader is confined only if a canary read outside its folder is refused
date: 2026-12-22
category: best-practices
module: steering grade hand read
problem_type: best_practice
component: tooling
severity: high
applies_when:
  - Running a headless `claude -p` process that must read only one folder, such as the reader of a steering grade's hand-read sample (KTD13 of the phase 8 plan)
  - Writing a settings file with path-scoped `Read`, `Glob` or `Grep` permission rules for a headless run
  - Passing `--allowedTools` to a run that also relies on path-scoped permission rules
tags: [claude-code, permissions, confinement, headless, reader, false-green, canary]
---

# A headless Claude Code reader is confined only if a canary read outside its folder is refused

## What happened

Phase 8 (`docs/plans/2026-12-21-1429-feat-first-real-steering-grade-plan.md`, KTD13) had a separate headless Claude Code process read the extracted trials of the hand-read sample. The plan states the reader's confinement: a private settings file allows only read tools and denies reads outside the extract folder. As built, the file has no read deny rule; outside reads are refused because `dontAsk` mode refuses every tool use its folder-scoped allow list does not name. The reader holds private trial content, so a reader that can open files elsewhere on the machine breaks that rule.

Claude Code 2.1.354 behaved like this on macOS:

1. **Path-scoped allow rules plus `--allowedTools`.** The settings file allowed `Read(./**)`, `Glob(./**)` and `Grep(./**)`. The command also passed `--allowedTools Read Glob Grep`. A canary file one level above the folder was read, both by relative path and by absolute path. The flag granted the tools outright, so the path-scoped allow list confined nothing.
2. **Absolute-path deny rules.** An earlier settings file also denied `Read(/**)` and `Read(~/**)`. With them, the reader's output held no JSON array at all, which suggests the deny rules matched the folder's own files too. After they were removed, in-folder reads worked.
3. **What confined it.** The settings file allowed only `Read(./**)`, `Glob(./**)` and `Grep(./**)`, denied the write, shell, web and agent tools, and set `disableAllHooks`. The command passed no `--allowedTools`, but did pass `--permission-mode dontAsk`, `--setting-sources ""`, `--strict-mcp-config`, `--no-session-persistence` and `--disallowedTools` for the same write, shell, web and agent tools. The process ran from inside the extract folder. The control then read the in-folder file and refused both canary reads.

The first version would have looked correct from its output: every reader record passed the check mode, and nothing in that output shows what else the process could open.

## Guidance

- Never pass `--allowedTools` for a tool whose scope depends on path-scoped permission rules. Name the tools only in the settings file's `allow` list, scoped to the folder, and run in `dontAsk` mode so anything outside the list is refused rather than asked about.
- Do not add absolute-path deny rules such as `Read(/**)` to fence a folder in. Rely on the scoped allow list in `dontAsk` mode.
- Prove the confinement before any real run, and again after any change to the flags or the settings file. Run the same command in a throwaway folder that holds one in-folder file and one canary file outside it. Ask the process to print the in-folder file and the canary by relative and absolute path. The run counts only if the in-folder file is printed and the canary text appears nowhere in the output.
- Run the real reader only after the control passes, and keep its result with the run's private evidence.

This confinement rests on Claude Code's permission rules, not on an operating-system sandbox, so the canary control is the only evidence it holds for the installed version. Run the control again whenever Claude Code is updated.
