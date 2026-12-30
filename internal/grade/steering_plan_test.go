package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestSteeringCapApprovalBinding(t *testing.T) {
	o, d, _ := frontFixture(t)
	original, err := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
	if err != nil {
		t.Fatal(err)
	}
	template, err := subject.Parse(mustReadSteeringPlan(t, "../../"+kitpath.Current+"/cases/case-718/subject.json"))
	if err != nil {
		t.Fatal(err)
	}
	original["subject_file_version"] = "1.2"
	original["steering"] = template["steering"]
	subjectObject(original["live"])["mcp"] = subjectObject(template["live"])["mcp"]
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(original), 0600); err != nil {
		t.Fatal(err)
	}
	o.Scope = []string{"conformance", "steering"}
	o.Agent, o.SteeringCap = "scripted", "100"
	o.AgentScript = filepath.Join(t.TempDir(), "script.json")
	if err := os.WriteFile(o.AgentScript, mustReadSteeringPlan(t, "../../"+kitpath.Steering+"/cases/case-006/script.json"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, approval := frontPlan(t, o, d)
	if len(strings.Split(approval, ":")) != 4 {
		t.Fatal(approval)
	}
	if subjectObject(doc["steering"])["cap"] != "100" {
		t.Fatal(doc)
	}
	o.PlanOnly, o.Approve = false, approval
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, failure(70, "QL22", "real_home_unreadable") }
	code, runErr := Run(o, d, io.Discard)
	assertFailure(t, code, runErr, 70, "QL22", "real_home_unreadable")
	o.SteeringCap = "101"
	code, runErr = Run(o, d, io.Discard)
	assertFailure(t, code, runErr, 2, "QL27", "approval_mismatch")
	o.SteeringCap = ""
	code, runErr = Run(o, d, io.Discard)
	assertFailure(t, code, runErr, 2, "QL27", "steering_cap_missing")
	// A missing approval is tried before the no-cap condition (QL59).
	o.Approve = ""
	var shown bytes.Buffer
	d.Stderr = &shown
	code, runErr = Run(o, d, io.Discard)
	assertFailure(t, code, runErr, 2, "QL27", "approval_missing")
	if lines := strings.Split(strings.TrimSpace(shown.String()), "\n"); len(lines) != 3 || !strings.HasPrefix(lines[1], "Plan digest: ") || !strings.HasPrefix(lines[2], "Nonce: ") {
		t.Fatalf("no-approval no-cap grade must show its plan, digest and nonce on standard error: %q", shown.String())
	}
}

func mustReadSteeringPlan(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
