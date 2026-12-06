package livemask

import "sort"

// StreamSpans reports complete matches in raw byte coordinates and the longest
// enumerated form. Normalized matches can span arbitrarily many removed bytes.
func (m *Masker) StreamSpans(text string) ([]Span, int) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(text)
	matches := m.candidates(text)
	if m.learnedEnd {
		matches = append(matches, m.shapeCandidates(text)...)
	}
	sort.SliceStable(matches, func(i, j int) bool { return better(matches[i], matches[j]) })
	var spans []Span
	cursor := 0
	for _, c := range matches {
		if c.start < cursor {
			continue
		}
		spans = append(spans, Span{Start: c.start, End: c.end})
		cursor = c.end
	}
	return spans, m.longest
}
