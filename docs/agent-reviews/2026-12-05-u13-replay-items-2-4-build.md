# U13 replay items 2 to 4 build evidence

Scope: request matching, replay relay serving, identity facts and canaries. The existing set reader is retained. Command refusals, public grade/report integration and corpus parity remain for the later pass. The command front end still refuses replay until that integration lands.

The builder authored both the implementation and its tests. Each row below was mutation-checked separately in an absolute temporary directory populated with `git archive HEAD` and the declared working files. A mutant counted only when its named test failed; build failures were excluded. No commit was created.

## Verification

- Focused replay tests pass in plain and scripted builds.
- Build, vet, staticcheck, errcheck (including checked assertions) and exhaustive pass for the changed packages in plain and scripted builds.
- The dependency matrix, command dependency list, relay boundary, outcome boundary, standing boundary and process inventory checks pass. No darwin dependency list or Linux initialization list change was needed.
- New tests start no processes, so no process-test digest was added. Existing process tests run in the full package tests.
- `go test -race -count=3` passes for all six changed packages in both plain and scripted builds: `cmd/pql`, `internal/recording`, `internal/livemask`, `internal/relay`, `internal/decide` and `internal/observe`. The command, recording, decision and observation packages were rerun after the final cause and writer changes.
- `scan.sh` passes. A separate home-path, email and gitleaks scan covers all 14 changed files, including untracked files and this note; it finds no leak.
- `internal/docrefs` and the Linux initialization-task check pass.
- The judge 1.0 digest verifies. Collection 1.2 has no top-level KIT.sha256 on this branch; no specification file was edited.
- The long gate was not run, as instructed for dispatched workers.

## Mutation evidence

All 50 mutants were caught.

| Item | Sub-rule | Mutation | Test | Caught |
|---|---|---|---|---|
| 2 | invocation key | `rows := r.set.Exchanges[digest]` → `rows := r.set.Exchanges[digest]; for _, all := range r.set.Exchanges { rows=all; break }` | `TestReplayNthAndKey` | yes |
| 2 | method | `Method: request.Method` → `Method: "GET"` | `TestReplayMatchingFields` | yes |
| 2 | raw path | `path = strings.TrimPrefix(path, "/")` → `path = strings.TrimPrefix(path, "/"); if decoded,err:=url.PathUnescape(path);err==nil {path=decoded}` | `TestReplayMatchingFields` | yes |
| 2 | query plus | `url.PathUnescape(value)` → `url.QueryUnescape(value)` | `TestReplayMatchingFields` | yes |
| 2 | query sorting | `return query[i][0] < query[j][0] \|\| query[i][0] == query[j][0] && query[i][1] < query[j][1]` → `return false` | `TestReplayMatchingFields` | yes |
| 2 | body | `Body: string(body)` → `Body: ""` | `TestReplayMatchingFields` | yes |
| 2 | canonical JSON | `if value, ok := replayJSON(body); ok {` → `if value, ok := replayJSON(body); ok && false {` | `TestReplayMatchingFields` | yes |
| 2 | credential state | `result.States = append(result.States, state)` → `if state!="" { result.States = append(result.States, "absent") }` | `TestReplayCredentialStatesAndCanaries` | yes |
| 2 | nth identical | `if invocation.used[i] {` → `if invocation.used[i] && false {` | `TestReplayNthAndKey` | yes |
| 2 | canary replacement | `if canaries {` → `if canaries && false {` | `TestReplayCredentialStatesAndCanaries` | yes |
| 2 | volatile query | `ignored[name] = true` → `ignored[name] = false` | `TestReplayVolatileAndPerGrade` | yes |
| 2 | volatile path | `segments[n] = "{VOLATILE}"` → `segments[n] = segments[n]` | `TestReplayVolatileAndPerGrade` | yes |
| 2 | volatile body | `value = removeReplayPart(value, pointer)` → `if pointer=="" { value = removeReplayPart(value, pointer) }` | `TestReplayVolatileAndPerGrade` | yes |
| 2 | query credential removal | `ignored[c.Query] = true` → `ignored[c.Query] = false` | `TestReplayCredentialStatesAndCanaries` | yes |
| 3 | replay class | `response.Class = replayString(row["class"])` → `response.Class = "answered"` | `TestReplayResponseShape` | yes |
| 3 | replay status | `response.Status = int(n)` → `response.Status = int(n)+1` | `TestReplayResponseShape` | yes |
| 3 | binary body | `return b` → `return []byte(string(b[:0])+text)` | `TestReplayResponseShape` | yes |
| 3 | encoding header | `delete(response.Headers, "content-encoding")` → `delete(response.Headers, "absent-header")` | `TestReplayResponseShape` | yes |
| 3 | body length | `strconv.Itoa(len(response.Body))` → `strconv.Itoa(len(response.Body)+1)` | `TestReplayResponseShape` | yes |
| 3 | ordinary headers | `if !replayKeptHeader(name, policy) {` → `if !replayKeptHeader(name, policy) && false {` | `TestReplayResponseShape` | yes |
| 3 | kept headers | `names = append(names, policy.Kept...)` → `names = append(names, []string{}...)` | `TestReplayDeclaredResponseHeaders` | yes |
| 3 | issued headers | `names = append(names, policy.ResponseCredentials...)` → `names = append(names, []string{}...)` | `TestReplayDeclaredResponseHeaders` | yes |
| 3 | declared headers | `names = append(names, policy.Declared...)` → `names = append(names, []string{}...)` | `TestReplayDeclaredResponseHeaders` | yes |
| 3 | redirect origin | `replayString(location["original"])` → `replayString(location["rewritten"])` | `TestReplayResponseShape` | yes |
| 3 | bound cause | `if response.Closed == "bound" {` → `if response.Closed == "bound" && false {` | `TestReplayResponseShape` | yes |
| 4 | reserved ordinal | `m.next++` → `m.next += 0` | `TestReplayOrdinalsAndForms` | yes |
| 2 | per-grade forms | `matches := m.candidates(text)` → `matches := m.candidates("")` | `TestReplayBasicAndPerGrade` | yes |
| 4 | identity | `&& !set.LoopbackIdentity()` → `&& !set.LoopbackIdentity() && false` | `TestReplayConfigCanariesAndIdentity` | yes |
| 4 | canaries no real binding | `value, err := liveCredentialCanary(liveObject(c["form"]), stream, name)` → `value, err := liveCredentialCanary(liveObject(c["form"]), stream, name); if name=="SYNTH_SECRET" {value="caller-value"}` | `TestReplayConfigCanariesAndIdentity` | yes |
| 4 | short bad-key arm | `if !replay \|\| replayBadKeysPlaced(p) {` → `if true {` | `TestReplayShortFormReservesBadOrdinal` | yes |
| 3 | unmatched cause | `if x.Class == "unmatched" {` → `if x.Class == "unmatched" && false {` | `TestReplayExchangeDecisions` | yes |
| 3 | bound decision | `if run.Live.ExchangeBound {` → `if run.Live.ExchangeBound && false {` | `TestReplayExchangeDecisions` | yes |
| 3 | foreign decision | `if x.Class == "foreign" {` → `if x.Class == "foreign" && false {` | `TestReplayExchangeDecisions` | yes |
| 3 | matching before injection | `if h.cfg.Mode == "replay" {` → `if h.cfg.Mode == "replay" && false {` | `TestReplayMatchedServing` | yes |
| 3 | foreign after match | `if ci.Foreign {` → `if ci.Foreign && false {` | `TestReplayMatchedServing` | yes |
| 2 | writer pinned value | `if !exists {` → `if !exists \|\| exists {` | `TestReplayWriterArguments` | yes |
| 2 | writer cache | `value := values[digest]` → `value := ""` | `TestReplayWriterArguments` | yes |
| 2 | writer actual argument | `words[i] = flag + "=" + value` → `words[i] = word` | `TestReplayWriterArguments` | yes |
| 4 | bad-key placement | `values[c.Env] = c.BadValues[0]` → `values[c.Env] = c.Values[0]` | `TestReplayCredentialPlacement` | yes |
| 3 | derived refusal playback | `if response.Class == "remote-refused" {` → `if response.Class == "remote-refused" && false {` | `TestReplayResponseShape` | yes |
| 3 | derived refusal decision | `if x.Cause == "derived_credential_refused" {` → `if x.Cause == "derived_credential_refused" && false {` | `TestReplayDerivedRefusal` | yes |
| 3 | bound source attribution | `facts.ExchangeBound = inputs.ExchangeBounds[id]` → `facts.ExchangeBound = inputs.ExchangeBounds["other"]` | `TestReplayBoundFacts` | yes |
| 2 | literal non-JCS body | `Body: string(body)` → `Body: strings.TrimSpace(string(body))` | `TestReplayNonJCSBodies` | yes |
| 2 | server volatile isolation | `if policy.Key["kind"] != "server_start" {` → `if true {` | `TestReplayInvocationKinds` | yes |
| 2 | credential declaration changes | `state := "absent"` → `state := "other"` | `TestReplayChangedCredentialDeclaration` | yes |
| 3 | no-response closure | `if response.Status == 0 {` → `if response.Status < 0 {` | `TestReplayMatchedServing` | yes |
| 3 | unmatched status | `respond(503, []byte("pql: not recorded"))` → `respond(200, []byte("pql: not recorded"))` | `TestReplayMatchedServing` | yes |
| 4 | loopback identity fact | `facts["loopback_identity"] == true` → `true` | `TestReplayIdentityFacts` | yes |
| 4 | synthetic credential fact | `facts["synthetic_credentials"] == true` → `true` | `TestReplayIdentityFacts` | yes |
| 3 | exchange bound seam ignored | `if !strings.HasPrefix(seam, "exchange-bound=") {` → `if true {` | `TestReplayIgnoresExchangeBoundSeam` | yes |

## Limits

The tests exercise the matcher, playback wire shape, relay handler and source policies without starting a new subject process. The source constructor shares the live launcher and relay client, and registers the replay matcher through RelayStore.Playback. End-to-end replay grades, report fields, refusal ordering, MCP execution and corpus parity belong to the subsequent integration pass.

Mutation testing exposed two test gaps: removing query credential filtering initially left the matching test green, and the foreign-response fixture initially supplied the same 403 the handler was meant to produce. The first test now varies the recorded location mask while retaining its supplied state; the second returns a recorded 200 and requires the relay to override it after matching. A dependency check also caught net/http entering the launcher through recording code; playback now uses a JSON header map, and the release dependency checks pass.
