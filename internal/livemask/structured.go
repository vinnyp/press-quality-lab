package livemask

import (
	"strings"
)

// Header preserves received order; maps cannot express QL23's ordinal order.
type Header struct{ Name, Value string }

// HeaderPolicy tells the collector which declared header locations and
// response-credential headers apply. Supplied returns the secret value carried
// by a location, using QL33's credential interpretation, or an empty string.
// Kept contains live.kept_headers; Response selects the response allow-list.
type HeaderPolicy struct {
	Response                            bool
	Declared, ResponseCredentials, Kept []string
	Supplied                            func(name, value string) string
}

func hasName(names []string, name string) bool {
	for _, n := range names {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}
func always(name string, p HeaderPolicy) bool {
	return hasName([]string{"Authorization", "Proxy-Authorization", "Cookie"}, name) || hasName(p.Declared, name)
}
func keep(name string, p HeaderPolicy) bool {
	names := []string{"Accept", "Accept-Encoding", "Content-Encoding", "Content-Length", "Content-Type", "User-Agent"}
	if p.Response {
		names = []string{"Cache-Control", "Content-Encoding", "Content-Length", "Content-Type", "ETag", "Last-Modified", "Link", "Location", "Retry-After", "Vary"}
	}
	return hasName(names, name) || hasName(p.Kept, name) || hasName(p.ResponseCredentials, name)
}

// CollectHeader collects each name and value as separate stored fields. The
// returned indices refer to Result.Texts. Unknown non-kept values never become
// masked values or consume ordinals. Each line is treated independently.
func (m *Masker) CollectHeader(h Header, p HeaderPolicy) (int, int) {
	name := m.Collect(Text{Raw: h.Name})
	return name, m.Collect(headerText(h, p))
}

func headerText(h Header, p HeaderPolicy) Text {
	t := Text{Raw: h.Value}
	switch {
	case always(h.Name, p):
		t.Force = true
		t.Whole = h.Value
		if p.Supplied != nil {
			if secret := p.Supplied(h.Name, h.Value); secret != "" {
				t.Whole = secret
			}
		}
		if h.Value == "" {
			t = Text{Raw: "pqlheader", Placeholder: true}
		}
	case p.Response && strings.EqualFold(h.Name, "Set-Cookie"):
		eq := strings.IndexByte(h.Value, '=')
		if eq < 0 {
			t.Force = true
			t.Whole = h.Value
		} else {
			end := len(h.Value)
			if semi := strings.IndexByte(h.Value[eq+1:], ';'); semi >= 0 {
				end = eq + 1 + semi
			}
			t.Force = true
			t.Whole = h.Value[eq+1 : end]
			t.Prefix = h.Value[:eq+1]
			t.Suffix = h.Value[end:]
		}
	case hasName(p.ResponseCredentials, h.Name):
		t.Force = true
		t.Whole = h.Value
	case !keep(h.Name, p):
		t = Text{Raw: "pqlheader", Placeholder: true}
	}
	return t
}

// QueryLocationSpans retains the target as one text while marking each declared
// query value for whole-location replacement. A plus is never a space.
func QueryLocationSpans(target string, names []string) []Location {
	q := strings.IndexByte(target, '?')
	if q < 0 {
		return nil
	}
	var out []Location
	for start := q + 1; start <= len(target); {
		end := len(target)
		if n := strings.IndexByte(target[start:], '&'); n >= 0 {
			end = start + n
		}
		eq := strings.IndexByte(target[start:end], '=')
		key := target[start:end]
		valueStart := end
		if eq >= 0 {
			key = target[start : start+eq]
			valueStart = start + eq + 1
		}
		for _, name := range names {
			if decodeLocation(key) == name {
				out = append(out, Location{Start: valueStart, End: end, Value: decodeLocation(target[valueStart:end])})
				break
			}
		}
		if end == len(target) {
			break
		}
		start = end + 1
	}
	return out
}

// LearnHeader applies the same credential and kept-header policy as collection,
// without adding occurrences. A header that is not kept teaches no value.
func (m *Masker) LearnHeader(h Header, p HeaderPolicy) {
	m.Learn(Text{Raw: h.Name})
	m.Learn(headerText(h, p))
}
