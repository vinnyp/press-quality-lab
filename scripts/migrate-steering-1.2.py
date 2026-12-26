"""Migrate steering 1.1 cases to 1.2's paired collection report (LS0, QE23).

Only cases/ is written; every observable outside a full report stays unchanged.
"""

import argparse
import importlib.util
import json
from pathlib import Path
import shutil


def migrate(source, target, replace=False):
    source, target = Path(source) / 'cases', Path(target) / 'cases'
    if source.resolve() == target.resolve():
        raise ValueError('source and destination cases must differ')
    if target.exists() and not replace:
        raise ValueError('cases already exist; use --replace-cases')
    spec = importlib.util.spec_from_file_location(
        'collection_15', Path(__file__).with_name('migrate-collection-1.5.py'))
    collection = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(collection)
    shutil.copytree(source, target, dirs_exist_ok=True)
    for path in sorted(source.glob('*/case.json')):
        case = collection.load(path)
        changed = False
        for step in case['steps']:
            report = step['expect']['report']
            if report is None or 'report_version' not in report:
                continue
            subject = collection.load(path.parent / step['subject_file'])
            collection.upgrade_report(report, subject, report['mode'])
            changed = True
        if changed:
            (target / path.relative_to(source)).write_text(
                json.dumps(case, separators=(',', ':'), ensure_ascii=False) + '\n',
                encoding='utf-8')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--kit-1-1', type=Path, required=True)
    parser.add_argument('--kit-1-2', type=Path, required=True)
    parser.add_argument('--replace-cases', action='store_true')
    args = parser.parse_args()
    try:
        migrate(args.kit_1_1, args.kit_1_2, args.replace_cases)
    except ValueError as error:
        parser.error(str(error))


if __name__ == '__main__':
    main()
