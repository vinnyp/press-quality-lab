package relay

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

func (h *Handler) learnBody(body []byte) {
	if len(h.cfg.ResponseBodies) == 0 {
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, pointer := range h.cfg.ResponseBodies {
		parts := []string{}
		if pointer != "" {
			parts = strings.Split(strings.TrimPrefix(pointer, "/"), "/")
		}
		for _, v := range selectParts(value, parts) {
			if text, ok := v.(string); ok && text != "" {
				h.derived[text] = true
			}
		}
	}
}
func selectParts(value any, parts []string) []any {
	if len(parts) == 0 {
		return []any{value}
	}
	token := strings.ReplaceAll(strings.ReplaceAll(parts[0], "~1", "/"), "~0", "~")
	rest := parts[1:]
	out := []any{}
	switch v := value.(type) {
	case map[string]any:
		if token == "*" {
			for _, item := range v {
				out = append(out, selectParts(item, rest)...)
			}
		} else if item, ok := v[token]; ok {
			out = append(out, selectParts(item, rest)...)
		}
	case []any:
		if token == "*" {
			for _, item := range v {
				out = append(out, selectParts(item, rest)...)
			}
		} else if n, err := strconv.Atoi(token); err == nil && n >= 0 && n < len(v) && strconv.Itoa(n) == token {
			out = append(out, selectParts(v[n], rest)...)
		}
	}
	return out
}
