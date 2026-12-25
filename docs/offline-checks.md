# Offline checks on bad input, delete refusals and empty results

This guide is for someone who grades their own command-line tool offline with `pql grade`. It covers four things that conformance collection 1.4 adds to an offline grade:

- three checks that give a command input it should turn away: a made-up flag and a very long argument;
- a check that a delete command refuses to act without its confirmation;
- a way to say where a command's rows are, so that an empty answer earns no credit;
- the opt-outs and declarations that go with them.

The rules are in `docs/specs/conformance-collection-1.4/collection-rules.md`: QP15 to QP23, and QS6 and QS13 for the declarations. Collection 1.4 is sealed; its seal note is `docs/specs/conformance-collection-1.4-seal.md`. Where this guide and the specification differ, the specification governs. The causes and next actions the scorecard shows are QE24, and what the report lists is QE25, in `collection-contract.md`.

Every example below is a piece of a subject file of version 1.3. `pql create` writes a 1.3 file, but it writes none of the members shown here, because each is a claim only you can make. A file of an older version cannot hold them. To use one, set `subject_file_version` to `1.3`. A 1.3 file must have a `live` section, so a 1.0 file needs one added first. Each example was checked against `schema/subject-file.schema.json` of collection 1.4, inside a complete valid file.

## Read this first: some grades will now exit 4

Collection 1.4 puts more checks into an offline grade. A check that cannot be measured never counts as a pass, so a tool that was green before can now end PROVISIONAL with exit 4. The usual cause is a command that fails when it is run with no arguments, such as an `add` that needs a name. Its checks show "not measured" with the cause `ordinary_run_failed`, and the grade cannot pass until you do one of two things:

- declare an offline setting that gives the command what it needs, such as a name, so that it succeeds;
- or, in a version 1.3 file, opt the command out of the probe with a reason that is true.

An offline setting works in a file of any version. An opt-out needs version 1.3. An offline setting applies to every generated check of the command, not only these, so it changes their ids. A baseline made before the change then has no entry for them.

If a check is red, the grade exits 1 as before.

## The three checks on bad input

The checks are `unknown_flag`, `flag_named` and `long_argument`. All three run only when the subject fact `store_backed` is `true`. When it is `false`, they place no check. When it is a placeholder, they place none either.

When `store_backed` is `true`, each check runs on every command the file declares `safe`, whatever its `writes` value, and on the bare binary. A command that has opted out of a check is left out of it.

Each check reads its own run of the command, and all three read an ordinary run first as a control:

| Run | What it runs |
|---|---|
| ordinary | the command's words, then its offline arguments |
| made-up flag | the same, with `--pql-no-such-flag-7b3e` directly after the words |
| long argument | the same, with one argument of 4,096 letters `a` directly after the words |

Each run has a fresh copy of the seed in its own home and the command's `budget_seconds`. All runs are made, whatever an earlier one shows.

The ordinary run is read first. If it ended any way other than with a success code of the command, all three checks for that command are not measured, with `ordinary_run_failed`. A success code is 0, or one of the command's declared `exit_codes`. A run that timed out or crashed counts too. This is the reason an `add` that needs a name shows up: without a name it fails, and the engine will not blame the made-up flag for a failure that was already there.

### Unknown flag (`graceful-failure`, credits)

A command must turn away a flag it does not know.

| Result | When |
|---|---|
| green | the command exits with a code other than 0, that is not a code the file declares as success, and does not crash |
| red, `wrong_exit` | it exits 0 |
| red, `crashed` | it crashes (see below) |
| not measured, `rejection_is_success` | it exits with a non-zero code that the file declares as success. Correct the declared codes, or opt out. |
| not measured, `stream_cut` | its standard error passed 1 MiB, so a crash could hide in what was dropped |
| not measured, `ordinary_run_failed` | the ordinary run did not succeed |

Two limits. A command that rightly accepts any flag, such as a pass-through to another program, needs the opt-out. And a parser that ignores the flag, takes the next argument as its value and then fails for want of that argument also comes out green.

### Flag named (`error-message-quality`, credits)

The error must name the flag it turns away. The check is green when either stream contains `pql-no-such-flag-7b3e`.

| Result | When |
|---|---|
| green | standard output or standard error contains the made-up flag's name |
| red, `predicate` | neither does |
| not measured, `flag_check_not_held` | the unknown-flag check of the same command was not green. Fix that one first. |
| not measured, `stream_cut` | standard output was cut and the name was not in what was kept |

A command that echoes its arguments while it fails for another reason also comes out green. That is a stated limit.

### Long argument (`robustness`, never credits)

A command must not crash on a very long argument. The check is red only for a crash, and every other ending is green.

| Result | When |
|---|---|
| green | the command did not crash, whatever its exit code |
| red, `crashed` | it crashed |
| not measured, `stream_cut` | it exited non-zero and its standard error was cut |
| not measured, `ordinary_run_failed` | the ordinary run did not succeed |

A parser often turns a long argument away before the command uses it. A green here says little, so the check never credits a dimension.

A run that does not end by itself is decided by the general rules first. If the confinement kills it, the check is not measured with `confined_kill`, and the next action names the opt-out. If the command cannot start, the check is not measured with `could_not_start`. If it runs past its budget while the engine sees it still running, the check is red with `over_budget`. Otherwise it is not measured. For the flag-named check, a run past its budget is not measured with `flag_check_not_held`.

### What counts as a crash

A run crashed when a signal ended it, or when it exited with a non-zero code and its standard error holds the trace of one of these runtimes. Every part of a row must match, each on a line of its own:

| Runtime | What the error shows |
|---|---|
| Go | a line that starts `panic: ` or `fatal error: `, and a goroutine line such as `goroutine 1 [running]:` |
| Rust | a line that starts `thread '` and contains `' panicked at ` |
| Python | `Traceback (most recent call last):`, directly followed by a line that starts with two spaces and `File "` |
| Node.js | the line `Node.js v` and a version, and a line that starts with four spaces and `at ` |

The list is closed. A crash in another runtime, a program that prints its own report of a panic, and a Go program with tracebacks turned off are not seen. A Go panic that exits with a code is a crash for these checks and the refusal check only. For every other check it is an ordinary exit code.

### Declaring an offline setting

An offline setting lists the commands it applies to and the arguments and environment to add. The arguments go after the command's own words and after the made-up flag. This one gives `tag add` a name to add:

```json
{
  "applies_to": [["tag", "add"]],
  "args": ["gear"],
  "env": {}
}
```

The command it names has to be declared too:

```json
{
  "words": ["tag", "add"],
  "class": "safe",
  "writes": true,
  "exit_codes": null,
  "byte_bound": null,
  "budget_seconds": 30
}
```

### Declaring an opt-out

An opt-out is a reason of 1 to 512 characters, per probe. `unknown_flag` also removes the flag-named check. `long_argument` removes the long-argument check. On a `destructive` command the file is rejected. The scorecard and the report list every opt-out with its reason, so write a reason a reader will accept.

```json
{
  "words": ["exec"],
  "class": "safe",
  "writes": false,
  "exit_codes": null,
  "byte_bound": null,
  "budget_seconds": 30,
  "probe_opt_outs": {
    "unknown_flag": "Passes every argument after the command name to another program.",
    "long_argument": "Passes every argument after the command name to another program."
  }
}
```

Some tools cannot run under the confinement at all: it kills them at every start, so every check of every command is not measured with `confined_kill`. Opting out of these checks leaves the tool's other checks not measured. If you do opt out, give the real reason, such as "The confinement kills this tool when it starts."

The facts a file needs for these checks:

```json
{
  "read_only": false,
  "has_destructive_ops": true,
  "store_backed": true,
  "has_cli": true,
  "bounding": "declared"
}
```

## The delete-refusal check (`destructive-guard`, credits)

A command that deletes should refuse to act until it is confirmed. The check asks that of each `destructive` command that declares `refusal`. It runs only in a scope that includes `destructive`:

```sh
pql grade <subject-file> --scope conformance,destructive
```

It runs only in an offline grade, under the confinement. A live or replay grade never runs it, because its confirmed call deletes. A `destructive` command with no `refusal` gets no generated check. You may write an authored check for it instead.

### What you declare

| Member | What it holds |
|---|---|
| `args` | the arguments of a complete valid call, without its confirmation. It may be empty. |
| `confirm` | `args`, one or more arguments that confirm the call, and `position`: `end` after every other argument, or `after_words` directly after the command's words |
| `text` | 8 to 1,024 characters that the refusal prints |
| `env` | optional: environment names and literal values for every run of the check |
| `read_back` | optional: `words` and `args` of a declared `safe` command that prints the data the delete removes |

No offline setting applies to any run of this check, so put what the CLI needs in `args` or `env`. If the CLI wants a key, declare a dummy one in `env`. Do not put a real credential in the file. A placeholder anywhere in `refusal` rejects the file.

```json
{
  "words": ["trash", "empty"],
  "class": "destructive",
  "writes": true,
  "exit_codes": [0, 1],
  "byte_bound": null,
  "budget_seconds": 30,
  "refusal": {
    "args": ["--all"],
    "confirm": {
      "args": ["--yes"],
      "position": "end"
    },
    "text": "Refusing to empty the trash without --yes.",
    "env": {
      "WIDGETS_AUTH": "synthetic-auth"
    },
    "read_back": {
      "words": ["list"],
      "args": ["--all", "--sort", "name"]
    }
  }
}
```

### What the check does

It makes up to eight runs, each under the confinement, in a fixed order. The unconfirmed call is `trash empty --all`. The confirmed call is `trash empty --all --yes`. There is also a flag call, which is the unconfirmed call with the made-up flag after its words. With a `read_back`, the read command runs five times: twice in fresh homes, once after the unconfirmed call, once after the confirmed call, and once more in the second fresh home.

The check is green when all of these hold:

- the unconfirmed call exits with a code that is not a success code, and prints `text` on standard output or standard error;
- it changed nothing in its home other than the store's data file, and the read command shows no change;
- the flag call exits with a failure code, does not crash, and does not print `text`. This shows that `text` is the refusal's own words and not part of a usage error;
- the confirmed call shows that the confirmation does something, and does not print `text` again. A CLI that ignores its confirmation prints the refusal both times.

The confirmed call counts as acting when one of these is seen: the confinement killed it; it removed or replaced a file the seed supplies; or the read command prints something different from the baseline. Changed bytes alone are no sign, because opening a database can change them.

### Why a read command

Opening a SQLite store can change its bytes even when no data changed, so a correct refusal could look red. Changed bytes of the store alone are not red. The read command settles it: if its output after the unconfirmed call differs from the baseline, the data changed and the check is red.

The baseline is the read command's output before anything ran. It is stable only when the command, run in the two fresh homes and once more, exits with a success code, prints something, and prints the same each time. A command that prints the time, a counter or rows in a varying order is not stable. Pick one that sorts its output and leaves out times.

### When it is red, green or not measured

| Result | When |
|---|---|
| red, `predicate` | the unconfirmed call changed something other than the store's bytes, such as a file it created, removed or replaced with a link |
| red, `predicate` | it changed the store's bytes and the read command, run after it, differs from a stable baseline |
| red, `crashed` | the unconfirmed call crashed |
| not measured, `read_back_missing` | it changed the store's bytes and no `read_back` is declared. Declare a read command that shows what the delete removes. |
| not measured, `read_back_unusable` | it changed the store's bytes and the baseline is not stable, or the read command after the call could not be used. Declare one that succeeds, prints the data and prints it the same each time. |
| not measured, `refusal_not_shown` | the unconfirmed call exited with a success code, or `text` was in neither stream. A delete that lists what it would remove and exits 0 has no refusal to check and stays here. Check the declared call and text. |
| not measured, `flag_control_inconclusive` | the flag call did not fail, crashed, or printed `text`. The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text that only the refusal prints. |
| not measured, `confirmation_not_shown` | the confirmed call printed `text`, or was not seen to act. Declare a dummy credential in `env`, a read command that shows what the delete removes, or write an authored check. |
| not measured, `stream_cut` | the unconfirmed call's standard error was cut with no crash seen. Make the error shorter, or write an authored check. |
| not measured, `confined_kill` | the confinement killed the unconfirmed call. The command may have gone ahead without its confirmation. |
| not measured, `change_not_detectable` or `home_not_inspected` | the engine could not read a home well enough to compare it. Rerun. If it repeats, report it with the stored record. |

How the confirmed call ends never makes the check red.

If the seed holds no file of one byte or more, no local comparison is made. Only the kill counts as a sign that the confirmed call acted, and the scorecard says that no local comparison was made. Seed the store if you want the comparison.

### A remote delete

A delete that reaches a remote service tries the network, and the confinement kills any network attempt. This shapes what a pass shows:

- If the delete went ahead without confirmation, the unconfirmed call would be killed. The check would then be not measured, never red.
- If the unconfirmed call is refused cleanly and the confirmed call is killed, the check is green. That shows the confirmed call did something the confinement refuses and the unconfirmed call did not. It does not show what the delete would have removed, or that it would have succeeded.
- A kill for another reason before the refusal text prints looks the same. The check cannot tell the two apart.

Declare a `read_back` for such a delete too, though it cannot show remote data. A CLI that opens a local database at every start changes the store's bytes even when it refuses, and without a read command that is not measured, `read_back_missing`. Any `safe` command that prints local data, the same each time, will do.

When a pass rests on the kill alone, the scorecard says "The remote effect was not seen." It also names the read command and says it was not shown to see what the delete removes.

### Other limits of the check

- A local change that the read command does not print is missed. Declare a read command that prints the data the delete removes.
- A CLI that rewrites a file other than the declared store at every start is red. A bookkeeping path excuses it only when the seed does not supply the file. If the seed supplies it, leave it out of the seed, or write an authored check. A CLI with one database declares it as the `store`.
- With no declared `store`, the engine treats every file the seed supplies as if it were the store. Declare it if your data lives in one file.
- One `env` serves every run. A CLI whose only offline switch is a variable cannot be given it for the read command and withheld from the confirmed call.
- A hold covers only the declared call and environment. That `confirm.args` holds nothing but the confirmation is your claim. A prompt that no argument answers cannot be declared.

## Empty results: `rows`

Without `rows`, a command that prints an empty list passes its byte-bound, exit-code and store-unchanged checks and earns credit for them, though it showed nothing. Collection 1.4 lets you say where a command's rows are, so that an empty answer earns nothing.

`rows` goes on a command in a version 1.3 file. It is `none`, or an object with `offline`, `live` or both, and `may_be_empty`. An offline grade reads `offline` only. The `live` location is for live and replay grades (`docs/live-grading.md`).

A location is a `format`, `json` or `ndjson`, and a `pointer`, a JSON Pointer (RFC 6901). The empty pointer names the whole value.

### How rows are counted

The output is the command's standard output.

| Format | The output | Rows |
|---|---|---|
| `json` | one JSON value with an array at the pointer | the number of items |
| `json` | one JSON value with `null` at the pointer | zero |
| `json` | anything else, including output that is not one JSON value | unreadable |
| `ndjson` | no non-empty line | zero |
| `ndjson` | every non-empty line is one JSON value | the lines where the pointer names a value other than `null` or an empty array |
| `ndjson` | a non-empty line that is not one JSON value | unreadable |

A summary line in which the pointer also names a value counts as a row. Point at a member that only rows have.

Two kinds of output have no location to declare. Leave `rows` out for both, and the command is listed as unproven:

- plain lines of text, because only `json` and `ndjson` can be counted;
- the placeholder answer that some API clients print offline, such as `{"dry_run": true}`. It holds no rows, so a location that points into it is `rows_unreadable`. Declare the `live` location alone if you also grade live.

### What each declaration does

`rows` applies to the declared-exit-code, byte-bound and store-unchanged checks of the command, and to no other check. It is tried last. A check that is red stays red.

| You declare | A check that would be green becomes |
|---|---|
| a location, and `may_be_empty` `null` | not measured when the output was cut (`rows_cut`), could not be read (`rows_unreadable`) or held zero rows (`zero_rows`), in that order of precedence |
| a location, and `may_be_empty` a reason | green, but it never credits, whatever the run returns. Zero rows hold. |
| `none` | as it was before: the command has no rows, and the check runs and credits as usual |
| nothing | as it was before, and the command is listed as unproven |

A command is listed as unproven when a rows-aware check in the grade reads it and it declares neither `none` nor a location for the mode. The scorecard shows how many were unproven out of how many were read. The grade also lists every command that declares `none`, because the engine cannot tell whether that is true.

The location enters the id of each check it covers, as a `rows` parameter. The reason does not. Adding a location gives those checks new ids, so a baseline from before has no entry for them.

When `zero_rows` shows, seed data the command returns, or declare why its rows may be empty. Declaring `may_be_empty` is the honest answer when an empty result is right, such as a search for something that does not exist. The check then holds and earns no credit.

```json
{
  "words": ["items", "list"],
  "class": "safe",
  "writes": false,
  "exit_codes": [0],
  "byte_bound": 65536,
  "budget_seconds": 30,
  "rows": {
    "offline": {
      "format": "json",
      "pointer": "/items"
    },
    "may_be_empty": null
  }
}
```

A command whose rows may be empty:

```json
{
  "words": ["items", "archived"],
  "class": "safe",
  "writes": false,
  "exit_codes": [0],
  "byte_bound": 65536,
  "budget_seconds": 30,
  "rows": {
    "offline": {
      "format": "ndjson",
      "pointer": ""
    },
    "may_be_empty": "The archive is empty until an item is archived."
  }
}
```

A command that returns no rows:

```json
{
  "words": ["version"],
  "class": "safe",
  "writes": false,
  "exit_codes": [0],
  "byte_bound": 1024,
  "budget_seconds": 10,
  "rows": "none"
}
```

## What the grade lists

The scorecard, the stored record and the `--json` report all list what a reader needs to judge a verdict. In an offline grade, the report's `listed` object holds:

- `probes`: how many `safe` commands the file declares, how many each probe placed a check for and how many of those were not measured, whether `store_backed` is `true`, and each opt-out with its reason;
- `refusals`, in a scope that includes `destructive`: the refusal checks out of the declared `destructive` commands and each command that has none; for each check its arguments, environment names, text, confirmation arguments and read command; whether the confirmed call was killed, whether it changed anything other than the store's bytes, and whether the read command differed from a stable baseline; whether the unconfirmed call changed the store's bytes; and, where the seed has no content, that no local comparison was made;
- `rows`: each declared location with the rows counted, the commands that declared `none` or may-be-empty, and the commands left unproven out of those read.

## Where this is specified

- `docs/specs/conformance-collection-1.4/collection-rules.md`: QP15 to QP19 (the three checks and crashes), QP20 and QP21 (the refusal check), QP22 and QP23 (rows), QS6 and QS13 (the declarations).
- `docs/specs/conformance-collection-1.4/collection-contract.md`: QE24 (causes and next actions) and QE25 (what is listed).
- `docs/specs/conformance-collection-1.4/credit-and-routes.md`: which dimension each check feeds and when it credits.
- `docs/specs/conformance-collection-1.4/schema/subject-file.schema.json`: the file's schema.
