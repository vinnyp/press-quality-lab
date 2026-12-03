# Synthetic live subject

Build with `go build -o <output> ./testdata/live-subject`. This program is
separate from the sealed offline subject and is never built by formtest.Build.

Set LIVE_SUBJECT_BASE_URL to a loopback API base URL, including its base path,
and LIVE_SUBJECT_API_KEY to the synthetic API key. The key travels as a bare
X-API-Key header. Requests use the widgets resource of the fake API fixture.
Redirects are refused. No command prints or persists the key.

Commands:

- list reads all pages through the end marker and prints records, end and source.
- get <id> reads one escaped record identifier.
- create [--grade=V] posts once, passing grade as a query parameter.
- search --query=V or search -- V matches name substrings in the store (case sensitive).
- count prints the number of stored records.
- sync reads all pages, then saves the result with mode 0600.
- list --local reads only the saved result and labels its source store.

The store is live-subject/store.json under XDG_DATA_HOME, or under
HOME/.local/share when XDG_DATA_HOME is unset. Remote lists label their source
remote. Errors exit nonzero without a success document.

mcp accepts --mcp-revision legacy|current|both (default both). Input and output
are newline-delimited JSON-RPC on stdio. Current requests put protocolVersion
2026-07-28 and a capabilities object in params._meta on every request. Legacy
clients initialize with 2025-11-25 or 2025-06-18, then send
notifications/initialized. Tool enumeration has two pages; cursor 2 requests
the final page. Tools list_items, get_item, search_items and create_item use the same API
operations as the CLI; search filters the complete list. Invalid arguments and
API failures produce tool results with isError true. create_item accepts an optional
grade string. list_items accepts positive integer max_items and max_bytes budgets;
max_items is sent upstream as limit. A budget fetches only the first page and
reports truncated true when cut short. max_bytes bounds the encoded result data;
a budget too small for the empty result returns an error. Without a budget,
list_items reads every page and omits truncated.

Tagged netform files assign hooks.request, hooks.list or hooks.run in init to
replace one behavior. Nil hooks retain the default. Build exactly one tag
netform_<name>, or no tag for known_good. internal/formtest.BuildLive checks
the selected Go source digest against subjects/live-forms.json in collection
1.2 before building. The manifest uses sorted [filename, "file", SHA-256]
entries encoded as compact JSON, then hashes that JSON, as the offline helper
does. It includes every Go file selected by the tag set.

Forms cover response fields and requests, CLI error exits, provenance, key
leaks, store writes, hangs, foreign and derived credentials, and green read
variants. Tests assert subject behavior; the corpus assigns grading outcomes.
The real_home form uses the account database home rather than HOME, with
LIVE_SUBJECT_ACCOUNT_HOME as an explicit test substitute. Always set that
substitute to a temporary directory when testing this form. Shape tokens are
constructed from seeds at runtime.

Integration tests live in internal/livesubjecttest because the gate's ./...
package patterns exclude testdata. The tests build and drive this executable
against the loopback fake API.
