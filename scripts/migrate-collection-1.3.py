"""Seed the 1.3 draft from sealed collection 1.2.

Only cases/, examples/, recordings/, named/ (when present), schema/, and promotions/ are
script-owned and reproduced byte for byte. All kit-root files, including clause
documents, CASES.md, common.py, runner.py, and files absent from 1.2, are
hand-authored after the first migration. Migration into an empty folder still
creates the root files inherited from 1.2.
"""

import argparse
import json
from pathlib import Path
import re
import runpy


def field(text, name, old, new):
    return re.sub(r'("' + name + r'"\s*:\s*)"' + re.escape(old) + r'"',
                  lambda match: match[1] + json.dumps(new), text)



def report_version(version):
    """Carry a collection 1.2 report version into collection 1.3.

    Conformance reports retain their members; steering is present only for a
    live request whose scope includes steering, not for carried reports.
    """
    return "3" if version == "2" else version



def steering_schema(schema, name):
    """Extend the collection boundary; steering owns object contents."""
    props = schema.get("properties", {})
    decimal = {"type": "string", "pattern": "^(0|[1-9][0-9]*)(\\.[0-9]*[1-9])?$"}
    includes = {"properties": {"scope": {"contains": {"const": "steering"}}}}
    if name == "subject-file.schema.json":
        props["subject_file_version"]["enum"].append("1.2")
        props["steering"] = {"type": "object"}
        schema["if"]["properties"]["subject_file_version"] = {"enum": ["1.1", "1.2"]}
        schema["allOf"] = [{
            "if": {"properties": {"subject_file_version": {"const": "1.2"}}},
            "else": {"properties": {"steering": False}},
        }]
    elif name == "stated-plan.schema.json":
        props["scope"]["enum"] += [["conformance", "steering"],
                                    ["conformance", "destructive", "steering"], ["steering"]]
        props["steering"] = {"type": "object"}
        schema["if"] = includes
        schema["then"] = {"required": ["steering"]}
        schema["else"] = {"properties": {"steering": False}}
        props["notices"]["items"]["enum"] += ["steering_trials_spend", "steering_data_to_model"]
        props["notices"]["maxItems"] = 6
    elif name == "record.schema.json":
        props["steering"] = {"type": "object"}
        approval = schema["$defs"]["live"]["properties"]["approval"]["oneOf"][1]
        approval["properties"]["steering_cap"] = {"oneOf": [decimal, {"type": "null"}]}
        cap = lambda rule: {"properties": {"live": {"properties": {
            "approval": rule}}}}
        schema["if"] = includes
        schema["then"] = {"required": ["steering"], **cap({"required": ["steering_cap"]})}
        schema["else"] = cap({"properties": {"steering_cap": False}})
        schema["else"]["properties"]["steering"] = False
    elif name == "json-report.schema.json":
        props["steering"] = {"type": ["object", "null"], "description":
            "The corpus runner enforces presence only when the input scope includes steering; reports carry no scope."}
        props["refusal"]["oneOf"][1]["properties"]["rule"]["pattern"] = "^(Q[A-Z][0-9]+|LS37)$"
        props["refusal"]["oneOf"][1]["properties"]["cause"]["enum"] += [
            "steering_declarations_missing", "subject_locked", "steering_cap_missing",
            "agent_policy_managed", "agent_unavailable", "model_unpriced", "agent_script_unreadable"]
    elif name == "baseline.schema.json":
        for key in ("baseline_version", "spec_version"):
            props[key] = {"enum": ["1.2", "1.3"], "description":
                "Read baselines accept equal versions 1.2 or 1.3; collection 1.3 writes 1.3."}
        schema["if"] = {"properties": {key: {"enum": ["1.2", "1.3"]}
                                       for key in ("baseline_version", "spec_version")}}
        schema["then"] = {
            "if": {"properties": {"baseline_version": {"const": "1.2"}}},
            "then": {"properties": {"spec_version": {"const": "1.2"}}},
            "else": {"properties": {"spec_version": {"const": "1.3"}}},
        }
        props["live_preimages"]["additionalProperties"] = {"oneOf": [
            {"$ref": "#/$defs/live_preimage"},
            {"type": "object", "required": ["scheme"], "properties": {
                "scheme": {"const": "pql-steering-prompt-1"}}},
        ]}
    elif name == "case.schema.json":
        props["input"]["properties"].update({"agent": {"type": "string"},
            "agent_script": {"type": "string"}, "trial_store": {"type": "string"},
            "steering_cap": {"type": "string"}})
        for key in ("live", "live_plan_only", "live_unset"):
            seam = schema["$defs"][key]["properties"]["seams"]["items"]
            seam["properties"]["name"]["enum"].extend(["subject-lock", "live-agent", "trial-timeout", "clock"])
            seam["if"] = {"properties": {"name": {"const": "subject-lock"}}}
            seam["then"] = {"properties": {"value": {"enum": ["held", "stale"]}}}
            seam["allOf"] = [{"if": {"properties": {"name": {"const": "live-agent"}}},
                              "then": {"properties": {"value": {"const": "none"}}}}]
            seam["allOf"].append({
                "if": {"type": "object", "additionalProperties": False,
                       "required": ["name", "value"], "properties": {
                           "name": {"const": "trial-timeout"}, "value": {"type": "string"}}},
                "then": {"type": "object", "additionalProperties": False,
                         "required": ["name", "value"], "properties": {
                             "name": {"const": "trial-timeout"},
                             "value": {"type": "string", "pattern": "^([1-9][0-9]{0,2}|1[01][0-9]{2})$",
                                       "not": {"pattern": "[\\r\\n]"}}}}})
            seam["allOf"].append({'if': {'properties': {'name': {'const': 'clock'}}}, 'then': {'properties': {'value': {'pattern': '^(?:[0-9]{4}-(?:(?:01|03|05|07|08|10|12)-(?:0[1-9]|[12][0-9]|3[01])|(?:04|06|09|11)-(?:0[1-9]|[12][0-9]|30)|02-(?:0[1-9]|1[0-9]|2[0-8]))|(?:[0-9]{2}(?:0[48]|[2468][048]|[13579][26])|(?:[02468][048]|[13579][26])00)-02-29)T(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9]Z$', 'not': {'pattern': '[\\r\\n]'}}}}})
        tags = ["refusal:" + cause for cause in (
            "steering_declarations_missing", "subject_locked", "steering_cap_missing")]
        tags += ["mode:" + value for value in (
            "offline:steering:refused", "replay:steering:refused", "replay:compare:refused",
            "live:compare:refused", "live:steering:refused", "live:steering:runs",
            "live:conformance+steering:runs", "live:conformance+destructive+steering:runs")]
        tags += ["refusal:" + cause for cause in (
            "agent_policy_managed", "agent_unavailable", "model_unpriced", "agent_script_unreadable",
            "key_missing:steering")]
        tags += ["usage:" + str(number) for number in range(1, 7)]
        pattern = props["covers"]["items"]["pattern"]
        props["covers"]["items"]["pattern"] = pattern[:-2] + "|" + "|".join(re.escape(t) for t in tags) + ")$"


def steering_examples(target):
    def read(name):
        return json.loads((target / "examples" / name).read_text())

    def write(name, value):
        (target / "examples" / name).write_text(json.dumps(value, indent=2) + "\n")

    def pair(kind, number, rule, value, change):
        write(f"{kind}-{number:02}.json", value)
        bad = json.loads(json.dumps(value))
        change(bad)
        write(f"invalid/{kind}-{rule}-{number:02}.json", bad)

    subject = read("subject-file-14.json")
    subject.update(subject_file_version="1.2", steering={
        "steering_version": "1.0", "model": "claude-sonnet-5-5",
        "credential": {"env": "SYNTHETIC_SUBSCRIPTION", "kind": "subscription"},
        "estimate": "0", "live_safe": [{"tool": subject["live"]["mcp"]["tools"][0]["name"],
                                        "destructive": False}],
        "prompts": [{"name": "find-listing", "text": "List items.",
                     "acceptable": [subject["live"]["mcp"]["tools"][0]["name"]], "forbidden": []}]})
    # The inherited runbook captures an offline computation, forbidden live.
    subject["live"]["modes"] = []
    pair("subject-file", 80, "QS1", subject, lambda v: v.update(subject_file_version="1.1"))
    pair("subject-file", 81, "QS1", subject, lambda v: v.pop("live"))
    pair("subject-file", 82, "QS1", subject, lambda v: v.update(steering=[]))
    plan = read("stated-plan-01.json")
    plan.update(scope=["conformance", "steering"], steering={})
    plan["notices"] = ["discovery_no_upstream", "stop_other_users", "canary_failed_login", "remote_writes", "steering_trials_spend"]
    pair("stated-plan", 80, "QL26", plan, lambda v: v.pop("steering"))
    pair("stated-plan", 81, "QL26", plan, lambda v: v.update(scope=["steering", "conformance"]))
    pair("stated-plan", 82, "QL26", plan, lambda v: v.update(scope=["conformance"]))
    pair("stated-plan", 83, "QL26", plan, lambda v: v["notices"].__setitem__(-1, "unknown_notice"))
    for number, scope in [(84, ["steering"]), (85, ["conformance", "destructive", "steering"])]:
        plan["scope"] = scope
        pair("stated-plan", number, "QL26", plan, lambda v: v.update(steering=[]))
    plan["notices"].append("steering_data_to_model")
    write("stated-plan-86.json", plan)
    record = read("record-03.json")
    record["scope"].append("steering")
    record["steering"] = {}
    record["live"]["approval"]["steering_cap"] = "1.25"
    pair("record", 80, "QL60", record, lambda v: v.pop("steering"))
    pair("record", 81, "QL27", record, lambda v: v["live"]["approval"].pop("steering_cap"))
    pair("record", 82, "QL27", record, lambda v: v["live"]["approval"].update(steering_cap="1e2"))
    pair("record", 86, "QL27", record, lambda v: v["live"]["approval"].update(steering_cap="01"))
    pair("record", 87, "QL27", record, lambda v: v["live"]["approval"].update(steering_cap="1.0"))
    record["live"]["approval"]["steering_cap"] = None
    pair("record", 83, "QL60", record, lambda v: v.update(steering=[]))
    record["scope"] = ["conformance"]
    record.pop("steering")
    record["live"]["approval"].pop("steering_cap")
    pair("record", 84, "QL60", record, lambda v: v.update(steering={}))
    pair("record", 85, "QL27", record, lambda v: v["live"]["approval"].update(steering_cap=None))
    report = read("json-report-01.json")
    report["steering"] = {}
    pair("json-report", 80, "QL60", report, lambda v: v.update(steering=[]))
    for number, cause in enumerate(("steering_declarations_missing", "subject_locked", "steering_cap_missing"), 81):
        report["refusal"] = {"rule": "QL59", "cause": cause}
        pair("json-report", number, "QL59", report, lambda v: v["refusal"].update(cause="unknown_cause"))
    baseline = read("baseline-11.json")
    baseline["live_preimages"]["0" * 64] = {"scheme": "pql-steering-prompt-1", "prompt": "find-listing"}
    pair("baseline", 80, "QL3", baseline, lambda v: v["live_preimages"]["0" * 64].update(scheme="pql-check-id-live-1"))
    pair("baseline", 81, "QL3", baseline, lambda v: v["live_preimages"]["0" * 64].pop("scheme"))
    pair("baseline", 82, "QL3", baseline, lambda v: v["live_preimages"]["0" * 64].update(scheme=1))
    for number, version in enumerate(("1.2", "1.3", "1.2", "1.3"), 83):
        baseline.update(baseline_version=version, spec_version=version)
        pair("baseline", number, "QE1", baseline, lambda v: v.update(baseline_version="1.4"))
        pair("baseline", number + 4, "QE1", baseline, lambda v: v.update(spec_version="1.4"))
    case = read("case-14.json")
    case["input"].update(agent="scripted", agent_script="agent.json", trial_store="trials", steering_cap="0.25")
    case["input"]["agent"] = "live"
    pair("case", 80, "QT6", case, lambda v: v["input"].update(agent=1))
    pair("case", 81, "QT6", case, lambda v: v["input"].update(agent_script=1))
    pair("case", 82, "QT6", case, lambda v: v["input"].update(trial_store=1))
    case["input"]["steering_cap"] = "-1"
    pair("case", 83, "QT6", case, lambda v: v["input"].update(steering_cap=1))
    case["input"]["steering_cap"] = "01"
    pair("case", 86, "QT6", case, lambda v: v["input"].update(steering_cap=1))
    case["input"]["steering_cap"] = "1.0"
    pair("case", 87, "QT6", case, lambda v: v["input"].update(steering_cap=1))
    case["input"]["live"]["seams"].append({"name": "subject-lock", "value": "held"})
    pair("case", 84, "QT6", case, lambda v: v["input"]["live"]["seams"][-1].update(value="gone"))
    timeout_case = json.loads(json.dumps(case))
    timeout_case["input"]["live"]["seams"] = [{"name": "trial-timeout", "value": "1199"}]
    pair("case", 124, "QL58", timeout_case,
         lambda v: v["input"]["live"]["seams"][0].update(value="1200"))
    timeout_case["input"]["live"].pop("unset", None)
    pair("case", 125, "QL58", timeout_case,
         lambda v: v["input"]["live"]["seams"][0].update(value="0"))
    timeout_plan = read("case-12.json")
    timeout_plan["input"]["live"]["seams"] = [{"name": "trial-timeout", "value": "1"}]
    pair("case", 126, "QL58", timeout_plan,
         lambda v: v["input"]["live"]["seams"][0].update(value="1200"))
    case["covers"] = ["refusal:steering_declarations_missing", "refusal:subject_locked", "refusal:steering_cap_missing"]
    case["covers"] += ["mode:live:steering:runs"]
    pair("case", 85, "QT6", case, lambda v: v["covers"].append("mode:live:steering"))

    report["steering"] = None
    pair("json-report", 88, "QL60", report, lambda v: v.update(steering=[]))
    for number, cause in enumerate(("agent_policy_managed", "agent_unavailable", "model_unpriced", "agent_script_unreadable"), 89):
        report["refusal"]["cause"] = cause
        pair("json-report", number, "QL59", report, lambda v: v["refusal"].update(cause="unknown_cause"))
    report["refusal"] = {"rule": "LS37", "cause": "agent_policy_managed"}
    for number, rule in ((93, "LS38"), (94, "LS370")):
        pair("json-report", number, "QL59", report,
             lambda v: v["refusal"].update(rule=rule))
    pair("baseline", 97, "QL3", baseline,
         lambda v: v["live_preimages"]["0" * 64].update(scheme="another-prompt-scheme"))
    record = read("record-80.json")
    pair("record", 88, "QL60", record, lambda v: v.update(steering=None))
    for number, version in enumerate(("1.2", "1.3"), 91):
        baseline.update(baseline_version=version, spec_version=version)
        pair("baseline", number, "QE1", baseline,
             lambda v: v.update(spec_version="1.3" if v["baseline_version"] == "1.2" else "1.2"))
    for number, version in enumerate(("1.0", "1.1"), 93):
        baseline.update(baseline_version="1.3", spec_version="1.3")
        pair("baseline", number, "QE1", baseline, lambda v: v.update(baseline_version=version))
        pair("baseline", number + 2, "QE1", baseline, lambda v: v.update(spec_version=version))
    for number, name, value in ((88, "subject-lock", "stale"), (89, "live-agent", "none")):
        case["input"]["live"]["seams"][-1] = {"name": name, "value": value}
        pair("case", number, "QT6", case, lambda v: v["input"]["live"]["seams"][-1].update(value="gone"))
    tags = ["mode:" + value for value in (
        "offline:steering:refused", "replay:steering:refused", "replay:compare:refused",
        "live:compare:refused", "live:steering:refused", "live:steering:runs",
        "live:conformance+steering:runs", "live:conformance+destructive+steering:runs")]
    tags += ["refusal:" + cause for cause in (
        "steering_declarations_missing", "subject_locked", "steering_cap_missing",
        "agent_policy_managed", "agent_unavailable", "model_unpriced", "agent_script_unreadable",
        "key_missing:steering")]
    tags += ["usage:" + str(n) for n in range(1, 7)]
    for number, tag in enumerate(tags, 90):
        case["covers"] = [tag]
        pair("case", number, "QT6", case, lambda v: v.update(covers=[tag + ":unknown"]))
    for number, tag in enumerate((
            "offline:conformance", "offline:conformance+destructive", "offline:steering",
            "replay:conformance", "replay:conformance+destructive", "replay:steering",
            "live:conformance", "live:conformance+destructive", "live:steering",
            "live:conformance+steering", "live:conformance+destructive+steering", "live:compare"), 112):
        case["covers"] = ["mode:live:steering:runs"]
        pair("case", number, "QT6", case, lambda v: v.update(covers=["mode:" + tag]))

def update_schema_metadata(value):
    if isinstance(value, dict):
        for key, item in value.items():
            if key in {"title", "description"} and isinstance(item, str):
                value[key] = item.replace("Conformance collection 1.2", "Conformance collection 1.3")
            else:
                update_schema_metadata(item)
    elif isinstance(value, list):
        for item in value:
            update_schema_metadata(item)


def migrate(source, target):
    if source.resolve() == target.resolve() or target.name != "conformance-collection-1.3":
        raise ValueError("destination must be a distinct conformance-collection-1.3 kit")
    for path in sorted(source.rglob("*")):
        relative = path.relative_to(source)
        if not path.is_file() or relative == Path("KIT.sha256") or relative.parts[:2] == ("cases", "case-484"):
            continue
        if relative.parts[0] not in {"cases", "examples", "recordings", "named", "schema"} and (target / relative).exists():
            continue
        data = path.read_bytes()
        text = data.decode("utf-8")
        if path.suffix == ".json" and relative.parts[0] in {"cases", "examples"}:
            if path.name == "case.json" or relative.parts[0] == "examples" and path.name.startswith(("case-", "json-report-")):
                if relative == Path("examples/invalid/json-report-QE23-01.json"):
                    # Keep the wrong-version example wrong after the version bump.
                    text = field(text, "report_version", "3", "2")
                else:
                    text = field(text, "report_version", "2", report_version("2"))
            if path.name == "plan.json" or path.name.startswith("stated-plan-"):
                text = field(text, "plan_version", "1", "2")
            if relative.parts[0] == "examples" and path.name.startswith(("record-", "baseline-")):
                for name in ("record_version", "baseline_version", "spec_version"):
                    text = field(text, name, "1.2", "1.3")
        if relative.parts[:2] == ("recordings", "definitions") and path.suffix == ".json":
            definition = json.loads(text)
            definition["facts"]["spec_version"] = "1.2"
            text = json.dumps(definition, ensure_ascii=False, indent=2) + "\n"
        if relative.parts[0] == "schema":
            schema = json.loads(text)
            props = schema.get("properties", {})
            if path.name in {"record.schema.json", "baseline.schema.json"}:
                for name in ("record_version", "baseline_version", "spec_version"):
                    if name in props:
                        props[name]["const"] = "1.3"
            if path.name == "json-report.schema.json":
                props["report_version"]["const"] = "3"
            if path.name == "stated-plan.schema.json":
                props["plan_version"]["const"] = "2"
            if path.name == "recording-set.schema.json":
                version = schema["$defs"]["facts"]["properties"]["spec_version"]
                version.pop("const")
                version["enum"] = ["1.2", "1.3"]
            update_schema_metadata(schema)
            steering_schema(schema, path.name)
            text = json.dumps(schema, ensure_ascii=False, indent=2) + "\n"
        if relative == Path("CASES.md"):
            text = "\n".join(line for line in text.split("\n") if not line.startswith("- `case-484`:"))
            text += ('\n## Migrated from 1.2\n\n'
                     'The migrated field set is `report_version`, `plan_version`, and schema version constants. '
                     'Record and baseline examples follow those constants. Judge inputs and outputs, input baselines, '
                     'recording sets, subject files, stored plan digests and the corpus list are unchanged.\n\n'
                     '`case-484` is retired by R43\'s amendment accepting live steering scope; its id is never reused.\n')
        if relative == Path("collection-rules.md"):
            text = text.replace('**Specification version:** `1.2`', '**Specification version:** `1.3`')
        if relative == Path("collection-contract.md"):
            text = text.replace("This specification's version string is `1.2`", "This specification's version string is `1.3`")
            text = text.replace('which are `1.2` in this version', 'which are `1.3` in this version')
            text = text.replace('which is `2` in this version', 'which is `3` in this version')
            text = text.replace('with `report_version` `2` in every mode', 'with `report_version` `3` in every mode')
            text = text.replace("(QL26), each `1`", "(QL26), respectively `1` and `2`")
        if relative == Path("live-and-replay.md"):
            text = text.replace('`plan_version`, the string `1`', '`plan_version`, the string `2`')
            text = text.replace('with `report_version` `2` in every mode', 'with `report_version` `3` in every mode')
        output = target / relative
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_bytes(text.encode("utf-8"))

    steering_examples(target)
    promotion_migration = runpy.run_path(str(Path(__file__).with_name("migrate-promotion-fixtures.py")))
    promotion_migration["migrate"](source, target)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--kit-1-2", required=True, type=Path)
    parser.add_argument("--kit-1-3", required=True, type=Path)
    args = parser.parse_args()
    migrate(args.kit_1_2, args.kit_1_3)


if __name__ == "__main__":
    main()
