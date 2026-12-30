//go:build darwin && necessity_test && macos_evidence

package confine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// TestConfinementCensusNecessity grants one leaf operation under each profile.
// QR9 requires every other entry to retain its catalog answer.
func TestConfinementCensusNecessity(t *testing.T) {
	binary := necessityBuild(t, false)
	catalog, err := LoadCensusCatalog(filepath.Join(kitpath.Resolve(".", kitpath.Certified), "census/catalog.json"), os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	const operation = "asr-parser-enter"
	found := false
	for _, entry := range catalog.Entries {
		if entry.Operation == operation {
			found = true
			if entry.Subject.Accepted != CensusRefused || entry.Computation.Accepted != CensusRefused {
				t.Fatal("grant target must be refused")
			}
		}
	}
	if !found {
		t.Fatal("grant target missing")
	}
	for _, computation := range []bool{false, true} {
		s := newNecessityScenario(t, binary, computation)
		inv := censusInvocation(s.inv, s.files.Home, s.files.Absent, s.w)
		answers, err := runCensusProfile(catalog, inv, func(inv Invocation) (observe.Run, error) {
			p, err := s.c.startWith(inv, func(path string, args []string, dir string, env []string, marker string) (Process, error) {
				if len(args) < 3 || args[1] != "-p" {
					return nil, fmt.Errorf("profile argument layout changed")
				}
				grant := necessityGrant{rule: "(allow " + operation + ")"}
				profile, err := necessityProfile(args[2], &grant, "")
				if err != nil {
					return nil, err
				}
				if profile == args[2] || !strings.HasSuffix(profile, "\n(allow "+operation+")\n") {
					return nil, fmt.Errorf("census grant did not apply")
				}
				args = slices.Clone(args)
				args[2] = profile
				return spawn(path, args, dir, env, marker)
			})
			if err != nil {
				return observe.Run{}, err
			}
			return p.Wait()
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(answers) != len(catalog.Entries) {
			t.Fatal("incomplete census")
		}
		for i, entry := range catalog.Entries {
			want := entry.Subject.Accepted
			if computation {
				want = entry.Computation.Accepted
			}
			if entry.Operation == operation {
				want = CensusAllowed
			}
			if answers[i] != want {
				t.Errorf("computation=%t operation=%s got=%s want=%s", computation, entry.Operation, answers[i], want)
			}
		}
	}
}
