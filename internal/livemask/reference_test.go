// Reference enumeration from d0e1fb6a, retained independently of the optimized matcher.
package livemask

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"
)

// referenceCredential is a placed referenceValue with the information needed to count partial
// runs. Bad contains canary bad keys even when their arm will not run. Extra
// contains other placed canaries, including replay and closed-port canaries.
type referenceCredential struct {
	Value            string
	Bad, Extra       []string
	Secret           bool
	Prefix, Alphabet string
}

// Cache only independently enumerated spellings. Searching, precedence and
// replacement remain the historical reference operations.
type referenceValue struct {
	forms   map[string][]referenceForm
	text    string
	ordinal int
	runs    []string
}

// referenceMasker collects the grade's values and texts, then resolves ordinals in a
// single final pass. Call Collect in exchange/refusal arrival order: target,
// request header names and values, request body, response headers, response body.
// Non-kept evidence can teach values, but must not be collected for ordinals.
// Methods serialize access; the caller determines the order of concurrent input.
type referenceBasicPair struct{ user, secret *referenceValue }

type referenceMasker struct {
	pairs    []referenceBasicPair
	mu       sync.Mutex
	values   []*referenceValue
	texts    []referenceText
	next     int
	seedNext int
	final    bool
}

// referenceLocation identifies a declared credential interval in its original field.
// JSON replaces its entire JSON referenceValue with a mask written as a JSON string.
type referenceLocation struct {
	Start, End int
	Value      string
	JSON       bool
}

// referenceText is one stored field. Whole is its decoded credential referenceValue when Force
// is set. Prefix/Suffix preserve syntax around a whole location. Placeholder
// is reserved for the generated pqlheader marker, which consumes no ordinal.
type referenceText struct {
	Placeholder    bool
	Locations      []referenceLocation
	Raw            string
	Whole          string
	Force          bool
	Prefix, Suffix string
	JSON           bool
}

// referenceResult contains only the texts the masker read, for scan-confirm before keep.
// Written marks generated masks, including encoded masks, in each output.
type referenceResult struct {
	Texts   []string
	Written [][]referenceSpan
}

// referenceSpan uses byte offsets into one text; it never crosses stored fields.
type referenceSpan struct{ Start, End int }

func referenceNew(credentials []referenceCredential, environment []string) *referenceMasker {
	m := &referenceMasker{next: 1}
	for _, c := range credentials {
		if c.Value == "" {
			m.next++
		} else {
			m.seed(c.Value)
		}
	}
	for _, c := range credentials {
		if c.Secret && len(c.Bad) == 0 {
			m.next++
		}
		for _, v := range c.Bad {
			m.seed(v)
		}
	}
	for _, c := range credentials {
		for _, s := range append(append([]string{c.Value}, c.Bad...), c.Extra...) {
			v := m.add(s)
			if c.Secret && v != nil {
				v.runs = append(v.runs, referencePartialRuns(s, c.Prefix, c.Alphabet)...)
			}
		}
	}
	for _, s := range environment {
		if len(s) >= 8 {
			m.add(s)
		}
	}
	return m
}
func (m *referenceMasker) add(s string) *referenceValue {
	if s == "" {
		return nil
	}
	for _, v := range m.values {
		if v.text == s {
			return v
		}
	}
	v := &referenceValue{text: s}
	m.values = append(m.values, v)
	return v
}
func (m *referenceMasker) number(v *referenceValue) {
	if v.ordinal == 0 {
		v.ordinal = m.next
		m.next++
	}
}
func (m *referenceMasker) seed(s string) {
	if v := m.add(s); v != nil {
		m.number(v)
	}
}
func referenceToken(v *referenceValue) string { return fmt.Sprintf("pqlmasked%08x", v.ordinal) }

// AddValue learns a foreign or response-issued credential at any length.
// It remains legal after Finalize for immediate live output, but collected
// artifacts must be finalized again so earlier texts see the new referenceValue.
func (m *referenceMasker) AddValue(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.add(s)
	m.final = false
}

// AddSecret learns an additional placed secret and its partial runs.
func (m *referenceMasker) AddSecret(s, prefix, referenceAlphabet string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v := m.add(s); v != nil {
		v.runs = append(v.runs, referencePartialRuns(s, prefix, referenceAlphabet)...)
	}
	m.final = false
}

// Collect copies one text and returns its index in Finalize's result.
func (m *referenceMasker) Collect(t referenceText) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.Force {
		m.add(t.Whole)
	}
	for _, loc := range t.Locations {
		m.add(loc.Value)
	}
	if !t.Placeholder {
		m.discover(t.Raw)
	}
	t.Locations = append([]referenceLocation(nil), t.Locations...)
	m.texts = append(m.texts, t)
	m.final = false
	return len(m.texts) - 1
}

// AddBasic registers the not-secret part paired with each whole placed secret,
// including supplied, bad-key, replay and closed-port canaries. Partial runs
// are deliberately excluded from the pairing.
func (m *referenceMasker) AddBasic(user string, secrets ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.add(user)
	if u == nil {
		return
	}
	for _, secret := range secrets {
		if p := m.add(secret); p != nil {
			m.pairs = append(m.pairs, referenceBasicPair{u, p})
		}
	}
	m.final = false
}

func referencePartialRuns(s, prefix, referenceAlphabet string) []string {
	r := []rune(s)
	first := utf8.RuneCountInString(prefix)
	if first > len(r) {
		return nil
	}
	bits := 0.0
	switch referenceAlphabet {
	case "alnum":
		bits = math.Log2(62)
	case "alnum-lower":
		bits = math.Log2(36)
	case "hex-lower", "hex-upper":
		bits = 4
	case "base64url", "base64", "printable":
		bits = 6
	case "digits":
		bits = math.Log2(10)
	}
	if referenceAlphabet == "printable" {
		for i := first; i < len(r); i++ {
			if r[i] == '.' {
				first = i + 1
			}
		}
	}
	var out []string
	for i := 0; i < len(r); i++ {
		for j := i + 16; j <= len(r); j++ {
			if float64(max(0, j-max(i, first)))*bits >= 64 && (i != 0 || j != len(r)) {
				out = append(out, string(r[i:j]))
			}
		}
	}
	return out
}

type referenceCandidate struct {
	start, end                   int
	v                            *referenceValue
	f                            referenceForm
	partial, referenceNormalized bool
	forced, json                 bool
	matched                      string
	user                         *referenceValue
}

func referenceNormalized(s string, mode int) (string, []Span) {
	if mode >= 3 {
		base, removal := mode, 0
		if mode >= 5 {
			base = 3
			if mode >= 7 {
				base = 4
			}
			removal = 1 + (mode-5)%2
		}
		text, spans := referenceResolveJSON(s)
		if base == 4 {
			next, second := referenceResolveJSON(text)
			if second != nil {
				if spans != nil {
					for i, span := range second {
						second[i] = Span{Start: spans[span.Start].Start, End: spans[span.End-1].End}
					}
				}
				text, spans = next, second
			}
		}
		if removal > 0 {
			next, removed := referenceNormalized(text, removal)
			if spans != nil {
				for i, span := range removed {
					removed[i] = Span{Start: spans[span.Start].Start, End: spans[span.End-1].End}
				}
			}
			text, spans = next, removed
		}
		return text, spans
	}

	var b strings.Builder
	var positions []Span
	for i := 0; i < len(s); {
		c := s[i]
		if mode == 1 && c == 27 && i+1 < len(s) {
			stop := i + 2
			if s[i+1] == '[' {
				j := i + 2
				for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
					j++
				}
				for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
					j++
				}
				if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
					stop = j + 1
				}
			}
			i = stop
			continue
		}
		if mode == 1 && strings.ContainsRune(" \t\n\r\f\v", rune(c)) || mode == 2 && (c == '\n' || c == '\r') {
			i++
			continue
		}
		b.WriteByte(c)
		positions = append(positions, Span{Start: i, End: i + 1})
		i++
	}
	return b.String(), positions
}

// Without a backslash no escape resolves, so modes 3 to 8 repeat modes 0 to 2.
func referenceModes(s string) int {
	if strings.Contains(s, `\`) {
		return 9
	}
	return 3
}

func (m *referenceMasker) candidates(s string) []referenceCandidate {
	var out []referenceCandidate
	for mode := 0; mode < referenceModes(s); mode++ {
		text := s
		var pos []Span
		if mode != 0 {
			text, pos = referenceNormalized(s, mode)
		}
		removal := mode
		if mode >= 3 {
			removal = 0
		}
		if mode >= 5 {
			removal = 1 + (mode-5)%2
		}
		for _, v := range m.values {
			values := append([]string{v.text}, v.runs...)
			for ri, raw := range values {
				forms := v.forms[raw]
				if forms == nil {
					forms = referenceEncodeForms(raw)
					if v.forms == nil {
						v.forms = make(map[string][]referenceForm)
					}
					v.forms[raw] = forms
				}
				for _, f := range forms {
					originalForm := f.referenceText
					if removal != 0 {
						f.referenceText, _ = referenceNormalized(f.referenceText, removal)
					}
					if f.referenceText == "" || removal == 2 && !(f.kind >= 1 && f.kind <= 4) {
						continue
					}
					for at := 0; at <= len(text)-len(f.referenceText); {
						i := strings.Index(text[at:], f.referenceText)
						if i < 0 {
							break
						}
						i += at
						end := i + len(f.referenceText)
						start := i
						stop := end
						norm := false
						if pos != nil {
							start = pos[i].Start
							stop = pos[end-1].End
							norm = s[start:stop] != originalForm
						}
						out = append(out, referenceCandidate{start: start, end: stop, v: v, f: f, partial: ri != 0, referenceNormalized: norm, matched: raw})
						at = i + 1
					}
				}
			}
		}
	}
	for _, pair := range m.pairs {
		raw := pair.user.text + ":" + pair.secret.text
		for mode := 0; mode < referenceModes(s); mode++ {
			text := s
			var pos []Span
			if mode != 0 {
				text, pos = referenceNormalized(s, mode)
			}
			removal := 0
			if mode < 3 {
				removal = mode
			} else if mode >= 5 {
				removal = 1 + (mode-5)%2
			}
			for _, f := range referenceEncodeForms(raw) {
				originalForm := f.referenceText
				if removal != 0 {
					f.referenceText, _ = referenceNormalized(f.referenceText, removal)
				}
				if f.kind < 1 || f.kind > 4 {
					continue
				}
				for at := 0; at <= len(text)-len(f.referenceText); {
					n := strings.Index(text[at:], f.referenceText)
					if n < 0 {
						break
					}
					n += at
					e := n + len(f.referenceText)
					start, end := n, e
					norm := false
					if pos != nil {
						start = pos[n].Start
						end = pos[e-1].End
						norm = s[start:end] != originalForm
					}
					out = append(out, referenceCandidate{start: start, end: end, v: pair.secret, user: pair.user, f: f, matched: raw, referenceNormalized: norm})
					at = n + 1
				}
			}
		}
	}

	return out
}
func referenceBetter(a, b referenceCandidate) bool {
	if a.start != b.start {
		return a.start < b.start
	}
	if a.end != b.end {
		return a.end > b.end
	}
	if a.forced != b.forced {
		return a.forced
	}
	if a.referenceNormalized != b.referenceNormalized {
		return !a.referenceNormalized
	}
	if a.partial != b.partial {
		return !a.partial
	}
	if a.v.ordinal != b.v.ordinal {
		if a.v.ordinal != 0 && b.v.ordinal != 0 {
			return a.v.ordinal < b.v.ordinal
		}
		if a.v.ordinal != 0 {
			return true
		}
		if b.v.ordinal != 0 {
			return false
		}
	}
	if a.v.ordinal == 0 && b.v.ordinal == 0 {
		if (a.f.kind == 0) != (b.f.kind == 0) {
			return a.f.kind == 0
		}
		if a.v.text != b.v.text {
			return a.v.text < b.v.text
		}
	}
	if a.f.kind != b.f.kind {
		return a.f.kind < b.f.kind
	}
	if a.f.offset != b.f.offset {
		return a.f.offset < b.f.offset
	}
	return !a.referenceNormalized && b.referenceNormalized
}
func referenceResolve(c []referenceCandidate) []referenceCandidate {
	sort.SliceStable(c, func(i, j int) bool { return referenceBetter(c[i], c[j]) })
	var out []referenceCandidate
	end := 0
	for _, v := range c {
		if v.start >= end {
			out = append(out, v)
			end = v.end
		}
	}
	return out
}

func referenceAlphabet(c byte, kind int) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || kind <= 2 && (c == '+' || c == '/') || kind >= 3 && (c == '-' || c == '_')
}

// referenceBaseRun returns a successfully decoded enclosing run and the offset in its
// decoded bytes. Otherwise QL23's fallback masks only the matched characters.
func referenceBaseRun(s string, c referenceCandidate) (int, int, []byte, int, bool) {
	start := c.start
	for start > 0 && referenceAlphabet(s[start-1], c.f.kind) {
		start--
	}
	// Offset sextets start at ceil(k*8/6), relative to the encoding alignment.
	align := 0
	if c.f.offset != 0 {
		align = ((c.f.offset-1)*8 + 5) / 6
	}
	start += (c.start - start - align%4 + 4) % 4
	if start > c.start {
		return 0, 0, nil, 0, false
	}
	end := c.end
	for end < len(s) && (end == 0 || s[end-1] != '=') && referenceAlphabet(s[end], c.f.kind) {
		end++
	}
	for end < len(s) && s[end] == '=' {
		end++
	}
	run := s[start:end]
	padded := strings.HasSuffix(run, "=")
	kind := c.f.kind
	if padded {
		if kind == 2 {
			kind = 1
		}
		if kind == 4 {
			kind = 3
		}
	} else {
		if kind == 1 {
			kind = 2
		}
		if kind == 3 {
			kind = 4
		}
	}
	data, err := referenceB64(kind).DecodeString(run)
	if err != nil {
		return 0, 0, nil, 0, false
	}
	offset := (c.start - start) * 6 / 8
	if c.f.offset != 0 {
		offset = (c.start - start) * 6 / 8
	}
	if offset > len(data) || !strings.HasPrefix(string(data[offset:]), c.matched) {
		return 0, 0, nil, 0, false
	}
	return start, end, data, kind, true
}

// transform returns replacement intervals as provenance for the confirm scan.
// Original coordinates are used throughout, so different mask lengths cannot
// shift or consume a later match.
func (m *referenceMasker) transform(s string, stars bool) (string, []referenceSpan) {
	return m.transformLocations(s, stars, nil)
}
func (m *referenceMasker) transformLocations(s string, stars bool, locations []referenceLocation) (string, []referenceSpan) {
	candidates := m.candidates(s)
	// A declared location is replaced whole even when a referenceValue outside it has
	// a spelling overlapping its bytes. referenceLocation replacement owns that span.
	filtered := candidates[:0]
	for _, c := range candidates {
		overlaps := false
		for _, loc := range locations {
			if loc.Value != "" && c.start < loc.End && c.end > loc.Start {
				overlaps = true
				break
			}
		}
		if !overlaps {
			filtered = append(filtered, c)
		}
	}
	candidates = filtered
	for _, loc := range locations {
		if loc.Value == "" {
			continue
		}
		v := m.add(loc.Value)
		candidates = append(candidates, referenceCandidate{start: loc.Start, end: loc.End, v: v, forced: true, json: loc.JSON})
	}
	var b strings.Builder
	var spans []referenceSpan
	cursor := 0
	for {
		var remaining []referenceCandidate
		for _, c := range candidates {
			if c.start >= cursor {
				remaining = append(remaining, c)
			}
		}
		matches := referenceResolve(remaining)
		if len(matches) == 0 {
			break
		}
		c := matches[0]
		start, end := c.start, c.end
		replacement := ""
		var inner []referenceSpan
		if stars {
			replacement = strings.Repeat("*", utf8.RuneCountInString(s[start:end]))
		} else {
			m.number(c.v)
			replacement = referenceEncode(referenceToken(c.v), c.f.kind)
			if c.forced {
				replacement = referenceToken(c.v)
				if c.json {
					replacement = `"` + replacement + `"`
				}
			} else if c.referenceNormalized {
				replacement = referenceToken(c.v)
			} else if c.f.kind >= 1 && c.f.kind <= 4 {
				rs, re, data, kind, ok := referenceBaseRun(s, c)
				// An enclosing base64 run must not swallow a separate selected match.
				if ok {
					for _, d := range matches {
						if d.start >= re || d.end <= rs {
							continue
						}
						ds, de, _, _, valid := referenceBaseRun(s, d)
						if d.f.kind < 1 || d.f.kind > 4 || d.referenceNormalized || !valid || ds != rs || de != re {
							ok = false
							break
						}
					}
				}
				if ok && rs == c.start && re == c.end && c.f.offset == 0 && c.user == nil {
					replacement = referenceEncode(referenceToken(c.v), c.f.kind)
				} else if ok && rs >= cursor {
					if rs == c.start && re == c.end && c.f.offset == 0 {
						kind = c.f.kind
					}
					// Replace all selected values in this run together; re-encoding after
					// each replacement would invalidate the remaining original positions.
					var decoded strings.Builder
					p := 0
					for j := 0; j < len(matches) && matches[j].start < re; j++ {
						d := matches[j]
						if d.referenceNormalized {
							continue
						}
						ds, de, _, _, valid := referenceBaseRun(s, d)
						if !valid || ds != rs || de != re {
							continue
						}
						off := (d.start - rs) * 6 / 8
						if d.f.offset != 0 {
							off = (d.start - rs) * 6 / 8
						}
						if off < p {
							continue
						}
						m.number(d.v)
						decoded.Write(data[p:off])
						if d.user != nil {
							m.number(d.user)
							from := decoded.Len()
							decoded.WriteString(referenceToken(d.user))
							// Byte k contributes bits to sextet floor(8*k/6).
							inner = append(inner, referenceSpan{from * 8 / 6, (decoded.Len()*8 + 5) / 6})
							decoded.WriteByte(':')
						}
						from := decoded.Len()
						decoded.WriteString(referenceToken(d.v))
						inner = append(inner, referenceSpan{from * 8 / 6, (decoded.Len()*8 + 5) / 6})
						p = off + len(d.matched)
					}
					decoded.Write(data[p:])
					replacement = referenceB64(kind).EncodeToString([]byte(decoded.String()))
					// A shared sextet is owned by the earlier mask. Padding
					// immediately following a mask is owned by that mask too.
					covered := 0
					for i, p := range inner {
						if p.Start < covered {
							p.Start = covered
						}
						for p.End < len(replacement) && replacement[p.End] == '=' {
							p.End++
						}
						inner[i], covered = p, p.End
					}
					start, end = rs, re
				} else {
					replacement = referenceToken(c.v)
				}
			}
		}
		b.WriteString(s[cursor:start])
		at := b.Len()
		b.WriteString(replacement)
		if inner == nil {
			spans = append(spans, referenceSpan{at, b.Len()})
		} else {
			for _, p := range inner {
				spans = append(spans, referenceSpan{at + p.Start, at + p.End})
			}
		}
		cursor = end
	}
	b.WriteString(s[cursor:])
	return b.String(), spans
}

// Finalize recomputes non-placed ordinals from the full collected text sequence.
// Calling it again after learning a new referenceValue re-masks all earlier evidence.
func (m *referenceMasker) Finalize() referenceResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seedNext == 0 {
		m.seedNext = m.next
	}
	m.next = m.seedNext
	for _, v := range m.values {
		if v.ordinal >= m.seedNext {
			v.ordinal = 0
		}
	}
	out := referenceResult{}
	for _, t := range m.texts {
		s := t.Raw
		var spans []referenceSpan
		if t.Placeholder {
			spans = []referenceSpan{{0, len(s)}}
		} else if t.Force {
			if t.Whole != "" {
				locations := []referenceLocation{{Start: len(t.Prefix), End: len(t.Raw) - len(t.Suffix), Value: t.Whole, JSON: t.JSON}}
				s, spans = m.transformLocations(t.Raw, false, locations)
			} else if t.JSON {
				s = `""`
			} else {
				s, spans = m.transform(t.Raw, false)
			}
		} else {
			s, spans = m.transformLocations(s, false, t.Locations)
		}

		out.Texts = append(out.Texts, s)
		out.Written = append(out.Written, spans)
	}
	m.final = true
	return out
}

// Live masks one immediate output using only values currently known. It never
// assigns recording ordinals or retains the output as a kept text.
func (m *referenceMasker) Live(s string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(s)
	out, _ := m.transform(s, true)
	return out
}

// Scan checks only stored fields, never their JSON envelope or computed ids.
// Generated masks are ignored only when the entire match lies inside one.
func (m *referenceMasker) Scan(r referenceResult) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range r.Texts {
		for _, c := range m.scanCandidates(s) {
			covered := false
			if i < len(r.Written) {
				for _, p := range r.Written[i] {
					if c.start >= p.Start && c.end <= p.End {
						covered = true
						break
					}
				}
			}
			if !covered {
				return true
			}
		}
	}
	return false
}

// ScanText is the raw QL47 form scan. Callers own the detection floor, declared
// location exclusions, read proofs and verdicts; this component decides none.
func (m *referenceMasker) ScanText(s string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.scanCandidates(s)) != 0
}

// A scan also recognizes a fresh shape without changing grade discoveries or
// ordinals. The caller decides QL47's response/seed exceptions and leak scope.
func (m *referenceMasker) scanCandidates(s string) []referenceCandidate {
	scan := &referenceMasker{values: append([]*referenceValue(nil), m.values...), pairs: m.pairs}
	scan.discover(s)
	return scan.candidates(s)
}

// ScanOutsideText reports matches outside every supplied declared location.
// The caller supplies locations for the scanned values in this invocation,
// including all locations when several credentials share a referenceValue. It owns
// QL47's secret selection, detection floor, shape exceptions and verdict.
func (m *referenceMasker) ScanOutsideText(s string, locations []referenceSpan) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.scanCandidates(s) {
		inside := false
		for _, loc := range locations {
			if c.start >= loc.Start && c.end <= loc.End {
				inside = true
				break
			}
		}
		if !inside {
			return true
		}
	}
	return false
}

// ReplaceCollected omits a field from ordinal allocation after the final pass
// finds that its masked form cannot be kept. Values learned from the original
// field remain known. The caller repeats Finalize until its kept fields fit;
// only generated placeholders (or the empty string for omitted fields) belong
// here. This is the bounded-field fallback of collection 1.2, QL23.
func (m *referenceMasker) ReplaceCollected(index int, placeholder string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.texts[index] = referenceText{Raw: placeholder, Placeholder: true}
	m.final = false
}

// LearnText discovers shape values without treating this text as kept evidence
// or allocating ordinals. Raw observations that will be reduced or discarded
// can still teach the grade a referenceValue that earlier kept text must mask.
func (m *referenceMasker) LearnText(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(s)
	m.final = false
}

// referenceValueSpan binds a declared location to the credential referenceValue placed there.
type referenceValueSpan struct {
	Start, End int
	Values     []string
}

// ScanValuesOutsideText searches registered values without discovering shapes.
// A declared location exempts only the referenceValue placed there.
func (m *referenceMasker) ScanValuesOutsideText(s string, locations []referenceValueSpan) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.candidates(s) {
		inside := false
		for _, loc := range locations {
			if c.start >= loc.Start && c.end <= loc.End {
				for _, referenceValue := range loc.Values {
					if c.v.text == referenceValue {
						inside = true
						break
					}
				}
			}
		}
		if !inside {
			return true
		}
	}
	return false
}

// Learn registers a text's credential locations and shape discoveries without
// retaining an occurrence. It makes newly received values available to live
// diagnostics while leaving recording ordinal allocation to the final pass.
func (m *referenceMasker) Learn(t referenceText) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.Force {
		m.add(t.Whole)
	}
	for _, location := range t.Locations {
		m.add(location.Value)
	}
	if !t.Placeholder {
		m.discover(t.Raw)
	}
	m.final = false
}

// Package livemask implements the in-memory masking rules of collection 1.2.
// It has no process, filesystem, or relay-client dependency.

// referenceForm is one spelling in QL23's closed list. Offset forms contain only the
// sextets all of whose bits come from the referenceValue. They require run replacement.
type referenceForm struct {
	Name, referenceText string
	kind, offset        int
}

func referencePercent(s string, lower, partial, plus bool) string {
	h := "0123456789ABCDEF"
	if lower {
		h = "0123456789abcdef"
	}
	var b strings.Builder
	for _, c := range []byte(s) {
		if partial && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~", rune(c))) {
			b.WriteByte(c)
		} else if plus && c == ' ' {
			b.WriteByte('+')
		} else {
			b.WriteByte('%')
			b.WriteByte(h[c>>4])
			b.WriteByte(h[c&15])
		}
	}
	return b.String()
}
func referenceJSONUnits(s string, upper bool) string {
	var b strings.Builder
	for _, c := range utf16.Encode([]rune(s)) {
		if upper {
			fmt.Fprintf(&b, "\\u%04X", c)
		} else {
			fmt.Fprintf(&b, "\\u%04x", c)
		}
	}
	return b.String()
}
func referenceB64(kind int) *base64.Encoding {
	switch kind {
	case 2:
		return base64.RawStdEncoding
	case 3:
		return base64.URLEncoding
	case 4:
		return base64.RawURLEncoding
	default:
		return base64.StdEncoding
	}
}
func referenceEncode(s string, kind int) string {
	switch kind {
	case 0:
		return s
	case 1, 2, 3, 4:
		return referenceB64(kind).EncodeToString([]byte(s))
	case 5:
		return hex.EncodeToString([]byte(s))
	case 6:
		return strings.ToUpper(hex.EncodeToString([]byte(s)))
	case 7:
		return referencePercent(s, false, false, false)
	case 8:
		return referencePercent(s, true, false, false)
	case 9:
		return referencePercent(s, false, true, false)
	case 10:
		return referencePercent(s, true, true, false)
	case 11:
		return referencePercent(s, false, true, true)
	case 12:
		return referencePercent(s, true, true, true)
	case 13:
		return referenceJSONUnits(s, true)
	case 14:
		return referenceJSONUnits(s, false)
	case 15:
		return strings.ReplaceAll(s, "/", `\/`)
	}
	return s
}

// referenceEncodeForms is independent of observe.referenceEncodeForms: offline masking retains
// its existing list. A form's position is its precedence in QL23.
func referenceEncodeForms(referenceValue string) []referenceForm {
	names := []string{"plain", "base64", "base64-nopad", "base64url", "base64url-nopad", "hex-lower", "hex-upper", "referencePercent-upper", "referencePercent-lower", "partial-referencePercent-upper", "partial-referencePercent-lower", "partial-referencePercent-plus-upper", "partial-referencePercent-plus-lower", "json-upper", "json-lower", "json-slash"}
	out := make([]referenceForm, 0, 22)
	for k, n := range names {
		out = append(out, referenceForm{Name: n, referenceText: referenceEncode(referenceValue, k), kind: k})
	}
	if len(referenceValue) >= 8 {
		for _, kind := range []int{1, 3} {
			for k := 0; k < 3; k++ {
				s := referenceB64(kind).EncodeToString(append(append(make([]byte, k), []byte(referenceValue)...), 0, 0))
				start := (8*k + 5) / 6
				end := 8 * (k + len(referenceValue)) / 6
				out = append(out, referenceForm{Name: fmt.Sprintf("base64-offset-%d-%d", kind, k), referenceText: s[start:end], kind: kind, offset: k + 1})
			}
		}
	}
	return out
}

// Each boundary uses the class of the first or last pattern element, rather
// than a single word-boundary class for the entire shape.
func referenceShapePatterns() []struct{ pattern, first, last string } {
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
func (m *referenceMasker) discover(s string) {
	m.discoverRaw(s)
	normalizedText, _ := referenceNormalized(s, 1)
	m.discoverNormalized(normalizedText)
}
func (m *referenceMasker) discoverRaw(s string) {
	for _, p := range referenceShapePatterns() {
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

func (m *referenceMasker) discoverNormalized(s string) {
	for _, p := range referenceShapePatterns() {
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
