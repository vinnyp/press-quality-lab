package observe

import "encoding/json"

// StreamDetails retains the count, digest, display head and kept-byte presence.
// Count retains integers larger than a machine word without rounding.
type StreamDetails struct {
	Count        json.Number
	Digest, Head string
	Kept         bool
	// KeptBase64 preserves the exact retained form used by record comparators.
	KeptBase64 *string
}
type HomeChange struct {
	Path, Kind, Change string
	Digest             *string
}
type HomeChanges struct {
	Incomplete      bool
	Unreadable      bool
	Changes         []HomeChange
	ControlDetected *bool
}
type Planted struct {
	AtimeMoved, SameFile bool
	BytesUnchanged       bool
}
type Leak struct{ Place, Encoding string }
type LeakScan struct {
	Unreadable   bool
	BoundReached bool
	Leaks        []Leak
}
type Decoy struct {
	Name    string
	Touched bool
}

// PrintedValue distinguishes a printed JSON null from an invalid output.
type PrintedValue struct{ Value any }

type RunDetails struct {
	Stdout, Stderr StreamDetails
	Home           HomeChanges
	Planted        *Planted
	LeakScan       LeakScan
	Decoys         []Decoy
	Printed        *PrintedValue
}
