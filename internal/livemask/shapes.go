package livemask

import (
	"regexp"
	"strings"
)

// Each boundary uses the class of the first or last pattern element, rather
// than a single word-boundary class for the entire shape.
func shapePatterns() []struct{ pattern, first, last string } {
	return []struct{ pattern, first, last string }{
		{`gh[pousr]_[A-Za-z0-9]{36}`, `[g]`, `[A-Za-z0-9]`},
		{`github_pat_[A-Za-z0-9]{22}_[A-Za-z0-9]{59}`, `[g]`, `[A-Za-z0-9]`},
		{`glpat-[A-Za-z0-9_-]{20}`, `[g]`, `[A-Za-z0-9_-]`},
		{`xox[abprs]-[0-9]{10,13}-[0-9A-Za-z-]{10,}`, `[x]`, `[0-9A-Za-z-]`},
		{`(AKIA|ASIA)[A-Z0-9]{16}`, `[A]`, `[A-Z0-9]`},
		{`AIza[0-9A-Za-z_-]{35}`, `[A]`, `[0-9A-Za-z_-]`},
		{`(sk|rk)_live_[0-9A-Za-z]{24,}`, `[sr]`, `[0-9A-Za-z]`},
		{`npm_[A-Za-z0-9]{36}`, `[n]`, `[A-Za-z0-9]`},
		{`-----BEGIN ([A-Z]+ )?PRIVATE KEY-----`, `[-]`, `[-]`},
	}
}
func (m *Masker) discover(s string) {
	m.discoverRaw(s)
	normalizedText, _ := normalized(s, 1)
	m.discoverNormalized(normalizedText)
}
func (m *Masker) discoverRaw(s string) {
	for _, p := range shapePatterns() {
		re := regexp.MustCompile(p.pattern)
		first := regexp.MustCompile(p.first)
		last := regexp.MustCompile(p.last)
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
	for _, p := range shapePatterns() {
		pattern := strings.ReplaceAll(p.pattern, " ", "")
		re := regexp.MustCompile(pattern)
		first, last := regexp.MustCompile(p.first), regexp.MustCompile(p.last)
		for _, loc := range re.FindAllStringIndex(s, -1) {
			a, b := loc[0], loc[1]
			if a > 0 && first.MatchString(s[a-1:a]) || b < len(s) && last.MatchString(s[b:b+1]) {
				continue
			}
			m.add(s[a:b])
		}
	}
}
