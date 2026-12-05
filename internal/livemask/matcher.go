package livemask

import (
	"sort"
	"strings"
	"unicode/utf16"
)

// Minimal partial forms locate a run. Only a hit needs extension: the number
// of search patterns is linear in the secret length, rather than quadratic.
// Aho-Corasick failure links scan each text once per normalization mode.
type searchPattern struct {
	candidate
	text         string
	tail         string
	minimum      int
	mode         int
	extension    string
	ends, stable []int
}
type matchNode struct {
	edges  map[byte]int
	fail   int
	output []int
}
type patternMatcher struct {
	patterns []searchPattern
	nodes    [3][]matchNode
	roots    [3][256]int
}

func (m *Masker) buildMatcher() *patternMatcher {
	p := &patternMatcher{}
	add := func(v, user *value, raw, tail string, minimum int, partial bool) {
		for _, f := range EncodeForms(raw) {
			if user != nil && (f.kind < 1 || f.kind > 4) {
				continue
			}
			seed := f.Text
			if partial && f.kind >= 1 && f.kind <= 4 {
				// Padding and the last incomplete sextet depend on the run's end.
				start := 0
				if f.offset != 0 {
					start = (8*(f.offset-1) + 5) / 6
				}
				end := 8*(len(raw)+max(0, f.offset-1))/6 - start
				seed = seed[:min(len(seed), end)]
			}
			for mode := 0; mode < 3; mode++ {
				if mode == 2 && (f.kind < 1 || f.kind > 4) {
					continue
				}
				text := seed
				if mode == 1 {
					text, _ = normalized(text, 1)
				}
				if text == "" {
					continue
				}
				pattern := searchPattern{candidate: candidate{v: v, user: user, f: f, partial: partial, matched: raw}, text: text, tail: tail, minimum: minimum, mode: mode}
				if partial {
					pattern.ends = []int{0}
					for i := range tail {
						if i > 0 {
							pattern.ends = append(pattern.ends, i)
						}
					}
					pattern.ends = append(pattern.ends, len(tail))
					full := specificForm(tail, f)
					var positions []int
					pattern.extension = full
					if mode == 1 {
						pattern.extension, positions = normalized(full, 1)
					}
					count := 0
					for i, end := range pattern.ends {
						if f.kind >= 1 && f.kind <= 4 {
							offset := max(0, f.offset-1)
							count = 8 * (end + offset) / 6
							if f.offset != 0 {
								count -= (8*offset + 5) / 6
							}
							count = max(0, count)
						} else if i > 0 {
							count += formLength(tail[pattern.ends[i-1]:end], f.kind)
						}
						stable := min(count, len(full))
						if positions != nil {
							stable = sort.SearchInts(positions, stable)
						}
						pattern.stable = append(pattern.stable, stable)
					}
				}
				p.patterns = append(p.patterns, pattern)
			}
		}
	}
	for _, v := range m.values {
		if v.patterns != nil {
			p.patterns = append(p.patterns, v.patterns...)
			continue
		}
		before := len(p.patterns)
		add(v, nil, v.text, "", 0, false)
		for _, run := range v.runs {
			add(v, nil, run.tail[:run.minimum], run.tail, run.minimum, true)
		}
		v.patterns = append([]searchPattern(nil), p.patterns[before:]...)
	}
	for i := range m.pairs {
		pair := &m.pairs[i]
		if pair.patterns != nil {
			p.patterns = append(p.patterns, pair.patterns...)
			continue
		}
		before := len(p.patterns)
		add(pair.secret, pair.user, pair.user.text+":"+pair.secret.text, "", 0, false)
		pair.patterns = append([]searchPattern(nil), p.patterns[before:]...)
	}
	for mode := 0; mode < 3; mode++ {
		nodes := []matchNode{{edges: map[byte]int{}}}
		for index, pattern := range p.patterns {
			if pattern.mode != mode {
				continue
			}
			n := 0
			for i := 0; i < len(pattern.text); i++ {
				c := pattern.text[i]
				next, ok := nodes[n].edges[c]
				if !ok {
					next = len(nodes)
					nodes = append(nodes, matchNode{edges: map[byte]int{}})
					nodes[n].edges[c] = next
				}
				n = next
			}
			nodes[n].output = append(nodes[n].output, index)
		}
		queue := make([]int, 0, len(nodes))
		for _, n := range nodes[0].edges {
			queue = append(queue, n)
		}
		for head := 0; head < len(queue); head++ {
			n := queue[head]
			for c, child := range nodes[n].edges {
				queue = append(queue, child)
				failure := nodes[n].fail
				for failure != 0 && nodes[failure].edges[c] == 0 {
					failure = nodes[failure].fail
				}
				if next := nodes[failure].edges[c]; next != child {
					nodes[child].fail = next
				}
				nodes[child].output = append(nodes[child].output, nodes[nodes[child].fail].output...)
			}
		}
		p.nodes[mode] = nodes
		for c, next := range nodes[0].edges {
			p.roots[mode][c] = next
		}
	}
	return p
}
func (p *patternMatcher) candidates(s string) []candidate {
	var out []candidate
	for mode := 0; mode < 3; mode++ {
		text := s
		var positions []int
		if mode != 0 {
			text, positions = normalized(s, mode)
		}
		nodes := p.nodes[mode]
		n := 0
		for at := 0; at < len(text); at++ {
			c := text[at]
			// Most evidence bytes do not start any form. A fixed root table avoids
			// a map lookup (and its race-instrumentation cost) for each such byte.
			if n == 0 {
				n = p.roots[mode][c]
				if n == 0 {
					continue
				}
			} else {
				for n != 0 && nodes[n].edges[c] == 0 {
					n = nodes[n].fail
				}
				n = nodes[n].edges[c]
			}
			for _, index := range nodes[n].output {
				pattern := p.patterns[index]
				start := at + 1 - len(pattern.text)
				f := pattern.f
				raw := pattern.matched
				spelling := f.Text
				if pattern.tail != "" {
					// Choose the longest actual closed-list form at this start. Shorter
					// candidates with the same start and precedence can never win.
					found := false
					ends := pattern.ends
					lo, hi := 0, len(ends)
					for lo+1 < hi {
						mid := (lo + hi) / 2
						if strings.HasPrefix(text[start:], pattern.extension[:pattern.stable[mid]]) {
							lo = mid
						} else {
							hi = mid
						}
					}

					for j := lo; j >= 0 && ends[j] >= pattern.minimum; j-- {
						test := specificForm(pattern.tail[:ends[j]], f)
						if mode == 1 {
							test, _ = normalized(test, 1)
						}
						if strings.HasPrefix(text[start:], test) {
							raw = pattern.tail[:ends[j]]
							f.Text = specificForm(raw, f)
							spelling = test
							found = true
							break
						}
					}
					if !found {
						continue
					}
				} else if mode == 1 {
					spelling, _ = normalized(spelling, 1)
				}
				end := start + len(spelling)
				originalStart, originalEnd := start, end
				if positions != nil {
					originalStart = positions[start]
					originalEnd = positions[end-1] + 1
				}
				candidate := pattern.candidate
				candidate.start, candidate.end = originalStart, originalEnd
				candidate.f, candidate.matched = f, raw
				candidate.normalized = mode != 0 && (originalEnd-originalStart != len(spelling) || spelling != f.Text)
				out = append(out, candidate)
			}
		}
	}
	return out
}

func specificForm(raw string, f Form) string {
	if f.offset == 0 {
		return encode(raw, f.kind)
	}
	offset := f.offset - 1
	text := b64(f.kind).EncodeToString(append(append(make([]byte, offset), []byte(raw)...), 0, 0))
	return text[(8*offset+5)/6 : 8*(offset+len(raw))/6]
}

// Lengths of independently encoded rune prefixes, without allocating their forms.
func formLength(s string, kind int) int {
	switch kind {
	case 0:
		return len(s)
	case 5, 6:
		return 2 * len(s)
	case 7, 8:
		return 3 * len(s)
	case 9, 10, 11, 12:
		n := 0
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", rune(c)) || kind >= 11 && c == ' ' {
				n++
			} else {
				n += 3
			}
		}
		return n
	case 13, 14:
		n := 0
		for _, r := range s {
			n += 6 * utf16.RuneLen(r)
		}
		return n
	case 15:
		return len(s) + strings.Count(s, "/")
	}
	return len(s)
}
