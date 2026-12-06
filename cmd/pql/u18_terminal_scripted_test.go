//go:build scripted

package main

import (
	"io"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
)

func TestU18TerminalApproval(t *testing.T) {
	saved := liveTerminalCheck
	t.Cleanup(func() { liveTerminalCheck = saved })
	for _, terminal := range []bool{true, false} {
		name := "pipe"
		if terminal {
			name = "terminal"
		}
		t.Run(name, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "input")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := f.Close(); err != nil {
					t.Error(err)
				}
			})
			if _, err := f.WriteString("yes\n"); err != nil {
				t.Fatal(err)
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			calls := 0
			liveTerminalCheck = func(input *os.File) bool {
				calls++
				if input != f {
					t.Fatal("checked another input")
				}
				return terminal
			}
			d := grade.Dependencies{}
			prepareLiveDependencies(commandOptions{Mode: "live", Input: f, Diagnostic: io.Discard}, &d)
			if calls != 1 || (d.LiveConfirm != nil) != terminal {
				t.Fatalf("terminal=%v calls=%d confirmation=%v", terminal, calls, d.LiveConfirm != nil)
			}
			if terminal {
				yes, err := d.LiveConfirm()
				if err != nil || !yes {
					t.Fatalf("terminal approval: %v %v", yes, err)
				}
			}
		})
	}
}
