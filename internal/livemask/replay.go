package livemask

import (
	"sort"
	"strings"
)

// Replay creates a replacement policy for QL56. Missing bad-key arms reserve
// an ordinal without registering a spelling that could match traffic.
func Replay(credentials []Credential) *Masker {
	m := &Masker{next: 1}
	for _, c := range credentials {
		if c.Value == "" {
			m.next++
		} else {
			m.seed(c.Value)
		}
	}
	for _, c := range credentials {
		if !c.Secret {
			continue
		}
		if len(c.Bad) == 0 {
			m.next++
		} else {
			for _, s := range c.Bad {
				m.seed(s)
			}
		}
	}
	m.addCredentials(credentials, false)
	return m
}

// ReplayText replaces only registered placed values, without learning shapes
// or retaining traffic. It uses the same occurrence resolution as recordings.
func (m *Masker) ReplayText(text string) string {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	out, _ := m.transform(text, false)
	return out
}

// ReplacePerGrade replaces occurrences in QL23's forms by QL14's literal
// placeholder. Per-grade values are never secret shapes or partial secrets.
func ReplacePerGrade(text string, values []string) string {
	m := New(nil, nil)
	for _, s := range values {
		m.seed(s)
	}
	matches := m.candidates(text)
	sort.SliceStable(matches, func(i, j int) bool { return better(matches[i], matches[j]) })
	var out strings.Builder
	cursor := 0
	for _, c := range matches {
		if c.start < cursor {
			continue
		}
		out.WriteString(text[cursor:c.start])
		out.WriteString("{PER_GRADE}")
		cursor = c.end
	}
	out.WriteString(text[cursor:])
	return out.String()
}
