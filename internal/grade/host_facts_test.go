package grade

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"strings"
	"testing"
)

func TestUnreadHostFacts(t *testing.T) {
	// QR1, QR3: failed and oversized reads are independently null, never exit 70.
	for _, bad := range []string{"kern.osproductversion", "kern.osversion", "hw.machine"} {
		for _, mode := range []string{"error", "oversize"} {
			t.Run(bad+"_"+mode, func(t *testing.T) {
				calls := map[string]int{}
				fields := ReadSystemFields(func(key string) (string, error) {
					calls[key]++
					if key == bad {
						if mode == "error" {
							return "", errors.New("unreadable")
						}
						return strings.Repeat("é", 17), nil
					}
					return "synthetic", nil
				})
				names := map[string]string{"kern.osproductversion": "os_version", "kern.osversion": "os_build", "hw.machine": "arch"}
				for key, name := range names {
					if calls[key] != 1 {
						t.Fatalf("read %s %d times", key, calls[key])
					}
					if key == bad {
						if fields[name] != nil {
							t.Fatalf("%s: %v", name, fields)
						}
					} else if fields[name] != "synthetic" {
						t.Fatalf("lost %s: %v", name, fields)
					}
				}
				fields["kind"] = "macos"
				h := HostFromSystem(fields)
				if bad == "kern.osproductversion" {
					l, err := standing.Parse(standing.EmbeddedBytes())
					if err != nil {
						t.Fatal(err)
					}
					status, refs := l.Match(h.Kind, h.OSVersion)
					if h.OSVersion != nil || status != "flagged" || len(refs) != 0 {
						t.Fatalf("host %+v standing %s %v", h, status, refs)
					}
				}
			})
		}
	}
	// 32 bytes are retained, including the exact boundary.
	fields := ReadSystemFields(func(string) (string, error) { return strings.Repeat("a", 32), nil })
	if fields["os_version"] != strings.Repeat("a", 32) {
		t.Fatal(fields)
	}
}
