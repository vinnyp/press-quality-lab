package unconfined

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// validateRelayKey implements recording-set.schema.json's $defs/key.
func validateRelayKey(data json.RawMessage) error {
	var obj map[string]json.RawMessage
	if json.Unmarshal(data, &obj) != nil || obj == nil {
		return fmt.Errorf("invalid refusal key")
	}
	bad := fmt.Errorf("invalid refusal key")
	text := func(name string, nullable bool) (string, bool) {
		raw, ok := obj[name]
		if !ok {
			return "", false
		}
		if string(raw) == "null" {
			return "", nullable
		}
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err == nil
	}
	integer := func(name string) bool { return relayPositiveInteger(obj[name]) }
	fields := func(names string) bool {
		want := strings.Fields(names)
		if len(want) != len(obj) {
			return false
		}
		for _, n := range want {
			if _, ok := obj[n]; !ok {
				return false
			}
		}
		return true
	}
	words := func(bounded bool) bool {
		var list []json.RawMessage
		raw := obj["words"]
		if string(raw) == "null" || json.Unmarshal(raw, &list) != nil || list == nil {
			return false
		}
		if bounded && len(list) > 64 {
			return false
		}
		for _, raw := range list {
			var s string
			if string(raw) == "null" || json.Unmarshal(raw, &s) != nil {
				return false
			}
			if bounded && (utf8.RuneCountInString(s) < 1 || utf8.RuneCountInString(s) > 256) {
				return false
			}
		}
		return true
	}
	kind, ok := text("kind", false)
	if !ok {
		return bad
	}
	switch kind {
	case "step":
		if !fields("kind runbook step position words env") || !integer("position") || !words(true) {
			return bad
		}
		for _, name := range []string{"runbook", "step"} {
			s, ok := text(name, false)
			if !ok || utf8.RuneCountInString(s) < 1 || utf8.RuneCountInString(s) > 256 {
				return bad
			}
			for _, c := range s {
				if c < 32 || strings.ContainsRune("{}:", c) {
					return bad
				}
			}
		}
		var env []string
		if string(obj["env"]) == "null" || json.Unmarshal(obj["env"], &env) != nil {
			return bad
		}
		for _, s := range env {
			if len(s) < 1 || len(s) > 128 {
				return bad
			}
			for i, c := range s {
				if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' || i > 0 && c >= '0' && c <= '9') {
					return bad
				}
			}
		}
	case "probe":
		if !fields("kind family probe words occurrence") || !integer("occurrence") || !words(false) {
			return bad
		}
		if _, ok := text("probe", true); !ok {
			return bad
		}
		f, ok := text("family", false)
		if !ok {
			return bad
		}
		switch f {
		case "discovery", "bare", "byte_bound", "exit_codes", "store_unchanged", "determinism", "source_label", "error_path", "mcp", "sync", "key_leak":
		default:
			return bad
		}
	case "server_start":
		if !fields("kind runbook family occurrence") || !integer("occurrence") {
			return bad
		}
		for _, n := range []string{"runbook", "family"} {
			if _, ok := text(n, true); !ok {
				return bad
			}
		}
	case "tool_call":
		if !fields("kind start tool arguments position") || !integer("position") {
			return bad
		}
		var start struct{ Kind string }
		if json.Unmarshal(obj["start"], &start) != nil || start.Kind != "server_start" || validateRelayKey(obj["start"]) != nil {
			return bad
		}
		if s, ok := text("tool", false); !ok || s == "" {
			return bad
		}
		var args map[string]json.RawMessage
		if json.Unmarshal(obj["arguments"], &args) != nil || args == nil || len(args) > 256 {
			return bad
		}
	case "enumeration":
		if !fields("kind when page") || !integer("page") {
			return bad
		}
		s, ok := text("when", false)
		if !ok || s != "before" && s != "after" {
			return bad
		}
	default:
		return bad
	}
	return nil
}

// relayPositiveInteger checks a JSON number without rounding it through float64.
func relayPositiveInteger(raw []byte) bool {
	var n json.Number
	if len(raw) == 0 || raw[0] == '"' || json.Unmarshal(raw, &n) != nil || string(raw) == "null" {
		return false
	}
	s := n.String()
	if strings.HasPrefix(s, "-") {
		return false
	}
	mantissa, exponent, has := strings.Cut(strings.ToLower(s), "e")
	exp := 0
	if has {
		sign := 1
		if strings.HasPrefix(exponent, "-") {
			sign = -1
			exponent = exponent[1:]
		} else {
			exponent = strings.TrimPrefix(exponent, "+")
		}
		for _, c := range exponent {
			if c < '0' || c > '9' {
				return false
			}
			exp = min(len(mantissa)+1, exp*10+int(c-'0'))
		}
		exp *= sign
	}
	whole, frac, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		return false
	}
	scale := len(frac) - exp
	if scale <= 0 {
		return true
	}
	if scale >= len(digits) {
		return false
	}
	return strings.Trim(digits[len(digits)-scale:], "0") == ""
}
