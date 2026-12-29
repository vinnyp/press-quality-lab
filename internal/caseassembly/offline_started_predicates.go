//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func startedStream(run map[string]any, name string) (string, error) {
	stream := oracleObject(run[name])
	text, ok := stream["kept"].(string)
	if !ok {
		return "", fmt.Errorf("recording lacks kept %s", name)
	}
	data, err := base64.StdEncoding.DecodeString(text)
	return string(data), err
}

func startedExit(run map[string]any, codes []any) bool {
	end := oracleObject(run["end"])
	if end["kind"] != "exit" || oracleObject(run["markers"])["could_not_start"] == true {
		return false
	}
	for _, code := range codes {
		if startedNumber(fmt.Sprint(code)) == startedNumber(fmt.Sprint(end["code"])) {
			return true
		}
	}
	return false
}

// QA4: cut captures block that computation. The invocation itself is never
// inferred from which observations happen to exist in the recording.
func (o startedOracle) computation(pre, computation map[string]any) (any, []any, bool, error) {
	for _, capture := range oracleArray(computation["captures"]) {
		for _, bv := range oracleArray(o.subject["runbooks"]) {
			book := oracleObject(bv)
			if book["name"] != pre["runbook"] {
				continue
			}
			for _, sv := range oracleArray(book["steps"]) {
				step := oracleObject(sv)
				if step["name"] != capture {
					continue
				}
				run, err := o.run(o.stepKey(book["name"], step))
				if err != nil {
					return nil, nil, false, err
				}
				if oracleObject(run["stdout"])["cut"] == true {
					return nil, nil, false, nil
				}
			}
		}
	}
	key := startedKey(nil, []any{}, nil, "scratch", pre["runbook"], pre["step"])
	key["computation"] = computation["argv"]
	run, err := o.run(key)
	calls := []any{key}
	if err != nil {
		return nil, calls, false, err
	}
	// QA6/QO6: unsuccessful computations stop their check, and QA7 stops
	// the runbook after the whole step. Sibling checks still evaluate.
	printed := oracleObject(run["printed_value"])
	good := startedExit(run, []any{0}) && oracleObject(run["stdout"])["cut"] != true && printed != nil
	return printed["value"], calls, good, nil
}

func (o startedOracle) authored(pre, key, run map[string]any) (bool, []any, error) {
	expected := oracleObject(pre["expected"])
	value := expected["literal"]
	calls := []any{}
	good := true
	if computation := oracleObject(expected["computation"]); computation != nil {
		v, made, ok, err := o.computation(pre, computation)
		if err != nil {
			return false, nil, err
		}
		calls = append(calls, made...)
		value, good = v, ok
	}
	if condition := oracleObject(expected["precondition"]); condition != nil {
		_, made, ok, err := o.computation(pre, oracleObject(condition["computation"]))
		if err != nil {
			return false, nil, err
		}
		calls = append(calls, made...)
		good = good && ok
	}
	if !good {
		return false, calls, nil
	}
	// QA9: a computed expected value has the predicate's declared type.
	// In particular, a JSON string containing digits is not an integer.
	switch pre["predicate"] {
	case "exit_code", "stdout_bytes_at_most", "row_count":
		if _, ok := startedWholeNumber(value); !ok {
			return false, calls, nil
		}
	}
	codes := oracleArray(oracleObject(pre["parameters"])["exit_codes"])
	if pre["predicate"] == "exit_code" {
		codes = []any{value}
	}
	if codes == nil {
		codes = oracleArray(o.command(oracleArray(key["words"]))["exit_codes"])
	}
	if codes == nil {
		codes = []any{0}
	}
	if !startedExit(run, codes) {
		return false, calls, nil
	}
	// QA9 reads counts without kept bytes for size/emptiness. A cut stream
	// prevents every other predicate that needs that stream from holding.
	stdoutCut := oracleObject(run["stdout"])["cut"] == true
	stderrCut := oracleObject(run["stderr"])["cut"] == true
	switch pre["predicate"] {
	case "exit_code":
		return true, calls, nil
	case "stdout_bytes_at_most":
		n, e := strconv.ParseInt(fmt.Sprint(value), 10, 64)
		bytes, e2 := strconv.ParseInt(fmt.Sprint(oracleObject(run["stdout"])["bytes"]), 10, 64)
		return e == nil && e2 == nil && bytes <= n, calls, nil
	case "stdout_empty":
		return !stdoutCut && fmt.Sprint(oracleObject(run["stdout"])["bytes"]) == "0", calls, nil
	}
	if pre["predicate"] == "stderr_contains" && stderrCut || pre["predicate"] != "stderr_contains" && stdoutCut {
		return false, calls, nil
	}
	stdout, stderr := "", ""
	var err error
	if pre["predicate"] == "stderr_contains" {
		stderr, err = startedStream(run, "stderr")
	} else {
		stdout, err = startedStream(run, "stdout")
	}
	if err != nil {
		return false, nil, err
	}
	switch pre["predicate"] {
	case "stdout_equals":
		return !stdoutCut && stdout == value, calls, nil
	case "stdout_contains":
		text, ok := value.(string)
		return ok && strings.Contains(stdout, text), calls, nil
	case "stdout_not_contains":
		text, ok := value.(string)
		return ok && !stdoutCut && !strings.Contains(stdout, text), calls, nil
	case "stderr_contains":
		text, ok := value.(string)
		return ok && strings.Contains(stderr, text) && !stderrCut, calls, nil
	case "stdout_json_equals", "json_path_equals", "row_count":
		if stdoutCut {
			return false, calls, nil
		}
		parsed, ok := strictjson.Read([]byte(stdout), strictjson.Bounds{Bytes: 1 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			return false, calls, nil
		}
		actual := startedPlainJSON(parsed)
		if pre["predicate"] != "stdout_json_equals" {
			path := oracleString(pre["path"])
			var ok bool
			actual, ok = startedPointer(actual, path)
			if !ok {
				return false, calls, nil
			}
		}
		if pre["predicate"] == "row_count" {
			rows, ok := actual.([]any)
			return ok && fmt.Sprint(len(rows)) == fmt.Sprint(value), calls, nil
		}
		return startedJSONEqual(actual, value), calls, nil
	default:
		return false, nil, fmt.Errorf("unsupported authored predicate: %v", pre["predicate"])
	}
}

func startedPointer(value any, path string) (any, bool) {
	if path == "" {
		return value, true
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch v := value.(type) {
		case map[string]any:
			child, ok := v[part]
			if !ok {
				return nil, false
			}
			value = child
		case []any:
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 || n >= len(v) || strconv.Itoa(n) != part {
				return nil, false
			}
			value = v[n]
		default:
			return nil, false
		}
	}
	return value, true
}

// QA9 compares number values exactly, including exponents beyond binary64.
// The strict reader bounds every number to 32 characters and four exponent
// digits before this linear normalization; no arbitrary precision arithmetic.
func startedNumber(text string) string {
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(text), "e")
	power := 0
	if hasExponent {
		n, err := strconv.Atoi(exponent)
		if err != nil {
			return "invalid:" + text
		}
		power = n
	}
	if dot := strings.IndexByte(mantissa, '.'); dot >= 0 {
		power -= len(mantissa) - dot - 1
		mantissa = strings.ReplaceAll(mantissa, ".", "")
	}
	mantissa = strings.TrimLeft(mantissa, "0")
	if mantissa == "" {
		return "0"
	}
	trimmed := strings.TrimRight(mantissa, "0")
	power += len(mantissa) - len(trimmed)
	sign := ""
	if negative {
		sign = "-"
	}
	return sign + trimmed + "e" + strconv.Itoa(power)
}

func startedPlainJSON(value any) any {
	switch v := value.(type) {
	case strictjson.Object:
		out := map[string]any{}
		for key, child := range v {
			out[key] = startedPlainJSON(child)
		}
		return out
	case strictjson.Array:
		out := []any{}
		for _, child := range v {
			out = append(out, startedPlainJSON(child))
		}
		return out
	case strictjson.Number:
		return json.Number(v)
	default:
		return value
	}
}

func startedJSONEqual(a, b any) bool {
	switch v := a.(type) {
	case json.Number:
		w, ok := b.(json.Number)
		return ok && startedNumber(string(v)) == startedNumber(string(w))
	case map[string]any:
		w, ok := b.(map[string]any)
		if !ok || len(v) != len(w) {
			return false
		}
		for key, child := range v {
			other, exists := w[key]
			if !exists || !startedJSONEqual(child, other) {
				return false
			}
		}
		return true
	case []any:
		w, ok := b.([]any)
		if !ok || len(v) != len(w) {
			return false
		}
		for i, child := range v {
			if !startedJSONEqual(child, w[i]) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

func startedWholeNumber(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(string(number), 10, 64)
	return n, err == nil && n >= 0 && n <= 9007199254740991
}
