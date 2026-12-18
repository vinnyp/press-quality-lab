//go:build scripted

package corpusrunner

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var steeringControlID = regexp.MustCompile(`^pql-[0-9a-f]{32}$`)

// Match replies to the independently logged requests, including successive
// polls of the same subtype. Validate the entire transcript before replacing.
func steeringControlTranscript(raw, log, capture []byte) ([]byte, error) {
	requests := map[string]string{}
	requestOrder := map[string]int{}
	controls := []map[string]any{}
	for _, line := range bytes.Split(bytes.TrimSpace(capture), []byte{'\n'}) {
		if len(line) > 0 {
			controls = append(controls, steeringJSON(line))
		}
	}
	index := 0
	for _, line := range bytes.Split(bytes.TrimSpace(log), []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		request := steeringJSON(line)
		id := stringField(request["request_id"])
		if !steeringControlID.MatchString(id) {
			return nil, fmt.Errorf("bad control request id %q", id)
		}
		if _, ok := requests[id]; ok {
			return nil, fmt.Errorf("repeated control request id %q", id)
		}
		if request["subtype"] == "initialize" {
			index = 0
		}
		if index >= len(controls) || controls[index]["request"] != request["subtype"] {
			return nil, fmt.Errorf("unmatched control request %q", id)
		}
		requestOrder[id] = index
		requests[id] = stringField(object(object(controls[index]["response"])["response"])["request_id"])
		index++
	}
	if len(raw) == 0 {
		return []byte{}, nil
	}
	if raw[len(raw)-1] != '\n' {
		return nil, fmt.Errorf("transcript missing final newline")
	}
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte{'\n'}), []byte{'\n'})
	seen := map[string]bool{}
	replacements := map[int]string{}
	replyIndex := 0
	for i, line := range lines {
		doc := steeringJSON(line)
		value := object(doc["value"])
		if value["type"] != "control_response" {
			continue
		}
		canonical, err := steeringCanonical(doc)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(line, canonical) {
			return nil, fmt.Errorf("noncanonical control transcript line")
		}
		response := object(value["response"])
		id := stringField(response["request_id"])
		if !steeringControlID.MatchString(id) {
			return nil, fmt.Errorf("bad control reply id %q", id)
		}
		if seen[id] {
			return nil, fmt.Errorf("repeated control reply id %q", id)
		}
		seen[id] = true
		replacement, ok := requests[id]
		if !ok {
			return nil, fmt.Errorf("unmatched control reply id %q", id)
		}
		if requestOrder[id] != replyIndex {
			return nil, fmt.Errorf("unmatched control reply request %q", id)
		}
		replyIndex++
		replacements[i] = replacement
	}
	var out []byte
	for i, line := range lines {
		if id, ok := replacements[i]; ok {
			doc := steeringJSON(line)
			object(object(doc["value"])["response"])["request_id"] = id
			var err error
			line, err = steeringCanonical(doc)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, line...)
		out = append(out, '\n')
	}
	return out, nil
}

func steeringTranscriptRef(raw []byte) map[string]any {
	return map[string]any{"file": "transcript.jsonl", "sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "bytes": json.Number(fmt.Sprint(len(raw)))}
}

func (v *steeringValues) controlOutput(root string, tree map[string]any) error {
	log, err := os.ReadFile(v.controlLog)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	capture, err := os.ReadFile(v.controlCapture)
	if err != nil {
		return err
	}
	if v.transcriptRefs == nil {
		v.transcriptRefs = map[string]map[string]any{}
	}
	for name := range tree {
		if !strings.HasSuffix(name, "/transcript.jsonl") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		normalized, err := steeringControlTranscript(raw, log, capture)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		before, after := steeringTranscriptRef(raw), steeringTranscriptRef(normalized)
		after["original_bytes"] = before["bytes"]
		if observation := object(tree[strings.TrimSuffix(name, "transcript.jsonl")+"observation.json"]); observation != nil && observation["transcript"] != nil {
			if err := steeringDifference("transcript reference", before, observation["transcript"]); err != nil {
				return err
			}
		}
		v.transcriptRefs[stringField(before["sha256"])] = after
		lines := []any{}
		for _, line := range bytes.Split(bytes.TrimSpace(normalized), []byte{'\n'}) {
			if len(line) > 0 {
				lines = append(lines, steeringJSON(line))
			}
		}
		tree[name] = lines
	}
	for name, value := range tree {
		fields := object(value)
		if strings.HasSuffix(name, "/observation.json") {
			ref := object(fields["transcript"])
			if mapped := v.transcriptRefs[stringField(ref["sha256"])]; mapped != nil {
				// Check the original reference's byte count before changing it.
				oldBytes := mapped["original_bytes"]
				if oldBytes != nil && ref["bytes"] != oldBytes {
					return fmt.Errorf("transcript bytes mismatch")
				}
				fields["transcript"] = map[string]any{"file": ref["file"], "sha256": mapped["sha256"], "bytes": mapped["bytes"]}
			}
		}
		if strings.HasSuffix(name, "/transcript.deleted.json") {
			if mapped := v.transcriptRefs[stringField(fields["sha256"])]; mapped != nil {
				fields["sha256"] = mapped["sha256"]
			}
		}
	}
	return nil
}
