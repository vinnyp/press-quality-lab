package livemask

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// QL69: each row of the table of replacements.
func TestJSONMaskRows(t *testing.T) {
	rows := []struct{ name, raw, secret, want string }{
		{"number", `[-12345678.5e2]`, "12345678", `[2000000000]`},
		{"inside", `{"a":"x\u0061y"}`, "0061", `{"a":"xpqlmasked00000001y"}`},
		{"quotes", `{"a":"abcdefgh"}`, `"abcdefgh"`, `{"a":"pqlmasked00000001"}`},
		{"closing_quote", `{"a":"abcdefgh"}`, `abcdefgh"`, `{"a":"pqlmasked00000001"}`},
		{"opening_quote", `{"a":"abcdefgh"}`, `"abcdefgh`, `{"a":"pqlmasked00000001"}`},
		{"word", `[true]`, "true", `["pqlmasked00000001"]`},
		{"container", `{"a":"first","b":"last"}`, `first","b":"last`, `"pqlmasked00000001"`},
		{"lines", "[1]\n[2]", "]\n[", "\"pqlmasked00000001\"\n\"pqlmasked00000001\""},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			m := New([]Credential{{Value: r.secret}}, nil)
			m.Collect(Text{Raw: r.raw, Body: true})
			got := m.Finalize()
			if got.Texts[0] != r.want {
				t.Fatalf("got %q want %q", got.Texts[0], r.want)
			}
			if m.Scan(got) {
				t.Fatal("masked result failed scan")
			}
			if r.name != "lines" && !json.Valid([]byte(got.Texts[0])) {
				t.Fatal("result is not JSON")
			}
		})
	}
}

// QL69: equal numbers share one mask across the set.
func TestJSONNumberSet(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}, {Value: "87654321"}}, nil)
	m.Collect(Text{Raw: `/87654321?q=12345678&z=0012345678`, Target: true})
	m.Collect(Text{Raw: `[12345678,87654321,1.2345678e7,"12345678","x12345678y"]`, Body: true})
	m.Collect(Text{Raw: `2000000000`})
	want := []string{`/2000000001?q=2000001010&z=00pqlmasked00000001`, `[2000001010,2000000001,2000001010,"2000001010","x2000001010y"]`, `2000000000`}
	for pass := 0; pass < 2; pass++ {
		r := m.Finalize()
		for i, w := range want {
			if r.Texts[i] != w {
				t.Fatalf("pass %d text %d: got %s want %s", pass, i, r.Texts[i], w)
			}
		}
		if m.Scan(r) {
			t.Fatal("scan failed")
		}
		if len(r.Masks[1]) != 5 || r.Masks[1][0].At != 1 || r.Masks[1][0].Length != 10 || r.Masks[1][0].Value == nil || *r.Masks[1][0].Value != 1 {
			t.Fatalf("body spans: %+v", r.Masks[1])
		}
	}
}

// QL69: a value masked only where it stands is not sought elsewhere.
func TestJSONNumberShortLocation(t *testing.T) {
	m := New(nil, nil)
	m.LimitLearned(4096, 256<<10)
	raw := `{"key":12,"elsewhere":12,"text":"12"}`
	locations, err := ResponseLocationSpans(raw, []string{"/key"})
	if err != nil {
		t.Fatal(err)
	}
	m.Collect(Text{Raw: raw, Body: true, Locations: locations})
	m.Collect(Text{Raw: `/12`, Target: true})
	r := m.Finalize()
	if r.Texts[0] != `{"key":2000000000,"elsewhere":12,"text":"12"}` || r.Texts[1] != `/12` {
		t.Fatal(r.Texts)
	}
	if r.Masks[0][0].Value != nil || m.Scan(r) {
		t.Fatal("short location provenance or scan")
	}
}

// QL69: masking is unconfirmed when no mask of the range is free.
func TestJSONNumberUnconfirmed(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}}, nil)
	m.Collect(Text{Raw: `[12345678]`, Body: true})
	var b strings.Builder
	for j := 0; j < 1009; j++ {
		fmt.Fprintf(&b, "%d ", 2000000000+j)
	}
	m.Collect(Text{Raw: b.String()})
	r := m.Finalize()
	if !r.Unconfirmed || !m.Scan(r) {
		t.Fatal("exhausted offsets were confirmed")
	}
}

// QL69: replacements at the edges of strings, names and containers.
func TestJSONStructuralEdges(t *testing.T) {
	rows := []struct {
		name, raw string
		values    []string
		want      string
	}{
		{"same_number", `[12345678987654321]`, []string{"12345678", "87654321"}, `[2000000000]`},
		{"same_escape", `["\u0061"]`, []string{"00", "61"}, `["pqlmasked00000001"]`},
		{"escape_form", `["\u0061\u0062\u0063"]`, []string{"abc"}, `["\u0070\u0071\u006C\u006D\u0061\u0073\u006B\u0065\u0064\u0030\u0030\u0030\u0030\u0030\u0030\u0030\u0031"]`},
		{"line_values", "[12345678]\n{\"a\":12345678}\n", []string{"12345678"}, "[2000000000]\n{\"a\":2000000000}\n"},
		{"bad_line", "[12345678]\ninvalid", []string{"12345678"}, "[pqlmasked00000001]\ninvalid"},
		{"real_mask_number", `[12345678,2000000000]`, []string{"12345678"}, `[2000000001,2000000000]`},
		{"larger_digit_run", `[12345678,"991234567899"]`, []string{"12345678"}, `[2000000000,"99pqlmasked0000000199"]`},
		{"joined_container", `{"a":12345678,"b":87654321}`, []string{`12345678,"b"`, `:87654321`}, `"pqlmasked00000001"`},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			var credentials []Credential
			for _, v := range row.values {
				credentials = append(credentials, Credential{Value: v})
			}
			m := New(credentials, nil)
			m.Collect(Text{Raw: row.raw, Body: true})
			r := m.Finalize()
			if r.Texts[0] != row.want {
				t.Fatalf("got %q want %q", r.Texts[0], row.want)
			}
			if m.Scan(r) {
				t.Fatal("scan failed")
			}
		})
	}
}

// QL69: numbers are compared by exact decimal value.
func TestJSONExactDecimalNumbers(t *testing.T) {
	huge := strings.Repeat("9", 20000)
	raw := `[12345678,1.2345678e7,9007199254740992,9007199254740993,-0,0e` + huge + `,12345678e` + huge + `,123456780e` + strings.Repeat("9", 19999) + `8]`
	m := New([]Credential{{Value: "12345678"}, {Value: "9007199254740992"}, {Value: "9007199254740993"}, {Value: "0"}}, nil)
	m.Collect(Text{Raw: raw, Body: true})
	r := m.Finalize()
	if r.Texts[0] != `[2000000000,2000000000,2000001009,2000002018,2000003027,2000003027,2000004036,2000004036]` {
		t.Fatal(r.Texts[0])
	}
	if m.Scan(r) {
		t.Fatal("scan failed")
	}
}

func TestJSONSeededProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(69123))
	for trial := 0; trial < 150; trial++ {
		a := strconv.Itoa(10000000 + rng.Intn(30000000))
		b := strconv.Itoa(50000000 + rng.Intn(30000000))
		// The expected masks below are literal bytes, independent of the generated
		// numbers. The first and third values are equal, the second is distinct.
		raw := `{"n":[` + a + `,` + b + `,` + a + `],"s":"before ` + a + ` after","extra":[true,null,{"x":"plain"}]}`
		m := New([]Credential{{Value: a}, {Value: b}}, nil)
		m.Collect(Text{Raw: raw, Body: true})
		r := m.Finalize()
		want := `{"n":[2000000000,2000001009,2000000000],"s":"before 2000000000 after","extra":[true,null,{"x":"plain"}]}`
		if r.Texts[0] != want || !json.Valid([]byte(r.Texts[0])) || m.Scan(r) {
			t.Fatalf("trial %d: %s", trial, r.Texts[0])
		}
	}
}

// QL69, QL55: a quoted mask spans its two quotes.
func TestJSONMaskSpanQuotes(t *testing.T) {
	m := New([]Credential{{Value: `"secret"`}}, nil)
	m.Collect(Text{Raw: `["secret"]`, Body: true})
	r := m.Finalize()
	if r.Texts[0] != `["pqlmasked00000001"]` || len(r.Masks[0]) != 1 || r.Masks[0][0].At != 1 || r.Masks[0][0].Length != 19 || r.Masks[0][0].Value != nil {
		t.Fatalf("result: %+v", r)
	}
}

// QL69: where a plain spelling or a digit run takes the number mask.
func TestJSONNumberPlainLocations(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}}, nil)
	m.Collect(Text{Raw: `[-12345678.5,12345678]`, Body: true})
	m.Collect(Text{Raw: `/-12345678.5?q=-12345678.5&escaped=%2D12345678.5&plus=+12345678`, Target: true})
	m.Collect(Text{Raw: `-12345678.5`, Header: true})
	m.Collect(Text{Raw: `[-12345678.5,"-12345678.5","1.2345678e+07","0012345678","x12345678y"]`, Body: true})
	m.Collect(Text{Raw: `%3112345678`})
	r := m.Finalize()
	want := []string{`[2000000000,2000001009]`, `/2000000000?q=2000000000&escaped=2000000000&plus=+2000001009`, `2000000000`, `[2000000000,"2000000000","1.2345678e+07","00pqlmasked00000001","x2000001009y"]`, `%312000001009`}
	for i, w := range want {
		if r.Texts[i] != w {
			t.Fatalf("text %d: got %s want %s", i, r.Texts[i], w)
		}
	}
	if m.Scan(r) {
		t.Fatal("scan failed")
	}
}

// QL69: number masks stay within a 32-bit signed integer.
func TestJSONNumberMaskRange(t *testing.T) {
	m := New(nil, nil)
	if j, ok := m.numberOffset(146169); !ok || j != 0 {
		t.Fatalf("last valid count: %d %v", j, ok)
	}
	if _, ok := m.numberOffset(146170); ok {
		t.Fatal("number masks exceeded signed integer range")
	}
}

// QL69: an encoded run stops at an escape.
func TestJSONBase64StopsAtEscape(t *testing.T) {
	m := New([]Credential{{Value: "abc"}}, nil)
	m.Collect(Text{Raw: `["\u0061YWJj"]`, Body: true})
	r := m.Finalize()
	if r.Texts[0] != `["\u0061cHFsbWFza2VkMDAwMDAwMDE="]` {
		t.Fatal(r.Texts[0])
	}
	if m.Scan(r) {
		t.Fatal("scan failed")
	}
}

// QL69: the offset avoids a mask that clashes.
func TestJSONNumberOffsetAvoidsForms(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}, {Value: "20000000"}}, nil)
	m.Collect(Text{Raw: `[12345678]`, Body: true})
	r := m.Finalize()
	if r.Texts[0] != `[2000000100]` || m.Scan(r) {
		t.Fatal(r.Texts[0])
	}
}

func TestJSONNumberOffsetAvoidsLongFormOfShortValue(t *testing.T) {
	// QL69: the form's own length counts. The value of 4 bytes has the hexadecimal form 20000000.
	raw := `{"t":" \u0000\u0000\u0000","n":68250917}`
	locations, err := ResponseLocationSpans(raw, []string{"/t"})
	if err != nil {
		t.Fatal(err)
	}
	m := New([]Credential{{Value: "68250917"}}, nil)
	m.LimitLearned(4096, 256<<10)
	m.Collect(Text{Raw: raw, Body: true, Locations: locations})
	r := m.Finalize()
	if r.Texts[0] != `{"t":"pqlmasked00000002","n":2000000100}` || m.Scan(r) {
		t.Fatal(r.Texts[0])
	}
}

// QL69: overlapping replacements become one.
func TestJSONJoinedMasks(t *testing.T) {
	rows := []struct {
		name, raw string
		values    []string
		want      string
	}{
		{"string_quotes", `["\u0061"]`, []string{`1"`, `006`}, `["pqlmasked00000002"]`},
		{"lines", "[12345678]\n[87654321]", []string{"12345678", "]\n[", "87654321"}, "\"pqlmasked00000001\"\n\"pqlmasked00000002\""},
		{"line_empty", "[1]\n \t\n[2]\n", []string{"]\n \t\n["}, "\"pqlmasked00000001\"\n \t\n\"pqlmasked00000001\"\n"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			var credentials []Credential
			for _, v := range row.values {
				credentials = append(credentials, Credential{Value: v})
			}
			m := New(credentials, nil)
			m.Collect(Text{Raw: row.raw, Body: true})
			r := m.Finalize()
			if r.Texts[0] != row.want || m.Scan(r) {
				t.Fatalf("got %q want %q", r.Texts[0], row.want)
			}
		})
	}
}

// QL69: repeated names, raw bytes and lone surrogates are still JSON.
func TestJSONGrammarBoundary(t *testing.T) {
	for _, raw := range []string{`{"a":"abcdefgh","a":"\ud800"}`, "[\"abcdefgh\",\"\xff\"]", strings.Repeat("[", 10000) + `"abcdefgh"` + strings.Repeat("]", 10000)} {
		m := New([]Credential{{Value: "abcdefgh"}}, nil)
		m.Collect(Text{Raw: raw, Body: true})
		r := m.Finalize()
		if !json.Valid([]byte(r.Texts[0])) || m.Scan(r) || strings.Contains(r.Texts[0], "abcdefgh") {
			t.Fatal("JSON grammar boundary was not preserved")
		}
	}
}

// QL69: a body nested deeper than 10,000 levels is plain text, so a match in it
// takes a text mask and its number takes no number mask.
func TestJSONDepthLimit(t *testing.T) {
	for _, row := range []struct {
		name string
		deep int
		want string
	}{{"at_limit", 10000, "2000000000"}, {"over_limit", 10001, "pqlmasked00000001"}} {
		t.Run(row.name, func(t *testing.T) {
			m := New([]Credential{{Value: "12345678"}}, nil)
			m.Collect(Text{Raw: strings.Repeat("[", row.deep) + "12345678" + strings.Repeat("]", row.deep), Body: true})
			r := m.Finalize()
			if got := strings.Trim(r.Texts[0], "[]"); got != row.want || m.Scan(r) {
				t.Fatalf("got %q want %q", got, row.want)
			}
		})
	}
}

// QL69: number masks in kept and always-masked headers.
func TestJSONNumberStructuredHeaders(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}}, nil)
	m.Collect(Text{Raw: `[-12345678.5]`, Body: true})
	m.CollectHeader(Header{"X-Keep", "-12345678.5"}, HeaderPolicy{Kept: []string{"X-Keep"}})
	m.CollectHeader(Header{"Authorization", "-12345678.5"}, HeaderPolicy{})
	m.CollectHeader(Header{"Link", "</items/12345678>"}, HeaderPolicy{Response: true})
	r := m.Finalize()
	want := []string{`[2000000000]`, `X-Keep`, `2000000000`, `Authorization`, `pqlmasked00000002`, `Link`, `</items/pqlmasked00000001>`}
	// The JSON number is negative and fractional; an integer in Link is a
	// different number and keeps its existing text mask.
	for i, w := range want {
		if r.Texts[i] != w {
			t.Fatalf("text %d: got %s want %s", i, r.Texts[i], w)
		}
	}
}

// QL69: number masks in links and request targets.
func TestJSONNumberKeptLinksAndLocations(t *testing.T) {
	m := New([]Credential{{Value: "12345678"}}, nil)
	m.Collect(Text{Raw: `[12345678]`, Body: true})
	_, link := m.CollectHeader(Header{"Link", "</items/12345678?next=12345678>; rel=next"}, HeaderPolicy{Response: true})
	location := m.Collect(Text{Raw: `/items/12345678?next=12345678`, Target: true})
	r := m.Finalize()
	if r.Texts[link] != `</items/2000000000?next=2000000000>; rel=next` || r.Texts[location] != `/items/2000000000?next=2000000000` || m.Scan(r) {
		t.Fatal(r.Texts)
	}
}

// QL69: cookie names and attributes are plain text; forced values stay text masks.
func TestJSONNumberSetCookieAttributes(t *testing.T) {
	rows := []struct {
		name, header, raw, want string
		policy                  HeaderPolicy
		numberAt                int
	}{
		{"attribute", "Set-Cookie", "sid=issued; Max-Age=112345678", "sid=pqlmasked00000002; Max-Age=2000000000", HeaderPolicy{Response: true}, 31},
		{"cookie_name", "Set-Cookie", "112345678=issued", "2000000000=pqlmasked00000002", HeaderPolicy{Response: true}, 0},
		{"authorization", "Authorization", "112345678", "pqlmasked00000002", HeaderPolicy{}, -1},
		{"proxy_authorization", "Proxy-Authorization", "112345678", "pqlmasked00000002", HeaderPolicy{}, -1},
		{"cookie_header", "Cookie", "112345678", "pqlmasked00000002", HeaderPolicy{}, -1},
		{"declared_header", "X-Key", "112345678", "pqlmasked00000002", HeaderPolicy{Declared: []string{"X-Key"}}, -1},
		{"response_credential", "X-Issued", "112345678", "pqlmasked00000002", HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}}, -1},
		{"no_equals", "Set-Cookie", "112345678", "pqlmasked00000002", HeaderPolicy{Response: true}, -1},
		{"empty_value", "Set-Cookie", "sid=; Max-Age=112345678", "sid=; Max-Age=2000000000", HeaderPolicy{Response: true}, 14},
		{"number_value", "Set-Cookie", "sid=112345678; Max-Age=112345678", "sid=pqlmasked00000002; Max-Age=2000000000", HeaderPolicy{Response: true}, 31},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			m := New([]Credential{{Value: "12345678"}}, nil)
			m.Collect(Text{Raw: "[112345678]", Body: true})
			_, value := m.CollectHeader(Header{Name: row.header, Value: row.raw}, row.policy)
			r := m.Finalize()
			if r.Texts[0] != "[2000000000]" || r.Texts[value] != row.want {
				t.Fatalf("body %q header %q; want header %q", r.Texts[0], r.Texts[value], row.want)
			}
			if m.Scan(r) {
				t.Fatal("masked result failed scan")
			}
			found := 0
			for _, span := range r.Masks[value] {
				if span.At != row.numberAt {
					continue
				}
				found++
				if span.Length != 10 || span.Value != nil {
					t.Fatalf("number span: %+v", span)
				}
			}
			wantCount := 0
			if row.numberAt >= 0 {
				wantCount = 1
			}
			if found != wantCount {
				t.Fatalf("number spans: got %d want %d; all spans %+v", found, wantCount, r.Masks[value])
			}
		})
	}
}
