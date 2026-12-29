package grade

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestOfflineLeftOutStopsBeforeJudge(t *testing.T) {
	o, d, saved := fixture(t)
	o.JSON = true
	raw := strings.Replace(localSubject, `"changes_remote":false`, `"changes_remote":true`, 1)
	if err := os.WriteFile(o.SubjectFile, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	judges := 0
	d.Judge = func([]byte) ([]byte, int) { judges++; t.Fatal("left-out check reached judge"); return nil, 70 }
	var out bytes.Buffer
	code, err := Run(o, d, &out)
	if code != 70 || err == nil || !strings.Contains(err.Error(), "left out as remote") || judges != 0 || saved.JudgeOutput != nil {
		t.Fatalf("code %d err %v judges %d output %s", code, err, judges, out.String())
	}
	if bytes.Contains(out.Bytes(), []byte(`"verdict"`)) {
		t.Fatal("engine fault reported a verdict")
	}
}
