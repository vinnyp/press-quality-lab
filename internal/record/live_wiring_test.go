package record_test

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveMaskingSurfaces(t *testing.T) {
	const key = "aB3dE5gH" + "7jK9mN2p" + "Q4sT6vW8" + "xY0zC1fR"
	rows := map[string]string{
		"partial":         key[4:24],
		"partial_percent": "%61" + key[1:],
		"json_slash":      `json\/escaped\/environment`,
		"canary":          "canaryPlacedCredentialValue123456",
		"response":        "response-issued-value",
		"json":            `aB3dE5gH7jK9mN2pQ4sT6vW8xY0zC1f\u0052`,
		"offset1":         base64.StdEncoding.EncodeToString([]byte("x" + key)),
		"offset2":         base64.StdEncoding.EncodeToString([]byte("xy" + key)),
		"basic":           base64.StdEncoding.EncodeToString([]byte("synthetic-user:" + key)),
		"whitespace":      key[:17] + " \t" + key[17:],
		"escape":          key[:17] + "\x1b[31m" + key[17:],
		"learned":         "foreign-issued-secret-value",
		"shape":           "ghp_" + strings.Repeat("a", 36),
	}
	for name, value := range rows {
		t.Run(name, func(t *testing.T) {
			m := record.NewMasker(nil, nil)
			lm := livemask.New([]livemask.Credential{{Value: key, Secret: true, Alphabet: "alnum", Bad: []string{"canaryPlacedCredentialValue123456"}}}, []string{"json/escaped/environment"})
			lm.AddBasic("synthetic-user", key)
			m.SetLive(lm)
			var stdout, stderr bytes.Buffer
			for _, out := range []*bytes.Buffer{&stdout, &stderr} {
				w := m.Writer(out)
				// Live lines use values known when written.
				lm.Learn(livemask.Text{Raw: "foreign-issued-secret-value", Force: true, Whole: "foreign-issued-secret-value"})
				lm.LearnHeader(livemask.Header{Name: "X-Issued", Value: "response-issued-value"}, livemask.HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}})
				text := "witness=" + value + "\n"
				if _, err := w.Write([]byte(text[:12])); err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write([]byte(text[12:])); err != nil {
					t.Fatal(err)
				}

				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
			}
			witness := "witness=" + value
			input, display, err := record.Build(record.Input{Mode: plan.LiveMode, Plan: plan.Plan{Checks: []plan.Check{{ID: "check", Required: plan.Object{}, Preimage: plan.Object{}}}}, Results: map[string]record.Resolution{"check": {Result: decide.Result{Outcome: "held"}, Expected: witness, Observed: strictjson.Object{"probe": witness, "invocations": strictjson.Array{strictjson.Object{"words": strictjson.Array{witness}, "runbook": nil, "step": nil, "computation": strictjson.Array{"synthetic"}}}, "streams": strictjson.Array{strictjson.Object{"stdout": record.Stream([]byte(witness), int64(len(witness)), false, observe.StreamDetails{}, m), "stderr": record.Stream([]byte(witness), int64(len(witness)), false, observe.StreamDetails{}, m)}}}}}, Masker: m})
			if err != nil {
				t.Fatal(err)
			}
			stored := store.Record{Mode: "live", JudgeInput: input, JudgeOutput: strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "check", "result": "failed"}}}}
			// Inspect decoded fields individually; a masked expected value must not
			// let an unmasked stream hide behind stars elsewhere in the record.
			decoded, ok := strictjson.Read(strictjson.Write(stored.Document()), strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
			if !ok {
				t.Fatal("stored record invalid")
			}
			evidence := liveTestObject(t, liveTestArray(t, liveTestObject(t, liveTestObject(t, decoded)["judge_input"])["evidence"])[0])
			for _, field := range []string{"stdout", "stderr"} {
				head := liveTestString(t, liveTestObject(t, liveTestObject(t, liveTestArray(t, liveTestObject(t, evidence["observed"])["streams"])[0])[field])["head"])
				if !strings.Contains(head, "witness=") || !strings.Contains(head, "*") || strings.Contains(head, value) {
					t.Errorf("stored %s leaked: %q", field, head)
				}
			}
			expected := liveTestString(t, evidence["expected"])
			if !strings.Contains(expected, "witness=") || !strings.Contains(expected, "*") || strings.Contains(expected, value) {
				t.Errorf("judge expected leaked: %q", expected)
			}
			var card bytes.Buffer
			if err := scorecard.Render(&card, stored.Document(), display, func(s string) string { return s }, nil); err != nil {
				t.Fatal(err)
			}
			for surface, text := range map[string]string{"stdout": stdout.String(), "stderr": stderr.String(), "record": string(strictjson.Write(stored.Document())), "scorecard": card.String()} {
				if !strings.Contains(text, "witness=") || !strings.Contains(text, "*") || strings.Contains(text, value) {
					t.Errorf("%s leaked or lost witness: %q", surface, text)
				}
			}
		})
	}
}

func liveTestObject(t *testing.T, v any) strictjson.Object {
	t.Helper()
	o, ok := v.(strictjson.Object)
	if !ok {
		t.Fatalf("missing object: %T", v)
	}
	return o
}
func liveTestArray(t *testing.T, v any) strictjson.Array {
	t.Helper()
	a, ok := v.(strictjson.Array)
	if !ok || len(a) == 0 {
		t.Fatalf("missing nonempty array: %v", v)
	}
	return a
}
func liveTestString(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("missing string: %T", v)
	}
	return s
}
