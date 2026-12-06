package subject

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aPagingGaps(t *testing.T) {
	for _, name := range []string{"AuthoredLimit", "AuthoredCredential", "SyncLimit", "SyncCredential"} {
		t.Run(name, func(t *testing.T) {
			s := liveExample(t, "cases/case-190/subject.json")
			live := obj(s["live"])
			sync := obj(live["sync"])
			sequence := obj(sync["requests"])
			words := arr(sync["command"])
			rule := "QL52"
			var step File
			if name == "AuthoredLimit" || name == "AuthoredCredential" {
				// Use the fixture's sync command as a valid authored CLI declaration.
				sequence = File{}
				check := File{"dimension": "flag-conformance", "predicate": "request_sequence", "path": nil, "expected": File{"literal": sequence}, "precondition": nil, "exit_codes": nil, "expects_truncation": false, "compares": nil}
				step = File{"name": "read", "call": File{"words": words}, "budget_seconds": strictjson.Number("30"), "checks": strictjson.Array{check}}
				live["runbooks"] = strictjson.Array{File{"name": "requests", "modes": strictjson.Array{"live"}, "steps": strictjson.Array{step}}}
				rule = "QL46"
			}
			request := File{"method": "GET", "path": "items", "query": strictjson.Array{}, "body": nil}
			sequence["requests"] = strictjson.Array{request}
			sequence["paging"] = File{"kind": "cursor", "part": "/next", "param": "page", "step": nil, "limit": strictjson.Number("1"), "limit_arg": File{"flag": "--limit"}}
			words = append(append(strictjson.Array{}, words...), "--limit=1")
			obj(liveCommand(live, arr(sync["command"])))["live_args"] = strictjson.Array{"--limit=1"}
			if step != nil {
				obj(step["call"])["words"] = words
			}
			checkFixture(t, s, "")
			if name == "AuthoredLimit" || name == "SyncLimit" {
				sequence["requests"] = append(arr(sequence["requests"]), request)
			} else {
				credentials := arr(live["credentials"])
				if len(credentials) == 0 {
					t.Fatal("fixture needs a credential")
				}
				obj(credentials[0])["location"] = File{"query": "page"}
			}
			checkFixture(t, s, rule)
		})
	}
}
