package record

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

func TestLiveWriterJSONEscapeChunks(t *testing.T) {
	for _, raw := range []string{`synthetic\u0026value`, `synthetic\\u0026value`, `\u0073\u0079\u006e\u0074\u0068\u0065\u0074\u0069\u0063\u0026\u0076\u0061\u006cu\u0065`, `\\u0073\\u0079\\u006e\\u0074\\u0068\\u0065\\u0074\\u0069\\u0063\\u0026\\u0076\\u0061\\u006cu\\u0065`} {
		for split := 1; split < len(raw); split++ {
			m := NewMasker(nil, nil)
			m.SetLive(livemask.New([]livemask.Credential{{Value: "synthetic&value"}}, nil))
			var out bytes.Buffer
			w := m.Writer(&out)
			for _, chunk := range []string{raw[:split], raw[split:]} {
				if _, err := w.Write([]byte(chunk)); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Flush(); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != strings.Repeat("*", len(raw)) {
				t.Fatalf("split %d: %q", split, got)
			}
		}
	}
}
