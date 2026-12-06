package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSyncLinkTargetSafety(t *testing.T) {
	for _, row := range []struct {
		name, link string
		valid      bool
	}{
		{"relative", "?page=2", true},
		{"absolute", "https://upstream.invalid/api/items?page=2", true},
		{"base_boundary", "/api", true},
		{"double_encoded", "/api/items%252fmore", true},
		{"scheme", "http://upstream.invalid/api/items", false},
		{"host", "https://other.invalid/api/items", false},
		{"port", "https://upstream.invalid:444/api/items", false},
		{"userinfo", "https://supplied" + "@" + "upstream.invalid/api/items", false},
		{"dot", "/api/./items", false},
		{"dotdot", "../api/items", false},
		{"relative_dot", "./items", false},
		{"backslash", `/api/items\more`, false},
		{"encoded_dot", "/api/items%2emore", false},
		{"encoded_slash", "/api/items%2fmore", false},
		{"encoded_backslash", "/api/items%5Cmore", false},
		{"outside", "/outside/items", false},
		{"segment_boundary", "/api_other/items", false},
	} {
		for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				ch, e := syncRunFixture(mode)
				params := object(ch.Preimage["parameters"])
				params["enumeration"] = plan.Object{"paging": plan.Object{"link": "/next"}, "end_marker": nil, "max_pages": strictjson.Number("3")}
				object(params["requests"])["paging"] = plan.Object{"kind": "link", "part": "/next"}
				x := &e.Invocations[0].Run.Live.Exchanges[0]
				x.ResponseBody = strictjson.Write(plan.Object{"next": row.link})
				next, complete := SyncEnumerationNext(ch, 1, e.Invocations[0].Run)
				if (next != nil) != row.valid || complete {
					t.Errorf("enumeration next %v complete %v", next, complete)
				}
				if row.valid {
					// A marked successor is the positive control for the pinned sequence.
					successor := *x
					successor.Position = 2
					successor.ResponseBody = []byte(`{"done":true}`)
					successor.Path = "items"
					if row.name == "base_boundary" {
						successor.Path = ""
					}
					if row.name == "double_encoded" {
						successor.Path = "items%252fmore"
					}
					if row.name == "relative" || row.name == "absolute" {
						successor.Query = [][2]string{{"page", "2"}}
					}
					e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, successor)
					params["end_marker"] = plan.Object{"pointer": "/done", "value": true}
				}
				got := Resolve(ch, observe.Controls{}, e)
				if row.valid {
					if got.Outcome != "held" {
						t.Fatalf("pinned %+v", got)
					}
				} else if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
					t.Fatalf("pinned %+v", got)
				}
			})
		}
	}
}
