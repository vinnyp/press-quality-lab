package record

import "testing"

func TestCredentialMaskHasNoLengthThreshold(t *testing.T) {
	m := NewMasker(nil, nil)
	m.AddDeclared("abc")
	if got := m.Mask("field=abc"); got != "field=abc" {
		t.Fatalf("offline threshold: %q", got)
	}
	m.AddCredential("abc")
	if got := m.Mask("field=abc"); got != "field=***" {
		t.Fatalf("credential field: %q", got)
	}
	m.AddCredential("")
	if got := m.Mask("field=YWJj"); got != "field=****" {
		t.Fatalf("encoded credential field: %q", got)
	}
}
