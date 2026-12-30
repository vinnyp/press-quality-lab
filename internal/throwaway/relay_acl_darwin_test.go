//go:build darwin && macos_evidence

package throwaway

import (
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"os/exec"
	"os/user"
	"testing"
)

func TestRelayACL(t *testing.T) {
	for _, directory := range []bool{false, true} {
		path := t.TempDir()
		if !directory {
			path += "/relay"
			if err := testexecfile.WriteFile(path, []byte("synthetic"), 0700); err != nil {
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
		if err := checkRelayFD(file, directory); err != nil {
			t.Fatalf("deny only: %v", err)
		}
		setNoACL(t, path)
		permission := "write"
		if directory {
			permission = "add_file"
		}
		if out, err := exec.Command("/bin/chmod", "+a", "everyone allow "+permission, path).CombinedOutput(); err != nil {
			t.Fatalf("allow ACL: %s %v", out, err)
		}
		if err := checkRelayFD(file, directory); err == nil || err.Error() != "relay extended ACL" {
			t.Fatalf("allow write accepted: %v", err)
		}
		setNoACL(t, path)
		owner, err := user.Current()
		if err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("/bin/chmod", "+a", owner.Username+" allow write", path).CombinedOutput(); err != nil {
			t.Fatalf("owner ACL: %s %v", out, err)
		}
		if err := checkRelayFD(file, directory); err == nil {
			t.Fatal("owner write accepted")
		}
		setNoACL(t, path)
		if err := checkRelayFD(file, directory); err != nil {
			t.Fatalf("empty ACL: %v", err)
		}
	}
}
