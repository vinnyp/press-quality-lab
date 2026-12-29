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
For the sealed rules that preceded this change, install the last commit before the switch.

The first install downloads the module's dependencies, so it needs network access or a filled module cache. A shell that set `GOPROXY=off` for the gate needs it unset for the install.

This builds the released `pql` and its companion `pql-relay`, with no build tags, into `$(go env GOBIN)`, or `$(go env GOPATH)/bin` when `GOBIN` is unset. `pql-relay` must be installed beside `pql`, from the same build: `pql` looks for it only in its own directory. Build both from one clean, committed git checkout, with version-control stamping on: `go version -m` must show `vcs.modified=false` for each. Otherwise every live, replay and plan-only run is refused (`relay_unusable`, exit 70). Offline grades do not use the relay. Put that directory on `PATH`, then run `pql --help`. `go version -m "$(command -v pql)"` shows the build settings; a released build lists no `-tags`.

Never install with `-tags scripted`. That build is for continuous integration only: it adds the scripted verifier and host that CI grades the corpus with.

`pql` installs on any system, but an offline `pql grade` and `pql anchor` measure only on an arm64 Mac. They run each subject under `sandbox-exec`, and on any other system they cannot measure any check. Live and replay grades run no confinement and run on any system.

On any macOS release, a grade first proves on your machine that the confinement works: it starts its launcher under both confinement profiles and runs its self-test. When that proof fails, every check is reported as not observed, with the cause and what to do next. When it passes, the grade measures. Either way, its record carries a standing:

- **named**: the release is on the named list, `named/list.jsonl`, because someone ran the published confinement suite on it and the run was merged;
- **flagged**: the list holds no promotion of the release made for this version of the specification and its confinement. The grade still measures, but it rests on this machine's self-test alone.

The named list is built into `pql`, so a newly named release reaches you when you rebuild `pql` from `main`. To get a release named, see `docs/promotion-guide.md`.

Warning: grading another person's subject file runs their computations on this machine.

By default, pql grade and pql anchor print a text scorecard on standard output; --json prints the judge output as one JSON line instead.
The text output is not a stable interface; scripts and agents use --json.
With --json, the last line of standard error is a JSON report of the grade's standing, written on every exit, a rejected command line included.
An anchor's exit 0 is not a green run.
The report's `report_version` is 5 in every mode, offline included. Any anchor, offline included, writes a baseline of version 1.5, which an older binary refuses. Subject files are version 1.4, which `pql create` writes; older files are still read.

`pql` grades under collection specification 1.5 and steering specification 1.2, both sealed. Collection 1.4 added checks on bad input, delete refusals and empty results, so a tool that graded green under 1.3 can end PROVISIONAL with exit 4. Collection 1.5 adds no check. A subject file of an earlier version places the same checks, with the same ids, as under 1.4. A version 1.4 file can declare more: a delete that previews, a standard input for a command, and finer places for rows. Masks in a recording now keep a JSON response valid, and a replay of an older recording reports a check that rests on a response a mask broke as not measured. See [`docs/offline-checks.md`](docs/offline-checks.md) for what each check does and what to declare, and [`docs/live-grading.md`](docs/live-grading.md) for live and replay.

The minimum is 16 trials and the default is 40; for a prompt with a true success rate of 95%, the chance of green is 44% at 16 trials and 86% at 40.

These limits apply to offline grades. A subject or computation can fill the volume by writing inside its home within its time budget; version 1.0 does not bound those writes.
The planted-secret check and masking can miss a canary inside a larger base64 value when its offset is not divisible by three, giving a false green or leaving a declared value unmasked.
A command that ignores a help request runs its action inside full confinement in an empty home.
Undeclared commands beyond 4,096 names or 1 MiB of names are counted but not all named; the count remains exact.

## Offline checks

[`docs/offline-checks.md`](docs/offline-checks.md) is the guide for grading your own tool offline: the made-up-flag, flag-named and long-argument checks and their opt-outs, the delete-refusal check and the delete that previews, a declared standard input, `rows` for empty results, and what a command that starts another program shows.

## Live and replay grades

A live grade runs the subject unconfined against its real API, after you approve its stated call count and cost. A replay grade runs the same checks against a recording of a live grade, with no call to the real API. Both run on any operating system, need `pql-relay` installed beside `pql`, and are described in [`docs/live-grading.md`](docs/live-grading.md), with what they cannot show.

## Steering grades

A steering grade measures whether an agent under test picks a subject's MCP tools for an authored prompt, per check, judged by the judge. A released `pql` runs live steering with the installed Claude Code. A `scripted` source build also runs the scripted form that the test corpus uses. See [`docs/steering.md`](docs/steering.md).
