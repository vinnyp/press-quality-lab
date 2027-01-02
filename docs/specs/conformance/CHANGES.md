# Conformance collection 2.0: what differs from 1.5

Version 1.5 is sealed and is in git's history (`docs/specs/history.md`). This folder holds the current text. Its rules are 1.5's, except for those below. This file binds nothing.

**Why there is a new version.** An offline grade no longer runs under a macOS confinement, so no macOS release has to be certified and offline grades run on Linux too. What the confinement prevented is now stated by the author, watched after the fact, or named as a limit. Offline baselines do not carry over, which is why the major number changes. Live and replay grades keep their rules and verdicts.

**How to read the tables.** "Cases" names what shows the rule. A case is named by what it shows until its folder exists; the pull request that adds the case puts its number here. "Test" means an engine test, for a rule no case can express. "Seeded mistake" is the fault that a named case or test must catch.

**The schemas.** `schema/` holds the formats this text describes. The stated plan's is 1.5's.

## New rules

| Rule | What it says | Why | Cases | Seeded mistake |
|---|---|---|---|---|
| QS14 | A command states whether running it can change remote data; three states; the bare binary's default; a contradiction with `live` rejects the file | Nothing stops a remote call now, so the engine must know which calls to make | A remote delete, a remote reader, a command with no statement, an older file, and the rejected contradiction | A missing statement counts as local `offline-qs14-unstated-local`; the parser accepts a contradicting file `live-ql8-contradiction` |
| QS15 | Each call is judged whole: longest declared command, then six steps on the words after it | A local command's call can run an undeclared subcommand, such as `records purge 42` | One for each step, hidden and comma-separated names included, and help that failed, was cut or was never asked for | A word that names a known subcommand is taken for an argument; or `takes_arguments` applies when help failed; or 4,095 letters count as the probe's argument `offline-qs15-known-subcommand` `offline-qs15-failed-help` `offline-qs15-short-probe` |
| QS16 | Root `config_paths` and `comment` | The real-home guard needs paths in a file with no `live` part; JSON has no comments | A file with each; a comment in an older file is rejected | `live.config_paths` is used instead `offline-qs16-root-config` |
| QO8 | Which checks are left out, which have no statement, how a runbook stops, and the second guard | It carries QS14 and QS15 into the required set, which the judge gets before collection | A runbook with a remote second step; the same with no statement later; a delete with a remote read-back; a refusal whose confirmation only help shows to be a subcommand | A remote call outranks a missing statement; or a later step still runs; or a left-out check gets evidence. Test for the guard: planning is bypassed and the source must refuse `offline-qo8-remote-before-unstated` `offline-qo8-later-step` `offline-qo8-left-out-evidence` `offline-qo8-source-guard` |
| QH34 | The metadata of the declared store and the root `config_paths` in the user's real homes is compared before and after | It is the only sign that the subject ignored its temporary home | Test: a changed store, an unreadable path, and a leak found in the same grade | A leak finding survives the change; or an absent path counts as changed `offline-qh34-leak-survives` `offline-qh34-absent-path` |
| QE26 | The list, the warning and the approval | The subject and its computations run with the user's privileges | A case with no approval. Test: a typed `yes`, a piped `yes`, each line of the warning, each flag in the other mode | A piped `yes` approves; or the warning is not written when the flag is given `offline-qe26-terminal-linux` `offline-qe26-flag-warning` |
| QE20, QH25 | Cleanup and inspection never enter another file system | Without a confinement a subject can mount a disk in its home, and cleanup would delete what is on it | Test: a directory reported on another device, for each walk; a disk image on macOS | Cleanup deletes a file on the mounted disk `offline-qe20-mounted-cleanup` |
| QE27 | The sentences every offline result holds | A green now shows less than it did, and must say so | Every offline case compares them; one with no compared place, one with an unused live list | The sentence about the network is missing `offline-qe27-network-limit` |
| QE28 | What was not checked, on the verdict line, in the record and in the report | A run can be green with checks left out | A green run with one remote command; one of each reason in `unstated_calls` | The dimensions not checked are left off `offline-qe28-not-checked` |
| QR19 | The rules digest of a specification, and what it leaves out | A build must say which rules it used, since the text now changes in place | Test: a changed rule, a changed case | A case counts as rule text `offline-qr19-cases-in-digest` |
| QR20 | Which approved set a build matches | The same | Test: uncommitted changes, an unknown commit, several matches | A build with uncommitted changes reports an approved set `offline-qr21-uncommitted` |
| QR21 | What an approval is | The same | none: it binds the repository, not a grade | none: no engine code follows it; `scripts/check-approved.py` enforces it and has its own tests |
| QR22 | Which offline baselines are foreign; a grade refuses them and an anchor does not | A result measured under other rules is not comparable | A 1.5 baseline, and one with other digests, each with a grade and an anchor | An anchor carries an accepted regression over `offline-qr22-anchor-regression` |
| QT7, QT8 | Offline cases run real programs twice; host faults are engine tests | A scripted verifier showed only that rules map to a record | Test: a dropped call, a dropped case, a changed recording byte | A case that did not run counts as passed none: TestRealCasesControls/DroppedCall and TestRealCasesControls/RemovedResult in cmd/pql/real_cases_test.go reject missing calls and case results; this fault is in the harness, not pql. |

## Changed rules

| Rule | What changed | Why | Cases | Seeded mistake |
|---|---|---|---|---|
| QS1 | Subject-file version 1.5, with `live` optional | The new declarations | A 1.5 file with no `live` | A 1.5 file with no `live` is refused `offline-qs1-no-live`; one with `steering` is refused `steering-ls1-version` |
| QS5 | No member that version 1.5 adds may be a placeholder | An author who does not know leaves it out, and QS14 says what that means | A placeholder in `changes_remote` | It is accepted `offline-qs5-new-placeholder` |
| QS6 | A command may hold `changes_remote` and `takes_arguments`, in a 1.5 file only | The new declarations | Each new member in an older file | A 1.4 file with one is accepted `offline-qs6-older-file` |
| QS7 | Settings that change an invocation's command reject the file; an offline setting's `env` is held to QH12's names alone | The engine must know which command it runs | The rejected settings | They are accepted `offline-qs7-invocation-settings` |
| QS2, QS3, QS12, QS13 | Wording only: "version 1.3 or later", the version of steering, and what the confinement did is dropped | The documents have a new version | none: no behaviour changed | none: wording only; the confinement's removal has its own rows |
| QP1, QP15, QA1, QA7, QE5 | A left-out check is placed like any other; what a control reads no longer names the confinement; the pre-check starts nothing | They follow QO8 and the removed rules | none: the cases of QO8 and QS15 show where a left-out check is placed | none: the decisions are QO8's and QH25's, whose rows name their mistakes |
| §2's order, QO8 | No confinement step. The order starts with left out, the real home, a placeholder, then a missing statement. A computation ended by any signal is `computation_failed` | The confinement is gone | The `order:` tags | A missing statement decides before a placeholder `offline-qo2-placeholder-order` |
| QO2, QO4 | The launcher, and the causes that the confinement gave, are no longer named | The confinement is gone | The `order:` tags | none: what they still decide did not change; only causes that can no longer arise were removed |
| QO6 | A computation whose process group could not be ended makes its check not observed with `harness_fault`. The causes that the confinement gave are gone | QH23 ends a group itself now, and can fail | Test: a group that is left | The check is reported as computation_failed `offline-qo6-group-left` |
| QO5 | A `SIGKILL` the engine did not send is a crash | Nothing else sends one by design; live already reads it so | A form that kills itself | It is not observed `offline-qo5-external-sigkill` |
| QD3 | A listed command with no statement keeps discovery from holding | A file cannot be green while the engine does not know what a command does | A delete with no statement in a scope that never needs it | Only commands that a check needs count `offline-qd3-unused-unstated` |
| QD2 | Every listed command is asked for help, remote ones included | Discovery needs every command's help, and QS15 needs it too | A remote command whose only call is its help request | Help is not asked of a remote command `offline-qd2-remote-help` |
| QD6 | Nothing holds back a command that ignores the help request and acts | The confinement did | none: a stated limit | none: a stated limit; the warning (QE26) and the scorecard (QE27) say it, and their rows name their mistakes |
| QP11 | A read is proved by success, a moved access time, an unchanged file and the disk's calibration. The second, killed run is gone | It needed the confinement | Held, leaked, replaced file, failed command. Test: a disk that records no reads | An unchanged access time still holds; or a rewritten file does `offline-qp11-unchanged-atime` `offline-qp11-rewritten-file` |
| QP14 | Its limits now name any leak outside the streams and the home | | none: a stated limit | none: a stated limit, with no engine decision to weaken |
| QP20 | The delete check runs only when every call is local. A call is not started when the home it needs, or the read-back's after the call before it, could not be read. A supplied file at the path of another's side file is read as that side file | A kill came from the confinement | A guarded local delete, the same without its guard | It runs though its read-back is remote `offline-qp20-remote-read-back` |
| QP21 | A kill is no longer a sign that the confirmed call acts; a check whose seed has no content is never held | The same | A confirmed call that changes nothing | A confirmed call that changed nothing passes the control `offline-qp21-no-change-control` |
| QA4, QA6 | A computation is meant to read only what it is given, and nothing enforces it; the seed is checked after each one | It runs with the user's privileges | Test: a computation that changes the seed | The changed seed is used `offline-qa6-changed-seed` |
| QA5 | Says that whoever grades a file runs its computations with their own privileges | The same | none: a statement to the user | none: QE26 gives the approval, and its row names its mistakes |
| QH8 | An executable named by an absolute path under `/bin` or `/usr/bin` runs in place, without a copy. The copy stands in a directory of mode 0700. The reason that rested on macOS is gone | QA4 lets a computation name such a program, and QH8 did not say how it runs | Test | A system program is copied `offline-qh8-system-copied`; a changed copy is accepted `offline-qh8-removed` |
| QH12 | The table also serves computations, and holds `TMPDIR` and the macOS-only encoding variable. `refusal.env` is held to it too | One table for both systems | Test | `HOME` may be overridden `offline-qh12-removed` |
| QH14 | Each home has mode 0700 and a directory made for it alone | Other users of the machine could read it, and a subject could replace it | Test | The home can be read by others `offline-qh14-open-mode`; its files have no contents `offline-qh14-removed` |
| QH23 | The engine ends a group at once with `SIGKILL`, waits up to 5 seconds, and gives `harness_fault` when it could not | Nothing else ends it now | Test | A group still there counts as ended `offline-qh23-removed` |
| QH24, QH26 | The controls run without the confinement: a copy of the engine, and a decoy read in a throwaway home | The confinement is gone | Test | A slow control counts `offline-qh24-removed`; a disk that records no reads counts as one that does `offline-qh26-removed` |
| QH25 | What an entry or a home that cannot be read does to a check; which later-seen paths are changes; a home that became a link, a mount or something else is never followed | A subject can now replace its home | Test | A home that became a link is followed `offline-qh25-link-home`; an entry on another disk has its mode reset `offline-qh25-removed` |
| QH27 | The sign of a read is the access time alone, with the file's device, inode and bytes unchanged. It is a sign and no longer a proof, and the control that killed the read is gone | The confinement gave the proof | Test | A replaced file shows the sign `offline-qh27-removed`; a rewritten one does `offline-qp11-rewritten-file` |
| QH3 | None | | Test | The check is removed `offline-qh3-removed` |
| QH13 | None in what a program gets | | Test: an extra open file, a terminal; and the 1.5 cases for standard input | A descriptor is left open `offline-qh13-open-descriptor` |
| QE1 | The version string, the formats, and that the text changes in place until it is approved | | Every case | none: a wrong string fails every case; `TestRealCases` in `cmd/pql/real_cases_test.go` compares it |
| QE2 | The new declarations and marks are in no id. No id changes | Declaring a command remote must not hide a failing check | A relabelled command against a baseline | `changes_remote` enters the id `offline-qe2-remote-in-id` |
| QE3 | `not_run` and `surface` are set, and a left-out check stays in the required set | Judge 1.1 | Every case with a remote command | Left-out checks are dropped from the set `offline-qe3-dropped-required` |
| QE4 | The cause of a missing check that is now left out names the remote command; a foreign baseline is decided by QR22 | Judge 1.1 | Test: a baseline whose check is now left out | The command is not named `offline-qe4-missing-command` |
| QE7 | Which checks are surface checks | Judge 1.1 | A run where only surface checks passed | An undeclared bare run is not a surface check `offline-qe7-bare-surface` |
| QE8 | A left-out check has no evidence | Judge 1.1 | Every case with a remote command | It gets evidence `offline-qo8-left-out-evidence` |
| QE24 | `confined_kill` is gone. `remote_effect_unstated` and `real_home_changed` are new | The confinement is gone | The `cause:` tags | A changed real home is given another cause `offline-qe24-real-home`; a refusal is `offline-qe24-wrong-cause` |
| QE12, QE13 | The gate's causes are gone, and no offline grade reports `network_unverifiable` | There is no gate | The `cause:` tags | none: they only remove causes, and no code is left that could give one |
| QE16 | What exits 2 and 70 follows the new and removed rules | The approval and the foreign baseline are new refusals | A refused approval and a foreign baseline | A refusal exits 70 `offline-qe16-refusal-exit` |
| QE20 | A failed cleanup exits 70, as erratum E-11 of 1.0 said. A run directory that was moved or replaced is not cleaned. A failed write of the list of groups never ends a grade | A subject can now reach the run directory | Test | A directory put in its place is deleted `offline-qe20-replaced-directory` |
| QE14, with QE20 | A run whose own cleanup failed is a second exception to the judge's exit code | QE20 gives such a run exit 70, as erratum E-11 of 1.0 said, and QE14 did not say so | Test: a grade whose cleanup fails | A run whose own cleanup failed exits with the judge's code `offline-qe14-failed-cleanup` |
| QL21 | The names the engine keeps for itself are refused in `live` and in `refusal.env`. An offline setting's `env` follows QS7 and QH12 alone | This reverses a stated refusal: the older text rejected a file whose QS7 declaration set one of these names. QS7 now has its own list, and the live names mean nothing to an offline run | none: no case sets one of these names in an offline setting; `TestOfflineEnvironmentUsesOnlyQS7` covers it | An offline setting is held to the live list `offline-ql21-offline-env` |
| QE6, QE10, QL3, QL15, QL26 to QL28, QL34, QL40, QL64, QL65 | Version numbers, and the names of other files | The documents have a new version | none: no behaviour changed | none: reference wording only; no rule changed |
| QE17, QE18 | No standing is stored, and the store's path is stated before a grade | The standing is gone | Test | The path is not stated `offline-qe18-store-path` |
| QO7, QS9 | The planted secret keeps erratum E-35's step for a kill outside the budget, and gives `harness_fault` for a group that is left and for a home that could not be read. In an offline grade each copy of the seed is checked | The new text had lost both | Test, one each | The kill reads as a proved read; a changed seed is used `offline-qo7-killed-read` `offline-qs9-changed-seed` |
| QE19 | What is compared beside the judge's record, and what the runner fills | A real run holds the machine's and the build's own facts | Every case | Test: a wrong commit in the record `offline-qe19-wrong-commit` |
| QE22 | The scorecard shows the rules and whether they are approved | The standing is gone | Every case | A build of unknown commit shows another line `offline-qe22-unknown-line` |
| QE23 | Report version 6. The order of work gains the refusal of a foreign baseline, the approval and the compared places | The standing is gone | The rejections, in order | The baseline is read before the subject file `offline-qe23-baseline-first` |
| QE25 | Two signs of the confirmed control, not three. A check left out as remote is counted and shown, with null for every fact that needs a run | QP21 and QO8 | The refusal cases | A left-out check is not shown `offline-qe25-left-out`; a sign is reported when it was not seen `offline-qe25-unseen-sign` |
| QR1 | It keeps the host facts alone | No macOS release is certified | Test: a system that is not macOS | Its facts are not null `offline-qr1-other-facts` |
| QR4 | It keeps the commit | The same | Test | A build with changes reports its commit `offline-qr4-dirty-commit` |
| QR5 | It keeps live baselines' standings; an offline baseline holds none | The same | The live cases | An offline anchor writes standings `offline-qr5-standings` |
| QT5, QT6 | Recordings are what a run is checked against, on either system, with one run each and no confinement members; `verifier` and `host` are gone from a case, and `approve` and `calls` are new. A run's end can say that the program could not start | | Test: `scripts/check-recordings.py` | An altered recording passes none: scripts/check-recordings.py checks altered recordings; scripts/test_record_offline.py test_changed_result rejects a changed offline result, and scripts/test_check_recordings.py test_single_mutation_rows exercises changed recording facts and exchanges. This is a Python checker fault. |
| QL2, QL9 | A 1.5 file with no `live` is refused live | `live` is optional in a 1.5 file | The refused file | The refused file reaches the relay check `live-ql2-refused-relay` |
| QL19 | `pql create` writes a root `comment` that explains `changes_remote` and `takes_arguments` | A new author needs both | Test | It writes none `live-ql19-root-comment` |
| QL54, QL55 | A recording of 2.0 is read | The documents have a new version | 1.5's replay cases | It is unusable `live-ql54-current-recording` |
| QL59 | A report whose mode is unknown holds no standing | An offline grade has none, so none can be assumed | Test | It holds one `live-ql59-unknown-standing` |
| QL60 | The report is version 6 and shows the offline refusals | The standing is gone | 1.5's live and replay cases | It is version 5 `live-ql60-report-version` |
| QL4, QL5, QL12, QL20, QL38, QL45, QL58 | Version numbers, and the wording that named the confinement. `--approve-unconfined` is a flag of offline grades (QL58) | The confinement is gone | 1.5's live and replay cases, whose verdicts, checks, causes and exit codes do not change | none: what they decide did not change; the flag is decided by QE26, a foreign baseline by QR22 and the report by QL60 |
| QL6 | This drops a promise. An offline check keeps its id, but no longer the outcome it had under 1.5, and the sentence that R16's guarantee and AE9 still hold is gone | Programs run without the confinement, and a command may have no statement | Every offline case | none: it promises something about ids; QE2 decides them, and its row names its mistake |
| QL7 | A live or replay scorecard also shows the lines of QE22 about the rules | The rules of every grade can now be unapproved | Test | It does not show them `live-ql7-rules-lines` |
| QL8 | A file that QS14 rejects is rejected in live and replay too. The rules of the confinement are gone from the table | `live` can contradict `changes_remote` | Test: grade rejects the contradiction in live and replay with exit 2 and QS14 before collection | The parser accepts the file `live-ql8-contradiction` |
| `credit-and-routes.md` §1, §3 | The routes that the confinement closed are listed as open, watched or stated limits | | none: they restate other rules | none: they make no separate engine decision |

## Rules that are gone

| Rule | Why |
|---|---|
| QH1, QH2, QH4 to QH7, QH9 to QH11, QH15 to QH22 | They defined the profile, the launcher, its markers, the self-test, what was refused, and how a kill was read |
| QH28 | Its bounds on the profile are gone. The bounds that remain are in QH25 and QP13 |
| QH29 to QH33 | The census of the operations of a macOS release |
| QO1, QO3 | Confinement not applied, and a kill by it |
| QR2, QR3, QR6 to QR18 | The standing, the named list, promotions, the published suite and its logs |
| QT1 to QT4 | The scripted verifier and host. QT7 and QT8 replace them |
| QL61 | It tied the released binary's package list to a run of the confinement suite |
| QL63 | The private cases are to be published, so no rule keeps them apart |

## Judgment calls

The owner approved this text without reading it. These are the points where the plan left a choice, and the stricter reading was taken unless the entry says otherwise.

1. **Left out is read from the file alone.** The judge gets the mark before collection. What help shows later changes only checks not already left out (QO8).
2. **One missing statement among a stopped runbook's steps** makes every one of its remaining checks not observed, those of a remote step included.
3. **A planted secret that lists one remote command** is left out whole. The author can take that command off the list.
4. **A refusal whose seed has no content is never held.** Before, a kill could hold it, with a note that the remote effect was not seen.
5. **Surface calls are read widely.** An authored `--help`, `-h` or `help` call, and any call of an undeclared bare binary, cannot by itself carry a run that left checks out (QE7).
6. **The engine's own checks come before the question.** The pre-check runs first, so nobody approves a run that is then rejected. The controls run after it.
7. **Host facts are read on macOS only.** They decide nothing.
8. **A group that cannot be ended** makes its check not observed even when the program had already failed it, except for a leak already found (QH23).
9. **Help that lists only `help` or a hidden command** still counts as listing names, so a call with other words needs `takes_arguments` (QS15).
10. **A large config path** that cannot be walked within the bounds makes the grade not measured, and is not cut short (QH34).
11. **Rules that name old errata** still take them, but only for clauses carried over unchanged.
12. **A setup step with no required check never stops its runbook,** however it ended. That is QA9's rule from before: a later step is judged on its own run.
13. **A placeholder in one step of a runbook** decides the checks of that step and of every later one, and of every step when it is the `class` in a scope without `destructive` (QO8). The other steps before it still run, those with no check in the required set included.
14. **An ordinary folder in the home's place** is still the home (QH25). The subject may change what its home holds in any case, and the comparison sees what is there. The same holds for a folder in the place of the one that holds the home. A folder replaced further up is one of the engine's own, so the engine can no longer vouch for the home and the check is not measured. When it is the folder of the whole run, the grade still writes its record, then exits 70 because its cleanup failed (QE20). A link, a mounted disk, or no folder at all also makes the home unreadable. The same proof of a removal is asked for in a live or replay grade, whose store check compares homes as QP6 does (QL51); only a grade of a home the program locked or damaged can come out differently.

## Cases that leave

- case-071 takes route `reason`: it expected judge rule N1's `test_run`, which refuses an anchor of a scripted run. Every offline case is now a real run, so no offline grade can reach it.
- case-963 takes route `reason`: resolves-home only exercised the retired QH15 macOS profile, and its system-dependent source violates QT5.
- case-080 to case-087, case-097, case-098 and case-814 take route `reason`: each expected the confinement to stop the program (the network, a child process, another process, a file outside its home, or a changed access time). The rules now allow all of these: see the introduction, QH27 and §5 of [isolation.md](isolation.md), and QO5 and QP14. A file outside the home is watched only when it is one of QH34's compared places.
- case-947 takes route `reason`: it expected subject file version 1.5 to be rejected, and QS1 now reads that version.
