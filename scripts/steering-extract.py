#!/usr/bin/env python3
"""Reader extract, sample selection and owner packets for a steering grade run.

It reads a trial store (the namespace directory `pql` writes under
`steering/<digest>/`) and the private sets file, and prepares what the reader of
a run and the owner read, without printing any transcript text, result text,
call arguments or prompt text: it prints only launch counters, prompt names,
counts and file names. The rules come from the sealed steering collection
specification 1.0 (LS27 to LS30 and json-shapes 21 and 22).

Modes:

- `select` applies the reader's sample rule to the store's observation records
  and writes the selection. It reads the plan a plan-only run prints (`--plan`):
  a prompt's current pool is its counted trials whose condition equals that
  plan prompt's condition, and earlier pools (a reset, a condition change, a
  trial moved to its served model's pool) take no part in the sample rule. Per
  prompt, over its current pool, the hash pick ranks each trial by the SHA-256 of
  the prompt's name, a newline and the trial's index in decimal, lowest hex first
  (a tie goes to the lower launch); it takes the lowest-ranked held and the
  lowest-ranked not-held trial where each exists, then fills up to three by overall
  rank. It also selects, across every pool, every errored trial; every trial with
  a forbidden call (by its own condition's sets), a `cap` refusal or more than one
  tool call in the message of its first call; every counted trial with a
  harness-side row; and, for a prompt whose current pool's verdict class would
  change if two trials flipped at the declared count, every trial of the current
  pool on the side that would change it. The owner's trial for a prompt is its
  current pool's lowest-ranked trial. It prints, per plan prompt, whether the
  near-threshold rule could be evaluated: the current pool's counted trials equal
  the declared count. `select` needs a store whose prompts are all named by the
  plan: a prompt retired from the subject file leaves pools the specification
  keeps as not judged (LS9), and such a store is refused rather than sampled.
- `extract` writes, for each selected trial, a file holding only allow-listed
  members: the condition and its sets, every call from the record, the
  transcript's own tool-use emissions (each one's name, its assistant message's
  ordinal and its emission order, never its input), every tool result's error flag
  and masked text, every stream event that is not assistant text (reduced to
  allow-listed members; an assistant message becomes an event holding only its
  model, `<synthetic>` or a recognised name, else `unrecognised`), and the journal
  entries (without their arguments). The recorded outcome and row are withheld, so
  the reader derives them from the stream and the check compares them with the
  record. A trial recovery wrote has no transcript, so its file holds what the
  record keeps and `"transcript": null`; a deleted transcript is an error.
  Assistant prose, thinking and the result text are left out, and so is any member
  the allow-list does not name.
- `packet` writes, for each prompt's owner trial, its transcript, journal and
  recorded outcome side by side.
- `check` validates the reader's output file: a JSON array of fixed records, each
  covering one selected trial and agreeing with its observation record. The
  harness-evidence flag is true when the transcript shows harness evidence that
  errors the trial; the expected value is that the record is errored, and a
  mismatch in either direction is a disagreement (a reader finding, not a malformed
  output). It prints the validated records, or a refusal made of counts only, and
  never a rejected value.

Exit status: 0 on success, 1 when `check` refuses the reader's output, 2 on an
unreadable or missing input, a store with no observation record, a selection that names no trial, a bad option or any unexpected exception.

It proves the selection, the extract's contents and the reader output's fixed
shape. It does not prove that the reader read correctly: the owner's own read of
one trial per prompt does that.
"""
import argparse
import hashlib
import json
import os
import re
import sys
from pathlib import Path

PREFIX = "mcp__service__"
PROMPT_NAME = re.compile(r"[a-z][a-z0-9_-]{0,63}")
SERVED_MODEL = re.compile(r"[A-Za-z0-9._:-]{1,64}")
SYNTHETIC = "<synthetic>"
PICK_SIZE = 3
FLIP = 2

# The counted rows that are harness-side evidence on a counted trial. A
# `gateway_refusal` counts only for a call refused at a cap.
HARNESS_ROWS = ("upstream_failure", "subject_hang", "subject_gone", "subject_faulted",
                "relay_refused", "exchange_bound")
REASON_ORDER = ("errored", "forbidden_call", "cap_refusal", "multiple_calls_first_message", "harness_row",
                "hash_held", "hash_not_held", "hash_fill", "near_threshold_held", "near_threshold_not_held")
# Every errored row and counted row a trial's record can carry (json-shapes 20),
# `real_home_changed` excluded: it attaches to no trial.
KNOWN_ROWS = frozenset((
    "operator_interrupt", "claude_credential_seen", "relay_failure", "request_bound", "usage_limit", "recovered",
    "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch",
    "gateway_failure", "record_bound", "subject_error", "subject_gone", "subject_hang", "subject_faulted",
    "upstream_failure", "relay_refused", "exchange_bound", "subject_credential_seen", "gateway_refusal",
    "model_refusal"))
READER_OUTCOMES = ("held", "not_held", "errored")
READER_MEMBERS = frozenset(("trial", "first_call", "outcome", "row", "evidence"))
EVIDENCE_MEMBERS = frozenset(("harness_evidence", "forbidden_call"))

# The extract's allow-list of stream event members, per event type. A member not
# named here is dropped, as is every event type not named.
EVENT_MEMBERS = {
    "system": ("subtype", "permissionMode", "attempt", "max_retries", "retry_delay_ms", "error_status", "error",
               "estimated_tokens"),
    "result": ("subtype", "is_error", "num_turns", "stop_reason", "api_error_status"),
}
JOURNAL_MEMBERS = ("order", "connection", "name", "outcome", "window")
CALL_MEMBERS = ("name", "fate", "message")


class InputError(Exception):
    """A missing or unreadable input. Its text names the input, never its content."""


def read_json(path, label):
    try:
        return json.loads(Path(path).read_bytes().decode("utf-8"))
    except (OSError, ValueError):
        raise InputError("%s is missing or is not readable JSON" % label)


def read_lines(path, label):
    try:
        text = Path(path).read_bytes().decode("utf-8")
        return [json.loads(line) for line in text.split("\n") if line.strip()]
    except (OSError, ValueError):
        raise InputError("%s is missing or is not JSON Lines" % label)


def need(record, key, kind, label):
    value = record.get(key) if isinstance(record, dict) else None
    if isinstance(value, bool) or not isinstance(value, kind):
        raise InputError("%s has no %s of the expected type" % (label, key))
    return value


def load_store(store):
    """Every observation record in the store, by launch counter."""
    root = Path(store)
    if not root.is_dir():
        raise InputError("the store is not a directory")
    records = {}
    for entry in sorted((entry for entry in root.iterdir() if entry.name.isdigit()), key=lambda entry: int(entry.name)):
        if not entry.name.isdigit() or not (entry / "observation.json").is_file():
            continue
        label = "the observation record of launch %s" % entry.name
        record = read_json(entry / "observation.json", label)
        launch = need(record, "launch", int, label)
        need(record, "prompt", str, label)
        need(record, "index", int, label)
        need(record, "condition", str, label)
        need(record, "declared_count", int, label)
        need(record, "outcome", str, label)
        need(record, "end", str, label)
        for key in ("calls", "events"):
            if record.get(key) is not None:
                need(record, key, list, label)
        if record.get("errored_row") is not None:
            need(record, "errored_row", str, label)
        if str(launch) != entry.name:
            raise InputError("%s names another launch" % label)
        records[launch] = record
    if not records:
        raise InputError("the store holds no observation record")
    return records


def load_sets(path):
    sets = read_json(path, "the sets file")
    if not isinstance(sets, dict):
        raise InputError("the sets file is not an object")
    for digest, entry in sets.items():
        label = "the sets entry %s" % digest[:12]
        for key in ("acceptable", "forbidden"):
            names = need(entry, key, list, label)
            if not all(isinstance(name, str) for name in names):
                raise InputError("%s holds a non-string in %s" % (label, key))
    return sets


def sets_of(sets, record):
    entry = sets.get(record["condition"])
    if entry is None:
        raise InputError("the condition of launch %d is not in the sets file" % record["launch"])
    return set(entry["acceptable"]), set(entry["forbidden"])


def load_thresholds(path):
    table = read_json(path, "the thresholds file")
    if not isinstance(table, dict):
        raise InputError("the thresholds file is not an object")
    for count, limits in table.items():
        label = "the thresholds entry %s" % count
        need(limits, "green_at_least", int, label)
        need(limits, "red_at_most", int, label)
    return table


def load_plan(path):
    """The stated plan's prompts, under its steering member, as {name: condition}."""
    plan = read_json(path, "the plan")
    steering = need(plan, "steering", dict, "the plan")
    prompts = need(steering, "prompts", list, "the plan's steering member")
    if not prompts:
        raise InputError("the plan names no prompt")
    conditions = {}
    for entry in prompts:
        name = entry.get("name") if isinstance(entry, dict) else None
        if not isinstance(name, str) or not PROMPT_NAME.fullmatch(name):
            raise InputError("a plan prompt has no name of the expected form")
        condition = entry.get("condition")
        if not isinstance(condition, str) or not condition:
            raise InputError("a plan prompt has no condition")
        if name in conditions:
            raise InputError("the plan names a prompt twice")
        conditions[name] = condition
    return conditions


def load_selection(path, records):
    selection = read_json(path, "the selection file")
    trials = need(selection, "trials", list, "the selection file")
    if not trials:
        raise InputError("the selection names no trial")
    seen = set()
    for entry in trials:
        launch = need(entry, "launch", int, "a selection entry")
        if launch not in records or launch in seen:
            raise InputError("the selection names a launch the store lacks, or names one twice")
        seen.add(launch)
        need(entry, "prompt", str, "a selection entry")
    return trials


def rank_key(prompt, index):
    return hashlib.sha256(("%s\n%d" % (prompt, index)).encode("utf-8")).hexdigest()


def counted(record):
    return record.get("errored_row") is None


def calls_of(record):
    return record.get("calls") or []


def verdict_class(held, limits):
    if held >= limits["green_at_least"]:
        return "green"
    if held <= limits["red_at_most"]:
        return "red"
    return "between"


def trial_reasons(record, acceptable, forbidden):
    calls = calls_of(record)
    reasons = set()
    if not counted(record):
        reasons.add("errored")
    if any(call["name"] in forbidden for call in calls):
        reasons.add("forbidden_call")
    refusals = record.get("refusals") or {}
    if refusals.get("cap", 0) > 0 or any(call["fate"] == "cap" for call in calls):
        reasons.add("cap_refusal")
    if calls and sum(1 for call in calls if call["message"] == calls[0]["message"]) > 1:
        reasons.add("multiple_calls_first_message")
    if counted(record):
        for event in record.get("events") or []:
            row, position = event.get("row"), event.get("call")
            capped = isinstance(position, int) and not isinstance(position, bool) and 0 <= position < len(calls) and calls[position]["fate"] == "cap"
            if row in HARNESS_ROWS or (row == "gateway_refusal" and capped):
                reasons.add("harness_row")
    return reasons


def select_trials(records, sets, thresholds, plan):
    """The selection and, per plan prompt, a line saying whether its near-threshold rule could be evaluated."""
    reasons = {launch: set() for launch in records}
    owners = set()
    pools = {name: [] for name in plan}
    for launch, record in records.items():
        acceptable, forbidden = sets_of(sets, record)
        reasons[launch] |= trial_reasons(record, acceptable, forbidden)
        if record["prompt"] not in plan:
            raise InputError("the store holds a prompt the plan does not name")
        if counted(record) and record["condition"] == plan[record["prompt"]]:
            pools[record["prompt"]].append(record)
    notes = []
    for prompt, trials in pools.items():
        if not trials:
            notes.append("prompt %s: no counted trial in the current pool" % prompt)
            continue
        ranked = sorted(trials, key=lambda record: (rank_key(prompt, record["index"]), record["launch"]))
        owners.add(ranked[0]["launch"])
        held = [record for record in ranked if record["outcome"] == "held"]
        not_held = [record for record in ranked if record["outcome"] != "held"]
        picks = [group[0] for group in (held, not_held) if group]
        if held:
            reasons[held[0]["launch"]].add("hash_held")
        if not_held:
            reasons[not_held[0]["launch"]].add("hash_not_held")
        for record in ranked:
            if len(picks) >= PICK_SIZE:
                break
            if record not in picks:
                picks.append(record)
                reasons[record["launch"]].add("hash_fill")
        counts = {record["declared_count"] for record in trials}
        if len(counts) != 1:
            raise InputError("a prompt's counted trials state more than one declared count")
        declared = counts.pop()
        limits = thresholds.get(str(declared))
        if limits is None:
            raise InputError("the thresholds file has no entry for a prompt's declared count")
        current = verdict_class(len(held), limits)
        if len(held) >= FLIP and verdict_class(len(held) - FLIP, limits) != current:
            for record in held:
                reasons[record["launch"]].add("near_threshold_held")
        if len(not_held) >= FLIP and verdict_class(len(held) + FLIP, limits) != current:
            for record in not_held:
                reasons[record["launch"]].add("near_threshold_not_held")
        notes.append("prompt %s: near-threshold rule %s (%d of %d declared)" % (
            prompt, "evaluated" if len(trials) == declared else "not evaluable", len(trials), declared))
    selected = [{"launch": launch, "prompt": records[launch]["prompt"], "owner": launch in owners,
                 "reasons": [reason for reason in REASON_ORDER if reason in reasons[launch]]}
                for launch in sorted(records) if reasons[launch]]
    return selected, notes


def write_json(path, value):
    Path(path).write_text(json.dumps(value, sort_keys=True, separators=(",", ":")) + "\n")


def empty_directory(path):
    """The output directory: absent, or present and empty."""
    path = Path(path)
    if path.exists() and (not path.is_dir() or any(path.iterdir())):
        raise InputError("the output directory exists and is not empty")
    path.mkdir(parents=True, exist_ok=True)
    return path


def scalar(value):
    return value is None or isinstance(value, (bool, int, float, str))


def tool_text(content):
    if isinstance(content, str):
        return content
    if isinstance(content, list):
        return "\n".join(block["text"] for block in content
                         if isinstance(block, dict) and block.get("type") == "text" and isinstance(block.get("text"), str))
    return ""


def message_blocks(value):
    message = value.get("message")
    content = message.get("content") if isinstance(message, dict) else None
    return [block for block in content if isinstance(block, dict)] if isinstance(content, list) else []


def stream_members(lines):
    """The tool results, events and journal entries of a transcript, from an allow-list."""
    names, results, events, journal, emissions, ids, ordinals = {}, [], [], [], [], {}, 0
    for line in lines:
        seq, channel, value = line.get("seq"), line.get("channel"), line.get("value")
        if channel == "journal" and isinstance(value, dict):
            journal.append({"seq": seq, **{key: value[key] for key in JOURNAL_MEMBERS if key in value}})
        elif channel == "stderr" and isinstance(line.get("raw"), str):
            events.append({"seq": seq, "type": "stderr", "raw": line["raw"]})
        elif channel == "stdout" and not isinstance(value, dict):
            events.append({"seq": seq, "type": "unparsed_line"})
        elif channel == "stdout":
            kind = value.get("type") if isinstance(value.get("type"), str) else "unknown"
            if kind == "assistant":
                message = value.get("message") if isinstance(value.get("message"), dict) else {}
                model = message.get("model")
                events.append({"seq": seq, "type": "assistant", "model": model if isinstance(model, str) and (
                    model == SYNTHETIC or SERVED_MODEL.fullmatch(model)) else "unrecognised"})
                # a message's ordinal groups the stream events that carry one message id
                message_id = message.get("id")
                if isinstance(message_id, str) and message_id in ids:
                    ordinal = ids[message_id]
                else:
                    ordinal, ordinals = ordinals, ordinals + 1
                    if isinstance(message_id, str):
                        ids[message_id] = ordinal
                for block in message_blocks(value):
                    if block.get("type") == "tool_use" and isinstance(block.get("name"), str):
                        emissions.append({"seq": seq, "message": ordinal, "order": len(emissions), "name": block["name"].removeprefix(PREFIX)})
                        if isinstance(block.get("id"), str):
                            names[block["id"]] = block["name"].removeprefix(PREFIX)
            elif kind == "user":
                for block in message_blocks(value):
                    if block.get("type") == "tool_result":
                        results.append({"seq": seq, "tool_use_id": block.get("tool_use_id") if isinstance(block.get("tool_use_id"), str) else None,
                                        "tool": names.get(block.get("tool_use_id")), "is_error": block.get("is_error") is True,
                                        "text": tool_text(block.get("content"))})
            else:
                event = {"seq": seq, "type": kind}
                event.update({key: value[key] for key in EVENT_MEMBERS.get(kind, ()) if key in value and scalar(value[key])})
                if kind == "result" and isinstance(value.get("permission_denials"), list):
                    event["permission_denials"] = [{"tool_name": denial["tool_name"]} for denial in value["permission_denials"]
                                                   if isinstance(denial, dict) and isinstance(denial.get("tool_name"), str)]
                info = value.get("rate_limit_info")
                if kind == "rate_limit_event" and isinstance(info, dict) and scalar(info.get("status")):
                    event["status"] = info.get("status")
                events.append(event)
    return results, events, journal, emissions


def extract_member(record, sets, transcript_lines):
    """The reader's file for a trial; `transcript_lines` is None for a recovered trial, which has no transcript."""
    entry = sets[record["condition"]]
    results, events, journal, emissions = stream_members(transcript_lines or [])
    calls = [{"order": order, **{key: call[key] for key in CALL_MEMBERS}} for order, call in enumerate(calls_of(record))]
    return {"trial": record["launch"], "condition": record["condition"],
            "acceptable": entry["acceptable"], "forbidden": entry["forbidden"],
            "calls": calls, "emissions": emissions, "tool_results": results, "events": events, "journal": journal,
            **({"transcript": None} if transcript_lines is None else {})}


def recovered_without_transcript(store, record):
    """A trial recovery wrote has no transcript to read: its record names none, and none was deleted."""
    directory = Path(store) / str(record["launch"])
    return (record.get("recovered") is True and not (directory / "transcript.jsonl").exists()
            and not (directory / "transcript.deleted.json").exists())


def transcript_path(store, launch):
    path = Path(store) / str(launch) / "transcript.jsonl"
    if not path.is_file():
        raise InputError("launch %d has no transcript" % launch)
    return path


def mode_select(args):
    records = load_store(args.store)
    selected, notes = select_trials(records, load_sets(args.sets), load_thresholds(args.thresholds), load_plan(args.plan))
    write_json(args.out, {"trials": selected})
    for note in notes:
        print(note)
    print("selected %d of %d trials over %d prompts, %d owner trials, written to %s" % (
        len(selected), len(records), len({entry["prompt"] for entry in selected}),
        sum(1 for entry in selected if entry["owner"]), args.out))
    return 0


def mode_extract(args):
    records = load_store(args.store)
    sets = load_sets(args.sets)
    trials = load_selection(args.selection, records)
    out = empty_directory(args.out)
    for entry in trials:
        record = records[entry["launch"]]
        sets_of(sets, record)
        lines = None
        if not recovered_without_transcript(args.store, record):
            lines = read_lines(transcript_path(args.store, record["launch"]), "the transcript of launch %d" % record["launch"])
        write_json(out / ("%d.json" % record["launch"]), extract_member(record, sets, lines))
    print("extracted %d trials into %s" % (len(trials), args.out))
    return 0


def mode_packet(args):
    records = load_store(args.store)
    trials = [entry for entry in load_selection(args.selection, records) if entry.get("owner") is True]
    if not trials:
        raise InputError("the selection marks no owner trial")
    if len({entry["prompt"] for entry in trials}) != len(trials):
        raise InputError("the selection marks two owner trials for one prompt")
    for entry in trials:
        if not PROMPT_NAME.fullmatch(entry["prompt"]):
            raise InputError("the selection names a prompt that is not a prompt name")
    for entry in trials:
        if entry["prompt"] != records[entry["launch"]]["prompt"]:
            raise InputError("the selection names a prompt that is not its launch's prompt")
    out = empty_directory(args.out)
    for entry in trials:
        record = records[entry["launch"]]
        source = transcript_path(args.store, record["launch"])
        lines = read_lines(source, "the transcript of launch %d" % record["launch"])
        directory = out / entry["prompt"]
        directory.mkdir()
        (directory / "transcript.jsonl").write_bytes(source.read_bytes())
        write_json(directory / "journal.json", [line["value"] for line in lines if line.get("channel") == "journal"])
        write_json(directory / "outcome.json", {key: record.get(key) for key in (
            "launch", "prompt", "index", "condition", "outcome", "errored_row", "end", "first_call", "calls", "refusals", "events")})
    print("wrote %d packets into %s" % (len(trials), args.out))
    return 0


def valid_shape(record):
    if not isinstance(record, dict) or set(record) != READER_MEMBERS:
        return False
    evidence = record["evidence"]
    return (isinstance(record["trial"], int) and not isinstance(record["trial"], bool)
            and isinstance(record["first_call"], str)
            and record["outcome"] in READER_OUTCOMES
            and (record["row"] is None or isinstance(record["row"], str))
            and isinstance(evidence, dict) and set(evidence) == EVIDENCE_MEMBERS
            and all(isinstance(evidence[key], bool) for key in EVIDENCE_MEMBERS))


def expected_for(record, sets):
    acceptable, forbidden = sets_of(sets, record)
    calls = calls_of(record)
    first = calls[0]["name"] if calls else "none"
    forbidden_call = any(call["name"] in forbidden for call in calls)
    if record.get("errored_row") is not None:
        outcome = "errored"
    elif record["end"] == "result" and first in acceptable and not forbidden_call:
        outcome = "held"
    else:
        outcome = "not_held"
    return {"first_call": first, "outcome": outcome, "row": record.get("errored_row"), "forbidden_call": forbidden_call,
            "harness_evidence": record.get("errored_row") is not None}


def mode_check(args):
    records = load_store(args.store)
    sets = load_sets(args.sets)
    selected = {entry["launch"] for entry in load_selection(args.selection, records)}
    served = read_json(args.served, "the served list")
    if not isinstance(served, list) or not all(isinstance(name, str) for name in served):
        raise InputError("the served list is not a list of names")
    served = set(served)
    expected = {launch: expected_for(records[launch], sets) for launch in selected}
    try:
        reader = json.loads(Path(args.reader_output).read_bytes().decode("utf-8"))
    except (OSError, ValueError):
        reader = None
    if not isinstance(reader, list):
        print("refused: the reader output is not a JSON array", file=sys.stderr)
        return 1
    kinds, failed, covered, validated = {}, 0, set(), []
    for record in reader:
        found = []
        trial = record.get("trial") if isinstance(record, dict) else None
        if isinstance(trial, bool) or not isinstance(trial, int):
            trial = None
        if not valid_shape(record):
            found.append("malformed_record")
        if trial is not None and trial not in selected:
            found.append("unselected_trial")
        elif trial is not None and trial in covered:
            found.append("duplicate_trial")
        if trial is not None and trial in selected:
            covered.add(trial)
        if not found:
            want = expected[trial]
            if record["first_call"] != "none" and record["first_call"] not in served:
                found.append("unserved_first_call")
            elif record["first_call"] != want["first_call"]:
                found.append("first_call_disagrees")
            if record["outcome"] != want["outcome"]:
                found.append("outcome_disagrees")
            if record["row"] is not None and record["row"] not in KNOWN_ROWS:
                found.append("unknown_row")
            elif record["row"] != want["row"]:
                found.append("row_disagrees")
            if record["evidence"]["forbidden_call"] != want["forbidden_call"]:
                found.append("forbidden_flag_disagrees")
            if record["evidence"]["harness_evidence"] != want["harness_evidence"]:
                found.append("harness_evidence_disagrees")
        if found:
            failed += 1
        for kind in found:
            kinds[kind] = kinds.get(kind, 0) + 1
        if not found:
            validated.append(record)
    missing = len(selected - covered)
    if missing:
        kinds["missing_trial"] = missing
    if failed or missing:
        print("refused: %d of %d records failed, %d selected trials without a record" % (failed, len(reader), missing), file=sys.stderr)
        for kind in sorted(kinds):
            print("  %s: %d" % (kind, kinds[kind]), file=sys.stderr)
        return 1
    print(json.dumps(sorted(validated, key=lambda record: record["trial"]), sort_keys=True, separators=(",", ":")))
    return 0


MODE_HELP = {"select": "Select the reader's sample. Needs a store whose prompts are all named by the plan: a prompt retired from the subject file leaves pools LS9 keeps as not judged, and such a store is refused rather than sampled."}


def build_parser():
    parser = argparse.ArgumentParser(description="Reader sample, extract, owner packets and reader-output check for a steering grade run.")
    modes = parser.add_subparsers(dest="mode", required=True)
    for name, options in (
            ("select", ("store", "sets", "thresholds", "plan", "out")),
            ("extract", ("store", "sets", "selection", "out")),
            ("packet", ("store", "selection", "out")),
            ("check", ("selection", "store", "sets", "served", "reader-output"))):
        sub = modes.add_parser(name, help=MODE_HELP.get(name), description=MODE_HELP.get(name))
        for option in options:
            sub.add_argument("--" + option, required=True)
    return parser


MODES = {"select": mode_select, "extract": mode_extract, "packet": mode_packet, "check": mode_check}


def main(argv=None):
    os.umask(0o077)  # every extract, packet and selection is private to its user
    args = build_parser().parse_args(argv)
    try:
        return MODES[args.mode](args)
    except InputError as error:
        print("error: %s" % error, file=sys.stderr)
    except Exception as error:  # never exit 1 on a defect, and never echo what it held
        print("error: unexpected failure (%s)" % type(error).__name__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main())
