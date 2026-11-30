---
title: Collection 1.1 Release Gate - Plan
type: feat
date: 2026-11-29
topic: collection-1-1-release-gate
artifact_contract: ce-unified-plan/v1
product_contract_source: ce-brainstorm
execution: code
---

# Collection 1.1 Release Gate - Plan

Ids in this plan carry a `V` prefix (VR, VKD, VA, VF, VAE), so the repository's citation check does not read them as the requirements' R and AE numbers.

## Goal Capsule

- **Objective:** A `pql` user on any macOS release whose sandbox accepts the confinement profile gets a measured grade. A result from a release that is not currently on the named list is marked as such wherever it is stored or shown.
- **Means:** collection specification 1.1, which replaces 1.0's fixed list of macOS versions (QH1, QH2) with the proof of confinement each grade already runs (VKD1), built as one sealed change (KTD1).
- **Product authority:** the owner. The decisions below were settled with the owner on 2026-11-29. The owner ratifies and seals 1.1. Phase 4 of the engine plan is not active scope; it starts after the 27.2 promotion merges (KTD15).
- **Authority order:** 1.1's sealed text, once U4 drafts it, over this plan; this plan's Product Contract over its Planning Contract; the sealed 1.0 and judge 1.0 folders are never edited.
- **Execution profile:** three pull requests. PR1 carries all of 1.1 and seals it at its merge. PR2 records the required check's demonstration. PR3 is the first 27.2 promotion. Code goes to codex through `coding-dispatch.sh`; macOS evidence runs in the main session with the tool sandbox off.
- **Stop conditions:** stop and report to the owner when U2's census misses VR6's bar (the census then runs in the suite only, and 1.1's text says so), when a sealed clause reads two ways, when a reviewer's Blocker or Major cannot be closed without changing a requirement, or when PR3's run cannot pass without a change to 1.1's folder (VR23).
- **Who ships:** the build session opens each pull request and carries it to green and reviewed. The owner ratifies 1.1 and merges PR1, and sets the promotion check as required before PR2. PR2 and PR3 merge under the repository's merge rules once green and reviewed.
- **Open blockers:** none. Whether the census runs in every grade is decided by U2, against a bar committed before it runs (VR6), before U4's text is final.

---

## Product Contract

### Summary

Collection 1.1 lets a grade measure on any macOS release where `sandbox-exec` applies the unchanged profile and the self-test passes. The release's version decides only its standing: named or flagged. The standing is stored with every record and baseline entry and shown on the scorecard and beside `--json`. A release becomes named when anyone submits a passing run of the published confinement suite and a maintainer merges it. The named list lives outside the sealed folder and is compiled into `pql`.

### Problem Frame

Collection 1.0 grades only on macOS 27.0.1 and 27.2 (`docs/specs/conformance-collection-1.0/confinement.md` QH1). On any other release, a later 27 patch included, every check that runs the subject is not observed with `network_unverifiable`, even when confinement works on that machine. Adding a release takes a new specification version (QE1).

The repository is public, and its users will run many macOS releases. Under 1.0 almost all of them would get a grade with nothing measured. Each macOS update would also break grading until a spec version caught up. The project's maintainers cannot check many releases themselves: one machine runs one release.

The version list was a proxy for what the spike observed per version (`docs/spikes/2026-11-28-confinement.md:17`, `:149`): macOS 26.7.2 rejects the profile, so a profile belongs to the releases that know its operation names. Each grade already proves on its own machine whether the profile applies, whether the refusals its self-test programs attempt end in a kill, and whether a clean program and the read calibration behave. What a named release adds is a full run of the published suite on that version: each self-test program's necessity, every clean program, the census, the real-verifier cases, and 25 repeats of each. Neither standing witnesses the refusals that only the profile's text shows (`confinement.md:301`), or operations a later release adds (`confinement.md:300`).

### Actors

- VA1. **Grader:** a person, or an agent acting for one, who runs `pql grade` or `pql anchor` on their own Mac.
- VA2. **Contributor:** anyone who runs the published confinement suite on a release and submits the result.
- VA3. **Maintainer:** someone with merge rights on the repository, the owner included.
- VA4. **Owner:** ratifies and seals collection 1.1.

### Key Decisions

- VKD1. **The proof of confinement on the machine decides whether a grade measures. The release version decides only the standing.** Governs VR1, VR2. (session-settled: user-directed — chosen over treating an unnamed release as named, an opt-in flag, and keeping a list that is cheaper to extend: a public tool must measure on its users' releases, and a reader must still see which results rest on one machine's self-test alone.)
- VKD2. **Reach stops at releases that accept today's profile.** Older majors such as macOS 26 stay unsupported. Governs VR2, VR8. (session-settled: user-directed — chosen over separate profiles for older majors and a looser fallback profile: either would add a profile no spike has reviewed.)
- VKD3. **A flagged grade is a full grade.** It has the same verdict, exit code and anchoring as a named one. Governs VR16. (session-settled: user-directed — chosen over refusing to anchor from a flagged release and over never letting a flagged grade be green.)
- VKD4. **Anyone can promote a release. A maintainer merges after CI validates the submitted log.** Governs VR25, VR27, VR28. (session-settled: user-directed — chosen over owner-only ratification, two independent runs, and CI alone: one machine cannot check many releases, and a false promotion only removes a label, never a check.)
- VKD5. **There are two standings, named and flagged. There is no refused tier.** Governs VR9. (session-settled: user-directed — chosen over a refused tier: a release with a known hole is handled by changing the profile in a new specification version.)
- VKD6. **The first named list holds 27.2 only.** Governs VR23. (session-settled: user-directed — chosen over carrying 1.0's list: phase 3's engine never ran on 27.0.1.)
- VKD7. **The standing is stored at grade time and never worked out again.** Working it out from the version and the current list would silently turn old flagged results into named ones after a promotion. Governs VR9, VR10, VR13. (session-settled: user-approved — the bake-off's selected design, accepted with the scope on 2026-11-29.)
- VKD8. **The policy census goes in every grade only if a spike shows it is cheap and stable inside a real grade.** It is the only check proposed that covers the operations relying on `deny default` alone, which the self-test never attempts. It reports the policy's answer, not the kernel's enforcement. Governs VR4, VR5, VR6, VR7. (session-settled: user-approved — the bake-off's selected design, accepted with the scope on 2026-11-29.)
- VKD9. **Built and ratified before phase 4.** Phase 4 then grades under the specification public users will get. Governs VR36. (session-settled: user-directed — chosen over running alongside phase 4 or after it.)
- VKD10. **`--json` reports the standing beside the judge's output, never inside it.** Agents read `--json`, and judge 1.0's output schema allows no extra field. Governs VR15. (session-settled: user-approved — the document review's recommendation, accepted 2026-11-29; planning picks the channel.)
- VKD11. **A named entry matches on the macOS version, not the build or architecture.** Matching on the build would flag every security update until someone submitted another run. Governs VR20. (session-settled: user-approved — chosen over matching version, build and architecture, accepted 2026-11-29.)
- VKD12. **A false promotion is undone by an appended withdrawal entry.** The list stays append-only. A withdrawal changes the standing of later grades and is noted when an earlier stored "named" is read; it never rewrites a stored standing. Governs VR13, VR19, VR20, VR25. (session-settled: user-approved — the document review's recommendation, accepted 2026-11-29.)

- VKD13. **A named standing discloses the tested commit its promotion records; later engine changes do not re-flag a named release.** Every grade still runs its own self-test. Governs VR14, VR15. (session-settled: user-directed — chosen over re-flagging every named release whenever a tested path changes, which would turn 27.2 back to flagged after most engine fixes.)

### Requirements

**The gate**

- VR1. On any macOS release, a grade measures when, before any check runs, `sandbox-exec` applies the subject and computation profile variants and the QH9 self-test passes under both, with the census when VR6 puts it in every grade. Every other 1.0 control keeps its 1.0 outcome (QO4, QH8, QH24, QH26, QH27, QP9).
- VR2. Every required check is not observed with `network_unverifiable` (QO1, errata E-15) when `sandbox-exec` rejects either variant, confinement otherwise cannot be applied (QH6), the self-test fails or does not support the machine's architecture, or the census fails when it runs in every grade. This replaces QO1's condition "the system is not one that QH1 names"; variants rendered per invocation stay under QH6 for that invocation.
- VR3. On every release, 1.1 applies 1.0's profile text, self-test programs and control decisions unchanged. Its only addition to what a grade checks is the census (VR4).
- VR4. The census queries each operation in a catalog frozen in 1.1, under the subject and the computation profile, each with its own expected answers, one query per process. Each answer is one of a closed set decided from the raw result: allowed; refused, including a kill QH21 attributes to the confinement after a readiness marker written just before the query; unknown (VR6); error; or unreached. Each entry has, per profile, a set of accepted answers taken from the reviewed release's inventory: for an operation the profile names, the one answer the inventory records; for one it does not name, that answer or unknown.
- VR5. The census passes only when every entry's answer is in its accepted set and the unknown answers are within VR7's bound. An error or an unreached entry fails it.
- VR6. Before the census spike runs, its plan states the bar the census must meet to run in every grade: in each of 25 grades on 27.2, every entry matches its expected answer with none unknown, and the census adds no more than a stated time. The spike also shows a distinct, stable signal for a name the release does not know; without one, unknown counts as an error. The published suite runs the census whatever the spike decides (VR24).
- VR7. An unknown answer leaves that entry not evaluated; within a bound 1.1 states, unknown answers do not fail the census. The record stores the unknown names, and the scorecard of either standing and a promotion log name them.
- VR8. On a system that is not macOS, every required check is not observed with `network_unverifiable`, and the standing is flagged.

**The standing**

- VR9. Every stored record (QE17) stores the grade's standing, named or flagged, with the macOS version, build and architecture, the named list's identity (its format version and the SHA-256 of its bytes in the binary), the commit the binary was built from (the revision its build information records when that information also records an unmodified tree, and unknown otherwise) and, when named, the evidence digest and tested commit of every active promotion it matched, in list order. A version that cannot be read gives flagged.
- VR10. Every baseline entry keeps the standing, release and matched promotions of the grade that measured it, beside the judge's entry, keyed by check id. An entry takes the anchoring grade's standing only when the judge's anchor output gives its check an in-scope Held or Failed result; every other entry keeps the standing it had.
- VR11. An entry from a 1.0 baseline, read or carried forward under 1.1, is marked as made under 1.0 with its standing not recorded; the mark is not a third standing. A baseline is flagged when any entry is flagged, named when it has entries and every one is named, reads as having no entries when it has none, and otherwise reads as made under 1.0 with its standing not recorded.
- VR12. Every grade and anchor shows its own standing. A grade whose judge comparison is not "none" also shows the baseline's standing; an anchor that writes a baseline also shows that baseline's standing.
- VR13. When every promotion a stored "named" standing rests on is withdrawn in the binary's list, or missing from a list of the same format version, the scorecard and the `--json` channel say so and name those promotions. The stored standing does not change.
- VR14. 1.1 fixes the scorecard sentence for each case. On a flagged release where the gate passed, it says the result rests on this machine's self-test (with the census when it ran), names what neither standing witnesses, says to check the named list's path in the public repository and rebuild from `main` if the release has since been named, and points to the promotion guide (VR30). On a named release it says a submitted log of a full suite run on that version, which CI checked for form, backs the standing; it names each matched promotion's tested commit, in list order, beside the binary's own commit, and what neither standing witnesses, and says whether this machine's build and architecture were among those tested. When the gate failed it says confinement could not be verified, and when the run was rejected before the gate ran it says that.
- VR15. Every `--json` run reports what VR12 to VR14 show, on one channel 1.1 names normatively. 1.1 fixes where the host facts are read relative to each rejection, so every rejected run has one expected document: it carries the host facts and standing when they were read and "not determined" otherwise, and exit 64 emits it only when `--json` was parsed. Standard output stays the judge's output alone.
- VR16. The standing changes no verdict, exit code or anchoring decision, and is decided outside the code that collects evidence. Judge 1.0's input and output and the check-id scheme are unchanged.
- VR17. The next action of a check QO1 or QO3 decides names its cause, by first match: not macOS; `sandbox-exec` rejected a variant (exit 65), which naming the release cannot fix; the engine runs inside an enclosing sandbox (exit 71), addressed to the person running `pql`; `sandbox-exec` could not run, exited otherwise, or the launcher was killed before its marker; the self-test does not support this architecture; the self-test failed; the census failed; the invocation was ended by the confinement after its marker (QO3). Each cause has an action, and 1.1 rewrites QE12's `network_unverifiable` row to match.
- VR18. On a flagged release, the next action of a check ended by a confined kill (QO3) adds that the release is not named and the kill may be the release's.

**The named list and promotion**

- VR19. The named list lives outside every sealed specification folder, is only ever appended to, and has its own format version. Its entries are data: appending or withdrawing one changes no specification version. The file is created, with its format-version header and no entries, in 1.1's own pull request; a change to the list's or the log's format is a new specification version, which starts a new list file, leaves the old one readable, and states whether the old file's active promotions carry forward. Every later specification version states whether promotions recorded under an earlier version carry forward; without that statement, none do. The list file is UTF-8, one header line followed by one JSON entry per line, every line ending in a single LF. VR25 and VR28 apply from the first pull request whose base holds the list and the validator; 1.1's own pull request, which creates them, is outside them, except as VR23 states for its evidence.
- VR20. A grade is named when its `kern.osproductversion` equals, byte for byte, the release of a promotion entry that no withdrawal names, whose profile digests equal 1.1's stated digests of the subject and computation variants (as QT5 defines them, over bytes 1.1 defines exactly: the template with every slot filled by that variant's fixed block, each per-instance line kept once in its placeholder form, UTF-8 with LF line ends, with each value and a worked derivation stated), whose manifest digest equals 1.1's stated manifest digest, and whose specification version is 1.1 or one 1.1 states carries forward. A release may have several promotions; the build and architecture an entry records say what was tested and do not narrow the match.
- VR21. A promotion entry records the specification version it was made under, the release, the build and architecture tested, the tested commit, the suite manifest's digest, the profile digests, the evidence log's digest and the date. A withdrawal entry names a promotion by its evidence digest and gives a reason and the date. Every field has a closed form; the withdrawal reason, the only free text, is bounded, printable, never generated into code, and shown to graders only as quoted data.
- VR22. The released `pql` reads the named list as committed, built into the binary, and exits 70 before any check when that list cannot be parsed. It reads no network resource and no user-supplied file to decide a standing, and parses `--named-list` only to reject it with exit 2. A `scripted` build decides every standing against the corpus list (VR34), and its records carry that list's identity.
- VR23. The first named list holds one promotion of macOS 27.2. The owner ratifies 1.1 before its pull request merges; that pull request carries, as AGENTS.md's macOS evidence at its head, a full suite run on 27.2, attached and not committed, which the head's unmodified validator accepts with every refusal of VR25, VR27 and VR28 applied, the head standing in for the base. 1.1 defines how the owner builds that run so the tested commit is present and counts as on `main`; the command and result are recorded in the pull request, and the entry is not appended. It also adds 1.1's digest file, so 1.1 is sealed at the merge with an empty list and its folder is never edited afterwards. The 27.2 promotion is then the first pull request under VR25, with its own suite run at a commit on `main`. If it cannot pass without a change to 1.1's folder, 1.1 stays sealed with no 27.2 entry, and the fix is a new specification version that states how it reads 1.1 records.
- VR24. The published confinement suite is a manifest frozen in 1.1 of test ids and the paths they test. It covers each QH9 self-test program and its necessity demonstration, every clean program, the read calibration, the census under both profiles with a necessity case, and the real-verifier cases. A necessity case passes only when the granted operation is the one that fails: the census's granted entry answers allowed and every other entry matches, and in a QH9 demonstration the granted program is the one not killed. Tested paths are directory subtrees or single files: they include the suite runner, the log and entry writers, the census catalog and the module and toolchain files, and exclude the named list and its logs. 1.1 states the budget scales the suite accepts and lists every time budget the suite and engine use, each marked scaled or fixed; a scale stretches only scaled budgets, never a budget a scenario measures. Only the tested paths at the tested commit decide what the suite builds and runs, the suite's runner included: nothing in the caller's environment or working tree outside them may change a build, except the inputs 1.1 names as trusted (at least the installed toolchain that reports the pinned version, and the module and build caches), whose alteration 1.1 states the provenance check does not detect. 1.1 defines how the suite controls its build environment, and names one pinned Go toolchain in one place, which a gate check keeps equal to the toolchain `gate.sh` and CI use. Each result is passed, failed or not evaluated, and only passed in 25 of 25 runs counts; the suite's result never depends on the named list, so it runs and can pass on a release that is not yet named.
- VR25. A pull request that touches the named list or its evidence logs changes no other path against its base, and changes the list only by appending one entry after the base's last byte: a promotion with one new log, or a withdrawal with no log; no existing log is changed or removed. When one promotion merges, any other open one is checked again against the new base.
- VR26. The suite writes its log, and the entry to append, in formats with schemas in 1.1. The log records the host's version, build and architecture, the tested commit, the manifest digest, the profile digests as QT5 defines them, every manifest test's result, the budget scale used, and for every binary that ran, the runner included, the build provenance 1.1 defines: enough to show it was built from the tested paths at the tested commit, with the pinned toolchain and the suite's own settings. When the provenance does not show that, when the tested paths in the working tree (untracked and ignored files included) differ from the tested commit, or when a `go.work`, `go.work.sum` or `vendor/` exists at the module root, every result is not evaluated. Every field has a closed form, with no free text or program output, and the log has a size bound.
- VR27. A promotion's evidence counts when its tested commit is on `main` (the pull request's base or one of its ancestors) and the manifest's tested paths at the tested commit equal those at the base; a tested path absent at either fails it. 1.1 states this rule in full, and its pull request amends AGENTS.md's macOS evidence rule to point to it as the one exception to the owner-machine requirement; the other macOS evidence rules are unchanged.
- VR28. The CI check is required. Its definition and every program it runs come from the base revision, a change to them takes effect only once merged, it reads the head's list and log only as data, it runs with a read-only token and no secrets, and no check the head defines can satisfy it. If VAE21's demonstration shows the host cannot guarantee that last property, the maintainer's confirmation of the files changed (VR30) is the control, and the guide says so. It refuses a promotion whose log fails its schema, misses a manifest test or records one that did not pass 25 of 25, or holds a home path; whose log and entry disagree on host or commit; whose digests differ (log to entry, entry to 1.1's profile and manifest digests); whose log digest an earlier entry used; whose budget scale 1.1 does not accept; whose recorded build provenance does not match the tested commit, the pinned toolchain or the suite's settings; whose specification version is not the base's (the newest sealed collection specification at the base revision, in the terms VR32 defines); or that breaks VR25 or VR27. It refuses a withdrawal that names no active promotion, and the specification states that a consistently faked log cannot be told from a real run.
- VR29. A named release reaches graders when the merge reaches `main` and they rebuild `pql` (`README.md`'s install step); a withdrawal reaches them the same way. The README's install section and every user-facing text that names supported versions are updated with 1.1.
- VR30. A promotion guide for contributors gives the command, its expected duration, its prerequisites (not as root, not inside an enclosing sandbox, a volume that records read times, the pinned Go toolchain), when to raise the budget scale, the pull request's shape, and how to re-append after another promotion merges. It says what to do with a failing run (open an issue with the log; the release stays flagged), what a maintainer confirms before merging (the files changed are only the list and one new log, and a withdrawal's reason is fit to publish), and on what ground a maintainer merges a withdrawal (a log defect, or a suite failure reproduced on that release).

**The specification and its tests**

- VR31. The change is collection specification 1.1, in a new folder, reviewed by a different model, ratified and sealed by the owner when its pull request merges (VR23). 1.0's folder is untouched.
- VR32. 1.1's QE1 adds the named list's, the log's and the manifest's version strings to its other version strings, states that `record_version` and `baseline_version` change, and states which 1.0 files 1.1 reads. 1.1 removes QH1, rewrites QH2 as the profile's vocabulary limit, and rewrites each 1.0 clause that names QH1: the frozen note (`confinement.md:7`), the limit on 27.0.1 (`confinement.md:300`), QE1's note on adding a macOS version, QE12's `network_unverifiable` row, QE19's real-verifier sentence, QT3's sentence on the system version, and `CASES.md`'s notes at lines 7 and 28-29. 1.1 rewrites QE16 and QT1 for `--named-list`. 1.1 has a terms section defining sealed (a folder holding its digest file at a revision), newest (comparing major then minor as integers), gate, standing, evidence log, tested commit, named list, promotion entry, withdrawal entry, active promotion, list identity, corpus list, census, catalog, accepted answers, variant, manifest and tested paths.
- VR33. 1.1's conformance (QE19) also compares the stored record's standing, matched promotions, list identity, host facts and cause; the baseline's per-entry and overall standing; the withdrawal note; and the `--json` channel's document. The case format carries each. Real-verifier cases run in a `scripted` build with the real verifier and classify against the corpus list, so their standing, list identity and cause are fixed; their host facts are compared with the machine's own values, read independently of the engine, and the binary's commit with VR9's rule applied by the case runner to the binary's build information, and on a host where the gate fails they are not evaluated, never passed. Every 1.0 case is carried into 1.1 with its expected judge input unchanged; its host gains VR34's facts, set to a version the corpus list does not name, each variant's result from the 1.0 host's `confinement`, and census results that match every accepted answer.
- VR34. 1.1's scripted host gives raw facts: the system kind, the macOS version (or that it could not be read), build and architecture, the binary's own commit (or unknown), each variant's confinement result, and each census query's raw result. The released code classifies them, and a scripted run takes every system fact from the host file. The corpus list is a file in 1.1's sealed folder, in the named list's format, listed in its digest file. It holds two active promotions of a release X and a third that a later entry withdraws, a promotion of a release V made under another specification version, a release Z whose only promotion records profile digests that differ from 1.1's, a release W whose only promotion records another manifest digest, and a withdrawn promotion of a release Y. Z is two releases, one whose promotion's subject digest alone differs and one whose computation digest alone differs. X, Y, Z, W and V each contain a character outside `[0-9.]`, and the list does not name 27.2. For each clause of VR20, VR10's update rule, VR11's four rollup branches, VR13's note, each of VR26's provenance checks, injected through each binary's build information, VR26's working-tree and root-file checks, VR24's build-environment rule (a caller-set `GO` variable, `GOFLAGS` or `GOWORK` changes no build), VR24's pin-equality check, the budget table at the largest accepted scale, and every refusal of VR25, VR27 and VR28, a corpus case or Linux test fails when that clause alone is broken; the validator's tests run over base and head trees built in a temporary repository.
- VR35. A scripted run cannot anchor (QT2), so the anchor-time standing paths (VR10, VR11) are tested by Linux tests that drive the anchor flow with an injected standing under a list that names the stored release, and by a real-verifier anchor case on macOS whose fixture comes from those tests' output. That fixture holds in-scope and out-of-scope entries named on X; after an anchor on 27.2, flagged under the corpus list, the in-scope entries read flagged, the carried entries read named, and the baseline is flagged. A real-verifier run on 27.2 classified against the corpus list covers the real flagged path, a Linux test shows the released build's list identity equals the SHA-256 of the committed list file, and a Linux test builds the released binary from a clean and a dirty temporary repository and checks the commit each records.
- VR36. 1.1 is built and ratified before phase 4 starts.

### Key Flows

- VF1. **A grade on a flagged release**
  - **Trigger:** VA1 runs `pql grade` on macOS 27.4, which is not on the named list.
  - **Steps:** Both variants apply. The self-test (and census) passes. The grade measures. The record stores "flagged" with 27.4, its build and the list's identity. The scorecard and the `--json` channel show the standing and point to the promotion guide.
  - **Covered by:** VR1, VR9, VR12, VR14, VR15, VR16.
- VF2. **Promoting a release**
  - **Trigger:** VA2 is on 27.4 and wants it named.
  - **Steps:** VA2 follows the promotion guide and runs the published suite, which writes a log with no personal details and the entry to append. VA2 opens a pull request that changes only the list and the log. The required CI check, run from the base revision, validates the log, the entry and the tested paths. VA3 merges. Graders get the entry when they rebuild from `main`. If the suite fails, VA2 opens an issue with the log and 27.4 stays flagged.
  - **Covered by:** VR21, VR24, VR25, VR26, VR27, VR28, VR29, VR30.
- VF3. **An anchor that carries entries forward**
  - **Trigger:** VA1 anchors in a narrower scope on a named release, over a baseline anchored earlier on a flagged release.
  - **Steps:** Entries the judge gives an in-scope result take the new grade's standing. Every other entry keeps its own. The baseline is flagged, and the anchor shows it.
  - **Covered by:** VR10, VR11, VR12.

### Acceptance Examples

- VAE1. **Covers VR1, VR9, VR14.** Given macOS 27.4 accepts both variants and the self-test passes, when VA1 grades, then checks are measured, the record stores "flagged" with 27.4, and the scorecard says the result rests on this machine's self-test and points to the promotion guide.
- VAE2. **Covers VR2, VR17.** Given macOS 26.7.2 rejects the profile with exit 65, when VA1 grades, then every required check is not observed with `network_unverifiable`, the next action says the profile was rejected and that naming the release cannot fix it, and the scorecard says confinement could not be verified.
- VAE3. **Covers VR1, VR2.** Given a release that applies the subject variant and rejects the computation variant with exit 65, when VA1 grades, then every required check is not observed with `network_unverifiable`, and a Linux test with a counting launcher shows no subject or computation invocation is made.
- VAE4. **Covers VR1, VR3.** Given a grade on 27.2 whose known-fast control goes over its bound, when an invocation times out, then that check is not observed with `harness_fault` and every other check keeps its 1.0 outcome, as sealed `case-073` records.
- VAE5. **Covers VR10, VKD7.** Given a baseline anchored on release X while the list in force did not name X, when X is then named and VA1 grades on X against that baseline, then the comparison shows the baseline as flagged; and when VA1 anchors a narrower scope on X, the in-scope entries read named, the carried-forward entries keep "flagged", and the baseline is flagged.
- VAE6. **Covers VR13.** Given a baseline anchored on X while it was named through one promotion, when that promotion is withdrawn and VA1 grades against the baseline with a rebuilt `pql`, then the baseline still reads "named" and the scorecard and `--json` channel say its promotion was withdrawn.
- VAE7. **Covers VR20.** Given X is named, when VA1 grades on X with ".1" or ".0" appended, then the standing is flagged.
- VAE8. **Covers VR20, VR21.** Given X has two active promotions and a third that a later entry withdraws, when VA1 grades on X, then the standing is named and the record stores both active promotions' digests, in list order, and not the withdrawn one.
- VAE9. **Covers VR20.** Given the only promotion of Z records profile digests that differ from 1.1's, and the only promotion of W records another manifest digest, when VA1 grades on Z or on W, then the standing is flagged.
- VAE10. **Covers VR11.** Given a baseline made under 1.0, when VA1 grades under 1.1 against it, then the comparison says the baseline was made under 1.0 with its standing not recorded; and when VA1 anchors a narrower scope on X, which is named, the in-scope entries read named, each carried-forward entry keeps the 1.0 mark, and the baseline reads as made under 1.0 with its standing not recorded, never as named.
- VAE11. **Covers VR15.** Given a flagged grade run with `--json`, when an agent reads the output, then standard output is the judge's output alone and the named channel reports "flagged".
- VAE12. **Covers VR4, VR5, VR2, VR17.** Given the census runs in every grade and a release answers "allowed" for an operation the catalog expects refused, or a census query errors, when VA1 grades, then every required check is not observed with `network_unverifiable` and the next action names the census.
- VAE13. **Covers VR4, VR5.** Given every census query returns an error, or a census process is killed before its readiness marker, when the census runs, then it fails.
- VAE14. **Covers VR7.** Given the census runs in every grade, VR6's spike found a distinct unknown signal, and a release does not know one catalog name the profile does not name and answers every other entry as expected, when VA1 grades, then the census passes and the record and scorecard name the unknown operation. Without that signal, the same release fails the census.
- VAE15. **Covers VR8.** Given a Linux host, when VA1 grades, then every required check is not observed with `network_unverifiable`, the standing is flagged, and the next action says only macOS is supported.
- VAE16. **Covers VR25, VR27, VR28.** Given a pull request whose tested commit changes a self-test source file and is not on `main`, and whose head reverts that change and appends a 27.4 entry and its log, when CI runs, then the check fails.
- VAE17. **Covers VR26, VR28.** Given a genuine passing log from 27.2 attached to an entry that claims 27.4, when CI runs, then the check fails because the log's host version and the entry disagree.
- VAE18. **Covers VR27.** Given a promotion tested at commit X, when an unrelated docs commit lands on `main` and the branch is updated, then the evidence still counts; when a commit on `main` changes a tested path, it no longer does.
- VAE19. **Covers VR25, VR28.** Given a withdrawal of an active 27.4 promotion with no log, when CI runs, then the check passes; given a withdrawal naming no active promotion, it fails.
- VAE20. **Covers VR22, VR15.** Given the released `pql`, when VA1 passes `--named-list`, then the run is rejected with exit 2 and the `--json` channel carries the one document 1.1 fixes for that rejection.
- VAE21. **Covers VR28.** Given a promotion pull request with a malformed log that also changes the validator to accept everything and adds a workflow job with the required check's name that passes, when CI runs, then the required check runs the base's definition and fails, and the pull request cannot merge. A structural test of the workflow and one recorded demonstration pull request show this.
- VAE22. **Covers VR26, VR28.** Given a contributor whose working tree has an uncommitted edit, an untracked file or an ignored file under a tested path, or a `go.work` or `vendor/` at the module root, when they run the suite, then every result is not evaluated and CI refuses the log.

### Success Criteria

- On a release no one has submitted, a grader whose sandbox accepts the profile gets measured checks, not a grade of `network_unverifiable`.
- A reader of any record, baseline, scorecard or `--json` channel can tell named from flagged without consulting anything else, and can tell when a named result's promotion was later withdrawn.
- Naming a new release needs one pull request, with no specification version; a contributor's promotion survives unrelated merges to `main`.

### Scope Boundaries

**Deferred for later**

- Profiles for older majors such as macOS 26 and 15.
- Detecting at grade time operations a later macOS adds beyond the catalog.
- A refused tier for releases known to leak (VKD5).
- Signing or authenticating stored records and baselines against someone who can replace the local store.
- A tagged release process for `pql`; graders rebuild from `main` (VR29).
- Phase 4 and the findings it records.

**Outside this work**

- Any change to judge 1.0.
- A looser fallback profile for releases that reject the strict one.
- Fetching the named list at grade time.

### Dependencies / Assumptions

- The census can call `sandbox_check` from the cgo-free engine the way it already calls other libSystem functions (`internal/confine/service_darwin.go:77-82`; spike `testdata/programs/files.h:14-22` at commit 490d650). A query against a kill rule kills the querying process (spike record, line 143), which VR4's one query per process allows for. The spike's own code skipped every negative return in catalog mode (`files.h:19`), so whether an unknown name can be told from an error is unproven; VR6 makes the spike show it, and fails closed if it cannot.
- Check ids stay as they are, because QE2 leaves the specification version out of an id's preimage (`docs/specs/conformance-collection-1.0/collection-contract.md:70`). Baselines stay comparable across releases.
- A false promotion only removes a label: the self-test, and the census when included, still runs on every grader's machine (VKD3, VKD4).
- The published suite's necessity demonstration and 25-of-25 repeats make a promotion run long (the spike's took 77 to 88 minutes on a runner). That cost falls on contributors, once per promotion. A contributor whose volume does not record read times cannot promote, because the read calibration is in the manifest.
- An unreadable version giving flagged (VR9) is a change: today an unreadable sysctl exits 70 (`internal/grade/host_darwin.go:10-21`), and the record schema requires `os_version`.

### Outstanding Questions

**Deferred to implementation**

- Does the census pass VR6's bar, and what signal marks an unknown name? U2 answers it on macOS 27.2.
- What exactly the suite's build-environment control, pinned-toolchain source, per-binary provenance record and pre-seal run construction are (VR23, VR24, VR26, VR28). U3 measures the toolchain's behaviour, and U4 writes the mechanism into 1.1. Review rounds 6 to 9 explored candidate mechanisms and their failure modes (review log rows 63 to 79); 1.1's text must close each without weakening the obligation.

The other questions deferred to planning are answered in the Planning Contract: the report channel (KTD7), how the binary carries the list (KTD6), the field shapes (KTD8, U4), the tested paths (KTD12), conformance after 1.1 lands (KTD2), and the engine plan's schedule (KTD15). The census starts from the spike's catalog and query code at commit 490d650 (`spike/confinement/testdata/programs/operations.txt` and the `inventory` and `catalog` modes of `files.h`).

### Sources / Research

- `docs/specs/conformance-collection-1.0/confinement.md`: QH1, QH2 (lines 9-10), QH6, QH9, QH10 (line 35), the slot lines (lines 170-197) and the limits at lines 300-303.
- `docs/specs/conformance-collection-1.0/collection-rules.md`: QO1 and QO4 (lines 135-150).
- `docs/specs/conformance-collection-1.0/collection-contract.md`: QE1 (lines 7-17), QE12 (lines 192-196), QE19 (lines 232-239), QT1 to QT4 (lines 248-272), and QT5's profile digests (line 278).
- `docs/specs/conformance-collection-1.0/schema/record.schema.json` (the `host` object, lines 54-72) and `schema/case.schema.json` (`judge_expect` holds only the exit code and judge output).
- `docs/spikes/2026-11-28-confinement.md`: lines 17, 138, 142, 143 and 149.
- `internal/observe/derivations.go:4`, `internal/confine/source.go:11-34`, `internal/collect/discovery.go:17` and `internal/decide/level1.go:10`.
- `internal/grade/baselines.go:65-85`: how a baseline is built today, and the carry-forward VR10 governs.
- `internal/corpusrunner/real_evidence_darwin_test.go:124-128` and `internal/confine/pr16_evidence_darwin_test.go:97`: today's darwin evidence stops on an unnamed release (VR24).
- `.github/workflows/ci.yml`: CI runs on `pull_request` with read-only contents, so the validator must come from the base (VR28).
- `AGENTS.md`, the macOS evidence rule (VR27).
- The review log for this plan: `docs/agent-reviews/2026-11-29-collection-1-1-release-gate-peer-reviews.md`.

---

## Planning Contract

**Product Contract preservation:** unchanged, except that Outstanding Questions now lists only the two questions execution answers and points to the KTDs that answer the rest.

### Key Technical Decisions

- KTD1. **All of 1.1 lands in one pull request, sealed at its merge.** It carries the text, the corpus, the engine change, the suite, the validator, the workflow and the docs. One `record_version` means `pql` cannot be 1.0- and 1.1-conformant at once, and the pending-case ratchet forbids adding cases to the pending list against a base, so the engine, the corpus and the kit switch must land together. One pull request also keeps an unsealed 1.1 folder off `main`, which row 68 of the review log ruled out. Governs VR19, VR23, VR31. (session-settled: user-approved — chosen over landing the behaviour-neutral tooling and packages first: those would be separate pull requests with no reason the project accepts, and the switch would still be atomic.)
- KTD2. **After PR1, `pql` claims collection 1.1 only.** `check.sh` runs 1.1's corpus. 1.0's folder stays sealed: its digest check and `scripts/check-draft.py`'s mutation controls keep running, and its cases run only as carried into 1.1 (VR33). The README and `docs/specs/README.md` say so. (session-settled: user-approved — chosen over keeping a 1.0 mode: a 1.1 engine cannot meet 1.0's real-verifier expectations on an unnamed release.)
- KTD3. **The spikes run first, and their code never reaches `main`.** U1 commits the census bar before any census measurement, so the branch history shows the order. U2's spike-only evidence test and its switch in the control sequence, and U3's probes, live on PR1's branch and are deleted before its head. U2's census code in `internal/confine` is production code, and U8 keeps it. Each spike record cites the last commit that holds its code, which stays reachable through the pull request's ref. The 1.0 spike's code reached `main` and was removed later (#14); a squash merge of PR1 would drop it from `main`'s history anyway.
- KTD4. **The census is a hidden mode beside the self-test.** It is one more native call in `internal/confine`, made the way `service_darwin.go` makes its libSystem calls: a `cgo_import_dynamic` line, an arm64 trampoline and `serviceSyscall6`. One confined process per catalog entry writes a readiness marker, makes one `sandbox_check` query and reports the raw return. The engine classifies the raw results into VR4's closed set. The amd64 build reports the census as unsupported, the way `selftest_darwin_amd64.go` reports the self-test. The value of `SANDBOX_CHECK_NO_REPORT` comes from the SDK header that U2 reads, never from memory.
- KTD5. **The standing is computed in a new package, `internal/standing`.** It holds pure functions over the host facts, the build information, the named list's bytes and the control facts: list parsing (with `internal/strictjson`), matching (VR20), withdrawal notes (VR13), list identity, the binary's commit (VR9) and the gate cause (VR17's first match). `internal/grade` calls it after the judge returns. The import guard bars `collect`, `observe`, `confine`, `decide` and `record` from importing it (VR16).
- KTD6. **The named list is `named/list.jsonl`, compiled in with `go:embed` from `named/embed.go`.** Logs live at `named/logs/<evidence-sha256>.json` and are never embedded. A promotion pull request therefore touches one directory. Adding `embed` changes `internal/importguard/testdata/pql-darwin-deps.txt`, and PR1's macOS run is the launcher evidence that file's guard asks for. A `scripted` build embeds a byte-identical copy of 1.1's corpus list, `internal/standing/corpus/corpus-list.jsonl`, under the `scripted` tag only, and a gate test fails when the copy differs from the sealed file. Rejected: a generated Go file, because VR21 forbids generating the withdrawal reason into code; and a file read at run time, because VR22 forbids it. (session-settled: user-approved — chosen over a path under `internal/`: the list stays outside every tested path without an exclusion rule.)
- KTD7. **The `--json` report is the last line of standard error.** It is one JSON object with its own format version and a schema in 1.1's folder. Every run that parsed `--json` writes it, whatever the exit code (VR15). Earlier standard error lines stay free-form text, and an agent reads the last line. Rejected: a report-file flag, which adds a write to a path the user supplies; and a third file descriptor, which most agent harnesses do not capture. (session-settled: user-approved — chosen over those two channels.)
- KTD8. **The standings sit beside the judge's documents, never inside them.** A 1.1 record gains a top-level `standing` object. A 1.1 baseline gains a top-level `standings` map keyed by check id, beside `baseline` and `preimages`. The judge reads only `doc["baseline"]` (`internal/grade/baselines.go`), so neither reaches its input. `ParseBaseline` chooses the 1.0 or the 1.1 shape by `baseline_version`, and both stay closed shapes. U4 fixes the exact fields.
- KTD9. **The next action takes a cause.** `internal/grade` derives the cause from the controls with `standing` (KTD5) and passes it to `record.Interim`, which picks the matching action from 1.1's QE12 table. The cause type is defined in `internal/record`, and `internal/grade` maps `standing`'s cause onto it, so `record` never imports `standing`. Tests parse that table from 1.1's contract, the way `internal/record/pr13_test.go` parses 1.0's.
- KTD10. **The Go toolchain pin is `.go-version` at the module root.** `gate.sh` reads `PINNED_GO` from it. Both workflows pass it to `setup-go` as `go-version-file`. A gate test fails when any of them names a toolchain another way (VR24's pin-equality check). U3 confirms that the pinned `setup-go` (v7.1.0) reads the file. `go.mod`'s `go` line is not the pin, because the `go` command rewrites that file (row 76).
- KTD11. **The suite runner is a Go command, `cmd/pql-suite`.** It refuses to build when a `go.work`, `go.work.sum` or `vendor/` exists at the module root, or when the tested paths differ from the commit checked out (untracked and ignored files included). In those cases every result is not evaluated. Otherwise it builds every test binary itself, in an environment it constructs: a cleared environment plus an allowlist, `GOTOOLCHAIN=local`, `GOENV=off`, `GOWORK=off`, fixed `GOFLAGS`, `CGO_ENABLED=0` and fixed tags. It runs each manifest test 25 times, records each binary's build provenance, and writes the log and the entry (VR24, VR26). Every binary a manifest test runs is built by the runner, not by the test: the released and scripted `pql`, each subject form and each program a test launches. Tests receive those paths through one shared helper, and a test that would build a binary itself reports not evaluated in suite mode. The runner records each binary's provenance. U3 decides how a test binary's provenance is recorded, since `go test -c` may not stamp version-control settings. `uv`, Python and the pinned `jsonschema` that the real-verifier test uses are trusted inputs 1.1 names (VR24) and prerequisites in the guide (VR30).
- KTD12. **The tested paths are `cmd/`, `internal/`, `testdata/`, `go.mod`, `go.sum` and `.go-version`, plus single files.** The single files are `named/embed.go`, each script a manifest test runs (today `scripts/validate-engine-baselines.py` and `scripts/validate-corpus-records.py`), and 1.1's `census/catalog.json` and `suite/manifest.json`. They are never 1.1's folder as a whole, `KIT.sha256`, `named/list.jsonl` or `named/logs/`, so the seal and every list append leave the evidence standing. The suite runs before the append, so its working-tree check also requires `named/` to equal the tested commit's. Any engine change makes a pending promotion re-run; a docs-only merge does not (VAE18). (session-settled: user-approved — chosen over the packages the tests import at freeze time: a later import outside that set would change what runs without voiding the evidence.)
- KTD13. **The validator is `scripts/check-promotion.py`, standard-library Python, written independently of the Go writer.** The writer's code cannot vouch for its own output, which is the learning in `docs/solutions/best-practices/test-oracle-must-not-come-from-code-under-test.md`. It follows `scripts/check-rule-growth.py`'s pattern of reading the base with `git show`. It reads the head only as git objects. It implements a named set of JSON Schema keywords and refuses to run when a base schema uses another, as the kit's `common.py` `check_keywords` does. It parses each appended line at least as strictly as `internal/strictjson`: a duplicate key, NaN or Infinity, a lone surrogate, any line end but one LF, or invalid UTF-8 is refused, because a line the released parser rejects would stop every rebuilt `pql` (VR22) and the append-only list could not repair it. (session-settled: user-approved — chosen over a Go validator that shares the writer's parse code.)
- KTD14. **The required check is a new workflow, `promotion.yml`, on `pull_request_target`.** GitHub runs the base's definition for that trigger. The job has `contents: read` and no secrets, checks out the base, fetches the head commit as objects, and never checks out or runs head code. It runs on every pull request and passes at once when neither the list nor the logs change, so it never blocks other work. The owner marks it required after its first run, and turns on "require branches to be up to date before merging" for `main`, so a promotion is always checked against the base it merges into (VR25, VR27). Its job name is fixed in 1.1 and is the name VAE21 impersonates. Considered and close: `workflow_run` and repository rulesets. Reversing the choice is a workflow edit, and VAE21's demonstration tests the property for any of them, so no bake-off was needed.
- KTD15. **Phase 4 waits for the 27.2 promotion to merge.** PR1 changes the engine plan's schedule so it says that. A phase 4 baseline anchored before then would store "flagged" for good (VKD7). VR36 still holds: 1.1 is built and ratified first. (session-settled: user-approved — chosen over starting phase 4 when PR1 merges.)
- KTD16. **The private half carries 1.0's private cases into 1.1, with no new cases.** The private-scoring agent migrates them outside the repository, the same way U5 migrates the public cases, and reports only counts. 1.1's seal note records the private half's digest. The build session never reads it. (session-settled: user-approved — chosen over a 1.1 corpus with no private half.)
- KTD17. **The corpus is migrated by a script, and its expected values come from the sealed text.** `scripts/migrate-collection-1.1.py` writes each 1.1 case from its 1.0 case, keeps the expected judge input unchanged and adds VR34's host facts. New cases are written by hand against the corpus list. No expected value is taken from engine output, except VR35's anchor fixture, which that requirement takes from the Linux tests' output.
- KTD18. **The tooling learns the active kit from one place.** A Go constant in `internal/kitpath` and a value in `check.sh` name `docs/specs/conformance-collection-1.1`. The roughly 50 Go files that hard-code 1.0's path use the constant. `scripts/check-draft.py` keeps working because its step names stay the same, and it still runs over 1.0 as well. The rule ledger reads 1.1's clauses and derives its count from them, in place of the literal 103. The pending list and the unmapped-rules list grow at U6 and are empty again at PR1's head, so the growth checks against `main` pass and need no exception.

### High-Level Technical Design

The delivery order. Each box is a unit or a gate; PR1's box closes with the owner's ratification.

```mermaid
flowchart TB
  U1[U1 census bar committed] --> U2[U2 census prototype, 25 grades on 27.2]
  U3[U3 toolchain and provenance probes]
  U2 --> U4[U4 1.1 text and schemas]
  U3 --> U4
  U4 --> U5[U5 1.1 corpus]
  U5 --> G1{spec review: standards, staff, measurement, different model}
  G1 --> U6[U6 kit-generic tooling]
  U6 --> U7[U7 gate on proof]
  U7 --> U8[U8 census in the control sequence]
  U6 --> U9[U9 standing and named list]
  U9 --> U10[U10 host facts and scripted host]
  U10 --> U11[U11 record and baseline 1.1]
  U11 --> U12[U12 scorecard, actions, json report]
  U8 --> U13[U13 conformance runner]
  U12 --> U13
  U13 --> U14[U14 published suite]
  U14 --> U15[U15 validator and workflow]
  U15 --> U16[U16 guides and docs]
  U16 --> G2{code review gate, then the full 27.2 run at the head}
  G2 --> U17[U17 seal: owner ratifies, PR1 merges]
  U17 --> S[owner marks the promotion check required, branches up to date]
  S --> U18[U18 PR2 demonstration]
  U18 --> U19[U19 PR3 27.2 promotion]
  U19 --> P4[phase 4 may start]
```

What a grade computes, and where each fact goes. Only the judge decides a verdict. The standing is computed after the judge returns, and it reaches the stored documents and the report but never the judge's input.

```mermaid
flowchart TB
  H[host facts: version, build, arch] --> SRC[confine.NewSource on darwin, always]
  SRC --> CTL[controls: probe per variant, self-test, census, calibration]
  CTL --> COL[collect and decide: facts only]
  COL --> JIN[judge input, unchanged from 1.0]
  JIN --> J[judge 1.0]
  J --> OUT[judge output]
  H --> ST[internal/standing]
  L[named/list.jsonl, embedded] --> ST
  BI[build information] --> ST
  CTL --> ST
  ST --> REC[record 1.1: standing object]
  OUT --> REC
  ST --> BASE[baseline 1.1: standings map by check id]
  OUT --> BASE
  REC --> SC[scorecard sentences]
  REC --> JR[json report: last stderr line]
  OUT --> STDOUT[stdout: judge output alone]
```

How a stored or read standing resolves (VR10, VR11, VR13, VR20). The rules are owned by those requirements; the chart shows their order.

```mermaid
flowchart TB
  V{kern.osproductversion read?} -->|no| F[flagged]
  V -->|yes| M{an active promotion matches release, profile digests, manifest digest and spec version?}
  M -->|no| F
  M -->|yes| N[named, with every matched promotion in list order]
  E{baseline entry} -->|in-scope Held or Failed in this anchor| T[takes this grade's standing]
  E -->|otherwise| K[keeps its standing, or the 1.0 mark]
  B{baseline rollup} -->|any entry flagged| BF[flagged]
  B -->|entries, all named| BN[named]
  B -->|no entries| B0[no entries]
  B -->|otherwise| B1[made under 1.0, standing not recorded]
  R{stored named read later} -->|every matched promotion withdrawn or missing| W[note names them; stored standing unchanged]
```

A promotion, from the contributor's run to graders.

```mermaid
sequenceDiagram
  participant C as contributor
  participant S as pql-suite
  participant G as GitHub pull request
  participant W as promotion.yml from the base
  participant V as check-promotion.py from the base
  participant M as maintainer
  C->>S: run at a commit on main, clean tree, pinned Go
  S-->>C: log and entry, results passed 25 of 25
  C->>G: append one entry, add one log, nothing else
  G->>W: pull_request_target
  W->>V: base checkout, head read as git objects
  V-->>W: pass or the refusals that apply
  W-->>G: required check result
  M->>G: confirms only the list and one log changed, merges
  Note over G: graders get the entry when they rebuild from main
```

### Output Structure

```text
.go-version
.github/workflows/promotion.yml
cmd/pql-suite/
docs/promotion-guide.md
docs/spikes/<date>-census.md
docs/spikes/<date>-suite-provenance.md
docs/specs/conformance-collection-1.1/
  confinement.md, collection-rules.md, collection-contract.md, credit-and-routes.md, CASES.md
  census/catalog.json
  suite/manifest.json
  named/corpus-list.jsonl
  schema/ (record, baseline, case, named-list, promotion-log, json-report)
  cases/, subjects/, behaviour/, examples/, runner.py, common.py
  KIT.sha256
docs/specs/conformance-collection-1.1-seal.md
internal/kitpath/
internal/standing/
named/embed.go
named/list.jsonl
named/logs/
scripts/check-promotion.py
scripts/migrate-collection-1.1.py
```

### Sequencing

- U1 is committed before U2 measures anything (VR6).
- U4's text is final only after U2 and U3 report, and U5 follows U4.
- The spec review gate (G1) runs on U4 and U5 before any engine unit starts: the standards lens, the staff engineer, the measurement lens (the census and the gate are measurement-shaped) and one different-model review (VR31). Its Blockers and Majors are closed in the text before the code is written.
- Any change to 1.1's folder after G1, U11's anchor case and U16's manifest reconciliation included, gets a delta review by G1's lenses with a different-model reviewer, closed with no open Blocker or Major before U17 writes `KIT.sha256`. The manifest's test ids, budget table and digest become final at U16.
- U6 to U16 build from 1.1's text. Each change that a reviewer could read on its own gets the build-mode gate on its range before the next starts.
- The full 27.2 suite run is the last thing before the seal, after every review and the owner's reading. Any later change to a tested path means another run (AGENTS.md's macOS evidence rule).
- PR2 starts after PR1 merges and the owner marks the check required. PR3 starts after PR2 merges, from a commit on `main`.

### Evidence budget

| Run | Unit | Where | Duration | Repeats |
|---|---|---|---|---|
| census inside 25 real grades, plus the unknown-name probe | U2 | macOS 27.2, main session, tool sandbox off | about 1 hour, estimated | rerun only after a code fix, never to pick passing grades |
| toolchain stamping and environment probes | U3 | Linux, and one macOS check | minutes | once |
| suite dress rehearsal | U14 | macOS 27.2 | 80 to 90 minutes, from the spike's 77 to 88 | until it passes once |
| full suite at PR1's head (VR23) | U17 | macOS 27.2 | 80 to 90 minutes, plus the corpus's real-verifier cases | one per head that changes a tested path |
| full suite at a commit on `main` | U19 | macOS 27.2 | 80 to 90 minutes | one per re-append after a tested path changes |

A failure in any of the 25 runs fails the suite. A rerun is a whole rerun at the same commit. Plan for two to four full runs across U14, U17 and U19.

### System-Wide Impact

- **Stored data.** New records are `record_version` 1.1 and new baselines `baseline_version` 1.1. 1.0 baselines stay readable and carry the 1.0 mark (VR11). Nothing rewrites a stored file.
- **Agents.** `--json` standard output is unchanged. The report is new, on the last line of standard error (KTD7).
- **Contributors.** The suite and the promotion guide are a new public workflow. The promotion check runs on every pull request (KTD14).
- **CI and branch protection.** A new required check, which the owner sets once.
- **The import guard and the darwin dependency list** change for `embed` and for the new package's import rules.
- **The private half** is migrated outside the repository (KTD16).

### Risks

| Risk | Effect | Mitigation |
|---|---|---|
| The census is unstable or slow inside a grade | It cannot gate every grade | VR6's bar decides. The census still runs in the suite, and 1.1's text says which applies. |
| A head-defined check can satisfy the required one | A malicious promotion could merge | VAE21's demonstration (U18). If GitHub cannot prevent it, the maintainer's check of the files changed is the control, and the guide says so (VR28). |
| `go test -c` binaries carry no version-control stamp | VR26's provenance needs another source | U3 measures it before U4 writes the mechanism. |
| PR1 is very large | Review rounds are long | The spec gate runs before any code, and each build change is reviewed on its own range. |
| The full suite fails at the head | The seal waits | A rerun after a fix. Each fix that touches a tested path needs a new run. |
| The 27.2 promotion fails after the seal | 1.1 has no named release | VR23: 1.1 stays sealed, and the fix is a new specification version. |
| A log or record leaks a home path or host name | A public file carries private data | The log has closed fields only (VR26). The validator refuses a home path (VR28). `scan.sh` runs over the logs, which never quote flagged text. |

### Deferred to Follow-Up Work

- Removing 1.0-only test helpers that no 1.1 test uses, after PR1.
- A tagged release process for `pql` (Scope Boundaries).

### Considered and Not Built

- **A dry-run mode for the validator outside CI.** The temporary-repository tests (VR34) already run it on any machine. Would change if contributors report rejected logs they could not reproduce.

---

## Implementation Units

| U-ID | Title | Key files | Depends on |
|---|---|---|---|
| U1 | Census spike bar | `docs/spikes/<date>-census.md` | none |
| U2 | Census prototype and spike run | `internal/confine/census*`, spike record | U1 |
| U3 | Toolchain and provenance probes | `docs/spikes/<date>-suite-provenance.md` | none |
| U4 | Collection 1.1 text and schemas | `docs/specs/conformance-collection-1.1/*.md`, `schema/` | U2, U3 |
| U5 | Collection 1.1 corpus | `docs/specs/conformance-collection-1.1/cases/`, `scripts/migrate-collection-1.1.py` | U4 |
| U6 | Kit-generic tooling | `check.sh`, `internal/kitpath`, `internal/docrefs`, `.go-version`, `gate.sh` | U5 |
| U7 | The gate on proof | `internal/confine/source*.go`, `internal/decide/level1.go`, `internal/collect/discovery.go` | U6 |
| U8 | The census in the control sequence | `internal/confine/controls*.go`, `internal/observe/source.go` | U2, U7 |
| U9 | The standing package and the named list | `internal/standing/`, `named/` | U6 |
| U10 | Host facts, the scripted host and `--named-list` | `internal/grade/host*.go`, `internal/scripted/`, `cmd/pql/grade_*.go` | U9 |
| U11 | Record and baseline 1.1 | `internal/store/`, `internal/grade/baselines.go` | U10 |
| U12 | Scorecard, next actions and the `--json` report | `internal/scorecard/`, `internal/record/`, `internal/grade/grade.go` | U11 |
| U13 | The conformance runner for 1.1 | `internal/corpusrunner/`, `scripts/validate-*.py` | U8, U12 |
| U14 | The published suite | `cmd/pql-suite/`, darwin evidence tests | U13 |
| U15 | The promotion validator and workflow | `scripts/check-promotion.py`, `.github/workflows/promotion.yml` | U14 |
| U16 | Guides and user-facing docs | `docs/promotion-guide.md`, `README.md`, `AGENTS.md` | U15 |
| U17 | The seal | `KIT.sha256`, seal note | U16 |
| U18 | The required check's demonstration | review note | U17 |
| U19 | The 27.2 promotion | `named/list.jsonl`, `named/logs/` | U18 |

### PR1: collection 1.1

Waits on: nothing.

### U1. Census spike bar

**Goal:** Commit VR6's bar before any census measurement.

**Requirements:** VR6.

**Dependencies:** none.

**Files:** `docs/spikes/<date>-census.md` (the plan section only).

**Approach:**
1. State the bar: in each of 25 grades on 27.2, every entry under both profiles matches its expected answer with none unknown, and the census adds no more than a stated number of seconds to a grade.
2. State how a distinct, stable unknown signal is shown: a fabricated operation name, queried under both profiles, against a query made to fail on purpose (for example an invalid process id), each 25 times.
3. State the fail-closed default: without a distinct signal, unknown counts as an error.
4. Name the catalog's source: `operations.txt` and the inventory's expected-allowed set at commit 490d650.

**Test expectation:** none. This is the measurement plan; U2 runs it.

**Verification:** the bar's commit precedes every U2 commit on the branch.

### U2. Census prototype and spike run

**Goal:** Measure the census inside real grades on 27.2 and decide VR6.

**Requirements:** VR4, VR5, VR6, VR7.

**Dependencies:** U1.

**Files:**
- `internal/confine/census_darwin.go`, `internal/confine/census_darwin_arm64.s` and `internal/confine/census_darwin_amd64.go` (the native query and its unsupported twin)
- `internal/confine/census.go` (classifying the raw results)
- `internal/confine/census_test.go` (Linux: the classifier)
- a spike-only evidence test, deleted before PR1's head (KTD3)
- `docs/spikes/<date>-census.md` (the record)

**Approach:**
1. Read `SANDBOX_CHECK_NO_REPORT`, the `sandbox_check` signature and its documented return values from the SDK header on the owner's Mac, and record the path and values in the spike record.
2. Add the census mode beside `SelfTestMode` (KTD4): marker, one query, raw return and errno on standard output.
3. Wire it into the control sequence behind a spike-only switch, so a real grade runs it under both profiles.
4. Run 25 grades of the synthetic known-good subject on 27.2, timing the census alone, then run U1's unknown-name probe.
5. Record the results against U1's bar and the decision: census in every grade, or in the suite only.

**Execution note:** Run the macOS measurements in the main session with the tool sandbox off. Pair each witness with a control and assert on exact output (`docs/solutions/best-practices/clean-control-must-assert-on-output.md`).

**Patterns to follow:**
- `internal/confine/service_darwin.go` and `service_darwin_arm64.s` for the native call
- `internal/confine/selftest_darwin.go` for the hidden mode and its marker
- the spike's `files.h` catalog mode at 490d650 for the query loop, but not its skipping of negative returns

**Test scenarios:**
- A raw zero return after the marker classifies as allowed. A positive return classifies as refused. A negative return follows the unknown and error rows below.
- A kill that QH21 attributes to the confinement, after the marker, classifies as refused.
- A kill before the marker classifies as unreached.
- A negative return with the errno U2 finds for unknown names classifies as unknown. Any other negative return classifies as error.
- No marker and no kill (the process exited 0 with empty output) classifies as unreached, never allowed.

**Verification:** the spike record states the measured time per grade, the answer table under both profiles, the unknown signal or its absence, and the VR6 decision, with each log's SHA-256.

### U3. Toolchain and provenance probes

**Goal:** Learn what the toolchain records and obeys, so U4 can write the suite's build mechanism.

**Requirements:** VR23, VR24, VR26, VR28.

**Dependencies:** none.

**Files:** `docs/spikes/<date>-suite-provenance.md`.

**Approach:**
1. Record what `go build` and `go test -c` put in build information (`go version -m`) under `-buildvcs=auto` and `true`, for a clean tree, an edited tree and a tree with an untracked file.
2. Record which caller variables change a build when the runner sets `GOENV=off`, `GOTOOLCHAIN=local`, `GOWORK=off` and fixed `GOFLAGS`. Cover `GOFLAGS`, `GOWORK`, `GOEXPERIMENT`, `CGO_ENABLED`, `GOROOT`, `GOCACHE` and `GOMODCACHE`.
3. Confirm that the pinned `setup-go` reads `.go-version` (KTD10).
4. Show the pre-seal construction (VR23): a temporary repository whose base is PR1's head and whose head adds the entry and the log, with the head's validator run over it.
5. List every `go` invocation the manifest's tests make today (about 17 `exec.Command("go", …)` sites, among them `internal/formtest` and `real_evidence_darwin_test.go`), and check that `uv run` works in the cleared environment with the network off.
6. Answer each of review rows 63 to 79, in the record, with the mechanism U4 adopts.

**Test expectation:** none. This is a measurement record; U14 and U15 hold the tests.

**Verification:** every mechanism U4 writes cites a probe in this record.

### U4. Collection 1.1 text and schemas

**Goal:** Write collection 1.1 as a new folder that a no-context implementer could build from.

**Requirements:** VR1 to VR35, through the clause list VR32 gives.

**Dependencies:** U2, U3.

**Files:**
- `docs/specs/conformance-collection-1.1/` (copied from 1.0, then rewritten)
- `confinement.md`, `collection-rules.md`, `collection-contract.md`, `credit-and-routes.md`, `CASES.md`
- `census/catalog.json`, `suite/manifest.json`, `named/corpus-list.jsonl`
- `schema/record.schema.json`, `baseline.schema.json`, `case.schema.json`, `named-list.schema.json`, `promotion-log.schema.json` and `json-report.schema.json`

**Approach:**
1. Copy 1.0's folder, leaving out `KIT.sha256`.
2. Rewrite each clause VR32 lists. Add the terms section and new clauses for the gate, the census, the standing, the named list, the suite, the log and the promotion rules (VR19 to VR28), each stated in full.
3. Write the mechanisms U3 measured into the suite and provenance clauses, closing rows 63 to 79.
4. Fix the field shapes of the record's `standing`, the baseline's `standings` (KTD8), the list, the entry, the log and the report (KTD7).
5. Freeze the catalog with per-profile accepted answers (VR4), and the manifest with test ids, tested paths (KTD12) and the budget table (VR24).
6. State the profile digests with a worked derivation (VR20), the CI job's name (KTD14) and the corpus list (VR34).

**Patterns to follow:** 1.0's clause style (`- **QH9.** ...`), its schemas' closed objects, and `docs/specs/conformance-collection-1.0-seal.md` for what the seal note will need.

**Test scenarios:**
- Every schema parses, and every example under `examples/` validates against it. The kit's `runner.py` checks both.
- The stated profile digests equal a digest recomputed from the template by a test written from the clause's text, not from engine code.

**Verification:** the spec review gate (G1) closes with no open Blocker or Major, and no 1.1 clause still names QH1 except where 1.1 records its removal.

### U5. Collection 1.1 corpus

**Goal:** Carry every 1.0 case into 1.1 and add the cases 1.1's new clauses need.

**Requirements:** VR33, VR34, VR35.

**Dependencies:** U4.

**Files:**
- `scripts/migrate-collection-1.1.py` and `scripts/test_migrate_collection.py`
- `docs/specs/conformance-collection-1.1/cases/`
- `CASES.md`

**Approach:**
1. The script writes each 1.1 case from its 1.0 case (KTD17). The judge input is unchanged. The host gains VR34's facts: a version the corpus list does not name, each variant's result from the 1.0 host's `confinement`, and census results that match every accepted answer.
2. Add the new cases by hand, one per clause VR34 lists, against the corpus list's releases X, Y, Z, W and V.
3. Add the real-verifier cases VR33 names. VR35's anchor case comes from U11's Linux test output, so U11 adds it.
4. Mark `CASES.md` complete only when every listed clause has its case.

**Test scenarios:**
- Re-running the script over 1.0's cases reproduces the committed 1.1 cases byte for byte.
- A migrated case's judge input equals its 1.0 source's, compared by a test that reads both folders.
- Each new case's expected standing, list identity and cause are literals from the text, and a test breaks one rule and sees that case fail.

**Verification:** the corpus is complete, and the spec review gate covers it with U4.

### U6. Kit-generic tooling

**Goal:** Point every check at the active kit, 1.1, and keep 1.0's integrity checks.

**Requirements:** VR31, VR24 (the pin-equality check).

**Dependencies:** U5.

**Files:**
- `check.sh`, `gate.sh`, `scripts/check-draft.py`, `scripts/check-rule-growth.py`
- `internal/kitpath/kitpath.go` and the Go tests that hard-code 1.0's path
- `internal/docrefs/ledger_test.go`, `rule-ledger.json`, `rootdocs_test.go`
- `.go-version`, `.github/workflows/ci.yml`
- `internal/docrefs/pin_test.go` (new)

**Approach:**
1. Add `internal/kitpath` and switch the hard-coded paths to it (KTD18).
2. Make `check.sh`'s kit steps take the active kit, and keep a digest step for 1.0 and judge 1.0.
3. Generalise the ledger to the active kit's clauses, with the count derived from them. Map 1.1's rules.
4. Resolve root-document citations against 1.1, and against 1.0 for ids 1.1 removed.
5. Add `.go-version`, read it in `gate.sh`, and use `go-version-file` in `ci.yml` (KTD10).
6. Add every 1.1 case that does not pass yet to `internal/corpusrunner/pending.txt`, and every 1.1 rule without a mapped test to `internal/docrefs/unmapped-rules.txt`. Each later unit removes what it makes pass, and the in-gate ratchet fails when a pending case passes. `check.sh`'s growth step against `main` stays red on the branch until both lists are empty.

**Test scenarios:**
- The ledger fails when a 1.1 clause has no mapped test, and when a mapped test does not exist.
- The pin test fails when `gate.sh`, `ci.yml` or `promotion.yml` names a toolchain by literal, or when `.go-version` is missing.
- `check-draft.py`'s eight mutation controls still fail on 1.0's kit and on 1.1's.
- A citation in `AGENTS.md` to a clause neither kit defines fails `rootdocs_test.go`.

**Verification:** `./gate.sh` passes with the 1.1 kit active, and `./check.sh` runs the 1.1 kit steps and 1.0's digest check. The lists are empty again by U13 (cases) and U16 (rules).

### U7. The gate on proof

**Goal:** Measure on any macOS release whose controls pass, and fail closed on every other.

**Requirements:** VR1, VR2, VR3, VR8, VKD1, VKD2.

**Dependencies:** U6.

**Files:**
- `internal/confine/source.go`, `source_darwin.go`, `process_other.go`
- `internal/observe/source.go`, `derivations.go`
- `internal/decide/level1.go`, `internal/collect/discovery.go`
- the tests that pin the version gate: `internal/confine/pr16_gate_test.go`, `internal/observe/pr15_test.go` and the fixtures the repo research lists
- `internal/confine/gate_test.go` (new)

**Approach:**
1. On darwin, `NewSource` always reaches the builder, so the probe and controls run on every release. The refusing source stays for non-darwin hosts and a nil builder.
2. Remove `SystemNamed` from `Controls`. Level 1, discovery and `controlsPermitObservation` key on the confinement, self-test, private-copy and census facts only.
3. Probe each variant before any check: subject, subject with the read-control line, computation (VR1).
4. Non-darwin text names macOS without a version (VR8).

**Execution note:** Rewrite the gate tests to the new rule first and watch them fail against today's code.

**Test scenarios:**
- Covers VAE1. A darwin host on an unnamed release with every control passing reaches the builder and observes.
- Covers VAE3. A counting launcher that applies the subject variant and rejects the computation variant with exit 65 records no subject or computation invocation, and every required check is `network_unverifiable`.
- Covers VAE2. Exit 65 on the subject variant fails the gate before any check.
- Covers VAE15. A Linux host never reaches the builder, and every required check is `network_unverifiable`.
- A self-test that reports an unsupported architecture fails the gate.
- Covers VAE4. A known-fast overrun on 27.2 keeps `case-073`'s outcome.
- Removing the probe of the computation variant makes the VAE3 test fail.

**Verification:** no non-test code reads a version list, and every carried 1.0 case keeps its expected judge input.

### U8. The census in the control sequence

**Goal:** Run the census as 1.1 decides, and carry its facts to the record and the scripted host.

**Requirements:** VR4, VR5, VR7, VR34.

**Dependencies:** U2, U7.

**Files:**
- `internal/confine/controls.go`, `controls_darwin.go`, `source_darwin.go`, `census*.go`
- `internal/observe/source.go` (`Controls`, `ProjectControls`)
- `internal/scripted/shape.go`, `reader.go`
- `internal/confine/census_controls_test.go`, `internal/scripted/census_test.go`

**Approach:**
1. Add the census pass per profile in `RunControlSuite`, one confined process per entry, using one verified private copy per profile (`docs/solutions/test-failures/fresh-executable-per-run-stalls-parallel-sandbox-suite.md`).
2. Apply the census result in `ControlFacts.Apply`, with the unknown names kept for the record (VR7).
3. When U2 decided "suite only", the grade records the census as not run, and 1.1's text says the same.
4. The scripted host carries each query's raw result, and the released classifier decides (VR34).

**Execution note:** Run the group-kill code paths under `go test -race -count=20` (`docs/solutions/test-failures/darwin-group-kill-eperm-while-group-ends.md`).

**Test scenarios:**
- Covers VAE12. An "allowed" answer where the catalog accepts only "refused" fails the census and the gate.
- Covers VAE13. Every query erroring fails the census. A kill before the marker fails it too.
- Covers VAE14. With a distinct unknown signal, one unknown name the profile does not name passes within the bound, and the record lists it. Without the signal, the same input fails.
- Unknown answers one above the bound fail the census.
- A scripted host whose census results are missing is rejected under QT4.

**Verification:** census cases in the corpus pass, and the macOS necessity case shows the granted entry is the one that answers allowed.

### U9. The standing package and the named list

**Goal:** Decide a grade's standing, the list identity, the binary's commit and the gate cause, outside evidence collection.

**Requirements:** VR9, VR13, VR16, VR17, VR19, VR20, VR21, VR22.

**Dependencies:** U6.

**Files:**
- `internal/standing/standing.go`, `list.go`, `cause.go`, `commit.go`
- `internal/standing/*_test.go`
- `named/embed.go`, `named/list.jsonl` (its header line only)
- `internal/standing/corpus/corpus-list.jsonl` (the scripted-only copy, KTD6)
- `internal/importguard/importguard_test.go`, `testdata/pql-darwin-deps.txt`

**Approach:**
1. Parse the list with `internal/strictjson`: one header line, then one entry per line, each ending in one LF (VR19). A list that does not parse is exit 70 before any check (VR22).
2. Match on the exact version string and on the digests and specification version VR20 names. Withdrawals remove promotions.
3. Derive the binary's commit from `debug.ReadBuildInfo` (VR9).
4. Derive the cause by VR17's first match from the control facts.
5. Add the import-guard rule (KTD5) and update the darwin dependency list for `embed` (KTD6).

**Test scenarios:**
- Covers VAE7. X named, a grade on X with ".1" appended is flagged, and so is one with ".0".
- Covers VAE8. Two active promotions and a withdrawn third give named, with both active digests in list order.
- Covers VAE9. Z's subject-only and computation-only digest mismatches each give flagged. W's manifest mismatch gives flagged.
- V's promotion under another specification version gives flagged.
- An unreadable version gives flagged.
- A withdrawal naming a missing promotion leaves the list unparseable.
- A list line ending in CRLF, a missing header and a duplicate key each fail to parse.
- A withdrawal reason with a control character fails to parse, and a valid one is returned only as quoted data.
- Build information that records a modified tree gives an unknown commit.
- The cause for exit 71 precedes the cause for a failed self-test, by VR17's order.
- A Linux test shows the released binary's list identity equals the SHA-256 of `named/list.jsonl` (VR35).
- A gate test parses the committed `named/list.jsonl` with this parser and fails on any error, so the `gate` job also fails on a promotion that would stop `pql`.

**Verification:** no package among `collect`, `observe`, `confine`, `decide` and `record` imports `internal/standing`, and the import guard enforces it (KTD5).

### U10. Host facts, the scripted host and `--named-list`

**Goal:** Feed the standing its facts on real and scripted runs, and reject a user-supplied list.

**Requirements:** VR9, VR15, VR22, VR34.

**Dependencies:** U9.

**Files:**
- `internal/grade/host.go`, `host_darwin.go`, `grade.go`
- `internal/scripted/shape.go`, `reader.go`
- `cmd/pql/grade.go`, `grade_released.go`, `grade_scripted.go`
- `internal/grade/host_test.go`, `cmd/pql/named_list_test.go`

**Approach:**
1. An unreadable `kern.osproductversion` is recorded as unread, and the standing is flagged, in place of today's exit 70 (VR9).
2. A scripted run takes every system fact from the host file and classifies against the embedded corpus list copy (KTD6, VR22, VR34).
3. Both build twins parse `--named-list` only to reject it with exit 2 (VR22).
4. Fix where the host facts are read relative to each rejection, as 1.1 states (VR15).

**Test scenarios:**
- Covers VAE20. `--named-list x` exits 2 in the released build, and the `--json` report is the one 1.1 fixes for that rejection.
- A scripted host that names release X and the corpus list gives named, with the corpus list's identity in the record.
- A rejection before the host read gives "not determined" in the report.
- A usage error with `--json` parsed writes the report, and without it writes none.

**Verification:** the scripted runs' stored host comes from the host file, never from the CI machine.

### U11. Record and baseline 1.1

**Goal:** Store each grade's standing and each baseline entry's standing, and read 1.0 baselines.

**Requirements:** VR9, VR10, VR11, VR16, VR35.

**Dependencies:** U10.

**Files:**
- `internal/store/store.go`, `baseline_schema.go`, `baselines.go`
- `internal/grade/baselines.go`, `grade.go`
- `internal/store/standing_test.go`, `internal/grade/anchor_standing_test.go`
- VR35's real-verifier anchor case in `docs/specs/conformance-collection-1.1/cases/`

**Approach:**
1. `store.Record.Document()` writes `record_version` and `spec_version` 1.1 with the `standing` object (KTD8).
2. `buildBaseline` writes the `standings` map. An entry takes the anchoring grade's standing only when the judge's anchor output gives it an in-scope Held or Failed result (VR10).
3. `ParseBaseline` reads 1.0 and 1.1 shapes. A 1.0 entry carries the 1.0 mark (VR11).
4. The rollup follows VR11's four branches.

**Execution note:** Draw expected values from the sealed text and assert on raw bytes (`docs/solutions/best-practices/test-oracle-must-not-come-from-code-under-test.md`).

**Test scenarios:**
- Covers VAE5. A baseline anchored flagged on X, then X named, reads flagged in comparison. After a narrower anchor on named X, in-scope entries read named, carried entries keep flagged, and the baseline is flagged.
- Covers VAE10. A 1.0 baseline compared under 1.1 reads "made under 1.0". After a narrower anchor on named X, carried entries keep the mark, and the baseline never reads named.
- Covers VF3. A baseline with no entries reads "no entries".
- An entry the judge marks out of scope keeps its standing, and breaking that rule fails this test.
- The judge input built from a 1.1 baseline is byte-identical to one built from the same entries without `standings`.
- The VR35 fixture: Linux tests drive the anchor flow with an injected standing, and their output becomes the real-verifier anchor case this unit adds to 1.1's corpus.

**Verification:** every 1.0 baseline fixture still parses, and no stored file is rewritten on read.

### U12. Scorecard, next actions and the `--json` report

**Goal:** Show every standing a reader needs, name each gate failure's cause, and give agents the report.

**Requirements:** VR12, VR13, VR14, VR15, VR17, VR18.

**Dependencies:** U11.

**Files:**
- `internal/scorecard/scorecard.go` and its tests
- `internal/record/actions.go`, `interim.go`, `pr13_test.go`
- `internal/grade/grade.go`, `report.go` (new)
- `internal/grade/report_test.go`

**Approach:**
1. Pass 1.1's fixed sentences to `scorecard.Render` as notes, escaped and masked, the way missing-baseline notes go (VR14).
2. `Interim` takes the cause and picks 1.1's QE12 action (KTD9). A confined kill on a flagged release adds VR18's sentence.
3. Write the report as the last line of standard error on every exit path where `--json` was parsed (KTD7).

**Test scenarios:**
- Covers VAE1. A flagged grade's scorecard has the self-test sentence and points to the promotion guide.
- Covers VAE2. Exit 65 gives the "naming cannot fix" action and the "could not be verified" sentence.
- Covers VAE6. A named baseline whose promotion was withdrawn shows the withdrawal note in the scorecard and in the report.
- Covers VAE11. With `--json`, standard output is the judge's output alone, and the last stderr line validates against `json-report.schema.json` and says flagged.
- A named grade's sentence names each matched promotion's tested commit in list order, beside the binary's commit.
- `NextActions` equals the table parsed from 1.1's QE12.

**Verification:** every cause in VR17 has a scorecard case or a Linux test, and the report validates against its schema on every exit code the corpus covers.

### U13. The conformance runner for 1.1

**Goal:** Compare everything 1.1's conformance adds, on scripted and real-verifier cases.

**Requirements:** VR33, VR35.

**Dependencies:** U8, U12.

**Files:**
- `internal/corpusrunner/common_test.go`, `runner_test.go`, `real_evidence_darwin_test.go`
- `scripts/validate-corpus-records.py`, `scripts/validate-engine-baselines.py`

**Approach:**
1. Compare the stored standing, matched promotions, list identity, host facts and cause; the baseline's per-entry and overall standing; the withdrawal note; and the report (VR33).
2. Real-verifier cases compare host facts with values read independently of the engine, and apply VR9's rule to the binary's build information.
3. On a host where the gate fails, real-verifier cases are not evaluated, never passed.

**Test scenarios:**
- A case whose expected standing is changed by one byte fails the runner.
- A real-verifier case on a host whose gate fails reports not evaluated.
- The Python validators reject a record whose `standing` is missing.

**Verification:** every 1.1 case passes in CI with the pending list empty, and the real-verifier cases pass on 27.2 against the corpus list.

### U14. The published suite

**Goal:** Give contributors one command that tests a release and writes the evidence for a promotion.

**Requirements:** VR24, VR26, VR30.

**Dependencies:** U13.

**Files:**
- `cmd/pql-suite/main.go`, `build.go`, `run.go`, `log.go`
- `cmd/pql-suite/*_test.go`
- the darwin evidence tests that today stop on an unnamed release: `internal/corpusrunner/real_evidence_darwin_test.go`, `internal/confine/pr16_evidence_darwin_test.go`, `parity_smoke_darwin_test.go`

**Approach:**
1. The runner checks the tree, `named/` and the root files, constructs the build environment and builds each binary, the nested ones included, through the shared helper (KTD11).
2. It runs each manifest test 25 times, with the budget scale applied only to scaled budgets (VR24).
3. It writes the log and the entry in 1.1's formats, with closed fields and the size bound (VR26).
4. The darwin evidence tests key on the proof facts, not the version.

**Execution note:** Run the dress rehearsal on 27.2 in the main session. Build every evidence test with `-tags 'necessity_test macos_evidence'`, since the single tag skips files silently.

**Test scenarios:**
- Covers VAE22. An uncommitted edit, an untracked file or an ignored file under a tested path makes every result not evaluated. So does a root `go.work`, `go.work.sum` or `vendor/`.
- A caller-set `GOFLAGS`, `GOWORK`, `GOENV` file or other `GO` variable changes no built binary, the `pql` the tests grade with included, and no recorded provenance, compared by SHA-256.
- A test that builds a binary itself in suite mode reports not evaluated.
- An edited `named/list.jsonl` or an extra file under `named/` makes every result not evaluated.
- Each provenance check fails when the build information is altered for that check alone.
- At the largest accepted scale, every fixed budget is unchanged and every scaled budget is multiplied.
- A test passing 24 of 25 runs is failed.
- The log contains no home path, user name or host name, checked over a run with a planted one in the environment.

**Verification:** the dress rehearsal passes on 27.2 and writes a log the U15 validator accepts in the temporary-repository construction.

### U15. The promotion validator and workflow

**Goal:** Refuse every promotion VR25, VR27 and VR28 refuse, from the base's own code.

**Requirements:** VR25, VR27, VR28, VR34.

**Dependencies:** U14.

**Files:**
- `scripts/check-promotion.py`, `scripts/test_check_promotion.py`
- `.github/workflows/promotion.yml`
- `internal/docrefs/workflow_test.go` (the structural test)

**Approach:**
1. The validator reads the base's 1.1 schemas, manifest and digests, and the head's list and log as git objects (KTD13).
2. It applies VR25's path and append rules, VR27's ancestry and tested-path equality, and each refusal VR28 lists.
3. The workflow follows KTD14. It runs on every pull request and passes when neither the list nor the logs change.

**Test scenarios:**
- Covers VAE16. A tested commit off `main` whose self-test change the head reverts is refused.
- Covers VAE17. A 27.2 log attached to a 27.4 entry is refused.
- Covers VAE18. An unrelated docs commit on `main` keeps the evidence counting. A commit that changes a tested path voids it.
- Covers VAE19. A withdrawal of an active promotion with no log passes. One naming no active promotion is refused.
- A second path changed, an edited earlier log or a reused log digest is refused.
- Each refusal has one planted defect, and the test compares the whole problem list, not one message.
- An appended line with a duplicate key, a lone surrogate, a CRLF end, an extra or malformed field, or a control character in a withdrawal reason is refused, each planted alone.
- A base schema that uses a keyword outside the validator's set makes it refuse to run.
- Every fixture the validator accepts also parses with `internal/standing`'s parser.
- The structural test fails when the workflow uses `pull_request`, checks out the head, grants a write permission or references a secret.

**Verification:** all tests run over base and head trees built in a temporary repository, on Linux.

### U16. Guides and user-facing docs

**Goal:** Tell contributors how to promote, and tell users what `pql` now supports.

**Requirements:** VR27, VR29, VR30, VR36.

**Dependencies:** U15.

**Files:**
- `docs/promotion-guide.md`
- `README.md`, `AGENTS.md`, `CONCEPTS.md`, `docs/specs/README.md`
- `docs/plans/2026-11-21-engine-plan.md`
- `docs/specs/conformance-collection-1.1/suite/manifest.json`

**Approach:**
1. Write the guide to VR30's list.
2. Update the README's install section and every supported-version text (VR29).
3. Amend AGENTS.md's macOS evidence rule to point to 1.1's rule as its one exception (VR27).
4. Add the terms to CONCEPTS.md, and record 1.1 and KTD15 in the engine plan's schedule.
5. Reconcile `suite/manifest.json`, the budget table and the stated manifest digest with the final test ids and budgets, recompute the digest with U4's clause-derived test, and send the change through the delta review.

**Test expectation:** none for the documents; `internal/docrefs` checks their citations. The manifest digest is checked by U4's derivation test.

**Verification:** no user-facing text still names 27.0.1 and 27.2 as the only supported versions.

### U17. The seal

**Goal:** Seal 1.1 at PR1's merge, with the owner's ratification and a full 27.2 run at the head.

**Requirements:** VR19, VR23, VR31, KTD16.

**Dependencies:** U16.

**Files:**
- `docs/specs/conformance-collection-1.1/KIT.sha256`
- `docs/specs/conformance-collection-1.1-seal.md`
- the spike code deleted (KTD3)

**Approach:**
1. Delete the spike-only test, the spike switch and U3's probes (KTD3), and record their last commit in each spike record.
2. Write `KIT.sha256` over every file in the folder.
3. Run the full suite on 27.2 at the head. Run the head's validator over the temporary repository VR23 describes. Attach the log to the pull request, and state the commit, macOS version, build, command, result and the log's SHA-256.
4. Record the private half's digest from the private-scoring agent (KTD16).
5. The owner ratifies and merges.

**Test expectation:** none. The kit digest check and the suite run are the proof.

**Verification:** `shasum -a 256 -c KIT.sha256` passes in the folder, and the attached log's tested commit is the pull request's head, or every later commit leaves the tested paths unchanged (AGENTS.md's macOS evidence rule).

### PR2: the required check's demonstration

Waits on: PR1, needed before this group can start: the demonstration needs `promotion.yml` live on `main` and marked required. Separate pull request: it can only run once PR1's workflow is deployed on the default branch.

### U18. The required check's demonstration

**Goal:** Show whether a head-defined check can satisfy the required one (VAE21).

**Requirements:** VR28.

**Dependencies:** U17.

**Files:**
- a demonstration pull request, closed unmerged
- `docs/agent-reviews/<date>-collection-1-1-required-check-demonstration.md`
- `docs/promotion-guide.md`, only when the property does not hold

**Approach:**
1. Open a pull request with a malformed log, a validator that accepts everything and a job with the required check's name that passes.
2. Record whether the required check ran the base's definition, failed, and blocked the merge.
3. Record that a promotion whose check ran against an older base cannot merge until the branch is updated and the check runs again.
4. If GitHub let the head's job satisfy the check, update the guide to say the maintainer's check of the files changed is the control (VR28).

**Test expectation:** none. The demonstration is the test.

**Verification:** the record links the closed pull request and its check runs.

### PR3: the 27.2 promotion

Waits on: PR1, needed before this group can start: the suite runs at a commit on `main`. PR2, merge order only. Separate pull request: VR25 requires a pull request that touches the named list to change no other path.

### U19. The 27.2 promotion

**Goal:** Name macOS 27.2.

**Requirements:** VR23, VR25, VKD6.

**Dependencies:** U18.

**Files:** `named/list.jsonl` (one appended entry), `named/logs/<evidence-sha256>.json`.

**Approach:**
1. Run the suite on 27.2 at a commit on `main`, as the guide says.
2. Append the entry and add the log, and nothing else.
3. If it cannot pass without a change to 1.1's folder, stop: 1.1 stays sealed with no entry, and the owner decides on a new version (VR23).

**Test expectation:** none. The promotion check is the test.

**Verification:** the promotion check passes, and a grade on 27.2 built from the merge reads named.

---

## Verification Contract

| Gate | What it proves |
|---|---|
| `./gate.sh` | build, lints and every Linux test under each tag set, the darwin evidence compile, the import guard and dependency lists, the pin check |
| `./check.sh` | the gate, the binary, 1.1's kit, 1.0's and judge 1.0's digests, the 1.1 corpus with the pending list empty, the ledger and the growth checks |
| `./scan.sh` with `SCAN_COMMITS=base..head` | no home path, email or secret in the diff, the commit messages or an attached log |
| `promotion.yml` | from PR1's merge on, every pull request; promotions validated from the base |
| mutation evidence | each new rule test fails when its rule is broken, recorded in the review log (`CODING_STANDARDS.md`, Tests) |
| macOS 27.2 runs | U2's measurement, U14's dress rehearsal, U17's full suite at the head and U19's run, each stated as AGENTS.md requires |
| the peer-review gate | G1 on the text and the corpus (standards, staff, measurement, different model); a delta review of every later change to 1.1's folder; build mode on each code range (code, test, security for the workflow and validator) |
| the document review and one different-model review of this plan | before U1 starts (`AGENTS.md`, Review) |
| private scoring | KTD16's migrated private half scored against PR1's head before the seal, counts only |

---

## Definition of Done

- Collection 1.1 is sealed: its folder holds `KIT.sha256`, its seal note records the ratification, the private half's digest and the 27.2 run, and the folder is never edited afterwards.
- Every 1.1 case passes in CI with the pending list and the unmapped-rules list empty, and the real-verifier cases pass on 27.2.
- A grade on a release no one has submitted measures when its controls pass, and its record, scorecard and report say flagged.
- The promotion check is required, its demonstration is recorded, and macOS 27.2 is named on `main`.
- The engine plan records 1.1 as done and phase 4 as next.
- Every pull request passed its review gate with no open Blocker or Major and states its macOS evidence.
- The spike code is gone from the tree, and no abandoned helper or scratch file remains in any diff.

---

## Open Questions

**Gates on merging**

- PR1 merges only after the owner ratifies 1.1 (VR23) and the private scoring has run on its head (KTD16).
- PR2 starts only after the owner marks `promotion` as a required check and turns on "require branches to be up to date" for `main` (KTD14).

**Deferred to implementation**

- The census's VR6 outcome and unknown signal (U2).
- How a test binary's provenance is recorded (U3).
- Whether Cobra has bound `--json` when it rejects a usage error, and so whether exit 64 can write the report (U10).

---

## Deferred / Open Questions

These are review items left for the author. They do not block implementation.

### From 2026-11-29 review

- **The fallback control may let a malformed list merge** — Planning Contract, the required check's fallback, and the demonstration unit (P1, security-lens via a cross-model reviewer, confidence 75)

  If the demonstration shows that a check defined in the pull request can satisfy the required one, the fallback asks the maintainer to confirm only which files changed. That does not show the base's validator accepted their contents. A malformed list could then merge and make every rebuilt `pql` exit before any check. Changing the fallback changes VR28 and VR30, which are product rules.

  Change: if the demonstration shows impersonation is possible, require the maintainer to run the base revision's validator against the exact pull request head and the current base, and to record both commit ids and the result before merging.

- **The suite unit's verification needs the validator, which comes after it** — the published suite and the promotion validator units (P2, whole-document cross-model reviewer, confidence 100)

  The suite unit is done only when the validator accepts its rehearsal log, but the validator unit depends on the suite unit, so the suite unit's completion check cannot be met in order.

  Change: verify the dress rehearsal and its log format in the suite unit, and move "the validator accepts that log" into the validator unit's verification.
