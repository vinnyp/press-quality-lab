package confine_test

import (
	"fmt"
	"slices"
	"testing"
)

func pr16RecordedArtifacts(recorded, expected []string) error {
	for _, path := range expected {
		if !slices.Contains(recorded, path) {
			return fmt.Errorf("unrecorded artifact %s", path)
		}
	}
	return nil
}
func TestPR16CleanupFloor(t *testing.T) {
	// QE20: each artifact category must be recorded before absence can prove cleanup.
	expected := []string{"root", "launcher", "program", "executable_one", "executable_two", "control_launcher", "control_program"}
	if err := pr16RecordedArtifacts(expected, expected); err != nil {
		t.Fatal(err)
	}
	for i, name := range expected {
		t.Run(name, func(t *testing.T) {
			recorded := append([]string{}, expected[:i]...)
			recorded = append(recorded, expected[i+1:]...)
			err := pr16RecordedArtifacts(recorded, expected)
			if err == nil || err.Error() != "unrecorded artifact "+name {
				t.Fatalf("%v", err)
			}
		})
	}
}
