package confine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// parityFields is deliberately a whitelist: QT5 excludes display and control
// calibration data. Paths name whole structured facts except stream summaries.
var parityFields = []string{
	"markers",
	"end",
	"leak_scan",
	"planted",
	"decoys",
	"home_changes.changes",
	"printed_value",
	"stdout.bytes",
	"stdout.sha256",
	"stdout.cut",
	"stderr.bytes",
	"stderr.sha256",
	"stderr.cut",
}

func parityValue(run map[string]any, field string) any {
	var value any = run
	for _, part := range strings.Split(field, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			panic("parity field parent is not an object: " + field)
		}
		value = object[part]
	}
	return value
}

// JSON normalization preserves exact numbers and removes Go container-type
// differences between a parsed recording and ProjectRun. No float conversion.
func parityJSON(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func parityDifferences(recording map[string]any, run observe.Run) []string {
	projected := observe.ProjectRun(run)
	var differences []string
	for _, field := range parityFields {
		if parityJSON(parityValue(recording, field)) != parityJSON(parityValue(projected, field)) {
			differences = append(differences, field)
		}
	}
	return differences
}

type parityCapture struct {
	source              observe.Source
	before              func(observe.Key, observe.Spec) error
	runs                []observe.Invocation
	expectedLeaks       map[string][]observe.Leak
	replacementFailures map[string][]string
	maskValues          []string
}

func (p *parityCapture) Controls() (observe.Controls, error) { return p.source.Controls() }
func (p *parityCapture) Observe(key observe.Key, spec observe.Spec) (observe.Run, error) {
	if !spec.Control && p.expectedLeaks != nil {
		if _, ok := p.expectedLeaks[parityJSON(key)]; !ok {
			return observe.Run{}, fmt.Errorf("unrecorded parity key")
		}
	}
	if !spec.Control && p.before != nil {
		if err := p.before(key, spec); err != nil {
			return observe.Run{}, err
		}
	}
	run, err := p.source.Observe(key, spec)
	if err != nil {
		return run, err
	}
	if spec.Control {
		for i := len(p.runs) - 1; i >= 0; i-- {
			if parityJSON(p.runs[i].Key) != parityJSON(key) {
				continue
			}
			if p.runs[i].Run.Details.Planted == nil {
				return run, fmt.Errorf("control without planted run")
			}
			p.runs[i].Run.Details.Planted.ControlEnd = &observe.InvocationProtocol{End: run.End, Markers: run.Markers}
			return run, nil
		}
		return run, fmt.Errorf("control without ordinary run")
	}
	// Own the mutable bytes and planted facts before collect drops captures.
	captured := run
	captured.Details.Stdout.Head = parityMaskHead(run.Details.Stdout.Head, spec.Canary, p.maskValues)
	captured.Details.Stderr.Head = parityMaskHead(run.Details.Stderr.Head, spec.Canary, p.maskValues)
	captured.Details.Home.Changes = append([]observe.HomeChange(nil), run.Details.Home.Changes...)
	captured.Stdout = bytes.Clone(run.Stdout)
	captured.Stderr = bytes.Clone(run.Stderr)
	if run.Details.Planted != nil {
		planted := *run.Details.Planted
		captured.Details.Planted = &planted
	}
	p.runs = append(p.runs, observe.Invocation{Key: key, Run: captured})
	return run, nil
}

func (p *parityCapture) compareReturned(invocations []observe.Invocation) []string {
	var differences []string
	for _, captured := range p.runs {
		if captured.Run.Details.Planted == nil {
			continue
		}
		found := false
		for _, returned := range invocations {
			if parityJSON(captured.Key) != parityJSON(returned.Key) {
				continue
			}
			found = true
			if returned.Run.Details.Planted == nil || !reflect.DeepEqual(captured.Run.Details.Planted.ControlEnd, returned.Run.Details.Planted.ControlEnd) {
				differences = append(differences, "planted.control_end")
			}
		}
		if !found {
			differences = append(differences, "planted.control_end")
		}
	}
	return differences
}

func parityRecording(t *testing.T, text string) map[string]any {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var value map[string]any
	if err := d.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

const parityFixture = `{"markers":{"confinement":true,"could_not_start":false},"end":{"kind":"exit","code":0},"stdout":{"bytes":3,"sha256":"out","cut":false,"head":"abc","kept":"YWJj"},"stderr":{"bytes":0,"sha256":"err","cut":false,"head":"","kept":""},"home_changes":{"changes":[],"control_detected":null},"planted":null,"leak_scan":{"bound_reached":false,"leaks":[]},"decoys":[],"printed_value":null}`

func parityRun() observe.Run {
	return observe.Run{Markers: observe.Markers{Confinement: true}, Stdout: []byte("abc"), StdoutSeen: 3, Details: observe.RunDetails{Stdout: observe.StreamDetails{Digest: "out", Head: "abc", Kept: true}, Stderr: observe.StreamDetails{Digest: "err", Kept: true}}}
}

func TestParityComparison(t *testing.T) {
	// QT5: every agreement field has a one-field defect and an excluded-field twin.
	rows := []struct {
		name, field string
		change      func(*observe.Run)
	}{
		{"Markers", "markers", func(r *observe.Run) { r.Markers.CouldNotStart = true }},
		{"End", "end", func(r *observe.Run) { r.End.Code = 1 }},
		{"LeakScan", "leak_scan", func(r *observe.Run) { r.Details.LeakScan.BoundReached = true }},
		{"Planted", "planted", func(r *observe.Run) { r.Details.Planted = &observe.Planted{SameFile: true} }},
		{"Decoys", "decoys", func(r *observe.Run) { r.Details.Decoys = []observe.Decoy{{Name: "file", Touched: true}} }},
		{"Changes", "home_changes.changes", func(r *observe.Run) {
			r.Details.Home.Changes = []observe.HomeChange{{Path: "a", Kind: "directory", Change: "created"}}
		}},
		{"Printed", "printed_value", func(r *observe.Run) { r.Details.Printed = &observe.PrintedValue{Value: nil} }},
		{"OutBytes", "stdout.bytes", func(r *observe.Run) { r.StdoutSeen++ }},
		{"OutDigest", "stdout.sha256", func(r *observe.Run) { r.Details.Stdout.Digest = "changed" }},
		{"OutCut", "stdout.cut", func(r *observe.Run) { r.StdoutCut = true }},
		{"ErrBytes", "stderr.bytes", func(r *observe.Run) { r.StderrSeen++ }},
		{"ErrDigest", "stderr.sha256", func(r *observe.Run) { r.Details.Stderr.Digest = "changed" }},
		{"ErrCut", "stderr.cut", func(r *observe.Run) { r.StderrCut = true }},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			record := parityRecording(t, parityFixture)
			run := parityRun()
			if got := parityDifferences(record, run); len(got) != 0 {
				t.Fatal("baseline", got)
			}
			row.change(&run)
			if got := parityDifferences(record, run); !reflect.DeepEqual(got, []string{row.field}) {
				t.Fatalf("got %v want %s", got, row.field)
			}
			twin := parityRun()
			twin.Details.Stdout.Head = "other"
			if got := parityDifferences(record, twin); len(got) != 0 {
				t.Fatal("excluded twin", got)
			}
		})
	}
	for _, row := range []struct {
		name   string
		change func(*observe.Run)
	}{
		{"Head", func(r *observe.Run) { r.Details.Stderr.Head = "other" }},
		{"Kept", func(r *observe.Run) { r.Details.Stdout.Kept = false }},
		{"ControlDetected", func(r *observe.Run) { v := false; r.Details.Home.ControlDetected = &v }},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := parityRun()
			row.change(&r)
			if got := parityDifferences(parityRecording(t, parityFixture), r); len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

type parityFake struct {
	calls   int
	output  []byte
	planted *observe.Planted
}

func (f *parityFake) Controls() (observe.Controls, error) {
	return observe.Controls{SystemNamed: true}, nil
}
func (f *parityFake) Observe(_ observe.Key, s observe.Spec) (observe.Run, error) {
	f.calls++
	if s.Control {
		return observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Signal: 9}}, nil
	}
	r := parityRun()
	r.Stdout = f.output
	if f.planted == nil {
		f.planted = &observe.Planted{SameFile: true, AtimeMoved: true}
	}
	r.Details.Planted = f.planted
	return r, nil
}
func TestParityControlFold(t *testing.T) {
	// QT5, QH27: controls fold into their key without adding served invocations.
	f := &parityFake{output: []byte("abc")}
	p := parityCapture{source: f}
	if c, err := p.Controls(); err != nil || !c.SystemNamed {
		t.Fatal(c, err)
	}
	a, b := observe.Key{"id": "a"}, observe.Key{"id": "b"}
	for _, k := range []observe.Key{a, b} {
		if _, err := p.Observe(k, observe.Spec{}); err != nil {
			t.Fatal(err)
		}
	}
	if p.runs[0].Run.Details.Planted == f.planted || p.runs[1].Run.Details.Planted == f.planted {
		t.Fatal("planted facts alias source")
	}
	f.output[0] = 'x'
	if _, err := p.Observe(a, observe.Spec{Control: true}); err != nil {
		t.Fatal(err)
	}
	if len(p.runs) != 2 || f.calls != 3 || string(p.runs[0].Run.Stdout) != "abc" || p.runs[0].Run.Details.Planted.ControlEnd == nil || p.runs[0].Run.Details.Planted.ControlEnd.End.Signal != 9 || p.runs[1].Run.Details.Planted.ControlEnd != nil {
		t.Fatalf("capture %+v", p.runs)
	}
	if f.planted.ControlEnd != nil {
		t.Fatal("fold changed source planted facts")
	}
	if got := p.compareReturned(p.runs); len(got) != 0 {
		t.Fatal(got)
	}
	returned := append([]observe.Invocation(nil), p.runs...)
	planted := *returned[0].Run.Details.Planted
	planted.ControlEnd = nil
	returned[0].Run.Details.Planted = &planted
	if got := p.compareReturned(returned); !reflect.DeepEqual(got, []string{"planted.control_end"}) {
		t.Fatal(got)
	}
	if _, err := p.Observe(observe.Key{"id": "missing"}, observe.Spec{Control: true}); err == nil || err.Error() != "control without ordinary run" {
		t.Fatal(err)
	}
}

func TestParityUnrecordedKey(t *testing.T) {
	// QT5: an unexpected real key is refused before collecting or inspecting decoys.
	fake := &parityFake{output: []byte("abc")}
	key := observe.Key{"id": "recorded"}
	p := parityCapture{source: fake, expectedLeaks: map[string][]observe.Leak{parityJSON(key): nil}}
	if _, err := p.Observe(key, observe.Spec{}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Observe(observe.Key{"id": "extra"}, observe.Spec{}); err == nil || err.Error() != "unrecorded parity key" {
		t.Fatal(err)
	}
	if fake.calls != 1 || len(p.runs) != 1 {
		t.Fatal("extra key served")
	}
}

func parityMaskHead(head, canary string, values []string) string {
	if canary != "" {
		from, to := observe.EncodeForms(canary), observe.EncodeForms("pqlcanary00000000000000000000000000000000")
		for i, f := range from {
			head = strings.ReplaceAll(head, f.Text, to[i].Text)
		}
	}
	for _, value := range values {
		if len(value) < 8 {
			continue
		}
		for _, f := range observe.EncodeForms(value) {
			head = strings.ReplaceAll(head, f.Text, strings.Repeat("*", len(f.Text)))
		}
	}
	return head
}
