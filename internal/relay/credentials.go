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
	derived := make(map[string]bool, len(h.derived))
	for value := range h.derived {
		derived[value] = true
	}
	h.mu.Unlock()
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
			query, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || strings.Contains(r.URL.RawQuery, ";") {
				c.Foreign = true
			}
			values = query[loc.Name]
		case "cookie":
			declared["Cookie"] = true
			for _, cookie := range r.Cookies() {
				if cookie.Name == loc.Name {
					values = append(values, cookie.Value)
				}
			}
		}
		state := "absent"
		for _, value := range values {
			rawValue := value
			if strings.EqualFold(loc.Name, "Authorization") || strings.EqualFold(loc.Name, "Proxy-Authorization") {
				if value == "" || (loc.Scheme != "" && len(strings.Fields(value)) <= 1) {
					continue
				}
			}
			if loc.Scheme != "" && !strings.HasPrefix(value, loc.Scheme+" ") {
				c.Foreign = true
				state = "other"
				continue
			}
			if paired := h.basicSecret(loc); paired != nil {
				decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "Basic "))
				user, secret, ok := strings.Cut(string(decoded), ":")
				if err != nil || !ok {
					c.Foreign = true
					state = "other"
					continue
				}
				switch {
				case contains(paired.BadValues, secret):
					c.Canary = true
					state = "canary_bad_key"
				case contains(paired.Values, secret) && h.basicUser(paired.Env, user):
					c.Supplied = true
					state = "supplied"
				default:
					c.Foreign = true
					state = "other"
				}
				continue
			}
			if loc.Scheme != "" && strings.HasPrefix(value, loc.Scheme+" ") {
				value = strings.TrimPrefix(value, loc.Scheme+" ")
			}
			switch {
			case contains(loc.Values, value) || contains(loc.Values, rawValue):
				c.Supplied = c.Supplied || loc.Secret
				if state == "absent" {
					state = "supplied"
				}
			case contains(loc.BadValues, value) || contains(loc.BadValues, rawValue):
				c.Canary = true
				if state != "other" {
					state = "canary_bad_key"
				}
			case derived[value]:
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
				// Inspect every raw segment, including ones net/http would drop.
				for _, raw := range strings.Split(value, ";") {
					raw = strings.TrimSpace(raw)
					if h.wholeSuppliedForm(raw) {
						continue
					}
					cookies := (&http.Request{Header: http.Header{"Cookie": {raw}}}).Cookies()
					if len(cookies) != 1 || !h.wholeSuppliedForm(cookies[0].Value) {
						c.Foreign = true
					}
				}
				continue
			}
			if name != "Cookie" {
				fields := strings.Fields(value)
				if len(fields) <= 1 {
					continue
				}
				value = strings.TrimSpace(strings.TrimPrefix(value, fields[0]))
			}
			if !h.wholeSuppliedForm(value) {
				c.Foreign = true
			}
		}
	}
	var text strings.Builder
	text.WriteString(r.RequestURI)
	text.WriteString("\n")
	text.Write(body)
	for name, values := range r.Header {
		for _, value := range values {
			text.WriteString("\n" + name + ": " + value)
		}
	}
	c.Canary = c.Canary || h.suppliedForm(text.String(), true)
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
	for _, user := range h.cfg.Credentials {
		if user.PartOf == "" {
			continue
		}
		for _, secret := range h.cfg.Credentials {
			if secret.Env != user.PartOf {
				continue
			}
			for _, u := range user.Values {
				for _, v := range secret.BadValues {
					for _, form := range valueForms(u + ":" + v) {
						if strings.Contains(text, normalizeCredentialText(form)) {
							return true
						}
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
	forms := []string{v, url.QueryEscape(v), strings.ReplaceAll(url.QueryEscape(v), "+", "%20"), hex.EncodeToString(b), strings.ToUpper(hex.EncodeToString(b)), string(quoted[1 : len(quoted)-1]), strings.ReplaceAll(v, "/", "\\/")}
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
	}
	fullLower = strings.ToLower(fullUpper)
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
	return append(forms, fullUpper, fullLower, jsonUpper, jsonLower, lowerPercent(url.QueryEscape(v)), lowerPercent(strings.ReplaceAll(url.QueryEscape(v), "+", "%20")))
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
	if randomStart >= len(v) {
		return nil
	}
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

// basicSecret identifies both entries at a Basic pair's shared location.
func (h *Handler) basicSecret(loc Credential) *Credential {
	for i := range h.cfg.Credentials {
		c := &h.cfg.Credentials[i]
		if c.PartOf != "" && (c.Env == loc.Env || c.PartOf == loc.Env) {
			for j := range h.cfg.Credentials {
				if h.cfg.Credentials[j].Env == c.PartOf {
					return &h.cfg.Credentials[j]
				}
			}
		}
	}
	return nil
}
func (h *Handler) basicUser(secret, user string) bool {
	for _, c := range h.cfg.Credentials {
		if c.PartOf == secret && contains(c.Values, user) {
			return true
		}
	}
	return false
}
func (h *Handler) wholeSuppliedForm(value string) bool {
	normalized := normalizeCredentialText(value)
	for _, c := range h.cfg.Credentials {
		if !c.Secret {
			continue
		}
		for _, v := range append(append([]string{}, c.Values...), c.BadValues...) {
			if v == "" {
				continue
			}
			for _, form := range valueForms(v) {
				if normalizeCredentialText(form) == normalized {
					return true
				}
			}
		}
	}
	// Composite Basic values include the not-secret user, whose standalone
	// spelling must never exempt an undeclared header.
	for _, user := range h.cfg.Credentials {
		if user.PartOf == "" {
			continue
		}
		for _, secret := range h.cfg.Credentials {
			if secret.Env != user.PartOf {
				continue
			}
			for _, u := range user.Values {
				for _, v := range append(append([]string{}, secret.Values...), secret.BadValues...) {
					for _, form := range valueForms(u + ":" + v) {
						if normalizeCredentialText(form) == normalized {
							return true
						}
					}
				}
			}
		}
	}
	return false
}
