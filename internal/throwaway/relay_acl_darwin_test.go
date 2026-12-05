//go:build darwin && macos_evidence

package throwaway

import (
	"encoding/binary"
	"os"
	"os/exec"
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
		if err := checkRelayFD(file, directory); err != nil {
			t.Fatalf("empty ACL: %v", err)
		}
	}
}

func TestRelayACLParse(t *testing.T) {
	for _, size := range []uint32{0, 8, 11, 4097} {
		buf := make([]byte, 4096)
		binary.LittleEndian.PutUint32(buf, size)
		if err := parseRelayACL(buf); err == nil {
			t.Fatalf("short ACL accepted: %d", size)
		}
	}
}

func TestRelayACLEntries(t *testing.T) {
	for _, row := range []struct {
		name           string
		kind, rights   uint32
		owner, allowed bool
	}{
		{"permitread", 1, 1 << 1, false, true},
		{"permitowner", 1, 1 << 2, true, true},
		{"denywrite", 2, 1 << 2, false, true},
		{"permitwrite", 1, 1 << 2, false, false},
		{"permitappend", 1, 1 << 5, false, false},
		{"permitdeletechild", 1, 1 << 6, false, false},
		{"permitdelete", 1, 1 << 4, false, false},
		{"permitsecurity", 1, 1 << 12, false, false},
		{"permitownerchange", 1, 1 << 13, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			buf := make([]byte, 80)
			binary.LittleEndian.PutUint32(buf, 80)
			binary.LittleEndian.PutUint32(buf[4:], 8)
			binary.LittleEndian.PutUint32(buf[8:], 68)
			binary.LittleEndian.PutUint32(buf[12:], 0x012cc16d)
			buf[16] = 1 // owner GUID
			binary.LittleEndian.PutUint32(buf[48:], 1)
			buf[56] = 2 // another principal's GUID
			if row.owner {
				buf[56] = 1
			}
			binary.LittleEndian.PutUint32(buf[72:], row.kind)
			// Positive control: the entry grants no write right.
			if err := parseRelayACL(buf); err != nil {
				t.Fatal("nonwrite control", err)
			}
			binary.LittleEndian.PutUint32(buf[76:], row.rights)
			if err := parseRelayACL(buf); (err == nil) != row.allowed {
				t.Fatalf("ACL rights %#x: %v", row.rights, err)
			}
		})
	}
}
