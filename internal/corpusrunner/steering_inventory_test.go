//go:build scripted

package corpusrunner

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const steeringKit = "../../" + kitpath.Steering

func steeringPhases(t testing.TB, root string) map[string]int {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "cases", "*", "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, path := range paths {
		c := u19Read(t, path)
		var phase int
		if _, err := fmt.Sscan(fmt.Sprint(c["phase"]), &phase); err != nil {
			t.Fatal(err)
		}
		out[stringField(c["id"])] = phase
	}
	return out
}

func steeringPhaseList(text string, phases map[string]int) error {
	const heading = "## Driver and parser cases, run from phase 7\n"
	_, section, found := strings.Cut(text, heading)
	if !found {
		return fmt.Errorf("phase-7 heading missing")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	listed := map[string]bool{}
	for _, match := range regexp.MustCompile("(?m)^- `(case-[0-9]+)`[ \\t]*$").FindAllStringSubmatch(section, -1) {
		listed[match[1]] = true
	}
	var differences []string
	for id, phase := range phases {
		if (phase == 7) != listed[id] {
			differences = append(differences, id)
		}
		delete(listed, id)
	}
	for id := range listed {
		differences = append(differences, id)
	}
	slices.Sort(differences)
	if len(differences) > 0 {
		return fmt.Errorf("phase-7 list differs: %s", strings.Join(differences, ", "))
	}
	return nil
}

func TestSteeringPhaseList(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(steeringKit, "CASES.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := steeringPhaseList(string(raw), steeringPhases(t, steeringKit)); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringPhaseListControls(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(steeringKit)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "CASES.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	phases := steeringPhases(t, root)
	for _, row := range []struct{ name, id, text string }{
		{"missing", "case-098", strings.Replace(string(raw), "- `case-098`\n", "", 1)},
		{"extra", "case-001", strings.Replace(string(raw), "- `case-098`\n", "- `case-001`\n- `case-098`\n", 1)},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(row.text), 0600); err != nil {
				t.Fatal(err)
			}
			changed, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			err = steeringPhaseList(string(changed), phases)
			if err == nil || err.Error() != "phase-7 list differs: "+row.id {
				t.Fatalf("control must name %s: %v", row.id, err)
			}
			t.Log(err)
		})
	}
}
