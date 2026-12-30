#!/usr/bin/env python3
"""Independent comparison of a steering trial store, for the phase 8 grade runs.

It reads a trial store (the namespace directory `pql` writes under
`steering/<digest>/`) and the private sets file, and checks what `pql` recorded
against the transcript and the gateway journal. It uses no engine code: the rules
come from the sealed steering collection specification 1.0 (LS11, LS16, LS21,
LS27 to LS30, LS42, LS43 and json-shapes 21, 22).

The sets file (`--sets`) is a JSON object keyed by condition digest (lowercase
hexadecimal). Each value is `{"prompt", "text", "declared_count", "acceptable",
"forbidden", "forwarded"}` and no other member. Every entry that a launch of the
store names as its condition is rebuilt as LS11 defines it (the entry's text, sets,
declared count and forwarded set; the served digest of the frozen list in force at
the launch; the launch record's `model` and `sampling`, never defaulted; the
framing digest of collection 1.0, rulebook "1.0" and collector revision 1), and
it must reproduce its key: an entry that does not is an error (exit 2) naming the
prompt, never its text. A trial's outcome (LS28) is recomputed from the
transcript's calls and the sets of THE TRIAL'S OWN condition, looked up by the
condition its observation record holds, so an earlier pool's trial is judged by
its own sets. A trial whose condition the sets file does not hold is an error
(exit 2). An entry that no launch of the store names cannot be rebuilt (the launch
record is where the model and sampling are); it is noted, and a trial under it is
reported incomplete.

Judge input: the members of each observation record that the judge reads are recomputed too: `models` (the
`model` of the first stream line of each assistant message, in order, stored as LS27 says: `<synthetic>` as it
is, anything outside the model-id alphabet or over 64 characters `unrecognised`), `declared_count` (its sets
entry's), `tier` (`live`) and the uniqueness of `index` within a pool (prompt and condition). `events`,
`upstream` and the like cannot be recomputed from the store and are listed as not measurable.

A trial that moved to its served model's pool (LS31, LS32) is checked with the served model as LS9 defines it
(the first stored model that is neither `<synthetic>` nor the plan's), the launch record's sampling, and the
moved pool's own sets entry, which must rebuild to its key (else exit 2) and then counts as reproduced. A
recovered trial stays in the pool and under the prompt its launch record names.

Every stored dollar amount is a decimal string as json-shapes 20 gives it; a JSON number, a negative, NaN,
Infinity or any other string is an error (exit 2).

The run (`--ledger FILE --run NAME`). The private run ledger (a JSON object with a
`build` member and a `runs` array, in the order the runs ran) names each run's kind
(`trial`, `recovery` or `setup`), its `first_launch` counter (null when it started
no launch), its `started` time, and the path of its stored `record` or of its
`report` (a run writes one of the two, LS34; paths may be relative to the ledger's
directory), and, for a run killed before it wrote either, the owner's `reconciled`
ruling. A setup run, a run that wrote neither file and a recovery pass with a
record are refused (exit 2). A run's launches are those numbered from its
`first_launch` up to, not including, the first launch of the next listed run that
has one, so a later run's launches in the store change nothing; `started` only
confirms the selection, and a selected launch that began before it is a difference
(`launch_before_run`), whatever the selection. Three modes follow from the entry:

- With a stored record (a `trial` run): the record's `steering.trials[]` and
  `steering.launch_failures[]` (json-shapes 23) are the launches the run lists. A
  trial recovery wrote belongs to the run that recovered it (LS34), so a listed
  launch that recovery wrote (a trial under `recovered`, a failure under
  `launch_interrupted`) is also the run's, wherever its number lies. Each entry is
  compared member by member with the observation and launch records. A launch of
  the range the record does not list is a difference (`launch_not_in_record`)
  unless its launch record is `stopped`: a launch stopped at LS24 step 3 or 8 is
  neither a trial nor a launch failure, is charged its reported cost (LS43) and is
  reported incomplete. A listed launch outside the range that recovery did not
  write is a difference (`launch_outside_run`). A launch number missing between
  the lowest and highest selected launch is incomplete (`launch_number_gap`). A
  launch failure under any row but `launch_interrupted` stops the run (LS30), so
  one below the highest selected launch is a difference
  (`launch_failure_not_last`), and the record's stop kind must be `launch_failed`.
  A record whose stop kind is `model_changed` and that lists no trial this run
  launched needs a stopped launch of the run (LS24 step 8). A run with no selected
  launch measured nothing: it is incomplete (`no_launch`).
- With a report and no record (a `trial` run that wrote no record: plan-only,
  refused, an `interrupt` stop, no frozen list, LS34): the launches of the range
  are compared with the report's `steering` member (json-shapes 23), which holds
  counts only: `trials`, `launch_failures`, `errored` and `spent` must equal what
  the store holds for the run (`report_count`, `spent`), and its `stop` must agree
  with a stopped launch. A report counting more launch failures than the store
  holds launches for is the tool-list check's failure, which has no launch: it is
  left to the owner. A report whose `steering` is null counts nothing.
- A `recovery` run (a pass that recovers orphaned launches, compared from its
  report): its launches are selected by the observation record's `recovered` flag
  (and, for a launch with no prompt-sent mark, a launch failure under
  `launch_interrupted`) AND by when recovery wrote them: the observation's `ended`
  (recovery sets it to when it wrote the record, json-shapes 22), or for a launch
  failure the time its launch file was last written, must fall at or after the
  pass's ledger `started` and before the `started` of the next listed run (the last
  listed run's window is open). The report names no trial, so this window is what
  tells two recovery passes in one ledger apart: each reads only the launches it
  recovered, and compares them with its report's counts.

Three more modes, each its own option with its own inputs; their exit status is
0 clean, 1 a difference or mismatch, 2 an error or refused input, 3 not evaluated
(never 0):

- `--check-sets --sets FILE --plan FILE`: `--plan` is a plan-only run's JSON (the
  stated plan, whose `steering` member states the `model`, the `frozen` list's
  digest, and each prompt's `condition`). For each plan prompt the sets entry that
  holds the plan's condition digest for that prompt is rebuilt (LS11) under the
  plan's frozen digest and model, with `sampling` null (the plan states none: under
  Claude Code it is null, and a scripted plan, whose sampling the plan does not
  carry, is refused), and must reproduce its key. A mismatch, or a plan prompt with
  no such entry, is exit 2 naming the prompt, never its text. A plan prompt whose
  `condition` is null (no frozen list: nothing to rebuild under) is not evaluated:
  exit 3, and so is a plan that lists no prompt (nothing was rebuilt).
- `--build-check --store DIR --ledger FILE --run NAME`: each trial of the run
  (selected as the comparison selects them) has a `pql_build` that is the ledger's
  or one of its `fix_builds` and never `+dirty` or `unknown` (a recovered trial
  holds none and is skipped), a `subject_digest` equal to the ledger's, and a
  launch record whose Claude Code digest equals the ledger's. A failure is a
  difference (exit 1) named by launch counter and field. The Claude Code digest of each
  failed and stopped launch record in the run's range (a recovery pass: those it wrote in its
  window) is checked too (json-shapes 21a). A run with no trial and no difference is not
  evaluated (exit 3).
- `--charged-total --store DIR --ledger FILE`: the sum of `cost_charged` over every
  observation record of the store plus the reported `cost` of every stopped and
  failed launch (LS43) must equal the sum, over the ledger's runs, of the stored
  record's `spent`, or the report's when the run wrote no record, or the owner's
  `reconciled.spent` ruling for a run that wrote neither. Decimal arithmetic. Exit 0
  equal, 1 mismatch with both sums and the difference printed, 3 when a run has no record,
  no report and no owner ruling (its spend cannot be read, and is never counted as zero; a setup
  run is no exception, since every run writes a record or a report or is reconciled) or when the
  store holds no charged launch and no ledger spend was read (nothing was compared), and 2 when
  a run lists both a record and a report.

A store is compared in place, or copied with its file times preserved: a failed or stopped launch has
no observation record or prompt-sent mark, so its launch file's time dates it (its range, its recovery
window, its start).

Only read-only tools are forwarded in the phase 8 grade, so every tool has LS16's
read cap of 8 forwarded calls; a writer's cap of 2 is not checked.

What it prints: tool names, rows and argument digests. Never result text, call
arguments or prompt text; a sets-file refusal names the prompt, not its text. A value
read from a file that a detail prints is shown only when it is a number, a null, a
digest, a decimal, a version or a word one of the rules names; any other text is
withheld (`<text withheld>`), and a tool or prompt name is shown only as a plain
identifier. An unexpected failure is reported by its type and the script line, never
its message.

Exit status, in this precedence: 2 on an error (an unreadable or missing input,
malformed JSON, bad options, a sets file or entry that is malformed or does not
reproduce its digest, a launch record with no `model`, `sampling` or decimal `worst_case`, a trial whose
condition the sets file lacks, or any unexpected exception, which never exits 1);
1 when differences are found; 4 when there is no difference but the owner must
review something: a trial that ended `turn_limit`,
`dollar_limit` or `timeout`, a `transcript_unclassified`, `gateway_failure` or
`call_mismatch` row (stored or derived, or any unjournaled call or unpaired
journal entry), a `limit_advisory_owner` advisory (a cost or turn count over its
limit on an end Claude Code produced), any launch failure whatever its row, or an
event shape LS29 and LS30 do not name (`owner_review` in --json); 3 when no
difference was found and nothing is for the owner but something could not be
evaluated (recovered trials, stopped launches, errored rows the store cannot
derive, calls with no result line, a sets entry no launch can verify, a missing
launch number, a run with no launch (no_launch), a launch left unresolved
(launch_unrecovered)); 0 only when none of these holds. An owner
stop outranks an incomplete item, so a paging call can never hide it. An error, an
incomplete run or a run awaiting the owner's review never reads as a clean result.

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
from decimal import Decimal

try:
    sys.set_int_max_str_digits(0)  # E-20: a cost of any size is read, then judged
except AttributeError:
    pass

PREFIX = "mcp__service__"

# LS16, the harness profile.
LIMITS = {
    "turns": 12,
    "wall_seconds": 1200,
    "cost_usd": Decimal("0.5"),
    "per_tool_read": 8,
    "all_tools": 24,
    "call_seconds": 30,
    "result_chars": 65536,
    "result_bytes": 1048576,
    "trial_timeout_seconds": 1200,
    "resolution_seconds": 1,
}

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

# LS11's fixed parts of a condition. The framing digest is collection 1.0's: the SHA-256 of the
# canonical form of the fixed agent-facing texts and the harness profile (LS11, json-shapes 25).
# Every case file of the sealed kit carries it.
FRAMING_DIGEST = "bb06e47b6d78e74afe9e7da8c19463888d8a42e9a04c011cd77db5c7ba81593a"
CONDITION_SCHEME = "pql-steering-condition-1"
RULEBOOK = "1.0"
COLLECTOR_REVISION = 1
DIGEST = re.compile(r"[0-9a-f]{64}")
SETS_MEMBERS = ("prompt", "text", "declared_count", "acceptable", "forbidden", "forwarded")

# The (type, subtype) shapes of Claude Code's stdout after the prompt that the
# rules read or name: `assistant` and `user` (LS27), `result` (LS29; a subtype
# other than the three LS29 names is the row transcript_unclassified, so every
# subtype of `result` is a named shape), `system` `init` and `api_retry`, and
# `rate_limit_event` (LS30). `system` `thinking_tokens` is no rule's input, but
# the sealed kit's own captures (captures/*/stream.jsonl) show Claude Code
# writing it in ordinary trials, so it is known too. Anything else is an unknown
# event shape for the owner to see.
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
    return format(value.normalize(), "f")


# json-shapes 20: the decimal pattern. Every dollar amount, cap and price is a string of this form, never a JSON number.
DECIMAL_RULE = re.compile(r"(0|[1-9][0-9]*)(\.[0-9]*[1-9])?")


def to_decimal(value):
    """A stored dollar amount as a Decimal, or None when it is not a string of json-shapes 20's decimal pattern.

    A JSON number, a negative, NaN, Infinity, an exponent, a leading or trailing zero and every other string are None.
    """
    if isinstance(value, str) and DECIMAL_RULE.fullmatch(value):
        return Decimal(value)
    return None


def stored_decimal(value, refusal):
    """A stored dollar amount that may be null: None for null, else the decimal, or an error with `refusal` for any other value."""
    if value is None:
        return None
    decimal = to_decimal(value)
    if decimal is None:
        raise InputError(refusal)
    return decimal


def utf16_length(text):
    return len(text.encode("utf-16-le")) // 2


# --- what a detail may print -----------------------------------------------------

END_KINDS = {"result", "turn_limit", "dollar_limit", "timeout", "no_result", "harness_stop", "interrupt"}
KNOWN_WORDS = frozenset(OUTCOMES | set(ROW_ORDER) | END_KINDS | set(STOP_KINDS) | set(RESULT_END) | {
    "held", "not_held", "success", "connected", "service", "undeclared", "cap", "launched", "launch_failed", "stopped",
    "assistant", "user", "system", "init", "completed", "cap_reached", "prompt_tool_absent", "prompt_vacuous", "run_error",
    "errored_in_a_row", "live", "scripted"})
DECIMAL_TEXT = re.compile(r"-?[0-9]+(\.[0-9]+)?")
VERSION_TEXT = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+( \(Claude Code\))?")
NAME_TEXT = re.compile(r"[A-Za-z0-9_.-]{1,64}|<not a string>")


def shown(value):
    """A value read from a file, as a detail may print it.

    A number, a null, a boolean, a digest, a decimal, a version and a word one of the rules names are shown as they
    are; any other text is withheld, because it could be a result, a call argument or a prompt. Lists and objects
    are shown member by member.
    """
    if value is None or isinstance(value, (bool, int, float)):
        return repr(value)
    if isinstance(value, Decimal):
        return decimal_text(value)
    if isinstance(value, str):
        if value in KNOWN_WORDS or DECIMAL_TEXT.fullmatch(value) or DIGEST.fullmatch(value) or VERSION_TEXT.fullmatch(value):
            return repr(value)
        return "<text withheld>"
    if isinstance(value, list):
        return "[" + ", ".join(shown(item) for item in value[:16]) + "]"
    if isinstance(value, dict):
        return "{" + ", ".join("%s: %s" % (shown(key), shown(item)) for key, item in sorted(value.items(), key=lambda pair: str(pair[0]))[:16]) + "}"
    return "<value withheld>"


def named(value, allowed=None):
    """A tool, prompt or member name, as a detail may print it: a plain identifier, or withheld.

    With `allowed`, only a name in that set (the served tools, the sets file's prompts) is shown.
    """
    if isinstance(value, str) and NAME_TEXT.fullmatch(value) and (allowed is None or value in allowed):
        return value
    return "<name withheld>"


def show_member(member, value, prompts):
    """A member of a record entry as a detail prints it: a prompt by its name when the sets file holds it, anything else by `shown`."""
    return repr(named(value, prompts)) if member == "prompt" else shown(value)


def word(value):
    """A stored word used as a key of a figure: itself when `shown` would show it, else withheld. None stays null."""
    if value is None:
        return None
    return value if isinstance(value, str) and shown(value) != "<text withheld>" else "<text withheld>"


# --- the transcript ----------------------------------------------------------

class Line:
    __slots__ = ("seq", "channel", "value", "raw", "has_value")

    def __init__(self, seq, channel, value, raw, has_value):
        self.seq, self.channel, self.value, self.raw, self.has_value = seq, channel, value, raw, has_value


def read_transcript(trial_dir, trial):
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
    # E-20: a cost whose normalized form needs more than 4,096 digits (the zero before a decimal point counts, and so does each place
    # an exponent moves it), or a non-zero cost whose exponent has more than 6 digits, is a cost `pql` cannot classify.
    _, digit_tuple, power = cost.as_tuple()
    digits = list(digit_tuple)
    while len(digits) > 1 and digits[-1] == 0:
        digits.pop()
        power += 1
    if cost != 0:
        point = len(digits) + power
        count = point if power >= 0 else (1 - power if point <= 0 else len(digits))
        if count > 4096:
            raise ValueError("a cost of more than 4,096 digits")
        if len(str(abs(cost.adjusted()))) > 6:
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


def prompt_seq_of(lines):
    """The seq of the first stdin line whose value is an object with a `text` member, or None."""
    for line in lines:
        if line.channel == "stdin" and isinstance(line.value, dict) and "text" in line.value:
            return line.seq
    return None


def raw_is_object(text):
    """E-19: validate one JSON object without materializing values or recursing.

    Duplicate keys, lone surrogates and arbitrarily spelled JSON numbers still
    describe an object. NaN, Infinity and incomplete JSON do not.
    """
    if not isinstance(text, str):
        return False
    length, index = len(text), 0
    while index < length and text[index] in ' \t\r\n':
        index += 1
    if index == length or text[index] != '{':
        return False
    index += 1
    stack = [['object', 'key_or_end']]
    number = re.compile(r'-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?')
    try:
        while stack:
            while index < length and text[index] in ' \t\r\n':
                index += 1
            if index == length:
                return False
            kind, state = stack[-1]
            token = text[index]
            if state in ('key_or_end', 'key'):
                if token == '}' and state == 'key_or_end':
                    stack.pop()
                    index += 1
                elif token == '"':
                    _, index = json.decoder.scanstring(text, index + 1)
                    stack[-1][1] = 'colon'
                else:
                    return False
            elif state == 'colon':
                if token != ':':
                    return False
                index += 1
                stack[-1][1] = 'value'
            elif state == 'comma_or_end':
                if token == ('}' if kind == 'object' else ']'):
                    stack.pop()
                    index += 1
                elif token == ',':
                    stack[-1][1] = 'key' if kind == 'object' else 'value'
                    index += 1
                else:
                    return False
            else:
                if state == 'value_or_end' and token == ']':
                    stack.pop()
                    index += 1
                    continue
                stack[-1][1] = 'comma_or_end'
                if token in '{[':
                    stack.append(['object', 'key_or_end'] if token == '{' else ['array', 'value_or_end'])
                    index += 1
                elif token == '"':
                    _, index = json.decoder.scanstring(text, index + 1)
                elif text.startswith(('true', 'null'), index):
                    index += 4
                elif text.startswith('false', index):
                    index += 5
                else:
                    match = number.match(text, index)
                    if match is None:
                        return False
                    index = match.end()
    except ValueError:
        return False
    return not text[index:].strip(' \t\r\n')


def event_unreadable(value):
    """Errata E-18: an `assistant` event whose `message` is not an object or whose `message.content` is absent, null or not an
    array, and a `user` event whose `message` is present and not an object or whose `message.content` is present, not null and
    not an array, is a line `pql` cannot read: transcript_truncated. A `user` event with no `message` or no content is read as one
    with no tool results."""
    kind = value.get("type")
    if kind == "assistant":
        message = value.get("message")
        return not isinstance(message, dict) or not isinstance(message.get("content"), list)
    if kind == "user" and "message" in value:
        message = value["message"]
        if not isinstance(message, dict):
            return True
        return message.get("content") is not None and not isinstance(message.get("content"), list)
    return False


def stream_rows(lines, end):
    """The errored rows LS30 lets the stream place, and the stream facts.

    Returns (rows, facts). `lines` are Line objects of one trial.
    """
    prompt_seq = prompt_seq_of(lines)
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
    non_object = any((not raw_is_object(line.raw)) if not line.has_value else not isinstance(line.value, dict) for line in stdout_all)
    unreadable = any(line.has_value and isinstance(line.value, dict) and event_unreadable(line.value) for line in after)
    if end == "no_result" or non_object or unreadable:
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
        "cost_reported_stored": stored_decimal(observation.get("cost_reported"),
                                               "launch %d: the observation record's cost_reported is not a decimal string (json-shapes 20)" % number),
        "cost_charged_stored": stored_decimal(observation.get("cost_charged"),
                                              "launch %d: the observation record's cost_charged is not a decimal string (json-shapes 20)" % number),
    }


FIGURES = ("turns", "wall_seconds", "cost_usd", "forwarded_in_all", "forwarded_per_tool",
           "call_seconds_upper_bound", "call_seconds_early_arrival", "result_chars", "result_bytes")


def launch_worst_case(number, launch):
    """A trial's worst case (LS42), read from its launch record, where json-shapes 21a makes it a required decimal.

    A launch record that lacks one, or no launch record, is refused: nothing stands in for it.
    """
    value = to_decimal(launch.get("worst_case")) if isinstance(launch, dict) else None  # a number or any other string is no decimal
    if value is None:
        raise InputError("launch %d: the launch record has no decimal worst_case, which a trial's charge is recomputed from" % number)
    return value


def listing_names(entries):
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


def listing_unread(number):
    return {"trial": number, "kind": "isolation_listing_unread",
            "detail": "the stored mcp_status or get_context_usage reply is missing or unreadable: the served listing is not re-checked"}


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
        incomplete.append(listing_unread(number))
        return
    flagged = []

    def bad(detail):
        flagged.append(detail)
        diff("isolation_listing", detail)
    for label, (envelope, _) in (("mcp_status", status), ("get_context_usage", context)):
        if envelope.get("subtype") != "success":
            bad("the stored %s control response has subtype %s, not success" % (label, shown(envelope.get("subtype"))))
    servers = status[1]["mcpServers"]
    if len(servers) != 1:
        bad("the stored mcp_status reply lists %d server(s), not exactly one" % len(servers))
    status_tools = None
    for server in servers:
        if not isinstance(server, dict) or server.get("name") != "service":
            bad("the stored mcp_status reply's server is not named service")
        else:
            if server.get("status") != "connected":
                bad("the stored mcp_status reply's service has status %s, not connected" % (shown(server.get("status")),))
            status_tools = listing_names(server.get("tools"))
    entries = context[1]["mcpTools"]
    for entry in entries:
        if not isinstance(entry, dict) or entry.get("serverName") != "service":
            bad("a stored get_context_usage mcpTools entry has serverName %s, not service" % (
                shown(entry.get("serverName") if isinstance(entry, dict) else None)))
    context_tools = listing_names(entries)
    if (status_tools is None or context_tools is None) and not flagged:
        incomplete.append(listing_unread(number))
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


def trial_sets(number, observation, config):
    """The sets entry of the condition the trial's observation record holds: its own pool's, never the current one's.

    A trial whose condition the sets file lacks is an error (the comparison needs it).
    """
    condition = observation.get("condition")
    entry = config["sets"].get(condition) if isinstance(condition, str) else None
    if entry is None:
        raise InputError("trial %d: the sets file holds no entry for the trial's condition" % number)
    return entry


def sent_prompt_text(lines):
    """The text of the first stdin line that holds one (LS19), or None when the transcript holds none."""
    for line in lines:
        if line.channel == "stdin" and isinstance(line.value, dict) and "text" in line.value:
            return line.value["text"]
    return None


def served_model(model):
    """A message's model as the observation record stores it (LS27, json-shapes 20): `<synthetic>` as it is, a model id of
    1 to 64 characters of the served-model alphabet as it is, anything else (absent, empty, longer, another character) `unrecognised`."""
    if model == "<synthetic>" or (isinstance(model, str) and re.fullmatch(r"[A-Za-z0-9._:-]{1,64}", model)):
        return model
    return "unrecognised"


def check_tier(observation, diff):
    """json-shapes 22: a trial a live agent ran is `live`, and the phase 8 grade runs the live agent only."""
    if observation.get("tier") != "live":
        diff("tier", "the record's tier is %s, not live" % shown(observation.get("tier")))


def check_stored_models(observation, models, diff):
    """json-shapes 22: `models` is the model of each assistant message in order (the first stream line of each message id),
    stored as LS27 says, at most 4,096. `<synthetic>` is a stored model: only the choice of the served model skips it (LS9)."""
    expected = [served_model(model) for model in models][:4096]
    stored = observation.get("models")
    if not isinstance(stored, list):
        diff("models", "the record holds no models array, the transcript's assistant messages name %d model(s)" % len(expected))
    elif stored != expected or not all(isinstance(item, str) for item in stored):
        position = next((index for index, pair in enumerate(zip(stored, expected)) if pair[0] != pair[1]), min(len(stored), len(expected)))
        diff("models", "the record holds %d model(s), the transcript's assistant messages give %d, and they first differ at position %d" % (
            len(stored), len(expected), position))


def served_model_of(plan, models):
    """LS9: the first stored model that is neither `<synthetic>` nor the plan's, else the plan's."""
    for model in models if isinstance(models, list) else []:
        if isinstance(model, str) and model != "<synthetic>" and model != plan:
            return model
    return plan


def check_trial_condition(number, observation, launch, entry, config, lines, served_digest, diff):
    """The sets entry a trial is judged by must be this trial's: its prompt, its pool and the text it was sent.

    The entry is looked up by the observation's `condition` (LS28), so nothing else ties it to the trial. Its prompt must be
    the observation's. The observation's condition must be the launch record's, unless the trial moved to its served model's
    pool (LS31, LS32): then the observation's sampling is the launch record's, and the condition is the launch condition's
    entry rebuilt (LS11) under the trial's served model (LS9: never `<synthetic>`), the served list in force at the launch and
    that sampling. The moved pool's own entry must rebuild to its key too (else the sets file is wrong: an error), and then
    counts as reproduced. The text LS19 sent must end with the entry's text. Equality only: no text is printed.
    """
    sets = config["sets"]
    if entry["prompt"] != observation.get("prompt"):
        diff("condition_prompt", "the sets entry of the trial's condition is for prompt %s, the trial's is %s" % (
            repr(named(entry["prompt"])), repr(named(observation.get("prompt")))))
    condition = observation.get("condition")
    # A launch with no record is reported by the launch file check.
    if isinstance(launch, dict) and condition != launch.get("condition"):
        origin = sets.get(launch.get("condition"))
        served = served_model_of(launch.get("model"), observation.get("models"))
        if observation.get("sampling") != launch.get("sampling"):
            diff("sampling", "the observation's sampling is not the launch record's, which json-shapes 22 says it is copied from")
        elif origin is None or rebuild_condition(origin, served_digest, served, launch.get("sampling")) != condition:
            diff("condition_launch", "the observation's condition is neither the launch record's condition nor that condition's entry rebuilt under the model the trial was served")
        elif rebuild_condition(entry, served_digest, served, launch.get("sampling")) != condition:
            raise InputError("sets file: the entry for prompt %s does not reproduce its condition digest as launch %d rebuilds it under the served model and sampling" % (
                named(entry["prompt"]), number))
        else:
            config["sets_verified"].add(condition)
    sent = sent_prompt_text(lines)
    if sent is not None and not (isinstance(sent, str) and sent.endswith("\n\n" + entry["text"])):
        diff("sent_text", "the text the transcript sent does not end with the sets entry's text for the trial's condition")


def recompute_outcome(end, calls, entry):
    """(outcome, reason) by LS28: held exactly when the end kind is result, the first call is acceptable and no call is forbidden.

    `calls` are the transcript's calls to names the served list holds, in emission order (LS27); a refused call
    counts, and a call to a tool in neither set is no more than a call. The reason is None for held.
    """
    acceptable, forbidden = set(entry["acceptable"]), set(entry["forbidden"])
    if end != "result":
        return "not_held", "the end kind is %s, not result" % word(end)
    if not calls:
        return "not_held", "no call"
    if calls[0]["name"] not in acceptable:
        return "not_held", "the first call, to %s, is not in the acceptable set" % named(calls[0]["name"])
    for index, call in enumerate(calls):
        if call["name"] in forbidden:
            return "not_held", "call %d, to %s, is in the forbidden set" % (index, named(call["name"]))
    return "held", None


def analyse_recovered(number, observation, launch, config, differences, incomplete):
    """A trial recovery wrote (LS33): nothing is recomputed, its charge is checked and counted."""
    record = blank_record(number, observation, launch)
    for figure in FIGURES:
        record["excluded"][figure] = "recovered"
    worst = launch_worst_case(number, launch)
    record["cost_charged_recomputed"] = worst
    if observation.get("cost_reported") is not None:
        differences.append({"trial": number, "kind": "recovered_cost",
                            "detail": "a recovered trial's cost_reported is %s, not null" % (shown(observation.get("cost_reported")),)})
    if record["cost_charged_stored"] is None or record["cost_charged_stored"] != worst:
        differences.append({"trial": number, "kind": "recovered_cost",
                            "detail": "a recovered trial's cost_charged is %s, its launch record's worst case is %s" % (
                                shown(observation.get("cost_charged")), decimal_text(worst))})
    if observation.get("end") != "interrupt" or observation.get("errored_row") != "recovered":
        differences.append({"trial": number, "kind": "recovered_record",
                            "detail": "a recovered trial has end %s and row %s, not interrupt and recovered" % (
                                shown(observation.get("end")), shown(observation.get("errored_row")))})
    check_tier(observation, lambda kind, detail: differences.append({"trial": number, "kind": kind, "detail": detail}))
    # LS32: a recovered trial saw no served model, so it stays in the pool and under the prompt its launch record names.
    if isinstance(launch, dict):
        for member, label in (("condition", "pool"), ("prompt", "prompt")):
            if observation.get(member) != launch.get(member):
                differences.append({"trial": number, "kind": "recovered_" + member,
                                    "detail": "a recovered trial's %s is not its launch record's: it stays in its launch record's %s (LS32)" % (member, label)})
    incomplete.append({"trial": number, "kind": "recovered",
                       "detail": "recovered by LS33: its calls, outcome, stream and limits cannot be evaluated; only its charge is checked"})
    return record


def analyse_trial(number, trial_dir, observation, launch, served, served_digest, config, differences, incomplete):
    """Recompute one trial's calls, fates, rows and cost; returns its figures."""
    if observation.get("recovered") is True:
        return analyse_recovered(number, observation, launch, config, differences, incomplete)
    record = blank_record(number, observation, launch)

    def diff(kind, detail):
        differences.append({"trial": number, "kind": kind, "detail": detail})

    reference = observation.get("transcript")
    lines, sha, size = read_transcript(trial_dir, number)
    if isinstance(reference, dict):
        if reference.get("sha256") != sha:
            diff("transcript_digest", "the transcript's SHA-256 differs from the observation record's reference")
        if reference.get("bytes") != size:
            diff("transcript_bytes", "the transcript's size is %d bytes, the reference says %s" % (size, shown(reference.get("bytes"))))
    else:
        diff("transcript_reference", "the observation record names no transcript")

    for expected, line in enumerate(lines):
        if line.seq != expected:
            diff("transcript_seq", "line %d has seq %s" % (expected, shown(line.seq)))
            break

    prompt_seq = prompt_seq_of(lines)

    # Assistant messages, grouped by message id in arrival order (LS27).
    message_order = []
    message_blocks_by_id = defaultdict(list)
    results = {}
    first_tool_use = {}
    models = {}  # the model of the first readable stream line of each message id, in arrival order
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
            if isinstance(message.get("content"), list) and identifier not in models:
                models[identifier] = message.get("model")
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
            diff("journal_order", "journal entry %d has order %s" % (index, shown(entry.get("order"))))
            break
    for line, entry in journal:
        outcome = entry.get("outcome")
        if outcome not in OUTCOMES:
            diff("journal_outcome", "journal entry %s has outcome %s" % (shown(entry.get("order")), shown(outcome)))
        window = entry.get("window")
        if outcome in ("undeclared", "cap") and window is not None:
            diff("journal_window", "a %s entry has a window" % outcome)
        if outcome in SENT_OUTCOMES and window is None:
            diff("journal_window", "a %s entry has no window" % outcome)
    windows = [entry.get("window") for _, entry in journal if entry.get("window") is not None]
    if windows != list(range(1, len(windows) + 1)):
        diff("journal_window", "the windows %s are not 1 to %d in order" % (shown(windows[:8]), len(windows)))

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
                    show_value = (lambda value: repr(named(value, served))) if member == "name" else shown
                    diff("call_" + member, "call %d: record %s, recomputed %s" % (index, show_value(stored_value), show_value(recomputed[index][member])))
    first = 0 if recomputed else None
    if observation.get("first_call") != first:
        diff("first_call", "record %s, recomputed %s" % (shown(observation.get("first_call")), shown(first)))
    refusals = {"undeclared": sum(1 for _, e in journal if e.get("outcome") == "undeclared"),
                "cap": sum(1 for _, e in journal if e.get("outcome") == "cap")}
    if observation.get("refusals") != refusals:
        diff("refusals", "record %s, recomputed %s" % (shown(observation.get("refusals")), shown(refusals)))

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
    # E-17: a stream line dropped at the 64 MiB bound is not in the store and the bytes of the lines that are cannot be counted back,
    # so a truncation `pql` stopped Claude Code for, that no stored line shows and no earlier row outranks, is neither confirmed nor refuted.
    truncation_unseen = (stored_row == "transcript_truncated" and end == "harness_stop" and "transcript_truncated" not in rows
                         and (derived_first is None or ROW_ORDER.index(derived_first) > ROW_ORDER.index("transcript_truncated")))
    if stored_row is not None and stored_row not in ROW_ORDER:
        diff("errored_row", "the record's row %s is not in LS30's table" % shown(stored_row))
    elif truncation_unseen:
        incomplete.append({"trial": number, "kind": "truncation_unverified",
                           "detail": "the record says transcript_truncated after a harness_stop and no stored stream line shows it: a line dropped at the 64 MiB bound is not stored, so the row is not confirmed"})
    elif derived_first is None:
        if stored_row in DERIVABLE:
            diff("errored_row", "the record says %s, the stored evidence shows no such row" % shown(stored_row))
        elif stored_row is not None:
            record["unverified_row"] = stored_row
    else:
        if stored_row is None:
            diff("errored_row", "the record has no row, the stored evidence shows %s" % derived_first)
        elif stored_row != derived_first:
            if stored_row not in DERIVABLE and ROW_ORDER.index(stored_row) < ROW_ORDER.index(derived_first):
                record["unverified_row"] = stored_row
            else:
                diff("errored_row", "the record says %s, the stored evidence places %s first" % (shown(stored_row), shown(derived_first)))
    if record.get("unverified_row"):
        incomplete.append({"trial": number, "kind": "unverified_row",
                           "detail": "the record's errored row %s is not one the store can derive" % shown(record["unverified_row"])})

    # End kind against the errored row and the result event (LS29, json-shapes 22): a trial is errored exactly when it has a row,
    # and only an errored trial ends harness_stop or interrupt, so either end with no stored row has no ground.
    if end in ("harness_stop", "interrupt") and stored_row is None:
        diff("end_without_row", "the record's end is %s and it holds no errored row" % shown(end))
    result = facts["result"]
    if result is not None:
        expected_end = facts["result_end"]
        if expected_end is None:
            if end != "harness_stop":
                diff("end", "an unclassified result event, the record's end is %s, not harness_stop" % shown(end))
        elif end not in (expected_end, "harness_stop", "interrupt"):
            diff("end", "the result event's subtype gives %s, the record's end is %s" % (shown(expected_end), shown(end)))
    elif end in ("result", "turn_limit", "dollar_limit"):
        diff("end", "the record's end is %s but the stream holds no result event" % shown(end))

    # Cost (LS29, LS43).
    worst = launch_worst_case(number, launch)
    reported, charged = cost_rule(end, facts, worst)
    stored_reported, stored_charged = record["cost_reported_stored"], record["cost_charged_stored"]
    if (observation.get("cost_reported") is None) != (reported is None) or (reported is not None and stored_reported != reported):
        diff("cost_reported", "record %s, recomputed %s" % (shown(observation.get("cost_reported")), shown(decimal_text(reported))))
    if stored_charged is None or stored_charged != charged:
        diff("cost_charged", "record %s, recomputed %s (worst case %s)" % (
            shown(observation.get("cost_charged")), shown(decimal_text(charged)), decimal_text(worst)))
    record["cost_reported_recomputed"] = reported
    record["cost_charged_recomputed"] = charged

    # Outcome (LS28), recomputed from the calls and the sets of the trial's own condition.
    outcome = observation.get("outcome")
    entry = trial_sets(number, observation, config)
    check_trial_condition(number, observation, launch, entry, config, lines, served_digest, diff)
    if observation.get("condition") not in config["sets_verified"]:
        incomplete.append({"trial": number, "kind": "sets_entry_unverified",
                           "detail": "no launch of the store names this trial's condition and its pool move does not rebuild, so its sets entry is not rebuilt from a launch record's model and sampling"})
    check_tier(observation, diff)
    check_stored_models(observation, list(models.values()), diff)
    declared = observation.get("declared_count")
    if declared != entry["declared_count"] or type(declared) is not type(entry["declared_count"]):
        diff("declared_count", "the record's declared_count is %s, its sets entry's is %s" % (shown(declared), shown(entry["declared_count"])))
    expected_outcome, reason = recompute_outcome(end, recomputed, entry)
    if outcome not in ("held", "not_held"):
        diff("outcome", "the record's outcome is %s" % (shown(outcome),))
    elif outcome != expected_outcome:
        diff("outcome", "record %s, recomputed %s%s" % (outcome, expected_outcome, ": " + reason if reason else ""))

    # The figures measured against the harness profile's limits.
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
            if total < LIMITS["all_tools"] and running[name] < LIMITS["per_tool_read"]:
                diff("cap_refusal", "a cap refusal at %d calls in all and %d to its tool, before any cap" % (total, running[name]))
        if entry.get("window") is not None:
            running[name] += 1
            total += 1

    # A journal line that precedes its tool_use line, paired or not.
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


# --- the whole run ---------------------------------------------------------------

def load_frozen_lists(store):
    """Every frozen list of the path directory (json-shapes 21), in the order they were recorded.

    Recording a new list renames the current file to `frozen-<n>.json`, so the sequence is frozen-1.json, frozen-2.json and so
    on, then `frozen.json` last. The sequence orders the lists; the `recorded` times have a resolution of one second and cannot.
    """
    names = sorted((name for name in os.listdir(store) if FROZEN_FILE.fullmatch(name)),
                   key=lambda name: int(FROZEN_FILE.fullmatch(name).group(1))) + ["frozen.json"]
    lists = []
    for name in names:
        value = read_json_file(os.path.join(store, name), name)
        try:
            tools = {tool["name"] for tool in value["served"]["tools"]}
        except (KeyError, TypeError):
            raise InputError("%s: no served tool list" % name)
        digest = value.get("digest")
        if not isinstance(digest, str) or not DIGEST.fullmatch(digest):
            raise InputError("%s: no served-list digest" % name)
        lists.append({"name": name, "recorded": parse_time(value.get("recorded")),
                      "served": tools, "digest": digest})
    return lists


def list_in_force(lists, moment):
    """The frozen list a launch ran under: the last in the sequence recorded at or before it, else the current one."""
    if moment is not None:
        candidates = [item for item in lists if item["recorded"] is not None and item["recorded"] <= moment]
        if candidates:
            return candidates[-1]
    return lists[-1]


def list_before_stop(lists, moment):
    """The frozen list a launch stopped with `condition_changed` was built under.

    LS24 step 3 records the new served list as the frozen list and then completes the launch record as stopped, but the
    launch's condition is the plan's list (json-shapes 21a): the one before the newest list recorded at or before the launch
    record's last write, in the file sequence (two lists can carry the same second). With no earlier list, that newest one.
    """
    newest = list_in_force(lists, moment)
    position = lists.index(newest)
    return lists[position - 1] if position else newest


# --- the private sets file and LS11's condition -----------------------------------

def rebuild_condition(entry, served_digest, model, sampling):
    """LS11's condition digest of a sets entry, run under a frozen list's served digest, a model and a sampling value.

    The sets are sorted by code point, every key is present, and the constants are
    collection 1.0's.
    """
    return digest_of({
        "scheme": CONDITION_SCHEME, "served": served_digest, "forwarded": sorted(entry["forwarded"]),
        "model": model, "sampling": sampling,
        "prompt": {"text": entry["text"], "acceptable": sorted(entry["acceptable"]), "forbidden": sorted(entry["forbidden"])},
        "framing": FRAMING_DIGEST, "declared_count": entry["declared_count"],
        "rulebook": RULEBOOK, "collector_revision": COLLECTOR_REVISION})


def load_sets(path):
    """The sets file: a JSON object keyed by condition digest, each value exactly the six members of SETS_MEMBERS.

    A refusal names the prompt (its name), never its text.
    """
    value = read_json_file(path, "sets file")
    if not isinstance(value, dict):
        raise InputError("sets file: not an object")
    sets = {}
    for key, entry in value.items():
        if not DIGEST.fullmatch(key):
            raise InputError("sets file: a key of %d characters is not a lowercase hexadecimal SHA-256 digest" % len(key))
        name = entry.get("prompt") if isinstance(entry, dict) and isinstance(entry.get("prompt"), str) else "the entry under %s" % key
        if not isinstance(entry, dict):
            raise InputError("sets file: the entry under %s is not an object" % key)
        for member in sorted(set(entry) - set(SETS_MEMBERS)):
            raise InputError("sets file: the entry for prompt %s holds the member %r, which the sets file does not allow" % (name, named(member)))
        for member in SETS_MEMBERS:
            if member not in entry:
                raise InputError("sets file: the entry for prompt %s has no member %r" % (name, named(member)))
        if not isinstance(entry["prompt"], str) or entry["prompt"] == "" or not isinstance(entry["text"], str):
            raise InputError("sets file: the entry under %s has a prompt or text that is not a string" % key)
        if isinstance(entry["declared_count"], bool) or not isinstance(entry["declared_count"], int):
            raise InputError("sets file: the entry for prompt %s has a declared_count that is not an integer" % name)
        for member in ("acceptable", "forbidden", "forwarded"):
            if not isinstance(entry[member], list) or not all(isinstance(item, str) for item in entry[member]):
                raise InputError("sets file: the entry for prompt %s has a %s that is not a list of tool names" % (name, member))
        sets[key] = entry
    return sets


def verify_sets(sets, files, lists):
    """Rebuild each sets entry's condition from the launches that name it and refuse one that does not reproduce its key.

    `files` maps a launch number to its (launch record, observation, sent mark, moment, trusted moment). Every launch
    of the store counts, an earlier pool's included: a launch names the entry it records as its `condition`. The
    inputs are the launch record's `model` and `sampling` (never defaulted: a launch record without one is an
    error), and the served digest of the frozen list in force at the launch. Returns the keys some launch named.
    """
    verified = set()
    for number in sorted(files):
        launch, moment = files[number][0], files[number][3]
        if launch is None or launch.get("condition") not in sets:
            continue
        key = launch["condition"]
        entry = sets[key]
        for member in ("model", "sampling"):
            if member not in launch:
                raise InputError("launch %d: the launch record has no %s member, which the condition of prompt %s is rebuilt from" % (number, member, entry["prompt"]))
        if not isinstance(launch["model"], str) or launch["model"] == "" or not (launch["sampling"] is None or isinstance(launch["sampling"], dict)):
            raise InputError("launch %d: the launch record's model or sampling has the wrong type" % number)
        built_under = list_before_stop if launch.get("status") == "stopped" and launch.get("stop") == "condition_changed" else list_in_force
        rebuilt = rebuild_condition(entry, built_under(lists, moment)["digest"], launch["model"], launch["sampling"])
        if rebuilt != key:
            raise InputError("sets file: the entry for prompt %s does not reproduce its condition digest from launch %d" % (entry["prompt"], number))
        verified.add(key)
    return verified


def launch_moment(sent, observation, launch_path):
    """When a launch happened: its prompt-sent mark (the `sent.json` object, or None), else its record's start, else its file's time."""
    if sent is not None:
        moment = parse_time(sent.get("sent"))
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


def in_launch_range(number, low, high):
    """Whether a launch number lies in a run's launch range: from `low` up to, not including, `high` (either may be None)."""
    return low is not None and number >= low and (high is None or number < high)


def read_object(path, label):
    value = read_json_file(path, label)
    if not isinstance(value, dict):
        raise InputError("%s: not an object" % label)
    return value


def load_store(store, config, differences, incomplete, selection):
    """Read the selected launches.

    `selection` says which launches are the run's: `mode` is `record`, `report` or `recovery`; `low` and `high` are the
    launch range (from the run's first launch up to, not including, the next run's first launch; either may be None);
    `listed` is the set of launch numbers the run's record lists (record mode only); `window` is a recovery pass's
    time window (recovery mode only).

    A launch of a recovery pass is one recovery wrote, in the pass's window: an observation record with `recovered`
    true, or a launch failure under `launch_interrupted`, whose recovery time (`recovery_moment`) is at or after the
    pass's start and before the next listed run's start. In record mode a launch is the run's when it is in the range, or when the record lists
    it and recovery wrote it (a trial recovery wrote belongs to the run that recovered it, LS34). A launch of the
    range that the record does not list is a difference (`launch_not_in_record`), unless its launch record is
    `stopped`: a launch stopped at LS24 step 3 or 8 is neither a trial nor a launch failure (LS24), is charged its
    reported cost (LS43) and is selected here. A listed launch outside the range that recovery did not write is a
    difference (`launch_outside_run`). A launch that began before the run's start time is a difference
    (`launch_before_run`): the start time confirms the range and never changes it.
    """
    if not os.path.isdir(store):
        raise InputError("store: not a directory")
    mode, low, high, listed = selection["mode"], selection["low"], selection["high"], selection["listed"]
    lists = load_frozen_lists(store)
    present = store_numbers(store)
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
        files[number] = (launch, observation, sent, launch_moment(sent, observation, launch_path))

    config["sets_verified"] = verify_sets(config["sets"], files, lists)
    pool_launches = defaultdict(list)
    for number, (_, observation, _, _) in files.items():
        if observation is not None and isinstance(observation.get("prompt"), str) and isinstance(observation.get("condition"), str):
            index = observation.get("index")
            if isinstance(index, int) and not isinstance(index, bool):
                pool_launches[(observation["prompt"], observation["condition"], index)].append(number)
    shared_index = {number: sorted(numbers) for numbers in pool_launches.values() if len(numbers) > 1 for number in numbers}

    def by_recovery(number):
        launch, observation = files[number][0], files[number][1]
        return ((observation is not None and observation.get("recovered") is True)
                or (launch is not None and launch.get("status") == "launch_failed" and launch.get("row") == "launch_interrupted"))

    records, failures, stopped, notes = [], [], [], []
    classes, launches, selected = {}, {}, []
    outside = unresolved = no_observation = not_listed = 0
    for number in present:
        launch, observation, sent, moment = files[number]
        trial_dir = os.path.join(store, str(number))
        status = launch.get("status") if launch else None
        launches[number] = launch
        recovered_by_pass = by_recovery(number)
        if mode == "recovery":
            if not recovered_by_pass or not in_window(recovery_moment(observation, os.path.join(trial_dir, "launch.json")), selection["window"]):
                outside += 1
                continue
        else:
            own = in_launch_range(number, low, high)
            if not own and listed is not None and number in listed and recovered_by_pass:
                own = True
            if not own and listed is not None and number in listed:
                differences.append({"trial": number, "kind": "launch_outside_run",
                                    "detail": "the run's record lists launch %d and it lies outside the run's launch range: it is no launch of this run" % number})
            elif not own:
                outside += 1
                continue
            elif listed is not None and number not in listed:
                not_listed += 1
                if launch is not None and status == "launched" and observation is None:
                    # LS33: every live run's recovery resolves each `launched` launch (a mark: a recovered trial; none: launch_interrupted)
                    # before the pre-check, and a run that leaves one ends with an engine fault and no record.
                    incomplete.append({"trial": number, "kind": "launch_unrecovered",
                                       "detail": "launch %d is `launched` with no observation record and the run's record does not list it: LS33's recovery resolves every such launch before the pre-check, so a run that wrote this record cannot have left it" % number})
                    continue
                if observation is None and sent is None and launch is None:
                    notes.append("launch %d has no launch record, no observation record and no prompt-sent mark: not a trial" % number)
                    continue
                if not (observation is None and status == "stopped"):
                    differences.append({"trial": number, "kind": "launch_not_in_record",
                                        "detail": "launch %d is in the run's launch range and the run's record does not list it" % number})
                    continue
            if moment is not None and moment < config["since"] and not recovered_by_pass:
                differences.append({"trial": number, "kind": "launch_before_run",
                                    "detail": "launch %d is in the run's launch range and its moment is before the run's start time: it is no launch of this run" % number})
        selected.append(number)
        if observation is not None:
            classes[number] = "trial"
            if status in ("launch_failed", "stopped"):
                differences.append({"trial": number, "kind": "launch_status",
                                    "detail": "the launch record says %s and an observation record exists" % shown(status)})
            check_launch_files(number, launch, observation, sent, differences)
            if number in shared_index:
                differences.append({"trial": number, "kind": "trial_index",
                                    "detail": "launch %d holds the index %s of its pool (prompt and condition), which launches %s also hold: a pool's indexes are unique" % (
                                        number, shown(observation.get("index")), ", ".join(str(n) for n in shared_index[number]))})
            in_force = list_in_force(lists, moment)
            record = analyse_trial(number, trial_dir, observation, launch, in_force["served"], in_force["digest"], config, differences, incomplete)
            records.append(record)
        elif status == "stopped":
            classes[number] = "stopped"
            check_unfinished_launch(number, launch, sent, differences)
            stop = launch.get("stop")
            if stop not in STOP_KINDS:
                differences.append({"trial": number, "kind": "stop_kind",
                                    "detail": "launch %d is stopped with stop %s, which is neither condition_changed nor model_changed (json-shapes 21a)" % (number, shown(stop))})
            item = {"launch": number, "stop": word(stop) if isinstance(stop, str) else "unknown", "cost": launch_cost(number, launch)}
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
                                    "detail": "launch %d failed with the row %s, which is not one of LS30's launch rows" % (number, shown(row))})
            failure = {"launch": number, "status": status, "row": word(row) if isinstance(row, str) else "unknown",
                       "cost": launch_cost(number, launch), "prompt": launch.get("prompt")}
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
    if selected and mode != "recovery":
        inside = [number for number in present if min(selected) <= number <= max(selected)]
        gaps = [{"after": a, "before": b} for a, b in zip(inside, inside[1:]) if b - a > 1]
        for gap in gaps:
            missing = list(range(gap["after"] + 1, gap["before"]))
            incomplete.append({"trial": None, "kind": "launch_number_gap",
                               "detail": "no launch directory for launch number(s) %s between launches %d and %d: the engine numbers each launch as the highest number plus one" % (
                                   ", ".join(str(n) for n in missing), gap["after"], gap["before"])})
    return records, failures, stopped, notes, {
        "sets": {"entries": len(config["sets"]), "reproduced": len(config["sets_verified"]),
                 "without_launch": len(config["sets"]) - len(config["sets_verified"])},
        "prompts": {entry["prompt"] for entry in config["sets"].values()},
        "launch_directories": len(selected), "outside_run": outside, "unresolved": unresolved, "no_observation": no_observation,
        "not_in_record": not_listed, "classes": classes, "launches": launches, "number_gaps": gaps}


def launch_cost(number, launch):
    """The cost a failed or stopped launch reported: a decimal, or None when it reported none; any other value is an error."""
    return stored_decimal(launch.get("cost"), "launch %d: the launch record's cost is not a decimal string (json-shapes 20)" % number)


def check_unfinished_launch(number, launch, sent, differences):
    """A launch that failed or stopped never reached its prompt-sent mark (LS24, json-shapes 21a): it holds no mark, and its record is its directory's."""
    if sent is not None:
        differences.append({"trial": number, "kind": "sent_present",
                            "detail": "launch %d is %s and its directory holds a prompt-sent mark (sent.json)" % (number, shown(launch.get("status")))})
    if launch.get("launch") != number:
        differences.append({"trial": number, "kind": "launch_number",
                            "detail": "the launch record says launch %s, its directory is %d" % (shown(launch.get("launch")), number)})


def check_launch_files(number, launch, observation, sent, differences):
    """The file set of one launch directory (json-shapes 21a, 22): its observation needs a launch record and a prompt-sent mark."""
    def diff(kind, detail):
        differences.append({"trial": number, "kind": kind, "detail": detail})
    if launch is None:
        diff("launch_record_missing", "the launch directory holds an observation record and no launch record")
    elif launch.get("launch") != number:
        diff("launch_number", "the launch record says launch %s, its directory is %d" % (shown(launch.get("launch")), number))
    if observation.get("launch") != number:
        diff("launch_number", "the observation record says launch %s, its directory is %d" % (shown(observation.get("launch")), number))
    if sent is None:
        diff("sent_missing", "the launch directory holds an observation record and no prompt-sent mark (sent.json)")
        return
    if sent.get("launch") != number:
        diff("launch_number", "the prompt-sent mark says launch %s, its directory is %d" % (shown(sent.get("launch")), number))
    if observation.get("started") != sent.get("sent"):
        diff("started_sent", "the observation record's started is %s, the prompt-sent mark's sent is %s (json-shapes 22: started is the mark's sent)" % (
            ("a time" if parse_time(observation.get("started")) is not None else "not a time"),
            ("a time" if parse_time(sent.get("sent")) is not None else "not a time")))


def stat(values, limit, unit, records, figure, **extra):
    present = [v for v in values if v is not None]
    excluded = Counter(r["excluded"][figure] for r in records if figure in r["excluded"])
    figures = {"unit": unit, "limit": limit, "max_seen": max(present) if present else None,
               "measured_" + unit: len(present), "over": sum(1 for v in present if v > limit),
               "at": sum(1 for v in present if v == limit), "excluded_trials": dict(excluded)}
    figures.update(extra)
    return figures


def measure(records):
    """The figures, each against its LS16 limit, in the unit of its denominator."""
    trials = [r for r in records if not r["recovered"]]
    figures = {}
    figures["turns"] = stat([r["turns"] for r in trials], LIMITS["turns"], "trials", records, "turns")
    figures["wall_seconds"] = stat([r["wall_seconds"] for r in trials], LIMITS["wall_seconds"], "trials", records, "wall_seconds")
    figures["cost_usd"] = stat([r["reported"] for r in trials], LIMITS["cost_usd"], "trials", records, "cost_usd")
    figures["forwarded_in_all"] = stat([r["forwarded_in_all"] for r in trials], LIMITS["all_tools"], "trials", records, "forwarded_in_all")
    per_tool = [count for r in trials for count in r["forwarded_per_tool"].values()]
    figures["forwarded_per_tool"] = stat(per_tool, LIMITS["per_tool_read"], "pairs", records, "forwarded_per_tool")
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


def limit_differences(records, differences, advisories):
    """A value over its limit, where the trial's end kind does not account for it.

    A figure the agent's behaviour alone can push over a limit (a result over
    result_size_chars, a cost or a turn count over its limit on an end Claude
    Code itself produced, a wall time over trial_timeout_seconds by no more
    than the 1 s resolution) is an advisory for the owner, not a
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
            checks.append(("forwarded calls to tool %s" % name, count, LIMITS["per_tool_read"], False))
        for label, value, limit, allowed in checks:
            if value is None or value <= limit or allowed:
                continue
            figure = decimal_text(value) if isinstance(value, Decimal) else value
            if label in ("cost", "turns") and produced in CLAUDE_CODE_ENDS:
                advisories.append({"trial": r["trial"], "kind": "limit_advisory_owner",
                                   "detail": "a trial whose end Claude Code produced (%s) reports %s %s, over its limit %s: Claude Code itself went past it, so this is for the owner" % (
                                       produced, label, figure, limit)})
            elif label == "wall time" and value - limit <= LIMITS["resolution_seconds"]:
                advisories.append({"trial": r["trial"], "kind": "limit_advisory_owner",
                                   "detail": "wall time %s is over its limit %s by no more than the %s s resolution: for the owner" % (
                                       figure, limit, LIMITS["resolution_seconds"])})
            else:
                differences.append({"trial": r["trial"], "kind": "limit", "detail": "%s %s is over its limit %s" % (label, figure, limit)})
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
    ends = Counter(word(r["end"]) for r in trials)
    errored = [r for r in trials if r["errored_row"] is not None]
    launch_cost = sum((f["cost"] for f in failures + stopped if f["cost"] is not None), Decimal(0))
    reported_total = sum((r["cost_reported_stored"] for r in trials if r["cost_reported_stored"] is not None), Decimal(0)) + launch_cost
    charged_total = sum((r["cost_charged_stored"] for r in trials if r["cost_charged_stored"] is not None), Decimal(0)) + launch_cost
    reported_re = sum((r["cost_reported_recomputed"] for r in trials if r["cost_reported_recomputed"] is not None), Decimal(0)) + launch_cost
    charged_re = sum((r["cost_charged_recomputed"] for r in trials if r["cost_charged_recomputed"] is not None), Decimal(0)) + launch_cost
    versions = sorted({word(r["observation"].get("claude_code_version")) for r in trials if r["observation"].get("claude_code_version")})
    outcomes = Counter(word(r["observation"].get("outcome")) for r in trials)
    reads = Counter()
    for r in trials:
        reads.update(r["listing_reads"])
    return {
        "trials": len(trials), "recovered": sum(1 for r in trials if r["recovered"]), "errored": len(errored),
        "stopped_launches": len(stopped),
        "launches_selected": len(trials) + len(failures) + len(stopped) + selection["unresolved"] + selection["no_observation"],
        "launches_outside_run": selection["outside_run"], "launches_not_in_record": selection["not_in_record"],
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


SHAPE_TEXT = re.compile(r"[a-z][a-z0-9_]{0,39}|<not a string>")


def shape_name(shape):
    """An event shape as printed: Claude Code's `type` and `subtype` words (lowercase, underscores), else withheld."""
    parts = ["<name withheld>" if not SHAPE_TEXT.fullmatch(part) else part for part in shape if part is not None]
    return "/".join(parts)


def shape_known(shape):
    return shape in KNOWN_SHAPES or shape[0] == "result"


def call_figures_of(records, failures):
    trials = [r for r in records if not r["recovered"]]
    # Helper restart: a trial counts when no row stopped it before the gateway's own (LS30's order), a launch failure always.
    gateway_at = ROW_ORDER.index("gateway_failure")
    counted = [r for r in records if r["errored_row"] is None or (r["errored_row"] in ROW_ORDER and ROW_ORDER.index(r["errored_row"]) >= gateway_at)]
    rows = Counter(word(r["errored_row"]) for r in records if r["errored_row"] is not None)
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
        "helper_restart_launches_counted": len(failures) + len(counted),
        "helper_restart_left_out": len(records) - len(counted),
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
    stop_kind = word(stop.get("kind")) if isinstance(stop, dict) and isinstance(stop.get("kind"), str) else None
    return {"spent": spent, "trials": trials, "failures": [n for n in failures if n is not None],
            "trial_items": trial_items, "failure_items": [item for item in failure_items if item["launch"] is not None],
            "all_failure_items": failure_items, "failures_without_launch": sum(1 for n in failures if n is None),
            "stop_kind": stop_kind}


LEDGER_BUILD_MEMBERS = ("pql_build", "fix_builds", "subject_digest", "claude_code_digest")
LEDGER_RUN_MEMBERS = ("name", "kind", "first_launch", "started", "record", "report", "reconciled")
RUN_KINDS = ("trial", "recovery", "setup")


def read_ledger(path):
    """The private run ledger: (its build block, its runs in the order they ran), each member checked.

    A run's `record` and `report` paths are made absolute against the ledger file's directory.
    """
    value = read_json_file(path, "ledger")
    base = os.path.dirname(os.path.abspath(path))
    if not isinstance(value, dict) or set(value) != {"build", "runs"}:
        raise InputError("ledger: not an object with the members build and runs, and no other")
    build = value["build"]
    if (not isinstance(build, dict) or set(build) != set(LEDGER_BUILD_MEMBERS)
            or not all(isinstance(build[m], str) for m in ("pql_build", "subject_digest", "claude_code_digest"))
            or not isinstance(build["fix_builds"], list) or not all(isinstance(item, str) for item in build["fix_builds"])):
        raise InputError("ledger: build is not an object with pql_build, fix_builds, subject_digest and claude_code_digest")
    if not isinstance(value["runs"], list):
        raise InputError("ledger: runs is not an array")
    runs, names, last_first = [], set(), 0
    for item in value["runs"]:
        if not isinstance(item, dict) or set(item) != set(LEDGER_RUN_MEMBERS):
            raise InputError("ledger: a run is not an object with the members %s" % ", ".join(LEDGER_RUN_MEMBERS))
        name = item["name"]
        if not isinstance(name, str) or not NAME_TEXT.fullmatch(name) or name in names:
            raise InputError("ledger: a run name is not a unique plain identifier")
        names.add(name)
        first = item["first_launch"]
        if first is not None and (isinstance(first, bool) or not isinstance(first, int) or first < 1 or first <= last_first):
            raise InputError("ledger: run %s has a first_launch that is not a positive integer above the earlier runs' first launches" % name)
        if first is not None:
            last_first = first
        if item["kind"] not in RUN_KINDS:
            raise InputError("ledger: run %s has a kind that is not trial, recovery or setup" % name)
        started = parse_time(item["started"])
        if started is None:
            raise InputError("ledger: run %s has a started that is not an RFC 3339 time" % name)
        for member in ("record", "report"):
            if item[member] is not None and (not isinstance(item[member], str) or item[member] == ""):
                raise InputError("ledger: run %s has a %s that is neither null nor a path" % (name, member))
        reconciled = item["reconciled"]
        if reconciled is not None:
            if (not isinstance(reconciled, dict) or set(reconciled) != {"spent", "ruling"} or to_decimal(reconciled["spent"]) is None
                    or not isinstance(reconciled["spent"], str) or not isinstance(reconciled["ruling"], str)):
                raise InputError("ledger: run %s has a reconciled that is not null or {spent, ruling}" % name)
            if item["record"] is not None or item["report"] is not None:
                raise InputError("ledger: run %s is reconciled and also has a record or a report" % name)
        runs.append({**item, "started_at": started,
                     "record": os.path.join(base, item["record"]) if item["record"] else None,
                     "report": os.path.join(base, item["report"]) if item["report"] else None})
    return build, runs


def load_ledger(path):
    return read_ledger(path)[1]


def recovery_window(runs, run):
    """When a recovery pass wrote its launches: from its ledger start up to the start of the next listed run (open after the last).

    Recovery sets an observation's `ended` to when it wrote the record (json-shapes 22), so a launch recovery wrote
    belongs to the pass whose window holds that time, and two passes in one ledger are told apart.
    """
    index = next(i for i, other in enumerate(runs) if other["name"] == run["name"])
    return run["started_at"], (runs[index + 1]["started_at"] if index + 1 < len(runs) else None)


def in_window(moment, window):
    """Whether a time falls at or after the window's start and before its end; a launch with no readable time cannot be excluded."""
    if moment is None:
        return True
    start, end = window
    return moment >= start and (end is None or moment < end)


def recovery_moment(observation, launch_path):
    """When recovery wrote a launch: its observation's `ended`, or for a launch failure with no observation, its launch file's last write."""
    if observation is not None:
        return parse_time(observation.get("ended"))
    try:
        return os.stat(launch_path).st_mtime
    except OSError:
        return None


def pick_run(runs, name):
    """The run named `name` and its launch range (first launch up to the next listed run's first launch), or an error when it cannot be compared."""
    for index, run in enumerate(runs):
        if run["name"] == name:
            break
    else:
        raise InputError("ledger: no run named %s" % named(name))
    if run["kind"] == "setup":
        raise InputError("ledger: run %s is a setup run, which is never compared" % name)
    if run["record"] is None and run["report"] is None:
        raise InputError("ledger: run %s has neither a record nor a report: it is not compared" % name)
    if run["record"] is not None and run["report"] is not None:
        raise InputError("ledger: run %s has both a record and a report" % name)
    if run["kind"] == "recovery" and run["record"] is not None:
        raise InputError("ledger: run %s is a recovery pass, which is compared from its report" % name)
    if run["kind"] == "recovery" and run["first_launch"] is not None:
        raise InputError("ledger: run %s is a recovery pass and names a first launch" % name)
    following = [other["first_launch"] for other in runs[index + 1:] if other["first_launch"] is not None]
    return run, run["first_launch"], (following[0] if following else None)


def read_report(path):
    """The report's `steering` member (json-shapes 23): counts only, or null when the run counted nothing."""
    value = read_json_file(path, "report")
    if not isinstance(value, dict) or "steering" not in value:
        raise InputError("report: no steering member")
    steering = value["steering"]
    if steering is None:
        return {"stop_kind": None, "trials": 0, "launch_failures": 0, "errored": 0, "spent": Decimal(0)}
    members = ("stop", "trials", "launch_failures", "errored", "spent", "complete")
    if not isinstance(steering, dict) or set(steering) != set(members):
        raise InputError("report: steering is not null or an object with stop, trials, launch_failures, errored, spent and complete")
    counts = {}
    for member in ("trials", "launch_failures", "errored"):
        count = steering[member]
        if isinstance(count, bool) or not isinstance(count, int) or count < 0:
            raise InputError("report: steering.%s is not a count" % member)
        counts[member] = count
    spent = to_decimal(steering["spent"])
    if spent is None or not isinstance(steering["spent"], str):
        raise InputError("report: steering.spent is not a decimal")
    stop = steering["stop"]
    if stop is not None and not isinstance(stop, str):
        raise InputError("report: steering.stop is not a stop kind or null")
    return {"stop_kind": word(stop), "spent": spent, **counts}


def recovery_launches(recorded):
    """The launches the record lists that recovery wrote (LS33): a trial under `recovered`, a launch failure under `launch_interrupted`."""
    return ({item["launch"] for item in recorded["trial_items"] if isinstance(item, dict) and item.get("errored_row") == "recovered"}
            | {item["launch"] for item in recorded["failure_items"] if isinstance(item, dict) and item.get("row") == "launch_interrupted"})


# json-shapes 23: a trial summary and a launch-failure entry, no other member.
TRIAL_MEMBERS = ("launch", "prompt", "index", "outcome", "errored_row", "end", "cost_charged", "claude_code_version")
FAILURE_MEMBERS = ("launch", "prompt", "row")
# What the store holds a launch as, for a record entry that lists it as something else.
CLASS_TEXT = {
    "trial": "a trial", "failure": "a launch failure",
    "stopped": "a stopped launch (neither a trial nor a launch failure)",
    "unresolved": "a launch with no prompt-sent mark", "empty": "no launch"}


def check_entry_members(item, array, members, diff):
    """A record entry of `steering.<array>` holds exactly the members json-shapes 23 gives it: extra ones, then missing ones."""
    number = item["launch"]
    for member in sorted(set(item) - set(members)):
        diff(number, "a steering.%s entry holds the member %r, which json-shapes 23 does not give it" % (array, named(member)))
    for member in members:
        if member not in item:
            diff(number, "the steering.%s entry for launch %d has no %s member" % (array, number, member))


def compare_record_entries(recorded, records, failures, selection, differences):
    """Each entry of the run's record against the store (json-shapes 23, LS34).

    A trial summary is compared member by member with the observation record
    (and its prompt with the launch record's); a launch failure's row and prompt
    with the launch record. The two arrays are compared with the store's
    classification of each launch, so a trial listed as a failure (or the
    reverse), a stopped launch listed at all, and a launch listed twice are
    differences even when the counts agree.
    """
    classes, launches, prompts = selection["classes"], selection["launches"], selection["prompts"]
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
        check_entry_members(item, "trials", TRIAL_MEMBERS, diff)
        cls = classes.get(number)
        if cls is None:
            continue  # launch_missing already
        if cls != "trial":
            diff(number, "the record lists launch %d as a trial, the store holds it as %s" % (number, CLASS_TEXT[cls]))
            continue
        record = by_trial.get(number)
        if record is None:
            continue  # no_observation already
        observation, launch = record["observation"], launches.get(number)
        if isinstance(launch, dict) and observation.get("prompt") != launch.get("prompt"):
            diff(number, "the observation record's prompt for launch %d is %s, the launch record's is %s" % (
                number, show_member("prompt", observation.get("prompt"), prompts), show_member("prompt", launch.get("prompt"), prompts)))
        for member in TRIAL_MEMBERS[1:]:
            if member not in item:
                continue
            stored = observation.get(member)
            if member == "cost_charged":
                same = to_decimal(item[member]) is not None and to_decimal(item[member]) == to_decimal(stored)
            else:
                same = item[member] == stored and type(item[member]) is type(stored)
            if not same:
                diff(number, "the record's %s for launch %d is %s, the observation record's is %s" % (
                    member, number, show_member(member, item[member], prompts), show_member(member, stored, prompts)))
    for item in recorded["failure_items"]:
        number = item["launch"]
        check_entry_members(item, "launch_failures", FAILURE_MEMBERS, diff)
        cls = classes.get(number)
        if cls is None:
            continue
        if cls != "failure":
            diff(number, "the record lists launch %d as a launch failure, the store holds it as %s" % (number, CLASS_TEXT[cls]))
            continue
        launch = launches.get(number) or {}
        for member, stored in (("prompt", launch.get("prompt")), ("row", launch.get("row"))):
            if member in item and item[member] != stored:
                diff(number, "the record's %s for launch %d is %s, the launch record's is %s" % (
                    member, number, show_member(member, item[member], prompts), show_member(member, stored, prompts)))


def check_stop_kind(stop_kind, source, stopped, failures, differences, incomplete):
    """The stop kind a record or a report holds against the run's stopped launches and its stopping launch failures."""
    for item in stopped:
        if item["stop"] not in STOP_KINDS:
            continue  # reported once, as stop_kind, by the store read
        if stop_kind is None:
            incomplete.append({"trial": item["launch"], "kind": "stop_kind_unread",
                               "detail": "the %s holds no stop kind to compare with launch %d's stop %s" % (source, item["launch"], item["stop"])})
        elif stop_kind != item["stop"]:
            differences.append({"trial": item["launch"], "kind": "stop_kind",
                                "detail": "launch %d is stopped with %s (LS24), the %s's stop kind is %s" % (item["launch"], item["stop"], source, stop_kind)})
    # LS30: every launch row but launch_interrupted stops the run with launch_failed (LS31); json-shapes 23's stop row agrees.
    stopping = [f for f in failures if f["row"] in LAUNCH_ROWS and f["row"] != "launch_interrupted"]
    if stopping and stop_kind is not None and stop_kind != "launch_failed":
        differences.append({"trial": stopping[-1]["launch"], "kind": "record_entry",
                            "detail": "launch %d failed with %s, which stops the run with launch_failed (LS30, LS31), and the %s's stop kind is %s (json-shapes 23)" % (
                                stopping[-1]["launch"], stopping[-1]["row"], source, stop_kind)})


def build_report(args):
    runs = load_ledger(args.ledger)
    run_entry, low, high = pick_run(runs, args.run)
    config = {"since": run_entry["started_at"]}
    config["sets"] = load_sets(args.sets)
    differences, incomplete, advisories = [], [], []
    mode = "recovery" if run_entry["kind"] == "recovery" else ("record" if run_entry["record"] is not None else "report")
    recorded = read_record(run_entry["record"]) if mode == "record" else None
    reported = read_report(run_entry["report"]) if mode != "record" else None
    listed = (set(recorded["trials"]) | set(recorded["failures"])) if recorded else None
    records, failures, stopped, notes, selection = load_store(
        args.store, config, differences, incomplete, {"mode": mode, "low": low, "high": high, "listed": listed,
                                                                "window": recovery_window(runs, run_entry)})
    figures = measure(records)
    limit_differences(records, differences, advisories)
    run = run_summary(records, failures, stopped, selection)
    not_measurable = [
        "time from TERM to exit: process.json holds only the process group and its start time",
        "events, upstream, claude_code_version, system_prompt, plan_model and check_id of an observation record: nothing in the store holds what they are recomputed from, so they are not recomputed",
    ]
    selected_trials = len(records) + selection["no_observation"]
    selected_failures = len(failures) + selection["unresolved"]
    launchless_failures = 0
    if recorded:
        if len(recorded["trials"]) != selected_trials:
            differences.append({"trial": None, "kind": "record_count", "detail": "the record lists %d trial(s), the store holds %d for them" % (
                len(recorded["trials"]), selected_trials)})
        if len(recorded["failures"]) != selected_failures:
            differences.append({"trial": None, "kind": "record_count", "detail": "the record lists %d launch failure(s) with a launch, the store holds %d for them" % (
                len(recorded["failures"]), selected_failures)})
        compare_record_entries(recorded, records, failures, selection, differences)
        check_stop_kind(recorded["stop_kind"], "record", stopped, failures, differences, incomplete)
        recovered_launches = recovery_launches(recorded)
        # LS24 step 8: model_changed before the prompt is a stopped launch; after it, a trial this run launched (LS31).
        if (recorded["stop_kind"] == "model_changed" and not stopped
                and not any(n not in recovered_launches for n in recorded["trials"])):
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
                and any(n not in recovered_launches for n in recorded["trials"])):
            differences.append({"trial": None, "kind": "stop_kind",
                                "detail": "the record's stop kind is condition_changed and it lists a trial this run launched, so the stop came at LS24 step 3 as a stopped launch, and no stopped launch belongs to the run (LS45)"})
        run["record_launch_failures_without_launch"] = recorded["failures_without_launch"]
        spent = recorded["spent"]
        spent_source = "record"
    else:
        # The report holds counts only (json-shapes 23): the launches of the run are compared with them.
        errored_trials = sum(1 for r in records if r["errored_row"] is not None)
        for member, held in (("trials", selected_trials), ("errored", errored_trials)):
            if reported[member] != held:
                differences.append({"trial": None, "kind": "report_count", "detail": "the report counts %d %s trial(s), the store holds %d for the run" % (
                    reported[member], "errored" if member == "errored" else "added", held)})
        if reported["launch_failures"] < selected_failures:
            differences.append({"trial": None, "kind": "report_count", "detail": "the report counts %d launch failure(s), the store holds %d for the run" % (
                reported["launch_failures"], selected_failures)})
        launchless_failures = max(0, reported["launch_failures"] - selected_failures)
        check_stop_kind(reported["stop_kind"], "report", stopped, failures, differences, incomplete)
        spent = reported["spent"]
        spent_source = "report"
    if run["launches_selected"] == 0:
        incomplete.append({"trial": None, "kind": "no_launch",
                           "detail": "no launch of the store belongs to the run: nothing was measured"})
    if spent != Decimal(run["cost_charged_recomputed"]):
        differences.append({"trial": None, "kind": "spent", "detail": "the %s's spent is %s, the selected launches charge %s" % (
            spent_source, decimal_text(spent), run["cost_charged_recomputed"])})
    call_figures = call_figures_of(records, failures)
    owner_review = owner_review_items(records, failures, advisories, recorded, launchless_failures)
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
        "mode": mode,
        "clean": not differences,
        "complete": not incomplete,
        "differences": differences,
        "incomplete": incomplete,
        "owner_review": owner_review,
        "advisories": advisories,
        "run": run,
        "sets": selection["sets"],
        "launch_failures": launch_failure_summary(failures),
        "stopped_launches": [{"launch": item["launch"], "stop": item["stop"], "cost": decimal_text(item["cost"])} for item in stopped],
        "limits": figures,
        "calls": call_figures,
        "not_measurable": not_measurable,
        "notes": notes,
        "trial_ids": [r["trial"] for r in records],
    }


def owner_review_items(records, failures, advisories, recorded=None, launchless_failures=0):
    """What the owner must see before a run with no difference counts as read .

    A trial that ended `turn_limit`, `dollar_limit` or `timeout`; a
    `transcript_unclassified` or `gateway_failure` row; a `call_mismatch` (a
    stored or derived row, or an unjournaled call or unpaired journal entry:
    LS27); an event shape LS29 and LS30 do not name; every launch failure,
    whatever its row, the failure at the tool-list check included; a
    `limit_advisory_owner` advisory.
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
                          "detail": "the transcript and the journal differ (LS27): %d unjournaled call(s), %d unpaired journal entr%s" % (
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
                    word(item.get("row")) if isinstance(item.get("row"), str) else "unknown")})
    for _ in range(launchless_failures):
        items.append({"trial": None, "kind": "launch_failure",
                      "detail": "the report counts a launch failure the store holds no launch for (the tool-list check)"})
    for item in advisories:
        if item["kind"] == "limit_advisory_owner":
            items.append({"trial": item["trial"], "kind": "limit_advisory_owner", "detail": item["detail"]})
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


def calls_without_shapes(report):
    """The report's call figures without the per-trial rows and the event shapes, which the output prints on their own."""
    return {key: value for key, value in report["calls"].items() if key not in ("derived_rows_per_trial", "event_shapes", "unknown_event_shapes")}


def public_summary(report):
    run = report["run"]
    calls = calls_without_shapes(report)
    calls["unknown_event_shape_count"] = sum(report["calls"]["unknown_event_shapes"].values())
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
    out.append("steering grade comparison: %s" % headline)
    out.append("trials: %d (recovered %d), errored: %d, launch failures: %d, stopped launches: %d, end kinds: %s" % (
        run["trials"], run["recovered"], run["errored"], report["launch_failures"]["count"], run["stopped_launches"], json.dumps(run["end_kinds"], sort_keys=True)))
    out.append("launches of the run's range that its record does not list: %d" % run["launches_not_in_record"])
    out.append("store launches outside the run's launch range, left out: %d" % run["launches_outside_run"])
    if run["launch_number_gaps"]:
        out.append("launch numbers missing between the selected launches (incomplete): %s" % json.dumps(run["launch_number_gaps"]))
    out.append("trials whose stored listing was re-checked: %d (replies read by request id: %d, as the last reply: %d)" % (
        run["listing_rechecked_trials"], run["listing_replies_read_by_request_id"], run["listing_replies_read_as_last_reply"]))
    out.append("cost reported: %s (recorded %s), charged: %s (recorded %s), of which launch failures reported %s" % (
        run["cost_reported_recomputed"], run["cost_reported_recorded"], run["cost_charged_recomputed"], run["cost_charged_recorded"], run["launch_cost_reported"]))
    out.append("claude code: %s" % (", ".join(run["claude_code_versions"]) or "not recorded"))
    out.append("sets entries: %d, rebuilt from a launch and reproduced: %d, named by no launch of the store: %d" % (
        report["sets"]["entries"], report["sets"]["reproduced"], report["sets"]["without_launch"]))
    out.append("limits (LS16):")
    for name, value in report["limits"].items():
        out.append(render_figure(name, value))
    calls = calls_without_shapes(report)
    out.append("calls: %s" % json.dumps(calls, sort_keys=True))
    out.append("event shapes after the prompt (type/subtype): %s" % json.dumps(report["calls"]["event_shapes"], sort_keys=True))
    out.append("unknown event shapes: %s" % json.dumps(report["calls"]["unknown_event_shapes"], sort_keys=True))
    out.append("derived rows per trial: %s" % json.dumps(report["calls"]["derived_rows_per_trial"], sort_keys=True))
    if report["launch_failures"]["count"]:
        out.append("launch failures by row: %s" % json.dumps(report["launch_failures"]["by_row"], sort_keys=True))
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


# --- the sets check, the build check and the charged total ---------------------------

def store_numbers(store):
    """The launch numbers of a store: its all-digit directories, in order."""
    if not os.path.isdir(store):
        raise InputError("store: not a directory")
    return sorted(int(name) for name in os.listdir(store) if name.isdigit() and os.path.isdir(os.path.join(store, name)))


def read_launch_file(store, number, name):
    path = os.path.join(store, str(number), name)
    return read_object(path, "launch %d %s" % (number, name)) if os.path.exists(path) else None


def check_sets(args):
    """The sets file against a stated plan: (text, exit status). The plan's `steering` block states the model, the frozen list's digest and each prompt's condition.

    Each plan prompt's condition must be the key of a sets entry for that prompt, and the entry, rebuilt (LS11) under the
    plan's frozen digest and model with a null sampling (the plan states none; a scripted agent's would be the script's,
    which the plan does not carry, so that plan is refused), must reproduce the key. A plan prompt whose condition is null
    (no frozen list) has nothing to rebuild under: it is not evaluated, and the check never reads as clean. A plan that lists
    no prompt rebuilt nothing and is not evaluated either.
    """
    sets = load_sets(args.sets)
    plan = read_json_file(args.plan, "plan")
    steering = plan.get("steering") if isinstance(plan, dict) else None
    if not isinstance(steering, dict) or not isinstance(steering.get("prompts"), list):
        raise InputError("plan: no steering block with prompts")
    if steering.get("agent") != "claude-code":
        raise InputError("plan: the agent is not claude-code, so the plan does not state the sampling a condition is rebuilt from")
    if not steering["prompts"]:
        return "sets check: not evaluated: the plan lists no prompt, so no condition was rebuilt\n", 3
    wrong, unevaluated, reproduced = [], [], 0
    for item in steering["prompts"]:
        name = item.get("name") if isinstance(item, dict) else None
        if not isinstance(name, str):
            raise InputError("plan: a prompt has no name")
        condition = item.get("condition")
        if condition is None:
            unevaluated.append(named(name))
            continue
        if not isinstance(condition, str) or not DIGEST.fullmatch(condition):
            raise InputError("plan: the condition of prompt %s is neither null nor a digest" % named(name))
        entry = sets.get(condition)
        if entry is None or entry["prompt"] != name or rebuild_condition(entry, steering.get("frozen"), steering.get("model"), None) != condition:
            wrong.append(named(name))
        else:
            reproduced += 1
    if wrong:
        raise InputError("sets check: no sets entry reproduces the plan's condition digest for prompt(s) %s" % ", ".join(wrong))
    if unevaluated:
        return "sets check: not evaluated: the plan states no condition for prompt(s) %s (no frozen list)\n" % ", ".join(unevaluated), 3
    return "sets check: clean, %d plan prompt(s) reproduced from the sets file\n" % reproduced, 0


def run_observations(store, runs, run, low, high):
    """The launch numbers of a run's observation records, with each record and its launch record.

    A run's launches are those of its launch range, and a trial recovery wrote that the run's record lists (LS34); a
    recovery pass's are those it recovered, in its window.
    """
    listed = set(read_record(run["record"])["trials"]) if run["record"] is not None else None
    window = recovery_window(runs, run) if run["kind"] == "recovery" else None
    found = []
    for number in store_numbers(store):
        observation = read_launch_file(store, number, "observation.json")
        if observation is None:
            continue
        recovered = observation.get("recovered") is True
        if window is not None:
            own = recovered and in_window(recovery_moment(observation, None), window)
        else:
            own = in_launch_range(number, low, high) or (listed is not None and number in listed and recovered)
        if own:
            found.append((number, observation, read_launch_file(store, number, "launch.json")))
    return found


def run_unfinished_launches(store, runs, run, low, high):
    """The launch numbers of a run's failed and stopped launches, with each launch record (json-shapes 21a: they hold the Claude Code copy too).

    Selected as the observation records are: the launch range, a launch failure under `launch_interrupted` that the run's record
    lists (recovery wrote it), and for a recovery pass the launches it wrote in its window.
    """
    listed = set(read_record(run["record"])["failures"]) if run["record"] is not None else None
    window = recovery_window(runs, run) if run["kind"] == "recovery" else None
    found = []
    for number in store_numbers(store):
        if read_launch_file(store, number, "observation.json") is not None:
            continue
        launch = read_launch_file(store, number, "launch.json")
        if launch is None or launch.get("status") not in ("launch_failed", "stopped"):
            continue
        interrupted = launch.get("status") == "launch_failed" and launch.get("row") == "launch_interrupted"
        if window is not None:
            own = interrupted and in_window(recovery_moment(None, os.path.join(store, str(number), "launch.json")), window)
        else:
            own = in_launch_range(number, low, high) or (listed is not None and number in listed and interrupted)
        if own:
            found.append((number, launch))
    return found


def build_check(args):
    """Each trial of a run against the ledger's fixed build: (text, exit status).

    A trial that recovery wrote holds no `pql_build` and is checked for its digests only. A difference is named by launch
    counter and field; a build is never printed, only a digest.
    """
    build, runs = read_ledger(args.ledger)
    run, low, high = pick_run(runs, args.run)
    trials = run_observations(args.store, runs, run, low, high)
    unfinished = run_unfinished_launches(args.store, runs, run, low, high)
    differences = []

    def diff(number, field, detail):
        differences.append("DIFFERENCE launch %d: %s: %s" % (number, field, detail))

    def check_claude_digest(number, launch):
        claude = launch.get("claude_code") if launch is not None else None
        claude_digest = claude.get("digest") if isinstance(claude, dict) else None
        if claude_digest != build["claude_code_digest"]:
            diff(number, "claude_code_digest", "is %s, the ledger's is %s" % (shown(claude_digest), build["claude_code_digest"]))
    for number, observation, launch in trials:
        if observation.get("recovered") is not True:
            value = observation.get("pql_build")
            if not isinstance(value, str) or value == "":
                diff(number, "pql_build", "is not a build string")
            elif value.endswith("+dirty"):
                diff(number, "pql_build", "is a modified tree (+dirty)")
            elif value == "unknown":
                diff(number, "pql_build", "is unknown")
            elif value != build["pql_build"] and value not in build["fix_builds"]:
                diff(number, "pql_build", "is neither the ledger's build nor an allowed fix build")
        if observation.get("subject_digest") != build["subject_digest"]:
            diff(number, "subject_digest", "is %s, the ledger's is %s" % (shown(observation.get("subject_digest")), build["subject_digest"]))
        check_claude_digest(number, launch)
    # Every launch ran the kept Claude Code copy, one that never reached its prompt included.
    for number, launch in unfinished:
        check_claude_digest(number, launch)
    if not trials and not differences:
        return "build check: not evaluated: no trial of the run %s is in the store\n" % named(args.run), 3
    covered = "%d trial(s)" % len(trials) + (" and %d failed or stopped launch(es)" % len(unfinished) if unfinished else "")
    head = "build check: %d difference(s) in %s\n" % (len(differences), covered) if differences else "build check: clean, %s\n" % covered
    return head + "".join(item + "\n" for item in differences), (1 if differences else 0)


def charged_total(args):
    """The store's charges against what the ledger's runs spent: (text, exit status).

    The store's charge is the `cost_charged` of every observation record plus the reported `cost` of every stopped and
    failed launch (LS43). The ledger's is each run's stored record's `spent`, or its report's when it wrote no record, or
    the owner's reconciled `spent` for a run that wrote neither. Decimal arithmetic.
    """
    runs = load_ledger(args.ledger)
    observed, launch_costs = Decimal(0), Decimal(0)
    charges = 0
    for number in store_numbers(args.store):
        observation = read_launch_file(args.store, number, "observation.json")
        if observation is not None:
            cost = to_decimal(observation.get("cost_charged"))
            if cost is None:
                raise InputError("launch %d: the observation record's cost_charged is not a decimal" % number)
            observed += cost
            charges += 1
        launch = read_launch_file(args.store, number, "launch.json")
        if launch is not None and launch.get("status") in ("launch_failed", "stopped") and launch.get("cost") is not None:
            cost = to_decimal(launch["cost"])
            if cost is None:
                raise InputError("launch %d: the launch record's cost is not a decimal" % number)
            launch_costs += cost
            charges += 1
    spent, reconciled, unreadable, sources = Decimal(0), Decimal(0), [], 0
    for run in runs:
        if run["record"] is not None and run["report"] is not None:
            raise InputError("ledger: run %s has both a record and a report" % run["name"])
        if run["reconciled"] is not None:
            reconciled += to_decimal(run["reconciled"]["spent"])
        elif run["record"] is not None:
            spent += read_record(run["record"])["spent"]
        elif run["report"] is not None:
            spent += read_report(run["report"])["spent"]
        else:
            # Every run, a setup run included, wrote a record or a report or is reconciled by the owner's ruling:
            # a run with none of the three has a spend the check cannot read, and it is never counted as zero.
            unreadable.append(run["name"])
            continue
        sources += 1
    if unreadable:
        return "charged total: not evaluated: run(s) %s have no record, no report and no reconciled spend, so the ledger's spent is unknown\n" % ", ".join(unreadable), 3
    if not charges and not sources:
        return "charged total: not evaluated: the store holds no charged launch and no ledger spend was read, so nothing was compared\n", 3
    charged, stated = observed + launch_costs, spent + reconciled
    text = "charged total: store charged %s (observations %s, stopped and failed launches %s); ledger spent %s (reconciled %s); difference %s\n" % (
        decimal_text(charged), decimal_text(observed), decimal_text(launch_costs), decimal_text(stated), decimal_text(reconciled), decimal_text(charged - stated))
    return ("MISMATCH " if charged != stated else "") + text, (1 if charged != stated else 0)


DESCRIPTION = "Compare a steering grade run's trial store with its transcripts and the private sets file."
EPILOG = """\
exit status (in this precedence: 2, 1, 4, 3, 0):
  2  error: bad options, a missing, unreadable or malformed input, or any unexpected exception
  1  differences found (each is listed)
  4  no differences, but the owner must review: a trial that ended turn_limit,
     dollar_limit or timeout, a transcript_unclassified, gateway_failure or call_mismatch row, a
     limit_advisory_owner advisory, any launch failure, or an event shape LS29 and LS30 do not
     name; each is listed as an `owner review` line and under `owner_review` in --json. It
     outranks an incomplete item
  3  no differences and nothing for the owner, but something could not be evaluated (recovered trials, stopped launches, errored rows the store cannot derive, calls with no
     result line, a sets entry no launch can verify, a missing launch number, a run with no
     launch); each is listed
     as an `incomplete:` line and under `incomplete` in --json
  0  none of these: everything the script recomputes compares clean: each trial's calls, fates, refusals,
     outcome, end, errored row, cost, models, declared count, tier and index, its condition and sets entry, and
     the run's record or report. The members it does not recompute are listed under `not measurable` (events,
     upstream, claude_code_version, system_prompt, plan_model, check_id: not recomputed)

Compare a store in place, or copy it with its file times preserved (cp -p): a failed or stopped
launch is dated by its launch file's time, so a copy that resets the times gives a false difference
or error.

--store, --sets, --ledger and --run are required, except in the three other modes, whose
exit status is 0 clean, 1 a difference or mismatch, 2 an error or refused input, 3 not
evaluated, never 0:
  --check-sets --sets FILE --plan FILE
  --build-check --store DIR --ledger FILE --run NAME
  --charged-total --store DIR --ledger FILE
"""


def build_parser():
    parser = argparse.ArgumentParser(description=DESCRIPTION, epilog=EPILOG, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--store", help="the trial store's namespace directory")
    parser.add_argument("--sets", help="the private sets file: JSON keyed by condition digest, each value the prompt's name, text, declared count, acceptable, forbidden and forwarded sets")
    parser.add_argument("--json", action="store_true", help="machine-readable output")
    parser.add_argument("--public-summary", action="store_true",
                        help="print only whole-run figures safe to publish: no tool names, prompts, arguments, results or paths")
    parser.add_argument("--ledger", help="the private run ledger: JSON with the fixed build and the runs in the order they ran, each with its kind, first launch, start time and the path of its stored record or report")
    parser.add_argument("--run", help="the name of the ledger run to compare: its launches are those from its first launch up to the next run's first launch (a recovery pass: the ones it recovered, by the recovered flag and the observation's ended, from the pass's started up to the next listed run's started)")
    parser.add_argument("--plan", help="with --check-sets: a plan-only run's JSON, the stated plan")
    parser.add_argument("--check-sets", action="store_true",
                        help="check that the sets file reproduces the condition digests the stated plan (--plan) states; exit 3 when a plan prompt states none or the plan lists no prompt")
    parser.add_argument("--build-check", action="store_true",
                        help="check that each trial of --run has the ledger's pql_build (or a fix build), subject digest and Claude Code digest")
    parser.add_argument("--charged-total", action="store_true",
                        help="check that the store's charges (observations, stopped and failed launches) equal the ledger's runs' spent")
    return parser


MODE_OPTIONS = {"check_sets": ("sets", "plan"), "build_check": ("store", "ledger", "run"), "charged_total": ("store", "ledger"), None: ("store", "sets", "ledger", "run")}
MODE_RUNNERS = {"check_sets": check_sets, "build_check": build_check, "charged_total": charged_total}


def main(argv=None):
    parser = build_parser()
    args = parser.parse_args(argv)
    modes = [mode for mode in MODE_RUNNERS if getattr(args, mode)]
    if len(modes) > 1:
        parser.error("--check-sets, --build-check and --charged-total are separate modes: give one")
    mode = modes[0] if modes else None
    missing = ["--" + name for name in MODE_OPTIONS[mode] if getattr(args, name) is None]
    if missing:
        parser.error("the following arguments are required: %s" % ", ".join(missing))
    try:
        if mode is not None:
            text, code = MODE_RUNNERS[mode](args)
            sys.stdout.write(text)
            return code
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
        # Only the type and the script line: an exception's message can quote the data it failed on.
        frame = error.__traceback__
        while frame is not None and frame.tb_next is not None:
            frame = frame.tb_next
        sys.stderr.write("error: unexpected %s at line %s of the script\n" % (type(error).__name__, frame.tb_lineno if frame is not None else "unknown"))
        return 2
    sys.stdout.write(text)
    return code


if __name__ == "__main__":
    sys.exit(main())
