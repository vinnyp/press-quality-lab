//go:build scripted

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func walkingDocument(t *testing.T, path string) strictjson.Object {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatalf("invalid JSON: %s", path)
	}
	doc, ok := v.(strictjson.Object)
	if !ok {
		t.Fatalf("not an object: %s", path)
	}
	return doc
}

// KTD13: the expected exchange comes from Python's independent, sealed set.
// Protocol additions below are literal expectations for Go's HTTP client and
// server. Only the relay-clock interval is volatile in an exchange.
func assertWalkingRecordingParity(t *testing.T, recorded string) {
	t.Helper()
	for _, row := range []struct{ set, file string }{
		{"known-good-get", "360a1874dfb5ea9d4d772ef480216961e3f2b03bf23a7cbe6ca719f0d9b8886d.jsonl"},
		{"known-good-list", "f9bb450cf508a0e36eb3de26650a64a528d4af289049bf3628027577583c63fa.jsonl"},
	} {
		expected := filepath.Join(kit, "recordings", row.set)
		wantRows := walkingLines(t, filepath.Join(expected, "exchanges", row.file))
		gotRows := walkingLines(t, filepath.Join(recorded, "exchanges", row.file))
		if len(gotRows) != len(wantRows) {
			t.Fatalf("%s exchange count: %d want %d", row.set, len(gotRows), len(wantRows))
		}
		for i, want := range wantRows {
			got := gotRows[i]
			req := walkingObject(want["request"])
			req["headers"] = strictjson.Array{
				strictjson.Array{"Host", "pqlheader"},
				strictjson.Array{"User-Agent", "Go-http-client/1.1"},
				strictjson.Array{"X-Api-Key", "pqlmasked00000001"},
				strictjson.Array{"Accept-Encoding", "gzip"},
			}
			walkingObject(req["accept_encoding"])["original"] = "gzip"
			response := walkingObject(want["response"])
			response["headers"] = strictjson.Array{
				strictjson.Array{"content-length", strconv.Itoa(len(walkingString(response["body"])))},
				strictjson.Array{"content-type", "application/json"},
				strictjson.Array{"date", "pqlheader"},
			}
			delete(got, "interval")
			delete(want, "interval")
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s exchange %d parity:\ngot %s\nwant %s", row.set, i+1, strictjson.Write(got), strictjson.Write(want))
			}
		}
		// QL55 keeps the live evidence outcome after judging, with no rejudge.
		wantOutcomes := walkingArray(walkingDocument(t, filepath.Join(expected, "outcomes.json"))["outcomes"])
		gotOutcomes := walkingArray(walkingDocument(t, filepath.Join(recorded, "outcomes.json"))["outcomes"])
		for _, want := range wantOutcomes {
			found := false
			for _, got := range gotOutcomes {
				if reflect.DeepEqual(got, want) {
					found = true
				}
			}
			if !found {
				t.Fatalf("recorded outcome missing or changed: %v", want)
			}
		}
	}
	facts := walkingDocument(t, filepath.Join(recorded, "facts.json"))
	wantFacts := walkingDocument(t, filepath.Join(kit, "recordings/known-good-get/facts.json"))
	// These four fields identify this newly built grade, rather than fixture data.
	// The traffic comparison above ignores only relay-clock intervals.
	for _, field := range []string{"date", "grade_id", "subject_file_digest", "binary_digest"} {
		if walkingString(facts[field]) == "" {
			t.Fatalf("missing fact %s", field)
		}
		delete(facts, field)
		delete(wantFacts, field)
	}
	if !reflect.DeepEqual(facts, wantFacts) {
		t.Fatalf("recording facts: %v want %v", facts, wantFacts)
	}
	// The unbuilt-family fault must not attest a completed recording.
	if _, err := os.Stat(filepath.Join(recorded, "COMPLETE")); !os.IsNotExist(err) {
		t.Fatal("incomplete skeleton published COMPLETE", err)
	}
}

func walkingLines(t *testing.T, path string) []strictjson.Object {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []strictjson.Object
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		v, ok := strictjson.Read(line, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			t.Fatalf("invalid exchange in %s", path)
		}
		doc, ok := v.(strictjson.Object)
		if !ok {
			t.Fatalf("invalid exchange object in %s", path)
		}
		rows = append(rows, doc)
	}
	return rows
}

func assertWalkingReplay(t *testing.T, engine, subjectPath, account string) {
	t.Helper()
	set, err := filepath.Abs(filepath.Join(kit, "recordings/known-good-get"))
	if err != nil {
		t.Fatal(err)
	}
	// No API is running and a caller's real credential is unavailable.
	t.Setenv("LIVE_SUBJECT_API_KEY", "")
	code, out, diagnostic := corpusLiveProcess(t, engine, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--json", "--seam", "account-home="+account)
	if code != 70 || !bytes.Contains(diagnostic, []byte("U16 decision unavailable: live source_label decision")) {
		t.Fatalf("replay %d %s %s", code, out, diagnostic)
	}
	lines := strings.Split(strings.TrimSpace(string(diagnostic)), "\n")
	var report map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &report); err != nil {
		t.Fatal(err)
	}
	summary := object(object(report["live"])["summary"])
	if report["mode"] != "replay" || report["standing"] != "none" || report["refusal"] != nil || summary["complete"] != false || summary["cost_report"] != nil || summary["plan"] != nil || summary["recording_digest"] != "58543b78b88164827ae0141b5c8125f49dcf4c98abcc1c3974ae5728d977970c" {
		t.Fatalf("replay report: %v", report)
	}
	wantExchanges := []any{map[string]any{"class": "unmatched", "count": float64(13)}, map[string]any{"class": "answered", "count": float64(1)}}
	if !reflect.DeepEqual(summary["exchanges"], wantExchanges) {
		t.Fatalf("replay exchanges: %v want %v", summary["exchanges"], wantExchanges)
	}
	v, ok := strictjson.Read(out, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatalf("replay scorecard: %s", out)
	}
	found := false
	for _, v := range walkingArray(walkingObject(v)["checks"]) {
		c := walkingObject(v)
		if c["id"] == "83270f82b90bb305b9811d18d72d63bb763c12778fead17edada7fe49997aa9b" {
			found = true
			if c["result"] != "held_crediting" {
				t.Fatalf("replayed byte bound: %v", c)
			}
		}
	}
	if !found {
		t.Fatal("replayed byte-bound check missing")
	}
}
