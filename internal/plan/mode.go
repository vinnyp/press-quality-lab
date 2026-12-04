package plan

// Mode selects the declaration dependencies of a grade. The zero value preserves
// existing offline callers; U9 supplies the mode on live and replay checks.
type Mode string

const (
	OfflineMode Mode = "offline"
	LiveMode    Mode = "live"
	ReplayMode  Mode = "replay"
)

// IsLive reports whether live declarations govern the grade.
func (m Mode) IsLive() bool { return m == LiveMode || m == ReplayMode }
