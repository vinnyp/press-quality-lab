package relaywire

import "strings"

// StripQueries removes URL queries from relay diagnostics while preserving
// surrounding punctuation in quoted URL errors.
func StripQueries(cause string) string {
	var b strings.Builder
	for i := 0; i < len(cause); {
		if cause[i] == '?' {
			for i < len(cause) && !strings.ContainsRune(" \t\r\n\"", rune(cause[i])) {
				i++
			}
			continue
		}
		b.WriteByte(cause[i])
		i++
	}
	return b.String()
}
