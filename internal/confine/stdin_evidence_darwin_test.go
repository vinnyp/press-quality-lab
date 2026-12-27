//go:build darwin && macos_evidence

package confine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// QH13, QH15: under confinement a subject reads its declared standard input to the end.
func TestMacOSDeclaredStdin(t *testing.T) {
	_, launcher := evidenceLauncher(t)
	program := evidenceProgram(t, "markerless-null-input")
	for _, mode := range []string{"echo", "store"} {
		t.Run(mode, func(t *testing.T) {
			copies, inv := evidenceInvocation(t, launcher, program)
			inv.Stdin = "exact\x00bytes\r\né\n"
			inv.Words = []string{mode}
			p, err := copies.Start(inv)
			if err != nil {
				t.Fatal(err)
			}
			run, err := p.Wait()
			if err != nil || run.End != (observe.End{}) || !run.Markers.Confinement || len(run.Stderr) != 0 || string(run.Stdout) != "pipe=true eof=true exact\x00bytes\r\né\n" {
				t.Fatalf("run %+v error %v", run, err)
			}
			if mode == "store" {
				data, err := os.ReadFile(filepath.Join(inv.Directory, "stored"))
				if err != nil || string(data) != "exact\x00bytes\r\né\n" {
					t.Fatalf("stored %q error %v", data, err)
				}
			}
			inv.Control = true
			p, err = copies.Start(inv)
			if err != nil {
				t.Fatal(err)
			}
			run, err = p.Wait()
			if err != nil || run.End != (observe.End{}) || !run.Markers.Confinement || string(run.Stdout) != "pipe=true eof=true exact\x00bytes\r\né\n" || len(run.Stderr) != 0 {
				t.Fatalf("read control %+v error %v", run, err)
			}
			inv.Control = false
			// A computation always receives the null device, even if a caller supplied
			// an input value in its reusable invocation template.
			inv.Computation = true
			inv.Words = nil
			inv.Paths.Values["BIN_DIR"] = "/bin"
			inv.Paths.Values["USR_BIN_DIR"] = "/usr/bin"
			inv.Paths.Values["TTY_DEVICE"] = "/dev/tty"
			inv.Paths.Values["SUBJECT"] = filepath.Join(inv.Directory, "absent-subject")
			inv.Paths.Values["SUBJECT_COPY"] = filepath.Join(inv.Directory, "absent-copy")
			for _, name := range []string{"SUBJECT", "SUBJECT_COPY"} {
				if err := os.WriteFile(inv.Paths.Values[name], []byte("synthetic-subject"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			p, err = copies.Start(inv)
			if err != nil {
				t.Fatal(err)
			}
			run, err = p.Wait()
			if err != nil || run.End != (observe.End{}) || !run.Markers.Confinement || string(run.Stdout) != "null=true bytes=0\n" || len(run.Stderr) != 0 {
				t.Fatalf("computation %+v error %v", run, err)
			}
		})
	}
}
