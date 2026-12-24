"""Independent QL26 stated-plan builder and canonical digest mirror."""
import argparse
from decimal import Decimal, localcontext, ROUND_CEILING
import hashlib
import importlib.util
import json
from pathlib import Path
import sys

import jsonschema
from referencing import Registry, Resource

ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / (Path(__file__).with_name('kitpath.txt').read_text().strip())
_spec = importlib.util.spec_from_file_location("collection_ids", Path(__file__).with_name("collection_ids.py"))
ids = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ids)
_required_spec = importlib.util.spec_from_file_location("live_required", Path(__file__).with_name("live_required.py"))
required = importlib.util.module_from_spec(_required_spec)
_required_spec.loader.exec_module(required)


def validate(document):
    schemas = [json.loads(p.read_text()) for p in (KIT / "schema").glob("*.json")]
    registry = Registry().with_resources((s["$id"], Resource.from_contents(s)) for s in schemas)
    schema = json.loads((KIT / "schema/stated-plan.schema.json").read_text())
    jsonschema.Draft202012Validator(schema, registry=registry).validate(document)
    return document


def digest(document):
    """Hash every field, including the nonce; refuse schema-invalid documents."""
    validate(document)
    return hashlib.sha256(ids.canon(document).encode("utf-8")).hexdigest()


def gather(node, key):
    if isinstance(node, dict):
        return [v for k, v in node.items() if k == key] + [v for child in node.values() for v in gather(child, key)]
    if isinstance(node, list):
        return [v for child in node for v in gather(child, key)]
    return []


def decimal_text(value):
    return format(value, "f").rstrip("0").rstrip(".") if "." in format(value, "f") else format(value, "f")


def build(subject_file, *, request, scope, nonce, binary, relay, mcp_executable=None, record_to=None, assets_directory=None, agent=None, agent_script=None, steering_cap=None, reported_costs=()):
    """Build from the subject and the actual copied artifacts supplied by the caller.

    Paths declared by the subject are resolved against assets_directory when supplied,
    otherwise its directory. No process
    is started, and no credential environment value is needed to state a plan.
    """
    with localcontext() as context:
        context.prec = 256
        scope = [name for name in ("conformance", "destructive", "steering") if name in scope]
        document = _build(Path(subject_file), request, scope, nonce, binary, relay, mcp_executable, record_to, assets_directory)
        if "steering" in scope:
            subject = ids.load(Path(subject_file))
            document["steering"] = steering_block(subject["steering"], subject["live"]["mcp"], agent, Path(agent_script).read_bytes(), steering_cap, reported_costs)
        return validate(document)


def _build(path, request, scope, nonce, binary, relay, mcp_executable, record_to, assets_directory):
    directory = Path(assets_directory) if assets_directory is not None else path.parent
    subject = ids.load(path)
    live = subject["live"]
    commands = live["commands"]
    mcp = live["mcp"] if isinstance(live["mcp"], dict) and "placeholder" not in live["mcp"] else None
    tools = mcp["tools"] if mcp else []
    sync = live["sync"] if isinstance(live["sync"], dict) and "placeholder" not in live["sync"] else None
    budget = mcp["output_budget"] if mcp and isinstance(mcp["output_budget"], dict) and "placeholder" not in mcp["output_budget"] else None
    offline = {tuple(c["words"]): c for c in subject["commands"]}
    entries = {("command", tuple(c["words"])): c for c in commands}
    entries.update({("tool", t["name"]): t for t in tools})

    destructive_scope = "destructive" in scope

    def command_key(words):
        best = max((w for w in offline if list(w) == words[:len(w)]), key=len, default=None)
        return ('command', best)

    def generated_key(entry, args=None):
        return command_key(entry['words'] + (entry['live_args'] if args is None else args))

    def excluded(key):
        return entries.get(key, {}).get('must_not_run') is not None

    def runs(key):
        entry = entries[key]
        old = offline.get(key[1]) if key[0] == "command" else None
        # QL67 and QL12: an entry that must not run, and a destructive tool outside its scope,
        # run nothing, whatever else the entry declares.
        if entry.get("must_not_run") or (entry.get("destructive") is True and not destructive_scope):
            return False
        return (entry.get("calls") is not None and not gather(entry, "placeholder") and entry["remote_safe"] is not False
                and (old is None or (not gather(old.get("class"), "placeholder") and not gather(old.get("writes"), "placeholder")
                     and (old["class"] != "destructive" or "destructive" in scope))))

    def target(step):
        call = step.get("call", {"words": step.get("words")})
        if "tool" in call:
            return ("tool", call["tool"])
        words = call["words"]
        best = max((tuple(c["words"]) for c in commands if c["words"] == words[:len(c["words"]) ]), key=len, default=None)
        return ("command", best)

    runbooks = [r for r in subject.get("runbooks", []) if any(m["runbook"] == r["name"] and "live" in m["modes"] for m in live["modes"])]
    runbooks += [r for r in live["runbooks"] if "live" in r["modes"]]
    runbooks = [r for r in runbooks if all(entries.get(target(s), {}).get("remote_safe") is not False and
                (target(s)[0] != "command" or offline.get(target(s)[1], {}).get("class") != "destructive" or "destructive" in scope) and
                (entries.get(target(s), {}).get("destructive") is not True or destructive_scope) for s in r["steps"])]

    owned = set()
    retained = []
    for book in runbooks:
        # QL15: the steps from a repeat of a run-once writer on leave; the steps before it stay.
        kept, once = [], set()
        for step in book['steps']:
            key = target(step)
            if entries.get(key, {}).get('remote_safe') == 'once':
                if key in owned or key in once:
                    break
                once.add(key)
            kept.append(step)
        # QL67 reads only the prefix QL15 retained, and removed books own no writer.
        if any(excluded(target(step)) for step in kept):
            continue
        owned.update(once)
        retained.append(dict(book, steps=kept))
    runbooks = retained

    sync_entry = entries.get(('command', tuple(sync['command']))) if sync else None
    sync_old = offline.get(tuple(sync['command']), {}) if sync else {}
    sync_shared = bool(sync_entry and sync_entry['remote_safe'] == 'once' and (
        ('command', tuple(sync['command'])) in owned or not sync_entry['words']
        or sync_old.get('class') == 'safe' and (sync_old.get('byte_bound') is not None
            or sync_old.get('exit_codes') is not None or sync_entry['local_writes'] is False)
        or sync_entry.get('calls') is not None))

    # QL11's canary entropy threshold, independent of the real environment.
    import math
    bits = {"alnum": math.log2(62), "alnum-lower": math.log2(36), "hex-lower": 4, "hex-upper": 4,
            "base64url": 6, "base64": 6, "printable": 6, "digits": math.log2(10)}
    def strong(c):
        form = c["form"]
        if not isinstance(form, dict) or "placeholder" in form:
            return False
        length = form["length"]
        return ((length["min"] if isinstance(length, dict) else length) - len(form["prefix"])) * bits[form["alphabet"]] >= 64
    arm = all(strong(c) for c in live["credentials"] if c["secret"])
    basic = any(c["part_of"] is not None and c["location"] == {"header": "Authorization", "scheme": "Basic"} for c in live["credentials"])
    counts = {}
    first = True
    for c in sorted(commands, key=lambda c: c["words"] != []):
        key = ("command", tuple(c["words"]))
        row = dict(invocations=0, remote_write_runs=0, bad_key_calls=0, forwarded_retries=0, forced_budget_calls=0)
        counts[key] = row
        if not runs(key):
            continue
        old = offline.get(key[1])
        generated = not excluded(generated_key(c))
        safe = old is not None and old["class"] == "safe"
        n = int(c["words"] == [])
        n += int(safe and old["byte_bound"] is not None) + int(safe and old["exit_codes"] is not None)
        n += int(safe and c["local_writes"] is False)
        if c["remote_effect"] == "none":
            n += 2 + int(c["prints_source"])
        n += 2 + int(sync is not None and not sync_shared and c["words"] == sync["command"])
        n = n if generated else 0
        n += sum(target(s) == key for r in runbooks for s in r["steps"])
        row["forwarded_retries"] = 2 if generated else 0
        if generated and c["needs_credential"] and arm and (first or not basic):
            row["bad_key_calls"] = 1
            first = False
        if c["remote_effect"] == "writes" and c["remote_safe"] == "once":
            earlier = bool(c['words'] == [] or safe and (old['byte_bound'] is not None
                           or old['exit_codes'] is not None or c['local_writes'] is False))
            row["forwarded_retries"] = int(generated and key not in owned and not earlier)
            n = int(n > 0)
        row["invocations"] = n
        row["remote_write_runs"] = n if c["remote_effect"] == "writes" else 0
    for t in tools:
        key = ("tool", t["name"])
        row = dict(invocations=0, remote_write_runs=0, bad_key_calls=0, forwarded_retries=0, forced_budget_calls=0)
        counts[key] = row
        if not runs(key):
            continue
        n = 1 + (2 if t["remote_effect"] == "none" and t["invalid_arguments"] is not None else 0)
        n += sum(target(s) == key for r in runbooks for s in r["steps"])
        if t["remote_effect"] == "writes" and t["remote_safe"] == "once":
            n = 1
        row["invocations"] = n
        row["remote_write_runs"] = n if t["remote_effect"] == "writes" else 0
        row["forced_budget_calls"] = 3 * t["calls"]["max"] if budget and budget["tool"] == t["name"] else 0
    invocations = []
    for key, entry in entries.items():
        row = dict(counts[key])
        row.update(target={"words": list(key[1])} if key[0] == "command" else {"tool": key[1]},
                   max_calls_per_invocation=entry["calls"]["max"] if entry.get("calls") else 0,
                   calls_per_start=None if key[0] == "command" else mcp["calls_per_start"]["max"],
                   cost_per_call="0" if entry.get("must_not_run") else entry["cost_per_call"])
        row["max_calls_per_invocation"] = 0 if entry.get("must_not_run") else row["max_calls_per_invocation"]
        row["max_calls"] = row["invocations"] * row["max_calls_per_invocation"] + row["bad_key_calls"] + row["forced_budget_calls"]
        row["max_cost"] = decimal_text(Decimal(row["cost_per_call"]) * row["max_calls"])
        invocations.append(row)
    budget_runs = bool(budget) and ("tool", budget["tool"]) in entries and runs(("tool", budget["tool"]))
    starts = (1 + (3 if budget_runs else 0) + sum(any(target(s)[0] == "tool" for s in r["steps"]) for r in runbooks)) if mcp else 0
    if mcp and mcp["revision"] is None:
        starts *= 2
    start_calls = starts * (mcp["calls_per_start"]["max"] if mcp else 0)
    sync_key = generated_key(next(c for c in commands if c["words"] == sync["command"])) if sync else None
    list_key = command_key(sync["list"]["words"] + sync["list"]["store_only_args"]) if sync else None
    enums = 2 if (sync and not sync_shared and sync["enumeration"] is not None and sync_key in entries and runs(sync_key)
                  and not entries.get(list_key, {}).get("must_not_run")) else 0
    pages = enums * sync["enumeration"]["max_pages"] if enums else 0
    cost = sum((Decimal(r["max_cost"]) for r in invocations), Decimal(0))
    cost += start_calls * max((Decimal(t.get("cost_per_call", "0")) for t in tools), default=Decimal(0))
    cost += pages * (Decimal(entries[sync_key]["cost_per_call"]) if pages else Decimal(0))
    computations = gather(subject, "computation") + ([sync["seed_records"]] if sync and sync["seed_records"] else [])
    paths = {c["argv"][0] for c in computations if isinstance(c, dict) and c.get("argv") and not c["argv"][0].startswith("/")}
    files = {f for group in gather(subject, "declared_files") for f in group}
    def hashes(names):
        return [ids.file_digest(directory / p) for p in sorted(names, key=lambda p: p.encode("utf-8"))]
    notices = ["discovery_no_upstream", "stop_other_users"]
    # QL26: "when the required set holds a canary arm, placed or not". QL43 and QL49 place the arm
    # for each command that reaches the API, is declared to need the credential, and QL15 does
    # not keep from running, whatever placeholders the rest of its entry holds.
    def canary_arm(c):
        old = offline.get(tuple(c["words"]), {})
        return (c["needs_credential"] is True and c.get("calls", {}) is not None and not excluded(generated_key(c)) and c["remote_safe"] is not False
                and (old.get("class") != "destructive" or "destructive" in scope))
    if any(canary_arm(c) for c in commands):
        notices.append("canary_failed_login")
    if any(r["remote_write_runs"] for r in invocations):
        notices.append("remote_writes")
    # QL26: one object for each entry that declares `must_not_run`, commands first and then
    # tools, each in file order; and the dimensions on which QL68 places a gap check.
    exclusions = [dict(entry={"words": c["words"]}, reason=c["must_not_run"]) for c in commands if c.get("must_not_run")]
    exclusions += [dict(entry={"tool": t["name"]}, reason=t["must_not_run"]) for t in tools if t.get("must_not_run")]
    gaps = (required.build_ex(subject, "live", directory=directory, scope=[n for n in scope if n != "steering"])[1]["gaps"]
            if "conformance" in scope else [])
    plan = dict(plan_version="3", request=request, mode="live", scope=scope, origin=live["origin"], base_path=live["base_path"],
                credentials=[{"env": c["env"], "location": c["location"]} for c in live["credentials"]],
                digests=dict(subject_file=ids.file_digest(path), binary=ids.file_digest(binary), relay=ids.file_digest(relay),
                             mcp_executable=ids.file_digest(mcp_executable) if mcp_executable else None,
                             seed=ids.seed(directory / subject["seed"]) if subject["seed"] else None,
                             computations=hashes(paths), declared_files=hashes(files)), nonce=nonce,
                record_to=str(Path(record_to).resolve()) if record_to else None, invocations=invocations,
                server_starts=dict(count=starts, max_calls=start_calls), enumerations=dict(count=enums, max_pages=pages),
                totals=dict(calls=sum(r["max_calls"] for r in invocations) + start_calls + pages, cost=decimal_text(cost), unit=live["cost_unit"]),
                worst_case=dict(calls=65536, cost=decimal_text(65536 * max((Decimal(e.get("cost_per_call", "0")) for e in entries.values()), default=Decimal(0)))), notices=notices,
                exclusions=exclusions, gaps=gaps)
    if "conformance" not in scope:
        for row in plan["invocations"]:
            for field in ("invocations", "remote_write_runs", "bad_key_calls", "forwarded_retries", "forced_budget_calls", "max_calls"):
                row[field] = 0
            row["max_cost"] = "0"
        plan["server_starts"] = dict(count=0, max_calls=0)
        plan["enumerations"] = dict(count=0, max_pages=0)
        plan["totals"] = dict(calls=0, cost="0", unit=live["cost_unit"])
        plan["notices"] = ["stop_other_users"]
        plan["gaps"] = []
    return plan


def steering_block(subject, mcp, agent, script, cap, reported_costs=()):
    """LS39 through LS42 with no frozen list: each pool is new."""
    with localcontext() as context:
        context.prec = max(256, len(subject["estimate"]) + 32, sum(len(cost) for cost in reported_costs) + 32)
        model = subject["model"]
        rows = {
            "claude-sonnet-5-5": ("2", "2.5", "4", "0.1", "10"),
            "claude-opus-5-5": ("4", "5", "8", "0.2", "20"),
            "claude-haiku-5-5": ("0.5", "0.625", "1", "0.05", "2.5"),
        }
        price = dict(zip(("input", "cache_write_5m", "cache_write_1h", "cache_read", "output"), rows[model]))
        price.update(model=model, output_tokens=128000, context_tokens=1000000)
        prompts = []
        for prompt in subject["prompts"]:
            count = prompt.get("declared_count", 40)
            check = {"scheme": "pql-steering-prompt-1", "prompt": prompt["name"]}
            prompts.append(dict(name=prompt["name"], check_id=hashlib.sha256(ids.canon(check).encode()).hexdigest(),
                                condition=None, declared_count=count, scored=0, errored=0,
                                scored_remaining=count, replacement_max=count // 4 + 1))
        remaining = sum(p["scored_remaining"] for p in prompts)
        replacement = sum(p["replacement_max"] for p in prompts)
        launches = remaining + replacement
        per_trial = Decimal("0.5") + max(Decimal(price[k]) for k in ("input", "cache_write_5m", "cache_write_1h", "cache_read")) + Decimal(128000) * Decimal(price["output"]) / 1000000
        expected = Decimal(subject["estimate"])
        if reported_costs:
            expected = (sum(map(Decimal, reported_costs)) / len(reported_costs)).quantize(Decimal("0.000001"), rounding=ROUND_CEILING)
        return dict(steering_version="1.0", agent=agent, agent_script=hashlib.sha256(script).hexdigest(),
                    claude_code=None, credential=None, model=model, frozen=None, forwarded=[], prompts=prompts,
                    writers=[], trials=dict(scored_remaining=remaining, replacement_max=replacement, launches_max=launches),
                    subject_calls_max=(launches + 1) * mcp["calls_per_start"]["max"],
                    expected=decimal_text(remaining * expected),
                    worst_case=decimal_text(launches * per_trial), per_trial_worst_case=decimal_text(per_trial),
                    cap=cap, price=price)



def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("subject", type=Path)
    parser.add_argument("--request", choices=("grade", "anchor"), default="grade")
    parser.add_argument("--scope",  default="conformance")
    for name in ("nonce", "binary", "relay"):
        parser.add_argument("--" + name, required=True)
    parser.add_argument("--agent")
    parser.add_argument("--agent-script")
    parser.add_argument("--steering-cap")
    parser.add_argument("--mcp-executable")
    parser.add_argument("--record-to")
    args = vars(parser.parse_args())
    args["subject_file"] = args.pop("subject")
    args["scope"] = args["scope"].split(",")
    try:
        plan = build(**args)
        print(ids.canon(plan))
        print(digest(plan), file=sys.stderr)
        return 0
    except (ValueError, OSError, KeyError, TypeError, jsonschema.ValidationError) as exc:
        print("refused: " + str(exc), file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
