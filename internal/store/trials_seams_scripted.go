//go:build scripted

package store

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

// AfterTrialWrite installs the scripted crash boundary after durable publication.
// Released builds expose no way to replace the write boundary.
func (s *TrialStore) AfterTrialWrite(after func(string) error) { s.afterWrite = after }

// LeaveTrialValueUnmasked injects a masking defect for a synthetic scan test.
// The production confirm scan still decides whether the write is permitted.
func (s *TrialStore) LeaveTrialValueUnmasked(value string) {
	s.masker.AddValue(value)
	s.maskValue = func(raw string) (string, []livemask.Span) { return raw, nil }
}

// FailTrialRename refuses publication of one artifact in a synthetic run.
func (s *TrialStore) FailTrialRename(kind string) {
	s.io = &fileIO{rename: func(from, to string) error {
		if filepath.Base(to) == kind {
			return fmt.Errorf("synthetic %s publication fault", kind)
		}
		return os.Rename(from, to)
	}}
}
