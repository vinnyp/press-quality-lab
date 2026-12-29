package grade

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QO8
func TestOfflineLeftOutReachesJudgeWithoutEvidence(t *testing.T) {
	o, d, saved := fixture(t)
	o.JSON = true
	raw := strings.Replace(localSubject, `"changes_remote":false`, `"changes_remote":true`, 1)
	if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	judges := 0
	d.Judge = func(input []byte) ([]byte, int) {
		judges++
		v, ok := strictjson.Read(input, strictjson.Bounds{Bytes: 16 << 20, Depth: 64}, nil)
		if !ok {
			t.Fatal("invalid judge input")
		}
		doc := subjectObject(v)
		leftOut := map[string]bool{}
		for _, value := range subjectArray(doc["required"]) {
			r := subjectObject(value)
			if r["not_run"] == "remote" {
				leftOut[stringValue(r["id"])] = true
			}
		}
		if len(leftOut) == 0 {
			t.Fatal("missing remote marks")
		}
		for _, value := range subjectArray(doc["evidence"]) {
			if leftOut[stringValue(subjectObject(value)["check_id"])] {
				t.Fatal("left-out evidence")
			}
		}
		return judge.Judge(input)
	}
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if err != nil || code != 4 || judges != 2 || saved.JudgeOutput == nil {
		t.Fatalf("code %d err %v judges %d output %s", code, err, judges, out.String())
	}
	output := subjectObject(saved.JudgeOutput)
	found := false
	for _, value := range subjectArray(output["checks"]) {
		c := subjectObject(value)
		if c["result"] == "not_run" {
			found = true
			if c["rule"] != "C0" || c["reason"] != "remote" {
				t.Fatal(c)
			}
		}
	}
	dimension := false
	for _, value := range subjectArray(output["dimensions"]) {
		d := subjectObject(value)
		if d["dimension"] == "execution" {
			dimension = d["state"] == "NOT-CHECKED" && d["rule"] == "D7a"
		}
	}
	if !dimension {
		t.Fatal("stored not-checked dimension missing", output)
	}

	if !found || output["rulebook_version"] != "1.1" {
		t.Fatal(output)
	}
}
