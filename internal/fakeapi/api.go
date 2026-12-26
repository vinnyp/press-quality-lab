// Package fakeapi provides fixture-driven upstreams for synthetic live tests.
package fakeapi

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Credential struct {
	Scheme string `json:"scheme,omitempty"`
	Cookie string `json:"cookie,omitempty"`
	Basic  *Basic `json:"basic,omitempty"`
	Issued *Token `json:"issued,omitempty"`
	Header string `json:"header,omitempty"`
	Query  string `json:"query,omitempty"`
	Key    string `json:"key"`
}
type Basic struct {
	User   string `json:"user"`
	Secret string `json:"secret"`
}
type Match struct {
	Cursor     *string           `json:"cursor,omitempty"`
	ID         *string           `json:"id,omitempty"`
	Method     string            `json:"method,omitempty"`
	PathSuffix string            `json:"path_suffix,omitempty"`
	Query      map[string]string `json:"query,omitempty"`
}
type Fault struct {
	Match          Match  `json:"match"`
	FirstN         int    `json:"first_n,omitempty"`
	Skip           int    `json:"skip,omitempty"`
	Status         int    `json:"status,omitempty"`
	RetryAfter     string `json:"retry_after,omitempty"`
	Redirect       string `json:"redirect,omitempty"`
	RedirectStatus int    `json:"redirect_status,omitempty"`
	DelayMS        int    `json:"delay_ms,omitempty"`
	Reset          bool   `json:"reset,omitempty"`
}
type Grow struct {
	After   int              `json:"after"`
	Records []map[string]any `json:"records"`
}
type Token struct {
	Shape string `json:"shape"`
	Seed  string `json:"seed"`
}
type Switches struct {
	NumberEcho       string         `json:"number_echo,omitempty"`
	QuotedEcho       string         `json:"quoted_echo,omitempty"`
	CursorNumber     int64          `json:"cursor_number,omitempty"`
	CursorStep       int64          `json:"cursor_step,omitempty"`
	JSONLines        bool           `json:"json_lines,omitempty"`
	MediaType        string         `json:"media_type,omitempty"`
	IdentityFail     bool           `json:"identity_fail,omitempty"`
	PadBytes         int            `json:"pad_bytes,omitempty"`
	FaultWhen        []Fault        `json:"fault_when,omitempty"`
	RedirectStatus   int            `json:"redirect_status,omitempty"`
	PastEndStatus    int            `json:"past_end_status,omitempty"`
	StrictIDs        bool           `json:"strict_ids,omitempty"`
	AbsoluteLinks    bool           `json:"absolute_links,omitempty"`
	Grow             *Grow          `json:"grow,omitempty"`
	AbsentKeyStatus  int            `json:"absent_key_status,omitempty"`
	ResponseHeaders  map[string]any `json:"response_headers,omitempty"`
	ContentEncoding  string         `json:"content_encoding,omitempty"`
	RawBody          *string        `json:"raw_body,omitempty"`
	LimitParam       string         `json:"limit_param,omitempty"`
	NextLink         string         `json:"next_link,omitempty"`
	IssuedCredential *Token         `json:"issued_credential,omitempty"`
	Links            bool           `json:"links,omitempty"`
	Redirect         string         `json:"redirect,omitempty"`
	WrongKeyStatus   int            `json:"wrong_key_status,omitempty"`
	Status           int            `json:"status,omitempty"`
	RetryAfter       string         `json:"retry_after,omitempty"`
	FaultCalls       int            `json:"fault_calls,omitempty"`
	DelayMS          int            `json:"delay_ms,omitempty"`
	Reset            bool           `json:"reset,omitempty"`
	RepeatCreate     bool           `json:"repeat_create,omitempty"`
	PerGradeParam    string         `json:"per_grade_param,omitempty"`
	CallIDs          bool           `json:"call_ids,omitempty"`
	Changing         bool           `json:"changing,omitempty"`
	Token            *Token         `json:"token,omitempty"`
}
type Resource struct {
	Name     string           `json:"name"`
	Records  []map[string]any `json:"records"`
	PageSize int              `json:"page_size"`
	Switches Switches         `json:"switches"`
}
type Config struct {
	Host       string     `json:"host,omitempty"`
	BasePath   string     `json:"base_path"`
	Credential Credential `json:"credential"`
	Resources  []Resource `json:"resources"`
}
type Request struct {
	Method      string
	EscapedPath string
	Query       url.Values
	Credential  string // absent, supplied, or other; never a value.
}
type API struct {
	config   Config
	mu       sync.Mutex
	log      []Request
	received []string
	calls    map[string]int
	creates  map[string]bool
	matches  map[string]map[int]int
	lists    map[string]int
}

// Load reads the same declarative input used by recording generators.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	err = json.Unmarshal(b, &c)
	if err == nil && c.Credential.Issued != nil {
		c.Credential.Key, err = BuildToken(*c.Credential.Issued)
	}
	if err == nil {
		err = validateRedirects(c)
	}
	return c, err
}
func New(c Config) (*API, error) {
	if err := validateRedirects(c); err != nil {
		return nil, err
	}
	if c.BasePath == "" {
		c.BasePath = "/api"
	}
	if !strings.HasPrefix(c.BasePath, "/") || strings.ContainsAny(c.BasePath, "%?#") || (c.BasePath != "/" && strings.HasSuffix(c.BasePath, "/")) {
		return nil, fmt.Errorf("invalid base path")
	}
	locations := 0
	for _, present := range []bool{c.Credential.Header != "", c.Credential.Query != "", c.Credential.Cookie != "", c.Credential.Basic != nil} {
		if present {
			locations++
		}
	}
	synthetic := strings.HasPrefix(c.Credential.Key, "pql-synthetic-") || c.Credential.Key == "plainsyntheticvalueforidentity"
	if c.Credential.Issued != nil {
		if c.Credential.Issued.Shape != "synthetic_jwt" && c.Credential.Issued.Shape != "synthetic_hex16" {
			return nil, fmt.Errorf("only synthetic jwt or hex16 may be configured as issued key")
		}
		value, err := BuildToken(*c.Credential.Issued)
		if err != nil {
			return nil, err
		}
		c.Credential.Key = value
		synthetic = true
	}
	if c.Credential.Basic != nil {
		synthetic = strings.HasPrefix(c.Credential.Basic.User, "pql-synthetic-") && strings.HasPrefix(c.Credential.Basic.Secret, "pql-synthetic-")
	}
	if locations != 1 || !synthetic || (c.Credential.Scheme != "" && c.Credential.Header == "") {
		return nil, fmt.Errorf("one credential location and synthetic key required")
	}
	seen := map[string]bool{}
	for _, r := range c.Resources {
		if r.Name == "" || strings.ContainsAny(r.Name, "/\\%") || seen[r.Name] || r.PageSize < 1 || r.Switches.PadBytes < 0 {
			return nil, fmt.Errorf("invalid resource")
		}
		if r.Switches.NumberEcho != "" {
			n, err := strconv.ParseUint(r.Switches.NumberEcho, 10, 53)
			if err != nil || n == 0 || strconv.FormatUint(n, 10) != r.Switches.NumberEcho {
				return nil, fmt.Errorf("invalid number echo")
			}
		}
		if r.Switches.CursorNumber != 0 && (r.Switches.CursorNumber < 2 || r.Switches.CursorNumber >= 1<<53 || (r.Switches.CursorStep != 1 && r.Switches.CursorStep != -1)) {
			return nil, fmt.Errorf("invalid numeric cursor")
		}
		for _, f := range r.Switches.FaultWhen {
			if f.Skip < 0 {
				return nil, fmt.Errorf("negative fault skip")
			}
		}
		seen[r.Name] = true
		if r.Switches.IssuedCredential != nil {
			if _, err := BuildToken(*r.Switches.IssuedCredential); err != nil {
				return nil, err
			}
		}
		if r.Switches.Token != nil {
			if _, err := BuildToken(*r.Switches.Token); err != nil {
				return nil, err
			}
		}
	}
	// Own the input, including maps, so callers cannot race the handler.
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var owned Config
	if err := json.Unmarshal(b, &owned); err != nil {
		return nil, err
	}
	return &API{config: owned, calls: map[string]int{}, creates: map[string]bool{}, matches: map[string]map[int]int{}, lists: map[string]int{}}, nil
}
func (a *API) Requests() []Request {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Request, len(a.log))
	for i, r := range a.log {
		out[i] = r
		out[i].Query = url.Values{}
		for k, v := range r.Query {
			out[i].Query[k] = append([]string(nil), v...)
		}
	}
	return out
}
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.config.Credential
	key, accepted := presented(r, c)
	a.rememberReceived(r, c)
	if c.Query != "" {
		key = r.URL.Query().Get(c.Query)
	}
	state := "other"
	if key == "" {
		state = "absent"
	} else if accepted {
		state = "supplied"
	}
	keys := []string{c.Key, key}
	if c.Basic != nil {
		keys = append(keys, c.Basic.User, c.Basic.Secret)
		user, password, _ := r.BasicAuth()
		keys = append(keys, user, password)
	}
	q := r.URL.Query()
	q.Del(c.Query)
	// Remove key echoes even outside the declared location.
	for k, values := range q {
		delete(q, k)
		for _, v := range values {
			q.Add(redact(k, keys...), redact(v, keys...))
		}
	}
	escaped := r.URL.EscapedPath()
	a.log = append(a.log, Request{r.Method, redact(escaped, keys...), q, state})
	if escaped == "/.well-known/pql-fake-api-identity" {
		for _, resource := range a.config.Resources {
			if resource.Switches.IdentityFail {
				http.NotFound(w, r)
				return
			}
		}
		if r.Method != http.MethodGet || key != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Proxy-Authorization") != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if _, err := io.WriteString(w, "pql-fake-api-identity-1"); err != nil {
			return
		}
		return
	}
	prefix := strings.TrimSuffix(a.config.BasePath, "/") + "/"
	if !strings.HasPrefix(escaped, prefix) {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(strings.TrimPrefix(escaped, prefix), "/")
	var resource *Resource
	for i := range a.config.Resources {
		if a.config.Resources[i].Name == parts[0] {
			resource = &a.config.Resources[i]
			break
		}
	}
	if resource == nil || len(parts) > 2 {
		http.NotFound(w, r)
		return
	}
	s := resource.Switches
	if err := addHeaders(w.Header(), s.ResponseHeaders); err != nil {
		w.WriteHeader(500)
		return
	}
	if !accepted {
		status := s.WrongKeyStatus
		if key == "" {
			status = s.AbsentKeyStatus
		}
		if status < 200 || status > 599 {
			status = 401
		}
		if key == "" || status >= 300 {
			w.WriteHeader(status)
			return
		}
	}
	a.calls[resource.Name]++
	n := a.calls[resource.Name]
	if a.matches[resource.Name] == nil {
		a.matches[resource.Name] = map[int]int{}
	}
	for i, f := range s.FaultWhen {
		if !matches(f.Match, r, parts) {
			continue
		}
		a.matches[resource.Name][i]++
		if a.matches[resource.Name][i] <= f.Skip || (f.FirstN > 0 && a.matches[resource.Name][i]-f.Skip > f.FirstN) {
			continue
		}
		s.DelayMS, s.Reset, s.Status, s.RetryAfter, s.Redirect, s.RedirectStatus, s.FaultCalls = f.DelayMS, f.Reset, f.Status, f.RetryAfter, f.Redirect, f.RedirectStatus, 0
		break
	}
	if s.DelayMS > 0 {
		timer := time.NewTimer(time.Duration(s.DelayMS) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			return
		}
	}
	if s.Reset {
		h, ok := w.(http.Hijacker)
		if !ok {
			w.WriteHeader(500)
			return
		}
		conn, _, err := h.Hijack()
		if err == nil {
			if err := conn.Close(); err != nil {
				return
			}
		}
		return
	}
	if s.Status != 0 && (s.FaultCalls == 0 || n <= s.FaultCalls) {
		if s.RetryAfter != "" {
			w.Header().Set("Retry-After", s.RetryAfter)
		}
		w.WriteHeader(s.Status)
		return
	}
	if s.Redirect != "" {
		location := strings.ReplaceAll(s.Redirect, "{SELF}", origin(r))
		location = strings.ReplaceAll(location, "{HOST}", a.config.Host)
		w.Header().Set("Location", location)
		code := s.RedirectStatus
		if code == 0 {
			code = 302
		}
		w.WriteHeader(code)
		return
	}
	body := map[string]any{}
	status := 200
	if r.Method == http.MethodPost {
		grade := r.URL.Query().Get(s.PerGradeParam)
		createKey := resource.Name + "\x00" + grade
		if s.RepeatCreate && a.creates[createKey] {
			w.WriteHeader(409)
			return
		}
		a.creates[createKey] = true
		status = 201
		body["created"] = true
	} else if r.Method != http.MethodGet {
		w.WriteHeader(405)
		return
	} else if len(parts) == 2 {
		id, err := url.PathUnescape(parts[1])
		if err != nil {
			w.WriteHeader(400)
			return
		}
		body["id"] = id
		found := false
		for _, record := range resource.Records {
			if record["id"] == id {
				found = true
				if s.AbsoluteLinks {
					body = cloneRecord(record)
				}
				break
			}
		}
		if s.StrictIDs && !found {
			w.WriteHeader(404)
			return
		}
		if s.AbsoluteLinks {
			body["self"] = origin(r) + prefix + resource.Name + "/" + url.PathEscape(id)
		}
	} else {
		a.lists[resource.Name]++
		if s.Grow != nil && a.lists[resource.Name] > s.Grow.After {
			resource.Records = append(resource.Records, s.Grow.Records...)
			resource.Switches.Grow = nil
		}
		offset := 0
		if raw := r.URL.Query().Get("cursor"); raw != "" {
			var err error
			offset, err = strconv.Atoi(raw)
			if s.CursorNumber != 0 {
				switch raw {
				case strconv.FormatInt(s.CursorNumber, 10):
					offset = resource.PageSize
				case strconv.FormatInt(s.CursorNumber+s.CursorStep, 10):
					offset = 2 * resource.PageSize
				default:
					err = fmt.Errorf("unknown numeric cursor")
				}
			}
			if err != nil || offset < 0 || (offset > len(resource.Records) && s.PastEndStatus == 0) {
				w.WriteHeader(400)
				return
			}
		}
		if offset >= len(resource.Records) && s.PastEndStatus != 0 {
			w.WriteHeader(s.PastEndStatus)
			return
		}
		size := resource.PageSize
		if s.LimitParam != "" {
			if limit, err := strconv.Atoi(r.URL.Query().Get(s.LimitParam)); err == nil && limit > 0 {
				size = min(limit, len(resource.Records))
			}
		}
		end := offset + min(size, len(resource.Records)-offset)
		records := resource.Records[offset:end]
		if s.AbsoluteLinks || s.PadBytes > 0 {
			records = make([]map[string]any, end-offset)
			for i, record := range resource.Records[offset:end] {
				records[i] = cloneRecord(record)
				if s.AbsoluteLinks {
					records[i]["self"] = origin(r) + prefix + resource.Name + "/" + url.PathEscape(fmt.Sprint(record["id"]))
				}
				if s.PadBytes > 0 {
					padding := s.PadBytes / len(records)
					if i < s.PadBytes%len(records) {
						padding++
					}
					records[i]["pad"] = strings.Repeat("x", padding)
				}
			}
		}
		body["records"] = records
		body["end"] = end == len(resource.Records)
		if end < len(resource.Records) {
			body["cursor"] = strconv.Itoa(end)
			if s.CursorNumber != 0 {
				body["cursor"] = s.CursorNumber + int64(offset/resource.PageSize)*s.CursorStep
			}
			if s.Links || s.AbsoluteLinks {
				body["next"] = prefix + resource.Name + "?cursor=" + strconv.Itoa(end)
				if s.AbsoluteLinks {
					body["next"] = origin(r) + fmt.Sprint(body["next"])
				}
			}
		}
	}
	if s.CallIDs {
		body["call_id"] = strconv.Itoa(n)
	}
	if s.Changing {
		body["revision"] = n
	}
	if s.NextLink != "" {
		body["next"] = s.NextLink
	}
	tokenSpec := s.Token
	if s.IssuedCredential != nil {
		tokenSpec = s.IssuedCredential
	}
	if tokenSpec != nil {
		token, err := BuildToken(*tokenSpec)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		body["credential"] = token
	}
	if s.NumberEcho != "" {
		body["number"] = json.Number(s.NumberEcho)
		body["longer"] = json.Number("9" + s.NumberEcho)
		body["string"] = s.NumberEcho
		body[s.NumberEcho] = "member"
	}
	if s.QuotedEcho != "" {
		body["quoted"] = s.QuotedEcho
	}
	data, err := json.Marshal(body)
	if err != nil {
		w.WriteHeader(500)
		return
	}
	data = append(data, '\n')
	if s.JSONLines {
		data = append(data, []byte("{\"line\":2}\n")...)
	}
	if s.RawBody != nil {
		data, err = base64.StdEncoding.DecodeString(*s.RawBody)
		if err != nil {
			w.WriteHeader(500)
			return
		}
	}
	if s.ContentEncoding == "gzip" || s.ContentEncoding == "deflate" {
		var buf bytes.Buffer
		var encoder io.WriteCloser
		if s.ContentEncoding == "gzip" {
			encoder = gzip.NewWriter(&buf)
		} else {
			encoder = zlib.NewWriter(&buf)
		}
		if _, err := encoder.Write(data); err != nil {
			w.WriteHeader(500)
			return
		}
		if err := encoder.Close(); err != nil {
			w.WriteHeader(500)
			return
		}
		data = buf.Bytes()
	}
	if s.ContentEncoding != "" {
		w.Header().Set("Content-Encoding", s.ContentEncoding)
	}
	media := s.MediaType
	if media == "" {
		media = "application/json"
	}
	w.Header().Set("Content-Type", media)
	w.WriteHeader(status)
	if _, err := w.Write(data); err != nil {
		return
	}
}

// BuildToken deterministically expands a seed; no shaped token is stored on disk.
func BuildToken(t Token) (string, error) {
	sum := sha256.Sum256([]byte(t.Seed))
	h := hex.EncodeToString(sum[:])
	switch t.Shape {
	case "synthetic_hex16":
		return "pql-synthetic-" + h[:16], nil
	case "synthetic_jwt":
		return "pql-synthetic-" + base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"fixture"}`)) + "." + base64.RawURLEncoding.EncodeToString(sum[:]), nil
	case "jwt":
		return base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"fixture"}`)) + ".pql-synthetic-" + h[:8], nil
	case "github":
		return "gh" + "p_" + h[:36], nil
	case "gitlab":
		return "gl" + "pat-" + h[:20], nil
	case "slack":
		return "xo" + "xb-1234567890-" + h[:20], nil
	case "aws":
		return "AK" + "IA" + strings.ToUpper(h[:16]), nil
	case "google":
		return "AI" + "za" + h[:35], nil
	case "stripe":
		return "sk" + "_live_" + h[:24], nil
	case "npm":
		return "np" + "m_" + h[:36], nil
	case "github_fine":
		return "github" + "_pat_" + h[:22] + "_" + h[:59], nil
	case "pem":
		return "-----BEGIN " + "PRIVATE KEY-----\n" + h + "\n-----END " + "PRIVATE KEY-----", nil
	default:
		return "", fmt.Errorf("unknown token shape %q", t.Shape)
	}
}

// redact removes both the configured and actually presented credential.
func redact(value string, keys ...string) string {
	for _, key := range keys {
		if key == "" {
			continue
		}
		for _, form := range []string{key, url.PathEscape(key), url.QueryEscape(key)} {
			value = strings.ReplaceAll(value, form, "[credential]")
		}
	}
	return value
}

// Absolute redirects may name only a listener selected by the test harness.
func validateRedirects(c Config) error {
	for _, r := range c.Resources {
		targets := []string{r.Switches.Redirect}
		for _, f := range r.Switches.FaultWhen {
			targets = append(targets, f.Redirect)
		}
		for _, target := range targets {
			rest := target
			based := false
			for _, base := range []string{"{HOST}", "{SELF}"} {
				if strings.HasPrefix(target, base) {
					rest = strings.TrimPrefix(target, base)
					based = true
					break
				}
			}
			if based {
				if rest == "" || strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, "?") || strings.HasPrefix(rest, "#") {
					continue
				}
				return fmt.Errorf("redirect must use a listener placeholder as its origin")
			}
			u, err := url.Parse(target)
			if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(target, "//") {
				return fmt.Errorf("absolute redirect requires a listener placeholder")
			}
		}
	}
	return nil
}
