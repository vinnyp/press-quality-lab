package grade

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestOfflineSubjectVersionsAgree(t *testing.T) {
	var wantInput, wantActions any
	wantCode := 0
	for _, variant := range []string{"1.0", "1.1-filled", "1.1-create"} {
		t.Run(variant, func(t *testing.T) {
			o, d, saved := fixture(t)
			d.Collect = func(p plan.Plan, _ observe.Source) ([]collect.Check, error) {
				checks := []collect.Check{}
				for _, ch := range p.Checks {
					c := collect.Check{Plan: ch, Result: decide.Result{Outcome: decide.NotObserved, Reason: "placeholder_unfilled", Level: 2}}
					if ch.Preimage["probe"] == "discovery" {
						c.Discovery = &decide.Discovery{Ran: true, RequestBound: true, DepthBound: true}
					}
					checks = append(checks, c)
				}
				return checks, nil
			}
			s, refusal := subject.Parse([]byte(validSubject))
			if refusal != nil {
				t.Fatal(refusal)
			}
			// Retain an offline placeholder so QE12's next action has a location to compare.
			subjectObject(subjectArray(s["commands"])[0])["class"] = strictjson.Object{"placeholder": "Declare the command class."}
			switch variant {
			case "1.1-filled":
				data, err := os.ReadFile(filepath.Join("../..", kitpath.Active, "cases/case-190/subject.json"))
				if err != nil {
					t.Fatal(err)
				}
				filled, e := subject.Parse(data)
				if e != nil {
					t.Fatal(e)
				}
				s["subject_file_version"] = "1.1"
				s["live"] = filled["live"]
				subjectObject(s["live"])["commands"] = strictjson.Array{}
				subjectObject(s["live"])["sync"] = "none"
			case "1.1-create":
				s["subject_file_version"] = "1.1"
				s["live"] = subject.Create("bin/subject")["live"]
			}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			code, err := Run(o, d, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if saved.JudgeInput == nil || !bytes.Contains(strictjson.Write(saved.JudgeInput), []byte("/commands/0/class")) || !bytes.Contains(strictjson.Write(saved.NextActions), []byte("placeholder_unfilled")) {
				t.Fatalf("missing judge input or next action: %s", strictjson.Write(saved.NextActions))
			}
			if variant == "1.0" {
				wantInput, wantActions, wantCode = saved.JudgeInput, saved.NextActions, code
				return
			}
			if code != wantCode || !bytes.Equal(strictjson.Write(saved.JudgeInput), strictjson.Write(wantInput)) || !bytes.Equal(strictjson.Write(saved.NextActions), strictjson.Write(wantActions)) {
				t.Fatalf("offline output differs: code=%d want=%d\ninput=%s\nactions=%s", code, wantCode, strictjson.Write(saved.JudgeInput), strictjson.Write(saved.NextActions))
			}
		})
	}
}

func TestMalformedLiveFieldsExitTwo(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("../..", kitpath.Active, "examples/subject-file-06.json"))
	if err != nil {
		t.Fatal(err)
	}
	example, refusal := subject.Parse(data)
	if refusal != nil {
		t.Fatal(refusal)
	}
	for field := range subjectObject(example["live"]) {
		t.Run(field, func(t *testing.T) {
			o, d, _ := fixture(t)
			s, e := subject.Parse([]byte(validSubject))
			if e != nil {
				t.Fatal(e)
			}
			v, ok := strictjson.Read(strictjson.Write(example["live"]), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("fixture")
			}
			live := subjectObject(v)
			live["commands"] = strictjson.Array{}
			live["sync"] = "none"
			live["runbooks"] = strictjson.Array{}
			live["modes"] = strictjson.Array{}
			s["subject_file_version"], s["live"] = "1.1", live
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			if code, err := Run(o, d, io.Discard); err != nil || code != 4 {
				t.Fatalf("control: %d %v", code, err)
			}
			live[field] = strictjson.Array{strictjson.Object{}}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			if code, err := Run(o, d, io.Discard); code != 2 || err == nil {
				t.Fatalf("wrong type: %d %v", code, err)
			}
		})
	}
}
