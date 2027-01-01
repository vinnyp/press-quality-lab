"""Witness sealed checks and runner controls using isolated copies."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import shlex
import subprocess
import tempfile
import sys

scripts = Path(__file__).resolve().parent
fixture_spec = importlib.util.spec_from_file_location("fixture_judge", scripts / "fixture_judge.py")
fixture_judge = importlib.util.module_from_spec(fixture_spec)
fixture_spec.loader.exec_module(fixture_judge)

source = Path(__file__).resolve().parents[1] / "docs/specs/conformance"
check_script = (scripts.parent / "check.sh").read_text()
sealed_checks = check_script.split("step collection-kit ", 1)[1].split("step collection-schemas ", 1)[0]
sealed_checks = sealed_checks[sealed_checks.index("(\n") + 2:sealed_checks.rindex("\n)")]
sealed_checks = sealed_checks.replace(' cd "$COLLECTION_KIT"\n', "", 1)

def copy_runner_kit(source, target, minimal_examples=False, cases=()):
    """Keep the real runner and schemas; omit cases these controls never read."""
    selected = set(cases)
    examples = None
    if minimal_examples:
        # One valid example per schema gets draft() through its schema inventory.
        # These controls inspect the banner and invalid-example rejection, not
        # the full subschema-coverage result (collection-schemas checks that).
        examples = {'case-200.json', 'subject-file.json'}
        # plan_derivation reads these pairs even when the other examples are omitted.
        for number in ('11', '13', '14', '103', '104'):
            examples.add('subject-file-' + number + '.json')
        for number in ('01', '02', '03', '100', '101'):
            examples.add('stated-plan-' + number + '.json')
        kinds = set()
        for path in sorted((source / 'examples').glob('*.json')):
            kind = path.name.rsplit('-', 1)[0]
            if kind not in kinds:
                examples.add(path.name)
                kinds.add(kind)
    def ignore(directory, names):
        relative = Path(directory).relative_to(source).as_posix()
        if relative == 'cases':
            return set(names) - selected
        if relative == 'examples' and examples is not None:
            return set(names) - examples - {'invalid'}
        if relative == 'examples/invalid' and examples is not None:
            return set(names) - {'subject-file-QP10-01.json'}
        return set()
    shutil.copytree(source, target, symlinks=True, ignore=ignore)


if len(sys.argv) == 1:
    result = subprocess.run(["bash", "-eu", "-c", 'source "$1"; active_kits "$2"',
                             "kits", str(scripts / "kit-state.sh"), str(scripts.parent)],
                            capture_output=True, text=True, check=True)
    for entry in result.stdout.splitlines():
        family, kit = entry.split(maxsplit=1)
        print("checking " + family + " controls", flush=True)
        subprocess.run([sys.executable, "-I", "-B", str(Path(__file__).resolve()), kit], check=True)
    sys.exit(0)

# The active draft is checked only through a disposable, digested copy.
active = scripts.parent / sys.argv[1]
with tempfile.TemporaryDirectory(prefix="pql-active-controls-") as temporary:
    root = Path(temporary) / "kit"
    shutil.copytree(active, root, symlinks=True)
    seal = root / "KIT.sha256"
    if not seal.exists() and not seal.is_symlink():
        import hashlib
        print("active collection kit is not sealed; checking a temporary copy")
        seal.write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(root).as_posix() + '\n'
                                for p in sorted(root.rglob('*')) if p.is_file() and not p.is_symlink()))
    result = subprocess.run(["bash", "-eu", "-o", "pipefail", "-c", sealed_checks], cwd=root,
                            env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="0" if (active / "KIT.sha256").exists() else "1"), capture_output=True, text=True, timeout=60, check=False)
    if result.returncode:
        raise RuntimeError("active integrity: " + result.stdout + result.stderr)
    draft = not (active / "KIT.sha256").exists() and not (active / "KIT.sha256").is_symlink()
    if draft:
        print("active integrity passed; draft runner runs in the collection-schemas step")
    elif active.name == "steering" and (active / "KIT.sha256").exists():
        print("active integrity passed; steering runner runs in the cases step")
    else:
        judge = shlex.quote(str(scripts.parent / "bin/pql")) + " judge"
        runner_args = ["--draft"] if draft else ["--cases", "cases", "--judge", judge]
        result = subprocess.run(["uv", "run", "--with", "jsonschema==4.23.0", "python", "-I", "-B", "runner.py", *runner_args], cwd=active if draft else root,
                                env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"), capture_output=True, text=True, timeout=900, check=False)
        if result.returncode:
            raise RuntimeError("active runner: " + result.stdout + result.stderr)
        print("active integrity and runner passed")

if active.name == "steering":
    sys.exit(0)

# Refusal cases must keep an actual QL12 defect, even after the active kit seals.
schema = json.loads((active / "schema/subject-file.schema.json").read_text())
if '"must_not_run"' not in json.dumps(schema):
    print("QL12 refusal control does not apply: active schema has no must_not_run")
else:
    with tempfile.TemporaryDirectory(prefix="pql-ql12-controls-") as temporary:
        root = Path(temporary) / "kit"
        copy_runner_kit(active, root, cases=("case-884", "case-886"))
        cases = Path(temporary) / "cases"
        cases.mkdir()
        for number in ("884", "886"):
            directory = cases / ("case-" + number)
            shutil.copytree(root / "cases" / directory.name, directory)
        # Always exercise a sealed scratch copy, including for a draft source.
        import hashlib
        (root / "KIT.sha256").write_text(''.join(
            hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(root).as_posix() + '\n'
            for p in sorted(root.rglob('*'))
            if p.is_file() and not p.is_symlink() and p != root / "KIT.sha256"))
        for number in ("884", "886"):
            directory = cases / ("case-" + number)
            # One case at a time identifies which guard failed.
            selected = Path(temporary) / ("selected-" + number)
            selected.mkdir()
            shutil.copytree(directory, selected / directory.name)
            subject_path = selected / directory.name / "subject.json"
            for repaired in (False, True):
                if repaired:
                    subject = json.loads(subject_path.read_text())
                    def remove_exclusions(value):
                        if isinstance(value, dict):
                            value.pop("must_not_run", None)
                            for child in value.values():
                                remove_exclusions(child)
                        elif isinstance(value, list):
                            for child in value:
                                remove_exclusions(child)
                    before = json.dumps(subject)
                    remove_exclusions(subject)
                    if json.dumps(subject) == before:
                        raise RuntimeError("QL12 control: exclusion mutation changed nothing")
                    subject_path.write_text(json.dumps(subject))
                result = subprocess.run(
                    ["uv", "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "-B",
                     str(root / "runner.py"), "--schema-root", str(root), "--cases", str(selected),
                     "--judge", str(scripts.parent / "bin/pql") + " judge"],
                    env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1"),
                    capture_output=True, text=True, timeout=60, check=False)
                diagnostic = directory.name + ": expects QL12's refusal, but its declarations are valid"
                if result.returncode != (2 if repaired else 0) or (repaired and diagnostic not in result.stderr):
                    raise RuntimeError("QL12 refusal control: " + directory.name + ": " + result.stdout + result.stderr)
            print("QL12 refusal control: " + directory.name + ": loads; repaired declarations refused")

for mutation, message in (
    ("unchanged", ""),
    ("changed byte", "FAILED"),
    ("extra file", "unlisted file: synthetic-extra"),
    ("missing file", "CASES.md"),
    ("pipe", "unlisted file: schema/pipe"),
    ("empty directory", "unlisted file: cases/empty-control"),
    ("listed symlink", "not regular: CASES.md"),
    ("incomplete corpus", "missing Corpus: complete"),
):
    with tempfile.TemporaryDirectory(prefix="pql-sealed-controls-") as temporary:
        root = Path(temporary) / "kit"
        shutil.copytree(active, root, symlinks=True)
        # Draft digest generation absorbs changed bytes and incomplete status.
        # Seal this copy first so those two controls can exercise their guards.
        import hashlib
        corpus = root / "CASES.md"
        corpus.write_text(corpus.read_text().replace('Corpus: incomplete', 'Corpus: complete'))
        (root / 'KIT.sha256').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest() + '  ' + p.relative_to(root).as_posix() + '\n' for p in sorted(root.rglob('*')) if p.is_file() and p != root / 'KIT.sha256' and not p.is_symlink()))
        corpus = root / "CASES.md"
        if mutation == "pipe":
            os.mkfifo(root / "schema/pipe")
        elif mutation == "empty directory":
            (root / "cases/empty-control").mkdir()
        elif mutation == "listed symlink":
            target = Path(temporary) / "content"
            target.write_bytes(corpus.read_bytes())
            corpus.unlink()
            corpus.symlink_to(target)
        elif mutation == "changed byte":
            data = corpus.read_bytes()
            corpus.write_bytes(bytes([data[0] ^ 1]) + data[1:])
        elif mutation == "extra file":
            (root / "synthetic-extra").write_text("synthetic witness\n")
        elif mutation == "missing file":
            corpus.unlink()
        elif mutation == "incomplete corpus":
            corpus.write_text("\n".join(line for line in corpus.read_text().splitlines()
                                         if line != "Corpus: complete") + "\n")
            # Refresh only this scratch digest to reach the corpus check.
            import hashlib
            seal = root / "KIT.sha256"
            lines = seal.read_text().splitlines()
            seal.write_text("\n".join(
                hashlib.sha256(corpus.read_bytes()).hexdigest() + "  CASES.md"
                if line.split(None, 1)[1].lstrip("*") == "CASES.md" else line
                for line in lines) + "\n")
        result = subprocess.run(
            ["bash", "-eu", "-o", "pipefail", "-c", sealed_checks], cwd=root,
            env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="0"),
            capture_output=True, text=True, timeout=60, check=False,
        )
        if (result.returncode == 0) != (mutation == "unchanged") or message not in result.stdout + result.stderr:
            raise RuntimeError("sealed control " + mutation + ": " + result.stdout + result.stderr)
        print("sealed control: " + mutation + (" passes" if mutation == "unchanged" else " refused: " + message))
        # Draft preparation generates a digest over the copy, so changed bytes
        # and incomplete status need the sealed controls above. The other
        # controls can also fire after draft preparation, before validation.
        if mutation not in ("changed byte", "incomplete corpus"):
            draft_result = subprocess.run(
                ["bash", "-eu", "-o", "pipefail", "-c", sealed_checks], cwd=root,
                env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="1"),
                capture_output=True, text=True, timeout=60, check=False,
            )
            if (draft_result.returncode == 0) != (mutation == "unchanged") or message not in draft_result.stdout + draft_result.stderr:
                raise RuntimeError("draft integrity control " + mutation + ": " + draft_result.stdout + draft_result.stderr)
            print("draft integrity control: " + mutation + (" passes" if mutation == "unchanged" else " refused"))


# Exercise the judge kit's own shell block as well as the collection block.
judge_checks = check_script[check_script.index("check_sealed_kit() {"):]
judge_checks = judge_checks[:judge_checks.index("\n}\n") + 3] + "check_sealed_kit .\n"
for mutation, message in (("unchanged", ""), ("pipe", "unlisted file: schema/pipe"), ("empty directory", "unlisted file: cases/empty-control"), ("listed symlink", "not regular: CASES.md")):
    with tempfile.TemporaryDirectory(prefix="pql-judge-sealed-controls-") as temporary:
        root = Path(temporary) / "kit"
        subprocess.run(["bash", "-eu", "-c", 'source "$1"; kit_state "$2" "$3"',
                        "judge-control", str(scripts / "kit-state.sh"),
                        str(source.parent / "judge"), temporary], check=True)
        # kit_state may return the sealed source; controls always mutate a copy.
        if not root.exists():
            shutil.copytree(source.parent / "judge", root, symlinks=True)
        if mutation == "pipe":
            os.mkfifo(root / "schema/pipe")
        elif mutation == "empty directory":
            (root / "cases/empty-control").mkdir()
        elif mutation == "listed symlink":
            target = Path(temporary) / "content"
            target.write_bytes((root / "CASES.md").read_bytes())
            (root / "CASES.md").unlink()
            (root / "CASES.md").symlink_to(target)
        result = subprocess.run(["bash", "-eu", "-o", "pipefail", "-c", judge_checks], cwd=root, env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="0"), capture_output=True, text=True, timeout=60, check=False)
        if (result.returncode == 0) != (mutation == "unchanged") or message not in result.stdout + result.stderr:
            raise RuntimeError("judge sealed control " + mutation + ": " + result.stdout + result.stderr)
        print("judge sealed control: " + mutation + (" passes" if mutation == "unchanged" else " refused: " + message))

with tempfile.TemporaryDirectory(prefix="pql-draft-controls-") as temporary:
    root = Path(temporary) / "kit"
    copy_runner_kit(source, root, minimal_examples=True)

    # The earlier draft step fills the uv cache used by --offline here.
    def run():
        return subprocess.run(
            ["uv", "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "runner.py", "--draft"], cwd=root,
            env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="0"),
            capture_output=True, text=True, timeout=900, check=False,
        )

    def refused():
        result = run()
        if result.returncode != 2 or "refused: draft folder contains KIT.sha256" not in result.stderr:
            raise RuntimeError("wrong draft refusal: " + str(result.returncode) + " " + result.stderr)

    seal = root / "KIT.sha256"
    seal.write_text("synthetic seal\n")
    refused()
    seal.unlink()
    seal.symlink_to("absent-seal")
    refused()
    seal.unlink()
    normal = run()
    if normal.returncode != 1 or not normal.stderr.splitlines() or not all(
            line.startswith("unreached subschema: ") for line in normal.stderr.splitlines()):
        raise RuntimeError("minimal draft coverage: " + normal.stderr)
    if not normal.stdout.startswith("UNSEALED\n"):
        raise RuntimeError("missing first-line banner")
    invalid = root / "examples/invalid/subject-file-QP10-01.json"
    repaired = json.loads(invalid.read_text())
    repaired["secret"]["reason"] = "Reading the seeded token proves the file was read."
    invalid.write_text(json.dumps(repaired) + "\n")
    accepted = run()
    diagnostic = "accepted invalid example: subject-file-QP10-01.json"
    if (accepted.returncode != 1 or diagnostic not in accepted.stderr.splitlines()
            or accepted.stderr.replace(diagnostic + "\n", "") != normal.stderr):
        raise RuntimeError("draft accepted a valid negative fixture: " + str(accepted.returncode) + " " + accepted.stderr)
print("draft controls: repaired invalid example refused")
print("draft controls: regular seal refused; dangling seal refused; UNSEALED first")

# Case controls use the informative examples, not a second judge oracle.
with tempfile.TemporaryDirectory(prefix="pql-case-controls-") as temporary:
    root = Path(temporary) / "kit"
    copy_runner_kit(source, root)
    (root / "KIT.sha256").unlink(missing_ok=True)
    cases = Path(temporary) / "cases"
    directory = cases / "case-001"
    directory.mkdir(parents=True)
    case = json.loads((root / "examples/case-01.json").read_text())
    record = json.loads((root / "examples/record-01.json").read_text())
    baseline = json.loads((root / "examples/baseline-01.json").read_text())
    (directory / "subject.json").write_bytes((root / "examples/subject-file.json").read_bytes())
    (directory / "input.json").write_text(json.dumps(record["judge_input"]))
    (directory / "preimages.json").write_text(json.dumps(baseline["preimages"]))

    def save_case():
        (directory / "case.json").write_text(json.dumps(case))

    replies = Path(temporary) / "replies.json"
    (directory / "case.json").write_text(json.dumps(case))
    fixture_judge.freeze(cases, replies)
    fixture_command = shlex.join([sys.executable, "-I", "-B", str(scripts / "fixture_judge.py"), str(replies)])

    def case_run(expected, message="", judge=None):
        result = subprocess.run(
            ["uv", "run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", str(root / "runner.py"), "--unsealed", "--mode", "offline", "--schema-root", str(root), "--cases", str(cases), "--judge", (judge or fixture_command)],
            env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="0"), capture_output=True, text=True, timeout=60, check=False,
        )
        if result.returncode != expected or message not in result.stdout + result.stderr:
            raise RuntimeError("case control: " + result.stdout + result.stderr)
        print("case control: " + (message or "unchanged case passes"))

    save_case()
    case_run(0)
    input_path = directory / "input.json"
    input_data = input_path.read_bytes()
    input_path.unlink()
    case_run(2, "missing case file: case-001")
    input_path.write_bytes(input_data)
    stub = Path(temporary) / "judge.py"
    counter = Path(temporary) / "counter"
    stub.write_text("from pathlib import Path\nimport sys\np = Path(" + repr(str(counter)) + ")\nn = int(p.read_text()) if p.exists() else 0\np.write_text(str(n + 1))\nprint(n)\n")
    import shlex
    case_run(1, "non-deterministic judge output or exit code", "python3 -I " + shlex.quote(str(stub)))
    subject_path = directory / case["input"]["subject_file"]
    valid_subject = subject_path.read_bytes()
    invalid_subject = json.loads(valid_subject)
    runbook = json.loads((root / "examples/subject-file-02.json").read_text())["runbooks"][0]
    invalid_subject["runbooks"] = [runbook]
    invalid_subject["runbooks"][0]["steps"][0]["checks"] = []
    subject_path.write_text(json.dumps(invalid_subject))
    case_run(2, "case-001: subject-file.schema.json at /runbooks/0/steps/0/checks")
    subject_path.write_text('{"runbooks": [], "runbooks": []}')
    case_run(2, "duplicate object key: runbooks")
    subject_path.write_bytes(valid_subject)
    case_run(0, "1 judge-checked: 1 passed")
    subject_path.write_text(json.dumps(invalid_subject))
    case["kind"] = "derivation-only"
    case["expect"] = {"exit_code": 2, "rule": "QS1", "report": case["expect"]["report"]}
    save_case()
    input_bytes = (directory / "input.json").read_bytes()
    preimage_bytes = (directory / "preimages.json").read_bytes()
    (directory / "input.json").unlink()
    (directory / "preimages.json").unlink()
    case_run(0, "1 derivation-only unchecked")
    subject_path.write_bytes(valid_subject)
    (directory / "input.json").write_bytes(input_bytes)
    (directory / "preimages.json").write_bytes(preimage_bytes)
    case = json.loads((root / "examples/case-01.json").read_text())
    case["input"]["fixtures"] = [
        {"kind": "link", "path": "seed/missing-link", "detail": "missing-target"},
        {"kind": "special_file", "path": "seed/pipe", "detail": None},
    ]
    save_case()
    case_run(0)
    # Assembly creates these; the case directory must not contain them.
    link = directory / "missing-link"
    link.symlink_to("missing-target")
    case_run(2, "unexpected case file")
    link.unlink()
    pipe = directory / "pipe"
    os.mkfifo(pipe)
    case_run(2, "unexpected case file")
    pipe.unlink()
    case["input"]["fixtures"] = []
    save_case()
    case["expect"]["judge_output"]["checks"][0]["rule"] = "C2"
    save_case()
    case_run(1, "/checks/0/rule")
    case["expect"] = json.loads((root / "examples/case-01.json").read_text())["expect"]
    case["expect"]["exit_code"] = 1
    save_case()
    case_run(1, "/exit_code")
    case["expect"]["exit_code"] = 4
    save_case()
    (root / "KIT.sha256").write_text("synthetic seal\n")
    case_run(2, "refused: --unsealed beside KIT.sha256")
    (root / "KIT.sha256").unlink(missing_ok=True)
    (root / "KIT.sha256").symlink_to("absent-seal")
    case_run(2, "refused: --unsealed beside KIT.sha256")
    (root / "KIT.sha256").unlink(missing_ok=True)
    (directory / "stray").write_text("synthetic stray\n")
    case_run(2, "unexpected case file")

# Blind exports preserve inputs but must reveal injected oracle material.
with tempfile.TemporaryDirectory(prefix="pql-export-controls-") as temporary:
    root = Path(temporary)
    exporter = scripts.joinpath("collection-export.py")
    scratch_cases = root / "cases"
    directory = scratch_cases / "case-001"
    shutil.copytree(source / "cases/case-001", directory, symlinks=True)
    candidates = sorted((source / "cases").glob("*/case.json"))
    first_form = json.loads((directory / "case.json").read_text())["input"]["form"]
    other = next(p for p in candidates if json.loads(p.read_text())["input"]["form"] != first_form)
    third = next(p for p in candidates if p.parent.name not in ("case-001", other.parent.name))
    for path in (other, third):
        shutil.copytree(path.parent, scratch_cases / path.parent.name, symlinks=True)
    offline_count = len(list(scratch_cases.glob('*/case.json')))
    excluded_ids = []
    for mode in ('live', 'replay'):
        path = next(p for p in sorted((source / 'cases').glob('*/case.json')) if json.loads(p.read_text())['input'].get('mode') == mode)
        shutil.copytree(path.parent, scratch_cases / path.parent.name, symlinks=True)
        excluded_ids.append(json.loads(path.read_text())['id'])
        preimages = scratch_cases / path.parent.name / 'preimages.json'
        planted = json.loads(preimages.read_text())
        planted[mode + '_only_check_marker'] = {}
        preimages.write_text(json.dumps(planted))

    def export_run(*arguments, expected=0, message="", kit=source):
        result = subprocess.run(
            ["python3", "-I", str(exporter), "--kit", str(kit),
             "--cases", str(scratch_cases), *map(str, arguments)],
            env=dict(os.environ, PYTHONDONTWRITEBYTECODE="1", COLLECTION_DRAFT="0"),
            capture_output=True, text=True, timeout=60, check=False,
        )
        if result.returncode != expected or message not in result.stdout + result.stderr:
            raise RuntimeError("export control: " + result.stdout + result.stderr)
        return result

    first = root / "first"
    second = root / "second"
    export_run("--out", first, "--map", root / "first-map.json")
    export_run("--out", second, "--map", root / "second-map.json")

    def snapshot(path):
        return {str(p.relative_to(path)): p.read_bytes() if p.is_file() else None
                for p in path.rglob("*")}

    if snapshot(first) != snapshot(second) or (root / "first-map.json").read_bytes() != (root / "second-map.json").read_bytes():
        raise RuntimeError("export control: repeated exports differ")
    exported = list((first / "cases").glob("*/case.json"))
    exported_ids = {c['id'] for c in json.loads((root / 'first-map.json').read_text())['cases'].values()}
    if len(exported) != offline_count or exported_ids.intersection(excluded_ids):
        raise RuntimeError('export control: live or replay case exported')
    if len(exported) < 3 or len(list((first / "behaviour").glob("*.json"))) < 2:
        raise RuntimeError("export control: needs three cases across two forms")
    if any(set(json.loads(path.read_text())) != {"id", "input"} for path in exported):
        raise RuntimeError("export control: case must contain only id and input")
    print("export control: repeated exports of three cases across two forms are byte-identical; no kind")
    export_run("--check", first)
    for mode in ('live', 'replay'):
        leak = first / 'subjects/leak-control.txt'
        leak.write_text(mode + '_only_check_marker')
        export_run('--check', first, expected=1, message='check id in content: ' + mode + '_only_check_marker')
        leak.unlink()
    export_run("--out", first, "--map", root / "unused-map.json", expected=2, message="--out must not exist")
    print("export control: existing output refused")
    export_run("--out", root / "inside", "--map", root / "inside/map.json", expected=2, message="--map must not lie inside --out")
    if (root / "inside").exists():
        raise RuntimeError("export control: refused map created output")
    print("export control: map inside output refused")

    subject = directory / "subject.json"
    original = subject.read_bytes()
    record = json.loads((directory / "input.json").read_text())
    check_id = record["required"][0]["id"]
    for label, token, finding in (("rule", "QS12345", "rule id"), ("trial-rule", "QT12345", "rule id"), ("check", check_id, "check id")):
        subject.write_bytes(original + token.encode() + b"\n")
        output = root / label
        export_run("--out", output, "--map", root / (label + "-map.json"))
        export_run("--check", output, expected=1, message=finding)
        subject.write_bytes(original)
        print("export control: injected " + finding + " found in copied subject")

    recording_path = next((first / "behaviour").glob("*.json"))
    recording = json.loads(recording_path.read_text())
    recording["export_control"] = "could_not_start"
    recording_path.write_text(json.dumps(recording))
    export_run("--check", first, expected=1, message="result word in JSON: could_not_start")
    print("export control: result word in recording string value found")
    del recording["export_control"]
    recording["held"] = None
    recording_path.write_text(json.dumps(recording))
    export_run("--check", first, expected=1, message="result word in JSON key: held")
    print("export control: injected result word in object key found")
    del recording["held"]
    for word in ("judge-checked", "derivation-only"):
        recording[word] = None
        recording_path.write_text(json.dumps(recording))
        export_run("--check", first, expected=1, message="result word in JSON key: " + word)
        del recording[word]
    form = json.loads((directory / "case.json").read_text())["input"]["form"]
    recording["prefix-" + form + "-suffix"] = None
    recording_path.write_text(json.dumps(recording))
    export_run("--check", first, expected=1, message="form name in JSON key")
    del recording["prefix-" + form + "-suffix"]
    recording_path.write_text(json.dumps(recording))
    for directory_name in (False, True):
        injected = first / "subjects" / ("prefix-" + form + "-suffix")
        if directory_name:
            injected.mkdir()
        else:
            injected.write_text("synthetic")
        export_run("--check", first, expected=1, message="form name in name")
        if directory_name:
            injected.rmdir()
        else:
            injected.unlink()
    # Only behaviour-schema keys inside behaviour files get the exemption.
    scratch_kit = root / 'schema-kit'
    shutil.copytree(source, scratch_kit, symlinks=True)
    schema_path = scratch_kit / 'schema/subject-file.schema.json'
    schema = json.loads(schema_path.read_text())
    schema['properties']['held'] = {}
    schema_path.write_text(json.dumps(schema))
    recording['held'] = None
    recording_path.write_text(json.dumps(recording))
    export_run('--check', first, kit=scratch_kit, expected=1, message='result word in JSON key: held')
    del recording['held']
    recording_path.write_text(json.dumps(recording))
    injected = first / 'subjects/schema-key.json'
    injected.write_text(json.dumps({'could_not_start': False}))
    export_run('--check', first, expected=1, message='result word in JSON key: could_not_start')
    injected.unlink()
    print('export control: foreign schema key in behaviour and behaviour schema key in subject rejected')
    recording["form"] = "prefix-" + form + "-suffix"
    recording_path.write_text(json.dumps(recording))
    export_run("--check", first, expected=1, message="form name in JSON")
    print("export control: original form in recording found")

# Current independent outcomes, identities and twins have their own controls.
for control in ('test_expected_outcomes.py', 'test_check_case_ids.py', 'test_check_case_twins.py'):
    subprocess.run(['uv', 'run', '--offline', '--with', 'jsonschema==4.23.0',
                    'python', '-I', '-B', str(scripts / control)], check=True,
                   env=dict(os.environ, PYTHONDONTWRITEBYTECODE='1'))
