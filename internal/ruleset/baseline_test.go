package ruleset

import (
	"fmt"
	"strings"
	"testing"
)

// QR22: a single approved entry must hold both foreign digests. They cannot
// be assembled from two approved entries or from an asserted approval name.
func TestBaselineApprovedPair(t *testing.T) {
	a, b, c, d := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64), strings.Repeat("d", 64)
	row := func(n int, j, c string) string {
		return fmt.Sprintf(`{"name":"rules-%d","judge":{"version":"1.1","digest":%q},"conformance":{"version":"2.0","digest":%q},"steering":{"version":"1.3","digest":%q}}`, n, j, c, a)
	}
	list := []byte(`{"approved":[` + row(1, a, b) + `,` + row(2, c, d) + `]}`)
	for _, r := range []struct {
		name, j, c string
		want       bool
	}{{"same_entry", a, b, true}, {"second_entry", c, d, true}, {"mixed_entries", a, d, false}, {"one_changed", a, c, false}} {
		t.Run(r.name, func(t *testing.T) {
			got, err := acceptsBaseline(Result{}, r.j, r.c, list)
			if err != nil || got != r.want {
				t.Fatal(got, err)
			}
		})
	}
}
