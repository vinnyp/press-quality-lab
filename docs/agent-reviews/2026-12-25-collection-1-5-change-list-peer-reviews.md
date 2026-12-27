# Collection 1.5 change list: peer reviews

**Target:** `docs/plans/2026-12-26-conformance-1.5-change-list.md`, revision 2 (`abce520c`). **Result:** revision 3.

**Reviewers:** a standards reviewer and a measurement reviewer, each a separate agent of the same model family that did not write the list. Neither ran the engine. The review by a different model comes with the full drafts.

Each finding was checked against the sealed 1.4 text, the plan or the stored trial grades before it was accepted.

## Standards

| Finding | Severity | Check | Disposition |
|---|---|---|---|
| B1. The lists cannot hold every mask the scan must skip | Blocker | confirmed: the readings table names header names and the method | C5, C6 rewritten |
| B2. Keeping the larger of two overlapping replacements can leave part of a secret | Blocker | confirmed by the three-line example | C2 joins overlaps |
| B3. Step 26 says it never changes a check with no live outcome | Blocker | confirmed in QL42 and in the readings table | C13 limits both sentences |
| M1. "Text" has two meanings | Major | confirmed | C1 defines plain text |
| M2. QL43 and `credit-and-routes.md` contradict the row descriptions | Major | confirmed in QL43 | C29, C34 |
| M3. Earlier tool calls in a runbook read two ways | Major | VR3 excludes them | C10 |
| M4. A short canary can lie inside a number mask | Major | confirmed in QL56 | C8 |
| M5. Digits beside a percent escape | Major | confirmed | C4 |
| M6. Which places keep a text mask | Major | confirmed | C4 |
| M7. The span of a base64 run | Major | confirmed in QL23 | C2 |
| M8. Unused store descriptions that fit no reason | Major | confirmed | C18 |
| M9. Readings rows the list did not name | Major | confirmed, each row read | C35 |
| m1 to m13 and the nit | Minor | accepted | C1 to C3, C5, C9, C11, C22, C25, C32, C33 |

On m8: VR3 says the guard applies to every recording. C2 leaves every JSON body as JSON in a new recording, so the guard has nothing to do there. KTD14 already says so.

## Measurement

| Finding | Severity | Check | Disposition |
|---|---|---|---|
| F1. Leading zeros are lost, so a broken build can match | Major | confirmed | C4 takes only the plain spelling |
| F2. Earlier tool calls | Major | as M3 | C10, with the limit stated |
| F3. A mask keeps neither size nor order | Major | confirmed | stated limit in C9 and in the trace |
| F4. JSON inside a body that is not JSON | Major | confirmed; VR1 covers only bodies that parse | stated limit in C9 and C11 |
| F5. The file-system permission can turn a check red | Major | confirmed: 5 of the 25 freed checks are red | trial table, C26, trace |
| F6. The trial counts 33 kills and the close-out 37 | Minor | explained: two versions of the subject file | trial table |
| F7 to F14 | Minor, Nit | accepted | C7, C8, C11, C16, C20, C26, C30 |
