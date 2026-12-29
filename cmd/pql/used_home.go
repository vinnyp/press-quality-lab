package main

import "github.com/vinnyp/press-quality-lab/internal/observe"

// A reused home that cannot be opened cannot supply evidence or a working
// directory for another invocation. The decision layer assigns the outcome.
func unreadableHomeRun(spec observe.Spec) observe.Run {
	r := observe.Run{HomeUnavailable: true}
	r.Details.Stdout = offlineStream(nil, false)
	r.Details.Stderr = offlineStream(nil, false)
	r.Details.Home.Incomplete = true
	r.Details.Home.Unreadable = true
	r.Details.Home.ControlDetected = spec.StoreControl
	r.Details.LeakScan.Unreadable = true
	return r
}
