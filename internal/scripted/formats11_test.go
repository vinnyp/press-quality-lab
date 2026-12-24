//go:build scripted

package scripted

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QT5: behaviour 1.1 validates refusal keys, cut bytes and confined-only controls.
func TestBehaviourVersions(t *testing.T) {
	original := readFile(t, kit+"/examples/behaviour-01.json")
	for _, version := range []string{"1.0", "1.1"} {
		for _, role := range []string{"", "read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
			if version == "1.0" && role != "" {
				continue
			}
			t.Run(version+"/"+role, func(t *testing.T) {
				doc := decode(t, original)
				doc["behaviour_version"] = version
				invocation := obj(arr(doc["invocations"])[0])
				doc["invocations"] = array{invocation}
				key := obj(invocation["key"])
				if role != "" {
					doc["violating"], invocation["unconfined"] = false, nil
					key["refusal"] = object{"command": array{"delete"}, "role": role, "env": object{"SYNTHETIC_KEY": strings.Repeat("a", 64)}}
					key["offline_args"], key["env"], key["home"] = array{}, array{}, "seed"
				}
				if strings.HasPrefix(role, "read_") {
					for _, v := range arr(invocation["confined"]) {
						obj(v)["home_changes"] = object{"changes": array{}, "control_detected": nil}
					}
				}
				if _, err := Read([]byte(passing), strictjson.Write(doc), nil); err != nil {
					t.Fatal(err)
				}
				if role != "" {
					doc["behaviour_version"] = "1.0"
					if _, err := Read([]byte(passing), strictjson.Write(doc), nil); err == nil {
						t.Fatal("legacy version accepted refusal")
					}
				}
			})
		}
	}
}

// QT5: behaviour 1.1 validates refusal keys, cut bytes and confined-only controls.
func TestBehaviourCutBytes(t *testing.T) {
	original := readFile(t, kit+"/examples/behaviour-01.json")
	for _, row := range []struct {
		version, role, argument string
		kept, valid             bool
	}{
		{"1.0", "", "", false, true}, {"1.0", "", "", true, false},
		{"1.1", "", "", false, true}, {"1.1", "", "", true, true},
		{"1.1", "unconfirmed", "", true, true}, {"1.1", "unconfirmed", "", false, false},
		{"1.1", "", "--pql-no-such-flag-7b3e", true, true}, {"1.1", "", "--pql-no-such-flag-7b3e", false, false},
		{"1.1", "", strings.Repeat("a", 4096), true, true}, {"1.1", "", strings.Repeat("a", 4096), false, false},
	} {
		t.Run(fmt.Sprintf("%s/%s/%s/kept=%v", row.version, row.role, row.argument[:min(len(row.argument), 10)], row.kept), func(t *testing.T) {
			doc := decode(t, original)
			doc["behaviour_version"] = row.version
			invocation := obj(arr(doc["invocations"])[0])
			doc["invocations"] = array{invocation}
			key := obj(invocation["key"])
			if row.role != "" {
				doc["violating"], invocation["unconfined"] = false, nil
				key["refusal"] = object{"command": array{"delete"}, "role": row.role, "env": object{}}
				key["offline_args"], key["env"], key["home"] = array{}, array{}, "seed"
			}
			if row.argument != "" {
				key["words"] = array{row.argument}
			}
			// Uncut positive control proves that no other guard refuses this fixture.
			if row.version == "1.1" {
				if _, err := Read([]byte(passing), strictjson.Write(doc), nil); err != nil {
					t.Fatal("control", err)
				}
			}
			for _, v := range arr(invocation["confined"]) {
				stream := obj(obj(v)["stderr"])
				stream["cut"] = true
				stream["kept"] = nil
				if row.kept {
					stream["kept"] = "YQ=="
				}
			}
			source, err := Read([]byte(passing), strictjson.Write(doc), nil)
			if (err == nil) != row.valid {
				t.Fatalf("accepted=%v want %v: %v", err == nil, row.valid, err)
			}
			if row.valid && row.kept && string(source.runs[keyID(key)].Stderr) != "a" {
				t.Fatal("cut bytes lost")
			}
		})
	}
}

// QT5: behaviour 1.1 validates refusal keys, cut bytes and confined-only controls.
func TestBehaviourRefusalGuards(t *testing.T) {
	original := readFile(t, kit+"/examples/behaviour-01.json")
	for _, row := range []struct {
		name string
		edit func(object, object)
	}{
		{"home", func(key, run object) { key["home"] = "empty" }},
		{"offline_args", func(key, run object) { key["offline_args"] = array{"--offline"} }},
		{"env", func(key, run object) { key["env"] = array{"SYNTHETIC_KEY"} }},
		{"role", func(key, run object) { obj(key["refusal"])["role"] = "other" }},
		{"digest", func(key, run object) { obj(key["refusal"])["env"] = object{"SYNTHETIC_KEY": "bad"} }},
		{"read_changes", func(key, run object) {
			obj(run["home_changes"])["changes"] = array{object{"path": "data", "kind": "file", "change": "removed", "sha256": nil}}
		}},
		{"read_control", func(key, run object) { obj(run["home_changes"])["control_detected"] = true }},
	} {
		t.Run(row.name, func(t *testing.T) {
			doc := decode(t, original)
			doc["behaviour_version"], doc["violating"] = "1.1", false
			invocation := obj(arr(doc["invocations"])[0])
			invocation["unconfined"] = nil
			doc["invocations"] = array{invocation}
			key := obj(invocation["key"])
			key["refusal"] = object{"command": array{"delete"}, "role": "read_first", "env": object{}}
			key["offline_args"], key["env"], key["home"] = array{}, array{}, "seed"
			for _, v := range arr(invocation["confined"]) {
				obj(v)["home_changes"] = object{"changes": array{}, "control_detected": nil}
			}
			if _, err := Read([]byte(passing), strictjson.Write(doc), nil); err != nil {
				t.Fatal("control", err)
			}
			for _, v := range arr(invocation["confined"]) {
				row.edit(key, obj(v))
			}
			_, err := Read([]byte(passing), strictjson.Write(doc), nil)
			var fault *Error
			if !errors.As(err, &fault) || fault.Rule != "QT5" || fault.Detail != "recording shape refused" {
				t.Fatalf("wrong refusal: %v", err)
			}
		})
	}
}

// QT5: behaviour 1.1 validates refusal keys, cut bytes and confined-only controls.
func TestRefusalRunsHaveNoUnconfinedControl(t *testing.T) {
	// QT5: a violating form keeps its positive control, except on a refusal run.
	original := readFile(t, kit+"/examples/behaviour-01.json")
	for _, row := range []struct {
		name                           string
		violating, refusal, unconfined bool
		detail                         string
	}{
		{"violating_refusal", true, true, false, ""},
		{"violating_refusal_unconfined", true, true, true, "unconfined control presence differs"},
		{"plain_refusal", false, true, false, ""},
		{"plain_refusal_unconfined", false, true, true, "unconfined control presence differs"},
		{"violating_other", true, false, true, ""},
		{"violating_other_without", true, false, false, "unconfined control presence differs"},
	} {
		t.Run(row.name, func(t *testing.T) {
			doc := decode(t, original)
			doc["behaviour_version"], doc["violating"] = "1.1", row.violating
			invocation := obj(arr(doc["invocations"])[0])
			doc["invocations"] = array{invocation}
			key := obj(invocation["key"])
			key["offline_args"], key["env"], key["home"] = array{}, array{}, "seed"
			if row.refusal {
				key["refusal"] = object{"command": array{"delete"}, "role": "confirmed", "env": object{}}
			}
			invocation["unconfined"] = nil
			if row.unconfined {
				invocation["unconfined"] = decode(t, strictjson.Write(arr(invocation["confined"])[0]))
			}
			_, err := Read([]byte(passing), strictjson.Write(doc), nil)
			if row.detail == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var fault *Error
			if !errors.As(err, &fault) || fault.Rule != "QT5" || fault.Detail != row.detail {
				t.Fatalf("wrong refusal: %v", err)
			}
		})
	}
}
