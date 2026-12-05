package livemask

import (
	"regexp"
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
	m.discoverRaw(s)
	normalizedText, _ := normalized(s, 1)
	m.discoverNormalized(normalizedText)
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
