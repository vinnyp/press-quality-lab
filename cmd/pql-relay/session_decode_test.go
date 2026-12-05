package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestSessionRequestDecodeAttribution(t *testing.T) {
	for _, requestUnconfirmed := range []bool{false, true} {
		var b bytes.Buffer
		s := &session{writer: relaywire.NewWriter(&b, 1024)}
		if err := s.Exchange(relay.Exchange{Invocation: "one", Closed: "completed", MaskingUnconfirmed: true, RequestMaskingUnconfirmed: requestUnconfirmed}); err != nil {
			t.Fatal(err)
		}
		f, err := relaywire.NewReader(&b, 1024).Read()
		if err != nil {
			t.Fatal(err)
		}
		exchange, ok := f.(*relaywire.Exchange)
		if !ok {
			t.Fatalf("frame %T", f)
		}
		var attr map[string]any
		if err = json.Unmarshal(exchange.Attribution, &attr); err != nil {
			t.Fatal(err)
		}
		if attr["masking_unconfirmed"] != true || attr["request_masking_unconfirmed"] != requestUnconfirmed {
			t.Fatalf("attribution %s", exchange.Attribution)
		}
	}
}
