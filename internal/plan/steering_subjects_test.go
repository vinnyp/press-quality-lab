package plan

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func steeringSubjectProblems(t *testing.T, root string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "cases", "*", "case.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("case inventory: %v", err)
	}
	var problems []string
	for _, path := range paths {
		c := liveJSON(t, path)
		for i, value := range arr(c["steps"]) {
			step := obj(value)
			if obj(step["expect"])["exit_code"] == strictjson.Number("2") {
				continue
			}
			name := text(step["subject_file"])
			if _, fault := subject.Parse(liveRead(t, filepath.Join(filepath.Dir(path), name))); fault != nil {
				problems = append(problems, fmt.Sprintf("%s step %d %s: %s", text(c["id"]), i+1, name, fault))
			}
		}
	}
	return problems
}

func TestSteeringSubjectsAccepted(t *testing.T) {
	root := "../../" + kitpath.Steering
	if problems := steeringSubjectProblems(t, root); len(problems) != 0 {
		t.Fatalf("subjects refused: %v", problems)
	}
	// Copy the case inputs before planting an invalid API-call maximum.
	temporary := t.TempDir()
	paths, err := filepath.Glob(filepath.Join(root, "cases", "*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		relative, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(temporary, relative)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, liveRead(t, path), 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(temporary, "cases/case-013/subject-2.json")
	s := liveJSON(t, path)
	for _, value := range arr(obj(obj(s["live"])["mcp"])["tools"]) {
		tool := obj(value)
		if tool["name"] == "absent_a" {
			tool["calls"] = Object{"min": strictjson.Number("0"), "max": strictjson.Number("0")}
		}
	}
	if err := os.WriteFile(path, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	problems := steeringSubjectProblems(t, temporary)
	want := "case-013 step 2 subject-2.json: QL20: invalid subject file"
	if len(problems) != 1 || problems[0] != want {
		t.Fatalf("planted maximum: %v, want %s", problems, want)
	}
	casePath := filepath.Join(temporary, "cases/case-013/case.json")
	c := liveJSON(t, casePath)
	obj(obj(arr(c["steps"])[1])["expect"])["exit_code"] = strictjson.Number("2")
	if err := os.WriteFile(casePath, strictjson.Write(c), 0600); err != nil {
		t.Fatal(err)
	}
	if problems := steeringSubjectProblems(t, temporary); len(problems) != 0 {
		t.Fatalf("expected subject refusal was validated: %v", problems)
	}
}
