package throwaway

import "testing"

func TestRelayOwnership(t *testing.T) {
	for _, row := range []struct {
		uid, euid uint32
		allowed   bool
	}{{0, 501, true}, {501, 501, true}, {502, 501, false}} {
		if err := checkRelayOwnership(row.uid, row.euid); (err == nil) != row.allowed {
			t.Fatalf("%+v: %v", row, err)
		}
	}
}
