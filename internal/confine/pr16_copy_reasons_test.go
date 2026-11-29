package confine_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func changedCopyReasons(t *testing.T, p grade.Planned, executable string) map[string]string {
	t.Helper()
	object := func(v any) plan.Object {
		o, ok := v.(plan.Object)
		if !ok {
			t.Fatalf("subject object %T", v)
		}
		return o
	}
	array := func(v any) plan.Array {
		a, ok := v.(plan.Array)
		if !ok {
			t.Fatalf("subject array %T", v)
		}
		return a
	}
	type position struct{ book, step, index string }
	byPosition := map[position]string{}
	for _, v := range array(p.Subject["runbooks"]) {
		book := object(v)
		failed := false
		for _, v := range array(book["steps"]) {
			step := object(v)
			ownFailure := false
			for i, v := range array(step["checks"]) {
				check := object(v)
				own := executable == ""
				for _, holder := range []any{check["expected"], check["precondition"]} {
					if holder == nil {
						continue
					}
					comp, ok := object(holder)["computation"].(plan.Object)
					if !ok {
						continue
					}
					argv := array(comp["argv"])
					own = own || len(argv) > 0 && argv[0] == executable
				}
				reason := ""
				if own {
					reason = "harness_fault"
					ownFailure = true
				}
				if failed {
					reason = "earlier_step_failed"
				}
				byPosition[position{fmt.Sprint(book["name"]), fmt.Sprint(step["name"]), fmt.Sprint(i)}] = reason
			}
			failed = failed || ownFailure
		}
	}
	reasons := map[string]string{}
	for _, ch := range p.Plan.Checks {
		reason := ""
		if executable == "" {
			reason = "harness_fault"
		}
		if ch.Preimage["runbook"] != nil {
			key := position{fmt.Sprint(ch.Preimage["runbook"]), fmt.Sprint(ch.Preimage["step"]), fmt.Sprint(ch.Preimage["index"])}
			var ok bool
			reason, ok = byPosition[key]
			if !ok {
				t.Fatalf("check absent from subject: %v", key)
			}
		}
		reasons[ch.ID] = reason
	}
	return reasons
}

func TestPR16ChangedCopyReasons(t *testing.T) {
	// QH8, section 2: derive the first failure and every later check from the subject, never returned evidence.
	checks := plan.Array{plan.Object{"expected": plan.Object{"literal": 0}}, plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": plan.Array{"comp"}}}}}
	steps := plan.Array{}
	p := grade.Planned{}
	for _, name := range []string{"First", "Second", "Third"} {
		steps = append(steps, plan.Object{"name": name, "checks": checks})
		for i := range checks {
			p.Plan.Checks = append(p.Plan.Checks, plan.Check{ID: fmt.Sprint(name, i), Preimage: plan.Object{"runbook": "Book", "step": name, "index": strictjson.Number(fmt.Sprint(i))}})
		}
	}
	p.Subject = plan.Object{"runbooks": plan.Array{plan.Object{"name": "Book", "steps": steps}}}
	p.Plan.Checks = append(p.Plan.Checks, plan.Check{ID: "Outside", Preimage: plan.Object{}})
	for _, row := range []struct {
		name, executable string
		want             map[string]string
	}{
		{"Binary", "", map[string]string{"First0": "harness_fault", "First1": "harness_fault", "Second0": "earlier_step_failed", "Second1": "earlier_step_failed", "Third0": "earlier_step_failed", "Third1": "earlier_step_failed", "Outside": "harness_fault"}},
		{"Computation", "comp", map[string]string{"First0": "", "First1": "harness_fault", "Second0": "earlier_step_failed", "Second1": "earlier_step_failed", "Third0": "earlier_step_failed", "Third1": "earlier_step_failed", "Outside": ""}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := changedCopyReasons(t, p, row.executable)
			if !reflect.DeepEqual(got, row.want) {
				t.Fatalf("%v want %v", got, row.want)
			}
		})
	}
}
