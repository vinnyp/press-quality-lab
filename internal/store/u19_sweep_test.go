package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestU19StartupSweep(t *testing.T) {
	for _, row := range []string{"named", "unnamed", "clock"} {
		t.Run(row, func(t *testing.T) {
			s := u10Store(t)
			issued := time.Now().Add(-48 * time.Hour)
			nonce := u10Issue(t, s, issued, nil)
			pending := filepath.Join(s.root, "approvals", nonceName(nonce)+".pending")
			spared := ""
			now := issued.Add(48 * time.Hour)
			if row == "named" {
				spared = nonce
			}
			if row == "clock" {
				now = issued.Add(time.Hour)
			}
			reopened, err := NewWithApprovalSweep(s.root, now, spared)
			if err != nil {
				t.Fatal(err)
			}
			_, err = os.Stat(pending)
			if row == "unnamed" {
				if !os.IsNotExist(err) {
					t.Fatalf("unnamed expired file survived: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal("pending removed at startup", err)
			}
			if err = reopened.SweepApprovals(issued.Add(48 * time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(pending); !os.IsNotExist(err) {
				t.Fatalf("later sweep spared pending file: %v", err)
			}
		})
	}
}
