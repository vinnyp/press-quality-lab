//go:build real_cases && !scripted

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// Read the literal QE12 and QE24 cells from the rulebook, not the engine's
// action tables. Case outcomes select the applicable cell independently.
func realCaseActionTables(t *testing.T, kit string) (map[string]string, map[string]string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(kit, "collection-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	reasons, causes := map[string]string{}, map[string]string{}
	section := ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "- **QE") {
			section = strings.SplitN(line, ".", 2)[0]
		}
		if section != "- **QE12" && section != "- **QE24" {
			continue
		}
		cells := strings.Split(strings.TrimSpace(line), "|")
		if len(cells) != 4 && len(cells) != 6 {
			continue
		}
		key := strings.Trim(strings.TrimSpace(cells[1]), "`")
		if !strings.HasPrefix(strings.TrimSpace(cells[1]), "`") {
			continue
		}
		if len(cells) == 4 {
			reasons[key] = strings.TrimSpace(cells[2])
		} else {
			causes[key] = strings.TrimSpace(cells[4])
		}
	}
	if len(reasons) != 10 || len(causes) != 20 {
		t.Fatal("QE12/QE24 tables unreadable", len(reasons), len(causes))
	}
	return reasons, causes
}

func realCaseEnvelope(t *testing.T, c realCaseDocument, kit string, subject map[string]any) ([]any, []any, []any) {
	t.Helper()
	reasons, causes := realCaseActionTables(t, kit)
	var preimages map[string]any
	if err := realCaseRead(filepath.Join(kit, "cases", c.ID, "preimages.json"), &preimages); err != nil {
		t.Fatal(err)
	}
	byID := map[string]string{}
	for _, v := range realCaseArray(c.Expect["causes"]) {
		r := realCaseObject(v)
		byID[r["check_id"].(string)] = r["cause"].(string)
	}
	actions, settings, bookkeeping := []any{}, []any{}, []any{}
	for _, v := range realCaseArray(realCaseObject(c.Expect["judge_output"])["checks"]) {
		ch := realCaseObject(v)
		reason, _ := ch["reason"].(string)
		action, ok := reasons[reason]
		if !ok {
			continue
		}
		id := ch["id"].(string)
		var cause any
		if name, exists := byID[id]; exists {
			cause = name
			action = causes[name]
			pre := realCaseObject(preimages[id])
			if name == "remote_effect_unstated" {
				commands := []any{}
				if pre["probe"] == "discovery" {
					for _, u := range realCaseArray(c.Expect["unstated"]) {
						commands = append(commands, realCaseObject(u)["command"])
					}
				} else {
					// Earlier steps are dependencies, in execution order (QE2, QA7).
					for _, earlier := range realCaseArray(pre["earlier"]) {
						commands = append(commands, realCaseObject(preimages[earlier.(string)])["words"])
					}
					if pre["words"] != nil {
						commands = append(commands, pre["words"])
					}
					if pre["probe"] == "planted_secret" {
						for _, cmd := range realCaseArray(realCaseObject(pre["parameters"])["commands"]) {
							commands = append(commands, realCaseObject(cmd)["words"])
						}
					}
				}
				parts := []string{}
				seen := map[string]bool{}
				for _, words := range commands {
					for _, u := range realCaseArray(c.Expect["unstated"]) {
						command := realCaseObject(u)["command"]
						cw := realCaseArray(command)
						ww := realCaseArray(words)
						if len(cw) > len(ww) || !slices.EqualFunc(cw, ww[:len(cw)], func(a, b any) bool { return a == b }) {
							continue
						}
						// A longer declared command owns the invocation.
						longest := true
						for _, d := range realCaseArray(subject["commands"]) {
							dw := realCaseArray(realCaseObject(d)["words"])
							if len(dw) > len(cw) && len(dw) <= len(ww) && slices.EqualFunc(dw, ww[:len(dw)], func(a, b any) bool { return a == b }) {
								longest = false
							}
						}
						if !longest {
							continue
						}
						key := realCaseJSON(command)
						if seen[key] {
							continue
						}
						seen[key] = true
						text := "Command " + key + ": "
						if realCaseObject(u)["source"] == "declared" {
							text += "Set `changes_remote` to `false` if no call to the command can change data in a remote service, and to `true` if any can."
						} else {
							text += "Declare it."
						}
						parts = append(parts, text)
					}
				}
				// QE24 also describes calls that have a command statement but
				// whose trailing words QS15 cannot classify as arguments.
				for _, words := range commands {
					ww := realCaseArray(words)
					for _, value := range realCaseArray(c.Expect["unstated_calls"]) {
						call := realCaseObject(value)
						cw := realCaseArray(call["command"])
						if len(cw) > len(ww) || !slices.Equal(cw, ww[:len(cw)]) {
							continue
						}
						possible := call["matched"]
						if possible == nil {
							for _, word := range ww[len(cw):] {
								if text, ok := word.(string); ok && !strings.HasPrefix(text, "-") {
									possible = text
									break
								}
							}
						}
						if possible == nil {
							continue
						}
						read := "was not read in full"
						if call["help"] == "read" {
							read = "was read in full"
						}
						text := "Command " + realCaseJSON(cw) + ": word " + realCaseJSON(possible) + " may be a subcommand; help " + read + ". Declare that subcommand with its own `changes_remote`, or set `takes_arguments` when the words are only arguments."
						if !seen[text] {
							seen[text] = true
							parts = append(parts, text)
						}
					}
				}
				if subject["subject_file_version"] != "1.5" {
					parts = append(parts, "Move the subject file to version 1.5.")
				}
				action = strings.Join(parts, " ")
			}
			if name == "stream_cut" && pre["probe"] == "refusal" {
				action = "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or write an authored check."
			}
			version, _ := subject["subject_file_version"].(string)
			if version < "1.3" && (name == "ordinary_run_failed" || name == "rejection_is_success" || name == "stream_cut" && pre["probe"] != "refusal") {
				action += " Move the subject file to version 1.5, which allows the opt-out."
			}
		}
		actions = append(actions, map[string]any{"check_id": id, "dimension": nil, "reason": reason, "cause": cause, "action": action})
	}
	for _, v := range realCaseArray(realCaseObject(c.Expect["judge_output"])["dimensions"]) {
		d := realCaseObject(v)
		r, _ := d["reason"].(string)
		if r == "placeholder_unfilled" || r == "scope_not_requested" {
			actions = append(actions, map[string]any{"check_id": nil, "dimension": d["dimension"], "reason": r, "action": reasons[r]})
		}
	}
	for _, v := range realCaseArray(subject["offline"]) {
		s := realCaseObject(v)
		names := []string{}
		for name := range realCaseObject(s["env"]) {
			names = append(names, name)
		}
		slices.Sort(names)
		settings = append(settings, map[string]any{"applies_to": s["applies_to"], "args": s["args"], "env_names": realCaseNormalize(names)})
	}
	bookkeeping = append(bookkeeping, realCaseArray(subject["bookkeeping"])...)
	return actions, realCaseArray(realCaseMaskDisplay(subject, settings)), realCaseArray(realCaseMaskDisplay(subject, bookkeeping))
}

// QE18 applies to display text before encoding. Mark matches in the original
// bytes so overlapping declared values cannot expose one another.
func realCaseMaskDisplay(subject map[string]any, value any) any {
	patterns := []string{}
	add := func(text string) {
		if len(text) >= 8 {
			for _, f := range observe.EncodeForms(text) {
				patterns = append(patterns, f.Text)
			}
		}
	}
	for _, v := range realCaseArray(subject["offline"]) {
		setting := realCaseObject(v)
		for _, value := range realCaseObject(setting["env"]) {
			if text, ok := value.(string); ok {
				add(text)
			}
		}
		if text, ok := setting["stdin"].(string); ok {
			parts := []string{text}
			for _, line := range strings.Split(text, "\n") {
				parts = append(parts, strings.Trim(line, " \t\r\n\v\f"))
			}
			for _, part := range parts {
				if len(part) < 8 {
					continue
				}
				add(part)
				encoded := realCaseJSON(part)
				patterns = append(patterns, encoded[1:len(encoded)-1], strings.ReplaceAll(encoded[1:len(encoded)-1], "/", `\/`))
			}
		}
	}
	var visit func(any) any
	visit = func(v any) any {
		switch x := v.(type) {
		case string:
			marked := make([]bool, len(x))
			for _, pattern := range patterns {
				if pattern == "" {
					continue
				}
				for start := 0; start < len(x); {
					i := strings.Index(x[start:], pattern)
					if i < 0 {
						break
					}
					i += start
					for j := i; j < i+len(pattern); j++ {
						marked[j] = true
					}
					start = i + 1
				}
			}
			out := []byte(x)
			for i, m := range marked {
				if m {
					out[i] = '*'
				}
			}
			return string(out)
		case []any:
			out := []any{}
			for _, item := range x {
				out = append(out, visit(item))
			}
			return out
		case map[string]any:
			out := map[string]any{}
			for key, item := range x {
				out[visit(key).(string)] = visit(item)
			}
			return out
		default:
			return v
		}
	}
	return visit(value)
}

func TestRealCasesEnvelopeDisplayRules(t *testing.T) {
	kit := filepath.Join(kitpath.Resolve(".", "."), "docs/specs/conformance")
	var c realCaseDocument
	if err := realCaseRead(filepath.Join(kit, "cases/case-143/case.json"), &c); err != nil {
		t.Fatal(err)
	}
	subject := map[string]any{"subject_file_version": "1.5", "offline": []any{map[string]any{"applies_to": []any{[]any{"list"}}, "args": []any{"--token=abcdefghij"}, "env": map[string]any{"Z_TOKEN": "abcdefghij", "A_MODE": "local"}}}, "bookkeeping": []any{"cache/abcdefghij", "log"}}
	_, settings, bookkeeping := realCaseEnvelope(t, c, kit, subject)
	wantSettings := []any{map[string]any{"applies_to": []any{[]any{"list"}}, "args": []any{"--token=**********"}, "env_names": []any{"A_MODE", "Z_TOKEN"}}}
	if p := realCaseDiff("display-control", "offline_settings", wantSettings, settings); len(p) > 0 {
		t.Fatal(p)
	}
	if p := realCaseDiff("display-control", "bookkeeping_excluded", []any{"cache/**********", "log"}, bookkeeping); len(p) > 0 {
		t.Fatal(p)
	}
}

// A planted-secret preimage has no single command: its parameters name the
// secret readers. Null words must not become a call of the bare binary.
func TestRealCasesPlantedActionCommands(t *testing.T) {
	kit := filepath.Join(kitpath.Resolve(".", "."), "docs/specs/conformance")
	var c realCaseDocument
	if err := realCaseRead(filepath.Join(kit, "cases/case-721/case.json"), &c); err != nil {
		t.Fatal(err)
	}
	var subject, preimages map[string]any
	if err := realCaseRead(filepath.Join(kit, "cases", c.ID, c.Input.Subject), &subject); err != nil {
		t.Fatal(err)
	}
	if err := realCaseRead(filepath.Join(kit, "cases", c.ID, "preimages.json"), &preimages); err != nil {
		t.Fatal(err)
	}
	actions, _, _ := realCaseEnvelope(t, c, kit, subject)
	found := false
	for _, v := range actions {
		action := realCaseObject(v)
		id, ok := action["check_id"].(string)
		if !ok || realCaseObject(preimages[id])["probe"] != "planted_secret" {
			continue
		}
		found = true
		want := "Command [\"account\"]: Set `changes_remote` to `false` if no call to the command can change data in a remote service, and to `true` if any can. Move the subject file to version 1.5."
		if p := realCaseDiff(c.ID, "QE24 planted readers", want, action["action"]); len(p) > 0 {
			t.Fatal(p)
		}
	}
	if !found {
		t.Fatal("planted-secret action was not evaluated")
	}
}
