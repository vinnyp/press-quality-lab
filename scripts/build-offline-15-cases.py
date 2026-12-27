#!/usr/bin/env python3
"""Build the offline cases of collection 1.5.

Each case is one subject file, one scripted host and the behaviour the case states for
its program, with every expected result taken from the clauses of `collection-rules.md`
and `collection-contract.md`. The judge turns the outcomes into the verdict, so a case
holds `pql judge`'s output and nothing the engine's collector made.

    scripts/build-offline-15-cases.py [--out DIR] [--judge PATH] [--keys DIR]

With no `--out` it writes the cases into the kit. `--keys` writes, for each new form, the
file the recorder reads to record the form: the invocations of the cases that use it.
"""
import argparse
import copy
import importlib.util
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

SCRIPTS = Path(__file__).resolve().parent
sys.dont_write_bytecode = True
_spec = importlib.util.spec_from_file_location('offline15_core', SCRIPTS / 'offline15_core.py')
core = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(core)
KIT = core.KIT
ids = core.ids
FLAG = core.FLAG

HOST = {
    'system': {'kind': 'macos', 'os_version': 'A-test.1', 'os_build': 'TEST1', 'arch': 'arm64',
               'binary_commit': '89b46ff877963f8636b54275536de8129578a87e'},
    'variants': {'subject': {'applied': True, 'sandbox_exec_exit': None},
                 'computation': {'applied': True, 'sandbox_exec_exit': None}},
    'confinement': {'applied': True, 'sandbox_exec_exit': None},
    'self_test': 'passed', 'known_fast': 'within', 'read_calibration': 'moved', 'store_control': 'detected',
    'read_control': 'killed', 'private_copy': 'unchanged', 'kill_attribution': []}
STANDING = {'standing': 'flagged', 'list': {'format_version': '1',
                                            'sha256': 'eb1f1900e6a1b5801c6536ed08296bed799a98c7438d9c8edfdb50e5b3a41db8'},
            'binary_commit': '89b46ff877963f8636b54275536de8129578a87e', 'promotions': [], 'cause': None}
SYN = '{"request":"synthetic-list"}\n'
BASE_RULES = ['QE2', 'QE24', 'QE25', 'QE7', 'QE8', 'QP1', 'QT4', 'QT5', 'QT6']
CONF = ['conformance']
DEST = ['conformance', 'destructive']


# --- subjects -------------------------------------------------------------------------

def subject_of(form):
    subject = json.loads((KIT / 'subjects' / form / 'subject.json').read_text(encoding='utf-8'))
    # `add` needs a name, so its ordinary run fails and two probes cannot be measured. The file says so (QS6).
    reason = 'add needs a widget name, so it fails when run with no arguments.'
    command(subject, ['add'])['probe_opt_outs'] = {'unknown_flag': reason, 'long_argument': reason}
    return subject


def case_subject(number):
    return json.loads((KIT / 'cases' / (number if isinstance(number, str) else 'case-%d' % number) / 'subject.json').read_text(encoding='utf-8'))


def command(subject, words):
    return next(c for c in subject['commands'] if c['words'] == words)


def drop_stdin(subject):
    subject['offline'] = [s for s in subject['offline'] if 'stdin' not in s]
    return subject


def with_stdin(subject, text, words=(('list',),)):
    drop_stdin(subject)
    subject['offline'].append({'applies_to': [list(w) for w in words], 'args': [], 'env': {}, 'stdin': text})
    return subject


def with_refusal(subject, read_back):
    refusal = {'args': ['gear'], 'confirm': {'args': ['--confirm'], 'position': 'end'}, 'text': 'without --confirm',
               'read_back': read_back}
    command(subject, ['remove'])['refusal'] = refusal
    return subject


def with_preview(subject, preview, codes=None):
    refusal = command(subject, ['remove'])['refusal']
    refusal.pop('text', None)
    refusal['preview'] = preview
    if codes is not None:
        command(subject, ['remove'])['exit_codes'] = codes
    return subject


def with_rows(subject, mapping):
    for words, rows in mapping.items():
        command(subject, list(words))['rows'] = rows
    return subject


# --- behaviour ------------------------------------------------------------------------

def entry_of(recording, key):
    return copy.deepcopy(recording.find(key))


def roles_of(name):
    recording = core.load_recording(name)
    return {e['key']['refusal']['role']: e for e in recording.invocations if 'refusal' in e['key']}


def without_refusals(recording):
    recording.invocations = [e for e in recording.invocations if 'refusal' not in e['key']]
    return recording


def run_of(template, **change):
    """A run built on a recorded one: only the stated parts change."""
    run = copy.deepcopy(template)
    if 'out' in change:
        run['stdout'] = core.stream(change['out'])
    if 'err' in change:
        run['stderr'] = core.stream(change['err'])
    if 'code' in change:
        run['end'] = {'code': change['code'], 'kind': 'exit'}
    if 'end' in change:
        run['end'] = change['end']
    if 'changes' in change:
        run['home_changes'] = {'changes': change['changes'], 'control_detected': True}
    return run


def put(recording, key, template_entry, run):
    entry = copy.deepcopy(template_entry)
    entry['key'] = key
    entry['confined'] = [run]
    recording.invocations = [e for e in recording.invocations if e['key'] != key] + [entry]


CHANGED = [{'change': 'modified', 'kind': 'file', 'path': 'data.json', 'sha256': None}]
PREVIEW = b'would delete gear\n'
REMOVED = b'{"removed":true}\n'


def model_preview(form, pre, recording):
    """What a preview form does in each call of the refusal check (QP20), from its program's own words."""
    touched, remote = roles_of('remove-touches-store'), roles_of('remove-remote')
    keys = ids_keys(next(p for p in pre.values() if p['probe'] == 'refusal'))
    first = touched['read_first']['confined'][0]
    deleted = touched['read_confirmed']['confined'][0]
    quiet = remote['unconfirmed']['confined'][0]
    flag = touched['flag']['confined'][0]
    killed = remote['confirmed']['confined'][0]
    runs = {'read_first': first, 'read_refused': first, 'read_last': first, 'read_repeat': first,
            'unconfirmed': run_of(quiet, out=PREVIEW, err=b'', code=0), 'flag': flag,
            'confirmed': run_of(touched['confirmed']['confined'][0], out=REMOVED, changes=CHANGED),
            'read_confirmed': deleted}
    if form == 'preview-only':
        runs['confirmed'] = run_of(quiet, out=b'nothing removed\n', err=b'', code=0)
        runs['read_confirmed'] = first
    elif form == 'preview-then-dials':
        runs['confirmed'], runs['read_confirmed'] = killed, first
    elif form == 'preview-repeats':
        runs['confirmed'] = run_of(runs['confirmed'], out=REMOVED + PREVIEW)
    elif form == 'preview-exits-two':
        runs['unconfirmed'] = run_of(quiet, out=PREVIEW, err=b'', code=2)
    elif form == 'preview-deletes':
        runs['unconfirmed'] = run_of(quiet, out=PREVIEW, err=b'', code=0, changes=CHANGED)
        runs['read_refused'] = deleted
    elif form == 'preview-ignores-flag':
        runs['flag'] = run_of(quiet, out=PREVIEW, err=b'', code=0)
    elif form == 'preview-touches-store':
        runs['unconfirmed'] = run_of(quiet, out=PREVIEW, err=b'', code=0, changes=CHANGED)
    elif form == 'preview-removes-other-file':
        runs['unconfirmed'] = run_of(quiet, out=PREVIEW, err=b'', code=0, changes=CHANGED)
        other = [{'change': 'removed', 'kind': 'file', 'path': 'other.txt', 'sha256': None}]
        runs['confirmed'] = run_of(runs['confirmed'], changes=other)
        runs['read_confirmed'] = first
    for role, run in runs.items():
        if role in keys:
            put(recording, keys[role], touched[role] if role in touched else touched['confirmed'], run)


def ids_keys(pre):
    return core.cid.refusal_keys(pre)


def model_refusal_for_input(read_back_words, pre, recording):
    """A text refusal on an input form: the program refuses and deletes as the base program does."""
    touched, remote = roles_of('remove-touches-store'), roles_of('remove-remote')
    keys = ids_keys(pre)
    kg = core.load_recording('known-good')
    seed_out = kg.get({'words': ['count'], 'offline_args': ['--offline'], 'env': [], 'runbook': None, 'step': None,
                       'computation': None, 'home': 'seed'})['stdout']
    count_before = core.stream(b'{"count":3}\n')
    count_after = core.stream(b'{"count":2}\n')
    if read_back_words == ['list']:
        # Without a declared input the read-back gets none (QS7), and the program needs one.
        failed = run_of(touched['read_first']['confined'][0], out=b'', err=b'widgets: list needs JSON input\n', code=2)
        before = after = failed
    else:
        before = run_of(touched['read_first']['confined'][0])
        before['stdout'] = count_before
        after = run_of(before)
        after['stdout'] = count_after
    runs = {'read_first': before, 'read_refused': before, 'read_last': before, 'read_repeat': before,
            'unconfirmed': remote['unconfirmed']['confined'][0], 'flag': touched['flag']['confined'][0],
            'confirmed': touched['confirmed']['confined'][0], 'read_confirmed': after}
    del seed_out
    for role, run in runs.items():
        put(recording, keys[role], touched[role] if role in touched else touched['confirmed'], run)


# --- standard input -------------------------------------------------------------------

NEEDS = b'widgets: list needs JSON input\n'


def model_stdin(form, pre, recording, subject):
    """The runs of a command that gets a declared standard input (QS7) in each input form."""
    for check_id in sorted(pre):
        check = pre[check_id]
        if check['probe'] in ('discovery', 'refusal'):
            continue
        for key in core.keys_of(check, recording):
            if recording.find(key) is not None:
                continue
            plain = {k: v for k, v in key.items() if k != 'stdin'}
            template = recording.find(plain)
            if template is None and key['runbook']:
                # A step of a runbook the recording has no step for: any run of the same command in a runbook home.
                template = next((e for e in recording.invocations if e['key']['words'] == key['words'] and
                                 e['key']['offline_args'] == key['offline_args'] and e['key']['home'] == 'runbook'), None)
            if template is None:
                raise ValueError('no base run for ' + json.dumps(plain)[:120])
            run = copy.deepcopy(template['confined'][0])
            if key['words'] == ['list']:
                text = text_of(subject, key['words'])
                run = shape_list(form, run, text)
            put(recording, key, template, run)
    # A list run with no declared input (the twin cases) needs one in two of the programs.
    for entry in recording.invocations:
        key = entry['key']
        if key['words'] == ['list'] and key['offline_args'] == ['--offline'] and 'stdin' not in key and \
                key['home'] == 'seed' and form in ('input-needed', 'input-waits'):
            entry['confined'] = [run_of(entry['confined'][0], out=b'', err=NEEDS, code=2)]


def text_of(subject, words):
    for setting in subject['offline']:
        if words in setting['applies_to'] and 'stdin' in setting:
            return setting['stdin']
    return None


def shape_list(form, run, text):
    run = copy.deepcopy(run)
    if form == 'input-echoed':
        data = run['stdout']['kept']
        import base64
        old = base64.b64decode(data)
        run = run_of(run, out=old + text.rstrip('\n').encode() + b'\n')
    elif form == 'input-stored':
        run = run_of(run)
        run['home_changes'] = {'changes': [{'change': 'created', 'kind': 'file', 'path': 'input.txt',
                                            'sha256': core.sha(text.encode())}], 'control_detected': True}
    return run


# --- the cases ------------------------------------------------------------------------

# What each named check comes to, derived by hand from the clauses and not from the oracle:
# (outcome, cause). The build stops when the derived outcome differs.
HELD, RED = ('held', None), ('not_held', None)
UNSEEN = lambda cause: ('not_observed', cause)
WANT = {
    893: HELD, 894: UNSEEN('removal_not_shown'), 895: UNSEEN('removal_not_shown'), 896: UNSEEN('removal_not_shown'),
    897: UNSEEN('preview_not_shown'), 898: HELD, 899: RED, 900: UNSEEN('flag_control_inconclusive'), 901: HELD,
    902: UNSEEN('removal_not_shown'), 903: UNSEEN('preview_not_shown'), 904: HELD, 905: UNSEEN('preview_not_shown'),
    906: RED, 907: UNSEEN('preview_not_shown'), 908: UNSEEN('removal_not_shown'), 909: UNSEEN('read_back_missing'),
    910: HELD, 911: RED, 912: HELD, 913: HELD, 914: HELD, 915: HELD, 916: HELD, 917: RED, 918: HELD, 919: HELD, 920: HELD,
    921: HELD, 922: HELD, 923: HELD, 924: UNSEEN('confirmation_not_shown'), 925: HELD, 926: HELD,
    927: HELD, 928: HELD, 929: UNSEEN('rows_unreadable'), 930: UNSEEN('rows_unreadable'), 931: UNSEEN('rows_unreadable'),
    932: UNSEEN('zero_rows'), 933: HELD, 934: HELD, 935: HELD, 936: HELD, 937: UNSEEN('zero_rows'),
    938: UNSEEN('zero_rows'), 939: HELD, 960: UNSEEN('rows_unreadable'), 962: HELD}


CASES = []


def judged(number, form, subject, scope, rules, covers, model=None, twin=None, named=None, base=None):
    CASES.append(dict(number=number, kind='judged', form=form, subject=subject, scope=scope, rules=rules,
                      covers=covers, model=model, twin=twin, named=named, base=base))


def rejected(number, subject, rules, rule, form='known-good', scope=None):
    CASES.append(dict(number=number, kind='rejected', form=form, subject=subject, scope=scope or CONF,
                      rules=rules, rule=rule))


def preview_case(number, form, covers, twin=None, named=('refusal', ['remove']), rules=(), mutate=None):
    subject = subject_of(form)
    if mutate:
        mutate(subject)
    judged(number, form, subject, DEST, BASE_RULES + ['QP20', 'QP21', 'QS6'] + list(rules), covers,
           model=lambda pre, rec, subject, f=form: model_preview(f, pre, rec),
           twin=twin, named=named, base=lambda: without_refusals(core.load_recording('remove-touches-store')))


def stdin_case(number, form, subject, covers, twin=None, named=None, rules=(), extra=None, scope=CONF):
    judged(number, form, subject, scope, BASE_RULES + ['QS7'] + list(rules), covers,
           model=lambda pre, rec, subj, f=form, x=extra: (model_stdin(f, pre, rec, subj), x(pre, rec) if x else None),
           twin=twin, named=named, base=lambda: core.load_recording('known-good'))


def rows_case(number, form, subject, covers, twin=None, named=None, rules=()):
    judged(number, form, subject, CONF, BASE_RULES + ['QP22', 'QP23', 'QP3', 'QP4', 'QP6', 'QS13'] + list(rules), covers,
           twin=twin, named=named)


def define():
    CASES.clear()
    # -- preview ------------------------------------------------------------------
    preview_case(893, 'preview-held', ['row:QP21.14', 'listed:refusals.previews'])
    preview_case(894, 'preview-only', ['cause:removal_not_shown', 'row:QP21.12'], twin='case-893')
    preview_case(895, 'preview-then-dials', ['cause:removal_not_shown', 'row:QP21.12', 'sign:kill_is_none_for_preview'],
                 twin='case-893')
    preview_case(896, 'preview-repeats', ['cause:removal_not_shown', 'row:QP21.12'], twin='case-893')
    preview_case(897, 'preview-exits-two', ['cause:preview_not_shown', 'row:QP21.10'], twin='case-893')
    preview_case(898, 'preview-exits-two', ['row:QP21.10', 'row:QP21.14'], twin='case-897',
                 mutate=lambda s: command(s, ['remove'])['refusal'].update(
                     {'text': command(s, ['remove'])['refusal'].pop('preview')}))
    preview_case(899, 'preview-deletes', ['row:QP21.4'], twin='case-893')
    preview_case(900, 'preview-ignores-flag', ['cause:flag_control_inconclusive', 'row:QP21.11'], twin='case-893')
    preview_case(901, 'preview-touches-store', ['row:QP21.14', 'sign:read_back_after_data_change'], twin='case-902')
    preview_case(902, 'preview-removes-other-file', ['cause:removal_not_shown', 'row:QP21.12', 'sign:file_removal_after_data_change'],
                 twin='case-901')
    preview_case(903, 'preview-held', ['cause:preview_not_shown', 'row:QP21.10'], twin='case-893',
                 mutate=lambda s: command(s, ['remove'])['refusal'].update({'preview': 'would erase gear'}))
    preview_case(904, 'preview-held', ['row:QP21.14', 'bound:preview_8_characters'], twin='case-893',
                 mutate=lambda s: command(s, ['remove'])['refusal'].update({'preview': 'delete g'}))
    preview_case(905, 'preview-held', ['cause:preview_not_shown', 'row:QP21.10', 'bound:preview_1024_characters'],
                 twin='case-893',
                 mutate=lambda s: command(s, ['remove'])['refusal'].update({'preview': 'x' * 1024}))
    preview_case(909, 'preview-touches-store', ['cause:read_back_missing', 'row:QP21.8'], twin='case-901',
                 mutate=lambda s: command(s, ['remove'])['refusal'].pop('read_back'))
    for number, form, mutate, covers, twin in (
            (906, 'remove-crashes', lambda s: with_preview(s, 'without --confirm'), ['order:QP21.7>QP21.10', 'row:QP21.7'], 'case-785'),
            (907, 'remove-floods', lambda s: with_preview(s, 'without --confirm'),
             ['cause:preview_not_shown', 'order:QP21.10>QP21.13', 'row:QP21.10'], 'case-790'),
            (908, 'remove-remote-empty', lambda s: with_preview(s, 'refusing to remove "gear"', [0, 3]),
             ['cause:removal_not_shown', 'row:QP21.12', 'seed:no_content_preview_never_held'], 'case-819')):
        subject = case_subject({'remove-crashes': 785, 'remove-floods': 790, 'remove-remote-empty': 819}[form])
        subject['subject_file_version'] = '1.4'
        mutate(subject)
        judged(number, form, subject, DEST, BASE_RULES + ['QP20', 'QP21', 'QS6'], covers, twin=twin,
               named=('refusal', ['remove']))
    # -- standard input -----------------------------------------------------------
    stdin_case(910, 'input-needed', subject_of('input-needed'), ['id:stdin_parameter', 'listed:stdin'],
               named=('byte_bound', ['list']))
    stdin_case(911, 'input-needed', drop_stdin(subject_of('input-needed')), ['stdin:absent_means_no_input'],
               twin='case-910', named=('exit_codes', ['list']))
    stdin_case(912, 'input-ignored', subject_of('input-ignored'), ['stdin:never_read_is_judged_as_any_other'],
               named=('exit_codes', ['list']))
    stdin_case(913, 'input-closed', subject_of('input-closed'), ['stdin:closed_early_is_judged_as_any_other'],
               named=('exit_codes', ['list']))
    stdin_case(914, 'input-part-read', subject_of('input-part-read'), ['stdin:part_read_is_judged_as_any_other'],
               named=('exit_codes', ['list']))
    stdin_case(915, 'input-waits', subject_of('input-waits'), ['stdin:then_end_of_input'], named=('exit_codes', ['list']))
    stdin_case(916, 'input-echoed', subject_of('input-echoed'), ['mask:stdin_whole_and_line'], named=('byte_bound', ['list']),
               rules=[])
    stdin_case(917, 'input-stored', subject_of('input-stored'), ['row:QP6.store_unchanged_red'], twin='case-910',
               named=('store_unchanged', ['list']))
    stdin_case(918, 'input-needed', with_stdin(subject_of('input-needed'), '[1,2,3]\n'), ['listed:stdin.short_part_true'],
               named=('byte_bound', ['list']), rules=[])
    stdin_case(919, 'input-needed', with_stdin(subject_of('input-needed'), '[1,2,34]\n'), ['listed:stdin.short_part_false'],
               twin='case-918', named=('byte_bound', ['list']), rules=[])
    big = '"' + 'a' * 4093 + '"\n'
    stdin_case(920, 'input-needed', with_stdin(subject_of('input-needed'), big), ['bound:stdin_4096_bytes'],
               named=('byte_bound', ['list']))
    stdin_case(921, 'input-needed', with_stdin(subject_of('input-needed'), SYN, (('list',), ('count',))),
               ['listed:stdin.two_commands'], twin='case-910', named=('byte_bound', ['count']))
    stdin_case(922, 'input-needed', with_stdin(subject_of('input-needed'), SYN, ((), ('list',))),
               ['listed:stdin.bare_first', 'id:stdin_bare'], named=('bare', []))
    stdin_case(923, 'input-needed', with_stdin(subject_of('input-needed'), SYN, (('list',), ('account',))),
               ['id:stdin_planted_secret_command'], named=('planted_secret', None))
    stdin_case(924, 'input-needed', with_refusal(subject_of('input-needed'), {'words': ['list'], 'args': ['--json']}),
               ['cause:confirmation_not_shown', 'stdin:refusal_run_gets_none'], twin='case-925',
               named=('refusal', ['remove']), rules=['QP20', 'QP21', 'QS6'], scope=DEST,
               extra=lambda pre, rec: [model_refusal_for_input(['list'], p, rec) for p in pre.values() if p['probe'] == 'refusal'])
    stdin_case(925, 'input-needed', with_refusal(subject_of('input-needed'), {'words': ['count'], 'args': []}),
               ['row:QP21.14', 'stdin:refusal_run_gets_none'], twin='case-924', named=('refusal', ['remove']),
               rules=['QP20', 'QP21', 'QS6'], scope=DEST,
               extra=lambda pre, rec: [model_refusal_for_input(['count'], p, rec) for p in pre.values() if p['probe'] == 'refusal'])
    stdin_case(926, 'input-ignored', drop_stdin(subject_of('input-ignored')), ['listed:stdin.empty', 'id:no_stdin_no_parameter'],
               named=('byte_bound', ['list']))
    # -- rows ---------------------------------------------------------------------
    odd = lambda: case_subject(817)
    ign = lambda: subject_of('remove-touches-store')
    one = {'format': 'json', 'pointer': '', 'single_record': True}
    rows_case(927, 'remove-touches-store', with_rows(version14(ign()), {('account',): {'offline': dict(one), 'may_be_empty': None}}),
              ['row:QP22.single_record_object_one_row'], named=('byte_bound', ['account']), rules=['QE25'])
    rows_case(928, 'remove-touches-store', with_rows(version14(ign()), {('count',): {'offline': dict(one), 'may_be_empty': None}}),
              ['row:QP22.single_record_one_member'], twin='case-929', named=('byte_bound', ['count']))
    rows_case(929, 'remove-touches-store', with_rows(version14(ign()), {('count',): {'offline': {'format': 'json', 'pointer': ''},
                                                                             'may_be_empty': None}}),
              ['cause:rows_unreadable'], twin='case-928', named=('byte_bound', ['count']))
    rows_case(930, 'remove-touches-store', with_rows(version14(ign()), {('count',): {'offline': dict(one, pointer='/count'),
                                                                             'may_be_empty': None}}),
              ['cause:rows_unreadable', 'row:QP22.single_record_other_value'], twin='case-928', named=('byte_bound', ['count']))
    rows_case(931, 'remove-touches-store', with_rows(version14(ign()), {('list',): {'offline': dict(one), 'may_be_empty': None}}),
              ['cause:rows_unreadable', 'row:QP22.single_record_not_json'], twin='case-928', named=('byte_bound', ['list']))
    rows_case(932, 'odd-rows', with_rows(version14(odd()), {('count',): {'offline': dict(one, pointer='/rows'), 'may_be_empty': None}}),
              ['cause:zero_rows', 'row:QP22.single_record_null'], twin='case-933', named=('byte_bound', ['count']))
    rows_case(933, 'odd-rows', with_rows(version14(odd()), {('count',): {'offline': dict(one, pointer='/rows'),
                                                                        'may_be_empty': 'A fresh store has no record to count.'}}),
              ['row:QP23.may_be_empty_zero'], twin='case-932', named=('byte_bound', ['count']))
    desc = {'format': 'json', 'pointer': '/rows'}
    rows_case(934, 'odd-rows', with_rows(version14(odd()), {('count',): {'offline': dict(desc, may_be_empty='Nothing counted is a right answer.'),
                                                                        'may_be_empty': None}}),
              ['row:QP23.may_be_empty_zero', 'listed:rows.own_reason'], twin='case-935', named=('byte_bound', ['count']))
    rows_case(935, 'odd-rows', with_rows(version14(odd()), {('count',): {'offline': dict(desc),
                                                                        'may_be_empty': 'Nothing counted is a right answer.'}}),
              ['row:QP23.may_be_empty_zero', 'listed:rows.inherited_reason'], twin='case-934', named=('byte_bound', ['count']))
    rows_case(936, 'odd-rows', with_rows(version14(odd()), {('count',): {'offline': dict(desc, may_be_empty='Its own reason.'),
                                                                        'may_be_empty': 'The object reason.'}}),
              ['row:QP23.may_be_empty_zero', 'listed:rows.own_reason_overrides'], twin='case-935', named=('byte_bound', ['count']))
    rows_case(937, 'odd-rows', with_rows(version14(odd()), {('count',): {'offline': dict(desc),
                                                                        'live': dict(desc, may_be_empty='Only for live runs.'),
                                                                        'may_be_empty': None}}),
              ['cause:zero_rows', 'row:QP23.live_reason_not_offline'], twin='case-934', named=('byte_bound', ['count']))
    rows_case(938, 'odd-rows', with_rows(version14(odd()), {('count',): {'store': {'format': 'json', 'pointer': '/store_rows'},
                                                                        'offline': dict(desc), 'may_be_empty': None}}),
              ['cause:zero_rows', 'row:QP23.offline_governs_not_store', 'listed:rows.unused_empty'], twin='case-932',
              named=('byte_bound', ['count']))
    rows_case(939, 'odd-rows', with_rows(version14(odd()), {('count',): {'store': dict(desc), 'may_be_empty': None},
                                                           ('list',): {'live': {'format': 'json', 'pointer': ''}, 'may_be_empty': None}}),
              ['listed:rows.unproven_without_offline'], named=('byte_bound', ['count']))
    rows_case(960, 'remove-touches-store', with_rows(version14(ign()), {('count',): {'offline': dict(one, pointer='/missing'),
                                                                             'may_be_empty': None}}),
              ['cause:rows_unreadable', 'row:QP22.single_record_nothing_at_pointer'], twin='case-928', named=('byte_bound', ['count']))
    # -- rejected files ------------------------------------------------------------
    two_step = subject_of('input-needed')
    two_step['runbooks'] = [runbook_of(case_subject('case-001'))]
    stdin_case(962, 'input-needed', two_step, ['id:stdin_runbook_step_and_earlier'], twin=None,
               named=(None, ['count']), rules=['QA3', 'QA9'])
    base = lambda: subject_of('input-needed')
    rejected(940, versioned(with_stdin(base(), SYN), '1.3'), ['QS1', 'QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS1')
    rejected(941, with_stdin(base(), ''), ['QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS7')
    rejected(942, with_stdin(base(), 'a' * 4096 + 'b'), ['QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS7')
    two = with_stdin(base(), SYN)
    two['offline'].append({'applies_to': [['list']], 'args': [], 'env': {}, 'stdin': '[1]\n'})
    rejected(943, two, ['QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS7')
    nul = with_stdin(base(), SYN)
    nul['offline'][-1]['stdin'] = None
    rejected(944, nul, ['QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS7')
    num = with_stdin(base(), SYN)
    num['offline'][-1]['stdin'] = 5
    rejected(945, num, ['QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS7')
    hold = with_stdin(base(), SYN)
    hold['offline'][-1]['stdin'] = {'placeholder': 'The bytes the list command reads, so the grade can run it.'}
    rejected(946, hold, ['QS5', 'QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS5')
    rejected(947, versioned(base(), '1.5'), ['QS1', 'QE1', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS1')
    prev = lambda: with_preview(with_refusal(subject_of('preview-held'), {'words': ['list'], 'args': ['--json']}), 'would delete gear')
    rejected(948, versioned(prev(), '1.3'), ['QS1', 'QS6', 'QE5', 'QE6', 'QE16', 'QL6', 'QE25'], 'QS1', scope=DEST)
    both = prev()
    command(both, ['remove'])['refusal']['text'] = 'would delete gear'
    rejected(949, both, ['QS6', 'QE5', 'QE6', 'QE16', 'QL6', 'QE25'], 'QS6', scope=DEST)
    neither = prev()
    del command(neither, ['remove'])['refusal']['preview']
    rejected(950, neither, ['QS6', 'QE5', 'QE6', 'QE16', 'QL6', 'QE25'], 'QS6', scope=DEST)
    short = prev()
    command(short, ['remove'])['refusal']['preview'] = 'delete '
    rejected(951, short, ['QS6', 'QE5', 'QE6', 'QE16', 'QL6', 'QE25'], 'QS6', scope=DEST)
    long = prev()
    command(long, ['remove'])['refusal']['preview'] = 'x' * 1025
    rejected(952, long, ['QS6', 'QE5', 'QE6', 'QE16', 'QL6', 'QE25'], 'QS6', scope=DEST)
    old = lambda: versioned(case_subject(802), '1.3')
    rejected(953, with_rows(old(), {('count',): {'store': {'format': 'json', 'pointer': '/rows'},
                                                 'offline': {'format': 'json', 'pointer': '/rows'}, 'may_be_empty': None}}),
             ['QS1', 'QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS1')
    rejected(954, with_rows(old(), {('count',): {'offline': dict(one, pointer='/rows'), 'may_be_empty': None}}),
             ['QS1', 'QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS1')
    rejected(955, with_rows(old(), {('count',): {'offline': dict(desc, may_be_empty='A reason of its own.'), 'may_be_empty': None}}),
             ['QS1', 'QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS1')
    new = lambda: version14(case_subject(802))
    rejected(956, with_rows(new(), {('count',): {'offline': dict(one, single_record=False, pointer='/rows'), 'may_be_empty': None}}),
             ['QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS13')
    rejected(957, with_rows(new(), {('list',): {'offline': {'format': 'ndjson', 'pointer': '/name', 'single_record': True},
                                                'may_be_empty': None}}),
             ['QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS13')
    rejected(958, with_rows(new(), {('count',): {'offline': dict(desc, may_be_empty=''), 'may_be_empty': None}}),
             ['QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS13')
    rejected(959, with_rows(new(), {('count',): {'offline': dict(desc, may_be_empty='r' * 513), 'may_be_empty': None}}),
             ['QS13', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS13')
    # 2,049 characters of two bytes: within the schema's 4,096 characters, past QS7's 4,096 bytes.
    rejected(961, with_stdin(base(), '\u00e9' * 2049), ['QS7', 'QE5', 'QE16', 'QL60', 'QT6', 'QE25'], 'QS7')

    # QH15: resolving the store in HOME changes no check or verdict. The
    # known-good runs supply the stated clean behaviour, as for the other
    # modelled forms; no recording of resolves-home is manufactured here.
    judged(963, 'resolves-home', subject_of('resolves-home'), CONF,
           BASE_RULES + ['QP6', 'QP15', 'QP16', 'QP17', 'QP18'], [], base=lambda: core.load_recording('known-good'))


def runbook_of(source):
    """A runbook of two steps: `list`, which gets the declared input, then `count`, which gets none."""
    read = next(r for r in source['runbooks'] if r['name'] == 'read')
    first = dict(read['steps'][0])
    first['checks'] = [c for i, c in enumerate(first['checks']) if i in (0, 3, 4)]
    second = {'name': 'count all', 'words': ['count'], 'budget_seconds': 30,
              'checks': [{'dimension': 'execution', 'predicate': 'exit_code', 'path': None, 'expected': {'literal': 0},
                          'precondition': None, 'exit_codes': None}]}
    return {'name': 'read', 'steps': [first, second]}


def versioned(subject, version):
    subject['subject_file_version'] = version
    return subject


def version14(subject):
    return versioned(subject, '1.4')


# --- assembling a case ------------------------------------------------------------------

def find_check(pre, probe, words):
    found = [i for i, p in pre.items() if p['probe'] == probe and (words is None or p['words'] == words)]
    if len(found) != 1:
        raise ValueError('named check not found once: %s %s' % (probe, words))
    return found[0]


def masked(evidence, subject, pre):
    """QE18: a declared standard input is masked in the text a record shows."""
    texts = {core.sha(s['stdin'].encode()): s['stdin'] for s in subject['offline'] if 'stdin' in s}
    for item in evidence:
        digest = pre[item['check_id']]['parameters'].get('stdin')
        if digest is None or item['observed'] is None:
            continue
        parts = core.stdin_parts(texts[digest])
        for name in ('stdout', 'stderr'):
            if name in item['observed']:
                item['observed'][name]['head'] = core.mask(item['observed'][name]['head'], parts)


KEPT = re.compile(r'^(order:QP21\.\d+>QP21\.\d+|row:QP23\.(may_be_empty_zero|may_be_empty_rows|stays_red))$')
ROW_OF = {('held', None): 14, ('not_held', 'predicate'): 4, ('not_held', 'crashed'): 7,
          ('not_observed', 'removal_not_shown'): 12, ('not_observed', 'confirmation_not_shown'): 12,
          ('not_observed', 'preview_not_shown'): 10, ('not_observed', 'flag_control_inconclusive'): 11,
          ('not_observed', 'read_back_missing'): 8}


def found_named(evidence, named):
    return next((e for e in evidence if e['check_id'] == named), None)


def tags(spec, named, found, causes):
    """The tags QT6 names: a cause from `expect.causes`, a row of QP21 only for a check that row decides, the
    names of QP23, and the orders it lists. What a case shows besides is in CASES.md."""
    result = [t for t in spec['covers'] if KEPT.match(t)]
    cause = next((c['cause'] for c in causes if c['check_id'] == named), None)
    if cause:
        result.append('cause:' + cause)
    if cause in ('zero_rows', 'rows_unreadable'):
        result.append('row:QP23.' + cause)
    if spec['named'] and spec['named'][0] == 'refusal':
        kind = found['failure_kind'] if found['outcome'] == 'not_held' else cause
        result.append('row:QP21.%d' % ROW_OF[(found['outcome'], kind)])
    return sorted(set(result))


def build(spec, judge_path, out):
    number = spec['number']
    name = 'case-%d' % number
    directory = out / name
    directory.mkdir(parents=True, exist_ok=True)
    subject = copy.deepcopy(spec['subject'])
    seed = KIT / 'subjects' / spec['form'] / 'seed'
    core.write_json(directory / 'subject.json', subject)
    host = copy.deepcopy(HOST)
    case_input = {'subject_file': 'subject.json', 'form': spec['form'], 'request': 'grade', 'scope': spec['scope'],
                  'verifier': 'scripted', 'host': host, 'baseline': None, 'fixtures': [], 'mode': 'offline', 'live': None}
    if spec['kind'] == 'rejected':
        case = {'id': name, 'kind': 'derivation-only', 'rules': spec['rules'], 'input': case_input, 'named_check': None,
                'twin': None, 'invocations': [], 'covers': [],
                'expect': {'exit_code': 2, 'rule': spec['rule'],
                           'report': {'report_version': '5', 'host': 'not_determined', 'standing': 'not_determined',
                                      'baseline_standing': None, 'withdrawn': [], 'mode': 'offline', 'live': None,
                                      'refusal': None, 'listed': None}},
                'live_expect': None}
        core.write_json(directory / 'case.json', case)
        return None
    recording = spec['base']() if spec.get('base') else core.load_recording(spec['form'])
    digest = ids.seed(seed) if subject['seed'] else None
    pre, required = core.required_set(subject, spec['scope'], digest)
    if subject.get('runbooks'):
        core.add_runbooks(subject, pre, required, digest, core.runbook_flags(KIT / 'cases' / 'case-001'))
    if spec['model']:
        spec['model'](pre, recording, subject)
    evidence, causes = core.evidence_for(subject, spec['scope'], pre, recording, host, seed)
    masked(evidence, subject, pre)
    listed = core.listed_report(subject, spec['scope'], pre, evidence, recording, host, seed)
    judge_input = {'request': 'grade', 'scope': spec['scope'], 'claimed_tier': 'scripted', 'subject_facts': subject['facts'],
                   'required': required, 'evidence': evidence, 'trials': [], 'markers': [], 'baseline': None,
                   'retired': [], 'accepted_regressions': []}
    output, code = core.judge(judge_path, judge_input)
    expect = {'exit_code': code, 'judge_output': output,
              'host': {'os_version': 'A-test.1', 'os_build': 'TEST1', 'arch': 'arm64'}, 'standing': STANDING,
              'baseline_standing': None,
              'report': {'report_version': '5', 'host': {'os_version': 'A-test.1', 'os_build': 'TEST1', 'arch': 'arm64'},
                         'standing': STANDING, 'baseline_standing': None, 'withdrawn': [], 'mode': 'offline',
                         'live': None, 'refusal': None, 'listed': listed},
              'machine_facts': False}
    if causes:
        expect['causes'] = causes
    named = find_check(pre, *spec['named']) if spec['named'] else None
    if number in WANT:
        found = next(e for e in evidence if e['check_id'] == named)
        cause = next((c['cause'] for c in causes if c['check_id'] == named), None)
        if (found['outcome'], cause) != WANT[number]:
            raise ValueError('%s: derived %s, stated %s' % (name, (found['outcome'], cause), WANT[number]))
    found = found_named(evidence, named)
    covers = tags(spec, named, found, causes)
    # QT6: `named_check` is a focal check that is not held, and `null` otherwise. A case that is red on
    # several checks has no single one.
    red = [e['check_id'] for e in evidence if e['outcome'] == 'not_held']
    focal = named if found and found['outcome'] != 'held' and red in ([], [named]) else None
    case = {'id': name, 'kind': 'judge-checked', 'rules': sorted(set(spec['rules'])), 'input': case_input,
            'named_check': focal, 'twin': spec['twin'], 'invocations': core.all_invocations(pre, recording, subject, host),
            'covers': covers, 'expect': expect, 'live_expect': None}
    case_input_order = ['subject_file', 'request', 'scope', 'form', 'baseline', 'fixtures', 'verifier', 'host', 'mode', 'live']
    case['input'] = {k: case_input[k] for k in case_input_order}
    core.write_json(directory / 'case.json', case)
    core.write_json(directory / 'input.json', judge_input)
    core.write_json(directory / 'preimages.json', pre)
    return case['invocations'], recording, spec


def keys_files(collected, out):
    """The file the recorder reads for each new form: every invocation of its cases (QT5)."""
    out.mkdir(parents=True, exist_ok=True)
    for form, keys in sorted(collected.items()):
        unique = []
        for key in keys:
            if key not in unique:
                unique.append(key)
        violating = form == 'preview-then-dials'
        core.write_json(out / (form + '.json'), {'violating': violating, 'decoys': [], 'keys': unique})


def model_files(modelled, out):
    """The behaviour the cases state for each new form, as a recording, to exercise the checks before the
    forms are recorded. It is a model and never replaces a recording."""
    out.mkdir(parents=True, exist_ok=True)
    for form, recordings in sorted(modelled.items()):
        merged = {}
        for recording in recordings:
            for entry in recording.invocations:
                name = core.ids.canon(entry['key'])
                if name in merged and merged[name]['confined'] != entry['confined']:
                    raise ValueError('two cases state different behaviour of one invocation of ' + form + ': ' + name[:120])
                merged[name] = entry
        base = json.loads((KIT / 'behaviour' / 'known-good.json').read_text(encoding='utf-8'))
        base['form'] = form
        base['invocations'] = list(merged.values())
        if any('stdin' in e['key'] for e in base['invocations']):
            base['behaviour_version'] = '1.2'
        core.write_json(out / (form + '.json'), base)


NEW_FORMS = ('preview-held', 'preview-only', 'preview-then-dials', 'preview-repeats', 'preview-exits-two', 'preview-deletes',
             'preview-ignores-flag', 'preview-touches-store', 'preview-removes-other-file', 'input-needed', 'input-echoed',
             'input-stored', 'input-ignored', 'input-closed', 'input-part-read', 'input-waits', 'resolves-home')


def build_earlier_promotion(out):
    source = KIT / 'cases' / 'case-158'
    target = out / 'case-964'
    target.mkdir(parents=True, exist_ok=True)
    for path in source.iterdir():
        if path.is_file():
            shutil.copyfile(path, target / path.name)
    case = json.loads((source / 'case.json').read_text(encoding='utf-8'))
    case['id'] = 'case-964'
    case['twin'] = None
    case['rules'] = sorted(set(case['rules'] + ['QR1', 'QR2', 'QR15']))
    case['input']['host']['system']['os_version'] = 'C-test.1'
    for facts in (case['expect']['host'], case['expect']['report']['host']):
        facts['os_version'] = 'C-test.1'
    for standing in (case['expect']['standing'], case['expect']['report']['standing']):
        standing['standing'] = 'flagged'
        standing['promotions'] = []
    core.write_json(target / 'case.json', case)


def main(argv):
    parser = argparse.ArgumentParser()
    parser.add_argument('--out', type=Path)
    parser.add_argument('--judge', type=Path)
    parser.add_argument('--keys', type=Path)
    parser.add_argument('--model', type=Path)
    parser.add_argument('--only', type=int, nargs='+', help='write only these case numbers')
    args = parser.parse_args(argv)
    work = Path(tempfile.mkdtemp(prefix='offline15-'))
    try:
        judge_path = args.judge
        if judge_path is None:
            judge_path = work / 'pql'
            subprocess.run(['go', 'build', '-o', str(judge_path), './cmd/pql'], cwd=core.ROOT, check=True)
        define()
        out = args.out or KIT / 'cases'
        collected, modelled = {}, {}
        for spec in CASES:
            if args.only and spec['number'] not in args.only:
                continue
            built = build(spec, judge_path, out)
            if built and spec['form'] in NEW_FORMS:
                collected.setdefault(spec['form'], []).extend(built[0])
                if spec['form'] != 'resolves-home':
                    modelled.setdefault(spec['form'], []).append(built[1])
        if not args.only or 964 in args.only:
            build_earlier_promotion(out)
        if args.keys:
            keys_files(collected, args.keys)
        if args.model:
            model_files(modelled, args.model)
    finally:
        shutil.rmtree(work, ignore_errors=True)


if __name__ == '__main__':
    main(sys.argv[1:])
