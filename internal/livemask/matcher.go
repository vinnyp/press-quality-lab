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
	spelling     string
	group        *wholeGroup
	tail         string
	minimum      int
	mode         int
	extension    string
	ends, stable []int
}
type wholeKey struct {
	length int
	hash   uint64
}
type wholeGroup struct {
	lengths  []int
	patterns map[wholeKey][]searchPattern
}

func spellingHash(s string) uint64 {
	var h uint64
	for i := range len(s) {
		h = h*131 + uint64(s[i]) + 1
	}
	return h
}

type matchNode struct {
	edgeStart int32
	fail      int32
	output    int32
	edgeCount uint16
}
type matchEdge struct {
	next int32
	char byte
}
type matchOutput struct {
	index int
	next  int32
}
type patternMatcher struct {
	compare  func()
	patterns []searchPattern
	nodes    []matchNode
	edges    []matchEdge
	outputs  []matchOutput
	roots    [256]int32
}

func (p *patternMatcher) edge(node int32, char byte) int32 {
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
					var positions []int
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
							stable = sort.SearchInts(positions, stable)
						}
						if positions != nil {
							pattern.stable = append(pattern.stable, stable)
						}
					}
				}
				pattern.spelling = pattern.text
				if !partial && len(pattern.text) > 64 {
					pattern.text = pattern.text[:64]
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
	// Group whole patterns by their bounded trie seed. A seed hit performs
	// one constant-time slice hash lookup per length, rather than per value.
	groups := map[string]*wholeGroup{}
	var grouped []searchPattern
	for _, pattern := range p.patterns {
		if pattern.partial || len(pattern.spelling) <= 64 {
			grouped = append(grouped, pattern)
			continue
		}
		key := string(rune(pattern.mode)) + pattern.text
		g := groups[key]
		if g == nil {
			g = &wholeGroup{patterns: map[wholeKey][]searchPattern{}}
			groups[key] = g
			representative := pattern
			representative.group = g
			grouped = append(grouped, representative)
		}
		k := wholeKey{len(pattern.spelling), spellingHash(pattern.spelling)}
		if _, ok := g.patterns[k]; !ok {
			seen := false
			for _, length := range g.lengths {
				if length == k.length {
					seen = true
					break
				}
			}
			if !seen {
				g.lengths = append(g.lengths, k.length)
			}
		}
		g.patterns[k] = append(g.patterns[k], pattern)
	}
	p.patterns = grouped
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
			p.outputs = append(p.outputs, matchOutput{indexes[0], p.nodes[node].output})
			p.nodes[node].output = int32(len(p.outputs))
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
func (p *patternMatcher) candidates(s string) []candidate {
	if len(p.patterns) == 0 {
		return nil
	}
	var out []candidate
	for mode := 0; mode < 3; mode++ {
		text := s
		var positions []int
		if mode != 0 {
			text, positions = normalized(s, mode)
		}
		// Build prefix hashes only if a truncated seed hits and a full
		// spelling fits. Unrelated text needs no hash buffers.
		var hashes, powers []uint64

		nodes := p.nodes
		n := int32(0)
		for at := 0; at < len(text); at++ {
			c := text[at]
			// Most evidence bytes do not start any form. A fixed root table avoids
			// a map lookup (and its race-instrumentation cost) for each such byte.
			if n == 0 {
				n = p.roots[c]
				if n == 0 {
					continue
				}
			} else {
				for n != 0 && p.edge(n, c) == 0 {
					n = nodes[n].fail
				}
				n = p.edge(n, c)
			}
			for output := nodes[n].output; output != 0; output = p.outputs[output-1].next {
				pattern := p.patterns[p.outputs[output-1].index]
				if pattern.mode != mode {
					continue
				}
				start := at + 1 - len(pattern.text)
				if pattern.group != nil {
					for _, length := range pattern.group.lengths {
						if length > len(text)-start {
							continue
						}
						if hashes == nil {
							hashes = make([]uint64, len(text)+1)
							powers = make([]uint64, len(text)+1)
							powers[0] = 1
							for i := range len(text) {
								hashes[i+1] = hashes[i]*131 + uint64(text[i]) + 1
								powers[i+1] = powers[i] * 131
							}
						}
						hash := hashes[start+length] - hashes[start]*powers[length]
						for _, full := range pattern.group.patterns[wholeKey{length, hash}] {
							if p.compare != nil {
								p.compare()
							}
							if text[start:start+length] != full.spelling {
								continue
							}
							c := full.candidate
							c.start, c.end = start, start+length
							if positions != nil {
								c.start, c.end = positions[start], positions[start+length-1]+1
							}
							c.normalized = mode != 0 && c.end-c.start != length
							out = append(out, c)
						}
					}
					continue
				}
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
						if mode != 0 {
							test, _ = normalized(test, mode)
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
				} else {
					spelling = pattern.spelling
				}
				if p.compare != nil {
					p.compare()
				}
				if !strings.HasPrefix(text[start:], spelling) {
					continue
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
				candidate.normalized = mode != 0 && (originalEnd-originalStart != len(spelling))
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
