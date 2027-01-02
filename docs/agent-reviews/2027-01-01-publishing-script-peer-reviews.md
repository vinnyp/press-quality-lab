# Publishing script (U25): design and reviews

`scripts/prepare-set.py` decides whether a commit made from a private test set may be pushed here. A miss cannot be undone.

## What went wrong twice

The first two versions looked for private text by decoding every form it might take. An attack review beat each of them.

- The second review got made-up names past the script 11 times, through ordinary forms: a hyphen for a space, a second gzip member, base64 cut short, Latin-1.
- On the public conformance cases, which are clean, the script asked 8,214 questions. Nobody can answer that many with care, so the approval would have meant nothing.

Both faults have one cause. The script stayed silent about what it did not understand.

## Design note (revision 4)

**The rule.** Text goes out only if it is already public on `main`, or if it stands on a short list that the owner has read. What the script cannot read is on that list too. Decoding helps the reader. It is no longer what keeps a name in.

### Layer 1: what is new

The script collects every *unit* of the candidate and removes each one that public `main` already holds. What is left is the **new list**.

- **Candidate** means every byte that would become public: changed files, their paths and modes, the whole commit object with author and committer, the branch name, the pull request's title and text, and the manifest.
- **Units.** (a) *Words*: runs of bytes between white space, quotes, brackets, commas, semicolons, backslashes and bars. A host, a path and an encoded string are each one word. Taken from the raw bytes, and again from JSON strings after decoding. (b) *Sentences*: each JSON string, and each line of other text, that holds a space.
- **Numbered families.** Each run of digits becomes `#`, so `e02119` is `e#`. A family is public if `main` holds it. Otherwise it is one line, with a count and its first and last member. A run of digits longer than 9 is not folded.
- **Digests.** A word of exactly 64 lower-case hex digits, with or without `sha256-` or `sha256:`, is one line with a count, if none of them decodes to 6 printable characters in a row. Any that does is listed by itself.
- **Nothing else is folded.** A long or encoded word is shown in full up to 200 characters with its length, and with what it decodes to when the existing decoder can read it. If it cannot, the line says `could not read`.
- Each line gives the files it is in. Characters outside printable ASCII are shown as escapes beside the text, so a look-alike letter shows.

Measured on public cases held out as if they were private: 37 lines for 300 judge cases, 8 for 300 conformance cases, 178 for 151 steering cases.

### Layer 2: names that must not appear

The owner's list of names and hosts is searched for in everything above, old and new text alike. Ordinary words can make a private name, and layer 1 would not show words that are public one by one.

- Both sides are reduced the same way: compatibility form, accents and invisible characters removed, look-alike letters mapped, lower case, and then only letters and digits kept. `Zqx-Corp`, `ZQX_CORP` and `zqx corp` are one name.
- The search runs over the whole of each item, so a name split over lines or fields is found. An entry of fewer than 5 letters and digits must stand as a word by itself, and the report says so.
- It also runs over every decoded form, and `private-text-scan.py`'s own search runs as a second, separate one.
- A list that is not UTF-8, or that is empty, is refused. So is an entry with no letters or digits.
- The self-test plants **every** entry, in each supported form, and refuses to go on if one is missed. It prints entry numbers only.

A hit stops the run. No answer can excuse one.

### Layer 3: what is refused

- A file that is not UTF-8, or that has a control character other than a line end or a tab. If a case needs one, the owner names that file and its digest in the answers, with a reason.
- A mode other than `100644`, a symlink, a submodule, a path outside the set's own folder, and a tree with two entries of one name.
- `scan.sh` or gitleaks finding anything. Each item given to gitleaks starts with a fixed line of plain text, because gitleaks skips a file that looks like a PDF or an archive.

### The approval

1. `check` writes the report: the new list, the counts, the files with their digests, and the author and committer as they will appear. Files are mode 0600 in a 0700 folder.
2. The owner reads the new list. An answer names the digest of the whole list, so it cannot cover a line added later. A `could not read` line, or a file accepted under layer 3, needs its own answer with a reason and that item's digest.
3. `check` runs again with the answers and writes the approval, bound to everything it is bound to now.
4. `before-push` repeats the whole check and makes a new repository that holds only public `main` and the approved commit. It prints the push from there, with hooks, other configuration and URL rewriting off, and the command that opens the pull request from the approved text. It refuses `main` and any branch the remote already has. It never pushes.

### What a clean result proves, and what it does not

It proves that every unit was either public already, or read and accepted by the owner, and that no listed name appears in a supported form. It does not prove that a sentence made of public words is harmless: a new sentence is shown, and judging it is the owner's part. It cannot see a secret hidden on purpose, in the order of cases or in numbers. The author of the candidate is trusted not to do that.

If public `main` holds no cases, the vocabulary is small and the list gets long. That is the safe direction.

### Could not evaluate

A list, a file, `main` or a scanner that cannot be read is exit 2, never a pass. Exit 1 is a finding or a missing answer. There is no cap that shortens the list: over 2,000 lines the script stops and says the set must be split or the folding looked at.

### Controls

Each of the second review's attacks becomes a test, run through the real command: C1 to C6 and H1 to H5 end in a refusal or in a line that shows the text, and H6's clean files pass. Others: an unlisted name in clear and in base64 appears on the list; a clean set gives an empty list; a name of public words is caught by layer 2 and, with that layer off, is missed, which shows the layer is needed; a list answer stops covering when one byte changes; a source repository with a push hook and a rewritten URL has no effect on the printed command.

### What is removed

The `doubtful` questions, grouped answers, the guessing of UTF-16, and the manifest's own totals. The expected totals are given on the command line, and rules are read from the case files. Each supported form in `private_forms.py` stays. No further forms are added.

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
