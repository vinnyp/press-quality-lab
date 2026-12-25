package grade

import (
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestReplayDivergenceControl(t *testing.T) {
	for _, row := range []struct {
		name, live, replay, binary string
		mcp                        any
		want                       bool
	}{
		{"held_to_failed", "held", "not_held", "binary", nil, true},
		{"failed_to_held", "not_held", "held", "binary", nil, true},
		{"same", "not_held", "not_held", "binary", nil, false},
		{"live_unobserved", "not_observed", "held", "binary", nil, true},
		{"live_unobserved_red", "not_observed", "not_held", "binary", nil, true},
		{"replay_unobserved", "held", "not_observed", "binary", nil, false},
		{"new_check", "", "held", "binary", nil, false},
		{"changed_binary", "held", "not_held", "different", nil, false},
		{"changed_mcp", "held", "not_held", "binary", "mcp", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			set := &ReplaySet{Facts: strictjson.Object{"binary_digest": row.binary, "mcp_executable_digest": row.mcp}, Outcomes: map[string]strictjson.Object{}}
			if row.live != "" {
				set.Outcomes["one"] = strictjson.Object{"outcome": row.live, "failure_kind": "other"}
			}
			checks := []collect.Check{{Plan: plan.Check{ID: "one"}, Result: decide.Result{Outcome: decide.Outcome(row.replay), Reason: "original", Cause: "original", FailureKind: "predicate"}}}
			before := checks[0].Result
			replayDivergence(checks, set, snapshot{Binary: Executable{Digest: "binary"}})
			got := checks[0].Result
			if row.want {
				if got.Outcome != "not_observed" || got.Reason != "input_missing" || got.Cause != "replay_diverged" || got.FailureKind != "" {
					t.Fatal(got)
				}
			} else if !reflect.DeepEqual(got, before) {
				t.Fatalf("changed %v to %v", before, got)
			}
		})
	}
}

func TestReplayUnreadableAndUnusable(t *testing.T) {
	for _, readable := range []bool{false, true} {
		t.Run(map[bool]string{false: "unreadable", true: "unusable"}[readable], func(t *testing.T) {
			o, d, r := frontFixture(t)
			o.Mode, o.PlanOnly, o.ReplayFrom = plan.ReplayMode, false, t.TempDir()+"/set"
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) {
				if !readable {
					return nil, os.ErrNotExist
				}
				return &ReplaySet{Unusable: "missing or malformed COMPLETE"}, nil
			}
			if readable {
				if err := os.Mkdir(o.ReplayFrom, 0700); err != nil {
					t.Fatal(err)
				}
			}
			d.ReadStoreRoot = func() (string, error) { t.Fatal("set without digest read automatic baseline"); return "", nil }
			var saved store.Record
			d.Write = func(rec store.Record) error { saved = rec; return nil }
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				t.Fatal("subject started")
				return nil, nil, nil
			}
			code, err := Run(o, d, io.Discard)
			if !readable {
				assertFailure(t, code, err, 2, "QL55", "recording_unreadable")
				if r.Live != nil || r.Standing.Standing != "none" {
					t.Fatal(r.Report())
				}
				return
			}
			if err != nil || code == 70 || code == 2 {
				t.Fatalf("%d %v", code, err)
			}
			summary := subjectObject(r.Live["summary"])
			if r.Mode != "replay" || r.Standing.Standing != "none" || r.Live["grade_id"] != nil || summary["plan"] != nil || summary["cost_report"] != nil || summary["recording_digest"] != nil || summary["complete"] != false {
				t.Fatal(r.Report())
			}
			evidence := subjectArray(subjectObject(saved.JudgeInput)["evidence"])
			if len(evidence) == 0 {
				t.Fatal("no checks")
			}
			for _, v := range evidence {
				e := subjectObject(v)
				if e["outcome"] != "not_observed" || e["reason"] != "input_missing" || e["tier"] != "replay" {
					t.Fatal(e)
				}
			}
			for _, v := range subjectArray(r.Live["causes"]) {
				if subjectObject(v)["cause"] != "recording_unusable" {
					t.Fatal(v)
				}
			}
			if !strings.Contains(string(strictjson.Write(r.Live["statements"])), "COMPLETE") {
				t.Fatal("missing diagnostic")
			}
		})
	}
}

func TestReplayDeclarationsNoLivePricingOrValues(t *testing.T) {
	s := subject.File{"subject_file_version": "1.1", "binary": strictjson.Object{"placeholder": "fill"}, "live": strictjson.Object{"base_url": strictjson.Object{"env": "BASE"}, "origin": "https://upstream.invalid", "base_path": "/api", "cost_unit": strictjson.Object{"placeholder": "fill"}, "credentials": strictjson.Array{}, "commands": strictjson.Array{strictjson.Object{"calls": strictjson.Object{"placeholder": "fill"}, "cost_per_call": strictjson.Object{"placeholder": "fill"}}}}}
	if _, err := liveDeclarations(Options{Mode: plan.ReplayMode}, s, record.NewMasker(nil, nil)); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"base_url", "origin", "base_path"} {
		t.Run(field, func(t *testing.T) {
			l := subjectObject(s["live"])
			old := l[field]
			l[field] = strictjson.Object{"placeholder": "fill"}
			defer func() { l[field] = old }()
			_, err := liveDeclarations(Options{Mode: plan.ReplayMode}, s, record.NewMasker(nil, nil))
			assertFailure(t, 2, err, 2, "QL10", "live_declarations_missing")
		})
	}
}

func TestReplayFrontRefusalOrder(t *testing.T) {
	for _, row := range []struct {
		name, rule, cause string
		code              int
	}{
		{"control", "", "", 0}, {"relay", "QL29", "relay_unusable", 70}, {"home", "QL22", "real_home_unreadable", 70}, {"copy", "QL29", "copy_changed", 70},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			raw, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			s, e := subject.Parse(raw)
			if e != nil {
				t.Fatal(e)
			}
			in, err := planningInput(o, s)
			if err != nil {
				t.Fatal(err)
			}
			w, err := d.Workspace()
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			}()
			var order []string
			d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
				order = append(order, "relay")
				if row.name == "relay" {
					return "", nil, failure(70, "QL29", "relay_unusable")
				}
				return "", func() (bool, error) { order = append(order, "copy"); return row.name == "copy", nil }, nil
			}
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) {
				order = append(order, "home")
				if row.name == "home" {
					return nil, failure(70, "QL22", "real_home_unreadable")
				}
				return nil, nil
			}
			set := &ReplaySet{Facts: strictjson.Object{"synthetic": strictjson.Object{"loopback_identity": true, "synthetic_credentials": true}}}
			r := Result{}
			code, err := replayFront(d, &r, w, in, set, plan.Plan{}, func([]collect.Check, observe.Controls) (int, error) { t.Fatal("unusable"); return 0, nil }, func(LiveHomeGuard, map[string]throwaway.LiveCopy) (int, error) {
				order = append(order, "run")
				return 0, nil
			})
			want := map[string][]string{"control": {"relay", "home", "copy", "run"}, "relay": {"relay"}, "home": {"relay", "home"}, "copy": {"relay", "home", "copy"}}[row.name]
			if !reflect.DeepEqual(order, want) {
				t.Fatal(order)
			}
			if row.name == "control" {
				if code != 0 || err != nil || r.Live == nil {
					t.Fatal(code, err, r)
				}
			} else {
				assertFailure(t, code, err, row.code, row.rule, row.cause)
				if r.Live != nil {
					t.Fatal("refusal has collection report")
				}
			}
		})
	}
}

func TestReplayBaselineRefusals(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	lookup := func(digest string) (bool, error) { return digest == strings.Repeat("d", 64), nil }
	for _, row := range []struct{ lane, digest, rule, cause string }{
		{"offline", b, "", ""}, {"live", b, "", ""}, {"replay/" + b, b, "", ""}, {"replay/" + a, b, "QL4", "baseline_other_set"}, {"replay/" + strings.Repeat("d", 64), b, "QL25", "baseline_set_gone"},
	} {
		err := replayBaseline(strictjson.Object{"baseline_version": "1.2", "lane": row.lane}, &ReplaySet{Digest: row.digest}, lookup)
		if row.rule == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else {
			assertFailure(t, 2, err, 2, row.rule, row.cause)
		}
	}
}

func TestReplayStatementsAndReport(t *testing.T) {
	set := &ReplaySet{Digest: strings.Repeat("a", 64), Facts: strictjson.Object{"date": "2026-12-02T12:00:00Z", "binary_digest": strings.Repeat("b", 64), "mcp_executable_digest": strings.Repeat("c", 64)}}
	live := replayLive(set)
	if approval, present := live["approval"]; !present || approval != nil {
		t.Fatalf("replay approval: present=%t value=%v", present, approval)
	}
	text := string(strictjson.Write(live["statements"]))
	for _, literal := range []string{"2026-12-02T12:00:00Z", strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64), "filesystem confinement", "environment only", "API's current behaviour", "authentication with the real key", "real rate limits", "remote effect of writes", "bypass traffic", "timing", "request headers", "Content-Encoding", "Content-Length", "pqlheader", "integrity, not origin", "masked values other than values the engine placed"} {
		if !strings.Contains(text, literal) {
			t.Fatalf("missing %q in %s", literal, text)
		}
	}
	r := Result{Mode: "replay", Live: live, Standing: Standing{Standing: "none"}}
	report := r.Report()
	if report["report_version"] != "4" || report["mode"] != "replay" || report["standing"] != "none" || report["live"] == nil {
		t.Fatal(report)
	}
}

func TestReplayMCPBinaryIdentity(t *testing.T) {
	set := &ReplaySet{Facts: strictjson.Object{"binary_digest": "binary", "mcp_executable_digest": "mcp"}, Outcomes: map[string]strictjson.Object{"one": {"outcome": "not_held"}}}
	for _, digest := range []string{"mcp", "different"} {
		checks := []collect.Check{{Plan: plan.Check{ID: "one"}, Result: decide.Result{Outcome: "held"}}}
		replayDivergence(checks, set, snapshot{Binary: Executable{Digest: "binary"}, MCPExecutable: &Executable{Digest: digest}})
		want := "held"
		if digest == "mcp" {
			want = "not_observed"
		}
		if string(checks[0].Result.Outcome) != want {
			t.Fatal(digest, checks)
		}
	}
}

func TestReplayDeclarationRefusalCells(t *testing.T) {
	for _, row := range []struct{ name, rule string }{{"version", "QL9"}, {"form", "QL11"}} {
		t.Run(row.name, func(t *testing.T) {
			s := subject.File{"subject_file_version": "1.1", "live": strictjson.Object{"base_url": strictjson.Object{"env": "BASE"}, "origin": "https://upstream.invalid", "base_path": "/api", "credentials": strictjson.Array{strictjson.Object{"env": "SYNTH_CREDENTIAL", "form": strictjson.Object{"prefix": "", "length": strictjson.Number("20"), "alphabet": "hex-lower"}}}}}
			if _, err := liveDeclarations(Options{Mode: plan.ReplayMode}, s, record.NewMasker(nil, nil)); err != nil {
				t.Fatal(err)
			}
			if row.name == "version" {
				s["subject_file_version"] = "1.0"
			} else {
				subjectObject(subjectArray(subjectObject(s["live"])["credentials"])[0])["form"] = strictjson.Object{"placeholder": "Supply the form."}
			}
			_, err := liveDeclarations(Options{Mode: plan.ReplayMode}, s, record.NewMasker(nil, nil))
			assertFailure(t, 2, err, 2, row.rule, "live_declarations_missing")
		})
	}
}

func TestReplayNoDigestStatement(t *testing.T) {
	live := replayLive(&ReplaySet{})
	if !strings.Contains(string(strictjson.Write(live["statements"])), "no verified digest; no baseline is selected automatically and nothing is anchored") {
		t.Fatal(live)
	}
	err := replayBaseline(strictjson.Object{"baseline_version": "1.2", "lane": "replay/" + strings.Repeat("a", 64)}, &ReplaySet{}, func(string) (bool, error) { return false, nil })
	assertFailure(t, 2, err, 2, "QL4", "baseline_other_set")
}

func TestU19NeverStartedBaseline(t *testing.T) {
	err := replayBaseline(strictjson.Object{"baseline_version": "1.2", "lane": "replay/" + strings.Repeat("a", 64)}, &ReplaySet{Digest: strings.Repeat("b", 64)}, func(string) (bool, error) { return false, nil })
	assertFailure(t, 2, err, 2, "QL4", "baseline_other_set")
}

// QL68: an unusable recording cannot replace the fixed exclusion gap.
func TestReplayUnusablePreservesExclusionGap(t *testing.T) {
	o, d, _ := frontFixture(t)
	raw, err := os.ReadFile(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	file, parseErr := subject.Parse(raw)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	in, err := planningInput(o, file)
	if err != nil {
		t.Fatal(err)
	}
	w, err := d.Workspace()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	gap := plan.Check{ID: "gap", Mode: plan.ReplayMode, Preimage: plan.Object{"family": "exclusion", "probe": "gap"}}
	ordinary := plan.Check{ID: "ordinary", Mode: plan.ReplayMode, Preimage: plan.Object{"family": "bare"}}
	finished := false
	result := Result{}
	code, err := replayFront(d, &result, w, in, &ReplaySet{Unusable: "missing COMPLETE"}, plan.Plan{Checks: []plan.Check{gap, ordinary}}, func(checks []collect.Check, _ observe.Controls) (int, error) {
		finished = true
		if len(checks) != 2 {
			t.Fatalf("checks: %+v", checks)
		}
		for i, want := range []string{"no_credit_left", "recording_unusable"} {
			got := checks[i].Result
			if got.Outcome != decide.NotObserved || got.Reason != "input_missing" || got.Cause != want {
				t.Fatalf("check %d: %+v", i, got)
			}
		}
		return 0, nil
	}, func(LiveHomeGuard, map[string]throwaway.LiveCopy) (int, error) {
		t.Fatal("unusable replay started subject")
		return 70, nil
	})
	if err != nil || code != 0 || !finished {
		t.Fatalf("code %d finish %t: %v", code, finished, err)
	}
}
