package main

import (
	"encoding/json"
	"slices"
	"strings"
)

type oracleHelp struct {
	state            string
	names            []string
	noCommandSection bool
}

func oracleUnstatedCall(subject map[string]any, call []any, help map[string]oracleHelp) map[string]any {
	words := []any{}
	var command map[string]any
	commands := oracleArray(subject["commands"])
	for _, value := range commands {
		c := oracleObject(value)
		prefix := oracleArray(c["words"])
		if len(prefix) <= len(call) && slices.Equal(prefix, call[:len(prefix)]) && (command == nil || len(prefix) > len(words)) {
			command, words = c, prefix
		}
	}
	if command != nil && command["changes_remote"] != false {
		return nil
	}
	rest := call[len(words):]
	if len(rest) > 0 && (rest[0] == "--pql-no-such-flag-7b3e" || rest[0] == strings.Repeat("a", 4096)) {
		rest = rest[1:]
	}
	h, asked := help[oracleKey(words)]
	state := h.state
	if !asked {
		state = "not_asked"
	}
	if h.state == "read" && h.noCommandSection {
		for _, value := range commands {
			longer := oracleArray(oracleObject(value)["words"])
			if len(longer) > len(words) && slices.Equal(longer[:len(words)], words) {
				h.state, state = "not_read", "not_read"
				break
			}
		}
	}
	known := slices.Clone(h.names)
	for _, value := range commands {
		prefix := oracleArray(oracleObject(value)["words"])
		if len(prefix) > len(words) && slices.Equal(prefix[:len(words)], words) {
			name := oracleString(prefix[len(words)])
			known = append(known, name)
		}
	}
	var matched any
	for _, arg := range rest {
		word := oracleString(arg)
		if slices.Contains(known, word) {
			matched = word
			break
		}
	}
	if matched == nil {
		flags := true
		for _, arg := range rest {
			word := oracleString(arg)
			flags = flags && strings.HasPrefix(word, "-")
		}
		if flags || h.state == "read" && len(h.names) == 0 || command["takes_arguments"] == true && (h.state == "read" || !asked) {
			return nil
		}
	}
	return map[string]any{"command": words, "matched": matched, "help": state}
}

func oracleKey(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
func oracleObject(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return m
}
func oracleArray(v any) []any {
	a, ok := v.([]any)
	if !ok {
		return nil
	}
	return a
}

// oracleString reads an optional string; absent or differently typed values
// retain an empty string.
func oracleString(value any) string {
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return text
}

func copyExpectedOutput(value any) any {
	switch value := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, child := range value {
			out[key] = copyExpectedOutput(child)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, child := range value {
			out[i] = copyExpectedOutput(child)
		}
		return out
	default:
		return value
	}
}
