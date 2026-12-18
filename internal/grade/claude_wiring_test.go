package grade

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

func TestClaudeCredentialWriterInstallation(t *testing.T) {
	o, d := claudeCredentialFixture(t)
	const value = "synthetic-claude-credential"
	t.Setenv("PQL_TEST_CLAUDE", value)
	d.Masker = record.NewMasker(nil, nil)
	var output, diagnostic bytes.Buffer
	d.Stderr = &diagnostic
	d.SteeringCredential = func(string) {
		for _, writer := range []io.Writer{d.Masker.Writer(&output), d.Masker.Writer(&diagnostic)} {
			stream, ok := writer.(*record.MaskingWriter)
			if !ok {
				t.Fatalf("writer is %T, not a masking writer", writer)
			}
			if _, err := io.WriteString(stream, "field="+value+"\n"); err != nil {
				t.Fatal(err)
			}
			if err := stream.Flush(); err != nil {
				t.Fatal(err)
			}
		}
	}
	d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return nil, errors.New("fault=" + value) }
	_, approval := frontPlan(t, o, d)
	o.PlanOnly, o.Approve = false, approval
	code, err := Run(o, d, io.Discard)
	if code != 70 || err == nil {
		t.Fatal("missing engine fault")
	}
	if output.String() != "field=***************************\nfield=***************************\n" || !strings.Contains(diagnostic.String(), "field=***************************\n") {
		t.Fatal("stream credential was not masked on read")
	}
	if !strings.Contains(err.Error(), "fault=***************************") || strings.Contains(err.Error(), value) {
		t.Fatal("engine fault credential was not masked")
	}
}
