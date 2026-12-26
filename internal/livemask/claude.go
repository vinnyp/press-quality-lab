package livemask

import (
	"github.com/vinnyp/press-quality-lab/internal/credentialtext"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// NewClaudeCredential holds only the Claude credential's full QL23 forms.
// Keep it separate from the masker handed to the gateway and relay.
func NewClaudeCredential(value string) *Masker {
	m := New([]Credential{{Value: value}}, nil)
	m.fullOnly = true
	return m
}

var claudeShape = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{20,}`)

// ArtifactSpans combines independent maskers in original byte coordinates.
// The additional LS23 shape is never learned by the subject's masker.
func ArtifactSpans(raw string, maskers ...*Masker) ([]Span, int) {
	var spans []Span
	longest := 27
	for _, m := range maskers {
		if m != nil {
			found, size := m.StreamSpans(raw)
			spans = append(spans, found...)
			longest = max(longest, size)
		}
	}

	for reading := range readings(raw) {
		mode := reading.Mode
		if mode != 0 && mode != 1 {
			continue
		}
		text, positions := reading.Text, reading.Positions
		for _, match := range claudeShape.FindAllStringIndex(text, -1) {
			start, end := match[0], match[1]
			if positions != nil {
				start, end = positions[start].Start, positions[end-1].End
			}
			spans = append(spans, Span{Start: start, End: end})
			if end == len(raw) {
				longest = max(longest, len(raw)-start)
			}
		}
	}

	return spans, longest
}

// MaskArtifact uses asterisks outside recording sets, keeping generated spans
// in the output's byte coordinates for every masker's confirm scan.
func MaskArtifact(raw string, maskers ...*Masker) (string, []Span) {
	spans, _ := ArtifactSpans(raw, maskers...)
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	var merged []Span
	for _, span := range spans {
		if len(merged) > 0 && span.Start <= merged[len(merged)-1].End {
			merged[len(merged)-1].End = max(merged[len(merged)-1].End, span.End)
		} else {
			merged = append(merged, span)
		}
	}
	var out strings.Builder
	var written []Span
	cursor := 0
	for _, span := range merged {
		out.WriteString(raw[cursor:span.Start])
		start := out.Len()
		out.WriteString(strings.Repeat("*", utf8.RuneCountInString(raw[span.Start:span.End])))
		written = append(written, Span{Start: start, End: out.Len()})
		cursor = span.End
	}
	out.WriteString(raw[cursor:])
	return out.String(), written
}

// ArtifactTail returns the beginning of a trailing possible LS23 shape.
func ArtifactTail(raw string) int {
	const prefix = "sk-ant-"
	start := len(raw)
	for start > 0 {
		c := raw[start-1]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			break
		}
		start--
	}
	if i := strings.Index(raw[start:], prefix); i >= 0 {
		return start + i
	}
	for size := min(len(raw), len(prefix)-1); size > 0; size-- {
		if strings.HasSuffix(raw, prefix[:size]) {
			return len(raw) - size
		}
	}
	return len(raw)
}

// ScanArtifact confirms independent value masks and the additional LS23 shape.
func ScanArtifact(result Result, maskers ...*Masker) bool {
	for _, m := range maskers {
		if m != nil && m.Scan(result) {
			return true
		}
	}
	for i, text := range result.Texts {
		spans, _ := ArtifactSpans(text)
		for _, span := range spans {
			covered := false
			if i < len(result.Written) {
				for _, written := range result.Written[i] {
					if span.Start >= written.Start && span.End <= written.End {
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

// CredentialTail retains unfinished full Claude forms across stream lines.
func (m *Masker) CredentialTail(raw string) int {
	if m == nil {
		return len(raw)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.fullOnly {
		return len(raw)
	}
	end := len(raw)
	for reading := range readings(raw) {
		text, positions := reading.Text, reading.Positions
		mode := credentialtext.RemovalMode(reading.Mode)

		for _, v := range m.values {
			for _, form := range EncodeForms(v.text) {
				if mode == 2 && (form.kind < 1 || form.kind > 4) {
					continue
				}
				pattern := form.Text
				if mode == 1 || mode == 2 {
					pattern, _ = normalized(pattern, mode)
				}
				if pattern == "" {
					continue
				}
				prefix := make([]int, len(pattern))
				for i, j := 1, 0; i < len(pattern); i++ {
					for j > 0 && pattern[i] != pattern[j] {
						j = prefix[j-1]
					}
					if pattern[i] == pattern[j] {
						j++
					}
					prefix[i] = j
				}
				matched := 0
				for i := range len(text) {
					for matched > 0 && text[i] != pattern[matched] {
						matched = prefix[matched-1]
					}
					if text[i] == pattern[matched] {
						matched++
					}
					if matched == len(pattern) {
						matched = prefix[matched-1]
					}
				}
				if matched > 0 {
					start := len(text) - matched
					if positions != nil {
						start = positions[start].Start
					}
					end = min(end, start)
				}
			}
		}
	}
	return end
}
