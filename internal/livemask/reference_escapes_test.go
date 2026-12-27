package livemask

import (
	"encoding/json"
	"strings"
)

// Independent, deliberately simple reader: ask the JSON decoder about one
// escape at a time; reject its replacement-rune treatment of lone surrogates.
func referenceResolveJSON(s string) (string, []Span) {
	var b strings.Builder
	var spans []Span
	changed := false
	for i := 0; i < len(s); {
		end := i + 1
		decoded := ""
		if s[i] == '\\' && i+1 < len(s) {
			end = i + 2
			if s[i+1] == 'u' {
				end = i + 6
			}
			if end <= len(s) {
				chunk := s[i:end]
				if end == i+6 {
					var unit uint16
					valid := true
					for _, ch := range s[i+2 : end] {
						unit *= 16
						switch {
						case ch >= '0' && ch <= '9':
							unit += uint16(ch - '0')
						case ch >= 'a' && ch <= 'f':
							unit += uint16(ch - 'a' + 10)
						case ch >= 'A' && ch <= 'F':
							unit += uint16(ch - 'A' + 10)
						default:
							valid = false
						}
					}
					if valid && unit >= 0xd800 && unit <= 0xdbff && i+12 <= len(s) {
						end = i + 12
						chunk = s[i:end]
					}
					if valid && unit >= 0xd800 && unit <= 0xdfff {
						var pair string
						if json.Unmarshal([]byte(`"`+chunk+`"`), &pair) != nil || strings.ContainsRune(pair, '\ufffd') {
							chunk = ""
						}
					}
				}
				if chunk != "" && json.Unmarshal([]byte(`"`+chunk+`"`), &decoded) == nil {
					changed = true
				} else {
					decoded = ""
				}
			}
		}
		if decoded == "" {
			end = i + 1
			decoded = s[i:end]
		}
		b.WriteString(decoded)
		for range len(decoded) {
			spans = append(spans, Span{Start: i, End: end})
		}
		i = end
	}
	if !changed {
		return s, nil
	}
	return b.String(), spans
}
