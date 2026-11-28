//go:build necessity_test

package confine_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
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
	digests, counts, err := throwaway.ParityHomeDigests(spec.HomePath, spec.Canary)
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
		masked, n, err := throwaway.MaskParityBytes(stream.raw, spec.Canary)
		if err != nil {
			return err
		}
		stream.details.Digest = fmt.Sprintf("%x", sha256.Sum256(masked))
		streamCounts[stream.name] = n
	}
	leaks := run.Details.LeakScan.Leaks
	if p.expectedLeaks != nil {
		leaks = p.expectedLeaks[parityJSON(key)]
	}
	for _, leak := range leaks {
		n := streamCounts[leak.Place]
		if name, ok := strings.CutPrefix(leak.Place, "home/"); ok {
			n = counts[name]
		}
		if n == 0 {
			return fmt.Errorf("leak without parity replacement: %s", leak.Place)
		}
	}
	return nil
}

func TestParityAfterObserve(t *testing.T) {
	// QT5: the hook re-digests before cleanup without changing the producer's facts.
	home := t.TempDir()
	canary := "pqlcanary0123456789abcdef0123456789abcdef"
	if err := throwaway.WriteHomeFiles(home, []throwaway.NamedFile{{Name: "debug.log", Data: []byte(canary + "\n")}}); err != nil {
		t.Fatal(err)
	}
	digest := "raw"
	raw := parityRun()
	raw.Stdout = []byte(canary + "\n")
	raw.Details.Home.Changes = []observe.HomeChange{{Path: "debug.log", Kind: "file", Change: "created", Digest: &digest}}
	raw.Details.LeakScan.Leaks = []observe.Leak{{Place: "home/debug.log", Encoding: "plain"}, {Place: "stdout", Encoding: "plain"}}
	p := parityCapture{runs: []observe.Invocation{{Key: observe.Key{}, Run: raw}}}
	// Own the list too: replacing a digest must never edit collect's slice.
	p.runs[0].Run.Details.Home.Changes = append([]observe.HomeChange(nil), raw.Details.Home.Changes...)
	spec := observe.Spec{HomePath: home, Canary: canary}
	if err := p.afterObserve(observe.Key{}, spec, raw); err != nil {
		t.Fatal(err)
	}
	if *p.runs[0].Run.Details.Home.Changes[0].Digest != "fb7fa26d1ebec45ee334b14ac904776774390563783b91ee3eb050d40c0322f4" || p.runs[0].Run.Details.Stdout.Digest != "fb7fa26d1ebec45ee334b14ac904776774390563783b91ee3eb050d40c0322f4" || *raw.Details.Home.Changes[0].Digest != "raw" || raw.Details.Stdout.Digest != "out" {
		t.Fatal("mask projection", p.runs[0].Run.Details)
	}
	if err := os.WriteFile(filepath.Join(home, "debug.log"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	p.expectedLeaks = map[string][]observe.Leak{parityJSON(observe.Key{}): {{Place: "home/debug.log", Encoding: "plain"}}}
	p.runs[0].Run.Details.LeakScan.Leaks = nil
	if err := p.afterObserve(observe.Key{}, spec, raw); err == nil || err.Error() != "leak without parity replacement: home/debug.log" {
		t.Fatal(err)
	}
	if err := p.afterObserve(observe.Key{"home": "planted"}, observe.Spec{}, raw); err == nil || err.Error() != "missing parity canary" {
		t.Fatal(err)
	}
	if err := p.afterObserve(observe.Key{}, observe.Spec{Control: true}, raw); err != nil {
		t.Fatal(err)
	}
}
