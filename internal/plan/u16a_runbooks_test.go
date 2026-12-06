package plan

import "testing"

func u16aAuthoredCheck() Object {
	return Object{"dimension": "execution", "predicate": "exit_code", "path": nil, "expected": Object{"literal": number(0)}, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
}
func u16aAuthored(t *testing.T, p Plan) Check {
	t.Helper()
	for _, ch := range p.Checks {
		if ch.Preimage["runbook"] == "authored" {
			return ch
		}
	}
	t.Fatal("authored check missing")
	return Check{}
}
func TestU16aAuthoredPreimages(t *testing.T) {
	for _, kind := range []string{"CLI", "Tool", "Offline"} {
		t.Run(kind, func(t *testing.T) {
			in := liveFixture(t, "case-190")
			live := obj(in.Subject["live"])
			check := u16aAuthoredCheck()
			step := Object{"name": "read", "budget_seconds": number(7), "checks": Array{check}, "call": Object{"words": Array{"list", "--json"}}}
			book := Object{"name": "authored", "modes": Array{"live", "replay"}, "steps": Array{step}}
			live["runbooks"] = Array{book}
			if kind == "Tool" {
				example := liveJSON(t, "../subject/testdata/u16a-mcp.json")
				live["mcp"] = obj(example["live"])["mcp"]
				tool := obj(arr(obj(live["mcp"])["tools"])[0])
				tool["remote_effect"], tool["remote_safe"] = "writes", true
				tool["per_grade_arg"] = Object{"argument": "grade"}
				step["call"] = Object{"tool": tool["name"], "arguments": Object{"grade": "authored", "id": "a"}}
			} else if kind == "CLI" {
				c := obj(arr(live["commands"])[0])
				c["remote_effect"], c["remote_safe"] = "writes", true
				c["per_grade_arg"] = Object{"flag": "--grade"}
			} else {
				delete(book, "modes")
				delete(step, "call")
				step["words"] = Array{"list", "--json"}
				delete(check, "expects_truncation")
				delete(check, "compares")
				in.Subject["runbooks"] = Array{book}
				live["runbooks"] = Array{}
				live["modes"] = Array{Object{"runbook": "authored", "modes": Array{"live", "replay"}}}
			}
			first := u16aAuthored(t, mustLive(t, in))
			if first.Preimage["budget_seconds"] != number(7) {
				t.Fatal("step budget absent from id")
			}
			params := obj(first.Preimage["parameters"])
			if params["expects_truncation"] != false || params["compares"] != nil || len(arr(obj(first.Preimage["expected"])["reads"])) != 0 {
				t.Fatal("authored defaults", first.Preimage)
			}
			liveDiff(t, "reads", obj(first.Preimage["expected"])["reads"], Array{})
			if _, ok := params["compares"]; !ok {
				t.Fatal("compares missing")
			}
			inv := obj(first.Preimage["invocation"])
			if kind == "Tool" {
				liveDiff(t, "tool arguments", inv["arguments"], Object{"grade": "{PER_GRADE}", "id": "a"})
			}
			if kind == "CLI" {
				liveDiff(t, "words", inv["words"], Array{"list", "--json"})
				liveDiff(t, "args", inv["args"], Array{"--grade={PER_GRADE}"})
			}
			in.Mode = ReplayMode
			if second := u16aAuthored(t, mustLive(t, in)); first.ID != second.ID {
				t.Fatal("live replay ids differ")
			}
		})
	}
}
func TestU16aReplayOnlyPlacement(t *testing.T) {
	in := liveFixture(t, "case-190")
	obj(in.Subject["live"])["runbooks"] = Array{Object{"name": "authored", "modes": Array{"replay"}, "steps": Array{Object{"name": "read", "call": Object{"words": Array{"list"}}, "budget_seconds": number(7), "checks": Array{u16aAuthoredCheck()}}}}}
	for _, ch := range mustLive(t, in).Checks {
		if ch.Preimage["runbook"] == "authored" {
			t.Fatal("replay only check placed live")
		}
	}
	in.Mode = ReplayMode
	u16aAuthored(t, mustLive(t, in))
}
func TestU16aPlaceholderNotPriced(t *testing.T) {
	in := liveFixture(t, "case-190")
	live := obj(in.Subject["live"])
	live["runbooks"] = Array{Object{"name": "authored", "modes": Array{"live"}, "steps": Array{Object{"name": "read", "call": Object{"words": Array{"list"}}, "budget_seconds": number(7), "checks": Array{u16aAuthoredCheck()}}}}}
	control, _ := statedFixture(t, mustLive(t, in))
	calls := func(doc Object) int {
		for _, v := range arr(doc["invocations"]) {
			entry := obj(v)
			if same(obj(entry["target"])["words"], Array{"list"}) {
				return intValue(entry["invocations"])
			}
		}
		return -1
	}
	if calls(control) <= 0 {
		t.Fatal("control invocation not priced")
	}
	obj(arr(live["commands"])[0])["local_writes"] = Object{"placeholder": "Supply writes."}
	doc, _ := statedFixture(t, mustLive(t, in))
	if calls(doc) != 0 {
		t.Fatal("placeholder invocation priced")
	}
}
