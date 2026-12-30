package grade

import (
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// emptyOffline is also the pre-collection refusal shape. Baseline selection
// supplies foreign_baseline here; refusals always retain null.
func emptyOffline() strictjson.Object {
	return strictjson.Object{"statements": strictjson.Array{}, "compared": strictjson.Array{}, "foreign_baseline": nil, "left_out": nil, "unstated": strictjson.Array{}, "unstated_calls": strictjson.Array{}}
}

func offlineUnstated(s subject.File, checks []collect.Check, masker *record.Masker) strictjson.Array {
	out := strictjson.Array{}
	var undeclared []strictjson.Array
	for _, ch := range checks {
		if ch.Discovery != nil {
			undeclared = append(undeclared, ch.Discovery.UndeclaredNames...)
		}
	}
	statements := record.DiscoveryStatements(s, undeclared)
	declared := len(record.DiscoveryStatements(s, nil))
	for i, st := range statements {
		where := "declared"
		if i >= declared {
			where = "help"
		}
		out = append(out, strictjson.Object{"command": maskedWords(st.Command, masker), "source": where})
	}
	return out
}

func maskedWords(words strictjson.Array, masker *record.Masker) strictjson.Array {
	out := strictjson.Array{}
	for _, w := range words {
		out = append(out, masker.Mask(stringValue(w)))
	}
	return out
}

// fillOffline copies judge decisions; it never decides whether a check counts.
func fillOffline(dst strictjson.Object, s subject.File, planned []plan.Check, checks []collect.Check, output strictjson.Object, masker *record.Masker) {
	left := strictjson.Object{"count": 0, "checks": strictjson.Array{}, "passed": strictjson.Array{}, "not_checked": strictjson.Array{}}
	for _, v := range subjectArray(output["dimensions"]) {
		d := subjectObject(v)
		switch d["state"] {
		case "GREEN", "XPASS":
			left["passed"] = append(subjectArray(left["passed"]), d["dimension"])
		case "NOT-CHECKED":
			left["not_checked"] = append(subjectArray(left["not_checked"]), d["dimension"])
		}
	}
	byID := map[string]plan.Check{}
	for _, ch := range planned {
		byID[ch.ID] = ch
	}
	// Collected checks carry discovery's refined call statements. Remote checks
	// have no collected entry and retain their fixed file-only plan.
	for _, ch := range checks {
		if ch.Plan.ID != "" {
			byID[ch.Plan.ID] = ch.Plan
		}
	}
	for _, v := range subjectArray(output["checks"]) {
		c := subjectObject(v)
		if c["result"] != "not_run" {
			continue
		}
		ch := byID[stringValue(c["id"])]
		commands := strictjson.Array{}
		// Reasons can repeat or follow invocation order; QE28 requires file order.
		for _, value := range subjectArray(s["commands"]) {
			command := subjectObject(value)
			for _, st := range ch.Remote.Reasons {
				if st.Statement == subject.Remote && strictjson.EqualJSON(command["words"], st.Command) {
					commands = append(commands, maskedWords(st.Command, masker))
					break
				}
			}
		}
		left["checks"] = append(subjectArray(left["checks"]), strictjson.Object{"id": c["id"], "dimension": ch.Required["dimension"], "runbook": maskedOptional(ch.Preimage["runbook"], masker), "step": maskedOptional(ch.Preimage["step"], masker), "commands": commands})
	}
	left["count"] = len(subjectArray(left["checks"]))
	dst["left_out"] = left
	dst["unstated"] = offlineUnstated(s, checks, masker)
	calls := strictjson.Array{}
	ordered := make([]plan.Check, 0, len(byID))
	for _, ch := range byID {
		ordered = append(ordered, ch)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	seen := map[string]bool{}
	for _, ch := range ordered {
		if !ch.Remote.Unstated {
			continue
		}
		for _, st := range ch.Remote.Reasons {
			if st.Statement != subject.Unstated || st.Step != 2 && st.Step != 6 {
				continue
			}
			var matched any
			if st.Step == 2 {
				matched = masker.Mask(st.Matched)
			}
			help := st.Help
			if help == "" {
				help = "not_asked"
			}
			if help != "read" && help != "not_asked" {
				help = "not_read"
			}
			row := strictjson.Object{"command": maskedWords(st.Command, masker), "matched": matched, "help": help}
			rawMatched := any(nil)
			if st.Step == 2 {
				rawMatched = st.Matched
			}
			key := string(strictjson.Write(strictjson.Object{"command": st.Command, "matched": rawMatched, "help": help}))
			if !seen[key] {
				calls = append(calls, row)
				seen[key] = true
			}
		}
	}
	dst["unstated_calls"] = calls
}

func maskedOptional(value any, masker *record.Masker) any {
	if value == nil {
		return nil
	}
	return masker.Mask(stringValue(value))
}
