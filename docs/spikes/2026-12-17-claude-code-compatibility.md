# Claude Code compatibility, 2026-12-17

This note records what the live driver relies on in the installed Claude Code and in macOS. **A copied bundle runs a full session, and every row of the isolation proof (LS18) held in four starts out of four.** The first part measures altered copies of the app bundle. The second is the session check.

**Versions:** Claude Code 2.1.351, macOS 27.2 (26B123), Apple silicon.

## What macOS does with an altered copy of the bundle

The installed executable sits in an app bundle of four files, 315 MB in all, with no links: `Contents/Info.plist`, `Contents/CodeResources`, `Contents/_CodeSignature/CodeResources` and `Contents/MacOS/claude`.

Each row is a fresh copy of the whole bundle in a temporary directory, without extended attributes, with one thing changed. Each ran `--version` only, in an empty home, with no credential. No session started.

| What changed in the copy | Result | `codesign --verify --strict` |
|---|---|---|
| Nothing | Ran, exit 0 | passes |
| One byte added to `Contents/CodeResources` | Ran, exit 0 | passes |
| One key added to `Contents/Info.plist` | Killed, exit 137 | fails |
| `Contents/Info.plist` removed | Killed, exit 137 | fails |
| A comment added to `Contents/_CodeSignature/CodeResources` | Never started. Still waiting after 40 s | fails |
| One bit changed in the middle of the executable | Never started. Still waiting after 40 s | fails |
| One bit changed near the start of the executable | Never started. Still waiting after 40 s | fails |
| The executable copied alone, with no bundle | Killed, exit 137 | not run |

For the three that never started, the system log shows macOS presenting a security prompt on the screen at that moment. The process waits until someone answers it.

**What follows from this:**

- An unaltered copy of the whole bundle runs. A copy of the executable alone does not.
- macOS refused every altered copy whose signature check fails. The one altered file it accepted is also accepted by that check.
- A refusal is not always an exit. It can be a process that never writes anything, so every start needs a time limit. The sealed limits already cover this: 10 seconds for `--version` and 30 seconds from the start to the helper's hello.
- This was measured on one macOS release. `pql` does not rely on it: it digests the executable before each launch, and the user guide says the digest covers the executable only.

## The session check

`cmd/pql/claude_compat_test.go` starts a copy of the installed bundle with LS16's arguments and LS17's environment, serves the synthetic subject's eight tools through the real helper, and reads LS18's three reports. It sends no prompt, so no model ran. The owner approved at most five starts. Four were used.

Each start ran this command, with the subscription credential in `CLAUDE_CODE_OAUTH_TOKEN`:

    PQL_CLAUDE_COMPAT=<scenario> PQL_CLAUDE_COMPAT_COUNTER=<file> PQL_CLAUDE_COMPAT_RAW=<directory> go test -count=1 -v -run '^TestClaudeCompatibility$' ./cmd/pql/

Start 4 also set `PQL_CLAUDE_COMPAT_EXECUTABLE` to the kept copy described at the end of this note. The executable's SHA-256 in every start is `d316f1795018b33bfe2eac19fc06fce658b99e8ac23a5615faae97c934c6d6a4`.

| Start | Commit | Scenario | Proof rows held | How it ended |
|---|---|---|---|---|
| 1 | `b19c6648` | close standard input | 12 of 12 | exit 0 in 10 ms |
| 2 | `287d30c3` | kill the helper, wait 5 s, then TERM | 12 of 12 | exit 143 in 12 ms |
| 3 | `287d30c3` | TERM | 12 of 12 | exit 143 in 71 ms |
| 4 | `75321331` | close standard input | 12 of 12 | exit 0 in 11 ms |

The rows, each held in every start: `commands`, `output_style`, `current_permission_mode` and `models` of `initialize`; `mcpServers` of `mcp_status`; `toolSearch.enabled`, `mcpTools`, `tools`, `categories`, `agents`, `memoryFiles` and `mcpInstructions` of `get_context_usage`. In starts 2 and 3 the `mcp_tools` category held 427 tokens against a sum of 426.

**Start 1 reported a failure that was the check's own.** It stopped with "credential in stdout". At that commit the check searched for the Claude credential and the trial's gateway token together. Claude Code's `mcp_status` reply echoes the helper's arguments, and `--token` is one of them. LS18 forbids only the Claude credential there, and LS23 masks the trial's token in what is stored. The check now searches for each alone. Starts 2 and 3 found the trial's token on standard output and the Claude credential on neither channel. Start 1 kept no output, so its own hit was not examined.

**Start 4 repeated the check after a review found gaps in it.** Until then the check did not fail when the helper connected a second time before the proof ended, which LS24 refuses. It looked for processes left behind only in Claude Code's own group and among those holding the trial's socket. It searched for instruction files above the working directory only along the path as spelled, not along the path with links resolved. Starts 1 to 3 therefore show nothing about an early second connection or about a process that left the group. Start 4 ran the corrected check: the helper connected once, and no new process outside the group named the trial's directory in its command line.

**What the starts showed beyond the proof:**

- **TERM is an exit, not a signal.** Claude Code handles TERM and exits with code 143, so its wait status is an ordinary exit. No start needed KILL.
- **A dead helper is not reported.** Five seconds after the helper was killed, Claude Code was still running, had not started another helper, and still reported `service` as `connected`. The gateway's own connection is the evidence that a helper has gone, not `mcp_status`. What Claude Code does at its next tool call needs a prompt, so the first smoke run covers it.
- **The helper runs in Claude Code's process group.** Ending the group ended the helper. After every start, nothing was left in that group and no process held the trial's socket. Start 4 also found no other new process that named the trial's directory. A process that left the group and named neither would not be seen.
- **Standard output and standard error were quiet.** In starts 2 to 4 standard output held nothing but control replies before a prompt, and standard error was empty.

## Managed policy and delivered settings

LS15's list of policy locations was compared with Claude Code's documentation on 2026-12-17. The documentation lists the same files and the same preference domain for macOS and Linux. It also lists Windows locations, which do not apply here.

LS15 states one limit: settings that an organization's server delivers leave no file before a launch. The check confirms it. Every start wrote `remote-settings.json` into its fresh configuration directory. In starts 2 to 4 the file was an empty object, so no setting was delivered to this credential. Another credential could receive some, and nothing in LS18's reports would show them. The starts also wrote `policy-limits.json`, whose values the check does not read.

## What was kept

One copy of the checked bundle is kept outside this repository, so an update of Claude Code does not change what the smoke runs use. Its executable has the digest above. The raw replies were deleted.
