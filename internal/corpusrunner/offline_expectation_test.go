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

func TestOfflineInventoryAdapters(t *testing.T) {
	c, _, subject, _ := fixture(t, "case-003")
	original := len(c.Invocations)
	traceCase, err := offlineTraceCase(c, subject)
	if err != nil {
		t.Fatal(err)
	}
	if len(traceCase.Invocations) != original+5 || len(c.Invocations) != original {
		t.Fatal("additional discovery requests not isolated to the runner copy")
	}
	found := false
	for _, key := range traceCase.Invocations {
		words := list(object(key)["words"])
		if spelling(words) == `["account","--help"]` {
			found = true
		}
	}
	if !found {
		t.Fatal("authored command words changed order")
	}
	c, _, _, _ = fixture(t, "case-004")
	agreementCase, err := offlineAgreementCase(c)
	if err != nil {
		t.Fatal(err)
	}
	if spelling(agreementCase.Expect["exit_code"]) != "0" || spelling(c.Expect["exit_code"]) != "4" {
		t.Fatal("agreement exit did not come from the inventory")
	}
	c, _, subject, _ = fixture(t, "case-947")
	traceCase, err = offlineTraceCase(c, subject)
	if err != nil || traceCase.Kind != "judge-checked" || len(traceCase.Invocations) != 6 {
		t.Fatalf("accepted version's discovery: %+v %v", traceCase, err)
	}
	c.ID = "unlisted_case"
	traceCase, err = offlineTraceCase(c, subject)
	if err != nil || traceCase.Kind != "derivation-only" || len(traceCase.Invocations) != 0 {
		t.Fatal("unlisted rejection allowed calls", err)
	}
}

// QR22: refusal changes the agreement and trace treatment, while preserving
// the original sealed case as an input to the difference checker.
func TestOfflineLegacyRefusalAdapters(t *testing.T) {
	c, _, subject, _ := fixture(t, "case-132")
	agreementCase, err := offlineAgreementCase(c)
	if err != nil || agreementCase.Kind != "derivation-only" || agreementCase.Expect["rule"] != "QR22" || spelling(agreementCase.Expect["exit_code"]) != "2" {
		t.Fatal(agreementCase, err)
	}
	traceCase, err := offlineTraceCase(c, subject)
	if err != nil || traceCase.Kind != "derivation-only" {
		t.Fatal(traceCase, err)
	}
	if c.Kind != "judge-checked" || c.Expect["rule"] == "QR22" {
		t.Fatal("sealed input changed", c)
	}
}
