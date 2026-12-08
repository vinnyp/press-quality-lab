package main

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestU16aFeedGaps(t *testing.T) {
	for _, name := range []string{"ToolLabel", "Refusal"} {
		t.Run(name, func(t *testing.T) {
			s := &liveCommandSource{p: grade.Planned{Subject: subject.File{"live": plan.Object{"runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "cli", "call": plan.Object{"words": plan.Array{"read"}}}, plan.Object{"name": "toolstep", "call": plan.Object{"tool": "read"}}}}}}}}}
			key := observe.Key(plan.ToolCallKey(plan.ServerStartKey("book", nil, 1), "read", plan.Object{}, 1))
			x := observe.Exchange{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Class: "answered", Status: 200, ResponseBody: []byte(`{}`)}
			want := `{"class":"answered","closed":null,"position":1,"request":{"body":null,"method":"GET","path":"items","query":[]},"response":{"body":"{}","status":200},"step":"toolstep"}` + "\n"
			if name == "Refusal" {
				x.Class = ""
				x.Refusal = "QL29"
				want = ""
			}
			got, err := s.computationFeed([]observe.Invocation{{Key: key, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{x}}}}})
			if err != nil || string(got) != want {
				t.Fatalf("feed %q err %v want %q", got, err, want)
			}
		})
	}
}
