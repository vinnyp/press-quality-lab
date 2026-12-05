package record

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"strings"
	"testing"
)

func TestLiveWriterProgressBeforeExit(t *testing.T) {
	const key = "synthetic-stream-secret"
	m := NewMasker(nil, nil)
	m.SetLive(livemask.New([]livemask.Credential{{Value: key}}, nil))
	var out bytes.Buffer
	w := m.Writer(&out)
	for range 32 {
		if _, err := w.Write([]byte("line=" + key + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Count(out.String(), "line=") != 32 || strings.Contains(out.String(), key) {
		t.Fatalf("lines held or leaked: %q", out.String())
	}
	for range 32 {
		if _, err := w.Write([]byte(strings.Repeat("!", 4096))); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.livePending) > 6*len(key) {
		t.Fatalf("pending=%d", len(w.livePending))
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
}

func TestLiveWriterLongNormalizedValue(t *testing.T) {
	const value = "synthetic-environment-value"
	m := NewMasker(nil, nil)
	m.SetLive(livemask.New(nil, []string{value}))
	var out bytes.Buffer
	w := m.Writer(&out)
	for _, part := range []string{value[:8] + strings.Repeat("\t", 1024), value[8:] + "\n"} {
		if _, err := w.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if normalized := strings.Join(strings.Fields(out.String()), ""); strings.Contains(normalized, value) {
		t.Fatal("normalized environment value leaked across writes")
	}
}
