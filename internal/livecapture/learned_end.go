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
	s.syncLearnedBound()
	if s.learnedBound {
		return &LearnedBoundEnd{}
	}
	return nil
}

// Called under the store lock. The masker also learns from streams, so a
// frame is neither necessary nor sufficient to identify the crossing source.
func (s *RelayStore) syncLearnedBound() {
	if !s.learnedBound && s.config.Masker.LearnedBound() {
		s.learnedBound = true
		s.inputs.RecordingBound = true
		s.inputs.Complete = false
		s.inputs.RunningAtEnd = s.pendingIDs()
		s.inputs.LearnedBound = true
	}
}

// LearnText accounts for non-frame observations such as a subject's streams.
func (s *RelayStore) LearnText(text string) {
	s.config.Masker.LearnText(text)
}
