package throwaway

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

func TestLiveHomeScan(t *testing.T) {
	for _, row := range []struct {
		name              string
		setup             func(*testing.T, string)
		bound, unreadable bool
		names             []string
	}{
		{"regular", func(t *testing.T, h string) { liveScanPut(t, h, "data", 0600) }, false, false, []string{"data"}},
		{"inside", func(t *testing.T, h string) {
			liveScanPut(t, h, "data", 0600)
			if err := os.Symlink("data", filepath.Join(h, "link")); err != nil {
				t.Fatal(err)
			}
		}, false, false, []string{"data"}},
		{"outside", func(t *testing.T, h string) {
			if err := os.Symlink("../foreign", filepath.Join(h, "link")); err != nil {
				t.Fatal(err)
			}
		}, true, false, nil},
		{"unreadable", func(t *testing.T, h string) {
			liveScanPut(t, h, "data", 0000)
			t.Cleanup(func() {
				if err := os.Chmod(filepath.Join(h, "data"), 0600); err != nil {
					t.Error(err)
				}
			})
		}, false, true, nil},
		{"store_bound", func(t *testing.T, h string) { liveScanPut(t, h, "store", 0600) }, true, false, []string{"store"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			h := t.TempDir()
			row.setup(t, h)
			var names []string
			r, err := ScanLiveHomeStandalone(h, LiveScanOptions{Store: "store", StoreMax: 2, Visit: func(n string, b []byte, m uint32) {
				names = append(names, n)
				if string(b) != "payload" || m != 0600 {
					t.Fatalf("content or mode %q %o", b, m)
				}
			}})
			if err != nil || r.BoundReached != row.bound || r.Unreadable != row.unreadable || !reflect.DeepEqual(names, row.names) {
				t.Fatalf("scan %+v names %v err %v", r, names, err)
			}
		})
	}
}
func liveScanPut(t *testing.T, h, n string, m os.FileMode) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h, n), []byte("payload"), m); err != nil {
		t.Fatal(err)
	}
}

func TestLiveHomeModeUnchanged(t *testing.T) {
	h := t.TempDir()
	liveScanPut(t, h, "data", 0644)
	var mode uint32
	r, err := ScanLiveHomeStandalone(h, LiveScanOptions{Visit: func(_ string, _ []byte, m uint32) { mode = m }})
	info, e := os.Stat(filepath.Join(h, "data"))
	if err != nil || e != nil || r.Unreadable || mode != 0644 || info.Mode().Perm() != 0644 {
		t.Fatalf("mode %o scan %+v err %v", mode, r, errors.Join(err, e))
	}
}

func TestLiveHomeSpecial(t *testing.T) {
	h := t.TempDir()
	if e := syscall.Mkfifo(filepath.Join(h, "pipe"), 0600); e != nil {
		t.Fatal(e)
	}
	got, e := ScanLiveHomeStandalone(h, LiveScanOptions{Visit: func(string, []byte, uint32) { t.Fatal("special opened") }})
	if e != nil || got.BoundReached || got.Unreadable {
		t.Fatalf("scan %+v %v", got, e)
	}
}

func TestLiveHomeByteBounds(t *testing.T) {
	for _, row := range []struct {
		name        string
		file, total int64
		bound       bool
		want        []string
	}{
		{"complete", 7, 14, false, []string{"payload", "payload"}},
		{"file", 6, 14, true, []string{"payloa", "payloa"}},
		{"total", 7, 13, true, []string{"payload", "payloa"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			h := t.TempDir()
			liveScanPut(t, h, "a", 0600)
			liveScanPut(t, h, "b", 0600)
			var got []string
			r, e := scanLiveHome(h, LiveScanOptions{Visit: func(_ string, b []byte, _ uint32) { got = append(got, string(b)) }}, row.file, row.total)
			if e != nil || r.BoundReached != row.bound || r.Unreadable || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("scan %+v contents %v %v", r, got, e)
			}
		})
	}
}

func TestLiveHomeGrowth(t *testing.T) {
	for _, row := range []struct {
		name  string
		size  int
		store int64
		limit int64
		bound bool
	}{
		{"stable", 1, 100, 10, false}, {"changed", 3, 100, 10, true}, {"file", 12, 100, 10, true}, {"store", 8, 5, 10, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			h := t.TempDir()
			name := filepath.Join(h, "store")
			if e := os.WriteFile(name, []byte("a"), 0600); e != nil {
				t.Fatal(e)
			}
			var got []byte
			result, e := scanLiveHome(h, LiveScanOptions{Store: "store", StoreMax: row.store, Entry: func(_ string, _ os.FileInfo) {
				if e := os.WriteFile(name, make([]byte, row.size), 0600); e != nil {
					t.Fatal(e)
				}
			}, Visit: func(_ string, b []byte, _ uint32) { got = append([]byte(nil), b...) }}, row.limit, 100)
			if e != nil || result.BoundReached != row.bound || int64(len(got)) > row.limit || len(got) == 0 {
				t.Fatalf("result %+v bytes %d err %v", result, len(got), e)
			}
		})
	}
}

type liveGrowthFile struct {
	homeFile
	reader io.Reader
}

func (f liveGrowthFile) Read(b []byte) (int, error) { return f.reader.Read(b) }
func TestLiveHomeReadSentinel(t *testing.T) {
	for _, row := range []struct {
		name, extra string
		bound       bool
	}{{"stable", "", false}, {"grown", "x", true}} {
		t.Run(row.name, func(t *testing.T) {
			home := t.TempDir()
			liveScanPut(t, home, "data", 0600)
			hooks := defaultHomeHooks(func(root *os.Root, name string) (homeFile, error) {
				f, e := openHomeFile(root, name)
				if e != nil {
					return nil, e
				}
				return liveGrowthFile{homeFile: f, reader: io.MultiReader(f, strings.NewReader(row.extra))}, nil
			})
			var got []byte
			result, e := scanLiveHomeWith(home, LiveScanOptions{Visit: func(_ string, b []byte, _ uint32) { got = append([]byte(nil), b...) }}, 7, 7, hooks)
			if e != nil || result.BoundReached != row.bound || string(got) != "payload" {
				t.Fatalf("result %+v bytes %q err %v", result, got, e)
			}
		})
	}
}
