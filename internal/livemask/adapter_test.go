package livemask

import (
	"testing"
)

var _ interface{ Text([]byte) []byte } = (*Adapter)(nil)

func TestPlaceholderAndKeptOrder(t *testing.T) {
	m := New([]Credential{{Value: "pql"}}, nil)
	m.CollectHeader(Header{"X-Other", "value"}, HeaderPolicy{})
	out := m.Finalize()
	if out.Texts[1] != "pqlheader" || m.Scan(out) {
		t.Fatal(out)
	}
	m = New(nil, nil)
	m.CollectHeader(Header{"Set-Cookie", "sid=issued; note=other"}, HeaderPolicy{Response: true})
	m.AddValue("other")
	if got := m.Finalize().Texts[1]; got != "sid=pqlmasked00000001; note=pqlmasked00000002" {
		t.Fatal(got)
	}
}
