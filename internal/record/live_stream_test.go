package record

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"strings"
	"testing"
	"unicode/utf8"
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

func TestFlushMovesOfflinePendingToLive(t *testing.T) {
	const value = "pending-value"
	m := NewMasker(nil, []string{value})
	var out bytes.Buffer
	w := m.Writer(&out)
	if _, err := w.Write([]byte("diag=" + value[:8])); err != nil {
		t.Fatal(err)
	}
	m.SetLive(livemask.New(nil, []string{value[:8]}))
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "diag=********"; got != want {
		t.Fatalf("pre-live pending dropped: %q want %q", got, want)
	}
}

func TestLiveWriterLongBasicUser(t *testing.T) {
	user := strings.Repeat("u", 1024)
	value := "basic-value"
	lm := livemask.New(nil, nil)
	lm.AddBasic(user, value)
	m := NewMasker(nil, nil)
	m.SetLive(lm)
	composite := base64.StdEncoding.EncodeToString([]byte(user + ":" + value))
	var out bytes.Buffer
	w := m.Writer(&out)
	for _, part := range []string{composite[:1100], composite[1100:] + "\n"} {
		if _, err := w.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), strings.Repeat("*", len(composite))+"\n"; got != want {
		t.Fatalf("long Basic stream leaked: %q", got)
	}
}

func TestLiveWriterRetainsRuneBoundary(t *testing.T) {
	m := NewMasker(nil, nil)
	m.SetLive(livemask.New(nil, []string{"value-ten!!"}))
	var out bytes.Buffer
	w := m.Writer(&out)
	text := strings.Repeat("😀", 25)
	if _, err := w.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !utf8.ValidString(got) || got != strings.Repeat("😀", 8) {
		t.Fatalf("split UTF-8 rune: %q", got)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if out.String() != text {
		t.Fatal("rune bytes lost across flush")
	}
}

func TestLiveWriterFreshShapeAfterLearnedBound(t *testing.T) {
	lm := livemask.New(nil, nil)
	lm.LimitLearned(4096, 256<<10)
	for i := 0; i < 4096; i++ {
		lm.AddValue(fmt.Sprintf("value-%08d", i))
	}
	if !lm.LearnedBound() {
		t.Fatal("fixture did not reach bound")
	}
	m := NewMasker(nil, nil)
	m.SetLive(lm)
	var out bytes.Buffer
	w := m.Writer(&out)
	shape := fmt.Sprintf("AKIA%016d", 9999)
	if _, err := w.Write([]byte("error: " + shape + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "error: ********************\n" {
		t.Fatalf("fresh shape leaked: %q", got)
	}
}
