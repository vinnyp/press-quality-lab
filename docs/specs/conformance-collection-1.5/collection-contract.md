# Collection contract

**What this file covers.** How the engine turns its observations into the judge's input, what it does with the judge's output, which exit code it ends with, how it shows a grade's standing, and how it keeps and cleans up what it ran. The rules are families QE and QT. How to read the rules, and what binds, is as `collection-rules.md` says. The judge decides every verdict; nothing here decides one.

## 1. Versions

- **QE1. Version and change.** This specification's version string is `1.5`.
  - **When the string changes.** It changes when any binding rule changes what a conforming engine must do, whether or not the record or the exit code changes. An erratum may only correct text whose intended reading the corpus or a worked example already fixes; it goes in the dated errata note `docs/specs/conformance-collection-1.5-errata.md`, outside the sealed folder. Version 1.x draws no line between a major and a minor change: every change of string is a new specification that the owner ratifies.
  - **Ratification.** The owner ratifies each version.
  - **Version 1.0's errata.** Every ruling in entries E-1 to E-59 of `docs/specs/conformance-collection-1.0-errata.md` on a clause this version keeps unchanged binds this version. A ruling on a clause this version rewrites binds only where the rewritten text says so. The same holds for entries E-1 to E-3 of `docs/specs/conformance-collection-1.2-errata.md`. An entry added to either note later does not bind this version. QL34 and QL48 state two of the 1.2 entries. Versions 1.3 and 1.4 have no errata note. Version 1.1 has none either; its findings note, `docs/specs/conformance-collection-1.1-findings.md`, changes no rule, and the readings it defers are not taken up here.
  - **Reading older files.** A later specification version states which subject-file versions it reads. Version strings take the form `<major>.<minor>`. Version 1.5 reads subject files of version `1.0`, `1.1`, `1.2`, `1.3` and `1.4` (QS1, QL9); baselines of version `1.2`, `1.3`, `1.4` and `1.5`, whose `baseline_version` and `spec_version` are equal, by `schema/baseline.schema.json`, and of version `1.0` and `1.1` by QR5, outside that schema (QL4); recording sets whose `facts.spec_version` is `1.2`, `1.3` or `1.4` with `recording_version` `1`, or `1.5` with `recording_version` `2` (QL54, QL55); recorded behaviour of `behaviour_version` `1.0`, `1.1` and `1.2`; and the named-list, promotion-log, suite-manifest and census-catalogue formats of version `1`. It reads no stored record and no stored plan: an approval holds only a plan's digest, so an approval of a plan an earlier version stated is `approval_mismatch` and the plan-only run is made again.
  - **Other version strings.** These strings are versioned on their own, and each changes only when its own format does:
    - the subject file's `subject_file_version`, which `pql create` writes as `1.4` in this version (QL19);
    - the stored record's and baseline's `record_version` and `baseline_version`, which are `1.5` in this version because the record's `listed` gained members (QE25) and the baseline's preimages gained the parameters QE2 adds;
    - recorded behaviour's `behaviour_version`, which is `1.2` in this version because an invocation's key gained `stdin` (QT5);
    - the named list's `format_version` (QR6);
    - the evidence log's `log_version` (QR11), the manifest's `manifest_version` (QR9), and the census catalog's `catalog_version` (QH29);
    - the report's `report_version` (QE23), which is `5` in this version (QL60);
    - the recording set's `recording_version` (QL55) and the stated plan's `plan_version` (QL26), respectively `2`, because an exchange gained `masks`, and `3`;
    - the id scheme of QE2, which this version keeps, so every offline baseline stays comparable, and the live and replay scheme of QL3.

    Naming a release changes no version string (QR6).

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

  **What is not in an id.** The binary's own digest is not part of the id, so a changed binary keeps its checks' ids and the judge can compare it with a baseline. Neither is this specification's version string.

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
- **QE3. A fixed set.** The engine fixes the required set from the subject file, the judge's rulebook and the requested scope before discovery or any other check runs (R21). It holds every generated check QP1 places, and every authored check whose dimension is in the requested scope and whose runbook may run in it (QA7). In a live or replay grade it holds the checks QL43 places and the authored checks of the runbooks declared for the mode (QL16), less those QL12, QL15 and QL67 leave out, with the gap checks QL68 places. In a scope that includes steering it also holds the prompt checks steering 1.2 places. Evidence never adds to it or removes from it.
- **QE4. Baselines and missing ids.**
  - **What a baseline holds.** It stores each check's preimage beside its entry.
  - **Which baseline a grade uses.** The baseline the user names; in a live or replay grade, QL4 says what each pairing of lanes gives. Without one, in the grade's own lane (QL4), it uses the baseline with the latest `created_at` stored for the subject file's canonical path, and among baselines with the same `created_at`, the one whose file's SHA-256 is greatest.
  - **Missing ids.** When the baseline holds ids the new required set lacks, the engine lists each one. It names the cause from the stored preimage: the command, step or runbook that is gone, or the preimage keys whose values changed. It writes the list as a JSON array of the missing ids, sorted. That file is the form `pql anchor` accepts as its retired list. The engine retires none by itself.

## 3. Before collection

- **QE5. The pre-check.** Before any check runs, the engine validates the subject file (§1 of `collection-rules.md`) and its own generated checks. It then calls the judge once with the run's own request kind, the required set and no evidence.
  - A grade's pre-check carries the baseline. An anchor's also carries the retired checks and accepted regressions.
  - A rejection here stops the run, before any check runs, with the exit code QE16 gives.
- **QE6. Who caused a rejection.** The engine validates its own generated checks first, so a pre-check rejection is the user's except where the table says otherwise. A rejection the engine caused exits 70.

  | Rule | Cause |
  |---|---|
  | X1 | user: the requested scope |
  | X2, X3 | engine: no evidence is sent in the pre-check, so either is an engine fault |
  | X4 | user: a marker in the subject file on a Safety or Steering dimension, or on a record with no crediting check there |
  | X5 | engine: every field X5 checks is set by the engine |
  | X6 to X9 | engine, for a request the engine built; steering 1.2 places trials |
  | X10 | engine: QS10 already rejects duplicate names, so a duplicate id is an engine fault |
  | X11 | user: the retired list, accepted regressions or the baseline named |
  | X12 | engine: the engine writes the document |

## 4. Evidence

- **QE7. Fields of a required check.** For each conformance check the engine sets these fields, and every field not listed to `null`; steering 1.2 states a prompt check's fields:

  | Field | Value |
  |---|---|
  | `id` | as QE2 says |
  | `kind` | `plain` for a conformance check; for a prompt check, as steering 1.2 gives it |
  | `dimension` | the dimension the check feeds: a probe's from `credit-and-routes.md` §1, an authored check's own `dimension` |
  | `record` | the runbook that holds the check, or `null` for a probe |
  | `crediting` | from QA3, and from the probe table of `credit-and-routes.md` §1 for a probe; `false` where QP23 says so |
  | `empty_satisfiable` | as QA9 says for an authored check; `true` for byte bound; in a live or replay grade, also `true` for an authored check that declares `compares`, for the determinism probe and for the MCP `bounding` check (QL39, QL48, QL53); otherwise `false`. `false` for a check QP23 names, when the description that governs its runs has a reason (QS13); that reason changes no other check |
  | `asserts_emptiness` | as QA9 says |
  | `precondition` | for a check that asserts emptiness, the string `precondition computation printed true` |
- **QE8. Fields of a piece of evidence.** For each conformance check in the required set the engine sends one piece of evidence. A prompt check sends no evidence; it is reported through trials, as steering 1.2 states (judge 1.0's X2 and X8):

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
  - **Discovery's targets** are the help requests its walk made, in QD2's order. A help request that did not run, or whose binary could not start, printed nothing and lists no command, so the walk goes no further below it. The first request counts as made even when it did not run, so discovery has at least one target: with `binary` a placeholder (QS5), when QO1 holds, or when the private copy changed (QH8), it has exactly one.
  - When the declared store is a path, the store-unchanged probe adds it as a target of kind `artifact`. When `secret` is an object, the planted-secret probe adds the planted file the same way. Each artifact's id is its path relative to the home. The store's tier is the tier of the invocation that used it; the planted file's is `offline` when every listed command's invocation is `offline`, and `live` otherwise.

  A check that is not observed has an `outcome` of `not_observed` and carries its reason and the invocation it would have used.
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
  - **Live and replay.** QL20 recomputes this for 1.5's largest live and replay conformance required set; steering 1.2 bounds its own part, and the two share the cap (QL20).
  - **A last bound.** The record here, as in the rest of this clause, is the one the engine sends the judge. What only the stored record holds, `listed` (QE25) included, is outside it and is bounded by `schema/record.schema.json` alone. A record that would still pass 15 MiB has values replaced by digests in reverse id order until it fits. One that cannot fit is an engine fault, exit 70.
- **QE11. Markers.** Each expected-failure marker in the subject file reaches the judge as given, naming its runbook as the record and its dimension.

## 5. Next actions

- **QE12. Every reason this specification reports has a next action.** The scorecard shows the next action for each reason. For a check that is not observed, it appears beside the check. For a dimension's own reason, `placeholder_unfilled` on an unstated fact or `scope_not_requested`, it appears beside the dimension. The stored record keeps each next action against the check id or the dimension it belongs to.

  | Reason | Next action |
  |---|---|
  | `network_unverifiable` | By its cause, as the table below decides. |
  | `could_not_start` | Check that the binary the subject file names is an executable for this machine. |
  | `input_missing` | For the planted secret: name the file the subject reads its secret from, its token, and a command that reads it, and check that the command reads it. For another check: supply what the check needs. |
  | `precondition_unmet` | For a generated check: discovery did not find every declared command, or could not read the help; fix the declared list or the binary. Otherwise: seed the data the check needs to exist. |
  | `empty_target` | Seed data the check can evaluate, or declare the bound, the exit codes or the free-of-writes command the probe needs. |
  | `placeholder_unfilled` | Fill each placeholder the scorecard names, and classify each discovered command the file does not declare. |
  | `computation_failed` | Run the computation by hand on the pristine seed and make it print exactly one JSON value within its budget, without anything its confinement refuses. |
  | `earlier_step_failed` | Fix the first step of the runbook that was not held. |
  | `harness_fault` | Rerun. If it repeats, report it with the stored record: the engine or the host failed, not the subject. When a stream was cut, the output passed the 1 MiB the engine keeps. |
  | `no_evidence` | Report it with the stored record: the engine fixed a check it did not observe. |
  | `scope_not_requested` | Request a scope that includes the dimension. For `cli-mcp-parity`, no scope includes it in this version. |
  The next action of a check that QO1 or QO3 decides names its cause. In a live or replay grade, every check a rule of `live-and-replay.md` decides with one of QL40's causes takes that cause and its next action from QL40's table instead; a not-observed check with no cause, which QL40 lists, keeps this table's next action for its reason (the author, 2026-12-04).
  - **The gate's cause** is decided from the gate's facts alone, by first match, and the record keeps it (QR3). When the gate fails, every required check is not observed with `network_unverifiable` (QO1) and takes this cause:

  | Cause | When | Next action |
  |---|---|---|
  | `not_macos` | the system's kind is `other` (QR1) | Grade on macOS. This version supports no other system. |
  | `profile_rejected` | `sandbox-exec` exited 65 at the gate's start under the subject variant, or else under the computation variant (QH2) | This macOS release does not accept pql's confinement profile, and naming the release cannot fix that. Grade on a release that accepts it. |
  | `nested_sandbox` | it exited 71 at the gate's start under either variant (QH2) | pql is running inside a sandbox that forbids another. Run it from an ordinary terminal session. |
  | `not_applied` | confinement was otherwise not applied at the gate's start: `sandbox-exec` could not run or exited otherwise, or the launcher was ended before its marker (QH2) | Rerun. If it repeats, report it with the stored record. |
  | `self_test_architecture` | the self-test does not support the host's `arch` (QH9) | Grade on an arm64 Mac. |
  | `self_test_failed` | a self-test program did not behave as stated (QH9) | Report it with the stored record and the self-test's report on standard error: confinement could not be verified on this machine. |

  - **An invocation's cause.** When the gate passed, a check QO1 or QO3 decides for one invocation takes its own cause, by first match, and the standing's `cause` (QR3) stays `null`:

  | Cause | When | Next action |
  |---|---|---|
  | `invocation_rejected` | `sandbox-exec` exited 65 under a variant rendered for that invocation (QH6, QH27) | Report it with the stored record: this release accepted pql's profile at the gate but not this invocation's rendering. |
  | `nested_sandbox` | it exited 71 for that invocation (QH6) | As above. |
  | `not_applied` | confinement was otherwise not applied for that invocation (QH6) | As above. |
  | `confined_kill` | QO3 decided the check | The confinement ended the subject. Possible causes: a network request, another program it started, another refused operation, or an external kill. Check that the command has an offline setting that keeps it off the network, and that it starts no other program: a command that does cannot be measured here. The macOS log may name the refused operation: `log show --last 5m --predicate 'subsystem == "com.apple.sandbox.reporting"'`. |

  On a flagged release (QR1), the next action of a `confined_kill` check also says that this release is not named and the kill may be the release's own.
- **QE24. The causes of the generated rules.** A check one of the rules below makes not observed has exactly one cause. The scorecard shows its next action in place of QE12's. In a live or replay grade the same causes stand in QL40's table.
  - **In the record.** Each next action of a check holds the check's cause in `cause`: a cause of this table, an invocation's cause of QE12, or in a live or replay grade a cause of QL40. It is `null` when no rule gives the check a cause, and for a check the gate's cause decides, which the standing holds. In a live or replay grade it equals the check's entry in `live.causes`.

  | Cause | Reason | Rule | Next action |
  |---|---|---|---|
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
  | `confirmation_not_shown` | `precondition_unmet` | QP21 | The confirmed call was not seen to act, or it printed the declared text too. Declare a dummy credential in the check's environment, a read command that shows what the delete removes, or text that only the refusal prints; or write an authored check. |
  | `removal_not_shown` | `precondition_unmet` | QP21 | The confirmed call was not seen to change what the read-back prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data. |
  | `rows_cut` | `harness_fault` | QP23 | The output passed the bytes the engine keeps. Declare arguments that return less. |
  | `rows_unreadable` | `precondition_unmet` | QP23 | Check the declared format and pointer against the output, and for a tool that the declared text item exists. |
  | `zero_rows` | `empty_target` | QP23 | Seed data the command returns, or declare why its rows may be empty. |
  | `listing_incomplete` | `precondition_unmet` | QL66 | Fix the server's tool listing. |
  | `no_credit_left` | `input_missing` | QL68 | Add a crediting check on this dimension that runs another command or tool. |

  Three next actions say more in some cases:
  - a check of QP15's or QP20's probes that QO3 decides keeps the cause `confined_kill`. For QP15's probes its next action also names the opt-out. For the refusal check it also says that the command may have gone ahead without its confirmation;
  - for a subject file older than version 1.3, that next action for QP15's probes, and those of `ordinary_run_failed`, `rejection_is_success` and `stream_cut`, also say to move the file to version 1.4, which allows the opt-out;
  - the refusal check has no opt-out, so for it `stream_cut` says to make the error shorter or to write an authored check.

- **QE13. `network_attempted`.** This version never reports it (QO3).

## 6. Exit codes

- **QE14. What the judge decides.** For every record the judge decided, the engine's exit code is the judge's, except in a live or replay grade that ended early, which exits 70 whatever the judge's verdict (QL28, QL36). Every verdict, state and count the engine shows is read only from the judge's output. The scorecard and the stored record add the evidence and the run's details the engine recorded.
- **QE15. A rejected record.** When the judge rejects the engine's record after collection, the engine exits 70, shows no verdict, and keeps the rejected record for diagnosis.
- **QE16. The closed table.** The engine exits with exactly one of these codes.

  | Code | When |
  |---|---|
  | 0 | the judge's grade is PASSED, the anchor was made, or `delete-recording` removed what it names or found it already gone (QL25) |
  | 1 | the judge's grade is FAILED; nothing else exits 1 |
  | 2 | a well-formed request rejected for its content or scope: a subject file rejected by §1 of `collection-rules.md` or by QL9 to QL20, an unreadable subject file, a scripted verifier, host or recording requested from a released build, a scripted run missing its host or recording or given one that is unreadable or invalid (QT1), `--named-list` given to any build (QR6), a pre-check rejection the user caused (QE6), `--seam`, `--agent`, `--agent-script` or `--trial-store` given to a released build (QL58), or a live or replay refusal of QL59's table with that code |
  | 3 | the judge's grade is PROVISIONAL, `known-defects` |
  | 4 | the judge's grade is PROVISIONAL, `gaps` |
  | 5 | the judge refused the anchor |
  | 6 | a plan-only run stated its plan and ran nothing (QL26) |
  | 64 | a malformed command line: an unknown command or flag, or a missing argument |
  | 70 | an engine fault, a recovered panic included: a pre-check rejection the engine caused, a record the judge rejected, a store it cannot write, a judge it cannot run, a named list it cannot parse (QR6), running as root (QH3), a live refusal of QL59's table with that code, or a live or replay grade that ended early (QL28, QL36), a steering stop that ends the run early included (QL28) |

  A steering stop ends the run with exit 70, as a grade that ended early, carrying only the consequences QL64 allows, or with the judge's own code, when steering 1.2's stop table runs the judge. Every exit code of a steering stop is one this table holds, with its meaning.

  The specification states the limit that a fatal error of the Go runtime cannot be caught, and exits 2.

## 7. Records

- **QE17. Where records live.** Run records, baselines and their trials are kept only in the engine's store, never inside a repository, with one exception: a scripted run keeps its trials under the root `--trial-store` names (QL58). The store is a directory under the user's application-support directory. Directories are created with mode 0700 and files with 0600. The store also holds the baseline lanes of QL4, the pending and consumed approvals of QL27, steering 1.2's trial store, and the subject-file locks of QL65. Recording sets live outside the store, where QL24 says. The engine holds no other state between runs that can change a verdict (R27). Every stored record holds the grade's standing (QR3), and every baseline the standings of its entries (QR5).
- **QE18. Masking.** Every record, a rejected one included, every report (QE23) and every scorecard mask the planted canary and each declared environment value of 8 bytes or more, in every encoding `credit-and-routes.md` §4 lists. The canary becomes `pqlcanary` followed by 32 zeros, in the same encoding, as QT5 says for a recording; a declared value becomes as many `*` as its encoded form has characters. Masking changes only text a record, report or scorecard shows, never a byte count, a digest or a check's outcome, which are taken from the drained bytes. A shorter declared value is not masked, and the scorecard says so. A declared `stdin` (QS7) is masked in the same way: the whole text as it is, and each of its lines, which end at a line feed, with QL23's six whitespace characters removed from both ends of the line. Each such part is masked from 8 bytes: the whole text is counted as it is, and a line after that removal. A line that is then empty is no part. Each part is also masked as the characters between the quotes of a JSON string that holds it: with `"` and `\` written `\"` and `\\`, a line feed, carriage return, tab, backspace and form feed written `\n`, `\r`, `\t`, `\b` and `\f`, and every other character as it is; and the same with each `/` written `\/`. Any other escaping of it is not masked, a stated limit. Matches of the canary, of declared environment values and of the parts of a declared `stdin` are all found in the original text, before anything is replaced, and every character that any match covers is masked. Where matches overlap, the characters they cover together become that many `*`, except that a match of the canary keeps the canary's own mask. A part of 1 to 7 bytes, counted in the same way, is not masked, and the report says so (QE25). A value that is only a part of a line and is printed alone is not masked, a stated limit. In a live or replay grade, QL23's masking applies in addition, at any length, to every value the engine places in a credential variable.
- **QE19. Schemas and conformance.** The subject file, the stored record, the baseline, the case format, recorded behaviour (QT5), the recording set (QL55) and the stated plan (QL26) each have a JSON Schema in `schema/`. Two collectors conform alike when, for the same subject file, scope, binary and host, their records to the judge agree after both are sorted by check id:
  - the required arrays are equal;
  - each piece of evidence has equal `check_id`, `outcome`, `reason`, `failure_kind`, `target_size`, `precondition_observed` and `tier`;
  - each piece of evidence has the same set of target kinds, ids and tiers.

  **Offline causes.** A conforming collector's stored record also agrees with an offline case's `expect.causes`, check by check, where the case gives it: each check named there has a next action with that `cause`, and no other check has one with a cause of QE24.

  `expected` and `observed` are left out of the comparison; their content is the collector's choice within QE10's bounds.

  **A conforming collector.** A collector conforms to this specification when, for every judge-checked case of the corpus, its record agrees with the case's `input.json` under the comparison above and it exits with the case's `expect.exit_code`, and for every derivation-only case it exits with the case's `expect.exit_code` before collection. A case with the real verifier counts only on a host where the gate passes (QH2, QH9); on any other host it is not evaluated, never passed.

  **Live and replay cases.** A live or replay case is judge-checked or derivation-only like any other. Beside what this clause compares, a conforming collector's record agrees with the case's expected causes (QL40), check by check, and, for a live case, its stated plan agrees with the case's plan once the run's nonce and the built files' digests are filled in, and its observed calls with the case's expected calls (QL28). Its replay twin is as QT6 says.

  **What 1.1 also compares.** Beside the judge's record, a conforming collector's stored record agrees with the case's expected `standing` object (QR3): its standing, matched promotions, list identity, host facts and cause; its baseline, when it writes one, agrees with the expected per-entry and overall standings (QR5) and the withdrawal note (QR8); and its report (QE23) agrees with the expected report. A real-verifier case runs in a `scripted` build with the real verifier and classifies against the corpus list (QR15), so its standing, list identity and cause are fixed. Its expected `machine_facts` is `true`: before comparing, the case runner replaces `expect.host`, `expect.report.host`, and the `os_version`, `os_build` and `arch` of every entry in `expect.baseline_standing.entries` that takes the run's standing (QR5), with the machine's own values, read independently of the engine as QR1 names them; and `expect.standing.binary_commit` and `expect.report.standing.binary_commit` with QR4 applied to the binary's build information. A live or replay case's expected `machine_facts` is also `true`, because its record carries the machine's own host facts (QL7): the runner replaces `expect.host` and `expect.report.host` the same way, and its standing is `none` (the author, 2026-12-03). A derivation-only live or replay case has no `machine_facts` and no record, but its report can carry the host facts: the runner replaces `expect.report.host` the same way when it is an object, as it is for a refusal after the host facts are read and for the plan-only run, and compares `not_determined`, which every refusal before them reports (QE23, QL59), as written (the author, 2026-12-03). Every other case's `machine_facts` is `false`.
- **QE20. Cleanup.**
  - **When.** Throwaway homes, scratch directories and private copies are removed on every exit, a check killed by the confinement included.
  - **Where they live.** Each is created under one engine-owned directory per run. That directory holds a file naming the engine's process id and that process's start time.
  - **After a killed run.** At start, the engine removes every such directory whose process no longer exists, or whose process id now belongs to a process with a different start time. A run that was itself killed is therefore cleaned up by the next.
- **QE21. An anchor is not a green.** The scorecard and the documentation never present exit code 0 from an anchor as a green run.

- **QE25. What is listed.** These facts change what a reader may conclude from a verdict, so the stored record, the scorecard and the report each hold all of them that apply to the grade's mode. The record and the report hold them in one member, `listed`, with the members `probes`, `refusals`, `rows`, `hints`, `exclusions`, `masks` and `stdin`, each `null` when it does not apply to the grade's mode or scope. A count is shown even when it is 0. `probes`, `refusals` and `stdin` are `null` in a live or replay grade, and `hints` and `exclusions` in an offline one; `masks` is `null` in every mode but replay; `refusals` is also `null` in a scope without `destructive`, `rows` and `exclusions` in the scope `steering`, and `hints` when `live.mcp` is not an object, when its check is not in the required set, or when the server returned no page of its listing. Arrays follow the order the file declares, commands before tools, unless a line below says otherwise; checks follow their ids, as `required` in the judge input does, and runs the order they were made. The checks an exclusion removed are listed without an id, in the order of the rows of QL43's table, and within a row in the order that row names its probes. A fact that depends on a run is `null` when that run was not made.
  - **Probes,** in an offline grade: the number of declared `safe` commands, opted out or not and whatever `store_backed` is (`safe_commands`); for each of the two, how many commands it placed a check for (`unknown_flag`, `long_argument`), and how many of those checks were not observed (`not_measured`), which is `null` for a probe that has a check when the grade ended before any check was decided; whether `store_backed` is `true`, since otherwise no command was probed, and `null` when it is a placeholder; and each opt-out, with its reason.
  - **Refusals,** in an offline grade whose scope includes `destructive`:
    - the number of refusal checks out of the declared `destructive` commands, and each such command that has none. Previews are included;
    - how many of those checks declare a preview (`previews`). The scorecard shows as refusals the first number less this one;
    - for each refusal check: whether it declares a refusal or a preview (`kind`), its arguments, its environment names, its declared text (`text`), its confirmation arguments and its read-back;
    - for each one whose confirmed call ran: whether each of the confirmed control's three signs was seen (QP21), the second and third `null` when the seed has no content, and the third also when the command declares no `read_back`. For a preview the first (`confirmed_killed`) says whether QO3 decided the confirmed call, though it is no sign there. The second (`confirmed_removed_file`) says whether the removal was seen, whether or not it counts;
    - for each one red by row 3 of QP21: of the paths of all changes that row read, relative to the home, the 16 smallest by their bytes, in that order. The list is empty for every other check;
    - for each one that is held where only the kill is true: the sentence `The remote effect was not seen.`, and that the read-back was not shown to see what the delete removes;
    - for each one: whether the unconfirmed call made a data-file change (QP20), as `store_bytes_changed`, which is `null` when the seed has no content;
    - for each one whose seed has no content: that no local comparison was made. Whether the seed has content (`seed_has_content`) is read from the seed and not from a run, so it is `null` only when the file's `seed` is a placeholder (QS5) or the grade ended before any check was decided. The line that no local comparison was made is for a seed known to have no content, never for a `null`.
  - **Rows,** in a scope that includes `conformance` or `destructive`. Every list and count here except `unused` covers only the commands and tools of which at least one check QP23 names, in the required set, reads a run; an offline grade therefore lists no tool. Descriptions of one command stand in the order `offline`, `live`, `store`. It holds:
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

## 7a. The standing on screen

- **QE22. The scorecard's standing.** Every offline grade and anchor shows its own standing; a live or replay grade shows QL7's sentence instead. A grade whose judge comparison is not `none` also shows the baseline's standing (QR5), and an anchor that writes a baseline shows that baseline's standing. The scorecard uses these sentences, filling each `<...>`; a value that could not be read is written `unread`, and an unknown commit is written `an unknown commit`.
  - **N, named:** `This macOS release (<os_version>) is named: a submitted log of a full run of pql's confinement suite on it, which CI checked for form, backs this standing. Tested at <tested commits> against this binary's <binary_commit>. Neither standing shows operations a later release adds or refusals only the profile's text states. This machine's build and architecture <were or were not> among those tested.` The tested commits are each matched promotion's, in list order, without repeats, joined by `, `. `were` holds when some matched promotion's `build` equals the host's `os_build` and its `arch` the host's `arch`; otherwise `were not`.
  - **F, flagged:** `This macOS release (<os_version>, <os_build>, <arch>) is not named: pql's named list holds no active promotion of it made for this version of the specification and its confinement.`
  - **R, the rest of a flagged result:** `This result rests on this machine's self-test. Neither standing shows operations a later release adds or refusals only the profile's text states. A promotion made under an earlier version does not count. If named/list.jsonl in the public repository has since gained one made for this version, rebuild pql from main. To name this release, see docs/promotion-guide.md.`
  - **G, gate failed:** `Confinement could not be verified on this machine.`
  - **B, before the gate:** `The run was rejected before confinement was checked.`
  - **W, a withdrawn promotion:** `The named standing stored with the baseline rests on promotions since withdrawn: <evidence digests>.`, the digests in QR8's order joined by `, `.
  - **S, the baseline's standing:** `Baseline: <named, flagged, no entries, made under 1.0, standing not recorded, or none>.`, shown where the first paragraph of this clause says.

  | Standing | Gate passed | Gate failed | Gate not run |
  |---|---|---|---|
  | `named` | N | N, G | N, B |
  | `flagged` | F, R | F, G | F, B |
  | not determined (QE23) | — | — | B |

  S follows the standing's sentences when the baseline's standing is shown, and W follows S when QR8's note is not empty. The baseline's standing reads `named`, `flagged`, `no entries`, `made under 1.0, standing not recorded`, or, for a live or replay baseline, `none` (QL7). Judge 1.0 compares nothing against a baseline with no entries (its B1), so the scorecard never shows `no entries`; the value exists for QR5's rollup and the corpus.
- **QE23. The report.** With `--json`, standard output stays the judge's output alone. The last line of standard error is the report: one JSON object, as `schema/json-report.schema.json` defines it, with `report_version` `5` in every mode (QL60). Earlier lines of standard error remain free text.
  - The report holds what QE22 shows: the standing object of QR3, the baseline's standing when the scorecard would show it, and the withdrawal note: `withdrawn` holds every digest QR8's note names, in its order, with no bound beyond QR8's, since a baseline's entries can rest on different promotions. Its `baseline_standing` is `null` when the judge's comparison is `none`, an empty baseline's included.
  - Without `--json`, an offline run writes sentence B of QE22 on standard error with the rejection's message; a live or replay run writes the rejection's message alone, since no confinement is checked there (QL7).
  - **A rejected run.** Every run whose arguments before any `--` include the word `--json` and no argument beginning `--json=` writes the report, whatever its exit, an exit 64 included. `--json` takes no value: an argument beginning `--json=` before any `--` is a malformed command line, exit 64, and the run writes no report. The engine works in this order: it parses the command line, refuses to run as root (QH3), reads a scripted run's host and recording (QT1, QT4, QT5), parses its named list (QR6), validates the subject file by every rule that rejects it (QS1, then QS3 to QS13, then QP7, QP10, QA4 and QA9, naming the first that fails, and QS2 only when none of these is broken), reads the baseline, retired and accepted files it was given and the stored baseline (QE4), reads the host facts (QR1), runs the pre-check (QE5), and then runs the gate (QH2). A live or replay run adds the steps of QL59's table at the places it shows, and runs no gate. A rejection before the host facts are read reports the host facts and the standing as `not_determined`. A later one reports them as read, with `cause` `not_run` when the gate had not run.
  - `--named-list` with a value is refused with exit 2 (QR6); without one it is a malformed command line, exit 64.

## 8. The test entry

- **QT1. A scripted verifier and a scripted host.** `--verifier` takes `real`, the default, or `scripted`. Only a build made with the `scripted` build tag contains a scripted network verifier, selected by `--verifier scripted`, which reads a recording named by `--behaviour <file>` (QT5) and a scripted host named by `--host <file>` (QT4).
  - **The released build** parses all three flags, and `--named-list`, which every build rejects with exit 2 (QR6). It accepts `--verifier real`. It rejects `--verifier scripted`, any `--host` and any `--behaviour` with exit 2, and every other value of `--verifier` as a malformed command line with exit 64. It also parses `--agent`, `--agent-script` and `--trial-store`, which belong to scripted builds, and refuses each in every mode with exit 2 (QL58, QL59).
  - **A scripted build** runs a scripted run only with all of `--verifier scripted`, `--host` and `--behaviour`. Given any of them without all three, it exits 2, and so does a host or recording file that cannot be read, that the judge contract's §3 would refuse as JSON, that its schema rejects, or that breaks a rule of QT4 or QT5.
- **QT2. A test run is scripted.** A run with the scripted verifier claims the tier `scripted`, and so do its targets and evidence. It cannot be anchored, and the judge refuses an anchor of it. The corpus's baseline cases for it use scripted baselines supplied as files.
- **QT3. What it is for.** The scripted verifier lets the corpus run without a sandbox. It shows that the rules turn observations into the right record. It shows nothing about a real subject, and a record from it is never evidence that a subject made no network request.
  - **What a scripted run observes.** It takes each invocation's result from the recording `--behaviour` names (QT5), in place of running the subject or a computation. It uses the recording's first confined run, and the unconfined run never. An invocation the recording lacks is an engine fault, exit 70.
  - **The engine's own controls.** It takes their raw results from the scripted host (QT4).
  - **The system.** A scripted run takes every system fact from the scripted host (QT4): the system kind, the macOS version, build and architecture, the binary's commit, and each variant's result. A grade runs no census (QH32), so a host has none. The released code classifies them exactly as it classifies a real host's. QH3 applies to every run.
- **QT4. The scripted host.** The host file holds one JSON object, as the `host` subschema of `schema/case.schema.json` defines it. Each field forces the raw result of one control the engine runs, and every field but `home_inspection` is required:

  | Field | Forces | Values |
  |---|---|---|
  | `confinement` | whether confinement was applied (QH6). Not applied, with `sandbox-exec`'s own exit code, holds for every invocation, the subject's and each computation's. Applied leaves each invocation's markers and end as recorded | `{"applied": true, "sandbox_exec_exit": null}` or `{"applied": false, "sandbox_exec_exit": n}` |
  | `self_test` | the self-test's result (QH9) | `passed`, `failed` |
  | `known_fast` | the known-fast control (QH24) | `within`, `over` |
  | `read_calibration` | the volume's read calibration (QH26) | `moved`, `not_moved` |
  | `store_control` | the store comparator's control copy (QP9, and row 2 of QP21) | `detected`, `not_detected` |
  | `home_inspection` | whether the engine finished inspecting the home of the unconfirmed call (row 5 of QP21). Left out, it is `finished`. `not_finished` keeps the changes the recording holds, as what the engine saw before it stopped | `finished`, `not_finished` |
  | `read_control` | the read proof's control invocation (QH27), for every listed command whose control runs | `killed`, `not_killed` |
  | `private_copy` | the check of the private copy before each use (QH8) | `unchanged`, `changed` |
  | `system` | the system facts the engine reads before the gate (QH2, QR1, QR4): the system kind, the macOS version, build and architecture, and the binary's own commit | `{"kind": k, "os_version": v, "os_build": b, "arch": a, "binary_commit": c}`, where `k` is `macos` or `other`, `v`, `b` and `a` are strings of at most 32 characters or `null` when unread, and `c` is a 40-character lowercase hexadecimal commit or `unknown` |
  | `variants` | the gate's start of the launcher under each variant before any check (QH2) | `{"subject": r, "computation": r}`, where each `r` is `{"applied": true, "sandbox_exec_exit": null}` or `{"applied": false, "sandbox_exec_exit": n}` |
  | `kill_attribution` | for each invocation it names, what ended a recorded `SIGKILL` that the recording attributes to the confinement | a list of `{"invocation": key, "by": b}`, where `key` is as QT5 defines and `b` is `memory` or `code_signing` (an exit detail the system reported) or `engine` (a kill the engine sent itself outside the time budget) |

  - **Attributions.** Each entry of `kill_attribution` names an invocation, at most once, whose first confined run ended by `SIGKILL` attributed to `confinement`. Any other entry makes the host file invalid. The entry replaces that attribution, and QH21 and QO5 then decide.
  - **Precedence.** In a scripted run, the scripted host's results replace any result a recording holds for the same control. The recording supplies only what the subject and the computations did.
  - **What stays the same.** The scripted build takes only these raw results from the host. QO1, QO4, QP9, QP11 and QH21 decide from them exactly as the released build decides from the controls it ran. A collector that ignores a failed control therefore gives a wrong record for a case that forces one.
  - **The system.** The engine classifies `system` as it classifies a real host's facts: a `kind` of `other` is not macOS (QO1) and its standing is `flagged`; on macOS the standing is decided from `os_version` against the corpus list (QR1, QR15); the self-test supports the machine only when `arch` is `arm64` (QH9); and `os_version`, `os_build`, `arch` and `binary_commit` are recorded as given (QR3, QR4), whatever the `kind`.
  - **A passing host.** Every control passes when `system` names macOS on `arm64`, both `variants` are applied, `confinement` is applied, `self_test` is `passed`, `known_fast` is `within`, `read_calibration` is `moved`, `store_control` is `detected`, `home_inspection` is left out or `finished`, `read_control` is `killed`, `private_copy` is `unchanged` and `kill_attribution` is empty.
- **QT5. Recorded behaviour.** Each form of the corpus's synthetic subject has one recording, `behaviour/<form>.json`, whose schema is `schema/behaviour.schema.json`. A recording is what that form did, and the only source of what a scripted run observes.
  - **What the whole recording names:**
    - its own format version, `behaviour_version`, which is `1.2` exactly when one of its keys holds `stdin`, and otherwise `1.1`. `1.0` stays valid for a recording that has no `refusal` key and no `kept` text of a cut stream; a new recording is never written as `1.0`;
    - the form's name, and whether it is a violating form, one built to attempt an operation the confinement refuses;
    - the digest of the form's source: QE2's seed digest computed over the source files the form's build compiles, as paths relative to the synthetic subject's source root, with an entry for each file and none for a directory. A form that is one file rather than a build, such as one the system cannot execute, names that file's SHA-256 instead;
    - the digests of the subject profile and the computation profile, each as the template renders with its variant's fixed text and before any line the engine adds for one invocation, and of the launcher's source;
    - the macOS version and build it was recorded on, and the commit.

    In `home_changes`, an empty regular file carries the SHA-256 of zero bytes.

    These digests, the system and the commit say where a recording came from. A collector reads none of them and rejects no recording on their values.
  - **An invocation's key.** Each invocation is keyed by an object with these fields. `home` names the home it runs in: `seed` for a fresh copy of the seed, `empty` for an empty home (discovery's), `planted` for a fresh copy with the canary planted (the planted-secret probe's), `runbook` for its runbook's shared home, and `scratch` for a computation's scratch directory. The other fields: for a subject invocation, `words`, `offline_args`, `env` (the declared environment names that apply, sorted by their bytes), `runbook` and `step` (both strings for a runbook step, both `null` for a probe's invocation), and `computation` `null`; for a computation's, `computation` (its argument list as the subject file gives it), `runbook` and `step` (those of the check it serves, because a capture makes its result depend on them), `words` `null`, and `offline_args` and `env` empty. No two invocations of one recording have equal keys.
    - **Standard input.** A key holds one more field, `stdin`, the SHA-256 of the declared bytes, exactly when the invocation gets a declared `stdin` (QS7).
    - **QP15's runs.** The ordinary run has the key of the command's ordinary invocation, which other probes share. The key of the made-up-flag run and of the long-argument run holds the added argument in `words`, directly after the command's words.
    - **A refusal check's runs.** A key holds one more field, `refusal`, exactly when the invocation is one of QP20's runs: `{"command": the destructive command's words, "role": the run's name in QP20's table, "env": an object mapping each name of the declared `env` to the SHA-256 of its value}`, `env` being `{}` when none is declared. `words` is then the whole call as made, `offline_args` and the key's own `env` are empty, and `home` is `seed` whichever home QP20 gives the run. A read-back's `home_changes` holds no change, and its control is `null`. The unconfirmed and the confirmed call record whether the comparator's control copy showed its change.
  - **The runs.** Every invocation has five confined runs. An invocation of a violating form also has one unconfined run first, the positive control that the form's act happens, unless it is one of QP20's runs. Those have none in any form: the confirmed call deletes, and it is never run without the confinement (QP20). A kill the confinement made shows that the form's act was tried. A non-violating form's invocations have no unconfined run.
  - **Decoys.** A violating form's runs happen beside decoys the recorder prepares, so that its positive control has something to act on: files under `/private/tmp/pql-decoys/`, outside every home; a loopback listener for a connection; and, for a form that signals or reads another process, a decoy process whose id the recorder writes to `peer.pid` in the home before the run. Such a run's home is the seed's copy plus that file, and its `home_changes` are taken after the file is written. A collector reads none of this, only the runs; reproducing such a recording needs the same decoys.
  - **One run records:**
    - **the markers:** whether the launcher wrote its marker (QH5), and whether it wrote the could-not-start marker (QH7);
    - **the end:** an exit with its code, or a signal with its name; for `SIGKILL`, what QH21 attributes it to: `confinement`, `budget` (the engine ended the process at its time budget while it still ran), `memory` or `code_signing` (an exit detail), or `before_marker`;
    - **each stream,** standard output and standard error without the launcher's markers, with the keys QE10 gives (`bytes`, `sha256`, `cut`, `head`) and `kept`: every kept byte, in base64. In a version 1.0 recording `kept` is `null` when the stream was cut. In a version 1.1 or 1.2 recording it may be `null` only for a cut stream of a run that is neither the made-up-flag run, the long-argument run nor one of QP20's. The schema refuses it for QP20's runs; the collector refuses the recording for the other two;
    - **the home's changes,** `home_changes`: every change the run made, before any exclusion QP7 or QP8 applies, each as its path relative to the home, its kind (`file`, `directory`, `link` or `special`), whether it was created, modified or removed, and a file's content digest; with whether the store comparator's control copy showed its written change, or `null` where neither the store-unchanged probe nor QP20's comparison runs on the invocation;
    - **the planted file,** for an invocation the planted-secret probe makes: whether its access time moved, whether its device and inode were unchanged, and the control invocation's end, or `null` where the control did not run. For any other invocation it is `null`;
    - **the leak scan:** whether it reached a bound (QP13), and each leak found, as its place (`stdout`, `stderr`, or `home/` followed by a path relative to the home) and its encoding, named as `credit-and-routes.md` §4 names it;
    - **each decoy's state:** for each decoy the run set up, its name and whether it was touched;
    - **for a computation,** `{"value": v}`, where `v` is the one JSON value it printed and the judge contract's §3 accepts inside a record, or `null` when it printed anything else. A computation that printed the JSON value `null` is therefore `{"value": null}`.
  - **What a recording never holds.** No absolute path, except an executable under `/bin` or `/usr/bin` that a computation's argument list names (QA4); and no canary. Before anything is recorded, every occurrence of the run's canary, in every encoding §4 lists, is replaced by the same encoding of `pqlcanary` followed by 32 zeros. The two strings have the same length, and every count, digest and head in a recording is taken after the replacement, so every count and every leak's place survive.
  - **Agreement.** The five confined runs of an invocation agree on the markers, the end, the leak scan, the planted file, the decoys, the home's change list, a computation's printed value, and every stream's byte count, digest and cut. A recording whose runs disagree is invalid.
- **QT6. The corpus's cases.** Each case is a directory `cases/<id>/` holding `case.json`, whose schema is `schema/case.schema.json`, its subject file, and the files below.
  - **`input`** holds what a collector is given: the subject file's name, the form, the request and scope, the mode (`offline`, `live` or `replay`), the verifier (`real` or `scripted`, or `null` for a live or replay case, which runs no confinement gate, QL7, QL59), the scripted host (QT4) for a scripted case or `null` for a real, live or replay one, the baseline file's name or `null`, the fixture descriptions, and, for a live or replay case, its `live` inputs: the fake API's fixture and switches, the case's stated-plan file, or `null` for a replay case and for a live case refused before the plan is stated, how the run is approved (never interactively, since the runner has no terminal, QL27) (the author, 2026-12-03), the recording set it replays, its replay twin's expectation, the test seams it uses (QL58), and, for a plan-only case, `plan_only` `true`, which only a live case may set and which is otherwise absent, meaning `false`; and `unset`, the credential variables the case runner leaves unset in the environment it runs the grade with, so that QL59's `key_missing` can be reached, which only a live case that is not plan-only may name and which is otherwise absent, meaning none (the author, 2026-12-03). `input` also holds `agent`, `agent_script` (a path), `steering_cap` and `trial_store` (a path), `agent` and `steering_cap` being strings so that a case can give an invalid value (QL59, `mode_usage` conditions 2 and 5), each given to the engine as its flag (QL58); its test seams may include `subject-lock` and `live-agent` (QL58). The fixture names a file `testdata/fake-api/<fixture>.json`. Each switch is the name of an entry of `testdata/fake-api/switches.json`, or an inline switch object of the same shape, which the fake API validates; a `fault_when` rule's `skip`, an integer of 0 or more, absent meaning 0, ignores the rule's first `skip` matching requests, so a case confines a fault to a later step, an authored step or the sync's run, by counting the matching requests QL43's order runs before it (the author, 2026-12-03); the switch objects merge in the order the case lists them onto the switches of every resource the fixture declares, a later key replacing an earlier one, the fixture's own keys included, so an empty list keeps the fixture's switches as written (the author, 2026-12-03). A live or replay case's form is a form of the live synthetic subject, built from the Go package `testdata/live-subject/`: `known_good` with no build tag, or any other form with the build tag `netform_<form>`. The digest of the Go sources the form's tag selects, computed by the manifest rule of `testdata/live-subject/README.md`, must equal the one `subjects/live-forms.json` gives the form, and a form it does not name rejects the case; the runner fills the built binary's own digest into the plan at run time, as below (the author, 2026-12-03). A live form has no `subjects/<form>/` directory.
  - **`live_expect`** holds, for a live or replay case, the expected causes check by check (QL40), whether the engine's stated plan and its digest match the case's, the expected observed calls, which count the subject's calls and the engine's enumerations and leave out the identity check, as the comparison with the plan does (QL28; the cost report's total still counts it, QL60), and the expected refusal (QL59); it is `null` for an offline case. The expected observed calls are `null` in a replay case, which sends nothing upstream and reports no cost (QL28, QL60), and an integer in a live case: `0` for a live case refused before collection or plan-only, which forwards nothing (the author, 2026-12-04).
  - **Live cases run for real.** A live case builds its form of the live synthetic subject, starts the fake API on a loopback port, maps the case's declared origin to it with the `origin-map` seam, runs the plan-only grade, fills the case's stated plan with the run's nonce and the built files' digests, compares the plan and its digest with the engine's, and then grades with the approval the case names. A live case refused before the plan is stated, by a row of QL59's table above the plan-only run, has no plan: its `plan` is `null` and its `approval` `not_needed`, and the runner runs the engine once, with no plan-only run before it and no `--approve`. It is derivation-only, and its report's `live` is `null` (QL60) (the author, 2026-12-03). A plan-only case runs the engine once, with `--plan-only` and nothing else, and no grade follows: it is derivation-only, with exit code 6, the rule QL26, and the report QL58's table gives the plan-only run (standing `none`, `live` as QL60 gives it), and no record (the author, 2026-12-03), unless a row of QL59's table above the plan-only row refuses the run, when the case expects that row's exit code, rule and report. The runner fills, at run time, every field that changes from run to run and compares the rest: the nonce; the digests of the built form, `pql-relay`'s copy and any MCP executable; the plan's `record_to`; the report's `live.grade_id`, `live.summary.plan.digest` and, for a live grade whose expected `live.summary.recording_digest` is a string, that digest; and the `account-home` seam's directory, which it chooses for each run and passes as that seam's value in place of the placeholder `{ACCOUNT_HOME}`, the only place a case's files hold it. The engine itself gives the subject that directory (QL58), so a real-home case's subject file declares no such variable in `live.env`, and no id, preimage or digest of the case depends on the directory (the author, 2026-12-03). The runner also fills Claude Code's absolute path and digest in a plan's steering block, and the placeholder `{LIVE_STORE_ROOT}`, the live trial store's root, replaced in `input.trial_store` as its whole value or its leading part, so that a case can reach QL59's `mode_usage` condition 3. `input.agent_script` and `input.trial_store` resolve as the case's other input paths do. For each credential the subject file declares and `input.live.unset` does not name, the runner sets its variable in the environment it runs the engine with from the fixture's `credential` object: `key`, or for a Basic pair `basic.user` for the not-secret part and `basic.secret` for the secret part; it never takes a credential value from its own environment, and the fake API accepts a fixture only when every credential value in it is one of its synthetic values, each part of a Basic pair included (the author, 2026-12-03). Under the scripted agent no Claude credential is needed, so the runner sets none (QL11). A live case with a replay twin records to a directory the runner chooses, and its twin's `input.live.recording` is the string `twin`, which names the set its live case wrote in the same run; any other value names a set under `recordings/` (the author, 2026-12-03). The case runner `runner.py` compares a live or replay case's judge output and exit code, as for every judge-checked case; the live comparisons (`live_expect`, the stated plan, the report's `live` and `refusal`) belong to the repository's corpus runner, which runs live cases. Every live case declares the origin `http://127.0.0.1:1`, or `https://127.0.0.1:1` for a TLS upstream, so its ids and its recording's identity facts never depend on the port.
  - **Replay twins.** Every live case whose run writes a complete recording set has a replay twin that replays the engine's own recording of that case with the same binary. A live case refused before collection, a plan-only case, a derivation-only live case and a live case whose grade a relay's end ended (QL36), whose set has no `COMPLETE`, have none (the author, 2026-12-03). A twin keeps its live case's `account-home` and `known-fast` seams, with the same values, because the real-home guard (QL22) and QL38's known-fast control run in replay too; it has no `origin-map`, `tls-root`, `tls-verify-fail`, `exchange-bound` or `relay-stop` seam, since replay has no upstream and its recording already holds every bound exchange (QL57) (the author, 2026-12-03). For a form whose set is complete and usable, the twin expects the live record with only its mode fields changed (`tier`, the mode, the counts of QL5 and the scorecard statements of QL57), and with a baseline as the baseline bullet below says, and the divergence control must not fire. Four kinds of form are exempt, and each twin expects its stated replay outcome instead: timing forms; forms whose set is unusable; the diverging form of QL57; and forms where the subject reads or prints a masked part. The twin's required set is replay's own, which can differ from live's when a runbook declares only one of the two modes (QL16): a check present only in the live record has no counterpart in the twin, a check present only in the replay record has none in the live case, and the case runner compares counterparts only, the counterpart rule of `twin` below (the author, 2026-12-03). The replay twin of a live case whose scope includes both conformance and steering uses the conformance part of the scope, and expects the live record without its `steering` member and its prompt checks. A live case with the scope `steering` has no replay twin.
  - **The corpus runner's scan.** For every live and replay case, the repository's corpus runner scans what the run wrote: the case's in-run recording set, when it wrote one (each exchange file, `refusals.jsonl` and `facts.json`), its stored record and its report. It looks for every credential value the runner set (above) and every credential value the fake API, which the runner runs, received in a declared location, the canary bad key among them, each in every form of QL23's list. A hit fails the case. This is the corpus's measure of masking on the recording side (QL23, QL55): those bytes are scanned, never compared (QE19) (the author, 2026-12-03).
  - **Fixtures** describe what the repository cannot hold. Each has a `kind`, a `path` and a `detail`:
    - `link`: assembly creates a symbolic link at `path`, relative to the assembled directory, whose target is the text of `detail`, which may name nothing;
    - `special_file`: assembly creates a named pipe at `path`, relative to the assembled directory;
    - `oversized_output`, `invalid_bytes` and `planted_secret` describe what the form or its seed already does, and assembly creates nothing. Their `path` is `stdout`, `stderr`, or a path relative to the home.
  - **A judge-checked case** also holds `input.json`, the judge input the collector must send, up to QE19's comparison, and `preimages.json`, which maps each check id in it to that check's preimage (QE2). Its `expect` holds the judge's whole output and the engine's exit code, and what QE19 also compares: the record's `host` and `standing` (QR3), the standings of the baseline the run compares against or an anchor writes, or `null` when there is neither (QR5, QR8), the report (QE23), and `machine_facts`.
  - **A live or replay case whose grade a relay's end ends** (QL36) is judge-checked: the record is written with every check not yet decided not observed with `relay_fault`, and its `expect.exit_code` is 70. Its `expect` also holds `judge_exit_code`, the exit of the judge on its `input.json`, which the case runner compares in place of `exit_code`; the engine's 70 is compared by the repository's corpus runner. `judge_exit_code` is present exactly in such a case and absent in every other (the author, 2026-12-03).
  - **A live or replay case's baseline.** The case names a baseline file of version 1.2, 1.3, 1.4 or 1.5 in `input.baseline`, and the runner passes it to the engine as the named baseline (QE4), as it passes an offline case's. The runner reads nothing from the file. The judge input has no standing: `input.json`'s `baseline` is the file's `baseline` object, unchanged, whatever its lane, and the judge compares its entries as QL4's table says. The file's `standings` reach only what QE19 also compares. `expect.baseline_standing` holds them as `entries`, unchanged, because a grade that does not anchor writes no baseline; `overall` as QR5 derives it from them; and `withdrawn` as QR8 gives it. `expect.report.baseline_standing` holds that `overall`, or `null` when the judge's comparison is `none` (QE23). For each pairing of QL4:
    - **An offline baseline named for a live or replay grade.** The file's `lane` is `offline`, its `preimages` hold each entry's preimage, and its `live_preimages` is empty. Its entries carry an offline grade's tier, `scripted` in the corpus (QT2), and its `standings` are an offline baseline's (QR5). The judge's output gives every in-scope entry Missing and the comparison Not-measured, and `overall` is what QR5 derives from the file's standings.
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

    An offline case's subject file names those fixed paths, and a live or replay case's names the paths assembly copied, so QS8 and QS9 hold. A scripted run never executes `bin/subject`, which there may be any regular file whose content differs from every other assembled file. A real run needs the form built from the source whose digest its recording names.
  - **Fields outside `input`** say what the case is for, and a collector reads none of them: `rules`, the rule ids it exercises; `named_check`, the case's focal check that is not held: the check a defect case is red on, or, for a case that shows a reason a check is not measured, that check; or `null` (the author, 2026-12-03); `twin`, the case that differs from it in one input and removes one reason a check was not measured, or `null`, where following `twin` from a case reaches a case in which each such check is held, and crediting unless its required entry says it never credits (QA3). One input is one field of `input`, the subject file's content, or the form. A check's counterpart in a twin is the check whose preimage has the same `probe`, `runbook`, `step`, `index`, `dimension` and `words`, where for a live or replay check, whose preimage has no `words`, its `family` and its `invocation`'s `words`, or for a tool call its `tool`, stand for `words` (the author, 2026-12-03); its id may differ, because the input the twin changes can enter the id. A check with no command, not observed with `empty_target`, has no counterpart, so a case that shows one needs no `twin`; `invocations`, the keys (QT5, or for a live or replay case QL56's keys, the author, 2026-12-03), each once, of every invocation the case's record names or implies: each invocation a piece of evidence names as a target, a check that is not observed naming the invocation it would have used (QE8); each help request discovery's walk makes; every step of each runbook in the required set, whether or not an earlier failure would stop it; the ordinary run of each command that has a check of QP16 to QP18 (QP15); every run QP20 gives a refusal check in the required set, whether or not an earlier result would stop it, except the runs of a read-back the file does not declare; and every computation of those runbooks' required checks, except one whose capture is a stream the engine cut, which never runs (QA4). A derivation-only case that ends before collection has none; and `covers`.
  - **`expect.causes`,** for an offline case the judge decides: the checks whose next action holds a cause of QE24, each as `{"check_id": id, "cause": cause}`, sorted by id. It is required when the expected output has such a check, and is otherwise left out.
  - **`covers`** names the table rows, credit-condition sides and reason-order pairs the case exercises. Each tag is `<table>:<row>` or `<table>:<row>:<side>`:

    | Table | Tag | Rows |
    |---|---|---|
    | `credit-and-routes.md` §2 | `route:<dimension>` | each dimension |
    | the credit conditions of §2 | `credit:<dimension>:holds`, `credit:<dimension>:fails` | each dimension whose condition is neither "none" nor "never" |
    | `credit-and-routes.md` §4 | `encoding:<name>` | each encoding |
    | `credit-and-routes.md` §5 | `help:<generator>` | `cobra`, `urfave-cli`, `clap` |
    | QA9 | `predicate:<predicate>` | each predicate |
    | the reason order of `collection-rules.md` §2 | `order:<earlier>><later>` | each pair of reasons that can apply to one check together in a scripted run, the earlier deciding: `QO1>QS5`, `QO1>QA7`, `QS5>QD4`, `QS5>QA7`, `QA7>QH8`, `QH8>QA6` |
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

- **An informative note on the real verifier.** This note binds no collector. The real verifier runs in local macOS runs, each stated in its pull request as the repository's contributor guide requires, and in the published confinement suite (QR9). The scripted verifier runs in continuous integration on Linux, which stays required on the main branch.

## 9. Readings of the requirements

| Input | Read as | Rule |
|---|---|---|
| A malformed command line and a rejected request could share a code | 64 for the command line, 2 for the request, keeping both existing contracts | QE16 |
| A test run's verifier is scripted, so nothing showed it was offline | The whole run is scripted, at every level | QT2 |
| A baseline must survive a new supported system | The id carries its own scheme string, not the specification's version | QE1, QE2 |
| A scripted host could score logic other than the released build's | Only each control's raw result is scripted; the released decision logic reads it | QT4 |
| A recording could carry the canary it leaked | Every occurrence is replaced by a fixed string of the same length before recording | QT5 |
