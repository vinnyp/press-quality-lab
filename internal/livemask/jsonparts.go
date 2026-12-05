package livemask

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
)

// ResponseLocationSpans selects credential parts without reserializing JSON:
// non-string values are learned exactly as their original JSON text appears.
func ResponseLocationSpans(raw string, pointers []string) ([]Location, error) {
	if len(pointers) == 0 || !json.Valid([]byte(raw)) {
		return nil, nil
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	var selectors [][]string
	for _, pointer := range pointers {
		var tokens []string
		if pointer != "" {
			if !strings.HasPrefix(pointer, "/") {
				return nil, errors.New("invalid response credential pointer")
			}
			tokens = strings.Split(pointer[1:], "/")
			for i, token := range tokens {
				tokens[i] = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
			}
		}
		selectors = append(selectors, tokens)
	}
	var out []Location
	var path []string
	var walk func() error
	walk = func() error {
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
					path = append(path, name)
					if err := walk(); err != nil {
						return err
					}
					path = path[:len(path)-1]
				}
			case '[':
				for n := 0; d.More(); n++ {
					path = append(path, strconv.Itoa(n))
					if err := walk(); err != nil {
						return err
					}
					path = path[:len(path)-1]
				}
			default:
				return errors.New("invalid JSON delimiter")
			}
			if _, err := d.Token(); err != nil {
				return err
			}
		}
		for _, tokens := range selectors {
			if len(tokens) != len(path) {
				continue
			}
			matches := true
			for i, token := range tokens {
				if token != "*" && token != path[i] {
					matches = false
					break
				}
			}
			if matches {
				end := int(d.InputOffset())
				value := raw[start:end]
				if sv != nil {
					value = *sv
				}
				out = append(out, Location{Start: start, End: end, Value: value, JSON: true})
				break
			}
		}
		return nil
	}
	if err := walk(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("response body is not one JSON value")
	}
	return out, nil
}
