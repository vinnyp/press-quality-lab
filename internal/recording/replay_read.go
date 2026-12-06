package recording

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ReplaySet contains validated recording documents. Unusable is a diagnostic,
// never a verdict. An unreadable directory is returned as an error instead.
// Digest is available only when COMPLETE agrees with the computed identity.
type ReplaySet struct {
	Digest    string
	Unusable  string
	Facts     strictjson.Object
	Exchanges map[string][]strictjson.Object
	Outcomes  map[string]strictjson.Object
}

// ReadReplay opens a recording directory without following its final component
// or any entry within it. No subject or upstream is consulted. The caller uses
// the error for QL59's refusal and Unusable for QL42 step 3.
func ReadReplay(path, origin, basePath string) (set *ReplaySet, err error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	parent, err := os.OpenRoot(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	root, err := openDirectory(parent, filepath.Base(absolute))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	set = &ReplaySet{Exchanges: map[string][]strictjson.Object{}, Outcomes: map[string]strictjson.Object{}}
	// Directory unreadability is distinct from a file that cannot be opened.
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	names, err := dir.ReadDir(-1)
	err = errors.Join(err, dir.Close())
	if err != nil {
		return nil, err
	}
	schemaValue, ok := replayJSON([]byte(replaySchemaText))
	if !ok {
		return nil, errors.New("invalid recording schema")
	}
	schema, ok := schemaValue.(strictjson.Object)
	if !ok {
		return nil, errors.New("invalid recording schema object")
	}
	files := map[string][]byte{}
	var entries []plan.Entry
	total := uint64(0)
	var readNames func(*os.Root, []os.DirEntry, string) error
	readNames = func(r *os.Root, names []os.DirEntry, prefix string) error {
		sort.Slice(names, func(i, j int) bool { return names[i].Name() < names[j].Name() })
		for _, entry := range names {
			name := prefix + entry.Name()
			if name == "exchanges" && entry.IsDir() {
				child, e := openDirectory(r, entry.Name())
				if e != nil {
					return e
				}
				d, e := child.Open(".")
				if e != nil {
					return errors.Join(e, child.Close())
				}
				children, e := d.ReadDir(-1)
				e = errors.Join(e, d.Close())
				if e == nil {
					entries = append(entries, plan.Entry{Path: name, Directory: true})
					e = readNames(child, children, "exchanges/")
				}
				e = errors.Join(e, child.Close())
				if e != nil {
					return e
				}
				continue
			}
			if name != "facts.json" && name != "outcomes.json" && name != "COMPLETE" && name != "refusals.jsonl" && !validExchangeName(name) {
				return errors.New("unlisted recording name")
			}
			if !entry.Type().IsRegular() {
				return errors.New("recording entry is a link or non-regular file")
			}
			limit := int64(setLimit - total)
			if name == "refusals.jsonl" {
				limit = 1000 * 65536
			}
			if name == "COMPLETE" {
				limit = 65
			}
			data, e := readRegular(r, entry.Name(), limit)
			if e != nil {
				return fmt.Errorf("recording file unreadable or bound: %w", e)
			}
			if name != "refusals.jsonl" {
				total += uint64(len(data))
				if total >= setLimit {
					return errors.New("recording size bound")
				}
			}
			files[name] = data
			if name != "COMPLETE" {
				entries = append(entries, plan.Entry{Path: name, Data: data})
			}
		}
		return nil
	}
	if e := readNames(root, names, ""); e != nil {
		set.Unusable = e.Error()
		return set, nil
	}
	marker := files["COMPLETE"]
	if len(marker) != 65 || marker[64] != '\n' || !hexID(string(marker[:64]), 64) {
		set.Unusable = "missing or malformed COMPLETE"
		return set, nil
	}
	digest, e := plan.SeedDigest(entries)
	if e != nil {
		return nil, e
	}
	if digest != string(marker[:64]) {
		set.Unusable = "recording digest mismatch"
		return set, nil
	}
	set.Digest = digest
	reject := func(message string) (*ReplaySet, error) { set.Unusable = message; return set, nil }
	for _, name := range []string{"facts.json", "outcomes.json"} {
		data, exists := files[name]
		if !exists {
			return reject("missing " + name)
		}
		v, ok := replayJSON(data)
		if !ok || !recordingSchema(schema, schema, v) {
			return reject("recording schema: " + name)
		}
		object, ok := v.(strictjson.Object)
		if !ok {
			return reject("recording schema: " + name)
		}
		if name == "facts.json" {
			if object["part"] != "facts" {
				return reject("recording facts part")
			}
			set.Facts = object
			seen := map[string]bool{}
			writers, ok := object["per_grade"].(strictjson.Array)
			if !ok {
				return reject("invalid writer list")
			}
			for _, v := range writers {
				row, ok := v.(strictjson.Object)
				if !ok {
					return reject("invalid writer entry")
				}
				key, e := jcs.Canonical(row["invocation"])
				if e != nil {
					return reject("invalid writer invocation")
				}
				if seen[string(key)] {
					return reject("duplicate writer invocation")
				}
				seen[string(key)] = true
			}
		} else {
			if object["part"] != "outcomes" {
				return reject("recording outcomes part")
			}
			outcomes, ok := object["outcomes"].(strictjson.Array)
			if !ok {
				return reject("invalid outcome list")
			}
			for _, v := range outcomes {
				row, ok := v.(strictjson.Object)
				if !ok {
					return reject("invalid outcome entry")
				}
				id, ok := row["check_id"].(string)
				if !ok {
					return reject("invalid outcome id")
				}
				if _, exists := set.Outcomes[id]; exists {
					return reject("duplicate check outcome")
				}
				set.Outcomes[id] = row
			}
		}
	}
	if set.Facts["origin"] != origin || set.Facts["base_path"] != basePath {
		return reject("recording upstream differs")
	}
	namesList := make([]string, 0, len(files))
	for name := range files {
		namesList = append(namesList, name)
	}
	sort.Strings(namesList)
	for _, name := range namesList {
		if !validExchangeName(name) && name != "refusals.jsonl" {
			continue
		}
		data := files[name]
		reader := bytes.NewBuffer(data)
		count := 0
		lastPosition, lastStart := int64(0), int64(-1)
		for reader.Len() > 0 {
			line, e := reader.ReadBytes('\n')
			if e != nil && e != io.EOF {
				return reject("invalid recording line")
			}
			count++
			if name == "refusals.jsonl" && (count > 1000 || len(line) > 65536) {
				return reject("refusal bound")
			}
			v, ok := replayJSON(line)
			if !ok || !recordingSchema(schema, schema, v) {
				return reject("recording schema: " + name)
			}
			row, ok := v.(strictjson.Object)
			if !ok {
				return reject("invalid recording object")
			}
			if name == "refusals.jsonl" {
				if row["part"] != "refusal" {
					return reject("recording refusal part")
				}
				continue
			}
			if row["part"] != "exchange" {
				return reject("recording exchange part")
			}
			key, e := jcs.Digest(row["key"])
			if e != nil || name != "exchanges/"+key+".jsonl" {
				return reject("exchange key digest differs")
			}
			position, ok := replayInteger(row["position"])
			if !ok || position <= lastPosition {
				return reject("exchange positions out of order")
			}
			lastPosition = position
			interval, ok := row["interval"].(strictjson.Object)
			if !ok {
				return reject("invalid exchange interval")
			}
			start, ok := replayInteger(interval["start_ms"])
			if !ok || start < lastStart {
				return reject("exchange starts out of order")
			}
			lastStart = start
			if end := interval["end_ms"]; end != nil {
				n, ok := replayInteger(end)
				if !ok || n < start {
					return reject("exchange interval contradicts itself")
				}
			}
			credentials := map[string]bool{}
			states, ok := row["credentials"].(strictjson.Array)
			if !ok {
				return reject("invalid credential states")
			}
			for _, v := range states {
				state, ok := v.(strictjson.Object)
				if !ok {
					return reject("invalid credential state")
				}
				env, ok := state["env"].(string)
				if !ok {
					return reject("invalid credential env")
				}
				if credentials[env] {
					return reject("duplicate credential state")
				}
				credentials[env] = true
			}
			if !replayExchangeConsistent(row) {
				return reject("exchange class or body contradicts itself")
			}
			set.Exchanges[key] = append(set.Exchanges[key], row)
		}
	}
	return set, nil
}

func replayJSON(data []byte) (any, bool) {
	return strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 512, NumberChars: len(data), ExponentDigits: len(data)}, nil)
}
func replayInteger(v any) (int64, bool) {
	n, ok := v.(strictjson.Number)
	if !ok {
		return 0, false
	}
	normalized := strictjson.Normalize(n)
	if normalized == "0" {
		return 0, true
	}
	digits, exponent, _ := strings.Cut(normalized, "e")
	power, err := strconv.Atoi(exponent)
	if err != nil || power < 0 || power > 19 || len(strings.TrimPrefix(digits, "-"))+power > 19 {
		return 0, false
	}
	value, err := strconv.ParseInt(digits+strings.Repeat("0", power), 10, 64)
	return value, err == nil
}
func replayBodyConsistent(message strictjson.Object) bool {
	body, encoding := message["body"], message["body_encoding"]
	if body == nil {
		return encoding == nil
	}
	text, ok := body.(string)
	if !ok || text == "" {
		return false
	}
	if encoding == "utf8" {
		return true
	}
	if encoding != "base64" {
		return false
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(text)
	return err == nil && len(decoded) > 0
}
func replayExchangeConsistent(row strictjson.Object) bool {
	request, ok := row["request"].(strictjson.Object)
	if !ok || !replayBodyConsistent(request) {
		return false
	}
	class, ok := row["class"].(string)
	if !ok || class == "unmatched" {
		return false
	}
	response, hasResponse := row["response"].(strictjson.Object)
	if !hasResponse {
		return class == "remote-failed"
	}
	if !replayBodyConsistent(response) {
		return false
	}
	status, _ := replayInteger(response["status"])
	if row["closed"] == "bound" && (response["body"] != nil) {
		return false
	}
	remoteFailed := status >= 500 || status == 429 || status == 408
	switch class {
	case "remote-failed":
		return remoteFailed
	case "remote-refused":
		return status == 401 || status == 403
	case "answered":
		return !remoteFailed
	case "foreign":
		return status == 403
	case "injected":
		return true
	}
	return false
}

// PerGrade returns the recorded value for a declared writer, if present.
func (s *ReplaySet) PerGrade(invocation strictjson.Object) (string, bool) {
	target, e := jcs.Canonical(invocation)
	if e != nil || s.Facts == nil {
		return "", false
	}
	writers, ok := s.Facts["per_grade"].(strictjson.Array)
	if !ok {
		return "", false
	}
	for _, v := range writers {
		row, ok := v.(strictjson.Object)
		if !ok {
			return "", false
		}
		key, e := jcs.Canonical(row["invocation"])
		if e == nil && bytes.Equal(key, target) {
			value, ok := row["value"].(string)
			return value, ok
		}
	}
	return "", false
}

// LoopbackIdentity reports the two facts that stand in for QL10's live check.
func (s *ReplaySet) LoopbackIdentity() bool {
	if s.Facts == nil {
		return false
	}
	facts, ok := s.Facts["synthetic"].(strictjson.Object)
	return ok && facts["loopback_identity"] == true && facts["synthetic_credentials"] == true
}

// SameBinaries includes the absence of an MCP executable in its comparison.
func (s *ReplaySet) SameBinaries(binary string, mcp any) bool {
	return s.Facts != nil && s.Facts["binary_digest"] == binary && s.Facts["mcp_executable_digest"] == mcp
}

// Diverged is QL57's comparison control, restricted to judged outcomes on both
// sides. It never creates a held or failed outcome.
func (s *ReplaySet) Diverged(id, outcome string, sameBinaries bool) bool {
	judged := func(v any) bool { return v == "held" || v == "not_held" }
	live, ok := s.Outcomes[id]
	return sameBinaries && ok && judged(outcome) && judged(live["outcome"]) && live["outcome"] != outcome
}
