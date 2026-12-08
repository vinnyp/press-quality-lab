package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU16aExchangeCrediting(t *testing.T) {
	for _, row := range []struct {
		name, dimension      string
		reads, preReads      Array
		marker, pinned, want bool
	}{
		{"MarkerUnpagedResponse", "response-correctness", Array{"read"}, nil, true, true, false},
		{"LinksUnpagedResponse", "response-correctness", Array{"read"}, nil, false, true, false},
		{"MarkerPagedResponse", "response-correctness", Array{"read"}, nil, true, true, true},
		{"EqualsResponse", "response-correctness", Array{"read"}, nil, false, true, false},
		{"NeitherUnpagedResponse", "response-correctness", Array{"read"}, nil, false, true, true},
		{"OwnComplete", "completeness-signaling", Array{"read"}, nil, true, false, true},
		{"OtherComplete", "completeness-signaling", Array{"before"}, nil, true, false, false},
		{"PreconditionOtherComplete", "completeness-signaling", nil, Array{"before"}, true, false, false},
		{"PreconditionOwnResponse", "response-correctness", nil, Array{"read"}, false, true, true},
		{"PreconditionUnpinnedResponse", "response-correctness", nil, Array{"read"}, false, false, false},
		{"BothResponse", "response-correctness", Array{"read"}, Array{"before"}, false, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := liveFixture(t, "case-184")
			l := obj(in.Subject["live"])
			tool := obj(arr(obj(l["mcp"])["tools"])[0])
			if !row.marker {
				tool["end_marker"] = nil
			}
			tool["links"] = Array{}
			if row.name == "LinksUnpagedResponse" {
				tool["links"] = Array{"/next"}
			}
			comp := func(reads Array) Object {
				return Object{"computation": Object{"argv": Array{"/bin/echo"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": reads}}
			}
			c := reviewCheck(row.dimension)
			if row.reads != nil {
				c["expected"] = comp(row.reads)
			}
			if row.preReads != nil {
				c["precondition"] = comp(row.preReads)
			}
			step := reviewStep("read", Object{"tool": tool["name"], "arguments": Object{}}, c)
			if row.pinned {
				pin := reviewCheck("flag-conformance")
				pin["predicate"], pin["expected"] = "request_sequence", Object{"literal": Object{"requests": Array{Object{"method": "GET", "path": "items", "query": Array{}, "body": nil}}, "paging": nil}}
				if row.name == "MarkerPagedResponse" {
					obj(obj(pin["expected"])["literal"])["paging"] = Object{"kind": "cursor", "part": "/next", "param": "page", "step": nil, "limit": nil, "limit_arg": nil}
				}
				if row.name == "EqualsResponse" {
					pin["predicate"] = "request_equals"
					pin["expected"] = Object{"literal": Object{"position": number(1), "method": "GET", "path": "items", "query": Array{}, "body": nil}}
				}
				step["checks"] = append(arr(step["checks"]), pin)
			}
			l["runbooks"] = Array{reviewBook("credit", reviewStep("before", Object{"tool": tool["name"], "arguments": Object{}}, reviewCheck("execution")), step)}
			ch := authoredCheck(t, mustLive(t, in), "read")
			if ch.Required["crediting"] != row.want {
				t.Fatalf("credit=%v want=%v", ch.Required["crediting"], row.want)
			}
			if row.want && (ch.Behaviour != "response_handling" || ch.Qualifying != (len(row.reads) > 0)) {
				t.Fatalf("behaviour=%s qualifying=%v", ch.Behaviour, ch.Qualifying)
			}
			if !row.want && (ch.Behaviour != "mcp" || ch.Qualifying) {
				t.Fatalf("noncrediting behaviour=%s qualifying=%v", ch.Behaviour, ch.Qualifying)
			}
		})
	}
}

func TestU16aIdempotencyCredit(t *testing.T) {
	for _, row := range []struct {
		name                        string
		local, offline, reads, want bool
	}{
		{"LocalWriter", true, false, true, true},
		{"OfflineWriterOnly", false, true, true, false},
		{"NoResponseRead", true, true, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := liveFixture(t, "case-182")
			l := obj(in.Subject["live"])
			writer := obj(arr(l["commands"])[4])
			writer["remote_safe"], writer["local_writes"] = true, row.local
			obj(arr(in.Subject["commands"])[4])["writes"] = row.offline
			c := reviewCheck("idempotency")
			c["compares"] = Object{"steps": Array{"one", "two"}}
			reads := Array{}
			if row.reads {
				reads = Array{"one"}
			}
			c["expected"] = Object{"computation": Object{"argv": Array{"/bin/echo"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": reads}}
			l["runbooks"] = Array{reviewBook("repeat", reviewStep("one", Object{"words": Array{"create"}}, reviewCheck("execution")), reviewStep("two", Object{"words": Array{"create"}}, reviewCheck("execution")), reviewStep("reader", Object{"words": Array{"list"}}, c))}
			if got := authoredCheck(t, mustLive(t, in), "reader").Required["crediting"]; got != row.want {
				t.Fatalf("credit=%v want=%v", got, row.want)
			}
		})
	}
}

func TestU16aDeterminismCredit(t *testing.T) {
	for _, row := range []struct {
		name                      string
		tool, sameArguments, want bool
	}{
		{"CLIReadsDiffer", false, true, true},
		{"ToolReadsDiffer", true, true, true},
		{"ToolArgumentsDiffer", true, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := liveFixture(t, "case-184")
			l := obj(in.Subject["live"])
			tool := obj(arr(obj(l["mcp"])["tools"])[0])
			steps := []Object{}
			for i, name := range []string{"first", "second"} {
				c := reviewCheck("determinism")
				c["compares"] = Object{"steps": Array{"first", "second"}}
				c["expected"] = Object{"computation": Object{"argv": Array{"/bin/echo"}, "budget_seconds": number(1), "declared_files": Array{}, "captures": Array{}, "reads": Array{name}}}
				call := Object{"words": Array{"list"}}
				if row.tool {
					arg := "same"
					if !row.sameArguments && i == 1 {
						arg = "different"
					}
					call = Object{"tool": tool["name"], "arguments": Object{"value": arg}}
				}
				steps = append(steps, reviewStep(name, call, c))
			}
			l["runbooks"] = Array{reviewBook("repeat", steps...)}
			if got := authoredCheck(t, mustLive(t, in), "second").Required["crediting"]; got != row.want {
				t.Fatalf("credit=%v want=%v", got, row.want)
			}
		})
	}
}

func TestU16aToolIdempotencyIdentity(t *testing.T) {
	for _, row := range []struct {
		name                      string
		different, perGrade, want bool
	}{
		{"CanonicalArguments", false, false, true},
		{"DifferentArguments", true, false, false},
		{"ReplacedGradeArgument", true, true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			sub := Object{"live": Object{"mcp": Object{"tools": Array{Object{"name": "apply", "local_writes": true}}}}}
			if row.perGrade {
				obj(arr(obj(obj(sub["live"])["mcp"])["tools"])[0])["per_grade_arg"] = Object{"argument": "value"}
			}
			a, b := any(number(1)), any(strictjson.Number("1.0"))
			if row.different {
				b = number(2)
			}
			book := Object{"steps": Array{reviewStep("one", Object{"tool": "apply", "arguments": Object{"value": a}}), reviewStep("two", Object{"tool": "apply", "arguments": Object{"value": b}})}}
			check := reviewCheck("idempotency")
			check["compares"], check["expected"] = Object{"steps": Array{"one", "two"}}, Object{"computation": Object{"reads": Array{"one"}}}
			if got := liveIdempotencyCredit(sub, book, check); got != row.want {
				t.Fatalf("credit=%v want=%v", got, row.want)
			}
		})
	}
}
