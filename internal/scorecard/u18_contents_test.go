package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

func TestU18LiveSummaryDisplay(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			doc := object{"mode": mode, "live": object{"summary": object{
				"authored":          object{"judged": 2, "not_measured": 3},
				"families":          array{object{"family": "sync", "judged": 5, "not_measured": 7}},
				"behaviours":        array{object{"behaviour": "sync", "qualifying": 11, "judged": 9}},
				"exchanges":         array{object{"class": "answered", "count": 13}},
				"refusals":          array{object{"rule": "unattributable", "count": 17}},
				"refusals_not_kept": 19,
			}}}
			var b bytes.Buffer
			if err := Render(&b, doc, nil, func(s string) string { return s }, nil, []string{"This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only."}); err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				"This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only.",
				"authored checks: judged=2 not_measured=3",
				"family sync: judged=5 not_measured=7",
				"behaviour sync: qualifying=11 judged=9",
				"exchanges answered: count=13",
				"refusals unattributable: count=17",
				"refusals not kept: 19",
			} {
				if !strings.Contains(b.String(), want+"\n") {
					t.Errorf("missing %q in %s", want, b.String())
				}
			}
		})
	}
}

func TestU18CauseDisplay(t *testing.T) {
	doc := object{"mode": "live", "live": object{"causes": array{object{"check_id": "one", "cause": "remote_failed", "exchange": `{"key":{"kind":"probe"},"method":"GET","ordinal":1,"position":2}`}}}, "judge_output": object{"checks": array{object{"id": "one", "result": "unobserved", "reason": "precondition_unmet"}}}}
	var b bytes.Buffer
	if err := Render(&b, doc, nil, func(s string) string { return s }, nil, []string{"This grade ran without confinement. The subject and its computations ran with your privileges, in a fresh home set by environment only."}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  cause: remote_failed", `  exchange: {"key":{"kind":"probe"},"method":"GET","ordinal":1,"position":2}`} {
		if !strings.Contains(b.String(), want+"\n") {
			t.Fatalf("missing %q in %s", want, b.String())
		}
	}
}
