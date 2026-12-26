package livemask

import (
	"github.com/vinnyp/press-quality-lab/internal/credentialtext"
	"strings"
)

// Header preserves received order; maps cannot express QL23's ordinal order.
type Header struct{ Name, Value string }

// HeaderPolicy tells the collector which declared header locations and
// response-credential headers apply. Supplied returns the secret value carried
// by a location, using QL33's credential interpretation, or an empty string.
// Kept contains live.kept_headers; Response selects the response allow-list.
// NotSecretValues identifies learned public parts preserved in computation feeds.
type HeaderPolicy struct {
	Response                            bool
	Declared, ResponseCredentials, Kept []string
	Supplied                            func(name, value string) string
	Values                              func(name, value string) []string
	NotSecretValues                     func(name, value string) []string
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

// KeptHeader reports the shared QL23 retained-header policy.
func KeptHeader(name string, p HeaderPolicy) bool {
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
	m.requireOwner()
	m.learnHeaderValues(h, p)
	name := m.Collect(Text{Raw: h.Name})
	return name, m.Collect(headerText(h, p))
}

func headerText(h Header, p HeaderPolicy) Text {
	t := Text{Raw: h.Value, Header: true}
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
	case !KeptHeader(h.Name, p):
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
	for _, pair := range credentialtext.QueryValues(target[q+1:]) {
		for _, name := range names {
			if pair.Name == name {
				out = append(out, Location{Start: q + 1 + pair.Start, End: q + 1 + pair.End, Value: pair.Value})
				break
			}
		}
	}

	return out
}

// LearnHeader applies the same credential and kept-header policy as collection,
// without adding occurrences. A header that is not kept teaches no value.
func (m *Masker) LearnHeader(h Header, p HeaderPolicy) {
	m.requireOwner()
	m.learnHeaderValues(h, p)
	m.Learn(Text{Raw: h.Name})
	m.Learn(headerText(h, p))
}

// Learn every declared location separately even when its enclosing header is
// replaced whole. Undeclared always-masked headers teach only their whole value.
func (m *Masker) learnHeaderValues(h Header, p HeaderPolicy) {
	if p.Values != nil {
		for _, value := range p.Values(h.Name, h.Value) {
			m.learnForeign(value)
		}
	}
	if p.NotSecretValues != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, value := range p.NotSecretValues(h.Name, h.Value) {
			if m.byValue[value] != nil && !m.secretValues[value] {
				if m.publicValues == nil {
					m.publicValues = map[string]bool{}
				}
				m.publicValues[value] = true
				m.computation = nil
			}
		}
	}

}
