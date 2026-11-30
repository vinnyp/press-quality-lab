package main

import (
	"fmt"
	"math/big"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type manifest struct {
	TestedPaths []string
	Roles       []role
	Scales      []int
	Budgets     []budget
	Tests       []suiteTest
}
type role struct {
	Name     string
	Packages []string
	TagSets  [][]string
}
type budget struct {
	Name, Kind string
	Seconds    strictjson.Number
}
type suiteTest struct {
	ID, Package, Test, Role string
	Runs                    int
}

func object(v any, keys string) (strictjson.Object, bool) {
	o, ok := v.(strictjson.Object)
	fields := strings.Fields(keys)
	if !ok || len(o) != len(fields) {
		return nil, false
	}
	for _, k := range fields {
		if _, ok := o[k]; !ok {
			return nil, false
		}
	}
	return o, true
}
func array(v any, min, max int) (strictjson.Array, bool) {
	a, ok := v.(strictjson.Array)
	return a, ok && len(a) >= min && len(a) <= max
}
func text(v any, pattern string) (string, bool) {
	s, ok := v.(string)
	return s, ok && !strings.ContainsAny(s, "\n\r") && regexp.MustCompile(pattern).MatchString(s)
}

// number compares decimal numbers without expanding their exponent. JSON Schema
// bounds the value, not the length or exponent of its decimal spelling.
func number(v any, max int, integer bool) (strictjson.Number, bool) {
	n, ok := v.(strictjson.Number)
	if !ok {
		return "", false
	}
	raw := string(n)
	negative := strings.HasPrefix(raw, "-")
	raw = strings.TrimPrefix(raw, "-")
	exponent := new(big.Int)
	if at := strings.IndexAny(raw, "eE"); at >= 0 {
		if _, ok := exponent.SetString(raw[at+1:], 10); !ok {
			return "", false
		}
		raw = raw[:at]
	}
	if at := strings.IndexByte(raw, '.'); at >= 0 {
		exponent.Sub(exponent, big.NewInt(int64(len(raw)-at-1)))
		raw = raw[:at] + raw[at+1:]
	}
	digits := strings.TrimLeft(raw, "0")
	if digits == "" {
		return "0", true
	}
	if negative {
		return "", false
	}
	trimmed := strings.TrimRight(digits, "0")
	exponent.Add(exponent, big.NewInt(int64(len(digits)-len(trimmed))))
	digits = trimmed
	if integer && exponent.Sign() < 0 {
		return "", false
	}
	limit := strconv.Itoa(max)
	places := new(big.Int).Add(exponent, big.NewInt(int64(len(digits))))
	cmp := places.Cmp(big.NewInt(int64(len(limit))))
	if cmp > 0 {
		return "", false
	}
	if cmp == 0 {
		head := digits
		if len(head) < len(limit) {
			head += strings.Repeat("0", len(limit)-len(head))
		}
		if head[:len(limit)] > limit || head[:len(limit)] == limit && len(head) > len(limit) {
			return "", false
		}
	}
	if integer {
		// The bound now proves this expansion has at most len(limit) digits.
		return strictjson.Number(digits + strings.Repeat("0", int(exponent.Int64()))), true
	}
	return n, true
}
func canonicalPath(s string, directory bool) bool {
	if directory {
		s = strings.TrimSuffix(s, "/")
	}
	return s != "." && path.Clean(s) == s && !strings.HasPrefix(s, "/") && s != ".." && !strings.HasPrefix(s, "../")
}
func covered(pkg string, paths []string) bool {
	for _, p := range paths {
		if pkg == strings.TrimSuffix(p, "/") || strings.HasPrefix(pkg, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
	}
	return false
}
func parseManifest(data []byte, scale int) (m manifest, err error) {
	fail := func(rule string) (manifest, error) { return m, fmt.Errorf("manifest: %s", rule) }
	v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 8, NumberChars: len(data), ExponentDigits: len(data)}, nil)
	if !ok {
		return fail("JSON")
	}
	o, ok := object(v, "manifest_version tested_paths roles scales budgets tests")
	if !ok || o["manifest_version"] != "1" {
		return fail("fields or version")
	}
	paths, ok := array(o["tested_paths"], 1, 256)
	if !ok {
		return fail("tested_paths array")
	}
	seen := map[string]bool{}
	for _, v := range paths {
		s, ok := text(v, `^[A-Za-z0-9._/-]{1,200}$`)
		if !ok || !canonicalPath(s, true) {
			return fail("tested_path")
		}
		if seen[strings.TrimSuffix(s, "/")] {
			return fail("repeated tested_path")
		}
		seen[strings.TrimSuffix(s, "/")] = true
		m.TestedPaths = append(m.TestedPaths, s)
	}
	roles, ok := array(o["roles"], 1, 256)
	if !ok {
		return fail("roles array")
	}
	roleTags := map[string]int{}
	for _, v := range roles {
		r, ok := object(v, "role packages tag_sets")
		if !ok {
			return fail("role fields")
		}
		name, ok := text(r["role"], `^[a-z0-9][a-z0-9./_-]{0,127}$`)
		if !ok {
			return fail("role name")
		}
		if _, ok := roleTags[name]; ok {
			return fail("repeated role")
		}
		sets, ok := array(r["tag_sets"], 1, 64)
		if !ok {
			return fail("tag_sets array")
		}
		entry := role{Name: name}
		packages, ok := array(r["packages"], 1, 64)
		if !ok {
			return fail("role packages array")
		}
		for _, value := range packages {
			pkg, ok := text(value, `^[A-Za-z0-9_][A-Za-z0-9._/-]{0,199}$`)
			if !ok || !canonicalPath(pkg, false) {
				return fail("role package")
			}
			for _, previous := range entry.Packages {
				if previous == pkg {
					return fail("repeated role package")
				}
			}
			entry.Packages = append(entry.Packages, pkg)
		}
		for _, v := range sets {
			tags, ok := array(v, 0, 8)
			if !ok {
				return fail("tags array")
			}
			set := []string{}
			for _, v := range tags {
				s, ok := text(v, `^[a-z0-9_]{1,32}$`)
				if !ok {
					return fail("tag")
				}
				if slices.Contains(set, s) {
					return fail("repeated tag")
				}
				set = append(set, s)
			}
			entry.TagSets = append(entry.TagSets, set)
		}
		roleTags[name] = len(sets)
		m.Roles = append(m.Roles, entry)
	}
	if _, ok := roleTags["pql-suite"]; !ok {
		return fail("missing pql-suite role")
	}
	scales, ok := array(o["scales"], 1, 8)
	if !ok {
		return fail("scales array")
	}
	selected := false
	for _, v := range scales {
		n, ok := number(v, 16, true)
		if !ok || n == "0" {
			return fail("scale")
		}
		s, convertErr := strconv.Atoi(string(n))
		if convertErr != nil {
			return fail("scale")
		}
		m.Scales = append(m.Scales, s)
		selected = selected || s == scale
	}
	if !selected {
		return fail("scale not listed")
	}
	budgets, ok := array(o["budgets"], 0, 256)
	if !ok {
		return fail("budgets array")
	}
	budgetNames := map[string]bool{}
	for _, v := range budgets {
		b, ok := object(v, "name seconds kind")
		if !ok {
			return fail("budget fields")
		}
		name, ok := text(b["name"], `^[a-z0-9_.-]{1,64}$`)
		if !ok {
			return fail("budget name")
		}
		if budgetNames[name] {
			return fail("repeated budget name")
		}
		budgetNames[name] = true
		seconds, ok := number(b["seconds"], 86400, false)
		if !ok {
			return fail("budget seconds")
		}
		kind, ok := b["kind"].(string)
		if !ok || (kind != "scaled" && kind != "fixed") {
			return fail("budget kind")
		}
		m.Budgets = append(m.Budgets, budget{name, kind, seconds})
	}
	timeoutFound := false
	for _, b := range m.Budgets {
		if b.Name == "test_run_timeout" {
			timeoutFound = b.Kind == "fixed" && b.Seconds != "0"
		}
	}
	if !timeoutFound {
		return fail("missing fixed test run timeout")
	}
	tests, ok := array(o["tests"], 1, 4096)
	if !ok {
		return fail("tests array")
	}
	seen = map[string]bool{}
	for _, v := range tests {
		t, ok := object(v, "id package test role runs")
		if !ok {
			return fail("test fields")
		}
		id, ok := text(t["id"], `^[A-Za-z0-9./_-]{1,200}$`)
		if !ok {
			return fail("test id")
		}
		if seen[id] {
			return fail("repeated test id")
		}
		seen[id] = true
		pkg, ok := text(t["package"], `^[A-Za-z0-9_][A-Za-z0-9._/-]{0,199}$`)
		if !ok || !canonicalPath(pkg, false) {
			return fail("test package")
		}
		if !covered(pkg, m.TestedPaths) {
			return fail("package outside tested_paths")
		}
		test, ok := text(t["test"], `^Test[A-Za-z0-9_]{0,196}$`)
		if !ok {
			return fail("test name")
		}
		name, ok := text(t["role"], `^[a-z0-9][a-z0-9./_-]{0,127}$`)
		if !ok {
			return fail("test role")
		}
		count, ok := roleTags[name]
		if !ok {
			return fail("unlisted role")
		}
		if count != 1 {
			return fail("test role tag_sets")
		}
		n, ok := number(t["runs"], 25, true)
		if !ok || (n != "1" && n != "25") {
			return fail("test runs")
		}
		runs := 25
		if n == "1" {
			runs = 1
		}
		m.Tests = append(m.Tests, suiteTest{id, pkg, test, name, runs})
	}
	if !seen["confinement-census"] {
		return fail("missing confinement-census test")
	}
	return m, nil
}
