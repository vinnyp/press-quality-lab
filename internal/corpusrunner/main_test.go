package corpusrunner

import (
	"fmt"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestMain(m *testing.M) {
	if err := suitebuild.CheckScale(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
