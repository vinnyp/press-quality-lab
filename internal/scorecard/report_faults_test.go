package scorecard

import (
	"bytes"
	"strings"
	"testing"
)

func TestListedBareCommandNames(t *testing.T) {
	var b bytes.Buffer
	p := &printer{writer: &b, escape: func(s string) string { return s }}
	renderListed(p, object{"probes": object{"opt_outs": array{object{"words": array{}, "probe": "unknown_flag", "reason": "literal data"}}}, "refusals": object{"checks": array{object{"read_back": object{"words": array{}, "args": array{"--all"}}, "seed_has_content": nil}}}})
	got := b.String()
	for _, want := range []string{"opted out: the bare command from unknown_flag", "read-back: the bare command --all"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "No local comparison was made.") {
		t.Fatal("unknown seed claimed no comparison")
	}
}

func TestShortEnvironmentWarningOnce(t *testing.T) {
	doc := fixture()
	ev := obj(doc["judge_input"])
	observed(doc)["short_env_names"] = array{"SHORT"}
	ev["evidence"] = append(arr(ev["evidence"]), object{"check_id": "other", "observed": object{"short_env_names": array{"SHORT"}}})
	if got := render(t, doc, nil); strings.Count(got, "SHORT: not masked: shorter than 8 bytes") != 1 {
		t.Fatal(got)
	}
}
