package livemask

import (
	"reflect"
	"testing"
)

func TestRecordingFieldDoesNotRetainText(t *testing.T) {
	m := New([]Credential{{Value: "synthetic-claude-credential"}}, nil)
	for range 4096 {
		text, spans := m.RecordingField("synthetic-claude-credential")
		if text != "pqlmasked00000001" || !reflect.DeepEqual(spans, []Span{{Start: 0, End: 17}}) {
			t.Fatalf("recording field: %q %v", text, spans)
		}
		if m.Scan(Result{Texts: []string{text}, Written: [][]Span{spans}}) {
			t.Fatal("generated mask failed scan")
		}
	}
	if len(m.texts) != 0 {
		t.Fatalf("retained %d durable fields", len(m.texts))
	}
}

func TestRecordingFieldDiscoversShapes(t *testing.T) {
	m := New(nil, nil)
	text, spans := m.RecordingField("ghp_abcdefghijklmnopqrstuvwxyz0123456789")
	if text != "pqlmasked00000001" || len(spans) != 1 || spans[0] != (Span{Start: 0, End: 17}) {
		t.Fatalf("secret shape kept: %q %v", text, spans)
	}
	if m.Scan(Result{Texts: []string{text}, Written: [][]Span{spans}}) {
		t.Fatal("shape mask failed scan")
	}
}
