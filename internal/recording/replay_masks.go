package recording

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ReplayBodyMasks reads only the decoded response body. Version 2 provenance
// distinguishes masks from identical text supplied by the API itself.
func ReplayBodyMasks(version string, row strictjson.Object) (masked, broken bool) {
	response, responseOK := row["response"].(strictjson.Object)
	if !responseOK {
		response = nil
	}
	if response == nil || row["closed"] == "bound" {
		return false, false
	}
	if version == "2" {
		masks, masksOK := row["masks"].(strictjson.Object)
		if !masksOK {
			masks = nil
		}
		spans, spansOK := masks["response_body"].(strictjson.Array)
		if !spansOK {
			spans = nil
		}
		return len(spans) > 0, false
	}
	body := string(recordedBody(response))
	spans := replayMaskSpans(body)
	if len(spans) == 0 {
		return false, false
	}
	headers, headersOK := response["headers"].(strictjson.Array)
	if !headersOK {
		headers = nil
	}
	content := ""
	for _, v := range headers {
		pair, pairOK := v.(strictjson.Array)
		if !pairOK {
			pair = nil
		}
		if len(pair) == 2 && strings.EqualFold(replayString(pair[0]), "Content-Type") {
			content = strings.ToLower(strings.TrimSpace(strings.SplitN(replayString(pair[1]), ";", 2)[0]))
			break
		}
	}
	if content != "application/json" && !strings.HasSuffix(content, "+json") || json.Valid([]byte(body)) {
		return true, false
	}
	var repaired strings.Builder
	at := 0
	for _, span := range spans {
		repaired.WriteString(body[at:span.Start])
		repaired.WriteByte('1')
		at = span.End
	}
	repaired.WriteString(body[at:])
	return true, json.Valid([]byte(repaired.String()))
}

var replayMaskOnce sync.Once
var replayMaskPattern *regexp.Regexp

// The language is finite but has 2^32 ordinals. Each encoded block depends on
// at most three input bytes. Enumerating those blocks keeps the expression
// exact, including the boundary sextets of the offset base64 forms.
func replayMaskRegexp() *regexp.Regexp {
	replayMaskOnce.Do(func() {
		const template = "pqlmasked00000000"
		forms := livemask.EncodeForms(template)
		var patterns []string
		for f, base := range forms {
			groups := [][]int{}
			base64Form := strings.HasPrefix(base.Name, "base64")
			offset := 0
			if f >= 16 {
				offset = (f - 16) % 3
			}
			for i := 9; i < len(template); i++ {
				if base64Form && len(groups) > 0 && (i+offset)/3 == (groups[len(groups)-1][0]+offset)/3 {
					groups[len(groups)-1] = append(groups[len(groups)-1], i)
				} else {
					groups = append(groups, []int{i})
				}
			}
			var pattern strings.Builder
			end := 0
			for _, group := range groups {
				values := map[string]bool{}
				var enumerate func([]byte, int)
				enumerate = func(raw []byte, n int) {
					if n == len(group) {
						values[livemask.EncodeForms(string(raw))[f].Text] = true
						return
					}
					for _, digit := range "0123456789abcdef" {
						raw[group[n]] = byte(digit)
						enumerate(raw, n+1)
					}
				}
				enumerate([]byte(template), 0)
				left, right := len(base.Text), 0
				for value := range values {
					for i := range value {
						if value[i] != base.Text[i] {
							left = min(left, i)
							right = max(right, i+1)
						}
					}
				}
				if right == 0 {
					continue
				}
				pattern.WriteString(regexp.QuoteMeta(base.Text[end:left]))
				fragments := map[string]bool{}
				for value := range values {
					fragments[value[left:right]] = true
				}
				sorted := make([]string, 0, len(fragments))
				for value := range fragments {
					sorted = append(sorted, regexp.QuoteMeta(value))
				}
				sort.Strings(sorted)
				pattern.WriteString("(?:" + strings.Join(sorted, "|") + ")")
				end = right
			}
			pattern.WriteString(regexp.QuoteMeta(base.Text[end:]))
			patterns = append(patterns, pattern.String())
		}
		replayMaskPattern = regexp.MustCompile(strings.Join(patterns, "|"))
		replayMaskPattern.Longest()
	})
	return replayMaskPattern
}

func replayMaskSpans(body string) []livemask.Span {
	pattern := replayMaskRegexp()
	var spans []livemask.Span
	for _, mode := range []int{0, 1, 2} {
		text, positions := replayMaskNormalized(body, mode)
		for at := 0; at < len(text); {
			match := pattern.FindStringIndex(text[at:])
			if match == nil {
				break
			}
			start, end := at+match[0], at+match[1]
			at = start + 1
			if positions != nil {
				start, end = positions[start], positions[end-1]+1
			}
			spans = append(spans, livemask.Span{Start: start, End: end})
		}
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].Start != spans[j].Start {
			return spans[i].Start < spans[j].Start
		}
		return spans[i].End > spans[j].End
	})
	var selected []livemask.Span
	for _, span := range spans {
		if len(selected) == 0 || span.Start >= selected[len(selected)-1].End {
			selected = append(selected, span)
		}
	}
	return selected
}

// Normalized matches retain original coordinates, including removed bytes
// between their first and last characters, as QL23 requires.
func replayMaskNormalized(s string, mode int) (string, []int) {
	if mode == 0 {
		return s, nil
	}
	var b strings.Builder
	var positions []int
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
