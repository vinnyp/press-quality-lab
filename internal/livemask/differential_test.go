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
// partlyEscaped writes about a third of the characters as escapes, then escapes
// the backslashes again for each further depth.
func partlyEscaped(rng *rand.Rand, value string, depth int) string {
	var b strings.Builder
	for _, c := range []byte(value) {
		switch {
		case rng.Intn(3) != 0:
			b.WriteByte(c)
		case c == '/':
			b.WriteString(`\/`)
		default:
			fmt.Fprintf(&b, `\u%04x`, c)
		}
	}
	s := b.String()
	for ; depth > 1; depth-- {
		s = strings.ReplaceAll(s, `\`, `\\`)
	}
	return s
}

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
		m.Live("build before learning")
		var rc []referenceCredential
		for _, c := range credentials {
			rc = append(rc, referenceCredential(c))
		}
		ref := referenceNew(rc, env)
		ref.Live("build before learning")
		m.AddValue("incremental-learned-value")
		ref.AddValue("incremental-learned-value")
		texts = append(append([]string(nil), texts...), "incremental-learned-value")
		learnedForm := base64.StdEncoding.EncodeToString([]byte("incremental-learned-value"))
		texts = append(texts, "\x1b"+learnedForm[:12]+"\r\n"+learnedForm[12:])
		if len(credentials) > 1 {
			m.AddBasic(credentials[1].Value, credentials[0].Value)
			ref.AddBasic(credentials[1].Value, credentials[0].Value)
			composite := base64.StdEncoding.EncodeToString([]byte(credentials[1].Value + ":" + credentials[0].Value))
			texts = append(texts, "\x1b[1"+composite[:12]+"\r\n"+composite[12:])
		}
		for _, s := range texts {
			m.Collect(Text{Raw: s})
			ref.Collect(referenceText{Raw: s})
		}
		// First compare after AddValue and AddBasic, while the secondary trie
		// is still responsible for the newly registered patterns.
		for _, text := range texts {
			if got, want := m.Live(text), ref.Live(text); got != want {
				t.Fatalf("%s incremental Live(%q): %q != %q", name, text, got, want)
			}
			if m.ScanText(text) != ref.ScanText(text) || m.ScanOutsideText(text, nil) != ref.ScanOutsideText(text, nil) || m.ScanValuesOutsideText(text, nil) != ref.ScanValuesOutsideText(text, nil) {
				t.Fatalf("%s incremental scan(%q)", name, text)
			}
		}
		// Register another placed printable value after the initial build. The
		// reference port's seed/AddSecret operations implement its registration.
		const added = "abcdef ghijklmn\topqrst"
		m.AddCredentials([]Credential{{Value: added, Secret: true, Alphabet: "printable"}})
		ref.seed(added)
		ref.next++ // The added secret has no placed bad-key arm.
		ref.AddSecret(added, "", "printable")
		texts = append(texts, added, strings.ReplaceAll(added, "\t", ""))
		for _, text := range texts[len(texts)-2:] {
			m.Collect(Text{Raw: text})
			ref.Collect(referenceText{Raw: text})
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
				if m.ScanOutsideText(s, []Span{{Start: 0, End: end}}) != ref.ScanOutsideText(s, []referenceSpan{{0, end}}) {
					t.Fatalf("%s ScanOutsideText(%q,%d)", name, s, end)
				}
				locations := []ValueSpan{{Start: 0, End: end, Values: []string{credentials[0].Value}}}
				old := []referenceValueSpan{{Start: 0, End: end, Values: []string{credentials[0].Value}}}
				if m.ScanValuesOutsideText(s, locations) != ref.ScanValuesOutsideText(s, old) {
					t.Fatalf("%s ScanValuesOutsideText(%q,%d)", name, s, end)
				}
				if m.Scan(Result{Texts: []string{s}, Written: [][]Span{{{Start: 0, End: end}}}}) != ref.Scan(referenceResult{Texts: []string{s}, Written: [][]referenceSpan{{{0, end}}}}) {
					t.Fatalf("%s Scan(%q,%d)", name, s, end)
				}
			}
		}
	}
	for _, prefix := range []string{"\x1b", "\x1b[1", "\x1b["} {
		for _, secret := range []bool{false, true} {
			value := "learned-value-1234"
			encoded := base64.StdEncoding.EncodeToString([]byte(value))
			check(fmt.Sprintf("ESC %q secret %v", prefix, secret), []Credential{{Value: value, Secret: secret, Alphabet: "printable"}}, nil, []string{prefix + encoded[:12] + "\r\n" + encoded[12:]})
		}
	}
	for _, value := range []string{"abcdefghijkl mnopqrstuvwxyz1234", "abcdefghijklmno\tpqrstuvwxyz1234"} {
		check("printable whitespace", []Credential{{Value: value, Secret: true, Alphabet: "printable"}}, nil, []string{value, strings.ReplaceAll(value, " ", ""), strings.ReplaceAll(value, "\t", ""), value[1:]})
	}
	{
		value := "ab cd ef gh ij kl mn op qr st uv wx yz"
		var texts []string
		for cut := 16; cut <= len(value); cut++ {
			texts = append(texts, "<"+strings.ReplaceAll(value[:cut], " ", "")+">", "<"+strings.ReplaceAll(value[:cut], " ", "\n ")+">")
		}
		check("normalized partial cuts", []Credential{{Value: value, Secret: true, Alphabet: "printable"}}, nil, texts)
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
		// QL23: some characters of a value written as JSON escapes, one or two
		// deep, and a line end or an ANSI sequence written as one.
		if row%3 == 0 {
			for depth := 1; depth <= 3; depth++ {
				value := values[rng.Intn(len(values))]
				cut := rng.Intn(len(value))
				texts = append(texts, "!"+partlyEscaped(rng, value, depth)+"!",
					"!"+value[:cut]+strings.Repeat(`\`, 1<<(depth-1))+[]string{"n", "u001b[31m"}[rng.Intn(2)]+value[cut:]+"!")
			}
		}
		check(fmt.Sprint(row), credentials, env, texts)
	}
}
