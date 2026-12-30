package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestLiveApprovalSteeringCap(t *testing.T) {
	for _, kind := range []string{"digest", "interactive"} {
		for _, scope := range []string{"conformance", "mixed", "steering"} {
			for _, cap := range []string{"5.78", ""} {
				if kind == "digest" && scope != "conformance" && cap == "" {
					continue
				}
				name := kind + "_" + scope + "_decimal"
				if cap == "" {
					name = kind + "_" + scope + "_null"
				}
				t.Run(name, func(t *testing.T) {
					o, d, result := frontFixture(t)
					if scope != "conformance" {
						original, err := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
						if err != nil {
							t.Fatal(err)
						}
						template, err := subject.Parse(mustReadSteeringPlan(t, "../../"+kitpath.Current+"/cases/case-718/subject.json"))
						if err != nil {
							t.Fatal(err)
						}
						original["subject_file_version"], original["steering"] = "1.2", template["steering"]
						subjectObject(original["live"])["mcp"] = subjectObject(template["live"])["mcp"]
						if err := os.WriteFile(o.SubjectFile, strictjson.Write(original), 0600); err != nil {
							t.Fatal(err)
						}
						o.Scope = []string{"steering"}
						if scope == "mixed" {
							o.Scope = []string{"conformance", "steering"}
						}
						o.Agent = "scripted"
						o.AgentScript = filepath.Join(t.TempDir(), "script.json")
						if err := os.WriteFile(o.AgentScript, mustReadSteeringPlan(t, "../../"+kitpath.Steering+"/cases/case-006/script.json"), 0600); err != nil {
							t.Fatal(err)
						}
					}
					o.SteeringCap = cap
					if kind == "digest" {
						_, o.Approve = frontPlan(t, o, d)
					} else {
						d.LiveConfirm = func() (bool, error) { return true, nil }
					}
					o.PlanOnly = false
					code, err := Run(o, d, io.Discard)
					assertFailure(t, code, err, 70, "QE16", "live source hook required")
					approval, ok := result.Live["approval"].(strictjson.Object)
					if !ok || approval["kind"] != kind || approval["plan_digest"] == nil || approval["nonce_sha256"] == nil {
						t.Fatalf("approval missing or wrong kind: %v", result.Live)
					}
					got, present := approval["steering_cap"]
					if scope == "conformance" {
						if present {
							t.Fatalf("approval steering_cap = %v; must be absent", got)
						}
					} else {
						var want any
						if cap != "" {
							want = "5.78"
						}
						if !present || got != want {
							t.Fatalf("approval steering_cap present=%t value=%v; want %v", present, got, want)
						}
					}
				})
			}
		}
	}
}
