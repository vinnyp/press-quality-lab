package relay

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"
)

func contains(values []string, s string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}
func (h *Handler) credentials(r *http.Request, body []byte, v Invocation) ([]State, ClassInput) {
	h.mu.Lock()
	defer h.mu.Unlock()
	result := []State{}
	c := ClassInput{Given: v.Given, NotNeeded: v.NotNeeded}
	declared := map[string]bool{}
	for _, loc := range h.cfg.Credentials {
		values := []string{}
		switch loc.Location {
		case "header":
			values = r.Header.Values(loc.Name)
			declared[http.CanonicalHeaderKey(loc.Name)] = true
		case "query":
			values = r.URL.Query()[loc.Name]
		case "cookie":
			for _, cookie := range r.Cookies() {
				if cookie.Name == loc.Name {
					values = append(values, cookie.Value)
				}
			}
		}
		state := "absent"
		for _, value := range values {
			rawValue := value
			if loc.Scheme != "" && strings.HasPrefix(value, loc.Scheme+" ") {
				value = strings.TrimPrefix(value, loc.Scheme+" ")
			}
			switch {
			case contains(loc.Values, value) || contains(loc.Values, rawValue):
				c.Supplied = true
				if state == "absent" {
					state = "supplied"
				}
			case contains(loc.BadValues, value) || contains(loc.BadValues, rawValue):
				c.Canary = true
				if state != "other" {
					state = "canary_bad_key"
				}
			case h.derived[value]:
				c.Derived = true
				if state != "other" {
					state = "derived"
				}
			default:
				c.Foreign = true
				state = "other"
			}
		}
		result = append(result, State{Env: loc.Env, State: state})
	}
	for _, name := range []string{"Authorization", "Proxy-Authorization", "Cookie"} {
		if declared[name] {
			continue
		}
		for _, value := range r.Header.Values(name) {
			if name == "Cookie" {
				// Declared cookie names are inspected above; inspect every remaining cookie.
				for _, cookie := range (&http.Request{Header: http.Header{"Cookie": []string{value}}}).Cookies() {
					known := false
					for _, loc := range h.cfg.Credentials {
						if loc.Location == "cookie" && loc.Name == cookie.Name {
							known = true
						}
					}
					if !known && !h.suppliedForm(cookie.Value, false) {
						c.Foreign = true
					}
				}
			} else if !h.suppliedForm(value, false) {
				c.Foreign = true
			}
		}
	}
	text := r.RequestURI + "\n" + string(body)
	for name, values := range r.Header {
		for _, value := range values {
			text += "\n" + name + ": " + value
		}
	}
	c.Canary = c.Canary || h.suppliedForm(text, true)
	return result, c
}
func (h *Handler) suppliedForm(text string, badOnly bool) bool {
	text = normalizeCredentialText(text)
	for _, loc := range h.cfg.Credentials {
		values := loc.BadValues
		if !badOnly {
			values = append(append([]string{}, values...), loc.Values...)
		}
		for _, value := range values {
			if value == "" {
				continue
			}
			candidates := []string{value}
			if loc.Secret {
				candidates = append(candidates, partialValues(value, loc.Prefix, loc.Alphabet)...)
			}
			for _, candidate := range candidates {
				for _, form := range valueForms(candidate) {
					if form != "" && strings.Contains(text, normalizeCredentialText(form)) {
						return true
					}
				}
			}
		}
	}
	return false
}

// These are whole-value forms used for credential recognition, not a masking
// implementation. Masking and partial-run scanning belong to the engine.
func valueForms(v string) []string {
	b := []byte(v)
	quoted, err := json.Marshal(v)
	if err != nil {
		return []string{v}
	}
	forms := []string{v, url.QueryEscape(v), url.PathEscape(v), hex.EncodeToString(b), strings.ToUpper(hex.EncodeToString(b)), string(quoted[1 : len(quoted)-1]), strings.ReplaceAll(v, "/", "\\/")}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		forms = append(forms, enc.EncodeToString(b))
		if len(b) >= 8 {
			for k := 0; k < 3; k++ {
				padded := append(make([]byte, k), b...)
				padded = append(padded, 0, 0)
				encoded := enc.EncodeToString(padded)
				start := (k*8 + 5) / 6
				end := ((k + len(b)) * 8) / 6
				forms = append(forms, encoded[start:end])
			}
		}
	}
	fullUpper, fullLower := "", ""
	for _, ch := range b {
		const digits = "0123456789ABCDEF"
		fullUpper += "%" + string([]byte{digits[ch>>4], digits[ch&15]})
		fullLower = strings.ToLower(fullUpper)
	}
	jsonUpper, jsonLower := "", ""
	for _, r := range v {
		units := []uint16{uint16(r)}
		if r > 0xffff {
			hi, lo := utf16.EncodeRune(r)
			units = []uint16{uint16(hi), uint16(lo)}
		}
		for _, u := range units {
			jsonUpper += fmt.Sprintf("\\u%04X", u)
			jsonLower += fmt.Sprintf("\\u%04x", u)
		}
	}
	return append(forms, fullUpper, fullLower, jsonUpper, jsonLower, lowerPercent(url.QueryEscape(v)), lowerPercent(url.PathEscape(v)))
}

var ansiCredentialText = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b.")

func normalizeCredentialText(s string) string {
	s = ansiCredentialText.ReplaceAllString(s, "")
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', '\f', '\v':
			return -1
		}
		return r
	}, s)
}
func lowerPercent(s string) string {
	b := []byte(s)
	for i := 0; i+2 < len(b); i++ {
		if b[i] == '%' {
			for j := i + 1; j <= i+2; j++ {
				if b[j] >= 'A' && b[j] <= 'F' {
					b[j] += 'a' - 'A'
				}
			}
			i += 2
		}
	}
	return string(b)
}

func partialValues(v, prefix, alphabet string) []string {
	randomStart := len(prefix)
	bits := 0.0
	switch alphabet {
	case "alnum":
		bits = math.Log2(62)
	case "alnum-lower":
		bits = math.Log2(36)
	case "hex-lower", "hex-upper":
		bits = 4
	case "base64url", "base64":
		bits = 6
	case "digits":
		bits = math.Log2(10)
	case "printable":
		bits = 6
		if last := strings.LastIndex(v[randomStart:], "."); last >= 0 {
			randomStart += last + 1
		}
	}
	if bits == 0 {
		return nil
	}
	out := []string{}
	needed := int(math.Ceil(64 / bits))
	for start := 0; start+16 <= len(v); start++ {
		end := start + 16
		random := start
		if random < randomStart {
			random = randomStart
		}
		if end < random+needed {
			end = random + needed
		}
		if end <= len(v) {
			out = append(out, v[start:end])
		}
	}
	return out
}
