package record

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestDeclaredStdinMasking(t *testing.T) {
	m := NewMasker(nil, []string{"ghijklmn"})
	adder, ok := any(m).(interface{ AddStdin(string) })
	if !ok {
		t.Fatal("standard input masking is absent")
	}
	adder.AddStdin("  abcdefgh\r\n\tquoted/\"value\\\t\nshort\n")
	adder.AddStdin("line-one\nline-two")
	adder.AddStdin("éééé")
	for _, row := range []struct{ name, input, want string }{
		{"Trimmed", "abcdefgh", "********"},
		{"Whole", "line-one\nline-two", "*****************"},
		{"WholeJSON", `line-one\nline-two`, "******************"},
		{"UTF8ByteThreshold", "éééé", "****"},
		{"Overlap", "abcdefghijklmn", "**************"},
		{"JSON", `quoted/\"value\\`, "****************"},
		{"JSONSlash", `quoted\/\"value\\`, "*****************"},
		{"Short", "short", "short"},
		{"Partial", "abcdefg", "abcdefg"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := m.Mask(row.input); got != row.want {
				t.Fatalf("got %q want %q", got, row.want)
			}
		})
	}
}

func TestDeclaredStdinListed(t *testing.T) {
	sub := Object{"commands": Array{Object{"words": Array{"second"}}, Object{"words": Array{"first"}}}, "offline": Array{
		Object{"applies_to": Array{Array{"first"}, Array{}}, "stdin": "12345678\n"},
		Object{"applies_to": Array{Array{"second"}}, "stdin": "12345678\n tiny \n"},
	}}
	got := Listed(plan.Plan{}, plan.OfflineMode, sub, nil, nil)["stdin"]
	want := Array{Object{"words": Array{}, "bytes": listedNumber(9), "short_part": false}, Object{"words": Array{"second"}, "bytes": listedNumber(16), "short_part": true}, Object{"words": Array{"first"}, "bytes": listedNumber(9), "short_part": false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		value, present := Listed(plan.Plan{}, mode, sub, nil, nil)["stdin"]
		if !present || value != nil {
			t.Fatal("live input list must be explicitly null")
		}
	}
}

func TestDeclaredStdinTier(t *testing.T) {
	ch := plan.Check{ID: "input", Keys: []Object{{"words": Array{}, "offline_args": Array{}, "env": Array{}, "stdin": "1b00c3e1c22a4a49969ee94fabc50d88a3383aa3bc92bd35d45d29b76c2b48a8"}}}
	doc, _, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{"input": {Result: decide.Result{Outcome: "held"}}}, Masker: NewMasker(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	evidence := object(array(doc["evidence"])[0])
	if evidence["tier"] != "offline" || object(array(evidence["targets"])[0])["tier"] != "offline" {
		t.Fatal(evidence)
	}
}
