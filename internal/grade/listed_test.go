package grade

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"reflect"
	"strings"
	"testing"
)

// QE1, QE23: assertions below cover the rules named in the proof ledger.
// QL60: report version 4 carries the listed snapshot or null before fixation.
func TestReportListedSnapshot(t *testing.T) {
	report := (Result{}).Report()
	if report["report_version"] != "4" || report["listed"] != nil {
		t.Fatal(report)
	}
	listed := strictjson.Object{"probes": nil, "refusals": nil, "rows": nil, "hints": nil, "exclusions": nil}
	report = (Result{Listed: listed}).Report()
	if !reflect.DeepEqual(report["listed"], listed) {
		t.Fatal(report)
	}
}

// QE10, QE18, QE25: assertions below cover the rules named in the proof ledger.
func TestListedPublishedOffline(t *testing.T) {
	o, d, saved := fixture(t)
	raw := strings.Replace(validSubject, `"offline":[]`, `"offline":[{"applies_to":[[]],"args":[],"env":{"PLANTED_ENV":"synthetic-environment-value"}}]`, 1)
	if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	var terminal bytes.Buffer
	d.Stderr = &terminal
	result := &Result{}
	d.Result = result
	code, err := Run(o, d, &terminal)
	if err != nil || code != 4 {
		t.Fatalf("%d %v", code, err)
	}
	report := result.Report()
	if saved.Listed == nil || report["listed"] == nil || !reflect.DeepEqual(saved.Document()["listed"], report["listed"]) {
		t.Fatal("listed snapshots differ")
	}
	probes := subjectObject(saved.Listed["probes"])
	if probes["safe_commands"] != strictjson.Number("1") || probes["store_backed"] != false || saved.Listed["refusals"] != nil || saved.Listed["hints"] != nil || saved.Listed["exclusions"] != nil {
		t.Fatal(saved.Listed)
	}
	judgeInput, ok := saved.JudgeInput.(strictjson.Object)
	if !ok {
		t.Fatal("judge input absent")
	}
	if _, found := judgeInput["listed"]; found {
		t.Fatal("display facts entered judge input")
	}
	outputs := [][]byte{strictjson.Write(saved.Document()), strictjson.Write(report), terminal.Bytes()}
	for i, output := range outputs {
		if want := []string{`"listed"`, `"listed"`, "argument probes: safe commands=1; store_backed=no"}[i]; !bytes.Contains(output, []byte(want)) {
			t.Fatalf("output %d lost listed facts", i)
		}
		if bytes.Contains(output, []byte("synthetic-environment-value")) {
			t.Fatalf("output %d leaked value", i)
		}
	}
	if !bytes.Contains(outputs[0], []byte("PLANTED_ENV")) || !bytes.Contains(outputs[2], []byte("PLANTED_ENV")) {
		t.Fatal("environment names absent")
	}
	validateListedDocuments(t, "schemas_record", strictjson.Array{listedSchemaDocument("record.schema.json", saved.Document()), listedSchemaDocument("json-report.schema.json", report)})
}
