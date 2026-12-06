package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// The command must mask the completed structured report after diagnostic flush.
func TestU18ReportUsesLearnedMasker(t *testing.T) {
	old := runGrade
	t.Cleanup(func() { runGrade = old })
	const supplied = "derivedSyntheticValue"
	runGrade = func(o commandOptions) error {
		o.Masker.SetLive(livemask.NewSupplied(nil, nil))
		o.Masker.Live().AddValue(supplied)
		o.Result.Mode = "live"
		o.Result.Live = strictjson.Object{"grade_id": supplied, "summary": strictjson.Object{"complete": false}}
		if _, err := io.WriteString(o.Diagnostic, "tail="+supplied); err != nil {
			return err
		}
		return &collectionExit{70, errors.New("synthetic end")}
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"grade", "synthetic", "--mode", "live", "--json"}, strings.NewReader(""), &out, &diagnostic)
	if code != 70 {
		t.Fatalf("code %d: %s", code, diagnostic.String())
	}
	lines := strings.Split(strings.TrimSuffix(diagnostic.String(), "\n"), "\n")
	v, ok := strictjson.Read([]byte(lines[len(lines)-1]), strictjson.Bounds{Bytes: 1 << 20, Depth: 64}, nil)
	report, object := v.(strictjson.Object)
	if !ok || !object {
		t.Fatalf("report not last: %q", diagnostic.String())
	}
	live, object := report["live"].(strictjson.Object)
	if !object || live["grade_id"] != strings.Repeat("*", len(supplied)) {
		t.Fatalf("unmasked report field: %v", report)
	}
	if !strings.Contains(diagnostic.String(), "tail="+strings.Repeat("*", len(supplied))) || strings.Contains(diagnostic.String(), supplied) {
		t.Fatalf("diagnostic masking: %q", diagnostic.String())
	}
}
