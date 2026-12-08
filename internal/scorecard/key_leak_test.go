package scorecard

import (
	"github.com/vinnyp/press-quality-lab/internal/record"
	"strings"
	"testing"
)

func TestKeyLeakListing(t *testing.T) {
	doc := fixture()
	ob := observed(doc)
	ob["key_leak"] = object{"key_file": "auth", "exempt_shapes": array{object{"place": "stdout", "encoding": "known_shape"}}}
	s := render(t, doc, record.EvidenceCopy{})
	for _, want := range []string{"key file: auth", "response or seed supplied shape: stdout", "Writes outside the scanned places are unseen."} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in %s", want, s)
		}
	}
}
