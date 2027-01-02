# Publishing script (U25): design and reviews

`scripts/prepare-set.py` decides whether a commit made from a private test set may be pushed here. A miss cannot be undone.

## What went wrong twice

The first two versions looked for private text by decoding every form it might take. An attack review beat each of them.

- The second review got made-up names past the script 11 times, through ordinary forms: a hyphen for a space, a second gzip member, base64 cut short, Latin-1.
- On the public conformance cases, which are clean, the script asked 8,214 questions. Nobody can answer that many with care, so the approval would have meant nothing.

Both faults have one cause. The script stayed silent about what it did not understand.

## Design note (revision 7)

**What revision 7 changes.** An attack on revision 6 brought made-up names and telephone numbers through to an approval, and nothing in the report showed them. `Kim` is valid base64 and `4155553267` is valid hex, so the list showed their decoded bytes in their place. From now on what stands in the file is what is listed. A decoding may stand beside it, and may stand for it only where the original is too long to be a name, a number or a word. The findings and decisions are under "Attack on revision 6".

**What revision 6 changes.** Revision 5 was built and measured on public cases held out as if private. Its list had 52,807 lines, and 11,373 of them needed an answer. Nobody can read that, so an approval of it would have meant nothing. Most of it was noise the script made: plain text read a second time as UTF-16, paths that differ in a case number, digests, and encoded words beside their decoded text. Revision 6 lists each piece of content once, in the reading that a person can read. Everything is still searched for names in every reading. The price is stated under "What a clean result proves".

**The rule.** Text goes out only if it is already public on `main`, or if it stands on a list that the owner has read. What the script cannot read is on that list too. Decoding helps the reader. It is no longer what keeps a name in.

**Candidate** means everything that would become public: changed files, their paths and modes, the whole commit object with author and committer, the branch name, the pull request's title and text, and the manifest.

### Layer 1: what is new (`scripts/new_text.py`)

The script takes every *unit* of the candidate and removes each one that public `main` holds as the same unit. What is left is the **new list**.

- **Words** are runs of characters between Unicode white space, quotes, brackets, commas, semicolons, backslashes and bars. A URL or an encoded string is one word.
- **Sentences** are each JSON string, key or value, and each line of other text, that holds at least one separator of any kind. A path, a branch name, a title and a commit header line are each one unit as well, whole.
- **Reading JSON.** `.json` and `.jsonl` are read by a scanner that visits every key and value, repeated keys included, with escapes decoded. Words are also taken from the raw text. Text that does not parse is read as plain lines and the file is marked `does not parse`.
- **Decoded text goes through the same rule.** What `private_forms.py` decodes from a word or a declared body is split into units and compared with `main` again, so a clean recorded body disappears and only its new words are listed, with where they came from. Compressed data is read to its last member. Bytes left over are `could not read`.
- **One listing for each piece of content.** Bytes *read as text* when they are UTF-8 with no control character but tab and line ends. Bytes that do are listed in that reading alone; a UTF-16 reading of the same bytes is searched for names and not listed. Bytes that do not, but are UTF-16 whose characters are all printable and at least half of them ASCII, are listed in that reading. All other bytes are one `could not read` line. 
- **The original stands.** A word of at most 32 characters, and a word with a `%`, is listed as it is, whatever it decodes to, and a sentence shows it as it is. If it decodes to readable text, its line adds `may also read as` and that text, whole. Only a base64 or hex word of more than 32 characters, or a declared body, whose bytes read as text is replaced: the decoded lines name it as their origin, and a sentence that holds it shows `<encoded, N characters>` in its place. If nothing new is left after decoding such a long word, it counts in one line that gives the number of such words and their files.
- **A hidden reading belongs to one value.** What is not listed is settled for one encoded value at one place, by the value itself and the whole chain of bodies it came from. A place in one body is never taken for the same place in another.
- **Only listed readings are public words.** A reading of a public file that would not be listed adds nothing to the vocabulary.
- **`could not read`** is a new word of more than 32 characters made only of an encoding's characters (base64, base32, hex, ascii85, percent) that does not decode to UTF-8 text, or any declared body that does not. Shorter ones are ordinary new words, shown as they are.
- **Numbered names.** A word of letters, `_` or `-` followed by at most 6 digits, not preceded by a backslash, folds to its name, so `e02119` is `e#`. A name on `main` is public. A new one is one line with its count and its lowest and highest member. Nothing else with digits is folded: addresses, dates, times and telephone numbers are listed.
- **Digests.** A run of exactly 64 lower-case hex digits, wherever it stands, that does not read as text. Its 32 bytes read as text when they are UTF-8 with no control character but tab and line ends, or UTF-16 of either byte order whose characters are all printable and at least half of them ASCII, the same test as above. By itself it joins one line that gives the count and the files. Inside a longer word it is shown as `<sha256>`, and the rest of the word is a unit as usual, so `<sha256>/37/se` and `<sha256>/38/se` are `<sha256>/#/se`. Its decoded bytes are not a `could not read` line of their own.
- **Paths of cases.** In a path of the candidate a number of at most 6 digits in `cases/case-<number>/` folds, with its lowest and highest shown, so each file name of a case is one line with its count. A path is never `could not read`.
- **Shown in full.** No unit is cut. A long one is wrapped. Each line names at most three files and the number of others; the whole map is in the JSON report. Characters outside printable ASCII are also shown as escapes. In the readable line every control and format character except a line end is an escape too, so the report can be read in a terminal. Findings stand first in the report, before the title, and their kinds are printed.

### Layer 2: names that must not appear

The owner's list is searched for in every unit, old and new, and in decoded text. One matcher does it; the older searches in `private_forms.py` and `private-text-scan.py` are no longer used for names.

- Both sides are reduced: NFKD, case folding, NFKD again, accents and invisible characters removed, look-alike letters mapped, letters that do not decompose mapped to their usual spelling (`ø` o, `ł` l, `đ` d, `ħ` h, `æ` ae, `œ` oe, `þ` th, `ð` d), then only letters and digits kept. An entry with `ä`, `ö` or `ü` is also searched with `ae`, `oe` or `ue`. `Zqx-Corp`, `ZQX_CORP` and `zqx corp` are one name. An entry of several words is also searched with its words reversed.
- The search runs inside each string or line, across neighbouring lines of plain text, and across neighbouring *values* in JSON. It does not run across keys and punctuation, where `"green", "expect"` would hold a surname.

| Where the entry is found | What happens |
|---|---|
| In a new unit, standing by itself (between characters that are not letters or digits, or at a change of case) | The run stops. No answer excuses it |
| In a new unit, inside a longer word, or only across neighbouring values or lines | The line is marked and needs its own answer |
| The entry is itself a public word, as `page` is | As the row above, never a stop |
| Only in units that `main` holds already | Counted in the report. It is public |

An entry of fewer than 5 letters and digits is searched only as a word by itself, with `_` and `-` as ends of a word. The report names, by number, the entries this holds for. A list that is empty or not UTF-8 is refused, and so is an entry with no letters or digits. The self-test plants every entry in each form promised here and stops if one is missed. It prints entry numbers only.

### Layer 3: what is refused (`scripts/prepare-set.py`)

- A file that is not UTF-8, that starts with a byte order mark, or that has a control character other than a line end or a tab. If a case needs one, the owner names the file and its digest in the answers, with a reason. Its bytes are also one `could not read` line, bound to their digest, and whatever can be decoded from it is still searched. The same holds for a file on public `main`: its bytes enter the vocabulary as they are. The run is not evaluated only when the bytes themselves cannot be obtained, or when a limit of the decoder is reached.
- A mode other than `100644`, a symlink, a submodule, and a path outside the set's own. Those are `docs/specs/<set>/`, and for conformance also `testdata/offline-subject/` and `cmd/pql/offline_faults_test.go` (plan, U21).
- A commit that `git fsck --strict` faults, two entries of one name, and two that differ only in case.
- A finding of `scan.sh`, of gitleaks or of the credential search. Every item gitleaks reads has a numeric name without extension and starts with a fixed plain line, because gitleaks passes over what looks like a PDF or an archive. A planted token is found in the same run, or the run counts as not evaluated.

### The approval

1. `check` writes the report: first the title, text, branch, commit message, author, committer and each reason for a dropped item, whole; then the new list; then counts and file digests. Files are mode 0600 in a 0700 folder.
2. The owner reads it. One answer names the digest of the whole list, also when it is empty. Each `could not read` line, marked line and file accepted under layer 3 needs its own answer with a reason and its digest. A digest is the SHA-256 of the canonical JSON of what the line stands for: the unit, its origin and its files.
3. `check` runs again with the answers and writes the approval. It binds what it binds now, and also the list's digest and the expected totals given on the command line.
4. `before-push` repeats the whole check. Then it makes a new repository that holds only public `main` and the approved commit, and a copy of the approved text. It prints the push from there, with hooks and system and user configuration off and the GitHub CLI as the only credential helper, and the command that opens the pull request from the copy. It refuses `main` and any branch the remote has. It never pushes.

### What a clean result proves, and what it does not

It proves that every unit was public already, or was listed and accepted, and that no listed name stands in a new unit in a promised form. It does not prove that:

- a sentence made of public words is harmless. It is shown; judging it is the owner's part;
- a list of single public words, each in its own JSON value, is harmless. Only a listed name is found there;
- a number of at most 6 digits after a public name means nothing;
- a value of 64 hex digits is a digest. It could be 32 bytes of anything, or sixteen characters of a script other than Latin in UTF-16. The list says how many there are and where;
- bytes that read as text in one way mean nothing in another. Only a listed name is found there;
- a listed name is found in a form that is not named here: with a middle initial, as `first:… last:…`, across the columns of a hex dump, as octal or decimal bytes, in base32 or ascii85, or `Jürgen` when the list has `Juergen`. Such text is on the list;
- nobody hid something on purpose, in an order or in numbers. The author of the candidate is trusted not to.

### Could not evaluate

A list, a file, `main` or a scanner that cannot be read is exit 2, never a pass. That includes a case file whose rules cannot be read. Exit 1 is a finding or a missing answer. Nothing shortens the list. Its length is measured on public cases, mistakes and recordings held out as if private, and reported with the build. The goal is under 5,000 lines and under 100 answers for the held-out set of 750 cases; if it is missed, the build says what fills the list and folds nothing more. The first build of revision 6 came to 2,968 lines and 273 answers. About 155 of those were digests whose bytes happened to be printable as UTF-16, which the digest rule now settles. The rest are long names of tests, filler text, and input that is broken on purpose.

### Controls

Each attack of the second review and each exact input of the design review becomes a test through the real command. Each ends in a refusal or in a line that shows the text. The clean inputs of both reviews pass. Others: an unlisted name in clear and in base64 is on the list; with layer 2 off, a listed name of public words is missed, which shows that layer is needed; an answer stops covering when one byte changes; a push hook and a rewritten URL in the source repository do not change the printed command.

### What is removed

The `doubtful` questions, grouped answers, guessing at UTF-16 in short fragments, refusing a guess that only looks like an archive, and the manifest's own totals. Rules are read from the case files. Each form in `private_forms.py` stays, and no others are added.

## Attack on revision 6: disposition

Reviewed at 46d190fe by a security reviewer that did not write it, with made-up data, through the real command. Its verdict was not to let the script near private content. I ran the cause of the first finding again, and it held.

| Finding | Decision |
|---|---|
| Critical. Short names and numbers that are valid base64 or hex were replaced by their decoded bytes, or only counted. About 1 in 10 telephone numbers of 10 digits | Fixed by "The original stands" |
| High. A body that could not be decoded hid a readable body at the same place in another document | Fixed by "A hidden reading belongs to one value" |
| Medium. `Søren` and `Soren` were two names to the search | Letters mapped, and planted in the self-test |
| Medium. The readable report held live terminal control sequences | Escaped |
| Low. Findings stood only in the JSON report | They stand first |
| Low. Case numbers of any length folded in paths | At most 6 digits, with lowest and highest |
| Low. Hidden readings of public files made public words | They add nothing |
| Info. Forms in which a listed name is not recognised | Stated as limits. The text is on the list |

The approval, the copy and the printed push held: a change to anything bound was refused, and the push made one branch and nothing else.

## Attack review of the second version: disposition

Reviewed at 9392ff1e by a security reviewer that did not write it. I ran C1, C2, C5, C6, H2 and H6 again, and all six held. C4's outcome depends on the bytes; my sample was found.

| Finding | Decision |
|---|---|
| C1, M6, M7: spelling, look-alikes, split names | Accepted: layer 2 |
| C2 to C6, H2, H4: forms that are not decoded | Accepted, and not by more decoding: an unread form is new text, so it is listed or refused |
| H1: gitleaks skips by first bytes | Accepted: fixed first line |
| H3: an answer covers bytes never seen | Accepted: answers name digests |
| H5: hooks and rewritten URLs | Accepted: push from a new repository |
| H6, M1: clean content refused or questioned | Accepted: the questions are gone |
| M2 to M5 and the Low findings on modes and duplicate entries | Accepted |
| Base32, ascii85, rot13 | Shown on the list as new words |

## Design review of revision 4: disposition

By a different model (Gemini, through `agy`), 2027-01-01. Verdict: build after changes. It measured its findings on the public files of this tree.

| # | Finding | Decision |
|---|---|---|
| 1 | Long words were cut at 200 characters (Blocker) | Accepted. Nothing is cut, and decoded text goes through layer 1 |
| 2 | Later members of compressed data are dropped (Blocker) | Accepted. The attack review found the same |
| 3 | Folding digits hides addresses, dates and telephone numbers (Blocker) | Accepted. Only short numbers at the end of a name fold |
| 4 | Words parted by commas or tabs make no sentence (Blocker) | Accepted. Any separator counts. Separate JSON values stay a stated limit |
| 5 | The name search would stop clean sets for ordinary surnames (Blocker) | Accepted, with four outcomes in place of a stop for all |
| 6 | The order of reducing text misses accents (Major) | Accepted |
| 7 | 64 hex digits can be a key (Major) | Accepted. They fold only where a digest belongs |
| 8 | Byte order marks, `.jsonl`, repeated keys, and unreadable files passed over (Major) | Accepted |
| 9 | `could not read` was not defined (Major) | Accepted |
| 10 | Paths that U21 needs were refused, and the list's length was measured on cases only (Major) | Accepted. The build measures mistakes and recordings too |
| 11 | Totals, pull request text and credentials were not tied down (Major) | Accepted |
| 12 to 15 | Gitleaks control, case collisions, digests, self-test (Minor) | Accepted |
