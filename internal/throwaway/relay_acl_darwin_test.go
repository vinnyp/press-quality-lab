//go:build darwin && macos_evidence

package throwaway

import (
	"os"
	"testing"
)

func TestRelayACL(t *testing.T) {
	for _, directory := range []bool{false, true} {
		path := t.TempDir()
		if !directory {
			path += "/relay"
			if err := os.WriteFile(path, []byte("synthetic"), 0700); err != nil {
				t.Fatal(err)
			}
		}
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := file.Close(); err != nil {
				t.Error(err)
			}
		}()
		if err := checkRelayFD(file, directory); err != nil {
			t.Fatal(err)
		}
		setDenyACL(t, path)
		defer setNoACL(t, path)
		if err := checkRelayFD(file, directory); err == nil || err.Error() != "relay extended ACL" {
			t.Fatal(err)
		}
	}
}
