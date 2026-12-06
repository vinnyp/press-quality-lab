package collect

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestDiscoveryUnsafeWriterHelp(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, ignores := range []bool{false, true} {
				name := "help"
				if ignores {
					name = "ignores_help"
				}
				t.Run(name, func(t *testing.T) {
					subject := plan.Object{"binary": "synthetic", "runbooks": plan.Array{}, "declared_count": strictjson.Number("1"), "commands": plan.Array{
						plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}},
						plan.Object{"words": plan.Array{"writer"}, "class": "destructive", "writes": true},
					}, "live": plan.Object{"commands": plan.Array{
						plan.Object{"words": plan.Array{}, "needs_credential": false},
						plan.Object{"words": plan.Array{"writer"}, "remote_effect": "writes", "remote_safe": false, "needs_credential": true},
					}}}
					pre := func(f string) plan.Object {
						return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}}}
					}
					discovery := plan.Check{ID: "discovery", Mode: mode, Subject: subject, Preimage: pre("discovery")}
					bare := plan.Check{ID: "bare", Mode: mode, Subject: subject, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}}
					source := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
						if k["family"] == "discovery" {
							if reflect.DeepEqual(k["words"], plan.Array{"--help"}) {
								r.Stdout = []byte("Commands:\n  writer  synthetic writer\n")
							}
							if ignores && reflect.DeepEqual(k["words"], plan.Array{"writer", "--help"}) {
								r.Live.Exchanges = []observe.Exchange{{Refusal: "QL44", Position: 1, Ordinal: 1}}
							}
							r.StdoutSeen = int64(len(r.Stdout))
						}
						return r
					}}
					got, err := CollectLive(plan.Plan{Checks: []plan.Check{discovery, bare}}, source, Options{RunDirectory: t.TempDir()})
					if err != nil {
						t.Fatal(err)
					}
					if len(source.keys) != 3 || !reflect.DeepEqual(source.keys[1]["words"], plan.Array{"writer", "--help"}) {
						t.Fatalf("help walk %v", source.keys)
					}
					want := decide.Result{Outcome: "held", Level: 8}
					if ignores {
						want = decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "discovery_request", Level: 8}
					}
					if got[0].Result != want || got[1].Result.Outcome != "held" {
						t.Fatalf("discovery %+v later %+v", got[0].Result, got[1].Result)
					}
				})
			}
		})
	}
}
