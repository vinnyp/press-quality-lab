package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
)

func TestLiveRuleOrderAndBounds(t *testing.T) {
	for _, row := range []struct {
		name, rule string
		change     func(File)
	}{
		{"lengthEqualsPrefix", "QL20", func(s File) {
			f := obj(obj(arr(obj(s["live"])["credentials"])[0])["form"])
			f["prefix"] = "abc"
			f["length"] = strictjson.Number("3")
		}},
		{"lengthBelowPrefix", "QL20", func(s File) {
			f := obj(obj(arr(obj(s["live"])["credentials"])[0])["form"])
			f["prefix"] = "abc"
			f["length"] = strictjson.Number("2")
		}},
		{"rangeEqual", "QL20", func(s File) {
			f := obj(obj(arr(obj(s["live"])["credentials"])[0])["form"])
			f["length"] = File{"min": strictjson.Number("20"), "max": strictjson.Number("20")}
		}},
		{"rangeReversed", "QL20", func(s File) {
			f := obj(obj(arr(obj(s["live"])["credentials"])[0])["form"])
			f["length"] = File{"min": strictjson.Number("21"), "max": strictjson.Number("20")}
		}},
		{"scalarLength", "QL20", func(s File) {
			obj(obj(arr(obj(s["live"])["credentials"])[0])["form"])["length"] = strictjson.Number("513")
		}},
		{"multibytePattern", "QL20", func(s File) {
			obj(obj(arr(obj(s["live"])["commands"])[0])["volatile"])["output"] = strictjson.Array{File{"pattern": strings.Repeat("é", 129)}}
		}},
		{"boundAndCredential", "QL11", func(s File) {
			l := obj(s["live"])
			l["pacing_ms"] = strictjson.Number("60001")
			obj(arr(l["credentials"])[0])["env"] = "GODEBUG"
		}},
		{"boundAndComputation", "QA4", func(s File) {
			l := obj(s["live"])
			l["pacing_ms"] = strictjson.Number("60001")
			_, c := requestBook(s)
			c["predicate"] = "stdout_json_equals"
			c["expected"] = File{"computation": File{"argv": strictjson.Array{"/bin/echo"}, "budget_seconds": strictjson.Number("601"), "declared_files": strictjson.Array{}, "captures": strictjson.Array{}, "reads": strictjson.Array{}}}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveFixture(t)
			checkFixture(t, s, "")
			row.change(s)
			checkFixture(t, s, row.rule)
		})
	}
	s := liveFixture(t)
	obj(obj(arr(obj(s["live"])["commands"])[0])["volatile"])["output"] = strictjson.Array{File{"pattern": strings.Repeat("é", 128)}}
	checkFixture(t, s, "")
}
func TestLiveEnvironmentNameRules(t *testing.T) {
	for _, row := range []struct {
		name, rule string
		change     func(File)
	}{
		{"duplicateCredentialLocationsDiffer", "QL11", func(l File) {
			first := obj(arr(l["credentials"])[0])
			second := File{}
			for k, v := range first {
				second[k] = v
			}
			second["location"] = File{"query": "different"}
			l["credentials"] = append(arr(l["credentials"]), second)
		}},
		{"credentialReserved", "QL11", func(l File) { obj(arr(l["credentials"])[0])["env"] = "HOME" }},
		{"credentialNeverPassed", "QL11", func(l File) { obj(arr(l["credentials"])[0])["env"] = "DYLD_SYNTHETIC" }},
		{"environmentReserved", "QL18", func(l File) { obj(l["env"])["PATH"] = "synthetic" }},
		{"environmentNeverPassed", "QL18", func(l File) { obj(l["env"])["PQL_SYNTHETIC"] = "synthetic" }},
		{"storeEnvironment", "QL21", func(l File) { l["store_env"] = "SYNTHETIC_STORE"; obj(l["env"])["SYNTHETIC_STORE"] = "synthetic" }},
		{"storeBase", "QL21", func(l File) { l["store_env"] = obj(l["base_url"])["env"] }},
		{"credentialEnvironment", "QL11", func(l File) { obj(l["env"])[text(obj(arr(l["credentials"])[0])["env"])] = "synthetic" }},
		{"baseReserved", "QL21", func(l File) { obj(l["base_url"])["env"] = "LANG" }},
		{"baseNeverPassed", "QL21", func(l File) { obj(l["base_url"])["env"] = "LD_SYNTHETIC" }},
		{"storeReserved", "QL21", func(l File) { l["store_env"] = "TZ" }},
		{"storeNeverPassed", "QL21", func(l File) { l["store_env"] = "https_proxy" }},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := liveFixture(t)
			checkFixture(t, s, "")
			row.change(obj(s["live"]))
			checkFixture(t, s, row.rule)
		})
	}
}
