package decide

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// comparisonValue adapts the shared body/output reader's ordered objects to
// JCS, keeping scalars without a canonical spelling intact for byte fallback.
func comparisonValue(v any) any {
	switch x := v.(type) {
	case syncObject:
		out := strictjson.Object{}
		for _, m := range x {
			if m.rawName != "" {
				return x
			}
			out[m.name] = comparisonValue(m.value)
		}
		return out
	case strictjson.Array:
		out := strictjson.Array{}
		for _, w := range x {
			out = append(out, comparisonValue(w))
		}
		return out
	default:
		return v
	}
}

// removeComparisonJSON removes members/items without reencoding the remaining
// bytes. This matters when a retained scalar has no RFC 8785 representation.
// Its caller has already validated the document with the shared JSON reader.
func removeComparisonJSON(raw []byte, pointer string) []byte {
	if pointer == "" {
		return []byte("null")
	}
	tokens := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	for i, p := range tokens {
		tokens[i] = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	type segment struct {
		name    string
		invalid bool
	}
	matches := func(path []segment) bool {
		if len(path) != len(tokens) {
			return false
		}
		for i, p := range path {
			if tokens[i] != "*" && (p.invalid || tokens[i] != p.name) {
				return false
			}
		}
		return true
	}
	var walk func([]segment) ([]byte, error)
	walk = func(path []segment) ([]byte, error) {
		start := int(d.InputOffset())
		for start < len(raw) && strings.ContainsRune(" \t\r\n:,", rune(raw[start])) {
			start++
		}
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		delim, container := token.(json.Delim)
		if !container {
			return raw[start:int(d.InputOffset())], nil
		}
		out := append([]byte{}, raw[start:int(d.InputOffset())]...)
		last := int(d.InputOffset())
		kept := 0
		for i := 0; d.More(); i++ {
			segmentStart := int(d.InputOffset())
			name := strconv.Itoa(i)
			invalid := false
			if delim == '{' {
				key, err := d.Token()
				if err != nil {
					return nil, err
				}
				var ok bool
				name, ok = key.(string)
				if !ok {
					panic("validated object member")
				}
				rawKey := bytes.TrimLeft(raw[segmentStart:int(d.InputOffset())], " ,\t\r\n")
				_, valid := strictjson.Read(rawKey, syncJSONBounds(), nil)
				invalid = !valid
			}
			valueStart := int(d.InputOffset())
			for valueStart < len(raw) && strings.ContainsRune(" \t\r\n:,", rune(raw[valueStart])) {
				valueStart++
			}
			childPath := append(append([]segment{}, path...), segment{name, invalid})
			child, err := walk(childPath)
			if err != nil {
				return nil, err
			}
			last = int(d.InputOffset())
			if matches(childPath) {
				continue
			}
			prefix := raw[segmentStart:valueStart]
			if kept == 0 {
				i := 0
				for i < len(prefix) && strings.ContainsRune(" \t\r\n", rune(prefix[i])) {
					i++
				}
				if i < len(prefix) && prefix[i] == ',' {
					prefix = append(append([]byte{}, prefix[:i]...), prefix[i+1:]...)
				}
			}
			out = append(out, prefix...)
			out = append(out, child...)
			kept++
		}
		if _, err := d.Token(); err != nil {
			return nil, err
		}
		return append(out, raw[last:int(d.InputOffset())]...), nil
	}
	value, err := walk(nil)
	if err != nil {
		panic("validated comparison JSON")
	}
	start := len(raw) - len(bytes.TrimLeft(raw, " \t\r\n"))
	out := append([]byte{}, raw[:start]...)
	out = append(out, value...)
	return append(out, raw[int(d.InputOffset()):]...)
}

// RemoveLiveCredentialParts removes credential locations without canonicalizing
// retained text, preserving raw spelling for the computation feed.
func RemoveLiveCredentialParts(raw []byte, pointers []string) []byte {
	if len(syncReadParts(raw, "", false)) != 1 {
		return raw
	}
	for _, p := range pointers {
		raw = removeComparisonJSON(raw, p)
	}
	return raw
}
