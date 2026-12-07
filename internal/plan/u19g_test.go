package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU19gComparedVolatile(t *testing.T) {
	in := liveFixture(t, "case-182")
	l := obj(in.Subject["live"])
	for _, v := range arr(l["commands"]) {
		d := obj(v)
		if fmtWords(arr(d["words"])) == fmtWords(Array{"get"}) {
			d["volatile"] = Object{"request": Array{}, "response": Array{"/clock"}, "output": Array{}}
		}
	}
	c := reviewCheck("determinism")
	c["compares"] = Object{"steps": Array{"first", "second"}}
	l["runbooks"] = Array{reviewBook("repeat", reviewStep("first", Object{"words": Array{"list"}}, c), reviewStep("second", Object{"words": Array{"get"}}, reviewCheck("execution")))}
	ch := authoredCheck(t, mustLive(t, in), "first")
	want := Array{Object{"invocation": Object{"words": Array{"get"}}, "request": Array{}, "response": Array{"/clock"}, "output": Array{}}}
	if !strictjson.EqualJSON(ch.Preimage["volatile"], want) {
		t.Fatalf("compared volatile %v", ch.Preimage["volatile"])
	}
}
