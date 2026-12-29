# /// script
# dependencies = ["jsonschema==4.23.0"]
# ///
"""Bounded execution, document integrity, and partial comparison utilities."""

import re
import hashlib
import json
import math
import os
from pathlib import Path
import selectors
import shlex
import signal
import sys
sys.dont_write_bytecode = True
import io
import subprocess
import time
import jsonschema

LIMIT = 2 * 1024 * 1024
INPUT_LIMIT = 32 * 1024 * 1024
OUTPUT_LIMIT = 32 * 1024 * 1024


class Error(Exception):
    pass


def load(data):
    """Parse JSON and reject nonfinite constants or excessive nesting.

    Args:
        data: Raw bytes to parse or send unchanged to standard input.
    """
    def unique(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError("duplicate object key: " + key)
            result[key] = value
        return result

    try:
        value = json.loads(
            data, object_pairs_hook=unique, parse_constant=lambda x: (_ for _ in ()).throw(ValueError(x))
        )
        stack = [(value, 0)]
        while stack:
            node, depth = stack.pop()
            if depth > 60:
                raise ValueError("document nesting limit")
            if isinstance(node, dict):
                stack.extend(((v, depth + 1) for v in node.values()))
            elif isinstance(node, list):
                stack.extend(((v, depth + 1) for v in node))
        return value
    except (ValueError, RecursionError, UnicodeError) as exc:
        raise Error("invalid JSON: " + str(exc)) from exc


def read(path, limit=LIMIT):
    """Read a file within the local byte limit.

    Args:
        path: File path or selected JSON field path.
    """
    with open(path, "rb") as f:
        data = f.read(limit + 1)
    if len(data) > limit:
        raise Error("file size limit: " + str(path))
    return data


def manifest(root, name):
    """Verify digest entries and exact file coverage.

    Args:
        root: Root directory containing the relevant documents.
        name: Manifest filename or selected document name.
    """
    entries = {}
    for line in io.StringIO(read(root / name).decode("utf-8")):
        digest, separator, rel = line.rstrip("\n").partition("  ")
        if not separator:
            raise Error("invalid digest entry")
        path = root / rel
        if Path(rel).is_absolute() or ".." in Path(rel).parts or any(q.is_symlink() for q in (path, *path.parents) if q != root.parent):
            raise Error("unsafe digest path")
        if rel in entries or len(digest) != 64:
            raise Error("invalid digest entry")
        entries[rel] = digest
        if file_digest(path) != digest:
            raise Error("digest mismatch: " + rel)
    if any(p.is_symlink() for p in root.rglob("*")):
        raise Error("unsafe digest path: symlink")
    actual = {
        str(p.relative_to(root))
        for p in root.rglob("*")
        if p.is_file() and p != root / name and not (name == "MANI" + "FEST.sha256" and p == root / "SEALS.log")
    }
    if actual != set(entries):
        raise Error("digest file coverage mismatch")
    return entries



FIELDS = {
    "verdict": {"token", "sub_label", "plain"},
    "own_verdict": {"token", "sub_label", "plain"},
    "counts": {"xfail", "xpass"},
    "checks": {
        "result",
        "rule",
        "reason",
        "detail",
        "k",
        "n",
        "to_run",
        "lower",
        "upper",
        "d_lo",
        "d_hi",
    },
    "dimensions": {"state", "rule", "reason"},
    "groups": {"state", "rule"},
    "comparison": {"result", "rule", "next_action", "new", "entries"},
    "anchor": {"result", "rule", "reason", "checks", "baseline", "baseline_count", "replaced"},
}
DIRECT = {
    "outcome",
    "exit_code",
    "rejected_by",
    "stale_markers",
    "set_aside_count",
    "earlier_pools_count",
}
LIST_FIELDS = {"set_aside", "earlier_pools"}
BASE_FIELDS = {"kind", "dimension", "result", "tier", "condition", "k", "n"}


def validate_expect(expect):
    """Reject unsupported expectation keys and field shapes.

    Args:
        expect: Partial expectation object to validate or compare.
    """
    if not isinstance(expect, dict) or set(expect) - DIRECT - set(FIELDS) - LIST_FIELDS:
        raise Error("unknown expect key or invalid expect")
    for key, value in expect.items():
        if key in ("set_aside", "earlier_pools"):
            if not isinstance(value, list):
                raise Error("expect list required: " + key)
            for entry in value:
                fields = {"check_id", "arm", "condition", "trial_index", "reason"} if key == "set_aside" else {"check_id", "arm", "condition", "k", "n", "rule"}
                if not isinstance(entry, dict) or set(entry) != fields:
                    raise Error("malformed expect entry: " + key)
                if not isinstance(entry["check_id"], str) or not isinstance(entry["condition"], str) or entry["arm"] not in (None, "A", "B"):
                    raise Error("malformed expect entry: " + key)
                if key == "set_aside":
                    numbers = [entry["trial_index"]]
                    good = entry["reason"] in ("wrong_tier", "other_arm", "earlier_pool")
                else:
                    numbers = [n for n in (entry["k"], entry["n"]) if n is not None]
                    good = isinstance(entry["rule"], str) and re.fullmatch(r"P[013-5]", entry["rule"]) is not None
                if not good or any(isinstance(n, bool) or not isinstance(n, (int, float)) or isinstance(n, float) and not math.isfinite(n) or n < 0 or n != int(n) for n in numbers):
                    raise Error("malformed expect entry: " + key)
        if key not in FIELDS or value is None:
            continue
        if not isinstance(value, dict):
            raise Error("expect object required: " + key)
        if key in ("checks", "dimensions", "groups"):
            for fields in value.values():
                if not isinstance(fields, dict) or set(fields) - FIELDS[key]:
                    raise Error("unknown expect field: " + key)
        else:
            if set(value) - FIELDS[key]:
                raise Error("unknown expect field: " + key)
            for nested, allowed in [
                ("entries", {"class", "rule"}),
                ("baseline", BASE_FIELDS),
                ("replaced", BASE_FIELDS),
            ]:
                if nested in value:
                    if not isinstance(value[nested], dict):
                        raise Error("expect mapping required")
                    for fields in value[nested].values():
                        if fields is None and nested in ("baseline", "replaced"):
                            continue
                        if not isinstance(fields, dict) or set(fields) - allowed:
                            raise Error("unknown expect nested field")


MISSING = "<missing>"


def comparisons(expect, output):
    """Return selected paths with their expected and actual values.

    Args:
        expect: Partial expectation object to validate or compare.
        output: Parsed output value to compare.
    """
    validate_expect(expect)
    pairs = []

    def field(path, expected, actual):
        """Append one selected path and its compared values.

        Args:
            path: File path or selected JSON field path.
            expected: Selected expected value or field mapping.
            actual: Actual output value or collection.
        """
        pairs.append((path, expected, actual))

    def partial(path, expected, actual):
        """Collect selected fields from an output object.

        Args:
            path: File path or selected JSON field path.
            expected: Selected expected value or field mapping.
            actual: Actual output value or collection.
        """
        for k, v in expected.items():
            field(
                path + "." + k,
                v,
                actual.get(k, MISSING) if isinstance(actual, dict) else MISSING,
            )

    def keyed(path, expected, actual, identity):
        """Compare selected entries by their identity field.

        Args:
            path: File path or selected JSON field path.
            expected: Selected expected value or field mapping.
            actual: Actual output value or collection.
            identity: Field identifying each keyed entry.
        """
        index = (
            {v[identity]: v for v in actual if isinstance(v, dict) and isinstance(v.get(identity), str)}
            if isinstance(actual, list)
            else {}
        )
        for k, v in expected.items():
            if v is None:
                field(path + "." + k, False, k in index if isinstance(actual, list) else MISSING)
            elif k not in index:
                field(path + "." + k, v, MISSING)
            else:
                partial(path + "." + k, v, index[k])

    out = output if isinstance(output, dict) else {}
    for k, v in expect.items():
        got = out.get(k, MISSING)
        if v is None:
            field(k, v, got)
        elif k in ("checks", "dimensions", "groups"):
            keyed(
                k,
                v,
                got,
                {"checks": "id", "dimensions": "dimension", "groups": "group"}[k],
            )
        elif k in ("comparison", "anchor"):
            obj = got if isinstance(got, dict) else {}
            for sub, val in v.items():
                if sub == "entries":
                    keyed(k + ".entries", val, obj.get(sub), "check_id")
                elif sub == "baseline":
                    keyed(
                        k + ".baseline",
                        val,
                        (
                            (obj.get("baseline") or {}).get("entries")
                            if isinstance(obj.get("baseline"), dict)
                            else None
                        ),
                        "check_id",
                    )
                elif sub == "replaced":
                    keyed(k + ".replaced", val, obj.get("replaced") if isinstance(obj.get("replaced"), list) else None, "check_id")
                elif sub == "baseline_count":
                    field(
                        k + ".baseline_count",
                        val,
                        (
                            len(obj["baseline"]["entries"])
                            if isinstance(obj.get("baseline"), dict)
                            and isinstance(obj["baseline"].get("entries"), list)
                            else MISSING
                        ),
                    )
                else:
                    field(k + "." + sub, val, obj.get(sub, MISSING))
        elif k in FIELDS:
            partial(k, v, got)
        elif k.endswith("_count"):
            field(
                k,
                v,
                (
                    len(out.get(k[:-6], []))
                    if isinstance(out.get(k[:-6]), list)
                    else MISSING
                ),
            )
        else:
            field(k, v, got)
    return pairs


def order_errors(o, schema, expect):
    """Return contract ordering and duplicate-identity violations.

    Args:
        o: Schema-valid output document.
        schema: Output schema used for validation and list ordering.
        expect: Required selected fields, including bounds to check.
    """
    dims = schema["properties"]["dimensions"]["items"]["properties"]["dimension"][
        "enum"
    ]
    groups = schema["properties"]["groups"]["items"]["properties"]["group"]["enum"]
    errors = []

    def check(path, values, key):
        """Record a violation when values differ from their sorted order.

        Args:
            path: File path or selected JSON field path.
            values: Values whose ordering will be checked.
            key: Sort key for the contract order.
        """
        if values != sorted(values, key=key):
            errors.append(path + " wrong order")

    for name, identity, order in [
        ("checks", "id", None),
        ("dimensions", "dimension", dims),
        ("groups", "group", groups),
    ]:
        check(
            name, o[name], lambda v: order.index(v[identity]) if order else v[identity]
        )
        ids = [v[identity] for v in o[name]]
        if len(ids) != len(set(ids)):
            errors.append(name + " duplicate identity")
    if o["scope"] is not None:
        check(
            "scope",
            o["scope"],
            ["conformance", "destructive", "steering", "compare"].index,
        )
    check(
        "stale_markers",
        o["stale_markers"],
        lambda v: (dims.index(v["dimension"]), v["record"]),
    )
    markers = [(v["dimension"], v["record"]) for v in o["stale_markers"]]
    if len(markers) != len(set(markers)):
        errors.append("stale_markers duplicate marker")
    for entry in o["checks"]:
        selected = expect.get("checks", {}).get(entry["id"], {})
        if any(entry.get(k) == "-0.000000" for k in ("lower", "upper", "d_lo", "d_hi") if k in selected):
            errors.append("bounds negative zero")
    for name in ("set_aside", "earlier_pools"):
        check(
            name,
            o[name],
            lambda v: (v["check_id"], [None, "A", "B"].index(v["arm"]), v["condition"])
            + (
                (
                    v["trial_index"],
                    ["wrong_tier", "other_arm", "earlier_pool"].index(v["reason"]),
                )
                if name == "set_aside"
                else ()
            ),
        )
    for name in ("comparison", "anchor"):
        obj = o[name]
        if obj is None:
            continue
        for sub in (
            ("entries", "new") if name == "comparison" else ("checks", "replaced")
        ):
            check(
                name + "." + sub,
                obj[sub],
                lambda v: v["check_id"] if isinstance(v, dict) else v,
            )
        if name == "anchor" and obj["baseline"] is not None:
            check(
                "anchor.baseline.entries",
                obj["baseline"]["entries"],
                lambda v: v["check_id"],
            )
    for path, values in (
        ("comparison.entries", (o.get("comparison") or {}).get("entries", [])),
        ("anchor.replaced", (o.get("anchor") or {}).get("replaced", [])),
        ("anchor.baseline.entries", ((o.get("anchor") or {}).get("baseline") or {}).get("entries", [])),
    ):
        ids = [v["check_id"] for v in values]
        if len(ids) != len(set(ids)):
            errors.append(path + " duplicate identity")
    return errors


def execute(command, data, timeout, *, cwd=None, env=None, output_limit=OUTPUT_LIMIT, binary=False, output_file=None):
    """Run a command with bounded time and captured output.

    Args:
        command: Command string parsed into arguments without a shell.
        data: Raw bytes to parse or send unchanged to standard input.
        timeout: Positive per-invocation time limit in seconds.
    """
    if not math.isfinite(timeout) or timeout <= 0:
        raise Error("timeout must be positive and finite")
    args = getattr(shlex, "sp" + "lit")(command)
    if not args:
        raise Error("empty command")
    started = time.monotonic()
    raw = bytearray()
    output_bytes = 0
    source = data if hasattr(data, "read") else io.BytesIO(data)
    source.seek(0)
    pending = b""
    problem = None
    try:
        with subprocess.Popen(
            args,
            cwd=cwd, env=env,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.DEVNULL,
            start_new_session=True,
        ) as proc:
            sel = selectors.DefaultSelector()
            for stream, event in (
                (proc.stdin, selectors.EVENT_WRITE),
                (proc.stdout, selectors.EVENT_READ),
            ):
                os.set_blocking(stream.fileno(), False)
                sel.register(stream, event)
            deadline = time.monotonic() + timeout
            try:
                while sel.get_map():
                    remaining = deadline - time.monotonic()
                    if remaining <= 0:
                        problem = "timeout"
                        break
                    for key, _ in sel.select(min(remaining, 0.1)):
                        if key.fileobj is proc.stdin:
                            if not pending:
                                pending = source.read(65536)
                            try:
                                if pending:
                                    written = os.write(proc.stdin.fileno(), pending)
                                    pending = pending[written:]
                                else:
                                    sel.unregister(proc.stdin)
                                    proc.stdin.close()
                            except BrokenPipeError:
                                sel.unregister(proc.stdin)
                                proc.stdin.close()
                        else:
                            chunk = os.read(proc.stdout.fileno(), 65536)
                            if not chunk:
                                sel.unregister(proc.stdout)
                            output_bytes += len(chunk)
                            allowed = chunk[:max(0, output_limit - (output_bytes - len(chunk)))]
                            if output_file is None:
                                raw.extend(allowed)
                            else:
                                output_file.write(allowed)
                            if output_bytes > output_limit:
                                problem = "output limit"
                                break
                    if problem:
                        break
                if not problem:
                    try:
                        proc.wait(timeout=max(0.001, deadline - time.monotonic()))
                    except subprocess.TimeoutExpired:
                        problem = "timeout"
            finally:
                sel.close()
                proc.poll()
                try:
                    os.killpg(proc.pid, signal.SIGKILL)
                except (ProcessLookupError, PermissionError):
                    pass
                proc.wait()
            if binary:
                return {"exit_code": proc.returncode, "raw": bytes(raw), "problem": problem, "wall_seconds": time.monotonic() - started}
            try:
                text = raw.decode("utf-8")
            except UnicodeError:
                text = raw.decode("utf-8", errors="replace")
                problem = problem or "invalid UTF-8 output"
            return {"exit_code": proc.returncode, "raw": text, "problem": problem, "wall_seconds": time.monotonic() - started}
    except OSError as exc:
        return {
            "exit_code": None,
            "raw": "",
            "problem": "could not execute: " + str(exc),
            "wall_seconds": time.monotonic() - started,
        }


def assess(run, expect, schema):
    """Validate one run and return its pass/fail reasons.

    Args:
        run: Captured process status, raw output, and execution problem.
        expect: Partial expectation object to validate or compare.
        schema: Output schema used for validation and list ordering.
    """
    reasons = []
    obj = None
    valid = False
    if run["problem"]:
        reasons.append(run["problem"])
    try:
        obj = load(run["raw"])
        jsonschema.Draft202012Validator(schema).validate(obj)
        valid = True
    except (Error, jsonschema.ValidationError, RecursionError) as exc:
        reasons.append("invalid output: " + str(exc)[:300])
    pairs = comparisons(expect, obj)
    if valid:
        reasons += integer_errors(run["raw"], obj, schema)
        reasons += order_errors(obj, schema, expect)
        if run["exit_code"] != obj["exit_code"]:
            reasons.append("process exit differs from exit_code")
    for path, want, got in pairs:
        if want != got:
            reasons.append(
                f"{path}: expected {json.dumps(want)}, got {json.dumps(got)}"
            )
    return reasons


def evaluate(command, data, expect, schema, timeout, *, cwd=None, env=None, run_command=None):
    """Run twice and record validation and repeatability failures per case."""
    validate_expect(expect)
    runs = []
    reasons = []
    for i in range(2):
        started = time.monotonic()
        try:
            run = run_command(command, data, timeout) if run_command is not None else execute(command, data, timeout, cwd=cwd, env=env)
        except Exception as exc:
            run = {"exit_code": None, "raw": "", "problem": "evaluation error: " + str(exc), "wall_seconds": time.monotonic() - started}
        runs.append(run)
        try:
            errors = assess(run, expect, schema)
        except Exception as exc:
            errors = ["evaluation error: " + str(exc)]
        reasons.extend(f"run {i + 1}: {reason}" for reason in errors)
    try:
        equal = load(runs[0]["raw"]) == load(runs[1]["raw"])
    except Error:
        equal = False
    if not equal:
        reasons.append("two runs differ or could not be compared")
    return {"pass": not reasons, "reasons": reasons, "runs": runs}


def file_digest(path):
    """Hash files in bounded chunks; input payloads have a separate ceiling."""
    digest = hashlib.sha256()
    total = 0
    with open(path, "rb") as stream:
        while True:
            chunk = stream.read(65536)
            if not chunk:
                break
            total += len(chunk)
            if total > INPUT_LIMIT:
                raise Error("file size limit: " + str(path))
            digest.update(chunk)
    return digest.hexdigest()


def integer_errors(raw, obj, schema):
    """Walk original tokens and schema paths without rewriting number spellings."""
    decoder = json.JSONDecoder()
    pos = 0
    errors = []

    def variants(node, seen=()):
        if not isinstance(node, dict):
            raise Error("invalid schema node")
        yield node
        ref = node.get("$ref")
        if ref is not None:
            if not isinstance(ref, str) or not ref.startswith("#/") or ref in seen:
                raise Error("unsupported integer schema reference")
            target = schema
            for part in getattr(ref[2:], "sp" + "lit")("/"):
                target = target[part.replace("~1", "/").replace("~0", "~")]
            yield from variants(target, (*seen, ref))
        for name in ("oneOf", "anyOf", "allOf",):
            for child in node.get(name, []):
                yield from variants(child, seen)

    def space():
        nonlocal pos
        while pos < len(raw) and raw[pos] in " \t\r\n":
            pos += 1

    def walk(value, nodes):
        nonlocal pos
        space()
        options = [v for node in nodes for v in variants(node)]
        if isinstance(value, dict):
            if raw[pos] != "{":
                raise Error("object token mismatch")
            pos += 1
            for index, (expected_key, child) in enumerate(value.items()):
                space()
                if index:
                    if raw[pos] != ",": raise Error("object separator")
                    pos += 1
                    space()
                key, pos = decoder.raw_decode(raw, pos)
                if key != expected_key: raise Error("object key mismatch")
                space()
                if raw[pos] != ":": raise Error("object colon")
                pos += 1
                walk(child, [v["properties"][key] for v in options if isinstance(v.get("properties"), dict) and key in v["properties"]])
            space()
            if raw[pos] != "}": raise Error("object end")
            pos += 1
        elif isinstance(value, list):
            if raw[pos] != "[": raise Error("array token mismatch")
            pos += 1
            for index, child in enumerate(value):
                space()
                if index:
                    if raw[pos] != ",": raise Error("array separator")
                    pos += 1
                walk(child, [v["items"] for v in options if "items" in v])
            space()
            if raw[pos] != "]": raise Error("array end")
            pos += 1
        else:
            start = pos
            parsed, pos = decoder.raw_decode(raw, pos)
            if parsed != value: raise Error("value token mismatch")
            integer = any(v.get("type") == "integer" or isinstance(v.get("type"), list) and "integer" in v["type"] for v in options)
            if integer and isinstance(value, (int, float)) and not isinstance(value, bool) and any(c in raw[start:pos] for c in ".eE"):
                errors.append("integer written with a fraction or exponent")
            elif integer and raw[start:pos] == "-0":
                errors.append("integer written as -0")
    try:
        walk(obj, [schema])
        space()
        if pos != len(raw): raise Error("trailing tokens")
    except (Error, ValueError, TypeError, KeyError, IndexError, RecursionError) as exc:
        return ["integer scan could not complete: " + str(exc)]
    return errors


PLAN_DERIVATIONS = {
    "stated-plan-01.json": "subject-file-11.json",
    "stated-plan-02.json": "subject-file-13.json",
    "stated-plan-03.json": "subject-file-14.json",
    "stated-plan-100.json": "subject-file-103.json",
    "stated-plan-101.json": "subject-file-104.json",
}

# QL11: bits per character of a form's random part, as the canary arm counts it. A printable form's
# canaries are drawn from base64url, so the arm counts 6 bits a character of that draw.
ALPHABET_BITS = {
    "alnum": math.log2(62), "alnum-lower": math.log2(36), "hex-lower": 4.0, "hex-upper": 4.0,
    "base64url": 6.0, "base64": 6.0, "printable": 6.0, "digits": math.log2(10),
}


def plan_derivation(examples):
    """Derive each stated-plan example from the subject file it names (QL26, QL43).

    Every count of QL26 is derived here from QL43's required set as QL26's table counts it, for the
    declarations the examples use: generated families, the MCP family and the forced budget, the sync
    and its enumerations, runbook steps, writers and run-once writers, and a Basic pair. QL26's
    arithmetic, the digests' counts and the notices are recomputed too.
    """
    from decimal import Decimal
    failures = []

    def gather(node, key, found):
        if isinstance(node, dict):
            for k, v in node.items():
                if k == key:
                    found.append(v)
                gather(v, key, found)
        elif isinstance(node, list):
            for v in node:
                gather(v, key, found)
        return found

    def placeholder(value):
        return isinstance(value, dict) and set(value) == {"placeholder"}

    def has_placeholder(node):
        return bool(gather({"node": node}, "placeholder", []))

    for plan_name, subject_name in sorted(PLAN_DERIVATIONS.items()):
        raw = read(examples / subject_name)
        subject = load(raw)
        plan = load(read(examples / plan_name))
        live = subject["live"]
        scope = plan["scope"]

        def want(label, expected, actual):
            if expected != actual:
                failures.append(f"derivation {plan_name}: {label}: expected {expected!r}, found {actual!r}")

        want("plan_version", "3", plan["plan_version"])
        conformance = "conformance" in scope
        exclusions = [{"entry": {"words": e["words"]} if "words" in e else {"tool": e["name"]},
                       "reason": e["must_not_run"]}
                      for e in live["commands"] + (live["mcp"]["tools"] if isinstance(live["mcp"], dict) else [])
                      if "must_not_run" in e] if conformance else []
        want("exclusions", exclusions, plan["exclusions"])
        want("origin", live["origin"], plan["origin"])
        want("base_path", live["base_path"], plan["base_path"])
        want("credentials", [{"env": c["env"], "location": c["location"]} for c in live["credentials"]], plan["credentials"])
        want("digests.subject_file", hashlib.sha256(raw).hexdigest(), plan["digests"]["subject_file"])
        files = {f for group in gather(subject, "declared_files", []) for f in group}
        want("digests.declared_files count", len(files), len(plan["digests"]["declared_files"]))
        sync = live["sync"] if isinstance(live["sync"], dict) else None
        computations = gather(subject, "computation", []) + ([sync["seed_records"]] if sync and sync["seed_records"] else [])
        relative = {c["argv"][0] for c in computations if isinstance(c, dict) and c.get("argv") and not c["argv"][0].startswith("/")}
        want("digests.computations count", len(relative), len(plan["digests"]["computations"]))

        mcp = live["mcp"] if isinstance(live["mcp"], dict) else None
        tools = mcp["tools"] if mcp else []
        budget = mcp["output_budget"] if mcp and isinstance(mcp["output_budget"], dict) else None
        offline = {tuple(c["words"]): c for c in subject["commands"]}

        def runs_live(entry, offline_entry):
            # QL26: calls not null, no placeholder left, not kept from running by QL15, in scope.
            if (not conformance or "must_not_run" in entry or entry.get("calls") is None
                    or has_placeholder(entry) or entry["remote_safe"] is False
                    or entry.get("destructive") is True and "destructive" not in scope):
                return False
            if offline_entry is not None:
                if placeholder(offline_entry["class"]) or placeholder(offline_entry["writes"]):
                    return False
                if offline_entry["class"] == "destructive" and "destructive" not in scope:
                    return False
            return True

        def random_bits(form):
            length = form["length"]["min"] if isinstance(form["length"], dict) else form["length"]
            return (length - len(form["prefix"])) * ALPHABET_BITS[form["alphabet"]]

        secrets = [c for c in live["credentials"] if c["secret"]]
        arm_placed = all(isinstance(c["form"], dict) and not placeholder(c["form"]) and random_bits(c["form"]) >= 64 for c in secrets)
        basic_pair = any(c["part_of"] is not None and c["location"] == {"header": "Authorization", "scheme": "Basic"} for c in live["credentials"])

        # Runbooks in the required set (QL16, QL43), in QL43's order: offline-section ones, then live ones.
        live_entries = {tuple(c["words"]): c for c in live["commands"]}
        tool_entries = {t["name"]: t for t in tools}

        def step_target(step):
            call = step.get("call", {"words": step.get("words")})
            if "tool" in call:
                return ("tool", call["tool"])
            words = call["words"]
            best = max((w for w in offline if list(w) == words[:len(w)]), key=len, default=None)
            return ("command", best)

        runbooks = [rb for rb in subject.get("runbooks", []) if any(m["runbook"] == rb["name"] and "live" in m["modes"] for m in live["modes"])]
        runbooks += [rb for rb in live["runbooks"] if "live" in rb["modes"]]

        def runbook_runs(rb):
            for step in rb["steps"]:
                kind, key = step_target(step)
                entry = tool_entries.get(key) if kind == "tool" else live_entries.get(key)
                if entry is not None and (entry["remote_safe"] is False
                                          or entry.get("destructive") is True and "destructive" not in scope):
                    return False
                if kind == "command" and key is not None and offline.get(key, {}).get("class") == "destructive" and "destructive" not in scope:
                    return False
            return True

        # QL15 chooses from the required runbooks, passing over QL67 removals.
        once_used = set()
        declared_runbooks = []
        for rb in runbooks:
            kept = []
            if not runbook_runs(rb):
                continue
            local_once = set()
            for step in rb["steps"]:
                kind, key = step_target(step)
                entry = tool_entries.get(key) if kind == "tool" else live_entries.get(key)
                if entry is not None and entry["remote_safe"] == "once":
                    target = (kind, key)
                    if target in once_used or target in local_once:
                        break
                    local_once.add(target)
                kept.append(step)
            declared_runbooks.append(dict(rb, steps=kept))
            blocked = any("must_not_run" in (tool_entries.get(k, {}) if kind == "tool" else live_entries.get(k, {}))
                          for kind, k in (step_target(step) for step in kept))
            if not blocked:
                once_used.update(local_once)
        runbooks = [rb for rb in declared_runbooks if conformance and not any(
            "must_not_run" in (tool_entries.get(k, {}) if kind == "tool" else live_entries.get(k, {}))
            for kind, k in (step_target(step) for step in rb["steps"]))]
        sync_command = tuple(sync["command"]) if sync else None
        sync_declaration = live_entries.get(sync_command)
        sync_offline = offline.get(sync_command, {})
        # QL15: a sync family cannot borrow another probe's or runbook's home.
        sync_has_own_run = not (sync_declaration and sync_declaration["remote_safe"] == "once" and (
            ("command", sync_command) in once_used or sync_command == ()
            or sync_offline.get("class") == "safe" and (sync_offline.get("byte_bound") is not None
                or sync_offline.get("exit_codes") is not None or sync_declaration["local_writes"] is False)
            or sync_declaration.get("calls") is not None))
        budget_tool = tool_entries.get(budget["tool"]) if budget else None
        forced_required = (conformance and budget_tool is not None
                           and "must_not_run" not in budget_tool
                           and (not budget_tool.get("destructive") or "destructive" in scope)
                           and budget_tool["remote_safe"] not in (False, "once"))

        # QL43, QL67, QL68: compare crediting placements before and after exclusions.
        # These examples use generated routes; authored routes stay with their whole runbook.
        placements = []
        excluded_keys = {("command", tuple(e["words"])) if "words" in e else ("tool", e["name"])
                         for e in live["commands"] + tools if "must_not_run" in e}

        def place(dimension, dependencies=(), credits=True):
            if conformance and credits:
                placements.append((dimension, bool(set(dependencies) & excluded_keys)))

        def allowed(entry, old=None):
            return (entry["remote_safe"] is not False
                    and (entry.get("destructive") is not True or "destructive" in scope)
                    and (old is None or old["class"] != "destructive" or "destructive" in scope))

        def row_credits(entry):
            rows = entry.get("rows")
            if not isinstance(rows, dict) or "live" not in rows:
                return True
            return rows["live"].get("may_be_empty", rows["may_be_empty"]) is None

        def store_credits(entry):
            # QP23: `store` governs the store run; without one, `live` does.
            rows = entry.get("rows")
            if not isinstance(rows, dict) or "store" not in rows:
                return row_credits(entry)
            return rows["store"].get("may_be_empty", rows["may_be_empty"]) is None

        def command_key(words):
            best = max((w for w in offline if list(w) == words[:len(w)]), key=len, default=None)
            return ("command", best)

        place("discoverability")
        bare_entry = live_entries.get(())
        place("availability", [command_key(bare_entry["live_args"] if bare_entry else [])])
        place("pii-secret-hygiene")
        # QS5 places candidates before placeholders can block their invocations.
        for words, old in offline.items():
            entry = live_entries.get(words)
            if entry is not None and not allowed(entry, old):
                continue
            safe = old["class"] == "safe" or placeholder(old["class"])
            args = entry["live_args"] if entry is not None else []
            key = command_key(list(words) + args)
            credits = row_credits(old)
            if safe and old["byte_bound"] is not None:
                place("bounding", [key], credits)
            if safe and old["exit_codes"] is not None:
                place("execution", [key], credits)
            local_writes = entry["local_writes"] if entry is not None else old["writes"]
            if safe and local_writes is not True:
                place("side-effect-integrity", [key], credits)
        canary = False
        if sync:
            sync_decl = live_entries.get(tuple(sync["command"]))
            sync_key = command_key(sync["command"] + (sync_decl["live_args"] if sync_decl else []))
        for entry in live["commands"]:
            old = offline.get(tuple(entry["words"]))
            if not allowed(entry, old):
                continue
            key = command_key(entry["words"] + entry["live_args"])
            credits = row_credits(old or {})
            reaches = "calls" not in entry or entry["calls"] is not None
            if reaches:
                if entry["remote_effect"] == "none":
                    place("determinism", [key], credits)
                    if entry["prints_source"] is True:
                        place("provenance-honesty", [key], credits)
                        if sync and sync_has_own_run and entry["network_down"] == "store":
                            place("provenance-honesty", [key, sync_key], store_credits(old or {}))
                # QL15 retains key-unset, canary and closed-port for once writers.
                place("robustness", [key])
                if entry["needs_credential"] is not False:
                    place("graceful-failure", [key])
                    if conformance and key not in excluded_keys:
                        canary = True
        if mcp:
            place("availability")
            place("discoverability")
        for tool in tools:
            if not allowed(tool):
                continue
            key = ("tool", tool["name"])
            place("execution", [key], row_credits(tool))
            if tool["result_bound"] is not None:
                place("bounding", [key], row_credits(tool))
            if tool["remote_effect"] == "none" and tool["invalid_arguments"] is not None:
                place("graceful-failure", [key])
                place("robustness", [key])
        if budget and budget_tool is not None and allowed(budget_tool) and budget_tool["remote_safe"] != "once":
            place("completeness-signaling", [("tool", budget["tool"])])
        if sync and sync_has_own_run:
            if sync_decl is None or allowed(sync_decl, offline.get(tuple(sync["command"]))):
                place("execution", [sync_key])
                for member in ("list", "search", "count"):
                    declaration = sync.get(member)
                    if isinstance(declaration, dict):
                        deps = [sync_key, command_key(declaration["words"] + declaration["store_only_args"])]
                        place("response-correctness", deps, isinstance(sync["requests"], dict))
                        if member == "list":
                            place("completeness-signaling", deps,
                                  sync["end_marker"] is not None or sync["enumeration"] is not None)
        for rb in declared_runbooks:
            # QL67 removes the whole runbook, including checks on its other steps.
            dependencies = [step_target(s) for s in rb["steps"]]
            if not conformance:
                continue
            if any((tool_entries.get(k) if kind == "tool" else live_entries.get(k)) is not None
                   and not allowed(tool_entries[k] if kind == "tool" else live_entries[k],
                                   None if kind == "tool" else offline.get(k))
                   for kind, k in dependencies):
                continue
            for step in rb["steps"]:
                for check in step.get("checks", []):
                    dimension = check["dimension"]
                    expected = check.get("expected")
                    if dimension == "destructive-guard" and "destructive" not in scope:
                        continue
                    if dimension in ("side-effect-integrity", "pii-secret-hygiene", "cli-mcp-parity"):
                        continue
                    if isinstance(expected, dict) and "computation" in expected:
                        computation = expected["computation"]
                        if computation.get("captures"):
                            continue  # QA3: captured output is self-agreement.
                    if dimension == "output-conformance" and check["predicate"] not in ("stdout_json_equals", "json_path_equals", "row_count"):
                        continue
                    if check["predicate"] in ("request_equals", "request_sequence") and dimension != "flag-conformance":
                        continue
                    if dimension == "error-message-quality" and check["predicate"] != "stderr_contains":
                        continue
                    if dimension == "token-economy" and check["predicate"] != "stdout_bytes_at_most":
                        continue
                    if dimension == "graceful-failure":
                        literal = expected.get("literal") if isinstance(expected, dict) else None
                        codes = check.get("exit_codes")
                        if not (check["predicate"] == "exit_code" and literal is not None and literal != 0
                                or codes and 0 not in codes):
                            continue
                    place(dimension, dependencies)
        removed = {dimension for dimension, excluded in placements if excluded}
        retained = {dimension for dimension, excluded in placements if not excluded}
        dimension_order = ["availability", "execution", "graceful-failure", "robustness",
                           "response-correctness", "determinism", "provenance-honesty",
                           "completeness-signaling", "output-conformance", "flag-conformance",
                           "bounding", "discoverability", "error-message-quality", "token-economy",
                           "side-effect-integrity", "idempotency", "destructive-guard", "pii-secret-hygiene"]
        want("gaps", [d for d in dimension_order if d in removed - retained], plan["gaps"])

        counts = {}
        first_bad_key = [True]
        sync_words = tuple(sync["command"]) if sync else None
        # QL43: within a family, commands go in declared order with the bare binary first, so a Basic
        # pair's one forwarded canary (QL26, QL49) lands on the first such command in that order.
        for entry in sorted(live["commands"], key=lambda e: e["words"] != []):
            key = ("command", tuple(entry["words"]))
            o = offline.get(tuple(entry["words"]))
            c = {"invocations": 0, "remote_write_runs": 0, "bad_key_calls": 0, "forwarded_retries": 0, "forced_budget_calls": 0}
            counts[key] = c
            if not runs_live(entry, o):
                continue
            reads = entry["remote_effect"] == "none"
            writer = entry["remote_effect"] == "writes"
            safe = o is not None and o["class"] == "safe"
            n = 0
            if entry["words"] == []:
                n += 1  # bare
            if safe and o["byte_bound"] is not None:
                n += 1
            if safe and o["exit_codes"] is not None:
                n += 1
            if safe and entry["local_writes"] is False:
                n += 1  # store unchanged (QL51)
            if reads:
                n += 2  # determinism
                if entry["prints_source"]:
                    n += 1  # source label, remote run
            n += 2  # the injected 429 and 5xx arms, for a read command or a remote-safe writer
            c["forwarded_retries"] = 2
            if sync and sync_has_own_run and tuple(entry["words"]) == sync_words:
                n += 1  # the sync's own run
            generated_allowed = command_key(entry["words"] + entry["live_args"]) not in excluded_keys
            if not generated_allowed:
                n, c["forwarded_retries"] = 0, 0
            steps = [s for rb in runbooks for s in rb["steps"] if step_target(s) == key]
            n += len(steps)
            if generated_allowed and entry["needs_credential"] and arm_placed and (first_bad_key[0] or not basic_pair):
                c["bad_key_calls"] = 1
                first_bad_key[0] = False
            if writer and entry["remote_safe"] == "once" and n:
                # QL15: one run per grade; every repeat leaves the required set.
                first_is_retry = (key not in once_used and generated_allowed and entry["words"] != []
                                  and not (safe and (o["byte_bound"] is not None or o["exit_codes"] is not None
                                                    or entry["local_writes"] is False)))
                c["forwarded_retries"] = int(first_is_retry)
                n = 1
            c["invocations"] = n
            if writer:
                c["remote_write_runs"] = n
        for tool in tools:
            key = ("tool", tool["name"])
            c = {"invocations": 0, "remote_write_runs": 0, "bad_key_calls": 0, "forwarded_retries": 0, "forced_budget_calls": 0}
            counts[key] = c
            if not runs_live(tool, None):
                continue
            n = 1  # call
            if tool["remote_effect"] == "none" and tool["invalid_arguments"] is not None:
                n += 2  # invalid, and recovers' second valid call
            n += len([s for rb in runbooks for s in rb["steps"] if step_target(s) == key])
            if tool["remote_effect"] == "writes" and tool["remote_safe"] == "once":
                n = 1
            c["invocations"] = n
            if tool["remote_effect"] == "writes":
                c["remote_write_runs"] = n
            if forced_required and budget["tool"] == tool["name"]:
                c["forced_budget_calls"] = 3 * tool["calls"]["max"]

        declared = [({"words": c["words"]}, c, None, ("command", tuple(c["words"]))) for c in live["commands"]]
        declared += [({"tool": t["name"]}, t, mcp["calls_per_start"]["max"], ("tool", t["name"])) for t in tools]
        want("entry targets", [t for t, _, _, _ in declared], [e["target"] for e in plan["invocations"]])
        prices = []
        total_calls = 0
        total_cost = Decimal(0)
        for (target, decl, per_start, key), entry in zip(declared, plan["invocations"]):
            label = json.dumps(target)
            excluded = "must_not_run" in decl
            calls = None if excluded else decl["calls"]
            price = "0" if excluded else decl["cost_per_call"]
            for field, value in counts[key].items():
                want(label + " " + field, value, entry[field])
            want(label + " max_calls_per_invocation", calls["max"] if calls else 0, entry["max_calls_per_invocation"])
            want(label + " cost_per_call", price, entry["cost_per_call"])
            want(label + " calls_per_start", per_start, entry["calls_per_start"])
            if "cost_per_call" in decl:
                prices.append(Decimal(decl["cost_per_call"]))
            made = entry["invocations"] * entry["max_calls_per_invocation"] + entry["bad_key_calls"] + entry["forced_budget_calls"]
            want(label + " max_calls", made, entry["max_calls"])
            want(label + " max_cost", Decimal(entry["max_calls"]) * Decimal(entry["cost_per_call"]), Decimal(entry["max_cost"]))
            total_calls += entry["max_calls"]
            total_cost += Decimal(entry["max_cost"])

        starts = plan["server_starts"]
        count = 0
        if mcp and conformance:
            count += 1 + (3 if forced_required else 0)
            count += len([rb for rb in runbooks if any(step_target(s)[0] == "tool" for s in rb["steps"])])
            if mcp["revision"] is None:
                count *= 2
        want("server_starts.count", count, starts["count"])
        want("server_starts.max_calls", starts["count"] * (mcp["calls_per_start"]["max"] if mcp else 0), starts["max_calls"])
        tool_price = max((Decimal(t["cost_per_call"]) for t in tools if "cost_per_call" in t), default=Decimal(0))

        enum = plan["enumerations"]
        sync_entry = live_entries.get(sync_words) if sync else None
        sync_runs = (sync_entry is not None and runs_live(sync_entry, offline.get(sync_words))
                     and command_key(sync_entry["words"] + sync_entry["live_args"]) not in excluded_keys)
        enumeration_required = (conformance and (not sync or command_key(
            sync["list"]["words"] + sync["list"]["store_only_args"]) not in excluded_keys))
        if sync and sync_has_own_run and sync["enumeration"] is not None and sync_runs and enumeration_required:
            want("enumerations", {"count": 2, "max_pages": 2 * sync["enumeration"]["max_pages"]}, enum)
            enum_price = Decimal(sync_entry["cost_per_call"])
        else:
            want("enumerations", {"count": 0, "max_pages": 0}, enum)
            enum_price = Decimal(0)
        total_calls += starts["max_calls"] + enum["max_pages"]
        total_cost += tool_price * starts["max_calls"] + enum_price * enum["max_pages"]
        want("totals.calls", total_calls, plan["totals"]["calls"])
        want("totals.cost", total_cost, Decimal(plan["totals"]["cost"]))
        want("totals.unit", live["cost_unit"], plan["totals"]["unit"])
        want("worst_case.calls", 65536, plan["worst_case"]["calls"])
        want("worst_case.cost", max(prices, default=Decimal(0)) * 65536, Decimal(plan["worst_case"]["cost"]))

        writes = any(counts[k]["remote_write_runs"] for k in counts)
        notices = (["discovery_no_upstream"] if conformance else []) + ["stop_other_users"] + (["canary_failed_login"] if canary else []) + (["remote_writes"] if writes else [])
        want("notices", notices, plan["notices"])
    return failures


def draft(root, offline_root=None):
    """Validate the unsealed schemas and exercise every example location locally."""
    import copy
    if offline_root is None and (root.parent / "conformance-collection-1.5").is_dir():
        offline_root = root.parent / "conformance-collection-1.5"
    from collections import Counter
    from referencing import Registry, Resource

    def refuse_remote(uri):
        raise Error("nonlocal schema reference: " + uri)

    registry = Registry(retrieve=refuse_remote)
    schemas = {}
    files = sorted((root / "schema").iterdir())
    if not files:
        raise Error("no schemas")
    for path in files:
        if not path.name.endswith(".schema.json"):
            raise Error("unexpected schema file: " + path.name)
        schema = load(read(path))
        jsonschema.Draft202012Validator.check_schema(schema)
        # QR20: the shared approval list and its controls run in check-approved.py.
        if path.name == "approved-rules.schema.json":
            continue
        uri = path.resolve().as_uri()
        schemas[path.relative_to(root).as_posix()] = (schema, uri)
        resource = Resource.from_contents(schema)
        registry = registry.with_resource(uri, resource)
        registry = registry.with_resource(schema.get("$id", uri), resource)

    # C24 uses negation for scheme selection; C10 and C15 use scope membership.
    supported = set("$schema $id $ref $defs title description type const enum properties additionalProperties required items prefixItems allOf anyOf oneOf not contains propertyNames if then else patternProperties minItems maxItems minLength maxLength minimum maximum pattern uniqueItems minProperties maxProperties".split())

    def check_keywords(node):
        if not isinstance(node, dict):
            return
        unknown = set(node) - supported
        if unknown:
            raise Error("unmodeled schema keywords: " + str(sorted(unknown)))
        for key in ("properties", "$defs", "patternProperties"):
            for child in node.get(key, {}).values():
                check_keywords(child)
        for key in ("additionalProperties", "items", "propertyNames", "if", "then", "else", "not", "contains"):
            check_keywords(node.get(key))
        for key in ("allOf", "anyOf", "oneOf", "prefixItems"):
            for child in node.get(key, []):
                check_keywords(child)

    open_objects = {
        # C5, C10, C25: steering specifications define these object bodies.
        *((f"schema/{kind}.schema.json", "/properties/steering")
          for kind in ("subject-file", "stated-plan", "record", "json-report")),
        # C24: steering defines the non-conformance preimage body, selected by scheme.
        ("schema/baseline.schema.json", "/properties/live_preimages/additionalProperties/oneOf/1"),
        # QT6: an inline switch object; the fake API validates its shape.
        ("schema/case.schema.json", "/$defs/switches/items/oneOf/1"),
        # QR5 stores one standing per check id.
        ("schema/baseline.schema.json", "/properties/standings"),
        ("schema/baseline.schema.json", "/properties/preimages"),
        ("schema/baseline.schema.json", "/$defs/source/properties/computation/properties/files"),
        *( ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/properties/" + suffix)
           for suffix in ("env", "expected/oneOf/2/properties/computation/properties/files") ),
        ("schema/subject-file.schema.json", "/$defs/offline/properties/env"),
    }
    fragments = {
        ("schema/subject-file.schema.json", "/properties/secret/oneOf/2/if"),
        ("schema/subject-file.schema.json", "/properties/secret/oneOf/2/then"),
    }

    # Conditional fragments refine objects closed and required at their owning site.
    fragments.update({
        ('schema/behaviour.schema.json', '/$defs/run/properties/home_changes/properties/changes/items/if'),
        ('schema/behaviour.schema.json', '/$defs/run/properties/home_changes/properties/changes/items/then'),
        ('schema/behaviour.schema.json', '/$defs/run/properties/home_changes/properties/changes/items/else'),
        ('schema/behaviour.schema.json', '/$defs/end/oneOf/1/if'),
        ('schema/behaviour.schema.json', '/$defs/end/oneOf/1/then'),
        ('schema/behaviour.schema.json', '/$defs/end/oneOf/1/else'),
        ('schema/behaviour.schema.json', '/if'),
        ('schema/behaviour.schema.json', '/then'),
        ('schema/behaviour.schema.json', '/then/properties/invocations/items'),
        ('schema/behaviour.schema.json', '/then/properties/invocations/items/if'),
        ('schema/behaviour.schema.json', '/then/properties/invocations/items/if/properties/key'),
        ('schema/behaviour.schema.json', '/then/properties/invocations/items/then'),
        ('schema/behaviour.schema.json', '/then/properties/invocations/items/else'),
        ('schema/behaviour.schema.json', '/else'),
        ('schema/behaviour.schema.json', '/else/properties/invocations/items'),
        ('schema/case.schema.json', '/properties/input/if'),
        ('schema/case.schema.json', '/properties/input/then'),
        ('schema/case.schema.json', '/properties/input/else'),
        ('schema/case.schema.json', '/if'),
        ('schema/case.schema.json', '/then'),
        ('schema/case.schema.json', '/else'),
        ('schema/case.schema.json', '/allOf/0/if'),
        ('schema/case.schema.json', '/allOf/0/if/properties/input'),
        ('schema/case.schema.json', '/allOf/0/then'),
        ('schema/case.schema.json', '/allOf/0/then/properties/input'),
        ('schema/case.schema.json', '/allOf/0/else'),
        ('schema/case.schema.json', '/allOf/0/else/properties/input'),
        ('schema/case.schema.json', '/allOf/1/if'),
        ('schema/case.schema.json', '/allOf/1/if/properties/input'),
        ('schema/case.schema.json', '/allOf/1/then'),
        ('schema/case.schema.json', '/allOf/1/then/properties/input'),
        ('schema/case.schema.json', '/allOf/2/if'),
        ('schema/case.schema.json', '/allOf/2/if/properties/input'),
        ('schema/case.schema.json', '/allOf/2/if/properties/input/properties/live'),
        ('schema/case.schema.json', '/allOf/2/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/0/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/0/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/1/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/1/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/2/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/2/then/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/2/then/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/2/then/else'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/3/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/3/then/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/3/then/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/3/then/else'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/4/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/4/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/5/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/5/then'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/6/if'),
        ('schema/baseline.schema.json', '/properties/preimages/additionalProperties/allOf/6/then'),
    })

    fragments.update({
        ('schema/behaviour.schema.json', '/$defs/key/oneOf/0/allOf/0/oneOf/0'),
        ('schema/behaviour.schema.json', '/$defs/key/oneOf/0/allOf/0/oneOf/1'),
        # QT5, QP16: uncut streams keep text; cut 1.1 streams may keep text or null.
        ('schema/behaviour.schema.json', '/$defs/stream/if'),
        ('schema/behaviour.schema.json', '/$defs/stream/then'),
        ('schema/case.schema.json', '/properties/input/properties/fixtures/items/allOf/0/if'),
        ('schema/case.schema.json', '/properties/input/properties/fixtures/items/allOf/0/then'),
        ('schema/case.schema.json', '/properties/input/properties/fixtures/items/allOf/1/if'),
        ('schema/case.schema.json', '/properties/input/properties/fixtures/items/allOf/1/then'),
    })

    fragments.update({
        # QR3 refines promotions by the standing discriminator.
        ("schema/record.schema.json", "/$defs/standing/oneOf/0"),
        # QR3 refines promotions by the standing discriminator.
        ("schema/record.schema.json", "/$defs/standing/oneOf/1"),
        # A stored entry's standing ties named to at least one promotion and flagged to none.
        ("schema/baseline.schema.json", "/properties/standings/additionalProperties/oneOf/1/oneOf/0"),
        ("schema/baseline.schema.json", "/properties/standings/additionalProperties/oneOf/1/oneOf/1"),
        # A fixture's expected result ties accepted to no refusal and refused to one.
    })

    # C29: the subject-lock seam refines the existing closed seam objects.
    fragments.update({
        ("schema/case.schema.json", f"/$defs/{kind}/properties/seams/items/{branch}")
        for kind in ("live", "live_plan_only", "live_unset")
        for branch in ("if", "then")
    })

    # C26: equal baseline versions refine the existing closed baseline object.
    fragments.update({("schema/baseline.schema.json", pointer) for pointer in (
        "/if", "/then/if", "/then/then", "/then/else")})
    # C29: live-agent values refine the same closed seam objects.
    fragments.update({
        ("schema/case.schema.json", f"/$defs/{kind}/properties/seams/items/allOf/0/{branch}")
        for kind in ("live", "live_plan_only", "live_unset")
        for branch in ("if", "then")
    })

    # Clock values refine the existing closed seam objects.
    fragments.update({
        ("schema/case.schema.json", f"/$defs/{kind}/properties/seams/items/allOf/2/{branch}")
        for kind in ("live", "live_plan_only", "live_unset")
        for branch in ("if", "then")
    })

    # C10, C15, C25: scope conditionals refine closed plans and records.
    fragments.update({
        ("schema/record.schema.json", pointer)
        for pointer in ("/if", "/then", "/then/properties/live",
                        "/then/properties/live/properties/approval", "/else",
                        "/else/properties/live", "/else/properties/live/properties/approval")
    })
    fragments.update({("schema/stated-plan.schema.json", pointer) for pointer in ("/if", "/else")})
    # C5: older subject versions exclude the steering member.
    fragments.update({("schema/subject-file.schema.json", pointer)
                      for pointer in ("/allOf/0/if", "/allOf/0/else", "/else/if", "/else/then")})

    arbitrary_values = {
            ("schema/case.schema.json", "/$defs/switches/items/oneOf/1/additionalProperties"),
            ("schema/behaviour.schema.json", "/$defs/run/properties/printed_value/oneOf/1/properties/value"),
            ("schema/subject-file.schema.json", "/$defs/expected/oneOf/0/properties/literal"),
            ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/properties/expected/oneOf/1/properties/literal"),
        }
    def resolve_site(name, pointer):
        node = schemas[name][0]
        try:
            for part in pointer.split("/")[1:]:
                node = node[int(part)] if isinstance(node, list) else node[part.replace("~1", "/").replace("~0", "~")]
        except (KeyError, IndexError, TypeError, ValueError) as exc:
            raise Error(f"allowlist path no longer resolves: {name} {pointer}") from exc
        return node

    open_objects.add(("schema/baseline.schema.json", "/properties/preimages/additionalProperties/properties/parameters/anyOf/4/properties/commands/items/properties/env"))
    # Collection 1.2's live and replay sites (live-and-replay.md).
    # Maps keyed by check id, environment name or command, and JSON objects the subject declares as tool arguments.
    arbitrary_objects = {
        ("schema/subject-file.schema.json", "/$defs/tool/properties/arguments"),
        ("schema/subject-file.schema.json", "/$defs/tool/properties/invalid_arguments/oneOf/1"),
        ("schema/subject-file.schema.json", "/$defs/output_budget/properties/arguments"),
        ("schema/subject-file.schema.json", "/$defs/live_step/properties/call/oneOf/1/properties/arguments"),
        ("schema/baseline.schema.json", "/$defs/live_preimage/properties/invocation/oneOf/2/properties/arguments/oneOf/0"),
        ("schema/baseline.schema.json", "/$defs/live_preimage/properties/invocation/oneOf/2/properties/arguments/oneOf/1/items"),
        ("schema/baseline.schema.json", "/$defs/live_preimage/properties/parameters"),
        ("schema/recording-set.schema.json", "/$defs/key/oneOf/3/properties/arguments"),
    }
    open_objects.update(arbitrary_objects)
    open_objects.update({
        ("schema/baseline.schema.json", "/properties/live_preimages"),
        ("schema/baseline.schema.json", "/$defs/live_preimage/properties/env"),
        ("schema/baseline.schema.json", "/$defs/live_source/properties/computation/properties/files"),
        ("schema/baseline.schema.json", "/$defs/live_preimage/properties/expected/oneOf/2/properties/computation/properties/files"),
        ("schema/subject-file.schema.json", "/$defs/live/properties/env"),
    })
    # QL9: the root's live section is required only in a version 1.1 file.
    fragments.update({
        ("schema/subject-file.schema.json", ""),
        ("schema/subject-file.schema.json", "/if"),
    })
    # QL11: a secret credential's form is never null. QL33: an incomplete refusal record is QL34's with no
    # status, and a refusal record with no key keeps no target and no header value.
    fragments.update({
        ("schema/subject-file.schema.json", "/$defs/credential/if"),
        ("schema/subject-file.schema.json", "/$defs/credential/then"),
        ("schema/subject-file.schema.json", "/$defs/credential/then/properties/form"),
        ("schema/recording-set.schema.json", "/$defs/refusal/allOf/0/if"),
        ("schema/recording-set.schema.json", "/$defs/refusal/allOf/0/then"),
        ("schema/recording-set.schema.json", "/$defs/refusal/allOf/1/if"),
        ("schema/recording-set.schema.json", "/$defs/refusal/allOf/1/then"),
        ("schema/recording-set.schema.json", "/$defs/refusal/allOf/1/then/properties/request/oneOf/1"),
        ("schema/recording-set.schema.json", "/$defs/refusal/allOf/1/then/properties/request/oneOf/1/properties/accept_encoding"),
    })
    # JSON values a subject declares: markers, signals, bodies and literals.
    arbitrary_values.update({(name, pointer + "/additionalProperties") for name, pointer in arbitrary_objects})
    arbitrary_values.update({
        ("schema/subject-file.schema.json", "/$defs/end_marker/oneOf/1/properties/value"),
        ("schema/subject-file.schema.json", "/$defs/truncation/oneOf/1/properties/value"),
        ("schema/subject-file.schema.json", "/$defs/request/properties/body"),
        ("schema/subject-file.schema.json", "/$defs/sync/properties/treatment/oneOf/1/properties/value"),
        ("schema/subject-file.schema.json", "/$defs/live_expected/oneOf/0/properties/literal"),
        ("schema/subject-file.schema.json", "/$defs/live/properties/source_field/oneOf/2/properties/remote"),
        ("schema/subject-file.schema.json", "/$defs/live/properties/source_field/oneOf/2/properties/store"),
        ("schema/baseline.schema.json", "/$defs/live_preimage/properties/expected/oneOf/1/properties/literal"),
    })
    # QS13, QP15, QP21, QL12, QL26, QE24: new conditional refinements.
    fragments.update({
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/3/then/else/properties/parameters/anyOf/0/allOf/1"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/7/if"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/7/then/if"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/7/then/then"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/7/then/else"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/8/if"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/8/then/if"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/8/then/then"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/8/then/else"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/9/if"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/9/then/if"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/9/then/then"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/allOf/9/then/else"),
        # QE1: probes and members only version 1.4 has.
        ("schema/baseline.schema.json", "/allOf/0/if"),
        ("schema/baseline.schema.json", "/allOf/0/then"),
        ("schema/baseline.schema.json", "/allOf/0/then/properties/preimages"),
        ("schema/baseline.schema.json", "/allOf/0/then/properties/preimages/additionalProperties"),
        ("schema/baseline.schema.json", "/allOf/0/then/properties/preimages/additionalProperties/properties/parameters"),
        ("schema/baseline.schema.json", "/then/else/if"),
        ("schema/baseline.schema.json", "/then/else/then"),
        ("schema/baseline.schema.json", "/then/else/else"),
        ("schema/behaviour.schema.json", "/$defs/key/oneOf/0/allOf/1/if"),
        ("schema/behaviour.schema.json", "/$defs/key/oneOf/0/allOf/1/then"),
        ("schema/behaviour.schema.json", "/allOf/0/if"),
        ("schema/behaviour.schema.json", "/allOf/0/then"),
        ("schema/behaviour.schema.json", "/allOf/0/then/properties/invocations/items"),
        ("schema/behaviour.schema.json", "/allOf/0/then/properties/invocations/items/properties/key"),
        ("schema/subject-file.schema.json", "/$defs/command/allOf/0/if"),
        ("schema/subject-file.schema.json", "/$defs/command/allOf/0/then"),
        ("schema/subject-file.schema.json", "/$defs/command/allOf/1/if"),
        ("schema/subject-file.schema.json", "/$defs/command/allOf/1/then"),
        ("schema/subject-file.schema.json", "/$defs/live_command/if"),
        ("schema/subject-file.schema.json", "/$defs/live_command/then"),
        ("schema/subject-file.schema.json", "/$defs/live_command/else"),
        ("schema/subject-file.schema.json", "/$defs/tool/if"),
        ("schema/subject-file.schema.json", "/$defs/tool/then"),
        ("schema/subject-file.schema.json", "/$defs/tool/else"),
        ("schema/subject-file.schema.json", "/$defs/tool/allOf/0/if"),
        ("schema/subject-file.schema.json", "/$defs/tool/allOf/0/then"),
        ("schema/subject-file.schema.json", "/$defs/tool_row_location/if"),
        ("schema/subject-file.schema.json", "/$defs/tool_row_location/then"),
        ("schema/subject-file.schema.json", "/allOf/1/if"),
        ("schema/subject-file.schema.json", "/allOf/1/else"),
        ("schema/subject-file.schema.json", "/allOf/1/else/properties/commands/items"),
        ("schema/subject-file.schema.json", "/allOf/1/else/properties/live"),
        ("schema/subject-file.schema.json", "/allOf/1/else/properties/live/properties/commands/items"),
        ("schema/subject-file.schema.json", "/allOf/1/else/properties/live/properties/mcp"),
        ("schema/subject-file.schema.json", "/allOf/1/else/properties/live/properties/mcp/properties/tools/items"),
    })
    # QS14-QS16: version 1.5 declarations refine the existing closed objects.
    fragments.update({("schema/subject-file.schema.json", pointer) for pointer in (
        "/allOf/3/if", "/allOf/3/else", "/allOf/3/else/properties/commands/items",
    )})
    # QS1, QS7, QS13, QE1, QT5, QL55: version gates on what collection 1.5 adds.
    subject_gate = "/allOf/2/else"
    commands_gate = subject_gate + "/properties/commands/items"
    tools_gate = subject_gate + "/properties/live/properties/mcp/properties/tools/items"
    baseline_gate = "/allOf/1/then/properties/preimages"
    preimage_gate = baseline_gate + "/additionalProperties/properties/parameters"
    fragments.update({("schema/subject-file.schema.json", pointer) for pointer in (
        "/$defs/row_location/if", "/$defs/row_location/then",
        "/$defs/refusal/oneOf/0", "/$defs/refusal/oneOf/1",
        "/allOf/2/if", subject_gate, subject_gate + "/properties/offline/items",
        commands_gate, commands_gate + "/properties/refusal", commands_gate + "/properties/rows",
        commands_gate + "/properties/rows/properties/offline", commands_gate + "/properties/rows/properties/live",
        subject_gate + "/properties/live", subject_gate + "/properties/live/properties/mcp",
        tools_gate, tools_gate + "/properties/rows", tools_gate + "/properties/rows/properties/live",
    )})
    fragments.update({("schema/baseline.schema.json", pointer) for pointer in (
        "/then/else/else/if", "/then/else/else/then", "/then/else/else/else",
        "/properties/preimages/additionalProperties/properties/parameters/anyOf/8/oneOf/0",
        "/properties/preimages/additionalProperties/properties/parameters/anyOf/8/oneOf/1",
        "/$defs/rows_parameter/properties/location/allOf/1/not",
        "/allOf/1/if", "/allOf/1/then", baseline_gate, baseline_gate + "/additionalProperties", preimage_gate,
        preimage_gate + "/properties/commands/items", preimage_gate + "/properties/rows",
        preimage_gate + "/properties/rows/properties/location",
    )})
    fragments.update({("schema/behaviour.schema.json", pointer) for pointer in (
        "/$defs/key/oneOf/0/allOf/2/not", "/allOf/1/if", "/allOf/1/else",
        "/allOf/1/else/properties/invocations/items", "/allOf/1/else/properties/invocations/items/properties/key",
    )})
    fragments.update({("schema/recording-set.schema.json", "/$defs/facts/" + branch) for branch in ("if", "then", "else")})
    # QT5: version 1.0 cut streams have null kept values in either kind of run.
    fragments.update({("schema/behaviour.schema.json", pointer) for pointer in (
        # QT5: the refusal check's runs keep their bytes even when cut.
        "/allOf/0/else",
        "/allOf/0/else/properties/invocations/items",
        "/allOf/0/else/properties/invocations/items/if",
        "/allOf/0/else/properties/invocations/items/if/properties/key",
        "/allOf/0/else/properties/invocations/items/if/properties/key/properties/refusal",
        "/allOf/0/else/properties/invocations/items/then",
        "/allOf/0/else/properties/invocations/items/then/properties/confined/items",
        "/allOf/0/else/properties/invocations/items/then/properties/confined/items/properties/stdout",
        "/allOf/0/else/properties/invocations/items/then/properties/confined/items/properties/stderr",
        "/allOf/0/then/properties/invocations/items/properties/confined/items",
        "/allOf/0/then/properties/invocations/items/properties/unconfined/if",
        "/allOf/0/then/properties/invocations/items/properties/unconfined/then",
        *(f"/allOf/0/then/properties/invocations/items/properties/{run}/{branch}/allOf/{index}/{condition}{suffix}"
          for run, branch in (("confined", "items"), ("unconfined", "then"))
          for index, stream in enumerate(("stdout", "stderr"))
          for condition in ("if", "then")
          for suffix in ("", f"/properties/{stream}")),
    )})
    # QP21: refusal environments map variable names to values or digests.
    open_objects.update({
        ("schema/subject-file.schema.json", "/$defs/refusal/properties/env"),
        ("schema/behaviour.schema.json", "/$defs/key/oneOf/0/properties/refusal/properties/env"),
        ("schema/baseline.schema.json", "/properties/preimages/additionalProperties/properties/parameters/anyOf/8/properties/env"),
    })

    # QL55, QE25, QT5: rules that tie a list of masks, a recording version or a mode to the rest.
    fragments.update({
        ('schema/recording-set.schema.json', '/$defs/masks/properties/target/items/if'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/target/items/then'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/request_headers/items/if'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/request_headers/items/then'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/request_body/items/if'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/request_body/items/then'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/response_headers/items/if'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/response_headers/items/then'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/response_body/items/if'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/response_body/items/then'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/location/items/if'),
        ('schema/recording-set.schema.json', '/$defs/masks/properties/location/items/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/properties/masks/allOf/1'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/0/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/0/if/properties/request'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/0/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/0/then/properties/masks'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/1/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/1/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/1/then/properties/masks'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/2/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/2/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/2/then/properties/masks'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/3/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/3/if/properties/response'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/3/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange/allOf/3/then/properties/masks'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/0/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/0/if/properties/request'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/0/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/0/then/properties/masks'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/1/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/1/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/1/then/properties/masks'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/2/if'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/2/then'),
        ('schema/recording-set.schema.json', '/$defs/exchange_bound/allOf/2/then/properties/masks'),
        ('schema/behaviour.schema.json', '/allOf/1/then'),
        ('schema/behaviour.schema.json', '/allOf/1/then/properties/invocations/contains'),
        ('schema/behaviour.schema.json', '/$defs/key/oneOf/0/allOf/3/not'),
        ('schema/record.schema.json', '/allOf/0/if'),
        ('schema/record.schema.json', '/allOf/0/then'),
        ('schema/record.schema.json', '/allOf/0/then/properties/listed'),
        ('schema/record.schema.json', '/allOf/1/if'),
        ('schema/record.schema.json', '/allOf/1/then'),
        ('schema/record.schema.json', '/allOf/1/then/properties/listed'),
        ('schema/record.schema.json', '/$defs/listed/properties/masks/oneOf/1/properties/marked/items/if'),
        ('schema/record.schema.json', '/$defs/listed/properties/masks/oneOf/1/properties/marked/items/then'),
        ('schema/record.schema.json', '/$defs/listed/properties/masks/oneOf/1/properties/marked/items/else'),
    })

    for name, pointer in open_objects | fragments | arbitrary_values:
        resolve_site(name, pointer)

    schema_sites = set()
    def check_objects(node, name, path=""):
        if node is None:
            return
        schema_sites.add((name, path))
        constraining = set("""
            type const enum pattern minLength maxLength format
            minimum maximum exclusiveMinimum exclusiveMaximum multipleOf
            minItems maxItems uniqueItems items prefixItems contains
            minProperties maxProperties required properties patternProperties
            additionalProperties propertyNames $ref allOf anyOf oneOf not if then else
        """.split())
        if isinstance(node, dict) and not set(node).intersection(constraining):
            raise Error(f"unconstrained schema: {name} {path}")
        if node is True and (name, path) not in arbitrary_values:
            raise Error(f"unconstrained schema: {name} {path}")
        if isinstance(node, dict):
            site = (name, path)
            if node.get("type") == "object" or "properties" in node:
                if site not in open_objects | fragments and node.get("additionalProperties") is not False:
                    raise Error(f"open object: {name} {path}")
                optional = set()
                if site in fragments:
                    optional = set(node.get("properties", {}))
                # C29: these case inputs are optional; all earlier inputs remain required.
                if site == ("schema/case.schema.json", "/properties/input"):
                    optional.update({"agent", "agent_script", "steering_cap", "trial_store"})
                # C5, C10, C25: steering is conditional at these document roots.
                if path == "" and name in {"schema/subject-file.schema.json", "schema/stated-plan.schema.json",
                                           "schema/record.schema.json", "schema/json-report.schema.json"}:
                    optional.add("steering")
                    if name == "schema/subject-file.schema.json":
                        optional.update({"config_paths", "comment"})
                # C15: only steering approvals carry a steering cap.
                if site == ("schema/record.schema.json", "/$defs/live/properties/approval/oneOf/1"):
                    optional.add("steering_cap")
                # QS13, QP15, QP21, QL12: optional declaration members at exact sites.
                optional_sites = {
                    ("schema/case.schema.json", "/$defs/host"): {"home_inspection"},
                    ("schema/subject-file.schema.json", "/$defs/command"): {'probe_opt_outs', 'rows', 'refusal', 'changes_remote', 'takes_arguments'},
                    ("schema/subject-file.schema.json", "/$defs/refusal"): {'env', 'read_back', 'text', 'preview'},
                    ("schema/subject-file.schema.json", "/$defs/command/properties/probe_opt_outs"): {'unknown_flag', 'long_argument'},
                    ("schema/subject-file.schema.json", "/$defs/command_rows/oneOf/1"): {'live', 'offline', 'store'},
                    ("schema/subject-file.schema.json", "/$defs/live_command"): {'calls', 'must_not_run', 'cost_per_call'},
                    ("schema/subject-file.schema.json", "/$defs/tool"): {'arguments', 'rows', 'budget_seconds', 'cost_per_call', 'destructive', 'must_not_run', 'calls'},
                    ("schema/behaviour.schema.json", "/$defs/key/oneOf/0"): {"refusal", "stdin"},
                    # QS7, QS13, QE2, QL55: optional members collection 1.5 adds.
                    ("schema/subject-file.schema.json", "/$defs/offline"): {"stdin"},
                    ("schema/subject-file.schema.json", "/$defs/row_location"): {"may_be_empty", "single_record"},
                    ("schema/subject-file.schema.json", "/$defs/tool_row_location"): {"may_be_empty", "item"},
                    ("schema/recording-set.schema.json", "/$defs/exchange"): {"masks"},
                    ("schema/recording-set.schema.json", "/$defs/exchange_bound"): {"masks"},
                    **{("schema/baseline.schema.json", "/properties/preimages/additionalProperties/properties/parameters/anyOf/" + site):
                       {"stdin", "text", "preview"} if site == "8" else {"stdin"}
                       for site in ("2", "3", "4/properties/commands/items", "6", "7", "8", "9", "10", "11")},
                    # QE24, QT6: causes are conditional on the offline expected output.
                    ("schema/case.schema.json", "/$defs/judge_expect"): {"causes"},
                }
                optional.update(optional_sites.get(site, set()))
                missing = set(node.get("properties", {})) - set(node.get("required", [])) - optional
                if missing:
                    raise Error(f"properties not required: {name} {path}: {sorted(missing)}")
            for key in ("properties", "$defs", "patternProperties"):
                for key_name, child in node.get(key, {}).items():
                    check_objects(child, name, path + "/" + key + "/" + key_name)
            for key in ("additionalProperties", "items", "propertyNames", "if", "then", "else", "not", "contains"):
                check_objects(node.get(key), name, path + "/" + key)
            for key in ("allOf", "anyOf", "oneOf", "prefixItems"):
                for index, child in enumerate(node.get(key, [])):
                    check_objects(child, name, path + "/" + key + "/" + str(index))

    def check_refs(node, resolver):
        if isinstance(node, dict):
            if "$ref" in node:
                resolver.lookup(node["$ref"])
            for child in node.values():
                check_refs(child, resolver)
        elif isinstance(node, list):
            for child in node:
                check_refs(child, resolver)

    for name, (schema, uri) in schemas.items():
        if name not in ("schema/judge-input.schema.json", "schema/judge-output.schema.json"):
            check_keywords(schema)
            check_objects(schema, name)
        check_refs(schema, registry.resolver(uri))

    def validator(schema, resolver):
        return jsonschema.Draft202012Validator(schema, registry=registry, _resolver=resolver)

    def parts(schema, resolver, value):
        if not isinstance(schema, dict):
            return [(schema, resolver)]
        result = [(schema, resolver)]
        if "$ref" in schema:
            resolved = resolver.lookup(schema["$ref"])
            result += parts(resolved.contents, resolved.resolver, value)
        for key in ("allOf", "anyOf", "oneOf"):
            for branch in schema.get(key, []):
                if key == "allOf" or validator(branch, resolver).is_valid(value):
                    result += parts(branch, resolver, value)
        if "if" in schema:
            branch = "then" if validator(schema["if"], resolver).is_valid(value) else "else"
            if branch in schema:
                result += parts(schema[branch], resolver, value)
        return result

    def locations(value, constraints, path=()):
        expanded = [part for schema, resolver in constraints for part in parts(schema, resolver, value)]
        judge_subtree = any(isinstance(s, dict) and s.get("$ref", "").split("#")[0] in
                            ("judge-input.schema.json", "judge-output.schema.json") for s, _ in expanded)
        yield path, value, expanded, constraints
        if judge_subtree:
            for kind in counts:
                counts[kind]["skipped: judge subtree"] += 1
            return
        children = value.items() if isinstance(value, dict) else enumerate(value) if isinstance(value, list) else []
        for key, child in children:
            selected = []
            for schema, resolver in expanded:
                if not isinstance(schema, dict):
                    continue
                if isinstance(value, dict):
                    properties = schema.get("properties", {})
                    matches = [v for pattern, v in schema.get("patternProperties", {}).items() if re.search(pattern, key)]
                    if key in properties:
                        matches.append(properties[key])
                    if not matches:
                        matches.append(schema.get("additionalProperties", True))
                    selected.extend((v, resolver) for v in matches)
                else:
                    prefix = schema.get("prefixItems", [])
                    selected.append((prefix[key] if key < len(prefix) else schema.get("items", True), resolver))
            yield from locations(child, selected, path + (key,))

    def type_allowed(schema, candidate, resolver):
        if not isinstance(schema, dict):
            return bool(schema)
        if "$ref" in schema:
            resolved = resolver.lookup(schema["$ref"])
            if not type_allowed(resolved.contents, candidate, resolved.resolver):
                return False
        for key in ("allOf", "anyOf", "oneOf"):
            if key in schema:
                allowed = [type_allowed(branch, candidate, resolver) for branch in schema[key]]
                if not (all(allowed) if key == "allOf" else any(allowed)):
                    return False
        checker = jsonschema.Draft202012Validator.TYPE_CHECKER
        if "type" in schema:
            types = schema["type"] if isinstance(schema["type"], list) else [schema["type"]]
            return any(checker.is_type(candidate, kind) for kind in types)
        if "const" in schema or "enum" in schema:
            values = schema.get("enum", [schema.get("const")])
            kinds = ("null", "boolean", "object", "array", "string", "number")
            return any(checker.is_type(candidate, kind) and any(checker.is_type(v, kind) for v in values) for kind in kinds)
        return True

    reached = {
        # QE23's json-report-03 exercises non-null cause through the external record reference.
        ("schema/record.schema.json", "/$defs/standing/properties/cause/oneOf/0"),
    }
    # C24 and C10: negation and scope membership constrain the value they inspect.
    def cover(value, node, name, pointer=""):
        reached.add((name, pointer))
        if not isinstance(node, dict):
            return
        if "$ref" in node:
            ref = node["$ref"]
            if ref.startswith("#/"):
                target = ref[1:]
                cover(value, resolve_site(name, target), name, target)
            # External references delegate to the judge; no kit coverage there.
        for key in ("allOf", "anyOf", "oneOf"):
            for index, branch in enumerate(node.get(key, [])):
                if key == "allOf" or validator(branch, registry.resolver(schemas[name][1])).is_valid(value):
                    cover(value, branch, name, pointer + f"/{key}/{index}")
        if "if" in node:
            cover(value, node["if"], name, pointer + "/if")
            branch = "then" if validator(node["if"], registry.resolver(schemas[name][1])).is_valid(value) else "else"
            if branch in node:
                cover(value, node[branch], name, pointer + "/" + branch)
        if "not" in node:
            cover(value, node["not"], name, pointer + "/not")
        if isinstance(value, list) and "contains" in node:
            for child in value:
                cover(child, node["contains"], name, pointer + "/contains")
        if isinstance(value, dict):
            if node.get("additionalProperties") is False:
                reached.add((name, pointer + "/additionalProperties"))
            for key, child in value.items():
                escaped = key.replace("~", "~0").replace("/", "~1")
                if key in node.get("properties", {}):
                    cover(child, node["properties"][key], name, pointer + "/properties/" + escaped)
                matches = [(pattern, branch) for pattern, branch in node.get("patternProperties", {}).items()
                           if re.search(pattern, key)]
                for pattern, branch in matches:
                    escaped_pattern = pattern.replace("~", "~0").replace("/", "~1")
                    cover(child, branch, name, pointer + "/patternProperties/" + escaped_pattern)
                if key not in node.get("properties", {}) and not matches and "additionalProperties" in node:
                    cover(child, node["additionalProperties"], name, pointer + "/additionalProperties")
                if "propertyNames" in node:
                    cover(key, node["propertyNames"], name, pointer + "/propertyNames")
        if isinstance(value, list):
            prefix = node.get("prefixItems", [])
            for index, child in enumerate(value):
                if index < len(prefix):
                    cover(child, prefix[index], name, pointer + f"/prefixItems/{index}")
                elif "items" in node:
                    cover(child, node["items"], name, pointer + "/items")

    open_object_ids = {id(resolve_site(name, pointer)) for name, pointer in open_objects}
    # C29: exercise each lock and agent seam in every existing live input shape.
    for kind in ("live", "live_plan_only", "live_unset"):
        name = "schema/case.schema.json"
        pointer = f"/$defs/{kind}/properties/seams/items"
        node = resolve_site(name, pointer)
        for seam, value in (("subject-lock", "held"), ("subject-lock", "stale"), ("live-agent", "none")):
            witness = {"name": seam, "value": value}
            validator(node, registry.resolver(schemas[name][1])).validate(witness)
            cover(witness, node, name, pointer)

    # Clock examples exercise exact UTC spelling and calendar validity in every live shape.
    for kind in ("live", "live_plan_only", "live_unset"):
        name = "schema/case.schema.json"
        pointer = f"/$defs/{kind}/properties/seams/items"
        node = resolve_site(name, pointer)
        check = validator(node, registry.resolver(schemas[name][1]))
        for value in ("2026-12-13T00:00:00Z", "2000-02-29T23:59:59Z"):
            witness = {"name": "clock", "value": value}
            check.validate(witness)
            cover(witness, node, name, pointer)
        for value in ("1900-02-29T00:00:00Z", "2026-04-31T00:00:00Z",
                      "2026-12-13T00:00:00+00:00", "2026-12-13t00:00:00z",
                      "2026-12-13T00:00:00.0Z", "2026-12-13T00:00:00Z\n"):
            if check.is_valid({"name": "clock", "value": value}):
                raise Error("accepted invalid clock example: " + repr(value))

    def table_causes(filename, clause):
        """Read the cause column of one binding clause's table."""
        text = read((offline_root if clause == "QE24" and offline_root is not None else root) / filename).decode("utf-8")
        section = text.split("- **" + clause + ".", 1)[1].split("\n- **", 1)[0]
        rows = re.findall(r"^  \| `([a-z_]+)` \|(.*)$", section, re.MULTILINE)
        # A cause whose rule is a QL clause arises only in a live or replay grade.
        causes = {cause for cause, rest in rows
                  if clause != "QE24" or not rest.split("|")[1].strip().startswith("QL")}
        if not causes:
            raise Error("no causes in " + filename + " " + clause)
        return causes

    cause_tables = (
        # QL40: stored and expected live causes use the same closed table.
        ("live-and-replay.md", "QL40", "schema/record.schema.json",
         "/$defs/live/properties/causes/items/properties/cause/enum"),
        ("live-and-replay.md", "QL40", "schema/case.schema.json",
         "/$defs/live_expect/properties/causes/items/properties/cause/enum"),
        # QE24, QT6: offline expectations use the generated rules' closed causes.
        ("collection-contract.md", "QE24", "schema/case.schema.json",
         "/$defs/judge_expect/properties/causes/items/properties/cause/enum"),
    )
    cause_failures = []
    for filename, clause, name, pointer in cause_tables:
        table = table_causes(filename, clause)
        allowed = set(resolve_site(name, pointer))
        if table != allowed:
            cause_failures.append(
                f"{filename} {clause} differs from {name} {pointer}: "
                f"missing from enum {sorted(table - allowed)}, "
                f"absent from table {sorted(allowed - table)}")

    # QT6: the tags of `covers` are those the tables name, so a missing tag cannot hide a missing case.
    pattern = resolve_site("schema/case.schema.json", "/properties/covers/items/pattern")
    tags = {t.replace("\\", "") for t in pattern.removeprefix("^(?:").removesuffix(")$").split("|")}
    contract = read(root / "collection-contract.md").decode("utf-8")
    live_text = read(root / "live-and-replay.md").decode("utf-8")
    ql69 = live_text.split("- **QL69.", 1)[1].split("\n- **", 1)[0]
    ql69_rows = re.findall(r"^    \| [^|]*\(`([a-z]+)`\) \|", ql69, re.MULTILINE)
    ql70_row = re.search(r"^    \| QL70 \| `row:QL70\.<name>` \| (.*) \|$", contract, re.MULTILINE)
    if not ql69_rows or ql70_row is None:
        raise Error("no QL69 or QL70 tags in the text")
    wanted = {"row:QL69." + n for n in ql69_rows} | {"row:QL70." + n for n in re.findall(r"`([a-z_]+)`", ql70_row[1])}
    wanted |= {"cause:" + c for filename, clause, _, _ in cause_tables for c in table_causes(filename, clause)}
    present = {t for t in tags if t.startswith(("row:QL69.", "row:QL70.", "cause:"))}
    if present != wanted:
        cause_failures.append(f"covers tags differ from the tables: missing {sorted(wanted - present)}, "
                              f"unknown {sorted(present - wanted)}")

    # C29: added coverage examples extend the existing numeric example sequence.
    counts = {kind: Counter() for kind in ("unknown_field", "wrong_type", "missing_required", "forbidden_member")}
    failures = cause_failures
    examples = sorted((root / "examples").iterdir())
    seen = set()
    if not examples:
        raise Error("no examples")
    invalid_rejected = 0
    for path in examples:
        if path.name == "invalid":
            if not path.is_dir():
                raise Error("invalid examples is not a directory")
            for invalid in sorted(path.iterdir()):
                match = re.fullmatch(r"(subject-file|record|baseline|case|behaviour|named-list|promotion-log|promotion-fixture|json-report|suite-manifest|census-catalog|recording-set|stated-plan)-(Q[SHODPAETRL][0-9]+)-[0-9]{2,}\.json", invalid.name)
                if not match or not invalid.is_file():
                    raise Error("unexpected invalid example: " + invalid.name)
                schema, uri = schemas["schema/" + match[1] + ".schema.json"]
                document = load(read(invalid))
                if validator(schema, registry.resolver(uri)).is_valid(document):
                    failures.append("accepted invalid example: " + invalid.name)
                else:
                    invalid_rejected += 1
            continue
        if path.name == "subject-file.json":
            name = "subject-file.schema.json"
        else:
            match = re.fullmatch(r"(subject-file|record|baseline|case|behaviour|named-list|promotion-log|promotion-fixture|json-report|suite-manifest|census-catalog|recording-set|stated-plan)-[0-9]{2,}\.json", path.name)
            if not match:
                raise Error("unexpected example: " + path.name)
            name = match[1] + ".schema.json"
        seen.add(name)
        schema, uri = schemas["schema/" + name]
        value = load(read(path))
        if name == "subject-file.schema.json":
            failures.extend(path.name + ": " + problem for problem in live_command_errors(value))
        checks = [(value, schema, uri, path.name)]
        if path.name == "subject-file.json":
            # QS16's nonempty config path uses a literal schema witness, since
            # no copied 1.5 example could carry a version 1.5 declaration.
            configured = copy.deepcopy(value)
            configured["subject_file_version"] = "1.5"
            configured["config_paths"] = [".config/synthetic"]
            checks.append((configured, schema, uri, "QS16-config-path"))
        if path.name.startswith("record-"):
            judge_schema, judge_uri = schemas["schema/judge-input.schema.json"]
            checks.append((value["judge_input"], judge_schema, judge_uri, path.name + "/judge_input"))
        for document, schema, uri, label in checks:
            resolver = registry.resolver(uri)
            check = validator(schema, resolver)
            check.validate(document)
            if label.endswith("/judge_input"):
                continue
            cover(document, schema, "schema/" + name)
            for location, original, constraints, raw_constraints in locations(document, [(schema, resolver)]):
                proposals = []
                wrong = next((v for v in (None, False, 0, 0.5, "wrong", [], {})
                              if any(not type_allowed(s, v, r) for s, r in raw_constraints)), ...)
                if wrong is ...:
                    if all(s is True for s, _ in raw_constraints):
                        counts["wrong_type"]["skipped: any JSON value"] += 1
                    else:
                        failures.append(f"unconstrained type: {label} {location}")
                else:
                    proposals.append(("wrong_type", wrong))
                if isinstance(original, dict):
                    closed = any(isinstance(s, dict) and s.get("additionalProperties") is False for s, _ in constraints)
                    if closed:
                        unknown = "__draft_unknown__"
                        while unknown in original:
                            unknown += "_"
                        proposals.append(("unknown_field", dict(original, **{unknown: None})))
                    else:
                        if any(isinstance(s, dict) and ("additionalProperties" in s or id(s) in open_object_ids)
                               for s, _ in constraints):
                            counts["unknown_field"]["skipped: open object/map"] += 1
                        elif all(s is True for s, _ in constraints):
                            # An arbitrary literal owns no object schema.
                            counts["unknown_field"]["skipped: open object/map"] += 1
                        else:
                            failures.append(f"missing additionalProperties: {label} {location}")
                    # C5, C10, C15: absent steering members are forbidden outside their scope.
                    forbidden = {key for s, _ in constraints if isinstance(s, dict)
                                 for key, rule in s.get("properties", {}).items() if rule is False}
                    for key in sorted(forbidden - original.keys()):
                        proposals.append(("forbidden_member", dict(original, **{key: {}})))
                    required = sorted({k for s, _ in constraints if isinstance(s, dict) for k in s.get("required", [])})
                    if required:
                        for missing in required:
                            replacement = {k: v for k, v in original.items() if k != missing}
                            # Removing a discriminator can select another valid union branch.
                            if all(validator(s, r).is_valid(replacement) for s, r in raw_constraints):
                                counts["missing_required"]["skipped: valid alternative branch"] += 1
                            else:
                                proposals.append(("missing_required", replacement))
                    else:
                        counts["missing_required"]["skipped: no required fields"] += 1
                for kind, replacement in proposals:
                    mutant = copy.deepcopy(document)
                    if location:
                        parent = mutant
                        for key in location[:-1]:
                            parent = parent[key]
                        parent[location[-1]] = replacement
                    else:
                        mutant = replacement
                    counts[kind]["made"] += 1
                    if not check.is_valid(mutant):
                        counts[kind]["rejected"] += 1
                        if kind == "forbidden_member":
                            cover(mutant, schema, "schema/" + name)
                    else:
                        failures.append(f"accepted {kind} mutant: {label} {location}")
    failures.extend(plan_derivation(root / "examples"))
    if seen != {Path(name).name for name in schemas if name.endswith(".schema.json") and Path(name).name not in ("judge-input.schema.json", "judge-output.schema.json")}:
        raise Error("missing example for a kit schema")
    unreached = sorted(schema_sites - reached)
    for name, pointer in unreached:
        failures.append(f"unreached subschema: {name} {pointer}")
    print(f"invalid examples: rejected={invalid_rejected}")
    print(f"coverage: reached={len(schema_sites & reached)} total={len(schema_sites)} unreached={len(unreached)}")
    for kind, count in counts.items():
        print(f"{kind}: made={count['made']} rejected={count['rejected']}; " + "; ".join(f"{why}={n}" for why, n in sorted(count.items()) if why.startswith("skipped:")))
    for failure in failures:
        print(failure, file=sys.stderr)
    print("Limit: widened types or bounds at kit-owned sites are not detected; judge-mapped enums are checked by the Go test.")
    if not failures:
        print("draft: passed")
    return int(bool(failures))


def first_pointer(expected, actual, path=""):
    """Find the first differing JSON Pointer, keeping numeric values exact."""
    from decimal import Decimal
    numeric = (int, float, Decimal)
    if isinstance(expected, numeric) and not isinstance(expected, bool) and isinstance(actual, numeric) and not isinstance(actual, bool):
        return None if Decimal(str(expected)) == Decimal(str(actual)) else path
    if type(expected) is not type(actual):
        return path
    if isinstance(expected, dict):
        for key in sorted(set(expected) | set(actual)):
            pointer = path + "/" + key.replace("~", "~0").replace("/", "~1")
            if key not in expected or key not in actual:
                return pointer
            difference = first_pointer(expected[key], actual[key], pointer)
            if difference is not None:
                return difference
        return None
    if isinstance(expected, list):
        for index, (left, right) in enumerate(zip(expected, actual)):
            difference = first_pointer(left, right, path + "/" + str(index))
            if difference is not None:
                return difference
        return None if len(expected) == len(actual) else path + "/" + str(min(len(expected), len(actual)))
    return None if expected == actual else path


def live_command_errors(subject):
    """QL12 applies to live declarations even when a case grades offline."""
    live = subject.get("live")
    if not isinstance(live, dict):
        return []
    declared = {tuple(c["words"]) for c in subject["commands"]}
    seen = set()
    errors = []
    for entry in live["commands"]:
        words = tuple(entry["words"])
        if words not in declared:
            errors.append("QL12: live command is not declared: " + repr(list(words)))
        if words in seen:
            errors.append("QL12: duplicate live command: " + repr(list(words)))
        seen.add(words)
    mcp = live.get("mcp")
    tools = mcp.get("tools", []) if isinstance(mcp, dict) else []
    seen_tools = set()
    for tool in tools:
        if tool["name"] in seen_tools:
            errors.append("QL12: duplicate live tool: " + tool["name"])
        seen_tools.add(tool["name"])
    def valid_range(value, floor):
        return (isinstance(value, dict) and set(value) == {'min', 'max'}
                and type(value['min']) is int and type(value['max']) is int
                and 0 <= value['min'] <= value['max'] <= 65536
                and value['max'] >= floor)

    if isinstance(mcp, dict) and 'placeholder' not in mcp and not valid_range(mcp.get('calls_per_start'), 0):
        errors.append('QL13: invalid calls_per_start range')
    for entry in live["commands"] + tools:
        label = entry["name"] if "name" in entry else repr(entry["words"])
        if "must_not_run" in entry and entry.get("remote_effect") != "none":
            errors.append("QL12: must_not_run has remote effect: " + label)
        if entry.get("destructive") is True and entry.get("remote_effect") != "writes":
            errors.append("QL12: destructive tool is not a writer: " + label)
        required = ["calls", "cost_per_call"]
        if "name" in entry:
            required += ["arguments", "budget_seconds"]
        if "must_not_run" not in entry:
            for member in required:
                if member not in entry:
                    errors.append("QL12: runnable entry lacks " + member + ": " + label)
        calls = entry.get("calls")
        if (isinstance(calls, dict) and type(calls.get("min")) is int
                and type(calls.get("max")) is int and calls["min"] > calls["max"]):
            errors.append("QL12: calls.min exceeds calls.max: " + label)
        elif calls is not None and not (isinstance(calls, dict) and 'placeholder' in calls) and not valid_range(calls, 1):
            errors.append('QL12: invalid calls range: ' + label)
        if entry.get("remote_effect") == "none":
            safety = entry.get("remote_safe")
            if safety is not None and not isinstance(safety, dict):
                errors.append("QL12: read remote_safe is not null: " + label)
            if entry.get("per_grade_arg") is not None:
                errors.append("QL12: read has per_grade_arg: " + label)
        if entry.get("remote_effect") == "writes" and entry.get("store_only_args") is not None:
            errors.append("QL12: writer has store_only_args: " + label)
        if entry.get("remote_effect") == "writes" and entry.get("remote_safe") is None:
            errors.append("QL12: writer remote_safe is null: " + label)
    budget = mcp.get("output_budget") if isinstance(mcp, dict) else None
    if isinstance(budget, dict) and "tool" in budget:
        if budget["tool"] not in {tool["name"] for tool in tools}:
            errors.append("QL48: output budget tool is not declared: " + budget["tool"])
    return errors


def case_agent_script(directory, case):
    """Check the case-local script and its expected plan binding."""
    script = case["input"].get("agent_script")
    if script is None:
        return
    if Path(script).name != script:
        raise Error("case agent script must be a filename")
    live = case["input"].get("live")
    if live is not None and live["plan"] is not None:
        plan = load(read(directory / live["plan"]))
        if plan["steering"]["agent_script"] != hashlib.sha256(read(directory / script)).hexdigest():
            raise Error(case["id"] + ": agent script digest differs from plan")


def collection_cases(root, cases_root, command, timeout, mode=None):
    """Validate collection cases and check only their judge-facing contract."""
    from decimal import Decimal
    from referencing import Registry, Resource
    schemas = {path.name: load(read(path)) for path in (root / "schema").glob("*.json")}
    registry = Registry().with_resources((name, Resource.from_contents(schema)) for name, schema in schemas.items())

    def validate(value, name, case_id=None):
        try:
            jsonschema.Draft202012Validator(schemas[name], registry=registry).validate(value)
        except jsonschema.ValidationError as exc:
            if case_id is not None:
                pointer = "".join("/" + str(part).replace("~", "~0").replace("/", "~1")
                                  for part in exc.absolute_path)
                raise Error(f"{case_id}: {name} at {pointer}: {exc.message}") from exc
            raise Error(name + ": " + exc.message) from exc

    cases = []
    ids = set()
    for directory in sorted(cases_root.iterdir()):
        if directory.is_symlink() or not directory.is_dir():
            raise Error("unexpected case file: " + directory.name)
        case = load(read(directory / "case.json"))
        is_live = case["input"].get("mode") in ("live", "replay")
        if mode == "offline" and is_live:
            continue
        if mode == "live-replay" and not is_live:
            raise Error("offline case in current folder: " + directory.name)
        validate(case, "case.schema.json")
        if case["id"] != directory.name or case["id"] in ids:
            raise Error("case id differs from directory or is duplicate: " + case["id"])
        ids.add(case["id"])
        # Link and named-pipe fixtures are descriptions for assembly, not
        # files stored in a case directory. Never add their paths to allowed.
        allowed = {"case.json", case["input"]["subject_file"]}
        script = case["input"].get("agent_script")
        case_agent_script(directory, case)
        if script is not None:
            allowed.add(script)
        if case["input"]["baseline"] is not None:
            allowed.add(case["input"]["baseline"])
        # A live or replay case may hold its stated-plan file (QT6). The live
        # comparisons belong to the repository's corpus runner, not this one.
        live = case["input"].get("live")
        if live is not None and live["plan"] is not None:
            allowed.add(live["plan"])
        if case["kind"] == "judge-checked":
            allowed.update(("input.json", "preimages.json"))
        if any(Path(name).name != name for name in allowed):
            raise Error("case file must be a filename")
        for path in directory.iterdir():
            if path.name not in allowed or path.is_symlink() or not path.is_file():
                raise Error("unexpected case file: " + path.name)
        if {path.name for path in directory.iterdir()} != allowed:
            raise Error("missing case file: " + case["id"])
        if case["kind"] == "judge-checked":
            validate(load(read(directory / case["input"]["subject_file"])),
                     "subject-file.schema.json", case["id"])
            validate(load(read(directory / "input.json", INPUT_LIMIT)), "judge-input.schema.json")
        # Declaration integrity is independent of kind and expected exit code.
        # A subject file that is not valid JSON (case-100's duplicate key) is
        # refused before QL12 can apply, so it has no live section to check.
        try:
            subject = load(read(directory / case["input"]["subject_file"]))
        except (Error, ValueError):
            subject = None
        # A subject-file refusal deliberately supplies an invalid declaration.
        # Like an unreadable subject, it is not an accepted-input control.
        refused_rule = case['expect'].get('rule') if case['expect']['exit_code'] == 2 else None
        problems = live_command_errors(subject) if isinstance(subject, dict) and refused_rule != 'QL20' else []
        # A case that expects QL12's refusal must break QL12: across members, checked
        # above, or in one member's shape, checked by the schema.
        if refused_rule == 'QL12' and isinstance(subject, dict):
            if not any(problem.startswith('QL12: ') for problem in problems):
                try:
                    validate(subject, "subject-file.schema.json")
                except Error:
                    pass
                else:
                    raise Error(case["id"] + ": expects QL12's refusal, but its declarations are valid")
            problems = [problem for problem in problems if not problem.startswith('QL12: ')]
        if problems:
            raise Error(case["id"] + ": " + "; ".join(problems))
        cases.append((directory, case))
    checked = failed = unchecked = 0
    for directory, case in cases:
        if case["kind"] == "derivation-only":
            unchecked += 1
            continue
        checked += 1
        data = read(directory / "input.json", INPUT_LIMIT)
        runs = [execute(command, data, timeout, binary=True) for _ in range(2)]
        # execute returns bounded raw bytes and status, as in the judge runner.
        reasons = []
        if any(runs[0][key] != runs[1][key] for key in ("raw", "exit_code")):
            reasons.append("non-deterministic judge output or exit code")
        raw, status, problem = (runs[0][key] for key in ("raw", "exit_code", "problem"))
        if problem:
            reasons.append(problem)
        else:
            try:
                output = load(raw)
                validate(output, "judge-output.schema.json")
                expected = json.loads(read(directory / "case.json"), parse_float=Decimal, parse_int=Decimal)["expect"]["judge_output"]
                actual = json.loads(raw, parse_float=Decimal, parse_int=Decimal)
                pointer = first_pointer(expected, actual)
                if pointer is not None:
                    reasons.append("JSON differs at " + (pointer or "/"))
            except (Error, ValueError) as exc:
                reasons.append(str(exc))
            # A run a relay's end ended exits 70 whatever the verdict (QL36); the
            # judge's own exit is then judge_exit_code, and the engine's 70 is the
            # repository's corpus runner's comparison (QT6).
            expected_exit = case["expect"].get("judge_exit_code", case["expect"]["exit_code"])
            if status != expected_exit:
                reasons.append("exit code differs at /" + ("judge_exit_code" if "judge_exit_code" in case["expect"] else "exit_code"))
        if reasons:
            failed += 1
            print(case["id"] + ": " + "; ".join(reasons))
    print(f"{checked} judge-checked: {checked - failed} passed, {failed} failed; {unchecked} derivation-only unchecked; behaviour-to-record unchecked for all {checked + unchecked}")
    return int(failed > 0 or not cases)
