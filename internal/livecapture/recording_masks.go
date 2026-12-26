package livecapture

import "github.com/vinnyp/press-quality-lab/internal/livemask"

func (t relayStoredText) masks(r livemask.Result) []map[string]any {
	out := make([]map[string]any, 0)
	if t.ref < 0 || t.ref >= len(r.Masks) {
		return out
	}
	for _, span := range r.Masks[t.ref] {
		out = append(out, map[string]any{"at": span.At, "length": span.Length, "value": span.Value})
	}
	return out
}
func headerMasks(headers []relayStoredHeader, r livemask.Result) []map[string]any {
	out := make([]map[string]any, 0)
	for i, h := range headers {
		for _, span := range h.value.masks(r) {
			span["header"] = i
			out = append(out, span)
		}
	}
	return out
}
func (p *relayExchangePlan) maskLists(r livemask.Result) map[string]any {
	lists := map[string]any{"target": p.target.masks(r), "request_headers": headerMasks(p.requestHeaders, r), "request_body": p.requestBody.masks(r), "response_headers": headerMasks(p.responseHeaders, r), "response_body": p.responseBody.masks(r), "location": []map[string]any{}}
	if p.cut {
		lists["request_body"] = []map[string]any{}
		lists["response_body"] = []map[string]any{}
	}
	location := make([]map[string]any, 0)
	if p.attr.OriginalLocation != "" {
		for _, entry := range []struct {
			member string
			text   relayStoredText
		}{{"original", p.originalLocation}, {"rewritten", p.rewrittenLocation}} {
			for _, span := range entry.text.masks(r) {
				span["member"] = entry.member
				location = append(location, span)
			}
		}
	}
	lists["location"] = location
	return lists
}

// The schema bounds each list independently of its text's byte bound.
const recordingMaskListLimit = 1048576

func (p *relayExchangePlan) boundMaskLists(m *livemask.Masker, r *livemask.Result, limit int) bool {
	if !p.recordMasks {
		return false
	}
	over := func(t relayStoredText) bool { return t.ref >= 0 && t.ref < len(r.Masks) && len(r.Masks[t.ref]) > limit }
	changed := false
	for _, headers := range [][]relayStoredHeader{p.requestHeaders, p.responseHeaders} {
		for _, h := range headers {
			if over(h.value) {
				h.value.replace(m, r, "pqlheader")
				changed = true
			}
		}
	}
	if !p.cut && (over(p.target) || over(p.requestBody) || over(p.responseBody)) {
		p.cut = true
		p.target.replace(m, r, "pqlheader")
		p.requestBody.replace(m, r, "")
		p.responseBody.replace(m, r, "")
		changed = true
	}
	return changed
}
