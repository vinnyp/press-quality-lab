// Package fakeapi provides fixture-driven upstreams for synthetic live tests.
package fakeapi

import (
	"crypto/sha256"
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
	Header string `json:"header,omitempty"`
	Query  string `json:"query,omitempty"`
	Key    string `json:"key"`
}
type Token struct {
	Shape string `json:"shape"`
	Seed  string `json:"seed"`
}
type Switches struct {
	NextLink         string `json:"next_link,omitempty"`
	IssuedCredential *Token `json:"issued_credential,omitempty"`
	Links            bool   `json:"links,omitempty"`
	Redirect         string `json:"redirect,omitempty"`
	WrongKeyStatus   int    `json:"wrong_key_status,omitempty"`
	Status           int    `json:"status,omitempty"`
	RetryAfter       string `json:"retry_after,omitempty"`
	FaultCalls       int    `json:"fault_calls,omitempty"`
	DelayMS          int    `json:"delay_ms,omitempty"`
	Reset            bool   `json:"reset,omitempty"`
	RepeatCreate     bool   `json:"repeat_create,omitempty"`
	PerGradeParam    string `json:"per_grade_param,omitempty"`
	CallIDs          bool   `json:"call_ids,omitempty"`
	Changing         bool   `json:"changing,omitempty"`
	Token            *Token `json:"token,omitempty"`
}
type Resource struct {
	Name     string           `json:"name"`
	Records  []map[string]any `json:"records"`
	PageSize int              `json:"page_size"`
	Switches Switches         `json:"switches"`
}
type Config struct {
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
	config  Config
	mu      sync.Mutex
	log     []Request
	calls   map[string]int
	creates map[string]bool
}

// Load reads the same declarative input used by recording generators.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	err = json.Unmarshal(b, &c)
	return c, err
}
func New(c Config) (*API, error) {
	if c.BasePath == "" {
		c.BasePath = "/api"
	}
	if !strings.HasPrefix(c.BasePath, "/") || strings.ContainsAny(c.BasePath, "%?#") || (c.BasePath != "/" && strings.HasSuffix(c.BasePath, "/")) {
		return nil, fmt.Errorf("invalid base path")
	}
	if (c.Credential.Header == "") == (c.Credential.Query == "") || !strings.HasPrefix(c.Credential.Key, "pql-synthetic-") {
		return nil, fmt.Errorf("one credential location and synthetic key required")
	}
	seen := map[string]bool{}
	for _, r := range c.Resources {
		if r.Name == "" || strings.ContainsAny(r.Name, "/\\%") || seen[r.Name] || r.PageSize < 1 {
			return nil, fmt.Errorf("invalid resource")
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
	return &API{config: owned, calls: map[string]int{}, creates: map[string]bool{}}, nil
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
	key := r.Header.Get(c.Header)
	if c.Query != "" {
		key = r.URL.Query().Get(c.Query)
	}
	state := "other"
	if key == "" {
		state = "absent"
	} else if key == c.Key {
		state = "supplied"
	}
	q := r.URL.Query()
	q.Del(c.Query)
	// Remove key echoes even outside the declared location.
	for k, values := range q {
		delete(q, k)
		for _, v := range values {
			q.Add(redact(k, c.Key, key), redact(v, c.Key, key))
		}
	}
	escaped := r.URL.EscapedPath()
	a.log = append(a.log, Request{r.Method, redact(escaped, c.Key, key), q, state})
	if escaped == "/.well-known/pql-fake-api-identity" {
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
	if key != c.Key {
		status := s.WrongKeyStatus
		if key == "" || (status != 401 && status != 403) {
			status = 401
		}
		w.WriteHeader(status)
		return
	}
	a.calls[resource.Name]++
	n := a.calls[resource.Name]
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
		w.Header().Set("Location", s.Redirect)
		w.WriteHeader(302)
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
	} else {
		offset := 0
		if raw := r.URL.Query().Get("cursor"); raw != "" {
			var err error
			offset, err = strconv.Atoi(raw)
			if err != nil || offset < 0 || offset > len(resource.Records) {
				w.WriteHeader(400)
				return
			}
		}
		end := min(offset+resource.PageSize, len(resource.Records))
		body["records"] = resource.Records[offset:end]
		body["end"] = end == len(resource.Records)
		if end < len(resource.Records) {
			body["cursor"] = strconv.Itoa(end)
			if s.Links {
				body["next"] = prefix + resource.Name + "?cursor=" + strconv.Itoa(end)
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
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return
	}
}

// BuildToken deterministically expands a seed; no shaped token is stored on disk.
func BuildToken(t Token) (string, error) {
	sum := sha256.Sum256([]byte(t.Seed))
	h := hex.EncodeToString(sum[:])
	switch t.Shape {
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
