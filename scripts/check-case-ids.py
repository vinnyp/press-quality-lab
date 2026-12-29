"""Cross-check case preimages, seeds and observed streams against recordings."""
import argparse
import base64
import importlib.util
from pathlib import Path
import sys

_spec = importlib.util.spec_from_file_location("collection_ids", Path(__file__).with_name("collection_ids.py"))
ids = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ids)


FLAG = "--pql-no-such-flag-7b3e"


def key(preimage, invocation=None):
    stdin = preimage.get("parameters", {}).get("stdin") if invocation is None or invocation is preimage else invocation.get("stdin")
    invocation = preimage if invocation is None else invocation
    result = dict(words=invocation["words"], offline_args=invocation["offline_args"], env=sorted(invocation["env"], key=lambda name: name.encode("utf-8")), runbook=preimage["runbook"], step=preimage["step"], computation=None, home="runbook" if preimage["runbook"] is not None else "planted" if preimage["probe"] == "planted_secret" else "seed")
    if stdin is not None:
        # QT5: the key of an invocation that gets a declared standard input holds its digest.
        result["stdin"] = stdin
    return result


def discovery_keys(recording, first_only=False, status=None):
    """Walk the recorded help tree in QD2 order, without running a subject."""
    found = []

    stopped = False

    def walk(words):
        nonlocal stopped
        if stopped:
            return
        if len(words) > 64 or len(found) >= 4096:
            stopped = True
            if status is not None:
                status["bounded"] = True
            return
        invocation_key = dict(words=words + ["--help"], offline_args=[], env=[], runbook=None, step=None, computation=None, home="empty")
        matches = [entry for entry in recording["invocations"] if entry["key"] == invocation_key]
        if len(matches) != 1:
            raise ValueError("cannot decide discovery invocation: " + ids.canon(invocation_key))
        found.append(invocation_key)
        if first_only:
            return
        run = matches[0]["confined"][0]
        if not run["markers"]["confinement"] or run["markers"]["could_not_start"]:
            return
        stream = run["stdout"] if run["stdout"]["bytes"] else run["stderr"]
        if stream["cut"]:
            raise ValueError("cannot decide discovery order from truncated help")
        text = base64.b64decode(stream["kept"], validate=True).decode("utf-8", errors="surrogateescape") if stream.get("kept") is not None else stream["head"]
        if stream["bytes"] > len(text.encode("utf-8", errors="surrogateescape")):
            raise ValueError("cannot decide discovery order from truncated help")
        section = False
        for line in text.splitlines():
            if not line or not line.startswith(" "):
                section = line in ("COMMANDS:", "Commands:", "SUBCOMMANDS:") or line.endswith(" Commands:")
            elif section:
                pieces = line.split(None, 1)
                if not pieces:
                    continue
                command = pieces[0].removesuffix(",")
                description = pieces[1] if len(pieces) == 2 else ""
                if command not in ("help", "completion") and not description.startswith(("(hidden)", "[hidden]", "HIDDEN")):
                    # E-34 is fixed across hosts and paths; include --help and every ancestor.
                    try:
                        size = sum(len(word.encode("utf-8")) + 1 for word in words + [command, "--help"])
                        valid = "\0" not in command and size <= 131072
                    except UnicodeEncodeError:
                        valid = False
                    if not valid:
                        if status is not None:
                            status["unreadable"] = True
                        continue
                    walk(words + [command])
                    if stopped:
                        return

    walk([])
    return found


def gate_failed(host):
    system = host.get("system", {})
    return (system.get("kind", "macos") != "macos" or
            system.get("arch", "arm64") != "arm64" or
            any(not variant["applied"] for variant in host.get("variants", {}).values()) or
            host.get("self_test") == "failed")


def refusal_keys(preimage):
    """QP20: the key of each run of a refusal check, by role. The five read-back runs are made only
    when `read_back` is declared."""
    parameters = preimage["parameters"]
    words, args, confirm = preimage["words"], parameters["args"], parameters["confirm"]

    def make(call_words, role):
        return dict(words=call_words, offline_args=[], env=[], runbook=None, step=None, computation=None, home="seed",
                    refusal=dict(command=words, env=parameters["env"], role=role))
    confirmed = (words + confirm["args"] + args) if confirm["position"] == "after_words" else (words + args + confirm["args"])
    keys = {"unconfirmed": make(words + args, "unconfirmed"), "flag": make(words + [FLAG] + args, "flag"),
            "confirmed": make(confirmed, "confirmed")}
    read_back = parameters["read_back"]
    if read_back is not None:
        for role in ("read_first", "read_refused", "read_confirmed", "read_last", "read_repeat"):
            keys[role] = make(read_back["words"] + read_back["args"], role)
    return keys


def refusal_stopped(preimage, host, recording):
    if gate_failed(host) or host.get("confinement", {}).get("applied") is False:
        return True
    keys = refusal_keys(preimage)
    # Only a run preceding the confirmed call can prevent that call from starting.
    earlier = [keys[role] for role in ("read_first", "unconfirmed", "read_refused", "flag") if role in keys]
    return any((not entry["confined"][0]["markers"]["confinement"] or
                entry["confined"][0]["end"].get("by") == "before_marker")
               for entry in (recording or {}).get("invocations", []) if entry["key"] in earlier)


def check_refusal_invocations(preimage, host, recording, invocations):
    if preimage["probe"] != "refusal":
        return
    if refusal_stopped(preimage, host, recording):
        keys = refusal_keys(preimage)
        if any(keys[role] in invocations for role in ("confirmed", "read_confirmed") if role in keys):
            raise ValueError("confirmed invocation after confinement failure")
    else:
        keys = refusal_keys(preimage)
        if any(keys[role] not in invocations for role in ("confirmed", "read_confirmed") if role in keys):
            raise ValueError("implied invocation not in case: confirmed invocation")


def invocation_tier(probe, invocation, subject, scripted):
    if scripted:
        return "scripted"
    offline = False
    if invocation is not None and probe not in ("discovery", "refusal"):
        commands = [c for c in subject["commands"] if invocation["words"][:len(c["words"])] == c["words"]]
        command = max(commands, key=lambda c: len(c["words"]), default={"words": []})
        offline = any(command["words"] in setting["applies_to"] for setting in subject["offline"])
    return "offline" if offline else "live"


def implied_keys(preimage, host, recording=None):
    """The invocations a check implies beyond its own targets (QT6): the ordinary run of a command with a
    check of QP16 to QP18, and every run QP20 gives a refusal check. The confirmed call, and the read-back after
    it, are never started once QO1 has decided a run."""
    probe = preimage["probe"]
    if probe in ("unknown_flag", "flag_named", "long_argument"):
        return [key(preimage)]
    if probe == "refusal":
        stopped = refusal_stopped(preimage, host, recording)
        return [k for role, k in refusal_keys(preimage).items() if not (stopped and role in ("confirmed", "read_confirmed"))]
    return []


def target_keys(preimage, evidence, recording, host, binary):
    probe = preimage["probe"]
    if probe == "discovery":
        first_only = (gate_failed(host) or isinstance(binary, dict) or
                      host.get("confinement", {}).get("applied") is False or
                      host.get("self_test") == "failed" or
                      host.get("private_copy") == "changed")
        invocations = discovery_keys(recording, first_only)
    elif probe == "planted_secret":
        invocations = [key(preimage, command) for command in preimage["parameters"].get("commands", [])]
    elif probe in ("unknown_flag", "flag_named", "long_argument"):
        # QP15: the check's own run, with the added argument directly after the words.
        added = FLAG if probe != "long_argument" else "a" * 4096
        invocations = [dict(key(preimage), words=preimage["words"] + [added])]
    elif probe == "refusal":
        invocations = [refusal_keys(preimage)["unconfirmed"]]
    elif preimage["words"] is not None:
        invocations = [key(preimage)]
    else:
        invocations = []
    result = []
    check_id = evidence["check_id"]
    if not invocations:
        invocation_targets = [target for target in evidence["targets"] if target["kind"] == "invocation"]
        if len(invocation_targets) != 1 or invocation_targets[0]["id"] != check_id:
            raise ValueError("no-invocation check requires one invocation target with the check id: " + check_id)
        if any(streams(evidence["observed"])):
            raise ValueError("no-invocation check has an observed stream: " + check_id)
        return [(check_id, None)]
    names = [check_id] if len(invocations) == 1 else [check_id + "#" + str(index + 1) for index in range(len(invocations))]
    actual = [target["id"] for target in evidence["targets"] if target["kind"] == "invocation"]
    if actual != names:
        raise ValueError("invalid invocation target numbering: expected " + str(names) + "; got " + str(actual))
    result = list(zip(names, invocations))
    return result


def streams(value, path=()):
    if isinstance(value, dict):
        if set(value) == {"bytes", "sha256", "cut", "head"}:
            yield path, value
        else:
            for name, child in value.items():
                yield from streams(child, path + (name,))
    elif isinstance(value, list):
        for index, child in enumerate(value):
            yield from streams(child, path + (index,))


def check_pairing(record, preimages):
    required = [entry["id"] for entry in record["required"] if entry["kind"] == "plain"]
    evidence = [entry["check_id"] for entry in record["evidence"]]
    if (len(evidence) != len(set(evidence)) or sorted(evidence) != sorted(required)
            or any(digest not in preimages for digest in evidence)):
        raise ValueError("evidence check ids must pair one-to-one with required and exist in preimages")


def check_listed(case):
    """QE25: the members of `listed` that are null for the mode and scope, in every case with a report.
    `hints` may also be null for a reason only the subject or its run gives."""
    listed = (case["expect"].get("report") or {}).get("listed")
    if listed is None:
        return
    scope = case["input"]["scope"]
    live = case["input"].get("mode", "offline") != "offline"
    steering_alone = scope == ["steering"]
    null = {"probes": live, "refusals": live or "destructive" not in scope,
            "rows": steering_alone, "exclusions": not live or steering_alone}
    wrong = [name for name, want in null.items() if (listed[name] is None) != want]
    if steering_alone or not live:
        wrong += ["hints"] if listed["hints"] is not None else []
    if wrong:
        raise ValueError(case["id"] + ": listed members null or not against QE25: " + ", ".join(wrong))


def check_anchor_standings(case):
    """QR5: the keys of `standings` are exactly the check ids of `baseline.entries`. An anchor case's
    expected standings are the baseline the run writes, whose entries are the judge's anchor output; a
    `grade` case describes a baseline it was given, so it is not held to this."""
    standing = case["expect"].get("baseline_standing")
    if case["input"].get("request") != "anchor" or standing is None:
        return
    anchor = (case["expect"].get("judge_output") or {}).get("anchor")
    if anchor is None:
        raise ValueError(case["id"] + ": expected baseline standings, but the judge output has no anchor")
    written = {entry["check_id"] for entry in anchor["baseline"]["entries"]}
    standings = set(standing["entries"])
    if standings != written:
        raise ValueError(case["id"] + ": baseline standings differ from the anchor's entries against QR5: missing "
                         + ", ".join(sorted(written - standings)) + "; extra " + ", ".join(sorted(standings - written)))


def check(cases, offline_only=False):
    if not cases.exists() and not cases.is_symlink():
        raise ValueError("no judge-checked cases checked")
    checked = 0
    missing = set()
    for directory in sorted(cases.iterdir()):
        case = ids.load(directory / "case.json")
        if offline_only and case["input"].get("mode") in ("live", "replay"):
            continue
        check_listed(case)
        if case["kind"] != "judge-checked":
            continue
        checked += 1
        check_anchor_standings(case)
        preimages = ids.load(directory / "preimages.json")
        record = ids.load(directory / "input.json")
        check_pairing(record, preimages)
        if set(preimages) != {entry["id"] for entry in record["required"]}:
            raise ValueError(case["id"] + ": preimage keys differ from required")
        # Live preimages and invocation outcomes come from the live builder
        # and runner, rather than offline behaviour recordings. Keep pairing
        # checks above common to all modes.
        if case['input'].get('mode', 'offline') in ('live', 'replay'):
            continue
        root = cases.parent
        seed_path = root / "subjects" / case["input"]["form"] / "seed"
        # These fixtures exist only after assembly. A link or named pipe in
        # the seed rejects the subject under QS9, even if the canonical seed
        # directory by itself contains only regular files.
        for fixture in case["input"]["fixtures"]:
            if fixture["kind"] in ("link", "special_file") and (fixture["path"] == "seed" or fixture["path"].startswith("seed/")):
                raise ValueError(case["id"] + ": seed contains a link or special file: " + fixture["path"])
        subject = ids.load(directory / case["input"]["subject_file"])
        subject_seed = subject["seed"]
        if subject_seed is None or isinstance(subject_seed, dict) and set(subject_seed) == {"placeholder"}:
            expected_seed = subject_seed
        else:
            expected_seed = ids.seed(seed_path) if seed_path.exists() or seed_path.is_symlink() else None
        for digest, preimage in preimages.items():
            if ids.check_id(preimage) != digest:
                raise ValueError(case["id"] + ": preimage id mismatch: " + digest)
            if preimage["seed"] != expected_seed:
                raise ValueError(case["id"] + ": seed digest mismatch: " + digest)
        if not (root / "behaviour" / (case["input"]["form"] + ".json")).exists():
            # A form no one has recorded yet: its ids were checked above, the rest waits for the recording,
            # and the form is named once below.
            missing.add(case["input"]["form"])
            continue
        recording = ids.load(root / "behaviour" / (case["input"]["form"] + ".json"))
        for evidence in record["evidence"]:
            try:
                targets = target_keys(preimages[evidence["check_id"]], evidence, recording,
                                      case["input"]["host"] or {}, subject["binary"])
            except ValueError as exc:
                raise ValueError(case["id"] + ": " + str(exc)) from None
            pre = preimages[evidence["check_id"]]
            artifacts = []
            if pre["probe"] == "store_unchanged" and pre["words"] is not None and isinstance(subject["store"], str):
                artifacts.append(subject["store"])
            if pre["probe"] == "planted_secret" and isinstance(subject["secret"], dict) and "placeholder" not in subject["secret"]:
                artifacts.append(subject["secret"]["path"])
            if [t["id"] for t in evidence["targets"] if t["kind"] == "artifact"] != artifacts:
                raise ValueError(case["id"] + ": artifact targets differ from subject")
            scripted = case["input"]["verifier"] == "scripted"
            tiers = []
            for name, invocation in targets:
                tiers.append(invocation_tier(pre["probe"], invocation, subject, scripted))
            artifact_tier = "scripted" if scripted else "offline" if all(t == "offline" for t in tiers) else "live"
            expected_targets = [("invocation", name, tier) for (name, _), tier in zip(targets, tiers)]
            expected_targets += [("artifact", name, artifact_tier) for name in artifacts]
            actual_targets = [(t["kind"], t["id"], t["tier"]) for t in evidence["targets"]]
            if sorted(actual_targets) != sorted(expected_targets):
                raise ValueError(case["id"] + ": target kinds, ids or tiers differ")
            tier = "scripted" if scripted else "offline" if all(t[2] == "offline" for t in expected_targets) else "live"
            if evidence["tier"] != tier:
                raise ValueError(case["id"] + ": evidence tier differs")
            check_refusal_invocations(pre, case["input"]["host"] or {}, recording, case["invocations"])
            for implied in implied_keys(pre, case["input"]["host"] or {}, recording):
                if implied not in case["invocations"]:
                    raise ValueError(case["id"] + ": implied invocation not in case: " + ids.canon(implied))
            runs = []
            for name, invocation_key in targets:
                if invocation_key is None:
                    continue
                if invocation_key not in case["invocations"]:
                    raise ValueError(case["id"] + ": invocation not in case: " + ids.canon(invocation_key))
                matches = [entry for entry in recording["invocations"] if entry["key"] == invocation_key]
                if len(matches) != 1:
                    raise ValueError(case["id"] + ": cannot decide recorded invocation: " + name)
                runs.append((name, matches[0]["confined"][0]))
            for path, stream in streams(evidence["observed"]):
                names = [name for name in path if name in ("stdout", "stderr")]
                selected = [run for name, run in runs if name in path] if len(runs) != 1 else [runs[0][1]]
                if len(names) != 1 or len(selected) != 1:
                    raise ValueError(case["id"] + ": cannot decide stream invocation at " + str(path))
                recorded = selected[0][names[0]]
                if any(stream[field] != recorded[field] for field in ("bytes", "sha256")):
                    raise ValueError(case["id"] + ": stream differs from recording at " + str(path))
    if not checked:
        raise ValueError("no judge-checked cases checked")
    print(f"{checked} judge-checked cases cross-checked")
    if missing:
        raise ValueError("missing behaviour recording: " + ", ".join(sorted(missing)))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cases", type=Path, nargs="?", default=Path(__file__).resolve().parents[1] / Path(__file__).with_name("certified-kitpath.txt").read_text().strip() / "cases")
    parser.add_argument("--offline-only", action="store_true")
    args = parser.parse_args()
    try:
        check(args.cases, args.offline_only)
        return 0
    except (ValueError, OSError, KeyError, TypeError) as exc:
        print(str(exc), file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
