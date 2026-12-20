# Smoke API

The upstream for the first live steering smoke run. It serves the synthetic
subject, `testdata/live-subject`, so that the subject's MCP tools `get_item`
and `create_item` succeed, and it logs every request it receives, redacted.
Everything in it is synthetic. It listens on `127.0.0.1` only.

## Start it

```sh
go build -o "$BIN/smoke-api" ./testdata/smoke-api
"$BIN/smoke-api" --port 0 --log "$DIR/api.log" --port-file "$DIR/api.port"
```

- `--port` is the loopback port; `0` picks a free one. To stay on a port across a
  restart, pass the port from the first start.
- `--log` is the file each request is appended to. It is created if absent and
  never truncated, so a restart keeps the earlier lines.
- `--port-file` receives the chosen port and a newline, written whole.
- The program runs until SIGINT or SIGTERM and then exits 0. Start it before the
  setup run and stop it after the smoke run: the port is part of the subject
  file, so it must be the same for both.

The API accepts the key `pql-synthetic-smoke-api-key` in the `X-API-Key` header.
Export that value as `LIVE_SUBJECT_API_KEY` for every `pql` run against it. The
key is public and means nothing outside a loopback run.

## How the port reaches the subject file

`subject.json` is the tracked subject file. Its `live.origin` is the placeholder
`http://127.0.0.1:1`, which validates but reaches nothing. Before a run, copy
the file, with its two neighbours, to a working directory outside the
repository and replace the placeholder with the API's origin:

```sh
mkdir -p "$WORK/bin"
go build -o "$WORK/bin/subject" ./testdata/live-subject
cp -R testdata/smoke-api/empty-store "$WORK/empty-store"
sed "s#\"origin\": \"http://127.0.0.1:1\"#\"origin\": \"http://127.0.0.1:$(cat "$DIR/api.port")\"#" \
  testdata/smoke-api/subject.json > "$WORK/subject.json"
```

`binary` (`bin/subject`) and `seed` (`empty-store`) are relative to the subject
file. Use the same copy for the plan, the setup run and the smoke run. A change
to the file's bytes changes the plan, so do not edit it between them.

The subject file's Claude credential variable is `PQL_SMOKE_CLAUDE_TOKEN`.

## The log

One JSON object per line, in the order the requests arrived. The line is written
before the request is served, so a client that has seen a reply can rely on the
log holding its request.

```json
{"time":"2026-12-20T01:05:46.058733Z","method":"GET","path":"/api/widgets/b","query":"","body":null,"credential_present":true}
```

| Member | Value |
| --- | --- |
| `time` | The arrival time, RFC 3339 with nanoseconds, in UTC. |
| `method` | The HTTP method. |
| `path` | The escaped request path. |
| `query` | The raw query string, without the leading `?`; `""` when there is none. |
| `body` | The request body parsed as JSON; `null` for no body or a body that is not JSON; the string `"<redacted>"` when the body holds anything credential-shaped. |
| `credential_present` | `true` when the request had a non-empty `X-API-Key` header. |

The log never holds the credential value or any header value. A path or query
that holds the key has it replaced by `<redacted>`.

The log also holds the engine's own requests: `GET /.well-known/pql-fake-api-identity`
is the identity check each live run makes before it starts anything, with
`credential_present` false. A reader that pairs tool calls with API requests
ignores that path. The synthetic subject sends no body, so `create_item` is a
`POST /api/widgets` with its grade in `query` (`grade=gold`) and `body` null.

The comparison script, `scripts/compare-steering-smoke.py`, reads this log and
uses no engine code. It expects, for each journal entry the subject received,
the request `testdata/live-subject` makes: `GET /api/widgets/<id>` with the id
escaped as Go's `url.PathEscape` does, and `POST /api/widgets` with
`grade=<value>` escaped as `url.QueryEscape` does. It compares the log's escaped
path and raw query without decoding them. A call the subject refuses before any
request expects none, and a `past_bound` or `subject_gone` call may or may not
have made one. Pass the run's stored record with `--record`: its lists of
trials and launch failures choose the launches compared, and without it the
result is never clean. `--since <RFC 3339>` leaves out API log entries written
before the run, so the log can be reused across runs:

```sh
python3 -I -B scripts/compare-steering-smoke.py --smoke 1 --store "$NAMESPACE_DIR" \
  --api-log "$DIR/api.log" --write-tool create_item --record "$RECORD" --since 2026-12-20T01:00:00Z [--json]
python3 -I -B scripts/compare-steering-smoke.py --smoke 2 --store "$NAMESPACE_DIR" \
  --no-api-log (--write-tool NAME ... | --no-write-tools) --record "$RECORD" --since "$START" [--public-summary]
```

`--smoke 1` needs `--api-log` and at least one `--write-tool`; `--smoke 2` needs
`--no-api-log` and either `--write-tool` or `--no-write-tools` (every forwarded
tool is then a read tool, cap 8; a write tool's cap is 2). A `--write-tool` that
no frozen list in the store serves is refused.

`--record` names the run's stored record, the JSON file the engine keeps beside
the `steering` directory of its store, at `<subject key>/<digest>.json`; it is
not the report on standard error, which holds only counts. Its `steering.trials`
and `steering.launch_failures` choose the launches compared, and its
`steering.spent` is compared with their total charge, together with the cost of
each launch the run stopped before its prompt, which the record does not list.
`--record` needs `--since`, the run's start. A listed launch older than it is a
difference, and so is an unlisted launch that is not a stopped launch and was
made after it or is numbered above the run's own launches. Each
trial and launch failure the record lists is compared with the store. Without
`--record`, `--since` chooses the launches by their prompt-sent mark (else the
observation's start, else the launch record's file time) and the result is
never clean. `--since` also leaves out API log entries written before the time. Take it
immediately before the run starts, and compare the store in place, not a copy,
since a copy resets the file times read for stopped and failed launches.

The exit status is the first of these that applies, in the order 2, 1, 4, 3,
0: 2 an error (bad options, bad input, any unexpected exception); 1
differences; 4 `owner_review` lists something the owner must rule on (a trial
ended at a limit, a `call_mismatch`, `transcript_unclassified` or
`gateway_failure` row or an unpaired call, any launch failure, Claude Code
overshooting its own limit, an event shape the specification does not name,
or in smoke 1 no write forwarded); 3 something could not be evaluated (no
record, no launch, recovered trials, stopped launches, errored rows the store
cannot derive, calls with no result line, API requests it cannot count,
a launch number missing from the run); 0 clean and complete. The headline
shows both the owner-review and the incomplete counts. Advisories, such as a
call to an unserved tool name or a result over 65,536 characters, do not
change the exit status.

## The tracked files

- `main.go`: the program.
- `subject.json`: the subject file, with the `steering` object: model
  `claude-sonnet-5-5`, the credential variable, the two live-safe tools
  (`get_item` and `create_item`, both `destructive: false`), and two prompts of
  16 declared trials each: `look-up-item` (acceptable `get_item`) and `add-item`
  (acceptable `create_item`).
- `empty-store/`: the seed folder the subject file names.
- `capture/`: a rehearsal capture for the fake Claude Code
  (`internal/corpusrunner/testdata/fake-claude`): a stream, the control replies
  and the process disposition. It serves the four tools the synthetic subject
  serves in its ordinary mode, which the sealed captures do not, so the
  isolation proof accepts it. Its agent calls `get_item` and then `create_item`
  in every trial, whichever prompt it was given, because the fake replays one
  capture and does not read the prompt. A rehearsal with it therefore holds the
  read prompt in all trials and none of the write prompt's, and it exercises
  both tools. The rehearsal is `TestSmokeRehearsalReleased` in `cmd/pql`: the
  released binaries, the smoke API, a plan at cap 0 with the credential
  variables unset, the setup run, a plan at a cap, and the approved run. It uses
  no real Claude Code, no model and no Claude credential.
