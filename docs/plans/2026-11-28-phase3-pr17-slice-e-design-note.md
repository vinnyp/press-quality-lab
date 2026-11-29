# Design note: PR17, slice e (baselines and anchoring)

**Plan group:** `docs/plans/2026-11-24-2115-feat-grade-command-plan.md` PR17. **Unit:** U19.

This note follows the slice d end-to-end note, `docs/plans/2026-11-28-phase3-pr16-slice-d-end-to-end-design-note.md`, and the slice f note, `docs/plans/2026-11-28-phase3-pr14-slice-f-design-note.md`. Their definitions and controls hold here. Its design review is logged in `docs/agent-reviews/2026-11-28-phase3-pr17-design-note-reviews.md`. Erratum E-59 (owner ruling, 2026-11-28) and an amendment to GKD8 are part of it.

## What the slice makes true

Today every grade with `--baseline`, and every anchor, ends at exit 70 with `QE4: planning rule not built` before the pre-check. After PR17:
- a grade compares against a baseline, as QE4 chooses it, and lists the ids that baseline holds and the new required set lacks;
- `pql anchor` asks the judge, and when the judge anchors it stores a new baseline;
- a scripted anchor is refused with exit 5 after full collection (QT2, judge rule N1, KTD9), not with exit 70 before it. This clears the first private scoring round's one wrong record.

The judge decides every comparison, every refusal and which entries carry over. The engine chooses the baseline, passes it, and stores what the judge returns.

### The order of a run

1. The subject file is validated, as today.
2. The named files are read: `--baseline`, `--retired` and `--accept` (E-59).
3. Without `--baseline`, the store is read for QE4's latest baseline.
4. The pre-check runs with the baseline, and for an anchor the retired ids and accepted regressions (QE5).

A bad stored baseline can therefore end a run at exit 70 before the judge would reject an unknown scope under X1. The order is fixed by QE5, whose pre-check carries the baseline.

### The store's layout (KTD5, QE17)

Each subject file keeps its key directory, `root/<sha256 of the canonical path>/`. In it:
- records stay `<sha256 of the bytes>.json`, as today;
- baselines are `baselines/<sha256 of the bytes>.json`;
- missing-id lists are `missing/<sha256 of the bytes>.json`.

Every directory is 0700 and every file 0600. An existing directory's mode is checked, as it is for records.

**Temporary files** are created in the key directory itself, never in `baselines/` or `missing/`, and publishing is by rename, as today. A write that fails and leaves its temporary file for diagnosis, as `Store.Write` allows, therefore leaves nothing a reader of `baselines/` considers.

**Reading.** The read has its own seam, separate from the write path, and never creates a directory: an absent store or `baselines/` means no baseline. A reader of `baselines/`:
- considers only names matching `^[0-9a-f]{64}\.json$`, and ignores every other name;
- uses `Lstat`, and refuses a considered name that is not a regular file, with exit 70 naming QE17, so a link or FIFO is neither followed nor opened;
- refuses with exit 70, naming QE17, a file whose bytes do not hash to its name, a file that is not valid against `baseline.schema.json`, and one whose `subject_file_path` is not the subject's canonical path. Each means the engine's own store is corrupt;
- refuses the same way a `created_at` that is not a real UTC calendar time. The schema checks its pattern only, so `2026-99-99T99:99:99Z` passes it. A stored baseline is the engine's own output, so such a value means a corrupt store. QE4's ordering and the anchor's "one second after" therefore only ever see real times. A named baseline's `created_at` is never interpreted, since a grade only compares against it, so the schema's pattern is enough there;
- refuses the same way each defect X11 finds in a baseline, which the schema cannot express: two entries with one `check_id`; a prompt entry with no condition, `k` or `n`, an `n` of zero, or a `k` above its `n`; and prompt `n` values summing past 9007199254740991.

The tests that guard the store on a rejection (`grade_test.go`'s "store after rejection" and `prediction_scripted_test.go`'s "derivation reached store") are restated as "never writes and never creates the store", and keep failing on any write. Every literal `Dependencies` in a test gives the read seam a path under its own temporary directory, so no test reads the developer's own store. That includes `fixtureAt`, `prediction_scripted_test.go`, the parity contexts, and the `cmd/pql` literals in `pipeline_test.go` and `pr13_test.go`. A test that seeds no store asserts the path stays absent. A nil read seam is an engine fault, never a fall back to the application-support root, so a test that forgets it fails. `TestStoreFailureOutput`'s resolve row keeps failing on the write path, so it still tests E-4.

Any error resolving the root or reading the store other than "not found" exits 70 under QE17. Only "not found" means no baseline.

The corpus runner looks for the stored record only among the key directory's own `<hash>.json` files, and fails on any other file outside `baselines/` and `missing/`.

### Which baseline a grade uses (QE4)

- **A named baseline** (`--baseline <file>`) is read in place through `openInput`: a regular file only, opened non-blocking, with its size bounded. Its path and its `subject_file_path` are not compared with the subject file: `case-130` to `case-137` name `/opt/widgets/subject.json`.
- **Without one,** the engine takes, among the stored baselines, the latest `created_at`, and among equal `created_at` the greatest SHA-256 of the file's bytes.
- **The judge's input** carries the chosen baseline's `baseline` member, unchanged as a JSON value. With none, it carries `null`, as today.

**A named file the engine cannot use** (E-59) exits 2 before any check runs. A named baseline invalid against the schema names the rule its sealed invalid example names: QE2 for `baseline-QE2-01`, QS5 for `baseline-QS5-01` to `-06`, as KTD15's readers rule requires. The same holds for a defect no example shows: QS5 in the placeholder definition, QE2 in a preimage or the id scheme. Any other unusable named file names QE4. The same holds for `--retired` and `--accept`.

**Who caused X11.** QE6 gives X11 to the user for "the retired list, accepted regressions or the baseline named". The stored-baseline reader refuses, under QE17, every defect X11 checks in a baseline, as above. So X11's baseline clauses never reach the judge from the store. `precheck` attributes X11 by the input that can fire it:
- a named baseline, or an anchor with a non-empty retired list: exit 2. Accepted regressions fire X11 only on a grade request, and `pql grade` takes none;
- otherwise, such as a grade with no baseline, or a stored baseline: exit 70, the engine's.

`TestPrecheckRows`' X11 row, a grade with a null baseline, changes from 2 to 70 accordingly.

### Validating a baseline

The engine validates baselines in Go against hand-written shapes, as `internal/judge/schema.go` does for the judge's documents. No JSON Schema library is added (plan, line 124). The shapes follow `baseline.schema.json` exactly, including its conditional and `anyOf` parts and the placeholder definition it takes from `subject-file.schema.json`. `k` and `n` are read with judge-contract §3's integer spelling, so `1.0` is refused here rather than by the judge's X12.

Because the engine checks its own output with its own code, that is not KTD15's oracle. The oracle is Python's pinned `jsonschema`:
- the engine tests below that write a baseline each export the published file's bytes, named after the test, to a directory `check.sh` passes to `./internal/grade` in its own step, run with `-count=1`;
- `check.sh` validates the exported baselines against `baseline.schema.json`, paired one to one with a literal list of the tests that must write one. A missing or extra file fails, and `scripts/test_corpus_schema.py` gets a planted-defect control for each;
- the corpus step's `validate-corpus-records.py` is unchanged, since no scripted case writes a baseline;
- `case-143`'s baseline is validated inside its macOS run, by the same Python validator.

The seven sealed invalid examples are reader rows: each is refused, naming its rule. KTD15's boundary rows test every `minimum`, `maximum`, `minLength`, `maxLength` and `maxItems` in `baseline.schema.json` at the limit and one past it. Lengths count characters, as the existing readers do.

### Missing ids (QE4)

**When.** The list is written only beside a decided record, after the judge has decided and before the record, for a grade and for an anchor. For an anchor the order is the list, then steps 1 to 3 below. A pre-check rejection or a record the judge rejected (QE15) writes none. A list that cannot be written ends the run with exit 70, by E-4's reasoning, but the record is still written and no baseline is published. Nothing is written when no id is missing.

**What.** A JSON array of every id the chosen baseline holds and the new required set lacks, sorted by byte value. This includes a check outside the requested scope, though the judge sets its entry aside (B2), because QE4 lists every id "the new required set lacks". The scorecard never labels these ids "Missing", which is the judge's E1 class. It says "not in the new required set", with each cause, and names the list's path, because the list is the form `--retired` accepts. With `--json`, the path is written to standard error in one line.

**The engine retires none by itself.** Nothing reads `missing/` back.

**Each cause** is computed from the stored preimage against the subject file and this run's plan, and is the first that holds:
1. The baseline has no preimage for the id, or the preimage does not hash to it: "no preimage stored".
2. For a generated check (a probe) whose preimage `words` are not null: QP1 to QP6 place such a check on one declared command, with `words` equal to that command's. Empty `words` are the bare binary, which is always a command. Any other `words` are still declared only when the subject file declares a command with exactly those words. If not: "the command is gone".
3. For an authored check, if its runbook is no longer in the subject file: "the runbook is gone". If its step is no longer in that runbook: "the step is gone".
4. If the check's own dimension is outside the requested scope, or, for an authored check, its runbook has a step whose command is `destructive` and the scope leaves out `destructive` (QE3, QA7): "not in this scope".
5. Otherwise the check of the same identity is found: probe, `words` and `path` for a generated check; runbook, step and index for an authored one. If found, the cause lists the preimage keys whose values differ, sorted. This is not QT6's "counterpart" (`collection-contract.md`'s case-format section), which matches `probe`, `runbook`, `step`, `index`, `dimension` and `words` because it pairs twin cases. Step 5 adds `path` for a generated check, and leaves out `dimension`, and an authored check's `words`, because QE4 asks which keys changed. Each probe feeds one dimension, so leaving it out pairs no two checks.
6. If no check of the same identity is found: "no check of this kind is placed now".

An engine test pins the 29 causes of `case-137`'s list and the 2 of `case-132`'s, each computed from the cases' own files.

Steps 1, 4 and 6 name causes QE4's list does not: a missing preimage, a check out of scope, and a check no longer placed, as when a command is still declared but no longer qualifies for a probe. They are the engine's wording for inputs QE4's list does not reach. They change only what the scorecard says.

### The anchor (QE5, QE21, KTD9)

- **The replaced baseline** is QE4's latest stored baseline. `pql anchor` has no `--baseline` (GKD8).
- **`--retired <file>` and `--accept <file>`** each name a JSON array of check ids. That is the form QE4 gives the missing-id list, and GKD8 now says so. The ids go to the judge as given, and the judge's X11 rejects a retired id that is still required.
- **The pre-check** carries the baseline, the retired ids and the accepted regressions. A refusal there does not stop collection (KTD9). Only a rejection does.
- **The final judge call** carries the same three, with the evidence.

**When the judge anchors (N7),** the engine builds the new baseline:
- `baseline_version` and `spec_version` are `1.0`;
- `baseline` is the judge's `anchor.baseline`, unchanged as a JSON value;
- `rulebook_version` is the judge's;
- `preimages` holds, for each entry, the preimage whose SHA-256 is the entry's id, looked up first in the current plan and then in the replaced baseline. An id found in neither, or a preimage that does not hash to it, is an engine fault, exit 70;
- `subject_file_digest` is the SHA-256 of the subject file's bytes, and `subject_file_path` its canonical path;
- `created_at` comes from a clock in `Dependencies`, in UTC, to the second. It is the later of now and one second after the replaced baseline's `created_at`, so a later grade never prefers the older baseline, even when two anchors fall in one second or the clock steps back.

It is validated before it is written. A failure there is an engine fault, exit 70.

**The record is the commit point.** In order:
1. The baseline is written to a temporary file in the key directory and synced.
2. The record is written, as today.
3. The baseline is published into `baselines/` by a link that never replaces an existing file. When the name exists, the file there is checked with `Lstat` and its hash, and counts as published only when it is a regular file with the same bytes. The link is the point at which the baseline is in use. Then its temporary name is removed, and `baselines/` is synced.

Every sync is `os.File.Sync`, which is `F_FULLFSYNC` on darwin. Step 2 also syncs the key directory after its rename, so the record is durable before the baseline is linked.

If step 1 fails, the record is still written, no baseline is published, and the run exits 70. If step 2 fails, no baseline is published, and the run exits 70 (E-4). If the link fails, the record says anchored but the baseline is not in use, and the run exits 70, naming the unpublished file on standard error. A crash between steps 2 and 3 leaves the same state. A later grade then compares against the older baseline, never against one whose anchor left no record. If the removal or the sync fails after the link, the baseline is in use and the run exits 70, saying so.

**Every store failure after the judge** (the list, step 1, step 2 or step 3) adds its line to the scorecard's post-judge faults, masked as the others are, so the scorecard never shows `anchored (exit 0)` over an exit 70. The list's path and causes are masked before the scorecard writes them.

A fault after step 3, such as a cleanup that cannot finish (E-11) or an interrupt, still exits 70. The new baseline stays in use, and standard error says so.

**When the judge refuses (N1 to N6),** the record is stored, no baseline is written, and the run exits 5. The scorecard shows the refusal, never a green word (QE21).

### What stays the same

- A grade with no baseline at all still sends `null`, so every case off the pending list keeps its judge input. The runner gives each run a fresh home, so no case meets a stored baseline.
- The scorecard's existing comparison lines are unchanged. PR17 adds the lines for ids not in the new required set, and the list's path.

## Tests

**Linux-runnable tests** (codex writes them, the gate runs them):
- **The choice of baseline**, with fixtures where the two orders pick different winners: the latest `created_at` carries the smaller hash, and among equal `created_at` the greater hash wins.
- **The store's read:** a temporary file left in the key directory ignored; a name not matching the pattern ignored; a link, a FIFO, a renamed file, a schema-invalid file and a file for another canonical path each exiting 70; an absent store not created; a directory with the wrong mode.
- **Empty paths:** `--baseline ""`, `--retired ""` and `--accept ""` each exit 2 naming QE4. `cmd/pql` tells an empty value from an absent flag with `Flags().Changed`.
- **The named files:** a baseline read in place without its path checked, as `case-130` needs; each sealed invalid baseline example refused naming its rule; a FIFO, an absent file, a non-JSON file, and a `k` spelled `1.0`, each exiting 2; the same rows for `--retired` and `--accept`.
- **The missing-id list:** its sort, each of the six causes, `case-137`'s 29 and `case-132`'s 2, an out-of-scope id, no file when nothing is missing, none on a rejection, an anchor's list, and the `--json` line.
- **X11's attribution:** an anchor with a stored baseline and a retired id still required exits 2; a named baseline with duplicate ids exits 2; a grade with no baseline exits 70; a grade with a stored baseline and a judge stub returning X11 exits 70; an anchor with an empty retired list and only `--accept`, with a stub returning X11, exits 70.
- **The reader's X11 rows:** each baseline defect X11 names, in a stored baseline, exits 70 under QE17.
- **The anchor:**
  - the pre-check's three inputs, and the final call's;
  - a grade writes its list, then an anchor into the same store without `--retired` is refused under N5, naming the three ids. Nothing feeds the list back by itself;
  - a plain check regressed to "Failed, expected" (rulebook E3) refused under N6, then anchored with it named in `--accept`;
  - a refusal that still collects;
  - the preimage lookup by id;
  - `created_at` after a replaced baseline from the same second;
  - each write-step failure, and the crash state between steps 2 and 3;
  - a same-bytes baseline already published.
- **A real anchor without `--baseline`** carries the latest stored baseline.
- **Engine tests for the corpus's gaps** (errata E-3). They call the real `judge.Judge`, not a stub. The judge refuses every scripted anchor, so these grade a subject with the scripted source and `Scripted: false`, as PR16a's QE9 row does, and reach N2 to N7:
  - AE16: a baseline of twelve checks, a run of nine with one regressed, the three missing ids listed;
  - AE19: anchors refused when red, when not measured, and with a stale marker; anchored with a known defect, against a baseline that does not hold that check as held, so N6 cannot refuse it;
  - AE31: a baseline under an older rulebook version, all not compared, exit 4 with `re_anchor`, then the green run anchored;
  - AE33: AE17's run anchored with its three missing ids retired, from the list the grade wrote.

  AE19's accepted steering regression needs prompt checks, which collection 1.0 never generates. The judge's own tests cover it, and the pull request names it as unproved through the engine.
- **The QE4 gap's tests change with it:**
  - `TestScopeOrdering`, to the order above;
  - `TestPlanningGaps`;
  - `TestPlanningBeforeCollection`;
  - the parity row that tolerates the old line, under `necessity_test`.

**macOS tests** (the main session runs them, KTD19):
- `case-143` through PR16b's macOS mode, 25 times out of 25, each in a home of its own. It leaves the pending list, and its stored baseline's bytes are validated by the pinned Python validator inside that run.
- QE17's application-support root on darwin, as a `macos_evidence` row.

## Predicted ratchet set

`scripts/ratchet/pr17.json` adds `QE4` and `QE4.anchor` to `pr13.json`'s builds. Its prediction, `scripts/ratchet/pr17-prediction.json`, is committed. It adds exactly `case-071`, `case-130` to `case-134` and `case-137`, for 149 predicted: every scripted case. Those seven leave `pending.txt`.

Every consumer of the prediction file moves to `pr17-prediction.json`:
- `check.sh`'s regeneration, which must stay byte-identical;
- `internal/corpusrunner/prediction_test.go` and `placeholders_test.go`;
- `internal/grade/prediction_scripted_test.go`, whose phase counts change from 111 decided, 7 planning and 31 derivation to 118 decided and 31 derivation;
- `internal/decide/placeholders_test.go`;
- `internal/plan/corpus_test.go`;
- `scripts/test_predict_ratchet.py`, whose history gains phase 13.

PR16b's literal for the real cases left pending, `{case-143}`, becomes empty, and its macOS mode now requires `case-143` to pass. The pending list ends empty.

## Rules this slice moves off KTD22's list

After PR17 the list is empty (KTD22). Each move cites a proof whose first body comment line names the rule, and a mutation a named test catches.

| Rule | Proof | Mutation, and the test that fails |
|---|---|---|
| QE4 | the seven cases, and the choice, list, cause and anchor rows | earliest `created_at`, or the smaller hash: the choice rows; an unsorted list, or a present id listed: the list rows; a named baseline's path checked: `case-130`; feed `missing/` in as `--retired`: AE17's refusal row; drop the carried-over preimages: the lookup row; step 5 keyed without `words`: `case-137`'s causes |
| QT2 | `case-071` and the scripted-baseline cases | refuse before collection: `case-071`'s evidence; exit 70 on the refusal: `case-071`'s exit code |
| QE5 | the pre-check rows | drop the baseline, the retired ids or the accepted regressions from the pre-check: each row |
| QE16 | one row per exit code the table names | map the refusal to 70: the exit-5 row |
| QE1 | the stored baseline's and record's version strings, and the id scheme's constant | a wrong `baseline_version`, `spec_version` or `record_version`: the baseline and record rows; a wrong id scheme name: the preimage rows |
| QE17 | the store rows, and the darwin root | a read that creates the store; `baselines/` or `missing/` at 0755; a file at 0644; a file written under the subject's directory; a root outside application support: each row |
| QE19 | the corpus runner and the macOS mode, with the pending list empty | drop `tier` from the compared fields: the runner's comparison rows |

QE1 is mapped by its engine clauses, by the owner's ruling of 2026-11-28. Its clauses on when the version string changes, on errata and on ratification govern the specification and its owner, not the engine, and the pull request says so.

## Readings the design settled

The design's author and reviewers grepped the sealed folders and both errata for: `baseline`, `anchor`, `retired`, `accept`, `named baseline`, `unreadable`, `missing id`, `cause`, `latest`, `created_at`, `canonical path`, `required set`, `counterpart`, `QE4`, `QE5`, `QE17` and `QE21`. The one gap, an unusable named file, went to the owner as E-59. The rest are single readings:
- **The list holds out-of-scope ids.** QE4 lists every id "the new required set lacks", and QE3 and QA7 keep out-of-scope checks out of it.
- **The anchor's baseline** is QE4's latest stored one, since GKD8 gives `anchor` no `--baseline`.
- **X11 from a stored baseline's entries is the engine's,** since QE6 gives the user only "the baseline named".
- **A generated check's command** is the declared command with exactly its `words`, since QP1 to QP6 place each such check on one declared command.

## Stated limits

- **AE19's accepted steering regression** is unproved through the engine (E-3).
- **A fatal error of the Go runtime** cannot be caught and exits 2, as QE16 states. QE16's ledger row maps every exit code a run can produce, not that one.
- **A crash between the record and the baseline's publication** leaves an anchor recorded with its baseline unpublished. The next grade uses the older baseline, and nothing repairs it.
- **The scorecard names the list's path,** which is under the user's home. It is runtime output, never a tracked file.
