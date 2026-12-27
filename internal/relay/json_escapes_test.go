package relay

import "testing"

func TestJSONResolvedCredentialRecognition(t *testing.T) {
	credentials := []Credential{{Env: "SYNTHETIC_KEY", Secret: true, Values: []string{"synthetic&supplied"}, BadValues: []string{"synthetic&badkey"}}}
	h := &Handler{cfg: Config{Credentials: credentials}, badForms: credentialForms(credentials, true), wholeForms: wholeCredentialForms(credentials)}
	for _, text := range []string{`synthetic\u0026supplied`, `synthetic\\u0026supplied`} {
		if !h.wholeSuppliedForm(text) {
			t.Errorf("whole supplied form missed %q", text)
		}
	}
	for _, text := range []string{`{"key":"synthetic\u0026badkey"}`, `{"key":"synthetic\\u0026badkey"}`} {
		if !h.suppliedForm(text, true) {
			t.Errorf("canary form missed %q", text)
		}
	}
	if h.wholeSuppliedForm(`synthetic\\\\u0026supplied`) {
		t.Fatal("third partial reading accepted")
	}
}
