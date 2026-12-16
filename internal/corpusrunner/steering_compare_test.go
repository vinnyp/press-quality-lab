//go:build scripted

package corpusrunner

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

func steeringDifference(path string, want, got any) error {
	if compact := object(want); len(compact) == 2 && compact["canonical_sha256"] != nil && compact["bytes"] != nil {
		raw, err := steeringCanonical(got)
		if err != nil {
			return fmt.Errorf("%s canonical encoding: %w", path, err)
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(raw))
		if digest != compact["canonical_sha256"] || fmt.Sprint(len(raw)) != fmt.Sprint(compact["bytes"]) {
			return fmt.Errorf("%s differs: expected digest %v bytes %v; got digest %s bytes %d", path, compact["canonical_sha256"], compact["bytes"], digest, len(raw))
		}
		return nil
	}
	if reflect.DeepEqual(want, got) {
		return nil
	}
	if w := object(want); w != nil && object(got) != nil {
		g := object(got)
		keys := make([]string, 0, len(w))
		for key := range w {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			v, ok := g[key]
			if !ok {
				return fmt.Errorf("%s.%s differs: expected present; got absent", path, key)
			}
			if err := steeringDifference(path+"."+key, w[key], v); err != nil {
				return err
			}
		}
		keys = nil
		for key := range g {
			if _, ok := w[key]; !ok {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys)
		if len(keys) > 0 {
			return fmt.Errorf("%s.%s differs: expected absent; got present", path, keys[0])
		}
	}
	if w, ok := want.([]any); ok {
		if g, ok := got.([]any); ok {
			if len(w) != len(g) {
				return fmt.Errorf("%s length differs: expected %d; got %d", path, len(w), len(g))
			}
			for i := range w {
				if err := steeringDifference(fmt.Sprintf("%s[%d]", path, i), w[i], g[i]); err != nil {
					return err
				}
			}
		}
	}
	return fmt.Errorf("%s differs: expected %s; got %s", path, steeringBrief(want), steeringBrief(got))
}

// This encoder is deliberately independent of the engine's canonicalizer.
// It handles JSON decoder values, retaining RFC 8785's UTF-16 key ordering.
func steeringCanonical(value any) ([]byte, error) {
	var out bytes.Buffer
	var write func(any) error
	quote := func(s string) {
		out.WriteByte('"')
		for _, r := range s {
			switch r {
			case '"', '\\':
				out.WriteByte('\\')
				out.WriteRune(r)
			case '\b':
				out.WriteString(`\b`)
			case '\t':
				out.WriteString(`\t`)
			case '\n':
				out.WriteString(`\n`)
			case '\f':
				out.WriteString(`\f`)
			case '\r':
				out.WriteString(`\r`)
			default:
				if r < 32 {
					fmt.Fprintf(&out, `\u%04x`, r)
				} else {
					out.WriteRune(r)
				}
			}
		}
		out.WriteByte('"')
	}
	write = func(v any) error {
		switch x := v.(type) {
		case nil:
			out.WriteString("null")
		case bool:
			out.WriteString(strconv.FormatBool(x))
		case string:
			quote(x)
		case json.Number:
			f, err := strconv.ParseFloat(string(x), 64)
			if err != nil {
				return err
			}
			if f == 0 {
				out.WriteByte('0')
				break
			}
			format := byte('f')
			if f >= 1e21 || f <= -1e21 || (f < 1e-6 && f > -1e-6) {
				format = 'e'
			}
			s := strconv.FormatFloat(f, format, -1, 64)
			if before, after, ok := strings.Cut(s, "e"); ok {
				sign := ""
				if strings.HasPrefix(after, "-") || strings.HasPrefix(after, "+") {
					sign = after[:1]
					after = after[1:]
				}
				after = strings.TrimLeft(after, "0")
				if after == "" {
					after = "0"
				}
				s = before + "e" + sign + after
			}
			out.WriteString(s)
		case []any:
			out.WriteByte('[')
			for i, v := range x {
				if i > 0 {
					out.WriteByte(',')
				}
				if err := write(v); err != nil {
					return err
				}
			}
			out.WriteByte(']')
		case map[string]any:
			keys := make([]string, 0, len(x))
			for key := range x {
				keys = append(keys, key)
			}
			slices.SortFunc(keys, func(a, b string) int { return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b))) })
			out.WriteByte('{')
			for i, key := range keys {
				if i > 0 {
					out.WriteByte(',')
				}
				quote(key)
				out.WriteByte(':')
				if err := write(x[key]); err != nil {
					return err
				}
			}
			out.WriteByte('}')
		default:
			return fmt.Errorf("non-JSON value %T", v)
		}
		return nil
	}
	err := write(value)
	return out.Bytes(), err
}

func TestSteeringWholeMembers(t *testing.T) {
	want := map[string]any{"report": map[string]any{"steering": map[string]any{"stop": "completed", "trials": json.Number("1")}}, "store": map[string]any{}, "scorecard": []any{"completed"}}
	got := clone(t, want)
	object(got["report"])["other"] = "unstated"
	if err := steeringCompare(want, got); err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{"report", "store", "scorecard"} {
		t.Run(member, func(t *testing.T) {
			changed := clone(t, got)
			switch member {
			case "report":
				object(object(changed["report"])["steering"])["extra"] = true
			case "store":
				object(changed["store"])["unexpected.json"] = true
			case "scorecard":
				changed[member] = []any{"cap_reached"}
			}
			if err := steeringCompare(want, changed); err == nil || !strings.Contains(err.Error(), member) {
				t.Fatalf("changed whole %s accepted: %v", member, err)
			}
		})
	}
}

func TestSteeringCanonicalExpect(t *testing.T) {
	// SHA-256 of the literal RFC 8785 bytes {"a":1,"b":"<"}.
	raw := []byte(`{"a":1,"b":"<"}`)
	sum := sha256.Sum256(raw)
	expected := map[string]any{"canonical_sha256": fmt.Sprintf("%x", sum), "bytes": json.Number(strconv.Itoa(len(raw)))}
	got := map[string]any{"b": "<", "a": json.Number("1.0")}
	if err := steeringDifference("store", expected, got); err != nil {
		t.Fatal(err)
	}
	got["a"] = json.Number("2")
	if err := steeringDifference("store", expected, got); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatal("changed digest accepted", err)
	}
	got["a"] = json.Number("1")
	expected["bytes"] = json.Number("1")
	if err := steeringDifference("store", expected, got); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatal("changed byte count accepted", err)
	}
}

func TestSteeringScorecardBoundary(t *testing.T) {
	for _, row := range []struct {
		name, text string
		want       []any
	}{
		{"judged", "pql grade: held (exit 0)\nno baseline for this scope\ncompleted\n", []any{"completed"}},
		{"unexpected_suffix", "pql grade: held (exit 0)\nno baseline for this scope\ncompleted\nunexpected steering line\n", []any{"completed", "unexpected steering line"}},
		{"plan", "{\"nonce\":\"synthetic\"}\nPlan digest: synthetic\nNonce: synthetic\n--approve synthetic\n", []any{}},
		{"anchor", "pql anchor: refused (exit 0)\nDirectories on the way to bookkeeping paths are also left out.\nSYNTHETIC: not masked: shorter than 8 bytes\ncompleted\nunexpected steering line\n", []any{"completed", "unexpected steering line"}},
		{"interrupt", "launch_interrupted\ninterrupt\n", []any{"launch_interrupted", "interrupt"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := steeringScorecard(row.text); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("scorecard got %v want %v", got, row.want)
			}
		})
	}
}

func TestSteeringCanonicalInput(t *testing.T) {
	raw := []byte(`{"claimed_tier":"scripted","required":[],"trials":[]}`)
	sum := sha256.Sum256(raw)
	want := map[string]any{"judge_input": map[string]any{"canonical_sha256": fmt.Sprintf("%x", sum), "bytes": json.Number(strconv.Itoa(len(raw)))}}
	input := map[string]any{"request": "grade", "claimed_tier": "scripted", "required": []any{}, "trials": []any{}, "subject_facts": map[string]any{}}
	if err := steeringCompare(want, map[string]any{"judge_input": input}); err != nil {
		t.Fatal(err)
	}
	input["trials"] = []any{map[string]any{"outcome": "held"}}
	if err := steeringCompare(want, map[string]any{"judge_input": input}); err == nil {
		t.Fatal("changed compacted judge input accepted")
	}
}
