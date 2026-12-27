# Conformance collection specification 1.4: findings

This note records where version 1.4 of the conformance collection specification gives a wrong or unreachable verdict for a real subject, or leaves a natural subject file without a diagnosis. The re-grades made after the seal, on 2026-12-25, found FR-1 to FR-5, and `docs/plans/2026-12-24-conformance-1.4-close-out.md` gives those grades. The first live baseline, made the same day, found FR-6, FR-7 and the second case of FR-1, and `docs/plans/2026-12-25-first-live-baseline-close-out.md` gives its grades.

Added 2026-12-27: collection 1.5 changes the rules for all seven. `docs/plans/2026-12-26-conformance-1.5-close-out.md` gives the result before and after for each, and what is not yet shown for FR-2 and FR-5.

It changes nothing. The files in `conformance-collection-1.4/` are sealed and are not edited, and no entry here corrects, rules on or adds to a clause. A finding that changes what a conforming engine must do is fixed only by a new specification version, which the owner ratifies.

Each entry describes the subject's trait and never names the subject, its API, its commands or its data. In each, the engine gave the verdict version 1.4 decides. No entry touches judge specification 1.0.

Clauses named QL are in `live-and-replay.md`, QS and QP in `collection-rules.md`, QE in `collection-contract.md`, and the confinement profile is in `confinement.md`.

## FR-1. A replay of an edited file can be red where the live grade was green

- **Clauses:** QL42 step 26 and QL57 (the divergence control); QL3 and QL43 (live and replay ids and their parameters); QS13 and QP23 (`rows`); QL23 and its stated limit on masks.
- **The trait:** an API that sets a cookie and returns the same digits as a bare JSON number in a response body. The mask of the cookie value replaces the number, so the recorded body is no longer valid JSON. This is FL-1 of `conformance-collection-1.2-findings.md`, which 1.4 keeps.
- **What a conforming engine does:** in replay the subject cannot read the body and fails. With the file that was graded live, step 26 sees a result that differs from the live outcome and makes the check not observed, `replay_diverged`. When the author then adds a live `rows` location, the check has a new id. The recording holds no outcome for that id, and step 26 never changes a check that has no live outcome. The failure stands as a red.
- **Effect on the verdict:** four checks that were green live came out red in a replay of the edited file. The subject was right in all four.
- **Why it matters:** correcting a file and replaying the old recording is a natural way to try `rows` without a live call. A red from such a replay needs a look at the recorded body before anyone acts on it. Leaving `rows` out for the affected commands avoids it.
- **Changes a verdict:** yes, in replay only. A later version could mark a check with no live outcome whose exchange holds a mask, or keep a mask's JSON type.
- **Established by:** one real recording, replayed with the file as graded and with the edited file, and the text of step 26.
- **A second case, the same file with another binary:** step 26 also needs the replayed binary to be the recorded one. A replay that tries a changed build against an old recording therefore shows the same reds, although the file and every check id are unchanged. An unmodified rebuild showed four reds that the recorded binary showed as `replay_diverged`. Replaying an unmodified rebuild beside the changed one tells these reds apart from the change.

## FR-2. A tool result with a text hint after its JSON has no readable rows

- **Clauses:** QP22 (how text items are joined and read); QS13 (`source`, `format`, `pointer`).
- **The trait:** an MCP tool that returns its JSON in one text item and adds a second text item with a sentence for the agent.
- **What a conforming engine does:** it joins the text items with nothing between them for `json`. The joined text is not one JSON value, so the rows are unreadable and the check is not observed, `rows_unreadable`. With `ndjson` the sentence is a line that is not JSON, which is also unreadable.
- **No lever in the subject file.** No declaration names one text item. `structuredContent` helps only when the tool returns it.
- **Effect on the verdict:** the author must leave the tool unproven. A declared location makes a green check not measured.
- **Changes a verdict:** yes. A later version that let a location name a text item would let such a check hold.
- **Established by:** two tools of two real subjects, one of them declared and replayed.

## FR-3. A delete that previews by default and exits 0 cannot be measured

- **Clauses:** QP20 and QP21 row 10 (`refusal_not_shown`); QS6 (`refusal`).
- **The trait:** a delete that, without its confirmation, lists what it would remove, says how to confirm, changes nothing and exits 0.
- **What a conforming engine does:** the unconfirmed call ended with a success code, so row 10 decides: not observed, `refusal_not_shown`.
- **Effect on the verdict:** the guard is a safe one, and the subject gets no credit for it. It is never red.
- **Changes a verdict:** yes. A later version could accept a declared preview: a success exit, a declared text, no change, and a confirmed call that does delete.
- **Established by:** a run by hand of a real subject. The hand trials before the seal had seen the same command.

## FR-4. A command that reads its input from standard input cannot be probed

- **Clauses:** QS7 (offline settings hold arguments and environment); QP15 (`ordinary_run_failed`); QH13 (standard input is `/dev/null`).
- **The trait:** a command that stores a secret it reads only from standard input.
- **What a conforming engine does:** the ordinary run gets no input and fails, so the three bad-input checks are not observed, `ordinary_run_failed`.
- **Effect on the verdict:** the author can only opt the command out, although it works when it is given input.
- **Changes a verdict:** yes. A later version that let an offline setting supply standard input would let the checks run.
- **Established by:** runs by hand of a real subject, with and without a synthetic value on standard input.

## FR-5. A program that asks about its file system is killed, and the opt-out covers only part of it

- **Clauses:** the profile's `fs-info` rule in `confinement.md`; QO3 and the next action of `confined_kill` (QE24).
- **The trait:** a local tool that uses no network, and asks the system about the file system of a directory above its home when it starts.
- **What a conforming engine does:** the profile refuses the question and ends the process, so nearly every check of the subject is not observed, `confined_kill`.
- **Effect on the verdict:** 9 of the tool's 11 `safe` commands could not be measured. The next action tells the author to look for a network request or a child process, and neither is the cause here. It does name "another refused operation" as a possible cause, and for the bad-input checks it names the opt-out. Opting out removes 27 of the 37 checks. No declaration removes the other 10, which run the command as declared.
- **Changes a verdict:** yes, if a later profile answered the question. That changes a profile digest, so it needs new confinement evidence and new promotions.
- **Established by:** runs by hand under the profile, and the system log's line for the refusal.
- **Correction, 2026-12-25:** this entry first said that the tool starts no child process. Two of its commands do, once the question is answered, and the confinement kills them for that (QO3). The other killed commands were killed for the question alone.

## FR-6. A reason to be empty covers every run of a command, not only the one it is true of

- **Clauses:** QS13 (`may_be_empty`); QP23 (what a declared reason does).
- **The trait:** a command that reads its API or its local store. Its store read cannot apply a filter the command is given, so it returns nothing. Its API read should always return rows.
- **What a conforming engine does:** the file has one `may_be_empty` for the command. With a reason declared, no rows is accepted in every run of the command, and none of its row-reading checks earns credit.
- **Effect on the verdict:** without the reason, the store read makes its check not measured, which refuses an anchor. With it, an API read that starts returning nothing still holds. The author has to give up one of the two.
- **Changes a verdict:** yes. A later version that let a reason name the runs it covers would keep the API read's check able to notice an empty answer.
- **Established by:** two commands of one real subject, graded live twice.

## FR-7. One location cannot fit a command whose API answer and store answer have different shapes

- **Clauses:** QS13 (one `live` location for each command); QP22 (how the location is read).
- **The trait:** a command that prints an array when it reads its API, and a single object of another shape when it reads its local store.
- **What a conforming engine does:** it reads both answers at the one declared location. A location that is right for one is wrong for the other.
- **Effect on the verdict:** the author must leave the command undeclared. It stays listed as unproven, and its checks can hold on empty output.
- **Changes a verdict:** yes, if a later version let a file give the store answer its own location.
- **Established by:** the recorded API answer and the store answer of one command of a real subject.
