package main

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// QS15: records --help without a section cannot authorize records purge
// when records list is declared. The real subject's start log proves no call.
func TestU7GroupHelpDoesNotStartPurge(t *testing.T) {
	s, log := remoteStartSource(t, "Usage: records\n", 0)
	_ = remoteStartPlan(t, s, plan.Array{"records", "purge"}, false, false, nil)
	sub := s.resolver.Planned.Subject
	child := currentProbeCommand("records")
	child["words"] = plan.Array{"records", "list"}
	sub["commands"] = append(requireFixtureType[plan.Array](t, sub["commands"]), child)
	sub["declared_count"] = strictjson.Number("2")
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{"conformance"}})
	if err != nil {
		t.Fatal(err)
	}
	p = selectRemoteChecks(p, func(ch plan.Check) bool { return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == nil })
	got, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	assertRemoteStarts(t, log, []string{"--help", "records --help"})
	for _, ch := range got {
		if ch.Plan.Preimage["probe"] == nil && (ch.Result.Outcome != "not_observed" || ch.Result.Reason != "input_missing" || len(ch.Invocations) != 0) {
			t.Fatal(ch)
		}
	}
}

// QE20 with QE14: cleanup preserves the stored judge code, changes process
// exit to 70, and leaves the JSON report as stderr's last line.
func TestU7CleanupReportLast(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(dir, "bin/subject"), []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(file, []byte(pipelineSubject), 0600); err != nil {
		t.Fatal(err)
	}
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	var saved store.Record
	collectionDependencies = func(commandOptions) grade.Dependencies {
		return grade.Dependencies{
			OfflineApproval: func(grade.Planned) error { return nil },
			ReadStoreRoot:   func() (string, error) { return filepath.Join(dir, "absent"), nil },
			IDs:             func() (int, int) { return 1000, 1000 },
			Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				return refusingCLI(t), func() error { return nil }, nil
			},
			Write:  func(r store.Record) error { saved = r; return nil },
			Remove: func(*throwaway.Workspace) error { return errors.New("synthetic cleanup failure") },
		}
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"grade", "--json", file}, bytes.NewReader(nil), &out, &diagnostic)
	if code != 70 || saved.ExitCode != 4 {
		t.Fatalf("code %d saved %d diagnostic %q", code, saved.ExitCode, diagnostic.String())
	}
	lines := strings.Split(strings.TrimSpace(diagnostic.String()), "\n")
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "{") || !strings.Contains(last, `"report_version":"6"`) || !strings.Contains(diagnostic.String(), "cleanup failed; directory left behind:") {
		t.Fatalf("stderr %q", diagnostic.String())
	}
}
