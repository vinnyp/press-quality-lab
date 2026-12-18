# Steering collection specification 1.0: errata and notes

The files in `steering-collection-1.0/` are sealed and are not edited. LS0 (`steering-rules.md`) lets an erratum make only an editorial correction, one that changes no verdict, stop, exit code, stored byte or stated plan; any other change is a new version in a new folder, ratified by the owner. This is the dated note for corrections and notes on version 1.0. The seal note is `steering-collection-1.0-seal.md`.

Nothing here changes a rule of 1.0, a public case, or what the engine records or exits with for any case of the corpus. Where an entry and a binding rule appear to differ, the rule is right.

The specification was sealed on 2026-12-16.

## 2026-12-16

### E-1. The private half's expected records, corrected

The seal note gives the private half's digest at the seal as `24b907f13eb5358b4e6a6f42d88d1c2dc0b38a16e459eee3c1b1cb1c2c4c29bf`, over 198 files. After the corrections below it is `e5591464e4ad2185259a1d89b14ecf7e29a8daa6e22af7c94980dbfd679fb737`, over 194 files, by the same recipe: the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path. The private half now holds 47 cases (41 in steering format and 6 conformance 1.3 derivation-only cases) and its catalogue of 73 seeded mistakes.

**How they were found.** The re-check recorded in the seal note runs the kit's runner checks over each private case and validates the conformance 1.3 cases against 1.3's case schema. It never runs the engine on a case, so it cannot see an expected record that the engine, following 1.0's text, does not produce. Scoring the private half against the merged build (plan U22) ran every private case through the engine, and the engine disagreed with two groups of expected records. In the first group the engine follows the text and the expected records do not; in the second, no engine could match the expected outcome:

1. **LS35, 5 conformance 1.3 cases.** Each case requests a live scope that names steering, and its run is refused or ends before the plan is stated. LS35 puts `steering` in the report of every such run, `null` here, and 1.3's QL60 report carries it. The expected reports left the member out. It was added.
2. **1 conformance 1.3 case.** The case expected an outcome that 1.3's case format cannot express, so no engine could match it. It was removed. Its catalogue entry now names no case; a public engine test still catches the mistake it seeds.

No catalogue entry changes which mistake it seeds, and no remaining case changes its purpose.

The owner approved these corrections on 2026-12-16.

### E-2. An earlier pool's `judged` in a run whose judge does not run

LS36's steering lines list "each earlier pool of a prompt in the file that the run does not judge" with ` not judged`. Read alone, the phrase could cover every earlier pool of a run whose judge does not run: the plan-only run, a run refused after the plan is stated and an `interrupt` stop. The binding text fixes the other reading, and the kit's oracle agrees. LS36 labels as not judged "each one LS10 left out", and `json-shapes.md` §23, which binds as part of LS34, makes an earlier pool's `judged` `false` "when LS10 left the pool out". The oracle computes LS10's kept set in every run with a frozen list, these included. An earlier pool that fits under LS10's bound is `judged: true` and gets no ` not judged` line, whether or not the judge runs. A stop with no frozen list arises only in a first run (LS31), which runs no trial and stores no pool (SR30 in `readings.md`, LS40, LS45), so it lists no earlier pool.

Before pull request #75, the engine computed LS10's kept set only just before the judge, so every earlier pool in a run whose judge does not run was listed as not judged. No public case has such a pool; a private plan-only case does. Pull request #75 computes the kept set in every run with a frozen list, as the oracle does.

Earlier the same day the owner had ruled, on a question that quoted only LS36, that a plan-only run judges no earlier pool. Once LS36's other clause, §23 and the oracle were put to the owner, the owner withdrew that ruling on 2026-12-16 and ruled that `judged` follows LS10 in every run, as the oracle computes. The private case's expected result is again the one the oracle gives, and the kit's own checks find no difference between them.

**A store no run makes.** A store that holds pools but no frozen list cannot come from a run (LS31, LS40); engine tests build one by hand. On such a store the oracle builds no prompt checks, so besides the earlier-pool lines it lists every stored pool in §21's form as not judged. LS7 puts one prompt check for each prompt of the file in every live steering run's required set, and the engine follows LS7, listing only pools of prompts no longer in the file. No case reaches this input, so the difference changes no case. It is recorded here and was reported to the owner with the pull request that adds this entry, not settled in the engine.

## 2026-12-17

The entries below record the owner's readings of 2026-12-17 for five inputs that the sealed text does not decide on its own. Phase 7's second pull request found them while building the trial loop. Each entry names the input, the readings and the one the engine follows.

### E-3. A relay fault on a trial's segment outside a tool call

A request on the trial's relay segment can fail inside the relay itself: the relay could not build the upstream request, or could not hand over the exchange's report. The relay keeps running, so `relay_failure` (the relay ends, or sends a message `pql` cannot read) does not apply. The subject sees an answer the API never gave. Inside a tool-call window such a fault fails the gateway's call and is `gateway_failure`; in the lifetime window (LS25), outside every call, LS30 names no row. The readings were `gateway_failure`, no row, or a run-level fault after conformance 1.3 QL36. The owner chose `gateway_failure`: the gateway's subject was not served as the API would serve it. Like any trial row after the prompt, it stops the trial at once when `pql` learns of the fault (LS30, "Stop at once").

### E-4. The stop kind when `request_bound` and an earlier run-level row hold together

LS31's order puts `request_bound` before `run_error`. LS30's row order puts `claude_credential_seen` and `relay_failure` before `request_bound`, and the kit's oracle derives the stop from the trial's errored row alone (`errored_row` and `trial_stop` in `oracle.py`), so a trial holding `relay_failure` and `request_bound` stops the run as `run_error`. The owner chose the oracle's reading: LS31's order applies to the stop kinds of the trial's errored row. The engine follows the oracle.

### E-5. An operator interrupt after a trial has its end

LS30 gives `operator_interrupt` for "an operator interrupt reaching `pql` during the trial". An interrupt can arrive after the agent has reported its end, while `pql` is still stopping Claude Code and the subject's server. The readings were that teardown is part of the trial, so the trial is errored, or that it is not. The owner chose the second: a trial whose end is fixed keeps that end and is stored, and the run stops with the stop kind `interrupt` (LS31). An interrupt before the end is `operator_interrupt` as before.

### E-6. A helper that disconnects before the trial's end

The gateway's helper can close its connection cleanly during a trial and not connect again. Claude Code then has no tools for the rest of the trial. LS24 makes a second connection `gateway_failure`, and LS30's `gateway_failure` covers a gateway that fails to serve a request; neither names a connection that simply ends. The readings were no row, so the trial is scored on what the agent did without its tools, or `gateway_failure`. The owner chose `gateway_failure`: the agent lost its tools for a reason on the harness side. A connection the agent closes after reporting its end is teardown and adds no row.

### E-7. A tool call before the prompt-sent mark

LS24 step 7 serves `initialize` and `tools/list` during a launch. LS21 forwards "every other call" without naming a phase, and LS30's `launch_helper` lists other evidence (no correct hello, a refused environment, a second connection). The owner chose LS24's reading: a `tools/call` that arrives before the prompt-sent mark is not sent to the subject, and the launch fails at step 7 as `launch_helper`. No prompt is sent.

### E-8. A helper that closes as Claude Code exits

Claude Code can exit on its own with no final result while its gateway helper, its child, closes its connection at the same moment. E-6 makes a helper lost before the trial's end `gateway_failure`; LS30 makes an exit with no result the end kind `no_result`, row `transcript_truncated`. The owner chose Claude Code's own exit: when the helper's connection ends before the trial's end, `pql` waits up to 5 seconds for Claude Code's own end. If Claude Code reports an end or exits in that time, that end and its rows decide the trial. Only a helper lost while Claude Code is still running after the wait is `gateway_failure` under E-6.

### E-9. A helper that disconnects during the launch

A helper can send a correct hello and then close its connection before the prompt-sent mark. Claude Code would then receive the prompt with no tools. The owner chose E-6's reasoning: the launch fails at LS24 step 6 or 7 as `launch_helper`, and no prompt is sent. When Claude Code's own launch fails with a row of its own, that row is recorded and the helper's close adds nothing: `pql` cannot tell a helper that closed first from one the driver closed while cleaning up its failed launch (owner, 2026-12-17).

### E-10. A relay fault during the launch

E-3 decides a relay fault on the trial's segment after the prompt. Before it, LS30 has three launch rows that could apply. The owner chose the row of the LS24 step in progress when the fault arrives: `launch_relay` during step 2, `launch_subject` during step 3, and `launch_helper` from step 4 until the prompt-sent mark. The grade's request bound is not a relay fault in this sense: reached before the mark, it stays `launch_helper` at every step.
