package confine_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

type parityDifference struct {
	Field    string `json:"field"`
	Recorded any    `json:"recorded"`
	Actual   any    `json:"actual"`
}
type parityMismatch struct {
	Form        string             `json:"form"`
	Key         string             `json:"key"`
	Context     string             `json:"context"`
	Differences []parityDifference `json:"differences"`
	StdoutHead  string             `json:"stdout_head"`
	StderrHead  string             `json:"stderr_head"`
}
type parityNamedList struct {
	Count int      `json:"count"`
	Names []string `json:"names"`
}

func parityNames(names []string) parityNamedList {
	names = slices.Clone(names)
	slices.Sort(names)
	names = slices.Compact(names)
	return parityNamedList{len(names), names}
}

type parityFormReport struct {
	Invocations  parityNamedList  `json:"invocations_replayed"`
	Runs         int              `json:"runs"`
	CategoryRuns map[string]int   `json:"category_runs"`
	Mismatches   []parityMismatch `json:"mismatches"`
	Extras       parityNamedList  `json:"extras"`
	Unservable   parityNamedList  `json:"unservable"`
	Unnamed      parityNamedList  `json:"unnamed"`
	NotEvaluated []string         `json:"not_evaluated"`
	Start        time.Time        `json:"start"`
	End          time.Time        `json:"end"`
}
type parityReport struct {
	Forms map[string]parityFormReport `json:"forms"`
	Start time.Time                   `json:"start"`
	End   time.Time                   `json:"end"`
}

// A completed form replaces its prior shard, so retrying a shard cannot inflate
// coverage. Different forms are retained. Callers serialize report writers.
func parityMerge(path string, shard parityReport) error {
	report := parityReport{Forms: map[string]parityFormReport{}}
	data, err := os.ReadFile(path)
	if err == nil {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if err := decoder.Decode(&report); err != nil {
			return err
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return errors.New("trailing JSON in parity report")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if report.Forms == nil {
		report.Forms = map[string]parityFormReport{}
	}
	for form, result := range shard.Forms {
		report.Forms[form] = result
	}
	if report.Start.IsZero() || shard.Start.Before(report.Start) {
		report.Start = shard.Start
	}
	if shard.End.After(report.End) {
		report.End = shard.End
	}
	data, err = json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".parity-report-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			panic(err)
		}
	}()
	_, writeErr := f.Write(append(data, '\n'))
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(name, path)
}
func TestParityReportMerge(t *testing.T) {
	// QT5: shards preserve all forms, failures, names and time bounds; retries replace a form.
	path := filepath.Join(t.TempDir(), "report.json")
	a, b := time.Unix(100, 0).UTC(), time.Unix(200, 0).UTC()
	first := parityFormReport{Invocations: parityNames([]string{"key_b", "key_a", "key_a"}), Runs: 5, Mismatches: []parityMismatch{{Form: "first", Key: "key_a", Context: "repeat_1", Differences: []parityDifference{{Field: "end", Recorded: json.Number("9007199254740993"), Actual: "signal"}}}}, Extras: parityNames([]string{"extra"}), Unservable: parityNames([]string{"step"}), Unnamed: parityNames([]string{"unnamed"}), NotEvaluated: []string{"failed_control"}, Start: a, End: b}
	for _, shard := range []parityReport{{Forms: map[string]parityFormReport{"first": first}, Start: a, End: b}, {Forms: map[string]parityFormReport{"second": {Runs: 25}}, Start: b, End: b.Add(time.Second)}, {Forms: map[string]parityFormReport{"second": {Runs: 30}}, Start: b, End: b.Add(2 * time.Second)}, {Start: b, End: b}} {
		if err := parityMerge(path, shard); err != nil {
			t.Fatal(err)
		}
	}
	var got parityReport
	decoder := json.NewDecoder(bytes.NewReader(parityReadReport(t, path)))
	decoder.UseNumber()
	if err := decoder.Decode(&got); err != nil {
		t.Fatal(err)
	}
	want := parityReport{Forms: map[string]parityFormReport{"first": first, "second": {Runs: 30}}, Start: a, End: b.Add(2 * time.Second)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
	if first.Invocations.Count != 2 || !reflect.DeepEqual(first.Invocations.Names, []string{"key_a", "key_b"}) {
		t.Fatal(first.Invocations)
	}
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := parityMerge(path, parityReport{}); err == nil || err.Error() != "invalid character 'b' looking for beginning of value" {
		t.Fatal(err)
	}
	if string(parityReadReport(t, path)) != "broken" {
		t.Fatal("corrupt report overwritten")
	}
	if err := os.WriteFile(path, []byte(`{} {}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := parityMerge(path, parityReport{}); err == nil {
		t.Fatal("report with trailing JSON accepted")
	}
}
func parityReadReport(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// compare observes each expected key at least once. Extras are inventory only.
func (r *parityFormReport) compare(form, context string, expected map[string]map[string]any, actual []observe.Invocation, decoys bool) {
	seen := map[string]bool{}
	for _, inv := range actual {
		key := parityJSON(inv.Key)
		want, ok := expected[key]
		r.Runs++
		if !ok {
			r.Extras.Names = append(r.Extras.Names, context+":"+key)
			continue
		}
		seen[key] = true
		r.Invocations.Names = append(r.Invocations.Names, key)
		projected := observe.ProjectRun(inv.Run)
		mismatch := parityMismatch{Form: form, Key: key, Context: context, StdoutHead: inv.Run.Details.Stdout.Head, StderrHead: inv.Run.Details.Stderr.Head}
		for _, field := range parityFields {
			if field == "decoys" && !decoys {
				continue
			}
			a, b := parityValue(want, field), parityValue(projected, field)
			if parityJSON(a) != parityJSON(b) {
				mismatch.Differences = append(mismatch.Differences, parityDifference{field, a, b})
			}
		}
		if len(mismatch.Differences) > 0 {
			r.Mismatches = append(r.Mismatches, mismatch)
		}
	}
	for key := range expected {
		if !seen[key] {
			r.NotEvaluated = append(r.NotEvaluated, context+":missing:"+key)
		}
	}
}
func TestParityReportComparison(t *testing.T) {
	// QT5: compare only context keys, report extras, and fail coverage on absent observations.
	key := observe.Key{"id": "target"}
	want := parityRecording(t, parityFixture)
	expected := map[string]map[string]any{parityJSON(key): want}
	run := parityRun()
	run.End.Code = 7
	run.Details.Decoys = []observe.Decoy{{Name: "decoy", Touched: true}}
	var got parityFormReport
	got.compare("form", "context", expected, []observe.Invocation{{Key: key, Run: run}, {Key: observe.Key{"id": "extra"}, Run: parityRun()}}, false)
	wantReport := parityFormReport{
		Runs:        2,
		Invocations: parityNamedList{Names: []string{`{"id":"target"}`}},
		Extras:      parityNamedList{Names: []string{`context:{"id":"extra"}`}},
		Mismatches:  []parityMismatch{{Form: "form", Key: `{"id":"target"}`, Context: "context", StdoutHead: "abc", Differences: []parityDifference{{Field: "end", Recorded: map[string]any{"kind": "exit", "code": 0}, Actual: map[string]any{"kind": "exit", "code": 7}}}}},
	}
	if parityJSON(got) != parityJSON(wantReport) {
		t.Fatalf("got %s want %s", parityJSON(got), parityJSON(wantReport))
	}
	var missing parityFormReport
	missing.compare("form", "context", expected, nil, false)
	if parityJSON(missing) != parityJSON(parityFormReport{NotEvaluated: []string{`context:missing:{"id":"target"}`}}) {
		t.Fatal(missing)
	}
	var repeated parityFormReport
	repeated.compare("form", "repeat", expected, []observe.Invocation{{Key: key, Run: run}}, true)
	wantReport.Runs = 1
	wantReport.Extras = parityNamedList{}
	wantReport.Mismatches[0].Context = "repeat"
	wantReport.Mismatches[0].Differences = append(wantReport.Mismatches[0].Differences, parityDifference{Field: "decoys", Recorded: []any{}, Actual: []any{map[string]any{"name": "decoy", "touched": true}}})
	if parityJSON(repeated) != parityJSON(wantReport) {
		t.Fatalf("got %s want %s", parityJSON(repeated), parityJSON(wantReport))
	}
}

func (r *parityFormReport) compareFold(form, context string, captured, returned []observe.Invocation) {
	for _, inv := range captured {
		if inv.Run.Details.Planted == nil {
			continue
		}
		key := parityJSON(inv.Key)
		want := parityValue(observe.ProjectRun(inv.Run), "planted.control_end")
		var actual any
		found := false
		for _, other := range returned {
			if parityJSON(other.Key) != key {
				continue
			}
			found = true
			if other.Run.Details.Planted != nil {
				actual = parityValue(observe.ProjectRun(other.Run), "planted.control_end")
			}
			if parityJSON(want) != parityJSON(actual) {
				break
			}
		}
		if !found || parityJSON(want) != parityJSON(actual) {
			r.Mismatches = append(r.Mismatches, parityMismatch{Form: form, Key: key, Context: context, StdoutHead: inv.Run.Details.Stdout.Head, StderrHead: inv.Run.Details.Stderr.Head, Differences: []parityDifference{{Field: "planted.control_end", Recorded: want, Actual: actual}}})
		}
	}
}
func TestParityReportFold(t *testing.T) {
	// QT5, QH27: collect's returned control end is checked and both values are retained.
	run := parityRun()
	run.Details.Planted = &observe.Planted{SameFile: true, ControlEnd: &observe.InvocationProtocol{End: observe.End{Signal: 9}, Markers: observe.Markers{Confinement: true}}}
	captured := []observe.Invocation{{Key: observe.Key{"id": "planted"}, Run: run}}
	var report parityFormReport
	report.compareFold("form", "context", captured, captured)
	if len(report.Mismatches) != 0 {
		t.Fatal(report)
	}
	var missing parityFormReport
	missing.compareFold("form", "context", captured, nil)
	if len(missing.Mismatches) != 1 || missing.Mismatches[0].Differences[0].Actual != nil {
		t.Fatal(missing)
	}
	broken := run
	broken.Details.Planted = &observe.Planted{SameFile: true}
	report.compareFold("form", "context", captured, []observe.Invocation{{Key: captured[0].Key, Run: broken}})
	if len(report.Mismatches) != 1 || report.Mismatches[0].Key != `{"id":"planted"}` || report.Mismatches[0].Differences[0].Recorded == nil || report.Mismatches[0].Differences[0].Actual != nil {
		t.Fatal(report)
	}
}

type parityCountingSource struct {
	source observe.Source
	calls  int
}

func (s *parityCountingSource) Controls() (observe.Controls, error) { return s.source.Controls() }
func (s *parityCountingSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	s.calls++
	return s.source.Observe(k, spec)
}
func TestParityReportRunCount(t *testing.T) {
	// QT5: the run count includes control observations without adding replayed keys.
	source := &parityCountingSource{source: &parityFake{output: []byte("abc")}}
	for _, control := range []bool{false, true} {
		if _, err := source.Observe(observe.Key{}, observe.Spec{Control: control}); err != nil {
			t.Fatal(err)
		}
	}
	if source.calls != 2 {
		t.Fatal(source.calls)
	}
}

func (r *parityFormReport) category(name string, start int) {
	if r.CategoryRuns == nil {
		r.CategoryRuns = map[string]int{}
	}
	r.CategoryRuns[name] += r.Runs - start
}

func (p *parityCapture) compare(r *parityFormReport, form, context string, expected map[string]map[string]any, actual []observe.Invocation, decoys bool) {
	r.compare(form, context, expected, actual, decoys)
	for _, inv := range actual {
		id := parityJSON(inv.Key)
		for _, place := range p.replacementFailures[id] {
			r.Mismatches = append(r.Mismatches, parityMismatch{Form: form, Key: id, Context: context, StdoutHead: inv.Run.Details.Stdout.Head, StderrHead: inv.Run.Details.Stderr.Head, Differences: []parityDifference{{Field: "parity_replacement", Recorded: place, Actual: nil}}})
		}
	}
}

func TestParityReplacementReport(t *testing.T) {
	// QT5: an absent replacement remains a mismatch and retains both masked stream heads.
	key := observe.Key{"id": "key"}
	run := parityRun()
	run.Details.Stdout.Head = "masked out"
	run.Details.Stderr.Head = "masked err"
	p := parityCapture{replacementFailures: map[string][]string{parityJSON(key): {"home/missing"}}}
	var report parityFormReport
	p.compare(&report, "form", "context", map[string]map[string]any{parityJSON(key): parityRecording(t, parityFixture)}, []observe.Invocation{{Key: key, Run: run}}, false)
	want := parityMismatch{Form: "form", Context: "context", Key: parityJSON(key), StdoutHead: "masked out", StderrHead: "masked err", Differences: []parityDifference{{Field: "parity_replacement", Recorded: "home/missing", Actual: nil}}}
	if len(report.Mismatches) != 1 || parityJSON(report.Mismatches[0]) != parityJSON(want) {
		t.Fatal(report)
	}
}

func TestParityReportCategory(t *testing.T) {
	// QT5: category totals retain all repeats and add later controls without resetting other categories.
	report := parityFormReport{Runs: 7}
	report.category("contexts", 2)
	report.Runs = 32
	report.category("targets", 7)
	report.Runs = 34
	report.category("contexts", 32)
	if parityJSON(report.CategoryRuns) != `{"contexts":7,"targets":25}` {
		t.Fatal(report.CategoryRuns)
	}
}
