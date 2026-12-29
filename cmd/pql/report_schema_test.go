package main

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// reportSchema checks the vocabulary used by the report and its referenced
// record fields directly from the specification, refusing unknown keywords.
func reportSchema(t *testing.T, value any) {
	t.Helper()
	if err := reportSchemaError(t, value); err != nil {
		t.Fatal(err)
	}
}

func reportSchemaError(t *testing.T, value any) error {
	if t != nil {
		t.Helper()
	}
	dir := "../../" + kitpath.Current + "/schema"
	roots := map[string]map[string]any{}
	for _, name := range []string{"json-report.schema.json", "record.schema.json", "subject-file.schema.json"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err := json.Unmarshal(b, &root); err != nil {
			t.Fatal(err)
		}
		roots[name] = root
	}
	var check func(map[string]any, any, string) bool
	check = func(s map[string]any, v any, file string) bool {
		for key, rule := range s {
			switch key {
			case "$schema", "$id", "title", "description":
			case "then", "else":
				if _, ok := s["if"]; !ok {
					t.Fatal("condition without if")
				}
			case "if":
				condition, ok := rule.(map[string]any)
				if !ok {
					t.Fatal("invalid condition")
				}
				branch := "else"
				if check(condition, v, file) {
					branch = "then"
				}
				if chosen, present := s[branch]; present {
					schema, ok := chosen.(map[string]any)
					if !ok {
						t.Fatal("invalid branch")
					}
					if !check(schema, v, file) {
						return false
					}
				}
			case "not":
				schema, ok := rule.(map[string]any)
				if !ok {
					t.Fatal("invalid not")
				}
				if check(schema, v, file) {
					return false
				}
			case "$ref":
				ref, ok := rule.(string)
				if !ok {
					t.Fatal("invalid reference")
				}
				parts := strings.SplitN(ref, "#", 2)
				targetFile := file
				if parts[0] != "" {
					targetFile = parts[0]
				}
				var target any = roots[targetFile]
				if len(parts) > 1 {
					for _, part := range strings.Split(strings.TrimPrefix(parts[1], "/"), "/") {
						m, ok := target.(map[string]any)
						if !ok {
							t.Fatal("invalid reference", ref)
						}
						target = m[part]
					}
				}
				schema, ok := target.(map[string]any)
				if !ok {
					t.Fatal("missing reference", ref)
				}
				if !check(schema, v, targetFile) {
					return false
				}
			case "const":
				if !reflect.DeepEqual(v, rule) {
					return false
				}
			case "enum":
				values, ok := rule.([]any)
				if !ok {
					t.Fatal("invalid enum")
				}
				found := false
				for _, x := range values {
					found = found || reflect.DeepEqual(v, x)
				}
				if !found {
					return false
				}
			case "allOf":
				branches, ok := rule.([]any)
				if !ok {
					t.Fatal("invalid allOf")
				}
				for _, branch := range branches {
					schema, ok := branch.(map[string]any)
					if !ok {
						t.Fatal("invalid allOf branch")
					}
					if !check(schema, v, file) {
						return false
					}
				}
			case "oneOf":
				branches, ok := rule.([]any)
				if !ok {
					t.Fatal("invalid oneOf")
				}
				count := 0
				for _, branch := range branches {
					m, ok := branch.(map[string]any)
					if !ok {
						t.Fatal("invalid branch")
					}
					if check(m, v, file) {
						count++
					}
				}
				if count != 1 {
					return false
				}
			case "type":
				types, union := rule.([]any)
				if !union {
					types = []any{rule}
				}
				valid := false
				for _, kind := range types {
					matches := false
					switch kind {
					case "object":
						_, matches = v.(map[string]any)
					case "array":
						_, matches = v.([]any)
					case "string":
						_, matches = v.(string)
					case "boolean":
						_, matches = v.(bool)
					case "integer":
						n, ok := v.(float64)
						matches = ok && math.Trunc(n) == n
					case "null":
						matches = v == nil
					default:
						t.Fatal("unsupported type", kind)
					}
					valid = valid || matches
				}
				if !valid {
					return false
				}

			case "required":
				if m, ok := v.(map[string]any); ok {
					fields, ok := rule.([]any)
					if !ok {
						t.Fatal("invalid required")
					}
					for _, field := range fields {
						name, ok := field.(string)
						if !ok {
							t.Fatal("invalid field")
						}
						if _, ok := m[name]; !ok {
							return false
						}
					}
				}
			case "additionalProperties":
				if rule != false {
					t.Fatal("unsupported additionalProperties")
				}
				if m, ok := v.(map[string]any); ok {
					properties, ok := s["properties"].(map[string]any)
					if !ok {
						t.Fatal("missing properties")
					}
					for name := range m {
						if _, ok := properties[name]; !ok {
							return false
						}
					}
				}
			case "properties":
				properties, ok := rule.(map[string]any)
				if !ok {
					t.Fatal("invalid properties")
				}
				if m, ok := v.(map[string]any); ok {
					for name, sub := range properties {
						if x, present := m[name]; present {
							schema, ok := sub.(map[string]any)
							if !ok {
								t.Fatal("invalid property")
							}
							if !check(schema, x, file) {
								return false
							}
						}
					}
				}
			case "items":
				schema, ok := rule.(map[string]any)
				if !ok {
					t.Fatal("invalid items")
				}
				if a, ok := v.([]any); ok {
					for _, x := range a {
						if !check(schema, x, file) {
							return false
						}
					}
				}
			case "uniqueItems":
				if rule != true {
					t.Fatal("unsupported uniqueItems")
				}
				if a, ok := v.([]any); ok {
					for i, x := range a {
						for _, y := range a[:i] {
							if reflect.DeepEqual(x, y) {
								return false
							}
						}
					}
				}
			case "minItems", "maxItems", "minLength", "maxLength", "minimum", "maximum":
				limit, ok := rule.(float64)
				if !ok {
					t.Fatal("invalid limit")
				}
				if a, ok := v.([]any); ok && (key == "minItems" && len(a) < int(limit) || key == "maxItems" && len(a) > int(limit)) {
					return false
				}
				if number, ok := v.(float64); ok && (key == "minimum" && number < limit || key == "maximum" && number > limit) {
					return false
				}
				if text, ok := v.(string); ok && (key == "maxLength" && utf8.RuneCountInString(text) > int(limit) || key == "minLength" && utf8.RuneCountInString(text) < int(limit)) {
					return false
				}
			case "pattern":
				pattern, ok := rule.(string)
				if !ok {
					t.Fatal("invalid pattern")
				}
				re, err := regexp.Compile(pattern)
				if err != nil {
					t.Fatal(err)
				}
				if text, ok := v.(string); ok && !re.MatchString(text) {
					return false
				}
			default:
				t.Fatal("unsupported schema keyword", key)
			}
		}
		return true
	}
	if !check(roots["json-report.schema.json"], value, "json-report.schema.json") {
		return fmt.Errorf("report violates schema: %#v", value)
	}
	return nil
}

// QE23: the report's own members are refused when they break the schema.
func TestReportSchemaRefusals(t *testing.T) {
	for _, name := range []string{"Standing", "Extra", "Host", "Version", "OfflineExtra", "MissingOffline"} {
		t.Run(name, func(t *testing.T) {
			raw := []byte(`{"report_version":"6","rules":null,"offline":{"statements":[],"left_out":null,"unstated":[],"unstated_calls":[],"compared":[],"foreign_baseline":null},"listed":null,"mode":"offline","live":null,"refusal":null,"host":{"os_version":"release","os_build":null,"arch":null}}`)
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			if err := reportSchemaError(t, value); err != nil {
				t.Fatal("positive control", err)
			}
			switch name {
			case "Standing":
				value["standing"] = "none"
			case "Extra":
				value["extra"] = nil
			case "Host":
				requireFixtureType[map[string]any](t, value["host"])["os_version"] = strings.Repeat("a", 33)
			case "Version":
				value["report_version"] = "5"
			case "OfflineExtra":
				requireFixtureType[map[string]any](t, value["offline"])["extra"] = true
			case "MissingOffline":
				delete(value, "offline")
			}
			if err := reportSchemaError(t, value); err == nil {
				t.Fatal("invalid report accepted")
			}
		})
	}
}
