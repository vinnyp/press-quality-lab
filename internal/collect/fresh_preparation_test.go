package collect

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestFreshSeedPreparationClassification(t *testing.T) {
	for _, mode := range []plan.Mode{plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		for _, name := range []string{".local", ".config", ".cache"} {
			t.Run(string(mode)+"_"+name[1:], func(t *testing.T) {
				calls := 0
				f := &homeFake{run: func(_ observe.Key, _ observe.Spec) (observe.Run, error) { calls++; return observe.Run{}, nil }}
				s, ch := homeFixture(t, f)
				ch.Mode = mode
				ch.Preimage["invocation"] = plan.Object{"words": plan.Array{}}
				ch.Subject["live"] = plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "needs_credential": false}}}
				if err := os.WriteFile(filepath.Join(s.directory, "seed", name), []byte("synthetic collision"), 0600); err != nil {
					t.Fatal(err)
				}
				ch.Seed = append(ch.Seed, plan.Entry{Path: name, Data: []byte("synthetic collision")})
				s.checks[ch.ID] = ch
				_, err := s.Observe(homeKey("seed"), observe.Spec{CheckID: ch.ID})
				if mode.IsLive() {
					var pathErr *os.PathError
					if !errors.As(err, &pathErr) || !strings.Contains(pathErr.Path, name) {
						t.Fatalf("expected preparation error for %s: %T %v", name, err, err)
					}
					if err == nil || errors.Is(err, throwaway.ErrWorkspaceUnavailable) || calls != 0 {
						t.Fatalf("fresh preparation: calls=%d err=%v", calls, err)
					}
				} else if err != nil || calls != 1 {
					t.Fatalf("offline seed file: calls=%d err=%v", calls, err)
				}
			})
		}
	}
}
