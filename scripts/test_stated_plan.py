"""QL26 examples, independent digest oracle, and LR20 field coverage."""
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

import jsonschema

SPEC = importlib.util.spec_from_file_location("stated_plan", Path(__file__).with_name("stated_plan.py"))
plan = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(plan)
EXAMPLES = Path(__file__).resolve().parents[1] / (Path(__file__).with_name('kitpath.txt').read_text().strip() + '/examples')


def oracle(document):
    return hashlib.sha256(json.dumps(document, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode()).hexdigest()


class StatedPlan(unittest.TestCase):
    def example(self):
        return json.loads((EXAMPLES / "stated-plan-03.json").read_text())

    def test_example_digests(self):
        def restricted(node):
            self.assertNotIsInstance(node, float)
            if isinstance(node, str):
                self.assertTrue(node.isascii())
            elif isinstance(node, dict):
                for k, v in node.items():
                    restricted(k)
                    restricted(v)
            elif isinstance(node, list):
                for v in node:
                    restricted(v)
        paths = sorted(EXAMPLES.glob("stated-plan-*.json"))
        self.assertEqual(len(paths), 12)
        for path in paths:
            with self.subTest(example=path.name):
                document = json.loads(path.read_text())
                restricted(document)
                self.assertEqual(plan.digest(document), oracle(document))

    def test_steering_engine_digest_vector(self):
        root = EXAMPLES.parent / "cases/case-718"
        subject = json.loads((root / "subject.json").read_text())
        second = copy.deepcopy(subject["steering"]["prompts"][0])
        second["name"] = "another-prompt"
        subject["steering"]["prompts"].append(second)
        document = json.loads((root / "plan.json").read_text())
        document["digests"]["subject_file"] = hashlib.sha256(b"synthetic subject").hexdigest()
        document["digests"]["relay"] = "1" * 64
        document["steering"] = plan.steering_block(subject["steering"], subject["live"]["mcp"], "scripted", b"synthetic script", "100")
        self.assertEqual(document["plan_version"], "3")
        self.assertEqual((document["exclusions"], document["gaps"]), ([], []))
        self.assertEqual(plan.digest(document), oracle(document))
        history = plan.steering_block(subject["steering"], subject["live"]["mcp"], "scripted", b"synthetic script", "100", ["0", "0", "1"])
        self.assertEqual(history["expected"], "10.666688")
        subject["steering"]["estimate"] = "0.1000000000000000000000000000000001"
        exact = plan.steering_block(subject["steering"], subject["live"]["mcp"], "scripted", b"synthetic script", "100")
        self.assertEqual(exact["expected"], "3.2000000000000000000000000000000032")

    def test_lr20_fields(self):
        base = self.example()
        # Each row changes one schema-valid field from a passing plan.
        changes = {
            "request": "grade", "scope": ["conformance"], "origin": "https://other.widgets.example",
            "base_path": "/v2", "nonce": "1" * 32, "record_to": "/srv/recordings/other",
            "credentials.0.env": "OTHER_TOKEN", "credentials.0.location": {"cookie": "other_session"},
            "digests.subject_file": "1" * 64, "digests.binary": "2" * 64,
            "digests.mcp_executable": "3" * 64, "digests.relay": "4" * 64,
            "digests.seed": "5" * 64, "digests.computations": ["6" * 64],
            "digests.declared_files": ["7" * 64],
            "invocations.0.target.words": ["other"], "invocations.0.invocations": 12,
            "invocations.1.remote_write_runs": 2, "invocations.0.max_calls_per_invocation": 4,
            "invocations.0.cost_per_call": "0.003", "invocations.0.max_calls": 35,
            "invocations.0.max_cost": "0.07", "invocations.6.target.tool": "other_tool",
            "invocations.6.calls_per_start": 2, "invocations.6.invocations": 5,
            "invocations.6.max_calls_per_invocation": 3, "invocations.6.cost_per_call": "0.003",
            "invocations.0.bad_key_calls": 0, "invocations.0.forwarded_retries": 3,
            "invocations.6.forced_budget_calls": 7, "server_starts.count": 6,
            "server_starts.max_calls": 6, "enumerations.count": 3, "enumerations.max_pages": 101,
            "totals.calls": 183, "totals.cost": "0.365", "totals.unit": "calls",
            "worst_case.cost": "132", "notices": ["discovery_no_upstream", "stop_other_users"],
        }
        plan.validate(base)
        for field, value in changes.items():
            with self.subTest(field=field):
                changed = copy.deepcopy(base)
                keys = field.split(".")
                parent = changed
                for key in keys[:-1]:
                    parent = parent[int(key)] if isinstance(parent, list) else parent[key]
                parent[keys[-1]] = value
                self.assertNotEqual(plan.digest(changed), plan.digest(base))
        # mode is fixed by the schema: a change is refused, never silently hashed.
        changed = copy.deepcopy(base)
        changed["mode"] = "replay"
        with self.assertRaises(jsonschema.ValidationError):
            plan.digest(changed)

    def test_invalid_refused(self):
        document = self.example()
        plan.digest(document)
        document["nonce"] = "invalid"
        with self.assertRaises(jsonschema.ValidationError) as raised:
            plan.digest(document)
        self.assertEqual(list(raised.exception.path), ["nonce"])

    def test_excluded_arguments_and_once_ownership(self):
        root = Path(__file__).resolve().parents[1]
        base = json.loads((root / 'scripts/live-profiles/cli.json').read_text())
        base['subject_file_version'] = '1.3'
        check = dict(dimension='execution', predicate='exit_code', path=None, expected={'literal': 0},
                     precondition=None, exit_codes=None, expects_truncation=False, compares=None)
        def step(name, words):
            return dict(name=name, call={'words': words}, budget_seconds=30, checks=[check])
        for variant in ('live_args', 'store_only_args', 'once'):
            subject = copy.deepcopy(base)
            if variant == 'once':
                subject['live']['commands'][4]['remote_safe'] = 'once'
                subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
                subject['live']['runbooks'] = [
                    dict(name='removed', modes=['live'], steps=[step('writer', ['create']), step('blocked', ['get'])]),
                    dict(name='owner', modes=['live'], steps=[step('writer', ['create']), step('read', ['list'])]),
                    dict(name='repeat', modes=['live'], steps=[
                        step('before', ['list']), step('writer', ['create']), step('read', ['list'])])]
            else:
                longer = copy.deepcopy(subject['commands'][0])
                longer['words'] = ['list', 'detail']
                subject['commands'].append(longer)
                entry = copy.deepcopy(subject['live']['commands'][0])
                entry.update(words=longer['words'], must_not_run='Do not run.')
                subject['live']['commands'].append(entry)
                if variant == 'live_args':
                    subject['live']['commands'][0]['live_args'] = ['detail']
                else:
                    subject['live']['sync']['list']['store_only_args'] = ['detail']
                    subject['live']['sync']['enumeration'] = dict(
                        request=dict(method='GET', path='widgets', query=[], body=None),
                        paging='unpaged', end_marker=None, max_pages=1, seed_has_no_cursor=True)
            with self.subTest(variant=variant), tempfile.TemporaryDirectory() as temporary:
                directory = Path(temporary)
                path = directory / 'subject.json'
                path.write_text(json.dumps(subject))
                artifact = directory / 'artifact'
                artifact.write_bytes(b'synthetic')
                document = plan.build(path, request='grade', scope=['conformance'], nonce='0' * 32,
                    binary=artifact, relay=artifact, assets_directory=root / 'testdata/live-subject/assets')
                counts = {tuple(r['target']['words']): r['invocations'] for r in document['invocations']}
                if variant == 'live_args':
                    self.assertEqual(counts[('list',)], 0)
                elif variant == 'store_only_args':
                    self.assertIn('completeness-signaling', document['gaps'])
                    self.assertEqual(document['enumerations'], dict(count=0, max_pages=0))
                else:
                    self.assertEqual(counts[('create',)], 1)
                    self.assertEqual(counts[('list',)], 10)

    def test_runbook_prefix_and_unscoped_step_counts(self):
        root = Path(__file__).resolve().parents[1]
        base = json.loads((root / 'scripts/live-profiles/cli.json').read_text())
        base['subject_file_version'] = '1.3'
        check = dict(dimension='destructive-guard', predicate='exit_code', path=None,
                     expected={'literal': 0}, precondition=None, exit_codes=None,
                     expects_truncation=False, compares=None)
        def step(name, words, dimension='destructive-guard'):
            return dict(name=name, call={'words': words}, budget_seconds=30,
                        checks=[dict(check, dimension=dimension)])
        for variant in ('trim', 'unscoped'):
            subject = copy.deepcopy(base)
            if variant == 'trim':
                subject['live']['commands'][4]['remote_safe'] = 'once'
                subject['live']['commands'][1]['must_not_run'] = 'Do not run.'
                subject['live']['runbooks'] = [
                    dict(name='owner', modes=['live'], steps=[step('write', ['create'])]),
                    dict(name='prefix', modes=['live'], steps=[step('before', ['list']),
                        step('repeat', ['create']), step('blocked', ['get'], 'token-economy')])]
            else:
                subject['live']['runbooks'] = [dict(name='authored', modes=['live'],
                    steps=[step('write', ['create'])])]
            with self.subTest(variant=variant), tempfile.TemporaryDirectory() as tmp:
                directory = Path(tmp)
                path = directory / 'subject.json'
                path.write_text(json.dumps(subject))
                artifact = directory / 'artifact'
                artifact.write_bytes(b'synthetic')
                document = plan.build(path, request='grade', scope=['conformance'], nonce='0' * 32,
                    binary=artifact, relay=artifact, assets_directory=root / 'testdata/live-subject/assets')
                rows = {tuple(r['target']['words']): r for r in document['invocations']}
                self.assertEqual(rows[('create',)]['invocations'], 1 if variant == 'trim' else 6)
                self.assertEqual(rows[('create',)]['remote_write_runs'], 1 if variant == 'trim' else 6)
                self.assertEqual(rows[('list',)]['invocations'], 9 if variant == 'trim' else 8)
                self.assertIn('remote_writes', document['notices'])
                self.assertNotIn('token-economy', document['gaps'])

    def test_builder_examples(self):
        for number, subject_number in [(1, 11), (2, 13), (3, 14)]:
            with self.subTest(example=number), tempfile.TemporaryDirectory() as temporary:
                directory = Path(temporary)
                subject = directory / "subject.json"
                subject.write_bytes((EXAMPLES / f"subject-file-{subject_number:02}.json").read_bytes())
                (directory / "seed").mkdir()
                for filename in ["oracle/count.py", "oracle/has-rows.py", "oracle/has-rows", "python3", "seed_records.py", "expected_list.py", "has_rows.py"]:
                    artifact = directory / filename
                    artifact.parent.mkdir(exist_ok=True)
                    artifact.write_bytes(filename.encode())
                binary = directory / "binary"
                binary.write_bytes(b"synthetic binary")
                relay = directory / "relay"
                relay.write_bytes(b"synthetic relay")
                expected = json.loads((EXAMPLES / f"stated-plan-{number:02}.json").read_text())
                actual = plan.build(subject, request=expected["request"], scope=expected["scope"], nonce=expected["nonce"], binary=binary, relay=relay, record_to=expected["record_to"])
                # Examples specify synthetic artifact digests, not artifact bytes.
                # Everything else must reproduce the text's complete example.
                for field in expected:
                    if field != "digests":
                        self.assertEqual(actual[field], expected[field], field)
                self.assertEqual(actual["digests"]["subject_file"], hashlib.sha256(subject.read_bytes()).hexdigest())
                self.assertEqual(actual["digests"]["binary"], hashlib.sha256(b"synthetic binary").hexdigest())
                self.assertEqual(actual["digests"]["relay"], hashlib.sha256(b"synthetic relay").hexdigest())
                self.assertEqual(actual["digests"]["seed"], hashlib.sha256(b"[]").hexdigest())
                names = ["oracle/count.py", "oracle/has-rows.py"] if number < 3 else ["expected_list.py", "has_rows.py", "oracle/count.py", "oracle/has-rows.py", "seed_records.py"]
                self.assertEqual(actual["digests"]["declared_files"], [hashlib.sha256(n.encode()).hexdigest() for n in names])
                self.assertEqual(actual["digests"]["computations"], [] if number == 1 else [hashlib.sha256(b"python3" if number == 3 else b"oracle/has-rows").hexdigest()])


if __name__ == "__main__":
    unittest.main()
