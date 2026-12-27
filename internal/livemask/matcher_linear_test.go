package livemask

import (
	"fmt"
	"strings"
	"testing"
)

func TestMatcherLinearWork(t *testing.T) {
	for _, name := range []string{"LongPrefix", "NestedLengths", "SharedPrefix"} {
		t.Run(name, func(t *testing.T) {
			m := New(nil, nil)
			m.LimitLearned(4096, 256<<10)
			switch name {
			case "LongPrefix":
				m.AddValue(strings.Repeat("a", 59999) + "x")
			case "NestedLengths":
				for n := 65; n <= 714; n++ {
					m.AddValue(strings.Repeat("a", n))
				}
			case "SharedPrefix":
				for n := 0; n < 3000; n++ {
					m.AddValue(strings.Repeat("a", 76) + fmt.Sprintf("%04d", n))
				}
			}
			if m.LearnedBound() {
				t.Fatal("fixture exceeded learned bounds")
			}
			p := m.buildMatcher()
			text := strings.Repeat("a", 256<<10)
			work, reports := 0, 0
			p.work = func() {
				work++
				if work > 12*len(text) {
					t.Fatalf("nonlinear matcher work: %d", work)
				}
			}
			p.compare = func() {
				reports++
				if reports > 3*len(text) {
					t.Fatalf("unbounded matcher reports: %d", reports)
				}
			}
			got := p.candidates(text)
			if name == "NestedLengths" {
				if len(got) == 0 {
					t.Fatal("nested matches missing")
				}
				found := false
				for _, c := range got {
					if c.start == 0 && c.end == 714 && c.matched == strings.Repeat("a", 714) {
						found = true
					}
					if c.start == 0 && c.end != 714 {
						t.Fatalf("shorter nested match reported: %d", c.end)
					}
				}
				if !found {
					t.Fatal("longest nested match missing")
				}
				// A declared location must not restore the intermediate-match
				// explosion, including in normalized texts.
				work, reports = 0, 0
				p.filteredCandidates(text, []Span{{Start: 0, End: len(text) / 2}, {Start: len(text)/2 + 1, End: len(text)}})
			} else if len(got) != 0 {
				t.Fatal("nonmatching prefix accepted")
			}
			p.work, p.compare = nil, nil
			supplied := ""
			switch name {
			case "LongPrefix":
				supplied = strings.Repeat("a", 59999) + "x"
			case "NestedLengths":
				supplied = strings.Repeat("a", 714)
			case "SharedPrefix":
				supplied = strings.Repeat("a", 76) + "2999"
			}
			found := false
			for _, c := range p.candidates(supplied) {
				if c.start == 0 && c.end == len(supplied) && c.matched == supplied {
					found = true
				}
			}
			if !found {
				t.Fatal("complete supplied value was not matched")
			}

		})
	}
}

func TestMatcherSelectionBoundaries(t *testing.T) {
	t.Run("EarlierStart", func(t *testing.T) {
		m := New(nil, nil)
		m.AddValue("abc")
		m.AddValue("bcde")
		m.Collect(Text{Raw: "abcde"})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001de" {
			t.Fatalf("earlier start: %q", got)
		}
	})
	t.Run("DeclaredLocation", func(t *testing.T) {
		m := New(nil, nil)
		m.AddValue("abcd")
		m.AddValue("ab")
		m.Collect(Text{Raw: "abcd", Locations: []Location{{Start: 2, End: 4, Value: "cd"}}})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001pqlmasked00000002" {
			t.Fatalf("shorter before location: %q", got)
		}
	})
	t.Run("RemovedLocation", func(t *testing.T) {
		m := New(nil, nil)
		m.AddValue("ab")
		m.Collect(Text{Raw: "a b", Locations: []Location{{Start: 1, End: 2, Value: " "}}})
		if got := m.Finalize().Texts[0]; got != "apqlmasked00000001b" {
			t.Fatalf("normalized match crossed location: %q", got)
		}
	})
	t.Run("NormalizedShorterBeforeLocation", func(t *testing.T) {
		m := New(nil, nil)
		m.AddValue("abc")
		m.AddValue("a b")
		m.Collect(Text{Raw: "ab c", Locations: []Location{{Start: 2, End: 3, Value: " "}}})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001pqlmasked00000002c" {
			t.Fatalf("normalized shorter before location: %q", got)
		}
	})
	t.Run("ExemptIdentity", func(t *testing.T) {
		m := New(nil, nil)
		m.AddValue("abcdefghijk")
		m.AddValue("abcdefgh")
		loc := []ValueSpan{{Start: 0, End: 11, Values: []string{"abcdefghijk"}}}
		if !m.ScanValuesOutsideText("abcdefghijk", loc) {
			t.Fatal("exempt identity hid shorter value")
		}
		loc[0].Values = append(loc[0].Values, "abcdefgh")
		if m.ScanValuesOutsideText("abcdefghijk", loc) {
			t.Fatal("both exempt identities reported")
		}
	})
	t.Run("OrdinalTieWithLocation", func(t *testing.T) {
		m := New(nil, nil)
		m.AddValue("ab")
		m.AddValue("6162")
		m.Collect(Text{Raw: "ab 6162 end", Locations: []Location{{Start: 8, End: 11, Value: "end"}}})
		if got := m.Finalize().Texts[0]; got != "pqlmasked00000001 70716c6d61736b65643030303030303031 pqlmasked00000002" {
			t.Fatalf("ordinal tie: %q", got)
		}
	})
}
