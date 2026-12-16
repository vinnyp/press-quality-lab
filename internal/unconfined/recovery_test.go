package unconfined

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestOrphanStartIdentity(t *testing.T) {
	for _, row := range []struct {
		name, current string
		lookupErr     error
		want          bool
	}{
		{"matching_leader", "recorded", nil, true},
		{"reused_leader", "different", nil, false},
		{"missing_leader", "", os.ErrNotExist, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			stopped := false
			confirmed, err := stopOrphan(123, "recorded", func(pid int) (string, error) {
				if pid != 123 {
					t.Fatalf("lookup pid %d", pid)
				}
				return row.current, row.lookupErr
			}, func(pid int) error {
				if pid != 123 {
					t.Fatalf("stop pid %d", pid)
				}
				stopped = true
				return nil
			})
			if err != nil || confirmed != row.want || stopped != row.want {
				t.Fatalf("confirmed=%v stopped=%v error=%v, want %v", confirmed, stopped, err, row.want)
			}
		})
	}
}

func TestOrphanUnsafeGroups(t *testing.T) {
	own := uint64(syscall.Getpgrp())
	valid := uint64(123)
	if valid == own {
		valid++
	}
	for _, row := range []struct {
		name string
		pgid uint64
		want bool
	}{
		{"valid", valid, true},
		{"zero", 0, false},
		{"one", 1, false},
		{"own", own, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			stopped := false
			confirmed, err := stopOrphan(row.pgid, "recorded", func(int) (string, error) { return "recorded", nil }, func(int) error { stopped = true; return nil })
			if err != nil || confirmed != row.want || stopped != row.want {
				t.Fatalf("group %d: confirmed=%v stopped=%v error=%v, want %v", row.pgid, confirmed, stopped, err, row.want)
			}
		})
	}
}

func TestOrphanIdentityFault(t *testing.T) {
	fault := errors.New("identity unreadable")
	pgid := uint64(123)
	if pgid == uint64(syscall.Getpgrp()) {
		pgid++
	}
	for _, row := range []struct {
		name      string
		lookupErr error
		want      bool
	}{
		{"matching", nil, true},
		{"unreadable", fault, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			stopped := false
			confirmed, err := stopOrphan(pgid, "recorded", func(int) (string, error) { return "recorded", row.lookupErr }, func(int) error { stopped = true; return nil })
			if confirmed != row.want || stopped != row.want || !errors.Is(err, row.lookupErr) {
				t.Fatalf("identity: confirmed=%v stopped=%v error=%v, want %v / %v", confirmed, stopped, err, row.want, row.lookupErr)
			}
		})
	}
}
