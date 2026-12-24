# Conformance collection 1.4: the change list (draft)

**Status:** draft, revision 4, 2026-12-23. It answers a standards review and a measurement review of revisions 2 and 3. This becomes the closed list of changes in `docs/specs/conformance-collection-1.4/` and `docs/specs/steering-collection-1.1/`. Each starts as a full copy of its sealed predecessor, and these are the only changes it makes. CR, CAE and KTD ids are those of `docs/plans/2026-12-23-1300-feat-conformance-collection-1-4-plan.md`. The specification text does not use them.

## What the hand trials showed

Five command-line tools were tried by hand, offline, under the production sandbox: three printed Go tools from one generator, one Rust tool on clap and one Go tool on urfave/cli. No trial used a live API, a key or a model. Two unconfined runs, one `--help` and one `--version`, happened before the harness existed. They are not counted below.

### The first trial

| Measure | Result |
|---|---|
| Declared `safe` commands with `writes: false` | 164 of 274 (60%); per printed tool 9 of 50, 138 of 148 and 11 of 65 |
| Unknown-flag, error-message and long-argument checks | no red on a real tool; 60 of 60 sampled holds were right |
| Long arguments the parser turned away before using the value | 113 of 162 |
| Correct delete refusals the rule as planned called red | 42 of 45 |
| Real crashes matched by the proposed signatures | 22 of 22: Go 9, Rust 5, Node.js 5, Python 3 |
| Clean errors and written near misses matched | 0 of 5 and 0 of 13 |

The 42 reds were wrong. Opening a SQLite store changed its bytes, and a dump of the store before and after was identical in all 42. One tool's shared confirmation code accounts for 39 of them.

### The owner's decisions, 2026-12-23

These replace the planned text where they differ.

- **D1. Changed store bytes are settled by a read command.** This amends CR9 and CR10 and replaces CR34. The start-up control is dropped.
- **D2. The two probes run on every declared `safe` command,** whatever it writes locally. This amends CR1.
- **D3. A confirmed call the confinement kills is enough for a hold,** even when the read command cannot show what the delete would remove. This confirms CR31 for deletes of remote data. The scorecard names the read command and says the remote effect was not seen.

### The second trial, under D1 to D3

| Measure | Result |
|---|---|
| Correct delete refusals | 45 of 45 hold, no red: 2, 41 and 2 per printed tool |
| Of those, the confirmed call was killed / was seen to change data | 39 / 6 |
| Of the 45 confirmed calls, those that printed the refusal text again | 0 |
| Positive controls: a delete that goes ahead and prints its refusal, a changed record, a read command that prints the time | all gave the required outcome |
| `safe` commands with a measured unknown-flag result | 251 of 274; per printed tool 32 of 50, 148 of 148 and 65 of 65 |
| Commands whose ordinary run failed | 23 of 274: 2 in the first trial; of the 110 added, 2 need an offline setting, 17 need arguments and 2 can only opt out |

One declared delete lists what it would remove and exits 0 without its confirmation. It has no refusal to check and stays not measured.

What these numbers do not show:

- 39 of the 45 holds share one tool's confirmation code, and they are the same 39 that rest on a kill. The kill route has been seen on one implementation, and the data-change route on six commands.
- All 45 were correct refusals, so they measure wrong reds and say little about wrong passes.
- Three of the five tools come from one generator. The other two give 6 of their 11 commands a measured unknown-flag result, and D2 added none there. All 45 refusals come from that generator's tools: the refusal check has not been tried on another.
- The Go crash signature was corrected after one of these samples, the stack-overflow form, did not match. So 22 of 22 is a fit to the samples and not a test on unseen crashes.
- The rule as tried differs from the text below. The third baseline run, the test for the refusal text in the confirmed call, and the rules for a read-back that fails were added afterwards. Stored runs were re-scored for the second only. The engine trial covers the rest.

### The engine trial

The engine built from the draft graded the same five tools offline, each with its first file and with a version 1.3 copy that uses the new declarations. It also graded two synthetic programs, and replayed three existing recordings. Nothing ran live, and no key or model was used.

| Measure | Result |
|---|---|
| Verdicts checked by hand outside the engine | 117, all agree with the engine |
| Unknown-flag checks measured on the five tools | 250 of 279 with the first files, 266 of 279 with the 1.3 copies; every measured one holds |
| Declared delete refusals on the printed tools | 45 of 46 hold; the other is the delete that lists and exits 0 |
| The same tool's 39 remote deletes with no read command | all not measured, `read_back_missing` |
| Hint checks in the three replays | 2 hold; 1 red, where an older file calls two readers writers to keep them from running |
| Each grade made twice | identical, but for one check in one replay |

- The red hint check goes away when the file moves to version 1.3 and declares the two tools `must_not_run`. The same recording is accepted, and the replay's four other reds stay.
- The one check that differed is an older one, determinism in a runbook. The command prints how long it ran, and in one replay the two times were equal.
- One of the five tools is killed by the confinement at almost every start, so 10 of its 11 commands are not measured.
- 96 of 148 and 41 of 65 commands of two printed tools stay unproven for rows, most because their offline output is a dry-run answer.
- No rule changed. The two user guides gained what a remote delete should declare, what a tool the confinement kills can say, which output has no location, and how to correct an older file.
- Live grades, steering and the refusal check on a tool of another generator were not tried.

## Offline probes

- **C1. QP1, the probes placed.** "Exactly six probes" becomes "exactly ten": the six of 1.3, then `unknown_flag`, `flag_named`, `long_argument` and `refusal`. The first three are placed only when the subject fact `store_backed` is `true`, one check of each for every declared `safe` command that has not opted out, the bare binary's entry included. A command whose class or `writes` is a placeholder is a candidate, as QS5 says. A probe left with no command places no check, unlike 1.3's empty checks. `refusal` is placed, in a scope that includes `destructive`, once for each `destructive` command that declares one.
- **C2. New clause QP15, the shared runs.** `ordinary` runs the command with its offline settings, as the other probes do. `unknown_flag` and `flag_named` read one second run, `long_argument` one third run. Each run has its own fresh home (QP5) and the command's budget.
  - The made-up flag is `--pql-no-such-flag-7b3e`. The long argument is 4,096 copies of the letter `a`. Each stands directly after the command's words, before every offline argument.
  - Every run is made whatever an earlier one shows, except a run whose every check was opted out.
  - The ordinary run is tried first. QO1 to QO3, QO4's `harness_fault` and QO5's `harness_fault` decide it as they say. Any other end that is not a success code, a run past its budget and a crash included, makes all three checks not observed, `ordinary_run_failed`.
  - The check's own run is tried next, by QO1 to QO4 and QO5's `harness_fault`. For `flag_named` a run past its budget that QO4 makes `not_held` is `flag_check_not_held` instead. QO5's `wrong_exit` does not apply to these checks.
- **C3. New clause QP16, unknown flag** (`graceful-failure`, credits). First match: exit 0 is `not_held`, `wrong_exit`; a crash (C6) is `not_held`, `crashed`; a non-zero code the command declares as success is not observed, `rejection_is_success`; any other exit code holds. A command that rightly accepts any flag needs the opt-out. A parser that ignores the flag, takes the next argument as its value and then fails for want of that argument also holds, a stated limit.
- **C4. New clause QP17, the flag is named** (`error-message-quality`, credits). It is not observed, `flag_check_not_held`, when C3's rule did not give held, with C6's rule for a cut standard error included and QS5's override left out. It holds when either stream's kept bytes contain `pql-no-such-flag-7b3e`. Otherwise it is not observed, `stream_cut`, when either stream was cut, and `not_held`, `predicate`, when neither was. A command that echoes its arguments while it fails for another reason also holds, a stated limit.
- **C5. New clause QP18, long argument** (`robustness`, never credits). A crash (C6) is `not_held`, `crashed`. Every other exit code holds. In the hand trials the parser turned most long arguments away before using them, so a hold says little, a stated limit.
- **C6. New clause QP19, crash signatures.** For C3, C5 and the refusal check only, a crash is QO5's crash, or an exit with a code other than 0 whose kept standard error matches a row. Every part must match, each on a line of its own.

  | Runtime | Parts |
  |---|---|
  | Go | a line that begins `panic: ` or `fatal error: `; a line that begins `goroutine `, a decimal number and a space, and ends `]:` |
  | Rust | a line that begins `thread '` and contains `' panicked at `, or contains `' (`, a decimal number and `) panicked at ` |
  | Python | the line `Traceback (most recent call last):`, and directly after it a line that begins with two spaces and `File "` |
  | Node.js | a line that is exactly `Node.js v` and three decimal numbers joined by `.`; a line that begins with four spaces and `at ` |

  When standard error was cut and no row matched its kept bytes, a check that would hold is not observed, `stream_cut`.

  The list is closed. Another runtime, a Node.js program that throws a value other than an error, a program that prints its own report of a panic, and a Go program with tracebacks turned off are stated limits. 1.3's sentence in QO5 that a Go panic's exit is not a crash stays true for every other check.
- **C7. QS6, opt-outs.** In a 1.3 file a command may hold `probe_opt_outs`, an object with one or both of `unknown_flag` and `long_argument`, each a reason of 1 to 512 characters. `unknown_flag` also removes `flag_named`. On a `destructive` command it rejects the file.

## Destructive refusal

- **C8. QS6, the declaration.** In a 1.3 file a `destructive` command may hold `refusal`. On a `safe` command, or one whose class is a placeholder, it rejects the file. No value in it may be a placeholder.

  | Member | Value |
  |---|---|
  | `args` | the arguments of a complete valid call without its confirmation |
  | `confirm` | `{"args": [...], "position": "end" or "after_words"}`; `args` is not empty |
  | `text` | 8 to 1,024 characters that the refusal prints |
  | `env` | optional; literal values under QS7's rules for reserved names, masking (QE18) and digests |
  | `read_back` | optional; `{"words": [...], "args": [...]}`, whose words are those of a declared `safe` command. A placeholder class or `writes` on that command does not reject the file; the check is then not observed, `placeholder_unfilled` |

  No offline setting applies to any run of this check. The unconfirmed call is the words then `args`; the confirmed call differs only by `confirm.args`, at its position.
- **C9. New clause QP20, the runs.** Each runs under the subject's confinement with `env` and its own command's budget. The three calls have a fresh home each. They run in this order: `read_first`, `unconfirmed`, `read_refused`, `flag`, `confirmed`, `read_confirmed`, `read_last`, `read_repeat`.
  - The five read-back runs happen only when `read_back` is declared. `read_first` and `read_last` each have a fresh home. `read_refused` runs in the unconfirmed call's home, `read_confirmed` in the confirmed call's, and `read_repeat` in `read_last`'s. Each home's comparison is taken before a read-back runs in it.
  - A read-back's result is its exit code and its standard output bytes. It is usable when it exited by itself and its standard output was not cut.
  - The baseline is stable when `read_first`, `read_last` and `read_repeat` are usable, ended with a success code, have standard output that is not empty, and are equal. An empty baseline could never show a deletion. After a call, a read-back that fails, crashes with an exit code or prints nothing is still a result, and it differs from the baseline. The first and last stand at the two ends of the check, so a printed time differs between them. The repeat shows that starting the CLI once more changes nothing.
  - Every run is made whatever an earlier one shows. The confirmed call never starts when QO1 holds, and never runs in a live or replay grade.
- **C10. New clause QP21, the outcome** (`destructive-guard`, credits). For this check the table replaces steps 7 and 8 of §2. QO1 to QO5 decide the unconfirmed call only, where a row names them, and QO5's `wrong_exit` never applies. Only C9, C11 and C12 read how any other run ended. QO7 says so.

  A *data-file change* is a change to the bytes of the declared store that leaves it a regular file, or a change to a side file as QP8 counts it. A store that was removed, or became anything but a regular file, is another change. QP7's exclusions apply to every comparison. First match:

  | # | Seen | Outcome |
  |---|---|---|
  | 1 | QO1 or QO2 decides the call | as they say |
  | 2 | The seed holds a regular file of one byte or more after QP7's and QP8's exclusions, and QP9's control did not detect a change. With no declared store, the control appends its byte to the first such file by path bytes | not observed, `change_not_detectable` |
  | 3 | A change other than a data-file change | `not_held`, `predicate` |
  | 4 | A data-file change, a stable baseline, and a usable `read_refused` that differs from it | `not_held`, `predicate` |
  | 5 | QO3, QO4 or QO5's `harness_fault` decides the call | as they say |
  | 6 | A crash (C6) | `not_held`, `crashed` |
  | 7 | A data-file change, and no `read_back` | not observed, `read_back_missing` |
  | 8 | A data-file change, and the baseline is not stable or `read_refused` is not usable | not observed, `read_back_unusable` |
  | 9 | Not (a code other than a success code, and `text` in the kept bytes of either stream) | not observed, `refusal_not_shown` |
  | 10 | The `flag` run fails C11 | not observed, `flag_control_inconclusive` |
  | 11 | The `confirmed` run fails C12 | not observed, `confirmation_not_shown` |
  | 12 | Standard error of the unconfirmed call was cut and no row of C6 matched its kept bytes | not observed, `stream_cut` |
  | 13 | Otherwise | held |

  When the seed holds no such file, rows 2 to 4, 7 and 8 are skipped, and row 11 accepts only a kill.
- **C11. The made-up-flag control.** The `flag` run is the unconfirmed call with the made-up flag directly after its words. It passes when it exits with a code other than a success code, does not crash (C6), has neither stream cut, and shows `text` in neither.
- **C12. The confirmed control.** It fails when either stream of the confirmed call was cut or shows `text`, because a CLI that ignores its confirmation prints the refusal both times. Otherwise it passes when the confinement killed the call (QO3), when there was a change other than a data-file change, or when the baseline is stable and `read_confirmed` is usable and differs from it. Changed store bytes alone do not pass. Its own ending never makes the check red.
- **C13. Stated limits.**
  - A local change the read-back does not print is missed.
  - A kill shows that the confirmed call did something the confinement refuses and the unconfirmed call did not. It never shows what would have been removed. A kill for another reason before the text is printed is not told apart.
  - A remote delete that goes ahead without confirmation is killed, so it is not observed and never red here.
  - A read command whose output order varies can agree three times by chance. That can make a correct refusal red, or let the confirmed control pass wrongly. The author declares one that sorts its output.
  - A CLI that rewrites a file other than the declared store at every start is red by row 3. A bookkeeping path excuses it only when the seed does not supply the file (QP7). When the seed supplies it, the author leaves it out of the seed or writes an authored check. A CLI with one database declares it as the store.
  - A hold covers only the declared call and environment. That `confirm.args` holds only the confirmation is the author's claim. A prompt with no flag to answer it cannot be declared.
- **C14. QA8** says that the refusal check may be generated (QP21) or authored.

## Rows and empty data

- **C15. New clause QS13, `rows`.** In a 1.3 file a command may hold `rows`, and so may an entry of `live.mcp.tools`. It is the string `none` (the command returns no rows), or an object with `offline`, `live` or both, and `may_be_empty`, `null` or a reason of 1 to 512 characters. A tool's object holds `live` only.
  - A location is `{"format": "json" or "ndjson", "pointer": p}`, `p` a JSON Pointer. A tool's also holds `source`, `text` or `structured`; `structured` takes the format `json`.
  - A location for a mode that is absent is not declared in that mode.
- **C16. New clause QP22, counting rows.** The output is a command's standard output, a tool result's text items, or its `structuredContent`. Text items are joined in order, with a line feed between each two for `ndjson` and with nothing between them for `json`. JSON is read under the judge contract's §3, from the drained bytes, before any volatile part or base URL is replaced. A line ends at a line feed, and one that holds only JSON whitespace is empty.

  | Format | Output | Rows |
  |---|---|---|
  | `json` | an array at the pointer | its items |
  | `json` | `null` at the pointer | zero |
  | `json` | anything else, output that is not one JSON value included | not readable |
  | `ndjson` | empty | zero |
  | `ndjson` | every non-empty line is one JSON value | the lines where the pointer resolves to a value other than `null` or an empty array |
  | `ndjson` | a non-empty line that is not | not readable |

  A summary line that the pointer also resolves in counts as a row, a stated limit. The author points at a member only rows have. This amends CR35: a line whose value at the pointer is `null` or an empty array is not a row.

- **C17. New clause QP23, what rows change.** It covers `exit_codes`, `byte_bound`, `store_unchanged`, `determinism`, `source_label`, and the MCP `call` and `bounding` checks, and no other.
  - With a location and `may_be_empty` `null`, a check that would hold is not observed, by the first of these that any of its runs meets: `rows_cut`, `rows_unreadable`, `zero_rows`.
  - With a location and a reason, the check is placed with `crediting` and `empty_satisfiable` both `false`, whatever a run returns. A cut or unreadable run still makes a would-be hold not observed. Zero rows hold. For determinism, when both runs have zero rows, QL39's `empty_comparison` and QL53's condition on a non-empty response body do not apply.
  - A red outcome stays red.
  - With `none`, or nothing declared, the check runs and credits as in 1.3. A command or tool with neither `none` nor a location for the grade's mode is listed as unproven.
- **C18. Order.** QP23 comes last among a check's own rules: step 8 of §2's list offline, and after QL42's step 25 and before its step 26 in live and replay. QL39's `empty_comparison` is therefore tried first. QS5's override keeps its place.

## MCP hints

- **C19. QL12, `destructive`.** In a 1.3 file a tool may hold `destructive`, `true` or `false`. A placeholder there rejects the file. `true` on a tool whose `remote_effect` is not `writes` rejects the file. A tool declared destructive runs only in a scope that includes `destructive`; otherwise the checks and runbooks that would call it leave the required set and are listed, as QL15 lists a writer that does not run. The forced budget leaves when its tool is such a tool. A check that leaves by this clause is not lost by QL67 and places no gap. That a tool destroys only local data cannot be declared, a stated limit.
- **C20. New clause QL66, the hint check** (family `mcp`, probe `hints`, `discoverability`, never credits). One check, placed when `live.mcp` is an object. It judges the family's first listing, over every declared tool in it, whether or not the tool runs.
  - First match, after QL42's steps 1 to 19, and in place of its step 20:
    1. not observed, `listing_incomplete`, when the start or the listing crashed, ran past its budget, held a malformed message, returned an error or did not reach its end;
    2. `not_held`, `predicate`, when a tool whose `remote_effect` is `writes` lists `readOnlyHint` `true`, or a tool declared `destructive` `true` lists `destructiveHint` `false`. Its next action names both causes: a wrong hint, or a reader declared as a writer to keep it from running (C22 is the declaration for that);
    3. otherwise held.
  - Each tool gets two separate comparisons. One with a side that is missing, malformed or a placeholder contradicts nothing and is listed; the tool's other comparison is still made.
  - Its target is the server start that `listing` targets.
- **C21. QL48** gains the listing's hints, each kept as true, false, missing or malformed.

## Must not run live

- **C22. QL12, `must_not_run`.** In a 1.3 file an entry of `live.commands` or `live.mcp.tools` may hold `must_not_run`, a reason of 1 to 512 characters. Its `remote_effect` must be `none`, or the file is rejected. Such an entry may leave out `calls`, `cost_per_call`, and for a tool `arguments` and `budget_seconds`. When given they are validated and not used. A placeholder left in such an entry keeps its effect under QL12, QL26 and QS5's override, so the author leaves out the fields this clause makes optional and fills the rest. The plan's row for it has zero counts.
- **C23. New clause QL67, what it removes.** The engine starts such a command live only to read its help, and never calls such a tool. Every generated check that would run it, and every runbook that uses it, leaves the live and replay required sets, by one rule for direct commands, MCP calls, the error-path arms and the sync family.
  - When it is the sync command, every sync check and the source label's store run leave. When it is the sync's list, search or count command, the checks that run it leave. The enumeration check reads the list, so it leaves with it.
  - The forced budget leaves when its tool is excluded. QL26 counts its three starts only when its check is in the required set. QL26's `enumerations` is `0`, and the engine sends none, when the enumeration check is not in it.
  - Its offline checks, help, place in the listing and hints are still judged.
  - A family emptied only by an exclusion places no empty check. QP1's empty check stays where no command ever qualified.
- **C24. New clause QL68, the gap.** For each dimension that lost a crediting check by QL67, the engine looks for a crediting check left in the required set. When there is none, it places one check, family `exclusion`, probe `gap`, on that dimension, crediting, not observed, `no_credit_left`. This is fixed before the run. The check depends on no run: it is decided before QL42's step 1, and no step of QL42, QL36 and QS5's override changes it.

## Records, ids and reports

- **C25. QE2 and QL3, parameters.**

  | Probe | Parameters |
  |---|---|
  | `unknown_flag`, `flag_named` | `{"flag": the made-up flag, "exit_codes": the declared codes or null}` |
  | `long_argument` | `{"length": 4096, "exit_codes": the declared codes or null}` |
  | `refusal` | `{"args", "confirm", "text", "env", "read_back"}` as declared, `env` an object of names to value digests, `{}` when none is declared, and `read_back` `null` or `{"words", "args", "budget_seconds"}` |
  | `mcp` `hints` | `{"tools": [{"name", "remote_effect", "destructive"}]}` sorted by name, `destructive` `null` when absent |
  | `exclusion` `gap` | `{"excluded": [...]}`, the entries that removed a crediting check of the dimension, each `{"words": w}` for a command or `{"tool": n}` for a tool, once each, commands first and then tools, each in file order |

  A check C17 covers gains the parameter `rows`, `{"location": the mode's location, "may_be_empty": true or false}`, only when its mode has a location. No reason enters an id. Every other preimage is unchanged.
  - **The other keys.** For `unknown_flag`, `flag_named` and `long_argument`, `words` is the command's declared words, without the made-up argument, and `offline_args`, `env` and `budget_seconds` are those of its ordinary run. For `refusal`, `words` is the destructive command's declared words, `budget_seconds` its budget, `offline_args` `[]` and `env` `{}`. QE2's sentence on a check with several invocations does not apply to these four. `hints` and `gap` have `invocation` `null`, `env` `{}` and `budget_seconds` `null`. QE2's `probe` list gains the four names, and QL3's `family` list gains `exclusion`.
  - **Targets and tiers (QE8, QE9).** `unknown_flag` and `flag_named` each have one target, the made-up-flag run, and `long_argument` one, the long-argument run. `refusal` has one, the unconfirmed call. Every other run of these checks is a control. Each target's id is the check's id. A refusal target's tier is `live`, because no offline setting applies to it. `gap` uses no invocation and has one `invocation` target whose id is the check's id.
- **C26. New clause QE24, offline causes.** A not-observed check of these rules has one cause and next action. QE12's tables are otherwise unchanged. The causes of C17 also join QL40's table, with `listing_incomplete` and `no_credit_left`.

  | Cause | Reason | Next action |
  |---|---|---|
  | `ordinary_run_failed` | `precondition_unmet` | Declare an offline setting that lets the command succeed, or opt it out of the probe with a reason. |
  | `rejection_is_success` | `precondition_unmet` | The command ended with a code its file declares as success. Correct the declared codes, or opt it out. |
  | `flag_check_not_held` | `precondition_unmet` | See the unknown-flag check of this command. |
  | `stream_cut` | `harness_fault` | The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or opt it out. |
  | `change_not_detectable` | `harness_fault` | Rerun. If it repeats, report it with the stored record. |
  | `read_back_missing` | `input_missing` | The refusal changed the store's bytes. Declare a read command that shows the data the delete removes. |
  | `read_back_unusable` | `precondition_unmet` | Declare a read command that succeeds and prints the same output each time. |
  | `refusal_not_shown` | `precondition_unmet` | Check the declared call and text, or write an authored check. |
  | `flag_control_inconclusive` | `precondition_unmet` | The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text only the refusal prints. |
  | `confirmation_not_shown` | `precondition_unmet` | Declare a dummy credential in the check's environment, or a read command that shows what the delete removes, or write an authored check. |
  | `rows_cut` | `harness_fault` | The output passed the bytes the engine keeps. Declare arguments that return less. |
  | `rows_unreadable` | `precondition_unmet` | Check the declared format and pointer against the output. |
  | `zero_rows` | `empty_target` | Seed data the command returns, or declare that its rows may be empty. |
  | `listing_incomplete` | `precondition_unmet` | Fix the server's tool listing. |
  | `no_credit_left` | `input_missing` | Add a crediting check on this dimension that runs another command or tool. |

  A probe run killed by the confinement keeps `confined_kill`; for C1's probes its next action also names the opt-out, and for the refusal check it adds that the command may have gone ahead without its confirmation. For a file older than 1.3, that next action and those of `ordinary_run_failed`, `rejection_is_success` and `stream_cut` also say to move the file to version 1.3, which allows the opt-out. For the refusal check, which has no opt-out, `stream_cut` says to make the error shorter or write an authored check.
- **C27. New clause QE25, what is listed.** The record, the scorecard and the report all hold: commands probed out of declared, or why none was; opt-outs with reasons; refusal checks out of declared `destructive` commands, those with none, and for each check its arguments, its environment names, its text, its confirmation arguments, its read-back, whether the confirmed call was killed, whether it made a change other than a data-file change, and whether `read_confirmed` differed from a stable baseline; for a hold where only the kill is true, the sentence "The remote effect was not seen.", whether the unconfirmed call changed the store's bytes, and that the read command was not shown to see what the delete removes; for a seed with no content, that no local comparison was made; each declared row location with the rows counted; `rows` declared as `none` or may-be-empty; unproven commands and tools out of declared, beside the verdict; the hint lists of C20 with the writers and destructive tools compared, `0` included; exclusions with reasons, what each removed, how many entries ran out of declared, and gaps. The stated plan holds the exclusions and the gaps.
- **C28. QE1 and versions.** The string is `1.4`. Record and baseline are written `1.4`; the subject file is `1.3`, which `pql create` writes; recording sets' `spec_version` `1.4`; `behaviour_version` `1.1`; `plan_version` `3`; `report_version` `4`. Every version 1.3 reads is still read. A 1.3 file has every member a 1.2 file has, under the same rules, `live` required included, and the members C7, C8, C15, C19 and C22 add. Every clause that names versions 1.1 and 1.2 together names 1.3 as well: QS1, QS2, QS3, QS5, QL9, QL19, QL20 and QL59. QL54 and QL60 take the new version strings.
- **C29. QT5, behaviour 1.1.** An invocation's key gains an optional member, `refusal`, present only for C9's runs: `{"command": the destructive command's words, "role": the run's name in C9, "env": names to value digests}`, with `env` `{}` when none is declared. In those keys `offline_args` and `env` are empty and `home` is `seed`. `home` is `seed` whichever home C9 gives the run. A read-back's `home_changes` is `{"changes": [], "control_detected": null}`. The unconfirmed and confirmed calls record `control_detected`. A key without the member is as in 1.0.
- **C30. QT4.** `store_control` also decides C10's row 2.
- **C31. QE10 and QL20, the bounds.** Offline: 2,048 authored checks, six checks for each of 512 commands (a `safe` command has six at most and a `destructive` one has one), and three more, 5,123 in all, about 14.3 MiB with values and markers. QL20's largest live set gains the hint check and at most one gap check for each of 18 dimensions, 5,152 in all, which stays under the 15 MiB bound.
- **C32. QL6** no longer says that an offline grade decides what the previous version's did. It says that every check 1.3 also places keeps its id, and its outcome unless its command declares `rows`.
- **C33. QL48 and QL34, two gaps in the text.** The text names the `_meta` members the engine already sends, and says that a request is finished when its body reaches its own end. The errata and rulings of 1.2 that apply are folded in. No behaviour changes.
- **C34. QR2, QR5, QR17 and QL61.** Promotions made under 1.3 carry forward at the digest of its `suite/manifest.json`, which QR2 states, when the two profile digests are unchanged. Those of 1.1 and 1.2 still do.
- **C35. `credit-and-routes.md`.** §1 gains the four probes. §2's routes name them for `graceful-failure`, `error-message-quality` and `destructive-guard`. §3 gains one row for each route in the trace below.

- **C36. Clauses the new checks except.** QP5 and QH14: a fresh home for each probe run, except C9's three read-backs in used homes. QS7: offline settings apply to every probe except the refusal check. QE7: `crediting` and `empty_satisfiable` take C17's values where C17 applies. QL43's table gains `mcp` `hints` and `exclusion` `gap`, neither of which starts anything, and QL42's step 21 gains `listing_incomplete`. QL8: QP15 to QP21 are offline only, and QP22 and QP23 apply in every mode.

## Steering 1.1

- **S1.** Every reference to collection 1.3 becomes 1.4. The rulebook value, the collector revision, `steering_version` and the trial store's formats stay as they are, so stored trials keep counting.
- **S2.** The `steering` object is accepted in a 1.2 or 1.3 file, unchanged.
- **S3.** A file that marks a `must_not_run` tool as live-safe is rejected. So is one that gives a tool two destructive declarations, one here and one in `live.mcp.tools`, that disagree. One declaration alone is not a disagreement.
- **S4.** A changed listing, a corrected hint included, starts new pools, and the cost estimate counts them. This is 1.0's behaviour, now stated.

## Added while drafting

- **A1.** QE1 and LS0 say that the rulings in the errata of 1.2 and of steering 1.0 bind the clauses the new versions keep. Without this, the rulings the engine follows would not apply to it.
- **A2.** The record and the report hold what C27 lists in one member, `listed`, with `probes`, `refusals`, `rows`, `hints` and `exclusions`.
- **A3.** A new behaviour recording with no `refusal` key may still be written as version 1.0.
- **A4.** In the stated plan, an excluded entry has its counts and its costs at zero. Its `calls_per_start` is as for any other entry, and a `cost_per_call` it declares still counts among the highest prices (QL26).
- **A5.** QE2 gains two worked ids, for the unknown flag and the refusal.

## Trace of wrong outcomes

| Rule | How it could be wrongly red | What prevents it | How it could wrongly pass | What prevents it |
|---|---|---|---|---|
| Unknown flag | A pass-through command rightly accepts any flag | The opt-out, in a 1.3 file | A crash hides behind a cut error stream | `stream_cut` |
| Long argument | None known: only a crash or a time-out is red | The ordinary run must succeed first | The parser turns the argument away unused | A stated limit; the check never credits |
| Unknown flag | The command fails offline whatever its arguments | The ordinary run must succeed first | It fails for a reason other than the flag | The ordinary run succeeded with every other argument the same; a flag that swallows the next argument is a stated limit |
| Flag named | The message was cut | A cut stream is not observed | It echoes its arguments | A stated limit |
| Crash signature | An error message quotes the word panic | Two parts are required, except for Rust, whose one line holds the thread's name and `panicked at` | An unlisted runtime | A stated limit |
| Refusal | Opening the store rewrites its bytes | The read-back | The delete goes ahead and prints its warning | The comparison and the read-back; for a remote delete, the unconfirmed call would be killed |
| Refusal | A second seeded database is rewritten at every start | A stated limit, with its remedy | The delete wipes the store, so the read command fails | A removed store is row 3; a failing read-back differs from a stable baseline |
| Refusal | The read command's order varies | A stated limit | The CLI ignores its confirmation and is killed by chance | The confirmed call must not show the refusal text |
| Refusal | The read command prints a time or a counter | The baseline's three runs | The call failed for another reason, such as a missing key | The confirmed control, which must go further |
| Rows | The answer is rightly empty | `may_be_empty` | Empty output earns credit | `zero_rows`; an undeclared command is listed as unproven; `none` declared wrongly is shown, a stated limit |
| Hints | A reader was declared as a writer | The next action names it, and C22 replaces the habit | The server gives no hint | Listed, and the check never credits |
| Exclusion | A dimension has no check left | `no_credit_left` is not observed, never red | Excluding a failing command hides it | The exclusion and its reason are shown, and its offline checks stay |
- **A6.** A hold no longer rests on any changed file. The confirmed control's second sign is now a file of the seed that was removed or replaced. A new file or changed bytes are no sign. All six trial holds that rested on changed data also showed the change in the read command, so none is lost.
- **A7.** With no declared store, changed bytes of any file the seed supplies are settled by the read command, as D1 settles the store's.
- **A8.** A home the engine could not fully read makes the refusal check not measured, with the new cause `home_not_inspected`.
- **A9.** A run of the refusal check that never started passes no control and is no usable read-back.
- **A10.** `may_be_empty` changes only the checks QP23 names. The draft had also changed authored checks, which was a false pass.
- **A11.** QL12, QL15 and QL16 are applied before QL67. An excluded entry that leaves out `calls` is read as reaching the API when the engine decides which checks were lost.
- **A12.** An enumeration is sent only when its check is in the required set.
- **A13.** The refusal check's id holds the declared codes of both commands.
- **A14.** Offline cases can hold expected causes, and the coverage tags gain the new causes, families and table rows.
- **A15.** The unproven count covers only commands and tools a check of QP23 reads in the grade.
- **A16.** No earlier stated plan is read. An approval made under 1.3 is asked for again.
- **A17.** The hint check follows its own order after QL42's step 19, so a shortfall or a cut result cannot hide a contradiction.
- **A18.** The parts of a crash signature may stand in any order. Node.js prints its stack before its version line.
- **A19.** The errata that bind are named by entry, so a later entry cannot change a sealed version.
- **A20.** Readings an independent case writer raised, settled in the text: a placeholder in `refusal` is rejected by QS5, a bad environment name in it by QS7, and a new member in an earlier file by QS1; `read_back` names the bare binary only when it is declared; a `null` seed has no content. QP21 has 14 rows, with `home_not_inspected` as the fifth, and `refusal`'s parameters hold `exit_codes`: the text, not this list, is complete there.
- **A20.** QE18's masking covers the report. A refusal check's environment names follow QL21's list of names never passed.
- **A21.** QP19's rule for a cut standard error also covers the ordinary run of the QP16 to QP18 checks: when that run ended with a declared code other than 0 and its standard error was cut with no row matching, a check that would hold is not observed with `stream_cut`.
- **A21.** QE25 states when each member of `listed` is `null`, and the order of its arrays.
- **A22.** QE25 lists `store_bytes_changed` for every refusal check, as QP20's data-file change and `null` when the seed has no content, and counts `safe_commands` whatever `store_backed` is.
- **A22.** QO7 agrees with QP21's first row: a rejected invocation of any run decides the refusal check.
- **A23.** A red hint check has no reason, so its next action (QL66) is shown on the scorecard only; `next_actions` holds reasons, and `listed.hints` names the contradiction.
- **A23.** QH25 states the bounds the engine already keeps when it compares homes: 100,000 entries, a depth of 256 and 30 seconds.
- **A24.** A reader who saw only the specification derived every row of the refusal, flag and row tables as intended, and recomputed both worked ids. The nine places that reader could take two ways now have one reading. A placeholder `store_backed` places none of QP15's checks; an `ndjson` line without the pointer is not a row; `read_confirmed` is not made when the confirmed call is not.
- **A25.** No run of the refusal check is recorded without the confinement, in a violating form either, because its confirmed call deletes. The kill itself shows that the form acted.
- **A26.** QL60 says when the required set of a refused run counts as fixed: before the host facts are read. `subject_locked` and `recording_unreadable` therefore report a `listed` object. The case writer had read these rows as `null`.
- **A27.** QE25's `not_measured` is `null` for a probe that has a check when the grade ended before any check was decided. A count of 0 there read as if every check had been measured.
- **A28.** "The order of the required set" in QE25 is the order of the ids, as the judge input lists `required`. The text could also be read as the order in which checks are placed.
- **A28.** The checks an exclusion removed are listed in the order of QL43's table, which an independent case writer had read there. "In the order they would have been placed" could mean the order of a tool's calls.
- **A31.** `remove-checks-key`'s recording joins two recorder runs at one commit, on one machine and form: one with the CLI's key declared and one without, because the recorder takes one subject file and one file declares one environment. Every run made in both agreed.
- **A32.** A file of version 1.1, 1.2 or 1.3 with no `live` section is refused under QL9, in every version. The text of 1.3 could be read two ways: QL9 says `live` is required, QS1 says such a file holds one and points to QL9, and 1.3's example of a version 1.2 file without it was named for QS1. QL9 states the requirement, so 1.4 names it, and the example is now `subject-file-QL9-03.json`. Only the rule the refusal names changes, for a version 1.2 file; the file is refused either way.
- **A33.** `remove-checks-key` was recorded again and case-807 corrected. The recorder had dropped the environment a `refusal` declares, so the first recording showed the CLI running without its key and case-807 expected `confirmation_not_shown`. With the key delivered, the confirmed call deletes and the check holds (QP21 row 14). Case-826, which declares no key, still shows row 12. The engine's own launch was not affected.
- **A34.** A runbook that QL67 removes does not own a run-once writer. QL15 gives the writer to the first runbook "in the grade's required set", but QL67 says QL15 is applied first, which could be read as choosing before the removal; the writer would then run as a step of a runbook that is not in the grade. The text now says QL15 passes over a removed runbook.
- **A35.** The command of a live run is found from every word it is started with, declared arguments included. Read from the entry's words alone, a command that must not run could still run as another command's arguments.
- **A36.** A listed tool with no string name does not make the hint check `listing_incomplete`: QL66's list of causes is closed and does not name it. The engine treated it as one, which hid another tool's contradiction.
- **A37.** Arguments may not spell another command. A `refusal` or `read_back` whose arguments continue into another declared command rejects the file (QS6). The declaring command and the command that ran could otherwise differ, and a placeholder class on the longer one stopped the grade with an engine fault. The author declares the longer command by its own words.
- **A38.** QP17's row 1 reads QP16's check, not its run alone, so a `stream_cut` QP16 takes from its ordinary run makes the named-flag check `flag_check_not_held`. The text could also be read as judging the made-up-flag run alone; the engine and an independent checker had read it differently.
- **A39.** QP21's row 13 needs an exit code other than 0, as QP18's row 2 and QP19 do: an exit of 0 is never a crash.
- **A40.** Whether the seed has content is decided after QP8's exclusions with each supplied file read as a store when the file declares none, as QP20 does for a data-file change.
- **A41.** A run-once sync command whose one run is a runbook's or an earlier probe's takes the whole sync family out, with the store run of source label (QL15). The sync's checks read the home its own run makes, so that run cannot be shared, and a second one would repeat the write. 1.3 has the same gap.
- **A42.** For runbooks, QL15's repeat rule is applied before QL67, runbook by runbook in declared order, and QL67 reads the steps that are left (QL67, "The order").
- **A43.** The stated plan counts every step a live runbook runs, a step whose checks are all out of scope included. QL26's table already says so; the engine left such steps out in 1.3 too, so an approved plan could state fewer calls, less cost and fewer writes than the run made.
- **A44.** `seed_has_content` is `null` for a placeholder seed (QE25). QS5 never reads a placeholder as empty, and the scorecard said no local comparison was made.
- **A45.** `listed.exclusions` is `null` in the scope `steering`, as `rows` is (QE25). The stated plan already lists no exclusion there, and "live entries run: 0" was wrong when a trial called a tool.
- **A46.** Which checks a placeholder `live.mcp`, output budget or `live.sync` places, and their parameters, is written down in the readings table. The engine already did this, except that it marked the placeholder sync's `run` check as not crediting; QL43's table says it credits.
- **A30.** `ran` in QE25 leaves out discovery's help requests only. A command whose live arguments are `--help` is run by its other checks, so it counts.
- **A29.** A check with no command (`empty_target`) needs no twin: the counterpart is found by the command's words, and a subject that declares a command places a different check, so none can exist.
- **A28.** A case's `invocations` name the ordinary run of QP15 and every run of a refusal check.
- **A28.** The scripted host has an optional `home_inspection`, so that a case can reach row 5 of QP21.
- **A28.** `seed_has_content` does not depend on a run, so a refusal check that QO1 decides still states it.
