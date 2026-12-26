package credentialtext

import (
	"iter"
	"strings"
)

// Span gives the original byte interval of a byte in a normalized reading.
type Span struct{ Start, End int }

// Normalized returns a QL23 reading and each byte's original interval.
// Modes 1 and 2 remove whitespace/ANSI and line ends respectively; modes 3
// and 4 resolve JSON escapes once and twice; 5/6 and 7/8 remove characters
// from those readings. Nil spans mean unchanged text.
func Normalized(s string, mode int) (string, []Span) {
	if mode == 0 {
		return s, nil
	}
	if mode >= 3 {
		depth, removal := 1, 0
		if mode == 4 || mode >= 7 {
			depth = 2
		}
		if mode >= 5 {
			removal = 1 + (mode-5)%2
		}
		text, spans := resolveJSON(s)
		if depth == 2 {
			next, second := resolveJSON(text)
			text, spans = next, compose(spans, second)
		}
		if removal != 0 {
			next, removed := Normalized(text, removal)
			text, spans = next, compose(spans, removed)
		}
		return text, spans
	}
	if mode == 1 && !strings.ContainsAny(s, " \t\n\r\f\v\x1b") || mode == 2 && !strings.ContainsAny(s, "\n\r") {
		return s, nil
	}
	var b strings.Builder
	b.Grow(len(s))
	positions := make([]Span, 0, len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if mode == 1 && c == 27 && i+1 < len(s) {
			stop := i + 2
			if s[i+1] == '[' {
				j := i + 2
				for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
					j++
				}
				for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
					j++
				}
				if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
					stop = j + 1
				}
			}
			i = stop
			continue
		}
		if mode == 1 && strings.ContainsRune(" \t\n\r\f\v", rune(c)) || mode == 2 && (c == '\n' || c == '\r') {
			i++
			continue
		}
		b.WriteByte(c)
		positions = append(positions, Span{i, i + 1})
		i++
	}
	return b.String(), positions
}

// Reading holds a text and its original byte intervals under a QL23 mode.
type Reading struct {
	Text      string
	Positions []Span
	Mode      int
}

// compose carries normalized byte intervals back to the original text.
func compose(first, second []Span) []Span {
	if second == nil {
		return first
	}
	if first == nil {
		return second
	}
	for i, span := range second {
		second[i] = Span{first[span.Start].Start, first[span.End-1].End}
	}
	return second
}

// RemovalMode selects the form's character removal, without resolving it.
func RemovalMode(mode int) int {
	if mode < 3 {
		return mode
	}
	if mode < 5 {
		return 0
	}
	return 1 + (mode-5)%2
}

// Readings shares escape resolution and skips duplicates within each removal
// class. Equal texts in different classes still search different forms.
func Readings(s string) iter.Seq[Reading] {
	return func(yield func(Reading) bool) {
		var seen [3][3]string
		var counts [3]int
		emit := func(text string, positions []Span, mode int) bool {
			removal := RemovalMode(mode)
			for i := 0; i < counts[removal]; i++ {
				if seen[removal][i] == text {
					return true
				}
			}
			seen[removal][counts[removal]] = text
			counts[removal]++
			return yield(Reading{text, positions, mode})
		}
		text, positions := s, []Span(nil)
		for depth := 0; depth < 3; depth++ {
			mode := 0
			if depth > 0 {
				next, resolved := resolveJSON(text)
				if resolved == nil {
					return
				}
				text, positions = next, compose(positions, resolved)
				mode = depth + 2
			}
			if !emit(text, positions, mode) {
				return
			}
			for removal := 1; removal <= 2; removal++ {
				next, removed := Normalized(text, removal)
				which := removal
				if depth > 0 {
					which = 3 + depth*2 + removal - 1
				}
				if !emit(next, compose(positions, removed), which) {
					return
				}
			}
		}
	}
}
