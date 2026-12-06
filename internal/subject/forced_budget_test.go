package subject

import "testing"

func TestForcedBudgetEnvironmentCollision(t *testing.T) {
	for _, row := range []string{"Declared", "Credential"} {
		t.Run(row, func(t *testing.T) {
			s := liveExample(t, "examples/subject-file-06.json")
			l := obj(s["live"])
			budget := obj(obj(l["mcp"])["output_budget"])
			budget["setting"] = File{"env": "OUTPUT_LIMIT"}
			if row == "Declared" {
				obj(l["env"])["SUPPLIED"] = "value"
			}
			checkFixture(t, s, "")
			name := "SUPPLIED"
			if row == "Credential" {
				name = text(obj(arr(l["credentials"])[0])["env"])
			}
			budget["setting"] = File{"env": name}
			checkFixture(t, s, "QL21")
		})
	}
}
