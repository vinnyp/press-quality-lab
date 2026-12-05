package livemask

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestDeclaredSpanOwnsReplacement(t *testing.T) {
	m := New([]Credential{{Value: `"ab"suffix`}}, nil)
	m.Collect(Text{Raw: `"ab"suffix`, Locations: []Location{{Start: 0, End: 4, Value: "ab", JSON: true}}})
	if got := m.Finalize().Texts[0]; got != `"pqlmasked00000002"suffix` {
		t.Fatal(got)
	}
}

func TestFreshShapeScan(t *testing.T) {
	raw := "ghp_" + strings.Repeat("a", 36)
	m := New(nil, nil)
	if !m.ScanText(raw) || !m.Scan(Result{Texts: []string{raw}}) {
		t.Fatal("fresh shape missed")
	}
	if m.ScanText("g" + raw) {
		t.Fatal("shape boundary ignored")
	}
	m.AddValue("later")
	m.Collect(Text{Raw: "later"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
		t.Fatal("scan changed ordinal", got)
	}
}

func TestNonJSONResponseNamesNothing(t *testing.T) {
	for _, raw := range []string{"plain body", `{} {}`, `{"token":`} {
		m := New(nil, nil)
		refs, err := m.CollectMessage(Message{Body: []byte(raw)}, HeaderPolicy{Response: true}, nil, []string{"/token"})
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Finalize().Texts[refs.Body]; got != raw {
			t.Fatal(got)
		}
	}
}

func TestLocationDecodingEverywhere(t *testing.T) {
	rows := []struct{ raw, echo, want string }{
		{"%61b", "ab", "pqlmasked00000001"},
		{"a+b", "a b", "a b"},
		{"%2561", "a", "a"},
	}
	for _, r := range rows {
		t.Run(r.raw, func(t *testing.T) {
			m := New(nil, nil)
			m.CollectLocation(r.raw)
			m.Collect(Text{Raw: r.echo})
			if got := m.Finalize().Texts; !reflect.DeepEqual(got, []string{"pqlmasked00000001", r.want}) {
				t.Fatal(got)
			}
		})
	}
}

func TestExtraCanaryAndWholePartialTie(t *testing.T) {
	m := New([]Credential{{Value: "original-key", Secret: true, Extra: []string{"0123456789abcdefZZ"}, Alphabet: "hex-lower"}}, nil)
	m.Collect(Text{Raw: "0123456789abcdef"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000002" {
		t.Fatal(got)
	}
	m = New([]Credential{{Value: "0123456789abcdefZZ", Secret: true, Alphabet: "hex-lower"}, {Value: "0123456789abcdef"}}, nil)
	m.Collect(Text{Raw: "0123456789abcdef"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000002" {
		t.Fatal("whole before partial", got)
	}
}

func TestKeptFieldOrderAndLateHeader(t *testing.T) {
	m := New(nil, nil)
	m.AddValue("target")
	m.AddValue("Header-Name")
	m.AddValue("header-value")
	m.AddValue("request-body")
	m.AddValue("response-body")
	_, err := m.CollectMessage(Message{Target: "target", Headers: []Header{{"Header-Name", "header-value"}}, Body: []byte("request-body")}, HeaderPolicy{Kept: []string{"Header-Name"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.CollectMessage(Message{Headers: []Header{{"X-Issued", "issued"}}, Body: []byte("response-body")}, HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Finalize().Texts; !reflect.DeepEqual(got, []string{"pqlmasked00000001", "pqlmasked00000002", "pqlmasked00000003", "pqlmasked00000004", "X-Issued", "pqlmasked00000005", "pqlmasked00000006"}) {
		t.Fatal(got)
	}
}

func TestMaskBeforeCutAndLateLiveOutput(t *testing.T) {
	m := New(nil, nil)
	if got := m.Live("issued"); got != "issued" {
		t.Fatal(got)
	}
	m.Collect(Text{Raw: "issued tail"})
	m.AddValue("issued")
	if got := m.Finalize().Texts[0][:4]; got != "pqlm" {
		t.Fatal(got)
	}
	if got := m.Live("issued"); got != "******" {
		t.Fatal(got)
	}
}

func TestBase64InvalidRunFallback(t *testing.T) {
	m := New([]Credential{{Value: "abcdefgh"}}, nil)
	m.Collect(Text{Raw: "YWJjZGVmZ2g==="})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001==" {
		t.Fatal(got)
	}
}

func TestDistinctBase64AlphabetsAndOffsets(t *testing.T) {
	// The bytes are UTF-8; U+FFFF produces '/' in the standard alphabet.
	rows := []struct{ input, want string }{
		{"77+/YWJjZGVmZ2g=", "cHFsbWFza2VkMDAwMDAwMDE="},
		{"77-_YWJjZGVmZ2g=", "cHFsbWFza2VkMDAwMDAwMDE="},
		{"77-_YWJjZGVmZ2g", "cHFsbWFza2VkMDAwMDAwMDE"},
		{"eO+/v2FiY2RlZmdoeQ==", "eHBxbG1hc2tlZDAwMDAwMDAxeQ=="},
		{"eHjvv79hYmNkZWZnaHk=", "eHhwcWxtYXNrZWQwMDAwMDAwMXk="},
	}
	for _, r := range rows {
		t.Run(r.input, func(t *testing.T) {
			m := New([]Credential{{Value: "\uffffabcdefgh"}}, nil)
			m.Collect(Text{Raw: r.input})
			if got := m.Finalize().Texts[0]; got != r.want {
				t.Fatal(got)
			}
		})
	}
}

func TestUnnumberedPartialLexicalTie(t *testing.T) {
	m := New(nil, nil)
	m.AddSecret("0123456789abcdefZ", "", "hex-lower")
	m.AddSecret("0123456789abcdefA", "", "hex-lower")
	m.Collect(Text{Raw: "0123456789abcdef 0123456789abcdefZ 0123456789abcdefA"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001 pqlmasked00000002 pqlmasked00000001" {
		t.Fatal(got)
	}
}

func TestPartialAlphabetBitCounts(t *testing.T) {
	rows := []struct{ alphabet, input, want string }{
		{"alnum", "abcdefghijklmnop", "pqlmasked00000001"},
		{"alnum-lower", "abcdefghijklmnop", "pqlmasked00000001"},
		{"hex-upper", "0123456789ABCDEF", "pqlmasked00000001"},
		{"base64", "abcdefghijklmnop", "pqlmasked00000001"},
		{"base64url", "abcdefghijklmnop", "pqlmasked00000001"},
		{"printable", "abcdefghijklmnop", "pqlmasked00000001"},
		{"digits", "12345678901234567890", "pqlmasked00000001"},
		{"digits", "1234567890123456789", "1234567890123456789"},
	}
	for _, r := range rows {
		t.Run(r.alphabet+r.input, func(t *testing.T) {
			m := New([]Credential{{Value: r.input + "Z", Secret: true, Alphabet: r.alphabet}}, nil)
			m.Collect(Text{Raw: r.input})
			if got := m.Finalize().Texts[0]; got != r.want {
				t.Fatal(got)
			}
		})
	}
}

func TestAllFormSpellings(t *testing.T) {
	rows := []struct {
		value string
		index int
		want  string
	}{
		{"\uffffabcdefgh", 19, "77-_YWJjZGVmZ2"},
		{"\uffffabcdefgh", 20, "-_v2FiY2RlZmdo"},
		{"\uffffabcdefgh", 21, "vv79hYmNkZWZna"},
		{"\uffff", 1, "77+/"}, {"\uffff", 3, "77-_"},
		{"\uffff!", 1, "77+/IQ=="}, {"\uffff!", 2, "77+/IQ"},
		{"\uffff!", 3, "77-_IQ=="}, {"\uffff!", 4, "77-_IQ"},
	}
	for _, r := range rows {
		t.Run(r.want, func(t *testing.T) {
			if got := EncodeForms(r.value)[r.index].Text; got != r.want {
				t.Fatalf("got %q want %q", got, r.want)
			}
		})
	}
}

func TestPartialMinimumIndependentOfEntropy(t *testing.T) {
	m := New([]Credential{{Value: "abcdefghijklmnopZ", Secret: true, Alphabet: "base64"}}, nil)
	m.Collect(Text{Raw: "abcdefghijklmno"})
	if got := m.Finalize().Texts[0]; got != "abcdefghijklmno" {
		t.Fatal(got)
	}
}

func TestCookieQuotedValueSoughtEverywhere(t *testing.T) {
	m := New(nil, nil)
	m.CollectHeader(Header{"Set-Cookie", `sid="issued"; Secure`}, HeaderPolicy{Response: true})
	m.Collect(Text{Raw: `issued "issued"`})
	if got := m.Finalize().Texts[2]; got != `issued pqlmasked00000001` {
		t.Fatal(got)
	}
}

func TestFreshNormalizedShape(t *testing.T) {
	raw := "ghp_" + strings.Repeat("a", 18) + "\x1b[31m " + strings.Repeat("a", 18)
	m := New(nil, nil)
	if !m.ScanText(raw) {
		t.Fatal("normalized shape missed")
	}
	m.Collect(Text{Raw: raw})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
		t.Fatal(got)
	}
}

func TestUnnumberedPlainBeforeEncoded(t *testing.T) {
	// The plain candidate sorts after the value whose hex form matches.
	m := New(nil, nil)
	m.AddValue("!")
	m.AddValue("21")
	m.Collect(Text{Raw: "21 !"})
	if got := m.Finalize().Texts[0]; got != "pqlmasked00000001 pqlmasked00000002" {
		t.Fatal(got)
	}
}

func TestSharedValueLocationsAndScanSpans(t *testing.T) {
	m := New([]Credential{{Value: "abcdefgh"}, {Value: "abcdefgh"}}, nil)
	raw := "abcdefgh|abcdefgh"
	if m.ScanOutsideText(raw, []Span{{0, 8}, {9, 17}}) {
		t.Fatal("shared value inside declared locations")
	}
	if !m.ScanOutsideText(raw, []Span{{0, 8}}) {
		t.Fatal("outside occurrence missed")
	}
	if !m.Scan(Result{Texts: []string{"abcdefgh"}, Written: [][]Span{{{0, 7}}}}) {
		t.Fatal("partially generated span exempted")
	}
	if m.ScanOutsideText("clean", nil) {
		t.Fatal("clean control")
	}
}

func TestCaseSensitiveFormReplacements(t *testing.T) {
	rows := []struct{ input, want string }{
		{"c3a9", "70716c6d61736b65643030303030303031"},
		{"C3A9", "70716C6D61736B65643030303030303031"},
		{"%c3%a9", "%70%71%6c%6d%61%73%6b%65%64%30%30%30%30%30%30%30%31"},
		{"%C3%A9", "%70%71%6C%6D%61%73%6B%65%64%30%30%30%30%30%30%30%31"},
		{`\u00e9`, `\u0070\u0071\u006c\u006d\u0061\u0073\u006b\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0030\u0031`},
		{`\u00E9`, `\u0070\u0071\u006C\u006D\u0061\u0073\u006B\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0030\u0031`},
	}
	for _, r := range rows {
		t.Run(r.input, func(t *testing.T) {
			m := New([]Credential{{Value: "é"}}, nil)
			m.Collect(Text{Raw: r.input})
			if got := m.Finalize().Texts[0]; got != r.want {
				t.Fatal(got)
			}
		})
	}
}

func TestConcurrentAdapterRefusal(t *testing.T) {
	a := &Adapter{Masker: New(nil, nil)}
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			for range 20 {
				if got := a.Token("unknown"); got != "*******" {
					t.Error(got)
				}
				if a.Err() == nil {
					t.Error("pending adapter accepted")
				}
				if got := string(a.Text([]byte("clean"))); got != "clean" {
					t.Error(got)
				}
			}
		})
	}
	workers.Wait()
}

func TestAdapterGzipBody(t *testing.T) {
	var compressed bytes.Buffer
	w := gzip.NewWriter(&compressed)
	if _, err := w.Write([]byte("key")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"headers": map[string][]string{"Content-Encoding": {"gzip"}}, "body": compressed.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	m := New([]Credential{{Value: "key"}}, nil)
	m.Collect(Text{Raw: "key"})
	m.Finalize()
	a := &Adapter{Masker: m}
	frame, err := a.Frame(&relaywire.Exchange{Request: raw, Response: json.RawMessage(`null`)})
	if err != nil {
		t.Fatal(err)
	}
	exchange, ok := frame.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("frame type %T", frame)
	}
	if got := string(exchange.Request); got != `{"body":"cHFsbWFza2VkMDAwMDAwMDE=","headers":{"Content-Encoding":["gzip"]}}` {
		t.Fatal(got)
	}
}

func TestWhitespaceAndUnreservedSet(t *testing.T) {
	for _, input := range []string{"a\fb\vc", "a\x1bXb\x1bYc", "a\x1b[1;2 mbc"} {
		m := New([]Credential{{Value: "abc"}}, nil)
		m.Collect(Text{Raw: input})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001" {
			t.Fatal(got)
		}
	}
	forms := EncodeForms("AZaz09-._~ !")
	if forms[9].Text != "AZaz09-._~%20%21" || forms[11].Text != "AZaz09-._~+%21" {
		t.Fatal(forms)
	}
}
