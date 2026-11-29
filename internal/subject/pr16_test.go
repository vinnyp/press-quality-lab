package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

func TestPR16SeedToken(t *testing.T) {
	// QA4: E-58 rejects the seed token only in arguments when no seed exists.
	for _, row := range []struct{ name, arg string }{
		{"Whole", "{SEED}"}, {"Embedded", "before{SEED}/after"}, {"Later", "x{SEED}{SEED}"}, {"Precondition", "{SEED}"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := seedTokenFixture(t)
			c := testComputation("computations/value")
			c["argv"] = strictjson.Array{"computations/value", row.arg}
			firstCheck(o)["expected"] = strictjson.Object{"computation": c}
			if row.name == "Precondition" {
				firstCheck(o)["predicate"] = "stdout_empty"
				firstCheck(o)["expected"] = strictjson.Object{"literal": nil}
				firstCheck(o)["precondition"] = strictjson.Object{"computation": c}
			}
			o["seed"] = "seed"
			checkFixture(t, o, "")
			o["seed"] = nil
			checkFixture(t, o, "QA4")
		})
	}
	o := seedTokenFixture(t)
	o["seed"] = nil
	firstCheck(o)["expected"] = strictjson.Object{"computation": testComputation("computations/{SEED}")}
	checkFixture(t, o, "")
}

func seedTokenFixture(t *testing.T) File {
	t.Helper()
	o := parsedFixture(t)
	for _, c := range Computations(o) {
		argv := arr(c["argv"])
		for i := 1; i < len(argv); i++ {
			argv[i] = strings.ReplaceAll(text(argv[i]), "{SEED}", "seed")
		}
	}
	return o
}
