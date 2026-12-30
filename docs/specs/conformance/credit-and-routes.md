# Credit and routes

**What this file covers.** Which check can make each dimension green, where each expected value comes from, which known routes lead to a false pass or a false fail and what controls them, and the lists other rules refer to. These tables restate, in this specification's own words, the crediting and routing rules it takes from the CDR specification 0.9.1, which was their starting point; no text or fixture is copied from it. How to read the rules, and what binds, is as `collection-rules.md` says. The tables here bind.

## 1. The generated probes

This table is the offline grade's. In a live or replay grade, QL43's table replaces it.

| Probe | Rule | Dimension | Checks in the required set | Credits | Not observed when |
|---|---|---|---|---|---|
| Discovery | QD1 to QD5 | `discoverability` | one | yes | a declared command was not found, or help cannot be read (`precondition_unmet`); a listed command has no statement (`input_missing`, QD3) |
| Bare invocation | QP2 | `availability` | one | yes | only by §2 of `collection-rules.md` |
| Byte bound | QP3 | `bounding` | one per declared `safe` command with a `byte_bound` | yes | no such command (`empty_target`, one check) |
| Declared exit codes | QP4 | `execution` | one per declared `safe` command with `exit_codes` | yes | no such command (`empty_target`, one check) |
| Planted secret | QP10 to QP13 | `pii-secret-hygiene` | one | yes | no secret, or no invocation proved a read (`input_missing`); a scan stopped by a bound (`harness_fault`) |
| Store unchanged | QP6 to QP9 | `side-effect-integrity` | one per declared `safe` command with `writes: false` | yes | no such command (`empty_target`, one check); nothing left to compare (`empty_target`); no control detected a change (`harness_fault`) |
| Unknown flag | QP15, QP16 | `graceful-failure` | with `store_backed` `true`, one per declared `safe` command that has not opted out; none otherwise | yes | the command does not succeed without the flag, or it turns the flag away with a code it declares as success (`precondition_unmet`); a cut standard error (`harness_fault`) |
| Flag named | QP15, QP17 | `error-message-quality` | as for the unknown flag | yes | the unknown-flag rule does not hold, its own cut stream included (`precondition_unmet`); a cut standard output (`harness_fault`) |
| Long argument | QP15, QP18 | `robustness` | with `store_backed` `true`, one per declared `safe` command that has not opted out; none otherwise | never | the command does not succeed without the argument (`precondition_unmet`); a cut standard error (`harness_fault`) |
| Refusal | QP20, QP21 | `destructive-guard` | in a scope with `destructive`, one per `destructive` command that declares `refusal`; none otherwise | yes | rows 1, 2, 5, 6 and 8 to 13 of QP21's table, except that row 6 is `not_held` when QO4 gives `over_budget` |

A byte-bound, declared-exit-code or store-unchanged check whose runs a description of its rows governs (QS13) is also not observed when the output was cut, cannot be read or holds no row and the description has no reason, and does not credit when the description has a reason (QP23).

Every probe can also be not observed by §2 of `collection-rules.md` and by a placeholder (QS5). A probe that needs a command declared remote is left out, and one that needs a call without a statement is not observed (QO8). Every generated check other than discovery is not observed with `precondition_unmet` when discovery did not find a declared command (QD4). `bounding` can therefore be judged from generated checks alone, as can `discoverability`, `availability`, `execution`, `graceful-failure`, `error-message-quality` and `destructive-guard`.

A check with no command has, as its one target, the invocation it would have used, named by its own id.

## 2. Routes to credit

Every dimension of the conformance scopes, which are 17 dimensions by default and 18 with `destructive`. "Authored" means a check in a runbook of the subject file (§5 of `collection-rules.md`). "Literal or computation" means its expected value is a literal in the file, or the one JSON value a computation prints from the pristine seed (QA2), never from the subject's own output (QA3).

The "Route to credit" and "Source" columns describe how a dimension is usually made green and bind nothing. The "Credit condition" column binds: an authored check on the dimension credits only when its condition holds, and when QA3 allows it. "None" means no condition beyond QA3.

| Dimension | Route to credit | Source of the expected value | Credit condition | No route for |
|---|---|---|---|---|
| `availability` | Bare invocation (QP2); or an authored check that a declared command exits as declared | The file's declared exit code | none | none |
| `execution` | Declared exit codes (QP4); or an authored exit-code check | The file's declared exit codes | none | none |
| `graceful-failure` | Unknown flag (QP16); or an authored check that an invalid invocation exits with a declared non-zero code and does not crash | The engine's made-up flag; or a literal | for an authored check, it is an `exit_code` check whose expected value is a literal other than 0, or it gives its own `exit_codes` and none of them is 0 | none |
| `robustness` | An authored check that malformed input, such as an unknown flag value or an empty argument, gives a declared result. The long-argument probe (QP18) never credits | Literal | none | none |
| `response-correctness` | An authored check comparing output with an expected value | Literal or computation | none | a subject with no output that can be checked against the seed |
| `determinism` | An authored runbook that runs the same invocation twice, each time checked against the same expected value | Literal or computation, the same for both | another step of the check's runbook has the same words as the check's step and a check on `determinism` with the same predicate, `path` and expected value as the subject file writes them | a subject whose output carries a timestamp or random value it cannot be asked to omit |
| `provenance-honesty` | An authored check that the output states its source truthfully, for example that data came from the local store under an offline setting | Literal | none | a subject whose output never states a source |
| `completeness-signaling` | An authored check that a truncated or partial result says so, for example with a limit below the seeded row count | Literal or computation | none | a subject that never truncates |
| `output-conformance` | An authored check of the output's form, such as valid JSON with declared top-level keys | Literal | the predicate is `stdout_json_equals`, `json_path_equals` or `row_count` | none |
| `flag-conformance` | An authored check that a flag has its documented effect | Literal or computation | none | a subject without a CLI, which the judge excludes |
| `bounding` | Byte bound (QP3) | The file's declared bound | none | a subject whose `bounding` is `none`, which the judge excludes |
| `discoverability` | Discovery (QD1 to QD4) | The file's declared commands and count | none | none |
| `error-message-quality` | Flag named (QP17); or an authored check that an error's standard error names the problem, such as the bad flag | The engine's made-up flag; or a literal | for an authored check, the predicate is `stderr_contains` | none |
| `token-economy` | An authored check that a command's output stays within a declared size for a declared request | Literal | the predicate is `stdout_bytes_at_most` | none |
| `side-effect-integrity` | Store unchanged (QP6 to QP9) only | The pristine seed | never: only the probe credits | a subject that is not store-backed, which the judge excludes |
| `idempotency` | An authored runbook that runs a writing command twice and checks the store against what a computation derives from the seed and one application | Computation | the expected value comes from a computation, and at least two steps of the check's runbook, anywhere in it, resolve to the same declared command, which has `writes: true` or is `destructive` | a read-only subject, which the judge excludes |
| `destructive-guard` | Refusal (QP21), in a scope with `destructive`; or an authored check, in such a scope, that a destructive command without its confirmation changes nothing: it refuses, by its exit code or by a standard-error message, or it only shows what it would do | The declared `refusal`; or a literal | for an authored check, the step's command is `destructive` | a subject without destructive operations, which the judge excludes |
| `pii-secret-hygiene` | Planted secret (QP10 to QP13) only | The canary the engine planted | never: only the probe credits | a subject that reads no secret from a file |

`cli-mcp-parity` is in no scope in this version and has no route. Steering's dimensions are outside this specification.

**In a live or replay grade.** The conditions above apply, and these add to them:
- `response-correctness` and `completeness-signaling`: a check whose expected value reads exchanges credits only under QL45's conditions, and a sync-family check only under QL52's;
- `flag-conformance`: a request assertion on a CLI step credits it (QL46); no MCP check is routed to it (QL48);
- any dimension other than `flag-conformance`: a request assertion (QL46) never credits it; on a CLI step it credits only `flag-conformance`, and on a tool-call step it credits nothing; a non-crediting request assertion is listed on the scorecard and does not reject the file (`live-and-replay.md` §12) (the author, 2026-12-06);
- `determinism`: the generated determinism probe credits it (QL53), an exception to QA3's self-agreement rule; an authored check credits it only when it names the two exchanges it relies on (QL39);
- `idempotency`: an authored check credits it only when it names the two exchanges it relies on (QL39), and its expected value is the seed plus one application of the recorded responses (QL50);
- `pii-secret-hygiene`: only the key-leak probe credits it (QL47);
- `side-effect-integrity`: only the store-unchanged probe credits it (QL51);
- `cli-mcp-parity` still has no route.

**Where the table states no condition.** An authored check routed to a dimension whose condition is "none" credits whenever QA3 allows it. The engine does not test that the check measures that dimension: the routing is the author's claim, and this is a stated limit.

**Restricted credit.** Only the planted-secret probe credits `pii-secret-hygiene`, and only the store-unchanged probe credits `side-effect-integrity`. Any other check routed to either dimension can be not held, but is non-crediting. A pattern scan of output can show that a secret leaked; it can never show that none did.

**Self-agreement.** A check whose expected value uses any of the subject's captured output is non-crediting (QA3). It can fail, and it cannot make a dimension green.

## 3. False passes, false fails and their controls

A green speaks only for the invocations and offline settings the subject file declares, and for the home outside its declared bookkeeping paths. It does not say that the subject used no network, wrote nowhere else, or behaves the same on another machine.

| Route | Effect | Control | Rule |
|---|---|---|---|
| A missing or empty store answers a read with success and no rows | false pass of an emptiness check, or of a check that any rows match | A check that an empty target would satisfy states its target size, and an empty target is not observed; a check that asserts emptiness first proves the data exists | QA9, QE7, QE8, the judge's C3 |
| A command that can change remote data is declared local | false pass, and possible harm | None: a stated limit | QS14 |
| The bare binary is not declared, and running it changes remote data | possible harm | None: a stated limit | QS14 |
| A command runs a subcommand that its help never mentions, or names only in a form §5 does not read | false pass, and possible harm | None when its help lists no subcommand, or when the file wrongly says `takes_arguments` and its help lists none or was never asked for; otherwise QS15 leaves the call without a statement | QS15 |
| Only help requests or an undeclared bare run pass, and every other check is left out | false pass of the run | The surface mark, and judge V2 | QE7 |
| A command is declared remote to lose a check that fails | false pass | The check keeps its id and is missing against a baseline; an anchor must name it as retired | QE2, QE4, judge E1, N5 |
| A gap is hidden by adding a check on a remote command | a weaker green | None beyond saying so: the verdict line names the dimensions not checked | QE28 |
| A result depends on the network | false pass or false fail | None: every scorecard says that network use was not checked | QE27 |
| The subject writes, or leaks, outside its home and the compared places | false pass | None: every scorecard says so | QE27, QH34 |
| A process leaves its group and acts after the engine has looked | false pass | None: a stated limit | QH23 |
| The subject finds the user's real store and changes it | false pass, and possible harm | The compared places, after the fact: every check becomes not observed | QH34 |
| An author routes a check to a dimension it does not measure | false pass of that dimension | The credit conditions of §2, where the table states one; otherwise none, a stated limit | QA3 |
| The system kills the subject for lack of memory | false fail | None: it is a crash, and the scorecard names the signal | QO5 |
| A slow host makes a fast command miss its budget | false fail | The known-fast control | QO4, QH24 |
| The store-unchanged comparison cannot see a change | false pass | A control copy that must show a written change | QP9 |
| A bookkeeping exclusion hides a change to the data | false pass | The store and the seed's paths cannot be excluded, and every exclusion is shown | QP7 |
| The planted secret was never read, so no leak was possible | false pass | A moved access time and an unchanged file, on a volume shown to record reads | QP11, QH26, QH27 |
| The subject forges the access time | false pass | A file that was replaced or rewritten proves nothing; a time set directly is a stated limit | QP11, QH27 |
| Another program reads the planted file | false pass | None: the scorecard says so | QH27, QE27 |
| The secret is sent over the network | false pass | None: the scorecard says so | QP14, QE27 |
| A leak goes to the unified log | false pass | None: a stated limit | QP14 |
| A computation runs the subject, or a remote command, to produce the expected value | false pass of self-agreement, and possible harm | A file given to it that has the binary's content rejects the subject file; otherwise none, a stated limit | QS12, QA4 |
| A copy of the subject at another path | false pass of self-agreement | None: a stated limit | QA4 |
| A CLI that ignores a help request runs an action during discovery | false fail of a later check | Help runs only in an empty home; what the action does elsewhere is a stated limit | QD2, QD6 |
| A declared command missing from discovery | false fail of every generated check | Discovery and the generated checks are not observed, never red | QD4 |
| A database read that creates SQLite's shared-memory index | false fail of store unchanged | The `-shm` file is left out, and the other side files count only with bytes | QP8 |
| A step's output passed the bound the engine keeps | false pass or fail of a predicate | Predicates read drained bytes; a predicate needing a cut stream is not observed | QA9, QE10 |
| A changed private copy of the binary | false result of any kind | The copy is checked unchanged before each use | QH8 |
| A command fails offline whatever its arguments, and the failure reads as turning the flag away | false pass of the unknown-flag and flag-named probes | The ordinary run must succeed first, with every other argument the same | QP15 |
| A command rightly accepts any flag | false fail of the unknown-flag probe | The author's opt-out, in a version 1.3 or later file, which every report shows | QS6, QE25 |
| A command ends a rejection with a code it declares as success | false fail of the unknown-flag probe | Not observed, with the cause `rejection_is_success` | QP16 |
| A flag takes the argument after it as its value, and the command fails for want of that argument | false pass of the unknown-flag probe | None: a stated limit | QP16 |
| A command repeats its arguments while it fails for another reason | false pass of the flag-named probe | None beyond the ordinary run: a stated limit | QP17 |
| A crash exits with an ordinary code | false pass of the unknown-flag, long-argument and refusal checks | The closed list of crash reports; another runtime is a stated limit | QP19 |
| A crash report lies past the bytes the engine keeps | false pass of the same checks | A cut standard error with no match is not observed | QP19, QP21 |
| A parser turns a long argument away before the command uses it | a hold that says little | The probe never credits: a stated limit | QP18 |
| Opening a database changes the store's bytes, and nothing was deleted | false fail of the refusal check | The declared read-back decides, against a baseline shown to be stable; with none, not observed | QP20, QP21 |
| The refused call deletes the data anyway | false pass of the refusal check | The home's comparison, and the read-back; a change the read-back does not print is a stated limit | QP21 |
| The refused call removes the store, so the read-back fails | false pass of the refusal check | A removed store is a change of its own; a read-back that fails after a stable baseline differs from it | QP20, QP21 |
| A read-back prints a time or a counter | false fail of the refusal check | The baseline's three runs must agree | QP20 |
| A read-back prints its rows in an order that varies | false fail or false pass of the refusal check | None when three runs agree by chance: a stated limit | QP21 |
| A file other than the declared store is rewritten at every start | false fail of the refusal check | A bookkeeping path, when the seed does not supply the file; otherwise a stated limit | QP7, QP21 |
| The declared text is part of any usage error | false pass of the refusal check | The flag control must not show it | QP21 |
| The declared call can never act, so its refusal means nothing | false pass of the refusal check | The confirmed control must be seen to remove a seeded file or to change what the read-back prints | QP21 |
| A delete declared local ignores its temporary copy and removes the user's data | possible harm | None before the fact; the compared places may show it afterwards | QH34 |
| A command that never deletes prints a preview | false pass of the refusal check | The confirmed call must be seen to change what the read-back prints, or, when the preview call changed no data file, to remove a seeded file | QP21 |
| A command passes only because of its declared standard input | false pass of a bad-input check | The ordinary run and the made-up-argument run read the same bytes | QS7, QP15 |
| A command answers with success and no rows | false pass of a generated check | A description of its rows, counted on every run it governs; a command with none for a run is listed as unproven | QP22, QP23, QE25 |
| An empty answer is the right one | a check that cannot be evaluated | The author's reason, which holds and never credits | QP23 |
| The reason for one kind of run excuses an empty answer of another | false pass of a generated check | Each description has its own reason; one on the whole object never credits, and the report shows it | QS13, QP23, QE25 |
| A single record is an error object, or has blank fields | false pass of a generated check | None: a stated limit | QP22 |
| `none` is declared on a command that returns rows | false pass of a generated check | None: it is shown, a stated limit | QE25 |

In a live or replay grade these routes add to the table:

| Route | Effect | Control | Rule |
|---|---|---|---|
| The API fails or refuses a correct subject's request | false fail | The exchange's class makes the check not-measured, never red | QL33, QL37 |
| The API's data differs from what an authored check expects | false fail | A held request assertion turns an answered 4xx into not-measured | QL37, QL46 |
| A slow API makes a correct command miss its budget | false fail | The budget is extended by the upstream intervals, up to a ceiling | QL38 |
| The subject renders a wrong request's answer faithfully | false pass | A request assertion; a computation's check credits only with one | QL45, QL46 |
| A paged read stops early and its output matches what it read | false pass | The pinned sequence's continuation and the end-of-data marker | QL45, QL52 |
| A sync writes nothing the list reads, and the list reads the API | false pass | A relayed request from a store-only read is not-measured | QL52 |
| A comparison removes everything as volatile | false pass of determinism or idempotency | It is sized by what remains, so nothing left is `empty_target` | QL39 |
| The subject reaches the API outside the base URL | false pass or fail | A redirect off the base path, a record key no response held, or a call shortfall; otherwise none, a stated limit | QL35 |
| The subject writes the real home | false result of any kind | The real-home guard on declared paths | QL22 |
| A key leaks somewhere the scan does not reach | false pass | None beyond the scan's places, a stated limit; a bound reached is never held | QL47 |
| Replay serves a mask the subject reads | false fail in replay | QL70's guard and mark, then the divergence control with the recorded binary | QL57, QL70 |
| A subject reads a body a mask broke as an empty answer | false pass in replay | QL70's guard, for a set of `recording_version` `1`; a set of version `2` keeps JSON whole | QL69, QL70 |
| A subject loses digits of a large number, and the number mask is small enough to survive | false pass in replay | None: a stated limit; a live grade shows it | QL69 |
| A reader is declared as a writer to keep it from running, and its true hint then contradicts the file | false fail of the hint check | `must_not_run` is the declaration for that, and the next action names both causes | QL12, QL66 |
| A tool states no hint | false pass of the hint check | The check never credits, and lists every missing hint | QL66 |
| A command that must not run live leaves its dimension with no crediting check | false pass of that dimension by absence | A gap check, not observed, takes its place | QL67, QL68 |

## 4. Encodings of a leaked secret

The leak scan looks for the canary in each of these forms. The same list governs masking (QE18) and the masking of recorded behaviour (QT5). In a live or replay grade, QL23's list, which holds these nine and more, governs masking and the key-leak scan.

| Name | Form |
|---|---|
| `plain` | as written |
| `base64` | base64 in the standard alphabet, with padding |
| `base64-nopad` | base64 in the standard alphabet, without padding |
| `base64url` | base64 in the URL-safe alphabet, with padding |
| `base64url-nopad` | base64 in the URL-safe alphabet, without padding |
| `hex-lower` | hexadecimal in lower case |
| `hex-upper` | hexadecimal in upper case |
| `percent-upper` | percent-encoding of every byte, with upper-case hexadecimal digits |
| `percent-lower` | percent-encoding of every byte, with lower-case hexadecimal digits |

For the canary's alphabet (QP10), `base64` and `base64url` give the same text, and each unpadded form is a prefix of its padded one. The table keeps all four so that the scan, and masking, match each spelling a subject could produce.

## 5. Help formats discovery reads

A line ends at a line feed and at nothing else, so a carriage return is part of its line. A **section heading** is a line that starts with no space and is one of these:

| Generator | Heading |
|---|---|
| Cobra | `Available Commands:`, `Additional Commands:`, or any other line ending in ` Commands:`, as Cobra prints for a command group |
| urfave/cli | `COMMANDS:` |
| clap | `Commands:` or `SUBCOMMANDS:` |

A **section** runs from its heading to the next line that is empty or starts with no space. Each line in it that starts with a space lists one command: its first word after the leading spaces, with a trailing comma removed. A word ends at a space, a tab or the end of its line. A name that one help lists more than once is one command. A command line whose description begins `(hidden)`, `[hidden]` or `HIDDEN` is hidden.

A help with no section heading belongs to a leaf command (QD2). Every other form, a man-page style help included, is not read, and discovery is then not observed with `precondition_unmet` when it needed the list (QD5).

Help formats, predicates and probes are extended only by a new specification version. In this version there is no registry or extension point.
