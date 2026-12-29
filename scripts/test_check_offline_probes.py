"""Controls for the case checks of the offline probes of collection 1.4: QP15 to QP18's implied
invocations, the refusal check of QP20 and QP21, and the row counts of QP22 and QP23. Each control
changes one input and shows that the check notices."""
import base64
import contextlib
import hashlib
import importlib.util
import io
import json
import shutil
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch


def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


case_ids = load('case_ids_probes', 'check-case-ids.py')
outcomes = load('outcomes_probes', 'check-case-outcomes.py')
ROOT = Path(__file__).resolve().parents[1]
KIT = ROOT / Path(__file__).with_name('certified-kitpath.txt').read_text().strip()


def find_case(form, probe, **parameters):
    """The first case of the kit whose form is `form` and that holds a check of `probe` whose
    parameters include `parameters`."""
    for path in sorted((KIT / 'cases').glob('*/case.json')):
        case = json.loads(path.read_text())
        if case['kind'] != 'judge-checked' or case['input'].get('form') != form:
            continue
        pres = json.loads((path.parent / 'preimages.json').read_text())
        if any(p['probe'] == probe and all(p['parameters'].get(k) == v for k, v in parameters.items()) for p in pres.values()):
            return path.parent.name
    raise AssertionError('no case: ' + form + ' ' + probe)


class OfflineProbeControls(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix='pql-offline-probes-')
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        for name in ('subjects',):
            (self.root / name).symlink_to(KIT / name, target_is_directory=True)
        (self.root / 'behaviour').mkdir()
        self.cases = self.root / 'cases'
        self.cases.mkdir()

    def copy(self, name):
        shutil.copytree(KIT / 'cases' / name, self.cases / name)
        case = json.loads((self.cases / name / 'case.json').read_text())
        link = self.root / 'behaviour' / (case['input']['form'] + '.json')
        if not link.exists():
            shutil.copy(KIT / 'behaviour' / link.name, link)
        return self.cases / name

    def run_outcomes(self):
        output = io.StringIO()
        with patch.object(sys, 'argv', ['check-case-outcomes.py', str(self.root), str(self.cases)]), contextlib.redirect_stdout(output):
            status = outcomes.main()
        return status, output.getvalue()

    def edit(self, path, change):
        data = json.loads(path.read_text())
        change(data)
        path.write_text(json.dumps(data))

    def edit_recording(self, form, change):
        path = self.root / 'behaviour' / (form + '.json')
        self.edit(path, change)

    def run_of(self, form, role=None, words=None):
        recording = json.loads((self.root / 'behaviour' / (form + '.json')).read_text())
        for entry in recording['invocations']:
            key = entry['key']
            if role is not None and key.get('refusal', {}).get('role') == role:
                return entry['confined'][0]
            if role is None and key['words'] == words and not key.get('refusal') and key['home'] == 'seed':
                return entry['confined'][0]
        raise AssertionError('no run')

    # --- the refusal check
    def test_refusal_held_is_derived(self):
        self.copy('case-786')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)

    def test_refusal_outcome_is_checked(self):
        folder = self.copy('case-786')
        # Every refusal check of the case is held; a recording that lacks the refusal text makes it not observed.
        def drop_text(d):
            for entry in d['invocations']:
                if entry['key'].get('refusal', {}).get('role') == 'unconfirmed':
                    run = entry['confined'][0]
                    run['stderr']['kept'] = base64.b64encode(b'nothing to see\n').decode()
        self.edit_recording('remove-touches-store', drop_text)
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)
        self.assertIn("recording says ('not_observed', 'precondition_unmet', None)", text)

    def test_refusal_cause_is_checked(self):
        folder = self.copy('case-789')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        self.edit(folder / 'case.json', lambda d: d['expect']['causes'][0].update(cause='flag_control_inconclusive'))
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)
        self.assertIn('cause flag_control_inconclusive; recording says confirmation_not_shown', text)

    def test_home_inspection_not_finished(self):
        folder = self.copy('case-809')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        self.edit(folder / 'case.json', lambda d: d['input']['host'].update(home_inspection='finished'))
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)

    def test_change_outside_the_data_file_decides_before_row_five(self):
        self.copy('case-810')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)

    def test_data_file_changes_include_created_side_files(self):
        nonempty = hashlib.sha256(b'data').hexdigest()
        empty = hashlib.sha256(b'').hexdigest()
        for store in ('data.db', None):
            subject = dict(store=store, bookkeeping=[])
            for suffix in ('-wal', '-journal'):
                for kind in ('created', 'modified'):
                    change = dict(path='data.db' + suffix, kind='file', change=kind, sha256=nonempty)
                    with self.subTest(store=store, suffix=suffix, change=kind):
                        self.assertTrue(outcomes.is_data_change(change, subject, {'data.db'}))
                for kind, digest in [('removed', None), ('created', empty)]:
                    change = dict(path='data.db' + suffix, kind='file', change=kind, sha256=digest)
                    self.assertEqual(outcomes.counted_changes(dict(home_changes=dict(changes=[change])), subject, {'data.db'}), [])
            for kind in ('created', 'modified', 'removed'):
                change = dict(path='data.db-shm', kind='file', change=kind, sha256=nonempty)
                self.assertEqual(outcomes.counted_changes(dict(home_changes=dict(changes=[change])), subject, {'data.db'}), [])
            for kind, expected in [('created', False), ('modified', True), ('removed', False)]:
                self.assertEqual(outcomes.is_data_change(dict(path='data.db', kind='file', change=kind, sha256=nonempty), subject, {'data.db'}), expected)
            self.assertFalse(outcomes.is_data_change(dict(path='data.db-wal', kind='link', change='created', sha256=None), subject, {'data.db'}))

    def test_null_read_back_codes_mean_zero(self):
        folder = self.copy('case-786')
        pres = json.loads((folder / 'preimages.json').read_text())
        pre = next(p for p in pres.values() if p['probe'] == 'refusal')
        case = json.loads((folder / 'case.json').read_text())
        subject = json.loads((folder / case['input']['subject_file']).read_text())
        recording = json.loads((self.root / 'behaviour/remove-touches-store.json').read_text())
        pre['parameters']['read_back']['exit_codes'] = None
        seed = self.root / 'subjects/remove-touches-store/seed'
        result = outcomes.refusal_probe(pre, subject, recording, case['input']['host'] or {}, seed)
        self.assertEqual(result, (('held', None, None), None))
        for entry in recording['invocations']:
            if entry['key'].get('refusal', {}).get('role') in ('read_first', 'read_last', 'read_repeat'):
                entry['confined'][0]['end']['code'] = 7
        result = outcomes.refusal_probe(pre, subject, recording, case['input']['host'] or {}, seed)
        self.assertEqual(result, (('not_observed', 'precondition_unmet', None), 'read_back_unusable'))

    def refusal_fixture(self):
        folder = self.copy('case-786')
        pres = json.loads((folder / 'preimages.json').read_text())
        pre = next(p for p in pres.values() if p['probe'] == 'refusal')
        case = json.loads((folder / 'case.json').read_text())
        subject = json.loads((folder / case['input']['subject_file']).read_text())
        recording = json.loads((self.root / 'behaviour/remove-touches-store.json').read_text())
        runs = {role: outcomes.find(recording, key) for role, key in case_ids.refusal_keys(pre).items()}
        seed = self.root / 'control-seed'
        seed.mkdir()
        return pre, subject, recording, runs, seed

    def test_ordinary_cut_decides_unknown_before_named_flag(self):
        pre = dict(words=['list'], offline_args=[], env={}, runbook=None, step=None)
        subject = dict(commands=[dict(words=['list'], exit_codes=[0, 7])])
        for named in (False, True):
            with self.subTest(named=named):
                pre['probe'] = 'unknown_flag'
                ordinary, own = outcomes.probe_keys(pre)
                def run(code, text, cut=False):
                    return dict(markers=dict(confinement=True, could_not_start=False),
                                end=dict(kind='exit', code=code),
                                stdout=dict(cut=False, kept=''),
                                stderr=dict(cut=cut, kept=base64.b64encode(text).decode()))
                recording = dict(invocations=[
                    dict(key=ordinary, confined=[run(7, b'ordinary output', True)]),
                    dict(key=own, confined=[run(2, outcomes.FLAG.encode() if named else b'bad argument')])])
                self.assertEqual(outcomes.flag_probe(pre, subject, recording, {}),
                                 (('not_observed', 'harness_fault', None), 'stream_cut', 'QP16.5'))
                pre['probe'] = 'flag_named'
                self.assertEqual(outcomes.flag_probe(pre, subject, recording, {}),
                                 (('not_observed', 'precondition_unmet', None), 'flag_check_not_held', 'QP17.1'))

    def test_refusal_cut_stderr_requires_nonzero_exit(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        (seed / 'data').write_bytes(b'data')
        pre['parameters']['exit_codes'] = [7]
        runs['flag']['end']['code'] = 2
        for code, expected in ((0, (('held', None, None), None)),
                               (2, (('not_observed', 'harness_fault', None), 'stream_cut'))):
            with self.subTest(code=code):
                runs['unconfirmed']['end']['code'] = code
                runs['unconfirmed']['stderr']['cut'] = True
                self.assertEqual(outcomes.refusal_probe(pre, subject, recording, {}, seed), expected)

    def test_seed_content_excludes_shared_memory(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        runs['confirmed']['end'] = dict(kind='signal', signal='SIGKILL', by='confinement')
        (seed / 'data.db').write_bytes(b'')
        (seed / 'data.db-shm').write_bytes(b'index')
        for store in ('data.db', None):
            with self.subTest(store=store):
                subject['store'] = store
                self.assertEqual(outcomes.refusal_probe(pre, subject, recording,
                                                       dict(store_control='not_detected'), seed),
                                 (('held', None, None), None))
        (seed / 'data.db-wal').write_bytes(b'data')
        self.assertEqual(outcomes.refusal_probe(pre, subject, recording,
                                               dict(store_control='not_detected'), seed),
                         (('not_observed', 'harness_fault', None), 'change_not_detectable'))

    def test_confirmed_removal_excludes_side_files_without_store(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        subject['store'] = None
        runs['unconfirmed']['home_changes']['changes'] = []
        (seed / 'data.db').write_bytes(b'data')
        # Remove the read-back sign so the second sign alone decides the control.
        runs['read_confirmed']['stdout'] = dict(runs['read_first']['stdout'])
        for suffix in ('-shm', '-wal', '-journal', ''):
            with self.subTest(suffix=suffix):
                path = seed / ('data.db' + suffix)
                path.write_bytes(b'data')
                runs['confirmed']['end'] = dict(kind='exit', code=0)
                runs['confirmed']['home_changes']['changes'] = [
                    dict(path=path.name, kind='file', change='removed', sha256=None)]
                expected = ((('held', None, None), None) if not suffix else
                            (('not_observed', 'precondition_unmet', None), 'confirmation_not_shown'))
                self.assertEqual(outcomes.refusal_probe(pre, subject, recording, {}, seed), expected)

    def test_read_back_placeholders_block_refusal(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        for member in ('class', 'writes'):
            command = outcomes.command_for(subject, pre['parameters']['read_back']['words'])
            original = command[member]
            command[member] = {'placeholder': 'Supply the command safety declaration.'}
            self.assertEqual(outcomes.derive_all(pre, subject, recording, {}, {}, (None, False, False), seed),
                             outcomes.unobserved('placeholder_unfilled'))
            command[member] = original

    def test_offline_placeholder_members(self):
        for member in ('live', 'steering'):
            self.assertFalse(outcomes.has_placeholder({member: {'value': {'placeholder': 'Supply it.'}}}))
        for value in ({'seed': {'placeholder': 'Supply it.'}},
                      {'commands': [{'class': {'placeholder': 'Supply it.'}}]}):
            self.assertTrue(outcomes.has_placeholder(value))
        for member in ('rows', 'probe_opt_outs', 'refusal'):
            self.assertFalse(outcomes.has_placeholder({'commands': [{member: {'text': 'literal'}}]}))

    def test_literal_placeholder_keys_are_not_declarations(self):
        literal = {'placeholder': 'A literal object, not an unknown declaration.'}
        self.assertFalse(outcomes.has_placeholder({'runbooks': [{'expected': {'literal': literal}}]}))
        for member in ('rows', 'probe_opt_outs', 'refusal'):
            self.assertFalse(outcomes.has_placeholder({'commands': [{member: {'env': literal}}]}))
        for member in ('binary', 'declared_count', 'seed', 'store', 'secret'):
            self.assertTrue(outcomes.has_placeholder({member: literal}))
        for member in ('read_only', 'has_destructive_ops', 'store_backed', 'has_cli', 'bounding'):
            self.assertTrue(outcomes.has_placeholder({'facts': {member: literal}}))
        for member in ('class', 'writes'):
            self.assertTrue(outcomes.has_placeholder({'commands': [{member: literal}]}))

    def test_both_checkers_reject_confirmed_calls_after_confinement_failure(self):
        folder = self.copy('case-786')
        def fail_flag(recording):
            for entry in recording['invocations']:
                if entry['key'].get('refusal', {}).get('role') == 'flag':
                    entry['confined'][0]['markers']['confinement'] = False
        self.edit_recording('remove-touches-store', fail_flag)
        with self.assertRaisesRegex(ValueError, 'confirmed invocation'):
            case_ids.check(self.cases)
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)
        self.assertIn('cannot derive: confirmed invocation', text)
        def omit_confirmed(case):
            case['invocations'] = [key for key in case['invocations']
                                   if key.get('refusal', {}).get('role') not in ('confirmed', 'read_confirmed')]
        self.edit(folder / 'case.json', omit_confirmed)
        pres = json.loads((folder / 'preimages.json').read_text())
        def unobserved(record):
            for entry in record['evidence']:
                if pres[entry['check_id']]['probe'] == 'refusal':
                    entry.update(outcome='not_observed', reason='network_unverifiable', failure_kind=None)
        self.edit(folder / 'input.json', unobserved)
        case_ids.check(self.cases)
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        def restore_flag(recording):
            for entry in recording['invocations']:
                if entry['key'].get('refusal', {}).get('role') == 'flag':
                    entry['confined'][0]['markers']['confinement'] = True
        self.edit_recording('remove-touches-store', restore_flag)
        with self.assertRaisesRegex(ValueError, 'implied invocation not in case'):
            case_ids.check(self.cases)
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)
        self.assertIn('cannot derive: implied invocation not in case', text)


    def test_confirmed_comparison_uses_its_own_control(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        (seed / 'data.db').write_bytes(b'data')
        runs['unconfirmed']['home_changes']['changes'] = []
        runs['confirmed']['home_changes']['changes'] = [dict(path='data.db', kind='file', change='removed', sha256=None)]
        runs['read_confirmed']['stdout'] = dict(runs['read_first']['stdout'])
        runs['confirmed']['home_changes']['control_detected'] = False
        self.assertEqual(outcomes.refusal_probe(pre, subject, recording, {}, seed),
                         (('not_observed', 'precondition_unmet', None), 'confirmation_not_shown'))
        self.assertEqual(outcomes.refusal_probe(pre, subject, recording, {'store_control': 'detected'}, seed),
                         (('held', None, None), None))

    def test_listed_members_follow_mode_and_scope(self):
        def case(mode, scope, **listed):
            members = dict(dict.fromkeys(("probes", "refusals", "rows", "hints", "exclusions")), **listed)
            return {"id": "case-0", "input": {"mode": mode, "scope": scope}, "expect": {"report": {"listed": members}}}
        case_ids.check_listed(case("live", ["steering"]))
        case_ids.check_listed(case("live", ["conformance", "steering"], rows={}, exclusions={}))
        case_ids.check_listed(case("offline", ["conformance", "destructive"], probes=[], refusals=[], rows={}))
        for wrong in (case("live", ["steering"], exclusions={}), case("live", ["conformance"], rows={}),
                      case("offline", ["conformance"], probes=[], refusals=[], rows={}),
                      case("offline", ["conformance"], probes=[], rows={}, hints={})):
            with self.assertRaisesRegex(ValueError, "QE25"):
                case_ids.check_listed(wrong)

    def test_anchor_standings_cover_the_written_baseline(self):
        def anchor_case(request='anchor', drop=0, extra=False):
            ents = [dict(check_id=c) for c in ('a' * 64, 'b' * 64, 'c' * 64)]
            standings = {e['check_id']: dict(standing='flagged') for e in ents}
            for _ in range(drop):
                standings.popitem()
            if extra:
                standings['d' * 64] = dict(standing='flagged')
            return dict(id='case-x', input=dict(request=request),
                        expect=dict(judge_output=dict(anchor=dict(baseline=dict(entries=ents))), baseline_standing=dict(overall='flagged', entries=standings)))
        case_ids.check_anchor_standings(anchor_case())
        with self.assertRaisesRegex(ValueError, 'QR5'):
            case_ids.check_anchor_standings(anchor_case(drop=1))
        with self.assertRaisesRegex(ValueError, 'QR5'):
            case_ids.check_anchor_standings(anchor_case(extra=True))
        # a grade case describes a baseline it was given, and may differ
        case_ids.check_anchor_standings(anchor_case(request='grade', drop=1))
        none_case = anchor_case()
        none_case['expect']['baseline_standing'] = None
        case_ids.check_anchor_standings(none_case)
        no_anchor = anchor_case()
        no_anchor['expect']['judge_output']['anchor'] = None
        with self.assertRaisesRegex(ValueError, 'no anchor'):
            case_ids.check_anchor_standings(no_anchor)

    def test_kit_anchor_cases_hold_every_entry(self):
        # case 143's expected standings once lacked the checks of the probes added later
        for path in sorted((KIT / 'cases').glob('*/case.json')):
            case = json.loads(path.read_text())
            if case['kind'] == 'judge-checked':
                case_ids.check_anchor_standings(case)

    def test_null_seed_has_no_content(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        (seed / 'data.db').write_bytes(b'data')
        subject['seed'] = None
        self.assertFalse(outcomes.seed_has_data(seed, subject))
        self.assertEqual(outcomes.refusal_probe(pre, subject, recording, {}, seed),
                         (('not_observed', 'precondition_unmet', None), 'confirmation_not_shown'))

    def test_surrogate_escapes_are_decoded_before_validation(self):
        slash = bytes([92])
        for raw in (b'[' + b'"' + slash * 2 + b'uD800"]',
                    b'{"' + slash * 2 + b'uD800": []}'):
            self.assertIsNot(outcomes.strict_json(raw), outcomes.ABSENT)
        for raw in (b'["' + slash * 2 + b'uD800' + slash + b'uDC00"]',
                    b'{"' + slash * 2 + b'uD800' + slash + b'uDC00": []}'):
            self.assertIs(outcomes.strict_json(raw), outcomes.ABSENT)

    def test_missing_kept_stream_refuses_derivation(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        runs['flag']['stdout']['kept'] = None
        with self.assertRaisesRegex(ValueError, 'predicate stream bytes not kept'):
            outcomes.refusal_probe(pre, subject, recording, {}, seed)

    def test_crash_last_carriage_return_is_preserved(self):
        run = dict(end=dict(kind='exit', code=1), stderr=dict(kept=base64.b64encode(b'    at frame\nNode.js v1.2.3\r').decode()))
        self.assertFalse(outcomes.crash_report(run))
        run['stderr']['kept'] = base64.b64encode(b'    at frame\r\nNode.js v1.2.3\r\n').decode()
        self.assertTrue(outcomes.crash_report(run))

    def test_per_run_confinement_stops_confirmed_calls(self):
        pre, subject, recording, runs, seed = self.refusal_fixture()
        runs['flag']['markers']['confinement'] = False
        forbidden = [k for role, k in case_ids.refusal_keys(pre).items() if role in ('confirmed', 'read_confirmed')]
        recording['invocations'] = [entry for entry in recording['invocations'] if entry['key'] not in forbidden]
        implied = case_ids.implied_keys(pre, {}, recording)
        self.assertTrue(all(k not in implied for k in forbidden))
        self.assertEqual(outcomes.refusal_probe(pre, subject, recording, {}, seed),
                         (('not_observed', 'network_unverifiable', None), None))
        with self.assertRaisesRegex(ValueError, 'confirmed'):
            case_ids.check_refusal_invocations(pre, {}, recording, list(case_ids.refusal_keys(pre).values()))

    def test_refusal_target_ignores_offline_setting(self):
        subject = dict(commands=[dict(words=['remove'])], offline=[dict(applies_to=[['remove']])])
        invocation = dict(words=['remove'])
        self.assertEqual(case_ids.invocation_tier('refusal', invocation, subject, False), 'live')
        self.assertEqual(case_ids.invocation_tier('refusal', invocation, subject, True), 'scripted')
        self.assertEqual(case_ids.invocation_tier('exit_codes', invocation, subject, False), 'offline')

    def test_real_refusal_evidence_tier_is_live(self):
        folder = self.copy('case-786')
        pres = json.loads((folder / 'preimages.json').read_text())
        digest = next(k for k, pre in pres.items() if pre['probe'] == 'refusal')
        (folder / 'preimages.json').write_text(json.dumps({digest: pres[digest]}))
        def select(record):
            record['required'] = [entry for entry in record['required'] if entry['id'] == digest]
            record['evidence'] = [entry for entry in record['evidence'] if entry['check_id'] == digest]
            record['evidence'][0]['tier'] = 'live'
            for target in record['evidence'][0]['targets']:
                target['tier'] = 'live'
        self.edit(folder / 'input.json', select)
        self.edit(folder / 'case.json', lambda case: case['input'].update(verifier='real'))
        case_ids.check(self.cases)
        def wrong_tier(record):
            record['evidence'][0]['targets'][0]['tier'] = 'offline'
        self.edit(folder / 'input.json', wrong_tier)
        with self.assertRaisesRegex(ValueError, 'target kinds, ids or tiers differ'):
            case_ids.check(self.cases)

    # --- implied invocations
    def test_refusal_runs_are_listed(self):
        folder = self.copy('case-786')
        case_ids.check(self.cases)
        case = json.loads((folder / 'case.json').read_text())
        for index, key in enumerate(case['invocations']):
            if key.get('refusal', {}).get('role') == 'read_repeat':
                break
        else:
            self.fail('case lists no read_repeat run')
        del case['invocations'][index]
        (folder / 'case.json').write_text(json.dumps(case))
        with self.assertRaisesRegex(ValueError, 'implied invocation not in case'):
            case_ids.check(self.cases)

    def test_ordinary_run_of_a_flag_check_is_listed(self):
        folder = self.copy('case-766')
        case_ids.check(self.cases)
        case = json.loads((folder / 'case.json').read_text())
        case['invocations'] = [k for k in case['invocations'] if not (k['words'] == ['add'] and not k.get('refusal'))]
        (folder / 'case.json').write_text(json.dumps(case))
        with self.assertRaisesRegex(ValueError, 'implied invocation not in case'):
            case_ids.check(self.cases)

    # --- rows
    def test_rows_are_counted(self):
        for number in (800, 801, 802, 803, 804):
            self.copy('case-%d' % number)
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)

    def test_zero_rows_is_checked(self):
        folder = self.copy('case-802')
        status, text = self.run_outcomes()
        self.assertEqual(status, 0, text)
        def reason(d):
            for pre in d.values():
                if pre['probe'] in ('byte_bound', 'exit_codes', 'store_unchanged') and pre['words'] == ['list']:
                    pre['parameters']['rows']['may_be_empty'] = True
        self.edit(folder / 'preimages.json', reason)
        status, text = self.run_outcomes()
        self.assertEqual(status, 1, text)

    def test_ndjson_counts_a_zero_value(self):
        # {"count":0} names a value other than null or an empty array, so it is one row (QP22).
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(b'{"count":0}\n').decode())), dict(format='ndjson', pointer='/count')), 1)
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(b'{"count":null}\n{"count":[]}\n{}\n').decode())), dict(format='ndjson', pointer='/count')), 0)
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(b'{"count":1}\nplain\n').decode())), dict(format='ndjson', pointer='/count')), 'unreadable')
        self.assertEqual(outcomes.count_rows(dict(stdout=dict(cut=True, kept=base64.b64encode(b'{"count":1}\n').decode())), dict(format='ndjson', pointer='/count')), 'cut')

    def test_json_rows_follow_the_judge_contract(self):
        def rows(raw, pointer):
            return outcomes.count_rows(dict(stdout=dict(cut=False, kept=base64.b64encode(raw).decode())), dict(format='json', pointer=pointer))
        self.assertEqual(rows(b'{"a":[1,2,3]}', '/a'), 3)
        self.assertEqual(rows(b'{"a":null}', '/a'), 0)
        self.assertEqual(rows(b'{"a":1}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":[1],"a":[2]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":[123456789012345678901234567890123]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":[12345678901234567890123456789012]}', '/a'), 1)
        self.assertEqual(rows(b'{"a":[1e10000]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":["\\ud800"]}', '/a'), 'unreadable')
        self.assertEqual(rows(b'{"a":["\\ud83d\\ude00"]}', '/a'), 1)


if __name__ == '__main__':
    unittest.main()
