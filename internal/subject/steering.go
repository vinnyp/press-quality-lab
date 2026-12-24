package subject

import (
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// steeringProblems checks the steering boundary independently of collection mode.
// Named problems retain the schema keyword and location or the relationship
// which rejected the declaration, without retaining subject values.
func steeringProblems(kind string, value any, context File) []File {
	problems := []File{}
	keyword := func(k string, path strictjson.Array) { problems = append(problems, File{"keyword": k, "path": path}) }
	semantic := func(ok bool, name string) {
		if !ok {
			problems = append(problems, File{"semantic": name})
		}
	}
	var check func(string, any, strictjson.Array)
	childPath := func(path strictjson.Array, key any) strictjson.Array {
		return append(append(strictjson.Array{}, path...), key)
	}
	check = func(kind string, v any, path strictjson.Array) {
		o, ok := v.(File)
		if !ok {
			keyword("type", path)
			return
		}
		required := []string{}
		optional := map[string]bool{}
		switch kind {
		case "subject-steering":
			required = []string{"steering_version", "model", "credential", "estimate", "live_safe", "prompts"}
		case "subject-prompt":
			required = []string{"name", "text", "acceptable", "forbidden"}
			optional["declared_count"] = true
		case "credential":
			required = []string{"env", "kind"}
		case "live-safe":
			required = []string{"tool", "destructive"}
		}
		allowed := map[string]bool{}
		for _, k := range required {
			allowed[k] = true
			if _, ok := o[k]; !ok {
				keyword("required", path)
			}
		}
		for k := range optional {
			allowed[k] = true
		}
		for k := range o {
			if !allowed[k] {
				keyword("additionalProperties", path)
			}
		}
		stringField := func(k, pattern string, min, max int) {
			v, present := o[k]
			if !present {
				return
			}
			p := childPath(path, k)
			s, ok := v.(string)
			if !ok {
				keyword("type", p)
				return
			}
			if min > 0 && utf8.RuneCountInString(s) < min {
				keyword("minLength", p)
			}
			if max > 0 && utf8.RuneCountInString(s) > max {
				keyword("maxLength", p)
			}
			if pattern != "" && strings.ContainsAny(s, "\r\n") && k != "text" {
				keyword("not", p)
			}
			if pattern != "" && !regexp.MustCompile(pattern).MatchString(s) {
				keyword("pattern", p)
			}
		}
		constant := func(k, want string) {
			if v, ok := o[k]; ok && v != want {
				keyword("const", childPath(path, k))
			}
		}
		arrayField := func(k string, min, max int, element string) strictjson.Array {
			v, present := o[k]
			if !present {
				return nil
			}
			p := childPath(path, k)
			a, ok := v.(strictjson.Array)
			if !ok {
				keyword("type", p)
				return nil
			}
			if len(a) < min {
				keyword("minItems", p)
			}
			if len(a) > max {
				keyword("maxItems", p)
			}
			seen := map[string]bool{}
			for i, x := range a {
				ip := childPath(p, strictjson.Number(new(big.Int).SetInt64(int64(i)).String()))
				if element == "tool" {
					s, ok := x.(string)
					if !ok {
						keyword("type", ip)
						continue
					}
					if len(s) == 0 {
						keyword("minLength", ip)
					}
					if utf8.RuneCountInString(s) > 128 {
						keyword("maxLength", ip)
					}
					if !regexp.MustCompile(`^[A-Za-z0-9_./-]+$`).MatchString(s) {
						keyword("pattern", ip)
					}
					if seen[s] {
						keyword("uniqueItems", p)
					}
					seen[s] = true
				} else {
					check(element, x, ip)
				}
			}
			return a
		}
		switch kind {
		case "credential":
			stringField("env", `^[A-Z_][A-Z0-9_]{0,63}$`, 0, 0)
			constant("kind", "subscription")
		case "live-safe":
			stringField("tool", `^[A-Za-z0-9_./-]+$`, 1, 128)
			if v, present := o["destructive"]; present {
				if _, ok := v.(bool); !ok {
					keyword("type", childPath(path, "destructive"))
				}
			}
		case "subject-prompt":
			stringField("name", `^[a-z][a-z0-9_-]{0,63}$`, 0, 0)
			stringField("text", "^[^\x00]*$", 1, 0)
			a := arrayField("acceptable", 1, 128, "tool")
			f := arrayField("forbidden", 0, 128, "tool")
			if v, present := o["declared_count"]; present {
				p := childPath(path, "declared_count")
				n, ok := v.(strictjson.Number)
				r, valid := new(big.Rat).SetString(string(n))
				if !ok || !valid || !r.IsInt() {
					keyword("type", p)
				} else {
					if r.Cmp(big.NewRat(16, 1)) < 0 {
						keyword("minimum", p)
					}
					if r.Cmp(big.NewRat(100, 1)) > 0 {
						keyword("maximum", p)
					}
				}
			}
			if s, ok := o["text"].(string); ok {
				semantic(len(s) <= 16384, "prompt_text_bytes")
			}
			ordered := func(a strictjson.Array) bool {
				for i := 1; i < len(a); i++ {
					if text(a[i-1]) > text(a[i]) {
						return false
					}
				}
				return true
			}
			semantic(ordered(a), "acceptable_order")
			semantic(ordered(f), "forbidden_order")
			disjoint := true
			for _, x := range a {
				for _, y := range f {
					if strictjson.EqualJSON(x, y) {
						disjoint = false
					}
				}
			}
			semantic(disjoint, "prompt_sets_disjoint")
		case "subject-steering":
			constant("steering_version", "1.0")
			stringField("model", `^[a-z0-9.-]{1,64}$`, 0, 0)
			stringField("estimate", `^(0|[1-9][0-9]*)(\.[0-9]*[1-9])?$`, 0, 0)
			if v, present := o["credential"]; present {
				check("credential", v, childPath(path, "credential"))
			}
			safe := arrayField("live_safe", 0, 128, "live-safe")
			prompts := arrayField("prompts", 1, 16, "subject-prompt")
			if s, ok := o["estimate"].(string); ok {
				if n, ok := new(big.Rat).SetString(s); ok {
					semantic(n.Cmp(big.NewRat(100, 1)) <= 0, "estimate_ceiling")
				}
			}
			b, err := jcs.Canonical(o)
			semantic(err == nil && len(b) <= 1<<20, "steering_canonical_bytes")
			distinct := func(a strictjson.Array, k string) bool {
				seen := map[string]bool{}
				for _, x := range a {
					s := text(obj(x)[k])
					if seen[s] {
						return false
					}
					seen[s] = true
				}
				return true
			}
			semantic(distinct(prompts, "name"), "prompt_names_unique")
			semantic(distinct(safe, "tool"), "live_safe_tools_unique")
			m, ok := context["live_mcp"].(File)
			if ok && !placeholder(m) {
				tools := map[string]File{}
				for _, v := range arr(m["tools"]) {
					tools[text(obj(v)["name"])] = obj(v)
				}
				declared := true
				for _, v := range prompts {
					for _, k := range []string{"acceptable", "forbidden"} {
						for _, n := range arr(obj(v)[k]) {
							if tools[text(n)] == nil {
								declared = false
							}
						}
					}
				}
				semantic(declared, "prompt_tools_declared")
				declared = true
				destructive := true
				for _, v := range safe {
					s := obj(v)
					tool := tools[text(s["tool"])]
					if tool == nil {
						declared = false
					}
					_, excluded := tool["must_not_run"]
					semantic(!excluded, "live_safe_not_excluded")
					if value, present := tool["destructive"]; present {
						semantic(strictjson.EqualJSON(value, s["destructive"]), "destructive_declarations_agree")
					}
					if s["destructive"] == true && tool["remote_effect"] != "writes" {
						destructive = false
					}
				}
				semantic(declared, "live_safe_tools_declared")
				semantic(destructive, "read_not_destructive")
			}
			separate := true
			for _, v := range arr(context["live_credentials"]) {
				if v == obj(o["credential"])["env"] {
					separate = false
				}
			}
			semantic(separate, "credential_separate")
		}
	}
	check(kind, value, strictjson.Array{})
	// Placeholders are forbidden even within fields whose shape would otherwise
	// allow arbitrary text or an object.
	var placeholders func(any)
	placeholders = func(v any) {
		switch x := v.(type) {
		case File:
			if len(x) == 1 {
				if _, ok := x["placeholder"]; ok {
					problems = append(problems, File{"semantic": "no_placeholder"})
				}
			}
			for _, v := range x {
				placeholders(v)
			}
		case strictjson.Array:
			for _, v := range x {
				placeholders(v)
			}
		}
	}
	placeholders(value)
	return problems
}

func steeringContext(root File) File {
	live := obj(root["live"])
	credentials := strictjson.Array{}
	for _, v := range arr(live["credentials"]) {
		credentials = append(credentials, obj(v)["env"])
	}
	return File{"live_mcp": live["mcp"], "live_credentials": credentials}
}
