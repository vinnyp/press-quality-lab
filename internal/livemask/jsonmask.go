package livemask

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// QL69's numeric mask range and spacing between distinct numbers.
const (
	numberMaskBase   = 2000000000
	numberMaskMax    = 2147483647
	numberMaskStride = 1009
)

// MaskSpan is QL55 provenance in output byte coordinates. Value is present only
// for a number equal to a placed JSON number, and is its lowest placed ordinal.
type MaskSpan struct {
	At     int
	Length int
	Value  *int
}

type maskEdit struct {
	start, end  int
	replacement string
	inner       []Span
	first       candidate
	order       int
	number      string
	sought      bool
	quoted      bool
	node        int
}

func writeMaskEdits(s string, edits []maskEdit) (string, []Span) {
	if len(edits) == 0 {
		return s, nil
	}
	var b strings.Builder
	var spans []Span
	cursor := 0
	for _, e := range edits {
		b.WriteString(s[cursor:e.start])
		at := b.Len()
		b.WriteString(e.replacement)
		if e.inner == nil {
			spans = append(spans, Span{Start: at, End: b.Len()})
		} else {
			for _, p := range e.inner {
				spans = append(spans, Span{Start: at + p.Start, End: at + p.End})
			}
		}
		cursor = e.end
	}
	b.WriteString(s[cursor:])
	return b.String(), spans
}

type jsonNode struct {
	start, end, parent int
	kind               byte
	escapes            []Span
}
type jsonBody struct {
	nodes  []jsonNode
	roots  []int
	lines  []Span
	single bool
	work   func()
}

func (b *jsonBody) step() {
	if b != nil && b.work != nil {
		b.work()
	}
}

// JSON validation owns the grammar and depth bound. The following lexical walk
// only records coordinates; it never decodes strings or rounds numbers.
func bodyJSON(s string) *jsonBody {
	b := &jsonBody{}
	if json.Valid([]byte(s)) {
		b.single = true
		b.addValue(s, 0, len(s))
		return b
	}
	for start := 0; start < len(s); {
		end := strings.IndexByte(s[start:], '\n')
		if end < 0 {
			end = len(s)
		} else {
			end += start
		}
		if strings.Trim(s[start:end], " \t\r") != "" {
			if !json.Valid([]byte(s[start:end])) {
				return nil
			}
			b.addValue(s, start, end)
		}
		start = end + 1
	}
	if len(b.roots) == 0 {
		return nil
	}
	return b
}
func (b *jsonBody) addValue(s string, start, end int) {
	var stack []int
	for i := start; i < end; {
		c := s[i]
		if strings.ContainsRune(" \t\r\n:,", rune(c)) {
			i++
			continue
		}
		if c == '}' || c == ']' {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			b.nodes[n].end = i + 1
			i++
			continue
		}
		parent := -1
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		n := jsonNode{start: i, parent: parent, kind: c}
		idx := len(b.nodes)
		if parent < 0 {
			b.roots = append(b.roots, idx)
			b.lines = append(b.lines, Span{Start: start, End: end})
		}
		switch c {
		case '{', '[':
			b.nodes = append(b.nodes, n)
			stack = append(stack, idx)
			i++
			continue
		case '"':
			i++
			for s[i] != '"' {
				if s[i] == '\\' {
					e := i + 2
					if s[i+1] == 'u' {
						e = i + 6
						if e+6 <= end {
							var pair string
							if json.Unmarshal([]byte(`"`+s[i:e+6]+`"`), &pair) == nil && len([]rune(pair)) == 1 && pair != "\ufffd" {
								e += 6
							}
						}
					}
					n.escapes = append(n.escapes, Span{Start: i, End: e})
					i = e
				} else {
					i++
				}
			}
			i++
		default:
			for i < end && !strings.ContainsRune(" \t\r\n,]}", rune(s[i])) {
				i++
			}
			if c == '-' || c >= '0' && c <= '9' {
				n.kind = 'n'
			} else {
				n.kind = 'w'
			}
		}
		n.end = i
		b.nodes = append(b.nodes, n)
	}
}
func (b *jsonBody) containing(start, end int) int {
	i := sort.Search(len(b.nodes), func(i int) bool { return b.nodes[i].start > start }) - 1
	for i >= 0 {
		n := b.nodes[i]
		if n.start <= start && n.end >= end {
			return i
		}
		i = n.parent
	}
	return -1
}
func quotedMask(e maskEdit) maskEdit {
	e.replacement = `"` + token(e.first.v) + `"`
	e.inner = nil
	e.number = ""
	e.quoted = true
	return e
}
func (b *jsonBody) adjust(s string, e maskEdit) []maskEdit {
	i := b.containing(e.start, e.end)
	if i < 0 {
		var out []maskEdit
		if b.single {
			root := b.roots[0]
			n := b.nodes[root]
			e.start, e.end, e.node = n.start, n.end, root
			return []maskEdit{quotedMask(e)}
		}
		// Only values on touched nonempty lines participate; line ends remain.
		first := sort.Search(len(b.lines), func(i int) bool { return b.lines[i].End > e.start })
		for at := first; at < len(b.roots) && b.lines[at].Start < e.end; at++ {
			b.step()
			root := b.roots[at]
			n := b.nodes[root]
			d := quotedMask(e)
			d.start, d.end, d.node = n.start, n.end, root
			out = append(out, d)
		}
		return out
	}
	n := b.nodes[i]
	e.node = i
	if n.kind == 'n' {
		e.start = n.start
		e.end = n.end
		e.number = decimalKey(s[n.start:n.end])
		e.inner = nil
		return []maskEdit{e}
	}
	if n.kind == '"' && e.start > n.start && e.end < n.end && !e.first.json {
		first := sort.Search(len(n.escapes), func(i int) bool { return n.escapes[i].End > e.start })
		for at := first; at < len(n.escapes) && n.escapes[at].Start < e.end; at++ {
			b.step()
			p := n.escapes[at]
			e.start = min(e.start, p.Start)
			e.end = max(e.end, p.End)
			// Widening into an escape loses decoded-run provenance.
			if e.first.f.kind >= 1 && e.first.f.kind <= 4 {
				e.replacement = token(e.first.v)
				e.inner = nil
			}
		}
		return []maskEdit{e}
	}
	e.start = n.start
	e.end = n.end
	return []maskEdit{quotedMask(e)}
}
func (b *jsonBody) join(edits []maskEdit) []maskEdit {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var out []maskEdit
	for _, e := range edits {
		for len(out) > 0 && e.start < out[len(out)-1].end {
			prev := out[len(out)-1]
			out = out[:len(out)-1]
			if prev.order < e.order {
				e.first = prev.first
				e.order = prev.order
			}
			e.sought = e.sought || prev.sought
			e.start = min(e.start, prev.start)
			e.end = max(e.end, prev.end)
			i := b.containing(e.start, e.end)
			if i >= 0 && b.nodes[i].kind == 'n' && e.number != "" && prev.number == e.number {
				e.node = i
				continue
			}
			e.number = ""
			e.inner = nil
			if i >= 0 {
				n := b.nodes[i]
				e.node = i
				if n.kind == '"' && e.start > n.start && e.end < n.end && !e.quoted && !prev.quoted {
					e.replacement = token(e.first.v)
					continue
				}
				e.start = n.start
				e.end = n.end
			}
			e = quotedMask(e)
		}
		out = append(out, e)
	}
	return out
}
func (b *jsonBody) edits(s string, edits []maskEdit) []maskEdit {
	var out []maskEdit
	for _, e := range edits {
		out = append(out, b.adjust(s, e)...)
	}
	out = b.join(out)
	// Number placeholders are valid JSON during this structural pass. Their
	// final spelling is chosen only after all texts have been examined.
	for i := range out {
		if out[i].number != "" {
			out[i].replacement = strconv.Itoa(numberMaskBase)
		}
	}
	for {
		text, _ := writeMaskEdits(s, out)
		if bodyJSON(text) != nil {
			return out
		}
		// Grow every replacement in each failing value, then join. This also
		// handles a mask in an escaped member name without changing untouched bytes.
		var changed bool
		out, changed = b.grow(s, out)
		if !changed {
			return out
		}
		out = b.join(out)
	}
}

// grow widens replacements in values that fail the structural reparse.
func (b *jsonBody) grow(s string, out []maskEdit) ([]maskEdit, bool) {
	changed, cursor := false, 0
	for _, r := range b.roots {
		b.step()
		n := b.nodes[r]
		first := cursor
		var local []maskEdit
		for cursor < len(out) && out[cursor].start < n.end {
			b.step()
			e := out[cursor]
			if e.start >= n.start && e.end <= n.end {
				e.start -= n.start
				e.end -= n.start
				local = append(local, e)
			}
			cursor++
		}
		if len(local) == 0 {
			continue
		}
		t, _ := writeMaskEdits(s[n.start:n.end], local)
		if json.Valid([]byte(t)) {
			continue
		}
		for i := first; i < cursor; i++ {
			b.step()
			e := &out[i]
			p := b.nodes[e.node].parent
			if p < 0 {
				p = r
			}
			e.node = p
			e.start, e.end = b.nodes[p].start, b.nodes[p].end
			*e = quotedMask(*e)
			changed = true
		}
	}
	return out, changed
}

// decimalKey compares a decimal without expanding it. Exponents stay decimal
// text too: adding a bounded mantissa displacement uses a linear signed sum.
func decimalKey(s string) string {
	neg := ""
	if strings.HasPrefix(s, "-") {
		neg = "-"
		s = s[1:]
	}
	exponent := "0"
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exponent = s[i+1:]
		s = s[:i]
	}
	fraction := 0
	if i := strings.IndexByte(s, '.'); i >= 0 {
		fraction = len(s) - i - 1
		s = s[:i] + s[i+1:]
	}
	s = strings.TrimLeft(s, "0")
	if s == "" {
		return "0"
	}
	digits := strings.TrimRight(s, "0")
	exponent = addDecimalExponent(exponent, len(s)-len(digits)-fraction)
	return neg + digits + "e" + exponent
}
func addDecimalExponent(s string, delta int) string {
	negative := strings.HasPrefix(s, "-")
	s = strings.TrimLeft(strings.TrimLeft(s, "+-"), "0")
	if s == "" {
		s = "0"
		negative = false
	}
	// A displacement is bounded by the input's byte length. Its representation
	// therefore has at most strconv.IntSize decimal digits; never parse s.
	d := strconv.Itoa(delta)
	dn := strings.HasPrefix(d, "-")
	d = strings.TrimPrefix(d, "-")
	if negative == dn {
		carry := 0
		var rev []byte
		for i, j := len(s)-1, len(d)-1; i >= 0 || j >= 0 || carry > 0; i, j = i-1, j-1 {
			v := carry
			if i >= 0 {
				v += int(s[i] - '0')
			}
			if j >= 0 {
				v += int(d[j] - '0')
			}
			rev = append(rev, byte(v%10)+'0')
			carry = v / 10
		}
		for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
			rev[i], rev[j] = rev[j], rev[i]
		}
		s = string(rev)
	} else {
		if len(s) < len(d) || len(s) == len(d) && s < d {
			s, d = d, s
			negative = dn
		}
		result := []byte(s)
		borrow := 0
		for i, j := len(result)-1, len(d)-1; i >= 0; i, j = i-1, j-1 {
			v := int(result[i]-'0') - borrow
			if j >= 0 {
				v -= int(d[j] - '0')
			}
			borrow = 0
			if v < 0 {
				v += 10
				borrow = 1
			}
			result[i] = byte(v) + '0'
		}
		s = strings.TrimLeft(string(result), "0")
		if s == "" {
			return "0"
		}
	}
	if negative && s != "0" {
		return "-" + s
	}
	return s
}

type numberMask struct {
	key     string
	sought  bool
	index   int
	ordinal *int
}

func plainDecimal(s string) bool {
	if s == "0" {
		return true
	}
	s = strings.TrimPrefix(s, "-")
	if s == "" || s == "0" {
		return false
	}
	integer, fraction, point := strings.Cut(s, ".")
	if integer == "" || len(integer) > 1 && integer[0] == '0' {
		return false
	}
	if point && (fraction == "" || fraction[len(fraction)-1] == '0') {
		return false
	}
	for _, p := range []string{integer, fraction} {
		for i := range p {
			if p[i] < '0' || p[i] > '9' {
				return false
			}
		}
	}
	return true
}

type numberSite struct {
	start, end int
	key        string
}

func numberSites(t Text, b *jsonBody, numbers map[string]*numberMask) []numberSite {
	var sites []numberSite
	add := func(start, end int, plain bool) {
		s := t.Raw[start:end]
		if plain && !plainDecimal(s) {
			return
		}
		key := decimalKey(s)
		if n := numbers[key]; n != nil && n.sought {
			sites = append(sites, numberSite{start, end, key})
		}
	}
	// Whole plain spellings have meaning only at the enumerated locations.
	if t.Header {
		add(0, len(t.Raw), true)
	}
	if t.Target {
		// References can include a query and a fragment. Decode each component
		// once, without treating plus as a space.
		targetComponents(t.Raw, func(start, stop int) {
			if decoded := decodeLocation(t.Raw[start:stop]); plainDecimal(decoded) {
				key := decimalKey(decoded)
				if n := numbers[key]; n != nil && n.sought {
					sites = append(sites, numberSite{start, stop, key})
				}
			}
		})
	}
	ranges := []Span{{Start: 0, End: len(t.Raw)}}
	if b != nil {
		ranges = nil
		for _, n := range b.nodes {
			if n.kind == 'n' {
				add(n.start, n.end, false)
			}
			if n.kind == '"' {
				add(n.start+1, n.end-1, true)
				ranges = append(ranges, Span{Start: n.start + 1, End: n.end - 1})
			}
		}
	}
	for _, p := range ranges {
		for i := p.Start; i < p.End; {
			// Escapes count as one nondigit, including when their hex digits would
			// otherwise look like a run. Plain text percent escapes use the same rule.
			if b != nil && t.Raw[i] == '\\' {
				if i+1 < p.End && t.Raw[i+1] == 'u' {
					i += 6
				} else {
					i += 2
				}
				continue
			}
			if t.Raw[i] == '%' && i+2 < p.End && isHex(t.Raw[i+1]) && isHex(t.Raw[i+2]) {
				i += 3
				continue
			}
			if t.Raw[i] < '0' || t.Raw[i] > '9' {
				i++
				continue
			}
			start := i
			for i < p.End && t.Raw[i] >= '0' && t.Raw[i] <= '9' {
				i++
			}
			if t.Raw[start] != '0' {
				add(start, i, false)
			}
		}
	}
	sort.Slice(sites, func(i, j int) bool {
		if sites[i].start == sites[j].start {
			return sites[i].end > sites[j].end
		}
		return sites[i].start < sites[j].start
	})
	return sites
}
func isHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

func propagateNumbers(t Text, b *jsonBody, edits []maskEdit, numbers map[string]*numberMask) []maskEdit {
	if t.Force || t.Placeholder || t.Method {
		return edits
	}
	sites := numberSites(t, b, numbers)
	locations := append([]Location(nil), t.Locations...)
	sort.Slice(locations, func(i, j int) bool { return locations[i].Start < locations[j].Start })
	locationCursor := 0
	var added []maskEdit
	cursor := 0
	for _, site := range sites {
		if site.start < cursor {
			continue
		}
		blocked := false
		for locationCursor < len(locations) && locations[locationCursor].End <= site.start {
			b.step()
			locationCursor++
		}
		if locationCursor < len(locations) {
			b.step()
			blocked = locations[locationCursor].Start < site.end
		}
		first := candidate{}
		order := site.start
		if !blocked {
			for at := sort.Search(len(edits), func(i int) bool { return edits[i].end > site.start }); at < len(edits) && edits[at].start < site.end; at++ {
				e := edits[at]
				if e.start < site.start || e.end > site.end || e.first.forced || e.quoted {
					blocked = true
					break
				}
				if first.v == nil || e.order < order {
					first = e.first
					order = e.order
				}
			}
		}
		if blocked {
			continue
		}
		added = append(added, maskEdit{start: site.start, end: site.end, first: first, order: order, number: site.key, sought: true, replacement: strconv.Itoa(numberMaskBase)})
		cursor = site.end
	}
	if len(added) == 0 {
		return edits
	}
	return mergeAddedEdits(edits, added)
}

func mergeAddedEdits(edits, added []maskEdit) []maskEdit {
	out := make([]maskEdit, 0, len(edits)+len(added))
	at := 0
	for _, e := range edits {
		for at < len(added) && added[at].end <= e.start {
			at++
		}
		if at == len(added) || e.start < added[at].start || e.end > added[at].end {
			out = append(out, e)
		}
	}
	out = append(out, added...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}

func (m *Masker) finalize() Result {
	m.resetOrdinals()
	m.finalShapes = map[string]*value{}
	defer func() { m.finalShapes = nil }()
	edits := make([][]maskEdit, len(m.texts))
	bodies := make([]*jsonBody, len(m.texts))
	numbers := map[string]*numberMask{}
	for i, t := range m.texts {
		locations := t.Locations
		if t.Placeholder {
			continue
		}
		if t.Force && t.Whole != "" {
			locations = []Location{{Start: len(t.Prefix), End: len(t.Raw) - len(t.Suffix), Value: t.Whole, JSON: t.JSON}}
		}
		if t.Body {
			bodies[i] = bodyJSON(t.Raw)
		}
		edits[i] = m.maskBodyEdits(t.Raw, false, locations, nil, bodies[i])
		if t.Body {
			if bodies[i] != nil {
				edits[i] = bodies[i].edits(t.Raw, edits[i])
			}
		}
		for _, e := range edits[i] {
			if e.number == "" {
				continue
			}
			n := numbers[e.number]
			if n == nil {
				n = &numberMask{key: e.number, index: -1}
				numbers[e.number] = n
			}
			n.sought = n.sought || e.sought
		}
	}
	if len(numbers) > 0 {
		for i, t := range m.texts {
			edits[i] = propagateNumbers(t, bodies[i], edits[i], numbers)
		}
	}
	var ordered []*numberMask
	for _, list := range edits {
		for _, e := range list {
			if e.number == "" {
				continue
			}
			n := numbers[e.number]
			if n.index < 0 {
				n.index = len(ordered)
				ordered = append(ordered, n)
			}
		}
	}
	// Only supplied values and canaries with a placed ordinal can populate value.
	for _, v := range m.values {
		if v.ordinal == 0 || v.ordinal >= m.seedNext || !m.credentialValues[v.text] || !json.Valid([]byte(v.text)) {
			continue
		}
		text := strings.Trim(v.text, " \t\r\n")
		if text == "" || text[0] != '-' && (text[0] < '0' || text[0] > '9') {
			continue
		}
		if n := numbers[decimalKey(text)]; n != nil && (n.ordinal == nil || v.ordinal < *n.ordinal) {
			ordinal := v.ordinal
			n.ordinal = &ordinal
		}
	}
	offset, confirmed := m.numberOffset(len(ordered))
	out := Result{Unconfirmed: !confirmed}
	for i, t := range m.texts {
		list := edits[i]
		for j := range list {
			if n := numbers[list[j].number]; n != nil {
				list[j].replacement = strconv.Itoa(numberMaskBase + offset + numberMaskStride*n.index)
			}
		}
		s, spans := writeMaskEdits(t.Raw, list)
		var masks []MaskSpan
		shift := 0
		for _, e := range list {
			at := e.start + shift
			if e.inner == nil {
				var ordinal *int
				if n := numbers[e.number]; n != nil {
					ordinal = n.ordinal
				}
				masks = append(masks, MaskSpan{At: at, Length: len(e.replacement), Value: ordinal})
			} else {
				for _, p := range e.inner {
					masks = append(masks, MaskSpan{At: at + p.Start, Length: p.End - p.Start})
				}
			}
			shift += len(e.replacement) - (e.end - e.start)
		}
		if t.Placeholder {
			spans = []Span{{Start: 0, End: len(s)}}
			masks = nil
		}
		if t.Force && t.Whole == "" && t.JSON {
			s = `""`
			spans = nil
			masks = nil
		}
		if t.Method && s != t.Raw {
			s = "PQLMASKED"
			spans = []Span{{Start: 0, End: len(s)}}
			masks = nil
		}
		out.Texts = append(out.Texts, s)
		out.Written = append(out.Written, spans)
		out.Masks = append(out.Masks, masks)
	}
	return out
}

func (m *Masker) numberOffset(count int) (int, bool) {
	if count == 0 {
		return 0, true
	}
	if count > (numberMaskMax-numberMaskBase)/numberMaskStride+1 {
		return 0, false
	}
	var blocked [numberMaskStride]bool
	for _, t := range m.texts {
		for i := 0; i+10 <= len(t.Raw); i++ {
			if t.Raw[i] != '2' {
				continue
			}
			v := 0
			valid := true
			for j := 0; j < 10; j++ {
				c := t.Raw[i+j]
				if c < '0' || c > '9' {
					valid = false
					break
				}
				v = v*10 + int(c-'0')
			}
			if valid && v >= numberMaskBase && v <= numberMaskMax {
				v -= numberMaskBase
				if v/numberMaskStride < count {
					blocked[v%numberMaskStride] = true
				}
			}
		}
	}
	// Each digit form has at least eight characters, leaving at most two
	// unknown digits in a ten-digit mask. Enumerate those (at most 300 per
	// form), rather than testing every form against every candidate mask.
	digitForms := map[string]bool{}
	addForm := func(s string) {
		if len(s) < 8 || len(s) > 10 {
			return
		}
		for i := range s {
			if s[i] < '0' || s[i] > '9' {
				return
			}
		}
		digitForms[s] = true
	}
	for _, v := range m.values {
		for _, p := range v.patterns {
			addForm(p.spelling)
		}
	}
	for _, v := range m.locationValues {
		if len(v.text) > 10 {
			continue
		}
		for _, f := range EncodeForms(v.text) {
			addForm(f.Text)
		}
	}
	for f := range digitForms {
		free := 10 - len(f)
		limit := 1
		for range free {
			limit *= 10
		}
		for position := 0; position <= free; position++ {
			for digits := 0; digits < limit; digits++ {
				padding := strconv.Itoa(digits)
				if free == 0 {
					padding = ""
				} else {
					padding = strings.Repeat("0", free-len(padding)) + padding
				}
				s := padding[:position] + f + padding[position:]
				v, err := strconv.Atoi(s)
				if err != nil || v < numberMaskBase || v > numberMaskMax {
					continue
				}
				v -= numberMaskBase
				if v/numberMaskStride < count {
					blocked[v%numberMaskStride] = true
				}
			}
		}
	}
	for j := 0; j < numberMaskStride; j++ {
		if !blocked[j] && numberMaskBase+j+numberMaskStride*(count-1) <= numberMaskMax {
			return j, true
		}
	}
	return 0, false
}

func (b *jsonBody) base64Bounds(c candidate) (int, int, bool) {
	i := b.containing(c.start, c.end)
	if i < 0 || b.nodes[i].kind != '"' {
		return 0, 0, false
	}
	n := b.nodes[i]
	lo, hi := n.start+1, n.end-1
	at := sort.Search(len(n.escapes), func(i int) bool { return n.escapes[i].End > c.start })
	b.step()
	if at > 0 {
		lo = n.escapes[at-1].End
	}
	if at < len(n.escapes) {
		p := n.escapes[at]
		if p.Start < c.end {
			return 0, 0, false
		}
		hi = p.Start
	}
	return lo, hi, true
}

// targetComponents visits path segments, then query values, excluding the fragment.
func targetComponents(raw string, visit func(start, end int)) {
	end := len(raw)
	if i := strings.IndexByte(raw, '#'); i >= 0 {
		end = i
	}
	pathEnd := end
	if i := strings.IndexByte(raw[:end], '?'); i >= 0 {
		pathEnd = i
	}
	for start := 0; start <= pathEnd; {
		stop := strings.IndexByte(raw[start:pathEnd], '/')
		if stop < 0 {
			stop = pathEnd
		} else {
			stop += start
		}
		visit(start, stop)
		start = stop + 1
	}
	for start := pathEnd + 1; start < end; {
		stop := strings.IndexAny(raw[start:end], "&;")
		if stop < 0 {
			stop = end
		} else {
			stop += start
		}
		if eq := strings.IndexByte(raw[start:stop], '='); eq >= 0 {
			visit(start+eq+1, stop)
		}
		start = stop + 1
	}
}
