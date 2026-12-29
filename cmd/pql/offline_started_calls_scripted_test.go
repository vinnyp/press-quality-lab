//go:build scripted

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
)

// QE19/QT5: this runs the command's existing scripted source and compares
// served keys, never its plan or evidence, with an independent expectation.
func TestOfflineStartedCallsCorpus(t *testing.T) {
	root := kitpath.Resolve(".", ".")
	kit := filepath.Join(root, kitpath.Offline)
	var listing struct{ Cases []struct{ ID, Route string } }
	if err := caseassembly.Read(filepath.Join(root, "testdata/offline-case-match.json"), &listing); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, row := range listing.Cases {
		if row.Route != "real" {
			continue
		}
		source := filepath.Join(kit, "cases", row.ID)
		var original caseassembly.Case
		if err := caseassembly.Read(filepath.Join(source, "case.json"), &original); err != nil {
			t.Fatal(err)
		}
		if original.Kind != "judge-checked" {
			continue
		}
		count++
		t.Run(row.ID, func(t *testing.T) {
			c := original
			var input map[string]any
			if err := caseassembly.Read(filepath.Join(source, "input.json"), &input); err != nil {
				t.Fatal(err)
			}
			var subject, preimages, behaviour map[string]any
			// Reuse only the established scripted CLI setup. Its completed
			// expectation and argument list are discarded; neither supplies
			// the independent population or any expected call below.
			_, layout, _ := reportCase(t, row.ID)
			for path, value := range map[string]*map[string]any{
				filepath.Join(layout.Subject, c.Input.SubjectFile):    &subject,
				filepath.Join(source, "preimages.json"):               &preimages,
				filepath.Join(kit, "behaviour", c.Input.Form+".json"): &behaviour,
			} {
				if err := caseassembly.Read(path, value); err != nil {
					t.Fatal(err)
				}
			}
			var baseline map[string]any
			if layout.Baseline != "" {
				if err := caseassembly.Read(layout.Baseline, &baseline); err != nil {
					t.Fatal(err)
				}
			}
			expected, err := caseassembly.OfflineStartedCalls(c, subject, input, preimages, behaviour, baseline)
			if err != nil {
				t.Fatal(err)
			}
			// QT8's real route replaces scripted host faults with independent,
			// successful host controls. No result is borrowed from the engine.
			host := map[string]any{
				"system":      map[string]any{"kind": "macos", "os_version": "A-test.1", "os_build": "TEST1", "arch": "arm64", "binary_commit": "89b46ff877963f8636b54275536de8129578a87e"},
				"variants":    map[string]any{"subject": map[string]any{"applied": true, "sandbox_exec_exit": nil}, "computation": map[string]any{"applied": true, "sandbox_exec_exit": nil}},
				"confinement": map[string]any{"applied": true, "sandbox_exec_exit": nil},
				"self_test":   "passed", "known_fast": "within", "read_calibration": "moved", "store_control": "detected", "read_control": "killed", "private_copy": "unchanged", "kill_attribution": []any{},
			}
			hostPath := filepath.Join(layout.Config, "host.json")
			raw, err := json.Marshal(host)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(hostPath, raw, 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOME", layout.Home)
			t.Setenv(scripted.TraceEnv, layout.Trace)
			args := []string{c.Input.Request, "--approve-unconfined", "--verifier", "scripted", "--host", hostPath, "--behaviour", filepath.Join(kit, "behaviour", c.Input.Form+".json"), "--scope", strings.Join(c.Input.Scope, ",")}
			if layout.Baseline != "" {
				args = append(args, "--baseline", layout.Baseline)
			}
			args = append(args, filepath.Join(layout.Subject, c.Input.SubjectFile))
			var out, diagnostic bytes.Buffer
			code := run(args, bytes.NewReader(nil), &out, &diagnostic)
			if code == 70 || code == 64 {
				t.Fatalf("scripted case did not evaluate: exit %d; %s", code, diagnostic.String())
			}
			file, err := os.Open(layout.Trace)
			if err != nil {
				t.Fatalf("exit %d, no trace: %v; %s", code, err, diagnostic.String())
			}
			defer func() {
				if err := file.Close(); err != nil {
					t.Error(err)
				}
			}()
			actual := []any{}
			requiredEvents := 0
			decoder := json.NewDecoder(file)
			decoder.UseNumber()
			for {
				var event struct {
					Kind  string
					Value any
				}
				err := decoder.Decode(&event)
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if event.Kind == "required" {
					requiredEvents++
				}
				if event.Kind == "served" {
					actual = append(actual, event.Value)
				}
			}
			if requiredEvents != 1 {
				t.Fatalf("trace has %d required events, want exactly one", requiredEvents)
			}
			if err := caseassembly.CompareOfflineStartedCalls(expected, actual); err != nil {
				t.Errorf("exit %d: %v", code, err)
			}
		})
	}
	if count == 0 {
		t.Fatal("no real judge-checked cases compared")
	}
	t.Logf("compared %d real judge-checked cases", count)
}
