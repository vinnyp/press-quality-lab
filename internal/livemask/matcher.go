package livemask

import (
	"github.com/vinnyp/press-quality-lab/internal/credentialtext"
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
	spelling     string
	tail         string
	minimum      int
	mode         int
	extension    string
	ends, stable []int
}

type matchNode struct {
	edgeStart int32
	fail      int32
	output    int32
	edgeCount uint16
	whole     [3]int32
	partial   int32
}
type matchEdge struct {
	next int32
	char byte
}
type matchOutput struct {
	index       int
	next        int32
	partialNext int32
}
type patternMatcher struct {
	work     func()
	compare  func()
	patterns []searchPattern
	nodes    []matchNode
	edges    []matchEdge
	outputs  []matchOutput
	roots    [256]int32
}

func (p *patternMatcher) edge(node int32, char byte) int32 {
	if p.work != nil {
		p.work()
	}
	n := p.nodes[node]
	edges := p.edges[int(n.edgeStart) : int(n.edgeStart)+int(n.edgeCount)]
	i := sort.Search(len(edges), func(i int) bool { return edges[i].char >= char })
	if i < len(edges) && edges[i].char == char {
		return edges[i].next
	}
	return 0
}

func (m *Masker) buildMatcher() *patternMatcher {
	p := &patternMatcher{}
	add := func(v, user *value, raw, tail string, minimum int, partial bool) {
		var ends []int
		if partial {
			ends = []int{0}
			for i := range tail {
				if i > 0 {
					ends = append(ends, i)
				}
			}
			ends = append(ends, len(tail))
		}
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
				if mode != 0 {
					text, _ = normalized(text, mode)
				}
				if text == "" {
					continue
				}
				pattern := searchPattern{candidate: candidate{v: v, user: user, f: f, partial: partial, matched: raw}, text: text, tail: tail, minimum: minimum, mode: mode}
				if partial {
					pattern.ends = ends
					full := specificForm(tail, f)
					var positions []Span
					pattern.extension = full
					if mode != 0 {
						pattern.extension, positions = normalized(full, mode)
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
							stable = sort.Search(len(positions), func(i int) bool { return positions[i].Start >= stable })
						}
						if positions != nil {
							pattern.stable = append(pattern.stable, stable)
						}
					}
				}
				pattern.spelling = pattern.text
				// Reverse bytes, not runes: the matching coordinates are UTF-8 bytes.
				reversed := []byte(pattern.text)
				for a, b := 0, len(reversed)-1; a < b; a, b = a+1, b-1 {
					reversed[a], reversed[b] = reversed[b], reversed[a]
				}
				pattern.text = string(reversed)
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
	indices := make([]int, len(p.patterns))
	for i := range indices {
		indices[i] = i
	}
	sort.Slice(indices, func(i, j int) bool { return p.patterns[indices[i]].text < p.patterns[indices[j]].text })
	count := 1
	previous := ""
	for _, i := range indices {
		text := p.patterns[i].text
		common := 0
		for common < min(len(previous), len(text)) && previous[common] == text[common] {
			common++
		}
		count += len(text) - common
		previous = text
	}
	p.nodes = make([]matchNode, 1, count)
	p.edges = make([]matchEdge, 0, count-1)
	var build func(int32, []int, int)
	build = func(node int32, indexes []int, depth int) {
		for len(indexes) > 0 && len(p.patterns[indexes[0]].text) == depth {
			p.outputs = append(p.outputs, matchOutput{index: indexes[0], next: p.nodes[node].output})
			p.nodes[node].output = int32(len(p.outputs))
			pattern := p.patterns[indexes[0]]
			if pattern.partial {
				p.outputs[len(p.outputs)-1].partialNext = p.nodes[node].partial
				p.nodes[node].partial = int32(len(p.outputs))
			} else {
				p.nodes[node].whole[pattern.mode] = node
			}
			indexes = indexes[1:]
		}
		var edges []matchEdge
		for len(indexes) > 0 {
			c := p.patterns[indexes[0]].text[depth]
			end := 1
			for end < len(indexes) && p.patterns[indexes[end]].text[depth] == c {
				end++
			}
			child := int32(len(p.nodes))
			p.nodes = append(p.nodes, matchNode{})
			build(child, indexes[:end], depth+1)
			edges = append(edges, matchEdge{child, c})
			indexes = indexes[end:]
		}
		p.nodes[node].edgeStart = int32(len(p.edges))
		p.nodes[node].edgeCount = uint16(len(edges))
		p.edges = append(p.edges, edges...)
	}
	build(0, indices, 0)
	queue := make([]int32, 0, len(p.nodes))
	root := p.nodes[0]
	for _, e := range p.edges[int(root.edgeStart) : int(root.edgeStart)+int(root.edgeCount)] {
		queue = append(queue, e.next)
		p.roots[e.char] = e.next
	}
	for head := 0; head < len(queue); head++ {
		node := queue[head]
		n := p.nodes[node]
		for _, e := range p.edges[int(n.edgeStart) : int(n.edgeStart)+int(n.edgeCount)] {
			c, child := e.char, e.next
			queue = append(queue, child)
			failure := p.nodes[node].fail
			for failure != 0 && p.edge(failure, c) == 0 {
				failure = p.nodes[failure].fail
			}
			if next := p.edge(failure, c); next != child {
				p.nodes[child].fail = next
			}

			failed := p.nodes[p.nodes[child].fail]
			for mode := range 3 {
				if p.nodes[child].whole[mode] == 0 {
					p.nodes[child].whole[mode] = failed.whole[mode]
				}
			}
			if p.nodes[child].partial == 0 {
				p.nodes[child].partial = failed.partial
			} else {
				last := p.nodes[child].partial
				for p.outputs[last-1].partialNext != 0 {
					last = p.outputs[last-1].partialNext
				}
				p.outputs[last-1].partialNext = failed.partial
			}
			inherited := p.nodes[p.nodes[child].fail].output
			if p.nodes[child].output == 0 {
				p.nodes[child].output = inherited
			} else {
				last := p.nodes[child].output
				for p.outputs[last-1].next != 0 {
					last = p.outputs[last-1].next
				}
				p.outputs[last-1].next = inherited
			}
		}
	}

	return p
}

// Complete whole spellings are indexed, so a near match never causes a
// second byte walk. Reading backwards makes the failure chain enumerate
// matches at one start, longest first. Masking needs only the best of these;
// scans retain the chain because an exemption can depend on value identity.
func (p *patternMatcher) candidates(s string) []candidate {
	return p.filteredCandidates(s, nil)
}

func (p *patternMatcher) filteredCandidates(s string, segments []Span) []candidate {
	var out []candidate
	p.visit(s, false, segments, func(c candidate) bool {
		out = append(out, c)
		return false
	})
	return out
}

func (p *patternMatcher) visit(s string, all bool, segments []Span, report func(candidate) bool) bool {
	if len(p.patterns) == 0 {
		return false
	}
	// Keep equal-length identities: earlier replacements can assign ordinals
	// that change the winning identity later in this very text.
	best := make(map[[2]int32][]int)
	for reading := range readings(s) {
		text, positions := reading.Text, reading.Positions
		patternMode := credentialtext.RemovalMode(reading.Mode)
		makeCandidate := func(index, start int) (candidate, bool) {
			pattern := p.patterns[index]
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
					if strings.HasPrefix(text[start:], pattern.extension[:pattern.stableAt(mid)]) {
						lo = mid
					} else {
						hi = mid
					}
				}

				for j := lo; j >= 0 && ends[j] >= pattern.minimum; j-- {
					test := specificForm(pattern.tail[:ends[j]], f)
					if patternMode != 0 {
						test, _ = normalized(test, patternMode)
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
					return candidate{}, false
				}
			} else {
				spelling = pattern.spelling
			}
			end := start + len(spelling)
			if pattern.partial && !strings.HasPrefix(text[start:], spelling) {
				return candidate{}, false
			}
			c := pattern.candidate
			c.start, c.end = start, end
			if positions != nil {
				c.start, c.end = positions[start].Start, positions[end-1].End
			}
			c.f, c.matched = f, raw
			// Every resolution or removal strictly shortens its input.
			// Compare lengths rather than re-reading a potentially long value
			// at every matching position.
			c.normalized = c.end-c.start != len(spelling) || len(spelling) != len(f.Text)
			return c, true
		}
		segment := len(segments) - 1
		emit := func(c candidate) bool {
			if segments != nil && (segment < 0 || c.end > segments[segment].End) {
				return false
			}
			if p.compare != nil {
				p.compare()
			}
			return report(c)
		}
		n := int32(0)
		previousSegment := segment
		for at := len(text) - 1; at >= 0; at-- {
			// Normalize the whole original text first. Resetting at declared
			// locations then prevents a match crossing them, even when the
			// location consists entirely of removed whitespace or ANSI bytes.
			if segments != nil {
				original := at
				if positions != nil {
					original = positions[at].Start
				}
				for segment >= 0 && original < segments[segment].Start {
					segment--
				}
				if segment < 0 {
					break
				}
				if segment != previousSegment {
					n = 0
					previousSegment = segment
				}
				if original >= segments[segment].End {
					n = 0
					continue
				}
			}
			c := text[at]
			if n == 0 {
				if p.work != nil {
					p.work()
				}
				n = p.roots[c]
			} else {
				next := p.edge(n, c)
				for n != 0 && next == 0 {
					n = p.nodes[n].fail
					next = p.edge(n, c)
				}
				n = next
			}
			if n == 0 {
				continue
			}

			if all {
				for output := p.nodes[n].output; output != 0; output = p.outputs[output-1].next {
					index := p.outputs[output-1].index
					pattern := p.patterns[index]
					if pattern.mode != patternMode || pattern.partial {
						continue
					}
					if p.work != nil {
						p.work()
					}
					candidate, ok := makeCandidate(index, at)
					if ok && emit(candidate) {
						return true
					}
				}
			} else if terminal := p.nodes[n].whole[patternMode]; terminal != 0 {
				cacheKey := [2]int32{terminal, int32(patternMode)}

				indices, exists := best[cacheKey]
				if !exists {
					length := -1
					identities := map[[2]*value]int{}
					for output := p.nodes[terminal].output; output != 0; output = p.outputs[output-1].next {
						i := p.outputs[output-1].index
						pattern := p.patterns[i]
						if pattern.mode != patternMode || pattern.partial {
							continue
						}
						if len(pattern.text) < length {
							break
						}
						if p.work != nil {
							p.work()
						}
						length = len(pattern.text)
						identity := [2]*value{pattern.v, pattern.user}
						if slot, exists := identities[identity]; exists {
							if better(pattern.candidate, p.patterns[indices[slot]].candidate) {
								indices[slot] = i
							}
						} else {
							identities[identity] = len(indices)
							indices = append(indices, i)
						}
					}
					best[cacheKey] = indices
				}
				for _, index := range indices {
					candidate, ok := makeCandidate(index, at)
					if ok && emit(candidate) {
						return true
					}
				}
			}
			for output := p.nodes[n].partial; output != 0; output = p.outputs[output-1].partialNext {
				index := p.outputs[output-1].index
				if p.patterns[index].mode != patternMode {
					continue
				}
				if p.work != nil {
					p.work()
				}
				candidate, ok := makeCandidate(index, at)
				if ok && emit(candidate) {
					return true
				}
			}

		}
	}
	return false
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

func (p searchPattern) stableAt(i int) int {
	if p.stable != nil {
		return p.stable[i]
	}
	end := p.ends[i]
	if p.f.kind >= 1 && p.f.kind <= 4 {
		offset := max(0, p.f.offset-1)
		count := 8 * (end + offset) / 6
		if p.f.offset != 0 {
			count -= (8*offset + 5) / 6
		}
		return min(max(0, count), len(p.extension))
	}
	return min(formLength(p.tail[:end], p.f.kind), len(p.extension))
}
