package throwaway

import (
	"errors"
	"os"
	"testing"
	"time"
)

func TestLiveLeaderPolling(t *testing.T) {
	failed := errors.New("lookup failed")
	for _, row := range []struct {
		name, state, group string
		fieldsErr, scanErr error
		scanLive, wantLive bool
		scans              int
	}{
		{"R", "R", "123", nil, nil, true, true, 0},
		{"S", "S", "123", nil, nil, true, true, 0},
		{"Z", "Z", "123", nil, nil, true, true, 1},
		{"X", "X", "123", nil, nil, true, true, 1},
		{"gone", "", "", os.ErrNotExist, nil, true, true, 1},
		{"wrong group", "R", "456", nil, nil, false, false, 1},
		{"Z ended", "Z", "123", nil, nil, false, false, 1},
		{"scan error", "Z", "123", nil, failed, false, false, 1},
		{"fields error", "", "", failed, nil, false, false, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			scans := 0
			live, err := groupLiveAfterLeader(123, func(pid int) ([]string, error) {
				if pid != 123 {
					t.Fatalf("pid %d", pid)
				}
				f := make([]string, 20)
				f[0], f[2] = row.state, row.group
				return f, row.fieldsErr
			}, func(pid int) (bool, error) {
				if pid != 123 {
					t.Fatalf("scan pid %d", pid)
				}
				scans++
				return row.scanLive, row.scanErr
			})
			wantErr := row.scanErr
			if row.fieldsErr != nil && !errors.Is(row.fieldsErr, os.ErrNotExist) {
				wantErr = row.fieldsErr
			}
			if live != row.wantLive || scans != row.scans || !errors.Is(err, wantErr) {
				t.Fatalf("live=%v scans=%d err=%v; want %v %d %v", live, scans, err, row.wantLive, row.scans, wantErr)
			}
		})
	}
}

func TestLiveStableGroupScans(t *testing.T) {
	for _, row := range []struct {
		name         string
		lists        [][]int
		live         int
		scans, reads int
		want         bool
	}{
		{"stable zombies", [][]int{{123}, {123}}, 0, 2, 2, false},
		{"empty", [][]int{{}, {}}, 0, 2, 0, false},
		{"churn", [][]int{{123}, {123, 456}, {123, 456}}, 0, 3, 5, false},
		{"new child", [][]int{{123}, {123, 456}}, 456, 2, 3, true},
		{"early live", [][]int{{123, 456}}, 123, 1, 1, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			scans, reads := 0, 0
			got, err := scanGroupListings(123, func() ([]int, error) {
				if scans >= len(row.lists) {
					t.Fatal("excess scan")
				}
				ids := row.lists[scans]
				scans++
				return ids, nil
			}, func(id int) ([]string, error) {
				reads++
				f := make([]string, 20)
				f[0], f[2], f[3] = "Z", "123", "123"
				if id == row.live {
					f[0] = "S"
				}
				return f, nil
			})
			if err != nil || got != row.want || scans != row.scans || reads != row.reads {
				t.Fatalf("live=%v scans=%d reads=%d err=%v", got, scans, reads, err)
			}
		})
	}
}

// QL21 starts a new session; QL34 explicitly excludes escaped descendants.
func TestRound4SessionChurn(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		scans := 0
		start := time.Now()
		got, err := scanGroupListings(123, func() ([]int, error) {
			scans++
			if scans > 8 {
				t.Fatal("unbounded scan")
			}
			return []int{123, 1000 + scans}, nil
		}, func(id int) ([]string, error) {
			f := make([]string, 20)
			f[0], f[2], f[3] = "Z", "123", "123"
			if foreign && id != 123 {
				f[0], f[2], f[3] = "S", "999", "999"
			}
			return f, nil
		})
		wantScans := 8
		if foreign {
			wantScans = 2
		}
		if time.Since(start) < time.Duration(scans-1)*time.Millisecond {
			t.Fatal("scans did not pause")
		}
		if err != nil || got != !foreign || scans != wantScans {
			t.Fatalf("foreign=%v live=%v scans=%d err=%v", foreign, got, scans, err)
		}
	}
}
