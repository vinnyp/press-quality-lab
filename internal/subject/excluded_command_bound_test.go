package subject

import (
	"strconv"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestQL20ExcludedCommandDoesNotCount(t *testing.T) {
	// QL20: an excluded entry does not consume the 128-command API allowance.
	s := version13Fixture(t)
	s["commands"] = strictjson.Array{}
	live := obj(s["live"])
	live["commands"] = strictjson.Array{}
	appendCommand := func(i int) File {
		words := strictjson.Array{"read_" + strconv.Itoa(i)}
		s["commands"] = append(arr(s["commands"]), File{"words": words, "class": "safe", "writes": false, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("10")})
		entry := v13Entry()
		entry["words"] = words
		entry["calls"] = File{"min": strictjson.Number("0"), "max": strictjson.Number("1")}
		live["commands"] = append(arr(live["commands"]), entry)
		return entry
	}
	for i := 0; i < 128; i++ {
		appendCommand(i)
	}
	checkFixture(t, s, "")
	extra := appendCommand(128)
	checkFixture(t, s, "QL20")
	extra["must_not_run"] = "requires personal input"
	checkFixture(t, s, "")
}
