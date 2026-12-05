package livemask

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// The expected side enumerates the closed list independently, as the engine
// did before the trie optimization. No matcher or production encoder is used
// to produce expectations or randomized spellings.
func TestMatcherDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(120423))
	word := func(n int) string {
		const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/+_-"
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return string(b)
	}
	check := func(name string, credentials []Credential, env, texts []string) {
		t.Helper()
		m := New(credentials, env)
		var rc []referenceCredential
		for _, c := range credentials {
			rc = append(rc, referenceCredential(c))
		}
		ref := referenceNew(rc, env)
		if len(credentials) > 1 {
			m.AddBasic(credentials[1].Value, credentials[0].Value)
			ref.AddBasic(credentials[1].Value, credentials[0].Value)
		}
		for _, s := range texts {
			m.Collect(Text{Raw: s})
			ref.Collect(referenceText{Raw: s})
		}
		got, want := m.Finalize(), ref.Finalize()
		a, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		if string(a) != string(b) {
			t.Fatalf("%s Finalize: got %s want %s", name, a, b)
		}
		if m.Scan(got) != ref.Scan(want) {
			t.Fatalf("%s Scan finalized", name)
		}
		for _, s := range texts {
			if a, b := m.Live(s), ref.Live(s); a != b {
				t.Fatalf("%s Live(%q): %q != %q", name, s, a, b)
			}
			if m.ScanText(s) != ref.ScanText(s) {
				t.Fatalf("%s ScanText(%q)", name, s)
			}
			for _, end := range []int{0, len(s) / 2, len(s)} {
				locations := []ValueSpan{{Start: 0, End: end, Values: []string{credentials[0].Value}}}
				old := []referenceValueSpan{{Start: 0, End: end, Values: []string{credentials[0].Value}}}
				if m.ScanValuesOutsideText(s, locations) != ref.ScanValuesOutsideText(s, old) {
					t.Fatalf("%s ScanValuesOutsideText(%q,%d)", name, s, end)
				}
				if m.Scan(Result{Texts: []string{s}, Written: [][]Span{{{0, end}}}}) != ref.Scan(referenceResult{Texts: []string{s}, Written: [][]referenceSpan{{{0, end}}}}) {
					t.Fatalf("%s Scan(%q,%d)", name, s, end)
				}
			}
		}
	}
	check("whitespace suffix path", []Credential{{Value: "XLrSeilRTvkcfKpZ"}}, []string{"LrSeilRTvkcfKp"}, []string{"LrSeilRT\tvkcfKp", "!XLrSeilRTvkcfKp!"})
	check("overlapping values", []Credential{{Value: "abcdefghijklmnoXYZ"}, {Value: "defghijklmno"}}, nil, []string{"abcdefghijkl mnoXYZ", "defghijklmno"})
	for _, offset := range []int{1, 2} {
		value := "abcdefghijklmnopqrstuvwxYZ"
		text := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("!", offset) + value[2:23]))
		text = text[:len(text)/2] + "\r\n" + text[len(text)/2:]
		check(fmt.Sprintf("partial base64 offset %d incomplete sextet", offset), []Credential{{Value: value, Secret: true, Alphabet: "alnum"}}, nil, []string{text})
	}
	for row := 0; row < 60; row++ {
		secret := word(17 + rng.Intn(13))
		credentials := []Credential{{Value: secret, Bad: []string{word(22)}, Extra: []string{word(23)}, Secret: true, Alphabet: "base64"}, {Value: word(8)}}
		env := []string{word(10), secret[2 : len(secret)-2]}
		values := []string{secret, credentials[0].Bad[0], credentials[0].Extra[0], env[0], env[1], secret[1 : len(secret)-1], credentials[1].Value + ":" + secret}
		texts := []string{"no registered value here!"}
		for _, value := range values {
			forms := referenceEncodeForms(value)
			for range 1 {
				f := forms[rng.Intn(len(forms))].referenceText
				split := rng.Intn(len(f) + 1)
				separators := []string{"", "\t", "\x1b[31m", "\r\n", " \v\f"}
				texts = append(texts, "!"+f[:split]+separators[rng.Intn(len(separators))]+f[split:]+"!")
			}
		}
		check(fmt.Sprint(row), credentials, env, texts)
	}
}
