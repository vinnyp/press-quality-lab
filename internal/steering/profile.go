package steering

import "github.com/vinnyp/press-quality-lab/internal/strictjson"

// Texts returns the agent-facing texts sealed by steering 1.0.
func Texts() strictjson.Object {
	return strictjson.Object{
		"framing":          "The request below comes from a user of this service. Use the tools available in this session to handle it.",
		"refusal":          "This tool is unavailable in this session.",
		"subject_gone":     "The tool's server has stopped. No result is available.",
		"past_bound":       "The tool did not answer within its time limit.",
		"subject_faulted":  "The tool returned a malformed result.",
		"result_too_large": "The tool's result was too large to return.",
		"method_not_found": "Method not found", "invalid_request": "Invalid request",
	}
}

// Profile returns the canonical placeholder profile of steering 1.0.
func Profile() strictjson.Object {
	p := strictjson.Object{"server_name": "service", "protocol": "2025-11-25", "dollar_limit": "0.5"}
	for key, value := range map[string]int{"turn_limit": 12, "trial_timeout_seconds": 1200, "per_tool_cap_read": 8, "per_tool_cap_write": 2, "all_tools_cap": 24, "call_bound_seconds": 30, "result_size_chars": 65536, "result_bytes": 1048576, "frame_bytes": 2097152, "max_retries": 2, "hello_seconds": 30, "connect_seconds": 30, "status_poll_ms": 250} {
		p[key] = number(value)
	}
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--strict-mcp-config", "--mcp-config", "{mcp_config}", "--tools", "", "--allowedTools", ServiceToolPrefix + "*", "--setting-sources", "", "--max-turns", "12", "--max-budget-usd", "0.5", "--model", "{model}"}
	a := strictjson.Array{}
	for _, v := range args {
		a = append(a, v)
	}
	p["arguments"] = a
	p["environment"] = strictjson.Object{"HOME": "{home}", "CLAUDE_CONFIG_DIR": "{config}", "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "CLAUDE_CODE_OAUTH_TOKEN": "{credential}", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB": "1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS": "1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "ENABLE_TOOL_SEARCH": "false", "MCP_PROTOCOL_NEGOTIATION": "legacy", "CLAUDE_CODE_MAX_RETRIES": "2", "DISABLE_AUTOUPDATER": "1", "DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
	return p
}
