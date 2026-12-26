package livemask

import (
	"reflect"
	"strings"
	"testing"
)

// QL69: a number inside a larger replacement is not sought everywhere.
func TestJSONQuotedNumberIsNotPropagated(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}, {Value: "12345678\n9"}}, nil)
	m.Collect(Text{Raw: `[12345678]`, Body: true})
	m.Collect(Text{Raw: "12345678\n999", Body: true})
	r := m.Finalize()
	if r.Texts[1] != "\"pqlmasked00000002\"\n\"pqlmasked00000002\"" {
		t.Fatal(r.Texts[1])
	}
}

func TestJSONWhitespaceMatch(t *testing.T) {
	for _, row := range []struct{ raw, want string }{
		{"\n\n\n[1]", "\n\n\n\"pqlmasked00000001\""},
		{"[1]\n\n\n[2]", "[1]\n\n\n[2]"},
	} {
		m := New([]Credential{{Value: "\n\n"}}, nil)
		m.Collect(Text{Raw: row.raw, Body: true})
		if got := m.Finalize().Texts[0]; got != row.want {
			t.Fatalf("%q: got %q want %q", row.raw, got, row.want)
		}
	}
}

// A line's own line feed is not part of it (QL69, row `lines`).
func TestJSONLineFeedStartsMatch(t *testing.T) {
	m := New([]Credential{{Value: "\n[2345678"}}, nil)
	m.Collect(Text{Raw: "[1]\n[23456789]\n[3]", Body: true})
	if got := m.Finalize().Texts[0]; got != "[1]\n\"pqlmasked00000001\"\n[3]" {
		t.Fatalf("got %q", got)
	}
}

// QL23: in an encoded run a mask covers the characters that hold a bit of it.
func TestBase64BitSpans(t *testing.T) {
	for _, row := range []struct {
		name, raw, want string
		values          []string
		spans           []Span
		basic           bool
	}{
		{"offset", `{"a":"eHNlY3JldHZhbHVleQ=="}`, `{"a":"eHBxbG1hc2tlZDAwMDAwMDAxeQ=="}`, []string{"secretvalue"}, []Span{{Start: 7, End: 30}}, false},
		{"adjacent", `{"a":"c2VjcmV0dmFsdWVvdGhlcnZhbHVl"}`, `{"a":"cHFsbWFza2VkMDAwMDAwMDFwcWxtYXNrZWQwMDAwMDAwMg"}`, []string{"secretvalue", "othervalue"}, []Span{{Start: 6, End: 29}, {Start: 29, End: 52}}, false},
		{"offset_padding", `{"a":"eHhzZWNyZXR2YWx1ZQ=="}`, `{"a":"eHhwcWxtYXNrZWQwMDAwMDAwMQ=="}`, []string{"secretvalue"}, []Span{{Start: 8, End: 34}}, false},
		{"whole_padding", `{"a":"c2VjcmV0dmFsdWU="}`, `{"a":"cHFsbWFza2VkMDAwMDAwMDE="}`, []string{"secretvalue"}, []Span{{Start: 6, End: 30}}, false},
		{"basic", `{"a":"WHNvbWV1c2VyOmh1bnRlcjJwYXNzWQ=="}`, `{"a":"WHBxbG1hc2tlZDAwMDAwMDAyOnBxbG1hc2tlZDAwMDAwMDAxWQ=="}`, nil, []Span{{Start: 7, End: 30}, {Start: 31, End: 54}}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			var creds []Credential
			for _, v := range row.values {
				creds = append(creds, Credential{Value: v})
			}
			m := New(creds, nil)
			if row.basic {
				m.AddBasic("someuser", "hunter2pass")
			}
			m.Collect(Text{Raw: row.raw, Body: true})
			r := m.Finalize()
			if r.Texts[0] != row.want {
				t.Fatalf("got %s want %s", r.Texts[0], row.want)
			}
			if !reflect.DeepEqual(r.Written[0], row.spans) {
				t.Fatalf("spans %v want %v", r.Written[0], row.spans)
			}
			if len(r.Masks[0]) != len(row.spans) {
				t.Fatal(r.Masks)
			}
			for i, p := range row.spans {
				if r.Masks[0][i] != (MaskSpan{At: p.Start, Length: p.End - p.Start}) {
					t.Fatal(r.Masks)
				}
			}
			var referenceCreds []referenceCredential
			for _, v := range row.values {
				referenceCreds = append(referenceCreds, referenceCredential{Value: v})
			}
			reference := referenceNew(referenceCreds, nil)
			if row.basic {
				reference.AddBasic("someuser", "hunter2pass")
			}
			reference.Collect(referenceText{Raw: row.raw})
			ref := reference.Finalize()
			if ref.Texts[0] != row.want {
				t.Fatalf("reference text: %s", ref.Texts[0])
			}
			var referenceSpans []Span
			for _, p := range ref.Written[0] {
				referenceSpans = append(referenceSpans, Span(p))
			}
			if !reflect.DeepEqual(referenceSpans, row.spans) {
				t.Fatalf("reference spans %v want %v", referenceSpans, row.spans)
			}
			if m.Scan(r) {
				t.Fatal("scan rejected masks")
			}
			// Scan must ignore precisely these spans, including their boundary sextets.
			probe := New(nil, nil)
			for _, p := range row.spans {
				probe.AddValue(row.want[p.Start:p.End])
			}
			if probe.Scan(Result{Texts: []string{row.want}, Written: [][]Span{row.spans}}) {
				t.Fatal("scan read a mask span")
			}
			probe.AddValue(row.want[6:])
			if !probe.Scan(Result{Texts: []string{row.want}, Written: [][]Span{row.spans}}) {
				t.Fatal("scan ignored bytes outside masks")
			}
		})
	}
}

// QL23: the not-secret part of a composite form is no span the engine replaced.
func TestBasicExcludedUserSpan(t *testing.T) {
	m := New(nil, nil)
	m.AddBasic("someuser", "hunter2pass")
	got, spans := m.transformSelected(`{"a":"WHNvbWV1c2VyOmh1bnRlcjJwYXNzWQ=="}`, false, nil, map[string]bool{"someuser": true})
	if got != `{"a":"WHNvbWV1c2VyOnBxbG1hc2tlZDAwMDAwMDAxWQ=="}` || !reflect.DeepEqual(spans, []Span{{Start: 19, End: 42}}) {
		t.Fatalf("%s %v", got, spans)
	}
}

// QL69: a replacement grows until the body parses again.
func TestJSONGrowthDirect(t *testing.T) {
	for _, raw := range []string{`{"outer":{"inner":1}}`, "[0]\n{\"outer\":{\"inner\":1}}\n[2]"} {
		b := bodyJSON(raw)
		at := strings.Index(raw, `"inner"`)
		node := b.containing(at, at+7)
		v := &value{text: "synthetic", ordinal: 1}
		// Losing a member name's quotes invalidates its containing object.
		edits := []maskEdit{{start: at, end: at + 7, replacement: "broken", node: node, first: candidate{v: v}}}
		one, changed := b.grow(raw, edits)
		if !changed {
			t.Fatal("did not grow")
		}
		text, _ := writeMaskEdits(raw, one)
		want := strings.Replace(raw, `{"inner":1}`, `"pqlmasked00000001"`, 1)
		if text != want {
			t.Fatalf("one level: %s want %s", text, want)
		}
		// Force the intermediate replacement to be invalid to exercise growth to root.
		one[0].replacement = "broken"
		two, changed := b.grow(raw, one)
		if !changed {
			t.Fatal("did not grow to root")
		}
		text, _ = writeMaskEdits(raw, two)
		want = strings.Replace(raw, `{"outer":{"inner":1}}`, `"pqlmasked00000001"`, 1)
		if text != want {
			t.Fatalf("top: %s want %s", text, want)
		}
	}
}

func boundedJSONWork(t *testing.T, b *jsonBody, limit int) {
	t.Helper()
	work := 0
	b.work = func() {
		work++
		if work > limit {
			t.Fatalf("JSON work exceeded %d", limit)
		}
	}
}

func TestJSONCrossLineWork(t *testing.T) {
	raw := strings.Repeat("[1]\n", 100000)
	b := bodyJSON(raw)
	boundedJSONWork(t, b, 1000000)
	for i := 0; i < 100000; i += 2 {
		edits := b.adjust(raw, maskEdit{start: i*4 + 2, end: i*4 + 5, first: candidate{v: &value{ordinal: 1}}})
		if len(edits) != 2 {
			t.Fatal(len(edits))
		}
	}
}

func TestJSONEscapeWork(t *testing.T) {
	for _, row := range []struct {
		name, match string
		kind        int
	}{
		{"plain", "plainmatch", 0},
		{"base64", "c2VjcmV0dmFsdWU=", 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			raw := `"` + strings.Repeat(`\n`+row.match, 100000) + `"`
			b := bodyJSON(raw)
			boundedJSONWork(t, b, 1000000)
			for i := 0; i < 100000; i++ {
				at := 3 + i*(len(row.match)+2)
				c := candidate{start: at, end: at + len(row.match), v: &value{ordinal: 1}}
				c.f.kind = row.kind
				got := b.adjust(raw, maskEdit{start: c.start, end: c.end, first: c})
				if len(got) != 1 || got[0].start != at || got[0].end != c.end {
					t.Fatal(got)
				}
				if row.kind != 0 {
					lo, hi, ok := b.base64Bounds(c)
					if !ok || lo != at || hi != c.end {
						t.Fatalf("bounds %d %d %v", lo, hi, ok)
					}
				}
			}
		})
	}
}

func TestJSONNumberLocationWork(t *testing.T) {
	raw := `[` + strings.Repeat("12345678,", 99999) + `12345678]`
	b := bodyJSON(raw)
	boundedJSONWork(t, b, 1000000)
	var locations []Location
	// Deliberately reverse the declarations. Half cover numbers; the other
	// half cover separators and must leave their neighboring numbers alone.
	for i := 99999; i >= 0; i-- {
		start := 9 + i*9
		if i%2 == 0 {
			start = 1 + i*9
		}
		locations = append(locations, Location{Start: start, End: start + 1})
	}
	numbers := map[string]*numberMask{"12345678e0": {sought: true}}
	got := propagateNumbers(Text{Raw: raw, Body: true, Locations: locations}, b, nil, numbers)
	if len(got) != 50000 || got[0].start != 10 || got[49999].start != 899992 {
		t.Fatalf("unblocked sites: %d", len(got))
	}
}

func TestJSONGrowthWork(t *testing.T) {
	raw := strings.Repeat("[1]\n", 100000)
	b := bodyJSON(raw)
	boundedJSONWork(t, b, 1000000)
	var edits []maskEdit
	for i := 0; i < 100000; i++ {
		edits = append(edits, maskEdit{start: i*4 + 1, end: i*4 + 2, node: i*2 + 1, replacement: "2", first: candidate{v: &value{ordinal: 1}}})
	}
	edits[50000].replacement = "broken"
	got, changed := b.grow(raw, edits)
	if !changed || got[50000].start != 200000 || got[50000].end != 200003 || got[50000].replacement != `"pqlmasked00000001"` {
		t.Fatal("failing line was not grown")
	}
	if got[0].replacement != "2" || got[99999].replacement != "2" {
		t.Fatal("valid lines changed")
	}
}
