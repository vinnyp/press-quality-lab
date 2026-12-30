# Isolation

**What this file covers.** How an offline grade starts the subject and each computation, what it gives them, how it ends them, and how it inspects what they left. The rules are family QH. How to read the rules, and what binds, is as `collection-rules.md` says.

**What it is not.** Nothing here confines a program. The subject and the computations run with the user's own privileges, on Linux and on macOS alike, and the rules are the same on both. These rules keep one run from affecting another and keep the engine's own observations sound. §5 states what they do not prevent.

**Ids.** Versions 1.0 to 1.5 ran every offline program under a macOS confinement. The rules that defined it are gone, and their ids are not reused: QH1, QH2, QH4 to QH7, QH9 to QH11, QH15 to QH22 and QH28 to QH33. `CHANGES.md` says where the parts that remain went.

**Live and replay.** QH3 applies to every grade. QL8 of `live-and-replay.md` gives the live and replay reading of the rest.

## 1. Starting a program

- **QH3. Not as root.** The engine refuses to run when its effective user is root, before any check, with exit code 70 (QE16).
- **QH8. The private copy.** The subject's binary, and each computation's executable that the subject file names by a relative path (QA4), runs from a byte-identical copy in a directory of mode 0700 that holds nothing else. An executable named by an absolute path under `/bin` or `/usr/bin` runs in place.
  - The engine makes the copy once per grade and checks it unchanged before each use: the directory's entries, and the copy's inode, mode, size, modification time, change time and digest. A copy that changed fails the grade's invocations that would use it with `harness_fault`. It is never silently remade.
  - A program sees its copy's path, and finds nothing installed beside the original, a stated limit.
- **QH12. The environment.** The engine builds the environment of the subject, and of each computation, from this table and, for the subject, the subject file's literal declarations (QS7, and QS6's `refusal.env`). It passes nothing else through, so no other variable of the user's reaches either:

  | Variable | Value |
  |---|---|
  | `HOME` | the throwaway home, or a computation's scratch directory |
  | `TMPDIR` | `<HOME>/.pql-tmp/`, which the engine creates empty |
  | `PATH` | `/usr/bin:/bin` |
  | `LANG`, `LC_ALL` | `C` |
  | `TZ` | `UTC` |
  | `__CF_USER_TEXT_ENCODING` | on macOS only: `0x<uid>:0x0:0x0`, where `<uid>` is the engine's real user id in uppercase hexadecimal with no leading zeros |

  The last line keeps a macOS framework that Go programs load for TLS from reading a preference file in the user's real home, which it finds without `HOME`.

  A declaration rejects the subject file, on either system, when it sets any variable in this table, or any variable whose name begins `DYLD_` or `__CF_`.
- **QH13. Descriptors and terminal.** A program starts in a new session with no controlling terminal, with standard input reading `/dev/null`, and with no descriptor open beyond its three standard streams. An invocation with a declared `stdin` (QS7) reads a pipe there instead. The engine writes exactly the declared bytes to it while the program runs, then closes it, and stops writing when the program ends. A program that reads none or some of them is judged as any other.
- **QH14. The throwaway home.** Each runbook, and each invocation of a probe, gets a fresh throwaway home of mode 0700 holding a copy of the seed. Each home stands in a directory made for it alone, inside the run's own directory (QE20). The one exception is the refusal check's three read-backs that run in a home already used (QP20). A runbook's steps share its home. A discovery request's home starts empty (QD2). A computation gets a fresh scratch directory (QA4).

## 2. Ending a program

- **QH23. Ending a group.** When an invocation's or a computation's process ends, or its budget does, the engine at once sends `SIGKILL` to its whole process group, with no grace period. It waits until no process of the group is left before it compares a home, scans one, or starts another run. A group that is still there after 5 seconds makes the checks of that invocation, or the computation's check, not observed with `harness_fault`. A process that has ended and that nothing has collected still counts as left. §2 of `collection-rules.md` says where this stands among the other reasons.
  - A process that left the group before then, by starting a session or a group of its own, is not ended. It can act later, on that home or anywhere else, a stated limit.
- **QH24. The known-fast control.** Before the subject's first run, the engine starts a copy of its own binary five times, in a mode that exits 0 at once, with QH12's environment. The control kept within its bound when the slowest of the five ended within 2 seconds. QO4 reads its result.

## 3. Inspecting a home

- **QH25. Inspecting a used home.** The engine inspects a used home without following a link, opening a special file or going past a bound, and reports a link or special file the subject created as a change (QP9). For a comparison (QP6, QP20) the bounds are 100,000 entries, a depth of 256 directories below the home, and 30 seconds for one walk; QP13 gives the leak scan's bounds on bytes. An inspection that reached a bound did not finish. An entry that could not be read does not by itself leave an inspection unfinished. An entry could not be read when listing, opening or reading it failed after the engine reset its mode. An entry on another file system than the home, such as a disk the subject mounted there, is never entered or opened, nor its mode changed: it is an entry that could not be read. A home that is itself a link, a mounted disk, missing or no longer a directory could not be read either, and nothing behind it is opened or changed. A directory on the same file system that the subject put in the home's place, or in the place of the directory that holds the home, is read as the home: the engine compares what it holds like any other. When the subject moved, removed or replaced a directory further up, the home could not be read. Neither ends the grade. When that directory is the run's own (QE20), no later home, control copy or scratch directory can be made or read: every call that needs one is not started, the grade goes on to its record, and its cleanup fails. When the home itself could not be read, the comparison shows no change, whatever the earlier inspection listed. When the home or an entry in it could not be read, or an inspection or a leak scan did not finish, a check that needed it, store unchanged and the planted secret included, is not observed with `harness_fault`, unless a change or a leak was already found. A path that only the later inspection shows is such a change only when the earlier one finished and read every entry, and a path that only the earlier one shows only when both finished, and the later one listed the directory that held the path in full and the path was not in the list, or found by the same rule that this directory, or one above it inside the home, was itself gone or no longer a directory. The bytes of a file that either could not read are no change. When the home a call would run in could not be read, the call is not started, and a check that needs it is not observed with `harness_fault`. For the refusal check, QP21's table decides.
- **QH26. The read calibration.** Before the first planted-secret run of a grade, the engine writes a decoy file in a throwaway home, sets its access time a day before its modification time, reads it to its end, and checks that the access time moved. When it did not, the disk does not record reads, and no invocation of the grade proves a read (QP11). Every throwaway home of the grade is on the decoy's file system.
- **QH27. The sign of a read.** Before each planted-secret invocation the engine sets the planted file's access time a day before its modification time, and records the file's device, inode and digest. After the invocation's group has ended, it reads the access time before it opens any file of that home. The invocation shows the *sign of a read* when the access time moved, the file at that path has the same device and inode, and its bytes are unchanged.
  - The sign is not proof. The subject could set the time itself, and another process of the user's, such as a backup or an indexer, could read the file. A read that returns no bytes at the end of the file also counts. Each is a stated limit, and every scorecard with a held planted-secret check says so (QE27).

## 4. The user's real home

- **QH34. The offline real-home guard.** Before the first subject process starts, and again after the last subject process and the last computation have ended but before the judge is called, the engine reads the metadata of these paths:
  - the declared store, its `-wal` file and its `-journal` file, when the file's `store` is a path;
  - each path that the root `config_paths` lists (QS16), and, when it is a directory, every entry beneath it at any depth.

  It resolves each against two homes: the `HOME` of `pql`'s own environment, and the home the account database names for the engine's user. For each path it records the file type, inode, size, modification time and change time, or that the path is absent, which includes a path whose parent is missing or is not a directory. It never reads a file's contents. These are the *compared places*.
  - Links among a listed path's parent directories are followed. A link at the path itself, or beneath it, is recorded as a link and not followed, so a change to what it points to is not seen, a stated limit.
  - A directory that cannot be listed is metadata that cannot be read. So is a walk of one listed path that would pass 100,000 entries or 30 seconds, and so is a home that cannot be resolved, because `HOME` is not set or the account has no entry. A home that has a path but does not exist, or is not a directory, is resolved: every path under it is absent. When the file lists no path to compare, no metadata is read and none can be unreadable.
  - Absent before and after is unchanged. Any other difference is a change.
  - A change, or a listed path whose presence or metadata cannot be read before or after, makes every check of the grade that was not left out (QO8) not observed with `precondition_unmet` and the cause `real_home_changed`, a check that found a leak included. The next action names the path relative to its home, and never the home: the first in ascending byte order when there are several. When the first read already fails, the grade still runs as usual.
  - A change says only that something on the machine changed the path while the grade ran. It is not a finding about the subject.
  - The list `live.config_paths` is not used in an offline grade. A file that has it and no root `config_paths` has only its store compared, and the scorecard says that the live list was not used (QE27).

## 5. Stated limits

An offline grade does not detect or prevent any of these. The guides say so, and so does the warning or the scorecard where QE26 and QE27 name the fact:

- **Network use.** The subject and the computations can reach any network. No check looks for it, and a result can depend on it.
- **Other files.** They can read, change and delete any file the user can. Only the throwaway home and the compared places are looked at. A leak anywhere else, over the network included, is not seen.
- **A local delete that is not local.** The engine gives a delete a temporary copy of the seeded data. It cannot force the subject to use that copy. A subject that finds the user's own store can delete from it. QH34 may show that afterwards. Nothing prevents it.
- **A wrong statement.** Whether a command can change data in a remote service is the author's claim (QS14).
- **A process that leaves its group** can act after the engine has looked (QH23).
- **A computation** can run the subject itself or a remote command, so that an expected value only repeats the subject's own answer. QS12 rejects a file given to it that has the binary's content, and nothing finds a copy elsewhere.
- **Commands run by asking for help.** A subject that ignores a help request runs that command, a remote one included (QD6).
- **A kill by the system,** for lack of memory for example, reads as a crash (QO5).
- **The volume.** Access times are read to the resolution the file system keeps.
