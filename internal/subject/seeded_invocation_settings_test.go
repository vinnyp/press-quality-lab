package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// QS7: appended settings cannot turn a step's command into a longer command.
func TestInvocationSettingsCannotChangeCommand(t *testing.T) {
	s := version15Fixture(t)
	longer := File{}
	for k, v := range v13Read(s) {
		longer[k] = v
	}
	longer["words"] = strictjson.Array{"read", "purge", "all"}
	s["commands"] = append(arr(s["commands"]), longer)
	s["runbooks"] = strictjson.Array{File{"name": "offline", "steps": strictjson.Array{File{"name": "read", "words": strictjson.Array{"read", "purge"}, "budget_seconds": strictjson.Number("10"), "checks": strictjson.Array{File{"dimension": "response-correctness", "predicate": "stdout_equals", "path": nil, "expected": File{"literal": "synthetic"}, "precondition": nil, "exit_codes": nil}}}}}}
	checkFixture(t, s, "")
	s["offline"] = strictjson.Array{File{"applies_to": strictjson.Array{strictjson.Array{"read"}}, "args": strictjson.Array{"all"}, "env": File{}}}
	_, fault := Parse(strictjson.Write(s))
	if fault == nil || fault.Rule != "QS7" {
		t.Fatalf("command-changing settings accepted: %v; fault: %v", fault == nil, fault)
	}
}
