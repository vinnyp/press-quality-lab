package livemask

import (
	"fmt"
	"strings"
	"testing"
)

func TestForeignLocationFloor(t *testing.T) {
	for _, n := range []int{7, 8} {
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			raw := strings.Repeat("z", n)
			m := New(nil, nil)
			m.LimitLearned(4096, 256<<10)
			m.LearnBody(raw, []Location{{Start: 0, End: n, Value: raw}})
			index := m.Collect(Text{Raw: raw, Locations: []Location{{Start: 0, End: n, Value: raw}}})
			elsewhere := m.Collect(Text{Raw: "path/" + raw})
			result := m.Finalize()
			if result.Texts[index] == raw {
				t.Fatal("location unmasked")
			}
			if got := result.Texts[elsewhere]; (got == "path/"+raw) != (n == 7) {
				t.Fatalf("length %d elsewhere: %s", n, got)
			}
		})
	}
}

func TestTransientConfirmationMaskBoundary(t *testing.T) {
	m := New(nil, []string{strings.Repeat("*", 8)})
	if m.ConfirmText(strings.Repeat("*", 9)) {
		t.Fatal("replacement boundary reported as an unmasked value")
	}
	if m.next != 1 || m.values[0].ordinal != 0 {
		t.Fatal("confirmation advanced ordinals")
	}
}

func TestBodyLearningDeclaredBeforeShape(t *testing.T) {
	m := New(nil, nil)
	m.LimitLearned(1, 256<<10)
	raw := "declared-first AKIA0000000000000000"
	m.LearnBody(raw, []Location{{Start: 0, End: 14, Value: "declared-first"}})
	if !m.ScanValuesOutsideText("declared-first", nil) || m.ScanValuesOutsideText("AKIA0000000000000000", nil) {
		t.Fatal("body values were not learned in text order")
	}
}

func TestForeignLearningDoesNotRetainShortLocations(t *testing.T) {
	m := New(nil, nil)
	m.LimitLearned(4096, 256<<10)
	for i := 0; i < 100; i++ {
		raw := fmt.Sprintf("%07d", i)
		m.Learn(Text{Raw: raw, Whole: raw, Force: true})
	}
	if len(m.locationValues) != 0 || len(m.values) != 0 {
		t.Fatal("unkept short locations were retained")
	}
}

func TestForeignFloorPerSite(t *testing.T) {
	for _, site := range []string{"Collect", "Learn", "LearnBody"} {
		t.Run(site, func(t *testing.T) {
			for _, n := range []int{7, 8} {
				t.Run(fmt.Sprint(n), func(t *testing.T) {
					supplied := strings.Repeat("z", n)
					m := New(nil, nil)
					m.LimitLearned(4096, 256<<10)
					text := Text{Raw: supplied, Locations: []Location{{Start: 0, End: n, Value: supplied}}}
					switch site {
					case "Collect":
						m.Collect(text)
					case "Learn":
						m.Learn(text)
					case "LearnBody":
						m.LearnBody(supplied, text.Locations)
					}
					elsewhere := m.Collect(Text{Raw: "path/" + supplied})
					got := m.Finalize().Texts[elsewhere]
					if (got == "path/"+supplied) != (n == 7) {
						t.Fatalf("floor %s length %d: %s", site, n, got)
					}
				})
			}
		})
	}
}
