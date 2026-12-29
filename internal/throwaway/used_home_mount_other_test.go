//go:build !darwin

package throwaway

import "testing"

func TestUsedHomeMountedRoot(t *testing.T) {
	t.Skip("mount test requires macOS hdiutil and a locally attached synthetic disk image")
}
func TestSeedMountedSubfolder(t *testing.T) {
	t.Skip("seed mount test requires macOS hdiutil and a locally attached synthetic disk image")
}
