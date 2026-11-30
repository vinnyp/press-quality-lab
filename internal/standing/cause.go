package standing

import "github.com/vinnyp/press-quality-lab/internal/observe"

// GateCause returns nil for a passed gate, not_run before it ran, or QE12's
// first matching cause. Aggregate variant fields are deliberately not read.
func GateCause(ran bool, kind string, arch *string, c observe.Controls) *string {
	cause := ""
	if !ran {
		cause = "not_run"
	} else if kind == "other" {
		cause = "not_macos"
	} else {
		variants := []observe.VariantResult{c.SubjectVariant, c.ComputationVariant}
		for _, code := range []int{65, 71} {
			for _, v := range variants {
				if v.SandboxExecExit != nil && *v.SandboxExecExit == code {
					if code == 65 {
						cause = "profile_rejected"
					} else {
						cause = "nested_sandbox"
					}
					return &cause
				}
			}
		}
		if !c.SubjectVariant.Applied || !c.ComputationVariant.Applied {
			cause = "not_applied"
		} else if arch == nil || *arch != "arm64" {
			cause = "self_test_architecture"
		} else if !c.SelfTestPassed {
			cause = "self_test_failed"
		}
	}
	if cause == "" {
		return nil
	}
	return &cause
}
