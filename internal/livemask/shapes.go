package livemask

import (
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Each boundary uses the class of the first or last pattern element, rather
// than a single word-boundary class for the entire shape.
type shapeSpec struct {
	pattern, first, last string
	required             []string
}

func shapePatterns() []shapeSpec {
	return []shapeSpec{
		{`gh[pousr]_[A-Za-z0-9]{36}`, `[g]`, `[A-Za-z0-9]`, nil},
		{`github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}`, `[g]`, `[A-Za-z0-9]`, nil},
		{`glpat-[A-Za-z0-9_-]{20}`, `[g]`, `[A-Za-z0-9_-]`, nil},
		{`xox[abprs]-[0-9]{10,13}-[0-9A-Za-z-]{10,}`, `[x]`, `[0-9A-Za-z-]`, nil},
		{`(AKIA|ASIA)[A-Z0-9]{16}`, `[A]`, `[A-Z0-9]`, nil},
		{`AIza[0-9A-Za-z_-]{35}`, `[A]`, `[0-9A-Za-z_-]`, nil},
		{`(sk|rk)_live_[0-9A-Za-z]{24,}`, `[sr]`, `[0-9A-Za-z]`, []string{"sk_live_", "rk_live_"}},
		{`npm_[A-Za-z0-9]{36}`, `[n]`, `[A-Za-z0-9]`, nil},
		{`-----BEGIN ([A-Z]+ )?PRIVATE KEY-----`, `[-]`, `[-]`, nil},
	}
}

type compiledShape struct {
	re, normalized, first, last *regexp.Regexp
	required                    []string
}

var shapesOnce sync.Once
var compiledShapes []compiledShape

func shapes() []compiledShape {
	shapesOnce.Do(func() {
		for _, p := range shapePatterns() {
			compiledShapes = append(compiledShapes, compiledShape{regexp.MustCompile(p.pattern), regexp.MustCompile(strings.ReplaceAll(p.pattern, " ", "")), regexp.MustCompile(p.first), regexp.MustCompile(p.last), p.required})
		}
	})
	return compiledShapes
}
func (m *Masker) discover(s string) {
	if m.fullOnly {
		return
	}
	if m.learnedEnd {
		return
	}
	if m.learnedLimitCount > 0 {
		matches := m.shapeCandidates(s)
		sort.SliceStable(matches, func(i, j int) bool { return matches[i].start < matches[j].start })
		for _, c := range matches {
			if m.learnedEnd {
				break
			}
			m.add(c.v.text)
		}
		return
	}
	for reading := range readings(s) {
		if reading.Mode != 0 && reading.Mode != 1 {
			continue
		}
		if reading.Mode == 1 {
			m.discoverNormalized(reading.Text)
		} else {
			m.discoverRaw(reading.Text)
		}
	}
}
func (m *Masker) discoverRaw(s string) {
	for _, p := range shapes() {
		if !p.possible(s) {
			continue
		}
		re, first, last := p.re, p.first, p.last
		for _, loc := range re.FindAllStringIndex(s, -1) {
			a, b := loc[0], loc[1]
			if a > 0 && first.MatchString(s[a-1:a]) || b < len(s) && last.MatchString(s[b:b+1]) {
				continue
			}
			m.add(s[a:b])
		}
	}
}

func (m *Masker) discoverNormalized(s string) {
	for _, p := range shapes() {
		if !p.possible(s) {
			continue
		}
		re, first, last := p.normalized, p.first, p.last
		for _, loc := range re.FindAllStringIndex(s, -1) {
			a, b := loc[0], loc[1]
			if a > 0 && first.MatchString(s[a-1:a]) || b < len(s) && last.MatchString(s[b:b+1]) {
				continue
			}
			m.add(s[a:b])
		}
	}
}

// Alternations without a common literal prefix otherwise scan every byte.
func (p compiledShape) possible(s string) bool {
	if len(p.required) == 0 {
		return true
	}
	for _, prefix := range p.required {
		if strings.Contains(s, prefix) {
			return true
		}
	}
	return false
}

// Fresh shape spellings remain masked after the learning budget is exhausted.
// These matches never expand into encoded forms or enter the pattern trie.
func (m *Masker) shapeCandidates(s string) []candidate {
	var out []candidate
	ephemeral := m.finalShapes
	if ephemeral == nil {
		ephemeral = map[string]*value{}
	}
	for reading := range readings(s) {
		mode := reading.Mode
		if mode != 0 && mode != 1 {
			continue
		}
		text, positions := reading.Text, reading.Positions
		for _, p := range shapes() {
			if !p.possible(text) {
				continue
			}
			re := p.re
			if mode == 1 {
				re = p.normalized
			}
			for _, loc := range re.FindAllStringIndex(text, -1) {
				a, b := loc[0], loc[1]
				if a > 0 && p.first.MatchString(text[a-1:a]) || b < len(text) && p.last.MatchString(text[b:b+1]) {
					continue
				}
				raw := text[a:b]
				v := m.byValue[raw]
				if v == nil {
					v = ephemeral[raw]
					if v == nil {
						v = &value{text: raw}
						ephemeral[raw] = v
					}
				}
				if positions != nil {
					a, b = positions[a].Start, positions[b-1].End
				}
				out = append(out, candidate{v: v, start: a, end: b, matched: raw, normalized: mode != 0, f: Form{Text: raw}})
			}
		}
	}
	return out
}

// LearnFrameText learns shape values from a crossing frame's request line and
// header sections whole. Only body shape discovery stops at the learned bound.
func (m *Masker) LearnFrameText(text string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	for reading := range readings(text) {
		if reading.Mode != 0 && reading.Mode != 1 {
			continue
		}
		if reading.Mode == 1 {
			m.discoverNormalized(reading.Text)
		} else {
			m.discoverRaw(reading.Text)
		}
	}
}

// LearnBody merges declared parts and shapes in their original body order.
// The value reaching the bound is learned; subsequent values are not.
func (m *Masker) LearnBody(raw string, locations []Location) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.learnedEnd {
		return
	}
	matches := m.shapeCandidates(raw)
	for _, location := range locations {
		if m.globalLocation(location.Value) {
			matches = append(matches, candidate{start: location.Start, v: &value{text: location.Value}})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].start < matches[j].start })
	for _, c := range matches {
		if m.learnedEnd {
			break
		}
		m.add(c.v.text)
	}
}

// ConfirmText masks and scans a transient field without retaining it or
// assigning recording ordinals. The caller has already learned the frame.
func (m *Masker) ConfirmText(raw string) bool {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.next
	ordinals := map[*value]int{}
	for _, v := range m.values {
		ordinals[v] = v.ordinal
	}
	for _, v := range m.rawValues {
		ordinals[v] = v.ordinal
	}
	for _, v := range m.locationValues {
		ordinals[v] = v.ordinal
	}
	defer func() {
		m.next = next
		for v, n := range ordinals {
			v.ordinal = n
		}
	}()
	text, spans := m.transform(raw, false)
	return m.visitScanCandidates(text, func(c candidate) bool {
		covered := false
		for _, span := range spans {
			if c.start >= span.Start && c.end <= span.End {
				covered = true
				break
			}
		}
		return !covered
	})
}
