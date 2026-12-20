#!/usr/bin/env python3
"""Independent comparison of a steering trial store, for the phase 7 smoke runs.

It reads a trial store (the namespace directory `pql` writes under
`steering/<digest>/`) and, for smoke 1, the smoke API's request log, and checks
what `pql` recorded against the transcript, the gateway journal and the API
log. It uses no engine code: the rules come from the sealed steering collection
specification 1.0 (LS16, LS21, LS27 to LS30, LS42, LS43 and json-shapes 21, 22).

The launches compared are the ones the run's own record lists (`--record`, which
needs `--since`): its `steering.trials[]` and `steering.launch_failures[]`
(json-shapes 23; a trial recovery wrote belongs to the run that recovered it,
LS34). Each entry is compared member by member with the observation and launch
records. A store launch the record does not list belongs to the run when either
holds: its number is above the smallest listed launch recovery did not write (the
engine numbers each launch as the highest number plus one, LS32, and a stopped or
failed launch ends its run), or a trustworthy moment of it is at or after `--since`
(its prompt-sent mark, else its observation's start, else, for a stopped or failed
launch only, its launch record's file time; recovery's launches are exempt). It is a
difference (`launch_not_in_record`) unless its launch record is `stopped`: a launch
stopped at LS24 step 3 or 8 is neither a trial nor a launch failure, is charged its
reported cost (LS43) and is reported incomplete. A listed launch whose moment is
before `--since`, that recovery did not write, is a difference (`launch_before_run`).
A launch number missing between the lowest and highest selected launch is
incomplete (`launch_number_gap`). A launch failure under any row but
`launch_interrupted` stops the run (LS30), so one below the highest selected launch
is a difference (`launch_failure_not_last`), and the record's stop kind must be
`launch_failed`. A record whose stop kind is `model_changed` and that lists no trial
this run launched needs a stopped launch of the run (LS24 step 8). A run with no
selected launch measured nothing: with a record it is incomplete (`no_launch`),
and smoke 1 with no forwarded write is for the owner. Without `--record`
every launch (or those at or after `--since`) is read, and the run is reported
incomplete (`no_record`): it never exits 0.

Exit status, in this precedence: 2 on an error (an unreadable or missing input,
malformed JSON, bad options, or any unexpected exception, which never exits 1);
1 when differences are found; 4 when there is no difference but the owner must
review something (DR14, DAE8, DR8): a trial that ended `turn_limit`,
`dollar_limit` or `timeout`, a `transcript_unclassified`, `gateway_failure` or
`call_mismatch` row (stored or derived, or any unjournaled call or unpaired
journal entry), a `limit_advisory_owner` advisory (a cost or turn count over its
limit on an end Claude Code produced), any launch failure whatever its row, an
event shape LS29 and LS30 do not name, or, in smoke 1, no forwarded write call
(`owner_review` in --json); 3 when no difference was found and nothing is for
the owner but something could not be evaluated (recovered trials, stopped
launches, errored rows the store cannot derive, calls with no result line, calls
to tools the script cannot map, a missing launch number, an API listing walk, a run with no
launch (no_launch), no --record (no_record), a launch left unresolved (launch_unrecovered));
0 only when none of these holds. An owner stop outranks an incomplete item, so a
paging call can never hide it. An error, an incomplete run or a run awaiting the
owner's review never reads as a clean result.

Standard library only.
"""

import argparse
import hashlib
import json
import os
import re
import sys
from collections import Counter, defaultdict
from datetime import datetime, timezone
from decimal import Decimal, InvalidOperation
from urllib.parse import quote, quote_plus

try:
    sys.set_int_max_str_digits(0)  # E-20: a cost of any size is read, then judged
except AttributeError:
    pass

PREFIX = "mcp__service__"
IDENTITY_PATH = "/.well-known/pql-fake-api-identity"

# LS16, the harness profile.
LIMITS = {
    "turns": 12,
    "wall_seconds": 1200,
    "cost_usd": Decimal("0.5"),
    "per_tool_read": 8,
    "per_tool_write": 2,
    "all_tools": 24,
    "call_seconds": 30,
    "result_chars": 65536,
    "result_bytes": 1048576,
    "trial_timeout_seconds": 1200,
    "resolution_seconds": 1,
}

# LS42: a trial's worst case for claude-sonnet-5-5, used when no launch record
# gives one.
DEFAULT_WORST_CASE = Decimal("5.78")

# LS30's table order, so that the first applicable row wins.
ROW_ORDER = [
    "launch_interrupted", "launch_relay", "launch_subject", "launch_agent",
    "launch_helper", "launch_isolation", "operator_interrupt",
    "claude_credential_seen", "relay_failure", "request_bound", "usage_limit",
    "recovered", "model_service", "transcript_truncated",
    "transcript_unclassified", "permission_mode", "call_mismatch",
    "gateway_failure", "record_bound",
]
DERIVABLE = {"usage_limit", "model_service", "transcript_truncated",
             "transcript_unclassified", "permission_mode", "call_mismatch"}

# json-shapes 21a: the stops a launch record holds; LS30's launch rows.
STOP_KINDS = ("condition_changed", "model_changed")
LAUNCH_ROWS = ("launch_interrupted", "launch_relay", "launch_subject", "launch_agent", "launch_helper", "launch_isolation")

OUTCOMES = {"forwarded", "undeclared", "cap", "past_bound", "subject_gone",
            "subject_faulted", "too_large"}
SENT_OUTCOMES = {"forwarded", "past_bound", "subject_faulted", "too_large"}
RESULT_END = {"success": "result", "error_max_turns": "turn_limit",
              "error_max_budget_usd": "dollar_limit"}
COST_END = {"result", "turn_limit", "dollar_limit", "harness_stop"}
# The end kinds Claude Code's own `result` event produces (LS29): an overshoot of the
# dollar limit on one of them is the model's last turn, not a store or engine fault.
CLAUDE_CODE_ENDS = {"result", "turn_limit", "dollar_limit"}
# A call the subject received: its latency and result size are measured.
SENT_FATES = SENT_OUTCOMES | {"subject_gone"}
FROZEN_FILE = re.compile(r"frozen-(\d+)\.json")

# The (type, subtype) shapes of Claude Code's stdout after the prompt that the
# rules read or name: `assistant` and `user` (LS27), `result` (LS29; a subtype
# other than the three LS29 names is the row transcript_unclassified, so every
# subtype of `result` is a named shape), `system` `init` and `api_retry`, and
# `rate_limit_event` (LS30). `system` `thinking_tokens` is no rule's input, but
# the sealed kit's own captures (captures/*/stream.jsonl) show Claude Code
# writing it in ordinary trials, so it is known too. Anything else is an unknown
# event shape for the owner to see (DR14).
KNOWN_SHAPES = {("assistant", None), ("user", None), ("rate_limit_event", None),
                ("system", "init"), ("system", "api_retry"), ("system", "thinking_tokens")}


class InputError(Exception):
    """An input that cannot be read or parsed. Exit status 2."""


# --- canonical JSON (RFC 8785) ----------------------------------------------

def _es6_number(value):
    if value != value or value in (float("inf"), float("-inf")):
        raise InputError("a JSON number is not finite")
    if value == 0:
        return "0"
    sign = "-" if value < 0 else ""
    digits_tuple = Decimal(repr(abs(value))).as_tuple()
    all_digits = "".join(str(d) for d in digits_tuple.digits)
    n = len(all_digits) + digits_tuple.exponent
    digits = all_digits.rstrip("0") or "0"
    k = len(digits)
    if k <= n <= 21:
        text = digits + "0" * (n - k)
    elif 0 < n <= 21:
        text = digits[:n] + "." + digits[n:]
    elif -6 < n <= 0:
        text = "0." + "0" * (-n) + digits
    else:
        exponent = n - 1
        mantissa = digits[0] + ("." + digits[1:] if k > 1 else "")
        text = mantissa + "e" + ("+" if exponent >= 0 else "-") + str(abs(exponent))
    return sign + text


def jcs(value):
    """The RFC 8785 canonical form of a parsed JSON value, as a string."""
    if value is None:
        return "null"
    if value is True:
        return "true"
    if value is False:
        return "false"
    if isinstance(value, int):
        if abs(value) <= 2 ** 53:
            return str(value)
        return _es6_number(float(value))
    if isinstance(value, (float, Decimal)):
        return _es6_number(float(value))
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=False)
    if isinstance(value, list):
        return "[" + ",".join(jcs(item) for item in value) + "]"
    if isinstance(value, dict):
        keys = sorted(value, key=lambda key: key.encode("utf-16-be"))
        return "{" + ",".join(json.dumps(key, ensure_ascii=False) + ":" + jcs(value[key]) for key in keys) + "}"
    raise InputError("a value that is not JSON")


def digest_of(value):
    return hashlib.sha256(jcs(value).encode("utf-8")).hexdigest()


# --- reading files ----------------------------------------------------------

def load_json_text(text, label):
    try:
        return json.loads(text, parse_float=Decimal)
    except (ValueError, RecursionError) as error:
        raise InputError("%s: malformed JSON (%s)" % (label, error))


def read_bytes(path, label):
    try:
        with open(path, "rb") as handle:
            return handle.read()
    except OSError as error:
        raise InputError("%s: cannot read (%s)" % (label, error.strerror or error))


def read_json_file(path, label):
    raw = read_bytes(path, label)
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        raise InputError("%s: not UTF-8" % label)
    return load_json_text(text, label)


def parse_time(text):
    if not isinstance(text, str):
        return None
    match = re.fullmatch(r"(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:\.(\d+))?(Z|[+-]\d\d:\d\d)", text)
    if not match:
        return None
    year, month, day, hour, minute, second = (int(match.group(i)) for i in range(1, 7))
    micro = int((match.group(7) or "0")[:6].ljust(6, "0"))
    zone = match.group(8)
    offset = 0
    if zone != "Z":
        sign = 1 if zone[0] == "+" else -1
        offset = sign * (int(zone[1:3]) * 3600 + int(zone[4:6]) * 60)
    try:
        moment = datetime(year, month, day, hour, minute, second, micro, tzinfo=timezone.utc)
    except ValueError:
        return None
    return moment.timestamp() - offset


def decimal_text(value):
    """A decimal in plain notation, for output."""
    if value is None:
        return None
    text = format(value.normalize(), "f")
    return text


def to_decimal(value):
    if value is None:
        return None
    if isinstance(value, bool):
        return None
    if isinstance(value, Decimal):
        return value
    if isinstance(value, int):
        return Decimal(value)
    if isinstance(value, str):
        try:
            return Decimal(value)
        except InvalidOperation:
            return None
    return None


def utf16_length(text):
    return len(text.encode("utf-16-le")) // 2


# --- the transcript ----------------------------------------------------------

class Line:
    __slots__ = ("seq", "channel", "value", "raw", "has_value")

    def __init__(self, seq, channel, value, raw, has_value):
        self.seq, self.channel, self.value, self.raw, self.has_value = seq, channel, value, raw, has_value


def read_transcript(trial_dir, observation, trial):
    label = "trial %s transcript" % trial
    path = os.path.join(trial_dir, "transcript.jsonl")
    if not os.path.exists(path) and os.path.exists(os.path.join(trial_dir, "transcript.deleted.json")):
        raise InputError("%s: deleted (transcript.deleted.json), and the comparison needs it" % label)
    raw = read_bytes(path, label)
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        raise InputError("%s: not UTF-8" % label)
    lines = []
    for number, piece in enumerate(text.split("\n")):
        if piece == "":
            continue
        entry = load_json_text(piece, "%s line %d" % (label, number + 1))
        if not isinstance(entry, dict) or "seq" not in entry or "channel" not in entry:
            raise InputError("%s line %d: not a transcript line" % (label, number + 1))
        has_value = "value" in entry
        if not has_value and "raw" not in entry:
            raise InputError("%s line %d: neither value nor raw" % (label, number + 1))
        lines.append(Line(entry["seq"], entry["channel"], entry.get("value"), entry.get("raw"), has_value))
    return lines, hashlib.sha256(raw).hexdigest(), len(raw)


# --- one trial's analysis -----------------------------------------------------

def message_blocks(value):
    message = value.get("message") if isinstance(value, dict) else None
    content = message.get("content") if isinstance(message, dict) else None
    return content if isinstance(content, list) else []


# The LS29 and LS30 rules the owner is asked to confirm, one small function
# each so that a ruling flips one place. They follow the sealed kit's oracle
# (docs/specs/steering-collection-1.0/oracle.py), which is part of the kit.

def result_cost(value):
    """The cost a result event reports, or None when it reports none.

    oracle.py capture_cost (lines 1457 to 1468) reads `total_cost_usd: null` as
    absent, so no cost is reported and the worst case is charged. LS29 says
    "absent or a number not below zero"; null is read as absent. A boolean, a
    non-number or a negative number raises ValueError (unclassifiable).
    The owner ruled this reading on 2026-12-19 (errata E-24).
    """
    cost = value.get("total_cost_usd")
    if cost is None:
        return None
    if isinstance(cost, bool) or not isinstance(cost, (int, Decimal)) or cost < 0:
        raise ValueError("unreadable result cost")
    cost = Decimal(cost)
    # E-20: more than 4,096 digits once trailing zeros are dropped, or a non-zero
    # cost whose exponent has more than 6 digits, is a cost `pql` cannot classify.
    digits = list(cost.as_tuple().digits)
    while len(digits) > 1 and digits[-1] == 0:
        digits.pop()
    if len(digits) > 4096:
        raise ValueError("a cost of more than 4,096 digits")
    if cost != 0 and len(str(abs(cost.adjusted()))) > 6:
        raise ValueError("a cost whose exponent has more than 6 digits")
    return cost


def classify_result(value):
    """(end, cost) of a result event; end is None when LS29 cannot classify it.

    oracle.py lines 1805 to 1822: a result whose subtype is unknown, whose
    is_error is not a boolean, whose cost is unreadable or whose
    permission_denials is not an array of objects is unclassifiable whatever
    its subtype: the end is harness_stop, the cost is not reported (errata
    E-13), and the only row it places is transcript_unclassified, never
    model_service, even for subtype success with is_error true.
    The owner ruled this reading on 2026-12-19 (errata E-25).
    """
    subtype = value.get("subtype")
    end = RESULT_END.get(subtype) if isinstance(subtype, str) else None
    try:
        cost = result_cost(value)
        denials = value.get("permission_denials", [])
        if (not isinstance(value.get("is_error"), bool) or not isinstance(denials, list)
                or not all(isinstance(item, dict) for item in denials)):
            raise ValueError("unreadable result")
    except ValueError:
        end = None
    if end is None:
        return None, None
    return end, cost


def init_leaves_default_mode(value):
    """LS30 permission_mode: an init event reporting a permissionMode other than default.

    An init event with no permissionMode member places nothing.
    """
    return "permissionMode" in value and value["permissionMode"] != "default"


def cost_rule(end, facts, worst):
    """(reported, charged) for a trial's end kind (LS29, json-shapes 22).

    A cost is reported only when a classified result event gave one and the end
    kind reads it (result, turn_limit, dollar_limit, harness_stop). Every other
    end (timeout, no_result, interrupt) and a harness_stop without a reported
    cost charge the launch record's worst case.
    """
    reported = None
    if end in COST_END and facts["classified"] and facts["result_cost"] is not None:
        reported = facts["result_cost"]
    return reported, (reported if reported is not None else worst)


def stream_rows(lines, end, observation_end_is_no_result=None):
    """The errored rows LS30 lets the stream place, and the stream facts.

    Returns (rows, facts). `lines` are Line objects of one trial.
    """
    prompt_seq = None
    for line in lines:
        if line.channel == "stdin" and isinstance(line.value, dict) and "text" in line.value:
            prompt_seq = line.seq
            break
    after = [line for line in lines if line.channel == "stdout" and (prompt_seq is None or line.seq > prompt_seq)]
    stdout_all = [line for line in lines if line.channel == "stdout"]
    facts = {"prompt_seq": prompt_seq, "result": None, "result_line": None, "result_end": None,
             "result_cost": None, "classified": False,
             "api_retry": 0, "synthetic": 0, "rejected_rate": 0, "unclassified_results": 0,
             "shapes": Counter(), "shapes_unread": prompt_seq is None}
    rows = set()

    result_is_error = False
    unclassified = False
    permission = False
    for line in after:
        value = line.value
        if not line.has_value or not isinstance(value, dict):
            continue
        kind = value.get("type")
        if prompt_seq is not None:
            subtype = value.get("subtype")
            facts["shapes"][(kind if isinstance(kind, str) else "<not a string>",
                             subtype if isinstance(subtype, str) else (None if "subtype" not in value else "<not a string>"))] += 1
        if kind == "rate_limit_event":
            info = value.get("rate_limit_info")
            if isinstance(info, dict) and info.get("status") == "rejected":
                facts["rejected_rate"] += 1
        elif kind == "assistant":
            message = value.get("message")
            if isinstance(message, dict) and message.get("model") == "<synthetic>":
                facts["synthetic"] += 1
        elif kind == "system" and value.get("subtype") == "api_retry":
            facts["api_retry"] += 1
        elif kind == "result" and facts["result"] is None:
            facts["result"] = value
            facts["result_line"] = line.seq
            result_end, cost = classify_result(value)
            facts["result_end"], facts["result_cost"] = result_end, cost
            if result_end is None:
                unclassified = True
                facts["unclassified_results"] += 1
            else:
                facts["classified"] = True
                if value.get("subtype") == "success" and value["is_error"]:
                    result_is_error = True
            denials = value.get("permission_denials", [])
            if isinstance(denials, list) and all(isinstance(item, dict) for item in denials):
                if any(isinstance(item.get("tool_name"), str) and item["tool_name"].startswith(PREFIX) for item in denials):
                    permission = True
    for line in stdout_all:
        value = line.value
        if isinstance(value, dict) and value.get("type") == "system" and value.get("subtype") == "init":
            if init_leaves_default_mode(value):
                permission = True
    if facts["rejected_rate"]:
        rows.add("usage_limit")
    elif facts["synthetic"] or facts["api_retry"] or result_is_error:
        rows.add("model_service")
    non_object = any((not line.has_value) or not isinstance(line.value, dict) for line in stdout_all)
    if end == "no_result" or non_object:
        rows.add("transcript_truncated")
    if unclassified:
        rows.add("transcript_unclassified")
    if permission:
        rows.add("permission_mode")
    facts["usage_limit"] = bool(facts["rejected_rate"])
    return rows, facts


def first_row(rows):
    for row in ROW_ORDER:
        if row in rows:
            return row
    return None


def tool_cap(name, config):
    """The one per-tool forwarded-call limit (LS16): a write tool 2, every other 8."""
    return LIMITS["per_tool_write"] if name in config["write_tools"] else LIMITS["per_tool_read"]


def blank_record(number, observation, launch):
    return {
        "trial": number, "prompt": observation.get("prompt"), "end": observation.get("end"),
        "errored_row": observation.get("errored_row"), "recovered": observation.get("recovered") is True,
        "launch": launch, "observation": observation, "excluded": {}, "derived_rows": [],
        "turns": None, "wall_seconds": None, "forwarded_in_all": 0, "forwarded_per_tool": {},
        "latencies": [], "result_sizes": [], "calls": 0, "reported": None,
        "calls_no_result": 0, "calls_no_timestamp": 0, "no_result_lower_bounds": [],
        "early_calls": 0, "early_latencies": [], "result_unmeasured": 0, "listing_rechecked": False,
        "rejected_calls": 0, "unjournaled_calls": 0, "unpaired_entries": 0,
        "unpaired_before_tool_use": 0, "unpaired_no_tool_use": 0, "unserved_calls": 0,
        "result_end": None, "journal": [], "shapes": Counter(), "listing_reads": Counter(),
        "stream_counts": {"api_retry": 0, "synthetic": 0, "rejected_rate": 0, "unclassified_results": 0},
        "cost_reported_recomputed": None, "cost_charged_recomputed": None,
        "cost_reported_stored": to_decimal(observation.get("cost_reported")),
        "cost_charged_stored": to_decimal(observation.get("cost_charged")),
    }


FIGURES = ("turns", "wall_seconds", "cost_usd", "forwarded_in_all", "forwarded_per_tool_read",
           "forwarded_per_tool_write", "call_seconds_upper_bound", "call_seconds_early_arrival", "result_chars", "result_bytes")


def launch_worst_case(launch, config):
    if isinstance(launch, dict):
        value = to_decimal(launch.get("worst_case"))
        if value is not None:
            return value, "launch record"
    return config["worst_case"], ("option" if config.get("worst_case_given") else "default")


def listing_names(entries, label):
    """The names of a control reply's tool entries, or None when the entries are not a list of named objects."""
    if not isinstance(entries, list):
        return None
    names = []
    for entry in entries:
        if not isinstance(entry, dict) or not isinstance(entry.get("name"), str):
            return None
        names.append(entry["name"])
    return names


def control_request_ids(lines, prompt_seq):
    """The request ids of the control requests `pql` wrote on stdin before the prompt, by subtype, in order.

    The sealed errata E-14 says the cases keep one `stdin` line, the prompt's
    text, and none of the control requests, so a store usually holds none.
    """
    ids = defaultdict(list)
    for line in lines:
        if line.channel != "stdin" or not line.has_value or not isinstance(line.value, dict):
            continue
        if prompt_seq is not None and line.seq >= prompt_seq:
            continue
        value = line.value
        request = value.get("request")
        if value.get("type") == "control_request" and isinstance(value.get("request_id"), str) and isinstance(request, dict) \
                and isinstance(request.get("subtype"), str):
            ids[request["subtype"]].append(value["request_id"])
    return ids


def check_listing(lines, prompt_seq, served, record, diff, incomplete, number):
    """LS32 step 4 and LS18: the pre-prompt control replies show the isolation proof's listing, in full.

    `mcp_status`: a control response of subtype success whose `mcpServers` holds
    exactly one entry, named `service`, with status `connected`, whose `tools`
    names are exactly the served names, each once. `get_context_usage`: a
    control response of subtype success whose `mcpTools` entries are exactly one
    for each served name (`mcp__service__` followed by it), each with
    `serverName` `service`.

    Which reply: the one whose `request_id` is that of the last request of the
    check that `pql` wrote on stdin, when the transcript's stdin channel holds
    the requests; otherwise the last reply that carries the check's list (the
    polling stops at the reply it read). The choice is counted per trial.
    """
    requests = control_request_ids(lines, prompt_seq)
    replies = []
    for line in lines:
        if line.channel != "stdout" or not line.has_value or not isinstance(line.value, dict):
            continue
        if prompt_seq is not None and line.seq > prompt_seq:
            continue
        envelope = line.value.get("response")
        body = envelope.get("response") if isinstance(envelope, dict) else None
        if isinstance(body, dict):
            replies.append((envelope, body))

    def choose(subtype, key):
        ids = requests.get(subtype)
        if ids:
            for envelope, body in reversed(replies):
                if envelope.get("request_id") == ids[-1]:
                    return (envelope, body) if isinstance(body.get(key), list) else None, "request_id"
            return None, "request_id"
        for envelope, body in reversed(replies):
            if isinstance(body.get(key), list):
                return (envelope, body), "last_reply"
        return None, "last_reply"

    status, status_basis = choose("mcp_status", "mcpServers")
    context, context_basis = choose("get_context_usage", "mcpTools")
    if status is None or context is None:
        incomplete.append({"trial": number, "kind": "isolation_listing_unread",
                           "detail": "the stored mcp_status or get_context_usage reply is missing or unreadable: the served listing is not re-checked"})
        return
    flagged = []

    def bad(detail):
        flagged.append(detail)
        diff("isolation_listing", detail)
    for label, (envelope, _) in (("mcp_status", status), ("get_context_usage", context)):
        if envelope.get("subtype") != "success":
            bad("the stored %s control response has subtype %r, not success" % (label, envelope.get("subtype")))
    servers = status[1]["mcpServers"]
    if len(servers) != 1:
        bad("the stored mcp_status reply lists %d server(s), not exactly one" % len(servers))
    status_tools = None
    for server in servers:
        if not isinstance(server, dict) or server.get("name") != "service":
            bad("the stored mcp_status reply's server is not named service")
        else:
            if server.get("status") != "connected":
                bad("the stored mcp_status reply's service has status %r, not connected" % (server.get("status"),))
            status_tools = listing_names(server.get("tools"), "mcp_status")
    entries = context[1]["mcpTools"]
    for entry in entries:
        if not isinstance(entry, dict) or entry.get("serverName") != "service":
            bad("a stored get_context_usage mcpTools entry has serverName %r, not service" % (
                entry.get("serverName") if isinstance(entry, dict) else None))
    context_tools = listing_names(entries, "get_context_usage")
    if (status_tools is None or context_tools is None) and not flagged:
        incomplete.append({"trial": number, "kind": "isolation_listing_unread",
                           "detail": "the stored mcp_status or get_context_usage reply is missing or unreadable: the served listing is not re-checked"})
        return
    record["listing_rechecked"] = True
    record["listing_reads"][status_basis] += 1
    record["listing_reads"][context_basis] += 1
    if status_tools is not None and Counter(status_tools) != Counter(served):
        bad("the stored mcp_status reply lists %d tool name(s) for a served list of %d, not exactly the served names each once" % (
            len(status_tools), len(served)))
    if context_tools is not None and Counter(context_tools) != Counter(PREFIX + name for name in served):
        bad("the stored get_context_usage reply lists %d tool name(s) for a served list of %d, not exactly the served names each once" % (
            len(context_tools), len(served)))


def analyse_recovered(number, observation, launch, config, differences, incomplete):
    """A trial recovery wrote (LS33): nothing is recomputed, its charge is checked and counted."""
    record = blank_record(number, observation, launch)
    for figure in FIGURES:
        record["excluded"][figure] = "recovered"
    worst, _ = launch_worst_case(launch, config)
    record["cost_charged_recomputed"] = worst
    if observation.get("cost_reported") is not None:
        differences.append({"trial": number, "kind": "recovered_cost",
                            "detail": "a recovered trial's cost_reported is %r, not null" % (observation.get("cost_reported"),)})
    if record["cost_charged_stored"] is None or record["cost_charged_stored"] != worst:
        differences.append({"trial": number, "kind": "recovered_cost",
                            "detail": "a recovered trial's cost_charged is %r, its launch record's worst case is %s" % (
                                observation.get("cost_charged"), decimal_text(worst))})
    if observation.get("end") != "interrupt" or observation.get("errored_row") != "recovered":
        differences.append({"trial": number, "kind": "recovered_record",
                            "detail": "a recovered trial has end %r and row %r, not interrupt and recovered" % (
                                observation.get("end"), observation.get("errored_row"))})
    incomplete.append({"trial": number, "kind": "recovered",
                       "detail": "recovered by LS33: its calls, outcome, stream and limits cannot be evaluated; only its charge is checked"})
    return record


def analyse_trial(number, trial_dir, observation, launch, served, config, differences, incomplete):
    """Recompute one trial's calls, fates, rows and cost; returns its figures."""
    if observation.get("recovered") is True:
        return analyse_recovered(number, observation, launch, config, differences, incomplete)
    record = blank_record(number, observation, launch)

    def diff(kind, detail):
        differences.append({"trial": number, "kind": kind, "detail": detail})

    reference = observation.get("transcript")
    lines, sha, size = read_transcript(trial_dir, observation, number)
    if isinstance(reference, dict):
        if reference.get("sha256") != sha:
            diff("transcript_digest", "the transcript's SHA-256 differs from the observation record's reference")
        if reference.get("bytes") != size:
            diff("transcript_bytes", "the transcript's size is %d bytes, the reference says %s" % (size, reference.get("bytes")))
    else:
        diff("transcript_reference", "the observation record names no transcript")

    for expected, line in enumerate(lines):
        if line.seq != expected:
            diff("transcript_seq", "line %d has seq %r" % (expected, line.seq))
            break

    prompt_seq = None
    for line in lines:
        if line.channel == "stdin" and isinstance(line.value, dict) and "text" in line.value:
            prompt_seq = line.seq
            break

    # Assistant messages, grouped by message id in arrival order (LS27).
    message_order = []
    message_blocks_by_id = defaultdict(list)
    results = {}
    first_tool_use = {}
    for line in lines:
        if line.channel != "stdout" or not line.has_value or not isinstance(line.value, dict):
            continue
        if prompt_seq is not None and line.seq < prompt_seq:
            continue
        value = line.value
        if value.get("type") == "assistant":
            message = value.get("message") if isinstance(value.get("message"), dict) else {}
            identifier = message.get("id")
            if identifier is None:
                identifier = ""  # messages with no id share one group
            if identifier not in message_blocks_by_id:
                message_order.append(identifier)
            for block in message_blocks(value):
                if isinstance(block, dict):
                    message_blocks_by_id[identifier].append((block, line))
                    if block.get("type") == "tool_use" and isinstance(block.get("name"), str):
                        first_tool_use.setdefault(block["name"], line.seq)
        elif value.get("type") == "user":
            for block in message_blocks(value):
                if isinstance(block, dict) and block.get("type") == "tool_result" and isinstance(block.get("tool_use_id"), str):
                    results.setdefault(block["tool_use_id"], (block, line))

    calls = []
    unserved = []
    for ordinal, identifier in enumerate(message_order):
        for block, line in message_blocks_by_id[identifier]:
            if block.get("type") != "tool_use":
                continue
            name = block.get("name")
            if not isinstance(name, str) or not name.startswith(PREFIX):
                continue
            bare = name[len(PREFIX):]
            if bare not in served:
                unserved.append(bare)
                continue
            arguments = block.get("input")
            calls.append({"message": ordinal, "name": bare, "id": block.get("id"), "arguments": arguments,
                          "key": (bare, jcs(arguments)), "line": line})
    # An observation about the agent, not a store or engine difference: Claude
    # Code addressed a tool the gateway did not serve. It is counted.
    record["unserved_calls"] = len(unserved)

    check_listing(lines, prompt_seq, served, record, diff, incomplete, number)

    journal = []
    for line in lines:
        if line.channel == "journal":
            if not line.has_value or not isinstance(line.value, dict):
                raise InputError("trial %s transcript: a journal line holds no entry" % number)
            journal.append((line, line.value))
    journal.sort(key=lambda pair: (pair[1].get("order") if isinstance(pair[1].get("order"), int) else 10 ** 9, pair[0].seq))

    # Journal self-consistency (json-shapes 22).
    for index, (line, entry) in enumerate(journal):
        if entry.get("order") != index:
            diff("journal_order", "journal entry %d has order %r" % (index, entry.get("order")))
            break
    for line, entry in journal:
        outcome = entry.get("outcome")
        if outcome not in OUTCOMES:
            diff("journal_outcome", "journal entry %r has outcome %r" % (entry.get("order"), outcome))
        window = entry.get("window")
        if outcome in ("undeclared", "cap") and window is not None:
            diff("journal_window", "a %s entry has a window" % outcome)
        if outcome in SENT_OUTCOMES and window is None:
            diff("journal_window", "a %s entry has no window" % outcome)
    windows = [entry.get("window") for _, entry in journal if entry.get("window") is not None]
    if windows != list(range(1, len(windows) + 1)):
        diff("journal_window", "the windows %r are not 1 to %d in order" % (windows[:8], len(windows)))

    # Pairing (LS27): by (name, canonical arguments), emission order to arrival order.
    queues = defaultdict(list)
    for line, entry in journal:
        queues[(entry.get("name"), jcs(entry.get("arguments")))].append((line, entry))
    used = set()
    pairs = {}
    recomputed = []
    for index, call in enumerate(calls):
        queue = queues.get(call["key"])
        if queue:
            line, entry = queue.pop(0)
            used.add(id(entry))
            pairs[index] = (line, entry)
            fate = entry.get("outcome")
        else:
            result = results.get(call["id"])
            if result is not None and result[0].get("is_error") is True:
                fate = "rejected"
            elif result is None:
                fate = "unsent"
            else:
                fate = "unjournaled"
        recomputed.append({"message": call["message"], "name": call["name"],
                           "arguments_sha256": digest_of(call["arguments"]), "fate": fate})
    unpaired = [(line, entry) for line, entry in journal if id(entry) not in used]
    mismatch = any(item["fate"] == "unjournaled" for item in recomputed) or bool(unpaired)

    stored = observation.get("calls")
    if not isinstance(stored, list):
        diff("calls", "the observation record holds no calls array")
    else:
        if len(stored) != len(recomputed):
            diff("calls", "the record holds %d calls, the transcript %d" % (len(stored), len(recomputed)))
        for index in range(min(len(stored), len(recomputed))):
            for member in ("message", "name", "arguments_sha256", "fate"):
                if not isinstance(stored[index], dict) or stored[index].get(member) != recomputed[index][member]:
                    stored_value = stored[index].get(member) if isinstance(stored[index], dict) else None
                    diff("call_" + member, "call %d: record %r, recomputed %r" % (index, stored_value, recomputed[index][member]))
    first = 0 if recomputed else None
    if observation.get("first_call") != first:
        diff("first_call", "record %r, recomputed %r" % (observation.get("first_call"), first))
    refusals = {"undeclared": sum(1 for _, e in journal if e.get("outcome") == "undeclared"),
                "cap": sum(1 for _, e in journal if e.get("outcome") == "cap")}
    if observation.get("refusals") != refusals:
        diff("refusals", "record %r, recomputed %r" % (observation.get("refusals"), refusals))

    # Errored rows (LS30) the stored evidence places.
    end = observation.get("end")
    rows, facts = stream_rows(lines, end)
    if mismatch:
        rows.add("call_mismatch")
    derived_first = first_row(rows)
    stored_row = observation.get("errored_row")
    record["derived_rows"] = sorted(rows, key=ROW_ORDER.index)
    record["stream_counts"] = {key: facts[key] for key in record["stream_counts"]}
    record["shapes"] = facts["shapes"]
    record["result_end"] = facts["result_end"]
    if facts["shapes_unread"]:
        incomplete.append({"trial": number, "kind": "event_shapes_unread",
                           "detail": "the transcript holds no prompt line on stdin: the event shapes after the prompt are not counted"})
    if stored_row is not None and stored_row not in ROW_ORDER:
        diff("errored_row", "the record's row %r is not in LS30's table" % stored_row)
    elif derived_first is None:
        if stored_row in DERIVABLE:
            diff("errored_row", "the record says %r, the stored evidence shows no such row" % stored_row)
        elif stored_row is not None:
            record["unverified_row"] = stored_row
    else:
        if stored_row is None:
            diff("errored_row", "the record has no row, the stored evidence shows %s" % derived_first)
        elif stored_row != derived_first:
            if stored_row not in DERIVABLE and ROW_ORDER.index(stored_row) < ROW_ORDER.index(derived_first):
                record["unverified_row"] = stored_row
            else:
                diff("errored_row", "the record says %r, the stored evidence places %r first" % (stored_row, derived_first))
    if record.get("unverified_row"):
        incomplete.append({"trial": number, "kind": "unverified_row",
                           "detail": "the record's errored row %s is not one the store can derive" % record["unverified_row"]})

    # End kind against the result event (LS29).
    result = facts["result"]
    if result is not None:
        expected_end = facts["result_end"]
        if expected_end is None:
            if end != "harness_stop":
                diff("end", "an unclassified result event, the record's end is %r, not harness_stop" % end)
        elif end not in (expected_end, "harness_stop", "interrupt"):
            diff("end", "the result event's subtype gives %r, the record's end is %r" % (expected_end, end))
    elif end in ("result", "turn_limit", "dollar_limit"):
        diff("end", "the record's end is %r but the stream holds no result event" % end)

    # Cost (LS29, LS43).
    worst, worst_source = launch_worst_case(launch, config)
    reported, charged = cost_rule(end, facts, worst)
    stored_reported, stored_charged = record["cost_reported_stored"], record["cost_charged_stored"]
    if (observation.get("cost_reported") is None) != (reported is None) or (reported is not None and stored_reported != reported):
        diff("cost_reported", "record %r, recomputed %r" % (observation.get("cost_reported"), decimal_text(reported)))
    if stored_charged is None or stored_charged != charged:
        diff("cost_charged", "record %r, recomputed %r (worst case %s from the %s)" % (
            observation.get("cost_charged"), decimal_text(charged), decimal_text(worst), worst_source))
    record["cost_reported_recomputed"] = reported
    record["cost_charged_recomputed"] = charged

    # Outcome (LS28), the part that needs no prompt tool sets.
    outcome = observation.get("outcome")
    if outcome not in ("held", "not_held"):
        diff("outcome", "the record's outcome is %r" % (outcome,))
    elif outcome == "held" and end != "result":
        diff("outcome", "held with end kind %r: only a trial with end kind result can be held (LS28)" % end)
    elif outcome == "held" and not recomputed:
        diff("outcome", "held with no call: no call is not_held (LS28)")

    # DR12 figures.
    started, ended = parse_time(observation.get("started")), parse_time(observation.get("ended"))
    wall = None
    if started is None or ended is None:
        diff("wall_time", "started or ended is not a time")
        record["excluded"]["wall_seconds"] = "no_valid_times"
    else:
        wall = ended - started
        if wall < 0:
            diff("wall_time", "the trial ended before it started")
    turns = result.get("num_turns") if result is not None else None
    if isinstance(turns, bool) or not isinstance(turns, int):
        turns = None
        record["excluded"]["turns"] = "no_result_event" if result is None else "no_turn_count"
    sent = [(line, entry) for line, entry in journal if entry.get("window") is not None]
    per_tool = Counter(entry.get("name") for _, entry in sent)
    if reported is None:
        if end in ("timeout", "no_result", "interrupt"):
            record["excluded"]["cost_usd"] = "end_" + end
        elif result is None:
            record["excluded"]["cost_usd"] = "no_result_event"
        elif not facts["classified"]:
            record["excluded"]["cost_usd"] = "unclassified_result"
        else:
            record["excluded"]["cost_usd"] = "no_cost_reported"
    latencies, sizes = [], []
    early_indexes = {index for index, (journal_line, _) in pairs.items() if journal_line.seq < calls[index]["line"].seq}
    for index, call in enumerate(calls):
        if recomputed[index]["fate"] not in SENT_FATES:
            continue
        start_time = parse_time(call["line"].value.get("timestamp"))
        result_entry = results.get(call["id"])
        if result_entry is None:
            record["calls_no_result"] += 1
            if start_time is not None and ended is not None:
                record["no_result_lower_bounds"].append(ended - start_time)
            continue
        block, result_line = result_entry
        end_time = parse_time(result_line.value.get("timestamp"))
        if start_time is None or end_time is None:
            record["calls_no_timestamp"] += 1
        else:
            interval = end_time - start_time
            (record["early_latencies"] if index in early_indexes else latencies).append(interval)
            if interval < 0:
                diff("latency_negative", "a call's result line is %.3f s before its tool_use line" % -interval)
        content = block.get("content")
        if isinstance(content, str):
            content = [{"type": "text", "text": content}]
        if isinstance(content, list):
            chars = sum(utf16_length(item["text"]) for item in content if isinstance(item, dict) and isinstance(item.get("text"), str))
            sizes.append((chars, len(jcs(content).encode("utf-8"))))
        else:
            record["result_unmeasured"] += 1
    if record["calls_no_result"]:
        incomplete.append({"trial": number, "kind": "latency_no_result",
                           "detail": "%d forwarded call(s) have no result line: their latency has only a lower bound" % record["calls_no_result"]})
    if record["calls_no_timestamp"]:
        incomplete.append({"trial": number, "kind": "latency_no_timestamp",
                           "detail": "%d call(s) have a result line but no usable timestamp on it or on the tool_use line" % record["calls_no_timestamp"]})
    if record["result_unmeasured"]:
        incomplete.append({"trial": number, "kind": "result_size_unmeasured",
                           "detail": "%d result(s) hold content that is neither a string nor a list: their size is not measured" % record["result_unmeasured"]})
    record.update({
        "turns": turns, "wall_seconds": wall, "forwarded_in_all": len(sent), "forwarded_per_tool": dict(per_tool),
        "latencies": latencies, "result_sizes": sizes, "calls": len(calls), "reported": reported,
    })

    # Cap enforcement: a `cap` refusal needs a cap reached (the per-tool cap of the tool's class, or all tools).
    running = Counter()
    total = 0
    for line, entry in journal:
        name = entry.get("name")
        if entry.get("outcome") == "cap":
            if total < LIMITS["all_tools"] and running[name] < tool_cap(name, config):
                diff("cap_refusal", "a cap refusal at %d calls in all and %d to its tool, before any cap" % (total, running[name]))
        if entry.get("window") is not None:
            running[name] += 1
            total += 1

    # DR13 item 6: a journal line that precedes its tool_use line, paired or not.
    record["early_calls"] = len(early_indexes)
    for line, entry in unpaired:
        tool_line = first_tool_use.get(PREFIX + str(entry.get("name")))
        if tool_line is None:
            record["unpaired_no_tool_use"] += 1
        elif line.seq < tool_line:
            record["unpaired_before_tool_use"] += 1
    record["rejected_calls"] = sum(1 for item in recomputed if item["fate"] == "rejected")
    record["unjournaled_calls"] = sum(1 for item in recomputed if item["fate"] == "unjournaled")
    record["unpaired_entries"] = len(unpaired)
    record["journal"] = [(line.seq, entry) for line, entry in journal]
    return record


# --- the API log (smoke 1) -----------------------------------------------------

def read_api_log(path):
    raw = read_bytes(path, "API log")
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        raise InputError("API log: not UTF-8")
    entries = []
    for number, piece in enumerate(text.split("\n")):
        if piece.strip() == "":
            continue
        entry = load_json_text(piece, "API log line %d" % (number + 1))
        if not isinstance(entry, dict) or not isinstance(entry.get("method"), str) or not isinstance(entry.get("path"), str):
            raise InputError("API log line %d: not a request record" % (number + 1))
        if "query" in entry and not isinstance(entry["query"], str):
            raise InputError("API log line %d: query is not a string" % (number + 1))
        entries.append(entry)
    return entries


# The subject's API calls, as testdata/live-subject/mcp.go sends them (callTool):
# get_item sends GET /widgets/<url.PathEscape(id)> for exactly {"id": <nonempty string>};
# create_item sends POST /widgets, with ?grade=<url.QueryEscape(grade)> for exactly
# {"grade": <string>}, for {} no query; list_items with no arguments (or null)
# walks the pages (listItems): GET /widgets, then GET /widgets?cursor=<escaped
# cursor> for each cursor the API's replies give, whose number the store does not
# hold; list_items with arguments sends one request, GET /widgets, with ?limit=<n>
# when max_items is given (budgetList: only max_items and max_bytes, each a
# number of at least 1, whole and below the largest int); search_items for exactly
# {"query": <nonempty string>} walks the pages too and filters the result locally.
# Any other arguments are refused before a request.
# The smoke API serves under /api and logs r.URL.EscapedPath() and r.URL.RawQuery.
API_BASE = "/api"


def go_path_escape(text):
    """Go's url.PathEscape: everything but the unreserved and `$&+=:@` is percent-encoded."""
    return quote(text, safe="$&+=:@")


def go_query_escape(text):
    """Go's url.QueryEscape: a space is `+`, everything but the unreserved is percent-encoded."""
    return quote_plus(text, safe="")


def expected_request(name, arguments):
    """What the subject sends to the API for a call it received.

    Returns (method, escaped path, raw query), or "none" when the subject
    refuses the arguments before any request, or None for a tool this script
    does not map.
    """
    if name == "get_item":
        if isinstance(arguments, dict) and set(arguments) == {"id"} and isinstance(arguments["id"], str) and arguments["id"] != "":
            return ("GET", API_BASE + "/widgets/" + go_path_escape(arguments["id"]), "")
        return "none"
    if name == "create_item":
        if arguments is None or arguments == {}:  # the subject reads null as no arguments
            return ("POST", API_BASE + "/widgets", "")
        if isinstance(arguments, dict) and set(arguments) == {"grade"} and isinstance(arguments["grade"], str):
            return ("POST", API_BASE + "/widgets", "grade=" + go_query_escape(arguments["grade"]))
        return "none"
    if name == "list_items":
        if arguments is None or arguments == {}:
            return ("GET", API_BASE + "/widgets", "")
        if not isinstance(arguments, dict):
            return "none"
        limits = {}
        for key, value in arguments.items():
            try:
                number = float(value) if isinstance(value, (int, Decimal)) and not isinstance(value, bool) else None
            except OverflowError:
                number = None
            if key not in ("max_items", "max_bytes") or number is None or number != number or number < 1 \
                    or number >= 2.0 ** 63 or number != int(number):
                return "none"
            limits[key] = int(number)
        return ("GET", API_BASE + "/widgets", "limit=%d" % limits["max_items"] if "max_items" in limits else "")
    if name == "search_items":
        if isinstance(arguments, dict) and set(arguments) == {"query"} and isinstance(arguments["query"], str) and arguments["query"] != "":
            return ("GET", API_BASE + "/widgets", "")
        return "none"
    return None


def walks_pages(name, arguments):
    """Whether a call that made its request goes on to follow the API's page cursors (listItems)."""
    if name == "list_items":
        return arguments is None or arguments == {}
    return name == "search_items" and expected_request(name, arguments) not in (None, "none")


CURSOR_QUERY = re.compile(r"cursor=[^&]+")


# An outcome that sent the call to the subject always made its request; these
# two may not have, since the server went away or the bound passed first.
OPTIONAL_REQUEST_OUTCOMES = {"past_bound", "subject_gone"}


def compare_api(records, api_entries, differences, incomplete, since=None):
    before_since = 0
    if since is not None:
        kept = []
        for entry in api_entries:
            moment = parse_time(entry.get("time"))
            if moment is not None and moment < since:
                before_since += 1
            else:
                kept.append(entry)
        api_entries = kept
    expected = []
    walkers = 0
    unmapped = Counter()
    for record in records:
        for _, entry in record.get("journal", []):
            if entry.get("window") is None:
                continue
            shape = expected_request(entry.get("name"), entry.get("arguments"))
            if shape is None:
                unmapped[record["trial"]] += 1
                continue
            if shape == "none":
                continue
            if walks_pages(entry.get("name"), entry.get("arguments")):
                walkers += 1
            expected.append((record["trial"], shape, entry.get("outcome") not in OPTIONAL_REQUEST_OUTCOMES))
    actual = []
    for entry in api_entries:
        if entry["path"] == IDENTITY_PATH:
            continue
        actual.append((entry, (entry["method"], entry["path"], entry.get("query") or "")))
        if entry.get("credential_present") is not True:
            differences.append({"trial": None, "kind": "api_credential", "detail": "request %s %s carried no credential" % (entry["method"], entry["path"])})
        if entry.get("body") is not None:
            differences.append({"trial": None, "kind": "api_argument", "detail": "request %s %s carries a body" % (entry["method"], entry["path"])})
    free = defaultdict(list)
    for index, (_, shape) in enumerate(actual):
        free[shape].append(index)
    # Requests the journal requires are matched first, so an optional entry never takes a required one's request.
    missing, matched_indexes, optional_unmatched = [], [], 0
    for _, shape, required in expected:
        if required:
            if free[shape]:
                matched_indexes.append(free[shape].pop(0))
            else:
                missing.append(shape)
    for _, shape, required in expected:
        if not required:
            if free[shape]:
                free[shape].pop(0)
            else:
                optional_unmatched += 1
    extra = [actual[index][1] for indexes in free.values() for index in indexes]
    # A listing walk follows the API's own page cursors: how many it follows is in
    # the API's replies, which the store does not hold, so the cursor requests are
    # accepted as a family and the run is reported incomplete.
    paging = []
    if walkers:
        paging = [shape for shape in extra if shape[0] == "GET" and shape[1] == API_BASE + "/widgets" and CURSOR_QUERY.fullmatch(shape[2])]
        for shape in paging:
            extra.remove(shape)
        incomplete.append({"trial": None, "kind": "api_paging",
                           "detail": "%d call(s) walk the listing's pages; the %d cursor request(s) the API log holds after them cannot be matched one by one, because how many pages a walk follows is in the API's replies" % (walkers, len(paging))})
    # A call the script cannot map made requests it cannot name: the leftover requests are not judged.
    if unmapped:
        for trial, count in sorted(unmapped.items()):
            incomplete.append({"trial": trial, "kind": "api_unmapped",
                               "detail": "%d sent journal entr%s no known API request: %d leftover request(s) cannot be attributed" % (
                                   count, "y has" if count == 1 else "ies have", len(extra))})
        extra = []
    # A leftover pair of one method and path root is an argument difference.
    for shape in list(missing):
        for other in list(extra):
            if shape[0] == other[0] and shape[1].split("/")[:3] == other[1].split("/")[:3]:
                differences.append({"trial": None, "kind": "api_argument",
                                    "detail": "journal has %s %s?%s, the API saw %s %s?%s" % (
                                        shape[0], shape[1], shape[2], other[0], other[1], other[2])})
                missing.remove(shape)
                extra.remove(other)
                break
    for shape in missing:
        differences.append({"trial": None, "kind": "api_missing", "detail": "no API request for the journal's %s %s" % (shape[0], shape[1])})
    for shape in extra:
        differences.append({"trial": None, "kind": "api_extra", "detail": "an API request %s %s the journal does not account for" % (shape[0], shape[1])})
    # With a missing, extra or optional request the pairing of identical requests is a guess, so order is judged only without one.
    if not missing and not extra and not unmapped and all(required for _, _, required in expected) and not any(d["kind"] == "api_argument" for d in differences) and matched_indexes != sorted(matched_indexes):
        differences.append({"trial": None, "kind": "api_order", "detail": "the requests match as a set but not in the journal's order"})
    return {"expected": sum(1 for _, _, required in expected if required), "seen": len(actual), "paging_requests": len(paging),
            "unmapped_calls": sum(unmapped.values()),
            "optional_expected": sum(1 for _, _, required in expected if not required), "optional_unmatched": optional_unmatched,
            "before_since": before_since}


# --- the whole run ---------------------------------------------------------------

def load_frozen_lists(store):
    """Every frozen list of the path directory (json-shapes 21): the current one and frozen-<n>.json."""
    names = ["frozen.json"] + sorted((name for name in os.listdir(store) if FROZEN_FILE.fullmatch(name)),
                                     key=lambda name: int(FROZEN_FILE.fullmatch(name).group(1)))
    lists = []
    for name in names:
        value = read_json_file(os.path.join(store, name), name)
        try:
            tools = {tool["name"] for tool in value["served"]["tools"]}
        except (KeyError, TypeError):
            raise InputError("%s: no served tool list" % name)
        lists.append({"name": name, "recorded": parse_time(value.get("recorded")) if isinstance(value, dict) else None, "served": tools})
    return lists


def served_for(lists, moment):
    """The served set a trial ran under: the latest list recorded at or before it, else the current one."""
    if moment is not None:
        candidates = [item for item in lists if item["recorded"] is not None and item["recorded"] <= moment]
        if candidates:
            return max(candidates, key=lambda item: item["recorded"])["served"]
    return lists[0]["served"]


def launch_moment(trial_dir, observation, launch_path):
    """When a launch happened: its prompt-sent mark, else its record's start, else its file's time."""
    sent_path = os.path.join(trial_dir, "sent.json")
    if os.path.exists(sent_path):
        value = read_json_file(sent_path, "%s sent.json" % trial_dir)
        moment = parse_time(value.get("sent")) if isinstance(value, dict) else None
        if moment is not None:
            return moment
    if observation is not None:
        moment = parse_time(observation.get("started"))
        if moment is not None:
            return moment
    try:
        return os.stat(launch_path).st_mtime
    except OSError:
        return None


def trusted_moment(trial_dir, launch, observation, sent, launch_path):
    """The moment that may place an unlisted launch in the run: its prompt-sent mark, else its observation's start, else, for a stopped or failed launch only, its record's file time."""
    moment = parse_time(sent.get("sent")) if isinstance(sent, dict) else None
    if moment is None and observation is not None:
        moment = parse_time(observation.get("started"))
    if moment is None and launch is not None and launch.get("status") in ("stopped", "launch_failed"):
        try:
            moment = os.stat(launch_path).st_mtime
        except OSError:
            moment = None
    return moment


def read_object(path, label):
    value = read_json_file(path, label)
    if not isinstance(value, dict):
        raise InputError("%s: not an object" % label)
    return value


def load_store(store, config, differences, incomplete, listed=None, recovery_listed=()):
    """Read the selected launches. `listed` is the set of launch numbers the run's record lists; None selects by --since.

    With a record, a launch it does not list belongs to the run when its number
    is above the smallest listed launch recovery did not write (a trial recovery
    wrote, or a launch failure under `launch_interrupted`: recovery's launches are
    older than the run's own; with every listed launch written by recovery, the
    highest of them), or when its trustworthy moment (`trusted_moment`) is at or
    after --since. It is then a difference (`launch_not_in_record`), unless its
    launch record is `stopped`: a launch stopped at LS24 step 3 or 8 is neither a
    trial nor a launch failure (LS24), is charged its reported cost (LS43) and is
    selected here. A listed launch before --since, that recovery did not write,
    is a difference (`launch_before_run`).
    """
    if not os.path.isdir(store):
        raise InputError("store: not a directory")
    lists = load_frozen_lists(store)
    for tool in sorted(config["write_tools"]):
        if not any(tool in item["served"] for item in lists):
            raise InputError("--write-tool names a tool that no frozen list in the store serves")
    present = sorted(int(name) for name in os.listdir(store) if name.isdigit() and os.path.isdir(os.path.join(store, name)))
    if listed is not None:
        for number in sorted(listed - set(present)):
            differences.append({"trial": number, "kind": "launch_missing",
                                "detail": "the run's record lists launch %d and the store holds no directory for it" % number})
    files = {}
    for number in present:
        trial_dir = os.path.join(store, str(number))
        launch_path = os.path.join(trial_dir, "launch.json")
        launch = read_object(launch_path, "trial %d launch.json" % number) if os.path.exists(launch_path) else None
        observation_path = os.path.join(trial_dir, "observation.json")
        observation = read_object(observation_path, "trial %d observation.json" % number) if os.path.exists(observation_path) else None
        sent_path = os.path.join(trial_dir, "sent.json")
        sent = read_object(sent_path, "trial %d sent.json" % number) if os.path.exists(sent_path) else None
        files[number] = (launch, observation, sent, launch_moment(trial_dir, observation, launch_path),
                         trusted_moment(trial_dir, launch, observation, sent, launch_path))

    def by_recovery(number):
        launch, observation = files[number][0], files[number][1]
        return (number in recovery_listed or (observation is not None and observation.get("recovered") is True)
                or (launch is not None and launch.get("status") == "launch_failed" and launch.get("row") == "launch_interrupted"))

    recovery_numbers = {n for n in (listed or ()) if n in recovery_listed or (n in files and by_recovery(n))}
    run_numbers = sorted(n for n in (listed or ()) if n not in recovery_numbers)

    def belongs_to_run(number, trusted):
        """An unlisted launch is this run's when its number is above the boundary, or when a trustworthy moment is at or after --since."""
        if run_numbers:
            if number > run_numbers[0]:
                return True
        elif recovery_numbers:
            if number > max(recovery_numbers):
                return True
        if by_recovery(number):
            return False
        return trusted is not None and config["since"] is not None and trusted >= config["since"]

    records, failures, stopped, notes = [], [], [], []
    classes, launches, selected = {}, {}, []
    before_since = unresolved = no_observation = outside = 0
    for number in present:
        launch, observation, sent, moment, trusted = files[number]
        trial_dir = os.path.join(store, str(number))
        status = launch.get("status") if launch else None
        launches[number] = launch
        if listed is not None and number not in listed:
            outside += 1
            if launch is not None and status == "launched" and observation is None:
                # LS33: every live run's recovery resolves each `launched` launch (a mark: a recovered trial; none: launch_interrupted)
                # before the pre-check, and a run that leaves one ends with an engine fault and no record.
                incomplete.append({"trial": number, "kind": "launch_unrecovered",
                                   "detail": "launch %d is `launched` with no observation record and the run's record does not list it: LS33's recovery resolves every such launch before the pre-check, so a run that wrote this record cannot have left it" % number})
                continue
            if not belongs_to_run(number, trusted):
                before_since += 1
                continue
            if observation is None and sent is None and launch is None:
                notes.append("launch %d has no launch record, no observation record and no prompt-sent mark: not a trial" % number)
                continue
            if not (observation is None and status == "stopped"):
                differences.append({"trial": number, "kind": "launch_not_in_record",
                                    "detail": "launch %d belongs to this run (numbered above its first listed launch, or at or after --since) and the run's record does not list it" % number})
                continue
        elif listed is None and config["since"] is not None and moment is not None and moment < config["since"]:
            before_since += 1
            continue
        elif (listed is not None and config["since"] is not None and moment is not None and moment < config["since"]
              and not by_recovery(number)):
            differences.append({"trial": number, "kind": "launch_before_run",
                                "detail": "launch %d is listed by the run's record and its moment is before --since: it is no launch of this run" % number})
        selected.append(number)
        if observation is not None:
            classes[number] = "trial"
            if status in ("launch_failed", "stopped"):
                differences.append({"trial": number, "kind": "launch_status",
                                    "detail": "the launch record says %s and an observation record exists" % status})
            check_launch_files(number, launch, observation, sent, differences)
            record = analyse_trial(number, trial_dir, observation, launch, served_for(lists, moment), config, differences, incomplete)
            records.append(record)
        elif status == "stopped":
            classes[number] = "stopped"
            check_unfinished_launch(number, launch, sent, differences)
            stop = launch.get("stop")
            if stop not in STOP_KINDS:
                differences.append({"trial": number, "kind": "stop_kind",
                                    "detail": "launch %d is stopped with stop %r, which is neither condition_changed nor model_changed (json-shapes 21a)" % (number, stop)})
            item = {"launch": number, "stop": stop if isinstance(stop, str) else "unknown", "cost": to_decimal(launch.get("cost"))}
            stopped.append(item)
            incomplete.append({"trial": number, "kind": "launch_stopped",
                               "detail": "launch %d was stopped at step 3 or 8 (%s): no prompt was sent, it is neither a trial nor a launch failure, and it is charged its reported cost%s" % (
                                   number, item["stop"], "" if item["cost"] is not None else " (none was reported: nothing is charged)")})
        elif status == "launch_failed":
            classes[number] = "failure"
            check_unfinished_launch(number, launch, sent, differences)
            row = launch.get("row")
            if row not in LAUNCH_ROWS:
                differences.append({"trial": number, "kind": "launch_row",
                                    "detail": "launch %d failed with the row %r, which is not one of LS30's launch rows" % (number, row)})
            failure = {"launch": number, "status": status, "row": row if isinstance(row, str) else "unknown",
                       "cost": to_decimal(launch.get("cost")), "prompt": launch.get("prompt")}
            failures.append(failure)
            kind = "launch_isolation" if failure["row"] == "launch_isolation" else "launch_failure"
            incomplete.append({"trial": number, "kind": kind,
                               "detail": "launch %d did not reach its prompt: %s%s" % (
                                   number, failure["row"], " (item 1 evidence: the isolation proof failed)" if kind == "launch_isolation" else "")})
        elif sent is not None:
            classes[number] = "trial"
            no_observation += 1
            differences.append({"trial": number, "kind": "no_observation", "detail": "the prompt was sent and no observation record exists"})
        elif launch is not None:
            classes[number] = "unresolved"
            unresolved += 1
            incomplete.append({"trial": number, "kind": "launch_unrecovered",
                               "detail": "launch %d has no prompt-sent mark and no failure record: recovery has not run on it" % number})
        else:
            classes[number] = "empty"
            notes.append("launch %d has no launch record, no observation record and no prompt-sent mark: not a trial" % number)
    if len(stopped) > 1:
        differences.append({"trial": None, "kind": "stopped_launches",
                            "detail": "%d launches are stopped (%s): a stopped launch ends its run, so at most one is" % (
                                len(stopped), ", ".join(str(item["launch"]) for item in stopped))})
    for item in stopped:
        if item["launch"] != max(selected):
            differences.append({"trial": item["launch"], "kind": "stopped_launch_not_last",
                                "detail": "launch %d is stopped and is not the run's highest-numbered launch (%d): a stopped launch ends its run" % (
                                    item["launch"], max(selected))})
    for failure in failures:
        if failure["row"] in LAUNCH_ROWS and failure["row"] != "launch_interrupted" and failure["launch"] != max(selected):
            differences.append({"trial": failure["launch"], "kind": "launch_failure_not_last",
                                "detail": "launch %d failed with %s and is not the run's highest-numbered launch (%d): every launch row but launch_interrupted stops the run (LS30)" % (
                                    failure["launch"], failure["row"], max(selected))})
    gaps = []
    if selected:
        inside = [number for number in present if min(selected) <= number <= max(selected)]
        gaps = [{"after": a, "before": b} for a, b in zip(inside, inside[1:]) if b - a > 1]
        for gap in gaps:
            missing = list(range(gap["after"] + 1, gap["before"]))
            incomplete.append({"trial": None, "kind": "launch_number_gap",
                               "detail": "no launch directory for launch number(s) %s between launches %d and %d: the engine numbers each launch as the highest number plus one" % (
                                   ", ".join(str(n) for n in missing), gap["after"], gap["before"])})
    return records, failures, stopped, notes, {
        "launch_directories": len(selected), "before_since": before_since, "unresolved": unresolved, "no_observation": no_observation,
        "not_in_record": outside, "classes": classes, "launches": launches, "number_gaps": gaps}


def check_unfinished_launch(number, launch, sent, differences):
    """A launch that failed or stopped never reached its prompt-sent mark (LS24, json-shapes 21a): it holds no mark, and its record is its directory's."""
    if sent is not None:
        differences.append({"trial": number, "kind": "sent_present",
                            "detail": "launch %d is %s and its directory holds a prompt-sent mark (sent.json)" % (number, launch.get("status"))})
    if launch.get("launch") != number:
        differences.append({"trial": number, "kind": "launch_number",
                            "detail": "the launch record says launch %r, its directory is %d" % (launch.get("launch"), number)})


def check_launch_files(number, launch, observation, sent, differences):
    """The file set of one launch directory (json-shapes 21a, 22): its observation needs a launch record and a prompt-sent mark."""
    def diff(kind, detail):
        differences.append({"trial": number, "kind": kind, "detail": detail})
    if launch is None:
        diff("launch_record_missing", "the launch directory holds an observation record and no launch record")
    elif launch.get("launch") != number:
        diff("launch_number", "the launch record says launch %r, its directory is %d" % (launch.get("launch"), number))
    if observation.get("launch") != number:
        diff("launch_number", "the observation record says launch %r, its directory is %d" % (observation.get("launch"), number))
    if sent is None:
        diff("sent_missing", "the launch directory holds an observation record and no prompt-sent mark (sent.json)")
        return
    if sent.get("launch") != number:
        diff("launch_number", "the prompt-sent mark says launch %r, its directory is %d" % (sent.get("launch"), number))
    if observation.get("started") != sent.get("sent"):
        diff("started_sent", "the observation record's started is %r, the prompt-sent mark's sent is %r (json-shapes 22: started is the mark's sent)" % (
            observation.get("started"), sent.get("sent")))


def stat(values, limit, unit, records, figure, **extra):
    present = [v for v in values if v is not None]
    excluded = Counter(r["excluded"][figure] for r in records if figure in r["excluded"])
    figures = {"unit": unit, "limit": limit, "max_seen": max(present) if present else None,
               "measured_" + unit: len(present), "over": sum(1 for v in present if v > limit),
               "at": sum(1 for v in present if v == limit), "excluded_trials": dict(excluded)}
    figures.update(extra)
    return figures


def measure(records, config):
    """DR12 figures, each against its LS16 limit, in the unit of its denominator."""
    trials = [r for r in records if not r["recovered"]]
    figures = {}
    figures["turns"] = stat([r["turns"] for r in trials], LIMITS["turns"], "trials", records, "turns")
    figures["wall_seconds"] = stat([r["wall_seconds"] for r in trials], LIMITS["wall_seconds"], "trials", records, "wall_seconds")
    figures["cost_usd"] = stat([r["reported"] for r in trials], LIMITS["cost_usd"], "trials", records, "cost_usd")
    figures["forwarded_in_all"] = stat([r["forwarded_in_all"] for r in trials], LIMITS["all_tools"], "trials", records, "forwarded_in_all")
    read_counts, write_counts = [], []
    for r in trials:
        for name, count in r["forwarded_per_tool"].items():
            (write_counts if name in config["write_tools"] else read_counts).append(count)
    figures["forwarded_per_tool_read"] = stat(read_counts, LIMITS["per_tool_read"], "pairs", records, "forwarded_per_tool_read")
    figures["forwarded_per_tool_write"] = stat(write_counts, LIMITS["per_tool_write"], "pairs", records, "forwarded_per_tool_write")
    no_result = sum(r["calls_no_result"] for r in trials)
    lower = [bound for r in trials for bound in r["no_result_lower_bounds"]]
    figures["call_seconds_upper_bound"] = stat(
        [value for r in trials for value in r["latencies"]], LIMITS["call_seconds"], "calls", records, "call_seconds_upper_bound",
        calls_without_result_line=no_result, calls_without_timestamp=sum(r["calls_no_timestamp"] for r in trials),
        no_result_lower_bound_max_seconds=max(lower) if lower else None,
        note="an upper bound on the subject's time: it includes Claude Code's own overhead between the lines")
    figures["call_seconds_early_arrival"] = stat(
        [value for r in trials for value in r["early_latencies"]], LIMITS["call_seconds"], "calls", records, "call_seconds_early_arrival",
        note="calls whose journal line precedes their stream line: left out of the upper bound, whose interval is not the subject's time")
    figures["result_chars"] = stat([c for r in trials for c, _ in r["result_sizes"]], LIMITS["result_chars"], "calls", records, "result_chars",
                                   calls_without_result_line=no_result)
    figures["result_bytes"] = stat([b for r in trials for _, b in r["result_sizes"]], LIMITS["result_bytes"], "calls", records, "result_bytes",
                                   calls_without_result_line=no_result)
    return figures


def limit_differences(records, differences, advisories, config):
    """A value over its limit, where the trial's end kind does not account for it.

    A figure the agent's behaviour alone can push over a limit (a result over
    result_size_chars, a cost or a turn count over its limit on an end Claude
    Code itself produced, a wall time over trial_timeout_seconds by no more
    than the 1 s resolution) is an advisory for the owner (DR14), not a
    difference: exit 1 means a store or engine discrepancy. The end Claude Code
    produced is the record's end (`result`, `turn_limit`, `dollar_limit`), or,
    for a `harness_stop` trial whose stream holds a classified result event,
    that result's own end kind (LS29): `pql` stopped the process after Claude
    Code had already reported.
    """
    for r in records:
        if r["recovered"]:
            continue
        end = r["end"]
        produced = r["result_end"] if end == "harness_stop" and r["result_end"] else end
        checks = [
            ("turns", r["turns"], LIMITS["turns"], produced == "turn_limit"),
            ("wall time", r["wall_seconds"], LIMITS["wall_seconds"], end == "timeout"),
            ("cost", r["reported"], LIMITS["cost_usd"], False),
            ("forwarded calls in all", r["forwarded_in_all"], LIMITS["all_tools"], False),
        ]
        for name, count in sorted(r["forwarded_per_tool"].items(), key=lambda pair: str(pair[0])):
            checks.append(("forwarded calls to tool %s" % name, count, tool_cap(name, config), False))
        for label, value, limit, allowed in checks:
            if value is None or value <= limit or allowed:
                continue
            shown = decimal_text(value) if isinstance(value, Decimal) else value
            if label in ("cost", "turns") and produced in CLAUDE_CODE_ENDS:
                advisories.append({"trial": r["trial"], "kind": "limit_advisory_owner",
                                   "detail": "a trial whose end Claude Code produced (%s) reports %s %s, over its limit %s: Claude Code itself went past it, so this is for the owner (DR14)" % (
                                       produced, label, shown, limit)})
            elif label == "wall time" and value - limit <= LIMITS["resolution_seconds"]:
                advisories.append({"trial": r["trial"], "kind": "limit_advisory_owner",
                                   "detail": "wall time %s is over its limit %s by no more than the %s s resolution: for the owner (DR14)" % (
                                       shown, limit, LIMITS["resolution_seconds"])})
            else:
                differences.append({"trial": r["trial"], "kind": "limit", "detail": "%s %s is over its limit %s" % (label, shown, limit)})
        for value in r["latencies"]:
            if value > LIMITS["call_seconds"]:
                advisories.append({"trial": r["trial"], "kind": "limit_advisory",
                                   "detail": "a call's upper-bound latency is %.3f s, over %s: the stream's overhead is part of it, so this is advice and not a difference" % (value, LIMITS["call_seconds"])})
        for chars, size in r["result_sizes"]:
            if chars > LIMITS["result_chars"]:
                advisories.append({"trial": r["trial"], "kind": "limit_advisory",
                                   "detail": "a forwarded result of %d characters is over result_size_chars %d: item 1 evidence, not a difference" % (chars, LIMITS["result_chars"])})
            if size > LIMITS["result_bytes"]:
                differences.append({"trial": r["trial"], "kind": "limit", "detail": "a result of %d canonical bytes is over result_bytes %d" % (size, LIMITS["result_bytes"])})


def run_summary(records, failures, stopped, selection):
    trials = records
    ends = Counter(r["end"] for r in trials)
    errored = [r for r in trials if r["errored_row"] is not None]
    launch_cost = sum((f["cost"] for f in failures + stopped if f["cost"] is not None), Decimal(0))
    reported_total = sum((r["cost_reported_stored"] for r in trials if r["cost_reported_stored"] is not None), Decimal(0)) + launch_cost
    charged_total = sum((r["cost_charged_stored"] for r in trials if r["cost_charged_stored"] is not None), Decimal(0)) + launch_cost
    reported_re = sum((r["cost_reported_recomputed"] for r in trials if r["cost_reported_recomputed"] is not None), Decimal(0)) + launch_cost
    charged_re = sum((r["cost_charged_recomputed"] for r in trials if r["cost_charged_recomputed"] is not None), Decimal(0)) + launch_cost
    versions = sorted({r["observation"].get("claude_code_version") for r in trials if r["observation"].get("claude_code_version")})
    outcomes = Counter(r["observation"].get("outcome") for r in trials)
    reads = Counter()
    for r in trials:
        reads.update(r["listing_reads"])
    return {
        "trials": len(trials), "recovered": sum(1 for r in trials if r["recovered"]), "errored": len(errored),
        "stopped_launches": len(stopped),
        "launches_selected": len(trials) + len(failures) + len(stopped) + selection["unresolved"] + selection["no_observation"],
        "launches_before_since": selection["before_since"], "launches_not_in_record": selection["not_in_record"],
        "launch_number_gaps": selection["number_gaps"],
        "listing_rechecked_trials": sum(1 for r in trials if r["listing_rechecked"]),
        "listing_replies_read_by_request_id": reads["request_id"], "listing_replies_read_as_last_reply": reads["last_reply"],
        "end_kinds": dict(ends), "outcomes": dict(outcomes),
        "launch_cost_reported": decimal_text(launch_cost),
        "cost_reported_recorded": decimal_text(reported_total), "cost_reported_recomputed": decimal_text(reported_re),
        "cost_charged_recorded": decimal_text(charged_total), "cost_charged_recomputed": decimal_text(charged_re),
        "claude_code_versions": versions,
    }


def launch_failure_summary(failures):
    return {
        "count": len(failures), "by_row": dict(Counter(f["row"] for f in failures)),
        "cost_reported": decimal_text(sum((f["cost"] for f in failures if f["cost"] is not None), Decimal(0))),
        "without_reported_cost": sum(1 for f in failures if f["cost"] is None),
        "launches": [{"launch": f["launch"], "row": f["row"], "cost": decimal_text(f["cost"])} for f in failures],
    }


def shape_name(shape):
    return shape[0] if shape[1] is None else "%s/%s" % shape


def shape_known(shape):
    return shape in KNOWN_SHAPES or shape[0] == "result"


def dr13(records, failures):
    trials = [r for r in records if not r["recovered"]]
    # Item 2 (helper restart): a trial counts when no row stopped it before the gateway's own (LS30's order), a launch failure always.
    gateway_at = ROW_ORDER.index("gateway_failure")
    counted = [r for r in records if r["errored_row"] is None or (r["errored_row"] in ROW_ORDER and ROW_ORDER.index(r["errored_row"]) >= gateway_at)]
    rows = Counter(r["errored_row"] for r in records if r["errored_row"] is not None)
    rows.update(f["row"] for f in failures)
    derived = Counter(row for r in trials for row in r["derived_rows"])
    counts = lambda key: sum(r["stream_counts"][key] for r in trials)
    shapes = Counter()
    for r in trials:
        shapes.update(r["shapes"])
    return {
        "event_shapes": {shape_name(shape): count for shape, count in sorted(shapes.items(), key=lambda pair: shape_name(pair[0]))},
        "unknown_event_shapes": {shape_name(shape): count for shape, count in sorted(shapes.items(), key=lambda pair: shape_name(pair[0]))
                                 if not shape_known(shape)},
        "calls_total": sum(r["calls"] for r in trials),
        "forwarded_calls": sum(r["forwarded_in_all"] for r in trials),
        "early_journal_calls": sum(r["early_calls"] for r in trials),
        "trials_with_early_calls": sum(1 for r in trials if r["early_calls"]),
        "rejected_calls": sum(r["rejected_calls"] for r in trials),
        "unjournaled_calls": sum(r["unjournaled_calls"] for r in trials),
        "unpaired_journal_entries": sum(r["unpaired_entries"] for r in trials),
        "unpaired_entries_before_any_tool_use_line": sum(r["unpaired_before_tool_use"] for r in trials),
        "unpaired_entries_with_no_tool_use_line": sum(r["unpaired_no_tool_use"] for r in trials),
        "unserved_name_calls": sum(r["unserved_calls"] for r in trials),
        "result_size_unmeasured": sum(r["result_unmeasured"] for r in trials),
        "errored_rows": dict(rows),
        "item2_launches_counted": len(failures) + len(counted),
        "item2_left_out": len(records) - len(counted),
        "gateway_failure": rows.get("gateway_failure", 0),
        "launch_helper": rows.get("launch_helper", 0),
        "launch_isolation": rows.get("launch_isolation", 0),
        "api_retry_events": counts("api_retry"),
        "synthetic_messages": counts("synthetic"),
        "rejected_rate_events": counts("rejected_rate"),
        "unclassified_results": counts("unclassified_results"),
        "derived_rows": dict(derived),
        "derived_rows_per_trial": {str(r["trial"]): r["derived_rows"] for r in trials},
    }


def read_record(path):
    """The run's stored record: spent and the launches steering.trials and steering.launch_failures list (json-shapes 23)."""
    value = read_json_file(path, "record")
    try:
        steering = value["steering"]
        spent = to_decimal(steering["spent"])
        trial_items, failure_items = steering["trials"], steering["launch_failures"]
    except (KeyError, TypeError):
        raise InputError("record: no steering member with spent, trials and launch_failures")
    if spent is None:
        raise InputError("record: steering.spent is not a decimal")
    if not isinstance(trial_items, list) or not isinstance(failure_items, list):
        raise InputError("record: steering.trials or steering.launch_failures is not an array")

    def launch_of(item, label):
        if not isinstance(item, dict) or "launch" not in item:
            raise InputError("record: a %s entry has no launch member" % label)
        launch = item["launch"]
        if launch is None and label == "launch_failures":
            return None
        if isinstance(launch, bool) or not isinstance(launch, int) or launch < 1:
            raise InputError("record: a %s entry's launch is not a positive integer" % label)
        return launch
    trials = [launch_of(item, "trials") for item in trial_items]
    failures = [launch_of(item, "launch_failures") for item in failure_items]
    stop = steering.get("stop")
    stop_kind = stop.get("kind") if isinstance(stop, dict) and isinstance(stop.get("kind"), str) else None
    return {"spent": spent, "trials": trials, "failures": [n for n in failures if n is not None],
            "trial_items": trial_items, "failure_items": [item for item in failure_items if item["launch"] is not None],
            "all_failure_items": failure_items, "failures_without_launch": sum(1 for n in failures if n is None),
            "stop_kind": stop_kind}


def recovery_launches(recorded):
    """The launches the record lists that recovery wrote (LS33): a trial under `recovered`, a launch failure under `launch_interrupted`."""
    return ({item["launch"] for item in recorded["trial_items"] if isinstance(item, dict) and item.get("errored_row") == "recovered"}
            | {item["launch"] for item in recorded["failure_items"] if isinstance(item, dict) and item.get("row") == "launch_interrupted"})


# json-shapes 23: a trial summary and a launch-failure entry, no other member.
TRIAL_MEMBERS = ("launch", "prompt", "index", "outcome", "errored_row", "end", "cost_charged", "claude_code_version")
FAILURE_MEMBERS = ("launch", "prompt", "row")


def compare_record_entries(recorded, records, failures, selection, differences):
    """Each entry of the run's record against the store (json-shapes 23, LS34).

    A trial summary is compared member by member with the observation record
    (and its prompt with the launch record's); a launch failure's row and prompt
    with the launch record. The two arrays are compared with the store's
    classification of each launch, so a trial listed as a failure (or the
    reverse), a stopped launch listed at all, and a launch listed twice are
    differences even when the counts agree.
    """
    classes, launches = selection["classes"], selection["launches"]
    by_trial = {r["trial"]: r for r in records}

    def diff(number, detail):
        differences.append({"trial": number, "kind": "record_entry", "detail": detail})

    # json-shapes 23: both arrays are in run order, recovery's entries first, each part in launch order.
    def order_key(item, is_recovery):
        launch = item["launch"]
        return (0 if is_recovery else 1, 0 if launch is None else 1, launch if launch is not None else 0)
    for label, items, test in (("trials", recorded["trial_items"], lambda item: item.get("errored_row") == "recovered"
                                or (by_trial.get(item["launch"]) or {}).get("recovered") is True),
                               ("launch_failures", recorded["all_failure_items"], lambda item: item.get("row") == "launch_interrupted")):
        keys = [order_key(item, test(item)) for item in items]
        if keys != sorted(keys):
            diff(None, "the record's steering.%s are not in run order, recovery's first and each part by launch (json-shapes 23): %s" % (
                label, [item["launch"] for item in items]))
    seen = Counter(recorded["trials"]) + Counter(recorded["failures"])
    for number, count in sorted(seen.items()):
        if count > 1:
            diff(number, "the record lists launch %d %d times" % (number, count))
    for item in recorded["trial_items"]:
        number = item["launch"]
        for member in sorted(set(item) - set(TRIAL_MEMBERS)):
            diff(number, "a steering.trials entry holds the member %r, which json-shapes 23 does not give it" % member)
        for member in TRIAL_MEMBERS:
            if member not in item:
                diff(number, "the steering.trials entry for launch %d has no %s member" % (number, member))
        cls = classes.get(number)
        if cls is None:
            continue  # launch_missing already
        if cls != "trial":
            diff(number, "the record lists launch %d as a trial, the store holds it as %s" % (number, {
                "stopped": "a stopped launch (neither a trial nor a launch failure)", "failure": "a launch failure",
                "unresolved": "a launch with no prompt-sent mark", "empty": "no launch"}[cls]))
            continue
        record = by_trial.get(number)
        if record is None:
            continue  # no_observation already
        observation, launch = record["observation"], launches.get(number)
        if isinstance(launch, dict) and observation.get("prompt") != launch.get("prompt"):
            diff(number, "the observation record's prompt for launch %d is %r, the launch record's is %r" % (number, observation.get("prompt"), launch.get("prompt")))
        for member in TRIAL_MEMBERS[1:]:
            if member not in item:
                continue
            stored = observation.get(member)
            if member == "cost_charged":
                same = to_decimal(item[member]) is not None and to_decimal(item[member]) == to_decimal(stored)
            else:
                same = item[member] == stored and type(item[member]) is type(stored)
            if not same:
                diff(number, "the record's %s for launch %d is %r, the observation record's is %r" % (member, number, item[member], stored))
    for item in recorded["failure_items"]:
        number = item["launch"]
        for member in sorted(set(item) - set(FAILURE_MEMBERS)):
            diff(number, "a steering.launch_failures entry holds the member %r, which json-shapes 23 does not give it" % member)
        for member in FAILURE_MEMBERS:
            if member not in item:
                diff(number, "the steering.launch_failures entry for launch %d has no %s member" % (number, member))
        cls = classes.get(number)
        if cls is None:
            continue
        if cls != "failure":
            diff(number, "the record lists launch %d as a launch failure, the store holds it as %s" % (number, {
                "trial": "a trial", "stopped": "a stopped launch (neither a trial nor a launch failure)",
                "unresolved": "a launch with no prompt-sent mark", "empty": "no launch"}[cls]))
            continue
        launch = launches.get(number) or {}
        for member, stored in (("prompt", launch.get("prompt")), ("row", launch.get("row"))):
            if member in item and item[member] != stored:
                diff(number, "the record's %s for launch %d is %r, the launch record's is %r" % (member, number, item[member], stored))


def build_report(args):
    config = {"worst_case": DEFAULT_WORST_CASE, "worst_case_given": False,
              "write_tools": set(args.write_tool or []), "since": None, "smoke": args.smoke}
    if args.worst_case is not None:
        parsed = to_decimal(args.worst_case)
        if parsed is None:
            raise InputError("--worst-case is not a decimal")
        config["worst_case"], config["worst_case_given"] = parsed, True
    if args.since is not None:
        config["since"] = parse_time(args.since)
        if config["since"] is None:
            raise InputError("--since is not an RFC 3339 time")
    differences, incomplete, advisories = [], [], []
    recorded = read_record(args.record) if args.record else None
    listed = (set(recorded["trials"]) | set(recorded["failures"])) if recorded else None
    records, failures, stopped, notes, selection = load_store(args.store, config, differences, incomplete, listed,
                                                              recovery_launches(recorded) if recorded else ())
    if recorded is None and not records and not failures and not stopped and not selection["unresolved"] and not selection["no_observation"]:
        raise InputError("the store holds no launch in the selection%s" % (
            " (%d launch(es) are before --since)" % selection["before_since"] if selection["before_since"] else ""))
    api = None
    if args.api_log:
        api = compare_api(records, read_api_log(args.api_log), differences, incomplete, config["since"])
    figures = measure(records, config)
    limit_differences(records, differences, advisories, config)
    run = run_summary(records, failures, stopped, selection)
    not_measurable = [
        "time from TERM to exit: process.json holds only the process group and its start time",
        "outcome held or not held in full: it needs the prompt's tool sets, which the store does not hold; only LS28's non-result end and no-call rules are checked",
    ]
    if recorded:
        selected_trials = len(records) + selection["no_observation"]
        selected_failures = len(failures) + selection["unresolved"]
        if len(recorded["trials"]) != selected_trials:
            differences.append({"trial": None, "kind": "record_count", "detail": "the record lists %d trial(s), the store holds %d for them" % (
                len(recorded["trials"]), selected_trials)})
        if len(recorded["failures"]) != selected_failures:
            differences.append({"trial": None, "kind": "record_count", "detail": "the record lists %d launch failure(s) with a launch, the store holds %d for them" % (
                len(recorded["failures"]), selected_failures)})
        compare_record_entries(recorded, records, failures, selection, differences)
        for item in stopped:
            if item["stop"] not in STOP_KINDS:
                continue  # reported once, as stop_kind, by the store read
            if recorded["stop_kind"] is None:
                incomplete.append({"trial": item["launch"], "kind": "stop_kind_unread",
                                   "detail": "the record holds no steering.stop.kind to compare with launch %d's stop %s" % (item["launch"], item["stop"])})
            elif recorded["stop_kind"] != item["stop"]:
                differences.append({"trial": item["launch"], "kind": "stop_kind",
                                    "detail": "launch %d is stopped with %s (LS24), the record's stop kind is %s" % (item["launch"], item["stop"], recorded["stop_kind"])})
        # LS30: every launch row but launch_interrupted stops the run with launch_failed (LS31); json-shapes 23's stop row agrees.
        stopping = [f for f in failures if f["row"] in LAUNCH_ROWS and f["row"] != "launch_interrupted"]
        if stopping and recorded["stop_kind"] is not None and recorded["stop_kind"] != "launch_failed":
            differences.append({"trial": stopping[-1]["launch"], "kind": "record_entry",
                                "detail": "launch %d failed with %s, which stops the run with launch_failed (LS30, LS31), and the record's stop kind is %s (json-shapes 23)" % (
                                    stopping[-1]["launch"], stopping[-1]["row"], recorded["stop_kind"])})
        # LS24 step 8: model_changed before the prompt is a stopped launch; after it, a trial this run launched (LS31).
        if (recorded["stop_kind"] == "model_changed" and not stopped
                and not any(n not in recovery_launches(recorded) for n in recorded["trials"])):
            differences.append({"trial": None, "kind": "stop_kind",
                                "detail": "the record's stop kind is model_changed and it lists no trial this run launched, so a launch must be stopped at LS24 step 8, and no stopped launch belongs to the run"})
        # json-shapes 23 stop row, LS31: launch_failed ends on a launch row other than launch_interrupted (the tool-list check's has no launch).
        if recorded["stop_kind"] == "launch_failed":
            last = recorded["all_failure_items"][-1] if recorded["all_failure_items"] else None
            if not (isinstance(last, dict) and last.get("row") not in (None, "launch_interrupted")):
                differences.append({"trial": None, "kind": "record_entry",
                                    "detail": "the record's stop kind is launch_failed and the last entry of its launch_failures is not a launch row other than launch_interrupted (json-shapes 23, LS31)"})
        # LS45: condition_changed at the tool-list check comes before any trial; later ones stop at LS24 step 3, a stopped launch.
        if (recorded["stop_kind"] == "condition_changed" and not stopped
                and any(n not in recovery_launches(recorded) for n in recorded["trials"])):
            differences.append({"trial": None, "kind": "stop_kind",
                                "detail": "the record's stop kind is condition_changed and it lists a trial this run launched, so the stop came at LS24 step 3 as a stopped launch, and no stopped launch belongs to the run (LS45)"})
        if run["launches_selected"] == 0:
            incomplete.append({"trial": None, "kind": "no_launch",
                               "detail": "no launch of the store belongs to the run: nothing was measured"})
        run["record_launch_failures_without_launch"] = recorded["failures_without_launch"]
        spent = recorded["spent"]
        if spent != Decimal(run["cost_charged_recomputed"]):
            differences.append({"trial": None, "kind": "spent", "detail": "the record's spent is %s, the selected launches charge %s" % (
                decimal_text(spent), run["cost_charged_recomputed"])})
    else:
        incomplete.append({"trial": None, "kind": "no_record",
                           "detail": "no --record: the launches are selected by --since or all of them, and spent is not compared"})
        not_measurable.append("the run's spent against the stored record: the namespace directory holds no run record (pass --record to compare)")
    dr13_figures = dr13(records, failures)
    owner_review = owner_review_items(records, failures, advisories, dr13_figures, config, recorded)
    if differences:
        status = "differences"
    elif owner_review:
        status = "owner_review"
    elif incomplete:
        status = "incomplete"
    else:
        status = "clean"
    return {
        "status": status,
        "clean": not differences,
        "complete": not incomplete,
        "differences": differences,
        "incomplete": incomplete,
        "owner_review": owner_review,
        "advisories": advisories,
        "run": run,
        "launch_failures": launch_failure_summary(failures),
        "stopped_launches": [{"launch": item["launch"], "stop": item["stop"], "cost": decimal_text(item["cost"])} for item in stopped],
        "limits": figures,
        "dr13": dr13_figures,
        "api": api,
        "api_mode": "log" if args.api_log else "none",
        "not_measurable": not_measurable,
        "notes": notes,
        "trial_ids": [r["trial"] for r in records],
    }


def owner_review_items(records, failures, advisories, figures, config, recorded=None):
    """What the owner must see before a run with no difference counts as read (DR14, DAE8, DR8).

    A trial that ended `turn_limit`, `dollar_limit` or `timeout`; a
    `transcript_unclassified` or `gateway_failure` row; a `call_mismatch` (a
    stored or derived row, or an unjournaled call or unpaired journal entry:
    DAE8); an event shape LS29 and LS30 do not name; every launch failure,
    whatever its row, the failure at the tool-list check included; a
    `limit_advisory_owner` advisory; and, in smoke 1, a run in which no trial
    forwarded a call to a write tool (DR8: the write limits are not observed).
    """
    items = []
    for r in records:
        if r["end"] in ("turn_limit", "dollar_limit", "timeout"):
            items.append({"trial": r["trial"], "kind": "end_kind", "detail": "the trial ended %s" % r["end"]})
        if r["errored_row"] == "transcript_unclassified" or "transcript_unclassified" in r["derived_rows"]:
            items.append({"trial": r["trial"], "kind": "transcript_unclassified", "detail": "a result event LS29 cannot classify"})
        if r["errored_row"] == "gateway_failure":
            items.append({"trial": r["trial"], "kind": "gateway_failure", "detail": "the record's errored row is gateway_failure"})
        if r["errored_row"] == "call_mismatch" or "call_mismatch" in r["derived_rows"] or r["unjournaled_calls"] or r["unpaired_entries"]:
            items.append({"trial": r["trial"], "kind": "call_mismatch",
                          "detail": "the transcript and the journal differ (LS27): %d unjournaled call(s), %d unpaired journal entr%s (DAE8)" % (
                              r["unjournaled_calls"], r["unpaired_entries"], "y" if r["unpaired_entries"] == 1 else "ies")})
        unknown = {shape_name(shape): count for shape, count in r["shapes"].items() if not shape_known(shape)}
        if unknown:
            items.append({"trial": r["trial"], "kind": "unknown_event_shape",
                          "detail": "event shape(s) that LS29 and LS30 do not name: %s" % json.dumps(unknown, sort_keys=True)})
    for f in failures:
        items.append({"trial": f["launch"], "kind": "launch_failure", "detail": "launch %d failed with the row %s" % (f["launch"], f["row"])})
    if recorded:
        for item in recorded["all_failure_items"]:
            if item["launch"] is None:
                items.append({"trial": None, "kind": "launch_failure", "detail": "the record lists a launch failure with no launch (the tool-list check): the row %s" % (
                    item.get("row") if isinstance(item.get("row"), str) else "unknown")})
    for item in advisories:
        if item["kind"] == "limit_advisory_owner":
            items.append({"trial": item["trial"], "kind": "limit_advisory_owner", "detail": item["detail"]})
    if config["smoke"] == "1" and not any(
            count for r in records if not r["recovered"] for name, count in r["forwarded_per_tool"].items() if name in config["write_tools"]):
        items.append({"trial": None, "kind": "no_write_forwarded",
                      "detail": "no trial forwarded a call to a write tool (%s): the write limits are not observed, and the owner rules on whether to run again (DR8)" % (
                          ", ".join(sorted(config["write_tools"])))})
    return items


def exit_code(report):
    """2 is an error (main), then 1 differences, 4 the owner must review, 3 something unevaluated, 0."""
    if report["differences"]:
        return 1
    if report["owner_review"]:
        return 4
    return 3 if report["incomplete"] else 0


def _jsonable(value):
    if isinstance(value, dict):
        return {k: _jsonable(v) for k, v in value.items()}
    if isinstance(value, (list, tuple)):
        return [_jsonable(v) for v in value]
    if isinstance(value, Decimal):
        return decimal_text(value)
    return value


def public_summary(report):
    run = report["run"]
    calls = {key: value for key, value in report["dr13"].items() if key not in ("derived_rows_per_trial", "event_shapes", "unknown_event_shapes")}
    calls["unknown_event_shape_count"] = sum(report["dr13"]["unknown_event_shapes"].values())
    return {
        "comparison": report["status"],
        "difference_count": len(report["differences"]),
        "differences_by_kind": dict(Counter(d["kind"] for d in report["differences"])),
        "incomplete_count": len(report["incomplete"]),
        "incomplete_by_kind": dict(Counter(d["kind"] for d in report["incomplete"])),
        "owner_review_count": len(report["owner_review"]),
        "owner_review_by_kind": dict(Counter(d["kind"] for d in report["owner_review"])),
        "advisory_count": len(report["advisories"]),
        "trials": run["trials"], "recovered_trials": run["recovered"], "errored_trials": run["errored"],
        "launch_failures": {"count": report["launch_failures"]["count"], "by_row": report["launch_failures"]["by_row"]},
        "stopped_launches": run["stopped_launches"], "launches_not_in_record": run["launches_not_in_record"],
        "end_kinds": run["end_kinds"],
        "cost_reported_usd": run["cost_reported_recomputed"], "cost_charged_usd": run["cost_charged_recomputed"],
        "claude_code_versions": run["claude_code_versions"],
        "limits": {name: {key: _jsonable(value[key]) for key in value if key != "note"} for name, value in report["limits"].items()},
        "calls": calls,
    }


def render_figure(name, value):
    unit = value["unit"]
    text = "  %s: limit %s, max seen %s over %d measured %s, over limit in %d, at limit in %d" % (
        name, value["limit"], value["max_seen"], value["measured_" + unit], unit, value["over"], value["at"])
    if value["excluded_trials"]:
        text += "; trials excluded: %s" % json.dumps(value["excluded_trials"], sort_keys=True)
    if "calls_without_result_line" in value:
        text += "; calls with no result line: %d" % value["calls_without_result_line"]
    if value.get("no_result_lower_bound_max_seconds") is not None:
        text += " (lower bound up to %.3f s)" % value["no_result_lower_bound_max_seconds"]
    if value.get("calls_without_timestamp"):
        text += "; calls with no timestamp: %d" % value["calls_without_timestamp"]
    if value.get("note"):
        text += " (%s)" % value["note"]
    return text


def render_text(report):
    out = []
    run = report["run"]
    both = "%d item(s) for the owner to review, %d incomplete" % (len(report["owner_review"]), len(report["incomplete"]))
    headline = {"clean": "clean", "incomplete": "no differences, but %s" % both,
                "owner_review": "no differences, but %s" % both,
                "differences": "%d difference(s), %s" % (len(report["differences"]), both)}[report["status"]]
    out.append("steering smoke comparison: %s" % headline)
    out.append("trials: %d (recovered %d), errored: %d, launch failures: %d, stopped launches: %d, end kinds: %s" % (
        run["trials"], run["recovered"], run["errored"], report["launch_failures"]["count"], run["stopped_launches"], json.dumps(run["end_kinds"], sort_keys=True)))
    out.append("store launches outside the run (not in the record): %d" % run["launches_not_in_record"])
    if run["launches_before_since"]:
        out.append("store launches of earlier runs (below the run's first launch), left out: %d" % run["launches_before_since"])
    if run["launch_number_gaps"]:
        out.append("launch numbers missing between the selected launches (incomplete): %s" % json.dumps(run["launch_number_gaps"]))
    if report["api"] is not None and report["api"]["before_since"]:
        out.append("API log entries before --since, left out: %d" % report["api"]["before_since"])
    out.append("trials whose stored listing was re-checked: %d (replies read by request id: %d, as the last reply: %d)" % (
        run["listing_rechecked_trials"], run["listing_replies_read_by_request_id"], run["listing_replies_read_as_last_reply"]))
    out.append("cost reported: %s (recorded %s), charged: %s (recorded %s), of which launch failures reported %s" % (
        run["cost_reported_recomputed"], run["cost_reported_recorded"], run["cost_charged_recomputed"], run["cost_charged_recorded"], run["launch_cost_reported"]))
    out.append("claude code: %s" % (", ".join(run["claude_code_versions"]) or "not recorded"))
    out.append("limits (LS16):")
    for name, value in report["limits"].items():
        out.append(render_figure(name, value))
    calls = {key: value for key, value in report["dr13"].items() if key not in ("derived_rows_per_trial", "event_shapes", "unknown_event_shapes")}
    out.append("calls: %s" % json.dumps(calls, sort_keys=True))
    out.append("event shapes after the prompt (type/subtype): %s" % json.dumps(report["dr13"]["event_shapes"], sort_keys=True))
    out.append("unknown event shapes: %s" % json.dumps(report["dr13"]["unknown_event_shapes"], sort_keys=True))
    out.append("derived rows per trial: %s" % json.dumps(report["dr13"]["derived_rows_per_trial"], sort_keys=True))
    if report["launch_failures"]["count"]:
        out.append("launch failures by row: %s" % json.dumps(report["launch_failures"]["by_row"], sort_keys=True))
    if report["api"] is not None:
        out.append("API log: %d requests expected from the journal (%d more optional), %d seen" % (
            report["api"]["expected"], report["api"]["optional_expected"], report["api"]["seen"]))
    for item in report["not_measurable"]:
        out.append("not measurable: %s" % item)
    for note in report["notes"]:
        out.append("note: %s" % note)
    for item in report["advisories"]:
        out.append("advisory [%s] trial %s: %s" % (item["kind"], item["trial"], item["detail"]))
    for item in report["owner_review"]:
        out.append("owner review [%s] trial %s: %s" % (item["kind"], item["trial"], item["detail"]))
    for item in report["incomplete"]:
        out.append("incomplete: [%s] trial %s: %s" % (item["kind"], item["trial"], item["detail"]))
    for d in report["differences"]:
        where = "trial %s" % d["trial"] if d["trial"] is not None else "run"
        out.append("DIFFERENCE [%s] %s: %s" % (d["kind"], where, d["detail"]))
    return "\n".join(out) + "\n"


def render_public(summary):
    out = ["comparison: %s (%d difference(s), %d incomplete, %d for owner review)" % (
        summary["comparison"], summary["difference_count"], summary["incomplete_count"], summary["owner_review_count"])]
    if summary["owner_review_by_kind"]:
        out.append("owner review kinds: %s" % json.dumps(summary["owner_review_by_kind"], sort_keys=True))
    if summary["differences_by_kind"]:
        out.append("difference kinds: %s" % json.dumps(summary["differences_by_kind"], sort_keys=True))
    if summary["incomplete_by_kind"]:
        out.append("incomplete kinds: %s" % json.dumps(summary["incomplete_by_kind"], sort_keys=True))
    out.append("trials: %d (recovered %d), errored: %d, launch failures: %d, stopped launches: %d, store launches not in the record: %d" % (
        summary["trials"], summary["recovered_trials"], summary["errored_trials"], summary["launch_failures"]["count"],
        summary["stopped_launches"], summary["launches_not_in_record"]))
    out.append("end kinds: %s" % json.dumps(summary["end_kinds"], sort_keys=True))
    out.append("cost reported: %s USD, charged: %s USD" % (summary["cost_reported_usd"], summary["cost_charged_usd"]))
    out.append("claude code version: %s" % (", ".join(summary["claude_code_versions"]) or "not recorded"))
    for name, value in summary["limits"].items():
        unit = value["unit"]
        out.append("%s: limit %s, max seen %s, measured in %d %s, over in %d, at in %d, trials excluded %s" % (
            name, value["limit"], value["max_seen"], value["measured_" + unit], unit, value["over"], value["at"],
            json.dumps(value["excluded_trials"], sort_keys=True)))
    out.append("calls: %s" % json.dumps(summary["calls"], sort_keys=True))
    return "\n".join(out) + "\n"


DESCRIPTION = "Compare a steering smoke run's trial store with its transcripts and API log."
EPILOG = """\
exit status (in this precedence: 2, 1, 4, 3, 0):
  2  error: bad options, a missing, unreadable or malformed input, or any unexpected exception
  1  differences found (each is listed)
  4  no differences, but the owner must review (DR14, DAE8, DR8): a trial that ended turn_limit,
     dollar_limit or timeout, a transcript_unclassified, gateway_failure or call_mismatch row, a
     limit_advisory_owner advisory, any launch failure, an event shape LS29 and LS30 do not name,
     or (smoke 1) no forwarded write call; each is listed as an `owner review` line and under
     `owner_review` in --json. It outranks an incomplete item
  3  no differences and nothing for the owner, but something could not be evaluated (no --record,
     recovered trials, stopped launches, errored rows the store cannot derive, calls with no
     result line, calls to tools the script cannot map, a missing launch number, a run with no
     launch); each is listed
     as an `incomplete:` line and under `incomplete` in --json
  0  none of these: everything compares clean and was evaluated in full

smoke 1 needs --api-log and at least one --write-tool; smoke 2 needs --no-api-log and
either --write-tool (repeatable) or --no-write-tools (every forwarded tool is a read tool).
--record needs --since.
"""


def build_parser():
    parser = argparse.ArgumentParser(description=DESCRIPTION, epilog=EPILOG, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--smoke", required=True, choices=("1", "2"), help="which smoke run this store holds")
    parser.add_argument("--store", required=True, help="the trial store's namespace directory")
    parser.add_argument("--api-log", help="smoke 1: the smoke API's request log")
    parser.add_argument("--no-api-log", action="store_true", help="smoke 2: there is no API log")
    parser.add_argument("--json", action="store_true", help="machine-readable output")
    parser.add_argument("--public-summary", action="store_true",
                        help="print only whole-run figures safe to publish: no tool names, prompts, arguments, results or paths")
    parser.add_argument("--write-tool", action="append", help="a tool with a write effect (repeatable, cap 2); every other forwarded tool is a read tool (cap 8)")
    parser.add_argument("--no-write-tools", action="store_true", help="smoke 2: every forwarded tool is a read tool")
    parser.add_argument("--since", help="an RFC 3339 time, the start of the run. With --record it leaves out API log entries and store launches before it (a store launch at or after it that the record does not list is a difference, or a charged incomplete when it is stopped); without --record it selects launches whose prompt-sent mark (else observation start, else launch record time) is at or after it")
    parser.add_argument("--record", help="the run's stored record (JSON with steering.trials, steering.launch_failures and steering.spent): the launches it lists are the ones compared, and their total charged, with the stopped launches' reported costs, is compared with its spent. Needs --since. Without it the run is incomplete (no_record)")
    parser.add_argument("--worst-case", help="a trial's worst-case dollars when its launch record holds none (default 5.78)")
    return parser


def check_options(parser, args):
    if args.record and not args.since:
        parser.error("--record needs --since: the store launches at or after it that the record does not list are differences")
    if args.smoke == "1":
        if not args.api_log or args.no_api_log:
            parser.error("--smoke 1 needs --api-log and not --no-api-log")
        if not args.write_tool or args.no_write_tools:
            parser.error("--smoke 1 needs at least one --write-tool and not --no-write-tools")
    else:
        if not args.no_api_log or args.api_log:
            parser.error("--smoke 2 needs --no-api-log and not --api-log")
        if bool(args.write_tool) == bool(args.no_write_tools):
            parser.error("--smoke 2 needs either --write-tool or --no-write-tools, not both and not neither")


def main(argv=None):
    parser = build_parser()
    args = parser.parse_args(argv)
    check_options(parser, args)
    try:
        report = build_report(args)
        if args.public_summary:
            summary = public_summary(report)
            text = (json.dumps(summary, indent=2, sort_keys=True) + "\n") if args.json else render_public(summary)
        elif args.json:
            text = json.dumps(_jsonable(report), indent=2, sort_keys=True, default=str) + "\n"
        else:
            text = render_text(report)
        code = exit_code(report)
    except InputError as error:
        sys.stderr.write("error: %s\n" % error)
        return 2
    except Exception as error:
        sys.stderr.write("error: unexpected %s: %s\n" % (type(error).__name__, " ".join(str(error).split())))
        return 2
    sys.stdout.write(text)
    return code


if __name__ == "__main__":
    sys.exit(main())
