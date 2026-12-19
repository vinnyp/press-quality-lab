package unconfined

import (
	"bytes"
	"reflect"
	"testing"
)

func TestClaudePartialCountsAndScanning(t *testing.T) {
	for _, channel := range []string{"stdout", "stderr"} {
		t.Run(channel, func(t *testing.T) {
			var counts []int
			found := 0
			r := newClaudeReader(nil, channel, ClaudeOptions{ScanOverlap: 20, LineLimit: 8, StderrLimit: 8,
				Partial: func(n int) { counts = append(counts, n) },
				Scan:    func(raw []byte) bool { return bytes.Contains(raw, []byte("synthetic-credential")) },
				Found:   func(string) { found++ },
			})
			r.consume([]byte("12345"))
			r.consume([]byte("6789"))
			r.consume([]byte("\nsynthetic-"))
			r.consume([]byte("credential"))
			if channel == "stdout" && !reflect.DeepEqual(counts, []int{5, 9, 10, 20}) {
				t.Fatalf("partial counts=%v", counts)
			}
			if channel == "stderr" && len(counts) != 0 {
				t.Fatalf("stderr partial counts=%v", counts)
			}
			if found != 1 {
				t.Fatalf("credential matches after bound=%d", found)
			}
			if len(r.line) > 8 {
				t.Fatal("retention exceeded")
			}
		})
	}
}
