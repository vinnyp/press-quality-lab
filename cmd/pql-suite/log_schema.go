package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

// schemaAccepts implements the vocabulary used by the two closed QR11 schemas.
// Unknown keywords encountered during validation fail closed.
func schemaAccepts(schema map[string]any, value any, root map[string]any) (bool, error) {
	valid := true
	for key, rule := range schema {
		switch key {
		case "$schema", "$id", "title", "description", "$defs":
		case "$ref":
			ref, ok := rule.(string)
			if !ok || !strings.HasPrefix(ref, "#/") {
				return false, fmt.Errorf("unsupported schema reference")
			}
			var target any = root
			for _, part := range strings.Split(ref[2:], "/") {
				m, ok := target.(map[string]any)
				if !ok {
					return false, fmt.Errorf("schema reference")
				}
				target = m[part]
			}
			m, ok := target.(map[string]any)
			if !ok {
				return false, fmt.Errorf("schema reference")
			}
			held, err := schemaAccepts(m, value, root)
			if err != nil {
				return false, err
			}
			valid = valid && held
		case "const":
			valid = valid && reflect.DeepEqual(value, rule)
		case "enum":
			choices, ok := rule.([]any)
			if !ok {
				return false, fmt.Errorf("schema enum")
			}
			found := false
			for _, choice := range choices {
				found = found || reflect.DeepEqual(value, choice)
			}
			valid = valid && found
		case "oneOf":
			choices, ok := rule.([]any)
			if !ok {
				return false, fmt.Errorf("schema oneOf")
			}
			count := 0
			for _, choice := range choices {
				m, ok := choice.(map[string]any)
				if !ok {
					return false, fmt.Errorf("schema branch")
				}
				held, err := schemaAccepts(m, value, root)
				if err != nil {
					return false, err
				}
				if held {
					count++
				}
			}
			valid = valid && count == 1
		case "type":
			held := false
			switch rule {
			case "object":
				_, held = value.(map[string]any)
			case "array":
				_, held = value.([]any)
			case "string":
				_, held = value.(string)
			case "boolean":
				_, held = value.(bool)
			case "integer":
				n, ok := value.(float64)
				held = ok && n == float64(int64(n))
			case "null":
				held = value == nil
			default:
				return false, fmt.Errorf("unsupported schema type")
			}
			valid = valid && held
		case "required":
			names, ok := rule.([]any)
			if !ok {
				return false, fmt.Errorf("schema required")
			}
			if m, ok := value.(map[string]any); ok {
				for _, name := range names {
					s, ok := name.(string)
					if !ok {
						return false, fmt.Errorf("schema field")
					}
					_, held := m[s]
					valid = valid && held
				}
			}
		case "additionalProperties":
			if rule != false {
				return false, fmt.Errorf("schema additionalProperties")
			}
			if m, ok := value.(map[string]any); ok {
				props, ok := schema["properties"].(map[string]any)
				if !ok {
					return false, fmt.Errorf("schema properties")
				}
				for name := range m {
					_, held := props[name]
					valid = valid && held
				}
			}
		case "properties":
			props, ok := rule.(map[string]any)
			if !ok {
				return false, fmt.Errorf("schema properties")
			}
			if m, ok := value.(map[string]any); ok {
				for name, sub := range props {
					if v, exists := m[name]; exists {
						s, ok := sub.(map[string]any)
						if !ok {
							return false, fmt.Errorf("schema property")
						}
						held, err := schemaAccepts(s, v, root)
						if err != nil {
							return false, err
						}
						valid = valid && held
					}
				}
			}
		case "items":
			sub, ok := rule.(map[string]any)
			if !ok {
				return false, fmt.Errorf("schema items")
			}
			if a, ok := value.([]any); ok {
				for _, v := range a {
					held, err := schemaAccepts(sub, v, root)
					if err != nil {
						return false, err
					}
					valid = valid && held
				}
			}
		case "minimum", "maximum", "minItems", "maxItems":
			limit, ok := rule.(float64)
			if !ok {
				return false, fmt.Errorf("schema bound")
			}
			if n, ok := value.(float64); ok {
				valid = valid && (key != "minimum" || n >= limit) && (key != "maximum" || n <= limit)
			}
			if a, ok := value.([]any); ok {
				valid = valid && (key != "minItems" || float64(len(a)) >= limit) && (key != "maxItems" || float64(len(a)) <= limit)
			}
		case "pattern":
			pattern, ok := rule.(string)
			if !ok {
				return false, fmt.Errorf("schema pattern")
			}
			pattern = strings.Replace(pattern, `^(?![\s\S]*[\n\r])`, "^", 1)
			re, err := regexp.Compile(pattern)
			if err != nil {
				return false, err
			}
			if s, ok := value.(string); ok {
				valid = valid && !strings.ContainsAny(s, "\r\n") && re.MatchString(s)
			}
		default:
			return false, fmt.Errorf("unsupported schema keyword %s", key)
		}
	}
	return valid, nil
}

func validateDocument(schemaBytes, data []byte) error {
	var schema map[string]any
	if err := json.Unmarshal(schemaBytes, &schema); err != nil {
		return err
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	accepted, err := schemaAccepts(schema, value, schema)
	if err != nil {
		return err
	}
	if !accepted {
		return fmt.Errorf("value outside evidence closed form")
	}
	return nil
}
