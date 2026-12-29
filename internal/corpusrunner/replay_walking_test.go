//go:build scripted

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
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
		expected := filepath.Join(offlineKit, "recordings", row.set)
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
			// QL55: only the supplied key is masked in these exchanges.
			// Header 2 is X-Api-Key; pqlheader is not a mask span.
			want["masks"] = strictjson.Object{
				"target": strictjson.Array{}, "request_body": strictjson.Array{},
				"request_headers": strictjson.Array{strictjson.Object{
					"header": strictjson.Number("2"), "at": strictjson.Number("0"),
					"length": strictjson.Number("17"), "value": nil,
				}},
				"response_headers": strictjson.Array{}, "response_body": strictjson.Array{},
				"location": strictjson.Array{},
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
	wantFacts := walkingDocument(t, filepath.Join(offlineKit, "recordings/known-good-get/facts.json"))
	// QL54, QL55: new sets use specification 2.0 and recording version 2.
	if facts["spec_version"] != "2.0" {
		t.Fatalf("new recording spec_version: %v", facts["spec_version"])
	}
	wantFacts["spec_version"] = "2.0"
	wantFacts["recording_version"] = "2"
	// These four fields identify this newly built grade, rather than fixture data.
	// The traffic comparison above ignores only relay-clock intervals.
	for _, field := range []string{"date", "grade_id", "subject_file_digest", "binary_digest"} {
		if walkingString(facts[field]) == "" {
			t.Fatalf("missing fact %s", field)
		}
		delete(facts, field)
		delete(wantFacts, field)
	}
	if err := walkingPerGradeParity(walkingArray(facts["per_grade"]), walkingArray(wantFacts["per_grade"])); err != nil {
		t.Fatal(err)
	}
	delete(facts, "per_grade")
	delete(wantFacts, "per_grade")
	if !reflect.DeepEqual(facts, wantFacts) {
		t.Fatalf("recording facts: %v want %v", facts, wantFacts)
	}
	// A completed generated grade publishes the recording seal.
	if _, err := os.Stat(filepath.Join(recorded, "COMPLETE")); err != nil {
		t.Fatal("completed grade missing COMPLETE", err)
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
	set, err := filepath.Abs(filepath.Join(offlineKit, "recordings/known-good-get"))
	if err != nil {
		t.Fatal(err)
	}
	// No API is running and a caller's real credential is unavailable.
	t.Setenv("LIVE_SUBJECT_API_KEY", "")
	code, out, diagnostic := corpusLiveProcess(t, engine, "grade", subjectPath, "--mode", "replay", "--replay-from", set, "--json", "--seam", "account-home="+account)
	if code != 4 || bytes.Contains(diagnostic, []byte("decision unavailable")) {
		t.Fatalf("replay %d %s %s", code, out, diagnostic)
	}
	lines := strings.Split(strings.TrimSpace(string(diagnostic)), "\n")
	var report map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &report); err != nil {
		t.Fatal(err)
	}
	summary := object(object(report["live"])["summary"])
	if report["mode"] != "replay" || report["standing"] != "none" || report["refusal"] != nil || summary["complete"] != true || summary["cost_report"] != nil || summary["plan"] != nil || summary["recording_digest"] != "c5611871f7dba0dce0732c04a4e36a518fafc2a8742ac09dd12a54a83f6f6f63" {
		t.Fatalf("replay report: %v", report)
	}
	wantExchanges := []any{map[string]any{"class": "unmatched", "count": float64(27)}, map[string]any{"class": "answered", "count": float64(1)}}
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

// QL12 and QL55: compare writer identities exactly, and fresh values by form.
func walkingPerGradeParity(got, want strictjson.Array) error {
	if len(got) != len(want) {
		return fmt.Errorf("per_grade count: %d want %d", len(got), len(want))
	}
	seen := map[string]bool{}
	identities := map[string]int{}
	for _, entry := range want {
		identities[string(strictjson.Write(walkingObject(entry)["invocation"]))]++
	}
	for _, entry := range got {
		row := walkingObject(entry)
		identity := string(strictjson.Write(row["invocation"]))
		value := walkingString(row["value"])
		if identities[identity] == 0 {
			return fmt.Errorf("per_grade unexpected writer: %s", identity)
		}
		identities[identity]--
		if !regexp.MustCompile(`^pql-[0-9a-f]{32}$`).MatchString(value) {
			return fmt.Errorf("per_grade invalid value: %q", value)
		}
		if seen[value] {
			return fmt.Errorf("per_grade repeated value: %q", value)
		}
		seen[value] = true
	}
	return nil
}

func TestWalkingPerGradeParity(t *testing.T) {
	entry := func(writer, value string) any {
		return strictjson.Object{"invocation": strictjson.Object{"words": strictjson.Array{writer}}, "value": value}
	}
	first := "pql-0123456789abcdef0123456789abcdef"
	second := "pql-fedcba9876543210fedcba9876543210"
	want := strictjson.Array{entry("create", first), entry("update", second)}
	for _, row := range []struct {
		name    string
		got     strictjson.Array
		problem string
	}{
		{"fresh", strictjson.Array{entry("update", first), entry("create", second)}, ""},
		{"missing", want[:1], "count"},
		{"extra", append(append(strictjson.Array{}, want...), entry("other", first)), "count"},
		{"writer", strictjson.Array{entry("other", first), entry("update", second)}, "unexpected writer"},
		{"duplicate_writer", strictjson.Array{entry("create", first), entry("create", second)}, "unexpected writer"},
		{"prefix", strictjson.Array{entry("create", "bad-"+first[4:]), entry("update", second)}, "invalid value"},
		{"length", strictjson.Array{entry("create", first+"0"), entry("update", second)}, "invalid value"},
		{"uppercase", strictjson.Array{entry("create", "pql-"+strings.ToUpper(first[4:])), entry("update", second)}, "invalid value"},
		{"duplicate_value", strictjson.Array{entry("create", first), entry("update", first)}, "repeated value"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := walkingPerGradeParity(row.got, want)
			if row.problem == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), row.problem) {
				t.Fatalf("error %v want %s", err, row.problem)
			}
		})
	}
}
