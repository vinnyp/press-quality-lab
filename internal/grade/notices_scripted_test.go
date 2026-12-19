//go:build scripted

package grade

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// TestSetupNoticeThroughRun drives a steering run that stops with
// condition_changed, once as a first run and once after a stored list changed.
func TestSetupNoticeThroughRun(t *testing.T) {
	const marker = "Setup succeeded"
	for _, first := range []bool{true, false} {
		o, d := steeringFaultFixture(t)
		var stderr bytes.Buffer
		d.Stderr = &stderr
		_, approval := frontPlan(t, o, d)
		o.PlanOnly, o.Approve = false, approval
		d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
			return &mixedOrderSource{}, func() error { return nil }, nil
		}
		d.Write = func(store.Record) error { return nil }
		d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, _ *store.TrialStore, _ string, _ store.Recovery) (record.SteeringInput, error) {
			after, before := strings.Repeat("a", 64), strings.Repeat("b", 64)
			in := record.SteeringInput{Agent: "scripted", Tier: "scripted", Spent: "0", FrozenAfter: &after, Stop: steering.Stop{Kind: "condition_changed"}}
			if !first {
				in.FrozenBefore = &before
			}
			return in, nil
		}
		var out bytes.Buffer
		code, err := Run(o, d, &out)
		if err != nil || code == 70 {
			t.Fatalf("run: %d %v %s", code, err, stderr.String())
		}
		if got := strings.Contains(stderr.String(), marker); got != first {
			t.Fatalf("first=%v notice=%v: %q", first, got, stderr.String())
		}
		if strings.Contains(out.String(), marker) {
			t.Fatal("setup notice reached standard output")
		}
	}
}

// TestSetupRunOutputIdenticalWithAndWithoutNotice runs the setup path with the
// notice firing (a first condition_changed) and not firing (the same stop with
// a stored list present) and compares standard output and the stored record.
// The stored list is the one input that differs, so the two outputs may differ
// only where the record reports it: frozen.before.
func TestSetupRunOutputIdenticalWithAndWithoutNotice(t *testing.T) {
	var outs, records, notices [2]string
	for i, first := range []bool{true, false} {
		o, d := steeringFaultFixture(t)
		var stderr bytes.Buffer
		d.Stderr = &stderr
		_, approval := frontPlan(t, o, d)
		o.PlanOnly, o.Approve = false, approval
		parts := strings.Split(approval, ":")
		digest, nonce := parts[0], parts[3]
		d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
			return &mixedOrderSource{}, func() error { return nil }, nil
		}
		var saved store.Record
		d.Write = func(r store.Record) error { saved = r; return nil }
		d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, _ *store.TrialStore, _ string, _ store.Recovery) (record.SteeringInput, error) {
			after, before := strings.Repeat("a", 64), strings.Repeat("b", 64)
			in := record.SteeringInput{Agent: "scripted", Tier: "scripted", Spent: "0", FrozenAfter: &after, Stop: steering.Stop{Kind: "condition_changed"}}
			if !first {
				in.FrozenBefore = &before
			}
			return in, nil
		}
		var out bytes.Buffer
		if code, err := Run(o, d, &out); err != nil || code == 70 {
			t.Fatalf("run: %d %v", code, err)
		}
		if len(nonce) != 32 || len(digest) != 64 {
			t.Fatalf("approval %q", approval)
		}
		// The nonce is random per run; only its exact value, its hash and the
		// plan digest that follows from it are replaced.
		// Each run has its own fixture directory; its path is the other noise.
		dirs := []string{filepath.Dir(o.SubjectFile)}
		if real, e := filepath.EvalSymlinks(dirs[0]); e == nil {
			dirs = append([]string{real}, dirs...)
		}
		fix := func(text string) string {
			for _, dir := range dirs {
				text = strings.ReplaceAll(text, dir, "<dir>")
			}
			text = strings.ReplaceAll(text, store.NonceDigest(nonce), "<nonce-sha256>")
			text = strings.ReplaceAll(text, nonce, "<nonce>")
			return strings.ReplaceAll(text, digest, "<digest>")
		}
		stored, err := json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		stored = []byte(fix(string(stored)))
		if first {
			// The one input that differs: the first run has no stored list.
			stored = bytes.Replace(stored, []byte(`"before":null`), []byte(`"before":"`+strings.Repeat("b", 64)+`"`), 1)
		}
		outs[i], records[i], notices[i] = fix(out.String()), string(stored), stderr.String()
	}
	if !strings.Contains(notices[0], "Setup succeeded") || strings.Contains(notices[1], "Setup succeeded") {
		t.Fatalf("notices did not differ as the test needs: %q / %q", notices[0], notices[1])
	}
	if outs[0] != outs[1] {
		t.Fatalf("standard output differs:\n%q\n%q", outs[0], outs[1])
	}
	if records[0] != records[1] {
		t.Fatalf("stored record differs:\n%s\n%s", records[0], records[1])
	}
}
