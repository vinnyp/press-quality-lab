"""RFC 8785 canonical JSON and QE2 digests; never constructs a required set."""
import argparse
from decimal import Decimal
import hashlib
import json
import math
import os
from pathlib import Path
import stat
import sys


def load(path):
    """Read UTF-8 JSON, refusing duplicate keys and nonfinite numbers."""
    def unique(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError("duplicate key: " + key)
            result[key] = value
        return result

    def constant(value):
        raise ValueError("nonfinite number: " + value)

    def numeric(text):
        value = float(text)
        if not math.isfinite(value) or Decimal(text) != Decimal(number(value)):
            raise ValueError("number does not round-trip through binary64: " + text)
        return int(text) if not any(c in text for c in ".eE") else value

    return json.loads(Path(path).read_text(encoding="utf-8"), object_pairs_hook=unique, parse_constant=constant, parse_int=numeric, parse_float=numeric)


def number(value):
    """Serialize a binary64 value using ECMAScript's decimal thresholds."""
    original = value
    value = float(value)
    if isinstance(original, int) and original != value:
        raise ValueError("number does not round-trip through binary64")
    if not math.isfinite(value):
        raise ValueError("nonfinite number")
    if value == 0:
        return "0"
    sign = "-" if value < 0 else ""
    raw = repr(abs(value)).lower()
    mantissa, _, exponent = raw.partition("e")
    digits = mantissa.replace(".", "")
    point = (mantissa.index(".") if "." in mantissa else len(mantissa)) + int(exponent or 0)
    while digits.startswith("0"):
        digits = digits[1:]
        point -= 1
    digits = digits.rstrip("0")
    if 0 < point <= 21:
        body = digits[:point] + ("." + digits[point:] if point < len(digits) else "0" * (point - len(digits)))
    elif -6 < point <= 0:
        body = "0." + "0" * -point + digits
    else:
        power = point - 1
        body = digits[0] + ("." + digits[1:] if len(digits) > 1 else "") + "e" + ("+" if power >= 0 else "-") + str(abs(power))
    return sign + body


def canon(value):
    """Return RFC 8785 text, with UTF-16 key order and minimal escaping."""
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        return number(value)
    if isinstance(value, str):
        try:
            value.encode("utf-8")
        except UnicodeError as exc:
            raise ValueError("unpaired surrogate") from exc
        return json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    if isinstance(value, list):
        return "[" + ",".join(map(canon, value)) + "]"
    if isinstance(value, dict):
        return "{" + ",".join(canon(key) + ":" + canon(value[key]) for key in sorted(value, key=lambda key: key.encode("utf-16-be"))) + "}"
    raise ValueError("not a JSON value")


def check_id(value):
    return hashlib.sha256(canon(value).encode("utf-8")).hexdigest()


LIVE_KEYS = set("scheme family probe runbook step index earlier dimension predicate path invocation env budget_seconds seed store bookkeeping origin base_path volatile parameters expected".split())


def live_id(value, *, credentials=(), environment=None, canaries=()):
    """Hash a complete QL3 preimage after checking known forbidden values.

    Credential declarations supply environment names, never values. Callers
    supplying generated canaries must pass them here too. Replay uses this same
    function; its recording-set identity never enters the check id.
    """
    if set(value) != LIVE_KEYS or value["scheme"] != "pql-check-id-live-1":
        raise ValueError("invalid live preimage keys or scheme")
    environment = os.environ if environment is None else environment
    secrets = list(canaries)
    for credential in credentials:
        name = credential["env"]
        if isinstance(name, str) and environment.get(name):
            secrets.append(environment[name])
    forbidden = {part for secret in secrets if secret for part in
                 (secret, hashlib.sha256(secret.encode("utf-8")).hexdigest())}

    def inspect(node):
        if isinstance(node, str):
            if any(secret in node for secret in forbidden):
                raise ValueError("credential value or canary in live preimage")
        elif isinstance(node, dict):
            for key, child in node.items():
                inspect(key)
                inspect(child)
        elif isinstance(node, list):
            for child in node:
                inspect(child)
    inspect(value)
    return check_id(value)


def file_digest(path):
    with Path(path).open("rb") as stream:
        digest = hashlib.sha256()
        for block in iter(lambda: stream.read(65536), b""):
            digest.update(block)
        return digest.hexdigest()


def seed(directory):
    """Hash directory entries without following links or opening special files."""
    directory = Path(directory)
    if not stat.S_ISDIR(directory.lstat().st_mode):
        raise ValueError("seed is not a directory")
    entries = []

    def walk(parent):
        for path in parent.iterdir():
            mode = path.lstat().st_mode
            relative = path.relative_to(directory).as_posix()
            if stat.S_ISDIR(mode):
                entries.append([relative, "directory", None])
                walk(path)
            elif stat.S_ISREG(mode):
                entries.append([relative, "file", file_digest(path)])
            else:
                raise ValueError("seed contains a link or special file: " + relative)

    walk(directory)
    entries.sort(key=lambda entry: entry[0].encode("utf-8"))
    return check_id(entries)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("canon", "id", "live-id", "seed", "file"))
    parser.add_argument("path", type=Path)
    parser.add_argument("--subject", type=Path, help="credential declarations for live-id")
    parser.add_argument("--canary-env", action="append", default=[], help="environment name holding a generated canary")
    args = parser.parse_args()
    try:
        if args.command == "canon":
            print(canon(load(args.path)))
        elif args.command == "id":
            print(check_id(load(args.path)))
        elif args.command == "live-id":
            credentials = load(args.subject)["live"]["credentials"] if args.subject else []
            print(live_id(load(args.path), credentials=credentials, canaries=[os.environ[name] for name in args.canary_env]))
        elif args.command == "seed":
            print(seed(args.path))
        else:
            print(file_digest(args.path))
        return 0
    except (ValueError, OSError, OverflowError) as exc:
        print("refused: " + str(exc), file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
