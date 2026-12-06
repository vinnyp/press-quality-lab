package livemask

import (
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// PrepareMatchingBody applies QL56 body preparation after relay decoding.
// Request assertions use the same preparation on observed and expected bodies.
func PrepareMatchingBody(raw []byte, replace func(string) string, pointers []string) []byte {
	body := []byte(replace(string(raw)))
	if value, ok := strictjson.Read(body, strictjson.Bounds{Bytes: len(body), Depth: 512, NumberChars: len(body), ExponentDigits: len(body)}, nil); ok {
		if _, err := jcs.Canonical(value); err == nil {
			for _, pointer := range pointers {
				value = removeReplayPart(value, pointer)
			}
			if canonical, err := jcs.Canonical(value); err == nil {
				body = canonical
			}
		}
	}
	return body
}

func removeReplayPart(value any, pointer string) any {
	if pointer == "" {
		return nil
	}
	tokens := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	var remove func(any, []string) any
	remove = func(value any, tokens []string) any {
		token := strings.ReplaceAll(strings.ReplaceAll(tokens[0], "~1", "/"), "~0", "~")
		switch v := value.(type) {
		case strictjson.Object:
			for k, w := range v {
				if token == "*" || token == k {
					if len(tokens) == 1 {
						delete(v, k)
					} else {
						v[k] = remove(w, tokens[1:])
					}
				}
			}
		case strictjson.Array:
			out := strictjson.Array{}
			for i, w := range v {
				if token == "*" || token == strconv.Itoa(i) {
					if len(tokens) == 1 {
						continue
					}
					w = remove(w, tokens[1:])
				}
				out = append(out, w)
			}
			return out
		}
		return value
	}
	return remove(value, tokens)
}
