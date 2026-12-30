package record

import (
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

type listedBlockedSource struct{ t *testing.T }

func (s listedBlockedSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s listedBlockedSource) Observe(observe.Key, observe.Spec) (observe.Run, error) {
	s.t.Fatal("a check without a statement launched a run")
	return observe.Run{}, nil
}

func TestListedRefusalEarlyDecision(t *testing.T) {
	for _, row := range []struct {
		name string
		seed []plan.Entry
		want bool
	}{
		{"content", []plan.Entry{{Path: "data", Data: []byte("seed")}}, true},
		{"digest", []plan.Entry{{Path: "data", Digest: "6b86b273ff34fce19d6b804eff5a3f5747ada4eaa22f1d49c01e52ddb7875b4b"}}, true},
		{"empty", []plan.Entry{{Path: "data"}}, false},
		{"empty_digest", []plan.Entry{{Path: "data", Digest: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}}, false},
		{"excluded", []plan.Entry{{Path: ".pql-tmp/data", Data: []byte("seed")}, {Path: "data-shm", Data: []byte("seed")}}, false},
		{"directory", []plan.Entry{{Path: "data", Directory: true}}, false},
		{"null", nil, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			sub := Object{"runbooks": Array{}, "store": "data", "bookkeeping": Array{"log"}, "commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "refusal": Object{"args": Array{}, "env": Object{}}}}}
			p := plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{
				{ID: "z", Subject: sub, Seed: row.seed, Keys: []plan.Object{plan.RefusalKey(Array{"erase"}, Array{"erase"}, "refusal", Object{})}, Preimage: Object{"probe": "refusal", "words": Array{"erase"}}},
				{ID: "a", Subject: sub, Seed: row.seed, Keys: []plan.Object{plan.RefusalKey(Array{"erase"}, Array{"erase"}, "refusal", Object{})}, Preimage: Object{"probe": "refusal", "words": Array{"erase"}}},
			}}
			// QO8: a command without a statement decides the check before any call.
			plan.MarkOfflineCalls(&p)
			checks, err := collect.Collect(p, listedBlockedSource{t}, collect.Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			results := map[string]Resolution{}
			for _, ch := range checks {
				if ch.Result.Reason != "input_missing" || ch.Result.Cause != "remote_effect_unstated" || len(ch.Invocations) != 0 {
					t.Fatal(ch)
				}
				results[ch.Plan.ID] = Resolution{Result: ch.Result}
			}
			got := array(object(Listed(p, plan.OfflineMode, sub, results, nil)["refusals"])["checks"])
			if len(got) != 2 || object(got[0])["check_id"] != "a" || object(got[1])["check_id"] != "z" {
				t.Fatalf("check order: %v", got)
			}
			for _, v := range got {
				ch := object(v)
				if ch["seed_has_content"] != row.want || ch["store_bytes_changed"] != nil || ch["confirmed_killed"] != nil || ch["confirmed_removed_file"] != nil || ch["read_back_differed"] != nil {
					t.Fatal(ch)
				}
			}
			// A partial grade has read every seed even before this check is decided.
			partial := map[string]Resolution{checks[0].Plan.ID: results[checks[0].Plan.ID]}
			for _, value := range array(object(Listed(p, plan.OfflineMode, sub, partial, nil)["refusals"])["checks"]) {
				if object(value)["seed_has_content"] != row.want {
					t.Fatalf("partial grade: %v", value)
				}
			}
			pending := object(array(object(Listed(p, plan.OfflineMode, sub, nil, nil)["refusals"])["checks"])[0])
			if pending["seed_has_content"] != nil {
				t.Fatal(pending)
			}
			if p.Checks[0].ID != "z" {
				t.Fatal("listing changed execution order")
			}
		})
	}
}

// QE25: row counts follow check ids while execution retains its order.
func TestListedRowDecisionOrder(t *testing.T) {
	for _, mode := range []plan.Mode{plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			location := Object{"format": "json", "pointer": ""}
			sub := Object{"commands": Array{Object{"words": Array{"read"}, "rows": Object{"offline": location, "live": location}}}, "live": Object{"commands": Array{Object{"words": Array{"read"}}}, "mcp": "none"}}
			p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}}
			results := map[string]Resolution{}
			for _, id := range []string{"z", "a"} {
				family := "exit_codes"
				if id == "z" {
					family = "byte_bound"
					if mode.IsLive() {
						family = "determinism"
					}
				}
				ch := plan.Check{ID: id, Mode: mode, Subject: sub, Keys: []plan.Object{{"words": Array{"read"}}}, Rows: &plan.RowPolicy{Location: subject.RowLocation{Format: "json"}}, Preimage: Object{"probe": family, "expected": nil, "earlier": Array{}, "words": Array{"read"}, "parameters": Object{"bound": strictjson.Number("65536"), "exit_codes": Array{strictjson.Number("0")}}}}
				if mode.IsLive() {
					ch.Preimage["family"] = family
					ch.Preimage["probe"] = nil
					ch.Preimage["invocation"] = Object{"words": Array{"read"}}
				}
				raws := []string{`[1,2]`}
				if family == "determinism" {
					raws = append(raws, `[1]`)
				}
				facts := decide.Evidence{Discovery: &decide.Discovery{}}
				for _, raw := range raws {
					run := observe.Run{Stdout: []byte(raw), StdoutSeen: int64(len(raw)), Markers: observe.Markers{Confinement: true}}
					if mode.IsLive() {
						run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Class: "answered", Status: 200, ResponseBody: []byte(`[1]`)}}}
					}
					facts.Invocations = append(facts.Invocations, observe.Invocation{Key: ch.Keys[0], Run: run})
				}
				controls := observe.Controls{ConfinementApplied: true, SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, PrivateCopyUnchanged: true}
				r := decide.Resolve(ch, controls, facts)
				wantOutcome := decide.Outcome("held")
				if family == "determinism" {
					wantOutcome = "not_held"
				}
				if r.Outcome != wantOutcome || r.Rows == nil || len(r.Rows.Runs) != len(raws) {
					t.Fatalf("%s decision: %+v", family, r)
				}
				p.Checks = append(p.Checks, ch)
				results[id] = Resolution{Result: r}
			}
			got := array(object(array(object(Listed(p, mode, sub, results, nil)["rows"])["locations"])[0])["counts"])
			want := Array{Object{"check_id": "a", "run": strictjson.Number("1"), "rows": strictjson.Number("2")}, Object{"check_id": "z", "run": strictjson.Number("1"), "rows": strictjson.Number("2")}}
			if mode.IsLive() {
				want = append(want, Object{"check_id": "z", "run": strictjson.Number("2"), "rows": strictjson.Number("1")})
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("counts: %s", strictBytes(got))
			}
			if p.Checks[0].ID != "z" {
				t.Fatal("listing changed execution order")
			}
		})
	}
}
