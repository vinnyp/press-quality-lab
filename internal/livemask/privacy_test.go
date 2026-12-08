package livemask

import (
	"strings"
	"testing"
)

func TestNormalizedWhitespaceValues(t *testing.T) {
	for _, name := range []string{"value", "escape_value", "shape", "compact_shape"} {
		t.Run(name, func(t *testing.T) {
			m := New(nil, nil)
			raw := "my\x1b[31m env secret"
			if name == "value" {
				m.AddValue("my env secret")
			}
			if name == "escape_value" {
				m.AddValue("my\x1b[32m env secret")
			}
			if name == "shape" {
				raw = "-----BEGIN\x1b[31m RSA PRIVATE KEY-----"
			}
			if name == "compact_shape" {
				raw = "-----BEGINRSAPRIVATEKEY-----"
			}
			i := m.Collect(Text{Raw: raw})
			r := m.Finalize()
			if r.Texts[i] != "pqlmasked00000001" || m.Scan(r) {
				t.Fatalf("normalized value escaped masking: %q", r.Texts[i])
			}
		})
	}
}
func TestBase64AdjacentPlainSecret(t *testing.T) {
	m := New(nil, nil)
	m.AddValue("12345678")
	m.AddValue("mysecretkey1")
	i := m.Collect(Text{Raw: "WDEyMzQ1Njc4mysecretkey1"})
	r := m.Finalize()
	t.Logf("base64 result %q", r.Texts[i])
	if strings.Contains(r.Texts[i], "mysecretkey1") || m.Scan(r) {
		t.Fatalf("adjacent secret survived: %q", r.Texts[i])
	}
}
func TestSetCookieRequestPolicy(t *testing.T) {
	for _, response := range []bool{false, true} {
		m := New(nil, nil)
		_, i := m.CollectHeader(Header{Name: "Set-Cookie", Value: "name=issued-value; Secure"}, HeaderPolicy{Response: response})
		r := m.Finalize()
		want := "pqlheader"
		if response {
			want = "name=pqlmasked00000001; Secure"
		}
		if r.Texts[i] != want {
			t.Fatalf("response %v: got %q", response, r.Texts[i])
		}
	}
}
