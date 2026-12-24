package throwaway

import (
	"testing"
	"time"
)

// QH25: the comparison's published limits are independent of host capacity.
func TestComparisonBounds(t *testing.T) {
	if got := defaultHomeHooks(openHomeFile).entryLimit; got != 100000 {
		t.Fatalf("entry bound %d, want 100000", got)
	}
	if MaxHomeDepth != 256 {
		t.Fatalf("depth bound %d, want 256", MaxHomeDepth)
	}
	if MaxWalkDuration != 30*time.Second {
		t.Fatalf("walk bound %s, want 30s", MaxWalkDuration)
	}
}
