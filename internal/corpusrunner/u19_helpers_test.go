package corpusrunner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

func corpusObject(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return m
}
func corpusString(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

func fixtureCredentials(declarations, unset []any, credential map[string]any) (map[string]string, error) {
	out := map[string]string{}
	for _, v := range declarations {
		c := corpusObject(v)
		name := corpusString(c["env"])
		// A placeholder declares no variable to set; the engine must refuse it.
		if name == "" {
			continue
		}
		skip := false
		for _, u := range unset {
			skip = skip || u == name
		}
		if skip {
			continue
		}
		value := credential["key"]
		if basic := corpusObject(credential["basic"]); basic != nil {
			value = basic["secret"]
			if c["secret"] == false {
				value = basic["user"]
			}
		}
		s, ok := value.(string)
		if !ok || s == "" || name == "" {
			return nil, fmt.Errorf("fixture credential missing for %s", name)
		}
		out[name] = s
	}
	return out, nil
}

// The scan does not call the engine's masker: a masking defect must remain visible.
func corpusNormalized(text string, mode int) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		b := text[i]
		if mode == 1 && b == 27 {
			i++
			if i < len(text) && text[i] == '[' {
				j := i + 1
				for j < len(text) && text[j] >= 0x20 && text[j] <= 0x3f {
					j++
				}
				if j < len(text) && text[j] >= 0x40 && text[j] <= 0x7e {
					i = j + 1
					continue
				}
			}
			if i < len(text) {
				i++
			}
			continue
		}
		i++
		if (mode == 1 && strings.ContainsRune(" \t\n\r\f\v", rune(b))) || (mode == 2 && (b == '\n' || b == '\r')) {
			continue
		}
		out.WriteByte(b)
	}
	return out.String()
}
func corpusContainsValue(text, value string) bool {
	if value == "" {
		return false
	}
	for _, f := range livemask.EncodeForms(value) {
		if f.Text != "" && strings.Contains(text, f.Text) {
			return true
		}
		normalized := corpusNormalized(f.Text, 1)
		if normalized != "" && strings.Contains(corpusNormalized(text, 1), normalized) {
			return true
		}
		if strings.HasPrefix(f.Name, "base64") && strings.Contains(corpusNormalized(text, 2), corpusNormalized(f.Text, 2)) {
			return true
		}
	}
	return false
}
func scanCorpusFiles(paths, values []string) error {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, value := range values {
			if corpusContainsValue(string(raw), value) {
				return fmt.Errorf("unmasked supplied value in %s", path)
			}
		}
	}
	return nil
}
func twinSeams(seams []any) []any {
	out := []any{}
	for _, v := range seams {
		name := corpusObject(v)["name"]
		if name == "account-home" || name == "known-fast" {
			out = append(out, v)
		}
	}
	return out
}

// steeringCorpusArgs preserves explicit test-entry fields, including incomplete
// and invalid entries, so the engine decides their refusal.
func steeringCorpusArgs(input map[string]any, source, subjectDirectory, liveRoot string) []string {
	var args []string
	for _, field := range []string{"agent", "agent_script", "trial_store", "steering_cap"} {
		value, present := input[field].(string)
		if !present {
			continue
		}
		switch field {
		case "agent_script":
			if !filepath.IsAbs(value) {
				value = filepath.Join(source, value)
			}
		case "trial_store":
			if value == "{LIVE_STORE_ROOT}" || strings.HasPrefix(value, "{LIVE_STORE_ROOT}/") {
				value = liveRoot + strings.TrimPrefix(value, "{LIVE_STORE_ROOT}")
			} else if !filepath.IsAbs(value) {
				value = filepath.Join(subjectDirectory, value)
			}
		}
		args = append(args, "--"+strings.ReplaceAll(field, "_", "-"), value)
	}
	return args
}
