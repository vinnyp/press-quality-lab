package relay

import (
	"net/http"
	"sort"
	"strings"
)

func recordingMethod(method string) bool {
	if len(method) == 0 || len(method) > 16 {
		return false
	}
	for i := range method {
		if method[i] < 'A' || method[i] > 'Z' {
			return false
		}
	}
	return true
}

// recordingHeadersFit tests the exchange schema before forwarding. Refusals
// can describe a cut header section; exchanges have no such field.
func recordingHeadersFit(headers http.Header, raw []byte) bool {
	count := 0
	if len(raw) > 0 {
		for i, line := range strings.Split(string(raw), "\n") {
			if i == 0 {
				continue
			}
			line = strings.TrimSuffix(line, "\r")
			if line == "" {
				break
			}
			if line[0] == ' ' || line[0] == '\t' {
				continue
			}
			name, _, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			count++
			if len(name) > 256 || count > 256 {
				return false
			}
		}
		return true
	}
	for name, values := range headers {
		count += len(values)
		if len(name) > 256 || count > 256 {
			return false
		}
	}
	return true
}

// A response cut keeps the first 256 headers in lower-case byte order, with
// overlong names omitted. Values of a name retain their received order.
func recordingResponseHeaders(headers http.Header) http.Header {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	out := make(http.Header)
	count := 0
	for _, name := range names {
		if len(name) > 256 {
			continue
		}
		for _, value := range headers[name] {
			if count >= 256 {
				return out
			}
			out.Add(name, value)
			count++
		}
	}
	return out
}
