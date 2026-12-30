package throwaway

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPR16ScanEdges(t *testing.T) {
	// QP12, QP13: each isolated bound leaves an otherwise complete scan.
	const value = "canary_boundary_value"
	for _, row := range []struct {
		name string
		size int
		cut  bool
		want ScanResult
	}{
		{"Stdout", len(value), false, ScanResult{Leaks: []ScanLeak{{Place: "stdout", Encoding: "literal"}}}},
		{"PastStream", (1 << 20) + 1, false, ScanResult{BoundReached: true}},
		{"CutStream", 0, true, ScanResult{BoundReached: true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			data := []byte(strings.Repeat("!", max(0, row.size-len(value))) + value)
			if row.size == 0 {
				data = nil
			}
			if row.name != "Stdout" {
				control := data
				want := ScanResult{}
				if row.name == "PastStream" {
					control = append([]byte(nil), data[1:]...)
					want = ScanResult{Leaks: []ScanLeak{{Place: "stdout", Encoding: "literal"}}}
				}
				got, err := ScanHomeStandalone(t.TempDir(), "", []ScanForm{{Name: "literal", Text: value}}, control, nil, false)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("control %+v err=%v want=%+v", got, err, want)
				}
			}
			got, err := ScanHomeStandalone(t.TempDir(), "", []ScanForm{{Name: "literal", Text: value}}, data, nil, row.cut)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("scan %+v err=%v want=%+v", got, err, row.want)
			}
		})
	}
	t.Run("PastFile", func(t *testing.T) {
		home := t.TempDir()
		path := filepath.Join(home, "only")
		if err := os.WriteFile(path, []byte("clean"), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := ScanHomeStandalone(home, "", []ScanForm{{Name: "literal", Text: value}}, nil, nil, false)
		if err != nil || !reflect.DeepEqual(got, ScanResult{}) {
			t.Fatalf("control %+v %v", got, err)
		}
		if err := os.Truncate(path, (16<<20)+1); err != nil {
			t.Fatal(err)
		}
		got, err = ScanHomeStandalone(home, "", []ScanForm{{Name: "literal", Text: value}}, nil, nil, false)
		if err != nil || !reflect.DeepEqual(got, ScanResult{BoundReached: true}) {
			t.Fatalf("scan %+v %v", got, err)
		}
	})
}

func TestPR16StoreTargetContinues(t *testing.T) {
	// QP8: an empty side file cannot hide a later nonempty store file.
	for _, side := range []string{"store-wal", "store-journal"} {
		t.Run(strings.TrimPrefix(side, "store-"), func(t *testing.T) {
			snapshot := HomeSnapshot{Entries: []HomeEntry{{Path: "store", Kind: "file"}, {Path: side, Kind: "file"}, {Path: "store-z", Kind: "file", Size: 7}}}
			if !StoreTarget(snapshot, "store", nil) {
				t.Fatal("empty side file hid later store content")
			}
		})
	}
}

func TestEmptyHomePrivateTemp(t *testing.T) {
	// QH12: a new home's private temporary directory exists and is empty.
	home := filepath.Join(t.TempDir(), "home")
	if err := EmptyHomeStandalone(home); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(home, ".pql-tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary entries=%v err=%v", entries, err)
	}
}
