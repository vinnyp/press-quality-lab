#!/usr/bin/env python3
"""Check the steering kit's tracked Claude Code captures before they are trusted.

Every capture under docs/specs/steering-collection-1.0/captures/ is Claude Code output
with every account and session value replaced by a fixed placeholder. This check fails on:

1. an event whose (type, subtype) or control reply kind is outside the closed allowlist,
   or a key path outside that kind's closed list: a new Claude Code field fails here until
   it is reviewed and added;
2. a placeholder field whose value is not its placeholder;
3. a string that holds a machine or home path, an email address, a uuid that is not a
   placeholder, an Anthropic token prefix, or a long base64 or hex run;
4. a capture folder, meta.json or index.json of the wrong shape, or a probe capture that
   the probe record of 2026-12-13 does not list.

Usage: check-steering-captures.py [captures-dir]
"""

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_DIR = ROOT / "docs" / "specs" / "steering-collection-1.0" / "captures"

# The ten trials of the capture run of 2026-12-13 (owner-approved, 10 trials, $2 cap).
PROBE_RECORD = frozenset((
    "t01-task", "t02-refusal", "t03-tool-error", "t04-parallel", "t05-turn-limit",
    "t06-no-call", "t07-mixed", "t08-turn-limit", "t09-task-repeat", "t10-decline",
))

SESSION = "00000000-0000-4000-8000-000000000000"
TIME = "2026-01-01T00:00:00.000Z"
ACCOUNT = {"apiProvider": "firstParty", "tokenSource": "synthetic"}
RATE_LIMIT = {"status": "allowed", "resetsAt": 0, "rateLimitType": None, "overageStatus": None,
              "overageDisabledReason": None, "isUsingOverage": None, "unifiedWindows": None}
# A derived capture may show the account's limit being reached (trials.md, usage_limit): the
# one other value rate_limit_info may take, and only where meta.json's edits name the event.
RATE_LIMIT_REJECTED = dict(RATE_LIMIT, status="rejected", rateLimitType="five_hour")
REJECTED_EVENT_EDIT = "rate_limit_event"
HELPER_COMMAND = "/run/pql/helper"
HELPER_ARGS = {"--socket": "/run/pql/helper.sock", "--token": "token_synthetic",
               "--environment-names": "/run/pql/environment-names.json"}

UUID_PLACEHOLDER = re.compile(r"00000000-0000-4000-8000-[0-9]{12}")
TOOLU = re.compile(r"toolu_synthetic_[0-9]{4}")
REQ = re.compile(r"req_synthetic_[0-9]{4}")
MSG = re.compile(r"msg_synthetic_[0-9]{4}")
CONTROL_ID = re.compile(r"control_synthetic_[0-9]{4}")

EVENT_KINDS = frozenset((
    ("assistant", None), ("user", None), ("rate_limit_event", None),
    ("system", "init"), ("system", "thinking_tokens"), ("system", "api_retry"),
    ("result", "success"), ("result", "error_max_turns"), ("result", "error_max_budget_usd"),
    ("result", "error_during_execution"),
))
CONTROL_KINDS = ("initialize", "mcp_status", "get_context_usage")

# Keys whose members are names chosen at run time (model names, agent types): any member
# name is allowed, and the paths below them use "*".
OPEN_MEMBERS = frozenset(("modelUsage", "model_usage_since_last_result", "by_type"))
# A tool call's input is the model's own argument object: its keys are not Claude Code
# fields, so only its strings are scanned.
OPAQUE = frozenset(("message.content[].input",))

# Fixed placeholders, by key path, for stream events and control replies.
STREAM_FIXED = {
    "session_id": SESSION, "timestamp": TIME, "written_at": TIME,
    "cwd": "/work", "original_cwd": "/work", "messaging_socket_path": "/run/pql/socket",
    "additional_directories": [], "plugins": [], "skills": [], "apiKeySource": "none",
    "rate_limit_info": RATE_LIMIT, "message.content[].signature": "sig_synthetic",
}
STREAM_PATTERNS = {
    "uuid": (UUID_PLACEHOLDER,),
    "parent_tool_use_id": (None, TOOLU),
    "request_id": (REQ,),
    "message.id": (MSG, UUID_PLACEHOLDER),
    "message.content[].id": (TOOLU,),
    "message.content[].tool_use_id": (TOOLU,),
    "tool_use_meta[].id": (TOOLU,),
    "tool_result_meta[].id": (TOOLU,),
}
CONTROL_FIXED = {
    "response.response.account": ACCOUNT,
    "response.response.pid": 1,
    "response.response.user_output_styles_dir": "/run/pql/config/output-styles",
    "response.response.mcpServers[].config.command": HELPER_COMMAND,
}
CONTROL_PATTERNS = {"response.request_id": (CONTROL_ID,)}

# Runs of 20 or more base64 characters that hold both a letter and a digit, reviewed as
# Claude Code field names rather than secrets.
KNOWN_RUNS = frozenset(("cacheCreationEphemeral1hInputTokens", "cacheCreationEphemeral5mInputTokens"))

# Reviewed protocol names and the synthetic probe command now matched by base64url.
KNOWN_RUNS |= frozenset((
    'CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=0',
    'ask_user_question_unanswered_v1',
    'draft_activity_no_model_request_v1',
    'ephemeral_1h_input_tokens',
    'ephemeral_5m_input_tokens',
    'file_attachments_keep_existing_v1',
    'get_usage_detached_v1',
    'interrupt_cancel_queued_v1',
    'interrupt_receipt_v1',
    'interrupt_requeue_taken_v1',
    'interrupt_send_now_v1',
    'lifecycle_wakeup_source_v1',
    'mcp_call_check_permissions_v1',
    'mcp_call_result_not_for_model_v1',
    'mcp_call_soft_error_result_v1',
    'mcp_read_resource_v1',
    'reload_plugins_refuse_if_busy_v1',
    'request_marker_lists_v1',
    'rewind_replaces_restart_v1',
    'side_question_hooks_v1',
    'side_question_message_v1',
    'voice_call_talk_line_v1',
    'withdrawn_files_note_v2',
))

# The bracketed letters keep this pattern from matching itself in the repository scan.
MACHINE_PATH = re.compile(r"/Use[r]s/|/ho[m]e/|/roo[t]/|/priva[t]e/|/var/folder[s]/|/tm[p]/|[A-Za-z]:\\Use[r]s\\")
EMAIL = re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}")
ANY_UUID = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}")
TOKEN_PREFIX = re.compile(r"sk-ant-", re.IGNORECASE)
BASE64_RUN = re.compile(r"[A-Za-z0-9+/=_-]{20,}")
# Tool names produced by the 48-tool synthetic steering form.
SYNTHETIC_TOOLS = frozenset(("echo_result", "echo_error", "write_item", "destroy_item",
                            "exit_mid_call", "hang")) | frozenset(
    f"synthetic_{index:06d}" for index in range(6, 48))
SERVICE_TOOLS = frozenset("mcp__service__" + name for name in SYNTHETIC_TOOLS)

HEX_RUN = re.compile(r"[0-9a-fA-F]{16,}")

META_KEYS = ("source", "probe_trial", "derived_from", "claude_code", "stream_end", "exit_code",
             "non_json_lines", "stderr", "note", "edits")
CAPTURE_FILES = frozenset(("meta.json", "stream.jsonl", "control.jsonl"))
CLAUDE_CODE_VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+ \(Claude Code\)")


def _paths(text):
    return frozenset(text.split())


STREAM_KEYS = {
    'assistant': _paths("""
        message message.container message.content message.content[].caller message.content[].caller.type
        message.content[].id message.content[].input message.content[].name message.content[].signature
        message.content[].text message.content[].thinking message.content[].type
        message.context_management message.diagnostics message.id message.input_transformations
        message.model message.role message.stop_details message.stop_reason message.stop_sequence
        message.type message.usage message.usage.cache_creation
        message.usage.cache_creation.ephemeral_1h_input_tokens
        message.usage.cache_creation.ephemeral_5m_input_tokens message.usage.cache_creation_input_tokens
        message.usage.cache_read_input_tokens message.usage.fallback_credit message.usage.inference_geo
        message.usage.input_tokens message.usage.iterations message.usage.output_tokens
        message.usage.output_tokens_details message.usage.server_tool_use
        message.usage.server_tool_use.web_fetch_requests
        message.usage.server_tool_use.web_search_requests message.usage.service_tier message.usage.speed
        parent_tool_use_id request_id session_id thinking_display thinking_duration_ms timestamp
        tool_use_meta tool_use_meta[].display_name tool_use_meta[].id
        tool_use_meta[].server_display_name tool_use_meta[].tool_name type uuid
    """),
    'rate_limit_event': _paths("""
        rate_limit_info rate_limit_info.isUsingOverage rate_limit_info.overageDisabledReason
        rate_limit_info.overageStatus rate_limit_info.rateLimitType rate_limit_info.resetsAt
        rate_limit_info.status rate_limit_info.unifiedWindows session_id type uuid written_at
    """),
    'result': _paths("""
        api_error_status duration_api_ms duration_ms errors fast_mode_disabled_reason fast_mode_state
        first_content_frame_ms is_error modelUsage modelUsage.*
        modelUsage.*.cacheCreationEphemeral1hInputTokens
        modelUsage.*.cacheCreationEphemeral5mInputTokens modelUsage.*.cacheCreationInputTokens
        modelUsage.*.cacheReadInputTokens modelUsage.*.canonicalModel modelUsage.*.contextWindow
        modelUsage.*.costBasis modelUsage.*.costUSD modelUsage.*.inputTokens
        modelUsage.*.maxOutputTokens modelUsage.*.outputTokens modelUsage.*.provider
        modelUsage.*.thinkingTokens modelUsage.*.webSearchRequests model_usage_since_last_result
        model_usage_since_last_result.*
        model_usage_since_last_result.*.cacheCreationEphemeral1hInputTokens
        model_usage_since_last_result.*.cacheCreationEphemeral5mInputTokens
        model_usage_since_last_result.*.cacheCreationInputTokens
        model_usage_since_last_result.*.cacheReadInputTokens
        model_usage_since_last_result.*.canonicalModel model_usage_since_last_result.*.contextWindow
        model_usage_since_last_result.*.costBasis model_usage_since_last_result.*.costUSD
        model_usage_since_last_result.*.inputTokens model_usage_since_last_result.*.maxOutputTokens
        model_usage_since_last_result.*.outputTokens model_usage_since_last_result.*.provider
        model_usage_since_last_result.*.thinkingTokens model_usage_since_last_result.*.webSearchRequests
        num_turns permission_denials queued_turn_count result result_index safety_stops session_id
        stop_reason subagent_stats subagent_stats.by_type subagent_stats.completed subagent_stats.failed
        subagent_stats.killed subagent_stats.killed.parent subagent_stats.killed.system
        subagent_stats.killed.user subagent_stats.max_depth subagent_stats.refused
        subagent_stats.refused.budget subagent_stats.refused.concurrency_limit
        subagent_stats.refused.depth_limit subagent_stats.requested subagent_stats.requested.background
        subagent_stats.requested.foreground subagent_stats.requested.unset subagent_stats.spawned
        subagent_stats.spawned_by_subagents subagent_stats.started_in_background subtype terminal_reason
        time_to_request_ms total_cost_usd ttft_ms ttft_stream_ms type usage usage.cache_creation
        usage.cache_creation.ephemeral_1h_input_tokens usage.cache_creation.ephemeral_5m_input_tokens
        usage.cache_creation_input_tokens usage.cache_read_input_tokens usage.fallback_credit
        usage.inference_geo usage.input_tokens usage.iterations usage.output_tokens
        usage.output_tokens_details usage.output_tokens_details.thinking_tokens usage.server_tool_use
        usage.server_tool_use.web_fetch_requests usage.server_tool_use.web_search_requests
        usage.service_tier usage.speed uuid written_at
    """),
    'system': _paths("""
        additional_directories agents analytics_disabled apiKeySource attempt auto_mode_off_by
        capabilities claude_code_version cwd error error_status estimated_tokens estimated_tokens_delta
        fast_mode_disabled_reason fast_mode_state max_retries mcp_servers mcp_servers[].name
        mcp_servers[].source mcp_servers[].status messaging_socket_path model original_cwd output_style
        per_turn_effort_active permissionMode plugins product_feedback_disabled retry_delay_ms
        sandbox_enabled served_by_anthropic session_id skills slash_commands subtype
        terminal_slash_commands tools type ultrathink_available ultrathink_typed_raises uuid view_mode
        written_at
    """),
    'user': _paths("""
        message message.content message.content[].content message.content[].content[].text
        message.content[].content[].type message.content[].is_error message.content[].tool_use_id
        message.content[].type message.role parent_tool_use_id session_id timestamp tool_result_meta
        tool_result_meta[].id tool_result_meta[].mcp_error_source tool_result_meta[].permission_decision
        tool_result_meta[].permission_decision.decision
        tool_result_meta[].permission_decision.reason_type tool_result_meta[].permission_decision.source
        tool_use_result tool_use_result[].text tool_use_result[].type type uuid
    """),
}

CONTROL_KEYS = {
    'get_context_usage': _paths("""
        response response.request_id response.response response.response.agents
        response.response.apiUsage response.response.autoCompactThreshold
        response.response.autoWindowAhead response.response.autocompactSource
        response.response.categories response.response.categories[].color
        response.response.categories[].id response.response.categories[].kind
        response.response.categories[].name response.response.categories[].tokens
        response.response.gridRows response.response.gridRows[][].categoryName
        response.response.gridRows[][].color response.response.gridRows[][].isFilled
        response.response.gridRows[][].percentage response.response.gridRows[][].squareFullness
        response.response.gridRows[][].tokens response.response.isAutoCompactEnabled
        response.response.maxTokens response.response.mcpInstructions response.response.mcpTools
        response.response.mcpTools[].isLoaded response.response.mcpTools[].name
        response.response.mcpTools[].serverName response.response.mcpTools[].tokens
        response.response.memoryFiles response.response.messageBreakdown
        response.response.messageBreakdown.assistantMessageTokens
        response.response.messageBreakdown.attachmentTokens
        response.response.messageBreakdown.attachmentsByType
        response.response.messageBreakdown.redirectedContextTokens
        response.response.messageBreakdown.toolCallTokens
        response.response.messageBreakdown.toolCallsByType
        response.response.messageBreakdown.toolResultTokens
        response.response.messageBreakdown.unattributedTokens
        response.response.messageBreakdown.userMessageTokens response.response.model
        response.response.percentage response.response.rawMaxTokens response.response.toolSearch
        response.response.toolSearch.enabled response.response.toolSearch.mode
        response.response.toolSearch.reason response.response.totalTokens response.subtype type
    """),
    'initialize': _paths("""
        response response.pending_permission_requests response.pending_user_dialog_requests
        response.request_id response.response response.response.account
        response.response.account.apiProvider response.response.account.tokenSource
        response.response.agents response.response.agents[].description response.response.agents[].model
        response.response.agents[].name response.response.analytics_disabled
        response.response.available_output_styles response.response.capabilities
        response.response.claude_code_version response.response.commands
        response.response.commands[].aliases response.response.commands[].argumentHint
        response.response.commands[].builtin response.response.commands[].description
        response.response.commands[].descriptionEnding response.response.commands[].hostLineRunsOwn
        response.response.commands[].menuDescription response.response.commands[].name
        response.response.current_permission_mode response.response.fast_mode_disabled_reason
        response.response.fast_mode_state response.response.feedback_mode
        response.response.feedback_mode.kind response.response.hook_on_failure_supported
        response.response.hooks_when_unanswered_kept response.response.ide_rc_auto_enable_gate
        response.response.models response.response.models[].description
        response.response.models[].displayName response.response.models[].resolvedModel
        response.response.models[].supportedEffortLevels
        response.response.models[].supportsAdaptiveThinking response.response.models[].supportsAutoMode
        response.response.models[].supportsEffort response.response.models[].supportsFastMode
        response.response.models[].supportsThinkingOff response.response.models[].value
        response.response.other_hook_ask_outranks_host response.response.output_style
        response.response.pid response.response.remote_control_auto_connect_default
        response.response.remote_control_auto_enable response.response.remote_control_auto_on_by_default
        response.response.remote_control_available response.response.sandbox_enabled
        response.response.session_state response.response.user_output_styles_dir
        response.response.work_in_flight response.response.work_in_flight.background_tasks
        response.response.work_in_flight.busy response.response.work_in_flight.session_crons
        response.subtype type
    """),
    'mcp_status': _paths("""
        response response.request_id response.response response.response.mcpServers
        response.response.mcpServers[].config response.response.mcpServers[].config.args
        response.response.mcpServers[].config.command response.response.mcpServers[].config.type
        response.response.mcpServers[].name response.response.mcpServers[].scope
        response.response.mcpServers[].serverInfo response.response.mcpServers[].serverInfo.name
        response.response.mcpServers[].serverInfo.version response.response.mcpServers[].source
        response.response.mcpServers[].status response.response.mcpServers[].tools
        response.response.mcpServers[].tools[].annotations
        response.response.mcpServers[].tools[].annotations.destructive
        response.response.mcpServers[].tools[].annotations.readOnly
        response.response.mcpServers[].tools[].name response.response.mcpServers[].transport
        response.subtype type
    """),
}



def scan_string(where, text, errors):
    """Rule 3: values that must never reach a tracked capture."""
    if MACHINE_PATH.search(text):
        errors.append(f"{where}: machine or home path")
    if EMAIL.search(text):
        errors.append(f"{where}: email address")
    for match in ANY_UUID.finditer(text):
        if not UUID_PLACEHOLDER.fullmatch(match.group(0)):
            errors.append(f"{where}: uuid that is not a placeholder")
    if TOKEN_PREFIX.search(text):
        errors.append(f"{where}: token prefix")
    for match in BASE64_RUN.finditer(text):
        run = match.group(0)
        if run not in KNOWN_RUNS and run not in SERVICE_TOOLS and not any(
                pattern.fullmatch(run) for pattern in (UUID_PLACEHOLDER, TOOLU, REQ, MSG, CONTROL_ID)) and re.search(r"[0-9]", run) and re.search(r"[A-Za-z]", run):
            errors.append(f"{where}: long base64 run")
    for match in HEX_RUN.finditer(text):
        if re.search(r"[A-Fa-f]", match.group(0)):
            errors.append(f"{where}: long hex run")


def scan_all(value, where, errors):
    if isinstance(value, str):
        scan_string(where, value, errors)
    elif isinstance(value, dict):
        for key, item in value.items():
            scan_string(where, key, errors)
            scan_all(item, where, errors)
    elif isinstance(value, list):
        for item in value:
            scan_all(item, where, errors)


def same(a, b):
    return json.dumps(a, sort_keys=True) == json.dumps(b, sort_keys=True)


def matches(value, choices):
    for choice in choices:
        if choice is None and value is None:
            return True
        if choice is not None and isinstance(value, str) and choice.fullmatch(value):
            return True
    return False


def walk(value, path, rules, where, errors):
    """Rules 1 and 2 on one parsed event; rule 3 on every string and key in it."""
    allowed, fixed, patterns = rules
    if path in fixed and not any(same(value, choice) for choice in (fixed[path] if isinstance(fixed[path], tuple) else (fixed[path],))):
        errors.append(f"{where}: {path} is not its placeholder")
    if path in ("tools[]", "message.content[].name", "tool_use_meta[].tool_name",
                "permission_denials[].tool_name", "response.response.mcpServers[].tools[].name"):
        names = SYNTHETIC_TOOLS if path.startswith("response.") or path == "tool_use_meta[].tool_name" else SERVICE_TOOLS
        if not isinstance(value, str) or value not in names:
            errors.append(f"{where}: {path} tool name is not synthetic")
    if path in patterns and not matches(value, patterns[path]):
        errors.append(f"{where}: {path} is not its placeholder")
    if isinstance(value, dict):
        last = path.rsplit(".", 1)[-1]
        for key, item in value.items():
            scan_string(where, key, errors)
            name = "*" if last in OPEN_MEMBERS else key
            child = name if not path else path + "." + name
            if child not in allowed:
                errors.append(f"{where}: unknown key {child}")
                scan_all(item, where, errors)
            elif child in OPAQUE:
                scan_all(item, where, errors)
            else:
                walk(item, child, rules, where, errors)
    elif isinstance(value, list):
        for item in value:
            walk(item, path + "[]", rules, where, errors)
    elif isinstance(value, str):
        scan_string(where, value, errors)


def read_lines(path, errors):
    try:
        text = path.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        errors.append(f"{path.name}: unreadable ({exc.__class__.__name__})")
        return None
    if text and not text.endswith("\n"):
        errors.append(f"{path.name}: does not end with a line feed")
    return text.splitlines()


def stream_fixed(meta):
    """The stream placeholders for one capture: a tuple value lists the values allowed."""
    if meta and meta["source"] == "derived" and any(REJECTED_EVENT_EDIT in edit for edit in meta["edits"]):
        return dict(STREAM_FIXED, rate_limit_info=(RATE_LIMIT, RATE_LIMIT_REJECTED))
    return STREAM_FIXED


def check_stream(cid, path, non_json, errors, fixed=STREAM_FIXED):
    """Returns whether the stream holds a result event, or None if unreadable."""
    lines = read_lines(path, errors)
    if lines is None:
        return None
    if not lines:
        errors.append(f"{cid}/stream.jsonl: empty")
    has_result = False
    unparsed = []
    for number, line in enumerate(lines, 1):
        where = f"{cid}/stream.jsonl:{number}"
        try:
            event = json.loads(line)
        except ValueError:
            unparsed.append(number)
            scan_string(where, line, errors)
            continue
        if not isinstance(event, dict):
            errors.append(f"{where}: not a JSON object")
            scan_all(event, where, errors)
            continue
        kind = (event.get("type"), event.get("subtype"))
        if kind not in EVENT_KINDS:
            errors.append(f"{where}: event kind {kind} is not in the allowlist")
            scan_all(event, where, errors)
            continue
        if event["type"] == "result":
            has_result = True
            if number != len(lines):
                errors.append(f"{where}: result event is not the last line")
        walk(event, "", (STREAM_KEYS[event["type"]], fixed, STREAM_PATTERNS), where, errors)
    if unparsed != non_json:
        errors.append(f"{cid}/stream.jsonl: lines that are not JSON {unparsed}, meta.json lists {non_json}")
    return has_result


def check_control(cid, path, errors):
    lines = read_lines(path, errors)
    if lines is None:
        return
    if not lines:
        errors.append(f"{cid}/control.jsonl: empty")
    for number, line in enumerate(lines, 1):
        where = f"{cid}/control.jsonl:{number}"
        try:
            row = json.loads(line)
        except ValueError:
            errors.append(f"{where}: not JSON")
            scan_string(where, line, errors)
            continue
        if not isinstance(row, dict) or set(row) != {"request", "response"} or row["request"] not in CONTROL_KINDS:
            errors.append(f"{where}: a control row is {{\"request\": one of {list(CONTROL_KINDS)}, \"response\": ...}}")
            scan_all(row, where, errors)
            continue
        reply = row["response"]
        if not isinstance(reply, dict) or reply.get("type") != "control_response":
            errors.append(f"{where}: response is not a control_response event")
            scan_all(reply, where, errors)
            continue
        walk(reply, "", (CONTROL_KEYS[row["request"]], CONTROL_FIXED, CONTROL_PATTERNS), where, errors)
        outer = reply.get("response")
        body = outer.get("response") if isinstance(outer, dict) else None
        servers = body.get("mcpServers") if isinstance(body, dict) else None
        for server in servers if isinstance(servers, list) else []:
            config = server.get("config") if isinstance(server, dict) else None
            args = config.get("args") if isinstance(config, dict) else None
            args = args if isinstance(args, list) else []
            for index, arg in enumerate(args):
                if arg in HELPER_ARGS and (index + 1 >= len(args) or args[index + 1] != HELPER_ARGS[arg]):
                    errors.append(f"{where}: helper argument {arg} is not its placeholder")


def check_meta(cid, folder, errors):
    where = f"{cid}/meta.json"
    try:
        meta = json.loads((folder / "meta.json").read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, ValueError):
        errors.append(f"{where}: missing or not JSON")
        return None
    if not isinstance(meta, dict) or set(meta) != set(META_KEYS):
        errors.append(f"{where}: keys must be exactly {list(META_KEYS)}")
        scan_all(meta, where, errors)
        return None
    scan_all(meta, where, errors)
    bad = []
    if meta["source"] == "probe":
        if meta["probe_trial"] != cid or cid not in PROBE_RECORD:
            bad.append("a probe capture is named for a trial of the probe record")
        if meta["derived_from"] is not None or meta["edits"] != [] or meta["non_json_lines"] != []:
            bad.append("a probe capture has no derived_from, edits or non-JSON lines")
    elif meta["source"] == "derived":
        if not cid.startswith("derived-") or meta["probe_trial"] is not None:
            bad.append("a derived capture is named derived-* and has no probe_trial")
        if meta["derived_from"] not in PROBE_RECORD or not (folder.parent / str(meta["derived_from"])).is_dir():
            bad.append("derived_from names a probe capture that is present")
        if not isinstance(meta["edits"], list) or not meta["edits"] or not all(isinstance(e, str) and e for e in meta["edits"]):
            bad.append("edits lists every change made to the source")
    else:
        bad.append("source is probe or derived")
    if not isinstance(meta["claude_code"], str) or not CLAUDE_CODE_VERSION.fullmatch(meta["claude_code"]):
        bad.append("claude_code is a Claude Code version line")
    if meta["stream_end"] not in ("result", "exit", "never"):
        bad.append("stream_end is result, exit or never")
    elif (meta["stream_end"] == "never") != (meta["exit_code"] is None):
        bad.append("exit_code is null exactly when stream_end is never")
    if meta["exit_code"] is not None and (not isinstance(meta["exit_code"], int) or isinstance(meta["exit_code"], bool)):
        bad.append("exit_code is an integer or null")
    lines = meta["non_json_lines"]
    if not isinstance(lines, list) or not all(isinstance(n, int) and not isinstance(n, bool) and n > 0 for n in lines) or lines != sorted(set(lines)):
        bad.append("non_json_lines is a sorted list of line numbers")
    if not isinstance(meta["stderr"], str) or not isinstance(meta["note"], str) or not meta["note"]:
        bad.append("stderr and note are strings, note not empty")
    errors.extend(f"{where}: {message}" for message in bad)
    return None if bad else meta


def check(directory):
    """Every finding for the captures folder; an empty list means it passed."""
    directory = Path(directory)
    errors = []
    if not directory.is_dir():
        return [f"{directory}: not a folder"]
    folders = sorted(p for p in directory.iterdir() if p.is_dir())
    for entry in sorted(directory.iterdir()):
        if (entry.is_file() and entry.name != "index.json") or not (entry.is_file() or entry.is_dir()):
            errors.append(f"{entry.name}: stray file")
    if not folders:
        errors.append("no captures")
    metas = {}
    for folder in folders:
        cid = folder.name
        if not re.fullmatch(r"[a-z0-9][a-z0-9-]*", cid):
            errors.append(f"{cid}: capture names use a-z, 0-9 and -")
        names = {p.name for p in folder.iterdir()}
        if names != CAPTURE_FILES:
            errors.append(f"{cid}: holds exactly {sorted(CAPTURE_FILES)}, found {sorted(names)}")
            continue
        meta = check_meta(cid, folder, errors)
        non_json = meta["non_json_lines"] if meta else []
        has_result = check_stream(cid, folder / "stream.jsonl", non_json, errors, stream_fixed(meta))
        check_control(cid, folder / "control.jsonl", errors)
        if meta:
            metas[cid] = meta
            if has_result is not None and has_result != (meta["stream_end"] == "result"):
                errors.append(f"{cid}: stream_end {meta['stream_end']} disagrees with the stream's result event")
    check_index(directory, folders, metas, errors)
    return errors


def check_index(directory, folders, metas, errors):
    try:
        index = json.loads((directory / "index.json").read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, ValueError):
        errors.append("index.json: missing or not JSON")
        return
    scan_all(index, "index.json", errors)
    if not isinstance(index, dict) or set(index) != {"captured_with", "captures"} or not isinstance(index["captures"], dict):
        errors.append("index.json: keys must be exactly captured_with and captures")
        return
    if set(index["captures"]) != {f.name for f in folders}:
        errors.append("index.json: captures must list exactly the capture folders")
    for cid, meta in metas.items():
        want = {key: meta[key] for key in ("source", "derived_from", "stream_end", "note")}
        if index["captures"].get(cid) != want:
            errors.append(f"index.json: entry {cid} disagrees with its meta.json")


def main(argv):
    if len(argv) > 2:
        print("usage: check-steering-captures.py [captures-dir]", file=sys.stderr)
        return 2
    directory = Path(argv[1]) if len(argv) == 2 else DEFAULT_DIR
    errors = check(directory)
    for error in errors:
        print(error, file=sys.stderr)
    if errors:
        print(f"steering captures: {len(errors)} finding(s)", file=sys.stderr)
        return 1
    print(f"steering captures: {sum(1 for p in directory.iterdir() if p.is_dir())} passed")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
