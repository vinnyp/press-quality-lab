package livemask

import (
	"fmt"
	"testing"
)

func TestLearnUsesSecondaryMatcher(t *testing.T) {
	m := New([]Credential{{Value: "placed-secret-value"}}, nil)
	m.Live("placed-secret-value")
	base := m.matcher
	for i := 0; i < 63; i++ {
		value := fmt.Sprintf("learned-value-%03d", i)
		m.AddValue(value)
		if got := m.Live(value); got != "*****************" {
			t.Fatalf("learned output %q", got)
		}
		if m.matcher != base {
			t.Fatalf("rebuilt main trie after %d learned values", i+1)
		}
	}
	m.AddValue("learned-value-063")
	m.Live("learned-value-063")
	if m.matcher == base || m.secondary != nil {
		t.Fatal("growing secondary was not merged")
	}
	if got := m.Live("learned-value-000 placed-secret-value"); got != "***************** *******************" {
		t.Fatal(got)
	}
}

func TestValueDeduplicationIndex(t *testing.T) {
	m := New(nil, nil)
	for i := 0; i < 100; i++ {
		m.AddValue(fmt.Sprintf("learned-value-%03d", i))
	}
	for i := 0; i < 100; i++ {
		m.AddValue(fmt.Sprintf("learned-value-%03d", i))
	}
	if len(m.values) != 100 || len(m.byValue) != 100 {
		t.Fatalf("values %d, index %d", len(m.values), len(m.byValue))
	}
	for _, v := range m.values {
		if m.byValue[v.text] != v {
			t.Fatal("deduplication index does not own the registered value")
		}
	}
}

func TestSubsetSharesPatterns(t *testing.T) {
	m := New([]Credential{{Value: "placed-secret-value", Secret: true, Alphabet: "alnum"}, {Value: "public-user"}}, nil)
	m.AddBasic("public-user", "placed-secret-value")
	subset := m.Subset([]string{"placed-secret-value"})
	if !subset.ScanValuesOutsideText("placed-secret-value", nil) {
		t.Fatal("selected value missed")
	}
	if subset.ScanValuesOutsideText("public-user", nil) {
		t.Fatal("unselected value scanned")
	}
	if !subset.ScanValuesOutsideText("cHVibGljLXVzZXI6cGxhY2VkLXNlY3JldC12YWx1ZQ==", nil) {
		t.Fatal("Basic pair missed")
	}
	if subset.matcher != nil || len(subset.values) != 0 || subset.parent != m {
		t.Fatal("subset copied the parent's patterns")
	}
	if subset.ScanValuesOutsideText("placed-secret-value", []ValueSpan{{0, 19, []string{"placed-secret-value"}}}) {
		t.Fatal("declared location ignored")
	}
}
