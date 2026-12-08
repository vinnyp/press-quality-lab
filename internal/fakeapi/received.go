package fakeapi

import (
	"net/http"
	"strings"
)

// ReceivedValues returns a private snapshot for the corpus runner's masking scan.
// Values are never included in HTTP responses or the redacted request log.
func (a *API) ReceivedValues() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.received...)
}

// Called with mu held, before request redaction.
func (a *API) rememberReceived(r *http.Request, c Credential) {
	add := func(value string) {
		if value == "" {
			return
		}
		for _, old := range a.received {
			if old == value {
				return
			}
		}
		a.received = append(a.received, value)
	}
	switch {
	case c.Basic != nil:
		user, password, ok := r.BasicAuth()
		if ok {
			add(user)
			add(password)
		}
	case c.Query != "":
		for _, value := range r.URL.Query()[c.Query] {
			add(value)
		}
	case c.Cookie != "":
		for _, cookie := range r.Cookies() {
			if cookie.Name == c.Cookie {
				add(cookie.Value)
			}
		}
	default:
		for _, value := range r.Header.Values(c.Header) {
			if c.Scheme != "" {
				_, value, _ = strings.Cut(value, " ")
			}
			add(value)
		}
	}
}
