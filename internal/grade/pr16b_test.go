package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestObservedRunNotStore(t *testing.T) {
	// QA1: distinctive seeded store bytes never replace the source's stdout.
	o, d, saved := fixture(t)
	s := inputSubject(t)
	s["subject_file_version"] = "1.5"
	for _, v := range subjectArray(s["commands"]) {
		subjectObject(v)["changes_remote"] = false
	}
	s["seed"] = "seed"
	s["store"] = "data"
	subjectObject(s["facts"])["store_backed"] = true
	writeInput(t, filepath.Join(filepath.Dir(o.SubjectFile), "seed", "data"), "distinctive_store_bytes")
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
		return safetyFixtureSource{}, func() error { return nil }, nil
	}
	_, err := Run(o, d, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	evs, ok := subjectObject(saved.JudgeInput)["evidence"].(strictjson.Array)
	if !ok {
		t.Fatal("missing evidence")
	}
	found := 0
	for _, ev := range evs {
		observed := subjectObject(subjectObject(ev)["observed"])
		if observed["probe"] == "discovery" {
			continue
		}
		streams, ok := observed["streams"].(strictjson.Array)
		if !ok {
			continue
		}
		for _, pair := range streams {
			if pair == nil {
				continue
			}
			stdout := subjectObject(subjectObject(pair)["stdout"])
			if stdout["head"] != "value" {
				t.Fatalf("observed stdout %+v", stdout)
			}
			found++
		}
	}
	if found == 0 {
		t.Fatal("no observed streams")
	}
}
