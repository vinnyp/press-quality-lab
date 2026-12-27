# Build reviews: conformance collection 1.5 and steering collection 1.2 (2026-12-26)

**Range:** `origin/main..HEAD` of the pull request that builds and seals both drafts. The specification text, the change list and the requirements have their own logs: `docs/agent-reviews/2026-12-25-collection-1-5-requirements-peer-reviews.md`, `docs/agent-reviews/2026-12-25-collection-1-5-change-list-peer-reviews.md` and `docs/agent-reviews/2026-12-26-collection-1-5-draft-peer-reviews.md`.

## Round 1: code review at `d8144754`

**Reviewers:** correctness, security, reliability, testing, project standards, API contract and past learnings, plus one pass by a different model, which found nothing. **Verdict:** ready with fixes.

| # | Severity | Finding | Verified | Disposition |
|---|---|---|---|---|
| 1 | P1 | `scripts/test_masking_recordings.py`, which regenerates the ten legacy masking sets and checks their witnesses, ran in no check. | Yes: no caller in `check.sh`, `gate.sh` or the workflows | Fixed in `c675fea1`. `TestPythonTestsAreRun` now fails when a Python test script is run by no check |
| 2 | P2 | A server started inside a tool call was not counted as an earlier response, so a replay of a version 1 set missed a masked body that only the start read. | Yes, from the text of QL70 and the call order | Fixed in `5cae2820`, with a test through the MCP relay |
| 3 | P2 | No test was said to refuse a recorded input digest that differs from the declared one. | No: `TestParityStandardInput/other_digest` fails when that refusal is removed | Rejected |
| 4 | P2 | New subtest names held characters the coding standard does not allow. | Yes | Fixed in `8d9de963` |

## Round 2: breaking each rule on purpose

Each row is one change to the engine at `5cae2820`, with the test or published case that then failed. A run that did not compile was corrected and run again, and each command passed before the change. Case names stand for the subtests of the corpus runner.

This round found one defect and two missing tests, fixed in `a3b92cb2`:

- QL69 keeps a text mask only for a cookie's value. The engine kept it for the whole `Set-Cookie` header, so a number in an attribute got a text mask inside it.
- No test failed when a match that takes only the closing quote of a string counted as inside the string.
- The published case failed, but no engine test did, when a store description's separate sync command must not run.

Two changes failed nothing, and neither can change a result:

- Raising the count that `numberOffset` refuses by one: the search below it tests the last mask against the range, so it finds no offset for that count either.
- Removing the lines that empty the mask lists of a bound-cut exchange: such an exchange stores no body text, so its lists are already empty.

One new rule has no published case: a canary that takes a number mask (QL56, QL57). `CASES.md` says why no case can reach it.

| Rule | Break | What failed |
|---|---|---|
| LS1 | A subject file of version 1.4 may not carry a `steering` object. | `TestSteeringSubjectVersionPairing/1_4` |
| LS41 | The input price of claude-opus-5-6 is 3 dollars per million tokens, not 4. | `TestSteeringNewModelPlannedCosts/opus_5_6` |
| QE1 | The plan version is 2, not 3. | `TestStatedListedForm` |
| QE2 | A refusal check's identity keeps `text` beside `preview`. | `TestPreviewIdentity`, case-893 |
| QE9 | An invocation that gets only a `stdin` is not tiered `offline`. | `TestDeclaredStdinTier` |
| QE18 | A part of the input of 8 bytes is not masked; the floor is 9. | `TestDeclaredStdinMasking/Trimmed`, `TestDeclaredStdinMasking/UTF8ByteThreshold` |
| QE18 | The declared input is never added to the masker of a grade. | `TestDeclaredStdinPublication/Accepted`, `TestDeclaredStdinPublication/Rejected` |
| QE25 | A guarded check is listed under the marked list, so the guarded list stays empty. | `TestReplayMaskControls/guard_hold`, `TestReplayMaskControls/guard_red` |
| QE25 | A reason taken from the object is listed as the description's own. | `TestListedDescriptionNames`, case-935 |
| QE25 | A store description of a command whose sync must not run is not named `excluded` when only the sync command is excluded. | `TestUnusedStoreReasons/different_sync_excluded`, case-1014 |
| QE25 | An empty line of the input counts as a short part. | `TestDeclaredStdinListed`, case-919 |
| QE25 | Previews are counted as refusals (the preview count stays 0). | `TestListedPreviewAndEmptyLists`, case-893 |
| QH13 | A run whose key holds the digest gets no input: the resolver leaves `Stdin` empty. | `TestDeclaredStdinResolver/Declared` |
| QH13 | A discovery or refusal run inherits the template's input: the reset at the top of Resolve is removed. | `TestDeclaredStdinExcludedInvocations` |
| QH13 | The program gets /dev/null when input is declared, and a pipe when none is (macOS only). | `TestDeclaredStdinProcess/ExactEOF`, `TestDeclaredStdinProcess/PrintWithoutLineEnd` |
| QL23 | A JSON escape of a slash (\/) is no longer resolved. | `TestJSONEscapesResolvedBytes/simple` |
| QL23 | A lone high surrogate followed by a non-low unit is joined to it as a pair. | `TestJSONEscapesResolvedBytes/high_nonlow` |
| QL23 | The text resolved twice (mode 4) is resolved only once. | `TestJSONEscapesOriginalIntervals/second_origin` |
| QL23 | When a match is in the text as it is and also in a resolved text, the resolved match wins the tie, so the form's own spelling is lost. | `TestJSONResolvedOriginalSpan/unchanged_form_wins` |
| QL23 | The secret shapes are searched in every reading, not only in the text as it is and with whitespace and ANSI removed. | `TestEscapedShapePathRemainsText`, `TestJSONResolvedShapeReadings/escaped_shape` |
| QL23, QL47 | The key-leak collector no longer reads a response's supplied shapes in a text resolved twice. | `TestKeyLeakNormalizedSuppliedShapes/response`, `TestKeyLeakNormalizedSuppliedShapes/seed` |
| QL23 | A request value whose JSON-resolved reading is the whole supplied value is no longer recognised. | `TestEscapedRequestFormsNormalized` |
| QL23 | No JSON escape is resolved. | case-1026 (replay twin), case-1028, case-1030, case-1032 |
| QL23 | JSON escapes are resolved once, not twice. | case-1030 and its replay twin |
| QL54 | A recording written by a live grade has recording_version 1 and spec_version 1.5. | `TestRecordingFactsVersion` |
| QL55 | A scan of a masked result no longer reports a result whose number masks could not be confirmed. | `TestJSONNumberUnconfirmed` |
| QL55 | A set whose exchange lines hold `masks` against its recording_version is no longer unusable. | `TestRecordingMaskVersions/version1`, `TestRecordingMaskVersions/version2` |
| QL55 | Two spans of one list may overlap. | `TestRecordingMaskValidation/order`, `TestRecordingMaskValidation/overlap` |
| QL55 | A span may run past the end of its text. | `TestRecordingMaskValidation/outside` |
| QL55 | A mask value below 2,000,000,000 is accepted as a number mask. | `TestRecordingMaskValidation/below_range` |
| QL56 | Replay no longer places a canary's number mask in a request target. | `TestReplayNumberCanarySites/path`, `TestReplayNumberCanarySites/query` |
| QL56 | Replay no longer places a canary's number mask in a request body. | `TestReplayNumberCanarySites/body`, `TestReplayNumberCanarySites/string` |
| QL56 | A run of digits that is a number mask of the set is no longer passed over when canaries are sought. | `TestReplayNumberRequestAssertions` |
| QL56 | A canary that stands as a whole path segment or query value gets no number mask. | `TestReplayRecordingWholeCanary/path`, `TestReplayRecordingWholeCanary/query` |
| QL57 | A replay canary that starts with 0 and is all digits is no longer drawn again. | `TestReplayCanaryRedraw/leading_zero` |
| QL57 | A canary is redrawn only when it holds a number mask, not when it lies inside one. | `TestReplayCanaryRedraw/inside_mask` |
| QL69 | A line made only of spaces and tabs is no longer 'empty', so a body of JSON lines with such a line is not JSON by lines. | `TestJSONJoinedMasks/line_empty` |
| QL69 | A match that is a whole number inside a JSON body is masked as a quoted text mask instead of a number mask. | `TestJSONMaskRows/number`, case-970 (replay twin) |
| QL69 | A match that touches only the closing quote of a string is treated as inside the string, so the quotes are kept and no whole-string mask is written. | `TestJSONMaskRows/closing_quote` |
| QL69 | A match in true, false, null, an object or an array is replaced by a text mask without quotes, so the result is not a string. | `TestJSONMaskRows/quotes`, `TestJSONMaskRows/word`, case-978 (replay twin) |
| QL69 | A match across lines of a JSON-lines body replaces only the first line it touches. | `TestJSONMaskRows/lines`, case-992 (replay twin) |
| QL69 | A base64 run in a JSON string is no longer cut at an earlier escape, so the run starts at the string's first byte. | `TestJSONBase64StopsAtEscape` |
| QL69 | The step between two numbers' masks is 1,000, not 1,009. | `TestJSONNumberSet` |
| QL69 | A mask is no longer kept away from the text of a form of 8 bytes of a shorter masked value (the form's own length counts from 9). | `TestJSONNumberOffsetAvoidsForms` |
| QL69 | The clash test no longer reads a mask-shaped number in the texts the masker holds, so a mask can equal API text. | `TestJSONNumberSet` |
| QL69 | Two spellings of one number with trailing zeros no longer share a decimal key, so they get different masks. | `TestJSONExactDecimalNumbers` |
| QL69 | A value masked only at its declared place is sought everywhere afterwards. | `TestJSONNumberShortLocation` |
| QL69 | A path or query value with zeros in front counts as the plain spelling of the number and takes its mask. | `TestJSONNumberSet` |
| QL69 | A run of digits that starts with 0 is taken for the number and gets its mask. | `TestJSONNumberSet` |
| QL69 | The name and attributes of a `Set-Cookie` header take no number mask (the engine before this review). | `TestJSONNumberSetCookieAttributes/attribute`, `TestJSONNumberSetCookieAttributes/cookie_name` |
| QL69 | A match that takes only the opening quote of a string counts as inside it. | `TestJSONMaskRows/opening_quote` |
| QL70 | A check no longer depends on earlier invocations of its home (the order test is reversed). | `TestReplayDependencies/earlier_same_home`, case-1005 |
| QL70 | The exception for earlier calls of one server start applies to the mark, not to the guard. | `TestReplayDependenciesToolEarlierCalls`, case-1023 |
| QL70 | Steps a check compares or whose values a computation reads are no longer dependencies. | `TestReplayDependencies/computation`, `TestReplayDependencies/precondition_computation` |
| QL70 | The exchanges a check depends on are ordered by the latest request start, not the earliest. | `TestReplayDependenciesSyncAndRequestOrder` |
| QL70 | The guard also runs on a set of recording version 2. | `TestReplayGuardVersionTwoBrokenFlag` |
| QL70 | The guard covers only a red, not a hold. | `TestReplayMaskControls/guard_hold`, `TestReplayMaskControls/guard_new_check`, case-1002 |
| QL70 | The exception for recorded programs is reversed: the guard spares a changed binary and stops the recorded one. | `TestReplayMaskControls/live_hold_stands`, `TestReplayMaskControls/live_red_stands`, case-1002, case-1005 |
| QL70 | The guard also changes a key-leak check. | `TestReplayGuardKeyLeakChangedBinary` |
| QL70 | The guard names the last broken exchange, not the first. | `TestReplayMaskControls/guard_hold`, `TestReplayMaskControls/guard_red` |
| QL70 | The mark is added to a held check as well as a red one. | `TestReplayMaskControls/changed_binary`, `TestReplayMaskControls/live_hold_stands`, case-1004 |
| QL70 | A check that was also red live gets the other next action. | `TestReplayMaskControls/live_red_stands`, `TestReplayMaskControls/version_two_red`, case-1003, case-1004 |
| QL70 | A body with a mask is a broken body only when its content type is exactly application/json (the +json suffix is dropped). | `TestReplayBodyMasks/suffix_and_parameters`, case-1007 |
| QL70 | The mask is read as the letter a, not the digit 1, when the body is checked again. | `TestReplayBodyMasks/broken_number`, `TestReplayBodyMasks/lone_surrogate_broken`, case-1000 |
| QL70 | A body that is already one JSON value is checked for breakage as well. | `TestReplayBodyMasks/invalid_utf8_quoted`, `TestReplayBodyMasks/repeated_member_quoted` |
| QL70 | A mask in version 1 text may also be spelled with upper-case hexadecimal digits. | `TestReplayBodyMasks/uppercase_hex` |
| QL70 | A set of version 2 counts as masked when any list, not the response body list, has a span. | `TestReplayBodyMasksProvenance/header_only`, `TestReplayBodyMasksProvenance/number_span` |
| QP3 | The byte-bound check of a command with a declared input no longer carries the input's digest in its id. | `TestStdinCheckParameters`, case-910 |
| QP21 | A preview's unconfirmed call is no longer required to end with a success code. | `TestPreviewControls/error_exit`, case-897 |
| QP21 | A kill of the confirmed call counts as a sign of removal for a preview. | `TestPreviewControls/empty_seed`, `TestPreviewControls/kill_only`, case-895 |
| QP21 | After a data-file change by the unconfirmed call, a seeded file the confirmed call removes counts as a sign of removal for a preview. | `TestPreviewControls/changed_bytes_require_read`, case-902 |
| QP21 | A declared preview is read as the refusal's text: the engine takes the preview for a refusal. | `TestPreviewControls/changed_bytes_require_read`, `TestPreviewControls/read_changed`, case-893 |
| QP22 | A single record that is an empty object counts one row. | `TestSingleRecordRows/empty`, case-1021 |
| QP22 | A single record is read as an array: an object is unreadable, and an array counts as a record. | `TestSingleRecordRows/empty`, `TestSingleRecordRows/record`, case-927 |
| QP22 | A named text item is ignored: rows are counted in the first item. | `TestNamedTextItemRows/selected` |
| QP23 | A description's own reason no longer makes the check unable to credit; only the object's reason does. | `TestSubjectVersionStableID`, case-934 |
| QH15 | A question about a path in the home is refused, or one about a directory above it. | `TestMacOSAllowances`, `TestMacOSSubjectPathResolution/HomeFile` |
| QH15 | The subject may ask an `fs-info` question about any path. | `TestMacOSSubjectPathResolution/KernelOutsideLink`, `TestMacOSSubjectPathResolutionOtherVolume` |
| QH15 | The computation may resolve a path in its home. | `TestMacOSSubjectPathResolution/ComputationHomeFile` |
| QE22 | A release with an earlier promotion is said not to be on the list. | `TestStandingScorecardCases/case_964` |
| QR2 | A promotion made under 1.4, or under 1.1, carries forward again. | `TestCarryForward/1_4_new_profile`, `TestCarryForward/1_1_new_profile` |
| QR2 | The version is not checked. | `TestCarryForward`, each `active_digests` row |
| QR2 | The manifest, the subject profile or the computation profile is not checked. | `TestCarryForward/active_wrong_manifest`, `TestCarryForward/active_wrong_subject`, `TestCarryForward/active_wrong_computation` |
| QS1 | A `stdin` in a version 1.3 file is no longer an unknown member. | `TestVersion14Availability/1_0_stdin`, `TestVersion14Availability/1_1_stdin`, case-940 |
| QS6 | A refusal that declares both `text` and `preview` is accepted. | `TestVersion14Validation/both`, case-949 |
| QS7 | Two settings that give `stdin` to one command are accepted. | `TestVersion14Validation/stdin_duplicate`, case-943 |
| QS7 | The 4,096 bound of `stdin` counts characters, not bytes. | `TestVersion14Validation/stdin_utf8_over`, case-961 |
| QS7 | A discovery (help) invocation gets the declared input digest in its key. | `TestStdinIdentity` |
| QS13 | The source-label store run reads the `live` description even when a `store` description is declared. | `TestWorkedStoreDescription`, case-998 |
| QS13 | A `single_record` description with the format ndjson is accepted. | `TestVersion14Validation/single_record_ndjson`, case-957 |
| QT5 | The invocation key of an invocation with a declared input holds the digest of the text plus a line feed. | `TestStdinIdentity`, case-910 |
| QT5 | A recording with a `stdin` key is accepted with behaviour_version 1.1. | `TestBehaviour12Stdin/1_2_stdin` |

## Round 3: letting a tool resolve a path in its home (2026-12-27)

Three reviewers who did not write the change read it before it joined the pull request: one for security, one for code and tests, and one a different model. None found a way out of the confinement. What they found, checked against the text, the code and a macOS probe:

| Finding | Severity | What was done |
|---|---|---|
| QH15 said that a question about the volume of any directory above the home is answered. With the home on another volume, macOS judges the question by the mount point and it is refused. | Major | Reproduced on a disk image. QH15, section 8, R135 and the guide corrected; `TestMacOSSubjectPathResolutionOtherVolume` added. |
| The flagged sentence of QE22 said that a release is not on the list when its promotion only belongs to an earlier version. | Major | QE22's sentences F and R, the scorecard, `README.md` and `CONCEPTS.md` corrected. |
| No test let the kernel follow a link, and none ran a computation that resolves a path. | Major | Rows added to `TestMacOSSubjectPathResolution`. |
| A promotion does not show the refusals QH15 states beside the two lines, because their test is not in the suite's manifest. | Major by one reviewer, Minor by another | Not added. QE22 already says that a standing does not show refusals only the text states; section 8 now says it of these. The test runs with the evidence for the seal. |
| `AncestorStatfs` and `HomeStatfs` passed before the change too. | Major by one reviewer | They are no witness of the two lines, and the test now says so. The witnesses are `HomeFile` and `TestMacOSAllowances`. |
| The limits left out the volume's name, identifier, mount point and device; two sentences of the text credited the spike with what 1.5 adds; the guide left out that `/` can be listed. | Minor | Corrected. |
| The imitation of realpath asked one question that the real one does not. | Nit | Removed from the test program and from the form `resolves-home`, whose recording was made again: the behaviour is the same. |
| A wrong `twin` in case-964, subtest names with a dot, a missing ledger entry, unused constants, stale lines. | Minor and Nit | Corrected. |

The security reviewer read the corrected text again and found one more fault: a `getattrlist` request can be refused where a `statfs` question about the same volume is answered. New test rows showed that this holds for the volume's UUID and not for its name or size, which macOS answers for any path. QH15 and section 8 now state each, and rows of both macOS tests show them.

Not followed: the claim that a question about `/private` shows the root volume. The probe showed the data volume.

Limit: the unit tests of the form `resolves-home` do not show that the form itself resolves its path, only that its parts do. The form was run under both profiles on macOS: the earlier one kills it, and the new one lets it exit 0.

## Known limits, not fixed

- `internal/record/mask.go` releases each finished line, so a secret split at a line feed across two writes could be printed in part. The behaviour is older than this change, and no caller was found that writes so.
- The positions of removed and resolved bytes take 16 bytes for each byte of a body, so a body of 8 to 16 MiB takes 130 to 400 MiB while it is masked.
- `cmd/pql-relay/session.go` keeps an entry of `playbackIDs` when a match is cancelled, until the session ends.
- The review read a sample of the cases, and did not compare every schema with the engine's types member by member.
