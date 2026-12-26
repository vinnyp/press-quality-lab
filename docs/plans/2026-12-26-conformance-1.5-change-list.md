# Conformance collection 1.5: the change list (draft)

**Status:** draft, revision 1, 2026-12-25. This becomes the closed list of changes in `docs/specs/conformance-collection-1.5/` and `docs/specs/steering-collection-1.2/`. Each starts as a full copy of its sealed predecessor, and these are the only changes it makes. VR, VAE and KTD ids are those of `docs/plans/2026-12-25-2223-feat-conformance-collection-1-5-plan.md`. The specification text does not use them.

## What the trials showed

Three facts were tried on macOS 27.2 (26B123) before any text was written. Every run was offline. No model and no live API was called.

### The file-system question (FR-5)

The tool behind FR-5 was graded with the 1.4 engine and with a scratch build whose subject profile has the two new lines. Its file declares 11 commands, and each grade made the same 50 checks.

| Measure | 1.4 profile | With the two lines |
|---|---|---|
| Commands the confinement killed | 8 | 2 |
| Checks not observed, `confined_kill` | 33 | 8 |

- Three grades with the two lines gave the same outcome for every check.
- Of the six freed commands, one is now measured. The other five run to their end and fail, because the seed lacks the file each one imports.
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
