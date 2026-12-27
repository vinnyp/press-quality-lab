# Conformance collection 1.5: the change list (draft)

**Status:** draft, revision 3, 2026-12-25. This becomes the closed list of changes in `docs/specs/conformance-collection-1.5/` and `docs/specs/steering-collection-1.2/`. Each starts as a full copy of its sealed predecessor, and these are the only changes it makes. VR, VAE and KTD ids are those of `docs/plans/2026-12-25-2223-feat-conformance-collection-1-5-plan.md`. The specification text does not use them.

## What the trials showed

Three facts were tried on macOS 27.2 (26B123) before any text was written. Every run was offline. No model and no live API was called.

### The file-system question (FR-5)

The tool behind FR-5 was graded with the 1.4 engine and with a scratch build whose subject profile has the two new lines. Its file declares 11 commands, and each grade made the same 50 checks.

| Measure | 1.4 profile | With the two lines |
|---|---|---|
| Commands the confinement killed | 8 | 2 |
| Checks not observed, `confined_kill` | 33 | 8 |
| Checks not observed for another cause | 9 | 25 |
| Checks held | 5 | 9 |
| Checks red | 3 | 8 |

Both grades read the tool's version 1.0 subject file. The 1.4 close-out counts 37 kills because it read the version 1.3 copy, whose offline settings differ.

- Three grades with the two lines gave the same outcome for every check.
- Of the six freed commands, one is now measured. The other five run to their end and fail, because the seed lacks the file each one imports. Each of the five has one new red, its exit code, which the author fixes by seeding the file.
- The two commands still killed start another program. The system log names `process-fork` for both when they are run by hand under the same profile. The grade's own runs left no log line for them.
- Each of these stays refused: resolving a directory beside the home, a question about the root or about an unrelated volume, reading the mount list, and resolving a link in the home that points outside it.
- A link in the home that points to a directory above the home is answered with that directory.

**The owner's decision, 2026-12-25.** The permission stays limited to the file-system question. A command that starts another program stays not observed and is never red for it, and the text and the guide say so.

### A pipe as standard input

A small compiled program ran under the unchanged production launcher and the unchanged 1.4 subject profile, with a pipe as its standard input.

| Program | Result |
|---|---|
| reads to the end: 1 byte, 4,096 bytes, and text with no final line end | got exactly the bytes given |
| never reads, or closes its standard input at once | exits normally |
| exits at once, 200 runs | no wrong exit, and no writer left behind |
| never reads and passes its budget | killed at its budget as usual, and the writer ends |
| opens `/dev/stdin` or `/dev/fd/0` by name | killed, with the null device too |

A shell script and a Python program are killed before they print anything, with the null device too. A program under this profile cannot start a child, so no child can hold the pipe open.

### A delete that previews

One real tool's delete ran with its present declaration, on a fresh copy of the same seed each time.

| Run | Result |
|---|---|
| without its confirmation | success code, prints the declared text, and every seeded file is unchanged |
| with a made-up flag | exits 2, without the declared text |
| with its confirmation | success code, without the declared text; the store's main file is gone, and the declared read command prints an empty list |

No run was killed. The delete therefore meets VR11 by both signs, and its subject file needs only the new declaration. The signs were read by hand, because no engine has the preview check yet.

## Masks that keep JSON valid (FR-1)

- **C1. New clause QL69, a body that is JSON.** Masking treats a request or response body as JSON when its decoded bytes are one JSON value by RFC 8259's grammar, or when each of its lines that is not empty is one. The content type is not read. A repeated member name and a string that is not UTF-8 do not matter. A body nested deeper than 10,000 levels is not JSON. A line ends at a line feed, and a line of JSON whitespace only is empty. A text, as the readings table defines it, that is not such a body is *plain text*.
- **C2. QL69, what is replaced in JSON.** Matches are found and resolved as QL23 says today. Then, for each match:

  | The match lies in | What is replaced |
  |---|---|
  | a number | the whole number, sign, fraction and exponent included, by a number mask |
  | the characters between the quotes of a string or a member name | the match, widened to whole escapes, by the text mask in the match's form |
  | the same, with one or both of those quotes | the whole string or name, by a text mask in quotes |
  | `true`, `false` or `null` | the value, by a text mask in quotes |
  | more than one of these, or the characters between them | the smallest object or array that holds the match, or the top-level value when none does, by a text mask in quotes |
  | more than one line of a body that is not itself one JSON value | the top-level value of each line it touches, by a text mask in quotes, with the line ends kept |

  - **Overlaps are joined.** Everything that any of the overlapping replacements covers is replaced. Inside one string the joined span takes one text mask. On lines, each line touched is replaced once. Otherwise the smallest value that holds them all is replaced. A joined text mask, and a text mask in quotes, is the plain mask of the first match in what it replaces.
  - **The result is parsed again.** If a line, or a body of one value, no longer parses, every replaced part of it grows to the object or array around it, and at last to the whole line or body.
  - **A base64 run** that is encoded again stops at an escape. The span of its mask is the characters that hold at least one bit of the mask. When the run cannot be decoded within that limit, the matched characters take the plain mask.
  - A declared response credential part follows the table: a number there becomes a number mask. In 1.4 it became a string.
- **C3. QL69, number masks.** A number mask is a decimal integer from 2,000,000,000 to 2,147,483,647.
  - **One number, one mask.** Two numbers are the same when their exact decimal values are equal, with no rounding, so `12345678` and `1.2345678e7` share a mask. Masks are given in the order numbers are first replaced, a replacement under C4 included, by QL23's order of occurrences.
  - **The block.** The `i`-th number, from 0, gets `2,000,000,000 + j + 1,009 × i`. `j` is the smallest of 0 to 1,008 for which no mask clashes. A mask clashes when its digits occur in any text the masker reads, JSON bodies included, before masking, or when they hold a masked value of 8 bytes or more. When no `j` serves, or a mask would pass the range, masking is unconfirmed (QL23).
  - Every number uses the same range, so nothing about the hidden number can be read from its mask.
  - An occurrence replaced by a number mask still counts as an occurrence of its value when QL23 gives text ordinals.
- **C4. QL69, the same mask everywhere.** A number is *sought everywhere* when it was replaced in a JSON body because it holds a match of a value QL23 seeks everywhere. A value masked only at its declared place, or in its own cookie header, does not make it so.
  - **In JSON,** each number equal to one sought everywhere gets its mask.
  - **In plain text, and between the quotes of a JSON string or name,** two things get its mask:
    - a whole query value, path segment or string that is the number's *plain spelling*: a minus sign if it is negative, no zero in front except one before a point, no zero at the end of a fraction, and no exponent. A query value and a path segment are read after percent-decoding once;
    - a run of digits that does not start with `0`, has no digit on either side, and has that number as its value.
  - A percent escape or a JSON escape counts as one character that is not a digit, inside a run and beside it.
  - Every other spelling keeps QL23's text mask. So `0012345678` never gets the mask of `12345678`, and a build that drops the zeros is not taken for a right one.
  - Where another match overlaps such a run and reaches outside it, that match is replaced as before and the run is not.
  - **What keeps its text mask because of where it stands:** a credential location, an always-masked header, a `Set-Cookie` value, a declared response-credential header, and a declared response credential part that is a string. The state of a credential is therefore read as before.
- **C5. QL55, `recording_version` `2`.** Each exchange line gains `masks`, an object with the members `target`, `request_headers`, `request_body`, `response_headers`, `response_body` and `location`. Every member is present. Each is a list of `{"at", "length", "value"}`, in order and without overlap, one for each span the engine replaced, and is `[]` when nothing was replaced, when the text is `null`, and for a body a bound cut.
  - `at` and `length` count bytes of the text as the set holds it. For a body they count its decoded bytes. An entry of the two header lists also has `header`, the header's position from 0, and lists spans of values only. An entry of `location` also has `member`.
  - `value` is a mask ordinal when the span is a number mask that equals, read as a JSON number, a value the engine placed: the lowest such ordinal. Otherwise it is `null`.
  - A set is unusable when a list names bytes outside its text, is out of order, or overlaps.
  - Text that looks like a mask and is in no list of its own text is the API's own text.
  - The other places a mask can stand have no list, because replay serves none of them: refusal records, header names, the method and `accept_encoding`.
  - The lists count toward QL32's 1 GiB in the set as it is written, not in the count made during the grade.
- **C6. QL23** points to QL69 for bodies and number masks, and says two things the engine already does:
  - A foreign value of fewer than 8 bytes is masked in its own place and is not sought elsewhere.
  - The scan passes over exactly the spans the engine itself replaced or wrote, in every text it reads. It knows them from the masking pass, whether or not C5 lists them.

  Masking in a grade that keeps no recording follows the same rules, so both kinds agree on when masking is unconfirmed. Everything QL23 masks outside a recording set still becomes `*`.
- **C7. QL45, live computations.** In a live grade a computation reads response and request bodies with QL23's text masks, as in 1.4, in numbers too. In a replay it reads what replay served. With a number mask, a live computation would succeed on a number the tool never printed, a false red. A masked string behaves as in 1.4.
- **C8. QL56 and QL57, matching.** For a set of `recording_version` `2`, replay's replacement of canaries follows C4. Where the canary stands as a whole number, value, segment or run, it gets the number mask whose span names that credential's ordinal, when the set has one. Matching is otherwise unchanged: a request that holds a number the recording does not is not recorded. Two rules keep a canary and a number mask apart:
  - A run of digits that is a number mask of the set is passed over when canaries are sought.
  - Where the credential's form allows another, a canary made only of digits is drawn again when it starts with `0`, and a canary of 8 characters or more is drawn again when it holds, is, or lies in a number mask of the set.
- **C9. Stated limits of number masks.**
  - Arithmetic on a mask can land on another mask. Steps of 1,009 keep a difference of 1 and of a common page size clear of one.
  - A mask does not keep a number's size or order. A tool that sorts, compares or filters on it, reads it as a date, or is checked against the real value may be red in replay. A tool that loses digits of a large number, by reading it as a float or a 32-bit integer, may hold in replay, because a mask fits both. Only a live grade shows that.
  - A body that holds JSON but is not JSON by C1 is plain text, so a mask can still break it for the tool: an event stream, JSON after a guard prefix or a byte order mark, JSON with `NaN`, and JSON nested deeper than 10,000 levels. A red there is marked.
  - A tool that writes a number in another form than it read, such as with zeros in front or grouped digits, is not matched.
  - A supplied value of digits that the tool builds into a longer number is not matched.
  - A masked `true`, `false`, `null`, object or array becomes a string, and a masked fraction or negative number becomes a positive integer. A tool that depends on the type or the sign may fail in replay. Its red is marked (C12).
  - A value masked only in its own place and sent back by the tool is not recorded.
  - A check that C7 leaves not observed live is `replay_diverged` in a replay of the same programs.

## The replay guard (FR-1)

- **C10. New clause QL70, the responses a check depends on.** In a replay, a check depends on the responses served to:
  - each invocation it judges;
  - each invocation, a server start included, that ran earlier in the same home: a runbook's earlier steps, and the sync before a generated check that reads its home;
  - each step it compares (QL39);
  - each step its computations read (QL45).

  There is one exception, in a runbook too: a check of a tool call does not depend on the earlier calls of its own server start, unless it compares or reads them. Only response bodies count. A stated limit follows: a server that keeps a broken response from one call can make a later call red, and that red stands, unmarked.
- **C11. QL70, the guard.** It applies to a set of `recording_version` `1`, to every check but key-leak, and only when the check is `not_held` after QL42's steps 1 to 25 and QS5's override. The check becomes not observed with `input_missing` and the cause `recorded_body_broken` when it depends on a broken body, unless the replayed programs are the recorded ones and its live outcome was `not_held`.
  - **A mask broke a body** when all four hold: its content type, without parameters and letter case, is `application/json` or ends in `+json`; it holds a mask; it is not one JSON value (C1); and it is one after each mask in it is replaced by the digit `1`.
  - In such a set a mask is `pqlmasked` and eight lowercase hexadecimal digits, in any form of QL23.
  - The record names the first such exchange, in the order replay served them, and the check's live outcome: `held`, `not_held`, `not_observed`, or `none` when the recording has none for its id.
  - A set of version `2` needs no guard. C2 leaves every body that was JSON by C1 as JSON, so a body that is not JSON there was not JSON before masking, and its red stands.
  - Stated limits:
    - Any red of a check that depends on a broken body, whatever its cause, is not measured until a live grade.
    - Lines of JSON, and JSON under another content type, are not guarded. A red there is marked.
    - Version `1` does not say whether a body was valid before masking. One that was invalid only because of the secret itself, such as a key without quotes, counts as broken.
    - A body whose escape or quoted member name a mask cut does not parse with the digit either, so it is not guarded. A red there is marked.
- **C12. QL70, the mark.** A check that is still `not_held` after step 26, and is not key-leak, is marked when it depends on a response body that holds a mask, by C5's list or C11's pattern. The mark changes no outcome. Its next action is the first of these that applies:
  - The check was red live as well: "This check was also red in the live grade."
  - Otherwise: "A response this check depends on holds a mask, which may be the cause. A live grade settles it."
- **C13. QL42, step 26.** QL70's guard is tried first in step 26, on the result that step reads. When it does not apply, the divergence control follows as before. No other step moves. Step 26 and the readings table say that a check with no live outcome is never changed by that step. Both sentences now speak of the divergence control only: the guard applies to such a check, because an edited subject file gives a check a new id. The guard never makes a check hold, and nothing in it applies live or offline.

## Where rows are (FR-2, FR-6, FR-7)

- **C14. QS13, a version 1.4 file.** `rows` stays `none` or an object with `may_be_empty`. The object holds one or more *descriptions*: `offline`, `live` and `store` for a command, `live` for a tool.

  | Member of a description | Value |
  |---|---|
  | `format`, `pointer`, and a tool's `source` | as in 1.3 |
  | `may_be_empty` | optional: a reason of 1 to 512 characters, for this description alone |
  | `single_record` | optional, a command's only: `true`. The format is then `json`. `false` rejects the file |
  | `item` | optional, a tool's only, with `source` `text`: an integer from 0 to 65,535, the position of one text item among the result's text items |

  The object's own `may_be_empty` stays required. A reason there stands for each description that has none. `null` there gives none.
- **C15. QS13, which description governs a run.** Offline runs: `offline`. The source label's store run: `store`, or `live` when there is no `store`, its reason included. Every other live or replay run: `live`, also when the run falls back to the store.
- **C16. QP22, two more ways to count.**

  | Declared | The value at the pointer | Rows |
  |---|---|---|
  | `single_record` | an object with one member or more | one |
  | `single_record` | `{}` or `null` | zero |
  | `single_record` | anything else, or nothing | unreadable |

  With `item`, the output is that text item alone. A result with no such item is unreadable. An error object, or an object around an empty list, counts as a record, a stated limit: the author points at the record itself. So does an empty record that a tool prints with its fields blank, such as `{"id": 0, "name": ""}`.
- **C17. QP23** reads the description that governs the check's run, and its reason. A description that governs none of a check's runs changes nothing about it.
- **C18. A store description no run uses** is accepted. In a live or replay grade it is unused when the required set holds no source-label store check for its command. The grade lists it with the first of these that is true:

  | Reason | When |
  |---|---|
  | `placeholder` | a placeholder in the file keeps the check out |
  | `excluded` | the command must not run live (QL67) |
  | `out_of_scope` | the requested scope leaves the command out |
  | `no_sync` | no sync is declared |
  | `no_store_label` | every other case, such as a writer, or a command that does not declare `network_down` `store` and `prints_source` |

  A store check whose sync failed still uses its description. An offline grade lists none.
## Deletes that preview (FR-3)

- **C19. QS6, `preview`.** In a version 1.4 file a `refusal` holds exactly one of `text` and `preview`. `preview` is 8 to 1,024 characters that the unconfirmed call prints when it only shows what it would delete.
- **C20. QP20 and QP21, the outcome of a preview.** The runs do not change. `preview` takes the place of `text` in every rule, and two rows change:

  | Row | For a preview |
  |---|---|
  | 10 | The unconfirmed call ended with a code that is not one of a successful run, or `preview` is in the kept bytes of neither stream: not observed with `preview_not_shown` |
  | 12 | The confirmed control does not pass: not observed with `removal_not_shown`. Its first sign, a kill, does not count |

  A preview that changes data, crashes or runs past its budget is `not_held`, as for a refusal. With a seed that has no content neither remaining sign can be seen, so a preview never holds there, a stated limit. Another limit is that sign 3 sees a change and not a removal: a confirmed call that damages the store so that the read-back fails counts as a change.

## Standard input (FR-4)

- **C21. QS7, `stdin`.** In a version 1.4 file an offline setting may hold `stdin`, a string of 1 to 4,096 bytes in UTF-8. The runs its command's offline arguments reach get those bytes, nothing added, and then the end of the input. No help, refusal-check, live or replay run gets it, and no computation. Two settings that give `stdin` to one command reject the file.
- **C22. QH13.** Standard input reads a pipe that holds the declared bytes, or `/dev/null` when none are declared. The engine writes the bytes while the program runs and stops when the program ends. A program that reads none or some of them is judged like any other. The planted-secret control (QH27) gets the same input. QH15's list of streams gains reading its own standard input.
  - Stated limits: a program that opens `/dev/stdin` or `/dev/fd/0` by name is killed, as in 1.4. An interpreter or a shell script is killed before it reads anything, as in 1.4.
- **C23. QE9.** An invocation that gets `stdin` applies an offline setting, so its tier is `offline`.
- **C24. QT5.** An invocation's key gains the optional member `stdin`, the SHA-256 of the bytes, present only when declared. Such a recording has `behaviour_version` `1.2`.
- **C25. QE18.** The declared text is masked wherever a declared environment value is: the whole text, and each of its lines without its line end and outer whitespace (the six characters of QL23), each from 8 bytes. The scorecard says when a part that is not empty is shorter. A value that is part of a line and is printed alone is not masked, a stated limit.

## The confinement (FR-5)

This part joins the drafts only if VKD12's date is met. The six other fixes do not depend on it.

- **C26. QH11 and QH15.** The subject's profile gains two lines directly after the line that allows writes in the home. The computation's profile does not change.

  ```
  (allow fs-info (subpath (param "HOME")))
  (allow fs-info (require-all (path-ancestors (param "HOME")) (require-not (literal (param "ROOT")))))
  ```

  QH15 says: a program may ask about the file system of its home, of everything in it, and of each directory above it but the root. That lets it resolve a path in its home. It still cannot list a directory above its home, resolve one beside it, ask about another volume or read the mount list. The trial showed all of these but the first, which the unit that adds these lines tries. The text and the guide say that a command freed this way can now be red for want of seed data.
- **C27. QO3.** A command that starts another program stays not observed. This is not new. The text and the guide now say it, because the finding's tool has two such commands.
- **C28. QR2, QR18 and QL61, the carry-forward.** The two versions of this clause:
  - **With C26:** the subject profile's digest changes, so no promotion made under 1.1 to 1.4 matches. A release is flagged until it is promoted again, and no verdict changes.
  - **Without C26:** promotions made under 1.4 carry forward at the digest `5857e1dea2fc7a3b2bd70b9cb6989675936f527bdbf068b89c30978e38422aee` of its `suite/manifest.json`, and those 1.4 accepts still do.

  C26 has joined the drafts, so they hold the first.

## Records, ids and reports

- **C29. QE2 and QL3.** Each addition enters an id only when it is declared, so a file moved to version 1.4 keeps every id.
  - `rows` keeps its form. `location` is the description that governs the check's run, without its `may_be_empty`. `may_be_empty` is `true` when that description has a reason of its own or from the object.
  - `refusal` has `preview` in place of `text`.
  - A check whose invocation gets `stdin` has one more parameter, `stdin`, the SHA-256 of the bytes. That covers authored checks. For the planted secret it stands in the command's own object.
  - `stdin` given to one step of a runbook changes the ids of its later steps, through `earlier`, as an offline argument does.
  - QL43's sentences on `rows` in an id and on crediting, QE8's `empty_satisfiable`, and the rows paragraph of `credit-and-routes.md` §1 read the description that governs the check's run (C15), not the `live` location.
  - One worked id is added for each: a preview, a standard input and a store description.
- **C30. QE24 and QL40, causes.**

  | Cause | Reason | Next action |
  |---|---|---|
  | `recorded_body_broken` | `input_missing` | A mask broke the JSON of a recorded response this check depends on. Record again with this version, or grade live. |
  | `preview_not_shown` | `precondition_unmet` | Check the declared call and preview text. A command that refuses with an error code declares `text` instead. |
  | `removal_not_shown` | `precondition_unmet` | The confirmed call was not seen to change what the read-back prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data. |

  `rows_unreadable` also names a missing text item. `flag_control_inconclusive` says "the declared text" for both kinds.
- **C31. QE12, `confined_kill`.** The next action adds: "The macOS log may name the refused operation: `log show --last 5m --predicate 'subsystem == "com.apple.sandbox.reporting"'`." It says "may", because in one trial the log held no line for eight such checks.
- **C32. QE25, what is listed.**
  - **Refusals:** each check has `kind`, `refusal` or `preview`. Previews have their own count, and are not counted as refusals.
  - **Rows:** each description used has its own entry, with its rows, its reason and whether that reason is its own or the object's. A store description no run uses is listed with C18's reason. The unproven count works by run: a command with only a `store` description is unproven for its API runs.
  - **Masks,** a new member, in a replay only: the checks C11 changed, each with the exchange and its live outcome, and the checks C12 marked, each with its next action. `null` in every other mode.
  - **Standard input,** a new member `stdin`, in an offline grade: each command that gets one, with its number of bytes and whether a part was too short to mask. The text is never shown. `null` in every other mode.
- **C33. QE1 and versions.** The string is `1.5`.

  | Format | Written | Read |
  |---|---|---|
  | subject file | `1.4`, which `pql create` writes without the optional members | `1.0` to `1.4` |
  | record | `1.5` | none |
  | baseline | `1.5` | every version 1.4 reads, and `1.5` |
  | recording set `spec_version` | `1.5` | `1.2` to `1.5` |
  | `recording_version` | `2` | `1` in a set of `1.2` to `1.4`, `2` in one of `1.5`; any other pair is unusable |
  | `behaviour_version` | `1.2` when a key holds `stdin`, otherwise as in 1.4 | `1.0` to `1.2` |
  | `report_version` | `5` | none |
  | `plan_version` | `3` | none |

  Every clause that names version 1.3 of the subject file names 1.4 as well: QS1, QS3, QS5, QS6, QS7, QS13, QL6, QL9, QL12, QL19, QL20 and QL59. QL54 and QL55 name the recording versions. Every reference to steering 1.1 becomes 1.2. A new member in an earlier file is rejected by QS1. The advice to move an older file names version 1.4.
- **C36. Case tags (QT6).** Two rows join the table of `covers`: one tag for each row of QL69's table, and one for each outcome of QL70 and each way a check depends on a response. The corpus is not complete without a case for each, or an entry that says why there is none.
- **C37. Corrections after the review of the drafts.** Five reviews read the drafts on 2026-12-26. Where this row and an earlier row differ, this row holds.
  - **QL69:** how overlapping replacements join is one ordered list; a number inside a larger replacement takes no number mask; where a plain spelling is looked for is listed; a match inside a plain spelling is replaced with it; the clash test names its texts and forms; a declared response credential part that is a string is replaced with its quotes. The span of a mask in a base64 run is the mask's own characters in every text (QL23).
  - **QL69, the length in the clash test is the form's:** C3 said "a masked value of 8 bytes or more". A mask also avoids a form of 8 bytes or more of a shorter masked value, so no mask spells out part of one. Only the choice of `j` depends on it.
  - **QL23, JSON escapes** (the owner, 2026-12-26, after the trials on the real tools). A value with a character such as `&` or a quotation mark, written in JSON with only that character escaped, matched no form, so it stayed readable in a recording and the scan before a file is kept missed it. Each text is now read as it is, with its JSON escapes resolved once, and twice, and each of these also with whitespace removed, because JSON writes a line end or an ANSI sequence inside a string as an escape. The nine forms and the JSON escape forms stay, because a match in the text as it is keeps its form in the mask and wins a tie. A match found only in a normalized text takes the plain mask. The key-leak probe reads the same texts, so a key that a tool prints this way is now a red where it was missed. That is no wrong red: a match needs every character of the value, and only their spelling differs. What a request carries (QL33, QL49) and the per-grade values (QL14) are read the same way, so one rule holds for every search for a value. The secret shapes keep their two readings: they hold only characters that a JSON writer has no need to escape, so the resolved texts would add little. The one exception is QL47's question whether a response or the seed supplied a token: it reads all the texts, because a token after an escaped line end was not recognised there, and a tool that printed the API's own text was wrongly red. Offline grades do not change: QE18 masks values the subject file itself declares.
  - **QL23:** the scan before a file is kept passes over the masks alone, never over a rewritten `Location` or the rest of a base64 run.
  - **QL55:** a set whose exchanges hold or lack `masks` against its `recording_version`, or whose `masks` break the rules of a list, is unusable. The order of each list is stated.
  - **QL56:** a canary takes a number mask only where it stands whole. One inside a longer number does not.
  - **QL70:** the exception for earlier tool calls of the same server start is the guard's alone; the mark counts those calls. The cause and the mark name the first exchange in the order the relay received the requests.
  - **QL70, the guard covers a hold too** (the owner, 2026-12-26). C11 guarded only a red. A check that holds on a body a mask broke is not observed either, unless the replayed programs are the recorded ones and it held live. R125 and AE75 say so. The plan's VR3 speaks only of a red; this row extends it.
  - **QL69, a grade without a set:** it gives no number masks, so only a set's masking can be unconfirmed for want of one. C6's sentence that both kinds of grade agree on this does not hold: a value learned late can make an earlier number a masked one, and a grade without a set has let that text go by then.
  - **QL23, spans in a base64 run:** a character shared by two masks belongs to the first, the padding after a mask to that mask, and each part of a composite form has its own span. Without this two adjacent masks would overlap, which QL55 forbids.
  - **QL56, three stated limits on number masks in replay:** a value whose spelling as a number is not plain, an all-digit value under a key form that allows letters, and a number mask sent back percent-encoded in a path. Each gives `not_recorded`. The readings table says so.
  - **QP21:** for a preview whose unconfirmed call changed a data file, only a changed read-back shows the removal (C20). Without this a preview that deletes from one file, confirmed by a call that removes another, would hold.
  - **QE18:** a declared standard input is also masked inside a JSON string, and overlapping matches are masked as one.
  - **QO3:** a check that a rule tried earlier decides, such as a leak or a changed store, can be red for a command that starts another program.
  - **QT5:** `behaviour_version` stays `1.1` where 1.4 had it so; `1.2` is exactly for a recording with a `stdin` key.
  - **Schemas and kit:** a mask's `value` starts at 1; the lists of masks agree with the texts an exchange holds; `listed.masks` is for a replay and `listed.stdin` for an offline grade; the tags of `covers` are checked against the tables that name them; the kit counts a source-label store check's credit from the `store` description.
  - **Left for the migration of the cases:** `row:QL70.live_outcome_stands` needs a set of `recording_version` `1` made by the binaries under test, which no run writes, so it gets an entry under "Not expressible as a case" with its engine test. `scripts/live-coverage.py` must read `row:` tags in such an entry. A case shows that a row of QL69's table was reached, and engine tests show that the replacement is right.
  - **Plainer wording, no rule changed** (while the cases were written): the two ways QE18 counts a part of a standard input; QS7's bytes against the schema's characters; `item` on a command's description rejects the file; QL70's "earlier" is the order the replay started the invocations, its "recorded ones" compares both digests, its mark reads the decoded bytes, and step 26 of QL42, the last override, stops no runbook, as QA7 says of QS5's.
- **C34. `credit-and-routes.md`.** The route for `destructive-guard` names the preview. Its §1 changes as C29 says. No new check, probe or dimension is added, so QE10 and QL20 keep their bounds.

- **C35. The readings table and the stated limits of `live-and-replay.md`.** These rows, and the limits on masks in replay, are changed to agree with QL45, QL69 and QL70: the value of a response credential part; the extent of a base64 run; a base64 offset match; a masking input no other row settles; a base64 match in a normalized text; what the scans read; what a computation receives; a replay request that holds a masked value; the set's 1 GiB; and steps 17, 18 and 26.

## Steering 1.2

- **S1. LS0.** The string is `1.2`. It pairs with conformance collection 1.5 only. Every reference to 1.4 becomes 1.5. The `steering` object, `steering_version`, collector revision 1 and the trial store's formats stay, so stored trials keep counting.
- **S2. LS1.** The object is read from a file of version `1.2`, `1.3` or `1.4`.
- **S3. LS41, two rows.** Dollars per million tokens:

  | Model | Input | 5-minute write | 1-hour write | Cache read | Output | Largest output | Context |
  |---|---|---|---|---|---|---|---|
  | `claude-sonnet-5-6` | `2` | `2.5` | `4` | `0.1` | `10` | `128000` | `1000000` |
  | `claude-opus-5-6` | `4` | `5` | `8` | `0.2` | `20` | `128000` | `1000000` |

  Every value of every row is read again from the provider's pages on the day of the seal, with the date recorded.

## Trace of wrong outcomes

| Rule | How it could be wrongly red | What prevents it | How it could wrongly pass | What prevents it |
|---|---|---|---|---|
| Number masks | The tool depends on the number's type, sign, size or order, or a check expects the real number | The mark, and a stated limit | The tool loses digits of a large number, and the mask is small enough to survive | Nothing in replay: a stated limit, and a live grade shows it |
| The same mask everywhere | A page number the tool sends back is not matched | C4; not matched is not observed, never red | Two spellings share a mask, so a dropped zero is missed | Only the plain spelling takes the mask |
| JSON inside plain text | A mask breaks an event stream or a prefixed body | The mark, and a stated limit | None: a body the tool cannot read does not hold by itself | — |
| Live computations | The computation reads a mask while the tool printed the number | C7 keeps the text mask, so the computation fails. A masked string is as in 1.4 | None: a failed computation never holds | `computation_failed` |
| Guard | A mask broke a body of an old recording | C11 | A real break is hidden, on that body or later in the same home | It is not observed, never held, and is listed with its live outcome; a red of the recorded programs stands |
| Earlier tool call | A server keeps a broken response, and a later call is red | Nothing: a stated limit | None | — |
| Mark | None: it changes no outcome | — | None | — |
| Text item | The tool puts its JSON in another item | It is unreadable, so not observed | Rows of another item are counted | Only the named item is read |
| Single record | A rightly empty record | Its reason | An error object, or a record with blank fields, counts as a record | A stated limit, and the guide's example |
| Store description | The store cannot answer a filter | Its own reason | An empty API answer passes on the store's reason | A reason of one description never reaches another |
| A reason on the object | None: it only takes credit away | — | A leftover reason lets an empty API answer hold | It never credits, and the listing shows that the reason is the object's |
| Preview | Opening the store rewrites its bytes | The read-back, as for a refusal | A command that never deletes prints a preview | The confirmed call must be seen to change what the read-back prints, or to remove a seeded file; a kill does not count |
| Standard input | The program never reads it | That is judged as usual | A command passes only because of the text | The ordinary run and the bad-input run get the same text |
| File-system question | A freed command fails because the seed lacks its data | The author seeds it; the text and the guide say so | A program learns more than its home | Every other question stays refused, and the census shows it |
