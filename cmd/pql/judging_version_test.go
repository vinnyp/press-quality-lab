package main

import (
	"bytes"
	"testing"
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
}
