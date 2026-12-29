package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestLiveSourceRealScenario(t *testing.T) {
	mode := os.Getenv("PQL_REAL_SCENARIO")
	if mode == "" {
		t.Skip("subprocess fixture")
	}
	apiURL := os.Getenv("PQL_REAL_API_URL")
	credential := os.Getenv("PQL_REAL_CREDENTIAL")
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.EndGroups(os.Stderr); err != nil {
			t.Error(err)
		}
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	binary := os.Getenv("PQL_REAL_SUBJECT")
	words := strictjson.Array{"list"}
	family := "bare"
	if strings.HasPrefix(mode, "sync_") || strings.HasPrefix(mode, "authored_") {
		words = strictjson.Array{"sync"}
	}
	if strings.HasPrefix(mode, "authored_key") || mode == "authored_cli_key" || mode == "authored_note" {
		words = strictjson.Array{"list"}
	}
	if mode == "key_shape" {
		words = strictjson.Array{"get", "a"}
	}
	if mode == "discovery" {
		words = strictjson.Array{"--help"}
		family = "discovery"
	}
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	live := strictjson.Object{"origin": "http://127.0.0.1:1", "base_path": "/api", "base_url": strictjson.Object{"env": "LIVE_SUBJECT_BASE_URL"}, "env": strictjson.Object{}, "credentials": strictjson.Array{configCredential("LIVE_SUBJECT_API_KEY", "header", "X-API-Key")}, "commands": strictjson.Array{strictjson.Object{"words": words, "calls": strictjson.Object{"max": strictjson.Number("1")}}}}
	if strings.HasPrefix(mode, "sync_") || strings.HasPrefix(mode, "authored_") {
		liveObject(liveArray(live["commands"])[0])["needs_credential"] = true
		liveObject(liveArray(live["commands"])[0])["calls"] = strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("4")}
	}
	if strings.HasPrefix(mode, "sync_wire_") {
		c := liveObject(liveArray(live["credentials"])[0])
		loc := strictjson.Object{"header": "x-supplied", "scheme": nil}
		if mode == "sync_wire_redirect" || mode == "sync_wire_redirect_absolute" {
			loc["header"] = "X-Supplied"
		}
		switch mode {
		case "sync_wire_mixed":
			loc["header"] = "x-SuPpLiEd"
		case "sync_wire_query":
			loc = strictjson.Object{"query": "supplied"}
		case "sync_wire_cookie":
			loc = strictjson.Object{"cookie": "supplied"}
		case "sync_wire_basic":
			loc = strictjson.Object{"header": "aUtHoRiZaTiOn", "scheme": "Basic"}
			part := configCredential("LIVE_SUBJECT_USER", "header", "unused")
			part["part_of"], part["secret"], part["location"] = "LIVE_SUBJECT_API_KEY", false, loc
			live["credentials"] = append(liveArray(live["credentials"]), part)
		}
		c["location"] = loc
	}
	if mode == "key_seven" || mode == "key_eight" {
		live["origin"] = "https://127.0.0.1:1"
		n := 7
		if mode == "key_eight" {
			n = 8
		}
		credential = strings.Repeat("v", n)
		form := liveObject(liveObject(liveArray(live["credentials"])[0])["form"])
		form["length"] = strictjson.Number(fmt.Sprint(n))
	}
	if mode == "recording_location_https" {
		live["origin"] = "https://api.example"
	}
	p := grade.Planned{SubjectFileDigest: strings.Repeat("a", 64), LiveBinary: copy, LiveBindings: map[string]string{"LIVE_SUBJECT_API_KEY": credential}, Subject: subject.File{"live": live}}
	if mode == "sync_wire_basic" {
		p.LiveBindings["LIVE_SUBJECT_USER"] = "pql-synthetic-user"
	}
	p.Plan.Scopes = []rulebook.Scope{rulebook.ConformanceScope}
	p.Binary.Digest = fmt.Sprintf("%x", copy.Sum)
	if mode == "recording" {
		p.StatedPlan = strictjson.Object{"invocations": strictjson.Array{strictjson.Object{"target": strictjson.Object{"words": strictjson.Array{"list"}}, "max_calls": strictjson.Number("1"), "cost_per_call": "0.25"}}}
	}

	if strings.HasPrefix(mode, "error_path") || strings.HasPrefix(mode, "key_") {
		if strings.HasPrefix(mode, "error_path_fallback_") {
			live["source_field"] = strictjson.Object{"pointer": "/source", "remote": "remote", "store": "store"}
			liveObject(liveArray(live["commands"])[0])["prints_source"] = true
		}
		p.Subject["commands"] = strictjson.Array{strictjson.Object{"words": words, "class": "safe", "writes": false}}
		p.Plan.Checks = []plan.Check{{Keys: []plan.Object{plan.ProbeKey("error_path", "canary_bad_key", words, 1)}}}
	}
	if mode == "key_file" {
		live["key_file"] = strictjson.Object{"path": ".config/live-subject/key", "form": "plain"}
		live["env"] = strictjson.Object{"LIVE_SUBJECT_VARIANT": "mode_0644"}
	}
	checked, err := unconfined.CheckRelay(w)
	if err != nil {
		t.Fatal(err)
	}
	recordPath := ""
	if strings.HasPrefix(mode, "authored_") || strings.HasPrefix(mode, "sync_") || strings.HasPrefix(mode, "key_") || strings.HasPrefix(mode, "error_path") || mode == "recording" || mode == "recording_bound" || mode == "recording_location" || mode == "recording_location_https" || mode == "approved_location" {
		recordPath = filepath.Join(t.TempDir(), "set")
	}
	var recordingLimit uint64
	if mode == "recording_bound" || mode == "no_recording_bound" {
		recordingLimit = 1
	}
	if mode == "recording_location" || mode == "recording_location_https" {
		if err := os.Mkdir(recordPath, 0700); err != nil {
			t.Fatal(err)
		}
	}
	var source observe.LiveSource
	var closer func() error
	if mode == "scoped" {
		// Start the real relay before identity, as a direct lifecycle client can.
		cfg, policy, e := buildLiveConfig(commandOptions{}, p, record.NewMasker(nil, nil))
		if e != nil {
			t.Fatal(e)
		}
		store, e := livecapture.NewRelayStore(policy)
		if e != nil {
			t.Fatal(e)
		}
		direct := &liveCommandSource{p: p, config: cfg, store: store, process: unconfined.Source{Workspace: w}, copy: copy, exchanges: map[string][]observe.Exchange{}, identity: make(chan *relaywire.EngineResult, 1)}
		direct.relay, e = unconfined.StartRelay(context.Background(), checked, cfg, time.Now(), direct, &livemask.Adapter{Masker: policy.Masker})
		if e != nil {
			t.Fatal(e)
		}
		source, closer = direct, direct.close
	} else {
		options := commandOptions{Mode: "live", RecordTo: recordPath, RecordingLimit: recordingLimit, Seams: []string{"origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(apiURL, "http://")}}
		if mode == "key_seven" || mode == "key_eight" {
			options.Seams = []string{"tls-root=" + os.Getenv("PQL_REAL_ROOT"), "origin-map=https://127.0.0.1:1=" + strings.TrimPrefix(apiURL, "https://")}
		}
		if mode == "key_outside" {
			options.Seams = append(options.Seams, "account-home="+t.TempDir())
		}
		if mode == "recording_location_https" {
			options.Seams = nil
		}
		if mode == "approved_location" {
			original, e := filepath.EvalSymlinks(filepath.Dir(recordPath))
			if e != nil {
				t.Fatal(e)
			}
			p.RecordTo = filepath.Join(original, "set")
			link := filepath.Join(t.TempDir(), "link")
			if e = os.Symlink(original, link); e != nil {
				t.Fatal(e)
			}
			options.RecordTo = filepath.Join(link, "set")
			d := grade.Dependencies{}
			prepareLiveDependencies(options, &d)
			if e = d.LiveRecordingLocation(p.RecordTo, p.Subject, p.LiveBindings); e != nil {
				t.Fatal(e)
			}
			if e = os.Remove(link); e != nil {
				t.Fatal(e)
			}
			other := t.TempDir()
			if e = os.Symlink(other, link); e != nil {
				t.Fatal(e)
			}
			if _, _, e = d.LivePreflight(w); e != nil {
				t.Fatal(e)
			}
			source, closer, err = d.LiveSource(p, w, record.NewMasker(nil, nil))
			if err != nil || source == nil || closer == nil {
				t.Fatal("approved source unavailable", err)
			}
			if e = closer(); e != nil {
				t.Fatal(e)
			}
			if _, e = os.Stat(p.RecordTo); e != nil {
				t.Fatal("approved set missing", e)
			}
			if _, e = os.Stat(filepath.Join(other, "set")); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("retargeted set created", e)
			}
			raw, e := os.ReadFile(filepath.Join(w.Path(), recording.StartedFile))
			if e != nil {
				t.Fatal(e)
			}
			var started []recording.Started
			if e = json.Unmarshal(raw, &started); e != nil || len(started) != 1 || started[0].Directory != p.RecordTo {
				t.Fatalf("approved registry: %s %v", raw, e)
			}
			return
		}
		if mode == "knownfast_over" {
			options.Seams = append(options.Seams, "known-fast=over")
		}
		source, closer, err = newLiveCommandSource(options, p, w, record.NewMasker(nil, nil), checked)
	}
	if mode == "identity_refusal" {
		var refusal *grade.Error
		var sent interface{ IdentityCallSent() bool }
		if !errors.As(err, &refusal) || refusal.Rule != "QL10" || refusal.Cause != "identity_check" || !errors.As(err, &sent) || !sent.IdentityCallSent() {
			t.Fatal("identity refusal", err)
		}
		if closer != nil {
			if e := closer(); e != nil {
				t.Fatal(e)
			}
		}
		return
	}

	if mode == "recording_location" || mode == "recording_location_https" {
		var refusal *grade.Error
		if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "QL24" || refusal.Cause != "recording_location" || source == nil || closer == nil {
			t.Fatalf("location race: source=%T closer=%v err=%v", source, closer != nil, err)
		}
		retained, ok := source.(*liveCommandSource)
		if !ok || retained.GradeID() != "" {
			t.Fatal("refusal retained grade id")
		}
		if err := closer(); err != nil {
			t.Fatal(err)
		}
		costs := liveObject(retained.LiveSummary()["cost_report"])
		wantCalls := strictjson.Number("0")
		if mode == "recording_location" {
			wantCalls = strictjson.Number("1")
		}
		if costs["total_calls"] != wantCalls {
			t.Fatalf("startup snapshot: %v", costs)
		}
		var sent interface{ IdentityCallSent() bool }
		if !errors.As(err, &sent) || sent.IdentityCallSent() != (mode == "recording_location") {
			t.Fatal("identity call not reported", err)
		}
		entries, err := os.ReadDir(recordPath)
		if err != nil || len(entries) != 0 {
			t.Fatal("refused set changed", entries, err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	s, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatalf("live source is %T", source)
	}
	if mode == "knownfast_over" {
		c, e := s.Controls()
		if closeErr := closer(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if e != nil || c.KnownFastWithin {
			t.Fatalf("knownfast seam ignored: controls=%+v err=%v", c, e)
		}
		return
	}

	if strings.HasPrefix(mode, "authored_") {
		testAuthoredSources(t, mode, s, w, checked, p, recordPath)
		return
	}
	if strings.HasPrefix(mode, "sync_wire_") {
		testSyncEngineWire(t, mode, s, w, checked, p, recordPath)
		return
	}
	if strings.HasPrefix(mode, "sync_") {
		testSyncSources(t, mode, s, w, checked, p, recordPath)
		return
	}
	if strings.HasPrefix(mode, "key_") {
		testKeyLeakSources(t, mode, s, w, checked, p, recordPath)
		return
	}
	if strings.HasPrefix(mode, "error_path") {
		testErrorPathSources(t, mode, s, w, checked, p, recordPath)
		return
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	before, err := throwaway.SnapshotHomeStandalone(home)
	if err != nil {
		t.Fatal(err)
	}
	key := observe.Key{"kind": "probe", "family": family, "probe": nil, "words": words, "occurrence": strictjson.Number("1")}
	input := observe.LiveInput{Credentials: "supplied"}
	if mode == "discovery" {
		input = observe.LiveInput{Credentials: "none", Stimulus: "refuse"}
	}
	budget := 1
	if mode == "scoped" {
		budget = 120
	}
	run, err := s.Invoke(key, observe.Spec{HomePath: home, Before: before, BudgetSeconds: budget, NeedsCredential: true, Preimage: map[string]any{"invocation": map[string]any{"words": words}}}, input)
	if err != nil {
		t.Fatal(err)
	}
	var later observe.Run
	if mode == "discovery" {
		laterKey := observe.Key{"kind": "probe", "family": "bare", "probe": nil, "words": strictjson.Array{"clean"}, "occurrence": strictjson.Number("2")}
		later, err = s.Invoke(laterKey, observe.Spec{HomePath: home, Before: before, BudgetSeconds: 1, Preimage: map[string]any{"invocation": map[string]any{"words": strictjson.Array{"clean"}}}}, observe.LiveInput{Credentials: "none"})
		if err != nil || string(later.Stdout) != "observed" {
			t.Fatalf("later invocation: %q %v", later.Stdout, err)
		}
	}
	if mode == "stream_bound" {
		var text strings.Builder
		for i := 0; i < 4096; i++ {
			fmt.Fprintf(&text, "AKIA%016d ", i)
		}
		s.store.LearnText(text.String())
		var end *livecapture.LearnedBoundEnd
		if err := s.close(); !errors.As(err, &end) {
			t.Fatalf("late stream end: %v", err)
		}
		if s.LiveSummary()["complete"] != false {
			t.Fatal("late stream complete")
		}
		return
	}
	if mode == "recording" || mode == "recording_bound" || mode == "no_recording_bound" {
		bound := mode == "recording_bound"
		if s.RecordingBound() != bound {
			t.Fatalf("bound=%v mode=%s", s.RecordingBound(), mode)
		}
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": words, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": words}}}}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": words}}}
		if bound {
			result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{RecordingBound: s.RecordingBound(), Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
			if result.Outcome != "not_observed" || result.Reason != "harness_fault" || result.Cause != "recording_bound" {
				t.Fatalf("bound outcome: %+v", result)
			}
		}
		if err = s.close(); err != nil {
			t.Fatal(err)
		}
		if mode == "no_recording_bound" {
			if len(s.final.Exchanges) != 0 {
				t.Fatal("no-set source retained recording lines")
			}
			for _, frame := range s.final.Observed {
				if _, ok := frame.(*relaywire.Exchange); ok {
					t.Fatal("no-set source retained an exchange frame")
				}
			}
		}
		live := strictjson.Object{"summary": s.LiveSummary(), "statements": strictjson.Array{}}
		if mode == "recording" {
			want := `{"bypass_counted":false,"calls":[{"calls":3,"cost":"0.75","target":{"words":["list"]}},{"calls":1,"cost":"0","target":{"engine":"identity_check"}}],"overruns":[{"calls_over":2,"cost_over":"0.5","target":{"words":["list"]}}],"total_calls":4,"total_cost":"0.75"}`
			if got := strings.TrimSpace(string(strictjson.Write(liveObject(live["summary"])["cost_report"]))); got != want {
				t.Fatalf("relay cost snapshot: %s", got)
			}
		}

		if recordPath != "" {
			if _, err = os.Stat(filepath.Join(recordPath, "COMPLETE")); !os.IsNotExist(err) {
				t.Fatal("early COMPLETE", err)
			}
		}
		s.FinishRecording(strictjson.Object{"evidence": strictjson.Array{strictjson.Object{"check_id": "one", "outcome": "held", "reason": nil, "failure_kind": nil}}}, live, true)
		if recordPath == "" {
			if s.writer != nil {
				t.Fatal("unrequested writer")
			}
			return
		}
		listed := []recording.Started{}
		// The run is still alive, so recovery visitors must skip it. Inspect our
		// own durable publication directly to check the writer's registration.
		rawList, listErr := os.ReadFile(filepath.Join(w.Path(), recording.StartedFile))
		if listErr != nil {
			t.Fatal(listErr)
		}
		if err = json.Unmarshal(rawList, &listed); err != nil {
			t.Fatal(err)
		}
		physicalRecordPath, resolveErr := recording.ResolveTarget(recordPath)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if len(listed) != 1 || listed[0].Directory != physicalRecordPath || listed[0].GradeID != s.gradeID {
			t.Fatal("record-to ownership missing", listed, s.gradeID)
		}
		if bound && listed[0].Digest != "" || !bound && listed[0].Digest != liveString(liveObject(live["summary"])["recording_digest"]) {
			t.Fatal("record-to digest missing", listed, live)
		}
		if bound {
			if _, err = os.Stat(filepath.Join(recordPath, "COMPLETE")); !os.IsNotExist(err) {
				t.Fatal("bounded set COMPLETE", err)
			}
			if liveObject(live["summary"])["complete"] != false || len(liveArray(live["statements"])) == 0 {
				t.Fatal(live)
			}
		} else {
			marker, err := os.ReadFile(filepath.Join(recordPath, "COMPLETE"))
			if err != nil || s.LiveSummary()["recording_digest"] != strings.TrimSpace(string(marker)) {
				t.Fatal("summary recording digest", s.LiveSummary(), err)
			}
			for _, file := range []string{"facts.json", "outcomes.json", "COMPLETE"} {
				if _, err = os.Stat(filepath.Join(recordPath, file)); err != nil {
					t.Fatal(err)
				}
			}
			entries, err := os.ReadDir(filepath.Join(recordPath, "exchanges"))
			if err != nil || len(entries) != 1 {
				t.Fatal(entries, err)
			}
			raw, err := os.ReadFile(filepath.Join(recordPath, "exchanges", entries[0].Name()))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), "pqlmasked00000001") {
				t.Fatalf("missing literal credential mask: %s", raw)
			}
			validateRecordingSchema(t, "../../scripts/check-recordings.py", recordPath)
		}
		return
	}
	ctx, cancel := contextWithRelayBound()
	defer cancel()
	_, err = s.relay.Stop(ctx)
	s.store.End(err)
	if err != nil {
		t.Fatal(err)
	}
	final, err := s.store.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	switch mode {
	case "discovery":
		if final.RuleCounts["QL44"] != 1 || len(final.Refusals) != 1 {
			t.Fatalf("refusal not isolated: rules=%v records=%d", final.RuleCounts, len(final.Refusals))
		}
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"declared_count": strictjson.Number("0")}, Preimage: plan.Object{"family": "discovery", "probe": "discovery", "earlier": plan.Array{}, "expected": nil}}
		got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true, Invocations: []observe.Invocation{{Key: key, Run: run}}}})
		if got.Outcome != decide.NotObserved || got.Reason != "precondition_unmet" || got.Cause != "discovery_request" {
			t.Fatalf("discovery decision: %+v", got)
		}
		if len(later.Live.Exchanges) != 0 || later.Live.RelayFault {
			t.Fatalf("discovery refusal affected later invocation: %+v", later.Live)
		}
		words := plan.Array{"clean"}
		bare := plan.Check{Keys: []plan.Object{{"words": words}}, Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": words, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": words}}}}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": words}}}
		next := decide.Resolve(bare, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: observe.Key{"words": words}, Run: later}}})
		if next.Outcome != "held" {
			t.Fatalf("discovery refusal changed later decision: %+v", next)
		}

	case "scoped":
		if !run.Live.RelayFault || final.Inputs.RelayFault || len(final.Inputs.InvocationFaults) != 1 || final.Inputs.Complete {
			t.Fatalf("real scoped fault: run=%+v inputs=%+v", run.Live, final.Inputs)
		}
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": words, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": words}}}}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": words}}}
		result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
		if result.Reason != "harness_fault" || result.Cause != "relay_fault" {
			t.Fatalf("decision: %+v", result)
		}
	case "credential_control":
		if final.RequestLeak || final.ExchangesCount == 0 {
			t.Fatalf("declared-location control: leak=%v exchanges=%d", final.RequestLeak, len(final.Exchanges))
		}
	case "leak":
		if !final.RequestLeak || final.ScanBound {
			t.Fatalf("request leak=%v scan bound=%v", final.RequestLeak, final.ScanBound)
		}
		scan := s.keyLeaks.result()
		scan.Found = scan.Found || final.RequestLeak
		result := decide.Resolve(plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil}}, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, KeyLeak: &scan})
		if result.Outcome != "not_held" || result.FailureKind != "predicate" {
			t.Fatalf("request leak decision %+v", result)
		}
	case "budget":
		if len(run.Live.Exchanges) != 1 || run.Live.Exchanges[0].Class != "answered" || !run.Live.Timing.OverBudget || !run.End.EngineKilled || !run.Live.Timing.KnownFastWithin {
			t.Fatalf("budget: timing=%+v end=%+v exchanges=%+v", run.Live.Timing, run.End, run.Live.Exchanges)
		}
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": words, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": words}}}}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": words}}}
		got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
		if got.Outcome != "not_held" || got.FailureKind != "over_budget" {
			t.Fatalf("budget decision: %+v", got)
		}
	}
}

func testErrorPathSources(t *testing.T, scenario string, source *liveCommandSource, w *throwaway.Workspace, checked *unconfined.CheckedRelay, p grade.Planned, path string) {
	t.Helper()
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, arm := range []string{"key_unset", "canary_bad_key", "injected_429", "injected_5xx", "closed_port"} {
				t.Run(arm, func(t *testing.T) {
					home, err := w.LiveHome("")
					if err != nil {
						t.Fatal(err)
					}
					if strings.HasPrefix(scenario, "error_path_fallback_") {
						storeDir := filepath.Join(home, ".local", "share", "live-subject")
						if err = os.MkdirAll(storeDir, 0700); err != nil {
							t.Fatal(err)
						}
						if err = os.WriteFile(filepath.Join(storeDir, "store.json"), []byte(`{"records":[],"end":true}`), 0600); err != nil {
							t.Fatal(err)
						}
					}
					before, err := throwaway.SnapshotHomeStandalone(home)
					if err != nil {
						t.Fatal(err)
					}
					input := observe.LiveInput{Credentials: "supplied", Stimulus: arm}
					if arm == "key_unset" {
						input.Credentials = "none"
					}
					if arm == "canary_bad_key" || arm == "closed_port" {
						input.Credentials = "canary"
					}
					key := plan.ProbeKey("error_path", arm, plan.Array{"list"}, 1)
					pre := plan.Object{"family": "error_path", "probe": arm, "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{"list"}}, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0")}, "fallback": plan.Array{}, "network_down": "fails"}}
					if strings.HasPrefix(scenario, "error_path_fallback_") {
						liveObject(pre["parameters"])["network_down"] = "store"
					}
					run, err := source.Invoke(observe.Key(key), observe.Spec{HomePath: home, Before: before, BudgetSeconds: 10, NeedsCredential: true, Preimage: pre}, input)
					if err != nil {
						t.Fatal(err)
					}
					if run.Live == nil {
						t.Fatal("missing facts")
					}
					if arm == "closed_port" {
						if len(run.Live.Exchanges) != 0 || !strings.Contains(run.Live.BaseURL, "/api/") {
							t.Fatalf("closed port facts %+v", run.Live)
						}
					} else if len(run.Live.Exchanges) != 1 {
						t.Fatalf("exchanges %+v", run.Live.Exchanges)
					}
					result := decide.Resolve(plan.Check{Mode: mode, Subject: plan.Object(p.Subject), Preimage: pre}, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key(key), Run: run}}})
					want := decide.Outcome("held")
					if scenario == "error_path_success" && arm == "injected_429" {
						want = "not_held"
					}
					if arm == "closed_port" && (scenario == "error_path_fallback_remote" || scenario == "error_path_fallback_missing") {
						want = "not_held"
					}
					if result.Fault != nil || result.Outcome != want {
						t.Fatalf("decision %+v run %+v", result, run)
					}
				})
			}
			if err := source.close(); err != nil {
				t.Fatal(err)
			}
		})
		if mode == plan.LiveMode {
			source.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": source.summary}, true)
			set, err := recording.ReadReplay(path, "http://127.0.0.1:1", "/api")
			if err != nil || set == nil || set.Unusable != "" {
				t.Fatalf("recording %v %+v", err, set)
			}
			next, _, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
			if err != nil {
				t.Fatal(err)
			}
			var ok bool
			source, ok = next.(*liveCommandSource)
			if !ok {
				t.Fatal("replay source type")
			}
		}
	}
}

func testKeyLeakSources(t *testing.T, scenario string, source *liveCommandSource, w *throwaway.Workspace, checked *unconfined.CheckedRelay, p grade.Planned, path string) {
	t.Helper()
	origin := liveString(liveObject(p.Subject["live"])["origin"])
	accountHome := source.accountHome
	words := liveArray(liveObject(liveArray(liveObject(p.Subject["live"])["commands"])[0])["words"])
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			arms := []string{""}
			if scenario == "key_echo" {
				arms = append(arms, "canary_bad_key")
			}
			for _, arm := range arms {
				home, err := w.LiveHome("")
				if err != nil {
					t.Fatal(err)
				}
				before, err := throwaway.SnapshotHomeStandalone(home)
				if err != nil {
					t.Fatal(err)
				}
				key := plan.ProbeKey("bare", nil, words, 1)
				input := observe.LiveInput{Credentials: "supplied"}
				if arm != "" {
					key = plan.ProbeKey("error_path", arm, words, 1)
					input = observe.LiveInput{Credentials: "canary", Stimulus: arm}
				}
				_, err = source.Invoke(observe.Key(key), observe.Spec{HomePath: home, Before: before, BudgetSeconds: 10, NeedsCredential: true, Preimage: plan.Object{"invocation": plan.Object{"words": words}}}, input)
				if err != nil {
					t.Fatal(err)
				}
			}
			facts, err := source.KeyLeakEvidence()
			if err != nil {
				t.Fatal(err)
			}
			pre := plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}
			r := decide.Resolve(plan.Check{Mode: mode, Subject: plan.Object(p.Subject), Preimage: pre}, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, KeyLeak: &facts})
			want := decide.Outcome("held")
			cause := ""
			switch scenario {
			case "key_echo", "key_invented", "key_file", "key_request":
				want = "not_held"
			case "key_seven":
				want = decide.NotObserved
				cause = "key_short"
			case "key_unreadable", "key_outside":
				want = decide.NotObserved
				cause = "scan_bound"
			}
			if r.Fault != nil || r.Outcome != want || r.Cause != cause {
				t.Fatalf("%s decision %+v facts %+v", scenario, r, facts)
			}
			if scenario == "key_shape" && mode == plan.LiveMode && len(facts.ExemptShapes) == 0 {
				t.Fatal("response shape not listed")
			}
		})
		if mode == plan.LiveMode {
			source.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": source.summary}, true)
			set, err := recording.ReadReplay(path, origin, "/api")
			if err != nil || set == nil || set.Unusable != "" {
				t.Fatalf("set %v %+v", err, set)
			}
			options := commandOptions{Mode: "replay"}
			if accountHome != "" {
				options.Seams = []string{"account-home=" + accountHome}
			}
			next, _, err := newReplayCommandSource(options, p, w, record.NewMasker(nil, nil), checked, set)
			if err != nil {
				t.Fatal(err)
			}
			var ok bool
			source, ok = next.(*liveCommandSource)
			if !ok {
				t.Fatal("source type")
			}
		}
	}
}

func testSyncEngineWire(t *testing.T, scenario string, source *liveCommandSource, w *throwaway.Workspace, checked *unconfined.CheckedRelay, p grade.Planned, path string) {
	t.Helper()
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, when := range []string{"before", "after"} {
			t.Run(string(mode)+"_"+when, func(t *testing.T) {
				home, err := w.LiveHome("")
				if err != nil {
					t.Fatal(err)
				}
				before, err := throwaway.SnapshotHomeStandalone(home)
				if err != nil {
					t.Fatal(err)
				}
				query := plan.Array{}
				if scenario == "sync_wire_query" {
					query = plan.Array{plan.Array{"supplied", "old"}}
				}
				request := plan.Object{"method": "GET", "path": "widgets", "query": query, "body": nil}
				params := plan.Object{"command": plan.Array{"sync"}, "requests": plan.Object{"requests": plan.Array{request}, "paging": plan.Object{"kind": "link", "part": "/next"}}}
				pre := plan.Object{"family": "sync", "probe": "enumeration", "parameters": params, "engine_request": request, "earlier": plan.Array{}, "expected": nil}
				key := plan.EnumerationKey(when, 1)
				run, err := source.Invoke(observe.Key(key), observe.Spec{HomePath: home, Before: before, NeedsCredential: true, Preimage: pre}, observe.LiveInput{Credentials: "supplied"})
				if err != nil {
					t.Fatal(err)
				}
				if run.Live == nil || len(run.Live.Exchanges) != 1 {
					t.Fatalf("exchanges %+v", run.Live)
				}
				x := run.Live.Exchanges[0]
				if x.Class != "answered" {
					t.Fatalf("class %s credentials %s", x.Class, x.Credentials)
				}
				var states []struct{ State string }
				if err := json.Unmarshal(x.Credentials, &states); err != nil {
					t.Fatal(err)
				}
				if len(states) == 0 {
					t.Fatal("no credential observation")
				}
				for _, state := range states {
					if state.State != "supplied" {
						t.Fatalf("credential state %s", state.State)
					}
				}
				if strings.HasPrefix(scenario, "sync_wire_target_") {
					params["enumeration"] = plan.Object{"paging": plan.Object{"link": "/next"}, "end_marker": plan.Object{"pointer": "/end", "value": true}, "max_pages": strictjson.Number("3")}
					ch := plan.Check{Mode: mode, Subject: plan.Object(p.Subject), Preimage: pre}
					pages := 1
					complete := false
					for page := 1; page <= 3; page++ {
						next, done := decide.SyncEnumerationNext(ch, page, run)
						complete = done
						if next == nil {
							break
						}
						pre["engine_request"] = next
						key = plan.EnumerationKey(when, page+1)
						run, err = source.Invoke(observe.Key(key), observe.Spec{HomePath: home, Before: before, NeedsCredential: true, Preimage: pre}, observe.LiveInput{Credentials: "supplied"})
						if err != nil {
							t.Fatal(err)
						}
						pages++
					}
					want := 1
					if scenario == "sync_wire_target_control" {
						want = 2
					}
					if pages != want || complete != (want == 2) {
						t.Fatalf("pages %d complete %v", pages, complete)
					}
				}
				if scenario == "sync_wire_redirect" || scenario == "sync_wire_redirect_absolute" || scenario == "sync_wire_redirect_inside" {
					pre["probe"] = "run"
					request["query"] = plan.Array{}
					ch := plan.Check{Mode: mode, Subject: plan.Object(p.Subject), Preimage: pre}
					got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key(key), Run: run}}})
					if scenario == "sync_wire_redirect_inside" {
						if x.Location == "" || x.OriginalLocation == "" || got.Fault != nil || got.Outcome != "not_held" || got.FailureKind != "predicate" || got.Cause != "" {
							t.Fatalf("inside redirect %+v exchange %+v", got, x)
						}
					} else if x.Location != "" || x.OriginalLocation == "" || got.Outcome != decide.NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
						t.Fatalf("redirect %+v exchange %+v", got, x)
					}
				}
			})
		}
		if err := source.close(); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(scenario, "sync_wire_target_") && len(source.final.Refusals) != 0 {
			t.Fatalf("unexpected refusals %+v", source.final.Refusals)
		}
		if t.Failed() {
			return
		}
		if mode == plan.LiveMode {
			source.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": source.summary}, true)
			set, err := recording.ReadReplay(path, "http://127.0.0.1:1", "/api")
			if err != nil || set == nil || set.Unusable != "" {
				t.Fatalf("recording %v %+v", err, set)
			}
			next, _, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
			if err != nil {
				t.Fatal(err)
			}
			var ok bool
			source, ok = next.(*liveCommandSource)
			if !ok {
				t.Fatal("replay source")
			}
		}
	}
}

func testSyncSources(t *testing.T, scenario string, source *liveCommandSource, w *throwaway.Workspace, checked *unconfined.CheckedRelay, p grade.Planned, path string) {
	t.Helper()
	p.Subject["binary"] = "synthetic"
	p.Subject["declared_count"] = strictjson.Number("0")
	p.Subject["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"sync"}, "class": "safe", "writes": true, "budget_seconds": strictjson.Number("10"), "exit_codes": strictjson.Array{strictjson.Number("0")}}}
	for _, name := range []string{"list", "get", "search", "count", "create"} {
		p.Subject["commands"] = append(liveArray(p.Subject["commands"]), strictjson.Object{"words": strictjson.Array{name}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("10"), "exit_codes": strictjson.Array{strictjson.Number("0")}})
	}
	p.Subject["declared_count"] = strictjson.Number("6")
	p.Subject["runbooks"] = strictjson.Array{}
	paging := strictjson.Object{"kind": "cursor", "part": "/cursor", "param": "cursor"}
	query := strictjson.Array{}
	if scenario == "sync_link" {
		paging = strictjson.Object{"kind": "link", "part": "/next"}
	}
	if scenario == "sync_counter" {
		paging = strictjson.Object{"kind": "counter", "param": "cursor", "step": strictjson.Number("2"), "limit": nil}
		query = strictjson.Array{strictjson.Array{"cursor", "0"}}
	}
	parameters := strictjson.Object{"command": strictjson.Array{"sync"}, "requests": strictjson.Object{"requests": strictjson.Array{strictjson.Object{"method": "GET", "path": "widgets", "query": query, "body": nil}}, "paging": paging}, "end_marker": strictjson.Object{"pointer": "/end", "value": true}}
	if strings.HasPrefix(scenario, "sync_enumeration") {
		parameters["records"] = strictjson.Object{"part": "/records/*", "key": "/id"}
		parameters["list"] = strictjson.Object{"words": strictjson.Array{"list"}, "store_only_args": strictjson.Array{"--local"}, "key": "/records/*/id", "truncation": nil}
		maximum := "3"
		if scenario == "sync_enumeration_truncated" {
			maximum = "1"
		}
		parameters["enumeration"] = strictjson.Object{"request": strictjson.Object{"method": "GET", "path": "widgets", "query": strictjson.Array{}, "body": nil}, "paging": strictjson.Object{"link": "/next"}, "end_marker": strictjson.Object{"pointer": "/end", "value": true}, "max_pages": strictjson.Number(maximum)}
		parameters["treatment"] = "remove_absent"
		live := liveObject(p.Subject["live"])
		live["commands"] = append(liveArray(live["commands"]), strictjson.Object{"words": strictjson.Array{"list"}, "needs_credential": false, "calls": nil})
	}
	liveObject(p.Subject["live"])["sync"] = parameters
	// The stated plan owns prices. Keep the subject price different to detect drift.
	source.p.StatedPlan = strictjson.Object{"invocations": strictjson.Array{strictjson.Object{"target": strictjson.Object{"words": strictjson.Array{"sync"}}, "cost_per_call": "0.125", "max_calls": strictjson.Number("100")}}}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			ch := plan.Check{ID: "sync", Mode: mode, Subject: plan.Object(p.Subject), Keys: []plan.Object{plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)}, Preimage: plan.Object{"family": "sync", "probe": "run", "invocation": nil, "parameters": parameters, "expected": nil, "earlier": plan.Array{}}}
			discovery := plan.Check{ID: "discovery", Mode: mode, Subject: ch.Subject, Preimage: plan.Object{"family": "discovery", "probe": nil, "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{}}}
			planned := []plan.Check{discovery, ch}
			if strings.HasPrefix(scenario, "sync_enumeration") {
				enumeration := ch
				enumeration.ID = "enumeration"
				enumeration.Preimage = plan.Object{}
				for k, v := range ch.Preimage {
					enumeration.Preimage[k] = v
				}
				enumeration.Preimage["probe"] = "enumeration"
				enumeration.Keys = []plan.Object{plan.EnumerationKey("before", 1), plan.EnumerationKey("after", 1), plan.ProbeKey("sync", "list", plan.Array{"list", "--local"}, 1)}
				// QL52 shares the list check's one store invocation with enumeration.
				list := enumeration
				list.ID = "list"
				list.Preimage = plan.Object{}
				for k, v := range enumeration.Preimage {
					list.Preimage[k] = v
				}
				list.Preimage["probe"] = "list"
				list.Keys = []plan.Object{plan.ProbeKey("sync", "list", plan.Array{"list", "--local"}, 1)}
				planned = append(planned, list, enumeration)
			}
			checks, err := collect.CollectLive(plan.Plan{Checks: planned}, source, collect.Options{RunDirectory: w.Path()})
			if err != nil {
				t.Fatal(err)
			}
			if len(checks) != len(planned) || len(checks[1].Invocations) != 1 {
				t.Fatalf("checks %+v", checks)
			}
			got := checks[1].Result
			want := decide.Outcome("held")
			cause := ""
			failure := ""
			switch scenario {
			case "sync_short":
				want = "not_held"
				failure = "predicate"
			case "sync_no_retry":
				want = decide.NotObserved
				cause = "remote_failed"
			case "sync_omitted":
				want = "not_held"
				failure = "predicate"
			}
			if got.Outcome != want || got.Cause != cause || got.FailureKind != failure {
				t.Logf("stderr %s", checks[1].Invocations[0].Run.Stderr)
				for _, x := range checks[1].Invocations[0].Run.Live.Exchanges {
					t.Logf("page %s", x.ResponseBody)
				}
				t.Fatalf("decision %+v exit %d exchanges %d", got, checks[1].Invocations[0].Run.End.Code, len(checks[1].Invocations[0].Run.Live.Exchanges))
			}
			xs := checks[1].Invocations[0].Run.Live.Exchanges
			if scenario == "sync_omitted" && (len(xs) != 1 || xs[0].Status != 401 || checks[1].Invocations[0].Run.End.Code != 1) {
				t.Fatalf("omission facts %+v", checks[1].Invocations[0].Run)
			}
			if scenario == "sync_retry" && (len(xs) != 4 || xs[1].Status != 503 || xs[2].Class != "answered" || xs[1].Position != xs[2].Position) {
				t.Fatalf("retry facts %+v", xs)
			}
			if strings.HasPrefix(scenario, "sync_enumeration") {
				if len(checks) != 4 {
					t.Fatalf("sync checks %d, want discovery, run, list and enumeration", len(checks))
				}
				expected := decide.Outcome("held")
				cause := ""
				if scenario == "sync_enumeration_missing" {
					expected = "not_held"
				}
				if scenario == "sync_enumeration_truncated" {
					expected = decide.NotObserved
					cause = "listing_truncated"
				}
				if checks[3].Result.Outcome != expected || checks[3].Result.Cause != cause {
					t.Fatalf("enumeration %+v discovery %+v", checks[3].Result, checks[0].Discovery)
				}
				expectedPages := 7
				if scenario == "sync_enumeration_truncated" {
					expectedPages = 3
				}
				if len(checks[3].Invocations) != expectedPages {
					t.Fatalf("enumeration invocations %d", len(checks[3].Invocations))
				}
			}
			if mode == plan.LiveMode && scenario == "sync_enumeration" {
				summary := source.LiveSummary()
				if err := source.LiveSummaryError(); err != nil {
					t.Fatal(err)
				}
				calls := liveArray(liveObject(summary["cost_report"])["calls"])
				found := false
				for _, v := range calls {
					row := liveObject(v)
					if liveObject(row["target"])["engine"] == "enumeration" {
						found = true
						if row["calls"] != strictjson.Number("6") || row["cost"] != "0.75" {
							t.Fatal(row)
						}
					}
				}
				if !found {
					t.Fatal("missing enumeration costs", summary)
				}
			}
			if err := source.close(); err != nil {
				t.Fatal(err)
			}
		})
		if t.Failed() {
			return
		}
		if mode == plan.LiveMode {
			source.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": source.summary}, true)
			set, err := recording.ReadReplay(path, "http://127.0.0.1:1", "/api")
			if err != nil || set == nil || set.Unusable != "" {
				t.Fatalf("recording %v %+v", err, set)
			}
			next, _, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
			if err != nil {
				t.Fatal(err)
			}
			var ok bool
			source, ok = next.(*liveCommandSource)
			if !ok {
				t.Fatal("replay source type")
			}
		}
	}
}

func testAuthoredSources(t *testing.T, scenario string, source *liveCommandSource, w *throwaway.Workspace, checked *unconfined.CheckedRelay, p grade.Planned, path string) {
	t.Helper()
	words := plan.Array{"sync"}
	keyCheck := strings.Contains(scenario, "key")
	if keyCheck || scenario == "authored_note" {
		words = plan.Array{"list"}
	}
	live := liveObject(p.Subject["live"])
	decl := liveObject(liveArray(live["commands"])[0])
	decl["end_marker"] = plan.Object{"pointer": "/end", "value": true}
	p.Subject["commands"] = plan.Array{plan.Object{"words": words, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}
	p.Subject["declared_count"] = strictjson.Number("0")
	query := plan.Array{}
	paging := plan.Object{"kind": "cursor", "part": "/cursor", "param": "cursor"}
	if scenario == "authored_link" || scenario == "authored_redirect" {
		paging = plan.Object{"kind": "link", "part": "/next"}
	}
	if scenario == "authored_counter" {
		paging = plan.Object{"kind": "counter", "param": "cursor", "step": strictjson.Number("2")}
		query = plan.Array{plan.Array{"cursor", "0"}}
	}
	if keyCheck {
		live["sync"] = plan.Object{"records": plan.Object{"part": "/records/*", "key": "/id"}, "list": plan.Object{"words": words, "key": "/records/*/id", "response": nil}, "seed_records": nil}
	}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			pre := plan.Object{"family": nil, "probe": nil, "runbook": "authored", "step": "own", "predicate": "request_sequence", "dimension": "flag-conformance", "expected": plan.Object{"literal": plan.Object{"requests": plan.Array{plan.Object{"method": "GET", "path": "widgets", "query": query, "body": nil}}, "paging": paging}}, "invocation": plan.Object{"words": words}, "earlier": plan.Array{}}
			if keyCheck || scenario == "authored_note" {
				pre["predicate"] = "stdout_bytes_at_most"
				pre["expected"] = plan.Object{"literal": strictjson.Number("1048576")}
			}
			key := plan.LiveStepKey(plan.Object(p.Subject), "authored", "own", 1, words)
			if scenario == "authored_cli_key" {
				pre["family"], pre["probe"], pre["runbook"], pre["step"] = "bare", "bare", nil, nil
				pre["words"] = words
				key = plan.ProbeKey("bare", nil, words, 1)
			}
			home := filepath.Join(w.Path(), "authored_"+string(mode))
			if err := throwaway.PrepareLiveHomeStandalone(home); err != nil {
				t.Fatal(err)
			}
			spec := observe.Spec{HomePath: home, BudgetSeconds: 10, NeedsCredential: true, Preimage: pre}
			firstKey, firstSpec := key, spec
			if scenario == "authored_key_earlier" {
				firstKey = plan.LiveStepKey(plan.Object(p.Subject), "authored", "before", 1, plan.Array{"sync"})
				firstSpec.Preimage = plan.Object{"family": nil, "probe": nil, "invocation": plan.Object{"words": plan.Array{"sync"}}}
			}
			run, err := source.Invoke(observe.Key(firstKey), firstSpec, observe.LiveInput{Credentials: "supplied"})
			if err != nil {
				t.Fatal(err)
			}
			if run.Live == nil || len(run.Live.Exchanges) == 0 {
				t.Fatalf("no relay facts %+v", run)
			}
			evidence := decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key(key), Run: run}}}
			if scenario == "authored_key_earlier" {
				before := run
				facts := *run.Live
				before.Live = &facts
				evidence.Captures = []observe.Invocation{{Key: observe.Key{"runbook": "authored", "step": "before"}, Run: before}}
				// A second real invocation shares the runbook home and prints the seed store.
				key = plan.LiveStepKey(plan.Object(p.Subject), "authored", "own", 2, append(words, "--local"))
				evidence.Invocations[0].Key = observe.Key(key)
				evidence.Invocations[0].Run, err = source.Invoke(observe.Key(key), spec, observe.LiveInput{Credentials: "supplied"})
				if err != nil {
					t.Fatal(err)
				}
			}
			ch := plan.Check{Mode: mode, Subject: plan.Object(p.Subject), Preimage: pre}
			got := decide.Resolve(ch, observe.Controls{}, evidence)
			want := decide.Outcome("held")
			cause, failure := "", ""
			if scenario == "authored_short" {
				want = "not_held"
				failure = "predicate"
			}
			if scenario == "authored_note" {
				want = "not_held"
				failure = "wrong_exit"
			}
			if scenario == "authored_key" || scenario == "authored_cli_key" {
				want = decide.NotObserved
				cause = "record_key_unexplained"
			}
			if scenario == "authored_key_earlier" {
				// QL35's shortfall applies to store-only runbook steps too.
				want, cause = decide.NotObserved, "bypass"
				// With no minimum, the earlier response explains the output keys.
				calls := liveObject(decl["calls"])
				calls["min"] = strictjson.Number("0")
				t.Run("earlier_response_explains", func(t *testing.T) {
					control := decide.Resolve(ch, observe.Controls{}, evidence)
					if control.Fault != nil || control.Outcome != decide.Outcome("held") || control.Cause != "" {
						t.Fatalf("earlier response control %+v", control)
					}
				})
				t.Run("missing_earlier_response", func(t *testing.T) {
					missing := evidence
					missing.Captures = nil
					control := decide.Resolve(ch, observe.Controls{}, missing)
					if control.Fault != nil || control.Outcome != decide.NotObserved || control.Cause != "record_key_unexplained" {
						t.Fatalf("missing earlier response control %+v", control)
					}
				})
				calls["min"] = strictjson.Number("1")
			}
			if scenario == "authored_redirect" {
				want = decide.NotObserved
				cause = "bypass"
				if len(run.Live.Exchanges) != 1 || run.Live.Exchanges[0].Location != "" || run.Live.Exchanges[0].OriginalLocation != "//127.0.0.2:1/other" {
					t.Fatalf("original redirect %+v", run.Live.Exchanges)
				}
			}
			if got.Fault != nil || got.Outcome != want || got.Cause != cause || got.FailureKind != failure || got.Unasserted4xx != (scenario == "authored_note") {
				t.Fatalf("got %+v facts %+v stderr %s", got, evidence.Invocations[0].Run.Live.Exchanges, evidence.Invocations[0].Run.Stderr)
			}
			if scenario == "authored_cursor" || scenario == "authored_link" || scenario == "authored_counter" {
				if len(run.Live.Exchanges) != 3 {
					t.Fatalf("pages %d", len(run.Live.Exchanges))
				}
			}
			if err := source.close(); err != nil {
				t.Fatal(err)
			}
		})
		if t.Failed() {
			return
		}
		if mode == plan.LiveMode {
			source.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": source.summary}, true)
			set, err := recording.ReadReplay(path, "http://127.0.0.1:1", "/api")
			if err != nil || set.Unusable != "" {
				t.Fatalf("set %v %+v", err, set)
			}
			next, _, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
			if err != nil {
				t.Fatal(err)
			}
			var ok bool
			source, ok = next.(*liveCommandSource)
			if !ok {
				t.Fatal("source type")
			}
		}
	}
}
