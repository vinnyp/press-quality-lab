package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"testing"
)

func TestMCPBudgetEnvironmentCollision(t *testing.T) {
	for _, target := range []string{"Base", "Store"} {
		t.Run(target, func(t *testing.T) {
			s := liveFixture(t)
			l := obj(s["live"])
			data, err := os.ReadFile("../../" + kitpath.Current + "/examples/subject-file-06.json")
			if err != nil {
				t.Fatal(err)
			}
			v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("example")
			}
			l["mcp"] = obj(obj(v)["live"])["mcp"]
			obj(obj(l["mcp"])["output_budget"])["setting"] = strictjson.Object{"env": "BUDGET_VALUE"}
			checkFixture(t, s, "")
			name := text(obj(l["base_url"])["env"])
			if target == "Store" {
				l["store_env"] = "STORE_VALUE"
				name = "STORE_VALUE"
				checkFixture(t, s, "")
			}
			obj(obj(obj(l["mcp"])["output_budget"])["setting"])["env"] = name
			checkFixture(t, s, "QL21")
		})
	}
}
