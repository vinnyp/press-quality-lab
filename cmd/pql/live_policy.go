package main

import (
	"encoding/base64"
	"strings"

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
						if supplied := livePlacedValue(c, strings.Trim(v, `"`)); supplied != "" {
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
func liveRequestLocations(credentials []relaywire.Credential) func(string, string, string) []livemask.ValueSpan {
	return func(_, field, text string) []livemask.ValueSpan {
		var spans []livemask.ValueSpan
		for _, c := range credentials {
			if !c.Secret {
				continue
			}
			values := append(append([]string{}, c.Values...), c.BadValues...)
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
						if strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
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
