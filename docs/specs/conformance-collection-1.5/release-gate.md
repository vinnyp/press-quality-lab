# The release gate

**What this file covers.** Which macOS releases a grade may measure on, the standing every grade records, the named list that decides a standing, and how a release is added to that list. The rules are family QR. How to read the rules, and what binds, is as `collection-rules.md` says.

Version 1.0 graded only on two named macOS versions. Version 1.1 lets a grade measure on any release where confinement is proved on the machine (QH2, QH9), and records whether that release is named or flagged. The standing changes no verdict, no exit code and no anchoring decision. Versions 1.2, 1.3, 1.4 and 1.5 keep these rules for the offline grade. A live or replay grade has no confinement standing: its standing is `none` (QL7), and QR1 to QR5's `named` and `flagged` do not apply to it.

## 1. Terms

- **Sealed.** A specification folder is sealed at a revision when that revision holds its digest file, `KIT.sha256`, and every file the digest file lists.
- **Collection specification.** A folder `docs/specs/conformance-collection-<major>.<minor>/` of the repository, whose version string is `<major>.<minor>`.
- **Newest.** Of two sealed collection specifications, the newer is the one whose version string is greater, comparing the major number and then the minor number as integers.
- **Gate.** The checks of QH2 and QH9 that decide whether a grade measures.
- **Standing.** Whether a grade ran on a release the named list names: `named` or `flagged` (QR1).
- **Named list.** The append-only file of promotion and withdrawal entries that decides a standing (QR6).
- **Promotion entry.** A line of the named list that records a passing suite run on one release (QR7).
- **Withdrawal entry.** A line of the named list that cancels one promotion entry (QR7).
- **Active promotion.** A promotion entry that no withdrawal entry names.
- **List identity.** The named list's format version and the SHA-256 of its bytes.
- **Corpus list.** The named list a `scripted` build uses, `named/corpus-list.jsonl` in this folder (QR15).
- **Census.** The policy queries of QH29 to QH33.
- **Catalog.** The operations the census queries, with their accepted answers, `census/catalog.json` in this folder.
- **Accepted answers.** For one catalog entry and one profile, the answers that let the census pass (QH29).
- **Variant.** The template of QH11 rendered for the subject or for a computation. Its digest is QR18's.
- **Published confinement suite.** The tests that `suite/manifest.json` in this folder lists, run by the suite runner (QR9).
- **Manifest.** `suite/manifest.json`: the suite's test ids, its tested paths and its budget table.
- **Tested paths.** The directory subtrees and single files the manifest lists, whose contents decide what the suite builds and runs (QR9).
- **Tested commit.** The repository commit a suite run built and ran (QR10).
- **Evidence log.** The file the suite writes, recording one run's results and its build provenance (QR10).

## 2. The standing

- **QR1. Every grade has a standing.** Every offline grade and every offline anchor has a standing, `named` or `flagged`. A live or replay grade's standing is `none` (QL7).
  - **The host facts.** The engine reads them once (QE23). On macOS, the system's kind is `macos`; `os_version` is `sysctl kern.osproductversion`, `os_build` is `sysctl kern.osversion`, and `arch` is `sysctl hw.machine`, each `null` when it cannot be read, is not UTF-8, or is longer than 32 characters. On any other system the kind is `other` and all three are `null`.
  - A grade is `named` when its `os_version` matches an active promotion under QR2.
  - Otherwise it is `flagged`, and so is every grade whose version could not be read and every grade on a system that is not macOS.
  - The standing never changes the judge's input: for the same subject file, scope, binary and observations, a `named` and a `flagged` run send the judge the same bytes. No rule of `collection-rules.md` and no observation depends on the standing.
- **QR2. Matching a promotion.** A grade's version matches a promotion entry when all of these hold:
  - the version equals the entry's `release`, byte for byte;
  - no withdrawal entry names the entry's `evidence_sha256`;
  - the entry's `subject_profile_sha256` and `computation_profile_sha256` equal the digests QR18 states;
  - the entry's `manifest_sha256` equals the digest of this folder's `suite/manifest.json`, as QR9 states it;
  - the entry's `spec_version` is `1.5`, or a version this specification states carries forward, together with the manifest and profile digests it accepts for that version.

  **The carry-forward.** Version 1.5 states that promotions recorded under versions 1.4, 1.3, 1.2 and 1.1 carry forward. An entry whose `spec_version` is `1.4` matches when its `manifest_sha256` is `5857e1dea2fc7a3b2bd70b9cb6989675936f527bdbf068b89c30978e38422aee`, the digest of version 1.4's `suite/manifest.json`. An entry whose `spec_version` is `1.3` matches when its `manifest_sha256` is `8ab3ca4271693d6d2658a9bec142a191b636edefdc95bdf6048ec550930e4c72`, the digest of version 1.3's `suite/manifest.json`. An entry whose `spec_version` is `1.2` matches when its `manifest_sha256` is `4c45fbdbfb9f79cf86aea99372c163d800e0e2340d2cde907c81ed4c6450ef0d`, the digest of version 1.2's `suite/manifest.json`, in place of this folder's manifest digest. An entry whose `spec_version` is `1.1` still matches when its `manifest_sha256` is `ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1`, the digest of version 1.1's `suite/manifest.json`, because QL61's launcher evidence passed before version 1.2's seal (R87). In each case its two profile digests must equal QR18's, which version 1.5 keeps unchanged. Re-pointing the manifest at this folder changes its digest, so a carried entry is matched by the digest of its own version; this folder's own manifest digest is recorded at its seal.

  A release may have several active promotions. The `build` and `arch` an entry records say what was tested; they do not narrow the match.
- **QR3. What the record keeps.** Every stored record (QE17) keeps the host's version, build and architecture in its `host` object, each `null` when it could not be read, and holds a `standing` object with:
  - `standing`: `named` or `flagged`; a live or replay record holds the value `none` in place of the whole object (QL7);
  - `list`: the list identity of the named list the binary decided with, `{format_version, sha256}`;
  - `binary_commit`: the commit `pql` was built from, or `unknown` (QR4);
  - `promotions`: for a `named` standing, the `evidence_sha256`, `tested_commit`, `build` and `arch` of every active promotion the version matched, in list order, at most 64 (QR14); for `flagged`, an empty array;
  - `cause`: the gate cause of QE12's first-match table; `null` when the gate ran and passed; `not_run` when the run ended before the gate ran.
  The standing is decided once, at grade time, and is never worked out again from the version and a later list.
- **QR4. The binary's commit.** A binary's commit is the `vcs.revision` its Go build information records when that information also records `vcs.modified=false` and the revision is 40 lowercase hexadecimal characters. Otherwise, a build with no version-control settings included, it is `unknown`.
- **QR5. A baseline's standings.** A baseline written under 1.1, 1.2, 1.3, 1.4 or 1.5 holds, beside its `baseline` and `preimages`, a `standings` object keyed by check id. Each value records the standing, `os_version`, `os_build`, `arch` and `promotions` of the grade that measured that entry.
  - When an anchor writes a baseline, an entry takes the anchoring grade's standing when the judge's output gives its check any result but `out_of_scope` (`held_crediting`, `held_non_crediting`, `failed` or `failed_expected`). Every other entry keeps the standing it had in the baseline the anchor replaces. An entry the judge's anchor output drops is dropped from `standings` too.
  - An entry carried from a 1.0 baseline holds the value `made_under_1_0`, which records that its standing was not recorded. It is not a third standing.
  - An entry of a live or replay lane (QL4) holds `none`, with the grade id and recording digest QL4 names. A live or replay baseline's standing is `none`.
  - The keys of `standings` are exactly the check ids of `baseline.entries`. A baseline whose keys differ is invalid, as a baseline that fails its schema is.
  - **The baseline's standing** is `flagged` when any entry is flagged; `named` when it has entries and every entry is named; `no_entries` when it has none; `none` when every entry is `none`, as a live or replay baseline's entries are (QL7); and otherwise `made_under_1_0`.
  - The `standings` object never reaches the judge: the judge's input carries the baseline's `baseline` value alone, as in 1.0.
- **QR6. The named list.** The named list is `named/list.jsonl` at the repository's root, outside every specification folder. The released `pql` holds the bytes of that file in the tree it was built from.
  - It is UTF-8 with one header line followed by one entry per line. The header's bytes are exactly `{"format_version":"1"}`.
  - **The list cannot be parsed** when it is not UTF-8; a line holds a CR anywhere, or does not end in a single LF; the header's bytes differ; a line is not one JSON object; a line holds a duplicate key, a number outside a safe integer, a non-character, an unpaired surrogate, or a string containing a CR or an LF; a line other than the first is a header or fails `schema/named-list.schema.json`; a `date` is not a calendar date from 0001-01-01 to 9999-12-31; two promotions share an `evidence_sha256`; a withdrawal names no earlier promotion, or one an earlier withdrawal already names; or a release has more than 64 active promotions (QR3).
  - **Patterns.** Every `pattern` in this folder's schemas matches the whole string: `$` never matches before a trailing newline, and no string the named list, the evidence log, the manifest or the catalog holds contains a CR or an LF. Those four schemas also state the CR and LF exclusion in each pattern, so a validator that searches rather than matches still refuses them. A parser in a language whose regular expressions lack lookahead implements each pattern's meaning directly.
  - The file is only ever appended to. Appending or withdrawing an entry changes no specification version.
  - A change to the list's format, or to the evidence log's, is a new specification version, which starts a new list file, leaves the old one readable, and states whether the old file's active promotions carry forward. Every later specification version states whether promotions recorded under an earlier version carry forward; without that statement, none do.
  - The engine parses its list after the command line and before the subject file. The released `pql` exits 70 when its list cannot be parsed. It reads no network resource and no file the user supplies to decide a standing, and it rejects `--named-list` with exit 2 (QE16).
- **QR7. Entries.** Each entry has exactly the fields its kind needs, each in a closed form `schema/named-list.schema.json` defines.
  - A **promotion** records `kind` `promotion`, `spec_version`, `release`, `build`, `arch`, `tested_commit`, `manifest_sha256`, `subject_profile_sha256`, `computation_profile_sha256`, `evidence_sha256` and `date`.
  - A **withdrawal** records `kind` `withdrawal`, `evidence_sha256` naming one promotion, `reason` and `date`. The reason is the only free text: 1 to 200 bytes, each from 0x20 to 0x7E, never generated into code, and shown to graders only as quoted data.
  - `date` is the day the entry was written, in UTC, as a valid calendar date `YYYY-MM-DD`.
- **QR8. A withdrawn promotion.** Version 1.1 reads stored standings only from baselines. The note for a baseline names every promotion of every `named` entry all of whose promotions are withdrawn in the binary's list or missing from it. Version 1.1 has one list format, so every stored promotion was recorded under the binary's list format. Its order: the entries in order of their check ids' bytes, and within an entry its stored promotions in their stored order, each digest named at its first appearance only. The scorecard and the report (QE22, QE23) show the note. The stored standing does not change.

## 3. The published confinement suite

- **QR9. What the suite is.** The manifest, `suite/manifest.json`, whose schema is `schema/suite-manifest.schema.json`, freezes the suite's test ids, its tested paths, its build tag sets, the closed list of binary roles, its budget table and the scales it accepts.
  - The suite covers each QH9 self-test program and its necessity demonstration, every clean program, the read calibration, the census under both profiles with a necessity case, and the real-verifier cases.
  - A necessity case passes only when the granted operation is the one that fails, and everything else behaves as stated: in a QH9 demonstration the granted program is the one not killed and every other program behaves as QH9 states; in the census case the granted entry answers `allowed` and every other entry gives its accepted answer.
  - **Tested paths** are directory subtrees and single files. They include the suite runner, the log and entry writers, the module and toolchain files, every script a manifest test runs, and this folder's `census/catalog.json`, `suite/manifest.json`, `cases/`, `schema/`, `subjects/` and `behaviour/`. In version 1.4 the manifest names this folder, `docs/specs/conformance-collection-1.4/`. They exclude this folder's `KIT.sha256`, the named list and its logs.
  - **Budgets.** The budget table lists every time budget the suite and the engine use, each marked `scaled` or `fixed`. A bound a test asserts as a measured property, such as QH24's 2 seconds, is `fixed`. Version 1.2 adds the live engine's bounds, each `fixed` because the specification states its value: the per-exchange bound (QL32), the `Retry-After` cap (QL38), the injected delay (QL49), the unconfined known-fast bound (QL38), the MCP teardown grace (QL48) and the nonce's expiry (QL27). A scale multiplies every `scaled` budget and no other, and only inside the suite's own test binaries: a released `pql` reads no scale, and a budget a subject file declares is never scaled.
  - **Roles.** Each role lists the package directories whose binaries take it and the tag sets they are built with, each an ordered list of distinct build tags. A binary is built with its tag set's tags in that order, and its role is the one whose packages include the binary's main package, or for a test binary the package under test, and one of whose tag sets equals the binary's recorded tags in order. A binary that matches no role, or more than one, makes every result `not_evaluated`.
  - **The manifest's names.** Role names, test ids, budget names and tested paths are unique, two tested paths that differ only by a trailing `/` counting as the same; the manifest lists the role `pql-suite` and a `fixed` budget `test_run_timeout` of more than 0 seconds, which bounds each run of a test; it lists exactly one test whose `id` is `confinement-census`, the census test. A manifest that is not valid JSON under the judge contract's §3, fails `schema/suite-manifest.schema.json`, or breaks any rule of QR9 is invalid, and a runner given an invalid manifest, or a scale the manifest does not list, marks every result `not_evaluated`.
  - **A manifest test** has an `id`, unique in the manifest, that the log names it by; a `package`, a directory inside the tested paths; a `test`, the name of one top-level Go test function in that package; a `role`, which lists exactly one tag set; and `runs`, 25 or 1. Its binary is that package's test binary, built with that tag set. A test may state 1 run only when its own body repeats each observation it makes 25 times, each in a fresh home, and fails unless all 25 pass; every other test states 25.
  - **One run of a test** is one execution of its test binary for that `test` alone (`-test.run '^<test>$'`). The run passes only when its `go test -json` events hold a `pass` action for exactly that test and no `skip` action for it or for any of its subtests. A `skip`, a missing test, or a package that ran no test makes that run `not_evaluated`; any other outcome makes it `failed`.
  - **A test's result** over its runs is `passed` when every run passed, `not_evaluated` when any run was not evaluated, and `failed` otherwise. The log records each test's `runs`, as the manifest states them, and its count of passing runs: a `passed` result has all of its runs and a `failed` result fewer, and a result that disagrees with its runs or its count is invalid. A result QR10 makes `not_evaluated` keeps the count its runs had.
  - **What the manifest freezes.** Each manifest test establishes what this section says it covers. A change that weakens a manifest test's assertion is a change of this specification (QE1), even though the test's code lives outside this folder.
  - The suite never uses the named list to decide a result, so it runs and can pass on a release that is not yet named.
  - The manifest's digest is the SHA-256 of `suite/manifest.json`'s bytes.
- **QR10. How the suite builds.** Only the tested paths at the tested commit decide what the suite builds and runs, the suite runner included, apart from the trusted inputs below.
  - **The pin.** The file `.go-version` at the repository root holds the one pinned Go version, for example `1.27.4`. The repository's gate and CI read it, and a gate check fails when any of them names a Go version another way. The runner refuses to start unless `go env GOVERSION` is `go` followed by that file's contents.
  - **The environment.** The runner starts every build and every test process from an empty environment. It passes through only `PATH`, `HOME` and `TMPDIR`, and sets `GOTOOLCHAIN=local`, `GOENV=off`, `GOWORK=off`, `GOPROXY=off`, `GOFLAGS=-mod=readonly -buildvcs=true`, `CGO_ENABLED=0`, `UV_OFFLINE=1`, `UV_NO_CONFIG=1`, `GIT_CONFIG_GLOBAL=/dev/null` and `GIT_CONFIG_NOSYSTEM=1`, and for a test process also `PQL_SUITE_SCALE`, the scale, and `PQL_SUITE_PROVENANCE_DIR`, a directory the runner owns where the shared build helper records each binary it builds. No other variable is set. The runner starts each test process in its package's directory, as `go test` does. A build or a script a test runs inherits this environment.
  - **Python.** A manifest test that runs Python runs it through `uv run --offline` with the hash-locked requirements file `scripts/suite-requirements.txt`, which is a tested path. The log records that file's digest.
  - **Trusted inputs.** The installed toolchain that reports the pinned version, the Go build and module caches, and `uv` with its cache and its Python are trusted. The suite's provenance check does not detect their alteration.
  - **The tree.** Before it builds, the runner hashes every file under the tested paths and under the repository root's `named/`, reading each from the filesystem, and compares the set of paths and each file's blob id with `git ls-tree -r` of the tested commit. Any extra, missing or different file, any index entry under those paths marked skip-worktree or assume-unchanged, or a `go.work`, `go.work.sum` or `vendor/` at the module root makes every result `not_evaluated`.
  - **The profile digests.** The runner renders its own template, from the engine's source at the tested commit, by QR18's procedure, and digests those bytes. When either digest differs from QR18's table, every result is `not_evaluated`.
  - **Provenance.** Every `go` command a manifest test runs goes through the suite's shared build helper, which a gate check enforces, and builds a package directory inside the tested paths, never a file written at run time, so every binary records the tested commit. The runner's own role is `pql-suite`, and the log holds at least one binary of every role the manifest lists. Every binary's provenance must show: the pin's Go version; `cgo_enabled` `"0"`; `goos` `darwin`; `goarch` the host's architecture; `goarm64` `v8.0`; `gofips140`, `goexperiment`, `gcflags` and `ldflags` `null`; `vcs_revision` the tested commit; `vcs_modified` `false`; and the tags of its role's tag set, in the order the manifest lists them. For every binary that ran, the runner included, the log records its role from the manifest's closed list, the Go version, `CGO_ENABLED`, `GOARCH`, `GOOS`, `GOARM64`, `GOFIPS140`, the build tags, `-gcflags` and `-ldflags` when set, `GOEXPERIMENT` when set, `vcs.revision` and `vcs.modified`, read from the binary's build information. When any binary's provenance shows anything else, every result is `not_evaluated`.
- **QR11. The evidence log.** The suite writes into an output directory it creates, refusing one that exists: its evidence log, `promotion-log.json`, in the format `schema/promotion-log.schema.json` defines, and, only when every result is `passed`, no census entry was answered `unknown` and every binary's provenance holds, the entry to append, `promotion-entry.jsonl`, in the format `schema/named-list.schema.json` defines. A run without an entry exits nonzero.
  - The log records its `log_version` and `spec_version`; the host's version, build and architecture; the tested commit; the manifest digest; the two profile digests (QR10); the digest of `scripts/suite-requirements.txt`; whether the tree check passed; every manifest test's result with its count of passing runs, exactly once each and in manifest order; the catalog entries the census test answered `unknown` in any of its runs, which QH31 allows none of, each once, in catalog order; the budget scale used; and each binary's provenance (QR10).
  - Every field has a closed form, every role and test id comes from the manifest, and every census name from the catalog. The log holds no free text and no program output, and is at most 1 MiB.
  - **A failed check before building.** When a check before building fails (QR9's manifest rules, the pin, the module root, the tree or the profile digests), the runner writes no log and no entry. So `tree_clean` is `true` in every log a runner writes, and the promotion check still refuses one that says otherwise.
  - **A value the log cannot hold.** When any value the log must record does not fit the log's closed form, such as a build tag outside its pattern, the runner writes no log and no entry, marks every result `not_evaluated`, and exits nonzero. Such a run can never support a promotion, so nothing is lost.
  - The log's digest, `evidence_sha256`, is the SHA-256 of its bytes.
  - **Conformance.** A suite runner conforms when it marks a result `not_evaluated` exactly where QR9 and QR10 say, and every log it writes for a run that passed is accepted by the promotion check for that run.
  - **Reruns.** A contributor may run the suite more than once and submit any passing log, so a passing log shows that some run passed in full, not a failure rate. Like a consistently faked log (QR14), this is a stated limit.

## 4. Promotion

- **QR12. When evidence counts.** A promotion's evidence counts when all of these hold:
  - the tested commit is on `main`: it is the pull request's base or one of the base's ancestors;
  - every tested path the manifest lists exists at the tested commit and at the base, and is equal in both;
  - the log passes every check of QR14.
  The tested paths under the collection specification name `docs/specs/conformance-collection-1.5/`, which replaces `docs/specs/conformance-collection-1.4/` in each.
  This is the one exception to the repository's rule that macOS evidence comes from a machine the owner controls.
- **QR13. The pull request.** QR13 and QR14 apply to every pull request whose base holds the named list and the promotion check. A pull request that touches neither the named list nor `named/logs/` passes the check. Paths are compared without regard to letter case to decide whether a pull request touches the list: a path that equals `named/list.jsonl`, or lies under `named/logs/`, when folded to lower case touches it. A pull request that touches it changes no path other than `named/list.jsonl` and paths under `named/logs/`, in that exact letter case. One that touches either changes no other path, comparing its head with the tip of its base.
  - It changes the list only by appending one entry after the base's last byte: a promotion with one new log at `named/logs/<evidence_sha256>.json`, or a withdrawal with no log.
  - Every file it adds is a regular file (git mode `100644`). No existing log is changed or removed.
  - It is checked against the base it merges into: the repository requires a branch to be up to date with `main` before it merges, so when one promotion merges, any other open one is checked again against the new base.
- **QR14. The required check.** The repository's required check `promotion` validates every pull request.
  - Its definition and every program it runs come from the base revision, so a change to them takes effect only once merged. It reads the head's list and log only as git objects, never checks out or runs head code, and runs with a read-only token, no secrets and no cache. No event field the head controls reaches a shell command except through an environment variable, every action it uses is pinned by commit, a checkout keeps no credentials, and every program it runs gets its arguments as a list.
  - Before it parses anything, it checks each added file's git mode and size: a list line, its LF included, is at most 4 KiB (4,096 bytes) and a log at most 1 MiB (1,048,576 bytes).
  - **The host's guarantee.** No check the head defines may satisfy it. A recorded demonstration pull request tests this property once the check is live. If the host cannot guarantee it, the maintainer, before merging a pull request that touches the named list, runs the base revision's validator against the exact head and the current base, and records both commit ids and the result in the pull request. The promotion guide says so. No promotion merges before the check is required.
  - It refuses a promotion:
    - whose appended line the released parser would reject (QR6);
    - whose log fails its schema; lacks a manifest test, or holds one more than once or out of order, or with `runs` other than the manifest's; holds a role, test id or census name the manifest or the catalog does not; records a test that did not pass, or a result that disagrees with its count; or records any census name answered `unknown`;
    - whose log and entry disagree on the host or the commit, or whose log's `spec_version` differs from the entry's;
    - whose digests differ: log to entry, or entry to this specification's profile and manifest digests;
    - whose log digest an earlier entry used;
    - whose budget scale the manifest does not accept;
    - whose `tree_clean` is not `true`; whose binaries lack a role the manifest lists; or in which any binary's provenance differs from what QR10 requires;
    - whose requirements digest differs from `scripts/suite-requirements.txt` at the tested commit;
    - whose `spec_version` is not the base's, meaning the newest sealed collection specification at the base revision;
    - that would give its release more than 64 active promotions, or repeat an active promotion's `release`, `build` and `tested_commit`;
    - that breaks QR12 or QR13.
  - It refuses a withdrawal that names no active promotion.
  - A consistently faked log cannot be told from a real run.
  - **Conformance.** A promotion validator conforms when it accepts and refuses exactly as the fixtures under `promotions/` in this folder expect. Each fixture is a directory `promotions/<id>/` holding `fixture.json`, whose schema is `schema/promotion-fixture.schema.json`, and the trees it names. A runner of the fixtures makes each named commit, in `commits` order and with its parent, with a fixed author, committer and date. A commit's files are its parent's files, none for a commit with no parent, with the files of its tree directory laid over them; a file there whose whole content is `@@DELETE@@` removes that path instead, one whose content is `@@SYMLINK@@` followed by one space and a target makes that path a symbolic link to the target, and one whose content is `@@GITLINK@@` followed by one space and a 40-character commit id makes that path a gitlink to it, so the folder itself holds only regular files. A tree name refers to `promotions/<id>/<tree>/` when that directory exists, and otherwise to the shared `promotions/trees/<tree>/`. The markers are applied while the tree is laid over its parent, before the replacements below, which then apply to each entry's bytes (a symbolic link's target included). In the files of every commit made after the one `tested` names, it first replaces every `@@TESTED_COMMIT@@` with that commit's id and every `@@EVIDENCE@@` with the SHA-256 of the log whose path holds `@@EVIDENCE@@` in that commit, after the first replacement, renaming that log to match; a commit with `@@EVIDENCE@@` and no such log is an error in the fixture. These replacements are made before the commit is. It then runs the validator with `base` and `head`. The fixtures hold at least one accepted promotion, one accepted withdrawal, one untouched pull request, and, for every refusal QR12 to QR14 list that QR6's parse failures do not already cover, one fixture that a validator missing only that refusal would accept. A reused log digest and a withdrawal that names no active promotion are QR6 parse failures, so the fixtures for an unparseable appended line cover them. Where every input that breaks one refusal also breaks another, the two share one fixture: a census name the catalog does not hold can only appear among the names answered `unknown`, so the fixture for an `unknown` answer covers it; and a result that disagrees with its runs or its count also fails `schema/promotion-log.schema.json`, so the fixture for that schema failure covers it. A validator conforms when it accepts every fixture whose `expect.result` is `accepted` and refuses every one whose `expect.result` is `refused`; `expect.refusal` names the refusal the fixture guards.
- **QR15. The corpus list.** A `scripted` build decides every standing against the corpus list, `named/corpus-list.jsonl` in this folder, in the named list's format, and its records carry that list's identity. A `scripted` build holds a byte-identical copy of the file. The corpus list holds:
  - release `X-test.1` with two active promotions, and a third that a later entry withdraws, each recording `spec_version` `1.2` and version 1.2's manifest digest, `4c45fbdbfb9f79cf86aea99372c163d800e0e2340d2cde907c81ed4c6450ef0d`, named because QR2 carries version 1.2's promotions forward;
  - release `C-test.1`, whose only promotion records `spec_version` `1.1` and version 1.1's manifest digest, `ccf749cff326aa344a62df4a705694dee8bf8eeb81a95002c8ef08de936b6ff1`, named because QR2 carries version 1.1's promotions forward;
  - release `V-test.1`, whose only promotion records `spec_version` `1.0`;
  - releases `Z-test.subject` and `Z-test.computation`, whose only promotions record a subject digest and a computation digest, respectively, that differ from this specification's;
  - release `W-test.1`, whose only promotion records `spec_version` `1.2` and another manifest digest;
  - release `Y-test.1`, whose only promotion is withdrawn.
  The file is version 1.2's, byte for byte, so no case's standing changes. It names no release a real macOS reports.
- **QR16. Reaching graders.** A promotion or a withdrawal reaches graders when it merges to `main` and they rebuild `pql` from it.

## 5. The seal

- **QR17. Sealed at its merge.** This specification is sealed when its pull request merges: that pull request adds `KIT.sha256`, and the owner ratifies the specification before the merge.
  - The pull request carries, as its macOS evidence, the launcher evidence of QL61: a full suite run and the launcher evidence tests on macOS 27.2, at the last commit that changes a tested path, attached and not committed.
  - QR2 states that the promotions of versions 1.4, 1.3, 1.2 and 1.1 carry forward.
  - The named list is not changed by the seal. The 1.1 promotion of macOS 27.2 keeps naming that release.
  - Version 1.5 reads baselines of versions 1.0 to 1.5 (QE1, QR5) and no stored record. The seal facts of this clause (the macOS evidence and the named list) are written at 1.5's seal.

## 6. The profile digests

- **QR18. The digests.** A variant's digest is the lowercase hexadecimal SHA-256 of these bytes, derived from `confinement.md` alone:
  1. Take the text of the template's code block in QH11, from `(version 1)` to `(allow system-info)`, as lines.
  2. Replace each `{{PROCESS_TARGET}}` with the variant's target from the slot table: `self` for the subject, `same-sandbox` for a computation.
  3. Replace the line that holds only `{{PROCESS_RULES}}` with the lines of the variant's process block: none for the subject, so the line is removed; the computation block's three lines for a computation.
  4. Replace the line that holds only `{{FILE_RULES}}` with the lines of the variant's file block, exactly as printed: the subject file block, or the computation file block. Each per-instance line (`PLANTED_DIR_n`, `DECLARED_n`, `SEED_n`) appears once, in its placeholder form. The read proof's control line (QH27) is not included.
  5. Join the lines with LF, end the last with LF, and encode as UTF-8.

  The two digests, stated so a promotion entry can be checked against them (QR2, QR14):

  | Variant | Bytes | Lines | SHA-256 |
  |---|---|---|---|
  | subject | 6,765 | 112 | `97a462b627e3a5828bda8cfccb7efd1757af673e84925a49f2993f545cac6e67` |
  | computation | 7,349 | 121 | `587f0f0484b769dd00be6538f9b7143158f2e57e58d879bbcf7ebd89315d9396` |

  These are not the profile digests the corpus's recordings carry (QT5). Those were taken over the confinement spike's own rendering, and a collector reads none of them.
