# Conformance collection specification 1.2: errata and notes

The files in `conformance-collection-1.2/` are sealed and are not edited. The version policy in `collection-contract.md` (QE1) lets an erratum correct only text whose intended reading the corpus or a worked example already fixes; any other change to a binding rule is a new version. This is the dated note for corrections and notes on version 1.2. The seal note is `conformance-collection-1.2-seal.md`.

Nothing here changes a rule of 1.2, a public case, or what the engine records or exits with for any case of the corpus. Where an entry and a binding rule appear to differ, the rule is right.

The specification was sealed on 2026-12-08.

## 2026-12-08

### E-1. The private half's expected records, corrected

The seal note gives the private half's digest at the seal as `945d7a8d3031ed1d0e1bbbe06cbf4ab8affe0b5348501106eb25ba960827050c`. After the corrections below it is `71450ee676157402a51ef59d6664d97ba8030b14d29bff981870a3fc5eaa576e`, by the same recipe: the SHA-256 of the `shasum -a 256` lines of every file under its `cases/` and `catalogue/`, sorted by path. The private half still holds 42 cases (39 judge-checked and 3 derivation-only) and 59 seeded mistakes, 19 of which change a verdict. The state at the seal is kept, outside every repository, beside the corrected one.

**How they were found.** The re-check recorded in the seal note gives each private case's expected record to the judge. It never runs the engine on a case, so it cannot see an expected record that the engine, following 1.2's text, does not produce. Scoring the private half against the merged build (plan U23) ran the private cases through the engine's live and replay corpus harness, and the engine disagreed with seven groups of expected records. In each group the engine follows 1.2's text and the expected record does not:

1. **QS8, 42 cases.** Each private subject file named its binary by a path outside the subject file's directory. QS8 requires a path inside it, as the public cases have, so the engine rightly rejected the file. The path and every plan digest that covers the subject file were corrected.
2. **QL52, 2 cases (a live case and its replay twin).** A sync cut short after its first page expected the default search sample of 5 targets. The expected set held 2 records, so the sample is 2, as in the public cut-short sync cases.
3. **QL18, QL23 and QL47, 2 cases.** A case seeding one credential leak used a form that also printed a second line on standard output, which no other check of the case intended. It now prints the leaked value on standard error, as the public leak cases do. The case still seeds the one leak. Its sizes, check ids and judge output were recomputed, and its twin states the replay outcome QT6 gives forms that read or print a masked part.
4. **QT6, QL11 and QL57, 1 replay twin.** The twin of a live-specific leak expected the live record. Replay supplies a different canary for the credential, the scan finds no leak, and the divergence control makes the leak probe not observed with `input_missing` and cause `replay_diverged`, exit 4. QT6 exempts this form from twin-equals-live.
5. **QL33 and QL50, 2 cases.** The report's auth-and-errors behaviour omitted the crediting checks that received the subject's own 401. It now counts 6 qualifying and 4 judged.
6. **QL5, 4 cases.** The report listed answered exchanges before injected ones. QL5 orders classes as QL33 does, injected first.
7. **3 cases.** The report's recording digest was a stale value. It now names the digest of the sealed public recording set the cases replay, as the public cases do.

Eight catalogue entries derived from the corrected cases were rebuilt. No entry changes which mistake it seeds, and no case changes its purpose. All 42 cases, 18 of them replay twins, pass through the engine built at `400f5103` with every comparison fatal. The 39 judge-checked cases pass the judge re-check. The private half now carries a check that runs every case through the engine as well as the judge.

The owner approved these corrections on 2026-12-08.

### E-2. The members of `_meta` under MCP revision 2026-07-28

QL48 says that under the stateless revision `2026-07-28` "every request carries the protocol version and client capabilities in `_meta`", and does not name the members. The published revision names them `io.modelcontextprotocol/protocolVersion` and `io.modelcontextprotocol/clientCapabilities`, and says a client should also send `io.modelcontextprotocol/clientInfo` (`RequestMetaObject` in `schema/2026-07-28/schema.ts` of https://github.com/modelcontextprotocol/modelcontextprotocol). The engine sealed with 1.2 sent the members `protocolVersion` and `capabilities`, and the synthetic live subject's MCP server, whose source digest the sealed kit fixes, requires those same members before it takes the stateless path. A server that follows the published revision rejects a request without its members, so the engine could not open a session with a server that speaks only `2026-07-28`, and graded a server that speaks both revisions over the earlier one.

No case of the corpus tests the published members, so this entry is not an erratum of a rule: QL48 is silent on the members, and 1.2 neither requires nor forbids either set. Under that silence, from pull request #55 this engine sends both sets on every request of a `2026-07-28` session, `server/discover` included: `io.modelcontextprotocol/protocolVersion` as `2026-07-28`, `io.modelcontextprotocol/clientCapabilities` as `{}` and `io.modelcontextprotocol/clientInfo` as `{"name": "pql", "version": "1"}`, and beside them `protocolVersion` and `capabilities` for the sealed synthetic server. The sealed corpus's outcomes are unchanged. The `server/discover` method and its parameters otherwise match the published revision. Which revision the owner's real grade of phase 5 opened with is not recorded; its MCP checks held. Finding FL-6 records what a later version should change.

The owner approved sending both sets on 2026-12-08.

### E-3. When a subject had finished sending a request

QL33's refusal records make a request an `incomplete` refusal only when "its subject had not finished sending when its invocation ended" (`live-and-replay.md`:433, which cites QL34; QL34's "Closing" bullet and the §12 row on a CLI invocation that ends with an exchange still open). The text can be read two ways for a request whose body reaches its normal end at about the moment its CLI invocation ends:

- by the subject's state: a body whose read reached its normal end (`io.EOF`) was finished, whenever the relay observed that end;
- by the relay's state: the request was finished only if the relay had accepted its body before it learned that the invocation had ended.

No case of the corpus fixes either reading, so this entry is not an erratum of a rule. The owner chose the subject's state on 2026-12-08. From pull request #60, for a CLI invocation, whose subject cannot send anything once its process group has ended, the engine treats a body that reached its normal end as finished. Such a request still open at the invocation's end is an exchange closed as QL34 closes one. A body that ended short is an `incomplete` refusal.

The same pull request reads an `incomplete` request after its invocation ended, until its connection closes, within QL32's bounds, as QL47 requires (`live-and-replay.md`:669). The refusal is marked `truncated` whenever the relay did not read the whole of what the subject sent: when a bound or the grade's end cut the read, or when the read failed for any reason other than the subject closing its side early. For a CLI invocation, a body that crosses QL32's size bound is the status 413 exchange on either side of the invocation's end. QL29's barrier is kept: the relay acknowledges a close only after the refusal is reported, and refusals keep the order in which the relay refused them (`live-and-replay.md`:769).

A server start's process outlives its window, so the relay cannot know whether a server had finished sending. For a server start, the engine keeps the relay's state: a request whose body had not reached its normal end when the window closed is an `incomplete` refusal, as before pull request #60, even if the body later crosses the size bound, though it is now read until the connection closes. For a tool call, under the barrier (`live-and-replay.md`:398), an exchange still in flight past the call's result is part of the call, so the window's close neither cuts the read nor reserves a refusal; a read error there is an `incomplete` refusal, as before. Replay decides a request whose body finished after its invocation ended as live does: it is matched first (QL57), so a request with no recorded match is `unmatched`; a foreign credential is answered with status 403 and an injected recording keeps its class; any other is closed as QL34 closes an open exchange.

Under either reading, the effect of the window was to leave checks not measured, never to pass them.
