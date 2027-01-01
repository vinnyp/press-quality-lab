# press-quality-lab

press-quality-lab is a measurement engine for agent-facing tools, written in Go. It starts from the
judge: a command-line program that reads JSON on stdin and writes a JSON verdict on stdout, with a
process exit code.

Status: pre-alpha. The judge and the grade command are implemented.

The judge specification lives in [`docs/specs/`](docs/specs/). Licensed under the MIT License (see
[`LICENSE`](LICENSE)).

## Install

From a checkout, with go1.27.4 (the version the gate pins) first on `PATH`:

```sh
GOTOOLCHAIN=local go install ./cmd/pql ./cmd/pql-relay
```

A build identifies its rules and whether they are approved.
For approved rules, `git log -1 --format=%H main -- docs/specs/approved.json` finds the commit to install: the last commit on `main` that changed the approval list.
For the last sealed rules, with the macOS sandbox they needed, install commit `5ca6e942c4a10d717736fed2a95b9b7aede51393`.

The first install downloads the module's dependencies, so it needs network access or a filled module cache. A shell that set `GOPROXY=off` for the gate needs it unset for the install.

This builds the released `pql` and its companion `pql-relay`, with no build tags, into `$(go env GOBIN)`, or `$(go env GOPATH)/bin` when `GOBIN` is unset. `pql-relay` must be installed beside `pql`, from the same build: `pql` looks for it only in its own directory. Build both from one clean, committed git checkout, with version-control stamping on: `go version -m` must show `vcs.modified=false` for each. Otherwise every live, replay and plan-only run is refused (`relay_unusable`, exit 70). Offline grades do not use the relay. Put that directory on `PATH`, then run `pql --help`. `go version -m "$(command -v pql)"` shows the build settings; a released build lists no `-tags`.

Never install with `-tags scripted`. That build is for continuous integration only: it adds the scripted agent and the test settings that CI grades the live, replay and steering cases with.

`pql` grades offline, live and replay on Linux and macOS. It refuses to run as root.

**An offline grade runs your tool unconfined.** The subject (the tool being graded) and the computations in your subject file run with your own privileges, in temporary homes set by environment only. They can read your files and credentials, change them, and use the network. So a grade starts nothing until you type `yes` at a terminal or pass `--approve-unconfined`. Anything else exits 2.

You state for each command whether it can change data in a remote service (`changes_remote`), and only commands you state as local run, apart from a `--help` request to every command. A command that ignores that request runs.

Warning: grading another person's subject file runs their computations on this machine.

`pql` does not check network use, or files outside the temporary homes and the places you list for comparison. It stores what the subject prints and masks only the planted secret and the values your file declares. See [`docs/offline-checks.md`](docs/offline-checks.md).

By default, pql grade and pql anchor print a text scorecard on standard output; --json prints the judge output as one JSON line instead.
The text output is not a stable interface; scripts and agents use --json.
With --json, the last line of standard error is a JSON report about the run, written on every exit, a rejected command line included.
An anchor's exit 0 is not a green run.
The report's `report_version` is 6 in every mode. Any anchor writes a baseline of version 2.0, which an older binary refuses, and an offline baseline made before 2.0 is refused by a grade. Subject files are version 1.5, which `pql create` writes; older files are still read, but an offline grade runs none of the commands they declare.

`pql` grades under judge specification 1.1, conformance collection 2.0 and steering specification 1.3. No set of these rules is approved yet, and every scorecard says so. See [`docs/release-notes.md`](docs/release-notes.md) for what changed and how to upgrade, and [`docs/live-grading.md`](docs/live-grading.md) for live and replay.

The minimum is 16 trials and the default is 40; for a prompt with a true success rate of 95%, the chance of green is 44% at 16 trials and 86% at 40.

These limits apply to offline grades. A subject or computation can fill the disk within its time budget; nothing bounds those writes.
The planted-secret check and masking can miss a canary inside a larger base64 value when its offset is not divisible by three, giving a false green or leaving a declared value unmasked.
A command that ignores a help request runs its action with your privileges, in an empty home.
Undeclared commands beyond 4,096 names or 1 MiB of names are counted but not all named; the count remains exact.

## Offline checks

[`docs/offline-checks.md`](docs/offline-checks.md) is the guide for grading your own tool offline: the approval, the statements each command needs, each check and its declarations, the scorecard, and where records are stored.

## Live and replay grades

A live grade runs the subject unconfined against its real API, after you approve its stated call count and cost. A replay grade runs the same checks against a recording of a live grade, with no call to the real API. Both run unconfined, need `pql-relay` installed beside `pql`, and are described in [`docs/live-grading.md`](docs/live-grading.md), with what they cannot show.

## Steering grades

A steering grade measures whether an agent under test picks a subject's MCP tools for an authored prompt, per check, judged by the judge. A released `pql` runs live steering with the installed Claude Code. A `scripted` source build also runs the scripted form that the test corpus uses. See [`docs/steering.md`](docs/steering.md).
