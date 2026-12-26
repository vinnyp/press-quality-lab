package credentialtext

import (
	"reflect"
	"testing"
)

func TestJSONEscapesResolvedBytes(t *testing.T) {
	for _, tt := range []struct{ name, raw, want string }{
		{"simple", `\"\\\/\b\f\n\r\t`, "\"\\/\b\f\n\r\t"},
		{"hex_case", `\u003e\u003E`, ">>"},
		{"surrogate_pair", `\ud83D\uDe00`, "😀"},
		{"lone_high", `\ud800`, `\ud800`},
		{"lone_low", `\udc00`, `\udc00`},
		{"high_nonlow", `\ud800\u0061`, `\ud800a`},
		{"unknown", `\x\u00xz\u12\`, `\x\u00xz\u12\`},
		{"left_to_right", `\\n`, `\n`},
		{"any_text", `not_json:\u0026`, "not_json:&"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := Normalized(tt.raw, 3); got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestJSONEscapesOriginalIntervals(t *testing.T) {
	for _, tt := range []struct {
		name, raw, want string
		mode            int
		spans           []Span
	}{
		{"whole_escape", `x\u0026y`, "x&y", 3, []Span{{0, 1}, {1, 7}, {7, 8}}},
		{"utf8_pair", `\ud83d\ude00`, "😀", 3, []Span{{0, 12}, {0, 12}, {0, 12}, {0, 12}}},
		{"second_origin", `x\\u0026y`, "x&y", 4, []Span{{0, 1}, {1, 8}, {8, 9}}},
		{"unchanged", "no_backslash", "no_backslash", 3, nil},
		{"unknown", `\x`, `\x`, 4, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, spans := Normalized(tt.raw, tt.mode)
			if got != tt.want || !reflect.DeepEqual(spans, tt.spans) {
				t.Fatalf("got %q %v want %q %v", got, spans, tt.want, tt.spans)
			}
		})
	}
}

func TestJSONEscapesPlainReadingAllocation(t *testing.T) {
	total := 0
	allocations := testing.AllocsPerRun(10, func() {
		for reading := range Readings("plain_text") {
			total += len(reading.Text)
		}
	})
	if total != 330 {
		t.Fatalf("reading count: %d", total)
	}
	if allocations != 0 {
		t.Fatalf("unchanged text allocated %.0f times", allocations)
	}
}

func TestJSONEscapesReadingClasses(t *testing.T) {
	for _, tt := range []struct {
		raw   string
		modes []int
	}{
		{"plain", []int{0, 1, 2}},
		{`x\u0026y`, []int{0, 1, 2, 3, 5, 6}},
		{`x\\u0026y`, []int{0, 1, 2, 3, 5, 6, 4, 7, 8}},
	} {
		var modes []int
		for reading := range Readings(tt.raw) {
			modes = append(modes, reading.Mode)
		}
		if !reflect.DeepEqual(modes, tt.modes) {
			t.Fatalf("%q: modes %v want %v", tt.raw, modes, tt.modes)
		}
	}
}
