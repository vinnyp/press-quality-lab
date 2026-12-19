package strictjson

import (
	"bytes"
	"go/build"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testBounds() Bounds {
	return Bounds{Bytes: 1 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}
}
func TestReaderLimits(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		ok        bool
	}{
		{"escape_x", `"\x"`, false},
		{"escape_a", `"\a"`, false},
		{"escape_quote", `"\'"`, false},
		{"escape_short_unicode", `"\u12"`, false},
		{"escape_bad_hex", `"\u12g4"`, false},
		{"escape_unterminated", `"\`, false},
		{"size_at", "0" + strings.Repeat(" ", (1<<20)-1), true},
		{"size_over", "0" + strings.Repeat(" ", 1<<20), false},
		{"duplicate", `{"x":0,"\u0078":1}`, false},
		{"surrogate", `"\ud800"`, false},
		{"low_surrogate", `"\udc00"`, false},
		{"uppercase_hex", `"\u00C9\u00e9"`, true},
		{"pair", `"\ud834\udd1e"`, true},
		{"depth_at", strings.Repeat("[", 64) + "0" + strings.Repeat("]", 64), true},
		{"depth_over", strings.Repeat("[", 65) + strings.Repeat("]", 65), false},
		{"trailing", "0 true", false},
		{"number_at", strings.Repeat("1", 32), true},
		{"number_over", strings.Repeat("1", 33), false},
		{"exponent_at", "1e9999", true},
		{"exponent_over", "1e00001", false},
		{"utf8", string([]byte{34, 0xed, 0xa0, 0x80, 34}), false},
	} {
		t.Run(row.name, func(t *testing.T) {
			v, ok := Read([]byte(row.raw), testBounds(), nil)
			if row.name == "uppercase_hex" && v != "Éé" {
				t.Fatalf("decoded=%v want Éé", v)
			}
			if ok != row.ok {
				t.Fatalf("accepted=%v want %v", ok, row.ok)
			}
		})
	}
	b := testBounds()
	b.Bytes = 1
	if _, ok := Read([]byte("0 "), b, nil); ok {
		t.Fatal("caller byte bound ignored")
	}
	b = testBounds()
	b.NumberChars = 1
	if _, ok := Read([]byte("10"), b, nil); ok {
		t.Fatal("caller number bound ignored")
	}
	b = testBounds()
	b.ExponentDigits = 1
	if _, ok := Read([]byte("1e10"), b, nil); ok {
		t.Fatal("caller exponent bound ignored")
	}
	b = testBounds()
	b.Depth = 1
	if _, ok := Read([]byte("[[]]"), b, nil); ok {
		t.Fatal("caller depth bound ignored")
	}
}
func TestExactEquality(t *testing.T) {
	for _, row := range []struct {
		a, b  string
		equal bool
	}{
		{"9007199254740993", "9007199254740992", false}, {"1", "1.0", true}, {"1", "1e0", true},
		{`{"x":[1,true,null]}`, `{"x":[1e0,true,null]}`, true}, {`{"x":null}`, `{"y":null}`, false},
		{"-0", "0", true}, {"1e9999", "10e9998", true},
	} {
		a, ok := Read([]byte(row.a), testBounds(), nil)
		if !ok {
			t.Fatal(row.a)
		}
		b, ok := Read([]byte(row.b), testBounds(), nil)
		if !ok {
			t.Fatal(row.b)
		}
		if EqualJSON(a, b) != row.equal {
			t.Fatalf("%s == %s", row.a, row.b)
		}
	}
	if Normalize(Number("1.0")) != "1e0" {
		t.Fatal("normal form")
	}
}
func TestWriter(t *testing.T) {
	type named string
	for _, row := range []struct {
		value any
		want  string
	}{
		{Number("123456789012345678901"), "123456789012345678901\n"},
		{Number("12345678901234567890123456789012"), "12345678901234567890123456789012\n"},
		{Number("-123456789012345678901"), "-123456789012345678901\n"},
		{Number("-12345678901234567890123456789012"), "-12345678901234567890123456789012\n"},
		{Number("-0"), "0\n"}, {Number("1.00e+2"), "1.00e+2\n"},
		{named("text"), "\"text\"\n"},
		{Object{"z": Array{true, nil}, "a": "\b\f\n\r\t\"\\"}, "{\"a\":\"\\u0008\\u000c\\n\\r\\t\\\"\\\\\",\"z\":[true,null]}\n"},
	} {
		got := Write(row.value)
		if !bytes.Equal(got, []byte(row.want)) {
			t.Fatalf("got %q want %q", got, row.want)
		}
		if Length(row.value) != len(row.want) {
			t.Fatal("length")
		}
		bounds := testBounds()
		bounds.NumberChars = 33 // A 32-digit negative integer includes its sign.
		v, ok := Read(got, bounds, nil)
		if !ok {
			t.Fatal("writer produced invalid JSON")
		}
		if n, ok := row.value.(Number); ok && !EqualJSON(n, v) {
			t.Fatal("round trip")
		}
	}
}

// A synthetic caller uses the same opaque policy for root and array nodes.
type retentionHook struct {
	mode      Mode
	arrayItem bool
}

func (h retentionHook) Retention() Mode                    { return h.mode }
func (h retentionHook) Materialize(keep bool, _ byte) bool { return keep }
func (h retentionHook) Valid(any) bool                     { return true }
func (h retentionHook) Container(byte) bool                { return true }
func (h retentionHook) Child(k string) (Hook, bool) {
	mode := Keep
	switch k {
	case "discard":
		mode = Discard
	case "note":
		mode = Note
	}
	return retentionHook{mode: mode}, true
}
func (h retentionHook) Item() Hook {
	if h.arrayItem {
		return retentionHook{mode: Note}
	}
	return nil
}
func (h retentionHook) End(int) bool { return true }
func TestRetentionHook(t *testing.T) {
	for _, row := range []struct {
		raw  string
		hook retentionHook
		want string
	}{
		{`{"keep":1,"discard":[0],"note":{"x":0}}`, retentionHook{}, `{"discard":null,"keep":1,"note":""}` + "\n"},
		{`[null,1,{}]`, retentionHook{arrayItem: true}, `[null,"",""]` + "\n"},
		{`{"x":1}`, retentionHook{mode: Discard}, "null\n"},
		{`0`, retentionHook{mode: Note}, "\"\"\n"},
		{`null`, retentionHook{mode: Note}, "null\n"},
	} {
		v, ok := Read([]byte(row.raw), testBounds(), row.hook)
		if !ok || string(Write(v)) != row.want {
			t.Fatalf("%s: got %q accepted=%v", row.raw, Write(v), ok)
		}
	}
	for _, raw := range []string{`{"discard":{"x":0,"x":1}}`, `{"note":"\ud800"}`} {
		if _, ok := Read([]byte(raw), testBounds(), retentionHook{}); ok {
			t.Fatal("discarded grammar accepted")
		}
	}
}

type contractHook struct {
	retentionHook
	reject   string
	endCount *int
}

func (h contractHook) Valid(any) bool      { return h.reject != "valid" }
func (h contractHook) Container(byte) bool { return h.reject != "container" }
func (h contractHook) End(count int) bool {
	if h.endCount != nil {
		*h.endCount = count
	}
	return h.reject != "end" && h.reject != "end_object"
}
func (h contractHook) Child(k string) (Hook, bool)        { return nil, k != "forbidden" }
func (h contractHook) Materialize(keep bool, _ byte) bool { return keep && h.reject != "materialize" }
func TestHookContract(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		ok        bool
		want      string
		count     int
	}{
		{"valid", "0", false, "", -1}, {"container", "[]", false, "", -1},
		{"end", "[]", false, "", 0}, {"child", `{"forbidden":0}`, false, "", 1},
		{"materialize", `"contents"`, true, `""`, -1},
		{"end_object", `{"a":0}`, false, "", 1},
		{"array_count", `[0,0]`, true, `[0,0]`, 2},
		{"object_count", `{"a":0}`, true, `{"a":0}`, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			count := -1
			v, ok := Read([]byte(row.raw), testBounds(), contractHook{reject: row.name, endCount: &count})
			if count != row.count {
				t.Fatalf("End count=%d want %d", count, row.count)
			}
			if ok != row.ok || ok && string(AppendValue(nil, v)) != row.want {
				t.Fatalf("value=%v accepted=%v", v, ok)
			}
		})
	}
}
func TestInvalidConstructedNumber(t *testing.T) {
	for _, raw := range []string{"", "-", "+1", "01", "-00", "1x", "123456789012345678901x", "1e", "x.y", "1.2.3", "1.", "1e+", "01.2", "1e2x", "true"} {
		t.Run(strings.ReplaceAll(strings.ReplaceAll(raw, "-", "minus"), "+", "plus")+"invalid", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("invalid number did not panic")
				}
			}()
			Write(Number(raw))
		})
	}
}
func TestStandardLibraryOnly(t *testing.T) {
	p, err := build.Default.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Imports) == 0 {
		t.Fatal("empty imports")
	}
	for _, name := range p.Imports {
		dep, err := build.Default.Import(name, ".", build.FindOnly)
		if err != nil {
			t.Fatal(err)
		}
		if !dep.Goroot {
			t.Errorf("non-standard dependency %s", name)
		}
	}
}

func TestHugeExponent(t *testing.T) {
	for _, row := range []struct {
		name  string
		a, b  Number
		want  string
		equal bool
	}{
		{"positive", "1e99999999999999999999", "10e99999999999999999998", "1e99999999999999999999", true},
		{"negative", "1e-99999999999999999999", "10e-100000000000000000000", "1e-99999999999999999999", true},
		{"distinct", "1e99999999999999999999", "1e99999999999999999998", "1e99999999999999999999", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := Normalize(row.a); got != row.want {
				t.Fatalf("Normalize=%q want %q", got, row.want)
			}
			if got := EqualJSON(row.a, row.b); got != row.equal {
				t.Fatalf("EqualJSON=%v want %v", got, row.equal)
			}
		})
	}
}

func TestUnwritableValue(t *testing.T) {
	for _, row := range []struct {
		name  string
		value any
	}{
		{"float", 1.5}, {"uint8", uint8(1)}, {"nested_struct", Object{"x": struct{}{}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("unwritable value did not panic")
				}
			}()
			Write(row.value)
		})
	}
}

func TestInvalidComparison(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("invalid comparison did not panic")
		}
	}()
	EqualJSON(float64(1), float64(1))
}

func TestNormalizeOrdinaryNumbers(t *testing.T) {
	for _, row := range []struct{ raw, want string }{
		{"0", "0"}, {"-0", "0"}, {"1e2", "1e2"}, {"1E+2", "1e2"}, {"100e-2", "1e0"}, {"0.0001e4", "1e0"}, {"1.5", "15e-1"}, {"1e400", "1e400"}, {"1e-400", "1e-400"}, {"9007199254740993", "9007199254740993e0"},
	} {
		if got := Normalize(Number(row.raw)); got != row.want {
			t.Errorf("%s: %s want %s", row.raw, got, row.want)
		}
	}
}
func TestNormalizeLongExponent(t *testing.T) {
	for _, row := range []struct{ name, raw, want string }{
		{"Zero", "0e" + strings.Repeat("9", 2<<20), "0"},
		{"LeadingZeros", "1e+" + strings.Repeat("0", 2<<20) + "2", "1e2"},
		{"NegativeLeadingZeros", "1e-" + strings.Repeat("0", 2<<20) + "2", "1e-2"},
	} {
		t.Run(row.name, func(t *testing.T) {
			start := time.Now()
			got := Normalize(Number(row.raw))
			elapsed := time.Since(start)
			if got != row.want {
				t.Fatal("wrong normalization")
			}
			// Only the zero row is timed. Parsing its 2 MiB exponent as an arbitrary
			// precision integer took 8.5 s on macOS, where Normalize takes about 1 ms
			// alone and under 10 ms with the full check's parts running beside it.
			// Leading zeros cost an arbitrary precision parse no more than a scan
			// (both about 0.9 ms at 2 MiB), so timing the padded rows guards nothing.
			if row.name == "Zero" && elapsed >= 500*time.Millisecond {
				t.Fatalf("normalization took %s", elapsed)
			}
			t.Log(elapsed)
		})
	}
}

func referenceNormalize(n Number) string {
	s := string(n)
	negative := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	exponentText := ""
	if p := strings.IndexAny(s, "eE"); p >= 0 {
		exponentText = s[p+1:]
		s = s[:p]
	}
	fractionalDigits := 0
	if p := strings.IndexByte(s, '.'); p >= 0 {
		fractionalDigits = len(s) - p - 1
		s = s[:p] + s[p+1:]
	}
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	exponent := new(big.Int)
	exponentNegative := strings.HasPrefix(exponentText, "-")
	exponentText = strings.TrimLeft(strings.TrimLeft(exponentText, "+-"), "0")
	if exponentText != "" {
		exponent.SetString(exponentText, 10)
		if exponentNegative {
			exponent.Neg(exponent)
		}
	}
	exponent.Sub(exponent, big.NewInt(int64(fractionalDigits)))
	digits := strings.TrimRight(s, "0")
	exponent.Add(exponent, big.NewInt(int64(len(s)-len(digits))))
	if negative {
		digits = "-" + digits
	}
	return digits + "e" + exponent.String()
}

func TestNormalizeReference(t *testing.T) {
	for i, raw := range []string{"0", "-0", "0.00e-123", "-0E+999", "1e2", "1E+2", "100e-2", "0.0001e4", "1.5", "1e400", "1e-400", "9007199254740993", "123.4500e-0003", "1e1234567890123456789012345", "1e-1234567890123456789012345", "1.5e1234567890123456789012345", "1.5e-1234567890123456789012345", "10e9999999999999999999999999", "1.5e1000000000000000000000000", "10e-1000000000000000000000000", "1.5e-9999999999999999999999999", "10e999999999999999999", "1.5e-999999999999999999", "100e-1", "0.01e1", "1.5e1", "100e-3", "-123.4500e+1234567890123456789012345", "-123.4500e-1234567890123456789012345", "1e1000000000000000000", "1.5e1000000000000000000", "10e-1000000000000000000"} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if got, want := Normalize(Number(raw)), referenceNormalize(Number(raw)); got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
	for _, row := range []struct{ raw, want string }{{"123.4500e-0003", "12345e-5"}, {"10e9999999999999999999999999", "1e10000000000000000000000000"}, {"1.5e1000000000000000000000000", "15e999999999999999999999999"}, {"10e-1000000000000000000000000", "1e-999999999999999999999999"}} {
		if got := Normalize(Number(row.raw)); got != row.want {
			t.Fatalf("got %q want %q", got, row.want)
		}
	}
}
func TestNormalizeSaturatedExponent(t *testing.T) {
	nines := strings.Repeat("9", 2000000)
	for _, row := range []struct{ name, raw, want string }{
		{"Integer", "1" + strings.Repeat("0", 10000) + "e-10000" + nines, "1e-10000" + strings.Repeat("9", 1999995) + "89999"},
		{"Fraction", "0." + strings.Repeat("0", 9999) + "1e+10000" + nines, "1e10000" + strings.Repeat("9", 1999995) + "89999"},
	} {
		t.Run(row.name, func(t *testing.T) {
			start := time.Now()
			got := Normalize(Number(row.raw))
			elapsed := time.Since(start)
			if got != row.want {
				t.Fatal("wrong exact key")
			}
			// A generous bound leaves margin above the expected tens of milliseconds.
			if elapsed >= 750*time.Millisecond {
				t.Fatalf("normalization took %s", elapsed)
			}
			t.Log(elapsed)
		})
	}
}

func TestAdjustedExponentOverflow(t *testing.T) {
	for _, row := range []struct {
		name, exponent string
		adjustment     int64
		want           string
	}{
		{"MinimumAdjustment", "-999999999999999999", math.MinInt64, "-10223372036854775807"},
		{"PositiveOverflow", "999999999999999999", 9223372036854775807, "10223372036854775806"},
		{"NegativeOverflow", "-999999999999999999", -9223372036854775807, "-10223372036854775806"},
		{"PositiveBoundary", "1", 9223372036854775806, "9223372036854775807"},
		{"NegativeBoundary", "-1", -9223372036854775807, "-9223372036854775808"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := adjustedExponent(row.exponent, row.adjustment); got != row.want {
				t.Fatalf("got %q want %q", got, row.want)
			}
		})
	}
}
