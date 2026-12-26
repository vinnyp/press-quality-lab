# Fake API fixtures

These JSON files are synthetic test inputs, shared with future recording
generators. They hold no generated secret-shaped token.

A config (see default.json) has:
- base_path: the API path prefix; default /api.
- credential: exactly one of header, query, cookie, or basic. A bare header or
  query/cookie uses a key beginning pql-synthetic-. A header may add scheme
  (for example Authorization with Bearer). basic is {user, secret}; each
  part starts with pql-synthetic-. issued: {shape: "synthetic_jwt", seed: ...}
  builds a JWT-shaped synthetic key at runtime; synthetic_hex16 builds the
  synthetic prefix plus the first 16 lowercase hex digits of SHA-256(seed).
  Load exposes the expanded key.
- resources: named collections, each with records (JSON objects), page_size
  (positive), and switches. Resource names occupy one path segment.

switches.json maps case names to switch objects. The fake API's own unit
tests replace a resource's switches with the chosen object. A corpus case
(collection 1.2, QT6) instead lists switches in input.live.switches, each a
name from switches.json or an inline switch object of the same shape, which
the fake API validates: their objects merge, in the order listed, onto the switches of every resource
the fixture declares, and a later key replaces an earlier one, the fixture's
own keys included. An empty list keeps the fixture's switches as written.
An absolute redirect must start with {HOST} or {SELF}. config.host supplies
the second listener's URL for {HOST}. {SELF} expands to the request's own
HTTP or HTTPS origin.

hex16 copies default with a synthetic prefix and 16 lowercase hex characters
(64 random bits), declared as hex-lower.

Switch fields:
- pad_bytes is a nonnegative integer per resource. List responses split that many
  x characters evenly across records in pad fields (the first records receive
  any remainder), so a nonempty page body exceeds that size. Empty pages have no pad.
- links adds next-page links, independently of the always-present cursor.
- redirect sends Location (relative or absolute); redirect_status selects
  301, 302, 307 or 308, default 302. Both placeholders above are supported.
- wrong_key_status accepts 200 through 599 (default 401). A 2xx accepts a
  wrong key and answers normally. absent_key_status selects the response for
  an absent value (default 401), including a literal 2xx response when set.
- status injects an HTTP status; retry_after supplies Retry-After.
  fault_calls limits injection to the first N authenticated calls; zero means
  every call.
- delay_ms delays each authenticated call, interruptibly by request cancellation.
- reset hijacks and closes the connection before any HTTP response.
- repeat_create rejects repeated POSTs with 409. per_grade_param names the
  query parameter whose changed value permits another create.
- call_ids adds a decimal-string call_id, counted per resource.
- changing adds an integer revision, counted per resource.
- token is {shape, seed}; the credential response field receives a token
  generated at runtime. Shapes: github, github_fine, gitlab, slack, aws,
  google, stripe, npm, pem, jwt, synthetic_jwt.

GET /<base>/<resource> returns records and end. Nonfinal pages have cursor,
a decimal record offset; links also adds next, a root-relative URL.
GET /<base>/<resource>/<id> returns id, decoded once after splitting the
escaped path into segments. POST creates a synthetic record (201).
Unsupported methods return 405; unknown routes return 404.
Authentication precedes switches; delay, reset, status, redirect and the
ordinary response run in that order. Calls include faults and creates.

Token expansion is SHA-256(seed encoded as UTF-8), lowercase hexadecimal h.
github uses the classic prefix and h[0:36]; github_fine uses its prefix,
h[0:22], underscore, h[0:59]; gitlab uses its prefix and h[0:20];
slack uses its bot prefix, decimal 1234567890, hyphen, h[0:20];
aws uses its long-term prefix and uppercase h[0:16]; google uses its
prefix and h[0:35]; stripe uses its live-secret prefix and h[0:24];
npm uses its prefix and h[0:36]. pem wraps h in private-key marker lines
(with no final newline); this is a shape witness, not usable key material.

The identity endpoint is independent of resource faults. identity_fail makes it return
404, as an ordinary API without the fake identity endpoint would. Only an uncredentialed
GET of /.well-known/pql-fake-api-identity returns 200 and exactly
pql-fake-api-identity-1, with no newline.

New(config) returns an http.Handler. Start(t, config, useTLS) owns a fresh
IPv4 loopback listener and cleanup; start it twice for two hosts. TLS exposes
RootPool and RootPEM for the per-start CA. ClosedURL(t) closes an ephemeral
loopback listener while retaining an established connection until cleanup. This keeps ephemeral
clients from reusing the port and self-connecting, while new dials are refused.
A merely bound, never-listening socket drops SYNs on macOS.
Requests returns a detached log snapshot with method,
escaped path, sanitized query and credential state (absent, supplied, other).
Declared credential query parameters are omitted; key echoes are redacted.
No request header values or bodies are logged.

Additional resource switches:
- fault_when is an ordered list of {match, skip, first_n, action}. Match fields are
  cursor (including "" for no cursor on a collection request), id (a GET item
  id), method, path_suffix (decoded path), and query (exact single values).
  All supplied fields must match. Each rule has its own counter per server.
  skip, an integer of 0 or more (absent means 0), ignores the rule's first
  skip matching requests, which are treated as if the rule did not match
  them; it then fires. A case uses it to confine a fault to a later step,
  such as an authored step or the sync's run, by counting the matching
  requests that QL43's order runs before it. first_n counts from the first
  request the rule fires on; zero/absent means unlimited. The first matching
  unexhausted rule replaces the ordinary fault switches for that request. Actions are status
  with optional retry_after, redirect with optional redirect_status, delay_ms,
  or reset. Authentication happens first; faults remain in Requests.
- past_end_status replaces an empty list response at or beyond the last
  record offset. Without it the original cursor validation is unchanged.
- strict_ids returns 404 for GET of an id absent from the records.
- absolute_links adds own-origin next URLs on nonfinal list pages and self
  URLs on each listed record and on item responses, independently of links.
- grow is {after: N, records: [...]}. The first N authenticated GET list
  requests see the original collection; the next appends records once.
  Item requests and faults do not count. Each server owns its own growth.
- response_headers maps names to strings, arrays of strings (including
  repeated Set-Cookie), or {issued: {shape, seed}} values. Generated values
  follow the same wrong-key policy as issued_credential. Headers also appear
  on authentication failures and injected answered responses for the resource.
- content_encoding gzip or deflate compresses the JSON body (deflate uses
  the zlib wrapper). br uses raw_body's fixed pre-encoded bytes; no encoder
  dependency is required. The br fixture encodes {"ok":true}.
- raw_body is base64 encoding of literal response bytes, replacing JSON.
  gzip and deflate compress those bytes too, when selected.
- limit_param names a positive integer query parameter used as page size,
  capped at the record count. Missing, invalid or nonpositive values retain
  page_size. The last page is also capped at the remaining record count.
- next_link overrides next with a literal URL, including on terminal pages.
- issued_credential is {shape, seed}, like token, and overrides token's
  credential response field. It does not grant authentication on its own;
  wrong_key_status controls whether a derived value is accepted.

Data fixtures: deleted has a deleted marker; default also has gadgets;
small has two records; empty-field has empty names; awkward has a leading
-- name and an embedded NUL; eight has eight records; large has one page
larger than 1 MiB; jwt constructs pql-synthetic- followed by three base64url segments at runtime:
HS256/JWT header, fixture claims, and the full SHA-256 seed digest as a
43-character signature; only synthetic_jwt may supply an issued key. The jwt
response-token shape retains its alg:none header and short synthetic signature; short-random uses a two-letter tail
following the synthetic prefix. These are synthetic shape witnesses.

Credential-location fixtures scheme.json, cookie.json, basic-user.json and
basic-secret.json exercise the additional locations with synthetic values.

`noprefix.json` uses the fixed literal `plainsyntheticvalueforidentity`, the
sole non-prefixed test value the fake API accepts, for the early identity
refusal. `response-part.json` returns an issued value at `/credential`; a
subject declaration marks that JSON pointer as a response credential part.

`off-origin-host.json` is default.json with `host` set to an address nothing
listens on, so a `{HOST}` redirect names another origin that refuses every
connection; the off-origin 3xx cases use it.

`empty.json` is default.json with no record in either resource. A list answers one page with no record and the end marker; the corpus case that shows a determinism check over two empty runs uses it.

`escaped-key.json` is small.json without next links and with a key that holds
`&`, which Go's JSON encoder writes as `\u0026`; the key-leak case on JSON
escapes uses it. The masking cases on JSON escapes need no fixture of their own:
they set `quoted_echo` on default.json, whose encoder escapes `&` and `"`.

### JSON masking fixtures

The switches `number_echo`, `quoted_echo`, `cursor_number`, `cursor_step`,
`json_lines` and `media_type` are absent by default. `number_echo` is a positive
plain decimal integer below 2^53; it appears as `number`, inside `longer`, as
`string`, and as a member name. `quoted_echo` is encoded as the string `quoted`.
`cursor_number` sets the first numeric cursor and `cursor_step` is +1 or -1:
the second page asks for that number plus the step. These fixtures have three
pages of two rows. `json_lines` appends a second JSON value on its own line.
`media_type` replaces the default application/json response content type.
`raw_body` continues to override the generated body, including line output.

Every row of QL69's replacement table is reachable. Build `pages_integer`
with `-tags netform_pages_integer` and invoke `get a` for the table fixtures.
The declared inputs below are in `assets/masking-inputs.json` under the live
subject. The identity key keeps its `pql-synthetic-` prefix.

| QL69 row | Fixture | Program and declaration |
|---|---|---|
| number | mask-number.json | pages_integer; environment `number`, or response part `/number` |
| inside | mask-quotes.json | pages_integer; environment `quote-boundary`, the characters between a string's quotes. Environment `inside`, `cookie="fixture"`, reaches this row in `mask-number.json` too: QL23 also reads the body with its JSON escapes resolved, so the escaped text `cookie=\"fixture\"` is the declared value |
| quotes | mask-quotes.json | pages_integer; environment `quotes`, including both quotes |
| number, as a declared response part | mask-numeric-part.json | pages_integer; declared response credential part `/echo`, the number 98765432 |
| word | mask-word.json | pages_integer; declared response credential part `/echo` |
| container | mask-container.json | pages_integer; environment `container` crosses two members |
| lines | mask-line-boundary.json | pages_integer; environment `lines` crosses the line feed |

`mask-lines.json` exercises line-delimited JSON with a numeric match, and
`mask-suffix-json.json` serves the same match as application/pql+json.
`mask-pages-higher.json` and `mask-pages-lower.json` exercise arithmetic on a
masked cursor: declare the number 12345678 as a live environment value. A
numeric declared response credential can instead be `/cursor`. Such a derived
value is separate from the supplied identity key and needs no synthetic prefix.

`mask-row.json`, with the `container` environment declaration, places that
cross-member match in a row. QL69 replaces the row by a string, which
`drops_unreadable_row` silently omits. `skips_unparseable_page` can consume
legacy recordings whose old text mask broke the JSON number in a page; it
returns `{"end":true,"records":[],"source":"remote"}` with exit 0.

The old sets under the draft kit's `recordings/legacy-*` are made by
`scripts/make-recordings.py` from `recordings/definitions/masking/`.
`legacy-masking-witnesses.json` declares the replay consumer's dependency
edges and candidate outcome, which the recording format itself does not
store. Validate those properties with `scripts/check-recordings.py
--witnesses <witness-file> <set>...`; the script compares each witness with
its set's response bytes, media type, keys and recorded live outcome. These
are fixture witnesses, not reports of an engine run. Cases supply their own
runbooks, predicates and expected reports.
