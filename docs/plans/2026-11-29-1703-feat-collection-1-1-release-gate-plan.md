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

- **Objective:** A `pql` user on any macOS release whose sandbox accepts the confinement profile gets a measured grade. A result from a release that no published suite run has checked is marked as such wherever it is stored or shown.
- **Means:** collection specification 1.1, which replaces 1.0's fixed list of macOS versions (QH1, QH2) with the proof of confinement each grade already runs.
- **Product authority:** the owner. The decisions below were settled with the owner on 2026-11-29. The owner ratifies and seals 1.1. Phase 4 of the engine plan is not active scope; it starts after this work.
- **Open blockers:** none. Whether the policy census (VR4) is included is decided by a spike during planning, before 1.1 is sealed.

---

## Product Contract

### Summary

Collection 1.1 lets a grade measure on any macOS release where `sandbox-exec` applies the unchanged profile and the self-test passes. The release's version decides only its standing: named or flagged. The standing is stored with every record and baseline entry and shown on the scorecard. A release becomes named when anyone submits a passing run of the published confinement suite and a maintainer merges it. The named list lives outside the sealed folder and is compiled into `pql`.

### Problem Frame

Collection 1.0 grades only on macOS 27.0.1 and 27.2 (`docs/specs/conformance-collection-1.0/confinement.md` QH1). On any other release, a later 27 patch included, every check that runs the subject is not observed with `network_unverifiable`, even when confinement works on that machine. Adding a release takes a new specification version (QE1).

The repository is public, and its users will run many macOS releases. Under 1.0 almost all of them would get a grade with nothing measured. Each macOS update would also break grading until a spec version caught up. The project's maintainers cannot check many releases themselves: one machine runs one release.

The version list was a proxy for what the spike observed per version (`docs/spikes/2026-11-28-confinement.md:17`, `:149`): macOS 26.7.2 rejects the profile, so a profile belongs to the releases that know its operation names. But each grade already proves on its own machine whether the profile applies and whether the refusals the self-test exercises hold. The list adds two things on top of that proof: a reviewed run of the full suite on that release, and the profile-text-only refusals no harmless program can attempt (`confinement.md:304`).

### Actors

- VA1. **Grader:** a person, or an agent acting for one, who runs `pql grade` or `pql anchor` on their own Mac.
- VA2. **Contributor:** anyone who runs the published confinement suite on a release and submits the result.
- VA3. **Maintainer:** someone with merge rights on the repository, the owner included.
- VA4. **Owner:** ratifies and seals collection 1.1.

### Key Decisions

- VKD1. **The proof of confinement on the machine decides whether a grade measures. The release version decides only the standing.** Governs VR1, VR2. (session-settled: user-directed — chosen over treating an unnamed release as named, an opt-in flag, and keeping a list that is cheaper to extend: a public tool must measure on its users' releases, and a reader must still see which results rest on one machine's self-test alone.)
- VKD2. **Reach stops at releases that accept today's profile.** Older majors such as macOS 26 stay unsupported. Governs VR2. (session-settled: user-directed — chosen over separate profiles for older majors and a looser fallback profile: either would add a profile no spike has reviewed.)
- VKD3. **A flagged grade is a full grade.** It has the same verdict, exit code and anchoring as a named one. Governs VR9. (session-settled: user-directed — chosen over refusing to anchor from a flagged release and over never letting a flagged grade be green.)
- VKD4. **Anyone can promote a release. A maintainer merges after CI validates the submitted log.** Governs VR16, VR18, VR19. (session-settled: user-directed — chosen over owner-only ratification, two independent runs, and CI alone: one machine cannot check many releases, and a false promotion only removes a label, never a check.)
- VKD5. **There are two standings, named and flagged. There is no refused tier.** Governs VR5. (session-settled: user-directed — chosen over a refused tier: a release with a known hole is handled by changing the profile in a new specification version.)
- VKD6. **The first named list holds 27.2 only.** Governs VR15. (session-settled: user-directed — chosen over carrying 1.0's list: phase 3's engine never ran on 27.0.1.)
- VKD7. **The standing is stored at grade time and never worked out again.** Working it out from the version and the current list would silently turn old flagged results into named ones after a promotion. Governs VR5, VR6. (session-settled: user-approved — the bake-off's selected design, accepted with the scope on 2026-11-29.)
- VKD8. **The policy census goes in only if a spike shows it is cheap and stable inside a real grade.** It is the only check proposed that covers the operations relying on `deny default` alone, which the self-test never attempts. It reports the policy's answer, not the kernel's enforcement. Governs VR4. (session-settled: user-approved — the bake-off's selected design, accepted with the scope on 2026-11-29.)
- VKD10. **`--json` reports the standing beside the judge's output, never inside it.** Agents read `--json`, and judge 1.0's output schema allows no extra field. Governs VR8. (session-settled: user-approved — the document review's recommendation, accepted 2026-11-29; planning picks the channel.)
- VKD11. **A named entry matches on the macOS version alone.** Matching on the build would flag every security update until someone submitted another run. Governs VR13. (session-settled: user-approved — chosen over matching version, build and architecture, accepted 2026-11-29.)
- VKD12. **A false promotion is undone by an appended withdrawal entry.** The list stays append-only and VKD4 keeps its premise that a promotion is reversible. Governs VR12, VR13, VR16. (session-settled: user-approved — the document review's recommendation, accepted 2026-11-29.)
- VKD9. **Built and ratified before phase 4.** Phase 4 then grades under the specification public users will get. Governs VR23. (session-settled: user-directed — chosen over running alongside phase 4 or after it.)

### Requirements

**The gate**

- VR1. On any macOS release, a grade measures when `sandbox-exec` applies every rendered variant of the unchanged 1.0 profile and the self-test and its controls pass.
- VR2. On a release where `sandbox-exec` rejects any variant of the profile, or where the self-test or a control fails, every required check is not observed with `network_unverifiable`, as in 1.0 and errata E-15.
- VR3. On a named release, nothing a grade checks or refuses is weaker than under 1.0.
- VR4. When the spike passes (VKD8), the self-test on every release includes a census of a reviewed operation catalog frozen in 1.1. An operation the catalog expects refused that answers "allowed" fails the self-test.

**The standing**

- VR5. Every record stores the grade's standing: named or flagged. It also stores the macOS version, build and architecture, and the identity of the named list the binary carries.
- VR6. Every baseline entry keeps the standing of the grade that measured it, including an entry a later anchor carries forward.
- VR7. The scorecard shows the grade's standing. In a comparison it shows the standing of both the grade and the baseline. A flagged grade says its result rests on this machine's self-test, plus its census when VR4 applies.
- VR8. Every `--json` run reports the grade's standing, and the baseline's standing in a comparison, on a documented machine-readable channel. Standard output stays the judge's output alone.
- VR9. The standing changes no verdict, exit code or anchoring decision. Judge 1.0's input and the check-id scheme are unchanged.
- VR10. An entry from a 1.0 baseline, read or carried forward under 1.1, is marked as made under 1.0 with its standing not recorded; the mark is not a third standing. A baseline is flagged when any entry is flagged, named only when every entry is named, and otherwise reads as made under 1.0 with its standing not recorded.
- VR11. The next action of a check not measured because of the gate names its cause. The causes are: the profile was rejected (exit 65), and naming the release cannot fix that; confinement could not be applied for another reason, such as exit 71 inside an enclosing sandbox, so run `pql` outside it; the self-test or census failed; or a confined kill.

**The named list and promotion**

- VR12. The named list lives outside every sealed specification folder, is only ever added to, and has a format 1.1 fixes. A promotion entry records the release, the builds and architecture tested, the profile digests, the evidence log's digest and the date; a withdrawal entry names the promotion it withdraws and why.
- VR13. A grade is named when its macOS version matches a promotion entry that no withdrawal entry withdraws. The builds and architecture an entry records say what was tested and do not narrow the match.
- VR14. `pql` carries the named list in its binary. A grade reads no network resource and no user-supplied file to decide a standing.
- VR15. The first named list holds macOS 27.2 only.
- VR16. A contributor promotes a release with a pull request whose diff only appends one entry to the named list and adds that entry's log; Linux CI validates the log, and a maintainer merges. A withdrawal lands the same way, and a pull request that changes anything else is not a promotion.
- VR17. The published confinement suite can run and pass on a release that is not yet named, and it always includes the operation census, whatever VKD8's spike decides for grades.
- VR18. AGENTS.md's macOS evidence rule allows a contributor's run as the evidence for a promotion when the tested commit is an ancestor of the head and only the new entry and its log change after it. Its other macOS evidence rules are unchanged.
- VR19. The CI check refuses a malformed or incomplete log, a log without a passing census, a digest mismatch, and a promotion that breaks VR16 or VR18. The specification states that a consistently faked log cannot be told from a real run.

**The specification and its tests**

- VR20. The change is collection specification 1.1, in a new folder, reviewed by a different model, ratified and sealed by the owner. 1.0's folder is untouched.
- VR21. Linux CI and the corpus test every grade-time standing path. The scripted host gives raw system facts, which the released code classifies, and sealed cases classify against a fixed corpus list, so they still pass as the real list grows.
- VR22. A scripted run cannot anchor (QT2), so the anchor-time standing paths (VR6, VR10) are tested by Linux tests of how a baseline is built and by a real-verifier anchor case on macOS over a supplied flagged baseline.
- VR23. 1.1 is built and ratified before phase 4 starts.

### Key Flows

- VF1. **A grade on a flagged release**
  - **Trigger:** VA1 runs `pql grade` on macOS 27.4, which is not on the named list.
  - **Steps:** The profile applies under every variant. The self-test (and census) passes. The grade measures. The record stores "flagged" with 27.4 and its build. The scorecard shows the standing.
  - **Covered by:** VR1, VR4, VR5, VR7, VR9.
- VF2. **Promoting a release**
  - **Trigger:** VA2 is on 27.4 and wants it named.
  - **Steps:** VA2 runs the published suite and opens a pull request adding a 27.4 entry, with the log. Linux CI validates the log. VA3 merges. The next `pql` release carries the entry.
  - **Covered by:** VR12, VR16, VR17, VR18, VR19.
- VF3. **An anchor that carries entries forward**
  - **Trigger:** VA1 anchors in a narrower scope on a named release, over a baseline anchored earlier on a flagged release.
  - **Steps:** In-scope entries take the new grade's standing. Out-of-scope entries are carried forward with their own standing. The baseline is flagged.
  - **Covered by:** VR6, VR7, VR10.

### Acceptance Examples

- VAE1. **Covers VR1, VR5, VR7.** Given macOS 27.4 accepts the profile and the self-test passes, when VA1 grades, then checks are measured, the record stores "flagged" with 27.4, and the scorecard says the result rests on this machine's self-test.
- VAE2. **Covers VR2, VR11.** Given macOS 26.7.2 rejects the profile with exit 65, when VA1 grades, then every required check is not observed with `network_unverifiable`. The next action says the profile was rejected and that naming the release cannot fix it.
- VAE3. **Covers VR6.** Given a baseline anchored on 27.4 while it was flagged, when VA1 later anchors a narrower scope on 27.2, then each carried-forward entry keeps "flagged" and the baseline is flagged.
- VAE4. **Covers VR5, VR14.** Given a record stored on 27.4 while it was flagged, when 27.4 is promoted and VA1 upgrades `pql`, then that record still reads "flagged". A new grade on 27.4 reads "named".
- VAE5. **Covers VR10.** Given a baseline made under 1.0, when VA1 grades under 1.1 against it, then the comparison says the baseline was made under 1.0 with its standing not recorded.
- VAE6. **Covers VR10.** Given a baseline made under 1.0, when VA1 anchors a narrower scope on 27.2 under 1.1, then each carried-forward entry keeps the 1.0 mark, and the baseline reads as made under 1.0 with its standing not recorded, never as named.
- VAE7. **Covers VR13, VR12.** Given a promotion entry for 27.4 and a later withdrawal of it, when VA1 grades on 27.4, then the record stores "flagged".
- VAE8. **Covers VR8.** Given a flagged grade run with `--json`, when an agent reads the output, then standard output is the judge's output alone and the documented channel reports "flagged".
- VAE9. **Covers VR4, VR2.** Given the census is included and a release answers "allowed" for an operation the catalog expects refused, when VA1 grades, then every required check is not observed with `network_unverifiable`, and the next action names the census.
- VAE10. **Covers VR19.** Given a submitted log with a skipped test, no passing census or a digest that does not match, or a promotion pull request that also changes code, when CI validates it, then the check fails and the pull request cannot merge on green.

### Success Criteria

- On a release no one has submitted, a grader whose sandbox accepts the profile gets measured checks, not a grade of `network_unverifiable`.
- A reader of any record, baseline, scorecard or `--json` run can tell named from flagged without consulting anything else.
- Naming a new release needs one pull request and one `pql` release, with no specification version.

### Scope Boundaries

**Deferred for later**

- Profiles for older majors such as macOS 26 and 15.
- Detecting at grade time operations a later macOS adds beyond the catalog.
- A refused tier for releases known to leak (VKD5).
- Signing or authenticating stored records and baselines against someone who can replace the local store.
- Phase 4 and the findings it records.

**Outside this work**

- Any change to judge 1.0.
- A looser fallback profile for releases that reject the strict one.
- Fetching the named list at grade time.

### Dependencies / Assumptions

- The census can call `sandbox_check` from the cgo-free engine the way it already calls other libSystem functions (`internal/confine/service_darwin.go:77-82`; spike `testdata/programs/files.h:14-22` at commit 490d650). Its cost and stability inside a grade are unmeasured. VKD8's spike decides them.
- The ids of every check stay as they are, as QE1 allows a version that only changes supported systems (`docs/specs/conformance-collection-1.0/collection-contract.md:17`). This keeps baselines comparable across releases.
- A false promotion only removes a label: the self-test, and the census when included, still runs on every grader's machine (VKD3, VKD4).

### Outstanding Questions

**Deferred to Planning**

- Does the census pass the spike?
- How does the binary carry the list: `go:embed` or a compiled list that a gate test checks against the file? Adding `embed` changes the pinned darwin dependency list (`internal/importguard/importguard_test.go:220-227`).
- What exactly does the CI log check validate, and how does a contributor remove home paths from a log before submitting it?
- What are the record and baseline field shapes, and how does 1.1 read 1.0 records and baselines?
- What does QE12's next-action table look like once it is keyed by cause and not only by the judge's reason (`internal/record/actions.go:6`)?
- How should the engine plan's schedule and the phase 4 dates change?
- Which machine-readable channel carries the standing for `--json` (VR8)?
- What does the census do when a release does not know a catalog name? The bake-off's design treats it as not a weakening; the spike confirms.
- The census's catalog and query code already exist at commit 490d650 (`spike/confinement/testdata/programs/operations.txt` and the `inventory` and `catalog` modes of `files.h`); the spike starts there.

### Sources / Research

- `docs/specs/conformance-collection-1.0/confinement.md`: QH1, QH2 (lines 9-10), QH6, QH9, QH10 (line 35) and the limits at lines 300-304.
- `docs/specs/conformance-collection-1.0/collection-contract.md`: QE1 (lines 7-17), QE12 (line 196), QT1 and QT4 (lines 255-271).
- `docs/specs/conformance-collection-1.0/schema/record.schema.json`: the `host` object (lines 54-72).
- `docs/spikes/2026-11-28-confinement.md`: lines 17, 138, 142 and 149.
- `internal/observe/derivations.go:4`, `internal/confine/source.go:11-34`, `internal/collect/discovery.go:17` and `internal/decide/level1.go:10`.
- `internal/grade/baselines.go:65-78`: the carry-forward VR6 guards against.
- `internal/corpusrunner/real_evidence_darwin_test.go:124-128`: today's suite errors on an unnamed release (VR17).
- `AGENTS.md`, the macOS evidence rule (VR18).
- The bake-off's candidates and judge assessment are kept in a machine-local, best-effort record at `/tmp/compound-engineering-501/ce-bakeoff/run-olqIsH/`. It may disappear; the requirements here govern any disagreement.
