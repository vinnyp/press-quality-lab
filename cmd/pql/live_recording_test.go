package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestLiveRecordingLocation(t *testing.T) {
	for _, kind := range []string{"empty", "nonempty", "symlink", "git", "missing-parent", "control"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "set")
			s := subject.File{"live": strictjson.Object{"origin": "https://api.example", "credentials": strictjson.Array{}}}
			switch kind {
			case "empty", "nonempty":
				if err := os.Mkdir(target, 0700); err != nil {
					t.Fatal(err)
				}
				if kind == "nonempty" {
					if err := os.WriteFile(filepath.Join(target, "foreign"), []byte("foreign"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			case "symlink":
				if err := os.Symlink("absent", target); err != nil {
					t.Fatal(err)
				}
			case "git":
				if err := os.WriteFile(filepath.Join(root, ".git"), []byte("fixture"), 0600); err != nil {
					t.Fatal(err)
				}
			case "missing-parent":
				target = filepath.Join(root, "absent", "set")
			}
			d := grade.Dependencies{}
			prepareLiveDependencies(commandOptions{Mode: "live", RecordTo: target}, &d)
			err := d.LiveRecordingLocation(target, s, nil)
			if kind == "control" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var refusal *grade.Error
			if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "QL24" || refusal.Cause != "recording_location" {
				t.Fatalf("%v", err)
			}
			if kind == "git" {
				liveObject(s["live"])["origin"] = "http://127.0.0.1:1"
				if err = d.LiveRecordingLocation(target, s, nil); err != nil {
					t.Fatal("synthetic control", err)
				}
			}
		})
	}
}

func TestLiveRecordingPublication(t *testing.T) {
	for _, fault := range []string{"control", "scan", "write", "incomplete", "final-scan", "unusable"} {
		t.Run(fault, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "set")
			w, err := recording.Create(path, false, false)
			if err != nil {
				t.Fatal(err)
			}
			if err = w.Write("facts.json", []byte(`{"part":"facts"}`), recording.NoTraffic); err != nil {
				t.Fatal(err)
			}
			line := []byte(`{"part":"exchange","key":{"words":["list"],"occurrence":1},"body":"pqlmasked00000001"}` + "\n")
			refusalLine := []byte("{\"part\":\"refusal\",\"key\":null,\"rule\":\"QL29\",\"request\":null,\"status\":400,\"incomplete\":false}\n")
			scans := 0
			s := &liveCommandSource{writer: w, final: livecapture.RelayStoreResult{Exchanges: [][]byte{line}, Refusals: [][]byte{refusalLine}, Unusable: fault == "unusable", Scan: func() bool { scans++; return fault == "scan" || fault == "final-scan" && scans > 1 }}}
			if fault == "write" {
				if err := os.Mkdir(filepath.Join(path, "exchanges"), 0500); err != nil {
					t.Fatal(err)
				}
			}
			s.writeRecordingTraffic()
			if fault == "scan" {
				entries, e := os.ReadDir(filepath.Join(path, "exchanges"))
				if e != nil && !os.IsNotExist(e) || len(entries) != 0 {
					t.Fatalf("scan published exchanges: %v %v", entries, e)
				}
				if _, e = os.Lstat(filepath.Join(path, "refusals.jsonl")); !os.IsNotExist(e) {
					t.Fatalf("scan published refusals: %v", e)
				}
				if s.recordingError == nil || s.recordingError.Error() != "recording masking unconfirmed" {
					t.Fatalf("scan recording error: %v", s.recordingError)
				}
			}
			live := strictjson.Object{"summary": strictjson.Object{"complete": true}, "statements": strictjson.Array{}}
			input := strictjson.Object{"evidence": strictjson.Array{strictjson.Object{"check_id": "one", "outcome": "held", "reason": nil, "failure_kind": nil}}}
			if _, err := os.Stat(filepath.Join(path, "COMPLETE")); !os.IsNotExist(err) {
				t.Fatal("early COMPLETE", err)
			}
			s.FinishRecording(input, live, fault != "incomplete")
			marker, err := os.ReadFile(filepath.Join(path, "COMPLETE"))
			if fault == "control" {
				if scans != 2 {
					t.Fatalf("set scans = %d, want 2", scans)
				}
				if liveObject(live["summary"])["recording_digest"] != strings.TrimSpace(string(marker)) {
					t.Fatal("recording digest missing from summary", live)
				}
				if err != nil || len(marker) != 65 {
					t.Fatalf("marker %q %v", marker, err)
				}
				raw, err := os.ReadFile(filepath.Join(path, "outcomes.json"))
				if err != nil || string(raw) != "{\"outcomes\":[{\"check_id\":\"one\",\"failure_kind\":null,\"outcome\":\"held\",\"reason\":null}],\"part\":\"outcomes\"}\n" {
					t.Fatalf("outcomes %s %v", raw, err)
				}
				refusal, err := os.ReadFile(filepath.Join(path, "refusals.jsonl"))
				if err != nil || !bytes.Equal(refusal, refusalLine) {
					t.Fatal("missing or changed refusal", err)
				}
				entries, err := os.ReadDir(filepath.Join(path, "exchanges"))
				if err != nil || len(entries) != 1 {
					t.Fatal(entries, err)
				}
				if entries[0].Name() != fmt.Sprintf("%x.jsonl", sha256.Sum256([]byte(`{"occurrence":1,"words":["list"]}`))) {
					t.Fatal("noncanonical exchange filename", entries[0].Name())
				}
				raw, err = os.ReadFile(filepath.Join(path, "exchanges", entries[0].Name()))
				if err != nil || !bytes.Equal(raw, line) {
					t.Fatal("changed masked line", err)
				}
			} else if !os.IsNotExist(err) || liveObject(live["summary"])["complete"] != false || len(liveArray(live["statements"])) == 0 {
				t.Fatalf("fault published or unexplained: %s %v %v", marker, err, live)
			}
		})
	}
}

func TestLiveRecordingSizeBound(t *testing.T) {
	for _, recordingOn := range []bool{true, false} {
		m := livemask.New(nil, nil)
		store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m, SetLimit: 1, DisableSetBound: !recordingOn})
		if err != nil {
			t.Fatal(err)
		}
		if recordingOn {
			// The live source accounts facts.json when the set starts.
			store.AccountFile(0)
		}
		if err = store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)}); err != nil {
			t.Fatal(err)
		}
		s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
		if err = s.Observe(&relaywire.ExchangeOpen{Invocation: "one", Position: 1}); err != nil {
			t.Fatal(err)
		}
		f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: []byte(`{"status":200,"body":null}`), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
		if err = s.Observe(f); err != nil {
			t.Fatal(err)
		}
		if s.RecordingBound() != recordingOn {
			t.Fatalf("recording=%v bound=%v", recordingOn, s.RecordingBound())
		}
		final, err := store.Finalize()
		if err != nil {
			t.Fatal(err)
		}
		if final.Unusable != recordingOn {
			t.Fatal(final.Unusable)
		}
	}
}

func TestRecordToFlag(t *testing.T) {
	saved := runGrade
	t.Cleanup(func() { runGrade = saved })
	runGrade = func(o commandOptions) error {
		if o.RecordTo != "new-set" {
			t.Fatal(o.RecordTo)
		}
		return nil
	}
	var out, diag bytes.Buffer
	if code := run([]string{"grade", "absent", "--mode", "live", "--record-to", "new-set"}, strings.NewReader(""), &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
}

func TestLiveRecordingBoundDecision(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"list"}}}}}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{"list"}}}}
	for _, fault := range []bool{false, true} {
		e := decide.Evidence{RecordingBound: true, Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{RelayFault: fault, Timing: observe.LiveTiming{Budget: time.Second}}}}}}
		got := decide.Resolve(ch, observe.Controls{}, e)
		want := decide.Result{Outcome: "not_observed", Reason: "harness_fault", Cause: "recording_bound", Level: 7}
		if fault {
			want.Cause = "relay_fault"
		}
		if got != want {
			t.Fatalf("relay fault=%v: got %+v want %+v", fault, got, want)
		}
	}
}

func TestFinalizeFailureDoesNotWriteTraffic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "set")
	w, err := recording.Create(path, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := w.Write("facts.json", []byte("{}"), recording.NoTraffic); err != nil {
		t.Fatal(err)
	}
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	// An exchange without its opening frame is refused during finalization.
	if err := store.OpenInvocation("one", livecapture.RelayRefusalContext{Key: []byte(`{"words":[]}`)}); err != nil {
		t.Fatal(err)
	}
	f := &relaywire.Exchange{Invocation: "one", Position: 1, Class: "answered", Request: []byte(`{"method":"GET","target":"items","body":null}`), Response: []byte(`{"status":200,"body":null}`), Attribution: []byte(`{"closed":"completed"}`), Timing: []byte(`{"start":1,"end":2}`)}
	if err := store.Observe(f); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{writer: w, store: store}
	if err := s.finishStore(nil); err == nil {
		t.Fatal("finalize unexpectedly succeeded")
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 1 || entries[0].Name() != "facts.json" {
		t.Fatalf("failed finalize wrote traffic: %v %v", entries, err)
	}
}

func TestFinishStoreJoinsLearnedEnd(t *testing.T) {
	m := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: m})
	if err != nil {
		t.Fatal(err)
	}
	m.LimitLearned(1, 256<<10)
	m.AddValue("late-learned-value")
	s := &liveCommandSource{store: store}
	var bound *livecapture.LearnedBoundEnd
	if err := s.finishStore(nil); !errors.As(err, &bound) {
		t.Fatalf("late learned end lost: %v", err)
	}
}
