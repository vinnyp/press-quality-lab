# Release notes

## Unreleased

### Offline grades no longer use a macOS sandbox

An offline `pql grade` or `pql anchor` now runs your tool with your own privileges, in temporary homes, on Linux and macOS. No macOS release has to be named. Nothing stops the tool from using the network or your files. Read [`offline-checks.md`](offline-checks.md) before you grade.

**What you will notice:**

- **An approval.** A run starts only after you type `yes` at a terminal or pass `--approve-unconfined`. Anything else exits 2.
- **Subject file version 1.5.** Each command states `changes_remote`. Only local commands run, apart from a `--help` request to every command. Optional `takes_arguments`, root `config_paths` and root `comment` are new. A command with no statement is not measured.
- **Retired flags.** `--named-list`, `--verifier`, `--host` and `--behaviour` are now unknown flags, exit 64.
- **New formats.** The `--json` report is version 6, stored records and new baselines are version 2.0, and new recording sets carry specification version 2.0. Offline reports and records have no `standing` or `baseline_standing`. They say which rules the build holds, what was not checked and what was compared.
- **Old offline baselines are refused.** A grade exits 2 and says to anchor again.
- **No certification.** `pql-suite`, the list of named macOS releases and the `promotion` check are gone.
- **Changed checks.** A kill no longer shows that a confirmed delete acted. A delete check runs only when all its calls are local. A tool that starts another program, or uses the network, is judged on what it prints and leaves.

Live, replay and steering grades keep their rules and verdicts, and their older baselines and recording sets still work.

The rules are judge 1.1, conformance collection 2.0 and steering 1.3. None is approved yet, and every scorecard says so.

### How to upgrade

Do these in order.

1. Copy your subject files and your `pql` store somewhere safe. The store is `~/Library/Application Support/pql` on macOS, and `$XDG_CONFIG_HOME/pql` or `~/.config/pql` on Linux. You need the copies to go back.
2. Build and install `pql` and `pql-relay` from the same commit (see the README).
3. In each subject file, set `subject_file_version` to `1.5` and add `changes_remote` to every command. Add `config_paths` for the paths in your real home that the tool could change. A list under `live` is not used offline.
4. Update your scripts. Add `--approve-unconfined` to offline runs, remove the retired flags, and read report version 6.
5. Run `pql grade`. Make the edits it lists, including any `takes_arguments`, and run it again.
6. Run `pql anchor`. It uses nothing from an old offline baseline. Enter your accepted regressions and retired checks again, with `--accept` and `--retired`, where they still apply.

A live, replay or steering baseline you anchor with this build is version 2.0 too. If you go back later, it has to leave the store with the others.

### How to go back to an older build

An older build stops, with exit 70 and `invalid stored baseline`, on the first baseline it cannot read in a lane. A lane is where the store keeps the baselines of one mode: offline, live, or the replay of one recording set. A readable baseline beside it does not help. So every version 2.0 baseline has to leave the store, offline, live and replay.

1. Move every 2.0 baseline out, keeping its place so that you can put it back. On Linux, set `store` to the Linux path above.

   ```sh
   store="$HOME/Library/Application Support/pql"
   keep="$HOME/pql-2.0-baselines"
   grep -rlF '"baseline_version":"2.0"' "$store" | grep '/baselines/' | while IFS= read -r file; do
     rel="${file#"$store"/}"
     mkdir -p "$keep/$(dirname "$rel")"
     mv "$file" "$keep/$rel"
   done
   ```

2. Check that none is left. This prints nothing:

   ```sh
   grep -rlF '"baseline_version":"2.0"' "$store" | grep '/baselines/'
   ```

3. Restore your copies of the subject files from step 1 of the upgrade. An older build rejects a version 1.5 file.
4. Build and install `pql` and `pql-relay` from commit `5ca6e942c4a10d717736fed2a95b9b7aede51393`, the last one on `main` that grades with the sandbox.

The older build cannot replay a recording set made by the newer one. It also grades offline only on an Apple silicon Mac, with the sandbox it had.
