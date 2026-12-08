package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestU16StoreSourceHome(t *testing.T) {
	source := newHomeSource(plan.Plan{}, nil, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := source.close(); err != nil {
			t.Error(err)
		}
	}()
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{}}, Preimage: plan.Object{"family": "sync", "probe": "run"}}
	sync, err := source.prepare(ch, observe.Key(plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	ch.Preimage = plan.Object{"family": "source_label", "probe": "store", "invocation": plan.Object{"words": plan.Array{"read"}}}
	store, err := source.prepare(ch, observe.Key(plan.ProbeKey("source_label", "store", plan.Array{"read"}, 1)), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if store.HomePath != sync.HomePath || store.HomeKind != "runbook" {
		t.Fatalf("store does not use sync home: %+v %+v", sync, store)
	}
}

func TestU16StoreSourceStimulus(t *testing.T) {
	stub := &liveStub{t: t}
	source := &liveSource{source: stub}
	for _, needs := range []bool{false, true} {
		_, err := source.Observe(observe.Key(plan.ProbeKey("source_label", "store", plan.Array{"read"}, 1)), observe.Spec{HomePath: t.TempDir(), NeedsCredential: needs})
		if err != nil {
			t.Fatal(err)
		}
		in := stub.inputs[len(stub.inputs)-1]
		want := "none"
		if needs {
			want = "canary"
		}
		if in.Stimulus != "closed_port" || in.Credentials != want {
			t.Fatalf("input %+v", in)
		}
	}
}

func TestU16SourceSequence(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			params := plan.Object{"command": plan.Array{"sync"}, "requests": "not_pinned"}
			sub := plan.Object{"runbooks": plan.Array{}, "commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"second"}}, plan.Object{"words": plan.Array{"first"}}}, "live": plan.Object{"sync": params, "commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"second"}, "needs_credential": true}, plan.Object{"words": plan.Array{"first"}, "needs_credential": true}}}}
			checks := []plan.Check{{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "expected": nil, "earlier": plan.Array{}}}}
			for _, probe := range []string{"remote", "run", "store", "store"} {
				words := plan.Array{"second"}
				family := "source_label"
				if probe == "run" {
					family = "sync"
					words = plan.Array{"sync"}
				}
				if len(checks) == 4 {
					words = plan.Array{"first"}
				}
				pre := plan.Object{"family": family, "probe": probe, "expected": nil, "earlier": plan.Array{}, "invocation": plan.Object{"words": words}, "parameters": plan.Object{"pointer": "/source", "remote": "remote", "store": "store"}}
				if family == "sync" {
					pre["parameters"] = params
				}
				checks = append(checks, plan.Check{ID: family + probe + homeText(words[0]), Mode: mode, Subject: sub, Preimage: pre, Keys: []plan.Object{plan.ProbeKey(family, probe, words, 1)}})
			}
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				label := "remote"
				if k["probe"] == "store" {
					label = "store"
				}
				r.Stdout = []byte(`{"source":"` + label + `"}`)
				r.StdoutSeen = int64(len(r.Stdout))
				return r
			}}
			got, err := CollectLive(plan.Plan{Checks: checks}, stub, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 5 || len(stub.keys) != 5 {
				t.Fatalf("checks %d runs %d", len(got), len(stub.keys))
			}
			for _, ch := range got[1:] {
				if ch.Result.Outcome != "held" {
					t.Fatalf("%s %+v", ch.Plan.ID, ch.Result)
				}
			}
			if stub.homes[1] == stub.homes[2] || stub.homes[2] != stub.homes[3] || stub.homes[3] != stub.homes[4] {
				t.Fatal("source homes differ")
			}
			if stub.inputs[1].Stimulus != "" || stub.inputs[1].Credentials != "supplied" || stub.inputs[3].Stimulus != "closed_port" || stub.inputs[3].Credentials != "canary" {
				t.Fatalf("inputs %v", stub.inputs)
			}
			if stub.keys[2]["words"] == nil || stub.keys[3]["words"] == nil {
				t.Fatal("source command missing")
			}
		})
	}
}
