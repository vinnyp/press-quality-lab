package grade

import (
	"io"
	"testing"
)

func TestPR16MissingSourceHook(t *testing.T) {
	// QE16: a valid grade without a source hook is an engine fault.
	o, d, _ := fixture(t)
	if code, err := Run(o, d, io.Discard); code != 4 || err != nil {
		t.Fatalf("positive control %d %v", code, err)
	}
	d.Source = nil
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 70, "QE16", "source hook required")
}
