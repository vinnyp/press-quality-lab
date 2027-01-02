package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type edit struct {
	File    string `json:"file"`
	Find    string `json:"find"`
	Replace string `json:"replace"`
}
type testRef struct {
	Job     string `json:"job"`
	Package string `json:"package"`
	Name    string `json:"name"`
}
type mistake struct {
	ID          string          `json:"id"`
	Rules       []string        `json:"rules"`
	Fault       string          `json:"fault"`
	Status      string          `json:"status"`
	Edits       []edit          `json:"edits,omitempty"`
	Test        testRef         `json:"test,omitempty"`
	Expect      string          `json:"expect,omitempty"`
	Wrong       string          `json:"-"`
	WrongReason string          `json:"-"`
	WrongWire   json.RawMessage `json:"wrong,omitempty"`
}

// Encoding/json rejects unknown members but accepts duplicate keys. Check the
// token stream first, at every nesting level, before decoding the typed form.
func strictJSON(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	var value func() error
	value = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		if delim == '{' {
			keys := map[string]bool{}
			for d.More() {
				token, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := token.(string)
				if !ok {
					return fmt.Errorf("object key is not a string")
				}
				if keys[key] {
					return fmt.Errorf("duplicate key %q", key)
				}
				keys[key] = true
				if err := value(); err != nil {
					return err
				}
			}
		} else if delim == '[' {
			for d.More() {
				if err := value(); err != nil {
					return err
				}
			}
		}
		_, err = d.Token()
		return err
	}
	if err := value(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(target)
}

func decodeMistake(data []byte, name string, rules map[string]bool) (mistake, error) {
	var m mistake
	if err := strictJSON(data, &m); err != nil {
		return m, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return m, err
	}
	if err := rejectAliases(members, []string{"id", "rules", "fault", "status", "edits", "test", "expect", "wrong"}); err != nil {
		return m, err
	}

	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`).MatchString(m.ID) || name != m.ID+".json" {
		return m, fmt.Errorf("id must match file name")
	}
	if len(m.Rules) == 0 || strings.TrimSpace(m.Fault) == "" {
		return m, fmt.Errorf("rules and fault are required")
	}
	for _, r := range m.Rules {
		if !rules[r] {
			return m, fmt.Errorf("unknown rule %q", r)
		}
	}
	for _, key := range []string{"id", "rules", "fault", "status"} {
		if raw, ok := members[key]; !ok || string(raw) == "null" {
			return m, fmt.Errorf("missing or null member %s", key)
		}
	}
	if m.Status == "pending" {
		for key := range members {
			if !slices.Contains([]string{"id", "rules", "fault", "status"}, key) {
				return m, fmt.Errorf("pending file has member %q", key)
			}
		}
		return m, nil
	}
	if m.Status != "runnable" {
		return m, fmt.Errorf("status must be runnable or pending")
	}
	if len(m.Edits) == 0 || m.Test.Job == "" || m.Test.Package == "" || m.Test.Name == "" || m.Expect == "" {
		return m, fmt.Errorf("runnable file needs edits, test and expect")
	}
	if regexp.MustCompile(`^[A-Za-z0-9_.-]+$`).MatchString(m.Expect) {
		return m, fmt.Errorf("expect must not be one bare word")
	}
	raw, hasWrong := members["wrong"]
	if !hasWrong {
		return m, fmt.Errorf("wrong is required")
	}
	if len(raw) > 0 && raw[0] == '"' {
		if err := json.Unmarshal(raw, &m.Wrong); err != nil {
			return m, err
		}
		if strings.TrimSpace(m.Wrong) == "" {
			return m, fmt.Errorf("wrong must not be empty")
		}
	} else {
		var reason struct {
			Reason string `json:"reason"`
		}
		if err := strictJSON(raw, &reason); err != nil {
			return m, err
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			return m, err
		}
		if err := rejectAliases(keys, []string{"reason"}); err != nil {
			return m, err
		}
		if strings.TrimSpace(reason.Reason) == "" {
			return m, fmt.Errorf("wrong needs a value or a nonempty reason object")
		}
		m.WrongReason = reason.Reason
	}

	if m.Wrong != "" && !strings.Contains(m.Expect, m.Wrong) {
		return m, fmt.Errorf("wrong is not in expect")
	}
	if strings.Contains(strings.ToLower(m.Expect), "did not reach its end") {
		return m, fmt.Errorf("did not reach its end is not an assertion")
	}
	if strings.Contains(strings.ToLower(m.Expect), "budget") && !strings.Contains(strings.ToLower(m.Fault), "budget") {
		return m, fmt.Errorf("budget assertion requires a budget fault")
	}
	var rawEdits []map[string]json.RawMessage
	if err := json.Unmarshal(members["edits"], &rawEdits); err != nil {
		return m, err
	}
	for _, entry := range rawEdits {
		if err := rejectAliases(entry, []string{"file", "find", "replace"}); err != nil {
			return m, err
		}
		for _, key := range []string{"file", "find", "replace"} {
			if raw, ok := entry[key]; !ok || string(raw) == "null" {
				return m, fmt.Errorf("missing or null edit member %s", key)
			}
		}
	}
	var testMembers map[string]json.RawMessage
	if err := json.Unmarshal(members["test"], &testMembers); err != nil {
		return m, err
	}
	if err := rejectAliases(testMembers, []string{"job", "package", "name"}); err != nil {
		return m, err
	}
	for _, e := range m.Edits {
		if e.Find == "" {
			return m, fmt.Errorf("empty find")
		}
		if e.File == "" || filepath.IsAbs(e.File) || filepath.ToSlash(filepath.Clean(e.File)) != e.File || strings.HasPrefix(e.File, "../") {
			return m, fmt.Errorf("invalid edit path %q", e.File)
		}
	}
	return m, nil
}

var specifications = []string{"judge", "conformance", "steering"}

func readMistakes(root string) ([]mistake, map[string]string, error) {
	rules := map[string]bool{}
	pattern := regexp.MustCompile(`(?m)^- \*\*([A-Z][A-Z0-9]*[0-9]+[a-z]?)\.`)
	for _, spec := range specifications {
		files, err := filepath.Glob(filepath.Join(root, "docs/specs", spec, "*.md"))
		if err != nil {
			return nil, nil, err
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, nil, err
			}
			for _, r := range pattern.FindAllStringSubmatch(string(data), -1) {
				rules[r[1]] = true
			}
		}
	}
	var result []mistake
	seen := map[string]bool{}
	for _, spec := range specifications {
		dir := filepath.Join(root, "docs/specs", spec, "mistakes")
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, nil, fmt.Errorf("mistake folder %s: %w", spec, err)
		}
		if len(entries) == 0 {
			return nil, nil, fmt.Errorf("empty mistake folder %s", spec)
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
				return nil, nil, fmt.Errorf("stray entry %s/%s", spec, entry.Name())
			}
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				return nil, nil, err
			}
			m, err := decodeMistake(data, entry.Name(), rules)
			if err != nil {
				return nil, nil, fmt.Errorf("%s/%s: %w", spec, entry.Name(), err)
			}
			if seen[m.ID] {
				return nil, nil, fmt.Errorf("duplicate id %s", m.ID)
			}
			seen[m.ID] = true
			result = append(result, m)
		}
	}
	waivers := map[string]string{}
	data, err := os.ReadFile(filepath.Join(root, "docs/specs/waived-mistakes.json"))
	if err == nil {
		if err := strictJSON(data, &waivers); err != nil {
			return nil, nil, err
		}
		if waivers == nil {
			return nil, nil, fmt.Errorf("waivers must be an object")
		}
	} else if !os.IsNotExist(err) {
		return nil, nil, err
	}
	for id, reason := range waivers {
		if !seen[id] {
			return nil, nil, fmt.Errorf("stale waiver %s", id)
		}
		if strings.TrimSpace(reason) == "" {
			return nil, nil, fmt.Errorf("empty waiver reason %s", id)
		}
	}
	for _, spec := range specifications {
		entries, err := os.ReadDir(filepath.Join(root, "docs/specs", spec, "mistakes"))
		if err != nil {
			return nil, nil, err
		}
		all := len(entries) > 0
		for _, entry := range entries {
			if waivers[strings.TrimSuffix(entry.Name(), ".json")] == "" {
				all = false
			}
		}
		if all {
			return nil, nil, fmt.Errorf("all mistakes waived in %s", spec)
		}
	}
	slices.SortFunc(result, func(a, b mistake) int { return strings.Compare(a.ID, b.ID) })
	return result, waivers, nil
}

// Apply edits in order in memory. Check uses these exact same matching rules.
func changedFiles(root string, edits []edit, allowed map[string]bool) (map[string][]byte, error) {
	changed := map[string][]byte{}
	original := map[string][]byte{}
	for _, e := range edits {
		if !allowed[e.File] {
			return nil, fmt.Errorf("file is not allowed: %s", e.File)
		}
		data, ok := changed[e.File]
		if !ok {
			var err error
			data, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(e.File)))
			if err != nil {
				return nil, err
			}
			original[e.File] = data
		}
		if n := literalMatches(data, []byte(e.Find)); n != 1 {
			if n == 2 {
				return nil, fmt.Errorf("find in %s matches 2 or more times", e.File)
			}
			return nil, fmt.Errorf("find in %s matches %d times", e.File, n)
		}
		changed[e.File] = bytes.Replace(data, []byte(e.Find), []byte(e.Replace), 1)
	}
	different := false
	for file, data := range changed {
		different = different || !bytes.Equal(data, original[file])
	}
	if !different {
		return nil, fmt.Errorf("edits do not change the tree")
	}
	return changed, nil
}

// DisallowUnknownFields accepts case-insensitive aliases. The public member
// names are exact, so reject those aliases as well.
func rejectAliases(members map[string]json.RawMessage, known []string) error {
	for key := range members {
		for _, canonical := range known {
			if key != canonical && strings.EqualFold(key, canonical) {
				return fmt.Errorf("unknown member %q", key)
			}
		}
	}
	return nil
}

// Two occurrences suffice to refuse an edit. Advance one byte after the first
// occurrence so overlapping matches are counted too, without repeated scans.
func literalMatches(data, find []byte) int {
	if len(find) == 0 {
		return 0
	}
	first := bytes.Index(data, find)
	if first < 0 {
		return 0
	}
	if bytes.Contains(data[first+1:], find) {
		return 2
	}
	return 1
}
