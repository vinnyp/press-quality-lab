package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"testing"
)

func TestNamedListFlag(t *testing.T) {
	// QT1, QR6: syntax is parsed before refusing the supplied list.
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := old(o)
		d.IDs = func() (int, int) { return 1000, 1000 }
		return d
	}
	for _, command := range []string{"grade", "anchor"} {
		checkCLI(t, []string{command, "subject", "--named-list", "x"}, 2, grade.ComputationWarning+"\nThe run was rejected before confinement was checked.\npql: rejected: QR6: named list override refused\n")
		checkCLI(t, []string{command, "subject", "--named-list", ""}, 2, grade.ComputationWarning+"\nThe run was rejected before confinement was checked.\npql: rejected: QR6: named list override refused\n")
		checkCLI(t, []string{command, "subject", "--named-list"}, 64, "")
	}
}
