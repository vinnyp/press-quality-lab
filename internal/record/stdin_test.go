package record

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QE18: every part of a declared standard input from 8 bytes is masked, in plain
// and JSON-string form, and overlapping matches become stars.
func TestDeclaredStdinMasking(t *testing.T) {
	// QE18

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

// QE18: matches are found in the original text, so an overlap hides neither
// match, and the canary keeps its own mask where a declared input covers it.
func TestDeclaredStdinCanaryOverlap(t *testing.T) {
	// QE18

	const canary = "pqlcanary0123456789abcdef0123456789abcdef"
	const mask = "pqlcanary00000000000000000000000000000000"
	m := NewMasker([]string{canary}, nil)
	m.AddStdin("before " + canary + " after\nabcdef89abcdef")
	for _, row := range []struct{ name, input, want string }{
		{"Alone", canary, mask},
		{"Inside", "before " + canary + " after", "*******" + mask + "******"},
		{"OtherText", "before it after", "before it after"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := m.Mask(row.input); got != row.want {
				t.Fatalf("got %q want %q", got, row.want)
			}
		})
	}
}

// QE25: the list names the command, its bytes and a short part, never the text.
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

// QE9: a setting that gives only a standard input still makes the tier offline.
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
