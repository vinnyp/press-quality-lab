package livemask

import (
	"testing"
)

func TestJSONResolvedMatches(t *testing.T) {
	for _, tt := range []struct{ name, value, raw, want string }{
		{"ampersand", "synthetic&value", `synthetic\u0026value`, "pqlmasked00000001"},
		{"hex_lower", "synthetic>value", `synthetic\u003evalue`, "pqlmasked00000001"},
		{"hex_upper", "synthetic>value", `synthetic\u003Evalue`, "pqlmasked00000001"},
		{"quote", "synthetic\"value", `synthetic\"value`, "pqlmasked00000001"},
		{"newline", "synthetic\nvalue", `synthetic\nvalue`, "pqlmasked00000001"},
		{"pair", "synthetic😀value", `synthetic\uD83D\uDE00value`, "pqlmasked00000001"},
		{"twice", "synthetic&value", `synthetic\\u0026value`, "pqlmasked00000001"},
		{"three_partial", "synthetic&value", `synthetic\\\\u0026value`, `synthetic\\\\u0026value`},
		{"three_whole", "ab", `\\\\u0061\\\\u0062`, "pqlmasked00000001"},
		{"surrogate_kept", `synthetic\uD800value`, `synthetic\uD800value`, "pqlmasked00000001"},
		{"unknown_kept", `synthetic\xvalue`, `synthetic\xvalue`, "pqlmasked00000001"},
		{"base64_slash", "??????ab", `Pz8\/Pz8\/YWI=`, "pqlmasked00000001"},
		{"member", "synthetic&value", `{"synthetic\u0026value":1}`, `{"pqlmasked00000001":1}`},
		{"json_in_string", "synthetic&value", `{"inner":"{\"v\":\"synthetic\\u0026value\"}"}`, `{"inner":"{\"v\":\"pqlmasked00000001\"}"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := New([]Credential{{Value: tt.value}}, nil)
			m.Collect(Text{Raw: tt.raw})
			got := m.Finalize()
			if got.Texts[0] != tt.want {
				t.Fatalf("got %q want %q", got.Texts[0], tt.want)
			}
			if m.Scan(got) {
				t.Fatal("masked text failed confirm scan")
			}
			if tt.name != "three_partial" && !m.ScanText(tt.raw) {
				t.Fatal("raw scan missed match")
			}
		})
	}
}

func TestJSONResolvedOriginalSpan(t *testing.T) {
	for _, tt := range []struct{ name, value, raw, want string }{
		{"escape_at_end", "synthetic&", `synthetic\u0026!`, "pqlmasked00000001!"},
		{"pair_at_end", "synthetic😀", `synthetic\ud83d\ude00!`, "pqlmasked00000001!"},
		{"twice_at_end", "synthetic&", `synthetic\\u0026!`, "pqlmasked00000001!"},
		{"unchanged_form_wins", "ab", `\u0061\u0062`, `\u0070\u0071\u006C\u006D\u0061\u0073\u006B\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0030\u0031`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := New([]Credential{{Value: tt.value}}, nil)
			m.Collect(Text{Raw: tt.raw})
			if got := m.Finalize().Texts[0]; got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
	m := New([]Credential{{Value: "synthetic&value"}}, nil)
	if got := m.Live(`x synthetic\u0026value!`); got != "x ********************!" {
		t.Fatal(got)
	}
	m = New([]Credential{{Value: "prefix01234567&9abcdefSUFFIX", Secret: true, Alphabet: "printable"}}, nil)
	m.Collect(Text{Raw: `01234567\u00269abcdef`})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
		t.Fatal(got)
	}
}

func TestJSONResolvedShapeReadings(t *testing.T) {
	for _, tt := range []struct{ name, raw, want, shape string }{
		{"escaped_shape", `glpat-` + `abcdefghij\u006Blmnopqrst`, `glpat-` + `abcdefghij\u006Blmnopqrst`, ""},
		{"path_boundary", `C:\tghp_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`, `C:\tpqlmasked00000001`, "ghp_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"},
		{"npm_boundary", `\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`, `\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`, ""},
		{"removed_whitespace", "ghp_abcdefghijklmnopqr stuvwxyzABCDEFGHIJ", "pqlmasked00000001", "ghp_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ShapeValues(tt.raw)
			if tt.shape == "" && len(got) != 0 || tt.shape != "" && (len(got) != 1 || got[0] != tt.shape) {
				t.Fatalf("shapes %q", got)
			}
			m := New(nil, nil)
			m.Collect(Text{Raw: tt.raw})
			if got := m.Finalize().Texts[0]; got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestJSONResolvedCredentialLocations(t *testing.T) {
	for _, tt := range []struct{ value, raw, want string }{
		{"synthetic&session", `{"echo":"synthetic\u0026session"}`, `{"echo":"pqlmasked00000001"}`},
		{"a&b", `{"echo":"a\u0026b"}`, `{"echo":"a\u0026b"}`},
	} {
		m := New(nil, nil)
		m.LimitLearned(4096, 256<<10)
		header := Header{"X-Issued", tt.value}
		policy := HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}}
		m.LearnHeader(header, policy)
		m.CollectHeader(header, policy)
		i := m.Collect(Text{Raw: tt.raw, Body: true})
		if got := m.Finalize().Texts[i]; got != tt.want {
			t.Fatal(got)
		}
	}
}

func TestJSONResolvedReference(t *testing.T) {
	for _, tt := range []struct{ value, raw, want string }{
		{"synthetic&value", `synthetic\u0026value`, "pqlmasked00000001"},
		{"synthetic&value", `synthetic\\u0026value`, "pqlmasked00000001"},
		{"synthetic&value", `synthetic\\\\u0026value`, `synthetic\\\\u0026value`},
		{"ab", `\\\\u0061\\\\u0062`, "pqlmasked00000001"},
		{"synthetic😀", `synthetic\ud83d\ude00!`, "pqlmasked00000001!"},
		{"synthetic\nvalue", `synthetic\nvalue`, "pqlmasked00000001"},
	} {
		m := referenceNew([]referenceCredential{{Value: tt.value}}, nil)
		m.Collect(referenceText{Raw: tt.raw})
		got := m.Finalize().Texts[0]
		if got != tt.want {
			t.Fatalf("reference(%q): %q want %q", tt.raw, got, tt.want)
		}
		engine := New([]Credential{{Value: tt.value}}, nil)
		engine.Collect(Text{Raw: tt.raw})
		if engine.Finalize().Texts[0] != got {
			t.Fatal("differential disagreement")
		}
	}
}

func TestJSONResolvedSearchReadings(t *testing.T) {
	m := New([]Credential{{Value: "synthetic&value"}}, nil)
	raw := `synthetic\u0026value`
	if !m.Scan(Result{Texts: []string{raw}}) {
		t.Fatal("prekeep scan missed resolved text")
	}
	if m.Scan(Result{Texts: []string{raw}, Written: [][]Span{{{Start: 0, End: len(raw)}}}}) {
		t.Fatal("generated span exemption lost")
	}
}

func TestJSONResolvedPatternsStayUnchanged(t *testing.T) {
	for _, tt := range []struct{ value, raw, want string }{
		{`synthetic\nvalue`, `synthetic\\nvalue`, "pqlmasked00000001"},
		{"synthetic value", `synthetic\u0020value`, "pqlmasked00000001"},
	} {
		m := New([]Credential{{Value: tt.value}}, nil)
		m.Collect(Text{Raw: tt.raw})
		if got := m.Finalize().Texts[0]; got != tt.want {
			t.Fatal(got)
		}
	}
	m := New(nil, nil)
	m.LimitLearned(1, 8)
	m.AddValue("already_learned")
	m.Collect(Text{Raw: `-----BEGIN` + `\u0020PRIVATE KEY-----`})
	if got := m.Finalize().Texts[0]; got != `-----BEGIN`+`\u0020PRIVATE KEY-----` {
		t.Fatal(got)
	}
}

func TestJSONResolvedJSONBodies(t *testing.T) {
	for _, tt := range []struct{ value, raw, want string }{
		{"synthetic&", `{"v":"synthetic\u0026tail"}`, `{"v":"pqlmasked00000001tail"}`},
		{"synthetic\"", `{"v":"synthetic\"tail"}`, `{"v":"pqlmasked00000001tail"}`},
		{"synthetic😀", `{"v":"synthetic\ud83d\ude00tail"}`, `{"v":"pqlmasked00000001tail"}`},
		{"synthetic&value", `{"synthetic\u0026value":1}`, `{"pqlmasked00000001":1}`},
		{"synthetic&value", `{"inner":"{\"v\":\"synthetic\\u0026value\"}"}`, `{"inner":"{\"v\":\"pqlmasked00000001\"}"}`},
	} {
		m := New([]Credential{{Value: tt.value}}, nil)
		m.Collect(Text{Raw: tt.raw, Body: true})
		r := m.Finalize()
		if r.Texts[0] != tt.want || m.Scan(r) {
			t.Fatalf("got %q want %q", r.Texts[0], tt.want)
		}
	}
}
