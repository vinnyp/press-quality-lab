package livemask

import (
	"bytes"
	"compress/gzip"
	"reflect"
	"strings"
	"testing"
)

func TestHeadersAndLocations(t *testing.T) {
	rows := []struct {
		name, value string
		policy      HeaderPolicy
		want        string
	}{
		{"Authorization", "Bearer key", HeaderPolicy{}, "pqlmasked00000002"},
		{"Authorization", "Bearer key", HeaderPolicy{Supplied: func(string, string) string { return "key" }}, "pqlmasked00000001"},
		{"Proxy-Authorization", "unknown", HeaderPolicy{}, "pqlmasked00000002"},
		{"Cookie", "a=key; b=other", HeaderPolicy{}, "pqlmasked00000002"},
		{"X-Key", "unknown", HeaderPolicy{Declared: []string{"x-key"}}, "pqlmasked00000002"},
		{"Authorization", "", HeaderPolicy{}, "pqlheader"},
		{"X-Unkept", "common", HeaderPolicy{}, "pqlheader"},
		{"Accept", "key", HeaderPolicy{}, "pqlmasked00000001"},
		{"Location", "key", HeaderPolicy{Response: true}, "pqlmasked00000001"},
		{"X-Keep", "key", HeaderPolicy{Kept: []string{"x-keep"}}, "pqlmasked00000001"},
		{"X-Issued", "issued", HeaderPolicy{Response: true, ResponseCredentials: []string{"x-issued"}}, "pqlmasked00000002"},
		{"Set-Cookie", "sid=issued; Path=/", HeaderPolicy{Response: true}, "sid=pqlmasked00000002; Path=/"},
		{"Set-Cookie", `sid="issued"; Secure`, HeaderPolicy{Response: true}, "sid=pqlmasked00000002; Secure"},
		{"Set-Cookie", "sid=; Secure", HeaderPolicy{Response: true}, "sid=; Secure"},
		{"Set-Cookie", "malformed", HeaderPolicy{Response: true}, "pqlmasked00000002"},
		{"Set-Cookie", "sid=issued; Secure", HeaderPolicy{Response: true, ResponseCredentials: []string{"Set-Cookie"}}, "sid=pqlmasked00000002; Secure"},
	}
	for _, r := range rows {
		t.Run(r.name+"/"+r.value, func(t *testing.T) {
			m := New([]Credential{{Value: "key"}}, nil)
			_, index := m.CollectHeader(Header{r.name, r.value}, r.policy)
			got := m.Finalize().Texts[index]
			if got != r.want {
				t.Fatalf("got %q want %q", got, r.want)
			}
		})
	}
	m := New(nil, nil)
	m.CollectHeader(Header{"X-Unkept", "ordinary"}, HeaderPolicy{})
	m.Collect(Text{Raw: "ordinary"})
	if got := m.Finalize().Texts; !reflect.DeepEqual(got, []string{"X-Unkept", "pqlheader", "ordinary"}) {
		t.Fatal(got)
	}
	for _, raw := range []string{"%61%62", "a+b", "%2561"} {
		m := New(nil, nil)
		m.CollectLocation(raw)
		m.Collect(Text{Raw: raw})
		got := m.Finalize().Texts
		if got[0] != "pqlmasked00000001" {
			t.Fatal(got)
		}
		// A second decode would learn 'a' instead of '%61'.
		if raw == "%2561" && got[1] != "pqlmasked00000001" {
			t.Fatal(got)
		}
	}
}
func TestResponsePartsAndIntervals(t *testing.T) {
	for _, raw := range []string{`"a\u0062"`, `123`, `{"x": 1}`, `null`, `false`} {
		m := New(nil, nil)
		i, err := m.CollectResponsePart(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Finalize().Texts[i]; got != `"pqlmasked00000001"` {
			t.Fatalf("%s: %q", raw, got)
		}
	}
	m := New(nil, nil)
	m.Collect(Text{Raw: `{"x": 123,"echo":"123"}`, Locations: []Location{{Start: 6, End: 9, Value: "123", JSON: true}}})
	if got := m.Finalize().Texts[0]; got != `{"x": "pqlmasked00000001","echo":"pqlmasked00000001"}` {
		t.Fatal(got)
	}
	if _, err := m.CollectResponsePart(`{`); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}
func TestBodyDecoding(t *testing.T) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte("body")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := DecodeBody(b.Bytes(), "gzip")
	if err != nil || string(got) != "body" {
		t.Fatalf("got %q error %v", got, err)
	}
	identity := []byte("body")
	got, err = DecodeBody(identity, "identity")
	if err != nil || string(got) != "body" {
		t.Fatal(string(got), err)
	}
	got[0] = 'x'
	if string(identity) != "body" {
		t.Fatal("mutated input")
	}
	for _, row := range []struct {
		body     []byte
		encoding string
	}{{[]byte("bad"), "gzip"}, {b.Bytes()[:b.Len()-1], "gzip"}, {[]byte("body"), "deflate"}} {
		if _, err := DecodeBody(row.body, row.encoding); err == nil {
			t.Fatalf("accepted %s", row.encoding)
		}
	}
}
func TestShapes(t *testing.T) {
	// Tokens are assembled at runtime, never checked into the repository whole.
	rows := []struct{ prefix, tail, before, after string }{
		{"ghp_", strings.Repeat("a", 36), "g", "a"},
		{"github_pat_", strings.Repeat("b", 22) + "_" + strings.Repeat("c", 59), "g", "a"},
		{"glpat-", strings.Repeat("d", 20), "g", "-"},
		{"xoxb-", "1234567890-" + strings.Repeat("a", 10), "x", "a"},
		{"AKIA", strings.Repeat("A", 16), "A", "A"},
		{"AIza", strings.Repeat("a", 35), "A", "_"},
		{"sk_live_", strings.Repeat("a", 24), "s", "a"},
		{"npm_", strings.Repeat("a", 36), "n", "a"},
		{"-----BEGIN ", "PRIVATE KEY-----", "-", "-"},
	}
	for _, r := range rows {
		t.Run(r.prefix, func(t *testing.T) {
			token := r.prefix + r.tail
			m := New(nil, nil)
			m.Collect(Text{Raw: token})
			if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
				t.Fatal(got)
			}
			before := New(nil, nil)
			before.Collect(Text{Raw: r.before + token})
			if got := before.Finalize().Texts[0]; got != r.before+token {
				t.Fatal("first-element edge", got)
			}
			// Unbounded tails consume another character, so their right-edge guard is
			// tested with a bounded pattern only.
			if !strings.HasPrefix(r.prefix, "xox") && !strings.Contains(r.prefix, "live") {
				after := New(nil, nil)
				after.Collect(Text{Raw: token + r.after})
				if got := after.Finalize().Texts[0]; got != token+r.after {
					t.Fatal("last-element edge", got)
				}
			}
		})
	}
}
