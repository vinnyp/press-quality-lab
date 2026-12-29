package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"testing"
)

func u16aToolBook(t *testing.T) (File, File, File) {
	t.Helper()
	s := liveFixture(t)
	data, err := os.ReadFile("../../" + kitpath.Current + "/examples/subject-file-06.json")
	if err != nil {
		t.Fatal(err)
	}
	value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("example JSON")
	}
	live := obj(s["live"])
	live["mcp"] = obj(obj(value)["live"])["mcp"]
	tool := obj(arr(obj(live["mcp"])["tools"])[0])
	check := File{"dimension": "response-correctness", "predicate": "stdout_equals", "path": nil, "expected": File{"literal": "supplied"}, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
	step := File{"name": "read", "call": File{"tool": tool["name"], "arguments": tool["arguments"]}, "budget_seconds": strictjson.Number("7"), "checks": strictjson.Array{check}}
	live["runbooks"] = strictjson.Array{File{"name": "authored", "modes": strictjson.Array{"live", "replay"}, "steps": strictjson.Array{step}}}
	checkFixture(t, s, "")
	return s, step, check
}

func TestU16aToolDeclarations(t *testing.T) {
	for _, row := range []struct {
		name, rule string
		change     func(File, File, File)
	}{
		{"PlaceholderMCP", "", func(s, _, _ File) { obj(s["live"])["mcp"] = File{"placeholder": "Supply MCP."} }},
		{"CodeZero", "", func(_, _, c File) { c["exit_codes"] = strictjson.Array{strictjson.Number("0")} }},
		{"CodeOne", "", func(_, _, c File) { c["exit_codes"] = strictjson.Array{strictjson.Number("1")} }},
		{"ExpectedOne", "", func(_, _, c File) {
			c["predicate"] = "exit_code"
			c["expected"] = File{"literal": strictjson.Number("1")}
		}},
		{"ExpectedTwo", "QL16", func(_, _, c File) {
			c["predicate"] = "exit_code"
			c["expected"] = File{"literal": strictjson.Number("2")}
		}},
		{"CodeTwo", "QL16", func(_, _, c File) { c["exit_codes"] = strictjson.Array{strictjson.Number("2")} }},
	} {
		t.Run(row.name, func(t *testing.T) { s, st, c := u16aToolBook(t); row.change(s, st, c); checkFixture(t, s, row.rule) })
	}
}

func TestU16aRequestFields(t *testing.T) {
	for _, field := range []string{"Compares", "Truncation"} {
		t.Run(field, func(t *testing.T) {
			s, st, c := u16aToolBook(t)
			prior := File{}
			for k, v := range st {
				prior[k] = v
			}
			prior["name"] = "before"
			priorCheck := File{}
			for k, v := range c {
				priorCheck[k] = v
			}
			prior["checks"] = strictjson.Array{priorCheck}
			obj(arr(obj(s["live"])["runbooks"])[0])["steps"] = strictjson.Array{prior, st}
			c["dimension"] = "completeness-signaling"
			c["predicate"] = "request_equals"
			c["expected"] = File{"literal": File{"position": strictjson.Number("1"), "method": "GET", "path": "items", "query": strictjson.Array{}, "body": nil}}
			checkFixture(t, s, "")
			if field == "Compares" {
				c["compares"] = File{"steps": strictjson.Array{"before", "read"}}
			} else {
				c["expects_truncation"] = true
			}
			checkFixture(t, s, "QL46")
		})
	}
}

func TestU16aOfflineCaptures(t *testing.T) {
	for _, holder := range []string{"expected"} {
		t.Run(holder, func(t *testing.T) {
			s, st, c := u16aToolBook(t)
			delete(c, "expects_truncation")
			delete(c, "compares")
			delete(st, "call")
			st["words"] = strictjson.Array{"get", "a"}
			prior := File{}
			for k, v := range st {
				prior[k] = v
			}
			prior["name"] = "before"
			earlierCheck := File{}
			for k, v := range c {
				earlierCheck[k] = v
			}
			prior["checks"] = strictjson.Array{earlierCheck}
			comp := testComputation("/bin/echo")
			comp["captures"] = strictjson.Array{"before"}
			c[holder] = File{"computation": comp}
			s["runbooks"] = strictjson.Array{File{"name": "offline", "steps": strictjson.Array{prior, st}}}
			live := obj(s["live"])
			live["runbooks"] = strictjson.Array{}
			checkFixture(t, s, "")
			live["modes"] = strictjson.Array{File{"runbook": "offline", "modes": strictjson.Array{"live"}}}
			checkFixture(t, s, "QL16")
		})
	}
}
