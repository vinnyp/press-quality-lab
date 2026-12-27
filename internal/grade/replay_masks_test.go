package grade

import (
	"io"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QL70: which checks the guard stops and which reds the mark names.
// QL42, QL70, QE25: the guard, the divergence control and the mark, in order, and
// what the record lists of them.
func TestReplayMaskControls(t *testing.T) {
	for _, row := range []struct {
		name, version, live, replay, binary, family, cause string
		broken, masked, guarded, marked                    bool
	}{
		{"guard_red", "1", "held", "not_held", "binary", "", "recorded_body_broken", true, true, true, false},
		{"guard_hold", "1", "not_held", "held", "binary", "", "recorded_body_broken", true, true, true, false},
		{"guard_new_check", "1", "", "held", "binary", "", "recorded_body_broken", true, true, true, false},
		{"live_red_stands", "1", "not_held", "not_held", "binary", "", "", true, true, false, true},
		{"live_hold_stands", "1", "held", "held", "binary", "", "", true, true, false, false},
		{"changed_binary", "1", "held", "held", "changed", "", "recorded_body_broken", true, true, true, false},
		{"already_unobserved", "1", "held", "not_observed", "binary", "", "original", true, true, false, false},
		{"key_leak_exempt", "1", "not_held", "not_held", "binary", "key_leak", "", true, true, false, false},
		{"divergence_before_mark", "2", "held", "not_held", "binary", "", "replay_diverged", false, true, false, false},
		{"version_two_red", "2", "not_held", "not_held", "binary", "", "", false, true, false, true},
		{"version_two_new_check", "2", "", "not_held", "binary", "", "", false, true, false, true},
		{"no_mask", "2", "not_held", "not_held", "binary", "", "", false, false, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			key := plan.ProbeKey("byte_bound", nil, plan.Array{"list"}, 1)
			ch := plan.Check{ID: "check", Mode: plan.ReplayMode, Keys: []plan.Object{key}, Preimage: plan.Object{"family": row.family}}
			result := decide.Result{Outcome: decide.Outcome(row.replay), Level: 8}
			if row.replay == "not_observed" {
				result.Cause = "original"
			}
			checks := []collect.Check{{Plan: ch, Result: result, Invocations: []observe.Invocation{{Key: observe.Key(key)}}}}
			set := &ReplaySet{Facts: strictjson.Object{"recording_version": row.version, "binary_digest": row.binary}, Outcomes: map[string]strictjson.Object{}, Served: func() []decide.ReplayInvocation {
				return []decide.ReplayInvocation{{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "first", Broken: row.broken, Masked: row.masked}, {Name: "second", Broken: true, Masked: row.masked}}}}
			}}
			if !row.broken {
				set.Served = func() []decide.ReplayInvocation {
					return []decide.ReplayInvocation{{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "first", Masked: row.masked}}}}
				}
			}
			if row.live != "" {
				set.Outcomes[ch.ID] = strictjson.Object{"outcome": row.live}
			}
			if err := replayMaskControls(checks, plan.Plan{Checks: []plan.Check{ch}}, set, snapshot{Binary: Executable{Digest: "binary"}}); err != nil {
				t.Fatal(err)
			}
			got := checks[0].Result
			if row.marked {
				expected := result
				expected.ReplayMask = got.ReplayMask
				if !reflect.DeepEqual(got, expected) {
					t.Fatalf("mark changed result: got=%+v want=%+v", got, expected)
				}
			}
			if got.Cause != row.cause {
				t.Fatalf("result=%+v want cause=%s", got, row.cause)
			}
			if row.guarded && (got.Outcome != decide.NotObserved || got.Reason != "input_missing" || got.CauseExchange != "first") {
				t.Fatalf("guard=%+v", got)
			}
			listed := record.Listed(plan.Plan{}, plan.ReplayMode, nil, map[string]record.Resolution{ch.ID: {Result: got}}, nil)
			masks, masksOK := listed["masks"].(strictjson.Object)
			if !masksOK {
				t.Fatalf("expected strictjson.Object, got %T", listed["masks"])
			}
			for _, name := range []string{"guarded", "marked"} {
				rows, rowsOK := masks[name].(strictjson.Array)
				if !rowsOK {
					t.Fatalf("expected strictjson.Array, got %T", masks[name])
				}
				want := row.guarded
				if name == "marked" {
					want = row.marked
				}
				if (len(rows) == 1) != want {
					t.Fatalf("%s=%v want present=%v", name, rows, want)
				}
				if want {
					detail, detailOK := rows[0].(strictjson.Object)
					if !detailOK {
						t.Fatalf("expected strictjson.Object, got %T", rows[0])
					}
					live := row.live
					if live == "" {
						live = "none"
					}
					if detail["check_id"] != ch.ID || detail["exchange"] != "first" || detail["live_outcome"] != live {
						t.Fatal(detail)
					}
					if name == "marked" {
						action := "A response this check depends on holds a mask, which may be the cause. A live grade settles it."
						if row.live == "not_held" {
							action = "This check was also red in the live grade."
						}
						if detail["next_action"] != action {
							t.Fatal(detail)
						}
					}
				}
			}
		})
	}
}

// QL42, QL52: step 26 decides the sync's own run as it decides any check: the
// guard first, and the divergence control when no mask broke the body.
func TestReplayMaskSyncRun(t *testing.T) {
	for _, row := range []struct {
		name, live, replay, cause string
		broken                    bool
	}{
		{"guard_before_divergence", "held", "not_held", "recorded_body_broken", true},
		{"divergence", "held", "not_held", "replay_diverged", false},
		{"live_result_stands", "held", "held", "", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			key := plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)
			ch := plan.Check{ID: "check", Mode: plan.ReplayMode, Keys: []plan.Object{key}, Preimage: plan.Object{"family": "sync", "probe": "run"}}
			checks := []collect.Check{{Plan: ch, Result: decide.Result{Outcome: decide.Outcome(row.replay), Level: 24}, Invocations: []observe.Invocation{{Key: observe.Key(key)}}}}
			set := &ReplaySet{Facts: strictjson.Object{"recording_version": "1", "binary_digest": "binary"}, Outcomes: map[string]strictjson.Object{ch.ID: {"outcome": row.live}}, Served: func() []decide.ReplayInvocation {
				return []decide.ReplayInvocation{{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "page", Broken: row.broken, Masked: row.broken}}}}
			}}
			if err := replayMaskControls(checks, plan.Plan{Checks: []plan.Check{ch}}, set, snapshot{Binary: Executable{Digest: "binary"}}); err != nil {
				t.Fatal(err)
			}
			got := checks[0].Result
			if got.Cause != row.cause || (row.cause == "") != (got.Outcome == "held") {
				t.Fatalf("result=%+v want cause %q", got, row.cause)
			}
		})
	}
}

func TestReplayMaskGradeWiring(t *testing.T) {
	o, d, r, set := wiringReplay(t)
	original := d.LiveSource
	d.LiveSource = func(p Planned, w *throwaway.Workspace, m *record.Masker) (observe.LiveSource, func() error, error) {
		source, close, err := original(p, w, m)
		set.Facts["recording_version"] = "1"
		var served []decide.ReplayInvocation
		for _, ch := range p.Plan.Checks {
			for _, key := range ch.Keys {
				served = append(served, decide.ReplayInvocation{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "synthetic-exchange", Masked: true, Broken: true}}})
			}
		}
		set.Served = func() []decide.ReplayInvocation { return served }
		return source, close, err
	}
	var saved store.Record
	d.Write = func(rec store.Record) error { saved = rec; return nil }
	code, err := Run(o, d, io.Discard)
	if err != nil || code == 70 || code == 2 {
		t.Fatalf("code=%d err=%v", code, err)
	}
	masks := subjectObject(r.Listed["masks"])
	if len(subjectArray(masks["guarded"])) == 0 {
		t.Fatalf("no guarded checks: %s", strictjson.Write(r.Listed))
	}
	if !strictjson.EqualJSON(saved.Listed, r.Listed) {
		t.Fatal("stored record and report listed facts differ")
	}
	found := false
	for _, v := range subjectArray(r.Live["causes"]) {
		cause := subjectObject(v)
		if cause["cause"] == "recorded_body_broken" {
			found = true
			if cause["exchange"] != "synthetic-exchange" {
				t.Fatal(cause)
			}
		}
	}
	if !found {
		t.Fatal("guarded result did not reach report causes")
	}
}

func TestReplayServedAvailability(t *testing.T) {
	for _, row := range []struct {
		name           string
		served         func() []decide.ReplayInvocation
		ran, wantError bool
	}{
		{"missing_hook", nil, true, true},
		{"source_unavailable", func() []decide.ReplayInvocation { return nil }, true, true},
		{"none_served", func() []decide.ReplayInvocation { return []decide.ReplayInvocation{} }, true, false},
		{"no_invocation", nil, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			o, d, r, set := wiringReplay(t)
			source := d.LiveSource
			d.LiveSource = func(p Planned, w *throwaway.Workspace, m *record.Masker) (observe.LiveSource, func() error, error) {
				s, c, e := source(p, w, m)
				set.Served = row.served
				return s, c, e
			}
			if !row.ran {
				set.Unusable = "missing COMPLETE"
			}
			wrote := false
			d.Write = func(store.Record) error { wrote = true; return nil }
			code, err := Run(o, d, io.Discard)
			if row.wantError {
				if code != 70 || err == nil || wrote || subjectObject(r.Live["summary"])["complete"] == true {
					t.Fatalf("code=%d err=%v wrote=%v live=%v", code, err, wrote, r.Live)
				}
			} else if err != nil || code == 70 {
				t.Fatalf("code=%d err=%v", code, err)
			}
		})
	}
}

func TestReplayGuardFirstBrokenResponse(t *testing.T) {
	key := plan.ProbeKey("byte_bound", nil, plan.Array{"list"}, 1)
	ch := plan.Check{ID: "check", Mode: plan.ReplayMode, Keys: []plan.Object{key}}
	checks := []collect.Check{{Plan: ch, Result: decide.Result{Outcome: "held"}}}
	set := &ReplaySet{Facts: strictjson.Object{"recording_version": "1"}, Served: func() []decide.ReplayInvocation {
		return []decide.ReplayInvocation{{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "first", Masked: true}, {Name: "second", Masked: true, Broken: true}}}}
	}}
	if err := replayMaskControls(checks, plan.Plan{}, set, snapshot{}); err != nil {
		t.Fatal(err)
	}
	got := checks[0].Result
	if got.Outcome != decide.NotObserved || got.Cause != "recorded_body_broken" || got.CauseExchange != "second" || got.ReplayMask == nil || got.ReplayMask.Guarded != "second" {
		t.Fatalf("guard=%+v", got)
	}
}

func TestReplayGuardKeyLeakChangedBinary(t *testing.T) {
	key := plan.ProbeKey("key_leak", nil, nil, 1)
	ch := plan.Check{ID: "check", Mode: plan.ReplayMode, Keys: []plan.Object{key}, Preimage: plan.Object{"family": "key_leak"}}
	want := decide.Result{Outcome: "not_held"}
	checks := []collect.Check{{Plan: ch, Result: want}}
	set := &ReplaySet{Facts: strictjson.Object{"recording_version": "1", "binary_digest": "recorded"}, Outcomes: map[string]strictjson.Object{"check": {"outcome": "not_held"}}, Served: func() []decide.ReplayInvocation {
		return []decide.ReplayInvocation{{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "broken", Masked: true, Broken: true}}}}
	}}
	if err := replayMaskControls(checks, plan.Plan{}, set, snapshot{Binary: Executable{Digest: "changed"}}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(checks[0].Result, want) {
		t.Fatalf("key leak changed: %+v", checks[0].Result)
	}
}

func TestReplayGuardVersionTwoBrokenFlag(t *testing.T) {
	key := plan.ProbeKey("byte_bound", nil, nil, 1)
	ch := plan.Check{ID: "check", Mode: plan.ReplayMode, Keys: []plan.Object{key}}
	want := decide.Result{Outcome: "held"}
	checks := []collect.Check{{Plan: ch, Result: want}}
	set := &ReplaySet{Facts: strictjson.Object{"recording_version": "2"}, Served: func() []decide.ReplayInvocation {
		return []decide.ReplayInvocation{{Key: observe.Key(key), Exchanges: []decide.ReplayExchange{{Name: "broken", Masked: true, Broken: true}}}}
	}}
	if err := replayMaskControls(checks, plan.Plan{}, set, snapshot{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(checks[0].Result, want) {
		t.Fatalf("version two guarded: %+v", checks[0].Result)
	}
}
