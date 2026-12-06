package throwaway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestU18HomeScanBoundDetails(t *testing.T) {
	for _, row := range []struct {
		name        string
		file, total int64
		want        string
	}{
		{"File", 6, 14, "per-file scan byte bound reached"},
		{"Total", 7, 13, "home total scan byte bound reached"},
	} {
		t.Run(row.name, func(t *testing.T) {
			home := t.TempDir()
			for _, name := range []string{"a", "b"} {
				if err := os.WriteFile(filepath.Join(home, name), []byte("payload"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			control, err := scanLiveHome(home, LiveScanOptions{}, 7, 14)
			if err != nil || control.BoundReached || control.Unreadable || len(control.LiveDetails) != 0 {
				t.Fatal(control, err)
			}
			got, err := scanLiveHome(home, LiveScanOptions{}, row.file, row.total)
			if err != nil || !got.BoundReached || !strings.Contains(strings.Join(got.LiveDetails, "\n"), row.want) {
				t.Fatal(got, err)
			}
		})
	}
}
