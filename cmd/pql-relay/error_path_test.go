package main

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"testing"
)

func TestErrorPathCanaryFrame(t *testing.T) {
	for _, row := range []struct {
		name   string
		canary bool
	}{{"absent", false}, {"present", true}} {
		t.Run(row.name, func(t *testing.T) {
			var raw bytes.Buffer
			s := &session{writer: relaywire.NewWriter(&raw, 1024)}
			if err := s.Exchange(relay.Exchange{Invocation: "one", Canary: row.canary, Closed: "completed"}); err != nil {
				t.Fatal(err)
			}
			frame, err := relaywire.NewReader(&raw, 1024).Read()
			if err != nil {
				t.Fatal(err)
			}
			exchange, ok := frame.(*relaywire.Exchange)
			if !ok {
				t.Fatalf("frame %T", frame)
			}
			if exchange.Canary != row.canary {
				t.Fatal("canary fact lost")
			}
		})
	}
}
