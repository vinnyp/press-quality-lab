package livemask

import (
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// ReplayRecordingText applies QL56's version 2 canary substitutions. Numbers
// come only from validated mask spans; mask-like API text supplies no identity.
func (m *Masker) ReplayRecordingText(t Text, ordinals map[int]string, masks map[string]bool) string {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	var body *jsonBody
	if t.Body {
		body = bodyJSON(t.Raw)
	}
	edits := m.maskBodyEdits(t.Raw, false, nil, nil, body)
	var protectedSpans []Span
	for i := 0; i < len(t.Raw); {
		if t.Raw[i] == '%' && i+2 < len(t.Raw) && isHex(t.Raw[i+1]) && isHex(t.Raw[i+2]) {
			i += 3
			continue
		}
		if body != nil && t.Raw[i] == '\\' && i+1 < len(t.Raw) {
			if t.Raw[i+1] == 'u' {
				i += 6
			} else {
				i += 2
			}
			continue
		}
		if t.Raw[i] < '0' || t.Raw[i] > '9' {
			i++
			continue
		}
		lo := i
		for i < len(t.Raw) && t.Raw[i] >= '0' && t.Raw[i] <= '9' {
			i++
		}
		if masks[t.Raw[lo:i]] {
			protectedSpans = append(protectedSpans, Span{Start: lo, End: i})
		}
	}
	protected := func(start, end int) bool {
		i := sort.Search(len(protectedSpans), func(i int) bool { return protectedSpans[i].End > start })
		return i < len(protectedSpans) && protectedSpans[i].Start < end
	}
	kept := edits[:0]
	for _, e := range edits {
		if !protected(e.start, e.end) {
			kept = append(kept, e)
		}
	}
	edits = kept
	numbers := map[string]*numberMask{}
	values := map[string][]*value{}
	for _, v := range m.values {
		if ordinals[v.ordinal] == "" || !json.Valid([]byte(v.text)) {
			continue
		}
		raw := strings.Trim(v.text, " \t\r\n")
		if raw == "" || raw[0] != '-' && (raw[0] < '0' || raw[0] > '9') {
			continue
		}
		key := decimalKey(raw)
		numbers[key] = &numberMask{key: key, sought: true}
		values[key] = append(values[key], v)
	}
	sites := numberSites(t, body, numbers)
	addWhole := func(start, end int, decode bool) {
		raw := t.Raw[start:end]
		if decode {
			decoded, err := url.PathUnescape(raw)
			if err != nil {
				return
			}
			raw = decoded
		}
		v := m.byValue[raw]
		if v == nil || ordinals[v.ordinal] == "" {
			return
		}
		key := "placed:" + strconv.Itoa(v.ordinal)
		values[key] = []*value{v}
		sites = append(sites, numberSite{start, end, key})
	}
	if t.Target {
		end := len(t.Raw)
		if i := strings.IndexByte(t.Raw, '#'); i >= 0 {
			end = i
		}
		pathEnd := end
		if i := strings.IndexByte(t.Raw[:end], '?'); i >= 0 {
			pathEnd = i
		}
		for start := 0; start <= pathEnd; {
			stop := strings.IndexByte(t.Raw[start:pathEnd], '/')
			if stop < 0 {
				stop = pathEnd
			} else {
				stop += start
			}
			addWhole(start, stop, true)
			start = stop + 1
		}
		for start := pathEnd + 1; start < end; {
			stop := strings.IndexAny(t.Raw[start:end], "&;")
			if stop < 0 {
				stop = end
			} else {
				stop += start
			}
			if eq := strings.IndexByte(t.Raw[start:stop], '='); eq >= 0 {
				addWhole(start+eq+1, stop, true)
			}
			start = stop + 1
		}
	}
	if body != nil {
		for _, n := range body.nodes {
			if n.kind == '"' {
				addWhole(n.start+1, n.end-1, false)
			}
		}
	}
	sort.SliceStable(sites, func(i, j int) bool {
		if sites[i].start == sites[j].start {
			return sites[i].end > sites[j].end
		}
		return sites[i].start < sites[j].start
	})
	var added []maskEdit
	cursor := 0
	for _, site := range sites {
		if site.start < cursor || protected(site.start, site.end) {
			continue
		}
		var placed *value
		for _, v := range values[site.key] {
			eligible := t.Raw[site.start:site.end] == v.text
			if t.Target {
				decoded, err := url.PathUnescape(t.Raw[site.start:site.end])
				eligible = eligible || err == nil && decoded == v.text
			}
			if body != nil {
				i := body.containing(site.start, site.end)
				eligible = eligible || i >= 0 && body.nodes[i].kind == 'n' && body.nodes[i].start == site.start && body.nodes[i].end == site.end
			}
			if eligible && (placed == nil || v.ordinal < placed.ordinal) {
				placed = v
			}
		}
		if placed == nil {
			continue
		}
		blocked := false
		for i := sort.Search(len(edits), func(i int) bool { return edits[i].end > site.start }); i < len(edits) && edits[i].start < site.end; i++ {
			e := edits[i]
			if e.start < site.start || e.end > site.end {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		added = append(added, maskEdit{start: site.start, end: site.end, replacement: ordinals[placed.ordinal]})
		cursor = site.end
	}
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
	result, _ := writeMaskEdits(t.Raw, out)
	return result
}

// RequestPart identifies the boundaries used for canary replacement.
type RequestPart uint8

const (
	RequestPath RequestPart = iota
	RequestQueryName
	RequestQueryValue
	RequestBody
)

// RequestText is raw path or body text, or an already-decoded query component.
type RequestText struct {
	Raw  string
	Part RequestPart
}

// ReplayRequestText preserves the version 1 request policy.
func (m *Masker) ReplayRequestText(t RequestText) string { return m.ReplayText(t.Raw) }

// ReplayRecordingRequestText retains whole-value boundaries for decoded pairs.
func (m *Masker) ReplayRecordingRequestText(t RequestText, ordinals map[int]string, masks map[string]bool) string {
	if t.Part == RequestQueryValue {
		// Encode once to use target matching without interpreting a decoded query
		// separator or a percent sign as target syntax. Plus is never a space.
		raw := "?value=" + strings.ReplaceAll(url.QueryEscape(t.Raw), "+", "%20")
		raw = m.ReplayRecordingText(Text{Raw: raw, Target: true}, ordinals, masks)
		raw = strings.TrimPrefix(raw, "?value=")
		decoded, err := url.PathUnescape(raw)
		if err != nil {
			return raw
		}
		return decoded
	}
	return m.ReplayRecordingText(Text{Raw: t.Raw, Target: t.Part == RequestPath, Body: t.Part == RequestBody}, ordinals, masks)
}
