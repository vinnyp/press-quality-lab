# Review

@CODING_STANDARDS.md

This file holds how review works in this repository: which findings rank highest and the evidence a finding needs. The rules a change is checked against are in `CODING_STANDARDS.md`, included above for Claude Code Review.

## Severity

Reviewers grade findings Blocker, Major, Minor and Nit, or Critical, High, Medium, Low and Info for security and privacy. A Blocker or Critical is resolved before work continues, and a Major or High is resolved or accepted by the owner before merge. An acceptance and its reason are recorded in the review log's dispositions.

These rank as Blocker or Critical:

- A check, verifier or test that can report a pass without having evaluated its subject. Past examples: a verifier whose own working was not checked at run time, and corpus checks that left tier, artifact targets and target-set completeness unchecked.
- A breach of the public-by-default rule in `AGENTS.md`: a secret, personal data, or a private subject's name, host or data in a tracked file or a commit message. `scan.sh` checks home paths, emails and secrets; it cannot catch a real name, a username outside a home path, or a private subject's name, host or data, so review is the only check for those, and a push makes the breach permanent.
- A grade that starts a subject without the approval, runs a command the subject file does not state as local (other than its `--help`), or claims a protection an unconfined run does not have. Leaking what a subject printed or a file it was never given ranks here too. Past example: a seed copy that followed links and defeated the claim about secrets.

A wrong result that is visible is still serious; it ranks with these when it decides a verdict.

A pull request that changes `.github/workflows/`, `check.sh`, `gate.sh`, `scan.sh`, `scripts/`, `cmd/pql/real_cases*_test.go`, `internal/corpusrunner/` or the case runners (`docs/specs/*/*.py`) is reviewed for what its checks still run. Every check runs the pull request's own code. No check runs `main`'s definition, so a pull request can weaken any check that judges it. Read these changes before trusting `gate`, `cases` and `scan`. A change that stops a job from evaluating its subject ranks as a Blocker under the first item above. The 2026-12-01 demonstration showed head-defined jobs satisfying all three (`docs/agent-reviews/2026-12-01-collection-1-1-required-check-demonstration.md`).

## Evidence a finding needs

- A reviewer's finding is a claim to verify against the text and the code before anyone acts on it. `AGENTS.md` carries the same rule; change both copies together.
- Each finding says how it was established: reproduced, confirmed against a cited clause, or not verified. A finding that was not verified is checked before it is acted on, not dropped.
- A finding against a specification cites the clause it reads. Where the text can honestly be read two ways, the finding names both readings and which one it assumes, and the two-way reading itself is reported to the owner, as `AGENTS.md` requires.

## Reviewing a change to the rules

`docs/contributing-a-version.md` gives the whole path. A reviewer of such a change also checks that:

- each expected result follows from the text, not from what the engine printed;
- each changed expectation in the report of `scripts/version-changes.py` is the point of the change, and each removed case or mistake has a reason;
- each seeded mistake breaks the rule it names, and its expected text names that wrong result. Text that any broken engine would print does not show that the rule was tested;
- each `none:` reason in the change list holds when the rule's old and new text are read side by side, for every rule in the row (`CODING_STANDARDS.md`);
- nothing recorded from a real tool is committed or attached, even with names removed. A contributor runs the recorder's own check before the first push, because a push cannot be taken back.

The review names the commit it read and what became of each finding. One review by a person or a model that did not write the change is required. Deriving the cases from the text alone, mistakes written by another model, and a further review by a different model are optional.
