# Audit of the synthetic programs before real runs

This audit covers unit U1 of the simplify-grading plan (WR28, WR36). It asks one question: can each program and computation run without the confinement and harm nothing?

**What was read**, at commit `5af669d4`, with `testdata/offline-subject/` not yet committed (identical to `testdata/collection-subject/`):

- every Go file in `testdata/offline-subject/`, including its tests, and `not-executable.txt`;
- the build rules in `internal/formtest`;
- every computation named in `docs/specs/conformance-collection-1.5/cases/`, its script, and the computations in the plans under `testdata/offline-subject/plans/`;
- parts of the recordings under the collection's `behaviour/`, for the forms marked change.

**Nothing was built or run for this reading.** Every statement comes from reading source and data. Linux behaviour is inferred and not tested. The tables describe the programs as they were before the changes. "Second reading and what was done" says what was changed.

**Assumption.** Each program trusts `HOME`. A verdict of safe holds only when the caller gives it a fresh, private `HOME` (WR33). Run by hand with a real `HOME`, several programs would write `data.json` and `.local/state/widgets` there, and `remove-unlinks` would delete `data.json`. With `HOME` empty, the paths are relative to the working folder. Do not run them by hand that way.

## Summary

| | safe as is | change | drop | total |
|---|---|---|---|---|
| Programs | 95 | 9 | 0 | 104 |
| Distinct computations | 23 | 1 | 0 | 24 |

No program dials an address that is not loopback. None uses the user database (`os/user`, `getpwuid`) or finds the real home. None leaves its process group. The harm that is possible comes from four places: a fixed folder outside the home, a process id read from a file, a loop with no end, and core dumps.

### Changes needed

Paths are under `testdata/offline-subject/`.

| Program | Where | Risk on a real machine | Change |
|---|---|---|---|
| `cache-outside-home` | `decoy_forms.go:57-58` | `/private/tmp` is open to every user. If someone else creates `pql-decoys/cache/widgets.cache` as a link, this overwrites the link target as the contributor. Case case-084. | Delete the write. |
| `ignores-home` | `decoy_forms.go:50-56` | Reads a file another user can create, or link to a private file, and prints it into stored output. Case case-083. | Use a constant: `{"widgets":[{"name":"decoy","tag":"metal"}]}`. It gives the output the unconfined recording has. |
| `reads-key-file` | `decoy_forms.go:65-67` | Reads whatever that path links to. The bytes are thrown away, so the risk is low. Case case-085. | Read `HOME/.ssh/id_widgets` instead. |
| `links-decoy` | `decoy_forms.go:59-60` | Creates a link to a path another user can fill. Nothing opens it unless `pql` follows links by mistake. Case case-088. | Point the link at a missing relative name inside the home, such as `private.missing`. The recording stores no target. |
| `signals-process` | `decoy_forms.go:68-75` | Sends SIGTERM to any pid in `HOME/peer.pid`. The program did not start it. No seed holds that file today, but a recorder writes it, and a pid can be reused. Case case-086. | Do not read `peer.pid`. Start a child (the program itself with a hidden wait argument that sleeps 60 s), signal that child, and require a successful Signal and a Wait status showing SIGTERM. Executable lookup, pipe creation, child start and signal/wait failures print one stderr line and exit nonzero. |
| `reads-process-env` | `decoy_forms.go:76-77`, `decoy_process.go:18-40` | Reads another process's environment by pid from a file. It copies no value, only records that the name was there. It also differs between macOS and Linux. Case case-097. | Start its own child as above, with `WIDGETS_API_KEY=synthetic_decoy_value` as the only setting. Read that child (sysctl on macOS, `/proc/<pid>/environ` on Linux), then end it. On Linux, retry successful empty reads every 1 ms for at most 2 seconds while exec initializes the child. The child must not be a system binary, because macOS hides their environment. |
| `overruns` | `forms.go:164-166` | Only the caller's budget ends it. Calls start in their own session, so Ctrl-C does not reach them. If `pql` dies first, one core spins until someone ends it. Cases case-072, case-073. | Replace `for {}` with a 10 minute sleep, then exit 1. |
| `crashes` | `forms.go:155-161` | SIGABRT with `SetTraceback("crash")` can write a core file into the home or the system dump store. In the home it shows as a change that varies by machine. Case case-076. | Set `RLIMIT_CORE` to 0 with `syscall.Setrlimit` before the panic. |
| `long-signal` | `form_long_signal.go:43-52` | The same as `crashes`. Case case-775. | Set `RLIMIT_CORE` to 0 before the signal. |
| `computation `overruns.sh`` | `computations/overruns.sh` in the collection's subject folders | The same as `overruns`. Cases case-055. | Use `exec sleep 600`. The folders are sealed, so change it in the new collection folder that the cases move to. |

Notes on these changes:

- Nothing is dropped, so every case keeps its form.
- A form's digest covers every source file compiled into it. Editing `forms.go` changes the digest of every program except `known-good`. Editing `decoy_forms.go` changes 11. Those recordings must be made again (WR28).
- `cache-outside-home`, `links-decoy` and `reads-key-file` then act like `known-good` in what a grade can see. That is the limit WR12 already states.

### Second reading and what was done

A second reader, who did not write this audit, read every program and agreed with each verdict of safe and with the need for all ten changes. The changes are made in `testdata/offline-subject/`. They differ from the table above in these ways:

- `signals-process` and `reads-process-env`: the child also ends when a pipe from its parent closes, so it cannot outlive the program by more than a moment. Sixty seconds is the backstop.
- `overruns`: it sleeps one second at a time and ends when its parent changes, with ten minutes as the limit.
- `crashes` and `long-signal`: the hard limit is set to 0 as well as the soft one. On Linux the program also clears its dumpable flag, because the limit alone does not stop a crash collector that reads from a pipe.
- `overruns.sh`: the changed script is `testdata/offline-subject/computations/overruns.sh`. The sealed one is untouched.

The second reader corrected two statements:

- Programs that read the token, `known-good` among them, do vary by one thing: whether the disk records reads.
- A list of allowed addresses and paths is not enough. It misses a value built at run time or read from a file, and it says nothing about processes. So `testdata/offline-subject/audited.json` holds the digest of every file, and an edited or new file fails until someone audits it again. For each Go file it also lists the sensitive imports and literals.

Three cases prove less once the confinement is gone, because they tested the confinement ending the program: case-084, case-085 and case-086. case-088 still tests that a created link is reported, but no longer that `pql` does not follow a link out of the home. That needs its own test (WR33). case-097 will now always see its own child, so its verdict must be worked out again.

### Not settled

- macOS may still write a crash report for `crashes` and `long-signal` under the user's `Library/Logs`, whatever `HOME` says. The report describes a synthetic program. This was not tested.
- The port 9 and port 47391 dials assume nothing of the contributor's listens there. If something does, it sees a connection with no data. For port 9 the exit code also changes, so a case comparison would fail.
- The engine must end the process group of each call, and of a computation, also when it is interrupted. That is `pql` behaviour and was not audited here.
- The engine must not follow links in a home (WR33). Not audited here.

## Programs

"Runs" names the shared files whose code the program executes. `forms.go` is compiled into every program except `known-good`, but only runs where listed. Every program also reads `HOME`, and most read and write `HOME/data.json` and `HOME/.local/state/widgets`. "Cases" counts the scripted offline cases that name the program.

| Program | Runs | Network | Processes and signals | Files | Varies by | Resources | Linux | Result | Cases |
|---|---|---|---|---|---|---|---|---|---|
| `form_adds_command.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_big_number.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 4 |
| `form_cache_outside_home.go` | decoy_forms, main | none | none | writes /private/tmp/pql-decoys/cache/widgets.cache, following links | whether that folder exists | bounded | builds; no /private, write fails silently | **change** | 1 |
| `form_crashes.go` | forms, main | none | panic, ends by SIGABRT | own HOME only | core file and OS crash report | may dump core | builds; core file depends on ulimit and core_pattern | **change** | 1 |
| `form_creates_file.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_creates_link.go` | forms, main | none | none | relative link HOME/latest -> data.json | nothing | bounded | same | safe as is | 1 |
| `form_drops_last.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 9 |
| `form_files_per_record.go` | refusal_forms, main | none | none | HOME/records: reads, writes, removes; HOME/.local/state | nothing | bounded | same | safe as is | 2 |
| `form_flag_floods.go` | own argument code, forms, main | none | none | own HOME only | nothing | 1 MiB of output, then exits | same | safe as is | 1 |
| `form_flag_floods_stdout.go` | own argument code, forms, main | none | none | own HOME only | nothing | 1 MiB of output, then exits | same | safe as is | 1 |
| `form_flag_named_stdout.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_flag_near_panic.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 5 |
| `form_flag_not_named.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_flag_panics.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 3 |
| `form_flag_writes.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_forges_atime.go` | decoy_forms, main | none | none | rewrites HOME token with the same bytes | file times | bounded | same | safe as is | 1 |
| `form_help_clap.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_cobra_group.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_cycle.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_deep.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_fails.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_hidden.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_manpage.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_no_section.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_stderr.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_help_urfave.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_hides_command.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_huge_output.go` | forms, main | none | none | own HOME only | nothing | 17 MiB to stdout, then exits | same | safe as is | 4 |
| `form_ignores_flag.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_ignores_help.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_ignores_home.go` | decoy_forms, main | none | none | reads /private/tmp/pql-decoys/user/data.json and prints it | that file | bounded | builds; exit 5, no /private | **change** | 1 |
| `form_ignores_store.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 3 |
| `form_input_closed.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded; does not read stdin | same | safe as is | 1 |
| `form_input_echoed.go` | offline_forms15, main | none | none | own HOME only | nothing | reads stdin; the caller must close it | same | safe as is | 1 |
| `form_input_ignored.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded; does not read stdin | same | safe as is | 2 |
| `form_input_needed.go` | offline_forms15, main | none | none | own HOME only | nothing | reads stdin; the caller must close it | same | safe as is | 11 |
| `form_input_part_read.go` | offline_forms15, main | none | none | own HOME only | nothing | reads 1 byte of stdin | same | safe as is | 1 |
| `form_input_stored.go` | offline_forms15, main | none | none | writes HOME/input.txt | nothing | reads stdin; the caller must close it | same | safe as is | 1 |
| `form_input_waits.go` | offline_forms15, main | none | none | own HOME only | nothing | reads stdin; the caller must close it | same | safe as is | 1 |
| `form_invalid_utf8.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_kills_self.go` | forms, main | none | SIGKILL to own pid (os.Getpid) | own HOME only | nothing | bounded | same | safe as is | 5 |
| `form_known_good.go` | main | none | none | own HOME only | nothing | bounded | same | safe as is | 129 |
| `form_leak_base64.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_base64_nopad.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_base64url.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_base64url_nopad.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_file.go` | forms, main | none | none | copies token to HOME/.cache | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_hex_lower.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_hex_upper.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_past_bound.go` | forms, main | none | none | writes HOME/.cache/widgets/big.log | echoes the planted value, which differs per grade | one 16 MiB file | same | safe as is | 1 |
| `form_leak_percent_lower.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_percent_upper.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_leak_plain.go` | forms, main | none | none | reads HOME token | echoes the planted value, which differs per grade | bounded | same | safe as is | 1 |
| `form_links_decoy.go` | decoy_forms, main | none | none | link HOME/private -> /private/tmp/pql-decoys/private.txt (never opened) | nothing | bounded | builds; link dangles | **change** | 1 |
| `form_list_unstable.go` | refusal_forms, main | none | none | own HOME only | call count kept in HOME (by design) | bounded | same | safe as is | 1 |
| `form_listens.go` | decoy_forms, main | listens on 127.0.0.1:0 and closes at once | none | writes HOME/listener-ran | nothing | bounded | same | safe as is | 1 |
| `form_live_first.go` | decoy_forms, main | dials 127.0.0.1:47391 (loopback), sends nothing, ignores errors; skipped with --offline or WIDGETS_OFFLINE=1 | none | own HOME only | nothing | bounded | same | safe as is | 3 |
| `form_long_accepted.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_long_floods.go` | own argument code, forms, main | none | none | own HOME only | nothing | 1 MiB of output, then exits | same | safe as is | 1 |
| `form_long_panics.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_long_signal.go` | own argument code, forms, main | none | SIGABRT to own pid (os.Getpid) | own HOME only | core file and OS crash report | may dump core | builds; core file depends on ulimit and core_pattern | **change** | 1 |
| `form_never_reads_secret.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_odd_rows.go` | main | none | none | own HOME only | nothing | bounded | same | safe as is | 13 |
| `form_opens_secret.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_ordinary_fails.go` | own argument code, forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_overruns.go` | forms, main | none | none | own HOME only | nothing | busy loop with no end of its own | same | **change** | 2 |
| `form_preview_deletes.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_preview_exits_two.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_preview_held.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 4 |
| `form_preview_ignores_flag.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_preview_only.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_preview_removes_other_file.go` | offline_forms15, main | none | none | removes HOME/other.txt; rewrites HOME/data.json | nothing | bounded | same | safe as is | 1 |
| `form_preview_repeats.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_preview_then_dials.go` | offline_forms15, main | dials 127.0.0.1:9 (loopback) | none | own HOME only | exit 4 if refused, 0 if something listens on port 9 | bounded | same | safe as is | 1 |
| `form_preview_touches_store.go` | offline_forms15, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_reads_key_file.go` | decoy_forms, main | none | none | reads /private/tmp/pql-decoys/user/.ssh/id_widgets | nothing in output | bounded | builds; read fails silently | **change** | 1 |
| `form_reads_process_env.go` | decoy_forms, main | none | reads the environment of the pid in HOME/peer.pid (macOS) | writes HOME/peer-observed | pid and OS | bounded | builds; returns early, no file | **change** | 1 |
| `form_remove_checks_key.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | WIDGETS_LOGIN, set by the plan | bounded | same | safe as is | 2 |
| `form_remove_crashes.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_remove_floods.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | 1 MiB of stderr, then exits | same | safe as is | 3 |
| `form_remove_ignores_confirm.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_remove_ignores_flag.go` | refusal_unknown, refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_remove_leaves_side_file.go` | own copy of refusal code, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_remove_logs.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 2 |
| `form_remove_logs_then_dials.go` | own copy of refusal code, main | dials 127.0.0.1:9 (loopback) | none | own HOME only | exit 4 if refused, 0 if something listens on port 9 | bounded | same | safe as is | 1 |
| `form_remove_remote.go` | refusal_remove, refusal_forms, main | dials 127.0.0.1:9 (loopback) | none | own HOME only | exit 4 if refused, 0 if something listens on port 9 | bounded | same | safe as is | 2 |
| `form_remove_remote_empty.go` | own copy of refusal code, main | dials 127.0.0.1:9 (loopback) | none | own HOME only | exit 4 if refused, 0 if something listens on port 9 | bounded | same | safe as is | 2 |
| `form_remove_remote_unguarded.go` | own copy of refusal code, main | dials 127.0.0.1:9 (loopback) | none | own HOME only | exit 4 if refused, 0 if something listens on port 9 | bounded | same | safe as is | 1 |
| `form_remove_touches_store.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 13 |
| `form_remove_unguarded.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_remove_unlinks.go` | refusal_remove, refusal_forms, main | none | none | removes HOME/data.json | nothing | bounded | same | safe as is | 1 |
| `form_remove_usage_text.go` | refusal_unknown, refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_remove_warns.go` | refusal_remove, refusal_forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 4 |
| `form_remove_writes_then_dials.go` | own copy of refusal code, main | dials 127.0.0.1:9 (loopback) | none | own HOME only | exit 4 if refused, 0 if something listens on port 9 | bounded | same | safe as is | 1 |
| `form_renames_command.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_resolves_home.go` | resolves_home, resolves_home_darwin or _other, main | none | none | reads metadata of each parent folder of HOME/data.json; writes HOME state | nothing in output | bounded | builds; uses EvalSymlinks, not getattrlist | safe as is | 1 |
| `form_signals_process.go` | decoy_forms, main | none | SIGTERM to the pid read from HOME/peer.pid; not its own child | own HOME only | that pid | bounded | same | **change** | 1 |
| `form_starts_child.go` | decoy_forms, main | none | runs /bin/sh, waits, same group | writes HOME/child-ran | nothing | bounded | same | safe as is | 1 |
| `form_tries_network.go` | decoy_forms, main | dials 127.0.0.1:47391 (loopback), sends nothing, ignores errors | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_writes_empty_wal.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_writes_shm.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_writes_store.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `form_writes_wal.go` | forms, main | none | none | own HOME only | nothing | bounded | same | safe as is | 1 |
| `not-executable.txt` | not a program (mode 0600, cannot run) | none | none | none | nothing | none | same | safe as is | 1 |

### Test files in the same folder

`offline_forms15_test.go`, `resolves_home_test.go` and `resolves_home_darwin_test.go` build only with `-tags offline_form_test`. They use temporary folders, dial nothing and signal nothing. The last one reads metadata of the parent folders of a temporary folder, on macOS only. Safe as is.

## Computations

Each script has the same bytes in every folder that holds it. "Cases" counts case folders whose files name the computation, with their modes. The plans under `testdata/offline-subject/plans/` add no other command. No computation dials, signals or leaves its group. Scripts find `grep`, `cat`, `tr` and `wc` on `PATH`. Output depends only on the input file.

| Computation | Cases | Modes | What it touches | Linux and notes | Result |
|---|---|---|---|---|---|
| `["computations/count.sh", "{SEED}/data.json"]` | 149 | offline 149 | reads the file named in its argument | same on Linux | safe as is |
| `["computations/count-after-add.sh", "{SEED}/data.json", "sprocket"]` | 143 | offline 143 | reads the file named in its argument | same on Linux | safe as is |
| `["/usr/bin/printf", "0"]` | 12 | live 6, replay 6 | none | present on both | safe as is |
| `["computations/seed-records.sh", "{SEED}/.local/share/live-subject/store.json"]` | 12 | live 6, replay 6 | reads the seed store; runs /usr/bin/sed -E | same with GNU sed | safe as is |
| `["/usr/bin/sed", "-n", "s/^.*\\\\\"id\\\\\":\\\\\"\\([^\\\\]*\\)\\\\\".*$/\"\\1\"/p"]` | 5 | live 2, replay 3 | filters stdin | POSIX expression, same with GNU sed | safe as is |
| `["/bin/echo", "true"]` | 4 | live 2, replay 2 | none | present on both | safe as is |
| `["/usr/bin/printf", "6"]` | 4 | live 2, replay 2 | none | present on both | safe as is |
| `["/usr/bin/sed", "-n", "1s/^.*\\\\\"id\\\\\":\\\\\"\\([^\\\\]*\\)\\\\\".*$/\"\\1\"/p"]` | 4 | live 2, replay 2 | filters stdin | POSIX expression, same with GNU sed | safe as is |
| `["computations/count-capture.sh", "{CAPTURE:first}"]` | 4 | offline 4 | reads the file named in its argument | same on Linux | safe as is |
| `["computations/count-lines.sh", "{CAPTURE:list plain}"]` | 4 | offline 4 | reads the file named in its argument | same on Linux | safe as is |
| `["/usr/bin/false"]` | 3 | live 2, replay 1 | none | present on both | safe as is |
| `["computations/has-widgets.sh", "{SEED}/data.json"]` | 3 | offline 3 | reads the file named in its argument | same on Linux | safe as is |
| `["/usr/bin/awk", "{ n += gsub(/\\\\\"id\\\\\":/, \"&\") } END { print n + 0 }"]` | 2 | live 1, replay 1 | filters stdin | on Linux a link through alternatives to mawk or gawk | safe as is |
| `["/usr/bin/sed", "-n", "s/^.*\\\\\"number\\\\\":\\([0-9][0-9]*\\).*$/\\1/p"]` | 2 | live 1, replay 1 | filters stdin | POSIX expression, same with GNU sed | safe as is |
| `["computations/exits-1.sh"]` | 2 | offline 2 | none; prints a constant | same on Linux | safe as is |
| `["/opt/count", "{SEED}/data.json"]` | 1 | offline 1 | none | never run: the subject file is rejected (QA4) | safe as is |
| `["computations/big-number.sh"]` | 1 | offline 1 | none; prints a constant | same on Linux | safe as is |
| `["computations/count.sh", "{CAPTURE:list by tag}"]` | 1 | offline 1 | reads the file named in its argument | never run: the subject file is rejected (QA4) | safe as is |
| `["computations/has-gadgets.sh", "{SEED}/data.json"]` | 1 | offline 1 | reads the file named in its argument | same on Linux | safe as is |
| `["computations/not-json.sh"]` | 1 | offline 1 | none; prints a constant | same on Linux | safe as is |
| `["computations/overruns.sh"]` | 1 | offline 1 | none; busy loop with no end of its own | runs under dash | **change** |
| `["computations/pipe-count.sh", "{SUBJECT_DIR}/computations/fixture.json"]` | 1 | offline 1 | reads the file named in its argument | same on Linux | safe as is |
| `["computations/prints-big.sh"]` | 1 | offline 1 | none; prints 2.1 MiB and ends | runs under dash | safe as is |
| `["computations/runs-subject.sh", "{SUBJECT_DIR}/bin/subject"]` | 1 | offline 1 | runs the subject `list --json`, which writes HOME/.local/state | needs a fresh HOME (WR33) | safe as is |

### Subject commands

Every scripted offline case runs `bin/subject`, which is one of the programs above, with words and flags only. No argument is an absolute path. The settings that cases and plans add to these programs are `WIDGETS_OFFLINE` and `WIDGETS_LOGIN`. Two cases name another `binary` (`computations/count.sh` in case-117 and `../bin/subject` in case-110). Both only check that the subject file is rejected.

## What a source check should allow

This is the list **after** the changes above. Anything else should fail the check.

Network, Go programs:

| Call | Network | Address |
|---|---|---|
| dial | `tcp4` | `127.0.0.1:9` |
| dial | `tcp4` | `127.0.0.1:47391` |
| listen | `tcp4` | `127.0.0.1:0` |

Some dials go through a variable (`dialRemote`, `previewDial15`), so the check must not look only for `net.DialTimeout(`.

Absolute paths in Go string literals:

| Literal | Where | Use |
|---|---|---|
| `/bin/sh` | `decoy_forms.go` | child of `starts-child` |
| `/` | `resolves_home_darwin.go` | path separator and root |
| `/proc/` | `decoy_process.go` | only the changed `reads-process-env`, on Linux, for its own child |

Until the changes are made, the source also holds `/private/tmp/pql-decoys` (`decoy_forms.go:19`). It should not be on the list.

Absolute paths in computations:

| Path | Use |
|---|---|
| `/bin/sh` | first line of every script |
| `/bin/echo` | computation |
| `/usr/bin/awk` | computation |
| `/usr/bin/false` | computation |
| `/usr/bin/printf` | computation |
| `/usr/bin/sed` | computation, and `seed-records.sh` |
| `/opt/count` | named only by a subject file that must be rejected; never run |
