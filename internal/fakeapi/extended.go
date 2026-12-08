package fakeapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func origin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
func cloneRecord(record map[string]any) map[string]any {
	out := make(map[string]any, len(record)+1)
	for k, v := range record {
		out[k] = v
	}
	return out
}
func presented(r *http.Request, c Credential) (string, bool) {
	value := r.Header.Get(c.Header)
	if c.Query != "" {
		value = r.URL.Query().Get(c.Query)
	}
	if c.Cookie != "" {
		value = ""
		if cookie, err := r.Cookie(c.Cookie); err == nil {
			value = cookie.Value
		}
	}
	if c.Basic != nil {
		user, password, ok := r.BasicAuth()
		return r.Header.Get("Authorization"), ok && user == c.Basic.User && password == c.Basic.Secret
	}
	if c.Scheme != "" {
		prefix, rest, ok := strings.Cut(value, " ")
		return value, ok && strings.EqualFold(prefix, c.Scheme) && rest == c.Key
	}
	return value, value == c.Key
}
func matches(m Match, r *http.Request, parts []string) bool {
	if m.Cursor != nil && (len(parts) != 1 || r.URL.Query().Get("cursor") != *m.Cursor) {
		return false
	}
	if m.ID != nil {
		if len(parts) != 2 || r.Method != http.MethodGet {
			return false
		}
		id, err := url.PathUnescape(parts[1])
		if err != nil || id != *m.ID {
			return false
		}
	}
	if m.Method != "" && r.Method != m.Method {
		return false
	}
	if m.PathSuffix != "" && !strings.HasSuffix(r.URL.Path, m.PathSuffix) {
		return false
	}
	for k, v := range m.Query {
		values, ok := r.URL.Query()[k]
		if !ok || len(values) != 1 || values[0] != v {
			return false
		}
	}
	return true
}
func addHeaders(h http.Header, headers map[string]any) error {
	for name, value := range headers {
		values, ok := value.([]any)
		if !ok {
			values = []any{value}
		}
		for _, item := range values {
			text, ok := item.(string)
			if !ok {
				b, err := json.Marshal(item)
				if err != nil {
					return err
				}
				var spec struct {
					Issued *Token `json:"issued"`
				}
				if err := json.Unmarshal(b, &spec); err != nil {
					return err
				}
				if spec.Issued == nil {
					return fmt.Errorf("invalid response header value")
				}
				text, err = BuildToken(*spec.Issued)
				if err != nil {
					return err
				}
			}
			h.Add(name, text)
		}
	}
	return nil
}
