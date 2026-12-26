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
	request, _ := row["request"].(strictjson.Object)
	response, _ := row["response"].(strictjson.Object)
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
				headers, _ := message["headers"].(strictjson.Array)
				var ok bool
				group, ok = replayInteger(span["header"])
				if !ok || group < 0 || group >= int64(len(headers)) {
					return false
				}
				pair, ok := headers[group].(strictjson.Array)
				if !ok || len(pair) != 2 {
					return false
				}
				text = replayString(pair[1])
			case "location":
				location, ok := row["location"].(strictjson.Object)
				if !ok {
					return false
				}
				member := replayString(span["member"])
				if member == "rewritten" {
					group = 1
				} else if member != "original" {
					return false
				}
				value, ok := location[member].(string)
				if !ok {
					return false
				}
				text = value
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
	masks, _ := row["masks"].(strictjson.Object)
	request, _ := row["request"].(strictjson.Object)
	response, _ := row["response"].(strictjson.Object)
	requestBody, responseBody := string(recordedBody(request)), string(recordedBody(response))
	for field, value := range masks {
		list, _ := value.(strictjson.Array)
		for _, v := range list {
			span, _ := v.(strictjson.Object)
			at, aok := replayInteger(span["at"])
			length, lok := replayInteger(span["length"])
			if !aok || !lok {
				continue
			}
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
				headers, _ := message["headers"].(strictjson.Array)
				i, ok := replayInteger(span["header"])
				if !ok || i < 0 || i >= int64(len(headers)) {
					continue
				}
				pair, _ := headers[i].(strictjson.Array)
				if len(pair) != 2 {
					continue
				}
				text = replayString(pair[1])
			case "location":
				location, _ := row["location"].(strictjson.Object)
				text = replayString(location[replayString(span["member"])])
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
