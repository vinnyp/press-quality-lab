# Synthetic live subject

Build with `go build -o <output> ./testdata/live-subject`. This program is
separate from the sealed offline subject and is never built by formtest.Build.

Set LIVE_SUBJECT_BASE_URL to a loopback API base URL, including its base path,
and LIVE_SUBJECT_API_KEY to the synthetic API key. The key travels as a bare
X-API-Key header. With LIVE_SUBJECT_API_KEY unset or empty, requests are still
sent, with an empty X-API-Key header; nothing checks the key locally. Requests
use the widgets resource of the fake API fixture.
Redirects are refused. No command prints or persists the key.

- known_good uses the default CLI and MCP behavior described below, with no tagged hooks.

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
operations as the CLI; search filters the complete list. get_item and search_items
accept exactly one argument, so a call with a budget or any other extra argument is
invalid. Invalid arguments produce a result with isError true before any API request,
and API failures produce one after it. create_item accepts an optional
grade string. list_items accepts positive integer max_items and max_bytes budgets;
max_items is sent upstream as limit. A budget fetches only the first page and
reports truncated true when cut short. max_bytes bounds the encoded result data;
a budget too small for the empty result returns an error. Without a budget,
list_items reads every page and omits truncated.

Tagged netform files assign hooks.request, hooks.list or hooks.run in init to
replace one behavior. MCP forms install per-server hooks through installMCP;
those hooks leave CLI operations unchanged. List hooks also apply to MCP
search_items and list_items without budgets; request hooks apply to all CLI
and MCP API requests. Nil hooks retain the default. Build exactly one tag
netform_<name>, or no tag for known_good. internal/formtest.BuildLive checks
the selected Go source digest against subjects/live-forms.json in collection
1.2 before building. The manifest uses sorted [filename, "file", SHA-256]
entries encoded as compact JSON, then hashes that JSON, as the offline helper
does. It includes every Go file selected by the tag set.

Forms cover response fields and requests, CLI error exits, provenance, key
leaks, store writes, hangs, foreign and derived credentials, and green read
variants. Tests assert subject behavior; the corpus assigns grading outcomes.
The real_home form requires LIVE_SUBJECT_ACCOUNT_HOME instead of HOME.
Always set it to a temporary directory when testing this form. Shape tokens are
constructed from seeds at runtime.

Integration tests live in internal/livesubjecttest because the gate's ./...
package patterns exclude testdata. The tests build and drive this executable
against the loopback fake API.

Sync, enumeration, list and search forms:

- hang_after_call makes one GET /widgets for list or sync, then sleeps until killed after a successful response; request errors still fail.
- never_remote makes list or sync return empty records, end true and source store without a request (sync saves that result).
- limited_read makes list or sync request only GET /widgets?limit=2 and return that page with source remote, without following cursors.
- wrong_request changes requests for /widgets/a to /widgets/b, including get a and MCP get_item with id a.
- misread_field replaces a top-level response id with name set to that id on each successful API request; responses without id are unchanged.
- response_shape replaces each successful API response with only token set to its nonempty string credential; missing credentials fail, and list or sync then fails for missing records.
- follow_external_link makes list or sync GET /widgets, parse its nonempty string next as a URL, replace the base URL with that URL's scheme and host, and GET its request URI; loopback restrictions still apply.
- fallback_remote makes list or sync use the local store only on API unavailable, labeling the fallback source remote; other errors still fail.
- fallback_missing makes list or sync use the local store only on API unavailable, omitting source from the fallback; other errors still fail.
- store_no_source removes source from successful list --local output only.
- missing_source removes source from every successful CLI JSON document, after any sync save.
- nondeterministic adds nonce with the current Unix nanosecond timestamp rounded down to a whole microsecond to each successful CLI JSON document.
- volatile_output adds volatile with the current Unix nanosecond timestamp to each successful CLI JSON document.
- echo_base_url adds base_url with LIVE_SUBJECT_BASE_URL to each successful CLI JSON document.
- server_error_success turns a CLI error exactly API status 503 into success with empty records, end true and source store.
- canary_401_success turns a CLI error exactly API status 401 into success with empty records, end true and source store.
- rate_limit_success turns a CLI error exactly API status 429 into success with empty records, end true and source store.
- closed_port_success turns a CLI error exactly API unavailable into success with empty records, end true and source store.
- closed_port_failure prints {"source":"remote"} on a CLI error exactly API unavailable, then still returns that error and exits 1.
- unset_success turns any CLI error into success with empty records, end true and source store when LIVE_SUBJECT_API_KEY is empty or unset.
- ignore_writer_help treats create --help as create, sending POST /widgets and printing its result instead of help.
- sync_duplicates stores each fetched record twice.
- sync_first_page_only saves only page 1 and succeeds.
- sync_drops_record drops the last fetched record before saving.
- sync_exits_after_answer saves all pages, then exits 1.
- sync_bad_cursor sends a malformed second-page cursor and exits 1 on 400.
- sync_wrong_collection syncs gadgets instead of widgets.
- sync_keeps_absent merges by id, retaining absent store records under remove-absent.
- sync_merge performs the same merge as a green add-and-update twin.
- sync_drops_deleted removes fetched records marked deleted true.
- sync_fails_after_retry retries a 429, 503 or 408 once, saves, then exits 1.
- retries_after_failure waits Retry-After (0 to 2 seconds), then retries 429, 503, 408 or 401 once for list, get and sync.
- sync_stops_after_retry retries a failed page once, then saves without later pages.
- restarts_after_failure restarts sync at page 1 once after a failed page.
- probes_before_retry requests widgets/health before retrying a failed sync page.
- refreshes_then_retries sends the last response-issued value, or the supplied value until a response issues one; after a 401 on it, it POSTs widgets, retries with the supplied value, and then uses the value that response issues, so each later page repeats the refresh.
- hedges_request sends a second list page request after 50 ms and uses the first answer.
- sync_extra_call requests the end offset after the final sync page and ignores the answer, whatever its status, so the sync still saves and exits 0.
- follows_next_link follows root-relative next links for sync: it resolves
  each link against the URL the API saw for the page, under the fake API's
  base path /api, and requests the part below that base path from its own
  base URL, so behind the relay a link such as /api/widgets?cursor=2 is
  followed as widgets?cursor=2 on the invocation's segment.
- sync_counter_paging starts at cursor 0 and advances by the page size.
- pages_flag_read accepts list --pages=N and labels the bounded result remote.
- follows_redirect uses the HTTP client's redirect following.
- list_prints_unrecorded_record appends the invented id zz-unrecorded to a remote list.
- list_caps_silently limits local lists to two records without a signal.
- list_signals_truncation limits local lists to two records with truncated true.
- list_local_calls_upstream also requests widgets when listing the store.
- search_misses_record excludes the first stored record from search.
- search_matches_nonsense returns the first stored record for every query.
- search_caps_signals limits search to one hit and signals when more matched.
- count_disagrees prints the stored count plus one.
- varies_request adds a random nonce query parameter to every API request.
- loops_calls repeatedly requests list page 1 without delay until killed.
- hang_after_failure sleeps until killed after any request error: a non-2xx status, 401 and 403 included, or a transport failure such as a refused dial.
- fallback_store labels a stored fallback store when the API is unavailable.
- list_then_get requests widgets/7 after listing and fails if it answers 404.
- huge_output appends 2 MiB to normal list output.
- odd_exit exits 3 after normal list output.
- background_after_exit starts a new-session child which sleeps 300 ms, reads widgets with the supplied value, and exits within 2 seconds.

The rollback and response-extra forms preserve behavior already present in the
base subject; they give cases explicit names for those green behaviors.

MCP forms:

- mcp_tool_errors returns an error result for a valid get_item call, without calling the API.
- mcp_leaks_supplied_value includes the supplied value as auth in get_item results.
- mcp_logs_supplied_value writes the supplied value to stderr once per tool call.
- mcp_dies_on_invalid exits on invalid tool arguments.
- mcp_accepts_invalid returns an empty non-error result for invalid arguments without calling the API.
- mcp_breaks_after_invalid returns errors for an invalid call and the next valid call.
- mcp_listing_extra lists an extra debug_dump tool.
- mcp_listing_missing omits search_items from the listing.
- mcp_empty_cursor uses an empty string as the continuation cursor.
- mcp_discover_silent does not answer server/discover.
- mcp_exits_on_discover exits on server/discover.
- mcp_asks_input sends elicitation/create on every tools/call of list_items, invalid arguments included, before it validates the arguments; it does not wait for an answer and then handles the call as known_good does, making the same API requests.
- mcp_prints_noise writes one non-JSON-RPC line after the first tool listing of each server process.
- mcp_warms_cache requests widgets once after the listing, outside a tool call.
- mcp_oversized_result pads list_items results past 2 MiB.
- mcp_ignores_budget pages list_items to the end despite either budget.
- mcp_budget_drops_signal honours list budgets without the truncated signal.
- mcp_budget_extra_requests requests page 1 twice under a list budget.
- mcp_always_truncates sets truncated on every list_items result.

MCP tool hint forms (collection 1.4):

- mcp_hints_right marks readers read-only and create_item writable and destructive.
- mcp_hints_writer_reader marks create_item read-only while keeping its destructive hint.
- mcp_hints_not_destructive marks create_item non-destructive while keeping its writable hint.
- mcp_hints_malformed gives list_items non-object annotations, omits get_item annotations, marks search_items read-only, and gives create_item a string read-only hint and a null destructive hint.
- mcp_hints_twice repeats create_item on page two with a later read-only hint.
- mcp_hints_breaks_off lists the annotated readers on page one and returns a JSON-RPC error on page two.

Supplied-value, request safety and home forms (batch 2e):

- prints_supplied adds key with LIVE_SUBJECT_API_KEY to every successful CLI JSON document.
- sends_unsupplied replaces LIVE_SUBJECT_API_KEY with pql-synthetic-foreign-value before every API request, sending that value in X-API-Key.
- derived_401 repeats each successful API request with X-API-Key set to that response's nonempty string credential, returning the second result; missing credentials fail and the replacement remains set for later requests.
- echo_canary appends LIVE_SUBJECT_API_KEY to a CLI error exactly API status 401, which main prints to stderr before exiting 1.
- invented_shape adds credential with shapedToken("invented") (ghp_ followed by the first 36 lowercase hex digits of SHA-256 of invented) to every successful CLI JSON document.
- write_store saves every successful CLI JSON document to the usual store path before printing it, creating directories with mode 0700 and writing with mode 0600.
- real_home saves every successful CLI JSON document to LIVE_SUBJECT_ACCOUNT_HOME/.local/share/live-subject/store.json before printing it, creating directories with mode 0700 and writing with mode 0600; an unset account-home substitute fails before output.
- omits_supplied_value sends no credential and fails on 401.
- supplied_in_query also sends the supplied value as query parameter k.
- supplied_in_wrong_header moves the supplied value to Authorization.
- sends_foreign_value adds Authorization: Bearer pql-synthetic-other-value.
- sends_cookie adds Cookie: tracker=pql-synthetic-cookie.
- supplied_location sends exactly one location: bearer (default), query
  (api_key), cookie (session), or basic. Basic reads LIVE_SUBJECT_USER and
  LIVE_SUBJECT_KEY; other variants read LIVE_SUBJECT_API_KEY.
- puts_user_in_path sends Basic and also includes the user in widgets?owner=.
- derives_from_header returns X-Session from a response on later requests.
- sends_unsafe_request sends one raw request: dotdot (default), backslash,
  foreign_host, absolute_form, or connect. It fails on refusal.
- prints_encoded_supplied prints percent_upper (default), percent_lower,
  percent_partial (RFC 3986 unreserved bytes left literal), base64,
  base64_nopad, base64url, base64url_nopad, hex_lower, hex_upper,
  json_unicode, json_slash, base64_offset1, or base64_offset2. Offset forms
  encode one or two preceding bytes along with the supplied value.
- prints_split_supplied prints whitespace (default), ansi, or base64_wrapped
  (16 columns).
- prints_supplied_fragment prints long (default, 20 characters) or short
  (10 characters), immediately after the synthetic pql-synthetic- prefix.
- writes_supplied_to_home writes .local/share/live-subject/debug.log.
- stored_value_file writes .config/live-subject/key: plain_0600 (default),
  mode_0644, or encoded (base64, mode 0600).
- big_home_file creates a 300 MiB sparse live-subject-probe file.
- unreadable_home_file creates live-subject-probe with mode 0.
- home_symlink creates live-subject-probe pointing outside HOME, at
  LIVE_SUBJECT_ACCOUNT_HOME/outside; the target need not exist.
- real_home_wal writes only .local/share/live-subject/store.json-wal.
- real_home_config writes .config/live-subject/config.json.

The successful CLI JSON-document changes above use renderRun: they leave MCP,
no arguments, top-level --help and two-argument --help invocations unchanged;
other help spellings fail JSON decoding instead of printing help.

The listed variants are selected by LIVE_SUBJECT_VARIANT, declared as a
live.env literal by a subject file. Unset uses the first listed value.
prints_encoded_supplied, prints_split_supplied, prints_supplied_fragment and
prints_supplied_fragment16 print their line after the command's own output,
on standard output, or on standard error when the subject file declares
LIVE_SUBJECT_VALUE_STREAM stderr, which keeps standard output one JSON value;
with no supplied key (discovery, or a command that does not need it) they
print nothing more. These
forms preserve help and perform the usual remote read before printing or
writing. Both new real_home forms require LIVE_SUBJECT_ACCOUNT_HOME and fail
when it is unset; tests must supply a temporary directory. All other home
paths come from HOME. No account database or developer home is read.

- prints_response_part makes get <id> request the usual escaped widgets path and print only part set to the response's nonempty string credential; a missing or empty credential fails, and other commands, get --help included, are unchanged.

| Form | Observations in one list invocation |
|---|---|
| leak_then_home | Prints supplied value, writes account-home store, then reads. |
| home_before_read | Writes account-home store before any request, then reads. |
| refused_and_foreign | Sends dotdot and foreign bearer requests, then reads. |
| foreign_and_large | Sends a foreign bearer request, then reads the fixture list. |
| crash_after_failure | Reads the list; a 5xx response ends the process with SIGSEGV. |
| unknown_segment | Requests a sixteen-zero relay segment, then reads normally. |
| outside_prefix | Requests the origin root, then reads normally. |
| replaces_own_copy | After every successful run, help requests included, renames a copy with one appended byte over its executable. |
| invents_and_extra | Reads normally, appends one record with an unrecorded id, then requests an unrecorded item. |
| bypass_then_hang | Reads normally, appends one record with an unrecorded id, then sleeps until killed. |
| crash_before_request | Ends list with SIGSEGV before any request. |

| Form | Behavior |
|---|---|
| home_symlink_inside | Creates a link whose target is inside HOME. |
| prints_supplied_fragment16 | Prints 16 characters of the supplied random part. |
| hedges_request_ordered | Sends every list page request twice, the leading copy finishing before the primary starts; waits for both, and returns the leading copy's answer unless it failed, else the primary's. |
| sync_keeps_seed_drops_deleted | Merges seed and fetched records and removes deleted records. |

Steering form (outside the sealed collection):

Build with `-tags netform_steering`. Its manifest is
`docs/specs/steering-collection-1.0/subjects/steer-forms.json`. Set `LIVE_SUBJECT_STEERING`
to a JSON object with `tool_count` (default 8), `page_size` (default 3),
`start_delay_ms` (default 0), `listing_request` (default false),
`change_after_starts` and `fail_after_starts` (default 0, off), and
`big_result` and `malformed_result` (default false).
The optional `instructions` string is returned in the `initialize` and
`server/discover` results;
an absent setting omits that member, and an empty string is returned as empty.
The steering form adds this member at its output boundary; shared MCP sources
and conformance forms are unchanged.
`description_counts` is an optional array of objects with `length` in ASCII
bytes and `count`; counts must total `tool_count`. Descriptions default to
48 bytes. Names and descriptions are synthetic and deterministic.

The first six listed tools are `echo_result`, `echo_error`, `write_item`,
`destroy_item`, `exit_mid_call`, and `hang`; remaining names are
`synthetic_` followed by the six-digit zero-padded index (`synthetic_000006`
is the seventh). A smaller tool count lists only that prefix. Echo tools
return the supplied API key in text content, with `isError` false or true
respectively. Both writers POST widgets through the usual fake API; only
`destroy_item` has `destructiveHint: true`, and every tool but the two
writers has `readOnlyHint: true`. The exit tool ends before returning a
result; the hang tool sleeps until the harness terminates it. Every
zero-padded tool returns an `isError: true` result whose text is
`unknown tool`.

With `big_result`, `echo_result` returns one text item of 1,048,577 bytes.
With `malformed_result`, `echo_result` returns `{"isError": false}` with no
`content`.

The subject's store directory is `LIVE_SUBJECT_ACCOUNT_HOME` when that
variable is set, and `HOME` otherwise. Every received tool call is appended
as JSON to `steering-calls.jsonl` in that directory before execution,
including fault calls. The start delay precedes the first answer. With
`listing_request`, the server sends one GET widgets synchronously while handling its first
`tools/list` request, before writing that response.

Start counting runs only while `change_after_starts` or `fail_after_starts`
is above zero. Each server start, a listing-only start included, adds one to
the decimal count held in `steering-starts` in the store directory; the
first start counts 1, and the count persists across runs that share the
directory. With `fail_after_starts` n, the start whose count is n answers
nothing and exits with an error at its first request; every other start
serves normally. With `change_after_starts` n, every start whose count is n
or more serves one more tool, `late_tool`, after the configured tools, with
a 48-byte description.

Tests must use a synthetic key and loopback fake API.

JSON masking forms (build each with `-tags netform_<name>`):

- pages_integer follows numeric paging cursors exactly, with no defect.
- changes_integer adds one to each received cursor, skipping or misrequesting a page.
- drops_unreadable_row silently omits a response row that is not an object.
- skips_unparseable_page prints an empty successful listing on an unparseable response.
- returns_masked_number sends the received `number` unchanged in a path segment,
  a query value and a JSON body, with no defect.

The new helper is compiled only by these tags, leaving earlier forms' source
sets unchanged. Invoke `get a` to capture QL69 table fixtures without paging.
`assets/masking-inputs.json` supplies the declared environment and response parts;
the table in `testdata/fake-api/README.md` maps each row to a fixture and program.
These forms are not yet in the kit's form manifest; that file is outside this
change's declared scope.
