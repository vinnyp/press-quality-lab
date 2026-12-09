# Conformance collection specification 1.2: findings

This note records where version 1.2 of the conformance collection specification gives a wrong or unreachable verdict for a real subject, or leaves a natural subject file without a diagnosis. Phase 5 of the engine plan, the first live and replay grade of a real printed CLI with an MCP server, found them (`docs/plans/2026-12-02-1200-feat-live-and-replay-grading-plan.md`, U24). FL-7 was found later, by the review of pull request #57, which fixed two flaky tests.

It changes nothing. The files in `conformance-collection-1.2/` are sealed and are not edited, and no entry here corrects, rules on or adds to a clause. This note is separate from the errata note `conformance-collection-1.2-errata.md`, and no entry here is an erratum. A finding that changes what a conforming engine must do is fixed only by a new specification version, which the owner ratifies.

Each entry describes the subject's trait generically and never names the subject, its API, its commands or its data, and quotes no value from a real recording or record. Defects of the subject itself are recorded privately and are not in this note.

Each entry gives:

- the clauses involved, each checked against the sealed text;
- the subject's trait, described generically;
- what a conforming engine does, which is what the engine did;
- the effect on the verdict;
- whether it changes a verdict: whether a later version that resolved the finding would give a different verdict to some subject file that states its subject truthfully. No entry means the engine misjudged a grade: in each, the engine gave the verdict version 1.2 decides;
- whether it touches judge specification 1.0;
- how it was established: a derivation from the sealed text, a reproduction on a synthetic subject, or the real grade.

Clauses named QL are in `live-and-replay.md`, QS and QP in `collection-rules.md`, and QE in `collection-contract.md`.

## FL-1. A masked cookie value breaks a JSON number, so replay cannot read the response

- **Clauses:** QL23 (what is masked, and "A whole value found in a form is replaced by the same form of its mask"); QL23's last bullet and §11 ("replay diverges where a mask stands in a part the subject reads"); QL11 (`response_credentials`); QL18 (`kept_headers`); QL42 step 26; QL56; QL57; §12, the rows on a `Set-Cookie` value and on where a masked value is masked.
- **The trait:** an API that sets a cookie and returns the same value, a string of digits, as a bare JSON number in the response body, for example a paging cursor, and again inside a link.
- **What a conforming engine does:** QL23 masks a `Set-Cookie` header's value and, read as the engine reads it, that value wherever else it appears in what `pql` writes. The mask is `pqlmasked` followed by hex digits. In the body it replaces the digits of a JSON number, so the recorded body is no longer valid JSON. Live grading is unaffected: predicates read the exchange before masking. In replay the relay serves the recorded body, the subject cannot decode it, and the replayed outcome differs from the live one. QL42 step 26 then makes each such check not observed with `input_missing` and cause `replay_diverged`. If the subject's next request carries the mask where live had a number, QL56 gives `not_recorded`.
- **No lever in the subject file.** QL18 rejects a kept header whose name contains `cookie`. QL11's `response_credentials` only adds masks. No field exempts a value from masking or asks for a mask that keeps the position's JSON type.
- **Two readings.** QL23's opening says the listed values are masked everywhere `pql` writes or emits, and the engine takes that reading. §12's row on where a masked value is masked lists declared response credentials and the values of always-masked headers, and does not list an undeclared `Set-Cookie` value. Read that way, such a value is masked only in its own header, and the body keeps its number. A related point: QL11 and §12 (the rows on where a masked value is masked and on a shared `Authorization: Basic` location) state an 8-byte floor below which a value is masked only where it was seen, for declared response credentials and for values at credential locations, but not for an undeclared `Set-Cookie` value. The engine applies the floor to every learned value, so a cookie value shorter than 8 bytes is masked only in its header.
- **Effect on the verdict:** in replay, every check on a response that carries such a value comes out not observed, so the replay grade is PROVISIONAL, `gaps`, and judge rule N3 refuses to anchor it. A sync on such a resource cannot be Held in replay, so the sync behaviour cannot close on that resource (plan KTD22). In this grade, 6 checks on two resources diverged in replay, and the graded sync was moved to a resource whose responses carry no such value.
- **Changes a verdict:** yes, in replay only. A later version that kept a mask's JSON type at its position, or that masked a cookie value only in its header as §12 can be read, would let a truthful subject file's replay hold where 1.2 gives `replay_diverged`. The live verdict is unchanged. §11 states the general limit; this entry is the instance it leaves without a lever: a mask in a non-string position.
- **Touches judge 1.0:** no.
- **Established by:** the real grade, and derivation from the sealed text. The engine's masking of a cookie value outside its header is covered by its unit tests. No public case reproduces it: the synthetic API sets no cookie and its cursors are strings.

## FL-2. A command or tool that must not run live has no truthful declaration

- **Clauses:** QL12 ("A declared command with no `live.commands` entry never runs in live or replay, except for its help, and its generated checks are not observed with `placeholder_unfilled`"); QL9 and QS5 (a placeholder anywhere in the file); QL13 and QL48 (each MCP tool is declared, and the listing check compares listed and declared tools as sets of names); QL15 (a remote writer declared `remote_safe: false` never runs, in any family); QL12's rejection of `remote_safe` on a command with no remote effect; QS6 (`class`); judge rules D4, V2 and N3.
- **The trait:** a CLI or MCP server with read commands or tools that should not run in a grade: an export that pages the whole account, a command that follows a stream until stopped, or a command that runs a full unbounded sync.
- **What a conforming engine does:** a command with no `live.commands` entry never runs, and each generated check that would run it, such as its store-unchanged probe, is not observed with `placeholder_unfilled`. That check sits on an applicable dimension, so the dimension is HARNESS (D4), the grade is PROVISIONAL, `gaps` (V2), and an anchor is refused (N3). The declarations that stop a run all misdescribe a reader: declaring it a remote writer that is not remote-safe (QL15), or `class: destructive`, which keeps it out of any scope without `destructive` and also feeds QS4's `has_destructive_ops`. An MCP tool has no `class`, so the remote-writer route is its only stop, and it cannot be left undeclared, because the listing check compares names as sets. `live_args` can bound a command when the CLI has a flag for it, which avoids the question only for such commands.
- **Effect on the verdict:** a subject file that states its subject truthfully and keeps such a command or tool from running can never anchor a live grade. In this grade three read commands had no truthful bounded run. Each reaches the API through a single unpaged request whose answer passes the response bound of QL32, or prints a stream past the 1 MiB the engine keeps, and their bounding flags do not reach that request. With every other declaration filled, every other dimension in scope was green or N/A. `side-effect-integrity` stayed HARNESS on those three store-unchanged checks alone, and the live anchor was refused.
- **Changes a verdict:** yes. A later version with a truthful "declared, not run live" value, whose checks are left out of the required set or are given a disposition, would let such a file reach an anchor that 1.2 refuses.
- **Touches judge 1.0:** no. D4 and N3 apply as written.
- **Established by:** the real grade, and derivation from the sealed text. Public cases cover the `placeholder_unfilled` outcome.

## FL-3. Whether an MCP result bound makes the subject's output bounded

- **Clauses:** QS4 (`bounding`, `none` or `declared`); QP1 and QL43 (a probe that runs no command enters as one check, not observed with `empty_target`); QL48 (`result_bound`, one `bounding` check per tool); judge §6 (the structural-exclusion table) and rules D2 and D4; `credit-and-routes.md` §2.
- **The trait:** a subject whose CLI commands have no documented output bound and whose MCP tools do.
- **What a conforming engine does:** with `bounding: none`, the `bounding` dimension is excluded and N/A (D2). An MCP `bounding` check that is not held still shows, because D1 comes before D2, but none can make the dimension green. With `bounding: declared`, QP1 enters the CLI byte-bound probe as one check with no command, not observed with `empty_target`, and D4 keeps the dimension at HARNESS, so the grade is PROVISIONAL, `gaps`.
- **Two readings.** The sealed text does not say whether an MCP `result_bound` makes the fact `declared`. Read one way, a subject whose only bounds are on its tools declares `none`, and a real bound goes unjudged. Read the other way, it declares `declared`, and it can never anchor.
- **Effect on the verdict:** either the dimension is N/A although the subject has a bound, or the grade is PROVISIONAL, `gaps`. The same QP1 mechanism keeps `execution` at HARNESS in version 1.1 (finding FN-2 of `conformance-collection-1.1-findings.md`); the MCP variant is new in 1.2.
- **Changes a verdict:** yes. A later version that let a tool's bound alone make the fact `declared`, without entering an empty CLI probe check, would let such a file reach green on `bounding`.
- **Touches judge 1.0:** no.
- **Established by:** derivation from the sealed text. The subject of this grade declares no bound on any command or tool, and declares `bounding: none`.

## FL-4. A sync capped by a page limit cannot credit its completeness check

- **Clauses:** QL14 (`end_marker`); QL45 (`completeness-signaling` credits only with a declared end-of-data marker, and a check that expects a complete result and finds no marker is `not_held` with `predicate`); QL46 (`limit`, `limit_arg`); QL52 (the `completeness` check, its crediting, the `enumeration` check and `listing_truncated`); §12, the row "Completeness with no page"; §11 (an unpinned sync with no end marker and no enumeration that stops after its first page is caught by nothing).
- **The trait:** a sync that the subject file caps at a few pages, so that a grade does not page a large account.
- **What a conforming engine does:** a capped sync's last page still says more data follows. With an end marker declared, the `completeness` check is `not_held`. With neither a marker nor an enumeration declared, it holds but does not credit. With an enumeration declared, `completeness` holds and credits, but the separate `enumeration` check, on the same dimension, is red for a key present in both enumerations and absent from the store, and not observed with `listing_truncated` when an enumeration reaches its page limit. QL46 lets a request pin end after `l` positions, but no clause lets an end marker or a completeness check expect a capped end.
- **Effect on the verdict:** a deliberately capped sync cannot make `completeness-signaling` green through its generated checks: without an enumeration the `completeness` check does not credit, and with one the `enumeration` check is red or not observed whenever the cap leaves records behind. `completeness-signaling` can still be credited by an authored check that expects truncation, by an MCP forced budget, or by a sync that reaches its end. In this grade the graded sync was moved to a resource answered in one request, which credits through an unpaged enumeration.
- **Changes a verdict:** yes, mildly. A later version with a cap-aware completeness predicate would let a capped sync credit where 1.2 gives a held, non-crediting check.
- **Touches judge 1.0:** no.
- **Established by:** derivation from the sealed text, and the real grade's preparation.

## FL-5. A wrong `local_writes` declaration has no diagnosis

- **Clauses:** QS6 (`writes`); QL12 (`local_writes`, "whether a live run may write the store, separately from the offline `writes` flag"); QL43 and QL51 (the live store-unchanged probe runs `safe` commands declared `local_writes: false`); §12, what the store-unchanged probe compares.
- **The trait:** a store-backed CLI whose commands, other than a short list, open and write the store in a start-up step on every run.
- **What a conforming engine does:** it takes the two declarations separately, as QL12 says, and does not compare them. A command declared `writes: true` offline and `local_writes: false` live is probed live, its home changes, and the check is `not_held` with `predicate`. The next action points at the subject, not at the contradiction between the file's own two declarations.
- **Effect on the verdict:** the red is the verdict 1.2 gives for that declaration. In this grade a first subject file declared eight such commands `local_writes: false`, and all eight came out red; a file that matched the offline declarations removed them. Finding FN-1 of the 1.1 note describes the same trait offline.
- **Changes a verdict:** no. A truthful file gets the right verdict. The gap is a missing diagnosis: nothing tells the owner that the file contradicts itself.
- **Touches judge 1.0:** no.
- **Established by:** the real grade, and derivation from the sealed text.

## FL-6. The `_meta` members of the stateless MCP revision are not named

- **Clauses:** QL48 (the "Revisions" bullet, and the row "What a discover result lists" in §12); the sealed kit's digest of the synthetic live subject's sources (`subjects/live-forms.json`, the manifest rule in `collection-contract.md`).
- **The trait:** an MCP server built on the published `2026-07-28` revision, which requires the `_meta` members `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities` on every request.
- **What a conforming engine does:** QL48 names no members, and the sealed synthetic server takes the stateless path only on the members `protocolVersion` and `capabilities`, so an engine that sent only the published members would fail the sealed corpus, and one that sent only the bare members, as this engine did, passes it. This engine now sends both sets (errata E-2), which 1.2 permits but does not require.
- **Effect on the verdict:** a collector that sends only the bare members, as 1.2's corpus allows, cannot open a session with a server that speaks only `2026-07-28`, so every MCP check is not measured or red for a reason in the collector, and it grades a server that speaks both revisions over the earlier one. Sending both sets avoids this for a server that ignores members it does not know, but not for one that rejects them.
- **Changes a verdict:** yes, for a server that speaks only `2026-07-28`, and for one that rejects members it does not know. A later version should name the published members in QL48, have the synthetic server require them, and drop the bare members.
- **Touches judge 1.0:** no.
- **Established by:** comparison of the engine and the sealed synthetic server with the published schema of the revision, after the real grade.

## FL-7. When a subject had finished sending a request is not defined

- **Clauses:** QL34 (the "Closing" bullet, the `incomplete` member of a refusal record, and the §12 row on a CLI invocation that ends with an exchange still open), QL29 (the barrier), QL47 (what the relay reads of requests).
- **The trait:** a subject whose request body reaches its normal end at about the moment its invocation ends, for example a command that writes its last request just before its time budget runs out.
- **What a conforming engine does:** QL34 makes such a request an `incomplete` refusal only when "its subject had not finished sending", and does not say whether that is the subject's state or the relay's. The engine follows the subject's state for a CLI invocation. For a tool call or a server start, it uses the relay's observation of the body's end before the window's close (errata E-3).
- **Effect on the verdict:** under the relay's reading, the request becomes a refusal, so it is not counted as a call and its key-leak scan can end `scan_bound`. Under the subject's reading, it is an exchange. Either way, the checks it touches are not measured rather than wrong.
- **Changes a verdict:** yes, for a subject whose last request ends in this window: a check that one reading leaves not measured, the other can measure. A later version should define "finished sending" by the body's own end, and say what a server window may observe.
- **Touches judge 1.0:** no.
- **Established by:** a flaky engine test whose timing hit the window, and a derivation from the sealed text.

## Considered and not recorded as findings

- **A cut stream reported as `harness_fault`.** A command whose output passes the 1 MiB the engine keeps leaves its determinism and source-label checks not observed with `harness_fault` (QL42 step 25). The sealed next action already ends "When a stream was cut, the output passed the 1 MiB the engine keeps", though its first sentence points at the engine or the host. §11 names this limit only for a sync's record checks.
- **A tool that answers a repeated call from its cache.** QL35 reads a call count below the declared minimum as bypass. Declaring `calls.min: 0` for that tool is truthful and removes it, at the cost of shortfall detection for the tool and its count toward the MCP behaviour (QL50).
- **A companion executable that an MCP server runs.** QL21 and §11 state that a subject needing a program outside `/usr/bin` and `/bin` cannot be graded live, and that a process the subject starts itself is not checked. A companion named by an absolute path in `live.env` gets round the first limit; the approved digests (QL27) and the replay divergence control (QL57) do not cover it.
- **A marker refusal without its location.** A judge X4 rejection prints the rule with no marker or record. 1.2 requires no content in the message (QE23, and §3 of judge 1.0's `judge-contract.md`), so this is an engine diagnostic, not a specification finding.
