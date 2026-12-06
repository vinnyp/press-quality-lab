package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestSyncInvocationCredentials(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, needed := range []bool{false, true} {
				name := "without"
				if needed {
					name = "with"
				}
				t.Run(name, func(t *testing.T) {
					subject := plan.Object{"live": plan.Object{"commands": plan.Array{
						plan.Object{"words": plan.Array{"sync"}, "needs_credential": !needed},
						plan.Object{"words": plan.Array{"store"}, "needs_credential": !needed},
						plan.Object{"words": plan.Array{"store", "list"}, "needs_credential": needed},
						plan.Object{"words": plan.Array{"search"}, "needs_credential": needed},
						plan.Object{"words": plan.Array{"count"}, "needs_credential": needed},
					}}}
					subject["commands"] = plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"store"}}, plan.Object{"words": plan.Array{"store", "list"}}, plan.Object{"words": plan.Array{"search"}}, plan.Object{"words": plan.Array{"count"}}}
					ch := plan.Check{ID: "sync", Mode: mode, Subject: subject, Preimage: plan.Object{"family": "sync", "invocation": nil}}
					source := newHomeSource(plan.Plan{Checks: []plan.Check{ch}}, &liveSource{source: &liveStub{t: t}}, Options{RunDirectory: t.TempDir()})
					defer func() {
						if err := source.close(); err != nil {
							t.Error(err)
						}
					}()
					for _, row := range []struct {
						probe string
						words plan.Array
						want  bool
					}{
						{"run", plan.Array{"sync", "--all"}, !needed},
						{"list", plan.Array{"store", "list", "--local"}, needed},
						{"search", plan.Array{"search", "--query=supplied"}, needed},
						{"nonsense", plan.Array{"search", "--query=unknown"}, needed},
						{"count", plan.Array{"count", "--local"}, needed},
					} {
						t.Run(row.probe, func(t *testing.T) {
							key := plan.ProbeKey("sync", row.probe, row.words, 1)
							spec, err := source.prepare(ch, key, observe.Spec{}, "")
							if err != nil {
								t.Fatal(err)
							}
							if spec.NeedsCredential != row.want {
								t.Fatalf("credential %v want %v", spec.NeedsCredential, row.want)
							}
							stub := &liveStub{t: t}
							if _, err := (&liveSource{source: stub}).Observe(key, spec); err != nil {
								t.Fatal(err)
							}
							want := "none"
							if row.want {
								want = "supplied"
							}
							if stub.inputs[0].Credentials != want {
								t.Fatalf("input %s want %s", stub.inputs[0].Credentials, want)
							}
						})
					}
				})
			}
		})
	}
}
