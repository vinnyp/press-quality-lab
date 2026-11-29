package confine

import (
	"fmt"
	"path/filepath"
	"testing"
)

func pr16LauncherPaths(values map[string]string, launcher string) error {
	if values["LAUNCHER"] != launcher || values["LAUNCHER_PARENT"] != filepath.Dir(launcher) {
		return fmt.Errorf("wrong launcher paths %v", values)
	}
	return nil
}
func TestPR16LauncherPathsControl(t *testing.T) {
	// QH8, QH11: both launcher parameters name the private launcher copy.
	const launcher = "/run/private/program"
	for _, name := range []string{"Positive", "LAUNCHER", "LAUNCHER_PARENT"} {
		t.Run(name, func(t *testing.T) {
			values := map[string]string{"LAUNCHER": launcher, "LAUNCHER_PARENT": "/run/private"}
			if name != "Positive" {
				values[name] = "/wrong"
			}
			err := pr16LauncherPaths(values, launcher)
			if (err == nil) != (name == "Positive") {
				t.Fatalf("%v", err)
			}
		})
	}
}

func pr16SubjectCopy(values map[string]string, copy string) error {
	if values["BIN"] != copy {
		return fmt.Errorf("grade subject BIN %q want private subject %q", values["BIN"], copy)
	}
	return nil
}
func TestPR16SubjectCopyControl(t *testing.T) {
	// QH8: grade's subject base uses the subject copy, not the control program.
	for _, row := range []struct {
		name, bin string
		bad       bool
	}{
		{"Subject", "/run/subject/program", false},
		{"Control", "/run/control/program", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := pr16SubjectCopy(map[string]string{"BIN": row.bin}, "/run/subject/program")
			if (err != nil) != row.bad {
				t.Fatalf("%v", err)
			}
		})
	}
}
