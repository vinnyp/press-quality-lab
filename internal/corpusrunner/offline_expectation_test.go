//go:build scripted

package corpusrunner

import "testing"

func TestOfflineSurfaceExactComparison(t *testing.T) {
	_, want, _, _ := fixture(t, "case-001")
	for _, name := range []string{"missing", "extra"} {
		t.Run(name, func(t *testing.T) {
			got := clone(t, want)
			changed := false
			for _, value := range list(got["required"]) {
				check := object(value)
				if name == "missing" && check["surface"] == true {
					delete(check, "surface")
					changed = true
					break
				}
				if name == "extra" && check["surface"] == nil {
					check["surface"] = true
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("fixture does not exercise mark mutation")
			}
			assertError(t, compareInput(got, want), "field required differs or is absent")
		})
	}
}

// QR22: refusal changes the agreement and trace treatment, while preserving
// the original sealed case as an input to the difference checker.
