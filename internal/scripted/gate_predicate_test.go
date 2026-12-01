//go:build scripted

package scripted

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"path/filepath"
	"testing"
)

func TestScriptedUnsupportedHostGate(t *testing.T) {
	root := "../../" + kitpath.Collection10
	data := readFile(t, root+"/cases/case-004/subject.json")
	sub, fault := subject.Parse(data)
	if fault != nil {
		t.Fatal(fault)
	}
	files := map[string][]byte{}
	entries, err := os.ReadDir(root + "/subjects/known-good/computations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			files["computations/"+entry.Name()] = readFile(t, filepath.Join(root, "subjects/known-good/computations", entry.Name()))
		}
	}
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Checks) != 29 {
		t.Fatal(len(p.Checks))
	}
	for _, r := range []struct{ name, kind, arch, want string }{{"Architecture", "macos", "x86_64", "self_test_architecture"}, {"System", "other", "arm64", "not_macos"}} {
		t.Run(r.name, func(t *testing.T) {
			h := host11(t)
			obj(h["system"])["kind"] = r.kind
			obj(h["system"])["arch"] = r.arch
			s, err := Read11(strictjson.Write(h), readFile(t, kit+"/examples/behaviour-01.json"), nil)
			if err != nil {
				t.Fatal(err)
			}
			c, err := s.Controls()
			if err != nil {
				t.Fatal(err)
			}
			if c.GatePassed() || c.SelfTestPassed {
				t.Fatalf("unsupported host passed %+v", c)
			}
			cause := standing.GateCause(true, r.kind, &r.arch, c)
			if cause == nil || *cause != r.want {
				t.Fatalf("cause %v", cause)
			}
			checks, err := collect.Collect(p, s, collect.Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(checks) != 29 {
				t.Fatal(len(checks))
			}
			for _, ch := range checks {
				if ch.Result.Outcome != "not_observed" || ch.Result.Reason != "network_unverifiable" {
					t.Fatalf("%s %+v", ch.Plan.ID, ch.Result)
				}
			}
		})
	}
}
