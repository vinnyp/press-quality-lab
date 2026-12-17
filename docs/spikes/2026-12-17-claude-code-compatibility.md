# Claude Code compatibility, 2026-12-17

This note records what the live driver relies on in the installed Claude Code and in macOS. Its first part measures altered copies of the app bundle. The session check follows once it has run.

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
