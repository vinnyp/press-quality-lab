package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU16aPagingValidation(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(File)
	}{
		{"Duplicate", func(r File) {
			r["query"] = strictjson.Array{strictjson.Array{"page", "1"}, strictjson.Array{"page", "1"}}
		}},
		{"Missing", func(r File) { r["query"] = strictjson.Array{} }},
		{"Fraction", func(r File) { r["query"] = strictjson.Array{strictjson.Array{"page", "1.5"}} }},
		{"LeadingZero", func(r File) { r["query"] = strictjson.Array{strictjson.Array{"page", "01"}} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			r := File{"method": "GET", "path": "items", "query": strictjson.Array{strictjson.Array{"page", "1"}}, "body": nil}
			s := File{"requests": strictjson.Array{r}, "paging": File{"kind": "counter", "part": nil, "param": "page", "step": strictjson.Number("1"), "limit": strictjson.Number("2"), "limit_arg": File{"flag": "--limit"}}}
			words := strictjson.Array{"get", "--limit=2"}
			bad := map[string]bool{}
			pagingRules(s, words, nil, nil, "QL46", bad)
			if len(bad) != 0 {
				t.Fatal(bad)
			}
			row.change(r)
			pagingRules(s, words, nil, nil, "QL46", bad)
			if !bad["QL46"] {
				t.Fatal("accepted malformed paging")
			}
		})
	}
}
