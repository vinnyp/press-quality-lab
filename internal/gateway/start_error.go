package gateway

// SubjectStartError is a subject initialization or listing failure. Engine
// failures retain their original error and are never classified as this type.
type SubjectStartError struct{ error }

func (e *SubjectStartError) Unwrap() error { return e.error }
