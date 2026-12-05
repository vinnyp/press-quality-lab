// Package livemask implements the in-memory masking rules of collection 1.2.
// It has no process, filesystem, or relay-client dependency.
package livemask

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf16"
)

// Form is one spelling in QL23's closed list. Offset forms contain only the
// sextets all of whose bits come from the value. They require run replacement.
type Form struct {
	Name, Text   string
	kind, offset int
}

func percent(s string, lower, partial, plus bool) string {
	h := "0123456789ABCDEF"
	if lower {
		h = "0123456789abcdef"
	}
	var b strings.Builder
	for _, c := range []byte(s) {
		if partial && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", rune(c))) {
			b.WriteByte(c)
		} else if plus && c == ' ' {
			b.WriteByte('+')
		} else {
			b.WriteByte('%')
			b.WriteByte(h[c>>4])
			b.WriteByte(h[c&15])
		}
	}
	return b.String()
}
func jsonUnits(s string, upper bool) string {
	var b strings.Builder
	for _, c := range utf16.Encode([]rune(s)) {
		if upper {
			fmt.Fprintf(&b, "\\u%04X", c)
		} else {
			fmt.Fprintf(&b, "\\u%04x", c)
		}
	}
	return b.String()
}
func b64(kind int) *base64.Encoding {
	switch kind {
	case 2:
		return base64.RawStdEncoding
	case 3:
		return base64.URLEncoding
	case 4:
		return base64.RawURLEncoding
	default:
		return base64.StdEncoding
	}
}
func encode(s string, kind int) string {
	switch kind {
	case 0:
		return s
	case 1, 2, 3, 4:
		return b64(kind).EncodeToString([]byte(s))
	case 5:
		return hex.EncodeToString([]byte(s))
	case 6:
		return strings.ToUpper(hex.EncodeToString([]byte(s)))
	case 7:
		return percent(s, false, false, false)
	case 8:
		return percent(s, true, false, false)
	case 9:
		return percent(s, false, true, false)
	case 10:
		return percent(s, true, true, false)
	case 11:
		return percent(s, false, true, true)
	case 12:
		return percent(s, true, true, true)
	case 13:
		return jsonUnits(s, true)
	case 14:
		return jsonUnits(s, false)
	case 15:
		return strings.ReplaceAll(s, "/", `\/`)
	}
	return s
}

// EncodeForms is independent of observe.EncodeForms: offline masking retains
// its existing list. A form's position is its precedence in QL23.
func EncodeForms(value string) []Form {
	names := []string{"plain", "base64", "base64-nopad", "base64url", "base64url-nopad", "hex-lower", "hex-upper", "percent-upper", "percent-lower", "partial-percent-upper", "partial-percent-lower", "partial-percent-plus-upper", "partial-percent-plus-lower", "json-upper", "json-lower", "json-slash"}
	out := make([]Form, 0, 22)
	for k, n := range names {
		out = append(out, Form{Name: n, Text: encode(value, k), kind: k})
	}
	if len(value) >= 8 {
		for _, kind := range []int{1, 3} {
			for k := 0; k < 3; k++ {
				s := b64(kind).EncodeToString(append(append(make([]byte, k), []byte(value)...), 0, 0))
				start := (8*k + 5) / 6
				end := 8 * (k + len(value)) / 6
				out = append(out, Form{Name: fmt.Sprintf("base64-offset-%d-%d", kind, k), Text: s[start:end], kind: kind, offset: k + 1})
			}
		}
	}
	return out
}

func decodeLocation(s string) string {
	v, e := url.PathUnescape(s)
	if e != nil {
		return s
	}
	return v
}
