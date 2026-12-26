package recording

import (
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// validateMasks reads provenance in stored byte coordinates, including decoded
// body bytes. Ordinal identity is shared by every exchange in the set.
func validateMasks(row strictjson.Object, ordinals map[string]string) bool {
	masks, ok := row["masks"].(strictjson.Object)
	if !ok {
		return false
	}
	request, requestOK := row["request"].(strictjson.Object)
	if !requestOK {
		request = nil
	}
	response, responseOK := row["response"].(strictjson.Object)
	if !responseOK {
		response = nil
	}
	requestBody, responseBody := string(recordedBody(request)), string(recordedBody(response))
	for _, field := range []string{"target", "request_headers", "request_body", "response_headers", "response_body", "location"} {
		list, ok := masks[field].(strictjson.Array)
		if !ok {
			return false
		}
		previousGroup, previousEnd := int64(-1), int64(0)
		for _, v := range list {
			span, ok := v.(strictjson.Object)
			if !ok {
				return false
			}
			at, aok := replayInteger(span["at"])
			length, lok := replayInteger(span["length"])
			if !aok || !lok || at < 0 || length <= 0 {
				return false
			}
			text, group, ok := maskSpanText(row, field, span, requestBody, responseBody)
			if !ok {
				return false
			}
			if at > int64(len(text)) || length > int64(len(text))-at || group < previousGroup || group == previousGroup && at < previousEnd {
				return false
			}
			previousGroup, previousEnd = group, at+length
			if span["value"] != nil {
				ordinalValue, ok := span["value"].(strictjson.Number)
				if !ok {
					return false
				}
				ordinal := strictjson.Normalize(ordinalValue)
				number := text[at : at+length]
				n, err := strconv.ParseUint(number, 10, 32)
				if err != nil || len(number) != 10 || n < 2000000000 || n > 2147483647 {
					return false
				}
				if old, exists := ordinals[ordinal]; exists && old != number {
					return false
				}
				ordinals[ordinal] = number
			}
		}
	}
	return true
}

func (r *Replayer) readNumberMasks(row strictjson.Object) {
	masks, masksOK := row["masks"].(strictjson.Object)
	if !masksOK {
		masks = nil
	}
	request, requestOK := row["request"].(strictjson.Object)
	if !requestOK {
		request = nil
	}
	response, responseOK := row["response"].(strictjson.Object)
	if !responseOK {
		response = nil
	}
	requestBody, responseBody := string(recordedBody(request)), string(recordedBody(response))
	for field, value := range masks {
		list, listOK := value.(strictjson.Array)
		if !listOK {
			list = nil
		}
		for _, v := range list {
			span, spanOK := v.(strictjson.Object)
			if !spanOK {
				span = nil
			}
			at, aok := replayInteger(span["at"])
			length, lok := replayInteger(span["length"])
			if !aok || !lok {
				continue
			}
			text, _, ok := maskSpanText(row, field, span, requestBody, responseBody)
			if !ok {
				continue
			}
			if at < 0 || length != 10 || at > int64(len(text))-length {
				continue
			}
			number := text[at : at+length]
			n, err := strconv.ParseUint(number, 10, 32)
			if err != nil || n < 2000000000 || n > 2147483647 {
				continue
			}
			r.numberMasks[number] = true
			if ordinal, ok := replayInteger(span["value"]); ok && ordinal > 0 && uint64(ordinal) <= uint64(^uint(0)>>1) {
				r.numberOrdinals[int(ordinal)] = number
			}
		}
	}
}

// NumberMasks returns the set's validated number masks before canary placement.
func (s *ReplaySet) NumberMasks() map[string]bool {
	r := &Replayer{numberMasks: map[string]bool{}, numberOrdinals: map[int]string{}}
	for _, rows := range s.Exchanges {
		for _, row := range rows {
			r.readNumberMasks(row)
		}
	}
	return r.numberMasks
}

// maskSpanText resolves both validation and replay spans in stored coordinates.
// Decoded bodies are shared by every span in the row.
func maskSpanText(row strictjson.Object, field string, span strictjson.Object, requestBody, responseBody string) (string, int64, bool) {
	request, requestOK := row["request"].(strictjson.Object)
	if !requestOK {
		request = nil
	}
	response, responseOK := row["response"].(strictjson.Object)
	if !responseOK {
		response = nil
	}
	group := int64(0)
	text := ""
	switch field {
	case "target":
		text = replayString(request["target"])
	case "request_body":
		text = requestBody
	case "response_body":
		text = responseBody
	case "request_headers", "response_headers":
		message := request
		if field == "response_headers" {
			message = response
		}
		headers, headersOK := message["headers"].(strictjson.Array)
		if !headersOK {
			headers = nil
		}
		var ok bool
		group, ok = replayInteger(span["header"])
		if !ok || group < 0 || group >= int64(len(headers)) {
			return "", 0, false
		}
		pair, ok := headers[group].(strictjson.Array)
		if !ok || len(pair) != 2 {
			return "", 0, false
		}
		text = replayString(pair[1])
	case "location":
		location, ok := row["location"].(strictjson.Object)
		if !ok {
			return "", 0, false
		}
		member := replayString(span["member"])
		if member == "rewritten" {
			group = 1
		} else if member != "original" {
			return "", 0, false
		}
		value, ok := location[member].(string)
		if !ok {
			return "", 0, false
		}
		text = value
	}
	return text, group, true
}
