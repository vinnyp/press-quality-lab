# Grading a subject live and replaying the grade

A live grade runs a subject against its real API and checks what it did. A replay grade runs the same checks against a recording of one live grade, with no call to the real API. This guide covers how to prepare a subject file, how to approve and run a live grade, where its recording goes, how to replay it, and what neither grade can show.

The rules are family QL of collection specification 1.2, `docs/specs/conformance-collection-1.2/live-and-replay.md`. Where this guide and the specification differ, the specification governs. Version 1.2 is sealed; its seal note is `docs/specs/conformance-collection-1.2-seal.md`.

## What a live grade is

- It is opt-in. `pql grade` and `pql anchor` take `--mode offline` (the default), `--mode live` or `--mode replay`.
- It runs the subject with no confinement, on any operating system, with your privileges and your real key. Its computations run the same way. Its standing is `none`: neither named nor flagged. Before the grade, `pql` warns about this on standard error.
- The subject runs in a fresh home, set by environment only. The engine builds each process's environment from nothing: `HOME`, the XDG directories, `TMPDIR`, a short `PATH` of `/usr/bin:/bin`, `LANG`, `LC_ALL` and `TZ`, plus the variables the subject file declares, and on macOS `__CF_USER_TEXT_ENCODING`. A credential variable is passed only to a command or tool the file declares to need it. A subject that needs a program outside `/usr/bin` and `/bin` cannot be graded live.
- Every API request the subject makes through its base URL goes through a relay. The relay records each exchange with secrets masked and puts it in one class: answered, remote-failed, remote-refused, injected, foreign or unmatched. Expected values come from what the API actually returned.
- A replay grade accepts only the scopes `conformance` and `conformance+destructive`. A live grade accepts those and the steering scopes `steering`, `conformance+steering` and `conformance+destructive+steering`. Write them joined by `+`, as in `--scope conformance+destructive`. Any other scope is refused with exit 2. An offline grade separates scope tokens with a comma (`--scope conformance,destructive`); a live or replay grade writes them joined by `+`, and the comma form is refused there.
- An offline grade is unchanged. A subject file's `live` section does nothing in an offline grade.

## Install both programs

The relay is a separate program, `pql-relay`. Install it beside `pql`, from the same build:

```sh
GOTOOLCHAIN=local go install ./cmd/pql ./cmd/pql-relay
```

Build both from one clean, committed git checkout: no uncommitted or untracked change, with version-control stamping on (the default). `pql` compares the Go build information of the two programs and requires `vcs.revision` and `vcs.modified` to be recorded and equal in both. A released build also requires `vcs.modified` to be `false`. `go version -m "$(command -v pql)"` and the same for `pql-relay` show these settings. Otherwise every live, replay and plan-only run is refused (`relay_unusable`, exit 70).

`pql` looks for `pql-relay` only in its own directory, never on `PATH`. It refuses the run with the same cause when the relay is missing, wrongly owned, or writable by others. A plan-only run needs the relay too: the check comes before the plan is stated.

`pql-relay` uses only the operating system's trusted roots and dials the declared origin directly. It ignores every proxy variable. Live grading does not work behind a mandatory proxy, or behind an inspecting proxy whose root the system does not trust. On macOS, a root an administrator installed is trusted, so such a proxy is not detected.

## The subject file's live section

A live or replay grade needs a subject file of version `1.1`. A version `1.0` file is refused with exit 2. `pql create` writes a version `1.1` file with a placeholder, a sentence saying what belongs there, for every live value it cannot know. A live grade is refused before anything runs while any value the plan needs is still a placeholder. The `live` section declares:

- **Base URL.** `base_url` names the one environment variable through which both the CLI and its MCP server take their API base URL. A subject whose base URL cannot be set through one variable cannot be graded live. The engine sets the variable to the relay's address for each invocation.
- **Upstream.** `origin` is `https://` and a host, with an optional port. `base_path` is `/` or a path under the origin that every API request must stay inside. A loopback `http` origin is accepted only for the repository's fake API, with the repository's synthetic credential values.
- **Credentials, by variable name.** `credentials` lists each credential the subject reads: the variable that carries it, where it travels in a request (a header with an optional scheme, a query parameter or a cookie), whether it is secret, the other part of a composite credential such as a Basic pair, and its form: a literal prefix, a length and an alphabet. The file never holds a value. The grade reads each value from `pql`'s own environment. A live grade whose variable is unset or empty stops before the plan is shown (`key_missing`, exit 2), and so does a value that does not follow its declared form (`credential_form_mismatch`). The refusal names the variable, never the value. `response_credentials` lists response parts where the API issues a credential the subject may send back, such as a session token.
- **Commands and MCP tools.** `commands` holds one entry per declared command, and `mcp.tools` one per tool: its remote effect (`none` or `writes`), whether a writer is remote-safe, whether it may write the store, the calls it makes per invocation (`min` and `max`, or `null` when it never reaches the API), what it does when the network is down, and the arguments its probes pass. A command with no entry never runs live, except for its help. `mcp` declares the server's executable and arguments, the revision, the calls a server start makes, and the tools.
- **Costs.** `cost_unit` names the one unit of every price. Each command and tool gives `cost_per_call` as a decimal in that unit. The plan multiplies these by the calls it counts.
- **Other declarations.** Volatile request, response and output parts, the sync command and its list, search and count commands, the live declared environment, response headers a recording keeps, arguments that expose personal data (no probe passes them), and the config paths the real-home guard compares. QL9 to QL20 define each.

A writer that is not remote-safe never runs. A run-once writer runs once per grade. Each remote writer whose `per_grade_arg` is declared gets a fresh per-grade argument, a value of `pql-` and 32 hexadecimal digits, so its effect can be told from an earlier grade's.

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
- Every file is masked in memory and scanned before any byte reaches disk, for the values and forms the specification lists. A body the engine cannot confirm it masked makes the set unusable. A grade whose set is unusable still runs to its end and is judged. This is not complete coverage. These limits remain:
  - A recorded `Location` or `Link` keeps its query string, which can carry a signature or an authorization code. It is masked only where it matches a masked value.
  - A short masked value, such as a not-secret user name, also masks unrelated text that equals it.
  - Backup and file-sync tools can still copy a recording outside the repository.
  - Each writer's per-grade value leaves a record named `pql-` followed by hexadecimal digits on the account.
- The set holds `facts.json`, one `exchanges/<k>.jsonl` file per invocation, `refusals.jsonl` when the grade kept a refusal, `outcomes.json`, and `COMPLETE`, which holds the set's content digest and is written last. A grade that ends early, by a signal or an engine fault, leaves its set without `COMPLETE`, and the next live or replay start lists it with the command that removes it.
- Records and baselines stay in the engine's store, not in the recording set.
- Anything the repository says about a real grade is counts only.

## Replay

A replay grade runs the current checks against one recording set:

```sh
pql grade <subject-file> --mode replay --replay-from <set-dir>
```

- It needs no approval, no key and no network. It supplies a canary in place of every credential and serves the recorded responses from a relay that sends nothing upstream. It can run in continuous integration.
- It reads a set made by a complete live grade under the same specification version, for the same upstream. The subject's binary may differ from the recorded one.
- A set that is readable but unusable is not refused. The grade runs, every check is not measured (`recording_unusable`), and the grade is not complete. A set that cannot be read as a directory is refused (`recording_unreadable`, exit 2).
- A replay-only runbook matches only a set recorded while the file declared it for live. Reordering, adding or renaming credentials in the subject file shifts the masks, and those requests come out `not_recorded`.
- It matches each request, within an invocation, by method, path, query, body and the state of each credential location. A request the recording does not hold gets status 503 and makes its check not measured (`not_recorded`).
- When the binary is the recorded one and a check's replay outcome differs from its live outcome, the check is not measured (`replay_diverged`). This control never makes a check pass or fail.
- Every replay scorecard states the recording's date, its digest and its binary digests.
- A replayed recording set is a trusted input. Its digest proves integrity, not origin. The set's synthetic facts guard against accident, not intent.

## Baselines and anchoring

Each mode keeps its own baseline lane: offline, `live`, and `replay/<digest>`, one per recording set. A grade reads only its own lane. A replay grade reads only the lane of the set it replays, and a replay baseline of another set is refused (`baseline_other_set`, exit 2), as is one whose set `delete-recording` removed (`baseline_set_gone`). A baseline of one lane named for a grade of another compares nothing: the checks come out missing or not compared, and the comparison is not measured.

`pql anchor` works in live and replay as in offline mode. An anchor of a live grade writes the live lane. An anchor of a replay grade writes the lane of its set, and a replay baseline is tied to that one set. A baseline written by this version has `baseline_version` `1.2`. Any anchor, offline included, writes this version. An older binary refuses a store holding a 1.2 baseline, as a 1.0 binary refuses a 1.1 baseline.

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
- **Replay.** A replay shows that the subject's code, run again, does the same thing against the recorded answers. It cannot show how the API behaves today, authentication with the real key, real rate limits, the remote effect of writes, bypass traffic, timing, or the effect of request headers, which matching does not compare. Replay also diverges from live where a recorded mask stands in a part the subject reads.

## Limits that bear on the key

- **The key stays in `pql`'s environment for the whole grade.** The processes the engine builds hold no credential except where a command or tool needs it, but `pql` itself reads the real value from its own environment. Other processes of the same user can read it, through `/proc` on Linux and through process arguments on macOS. A subject that passes the key on another program's command line shows it to every local user, and the leak probe does not see this.
- **`pql-relay` holds the values in memory.** `pql` sends them over the pipe between the two processes, and unmasked exchanges cross that pipe back before `pql` masks them. A process of the same user can read either process's memory or open its pipes, where the system allows it. The relay writes no file.
- **Masking has a reach.** A key is masked and found in the forms the specification lists, across whitespace and escape sequences, and in runs of 16 characters or more. A key split by other characters, or printed only in a shorter run, is neither masked nor found. The leak probe looks for the values the engine placed. A leak of a derived credential the API issued is found only when it has a known secret shape.
- **Canary form.** The canary bad key is a failed login at the real API. When a secret credential's declared form has fewer than 64 random bits, the arm is not placed and its check is not measured.
- **Other local requests.** Any local process, or a web page through your browser, can send requests to the relay's port. One outside the grade's path prefix is refused, counted, and voids the checks running at that moment, so a busy machine can make checks not measured, never passed or red.

## Related

- `docs/specs/conformance-collection-1.2/live-and-replay.md`: the rules, QL1 to QL63, and the stated limits in section 11.
- `docs/specs/conformance-collection-1.2/schema/stated-plan.schema.json` and `recording-set.schema.json`: the plan and the recording set.
- `docs/promotion-guide.md`: naming a macOS release, which applies to offline grades only.
