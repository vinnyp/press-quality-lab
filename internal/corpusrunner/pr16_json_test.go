//go:build scripted || (darwin && macos_evidence)

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"io"
	"reflect"
	"testing"
)

func realJSONAgreement(r result) error {
	// U18: JSON stdout is exactly the stored judge output, including exit agreement.
	decoder := json.NewDecoder(bytes.NewReader(r.Stdout))
	decoder.UseNumber()
	var got any
	if err := decoder.Decode(&got); err != nil {
		return err
	}
	if !reflect.DeepEqual(got, r.Record["judge_output"]) {
		return fmt.Errorf("JSON grade differs from stored judge output")
	}
	var tail any
	if decoder.Decode(&tail) != io.EOF {
		return fmt.Errorf("trailing JSON output")
	}
	if fmt.Sprint(r.Exit) != fmt.Sprint(object(r.Record["judge_output"])["exit_code"]) || r.Record["judge_rejected"] != false {
		return fmt.Errorf("JSON grade exit or judge rejection differs")
	}
	return nil
}
func TestPR16RealJSONAgreement(t *testing.T) {
	// U18: planted stdout, exit, rejection and trailing-document defects fail.
	makeResult := func() result {
		return result{Stdout: []byte(`{"exit_code":0}`), Record: map[string]any{"judge_output": map[string]any{"exit_code": json.Number("0")}, "judge_rejected": false}}
	}
	if err := realJSONAgreement(makeResult()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Document", "Exit", "Rejected", "Trailing"} {
		t.Run(name, func(t *testing.T) {
			r := makeResult()
			switch name {
			case "Document":
				r.Stdout = []byte(`{"exit_code":1}`)
			case "Exit":
				r.Exit = 1
			case "Rejected":
				r.Record["judge_rejected"] = true
			case "Trailing":
				r.Stdout = append(r.Stdout, []byte(` {}`)...)
			}
			if err := realJSONAgreement(r); err == nil {
				t.Fatal("planted defect accepted")
			}
		})
	}
}

func realJSONCaseAgreement(c caseassembly.Case, want map[string]any, jsonRun, textRun result) error {
	if err := compareResult(c, want, jsonRun); err != nil {
		return err
	}
	if !reflect.DeepEqual(jsonRun.Record["judge_output"], textRun.Record["judge_output"]) {
		return errors.New("text and JSON judge outputs differ")
	}
	return nil
}
