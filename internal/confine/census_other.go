//go:build !darwin || !arm64

package confine

// CensusHidden fails closed on systems without the native arm64 query.
func CensusHidden(_ string) int { return LauncherFailed }
