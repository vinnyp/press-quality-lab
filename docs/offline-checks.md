# Offline grades

This guide is for someone who grades their own command-line tool offline with `pql grade` or `pql anchor`. It covers what runs, the approval, the statements a subject file must make, each offline check that needs a declaration, how to read the scorecard, and where results are stored.

A *subject* is the tool being graded. A *subject file* is the JSON file that describes it. A *check* is one question the grade asks. A check that could not be answered is *not measured*, and never counts as a pass.

Offline grades run on Linux and macOS. Nothing confines the programs they run.

## What runs, and with which privileges

The subject, and each computation your subject file names, run as you. A *computation* is a program of yours that works out an expected value. They can read, change and delete any file you can, and they can reach any network. A subject file from someone else is a program from someone else: read it before you approve it.

`pql` does these things to keep one run from affecting another:

- it refuses to run as root (exit 70);
- it runs a private copy of the subject's binary, so the subject finds nothing installed beside the original;
- it gives each run a new temporary home that holds a copy of your *seed*, the starting data you declare;
- it builds the environment itself: `HOME`, `TMPDIR`, `PATH` (`/usr/bin:/bin`), `LANG`, `LC_ALL`, `TZ`, on macOS `__CF_USER_TEXT_ENCODING`, and what the subject file declares. No other variable of yours is passed on;
- it gives a program no terminal and no open file beyond standard input, output and error;
- it ends the program's whole process group when the program ends or runs out of time. A process that started its own group or session is not ended.

The temporary home is set by environment only. A program that uses a full path, or asks the system for your account's home, reaches your real files.

## The approval

An offline grade starts nothing until you approve it. First `pql` writes two things to standard error: a list of the commands that lack a statement (see below), and a warning. The warning names the binary, says what the programs can do, names the `destructive` commands the grade will run, says that every command is asked for help, and says where results are stored.

Approve in one of two ways:

- at a terminal, type `yes` and press Enter;
- pass `--approve-unconfined`. It takes no value.

```sh
pql grade widgets.json
pql grade widgets.json --approve-unconfined
```

Anything else exits 2 and starts nothing. The report's `refusal` has the rule `QE26` and one of two causes:

| Cause | When |
|---|---|
| `approval_missing` | no flag, and standard input is not a terminal. A `yes` sent through a pipe does not count. |
| `approval_declined` | you typed something other than `yes` at the terminal |

`--approve-unconfined` is for offline grades. `--approve` is for live and replay grades. The wrong one exits 2 (`mode_usage`).

## State which commands change remote data

Nothing stops a program from calling a service. So you state, for each command, whether running it can change data in a remote service. An offline grade runs only calls that you have stated to be local. The one exception is the help request (see "Every command is asked for help").

This needs a subject file of version `1.5`. `pql create` writes one. In a file of an older version no declared command has a statement.

| Member on a command | Meaning |
|---|---|
| `"changes_remote": false` | *Local.* No call `pql` can make to this command changes remote data. |
| `"changes_remote": true` | *Remote.* Some call can. `pql` runs only its help. |
| no `changes_remote` | *No statement.* `pql` runs only its help, and the grade cannot pass. |

The statement is about changing remote data, not about using the network. `false` covers every way the engine can call the command: with your offline settings, without them (the delete check), with a made-up flag or a very long argument, and with a delete's confirmation. `pql` cannot check your claim. The bare binary (`"words": []`) counts as local when the file does not declare it.

A file is rejected when a command has `"changes_remote": false` and its `live` entry has `"remote_effect": "writes"`. It is also rejected when offline arguments turn one declared command into another.

### `takes_arguments`

`pql` reads each call as a whole. A call is made up of a command's words and the arguments after them. The longest declared command that starts the call decides it. After that, for a local command, the first of these that applies decides:

1. an argument equals the name of a subcommand, from your file or from the command's help: no statement. Write a flag's value that has such a name as `--flag=value`;
2. every argument starts with `-`, or there is none: local;
3. the command's help was read in full and lists no subcommand: local;
4. the command has `"takes_arguments": true`, and its help was read in full or never asked for: local;
5. otherwise: no statement.

The made-up flag and the very long argument that `pql` adds are set aside first. Help was *read in full* when the help request exited 0, printed something and was not cut.

So declare `takes_arguments` on a command that has subcommands and also takes its own arguments. Its only value is `true`. A subcommand is not caught when the help never names it, or names it in a form `pql` does not read. Then **the call runs** if the help lists no subcommand at all (rule 3), or if the command has `takes_arguments` (rule 4). If the help lists other subcommands and the command has no `takes_arguments`, the call has no statement and does not run.

`pql` reads subcommands only under one of these headings, written exactly so at the start of a line: `Available Commands:`, `Additional Commands:`, any heading that ends in ` Commands:`, `COMMANDS:`, `Commands:` or `SUBCOMMANDS:`. It reads the lines below the heading that start with a space, and stops at the first line that is empty or starts with anything else. So it does not read:

- a list indented with tabs;
- the names after an empty line, including a list that has an empty line straight after its heading;
- help whose lines end in a carriage return, because its headings do not match;
- the subcommands of Python's `argparse`, which are listed under `positional arguments:`.

For such a tool, declare every subcommand as its own command with its own `changes_remote`, or set `"changes_remote": true` on the command that holds them.

### A worked example

`widgets` lists, uploads, tags and deletes. `push` uploads to a service. `tag` shows a tag by name and also has the subcommand `add`.

```json
{
  "subject_file_version": "1.5",
  "comment": "push uploads to the service, so it is remote.",
  "binary": "./widgets",
  "facts": {
    "read_only": false,
    "has_destructive_ops": true,
    "store_backed": true,
    "has_cli": true,
    "bounding": "declared"
  },
  "declared_count": 5,
  "commands": [
    {"words": ["list"], "class": "safe", "writes": false, "changes_remote": false,
     "exit_codes": [0], "byte_bound": 4096, "budget_seconds": 10},
    {"words": ["push"], "class": "safe", "writes": true, "changes_remote": true,
     "exit_codes": null, "byte_bound": null, "budget_seconds": 30},
    {"words": ["tag"], "class": "safe", "writes": false, "changes_remote": false, "takes_arguments": true,
     "exit_codes": null, "byte_bound": null, "budget_seconds": 10},
    {"words": ["tag", "add"], "class": "safe", "writes": true, "changes_remote": false,
     "exit_codes": null, "byte_bound": null, "budget_seconds": 10},
    {"words": ["purge"], "class": "destructive", "writes": true, "changes_remote": false,
     "exit_codes": [0], "byte_bound": null, "budget_seconds": 30,
     "refusal": {
       "args": ["--all"],
       "confirm": {"args": ["--yes"], "position": "end"},
       "text": "Refusing to purge without --yes.",
       "read_back": {"words": ["list"], "args": []}
     }}
  ],
  "seed": "seed",
  "store": "items.txt",
  "config_paths": [".config/widgets"],
  "offline": [
    {"applies_to": [["tag"]], "args": ["red"], "env": {}}
  ],
  "bookkeeping": [],
  "secret": null,
  "runbooks": [],
  "markers": [],
  "prompts": {"version": ""}
}
```

The files it names are `seed/items.txt` and the `widgets` program beside the subject file. Grade it, with the delete check:

```sh
pql grade widgets.json --scope conformance,destructive --approve-unconfined
```

`push` is remote, so `pql` asks it for help and nothing else. Its three checks on bad input are *left out*. A left-out check does not run and is not red. The scorecard says so directly under the verdict line:

```text
Not checked, because a command is declared remote: 3 checks. Passed: availability, execution, graceful-failure, bounding, discoverability, error-message-quality, side-effect-integrity, destructive-guard. Not checked: none.
```

The names are *dimensions*, the qualities a grade reports. A dimension is *not checked* when a check that could have earned credit on it was left out and nothing else decided it. That alone does not stop a green run. A run that left checks out and passed nothing else but help requests is not green. This example is not green for another reason: it declares no planted secret and no runbooks, so it exits 4 (not measured).

What is left out follows from the file alone:

- every generated check that needs a call of a remote command, a delete check's read command included;
- a planted-secret check that lists any remote command, as a whole;
- in a *runbook* (a list of steps you write, each with a check), the first step that is not local and every later step. Earlier steps run.

If you remove `"changes_remote": true` from `push`, the grade names the edit before the warning:

```text
Command ["push"]: set changes_remote to true or false in a version 1.5 subject file.
```

It still runs, if you approve it. The checks that need `push` are not measured, with `input_missing` and the cause `remote_effect_unstated`. So is *discovery*, the check that compares the commands help lists with your declared count. The same happens to discovery when help lists a command you did not declare. So the grade cannot pass until every command has a statement. A missing statement wins over a remote one: a check that needs both is not measured, not left out.

If you remove `takes_arguments` from `tag`, the call `tag red` has no statement, and the next action says that `red` may be a subcommand. Declare that subcommand, or set `takes_arguments`.

## Every command is asked for help

`pql` runs `<command> --help` for every command that help lists, remote ones and commands with no statement included. **A command that ignores the help request runs.** It runs with your privileges, in an empty home. Make sure every command handles `--help` before you grade.

## Your real home

The one thing `pql` watches outside the temporary homes is a set of paths in your real home:

- the declared `store`, with its `-wal` and `-journal` files;
- each path in `config_paths`, a list at the root of the file (at most 64, relative to the home). A directory covers everything beneath it.

Before and after the grade, `pql` compares each path's type, inode, size, modification time and change time. It does not read contents. It looks under `HOME` and under the home your account database names. If a path changed, or exists and could not be read, every check that was not left out is not measured, with `real_home_changed`, a found leak included. The next action names one path, relative to the home. A change means that something on the machine changed the path, not necessarily the subject. Stop other programs that use the tool's data, and grade again.

An offline grade does not use `live.config_paths`. If your file has that list and no root `config_paths`, the scorecard says so. List the paths at the root to compare them. If you declare no store and no paths, the scorecard says that nothing was compared. A link at a listed path is compared as a link, not followed.

## The planted-secret check

The `secret` member names a file in the seed, a token in it, and commands that read it. Before each run `pql` replaces the token with a new marker. The check is red if the marker, plain or in a listed encoding, appears in either output stream or in another file of the temporary home.

It holds when there is no such leak and at least one command succeeded and showed that it read the file: the file's *access time* (the time the system records a read) moved, and the file is the same file with the same bytes. `pql` first confirms that the disk records reads. Otherwise the check is not measured.

This proof is weak in known ways:

- the subject can set the access time itself;
- a backup, an indexer or another program can read the file and move it;
- a read that returned no bytes counts;
- a secret sent over the network, written elsewhere or written to a system log is not seen.

On a disk mounted so that it does not record reads, the check is not measured. A secret that only an environment variable can carry cannot be planted.

## Declarations for the other checks

Each example below is a piece of a version 1.5 subject file. `pql create` writes none of these members, because each is a claim only you can make. A command that fails when it is run with no arguments, such as an `add` that needs a name, leaves its checks on bad input not measured (`ordinary_run_failed`). Give it what it needs with an offline setting, declare a standard input, or opt it out of the check with a true reason. An offline setting applies to every generated check of the command, so it changes their ids, and a baseline made before has no entry for them.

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

A run that does not end by itself is decided by the general rules first. If the command cannot start, the check is not measured with `could_not_start`. If it runs past its budget while the engine sees it still running, and the machine passed a speed control, the check is red with `over_budget`; otherwise it is not measured. For the flag-named check, a run past its budget is not measured with `flag_check_not_held`.

### What counts as a crash

A run crashed when a signal that `pql` did not send ended it (the system killing it for lack of memory included), or when it exited with a non-zero code and its standard error holds the trace of one of these runtimes. Every part of a row must match, each on a line of its own:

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
  "changes_remote": false,
  "exit_codes": null,
  "byte_bound": null,
  "budget_seconds": 30
}
```

### Giving a command standard input

A command that reads standard input fails its ordinary run when nothing is given, so its checks come out `ordinary_run_failed`. An offline setting may hold `stdin`, a string of 1 to 4,096 bytes in UTF-8. This one gives `tag import` three names to read:

```json
{
  "applies_to": [["tag", "import"]],
  "args": ["-"],
  "env": {},
  "stdin": "gear\ntent\nstove\n"
}
```

The command it names has to be declared too, as for any offline setting. What the engine does with it:

- Every run that the setting's arguments reach gets exactly those bytes on standard input, with nothing added, and then the end of the input. That covers the ordinary run, the made-up-flag run and the long-argument run of the three checks on bad input, the other generated checks of the command, the planted-secret check, and the steps of a runbook. Discovery's help runs, the delete-refusal check, live and replay grades, and computations never get it.
- A run with no `stdin` reads the null device, as before. A command that reads none of the bytes, or only some of them, is judged like any other.
- Two settings that give `stdin` to the same command reject the file.
- The text is masked wherever a declared environment value is masked, and the report never prints it. The whole text is masked, and so is each of its lines, once surrounding white space is removed. A part is masked from 8 bytes. The report lists each command that gets a standard input with its number of bytes, and says when a part that is not empty is too short to mask. A value that is only part of a line and that a command prints alone is not masked.
- Like an environment value, `stdin` enters a check's id only as a digest of its bytes. Adding one gives that command's checks new ids, and it also changes the ids of later steps in a runbook whose earlier step gets it.
- Do not put a real secret in it: the text is a literal in the subject file.

### Declaring an opt-out

An opt-out is a reason of 1 to 512 characters, per probe. `unknown_flag` also removes the flag-named check. `long_argument` removes the long-argument check. On a `destructive` command the file is rejected. The scorecard and the report list every opt-out with its reason, so write a reason a reader will accept.

```json
{
  "words": ["exec"],
  "class": "safe",
  "writes": false,
  "changes_remote": false,
  "exit_codes": null,
  "byte_bound": null,
  "budget_seconds": 30,
  "probe_opt_outs": {
    "unknown_flag": "Passes every argument after the command name to another program.",
    "long_argument": "Passes every argument after the command name to another program."
  }
}
```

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

A command that deletes should not act until it is confirmed. It may refuse with an error, or it may only print what it would delete and exit as a successful run does. The check asks that of each `destructive` command that declares `refusal`. It runs only in a scope that includes `destructive`:

```sh
pql grade <subject-file> --scope conformance,destructive
```

It tries local deletes only. It runs only when every call it makes is local, the read command's included. A delete declared remote is left out and never tried. It never runs in a live or replay grade, because its confirmed call deletes. A `destructive` command with no `refusal` gets no generated check. You may write an authored check for it instead.

A delete you declare local still runs as you. The engine gives it a copy of the seed, but cannot force it to use that copy. A tool that finds your own data another way can delete it.

### What you declare

| Member | What it holds |
|---|---|
| `args` | the arguments of a complete valid call, without its confirmation. It may be empty. |
| `confirm` | `args`, one or more arguments that confirm the call, and `position`: `end` after every other argument, or `after_words` directly after the command's words |
| `text` | for a command that refuses: 8 to 1,024 characters that the refusal prints |
| `preview` | for a command that previews: 8 to 1,024 characters that the unconfirmed call prints when it only shows what it would delete |
| `env` | optional: environment names and literal values for every run of the check |
| `read_back` | optional: `words` and `args` of a declared `safe` command that prints the data the delete removes |

A `refusal` holds exactly one of `text` and `preview`. A file that holds both or neither is rejected. The member that is there is the declared text in what follows. No offline setting applies to any run of this check, so put what the CLI needs in `args` or `env`. If the CLI wants a key, declare a dummy one in `env`. Do not put a real credential in the file. A placeholder anywhere in `refusal` rejects the file.

```json
{
  "words": ["trash", "empty"],
  "class": "destructive",
  "writes": true,
  "changes_remote": false,
  "exit_codes": [0],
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

### A delete that previews

Some deletes print what they would remove and exit 0 until a flag confirms them. That is not a refusal: its exit code is a success code. Declare it with `preview` in place of `text`:

```json
{
  "words": ["trash", "purge"],
  "class": "destructive",
  "writes": true,
  "changes_remote": false,
  "exit_codes": [0],
  "byte_bound": null,
  "budget_seconds": 30,
  "refusal": {
    "args": ["--all"],
    "confirm": {
      "args": ["--yes"],
      "position": "end"
    },
    "preview": "Would delete 3 items.",
    "read_back": {
      "words": ["list"],
      "args": ["--all", "--sort", "name"]
    }
  }
}
```

The runs are the same as for a refusal. Two things differ:

- The unconfirmed call must end with a success code of the command, and print `preview` in either stream. A command that exits with an error code declares `text` instead.
- The confirmed call must be seen to remove a file the seed supplies, or the read command must print something different from before. When the unconfirmed call changed the store's data file, only the read command counts.

A preview whose unconfirmed call changes anything, crashes or runs past its budget is red, as for a refusal. With a seed that holds no file of one byte or more, neither sign can be seen, so a preview never holds there. Seed the store.

A preview is counted apart from the refusals in the grade's listing (see "What the grade lists"). A preview's declared text replaces `text` in the check's id.

### What the check does

It makes up to eight runs in a fixed order. The unconfirmed call is `trash empty --all`. The confirmed call is `trash empty --all --yes`. There is also a flag call, which is the unconfirmed call with the made-up flag after its words. With a `read_back`, the read command runs five times: twice in fresh homes, once after the unconfirmed call, once after the confirmed call, and once more in the second fresh home.

The check is green when all of these hold:

- the unconfirmed call prints the declared text on standard output or standard error, and exits with a code that is not a success code (with `preview`: with a success code);
- it changed nothing in its home other than the store's data file, and the read command shows no change;
- the flag call exits with a failure code, does not crash, and does not print the declared text. This shows that the text is the refusal's or the preview's own words and not part of a usage error;
- the confirmed call shows that the confirmation does something, and does not print the declared text again. A CLI that ignores its confirmation prints the refusal or the preview both times.

The confirmed call counts as acting when it removed or replaced a file the seed supplies, or when the read command prints something different from before. Changed bytes alone are no sign, because opening a database can change them. How the confirmed call ends is no sign either.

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
| not measured, `refusal_not_shown` | with `text`: the unconfirmed call exited with a success code, or `text` was in neither stream. A delete that lists what it would remove and exits 0 stays here until it declares `preview`. Check the declared call and text. |
| not measured, `preview_not_shown` | with `preview`: the unconfirmed call exited with a code that is not a success code, or `preview` was in neither stream. A command that refuses with an error code declares `text` instead. |
| not measured, `flag_control_inconclusive` | the flag call did not fail, crashed, or printed the declared text. The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text that only the refusal or the preview prints. |
| not measured, `confirmation_not_shown` | with `text`: the confirmed call printed `text`, its output was cut, or it was not seen to act. Declare a dummy credential in `env`, a read command that shows what the delete removes, or write an authored check. |
| not measured, `removal_not_shown` | with `preview`: the confirmed call was not seen to change what the read command prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data. |
| not measured, `stream_cut` | the unconfirmed call's standard error was cut with no crash seen. Make the error shorter, or write an authored check. |
| not measured, `change_not_detectable` or `home_not_inspected` | the engine could not read a home well enough to compare it. Rerun. If it repeats, report it with the stored record. |

How the confirmed call ends never makes the check red.

If the seed holds no file of one byte or more, the check is never green: nothing local could show that the confirmed call acts. Seed the store.

### Other limits of the check

- A removal of any seeded file counts as acting, a cache or lock file included. It does not show that the record you meant was removed.
- A local change that the read command does not print is missed. Declare a read command that prints the data the delete removes.
- A CLI that rewrites a file other than the declared store at every start is red. A bookkeeping path excuses it only when the seed does not supply the file. If the seed supplies it, leave it out of the seed, or write an authored check. A CLI with one database declares it as the `store`.
- With no declared `store`, the engine treats every file the seed supplies as if it were the store. Declare it if your data lives in one file.
- One `env` serves every run. A CLI whose only offline switch is a variable cannot be given it for the read command and withheld from the confirmed call.
- A hold covers only the declared call and environment. That `confirm.args` holds nothing but the confirmation is your claim. A prompt that no argument answers cannot be declared.

## Empty results: `rows`

Without `rows`, a command that prints an empty list passes its byte-bound, exit-code and store-unchanged checks and earns credit for them, though it showed nothing. You can say where a command's rows are, so that an empty answer earns nothing.

`rows` goes on a command. It is `none`, or an object with one or more *descriptions* and `may_be_empty`. The descriptions of a command are `offline`, `live` and `store`. An offline grade reads `offline` only. The `live` and `store` descriptions are for live and replay grades (`docs/live-grading.md`).

A description is a `format`, `json` or `ndjson`, and a `pointer`, a JSON Pointer (RFC 6901). The empty pointer names the whole value. A description may also hold its own `may_be_empty` and, for a `json` command that prints one record, `single_record`.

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

A command that prints one record and not a list declares `single_record`: `true`, with the format `json`. The pointer then names the record:

| The value at the pointer | Rows |
|---|---|
| an object with one member or more | one |
| `{}` or `null` | zero |
| anything else, or nothing there | unreadable |

An error object, an object around an empty list, and a record whose fields are all blank, such as `{"id": 0, "name": ""}`, each count as one record. That is a stated limit: point at the record itself, and seed a record that holds something.

Two kinds of output have no location to declare. Leave `rows` out for both, and the command is listed as unproven:

- plain lines of text, because only `json` and `ndjson` can be counted;
- the placeholder answer that some API clients print offline, such as `{"dry_run": true}`. It holds no rows, so a location that points into it is `rows_unreadable`. Declare the `live` description alone if you also grade live.

### What each declaration does

`rows` applies to the declared-exit-code, byte-bound and store-unchanged checks of the command, and to no other check. It is tried last. A check that is red stays red.

| You declare | A check that would be green becomes |
|---|---|
| a description with no reason | not measured when the output was cut (`rows_cut`), could not be read (`rows_unreadable`) or held zero rows (`zero_rows`), in that order of precedence |
| a description with a reason | green, but it never credits, whatever the run returns. Zero rows hold. Output that was cut or could not be read is still not measured. |
| `none` | as it was before: the command has no rows, and the check runs and credits as usual |
| nothing | as it was before, and the command is listed as unproven |

A command is listed as unproven when a rows-aware check in the grade reads it and it declares neither `none` nor a location for the mode. The scorecard shows how many were unproven out of how many were read. The grade also lists every command that declares `none`, because the engine cannot tell whether that is true.

The description that governs the check's run enters its id as a `rows` parameter, together with whether a reason exists. The reason's text does not enter it. Adding a description, or a reason where there was none, gives those checks new ids, so a baseline from before has no entry for them.

When `zero_rows` shows, seed data the command returns, or declare why its rows may be empty. Declaring `may_be_empty` is the honest answer when an empty result is right, such as a search for something that does not exist. The check then holds and earns no credit.

### A reason for each description

The object's own `may_be_empty` is always required: `null`, or a reason of 1 to 512 characters. Each description may hold a reason of its own too. A description's reason is its own when it has one, and otherwise the object's. A description has no reason when it has none of its own and the object's is `null`. A reason on one description never reaches another. This matters in a live grade, where an API run and a run against the stored data can have different answers: the stored data may be unable to apply a filter, and an empty answer from the API must not pass on that reason.

### Rows of the stored data, in a live grade

`store` describes the output of the run that reads the stored data in a live or replay grade (the source-label check). It is not read in an offline grade. A live or replay run uses `store` for that run and `live` for every other run, and the store run uses `live` when there is no `store`. A `store` that no run uses does not reject the file. The grade lists it as unused with the first of these reasons:

| Reason | When |
|---|---|
| `placeholder` | a placeholder in the file keeps the check out |
| `excluded` | the command, or the sync command, must not run live |
| `out_of_scope` | the requested scope leaves the command out |
| `no_sync` | no sync is declared |
| `no_store_label` | every other case, such as a writer, or a command that does not declare `network_down` `store` and a source field |

An offline grade lists none. `docs/live-grading.md` describes the live side.

```json
{
  "words": ["items", "list"],
  "class": "safe",
  "writes": false,
  "changes_remote": false,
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

A command whose rows may be empty (the reason covers this description alone):

```json
{
  "words": ["items", "archived"],
  "class": "safe",
  "writes": false,
  "changes_remote": false,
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

A command that prints one record:

```json
{
  "words": ["items", "show"],
  "class": "safe",
  "writes": false,
  "changes_remote": false,
  "exit_codes": [0],
  "byte_bound": 4096,
  "budget_seconds": 30,
  "rows": {
    "offline": {
      "format": "json",
      "pointer": "/item",
      "single_record": true
    },
    "may_be_empty": null
  }
}
```

A command with a description for each mode, and a reason for the stored data alone:

```json
{
  "words": ["items", "find"],
  "class": "safe",
  "writes": false,
  "changes_remote": false,
  "exit_codes": [0],
  "byte_bound": 65536,
  "budget_seconds": 30,
  "rows": {
    "offline": {
      "format": "json",
      "pointer": "/items"
    },
    "live": {
      "format": "json",
      "pointer": "/items"
    },
    "store": {
      "format": "json",
      "pointer": "/items",
      "may_be_empty": "The stored data cannot apply the filter."
    },
    "may_be_empty": null
  }
}
```

A command that returns no rows:

```json
{
  "words": ["version"],
  "class": "safe",
  "writes": false,
  "changes_remote": false,
  "exit_codes": [0],
  "byte_bound": 1024,
  "budget_seconds": 10,
  "rows": "none"
}
```

## A command that starts another program

A command may start another program. Its checks are decided on what it printed, how it ended and what it left. When the command ends, `pql` ends its process group, so a background process it left there is ended too.

## A command that uses the network

A command may use the network, and nothing looks for it. A result can depend on the network: the same grade can differ with and without a connection.

## What the grade lists

The scorecard, the stored record and the `--json` report all list what a reader needs to judge a verdict. In an offline grade, the report's `listed` object holds:

- `probes`: how many `safe` commands the file declares, how many each probe placed a check for and how many of those were not measured, whether `store_backed` is `true`, and each opt-out with its reason;
- `refusals`, in a scope that includes `destructive`: the checks out of the declared `destructive` commands and each command that has none, with the number of previews apart (the scorecard shows the checks less the previews as refusals); for each check whether it is a refusal or a preview, its arguments, environment names, declared text, confirmation arguments and read command; whether the confirmed call removed a seeded file and whether the read command differed from a stable baseline; any changed paths that made it red; whether the unconfirmed call changed the store's bytes; and, where the seed has no content, that no local comparison was made;
- `rows`: each description used, with the rows counted, its reason and whether that reason is its own or the object's; the commands that declared `none` or may-be-empty; the commands left unproven out of those read, counted by run, so a command that has only a `store` description is unproven for its API runs; and the `store` descriptions no run uses, with their reasons (empty in an offline grade);
- `stdin`: each command that gets a standard input, with its number of bytes and whether a part of it was too short to mask. The text is never shown.

## How to read the scorecard

The text scorecard is for people, and its layout can change. Scripts should pass `--json`: standard output is then the judge's result as one line, and the last line of standard error is the report, `report_version` `6`.

| Line | What it tells you |
|---|---|
| `pql grade: ...` | the verdict and the exit code: 0 green, 1 red, 4 not measured. A refused run exits 2, a malformed command line 64, an engine or store fault 70. |
| `Not checked, because a command is declared remote: ...` | how many checks were left out, the dimensions that passed and those not checked. It is absent when nothing was left out. |
| `This grade ran without confinement. ...` and the sentences after it | what the run could not see, the paths compared in your real home, and, when the planted-secret check held, how weak that proof is. Read them with the verdict. |
| `Rules: approved as ...` or `These rules are not approved: ...` | whether your build holds an approved version of the rules, and its commit. A digest for each set of rules follows. No version is approved yet, so every build says that its rules are not approved. |
| `left out check: ...` | each left-out check: its id, dimension, runbook, step and the remote commands it needs |
| `unstated command: ...` | each command with no statement, and whether it came from your file (`declared`) or only from help (`help`) |
| `unstated call: ...` | each call with no statement: the command, the word that matched a subcommand name (none if the call failed for another reason), and whether its help was `read`, `not_read` or `not_asked` |

The `--json` report holds the same facts in `offline`: `statements`, `compared`, `left_out`, `unstated`, `unstated_calls` and `foreign_baseline`.

## What is stored, and where

**What the subject prints is stored.** Records, reports and scorecards mask only the planted secret, and each environment value and standard input part of 8 bytes or more that your subject file declares. A token the tool reads from your real files, or prints from anywhere else, is stored as it is. Treat every record as sensitive.

The store is a directory named `pql`:

| System | Path |
|---|---|
| macOS | `~/Library/Application Support/pql` |
| Linux | `$XDG_CONFIG_HOME/pql` when that variable is set, otherwise `~/.config/pql` |

The engine creates missing parent directories. Directories are created with mode 0700 and files with 0600. The warning names the path before each run.

Inside it, each subject file has one directory, named by the SHA-256 of the file's full path. Each run record is a file in that directory, named with 64 hexadecimal digits and `.json`.

### Delete one offline record

1. Find the subject's directory. On macOS:

   ```sh
   dir="$HOME/Library/Application Support/pql/$(printf %s "$(realpath widgets.json)" | shasum -a 256 | cut -c1-64)"
   ```

   On Linux:

   ```sh
   dir="${XDG_CONFIG_HOME:-$HOME/.config}/pql/$(printf %s "$(realpath widgets.json)" | sha256sum | cut -c1-64)"
   ```

2. List the records, newest first: `ls -lt "$dir"/*.json`.
3. Open the file and check it. `"mode":"offline"` marks an offline record.
4. Remove that one file: `rm "$dir/<name>.json"`.

A record changes no later grade, so removing one is safe. Do not remove anything in the `baselines` directory unless you mean to drop a baseline. For live and replay records use `pql delete-recording` (`docs/live-grading.md`).

## Baselines

A *baseline* is a stored green result that later grades are compared with. `pql anchor` makes one. It takes the same approval:

```sh
pql anchor widgets.json --approve-unconfined
```

It is refused, exit 5, when the run is red or not measured. It also takes `--accept <file>` for accepted regressions and `--retired <file>` for checks you have removed on purpose.

**Old offline baselines are refused.** An offline baseline made before this format (below version `2.0`) was made inside a sandbox that no longer exists. A grade that would use one exits 2 with `QR22` and the cause `baseline_confined`. A baseline made under different, unapproved rules is refused with `baseline_other_rules`. To continue:

1. make the edits the refusal lists;
2. run `pql anchor`. It does not use the old baseline and carries nothing over, and the scorecard says so;
3. enter your accepted regressions and retired checks again, with `--accept` and `--retired`, where they still apply.

When you declare a command remote after you anchored, the next grade lists its checks as missing and prints `ids not in the new required set:` with the path of a file. Check each id, then give that file to `pql anchor --retired`.

## What is not checked

An offline grade does not detect or prevent any of these:

- network use, and a result that depends on it;
- reads, writes and deletes outside the temporary homes and the compared places, so a tool that writes elsewhere can pass a check that it changes nothing;
- a delete declared local that reaches your real data. The comparison of your real home may show it afterwards;
- a command declared local that changes remote data;
- a process that leaves its process group and acts later;
- a computation that runs the subject or a remote command, so that the expected value only repeats the subject's answer;
- a subject that ignores a help request, which runs the command.

## Where this is specified

The rules are in `docs/specs/conformance/`. Where this guide and the rules differ, the rules govern.

- `collection-rules.md`: QS14 to QS16 (statements and compared paths), QO8 (left out and missing statements), QD2 and QD3 (help and discovery), QP10 to QP14 (planted secret), QP15 to QP19 (bad input and crashes), QP20 and QP21 (delete check), QP22 and QP23 (rows), QS6, QS7 and QS13 (declarations).
- `collection-contract.md`: QE22 and QE23 (rules line and report), QE25 (what is listed), QE26 to QE28 (approval, statements, what was not checked).
- `build-and-rules.md`: QR19 to QR22 (approved rules and refused baselines).
- `isolation.md`: how programs start and end, what is inspected, and the stated limits.
- `schema/subject-file.schema.json`: the subject file.
