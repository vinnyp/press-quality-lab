# Fixed texts

**What this file holds.** Every text the engine or its gateway writes to the agent under test, and every sentence the scorecard writes for a steering disclosure. The owner reads them here at ratification (plan U8). They bind byte for byte. Each text is the content of the fenced block under its heading, as UTF-8, without the block's final line feed. The framing digest covers the agent-facing texts (LS11); a change to any of them changes every condition and so starts every pool again.

**Rules the texts meet.** No agent-facing text names a tool, a set, a criterion, the subject, a test or a grade. None tells the agent to stop or to go on. The refusal reads the same for a tool outside the forwarded set and for a call past a cap (SR17).

## Agent-facing texts

### framing

The text of LS19 is this framing, then two line feeds (`0x0A 0x0A`), then the prompt's `text`.

```text
The request below comes from a user of this service. Use the tools available in this session to handle it.
```

### refusal

The `text` of the refusal result (LS21).

```text
This tool is unavailable in this session.
```

### subject_gone

The `text` of the error result for a call the subject's server can no longer answer (LS22).

```text
The tool's server has stopped. No result is available.
```

### past_bound

The `text` of the error result for a forwarded call that passed its bound (LS22).

```text
The tool did not answer within its time limit.
```

### subject_faulted

The `text` of the error result for a forwarded call whose result was malformed (LS21).

```text
The tool returned a malformed result.
```

### result_too_large

The `text` of the error result for a forwarded call whose masked result passed `result_bytes` (LS21).

```text
The tool's result was too large to return.
```

### method_not_found

The JSON-RPC `message` of the `-32601` error (LS20).

```text
Method not found
```

### invalid_request

The JSON-RPC `message` of the `-32600` error (LS20).

```text
Invalid request
```

## Scorecard disclosures

These are not part of the framing digest: the agent never sees them.

### sampling_unknown

```text
Claude Code reports no sampling settings, so every trial records sampling as unknown, and a steering baseline compares results whose sampling was unknown on both sides.
```

### cost_estimate

```text
Dollar figures are estimates at the public API's prices. Under a Claude subscription the trials are charged to the subscription's usage limits instead.
```

### data_to_model

```text
Tool results from the live account, including other people's data, are sent to Claude's model service under your subscription's terms, and the trial store keeps them until you delete them with pql steering delete-transcripts.
```

### writers_live

```text
Trials may run tools that change the live account, and tool results can carry text from other people that steers the agent toward those tools. The judge treats every trial as independent; these trials may not be.
```

### p0_until_renamed

```text
An errored trial spends the prompt's error budget, so this prompt stays not measured until its name or its condition changes.
```

### claude_code_other

```text
This prompt's pool was measured under other Claude Code versions than the one this run would use. A full pool is not measured again while its condition is unchanged.
```

### acceptable_not_forwarded

```text
None of this prompt's acceptable tools is forwarded, so every acceptable call is refused, and the agent's later calls also show how it reacts to the refusal.
```
