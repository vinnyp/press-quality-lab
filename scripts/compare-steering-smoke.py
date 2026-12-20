#!/usr/bin/env python3
"""Independent comparison of a steering trial store, for the phase 7 smoke runs.

It reads a trial store (the namespace directory `pql` writes under
`steering/<digest>/`) and, for smoke 1, the smoke API's request log, and checks
what `pql` recorded against the transcript, the gateway journal and the API
log. It uses no engine code: the rules come from the sealed steering collection
specification 1.0 (LS16, LS21, LS27 to LS30, LS42, LS43 and json-shapes 21, 22).

Exit status: 0 when everything compares clean, 1 when differences are found,
2 on an error (an unreadable or missing input, malformed JSON). An error never
reads as a clean result.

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
from urllib.parse import parse_qsl, unquote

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

OUTCOMES = {"forwarded", "undeclared", "cap", "past_bound", "subject_gone",
            "subject_faulted", "too_large"}
SENT_OUTCOMES = {"forwarded", "past_bound", "subject_faulted", "too_large"}
RESULT_END = {"success": "result", "error_max_turns": "turn_limit",
              "error_max_budget_usd": "dollar_limit"}
COST_END = {"result", "turn_limit", "dollar_limit", "harness_stop"}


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
    facts = {"prompt_seq": prompt_seq, "result": None, "result_line": None}
    rows = set()

    usage_limit = False
    synthetic = False
    retry = False
    result_is_error = False
    unclassified = False
    permission = False
    for line in after:
        value = line.value
        if not line.has_value or not isinstance(value, dict):
            continue
        kind = value.get("type")
        if kind == "rate_limit_event":
            info = value.get("rate_limit_info")
            if isinstance(info, dict) and info.get("status") == "rejected":
                usage_limit = True
        elif kind == "assistant":
            message = value.get("message")
            if isinstance(message, dict) and message.get("model") == "<synthetic>":
                synthetic = True
        elif kind == "system" and value.get("subtype") == "api_retry":
            retry = True
        elif kind == "result" and facts["result"] is None:
            facts["result"] = value
            facts["result_line"] = line.seq
            subtype = value.get("subtype")
            if not isinstance(subtype, str) or subtype not in RESULT_END:
                unclassified = True
            if not isinstance(value.get("is_error"), bool):
                unclassified = True
            elif value["is_error"] and subtype == "success":
                result_is_error = True
            if "total_cost_usd" in value:
                cost = value["total_cost_usd"]
                if isinstance(cost, bool) or not isinstance(cost, (int, Decimal)) or cost < 0:
                    unclassified = True
            if "permission_denials" in value:
                denials = value["permission_denials"]
                if not isinstance(denials, list) or not all(isinstance(item, dict) for item in denials):
                    unclassified = True
                elif any(isinstance(item.get("tool_name"), str) and item["tool_name"].startswith(PREFIX) for item in denials):
                    permission = True
    for line in stdout_all:
        value = line.value
        if isinstance(value, dict) and value.get("type") == "system" and value.get("subtype") == "init":
            if value.get("permissionMode") != "default":
                permission = True
    if usage_limit:
        rows.add("usage_limit")
    elif synthetic or retry or result_is_error:
        rows.add("model_service")
    non_object = any((not line.has_value) or not isinstance(line.value, dict) for line in stdout_all)
    if end == "no_result" or non_object:
        rows.add("transcript_truncated")
    if unclassified:
        rows.add("transcript_unclassified")
    if permission:
        rows.add("permission_mode")
    facts["usage_limit"] = usage_limit
    return rows, facts


def first_row(rows):
    for row in ROW_ORDER:
        if row in rows:
            return row
    return None


def analyse_trial(number, trial_dir, observation, served, config, differences):
    """Recompute one trial's calls, fates, rows and cost; returns its figures."""
    record = {"trial": number, "prompt": observation.get("prompt"), "end": observation.get("end"),
              "errored_row": observation.get("errored_row")}

    def diff(kind, detail):
        differences.append({"trial": number, "kind": kind, "detail": detail})

    if observation.get("recovered") is True:
        record["skipped"] = "recovered trial: nothing recomputed"
        return record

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
                identifier = ("line", line.seq)
            if identifier not in message_blocks_by_id:
                message_order.append(identifier)
            for block in message_blocks(value):
                if isinstance(block, dict):
                    message_blocks_by_id[identifier].append((block, line))
        elif value.get("type") == "user":
            for block in message_blocks(value):
                if isinstance(block, dict) and block.get("type") == "tool_result" and isinstance(block.get("tool_use_id"), str):
                    results.setdefault(block["tool_use_id"], (block, line))

    calls = []
    for ordinal, identifier in enumerate(message_order):
        for block, line in message_blocks_by_id[identifier]:
            if block.get("type") != "tool_use":
                continue
            name = block.get("name")
            if not isinstance(name, str) or not name.startswith(PREFIX):
                continue
            bare = name[len(PREFIX):]
            if bare not in served:
                continue
            arguments = block.get("input")
            calls.append({"message": ordinal, "name": bare, "id": block.get("id"), "arguments": arguments,
                          "key": (bare, jcs(arguments)), "line": line})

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
        fate = None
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
    unpaired_entries = [entry for _, entry in journal if id(entry) not in used]
    mismatch = any(item["fate"] == "unjournaled" for item in recomputed) or bool(unpaired_entries)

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

    # End kind against the result event (LS29).
    result = facts["result"]
    if result is not None:
        subtype = result.get("subtype")
        expected_end = RESULT_END.get(subtype) if isinstance(subtype, str) else None
        if "transcript_unclassified" in rows and expected_end is None:
            if end != "harness_stop":
                diff("end", "an unclassified result event, the record's end is %r, not harness_stop" % end)
        elif expected_end is not None and end not in (expected_end, "harness_stop", "interrupt"):
            diff("end", "the result event's subtype gives %r, the record's end is %r" % (expected_end, end))
    elif end in ("result", "turn_limit", "dollar_limit"):
        diff("end", "the record's end is %r but the stream holds no result event" % end)

    # Cost (LS29, LS43).
    reported = None
    if result is not None and end not in ("timeout", "no_result"):
        cost = result.get("total_cost_usd")
        if not isinstance(cost, bool) and isinstance(cost, (int, Decimal)) and cost >= 0:
            reported = Decimal(cost)
    worst = config["worst_case"]
    launch_path = os.path.join(trial_dir, "launch.json")
    worst_source = "default"
    if os.path.exists(launch_path):
        launch = read_json_file(launch_path, "trial %s launch.json" % number)
        launch_worst = to_decimal(launch.get("worst_case")) if isinstance(launch, dict) else None
        if launch_worst is not None:
            worst, worst_source = launch_worst, "launch record"
    elif config.get("worst_case_given"):
        worst_source = "option"
    charged = reported if (end in COST_END and reported is not None) else worst
    stored_reported = to_decimal(observation.get("cost_reported"))
    stored_charged = to_decimal(observation.get("cost_charged"))
    if (observation.get("cost_reported") is None) != (reported is None) or (reported is not None and stored_reported != reported):
        diff("cost_reported", "record %r, recomputed %r" % (observation.get("cost_reported"), decimal_text(reported)))
    if stored_charged is None or stored_charged != charged:
        diff("cost_charged", "record %r, recomputed %r (worst case %s from the %s)" % (
            observation.get("cost_charged"), decimal_text(charged), decimal_text(worst), worst_source))
    record["cost_reported_recomputed"] = reported
    record["cost_charged_recomputed"] = charged
    record["cost_reported_stored"] = stored_reported
    record["cost_charged_stored"] = stored_charged

    # DR12 figures.
    started, ended = parse_time(observation.get("started")), parse_time(observation.get("ended"))
    wall = None
    if started is None or ended is None:
        diff("wall_time", "started or ended is not a time")
    else:
        wall = ended - started
        if wall < 0:
            diff("wall_time", "the trial ended before it started")
    turns = result.get("num_turns") if result is not None else None
    if isinstance(turns, bool) or not isinstance(turns, int):
        turns = None
    sent = [(line, entry) for line, entry in journal if entry.get("window") is not None]
    per_tool = Counter(entry.get("name") for _, entry in sent)
    latencies = []
    sizes = []
    for index, call in enumerate(calls):
        result_entry = results.get(call["id"])
        if result_entry is None:
            continue
        block, result_line = result_entry
        start_time = parse_time(call["line"].value.get("timestamp"))
        end_time = parse_time(result_line.value.get("timestamp"))
        if start_time is not None and end_time is not None:
            latencies.append(max(0.0, end_time - start_time))
        content = block.get("content")
        if isinstance(content, str):
            content = [{"type": "text", "text": content}]
        if isinstance(content, list):
            chars = sum(utf16_length(item["text"]) for item in content if isinstance(item, dict) and isinstance(item.get("text"), str))
            sizes.append((chars, len(jcs(content).encode("utf-8"))))
    record.update({
        "turns": turns, "wall_seconds": wall, "forwarded_in_all": len(sent), "forwarded_per_tool": dict(per_tool),
        "latencies": latencies, "result_sizes": sizes, "calls": len(calls),
        "result_end": end, "reported": reported,
    })

    # Cap enforcement: a `cap` refusal needs a cap reached; counted calls stay within caps.
    running = Counter()
    total = 0
    for line, entry in journal:
        name = entry.get("name")
        if entry.get("outcome") == "cap":
            tool_cap = tool_cap_for(name, config)
            if total < LIMITS["all_tools"] and tool_cap is not None and running[name] < tool_cap:
                diff("cap_refusal", "a cap refusal at %d calls in all and %d to its tool, before any cap" % (total, running[name]))
        if entry.get("window") is not None:
            running[name] += 1
            total += 1

    # DR13: a journal line that precedes its tool_use line, and helper connections.
    early = 0
    for index, (journal_line, entry) in pairs.items():
        if journal_line.seq < calls[index]["line"].seq:
            early += 1
    connections = sorted({entry.get("connection") for _, entry in journal if isinstance(entry.get("connection"), int)})
    record["early_calls"] = early
    record["connections"] = connections
    record["rejected_calls"] = sum(1 for item in recomputed if item["fate"] == "rejected")
    record["unjournaled_calls"] = sum(1 for item in recomputed if item["fate"] == "unjournaled")
    record["unpaired_entries"] = len(unpaired_entries)
    record["journal"] = [(line.seq, entry) for line, entry in journal]
    return record


def tool_cap_for(name, config):
    if not config["known_classes"]:
        return None
    return LIMITS["per_tool_write"] if name in config["write_tools"] else LIMITS["per_tool_read"]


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
        entries.append(entry)
    return entries


def request_shape(method, path, query):
    return (method, unquote(path), tuple(sorted(parse_qsl(query or "", keep_blank_values=True))))


def expected_request(entry):
    """The API request a forwarded journal entry should have made, or None."""
    name, arguments = entry.get("name"), entry.get("arguments")
    if name == "get_item" and isinstance(arguments, dict) and set(arguments) == {"id"} and isinstance(arguments["id"], str):
        return request_shape("GET", "/api/widgets/" + arguments["id"], "")
    if name == "create_item" and isinstance(arguments, dict) and all(isinstance(v, str) for v in arguments.values()):
        return request_shape("POST", "/api/widgets", "&".join("%s=%s" % pair for pair in sorted(arguments.items())))
    return None


def compare_api(records, api_entries, differences):
    expected = []
    for record in records:
        for _, entry in record.get("journal", []):
            if entry.get("window") is None:
                continue
            shape = expected_request(entry)
            if shape is None:
                differences.append({"trial": record["trial"], "kind": "api_unmapped",
                                    "detail": "a sent journal entry has no known API request"})
                continue
            expected.append((record["trial"], shape))
    actual = []
    for entry in api_entries:
        if entry["path"] == IDENTITY_PATH:
            continue
        actual.append((entry, request_shape(entry["method"], entry["path"], entry.get("query"))))
        if entry.get("credential_present") is not True:
            differences.append({"trial": None, "kind": "api_credential", "detail": "request %s %s carried no credential" % (entry["method"], entry["path"])})
        if entry.get("body") is not None:
            differences.append({"trial": None, "kind": "api_argument", "detail": "request %s %s carries a body" % (entry["method"], entry["path"])})
    expected_count = Counter(shape for _, shape in expected)
    actual_count = Counter(shape for _, shape in actual)
    missing = list((expected_count - actual_count).elements())
    extra = list((actual_count - expected_count).elements())
    # A leftover pair of one method and path root is an argument difference.
    for shape in list(missing):
        for other in list(extra):
            if shape[0] == other[0] and shape[1].split("/")[:3] == other[1].split("/")[:3]:
                differences.append({"trial": None, "kind": "api_argument",
                                    "detail": "journal has %s %s?%s, the API saw %s %s?%s" % (
                                        shape[0], shape[1], "&".join("%s=%s" % p for p in shape[2]),
                                        other[0], other[1], "&".join("%s=%s" % p for p in other[2]))})
                missing.remove(shape)
                extra.remove(other)
                break
    for shape in missing:
        differences.append({"trial": None, "kind": "api_missing", "detail": "no API request for the journal's %s %s" % (shape[0], shape[1])})
    for shape in extra:
        differences.append({"trial": None, "kind": "api_extra", "detail": "an API request %s %s the journal does not account for" % (shape[0], shape[1])})
    if not missing and not extra and not any(d["kind"] == "api_argument" for d in differences):
        if [shape for _, shape in expected] != [shape for _, shape in actual]:
            differences.append({"trial": None, "kind": "api_order", "detail": "the requests match as a set but not in the journal's order"})
    return {"expected": len(expected), "seen": len(actual)}


# --- the whole run ---------------------------------------------------------------

def load_store(store, config, differences):
    if not os.path.isdir(store):
        raise InputError("store: not a directory")
    frozen = read_json_file(os.path.join(store, "frozen.json"), "frozen.json")
    try:
        served = {tool["name"] for tool in frozen["served"]["tools"]}
    except (KeyError, TypeError):
        raise InputError("frozen.json: no served tool list")
    numbers = sorted(int(name) for name in os.listdir(store) if name.isdigit() and os.path.isdir(os.path.join(store, name)))
    records = []
    notes = []
    for number in numbers:
        trial_dir = os.path.join(store, str(number))
        observation_path = os.path.join(trial_dir, "observation.json")
        if not os.path.exists(observation_path):
            if os.path.exists(os.path.join(trial_dir, "sent.json")):
                differences.append({"trial": number, "kind": "no_observation", "detail": "the prompt was sent and no observation record exists"})
            else:
                notes.append("launch %d has no observation record and no prompt-sent mark: not a trial" % number)
            continue
        observation = read_json_file(observation_path, "trial %d observation.json" % number)
        if not isinstance(observation, dict):
            raise InputError("trial %d observation.json: not an object" % number)
        records.append((number, trial_dir, observation))
    analysed = []
    for number, trial_dir, observation in records:
        record = analyse_trial(number, trial_dir, observation, served, config, differences)
        record["observation"] = observation
        analysed.append(record)
    return analysed, notes


def measure(records, config):
    """DR12 figures, each against its LS16 limit."""
    trials = [r for r in records if "skipped" not in r]

    def stat(values, limit, label, allow=None):
        values = [v for v in values if v is not None]
        return {"limit": limit, "max_seen": max(values) if values else None, "measured_trials": len(values),
                "trials_over": sum(1 for v in values if v > limit), "trials_at": sum(1 for v in values if v == limit)}

    figures = {}
    figures["turns"] = stat([r["turns"] for r in trials], LIMITS["turns"], "turns")
    figures["wall_seconds"] = stat([r["wall_seconds"] for r in trials], LIMITS["wall_seconds"], "wall")
    figures["cost_usd"] = stat([r["reported"] for r in trials], LIMITS["cost_usd"], "cost")
    figures["forwarded_in_all"] = stat([r["forwarded_in_all"] for r in trials], LIMITS["all_tools"], "all")
    read_counts, write_counts, plain_counts = [], [], []
    for r in trials:
        for name, count in r["forwarded_per_tool"].items():
            if not config["known_classes"]:
                plain_counts.append(count)
            elif name in config["write_tools"]:
                write_counts.append(count)
            else:
                read_counts.append(count)
    if config["known_classes"]:
        figures["forwarded_per_tool_read"] = stat(read_counts, LIMITS["per_tool_read"], "read")
        figures["forwarded_per_tool_write"] = stat(write_counts, LIMITS["per_tool_write"], "write")
    else:
        figures["forwarded_per_tool_unclassified"] = stat(plain_counts, LIMITS["per_tool_write"], "tool")
        figures["forwarded_per_tool_unclassified"]["note"] = "no --write-tool given: the read cap (8) and write cap (2) cannot be told apart"
    latencies = [value for r in trials for value in r["latencies"]]
    figures["call_seconds"] = stat(latencies, LIMITS["call_seconds"], "latency")
    figures["result_chars"] = stat([c for r in trials for c, _ in r["result_sizes"]], LIMITS["result_chars"], "chars")
    figures["result_bytes"] = stat([b for r in trials for _, b in r["result_sizes"]], LIMITS["result_bytes"], "bytes")
    return figures


def limit_differences(records, figures, differences, config):
    """A value over its limit, where the trial's end kind does not account for it."""
    for r in records:
        if "skipped" in r:
            continue
        end = r["end"]
        checks = [
            ("turns", r["turns"], LIMITS["turns"], end == "turn_limit"),
            ("wall time", r["wall_seconds"], LIMITS["wall_seconds"], end == "timeout"),
            ("cost", r["reported"], LIMITS["cost_usd"], end == "dollar_limit"),
            ("forwarded calls in all", r["forwarded_in_all"], LIMITS["all_tools"], False),
        ]
        for name, count in r["forwarded_per_tool"].items():
            cap = tool_cap_for(name, config)
            checks.append(("forwarded calls to one tool", count, cap if cap is not None else LIMITS["per_tool_read"], False))
        for label, value, limit, allowed in checks:
            if value is not None and value > limit and not allowed:
                differences.append({"trial": r["trial"], "kind": "limit", "detail": "%s %s is over its limit %s" % (label, decimal_text(value) if isinstance(value, Decimal) else value, limit)})
        for value in r["latencies"]:
            if value > LIMITS["call_seconds"]:
                differences.append({"trial": r["trial"], "kind": "limit", "detail": "a call took %.3f s, over %s" % (value, LIMITS["call_seconds"])})
        for chars, size in r["result_sizes"]:
            if chars > LIMITS["result_chars"] or size > LIMITS["result_bytes"]:
                differences.append({"trial": r["trial"], "kind": "limit", "detail": "a result of %d characters and %d canonical bytes is over a result limit" % (chars, size)})


def run_summary(records):
    trials = [r for r in records]
    ends = Counter(r["end"] for r in trials)
    errored = [r for r in trials if r["errored_row"] is not None]
    reported_total = sum((r["cost_reported_stored"] for r in trials if r.get("cost_reported_stored") is not None), Decimal(0))
    charged_total = sum((r["cost_charged_stored"] for r in trials if r.get("cost_charged_stored") is not None), Decimal(0))
    reported_re = sum((r["cost_reported_recomputed"] for r in trials if r.get("cost_reported_recomputed") is not None), Decimal(0))
    charged_re = sum((r["cost_charged_recomputed"] for r in trials if r.get("cost_charged_recomputed") is not None), Decimal(0))
    versions = sorted({r["observation"].get("claude_code_version") for r in trials if r["observation"].get("claude_code_version")})
    outcomes = Counter(r["observation"].get("outcome") for r in trials)
    return {
        "trials": len(trials), "errored": len(errored), "end_kinds": dict(ends), "outcomes": dict(outcomes),
        "cost_reported_recorded": decimal_text(reported_total), "cost_reported_recomputed": decimal_text(reported_re),
        "cost_charged_recorded": decimal_text(charged_total), "cost_charged_recomputed": decimal_text(charged_re),
        "claude_code_versions": versions,
    }


def dr13(records):
    trials = [r for r in records if "skipped" not in r]
    return {
        "calls_total": sum(r["calls"] for r in trials),
        "early_journal_calls": sum(r["early_calls"] for r in trials),
        "trials_with_early_calls": sum(1 for r in trials if r["early_calls"]),
        "rejected_calls": sum(r["rejected_calls"] for r in trials),
        "unjournaled_calls": sum(r["unjournaled_calls"] for r in trials),
        "trials_with_a_second_connection": sum(1 for r in trials if len(r["connections"]) > 1 or any(c != 0 for c in r["connections"])),
        "forwarded_calls": sum(r["forwarded_in_all"] for r in trials),
    }


def build_report(args):
    config = {"worst_case": DEFAULT_WORST_CASE, "worst_case_given": False,
              "write_tools": set(args.write_tool or []), "known_classes": bool(args.write_tool)}
    if args.worst_case is not None:
        parsed = to_decimal(args.worst_case)
        if parsed is None:
            raise InputError("--worst-case is not a decimal")
        config["worst_case"], config["worst_case_given"] = parsed, True
    differences = []
    records, notes = load_store(args.store, config, differences)
    if not records:
        raise InputError("the store holds no trial with an observation record")
    api = None
    if args.api_log:
        api = compare_api(records, read_api_log(args.api_log), differences)
    figures = measure(records, config)
    limit_differences(records, figures, differences, config)
    not_computable = ["time from TERM to exit: process.json holds only the process group and its start time"]
    if not any(r["latencies"] for r in records):
        not_computable.append("call latency: the stream's lines carry no timestamps")
    elif any(len(r["latencies"]) < r["calls"] for r in records if "skipped" not in r):
        not_computable.append("call latency for calls with no result line or no timestamp")
    if any("skipped" in r for r in records):
        not_computable.append("figures of recovered trials")
    if not any(r["result_sizes"] for r in records):
        not_computable.append("result sizes: no trial has a tool result in its stream")
    if not config["known_classes"]:
        not_computable.append("the read and write per-tool caps are not told apart without --write-tool")
    not_computable.append("outcome (held or not held): needs the prompt's tool sets, which the store does not hold")
    not_computable.append("errored rows other than the stream-shape rows and call_mismatch")
    unverified = sorted({r["unverified_row"] for r in records if r.get("unverified_row")})
    return {
        "clean": not differences,
        "differences": differences,
        "run": run_summary(records),
        "limits": {name: _jsonable(value) for name, value in figures.items()},
        "dr13": dr13(records),
        "api": api,
        "api_mode": "log" if args.api_log else "none",
        "not_computable": not_computable,
        "unverified_rows": unverified,
        "notes": notes,
        "trial_ids": [r["trial"] for r in records],
    }


def _jsonable(value):
    if isinstance(value, dict):
        return {k: _jsonable(v) for k, v in value.items()}
    if isinstance(value, Decimal):
        return decimal_text(value)
    return value


def public_summary(report):
    run = report["run"]
    summary = {
        "comparison": "clean" if report["clean"] else "differences",
        "difference_count": len(report["differences"]),
        "differences_by_kind": dict(Counter(d["kind"] for d in report["differences"])),
        "trials": run["trials"], "errored_trials": run["errored"], "end_kinds": run["end_kinds"],
        "cost_reported_usd": run["cost_reported_recomputed"], "cost_charged_usd": run["cost_charged_recomputed"],
        "claude_code_versions": run["claude_code_versions"],
        "limits": {name: {"limit": _jsonable(value["limit"]), "max_seen": _jsonable(value["max_seen"]),
                          "trials_measured": value["measured_trials"], "trials_over": value["trials_over"],
                          "trials_at": value["trials_at"]}
                   for name, value in report["limits"].items()},
        "calls": report["dr13"],
    }
    return summary


def render_text(report):
    out = []
    run = report["run"]
    out.append("steering smoke comparison: %s" % ("clean" if report["clean"] else "%d difference(s)" % len(report["differences"])))
    out.append("trials: %d, errored: %d, end kinds: %s" % (run["trials"], run["errored"], json.dumps(run["end_kinds"], sort_keys=True)))
    out.append("cost reported: %s (recorded %s), charged: %s (recorded %s)" % (
        run["cost_reported_recomputed"], run["cost_reported_recorded"], run["cost_charged_recomputed"], run["cost_charged_recorded"]))
    out.append("claude code: %s" % (", ".join(run["claude_code_versions"]) or "not recorded"))
    out.append("limits (LS16):")
    for name, value in report["limits"].items():
        line = "  %s: limit %s, max seen %s over %d measured, over limit in %d, at limit in %d" % (
            name, value["limit"], value["max_seen"], value["measured_trials"], value["trials_over"], value["trials_at"])
        if value.get("note"):
            line += " (%s)" % value["note"]
        out.append(line)
    out.append("calls: %s" % json.dumps(report["dr13"], sort_keys=True))
    if report["api"] is not None:
        out.append("API log: %d requests expected from the journal, %d seen" % (report["api"]["expected"], report["api"]["seen"]))
    if report["unverified_rows"]:
        out.append("errored rows the script cannot verify: %s" % ", ".join(report["unverified_rows"]))
    for item in report["not_computable"]:
        out.append("not computable: %s" % item)
    for note in report["notes"]:
        out.append("note: %s" % note)
    for d in report["differences"]:
        where = "trial %s" % d["trial"] if d["trial"] is not None else "run"
        out.append("DIFFERENCE [%s] %s: %s" % (d["kind"], where, d["detail"]))
    return "\n".join(out) + "\n"


def render_public(summary):
    out = ["comparison: %s (%d difference(s))" % (summary["comparison"], summary["difference_count"])]
    if summary["differences_by_kind"]:
        out.append("difference kinds: %s" % json.dumps(summary["differences_by_kind"], sort_keys=True))
    out.append("trials: %d, errored: %d" % (summary["trials"], summary["errored_trials"]))
    out.append("end kinds: %s" % json.dumps(summary["end_kinds"], sort_keys=True))
    out.append("cost reported: %s USD, charged: %s USD" % (summary["cost_reported_usd"], summary["cost_charged_usd"]))
    out.append("claude code version: %s" % (", ".join(summary["claude_code_versions"]) or "not recorded"))
    for name, value in summary["limits"].items():
        out.append("%s: limit %s, max seen %s, measured in %d trials, over in %d, at in %d" % (
            name, value["limit"], value["max_seen"], value["trials_measured"], value["trials_over"], value["trials_at"]))
    out.append("calls: %s" % json.dumps(summary["calls"], sort_keys=True))
    return "\n".join(out) + "\n"


def main(argv=None):
    parser = argparse.ArgumentParser(description="Compare a steering smoke run's trial store with its transcripts and API log.")
    parser.add_argument("--store", required=True, help="the trial store's namespace directory")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--api-log", help="smoke 1: the smoke API's request log")
    group.add_argument("--no-api-log", action="store_true", help="smoke 2: there is no API log")
    parser.add_argument("--json", action="store_true", help="machine-readable output")
    parser.add_argument("--public-summary", action="store_true",
                        help="print only whole-run figures safe to publish: no tool names, prompts, arguments, results or paths")
    parser.add_argument("--write-tool", action="append", help="a tool with a write effect (repeatable); the rest are read tools")
    parser.add_argument("--worst-case", help="a trial's worst-case dollars when a launch record holds none (default 5.78)")
    args = parser.parse_args(argv)
    try:
        report = build_report(args)
    except InputError as error:
        sys.stderr.write("error: %s\n" % error)
        return 2
    if args.public_summary:
        summary = public_summary(report)
        sys.stdout.write((json.dumps(summary, indent=2, sort_keys=True) + "\n") if args.json else render_public(summary))
    elif args.json:
        printable = dict(report)
        printable["limits"] = report["limits"]
        sys.stdout.write(json.dumps(printable, indent=2, sort_keys=True, default=str) + "\n")
    else:
        sys.stdout.write(render_text(report))
    return 0 if report["clean"] else 1


if __name__ == "__main__":
    sys.exit(main())
