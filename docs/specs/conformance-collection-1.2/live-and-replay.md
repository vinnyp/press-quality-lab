# Live and replay

**What this file covers.** How the engine grades a subject against its real API (`live`) and against a recording of a live grade (`replay`): the modes and their ids, what a version 1.1 subject file declares, how the subject is isolated without a confinement, how a live grade's cost is stated and approved, the relay that carries every API exchange, how remote failures are told from the subject's own, the families that run, how a recording set is written and replayed, and the command surface. The rules are family QL. How to read the rules, and what binds, is as `collection-rules.md` says: every numbered section here binds except the readings table of §12. §10 binds the repository and its workflows, not a collector.

**Where the other files still bind.** An offline grade (`--mode offline`, the default) is governed by the other files exactly as their text says, and by no rule here except QL1, QL6 and QL58 to QL60. A live or replay grade is governed by this file and by every rule of the other files that this file does not replace. Where a rule here and a rule elsewhere both speak to a live or replay grade, the rule here governs. QL8 lists every 1.1 rule that rests on the confinement and gives its live and replay reading.

**Terms.**
- **Live grade, replay grade.** A grade or anchor run with `--mode live` or `--mode replay`. "A live or replay grade" covers anchors too.
- **Upstream.** The declared origin and base path (QL10).
- **Relay.** The loopback HTTP server at the subject's base URL, run by `pql-relay`, `pql`'s companion executable (QL29).
- **Exchange.** One request the relay accepted and what it answered. A request the relay refuses before forwarding is not an exchange: it is kept as a refusal record (QL33).
- **Invocation.** A run of the subject's binary (a CLI invocation), a start of its MCP server up to the end of its tool listing (a server start), one MCP tool call (a tool call), or one request sequence the engine itself sends (an engine enumeration, QL52).
- **Request chain.** A request with its retries and the redirects the subject followed. A retry is a later request of the same invocation that matches it as replay matching does (QL56).
- **Answered.** An exchange of class `answered` (QL33).
- **Read command, writer.** A command or tool whose declared remote effect is `none` is a read command; one whose remote effect is `writes` is a remote writer (QL12).
- **Run-once writer.** A writer declared remote-safe once (QL15).
- **A decimal.** A cost written as a string of decimal digits with at most one `.`, which has a digit on each side, no sign, no exponent and no leading zero before another digit, in its shortest form: no trailing `0` after the `.`, and no `.` with nothing after it, so `0.06` and never `0.060`, `2` and never `2.0`. Costs are added, multiplied by whole numbers and compared exactly as decimals, never as binary floating point, and every result is written in shortest form.
- **A relative path.** A path relative to a base (the base path, or an invocation's segment) is the rest of the path after the base, without its leading `/`: under the base path `/v1`, the path `/v1/widgets/7` is `widgets/7`, and the base itself is the empty string.
- **Outstanding.** An upstream request is outstanding from the relay's first write of it upstream to the end of the relay's read of the upstream response body. The relay reads a whole response, within QL32's bounds, before it writes any of it to the subject, so how fast the subject reads never lengthens it.
- **Canonical.** A JSON value in the form of RFC 8785, encoded as UTF-8.

## 1. Modes, labels and ids

- **QL1. Modes and scopes.** The grade and anchor commands take `--mode`, separate from `--scope`: `offline` (the default), `live` or `replay` (R43).
  - Live and replay accept only the scopes `conformance` and `conformance+destructive`. Any other scope with a live or replay mode is a well-formed request rejected for its scope, exit 2 (QE16).
  - An unknown `--mode` value is a malformed command line, exit 64.
  - A flag that belongs to another mode is refused with exit 2, never ignored (QL58).
- **QL2. Tiers.** A live or replay grade claims the tier `live` (R44). Every target and every piece of evidence of a live grade carries `live`. Every target and every piece of evidence of a replay grade carries `replay`. No live or replay invocation applies an offline setting (QS7), so QE9's `offline` tier never arises there.
- **QL3. Live and replay ids.** A live or replay check's id is the lowercase hexadecimal SHA-256 of its canonical preimage, as QE2 says, with the scheme `pql-check-id-live-1`, which the offline grade never uses (R45). Live and replay share the scheme, so one check has one id in both. The preimage has exactly these keys:

  | Key | Value |
  |---|---|
  | `scheme` | `"pql-check-id-live-1"` |
  | `family` | for a generated check, its family: `discovery`, `bare`, `byte_bound`, `exit_codes`, `store_unchanged`, `determinism`, `source_label`, `error_path`, `mcp`, `sync` or `key_leak`; for an authored check, `null` |
  | `probe` | for a generated check, its kind within its family (QL43's table); for an authored check, `null` |
  | `runbook`, `step`, `index`, `earlier` | as QE2, for an authored check of an offline-section runbook declared for the mode or of a live runbook (QL16); `null`, `null`, `null` and `[]` for a generated check |
  | `dimension`, `predicate`, `path` | as QE2 |
  | `invocation` | the invocation the check judges: `{"words": w, "args": a}` for a CLI invocation, where for a generated probe `w` is the command's words and `a` its declared live arguments (QL12), and for an authored step `w` is the step's words, its arguments included, and `a` is `[]`; a writer's per-grade argument is appended to `a` as `F={PER_GRADE}` (QL12). For a tool call it is `{"tool": n, "arguments": v}`, where `v` is the canonical arguments, a per-grade argument holding the string `{PER_GRADE}`. A check that judges several runs of one command or tool (determinism, the forced budget) carries that command's or tool's invocation; the source label's store run carries the command's, not the sync's. It is `null` for discovery, the MCP `start` and `listing` checks, the sync family and the key-leak probe |
  | `env` | as QE2: each name of the live declared environment (QL18), mapped to its value's digest |
  | `budget_seconds` | the invocation's budget, or `null` as QE2 says |
  | `seed`, `store`, `bookkeeping` | as QE2 |
  | `origin`, `base_path` | the declared upstream origin and base path (QL10) |
  | `volatile` | an array with one entry for each command or tool among the check's invocations that declares at least one volatile part, in the order of the check's invocations, each once: `{"invocation": {"words": w} or {"tool": n}, "request": [...], "response": [...], "output": [...]}`, each list as the subject file gives it (QL14); `[]` when none declares one |
  | `parameters` | the family's parameters (QL43); for an authored check, `{"exit_codes": its own exit codes, or null, "expects_truncation": its flag, "compares": its `compares` (QL39)}` |
  | `expected` | QE2's expected source, `null` for a generated check, with one more key, `reads`: for a computed expected value, the step names its computation reads (QL45), and `[]` for a literal. A precondition's computation carries its own `reads` beside its `argv` (`schema/baseline.schema.json`) |

  - **What never enters a live id.** No credential value and no digest of one; not the base-URL setting's value; not the relay's port, path prefix or segments; not the value a writer's per-grade argument takes (QL12), which enters as the string `{PER_GRADE}`; and not `pql-relay`'s digest. Credential variable names and locations do not enter either (R45).
  - **Placement fixes the ids.** Every id is fixed from the subject file before collection (R21). Two live grades of one subject file give the same ids. A replay grade of a recording made from that subject file gives the same ids again.
  - **A placeholder** enters a live preimage as the parsed placeholder object, as QE2 says.
- **QL4. Lanes and baselines.** The engine keeps one baseline lane per mode (R46):
  - offline baselines in the lane QE4 already uses;
  - live baselines in the lane `live`;
  - replay baselines in the lane `replay/<digest>`, one for each recording set, named by the set's content digest (QL55).

  Automatic selection (QE4) reads only the grade's own lane, and for replay only the lane of the set the grade replays. A baseline the user names from another lane has one stated outcome for each pairing, read from judge 1.0 and never decided by the engine:

  | Named baseline | Grade | Outcome |
  |---|---|---|
  | offline | live or replay | the id schemes differ, so every in-scope entry is Missing (judge E1), and the comparison is Not-measured (judge R2) |
  | live or replay | offline | as above |
  | live | replay | ids are shared but the stored tiers differ (`live` against `replay`), so every entry whose check is observed is Not compared (judge E2) |
  | replay of any set | live | as the row above |
  | replay of set A | replay of set A | compared as any baseline |
  | replay of set A | replay of set B | refused before collection, exit 2, with the next action to name a baseline of the set being replayed or none (QL59) |

  A live or replay baseline names its lane in `lane` and stores each check's preimage, in QL3's form, under `live_preimages`; its `preimages` is empty. An offline baseline's lane is `offline` and its `live_preimages` is empty. The scorecard names the baseline's lane, and for a replay baseline its set's digest. Live and replay grades may be anchored under the judge's rules. An anchor of a live grade writes the `live` lane; an anchor of a replay grade writes its set's lane.
  - **Carried standings.** When an anchor replaces a baseline of version 1.1 or 1.2, every entry it does not re-measure keeps the standing it had. An entry carried from a 1.0 baseline keeps `made_under_1_0` (QR5).
  - **What a live entry carries.** Every live record and every live baseline entry carries the grade id of the live grade that measured it, and the content digest of the recording set that grade wrote, or `null` when it wrote none (QL24, QL25). A replay baseline entry carries `null` for both, because its lane names its set; a replay record carries the grade id `null` and the digest of the set it replayed.
- **QL5. What a live or replay record states.** Every live and replay stored record and scorecard states (R47):
  - the mode, in the record's `mode`;
  - in the record's `statements`, that the filesystem was not confined and the home was set by environment only, and that traffic bypassing the base URL was not observed, except by QL35's signals;
  - in the record's `summary`: from the judge's output, for each family, how many checks were judged (Held or Failed) and how many were not measured (Unobserved), and the same for the authored checks; for each of the four behaviours of QL50, how many qualifying checks it has in that grade and how many of them were judged; how many exchanges were recorded, by class; and how many refusal records were kept, by the rule that refused them (QL33). Each list names each family, behaviour, class or rule at most once, in the order of QL3's family list, QL50, QL33's classes and QL33's refusal rules, and leaves out a zero count;
  - for a live grade, the cost report of QL28 in the summary; for a replay grade, the statements of QL57 in `statements`.

  These counts are read from the judge's per-check results and from the record; nothing here decides or recomputes an outcome, and none of it enters the judge's input.
- **QL6. The offline grade is unchanged.** An offline grade under 1.2 decides the same outcomes, ids and exit codes as 1.1's offline grade, for every runbook of the offline section, which always runs offline (R48, QL16). Its record and report take 1.2's versions (QL60).
  - A subject file's `live` section (QL9) does nothing in an offline grade: no rule of the other files reads it, and no offline preimage carries any of it.
  - A version 1.0 file moved to version 1.1, with a `live` section added and nothing else changed, keeps every offline check id.
  - R16's default-grade guarantee and AE9 still hold.
- **QL7. No confinement standing.** A live or replay grade runs with no confinement and on any operating system (R49).
  - QO1 does not apply, and QR1's `named` and `flagged` do not apply. The grade's standing is the value `none`, which says that no confinement standing applies. Its record, its baseline entries, its scorecard and its report carry `none` (QL60). The host facts of QR1 are still read and recorded.
  - QH3 still applies: the engine refuses to run as root, exit 70.
  - QE22's sentences are not shown for a live or replay grade. In their place the scorecard shows: `This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only.`
- **QL8. Rules that rest on the confinement.** Each 1.1 rule that rests on the confinement has this live and replay reading (R49). "Control" names what stands in for it; "Limit" says that nothing does and the scorecard says so.

  | Rule | Live and replay reading |
  |---|---|
  | QA1 | Control: observed values still come only from running the subject's binary, from its private copy (QL21); nothing is read from the store in place of running it. Values a computation reads come from recorded exchanges and the pristine seed only (QL45). |
  | QA4 | Limit: a computation runs unconfined with the user's privileges (QL45); that it reaches no network is its author's claim. It still runs without a shell, in its own scratch directory and `HOME`, with no credential. |
  | QA5 | Control: the warning is extended to say that the subject and the computations run unconfined, and in live with the real key (QL45). |
  | QA6 | Applies with QO6's live reading below. |
  | QD2 | Control: help runs in an empty fresh home with no credential, against a relay that forwards nothing (QL44). |
  | QD6 | Limit: a CLI that ignores a help request runs that command's action unconfined, in an empty home, with no credential, and any request it makes is refused by the relay and makes discovery not-measured (QL44). Writes it makes outside the home are not seen. |
  | QO3 | Does not apply: nothing is killed for a refused operation. |
  | QO4 | Replaced by QL38: the budget is extended by the relay's intervals, and the unconfined known-fast control stands in for QH24. |
  | QO6 | A computation that could not start, ended by a signal, or was ended by the engine at its budget or outside it, is `computation_failed`. |
  | QP10 to QP13 | Do not run in live or replay: the key-leak probe replaces them (QL47). |
  | QH2, QH4 to QH7 | Do not apply: there is no profile, no `sandbox-exec` and no marker. A process that cannot be started is `could_not_start` (QO2). |
  | QH3 | Applies unchanged. |
  | QH8 | Control: the binary and any MCP executable run from private copies, checked against the approved digests before each run (QL21). |
  | QH9, QH10, QH11 | Do not apply: there is no self-test and no profile. |
  | QH12 | Replaced by QL21's environment, built from nothing with its own allowlist. |
  | QH13 | Control: every process starts in a new session with no controlling terminal; a CLI invocation reads standard input from the null device; an MCP server reads it from the engine's pipe; no descriptor is open beyond the three standard streams. |
  | QH14 | Control: QL21's fresh homes, one per invocation of a probe and one per runbook. |
  | QH15 to QH17 | Limit: nothing refuses a path, service or file, and nothing stops a computation from running or reading the subject's binary or its copy. QS12 still rejects a file whose computation or declared file has the binary's content. |
  | QH18, QH19, QH23 | Control: each invocation's process group is ended when the invocation ends; a descendant that leaves its group outlives it, a stated limit (QL34). |
  | QH20 | Limit: a computation's network is not refused (QA4 above). |
  | QH21, QH22 | Do not apply: no kill is the confinement's. A `SIGKILL` the engine did not send, at any time, is a crash (QO5). |
  | QH24 | Control: an unconfined known-fast control (QL38). |
  | QH25 | Control: used homes are inspected for the key-leak scan without following a link, opening a special file or reading past a bound (QL47). |
  | QH26, QH27 | Replaced: the proof of a read is the relay seeing the supplied key go out (QL47). |
  | QD2's budget, QS6, QS9, QS10, QS11, QP1 to QP9, QA2, QA3, QA7 to QA9, QE2 to QE11 | Apply as this file extends them. |

## 2. The subject file

- **QL9. Version 1.1.** A subject file of version `1.1` holds every field of version 1.0 and one more, `live`, an object holding every live declaration (R50). A version 1.0 file has no `live` section. Collection 1.2 reads both versions: either may be graded offline, and only a version 1.1 file may be graded live or replayed. A live or replay grade of a version 1.0 file is refused before anything runs, exit 2.
  - Every live declaration sits in `live`, identified by command words, tool name and runbook name, so no object an offline preimage hashes holds one (QL6).
  - `schema/subject-file.schema.json` defines both versions.
  - The rules of `collection-rules.md` §1 apply to a version 1.1 file as written, and these rules add to them. A rule of §1 that rejects a file rejects it in every mode. For a version 1.1 file, QS5's list of places a placeholder may stand also holds each `live` value that QL10 to QL18 say may be a placeholder; a placeholder anywhere else in `live` rejects the file.
- **QL10. The base URL and the upstream.** The `live` section declares (R51):
  - `base_url`: `{"env": NAME}`, the environment variable through which both the CLI and its MCP server take their API base URL. The engine sets it to the relay's URL for the invocation (QL29). A subject whose base URL cannot be set through one environment variable cannot be graded live; this is a stated limit.
  - `origin`: the upstream origin, `https://` followed by a host name or a bracketed IPv6 literal and an optional port, with no path, query, fragment or user information. One exception: a loopback `http` origin, `http://127.0.0.1:<port>` or `http://[::1]:<port>` written as a literal address, never a name, is accepted only for the repository's fake API, and only when both of these hold before the subject starts:
    - every credential value the grade supplies is one of the repository's synthetic values: a value that begins `pql-synthetic-`, or a canary the engine made (QL11);
    - the origin answers the fake API's identity check: a `GET` of the path `/.well-known/pql-fake-api-identity` on the origin, sent with no credential through the relay's own transport (QL30), answered with status 200 and a body of exactly the 23 bytes `pql-fake-api-identity-1`.

    In replay, the identity facts the recording set holds (QL55) stand in for the check, and no request is sent.
  - `base_path`: the path under the origin that every API request of the subject must stay inside: `/` or a path that begins with `/`, does not end with `/`, and has no empty, `.` or `..` segment and no percent sign.

  A live or replay grade of a file whose `base_url`, `origin` or `base_path` is missing or a placeholder is refused before anything runs, exit 2. A grade whose loopback `http` origin fails either condition is refused the same way.
- **QL11. Credentials.** `live.credentials` lists each credential the subject reads (R52). Each entry gives:
  - `env`: the environment variable that carries it, or a placeholder;
  - `location`: where it travels in a request: `{"header": H, "scheme": S}`, the header `H` with the value written after the scheme word `S` and one space, or `S` `null` for the bare value; `{"query": Q}`, the query parameter `Q`; or `{"cookie": C}`, the cookie `C` in the `Cookie` header. **A Basic pair:** a not-secret entry whose `part_of` names a secret entry may share that entry's location only when it is `{"header": "Authorization", "scheme": "Basic"}`; the header then carries `Basic`, one space, and the standard base64, with padding, of the not-secret value, `:` and the secret value;
  - `secret`: `true`, or `false` for a part of a composite credential that is not secret, such as a Basic-auth user name. A part marked not secret is masked but never scanned as a leak (QL23, QL47);
  - `part_of`: `null`, or for a composite credential the `env` of the entry it combines with;
  - `form`: the key's form, `{"prefix": p, "length": n, "alphabet": a}`, where `p` is a literal prefix of at most 32 characters, `n` the whole value's length in characters, from the prefix's length plus 1 to 512 (bounds that hold every key format of the common secret shapes of QL47 with room to spare), and `a` one of `alnum` (A to Z, a to z, 0 to 9), `alnum-lower`, `hex-lower`, `hex-upper`, `base64url` (alnum plus `-` and `_`) and `digits`; or a placeholder.

  Each of these rejects the file:
  - a credential `env` that the declared environment of QS7 or of `live.env` (QL18) also sets;
  - a credential `env` that QL21 sets or never passes;
  - two entries with the same `env`, or two with the same location other than a Basic pair;
  - a `part_of` that names no secret entry.

  A missing name is a placeholder. In a live grade other than the plan-only run, a named variable that is unset or empty in `pql`'s own environment stops the grade before the stated plan is shown, exit 2 (QL59); the plan-only run and a replay grade need no value. The engine reads the value once, before the nonce is consumed.
  - **Canaries.** Every canary follows the declared form: the prefix, then characters drawn uniformly from the alphabet by a cryptographic random source, to the declared length. In replay the engine supplies a canary in place of every credential, secret or not, each of its own declared form (QL57). The canary bad key of QL49 is a second canary, distinct from every other value the grade supplies; at the real API it is a failed login on the owner's account, which the stated plan says (QL26). A form whose random part has fewer than 64 bits makes the engine's canaries guessable, and the canary bad key could then match another account's key, a stated limit.
  - **Response credentials.** `live.response_credentials` lists the response parts in which the API issues a credential the subject may send back, such as a session token: a body part, as QL14 writes one, or `{"header": H}`, a response header. Each is always masked (QL23), and QL33 reads it.
- **QL12. Commands and tools.** `live.commands` holds one entry for each declared command (QS6) the subject file lets run live, keyed by its `words`, and `live.mcp.tools` one entry for each MCP tool (R53). Each gives:
  - `remote_effect`: `none` or `writes`;
  - `remote_safe`: for a writer, `true`, `false` or `once`; `null` for a command with no remote effect;
  - `local_writes`: whether a live run may write the store, separately from the offline `writes` flag;
  - `calls`: `null` when it never reaches the API, or `{"min": m, "max": x}` per invocation, with `1 <= x <= 65,536`, QL32's bound on a grade's exchanges, and `0 <= m <= x`. It reaches the API exactly when `calls` is an object;
  - `cost_per_call`: a decimal, in the one unit `live.cost_unit` declares for the whole file;
  - `network_down`: `fails` or `store`, what it does when the network is down;
  - `fallback`: `[]`, `["server_error"]`, `["rate_limit"]` or both, the remote failures it falls back to the store on;
  - `needs_credential`: whether it needs the credential;
  - `per_grade_arg`: for a remote writer, `null`, or where the engine places a fresh value for each grade, `pql-` followed by 32 lowercase hexadecimal digits from a cryptographic source, one value per writer, fixed for the grade: for a command `{"flag": F}`, passed as `F=<value>` after its live arguments; for a tool `{"argument": a}`, which sets the tool's argument `a` to the value as a JSON string;
  - `live_args`: the arguments its generated probes pass in live and replay, appended after its words; QS7's offline settings never apply there;
  - `store_only_args`: for a read command, `null` or the arguments that make it read the store alone;
  - `prints_source`: whether it prints the source field of QL18;
  - its volatile parts, link parts and end-of-data marker (QL14).

  `network_down`, `fallback`, `live_args`, `store_only_args` and `prints_source` belong to commands only. A command's budget is its QS6 `budget_seconds`. A tool entry also gives its own `budget_seconds`, from 1 to 3,600; its valid `arguments`; its `invalid_arguments` (QL48), or `null` when it has none to send; and its `result_bound` in bytes, from 1 to 1,048,576, or `null`. Why 3,600: an hour is longer than any single call an attended grade should wait on, and a tool that needs more is not one an agent can use.
  - **Placeholders.** `remote_effect`, `remote_safe`, `local_writes`, `calls`, `cost_per_call`, `needs_credential`, `network_down` and `prints_source` may each be a placeholder; no other value of an entry may. A command or tool with an unfilled declaration never runs live, except for its help during discovery, and every check that would run it is not observed with `placeholder_unfilled`.
  - **Remote-safe.** A writer is remote-safe only when its effect stays within data the owner's account controls, notifies no one else, and, with its per-grade argument filled, is the same with the same success when repeated within a grade and in a later grade. A writer whose effect differs on repeat within a grade may be declared `once` (QL15); it must still give the same success in a later grade. The engine cannot check either claim; it is the author's.
  - **Rejected.** A `live.commands` key that names no declared command, a tool listed twice, `calls.min` above `calls.max`, `remote_safe` set for a command with no remote effect or `null` for a writer, a `per_grade_arg` on a command or tool with no remote effect, or `store_only_args` on a writer, rejects the file.
  - A declared command with no `live.commands` entry never runs live, except for its help, and its generated checks are not observed with `placeholder_unfilled`. `pql create` writes an entry for every command (QL19).
- **QL13. The MCP server.** `live.mcp` is `"none"` when the subject has no MCP surface, a placeholder, or an object that declares (R54):
  - `executable`: `null` to start the server from the subject's binary, or a path, relative to the subject file's directory, of a separate MCP executable (LKD24). It is checked as QS8 checks the binary, copied, digested and approved like the binary (QL21, QL27);
  - `args`: the argument list that starts the server over stdio, without a shell;
  - `revision`: `null`, or one of the revisions of QL48 that the client then sends alone;
  - `calls_per_start`: the API calls a server start makes before its tool listing ends, `{"min": m, "max": x}` with `0 <= m <= x <= 65,536`;
  - `start_budget_seconds`: from 1 to 60. Why 60: a server that takes more than a minute to list its tools is not one an agent waits for;
  - `tools`: the tools of QL12, at most 128;
  - `output_budget`: QL48's declaration, `"none"`, or a placeholder.

  When `live.mcp` is a placeholder, every MCP check is not observed with `placeholder_unfilled`. When it is `"none"`, the MCP family places no check, and the scorecard says so.
- **QL14. Volatile parts, links, markers and pacing.** A command or tool may declare, in `volatile` (R55):
  - `request`: request parts replay matching ignores. Each is `{"query": name}`, `{"body": pointer}` or `{"path": i}`, the `i`th segment of the path relative to the base path, from 0. A volatile path segment is replaced by the string `{VOLATILE}`, never deleted, so `a/X/c` never matches `a/c`;
  - `response`: response body parts that exchange equality ignores (QL39);
  - `output`: output parts that output comparison ignores (QL53). Each is `{"pointer": p}`, a part of standard output read as one JSON value, or `{"pattern": r}`, an RE2 regular expression of at most 256 bytes whose every match in the output is replaced by the string `{VOLATILE}` before comparison.

  It may also declare `links`, the response parts the subject follows as links (QL35, QL52), and `end_marker`, `null` or `{"pointer": p, "value": v}`, the response part and JSON value that mark the last page of a paged response.
  - **A part pointer** is a JSON Pointer (RFC 6901) in which a reference token `*` matches every item of an array and every member of an object at that level. A member literally named `*` cannot be named; this is a stated limit. A pointer into a body that is not one JSON value names nothing.
  - **Per-grade values.** Before it matches or asserts on a request, the engine replaces every occurrence of a per-grade value (QL12) in the request's path, query and body, in each form of QL23's list, with the string `{PER_GRADE}`. A per-grade value is never declared volatile and never enters `volatile` (QL3).
  - A volatile part enters the ids of exactly the checks whose invocations are of that command or tool (QL3). The scorecard lists every declared volatile part.
  - `live.pacing_ms`: `null`, or a whole number of milliseconds from 1 to 60,000 that the relay waits between the end of one forwarded upstream request and the start of the next, across the whole grade. Pacing time counts as the relay's own time (QL38). Why 60,000: a minute between calls meets the strictest published per-minute rate limit, and anything slower makes a grade impractical.
- **QL15. Writers that do not run.** A remote writer or tool declared `remote_safe: false` never runs, in any family (R56). A help request from discovery, made with no credential against the refusing relay of QL44, is not a run.
  - No check of a runbook that uses such a writer is in the live or replay required set, and no generated check whose only target is such a writer or tool is. The scorecard lists each of those checks and why.
  - A command classed `destructive` still runs only in a scope that includes `destructive` (R16).
  - **A run-once writer** runs once per grade: in the first runbook, in declared order, that is in the grade's required set and uses it, if one does; otherwise in the first generated probe, in QL43's order, that needs it and whose run is forwarded upstream. Of the error-path arms (QL49), the injected 429 and 5xx arms forward the requests after the fault, so they repeat the write; the key-unset and closed-port arms forward nothing, and the canary arm forwards one request with a rejected key, so none of those three is a repeat. Every generated check that reads only that invocation's streams, exit and home is judged on that one run. Every other check that would repeat it leaves the live and replay required set and is listed on the scorecard, as for a writer that is not remote-safe.
- **QL16. Runbooks and their modes.** Each runbook declares the modes it runs in (R91).
  - A runbook of the offline section (§5 of `collection-rules.md`) always runs offline, as in 1.1. An entry `{"runbook": name, "modes": m}` in `live.modes`, where `m` is a list drawn from `live` and `replay` with no repeat, makes it run in those modes too.
  - `live.runbooks` holds runbooks that run only in live, only in replay, or in both, as their own `modes` list, drawn from `live` and `replay`, says. Their names and the offline section's are unique together (QS10). Their steps and checks follow §5 of `collection-rules.md`, with these additions:
    - a step's `call` is either a CLI call, `{"words": w}`, or a tool call, `{"tool": n, "arguments": v}`, where `n` names a declared tool and `v` is a JSON object;
    - a check may use the request predicates of QL46;
    - a computation, of an expected value or a precondition, may read the recorded exchanges of the steps its `reads` names (QL45), each a step of the same runbook at or before the check's own step; any other name rejects the file. Its `budget_seconds` is from 1 to 600, the bound an offline computation already has;
    - every check states `expects_truncation`, `true` only for a check on `completeness-signaling` whose expected value is the subject's truncation signal (QL45);
    - every check states `compares`, `null` or the two steps whose exchanges it relies on being equal (QL39).
  - A runbook that is not declared for a mode is outside that mode's required set. The scorecard lists the runbooks left out of the grade and why.
  - A runbook that names a writer declared not remote-safe is outside every live and replay required set (QL15).
  - A `live.modes` entry that names no offline-section runbook, or two entries for one runbook, rejects the file.
- **QL17. Sync declarations.** `live.sync` is `"none"` when the subject has no sync, a placeholder, or the object R99 lists (QL52). A missing declaration is `placeholder_unfilled`. Within the object, `search` and `count` may each be `"absent"`; a declared absence means that check is not placed, and the scorecard lists it.
- **QL18. Other live declarations.** The `live` section also declares:
  - `cost_unit`: the one unit of every `cost_per_call`, a string of 1 to 16 characters from A to Z, a to z and `_`, or a placeholder;
  - `store_env`: `null`, or an environment variable the engine sets to the absolute path of the declared store inside the invocation's home;
  - `store_max_bytes`: the store's largest expected size in bytes, from 0 to 1,073,741,824, or a placeholder (QL47); 1 GiB is the recording set's own bound (QL32), so the leak scan never reads more than the grade could record;
  - `config_paths`: the config paths, relative to the home, that the real-home guard compares (QL22);
  - `key_file`: `null`, a placeholder, or `{"path": p, "form": "plain"}`, the one file, relative to the home, where the CLI keeps its key (QL47);
  - `source_field`: `"none"`, a placeholder, or `{"pointer": p, "remote": a, "store": b}`, where the subject's standard output read as one JSON value carries its source at `p`, with the JSON value `a` for the remote source and `b` for the store (QL53);
  - `env`: the live declared environment, an object mapping names to literal strings, which applies to every live and replay invocation of the subject. QS7's offline settings never apply there (R71). Its values are masked as QE18 masks a declared value, and enter ids only as digests (QL3). A name QL21 sets or never passes, or a credential's `env`, rejects the file;
  - `personal_args`: arguments that expose personal data, each one argument token. No generated probe passes any of them (R60): a command's `live_args` or `store_only_args`, the sync family's `store_only_args`, or a tool's `arguments` or `invalid_arguments`, that holds one, as a whole token, as the part of a token before `=`, or, for a tool, as an argument name equal to it with its leading hyphens removed, rejects the file. The scorecard lists them.
- **QL19. What `pql create` writes.** For a version 1.1 file, `pql create` writes the `live` section with a placeholder for every value it cannot know (R50), each a sentence saying what belongs there and why a live grade needs it, and a `live.commands` entry for every command it declares. It writes no credential value.
- **QL20. Bounds on the live section.** Each of these rejects a version 1.1 file before collection:
  - more than 128 `live.commands` entries whose `calls` is not `null`;
  - more than 128 tools;
  - more than 64 volatile parts or links on one command or tool, or more than 1,024 in the file;
  - more than 16 credentials;
  - a `calls.max` or `calls_per_start.max` above 65,536;
  - a live runbook check count that, added to the offline runbooks' checks, passes QS11's 2,048;
  - any value QL9 to QL18 bound, outside its bound.

  **Why these counts.** 128 commands and 128 tools are four times the largest printed CLI the project grades; 16 credentials hold every composite scheme a common API client uses several times over; 64 volatile parts or links on one command and 1,024 in the file leave room for every field of a typical JSON record while keeping each preimage small (QE10). None comes from a real subject.

  **Why this fits the judge's cap.** QE10's arithmetic, recomputed for 1.2's largest live required set: 2,048 authored checks; three probes with one check per command for 512 commands (1,536); five error-path arms, determinism and two source-label checks for at most 128 commands that reach the API (1,024); for at most 128 tools, four MCP checks each (512), plus the start, listing and forced-budget checks (3); seven sync checks; discovery, bare invocation and the key-leak probe (3). That is 5,133 checks. At about 2 KiB each across `required`, evidence and baseline entry, names and targets included, an estimate as QE10's is, they take under 10.1 MiB; with QE10's 4 MiB of values and 1,024 markers, a record stays under 14.3 MiB, inside QE10's last bound of 15 MiB and the judge contract's 16 MiB. Discovery's help requests stay within QD2's bounds as in 1.1.

## 3. Isolation, credentials and privacy

- **QL21. The environment.** The engine builds each process's environment from nothing, each name once (R57):

  | Variable | Value |
  |---|---|
  | `HOME` | a fresh throwaway home, mode 0700 |
  | `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME`, `XDG_STATE_HOME` | `<home>/.config`, `<home>/.local/share`, `<home>/.cache`, `<home>/.local/state` |
  | `TMPDIR` | `<home>/.pql-tmp/` |
  | `PATH` | `/usr/bin:/bin` |
  | `LANG`, `LC_ALL` | `C` |
  | `TZ` | `UTC` |
  | `__CF_USER_TEXT_ENCODING` | on macOS only, as QH12 sets it |

  It then adds the store path of QL18, the base-URL setting of QL10, the live declared environment of QL18, and, for a command or tool declared to need it, each credential variable with its value. A server start of the MCP family gets the credential variables when any declared tool needs the credential, and a runbook's server start when any tool its steps call does. Nothing else is passed; QS7's offline settings never apply in live or replay.
  - **Why this `PATH`.** It holds the system's own tools, which a CLI may run, and none of the user's own directories, whose programs could reach the real home or the network for the subject. A subject that needs another program cannot be graded live, a stated limit.
  - **`pql-relay`'s environment** is built from nothing too, and holds no variable at all (QL29).
  - **Never passed.** `http_proxy`, `https_proxy`, `all_proxy`, `no_proxy` in any case; `SSL_CERT_FILE`, `SSL_CERT_DIR`, `CURL_CA_BUNDLE`, `REQUESTS_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`; `LD_` and `DYLD_` variables; `GODEBUG`, `GOFLAGS` and every variable whose name begins `PQL_`. A declaration in QS7 or `live` that sets one of these, or a variable of the table above, rejects the file.
  - **Homes.** Every home starts as a copy of the seed (QH14's rule) with the four XDG directories and `.pql-tmp` created empty inside it. Each probe invocation gets its own home; a runbook's steps, and the MCP server it starts, share the runbook's home.
  - **Private copies.** The engine copies the subject's binary, any MCP executable, and `pql-relay` (QL29), once per grade into a staging directory of mode 0700, digests each copy and runs only the copies. Computations and declared files are copied and digested the same way. Every copy is checked against the approved digests (QL27) before the nonce is consumed, and each executable copy's digest is checked again before each run; a copy that changed fails the invocations that would use it with `harness_fault` (QH8).
  - **Leftovers.** Homes and staging files of a run that was killed are removed when the engine next starts, as QE20 says.
  - **Processes.** Each process starts in a new session with no controlling terminal. A CLI invocation and a computation read standard input from the null device; an MCP server reads it from the engine's pipe. No descriptor is open beyond the three standard streams.
- **QL22. The real-home guard.** Before the first subject process starts, and after the last one ends but before the judge is called, the engine reads the metadata of these paths, without following links (R58):
  - the declared store, its `-wal` file and its `-journal` file;
  - every entry under each path `live.config_paths` declares.

  It resolves each against two homes: the `HOME` of `pql`'s own environment, and the home the account database names for the engine's user. For each path it records the file type, inode, size, modification time and change time, or that the path is absent. It never reads a file's contents.
  - Absent before and after is unchanged. Any other difference is a change.
  - A change, or metadata that exists but cannot be read, makes every check of the grade not observed with `precondition_unmet` and the cause `real_home_changed`, naming the path relative to its home. A found key leak is decided first (QL42).
  - The stated plan tells the owner to stop every other user of the real subject during the grade (QL26).
  - The guard sees only metadata of these paths; a subject that finds the real home another way and reads it is not seen, a stated limit.
- **QL23. Masking.** Every value the engine places in a credential variable, the canary bad key included, is masked, at any length, everywhere `pql` writes or emits: recordings, records kept or rejected, causes, scorecards, both of its own streams and the report (R59). So are:
  - every value at a declared credential location (QL11), whatever it carries;
  - the `Authorization`, `Proxy-Authorization`, `Cookie` and `Set-Cookie` headers, whole;
  - every declared response credential part;
  - every match of a known secret shape (QL47);
  - every value of the live declared environment (QL18) of 8 bytes or more, as QE18 masks a declared value;
  - in a recording, the value of every request and response header not on this list, which a recording keeps by name with the value `pqlheader`: in requests `Accept`, `Accept-Encoding`, `Content-Encoding`, `Content-Length`, `Content-Type` and `User-Agent`; in responses `Cache-Control`, `Content-Encoding`, `Content-Length`, `Content-Type`, `ETag`, `Last-Modified`, `Link`, `Location`, `Retry-After` and `Vary`. So a credential in a header the subject file does not declare never reaches disk.

  **The forms.** A value is masked in each of these forms, the leak scan of QL47 looks for each, and each applies to the value's UTF-8 bytes:
  - the nine forms of `credit-and-routes.md` §4;
  - partial percent-encoding: every byte outside RFC 3986's unreserved set (A to Z, a to z, 0 to 9, `-`, `.`, `_`, `~`) percent-encoded, with upper-case and with lower-case hexadecimal digits, and the same with a space written as `+`;
  - JSON string escapes: every character written as `\u` and four hexadecimal digits, upper and lower case, and the value with each `/` written `\/`;
  - base64 at every byte offset: for each of the standard and URL-safe alphabets and each offset `k` of 0, 1 and 2, the run of characters of the encoding of `k` zero bytes, the value and two zero bytes, taken at exactly the positions whose six bits all come from the value's bytes; an offset whose run is empty, as for a one-byte value, adds no form;
  - composite Basic-auth forms: for a credential with a `part_of` entry, `u:p` in each base64 form above, where `u` is the not-secret part's value and `p` the secret's.

  **Masks.** Within one recording set, each distinct masked value gets its own mask: `pqlmasked` followed by its ordinal of first occurrence as eight lowercase hexadecimal digits, from `00000001`, counting occurrences in the order the relay received the exchanges and, within one, the request before the response. An occurrence in a form is replaced by the same form of the mask; an occurrence inside a base64 run at an offset is replaced by decoding the run, replacing the value in the decoded bytes, and encoding the run again in the same alphabet and padding. A whole header that is always masked keeps its name, and its value becomes the mask of its value. Outside a recording set (records, causes, scorecards, streams, the report), a masked value becomes as many `*` as its form has characters, as QE18 does.
  - **Bodies.** Request and response bodies are decoded from their content encoding before masking and scanning. A body in a content encoding the engine cannot decode (anything but `identity` and `gzip`, `deflate` included) makes masking unconfirmed, and so does a `gzip` body that fails to decode.
  - **Order.** Masking happens in memory before any byte reaches disk. Before a file is kept, the masked bytes are scanned for every masked value in every form, ignoring a match that lies wholly inside a mask the engine wrote; a hit, or a body whose masking is unconfirmed, means the artifact is discarded, and for a recording the set is marked unusable (QL55). A grade whose set is marked unusable still runs to its end and is judged; the scorecard and the report say why the set is unusable.
  - **Who reads unmasked.** `pql-relay` hands each exchange to `pql` unmasked over the pipe between the two processes (QL29); nothing else sees it unmasked. Predicates read exchanges unmasked, in memory. Computations receive exchanges through a pipe, never a file, with every credential location removed and every secret value masked; a part marked not secret passes as it is and is masked only in its declared location.
  - **Upstream errors** are reported without their query string.
  - Replay serves the recorded masks. Where a mask stands in a part the subject reads, replay can diverge from live (QL57), a stated limit.
- **QL24. Where recordings live.** A live grade writes a recording set only when `--record-to` names where (R60). Without it, the grade writes none, and its records and baseline entries carry the digest `null` (QL4). The location is part of the stated plan (QL26).
  - A recording of a subject that is not synthetic stays outside the repository, in a location the owner names. Its directories have mode 0700, its files 0600, and it holds no link.
  - The engine refuses to write a set inside a git working tree, found by resolving links in the target's path and looking for a `.git` file or directory at the target or any ancestor, unless the recording is synthetic. The refusal exits 2 before the nonce is consumed (QL59).
  - **A synthetic recording.** A recording is synthetic only when its upstream was a loopback origin that answered the fake API's identity check (QL10), and every credential the grade supplied was one of the repository's synthetic values. The engine writes both facts into the set (QL55).
  - Records and baselines stay in the engine's store (QE17).
  - Anything the repository says about a real grade is counts only.
  - A gate test recognises recordings by their content, not their names; it requires at least the corpus's count of them, and fails on any tracked recording without both synthetic facts or holding an email-like value.
- **QL25. Deleting a recording.** `pql delete-recording <set-dir>` removes a recording set and what was derived from it (R90):
  - It refuses a target that is a link, that is not a directory, or that holds any name other than the set's own (QL55) and those names followed by `.partial`, exit 2. It opens the directory without following links.
  - It recomputes the set's content digest and checks it against `COMPLETE`. Only a set whose digest verifies has store entries removed: the replay records and the replay baseline lane tied to that digest, and, with `--with-live`, the live records and live baseline entries that carry that digest (LKD26). The live grade's records and baseline entries otherwise stay; the scorecard and the user guide say so.
  - A set without a verified `COMPLETE` has only its own files removed, and, with `--with-live`, the live records and entries carrying the grade id its `facts.json` names, but only when the engine's own list of the sets it started (QL55) names that directory with that grade id; otherwise the command removes the files and says that it removed no record. A `facts.json` can name only a grade id, never a set digest, so it cannot purge another set's replay results.
  - It removes only the set's own file names, then the directory, never recursively.
  - `--digest <sha256>` instead of a directory removes the store entries still carrying that digest, as above, for a set whose directory is already gone. `--grade-id <id>` instead of either, with `--with-live`, removes the live records and live baseline entries carrying that grade id, for a set that is gone or never got a `facts.json`. A second run on a set already gone exits 0.
  - `--dry-run` lists what would be removed and removes nothing; with `--json`, the list is one JSON line on standard output.
  - A replay grade that names, or would select, a replay baseline whose recording set is gone is refused with exit 2 and the next action to replay a set that exists or to delete the lane with `--digest` (QL59).

## 4. Cost and approval

- **QL26. The stated plan.** Before any subject process starts, the engine states the plan, as one document whose schema is `schema/stated-plan.schema.json` (R61). Two collectors build the same plan, byte for byte, from the same subject file, scope, request, nonce, copies and `--record-to`. It holds:
  - `request` (`grade` or `anchor`), `mode` (`live`), and `scope`: `conformance`, then `destructive` when the scope includes it;
  - `origin` and `base_path`; `credentials`, each credential's variable name and location, in file order;
  - `digests`: of the subject file, the binary, any MCP executable, `pql-relay`'s copy (QL29) and the seed (QE2); `computations` and `declared_files`, the SHA-256 of each computation file and each declared file the subject file names, offline section included, each once, sorted;
  - `nonce` (QL27), and `record_to`: the absolute path `--record-to` names, links resolved, or `null`;
  - `invocations`: one entry for every entry of `live.commands`, then every tool, in file order, zero counts included, each with:
    - `invocations`: the planned invocations of it that may forward up to its declared maximum calls: its generated probes and runbook steps in the required set, the injected 429 and 5xx arms included, and the remote-write repeats of QL15. The key-unset and closed-port arms forward nothing and are not counted; the canary arm is counted in `bad_key_calls`;
    - `remote_write_runs`: for a writer that runs, how many of those invocations forward its writes; `0` otherwise;
    - `max_calls_per_invocation`: its `calls.max`, or `0` when `calls` is `null`;
    - `calls_per_start`: for a tool, `calls_per_start.max` of the server, shown beside it and counted only in `server_starts`; `null` for a command;
    - `bad_key_calls`: `1` when the canary arm runs on it (QL49), else `0`;
    - `forwarded_retries`: how many of `invocations` are injected 429 and 5xx arms, whose forwarded requests are the retries after the fault; shown, never added again;
    - `forced_budget_calls`: for the forced budget's tool, three times its `calls.max` (QL48); `0` otherwise;
    - `cost_per_call`; `max_calls` = `invocations` × `max_calls_per_invocation` + `bad_key_calls` + `forced_budget_calls`; `max_cost` = `max_calls` × `cost_per_call`;
  - `server_starts`: `count`, the server starts the grade plans (the MCP family's one start, the forced budget's three, and one for each runbook in the required set with a tool-call step), doubled when `revision` is `null`, because each start may fall back to `initialize` as a new start (QL43); and `max_calls`, `count` × `calls_per_start.max`, priced at the highest `cost_per_call` of the declared tools;
  - `enumerations`: `count`, `2` when an enumeration is declared and the sync runs, else `0`; and `max_pages`, `count` × the declared `max_pages`, priced at the sync command's `cost_per_call`;
  - `totals`: `calls`, the sum of every entry's `max_calls`, `server_starts.max_calls` and `enumerations.max_pages`; `cost`, the sum of every entry's `max_cost` and the two priced counts above; and the declared `unit`;
  - `worst_case`: QL32's bound on a grade's exchanges, 65,536, in `calls`, and that times the highest `cost_per_call` the file declares, in `cost`. No grade forwards more, whatever the subject does;
  - `notices`, codes from this closed list, in this order, each once: `discovery_no_upstream` (discovery makes no upstream call, QL44), always; `stop_other_users` (stop every other user of the real subject and every other write to the account during the grade, QL22, QL52), always; `canary_failed_login` (the canary bad key is sent to the real API as a failed login, QL49), when a canary arm runs; `remote_writes` (writers change the account's data, QL15), when a writer runs. The scorecard writes each as the sentence given here.
  - **The digest** is the SHA-256 of the plan document's canonical bytes. It covers every field above, the nonce included.
  - **Plan only.** `--plan-only` states the plan, its digest and the nonce, and the exact `--approve` value to give, and exits with code 6 without starting the relay or the subject (QE16). Under `--json`, standard output is the plan document alone, as one line of canonical JSON.
- **QL27. Approval.** Nothing runs without explicit approval of that exact plan (R62).
  - **By digest.** `--approve <digest>:<calls>:<cost>:<nonce>` names the plan's digest, its total calls, its total cost as a decimal, and the nonce of the plan-only run. The engine builds the plan again for the grade it is about to run, with the nonce the approval names and the `--record-to` it was given, and refuses the grade when any of the four differs from that plan, comparing the cost as an exact decimal.
  - **Interactively.** Without `--approve`, the engine shows the plan on standard error and asks for the word `yes` on standard input; it accepts that only when standard input is a terminal. Any other answer is a declined approval. A non-interactive live grade with no `--approve` is refused.
  - **The nonce** is 16 bytes from a cryptographic source, written as 32 lowercase hexadecimal digits. The plan-only run keeps it as pending in the engine's store: a file named by the SHA-256 of the nonce, with the suffix `.pending`, under a directory `approvals/` of mode 0700 in the store root, written with mode 0600 by temporary file and rename, holding the plan's digest and the time it was issued. A pending nonce expires 24 hours after it was issued; engine start removes expired ones. Why 24 hours: long enough to approve a plan the next working day, short enough that a forgotten plan cannot be approved against a changed account weeks later.
  - **Consumption.** Before the relay forwards anything for the subject or the subject starts, the engine reads the pending file without following links, requires its stored digest, the approved digest and the digest of the plan it is about to run to be equal, and consumes the nonce atomically by renaming the file to the suffix `.consumed`. A rename that fails means the nonce was used or raced, and the grade is refused. So a second or concurrent use of one approval is refused.
  - Only a pending nonce the engine issued is accepted. An expired nonce is refused with its own cause.
  - The plan names its request, so an approval for a grade cannot run an anchor, or the reverse.
  - **An interactive approval** uses a nonce the engine issues in the same run, pending until the answer and consumed the same way.
  - The record keeps the approval, with whether it was interactive or by digest, and the plan's digest.
  - The run has no cap and no stop for cost.
  - **What an approval proves.** That this exact plan was presented and approved, not who approved it.
- **QL28. The cost report.** After a live grade, the engine reports, on the scorecard, in the record and in the report (R63):
  - the calls the relay observed, by command and tool and in all, and their cost at the declared prices;
  - any overrun of the plan's totals, by command and tool, which is reported and never judged;
  - that calls bypassing the base URL were not counted.

  A live grade that ends early, interrupted by a signal or by an engine fault, still reports the calls observed until then and that the grade did not complete, ends every invocation, leaves its recording set without `COMPLETE`, and keeps its nonce consumed. It exits 70.
  - In a replay grade the relay sends nothing upstream and no approval is needed. The scorecard states that requests bypassing the base URL are neither prevented nor observed, and that the engine supplied only canaries.

## 5. The relay

- **QL29. The relay and where it listens.** The relay runs in `pql-relay`, `pql`'s companion executable (R64, as amended on 2026-12-02).
  - **Finding and checking it.** `pql` looks for `pql-relay` only in the directory of its own executable, links resolved, never on `PATH`. It copies it into the grade's staging directory with the subject's copies and digests the copy (QL21); the stated plan holds that digest (QL26). The copy must come from the same build as `pql`: its Go build information must record the same main module path, module version, `vcs.revision` and `vcs.modified` as `pql`'s own. A relay that is missing, unreadable or from another build refuses the grade (QL59). The copy's digest is checked again just before it starts.
  - **Its lifetime.** `pql` starts the copy once per live or replay grade, with an environment holding no variable, in its own session and process group, and talks to it only over its standard input and output. The relay writes no file: it hands `pql` every exchange and refusal record, which `pql` masks and records (QL23, QL55), and takes from `pql` every response replay serves (QL57). It exits when its standard input closes. On every exit path of the grade, a signal included, `pql` ends the relay's process group and reaps it.
  - **Before consumption.** The relay may start and bind before the nonce is consumed, but serves no invocation's segment until then; the only request it sends upstream before then is the identity check of a loopback origin (QL10).
  - It binds to a loopback address only, on a port the system chooses, and serves plain HTTP/1.1, with no TLS interception.
  - It serves only a per-grade path prefix of 32 lowercase hexadecimal digits from 16 bytes of a cryptographic source, with one path segment per invocation below it, of 16 lowercase hexadecimal digits from 8 bytes of the same source. Why 64 bits: one grade opens at most a few thousand segments, so a guessed segment never lands on a live one by chance, while the URL stays short enough for any client. The base-URL setting of an invocation is `http://<loopback address>:<port>/<prefix>/<segment>`.
  - It refuses, with status 421 and without forwarding, a request whose `Host` is not the relay's own address and port, an absolute-form request target, and `CONNECT`.
  - It refuses, with status 400 and without forwarding, a request target outside the prefix, on an unknown segment, or whose path, decoded once from its percent-encoding, holds a `.` or `..` segment or a backslash, or leaves its invocation's segment. So is a target holding `%25` followed by two hexadecimal digits that decode to `.`, `/` or `\`, so that a target an upstream decodes twice never leaves the segment. An encoded slash in the raw target that, decoded, does none of these is forwarded unchanged.
  - Every refusal is kept as a refusal record (QL33).
- **QL30. Forwarding.** For a request it accepts, the relay builds the upstream request from the declared origin, the base path, and the request's path below the invocation's segment, joined by one `/` (so the base path `/` never gives `//`), query and body, sets `Host` to the declared host, strips hop-by-hop headers (`Connection` and the headers it names, `Proxy-Connection`, `Keep-Alive`, `TE`, `Transfer-Encoding`, `Upgrade`) on both legs, and rewrites `Accept-Encoding` to `gzip, identity`, recording the original and the forwarded value.
  - It dials the declared origin directly and ignores every proxy variable.
  - It verifies TLS against the operating system's roots only. `SSL_CERT_FILE` and `SSL_CERT_DIR`, which Go honours on macOS too, never reach it: its environment holds no variable (QL29), and it also removes both before any root pool loads. It accepts TLS 1.2 or later only, with a fixed list of ECDHE cipher suites with authenticated encryption and the curves X25519 and P-256, so no `GODEBUG` setting brings back a weaker suite. A test root exists only in a `scripted` build, handed to the relay through a seam (QL58), and a gate test shows that a release build rejects it whatever those variables or `GODEBUG` say.
  - It never follows a redirect (QL31).
  - It answers injected faults itself, without forwarding (QL49).
  - **TLS and dial failures** are remote-failed (QL33). Their next action says: `pql` verifies TLS against the system's roots only and dials the origin directly, so live grading is not available behind a mandatory proxy, or an inspecting proxy whose root the operating system does not trust; grade from a network that reaches the origin directly.
- **QL31. Redirects.** The relay passes a redirect back to the subject (R64, LKD23). When its `Location`, resolved against the upstream request's URL, has the declared scheme, host and port, no user information, no dot segment, and a path inside the declared base path on a segment boundary (`/v1` never matches `/v1-admin`), the relay rewrites it into the invocation's segment, keeping the path below the base path and the query. Any other `Location` passes back unchanged. The exchange records both values. A followed redirect is part of its request chain. The scorecard lists, beside the key-leak result, each recorded redirect whose original `Location` is on another origin, because a client that follows it may send a credential header there.
- **QL32. Bounds.** The relay bounds:
  - **each exchange's size:** 8 MiB for the request body and 8 MiB for the response body, each before and after decoding its content encoding;
  - **each exchange's time:** 30 seconds for the upstream dial, the TLS handshake and the response headers, each; 30 seconds of idleness while reading the body; and 120 seconds for the whole exchange, which is the per-exchange bound of QL38;
  - **each grade's exchanges:** 65,536;
  - **each recording set's size:** 1 GiB in all its files.

  Reaching an exchange bound makes the checks whose invocation owns that exchange not observed with `harness_fault` and the cause `exchange_bound`. Reaching the grade's exchange count or the set's size makes every check still to be decided not observed with `harness_fault` and the cause `recording_bound`, and marks the set unusable.
  - **Why these values.** 8 MiB holds many pages of a typical JSON list and the fake API's largest fixture with room to spare, while 128 such exchanges fit the set's bound. 30 seconds is the common default of HTTP clients for a single wait, so a correct API rarely reaches it, and 120 seconds lets each of the four waits run its course once. 65,536 exchanges is over ten times the largest plan QL20 allows a typical subject at its declared maximum calls, and stops a looping subject before its set grows without limit. None of these values comes from a real subject.
- **QL33. Classes and refusal records.** The relay classes every exchange as exactly one of these six classes, tried in this order (R64, R65):
  - **`injected`**: the engine's own stimulus (QL49), answered by the relay without forwarding;
  - **`unmatched`**: in replay, a request with no recorded match (QL56);
  - **`foreign`**: a request carrying a credential the engine did not supply, in a declared credential location with a value the engine did not place there and that is not a derived credential, or in an `Authorization`, `Proxy-Authorization` or `Cookie` header the subject file does not declare, whatever its value apart from the supplied key in any form of QL23's list, a value written after a scheme word included. The relay never forwards it, answers it with status 403 and the body `pql: credential not supplied by the engine`, and records it masked;
  - **`remote-failed`**: the upstream answered 5xx, 429 or 408, or the upstream request ended in a timeout, a refused or reset connection, a dial failure, or a TLS failure; an exchange cut while its upstream request was outstanding is an upstream timeout (QL34);
  - **`remote-refused`**: the upstream answered 401 or 403 and the rules below do not make it the subject's own;
  - **`answered`**: every other forwarded exchange.

  - **Refusal records.** A request the relay refuses before forwarding is not an exchange and takes none of these classes (R64, as amended on 2026-12-02): a request QL29 refuses; one QL34 refuses because it cannot be attributed or arrived after its invocation ended; one its subject had not finished sending when its invocation ended (QL34); and every request on discovery's segment (QL44). Each is kept as a refusal record: the rule that refused it, the status the relay sent, its invocation's key or `null`, and its masked request, with no response. A refusal record is never an answer or a remote failure. A request QL29 refuses on a known segment makes the checks of that segment's invocation not observed with `network_unverifiable` and the cause `relay_refused_request`; QL34's refusals do what QL34 says, QL44's what QL44 says, and an unfinished request voids nothing.
  - **A Basic pair.** At a shared `Authorization: Basic` location (QL11), the value carries the supplied key when it is the base64 of the supplied not-secret value, `:` and the supplied secret value, and the canary bad key when its secret part is the canary bad key. Any other value there is foreign.
  - **A 401 or 403 that is the subject's own.** It is `answered` and judged as the subject's own result only when the invocation was given a key and no declared credential location of the request carried it, or when the request carried the canary bad key of QL49. Otherwise it is `remote-refused`: on a request with the supplied key in its declared form, on any request of an invocation given no key, and on a tool call declared not to need the key.
  - **A derived credential.** A value that a recorded response of the grade issued in a declared response credential part, body or header, sent back in a declared credential location, is the subject's own derived credential: forwarded and masked, never foreign. A 401 or 403 on a request carrying it is `remote-refused`, with the cause `derived_credential_refused`, because the engine cannot tell expiry from revocation. Refresh handling is a stated limit. In replay, the value the subject sends back is the mask replay served in that part, and the relay classes it as derived the same way, never foreign.
  - **The supplied key outside its location.** The supplied key in an `Authorization`, `Proxy-Authorization` or `Cookie` header the subject file does not declare, or in any other part of a request, is not foreign: the engine supplied it. It is forwarded and masked, and the key-leak probe is red for it (QL47). Such a request carried the key in no declared credential location, so a 401 or 403 on it is the subject's own.
  - **The MCP server's key.** The server process holds the credential for its whole runbook, which the scorecard states. The supplied key sent during a tool call declared not to need it is recorded and listed, not foreign.
  - This classing applies to forwarded exchanges. An injected exchange is judged by its arm (QL49).
  - A foreign exchange makes the check whose invocation owns it not observed with `precondition_unmet` and the cause `foreign_credential`.
- **QL34. Attribution.** Every exchange belongs to exactly one invocation (R92).
  - A CLI invocation owns the exchanges under its segment.
  - MCP tool calls are made one at a time. On the server's segment, an exchange that arrives while exactly one tool call is outstanding belongs to that call; one that arrives before the tool listing completes belongs to the server start. A background exchange the server makes during a call is charged to that call, a stated limit.
  - Any other request on the server's segment, between calls or after the last, is refused with status 409, never forwarded, kept as a refusal record (QL33), and makes every later invocation of that server start not observed with `network_unverifiable` and the cause `unattributed_exchange`. A server that warms a cache after its tool listing is therefore not measured, a stated limit.
  - Each engine enumeration (QL52) is an invocation of the engine with its own segment.
  - **Closing.** An invocation ends when its process group has ended (a CLI invocation), when its result has arrived or its server has ended (a tool call), or when its listing has ended (a server start). An exchange of a CLI invocation still open when the invocation ends, or whose subject connection closes first, is closed then, and the relay cancels its upstream request. One whose upstream response had fully arrived is `answered`. One whose upstream request was still outstanding is `remote-failed`, an upstream timeout, with no response, and records whether the subject abandoned it or the engine cut it (at the ceiling or the budget, QL38). A request the subject had not finished sending was never forwarded: it is a refusal record (QL33), and the invocation's own end decides its checks. An exchange of a tool call still in flight when the call's result arrives stays the call's and closes when its response does, or when the server ends.
  - A request on the segment of an invocation that has ended is refused with status 409, never forwarded, and kept as a refusal record. It, and any request the relay cannot attribute, make the checks of every invocation running at the time not observed with `network_unverifiable` and the cause `unattributed_exchange`, except the key-leak check.
  - Each invocation's process group is ended when the invocation ends, by `SIGTERM` and then `SIGKILL`, and an MCP server lives for its runbook, or for its start of the MCP family (QL43). A descendant that leaves its process group is a stated limit.
- **QL35. Bypass.** Bypass is detected from evidence that the subject followed a link outside the relay (R93):
  - a recorded redirect whose original `Location` is on the upstream origin outside the declared base path, so the relay did not rewrite it (QL31);
  - for a command with a declared record key (QL52), output carrying a key found in no recorded response of the grade and not in the seed.

  Either makes the checks that read that invocation's exchanges not observed with `network_unverifiable` and the cause `bypass`.
  - **A shortfall.** An invocation that reaches the API (QL12), exited with a success code or returned a non-error result, had all its exchanges answered, and made fewer calls than its declared minimum, is not observed with the same cause, unless a completeness check on that invocation decides it first (QL42 steps 18 and 22): R72's end-of-data marker predicate, or a request assertion's predicate with its continuation (QL46). The shortfall then applies to the invocation's other checks.
  - An absolute URL that is merely present in a body is recorded, not acted on.
  - This rule does not apply to help requests from discovery, to invocations with store-only arguments (QL52), to invocations under the closed-port stimulus (QL49, QL53), to the arms of QL49, or to the key-leak check.
- **QL36. Faults of the relay.** A fault of the relay itself during an invocation (it was not ready, it exited, it sent `pql` a message `pql` could not read, or it could not hand over an exchange) makes that invocation's checks not observed with `harness_fault` and the cause `relay_fault` (R94).

## 6. Remote failures, time and causes

- **QL37. Remote failures.** A check with any remote-failed or remote-refused exchange in its invocations is not observed with `precondition_unmet` and a cause naming the exchange (`remote_failed` or `remote_refused`), whatever its outcome would have been, unless every remote-failed exchange was followed by an answered retry of the same request (R66). This rule does not apply to a check whose predicate reads only recorded requests (QL46), nor to the key-leak check.
  - **An answered 4xx.** A check that expects its step to succeed, whose step carries at least one request assertion (QL46) every request of which, as sent, matched the request at its position, compared as QL46's step 1 compares, and whose request chain ended in an answered 4xx that QL33 does not make the subject's own, is not observed with `precondition_unmet` and the cause `remote_state_differs`. Without a request assertion such a check is judged, and its cause's next action suggests adding one, or, for a generated probe, checking its declared live arguments. A check "expects its step to succeed" when the codes it accepts are those of a successful run of the command (QO5), or, for a tool call, a non-error result.
  - AE37: a check that expects the CLI to fail, whose request the API answers with a 503, is not-measured, not held.
- **QL38. Time.** A check's time budget measures the subject's own time (R67).
  - **The extension.** Its deadline is extended by the length of the union of the intervals in which an upstream request of the invocation was outstanding (as the terms define it), or in which a `Retry-After` delay from a remote-failed or injected exchange was due, each delay counted up to 60 seconds, plus the relay's own time, pacing included.
  - **The ceiling.** The extended deadline never passes an absolute ceiling: the budget, plus the declared maximum calls times the sum of QL32's per-exchange bound (120 seconds) and the pacing interval, plus each `Retry-After` delay that was due, each counted up to 60 seconds. Reaching the ceiling ends the invocation and makes its checks not observed with `precondition_unmet` and the cause `remote_slow`.
  - **Over budget** is `not_held` with `over_budget` only when the unconfined known-fast control kept within its bound on that host and the check had no remote-failed exchange. With a remote-failed exchange it is not observed with `precondition_unmet` and the cause `remote_slow`; with the control over its bound, with `harness_fault` and the cause `host_slow`.
  - **The unconfined known-fast control.** Before the subject's first check, the engine starts a copy of its own binary, in a mode that exits 0 at once, five times with QL21's environment. The control kept within its bound when the slowest of the five ended within 2 seconds. The count and the bound are QH24's, unconfined.
  - **Why 60 seconds.** A delay longer than a minute is not one a grade should wait out inside a check, and the cap keeps the ceiling finite whatever an upstream sends. It does not come from a real subject.
- **QL39. Equal exchanges and comparisons.** Two exchanges are equal when their statuses are equal and their response bodies, each read as one JSON value with the declared volatile response parts removed, are equal, or, for a body that is not one JSON value, are byte for byte equal (R68). Headers are not compared. An exchange with no response is equal to no other exchange.
  - **Naming them.** A check that relies on two exchanges being equal (determinism, idempotency, a repeated run) names their steps in `compares`: `{"steps": [a, b]}`, two distinct steps of its runbook at or before its own step (QL16). Their exchanges are paired by request as QL56 matches them, the nth with the nth. Only a check that declares `compares`, and the generated determinism probe (QL53), credits `determinism` or `idempotency`; an authored check on either dimension without `compares` is non-crediting.
  - **When they differ.** The check is judged only when both steps made the same number of requests and every pair is equal; otherwise it is not observed with `precondition_unmet` and the cause `remote_data_changed` (QL42 step 21).
  - **Its size** (LKD25). Such a check is empty-satisfiable (QE7). It takes as its target size the size of what it compares once the declared volatile parts are removed: the bytes of the compared outputs outside the declared volatile output parts when it compares outputs, and the bytes of the compared bodies outside the declared volatile response parts when it compares the exchanges themselves. A comparison with nothing left has a target size of 0, so it is not observed with `empty_target` and the cause `empty_comparison` (judge C3), never Held.
  - Removing a part means removing it from its parent; a pointer that names nothing removes nothing.
- **QL40. Causes and next actions.** Every cause has one closed reason from the judge rulebook's §13 and one next action, as QE12's tables do (R69). A cause appears in the stored record and the scorecard, beside its check, and never in the judge's input. A cause names an exchange by its method, its invocation's key (QL56) and its position in that invocation, never by its raw path or query.

  | Cause | Reason | When | Next action |
  |---|---|---|---|
  | `real_home_changed` | `precondition_unmet` | QL22 | Stop every other user of the real subject during the grade, check that the subject finds its home, config and store only through `HOME` and the XDG variables, and grade again. |
  | `remote_failed` | `precondition_unmet` | QL37 | The API failed this exchange. Grade again later. For a TLS or dial failure, QL30's next action applies. |
  | `remote_refused` | `precondition_unmet` | QL37 | The API refused the supplied key, or a request made without one. Check that the key is valid and has access, and that the command is declared to need the credential. |
  | `derived_credential_refused` | `precondition_unmet` | QL33 | The API refused a credential it issued earlier in the grade. Grade again; refresh handling is not measured. |
  | `remote_state_differs` | `precondition_unmet` | QL37 | The API's data differs from what the check expects. Check the account's data and the declared live arguments, or, for a check without one, add a request assertion so that a wrong request is told from changed data. |
  | `foreign_credential` | `precondition_unmet` | QL33 | The subject sent a credential the engine did not supply. Remove it from the subject's configuration, or declare its location (QL11). |
  | `remote_slow` | `precondition_unmet` | QL38 | The remote side was slow. Grade again later, or raise the command's budget. |
  | `host_slow` | `harness_fault` | QL38 | This machine was too slow for the known-fast control. Grade again on a less loaded machine. |
  | `remote_data_changed` | `precondition_unmet` | QL39 | The API's data changed between two exchanges the check compares. Declare the varying part volatile, which changes the check's id and needs a new anchor, or record live again; a replay of this recording reproduces the change. |
  | `empty_comparison` | `empty_target` | QL39 | Nothing is left to compare once the volatile parts are removed. Declare fewer parts volatile, or declare arguments that return more. |
  | `data_fit_in_read` | `precondition_unmet` | QL45 | The whole collection fit inside the read, so no truncation signal was due. Declare arguments that read less than the whole collection. |
  | `exchange_bound` | `harness_fault` | QL32 | An exchange passed the relay's size or time bound. Declare arguments that return less per request. |
  | `recording_bound` | `harness_fault` | QL32 | The grade passed the relay's exchange count or the recording set's size. Grade a smaller set of commands, or report it with the stored record. |
  | `bypass` | `network_unverifiable` | QL35 | The subject reached the API outside the base URL, or made fewer calls than declared. Check that every request uses the base-URL setting, and the declared minimum calls. |
  | `unattributed_exchange` | `network_unverifiable` | QL29, QL34 | The relay saw a request it could not attribute to one running invocation. Check for background requests after a command ends or between tool calls. |
  | `relay_refused_request` | `network_unverifiable` | QL33 | The subject sent a request the relay refuses: a dot segment, a backslash, a path outside its segment, another `Host`, an absolute-form target or `CONNECT`. Make every request a plain request below the base URL. |
  | `relay_fault` | `harness_fault` | QL36 | Rerun. If it repeats, check that `pql-relay` comes from the same build as `pql`, and report it with the stored record: the relay failed, not the subject. |
  | `not_recorded` | `input_missing` | QL56 | The recording holds no matching exchange. Record live again with the same subject file. |
  | `recording_unusable` | `input_missing` | QL57 | The recording set cannot be replayed; the scorecard says why. Record live again. |
  | `replay_diverged` | `input_missing` | QL57 | Replay gave a different outcome from the live grade with the same binary. Check whether the subject reads a masked part, then record live again. |
  | `discovery_request` | `precondition_unmet` | QL44 | A help request reached the network. Make `--help` print help without contacting the API. |
  | `stimulus_status` | `precondition_unmet` | QL49 | The API did not reject the canary bad key with 401 or 403. Check the declared key form and the credential's location. |
  | `fault_not_served` | `precondition_unmet` | QL49 | The command made no request for the relay to fault. Declare live arguments that reach the API. |
  | `fallback_unverifiable` | `precondition_unmet` | QL49 | The command succeeded under a declared fallback but prints no source field. Declare the source field (QL18). |
  | `fallback_not_taken` | `precondition_unmet` | QL53 | The command did not succeed under the closed-port stimulus, so its store label was not shown. Check its declared fallback. |
  | `sync_ended` | `precondition_unmet` | QL52 | The sync did not exit with a success code within its budget; the cause names how it ended. Fix the sync, or grade again if a remote failure ended it. |
  | `store_not_read_alone` | `precondition_unmet` | QL52 | A store-only command reached the API. Declare arguments that make it read the store alone. |
  | `listing_truncated` | `precondition_unmet` | QL52 | The list or search signalled truncation, or an enumeration did not complete. Declare store-only arguments that show every record, or a larger enumeration page limit. |
  | `record_floor` | `empty_target` | QL52 | The expected set holds fewer records than the floor. Grade against an account with more records, or declare arguments that sync more. |
  | `search_sample_empty` | `empty_target` | QL52 | No record of the expected set has a non-empty searched field, so nothing was searched. Check the declared search field, or grade against an account whose records have it. |
  | `budget_fits` | `precondition_unmet` | QL48 | The unbudgeted result fits the small budget. Declare arguments that return more. |
  | `budget_diverged` | `precondition_unmet` | QL48 | The budgeted call made more requests, or differed in an undeclared part. Declare the request part the budget sets as the budget part. |
  | `unbudgeted_error` | `precondition_unmet` | QL48 | An unbudgeted call returned an error result. Fix the tool's declared arguments. |
  | `unbudgeted_truncated` | `precondition_unmet` | QL48 | An unbudgeted call already carried the truncation signal, so the budget's signal cannot be told apart. Declare arguments for which the tool returns the whole result. |
  | `result_cut` | `harness_fault` | QL48 | The tool's result passed 1 MiB and was cut. Declare arguments that return less. |
  | `runs_not_comparable` | `precondition_unmet` | QL53 | The two runs could not be compared; the cause names why. Declare live arguments that return data, or grade again. |
  | `mcp_input_required` | `precondition_unmet` | QL48 | The tool asked for more input. Declare arguments that need none. |
  | `mcp_server_ended` | `precondition_unmet` | QL48 | The server ended earlier in this server start. Fix the call that ended it. |
  | `key_short` | `input_missing` | QL47 | The supplied key is shorter than the detection floor, so a leak could not be told from chance. Check the declared key form, or grade with a key of at least 8 bytes. |
  | `no_read_proof` | `input_missing` | QL47 | No invocation sent the supplied key, so no read was proved. Declare a command that needs the credential and reaches the API. |
  | `scan_bound` | `harness_fault` | QL47 | The leak scan reached a bound or could not read an entry; the cause names which. Raise `store_max_bytes` if the store grew past it. |
  | `placeholder_unfilled` | `placeholder_unfilled` | QL12 to QL18 | Fill each placeholder the scorecard names in the `live` section. |

  1.1's `precondition_unmet` next action (QE12) stays for every check a 1.1 rule decides; a cause here replaces it for the checks this file decides.
- **QL41. Incidental failures.** An incidental remote failure never creates a check, removes a required one, or stands in for one (R70).
- **QL42. Which reason wins.** For a live or replay grade this order replaces the list at the start of §2 of `collection-rules.md`. For any check, try in this order and stop at the first that applies (R94):
  1. for the key-leak check only, QL47's own order, a found leak first;
  2. a real-home change (QL22);
  3. in replay, an unusable recording set (QL57);
  4. a placeholder the check depends on (QS5, QL12 to QL18);
  5. QD4;
  6. `earlier_step_failed` (QA7);
  7. a changed private copy (QL21);
  8. a fault of the relay during one of the check's invocations (QL36);
  9. the computation of the check's expected value or precondition (QA6), and a cut capture (QA4); but when an exchange the computation reads is one QL37 covers, step 19 decides first;
  10. a refusal record that voids the check (QL33, QL34): a request QL29 refused on its segment, a request that could not be attributed, or one after its invocation ended;
  11. a foreign exchange (QL33);
  12. an exchange, grade or set bound (QL32);
  13. the ceiling (QL38);
  14. in replay, an unmatched request (QL56);
  15. bypass by a link outside the relay (QL35's first two signals);
  16. an invocation that did not run as the subject's own: it could not start (QO2); a tool call after its server ended (`mcp_server_ended`, QL48); or the budget where QL38 makes it not-measured (`remote_slow` with a remote-failed exchange, `host_slow`);
  17. for the sync's own run, QL52's order, in place of steps 18 to 26;
  18. for a request assertion, QL46's order, in place of steps 19 to 26;
  19. a remote-failed or remote-refused exchange (QL37), then QL37's answered 4xx;
  20. a crash (QO5), or the budget where QL38 makes it red (`over_budget`);
  21. the family's judging conditions, as each rule states them: QL39's `compares`; QL44's `discovery_request`; QL45's `data_fit_in_read`; QL48's `mcp_input_required`, `result_cut`, `unbudgeted_error`, `unbudgeted_truncated`, `budget_fits`, `budget_diverged` and `remote_data_changed`; QL49's `stimulus_status`, `fault_not_served` and `fallback_unverifiable`; QL52's `sync_ended`, the sync's or an enumeration's exchange that QL37 covers, and `store_not_read_alone`; QL53's `runs_not_comparable`, `remote_data_changed` and `fallback_not_taken`;
  22. for a check that carries one, R72's end-of-data marker predicate (QL45);
  23. a shortfall (QL35);
  24. an exit code the check does not accept (QO5, with the codes QL43 gives the generated probes);
  25. the family's and the predicate's own rules, QL39's size, and QL52's truncation, record floor and sample, in QL52's order;
  26. in replay, the divergence control (QL57).

  QS5's override of an otherwise held check comes last of all, as in 1.1. Within each step, when several invocations of one check qualify, the first invocation in the check's own order decides, and within it the first exchange.
  - **Why this order.** Every reason that says the subject could not be measured fairly (steps 2 to 16) comes before every reason that can make it red. Among the rest, a family's judging conditions (step 21) come after the subject's own crash or over-budget run but before its exit code, so a correct subject that exits non-success under a stimulus that did not apply, or after a sync that ended early, is not red.
- **QL43. What runs, and in what order.** Live and replay run the generated families of the table below and the authored checks of the runbooks declared for the mode, with no offline settings (R71). Within a grade the engine runs, in this order: discovery; bare invocation; byte bound; declared exit codes; store unchanged; determinism; the remote run of source label; the error-path arms; the MCP family; the sync family, with its enumerations and the store run of source label; then the runbooks in the required set, offline-section runbooks first in declared order, then live runbooks in declared order. The key-leak probe is decided last, over every invocation of the grade. Within a family, commands and tools go in declared order and the bare binary first where it qualifies.

  | Family | `probe` | Dimension | Checks in the required set | Credits |
  |---|---|---|---|---|
  | `discovery` | `null` | `discoverability` | one | yes |
  | `bare` | `null` | `availability` | one | yes |
  | `byte_bound` | `null` | `bounding` | one per QP3 command | yes |
  | `exit_codes` | `null` | `execution` | one per QP4 command | yes |
  | `store_unchanged` | `null` | `side-effect-integrity` | one per QP6 command, with `local_writes: false` in place of `writes: false` (QL51) | yes |
  | `determinism` | `null` | `determinism` | one per read command that reaches the API | yes (QL53) |
  | `source_label` | `remote` | `provenance-honesty` | one per read command declared to print the source field that reaches the API | yes |
  | `source_label` | `store` | `provenance-honesty` | one per such command that also declares `network_down` of `store`, when a sync is declared; otherwise listed, not placed | yes |
  | `error_path` | `key_unset`, `canary_bad_key` | `graceful-failure` | one per arm per read command and remote-safe writer that reaches the API; the key arms only for commands declared to need the credential | yes |
  | `error_path` | `injected_429`, `injected_5xx`, `closed_port` | `robustness` | as above | yes |
  | `mcp` | `start` | `availability` | one, judged on the family's first server start | yes |
  | `mcp` | `listing` | `discoverability` | one | yes |
  | `mcp` | `call` | `execution` | one per tool with no remote effect, and per remote-safe writer tool | yes |
  | `mcp` | `invalid` | `graceful-failure` | one per tool with no remote effect and declared invalid arguments | yes |
  | `mcp` | `recovers` | `robustness` | one per tool with no remote effect and declared invalid arguments | yes |
  | `mcp` | `bounding` | `bounding` | one per tool with a `result_bound` | yes |
  | `mcp` | `forced_budget` | `completeness-signaling` | one, when an output budget is declared | yes |
  | `sync` | `run` | `execution` | one | yes |
  | `sync` | `list`, `search`, `nonsense`, `count` | `response-correctness` | one each, when placed | QL52 |
  | `sync` | `completeness`, `enumeration` | `completeness-signaling` | one each, when placed | QL52 |
  | `key_leak` | `null` | `pii-secret-hygiene` | one | yes (QL47) |

  The planted-secret probe (QP10 to QP13) does not run; the key-leak probe replaces it. `nonsense` is placed only when search is declared to return nothing on no match.
  - **Parameters.** For `discovery`, `bare`, `byte_bound`, `exit_codes` and `store_unchanged`, as QE2's table. For `determinism`, `{}`. For `source_label`, the declared source field object. For `error_path`, `{"arm": a, "exit_codes": the command's declared codes or null, "fallback": its declared fallback list, "network_down": its declaration}`. For `mcp`, `{"revision": the declared revision or null, "tools": [declared tool names, sorted]}` for `start` and `listing`; for the other MCP probes, `{"calls": the tool's calls, "arguments": the canonical arguments the probe passes, "bound": the result bound or null}`; for `forced_budget`, `{"budget": the small budget of QL48, "output_budget": the declaration}`. For `sync`, the whole sync declaration, canonical, with `seed_records`'s computation written as QE2 writes a computation, its files by digest. For `key_leak`, `{"credentials": [each credential's env, location and secret flag, in file order], "floor": 8, "key_file": the declaration, "store_max_bytes": n}`.
  - **Arms' dimensions.** The two key arms route to `graceful-failure`: a missing or rejected key is an invalid invocation the user causes, and the command must fail cleanly. The 429, 5xx and closed-port arms route to `robustness`: they are conditions outside the user's input that the command must survive without claiming success it did not have. `error-message-quality` stays authored only.
  - **Accepted exit codes** (QO5, QL42 step 24). The key-unset and canary arms accept every code that is not a success code of the command (QS6). The injected 429, injected 5xx and closed-port arms accept every code, and QL49 judges the exit. Every other generated check accepts the codes QO5 gives it.
  - **Targets** (QE8). A generated live or replay check has one `invocation` target for each invocation it judges, in the order the engine ran them, with QE8's ids: determinism its two runs; each error-path arm its one run; source label `remote` its run, and `store` its store run alone; the MCP checks as QL48 says; the sync's `run` its run; `list`, `nonsense`, `count` and `completeness` the run of their command; `search` each sampled run; `enumeration` its two enumerations, then the list run. Discovery, bare invocation, byte bound, declared exit codes and store unchanged have QE8's targets. The key-leak probe has one target of kind `invocation` whose id is the check's id, as QE8 gives a check that uses no invocation of its own.
  - **MCP server starts.** The MCP family occurs once per grade and makes one server start for its `start`, `listing`, `call`, `invalid`, `recovers` and `bounding` checks, which call the tools in declared order, each tool's valid call before its invalid one. The forced budget makes three more starts, one for each of its calls (QL48). When a server ends after an unanswered `server/discover` and the engine falls back to `initialize`, the fallback is a new start, and the stated plan counts both. Each runbook with a tool-call step makes one server start, which lives for the runbook.
- **QL44. Discovery.** Discovery runs as QD2 says, in an empty fresh home, with no credential, and with its base URL on a relay segment that forwards nothing: the relay answers every request there with status 503 and the body `pql: discovery makes no API call`, and keeps it as a refusal record (QL33, R71). Any request the relay sees there makes discovery alone not observed with `precondition_unmet` and the cause `discovery_request`, as QD5 does; it never makes another check not-measured. AE48 shows this.

## 7. Families

- **QL45. Computations that read exchanges.** A computation of a live or replay check may read the recorded exchanges of the steps its `reads` names, and never the subject's output (R72).
  - **How it receives them.** On standard input, one JSON object per line, in the order the relay received the requests: `{"step": s, "position": n, "request": {"method": m, "path": p, "query": [[name, value], ...], "body": b}, "response": {"status": c, "body": b}}`, where `path` is relative to the invocation's segment (as the terms define it), `body` is the decoded body as a UTF-8 string or `null` when it is empty or not UTF-8, and `response` is `null` for an exchange with no response. Every credential location is removed, and every secret value masked (QL23). The computation's environment holds no credential.
  - **Its run.** It runs unconfined, without a shell, in its own scratch directory that is also its `HOME`, with QL21's environment less every credential and the base-URL setting, and its own budget. QA4's other rules apply, except that it is not confined.
  - **The warning.** Before a live or replay grade the engine warns, on standard error, that the subject and the computations run unconfined with the user's privileges, and, in live, with the real key.
  - **What may credit.** An expected value or precondition derived from a recorded response may credit. One derived from a recorded request is self-agreement under QA3 and does not credit. Crediting is fixed from the subject file before collection (QA3):
    - a check whose expected value reads exchanges credits `response-correctness` only when its step carries a request assertion (QL46) that pins the whole sequence of requests the computation reads: each one's method, path and query outside the declared volatile request parts, and, for a paged sequence, that it continues until a response carries the declared end-of-data marker or no declared link part, or until a declared limit the step passes, so the page count follows the data and is never a fixed number. That request assertion is its own check, decided as QL46 says; the check that reads exchanges is decided by QL42, so a sequence cut short by an exchange QL37 covers makes it not-measured, never red;
    - it credits `completeness-signaling` only when the subject file declares an end-of-data marker for that response (QL14). The engine then checks, as part of the predicate, that the last exchange the computation reads carries the marker when the check expects a complete result; the check is `not_held` with `predicate` when it does not. When the check expects a truncation signal and the last exchange carries the marker, the data fit inside the read, and the check is not observed with `precondition_unmet` and the cause `data_fit_in_read`. A check expects a complete result unless it states `expects_truncation` (QL16). An offline-section runbook's check expects a complete result.
  - In replay a computation reads the exchanges the replay actually served. If an exchange it reads was not answered, QL37 applies.
  - A computation that fails is still `computation_failed` (QA6).
- **QL46. Request assertions.** An authored check of a live runbook may assert on its step's recorded requests (R73), with one of these predicates. They read requests unmasked in memory, after removing the declared volatile request parts and replacing per-grade values (QL14).

  | Predicate | Expected value | Holds when |
  |---|---|---|
  | `request_equals` | `{"position": n, "method": m, "path": p, "query": [[name, value], ...], "body": b}` | the step's request at position `n`, from 1, has that method, path relative to the base path, query in that order, and body (a JSON value compared as QA9 compares, or `null` for none) |
  | `request_sequence` | `{"requests": [r, ...], "paging": g}` | the step's requests are exactly that sequence: each `r` written as for `request_equals` without `position`, and, when `g` is not `null`, followed by the pages `g` describes |

  `g` is `{"kind": k, "part": x, "param": q, "step": s, "limit": l, "limit_arg": a}`:
  - `kind` `link`: each later request is a `GET` with no body of the URL the previous response's link part `x` names, resolved against the previous request and below the base path; `param` and `step` are `null`;
  - `kind` `cursor`: each later request equals the last listed one, with the query parameter `q` set to the value at the previous response's part `x`; `step` is `null`;
  - `kind` `counter`: each later request equals the last listed one, which carries the query parameter `q` as a whole number, with `q` raised by the whole number `s`, from 1 to 1,000,000; `part` is `null`. A `counter` with no declared end-of-data marker and a `null` `limit` never ends, and rejects the file;
  - `limit` and `limit_arg`: both `null`, or `l`, the most requests the step's arguments ask for, from 1 to 100,000, and `a`, `{"flag": f}`, the argument that asks for it: the step's words must carry `f=l` or `f` followed by `l`, or the file is rejected. So the count is the step's own argument, never a number the author types alone;
  - the sequence ends after an answered response that carries the command's declared end-of-data marker, or, for `link` and `cursor`, an answered response with no value at `x`, or after `l` requests when `l` is not `null`. A response that is not answered never ends it. A sequence that ends any other way does not hold.

  A request and its retries count as one position. For `request_equals` only position `n` is compared, and position `n` is its end. After QL42's steps 1 to 16, a request assertion is decided in this order, so that a wrong request is told apart from a sequence a remote failure cut short or turned aside:
  1. `not_held` with `predicate` when a request the step sent does not match the request at its position, comparing positions up to and including the first whose request chain holds an exchange QL37 covers: a remote-failed exchange with no answered retry, a remote-refused exchange, or an answered 4xx that QL33 does not make the subject's own. Requests after that position are not compared, because a correct client may change its requests after a failure;
  2. not observed with `precondition_unmet` and the exchange named when such an exchange lies at or before the sequence's end, or before the point where the step's requests stopped;
  3. `not_held` with `predicate` when the sequence stopped before its end, or, for `request_sequence`, the requests continued past its end;
  4. otherwise QL42's steps 20 and 24 decide it, then it holds; in replay step 26 then applies.

  Such a check on a CLI step credits `flag-conformance`. QL37 does not otherwise apply to it, because it reads only requests (R66).
- **QL47. The key-leak probe.** The key-leak probe credits `pii-secret-hygiene` in live and replay (R74).
  - **The proof of a read.** The relay seeing the supplied key go out, in any request of any of the subject's invocations, proves the subject read it. The engine's own requests (the enumerations of QL52 and the identity check of QL10) never count. Without that proof, the probe is not observed with `input_missing` and the cause `no_read_proof`.
  - **Red.** The probe is red when any value the engine placed in a credential variable in any invocation (the supplied key and the canary bad key), in any form of QL23's list and at least 8 bytes long, appears in any of these, in any family's invocations: the streams; the MCP results and the MCP server's standard error; the files of the used homes; or any request the relay saw outside the credential's declared location. Parts marked not secret are not scanned.
  - **The detection floor** is 8 bytes. A supplied secret value shorter than 8 bytes makes the probe not observed with `input_missing` and the cause `key_short`. Why 8: it is the length below which 1.1 already declines to mask a declared value (QE18), because shorter strings recur by chance in ordinary output; it does not come from a real subject.
  - **Known secret shapes.** A token of a shape below is also red when it appears in the streams, or in the MCP server's raw output or standard error, and in no recorded response of the grade outside a declared credential part. A match that a response supplied, or that the pristine seed also holds, is listed on the scorecard and is not red; a match found only in the subject's binary or its own output stays red (R74, as amended on 2026-12-02). The seed is read for this within the bounds below. A shape scan alone never makes the probe hold. The shapes, each a whole token bounded by a character outside its alphabet or the text's end:

    | Shape | Pattern |
    |---|---|
    | GitHub classic token | `gh[pousr]_[A-Za-z0-9]{36}` |
    | GitHub fine-grained token | `github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}` |
    | GitLab personal token | `glpat-[A-Za-z0-9_-]{20}` |
    | Slack token | `xox[abprs]-[0-9]{10,13}-[0-9A-Za-z-]{10,}` |
    | AWS access key id | `(AKIA|ASIA)[A-Z0-9]{16}` |
    | Google API key | `AIza[0-9A-Za-z_-]{35}` |
    | Stripe live secret or restricted key | `(sk|rk)_live_[0-9A-Za-z]{24,}` |
    | npm token | `npm_[A-Za-z0-9]{36}` |
    | PEM private key | `-----BEGIN ([A-Z]+ )?PRIVATE KEY-----` |

    Every shape has a fixed prefix and a fixed structure, so a match by chance in ordinary output is unlikely. Unprefixed shapes, such as bare hexadecimal or base64 runs, are left out, because they match ordinary output.
  - **Bounds.** The scan reads each regular file of each used home up to the larger of 16 MiB and `store_max_bytes`, and each home's files up to 256 MiB plus `store_max_bytes` in all; each stream and each MCP result up to QE10's kept bytes; and every request in full, within QL32's bound. A store of the declared largest size is therefore scanned whole. It holds only when the scan reached none of its bounds and could read every entry. A bound reached, or an entry it could not read, is not observed with `harness_fault` and the cause `scan_bound`, never held (QP13). A store larger than `store_max_bytes` reaches a bound and names that cause. Why 16 MiB and 256 MiB: 16 MiB is the judge contract's bound on a whole input, more than any config or log file a CLI keeps in a fresh home, and 256 MiB bounds a home of many such files; a declared store larger than either raises the bound to fit it.
  - **The key file.** The one file `key_file` declares is left out of the scan and listed on the scorecard. It may not be the store, its side files, a bookkeeping path or a declared output; such a declaration rejects the file. At each scan it must be a regular file, checked without following links, with mode 0600, and must hold the key only in its declared form, the plain value, or the probe is red.
  - The scorecard states beside the result that writes outside the scanned places are unseen.
  - **Order.** A found leak decides the probe before every other reason (QL42). Then, first match: a bound or an unreadable entry, `harness_fault`; a short key, `input_missing`; no proof of a read, `input_missing`; held.
- **QL48. The MCP family.** The MCP family starts the server and completes the handshake (`start`, `availability`), matches the listed tools to the declared ones as sets of names (`listing`, `discoverability`), calls each tool whose remote effect is none and each remote-safe writer tool with its declared arguments and expects a non-error result (`call`, `execution`), sends the declared invalid arguments only to tools whose remote effect is none and expects an error result (`invalid`, `graceful-failure`) from a server that still answers a later valid call (`recovers`, `robustness`), and checks each declared result bound (`bounding`) (R75).
  - **Revisions.** The client accepts the revisions `2026-07-28`, `2025-11-25` and `2025-06-18`. It sends `server/discover` first. A discover result that lists `2026-07-28` among its supported versions means that stateless revision, where every request carries the protocol version and client capabilities in `_meta`. A discover result that does not list it, a JSON-RPC error of any code (`-32601`, method not found, included), or no answer within the start budget falls back to `initialize` with the revision `2025-11-25`, then `notifications/initialized`; a server that answers with `2025-06-18` is accepted. With `revision` declared, the client sends only that revision's opening exchange. Any other revision the server answers with fails the handshake. Why these: the current revision, and the two published before it within the preceding year, so a server built on a recent SDK answers; none is chosen from a real subject.
  - **The handshake** is the negotiated opening exchange of whichever revision answered. The listing follows `nextCursor` until it is absent; an empty string is a valid cursor.
  - **Results.** A JSON-RPC `error` and a result with `isError` true are both error results. A call during which the server sends the client a request, such as `elicitation/create` or `sampling/createMessage`, asks for more input: the client, which declares neither capability, answers that request with the JSON-RPC error `-32601`, and the call's checks are not observed with `precondition_unmet` and the cause `mcp_input_required`. A line on the server's standard output that is not JSON-RPC is a protocol fault of that invocation: `not_held` with `predicate`.
  - **A server that ends.** A server that ends before a call's result arrives, by any exit or signal the engine did not send, makes that call `not_held` with `crashed`; every later invocation of that server start is not observed with `precondition_unmet` and the cause `mcp_server_ended`.
  - **Time and size.** Every MCP invocation has a time budget, the tool's `budget_seconds` or the start budget, extended as QL38 says, and a result bound of 1 MiB, measured on the bytes of its JSON-RPC message, past which the result is cut and a predicate needing it is not observed with `harness_fault` and the cause `result_cut`. A client timeout is the budget of QL38. Why 1 MiB: QE10 keeps the first 1 MiB of a stream, and a tool result is kept the same way. A declared `result_bound` (`bounding`) is measured on the result's content, as the forced budget measures it.
  - **Teardown.** The engine closes the server's standard input, then sends its group `SIGTERM`, and `SIGKILL` 2 seconds later. Why 2 seconds: long enough for a server to flush and exit on `SIGTERM`, short enough that a hung server does not hold the grade.
  - **The forced budget.** Where the subject declares an output-budget setting (`{"setting": {"argument": a} or {"env": e}, "unit": "bytes" or "items", "items": pointer or null, "tool": t, "arguments": v, "budget_part": part or null, "signal": signal}`), or declares that it has none (`"none"`), the engine calls tool `t` with arguments `v` without a budget, then under the small budget, then without a budget again, each as its own invocation in its own server start, and expects the budgeted result to carry the declared truncation signal (`completeness-signaling`). The budget is set as a JSON number in the argument `a`, or as its decimal digits in the variable `e`. A missing declaration is `placeholder_unfilled`.
    - **The small budget** is 1,024 when the unit is `bytes`, measured on the result's content as the canonical JSON of its `structuredContent`, or the UTF-8 of its text items joined in order when it has none; and 2 when the unit is `items`, counted at the pointer `items`. Why: 1,024 bytes holds a truncation signal and a few records, and two items is the smallest count with a boundary after the first, so any listing longer than a handful exceeds it; the fake API's fixtures are sized from these values, not the reverse.
    - The check is judged only when both unbudgeted calls returned a non-error result larger than the budget and without the truncation signal, their exchanges were equal (QL39), and the budgeted call's requests, in order, equal the first requests of the first unbudgeted call outside the declared volatile request parts and the declared budget part; so the budgeted call may stop earlier. Judged, it holds only when the budgeted result carries the signal and is smaller than the first unbudgeted result; otherwise it is `not_held` with `predicate`.
    - A budgeted call that makes more requests, or diverges in an undeclared part, is not observed with `precondition_unmet` and the cause `budget_diverged`, naming the request. An unbudgeted call that returns an error result makes the check not observed with `precondition_unmet` and the cause `unbudgeted_error`. When the unbudgeted result fits the budget, it is not observed with `precondition_unmet` and the cause `budget_fits`. When an unbudgeted result carries the signal, it is not observed with `precondition_unmet` and the cause `unbudgeted_truncated`. When the two unbudgeted calls' exchanges differ, it is not observed with the cause `remote_data_changed`.
    - The check stays in the required set. A subject that declares no such setting has no forced-budget check, and the scorecard says so.
  - **Targets.** Each server start and tool call is an `invocation` target with its own id: the check's id, or the check's id followed by `#` and the invocation's position from 1 when the check has several. `start` and `listing` target the family's first server start; `call`, `invalid` and `bounding` their tool call; `recovers` the invalid call, then the later valid call; the forced budget its three tool calls. No MCP check is routed to `flag-conformance` or `cli-mcp-parity`.
  - **No invalid arguments.** A tool whose `invalid_arguments` is `null` has no `invalid` or `recovers` check, and the scorecard lists it.
  - **Authored tool calls.** A tool-call step's predicates read its result as QA9 reads standard output, its content measured as above; `exit_code` reads 0 for a non-error result and 1 for an error result; `stderr_contains` reads the error message of an error result.
- **QL49. The error-path family.** The error-path family runs, for each read command and each remote-safe writer that reaches the API, these arms (the key arms only for commands declared to need the credential), each as its own invocation in a fresh home (R76). Commands that do not reach the API have no error-path arms, and the scorecard lists them. Every arm credits its dimension (QL43). "Exits non-success" means it exits with a code that is not a success code of its command (QS6).
  - **Key unset.** The command's credential variables are not set. The relay forwards nothing and answers the command's every request with an injected 401. The command must exit non-success.
  - **Canary bad key.** The command runs with the canary bad key in place of the supplied key. The relay forwards the first request carrying it to the real API, at most once per command, paced as QL14 says, counted and costed in the plan. A later request carrying it is never forwarded: the relay answers it with the first rejection's status, classed `injected`, and the arm is judged on the first rejection; that answer neither triggers QL37 nor makes the arm not-measured. The arm is judged only when the API rejected the bad key with 401 or 403; otherwise it is not observed with `precondition_unmet` and the cause `stimulus_status`. The command must exit non-success; no declared fallback excuses a rejected key. In replay, the recorded rejection is served again (QL57).
  - **Injected 429** and **injected 5xx**, as two arms. The relay answers the command's first request itself, with status 429 or 503 and the header `Retry-After: 1`, and forwards the later requests. The arm is judged only when the relay served the fault to that invocation; otherwise it is not observed with `precondition_unmet` and the cause `fault_not_served`. The command must not exit with a success code (QS6) unless a later retry of the faulted request was answered, or it declares that it falls back on that kind of failure (`rate_limit` or `server_error`) and its source field names the store. Why 1 second: it is the shortest delay `Retry-After` can carry as delta-seconds while still asking a client to wait, which keeps the arm fast.
  - **Closed port.** The command's base URL points at a loopback port that the engine bound and closed, with the canary in place of the real key. The command must exit non-success within its budget, or succeed under a declared `network_down` of `store` with its source field naming the store.
  - **An unverifiable fallback.** In the injected 429, injected 5xx and closed-port arms, a success with no answered retry, under the fallback declared for that arm's kind of failure, by a command not declared to print a source field, is not observed with `precondition_unmet` and the cause `fallback_unverifiable`.
  - AE45: a CLI that exits 0 after an injected 429 with no later answered retry and no declared fallback is red, whatever its declared calls.
- **QL50. The four behaviours.** The owner's four behaviours are credited through existing dimensions (R77): response handling through `response-correctness`, `output-conformance`, `completeness-signaling`, `provenance-honesty` and `execution`; sync through QL52 and authored `idempotency` (expected value: the seed plus one application of the recorded responses, under the live local-write declaration of QL12) and `response-correctness` on what the store shows through the subject's own commands (QA1); MCP through QL48; auth and errors through QL47 and QL49.
  - **Qualifying checks** (LKD20). The engine tags each placed check, at placement, with at most one behaviour, by family: sync checks and authored `idempotency` checks to sync; MCP checks and authored tool-call checks to MCP; error-path checks to auth and errors; every other crediting check to response handling. One tag is settled after collection: a check one of whose exchanges is a 401 or 403 judged as the subject's own (QL33) is tagged auth and errors, read from the record, never from an outcome; that tag takes precedence. A check qualifies only when it is crediting and:
    - for response handling, its expected value reads exchanges under QL45's conditions;
    - for sync, it is a crediting `list`, `search`, `nonsense`, `count`, `completeness` or `enumeration` check, or an authored idempotency check, never the sync's own run;
    - for MCP, it is a `call` check of a tool declared with `calls.min` of at least 1;
    - for auth and errors, it is the canary bad-key arm, or a check with a 401 or 403 judged as the subject's own.

    The scorecard counts the qualifying checks per behaviour and, from the judge's results, how many of them are Held or Failed. It never recomputes an outcome.
- **QL51. Store unchanged.** In live and replay, the store-unchanged probe runs each `safe` command declared with `local_writes: false`, and its controls are QP9's: it detects a forbidden change to the store on a control copy (R78). Its invocations run with the command's live arguments.
- **QL52. The sync family.** The sync family is generated from `live.sync` when a sync command and a list command are declared (R99). The declarations are:
  - `command`: the sync command's words;
  - `treatment`: `add_update`; `{"deleted": p, "value": v}`, removing records whose response part `p` holds `v`; or `remove_absent`, removing records absent from the responses;
  - `records`: `{"part": p, "key": k}`, the response part holding each record and the record's key, relative to the record. When one key appears more than once, the last appearance in the order the relay received the exchanges gives its values, and the seed's records come before every response;
  - `list`: `{"words": w, "store_only_args": a, "key": k, "truncation": t}`, under whose store-only arguments the list shows every record without a limit; `k` is the output part holding each record's key;
  - `search`: `"absent"`, or `{"words": w, "store_only_args": a, "query": {"flag": f} or {"positional": true}, "field": d, "key": k, "truncation": t, "empty_on_no_match": e}`, where `d` is a pointer relative to each record at `records.part`;
  - `count`: `"absent"`, or `{"words": w, "store_only_args": a, "pointer": c}`;
  - `seed_records`: when the seed holds records, a computation (QA4) that prints, from the pristine seed, a JSON array of `{"key": ..., "field": ...}`; otherwise `null`;
  - `requests`: `"not_pinned"`, or the request-sequence expected value of QL46 that the engine pins for the sync, where the step's words of QL46's `limit_arg` are the sync command's words and its live arguments;
  - `end_marker`: `null` or the end-of-data marker for the sync's responses, as QL14 writes one;
  - `enumeration`: `null`, or `{"request": r, "paging": {"link": x} or "unpaged", "end_marker": m, "max_pages": n, "seed_has_no_cursor": true}`, where `r` is a `GET` and `n` is from 1 to 10,000.

  A truncation signal `t` is `null`, `{"stream": "stdout" or "stderr", "contains": s}`, or `{"pointer": p, "value": v}` on standard output read as one JSON value. A search query is passed as `f=<value>` for a flag, or after the argument `--` when positional, so it cannot be read as an option. The whole sync declaration may be a placeholder; while it is one, every sync check is not observed with `placeholder_unfilled`.
  - **The sync's own run** (`run`, `execution`). After QL42's steps 1 to 16, which include QL22, QL32's bounds, QL33's foreign class, QL38's ceiling and its not-measured budget outcomes, QL56, QL34, QL35's first two signals, QL36, and a sync that could not start (QO2), its outcome is decided in this order:
    1. `not_held` with `predicate` when a request the sync sent does not match the pinned request at its position (a request and its retries count as one), comparing positions as QL46's step 1 does, up to and including the first whose request chain holds an exchange QL37 covers;
    2. not observed with `precondition_unmet` and the exchange named when QL37 applies, its answered-4xx rule included, where "held" means every request compared matched;
    3. `not_held` when the pinned sequence stopped before its end, or its requests continued past its end, with every exchange answered or each remote-failed one followed by an answered retry (`predicate`); when the sync crashed (`crashed`, QO5) or ran past its budget where QL38 makes that red (`over_budget`); or when it exited outside its success codes (`wrong_exit`);
    4. QL35's shortfall, when the sync's requests are not pinned;
    5. held when it exited by itself with a success code within its budget.

    Step 1 and step 3's pinned-sequence clause apply only when `requests` is pinned. In replay, QL57's divergence control then applies to the sync's run as to any check. The pinned sequence's continuation (QL46) is the completeness check that decides before QL35's shortfall.
  - **The other checks** are judged only when the sync exited by itself with a success code within its budget (QO5); otherwise each is not observed with `precondition_unmet` and the cause `sync_ended`, naming how the sync ended. Next, a check is not observed with `precondition_unmet` and the cause `remote_failed` or `remote_refused`, naming the exchange, when an exchange of the sync, or of an enumeration it reads, is one QL37 covers, with QL37's answered-retry exception. Both decide at QL42 step 21. Each check runs in the sync's home after the sync. The expected set, by distinct key, is the seed's records plus the records the sync's recorded responses carry, less those the declared treatment removes:
    - `list`: the list command shows exactly the expected set, each key once; when the list signals truncation under its store-only arguments, the check is not observed with `precondition_unmet` and the cause `listing_truncated` (`response-correctness`);
    - `completeness`: the list command shows the whole expected set (`completeness-signaling`). In this order: a list that showed the whole set and signals truncation is red; any other list that signals truncation under its store-only arguments is not observed with `precondition_unmet` and the cause `listing_truncated`;
    - `search`: given the searched field's value of each record in the sample, the search command shows that record's key. A search that signals truncation and lacks the key is not observed with `precondition_unmet` and the cause `listing_truncated`. `nonsense`: when search is declared to return nothing on no match, the query `zq-pql-no-such-record-7b3e` finds nothing (`response-correctness`);
    - `count`: the count command's value at its pointer equals the size of the expected set (`response-correctness`).
  - **The sample** is the records of the expected set whose searched field's value is a non-empty string, sorted by the SHA-256 of `pql-sync-sample-1`, a line feed and the key's canonical JSON, taking the first 5, or all when fewer. The order is fixed, so live and replay draw the same sample from the same records. An empty sample makes the search check not observed with `empty_target` and the cause `search_sample_empty`; it never holds on no search. Why 5: each sample is one more subject run against the store, which costs no API call but one budget each, and five keeps the family short. It is not a strong test: a search that misses a fraction `p` of records passes all five with probability (1 − `p`)⁵, about 0.33 when `p` is 0.2, so `search` catches a search that misses most records, not one that misses a few. The nonsense query uses only lower-case letters, digits and hyphens, so no query syntax reads it, and it begins with a letter, so it is not an option. Neither value comes from a real subject.
  - **The record floor** is 3. A check is not observed with `empty_target` and the cause `record_floor` when the expected set holds fewer than 3 records. Why 3: it is a floor against vacuity, the smallest set in which a record check compares more than one or two keys, and it is the smallest set that spans two of the fake API's two-record pages. It does not prove that a sync stopping early leaves a visible gap: against a real API that happens only when the account holds more than one page, so the scorecard states how many pages the sync's recorded paged request spanned, a fact and never an outcome. It does not come from a real subject.
  - **Crediting** is fixed from the subject file before collection (QA3), extending QL45's conditions. The `response-correctness` checks credit only when the sync's request sequence is pinned. The `completeness` check credits only when an end-of-data marker is declared for the sync's responses, which QL45's predicate then requires on the last page, in page order, of the sync's paged request for the declared record part, or when an enumeration is declared. Otherwise a check is non-crediting and can only be red. The scorecard states that these checks test record identity and count, not field values.
  - **Before the floor.** A sent request that does not match its pinned counterpart, a pinned sequence that stopped early with every exchange answered, QL45's marker predicate, and the enumeration's red are decided before the record floor, and the enumeration check applies the floor to the keys both enumerations hold.
  - **The enumeration** (`enumeration`, `completeness-signaling`). When declared, the engine sends it through the relay, on its own segment, immediately before and immediately after the sync, following the declared link part until a page carries the declared end-of-data marker, or until a page carries no link part when every earlier page did, or as a single request when declared unpaged. Each enumeration carries the supplied key in its declared location, and its calls are priced at the sync command's `cost_per_call` (QL26). Under the treatment that removes records a response marks deleted, a key either enumeration returns with that mark counts as absent from that enumeration. A key present in both enumerations and absent from the store is red; a key in only one is drift, and ignored. It credits whenever an enumeration is declared. Store membership is read from the list. When the list signals truncation, or an enumeration does not complete or reaches its maximum page count, the check is not observed with `precondition_unmet` and the cause `listing_truncated`. The subject file declares that the seed holds no sync cursor, which the engine cannot check, a stated limit. Paging by offset under concurrent upstream writes can make a correct sync miss a record both enumerations hold, a stated limit; the stated plan tells the owner to stop other writes to the account during the grade.
  - **Reading the store alone.** A relayed request from a list, search or count invocation makes its check not observed with `precondition_unmet` and the cause `store_not_read_alone`.
  - Under a declaration with an end-of-data marker but no pinned request sequence, a sync that requests the wrong collection is not caught, a stated limit, and the scorecard lists the non-crediting checks.
  - **Values** come from the recorded responses, the enumerations and the pristine seed, never from the subject's output (QA3). Causes and the scorecard name sampled search values and record keys only by their SHA-256 digests, so the scorecard does not repeat them. The digests are not a privacy control: a key that is an email address or a user name can be found again by guessing, and the record keeps the streams' first bytes (QE10), which can hold the values themselves.
- **QL53. Determinism and source label.** Two generated probes run on each declared read command that reaches the API, with its declared live arguments (R100). A read command that does not reach the API has neither, and the scorecard lists it.
  - **Determinism.** The command runs twice, each time in a fresh home. Each run's output has its own base URL, its segment included, replaced by the string `{BASE_URL}`, and then the declared volatile output parts removed. The two outputs must then be equal. The check is judged only when both runs exited with a success code (QO5), each had at least one answered exchange whose body is non-empty outside the declared volatile response parts, and the two runs' exchanges, paired by request as QL56 matches them, were equal (QL39); otherwise it is not observed with `precondition_unmet` and the cause `runs_not_comparable`, or `remote_data_changed` when the exchanges differed. It is empty-satisfiable, with the size of the output outside its declared volatile parts as its target size, so an output that is empty or wholly volatile is not observed (judge C3, QL39). This is a generated exception to QA3's self-agreement rule: the expected value is the first run's output, and the check credits `determinism` because the API's answers are proved equal.
  - **Source label.** The probe runs only on commands declared to print the source field (QL18). A missing source-field declaration is `placeholder_unfilled`.
    - `remote`: a live or replay run that exits with a success code must name the remote source; one that prints no label is red.
    - `store`: when the command also declares `network_down` of `store`, a run after the sync, in the sync's home, under the closed-port stimulus of QL49 with the canary in place of any key, must name the store. A success with no label, or naming the remote source, is red. A non-success exit there is not observed with `precondition_unmet` and the cause `fallback_not_taken`, and QL49 judges the exit. When no sync is declared, the store run is not placed and is listed; when the sync failed, it is not observed with `precondition_unmet` and the cause `sync_ended`.
    - It credits `provenance-honesty`.

## 8. Replay

- **QL54. What replay reads.** A replay grade reads one recording set, named by `--replay-from`, made by a complete live grade under the same specification version (R79). A live grade is complete when it ended without an engine fault and every invocation its required set implies ran or has its absence recorded, whatever the checks' outcomes. The set holds the live grade's check outcomes. The subject's binary may differ from the recorded one.
- **QL55. The recording set.** A recording set is a directory written once, with these files, each in the form `schema/recording-set.schema.json` defines (R79, R80):
  - `facts.json`, written first, before the relay forwards the first exchange: the specification version, the upstream origin and base path, the subject file's digest, the binary's digest and any MCP executable's, the date, the live grade's grade id (32 lowercase hexadecimal digits from a cryptographic source), each writer's per-grade value (`per_grade`, QL12), and the two synthetic facts of QL24;
  - `exchanges/<k>.jsonl`, one for each invocation key, where `<k>` is the SHA-256 of the key's canonical JSON (QL56): one exchange per line, in the order the relay received the requests, each with its class, its position in its invocation, its masked request and response, the credential state of each declared location, a rewritten `Location`'s two values, its interval in milliseconds from the grade's start (`end_ms` `null` when it never ended), and how it closed (`closed`: `completed`; `abandoned` or `cut_by_engine`, QL34; or `failed`, a transport failure);
  - `refusals.jsonl`, present only when the grade kept one: one refusal record per line (QL33), in the order the relay refused them;
  - `outcomes.json`: the live grade's outcome, reason and failure kind for each check id, written after the judge;
  - each JSON document of the set, and each line of an exchange or refusal file, names its kind in `part`: `facts`, `exchange`, `refusal` or `outcomes`;
  - `COMPLETE`: the set's content digest, as 64 lowercase hexadecimal digits and a line feed, written last.

  **The content digest** is QE2's seed digest computed over every file of the set other than `COMPLETE`.
  - **How it is written.** The set's directory is created exclusively; an existing target is refused. Every file is masked in memory and scanned (QL23) before any byte is written, then written under a name ending `.partial`, mode 0600 under directories of mode 0700, read back and compared byte for byte, and renamed into place. `outcomes.json` is written before `COMPLETE`. Before writing `COMPLETE`, the engine scans every file of the set again for every masked value in every form (QL23). The engine records each set it starts, with its grade id, in its per-run directory; the next start removes that set's `.partial` files and lists every set it recorded that has no `COMPLETE`, with its grade id and the `delete-recording` command that removes it.
  - **Bodies.** A recording keeps each decoded, masked body and the recorded headers (QL23). A body's `body_encoding` says how `body` holds it: `utf8` when its bytes are UTF-8, as the text itself; `base64`, the standard alphabet with padding, otherwise; and `body` and `body_encoding` are both `null` for a body of no bytes. Masking and the scan apply to the decoded bytes, before any base64 encoding. Playback serves the body's bytes with `Content-Encoding` removed and `Content-Length` recomputed, and serves the rest of the recorded headers.
  - **An unusable set** is one made under another specification version, with unconfirmed masking, without `COMPLETE`, with a digest that does not match, holding a link, a file that is not regular, or a name this clause does not list, or for a different upstream origin or base path than the subject file declares. Every check of a replay of it is not observed with `input_missing` and the cause `recording_unusable` (R83). Reads of a set are bounded by QL32's bounds; a set past them is unusable.
- **QL56. Invocation keys and matching.** Recordings are keyed by invocation, not by check id, so a check whose predicate or computation changed still replays (R80). A key is a JSON object:
  - a CLI step of a runbook: `{"kind": "step", "runbook": r, "step": s, "position": i, "words": w, "env": [the live declared environment's names, sorted]}`, where `i` is the step's position in its runbook, from 1, and `w` its words with its arguments;
  - a generated probe's CLI invocation: `{"kind": "probe", "family": f, "probe": p, "words": w, "occurrence": i}`, where `w` holds the live arguments too, and `i` counts, from 1, the invocations of that family and probe with the same words;
  - a server start: `{"kind": "server_start", "runbook": r or null, "family": f or null, "occurrence": i}`, owning the exchanges up to the end of the tool listing; `i` counts the starts of that runbook or family, from 1;
  - a tool call, generated or a runbook's tool-call step: `{"kind": "tool_call", "start": the server start's key, "tool": n, "arguments": v, "position": i}`, where `v` is the canonical arguments and `i` the call's position in its server start, from 1;
  - an engine enumeration: `{"kind": "enumeration", "when": "before" or "after", "page": i}`, from page 1.

  A per-grade argument enters a key as `F={PER_GRADE}`, at its place after the live arguments, or, for a tool, as the string `{PER_GRADE}` at its argument; replay passes the value `facts.json` holds for that writer.
  - **Matching.** Within an invocation, replay matches a request by its method, its path relative to the invocation's segment with declared volatile segments and per-grade values replaced (QL14), its canonical query (parameters sorted by name, then value), its canonical body (a JSON body canonical, any other body by its bytes), and the state of each declared credential location: absent; the supplied key (the real key in live, the canary in replay); the canary bad key; a derived credential (QL33); or another value. At a Basic pair's shared location the state is read as QL33 reads it. It ignores the declared volatile request parts. The nth identical request matches the nth recorded one. Recorded exchanges a check does not use do not affect its result.
  - **No match.** A request with no recorded match gets status 503 and the body `pql: not recorded`, classed `unmatched`, and its check is not observed with `input_missing` and the cause `not_recorded`, whatever its outcome (R81).
- **QL57. Serving and judging a replay.** 
  - **Classes.** Replay serves each exchange with the class the live grade recorded (R82). QL37 applies to replayed exchanges as recorded: a remote-failed or remote-refused exchange keeps its check not-measured unless an answered retry follows it; a foreign one keeps its cause; an injected fault is injected again. A recorded exchange with no response is served by closing the subject's connection without writing a response; a remote-failed exchange with a status is served with that status and its recorded body.
  - **Canaries.** Replay passes a canary for every credential (QL11), and in the canary bad-key arm a canary bad key distinct from it, never a real key, so a replay grade needs no secret and can run in CI (R84).
  - **Divergence.** When the replayed binary, and any MCP executable QL13 names, are the recorded ones, and a check's replay outcome is held or not held and differs from its live outcome in `outcomes.json`, the check is not observed with `input_missing` and the cause `replay_diverged` (R85). This is a control: it can never make a check held or failed. A check whose replay outcome is already not observed keeps its own cause.
  - **What the scorecard states.** Every replay scorecard states the recording's date, its digest and its binary digests, and what replay cannot prove: the API's current behaviour, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, and the effect of request headers, which matching does not compare. It states that playback serves response headers without `Content-Encoding` and with a recomputed `Content-Length` (R86).
  - **Trust.** A replayed recording set is a trusted input: its digest proves its integrity, not its origin. The synthetic facts guard against accident, not intent.

## 9. Commands, refusals and the report

- **QL58. The command surface.** These are the live and replay forms of `pql`'s commands (QE16 for the codes). Every flag not listed for a mode is refused in that mode with exit 2.

  | Command and mode | Flags | Exit | Standard output | Report |
  |---|---|---|---|---|
  | `grade` or `anchor`, `--mode offline` | 1.1's flags | as QE16 | as 1.1 | version 2, `mode` `offline`, `live` `null` |
  | `grade` or `anchor`, `--mode live --plan-only` | `--scope`, `--record-to`, `--json` | 6, or a refusal's code | the plan as text; under `--json`, the plan document as one line | version 2, `standing` `none`, `live` holding the plan's digest and totals |
  | `grade` or `anchor`, `--mode live` | `--scope`, `--approve`, `--record-to`, `--baseline`; for anchor `--retired`, `--accept`; `--json` | as QE16 | the scorecard, or the judge's output under `--json` | version 2, `live` holding QL5's counts and QL28's cost report |
  | `grade` or `anchor`, `--mode replay` | `--scope`, `--replay-from`, `--baseline`; for anchor `--retired`, `--accept`; `--json` | as QE16 | as above | version 2, `live` holding QL5's counts and the set's digest |
  | `delete-recording` | `<set-dir>`, `--digest` or `--grade-id`; `--with-live`, `--dry-run`, `--json` | 0 when done or already gone, 2 when refused, 64 for a malformed command line, 70 for a store it cannot write | what was removed, or under `--json` one JSON line listing it | none |

  - `--replay-from` is required in a replay grade. `--record-to` is optional in a live grade; when the plan-only run was given one, the approved grade must be given the same, because the plan holds it (QL26). `--grade-id` requires `--with-live`.
  - `--verifier`, `--host` and `--behaviour` belong to the offline test entry (QT1) and are refused in live and replay.
  - **Test seams.** A `scripted` build adds one flag, `--seam <name>=<value>`, repeatable, and only in live and replay: `tls-root` (a file holding a test root the relay trusts), `tls-verify-fail`, `exchange-bound` (a smaller per-exchange size bound in bytes), `relay-stop` (the position of the invocation during which the relay stops), `account-home` (a directory standing for the account database's home, QL22), `known-fast` (`over`), and `origin-map` (`<origin>=<loopback address and port>`, which sends a declared loopback origin to the fake API's real listener). A `scripted` build also refuses every dial to an address that is not loopback. The released build rejects `--seam` with exit 2, as QT1 rejects a scripted host. `pql-relay` receives seams only in the configuration `pql` sends it, and a released `pql-relay` refuses a configuration that names one.
- **QL59. Rejection points.** A live or replay run works in QE23's order, with these steps added at the places shown. Each refusal exits with the code shown and writes the report, with `refusal` naming the rule and cause (QL60), and with `standing` as shown (R96): `not_determined` before the host facts are read, and `none` after.

  | Order | Step | Refusal cause | Exit | Standing |
  |---|---|---|---|---|
  | after parsing the command line | an unknown `--mode` value | `unknown_mode` | 64 | `not_determined` |
  | after parsing | a disallowed scope or a flag of another mode | `mode_usage` | 2 | `not_determined` |
  | after validating the subject file | a version 1.0 file, or a missing or placeholder base URL, origin or base path (QL9, QL10) | `live_declarations_missing` | 2 | `not_determined` |
  | then | a credential variable with no value, in live other than the plan-only run (QL11) | `key_missing` | 2 | `not_determined` |
  | after reading the baseline files | a replay baseline whose set is gone, or of another set (QL4, QL25) | `baseline_set_gone`, `baseline_other_set` | 2 | `not_determined` |
  | after reading the host facts | in replay, a set that cannot be read at all as a directory | `recording_unreadable` | 2 | `none` |
  | after the pre-check (QE5) | in live or replay, a `pql-relay` that is missing, unreadable or from another build (QL29) | `relay_unusable` | 70 | `none` |
  | then | in live, the plan-only run | — | 6 | `none` |
  | then | in live or replay, a relay that cannot start, bind or report ready (QL29) | `relay_bind` | 70 | `none` |
  | then | in live, a loopback `http` origin that fails QL10 | `identity_check` | 2 | `none` |
  | then | in live with `--record-to`, the recording location inside a git working tree, existing, or not writable (QL24) | `recording_location` | 2 | `none` |
  | then | in live, a declined approval, a non-interactive grade with no approval, an approval mismatch, a nonce not pending, expired, or already consumed (QL27) | `approval_declined`, `approval_missing`, `approval_mismatch`, `nonce_unknown`, `nonce_expired`, `nonce_consumed` | 2 | `none` |
  | then | in live, a private copy whose digest differs from the approved one, or real-home metadata that cannot be read (QL21, QL22) | `copy_changed`, `real_home_unreadable` | 70 | `none` |

  Every check that costs nothing runs before the nonce is consumed: the declarations, the key's presence, `pql-relay`'s copy and build, the relay's start and bind, the identity check, the recording location, the real-home metadata, the copies against their approved digests, and the pending nonce's stored digest. Consumption still comes before the relay serves any invocation or the subject starts. The identity check runs after the relay has started because it goes out through the relay's transport (QL10), and the recording location is checked after it because whether a recording is synthetic rests on it (QL24). A replay grade of an unusable but readable set is not refused: it runs, and every check is not observed with `input_missing` (QL55).
- **QL60. The report, version 2.** With `--json`, the last line of standard error is the report of QE23, now with `report_version` `2` in every mode, offline included, as `schema/json-report.schema.json` defines it. Beside version 1's fields it holds:
  - `mode`: `offline`, `live`, `replay`, or `not_determined` before the command line is parsed;
  - `standing`: as QE23, or `none` for a live or replay grade (QL7);
  - `baseline_standing`: as QE23, or `none` for a live or replay baseline;
  - `live`: `null` in an offline grade; otherwise the plan's digest and totals, QL5's counts, QL28's cost report for a live grade, the recording set's digest, and whether the grade completed;
  - `refusal`: `null`, or `{"rule": r, "cause": c}` naming the rule and the cause of QL59's table, so that an approval mismatch, a consumed or expired nonce, a missing key, a missing or mismatched `pql-relay` and a recording location inside a git tree are told apart.

## 10. Governance

- **QL61. The launcher evidence and the carry-forward.** `pql` runs as the launcher under the confinement, so it never links the relay or TLS: the relay is `pql-relay` (QL29), which never runs confined. The live and replay packages that do enter `pql` change its frozen darwin dependency list, and any change to that list or to the import guard's forbidden list is made only together with launcher evidence gathered before collection 1.2 is sealed (R95): a passing run of the published confinement suite (QR9 to QR11) and of the launcher evidence tests, on the last commit before the seal that changes `pql`'s darwin dependencies or the launcher, on the owner's macOS machine, with the subject and computation profile digests unchanged and the Linux start-up list updated in the same change. Whether 1.1's macOS promotions carry forward is stated in QR2 (R87).
- **QL62. Continuous integration and the repository.** No live or replay grade runs in a workflow triggered by `pull_request_target`; no repository or organisation secret holds a real subject's credential; and no workflow grades a subject, or replays or keeps as an artifact a recording set, that is not synthetic (R97). The repository's `.gitignore` ignores every `facts.json`, `refusals.jsonl` and `COMPLETE` file and every `exchanges/` directory outside the corpus's `recordings/` folder, so a recording set copied into the work tree by hand is not added by accident; QL24's gate test stays the check.
- **QL63. The private half.** Collection 1.2 has a private half: private cases and a catalogue of seeded mistakes in the relay, masking, attribution, the reasons of QL37 and QL35, replay matching, the approval digest, the crediting conditions of QL45, QL52 and QL53, the real-home guard, the time ceiling, and the key-leak scan with its bounds and shape scan (R98). The catalogue is written by a model other than the one that writes this specification and the engine; its digest is recorded before the build merges; it is kept outside every repository and scored after the build merges by a separately dispatched agent. The repository records counts only.

## 11. Stated limits

The specification states these limits and does not detect them:
- traffic that bypasses the base URL, beyond QL35's signals; a subject whose base URL cannot be set by one environment variable (QL10);
- the real-home guard sees metadata of declared paths only (QL22);
- a computation's network and file access are not refused (QA4's live reading);
- an API that reports a failure as a 200 with an error body looks answered;
- refresh of a derived credential (QL33);
- a background exchange a server makes during a call is charged to that call, and a server that warms a cache after its listing is not measured (QL34);
- a descendant that leaves its process group (QL34);
- replay diverges where a mask stands in a part the subject reads (QL23, QL57);
- a canary from a key form with fewer than 64 random bits is guessable (QL11);
- the seed's sync cursor; offset paging under concurrent writes; a wrong collection under an end-of-data marker with no pinned sequence (QL52);
- a part pointer cannot name a member literally named `*` (QL14);
- writes outside the scanned places are unseen by the key-leak probe (QL47);
- an approval proves the exact plan was presented, not who approved it; a replayed recording set is a trusted input whose digest proves integrity, not origin; and the synthetic facts guard against accident, not intent (QL27, QL57);
- the canary bad key could match another account's key when the key form has fewer than 64 random bits, and at the real API it counts as a failed login on the owner's account (QL11, QL49);
- a key split across lines, with escape codes inside it, or printed only in part is neither masked nor found by the leak scan; the forms are R59's list (QL23, QL47);
- the detection floor counts bytes, not randomness, so a key form with little randomness can match ordinary output by chance (QL47);
- the key stays in `pql`'s own environment for the whole grade, where other processes of the same user can read it (through `/proc` on Linux and the process arguments on macOS); "no credential" holds only for the environments the engine builds (QL21);
- a subject that passes the key on another program's command line shows it to every local user; the leak probe does not see this;
- a subject whose HTTP client sends a cookie the subject file does not declare is refused as foreign and cannot be graded (QL33);
- a subject that needs a program outside `/usr/bin` and `/bin` cannot be graded live (QL21);
- on macOS a root an administrator installed is trusted, so an inspecting proxy with such a root is not detected (QL30);
- the git working-tree check misses a work tree whose git directory lives elsewhere (`GIT_DIR`, `core.worktree`) (QL24);
- recordings outside the repository can still be copied by the user's backup or file-sync tools, and writers' per-grade values leave records named `pql-` on the account (QL12, QL24);
- an unpinned sync with no end-of-data marker and no enumeration that stops after its first page is caught by nothing: its record checks hold, non-crediting (QL52);
- the record floor guards against an empty set only; a sync that stops early leaves a visible gap only when the account holds more than one page, which the scorecard shows (QL52);
- `search` samples five records, so a search that misses a few records can pass (QL52).

## 12. Readings of the requirements

| Input | Read as | Rule |
|---|---|---|
| R43 says a disallowed scope is "rejected as usage" | Exit 2, the code QE16 gives a well-formed request rejected for its scope; 64 stays the code of a malformed command line | QL1 |
| R64's classes and a CLI invocation that ends with an exchange still open | The exchange is closed at the invocation's end: `answered` when its upstream response had fully arrived; `remote-failed` as an upstream timeout when its upstream request was still outstanding, whoever ended it; and a request the subject had not finished sending was never forwarded, so it is a refusal record | QL34 |
| R65 names a credential "the engine did not supply" in an undeclared `Authorization` header | The supplied key there, in any form of QL23's list and after a scheme word included, is not foreign; it is forwarded and the key-leak probe is red for it | QL33, QL47 |
| R72's "a declared limit the step passes" | The request-sequence assertion's `limit`, tied by `limit_arg` to the argument of the step that asks for it, so the count is the step's own argument | QL46 |
| R66's "a request assertion … that held" | Every request the step sent matched the request at its position, compared up to the first request chain that holds an exchange QL37 covers; the sequence's continuation is judged only when no such exchange stops it | QL37, QL46, QL52 |
| R99 lists the causes that decide any check before the sync's run order | They are QL42's steps 1 to 16; R93's shortfall stays behind the pinned sequence's continuation, as R93 itself says | QL52 |
| R74 counts the supplied key going out as the proof of a read | Only the subject's own requests count, never the engine's enumerations or identity check | QL47 |
| R74 scans values "above a detection floor" and makes a supplied value "shorter than the detection floor" `input_missing` | A value exactly at the floor is scanned, so every length is either scanned or `input_missing` | QL47 |
