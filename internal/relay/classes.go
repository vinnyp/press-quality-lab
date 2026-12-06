package relay

// ClassInput contains only observations needed by QL33, in its stated order.
type ClassInput struct {
	Status                                      int
	Injected, Unmatched, Foreign                bool
	Given, Supplied, Canary, Derived, NotNeeded bool
}

// Classify classes one exchange without deciding a check or verdict.
func Classify(c ClassInput) string {
	switch {
	case c.Injected:
		return "injected"
	case c.Unmatched:
		return "unmatched"
	case c.Foreign:
		return "foreign"
	case c.Status == 0 || c.Status >= 500 || c.Status == 429 || c.Status == 408:
		return "remote-failed"
	case c.Status == 401 || c.Status == 403:
		if c.Derived {
			return "remote-refused"
		}
		if c.Canary || (c.Given && !c.Supplied && !c.Derived && !c.NotNeeded) {
			return "answered"
		}
		return "remote-refused"
	default:
		return "answered"
	}
}
