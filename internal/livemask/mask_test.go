package livemask

import (
	"reflect"
	"testing"
)

func TestForms(t *testing.T) {
	rows := []struct {
		value string
		index int
		want  string
	}{
		{"a /", 0, "a /"}, {"a /", 1, "YSAv"}, {"a /", 2, "YSAv"}, {"a /", 3, "YSAv"}, {"a /", 4, "YSAv"},
		{"a /", 5, "61202f"}, {"a /", 6, "61202F"}, {"a /", 7, "%61%20%2F"}, {"a /", 8, "%61%20%2f"},
		{"a /", 9, "a%20%2F"}, {"a /", 10, "a%20%2f"}, {"a /", 11, "a+%2F"}, {"a /", 12, "a+%2f"},
		{"a /", 13, `\u0061\u0020\u002F`}, {"a /", 14, `\u0061\u0020\u002f`}, {"a /", 15, `a \/`},
		{"😀", 13, `\uD83D\uDE00`}, {"😀", 14, `\ud83d\ude00`},
		{"abcdefgh", 16, "YWJjZGVmZ2"}, {"abcdefgh", 17, "FiY2RlZmdo"}, {"abcdefgh", 18, "hYmNkZWZna"},
	}
	for _, r := range rows {
		t.Run(r.want, func(t *testing.T) {
			got := EncodeForms(r.value)
			if got[r.index].Text != r.want {
				t.Fatalf("got %q want %q", got[r.index].Text, r.want)
			}
		})
	}
	if got := len(EncodeForms("1234567")); got != 16 {
		t.Fatalf("short offset forms: %d", got)
	}
	if got := len(EncodeForms("12345678")); got != 22 {
		t.Fatalf("offset forms: %d", got)
	}
}
func TestMaskRules(t *testing.T) {
	rows := []struct{ name, value, input, want string }{
		{"plain variable length", "abc", "x abc z", "x pqlmasked00000001 z"},
		{"hex lower", "abc", "616263", "70716c6d61736b65643030303030303031"},
		{"hex upper", "abc", "616263", "70716c6d61736b65643030303030303031"},
		{"percent whole", "abc", "%61%62%63", "%70%71%6C%6D%61%73%6B%65%64%30%30%30%30%30%30%30%31"},
		{"partial percent", "a /", "a%20%2F", "pqlmasked00000001"},
		{"partial plus", "a /", "a+%2f", "pqlmasked00000001"},
		{"json units", "abc", `\u0061\u0062\u0063`, `\u0070\u0071\u006C\u006D\u0061\u0073\u006B\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0030\u0031`},
		{"json slash", "a/b", `a\/b`, "pqlmasked00000001"},
		{"compacted value beside base64", "a b", "abYWJj", "pqlmasked00000001YWJj"},
		{"whitespace normalized", "abc", "a \tb\nc", "pqlmasked00000001"},
		{"ANSI normalized", "abc", "a\x1b[31mb\x1b[0mc", "pqlmasked00000001"},
		{"ANSI incomplete", "ab", "a\x1b[\nb", "pqlmasked00000001"},
		{"closed forms", "abc", "%61bc", "%61bc"},
		{"base64 exact tie", "abc", "YWJj", "cHFsbWFza2VkMDAwMDAwMDE="},
		{"base64 full", "abcdefgh", "YWJjZGVmZ2g=", "cHFsbWFza2VkMDAwMDAwMDE="},
		{"base64 unpadded", "abcdefgh", "YWJjZGVmZ2g", "cHFsbWFza2VkMDAwMDAwMDE"},
		{"base64 inside longer run offset1", "abcdefgh", "eGFiY2RlZmdoeQ==", "eHBxbG1hc2tlZDAwMDAwMDAxeQ=="},
		{"base64 inside longer run offset2", "abcdefgh", "eHhhYmNkZWZnaHk=", "eHhwcWxtYXNrZWQwMDAwMDAwMXk="},
		{"base64 offset false border", "abcdefgh", "FiY2RlZmdo", "pqlmasked00000001"},
		{"normalized base64", "abcdefgh", "YWJj\r\nZGVmZ2g=", "pqlmasked00000001"},
		{"free text not whole headers", "abc", "Authorization: abc rest", "Authorization: pqlmasked00000001 rest"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			m := New([]Credential{{Value: r.value}}, nil)
			m.Collect(Text{Raw: r.input})
			out := m.Finalize()
			if out.Texts[0] != r.want {
				t.Fatalf("got %q want %q", out.Texts[0], r.want)
			}
			if m.Scan(out) {
				t.Fatal("confirm scan found residual value")
			}
		})
	}
}
func TestOrdinalRules(t *testing.T) {
	m := New([]Credential{{Value: "first", Bad: []string{"first", "bad-key"}}, {Value: "first"}, {Value: "third", Bad: []string{"other-bad"}}}, nil)
	m.Collect(Text{Raw: "other-bad bad-key third first"})
	if got := m.Finalize().Texts; !reflect.DeepEqual(got, []string{"pqlmasked00000004 pqlmasked00000003 pqlmasked00000002 pqlmasked00000001"}) {
		t.Fatal(got)
	}
	// The value discovered last occurs first; the registration order is irrelevant.
	late := New(nil, nil)
	late.Collect(Text{Raw: "late then early"})
	late.AddValue("early")
	late.AddValue("late")
	if got := late.Finalize().Texts[0]; got != "pqlmasked00000001 then pqlmasked00000002" {
		t.Fatal(got)
	}
	late.AddValue("then")
	if got := late.Finalize().Texts[0]; got != "pqlmasked00000001 pqlmasked00000002 pqlmasked00000003" {
		t.Fatal(got)
	}
}
func TestLeftmostLongestAndTies(t *testing.T) {
	rows := []struct {
		name        string
		values      []string
		input, want string
	}{
		{"longest", []string{"abc", "abcdef"}, "abcdef abc", "pqlmasked00000002 pqlmasked00000001"},
		{"leftmost", []string{"abcd", "bcdef"}, "abcdef", "pqlmasked00000001ef"},
		{"lower ordinal", []string{"6162", "ab"}, "6162", "pqlmasked00000001"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			var cs []Credential
			for _, v := range r.values {
				cs = append(cs, Credential{Value: v})
			}
			m := New(cs, nil)
			m.Collect(Text{Raw: r.input})
			if got := m.Finalize().Texts[0]; got != r.want {
				t.Fatalf("got %q want %q", got, r.want)
			}
		})
	}
	m := New(nil, nil)
	m.AddValue("ab")
	m.AddValue("6162")
	m.Collect(Text{Raw: "6162 ab"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001 pqlmasked00000002" {
		t.Fatal(got)
	}
}
func TestTieAfterEarlierOccurrence(t *testing.T) {
	m := New(nil, nil)
	m.AddValue("ab")
	m.AddValue("6162")
	m.Collect(Text{Raw: "ab 6162"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001 70716c6d61736b65643030303030303031" {
		t.Fatal(got)
	}
}
func TestPartialRuns(t *testing.T) {
	rows := []struct{ name, value, prefix, alphabet, input, want string }{
		{"16 hex chars 64 bits", "0123456789abcdefZZ", "", "hex-lower", "0123456789abcdef", "pqlmasked00000001"},
		{"15 chars refused", "0123456789abcdefZZ", "", "hex-lower", "0123456789abcde", "0123456789abcde"},
		{"prefix bits excluded", "prefix0123456789abcdef", "prefix", "hex-lower", "prefix0123456789", "prefix0123456789"},
		{"printable predictable excluded", "header.claims.abcdefghijklmnop", "", "printable", "header.claims.abcd", "header.claims.abcd"},
		{"printable signature", "header.claims.abcdefghijklmnop", "", "printable", "abcdefghijklmnop", "pqlmasked00000001"},
		{"digits 64 bit floor", "12345678901234567890TAIL", "", "digits", "1234567890123456789", "1234567890123456789"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			m := New([]Credential{{Value: r.value, Secret: true, Prefix: r.prefix, Alphabet: r.alphabet}}, nil)
			m.Collect(Text{Raw: r.input})
			if got := m.Finalize().Texts[0]; got != r.want {
				t.Fatalf("got %q want %q", got, r.want)
			}
		})
	}
}
func TestLiveAndTextBoundaries(t *testing.T) {
	m := New([]Credential{{Value: "é/"}}, nil)
	if got := m.Live("before é/ after"); got != "before ** after" {
		t.Fatal(got)
	}
	if got := m.Live("é \n/"); got != "****" {
		t.Fatal(got)
	}
	split := New([]Credential{{Value: "abcdef"}}, nil)
	split.Collect(Text{Raw: "abc"})
	split.Collect(Text{Raw: "def"})
	if got := split.Finalize().Texts; !reflect.DeepEqual(got, []string{"abc", "def"}) {
		t.Fatal(got)
	}
}
func TestEnvironmentAndScan(t *testing.T) {
	m := New(nil, []string{"1234567", "abcdefgh"})
	m.Collect(Text{Raw: "1234567 abcdefgh"})
	out := m.Finalize()
	if out.Texts[0] != "1234567 pqlmasked00000001" {
		t.Fatal(out.Texts)
	}
	if m.Scan(out) {
		t.Fatal("masked result failed confirm")
	}
	if !m.Scan(Result{Texts: []string{"a b c d e f g h"}}) {
		t.Fatal("normalized leak missed")
	}
	// Only generated masks are exempt, never a coincidental mask-looking string.
	short := New([]Credential{{Value: "pql"}}, nil)
	short.Collect(Text{Raw: "pql"})
	result := short.Finalize()
	if short.Scan(result) {
		t.Fatal("generated mask not exempt")
	}
	if !short.Scan(Result{Texts: []string{"pqlmasked00000001"}}) {
		t.Fatal("unwritten mask exempted")
	}
	if short.Scan(Result{Texts: []string{"safe"}}) {
		t.Fatal("clean control")
	}
	if !m.ScanText("YWJjZGVmZ2g=") {
		t.Fatal("raw scan")
	}
	if m.ScanText("%61bcdefgh") {
		t.Fatal("scan expanded closed forms")
	}
}
func TestBasicComposite(t *testing.T) {
	m := New([]Credential{{Value: "u"}, {Value: "p", Bad: []string{"q"}}}, nil)
	m.AddBasic("u", "p", "q")
	m.Collect(Text{Raw: "dTpw dTpx"})
	got := m.Finalize().Texts[0]
	want := "cHFsbWFza2VkMDAwMDAwMDE6cHFsbWFza2VkMDAwMDAwMDI= cHFsbWFza2VkMDAwMDAwMDE6cHFsbWFza2VkMDAwMDAwMDM="
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
