package grade

import (
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// isRefusalError counts a joined error by its first member only.
func TestIsRefusalError(t *testing.T) {
	refusal := failure(70, "QL29", "relay_bind")
	copyChanged := &plan.Fault{Rule: "QL21", Cause: "copy_changed"}
	fault := &plan.Fault{Rule: "QL8", Cause: "live source omitted final facts"}
	for _, row := range []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"refusal", refusal, true},
		{"changed copy", copyChanged, true},
		{"other QL21 cause", &plan.Fault{Rule: "QL21", Cause: "seed copy differs"}, false},
		{"other fault", fault, false},
		{"engine fault", failure(70, "QE16", "x"), false},
		{"refusal first", errors.Join(refusal, fault), true},
		{"fault first", errors.Join(fault, refusal), false},
		{"changed copy first", errors.Join(copyChanged, fault), true},
	} {
		if got := isRefusalError(row.err); got != row.want {
			t.Errorf("%s: got %v want %v", row.name, got, row.want)
		}
	}
}
