//go:build scripted || (darwin && macos_evidence)

package corpusrunner

import "fmt"
import "reflect"
import "github.com/vinnyp/press-quality-lab/internal/caseassembly"

func compareResult(c caseassembly.Case, want map[string]any, r result) error {
	caseassembly.SubstituteOfflineRules(&c, r.RuleFacts)
	c, err := completeMachineFacts(c, r)
	if err != nil {
		return err
	}
	if err := compareSealedResult(c, want, r); err != nil {
		return err
	}
	if c.Input.Mode == "offline" && c.Kind == "judge-checked" {
		if !reflect.DeepEqual(r.Record["rules"], c.Expect["rules"]) {
			return fmt.Errorf("offline rules differ")
		}
		for _, field := range []string{"record_version", "spec_version"} {
			if r.Record[field] != "2.0" {
				return fmt.Errorf("offline format differs: %s", field)
			}
		}
		if _, ok := r.Record["standing"]; ok {
			return fmt.Errorf("offline record has standing")
		}
		for _, field := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
			if !reflect.DeepEqual(r.Record[field], object(c.Expect["offline_format"])[field]) {
				return fmt.Errorf("offline metadata differs: %s", field)
			}
		}
		if r.Baseline != nil {
			rules := object(c.Expect["rules"])
			expected := map[string]any{"judge": object(rules["judge"])["digest"], "conformance": object(rules["conformance"])["digest"], "approved": rules["approved"]}
			if !reflect.DeepEqual(r.Baseline["rules"], expected) {
				return fmt.Errorf("offline rules differ")
			}
			if _, ok := r.Baseline["standings"]; ok {
				return fmt.Errorf("offline baseline has standings")
			}
		}
	}
	return nil
}
