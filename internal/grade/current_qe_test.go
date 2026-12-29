package grade

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QE4: selection precedes foreignness. A newer foreign baseline must never be
// skipped in favour of the older acceptable baseline in the same lane.
func TestCurrentForeignSelectionStops(t *testing.T) {
	// QE4 QE16

	for _, named := range []bool{false, true} {
		for _, kind := range []string{"confined", "other_rules"} {
			t.Run(kind+map[bool]string{true: "_named", false: "_stored"}[named], func(t *testing.T) {
				o, d, _ := fixture(t)
				root := filepath.Join(t.TempDir(), "store")
				canonical, err := physicalSubjectPath(o.SubjectFile)
				if err != nil {
					t.Fatal(err)
				}
				own := baseline20Fixture(t)
				own["created_at"] = "2026-12-01T00:00:00Z"
				storeFixture(t, root, canonical, own)
				foreign := baselineFixture(t)
				cause := "baseline_confined"
				if kind == "other_rules" {
					foreign = baseline20Fixture(t)
					subjectObject(foreign["rules"])["conformance"] = "0000000000000000000000000000000000000000000000000000000000000000"
					cause = "baseline_other_rules"
				}
				foreign["created_at"] = "2026-12-02T00:00:00Z"
				path := storeFixture(t, root, canonical, foreign)
				d.ReadStoreRoot = func() (string, error) { return root, nil }
				if named {
					o.Baseline = path
				}
				d.Host = func() (Host, error) { t.Fatal("host read after selected foreign baseline"); return Host{}, nil }
				d.OfflineApproval = func(Planned) error { t.Fatal("approval after selected foreign baseline"); return nil }
				var result Result
				d.Result = &result
				code, err := Run(o, d, io.Discard)
				assertFailure(t, code, err, 2, "QR22", cause)
				if !strictjson.EqualJSON(result.Refusal, strictjson.Object{"rule": "QR22", "cause": cause}) {
					t.Fatal(result.Refusal)
				}
			})
		}
	}
}

// QE16 QE23: the new approved-list failure is an engine fault, before any
// subject access. Both approval refusals remain request errors, before starts.
func TestCurrentExitClassification(t *testing.T) {
	// QE16

	for _, point := range []string{"rules", "approval_missing", "approval_declined"} {
		t.Run(point, func(t *testing.T) {
			o, d, _ := fixture(t)
			if point == "rules" {
				d.Rules = func() (ruleset.Result, error) { return ruleset.Result{}, errors.New("malformed approved list") }
				d.Open = func(string) (io.ReadCloser, error) { t.Fatal("subject read after malformed list"); return nil, nil }
			} else {
				d.OfflineApproval = func(Planned) error { return failure(2, "QE26", point) }
			}
			d.StoreRoot = func() (string, error) { t.Fatal("store created on refusal"); return "", nil }
			code, err := Run(o, d, io.Discard)
			want, rule, cause := 2, "QE26", point
			if point == "rules" {
				want, rule, cause = 70, "QR20", "malformed approved list"
			}
			assertFailure(t, code, err, want, rule, cause)
		})
	}
}

// QE23: subject validation wins even when the explicitly named baseline is
// unreadable. This uses the real parser and pipeline rather than a staged error.
func TestCurrentSubjectBeforeBaseline(t *testing.T) {
	// QE23

	o, d, _ := fixture(t)
	if err := os.WriteFile(o.SubjectFile, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	o.Baseline = filepath.Join(t.TempDir(), "absent.json")
	open := d.Open
	d.Open = func(path string) (io.ReadCloser, error) {
		if path == o.Baseline {
			t.Fatal("baseline read before subject validation")
		}
		if open != nil {
			return open(path)
		}
		return os.Open(path)
	}
	code, err := Run(o, d, io.Discard)
	var e *Error
	if code != 2 || !errors.As(err, &e) || e.Rule != "QS1" {
		t.Fatal(code, err)
	}
}

// QE23: the ordered pipeline reaches controls only after the root, list,
// subject, baseline, host and judge pre-check, followed by offline approval.
func TestCurrentPipelineOrder(t *testing.T) {
	// QE23

	o, d, _ := fixture(t)
	events := []string{}
	d.IDs = func() (int, int) { events = append(events, "root"); return 1000, 1000 }
	d.Rules = func() (ruleset.Result, error) { events = append(events, "rules"); return ruleset.Current() }
	baseline := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(baseline, strictjson.Write(baseline20Fixture(t)), 0600); err != nil {
		t.Fatal(err)
	}
	o.Baseline = baseline
	d.Open = func(path string) (io.ReadCloser, error) {
		if path == baseline {
			events = append(events, "baseline")
		} else {
			events = append(events, "subject")
		}
		return os.Open(path)
	}
	d.Host = func() (Host, error) { events = append(events, "host"); return Host{}, nil }
	calls := 0
	d.Judge = func(raw []byte) ([]byte, int) {
		calls++
		if calls == 1 {
			events = append(events, "precheck")
		}
		return judge.Judge(raw)
	}
	d.OfflineApproval = func(p Planned) error {
		if len(p.Plan.Checks) == 0 {
			t.Fatal("required set not fixed before approval")
		}
		events = append(events, "approval")
		return nil
	}
	d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		events = append(events, "source")
		return currentQEOrderedSource{events: &events}, nil, nil
	}
	if code, err := Run(o, d, io.Discard); err != nil || code == 70 {
		t.Fatal(code, err)
	}
	want := []string{"root", "rules", "subject", "baseline", "host", "precheck", "approval", "source", "controls"}
	if len(events) < len(want) || !reflect.DeepEqual(events[:len(want)], want) {
		t.Fatal("pipeline order", events)
	}
}

type currentQEOrderedSource struct{ events *[]string }

func (s currentQEOrderedSource) Controls() (observe.Controls, error) {
	*s.events = append(*s.events, "controls")
	return refusingTestSource{}.Controls()
}
func (s currentQEOrderedSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	*s.events = append(*s.events, "observe")
	return refusingTestSource{}.Observe(k, spec)
}
