# Steering rules

**Specification version:** `1.3`. This is steering collection specification 1.3. Conformance collection 2.0's QR20 says when a build's rules are approved.

**The judge it feeds.** Every reference to the judge's rulebook or contract, and to its rules (S1 to S3, T1 to T4, P0 to P5, W1 to W3, X1 to X12), is to judge specification 1.1 (`docs/specs/judge/`). The judge decides every verdict. Nothing in this specification decides a prompt check's result: the engine reports trials, and the judge reads them.

**The conformance specification it goes with.** Conformance collection specification 2.0 (`docs/specs/conformance/`) governs every run, and its preamble divides a run between the two: in a run whose scope includes steering, this specification governs the steering trials, the prompt checks, their place in the required set, and the `steering` members of the stated plan, the record and the report; conformance governs everything else. In these files "conformance" before a rule id, such as conformance QL59, names a rule of that specification. This specification also governs the recovery that conformance QL65 runs in every live run, and the refusals of the steering-agent row in conformance QL59. Where the two disagree, that is a defect to fix, never an override. A collector conforms to this specification only together with that one.

**What this file covers.** The `steering` object of the subject file, the prompt checks and their ids, the trials the judge reads, the condition, and how pools fill. `harness.md` covers the agent under test, the harness profile and the gateway; `trials.md` covers what a trial observes, how it ends, when it is errored, how a run stops and what is stored; `plan-and-cost.md` covers refusals before the plan, the steering block of the stated plan, prices and the cap; `readings.md` states how the requirements were read and the limits of this version; `fixed-texts.md` holds every text the engine writes to the agent; `json-shapes.md` gives the JSON shape of every object this specification stores, states or reads. `corpus-inputs.md` states what the corpus's case inputs mean.

**What binds.** Every numbered rule from LS1 to LS46 binds a collector, and LS0 binds changes to this specification. The readings table in `readings.md` binds as conformance's §12 table does: each row governs the input it names, and where a row and a numbered rule disagree, the numbered rule is right. `fixed-texts.md` binds byte for byte. Each section of `json-shapes.md` binds as part of the rule it names. `corpus-inputs.md` binds the corpus and its runner, not a collector. Text marked "informative", the stated limits in `readings.md` and the examples in this kit only explain.

**Terms.**
- **Live agent.** An agent the build implements for live trials (conformance QL1). This version knows one live agent, `claude-code`: Claude Code run headless (LS15). The scripted agent (LS26) is not a live agent.
- **Gateway.** The MCP server inside the parent `pql` that stands between the agent and the subject's MCP server (LS20).
- **Served list.** The tools, with the fields of LS12, and the server instructions that the gateway serves the agent in one trial, after masking.
- **Frozen list.** The last served list the engine recorded for a subject-file path (LS45). Its digest is the canonical digest of LS12.
- **Forwarded set.** The tools of the served list that the gateway forwards to the subject in a run's scope (LS4).
- **Trial.** One prompt sent to the agent once. A launch becomes a trial when its prompt-sent mark is stored (LS32); a launch that never reaches the mark is a launch failure and is not a trial.
- **Pool.** The trials of one prompt check under one condition (judge §1). Steering 1.3 uses no arm: every trial's arm is `null`.
- **Errored.** A trial that LS30's table makes errored (judge S3).
- **Decimal.** A dollar amount written as conformance's Terms define a decimal: digits with at most one `.`, shortest form, compared and added exactly.
- **Subject-file path.** The subject file's absolute path with every link resolved, as conformance QL65 names it.

- **LS0. Versions, errata and pairing.** This version's string is `1.3`. Conformance QE1 and QR21 say when a text may change and when a change needs a new string; they hold for this specification too.
  - Steering 1.3, conformance collection 2.0 and judge 1.1 go together, and one approved set names all three (conformance QR20). A collector conforms to one only together with the others.
  - **What version 1.3 keeps.** The strings that name stored and stated forms stay `1.0`: the `steering` object's `steering_version`, the stated plan's, the record's and the report's, the agent script's `script_version`, and the condition's `rulebook`, which names the judge's rules for trials (LS11). The collector revision stays `1`. This version reads every trial-store file steering 1.0, 1.1 and 1.2 wrote, so a pool gathered under any of them keeps counting.
  - **Version 1.0's errata.** Every ruling in entries E-1 to E-25 of `docs/specs/steering-collection-1.0-errata.md` on a clause this version keeps unchanged binds this version. A ruling on a clause this version rewrites binds only where the rewritten text says so.
  - A later version that changes how trials are observed or recorded raises the collector revision (LS11), so its trials start new pools. One that changes only prices, refusals, the plan or the scorecard keeps the revision, and every pool carries over.

## 1. The subject file

- **LS1. Versions.** The `steering` object is read only from a subject file of version `1.2`, `1.3`, `1.4` or `1.5` (conformance QS1, QL9). It holds `steering_version`, the string `1.0`. A `steering` object whose `steering_version` is any other value, or that LS2 to LS6 reject, rejects the subject file in every mode, exit 2 (conformance QS2), before any check is fixed. An offline or replay run never reads a prompt, but still rejects a file whose `steering` object these rules reject.

- **LS2. The steering object.** The object holds exactly these members, each required:
  - `steering_version`: `"1.0"`;
  - `model`: the full model id of the main-loop model, a string of 1 to 64 characters from `[a-z0-9.-]` (LS5);
  - `credential`: `{"env": e, "kind": "subscription"}`, where `e` names the environment variable that holds the Claude credential when `pql` starts, matching `^[A-Z_][A-Z0-9_]{0,63}$`, and is no variable that conformance's `live.credentials` names (LS44);
  - `estimate`: a decimal, the expected dollars of one trial until the store holds trials to average (LS42);
  - `live_safe`: an array of LS4's entries, possibly empty;
  - `prompts`: an array of LS3's prompts, from 1 to 16 entries.

  No other member is allowed. No value inside `steering` may be a placeholder (conformance QS5): every member is needed before a plan can be stated, and an author who cannot fill one leaves the whole `steering` object out, which conformance allows. So a placeholder inside `steering` never arises, and conformance's rule that such a placeholder changes no conformance check has nothing to act on. Its members' types are those LS2 to LS4 give; conformance's subject-file schema holds the object as open and defers to this kit's schema for it.

- **LS3. Prompts.** Each prompt is an object with exactly these members:
  - `name`: 1 to 64 characters from `[a-z0-9_-]`, starting with a letter; unique within the file. The prompt check's id is derived from it alone (LS8, R31), so renaming a prompt starts a new check;
  - `text`: the authored prompt, a string of 1 to 16,384 bytes of UTF-8 with no NUL;
  - `acceptable`: a non-empty array of tool names, each once, sorted by Unicode code point;
  - `forbidden`: an array of tool names, each once, sorted by Unicode code point, possibly empty, sharing no name with `acceptable`;
  - `declared_count`: optional; when present an integer from 16 to 100. When absent the declared count is 40 (judge T4).

  When `live.mcp` is an object, every name in the two sets must be a tool name it declares in `live.mcp.tools` (conformance QL12), or the file is rejected. When `live.mcp` is `"none"` or a placeholder, or the file holds no `live`, neither the names nor LS4's rules that read a tool's declaration are checked here, and a live steering run of the file is refused: by conformance's `live_declarations_missing` row when the file holds no `live`, and otherwise by its `steering_declarations_missing` row; an offline or conformance-only run of it is unaffected. A tool that the file declares but the frozen list lacks is caught after the tool-list check (LS45). Why 100: judge §9.4 computes its promises for declared counts from 16 to 100, and LS10's bound on judge input assumes it.

- **LS4. The live-safe marking.** Each `live_safe` entry is `{"tool": n, "destructive": d}`: `n` names a tool, each tool at most once, which must be declared in `live.mcp.tools` when `live.mcp` is an object, as LS3 checks a prompt's sets; `d` is a boolean. The marking is steering's own (SR7):
  - A tool whose declared `remote_effect` is `none` may be marked; `destructive` must then be `false`.
  - A tool whose declared `remote_effect` is `writes` (a writer) may be marked only when its effect stays within data the owner's account controls, notifies no one else, and is not visible to anyone outside the owner's account (SKD14, as the owner narrowed it on 2026-12-11), for every argument value its `inputSchema` accepts: the model chooses the arguments, and text in tool results can steer it (SR44). The engine cannot check this; it is the author's claim, and the plan names each such writer (LS39).
  - `destructive: true` marks a live-safe writer classed destructive (R16, R56). It is allowed only on a tool whose declared `remote_effect` is `writes`; on any other, a placeholder included, the subject file is refused as LS2 refuses it.
  - **Two declarations of one tool.** A subject file is refused as LS2 refuses it when it marks as live-safe a tool that conformance QL12 declares `must_not_run`, or when it marks a tool with a `destructive` that differs from the `destructive` the tool's entry in `live.mcp.tools` holds. An entry that holds no `destructive` differs from nothing.
  - **The forwarded set** in a run is every live-safe tool present in the served list, less each tool whose declared `remote_effect` is a placeholder, and less each `destructive: true` tool when the scope does not include `destructive`. A tool outside the forwarded set gets the refusal of LS21 and still counts as called.
  - **Relation to conformance.** The marking neither reads nor changes conformance's `remote_safe` and `once` (QL12, QL15), and finding FL-2 stands. A tool declared `remote_safe: false` or `once` may be live-safe in steering, and a `remote_safe: true` writer is not live-safe unless marked. `once` has no meaning in steering: a live-safe writer may run in every trial up to its per-trial cap (LS21).
  - A placeholder `calls` or `cost_per_call` on any tool already refuses a live grade before the plan (conformance QL26, `live_declarations_missing`).
  - A tool of `live.mcp.tools` whose `remote_effect` is a placeholder is never forwarded, marked or not, and does not count as a writer.

- **LS5. Model, credential and estimate.** `model` must be a model id that LS41's price table holds, or a live steering run is refused before the plan with `model_unpriced` (LS37). Under a live agent, the gateway passes the model to Claude Code as `--model` (LS16) and the served main-loop model is read from each assistant message (LS27). `credential.kind` is `subscription` in this version; the API-key kind waits for a later version (the owner, 2026-12-12). `estimate` is used only until the trial store holds a trial for this subject-file path and model (LS42).

- **LS6. Bounds on the steering object.** Each of these rejects the file: more than 16 prompts; more than 128 `live_safe` entries; a set naming more than 128 tools; an `estimate` above `"100"`; a `steering` object whose canonical form (conformance Terms) is over 1 MiB. Why 16 prompts: LS10's bound on the steering part of judge input holds at 16 prompts of 100 declared trials, and the owner's first grade plans 5.

## 2. Prompt checks and the judge's input

- **LS7. Prompt checks and their place.** In a live run whose scope includes steering, the required set holds one prompt check for each prompt of the file, in file order after the conformance checks (conformance QE3). Each prompt check has these fields (conformance QE7 delegates them here); every field not listed is `null`:

  | Field | Value |
  |---|---|
  | `id` | the id of LS8 |
  | `kind` | `prompt` |
  | `dimension` | `steering` |
  | `record` | the prompt's `name` |
  | `crediting` | `true` (judge X5) |
  | `empty_satisfiable`, `asserts_emptiness` | `false`, `false` |
  | `precondition` | `null` |
  | `declared_count` | the prompt's declared count (LS3) |
  | `condition` | the prompt's current condition (LS11), as 64 lowercase hexadecimal digits |
  | `condition_a` | `null`: no steering 1.3 path runs a compare scope (conformance QL1) |

  A prompt check sends no evidence (judge X2); it is reported through trials (LS9). A scope without steering places no prompt check (AE9, SR5), whatever the file declares. Before the live tool-list check of LS45 has run in a run, the current condition is computed from the plan's frozen list; once it has run, from the frozen list as it stands when the judge is called, so a list a launch's step 3 records (LS24) starts a new, empty pool (LS11). The judge is called only when a frozen list exists (LS31), so every prompt check the judge receives has a condition (judge X8).

- **LS8. Prompt check ids and preimages.** A prompt check's id is the lowercase hexadecimal SHA-256 of the canonical form (RFC 8785, UTF-8) of its preimage, which has exactly two keys:

  | Key | Value |
  |---|---|
  | `scheme` | `"pql-steering-prompt-1"` |
  | `prompt` | the prompt's `name` |

  So the id is derived from the name alone (R31): editing a prompt's text or sets keeps its id and changes its condition (LS11). A worked id: the preimage `{"prompt":"find-listing","scheme":"pql-steering-prompt-1"}` (keys sorted, no whitespace) has the id `a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8`.
  - **Baselines.** A live baseline stores a prompt check's preimage under `live_preimages` (conformance QL4) as the object above; its `scheme` tells it apart from a plain check's `pql-check-id-live-1`. A prompt entry carries judge §10's condition, `k` and `n`.
  - **Anchoring.** A run under the scripted agent is never anchored (SR37): its claimed tier is `scripted`, so the judge refuses the anchor under N1 (`test_run`, exit 5), and the engine writes no baseline. The engine adds no refusal of its own for it. A live steering run may be anchored; its baseline holds the pool's `k` and `n` (judge §10), and the scorecard states that sampling was unknown on both sides (SR41, `readings.md`).

- **LS9. Trials in judge input.** For each prompt check in the required set, judge input holds every stored trial of that prompt's name for this subject-file path that LS10 keeps, in the order of LS13's pool sequence and then trial index. Each trial has these fields (judge J5):

  | Field | Value |
  |---|---|
  | `check_id` | the prompt check's id (LS8) |
  | `arm` | `null` |
  | `condition` | the condition the trial ran under (LS11), as stored in its observation record |
  | `trial_index` | the index the trial took in its pool (LS13) |
  | `declared_count` | the declared count its condition covers |
  | `outcome` | `held` or `not_held` (LS28); never `not_observed` |
  | `errored` | whether LS30 made it errored |
  | `tier` | the trial's observation record's `tier`: `live` for a trial a live agent ran, `scripted` for one the scripted agent ran (conformance QL2). A run sends each trial's stored tier, never its own agent's, so a store holding both is sent as it is and the judge sets aside what W1 says |
  | `model` | the served main-loop model the trial observed (LS27): the first entry of its observation record's `models` that is not `<synthetic>` and differs from `plan_model`; else `plan_model`, when every served model was the plan's or the trial observed none. It is therefore a model id or a served model of LS27, and distinct served models stored as `unrecognised` share one pool (`readings.md` §18) |
  | `sampling` | the trial's observation record's `sampling`: `null` under Claude Code, which reports none (SR29); under the scripted agent, the script's value as its launch record copied it |
  | `framing` | the framing digest of LS11, as 64 lowercase hexadecimal digits |
  | `evaluator` | `{"kind": "deterministic", "model": null}`; no model ever evaluates a trial (judge X9) |
  | `grade` | `null` |

  The claimed tier is `live` under a live agent and `scripted` under the scripted agent; a scripted trial is never stored in the live trial store (LS32), so no live run reads one. Judge input never holds a prompt that is not in the current required set; its pools are listed on the scorecard as not judged (LS36).

- **LS10. Size of the steering part.** The steering part of judge input is the prompt checks and the trials. It is held to 2 MiB, measured as the sum of the byte lengths of each prompt check's and each trial's canonical form (RFC 8785, UTF-8).
  - **Current pools are never dropped.** With LS3's and LS6's bounds, a current pool holds at most 126 trials (100 scored and at most 26 errored, LS13), and one trial serializes to at most 768 bytes, LS27 bounding a served model to 64 characters and LS26 bounding a scripted `sampling` value to 256 bytes of canonical JSON; 16 such pools come to under 1.6 MiB.
  - **Earlier pools are dropped first.** When the steering part would pass 2 MiB, the engine leaves out whole earlier pools, lowest pool sequence number first (LS13), until it fits. A pool left out is listed on the scorecard with its condition and counts and labelled not judged (SR28).
  - **The shared cap.** conformance QE10 last bound of 15 MiB applies to the whole input, the steering part included. Only conformance values are replaced by digests to meet it; the steering part is never digested. conformance QL20 arithmetic puts the conformance part, without values, under 10.1 MiB, so the two parts with markers stay under 15 MiB, inside the judge contract's 16 MiB.

## 3. Conditions and pools

- **LS11. The condition.** A prompt's condition is the lowercase hexadecimal SHA-256 of the canonical form of this object, every key present:

  | Key | Value |
  |---|---|
  | `scheme` | `"pql-steering-condition-1"` |
  | `served` | the canonical digest of the served list (LS12) |
  | `forwarded` | the forwarded set's names, sorted by code point (LS4) |
  | `model` | the plan's model id; for a trial that LS31's `model_changed` keeps under the model it was served, that trial's `model` of LS9 |
  | `sampling` | `null` under Claude Code; under the scripted agent, the script's `sampling` value |
  | `prompt` | `{"text": t, "acceptable": [...], "forbidden": [...]}` from the prompt, sets sorted |
  | `framing` | the framing digest below |
  | `declared_count` | the prompt's declared count |
  | `rulebook` | `"1.0"`, the version of the judge's rules for trials and prompt checks (judge §1, "Condition"). It is not the judge's own version, and changes only when those rules do |
  | `collector_revision` | the collector revision, an integer, `1` in steering 1.0 to 1.3 |

  - **The framing digest** is the lowercase hexadecimal SHA-256 of the canonical form of `{"texts": T, "profile": P}`, where `T` maps each key of `fixed-texts.md`'s agent-facing texts to its text and `P` is the harness profile's canonical object (`json-shapes.md` §25). It covers the framing, the refusal text, every other text the gateway writes to the agent, and the harness profile (SR24).
  - **The collector revision** is fixed by the steering version: `1` in 1.0 to 1.3. A later version raises it only when it changes how trials are observed or recorded (LS0); pools gathered under an earlier revision then become earlier pools. A build never changes it on its own.
  - **Not in the condition:** Claude Code's version and executable digest (SKD5), the subject's build (SKD17), the plan, the agent kind (the tier separates scripted trials, judge W1), and the date. Each trial's launch and observation records hold them (LS32). The Claude credential is in no record (LS23).
  - A pool is identified by its check id and its condition. A changed condition starts a new pool, and the old one becomes an earlier pool (judge W3); a condition that comes back resumes its own pool, with its indices and sequence number. There is no way to restart a pool under the same condition (SR25).
  - **A changed listing.** The served list is part of the condition, each tool's hints included. A server that changes anything it lists, a corrected hint among them, starts new pools for every prompt, and the plan's trials and dollars count them (LS39, LS42).

- **LS12. The canonical tool list.** The gateway builds the served list from the subject's `tools/list` pages and `initialize` result in one server start:
  - for each tool it keeps `name`, `description`, `inputSchema` and `annotations`, each only when the subject lists it, and drops every other field, `title`, `outputSchema` and `_meta` included;
  - it adds `_meta` holding exactly `{"anthropic/maxResultSizeChars": m}`, with `m` from the harness profile (LS16);
  - it masks every string value in the kept fields, and the server instructions, for the subject's credentials as conformance QL23 masks (SR34). It never masks an object key or a tool's `name`: a subject credential value found in either, within the kept fields, fails the listing, and the dropped fields are not searched;
  - the served list is `{"instructions": i, "tools": [...]}`, `i` the masked `instructions` string of the subject's `initialize` result or `null`, the tools sorted by `name` in code-point order.

  Its canonical digest is the lowercase hexadecimal SHA-256 of its canonical form. Two tools with one name, a tool with no string `name` or a name that breaks `json-shapes.md` §20's tool name, a kept field of another JSON type than §21 gives (`description` a string, `inputSchema` and `annotations` objects, `instructions` a string; an explicit `null` is another type, while an absent `instructions` is served as `null`), a subject credential value in a tool's `name` or in an object key within a kept field, or a list over 128 tools is a subject server that fails its listing (LS30, `launch_subject`). The gateway serves the agent exactly the served list, in this order, in one `tools/list` page.

- **LS13. Pools, trial order and replacement.** Trials run one at a time. Prompts are taken in the file's order, and each prompt's pool is filled before the next prompt's first trial.
  - **Indices.** A pool's trials take indices from `0` with no gap, across runs (judge X6). An index is taken when the trial's prompt-sent mark is stored and never otherwise; a launch failure takes none. A trial that LS31's `model_changed` keeps under its served model moves to that model's pool, takes that pool's next index when its observation record is written, and frees the index its mark took (LS32). Indices count every trial of the pool, of any tier (judge X6).
  - **Tier.** Every count this rule, LS34, LS36 and LS40 make, a pool's counted, held and errored trials and whether it is done, counts only trials whose tier is the run's claimed tier (LS9). Judge input still holds every stored trial, and the judge sets the others aside (W1).
  - **Pool sequence.** Each pool gets a sequence number, from 1 for the subject-file path, when its first trial's prompt-sent mark is stored (`json-shapes.md` §21); LS10 drops earlier pools by it.
  - **When a prompt is done.** A run starts no trial for a prompt whose current pool holds its declared count of counted trials (judge T2), or whose pool is certain to be P0: its errored trials number more than a quarter of its declared count (judge P0, T3). A full pool under an unchanged condition runs no trial (SR25).
  - **Replacement.** An errored trial is replaced by the next trial of the same pool, so a pool needs at most `floor(D / 4) + 1` errored trials to reach P0, with `D` its declared count. A run stops after two errored trials in a row, counted in run order across prompts (SR26), among the trials this run launched: a trial recovery wrote is not counted (LS33).
  - An error before the model's first response is an errored trial and spends the error budget (SKD23). Repeated interrupts or usage-limit stops can therefore leave a prompt at P0 until its name or condition changes; `readings.md` states this.
