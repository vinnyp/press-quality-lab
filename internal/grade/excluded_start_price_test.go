package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestExcludedToolServerStartPrice(t *testing.T) {
	doc := strictjson.Object{"invocations": strictjson.Array{strictjson.Object{"target": strictjson.Object{"tool": "excluded"}, "cost_per_call": "0", "max_calls": strictjson.Number("0")}}, "server_starts": strictjson.Object{"max_calls": strictjson.Number("1")}}
	got, err := CostReport(doc, "0", strictjson.Array{strictjson.Object{"name": "excluded", "must_not_run": "requires input", "cost_per_call": "9.125"}}, []CallCount{{Target: strictjson.Object{"engine": "server_start"}, Calls: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if got["total_cost"] != "27.375" {
		t.Fatal(got)
	}
	over := subjectObject(subjectArray(got["overruns"])[0])
	if over["cost_over"] != "18.25" {
		t.Fatal(over)
	}
}
