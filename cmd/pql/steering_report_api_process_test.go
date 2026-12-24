//go:build scripted

package main_test

import (
	"context"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestSteeringArrivingReports(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "engine.test")
	if err := suitebuild.CompileTest(root, "cmd/pql", "scripted", binary, nil); err != nil {
		t.Fatal(err)
	}
	suitebuild.Build(t, "cmd/pql-relay", "scripted", filepath.Join(dir, "pql-relay"))
	subject := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	for _, scenario := range []string{"before", "exchange_after", "refusal_after", "relay_between"} {
		t.Run(scenario, func(t *testing.T) {
			work := t.TempDir()
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/.well-known/pql-fake-api-identity" {
					if _, err := w.Write([]byte("pql-fake-api-identity-1")); err != nil {
						t.Error(err)
					}
					return
				}
				if scenario == "before" {
					pending, err := os.CreateTemp(work, "arrived-")
					if err != nil {
						t.Error(err)
						return
					}
					name := pending.Name()
					if err := pending.Close(); err != nil {
						t.Error(err)
						return
					}
					if err := os.Rename(name, filepath.Join(work, "arrived")); err != nil {
						t.Error(err)
						return
					}
					for {
						if _, err := os.Stat(filepath.Join(work, "release")); err == nil {
							break
						}
						select {
						case <-r.Context().Done():
							return
						case <-time.After(time.Millisecond):
						}
					}
				}
				w.Header().Set("X-Claude", "synthetic-Claude-credential")
				if _, err := w.Write([]byte(`{}`)); err != nil {
					t.Error(err)
				}
			}))
			defer api.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestSteeringReportScenario$", "-test.v")
			replacements := map[string]string{"PQL_REPORT_WORK": work, "PQL_REPORT_SCENARIO": scenario, "PQL_REPORT_API": api.URL, "PQL_REPORT_SUBJECT": subject}
			for _, entry := range os.Environ() {
				name, _, _ := strings.Cut(entry, "=")
				if _, ok := replacements[name]; !ok {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			for name, value := range replacements {
				cmd.Env = append(cmd.Env, name+"="+value)
			}
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, output)
			}
			if entries, err := os.ReadDir(filepath.Join(work, "work")); err != nil || len(entries) != 0 {
				t.Fatalf("helper left workspace entries behind: %v %v", entries, err)
			}
		})
	}
}
