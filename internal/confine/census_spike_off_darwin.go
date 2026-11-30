//go:build darwin && (!arm64 || !censusspike)

package confine

func censusSpike(_ *Copies, _, _ Invocation) {}
