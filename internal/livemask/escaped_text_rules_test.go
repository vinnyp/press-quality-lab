package livemask

import "testing"

func TestEscapedTextRules(t *testing.T) {
	for _, tt := range []struct{ name, value, raw, want string }{
		{"resolved_hex", "ab", `61\u001b[0m62`, "pqlmasked00000001"},
		{"resolved_ansi", "synthetic&value", `{"v":"synthetic\u0026\u001b[0mvalue"}`, `{"v":"pqlmasked00000001"}`},
		{"resolved_line_end", "??????ab", `{"v":"Pz8/\nPz8/YWI="}`, `{"v":"pqlmasked00000001"}`},
		{"twice_resolved_ansi", "synthetic&value", `{"v":"synthetic\\u0026\\u001b[0mvalue"}`, `{"v":"pqlmasked00000001"}`},
		{"inside_base64_slash", "??????ab", `{"v":"Pz8\/Pz8\/YWI="}`, `{"v":"pqlmasked00000001"}`},
		{"raw_before_ordinal", "synthetic&value", `synthetic\u0026value`, "pqlmasked00000002"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cs := []Credential{{Value: tt.value}}
			if tt.name == "raw_before_ordinal" {
				cs = append(cs, Credential{Value: tt.raw})
			}
			m := New(cs, nil)
			m.Collect(Text{Raw: tt.raw, Body: true})
			if got := m.Finalize().Texts[0]; got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}
func TestEscapedShapePathRemainsText(t *testing.T) {
	control := New(nil, nil)
	control.Collect(Text{Raw: "!ghp_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ!"})
	if got := control.Finalize().Texts[0]; got != "!pqlmasked00000001!" {
		t.Fatalf("plain shape control %q", got)
	}
	const raw = `C:\tgh\u0070_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`
	m := New(nil, nil)
	m.Collect(Text{Raw: raw})
	if got := m.Finalize().Texts[0]; got != raw {
		t.Fatalf("got %q", got)
	}
	if got := ShapeValues(raw); len(got) != 0 {
		t.Fatalf("shapes %q", got)
	}
}
func TestEscapedPerGradeNormalized(t *testing.T) {
	if got := ReplacePerGrade("synthetic&value", []string{"synthetic&value"}); got != "{PER_GRADE}" {
		t.Fatalf("plain control %q", got)
	}
	const raw = `synthetic\u0026value`
	if got := ReplacePerGrade(raw, []string{"synthetic&value"}); got != "{PER_GRADE}" {
		t.Fatalf("got %q", got)
	}
}
func TestEscapedSurrogateWidening(t *testing.T) {
	m := New([]Credential{{Value: "D83D"}}, nil)
	m.Collect(Text{Raw: `{"v":"\uD83D\uDE00"}`, Body: true})
	if got := m.Finalize().Texts[0]; got != `{"v":"pqlmasked00000001"}` {
		t.Fatalf("got %q", got)
	}
}

func TestEscapedCompositePlainSecretMask(t *testing.T) {
	m := New([]Credential{{Value: "u"}, {Value: "??????ab", Secret: true}}, nil)
	m.AddBasic("u", "??????ab")
	const raw = `{"v":"dTo\/Pz8\/Pz9hYg=="}`
	m.Collect(Text{Raw: raw, Body: true})
	if got := m.Finalize().Texts[0]; got != `{"v":"pqlmasked00000002"}` {
		t.Fatalf("got %q", got)
	}
	r := Replay([]Credential{{Value: "u"}, {Value: "??????ab", Secret: true}})
	r.AddBasic("u", "??????ab")
	if got := r.ReplayText(raw); got != `{"v":"pqlmasked00000002"}` {
		t.Fatalf("replay %q", got)
	}
}
func TestEscapedRawPartialBeforeResolvedWhole(t *testing.T) {
	m := New([]Credential{{Value: "0123456789abcdef"}, {Value: "AAA01234567 89abcdefZZZ", Secret: true, Alphabet: "printable"}}, nil)
	m.Collect(Text{Raw: "01234567 89abcdef"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000002" {
		t.Fatalf("got %q", got)
	}
}
func TestEscapedReferenceRemovalReadings(t *testing.T) {
	for _, raw := range []string{`synthetic\u0026\u001b[0mvalue`, `synthetic\\u0026\\u001b[0mvalue`} {
		m := referenceNew([]referenceCredential{{Value: "synthetic&value"}}, nil)
		m.Collect(referenceText{Raw: raw})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
			t.Fatalf("reference %q", got)
		}
		e := New([]Credential{{Value: "synthetic&value"}}, nil)
		e.Collect(Text{Raw: raw})
		if got := e.Finalize().Texts[0]; got != "pqlmasked00000001" {
			t.Fatalf("engine %q", got)
		}
	}
}

func TestEscapedUnchangedRemovalStillRemovesForm(t *testing.T) {
	for _, value := range []string{"abc def&12345", "abc\x1b[0mdef&12345"} {
		for _, raw := range []string{`abcdef\u0026 12345`, `abcdef\u002612345`, `abcdef\\u002612345`} {
			m := New([]Credential{{Value: value}}, nil)
			m.Collect(Text{Raw: raw})
			if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
				t.Fatalf("value %q text %q: got %q", value, raw, got)
			}
			if !m.ScanText(raw) {
				t.Fatalf("scan missed %q in %q", value, raw)
			}
		}
	}
}
