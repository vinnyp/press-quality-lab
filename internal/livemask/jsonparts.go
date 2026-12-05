package livemask

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
)

type jsonPart struct {
	start, end  int
	path        []string
	stringValue *string
}

// ResponseLocationSpans selects credential parts without reserializing JSON:
// non-string values are learned exactly as their original JSON text appears.
func ResponseLocationSpans(raw string, pointers []string) ([]Location, error) {
	if !json.Valid([]byte(raw)) {
		return nil, nil
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	var parts []jsonPart
	var walk func([]string) error
	walk = func(path []string) error {
		start := int(d.InputOffset())
		for start < len(raw) && bytes.ContainsRune([]byte(" \t\r\n:,"), rune(raw[start])) {
			start++
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		var sv *string
		switch v := t.(type) {
		case string:
			value := v
			sv = &value
		case json.Delim:
			switch v {
			case '{':
				for d.More() {
					key, err := d.Token()
					if err != nil {
						return err
					}
					name, ok := key.(string)
					if !ok {
						return errors.New("invalid JSON member")
					}
					if err := walk(append(append([]string{}, path...), name)); err != nil {
						return err
					}
				}
			case '[':
				for n := 0; d.More(); n++ {
					if err := walk(append(append([]string{}, path...), strconv.Itoa(n))); err != nil {
						return err
					}
				}
			default:
				return errors.New("invalid JSON delimiter")
			}
			if _, err := d.Token(); err != nil {
				return err
			}
		}
		parts = append(parts, jsonPart{start, int(d.InputOffset()), path, sv})
		return nil
	}
	if err := walk(nil); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("response body is not one JSON value")
	}
	var out []Location
	for _, part := range parts {
		for _, pointer := range pointers {
			var tokens []string
			if pointer != "" {
				if !strings.HasPrefix(pointer, "/") {
					return nil, errors.New("invalid response credential pointer")
				}
				tokens = strings.Split(pointer[1:], "/")
			}
			if len(tokens) != len(part.path) {
				continue
			}
			matches := true
			for i, token := range tokens {
				token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
				if token != "*" && token != part.path[i] {
					matches = false
					break
				}
			}
			if matches {
				value := raw[part.start:part.end]
				if part.stringValue != nil {
					value = *part.stringValue
				}
				out = append(out, Location{Start: part.start, End: part.end, Value: value, JSON: true})
				break
			}
		}
	}
	return out, nil
}
