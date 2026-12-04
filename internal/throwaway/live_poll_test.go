package throwaway

import (
	"os"
	"testing"
)

func TestLiveLeaderPolling(t *testing.T) {
	for _, state := range []string{"R", "S", "Z", "X", "gone"} {
		t.Run(state, func(t *testing.T) {
			scans := 0
			live, err := groupLiveAfterLeader(123, func(pid int) ([]string, error) {
				if pid != 123 {
					t.Fatalf("pid %d", pid)
				}
				if state == "gone" {
					return nil, os.ErrNotExist
				}
				return []string{state}, nil
			}, func(pid int) (bool, error) {
				scans++
				return true, nil // A surviving descendant still holds the invocation open.
			})
			want := 1
			if state == "R" || state == "S" {
				want = 0
			}
			if err != nil || !live || scans != want {
				t.Fatalf("live=%v scans=%d want=%d err=%v", live, scans, want, err)
			}
		})
	}
}
