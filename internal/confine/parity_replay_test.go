//go:build necessity_test

package confine_test

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func parityMust[T any](t *testing.T, value T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func parityRead(t *testing.T, path string) []byte {
	t.Helper()
	b, e := os.ReadFile(path)
	return parityMust(t, b, e)
}
func parityPhysical(t *testing.T, path string) string {
	t.Helper()
	p, e := filepath.EvalSymlinks(path)
	return parityMust(t, p, e)
}

func parityLoadPlan(t *testing.T, root, form string) plan.Plan {
	t.Helper()
	return parityLoadSubjectPlan(t, filepath.Join(root, kitpath.Certified+"/subjects", form))
}

func parityLoadSubjectPlan(t *testing.T, source string) plan.Plan {
	t.Helper()
	return parityLoadSubjectFilePlan(t, source, filepath.Join(source, "subject.json"))
}

func parityLoadSubjectFilePlan(t *testing.T, source, subjectFile string) plan.Plan {
	t.Helper()
	// Copy sealed fixtures to owned storage: scripts need execute bits and the
	// profile must name physical paths. The sealed tree is never chmod'ed.
	directory := parityPhysical(t, t.TempDir())
	if err := os.CopyFS(directory, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	err := filepath.WalkDir(filepath.Join(directory, "computations"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = b
		return os.Chmod(path, 0700)
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	selected := parityRead(t, subjectFile)
	if err := os.WriteFile(filepath.Join(directory, "subject.json"), selected, 0600); err != nil {
		t.Fatal(err)
	}
	s, parseErr := subject.Parse(selected)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	var entries []plan.Entry
	seedName, ok := s["seed"].(string)
	if !ok && s["seed"] != nil {
		t.Fatal("subject seed is neither a path nor null")
	}
	seed := filepath.Join(directory, seedName)
	if ok {
		err = filepath.WalkDir(seed, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == seed {
				return nil
			}
			rel, err := filepath.Rel(seed, path)
			if err != nil {
				return err
			}
			entry := plan.Entry{Path: filepath.ToSlash(rel), Directory: d.IsDir()}
			if !d.IsDir() {
				entry.Data = parityRead(t, path)
			}
			entries = append(entries, entry)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := plan.Build(plan.Input{SubjectDirectory: directory, Subject: s, Seed: entries, Files: files, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type parityReplayFake struct {
	resolver parityResolver
	t        *testing.T
	calls    int
}

func (f *parityReplayFake) Controls() (observe.Controls, error) {
	return observe.Controls{ReadCalibrationMoved: true}, nil
}
func (f *parityReplayFake) Observe(k observe.Key, s observe.Spec) (observe.Run, error) {
	f.calls++
	inv, err := f.resolver.resolve(k, s)
	if err != nil {
		return observe.Run{}, err
	}
	if k["computation"] != nil {
		if !inv.Computation || !filepath.IsAbs(inv.Executable) || len(inv.Paths.Declared) == 0 || len(inv.Paths.Seed) == 0 {
			f.t.Fatal("computation paths missing")
		}
		if len(inv.Words) != 1 || inv.Words[0] != filepath.Join(f.resolver.plan.SubjectDirectory, "seed/data.json") {
			f.t.Fatal("seed not substituted", inv.Words)
		}
	} else if inv.Directory != s.HomePath {
		f.t.Fatal("wrong invocation home")
	}
	return parityRun(), nil
}
func TestParityReplayFixtures(t *testing.T) {
	// QT5, QA7: the selected recorded keys replay through collect, with the entire read runbook.
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		form, kind string
		count      int
	}{
		{"known-good", "Help", 1}, {"known-good", "List", 1}, {"known-good", "Read", 5},
		{"leak-file", "Planted", 1}, {"writes-store", "Store", 1}, {"tries-network", "Network", 1},
	} {
		t.Run(row.kind, func(t *testing.T) {
			p := parityLoadPlan(t, root, row.form)
			record, err := parityReadRecord(parityRead(t, filepath.Join(root, kitpath.Collection10+"/behaviour", row.form+".json")))
			if err != nil {
				t.Fatal(err)
			}
			target, err := parityChoose(record, func(i parityRecordedInvocation) bool { return paritySmokeMatch(row.form, row.kind, i) })
			if err != nil {
				t.Fatal(err)
			}
			f := &parityReplayFake{t: t, resolver: parityResolver{plan: p}}
			f.resolver.computation.Computation = true
			ch := parityContext(t, p, target.Key)
			runs, err := collect.Serve(p, parityBudgetWitness{f}, ch, parityPlanKey(target.Key), collect.Options{RunDirectory: t.TempDir()})
			if err != nil || len(runs) != row.count || f.calls != row.count {
				t.Fatalf("runs=%d calls=%d want=%d err=%v", len(runs), f.calls, row.count, err)
			}
		})
	}
}

func TestParitySubjectPlanWithoutSeed(t *testing.T) {
	root := behaviourRoot(t)
	canonical := parityLoadPlan(t, root, "remove-checks-key")
	if len(canonical.Checks) == 0 || canonical.Checks[0].Subject["subject_file_version"] != "1.3" {
		t.Fatal("active subject declaration was not loaded")
	}
	source := filepath.Join(root, kitpath.Certified, "subjects/remove-checks-key")
	s, err := subject.Parse(parityRead(t, filepath.Join(source, "subject.json")))
	if err != nil {
		t.Fatal(err)
	}
	s["seed"], s["store"] = nil, nil
	file := filepath.Join(t.TempDir(), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	p := parityLoadSubjectFilePlan(t, source, file)
	owned, err := subject.Parse(parityRead(t, filepath.Join(p.SubjectDirectory, "subject.json")))
	if err != nil {
		t.Fatal(err)
	}
	if owned["seed"] != nil {
		t.Fatal("owned subject differs from selected declaration")
	}
	if len(p.Checks) == 0 || p.Checks[0].Subject["seed"] != nil || len(p.Checks[0].Seed) != 0 {
		t.Fatal("null seed did not produce an empty seed plan")
	}
}
