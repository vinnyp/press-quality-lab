# The release gate

**What this file covers.** Which macOS releases a grade may measure on, the standing every grade records, the named list that decides a standing, and how a release is added to that list. The rules are family QR. How to read the rules, and what binds, is as `collection-rules.md` says.

Version 1.0 graded only on two named macOS versions. Version 1.1 lets a grade measure on any release where confinement is proved on the machine (QH2, QH9), and records whether that release is named or flagged. The standing changes no verdict, no exit code and no anchoring decision.

## 1. Terms

- **Sealed.** A specification folder is sealed at a revision when that revision holds its digest file, `KIT.sha256`, and every file the digest file lists.
- **Newest.** Of two sealed collection specifications, the newer is the one whose version string is greater, comparing the major number and then the minor number as integers.
- **Gate.** The checks of QH2 and QH9 that decide whether a grade measures.
- **Standing.** Whether a grade ran on a release the named list names: `named` or `flagged` (QR1).
- **Named list.** The append-only file of promotion and withdrawal entries that decides a standing (QR6).
- **Promotion entry.** A line of the named list that records a passing suite run on one release (QR7).
- **Withdrawal entry.** A line of the named list that cancels one promotion entry (QR7).
- **Active promotion.** A promotion entry that no later withdrawal entry names.
- **List identity.** The named list's format version and the SHA-256 of its bytes.
- **Corpus list.** The named list a `scripted` build uses, `named/corpus-list.jsonl` in this folder (QR15).
- **Census.** The policy queries of QH29 to QH33.
- **Catalog.** The operations the census queries, with their accepted answers, `census/catalog.json` in this folder.
- **Accepted answers.** For one catalog entry and one profile, the answers that let the census pass (QH29).
- **Variant.** The template of QH11 rendered for the subject or for a computation (QT5).
- **Published confinement suite.** The tests that `suite/manifest.json` in this folder lists, run by the suite runner (QR9).
- **Manifest.** `suite/manifest.json`: the suite's test ids, its tested paths and its budget table.
- **Tested paths.** The directory subtrees and single files the manifest lists, whose contents decide what the suite builds and runs (QR9).
- **Tested commit.** The repository commit a suite run built and ran (QR10).
- **Evidence log.** The file the suite writes, recording one run's results and its build provenance (QR10).

## 2. The standing

- **QR1. Every grade has a standing.** Every grade and every anchor has a standing, `named` or `flagged`.
  - A grade is `named` when its host's `kern.osproductversion` matches an active promotion under QR2.
  - Otherwise it is `flagged`, and so is every grade whose version could not be read and every grade on a system that is not macOS.
  - The standing is decided by code outside the collector: no rule of `collection-rules.md`, no observation and no judge input depends on it.
- **QR2. Matching a promotion.** A grade's version matches a promotion entry when all of these hold:
  - the version equals the entry's `release`, byte for byte;
  - no withdrawal entry names the entry's `evidence_sha256`;
  - the entry's `subject_profile_sha256` and `computation_profile_sha256` equal the digests QT5 states for this specification's two variants;
  - the entry's `manifest_sha256` equals the digest of this folder's `suite/manifest.json`, as QR9 states it;
  - the entry's `spec_version` is `1.1`, or a version this specification states carries forward. This version states none.

  A release may have several active promotions. The `build` and `arch` an entry records say what was tested; they do not narrow the match.
- **QR3. What the record keeps.** Every stored record (QE17) keeps the host's version, build and architecture in its `host` object, each `null` when it could not be read, and holds a `standing` object with:
  - `standing`: `named` or `flagged`;
  - `list`: the list identity of the named list the binary decided with, `{format_version, sha256}`;
  - `binary_commit`: the commit `pql` was built from, or `unknown` (QR4);
  - `promotions`: for a `named` standing, the `evidence_sha256` and `tested_commit` of every active promotion the version matched, in list order; for `flagged`, an empty array;
  - `cause`: the gate cause of QE12's first-match table, or `null` when the gate passed.
  The standing is decided once, at grade time, and is never worked out again from the version and a later list.
- **QR4. The binary's commit.** A binary's commit is the `vcs.revision` its Go build information records when that information also records `vcs.modified=false`. Otherwise, a build with no version-control settings included, it is `unknown`.
- **QR5. A baseline's standings.** A baseline written under 1.1 holds, beside its `baseline` and `preimages`, a `standings` object keyed by check id. Each value records the standing, `os_version`, `os_build`, `arch` and `promotions` of the grade that measured that entry.
  - When an anchor writes a baseline, an entry takes the anchoring grade's standing only when the judge's anchor output gives its check an in-scope Held or Failed result. Every other entry keeps the standing it had.
  - An entry carried from a 1.0 baseline holds the value `made_under_1_0`, which records that its standing was not recorded. It is not a third standing.
  - **The baseline's standing** is `flagged` when any entry is flagged; `named` when it has entries and every entry is named; `no_entries` when it has none; and otherwise `made_under_1_0`.
  - The `standings` object never reaches the judge: the judge's input carries the baseline's `baseline` value alone, as in 1.0.
- **QR6. The named list.** The named list is `named/list.jsonl` at the repository's root, outside every specification folder. The released `pql` holds the list as it was committed when the binary was built.
  - It is UTF-8 with one header line followed by one entry per line. Every line ends in a single LF and holds one JSON object; a duplicate key, a number outside a safe integer, a non-character or an unpaired surrogate makes the list unparseable.
  - The header is exactly `{"format_version":"1"}`.
  - The file is only ever appended to. Appending or withdrawing an entry changes no specification version.
  - A change to the list's format is a new specification version, which starts a new list file, leaves the old one readable, and states whether the old file's active promotions carry forward. Every later specification version states whether promotions recorded under an earlier version carry forward; without that statement, none do.
  - The released `pql` exits 70 before any check when its list cannot be parsed. It reads no network resource and no file the user supplies to decide a standing, and it rejects `--named-list` with exit 2 (QE16).
- **QR7. Entries.** Each entry has exactly the fields its kind needs, each in a closed form `schema/named-list.schema.json` defines.
  - A **promotion** records `kind` `promotion`, `spec_version`, `release`, `build`, `arch`, `tested_commit`, `manifest_sha256`, `subject_profile_sha256`, `computation_profile_sha256`, `evidence_sha256` and `date`.
  - A **withdrawal** records `kind` `withdrawal`, `evidence_sha256` naming one promotion, `reason` and `date`. The reason is the only free text: at most 200 characters, each printable, never generated into code, and shown to graders only as quoted data.
- **QR8. A withdrawn promotion.** When every promotion a stored `named` standing rests on is withdrawn in the binary's list, or is missing from a list of the same format version, the scorecard and the report (QE22) say so and name those promotions. The stored standing does not change.

## 3. The published confinement suite

- **QR9. What the suite is.** The suite is the manifest's list of test ids and the paths they test, frozen in this specification.
  - It covers each QH9 self-test program and its necessity demonstration, every clean program, the read calibration, the census under both profiles with a necessity case, and the real-verifier cases.
  - A necessity case passes only when the granted operation is the one that fails: in a QH9 demonstration the granted program is the one not killed, and in the census case the granted entry answers allowed and every other entry matches.
  - The manifest's tested paths are directory subtrees and single files. They include the suite runner, the log and entry writers, the catalog, the module and toolchain files, and every script a manifest test runs. They exclude the named list and its logs.
  - The manifest's budget table lists every time budget the suite and the engine use, each marked `scaled` or `fixed`, and the scales the suite accepts. A scale stretches only scaled budgets.
  - Each test result is `passed`, `failed` or `not_evaluated`. A test passes the suite only when it passed in 25 of 25 runs.
  - The suite never reads the named list, so it runs and can pass on a release that is not yet named.
  - The manifest's digest is the SHA-256 of `suite/manifest.json`'s bytes.
- **QR10. How the suite builds.** Only the tested paths at the tested commit decide what the suite builds and runs, the suite runner included, apart from the trusted inputs below.
  - **The pin.** The file `.go-version` at the repository root holds the one pinned Go version, for example `1.27.4`. The repository's gate and CI read it, and a gate check fails when any of them names a Go version another way. The runner refuses to start unless `go env GOVERSION` is `go` followed by that file's contents.
  - **The environment.** The runner starts every build and every test process from an empty environment. It passes through only `PATH`, `HOME` and `TMPDIR`, and sets `GOTOOLCHAIN=local`, `GOENV=off`, `GOWORK=off`, `GOPROXY=off`, `GOFLAGS=-mod=readonly -buildvcs=true` and `CGO_ENABLED=0`. No other `GO` variable is set. A build a test makes inherits this environment.
  - **Trusted inputs.** The installed toolchain that reports the pinned version, the Go build and module caches, and `uv` with its cache, its Python and the `jsonschema` version a manifest test names are trusted. The suite's provenance check does not detect their alteration.
  - **The tree.** Before it builds, the runner compares every tested path, untracked and ignored files included, and `named/`, with the tested commit. It also checks that no `go.work`, `go.work.sum` or `vendor/` exists at the module root. Any difference, or any such file, makes every result `not_evaluated`.
  - **Provenance.** For every binary that ran, the runner included and every binary a manifest test built, the log records the Go version, `CGO_ENABLED`, `GOARCH`, `GOOS`, `GOARM64`, the build tags, `GOEXPERIMENT` when present, `vcs.revision` and `vcs.modified`, read from the binary's build information. A binary built by a test reports its build information through the suite's shared build helper. When any binary's provenance shows another Go version, another revision than the tested commit, a modified tree, cgo, an experiment, or a tag set the manifest does not list, every result is `not_evaluated`.
- **QR11. The evidence log.** The suite writes its evidence log and the entry to append, in the formats `schema/promotion-log.schema.json` and `schema/named-list.schema.json` define.
  - The log records the host's version, build and architecture, the tested commit, the manifest digest, the two profile digests as QT5 defines them, every manifest test's result with its count of passing runs, the catalog entries the census answered `unknown` (QH31), the budget scale used, and each binary's provenance (QR10).
  - Every field has a closed form. The log holds no free text and no program output, and is at most 1 MiB.
  - The log's digest, `evidence_sha256`, is the SHA-256 of its bytes.

## 4. Promotion

- **QR12. When evidence counts.** A promotion's evidence counts when all of these hold:
  - the tested commit is on `main`: it is the pull request's base or one of the base's ancestors;
  - every tested path the manifest lists exists at the tested commit and at the base, and is equal in both;
  - the log passes every check of QR14.
  This is the one exception to the repository's rule that macOS evidence comes from a machine the owner controls.
- **QR13. The pull request.** A pull request that touches the named list or `named/logs/` changes no other path against its base.
  - It changes the list only by appending one entry after the base's last byte: a promotion with one new log at `named/logs/<evidence_sha256>.json`, or a withdrawal with no log.
  - No existing log is changed or removed.
  - It is checked against the base it merges into. When one promotion merges, any other open one is checked again against the new base.
- **QR14. The required check.** The repository's required promotion check validates every pull request.
  - Its definition and every program it runs come from the base revision, so a change to them takes effect only once merged. It reads the head's list and log only as data, never runs head code, and runs with a read-only token and no secrets.
  - No check the head defines may satisfy it. A recorded demonstration pull request tests this property once the check is live. If the host cannot guarantee it, the maintainer's confirmation of the files changed is the control, and the promotion guide says so.
  - It refuses a promotion:
    - whose appended line the released parser would reject (QR6), or that fails its schema;
    - whose log fails its schema, misses a manifest test, records one that did not pass 25 of 25, or holds a home path;
    - whose log and entry disagree on the host or the commit;
    - whose digests differ: log to entry, or entry to this specification's profile and manifest digests;
    - whose log digest an earlier entry used;
    - whose budget scale the manifest does not accept;
    - whose recorded provenance does not match the tested commit, the pin or the suite's settings (QR10);
    - whose `spec_version` is not the base's, meaning the newest sealed collection specification at the base revision;
    - that breaks QR12 or QR13.
  - It refuses a withdrawal that names no active promotion.
  - A consistently faked log cannot be told from a real run.
- **QR15. The corpus list.** A `scripted` build decides every standing against the corpus list, `named/corpus-list.jsonl` in this folder, in the named list's format, and its records carry that list's identity. A `scripted` build holds a byte-identical copy of the file. The corpus list holds:
  - release `X-test.1` with two active promotions, and a third that a later entry withdraws;
  - release `V-test.1`, whose only promotion records another specification version;
  - releases `Z-test.subject` and `Z-test.computation`, whose only promotions record a subject digest and a computation digest, respectively, that differ from this specification's;
  - release `W-test.1`, whose only promotion records another manifest digest;
  - release `Y-test.1`, whose only promotion is withdrawn.
  It names no release a real macOS reports.
- **QR16. Reaching graders.** A promotion or a withdrawal reaches graders when it merges to `main` and they rebuild `pql` from it.

## 5. The first named release, and the seal

- **QR17. Sealed at its merge.** This specification is sealed when its pull request merges: that pull request adds `KIT.sha256`, and the owner ratifies the specification before the merge.
  - The pull request carries, as its macOS evidence, a full suite run on macOS 27.2 at its head, attached and not committed.
  - The owner runs the head's own validator over a temporary repository whose base is the head and whose head appends the run's entry and its log, with every refusal of QR12 to QR14 applied, and records the command and the result in the pull request.
  - The entry is not appended. The named list starts with its header and no entries.
  - The first promotion of macOS 27.2 is then the first pull request under QR13, with its own suite run at a commit on `main`.
  - If that promotion cannot pass without a change to this folder, this specification stays sealed with no 27.2 entry, and the fix is a new specification version that states how it reads 1.1's records.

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
