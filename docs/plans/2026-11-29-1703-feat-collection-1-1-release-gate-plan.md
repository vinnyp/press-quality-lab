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
- **Means:** collection specification 1.1, which replaces 1.0's fixed list of macOS versions (QH1, QH2) with the proof of confinement each grade already runs.
- **Product authority:** the owner. The decisions below were settled with the owner on 2026-11-29. The owner ratifies and seals 1.1. Phase 4 of the engine plan is not active scope; it starts after this work.
- **Open blockers:** none. Whether the policy census (VR4) runs in every grade is decided by a spike during planning, against a bar set before it runs (VR6), before 1.1's pull request merges.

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

**Deferred to Planning**

- Does the census pass VR6's bar, and what signal marks an unknown name?
- Which machine-readable channel carries VR15's report?
- How does the binary carry the list file? `go:embed` needs the file under the embedding package, and adding `embed` changes the pinned darwin dependency list (`internal/importguard/importguard_test.go:220-227`).
- What are the record, baseline, list, entry and log field shapes, and the schema for each?
- Which source paths are the manifest's tested paths?
- After 1.1 lands, does CI keep running the 1.0 corpus, and does `pql` still claim 1.0 conformance? A 1.1 engine cannot meet 1.0's real-verifier expectations on an unnamed release.
- How should the engine plan's schedule and the phase 4 dates change?
- What exactly the suite's build-environment control, pinned-toolchain source, per-binary provenance record and pre-seal run construction are (VR23, VR24, VR26, VR28). Review rounds 6 to 9 explored candidate mechanisms and their failure modes (review log rows 63 to 75 and round 9); 1.1's text must close each without weakening the obligation.
- The census's catalog and query code already exist at commit 490d650 (`spike/confinement/testdata/programs/operations.txt` and the `inventory` and `catalog` modes of `files.h`); the spike starts there.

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
