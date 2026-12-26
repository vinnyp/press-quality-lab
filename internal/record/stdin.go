package record

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// stdinParts includes the exact declaration and each line trimmed by QL23's
// six whitespace characters. Empty parts do not count as short parts.
func stdinParts(input string) []string {
	parts := []string{input}
	for _, line := range strings.Split(input, "\n") {
		parts = append(parts, strings.Trim(line, " \t\r\n\f\v"))
	}
	return parts
}

// AddStdin installs only QE18's literal and JSON-string forms, not the broader
// encoding list used for declared environment values.
func (m *Masker) AddStdin(input string) {
	escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t", "\b", "\\b", "\f", "\\f")
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, part := range stdinParts(input) {
		if len(part) < 8 {
			continue
		}
		encoded := escape.Replace(part)
		for _, form := range []string{part, encoded, strings.ReplaceAll(encoded, "/", "\\/")} {
			m.forms = append(m.forms, replacement{from: form, to: strings.Repeat("*", utf8.RuneCountInString(form))})
		}
	}
	m.reindexLocked()
}

func (m *Masker) reindexLocked() {
	sort.SliceStable(m.forms, func(i, j int) bool { return len(m.forms[i].from) > len(m.forms[j].from) })
	m.index = [256][]replacement{}
	for _, r := range m.forms {
		m.index[r.from[0]] = append(m.index[r.from[0]], r)
	}
}

// ListedStdin lists declared commands in file order, with an implicit bare
// command first. No text from the declaration is retained in this list.
func ListedStdin(sub Object) Array {
	commands := array(sub["commands"])
	bare := false
	for _, raw := range commands {
		if len(array(object(raw)["words"])) == 0 {
			bare = true
		}
	}
	if !bare {
		commands = append(Array{Object{"words": Array{}}}, commands...)
	}
	out := Array{}
	for _, raw := range commands {
		words := array(object(raw)["words"])
		input := plan.StandardInput(sub, words)
		if input == "" {
			continue
		}
		short := false
		for _, part := range stdinParts(input) {
			if len(part) > 0 && len(part) < 8 {
				short = true
			}
		}
		out = append(out, Object{"words": words, "bytes": listedNumber(len(input)), "short_part": short})
	}
	return out
}
