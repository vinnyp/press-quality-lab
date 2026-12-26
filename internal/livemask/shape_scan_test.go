package livemask

import (
	"reflect"
	"strings"
	"testing"
)

func TestShapeValues(t *testing.T) {
	v := "AKIA" + strings.Repeat("Z", 16)
	for _, r := range []struct {
		name, text string
		want       []string
	}{
		{"plain", v, []string{v}}, {"normalized", v[:8] + "\x1b[31m \n" + v[8:], []string{v}},
		{"right_edge", v + "Z", nil}, {"left_edge", "A" + v, nil}, {"outside_edge", "x" + v + "!", []string{v}},
	} {
		t.Run(r.name, func(t *testing.T) {
			if got := ShapeValues(r.text); !reflect.DeepEqual(got, r.want) {
				t.Fatalf("matches %v want %v", got, r.want)
			}
		})
	}
}

// QL47: output shape scans do not resolve JSON escapes at token boundaries.
func TestShapeValuesEscapedBoundary(t *testing.T) {
	const token = "npm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ"
	if got := ShapeValues("\n" + token); !reflect.DeepEqual(got, []string{token}) {
		t.Fatalf("literal line end matches %q", got)
	}
	for _, text := range []string{`\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`, `\\nnpm_abcdefghijklmnopqrstuvwxyzABCDEFGHIJ`} {
		if got := ShapeValues(text); len(got) != 0 {
			t.Fatalf("escaped line end matched %q", got)
		}
	}
}
