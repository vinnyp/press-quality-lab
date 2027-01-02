# Steering collection 1.3: what differs from 1.2

Version 1.2 is sealed and is in git's history (`docs/specs/history.md`). This folder holds the current text. No rule about a trial, a pool, a price, a stop or a refusal changed, so every stored trial and every live baseline keeps counting. This file binds nothing.

| Rule | What changed | Why | Cases | Seeded mistake |
|---|---|---|---|---|
| LS0 | The version string, what it goes with, and that the text changes in place until the owner approves it | One approved set now names all three specifications | none: a wrong string fails every case | none: `test_current_full_report_keeps_oracle_decisions` in `scripts/test_steering_kit.py` asserts the version; LS0 adds no separate decision |
| LS1 | A version 1.5 subject file may hold `steering` | Conformance 2.0 adds that version | A 1.5 file with a steering object | It is rejected `steering-ls1-version` |
| LS3 | Says that a file with no `live` is read as one whose `live.mcp` is `"none"`, and that LS4's rules on a tool's declaration are then not checked either | A 1.5 file may have no `live` | A 1.5 file with a marked tool and no `live` | It is rejected `steering-ls3-no-live` |
| LS11 | The condition's `rulebook` is described as the version of the judge's rules for trials. Its value stays `1.0` | Judge 1.1 did not change those rules, and a new value would start every pool again | none: the judge never looks inside a condition | The value follows the judge's version. The engine's test of a fixed condition digest catches it `steering-ls11-trial-version` |
| LS2, LS4, LS6 to LS10, LS12, LS15 to LS18, LS22 to LS26, LS30 to LS40, LS42 to LS44, LS46 | "conformance" stands before a rule id of the other specification, where "1.5" stood | The text no longer names a version in each reference | none: no behaviour changed | none: reference wording only; no rule changed |
| LS41 | The price table belongs to this version's rules, where it was sealed with them, and its prices are those read on the date steering 1.2 was sealed. None changed | A version is now approved, not sealed, so it has no seal date of its own | none: no price changed | none: no behaviour changed |
