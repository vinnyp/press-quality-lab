package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU16aComparesOwnStep(t *testing.T) {
	for _, name := range []string{"Own", "MissingOwn", "StoreRoute", "StoreRouteNotWriter"} {
		own := name == "Own"
		t.Run(name, func(t *testing.T) {
			s, st, c := u16aToolBook(t)
			copyStep := func(name string) File {
				control := File{}
				for k, v := range c {
					control[k] = v
				}
				return File{"name": name, "call": st["call"], "budget_seconds": st["budget_seconds"], "checks": strictjson.Array{control}}
			}
			book := obj(arr(obj(s["live"])["runbooks"])[0])
			book["steps"] = strictjson.Array{copyStep("first"), copyStep("second"), st}
			names := strictjson.Array{"first", "second"}
			if own {
				names[1] = "read"
			}
			c["compares"] = File{"steps": names}
			if name == "StoreRoute" || name == "StoreRouteNotWriter" {
				c["dimension"] = "idempotency"
				obj(arr(obj(obj(s["live"])["mcp"])["tools"])[0])["local_writes"] = name == "StoreRoute"
				st["call"] = File{"words": strictjson.Array{"get"}}
			}

			rule := "QL39"
			if own || name == "StoreRoute" {
				rule = ""
			}
			checkFixture(t, s, rule)
		})
	}
}
