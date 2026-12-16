# Steering capture run and grade-subject probes, 2026-12-13

**Status:** complete on 2026-12-13. Two runs on one day, both under steering collection specification 1.0's harness profile as drafted that day.

## The capture run

- **What:** 10 trials on the synthetic steering subject (`testdata/live-subject`, form `steer`), under the Claude subscription credential, through the gateway with the server name `service` and the framing of `docs/specs/steering-collection-1.0/fixed-texts.md`, sent byte for byte. The owner approved at most 10 trials and $2 (`docs/specs/steering-collection-1.0/readings.md` §16).
- **Cost:** $0.102 reported in all.
- **Output:** the masked captures under `docs/specs/steering-collection-1.0/captures/`, checked by `scripts/check-steering-captures.py`; the raw captures stay outside the repository.
- **Findings the kit uses:**
  - Claude Code `2.1.346` ran every trial in its `default` permission mode, whatever `--permission-mode dontAsk` said: with `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB` set it forces that mode and says so on standard error. The profile no longer passes the flag (LS16).
  - The `mcp_tools` category of `get_context_usage` gave 4,330 tokens against a per-tool sum of 4,342 (LS18).
  - `initialize` names served models in `models[].resolvedModel`, and reports `current_permission_mode` (LS18, LS24).

## The grade-subject probes

- **What:** five starts of the owner's chosen grade subject's MCP server, which the owner approved with no prompt, no model call and no tool call: three direct starts that listed its tools over MCP, and two Claude Code starts that read the session report through the control protocol and sent nothing else. Neither stream held an assistant message or a `result` event.
- **Listing:** 38 tools, one page, no server instructions; the three listings were byte-identical.
- **Tokens:** 38,026 MCP tool tokens of a 40,270-token pre-prompt context in both Claude Code starts. Tool search was not enabled. Every `mcpTools` entry reported `isLoaded` `false` before the prompt, while the `mcp_tools` category counted all of them.
- **Cost reading:** a cold first request costs about $0.10 at the 5-minute cache-write price, well inside the profile's $0.50 dollar limit (LS16).
- **Credential:** the subject's server started without its API credential.
- **Output:** the masked record and listings stay outside the repository, with the subject's name.
