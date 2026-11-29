package confine

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestSystemExecutableAbsent(t *testing.T) {
	// QA6: absent system executables reach the launcher, including ENOTDIR.
	for _, row := range []struct {
		name, path string
		fault      error
	}{
		{"Last", "/usr/bin/pql_missing", syscall.ENOENT},
		{"Middle", "/usr/bin/pql_missing/tool", syscall.ENOENT},
		{"RegularComponent", "/usr/bin/true/x", syscall.ENOTDIR},
	} {
		t.Run(row.name, func(t *testing.T) {
			resolve := func(s string) (string, error) { return s, nil }
			stat := func(string) (os.FileInfo, error) { return os.Stat(os.Args[0]) }
			if got, err := resolvedSystemExecutable(row.path, resolve, stat); err != nil || got != row.path {
				t.Fatalf("control %q %v", got, err)
			}
			resolve = func(string) (string, error) { return "", &os.PathError{Op: "lstat", Path: row.path, Err: row.fault} }
			if got, err := resolvedSystemExecutable(row.path, resolve, stat); err != nil || got != row.path {
				t.Fatalf("absent %q %v", got, err)
			}
			resolve = func(s string) (string, error) { return s, nil }
			stat = func(string) (os.FileInfo, error) {
				return nil, &os.PathError{Op: "stat", Path: row.path, Err: row.fault}
			}
			if got, err := resolvedSystemExecutable(row.path, resolve, stat); err != nil || got != row.path {
				t.Fatalf("absent stat %q %v", got, err)
			}
			resolve = func(string) (string, error) { return "", syscall.EACCES }
			if _, err := resolvedSystemExecutable(row.path, resolve, stat); !errors.Is(err, syscall.EACCES) {
				t.Fatalf("permission %v", err)
			}
		})
	}
}

func TestArgumentsAbsentParameters(t *testing.T) {
	// QH11, QA6: only PLANTED and an in-place system BIN may be absent.
	root := t.TempDir()
	values := map[string]string{}
	for _, name := range append(append([]string{}, commonNames...), computationNames...) {
		values[name] = root
	}
	control := func(v map[string]string) error { _, err := Arguments(true, false, Paths{Values: v}, nil); return err }
	if err := control(values); err != nil {
		t.Fatal(err)
	}
	for name := range values {
		t.Run(name, func(t *testing.T) {
			v := map[string]string{}
			for k, s := range values {
				v[k] = s
			}
			v[name] = filepath.Join(root, "absent")
			err := control(v)
			if name == "PLANTED" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), "profile parameter "+name+":") {
				t.Fatalf("wrong refusal %v", err)
			}
		})
	}
	t.Run("PresentSystemRequiresParent", func(t *testing.T) {
		v := map[string]string{}
		for k, s := range values {
			v[k] = s
		}
		v["BIN"] = "/usr/bin/true"
		v["BIN_PARENT"] = "/usr/bin"
		if err := control(v); err != nil {
			t.Fatal(err)
		}
		v["BIN_PARENT"] = filepath.Join(root, "absent")
		if err := control(v); err == nil || !strings.HasPrefix(err.Error(), "profile parameter BIN_PARENT:") {
			t.Fatalf("wrong refusal %v", err)
		}
	})

	for _, row := range []struct{ name, path string }{{"Last", "/usr/bin/pql_missing"}, {"Middle", "/usr/bin/pql_missing/tool"}, {"RegularComponent", "/usr/bin/true/x"}} {
		t.Run(row.name, func(t *testing.T) {
			v := map[string]string{}
			for k, s := range values {
				v[k] = s
			}
			v["BIN"] = row.path
			v["BIN_PARENT"] = filepath.Dir(row.path)
			args, err := Arguments(true, false, Paths{Values: v}, nil)
			if err != nil {
				t.Fatal(err)
			}
			want, err := filepath.EvalSymlinks("/usr/bin")
			if err != nil {
				t.Fatal(err)
			}
			found := false
			foundBin := false
			for _, s := range args {
				found = found || s == "BIN_PARENT="+want
				foundBin = foundBin || s == "BIN="+row.path
			}
			if !found {
				t.Fatalf("missing BIN_PARENT %q", args)
			}
			if !foundBin {
				t.Fatalf("missing BIN %q", args)
			}
		})
	}
}

func TestSelfTestFailureDiagnostics(t *testing.T) {
	// QH9: a passing suite writes nothing; each failed witness names its raw end.
	makeRuns := func(computation bool) []observe.Run {
		names := []string{"tcp", "unix", "udp", "bind", "listen", "read", "map", "write", "create", "service", "sysctl", "arguments", "environment", "process", "signal", "codesign", "priority", "resource"}
		if computation {
			names = append(names, "setsid", "setpgid")
		}
		var runs []observe.Run
		for _, name := range names {
			runs = append(runs, observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Code: -1, Signal: 9}, Stdout: []byte("attempt_" + name + "\n")})
		}
		child := observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Code: -1, Signal: 9}, Stdout: []byte("attempt_child\n")}
		if computation {
			child.End = observe.End{}
			child.Stdout = []byte("attempt_child\nchild_ok\n")
		}
		return append(runs, child, observe.Run{Markers: observe.Markers{Confinement: true}, Stdout: []byte("clean_value\n")})
	}
	facts := ControlFacts{Subject: makeRuns(false), Computation: makeRuns(true)}
	var out bytes.Buffer
	if err := WriteSelfTestFailures(&out, facts); err != nil || out.Len() != 0 {
		t.Fatalf("positive diagnostic %q %v", out.String(), err)
	}
	facts.Subject[len(facts.Subject)-1].Stdout = []byte("wrong_value\n")
	if err := WriteSelfTestFailures(&out, facts); err != nil {
		t.Fatal(err)
	}
	fields := []string{"self-test profile=subject name=clean", "SignalName:", "MemoryKilled:false", "CodeSigningKilled:false", "Code:0", "Signal:0", "ExitDetail:0", "EngineKilled:false", "BudgetExpired:false", "RunningAtBudget:false", "Confinement:true", "CouldNotStart:false", "copy_changed=false", `stdout="wrong_value\n"`, `stderr=""`}
	for _, field := range fields {
		if !strings.Contains(out.String(), field) {
			t.Fatalf("missing %q in %q", field, out.String())
		}
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("extra diagnostics %q", out.String())
	}
	out.Reset()
	facts.Subject = facts.Subject[:len(facts.Subject)-1]
	if err := WriteSelfTestFailures(&out, facts); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"profile=subject name=clean", "Confinement:false", `stdout=""`, `stderr=""`} {
		if !strings.Contains(out.String(), field) {
			t.Fatalf("missing run: %q", out.String())
		}
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("missing run diagnostics %q", out.String())
	}
}
