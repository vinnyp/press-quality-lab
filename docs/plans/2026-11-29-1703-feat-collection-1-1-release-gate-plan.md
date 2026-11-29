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
- **Open blockers:** none. Whether the policy census (VR4) is included in every grade is decided by a spike during planning, against a bar set before it runs (VR5), before 1.1 is sealed.

---

## Product Contract

### Summary

Collection 1.1 lets a grade measure on any macOS release where `sandbox-exec` applies the unchanged profile and the self-test passes. The release's version decides only its standing: named or flagged. The standing is stored with every record and baseline entry and shown on the scorecard and beside `--json`. A release becomes named when anyone submits a passing run of the published confinement suite and a maintainer merges it. The named list lives outside the sealed folder and is compiled into `pql`.

### Problem Frame

Collection 1.0 grades only on macOS 27.0.1 and 27.2 (`docs/specs/conformance-collection-1.0/confinement.md` QH1). On any other release, a later 27 patch included, every check that runs the subject is not observed with `network_unverifiable`, even when confinement works on that machine. Adding a release takes a new specification version (QE1).

The repository is public, and its users will run many macOS releases. Under 1.0 almost all of them would get a grade with nothing measured. Each macOS update would also break grading until a spec version caught up. The project's maintainers cannot check many releases themselves: one machine runs one release.

The version list was a proxy for what the spike observed per version (`docs/spikes/2026-11-28-confinement.md:17`, `:149`): macOS 26.7.2 rejects the profile, so a profile belongs to the releases that know its operation names. Each grade already proves on its own machine whether the profile applies and whether the refusals its self-test programs attempt end in a kill. What a named release adds is a full run of the published suite on that version: each self-test program's necessity, the clean programs, the read calibration, the census and the real-verifier cases. Neither standing witnesses the refusals that only the profile's text shows (`confinement.md:301`), or operations a later release adds (`confinement.md:300`).

### Actors

- VA1. **Grader:** a person, or an agent acting for one, who runs `pql grade` or `pql anchor` on their own Mac.
- VA2. **Contributor:** anyone who runs the published confinement suite on a release and submits the result.
- VA3. **Maintainer:** someone with merge rights on the repository, the owner included.
- VA4. **Owner:** ratifies and seals collection 1.1.

### Key Decisions

- VKD1. **The proof of confinement on the machine decides whether a grade measures. The release version decides only the standing.** Governs VR1, VR2. (session-settled: user-directed — chosen over treating an unnamed release as named, an opt-in flag, and keeping a list that is cheaper to extend: a public tool must measure on its users' releases, and a reader must still see which results rest on one machine's self-test alone.)
- VKD2. **Reach stops at releases that accept today's profile.** Older majors such as macOS 26 stay unsupported. Governs VR2, VR7. (session-settled: user-directed — chosen over separate profiles for older majors and a looser fallback profile: either would add a profile no spike has reviewed.)
- VKD3. **A flagged grade is a full grade.** It has the same verdict, exit code and anchoring as a named one. Governs VR15. (session-settled: user-directed — chosen over refusing to anchor from a flagged release and over never letting a flagged grade be green.)
- VKD4. **Anyone can promote a release. A maintainer merges after CI validates the submitted log.** Governs VR24, VR26, VR27. (session-settled: user-directed — chosen over owner-only ratification, two independent runs, and CI alone: one machine cannot check many releases, and a false promotion only removes a label, never a check.)
- VKD5. **There are two standings, named and flagged. There is no refused tier.** Governs VR8. (session-settled: user-directed — chosen over a refused tier: a release with a known hole is handled by changing the profile in a new specification version.)
- VKD6. **The first named list holds 27.2 only.** Governs VR22. (session-settled: user-directed — chosen over carrying 1.0's list: phase 3's engine never ran on 27.0.1.)
- VKD7. **The standing is stored at grade time and never worked out again.** Working it out from the version and the current list would silently turn old flagged results into named ones after a promotion. Governs VR8, VR9, VR12. (session-settled: user-approved — the bake-off's selected design, accepted with the scope on 2026-11-29.)
- VKD8. **The policy census goes in every grade only if a spike shows it is cheap and stable inside a real grade.** It is the only check proposed that covers the operations relying on `deny default` alone, which the self-test never attempts. It reports the policy's answer, not the kernel's enforcement. Governs VR4, VR5. (session-settled: user-approved — the bake-off's selected design, accepted with the scope on 2026-11-29.)
- VKD9. **Built and ratified before phase 4.** Phase 4 then grades under the specification public users will get. Governs VR34. (session-settled: user-directed — chosen over running alongside phase 4 or after it.)
- VKD10. **`--json` reports the standing beside the judge's output, never inside it.** Agents read `--json`, and judge 1.0's output schema allows no extra field. Governs VR14. (session-settled: user-approved — the document review's recommendation, accepted 2026-11-29; planning picks the channel.)
- VKD11. **A named entry matches on the macOS version, not the build or architecture.** Matching on the build would flag every security update until someone submitted another run. Governs VR19. (session-settled: user-approved — chosen over matching version, build and architecture, accepted 2026-11-29.)
- VKD12. **A false promotion is undone by an appended withdrawal entry.** The list stays append-only. A withdrawal changes the standing of later grades and is noted when an earlier stored "named" is read; it never rewrites a stored standing. Governs VR12, VR18, VR19, VR24. (session-settled: user-approved — the document review's recommendation, accepted 2026-11-29.)

### Requirements

**The gate**

- VR1. On any macOS release, a grade measures when, before any check runs, `sandbox-exec` applies the subject and computation profile variants and the QH9 self-test passes under both, with the census when VR5 puts it in every grade. Every other 1.0 control keeps its 1.0 outcome (QO4, QH8, QH24, QH26, QH27, QP9).
- VR2. Every required check is not observed with `network_unverifiable` (QO1, errata E-15) when `sandbox-exec` rejects either variant, confinement otherwise cannot be applied (QH6), the self-test fails, or the census fails when it runs in every grade. This replaces QO1's condition "the system is not one that QH1 names"; variants rendered per invocation stay under QH6 for that invocation.
- VR3. On every release, 1.1 applies 1.0's profile text, self-test programs and control decisions unchanged. Its only addition to what a grade checks is the census (VR4).
- VR4. The census queries each operation in a catalog frozen in 1.1, under the subject and the computation profile, each with its own expected answers, one query per process so a kill counts as that operation's refusal. It passes only when every catalog entry gets a definite answer and no operation the catalog expects refused answers "allowed"; a query error or an unreached entry fails it.
- VR5. Before the census spike runs, its plan states the bar the census must meet to run in every grade: at least identical answers in 25 of 25 grades on 27.2, and a stated limit on the time it adds to a grade. The published suite runs the census whatever the spike decides (VR23).
- VR6. A catalog name the release reports as unknown does not fail the census. The record stores those names, and the flagged scorecard and a promotion log name them.
- VR7. On a system that is not macOS, every required check is not observed with `network_unverifiable`, and the standing is flagged.

**The standing**

- VR8. Every stored record (QE17) stores the grade's standing, named or flagged, with the macOS version, build and architecture, the named list's identity (the SHA-256 of the list's bytes in the binary) and, when named, the evidence digest of the promotion it matched. A version that cannot be read gives flagged.
- VR9. Every baseline entry keeps the standing, release and matched promotion of the grade that measured it, beside the judge's entry, keyed by check id. An entry takes the anchoring grade's standing only when the judge's anchor output gives its check an in-scope Held or Failed result; every other entry keeps the standing it had.
- VR10. An entry from a 1.0 baseline, read or carried forward under 1.1, is marked as made under 1.0 with its standing not recorded; the mark is not a third standing. A baseline is flagged when any entry is flagged, named when it has entries and every one is named, and otherwise reads as made under 1.0 with its standing not recorded.
- VR11. Every grade and anchor shows its own standing. A grade whose judge comparison is not "none" also shows the baseline's standing; an anchor that writes a baseline also shows that baseline's standing.
- VR12. When a stored "named" standing rests on a promotion the binary's list has withdrawn, the scorecard and the `--json` channel say so. The stored standing does not change.
- VR13. 1.1 fixes the scorecard sentence for each standing. When the gate passed on a flagged release, it says the result rests on this machine's self-test (with the census when it ran), names what neither standing witnesses, and points to how to promote the release; on a named release it says a full suite run on that version backs the standing, and whether this machine's build was among those tested. When the gate failed, it says confinement could not be verified.
- VR14. Every `--json` run reports what VR11 to VR13 show, on one channel 1.1 names normatively, including on a run rejected before collection. Standard output stays the judge's output alone.
- VR15. The standing changes no verdict, exit code or anchoring decision. Judge 1.0's input and output and the check-id scheme are unchanged.
- VR16. The next action of a check not observed with `network_unverifiable` names its cause, by first match: not macOS; `sandbox-exec` rejected a variant (exit 65), which naming the release cannot fix; the engine runs inside an enclosing sandbox (exit 71), addressed to the person running `pql`; `sandbox-exec` could not run, exited otherwise, or the launcher was killed before its marker; the self-test does not support this architecture; the self-test failed; the census failed. Each cause has an action.
- VR17. On a flagged release, the next action of a check ended by a confined kill (QO3) adds that the release is not named and the kill may be the release's.

**The named list and promotion**

- VR18. The named list lives outside every sealed specification folder, is only ever appended to, and has its own format version. Its entries are data: appending or withdrawing one changes no specification version.
- VR19. A grade is named when its `kern.osproductversion` equals, byte for byte, the release of a promotion entry whose profile digests equal the variants this binary renders, and no withdrawal names that entry. A release may have several promotions; the builds and architecture an entry records say what was tested and do not narrow the match.
- VR20. A promotion entry records the release, the builds and architecture tested, the tested commit, the suite manifest's digest, the profile digests, the evidence log's digest and the date. A withdrawal entry names a promotion by its evidence digest and gives a reason and the date. Every field has a closed form, and free text is bounded and never generated into code.
- VR21. The released `pql` reads the named list as committed, built into the binary. It reads no network resource and no user-supplied file to decide a standing, and refuses any option that would substitute one; only a `scripted` build carries the corpus list (VR32).
- VR22. The first named list holds one promotion of macOS 27.2. Its evidence is a run of the published suite on 27.2 after the suite and census exist and before 1.1 is sealed, and it passes the same CI check as every promotion.
- VR23. The published confinement suite is a manifest of test ids frozen in 1.1: each QH9 self-test program and its necessity demonstration, the clean programs, the read calibration, the census under both profiles, and the real-verifier cases, each passing 25 of 25. Its result never depends on the named list, so it runs and can pass on a release that is not yet named.
- VR24. Any pull request that touches the named list or its evidence logs must append exactly one entry: a promotion with its log, or a withdrawal with no log. CI checks the append against the base's bytes, and anything else fails.
- VR25. The suite writes its log in a format with a schema in 1.1. The log records the host's version, build and architecture, the tested commit, the manifest digest, the rendered profile digests and every manifest test's result, and holds no home path, user name or host name by construction.
- VR26. A promotion's evidence counts when its tested commit is an ancestor of the pull request's head and every later commit leaves the manifest's tested paths unchanged. AGENTS.md's macOS evidence rule allows a contributor's run for a promotion on these terms; its other macOS evidence rules are unchanged.
- VR27. The CI check is required, and refuses a promotion whose log fails its schema, misses or fails a manifest test, or names a home path, user or host; whose log and entry disagree on host or commit; whose digests differ (log to entry, entry to the head's rendered profiles, manifest to 1.1's); whose log digest an earlier entry used; or that breaks VR24 or VR26. It refuses a withdrawal that names no active promotion. The specification states that a consistently faked log cannot be told from a real run.
- VR28. A named release reaches graders when the merge reaches `main` and they rebuild `pql` (`README.md`'s install step). The README's install section and every user-facing text that names supported versions are updated with 1.1.

**The specification and its tests**

- VR29. The change is collection specification 1.1, in a new folder, reviewed by a different model, ratified and sealed by the owner. 1.0's folder is untouched.
- VR30. 1.1's QE1 adds the named list's format version to its other version strings, states that `record_version` and `baseline_version` change, and states which 1.0 files 1.1 reads.
- VR31. 1.1's conformance (QE19) also compares the stored record's standing, list identity and host facts, and the next action's cause; the case format carries the expected standing and cause.
- VR32. 1.1's scripted host gives raw facts: the macOS version, build and architecture, each variant's confinement result, and the census's answer per operation. The released code classifies and compares them, and sealed cases classify against a fixed corpus list carried only in the `scripted` build, so they still pass as the real list grows.
- VR33. A scripted run cannot anchor (QT2), so the anchor-time standing paths (VR9, VR10) are tested by Linux tests that drive the anchor flow with an injected standing and by a real-verifier anchor case on macOS over a flagged baseline whose fixture comes from the Linux tests' output. A macOS run of a test build whose list leaves out 27.2 covers the real flagged path.
- VR34. 1.1 is built and ratified before phase 4 starts.

### Key Flows

- VF1. **A grade on a flagged release**
  - **Trigger:** VA1 runs `pql grade` on macOS 27.4, which is not on the named list.
  - **Steps:** Both variants apply. The self-test (and census) passes. The grade measures. The record stores "flagged" with 27.4, its build and the list's identity. The scorecard and the `--json` channel show the standing and how to promote 27.4.
  - **Covered by:** VR1, VR8, VR11, VR13, VR14, VR15.
- VF2. **Promoting a release**
  - **Trigger:** VA2 is on 27.4 and wants it named.
  - **Steps:** VA2 runs the published suite, which writes a log with no personal details. VA2 opens a pull request that appends a 27.4 entry and its log. The required CI check validates the log, the entry and the tested paths. VA3 merges. Graders get the entry when they rebuild from `main`.
  - **Covered by:** VR20, VR23, VR24, VR25, VR26, VR27, VR28.
- VF3. **An anchor that carries entries forward**
  - **Trigger:** VA1 anchors in a narrower scope on a named release, over a baseline anchored earlier on a flagged release.
  - **Steps:** Entries the judge gives an in-scope result take the new grade's standing. Every other entry keeps its own. The baseline is flagged, and the anchor shows it.
  - **Covered by:** VR9, VR10, VR11.

### Acceptance Examples

- VAE1. **Covers VR1, VR8, VR13.** Given macOS 27.4 accepts both variants and the self-test passes, when VA1 grades, then checks are measured, the record stores "flagged" with 27.4, and the scorecard says the result rests on this machine's self-test and how to promote 27.4.
- VAE2. **Covers VR2, VR16.** Given macOS 26.7.2 rejects the profile with exit 65, when VA1 grades, then every required check is not observed with `network_unverifiable`, the next action says the profile was rejected and that naming the release cannot fix it, and the scorecard says confinement could not be verified.
- VAE3. **Covers VR1, VR2.** Given a release that applies the subject variant and rejects the computation variant with exit 65, when VA1 grades, then the grade measures nothing and no check is measured before the failure is known.
- VAE4. **Covers VR1, VR3.** Given a grade on 27.2 whose known-fast control goes over its bound, when an invocation times out, then that check is not observed with `harness_fault` and every other check keeps its 1.0 outcome, as sealed `case-073` records.
- VAE5. **Covers VR9, VKD7.** Given a baseline anchored on 27.4 while it was flagged, when 27.4 is promoted and VA1 grades on 27.4 against that baseline, then the comparison shows the baseline as flagged; and when VA1 anchors a narrower scope on 27.4, the carried-forward entries keep "flagged" and the baseline is flagged.
- VAE6. **Covers VR12.** Given a baseline anchored on 27.4 while it was named, when that promotion is withdrawn and VA1 grades against the baseline with a rebuilt `pql`, then the baseline still reads "named" and the scorecard and `--json` channel say its promotion was withdrawn.
- VAE7. **Covers VR19.** Given 27.2 is named, when VA1 grades on 27.2.1, then the standing is flagged.
- VAE8. **Covers VR19, VR20.** Given a promotion entry for 27.4 and a later withdrawal of it, when VA1 grades on 27.4, then the record stores "flagged".
- VAE9. **Covers VR10.** Given a baseline made under 1.0, when VA1 grades under 1.1 against it, then the comparison says the baseline was made under 1.0 with its standing not recorded; and when VA1 anchors a narrower scope on 27.2, each carried-forward entry keeps the 1.0 mark and the baseline never reads as named.
- VAE10. **Covers VR14.** Given a flagged grade run with `--json`, when an agent reads the output, then standard output is the judge's output alone and the named channel reports "flagged".
- VAE11. **Covers VR4, VR2, VR16.** Given the census runs in every grade and a release answers "allowed" for an operation the catalog expects refused, or a census query errors, when VA1 grades, then every required check is not observed with `network_unverifiable` and the next action names the census.
- VAE12. **Covers VR6.** Given a release that does not know one catalog name and answers every other entry as expected, when VA1 grades, then the census passes and the record and flagged scorecard name the unknown operation.
- VAE13. **Covers VR7.** Given a Linux host, when VA1 grades, then every required check is not observed with `network_unverifiable`, the standing is flagged, and the next action says only macOS is supported.
- VAE14. **Covers VR24, VR27.** Given a pull request that appends a 27.4 entry and also changes a confinement source file, when CI runs, then the check fails.
- VAE15. **Covers VR25, VR27.** Given a genuine passing log from 27.2 attached to an entry that claims 27.4, when CI runs, then the check fails because the log's host version and the entry disagree.
- VAE16. **Covers VR26.** Given a promotion tested at commit X, when an unrelated docs commit lands on `main` and the branch is updated, then the evidence still counts; when a commit changes a tested path, it no longer does.
- VAE17. **Covers VR24, VR27.** Given a withdrawal of an active 27.4 promotion with no log, when CI runs, then the check passes; given a withdrawal naming no active promotion, it fails.
- VAE18. **Covers VR21.** Given the released `pql`, when VA1 passes an option that names another list, then the run is rejected with exit 2.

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
- A tagged release process for `pql`; graders rebuild from `main` (VR28).
- Phase 4 and the findings it records.

**Outside this work**

- Any change to judge 1.0.
- A looser fallback profile for releases that reject the strict one.
- Fetching the named list at grade time.

### Dependencies / Assumptions

- The census can call `sandbox_check` from the cgo-free engine the way it already calls other libSystem functions (`internal/confine/service_darwin.go:77-82`; spike `testdata/programs/files.h:14-22` at commit 490d650). A query against a kill rule kills the querying process (spike record, line 143), which VR4's one query per process allows for. Cost and stability inside a grade are what VR5's spike measures.
- Check ids stay as they are, because QE2 leaves the specification version out of an id's preimage (`docs/specs/conformance-collection-1.0/collection-contract.md:70`). Baselines stay comparable across releases.
- A false promotion only removes a label: the self-test, and the census when included, still runs on every grader's machine (VKD3, VKD4).
- The published suite's necessity demonstration and 25-of-25 repeats make a promotion run long (the spike's took 77 to 88 minutes on a runner). That cost falls on contributors, once per promotion.

### Outstanding Questions

**Deferred to Planning**

- Does the census pass VR5's bar?
- Which machine-readable channel carries VR14's report?
- How does the binary carry the list file? `go:embed` needs the file under the embedding package, and adding `embed` changes the pinned darwin dependency list (`internal/importguard/importguard_test.go:220-227`).
- What are the record, baseline, list and log field shapes, and the schema for each?
- Which source paths are the manifest's tested paths?
- After 1.1 lands, does CI keep running the 1.0 corpus, and does `pql` still claim 1.0 conformance?
- How should the engine plan's schedule and the phase 4 dates change?
- The census's catalog and query code already exist at commit 490d650 (`spike/confinement/testdata/programs/operations.txt` and the `inventory` and `catalog` modes of `files.h`); the spike starts there.

### Sources / Research

- `docs/specs/conformance-collection-1.0/confinement.md`: QH1, QH2 (lines 9-10), QH6, QH9, QH10 (line 35) and the limits at lines 300-303.
- `docs/specs/conformance-collection-1.0/collection-rules.md`: QO1 and QO4 (lines 135-150).
- `docs/specs/conformance-collection-1.0/collection-contract.md`: QE1 (lines 7-17), QE12 (line 196), QE19 (lines 232-239), QT1 to QT4 (lines 248-272).
- `docs/specs/conformance-collection-1.0/schema/record.schema.json` (the `host` object, lines 54-72) and `schema/case.schema.json` (`judge_expect` holds only the exit code and judge output).
- `docs/spikes/2026-11-28-confinement.md`: lines 17, 138, 142, 143 and 149.
- `internal/observe/derivations.go:4`, `internal/confine/source.go:11-34`, `internal/collect/discovery.go:17` and `internal/decide/level1.go:10`.
- `internal/grade/baselines.go:65-85`: how a baseline is built today, and the carry-forward VR9 governs.
- `internal/corpusrunner/real_evidence_darwin_test.go:124-128` and `internal/confine/pr16_evidence_darwin_test.go:97`: today's darwin evidence stops on an unnamed release (VR23).
- `AGENTS.md`, the macOS evidence rule (VR26).
- The review log for this plan: `docs/agent-reviews/2026-11-29-collection-1-1-release-gate-peer-reviews.md`.
