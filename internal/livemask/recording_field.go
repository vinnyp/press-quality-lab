package livemask

// RecordingField discovers secret shapes and masks one durable field without
// retaining its text. The spans identify generated masks for the pre-store scan.
// Finalize any collected exchanges first; subsequent fields use their current
// recording ordinals. The caller learns relay credentials before storing fields.
func (m *Masker) RecordingField(raw string) (string, []Span) {
	m.requireOwner()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discover(raw)
	return m.transform(raw, false)
}
