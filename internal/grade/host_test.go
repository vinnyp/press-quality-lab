package grade

import (
	"strings"
	"testing"
)

func TestUnameFields(t *testing.T) {
	// QR3: an oversized host fact is unread; the remaining facts are retained.
	for _, row := range []struct {
		name, release, version, arch string
		overflow                     bool
	}{
		{"Normal", "6.1", "#1 SMP", "x86_64", false},
		{"LongVersion", "6.1", "#1 " + strings.Repeat("long ", 20), "x86_64", false},
		{"ReleaseOverflow", strings.Repeat("r", 33), "#1 SMP", "x86_64", true},
		{"BuildOverflow", "6.1", strings.Repeat("b", 33), "x86_64", true},
		{"ArchOverflow", "6.1", "#1 SMP", strings.Repeat("a", 33), true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := parseUname(row.release, row.version, row.arch)
			if row.overflow {
				field := "os_version"
				if row.name == "BuildOverflow" {
					field = "os_build"
				}
				if row.name == "ArchOverflow" {
					field = "arch"
				}
				if err != nil || got[field] != nil {
					t.Fatalf("overflow %v %v", got, err)
				}
				return
			}
			if err != nil || got["os_version"] != row.release || got["os_build"] != "#1" || got["arch"] != row.arch {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}
