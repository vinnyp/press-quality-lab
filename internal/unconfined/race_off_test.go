//go:build !race

package unconfined

// raceEnabled reports whether the test binary was built with the race detector.
const raceEnabled = false
