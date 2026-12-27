# Grading a subject live and replaying the grade

A live grade runs a subject against its real API and checks what it did. A replay grade runs the same checks against a recording of one live grade, with no call to the real API. This guide covers how to prepare a subject file, how to approve and run a live grade, where its recording goes, how to replay it, and what neither grade can show.

The rules are family QL of collection specification 1.5, `docs/specs/conformance-collection-1.5/live-and-replay.md`. Where this guide and the specification differ, the specification governs. Version 1.5 is sealed; its seal note is `docs/specs/conformance-collection-1.5-seal.md`. Its predecessor is version 1.4. Version 1.5 changes how a recording masks a response that is JSON, what replay does with a recording made before it, where a command's rows are declared, and what a grade lists. It keeps what grades under 1.2, 1.3 and 1.4 recorded readable (see "Replay" and "Versions").

## What a live grade is

- It is opt-in. `pql grade` and `pql anchor` take `--mode offline` (the default), `--mode live` or `--mode replay`.
- It runs the subject with no confinement, on any operating system, with your privileges and your real key. Its computations run the same way. Its standing is `none`: neither named nor flagged. Before the grade, `pql` warns about this on standard error.
- The subject runs in a fresh home, set by environment only. The engine builds each process's environment from nothing: `HOME`, the XDG directories, `TMPDIR`, a short `PATH` of `/usr/bin:/bin`, `LANG`, `LC_ALL` and `TZ`, plus the variables the subject file declares, and on macOS `__CF_USER_TEXT_ENCODING`. A credential variable is passed only to a command or tool the file declares to need it. A subject that needs a program outside `/usr/bin` and `/bin` cannot be graded live.
- Every API request the subject makes through its base URL goes through a relay. The relay records each exchange with secrets masked and puts it in one class: answered, remote-failed, remote-refused, injected, foreign or unmatched. Expected values come from what the API actually returned.
- A replay grade accepts only the scopes `conformance` and `conformance+destructive`. A live grade accepts those and the steering scopes `steering`, `conformance+steering` and `conformance+destructive+steering`. Write them joined by `+`, as in `--scope conformance+destructive`. Any other scope is refused with exit 2. An offline grade separates scope tokens with a comma (`--scope conformance,destructive`); a live or replay grade writes them joined by `+`, and the comma form is refused there.
- A subject file's `live` section does nothing in an offline grade. What an offline grade checks is in `docs/offline-checks.md`.

## Install both programs

The relay is a separate program, `pql-relay`. Install it beside `pql`, from the same build:

```sh
GOTOOLCHAIN=local go install ./cmd/pql ./cmd/pql-relay
```

Build both from one clean, committed git checkout: no uncommitted or untracked change, with version-control stamping on (the default). `pql` compares the Go build information of the two programs and requires `vcs.revision` and `vcs.modified` to be recorded and equal in both. A released build also requires `vcs.modified` to be `false`. `go version -m "$(command -v pql)"` and the same for `pql-relay` show these settings. Otherwise every live, replay and plan-only run is refused (`relay_unusable`, exit 70).

`pql` looks for `pql-relay` only in its own directory, never on `PATH`. It refuses the run with the same cause when the relay is missing, wrongly owned, or writable by others. A plan-only run needs the relay too: the check comes before the plan is stated.

`pql-relay` uses only the operating system's trusted roots and dials the declared origin directly. It ignores every proxy variable. Live grading does not work behind a mandatory proxy, or behind an inspecting proxy whose root the system does not trust. On macOS, a root an administrator installed is trusted, so such a proxy is not detected.

## The subject file's live section

A live or replay grade needs a subject file of version `1.1`, `1.2`, `1.3` or `1.4`. A version `1.0` file is refused with exit 2. `pql create` writes a version `1.4` file with a placeholder, a sentence saying what belongs there, for every live value it cannot know. It writes none of the members that only version `1.3` or `1.4` allows (below), because each is a claim only you can make. A live grade is refused before anything runs while any value the plan needs is still a placeholder. The `live` section declares:

- **Base URL.** `base_url` names the one environment variable through which both the CLI and its MCP server take their API base URL. A subject whose base URL cannot be set through one variable cannot be graded live. The engine sets the variable to the relay's address for each invocation.
- **Upstream.** `origin` is `https://` and a host, with an optional port. `base_path` is `/` or a path under the origin that every API request must stay inside. A loopback `http` origin is accepted only for the repository's fake API, with the repository's synthetic credential values.
- **Credentials, by variable name.** `credentials` lists each credential the subject reads: the variable that carries it, where it travels in a request (a header with an optional scheme, a query parameter or a cookie), whether it is secret, the other part of a composite credential such as a Basic pair, and its form: a literal prefix, a length and an alphabet. The file never holds a value. The grade reads each value from `pql`'s own environment. A live grade whose variable is unset or empty stops before the plan is shown (`key_missing`, exit 2), and so does a value that does not follow its declared form (`credential_form_mismatch`). The refusal names the variable, never the value. `response_credentials` lists response parts where the API issues a credential the subject may send back, such as a session token.
- **Commands and MCP tools.** `commands` holds one entry per declared command, and `mcp.tools` one per tool: its remote effect (`none` or `writes`), whether a writer is remote-safe, whether it may write the store, the calls it makes per invocation (`min` and `max`, or `null` when it never reaches the API), what it does when the network is down, and the arguments its probes pass. A command with no entry never runs live, except for its help. `mcp` declares the server's executable and arguments, the revision, the calls a server start makes, and the tools.
- **Costs.** `cost_unit` names the one unit of every price. Each command and tool gives `cost_per_call` as a decimal in that unit. The plan multiplies these by the calls it counts.
- **Other declarations.** Volatile request, response and output parts, the sync command and its list, search and count commands, the live declared environment, response headers a recording keeps, arguments that expose personal data (no probe passes them), and the config paths the real-home guard compares. QL9 to QL20 define each.

A writer that is not remote-safe never runs. A run-once writer runs once per grade. Each remote writer whose `per_grade_arg` is declared gets a fresh per-grade argument, a value of `pql-` and 32 hexadecimal digits, so its effect can be told from an earlier grade's.

### What only a version 1.3 or 1.4 file may declare

A version 1.3 or 1.4 file may hold these members in `live.commands` entries and in `live.mcp.tools` entries. A file of an earlier version that holds one is rejected.

- **`destructive`, on a tool:** `true` when the tool can destroy data, `false` when it cannot. `true` is allowed only on a tool whose `remote_effect` is `writes`; any other tool is rejected. A tool declared `destructive` runs only in a scope that includes `destructive`. In any other scope, every check and runbook that would call it leaves the required set and is listed, as a writer that does not run is. That tool places no gap (see "Commands and tools that must not run"). A tool that destroys only local data cannot be declared.
- **`rows`:** where the rows of a command's or tool's output are. See "Rows in a live grade". A version 1.4 file may declare more in it: a `store` description, a reason for each description, `single_record` and `item`.
- **`must_not_run`:** a reason why the command or tool must not run live although it changes nothing. See "Commands and tools that must not run".

A placeholder in `destructive` rejects the file.

### The hint check

An MCP server lists hints with each tool, `readOnlyHint` and `destructiveHint`, that tell an agent which tools are safe to call. The hint check compares them with what the file declares.

It is placed once, when `live.mcp` is an object. It belongs to the `mcp` family, the probe `hints` and the dimension `discoverability`, and it never credits. It reads the server's first tool listing, over every declared tool the listing names, whether or not the tool runs in this grade.

| Result | When |
|---|---|
| red, `predicate` | a tool whose `remote_effect` is `writes` lists `readOnlyHint` `true`, or a tool declared `destructive` `true` lists `destructiveHint` `false` |
| not measured, `listing_incomplete` | the server did not start, crashed, ran past its budget, sent a malformed message or an error, a message was cut, or the listing did not reach its last page |
| green | otherwise |

The check is red only when a hint contradicts the file. A tool is compared twice: `remote_effect` with `readOnlyHint`, and `destructive` with `destructiveHint`. A comparison with a side that is missing, malformed or a placeholder contradicts nothing, and the tool is listed. A server that gives no hints is listed and never red. The other comparison of the same tool is still made.

The scorecard's next action for a red check names two causes: the server's hint is wrong, or you declared a reader as a writer to keep it from running. For the second, declare it `must_not_run` instead. That next action is on the scorecard only. The record's `next_actions` hold reasons, and `listed.hints` names each contradiction.

A file written before version 1.3 can turn red here in a replay that used to be green, because declaring a reader as a writer was then the only way to keep it from running. To correct it, move the file to version 1.4, set the tool's `remote_effect` to `none` and its `remote_safe` and `per_grade_arg` to `null`, and add `must_not_run` with the reason. You can replay the corrected file against the same recording set. You do not have to record again.

### Commands and tools that must not run

Some commands read only, yet cannot be called in a live grade: an expensive scan, or a read that costs real money. Declare `must_not_run` with a reason of 1 to 512 characters. The entry's `remote_effect` must be `none`, or the file is rejected.

```json
{
  "words": ["scan"],
  "remote_effect": "none",
  "remote_safe": null,
  "local_writes": false,
  "needs_credential": true,
  "network_down": "store",
  "fallback": [],
  "per_grade_arg": null,
  "live_args": [],
  "store_only_args": null,
  "prints_source": false,
  "volatile": {
    "request": [],
    "response": [],
    "output": []
  },
  "links": [],
  "end_marker": null,
  "must_not_run": "The scan reads every record and costs a call for each."
}
```

A tool is declared the same way:

```json
{
  "name": "export_all",
  "remote_effect": "none",
  "remote_safe": null,
  "local_writes": false,
  "needs_credential": true,
  "per_grade_arg": null,
  "invalid_arguments": null,
  "result_bound": null,
  "volatile": {
    "request": [],
    "response": [],
    "output": []
  },
  "links": [],
  "end_marker": null,
  "must_not_run": "The export reads the whole account."
}
```

The entry may leave out `calls` and `cost_per_call`, and a tool's entry may also leave out `arguments` and `budget_seconds`. A value you do give is checked and not used. Fill every other field. A placeholder left in such an entry still refuses a live grade and still keeps its effect on the verdict, so leave out the fields that are optional and fill the rest.

What the engine does with it:

- It starts the command only to read its help, as discovery does. It never calls the tool.
- Every generated check that would run it, and every runbook that uses it, leaves the live and replay required sets. That covers direct commands, MCP calls, the error-path arms and the sync family. When it is the sync command, every sync check and the source label's store run leave. When it is the sync's list, search or count command, the checks that run it leave, and the enumeration check leaves with the list command. The forced budget leaves when its tool is excluded.
- Its offline checks, its place in discovery and in the tool listing, and its hints are still judged.

A check that leaves for a destructive tool declared `destructive` in a scope without `destructive` is not removed by this rule, and it places no gap.

### Gaps

Removing a check can leave a dimension with nothing that could make it pass. For each dimension that lost a crediting check to `must_not_run`, the engine looks for a crediting check on that dimension that is still in the required set. When there is none, it places one check, family `exclusion`, probe `gap`, on that dimension. It is always not measured, with the cause `no_credit_left`, so the dimension cannot pass with nothing left. A dimension that keeps another crediting check can still pass.

Its next action is to add a crediting check on the dimension that runs another command or tool. A check with no command, not measured with `empty_target`, does not count as one that is left.

The gap is fixed before the run, from the file. It depends on no run.

### Rows in a live grade

A command or tool may say where the rows of its output are, so that an answer with no rows earns no credit. The declaration is `rows`: the string `none`, or an object with one or more descriptions and `may_be_empty`, which is `null` or a reason of 1 to 512 characters. A command's descriptions are `offline`, `live` and, in a version 1.4 file, `store`. A tool's object holds `live` only. A tool's description also names the `source`, `text` for the result's text items or `structured` for its `structuredContent`. `structured` takes the format `json` only. Offline rows and `single_record` are in `docs/offline-checks.md`.

Which description governs a run:

- `offline` governs every run of an offline grade, and no run of a live or replay grade.
- In a live or replay grade, `store` governs the run of the source-label check that reads the stored data. When the object has no `store`, `live` governs that run, its reason included.
- `live` governs every other run, including one that falls back to the stored data.
- A run whose description the object leaves out has none, and its checks run as if nothing were declared.

In a version 1.4 file each description may hold a reason of its own, `may_be_empty`. A description's reason is its own when it has one, and otherwise the object's. The object's `may_be_empty` is still required, and `null` there gives none. A reason on one description never reaches another: an empty answer from the stored data can be right because the store cannot apply a filter, and that must not excuse an empty answer from the API.

A tool whose result holds its JSON in one text item, among other text items, names that item with `item`, an integer from 0 to 65,535 that counts the result's text items only, from 0. It is allowed only with `source` `text`. The output is then that item alone, and a result with no such item is unreadable (`rows_unreadable`). Without `item`, the text items are joined in order, with one line feed between them for `ndjson` and nothing between them for `json`.

```json
{
  "rows": {
    "live": {
      "source": "text",
      "format": "json",
      "pointer": "/items",
      "item": 1
    },
    "may_be_empty": null
  }
}
```

```json
{
  "name": "list_items",
  "remote_effect": "none",
  "remote_safe": null,
  "local_writes": false,
  "calls": {
    "min": 1,
    "max": 2
  },
  "cost_per_call": "0.002",
  "needs_credential": true,
  "per_grade_arg": null,
  "budget_seconds": 30,
  "arguments": {
    "limit": 5
  },
  "invalid_arguments": null,
  "result_bound": 65536,
  "volatile": {
    "request": [],
    "response": [],
    "output": []
  },
  "links": [],
  "end_marker": null,
  "rows": {
    "live": {
      "source": "structured",
      "format": "json",
      "pointer": "/items"
    },
    "may_be_empty": null
  }
}
```

In a live or replay grade, rows change these checks: the live families `determinism` and `source_label`, the `call` and `bounding` checks of the `mcp` family, and the declared-exit-code, byte-bound and store-unchanged probes. The rows are counted from the bytes the engine drained, before any volatile part is replaced. Their rule is the same as offline: `rows_cut`, `rows_unreadable` and `zero_rows` make a would-be green check not measured when `may_be_empty` is `null`; a reason keeps the check green and not crediting. When both runs of a determinism check have zero rows and a reason is declared, the empty comparison does not apply. The rows rule comes last among a check's own rules. An earlier cause, such as `empty_comparison`, is decided first, except in the determinism case above.

A command or tool with neither `none` nor a description for a run is listed as unproven, when a check that reads rows is in the required set. The count works by run: a command with only a `store` description is unproven for its API runs.

A `store` description that no run uses is accepted. The grade lists it as unused, with the first of these reasons:

| Reason | When |
|---|---|
| `placeholder` | a placeholder in the file keeps the check out |
| `excluded` | the command, or the sync command, must not run live (see "Commands and tools that must not run") |
| `out_of_scope` | the requested scope leaves the command, or its source-label checks, out |
| `no_sync` | no sync is declared |
| `no_store_label` | every other case, such as a writer, a command with no `live.commands` entry, or a command that does not declare `network_down` `store` and a source field |

A check whose sync failed still uses its `store` description. An offline grade lists none.

The description that governs a check's run, and whether it has a reason, enter the check's id. Adding a `store` description or a reason where there was none gives those checks new ids, so a baseline from before has no entry for them.

### What the report lists

The stored record and the `--json` report hold a `listed` object for the grade, and the scorecard shows the same facts. It has the members `probes`, `refusals`, `rows`, `hints`, `exclusions`, `masks` and `stdin`. A member that does not apply to the grade's mode or scope is `null`. In a live or replay grade, `probes`, `refusals` and `stdin` are `null`, and `masks` is `null` unless the grade is a replay. The others hold:

- `rows`: the commands and tools read, those unproven, those declared `none` or may-be-empty, each description used with the rows counted, its reason and whether the reason is its own or the object's, and each `store` description no run uses with its reason;
- `hints`: for each declared tool the listing named, what the file declares, the two hints and whether they contradict it; the number of declared writers and of tools declared destructive. A server that returned no page of its listing, or a file whose `live.mcp` is not an object, has `null` here;
- `exclusions`: each entry that declares `must_not_run` with its reason and the checks and runbooks it removed; how many entries the file declares and how many ran; each gap; and each destructive tool the scope leaves out;
- `masks`, in a replay only: each check the replay guard changed, with the exchange that holds the broken response and the check's live outcome, and each check marked as resting on a masked response, with its next action (see "Replay").

A run refused before its required set is fixed has `listed` `null`. The stated plan holds the exclusions and the gaps too.

## Plan only, then approve

A live grade costs real calls and, at the real API, can change data. It does not start until you approve the exact plan.

1. Run with `--plan-only` to read the plan. It exits 6 without starting the relay or the subject. Exit 6 stops a script that runs under `set -e`, so handle it there:

   ```sh
   pql grade <subject-file> --mode live --plan-only [--scope conformance+destructive] [--record-to <dir>]
   ```

   The plan states the upstream, each credential's variable and location (never a value), the digests of the subject file, the binary, `pql-relay`'s copy and every declared file, the invocations and the most calls each command and tool can make, the sync's enumerations, the total calls and total cost in the file's unit, the worst case of 65,536 calls, the recording location, a nonce, and its own digest. It also prints the exact `--approve` value to give. With `--json`, standard output is the plan document alone, as one line. It holds the nonce and the totals (`totals.calls`, `totals.cost`, `totals.unit`). The plan's digest is not in it: read the digest, calls, cost and unit from `live.summary.plan` in the report on the last line of standard error.

2. Run the grade with that value:

   ```sh
   pql grade <subject-file> --mode live --approve <digest>:<calls>:<cost>:<nonce> [--scope conformance+destructive] [--record-to <dir>]
   ```

   The grade must repeat the plan-only run's subject file, command (`grade` or `anchor`), `--scope` and `--record-to`, because the digest covers the whole plan. It is refused when any of the four parts differs from the plan it builds.

Without `--approve`, the engine shows the plan on standard error and asks for the word `yes` on standard input. It accepts the answer only when standard input is a terminal. A non-interactive grade with no `--approve` is refused.

A mixed scope that includes `steering` adds a `steering` block to the stated plan, a dollar cap (`--steering-cap`) and a trial store. `docs/steering.md` describes them. A released build runs them with the installed Claude Code.

The plan also lists each entry that declares `must_not_run`, with its reason, and each gap. An excluded entry has every count and cost at zero in the plan. The plan's form is version 3. A plan, and an approval of it, made under an earlier collection version is not read: the approval is refused as `approval_mismatch`, and you run the plan-only step again.

The plan always carries these notices where they apply: discovery makes no API call; stop every other user of the real subject and every other write to the account during the grade; the canary bad key is sent to the real API as a failed login, which can lock the account; writers change the account's data.

Facts about approval:

- The plan-only run keeps its nonce as pending in the engine's store. A pending approval expires 24 hours after it was issued. The first use of an expired nonce is refused as `nonce_expired`. After that the engine has removed it, and it is refused as `nonce_unknown`.
- A nonce works once. A second or concurrent use is refused (`nonce_consumed`). A grade refused after the nonce is consumed, for example at the identity check or the recording location, needs a new plan-only run.
- The plan-only run binds a keyed hash of each credential value that is set when it runs. A grade run with a different value is refused as an approval mismatch. A credential that is unset or empty during the plan-only run is not bound, so the grade may then run with any value of it. Set every credential before the plan-only run.
- An approval proves that this exact plan was presented and approved, not who approved it. Keep the real key out of any agent shell's environment, and supply it only for your own run.
- The run has no cap and no stop for cost. The calls the relay observed, and any overrun of the plan's totals, are reported afterward on the scorecard, in the record and in the JSON report. Overruns are reported, never judged. Calls that bypass the base URL are not counted.
- A plan names whether it is for a grade or an anchor, so an approval for one cannot run the other.
- The stated plan prints `record_to`, the absolute recording path. That path can hold your user name in a home directory. A plan pasted into a shared place carries it.

## Recording

A live grade writes a recording set only when `--record-to <dir>` names where. Without it, the grade writes none, and its records carry no recording digest.

- The directory must not exist yet. It must be creatable and writable, and must not lie inside a git working tree. A recording of a subject that is not synthetic stays outside the repository, with mode 0700 directories and 0600 files. The check misses a work tree whose git directory lives elsewhere.
- Every file is masked in memory and scanned before any byte reaches disk, for the values and forms the specification lists. A body the engine cannot confirm it masked makes the set unusable, and so does a set in which no free number mask can be found (see "Masks in a recording"). A grade whose set is unusable still runs to its end and is judged. This is not complete coverage. These limits remain:
  - A recorded `Location` or `Link` keeps its query string, which can carry a signature or an authorization code. It is masked only where it matches a masked value.
  - A short masked value, such as a not-secret user name, also masks unrelated text that equals it.
  - A value is also found when JSON wrote some of its characters as escapes, such as `\u0026` for `&`, also when that JSON stands inside a JSON string. Other escaping, such as HTML's `&amp;`, is not read. A recording made before version 1.5 can hold a value written with JSON escapes in readable form.
  - Backup and file-sync tools can still copy a recording outside the repository.
  - Each writer's per-grade value leaves a record named `pql-` followed by hexadecimal digits on the account.
- The set holds `facts.json`, one `exchanges/<k>.jsonl` file per invocation, `refusals.jsonl` when the grade kept a refusal, `outcomes.json`, and `COMPLETE`, which holds the set's content digest and is written last. A grade that ends early, by a signal or an engine fault, leaves its set without `COMPLETE`, and the next live or replay start lists it with the command that removes it.
- Records and baselines stay in the engine's store, not in the recording set.
- Anything the repository says about a real grade is counts only.

### Masks in a recording

A masked value is replaced by a mask in the recording: `pqlmasked` and eight hexadecimal digits for text, and a number for a number. Until version 1.5 a mask could break a response that was JSON. A masked number or word in a body became text that no JSON reader accepts, so the replayed subject failed on a response the live subject read. Version 1.5 keeps a JSON body JSON.

- **What counts as JSON.** A body is treated as JSON when its decoded bytes are one JSON value, or when every line that is not empty is one JSON value, as in an event log of JSON lines. The content type is not read. A body nested deeper than 10,000 levels is not JSON. Every other text is plain text.
- **What is replaced.** The engine finds each masked value as before, then replaces by where the match lies:

  | The match lies in | What is replaced |
  |---|---|
  | a number | the whole number, sign, fraction and exponent included, by a number mask |
  | the characters between the quotes of a string or member name | the match, by a text mask |
  | the same, with a quote | the whole string or member name, by a text mask in quotes |
  | `true`, `false` or `null` | the value, by a text mask in quotes |
  | more than one of these, or the characters between them | the smallest object or array that holds the match, by a text mask in quotes |
  | more than one line of a body that is not itself one JSON value | the top-level value of each line it touches, by a text mask in quotes, with the line ends kept |

  Overlapping replacements are joined into one. The result is then read again as JSON. When a line or a body no longer parses, each replaced part grows to the object or array around it, and at last to the whole line or body.
- **Number masks.** A number mask is a whole decimal number from 2,000,000,000 to 2,147,483,647, so that even a 32-bit signed integer holds it. Every number uses the same range, so a mask does not show the size, sign or length of the number it hides. A recorded `Content-Length` can still show the length of what a body's masks replaced, as in earlier versions. Two numbers are the same when their exact decimal values are equal: `12345678` and `1.2345678e7` share a mask. When no choice of masks avoids a clash with the text the engine reads, the set's masking is unconfirmed and the set is unusable.
- **The same mask everywhere.** When a number is masked because it is a value the engine seeks everywhere, such as a credential, each equal number in a JSON body gets the same mask. So does its plain spelling (a minus sign if negative, no zero in front, no zero at the end of a fraction, no exponent) where it is a whole query value, a whole path segment or a whole string, and a run of digits that does not start with `0` and has no digit on either side. Every other spelling keeps a text mask, so `0012345678` never gets the mask of `12345678`.
- **The lists of masks.** Each exchange line in a set of `recording_version` `2` has `masks`, with a list for the target, the request headers, the request body, the response headers, the response body and the `Location`. Each list holds, for each span the engine replaced, where it starts, its length in bytes and, for a number mask that stands for a value the engine placed, that value's ordinal. A set whose lists name bytes outside their text, or are out of order or overlap, is unusable. Text that looks like a mask and is in no list is the API's own text.
- **Outside a recording.** A record, scorecard, stream or report shows `*` for a masked value, as before. A grade that writes no set gives no number masks.
- **In a live grade.** A live computation reads the exchanges with text masks, numbers included, because a number mask would let a computation succeed on a number the tool never printed. A check that a live computation leaves not measured because it read a text mask in place of a number is `replay_diverged` in a replay of the same programs. A masked string behaves as before.

## Replay

A replay grade runs the current checks against one recording set:

```sh
pql grade <subject-file> --mode replay --replay-from <set-dir>
```

- It needs no approval, no key and no network. It supplies a canary in place of every credential and serves the recorded responses from a relay that sends nothing upstream. It can run in continuous integration.
- It reads a set made by a complete live grade under collection specification 1.2, 1.3, 1.4 or 1.5, for the same upstream. A set made under 1.2, 1.3 or 1.4 has `recording_version` `1`, and one made under 1.5 has `recording_version` `2`. A set made under any other version, or one that pairs them otherwise, is readable but unusable. The set is read as written and is never rewritten. The subject's binary may differ from the recorded one.
- A set that is readable but unusable is not refused. The grade runs, every check is not measured (`recording_unusable`), and the grade is not complete. A set that cannot be read as a directory is refused (`recording_unreadable`, exit 2).
- A replay-only runbook matches only a set recorded while the file declared it for live. Reordering, adding or renaming credentials in the subject file shifts the masks, and those requests come out `not_recorded`.
- It matches each request, within an invocation, by method, path, query, body and the state of each credential location. A request the recording does not hold gets status 503 and makes its check not measured (`not_recorded`).
- When the binary is the recorded one and a check's replay outcome differs from its live outcome, the check is not measured (`replay_diverged`). This control never makes a check pass or fail.
- An edited file can lose that control. A check whose declaration changed, such as one that gained `rows`, has a new id with no live outcome to compare.

### Replay of a recording made before 1.5, and a red that rests on a mask

A set of `recording_version` `1` can hold a response that a mask broke. A response is broken in this sense when all of these hold: its content type, without parameters and letter case, is `application/json` or ends in `+json`; it holds a mask; it is not one JSON value; and it is one when each mask in it is replaced by the digit `1`. A check *depends on* the responses served to:

- each invocation it judges;
- each earlier invocation in the same home, a server start included: a runbook's earlier steps, and the sync before a generated check that reads its home;
- each step it compares;
- each step its computations read.

Only response bodies count. The guard has one exception: a check of a tool call does not depend on the earlier calls of its own server start, unless it compares or reads them.

- **The guard.** A check, other than the key-leak check, that depends on a broken response is not measured, with the reason `input_missing` and the cause `recorded_body_broken`, whether it would have been green or red. The next action is to record again with this version, or to grade live. The report names the first such exchange and the check's live outcome in the recording: `held`, `not_held`, `not_observed`, or `none` when the recording has none for its id.
- **The one exception.** When the replayed programs are the recorded ones, and the check's live outcome is the same result the replay gave, the result stands. It was seen on the real response. A subject that reads a broken response as an empty answer would otherwise come out green.
- **A set of version 2 needs no guard.** Every body that was JSON stays JSON, so a body that is not JSON there was not JSON before masking, and a red on it stands.
- **The mark.** A check that is red and depends on a response body that holds a mask is marked, in a set of either version. The mark changes no outcome. Its next action reads "This check was also red in the live grade." when the live outcome was red, and otherwise "A response this check depends on holds a mask, which may be the cause. A live grade settles it." A red does not become green or not measured by the mark: a live grade settles it.

Stated limits:

- A red of a check that depends on a broken response, whatever caused it, is not measured until a live grade.
- Lines of JSON, and JSON under another content type, are not guarded in a set of version 1. A red there is marked.
- Version 1 does not say whether a body was valid before masking. One that was invalid only because of the secret itself, such as a key without quotes, counts as broken. A body whose escape or quoted member name a mask cut does not parse with the digit either, so it is not guarded.
- A server that keeps a broken response from one call, in memory or in its home, can make a later call red, and that red stands.
- A red caused by a mask in a response header is neither guarded nor marked.
- Every replay scorecard states the recording's date, its digest and its binary digests.
- A replayed recording set is a trusted input. Its digest proves integrity, not origin. The set's synthetic facts guard against accident, not intent.

## Baselines and anchoring

Each mode keeps its own baseline lane: offline, `live`, and `replay/<digest>`, one per recording set. A grade reads only its own lane. A replay grade reads only the lane of the set it replays, and a replay baseline of another set is refused (`baseline_other_set`, exit 2), as is one whose set `delete-recording` removed (`baseline_set_gone`). A baseline of one lane named for a grade of another compares nothing: the checks come out missing or not compared, and the comparison is not measured.

`pql anchor` works in live and replay as in offline mode. An anchor of a live grade writes the live lane. An anchor of a replay grade writes the lane of its set, and a replay baseline is tied to that one set. A baseline written by this version has `baseline_version` `1.5`. Any anchor, offline included, writes this version. This version also reads baselines of versions 1.0 to 1.4. An older binary refuses a store holding a 1.5 baseline, as a 1.0 binary refuses a 1.1 baseline. The `--json` report's `report_version` is 5 in every mode.

When a check that the baseline holds is no longer placed, for example because its declaration changed and gave it a new id, the grade lists its old id and the cause, and prints `ids not in the new required set:` with the path of a file (on stderr with `--json`). That file is the retired list to give `pql anchor --retired`, once you have checked each cause. Do not build the list from the checks the comparison counts as `missing`: that class is the judge's, and is not the list of ids that are gone.

### Versions

| What | Written | Read |
|---|---|---|
| subject file | `1.4`, by `pql create`, without the optional members | `1.0` to `1.4`; a live or replay grade needs `1.1` or later |
| recording set | `spec_version` `1.5` with `recording_version` `2` | `spec_version` `1.2` to `1.4` with `recording_version` `1`, and `1.5` with `2` |
| baseline | `1.5` | `1.0` to `1.5` |
| stored record | `1.5` | none |
| `--json` report | `report_version` `5` | none |
| stated plan | `plan_version` `3` | none: the approval of a plan stated under an earlier collection version is refused as `approval_mismatch` |

## Deleting recordings

Recordings, live records and live baselines stay until you remove them.

```sh
pql delete-recording <set-dir> [--with-live]
pql delete-recording --digest <sha256> [--with-live]
pql delete-recording --with-live --grade-id <id>
```

`--dry-run` and `--json` apply to every form.

- A directory is removed only if it holds nothing but the set's own files, and not recursively. The command opens it without following links, and verifies the set's digest against `COMPLETE` before it removes any store entry.
- A verified set loses its replay records and its replay baseline lane. The live records and live baseline entries from the grade that made it stay unless you add `--with-live`.
- `--digest` removes the store entries that carry a digest, for a set whose directory is already gone. `--grade-id` requires `--with-live` and removes the live records and baseline entries of one grade id, the one way to remove those of a live grade that wrote no set. A live grade's id is on its scorecard and in its report.
- `--dry-run` lists what would be removed and removes nothing. A second run on a set that is already gone exits 0.
- Exit codes: 0 when done or already gone, 2 when refused, 64 for a malformed command line, 70 for a store the command cannot write.

## When a check is not measured

A remote failure or refusal makes a check not measured, never red. When the API answers 5xx, 429, 408 or a timeout, or refuses a request that carried the supplied key, the checks that read that exchange report that they were not measured, with the cause and the next action. An answered retry of a failed exchange by the subject clears it. An answered 4xx on a step expected to succeed is also not measured, but only when the step carries a request assertion that matched.

- A generated probe can still go red on remote state. For example, a 404 for a record deleted upstream is an answered response. Check every red against its recorded exchange before you act on it.
- A request that carried a credential the engine did not supply is blocked and makes its check not measured (`foreign_credential`).
- Time budgets measure the subject's own time. The relay's time and the length of upstream requests do not count against it, up to a ceiling.

## What bypass, unconfined computations and replay cannot show

- **Bypass traffic.** The engine sees only what passes the relay. A subject that sends a request elsewhere is not seen, apart from three signals: a redirect that leaves the base path on the upstream origin; output that carries a record key no response of the invocation and no seed record holds; and an invocation that exits successfully with every exchange answered but makes fewer calls than its declared `calls.min`. Each makes the checks of that invocation not measured. Calls that bypass the base URL are not counted.
- **Unconfined computations.** A computation, such as one that works out an expected value, runs with your privileges. That it reaches no network is its author's claim. Nothing refuses a path or a service. The real-home guard compares the metadata of the declared store and config paths before and after the grade, and a change makes every check not measured. It never reads a file, and a subject that reaches the real home another way is not seen.
- **Failures that look like successes.** An API that reports a failure as a 200 with an error body looks answered.
- **Cookies and odd secrets.** A subject whose HTTP client sends a cookie the subject file does not declare is refused as foreign and cannot be graded. A secret with a character outside every declared alphabet, such as a space, cannot be graded live.
- **Servers and refresh.** An MCP server's background exchange during a call is charged to that call, and a server that warms a cache after its tool listing is not measured. A subject that refreshes a derived credential between a refusal and its repeat is not measured.
- **Replay.** A replay shows that the subject's code, run again, does the same thing against the recorded answers. It cannot show how the API behaves today, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, or the effect of request headers, which matching does not compare. Replay also diverges from live where a recorded mask stands in a part the subject reads (see "Masks in replay").

### Masks in replay

A mask stands in place of the real value, so a replay can differ from the live grade where the subject reads a masked part. These are stated limits of version 1.5:

- A number mask keeps neither the size nor the order of the number it hides. A subject that sorts, compares or filters on it, reads it as a date, or is checked against the real value can be red in replay.
- A subject that loses digits of a large number, by reading it as a floating-point number or a 32-bit integer, can hold in replay, because a mask fits both. Only a live grade shows that.
- Arithmetic on a mask can land on another mask. Masks are 1,009 apart, which keeps a difference of 1 and of a common page size clear of one.
- A masked fraction or negative number becomes a positive integer, and a masked `true`, `false`, `null`, object or array becomes a string. A subject that depends on the type or the sign can fail in replay. That red is marked.
- A body that holds JSON but is not JSON by the rule above is plain text, so a mask can still break it for the subject: an event stream, JSON after a guard prefix or a byte order mark, JSON with `NaN`, and JSON nested deeper than 10,000 levels. A red there is marked.
- A check that a masked value is absent from the output holds in replay when the subject prints it, because it prints the mask. Only a live grade shows that.
- Number masks that a replayed request can miss. Each of these gives `not_recorded`, never a wrong match: a supplied credential value whose spelling as a number is not plain, such as `30941.8350`, takes a number mask as a JSON number and a text mask as a query value, and replay sends the number mask in both places; a live value made only of digits, under a key form that allows letters, takes a number mask inside a longer text where a canary with letters takes a text mask; and a number mask the subject sends back percent-encoded in a path does not match, because a path is compared as raw text.
- A subject that writes a number in another form than it read, such as with zeros in front or grouped digits, is not matched. A supplied value of digits that the subject builds into a longer number is not matched. A value masked only in its own place and sent back by the subject is not recorded.

## Limits that bear on the key

- **The key stays in `pql`'s environment for the whole grade.** The processes the engine builds hold no credential except where a command or tool needs it, but `pql` itself reads the real value from its own environment. Other processes of the same user can read it, through `/proc` on Linux and through process arguments on macOS. A subject that passes the key on another program's command line shows it to every local user, and the leak probe does not see this.
- **`pql-relay` holds the values in memory.** `pql` sends them over the pipe between the two processes, and unmasked exchanges cross that pipe back before `pql` masks them. A process of the same user can read either process's memory or open its pipes, where the system allows it. The relay writes no file.
- **Masking has a reach.** A key is masked and found in the forms the specification lists, across whitespace and escape sequences, through JSON escapes, and in runs of 16 characters or more. A key split by other characters, printed only in a shorter run, or written in another escaping, such as HTML's, is neither masked nor found. A masked number that the subject writes with an exponent or grouped digits, outside a number of a JSON body, is not masked in a recording set, a record or a report, and stays readable there. The leak probe looks for the values the engine placed. A leak of a derived credential the API issued is found only when it has a known secret shape.
- **Canary form.** The canary bad key is a failed login at the real API. When a secret credential's declared form has fewer than 64 random bits, the arm is not placed and its check is not measured.
- **Other local requests.** Any local process, or a web page through your browser, can send requests to the relay's port. One outside the grade's path prefix is refused, counted, and voids the checks running at that moment, so a busy machine can make checks not measured, never passed or red.

## Related

- `docs/specs/conformance-collection-1.5/live-and-replay.md`: the rules, QL1 to QL70, and the stated limits in section 11. QL23, QL55, QL56, QL69 and QL70 are the main ones this version changed or added; QS13 in `collection-rules.md` defines the row descriptions.
- `docs/specs/conformance-collection-1.5/schema/stated-plan.schema.json` and `recording-set.schema.json`: the plan and the recording set.
- `docs/offline-checks.md`: the offline checks, the delete-refusal check and `rows` for commands.
- `docs/promotion-guide.md`: naming a macOS release, which applies to offline grades only.
