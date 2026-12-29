package grade

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type replayWiringSource struct{}

func (replayWiringSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (replayWiringSource) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	return observe.Run{End: observe.End{Code: 9}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}, nil
}
func wiringReplay(t *testing.T) (Options, Dependencies, *Result, *ReplaySet) {
	t.Helper()
	o, d, r := frontFixture(t)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	sub, e := subject.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	subjectObject(sub["live"])["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{}, "remote_effect": "none", "remote_safe": nil, "local_writes": false, "calls": nil, "cost_per_call": "0", "needs_credential": false, "network_down": "fails", "prints_source": false, "fallback": strictjson.Array{}, "per_grade_arg": nil, "live_args": strictjson.Array{}, "store_only_args": nil, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}}
	if err = os.WriteFile(o.SubjectFile, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}

	o.Mode, o.PlanOnly, o.ReplayFrom = plan.ReplayMode, false, t.TempDir()
	set := &ReplaySet{Digest: strings.Repeat("a", 64), Facts: strictjson.Object{}, Outcomes: map[string]strictjson.Object{}}
	d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return set, nil }
	d.LiveSource = func(p Planned, _ *throwaway.Workspace, _ *record.Masker) (observe.LiveSource, func() error, error) {
		set.Served = func() []decide.ReplayInvocation { return []decide.ReplayInvocation{} }
		set.Facts["binary_digest"] = p.Binary.Digest
		set.Facts["mcp_executable_digest"] = nil
		for _, ch := range p.Plan.Checks {
			set.Outcomes[ch.ID] = strictjson.Object{"outcome": "held"}
		}
		return replayWiringSource{}, func() error { return nil }, nil
	}
	return o, d, r, set
}
func TestReplayRunDivergence(t *testing.T) {
	o, d, r, _ := wiringReplay(t)
	var saved store.Record
	d.Write = func(rec store.Record) error { saved = rec; return nil }
	code, err := Run(o, d, io.Discard)
	if code == 2 || (err != nil && !strings.Contains(err.Error(), "U15 decision unavailable")) {
		t.Fatal(code, err)
	}
	evidence := subjectArray(subjectObject(saved.JudgeInput)["evidence"])
	found := false
	for _, v := range subjectArray(r.Live["causes"]) {
		if subjectObject(v)["cause"] == "replay_diverged" {
			found = true
		}
	}
	if len(evidence) == 0 || !found {
		t.Fatalf("missing divergence: %s", strictjson.Write(r.Live))
	}
}
func replayWiringBaseline(t *testing.T, path, lane string) strictjson.Object {
	t.Helper()
	raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/examples/baseline-01.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, rule := store.ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	doc["subject_file_path"], doc["lane"] = path, lane
	doc["baseline"] = strictjson.Object{"entries": strictjson.Array{}}
	doc["preimages"], doc["live_preimages"], doc["standings"] = strictjson.Object{}, strictjson.Object{}, strictjson.Object{}
	if _, rule = store.ParseBaseline(strictjson.Write(doc)); rule != "" {
		t.Fatal(rule)
	}
	return doc
}
func TestReplayRunBaselineLane(t *testing.T) {
	for _, name := range []string{"automatic", "otherSet"} {
		t.Run(name, func(t *testing.T) {
			o, d, _, set := wiringReplay(t)
			canonical, err := physicalSubjectPath(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			digest := set.Digest
			if name == "otherSet" {
				digest = strings.Repeat("b", 64)
			}
			doc := replayWiringBaseline(t, canonical, "replay/"+digest)
			root := filepath.Join(t.TempDir(), "store")
			st, err := store.New(root)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := st.PrepareBaseline(canonical, strictjson.Write(doc))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = prepared.Publish(); err != nil {
				t.Fatal(err)
			}
			d.ReadStoreRoot = func() (string, error) { return root, nil }
			if name == "otherSet" {
				o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
				if err = os.WriteFile(o.Baseline, strictjson.Write(doc), 0600); err != nil {
					t.Fatal(err)
				}
				d.ReplaySetRemoved = func(string) (bool, error) { return false, nil }
			}
			var saved store.Record
			d.Write = func(rec store.Record) error { saved = rec; return nil }
			code, err := Run(o, d, io.Discard)
			if name == "otherSet" {
				assertFailure(t, code, err, 2, "QL4", "baseline_other_set")
				return
			}
			if code == 2 || (err != nil && !strings.Contains(err.Error(), "U15 decision unavailable")) {
				t.Fatal(code, err)
			}
			if subjectObject(subjectObject(saved.JudgeInput)["baseline"])["entries"] == nil {
				t.Fatalf("automatic replay baseline not selected: %s", strictjson.Write(saved.JudgeInput))
			}
		})
	}
}
func TestReplayRunNoDigestAnchor(t *testing.T) {
	o, d, r, set := wiringReplay(t)
	set.Digest, set.Unusable = "", "missing COMPLETE"
	o.Anchor = true
	proposed := false
	d.Judge = func(input []byte) ([]byte, int) {
		output, code := judge.Judge(input)
		value, ok := strictjson.Read(output, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatal("judge output")
		}
		doc := subjectObject(value)
		if subjectObject(doc["anchor"]) != nil {
			// Force the judge's publishable decision to exercise the independent
			// grade-side digest guard even when every check is not observed.
			doc["anchor"] = strictjson.Object{"result": "anchored", "baseline": strictjson.Object{"entries": strictjson.Array{}}}
			proposed = true
			return strictjson.Write(doc), code
		}
		return output, code
	}

	d.ReadStoreRoot = func() (string, error) { t.Fatal("automatic baseline read without digest"); return "", nil }
	root := t.TempDir()
	d.StoreRoot = func() (string, error) { return root, nil }
	code, err := Run(o, d, io.Discard)
	if code == 2 || (err != nil && !strings.Contains(err.Error(), "U15 decision unavailable")) {
		t.Fatal(code, err)
	}
	if !proposed {
		t.Fatal("judge did not exercise anchor publication")
	}
	if !strings.Contains(string(strictjson.Write(r.Live["statements"])), "nothing is anchored") {
		t.Fatal(r.Live)
	}
	if err = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.Name() == "baselines" {
			t.Errorf("baseline directory written: %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
