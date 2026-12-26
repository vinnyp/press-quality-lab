package livemask

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Credential is a placed value with the information needed to count partial
// runs. Bad contains canary bad keys even when their arm will not run. Extra
// contains other placed canaries, including replay and closed-port canaries.
type Credential struct {
	Value            string
	Bad, Extra       []string
	Secret           bool
	Prefix, Alphabet string
}
type value struct {
	text     string
	ordinal  int
	runs     []partialRun
	runForms map[[2]string]bool
	patterns []searchPattern
}

// Masker collects the grade's values and texts, then resolves ordinals in a
// single final pass. Call Collect in exchange/refusal arrival order: target,
// request header names and values, request body, response headers, response body.
// Non-kept evidence can teach values, but must not be collected for ordinals.
// Methods serialize access; the caller determines the order of concurrent input.
type basicPair struct {
	user, secret *value
	patterns     []searchPattern
}

type Masker struct {
	fullOnly                             bool
	computation                          *Masker
	publicValues                         map[string]bool
	secretValues                         map[string]bool
	credentialValues                     map[string]bool
	rawValues                            []*value
	locationValues                       map[string]*value
	matcher                              *patternMatcher
	secondary                            *patternMatcher
	matcherValues, matcherPairs          int
	parent                               *Masker
	selected                             map[string]bool
	dirty                                bool
	pairs                                []basicPair
	mu                                   sync.Mutex
	values                               []*value
	byValue                              map[string]*value
	texts                                []Text
	finalShapes                          map[string]*value
	next                                 int
	seedNext                             int
	valueBytes                           int
	longest                              int
	learnedCount, learnedBytes           int
	learnedLimitCount, learnedLimitBytes int
	learnedEnd                           bool
}

// Location identifies a declared credential interval in its original field.
// JSON marks a whole declared response credential part. QL69 keeps a
// number numeric when its enclosing Text is a body.
type Location struct {
	Start, End int
	Value      string
	JSON       bool
}

// Text is one stored field. Whole is its decoded credential value when Force
// is set. Prefix/Suffix preserve syntax around a whole location. Placeholder
// is reserved for the generated pqlheader marker, which consumes no ordinal.
type Text struct {
	// Body enables QL69 for decoded request and response bodies.
	Body bool
	// Target marks a request target or a location member; Header marks a
	// structured header value. They enable QL69 whole plain spellings.
	Target         bool
	Header         bool
	Method         bool
	Placeholder    bool
	Locations      []Location
	Raw            string
	Whole          string
	Force          bool
	Prefix, Suffix string
	JSON           bool
}

// Result contains only the texts the masker read, for scan-confirm before keep.
// Written marks generated masks, including encoded masks, in each output.
type Result struct {
	Texts       []string
	Written     [][]Span
	Masks       [][]MaskSpan `json:"-"`
	Unconfirmed bool         `json:"-"`
}

// Span uses byte offsets into one text; it never crosses stored fields.
type Span struct{ Start, End int }

func New(credentials []Credential, environment []string) *Masker {
	m := &Masker{next: 1}
	m.AddCredentials(credentials)
	for _, s := range environment {
		if MeetsForeignValueFloor(s) {
			m.add(s)
		}
	}
	return m
}

// AddCredentials registers placed values on the existing grade masker. It
// preserves supplied/bad-key ordinal order while adding newly drawn canaries.
func (m *Masker) AddCredentials(credentials []Credential) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addCredentials(credentials, true)
}
func (m *Masker) addCredentials(credentials []Credential, place bool) {
	if m.publicValues == nil {
		m.publicValues = map[string]bool{}
	}
	if m.secretValues == nil {
		m.secretValues = map[string]bool{}
	}
	for _, c := range credentials {
		for _, v := range append(append([]string{c.Value}, c.Bad...), c.Extra...) {
			m.rememberCredential(v)
			if c.Secret {
				m.secretValues[v] = true
				delete(m.publicValues, v)
			} else if !m.secretValues[v] {
				m.publicValues[v] = true
			}
		}
	}

	if place {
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
	}
	for _, c := range credentials {
		for _, s := range append(append([]string{c.Value}, c.Bad...), c.Extra...) {
			v := m.add(s)
			if c.Secret && v != nil {
				form := [2]string{c.Prefix, c.Alphabet}
				if !v.runForms[form] {
					if v.runForms == nil {
						v.runForms = map[[2]string]bool{}
					}
					v.runForms[form] = true
					v.runs = append(v.runs, partialRuns(s, c.Prefix, c.Alphabet)...)
					v.patterns = nil
					m.matcher = nil
					m.dirty = true
				}
			}
		}
	}
}
func (m *Masker) add(s string) *value {
	m.computation = nil
	if s == "" {
		return nil
	}
	if m.byValue == nil {
		m.byValue = make(map[string]*value, len(m.values))
		for _, v := range m.values {
			m.byValue[v.text] = v
		}
	}
	if v := m.byValue[s]; v != nil {
		return v
	}
	if m.learnedLimitCount > 0 && len(s) > 64<<10 {
		v := &value{text: s}
		m.byValue[s] = v
		m.rawValues = append(m.rawValues, v)
		m.learnedCount++
		m.learnedBytes += len(s)
		m.learnedEnd = true
		m.longest = max(m.longest, len(s))
		return v
	}
	m.measureLongest(s, false)
	v := &value{text: s}
	m.byValue[s] = v
	m.values = append(m.values, v)
	m.valueBytes += len(s)
	if m.learnedLimitCount > 0 {
		m.learnedCount++
		m.learnedBytes += len(s)
		m.learnedEnd = m.learnedEnd || m.learnedCount >= m.learnedLimitCount || m.learnedBytes >= m.learnedLimitBytes
	}
	m.dirty = true
	return v
}
func (m *Masker) number(v *value) {
	if v.ordinal == 0 {
		v.ordinal = m.next
		m.next++
	}
}
func (m *Masker) seed(s string) {
	if v := m.add(s); v != nil {
		m.number(v)
	}
}
func token(v *value) string { return fmt.Sprintf("pqlmasked%08x", v.ordinal) }

// AddValue learns a foreign or response-issued credential at any length.
// It remains legal after Finalize for immediate live output, but collected
// artifacts must be finalized again so earlier texts see the new value.
func (m *Masker) AddValue(s string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.add(s)
}

// AddSecret learns an additional placed secret and its partial runs.
func (m *Masker) AddSecret(s, prefix, alphabet string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.secretValues == nil {
		m.secretValues = map[string]bool{}
	}
	m.secretValues[s] = true
	m.rememberCredential(s)
	delete(m.publicValues, s)
	if v := m.add(s); v != nil {
		v.runs = append(v.runs, partialRuns(s, prefix, alphabet)...)
		v.patterns = nil
		m.matcher = nil
		m.dirty = true
	}
}

// MeetsForeignValueFloor reports whether an unplaced value can be learned globally.
func MeetsForeignValueFloor(s string) bool { return len(s) >= 8 }

// globalLocation is QL23's single foreign-value floor; placed values remain global.
func (m *Masker) globalLocation(s string) bool {
	return m.learnedLimitCount == 0 || MeetsForeignValueFloor(s) || m.byValue[s] != nil
}

// locationValue keeps short foreign values local to their observed location.
func (m *Masker) locationValue(s string) *value {
	if m.globalLocation(s) {
		return m.add(s)
	}
	if s == "" {
		return nil
	}
	if m.locationValues == nil {
		m.locationValues = map[string]*value{}
	}
	v := m.locationValues[s]
	if v == nil {
		v = &value{text: s}
		m.locationValues[s] = v
	}
	return v
}

func (m *Masker) learnLocation(s string) {
	if m.globalLocation(s) {
		m.rememberCredential(s)
		m.add(s)
	}
}

func (m *Masker) learnForeign(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.learnLocation(s)
}

// Collect copies one text and returns its index in Finalize's result.
func (m *Masker) Collect(t Text) int {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.Force {
		m.locationValue(t.Whole)
	}
	for _, loc := range t.Locations {
		m.locationValue(loc.Value)
	}
	if !t.Placeholder {
		m.discover(t.Raw)
	}
	t.Locations = append([]Location(nil), t.Locations...)
	m.texts = append(m.texts, t)
	return len(m.texts) - 1
}

// AddBasic registers the not-secret part paired with each whole placed secret,
// including supplied, bad-key, replay and closed-port canaries. Partial runs
// are deliberately excluded from the pairing.
func (m *Masker) AddBasic(user string, secrets ...string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.add(user)
	if u == nil {
		return
	}
	for _, secret := range secrets {
		if p := m.add(secret); p != nil {
			duplicate := false
			for _, pair := range m.pairs {
				if pair.user == u && pair.secret == p {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			m.measureLongest(user+":"+secret, true)
			m.pairs = append(m.pairs, basicPair{user: u, secret: p})
			m.dirty = true
		}
	}
}

// AddBasicSecret registers composite scan forms without scanning the not-secret
// user separately. Use AddBasic for QL23, which masks both parts.
func (m *Masker) AddBasicSecret(user string, secrets ...string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	if user == "" {
		return
	}
	u := &value{text: user}
	for _, secret := range secrets {
		if p := m.add(secret); p != nil {
			m.measureLongest(user+":"+secret, true)
			m.pairs = append(m.pairs, basicPair{user: u, secret: p})
			m.dirty = true
		}
	}
}

type partialRun struct {
	tail    string
	minimum int
}

func partialRuns(s, prefix, alphabet string) []partialRun {
	r := []rune(s)
	first := utf8.RuneCountInString(prefix)
	if first > len(r) {
		return nil
	}
	bits := 0.0
	switch alphabet {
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
	if alphabet == "printable" {
		for i := first; i < len(r); i++ {
			if r[i] == '.' {
				first = i + 1
			}
		}
	}
	var out []partialRun
	if bits == 0 {
		return nil
	}
	for i := 0; i < len(r); i++ {
		j := max(i+16, max(i, first)+int(math.Ceil(64/bits)))
		end := len(r)
		if i == 0 {
			end--
		} // The whole value is a non-partial candidate.
		if j <= end {
			out = append(out, partialRun{string(r[i:end]), len(string(r[i:j]))})
		}
	}

	return out
}

type candidate struct {
	start, end          int
	v                   *value
	f                   Form
	partial, normalized bool
	forced, json        bool
	matched             string
	user                *value
}

func normalized(s string, mode int) (string, []int) {
	if mode == 1 && !strings.ContainsAny(s, " \t\n\r\f\v\x1b") || mode == 2 && !strings.ContainsAny(s, "\n\r") {
		return s, nil
	}
	var b strings.Builder
	b.Grow(len(s))
	positions := make([]int, 0, len(s))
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
		positions = append(positions, i)
		i++
	}
	return b.String(), positions
}
func (m *Masker) candidates(s string) []candidate {
	return m.allowedCandidates(s, nil)
}

func (m *Masker) allowedCandidates(s string, segments []Span) []candidate {
	var out []candidate
	m.visitCandidates(s, false, segments, func(c candidate) bool {
		out = append(out, c)
		return false
	})
	return out
}

// Scans visit every identity lazily: an exempt longer value must not hide a
// shorter value at the same start. They never allocate an occurrence list.
func (m *Masker) visitCandidates(s string, all bool, segments []Span, report func(candidate) bool) bool {
	if m.matcher == nil || m.dirty && len(m.values)-m.matcherValues+len(m.pairs)-m.matcherPairs >= max(64, m.matcherValues/4) {
		m.matcher = m.buildMatcher()
		m.matcherValues, m.matcherPairs = len(m.values), len(m.pairs)
		m.secondary = nil
		m.dirty = false
	} else if m.dirty {
		pending := &Masker{values: m.values[m.matcherValues:], pairs: m.pairs[m.matcherPairs:]}
		m.secondary = pending.buildMatcher()
		m.dirty = false
	}
	for _, v := range m.rawValues {
		offset := 0
		for offset < len(s) {
			at := strings.Index(s[offset:], v.text)
			if at < 0 {
				break
			}
			at += offset
			c := candidate{v: v, start: at, end: at + len(v.text), matched: v.text, f: Form{Text: v.text}}
			if insideSegments(c, segments) && report(c) {
				return true
			}
			offset = at + 1
		}
	}
	if m.matcher.visit(s, all, segments, report) {
		return true
	}
	return m.secondary != nil && m.secondary.visit(s, all, segments, report)
}

// The complement of declared locations is passed to the matcher as original
// byte intervals. This avoids enumerating rejected nested matches at a location.
func locationSegments(size int, locations []Location) []Span {
	var occupied []Span
	for _, loc := range locations {
		if loc.Value != "" {
			occupied = append(occupied, Span{loc.Start, loc.End})
		}
	}
	if len(occupied) == 0 {
		return nil
	}
	sort.Slice(occupied, func(i, j int) bool { return occupied[i].Start < occupied[j].Start })
	segments := make([]Span, 0, len(occupied)+1)
	cursor := 0
	for _, span := range occupied {
		if span.Start > cursor {
			segments = append(segments, Span{cursor, span.Start})
		}
		cursor = max(cursor, span.End)
	}
	if cursor < size {
		segments = append(segments, Span{cursor, size})
	}
	return segments
}

func insideSegments(c candidate, segments []Span) bool {
	if segments == nil {
		return true
	}
	i := sort.Search(len(segments), func(i int) bool { return segments[i].End >= c.end })
	return i < len(segments) && c.start >= segments[i].Start
}

func better(a, b candidate) bool {
	if a.start != b.start {
		return a.start < b.start
	}
	if a.end != b.end {
		return a.end > b.end
	}
	if a.forced != b.forced {
		return a.forced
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
	return !a.normalized && b.normalized
}

func alphabet(c byte, kind int) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || kind <= 2 && (c == '+' || c == '/') || kind >= 3 && (c == '-' || c == '_')
}

// baseRunWithin decodes the enclosing run within the supplied text bounds.
func baseRunWithin(s string, c candidate, lo, hi int) (int, int, []byte, int, bool) {
	start := c.start
	for start > lo && alphabet(s[start-1], c.f.kind) {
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
	for end < hi && (end == 0 || s[end-1] != '=') && alphabet(s[end], c.f.kind) {
		end++
	}
	for end < hi && s[end] == '=' {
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
	data, err := b64(kind).DecodeString(run)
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
func (m *Masker) transform(s string, stars bool) (string, []Span) {
	return m.transformLocations(s, stars, nil)
}
func (m *Masker) transformLocations(s string, stars bool, locations []Location) (string, []Span) {
	return m.transformSelected(s, stars, locations, nil)
}
func (m *Masker) transformSelected(s string, stars bool, locations []Location, excluded map[string]bool) (string, []Span) {
	return writeMaskEdits(s, m.maskEdits(s, stars, locations, excluded))
}

func (m *Masker) maskEdits(s string, stars bool, locations []Location, excluded map[string]bool) []maskEdit {
	return m.maskBodyEdits(s, stars, locations, excluded, nil)
}

func (m *Masker) maskBodyEdits(s string, stars bool, locations []Location, excluded map[string]bool, body *jsonBody) []maskEdit {
	base := func(c candidate) (int, int, []byte, int, bool) {
		lo, hi := 0, len(s)
		if body != nil {
			var ok bool
			lo, hi, ok = body.base64Bounds(c)
			if !ok {
				return 0, 0, nil, 0, false
			}
		}
		return baseRunWithin(s, c, lo, hi)
	}
	segments := locationSegments(len(s), locations)
	candidates := m.allowedCandidates(s, segments)
	if m.learnedEnd {
		for _, c := range m.shapeCandidates(s) {
			if insideSegments(c, segments) {
				candidates = append(candidates, c)
			}
		}
	}
	if len(excluded) > 0 {
		kept := candidates[:0]
		for _, c := range candidates {
			if !excluded[c.v.text] {
				kept = append(kept, c)
			}
		}
		candidates = kept
	}
	for _, loc := range locations {
		if loc.Value == "" {
			continue
		}
		v := m.locationValue(loc.Value)
		candidates = append(candidates, candidate{start: loc.Start, end: loc.End, v: v, forced: true, json: loc.JSON})
	}
	var edits []maskEdit
	cursor := 0
	matches := candidates
	sort.SliceStable(matches, func(i, j int) bool { return better(matches[i], matches[j]) })
	for {
		for len(matches) > 0 && matches[0].start < cursor {
			matches = matches[1:]
		}
		if len(matches) == 0 {
			break
		}
		best := 0
		for i := 1; i < len(matches) && matches[i].start == matches[0].start; i++ {
			if better(matches[i], matches[best]) {
				best = i
			}
		}
		matches[0], matches[best] = matches[best], matches[0]
		c := matches[0]
		start, end := c.start, c.end
		replacement := ""
		var inner []Span
		if stars {
			replacement = strings.Repeat("*", utf8.RuneCountInString(s[start:end]))
		} else {
			m.number(c.v)
			replacement = encode(token(c.v), c.f.kind)
			if c.forced {
				replacement = token(c.v)
				if c.json {
					replacement = `"` + replacement + `"`
				}
			} else if c.normalized {
				replacement = token(c.v)
			} else if c.f.kind >= 1 && c.f.kind <= 4 {
				rs, re, data, kind, ok := base(c)
				var selected []candidate
				selectedEnd := cursor
				for i := 0; i < len(matches) && matches[i].start < re; {
					best := i
					j := i + 1
					for j < len(matches) && matches[j].start == matches[i].start {
						if better(matches[j], matches[best]) {
							best = j
						}
						j++
					}
					d := matches[best]
					if d.start >= selectedEnd {
						selected = append(selected, d)
						selectedEnd = d.end
					}
					i = j
				}
				// An enclosing base64 run must not swallow a separate selected match.
				if ok {
					for _, d := range selected {
						if d.start >= re || d.end <= rs {
							continue
						}
						ds, de, _, _, valid := base(d)
						if d.f.kind < 1 || d.f.kind > 4 || d.normalized || !valid || ds != rs || de != re {
							ok = false
							break
						}
					}
				}
				if ok && rs == c.start && re == c.end && c.f.offset == 0 && c.user == nil {
					replacement = encode(token(c.v), c.f.kind)
				} else if ok && rs >= cursor {
					if rs == c.start && re == c.end && c.f.offset == 0 {
						kind = c.f.kind
					}
					// Replace all selected values in this run together; re-encoding after
					// each replacement would invalidate the remaining original positions.
					var decoded strings.Builder
					p := 0
					for j := 0; j < len(selected) && selected[j].start < re; j++ {
						d := selected[j]
						if d.normalized {
							continue
						}
						ds, de, _, _, valid := base(d)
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
							if excluded[d.user.text] {
								decoded.WriteString(d.user.text)
							} else {
								m.number(d.user)
								maskStart := decoded.Len()
								decoded.WriteString(token(d.user))
								inner = append(inner, Span{maskStart * 8 / 6, (decoded.Len()*8 + 5) / 6})
							}
							decoded.WriteByte(':')
						}
						maskStart := decoded.Len()
						decoded.WriteString(token(d.v))
						inner = append(inner, Span{maskStart * 8 / 6, (decoded.Len()*8 + 5) / 6})
						p = off + len(d.matched)
					}
					decoded.Write(data[p:])
					replacement = b64(kind).EncodeToString([]byte(decoded.String()))
					for i := range inner {
						if i > 0 {
							inner[i].Start = max(inner[i].Start, inner[i-1].End)
						}
						for inner[i].End < len(replacement) && replacement[inner[i].End] == '=' {
							inner[i].End++
						}
					}
					start, end = rs, re
				} else {
					replacement = token(c.v)
				}
			}
		}
		edits = append(edits, maskEdit{start: start, end: end, replacement: replacement, inner: inner, first: c, order: c.start, sought: !c.forced || m.byValue[c.v.text] != nil})
		cursor = end
	}
	return edits
}

// Finalize recomputes non-placed ordinals from the full collected text sequence.
// Calling it again after learning a new value re-masks all earlier evidence.
func (m *Masker) Finalize() Result {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.finalize()
}

func (m *Masker) resetOrdinals() {
	if m.seedNext == 0 {
		m.seedNext = m.next
	}
	m.next = m.seedNext
	for _, v := range append(append([]*value(nil), m.values...), m.rawValues...) {
		if v.ordinal >= m.seedNext {
			v.ordinal = 0
		}
	}
	for _, v := range m.locationValues {
		v.ordinal = 0
	}
}

// Live masks one immediate output using only values currently known. It never
// assigns recording ordinals or retains the output as a kept text.
func (m *Masker) Live(s string) string {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(s)
	out, _ := m.transform(s, true)
	return out
}

// ContainsCredential searches placed credentials and learned response locations,
// excluding shape discoveries, environment values and values added with AddValue.
func (m *Masker) ContainsCredential(s string) bool {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.visitCandidates(s, true, nil, func(c candidate) bool { return m.credentialValues[c.v.text] })
}

func (m *Masker) rememberCredential(value string) {
	if value == "" {
		return
	}
	if m.credentialValues == nil {
		m.credentialValues = map[string]bool{}
	}
	m.credentialValues[value] = true
}

// Scan checks only stored fields, never their JSON envelope or computed ids.
// Generated masks are ignored only when the entire match lies inside one.
func (m *Masker) Scan(r Result) bool {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.Unconfirmed {
		return true
	}
	for i, s := range r.Texts {
		if m.visitScanCandidates(s, func(c candidate) bool {
			if i < len(r.Written) {
				for _, p := range r.Written[i] {
					if c.start >= p.Start && c.end <= p.End {
						return false
					}
				}
			}
			return true
		}) {
			return true
		}
	}
	return false
}

// ScanText is the raw QL47 form scan. Callers own the detection floor, declared
// location exclusions, read proofs and verdicts; this component decides none.
func (m *Masker) ScanText(s string) bool {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.visitScanCandidates(s, func(candidate) bool { return true })
}

// A scan recognizes fresh shapes without changing discoveries or ordinals.
func (m *Masker) visitScanCandidates(s string, report func(candidate) bool) bool {
	// Coverage exemptions depend only on spans. If the longest match at a
	// start is covered, every shorter one there is covered by that same span.
	if m.visitCandidates(s, false, nil, report) {
		return true
	}
	for _, c := range m.shapeCandidates(s) {
		if report(c) {
			return true
		}
	}
	return false
}

// ScanOutsideText reports matches outside every supplied declared location.
// The caller owns QL47's secret selection, detection floor and leak scope.
func (m *Masker) ScanOutsideText(s string, locations []Span) bool {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.visitScanCandidates(s, func(c candidate) bool {
		for _, loc := range locations {
			if c.start >= loc.Start && c.end <= loc.End {
				return false
			}
		}
		return true
	})
}

// ReplaceCollected omits a field from ordinal allocation after the final pass
// finds that its masked form cannot be kept. Values learned from the original
// field remain known. The caller repeats Finalize until its kept fields fit;
// only generated placeholders (or the empty string for omitted fields) belong
// here. This is the bounded-field fallback of collection 1.2, QL23.
func (m *Masker) ReplaceCollected(index int, placeholder string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.texts[index] = Text{Raw: placeholder, Placeholder: true}
}

// LearnText discovers shape values without treating this text as kept evidence
// or allocating ordinals. Raw observations that will be reduced or discarded
// can still teach the grade a value that earlier kept text must mask.
func (m *Masker) LearnText(s string) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(s)
}

// ValueSpan binds a declared location to the credential value placed there.
type ValueSpan struct {
	Start, End int
	Values     []string
}

// Subset is a read-only selection over the parent's compiled patterns.
// ScanValuesOutsideText scans the selection; ValueTotals reports no owned values.
// Other operations refuse the subset before changing any state.
// The parent must already hold the selected values and Basic pairs.
func (m *Masker) Subset(values []string) *Masker {
	m.requireOwner()
	selected := make(map[string]bool, len(values))
	for _, v := range values {
		selected[v] = true
	}
	return &Masker{parent: m, selected: selected}
}

// ScanValuesOutsideText searches registered values without discovering shapes.
// A declared location exempts only the value placed there.
func (m *Masker) ScanValuesOutsideText(s string, locations []ValueSpan) bool {
	owner := m
	if m.parent != nil {
		owner = m.parent
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()

	report := func(c candidate) bool {
		if m.parent != nil && !m.selected[c.v.text] {
			return false
		}
		inside := false
		for _, loc := range locations {
			if c.start >= loc.Start && c.end <= loc.End {
				for _, value := range loc.Values {
					if c.v.text == value {
						inside = true
						break
					}
				}
			}
		}
		return !inside
	}
	return owner.visitCandidates(s, true, nil, report)
}

// Learn registers a text's credential locations and shape discoveries without
// retaining an occurrence. It makes newly received values available to live
// diagnostics while leaving recording ordinal allocation to the final pass.
func (m *Masker) Learn(t Text) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.Force {
		m.learnLocation(t.Whole)
	}
	for _, location := range t.Locations {
		m.learnLocation(location.Value)
	}
	if !t.Placeholder {
		m.discover(t.Raw)
	}
}

// ReleaseCollected releases raw recording fields after their final scan and encoding.
func (m *Masker) ReleaseCollected() {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.texts = nil
}

// ValueTotals returns distinct registered values and their UTF-8 byte count.
// A store snapshots these totals before the relay starts to exclude declarations.
func (m *Masker) ValueTotals() (int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.values), m.valueBytes
}

// LimitLearned starts grade-wide accounting after declarations have been registered.
// Structured credential locations are learned whole even in a crossing frame;
// shape discovery stops at the crossing value.
func (m *Masker) LimitLearned(count, size int) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.learnedLimitCount, m.learnedLimitBytes = count, size
}

// LearnedBound reports the sticky learned-value end without discovering text.
func (m *Masker) LearnedBound() bool {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.learnedEnd
}

func (m *Masker) measureLongest(raw string, composite bool) {
	if composite {
		m.longest = max(m.longest, 4*((len(raw)+2)/3))
		return
	}
	// Whole percent and JSON-unit forms dominate every other spelling.
	// Measure them without materializing potentially large encoded values.
	m.longest = max(m.longest, 3*len(raw), formLength(raw, 13))
}

// NewSupplied registers supplied values before the grade places its canary
// arms. AddCredentials completes placement after those arms are drawn.
func NewSupplied(credentials []Credential, environment []string) *Masker {
	m := &Masker{next: 1}
	for _, c := range credentials {
		m.seed(c.Value)
	}
	m.addCredentials(credentials, false)
	for _, s := range environment {
		if len(s) >= 8 {
			m.add(s)
		}
	}
	return m
}

// RecordingText uses the grade's current recording ordinals without retaining
// a computation's feed as another exchange. Call Finalize first so collected
// fields receive ordinals before the feed.
func (m *Masker) RecordingText(s string) string {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	out, _ := m.transform(s, false)
	return out
}

func (m *Masker) requireOwner() {
	if m.parent != nil {
		panic("masker subset supports only value scans")
	}
}

// ComputationText preserves not-secret credential values outside their removed locations.
// Finalize assigns the recording ordinals before this transformation.
func (m *Masker) ComputationText(s string) string {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	// Filter before compiling: a longer public match must not hide a secret
	// at the same position in the matcher's leftmost-longest selection.
	if m.computation == nil {
		selected := &Masker{}
		for _, v := range m.values {
			if !m.publicValues[v.text] {
				selected.values = append(selected.values, v)
			}
		}
		for _, v := range m.rawValues {
			if !m.publicValues[v.text] {
				selected.rawValues = append(selected.rawValues, v)
			}
		}
		for _, pair := range m.pairs {
			if !m.publicValues[pair.secret.text] {
				selected.pairs = append(selected.pairs, pair)
			}
		}
		m.computation = selected
	}
	selected := m.computation
	selected.next, selected.learnedEnd = m.next, m.learnedEnd
	selected.byValue, selected.finalShapes = m.byValue, m.finalShapes
	out, _ := selected.transformSelected(s, false, nil, m.publicValues)
	m.next = selected.next
	return out
}
