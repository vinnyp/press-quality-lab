"""Controls for the offline cases of collection 1.5: the committed cases are what the builder writes, byte for byte."""
import importlib.util
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


def module(name, file):
    spec = importlib.util.spec_from_file_location(name, ROOT / 'scripts' / file)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


builder = module('build_offline_15_cases', 'build-offline-15-cases.py')
core = builder.core
FIRST, LAST = 893, 964


def judge_binary(directory):
    """The judge the kit's cases were written with: the one built from this tree."""
    path = os.environ.get('PQL_JUDGE')
    if path:
        return Path(path)
    go = shutil.which('go')
    if go is None:
        raise RuntimeError('no go on PATH and no PQL_JUDGE')
    target = Path(directory) / 'pql'
    subprocess.run([go, 'build', '-o', str(target), './cmd/pql'], cwd=ROOT, check=True)
    return target


class Reproduction(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.TemporaryDirectory(prefix='pql-offline-15-')
        cls.out = Path(cls.tmp.name) / 'cases'
        builder.main(['--out', str(cls.out), '--judge', str(judge_binary(cls.tmp.name))])

    @classmethod
    def tearDownClass(cls):
        cls.tmp.cleanup()

    def test_the_committed_cases_are_the_built_ones(self):
        committed = {p.name for p in (core.KIT / 'cases').iterdir() if FIRST <= int(p.name[5:]) <= LAST}
        built = {p.name for p in self.out.iterdir()}
        self.assertEqual(committed, built)
        for name in sorted(built):
            files = sorted(p.name for p in (self.out / name).iterdir())
            self.assertEqual(files, sorted(p.name for p in (core.KIT / 'cases' / name).iterdir()), name)
            for file in files:
                self.assertEqual((self.out / name / file).read_bytes(), (core.KIT / 'cases' / name / file).read_bytes(),
                                 name + '/' + file)

    def test_every_id_of_the_range_is_used_once_and_in_order(self):
        numbers = sorted(int(p.name[5:]) for p in self.out.iterdir())
        self.assertEqual(numbers, list(range(FIRST, LAST + 1)))


def allowed_tags(text, causes):
    """The tags of QT6's table that an offline case can carry, read from the contract's own text."""
    orders = set(re.findall(r'`(order:QP21\.\d+>QP21\.\d+)`', text))
    line = next(l for l in text.splitlines() if '| QP23 | `row:QP23.<name>`' in l)
    names = set(re.findall(r'`([a-z_]+)`', line.split('|')[3])) - {'row'}
    return orders, names


def tag_problems(case, text, preimage_of_named):
    orders, names = allowed_tags(text, None)
    problems = []
    for tag in case['covers']:
        kind, _, rest = tag.partition(':')
        if kind == 'order' and tag in orders:
            continue
        if kind == 'row' and rest.startswith('QP23.') and rest[5:] in names:
            continue
        if kind == 'row' and re.fullmatch(r'QP21\.([1-9]|1[0-4])', rest) and preimage_of_named and preimage_of_named['probe'] == 'refusal':
            continue
        if kind == 'cause' and rest in {c['cause'] for c in case['expect'].get('causes', [])}:
            continue
        problems.append(tag)
    return problems


class Controls(unittest.TestCase):
    def test_resolves_home_list_checks_all_hold(self):
        path = core.KIT / 'cases' / 'case-963'
        case = json.loads((path / 'case.json').read_text())
        pre = json.loads((path / 'preimages.json').read_text())
        outcomes = {c['id']: c['result'] for c in case['expect']['judge_output']['checks']}
        got = {p['probe']: outcomes[key] for key, p in pre.items() if p['words'] == ['list']}
        self.assertEqual(got, {'byte_bound': 'held_crediting', 'exit_codes': 'held_crediting',
                               'store_unchanged': 'held_crediting', 'unknown_flag': 'held_crediting',
                               'flag_named': 'held_crediting', 'long_argument': 'held_non_crediting'})

    def test_resolves_home_case_is_declared(self):
        builder.define()
        specs = [s for s in builder.CASES if s['number'] == 963]
        self.assertEqual(len(specs), 1)
        self.assertEqual(specs[0]['form'], 'resolves-home')
        self.assertEqual(specs[0]['subject']['subject_file_version'], '1.4')
        self.assertEqual(specs[0]['rules'], ['QE2', 'QE24', 'QE25', 'QE7', 'QE8', 'QP1', 'QT4', 'QT5',
                                            'QT6', 'QP6', 'QP15', 'QP16', 'QP17', 'QP18'])

    def test_earlier_promotion_changes_only_standing(self):
        with tempfile.TemporaryDirectory(prefix='pql-standing-15-') as tmp:
            builder.build_earlier_promotion(Path(tmp))
            source = core.KIT / 'cases' / 'case-158'
            target = Path(tmp) / 'case-964'
            for name in ('subject.json', 'input.json', 'preimages.json'):
                self.assertEqual((target / name).read_bytes(), (source / name).read_bytes())
            case = json.loads((target / 'case.json').read_text())
            twin = json.loads((source / 'case.json').read_text())
            self.assertEqual(case['input']['host']['system']['os_version'], 'C-test.1')
            self.assertEqual(case['expect']['standing']['standing'], 'flagged')
            self.assertEqual(case['expect']['standing']['promotions'], [])
            self.assertEqual(case['expect']['judge_output'], twin['expect']['judge_output'])
            self.assertEqual(case['expect']['exit_code'], twin['expect']['exit_code'])
            self.assertIsNone(case['twin'])
            # Everything else is held constant, including list identity and causes.
            case['id'] = twin['id']
            case['twin'] = twin['twin']
            case['rules'] = twin['rules']
            case['input']['host']['system']['os_version'] = 'X-test.1'
            case['expect']['host'] = twin['expect']['host']
            case['expect']['standing'] = twin['expect']['standing']
            case['expect']['report']['host'] = twin['expect']['report']['host']
            case['expect']['report']['standing'] = twin['expect']['report']['standing']
            self.assertEqual(case, twin)

    def test_every_tag_names_a_row_of_the_table(self):
        text = (core.KIT / 'collection-contract.md').read_text(encoding='utf-8')
        for path in sorted((core.KIT / 'cases').iterdir()):
            # The copied release-gate case is checked against its entire twin above.
            if not FIRST <= int(path.name[5:]) <= 963:
                continue
            case = json.loads((path / 'case.json').read_text(encoding='utf-8'))
            preimages = {}
            if case['kind'] == 'judge-checked':
                preimages = json.loads((path / 'preimages.json').read_text(encoding='utf-8'))
            refusal = next((p for p in preimages.values() if p['probe'] == 'refusal'), None)
            self.assertEqual(tag_problems(case, text, refusal), [], path.name)
            if case['named_check']:
                results = {c['id']: c['result'] for c in case['expect']['judge_output']['checks']}
                self.assertIn(results[case['named_check']], ('failed', 'unobserved'), path.name)

    def test_a_tag_that_names_no_row_is_found(self):
        text = (core.KIT / 'collection-contract.md').read_text(encoding='utf-8')
        case = json.loads((core.KIT / 'cases' / 'case-893' / 'case.json').read_text(encoding='utf-8'))
        case['covers'] = case['covers'] + ['bound:stdin_4096_bytes']
        self.assertEqual(tag_problems(case, text, {'probe': 'refusal'}), ['bound:stdin_4096_bytes'])
        case['covers'] = ['row:QP21.14']
        self.assertEqual(tag_problems(case, text, {'probe': 'byte_bound'}), ['row:QP21.14'])

    def test_the_worked_ids_of_the_contract(self):
        text = (core.KIT / 'collection-contract.md').read_text(encoding='utf-8')
        for name in ('A preview.', 'A declared standard input.'):
            section = text.split('**' + name + '**', 1)[1]
            preimage = re.search(r'```\n\s*(\{.*\})\n\s*```', section).group(1)
            digest = re.search(r'Its id is `([0-9a-f]{64})`', section).group(1)
            self.assertEqual(core.ids.check_id(json.loads(preimage)), digest, name)

    def test_a_declared_standard_input_is_masked_whole_and_by_line(self):
        parts = core.stdin_parts('{"request":"synthetic-list"}\n')
        self.assertEqual(core.mask('a {"request":"synthetic-list"}\n!', parts), 'a ' + '*' * 29 + '!')
        self.assertEqual(core.mask('[1,2,3]', core.stdin_parts('[1,2,3]\n')), '[1,2,3]')

    def test_a_wrong_stated_outcome_stops_the_build(self):
        builder.define()
        spec = next(s for s in builder.CASES if s['number'] == 893)
        saved = builder.WANT[893]
        builder.WANT[893] = builder.RED
        try:
            with tempfile.TemporaryDirectory() as tmp, self.assertRaises(ValueError):
                builder.build(spec, judge_binary(tmp), Path(tmp) / 'cases')
        finally:
            builder.WANT[893] = saved


if __name__ == '__main__':
    unittest.main()
