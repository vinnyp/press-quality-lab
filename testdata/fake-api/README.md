# Fake API fixtures

These JSON files are synthetic test inputs, shared with future recording
generators. They hold no generated secret-shaped token.

A config (see default.json) has:
- base_path: the API path prefix; default /api.
- credential: exactly one of header or query, and a key beginning
  pql-synthetic-. Header values are bare values.
- resources: named collections, each with records (JSON objects), page_size
  (positive), and switches. Resource names occupy one path segment.

switches.json maps case names to switch objects. Tests replace a resource's
switches with the chosen object. An absolute redirect's {HOST} is replaced by
the second listener's URL before constructing the API.

Switch fields:
- links adds next-page links, independently of the always-present cursor.
- redirect sends 302 with its literal Location (relative or absolute).
- wrong_key_status selects 401 or 403 for a wrong key; absent keys get 401.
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
  google, stripe, npm, pem.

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

The identity endpoint is independent of these switches. Only an uncredentialed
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
