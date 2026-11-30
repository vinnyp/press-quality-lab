package corpusrunner

import (
	"fmt"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// censusSpikeAnswer derives a census child's answer from its raw run. It lives
// in a file with no build constraint so the source-specific files stay free of
// decision values.
func censusSpikeAnswer(run observe.Run) (answer string, raw confine.CensusResult, attribution string, attributionErr error) {
	a, err := observe.Attribute(run)
	raw = confine.ParseCensus(run.Stdout, run.Stderr, run.End, a)
	if run.StdoutCut || run.StderrCut || run.OutputCutAfterExit || run.BytesDropped {
		raw.OutputValid = false
	}
	return string(confine.ClassifyCensus(raw, nil)), raw, fmt.Sprint(a), err
}

func TestCensusSpikeAnswer(t *testing.T) {
	for _, row := range []struct {
		stdout string
		want   string
	}{
		{"attempt_census\ncensus rc=0 errno=0\n", "allowed"},
		{"attempt_census\ncensus rc=1 errno=0\n", "refused"},
		{"", "unreached"},
	} {
		got, _, _, err := censusSpikeAnswer(observe.Run{Stdout: []byte(row.stdout)})
		if err != nil {
			t.Fatal(err)
		}
		if got != row.want {
			t.Errorf("%q: got %s, want %s", row.stdout, got, row.want)
		}
	}
}
