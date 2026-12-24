//go:build scripted

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSteeringControlTranscript(t *testing.T) {
	const id = "pql-0123456789abcdef0123456789abcdef"
	const second = "pql-1123456789abcdef0123456789abcdef"
	capture := []byte(`{"request":"initialize","response":{"response":{"request_id":"control_synthetic_0001"}}}` + "\n")
	log := []byte(`{"request_id":"` + id + `","subtype":"initialize"}` + "\n")
	raw := []byte(`{"channel":"stdout","seq":0,"value":{"response":{"request_id":"` + id + `","response":{"text":"kept"},"subtype":"success"},"type":"control_response"}}` + "\n")
	want := bytes.ReplaceAll(raw, []byte(id), []byte("control_synthetic_0001"))
	for _, row := range []struct {
		name     string
		raw, log []byte
		fault    string
	}{
		{"control", raw, log, ""},
		{"bad_reply", bytes.ReplaceAll(raw, []byte(id), []byte("bad")), log, "bad control reply"},
		{"bad_request", raw, bytes.ReplaceAll(log, []byte(id), []byte("bad")), "bad control request"},
		{"unmatched", bytes.ReplaceAll(raw, []byte(id), []byte(second)), log, "unmatched control reply"},
		{"repeated_reply", append(append([]byte{}, raw...), raw...), log, "repeated control reply"},
		{"repeated_request", raw, append(append([]byte{}, log...), log...), "repeated control request"},
		{"wrong_request", raw, bytes.ReplaceAll(log, []byte("initialize"), []byte("mcp_status")), "unmatched control request"},
		{"other_byte", bytes.ReplaceAll(raw, []byte("kept"), []byte("lost")), log, ""},
		{"newline", bytes.TrimSuffix(raw, []byte{'\n'}), log, "transcript missing final newline"},
		{"whitespace", bytes.ReplaceAll(raw, []byte(`"seq":0`), []byte(`"seq": 0`)), log, "noncanonical control transcript"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := steeringControlTranscript(row.raw, row.log, capture)
			if row.fault != "" {
				if err == nil || !strings.Contains(err.Error(), row.fault) {
					t.Fatalf("expected %s, got %v", row.fault, err)
				}
				if got != nil {
					t.Fatal("published replacement before validation")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			same := bytes.Equal(want, got)
			if same != (row.name == "control") {
				t.Fatalf("transcript comparison: %s", got)
			}
		})
	}
}

func TestSteeringListingToolCount(t *testing.T) {
	c := steeringJSON([]byte(`{"phase":7,"fixture":{"form_config":{"tool_count":48}},"steps":[{"edits":[{"form_config":{"tool_count":48}}]}]}`))
	listing := steeringJSON([]byte(`{"pages":[{"tools":[{},{}]},{"tools":[{}]}]}`))
	steeringToolCount(c, listing)
	if got := object(object(c["fixture"])["form_config"])["tool_count"]; got != json.Number("3") {
		t.Fatalf("fixture count %v", got)
	}
	edit := object(list(object(list(c["steps"])[0])["edits"])[0])
	if got := object(edit["form_config"])["tool_count"]; got != json.Number("3") {
		t.Fatalf("edit count %v", got)
	}
}

func TestSteeringToolCountPhase(t *testing.T) {
	c := steeringJSON([]byte(`{"phase":6,"fixture":{"form_config":{"tool_count":48}},"steps":[]}`))
	steeringToolCount(c, steeringJSON([]byte(`{"pages":[{"tools":[{}]}]}`)))
	if object(object(c["fixture"])["form_config"])["tool_count"] != json.Number("48") {
		t.Fatal("changed scripted fixture")
	}
}

func TestSteeringOverflowComparison(t *testing.T) {
	base := `{"exit_code":4,"store":{"canonical_sha256":"digest","bytes":9},"call_log":["echo_result"],"record_steering":{"prompts":[{"name":"prompt","pool":{"cap_refused":4088,"held":0}}],"spent":"5.78"},"scorecard":["{\"name\":\"prompt\",\"pool\":{\"cap_refused\":4088,\"held\":0}}","cap_reached"]}`
	want := steeringJSON([]byte(`{"exit_code":4,"record_steering":{"prompts":[{"name":"prompt","pool":{"held":0}}],"spent":"5.78"},"scorecard":["{\"name\":\"prompt\",\"pool\":{\"held\":0}}","cap_reached"]}`))
	for _, row := range []struct {
		name, old, new string
		pass           bool
	}{
		{"control", "absent", "absent", true},
		{"cap", "4088", "7", true},
		{"calls", `["echo_result"]`, `[]`, true},
		{"store", `"bytes":9`, `"bytes":10`, true},
		{"exit", `"exit_code":4`, `"exit_code":0`, false},
		{"record", `"spent":"5.78"`, `"spent":"0"`, false},
		{"pool", `"held":0`, `"held":1`, false},
		{"scorecard", `cap_reached`, `complete`, false},
		{"scorecard_pool", `\"held\":0`, `\"held\":1`, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := steeringOverflowOutput(steeringJSON([]byte(strings.ReplaceAll(base, row.old, row.new))))
			err := steeringCompare(want, got)
			if (err == nil) != row.pass {
				t.Fatalf("comparison: %v", err)
			}
		})
	}
	c := steeringJSON([]byte(`{"fixture":{"form_config":{"driver":{"edits":["tool_uses"]}}}}`))
	if !steeringCallOverflow(c) {
		t.Fatal("overflow edit not selected")
	}
	c = steeringJSON([]byte(`{"id":"case-115","fixture":{"form_config":{"driver":{"edits":[]}}}}`))
	if steeringCallOverflow(c) {
		t.Fatal("selected by case number")
	}
}

func TestSteeringControlReferences(t *testing.T) {
	const id = "pql-0123456789abcdef0123456789abcdef"
	raw := []byte(`{"channel":"stdout","seq":0,"value":{"response":{"request_id":"` + id + `","response":{},"subtype":"success"},"type":"control_response"}}` + "\n")
	for _, field := range []string{"control", "sha256", "bytes", "file"} {
		t.Run(field, func(t *testing.T) {
			root := t.TempDir()
			log := filepath.Join(root, "requests.jsonl")
			capture := filepath.Join(root, "control.jsonl")
			writeFakeFile(t, log, []byte(`{"request_id":"`+id+`","subtype":"initialize"}`+"\n"), 0600)
			writeFakeFile(t, capture, []byte(`{"request":"initialize","response":{"response":{"request_id":"capture_id"}}}`+"\n"), 0600)
			transcript := filepath.Join(root, "one", "transcript.jsonl")
			if err := os.Mkdir(filepath.Dir(transcript), 0700); err != nil {
				t.Fatal(err)
			}
			writeFakeFile(t, transcript, raw, 0600)
			ref := steeringTranscriptRef(raw)
			if field != "control" {
				ref[field] = "wrong"
			}
			tree := map[string]any{"one/transcript.jsonl": []any{}, "one/observation.json": map[string]any{"transcript": ref}}
			v := steeringValues{controlLog: log, controlCapture: capture}
			err := v.controlOutput(root, tree)
			if field != "control" {
				if err == nil || !strings.Contains(err.Error(), "transcript reference."+field) {
					t.Fatalf("expected reference fault, got %v", err)
				}
				return
			}
			// Literal transcript bytes define the expected reference independently.
			want := map[string]any{"file": "transcript.jsonl", "sha256": "047b0358f08fc6f72e07e9534f4e7991244b90be8d581b6ca2d26a284381e205", "bytes": json.Number("138")}
			if err != nil {
				t.Fatal(err)
			}
			if err := steeringDifference("reference", want, object(tree["one/observation.json"])["transcript"]); err != nil {
				t.Fatal(err)
			}
			tree = map[string]any{"one/transcript.deleted.json": map[string]any{"sha256": steeringTranscriptRef(raw)["sha256"], "deleted": "2026-12-13T00:00:00Z"}, "one/observation.json": map[string]any{"transcript": steeringTranscriptRef(raw)}}
			if err := v.controlOutput(root, tree); err != nil {
				t.Fatal(err)
			}
			if object(tree["one/transcript.deleted.json"])["sha256"] != want["sha256"] {
				t.Fatal("tombstone digest not replaced from previous transcript")
			}
		})
	}
}

func TestSteeringControlReplyOrder(t *testing.T) {
	const first = "pql-0123456789abcdef0123456789abcdef"
	const second = "pql-1123456789abcdef0123456789abcdef"
	capture := []byte(`{"request":"initialize","response":{"response":{"request_id":"first"}}}` + "\n" + `{"request":"mcp_status","response":{"response":{"request_id":"second"}}}` + "\n")
	log := []byte(`{"request_id":"` + first + `","subtype":"initialize"}` + "\n" + `{"request_id":"` + second + `","subtype":"mcp_status"}` + "\n")
	raw := []byte(`{"channel":"stdout","seq":0,"value":{"response":{"request_id":"` + first + `"},"type":"control_response"}}` + "\n" + `{"channel":"stdout","seq":1,"value":{"response":{"request_id":"` + second + `"},"type":"control_response"}}` + "\n")
	if _, err := steeringControlTranscript(raw, log, capture); err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte(first), []byte("temporary"))
	raw = bytes.ReplaceAll(raw, []byte(second), []byte(first))
	raw = bytes.ReplaceAll(raw, []byte("temporary"), []byte(second))
	got, err := steeringControlTranscript(raw, log, capture)
	if err == nil || !strings.Contains(err.Error(), "unmatched control reply request") || got != nil {
		t.Fatalf("reply matched another request: %s %v", got, err)
	}
}

func TestSteeringAbsentLiveAgentContent(t *testing.T) {
	raw, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-148/case.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name   string
		script any
		want   bool
	}{
		{"renamed", nil, true}, {"scripted", "script.json", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := steeringJSON(raw)
			c["id"] = "renamed_example"
			step := object(list(c["steps"])[0])
			step["script"] = row.script
			if steeringNeedsAbsentLiveAgent(step) != row.want {
				t.Fatal("incorrect absent live agent treatment")
			}
		})
	}
}
