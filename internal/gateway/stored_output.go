package gateway

// StoredOutput returns the subject's retained output after Close, including
// initialization and listing, call output, shutdown tails and standard error.
func (s *Server) StoredOutput() [][]byte {
	output := append([][]byte(nil), s.storedOutput...)
	if subject, ok := s.subject.(interface{ StoredOutput() [][]byte }); ok {
		output = append(output, subject.StoredOutput()...)
	}
	return output
}
