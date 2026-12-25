//go:build !scripted

package scripted

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func collectInspectionFixture(t *testing.T, _, _ string) (plan.Plan, []collect.Check) {
	t.Helper()
	t.Skip("requires the scripted source")
	return plan.Plan{}, nil
}
