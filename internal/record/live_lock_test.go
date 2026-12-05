package record_test

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"strings"
	"sync"
	"testing"
)

func TestLiveMaskerConcurrentSelection(t *testing.T) {
	m := record.NewMasker(nil, nil)
	lm := livemask.New(nil, nil)
	m.SetLive(lm)
	var out bytes.Buffer
	w := m.Writer(&out)
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 100 {
			m.SetLive(lm)
		}
	})
	wg.Go(func() {
		for range 100 {
			m.Mask("plain")
			m.Live()
			m.AddCanary("canary-value")
			m.AddCredential("credential-value")
		}
	})
	wg.Go(func() {
		for range 100 {
			if _, err := w.Write([]byte("plain\n")); err != nil {
				t.Error(err)
			}
			if err := w.Flush(); err != nil {
				t.Error(err)
			}
		}
	})
	wg.Wait()
	if got, want := out.String(), strings.Repeat("plain\n", 100); got != want {
		t.Fatalf("concurrent writer output: %q", got)
	}
	if m.Live() != lm || m.Mask("canary-value credential-value") != "************ ****************" {
		t.Fatal("live selection or registered values lost")
	}

}
func TestNilMaskerWriter(t *testing.T) {
	var m *record.Masker
	var out bytes.Buffer
	w := m.Writer(&out)
	if _, err := w.Write([]byte("plain")); err != nil {
		t.Fatal(err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if out.String() != "plain" {
		t.Fatal(out.String())
	}
}
