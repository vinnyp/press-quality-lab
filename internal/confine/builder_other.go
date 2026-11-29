//go:build !darwin

package confine

import "github.com/vinnyp/press-quality-lab/internal/grade"

// ProductionBuilder is unavailable on an unsupported operating system.
func ProductionBuilder() grade.Builder { return nil }
