package livecapture

// LearnedBoundEnd identifies the QL23 learned-value limit as a relay end.
// It remains discoverable through a transport fault's error chain.
type LearnedBoundEnd struct{}

func (*LearnedBoundEnd) Error() string      { return "recording_bound" }
func (*LearnedBoundEnd) RelayEnded() bool   { return true }
func (*LearnedBoundEnd) RelayCause() string { return "recording_bound" }

// LearnedEnd is checked after a frame and its refusal callback have been kept.
func (s *RelayStore) LearnedEnd() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.learnedBound {
		return &LearnedBoundEnd{}
	}
	return nil
}
