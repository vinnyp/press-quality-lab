package main

import (
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"strings"
	"testing"
)

func TestBaselineWithdrawalOrder(t *testing.T) {
	// QR8: check-id byte order precedes stored promotion order, with first-use deduplication.
	list, err := standing.Parse([]byte("{\"format_version\":\"1\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	entry := func(refs ...string) strictjson.Object {
		ps := strictjson.Array{}
		for _, ref := range refs {
			ps = append(ps, strictjson.Object{"evidence_sha256": ref, "tested_commit": strings.Repeat("c", 40), "build": "synthetic", "arch": "arm64"})
		}
		return strictjson.Object{"standing": "named", "promotions": ps}
	}
	doc := strictjson.Object{"standings": strictjson.Object{"b": entry(a, b), "a": entry(b, a)}}
	if got := baselineWithdrawal(list, doc); !reflect.DeepEqual(got, []string{b, a}) {
		t.Fatal(got)
	}
}
