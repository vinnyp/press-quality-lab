package throwaway

import (
	"encoding/binary"
	"errors"
	"syscall"
	"testing"
)

func TestCleanupBulkMetadataBoundaries(t *testing.T) {
	// Darwin attrlist layout: common attributes, then the directory mount status
	// or file link count, and a relative name reference. All values are literals.
	for _, name := range []string{"directory", "mounted", "firmlink", "unknown_mount_status", "hardlink", "unknown_link_count"} {
		t.Run(name, func(t *testing.T) {
			row := make([]byte, 64)
			put := func(at int, v uint32) { binary.LittleEndian.PutUint32(row[at:], v) }
			put(0, 64)
			put(4, 0xa004000b)
			put(12, 4)
			put(28, 24)
			put(32, 7)
			put(36, 42)
			put(40, 2)
			copy(row[52:], "target\x00")
			switch name {
			case "mounted":
				put(48, 1)
			case "firmlink":
				put(44, 0x00800000)
			case "unknown_mount_status":
				put(12, 0)
			case "hardlink":
				put(12, 0)
				put(40, 1)
				put(16, 1)
				put(48, 2)
			case "unknown_link_count":
				put(12, 0)
				put(40, 1)
				put(16, 0)
				put(48, 2)
			}
			st, found, err := cleanupBulkStat(row, "target")
			switch name {
			case "mounted", "firmlink":
				if !errors.Is(err, errOtherDevice) || found {
					t.Fatalf("mounted entry accepted: %+v %t %v", st, found, err)
				}
			case "unknown_mount_status", "unknown_link_count":
				if !errors.Is(err, syscall.EACCES) || found {
					t.Fatalf("missing safety metadata accepted: %+v %t %v", st, found, err)
				}
			case "hardlink":
				if err != nil || !found || st.Nlink != 2 || st.Mode != 0x8000 || st.Dev != 42 {
					t.Fatalf("hardlink metadata: %+v %t %v", st, found, err)
				}
			default:
				if err != nil || !found || st.Mode != 0x4000 || st.Dev != 42 {
					t.Fatalf("directory metadata: %+v %t %v", st, found, err)
				}
			}
		})
	}
}
