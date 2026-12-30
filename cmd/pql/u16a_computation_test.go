package main

import (
	"encoding/base64"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// QL45: computations keep their scratch home, environment and budget contract.
func TestU16aComputationRunner(t *testing.T) {
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.EndGroups(os.Stderr); err != nil {
			t.Error(err)
		}
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	shell := filepath.Join(t.TempDir(), "synthetic-shell")
	if err := testexecfile.WriteFile(shell, []byte("#!/bin/sh\nexec /bin/sh \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	copy, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	suppliedPath := filepath.Join(t.TempDir(), "supplied.txt")
	if err := os.WriteFile(suppliedPath, []byte("value"), 0600); err != nil {
		t.Fatal(err)
	}
	dataCopy, err := w.StageLive(suppliedPath, false, filepath.Dir(suppliedPath))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(suppliedPath, []byte("foreign original"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{p: grade.Planned{LiveBindings: map[string]string{"SUPPLIED_CREDENTIAL": "supplied"}, Subject: subject.File{"live": plan.Object{"env": plan.Object{"SUPPLIED": "value"}, "base_url": plan.Object{"env": "SUPPLIED_BASE"}, "store_env": "SUPPLIED_STORE", "credentials": plan.Array{plan.Object{"env": "SUPPLIED_CREDENTIAL"}}}}, DeclaredFiles: map[string]string{"supplied.txt": suppliedPath}, LiveCopies: map[string]throwaway.LiveCopy{shell: copy, suppliedPath: dataCopy}}, process: unconfined.Source{Workspace: w}}
	key := observe.Key{"computation": plan.Array{shell, "-c", `test "$SUPPLIED" = value && test -z "${SUPPLIED_BASE+x}${SUPPLIED_STORE+x}${SUPPLIED_CREDENTIAL+x}" && test "$PWD" = "$HOME" && test "$(cat "$1")" = value && printf true`, "fixture", "supplied.txt"}}
	run, err := s.Invoke(key, observe.Spec{HomePath: home, BudgetSeconds: 30}, observe.LiveInput{Input: []byte("true\n")})
	if err != nil || run.End.Code != 0 || string(run.Stdout) != "true" || run.Details.Printed == nil || run.Details.Printed.Value != true || run.Live == nil || run.Live.Timing.Budget != 30*time.Second {
		t.Fatalf("run %+v err %v", run, err)
	}
	for _, row := range []struct {
		name    string
		argv    plan.Array
		missing bool
	}{
		{"UsrBin", plan.Array{"/usr/bin/printf", "true"}, false},
		{"Bin", plan.Array{"/bin/sh", "-c", "printf true"}, false},
		{"Absent", plan.Array{"/usr/bin/pql_synthetic_absent"}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			// A bogus copy proves system tools do not consult staged bytes.
			s.p.LiveCopies[liveString(row.argv[0])] = throwaway.LiveCopy{Path: filepath.Join(home, "absent")}
			run, err := s.Invoke(observe.Key{"computation": row.argv}, observe.Spec{HomePath: home, BudgetSeconds: 30}, observe.LiveInput{})
			if err != nil || run.CopyChanged || (run.Live == nil || run.Live.CouldNotStart != row.missing) {
				t.Fatalf("system run %+v err %v", run, err)
			}
			if !row.missing && (run.End.Code != 0 || string(run.Stdout) != "true" || run.Details.Printed == nil || run.Details.Printed.Value != true) {
				t.Fatalf("system result %+v", run)
			}
		})
	}
	// Declared data is checked before the nonce, never again during the grade.
	if err := os.WriteFile(dataCopy.Path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	run, err = s.Invoke(observe.Key{"computation": plan.Array{shell, "-c", `cat "$1"`, "fixture", "supplied.txt"}}, observe.Spec{HomePath: home, BudgetSeconds: 30}, observe.LiveInput{})
	if err != nil || run.CopyChanged || run.End.Code != 0 || string(run.Stdout) != "changed" {
		t.Errorf("argument changed %+v %v", run, err)
	}
	for _, row := range []struct {
		name, script string
		reads        []observe.Invocation
	}{
		{"Null", `test /dev/stdin -ef /dev/null && printf true`, nil},
		{"Pipe", `test -p /dev/stdin && cat`, []observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Path: "/", Class: "answered", Status: 200}}}}}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, e := s.Invoke(observe.Key{"computation": plan.Array{shell, "-c", row.script}}, observe.Spec{HomePath: home, BudgetSeconds: 30, ExchangeReads: row.reads}, observe.LiveInput{Input: []byte("must not feed")})
			if e != nil || got.End.Code != 0 || len(got.Stdout) == 0 {
				t.Fatalf("stdin %+v %v", got, e)
			}
			if row.name == "Null" && string(got.Stdout) != "true" {
				t.Fatalf("null %q", got.Stdout)
			}
			if row.name == "Pipe" && !strings.Contains(string(got.Stdout), `"step":"own"`) {
				t.Fatalf("pipe %q", got.Stdout)
			}
		})
	}
	// Use the same executable without the changed argument to test its guard.
	key = observe.Key{"computation": plan.Array{shell, "-c", "printf true"}}
	// A staged copy is checked again on use, never recreated from its source.
	if err := testexecfile.WriteFile(copy.Path, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	run, err = s.Invoke(key, observe.Spec{HomePath: home, BudgetSeconds: 30}, observe.LiveInput{})
	if err != nil || !run.CopyChanged || strings.Contains(string(run.Stdout), "true") {
		t.Fatalf("changed %+v %v", run, err)
	}
}

func TestU16aComputationFeed(t *testing.T) {
	supplied := "abcdefgh12345678"
	s := &liveCommandSource{p: grade.Planned{Subject: subject.File{"live": plan.Object{"credentials": plan.Array{plan.Object{"location": plan.Object{"query": "auth"}}}, "response_credentials": plan.Array{"/issued"}}}}, mcpValues: map[string]string{"writer": "pergradevalue"}, keyLeaks: &keyLeakCollector{scanner: livemask.New([]livemask.Credential{{Value: supplied, Secret: true}}, nil)}}
	s.streamMasker = record.NewMasker(nil, nil)
	s.streamMasker.SetLive(livemask.New([]livemask.Credential{{Value: supplied, Secret: true}}, nil))
	reads := []observe.Invocation{{Key: observe.Key{"step": "first"}, Run: observe.Run{Stdout: []byte("must never feed output"), Live: &observe.LiveFacts{Exchanges: []observe.Exchange{
		{Position: 1, Method: "GET", Path: "/raw%2fpath", Query: [][2]string{{"z", "pergradevalue"}, {"auth", "removed"}, {"a", "clock"}, {"z", "again"}}, RequestBody: []byte(supplied), Status: 200, ResponseBody: []byte(`{"issued":"removed","clock":1}`), Class: "answered"},
		{Position: 2, Method: "POST", Path: "/other", RequestBody: []byte{255}, Class: "remote-failed", Closed: "abandoned"},
	}}}}}
	got, err := s.computationFeed(reads)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"class":"answered","closed":null,"position":1,"request":{"body":"pqlmasked00000001","method":"GET","path":"raw%2fpath","query":[["z","{PER_GRADE}"],["a","clock"],["z","again"]]},"response":{"body":"{\"clock\":1}","status":200},"step":"first"}` + "\n" + `{"class":"remote-failed","closed":"abandoned","position":2,"request":{"body":null,"method":"POST","path":"other","query":[]},"response":null,"step":"first"}` + "\n"
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestU16aSecurityFeedMasking(t *testing.T) {
	for _, row := range []struct {
		name, value string
		derived     bool
	}{{"Short", "abc123", false}, {"Derived", "issuedabcdefgh1234", true}, {"CollectedOrdinal", "issuedabcdefgh1234", true}} {
		t.Run(row.name, func(t *testing.T) {
			parent := livemask.New([]livemask.Credential{{Value: row.value, Secret: true}}, nil)
			if row.derived {
				parent = livemask.New(nil, nil)
				parent.AddValue(row.value)
			}
			want := "pqlmasked00000001"
			if row.name == "CollectedOrdinal" {
				parent.AddValue("earlierabcdefgh1234")
				parent.Collect(livemask.Text{Raw: "earlierabcdefgh1234"})
				want = "pqlmasked00000002"
			}
			masker := record.NewMasker(nil, nil)
			masker.SetLive(parent)
			s := &liveCommandSource{streamMasker: masker, keyLeaks: &keyLeakCollector{scanner: parent.Subset(nil)}}
			reads := []observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Path: "/", Status: 200, Class: "answered", ResponseBody: []byte(row.value)}}}}}}
			got, err := s.computationFeed(reads)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(got), `"response":{"body":`) || strings.Contains(string(got), row.value) || !strings.Contains(string(got), want) {
				t.Fatalf("feed %s", got)
			}
		})
	}
}

func TestU16aSecurityFeedKeepsLeakScan(t *testing.T) {
	supplied := "placedabcdefgh1234"
	parent := livemask.New([]livemask.Credential{{Value: supplied, Secret: true}}, nil)
	scanner := parent.Subset([]string{supplied})
	masker := record.NewMasker(nil, nil)
	masker.SetLive(parent)
	source := &liveCommandSource{streamMasker: masker, keyLeaks: &keyLeakCollector{scanner: scanner}}
	var text strings.Builder
	for i := 0; i < 64; i++ {
		fmt.Fprintf(&text, "AKIA%016d ", i)
	}
	reads := []observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Path: "/", Status: 200, Class: "answered", ResponseBody: []byte(text.String())}}}}}}
	// Production relay observation learns shapes before any computation can run.
	parent.LearnText(text.String())
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			for j := 0; j < 4; j++ {
				feed, err := source.computationFeed(reads)
				if err != nil || !strings.Contains(string(feed), `"response":{"body":`) {
					t.Errorf("feed %q %v", feed, err)
					return
				}
				if !scanner.ScanValuesOutsideText(supplied, nil) {
					t.Error("placed value missed after feed")
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestU19gPublicFeed(t *testing.T) {
	parent := livemask.New([]livemask.Credential{{Value: "public_value"}, {Value: "private_value", Secret: true}}, nil)
	masker := record.NewMasker(nil, nil)
	masker.SetLive(parent)
	s := &liveCommandSource{streamMasker: masker}
	raw, err := s.computationFeed([]observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Method: "GET", Path: "/", Class: "answered", Status: 200, ResponseBody: []byte("public_value private_value")}}}}}})
	if err != nil || !strings.Contains(string(raw), `"body":"public_value pqlmasked00000002"`) {
		t.Fatalf("feed %s %v", raw, err)
	}
}

func TestU19gForeignPublicFeed(t *testing.T) {
	parent := livemask.New(nil, nil)
	policy := liveRequestPolicy([]relaywire.Credential{{Env: "PRIVATE", Secret: true, Location: "header", Name: "Authorization", Scheme: "Basic"}, {Env: "PUBLIC", PartOf: "PRIVATE", Location: "header", Name: "Authorization", Scheme: "Basic"}})
	parent.LearnHeader(livemask.Header{Name: "Authorization", Value: "Basic " + base64.StdEncoding.EncodeToString([]byte("foreign_user:foreign_value"))}, policy)
	masker := record.NewMasker(nil, nil)
	masker.SetLive(parent)
	s := &liveCommandSource{streamMasker: masker}
	raw, err := s.computationFeed([]observe.Invocation{{Key: observe.Key{"step": "own"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Method: "GET", Path: "/", Class: "answered", Status: 200, ResponseBody: []byte("foreign_user foreign_value")}}}}}})
	if err != nil || !strings.Contains(string(raw), `"body":"foreign_user pqlmasked00000001"`) {
		t.Fatalf("feed %s %v", raw, err)
	}
}
