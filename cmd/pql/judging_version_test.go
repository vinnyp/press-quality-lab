package main

import (
	"bytes"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
)

func checkJudgeVersion(t *testing.T, version string) {
	t.Helper()
	var out, diagnostic bytes.Buffer
	if code := run([]string{"judge"}, bytes.NewBufferString("{}"), &out, &diagnostic); code != 2 || diagnostic.Len() != 0 {
		t.Fatalf("judge: code=%d stderr=%s", code, &diagnostic)
	}
	if !bytes.Contains(out.Bytes(), []byte(`"rulebook_version":"`+version+`"`)) {
		t.Fatalf("judge version: %s", &out)
	}
	// Grade's production transformer remains fixed independently of this tag.
	old, code := judge.Judge([]byte("{}"))
	if code != 2 || !bytes.Contains(old, []byte(`"rulebook_version":"1.0"`)) {
		t.Fatalf("grade judge changed: %s", old)
	}
}
