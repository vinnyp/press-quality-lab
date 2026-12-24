package confine_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func behaviourOutputPath(root, path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("output must be an absolute path outside the repository")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, filepath.Join(parent, filepath.Base(path)))
	if err != nil {
		return err
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("output must be outside the repository")
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("output exists")
	}
	return nil
}

func behaviourWrite(root, path string, data []byte, runs []map[string]any) error {
	if err := behaviourOutputPath(root, path); err != nil {
		return err
	}
	if len(runs) == 0 || len(runs)%5 != 0 {
		return fmt.Errorf("each invocation needs five confined runs")
	}
	for i, run := range runs {
		if parityValue(run, "markers.confinement") != true {
			return fmt.Errorf("confinement was not applied")
		}
		for _, field := range behaviourFields() {
			if parityJSON(parityValue(run, field)) != parityJSON(parityValue(runs[i-i%5], field)) {
				return fmt.Errorf("confined runs disagree: %s", field)
			}
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

// behaviourAs stops the comparison on a malformed recording instead of skipping it.
func behaviourAs[T any](v any) T {
	x, ok := v.(T)
	if !ok {
		panic(fmt.Sprintf("recording: expected %T, got %T", x, v))
	}
	return x
}

func behaviourCompare(a, b map[string]any) (differences, metadata []string) {
	for _, field := range []string{"commit", "launcher_sha256", "subject_profile_sha256", "computation_profile_sha256", "system", "form_sha256"} {
		if parityJSON(a[field]) != parityJSON(b[field]) {
			metadata = append(metadata, field)
		}
	}
	index := func(record map[string]any) map[string]map[string]any {
		result := map[string]map[string]any{}
		for _, v := range behaviourAs[[]any](record["invocations"]) {
			inv := behaviourAs[map[string]any](v)
			result[parityJSON(inv["key"])] = inv
		}
		return result
	}
	old, newer := index(a), index(b)
	for key, want := range old {
		got, ok := newer[key]
		if !ok {
			differences = append(differences, key+": missing invocation")
			continue
		}
		changed := false
		for _, kind := range []string{"unconfined", "confined"} {
			var x, y []any
			if kind == "confined" {
				x = behaviourAs[[]any](want[kind])
				y = behaviourAs[[]any](got[kind])
			} else {
				x = []any{want[kind]}
				y = []any{got[kind]}
			}
			if len(x) != len(y) {
				changed = true
				continue
			}
			for i := range x {
				if x[i] == nil || y[i] == nil {
					changed = changed || (x[i] == nil) != (y[i] == nil)
					continue
				}
				for _, field := range behaviourFields() {
					changed = changed || parityJSON(parityValue(behaviourAs[map[string]any](x[i]), field)) != parityJSON(parityValue(behaviourAs[map[string]any](y[i]), field))
				}
			}
		}
		if changed {
			differences = append(differences, key+": behaviour differs")
		}
	}
	for key := range newer {
		if _, ok := old[key]; !ok {
			differences = append(differences, key+": extra invocation")
		}
	}
	slices.Sort(differences)
	return differences, metadata
}

func behaviourFields() []string {
	return append(append([]string(nil), parityFields...), "home_changes.control_detected")
}

func behaviourPublish(root, path string, data []byte, runs []map[string]any, differences []string, refusal error) error {
	if refusal != nil {
		return refusal
	}
	if len(differences) != 0 {
		return fmt.Errorf("behaviour differences; recording not written")
	}
	return behaviourWrite(root, path, data, runs)
}
