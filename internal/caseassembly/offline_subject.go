//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// PreserveOfflineSubject identifies cases whose input file is itself under test.
// The explicit inventory, with reasons, is testdata/offline-subject-preserved.json.
// Selection follows the expected rejection, so copying a case to a new id keeps
// its treatment. Baseline and mode rejections do not test the subject file.
func PreserveOfflineSubject(c Case) bool {
	// QS1/QS2/QL9 together identify the older-version offline compatibility
	// controls; their versions, and their absent newer members, are the input.
	if slices.Contains(c.Rules, "QS1") && slices.Contains(c.Rules, "QS2") && slices.Contains(c.Rules, "QL9") {
		return true
	}
	if fmt.Sprint(c.Expect["exit_code"]) != "2" {
		return false
	}
	rule := oracleString(c.Expect["rule"])
	return strings.HasPrefix(rule, "QS") || strings.HasPrefix(rule, "QP") || strings.HasPrefix(rule, "QA")
}

// CompleteOfflineSubject supplies only the declarations needed to exercise a
// sealed offline case under QS14 and QS15. Callers write the returned bytes to
// their private copy; the sealed subject is never written. Rejection cases and
// other modes retain their exact bytes, including malformed JSON.
func CompleteOfflineSubject(c Case, data []byte) ([]byte, error) {
	if c.Input.Mode != "offline" || PreserveOfflineSubject(c) {
		return data, nil
	}
	var subject map[string]any
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&subject); err != nil {
		return nil, err
	}
	if subject == nil {
		return nil, fmt.Errorf("offline subject is not an object")
	}
	subject["subject_file_version"] = "1.5"
	commands := oracleArray(subject["commands"])
	for _, value := range commands {
		command, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("offline command is not an object")
		}
		if _, present := command["changes_remote"]; !present {
			command["changes_remote"] = false
		}
	}
	completeCall := func(words []any) {
		var chosen map[string]any
		longest := -1
		for _, value := range commands {
			command := oracleObject(value)
			prefix, ok := command["words"].([]any)
			if ok && len(prefix) > longest && len(words) >= len(prefix) && slices.Equal(words[:len(prefix)], prefix) {
				chosen, longest = command, len(prefix)
			}
		}
		if chosen == nil {
			return // Help-only commands must remain undeclared.
		}
		rest := words[longest:]
		if len(rest) > 0 && (rest[0] == "--pql-no-such-flag-7b3e" || rest[0] == strings.Repeat("a", 4096)) {
			rest = rest[1:]
		}
		for _, value := range rest {
			word, ok := value.(string)
			if ok && !strings.HasPrefix(word, "-") {
				chosen["takes_arguments"] = true
				return
			}
		}
	}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if words, ok := v["words"].([]any); ok {
				call := append([]any{}, words...)
				if args, ok := v["args"].([]any); ok {
					call = append(call, args...)
				}
				if args, ok := v["offline_args"].([]any); ok {
					call = append(call, args...)
				}
				completeCall(call)
			}
			for key, child := range v {
				if key != "live" {
					walk(child)
				}
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(subject)
	walk(c.Invocations)
	return json.MarshalIndent(subject, "", "  ")
}
