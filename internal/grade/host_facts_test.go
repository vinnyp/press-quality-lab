package grade

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestUnreadHostFacts(t *testing.T) {
	// QR1, QR3: failed and oversized reads are independently null, never exit 70.
	for _, bad := range []string{"kern.osproductversion", "kern.osversion", "hw.machine"} {
		for _, mode := range []string{"error", "oversize"} {
			t.Run(strings.ReplaceAll(bad, ".", "_")+"_"+mode, func(t *testing.T) {
				calls := map[string]int{}
				fields := ReadSystemFields(func(key string) (string, error) {
					calls[key]++
					if key == bad {
						if mode == "error" {
							return "", errors.New("unreadable")
						}
						return strings.Repeat("a", 33), nil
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
			})
		}
	}
	// 32 ASCII characters are retained, including the exact boundary.
	fields := ReadSystemFields(func(string) (string, error) { return strings.Repeat("a", 32), nil })
	if fields["os_version"] != strings.Repeat("a", 32) {
		t.Fatal(fields)
	}
}

// QR1: this test checks the clause's behavior.
func TestHostCharacterBounds(t *testing.T) {
	for _, row := range []struct {
		name, value string
		valid       bool
	}{
		{"ASCII32", strings.Repeat("a", 32), true}, {"ASCII33", strings.Repeat("a", 33), false},
		{"Unicode32", strings.Repeat("é", 32), true}, {"InvalidUTF8", string([]byte{0xff}), false},
	} {
		t.Run(row.name, func(t *testing.T) {
			fields := ReadSystemFields(func(string) (string, error) { return row.value, nil })
			for _, name := range []string{"os_version", "os_build", "arch"} {
				if row.valid {
					if fields[name] != row.value {
						t.Fatal(fields)
					}
				} else if fields[name] != nil {
					t.Fatal(fields)
				}
			}
		})
	}
}

// QR1: this test checks the clause's behavior.
func TestReadHostPlatform(t *testing.T) {
	old := readHostFields
	t.Cleanup(func() { readHostFields = old })
	readHostFields = func() (strictjson.Object, error) {
		return strictjson.Object{"os_version": "test", "os_build": "build", "arch": "arm64"}, nil
	}
	h, err := readHost()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		if h.Kind != "macos" || h.OperatingSystem != "darwin" || h.OSVersion == nil || *h.OSVersion != "test" {
			t.Fatalf("%+v", h)
		}
	} else {
		if h.Kind != "other" || h.OperatingSystem != "other" || h.OSVersion != nil || h.OSBuild != nil || h.Arch != nil {
			t.Fatalf("%+v", h)
		}
	}
}

func TestLinuxHostFacts(t *testing.T) {
	// QR1: non-macOS values are null even if a field reader returns strings.
	old := readHostFields
	t.Cleanup(func() { readHostFields = old })
	readHostFields = func() (strictjson.Object, error) {
		return strictjson.Object{"os_version": "6.1", "os_build": "synthetic", "arch": "x86_64"}, nil
	}
	h, err := readHostFor("linux")
	if err != nil || h.Kind != "other" || h.OperatingSystem != "other" || string(strictjson.Write(h.recordFields())) != "{\"arch\":null,\"os_build\":null,\"os_version\":null}\n" {
		t.Fatalf("%+v %v", h, err)
	}
}
