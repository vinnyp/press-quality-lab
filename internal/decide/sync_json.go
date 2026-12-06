package decide

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Ordered objects preserve QL14 wildcard traversal order. The reader rejects
// duplicate members and extra input, retaining noncanonical scalar spellings.
type syncMember struct {
	name    string
	value   any
	rawName string
	order   string
}
type syncObject []syncMember

type syncRawString string

func syncParts(raw []byte, pointer string) []any {
	return syncReadParts(raw, pointer, false)
}
func syncReadParts(raw []byte, pointer string, output bool) []any {
	bounds := syncJSONBounds()
	if output {
		bounds = strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}
	}
	if len(raw) > bounds.Bytes || !utf8.Valid(raw) {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		start := decoder.InputOffset()
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch v := token.(type) {
		case json.Delim:
			if depth >= bounds.Depth {
				return nil, fmt.Errorf("depth")
			}
			if v == '{' {
				o := syncObject{}
				seen := map[string]bool{}
				for decoder.More() {
					keyStart := decoder.InputOffset()
					key, err := decoder.Token()
					if err != nil {
						return nil, err
					}
					name, ok := key.(string)
					if !ok {
						return nil, fmt.Errorf("object member")
					}
					rawKey := bytes.TrimLeft(raw[keyStart:decoder.InputOffset()], " ,\t\n\r")
					value, err := read(depth + 1)
					if err != nil {
						return nil, err
					}
					rawName := ""
					identity := syncStringUnits(rawKey)
					if _, valid := strictjson.Read(rawKey, bounds, nil); !valid {
						if output {
							return nil, fmt.Errorf("invalid member string")
						}
						rawName = string(rawKey)
					}
					if seen[identity] {
						return nil, fmt.Errorf("duplicate member")
					}
					seen[identity] = true
					o = append(o, syncMember{name: name, value: value, rawName: rawName, order: identity})
				}
				_, err = decoder.Token()
				return o, err
			}
			if v == '[' {
				a := strictjson.Array{}
				for decoder.More() {
					value, err := read(depth + 1)
					if err != nil {
						return nil, err
					}
					a = append(a, value)
				}
				_, err = decoder.Token()
				return a, err
			}
			return nil, fmt.Errorf("unexpected delimiter")
		case json.Number:
			text := string(v)
			if output && len(text) > bounds.NumberChars {
				return nil, fmt.Errorf("number")
			}
			if i := strings.IndexAny(text, "eE"); i >= 0 {
				exp := strings.TrimLeft(text[i+1:], "+-")
				if output && len(exp) > bounds.ExponentDigits {
					return nil, fmt.Errorf("exponent")
				}
			}
			return strictjson.Number(v), nil
		case string:
			tokenRaw := bytes.TrimLeft(raw[start:decoder.InputOffset()], " :,\t\r\n")
			if _, valid := strictjson.Read(tokenRaw, bounds, nil); !valid {
				if output {
					return nil, fmt.Errorf("invalid output string")
				}
				return syncRawString(string(tokenRaw)), nil
			}
			return v, nil
		default:
			return token, nil
		}
	}
	root, err := read(0)
	if err != nil {
		return nil
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil
	}
	values := []any{root}
	if pointer != "" {
		if !strings.HasPrefix(pointer, "/") {
			return nil
		}
		for _, part := range strings.Split(pointer[1:], "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			next := []any{}
			for _, value := range values {
				switch v := value.(type) {
				case syncObject:
					for _, member := range v {
						if part == "*" || member.rawName == "" && part == member.name {
							next = append(next, member.value)
						}
					}
				case strictjson.Array:
					for i, member := range v {
						if part == "*" || part == strconv.Itoa(i) {
							next = append(next, member)
						}
					}
				}
			}
			values = next
		}
	}

	return values
}

// UTF-16 units identify member names even when they contain an unpaired
// surrogate. This keeps duplicate detection separate from scalar text equality.
func syncStringUnits(raw []byte) string {
	var out []byte
	appendUnit := func(u uint16) { out = append(out, byte(u>>8), byte(u)) }
	for i := 1; i < len(raw)-1; {
		if raw[i] == '\\' {
			i++
			if raw[i] == 'u' {
				n, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
				if err != nil {
					panic("validated JSON escape")
				}
				appendUnit(uint16(n))
				i += 5
				continue
			}
			escaped := raw[i]
			switch escaped {
			case 'b':
				escaped = '\b'
			case 'f':
				escaped = '\f'
			case 'n':
				escaped = '\n'
			case 'r':
				escaped = '\r'
			case 't':
				escaped = '\t'
			}
			appendUnit(uint16(escaped))
			i++
			continue
		}
		r, n := utf8.DecodeRune(raw[i:])
		i += n
		if r <= 0xffff {
			appendUnit(uint16(r))
		} else {
			hi, lo := utf16.EncodeRune(r)
			appendUnit(uint16(hi))
			appendUnit(uint16(lo))
		}
	}
	return string(out)
}
