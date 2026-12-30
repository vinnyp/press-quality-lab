# The build and its rules

**What this file covers.** What a result says about the program that made it: the host, the build's commit, whether its rules are an approved version, and which stored baselines it accepts. The rules are family QR. How to read the rules, and what binds, is as `collection-rules.md` says. They apply to every mode.

**Ids.** Versions 1.1 to 1.5 kept a list of macOS releases on which the confinement had been certified. That list, its suite and its rules are gone, and these ids are not reused: QR2, QR3, QR6 to QR18.

## 1. The host and the build

- **QR1. The host facts.** The engine reads three facts once (QE23): `os_version`, `os_build` and `arch`. On macOS they are `sysctl kern.osproductversion`, `sysctl kern.osversion` and `sysctl hw.machine`. On any other system all three are `null`. A value is also `null` when it cannot be read, is not UTF-8, or is longer than 32 characters. No verdict, check or refusal depends on one.
- **QR4. The build's commit.** A build's commit is the `vcs.revision` its Go build information records when that information also records `vcs.modified=false` and the revision is 40 lowercase hexadecimal characters. Otherwise, a build with no version-control settings included, it is `unknown`.

## 2. The rules a build carries

- **QR19. The rules digests.** Each of the three specifications has one folder, `docs/specs/judge/`, `docs/specs/conformance/` and `docs/specs/steering/`. Its *rule files* are every `.md` file directly in it except `CHANGES.md` and `CASES.md`, and every `.json` file in its `schema/` folder. Its *rules digest* is QE2's seed digest computed over the rule files alone, as paths relative to the folder, with no entry for a directory.
  - A build holds the bytes of the rule files of the tree it was built from, and computes the three digests from them. It reads no file at run time to do so.
  - Cases, recordings, examples, scripts and guides are not rules, so changing them does not change a digest.
- **QR20. Approved or not.** An *approved set* is a name of the form `rules-<n>`, with the version string and the rules digest of each of the three specifications. The list of them is `docs/specs/approved.json`, in which no two entries have one name, and a build holds the bytes of the list in its tree. The owner approves a set by putting the tag of its name on a commit. An entry is added after its tag exists.
  - A build's rules are **approved** when its commit is not `unknown` (QR4) and its three digests equal those of one entry. It then reports that entry's name. When several entries match, it reports the one listed last.
  - Otherwise they are **not approved**, with the first of these reasons that holds: `unknown_commit`, when the commit is `unknown`, which a build with uncommitted changes has; `no_match`, when no entry has all three digests.
  - An engine change alone changes no digest. A build that holds an approved set's rules reports that set and its own commit.
  - A list that is not valid under `schema/approved-rules.schema.json`, or that repeats a name, is an engine fault, exit 70, before the subject file is read.
  - Every scorecard, stored record and report, in every mode, states the result, the three digests and the commit (QE22, QE23).
- **QR21. What an approval is.** An approved version never changes. A correction to its rules is a new version. A specification whose digest differs from its digest in every entry carries a version string that no entry has for it. These bind the repository, and its checks enforce them; a collector does not.

## 3. Stored baselines

- **QR5. A baseline's standings.** A baseline of a live or replay lane (QL4) holds a `standings` object keyed by check id, as versions 1.2 to 1.5 wrote it: each value has `standing` `none`, with the grade id and recording digest QL4 names. Its keys are exactly the check ids of `baseline.entries`; a baseline whose keys differ is invalid. The object never reaches the judge, and decides nothing. An offline baseline this version writes holds none.
- **QR22. Which offline baselines a grade accepts.** An offline baseline this version writes records the rules digests of the judge and the conformance specification that made it, and the approved set's name or `null`.
  - An offline baseline is *foreign* when its `baseline_version` is below `2.0`, since those were made under the confinement; or when either of its two digests differs from the build's own and no one approved set of the build's list has both.
  - **An offline grade refuses a foreign baseline,** the one the user names or the one QE4 selects, with exit code 2 and the report's `refusal` `{"rule": "QR22", "cause": c}`, where `c` is `baseline_confined` in the first case and `baseline_other_rules` in the second. The message says to anchor again, and that accepted regressions and retired checks must be entered again. It also gives the list of QE26's first step, so that one message holds every edit the author owes.
  - **An anchor does not refuse one.** It is made as though the lane held no baseline: the judge gets `null` as the baseline, and nothing of the old one is carried over. The scorecard says that a foreign baseline was not used, and why.
  - A live, replay or steering baseline is never foreign. QL4 and the judge's E2 decide those.
