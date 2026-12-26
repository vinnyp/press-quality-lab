package relay

import "testing"

func TestEscapedRequestFormsNormalized(t *testing.T) {
	cs := []Credential{{Env: "SYNTHETIC_KEY", Secret: true, Values: []string{"synthetic&supplied"}}}
	h := &Handler{cfg: Config{Credentials: cs}, wholeForms: wholeCredentialForms(cs)}
	if !h.wholeSuppliedForm("synthetic&supplied") {
		t.Fatal("plain control missed")
	}
	for _, raw := range []string{`synthetic\u0026 supplied`, `synthetic\\u0026\\u001b[0msupplied`} {
		if !h.wholeSuppliedForm(raw) {
			t.Fatalf("missed normalized request %q", raw)
		}
	}
}
