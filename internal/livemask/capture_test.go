package livemask

import (
	"strings"
	"testing"
)

func TestCaptureReplaceReallocates(t *testing.T) {
	m := New(nil, nil)
	m.AddValue("unkept-value")
	m.AddValue("kept-value")
	first := m.Collect(Text{Raw: "unkept-value"})
	second := m.Collect(Text{Raw: "kept-value"})
	before := m.Finalize()
	if before.Texts[first] != "pqlmasked00000001" || before.Texts[second] != "pqlmasked00000002" {
		t.Fatal(before)
	}
	m.ReplaceCollected(first, "pqlheader")
	after := m.Finalize()
	if after.Texts[first] != "pqlheader" || after.Texts[second] != "pqlmasked00000001" || m.Live("unkept-value") != "************" {
		t.Fatal(after)
	}
}
func TestCaptureLearnWithoutOccurrence(t *testing.T) {
	shape := "gh" + "p_" + strings.Repeat("A", 36)
	m := New(nil, nil)
	m.Collect(Text{Raw: shape})
	m.LearnText(shape)
	r := m.Finalize()
	if len(r.Texts) != 1 || r.Texts[0] != "pqlmasked00000001" {
		t.Fatal(r)
	}
	m = New(nil, nil)
	m.LearnText(shape)
	if !m.ScanValuesOutsideText(shape, nil) {
		t.Fatal("raw discovery was not learned")
	}
	m.AddValue("another-value")
	m.Collect(Text{Raw: "another-value"})
	m.Collect(Text{Raw: shape})
	r = m.Finalize()
	if r.Texts[0] != "pqlmasked00000001" || r.Texts[1] != "pqlmasked00000002" {
		t.Fatal(r)
	}
}
func TestCaptureRequestScanValuesOnly(t *testing.T) {
	shape := "gh" + "p_" + strings.Repeat("A", 36)
	m := New([]Credential{{Value: "placed-secret"}}, nil)
	if !m.ScanOutsideText(shape, nil) || m.ScanValuesOutsideText(shape, nil) {
		t.Fatal("request scan discovered a fresh shape")
	}
	if !m.ScanValuesOutsideText("placed-secret", nil) || m.ScanValuesOutsideText("placed-secret", []ValueSpan{{Start: 0, End: 13, Values: []string{"placed-secret"}}}) {
		t.Fatal("placed secret location scan")
	}
}
