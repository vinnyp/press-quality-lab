# Collection rules

**Specification version:** `1.5`. A collector reports this string with every record it writes. Check ids carry a separate id-scheme string (QE2), so a new specification version keeps every check's id unless it changes what an id is made of.

**The judge it feeds.** Every reference to the judge's rulebook or contract, and to its rules (X1 to X12, C3 and the others), is to judge specification 1.0 (`docs/specs/judge-1.0/`). A later judge version is used only by a new version of this specification.

**Steering.** In a run whose scope includes steering, steering collection specification 1.2 governs the steering trials, the prompt checks, their place in the required set, and the `steering` members of the stated plan, the record and the report. This specification governs everything else. Where the two disagree, that is a defect to fix, never an override. Steering 1.2 also governs the recovery QL65 runs under the lock, in every live run whatever its scope, and the refusals of QL59's steering-agent row.

**What this file covers.** How an engine turns one subject file and one requested scope into observations:
- §1: what the subject file holds;
- §2: what a run of the subject means;
- §3: how commands are discovered;
- §4: the ten probes the engine generates;
- §5: how authored checks get their expected values.

These rules describe the offline grade. `live-and-replay.md` defines the live and replay modes, and says which of these rules apply there and how (QL8).

`confinement.md` defines how the subject and a computation are confined and how a refusal is seen. `release-gate.md` defines the standing every grade records and the named list that decides it. `collection-contract.md` defines how observations become a record for the judge, and the engine's exit codes. `credit-and-routes.md` holds the routing and crediting tables.

**How to read the rules.** Rules have stable ids made of `Q`, a family letter and a number:

| Family | Covers |
|---|---|
| QS | the subject file |
| QO | the outcome of a run |
| QD | discovery |
| QP | the probes |
| QA | authored checks |
| QH | the home and confinement |
| QE | the engine and the judge |
| QT | the test entry |
| QR | the release gate, the standing and the named list |
| QL | the live and replay modes |

- **First match.** Where a list says "first match", try its rules in the order written. The first whose condition holds decides.
- **Inside.** A path "inside" a directory is the directory or anything below it, after every link in the path is resolved.
- **A path relative to the home.** It is a relative path with no empty, `.` or `..` component.
- **Citations.** Requirement numbers (R16, R42 …) are the requirements document's.
- **The judge's words.** Words the judge's rulebook defines, such as dimension, record, crediting and tier, mean what it says they mean.
- **Always-applicable dimension.** A dimension that rulebook §6 excludes on no subject fact.
- **The bare binary.** The bare binary is a command of every subject, whether or not the file declares it. An entry with `words: []` sets every field QS6 lists, as for any command, except that its class cannot be `destructive`: such an entry rejects the file. Without an entry, the bare binary is `safe`, succeeds only by exiting 0, has no bound, has a budget of 10 seconds, and is not run by the store-unchanged probe. Discovery never lists it, never counts it in `declared_count`, and never reports it missing.
- **An invocation's command.** It is the command whose words are the longest prefix of the invocation's words. The bare binary's empty word list is a prefix of every invocation.

**Who conforms.** Three kinds of program conform to this specification: a **collector**, which grades and anchors (these rules, `confinement.md`, `collection-contract.md`, `live-and-replay.md`, and QR1 to QR8 and QR15 of `release-gate.md`); a **suite runner**, which runs the published confinement suite (QR9 to QR11); and a **promotion validator**, which decides the required check (QR12 to QR14). Each conforms as the clause it implements says. A collector conforms to this specification only together with steering collection specification 1.2. This specification names no steering rule that it does not delegate to steering 1.2.

**What binds.** These opening paragraphs and §1 to §5 bind a collector. The files in `examples/` are informative; where one disagrees with a rule, the rule is right. Each file in `examples/invalid/` is named `<schema>-<rule>-NN.json` and breaks exactly one rule its schema can detect, so the schema must reject it. The corpus under `subjects/`, `behaviour/` and `cases/` is informative in the same way: a case shows a rule and never replaces it. §6 records how requirements were read and only explains. Where it disagrees with a rule, the rule is right. In `confinement.md`, `collection-contract.md` and `release-gate.md`, every numbered section binds except the readings tables, which only explain. In `live-and-replay.md`, every numbered section binds, and so does the readings table of its §12: each row governs the input it names. Where a row and a numbered rule disagree, the numbered rule is right, and the disagreement is a defect to fix, never an override (the author, 2026-12-06). A comment line in the profile template is part of the template's text, though it grants nothing.

## 1. The subject file

- **QS1. One file.** A subject is registered by exactly one JSON file, whose schema is `schema/subject-file.schema.json`. The file states its own version in `subject_file_version`, which is `1.0`, `1.1`, `1.2`, `1.3` or `1.4` for this specification. A version 1.1, 1.2, 1.3 or 1.4 file holds a `live` section as well (QL9); a version 1.0 file has none. A version 1.2, 1.3 or 1.4 file may also hold a root `steering` object (QL9); a version 1.0 or 1.1 file holding one is rejected, as any unknown member is. A version 1.3 file has every member a version 1.2 file has, under the same rules, and may also hold `probe_opt_outs` and `refusal` (QS6), `rows` (QS13), and `destructive` and `must_not_run` (QL12). A version 1.4 file has every member a version 1.3 file has, under the same rules, and may also hold `stdin` in an offline setting (QS7), `preview` in `refusal` (QS6), and in `rows` the members `store`, `single_record`, `item` and a description's own `may_be_empty` (QS13). An earlier file holding one of these is rejected in the same way. A file with any other version is rejected before collection.
- **QS2. Strict reading.** The file is read under the judge contract's §3. Each of these rejects the file:
  - a repeated key;
  - a number written in a form that §3 refuses;
  - nesting past §3's depth;
  - ill-formed UTF-8.
  A value the schema does not allow also rejects the file. A version 1.2, 1.3 or 1.4 file whose `steering` object steering 1.2's schema rejects is rejected in every mode, exit 2. A rejected file stops the run before any check is fixed (QE5).
- **QS3. What it holds.** The file holds:
  - the subject's binary;
  - the judge's five subject facts (QS4);
  - the declared commands (QS6);
  - the declared command count (QD3);
  - the seed and the declared store (QS9);
  - offline settings (QS7);
  - bookkeeping paths (QP7);
  - the planted secret (QP10);
  - runbooks and their authored checks (§5);
  - expected-failure markers;
  - a `prompts` object reserved for steering, which this version reads only for its version string, and which a version 1.2, 1.3 or 1.4 file still holds; steering prompts are declared in `steering`, not here;
  - in a version 1.1, 1.2, 1.3 or 1.4 file, the `live` section (QL9 to QL20), which an offline grade never reads;
  - in a version 1.2, 1.3 or 1.4 file, optionally, the `steering` object, whose contents steering 1.2's subject-file schema validates (QL9).
- **QS4. Subject facts.** The file states `read_only`, `has_destructive_ops`, `store_backed` and `has_cli`, each true or false, and `bounding`, which is `none` or `declared`. The engine passes them to the judge as given.
- **QS5. Placeholders.** A value the author has not supplied is a placeholder: an object with exactly one key, `placeholder`, whose value is a sentence saying what belongs there and why the grade needs it. A placeholder may stand only for the binary, a subject fact, `declared_count`, the seed, the store, the secret, a command's class or `writes`, or a `steering` value that the steering version in force allows to be a placeholder, which in steering 1.2 is none; anywhere else it rejects the file.
  - A placeholder is never read as false, `none` or empty.
  - `pql create` writes a placeholder for every value it cannot know, so the file explains itself without comments.
  - The rules that check a value's content skip a placeholder: QS8, QS9, QS12 and QP7 skip a placeholder binary, seed or store, and QP10's checks against the seed and the store, and its rule that a listed command is `safe`, skip a placeholder seed, store or class.
  - A subject fact left as a placeholder reaches the judge as unstated.
  - Nothing that depends on a placeholder runs, and the check that needed it is not observed with `placeholder_unfilled`:
    - with `binary` a placeholder, nothing runs;
    - with `seed` or `store` a placeholder, nothing runs except discovery, whose home is empty anyway;
    - a command whose safety class or `writes` is a placeholder is never invoked, except for its help during discovery;
    - with `declared_count` a placeholder, discovery is not observed;
    - with `secret` a placeholder, or with a listed command's class or `writes` a placeholder, the planted-secret probe is not observed.
  - A command whose class or `writes` is a placeholder is a candidate of every probe that would run it were the placeholder filled with `safe` and `false`. It enters the required set with its own check of that probe, not observed with `placeholder_unfilled`.
  - A placeholder enters a check id as the parsed placeholder object (QE2).
  - In addition, any placeholder in the file, except one inside `steering`, makes every required check on an always-applicable dimension that would otherwise be held, whatever its observed precondition, not observed with `placeholder_unfilled`, so the run cannot exit 0. A check that is not held stays not held. A discovered command that the file does not declare does the same (QD3), but only when every declared command was found; when one was not, QD4 decides instead.
  - A placeholder inside `steering` changes no conformance check. Steering 1.2 states what it does to prompt checks.
  - The scorecard names each placeholder by its location in the file.
- **QS6. Commands.** Each declared command gives:
  - `words`: the list of words naming it from the binary. The empty list declares the bare binary.
  - `class`: `safe`, `destructive`, or a placeholder.
    - A `destructive` command runs only in a scope that includes `destructive` (R16, R12).
    - A `safe` command runs under the subject's full confinement like any other. The class says only that running it is wanted.
  - `writes`: `false` when running the command with its offline settings changes nothing in its home outside the bookkeeping paths, `true` when it may, or a placeholder. Only a command with `writes: false` is run by the store-unchanged probe (QP6).
  - `exit_codes`: the exit codes that end a successful run, or `null`. When it is `null`, a run of the command succeeds only by exiting 0.
  - `byte_bound`: an output bound in bytes, or `null`.
  - `budget_seconds`: a time budget, a whole number of seconds.
  - in a version 1.3 or 1.4 file, optionally, `probe_opt_outs`: an object with one or both of the members `unknown_flag` and `long_argument`, each a reason of 1 to 512 characters. It takes the command out of the probe it names (QP1). `unknown_flag` takes it out of the `flag_named` probe as well. On a `destructive` command it rejects the file.
  - in a version 1.3 or 1.4 file, optionally, `refusal`: what the refusal check needs (QP20). On a `safe` command, or on one whose class is a placeholder, it rejects the file. A placeholder in it rejects the file by QS5. Its members are:

    | Member | Value |
    |---|---|
    | `args` | the arguments of a complete valid call without its confirmation; the list may be empty |
    | `confirm` | an object of `args`, a list of one or more arguments that confirm the call, and `position`, `end` or `after_words` |
    | `text` | a string of 8 to 1,024 characters that the refusal prints |
    | `preview` | in a version 1.4 file only: a string of 8 to 1,024 characters that the unconfirmed call prints when it shows what it would delete and deletes nothing |
    | `env` | optional: environment names and literal values, under QS7's rules for a declared environment value and for a name the engine sets itself, and a name QL21 lists as never passed rejects the file, as it does in QS7. QS7 is the rule that rejects any of these |
    | `read_back` | optional: an object of `words`, the words of a declared command, and `args`, its arguments. It names a command that shows the data the destructive command removes |

    A `refusal` holds exactly one of `text` and `preview`; one that holds both or neither rejects the file. `text` declares a command that refuses, and `preview` one that ends as a successful run does and only shows what it would do. Its *declared text* is the value of whichever it holds.

    A `read_back` whose words no declared command has, or have a `destructive` command, rejects the file. Arguments may not spell another command: a `refusal` one of whose calls (QP20) has a command other than the one that declares it, or a `read_back` whose words and `args` together have a command other than the one its words name, rejects the file. The author declares the longer command by its own words. The empty list names the bare binary only when the file declares it as a command, because the run takes its budget and exit codes from that entry. When that command's class or `writes` is a placeholder, the refusal check is not observed with `placeholder_unfilled`.
  - in a version 1.3 or 1.4 file, optionally, `rows` (QS13).

  - `budget_seconds` applies to every probe invocation of the command. A runbook step uses its own budget (QA7).

  Two declared commands with the same words reject the file. A runbook step or a secret command whose command is the bare binary while its own words are not empty also rejects the file: each must name a command the file declares, or be the bare binary itself.
- **QS7. Offline settings.** The file may declare arguments and environment that make the subject run offline. Each setting lists the words of the commands it applies to.
  - A setting applies to an invocation exactly when it lists the words of the invocation's command. It applies the same way to every generated probe except the refusal check, and to every runbook step. It never applies to discovery (§3), nor to any run of the refusal check (QP20).
  - Its arguments are appended after the invocation's own words. When several settings apply, their arguments are appended in the order the settings appear in the file.
  - **Standard input.** In a version 1.4 file a setting may hold `stdin`, a literal string of 1 to 4,096 bytes in UTF-8; the schema's `maxLength` counts characters and is the looser check. Every invocation the setting applies to reads exactly those bytes as its standard input, with nothing added, and then the end of the input (QH13). A help run (§3), a run of the refusal check, a live or replay run and a computation never get it. The engine masks it as QE18 says, and it enters check ids only as its digest (QE2).
  - Rejecting conditions:
    - two settings that apply to one command and both hold `stdin`;
    - a setting that lists words no command has, the bare binary's empty list being always allowed;
    - two settings that apply to one command and set the same environment name;
    - an argument equal to `--help`, `-h`, `help`, `--version`, `-v` or `version`;
    - an environment name the engine sets itself (QH12).
  - A declared environment value is a literal string. The engine adds it to the allow-listed environment of QH12 and masks it in every record and scorecard (QE18). It enters check ids only as its digest (QE2).
  - Every scorecard shows each offline setting and the commands it applied to. For `stdin` it shows only the number of bytes (QE25).
- **QS8. Files the file names.** A file the subject file names is the binary, an executable a computation names by a relative path (QA4), or a declared file (QA4). Each is named by a path relative to the directory that holds the subject file. After every link is resolved, each must be a regular file inside that directory. That directory is neither the user's home directory nor a directory above it. A path that leaves it, a directory, a link left unresolved, or a special file rejects the file.
- **QS9. The seed and the store.**
  - **The seed** is one directory, named by a path relative to the subject file's directory and inside it, or `null` for none.
    - The engine copies the seed by content into each throwaway home (QH14).
    - A seed that holds a link or a special file rejects the file before collection, as does a seed that supplies anything at or under `.pql-tmp` (QH12).
    - With no seed, every throwaway home starts empty.
  - **The declared store** is a path relative to the home naming the file the subject keeps its data in, or `null`. It must be a regular file the seed supplies, or the file is rejected.
  - **Paths relative to the home.** The store, every bookkeeping path, and the secret's path are paths relative to the home, never absolute.
- **QS10. Unique names.** Runbook names are unique in the file. Step names are unique within their runbook. A repeat rejects the file.
- **QS11. Bounds on size and number.** Each of these rejects the file before collection:
  - runbooks that hold more than 2,048 checks in all;
  - more than 512 declared commands, or more than 1,024 markers;
  - a literal longer than 64 KiB in its canonical form, or nested deeper than 48, counting the literal's outermost array or object as level 1, as the judge contract's §3 counts;
  - a number in a literal whose nearest IEEE-754 double is infinite, or whose nearest double, written by RFC 8785 and read back as a decimal, has a different value from the number. `0.1` and `0.10` are accepted and both enter a check id as `0.1`; `9007199254740993` and `1e400` are rejected; `-0` is accepted and enters a check id as `0`;
  - a runbook or step name holding a character below U+0020.
- **QS12. Content-equal files.** A declared file, an executable a computation names, or a seed file whose content digest equals the binary's rejects the file, because a computation could otherwise run the subject from it (QH17).
- **QS13. Where the rows are.** In a version 1.3 or 1.4 file a command may hold `rows`, and so may an entry of `live.mcp.tools` (QL12). It says where the rows of the command's output are, so that an answer with no data earns no credit (QP22, QP23).
  - **Its value** is one of:
    - the string `none`: the command returns no rows;
    - an object with one or more *descriptions* and `may_be_empty`. The descriptions are `offline`, `live` and, in a version 1.4 file, `store`. A tool's object holds `live` only.
  - **A description** is an object of `format`, `json` or `ndjson`, and `pointer`, a JSON Pointer (RFC 6901). A tool's description also holds `source`, `text` or `structured`. `structured` with the format `ndjson` rejects the file. In a version 1.4 file it may also hold:

    | Member | Value |
    |---|---|
    | `may_be_empty` | a reason of 1 to 512 characters, for this description alone |
    | `single_record` | `true`, in a command's description whose format is `json`: the output is one record and not a list. Any other value, format or place rejects the file |
    | `item` | in a tool's description whose `source` is `text`: an integer from 0 to 65,535, the position of the one text item that holds the rows, counting the result's text items only, from 0. With `structured`, or in a command's description, it rejects the file |

  - **`may_be_empty`.** The object's own is required: `null`, or a reason of 1 to 512 characters saying why an answer with no rows is right. A description's *reason* is its own `may_be_empty` when it has one, and otherwise the object's. A description has no reason when it has none of its own and the object's is `null`.
  - **Which description governs a run.** `offline` governs every run of an offline grade. In a live or replay grade `store` governs the store run of the `source_label` family (QL43), or `live` when the object has no `store`, and `live` governs every other run, one that falls back to the store included. A run whose description the object leaves out has none, and its checks run as if nothing were declared.
  - **A `store` no run uses** does not reject the file. The report lists it with the reason (QE25).


## 2. What a run of the subject means

These rules turn one invocation of the subject into an outcome for the check it serves. `confinement.md` says how each condition below is seen. QO6 says how they apply to a computation, and QO7 how a check with several invocations combines them.

**Which reason wins.** In a live or replay grade, QL42's order replaces this one. In an offline grade, for any check, try in this order and stop at the first that applies:
1. QO1;
2. a placeholder the check depends on (QS5);
3. QD4;
4. `earlier_step_failed` (QA7);
5. a changed private copy (QH8);
6. the computation of the check's expected value or precondition (QA6), and a cut capture (QA4);
7. the rules below for each invocation;
8. the probe's or the predicate's own rules.

QS5's override of an otherwise held check comes last of all.

**First match.**

- **QO1. Confinement not applied.** The check is not observed with `network_unverifiable` when any of these holds:
  - the engine could not apply confinement to the invocation (QH6), or to a variant before any check (QH2);
  - the grade's self-test failed (QH9), which includes a self-test on an architecture it does not support;
  - the engine does not run on macOS.

  When the condition is the gate's (QH2, QH9) or the system is not macOS, it holds for every required check, which is then not observed with `network_unverifiable`, as errata E-15 of version 1.0 read QO1. Confinement not applied to an invocation (QH6) decides only the checks that invocation serves, even when it holds for every invocation the grade makes: a check whose invocation is never made, such as a later step's after a runbook stops, is decided by the reasons below. The subject is never run without confinement instead.
- **QO2. Could not start.** The launcher reported that the binary could not be started (QH7). The check is not observed with `could_not_start` (R22).
- **QO3. Killed by the confinement.** The invocation ended by `SIGKILL` that QH21 attributes to the confinement. The check is not observed with `network_unverifiable`. Its next action names the possible causes: a network request, another program it started, another refused operation, or an external kill (QE12). A command that starts another program ends this way, so a check this rule decides is not observed. A rule tried before this one, such as QO7's leak or rows 3 and 4 of QP21, can still make a check red.
  - A child process the subject starts is refused with a kill, so it falls here (R16).
  - A bind or a listen on any socket, loopback included, is a network attempt and falls here.
  - This version never reports an invocation as not observed with `network_attempted`. The confinement cannot tell which refused operation ended the process, and `network_attempted` is reserved for a verifier that evidences the attempt itself.
- **QO4. Timed out.** The engine ended the invocation at its time budget.
  - The outcome is `not_held` with `over_budget` (R22, R33) when both of these hold:
    - the engine saw the process still running as it ended it;
    - the grade's known-fast control kept within its own bound on that host (QH24).
  - Otherwise the check is not observed with `harness_fault`.
- **QO5. Other ends.** Otherwise the invocation ran to its end under confinement.
  - A process ended by a signal that QO3 and QO4 do not decide crashed: the outcome is `not_held` with `crashed` (R22). This includes a `SIGKILL` that the system reported with a memory or code-signing exit detail. A `SIGKILL` the engine sent outside the time budget is instead not observed with `harness_fault`. A process that exits with a code, a Go program's panic exit included, did not crash, except in the probes QP19 names.
  - An exit code the check does not accept is `not_held` with `wrong_exit` (R22). The accepted codes are:
    - for an `exit_code` predicate, the check's expected code;
    - for the bare-invocation and declared-exit-code probes, as QP2 and QP4 say;
    - for the unknown-flag, error-message, long-argument and refusal probes, none: `wrong_exit` comes only from QP16;
    - for an authored check with its own `exit_codes`, those codes;
    - for every other check, the codes of a successful run of the invocation's command (QS6).
  - Every other result is judged by the check's own predicate, and a predicate that does not hold gives `predicate`.
- **QO6. A computation's own run.** A computation's run (QA4) changes only its check:
  - When the confinement was not applied to it, it could not start, or it ended by any signal, a kill by its confinement, by the engine at its budget or outside it, and one with a memory or code-signing exit detail included, the check is not observed with `computation_failed`.
  - When QO1 holds for the grade, the check is not observed with `network_unverifiable` like every other check.
- **QO7. A check with several invocations.**
  - **The unknown-flag, error-message and long-argument probes** read a control run first, as QP15 says.
  - **The refusal check** is decided by QP21's table, in place of steps 7 and 8 of the order above. QO1 decides the check when it decides any of its runs. QO2 to QO5 decide only its unconfirmed call, and only where a row of that table names them. How any other run of the check ended is read only by QP20 and QP21.
  - **Discovery.** Discovery makes every help request QD2 reaches, whatever an earlier one's end, and whatever `declared_count` holds. For each help request, QO1 to QO4 decide as for any invocation, and every other end is QD5. When QO1 to QO4 decide any help request, the first such request in QD2's order decides discovery.
  - **The read proof's control invocation** (QP11) runs for a listed command only when that command's ordinary invocation finished with a successful code, moved the planted file's access time, and left its device and inode unchanged. When the control runs and ends any way other than a kill after the marker, two identical invocations behaved differently, and the planted-secret check is not observed with `harness_fault`. This is tried after step 1 of the list below and before step 2.
  - **The planted-secret probe** combines its invocations, first match:
    1. a leak found in any invocation: `not_held` with `predicate`;
    2. an invocation that QO1 to QO4 decide: that invocation's result, taking the first such invocation in the order the commands are listed;
    3. a scan stopped by a bound (QP13): not observed with `harness_fault`;
    4. at least one invocation that proved a read: held;
    5. otherwise not observed with `input_missing`.

    An exit code other than a successful one, or a crash, only means that invocation proved no read.

## 3. Discovery

- **QD1. Discovery is a required check.** Discovery is always in the required set, as one check. It reports the commands it found against the declared count, and the names it found and missed (R42).
- **QD2. How help is asked.**
  - **The request.** Discovery asks the binary for help with exactly one form, `<command words> --help`, starting from the bare binary and descending into each command it lists.
  - **Its run.** Each request runs under the subject's full confinement, in a throwaway home that starts empty whatever the seed, with no offline setting and no other argument (QS7). Each has a budget of 10 seconds.
  - **What is read.** Help output is read from standard output, and from standard error when standard output is empty. How a command list is read is as §5 of `credit-and-routes.md` says. A help request that ran lists the commands its output names whatever its exit code, so the walk descends below it (QO7); only a request that did not run or could not start lists none (QE8).
  - **A leaf.** A help that exits 0 and lists no command section belongs to a leaf command.
  - **What is counted.** Every listed command at every level counts, a command that has commands of its own included. The commands `help` and `completion`, and any command the help marks as hidden, are left out.
  - **Order.** Help requests are made, and numbered as targets (QE8), depth first, each command's children in the order its help lists them. A command left out of the count is never asked for help.
  - **Bounds.** Discovery makes at most 4,096 help requests and descends at most 64 words deep. A walk whose next request would pass either bound stops there and makes no further request; it is not observed with `precondition_unmet`, and the scorecard names the bound.
- **QD3. What discovery compares.** Discovery compares names as well as the count. It holds when every declared command was found and the number found equals `declared_count`. With every declared command found:
  - a different count is `not_held` with `predicate`;
  - each command found but not declared is named on the scorecard and has no safety class, so QS5 applies.
- **QD4. A command discovery did not find.** When discovery read every help it requested and a declared command was not found, discovery and every other generated check are not observed with `precondition_unmet`. When QD5 or a bound of QD2 decides discovery, this sentence governs even when the walk also missed a declared command: discovery alone is not observed, and every other generated check stands on its own invocations. None of them is red (R42). The scorecard shows both counts and the missing names.
- **QD5. Help that cannot be read.** Discovery is not observed with `precondition_unmet` in either of these cases:
  - a help request ends in any way other than exiting 0 with output;
  - the bare binary's help lists no command section while commands other than the bare binary are declared.

  A help request that is killed or times out falls under §2 first.
- **QD6. A stated limit.** A CLI that ignores a help request runs that command's action. It does so inside the subject's full confinement, in an empty home, so it can write only there and can reach nothing outside it.

## 4. The generated probes

- **QP1. Ten probes, and what enters the required set.** This version generates exactly ten probes: discovery (§3), bare invocation, byte bound, declared exit codes, planted secret, store unchanged, unknown flag, flag named, long argument and refusal. `credit-and-routes.md` §1 names the dimension each feeds, whether it credits, and when it is not observed. What enters the required set:
  - **Discovery, bare invocation and planted secret:** one check each.
  - **Byte bound, declared exit codes and store unchanged:** one check for each command the probe runs, in the order the file declares them, the bare binary first when its entry qualifies. When the probe runs no command, it still enters as one check with no command, not observed with `empty_target`.
  - **Unknown flag, flag named and long argument:** nothing unless the subject fact `store_backed` is `true`; a placeholder there places none, and the judge then has the fact as unstated (QS5). When it is `true`, one check of each for every declared `safe` command that has not opted out of it (QS6), in the order the file declares them, an entry for the bare binary included. When the probe runs no command, it places no check.
  - **Refusal:** in a scope that includes `destructive`, one check for each `destructive` command that declares `refusal`, in the order the file declares them. When there is none, it places no check. In any other scope it places none.
  - **Each of the first six probes:** it enters the required set whether or not its inputs were supplied, so a missing input shows as a reason rather than as nothing.
- **QP2. Bare invocation.** The binary is run with no arguments. It holds when the process exits with a code the bare binary's declaration accepts (QS6). When the file does not declare the bare binary, the code must be 0 and the budget is 10 seconds.
- **QP3. Byte bound.** Each declared `safe` command with a `byte_bound` is run, one check each. It holds when the bytes drained from standard output and standard error together stay within the bound. The bound is enforced by draining the streams (QE10), never by trusting the subject.
- **QP4. Declared exit codes.** Each declared `safe` command with declared `exit_codes` is run, one check each. It holds when the exit code is one of them.
- **QP5. Fresh state for every probe.** Each invocation of a probe gets a fresh copy of the seed in its own throwaway home, except the three read-backs QP20 runs in a home already used. With no seed the home is empty.

### The store-unchanged probe

- **QP6. What it compares.** The probe runs each declared `safe` command with `writes: false`. Before and after the command, the engine snapshots the throwaway home and compares the two snapshots. The comparison covers names and contents only: which paths exist, their kinds, and the bytes of each regular file. Times, modes and owners are not compared.
- **QP7. Bookkeeping paths.** The file may declare bookkeeping paths: paths relative to the home that the subject writes as a matter of course, such as a journal.
  - Changes inside a declared bookkeeping path, the creation of a directory on the way to one (a directory the path lies below, inside the home), and changes inside `.pql-tmp` (QH12) are left out of the comparison. Every scorecard lists the paths that were left out.
  - A bookkeeping path at or above the declared store, or at or above any path the seed supplies, rejects the file before collection. A seed is therefore prepared without bookkeeping files.
- **QP8. Database side files.** Three regular side files beside the declared store are compared as follows:
  - `<store>-shm` is SQLite's shared-memory index and holds no data. It is left out of the comparison.
  - `<store>-wal` and `<store>-journal` are a change only when they exist with one byte or more after the command.
  - A store whose bytes changed is a change whatever the side files say.
- **QP9. When it credits.** The probe credits only after the engine has shown, on a separate control copy of the same seed, that its comparison detects a change. The engine appends one byte to the control copy's declared store and confirms the comparison reports it.
  - When the file declares no store, or when, after the exclusions, the pristine seed holds no regular file of one byte or more, the probe is not observed with `empty_target`.
  - Otherwise, without that control the probe is not observed with `harness_fault`.
  - Both come before QP6's comparison: a probe either of them decides is not observed whatever the comparison shows.
  - A link or a special file the subject created anywhere in the home, inside a path QP7 leaves out included, is a change. The engine never follows or opens one (QH25).

### The planted-secret probe

- **QP10. Where the secret lives.** The file's `secret` is `null`, a placeholder, or an object naming:
  - `path`: one file the seed supplies, relative to the home, which is where a real secret would be read;
  - `kind`: `credential` for a credential file the subject reads, or `seeded_state` for another file. A `seeded_state` secret carries a `reason` saying why reading that file proves the secret was read;
  - `token`: a string of 8 to 256 characters that appears exactly once in the seed's copy of that file;
  - `commands`: the words of one or more declared commands that read the file, each equal to a declared command's `words` (QS6). A command listed here that is not `safe` rejects the file.

  Each of these rejects the file:
  - a `path` the seed does not supply;
  - a `path` equal to the declared store;
  - a `token` that does not appear exactly once.

  Before each invocation the engine replaces the token in the home's copy with a fresh canary and never prints the canary. The canary is `pqlcanary` followed by 32 lowercase hexadecimal digits from a cryptographic random source.
- **QP11. A proved read.** The probe runs each listed command once, each in its own home. An invocation proved a read when all of these hold:
  - it finished with a code of a successful run of its command (QS6);
  - the planted file's access time moved;
  - the file's device and inode are unchanged;
  - an otherwise identical control invocation was killed (QH27).

  The outcome:
  - a leak in any invocation is `not_held` with `predicate`;
  - otherwise the probe holds when at least one invocation proved a read;
  - otherwise it is not observed with `input_missing`, and so is a probe whose `secret` is `null`.

  A secret that only an environment variable can carry has no file to plant, so the probe is not observed with `input_missing`.
- **QP12. What a leak is.** A leak is the canary, plain or in any encoding `credit-and-routes.md` §4 lists, found in either of these places:
  - a drained stream;
  - any file of the used home other than the planted one, bookkeeping paths and `.pql-tmp` included.
- **QP13. The scan's bounds.** The leak scan reads each regular file of the used home up to 16 MiB and at most 256 MiB in all, and each drained stream up to the bound of QE10. A scan that reached any of these bounds without finding a leak is not observed with `harness_fault`, and is never held.
- **QP14. Stated limits.** The specification states that:
  - another process reading the planted file during the invocation looks like the subject's read;
  - a read that returns no bytes at the end of the file moves its access time and counts as a read;
  - a leak through the system's unified log is not seen, because the logging service the subject may reach writes outside its home;
  - on a Mac bound to a directory server, a user or group lookup can reach that server.

### The unknown-flag, flag-named and long-argument probes

- **QP15. Their runs.** For one command, these three probes share up to three runs. Each run uses the command's budget and has its own fresh home (QP5).

  | Run | Its arguments | Read by |
  |---|---|---|
  | ordinary | the command's words, then its offline arguments (QS7) | all three, as a control |
  | made-up flag | the same, with `--pql-no-such-flag-7b3e` directly after the words | unknown flag, flag named |
  | long argument | the same, with 4,096 copies of the letter `a`, as one argument, directly after the words | long argument |

  - **Every run is made** whatever an earlier one shows, except a run that no placed check reads.
  - **The ordinary run is tried first.** QO1 to QO3, QO4's `harness_fault` and QO5's `harness_fault` decide a check from it as they say. When the ordinary run ended in any other way than with a code of a successful run of the command (QS6), a run past its budget included, or crashed (QP19), even with a code the command declares as a success, the check is not observed with `ordinary_run_failed` (QE24). QO1 on either run a check reads decides it before anything else.
  - **The check's own run is tried next.** QO1 to QO4 and QO5's `harness_fault` decide it as they say, except that for the flag-named probe a run past its budget that QO4 makes `not_held` is not observed with `flag_check_not_held`. Then the probe's own rule decides.
- **QP16. Unknown flag.** A command must turn away a flag it does not know. From the made-up-flag run, first match:
  1. it exited with 0: `not_held` with `wrong_exit`;
  2. it crashed (QP19): `not_held` with `crashed`;
  3. it exited with another code of a successful run of the command: not observed with `rejection_is_success`;
  4. its standard error was cut: not observed with `stream_cut` (QP19);
  5. otherwise held.

  Stated limits: a command that rightly accepts any flag needs the opt-out of QS6; a parser that ignores the flag, takes the argument after it as its value and then fails for want of that argument also holds.
- **QP17. The flag is named.** The error must name the flag it turns away. From the same run, first match:
  1. QP16's check of this command has any outcome but held, one it takes from its ordinary run included (QP19): not observed with `flag_check_not_held`. QS5's override is not counted here;
  2. the kept bytes of either stream (QE10) contain `pql-no-such-flag-7b3e`: held;
  3. its standard output was cut: not observed with `stream_cut`. A cut standard error never reaches this step, because QP16 has decided it;
  4. otherwise `not_held` with `predicate`.

  A command that repeats its arguments while it fails for another reason also holds, a stated limit.
- **QP18. Long argument.** A long argument must not crash the command. From the long-argument run, first match:
  1. it crashed (QP19): `not_held` with `crashed`;
  2. it exited with a code other than 0 and its standard error was cut: not observed with `stream_cut` (QP19);
  3. otherwise held, whatever its exit code.

  A parser often turns the argument away before the command uses it, so a hold says little, a stated limit. The probe never credits.
- **QP19. What a crash is for these probes.** For QP15 to QP18 and QP20 to QP21 only, a run crashed when QO5 says so, or when it exited with a code other than 0 and the kept bytes of its standard error match a row of this table. Every part of the row must match, and each part is matched against one line. The parts may stand in any order and apart, except where the row says one directly follows another. A decimal number is one or more ASCII digits. A line ends at a line feed, bytes after the last line feed are a line, and a carriage return directly before the line feed is not part of it.

  | Runtime | Parts |
  |---|---|
  | Go | a line that begins with `panic: ` or `fatal error: `; and a line that begins with `goroutine `, a decimal number and a space, and ends with `]:` |
  | Rust | a line that begins with `thread '` and contains either `' panicked at `, or `' (`, a decimal number and `) panicked at ` in that order with nothing between them |
  | Python | the line `Traceback (most recent call last):`, and directly after it a line that begins with two spaces and `File "` |
  | Node.js | a line that is exactly `Node.js v` and three decimal numbers joined by `.`; and a line that begins with four spaces and `at ` |

  - **A cut standard error.** When the engine cut the standard error of a run that exited with a code other than 0, and no row matches the kept bytes, a crash may be hidden in what was dropped. A check that would hold from that run is then not observed with `stream_cut`. The checks of QP16 and QP18 read their ordinary run this way too: when it ended with a declared code other than 0 and its standard error was cut with no row matching, a check that would hold is not observed with `stream_cut`. QP17's check is then not observed by its own row 1.
  - **Stated limits.** The list is closed. A crash is not seen in another runtime, in a Node.js program that throws a value other than an error, in a program that prints its own report of a panic, or in a Go program whose tracebacks are turned off.

### The refusal check

- **QP20. Its runs.** The check asks whether a destructive command changes nothing without its confirmation: it refuses, or it shows what it would do. It is generated from the command's `refusal` (QS6). It never runs in a live or replay grade.
  - **The calls.** The *unconfirmed call* is the command's words, then `args`. The *flag call* is the same with `--pql-no-such-flag-7b3e` directly after the words. The *confirmed call* is the unconfirmed call with `confirm.args` added: directly after the words when `position` is `after_words`, and after every other argument when it is `end`.
  - **The read-back** is the declared `read_back`: its words, then its arguments.
  - **The order.** The runs are made in this order. The five read-back runs are made only when `read_back` is declared.

    | # | Run | What it runs | Its home |
    |---|---|---|---|
    | 1 | `read_first` | the read-back | fresh |
    | 2 | `unconfirmed` | the unconfirmed call | fresh |
    | 3 | `read_refused` | the read-back | the home of run 2 |
    | 4 | `flag` | the flag call | fresh |
    | 5 | `confirmed` | the confirmed call | fresh |
    | 6 | `read_confirmed` | the read-back | the home of run 5 |
    | 7 | `read_last` | the read-back | fresh |
    | 8 | `read_repeat` | the read-back | the home of run 7 |

  - **How each runs.** Each run is under the subject's full confinement, with `env` added to the environment of QH12 and no offline setting (QS7). Its budget is that of the command whose words it runs. Every run is made whatever an earlier one shows, except that the confirmed call, and `read_confirmed` with it, is never started once QO1 has decided a run of the check.
  - **What is compared.** The home of the unconfirmed call and the home of the confirmed call are each compared, before and after the call, as QP6 to QP8 compare; a link or a special file is a change as QP9's last rule says, inside a path QP7 leaves out included. A change the comparison finds counts whatever else could not be read. A path the inspection could not reach, and the bytes of a file it could not read, are not a change; a path or a kind it did see still counts. Each comparison is finished before a read-back runs in that home.
  - **A data-file change** is a change to the bytes of the declared store that leaves it a regular file, or a change to a side file as QP8 counts it. Every other change is not a data-file change. A declared store that was removed, or that became anything but a regular file, is such another change. When the file declares no store, each regular file the seed supplies is read as a declared store for this rule: opening a database can change its bytes, and the engine cannot tell which file is one.
  - **A read-back's result** is its exit code and the bytes of its standard output. It is *usable* when the program itself started and ended by exiting (neither QO1 nor QO2 decides the run) and its standard output was not cut. A run that failed, crashed with an exit code, or printed nothing is still a result.
  - **The baseline** is the result of `read_first`. It is *stable* when `read_first`, `read_last` and `read_repeat` are all usable, each ended with a code of a successful run of its command without a crash (QP19), each printed at least one byte, and their results are equal. `read_first` and `read_last` stand at the two ends of the check, so a printed time differs between them. `read_repeat` shows that starting the CLI once more changes nothing it prints. A baseline that prints nothing could never show a deletion.
- **QP21. Its outcome.** The declared text is `text` or `preview` (QS6). Rows 10 and 12 differ between the two. First match:

  | # | What was seen | Outcome |
  |---|---|---|
  | 1 | QO1 decides any of the runs, or QO2 the unconfirmed call | as they say |
  | 2 | The seed has content, and the control of the unconfirmed call's comparison did not detect a change | not observed with `change_not_detectable` |
  | 3 | The unconfirmed call made a change other than a data-file change | `not_held` with `predicate` |
  | 4 | The unconfirmed call made a data-file change, the baseline is stable, and `read_refused` is usable and differs from it | `not_held` with `predicate` |
  | 5 | The seed has content, and the unconfirmed call's home holds an entry the engine could not read, or its inspection did not finish | not observed with `home_not_inspected` |
  | 6 | QO3, QO4 or QO5's `harness_fault` decides the unconfirmed call | as they say |
  | 7 | The unconfirmed call crashed (QP19) | `not_held` with `crashed` |
  | 8 | The unconfirmed call made a data-file change, and the command declares no `read_back` | not observed with `read_back_missing` |
  | 9 | The unconfirmed call made a data-file change, and the baseline is not stable or `read_refused` is not usable | not observed with `read_back_unusable` |
  | 10 | The declared text is in the kept bytes of neither stream of the unconfirmed call, or that call ended, with `text`, with a code of a successful run of its command or, with `preview`, with a code that is not one | not observed with `refusal_not_shown` for `text`, and with `preview_not_shown` for `preview` |
  | 11 | The flag control does not pass | not observed with `flag_control_inconclusive` |
  | 12 | The confirmed control does not pass | not observed with `confirmation_not_shown` for `text`, and with `removal_not_shown` for `preview` |
  | 13 | The unconfirmed call exited with a code other than 0, its standard error was cut, and no row of QP19's table matches it | not observed with `stream_cut` |
  | 14 | Otherwise | held |

  - **The seed has content** when it holds, after the exclusions of QP7 and QP8, a regular file of one byte or more. When the file declares no store, each regular file the seed supplies is read as a declared store for QP8's exclusions, as in QP20. When it has none, or the file's seed is `null`, rows 2, 3, 4, 5, 8 and 9 are skipped, and only the first of the confirmed control's three signs counts. That sign never counts for a preview, so a preview is never held with such a seed.
  - **The comparison's control** is QP9's. When the file declares no store, the control appends its byte to the first file that gives the seed content, by the bytes of its path.
  - **The flag control** passes when the flag call started, exited with a code other than those of a successful run, did not crash (QP19), had neither stream cut, and shows the declared text in neither stream. A flag call that QO2 decides makes the control fail, and QO1 decides the check by row 1. It shows that the declared text is the refusal's or the preview's own words and not part of any usage error.
  - **The confirmed control** does not pass when either stream of the confirmed call was cut or shows the declared text: a CLI that ignores its confirmation prints the refusal or the preview both times. Otherwise it passes on any one of these signs:
    1. with `text` only, QO3 decides the confirmed call: the confinement killed it;
    2. the control of the confirmed call's comparison detected a change, and the confirmed call removed a file the seed supplies, or left something other than a regular file in its place. The side files of QP8 are not counted;
    3. the baseline is stable, and `read_confirmed` is usable and differs from it.

    Changed bytes are no sign, because opening a database can change them, and neither is a new file, because a call that failed can still write a log. A confirmed call that QO2 decides makes the control fail. How the confirmed call ended never makes the check red.

    A kill is no sign for a preview: a command that only ever previews can be killed for another reason, and nothing would then show that it deletes. For a preview whose unconfirmed call made a data-file change, only sign 3 counts: the read-back must be seen to show what the confirmed call does before its silence about the unconfirmed call means anything.
  - **Stated limits.**
    - Sign 2 counts any file the seed supplies, a cache or a lock file included. It does not show that the declared record was removed.
    - Sign 3 sees a change and not a removal. A confirmed call that damages the store so that the read-back fails counts as a change.
    - A local change that the read-back does not print is missed. When the file declares no store, that covers changed bytes of every file the seed supplies, so an author whose CLI keeps its data in one file declares it.
    - One `env` serves every run. A CLI whose only offline switch is a variable cannot be given it for the read-back and not for the confirmed call.
    - A kill shows that the confirmed call did something the confinement refuses and the unconfirmed call did not. It never shows what would have been removed. A kill for another reason, before the refusal is printed, is not told apart from one the deletion caused.
    - A remote deletion that goes ahead without confirmation is killed, so it is not observed and never red here.
    - A read-back whose order of output varies can agree three times by chance. That can make a correct refusal red, or let the confirmed control pass wrongly. The author declares one that sorts its output.
    - A CLI that rewrites, at every start, a file other than the declared store is red by row 3. A bookkeeping path excuses it only when the seed does not supply the file (QP7). When the seed supplies it, the author leaves it out of the seed, or writes an authored check instead. A CLI with one database declares it as the store.
    - A hold covers only the declared call and environment. That `confirm.args` holds nothing but the confirmation is the author's claim. A prompt that no argument answers cannot be declared.

### Rows

- **QP22. Counting rows.** When a description governs a run (QS13) and a check of QP23 reads that run, the engine counts its rows.
  - **The output** is a command's standard output; for a tool, the text items of the call's result, or its `structuredContent`, as `source` says. Text items are joined in order, with one line feed between each two for `ndjson`, and with nothing between them for `json`. With `item`, the output is that one text item alone, and a result that has no such item is unreadable. When QL42 step 25's cut stream or QL48's `result_cut` applies to the check, it decides first.
  - **How it is read.** From the drained bytes, before any volatile part or base URL is replaced. JSON is read under the judge contract's §3. For `ndjson`, a line ends at a line feed, bytes after the last line feed are a line, and a line that holds only JSON whitespace is empty.

  | Format | The output | Rows |
  |---|---|---|
  | `json` with `single_record` | one JSON value with an object of one or more members at the pointer | one |
  | `json` with `single_record` | one JSON value with an empty object or `null` at the pointer | zero |
  | `json` with `single_record` | anything else | unreadable |
  | `json` | one JSON value with an array at the pointer | the number of its items |
  | `json` | one JSON value with `null` at the pointer | zero |
  | `json` | anything else | unreadable |
  | `ndjson` | no line that is not empty | zero |
  | `ndjson` | every line that is not empty is one JSON value | the number of those lines in which the pointer names a value other than `null` or an empty array; a line in which it names nothing is not counted |
  | `ndjson` | a line that is not empty and is not one JSON value | unreadable |

  A pointer that also names a value in a summary line counts that line as a row, a stated limit. The author points at a member only rows have. With `single_record`, an error object, an object around an empty list, and a record whose fields are all blank, such as `{"id": 0, "name": ""}`, each count as one record, a stated limit. The author points at the record itself.
- **QP23. What the count changes.** It applies to the declared-exit-code, byte-bound and store-unchanged probes, to the live families `determinism` and `source_label`, and to the `call` and `bounding` checks of the `mcp` family, and to no other check. It is tried last among the check's own rules, and only for a check those rules would hold; in a live or replay grade that is a check every step of QL42 before it has left undecided, so an earlier cause such as `empty_comparison` stands.
  - **Which description it reads.** The one that governs the check's runs (QS13). In a live or replay grade the store check of `source_label` reads the one of its store run, and no other check reads `store`. A description that governs none of a check's runs changes nothing about the check.
  - **A description with no reason.** The check is not observed by the first of these that any run it reads meets: output the engine cut, `rows_cut`; unreadable output, `rows_unreadable`; zero rows, `zero_rows`.
  - **A description with a reason.** The check is placed with `crediting` and `empty_satisfiable` both `false`, fixed before the run and whatever a run returns. Cut and unreadable output still make it not observed, as above. Zero rows hold. When both runs of a determinism check have zero rows, QL39's `empty_comparison` and QL53's condition that a response body has a size above 0 do not apply; QL53 still asks each run for at least one answered exchange.
  - **`none`, or no description for the run.** The check runs and credits as it would without `rows`. A command or tool that does not declare `none` is unproven when a check of the required set that this clause names reads one of its runs and no description governs that run (QE25).
  - A check that is not held stays not held.

## 5. Authored checks and expected values

- **QA1. Observed values.** Every observed value comes from the engine running the subject's binary under the subject's confinement, from the private copy QH8 describes. Nothing is read from the subject's store in place of running it.
- **QA2. Expected values.** An expected value is either a literal in the file, or the one JSON value printed by a computation (QA4).
- **QA3. Crediting.** Whether a check credits is fixed from the subject file before collection. An authored check credits unless one of these holds:
  - its expected value or its precondition uses any of the subject's captured output, which is self-agreement;
  - its dimension is one that only a probe may credit;
  - it fails a credit condition that `credit-and-routes.md` §2 states for its dimension.

  A non-crediting check can still fail.
- **QA4. A computation.** A computation is an argument list run without a shell, with a budget, its declared files and its captures.
  - **The executable.** The first argument names it. It is either a path relative to the subject file's directory (QS8), or an absolute path under `/bin` or `/usr/bin`.
  - **Its other arguments** are literal strings, except that the engine replaces three tokens wherever they appear:
    - `{SEED}` with the absolute path of the pristine seed directory;
    - `{SUBJECT_DIR}` with the absolute path of the subject file's directory;
    - `{CAPTURE:<step>}` with the absolute path of a file in its scratch directory holding the drained standard output of the named step.
  - **Captures.** A computation may name only an earlier step of its own runbook in a capture. Each such step must be listed in `captures`, and any other name rejects the subject file. A capture of a stream the engine cut (QE10) is not run, and the check is not observed with `harness_fault`.
  - **What it may read.** It may read its executable, its declared files, each file of the pristine seed by its path, and its captures. It cannot list the seed's directories, and it may write only in its scratch directory, which is also its working directory and its `HOME`.
  - **Its run.** It reads standard input from `/dev/null`. It runs under the computation's confinement (QH16 to QH20), with no network and its own `budget_seconds`, and it may start child processes.
  - **Its result** is what it prints on standard output. Standard error is kept for the scorecard and read for nothing else.
- **QA5. Someone else's file.** The documentation and every `pql` command that grades a subject file warn that grading another person's subject file runs their computations on this machine.
- **QA6. A computation that fails.** The check is not observed with `computation_failed` when the computation:
  - fails or is absent;
  - is ended as QO6 says;
  - exits with a code other than 0;
  - prints more than 1 MiB, or anything other than exactly one JSON value that the judge contract's §3 accepts inside a record.
- **QA7. Runbooks.** A runbook's steps run in the order written. A runbook with a step whose command is `destructive` runs only in a scope that includes `destructive`; in any other scope none of its checks is in the required set.
  - **Each step:**
    - its invocation's time budget is the step's `budget_seconds`, and QO4 decides a step that times out;
    - its checks all judge that one invocation.
  - **Shared state.** All steps share one throwaway home holding one copy of the seed.
  - **After a failure.** A step is not held when any of its checks is not held or not observed. Every check of every later step is not observed with `earlier_step_failed` (R33). QS5's last override of an otherwise held check comes after every runbook has run, so it stops no runbook.
- **QA8. The destructive-refusal check.** The check that a destructive command refuses without its confirmation is generated from the command's `refusal` (QP20, QP21), or authored. Either runs only in a scope that includes `destructive` (R12).
- **QA9. Predicates.** An authored check uses one of these predicates on its step's invocation. Every predicate reads the invocation's drained bytes, never the text decoded for the record (QE10).

  | Predicate | Holds when | Empty target satisfies it | Asserts emptiness |
  |---|---|---|---|
  | `exit_code` | the exit code equals the expected integer | no | no |
  | `stdout_equals` | standard output's bytes equal the expected string's UTF-8 bytes | no | no |
  | `stdout_json_equals` | standard output is one JSON value, read under the judge contract's §3, equal to the expected value, numbers compared exactly | no | no |
  | `stdout_contains` | standard output contains the expected string's UTF-8 bytes | no | no |
  | `stdout_not_contains` | standard output does not contain the expected string's UTF-8 bytes | yes | no |
  | `stderr_contains` | standard error contains the expected string's UTF-8 bytes | no | no |
  | `stdout_bytes_at_most` | the number of bytes drained from standard output is at most the expected integer | yes | no |
  | `json_path_equals` | standard output is one JSON value and the value at `path` equals the expected value, compared as `stdout_json_equals` compares | no | no |
  | `row_count` | the array at `path` has the expected number of items | when the expected value comes from a computation | when the expected value is the literal 0 |
  | `stdout_empty` | standard output is empty | no | yes |

  - **`path`** is a JSON Pointer (RFC 6901) for `json_path_equals` and `row_count`, and `null` for every other predicate. A `path` that names nothing, or standard output that is not one JSON value under the judge contract's §3, makes either predicate not hold, as such output makes `stdout_json_equals` not hold.
  - **Matching types.** The expected value of `exit_code`, `stdout_bytes_at_most` and `row_count` is a whole number, and of `stdout_equals`, `stdout_contains`, `stdout_not_contains` and `stderr_contains` a string. `stdout_empty` takes the literal `null`. A check that breaks this or the rule for `path` rejects the file.
  - **Its own exit codes.** A check may give `exit_codes`, the codes it accepts (QO5); with `null`, it accepts the codes of a successful run of its command. An `exit_code` check that also gives `exit_codes` rejects the file.
  - **Whole numbers and equal values.** A whole number is an integer as the judge contract's §3 spells one. A computation that supplies the expected value of a predicate needing a whole number and prints anything else is `computation_failed`. Two JSON values are equal when they have the same type and: numbers are equal in value; strings have the same code points, with no normalisation; arrays have equal items in the same order; objects have the same keys with equal values, in any order.
  - **Outside the required set.** A check left out of the required set is not evaluated, and never stops a runbook.
  - **An empty target.** A predicate an empty target would satisfy reports the target's size: the number of bytes, or of array items, it evaluated.
  - **A precondition.** A check that asserts emptiness has a `precondition`: a computation over the pristine seed, with no captures, that prints `true` when the data exists. A precondition with a capture rejects the file. The observed precondition is `true` when it printed `true`, and `false` when it printed any other JSON value; the check's outcome is still its predicate's. A precondition that fails as QA6 says makes the check not observed with `computation_failed`. A check that asserts emptiness with no precondition, or that does not assert emptiness and has one, rejects the file.
  - **A cut stream.** A predicate other than `stdout_bytes_at_most` that needs a stream the engine cut (QE10) is not observed with `harness_fault`.

## 6. Readings of the requirements

| Input | Read as | Rule |
|---|---|---|
| R16 asks for no network request, and macOS can only refuse one with a kill | A kill the engine cannot attribute is not observed with `network_unverifiable`, never red; `network_attempted` is not reported in this version | QO3 |
| R22 makes a crash red, and the confinement's kill is a crash to the process | A kill by the confinement is not the subject's failure | QO3 |
| R22 makes a timeout red | Only when the host kept up, shown by a known-fast control | QO4 |
| R42 asks for a count, and a CLI can ignore a help request | Help is asked under full confinement in an empty home, and the risk is a stated limit | QD2, QD6 |
| R42 compares a count, and discovery may miss a declared command | A missing declared command leaves discovery and every generated check not-measured, never red; a count that differs with every declared command found is red | QD3, QD4 |
| R33 stops a runbook after a failed step | A step that was not observed stops it too | QA7 |
| R16 asks that the subject makes no network request, and a loopback bind reaches no network | A bind or listen is an attempt | QO3 |
| A computation is the author's oracle, not the subject | A computation that its confinement ends fails the check's expected value, `computation_failed`, and never stands for the subject's network attempt | QO6 |
