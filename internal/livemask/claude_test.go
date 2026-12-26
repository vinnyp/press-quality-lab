package livemask

import "testing"

func TestClaudeCredentialOnlyFullValue(t *testing.T) {
	m := NewClaudeCredential("synthetic_abcdefghijklmnopqrstuvwxyz0123456789")
	if !m.ContainsCredential("synthetic_abcdefghijklmnopqrstuvwxyz0123456789") {
		t.Fatal("full credential not recognized")
	}
	if m.ContainsCredential("abcdefghijklmnopqrstuvwxyz012345") {
		t.Fatal("partial run recognized")
	}
	m.StreamSpans("ghp_abcdefghijklmnopqrstuvwxyz0123456789")
	if n, _ := m.ValueTotals(); n != 1 {
		t.Fatal("Claude masker learned another value")
	}
	empty := NewClaudeCredential("")
	if n, _ := empty.ValueTotals(); n != 0 {
		t.Fatal("empty credential registered")
	}
}
func TestArtifactUnicodeSpans(t *testing.T) {
	m := NewClaudeCredential("é/private")
	text, spans := MaskArtifact("prefix é/private tail", m)
	if text != "prefix ********* tail" || len(spans) != 1 || spans[0] != (Span{Start: 7, End: 16}) {
		t.Fatal("Unicode span or character length incorrect")
	}
	if m.Scan(Result{Texts: []string{text}, Written: [][]Span{spans}}) {
		t.Fatal("generated stars failed scan")
	}
}
