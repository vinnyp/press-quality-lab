//go:build scripted || necessity_test

package scripted

import "strings"

func refusalKeyShape(v any) bool {
	return fields(v, map[string]predicate{
		"command": list(func(v any) bool { return stringValue(v) && textValue(v) != "" }),
		"role":    enum("read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"),
		"env": func(v any) bool {
			o, ok := v.(object)
			if !ok || len(o) > 256 {
				return false
			}
			for name, value := range o {
				if !pattern(`^[A-Za-z_][A-Za-z0-9_]*$`)(name) || !pattern(`^[0-9a-f]{64}$`)(value) {
					return false
				}
			}
			return true
		},
	})
}

var longArgumentRecordingWord = strings.Repeat("a", 4096)

func recordingVersionRules(doc object) bool {
	legacy := doc["behaviour_version"] == "1.0"
	hasStdin := false
	for _, v := range arr(doc["invocations"]) {
		invocation := obj(v)
		key := obj(invocation["key"])
		if _, present := key["stdin"]; present {
			hasStdin = true
			if doc["behaviour_version"] != "1.2" {
				return false
			}
		}
		refusal, present := key["refusal"]
		if legacy && present {
			return false
		}
		needsBytes := present
		for _, word := range arr(key["words"]) {
			if word == "--pql-no-such-flag-7b3e" || word == longArgumentRecordingWord {
				needsBytes = true
			}
		}
		runs := append(array{}, arr(invocation["confined"])...)
		if invocation["unconfined"] != nil {
			runs = append(runs, invocation["unconfined"])
		}
		for _, v := range runs {
			run := obj(v)
			for _, name := range []string{"stdout", "stderr"} {
				stream := obj(run[name])
				if legacy && stream["cut"] == true && stream["kept"] != nil || !legacy && needsBytes && stream["kept"] == nil {
					return false
				}
			}
			if strings.HasPrefix(textValue(obj(refusal)["role"]), "read_") {
				home := obj(run["home_changes"])
				if len(arr(home["changes"])) != 0 || home["control_detected"] != nil {
					return false
				}
			}
		}
	}
	return hasStdin == (doc["behaviour_version"] == "1.2")
}
