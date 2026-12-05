package relay

import (
	"encoding/json"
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
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a == b {
			return names[i] < names[j]
		}
		return a < b
	})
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

// MarshalJSON writes recorded response names in lower case. The HTTP headers
// remain canonical in memory for net/http's lookups and response processing.
func (r Response) MarshalJSON() ([]byte, error) {
	type plain Response
	out := plain(r)
	names := make([]string, 0, len(r.Headers))
	for name := range r.Headers {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a == b {
			return names[i] < names[j]
		}
		return a < b
	})
	if r.Headers != nil {
		out.Headers = make(http.Header, len(r.Headers))
	}
	for _, name := range names {
		lower := strings.ToLower(name)
		out.Headers[lower] = append(out.Headers[lower], r.Headers[name]...)
	}
	return json.Marshal(out)
}

// UnmarshalJSON restores HTTP lookup semantics when replay reads recorded names.
func (r *Response) UnmarshalJSON(data []byte) error {
	type plain Response
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	names := make([]string, 0, len(decoded.Headers))
	for name := range decoded.Headers {
		names = append(names, name)
	}
	sort.Strings(names)
	headers := decoded.Headers
	if headers != nil {
		decoded.Headers = make(http.Header, len(headers))
	}
	for _, name := range names {
		for _, value := range headers[name] {
			decoded.Headers.Add(name, value)
		}
	}
	*r = Response(decoded)
	return nil
}
