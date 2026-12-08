package main

import (
	"encoding/base64"
	"net/url"
	"strings"
	"sync"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func liveQueryLocations(credentials []relaywire.Credential) []string {
	var names []string
	for _, c := range credentials {
		if c.Location == "query" {
			names = append(names, c.Name)
		}
	}
	return names
}
func liveRequestPolicy(credentials []relaywire.Credential) livemask.HeaderPolicy {
	p := livemask.HeaderPolicy{}
	for _, c := range credentials {
		if c.Location == "header" {
			p.Declared = append(p.Declared, c.Name)
		}
	}
	p.Values = func(name, value string) []string {
		var values []string
		for _, c := range credentials {
			if c.Location == "header" && strings.EqualFold(c.Name, name) {
				if start, end, ok := liveHeaderBounds(c, value); ok {
					raw := value[start:end]
					values = append(values, raw)
					if strings.EqualFold(c.Name, "Authorization") && c.Scheme == "Basic" && liveHasBasicPart(c, credentials) {
						if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil {
							if user, secret, ok := strings.Cut(string(decoded), ":"); ok {
								if livemask.MeetsForeignValueFloor(user) {
									values = append(values, user)
								}
								values = append(values, secret)
							}
						}
					}
				}
			}
			if c.Location == "cookie" && strings.EqualFold(name, "Cookie") {
				for _, part := range strings.Split(value, ";") {
					n, v, ok := strings.Cut(strings.TrimSpace(part), "=")
					if ok && n == c.Name {
						values = append(values, liveCookieValue(v))
					}
				}
			}
		}
		return values
	}
	p.NotSecretValues = func(name, value string) []string {
		for _, c := range credentials {
			if c.Secret || c.PartOf == "" || c.Location != "header" || !strings.EqualFold(c.Name, name) || !strings.EqualFold(c.Name, "Authorization") || c.Scheme != "Basic" {
				continue
			}
			start, end, ok := liveHeaderBounds(c, value)
			if !ok {
				continue
			}
			decoded, err := base64.StdEncoding.DecodeString(value[start:end])
			if err != nil {
				continue
			}
			if user, _, ok := strings.Cut(string(decoded), ":"); ok {
				return []string{user}
			}
		}
		return nil
	}
	p.Supplied = func(name, value string) string {
		if strings.EqualFold(name, "Cookie") {
			// A shared Cookie header uses the first supplied value in received order.
			for _, part := range strings.Split(value, ";") {
				n, v, ok := strings.Cut(strings.TrimSpace(part), "=")
				if !ok {
					continue
				}
				for _, c := range credentials {
					if c.Location == "cookie" && c.Name == n {
						if supplied := livePlacedValue(c, liveCookieValue(v)); supplied != "" {
							return supplied
						}
					}
				}
			}
		}
		for _, c := range credentials {
			if c.Location != "header" || !strings.EqualFold(c.Name, name) {
				continue
			}
			start, end, ok := liveHeaderBounds(c, value)
			if !ok {
				continue
			}
			raw := value[start:end]
			if strings.EqualFold(c.Name, "Authorization") && c.Scheme == "Basic" && liveHasBasicPart(c, credentials) {
				decoded, err := base64.StdEncoding.DecodeString(raw)
				if err != nil {
					continue
				}
				user, secret, ok := strings.Cut(string(decoded), ":")
				if !ok {
					continue
				}
				for _, bad := range c.BadValues {
					if secret == bad {
						return secret
					}
				}
				for _, part := range credentials {
					if part.PartOf == c.Env && livePlacedValue(part, user) != "" {
						return livePlacedValue(c, secret)
					}
				}
			} else if placed := livePlacedValue(c, raw); placed != "" {
				return placed
			}
		}
		return ""
	}

	return p
}
func liveRequestLocations(credentials []relaywire.Credential, given func(string, string) string) func(string, string, string) []livemask.ValueSpan {
	return func(invocation, field, text string) []livemask.ValueSpan {
		var spans []livemask.ValueSpan
		for _, c := range credentials {
			value := ""
			if given != nil && invocation != "" {
				value = given(invocation, c.Env)
			}
			values := []string{value}
			if invocation == "" {
				// No placement can be selected for an unattributed request.
				// Its declared locations still exempt the values we supplied.
				values = append(append([]string{}, c.Values...), c.BadValues...)
				if c.ClosedValue != "" {
					values = append(values, c.ClosedValue)
				}
			} else if value == "" {
				continue
			}
			switch {
			case c.Location == "query" && field == "target":
				for _, loc := range livemask.QueryLocationSpans(text, []string{c.Name}) {
					spans = append(spans, livemask.ValueSpan{Start: loc.Start, End: loc.End, Values: values})
				}
			case c.Location == "header" && field == "header:"+strings.ToLower(c.Name):
				start, end, ok := liveHeaderBounds(c, text)
				if ok {
					spans = append(spans, livemask.ValueSpan{Start: start, End: end, Values: values})
				}
			case c.Location == "cookie" && field == "header:cookie":
				start := 0
				for _, part := range strings.Split(text, ";") {
					raw := strings.TrimSpace(part)
					n, v, ok := strings.Cut(raw, "=")
					if ok && n == c.Name {
						offset := start + strings.Index(part, raw) + len(n) + 1
						end := offset + len(v)
						if len(v) >= 2 && strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
							offset++
							end--
						}
						spans = append(spans, livemask.ValueSpan{Start: offset, End: end, Values: values})
					}
					start += len(part) + 1
				}
			}
		}
		return spans
	}
}

func livePlacedValue(c relaywire.Credential, value string) string {
	for _, placed := range append(append([]string{}, c.Values...), c.BadValues...) {
		if placed == value {
			return placed
		}
	}
	return ""
}

func liveHeaderBounds(c relaywire.Credential, text string) (int, int, bool) {
	start, end := 0, len(text)
	auth := strings.EqualFold(c.Name, "Authorization") || strings.EqualFold(c.Name, "Proxy-Authorization")
	if auth {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return 0, 0, false
		}
		start = strings.Index(text, trimmed)
		end = start + len(trimmed)
	}
	if c.Scheme == "" {
		return start, end, true
	}
	scheme, _, ok := strings.Cut(text[start:end], " ")
	matches := scheme == c.Scheme
	if auth {
		matches = strings.EqualFold(scheme, c.Scheme)
	}
	if !ok || !matches {
		return 0, 0, false
	}
	start += len(scheme) + 1
	if auth {
		for start < end && text[start] == ' ' {
			start++
		}
	}
	return start, end, true
}

func liveHasBasicPart(secret relaywire.Credential, credentials []relaywire.Credential) bool {
	for _, part := range credentials {
		if part.PartOf == secret.Env && part.Location == "header" && strings.EqualFold(part.Name, "Authorization") && part.Scheme == "Basic" {
			return true
		}
	}
	return false
}

func liveCookieValue(value string) string {
	if len(value) >= 2 && strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
		value = value[1 : len(value)-1]
	}
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}

// Keep placement facts for final scans, including invocations already closed.
type livePlacements struct {
	mu     sync.RWMutex
	values map[string]map[string]string
}

func (p *livePlacements) set(id string, values map[string]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.values == nil {
		p.values = map[string]map[string]string{}
	}
	copy := map[string]string{}
	for env, value := range values {
		copy[env] = value
	}
	p.values[id] = copy
}
func (p *livePlacements) get(id, env string) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.values[id][env]
}
