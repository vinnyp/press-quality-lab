//go:build necessity_test

package confine_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// afterObserve masks only the harness's retained copy. The producer's raw facts
// and collect's decision input remain untouched.
func (p *parityCapture) afterObserve(key observe.Key, spec observe.Spec, _ observe.Run) error {
	if spec.Control {
		return nil
	}
	if key["home"] == "planted" && spec.Canary == "" {
		return fmt.Errorf("missing parity canary")
	}
	if spec.Canary == "" {
		return nil
	}
	if len(p.runs) == 0 || parityJSON(p.runs[len(p.runs)-1].Key) != parityJSON(key) {
		return fmt.Errorf("mask without captured run")
	}
	run := &p.runs[len(p.runs)-1].Run
	if run.StdoutCut || run.StderrCut {
		return fmt.Errorf("cut stream cannot be parity masked")
	}
	expected := map[string]string{}
	for _, c := range run.Details.Home.Changes {
		if c.Kind == "file" && c.Change != "removed" {
			if c.Digest == nil {
				return fmt.Errorf("missing producer home digest: %s", c.Path)
			}
			expected[c.Path] = *c.Digest
		}
	}
	digests, counts, err := throwaway.ParityHomeDigestsChecked(spec.HomePath, spec.Canary, expected, p.workspace)
	if err != nil {
		return err
	}
	for i, c := range run.Details.Home.Changes {
		if c.Kind != "file" || c.Change == "removed" {
			continue
		}
		d, ok := digests[c.Path]
		if !ok {
			return fmt.Errorf("changed file not re-digested: %s", c.Path)
		}
		run.Details.Home.Changes[i].Digest = &d
	}
	streamCounts := map[string]int{}
	for _, stream := range []struct {
		name    string
		raw     []byte
		details *observe.StreamDetails
	}{{"stdout", run.Stdout, &run.Details.Stdout}, {"stderr", run.Stderr, &run.Details.Stderr}} {
		if stream.details.Digest != fmt.Sprintf("%x", sha256.Sum256(stream.raw)) {
			return fmt.Errorf("producer stream digest mismatch: %s", stream.name)
		}
		masked, n, err := throwaway.MaskParityBytes(stream.raw, spec.Canary)
		if err != nil {
			return err
		}
		stream.details.Digest = fmt.Sprintf("%x", sha256.Sum256(masked))
		streamCounts[stream.name] = n
	}
	leaks := run.Details.LeakScan.Leaks
	if p.expectedLeaks != nil {
		leaks = append(append([]observe.Leak(nil), leaks...), p.expectedLeaks[parityJSON(key)]...)
	}
	for _, leak := range leaks {
		n := streamCounts[leak.Place]
		if name, ok := strings.CutPrefix(leak.Place, "home/"); ok {
			n = counts[name]
		}
		if n == 0 {
			if p.replacementFailures == nil {
				p.replacementFailures = map[string][]string{}
			}
			id := parityJSON(key)
			if !slices.Contains(p.replacementFailures[id], leak.Place) {
				p.replacementFailures[id] = append(p.replacementFailures[id], leak.Place)
			}
		}
	}
	return nil
}

func TestParityAfterObserve(t *testing.T) {
	// QT5, QE18: masking validates raw digests and owns the producer's mutable facts.
	workspace, err := throwaway.Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(workspace.Path(), "home")
	if err := throwaway.EmptyHome(home, workspace); err != nil {
		t.Fatal(err)
	}
	canary := "pqlcanary0123456789abcdef0123456789abcdef"
	payload := []byte(canary + "\n")
	if err := os.WriteFile(filepath.Join(home, "debug.log"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	raw := parityRun()
	raw.Stdout = payload
	raw.Details.Stdout.Head = canary
	raw.Details.Stderr.Head = canary
	raw.Details.Stdout.Digest = digest
	raw.Details.Stderr.Digest = fmt.Sprintf("%x", sha256.Sum256(nil))
	raw.Details.Home.Changes = []observe.HomeChange{{Path: "debug.log", Kind: "file", Change: "created", Digest: &digest}}
	raw.Details.LeakScan.Leaks = []observe.Leak{{Place: "home/debug.log", Encoding: "plain"}, {Place: "stdout", Encoding: "plain"}}
	spec := observe.Spec{HomePath: home, Canary: canary}
	key := observe.Key{}
	fresh := func() *parityCapture {
		p := &parityCapture{source: parityObserveRun{raw}, workspace: workspace}
		if _, err := p.Observe(key, spec); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := fresh()
	if p.runs[0].Run.Details.Stdout.Head != "pqlcanary00000000000000000000000000000000" || p.runs[0].Run.Details.Stderr.Head != "pqlcanary00000000000000000000000000000000" {
		t.Fatal("unmasked capture heads", p.runs)
	}
	if err := p.afterObserve(key, spec, raw); err != nil {
		t.Fatal(err)
	}
	const masked = "fb7fa26d1ebec45ee334b14ac904776774390563783b91ee3eb050d40c0322f4"
	if *p.runs[0].Run.Details.Home.Changes[0].Digest != masked || p.runs[0].Run.Details.Stdout.Digest != masked || *raw.Details.Home.Changes[0].Digest != digest || raw.Details.Stdout.Digest != digest {
		t.Fatal("mask changed source or failed", p.runs)
	}
	for _, row := range []struct {
		name, want string
		change     func(*parityCapture)
	}{
		{"WrongLastKey", "mask without captured run", func(p *parityCapture) { p.runs = append(p.runs, observe.Invocation{Key: observe.Key{"id": "other"}}) }},
		{"NoCapture", "mask without captured run", func(p *parityCapture) { p.runs = nil }},
		{"MissingFile", "changed file not re-digested: absent", func(p *parityCapture) { p.runs[0].Run.Details.Home.Changes[0].Path = "absent" }},
		{"WrongHomeDigest", "producer home digest mismatch: debug.log", func(p *parityCapture) { wrong := "wrong"; p.runs[0].Run.Details.Home.Changes[0].Digest = &wrong }},
		{"WrongStdoutDigest", "producer stream digest mismatch: stdout", func(p *parityCapture) { p.runs[0].Run.Details.Stdout.Digest = "wrong" }},
		{"WrongStderrDigest", "producer stream digest mismatch: stderr", func(p *parityCapture) { p.runs[0].Run.Details.Stderr.Digest = "wrong" }},
		{"CutStdout", "cut stream cannot be parity masked", func(p *parityCapture) { p.runs[0].Run.StdoutCut = true }},
		{"CutStderr", "cut stream cannot be parity masked", func(p *parityCapture) { p.runs[0].Run.StderrCut = true }},
	} {
		t.Run(row.name, func(t *testing.T) {
			p := fresh()
			row.change(p)
			if err := p.afterObserve(key, spec, raw); err == nil || err.Error() != row.want {
				t.Fatalf("got %v want %s", err, row.want)
			}
		})
	}
	p = fresh()
	p.expectedLeaks = map[string][]observe.Leak{parityJSON(key): {{Place: "home/absent"}}}
	p.runs[0].Run.Details.LeakScan.Leaks = append(p.runs[0].Run.Details.LeakScan.Leaks, observe.Leak{Place: "stderr"}, observe.Leak{Place: "stderr"})
	if err := p.afterObserve(key, spec, raw); err != nil {
		t.Fatal(err)
	}
	if parityJSON(p.replacementFailures[parityJSON(key)]) != `["stderr","home/absent"]` {
		t.Fatal(p.replacementFailures)
	}
	if err := p.afterObserve(observe.Key{"home": "planted"}, observe.Spec{}, raw); err == nil || err.Error() != "missing parity canary" {
		t.Fatal(err)
	}
	if err := p.afterObserve(key, observe.Spec{Control: true}, raw); err != nil {
		t.Fatal(err)
	}
}

type parityObserveRun struct{ run observe.Run }

func (f parityObserveRun) Controls() (observe.Controls, error)                    { return observe.Controls{}, nil }
func (f parityObserveRun) Observe(observe.Key, observe.Spec) (observe.Run, error) { return f.run, nil }
