"""Literal controls for the report listing fields used by the live case builder."""
import copy
import importlib.util
from pathlib import Path
import unittest

SPEC = importlib.util.spec_from_file_location('report_listings', Path(__file__).with_name('report-listings.py'))
listings = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(listings)


class ReportListingsTests(unittest.TestCase):
    def test_report_with_no_listed_fields(self):
        report = {'report_version': '4', 'listed': None}
        listings.upgrade_report(report, {}, 'live')
        self.assertEqual(report, {'report_version': '5', 'listed': None})

    def test_live_and_replay_listing_fields(self):
        subject = {'commands': [{'words': ['remove'], 'refusal': {'text': 'declined'},
                                'rows': {'live': '/items', 'may_be_empty': 'no items'}}],
                   'live': {'mcp': {'tools': [{'name': 'read', 'rows': {'live': '/items'}}]}}}
        before = {'report_version': '4', 'listed': {
            'rows': {'locations': [{'entry': {'words': ['remove']}, 'location': '/items'},
                                  {'entry': {'tool': 'read'}, 'location': '/items'}],
                     'may_be_empty': [{'entry': {'words': ['remove']}, 'reason': 'no items'}]},
            'refusals': {'checks': [{'words': ['remove'], 'text': 'declined'}]}}}
        for mode, masks in [('live', None), ('replay', {'guarded': [], 'marked': []})]:
            with self.subTest(mode=mode):
                report = copy.deepcopy(before)
                listings.upgrade_report(report, subject, mode)
                self.assertEqual(report, {'report_version': '5', 'listed': {
                    'rows': {'locations': [
                        {'entry': {'words': ['remove']}, 'location': '/items', 'description': 'live'},
                        {'entry': {'tool': 'read'}, 'location': '/items', 'description': 'live'}],
                        'may_be_empty': [{'entry': {'words': ['remove']}, 'reason': 'no items',
                                          'description': 'live', 'inherited': True}], 'unused': []},
                    'refusals': {'checks': [{'words': ['remove'], 'text': 'declined', 'kind': 'refusal'}],
                                 'previews': 0}, 'masks': masks, 'stdin': None}})

    def test_explicit_masks_and_completed_rows_are_kept(self):
        report = {'listed': {'rows': {'unused': ['literal']}, 'refusals': None}}
        masks = {'guarded': ['literal'], 'marked': []}
        listings.upgrade_report(report, {'commands': []}, 'replay', masks)
        self.assertEqual(report, {'report_version': '5', 'listed': {
            'rows': {'unused': ['literal']}, 'refusals': None, 'masks': masks, 'stdin': None}})

    def test_offline_stdin_and_description(self):
        report = {'listed': {'rows': {'locations': [{'entry': {'words': ['list']}, 'location': '/data'}],
                                     'may_be_empty': []}, 'refusals': None}}
        listings.upgrade_report(report, {'commands': [{'words': ['list'], 'rows': {'offline': '/data'}}]}, 'offline')
        self.assertEqual(report, {'report_version': '5', 'listed': {
            'rows': {'locations': [{'entry': {'words': ['list']}, 'location': '/data', 'description': 'offline'}],
                     'may_be_empty': [], 'unused': []}, 'refusals': None, 'masks': None, 'stdin': []}})


if __name__ == '__main__':
    unittest.main()
