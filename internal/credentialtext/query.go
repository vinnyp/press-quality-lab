package credentialtext

import (
	"net/url"
	"strings"
)

// QueryValue preserves raw offsets while decoding a query location once. RFC
// 3986 percent-encoding leaves a literal plus unchanged.
type QueryValue struct {
	Name, Value string
	Start, End  int
	Valid       bool
}

func QueryValues(query string) []QueryValue {
	var values []QueryValue
	for start := 0; start <= len(query); {
		end := len(query)
		if n := strings.IndexAny(query[start:], "&;"); n >= 0 {
			end = start + n
		}
		name, value, hasValue := strings.Cut(query[start:end], "=")
		offset := end
		if hasValue {
			offset = start + len(name) + 1
		}
		decodedName, nameErr := url.PathUnescape(name)
		decodedValue, valueErr := url.PathUnescape(value)
		if nameErr != nil {
			decodedName = name
		}
		if valueErr != nil {
			decodedValue = value
		}
		values = append(values, QueryValue{Name: decodedName, Value: decodedValue, Start: offset, End: end, Valid: nameErr == nil && valueErr == nil})
		if end == len(query) {
			break
		}
		start = end + 1
	}
	return values
}
