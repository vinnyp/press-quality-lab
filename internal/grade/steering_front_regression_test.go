//go:build scripted

package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestSteeringScriptRefusalReport(t *testing.T) {
	for _, kind := range []string{"missing", "malformed", "schema"} {
		t.Run(kind, func(t *testing.T) {
			o, d := steeringFaultFixture(t)
			d.SteeringSampling = func(raw []byte) (any, error) {
				script, err := scripted.ReadAgentScriptBytes(raw)
				if err != nil {
					return nil, err
				}
				v, _ := strictjson.Read(script.Sampling, strictjson.Bounds{Bytes: len(script.Sampling), Depth: 64, NumberChars: 128, ExponentDigits: 8}, nil)
				return v, nil
			}
			frontPlan(t, o, d)
			if kind == "missing" {
				o.AgentScript = filepath.Join(t.TempDir(), "missing.json")
			} else {
				raw := []byte(`{"script_version":"1.0"}`)
				if kind == "malformed" {
					raw = []byte(`{"script_version":`)
				}
				if err := os.WriteFile(o.AgentScript, raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var diagnostic bytes.Buffer
			d.Stderr = &diagnostic
			result := &Result{}
			d.Result = result
			var out bytes.Buffer
			code, err := Run(o, d, &out)
			assertFailure(t, code, err, 2, "LS37", "agent_script_unreadable")
			if !bytes.Contains(strictjson.Write(result.Report()), []byte(`"refusal":{"cause":"agent_script_unreadable","rule":"LS37"}`)) {
				t.Fatalf("missing script refusal: %s", strictjson.Write(result.Report()))
			}
			if result.Report()["standing"] != "not_determined" {
				t.Fatalf("refusal standing: %v", result.Report()["standing"])
			}
			if result.statedPlan != nil || out.Len() != 0 {
				t.Fatalf("refusal printed plan: %s", out.String())
			}
		})
	}
}

func TestSteeringPlanOnlyPromptLine(t *testing.T) {
	o, d := steeringFaultFixture(t)
	o.JSON = false
	d.Stderr = io.Discard
	d.SteeringSampling = func([]byte) (any, error) { return nil, nil }
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if err != nil || code != 6 {
		t.Fatal(code, err)
	}
	want := `{"check_id":"a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8","condition":null,"declared_count":16,"earlier":[],"name":"find-listing","pool":{"builds":[],"cap_refused":0,"counted":0,"ends":{},"errored":{},"held":0,"sequence":null,"trials":0,"versions":[]}}`
	parts := strings.SplitN(out.String(), "\n", 5)
	if len(parts) != 5 || parts[4] != want+"\n" {
		t.Fatalf("missing prompt line: %s", out.String())
	}
}

func TestSteeringAgentRefusalList(t *testing.T) {
	for _, cause := range []string{"model_unpriced", "agent_policy_managed", "agent_unavailable", "agent_script_unreadable", "unknown"} {
		want := cause != "unknown"
		if got := isLiveRefusal(&Error{Code: 2, Rule: "LS37", Cause: cause}); got != want {
			t.Errorf("%s: got %v want %v", cause, got, want)
		}
	}
	if isLiveRefusal(&Error{Code: 70, Rule: "LS37", Cause: "agent_script_unreadable"}) {
		t.Error("engine fault reported as refusal")
	}
}

func TestSteeringAgentBeforeCredentials(t *testing.T) {
	o, d := steeringFaultFixture(t)
	s, parseErr := subject.Parse(mustReadSteeringPlan(t, o.SubjectFile))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	template, parseErr := subject.Parse(mustReadSteeringPlan(t, "../../"+kitpath.Current+"/cases/case-718/subject.json"))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	var err error
	credentials := subjectArray(subjectObject(template["live"])["credentials"])
	subjectObject(s["live"])["credentials"] = credentials
	for _, v := range credentials {
		t.Setenv(stringValue(subjectObject(v)["env"]), "")
	}
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	d.SteeringSampling = func(raw []byte) (any, error) { _, err := scripted.ReadAgentScriptBytes(raw); return nil, err }
	frontPlan(t, o, d)
	o.PlanOnly = false
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL11", "key_missing")
	if err := os.WriteFile(o.AgentScript, []byte(`{"script_version":`), 0600); err != nil {
		t.Fatal(err)
	}
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "LS37", "agent_script_unreadable")
	subjectObject(s["steering"])["model"] = "unpriced-model"
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "LS37", "model_unpriced")
}
