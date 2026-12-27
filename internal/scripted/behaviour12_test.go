//go:build scripted

package scripted

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

// QE1, QT5: 1.2 is used exactly when an invocation has a declared input digest.
func TestBehaviour12Stdin(t *testing.T) {
	original := readFile(t, kit+"/examples/behaviour-01.json")
	for _, version := range []string{"1.0", "1.1", "1.2"} {
		for _, input := range []bool{false, true} {
			t.Run(strings.ReplaceAll(version, ".", "_")+map[bool]string{false: "_absent", true: "_stdin"}[input], func(t *testing.T) {
				doc := decode(t, original)
				doc["behaviour_version"] = version
				invocation := obj(arr(doc["invocations"])[0])
				doc["invocations"] = array{invocation}
				key := obj(invocation["key"])
				if input {
					key["stdin"] = strings.Repeat("a", 64)
					key["home"] = "seed"
				}
				_, err := Read([]byte(passing), strictjson.Write(doc), nil)
				valid := input == (version == "1.2")
				if (err == nil) != valid {
					t.Fatalf("accepted=%v want %v: %v", err == nil, valid, err)
				}
				if valid && input {
					key["stdin"] = "not a digest"
					if _, err := Read([]byte(passing), strictjson.Write(doc), nil); err == nil {
						t.Fatal("invalid digest accepted")
					}
					key["stdin"] = strings.Repeat("a", 64)
					key["home"] = "empty"
					if _, err := Read([]byte(passing), strictjson.Write(doc), nil); err == nil {
						t.Fatal("discovery input accepted")
					}
				}
			})
		}
	}
}
