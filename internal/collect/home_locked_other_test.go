//go:build !darwin

package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

func lockedCollectionSource(*testing.T, bool) (observe.Source, func() int) { return nil, nil }
