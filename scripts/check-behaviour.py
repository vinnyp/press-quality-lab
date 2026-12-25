"""Validate recorded behaviour and QT5 agreement without running subjects."""
import argparse
import json
from pathlib import Path
import sys

from jsonschema import Draft202012Validator


def agreement(run):
    """QT5 excludes stream heads/kept bytes and the comparator control result."""
    return {
        name: ({key: value[key] for key in ("bytes", "sha256", "cut")}
               if name in ("stdout", "stderr") else
               value["changes"] if name == "home_changes" else value)
        for name, value in run.items()
    }


def check(root, required=None):
    required = required or {}
    seen = set()
    schema = json.loads((root / "schema/behaviour.schema.json").read_text())
    validator = Draft202012Validator(schema)
    count = 0
    for path in sorted((root / "behaviour").glob("*.json")):
        recording = json.loads(path.read_text())
        validator.validate(recording)
        seen.add(recording["form"])
        keys = set()
        for entry in recording["invocations"]:
            key = json.dumps(entry["key"], sort_keys=True, separators=(",", ":"))
            if key in keys:
                raise ValueError(f"{path.name}: duplicate invocation key")
            keys.add(key)
            first = agreement(entry["confined"][0])
            if any(agreement(run) != first for run in entry["confined"][1:]):
                raise ValueError(f"{path.name}: confined runs disagree")
        for needed in required.get(recording["form"], []):
            key = json.dumps(needed, sort_keys=True, separators=(",", ":"))
            if key not in keys:
                raise ValueError(f"{path.name}: missing required invocation {key}")
        count += 1
    for form in required.keys() - seen:
        for needed in required[form]:
            key = json.dumps(needed, sort_keys=True, separators=(",", ":"))
            raise ValueError(f"{form}: missing required invocation {key}")
    print(f"{count} behaviour recordings validated")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("kit", type=Path)
    parser.add_argument("--required-keys", type=Path, help="JSON object mapping forms to required invocation key lists")
    args = parser.parse_args()
    try:
        required = json.loads(args.required_keys.read_text()) if args.required_keys else None
        check(args.kit, required)
    except Exception as exc:
        print(str(exc), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
