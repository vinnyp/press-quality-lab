//go:build scripted

package main

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
)

const scriptedHost11 = `{"system":{"kind":"macos","os_version":"X-test.1","os_build":"TEST1","arch":"arm64","binary_commit":"unknown"},"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`

func TestScriptedHostFileFacts(t *testing.T) {
	// QT3, QT4: command wiring supplies every fact from the host, never this machine.
	t.Setenv("PQL_SCRIPTED_KIT", "")
	t.Setenv(scripted.TraceEnv, "")
	dir := t.TempDir()
	host := filepath.Join(dir, "host.json")
	if err := os.WriteFile(host, []byte(scriptedHost11), 0600); err != nil {
		t.Fatal(err)
	}
	options := commandOptions{Verifier: "scripted", Host: host, Behaviour: "../../" + kitpath.Collection10 + "/examples/behaviour-01.json"}

	kit := "../../" + kitpath.Active
	caseDir := filepath.Join(kit, "cases/case-001")
	var c caseassembly.Case
	if err := caseassembly.Read(filepath.Join(caseDir, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	l := caseassembly.Assemble(t, kit, caseDir, c)
	subject := filepath.Join(l.Subject, c.Input.SubjectFile)
	options.Behaviour = filepath.Join(kit, "behaviour", c.Input.Form+".json")
	commit := "1111111111111111111111111111111111111111"
	if err := os.WriteFile(host, []byte(strings.Replace(scriptedHost11, `"binary_commit":"unknown"`, `"binary_commit":"`+commit+`"`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	d := collectionDependencies(options)
	if d.BinaryCommit != nil {
		t.Fatal("scripted run wired to build commit")
	}
	d.IDs = func() (int, int) { return 1000, 1000 }
	d.Workspace = func() (*throwaway.Workspace, error) { return throwaway.BeginAt(l.Work) }
	d.ReadStoreRoot = func() (string, error) { return filepath.Join(l.Config, "absent"), nil }
	d.Write = func(store.Record) error { return nil }
	var result grade.Result
	d.Result = &result
	code, err := grade.Run(grade.Options{SubjectFile: subject, Scope: []string{"conformance"}, Scripted: true}, d, io.Discard)
	h := result.Host
	if err != nil || code == 70 || h.Kind != "macos" || h.OperatingSystem != "darwin" || h.OSVersion == nil || *h.OSVersion != "X-test.1" || h.OSBuild == nil || *h.OSBuild != "TEST1" || h.Arch == nil || *h.Arch != "arm64" || result.Standing.BinaryCommit != commit {
		t.Fatalf("%d host %+v result %+v error %v", code, h, result, err)
	}

}

func TestScriptedHostRejectionOrder(t *testing.T) {
	// QE23: syntax, root refusal, scripted inputs, then the refused named-list override.
	t.Setenv("PQL_SCRIPTED_KIT", "")
	if err := os.Unsetenv("PQL_SCRIPTED_KIT"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv(scripted.TraceEnv, "")
	host := filepath.Join(dir, "host.json")
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	root := false
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := old(o)
		d.IDs = func() (int, int) {
			if root {
				return 0, 0
			}
			return 1000, 1000
		}
		return d
	}
	for _, row := range []struct {
		name, host string
		root       bool
		tail       []string
		code       int
		rule       string
	}{
		{"SubjectRejected", scriptedHost11, false, nil, 2, "QS2"},
		{"Control", scriptedHost11, false, []string{"--named-list", "x"}, 2, "QR6"},
		{"MissingSystem", strings.Replace(scriptedHost11, `"system":{"kind":"macos","os_version":"X-test.1","os_build":"TEST1","arch":"arm64","binary_commit":"unknown"},`, "", 1), false, []string{"--named-list", "x"}, 2, "QT4"},
		{"MissingVariants", strings.Replace(scriptedHost11, `"variants":{"subject":{"applied":true,"sandbox_exec_exit":null},"computation":{"applied":true,"sandbox_exec_exit":null}},`, "", 1), false, []string{"--named-list", "x"}, 2, "QT4"},
		{"MissingBoth", `{"confinement":{"applied":true,"sandbox_exec_exit":null},"self_test":"passed","known_fast":"within","read_calibration":"moved","store_control":"detected","read_control":"killed","private_copy":"unchanged","kill_attribution":[]}`, false, nil, 2, "QT4"},
		{"Root", `{}`, true, []string{"--named-list", "x"}, 70, "QH3"},
		{"RootIncompleteEntry", `{}`, true, []string{"--verifier", "real"}, 70, "QH3"},
		{"Syntax", `{}`, true, []string{"--named-list"}, 64, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			trace := filepath.Join(dir, "trace-"+row.name)
			t.Setenv(scripted.TraceEnv, trace)
			root = row.root
			if err := os.WriteFile(host, []byte(row.host), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"grade", filepath.Join(dir, "absent-subject"), "--verifier", "scripted", "--host", host, "--behaviour", "../../" + kitpath.Collection10 + "/examples/behaviour-01.json"}
			args = append(args, row.tail...)
			var out, diagnostic bytes.Buffer
			code := run(args, bytes.NewReader(nil), &out, &diagnostic)
			if code != row.code || out.Len() != 0 || row.rule != "" && !strings.Contains(diagnostic.String(), "rejected: "+row.rule+":") {
				t.Fatalf("%d %q %q", code, out.String(), diagnostic.String())
			}
			data, err := os.ReadFile(trace)
			if row.root {
				if !os.IsNotExist(err) {
					t.Fatalf("trace before root refusal: %q %v", data, err)
				}
			} else if err != nil || string(data) != "{\"kind\":\"required\",\"value\":[]}\n" {
				t.Fatalf("trace %q %v", data, err)
			}
		})
	}
}
