"""Report listing fields shared by synthetic case generators (QE23, QE25, QL60)."""

def owner(subject, entry):
    """QE25: row entries name a declared command or MCP tool."""
    if 'words' in entry:
        return next(c for c in subject['commands'] if c['words'] == entry['words'])
    return next(t for t in subject['live']['mcp']['tools'] if t['name'] == entry['tool'])


def rows_descriptions(rows, subject, mode):
    """QE25, QS13: 1.3 locations govern offline or live; object reasons are inherited.

    No sealed case declares a store description, or a description-local reason.
    Older subjects are intentionally retained, rather than rewritten as version 1.4.
    """
    if rows is None:
        return
    description = 'offline' if mode == 'offline' else 'live'
    if 'unused' in rows:
        return
    for location in rows['locations']:
        declared = owner(subject, location['entry'])['rows']
        if declared[description] != location['location']:
            raise ValueError('row location disagrees with its subject declaration')
        location['description'] = description
    for reason in rows['may_be_empty']:
        declared = owner(subject, reason['entry'])['rows']
        if declared['may_be_empty'] != reason['reason']:
            raise ValueError('row reason disagrees with its subject declaration')
        reason['description'] = description
        reason['inherited'] = True
    if any(isinstance(c.get('rows'), dict) and 'store' in c['rows'] for c in subject['commands']):
        raise ValueError('a new store description needs its own migration rule')
    rows['unused'] = []


def refusal_kinds(refusals, subject):
    """QE25: every sealed refusal declares text; previews count zero."""
    if refusals is None:
        return
    for check in refusals['checks']:
        declared = owner(subject, dict(words=check['words']))['refusal']
        if 'preview' in declared or declared['text'] != check['text']:
            raise ValueError('a new refusal declaration needs its own migration rule')
        check['kind'] = 'refusal'
    refusals['previews'] = 0


def standard_input(subject, mode):
    """QE25, QS7: no 1.4 case has the new subject-1.4 stdin declaration."""
    if any('stdin' in setting for setting in subject.get('offline', [])):
        raise ValueError('a new stdin declaration needs its own migration rule')
    return [] if mode == 'offline' else None


def replay_masks(mode):
    """QE25, QL70: twins read version 2, so none is guarded.

    No red check depends on a masked response body in the sealed cases. The fixtures
    of red cases emit ordinary records, cursors, counts and errors, not credentials.
    Header masks do not count. The response-part fixture has masked bodies, but its
    checks are never red. CASES.md records the fixture/dependency audit.
    """
    return dict(guarded=[], marked=[]) if mode == 'replay' else None


def upgrade_report(report, subject, mode, masks=None):
    """QE23, QL60: version 5, including reports whose listed is null."""
    report['report_version'] = '5'
    listed = report['listed']
    if listed is None:
        return
    rows_descriptions(listed['rows'], subject, mode)
    refusal_kinds(listed['refusals'], subject)
    listed['masks'] = replay_masks(mode) if masks is None else masks
    listed['stdin'] = standard_input(subject, mode)

