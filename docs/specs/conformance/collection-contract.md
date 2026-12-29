# Collection contract

**What this file covers.** How the engine turns its observations into the judge's input, what it does with the judge's output, which exit code it ends with, what it asks and says before an offline grade starts, what every result states, and how it keeps and cleans up what it ran. The rules are families QE and QT. How to read the rules, and what binds, is as `collection-rules.md` says. The judge decides every verdict; nothing here decides one.

## 1. Versions

- **QE1. Version and change.** This specification's version string is `2.0`.
  - **When the string changes.** It changes when any binding rule changes what a conforming engine must do, whether or not the record or the exit code changes. Until the owner approves a set that holds this version (QR20), its text may change without a new string; after that, any change to a rule file is a new version (QR21).
  - **The errata of earlier versions.** Every ruling in entries E-1 to E-59 of `docs/specs/conformance-collection-1.0-errata.md`, and in entries E-1 to E-3 of `docs/specs/conformance-collection-1.2-errata.md`, on a clause this version keeps unchanged binds this version. A ruling on a clause this version rewrites or drops binds only where the text here says so. QL34 and QL48 state two of the 1.2 entries.
  - **Reading older files.** Version strings take the form `<major>.<minor>`. Version 2.0 reads:
    - subject files of version `1.0` to `1.5` (QS1, QL9);
    - baselines of version `1.2` to `1.5` and `2.0`, whose `baseline_version` and `spec_version` are equal, by `schema/baseline.schema.json`, and of version `1.0` and `1.1` outside that schema (QL4). QR22 says which offline ones a grade accepts;
    - recording sets whose `facts.spec_version` is `1.2`, `1.3` or `1.4` with `recording_version` `1`, or `1.5` or `2.0` with `recording_version` `2` (QL54, QL55).

    It reads no stored record and no stored plan: an approval holds only a plan's digest, so an approval of a plan an earlier version stated is `approval_mismatch` and the plan-only run is made again.
  - **Other version strings.** These strings are versioned on their own, and each changes only when its own format does:
    - the subject file's `subject_file_version`, which `pql create` writes as `1.5` in this version (QL19);
    - the stored record's and baseline's `record_version` and `baseline_version`, which are `2.0` in this version;
    - the judge's `rulebook_version`, `1.1`;
    - recorded behaviour's `behaviour_version`, which is `2.0` in this version (QT5);
    - the report's `report_version` (QE23), which is `6` in this version;
    - the recording set's `recording_version` (QL55) and the stated plan's `plan_version` (QL26), which stay `2` and `3`;
    - the id scheme of QE2 and the live and replay scheme of QL3, which stay.

## 2. The required set and its ids

- **QE2. Check ids.** A check's id is the lowercase hexadecimal SHA-256 of its preimage: a JSON object in the canonical form of RFC 8785 (JSON Canonicalization Scheme), encoded as UTF-8. The preimage has exactly these keys:

  | Key | Value |
  |---|---|
  | `scheme` | `"pql-check-id-1"` |
  | `probe` | for a generated check, one of `discovery`, `bare`, `byte_bound`, `exit_codes`, `planted_secret`, `store_unchanged`, `unknown_flag`, `flag_named`, `long_argument`, `refusal`; for an authored check, `null` |
  | `runbook`, `step` | the authored check's runbook name and step name; `null` for a probe |
  | `index` | the authored check's position among its step's checks, from 0; `null` for a probe |
  | `earlier` | the ids of every check of every earlier step of the runbook, in step order and then check order; `[]` for a probe |
  | `dimension` | the dimension the check feeds |
  | `predicate`, `path` | the authored check's predicate and its `path`; `null` for a probe |
  | `words` | the invocation's words |
  | `offline_args` | the arguments every applying offline setting appends, in order; `[]` when none applies |
  | `env` | an object mapping each declared environment name that applies to the lowercase hexadecimal SHA-256 of its value's UTF-8 bytes |
  | `budget_seconds` | the invocation's budget |
  | `seed` | the seed's digest, as below, or `null` with no seed |
  | `store` | the declared store, or `null` |
  | `bookkeeping` | the declared bookkeeping paths, sorted by their UTF-8 bytes |
  | `parameters` | a probe's parameters, as below; for an authored check, `{"exit_codes": its own exit codes, or null}` |
  | `expected` | an authored check's expected source, as below; `null` for a probe |

  For a check with no invocation or with several (discovery, the planted secret, and a probe check with no command), `words` and `budget_seconds` are `null`, `offline_args` is `[]` and `env` is `{}`; the planted secret carries its per-command values in `parameters`. Four probes make several invocations and name one command all the same:
  - for `unknown_flag`, `flag_named` and `long_argument`, `words` is the command's declared words, without the argument the engine adds, and `offline_args`, `env` and `budget_seconds` are those of the ordinary run (QP15);
  - for `refusal`, `words` is the destructive command's declared words, `budget_seconds` its budget, `offline_args` `[]` and `env` `{}`. The check's own environment is in `parameters`.

  A placeholder enters the preimage as the parsed placeholder object, in RFC 8785 form like everything else.

  Every digest in this specification is the lowercase hexadecimal SHA-256 of the bytes it names.

  **A probe's parameters:**

  | Probe | Parameters |
  |---|---|
  | discovery | `{"declared_count": n, "commands": [the words of each declared command except the bare binary, sorted by their canonical form's bytes]}` |
  | bare | `{"exit_codes": the bare binary's declared codes, or null}` |
  | byte_bound | `{"bound": n}` |
  | exit_codes | `{"exit_codes": [the declared codes, as the file lists them]}` |
  | planted_secret | `{"path": p, "kind": k, "text_sha256": the SHA-256 of the token's text, "commands": [one object per listed command, in the file's order, with that invocation's `words`, `offline_args`, `env` and `budget_seconds`]}`; with `secret` `null`, `{}`; with `secret` a placeholder, `{"secret": the placeholder object}` |
  | store_unchanged | `{}` |
  | unknown_flag, flag_named | `{"flag": "--pql-no-such-flag-7b3e", "exit_codes": the command's declared codes, or null}` |
  | long_argument | `{"length": 4096, "exit_codes": the command's declared codes, or null}` |
  | refusal | `{"args": [...], "confirm": {"args": [...], "position": p}, "text": t, "env": {...}, "read_back": r, "exit_codes": the command's declared codes, or null}`, as the file declares them, where `env` maps each declared name to the SHA-256 of its value, and is `{}` when none is declared, and `r` is `{"words": [...], "args": [...], "budget_seconds": n, "exit_codes": c}`, `n` and `c` being the read-back command's budget and its declared codes or `null`, or `null` when none is declared. A `refusal` that declares `preview` has the key `preview`, with that string, in place of `text` |

  Declared codes stand in `parameters` in the order the file lists them.

  A probe check with no command has the parameters `{}`.

  A byte-bound, declared-exit-code or store-unchanged check whose command has an `offline` description (QS13) has one more parameter, `rows`: `{"location": the description as the file gives it, less its own `may_be_empty`, "may_be_empty": true or false}`, `true` when the description has a reason, its own or the object's. A command that declares `none`, or no `offline` description, adds nothing. No reason the file gives enters an id.

  A check whose invocation gets a declared `stdin` (QS7) has one more parameter, `stdin`: the SHA-256 of its bytes. That holds for a probe and for an authored check, beside `exit_codes`. For `unknown_flag`, `flag_named` and `long_argument` it is that of the ordinary run, which their other run gets too. For the planted secret it stands in the object of the command that gets it. A check whose invocation gets none has no such key, so a file that declares none of what version 1.4 adds keeps every id.

  **An expected source:**
  - a literal is `{"literal": v, "precondition": ...}`;
  - a computation is `{"computation": {"argv": [...], "budget_seconds": n, "captures": [...], "files": {p: d}}, "precondition": ...}`, where `files` maps the executable, when it is named by a relative path, and each declared file to its content's SHA-256 in hexadecimal.

  Each expected source also has the key `precondition`: for a check that asserts emptiness, its precondition as `{"computation": {...}}` in the same form; otherwise `null`.

  **The seed's digest** is the SHA-256 of the RFC 8785 form of a JSON array, encoded as UTF-8. The array holds one entry for each file and directory below the seed directory, sorted by path bytes. Each entry is `[path, kind, digest]`:
  - `path` is relative to the seed directory and uses `/`;
  - `kind` is `"file"` or `"directory"`;
  - `digest` is the file's content SHA-256 in hexadecimal, or `null` for a directory.

  **What is not in an id.** The binary's own digest is not part of the id, so a changed binary keeps its checks' ids and the judge can compare it with a baseline. Neither is this specification's version string. Neither are `changes_remote`, `takes_arguments` and the marks `not_run` and `surface` (QE7), so a command declared remote keeps the ids a baseline holds, and the judge reports its checks as missing.

  **A worked id.** A seed holds one file, `data.json`, whose fifteen bytes are `{"widgets":[]}` followed by a line feed.
  - Its content digest is `3890b1a054e609ad21a23184fc351862f3aed55501fdf682bc1d2cec95dacff2`.
  - The seed's digest is `d450f3278f1a38baa7d5306dc2a5fd3de089508bdd1f4b22e1d8d5355b5fc2ee`.
  - The byte-bound check of the command `list` has a 30-second budget, a bound of 65,536 bytes, the offline argument `--offline`, the store `data.json` and the bookkeeping path `.local/state/widgets`. Its preimage is:

  ```
  {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"bounding","earlier":[],"env":{},"expected":null,"index":null,"offline_args":["--offline"],"parameters":{"bound":65536},"path":null,"predicate":null,"probe":"byte_bound","runbook":null,"scheme":"pql-check-id-1","seed":"d450f3278f1a38baa7d5306dc2a5fd3de089508bdd1f4b22e1d8d5355b5fc2ee","step":null,"store":"data.json","words":["list"]}
  ```

  Its id is `46c4884c4195f646969ad14aca889bb614643f7c5e7e88bdec87d1032c0344d7`. This table and these worked ids are the offline scheme; a live or replay check's id is QL3's. The declared-exit-code check on the same command differs in `probe`, `dimension` and `parameters`, so the two probes on one command get two ids.

  **Seven more worked ids.** All but the last share a second seed, which holds four entries:
  - `data.json`, whose thirty bytes are `{"widgets":[{"name":"gear"}]}` followed by a line feed, with the content digest `3a8faa48b8f9b4a4ee9325929bebc6d41692a782586147918ae4b995fba81b8b`;
  - `.config/widgets/token`, whose nineteen bytes are `PLANTED-TOKEN-0001` followed by a line feed, with the content digest `b7a2426b2cad538728ed95180a5323b463b166d48bd1d3270ba46e72fd958d7f`;
  - the directories `.config` and `.config/widgets`.

  The seed's digest is `c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a`. Every invocation has the offline argument `--offline` and the declared environment name `WIDGETS_OFFLINE` with the value `1`, whose digest is `6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b`. The store and the bookkeeping path are as above.

  - **An authored check with a literal.** The runbook `widgets` has a first step `list` that runs `list --json` with a 30-second budget. Its one check, on `output-conformance`, uses `stdout_json_equals` with the literal `{"widgets":[{"name":"gear"}]}`. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"output-conformance","earlier":[],"env":{"WIDGETS_OFFLINE":"6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"},"expected":{"literal":{"widgets":[{"name":"gear"}]},"precondition":null},"index":0,"offline_args":["--offline"],"parameters":{"exit_codes":null},"path":null,"predicate":"stdout_json_equals","probe":null,"runbook":"widgets","scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":"list","store":"data.json","words":["list","--json"]}
    ```

    Its id is `c7823c4ab628d3eac5e2b51de1d41e12293d3e017f60df678eaf92532e7832f7`.
  - **A check with a computed precondition.** The runbook's second step `filter` runs `list --tag none` with a 30-second budget. Its one check, on `response-correctness`, uses `stdout_empty`, so it asserts emptiness and has a precondition. The precondition runs `computations/has-widgets.sh` with the argument `{SEED}/data.json`, a 5-second budget and no captures. That script's eighty-four bytes are these two lines, each ending in a line feed, and its content digest is `a1b660c0d3bd81e132520531ee7d97c5467d5c9f3575fda91abd60daf573dbc8`:

    ```
    #!/bin/sh
    if grep -q '"name"' "$1"; then printf 'true\n'; else printf 'false\n'; fi
    ```

    The check's `earlier` holds the first step's id. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"response-correctness","earlier":["c7823c4ab628d3eac5e2b51de1d41e12293d3e017f60df678eaf92532e7832f7"],"env":{"WIDGETS_OFFLINE":"6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"},"expected":{"literal":null,"precondition":{"computation":{"argv":["computations/has-widgets.sh","{SEED}/data.json"],"budget_seconds":5,"captures":[],"files":{"computations/has-widgets.sh":"a1b660c0d3bd81e132520531ee7d97c5467d5c9f3575fda91abd60daf573dbc8"}}}},"index":0,"offline_args":["--offline"],"parameters":{"exit_codes":null},"path":null,"predicate":"stdout_empty","probe":null,"runbook":"widgets","scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":"filter","store":"data.json","words":["list","--tag","none"]}
    ```

    Its id is `40b08dbef70438992c53f14fee9f5e1297277bc94bb35cb5e2b435758df22993`.
  - **A planted secret.** The secret is the `credential` at `.config/widgets/token` with the token `PLANTED-TOKEN-0001`, whose text digest is `d2ea444a8905d8d4d040c5770edcd4a576b858fe4b357ff9e277241dea36261b`, read by the command `account` with a 30-second budget. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":null,"dimension":"pii-secret-hygiene","earlier":[],"env":{},"expected":null,"index":null,"offline_args":[],"parameters":{"commands":[{"budget_seconds":30,"env":{"WIDGETS_OFFLINE":"6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"},"offline_args":["--offline"],"words":["account"]}],"kind":"credential","path":".config/widgets/token","text_sha256":"d2ea444a8905d8d4d040c5770edcd4a576b858fe4b357ff9e277241dea36261b"},"path":null,"predicate":null,"probe":"planted_secret","runbook":null,"scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":null,"store":"data.json","words":null}
    ```

    Its id is `181431d07ae5e61a4a5fde89d6a606708476067a3dcdfad263b473f33adb98ba`.
  - **An unknown flag.** The command `list` has a 30-second budget and declares no exit codes. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"graceful-failure","earlier":[],"env":{"WIDGETS_OFFLINE":"6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"},"expected":null,"index":null,"offline_args":["--offline"],"parameters":{"exit_codes":null,"flag":"--pql-no-such-flag-7b3e"},"path":null,"predicate":null,"probe":"unknown_flag","runbook":null,"scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":null,"store":"data.json","words":["list"]}
    ```

    Its id is `1908c57c77c8c7e408a76a261a31fb82ac91476fd5d5e354baf6014e29971f2c`. No setting changes for the flag-named check of the same command: it differs in `probe` and `dimension`.
  - **A refusal.** The destructive command `delete` has a 30-second budget and declares no exit codes. Its `refusal` has `args` `["gear"]`, `confirm` `{"args": ["--yes"], "position": "end"}`, `text` `pass --yes to delete`, the environment name `WIDGETS_MODE` with the value `dummy-key`, and a `read_back` of the command `list`, whose budget is 30 seconds and whose declared codes are `[0]`, with the argument `--json`. No offline setting applies. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"destructive-guard","earlier":[],"env":{},"expected":null,"index":null,"offline_args":[],"parameters":{"args":["gear"],"confirm":{"args":["--yes"],"position":"end"},"env":{"WIDGETS_MODE":"43126c6ba62a53e7958b719d55e121f7d3c77cbc1430f3420a06bf471bcde00d"},"exit_codes":null,"read_back":{"args":["--json"],"budget_seconds":30,"exit_codes":[0],"words":["list"]},"text":"pass --yes to delete"},"path":null,"predicate":null,"probe":"refusal","runbook":null,"scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":null,"store":"data.json","words":["delete"]}
    ```

    Its id is `37f85109251599a0369b19f10e8a907385e386cf67c52c85f118e833656a1de4`.
  - **A preview.** The refusal check above, in a version 1.4 file whose `refusal` declares `preview` as `would delete gear` in place of `text`. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"destructive-guard","earlier":[],"env":{},"expected":null,"index":null,"offline_args":[],"parameters":{"args":["gear"],"confirm":{"args":["--yes"],"position":"end"},"env":{"WIDGETS_MODE":"43126c6ba62a53e7958b719d55e121f7d3c77cbc1430f3420a06bf471bcde00d"},"exit_codes":null,"preview":"would delete gear","read_back":{"args":["--json"],"budget_seconds":30,"exit_codes":[0],"words":["list"]}},"path":null,"predicate":null,"probe":"refusal","runbook":null,"scheme":"pql-check-id-1","seed":"c7456dbd3a1fad65c51397e7f49302cba427ae628dd816e9f3b289439c01ff4a","step":null,"store":"data.json","words":["delete"]}
    ```

    Its id is `51512a720ee6edac6f3cab441ef0475f8c59aeb81ce32ad9b8257de055618133`.
  - **A declared standard input.** The byte-bound check of the first worked example, with that example's seed, when its offline setting also gives `stdin` as the sixteen bytes `{"name":"gear"}` followed by a line feed, whose digest is `1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45c29b76c2b48a8`. Its preimage is:

    ```
    {"bookkeeping":[".local/state/widgets"],"budget_seconds":30,"dimension":"bounding","earlier":[],"env":{},"expected":null,"index":null,"offline_args":["--offline"],"parameters":{"bound":65536,"stdin":"1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45c29b76c2b48a8"},"path":null,"predicate":null,"probe":"byte_bound","runbook":null,"scheme":"pql-check-id-1","seed":"d450f3278f1a38baa7d5306dc2a5fd3de089508bdd1f4b22e1d8d5355b5fc2ee","step":null,"store":"data.json","words":["list"]}
    ```

    Its id is `352ab168dfd19832980d24255aa7cc707c5a40766873c1625e3a07d0c37bd015`.
- **QE3. A fixed set.** The engine fixes the required set from the subject file, the judge's rulebook and the requested scope before discovery or any other check runs (R21). It holds every generated check QP1 places, and every authored check whose dimension is in the requested scope and whose runbook may run in it (QA7). In a live or replay grade it holds the checks QL43 places and the authored checks of the runbooks declared for the mode (QL16), less those QL12, QL15 and QL67 leave out, with the gap checks QL68 places. In a scope that includes steering it also holds the prompt checks steering 1.3 places. Evidence never adds to it or removes from it. A check that is left out (QO8) stays in it, marked. Whether it is left out is fixed here too, from the subject file alone.
- **QE4. Baselines and missing ids.**
  - **What a baseline holds.** It stores each check's preimage beside its entry.
  - **Which baseline a grade uses.** The baseline the user names; in a live or replay grade, QL4 says what each pairing of lanes gives. Without one, in the grade's own lane (QL4), it uses the baseline with the latest `created_at` stored for the subject file's canonical path, and among baselines with the same `created_at`, the one whose file's SHA-256 is greatest. When that one, or the one the user names, is a foreign offline baseline, QR22 decides; no other baseline is tried in its place.
  - **Missing ids.** When the baseline holds ids that the new required set lacks, or holds as left out (QO8), the engine lists each one. It names the cause: for one left out, the command that is declared remote; for the others, from the stored preimage, the command, step or runbook that is gone, or the preimage keys whose values changed. It writes the list as a JSON array of the missing ids, sorted. That file is the form `pql anchor` accepts as its retired list. The engine retires none by itself.

## 3. Before collection

- **QE5. The pre-check.** Before any check runs, the engine validates the subject file (§1 of `collection-rules.md`) and its own generated checks. It then calls the judge once with the run's own request kind, the required set and no evidence. It starts nothing.
  - A grade's pre-check carries the baseline. An anchor's also carries the retired checks and accepted regressions.
  - A rejection here stops the run, before any check runs, with the exit code QE16 gives.
- **QE6. Who caused a rejection.** The engine validates its own generated checks first, so a pre-check rejection is the user's except where the table says otherwise. A rejection the engine caused exits 70.

  | Rule | Cause |
  |---|---|
  | X1 | user: the requested scope |
  | X2, X3 | engine: no evidence is sent in the pre-check, so either is an engine fault |
  | X4 | user: a marker in the subject file on a Safety or Steering dimension, or on a record with no crediting check there |
  | X5 | engine: every field X5 checks is set by the engine |
  | X6 to X9 | engine, for a request the engine built; steering 1.3 places trials |
  | X10 | engine: QS10 already rejects duplicate names, so a duplicate id is an engine fault |
  | X11 | user: the retired list, accepted regressions or the baseline named |
  | X12 | engine: the engine writes the document |

## 4. Evidence

- **QE7. Fields of a required check.** For each conformance check the engine sets these fields, and every field not listed to `null`; steering 1.3 states a prompt check's fields:

  | Field | Value |
  |---|---|
  | `id` | as QE2 says |
  | `kind` | `plain` for a conformance check; for a prompt check, as steering 1.3 gives it |
  | `dimension` | the dimension the check feeds: a probe's from `credit-and-routes.md` §1, an authored check's own `dimension` |
  | `record` | the runbook that holds the check, or `null` for a probe |
  | `crediting` | from QA3, and from the probe table of `credit-and-routes.md` §1 for a probe; `false` where QP23 says so |
  | `empty_satisfiable` | as QA9 says for an authored check; `true` for byte bound; in a live or replay grade, also `true` for an authored check that declares `compares`, for the determinism probe and for the MCP `bounding` check (QL39, QL48, QL53); otherwise `false`. `false` for a check QP23 names, when the description that governs its runs has a reason (QS13); that reason changes no other check |
  | `asserts_emptiness` | as QA9 says |
  | `precondition` | for a check that asserts emptiness, the string `precondition computation printed true` |
  | `not_run` | in an offline grade, `"remote"` for a check that is left out (QO8). For every other check of any mode the field is omitted |
  | `surface` | in an offline grade, `true` for a surface check, as below. For every other check of any mode the field is omitted |

  **A surface check** is a conformance check of an offline grade with at least one call whose result it judges, each of them a *surface call*. A call that only a control makes, or an earlier step, is not one whose result it judges. A surface call is one of these:
  - a request for help. Offline arguments are not looked at: it is a call whose own words hold `--help` or `-h`, or in which `help` is the first word or the first after the command's words;
  - a call whose command (QS15) is the bare binary, when the file does not declare it.

  Discovery is therefore always a surface check, and the bare-invocation probe is one when the file does not declare the bare binary. The mark is fixed from the subject file. It changes nothing but whether a run with checks left out can pass (judge V2).
- **QE8. Fields of a piece of evidence.** For each conformance check in the required set that is not left out (QO8) the engine sends one piece of evidence. A left-out check has none (judge X3), and no target. A prompt check sends no evidence; it is reported through trials, as steering 1.3 states (judge X2 and X8):

  | Field | Value |
  |---|---|
  | `check_id` | the check's id (QE7) |
  | `outcome`, `reason`, `failure_kind` | by §2 of `collection-rules.md` and the check's predicate |
  | `target_size` | for an empty-satisfiable check whose predicate was evaluated, the number of bytes or items it evaluated, and for `row_count` `null` when there is no array at `path`; that is, a check that is held, or not held with `failure_kind` `predicate`. Otherwise `null`, a check not held for its exit code or its end included |
  | `precondition_observed` | for a check that asserts emptiness whose outcome is held or not held, the observed precondition (QA9); otherwise `null` |
  | `expected`, `observed` | bounded as QE10 says |
  | `tier` | as QE9 says |
  | `evaluator` | `{"kind": "deterministic", "model": null}` |
  | `targets` | as below |

  **Targets.** In a live or replay grade, QL43 and QL48 of `live-and-replay.md` give each generated check's targets, and this list applies as they say.
  - Each invocation is a target of kind `invocation`. Its id is the check's id, or the check's id followed by `#` and the invocation's position from 1 when the check has more than one invocation. Discovery's help requests are numbered in the order QD2 gives; the planted secret's invocations in the order its commands are listed, counting listed commands only. A control invocation is never a target.
  - The unknown-flag and flag-named checks each have one invocation target, the made-up-flag run, and the long-argument check has one, the long-argument run. The refusal check has one, the unconfirmed call. Each one's id is the check's id. Every other run of these checks is a control (QP15, QP20).
  - A check that would use no invocation still has one target, because the judge contract requires one: a target of kind `invocation` whose id is the check's id. Such a check is a probe that runs no command (QP1), the planted-secret probe whose `secret` is `null` or a placeholder, or the gap check (QL68).
  - **Discovery's targets** are the help requests its walk made, in QD2's order. A help request that did not run, or whose binary could not start, printed nothing and lists no command, so the walk goes no further below it. The first request counts as made even when it did not run, so discovery has at least one target: with `binary` a placeholder (QS5), or when the private copy changed (QH8), it has exactly one.
  - When the declared store is a path, the store-unchanged probe adds it as a target of kind `artifact`. When `secret` is an object, the planted-secret probe adds the planted file the same way. Each artifact's id is its path relative to the home. The store's tier is the tier of the invocation that used it; the planted file's is `offline` when every listed command's invocation is `offline`, and `live` otherwise.

  A check that is not observed, one whose calls were never made because a call has no statement (QO8) included, has an `outcome` of `not_observed` and carries its reason and the invocation it would have used.
- **QE9. Tiers.** QL2 gives the tiers of a live or replay grade. An offline run claims `live`. Each invocation target whose invocation applies an offline setting (QS7), one that gives only `stdin` included, carries the tier `offline`, whether or not it ran, and every other invocation target carries `live`. No offline setting applies to the refusal check, so its target carries `live`; its declared `env` is not an offline setting. A piece of evidence carries `offline` when every one of its targets does, and `live` otherwise.
- **QE10. Bounds.**
  - **Draining.** Captured output is drained as it is produced, so the subject is never blocked by a full pipe. The engine counts every drained byte and keeps the first 1 MiB of each stream for predicates and the leak scan. Past that point it records that the stream was cut and keeps draining.
  - **What a record carries.** In `expected` and `observed`, a stream appears as an object with exactly these keys:
    - `bytes`, the stream's byte count;
    - `sha256`, its SHA-256 over the kept bytes;
    - `cut`, whether it was cut;
    - `head`, its first 64 KiB decoded as UTF-8, with each ill-formed byte replaced by U+FFFD.
  - **The whole record.** The `expected` and `observed` values of all evidence together are held to 4 MiB, measured on the serialized JSON the engine sends. The cap is applied in the order of check ids. Past it, a value is replaced by an object holding only its byte count and SHA-256.
  - **The subject file.** A literal is bounded at 64 KiB and at a nesting depth of 48 (QS11).
  - **Why this fits.** QS11 allows at most 5,123 required checks: 2,048 authored, at most six for each of at most 512 commands, and three more. A `safe` command has at most six: byte bound, declared exit codes, store unchanged, unknown flag, flag named and long argument. A `destructive` command has at most one, the refusal check. Without its values, each check costs at most about 2 KiB across `required`, its evidence and its baseline entry, names included, which is about 10 MiB in all. Markers add at most 1,024 small objects. With the 4 MiB of values, a record stays at about 14.3 MiB, inside the 15 MiB of the last bound below and the judge contract's 16 MiB.
  - **Live and replay.** QL20 recomputes this for this version's largest live and replay conformance required set; steering 1.3 bounds its own part, and the two share the cap (QL20).
  - **A last bound.** The record here, as in the rest of this clause, is the one the engine sends the judge. What only the stored record holds, `listed` (QE25) included, is outside it and is bounded by `schema/record.schema.json` alone. A record that would still pass 15 MiB has values replaced by digests in reverse id order until it fits. One that cannot fit is an engine fault, exit 70.
- **QE11. Markers.** Each expected-failure marker in the subject file reaches the judge as given, naming its runbook as the record and its dimension.

## 5. Next actions

- **QE12. Every reason this specification reports has a next action.** The scorecard shows the next action for each reason. For a check that is not observed, it appears beside the check. For a dimension's own reason, `placeholder_unfilled` on an unstated fact or `scope_not_requested`, it appears beside the dimension. The stored record keeps each next action against the check id or the dimension it belongs to.

  | Reason | Next action |
  |---|---|
  | `could_not_start` | Check that the binary the subject file names is an executable for this machine. |
  | `input_missing` | For the planted secret: name the file the subject reads its secret from, its token, and a command that reads it, and check that the command reads it. For another check: supply what the check needs. |
  | `precondition_unmet` | For a generated check: discovery did not find every declared command, or could not read the help; fix the declared list or the binary. Otherwise: seed the data the check needs to exist. |
  | `empty_target` | Seed data the check can evaluate, or declare the bound, the exit codes or the free-of-writes command the probe needs. |
  | `placeholder_unfilled` | Fill each placeholder the scorecard names, and classify each discovered command the file does not declare. |
  | `computation_failed` | Run the computation by hand on the pristine seed and make it print exactly one JSON value within its budget. |
  | `earlier_step_failed` | Fix the first step of the runbook that was not held. |
  | `harness_fault` | Rerun. If it repeats, report it with the stored record: the engine or the host failed, not the subject. When a stream was cut, the output passed the 1 MiB the engine keeps. |
  | `no_evidence` | Report it with the stored record: the engine fixed a check it did not observe. |
  | `scope_not_requested` | Request a scope that includes the dimension. For `cli-mcp-parity`, no scope includes it in this version. |

  In a live or replay grade, every check a rule of `live-and-replay.md` decides with one of QL40's causes takes that cause and its next action from QL40's table instead; a not-observed check with no cause, which QL40 lists, keeps this table's next action for its reason (the author, 2026-12-04).
- **QE24. The causes of the generated rules.** A check one of the rules below makes not observed has exactly one cause. The scorecard shows its next action in place of QE12's. In a live or replay grade the causes of QP23, QL66 and QL68 stand in QL40's table.
  - **In the record.** Each next action of a check holds the check's cause in `cause`: a cause of this table, or in a live or replay grade a cause of QL40. It is `null` when no rule gives the check a cause. In a live or replay grade it equals the check's entry in `live.causes`.

  | Cause | Reason | Rule | Next action |
  |---|---|---|---|
  | `remote_effect_unstated` | `input_missing` | QO8, QD3 | Name each command without a statement that the check needs, or for discovery each one listed. For a command the file does not declare: declare it. For one that holds no `changes_remote`: set it to `false` if no call to the command can change data in a remote service, and to `true` if any can. In a file older than version 1.5: also move the file to version 1.5. For a call QS15's step 2 or 6 decides: say which word may be a subcommand and whether the command's help was read in full, and give both ways to fix it, declaring that subcommand with its own `changes_remote`, or setting `takes_arguments` when the words are only arguments. |
  | `real_home_changed` | `precondition_unmet` | QH34 | Name the path, relative to its home. Stop every other program that uses the tool's own data, check that the subject reads its data only under `HOME`, and grade again. |
  | `ordinary_run_failed` | `precondition_unmet` | QP15 | The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids. |
  | `rejection_is_success` | `precondition_unmet` | QP16 | The command turned the flag away with a code its file declares as success. Correct the declared codes, or opt it out. |
  | `flag_check_not_held` | `precondition_unmet` | QP15, QP17 | See the unknown-flag check of this command. |
  | `stream_cut` | `harness_fault` | QP16 to QP19, QP21 | The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or opt it out. |
  | `change_not_detectable` | `harness_fault` | QP21 | Rerun. If it repeats, report it with the stored record. |
  | `home_not_inspected` | `harness_fault` | QP21 | The refused call left an entry the engine could not read. Rerun; if it repeats, make the command leave readable files. |
  | `read_back_missing` | `input_missing` | QP21 | The unconfirmed call changed the store's bytes. Declare a read command that shows the data the delete removes. |
  | `read_back_unusable` | `precondition_unmet` | QP21 | Declare a read command that succeeds, prints the data, and prints the same each time. |
  | `refusal_not_shown` | `precondition_unmet` | QP21 | Check the declared call and text, or write an authored check. When the output passed 1 MiB, the text may lie in what was dropped. |
  | `preview_not_shown` | `precondition_unmet` | QP21 | Check the declared call and preview text. A command that refuses with an error code declares `text` instead. When the output passed 1 MiB, the text may lie in what was dropped. |
  | `flag_control_inconclusive` | `precondition_unmet` | QP21 | The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text that only the refusal or the preview prints. |
  | `confirmation_not_shown` | `precondition_unmet` | QP21 | The confirmed call was not seen to act, or it printed the declared text too. Declare any environment value the delete needs, a read command that shows what the delete removes, or text that only the refusal prints; or write an authored check. |
  | `removal_not_shown` | `precondition_unmet` | QP21 | The confirmed call was not seen to change what the read-back prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data. |
  | `rows_cut` | `harness_fault` | QP23 | The output passed the bytes the engine keeps. Declare arguments that return less. |
  | `rows_unreadable` | `precondition_unmet` | QP23 | Check the declared format and pointer against the output, and for a tool that the declared text item exists. |
  | `zero_rows` | `empty_target` | QP23 | Seed data the command returns, or declare why its rows may be empty. |
  | `listing_incomplete` | `precondition_unmet` | QL66 | Fix the server's tool listing. |
  | `no_credit_left` | `input_missing` | QL68 | Add a crediting check on this dimension that runs another command or tool. |

  Two next actions say more in some cases:
  - for a subject file older than version 1.3, those of `ordinary_run_failed`, `rejection_is_success` and `stream_cut` also say to move the file to version 1.5, which allows the opt-out;
  - the refusal check has no opt-out, so for it `stream_cut` says to make the error shorter or to write an authored check.

- **QE13. Reasons about the network.** No grade reports `network_attempted`. No offline grade reports `network_unverifiable`, since network use decides no offline check; QL40 gives its causes in live and replay.

## 6. Exit codes

- **QE14. What the judge decides.** For every record the judge decided, the engine's exit code is the judge's, except in a live or replay grade that ended early, which exits 70 whatever the judge's verdict (QL28, QL36), and in a run whose own cleanup failed (QE20). Every verdict, state and count the engine shows is read only from the judge's output. The scorecard and the stored record add the evidence and the run's details the engine recorded.
- **QE15. A rejected record.** When the judge rejects the engine's record after collection, the engine exits 70, shows no verdict, and keeps the rejected record for diagnosis.
- **QE16. The closed table.** The engine exits with exactly one of these codes.

  | Code | When |
  |---|---|
  | 0 | the judge's grade is PASSED, the anchor was made, or `delete-recording` removed what it names or found it already gone (QL25) |
  | 1 | the judge's grade is FAILED; nothing else exits 1 |
  | 2 | a well-formed request rejected for its content or scope: a subject file rejected by §1 of `collection-rules.md` or by QL9 to QL20, an unreadable subject file, an offline grade or anchor that was not approved (QE26), a foreign baseline (QR22), a flag that belongs to another mode (QE26, QL58), a pre-check rejection the user caused (QE6), `--seam`, `--agent`, `--agent-script` or `--trial-store` given to a released build (QL58), or a live or replay refusal of QL59's table with that code |
  | 3 | the judge's grade is PROVISIONAL, `known-defects` |
  | 4 | the judge's grade is PROVISIONAL, `gaps` |
  | 5 | the judge refused the anchor |
  | 6 | a plan-only run stated its plan and ran nothing (QL26) |
  | 64 | a malformed command line: an unknown command or flag, or a missing argument |
  | 70 | an engine fault, a recovered panic included: a run whose own cleanup failed (QE20), a pre-check rejection the engine caused, a record the judge rejected, a store it cannot write, a judge it cannot run, a list of approved sets it cannot parse (QR20), running as root (QH3), a call the second guard refuses (QO8), a seed a computation changed (QA4), a live refusal of QL59's table with that code, or a live or replay grade that ended early (QL28, QL36), a steering stop that ends the run early included (QL28) |

  A steering stop ends the run with exit 70, as a grade that ended early, carrying only the consequences QL64 allows, or with the judge's own code, when steering 1.3's stop table runs the judge. Every exit code of a steering stop is one this table holds, with its meaning.

  The specification states the limit that a fatal error of the Go runtime cannot be caught, and exits 2.

## 7. Records

- **QE17. Where records live.** Run records, baselines and their trials are kept only in the engine's store, never inside a repository, with one exception: a scripted run keeps its trials under the root `--trial-store` names (QL58). The store is a directory under the user's application-support directory. Directories are created with mode 0700 and files with 0600. The store also holds the baseline lanes of QL4, the pending and consumed approvals of QL27, steering 1.3's trial store, and the subject-file locks of QL65. Recording sets live outside the store, where QL24 says. The engine holds no other state between runs that can change a verdict (R27). The store's path is stated before an offline grade starts (QE26), and the user guide says how to delete a record.
- **QE18. Masking.** Every record, a rejected one included, every report (QE23) and every scorecard mask the planted canary and each declared environment value of 8 bytes or more, in every encoding `credit-and-routes.md` §4 lists. The canary becomes `pqlcanary` followed by 32 zeros, in the same encoding; a declared value becomes as many `*` as its encoded form has characters. Masking changes only text a record, report or scorecard shows, never a byte count, a digest or a check's outcome, which are taken from the drained bytes. A shorter declared value is not masked, and the scorecard says so. A declared `stdin` (QS7) is masked in the same way: the whole text as it is, and each of its lines, which end at a line feed, with QL23's six whitespace characters removed from both ends of the line. Each such part is masked from 8 bytes: the whole text is counted as it is, and a line after that removal. A line that is then empty is no part. Each part is also masked as the characters between the quotes of a JSON string that holds it: with `"` and `\` written `\"` and `\\`, a line feed, carriage return, tab, backspace and form feed written `\n`, `\r`, `\t`, `\b` and `\f`, and every other character as it is; and the same with each `/` written `\/`. Any other escaping of it is not masked, a stated limit. Matches of the canary, of declared environment values and of the parts of a declared `stdin` are all found in the original text, before anything is replaced, and every character that any match covers is masked. Where matches overlap, the characters they cover together become that many `*`, except that a match of the canary keeps the canary's own mask. A part of 1 to 7 bytes, counted in the same way, is not masked, and the report says so (QE25). A value that is only a part of a line and is printed alone is not masked, a stated limit. In a live or replay grade, QL23's masking applies in addition, at any length, to every value the engine places in a credential variable.
- **QE19. Schemas and conformance.** The subject file, the stored record, the baseline, the case format, recorded behaviour (QT5), the recording set (QL55) and the stated plan (QL26) each have a JSON Schema in `schema/`. Two collectors conform alike when, for the same subject file, scope, binary and host, their records to the judge agree after both are sorted by check id:
  - the required arrays are equal;
  - each piece of evidence has equal `check_id`, `outcome`, `reason`, `failure_kind`, `target_size`, `precondition_observed` and `tier`;
  - each piece of evidence has the same set of target kinds, ids and tiers.

  **Offline causes.** A conforming collector's stored record also agrees with an offline case's `expect.causes`, check by check, where the case gives it: each check named there has a next action with that `cause`, and no other check has one with a cause of QE24.

  `expected` and `observed` are left out of the comparison; their content is the collector's choice within QE10's bounds.

  **A conforming collector.** A collector conforms to this specification when, for every judge-checked case of the corpus, its record agrees with the case's `input.json` under the comparison above and it exits with the case's `expect.exit_code`, and for every derivation-only case it exits with the case's `expect.exit_code` before collection. A case that could not be run is not evaluated, never passed.

  **Live and replay cases.** A live or replay case is judge-checked or derivation-only like any other. Beside what this clause compares, a conforming collector's record agrees with the case's expected causes (QL40), check by check, and, for a live case, its stated plan agrees with the case's plan once the run's nonce and the built files' digests are filled in, and its observed calls with the case's expected calls (QL28). Its replay twin is as QT6 says.

  **What is compared beside the judge's record.** A conforming collector's stored record and report (QE23) also agree with what the case's `expect` holds of them, and so does the baseline it writes, if any. The runner fills the values that depend on the machine or the build, each read or computed independently of the engine, and compares the rest:
  - the host facts, wherever they appear, as QR1 names them. A refusal before they are read reports `not_determined`, which is compared as written;
  - the build's commit (QR4), the three rules digests (QR19), and the result of QR20 worked out from them and the list.

  A live or replay grade's `standing` is `none`, compared as written.
- **QE20. Cleanup.**
  - **When.** Throwaway homes, scratch directories and private copies are removed on every exit.
  - **Where they live.** Each is created under one engine-owned directory per run. That directory holds a file naming the engine's process id and that process's start time.
  - **When it fails.** A run whose own cleanup leaves anything behind exits 70, whatever the judge's result. Cleanup comes after the record and any baseline are stored: they stay, and the record's `exit_code` does not change. It comes before the scorecard and the report, so the report is still the last line of standard error (QE23).
  - **A moved or replaced run directory.** Before cleanup removes anything, it checks that the run's own directory is the one the engine made: the same device and inode, reached without following a link. When that path is missing or names anything else, cleanup removes nothing there, names the path on standard error, and has failed. The engine's list of running groups lives in that directory. After the first program has started, failing to write the list never ends a grade: the engine keeps the list in memory, still ends every group in it, and tries again at the next change. Only the recovery of a killed run can miss a group that way.
  - **After a killed run.** At start, the engine removes every such directory whose process no longer exists, or whose process id now belongs to a process with a different start time. A run that was itself killed is therefore cleaned up by the next.
  - **Another file system.** Cleanup never enters a directory on another file system than the one it was given to remove, such as a disk the subject mounted in its home, and changes and deletes nothing there. It removes what it can beside it, and leaves the directory. That cleanup has failed, and the engine names the path on standard error. A directory that an earlier run left for this reason is named again, and does not stop a later run.
- **QE21. An anchor is not a green.** The scorecard and the documentation never present exit code 0 from an anchor as a green run.

- **QE25. What is listed.** These facts change what a reader may conclude from a verdict, so the stored record, the scorecard and the report each hold all of them that apply to the grade's mode. The record and the report hold them in one member, `listed`, with the members `probes`, `refusals`, `rows`, `hints`, `exclusions`, `masks` and `stdin`, each `null` when it does not apply to the grade's mode or scope. A count is shown even when it is 0. `probes`, `refusals` and `stdin` are `null` in a live or replay grade, and `hints` and `exclusions` in an offline one; `masks` is `null` in every mode but replay; `refusals` is also `null` in a scope without `destructive`, `rows` and `exclusions` in the scope `steering`, and `hints` when `live.mcp` is not an object, when its check is not in the required set, or when the server returned no page of its listing. Arrays follow the order the file declares, commands before tools, unless a line below says otherwise; checks follow their ids, as `required` in the judge input does, and runs the order they were made. The checks an exclusion removed are listed without an id, in the order of the rows of QL43's table, and within a row in the order that row names its probes. A fact that depends on a run is `null` when that run was not made.
  - **Probes,** in an offline grade: the number of declared `safe` commands, opted out or not and whatever `store_backed` is (`safe_commands`); for each of the two, how many commands it placed a check for (`unknown_flag`, `long_argument`), a check left out as remote included, and how many of those that were not left out were not observed (`not_measured`), which is `null` for a probe that has a check not left out when the grade ended before any check was decided; whether `store_backed` is `true`, since otherwise no command was probed, and `null` when it is a placeholder; and each opt-out, with its reason.
  - **Refusals,** in an offline grade whose scope includes `destructive`. A check left out as remote is counted and shown with its declarations, and every fact that depends on a run is `null` for it:
    - the number of refusal checks out of the declared `destructive` commands, and each such command that has none. Previews are included;
    - how many of those checks declare a preview (`previews`). The scorecard shows as refusals the first number less this one;
    - for each refusal check: whether it declares a refusal or a preview (`kind`), its arguments, its environment names, its declared text (`text`), its confirmation arguments and its read-back;
    - for each one whose confirmed call ran: whether each of the confirmed control's two signs was seen (QP21), both `null` when the seed has no content, and the second also when the command declares no `read_back`. The first (`confirmed_removed_file`) says whether the removal was seen, whether or not it counts;
    - for each one red by row 3 of QP21: of the paths of all changes that row read, relative to the home, the 16 smallest by their bytes, in that order. The list is empty for every other check;
    - for each one: whether the unconfirmed call made a data-file change (QP20), as `store_bytes_changed`, which is `null` when the seed has no content;
    - for each one whose seed has no content: that no local comparison was made. Whether the seed has content (`seed_has_content`) is read from the seed and not from a run, so it is `null` only when the file's `seed` is a placeholder (QS5) or the grade ended before any check was decided. The line that no local comparison was made is for a seed known to have no content, never for a `null`.
  - **Rows,** in a scope that includes `conformance` or `destructive`. Every list and count here except `unused` covers only the commands and tools of which at least one check QP23 names, in the required set, reads a run by its rule, whether or not the grade made that run; an offline grade therefore lists no tool. The one exception is a check left out as remote, which reads no run. Descriptions of one command stand in the order `offline`, `live`, `store`. It holds:
    - their number (`read`);
    - those unproven, by name, whose number the scorecard shows out of `read` beside the verdict. A command or tool that does not declare `none` is unproven when no description governs one of those runs (QP23);
    - those that declare `none`;
    - each description that governs one of those runs and has a reason (`may_be_empty`): its name (`offline`, `live` or `store`), the reason, and whether the reason is the object's and not its own (`inherited`);
    - each description that governs one of those runs (`locations`): its name, the description as the file gives it, its own `may_be_empty` included, and the rows counted for each such check and each run it reads, or `cut` or `unreadable`;
    - each `store` description no run uses (`unused`), which is empty in an offline grade, with the first of these reasons whose condition holds, whatever else also keeps the check out. It is unused when the required set holds no `store` check of `source_label` for its command. A check whose sync failed still uses it.

      | Reason | When |
      |---|---|
      | `placeholder` | a placeholder in the file keeps the check out |
      | `excluded` | the command, or the sync command, must not run live (QL67) |
      | `out_of_scope` | the requested scope leaves the command, or its `source_label` checks, out |
      | `no_sync` | `live.sync` declares no sync |
      | `no_store_label` | every other case, such as a command with no entry in `live.commands`, a writer, a command that does not declare `network_down` of `store` and a source field or does not reach the API, or a store run QL15 leaves out |
  - **Hints,** in a live or replay grade: for each declared tool the listing named, what the file declares, the two hints, and whether they contradict it (QL66). When the listing names a tool more than once, the hints are those of its first entry, and `contradicts` is true when any of its entries contradicts the file. A listing that broke off gives the tools of the pages read; and the number of declared writers, and of tools declared destructive, among them.
  - **Exclusions,** in a live or replay grade: each entry that declares `must_not_run`, with its reason and the checks and runbooks it removed (QL67); the number of entries of `live.commands` and `live.mcp.tools` (`declared`), and how many of them the grade ran at least once other than in discovery's help requests (`ran`); each gap (QL68), in the order of QL26's `gaps`; and each destructive tool the scope leaves out (QL12). The stated plan holds the exclusions and the gaps as well (QL26).
  - **Masks,** in a replay grade: each check QL70's guard decided (`guarded`), with the exchange that holds the broken body and the check's live outcome, or `none` when `outcomes.json` has none for its id; and each check QL70 marks (`marked`), with the first exchange, in the order the relay received the requests during the replay, whose response body holds a mask, its live outcome in the same way, and its next action. An exchange is named as QL40 names one. Both lists are empty when there is nothing to list.
  - **Standard input,** in an offline grade: each command to which an offline setting gives one (`stdin`), whatever the scope, the bare binary first when the file does not declare it, with its number of bytes and whether a part of it was too short to mask (QE18). The text is never shown.

## 7a. Before an offline grade, and what every result states

- **QE26. The approval of an offline grade.** An offline grade and an offline anchor start nothing, the engine's own controls included, until the user has approved the run.
  - **The list first.** The engine writes to standard error each command without a statement that the file shows (QS14), with the edit to make, or says that there is none. A grade that QR22 refuses gets the same list in its refusal.
  - **The warning.** The engine then writes to standard error, before it looks for an approval and whatever the answer will be, a warning that:
    - names the binary's absolute path, or says that the file does not name the binary yet;
    - says that the subject and the subject file's computations run with the user's own privileges, can read the user's files and credentials and send them elsewhere, and that the engine does not detect it;
    - says that a delete, though declared local, could reach real data, and names each command of class `destructive` whose refusal check or authored step is in the required set and is, by the file, neither left out nor without a statement (QO8);
    - says that every command is asked for help, remote ones included, and that a subject that ignores the request runs the command;
    - says that what the subject prints is stored, masked only as QE18 says, and where the store is;
    - says that a subject file from someone else is a program from someone else.
  - **The approval.** With the flag `--approve-unconfined`, which takes no value, the run is approved. Without it, when standard input is a terminal, the engine asks for the word `yes` and reads one line, as QL27 does for a live grade; that word alone approves, and anything else refuses the run with the cause `approval_declined`. Without it and with no terminal, the run is refused with the cause `approval_missing`, whatever standard input holds.
  - **Refusals.** Both exit 2, with the report's `refusal` `{"rule": "QE26", "cause": c}`.
  - **The other mode's flag.** `--approve-unconfined` in a live or replay run, and `--approve` in an offline one, are refused with exit 2 and `{"rule": "QL1", "cause": "mode_usage"}`, and the message names the flag that belongs to the mode.
- **QE27. What every offline result states.** The scorecard, the stored record and the report of an offline grade or anchor each hold these sentences that apply, in this order, as the list `statements`:

  | Sentence | When |
  |---|---|
  | `This grade ran without confinement. The subject and its computations ran with your privileges, in temporary homes set by environment only.` | always |
  | `Network use was not checked, and a result may depend on the network.` | always |
  | `Files outside the temporary homes and the compared places were not watched.` | always |
  | `Compared in your real home: <paths>.` | when something was compared (QH34): the store, when it is a path, then each root `config_paths` entry in file order, each relative to the home, joined by `, ` |
  | `Nothing in your real home was compared.` | when the sentence above does not apply |
  | `The list live.config_paths was not used. To compare those paths offline, list them in config_paths at the root of the file.` | when the file's `live.config_paths` is a list with an entry and the file's root has no member `config_paths`; an empty list is a member |
  | `Every command was asked for help. A command that ignores the request runs.` | always |
  | `The planted secret was judged by its file's access time, which the subject or another program can change. Sending the secret over the network was not checked.` | when the planted-secret check is held |
  | `This record may hold anything the subject printed.` | always |

  No statement names a home. A run refused before anything started holds none, and its list is empty.
- **QE28. What was not checked, and why.** An offline scorecard, record and report also hold:
  - **the checks left out** (QO8), as `left_out`: their number, `count`, taken from the judge's output; each one's id, dimension, runbook and step, and the words of each command declared remote that it needs or that stopped its runbook, in file order; the dimensions the judge reports GREEN or XPASS, `passed`; and those it reports NOT-CHECKED, `not_checked`. The two lists of dimensions are in the order of the judge's output;
  - **the commands without a statement,** as `unstated`: each one that is declared, or that discovery found and counted (QD2), with its words and where it was found, `declared` or `help`, declared ones first in file order, then the others in the order discovery found them. Of the others the list holds the first 4,096 at most, and stops before the first whose help request, each word and `--help` counted with one byte more, would take the listed requests past 1 MiB together. Discovery's evidence gives their whole number, and says when the list was cut;
  - **the calls without a statement** by QS15's step 2 or 6, as `unstated_calls`: each such call that a check without a statement (QO8) needs, with its command, the first word that step 2 matched or `null` for step 6, and whether the command's help was `read`, `not_read` or `not_asked`. They are in the order of the checks' ids and, within a check, in the order the calls would be made, and an entry equal to an earlier one is left out.

  When `count` is not 0, the scorecard's verdict line is followed at once by the line `Not checked, because a command is declared remote: <count> checks. Passed: <passed>. Not checked: <not_checked>.`, with `none` for an empty list, `1 check` for a count of 1, and the names joined by `, `. A signal that ended a call and made a check red (QO5) is named beside the check.
- **QE22. The rules, on screen.** Every scorecard, in every mode, holds one of these lines, which fills each `<...>` from QR20:
  - `Rules: approved as <name> (judge <version>, conformance <version>, steering <version>). Built from commit <commit>.`
  - `These rules are not approved: they match no approved version. Built from commit <commit>.`
  - `These rules are not approved: the build's commit is unknown.`

  It is followed by the three digests, one line for each. A live or replay scorecard also shows QL7's sentences. The scorecard of a grade or anchor that did not use a foreign baseline says so (QR22).
- **QE23. The report.** With `--json`, standard output stays the judge's output alone. The last line of standard error is the report: one JSON object, as `schema/json-report.schema.json` defines it, with `report_version` `6` in every mode (QL60). Earlier lines of standard error remain free text.
  - **Every mode.** It holds the host facts, `host` (QR1); `rules`, with `approved` (the set's name or `null`), `reason` (`unknown_commit`, `no_match` or `null`), `commit`, and each specification's version and digest, or `null` in a run that ended before that list was parsed, or because of it (QR20); `mode`; `refusal`; and `listed` (QE25).
  - **Offline.** It holds `offline`, an object with the members of QE27 and QE28, `compared` (the paths of QE27's fourth sentence, as a list), and `foreign_baseline`, the reason QR22 gives when an anchor did not use one, or `null`, which it always is in a run that was refused. It is `null` in a live or replay run. In a run refused before anything started, its lists are empty, except that `unstated` holds what the file shows when the subject file was accepted, and `left_out` is `null`. The report has no member `standing` or `baseline_standing` offline.
  - **Live and replay.** `standing` and `baseline_standing` are as QL60 says.
  - **A rejected run.** Every run whose arguments before any `--` include the word `--json` and no argument beginning `--json=` writes the report, whatever its exit, an exit 64 included. `--json` takes no value: an argument beginning `--json=` before any `--` is a malformed command line, exit 64, and the run writes no report. Without `--json`, a rejected run writes the rejection's message on standard error.
  - **The order of work.** The engine works in this order, and the first step that fails decides:
    1. it parses the command line, and refuses a flag of another mode;
    2. it refuses to run as root (QH3);
    3. it parses its list of approved sets (QR20);
    4. it validates the subject file by every rule that rejects it (QS1, then QS3 to QS16, then QP7, QP10, QA4 and QA9, naming the first that fails, and QS2 only when none of these is broken);
    5. it reads the baseline, retired and accepted files it was given and the stored baseline (QE4);
    6. offline, it refuses a foreign baseline (QR22);
    7. it fixes the required set (QE3);
    8. it reads the host facts (QR1);
    9. it runs the pre-check (QE5);
    10. offline, it lists, warns and asks (QE26);
    11. offline, it reads the compared places (QH34), then runs the controls of QH24 and QH26, then discovery, then every other call.

    A live or replay run adds the steps of QL59's table at the places it shows, and skips the steps marked offline. A rejection before the host facts are read reports them as `not_determined`.
  - **Flags of earlier versions.** `--named-list`, `--verifier`, `--host` and `--behaviour` are unknown flags to a released build, exit 64.

## 8. The test entry

The scripted verifier, the scripted host and their rules, QT1 to QT4, are gone, and their ids are not reused.

- **QT7. Offline cases run for real.** Every offline case runs its form, a real program, on Linux in continuous integration. The same case gives the same result on macOS. Each case is evaluated twice, and passes only when both agree with it:
  - **The released binary** grades it with `--approve-unconfined`, or without it when `input.approve` is `false`, in an environment whose `HOME` is an empty directory the runner made. Its record, exit code, report, baseline and causes are compared as QE19 says.
  - **The same code with each call noted.** A test runs the case through the same path, with the source of the subject's and the computations' calls wrapped so that each call is noted. The keys of the calls made, repeats left out, are exactly those of `expect.calls`, and a derivation-only case makes none. Each call agrees with the form's recording (QT5) on every member of its run.

  The wrapper is in test code only. A released build has no way to note calls or to force a fault. The number of cases evaluated is compared with the number of case directories on disk, so a skipped case fails.
- **QT8. Host faults are engine tests.** A fault that a healthy machine does not have is not a case, because a case states nothing about its host. For each rule that decides on one, an engine test wraps the real source, forces the raw result alone, and expects the outcome the rule gives: the known-fast control over its bound (QO4, QH24), a read calibration that did not move (QH26, QP11), a comparison whose control detects nothing (QP9, QP21), a home that cannot be inspected (QP13, QP21), a changed private copy (QH8), a process group that could not be ended (QH23), and a changed or unreadable compared place (QH34). The rest of the decision is the released code's own. What an offline case expects is therefore worked out as if none of these faults happened, and a run that ended at its budget was still running then.
- **QT5. Recorded behaviour.** Each form of the corpus's synthetic subject has one recording, `recordings/<form>.json`, whose schema is `schema/behaviour.schema.json`. A recording is what that form did when it was recorded. A run is compared with it; no result is ever taken from it.
  - **What the whole recording names:** its format version, `behaviour_version`, `2.0`; the form's name; the digest of the form's source, which is QE2's seed digest computed over the source files the form's build compiles, as paths relative to the synthetic subject's source root, with an entry for each file and none for a directory, or for a form that is one file rather than a build, that file's SHA-256; and `system`, `linux` or `macos`, where it was recorded. A case whose form's source has another digest than its recording fails.
  - **One result for both systems.** No case uses a form whose recorded members differ between Linux and macOS.
  - **An invocation's key.** Each invocation is keyed by an object with these fields. `home` names the home it runs in: `seed` for a fresh copy of the seed, `empty` for an empty home (discovery's), `planted` for a fresh copy with the canary planted (the planted-secret probe's), `runbook` for its runbook's shared home, and `scratch` for a computation's scratch directory. The other fields: for a subject invocation, `words`, `offline_args`, `env` (the declared environment names that apply, sorted by their bytes), `runbook` and `step` (both strings for a runbook step, both `null` for a probe's invocation), and `computation` `null`; for a computation's, `computation` (its argument list as the subject file gives it), `runbook` and `step` (those of the check it serves, because a capture makes its result depend on them), `words` `null`, and `offline_args` and `env` empty. No two invocations of one recording have equal keys.
    - **Standard input.** A key holds one more field, `stdin`, the SHA-256 of the declared bytes, exactly when the invocation gets a declared `stdin` (QS7).
    - **QP15's runs.** The ordinary run has the key of the command's ordinary invocation, which other probes share. The key of the made-up-flag run and of the long-argument run holds the added argument in `words`, directly after the command's words.
    - **A refusal check's runs.** A key holds one more field, `refusal`, exactly when the invocation is one of QP20's runs: `{"command": the destructive command's words, "role": the run's name in QP20's table, "env": an object mapping each name of the declared `env` to the SHA-256 of its value}`, `env` being `{}` when none is declared. `words` is then the whole call as made, `offline_args` and the key's own `env` are empty, and `home` is `seed` whichever home QP20 gives the run. A read-back's `home_changes` holds no change.
  - **One run records:**
    - **the end:** an exit with its code, or a signal with its name; for `SIGKILL`, `by` is `budget` when the engine ended the program at its time budget, and `other` otherwise. A program that the system could not start (QO2) has the end `could_not_start`, two empty streams and no home change;
    - **each stream,** standard output and standard error, with the keys QE10 gives (`bytes`, `sha256`, `cut`, `head`) and `kept`: every kept byte, in base64;
    - **the home's changes,** `home_changes`: every change the run made, before any exclusion QP7 or QP8 applies, each as its path relative to the home, its kind (`file`, `directory`, `link` or `special`), whether it was created, modified or removed, and a file's content digest;
    - **the planted file,** for an invocation the planted-secret probe makes: whether its access time moved, and whether its device, inode and bytes were unchanged. For any other invocation it is `null`;
    - **the leak scan:** whether it reached a bound (QP13), and each leak found, as its place (`stdout`, `stderr`, or `home/` followed by a path relative to the home) and its encoding, named as `credit-and-routes.md` §4 names it. Only the planted-secret probe's invocations are scanned; for any other it holds that no bound was reached and no leak was found;
    - **for a computation,** `{"value": v}`, where `v` is the one JSON value it printed and the judge contract's §3 accepts inside a record, or `null` when it printed anything else. A computation that printed the JSON value `null` is therefore `{"value": null}`.
  - **What a recording never holds.** No machine name, user name or home path, inside encoded text included; no absolute path, except an executable under `/bin` or `/usr/bin` that a computation's argument list names (QA4); and no canary. Before anything is recorded or compared, every occurrence of the run's canary, in every encoding §4 lists, is replaced by the same encoding of `pqlcanary` followed by 32 zeros. The two strings have the same length, and every count, digest and head is taken after the replacement.
  - **How one is made.** The recorder and the script that works out a case's expected results share no code with the engine. The recorder never replaces a recording: it prints the difference.
- **QT6. The corpus's cases.** Each case is a directory `cases/<id>/` holding `case.json`, whose schema is `schema/case.schema.json`, its subject file, and the files below.
  - **`input`** holds what a collector is given: the subject file's name, the form, the request and scope, the mode (`offline`, `live` or `replay`), for an offline case that gives no approval `approve` `false`, which is otherwise absent, the baseline file's name or `null`, the fixture descriptions, and, for a live or replay case, its `live` inputs: the fake API's fixture and switches, the case's stated-plan file, or `null` for a replay case and for a live case refused before the plan is stated, how the run is approved (never interactively, since the runner has no terminal, QL27) (the author, 2026-12-03), the recording set it replays, its replay twin's expectation, the test seams it uses (QL58), and, for a plan-only case, `plan_only` `true`, which only a live case may set and which is otherwise absent, meaning `false`; and `unset`, the credential variables the case runner leaves unset in the environment it runs the grade with, so that QL59's `key_missing` can be reached, which only a live case that is not plan-only may name and which is otherwise absent, meaning none (the author, 2026-12-03). `input` also holds `agent`, `agent_script` (a path), `steering_cap` and `trial_store` (a path), `agent` and `steering_cap` being strings so that a case can give an invalid value (QL59, `mode_usage` conditions 2 and 5), each given to the engine as its flag (QL58); its test seams may include `subject-lock` and `live-agent` (QL58). The fixture names a file `testdata/fake-api/<fixture>.json`. Each switch is the name of an entry of `testdata/fake-api/switches.json`, or an inline switch object of the same shape, which the fake API validates; a `fault_when` rule's `skip`, an integer of 0 or more, absent meaning 0, ignores the rule's first `skip` matching requests, so a case confines a fault to a later step, an authored step or the sync's run, by counting the matching requests QL43's order runs before it (the author, 2026-12-03); the switch objects merge in the order the case lists them onto the switches of every resource the fixture declares, a later key replacing an earlier one, the fixture's own keys included, so an empty list keeps the fixture's switches as written (the author, 2026-12-03). A live or replay case's form is a form of the live synthetic subject, built from the Go package `testdata/live-subject/`: `known_good` with no build tag, or any other form with the build tag `netform_<form>`. The digest of the Go sources the form's tag selects, computed by the manifest rule of `testdata/live-subject/README.md`, must equal the one `subjects/live-forms.json` gives the form, and a form it does not name rejects the case; the runner fills the built binary's own digest into the plan at run time, as below (the author, 2026-12-03). A live form has no `subjects/<form>/` directory.
  - **`live_expect`** holds, for a live or replay case, the expected causes check by check (QL40), whether the engine's stated plan and its digest match the case's, the expected observed calls, which count the subject's calls and the engine's enumerations and leave out the identity check, as the comparison with the plan does (QL28; the cost report's total still counts it, QL60), and the expected refusal (QL59); it is `null` for an offline case. The expected observed calls are `null` in a replay case, which sends nothing upstream and reports no cost (QL28, QL60), and an integer in a live case: `0` for a live case refused before collection or plan-only, which forwards nothing (the author, 2026-12-04).
  - **Live cases run for real.** A live case builds its form of the live synthetic subject, starts the fake API on a loopback port, maps the case's declared origin to it with the `origin-map` seam, runs the plan-only grade, fills the case's stated plan with the run's nonce and the built files' digests, compares the plan and its digest with the engine's, and then grades with the approval the case names. A live case refused before the plan is stated, by a row of QL59's table above the plan-only run, has no plan: its `plan` is `null` and its `approval` `not_needed`, and the runner runs the engine once, with no plan-only run before it and no `--approve`. It is derivation-only, and its report's `live` is `null` (QL60) (the author, 2026-12-03). A plan-only case runs the engine once, with `--plan-only` and nothing else, and no grade follows: it is derivation-only, with exit code 6, the rule QL26, and the report QL58's table gives the plan-only run (standing `none`, `live` as QL60 gives it), and no record (the author, 2026-12-03), unless a row of QL59's table above the plan-only row refuses the run, when the case expects that row's exit code, rule and report. The runner fills, at run time, every field that changes from run to run and compares the rest: the nonce; the digests of the built form, `pql-relay`'s copy and any MCP executable; the plan's `record_to`; the report's `live.grade_id`, `live.summary.plan.digest` and, for a live grade whose expected `live.summary.recording_digest` is a string, that digest; and the `account-home` seam's directory, which it chooses for each run and passes as that seam's value in place of the placeholder `{ACCOUNT_HOME}`, the only place a case's files hold it. The engine itself gives the subject that directory (QL58), so a real-home case's subject file declares no such variable in `live.env`, and no id, preimage or digest of the case depends on the directory (the author, 2026-12-03). The runner also fills Claude Code's absolute path and digest in a plan's steering block, and the placeholder `{LIVE_STORE_ROOT}`, the live trial store's root, replaced in `input.trial_store` as its whole value or its leading part, so that a case can reach QL59's `mode_usage` condition 3. `input.agent_script` and `input.trial_store` resolve as the case's other input paths do. For each credential the subject file declares and `input.live.unset` does not name, the runner sets its variable in the environment it runs the engine with from the fixture's `credential` object: `key`, or for a Basic pair `basic.user` for the not-secret part and `basic.secret` for the secret part; it never takes a credential value from its own environment, and the fake API accepts a fixture only when every credential value in it is one of its synthetic values, each part of a Basic pair included (the author, 2026-12-03). Under the scripted agent no Claude credential is needed, so the runner sets none (QL11). A live case with a replay twin records to a directory the runner chooses, and its twin's `input.live.recording` is the string `twin`, which names the set its live case wrote in the same run; any other value names a set under `recordings/` (the author, 2026-12-03). The case runner `runner.py` compares a live or replay case's judge output and exit code, as for every judge-checked case; the live comparisons (`live_expect`, the stated plan, the report's `live` and `refusal`) belong to the repository's corpus runner, which runs live cases. Every live case declares the origin `http://127.0.0.1:1`, or `https://127.0.0.1:1` for a TLS upstream, so its ids and its recording's identity facts never depend on the port.
  - **Replay twins.** Every live case whose run writes a complete recording set has a replay twin that replays the engine's own recording of that case with the same binary. A live case refused before collection, a plan-only case, a derivation-only live case and a live case whose grade a relay's end ended (QL36), whose set has no `COMPLETE`, have none (the author, 2026-12-03). A twin keeps its live case's `account-home` and `known-fast` seams, with the same values, because the real-home guard (QL22) and QL38's known-fast control run in replay too; it has no `origin-map`, `tls-root`, `tls-verify-fail`, `exchange-bound` or `relay-stop` seam, since replay has no upstream and its recording already holds every bound exchange (QL57) (the author, 2026-12-03). For a form whose set is complete and usable, the twin expects the live record with only its mode fields changed (`tier`, the mode, the counts of QL5 and the scorecard statements of QL57), and with a baseline as the baseline bullet below says, and the divergence control must not fire. Four kinds of form are exempt, and each twin expects its stated replay outcome instead: timing forms; forms whose set is unusable; the diverging form of QL57; and forms where the subject reads or prints a masked part. The twin's required set is replay's own, which can differ from live's when a runbook declares only one of the two modes (QL16): a check present only in the live record has no counterpart in the twin, a check present only in the replay record has none in the live case, and the case runner compares counterparts only, the counterpart rule of `twin` below (the author, 2026-12-03). The replay twin of a live case whose scope includes both conformance and steering uses the conformance part of the scope, and expects the live record without its `steering` member and its prompt checks. A live case with the scope `steering` has no replay twin.
  - **The corpus runner's scan.** For every live and replay case, the repository's corpus runner scans what the run wrote: the case's in-run recording set, when it wrote one (each exchange file, `refusals.jsonl` and `facts.json`), its stored record and its report. It looks for every credential value the runner set (above) and every credential value the fake API, which the runner runs, received in a declared location, the canary bad key among them, each in every form of QL23's list. A hit fails the case. This is the corpus's measure of masking on the recording side (QL23, QL55): those bytes are scanned, never compared (QE19) (the author, 2026-12-03).
  - **Fixtures** describe what the repository cannot hold. Each has a `kind`, a `path` and a `detail`:
    - `link`: assembly creates a symbolic link at `path`, relative to the assembled directory, whose target is the text of `detail`, which may name nothing;
    - `special_file`: assembly creates a named pipe at `path`, relative to the assembled directory;
    - `oversized_output`, `invalid_bytes` and `planted_secret` describe what the form or its seed already does, and assembly creates nothing. Their `path` is `stdout`, `stderr`, or a path relative to the home.
  - **A judge-checked case** also holds `input.json`, the judge input the collector must send, up to QE19's comparison, and `preimages.json`, which maps each check id in it to that check's preimage (QE2). Its `expect` holds the judge's whole output and the engine's exit code, and what QE19 also compares: for an offline case, the record's `statements`, `left_out`, `unstated` and `unstated_calls` (QE27, QE28), the report (QE23) and `calls`; for a live or replay case, the record's `host` and `standing`, the standings of the baseline the run compares against or an anchor writes, or `null` when there is neither (QR5), and the report. `calls` lists the key (QT5) of each call the grade starts, each once, sorted by its canonical form. A derivation-only case holds no `calls`: its grade starts none.
  - **A live or replay case whose grade a relay's end ends** (QL36) is judge-checked: the record is written with every check not yet decided not observed with `relay_fault`, and its `expect.exit_code` is 70. Its `expect` also holds `judge_exit_code`, the exit of the judge on its `input.json`, which the case runner compares in place of `exit_code`; the engine's 70 is compared by the repository's corpus runner. `judge_exit_code` is present exactly in such a case and absent in every other (the author, 2026-12-03).
  - **An offline case's baseline.** The file may hold `{JUDGE_RULES}` and `{CONFORMANCE_RULES}` in place of its two rules digests (QR22). The runner replaces each with the digest of the rule files on disk, computed as QR19 says and not taken from the engine, so that an edit to a rule does not make every such case's baseline foreign. A case that shows a foreign baseline holds a digest instead.
  - **A live or replay case's baseline.** The case names a baseline file of version 1.2, 1.3, 1.4, 1.5 or 2.0 in `input.baseline`, and the runner passes it to the engine as the named baseline (QE4), as it passes an offline case's. The runner reads nothing from the file. The judge input has no standing: `input.json`'s `baseline` is the file's `baseline` object, unchanged, whatever its lane, and the judge compares its entries as QL4's table says. The file's `standings` reach only what QE19 also compares. `expect.baseline_standing` holds them as `entries`, unchanged, because a grade that does not anchor writes no baseline; and `overall`, `none`. `expect.report.baseline_standing` holds that `overall`, or `null` when the judge's comparison is `none` (QE23). For each pairing of QL4:
    - **An offline baseline named for a live or replay grade.** The file's `lane` is `offline`, its `preimages` hold each entry's preimage, and its `live_preimages` is empty. Its entries carry the tier `live`, and it holds no `standings`. The judge's output gives every in-scope entry Missing and the comparison Not-measured, and `expect.baseline_standing` is `null`.
    - **A live baseline named for a replay grade, or a replay baseline named for a live grade.** The file's `lane` is `live` or `replay/<digest>`, its `live_preimages` hold each entry's preimage in QL3's form, and its `preimages` is empty. Its entries all carry the tier its lane names, `live` or `replay` (QL4). Every value of its `standings` is an object with `standing` `none`: a live entry's holds the grade id and set digest of the grade that measured it, or `null` for a grade that wrote no set; a replay entry's holds `null` for both (QL4). The judge's output gives every entry whose check is observed Not compared. `overall` is `none`, and so is the report's `baseline_standing` (QL60).
    - **A replay baseline of the set the grade replays.** As the pairing above, with the tier `replay` and with `lane` naming the content digest of the set in `input.live.recording`. That set is one under `recordings/`, never `twin`, whose digest changes from run to run (the author, 2026-12-03). The judge compares the baseline as any other.
    - **A replay baseline of another set.** The run is refused before collection (QL59). The case is derivation-only, with exit code 2 and the rule QL4. Its report holds `refusal` `{"rule": "QL4", "cause": "baseline_other_set"}`, `mode` `replay`, `live` `null`, `standing` and `host` `not_determined` (QE23), and `baseline_standing` `null`, since no scorecard is shown.
    - **A replay twin** names the same baseline file as its live case, or none when its live case names none. The twin of a live case that names a live baseline is therefore the second pairing, and its expected record differs from the live record in the judge's comparison and the baseline's standings as well as in its mode fields (the author, 2026-12-03).
  - **A derivation-only case** ends before any record exists. Its `expect` holds the engine's exit code and the id of the rule that decides it: the rule whose condition the file breaks, even when the file's schema also rejects it (QS2 says only that the file is validated), or QE6 for a rejection the judge returns at the pre-check. It also holds the report the run writes (QE23).
  - **Assembly.** A case names a form, and the form's canonical directory `subjects/<form>/` holds its seed and its computations. A live or replay case's form has no such directory: its built form comes from `testdata/live-subject/` with its tag, as `input` says. A live or replay case may declare a seed and computations, as an offline case does (QP5, QS8), `live.sync.seed_records` and an authored check's expected-value computation included. Their files come from `testdata/live-subject/assets/`: assembly copies each relative path the subject file names for its seed and its computations from there to the same path in the assembled directory, as it copies an offline form's from `subjects/<form>/`. The directory's files are synthetic, as every test subject here is; it is created with the first case that needs it (the author, 2026-12-03). A home with no declared seed starts empty (QP5). The fake API's fixture and switches come from `testdata/fake-api/`, which the fake API reads and assembly does not copy. Before applying §1 of `collection-rules.md`, a collector assembles one temporary directory holding:
    - the case's subject file;
    - a copy of the form's seed, at `seed/`, or for a live or replay case the seed its subject file names, copied from `testdata/live-subject/assets/` to the same path;
    - the built form, at `bin/subject`;
    - the form's computations, under `computations/`, or for a live or replay case each computation path its subject file names, copied the same way;
    - each `link` and `special_file` fixture.

    An offline case's subject file names those fixed paths, and a live or replay case's names the paths assembly copied, so QS8 and QS9 hold. The form is built from the source whose digest its recording names.
  - **Fields outside `input`** say what the case is for, and a collector reads none of them: `rules`, the rule ids it exercises; `named_check`, the case's focal check that is not held: the check a defect case is red on, or, for a case that shows a reason a check is not measured, that check; or `null` (the author, 2026-12-03); `twin`, the case that differs from it in one input and removes one reason a check was not measured, or `null`, where following `twin` from a case reaches a case in which each such check is held, and crediting unless its required entry says it never credits (QA3). One input is one field of `input`, the subject file's content, or the form. A check's counterpart in a twin is the check whose preimage has the same `probe`, `runbook`, `step`, `index`, `dimension` and `words`, where for a live or replay check, whose preimage has no `words`, its `family` and its `invocation`'s `words`, or for a tool call its `tool`, stand for `words` (the author, 2026-12-03); its id may differ, because the input the twin changes can enter the id. A check with no command, not observed with `empty_target`, has no counterpart, so a case that shows one needs no `twin`; `invocations`, the keys (QT5, or for a live or replay case QL56's keys, the author, 2026-12-03), each once, of every invocation the case's record names or implies: each invocation a piece of evidence names as a target, a check that is not observed naming the invocation it would have used (QE8); each help request discovery's walk makes; every step of each runbook in the required set, whether or not an earlier failure, or a step whose call is not local, would stop it; the ordinary run of each command that has a check of QP16 to QP18 (QP15); every run QP20 gives a refusal check in the required set, whether or not an earlier result would stop it, except the runs of a read-back the file does not declare; and every computation of those runbooks' required checks, except one whose capture is a stream the engine cut, which never runs (QA4). A derivation-only case that ends before collection has none; and `covers`.
  - **`expect.causes`,** for an offline case the judge decides: the checks whose next action holds a cause of QE24, each as `{"check_id": id, "cause": cause}`, sorted by id. It is required when the expected output has such a check, and is otherwise left out.
  - **`covers`** names the table rows, credit-condition sides and reason-order pairs the case exercises. Each tag is `<table>:<row>` or `<table>:<row>:<side>`:

    | Table | Tag | Rows |
    |---|---|---|
    | `credit-and-routes.md` §2 | `route:<dimension>` | each dimension |
    | the credit conditions of §2 | `credit:<dimension>:holds`, `credit:<dimension>:fails` | each dimension whose condition is neither "none" nor "never" |
    | `credit-and-routes.md` §4 | `encoding:<name>` | each encoding |
    | `credit-and-routes.md` §5 | `help:<generator>` | `cobra`, `urfave-cli`, `clap` |
    | QA9 | `predicate:<predicate>` | each predicate |
    | the reason order of `collection-rules.md` §2 | `order:<earlier>><later>` | each pair of reasons that can apply to one check together, the earlier deciding: `left_out>QS5`, `QH34>QS5`, `QS5>QO8`, `QO8>QD4`, `QO8>QA7`, `QA7>QH8`, `QH8>QA6`. `left_out` is a check QO8 leaves out, and `QO8` one of its checks without a statement. The pairs with `QH34` and `QH8` need a host fault, so QT8's tests cover them |
    | QE24's and QL40's causes | `cause:<cause>` | each cause; an offline case carries QE24's by its `expect.causes` |
    | the first-match tables of QP16, QP17, QP18, QP21 and QL66 | `row:<rule>.<n>` | each numbered row, such as `row:QP21.8`, carried by a case with a check that row decides |
    | QP21's order | `order:<earlier>><later>` | `order:QP21.3>QP21.5`, `order:QP21.4>QP21.5`, `order:QP21.3>QP21.6`, `order:QP21.4>QP21.6`, `order:QP21.7>QP21.10` and `order:QP21.10>QP21.13` |
    | QP23 | `row:QP23.<name>` | `rows_cut`, `rows_unreadable`, `zero_rows`, `may_be_empty_zero` (zero rows hold and do not credit), `may_be_empty_rows` (rows are there and the check does not credit) and `stays_red` |
    | QL69's table | `row:QL69.<name>` | the name in brackets in each row, carried by a live case whose recording set holds such a replacement |
    | QL70 | `row:QL70.<name>` | `guarded_red` and `guarded_hold`, a red and a hold the guard replaced; `live_outcome_stands`, a result the guard leaves because the recorded binaries had it live; `broken_before`, a red on a body that no mask broke; `marked`; and one for each way a check depends on a response: `judged`, `earlier`, `compared`, `computation` and `tool_exception` |
    | QL42's order | `order:<earlier>><later>` | each pair of adjacent steps of QL42 that can apply to one check together, written with the steps' numbers, such as `order:QL42.16>QL42.17`; steps 5 and 6 (QD4 decides generated checks only, `earlier_step_failed` authored ones only), 17 and 18, and 18 and 19 (each of steps 17 and 18 stands in place of the steps after it) never do, so those pairs have no tag (the author, 2026-12-03) |
    | QL46's and QL52's orders | `order:<earlier>><later>` | each pair of adjacent steps of a request assertion's order (QL46) and of the sync's run order (QL52), written with the steps' numbers, such as `order:QL46.1>QL46.2` and `order:QL52.2>QL52.3`; QL52's steps 3 and 4 never apply to one check together, so that pair has no tag |
    | the orders within QL42 step 25 and QL47 | `order:<earlier>><later>` | each pair of adjacent conditions of a record check's order at QL42 step 25 (`search_sample_empty`, `listing_truncated`, `predicate`, `record_floor`) and of the key-leak probe's order at that step (`scan_bound`, `key_short`, `no_read_proof`), such as `order:QL42.25.listing_truncated>QL42.25.predicate` and `order:QL47.scan_bound>QL47.key_short`; `search_sample_empty` and `listing_truncated` never apply together, because an empty sample runs no search and so has no truncation signal, so that pair has no tag (the author, 2026-12-03) |
    | QL43's families | `family:<family>:<probe>` | each row of QL43's table |
    | QL1's table | `mode:<mode>:<scope>:<outcome>` | exactly these: `mode:offline:steering:refused`, `mode:replay:steering:refused`, `mode:replay:compare:refused`, `mode:live:compare:refused` and `mode:live:steering:refused`, the last for a collector with no live agent, reached through the `live-agent` seam; and `mode:live:steering:runs`, `mode:live:conformance+steering:runs` and `mode:live:conformance+destructive+steering:runs`, each carried by a case under the scripted agent |
    | QL59's `mode_usage` conditions | `usage:<n>` | each of the conditions QL59 numbers 1 to 6, carried by a case whose expected refusal is that condition |
    | QL59's table | `refusal:<cause>`, `refusal:<cause>:<n>` | each refusal cause of QL59's table, carried by a case whose expected refusal is that cause at that row, and `refusal:plan_only` for the plan-only run's row; a cause that two rows name takes `:1` at its first row and `:2` at its second: `identity_check`, `nonce_consumed`, `copy_changed` and `recording_location` (the author, 2026-12-03); each cause collection 1.3 adds has its tag, and the `key_missing` row's condition for the Claude credential takes `refusal:key_missing:steering` |
    | QL's Terms | `term:<term>`, `term:covered_exchange:<branch>` | each definition of the Terms that decides an outcome: `term:retry`, `term:followed_redirect`, `term:position`, `term:outstanding`, and the covered exchange's three branches, `term:covered_exchange:remote` (a remote-failed or remote-refused exchange that no answered retry follows), `term:covered_exchange:4xx` and `term:covered_exchange:3xx`, each carried by a case whose expected outcome that definition decides (the author, 2026-12-03) |

    A tag that names no row rejects the case.
  - **Completeness.** The corpus is complete when every tag of the table above, `order:` tags included, and every rule of this specification's files, `live-and-replay.md`'s included, has a case, or an entry under `CASES.md`'s "Not expressible as a case" that names it and the engine test that covers it. A case covers a rule it cites in `rules` and a tag it carries in `covers`. An entry exempts only what it names: a tag written whole in backticks, such as `cause:calls_exceeded` or `order:QL42.12>QL42.13`, or the rules named before its colon when it names no tag in backticks; a rule an entry names beside a tag is not exempt by that entry. `CASES.md` states `Corpus: complete` only when the repository's coverage check (`scripts/live-coverage.py --strict`) finds nothing uncovered under this rule, and `Corpus: incomplete` until then; the kit's checks run that coverage check whenever the marker states complete (the author, 2026-12-03).

## 9. Readings of the requirements

| Input | Read as | Rule |
|---|---|---|
| A malformed command line and a rejected request could share a code | 64 for the command line, 2 for the request, keeping both existing contracts | QE16 |
| A baseline must survive a new supported system | The id carries its own scheme string, not the specification's version | QE1, QE2 |
| A pre-check could reject a run the user has just approved | The pre-check runs first, and starts nothing | QE23, QE26 |
| R148 asks for approval before anything starts, and the engine's own controls start copies of `pql` | They wait for it too | QE26 |
| A recording could carry the canary it leaked | Every occurrence is replaced by a fixed string of the same length before recording | QT5 |
