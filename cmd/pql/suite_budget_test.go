package main

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type budgetSource struct{ budgets []int }

func (*budgetSource) Controls() (observe.Controls, error) {
	return observe.Controls{SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, SelfTestPassed: true, PrivateCopyUnchanged: true, KnownFastWithin: true, ReadCalibrationMoved: true, StoreControlDetected: true, ReadControlKilled: true}, nil
}
func (s *budgetSource) Observe(_ observe.Key, spec observe.Spec) (observe.Run, error) {
	s.budgets = append(s.budgets, spec.BudgetSeconds)
	return observe.Run{}, errors.New("budget captured")
}

func TestGradeIgnoresSuiteScale(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(dir, "bin/subject"), []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(path, []byte(pipelineSubject), 0600); err != nil {
		t.Fatal(err)
	}
	original := collectionDependencies
	t.Cleanup(func() { collectionDependencies = original })
	for _, raw := range []string{"", "4", "invalid"} {
		t.Setenv("PQL_SUITE_SCALE", raw)
		if raw == "" {
			if err := os.Unsetenv("PQL_SUITE_SCALE"); err != nil {
				t.Fatal(err)
			}
		}
		source := &budgetSource{}
		collectionDependencies = func(commandOptions) grade.Dependencies {
			return grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, IDs: func() (int, int) { return 1000, 1000 }, ReadStoreRoot: func() (string, error) { return filepath.Join(dir, "absent"), nil }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "runs")) }, Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				return source, func() error { return nil }, nil
			}}
		}
		var out, diagnostic bytes.Buffer
		code := run([]string{"grade", "--json", path}, bytes.NewReader(nil), &out, &diagnostic)
		if code != 70 || !bytes.Contains(diagnostic.Bytes(), []byte("budget captured")) || !reflect.DeepEqual(source.budgets, []int{10}) {
			t.Fatalf("scale %q: code=%d budgets=%v stderr=%s", raw, code, source.budgets, diagnostic.String())
		}
	}
}
