# Peer-review gate — phase7-pr6-build (2026-12-20)

**Mode:** build. **Reviewers:** peer-code-reviewer, peer-test-reviewer. **persona-version:** cache/1.4.0.

**Design round:** none. The change records two runs already compared under the criteria reviewed with PR5, and removes code; it adds no gate, threshold or verdict, so no measurement design round applies.

**Per-lens runtime:**

- peer-code-reviewer: runtime=claude
- peer-test-reviewer: runtime=claude, in an isolated clone

**Tier rationale.** Tier 1 (code and test) runs on every build. No Tier 2 trigger fires: no new credential flow, personal data, database or unattended plan. The workflow change only removes a matrix part, and both reviewers read its diff. No cross-model pass: codex egress is not approved for this repository, and the smoke 2 evidence may not go to another model provider (U24). Neither reviewer received smoke 2's evidence; both judged the public record alone.

**Range:** `origin/main..HEAD` at `a0390d04`: the smoke results record and the engine plan's phase 7 status (`aaf64c80`), and the removal of the steering probe (`a0390d04`).

## Findings

### peer-code-reviewer

- **Major:** the smoke 2 section of `docs/spikes/2026-12-20-steering-smoke-results.md` described the subject's result contents and API behaviour (the masked value's shape and where it sits, a cookie), tied the subject to phase 5's FL-1, and hinted at the tool surface (one read-only tool, no write tool, a served tool not forwarded). DR11 allows whole-run figures only.
- **Minor:** item 4 for smoke 2 did not say how the refused calls pair under LS27.
- **Minor:** the engine plan's phase 7 status cites a plan-only run stating Claude Code 2.1.353, which reads as a contradiction of the criteria note's 2.1.351.
- **Minor:** `.gitleaksignore:15` names a deleted probe file.
- **Minor:** `internal/importguard/removed_tag_test.go` has no planted-file self-test.
- **Nit:** the guard test's own text contains the removed tag.
- Strong: the probe removal leaves the tag only in the guard and in records; the audit files' constraints are exact complements; the workflow, `gate.sh`, `parts_test.go` and `workflow_test.go` drop the part together, and their tests pass.

### peer-test-reviewer

- **Major:** the same DR11 breach in the smoke 2 section.
- **Minor:** smoke 1's result size, 16 characters and 45 bytes, needs its basis stated.
- **Minor:** the guard reads only `//go:build` and `// +build` lines before `package`, not other constraint forms or non-Go files.
- **Nit:** the hand-updated `parts_test.go` digest in `pr16_safety_test.go`; the package passes.
- Mutation proof, serial and in place with `mutation-verify.sh`, knock-out `go test -v -count=1 ./internal/importguard/ -skip '^TestRemovedSteeringProbeTag$'`:
  - a file with `//go:build steering_probe` under `internal/unconfined`: CAUGHT, matched `build constraint uses the removed steering_probe tag`; the knock-out exited 0 with one fewer `=== RUN` line. No control.
  - `internal/steeringprobe/x.go` re-created: CAUGHT, matched `internal/steeringprobe exists; the steering probe package was removed`; same knock-out. No control.
- The removed import-guard checks were probe-only; the rest still apply to all code.

## Verify-the-reviewer dispositions

| # | finding | raised-by | verify | disposition |
|---|---|---|---|---|
| 1 | Smoke 2 section breaks DR11 | both | accept: DR11 (plan DR11) allows whole-run figures; the masking paragraph described result contents and linked a named earlier finding | fixed: the section now gives counts only; the cause is kept with the evidence outside the repository |
| 2 | Refused calls' pairing unstated | code | accept: the script and the checker found all 32 calls journalled and paired | fixed: item 4 says all 32 calls pair, the 16 refused ones with fate `undeclared` |
| 3 | 2.1.353 reads as a contradiction | code | accept: the U16 plan-only run used the then-installed version, the smoke runs the checked bundle | fixed: the engine plan says so |
| 4 | `.gitleaksignore` names a deleted file | code | reject: the line is a fingerprint keyed to a commit that stays in history, which a commit scan can still reach | kept |
| 5 | No planted-file self-test for the guard | code | correct: the test reviewer's two mutants, run through `mutation-verify.sh` with the knock-out, show the guard fails for both hazards | not added; the mutation proof above stands for it |
| 6 | Result size basis | test | accept: characters count the result's text, bytes the canonical JSON of the masked `content` array (harness.md) | fixed: the record states the basis |
| 7 | Other constraint forms and non-Go files | test | accept as Minor: `/* */` build constraints are not valid Go build constraints, and the part-list tests catch the tag in `gate.sh` and `ci.yml` | deferred |
| 8 | Guard text contains the tag | code | correct, unavoidable | no change |
| 9 | Hand-updated digest | test | checked: `go test ./internal/importguard` passes | no change |

**Result:** no open Blocker or Major.
