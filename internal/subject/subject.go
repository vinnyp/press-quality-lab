// Package subject validates subject-file bytes without deriving checks or reading files.
package subject

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// File retains all schema fields, including placeholders and exact literal numbers.
// Objects and arrays use the shared strictjson value types.
type File = strictjson.Object

// Error identifies a rejecting rule without exposing subject values.
type Error struct{ Rule, Part string }

func (e *Error) Error() string {
	if e.Part != "" {
		return e.Rule + ": invalid subject file: " + e.Part
	}
	return e.Rule + ": invalid subject file"
}

// Parse checks strict reading, schema shape and declaration semantics. File
// evidence is supplied separately by the grade reader through ParseWithFiles.
func Parse(data []byte) (File, *Error) { return ParseWithFiles(data, nil) }

// ParseWithFiles combines file evidence with declaration checks in E-9 order.
// The callback is the caller's sole file reader and must tolerate invalid shapes.
func ParseWithFiles(data []byte, inspect func(File) []string) (File, *Error) {
	value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		return nil, &Error{Rule: "QS2"}
	}
	root, ok := value.(strictjson.Object)
	if !ok {
		return nil, &Error{Rule: "QS2"}
	}
	failures := map[string]bool{}
	if root["subject_file_version"] != "1.0" && root["subject_file_version"] != "1.1" && root["subject_file_version"] != "1.2" && root["subject_file_version"] != "1.3" && root["subject_file_version"] != "1.4" {
		failures["QS1"] = true
	}
	if _, exists := root["steering"]; exists && root["subject_file_version"] != "1.2" && root["subject_file_version"] != "1.3" && root["subject_file_version"] != "1.4" {
		failures["QS1"] = true
	}
	version13Availability(root, failures)
	version14Availability(root, failures)
	tree := subjectShape()
	if root["subject_file_version"] == "1.1" || root["subject_file_version"] == "1.2" || root["subject_file_version"] == "1.3" || root["subject_file_version"] == "1.4" {
		if _, exists := root["live"]; exists {
			tree.fields["live"] = liveShape()
			liveShapeRules(tree.fields["live"], "QL9")
		}
	}
	if root["subject_file_version"] == "1.2" || root["subject_file_version"] == "1.3" || root["subject_file_version"] == "1.4" {
		if v, exists := root["steering"]; exists {
			tree.fields["steering"] = &shape{kind: "any"}
			if len(steeringProblems("subject-steering", v, steeringContext(root))) != 0 {
				if _, ok := v.(File); !ok {
					failures["QS1"] = true
				}
				failures["QS2"] = true
			}
		}
	}
	if root["subject_file_version"] == "1.3" || root["subject_file_version"] == "1.4" {
		version13Shape(tree)
	}
	if root["subject_file_version"] == "1.4" {
		version14Shape(tree)
	}
	tree.check(root, failures)
	if root["subject_file_version"] == "1.0" {
		if _, exists := root["live"]; exists {
			failures["QL9"] = true
		}
	}
	if root["subject_file_version"] == "1.1" || root["subject_file_version"] == "1.2" || root["subject_file_version"] == "1.3" || root["subject_file_version"] == "1.4" {
		if _, exists := root["live"]; !exists {
			failures["QL9"] = true
		}
		liveSemantic(root, failures)
	}
	semantic(root, failures)
	if inspect != nil {
		for _, rule := range inspect(root) {
			failures[rule] = true
		}
	}
	for _, rule := range []string{
		"QS1",
		"QS3",
		"QS4",
		"QS5",
		"QS6",
		"QS7",
		"QS8",
		"QS9",
		"QS10",
		"QS11",
		"QS12",
		"QS13",
		"QP7",
		"QP10",
		"QA4",
		"QA9",
		"QL9", "QL10", "QL11", "QL12", "QL13", "QL14", "QL16", "QL17", "QL18", "QL20", "QL21", "QL39", "QL45", "QL46", "QL47", "QL48", "QL52",
		"QS2",
	} {
		if failures[rule] {
			return nil, &Error{Rule: rule, Part: declarationPart(root, rule)}
		}
	}
	return root, nil
}

type shape struct {
	variants               []*shape
	literals               []any
	expression             *regexp.Regexp
	boundRule              string
	unique, arbitraryNames bool
	nameShape              *shape
	kind                   string
	rule                   string
	min, max               int
	fields                 map[string]*shape
	item                   *shape
	choices                []*shape
	values                 []string
	nullable, placeholder  bool
	pattern                string
	schemaMax              bool
	conditionalReason      bool
	absentAllowed          bool
	excludedOptional       bool
	minRule                bool
	typeRule               string
	spellingRule           string
}

func (s *shape) check(v any, failures map[string]bool) {
	if s.kind == "any" {
		return
	}
	bad := func() {
		rule := s.rule
		if rule == "" {
			rule = "QS2"
		}
		failures[rule] = true
	}
	if v == nil && s.nullable {
		return
	}
	if o, ok := v.(strictjson.Object); ok && !s.arbitraryNames {
		if _, present := o["placeholder"]; present && len(o) == 1 {
			if s.placeholder {
				if description, ok := o["placeholder"].(string); ok && description != "" {
					if utf8.RuneCountInString(description) > 4096 {
						failures["QS2"] = true
					}
					return
				}
			}
			failures["QS5"] = true
			return
		}
	}
	if len(s.variants) > 0 {
		for _, c := range s.variants {
			if c.valid(v) {
				return
			}
		}
		if _, ok := v.(strictjson.Number); ok {
			for _, c := range s.variants {
				if c.kind == "integer" {
					c.check(v, failures)
					return
				}
			}
		}
		if o, ok := v.(strictjson.Object); ok {
			for _, c := range s.variants {
				if c.kind != "object" {
					continue
				}
				for k := range c.fields {
					if _, exists := o[k]; exists {
						c.check(v, failures)
						return
					}
				}
			}
		}
		bad()
		return
	}
	if s.literals != nil {
		for _, candidate := range s.literals {
			if strictjson.EqualJSON(candidate, v) {
				return
			}
		}
		bad()
		return
	}
	if len(s.choices) > 0 {
		o, ok := v.(strictjson.Object)
		if !ok {
			bad()
			return
		}
		for _, c := range s.choices {
			for key := range c.fields {
				if _, present := o[key]; present {
					c.check(v, failures)
					return
				}
			}
		}
		bad()
		return
	}
	switch s.kind {
	case "any":
		return
	case "string":
		x, ok := v.(string)
		if !ok && s.typeRule != "" {
			failures[s.typeRule] = true
			return
		}
		if !ok || utf8.RuneCountInString(x) < s.min || utf8.RuneCountInString(x) > s.max {
			if ok && s.boundRule != "" {
				failures[s.boundRule] = true
			} else if ok && utf8.RuneCountInString(x) > s.max && s.schemaMax {
				failures["QS2"] = true
			} else {
				bad()
			}
			return
		}
		if len(s.values) > 0 {
			found := false
			for _, candidate := range s.values {
				if x == candidate {
					found = true
				}
			}
			if !found {
				bad()
			}
		}
		if s.expression != nil && !s.expression.MatchString(x) {
			bad()
		}
		switch s.pattern {
		case "relative":
			if strings.HasPrefix(x, "/") || strings.ContainsRune(x, 0) {
				bad()
			}
		case "name", "id":
			for _, r := range x {
				if r < 32 && s.pattern == "name" {
					failures["QS11"] = true
				} else if r < 32 {
					bad()
				}
				if r == '{' || r == '}' || r == ':' {
					bad()
				}
			}
		case "env":
			for i, r := range x {
				if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
					bad()
				}
			}
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			bad()
		}
	case "integer":
		x, ok := v.(strictjson.Number)
		if !ok {
			if s.typeRule != "" {
				failures[s.typeRule] = true
			} else {
				bad()
			}
			return
		}
		n, err := strconv.ParseInt(string(x), 10, 64)
		if strings.ContainsAny(string(x), ".eE") && s.spellingRule != "" {
			failures[s.spellingRule] = true
			return
		}
		if err != nil || n < int64(s.min) || n > int64(s.max) {
			if s.boundRule != "" && !strings.ContainsAny(string(x), ".eE") {
				failures[s.boundRule] = true
			} else {
				bad()
			}
		}
	case "array":
		a, ok := v.(strictjson.Array)
		if !ok {
			if s.rule == "QS11" {
				failures["QS2"] = true
				return
			}
			bad()
			return
		}
		if len(a) < s.min || len(a) > s.max {
			if s.boundRule != "" {
				failures[s.boundRule] = true
			} else if strings.HasPrefix(s.rule, "QL") {
				bad()
			} else if s.minRule && len(a) < s.min {
				bad()
			} else if s.rule == "QS11" {
				failures["QS11"] = true
			} else {
				failures["QS2"] = true
			}
		}
		if s.unique {
			seen := map[string]bool{}
			for _, x := range a {
				k := key(x)
				if seen[k] {
					bad()
				}
				seen[k] = true
			}
		}
		for _, x := range a {
			s.item.check(x, failures)
		}
	case "object":
		o, ok := v.(strictjson.Object)
		if !ok {
			bad()
			return
		}
		if s.rule == "QP10" && o["kind"] == "seeded_state" && text(o["reason"]) == "" {
			failures["QP10"] = true
		}
		for key, c := range s.fields {
			x, present := o[key]
			if !present {
				if c.absentAllowed || c.excludedOptional && o["must_not_run"] != nil {
					continue
				}
				if c.conditionalReason && o["kind"] != "seeded_state" {
					failures["QS2"] = true
				} else {
					bad()
				}
				continue
			}
			c.check(x, failures)
		}
		for key, x := range o {
			if _, present := s.fields[key]; !present {
				if s.item == nil {
					failures["QS2"] = true
				} else {
					s.item.check(x, failures)
					if s.nameShape != nil && !s.nameShape.valid(key) || s.nameShape == nil && !s.arbitraryNames && !envName(key) {
						bad()
					}
				}
			}
		}
		if s.item != nil && len(o) > s.max {
			if s.boundRule != "" {
				failures[s.boundRule] = true
			} else {
				bad()
			}
		}
	}
}
func (s *shape) valid(v any) bool { f := map[string]bool{}; s.check(v, f); return len(f) == 0 }
func envName(v string) bool       { s := schemaText(1); s.pattern = "env"; return s.valid(v) }
func str(minimum, maximum int) *shape {
	return &shape{kind: "string", min: minimum, max: maximum}
}
func schemaText(minimum int) *shape { s := str(minimum, 4096); s.schemaMax = true; return s }
func seconds(rule string, maximum int) *shape {
	s := integer(1, maximum)
	s.typeRule = rule
	s.spellingRule = rule
	return s
}
func reason() *shape                      { s := optional(schemaText(1)); s.conditionalReason = true; return s }
func integer(minimum, maximum int) *shape { return &shape{kind: "integer", min: minimum, max: maximum} }
func array(minimum, maximum int, item *shape) *shape {
	return &shape{kind: "array", min: minimum, max: maximum, item: item}
}
func object(rule string, fields map[string]*shape) *shape {
	return &shape{kind: "object", rule: rule, fields: fields}
}
func named(rule string, s *shape) *shape { s.rule = rule; return s }
func optional(s *shape) *shape           { s.nullable = true; return s }
func fill(s *shape) *shape               { s.placeholder = true; return s }
func enumeration(values ...string) *shape {
	s := str(0, 4096)
	s.values = values
	s.schemaMax = false
	return s
}
func wordElement() *shape                { s := str(1, 256); s.typeRule = "QS7"; return s }
func words() *shape                      { return array(0, 64, str(1, 256)) }
func name() *shape                       { s := str(1, 256); s.pattern = "id"; return s }
func runbookName() *shape                { s := name(); s.pattern = "name"; return s }
func relative() *shape                   { s := schemaText(1); s.pattern = "relative"; s.rule = "QS9"; return s }
func codes() *shape                      { return optional(array(1, 256, integer(0, 255))) }
func typed(rule string, s *shape) *shape { s.typeRule = rule; return s }
func minimumRule(s *shape) *shape        { s.minRule = true; return s }
func computation() *shape {
	return object("QA4", map[string]*shape{"argv": named("QA4", minimumRule(array(1, 64, named("QA4", schemaText(0))))), "budget_seconds": seconds("QA4", 600), "declared_files": array(0, 64, schemaText(1)), "captures": array(0, 64, name())})
}
func dimension() *shape {
	return enumeration("availability", "execution", "graceful-failure", "robustness", "response-correctness", "determinism", "provenance-honesty", "completeness-signaling", "output-conformance", "flag-conformance", "bounding", "discoverability", "error-message-quality", "token-economy", "side-effect-integrity", "idempotency", "destructive-guard", "pii-secret-hygiene")
}

func subjectShape() *shape {
	facts := object("QS4", map[string]*shape{})
	for _, key := range []string{"read_only", "has_destructive_ops", "store_backed", "has_cli"} {
		facts.fields[key] = fill(named("QS4", &shape{kind: "boolean"}))
	}
	facts.fields["bounding"] = fill(named("QS4", enumeration("none", "declared")))
	command := object("QS6", map[string]*shape{"words": named("QS6", words()), "class": fill(named("QS6", enumeration("safe", "destructive"))), "writes": fill(named("QS6", &shape{kind: "boolean"})), "exit_codes": named("QS6", codes()), "byte_bound": typed("QS6", optional(integer(1, 1073741824))), "budget_seconds": seconds("QS6", 3600)})
	expected := &shape{choices: []*shape{object("", map[string]*shape{"literal": {kind: "any"}}), object("QA4", map[string]*shape{"computation": computation()})}}
	check := object("", map[string]*shape{"dimension": dimension(), "predicate": named("QA9", enumeration("exit_code", "stdout_equals", "stdout_json_equals", "stdout_contains", "stdout_not_contains", "stderr_contains", "stdout_bytes_at_most", "json_path_equals", "row_count", "stdout_empty")), "path": optional(str(0, 1024)), "expected": expected, "precondition": optional(object("", map[string]*shape{"computation": computation()})), "exit_codes": codes()})
	step := object("", map[string]*shape{"name": runbookName(), "words": words(), "budget_seconds": integer(1, 3600), "checks": array(1, 64, check)})
	env := &shape{kind: "object", max: 64, item: named("QS7", schemaText(0))}
	secret := optional(fill(object("QP10", map[string]*shape{"path": relative(), "kind": named("QP10", enumeration("credential", "seeded_state")), "reason": reason(), "token": named("QP10", str(8, 256)), "commands": named("QP10", minimumRule(array(1, 64, words())))})))
	return object("QS3", map[string]*shape{
		"subject_file_version": {kind: "any"}, "binary": fill(schemaText(1)), "facts": facts, "commands": named("QS11", array(0, 512, command)), "declared_count": fill(integer(0, 100000)), "seed": fill(optional(schemaText(1))), "store": fill(optional(relative())),
		"offline": array(0, 256, object("QS7", map[string]*shape{"applies_to": named("QS7", array(1, 1024, named("QS7", array(0, 64, wordElement())))), "args": array(0, 64, schemaText(0)), "env": env})), "bookkeeping": array(0, 256, relative()), "secret": secret,
		"runbooks": array(0, 1024, object("", map[string]*shape{"name": runbookName(), "steps": array(1, 256, step)})), "markers": named("QS11", array(0, 1024, object("", map[string]*shape{"record": name(), "dimension": dimension()}))), "prompts": object("", map[string]*shape{"version": str(0, 64)}),
	})
}
