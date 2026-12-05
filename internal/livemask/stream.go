package livemask

import "sort"

// StreamSpans reports complete matches in raw byte coordinates and the longest
// enumerated form. Normalized matches can span arbitrarily many removed bytes.
func (m *Masker) StreamSpans(text string) ([]Span, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(text)
	matches := m.candidates(text)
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
	longest := 0
	measure := func(raw string, composite bool) {
		for _, f := range EncodeForms(raw) {
			if !composite || f.kind >= 1 && f.kind <= 4 {
				longest = max(longest, len(f.Text))
			}
		}
	}
	for _, v := range m.values {
		measure(v.text, false)
	}
	for _, p := range m.pairs {
		measure(p.user.text+":"+p.secret.text, true)
	}
	return spans, longest
}
