package mcp

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// rawMembers retains source spelling after the strict reader has validated the
// complete object. It locates token spans only; all semantic reads use the
// strict value. String escapes cannot introduce structural delimiters.
func rawMembers(data []byte) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage)
	i := rawSpace(data, 0)
	if i >= len(data) || data[i] != '{' {
		return out
	}
	i++
	for {
		i = rawSpace(data, i)
		if i >= len(data) || data[i] == '}' {
			return out
		}
		end := rawEnd(data, i)
		key, valid := strictjson.Read(data[i:end], rpcBounds(), nil)
		name, ok := key.(string)
		if !valid || !ok {
			return out
		}
		i = rawSpace(data, end)
		if i >= len(data) || data[i] != ':' {
			return out
		}
		i = rawSpace(data, i+1)
		end = rawEnd(data, i)
		out[name] = data[i:end]
		i = rawSpace(data, end)
		if i >= len(data) || data[i] != ',' {
			return out
		}
		i++
	}
}
func rawArray(data []byte) []json.RawMessage {
	var out []json.RawMessage
	i := rawSpace(data, 0)
	if i >= len(data) || data[i] != '[' {
		return out
	}
	i++
	for {
		i = rawSpace(data, i)
		if i >= len(data) || data[i] == ']' {
			return out
		}
		end := rawEnd(data, i)
		out = append(out, data[i:end])
		i = rawSpace(data, end)
		if i >= len(data) || data[i] != ',' {
			return out
		}
		i++
	}
}
func rawSpace(data []byte, i int) int {
	for i < len(data) && (data[i] == ' ' || data[i] == '\n' || data[i] == '\r' || data[i] == '\t') {
		i++
	}
	return i
}
func rawEnd(data []byte, i int) int {
	depth := 0
	quoted := false
	for ; i < len(data); i++ {
		b := data[i]
		if quoted {
			if b == '\\' {
				i++
			} else if b == '"' {
				quoted = false
			}
			continue
		}
		switch b {
		case '"':
			quoted = true
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return i
			}
			depth--
			if depth == 0 {
				return i + 1
			}
		case ',', ':', ' ', '\n', '\r', '\t':
			if depth == 0 {
				return i
			}
		}
	}
	return i
}
