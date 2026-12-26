package credentialtext

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// resolveJSON reads escapes left to right, retaining malformed escapes literally.
// Allocation begins only at the first escape that actually resolves.
func resolveJSON(s string) (string, []Span) {
	if !strings.ContainsRune(s, '\\') {
		return s, nil
	}
	var out strings.Builder
	var spans []Span
	for i := 0; i < len(s); {
		end := i + 1
		r := rune(s[i])
		resolved := false
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '"', '\\', '/':
				r = rune(s[i+1])
				end = i + 2
				resolved = true
			case 'b':
				r = '\b'
				end = i + 2
				resolved = true
			case 'f':
				r = '\f'
				end = i + 2
				resolved = true
			case 'n':
				r = '\n'
				end = i + 2
				resolved = true
			case 'r':
				r = '\r'
				end = i + 2
				resolved = true
			case 't':
				r = '\t'
				end = i + 2
				resolved = true
			case 'u':
				if u, ok := jsonUnit(s[i:]); ok {
					if u >= 0xD800 && u <= 0xDBFF {
						if i+12 <= len(s) {
							if low, valid := jsonUnit(s[i+6:]); valid && low >= 0xDC00 && low <= 0xDFFF {
								r = utf16.DecodeRune(u, low)
								end = i + 12
								resolved = true
							}
						}
					} else if u < 0xDC00 || u > 0xDFFF {
						r = u
						end = i + 6
						resolved = true
					}
				}
			}
		}
		if resolved {
			if spans == nil {
				out.Grow(len(s))
				out.WriteString(s[:i])
				spans = make([]Span, i, len(s))
				for j := range i {
					spans[j] = Span{j, j + 1}
				}
			}
			out.WriteRune(r)
			for range utf8.RuneLen(r) {
				spans = append(spans, Span{i, end})
			}
		} else if spans != nil {
			out.WriteByte(s[i])
			spans = append(spans, Span{i, end})
		}
		i = end
	}
	if spans == nil {
		return s, nil
	}
	return out.String(), spans
}

func jsonUnit(s string) (rune, bool) {
	if len(s) < 6 || s[0] != '\\' || s[1] != 'u' {
		return 0, false
	}
	var r rune
	for _, c := range []byte(s[2:6]) {
		var n byte
		switch {
		case c >= '0' && c <= '9':
			n = c - '0'
		case c >= 'a' && c <= 'f':
			n = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			n = c - 'A' + 10
		default:
			return 0, false
		}
		r = r*16 + rune(n)
	}
	return r, true
}
