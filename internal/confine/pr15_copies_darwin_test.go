package confine

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestCopiesPerExecutable(t *testing.T) {
	// QH8, E-55: each executable has one persistent copy, checked on every use.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "subject")
	computation := filepath.Join(dir, "computation")
	for _, name := range []string{program, computation} {
		if err := os.WriteFile(name, []byte("synthetic"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	c, err := NewCopies(t.TempDir(), program, program)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := makeCopy(c.run, computation)
	if err != nil {
		t.Fatal(err)
	}
	c.programs[computation] = prepared
	if !c.Unchanged() {
		t.Fatal("initial grade-wide copy check")
	}
	paths := testPaths(t)
	sentinel := errors.New("launch seam")
	launched := 0
	invoke := func(executable string) (Process, error) {
		selected := paths
		if executable == "" {
			values := map[string]string{}
			for _, name := range commonNames {
				values[name] = paths.Values[name]
			}
			selected = Paths{Values: values}
		}
		return c.startWith(Invocation{Workspace: fakeWorkspace{}, Computation: executable != "", Executable: executable, Paths: selected}, func(_ string, argv []string, _ string, _ []string, _ string) (Process, error) {
			launched++
			if executable == computation {
				copied := c.programs[computation].path
				foundBIN, foundParent, foundTarget := false, false, false
				for i, arg := range argv {
					foundBIN = foundBIN || arg == "BIN="+copied
					foundParent = foundParent || arg == "BIN_PARENT="+filepath.Dir(copied)
					if arg == LauncherMode && i+4 < len(argv) {
						var words, environment []string
						if err := json.Unmarshal([]byte(argv[i+3]), &words); err != nil {
							t.Fatal(err)
						}
						if err := json.Unmarshal([]byte(argv[i+4]), &environment); err != nil {
							t.Fatal(err)
						}
						foundTarget = argv[i+2] == copied && len(words) == 0
					}
				}
				if !foundBIN || !foundParent || !foundTarget {
					t.Fatalf("computation launch %v", argv)
				}
			}
			if systemExecutable(executable) {
				found, parent, target := false, false, false
				for i, arg := range argv {
					found = found || arg == "BIN="+executable
					parent = parent || arg == "BIN_PARENT="+filepath.Dir(executable)
					if arg == LauncherMode && i+2 < len(argv) {
						target = argv[i+2] == executable
					}
				}
				if !found || !parent || !target {
					t.Fatalf("in-place BIN missing: %v", argv)
				}
			}
			return nil, sentinel
		})
	}
	for range 2 {
		if p, err := invoke(computation); p != nil || !errors.Is(err, sentinel) {
			t.Fatalf("healthy computation %v %v", p, err)
		}
	}
	if len(c.programs) != 2 {
		t.Fatalf("copy count %d", len(c.programs))
	}
	copied := c.programs[computation].path
	if err := os.WriteFile(copied, []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	if !c.Unchanged() {
		t.Fatal("changed computation poisoned the grade-wide copy fact")
	}
	p, err := invoke(computation)
	if err != nil || p == nil {
		t.Fatalf("changed computation %v %v", p, err)
	}
	run, err := p.Wait()
	if err != nil || !reflect.DeepEqual(run, observe.Run{CopyChanged: true}) {
		t.Fatalf("refusal %+v %v", run, err)
	}
	if launched != 2 || c.programs[computation].path != copied {
		t.Fatal("changed copy repaired or launched")
	}
	if p, err := invoke(""); p != nil || !errors.Is(err, sentinel) {
		t.Fatalf("unrelated subject %v %v", p, err)
	}
	if p, err := invoke("/usr/bin/true"); p != nil || !errors.Is(err, sentinel) {
		t.Fatalf("system tool %v %v", p, err)
	}
	if len(c.programs) != 2 {
		t.Fatal("system tool copied")
	}
	if err := os.WriteFile(c.launcher.path, []byte(strings.Repeat("x", 20)), 0700); err != nil {
		t.Fatal(err)
	}
	p, err = invoke("/usr/bin/true")
	if err != nil || p == nil {
		t.Fatalf("changed launcher %v %v", p, err)
	}
	run, err = p.Wait()
	if err != nil || !reflect.DeepEqual(run, observe.Run{CopyChanged: true}) {
		t.Fatalf("launcher refusal %+v %v", run, err)
	}
}

func TestRoundACopiesCanonicalExecutable(t *testing.T) {
	// QH8, E-55: Copies accepts an absolute physical executable and refuses relative, unclean and symlink paths.
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(directory, "tool")
	if err := os.WriteFile(program, []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := NewCopies(t.TempDir(), program, program)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(directory, "alias")
	if err := os.Symlink(program, alias); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(cwd, program)
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("launch seam")
	for _, row := range []struct {
		name, path string
		allowed    bool
	}{
		{"Canonical", program, true},
		{"Relative", relative, false},
		{"Unclean", directory + "/./tool", false},
		{"Link", alias, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			if info, err := os.Stat(row.path); err != nil || !info.Mode().IsRegular() {
				t.Fatalf("inaccessible executable fixture: %v", err)
			}
			called := false
			_, err := c.startWith(Invocation{Workspace: fakeWorkspace{}, Computation: true, Executable: row.path, Paths: testPaths(t)}, func(string, []string, string, []string, string) (Process, error) { called = true; return nil, sentinel })
			if row.allowed {
				if !called || !errors.Is(err, sentinel) {
					t.Fatalf("positive control %v %v", called, err)
				}
			} else if called || err == nil || err.Error() != "executable path must be absolute and canonical" {
				t.Fatalf("guard %v %v", called, err)
			}
		})
	}
}

func TestLauncherOnlyCopies(t *testing.T) {
	// QS5, QH8: no subject copy is needed for placeholder controls, but subject Start faults.
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(directory, "launcher")
	if err := os.WriteFile(launcher, []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := NewLauncherCopies(t.TempDir(), launcher)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Unchanged() {
		t.Fatal("absent subject counted as changed")
	}
	called := false
	p, err := c.startWith(Invocation{Workspace: fakeWorkspace{}}, func(string, []string, string, []string, string) (Process, error) {
		called = true
		return nil, errors.New("unexpected launch")
	})
	if called || p != nil || err == nil || err.Error() != "subject has no private copy" {
		t.Fatalf("missing subject %v %v called=%t", p, err, called)
	}
}

func TestCopiesPlannedDigest(t *testing.T) {
	// QH8: a freshly made private copy must match the digest planning handed it.
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(directory, "program")
	if err := os.WriteFile(program, []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := NewCopies(t.TempDir(), program, program)
	if err != nil {
		t.Fatal(err)
	}
	// The unchanged control reaches only the launch seam, never the sandbox.
	sentinel := errors.New("launch seam")
	invoke := func() (Process, error) {
		return c.startWith(Invocation{Workspace: fakeWorkspace{}, Paths: Paths{Values: subjectPathValues(testPaths(t).Values)}}, func(string, []string, string, []string, string) (Process, error) { return nil, sentinel })
	}
	c.program.planned = fmt.Sprintf("%x", sha256.Sum256([]byte("synthetic")))
	if p, err := invoke(); p != nil || !errors.Is(err, sentinel) {
		t.Fatalf("control %v %v", p, err)
	}
	c.program.planned = fmt.Sprintf("%x", sha256.Sum256([]byte("planned_before_change")))
	if c.Unchanged() {
		t.Fatal("copy ignored planned digest")
	}
	p, err := invoke()
	if err != nil || p == nil {
		t.Fatalf("changed digest %v %v", p, err)
	}
	run, err := p.Wait()
	if err != nil || !reflect.DeepEqual(run, observe.Run{CopyChanged: true}) {
		t.Fatalf("changed digest run %+v %v", run, err)
	}
}
func subjectPathValues(values map[string]string) map[string]string {
	result := map[string]string{}
	for _, name := range commonNames {
		result[name] = values[name]
	}
	return result
}

func TestCopiesMissingPlannedExecutable(t *testing.T) {
	// QH8: Start must never create a copy for an executable planning did not supply.
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(directory, "program")
	other := filepath.Join(directory, "other")
	for _, p := range []string{program, other} {
		if err := os.WriteFile(p, []byte("synthetic"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	c, err := NewCopies(t.TempDir(), program, program)
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("launch seam")
	called := false
	invoke := func(path string) (Process, error) {
		return c.startWith(Invocation{Workspace: fakeWorkspace{}, Computation: true, Executable: path, Paths: testPaths(t)}, func(string, []string, string, []string, string) (Process, error) { called = true; return nil, sentinel })
	}
	if p, err := invoke(program); p != nil || !errors.Is(err, sentinel) || !called {
		t.Fatalf("control %v %v", p, err)
	}
	called = false
	p, err := invoke(other)
	if called || p != nil || err == nil || err.Error() != "executable has no planned private copy" || len(c.programs) != 1 {
		t.Fatalf("unplanned executable %v %v launched=%t copies=%d", p, err, called, len(c.programs))
	}
}
