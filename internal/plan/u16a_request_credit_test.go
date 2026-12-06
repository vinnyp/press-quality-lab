package plan

import "testing"

func TestU16aRequestCredit(t *testing.T) {
	for _, row := range []struct {
		name, dimension string
		tool, want      bool
	}{
		{"CLIFlag", "flag-conformance", false, true},
		{"CLIOther", "execution", false, false},
		{"ToolFlag", "flag-conformance", true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := liveFixture(t, "case-184")
			live := obj(in.Subject["live"])
			call := Object{"words": Array{"list"}}
			if row.tool {
				call = Object{"tool": obj(arr(obj(live["mcp"])["tools"])[0])["name"], "arguments": Object{}}
			}
			check := reviewCheck(row.dimension)
			check["predicate"] = "request_equals"
			check["expected"] = Object{"literal": Object{"position": number(1), "method": "GET", "path": "items", "query": Array{}, "body": nil}}
			live["runbooks"] = Array{reviewBook("credit", reviewStep("read", call, check))}
			got := authoredCheck(t, mustLive(t, in), "read")
			if got.Required["crediting"] != row.want {
				t.Fatalf("credit %v want %v", got.Required["crediting"], row.want)
			}
		})
	}
}
