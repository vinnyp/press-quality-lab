# Collection standing and report review dispositions

The findings were checked against collection specification 1.1 and the implementation. The owner-only section and the already completed specification edits were excluded. No optional anchor corpus case was added. The migration script regenerated 21 existing new-case inputs to add their missing terminal LF; an independent JSON comparison confirmed that their values did not change. No specification text or schema was edited.

The builder authored both the fixes and their new tests. The mutations below were planted separately, observed failing the named test, and restored. Compile failures were not counted as mutation evidence. The real-verifier tests were compiled but never run; their runtime checks remain with the caller.

## Record and baseline code findings

| Finding | Disposition and evidence |
|---|---|
| QO1 outcome checker applies invocation confinement before checks that run nothing | Fixed. Placeholder, discovery omission, stopped step, changed copy, empty target and missing secret decisions precede invocation-only confinement. Discovery still has its first invocation. Reintroducing the early confinement return failed `GateControls.test_invocation_free_checks` for empty target, placeholder, discovery omission and missing secret. Removing discovery's confinement branch failed `GateControls.test_invocation_failure_leaves_stopped_steps`. The migration uses the same text-derived script oracle. |
| Runner compares an input baseline with its own derived standing and withdrawal note | Fixed. The runner compares only an anchor's written standings with case expectations; reports compare the overall standing and withdrawal note directly with case expectations. No runner oracle imports `internal/standing`. Restoring the input-baseline fallback failed `TestBaselineStandingComparison/Missing`; suppressing entry comparison failed its `Entry` row. Scripted anchors read their published baseline from the store. |
| Anchor displays the replaced baseline | Fixed. Metadata comes from the published document. Substituting the prior document failed `TestAnchorPublishedStanding/Success`. |
| Baseline named/flagged promotion cardinality and schema boundaries lack tests | Fixed. `TestBaselineStandingRefusals` covers named without promotions, flagged with promotions, extra entry property, oversized version and swapped standing key. Removing each cardinality guard failed `NamedEmpty` or `FlaggedPromotions`; allowing extra properties failed `Extra`; raising the string bound failed `VersionLong`; disabling key membership failed `SwappedKey`. |
| Real binary commit oracle uses engine code | Fixed. The real-verifier harness reads `vcs.revision` and `vcs.modified` itself and requires 40 lowercase hexadecimal characters. All four evidence tag combinations compile. Runtime mutation evidence requires the caller's real-verifier run. |
| Machine substitution treats every result except out of scope as measured | Fixed. Only the four QR5 measured results substitute host facts, using expected judge results. Removing each measured result failed the corresponding `TestMachineBaselineSubstitution` row; adding `out_of_scope` failed that row. |
| Withdrawal callback implicitly waits for the standing callback to populate a pointer | Fixed. Both callbacks receive the same explicitly parsed immutable list. Suppressing the withdrawal callback's result failed `TestStandingCorpus/case_174`. |
| Baseline builder silently defaults an omitted result to flagged | Fixed. The result argument is required and all callers supply it. This is enforced by compilation; no new test is needed for the signature. |
| Baseline isolation test compares helper values rather than judge bytes | Fixed. `TestJudgeReceivesOnlyBaseline` inspects both actual judge calls. Returning the envelope instead of its baseline value failed this test. |
| Independent validators duplicate a standings-presence check | Fixed. Both baseline validators enforce QR5 key-set equality and let the schema enforce required properties. Disabling the engine validator's key-set check failed `EngineSchemaControls.test_standing_key_set` for missing, extra and swapped keys. Disabling the corpus validator's key-set check failed `SchemaControls.test_schema_examples` at `swapped_standings`. |
| Migration special-cases the invocation-failure case and compares decoded values only | Fixed. Invocation-only reasons are derived recursively from subject declarations, recordings and earlier-step dependencies whenever the host requires it. Generated input serialization is consistent. Skipping this derivation failed `MigrationTests.test_isolating_cases`; stripping the rewritten input's LF failed the same test's byte comparison. |

## Record and baseline test findings

| Finding | Disposition and evidence |
|---|---|
| Measured entry host facts lack platform-independent coverage | Fixed. `TestMeasuredEntryStanding` compares the complete entry with literal version, build, architecture and ordered promotions. Clearing each host field separately, or swapping promotions, failed `held_crediting`. |
| QR5 measured-result enumeration lacks rows | Fixed. Removing each of `held_crediting`, `held_non_crediting`, `failed` and `failed_expected` from the measured set failed its own `TestMeasuredEntryStanding` row. Treating `out_of_scope` as measured failed that row. |
| Flagged plus legacy rollup precedence lacks a row | Fixed. `TestFlaggedRollupPrecedence` checks both entry orders. Making flagged conditional on prior entries being named failed it. No optional corpus case was added. |
| Runner baseline comparison is fixture against fixture | Fixed as described above: comparison of the input baseline was removed, written baselines are read from the store, and the expected side is the case expectation. |
| Machine-facts test uses unknown commit and lacks carried baseline entries | Fixed. The commit is 40 hexadecimal characters. `TestMachineBaselineSubstitution` has measured and carried entries with distinct expected host facts. Replacing substituted facts with a wrong value failed `held_crediting`; leaving the expected commit unknown failed `TestMachineFactsSubstitution`; substituting carried facts failed `out_of_scope`. |
| Anchor standing comes from the replaced baseline | Fixed. `TestAnchorPublishedStanding` anchors over a stored 1.0 baseline and expects flagged current metadata. The prior-document mutation failed `Success`. |
| Named reader uses legacy examples and misses QR5 boundaries | Fixed. It reads active invalid examples including the QR5 example and all existing numbered valid baseline examples. The valid set is 01 through 07 and 09: 08 does not exist, so no file was invented. The invalid QR5 example correctly rejects under QE4. The separate parser refusal rows have the planted controls listed above. `TestNamedStandingRefusals` also exercises swapped keys, named without promotions and flagged with promotions through the named reader; removing each corresponding guard failed its own row. |
| Saved judge input is not compared with the 1.1 file baseline | Fixed in `TestBaselineWithdrawalResult`, with actual judge-byte coverage in `TestJudgeReceivesOnlyBaseline`. Passing the full envelope to the judge failed the latter. |
| Withdrawal-result comment overclaims the stub's coverage | Fixed. The comment now describes the pipeline callback boundary. No behavioral test was added for a comment change. |
| Standing corpus test omits null expected metadata | Fixed. It asserts absent standing and withdrawal metadata; comparison-none cases use the expected report value. Adding a default named baseline standing failed `TestStandingCorpus/case_001`. |
| Migration and gate Python tests are absent from check.sh | Fixed. Both suites now run from check.sh; migration runs with its pinned jsonschema dependency. Both suites pass independently. No test of shell wiring was added. |
| Single-baseline validator test lost its schema-only fault | Fixed. It changes `created_at` to a number. Disabling schema validation failed `EngineSchemaControls.test_single_baseline`. |
| Reader hard-codes case and host counts | Fixed. It derives coverage from enumerated cases and verifies that a missing host belongs to a real case. Forcing a scripted case's host absent failed `TestCorpusProjection`. |
| Optional scripted anchor corpus case | Not changed. The platform-independent scripted Run tests cover publication, refusal and faults without adding a corpus case. |

## Scorecard and report code findings

| Finding | Disposition and evidence |
|---|---|
| Comparison none still shows baseline metadata | Fixed. `TestNoComparisonStanding` uses a nonempty baseline with steering scope. Removing the comparison-none guard failed it. It asserts report null, no S line and no withdrawal note. |
| JSON argument detection and Cobra disagree | Fixed. Arguments are checked once; any pre-separator `--json=` form is rejected with 64 and no report. The same accepted-word decision drives the report and collection output. Disabling malformed-value rejection failed `TestRejectedJSONReport/JSONTrue`, `JSONFalse` and `JSONMixed`; the empty-value row also passes. |
| Anchor metadata appears before publication | Fixed. It is assigned only after successful publication. Assigning it during preparation failed `TestAnchorPublishedStanding/Record` and `Publish`; assigning prior metadata before writing failed `Prepare`, `Record`, `Publish` and `Refused`. |
| Collection fault or interrupt restores not_run after the gate ran | Fixed. A synchronized source wrapper retains completed controls and refreshes the result after collector cleanup. Disabling refresh failed both `TestGateFactsSurviveCollectionError/Error` and `Interrupt`. The wrapper forwards the pre-home guard; dropping that forwarding failed `TestGateSourcePreservesHomeGuard`. |
| Invocation cause ignores decision level and relevant captured invocations | Fixed. Level 7 selects confined kill; QO1 causes inspect the same subject runs and relevant captures as the decision code, excluding computations and changed copies. Forcing level-1 handling failed `TestInvocationCauseRelevantRuns/QO3`; removing captures failed `Capture`; including computations failed `ComputationIgnored`; broadening capture scope failed `UnrelatedCapture`; including changed copies failed `TestConfinementInvocationSelection`. |
| Invocation exits 71 then 65 select the wrong cause | Fixed. Reversing the 65-before-71 precedence failed `TestInvocationCauseRelevantRuns/RejectedWins`. |
| Go report-schema helper cannot support refusal rows | Fixed. Validation failures return an error. Disabling uniqueness, digest pattern, closed properties or string-length validation separately failed `TestReportSchemaRefusals/Duplicate`, `Digest`, `Extra` or `Host`. |
| Dead cause branch, diagnostics truncation and unnamed causes | Fixed. The dead host-override branch is removed. Diagnostics are stripped only after the dropped line parses and validates as a report. Causes have a named type and constants in record. Disabling report validation before stripping failed `TestDiagnosticsBeforeReport`. The type refactor adds no separate test. |

## Scorecard and report test findings

| Finding | Disposition and evidence |
|---|---|
| Real runs never enable report comparison | Fixed. The real harness saves stderr and enables report comparison for its JSON run, including the anchor case. Compiled under plain, scripted, necessity and combined evidence tags. Runtime mutation evidence remains with the caller because this task prohibits real-verifier execution. |
| Anchor tests need replaced standing and fault-path assertions | Fixed. `TestAnchorPublishedStanding` covers a stored legacy baseline, flagged current standing, scorecard S line, report value, preparation failure, record failure, publication failure and refusal. It inspects the post-fault file set. The anchor mutations above failed the appropriate rows. |
| Invocation action test only checks a substring | Fixed. It compares the entire action with the cause, specified action and conditional flagged suffix. Using the gate action table for invocation actions failed `TestInvocationCauseActions/Rejected` and `Killed`. |
| Named N sentence lacks build, architecture and nil mismatch rows | Fixed. `TestStandingUnreadAndBuildMismatch` covers each. Ignoring build matching failed `Build`; ignoring architecture matching failed `Arch`; changing unread rendering failed `Nil`. |
| Multi-invocation rows and unreachable host override | Fixed. The host-override row is removed. The 71-plus-65 row expects invocation_rejected; a marked kill plus an unmarked exit expects not_applied. Reversing priority failed `RejectedWins`; defaulting QO1 to confined_kill failed `MissingMarkerWins`. |
| Rejected non-JSON run lacks masking and escape coverage | Fixed. `TestRejectedStandingEscaped` uses a declared value and an escape character in the version. Bypassing terminal escaping failed it. |
| Unread host fact lacks QE22 coverage | Fixed. The nil-build row checks unread rendering and the named mismatch sentence. Removing unread rendering failed `TestStandingUnreadAndBuildMismatch/Nil`. |
| Scripted corpus silently skips reports when flag is false | Fixed. runCorpus refuses that state. Forcing the runner's ReportExpected false failed `TestCorpus/active/case_001`. |
| Schema checker lacks negative controls | Fixed. The four independent mutations and refusal rows are listed above. |
| Diagnostics helper discards an unvalidated line | Fixed. `TestDiagnosticsBeforeReport` preserves malformed and non-report lines. Disabling schema validation failed it. |
| Report-write failure lacks exit coverage | Fixed. `TestReportWriteFailure` fails only the final report write. Mapping that failure to 64 instead of 70 failed it. |

## Verification and remaining caller work

Passed targeted plain and scripted Go suites for the changed packages, including the full scripted corpus. The pending file is empty. Passed vet, staticcheck, errcheck and exhaustive for the changed packages under all four gate tag combinations. Passed the migration suite, Python gate controls, corpus-schema controls, outcome cross-check and case-id cross-check. The outcome checker compared 3678 pieces across 144 judge-checked cases with no underivable result or disagreement.

The Darwin evidence corpus compiles under macos_evidence, scripted plus macos_evidence, necessity_test plus macos_evidence, and all three tags. Linux grade and CLI test binaries compile with scripted enabled. No evidence test or real subject was run. The caller must run the long gate and the real-verifier evidence; this work does not claim those runs passed.

Only the reviewed process-test digest for `internal/corpusrunner/runner_test.go` changed, from `8fdec5358390467e14df3cbd2c6a983c7895288edfb1ce71116e2aa56244d68b` to `f794dab362b1cd3998b90ff8a9f13cc4bef32a2df4f152d3f6718236e066f64f`. Its process-starting code did not change: the additions read published baseline files and require the report comparison. No Go test gained a process start.
